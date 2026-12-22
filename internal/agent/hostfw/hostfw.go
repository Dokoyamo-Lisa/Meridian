// Package hostfw reads the firewall rules others set up on this host - ufw, firewalld, Docker, rules
// written by hand, through iptables or nftables - and says who they let reach a port. It answers for one
// question only: a new connection from an address on the internet. It never changes a rule. Rosélune's own
// tables are left out: the panel knows what they do.
//
// A listening socket says that a program waits; whether anybody reaches it is another matter: the
// host's rules may refuse everyone - or a container's published port may pass them by (Docker's
// forwards never see the rules for the host's own ports, which is what ufw writes).
//
// Rules it does not understand make the answer "unknown", never a guess.
package hostfw

import (
	"net/netip"
	"slices"
	"strings"
)

// What the rules say about a port.
const (
	Open    = "open"    // anyone may connect
	Some    = "some"    // only the addresses in From
	Closed  = "closed"  // nobody from outside
	Unknown = "unknown" // the rules could not be read, or not be understood
)

// Answer is what the host's rules say about one port.
type Answer struct {
	State string
	From  []string // Some: networks and named sets
}

// Question is a new connection from the internet, as the rules see it.
type Question struct {
	Proto   string // tcp | udp
	Port    int
	V6      bool
	Dst     netip.Addr // a forwarded connection's target (invalid: this host)
	In, Out string     // the interface it comes in by, and a forwarded one leaves by ("" = not known)
	Forward bool       // passed on (a container's published port), not taken by the host itself
}

type span struct{ lo, hi int }

// rule is one rule in the few terms the question needs.
type rule struct {
	v6       int // 0 both, 4, 6
	proto    []string
	protoNot bool
	ports    []span
	portsNot bool
	src      []string // networks or "set <name>"
	srcNot   bool
	dst      []netip.Prefix
	dstNot   bool
	in, out  []string
	inNot    bool
	outNot   bool
	states   []string // connection states (NEW, ESTABLISHED ...), upper case
	statesNo bool
	never    bool   // needs something a new connection from outside cannot have
	maybe    bool   // has a condition not understood
	limited  bool   // only up to a rate: enough to accept, not enough to refuse
	verdict  string // accept | drop | jump | goto | return | dnat | ""
	target   string // the chain
	to       string // dnat: addr:port, addr or :port
}

type chain struct {
	hook   string // input | forward | prerouting ("" = only jumped to)
	nat    bool
	policy string // accept | drop
	rules  []rule
}

type table struct {
	v6     int // 4, 6 or 0 (inet)
	chains map[string]*chain
}

// Rules are the host's rules, as Read found them.
type Rules struct {
	tables []table
	Known  bool // they could be read
}

type tri int

const (
	no tri = iota
	maybe
	some // for some sources only (rule.src)
	yes
)

func ifaceIs(names []string, name string) tri {
	for _, n := range names {
		if p, ok := strings.CutSuffix(n, "+"); ok && strings.HasPrefix(name, p) {
			return yes
		}
		if p, ok := strings.CutSuffix(n, "*"); ok && strings.HasPrefix(name, p) {
			return yes
		}
		if n == name {
			return yes
		}
	}
	return no
}

