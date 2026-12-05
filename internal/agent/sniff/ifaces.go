package sniff

import (
	"bufio"
	"net"
	"os"
	"strings"

	"meridian/internal/proto"
)

type ifaceInfo struct {
	proto.NetIface
	Index int
}

// listIfaces lists the host's interfaces, marking those with a default route (IPv4 or IPv6) as
// uplinks: the ones the monitor watches unless told otherwise.
func listIfaces() ([]ifaceInfo, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	uplinks := defaultRouteIfaces()
	out := make([]ifaceInfo, 0, len(list))
	for _, i := range list {
		x := ifaceInfo{Index: i.Index, NetIface: proto.NetIface{Name: i.Name, Up: i.Flags&net.FlagUp != 0, Kind: ifaceKind(i)}}
		x.Uplink = uplinks[i.Name] && x.Kind != "loopback"
		if addrs, err := i.Addrs(); err == nil {
			for _, a := range addrs {
				if len(x.Addrs) < 32 {
					x.Addrs = append(x.Addrs, a.String())
				}
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func ifaceKind(i net.Interface) string {
	if i.Flags&net.FlagLoopback != 0 {
		return "loopback"
	}
	if b, err := os.ReadFile("/sys/class/net/" + i.Name + "/uevent"); err == nil {
		s := string(b)
		switch {
		case strings.Contains(s, "DEVTYPE=wireguard"):
			return "wireguard"
		case strings.Contains(s, "DEVTYPE=bridge"):
			return "bridge"
		case strings.Contains(s, "DEVTYPE=vlan"):
			return "vlan"
		}
	}
	if len(i.HardwareAddr) == 6 {
		return "ether"
	}
	if i.Flags&net.FlagPointToPoint != 0 || strings.HasPrefix(i.Name, "tun") {
		return "tun"
	}
	return "other"
}

// defaultRouteIfaces reads which interfaces carry the default routes.
func defaultRouteIfaces() map[string]bool {
	out := map[string]bool{}
	if f, err := os.Open("/proc/net/route"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			x := strings.Fields(sc.Text())
			if len(x) >= 8 && x[1] == "00000000" && x[7] == "00000000" {
				out[x[0]] = true
			}
		}
		f.Close()
	}
	if f, err := os.Open("/proc/net/ipv6_route"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			x := strings.Fields(sc.Text())
			if len(x) >= 10 && x[0] == strings.Repeat("0", 32) && x[1] == "00" && x[9] != "lo" {
				out[x[9]] = true
			}
		}
		f.Close()
	}
	return out
}
