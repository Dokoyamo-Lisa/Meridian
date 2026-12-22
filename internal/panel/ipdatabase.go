package panel

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strings"

	"meridian/internal/geo"
)

// Where users' places come from (internal/geo): DB-IP's free database, or IP2Location LITE once the
// supervisor saves the download token of a free IP2Location account.

type ipDatabaseView struct {
	TokenSet bool   `json:"token_set" doc:"An IP2Location token is saved"`
	CityCode string `json:"city_code" doc:"The code of the database of places (DB11 LITE, MMDB), as the account's Download page lists it"`
	ASNCode  string `json:"asn_code" doc:"The code of the database of networks (ASN LITE, MMDB)"`
	Source   string `json:"source" doc:"Where users' places come from now: dbip | ip2location"`
	Date     string `json:"date,omitempty" doc:"The release of IP2Location LITE in use (it comes out on the 1st and 15th of each month)"`
	Loading  bool   `json:"loading,omitempty" doc:"It is being downloaded now"`
	Error    string `json:"error,omitempty" doc:"Why the last download failed, in plain words; DB-IP or the release before stays in use, and the panel tries again within 12 hours"`
}

type ipDatabaseInput struct {
	Token    *string `json:"token" doc:"The download token from your IP2Location account; empty removes it, and places come from DB-IP again. Left out: the saved one stays"`
	CityCode *string `json:"city_code" doc:"The code of the database of places, if your account lists another one; empty = the usual one"`
	ASNCode  *string `json:"asn_code" doc:"The code of the database of networks, likewise"`
}

func (p *Panel) savedIPSetup() (c geo.AltSetup) {
	var raw string
	if p.db.QueryRow(`SELECT value FROM settings WHERE key = 'ip2location'`).Scan(&raw) == nil {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	return c
}

func (p *Panel) ipDatabaseNow() ipDatabaseView {
	st, set := p.geo.Alt(), p.savedIPSetup()
	v := ipDatabaseView{CityCode: cmp.Or(set.City, geo.AltCity), ASNCode: cmp.Or(set.ASN, geo.AltASN), TokenSet: st.On, Source: "dbip", Date: st.Date, Loading: st.Loading, Error: st.Err}
	if st.Ready {
		v.Source = "ip2location"
	}
	return v
}

func (p *Panel) apiIPDatabase(w http.ResponseWriter, r *http.Request, a *Account) error {
	if !a.IsOwner() {
		return errForbidden
	}
	writeJSON(w, http.StatusOK, p.ipDatabaseNow())
	return nil
}

func (p *Panel) apiPutIPDatabase(w http.ResponseWriter, r *http.Request, a *Account) error {
	if !a.IsOwner() {
		return errForbidden
	}
	var in ipDatabaseInput
	if err := readJSON(r, &in); err != nil {
		return err
	}
	set := p.savedIPSetup()
	if in.Token == nil && set.Token == "" {
		return errStatus(http.StatusBadRequest, "send the token (an empty one removes the saved token)")
	}
	if in.Token != nil {
		set.Token = strings.TrimSpace(*in.Token)
	}
	if set.Token != "" && !geo.AltTokenRE.MatchString(set.Token) {
		return errStatus(http.StatusBadRequest, "that does not look like an IP2Location download token - copy it from the Download page of your IP2Location account")
	}
	for _, c := range []struct{ in, to *string }{{in.CityCode, &set.City}, {in.ASNCode, &set.ASN}} {
		if c.in == nil {
			continue
		}
		*c.to = strings.ToUpper(strings.TrimSpace(*c.in))
		if *c.to != "" && !geo.AltCodeRE.MatchString(*c.to) {
			return errStatus(http.StatusBadRequest, "a database code is letters and digits, such as "+geo.AltCity+" - the Download page of your IP2Location account lists them")
		}
	}
	var err error
	msg := "Users' places come from IP2Location LITE once it is downloaded"
	if set.Token == "" {
		set = geo.AltSetup{}
		msg = "Users' places come from DB-IP again: the IP2Location token was removed"
		_, err = p.db.Exec1(`DELETE FROM settings WHERE key = 'ip2location'`)
	} else {
		b, _ := json.Marshal(set)
		_, err = p.db.Exec1(`INSERT INTO settings (key, value) VALUES ('ip2location', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(b))
	}
	if err != nil {
		return err
	}
	p.geo.UseAlt(set)
	p.event(a.ID, "info", "settings", 0, 0, a.ID, msg, nil)
	writeJSON(w, http.StatusOK, p.ipDatabaseNow())
	return nil
}
