package hostfw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxText is the most text read from one command: a host with more rules than that is not understood.
const maxText = 8 << 20

// Run runs one of the reading commands below; tests replace it.
type Run func(ctx context.Context, name string, args ...string) ([]byte, error)

type capped struct {
	bytes.Buffer
}

func (c *capped) Write(b []byte) (int, error) {
	if c.Len()+len(b) > maxText {
		return 0, errors.New("too many rules")
	}
	return c.Buffer.Write(b)
}

func command(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	var out capped
	cmd.Stdout = &out
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	err = cmd.Run()
	return out.Bytes(), err
}

// iptables' own tables in nftables: read through iptables-save, which knows its extensions.
var iptablesNames = []string{"filter", "nat", "mangle", "raw", "security"}

// Read reads the host's rules (nil run: the real commands). It only lists.
func Read(ctx context.Context, run Run) *Rules {
	if run == nil {
		run = command
	}
	rs := &Rules{}
	saved := map[string]bool{} // families iptables-save told of
	for _, c := range []struct {
		names []string
		v6    int
		fam   string
	}{{[]string{"iptables-save", "iptables-legacy-save"}, 4, "ip"}, {[]string{"ip6tables-save", "ip6tables-legacy-save"}, 6, "ip6"}} {
		var last []byte
		for _, name := range c.names {
			b, err := run(ctx, name)
			if err != nil || bytes.Equal(b, last) {
				continue
			}
			last = b
			rs.Known, saved[c.fam] = true, true
			rs.tables = append(rs.tables, parseSave(string(b), c.v6)...)
		}
	}
	b, err := run(ctx, "nft", "-j", "list", "tables")
	if err != nil {
		return rs
	}
	var list struct {
		Nftables []struct {
			Table *struct{ Family, Name string } `json:"table"`
		} `json:"nftables"`
	}
	if json.Unmarshal(b, &list) != nil {
		return rs
	}
	rs.Known = true
	for _, x := range list.Nftables {
		t := x.Table
		if t == nil || !slices.Contains([]string{"ip", "ip6", "inet"}, t.Family) || strings.HasPrefix(t.Name, "meridian") ||
			(saved[t.Family] && slices.Contains(iptablesNames, t.Name)) {
			continue
		}
		b, err := run(ctx, "nft", "-j", "list", "table", t.Family, t.Name)
		if err != nil {
			rs.Known = false // a table that cannot be read may refuse anything
			return rs
		}
		rs.tables = append(rs.tables, parseNFT(b, t.Family))
	}
	return rs
}

// ---------------------------------------------------------------- iptables-save

// words splits a line of iptables-save: quotes hold a comment together.
func words(l string) []string {
	var out []string
	var b strings.Builder
	in, any := false, false
	for i := 0; i < len(l); i++ {
		switch c := l[i]; {
		case c == '\\' && in && i+1 < len(l):
			i++
			b.WriteByte(l[i])
		case c == '"':
			in, any = !in, true
		case c == ' ' && !in:
			if b.Len() > 0 || any {
				out = append(out, b.String())
			}
			b.Reset()
			any = false
		default:
			b.WriteByte(c)
		}
	}
	if b.Len() > 0 || any {
		out = append(out, b.String())
	}
	return out
}

func parseSave(text string, v6 int) []table {
	var out []table
	var cur *table
	name := ""
	for _, l := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(l, "*"):
			name = strings.TrimSpace(l[1:])
			cur = nil
			if name == "filter" || name == "nat" || name == "mangle" || name == "raw" {
				out = append(out, table{v6: v6, chains: map[string]*chain{}})
				cur = &out[len(out)-1]
			}
		case cur == nil:
		case strings.HasPrefix(l, ":"):
			f := strings.Fields(l[1:])
			if len(f) < 2 {
				continue
			}
			c := &chain{nat: name == "nat"}
			switch f[0] {
			case "INPUT":
				c.hook = "input"
			case "FORWARD":
				c.hook = "forward"
			case "PREROUTING":
				c.hook = "prerouting"
			}
			if f[1] == "DROP" {
				c.policy = "drop"
			}
			cur.chains[f[0]] = c
		case strings.HasPrefix(l, "-A "):
			f := words(l)
			if len(f) < 3 {
				continue
			}
			if c := cur.chains[f[1]]; c != nil {
				c.rules = append(c.rules, saveRule(f[2:]))
			}
		}
	}
	return out
}

