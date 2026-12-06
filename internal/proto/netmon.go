package proto

// ---------------------------------------------------------------- network monitor (Caps.NetMon, 1.7)
//
// The agent reads the headers of every packet that crosses the server's network interfaces
// (AF_PACKET, never the payload), keeps a table of the connections they belong to and reports:
//   - in Live.Net, what is happening now: the seconds since the last report and the connections that
//     carried something, busiest first;
//   - in Batch.Net, what the panel keeps: per minute, per remote address, per service and per program,
//     counted exactly once like traffic.
// The panel names services, countries and networks itself. A recording (ActionNetCapture) writes the
// headers of matching packets to a PCAP file the agent uploads to the panel.

// NetMonSettings is the network monitor's part of AgentSettings.
type NetMonSettings struct {
	On bool `json:"on"`
	// Ifaces: the interfaces to watch by name; empty = the ones with a route to the Internet
	Ifaces []string  `json:"ifaces,omitempty"`
	Filter NetFilter `json:"filter"`
	// Flows: the most connections one live report carries (default 200, at most 5000)
	Flows int `json:"flows,omitempty"`
	// Names: look up the names of the addresses the server talks to (reverse DNS, through the server's
	// own resolver)
	Names bool `json:"names,omitempty"`
	// Programs: find the program on the server that owns each connection
	Programs bool `json:"programs,omitempty"`
}

// NetFilter limits what the monitor counts (netmon.Filter).
type NetFilter struct {
	IP     int      `json:"ip,omitempty"`
	Protos []string `json:"protos,omitempty"`
	Ports  []string `json:"ports,omitempty"`
	Hosts  []string `json:"hosts,omitempty"`
	Not    bool     `json:"not,omitempty"`
}

// Limits the panel and the agent both hold the network monitor to.
const (
	NetMaxFlows       = 5000
	NetDefaultFlows   = 200
	NetMaxIfaces      = 16
	NetMaxHosts       = 1000      // remote addresses per batch (the rest in NetBatch.Rest)
	NetCaptureSecs    = 600       // longest recording
	NetCaptureBytes   = 256 << 20 // largest recording
	NetCaptureSnap    = 256       // most bytes kept of each packet
	NetCaptureMinSnap = 64
	NetCaptureChunk   = 1 << 20 // upload piece
)

// NetCounts: bytes and packets in (to the server) and out.
type NetCounts struct {
	BI int64 `json:"bi,omitempty"`
	BO int64 `json:"bo,omitempty"`
	PI int64 `json:"pi,omitempty"`
	PO int64 `json:"po,omitempty"`
}

// Add adds o to c.
func (c *NetCounts) Add(o NetCounts) {
	c.BI += o.BI
	c.BO += o.BO
	c.PI += o.PI
	c.PO += o.PO
}

// NetPoint is one second (Live) or one minute (Batch) of traffic.
type NetPoint struct {
	T int64 `json:"t"` // Unix seconds (the minute's first second)
	NetCounts
}

// NetFlow is one connection.
type NetFlow struct {
	P string `json:"p"` // tcp | udp | icmp | icmpv6 | arp | gre | esp | sctp | ip
	L string `json:"l"` // the server's side: address:port (address alone without ports)
	R string `json:"r"` // the other side
	// what it carried since the last report, and since it started
	NetCounts
	Total NetCounts `json:"t"`
	First int64     `json:"f"`            // Unix milliseconds
	Last  int64     `json:"z"`            // Unix milliseconds
	Flags uint8     `json:"fl,omitempty"` // TCP flags seen (FIN 1, SYN 2, RST 4, ACK 16)
	// By: who opened it - 1 the server, 2 the other side, 0 not known
	By   uint8  `json:"by,omitempty"`
	ICMP uint8  `json:"icmp,omitempty"` // the last ICMP type (ARP: the operation)
	Prog string `json:"prog,omitempty"` // the program that owns it ("kernel" for forwarded traffic)
	Name string `json:"name,omitempty"` // the other side's name (reverse DNS)
}

