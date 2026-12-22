//go:build linux

package listen

import (
	"net"
	"os"
	"testing"
)

// TestDiagAgreesWithProc: what the kernel says over netlink is what /proc says - and the owner found is
// this very process.
func TestDiagAgreesWithProc(t *testing.T) {
	var ports []int
	for _, a := range []string{"127.0.0.1:0", "[::1]:0"} {
		l, err := net.Listen("tcp", a)
		if err != nil {
			t.Skip(err)
		}
		defer l.Close()
		ports = append(ports, l.Addr().(*net.TCPAddr).Port)
	}
	u, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer u.Close()
	ports = append(ports, u.LocalAddr().(*net.UDPAddr).Port)
	raw, err := diagSockets()
	if err != nil {
		t.Skip("no sock_diag here: ", err)
	}
	s := Scanner{Loopback: true}
	proc, whole := s.procSockets("/proc/net")
	if !whole {
		t.Error("/proc/net was not read whole")
	}
	for _, port := range ports {
		var a, b *Socket
		for i := range raw {
			if raw[i].Port == port {
				a = &raw[i].Socket
			}
		}
		for i := range proc {
			if proc[i].Port == port {
				b = &proc[i].Socket
			}
		}
		if a == nil || b == nil || a.Addr != b.Addr || a.Inode != b.Inode || a.UID != b.UID || a.Proto != b.Proto {
			t.Fatalf("port %d: %+v, /proc says %+v", port, a, b)
		}
		o := s.Owners([]uint64{a.Inode})[a.Inode]
		exe, _ := os.Executable()
		if o.PID != os.Getpid() || o.Exe != exe || o.Start == 0 {
			t.Errorf("port %d: held by %+v", port, o)
		}
		// known already: no process is looked into again; one that ended is
		if again, whole := s.OwnersSince(map[uint64]Owner{a.Inode: o}, []uint64{a.Inode}); !whole || again[a.Inode] != o {
			t.Errorf("again: %+v", again)
		}
		stale := o
		stale.Start++
		if again, _ := s.OwnersSince(map[uint64]Owner{a.Inode: stale}, []uint64{a.Inode}); again[a.Inode] != o {
			t.Errorf("a number used again: %+v", again)
		}
	}
}

func TestBoxOf(t *testing.T) {
	id := "3f2a9c0de1b24c5d8e7f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5"
	for cg, want := range map[string]string{
		"0::/system.slice/docker-" + id + ".scope\n":                               id[:12],
		"12:pids:/docker/" + id + "\n":                                             id[:12],
		"0::/kubepods.slice/kubepods-pod1.slice/cri-containerd-" + id + ".scope\n": id[:12],
		"0::/machine.slice/libpod-" + id + ".scope/container\n":                    id[:12],
		"0::/lxc.payload.web/init.scope\n":                                         "web",
		"0::/system.slice/docker.service\n":                                        "",
		"0::/user.slice/user-0.slice/session-3.scope\n":                            "",
		"0::/system.slice/docker-looks-like-one.service\n":                         "",
	} {
		if got := boxOf(cg); got != want {
			t.Errorf("%q: %q, want %q", cg, got, want)
		}
	}
}