// goesOnTargets do something to a connection and let the next rule look at it.
var goesOnTargets = []string{"LOG", "NFLOG", "ULOG", "MARK", "CONNMARK", "TCPMSS", "TOS", "DSCP", "CT", "NOTRACK", "SET", "CLASSIFY",
	"MASQUERADE", "SNAT", "TRACE", "CHECKSUM", "TTL", "HL", "AUDIT", "SECMARK", "CONNSECMARK", "TEE", "RATEEST", "IDLETIMER"}

func saveRule(f []string) rule {
	var r rule
	not := false
	for i := 0; i < len(f); i++ {
		arg := func() string {
			if i+1 < len(f) {
				i++
				return f[i]
			}
			return ""
		}
		neg := not
		not = false
		switch f[i] {
		case "!":
			not = true
		case "-p":
			if v := arg(); v != "all" {
				r.proto, r.protoNot = []string{v}, neg
			}
		case "-s":
			r.src, r.srcNot = append(r.src, prefix(arg())), neg
		case "-d":
			if p, err := netip.ParsePrefix(prefix(arg())); err == nil {
				r.dst, r.dstNot = append(r.dst, p), neg
			} else {
				r.maybe = true
			}
		case "-i":
			r.in, r.inNot = []string{arg()}, neg
		case "-o":
			r.out, r.outNot = []string{arg()}, neg
		case "-m":
			if m := arg(); m == "limit" || m == "hashlimit" {
				r.limited = true
			}
		case "--dport", "--dports", "--destination-port", "--destination-ports":
			r.portsNot = neg
			for _, p := range strings.Split(arg(), ",") {
				if s, ok := portSpan(p, ":"); ok {
					r.ports = append(r.ports, s)
				} else {
					r.maybe = true
				}
			}
		case "--ctstate", "--state":
			r.states, r.statesNo = strings.Split(strings.ToUpper(arg()), ","), neg
		case "--match-set":
			name, dir := arg(), arg()
			if dir == "src" {
				r.src, r.srcNot = append(r.src, "set "+name), neg
			} else {
				r.maybe = true
			}
		case "--dst-type":
			if v := arg(); v != "LOCAL" || neg {
				r.never = true // broadcast and multicast: not a connection
			}
		case "--comment", "--reject-with", "--log-prefix", "--log-level", "--nflog-prefix", "--nflog-group", "--limit", "--limit-burst",
			"--hashlimit-upto", "--hashlimit-burst", "--hashlimit-mode", "--hashlimit-name", "--hashlimit-htable-expire", "--set-mark",
			"--set-xmark", "--log-tcp-options", "--log-ip-options", "--tcp-option":
			if !strings.HasPrefix(f[i], "--log-tcp") && !strings.HasPrefix(f[i], "--log-ip") {
				_ = arg()
			}
		case "--to-destination":
			r.to = arg()
		case "-j", "-g":
			go_ := f[i] == "-g"
			switch v := arg(); {
			case v == "ACCEPT":
				r.verdict = "accept"
			case v == "DROP" || v == "REJECT":
				r.verdict = "drop"
			case v == "RETURN":
				r.verdict = "return"
			case v == "DNAT":
				r.verdict = "dnat"
			case v == "REDIRECT" || slices.Contains(goesOnTargets, v):
			default:
				r.verdict, r.target = "jump", v
				if go_ {
					r.verdict = "goto"
				}
			}
		default:
			if strings.HasPrefix(f[i], "-") {
				// a condition not known here (or a target's setting, which does not matter)
				if r.verdict == "" {
					r.maybe = true
				}
				for i+1 < len(f) && !strings.HasPrefix(f[i+1], "-") && f[i+1] != "!" {
					i++
				}
			}
		}
	}
	return r
}

func prefix(s string) string {
	if strings.Contains(s, "/") {
		return s
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return netip.PrefixFrom(a, a.BitLen()).String()
	}
	return s
}

