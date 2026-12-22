package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"meridian/internal/proto"
)

// Who may reach a server: the IP allowlist (allowlist.go), users registering their addresses
// (userips.go) and the port policy (policy.go), seen together - one summary per server for the lists,
// alerts and notifications when the policy cannot do what it was set to, and the steps that save the
// supervisor clicks: the usual approvals in one go, approvals copied to other servers, one entry on
// several servers at once. Everything that changes something is a browser's, after a confirmation.

// ---------------------------------------------------------------- trials

// trialSeconds is how long a trial runs before it ends by itself, unless kept: the allowlist's and
// the port policy's.
const trialSeconds = 10 * 60

// trialUntil is when a trial of something turned on now ends: a new one when it was off or its trial
// is over, the running one otherwise (kept: 0).
func trialUntil(wasOn bool, until int64) int64 {
	if !wasOn || trialOver(until) {
		return now() + trialSeconds
	}
	return until
}

// trialOver: a trial that ran out (0 = none, or kept).
func trialOver(until int64) bool { return until > 0 && now() >= until }

// ---------------------------------------------------------------- the server from the path

// pathServer is the server named by {id}, the account's own (or shared with it).
func (p *Panel) pathServer(r *http.Request, a *Account) (*Server, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return p.ownServer(r.Context(), a, id)
}

// ---------------------------------------------------------------- the summary

// serverAccess says at a glance who may reach a server.
type serverAccess struct {
	Policy    string `json:"policy" doc:"The port policy: off, trial (it ends by itself unless kept) or on"`
	Applied   bool   `json:"applied" doc:"The server applied the port policy the panel sends"`
	Problem   string `json:"problem" doc:"What is wrong with the port policy on the server now (empty: nothing)"`
	Allowlist string `json:"allowlist" doc:"The IP allowlist: off, trial or on"`
	Shell     string `json:"shell" doc:"The turtle shell - its own ports let in only your other servers and the panel: off, trial or on"`
	Users     bool   `json:"users" doc:"Its protocols let in only the addresses users registered"`
}

func stateWord(on bool, until int64) string {
	switch {
	case !on || trialOver(until):
		return "off"
	case until > 0:
		return "trial"
	}
	return "on"
}

// accessOf summarizes a server's access from what is stored and what its agent last reported.
func (p *Panel) accessOf(s *Server) serverAccess {
	v := serverAccess{Policy: "off", Allowlist: "off", Shell: "off"}
	if sa := s.Allowlist; sa != nil {
		v.Allowlist, v.Shell, v.Users = stateWord(sa.On, sa.Until), stateWord(sa.Shell, sa.ShellUntil), sa.Users
	}
	if sp := s.Policy; sp != nil {
		v.Policy = stateWord(sp.On, sp.Until)
	}
	if v.Policy == "off" {
		return v
	}
	if c := p.hub.get(s.ID); c != nil && c.state.Policy != nil {
		if ls := p.live.get(s.ID); ls != nil && ls.Live.Policy != nil {
			ps := ls.Live.Policy
			v.Applied = ps.Rev == c.state.Policy.Rev && ps.Error == ""
		}
	}
	if problems := p.policyProblems(s); len(problems) > 0 {
		v.Problem = problems[0]
	}
	return v
}

// policyProblems are what keeps a server's port policy from doing what it was set to, as its agent
// last reported it: an error applying it, the hold of a boot that does not end, approved ports another
// program serves now.
func (p *Panel) policyProblems(s *Server) []string {
	if !s.policyOn() || !s.Online {
		return nil
	}
	ls := p.live.get(s.ID)
	if ls == nil || ls.Live.Policy == nil {
		return nil
	}
	ps := ls.Live.Policy
	var out []string
	if ps.Error != "" {
		out = append(out, "the port policy was not applied: "+firstLine(ps.Error))
	}
	if ps.Hold && now()-ps.At > 120 {
		out = append(out, "it holds every new connection since it restarted - its agent has not applied the port policy")
	}
	for _, x := range ps.Ports {
		if !x.Allowed && strings.HasPrefix(x.Why, "now served by") {
			out = append(out, fmt.Sprintf("%s is closed: %s - approve it again if that is expected", x.Key, x.Why))
		}
	}
	return out
}

