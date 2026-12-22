package panel

import (
	"encoding/json"
	"net/http"

	"meridian/internal/proto"
	"meridian/internal/subgen"
)

// Checking a line (DrawBridge): every hop of a protocol's main way and of its backups, each from the
// server it starts at. The agents open a TCP connection to the next protocol's port and time it
// (proto.ActionCheckExit); nothing passes through, no credential leaves the panel.

type lineHop struct {
	NodeID   int64  `json:"node_id" doc:"The protocol this hop starts at"`
	ServerID int64  `json:"server_id"`
	From     string `json:"from" doc:"The server the hop starts at"`
	To       string `json:"to" doc:"The server (or external node) it goes to"`
	Action   int64  `json:"action" doc:"Poll GET /api/actions/{id}: its output has ok, addr, ms and error (0 = not checked, see why)"`
	Why      string `json:"why,omitempty" doc:"Why this hop is not checked"`
}

type lineWay struct {
	Rank int       `json:"rank" doc:"0 = the main way, 1 = the first backup, and so on, as in pass_backups"`
	Hops []lineHop `json:"hops"`
	Why  string    `json:"why,omitempty" doc:"Why the way cannot be used as it is set (an exit turned off or removed)"`
}

type lineCheck struct {
	Ways []lineWay `json:"ways"`
}

func (p *Panel) apiCheckLine(w http.ResponseWriter, r *http.Request, a *Account) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	n, s, err := p.ownNode(r.Context(), a, id)
	if err != nil {
		return err
	}
	if n.PassNode == 0 && n.PassExt == 0 {
		return errStatus(http.StatusBadRequest, "this protocol reaches sites from its own server: there is no line to check")
	}
	ctx := r.Context()
	type hopKey struct{ from, to, ext int64 }
	asked := map[hopKey]lineHop{} // a hop several ways share is checked once
	var touch []int64
	queue := func(h lineHop, from *Server, c proto.ExitCheck) lineHop {
		if from.FirstSeenAt == 0 {
			h.Why = from.Name + "'s agent has not connected yet"
			return h
		}
		args, _ := json.Marshal(c)
		res, err := p.db.Exec1(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, ?, ?, ?)`,
			from.ID, proto.ActionCheckExit, string(args), now(), a.ID)
		if err != nil {
			h.Why = "the check could not be started"
			return h
		}
		h.Action, _ = res.LastInsertId()
		touch = append(touch, from.ID)
		return h
	}
	toNode := func(from chainHop, to chainHop) lineHop {
		k := hopKey{from: from.n.ID, to: to.n.ID}
		if h, ok := asked[k]; ok {
			return h
		}
		h := lineHop{NodeID: from.n.ID, ServerID: from.s.ID, From: from.s.Name, To: to.s.Name}
		if to.n.Kind == subgen.KindHysteria2 {
			h.Why = "Hysteria2 speaks UDP: it cannot be checked this way"
		} else {
			host := reachHost(from.s, to.n, to.s, nz(to.n.Host, to.s.Host()))
			h = queue(h, from.s, proto.ExitCheck{Host: hopHost(from.n.PassIP, to.n, to.s, host), Port: to.n.Port})
		}
		asked[k] = h
		return h
	}
	toExt := func(from chainHop) lineHop {
		k := hopKey{from: from.n.ID, ext: from.n.PassExt}
		if h, ok := asked[k]; ok {
			return h
		}
		h := lineHop{NodeID: from.n.ID, ServerID: from.s.ID, From: from.s.Name}
		x, err := p.ownExt(ctx, a, from.n.PassExt)
		if err != nil {
			h.Why = "the external node was removed"
		} else {
			h.To = x.Name
			var c proto.ExitCheck
			if c, h.Why = exitCheckOf(x.Endpoint); h.Why == "" {
				h = queue(h, from.s, c)
			}
		}
		asked[k] = h
		return h
	}
	out := lineCheck{Ways: []lineWay{}}
	way := func(rank int, first int64) {
		lw := lineWay{Rank: rank, Hops: []lineHop{}}
		at := chainHop{n, s}
		if first > 0 {
			var hops []chainHop
			hops, lw.Why = p.walkPasses(ctx, s, first, nil)
			for _, h := range hops {
				lw.Hops = append(lw.Hops, toNode(at, h))
				at = h
			}
		}
		if at.n.PassExt != 0 && lw.Why == "" {
			lw.Hops = append(lw.Hops, toExt(at))
		}
		out.Ways = append(out.Ways, lw)
	}
	way(0, n.PassNode)
	for i, b := range n.PassBackups {
		if b > 0 { // leaving directly has no hop to check
			way(i+1, b)
		}
	}
	p.touchServers(touch...)
	writeJSON(w, http.StatusAccepted, out)
	return nil
}