func portSpan(s, sep string) (span, bool) {
	lo, hi, two := strings.Cut(s, sep)
	a, err := strconv.ParseUint(lo, 10, 16)
	if err != nil {
		return span{}, false
	}
	if !two {
		return span{int(a), int(a)}, true
	}
	b, err := strconv.ParseUint(hi, 10, 16)
	return span{int(a), int(b)}, err == nil
}

// ---------------------------------------------------------------- nft -j

type obj = map[string]any

func parseNFT(b []byte, fam string) table {
	t := table{chains: map[string]*chain{}}
	switch fam {
	case "ip":
		t.v6 = 4
	case "ip6":
		t.v6 = 6
	}
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return t
	}
	sets := map[string][]any{}
	for _, x := range doc.Nftables {
		for _, kind := range []string{"set", "map"} {
			var s struct {
				Name string `json:"name"`
				Elem []any  `json:"elem"`
			}
			if raw, ok := x[kind]; ok && json.Unmarshal(raw, &s) == nil {
				sets[s.Name] = s.Elem
			}
		}
		if raw, ok := x["chain"]; ok {
			var c struct{ Name, Type, Hook, Policy string }
			if json.Unmarshal(raw, &c) == nil {
				t.chains[c.Name] = &chain{hook: c.Hook, nat: c.Type == "nat", policy: c.Policy}
			}
		}
	}
	for _, x := range doc.Nftables {
		raw, ok := x["rule"]
		if !ok {
			continue
		}
		var r struct {
			Chain string `json:"chain"`
			Expr  []obj  `json:"expr"`
		}
		if json.Unmarshal(raw, &r) != nil {
			continue
		}
		if c := t.chains[r.Chain]; c != nil {
			c.rules = append(c.rules, nftRules(r.Expr, sets)...)
		}
	}
	return t
}

// nftRules reads one rule; a verdict map stands for a rule for each of its entries.
func nftRules(expr []obj, sets map[string][]any) []rule {
	var r rule
	for _, e := range expr {
		for k, v := range e {
			switch k {
			case "match":
				m, _ := v.(obj)
				r.nftMatch(m["left"], m["right"], str(m["op"]), sets)
			case "vmap":
				m, _ := v.(obj)
				var entries []any
				if d, ok := m["data"].(obj); ok {
					entries, _ = d["set"].([]any)
				} else if n, ok := strings.CutPrefix(str(m["data"]), "@"); ok {
					entries = sets[n]
				}
				var out []rule
				for _, en := range entries {
					pair, _ := en.([]any)
					if len(pair) != 2 {
						continue
					}
					x := r
					x.nftMatch(m["key"], pair[0], "==", sets)
					if vd, ok := pair[1].(obj); ok {
						for name, a := range vd {
							x.nftVerdict(name, a)
						}
					}
					out = append(out, x)
				}
				if entries == nil {
					r.maybe, r.verdict = true, "drop"
					return []rule{r}
				}
				return out
			case "limit":
				r.limited = true
			case "counter", "log", "comment", "mangle", "notrack", "ct helper", "masquerade", "snat", "redirect", "flow", "quota":
			case "xt":
				r.maybe = true
				if r.verdict == "" {
					r.verdict = "drop" // whatever it is: not understood
				}
			default:
				if !r.nftVerdict(k, v) {
					r.maybe = true
				}
			}
		}
	}
	return []rule{r}
}

func (r *rule) nftVerdict(name string, v any) bool {
	switch name {
	case "accept", "drop", "return":
		r.verdict = name
	case "reject":
		r.verdict = "drop"
	case "jump", "goto":
		m, _ := v.(obj)
		r.verdict, r.target = name, str(m["target"])
	case "dnat":
		m, _ := v.(obj)
		r.verdict, r.to = "dnat", str(m["addr"])
		if p, ok := m["port"].(float64); ok {
			if a, err := netip.ParseAddr(r.to); err == nil {
				r.to = netip.AddrPortFrom(a, uint16(p)).String()
			}
		}
	case "continue":
	default:
		return false
	}
	return true
}

func str(v any) string { s, _ := v.(string); return s }

