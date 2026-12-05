package panel

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"meridian/internal/netmon"
	"meridian/internal/proto"
	"meridian/internal/seal"
)

// netReport makes a server report the way an agent with the monitor does.
func netReport(t *testing.T, h *harness, sid int64, seq int64, live *proto.NetLive, batch *proto.NetBatch) {
	t.Helper()
	srv, err := h.p.serverByID(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	rep := &proto.Report{Instance: "i1", Live: &proto.Live{TS: now(), Net: live}}
	if seq == 1 {
		rep.Hello = &proto.Hello{Version: proto.Version, AgentVersion: Version, Caps: proto.Caps{NetMon: true, Nftables: true}}
	}
	if batch != nil {
		rep.Batch = &proto.Batch{Seq: seq, From: now() - 10, To: now(), Net: batch}
	}
	if _, err := h.p.ingest(context.Background(), srv, rep); err != nil {
		t.Fatal(err)
	}
}

func TestNetMonitor(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	set := b.must("GET", "/api/settings", nil, 200) // the monitor is off until turned on (1.6.4)
	if set["net_monitor"] != false {
		t.Fatalf("the network monitor should be off by default: %v", set["net_monitor"])
	}
	set["net_monitor"] = true
	b.must("PUT", "/api/settings", set, 200)
	sid := newServer(t, b, "Tokyo")
	tsec := time.Now().Unix() - 3
	ms := time.Now().UnixMilli()
	live := &proto.NetLive{On: true, Open: 3, Packets: 1000, Ifaces: []proto.NetIface{{Name: "eth0", Up: true, Watched: true, Uplink: true, Kind: "ether", Addrs: []string{"203.0.113.5/24"}}},
		Series: []proto.NetPoint{{T: tsec, NetCounts: proto.NetCounts{BI: 2_000_000, BO: 100_000, PI: 1500, PO: 900}},
			{T: tsec + 1, NetCounts: proto.NetCounts{BI: 2_000_000, BO: 100_000, PI: 1500, PO: 900}}},
		Flows: []proto.NetFlow{
			{P: "tcp", L: "203.0.113.5:443", R: "198.51.100.7:51000", NetCounts: proto.NetCounts{BI: 1000, BO: 3_000_000}, Total: proto.NetCounts{BI: 5000, BO: 9_000_000, PI: 50, PO: 6000},
				First: ms - 60000, Last: ms, Flags: netmon.FlagSYN | netmon.FlagACK, By: 2, Prog: "xray", Name: "client.example.net"},
			{P: "tcp", L: "203.0.113.5:40000", R: "192.0.2.66:1053", NetCounts: proto.NetCounts{BO: 200}, Total: proto.NetCounts{BO: 200, PO: 2},
				First: ms - 1000, Last: ms, By: 1, Prog: "evil"},
			{P: "udp", L: "203.0.113.5:5353", R: "not-an-address", Total: proto.NetCounts{BO: 1}}, // dropped by the panel
			{P: "icmp", L: "203.0.113.5", R: "8.8.8.8", NetCounts: proto.NetCounts{BO: 84}, Total: proto.NetCounts{BO: 84, PO: 1}, First: ms, Last: ms, ICMP: 8},
		}}
	batch := &proto.NetBatch{Minutes: []proto.NetPoint{{T: tsec - tsec%60, NetCounts: proto.NetCounts{BI: 4_000_000, BO: 200_000, PI: 3000, PO: 1800}}},
		Hosts:    []proto.NetHost{{IP: "198.51.100.7", Name: "client.example.net", Conns: 1, NetCounts: proto.NetCounts{BI: 5000, BO: 9_000_000}}, {IP: "nonsense"}},
		Services: []proto.NetUse{{Key: "tcp/443", Conns: 1, NetCounts: proto.NetCounts{BO: 9_000_000}}, {Key: "tcp/99999"}, {Key: "quic/1"}},
		Programs: []proto.NetUse{{Key: "xray", Conns: 1, NetCounts: proto.NetCounts{BO: 9_000_000}}},
		Protos:   []proto.NetUse{{Key: "tcp", Conns: 2, NetCounts: proto.NetCounts{BO: 9_000_200}}}}
	netReport(t, h, sid, 1, live, batch)
	netReport(t, h, sid, 1, &proto.NetLive{On: true}, batch) // the same batch again is counted once

	// the agent gets the monitor's settings
	st, err := h.p.compileServer(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Agent.NetMon.On || st.Agent.NetMon.Flows != proto.NetDefaultFlows || !st.Agent.NetMon.Names {
		t.Fatalf("settings: %+v", st.Agent.NetMon)
	}

	// a blocklist, a favourite and rules
	l := b.must("POST", "/api/net/lists", map[string]any{"name": "bad hosts", "text": "# test\n192.0.2.0/24\nnot an address\n"}, 201)
	if l["count"].(float64) != 1 || l["skipped"].(float64) != 1 {
		t.Fatalf("list: %v", l)
	}
	b.must("POST", "/api/net/favorites", map[string]any{"kind": "program", "value": "xray"}, 201)
	b.must("POST", "/api/net/rules", map[string]any{"name": "Blocklisted", "kind": "blocklist"}, 201)
	b.must("POST", "/api/net/rules", map[string]any{"name": "Busy", "kind": "rate", "threshold": 1_000_000, "dir": "in", "seconds": 5}, 201)
	b.must("POST", "/api/net/rules", map[string]any{"name": "Odd port", "kind": "suspicious"}, 201)
	for _, bad := range []map[string]any{{"name": "x", "kind": "rate"}, {"name": "", "kind": "blocklist"}, {"name": "x", "kind": "nuke"},
		{"name": "x", "kind": "rate", "threshold": 1, "seconds": 9999}, {"name": "x", "kind": "blocklist", "server_id": 999}} {
		if code, _, _ := b.do("POST", "/api/net/rules", bad); code != 400 && code != 404 {
			t.Errorf("rule %v: %d", bad, code)
		}
	}

	// the overview and the connections, named
	ov := b.must("GET", "/api/net/overview", nil, 200)
	servers := ov["servers"].([]any)
	if len(servers) != 1 || servers[0].(map[string]any)["on"] != true {
		t.Fatalf("overview servers: %v", servers)
	}
	if ov["flagged"].(float64) != 1 {
		t.Fatalf("flagged: %v", ov["flagged"])
	}
	fl := b.must("GET", "/api/net/flows?sort=bytes", nil, 200)
	rows := fl["rows"].([]any)
	if len(rows) != 3 {
		t.Fatalf("flows: %d %v", len(rows), rows)
	}
	first := rows[0].(map[string]any)
	if first["service"] != "https" || first["opened_by"] != "remote" || first["favorite"] != true || first["program"] != "xray" ||
		first["flags"] != "SYN ACK" || first["rate_out"].(float64) != 1_500_000 {
		t.Fatalf("first flow: %v", first)
	}
	bl := b.must("GET", "/api/net/flows?flag=blocklist", nil, 200)["rows"].([]any)
	if len(bl) != 1 || bl[0].(map[string]any)["blocklist"] != "bad hosts" {
		t.Fatalf("blocklisted: %v", bl)
	}
	if n := len(b.must("GET", "/api/net/flows?q=client.example", nil, 200)["rows"].([]any)); n != 1 {
		t.Fatalf("search: %d", n)
	}
	if n := len(b.must("GET", "/api/net/flows?proto=icmp", nil, 200)["rows"].([]any)); n != 1 {
		t.Fatalf("icmp: %d", n)
	}

	// alerts go to the timeline with the next report: the blocklist, the rate (2 MB/s in), the port
	// IANA lists misuse of
	live.Series = []proto.NetPoint{{T: tsec + 2, NetCounts: proto.NetCounts{BI: 2_000_000}}, {T: tsec + 3, NetCounts: proto.NetCounts{BI: 2_000_000}}}
	netReport(t, h, sid, 2, live, nil)
	var msgs []string
	rowsEv, _ := h.p.db.Query(`SELECT message FROM events WHERE kind = 'net_alert'`)
	for rowsEv.Next() {
		var m string
		rowsEv.Scan(&m)
		msgs = append(msgs, m)
	}
	rowsEv.Close()
	all := strings.Join(msgs, "\n")
	if !strings.Contains(all, "Blocklisted - 192.0.2.66 (bad hosts)") || !strings.Contains(all, "Busy - in") || !strings.Contains(all, "Odd port") {
		t.Fatalf("alerts: %v", msgs)
	}
	netReport(t, h, sid, 3, live, nil) // within the cooldown: no second alert
	var n int
	h.p.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'net_alert'`).Scan(&n)
	if n != len(msgs) {
		t.Fatalf("cooldown: %d alerts, then %d", len(msgs), n)
	}

	// history, counted once
	hist := b.must("GET", "/api/net/history?by=hosts&days=1", nil, 200)
	hr := hist["rows"].([]any)
	if len(hr) != 1 || hr[0].(map[string]any)["out"].(float64) != 9_000_000 {
		t.Fatalf("history hosts: %v", hr)
	}
	if hist["total"].(map[string]any)["bi"].(float64) != 4_000_000 {
		t.Fatalf("history total: %v", hist["total"])
	}
	svc := b.must("GET", "/api/net/history?by=services", nil, 200)["rows"].([]any)
	if len(svc) != 1 || svc[0].(map[string]any)["label"] != "https" {
		t.Fatalf("services: %v", svc)
	}
	b.must("GET", "/api/net/history?by=countries", nil, 200)
	b.must("GET", "/api/net/history?by=asns", nil, 200)
	if code, _, _ := b.do("GET", "/api/net/history?by=nonsense", nil); code != 400 {
		t.Fatalf("bad by: %d", code)
	}
	mins := b.must("GET", "/api/net/minutes?hours=1", nil, 200)["points"].([]any)
	if len(mins) != 1 {
		t.Fatalf("minutes: %v", mins)
	}

	// a server's own settings
	b.must("PUT", fmt.Sprintf("/api/servers/%d/netmon", sid), map[string]any{"ifaces": []string{"eth0"}, "filter": map[string]any{"protos": []string{"TCP"}, "ports": []string{"443"}}}, 200)
	st, _ = h.p.compileServer(context.Background(), sid)
	if len(st.Agent.NetMon.Ifaces) != 1 || st.Agent.NetMon.Filter.Protos[0] != "tcp" {
		t.Fatalf("server settings: %+v", st.Agent.NetMon)
	}
	for _, bad := range []map[string]any{{"ifaces": []string{"eth0/../x"}}, {"filter": map[string]any{"ports": []string{"0"}}}, {"filter": map[string]any{"protos": []string{"quic"}}}} {
		if code, _, _ := b.do("PUT", fmt.Sprintf("/api/servers/%d/netmon", sid), bad); code != 400 {
			t.Errorf("server settings %v: %d", bad, code)
		}
	}
	b.must("PUT", fmt.Sprintf("/api/servers/%d/netmon", sid), map[string]any{"off": true}, 200)
	st, _ = h.p.compileServer(context.Background(), sid)
	if st.Agent.NetMon.On {
		t.Fatal("a server left out must not be watched")
	}

	// read-only tokens read, never change
	read := b.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string)
	ro := h.bearer(read)
	ro.must("GET", "/api/net/overview", nil, 200)
	ro.must("GET", "/api/net/lists", nil, 200)
	for _, w := range []struct{ m, p string }{{"POST", "/api/net/lists"}, {"POST", "/api/net/rules"}, {"POST", "/api/net/favorites"},
		{"POST", "/api/net/captures"}, {"POST", "/api/net/imports"}, {"PUT", fmt.Sprintf("/api/servers/%d/netmon", sid)}} {
		if code, _, _ := ro.do(w.m, w.p, map[string]any{}); code != 403 {
			t.Errorf("read-only %s %s: %d", w.m, w.p, code)
		}
	}
	// nobody signed in reaches nothing
	if code, _, _ := h.browser().do("GET", "/api/net/flows", nil); code != 401 {
		t.Fatalf("anonymous: %d", code)
	}
}

func TestNetListsAndFavorites(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	l := b.must("POST", "/api/net/lists", map[string]any{"name": "one", "text": "10.0.0.1-10.0.0.4\n2001:db8::/32\n"}, 201)
	lid := id(l["id"])
	if l["count"].(float64) != 4 { // .1/32, .2/31, .4/32 and the IPv6 range
		t.Fatalf("count: %v", l)
	}
	if code, _, _ := b.do("POST", "/api/net/lists", map[string]any{"name": "empty", "text": "# nothing\n"}); code != 400 {
		t.Fatalf("empty list: %d", code)
	}
	b.must("PATCH", fmt.Sprintf("/api/net/lists/%d", lid), map[string]any{"enabled": false, "text": "1.2.3.4"}, 200)
	if ls := b.must("GET", "/api/net/lists", nil, 200); ls == nil {
		// a list answers with an array: must decodes it to nil
	}
	b.must("DELETE", fmt.Sprintf("/api/net/lists/%d", lid), nil, 200)
	b.must("DELETE", fmt.Sprintf("/api/net/lists/%d", lid), nil, 404)
	for _, bad := range []map[string]any{{"kind": "host", "value": "x"}, {"kind": "service", "value": "a b"}, {"kind": "nope", "value": "x"}} {
		if code, _, _ := b.do("POST", "/api/net/favorites", bad); code != 400 {
			t.Errorf("favourite %v: %d", bad, code)
		}
	}
	f := b.must("POST", "/api/net/favorites", map[string]any{"kind": "host", "value": "::ffff:1.2.3.4"}, 201)
	if f["value"] != "1.2.3.4" {
		t.Fatalf("favourite: %v", f)
	}
	b.must("DELETE", fmt.Sprintf("/api/net/favorites/%d", id(f["id"])), nil, 200)
}

// agentPost sends a signed, sealed request the way an agent does over HTTP.
func agentPost(t *testing.T, h *harness, sid int64, path string, plain []byte) int {
	t.Helper()
	srv, _ := h.p.serverByID(context.Background(), sid)
	keys, err := seal.Derive(srv.Secret)
	if err != nil {
		t.Fatal(err)
	}
	body := keys.Seal(path, plain)
	req, _ := http.NewRequest(http.MethodPost, h.srv.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", seal.ContentType)
	signed(req, sid, keys, body)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode
}

func pcapBytes(t *testing.T) []byte {
	var buf bytes.Buffer
	w, _ := netmon.NewPcapWriter(&buf, 96)
	pkt := make([]byte, 40)
	pkt[0], pkt[9] = 0x45, netmon.ProtoTCP
	pkt[3] = 40
	copy(pkt[12:], netip.MustParseAddr("203.0.113.5").AsSlice())
	copy(pkt[16:], netip.MustParseAddr("198.51.100.7").AsSlice())
	pkt[32], pkt[33] = 5<<4, netmon.FlagSYN
	pkt[20], pkt[21], pkt[22], pkt[23] = 0xc3, 0x50, 0x01, 0xbb // 50000 -> 443
	for i := range 5 {
		w.Write(time.Unix(1_700_000_000+int64(i), 0), pkt, 1500)
	}
	return buf.Bytes()
}

func TestNetCapturesAndImports(t *testing.T) {
	h := newHarness(t)
	b := h.browser()
	b.login("owner", "owner-password-1")
	sid := newServer(t, b, "Tokyo")
	if code, _, _ := b.do("POST", "/api/net/captures", map[string]any{"server_id": sid}); code != 409 {
		t.Fatalf("a server without the monitor: %d", code)
	}
	netReport(t, h, sid, 1, &proto.NetLive{On: true}, nil)
	h.p.db.Exec1(`UPDATE servers SET online = 1 WHERE id = ?`, sid)
	for _, bad := range []map[string]any{{"server_id": sid, "seconds": 9999}, {"server_id": sid, "snap": 10}, {"server_id": sid, "max_mb": 9999},
		{"server_id": sid, "filter": map[string]any{"hosts": []string{"nope"}}}} {
		if code, _, _ := b.do("POST", "/api/net/captures", bad); code != 400 {
			t.Errorf("capture %v: %d", bad, code)
		}
	}
	c := b.must("POST", "/api/net/captures", map[string]any{"server_id": sid, "seconds": 5, "filter": map[string]any{"ports": []string{"443"}}}, 201)
	cid := c["id"].(string)
	st, _ := h.p.compileServer(context.Background(), sid)
	found := false
	for _, a := range st.Actions {
		if a.Kind == proto.ActionNetCapture && strings.Contains(string(a.Args), cid) {
			found = true
		}
	}
	if !found {
		t.Fatalf("the server is not asked to record: %+v", st.Actions)
	}
	// the agent says how it goes, then uploads in two pieces
	netReport(t, h, sid, 2, &proto.NetLive{On: true, Captures: []proto.NetCapture{{ID: cid, State: "recording", Packets: 5}}}, nil)
	data := pcapBytes(t)
	path := proto.NetCapturePath + "?id=" + cid + "&off=0"
	if code := agentPost(t, h, sid, path, data[:30]); code != 200 {
		t.Fatalf("piece 1: %d", code)
	}
	if code := agentPost(t, h, sid, proto.NetCapturePath+"?id="+cid+"&off=999", data[30:]); code != 409 {
		t.Fatalf("a piece out of place: %d", code)
	}
	if code := agentPost(t, h, sid, proto.NetCapturePath+"?id="+cid+"&off=30&end=1", data[30:]); code != 200 {
		t.Fatalf("piece 2: %d", code)
	}
	if code := agentPost(t, h, sid, proto.NetCapturePath+"?id="+strings.Repeat("0", 32)+"&off=0", data); code != 410 {
		t.Fatalf("an unknown recording: %d", code)
	}
	b.must("GET", "/api/net/captures", nil, 200)
	got, _ := h.p.captureOf(context.Background(), &Account{ID: 1, Role: "owner"}, cid)
	if got == nil || got.State != "done" || got.Received != int64(len(data)) {
		t.Fatalf("capture: %+v", got)
	}
	code, hdr, body := b.get("/api/net/captures/" + cid + "/file")
	if code != 200 || hdr.Get("Content-Type") != "application/vnd.tcpdump.pcap" || body != string(data) {
		t.Fatalf("download: %d %v", code, hdr)
	}
	an := b.must("GET", "/api/net/captures/"+cid+"/analysis", nil, 200)
	if an["packets"].(float64) != 5 || an["flows"].([]any)[0].(map[string]any)["service"] != "https" {
		t.Fatalf("analysis: %v", an)
	}
	read := b.must("POST", "/api/tokens", map[string]any{"name": "ro", "scope": "read"}, 201)["token"].(string)
	if code, _, _ := h.bearer(read).get("/api/net/captures/" + cid + "/file"); code != 403 {
		t.Fatalf("a read-only token must not download: %d", code)
	}
	b.must("DELETE", "/api/net/captures/"+cid, nil, 200)

	// importing a file
	imp := b.raw("POST", "/api/net/imports?name=test.pcap", data, 201)
	if imp["packets"].(float64) != 5 {
		t.Fatalf("import: %v", imp)
	}
	b.raw("POST", "/api/net/imports", []byte("this is not a capture file at all"), 400)
	an = b.must("GET", "/api/net/imports/"+imp["id"].(string), nil, 200)
	if len(an["hosts"].([]any)) != 1 {
		t.Fatalf("import analysis: %v", an)
	}
	b.must("GET", "/api/net/imports/"+strings.Repeat("a", 32), nil, 404)
	b.must("DELETE", "/api/net/imports/"+imp["id"].(string), nil, 200)
}
