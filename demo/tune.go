package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"meridian/internal/proto"
)

// The one-click setup on a demo server: nothing is changed anywhere, but it answers as an agent would. One
// server has BBR and a high SSH port already, one its own fail2ban.

func (g *demoAgent) host() *proto.HostSetup {
	if g.setup == nil {
		h := &proto.HostSetup{CC: "cubic", Qdisc: "fq_codel", SSH: true, SSHPorts: []int{22}, Passwords: true, Key: g.s.idx != 3}
		switch g.s.idx {
		case 0:
			h.CC, h.Qdisc, h.SSHPorts = "bbr", "fq", []int{28022}
		case 2:
			h.Fail2ban = true
		}
		g.setup = h
	}
	h := *g.setup
	h.Passwords = h.Passwords && (g.asked == nil || !g.asked.KeysOnly)
	return &h
}

// tune answers the setups the panel sent; the first result comes with the next report.
func (g *demoAgent) tune(ctx context.Context, actions []proto.Action) error {
	for _, a := range actions {
		if a.Kind == proto.ActionCheckNow && !g.tuned[a.ID] {
			if g.tuned == nil {
				g.tuned = map[int64]bool{}
			}
			g.tuned[a.ID], g.checked = true, time.Now().Unix()
			if err := g.report(ctx, &proto.Report{Live: g.live(g.checked), ActionResults: []proto.ActionResult{{ID: a.ID, OK: true, Output: "checked now"}}}); err != nil {
				return err
			}
			continue
		}
		var t proto.Tune
		if a.Kind != proto.ActionTune || g.tuned[a.ID] || json.Unmarshal(a.Args, &t) != nil {
			continue
		}
		g.host()
		h := g.setup
		var res proto.TuneResult
		add := func(key, state, detail string) {
			res.Steps = append(res.Steps, proto.TuneStep{Key: key, State: state, Detail: detail})
		}
		if t.BBR {
			h.CC, h.Qdisc = "bbr", "fq"
			add("bbr", proto.TuneDone, "bbr with fq, now and after every restart")
		}
		if t.Key != "" {
			h.Key = true
			add("ssh_key", proto.TuneDone, "")
		}
		switch {
		case t.SSHPort != 0:
			h.SSHPorts, h.SSHNew, h.SSHSince = []int{22, t.SSHPort}, t.SSHPort, time.Now().Unix()
			add("ssh_port", proto.TuneWaiting, fmt.Sprintf("SSH answers on port %d and still on port 22", t.SSHPort))
		case t.Finish && h.SSHNew != 0:
			h.SSHPorts, h.SSHNew = []int{h.SSHNew}, 0
			add("ssh_port", proto.TuneDone, fmt.Sprintf("SSH listens on port %d only", h.SSHPorts[0]))
		case t.Cancel:
			h.SSHPorts, h.SSHNew = []int{22}, 0
			add("ssh_port", proto.TuneDone, "SSH listens on port 22 as before")
		}
		b, _ := json.Marshal(res)
		if g.tuned == nil {
			g.tuned = map[int64]bool{}
		}
		g.tuned[a.ID] = true
		if err := g.report(ctx, &proto.Report{Live: g.live(time.Now().Unix()), ActionResults: []proto.ActionResult{{ID: a.ID, OK: true, Output: string(b)}}}); err != nil {
			return err
		}
	}
	return nil
}