// policyAlerts are policyProblems as alerts.
func (p *Panel) policyAlerts(s *Server) []alert {
	var out []alert
	for _, msg := range p.policyProblems(s) {
		kind := "port_closed"
		if strings.HasPrefix(msg, "the port policy") || strings.HasPrefix(msg, "it holds") {
			kind = "policy_failed"
		}
		out = append(out, alert{Level: "warn", Kind: kind, ServerID: s.ID, Message: s.Name + ": " + msg})
	}
	return out
}

// policyEvents records, as events (and so notifications), what changed for the worse in a server's
// port policy between two reports: it could not be applied, or an approved port closed because another
// program serves it now. A panel that just started (no report before) records nothing.
func (p *Panel) policyEvents(srv *Server, before, after *proto.PolicyStatus) {
	if before == nil || after == nil || !srv.policyOn() {
		return
	}
	if after.Error != "" && after.Error != before.Error {
		p.event(srv.AccountID, "warn", "policy_failed", srv.ID, 0, 0, fmt.Sprintf("%s did not apply its port policy: %s", srv.Name, firstLine(after.Error)), nil)
	}
	was := map[string]bool{}
	for _, x := range before.Ports {
		was[x.Key] = x.Allowed
	}
	for _, x := range after.Ports {
		if !x.Allowed && was[x.Key] && strings.HasPrefix(x.Why, "now served by") {
			p.event(srv.AccountID, "warn", "port_closed", srv.ID, 0, 0, fmt.Sprintf("%s on %s closed: %s. Approve it again on the server's page if that is expected", x.Key, srv.Name, x.Why), nil)
		}
	}
}

// ---------------------------------------------------------------- approvals from the inventory

// freshInventory is the server's inventory when it is recent enough to approve from.
func (p *Panel) freshInventory(s *Server) (*proto.Inventory, error) {
	ls := p.live.get(s.ID)
	if !s.Online || ls == nil || ls.Live.Inventory == nil || now()-ls.Live.Inventory.At > policyStale {
		return nil, errStatus(http.StatusConflict, fmt.Sprintf("%s has not reported what listens lately - approve ports while it is online", s.Name))
	}
	return ls.Live.Inventory, nil
}

// servedBy is what serves proto/port now - one program (in one unit, as one user) - or why nothing
// can be approved there.
func servedBy(inv *proto.Inventory, protocol string, port int) (proto.InvPort, string) {
	var rows []proto.InvPort
	for _, ip := range inv.Ports {
		if ip.Proto == protocol && ip.Port == port && ip.Active {
			rows = append(rows, ip)
		}
	}
	k := proto.PortKey(protocol, port)
	if len(rows) == 0 {
		return proto.InvPort{}, "nothing serves " + k + " now - start its program first"
	}
	for _, x := range rows[1:] {
		if x.Program != rows[0].Program || x.Unit != rows[0].Unit || x.UID != rows[0].UID {
			return proto.InvPort{}, fmt.Sprintf("two programs serve %s (%s and %s) - stop one first", k, rows[0].Program, x.Program)
		}
	}
	if rows[0].Program == "" || rows[0].Program == "unknown" {
		return proto.InvPort{}, "the agent could not tell which program serves " + k + " - wait for its next report"
	}
	return rows[0], ""
}

func approvalOf(ip proto.InvPort, access, by string) PolicyApproval {
	return PolicyApproval{Proto: ip.Proto, Port: ip.Port, Access: access, Service: ip.Service, Program: ip.Program, Unit: ip.Unit,
		UID: ip.UID, At: now(), By: by}
}

// setApproval puts an approval in a policy (replacing the port's).
func setApproval(sp *ServerPolicy, ap PolicyApproval) error {
	if i := slices.IndexFunc(sp.Ports, func(x PolicyApproval) bool { return x.key() == ap.key() }); i >= 0 {
		sp.Ports[i] = ap
		return nil
	}
	if len(sp.Ports) >= proto.PolicyMaxPorts {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("approve up to %d ports per server", proto.PolicyMaxPorts))
	}
	sp.Ports = append(sp.Ports, ap)
	return nil
}

