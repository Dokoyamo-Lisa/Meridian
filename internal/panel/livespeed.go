package panel

import (
	"encoding/json"
	"net/http"
	"time"

	"meridian/internal/proto"
	"meridian/internal/seal"
)

// The live view of speeds. While someone watches - the Monitor's live tab (GET /api/live/speed with
// live=1) or the supervisor's dashboard on the status page (GET /api/status/live) - the agents of the
// servers shown send their speeds on a channel of their own (proto.SpeedPath): a small message with the
// speeds alone, twice a second for the Monitor, once a second for the dashboard. The panel keeps the last
// one in memory (liveStore.putSpeed) - no database, no bandwidth accounting - and the agents' reports
// go on at their own pace, unchanged. Agents before 1.7.5 have no such channel: they report every
// second instead (proto.ReportAck.LiveMS). Nobody watching costs nothing.

const (
	// liveWatchFor is how long after the last look a server's agent goes on. A page that is open asks
	// again and again; one in the background asks nothing.
	liveWatchFor = 20 * time.Second
	liveMS       = 1000            // the status page's dashboard, and what an agent without the channel is asked for
	streamMS     = 500             // the Monitor's live tab, from agents with the channel
	speedFresh   = 6 * time.Second // how long speeds from the channel stand before the reports' do again
	speedMax     = 1 << 20         // the largest message on it
)

// speedWatch is the last look at a server's speeds, and how often it wants them.
type speedWatch struct {
	at time.Time
	ms int
}

// watchSpeed notes that the speeds of these servers were looked at, at t, by a page that wants them
// every ms. The fastest page open sets the pace.
func (n *monStore) watchSpeed(ids []int64, ms int, t time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, id := range ids {
		if w, ok := n.speed[id]; ok && w.ms < ms && t.Sub(w.at) < 3*time.Second {
			continue
		}
		n.speed[id] = speedWatch{t, ms}
	}
	if len(n.speed) > 10000 { // servers deleted since
		for id, w := range n.speed {
			if t.Sub(w.at) > liveWatchFor {
				delete(n.speed, id)
			}
		}
	}
}

// speedWatched is how often someone wants this server's speeds at t, in milliseconds (0: nobody).
func (n *monStore) speedWatched(id int64, t time.Time) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	if w, ok := n.speed[id]; ok && t.Sub(w.at) < liveWatchFor {
		return w.ms
	}
	return 0
}

// livePace is how often this server's speeds can come for a page that wants them every ms; 0: no
// faster than its reports.
func (p *Panel) livePace(srv *Server, ms int) int {
	c := srv.caps()
	if !c.LiveStream {
		if !c.LiveSpeed {
			return 0
		}
		ms = max(ms, liveMS)
	}
	if p.settings().ReportInterval*1000 <= float64(ms) {
		return 0
	}
	return ms
}

// liveAck is what a server's agent is asked for now: a report every live milliseconds, or its speeds
// on their own channel every stream milliseconds (proto.ReportAck). Both are 0 while nobody watches or
// its reports are that fast already.
func (p *Panel) liveAck(srv *Server, t time.Time) (live, stream int) {
	ms := p.mon.speedWatched(srv.ID, t)
	if ms == 0 {
		return 0, 0
	}
	ms = p.livePace(srv, ms)
	if srv.caps().LiveStream {
		return 0, ms
	}
	return ms, 0
}

// handleAgentSpeed takes the speeds now from an agent and says how often to go on.
func (p *Panel) handleAgentSpeed(w http.ResponseWriter, r *http.Request) {
	if _, _, _, _, err := p.agentHead(r); err != nil {
		agentDeny(w, err)
		return
	}
	if r.ContentLength < 0 || r.ContentLength > speedMax {
		http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
		return
	}
	body, err := p.reports.read(w, r, p.clientIP(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	srv, keys, err := p.agentAuth(r, body)
	if err != nil {
		agentDeny(w, err)
		return
	}
	plain, err := keys.Open(r.URL.RequestURI(), body)
	if err != nil {
		http.Error(w, "cannot open body", http.StatusBadRequest)
		return
	}
	var s proto.SpeedNow
	if err := json.Unmarshal(plain, &s); err != nil {
		http.Error(w, "bad speeds", http.StatusBadRequest)
		return
	}
	s.RX, s.TX = max(s.RX, 0), max(s.TX, 0)
	t := time.Now()
	p.live.putSpeed(srv.ID, s, t)
	_, ms := p.liveAck(srv, t)
	writeSealed(w, keys, seal.ReplyContext(r.URL.RequestURI(), r.Header.Get(seal.HeaderNonce)), proto.SpeedAck{MS: ms})
}

// speeds are a server's speeds at t: the live channel's while they come, else its last report's.
func (ls *liveServer) speeds(t time.Time) ([]proto.UserRate, []proto.NodeRate, []proto.IPRate) {
	if t.Sub(ls.NowAt) < speedFresh {
		return nil, ls.Now.NodeRates, ls.Now.IPRates
	}
	return ls.Live.Rates, ls.Live.NodeRates, ls.Live.IPRates
}
