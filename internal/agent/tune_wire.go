package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"meridian/internal/agent/hostfw"
	"meridian/internal/agent/listen"
	"meridian/internal/proto"
)

// The one-click setup (tune/): what the supervisor confirmed in the panel, done here step by step.

// tuneAction does a confirmed setup and has everything that knows the SSH port look again.
func (a *Agent) tuneAction(ctx context.Context, args json.RawMessage) (string, error) {
	var t proto.Tune
	if err := json.Unmarshal(args, &t); err != nil {
		return "", errors.New("the setup's settings cannot be read")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	res := a.tune.Do(ctx, t)
	if t.SSHPort != 0 || t.Finish || t.Cancel {
		a.pol.mu.Lock()
		a.pol.sshAt = time.Time{}
		a.pol.mu.Unlock()
		a.reapply() // blocked addresses and the port policy follow SSH to its port
	}
	b, _ := json.Marshal(res)
	return string(b), nil
}

// tcpTaken says whether something listens on a TCP port here, or Rosélune means to.
func (a *Agent) tcpTaken(port int) bool {
	for _, l := range (listen.Scanner{Root: "/", Loopback: true}).Sockets() {
		if l.Proto == "tcp" && l.Port == port {
			return true
		}
	}
	own, _ := a.healthOwn()
	return own.Ports["tcp:"+strconv.Itoa(port)]
}

// cards are the network cards the default routes leave by.
func (a *Agent) cards() []string {
	var out []string
	if v := a.hostRules(time.Hour); v != nil {
		for _, c := range []string{v.In4, v.In6} {
			if c != "" && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func (a *Agent) rulesNow() *hostfw.View { return a.hostRules(0) }

// hostSetup is how the host stands on what the setup does, for the panel.
func (a *Agent) hostSetup() *proto.HostSetup {
	if !runtimeOK() || a.tune == nil {
		return nil
	}
	return a.tune.Facts(a.runCtx)
}