// nftValues flattens what a match compares with: a value, a range, a network, a list, a set.
func nftValues(v any, sets map[string][]any) ([]string, bool) {
	switch x := v.(type) {
	case string:
		if n, ok := strings.CutPrefix(x, "@"); ok {
			el := sets[n]
			if len(el) == 0 || len(el) > 2000 {
				return []string{"set " + n}, true
			}
			return nftValues(el, sets)
		}
		return []string{x}, true
	case float64:
		return []string{strconv.Itoa(int(x))}, true
	case []any:
		var out []string
		for _, e := range x {
			s, ok := nftValues(e, sets)
			if !ok {
				return nil, false
			}
			out = append(out, s...)
		}
		return out, true
	case obj:
		if s, ok := x["set"]; ok {
			return nftValues(s, sets)
		}
		if e, ok := x["elem"].(obj); ok {
			return nftValues(e["val"], sets)
		}
		if p, ok := x["prefix"].(obj); ok {
			n, _ := p["len"].(float64)
			return []string{str(p["addr"]) + "/" + strconv.Itoa(int(n))}, true
		}
		if g, ok := x["range"].([]any); ok && len(g) == 2 {
			a, ok1 := nftValues(g[0], sets)
			b, ok2 := nftValues(g[1], sets)
			if ok1 && ok2 && len(a) == 1 && len(b) == 1 {
				return []string{a[0] + "-" + b[0]}, true
			}
		}
	}
	return nil, false
}

var nftProtos = map[string]string{"6": "tcp", "17": "udp"}

func (r *rule) nftMatch(left, right any, op string, sets map[string][]any) {
	l, _ := left.(obj)
	vals, ok := nftValues(right, sets)
	if !ok {
		r.maybe = true
		return
	}
	not := op == "!="
	switch {
	case l["meta"] != nil:
		m, _ := l["meta"].(obj)
		switch str(m["key"]) {
		case "iifname", "iif":
			r.in, r.inNot = vals, not
		case "oifname", "oif":
			r.out, r.outNot = vals, not
		case "l4proto":
			for i, v := range vals {
				if p := nftProtos[v]; p != "" {
					vals[i] = p
				}
			}
			r.proto, r.protoNot = vals, not
		case "nfproto", "protocol":
			four := slices.ContainsFunc(vals, func(s string) bool { return s == "ipv4" || s == "ip" })
			six := slices.ContainsFunc(vals, func(s string) bool { return s == "ipv6" || s == "ip6" })
			if four != six {
				r.v6 = 6
				if four != not {
					r.v6 = 4
				}
			}
		default:
			r.maybe = true
		}
	case l["ct"] != nil:
		m, _ := l["ct"].(obj)
		if str(m["key"]) != "state" {
			r.maybe = true // "status dnat", marks ...
			return
		}
		for i := range vals {
			vals[i] = strings.ToUpper(vals[i])
		}
		r.states, r.statesNo = vals, not
	case l["payload"] != nil:
		m, _ := l["payload"].(obj)
		pr, field := str(m["protocol"]), str(m["field"])
		switch {
		case field == "dport" && (pr == "tcp" || pr == "udp" || pr == "th"):
			if pr != "th" {
				r.proto = []string{pr}
			}
			r.portsNot = not
			for _, v := range vals {
				if s, ok := portSpan(v, "-"); ok {
					r.ports = append(r.ports, s)
				} else {
					r.maybe = true
				}
			}
		case field == "saddr" && (pr == "ip" || pr == "ip6"):
			r.family(pr)
			for _, v := range vals {
				r.src = append(r.src, prefix(v))
			}
			r.srcNot = not
		case field == "daddr" && (pr == "ip" || pr == "ip6"):
			r.family(pr)
			r.dstNot = not
			for _, v := range vals {
				if p, err := netip.ParsePrefix(prefix(v)); err == nil {
					r.dst = append(r.dst, p)
				} else {
					r.maybe = true
				}
			}
		case pr == "icmp" || pr == "icmpv6":
			r.never = true
		default:
			r.maybe = true
		}
	default:
		r.maybe = true
	}
}

func (r *rule) family(pr string) {
	r.v6 = 4
	if pr == "ip6" {
		r.v6 = 6
	}
}

// ReadText reads iptables-save's text for IPv4 alone (tests of other packages).
func ReadText(text string) *Rules {
	return &Rules{Known: true, tables: parseSave(text, 4)}
}
