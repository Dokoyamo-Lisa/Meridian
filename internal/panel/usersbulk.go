package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"meridian/internal/proto"
	"meridian/internal/subgen"
)

// Several users' limits at once (Audit › Limits): what is given is set on every user named, what is left
// out stays as each user has it. Checked as a whole first, then written user by user; the servers hear of
// it once.

const maxBulkUsers = 1000

type usersBulk struct {
	IDs        []int64    `json:"ids" doc:"The users to change (1-1000)"`
	Quota      *int64     `json:"quota" doc:"Bytes per cycle; 0 = unlimited"`
	CountMode  *string    `json:"count_mode" doc:"What counts toward the quota: both, down, up or max"`
	ResetDay   *int       `json:"reset_day" doc:"Day of the month usage resets (1-31); 0 = never (unless reset_every)"`
	ResetEvery *int       `json:"reset_every" doc:"Usage resets every this many days from each user's start (1-3650); 0 = on reset_day"`
	ExpiresAt  *int64     `json:"expires_at" doc:"Unix seconds; 0 = never (alerts only)"`
	ExtendDays int        `json:"extend_days" doc:"Instead of expires_at: move each user's own end date this many days later (1-3650), counted from today when it has passed. Users without an end date keep none"`
	IPLimit    *int       `json:"ip_limit" doc:"Devices (IPs) online at once; 0 = no limit"`
	DeviceMode *string    `json:"device_mode" doc:"alert (only an alert) or refuse (devices beyond ip_limit are turned away)"`
	SpeedLimit *int       `json:"speed_limit" doc:"Mbps for each user's devices together on each server; 0 = no limit"`
	Sites      *bulkSites `json:"sites" doc:"Blocked sites to add, remove or replace"`
	Servers    *[]int64   `json:"servers" doc:"Whole servers the users can use, in place of what they have. Empty servers and empty protocols = everything"`
	Nodes      *[]int64   `json:"protocols" doc:"Single protocols (ids) they can use, besides whole servers"`
}

type bulkSites struct {
	Mode       string   `json:"mode" doc:"add (to what each user has), remove (from it) or replace (it; with no sites: none are blocked any more)"`
	Sites      []string `json:"sites" doc:"Domains, each with its subdomains"`
	Everywhere bool     `json:"everywhere" doc:"Block on every protocol that can. Otherwise a user who has a list keeps the protocols chosen for it, and one who has none gets every protocol that can"`
}

type usersBulkDone struct {
	Changed int             `json:"changed" doc:"How many users were changed"`
	Failed  []usersBulkFail `json:"failed" doc:"Users left as they were, and why"`
}

type usersBulkFail struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

// apiBulkUsers changes the limits of several users.
func (p *Panel) apiBulkUsers(w http.ResponseWriter, r *http.Request, a *Account) error {
	ctx := r.Context()
	var in usersBulk
	if err := readJSON(r, &in); err != nil {
		return err
	}
	slices.Sort(in.IDs)
	in.IDs = slices.Compact(in.IDs)
	if len(in.IDs) == 0 || len(in.IDs) > maxBulkUsers {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("choose 1 to %d users", maxBulkUsers))
	}
	set := subInput{Quota: in.Quota, CountMode: in.CountMode, ResetDay: in.ResetDay, ResetEvery: in.ResetEvery,
		ExpiresAt: in.ExpiresAt, IPLimit: in.IPLimit, DeviceMode: in.DeviceMode, SpeedLimit: in.SpeedLimit, Servers: in.Servers, Nodes: in.Nodes}
	if set == (subInput{}) && in.ExtendDays == 0 && in.Sites == nil {
		return errStatus(http.StatusBadRequest, "choose at least one thing to change")
	}
	if err := set.validate(); err != nil {
		return err
	}
	if in.ExtendDays < 0 || in.ExtendDays > 3650 {
		return errStatus(http.StatusBadRequest, "extend_days must be 1 to 3650")
	}
	if in.ExtendDays > 0 && in.ExpiresAt != nil {
		return errStatus(http.StatusBadRequest, "set an end date (expires_at) or move each user's own (extend_days), not both")
	}
	if in.Sites != nil {
		if err := in.Sites.clean(); err != nil {
			return err
		}
	}
	// every user is one of theirs before any is changed
	for _, id := range in.IDs {
		if _, err := p.ownSub(ctx, a, id); err != nil {
			return err
		}
	}
	done := usersBulkDone{Failed: []usersBulkFail{}}
	blockable := map[int64]blockNodes{} // by account
	touched := map[int64]bool{}
	defer func() { // also when it ends early: what was changed so far is in force
		for acct, touch := range touched {
			if touch {
				p.touchAccount(acct)
			}
		}
	}()
	for _, id := range in.IDs {
		s, err := p.ownSub(ctx, a, id)
		if err != nil { // removed meanwhile
			continue
		}
		one := set
		if in.ExtendDays > 0 && s.ExpiresAt > 0 {
			t := time.Unix(s.ExpiresAt, 0).In(p.loc())
			if today := p.localNow(); t.Before(today) { // to the end of that day, as dates set in the panel are
				t = time.Date(today.Year(), today.Month(), today.Day(), 23, 59, 59, 0, today.Location())
			}
			end := t.AddDate(0, 0, in.ExtendDays).Unix()
			one.ExpiresAt = &end
		}
		if in.Sites != nil {
			nodes, ok := blockable[s.AccountID]
			if !ok {
				if nodes, err = p.blockNodesOf(ctx, s.AccountID); err != nil {
					return err
				}
				blockable[s.AccountID] = nodes
			}
			b := in.Sites.apply(s.SiteBlock, nodes)
			one.SiteBlock = &b
		}
		touch, err := p.changeSub(ctx, s, &one)
		if err != nil {
			done.Failed = append(done.Failed, usersBulkFail{ID: s.ID, Name: s.Name, Error: errText(err)})
			continue
		}
		done.Changed++
		touched[s.AccountID] = touched[s.AccountID] || touch
	}
	writeJSON(w, http.StatusOK, done)
	return nil
}

