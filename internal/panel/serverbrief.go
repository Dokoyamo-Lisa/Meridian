package panel

import (
	"context"
	"encoding/json"
	"net/http"

	"meridian/internal/proto"
)

// serverBrief is a server as lists and pickers show it (GET /api/servers?view=brief): what the
// servers list draws and what a filter needs to name a server - without each protocol's settings,
// apps and notes, the forwards' targets, the server's own code and scripts, or what only its own page
// explains. It costs a fraction of the full view to build and to send, so lists can ask for it at the
// live pace and every page can share one copy.
type serverBrief struct {
	ID             int64        `json:"id"`
	Name           string       `json:"name"`
	Address        string       `json:"address"`
	Hostname       string       `json:"hostname"`
	IPv4           string       `json:"ipv4"`
	IPv6           string       `json:"ipv6"`
	Country        string       `json:"country"`
	City           string       `json:"city"`
	Note           string       `json:"note"`
	Status         string       `json:"status" doc:"pending | online | offline"`
	Guest          bool         `json:"guest" doc:"Another panel shares this server with you"`
	AgentVersion   string       `json:"agent_version"`
	IPVersion      string       `json:"ip_version"`
	PublicPorts    string       `json:"public_ports"`
	PendingRestart string       `json:"pending_restart"`
	ApplyErrors    string       `json:"apply_errors"`
	ExpiresOn      string       `json:"expires_on"`
	Price          float64      `json:"price"`
	Currency       string       `json:"currency"`
	BwLimit        int64        `json:"bw_limit"`
	BwUsed         int64        `json:"bw_used"`
	OnlineIPs      int          `json:"online_ips"`
	OnlineSubs     int          `json:"online_subs"`
	Sys            *briefSys    `json:"sys,omitempty" doc:"Load now, while the server is online"`
	Caps           proto.Caps   `json:"caps"`
	Missing        []string     `json:"missing,omitempty" doc:"Cores its agent waits to be asked to install, as titled in its preparation (e.g. 'Xray 26.3.27')"`
	Access         serverAccess `json:"access"`
	Nodes          []briefNode  `json:"nodes"`
	Forwards       int          `json:"forwards" doc:"How many port forwards it has"`
}

type briefSys struct {
	CPU       float64 `json:"cpu"`
	MemTotal  uint64  `json:"mem_total"`
	MemUsed   uint64  `json:"mem_used"`
	DiskTotal uint64  `json:"disk_total"`
	DiskUsed  uint64  `json:"disk_used"`
	RXRate    int64   `json:"rx_rate" doc:"Bytes per second received now"`
	TXRate    int64   `json:"tx_rate" doc:"Bytes per second sent now"`
}

type briefNode struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name" doc:"The name given to it, if any"`
	Label      string `json:"label" doc:"How apps name it, e.g. REALITY or VLESS WS TLS"`
	Port       int    `json:"port"`
	PublicPort int    `json:"public_port,omitempty" doc:"The port devices connect to, when the server's provider forwards it under another number than port"`
	Enabled    bool   `json:"enabled"`
	PassOnly   bool   `json:"pass_only"`
	Online     int    `json:"online" doc:"Client addresses connected to it now"`
}

// serverBriefOf builds a server's brief from what is stored and what its agent last reported.
func (p *Panel) serverBriefOf(ctx context.Context, s *Server) (*serverBrief, error) {
	b := &serverBrief{ID: s.ID, Name: s.Name, Address: s.Address, Hostname: s.Hostname, IPv4: s.IPv4, IPv6: s.IPv6,
		Country: s.Country, City: s.City, Note: s.Note, Guest: s.Guest, AgentVersion: s.AgentVersion, IPVersion: s.IPVersion,
		PublicPorts: s.PublicPorts, PendingRestart: s.PendingRestart, ApplyErrors: s.ApplyErrors, ExpiresOn: s.ExpiresOn,
		Price: s.Price, Currency: s.Currency, BwLimit: s.BwLimit, BwUsed: s.BwUsed(), Access: p.accessOf(s), Nodes: []briefNode{}}
	if s.Caps != "" {
		_ = json.Unmarshal([]byte(s.Caps), &b.Caps)
	}
	switch {
	case s.FirstSeenAt == 0:
		b.Status = "pending"
	case s.Online:
		b.Status = "online"
	default:
		b.Status = "offline"
	}
	online := map[int64]int{}
	if ls := p.live.get(s.ID); ls != nil && s.Online {
		sys := ls.Live.Sys
		b.Sys = &briefSys{CPU: sys.CPU, MemTotal: sys.MemTotal, MemUsed: sys.MemUsed, DiskTotal: sys.DiskTotal, DiskUsed: sys.DiskUsed,
			RXRate: sys.RXRate, TXRate: sys.TXRate}
		subs := map[int64]bool{}
		for _, u := range ls.Live.Online {
			online[u.Node] += len(u.IPs)
			subs[u.Sub] = true
			b.OnlineIPs += len(u.IPs)
		}
		b.OnlineSubs = len(subs)
		if pr := ls.Live.Prepare; pr != nil {
			for _, st := range pr.Steps {
				if (st.Key == "xray" || st.Key == "hysteria") && st.State == proto.PrepMissing {
					b.Missing = append(b.Missing, st.Title)
				}
			}
		}
	}
	nodes, err := p.nodesOf(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		bn := briefNode{ID: n.ID, Kind: n.Kind, Name: n.Name, Label: protocolLabel(n.Kind, n.Settings), Port: n.Port,
			Enabled: n.Enabled, PassOnly: n.PassOnly, Online: online[n.ID]}
		rt, ru := reachNets(n.Kind)
		if pub, ok := s.ports.public(n.Port, rt, ru); ok && pub != n.Port {
			bn.PublicPort = pub
		}
		b.Nodes = append(b.Nodes, bn)
	}
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM forwards WHERE server_id = ?`, s.ID).Scan(&b.Forwards); err != nil {
		return nil, err
	}
	return b, nil
}

// apiServerBriefs answers GET /api/servers?view=brief.
func (p *Panel) apiServerBriefs(w http.ResponseWriter, r *http.Request, a *Account) error {
	servers, err := p.serversOf(r.Context(), scopeAccount(r, a))
	if err != nil {
		return err
	}
	out := []*serverBrief{}
	for _, s := range servers {
		b, err := p.serverBriefOf(r.Context(), s)
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
