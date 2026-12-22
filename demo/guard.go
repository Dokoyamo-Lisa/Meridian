package main

import (
	"strings"

	"meridian/internal/proto"
)

// What a demo server's agent says of its protections, its ports and its health check: the protections asked
// for are in force everywhere but on one server, one runs a container and a database that listens wider than
// it should, and one health check found a program that hides.

func (g *demoAgent) guard(t int64) *proto.GuardStatus {
	if g.asked == nil {
		return nil
	}
	st := &proto.GuardStatus{KeysOnly: "on"}
	at := t - t%60
	add := func(on bool, part string) {
		if !on {
			return
		}
		c := proto.GuardCheck{Part: part, State: "on", At: at}
		if g.s.idx == 2 && part == "updates" && g.checked == 0 { // checked on request, it works
			c.State, c.Why = "off", "another program holds the package system's lock"
			c.At = at - at%86400 // tried once a day
			c.Next = c.At + 86400
		}
		st.Checks = append(st.Checks, c)
	}
	add(g.asked.SSHBan, "ssh_ban")
	add(g.asked.KeysOnly, "keys_only")
	add(g.asked.StopMiners, "stop_miners")
	add(g.asked.Harden, "harden")
	add(g.asked.Updates, "updates")
	return st
}

func (g *demoAgent) inventory(t int64) *proto.Inventory {
	both := []string{"0.0.0.0", "::"}
	inv := &proto.Inventory{At: t, RulesAt: t - t%60, Ports: []proto.InvPort{
		{Proto: "tcp", Port: 22, Bind: "0.0.0.0", Binds: both, Family: "both", Service: "ssh", Program: "sshd", Path: "/usr/sbin/sshd", Unit: "ssh.service",
			Origin: "service", Active: true, Started: g.boot + 9, Rules: "open"},
		{Proto: "udp", Port: 53, Bind: "127.0.0.53", Binds: []string{"127.0.0.53"}, Family: "ipv4", Service: "other", Program: "systemd-resolved",
			Path: "/usr/lib/systemd/systemd-resolved", Unit: "systemd-resolved.service", UID: 101, Origin: "service", Active: true, Rules: "open"}}}
	for _, n := range g.s.nodes {
		p := proto.InvPort{Proto: "tcp", Port: n.Port, Bind: "0.0.0.0", Binds: both, Family: "both", Service: "proxy", Program: "xray",
			Path: "/var/lib/meridian/bin/xray", Unit: "meridian-xray.service", Origin: "service", Active: true, Started: g.started - 40, Rules: "open"}
		if strings.HasPrefix(g.kinds[n.ID], "hysteria") {
			p.Proto, p.Program, p.Path, p.Unit = "udp", "hysteria", "/var/lib/meridian/bin/hysteria", "meridian-hysteria.service"
		}
		if g.kinds[n.ID] == "wireguard" {
			p = proto.InvPort{Proto: "udp", Port: n.Port, Bind: "0.0.0.0", Binds: both, Family: "both", Service: "wireguard", Program: "kernel", UID: -1, Active: true, Rules: "open"}
		}
		inv.Ports = append(inv.Ports, p)
	}
	if g.s.idx == 1 {
		inv.Ports = append(inv.Ports, proto.InvPort{Proto: "tcp", Port: 5432, Bind: "0.0.0.0", Binds: both, Family: "both", Service: "other", Program: "postgres",
			Path: "/usr/lib/postgresql/16/bin/postgres", Unit: "postgresql@16-main.service", UID: 114, Origin: "service", Active: true, Rules: "some", From: []string{"10.0.0.0/8"}})
		inv.Published = []proto.InvPort{{Proto: "tcp", Port: 8088, Bind: "0.0.0.0", Family: "ipv4", Service: "other", Program: "nginx", Path: "/usr/sbin/nginx",
			Box: "3f2a9c0de1b2", Origin: "container", Active: true, To: "172.17.0.2:80", Rules: "open"}}
	}
	if g.s.idx == 3 {
		inv.Partial = "some programs could not be looked into: who holds a port may be unknown"
		inv.Ports = append(inv.Ports, proto.InvPort{Proto: "tcp", Port: 9100, Bind: "10.0.0.5", Binds: []string{"10.0.0.5"}, Family: "ipv4", Service: "other",
			Program: "unknown", UID: 998, Active: true, Rules: "closed"})
	}
	return inv
}

// health is one scan of the health check, every 15 minutes.
func (g *demoAgent) health(t int64) *proto.Health {
	if t-g.scanned < 900 {
		return nil
	}
	g.scanned = t
	h := &proto.Health{ID: "demo-" + g.hostname(), BaselineAt: g.started, ScannedAt: t}
	for _, part := range []string{"programs", "listeners", "firewall", "connections", "sign-ins"} {
		c := proto.Coverage{Part: part, At: t}
		if g.s.idx == 3 && part == "listeners" {
			c.At, c.Problem = g.started, "some programs could not be looked into: who holds a port may be unknown"
		}
		h.Coverage = append(h.Coverage, c)
	}
	if g.s.idx == 1 {
		const key = "deleted:/opt/render/worker"
		h.Active = []string{key}
		began := g.started - 7200
		h.Findings = []proto.Finding{{Seq: 1, Key: key, Kind: proto.FindProcess, Severity: proto.SevHigh, At: began, Lasting: true,
			Title: "A program runs whose file was deleted: worker",
			Detail: "Process 4127 runs /opt/render/worker as root. Its file /opt/render/worker no longer exists. An upgrade leaves such programs behind until they are restarted; " +
				"malware deletes itself after it starts. What speaks against it: its file lay outside the folders of the system's programs; no service or container started it.",
			Evidence: &proto.Evidence{At: began, PID: 4127, Start: uint64(max(began-600-g.boot, 1)) * 100, StartedAt: began - 600, Exe: "/opt/render/worker", Deleted: true, //nolint:gosec // seconds since boot
				Origin: "session", Unit: "session-12.scope", Parent: &proto.EvidenceParent{PID: 4101, Exe: "/usr/bin/bash", Unit: "session-12.scope"},
				Listens: []string{"tcp 127.0.0.1:7070"},
				Signals: []string{"its file lay outside the folders of the system's programs", "no service or container started it"}}}}
	}
	return h
}
