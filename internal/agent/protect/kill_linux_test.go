package protect

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"meridian/internal/proto"
)

// TestReusedPID: a step confirmed for a process that ended meanwhile never stops the one that has its
// number now - whether the start time or the program differs - and stops the very process it was for.
func TestReusedPID(t *testing.T) {
	path, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}
	cmd := exec.Command(path, "60")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	pid := cmd.Process.Pid
	e := &Engine{Root: "/", Dir: t.TempDir()}
	var start uint64
	var exe string
	for range 100 { // until it runs its own program
		if s, x, ok := e.procInfo(pid); ok && x != "" {
			start, exe = s, x
			if self, _ := os.Executable(); x != self {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	alive := func() bool { return syscall.Kill(pid, 0) == nil }
	for name, f := range map[string]proto.Fix{
		"another start":   {Kind: proto.FixStopProcess, PID: pid, Start: start - 1, Path: exe},
		"another program": {Kind: proto.FixStopProcess, PID: pid, Start: start, Path: "/usr/bin/no-such-program"},
	} {
		if _, _, err := e.stopProcess(1, f); err == nil {
			t.Errorf("%s: said to be stopped", name)
		}
		if err := e.kill(pid, func() bool { return e.isProcess(pid, f.Start, f.Path) }); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("%s: kill said %v", name, err)
		}
		if !alive() {
			t.Fatalf("%s: the process with the number now was stopped", name)
		}
	}
	if err := e.kill(pid, func() bool { return e.isProcess(pid, start, exe) }); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Error("still running")
	}
}