// NetIface is an interface the monitor can watch.
type NetIface struct {
	Name    string   `json:"name"`
	Up      bool     `json:"up"`
	Watched bool     `json:"watched"`
	Uplink  bool     `json:"uplink,omitempty"` // has a route to the Internet
	Addrs   []string `json:"addrs,omitempty"`
	Kind    string   `json:"kind,omitempty"` // ether | wireguard | tun | loopback | other
}

// NetLive is the network monitor's part of a live report.
type NetLive struct {
	On     bool       `json:"on"`
	Error  string     `json:"error,omitempty"` // why it is not watching (plain English)
	Ifaces []NetIface `json:"ifaces,omitempty"`
	Series []NetPoint `json:"series,omitempty"` // the seconds since the last report
	// Flows: the busiest connections since the last report - to a panel that answers ReportAck.Lean,
	// only while it asks for them (ReportAck.NetFlows), and the first report that has them again adds
	// the open connections that carried nothing since the last report (agents 1.6.6)
	Flows []NetFlow `json:"flows,omitempty"`
	Rest  NetCounts `json:"rest,omitzero"`  // what the connections not in Flows carried
	Open  int       `json:"open,omitempty"` // connections tracked now
	// since the monitor started: packets read, packets the capture lost because the server was too
	// busy to read them (the traffic itself is never touched), bytes the monitor keeps in memory
	Packets  uint64       `json:"packets,omitempty"`
	Drops    uint64       `json:"drops,omitempty"`
	Memory   int64        `json:"memory,omitempty"`
	Since    int64        `json:"since,omitempty"`
	Captures []NetCapture `json:"captures,omitempty"`
}

// NetHost is what crossed between the server and one remote address in a batch.
type NetHost struct {
	IP    string `json:"ip"`
	Name  string `json:"name,omitempty"`
	Conns int64  `json:"c,omitempty"` // connections that started
	NetCounts
}

// NetUse is what crossed for one service ("tcp/443") or one program in a batch.
type NetUse struct {
	Key   string `json:"k"`
	Conns int64  `json:"c,omitempty"`
	NetCounts
}

// NetBatch is the network monitor's part of a Batch.
type NetBatch struct {
	Minutes  []NetPoint `json:"minutes,omitempty"`
	Hosts    []NetHost  `json:"hosts,omitempty"`
	Rest     NetCounts  `json:"rest"` // hosts beyond NetMaxHosts
	Services []NetUse   `json:"services,omitempty"`
	Programs []NetUse   `json:"programs,omitempty"`
	Protos   []NetUse   `json:"protos,omitempty"` // by transport protocol
}

// Empty says whether the batch carries nothing.
func (b *NetBatch) Empty() bool {
	return b == nil || (len(b.Minutes) == 0 && len(b.Hosts) == 0 && len(b.Services) == 0 && len(b.Programs) == 0 && len(b.Protos) == 0)
}

// ActionNetCapture records packet headers to a PCAP file (args NetCaptureArgs); ActionNetCaptureStop
// ends a recording early (args NetCaptureArgs with only ID). The file goes up in pieces to
// NetCapturePath; how it goes is in Live.Net.Captures.
const (
	ActionNetCapture     = "net_capture"
	ActionNetCaptureStop = "net_capture_stop"
	NetCapturePath       = "/agent/v1/capture"
)

// NetCaptureArgs says what to record.
type NetCaptureArgs struct {
	ID       string    `json:"id"` // 32 hex digits, the panel's
	Seconds  int       `json:"seconds"`
	MaxBytes int64     `json:"max_bytes"`
	Snap     int       `json:"snap"` // bytes kept of each packet: the headers
	Filter   NetFilter `json:"filter"`
}

// NetCapture is how a recording goes.
type NetCapture struct {
	ID       string `json:"id"`
	State    string `json:"state"` // recording | uploading | done | failed
	Packets  int64  `json:"packets"`
	Bytes    int64  `json:"bytes"`
	Sent     int64  `json:"sent"`
	Started  int64  `json:"started"`
	Ended    int64  `json:"ended,omitempty"`
	Error    string `json:"error,omitempty"`
	Finished bool   `json:"finished,omitempty"` // the panel has it all
}
