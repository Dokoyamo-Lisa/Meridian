package hostfw

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
)

func rules(t *testing.T, out map[string]string) *Rules {
	t.Helper()
	return Read(context.Background(), func(_ context.Context, name string, args ...string) ([]byte, error) {
		s, ok := out[strings.TrimSpace(name+" "+strings.Join(args, " "))]
		if !ok {
			return nil, errors.New("not installed")
		}
		return []byte(s), nil
	})
}

func want(t *testing.T, rs *Rules, q Question, state string, from ...string) {
	t.Helper()
	if a := rs.Who(q); a.State != state || fmt.Sprint(a.From) != fmt.Sprint(from) {
		t.Errorf("%s/%d (v6 %v, forward %v): %s %v, want %s %v", q.Proto, q.Port, q.V6, q.Forward, a.State, a.From, state, from)
	}
}

const ufw = `*nat
:PREROUTING ACCEPT [0:0]
:DOCKER - [0:0]
-A PREROUTING -m addrtype --dst-type LOCAL -j DOCKER
-A DOCKER ! -i docker0 -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.2:80
-A DOCKER -d 127.0.0.1/32 ! -i docker0 -p tcp -m tcp --dport 9090 -j DNAT --to-destination 172.17.0.3:90
COMMIT
*filter
:INPUT DROP [0:0]
:FORWARD DROP [0:0]
:DOCKER - [0:0]
:DOCKER-USER - [0:0]
:ufw-before-input - [0:0]
:ufw-user-input - [0:0]
:ufw-skip - [0:0]
-A INPUT -j ufw-before-input
-A INPUT -j ufw-user-input
-A ufw-before-input -i lo -j ACCEPT
-A ufw-before-input -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
-A ufw-before-input -m conntrack --ctstate INVALID -m limit --limit 3/min --limit-burst 10 -j LOG --log-prefix "[UFW BLOCK] "
-A ufw-before-input -m conntrack --ctstate INVALID -j DROP
-A ufw-before-input -p icmp -m icmp --icmp-type 8 -j ACCEPT
-A ufw-before-input -p udp -m udp --sport 67 --dport 68 -j ACCEPT
-A ufw-user-input -s 203.0.113.0/24 -p tcp -m tcp --dport 22 -j ACCEPT
-A ufw-user-input -p tcp -m multiport --dports 80,443,8000:8010 -m comment --comment "web \"and\" more" -j ACCEPT
-A ufw-user-input -p tcp -m tcp --dport 25 -m string --string x --algo bm -j ACCEPT
-A FORWARD -j DOCKER-USER
-A FORWARD -o docker0 -j DOCKER
-A FORWARD -i docker0 ! -o docker0 -j ACCEPT
-A DOCKER -d 172.17.0.2/32 ! -i docker0 -o docker0 -p tcp -m tcp --dport 80 -j ACCEPT
-A DOCKER-USER -j RETURN
COMMIT
`

// TestUFWAndDocker: ufw keeps the host's own ports - and a container's published port passes it by.
func TestUFWAndDocker(t *testing.T) {
	rs := rules(t, map[string]string{"iptables-save": ufw, "ip6tables-save": "*filter\n:INPUT ACCEPT [0:0]\nCOMMIT\n"})
	eth := func(p string, port int) Question { return Question{Proto: p, Port: port, In: "eth0"} }
	want(t, rs, eth("tcp", 22), Some, "203.0.113.0/24")
	want(t, rs, eth("tcp", 443), Open)
	want(t, rs, eth("tcp", 8005), Open)
	want(t, rs, eth("tcp", 8080), Closed)
	want(t, rs, eth("udp", 443), Closed)
	want(t, rs, eth("udp", 68), Unknown)
	want(t, rs, eth("tcp", 25), Unknown)
	want(t, rs, Question{Proto: "tcp", Port: 8080, V6: true, In: "eth0"}, Open)
	want(t, rs, Question{Proto: "tcp", Port: 80, In: "eth0", Out: "docker0", Forward: true, Dst: netip.MustParseAddr("172.17.0.2")}, Open)
	want(t, rs, Question{Proto: "tcp", Port: 90, In: "eth0", Out: "docker0", Forward: true, Dst: netip.MustParseAddr("172.17.0.3")}, Closed)
	if p := rs.Published(); len(p) != 1 || p[0].Port != 8080 || p[0].To.String() != "172.17.0.2:80" {
		t.Errorf("published: %+v", p)
	}
}

