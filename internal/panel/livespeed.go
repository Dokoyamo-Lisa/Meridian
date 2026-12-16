package panel

import "time"

// The live view of speeds: while someone watches - the Monitor's live tab (GET /api/live/speed with
// live=1) or the supervisor's dashboard on the status page (GET /api/status/live) - the agents of the
// servers shown report every second (proto.ReportAck.LiveMS), and back at the usual pace soon after the
// page is closed. Only the pace of reports changes: what a report adds is kept in memory (liveStore),
// the counts still come every few seconds at most and are recorded exactly once, and a server's last
// seen time is written at most every two seconds (ingest.go). Nobody watching costs nothing.

// liveWatchFor is how long after the last look a server's agent keeps reporting fast. A page that
// is open asks every second; one in the background asks nothing.
const liveWatchFor = 20 * time.Second

// liveMS is the pace of reports someone watches: once a second.
const liveMS = 1000

// watchSpeed notes that the speeds of these servers were looked at, at t.
func (n *monStore) watchSpeed(ids []int64, t time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, id := range ids {
		n.speed[id] = t
	}
	if len(n.speed) > 10000 { // servers deleted since
		for id, at := range n.speed {
			if t.Sub(at) > liveWatchFor {
				delete(n.speed, id)
			}
		}
	}
}

// speedWatched says whether someone has looked at this server's speed lately.
func (n *monStore) speedWatched(id int64, t time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	at, ok := n.speed[id]
	return ok && t.Sub(at) < liveWatchFor
}

// liveFaster says whether the live view makes reports faster than the panel's pace (report_interval).
func (p *Panel) liveFaster() bool { return p.settings().ReportInterval*1000 > liveMS }

// liveAck is the report pace a server's agent is asked for now (proto.ReportAck.LiveMS): one second
// while someone watches its speed and the usual pace is slower, else 0 (the usual pace).
func (p *Panel) liveAck(id int64, t time.Time) int {
	if p.liveFaster() && p.mon.speedWatched(id, t) {
		return liveMS
	}
	return 0
}