func (r *rule) match(q Question) tri {
	fam := 4
	if q.V6 {
		fam = 6
	}
	if r.never || (r.v6 != 0 && r.v6 != fam) {
		return no
	}
	if len(r.proto) > 0 && slices.Contains(r.proto, q.Proto) == r.protoNot {
		return no
	}
	if len(r.ports) > 0 && slices.ContainsFunc(r.ports, func(s span) bool { return q.Port >= s.lo && q.Port <= s.hi }) == r.portsNot {
		return no
	}
	if len(r.states) > 0 && slices.Contains(r.states, "NEW") == r.statesNo {
		return no
	}
	unsure := r.maybe
	for _, i := range []struct {
		names []string
		not   bool
		name  string
	}{{r.in, r.inNot, q.In}, {r.out, r.outNot, q.Out}} {
		if len(i.names) == 0 {
			continue
		}
		if i.name == "" {
			// the way out is not known; loopback is never the way in from outside
			if len(i.names) == 1 && i.names[0] == "lo" {
				if i.not {
					continue
				}
				return no
			}
			unsure = true
			continue
		}
		if (ifaceIs(i.names, i.name) == yes) == i.not {
			return no
		}
	}
	if len(r.dst) > 0 {
		switch {
		case q.Dst.IsValid():
			if slices.ContainsFunc(r.dst, func(p netip.Prefix) bool { return p.Contains(q.Dst) }) == r.dstNot {
				return no
			}
		case slices.ContainsFunc(r.dst, func(p netip.Prefix) bool { return p.Bits() == 0 }):
		default:
			unsure = true // one of the host's addresses, or not
		}
	}
	if unsure {
		return maybe
	}
	if len(r.src) > 0 && !slices.ContainsFunc(r.src, everyone) {
		return some
	}
	if len(r.src) > 0 && r.srcNot {
		return no // everyone but everyone
	}
	return yes
}

func everyone(s string) bool { return s == "0.0.0.0/0" || s == "::/0" }

// walk is one way through a table's chains.
type walk struct {
	t      *table
	q      Question
	from   []string // sources let in before the end
	only   []string // sources that are left, when a rule turned everyone else away
	unsure bool
	steps  int
}

const (
	goesOn = iota
	accepted
	refused
)

func (w *walk) chain(name string, depth int) int {
	c := w.t.chains[name]
	if c == nil || depth > 16 {
		w.unsure = true
		return goesOn
	}
	for i := range c.rules {
		if w.steps++; w.steps > 50000 {
			w.unsure = true
			return goesOn
		}
		r := &c.rules[i]
		if r.verdict == "" || r.verdict == "dnat" {
			continue
		}
		m := r.match(w.q)
		if r.limited && r.verdict == "drop" {
			continue // turns away what comes too fast
		}
		switch m {
		case no:
		case maybe:
			w.unsure = true
		case some:
			switch r.verdict {
			case "accept":
				if r.srcNot {
					return accepted // everyone but a few
				}
				w.from = append(w.from, r.src...)
			case "drop":
				if r.srcNot { // everyone but these is turned away
					w.only = r.src
				}
			case "jump", "goto":
				sub := &walk{t: w.t, q: w.q, steps: w.steps}
				end := sub.chain(r.target, depth+1)
				w.steps, w.unsure = sub.steps, w.unsure || sub.unsure
				if r.srcNot {
					if end != goesOn {
						return end
					}
				} else if end == accepted {
					w.from = append(w.from, r.src...)
				}
				w.from = append(w.from, sub.from...)
			}
		case yes:
			switch r.verdict {
			case "accept":
				return accepted
			case "drop":
				return refused
			case "return":
				return goesOn
			case "jump":
				if end := w.chain(r.target, depth+1); end != goesOn {
					return end
				}
			case "goto":
				return w.chain(r.target, depth+1)
			}
		}
	}
	return goesOn
}

// Who says whom the rules let connect.
func (rs *Rules) Who(q Question) Answer {
	if rs == nil || !rs.Known {
		return Answer{State: Unknown}
	}
	hook := "input"
	if q.Forward {
		hook = "forward"
	}
	out := Answer{State: Open}
	for i := range rs.tables {
		t := &rs.tables[i]
		if (t.v6 == 4 && q.V6) || (t.v6 == 6 && !q.V6) {
			continue
		}
		for name, c := range t.chains {
			if c.hook != hook || c.nat {
				continue
			}
			w := &walk{t: t, q: q}
			end := w.chain(name, 0)
			if end == goesOn && c.policy == "drop" {
				end = refused
			}
			a := Answer{State: Open}
			switch {
			case w.unsure:
				a.State = Unknown
			case end == refused && len(w.from) > 0:
				a = Answer{State: Some, From: w.from}
			case end == refused:
				a.State = Closed
			case len(w.only) > 0:
				a = Answer{State: Some, From: w.only}
			}
			out = both(out, a) // a connection must pass every chain
		}
	}
	slices.Sort(out.From)
	out.From = slices.Compact(out.From)
	return out
}

