package agent

import (
	"slices"
	"testing"
	"time"

	"meridian/internal/agent/hy"
	"meridian/internal/proto"
)

// TestAllowlistSpec: the state's allowlist reaches the table with the relay port open to the servers
// it relays only, and Let's Encrypt's check port open while the server keeps a certificate (at the
// port the provider forwards 80 to); a trial that is over gives none.
func TestAllowlistSpec(t *testing.T) {
	a := &Agent{cfg: &Config{APIPort: 50000}, hy: &hy.Engine{AuthPort: 50001}}
	st := &proto.State{
		Xray: &proto.Xray{Inbounds: []proto.XrayInbound{
			{Tag: "n1", Config: []byte(`{"port":443,"protocol":"vless"}`), ACME: "vpn.example.com"},
		}},
		Relay: &proto.Relay{Port: 40123, Allow: []string{"198.51.100.10"}},
		Agent: proto.AgentSettings{ACMEPort: 8080},
		Allow: &proto.HostAllow{Addrs: []string{"203.0.113.10", "bad"}, TCP: []int{9100}},
	}
	spec := a.nftSpec(st)
	if spec.Allow == nil {
		t.Fatal("no allowlist in the table")
	}
	if !slices.Equal(spec.Allow.Addrs, []string{"203.0.113.10"}) || !slices.Equal(spec.Allow.TCP, []int{9100}) {
		t.Errorf("addresses and ports: %+v", spec.Allow)
	}
	if spec.Allow.Relay != 40123 || !slices.Equal(spec.Allow.RelayFrom, []string{"198.51.100.10"}) {
		t.Errorf("the relay: %+v", spec.Allow)
	}
	if spec.Allow.ACME != 8080 {
		t.Errorf("Let's Encrypt's port: %d, want the forwarded 8080", spec.Allow.ACME)
	}
	if !slices.Contains(spec.TCPPorts, 443) {
		t.Errorf("the protocol's port is not among the services: %v", spec.TCPPorts)
	}

	// no certificate kept here: port 80 stays closed; no forwarded port: 80 itself
	st.Xray.Inbounds[0].ACME = ""
	if spec = a.nftSpec(st); spec.Allow.ACME != 0 {
		t.Errorf("Let's Encrypt's port open without a certificate: %d", spec.Allow.ACME)
	}
	st.Solo = []proto.SoloNode{{NodeID: 2, Kind: "anytls", ACME: "a.example.com"}}
	st.Agent.ACMEPort = 0
	if spec = a.nftSpec(st); spec.Allow.ACME != 80 {
		t.Errorf("Let's Encrypt's port for AnyTLS: %d, want 80", spec.Allow.ACME)
	}

	st.Allow.Until = time.Now().Unix() - 1
	if spec = a.nftSpec(st); spec.Allow != nil {
		t.Errorf("a trial that ended reached the table: %+v", spec.Allow)
	}
	st.Allow = nil
	if spec = a.nftSpec(st); spec.Allow != nil {
		t.Errorf("an allowlist without one in the state: %+v", spec.Allow)
	}
}

// TestAllowlistTrialTimer: a trial schedules the state to be applied again when it ends - on the
// server itself, without the panel - and a kept allowlist or none cancels that.
func TestAllowlistTrialTimer(t *testing.T) {
	a := &Agent{}
	a.allowEnds(time.Now().Add(time.Hour).Unix())
	if a.allowTimer == nil {
		t.Fatal("no timer for the trial's end")
	}
	first := a.allowTimer
	a.allowEnds(0) // kept
	if a.allowTimer != nil || first.Stop() {
		t.Error("keeping it did not cancel the trial's end")
	}
	a.allowEnds(time.Now().Add(-time.Minute).Unix())
	if a.allowTimer != nil {
		t.Error("a timer for a trial already over (the table has none any more)")
	}
	a.allowEnds()
	if a.allowTimer != nil {
		t.Error("a timer without an allowlist")
	}
	// the allowlist's and the port policy's trials: the first to end
	a.allowEnds(time.Now().Add(2*time.Hour).Unix(), time.Now().Add(time.Minute).Unix())
	if a.allowTimer == nil || !a.allowTimer.Stop() {
		t.Error("no timer for the earlier trial")
	}
}
