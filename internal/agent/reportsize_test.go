package agent

import (
	"fmt"
	"strings"
	"testing"

	"meridian/internal/proto"
)

// typicalReport is one report of a typical server, the way agents made it before 1.6.6: three
// protocols, 50 users online from 70 addresses, the connection and destination logs on, the server
// prepared by the agent, the security mode on, and the network monitor (when net) with 200
// connections a report. Values are realistic in size: real addresses, timestamps and counters.
func typicalReport(net bool) *proto.Report {
	ts := int64(1765000000)
	ms := ts * 1000
	live := &proto.Live{TS: ts,
		Sys: proto.Sys{CPU: 23.5, Load1: 0.82, Load5: 0.77, Load15: 0.69, MemTotal: 2061389824, MemUsed: 812376064,
			SwapTotal: 1073737728, SwapUsed: 52428800, DiskTotal: 42139451392, DiskUsed: 9437184000, Uptime: 1987654,
			TCP: 412, UDP: 38, RXRate: 4123456, TXRate: 4398765, DiskRead: 12288, DiskWrite: 245760},
		Cores: map[string]proto.CoreStatus{
			"xray":       {Running: true, Version: "25.10.15", PID: 1234, Since: ts - 86400},
			"hysteria-2": {Running: true, Version: "2.6.4", PID: 1301, Since: ts - 86400}},
		Ports:      []int{22, 53, 80, 443, 2053, 8443, 10085, 10086, 20001, 20002, 20003, 31000, 32000, 40000, 41000, 42000, 43000, 44000, 45000, 46000},
		Certs:      []proto.CertState{{ID: 3, Installed: strings.Repeat("ab", 32), Served: []proto.ServedCert{{Node: 2, SHA256: strings.Repeat("ab", 32)}}}},
		PanelPath:  "direct",
		PanelConn:  "websocket",
		Prepare:    &proto.Prepare{Started: ts - 90000, Finished: ts - 89900},
		Guard:      &proto.GuardStatus{KeysOnly: "on", Stopped: 0},
		Usage:      []proto.ProcUsage{{Name: "agent", CPU: 0.8, RSS: 31457280, Procs: 1}, {Name: "xray", CPU: 6.2, RSS: 94371840, Procs: 1}, {Name: "hysteria", CPU: 2.1, RSS: 41943040, Procs: 1}},
		Outbox:     &proto.OutboxStats{Writes: 17280, Bytes: 141557760, Skipped: 120, Pending: 0},
		Inventory:  &proto.Inventory{At: ts - 30},
		Policy:     &proto.PolicyStatus{At: ts - 3600},
		Fwds:       nil,
		RelayConns: 0,
	}
	for _, k := range []string{"xray", "hysteria", "nftables", "wireguard", "time", "address"} {
		live.Prepare.Steps = append(live.Prepare.Steps, proto.PrepStep{Key: k, Title: strings.ToUpper(k[:1]) + k[1:] + " 25.10.15", State: proto.PrepDone})
	}
	for i := range 5 {
		live.Guard.Banned = append(live.Guard.Banned, proto.Ban{IP: fmt.Sprintf("45.155.%d.%d", 200+i, 17+i), Until: ts + 3600, Fails: 6 + i})
	}
	for _, p := range live.Ports {
		live.Inventory.Ports = append(live.Inventory.Ports, proto.InvPort{Proto: "tcp", Port: p, Bind: "0.0.0.0", Family: "both", Service: "proxy", Program: "xray", Unit: "meridian-xray.service", UID: 998, Active: true})
	}
	batch := &proto.Batch{Seq: 123456, From: ts - 5, To: ts, NIC: proto.NICDelta{RX: 20617280, TX: 21993825}}
	addr := 0
	for u := range 50 {
		sub := int64(100 + u*7)
		nodes := []int64{int64(41 + u%3)}
		if u%5 == 0 {
			nodes = append(nodes, int64(41+(u+1)%3)) // some on two protocols
		}
		var down, up int64
		for _, n := range nodes {
			ips := []proto.OnlineIP{{IP: fmt.Sprintf("203.%d.%d.%d", 100+u%50, (u*13)%250, 10+addr%200), Since: ts - int64(300+u*17), Last: ts - int64(u%4)}}
			addr++
			if u%4 == 0 && len(nodes) == 1 { // a second device
				ips = append(ips, proto.OnlineIP{IP: fmt.Sprintf("2001:db8:%x:%x::%x", u, addr, addr), Since: ts - 120, Last: ts - 1})
				addr++
			}
			live.Online = append(live.Online, proto.OnlineUser{Sub: sub, Node: n, IPs: ips})
			nu, nd := int64(2000+u*311), int64(60000+u*7919)
			up, down = up+nu, down+nd
			live.NodeRates = append(live.NodeRates, proto.NodeRate{Sub: sub, Node: n, Up: nu, Down: nd})
			batch.Traffic = append(batch.Traffic, proto.UserTraffic{Sub: sub, Node: n, Up: nu * 5, Down: nd * 5})
			for _, ip := range ips {
				live.IPRates = append(live.IPRates, proto.IPRate{IP: ip.IP, Up: nu / int64(len(ips)), Down: nd / int64(len(ips))})
				batch.IPs = append(batch.IPs, proto.IPSeen{Sub: sub, Node: n, IP: ip.IP, First: ip.Since, Last: ts})
			}
		}
		live.Rates = append(live.Rates, proto.UserRate{Sub: sub, Up: up, Down: down})
		for d := range 2 { // destinations reached in these 5 seconds
			batch.Dests = append(batch.Dests, proto.DestSeen{Sub: sub, Node: nodes[0], Host: fmt.Sprintf("cdn%d.site%d.example.com", d, u%23), Port: 443, Net: "tcp", Conns: 2, Last: ts - 2})
		}
	}
	if net {
		live.Net = &proto.NetLive{On: true, Open: 1840, Packets: 912345678, Drops: 12, Memory: 1840 * 320, Since: ts - 86400,
			Rest: proto.NetCounts{BI: 120000, BO: 98000, PI: 300, PO: 280}}
		for s := ts - 5; s < ts; s++ {
			live.Net.Series = append(live.Net.Series, proto.NetPoint{T: s, NetCounts: proto.NetCounts{BI: 4123456, BO: 4398765, PI: 3812, PO: 3977}})
		}
		for i := range proto.NetDefaultFlows {
			live.Net.Flows = append(live.Net.Flows, proto.NetFlow{P: "tcp", L: "203.0.113.5:443", R: fmt.Sprintf("198.51.%d.%d:%d", i%250, 3+i%200, 40000+i),
				NetCounts: proto.NetCounts{BI: int64(150000 - i*500), BO: int64(2400000 - i*9000), PI: int64(900 - i*3), PO: int64(1800 - i*6)},
				Total:     proto.NetCounts{BI: int64(9000000 - i*30000), BO: int64(240000000 - i*900000), PI: int64(60000 - i*200), PO: int64(170000 - i*600)},
				First:     ms - int64(600000+i*1000), Last: ms - int64(i*7), Flags: 18, By: 2})
		}
	}
	return &proto.Report{Instance: strings.Repeat("ab", 12), Batch: batch, Live: live,
		Applied: &proto.Applied{Rev: strings.Repeat("c3", 10), OK: true, At: ts - 7200}}
}

