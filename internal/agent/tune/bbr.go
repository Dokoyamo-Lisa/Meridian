package tune

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"

	"meridian/internal/proto"
)

const (
	ccPath    = "/proc/sys/net/ipv4/tcp_congestion_control"
	canPath   = "/proc/sys/net/ipv4/tcp_available_congestion_control"
	qdiscPath = "/proc/sys/net/core/default_qdisc"

	// read after /etc/sysctl.d/99-sysctl.conf, which stands for /etc/sysctl.conf: the last one counts
	sysctlFile  = "/etc/sysctl.d/99-zz-meridian-bbr.conf"
	modulesFile = "/etc/modules-load.d/meridian-bbr.conf"

	sysctlBody = `# Rosélune: BBR with the fq queue, set up from the panel. Remove this file to go back to the system's own.
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
`
	modulesBody = "# Rosélune: BBR with the fq queue\ntcp_bbr\nsch_fq\n"
)

const hostKernel = "this server's kernel belongs to its host (a container): BBR can only be turned on there"

func (e *Engine) word(p string) string {
	b, _ := os.ReadFile(e.path(p))
	return strings.TrimSpace(string(b))
}

// bbr has new connections use BBR and the network cards the fq queue - now, and after every restart.
// Nothing restarts, and connections already open go on as they are.
func (e *Engine) bbr(ctx context.Context) proto.TuneStep {
	st := proto.TuneStep{Key: "bbr", State: proto.TuneFailed}
	h := &proto.HostSetup{CC: e.word(ccPath), Qdisc: e.word(qdiscPath)}
	if h.Fast() {
		st.State, st.Detail = proto.TuneSkipped, h.CC+" with fq is on already"
		return st
	}
	if h.CC == "" {
		st.Detail = "the kernel does not say how it controls congestion"
		return st
	}
	want := "bbr"
	if strings.HasPrefix(h.CC, "bbr") {
		want = h.CC // a newer BBR stays
	}
	can := func() bool { return slices.Contains(strings.Fields(e.word(canPath)), want) }
	if !can() {
		_, _ = e.run(ctx, "modprobe", "tcp_bbr")
		if !can() {
			st.Detail = "the kernel has no BBR: it needs Linux 4.9 or later with tcp_bbr"
			if h.Qdisc == "" {
				st.Detail = hostKernel
			}
			return st
		}
	}
	_, _ = e.run(ctx, "modprobe", "sch_fq")
	set := func(p, v string) error {
		if e.word(p) == v {
			return nil
		}
		return os.WriteFile(e.path(p), []byte(v+"\n"), 0o644)
	}
	err := set(qdiscPath, "fq")
	if err == nil {
		if err = set(ccPath, want); err != nil && h.Qdisc != "" {
			_ = set(qdiscPath, h.Qdisc)
		}
	}
	switch {
	case errors.Is(err, syscall.EROFS), errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist):
		st.Detail = hostKernel
		return st
	case err != nil:
		st.Detail = "the kernel did not take it: " + err.Error()
		return st
	}
	if e.word(ccPath) != want || e.word(qdiscPath) != "fq" {
		st.Detail = hostKernel
		return st
	}
	if err := e.write(sysctlFile, strings.Replace(sysctlBody, "= bbr", "= "+want, 1), 0o644); err != nil {
		st.Detail = "it is on until the next restart only: " + err.Error()
		return st
	}
	if fi, err := os.Stat(e.path("/etc/modules-load.d")); err == nil && fi.IsDir() {
		_ = e.write(modulesFile, modulesBody, 0o644)
	}
	st.State, st.Detail = proto.TuneDone, want+" with fq is on for new connections, and after a restart"
	if !e.cards(ctx) {
		st.Detail += "; the network card takes fq at the next restart"
	}
	return st
}

// cards gives the network cards the internet is behind the new queue now. One set up by hand stays.
func (e *Engine) cards(ctx context.Context) bool {
	if e.Cards == nil {
		return false
	}
	all := true
	for _, dev := range e.Cards() {
		out, err := e.run(ctx, "tc", "qdisc", "show", "dev", dev, "root")
		f := strings.Fields(out)
		if err != nil || len(f) < 2 || f[0] != "qdisc" {
			all = false
			continue
		}
		to := ""
		switch f[1] {
		case "fq", "noqueue":
			continue
		case "pfifo_fast", "fq_codel", "pfifo":
			to = "fq"
		case "mq": // one queue for each of the card's own: they start again with the new default
			to = "mq"
		default:
			continue
		}
		if _, err := e.run(ctx, "tc", "qdisc", "replace", "dev", dev, "root", to); err != nil {
			all = false
		}
	}
	return all
}