// clean checks what was asked for and the sites, once for everyone.
func (b *bulkSites) clean() error {
	if !slices.Contains([]string{"add", "remove", "replace"}, b.Mode) {
		return errStatus(http.StatusBadRequest, "sites.mode must be add, remove or replace")
	}
	out := []string{}
	for _, raw := range b.Sites {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		v, err := cleanSite(raw)
		if err != nil {
			return err
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	if len(out) == 0 && b.Mode != "replace" {
		return errStatus(http.StatusBadRequest, "write at least one site, such as anthropic.com")
	}
	if len(out) > maxBlocked {
		return errStatus(http.StatusBadRequest, fmt.Sprintf("a user can have %d blocked sites at most", maxBlocked))
	}
	b.Sites = out
	return nil
}

// apply is a user's list after the change.
func (b *bulkSites) apply(cur SiteBlock, nodes blockNodes) SiteBlock {
	out := SiteBlock{Sites: slices.Clone(b.Sites), Protocols: []int64{}}
	switch b.Mode {
	case "add":
		out.Sites = slices.Clone(cur.Sites)
		for _, v := range b.Sites {
			if !slices.Contains(out.Sites, v) {
				out.Sites = append(out.Sites, v)
			}
		}
	case "remove":
		out.Sites = slices.DeleteFunc(slices.Clone(cur.Sites), func(v string) bool { return slices.Contains(b.Sites, v) })
	}
	if len(cur.Sites) > 0 && !(b.Everywhere && b.Mode != "remove") {
		for _, id := range cur.Protocols { // a protocol removed since is dropped
			if nodes.all[id] {
				out.Protocols = append(out.Protocols, id)
			}
		}
	}
	if len(out.Protocols) == 0 {
		out.Protocols = slices.Clone(nodes.can)
	}
	return out
}

// blockNodes are an account's protocols: all, and those that can block sites for one user now.
type blockNodes struct {
	all map[int64]bool
	can []int64
}

func (p *Panel) blockNodesOf(ctx context.Context, acct int64) (blockNodes, error) {
	out := blockNodes{all: map[int64]bool{}}
	servers, err := p.serversOf(ctx, acct)
	if err != nil {
		return out, err
	}
	for _, s := range servers {
		var caps proto.Caps
		_ = json.Unmarshal([]byte(s.Caps), &caps)
		nodes, err := p.nodesOf(ctx, s.ID)
		if err != nil {
			return out, err
		}
		for _, n := range nodes {
			out.all[n.ID] = true
			k, _ := kindOf(n.Kind)
			if n.PassOnly || n.Kind == subgen.KindHysteria2 || !canBlockSites(n.Kind) || (k.Engine == "solo" && s.FirstSeenAt > 0 && !caps.BlockSites) {
				continue
			}
			out.can = append(out.can, n.ID)
		}
	}
	return out, nil
}