// both is what two chains say together.
func both(a, b Answer) Answer {
	switch {
	case a.State == Closed || b.State == Closed:
		return Answer{State: Closed}
	case a.State == Unknown || b.State == Unknown:
		return Answer{State: Unknown}
	case a.State == Open:
		return b
	case b.State == Open:
		return a
	}
	var from []string
	for _, x := range a.From {
		if slices.Contains(b.From, x) {
			from = append(from, x)
		}
	}
	if len(from) == 0 {
		return Answer{State: Unknown}
	}
	return Answer{State: Some, From: from}
}

// Widest is what holds for a port that several questions stand for (its address families).
func Widest(as ...Answer) Answer {
	rank := map[string]int{Closed: 0, Some: 1, Unknown: 2, Open: 3}
	out := Answer{State: Closed}
	for _, a := range as {
		if a.State == Some && out.State == Some {
			out.From = append(out.From, a.From...)
			continue
		}
		if rank[a.State] > rank[out.State] {
			out = Answer{State: a.State, From: slices.Clone(a.From)}
		}
	}
	slices.Sort(out.From)
	out.From = slices.Compact(out.From)
	return out
}

// Published is a port the host passes on to another address - a container's, mostly - without a socket
// of its own (a DNAT rule).
type Published struct {
	Proto string
	Port  int // on the host
	V6    bool
	To    netip.AddrPort
}

// maxPublished is the most forwarded ports listed.
const maxPublished = 512

// Published lists the ports that rules pass on to other addresses.
func (rs *Rules) Published() []Published {
	if rs == nil {
		return nil
	}
	var out []Published
	for i := range rs.tables {
		t := &rs.tables[i]
		seen := map[string]bool{}
		var visit func(name string, depth int)
		visit = func(name string, depth int) {
			c := t.chains[name]
			if c == nil || seen[name] || depth > 16 {
				return
			}
			seen[name] = true
			for _, r := range c.rules {
				if r.verdict == "jump" || r.verdict == "goto" {
					visit(r.target, depth+1)
				}
				if r.verdict != "dnat" || r.never || len(r.ports) == 0 || r.portsNot || len(r.proto) == 0 || r.protoNot {
					continue
				}
				if slices.ContainsFunc(r.dst, func(p netip.Prefix) bool { return p.Addr().IsLoopback() }) {
					continue // published on this server's loopback only
				}
				for _, s := range r.ports {
					for port := s.lo; port <= s.hi && len(out) < maxPublished; port++ {
						to, ok := target(r.to, port)
						if !ok || to.Addr().IsLoopback() {
							continue
						}
						for _, pr := range r.proto {
							if pr == "tcp" || pr == "udp" {
								out = append(out, Published{Proto: pr, Port: port, V6: to.Addr().Is6(), To: to})
							}
						}
					}
				}
			}
		}
		for name, c := range t.chains {
			if c.nat && c.hook == "prerouting" {
				visit(name, 0)
			}
		}
	}
	slices.SortFunc(out, func(a, b Published) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return strings.Compare(a.Proto+a.To.String(), b.Proto+b.To.String())
	})
	return slices.Compact(out)
}

// target reads where a DNAT rule sends a connection to port.
func target(s string, port int) (netip.AddrPort, bool) {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap, true
	}
	if a, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil {
		return netip.AddrPortFrom(a, uint16(port)), true //nolint:gosec // a port of a rule: 1 to 65535
	}
	return netip.AddrPort{}, false
}