// TestNFTables: a hand-written ruleset and firewalld's kind: sets, verdict maps, chains jumped to, two
// tables that both have a say. Rosélune's own tables are not asked.
func TestNFTables(t *testing.T) {
	m := func(l, r string) string { return `{"match":{"op":"==","left":` + l + `,"right":` + r + `}}` }
	dport := func(p string) string { return `{"payload":{"protocol":"` + p + `","field":"dport"}}` }
	rule := func(ch string, e ...string) string {
		return `{"rule":{"family":"inet","table":"filter","chain":"` + ch + `","expr":[` + strings.Join(e, ",") + `]}}`
	}
	doc := `{"nftables":[{"metainfo":{}},
	{"set":{"name":"admins","elem":["198.51.100.7",{"prefix":{"addr":"10.0.0.0","len":8}}]}},{"set":{"name":"empty"}},
	{"chain":{"name":"input","type":"filter","hook":"input","policy":"drop"}},{"chain":{"name":"web"}},
	{"chain":{"name":"pre","type":"nat","hook":"prerouting","policy":"accept"}},` + strings.Join([]string{
		rule("input", m(`{"ct":{"key":"state"}}`, `["established","related"]`), `{"accept":null}`),
		rule("input", `{"vmap":{"key":{"meta":{"key":"iifname"}},"data":{"set":[["lo",{"accept":null}],["eth0",{"jump":{"target":"web"}}]]}}}`),
		rule("input", m(`{"payload":{"protocol":"ip","field":"saddr"}}`, `"@admins"`), m(dport("tcp"), `22`), `{"counter":{"packets":0,"bytes":0}}`, `{"accept":null}`),
		rule("input", m(`{"payload":{"protocol":"ip","field":"saddr"}}`, `"@empty"`), m(dport("tcp"), `23`), `{"accept":null}`),
		rule("input", m(dport("udp"), `{"range":[5000,5010]}`), `{"accept":null}`),
		rule("input", m(`{"fib":{}}`, `"x"`), m(dport("tcp"), `99`), `{"accept":null}`),
		rule("input", `{"reject":{"type":"icmpx"}}`),
		rule("web", m(dport("tcp"), `{"set":[80,443]}`), `{"accept":null}`),
		rule("pre", m(dport("tcp"), `2222`), `{"dnat":{"family":"ip","addr":"172.20.0.5","port":22}}`),
	}, ",") + `]}`
	second := `{"nftables":[{"chain":{"name":"f","type":"filter","hook":"input","policy":"accept"}},
	{"rule":{"chain":"f","expr":[` + m(dport("tcp"), `443`) + `,` + `{"match":{"op":"!=","left":{"payload":{"protocol":"ip","field":"saddr"}},"right":{"prefix":{"addr":"192.0.2.0","len":24}}}},{"drop":null}]}}]}`
	rs := rules(t, map[string]string{
		"nft -j list tables":            `{"nftables":[{"table":{"family":"inet","name":"filter"}},{"table":{"family":"inet","name":"meridian"}},{"table":{"family":"inet","name":"more"}}]}`,
		"nft -j list table inet filter": doc, "nft -j list table inet more": second})
	q := func(p string, port int) Question { return Question{Proto: p, Port: port, In: "eth0"} }
	want(t, rs, q("tcp", 80), Open)
	want(t, rs, q("tcp", 443), Some, "192.0.2.0/24")
	want(t, rs, q("tcp", 22), Some, "10.0.0.0/8", "198.51.100.7/32")
	want(t, rs, q("tcp", 23), Some, "set empty")
	want(t, rs, q("udp", 5003), Open)
	want(t, rs, q("tcp", 99), Unknown)
	want(t, rs, q("tcp", 3306), Closed)
	want(t, rs, Question{Proto: "tcp", Port: 22, V6: true, In: "eth0"}, Closed)
	if p := rs.Published(); len(p) != 1 || p[0].To.String() != "172.20.0.5:22" {
		t.Errorf("published: %+v", p)
	}
	if a := rules(t, nil).Who(q("tcp", 80)); a.State != Unknown {
		t.Errorf("no tool to read them with: %+v", a)
	}
	if a := Widest(Answer{State: Closed}, Answer{State: Some, From: []string{"b"}}, Answer{State: Some, From: []string{"a", "b"}}); a.State != Some || fmt.Sprint(a.From) != "[a b]" {
		t.Errorf("widest: %+v", a)
	}
}

// FuzzRules: whatever the tools print, reading it neither fails nor loops.
func FuzzRules(f *testing.F) {
	f.Add(ufw, `{"nftables":[]}`)
	f.Fuzz(func(_ *testing.T, a, b string) {
		rs := &Rules{Known: true, tables: append(parseSave(a, 4), parseNFT([]byte(b), "inet"))}
		rs.Who(Question{Proto: "tcp", Port: 22, In: "eth0"})
		rs.Published()
	})
}