// sizeOf is the JSON size of a report and of its parts.
func sizeOf(rep *proto.Report) (total, live, batch, net int) {
	total = len(mustJSON(rep))
	if rep.Live != nil {
		live = len(mustJSON(rep.Live))
		if rep.Live.Net != nil {
			net = len(mustJSON(rep.Live.Net))
		}
	}
	if rep.Batch != nil {
		batch = len(mustJSON(rep.Batch))
	}
	return
}

// TestReportSizes measures what a typical server's report weighs, as it was before 1.6.6 (with a 1.6.5
// panel: the LiveSlow parts left out, every device in every batch) and lean, in the steady state - nothing
// slow changed, nobody looking at the network monitor. Run with -v for the figures (docs/reports-audit.md).
func TestReportSizes(t *testing.T) {
	for _, net := range []bool{false, true} {
		// before: a 1.6.5 panel and agent, once the panel answered Same
		var old sameState
		old.delivered(proto.ReportAck{Same: "A"}, nil, true)
		old.delivered(proto.ReportAck{Same: "A"}, typicalReport(net).Live.LeaveSame(nil, digestJSON, proto.LiveSlow), true)
		before := typicalReport(net)
		now, _ := old.leave(before)
		if len(now) == 0 || before.Live.Ports != nil {
			t.Fatal("the 1.6.5 report did not leave out its slow parts")
		}
		// after: a 1.6.6 panel and agent
		var s sameState
		var p presenceLog
		ack := proto.ReportAck{Same: "A", Lean: proto.LeanReports}
		for i := range 3 { // the agent learns what the panel takes, and the panel has everything
			r := typicalReport(net)
			r.Live.TS = 0
			r.Batch.IPs = p.thin(r.Batch.IPs, 1765000000+int64(i*5)-15)
			now, full := s.leave(r)
			s.delivered(ack, now, full)
		}
		after := typicalReport(net)
		after.Live.TS = 0
		if !s.flows() && after.Live.Net != nil {
			after.Live.Net.Flows, after.Live.Net.Rest = nil, proto.NetCounts{}
		}
		after.Batch.IPs = p.thin(after.Batch.IPs, 1765000000)
		s.leave(after)

		bt, bl, bb, bn := sizeOf(before)
		at, al, ab, an := sizeOf(after)
		ips := len(mustJSON(before.Batch.IPs))
		t.Logf("devices in the batch: %d bytes a report before; after: none while they stay, all of them once a minute (%d bytes a report on average)", ips, ips/12)
		t.Logf("network monitor %v: report %d -> %d bytes (live %d -> %d, of which network %d -> %d; batch %d -> %d); every 5 s: %.1f -> %.1f KB/s, %.0f -> %.0f MB a day",
			net, bt, at, bl, al, bn, an, bb, ab, float64(bt)/5/1000, float64(at)/5/1000, float64(bt)*17280/1e6, float64(at)*17280/1e6)
		if at >= bt*3/4 {
			t.Errorf("network monitor %v: a lean report is %d bytes, before %d", net, at, bt)
		}
	}
}