func policyOf(s *Server) ServerPolicy {
	next := ServerPolicy{Ports: []PolicyApproval{}}
	if s.Policy != nil {
		next = *s.Policy
		next.Ports = slices.Clone(s.Policy.Ports)
	}
	return next
}

// recommendedAccess is who usually may reach a port of this kind: the supervisor's entries for SSH;
// everyone (or the users' registered addresses, where users must register) for what Rosélune serves
// and for the panel; nothing for the rest, which the supervisor decides about.
func recommendedAccess(s *Server, service string) string {
	switch service {
	case "ssh":
		return proto.PolicyEntries
	case "proxy", "wireguard", "forward":
		if s.Allowlist != nil && s.Allowlist.Users {
			return proto.PolicyUsers
		}
		return proto.PolicyOpen
	case "panel":
		return proto.PolicyOpen
	}
	return ""
}

type policyStepInput struct {
	Confirm bool `json:"confirm" doc:"Must be true"`
}

type policyStepOutput struct {
	Approved []string    `json:"approved" doc:"What was approved, as port: who may connect"`
	Left     []string    `json:"left" doc:"What was left for you to decide, and why"`
	Policy   *policyView `json:"policy"`
}

// apiPolicyRecommended approves the usual ports in one go (browser only): SSH for the entries, the
// protocols, WireGuard, forwards and the panel for everyone (the users' registered addresses where
// users must register). Ports approved already and anything else stay as they are.
func (p *Panel) apiPolicyRecommended(w http.ResponseWriter, r *http.Request, a *Account) error {
	s, err := p.pathServer(r, a)
	if err != nil {
		return err
	}
	var in policyStepInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm first (confirm: true)")
	}
	if err := ownerOnly(s, "its port policy"); err != nil {
		return err
	}
	inv, err := p.freshInventory(s)
	if err != nil {
		return err
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	next := policyOf(s)
	out := policyStepOutput{Approved: []string{}, Left: []string{}}
	seen := map[string]bool{}
	for _, ip := range inv.Ports {
		k := proto.PortKey(ip.Proto, ip.Port)
		if seen[k] || !ip.Active {
			continue
		}
		seen[k] = true
		if slices.ContainsFunc(next.Ports, func(x PolicyApproval) bool { return x.key() == k }) {
			continue // the supervisor's own choice stays
		}
		access := recommendedAccess(s, ip.Service)
		if access == "" {
			if ip.Service != "relay" {
				out.Left = append(out.Left, fmt.Sprintf("%s (%s): yours to decide", k, nz(ip.Program, "unknown")))
			}
			continue
		}
		row, why := servedBy(inv, ip.Proto, ip.Port)
		if why != "" {
			out.Left = append(out.Left, why)
			continue
		}
		if err := setApproval(&next, approvalOf(row, access, a.Username)); err != nil {
			return err
		}
		out.Approved = append(out.Approved, k+": "+accessWords(access))
	}
	if len(out.Approved) > 0 {
		if s.policyOn() {
			if err := p.policyKeepsYouIn(r, s, next.Ports); err != nil {
				return err
			}
		}
		next.At, next.By = now(), a.Username
		if err := p.savePolicy(s, &next); err != nil {
			return err
		}
		p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s approved the usual ports on %s: %s", a.Username, s.Name, strings.Join(out.Approved, "; ")), nil)
		p.touchServers(s.ID)
	}
	fresh, err := p.serverByID(r.Context(), s.ID)
	if err != nil {
		return err
	}
	if out.Policy, err = p.policyView(r.Context(), r, fresh); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type policyCopyInput struct {
	From    int64   `json:"from" doc:"The server whose approvals are copied"`
	To      []int64 `json:"to" doc:"The servers they are copied to"`
	Confirm bool    `json:"confirm" doc:"Must be true"`
}

type policyCopyResult struct {
	ServerID int64    `json:"server_id"`
	Server   string   `json:"server"`
	Copied   []string `json:"copied" doc:"What was approved there"`
	Skipped  []string `json:"skipped" doc:"What was not, and why"`
	Error    string   `json:"error" doc:"Why nothing could be copied there"`
}

// apiCopyPolicy copies a server's approvals to other servers (browser only). A port is approved on
// another server only where the same program (unit, user) serves it there - an SSH approval goes to
// that server's own SSH port, whatever its number. Approvals the other servers have already are
// replaced; their policies stay on or off as they are.
func (p *Panel) apiCopyPolicy(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in policyCopyInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if !in.Confirm {
		return errStatus(http.StatusBadRequest, "confirm first (confirm: true)")
	}
	if len(in.To) == 0 || len(in.To) > 200 {
		return errStatus(http.StatusBadRequest, "name the servers to copy to (to: [ids])")
	}
	from, err := p.ownServer(r.Context(), a, in.From)
	if err != nil {
		return err
	}
	if from.Policy == nil || len(from.Policy.Ports) == 0 {
		return errStatus(http.StatusBadRequest, from.Name+" has no approved port to copy")
	}
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	var out []policyCopyResult
	for _, id := range in.To {
		if id == from.ID {
			continue
		}
		res := policyCopyResult{ServerID: id, Copied: []string{}, Skipped: []string{}}
		s, err := p.ownServer(r.Context(), a, id)
		if err != nil {
			res.Error = "not found"
			out = append(out, res)
			continue
		}
		res.Server = s.Name
		if err := ownerOnly(s, "its port policy"); err != nil {
			res.Error = err.Error()
			out = append(out, res)
			continue
		}
		inv, err := p.freshInventory(s)
		if err != nil {
			res.Error = err.Error()
			out = append(out, res)
			continue
		}
		next := policyOf(s)
		for _, src := range from.Policy.Ports {
			for _, target := range copyTargets(inv, src) {
				k := proto.PortKey(target.Proto, target.Port)
				if !target.Same(proto.PolicyPort{Proto: target.Proto, Port: target.Port, Program: src.Program, Unit: src.Unit, UID: src.UID}) {
					res.Skipped = append(res.Skipped, fmt.Sprintf("%s: served by %s there, not %s", k, describeRow(target), src.Program))
					continue
				}
				if err := setApproval(&next, approvalOf(target, src.Access, a.Username)); err != nil {
					res.Skipped = append(res.Skipped, k+": "+err.Error())
					continue
				}
				res.Copied = append(res.Copied, k+": "+accessWords(src.Access))
			}
			if len(copyTargets(inv, src)) == 0 {
				res.Skipped = append(res.Skipped, fmt.Sprintf("%s: nothing serves it there", src.key()))
			}
		}
		if len(res.Copied) > 0 {
			if s.policyOn() {
				if err := p.policyKeepsYouIn(r, s, next.Ports); err != nil {
					res.Error, res.Copied = err.Error(), []string{}
					out = append(out, res)
					continue
				}
			}
			next.At, next.By = now(), a.Username
			if err := p.savePolicy(s, &next); err != nil {
				return err
			}
			p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s copied the approvals of %s to %s: %s", a.Username, from.Name, s.Name, strings.Join(res.Copied, "; ")), nil)
			p.touchServers(s.ID)
		}
		out = append(out, res)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// copyTargets are the ports of a server an approval copies to: its SSH ports for an SSH approval (each
// server has its own), the same port for the rest.
func copyTargets(inv *proto.Inventory, src PolicyApproval) []proto.InvPort {
	var out []proto.InvPort
	seen := map[string]bool{}
	for _, ip := range inv.Ports {
		k := proto.PortKey(ip.Proto, ip.Port)
		if !ip.Active || seen[k] {
			continue
		}
		match := ip.Proto == src.Proto && ip.Port == src.Port
		if src.Service == "ssh" {
			match = ip.Service == "ssh" && ip.Proto == src.Proto
		}
		if match {
			seen[k] = true
			out = append(out, ip)
		}
	}
	return out
}

func describeRow(ip proto.InvPort) string {
	if ip.Unit != "" {
		return ip.Program + " (" + ip.Unit + ")"
	}
	return nz(ip.Program, "an unknown program")
}

type policyEntriesInput struct {
	Name    string   `json:"name" doc:"The entry's name (management-ssh), the same on every server"`
	Servers []int64  `json:"servers" doc:"The servers to add it to"`
	Ports   []string `json:"ports" doc:"What it may reach on each: ssh (each server's own SSH ports), or ports as tcp/443"`
}

type policyEntriesResult struct {
	ServerID   int64    `json:"server_id"`
	Server     string   `json:"server"`
	EntryID    int64    `json:"entry_id"`
	Credential string   `json:"credential" doc:"Its credential on this server - shown this once"`
	Ports      []string `json:"ports"`
	Error      string   `json:"error" doc:"Why it was not added here"`
}

// apiAddPolicyEntries adds one entry to several servers at once (browser only): each gets its own
// entry and its own credential (a credential is for one entry on one server), and "ssh" means each
// server's own SSH ports. A proxy app takes several credentials in one setting, so one plugin or
// module reports to all of them.
func (p *Panel) apiAddPolicyEntries(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in policyEntriesInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	name, err := cleanEntryName(in.Name)
	if err != nil {
		return err
	}
	if len(in.Servers) == 0 || len(in.Servers) > 200 {
		return errStatus(http.StatusBadRequest, "name the servers to add it to (servers: [ids])")
	}
	ids := slices.Clone(in.Servers)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	p.policyMu.Lock()
	defer p.policyMu.Unlock()
	var out []policyEntriesResult
	for _, id := range ids {
		res := policyEntriesResult{ServerID: id, Ports: []string{}}
		s, err := p.ownServer(r.Context(), a, id)
		if err != nil {
			res.Error = "not found"
			out = append(out, res)
			continue
		}
		res.Server = s.Name
		if err := ownerOnly(s, "its port policy"); err != nil {
			res.Error = err.Error()
			out = append(out, res)
			continue
		}
		ports, err := p.entryPorts(s, p.expandPorts(s, in.Ports))
		if err == nil {
			res.Ports = ports
			res.EntryID, res.Credential, err = p.createEntry(r.Context(), s, name, ports)
		}
		if err != nil {
			res.Error = err.Error()
			out = append(out, res)
			continue
		}
		p.event(s.AccountID, "info", "port_policy", s.ID, 0, a.ID, fmt.Sprintf("%s added the entry %s to %s (%s)", a.Username, name, s.Name, portsWords(ports)), nil)
		p.touchServers(s.ID)
		out = append(out, res)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Error == "" && out[j].Error != "" })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// expandPorts turns "ssh" into the server's own SSH ports (approved, or reported).
func (p *Panel) expandPorts(s *Server, in []string) []string {
	var out []string
	for _, k := range in {
		if strings.ToLower(strings.TrimSpace(k)) != "ssh" {
			out = append(out, k)
			continue
		}
		found := false
		if s.Policy != nil {
			for _, ap := range s.Policy.Ports {
				if ap.Service == "ssh" {
					out, found = append(out, ap.key()), true
				}
			}
		}
		if ls := p.live.get(s.ID); !found && ls != nil && ls.Live.Inventory != nil {
			for _, ip := range ls.Live.Inventory.Ports {
				if ip.Service == "ssh" && ip.Active && ip.Proto == "tcp" {
					out = append(out, proto.PortKey(ip.Proto, ip.Port))
				}
			}
		}
	}
	return out
}

// createEntry adds an entry with its credential to a server (under policyMu).
func (p *Panel) createEntry(ctx context.Context, s *Server, name string, ports []string) (int64, string, error) {
	existing, err := p.policyEntries(ctx, s.ID)
	if err != nil {
		return 0, "", err
	}
	if len(existing) >= policyMaxEntries {
		return 0, "", errStatus(http.StatusBadRequest, fmt.Sprintf("a server takes up to %d entries", policyMaxEntries))
	}
	for _, e := range existing {
		if strings.EqualFold(e.Name, name) {
			return 0, "", errStatus(http.StatusConflict, fmt.Sprintf("%s already has an entry %s", s.Name, e.Name))
		}
	}
	token, hash, hint := newPolicyCredential()
	b, _ := json.Marshal(ports)
	var id int64
	err = p.db.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO policy_entries (server_id, name, ports, token_hash, token_hint, token_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, s.ID, name, string(b), hash, hint, now(), now())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	return id, token, err
}
