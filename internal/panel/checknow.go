package panel

import (
	"net/http"
	"slices"

	"meridian/internal/proto"
)

// Checking servers now (Security › Protection, Audit › Health): an agent looks at its protections and runs
// the health check by itself, and tries what it could not set up again only a day later. Whoever just put
// something right does not have to wait for that. The question goes with the state the agent waits for
// anyway and the answer with its next report: nothing is sent on a schedule for it.

const needCheckNow = "needs agent 1.7.7 or later - upgrade its agent first (nobody is disconnected by that)"

// checkingFor is how long an answer may take: installing a package can be slow.
const checkingFor = 15 * 60

type checkNowInput struct {
	Servers []int64 `json:"servers,omitempty" doc:"The servers to check (none given: all of them)"`
}

type checkNowSkip struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

type checkNowOutput struct {
	Asked   []int64        `json:"asked"`
	Skipped []checkNowSkip `json:"skipped"`
}

func (p *Panel) isChecking(id int64) bool {
	at, ok := p.checking.Load(id)
	return ok && now()-at.(int64) < checkingFor //nolint:forcetypeassert // stored here only
}

// apiCheckNow has servers' agents look at their protections and run the health check now (sessionOnly).
func (p *Panel) apiCheckNow(w http.ResponseWriter, r *http.Request, a *Account) error {
	var in checkNowInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	all, err := p.serversOf(r.Context(), a.ID)
	if err != nil {
		return err
	}
	for _, id := range in.Servers {
		if !slices.ContainsFunc(all, func(s *Server) bool { return s.ID == id }) {
			return errStatus(http.StatusNotFound, "server not found")
		}
	}
	out := checkNowOutput{Asked: []int64{}, Skipped: []checkNowSkip{}}
	p.checkMu.Lock()
	defer p.checkMu.Unlock()
	for _, s := range all {
		if len(in.Servers) > 0 && !slices.Contains(in.Servers, s.ID) {
			continue
		}
		why := ""
		switch {
		case s.Guest:
			why = "is shared with you: its own panel looks after it"
		case !s.Online:
			why = "is offline"
		case !s.caps().CheckNow:
			why = needCheckNow
		case p.isChecking(s.ID):
			why = "is being checked already"
		}
		if why != "" {
			out.Skipped = append(out.Skipped, checkNowSkip{s.ID, s.Name, why})
			continue
		}
		if _, err := p.db.Exec1(`INSERT INTO actions (server_id, kind, args, created_at, created_by) VALUES (?, ?, '{}', ?, ?)`,
			s.ID, proto.ActionCheckNow, now(), a.ID); err != nil {
			return err
		}
		p.checking.Store(s.ID, now())
		out.Asked = append(out.Asked, s.ID)
	}
	p.touchServers(out.Asked...)
	writeJSON(w, http.StatusAccepted, out)
	return nil
}
