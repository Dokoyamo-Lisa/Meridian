# Meridian status

Last updated 2026-12-22 (version 1.7.7).

## Tested for 1.7.7

- **Both databases**: the panel and database suites on SQLite and on PostgreSQL 17.12. `TestNoInternalErrors` calls every documented
  operation except those that ask other services or sign out, with nothing, odd and sensible input; `TestJobsRun` runs the periodic
  jobs on old data. On PostgreSQL both also fail on a statement it refused for how it is written, even where nobody was told.
- **The panel's pages** on the local demo panel, its data moved to PostgreSQL: 43 pages and tabs opened, and the buttons on them
  pressed one by one: no internal error; the only requests refused were forms sent empty. The users' own page was not opened there.
- **Following GitHub** (`TestCoreFollow`, `TestFollowDue`, `TestMove`): against a stand-in for GitHub and made-up programs - pre-releases,
  releases without all files, one server at a time, going back, passing a release over. The demo panel asked the real GitHub and found
  the current releases. **No real server has upgraded or rolled back a core by itself.**
- **Check now and the day's rest** (`TestCheckNow`, `TestGuardAgain`, `TestSteady`, `TestScanNow`), and on the demo panel, whose servers
  only answer as an agent would.
- **SSH's old port that cannot be closed** (`TestSSHMoveGivesUp`): against a stand-in, not a real server.

## Tested for 1.7.5

- **Subscription links written anew** (`TestRocketOffers`, `TestMieruLink`, `TestLoonAnyTLS`, `TestEncryptedVLESS`,
  `TestShareLinksRoundTrip`): the output for 19,200 combinations compared with the code before; every combination the panel accepts is the
  same. Not opened in Shadowrocket or Loon again.
- **One-click setup** (`internal/agent/tune`: BBR, the key, the SSH port moved in two steps with and without drop-in files, by systemd's
  socket, going back, staying put on every failure; `TestTune`, `TestTunePort`: skipping, a browser and a confirmation only, the old port
  closed only after proof or by hand, ports in use, provider ports, older agents, servers not connected yet, the port policy following):
  against made-up host files and commands, and on the local demo panel, whose servers only answer as an agent would. **Not run on a real
  server**: no real sshd, systemd, ufw, firewalld or SELinux was touched.
- **Turtle shell** (`TestShell`): who is let in, the trial, the way in, addresses that change, what a look from outside then says. The
  rules are the IP allowlist's (1.5.5); no real server was put in a shell.
- **Who is online** (`web/test/liveorder.test.ts`): on the local demo panel in Romance, Ice, Stranding and Farewell Letter (by night), at 1280
  and 375. 3.4% of the browser's main thread. Reduced motion was checked in the code only, not on a device.
- **Miners and busy programs** (`TestPoolPorts`, `TestMinersAtWork`, `TestBusyLimit`,
  `TestGuardStopsMiners`, `TestExpectedMinersAreSpared`): visitors' connections and a pool's port
  alone are no finding; the security mode hears only of known miners at work and spares expected
  ones; over 30% of a core for ten minutes is told once and notified. Only against made-up `/proc`
  files: not run on a real server, and no real process was stopped.
- **New servers start protected** (`TestNewServersGuardThemselves`): on in the state once the agent can,
  off stays off, not for a shared server; what new servers start with is as chosen, by a browser with
  a confirmation only. Not run on a real server: neither the kernel's settings nor the installing of the updates' package.
- **Ports: who holds them, how far they reach** (`listeners_test.go`: `TestListenerOwners`, `TestOwnPortTaken`,
  `TestWiderReach`, `TestPublishedPorts`, `TestOldBaseline`, `TestIncomplete`): against made-up `/proc`, unit and rule files. A
  port taken over, a restart, an upgrade, an old baseline without holders and an incomplete look. Not run on a real host with
  containers.
- **Programs without a file, and what was seen** (`TestDeletedPrograms`, `TestEvidence`, `TestEvidenceKept`): as above; the
  panel keeps the first look and a later other process.
- **Reused process numbers** (`TestReusedPID`): with real processes on Linux - a process that is not the one found is left alone.
- **Protections in force** (`TestGuardJudge`, `TestGuardsNotInForce`, `TestProtectionStates`): in force, not, waiting, stale and unknown.
- **Seen from outside** (`TestListening`, `TestPartlyVerified`, `TestReachProviderPorts`, `internal/reach`): against local listeners and a stand-in; on
  the local demo panel (its servers have documentation addresses, so nothing real was tried).
- **Security › Listening, evidence, states**: on the local demo panel at 1280 and 375, in English and Simplified Chinese, in
  Romance and Silent Night; in Traditional Chinese the list of ports only.
- **What the panel itself costs**: 0.46% of a core with the overview open and 0.38% without, with eight simulated servers on this
  machine. The agents' savings from looking less often were not measured on a real server.
- **The Security page**: on the local demo panel - ticked for one and for every server, the
  confirmation, saved and read back; Silent Night at 1280 and 375, Romance at 1280, in English and
  Simplified Chinese; the old addresses (`/access`, `/settings?tab=security`) lead to their new
  place. Not looked at: Traditional Chinese, a shared server's row.
- **Health in Audit** (`TestReadAllRisks`): on the local demo panel with made-up risks, in Silent
  Night at 1280 and 375 in Simplified Chinese - the list, Mark all as read and its question, the
  history, a server's page with and without a serious risk, the old address.
- **Limits, and changing many at once** (`TestBulkUsers`): on the local demo panel in Simplified
  Chinese at 1280 and 375 - three users given a device limit and a blocked site together, each
  keeping the rest; the servers' four windows opened for two, not saved; every old Monitor address
  leads to its new place. Not looked at: Traditional Chinese, hundreds of users, real servers.
- **Live speeds on a channel of their own** (`TestSpeedChannel`, `TestLiveSpeedWatch`,
  `TestKernelCounters`, `speedstream_test.go`): the agent's own cost on this machine, without Xray, nftables
  rules or users: 0.40% of a core at two a second, 0.375% before at one a second. Not measured on a
  real server, where the old way also started `nft` and asked Xray about every user.
- **IP2Location LITE** (`TestAltDownload`, `TestAltRecords`, `TestIPDatabase`): against a stand-in for the
  download. **Never run against the real service** - that needs somebody's account - so the names of the
  files, the form of their records and their accuracy are not confirmed; a file the panel cannot read is
  refused and DB-IP stays.
- **Protocols as a list, Server lines, a user's and a server's form** (`TestCheckLine`): on the local demo panel
  at 1360 and 390, in English and Simplified Chinese; three protocols given an exit and a backup together;
  the user form and the list with 64 servers (stand-in data in the page). The check of a line was seen with made-up
  answers only. Copying two protocols, removing them again, a site blocked on two at once and a user's note were
  saved for real there. Traditional Chinese: only the list and its windows. Not looked at: real servers.
- **Compressed API answers** (`TestAPIGzip`): 47 KB of servers became 8 KB in the browser.
- **Silent Night**: a new look (`silentnight`) with its own panel and status page layouts, looked at
  by hand on the local demo panel. The status page as it is now: at 1440 by night (the map, the string
  of lights and a day's words, a server's details, the lines), in a desktop window by day, its last
  scene, the couple on the lake, at 1440 and 375 by day and by night,
  at 768 (the first window) and 375 by night, with every server offline, and its first window in
  Simplified Chinese. The panel: the overview
  at 375 and in a desktop window by day; Routing, Monitor, Audit, Access and a user's page at 1440 by
  night; the other pages, both sign-in pages and the panel in Simplified Chinese before the last changes to the
  map and the headings. Farewell Letter's map, which shares code with it, looks as before by day and
  by night. Not looked at: Safari, real phones, Traditional Chinese.
- **The lantern** (`TestBuiltinMarksMatchWeb`, `TestMarkIn`): its loading and its light opening the
  page stopped at several moments, by day and by night, on the status page at 1440 and 375; the
  sign-in page, the header, the tab's icon, the logo setting, and Farewell Letter's own loading
  screen. The movement after signing in was looked at stopped, not signed through.

## Tested for 1.7.4

- **Block page and kinds of site** (`TestBlockKinds`, `TestBlockedPage`, `TestBlockedPageLook`,
  `TestBlockedPageVisitor`, `TestBlockPage`): a built-in kind turned off (its sites then count as
  other blocked sites and are not sent to servers), sites added and left out, a kind of the
  supervisor's own with its escaped reason, bad kinds refused (names, an address as a site, twice,
  more sites than an agent takes), the words of a removed kind going with it. In the browser on the
  local demo panel: the new page in English and Simplified Chinese, and the settings adding a kind,
  saving it and its page.
- **Farewell Letter 1.7.4**: looked at by hand on the local demo panel at 1440 and 375 wide, by day
  and by night: the night lines' pulse moving (the canvas changes from frame to frame; before, every
  frame was drawn with no time passed), a city with five servers (stand-in data in the page) as one
  marker and its list, switching day and night with the map zoomed, its list and details open, a
  tap on a city's light on a phone, both sign-in pages and the dashboard band. Not looked at: Safari,
  real phones, Traditional Chinese.

## Tested for 1.7.3

- **Subscriptions for the apps of December 2026** (`TestSurgeVLESS`, `TestSurgeHysteria2Salamander`,
  `TestLoonGRPCAndReality`, `TestQuantumultXNewProtocols`, `TestGolden`, `TestSoloKinds`, `TestAnyTLS`,
  `TestEveryAcceptedProtocolWorks`): Surge's VLESS, HTTPUpgrade and Salamander lines, Loon's gRPC and
  REALITY over gRPC and XHTTP, and Quantumult X's Hysteria2, mieru and AnyTLS lines were checked field
  by field against each app's manual (manual.nssurge.com Policies, nsloon.app Node, the
  crossutility/Quantumult-X sample.conf v1.9.0) and kept in `testdata/golden`. Every Quantumult X line
  that uses TLS turns its certificate check on. Not run in the apps themselves (none has a parser to
  run here, and the e2e VM is not on this machine).

- **Farewell Letter** (`TestPageLooks`, `TestBuiltinMarksMatchWeb`, the UI type check and tests, the
  Chinese catalogs): looked at by hand on a copy of a local demo panel with eight demo servers, at
  1440x900 and 390x844, light and dark, English and Simplified Chinese: the sign-in page (both faces),
  the loading screen fading on the dashboard, the dashboard, the status page by day (the band, the
  figures, the postal map with its letters and postmarks, the stamps, the two letters) and by night
  (the sign, the map's roads of light, also across the map's cut and with every city offline, the
  lines, the departure boards); the map's markers, cards and details in both faces - London and
  Frankfurt sharing a marker at the whole map and standing apart after one click, dragging, the zoom buttons, Ctrl and the wheel (the wheel alone scrolls the
  page and says how), next and previous, Escape giving the focus back to the card, the details as a
  sheet at the bottom on a phone, the markers for cities beyond either side (now also with a real click: the map took it as a drag
  before), the cards keeping clear of the zoom buttons; the compact details beside the map down to
  620 wide; by night the city lights and the glass cards, at 1200, 820 and 375 wide (a marker with
  servers offline, its red part, only by its style: every demo server was online); the day/night switch on
  the dashboard and the status page (night on a light device and back, the choice kept across pages and
  reloads and cleared when it matches the device, the scroll kept, the bars on a phone). Not looked at:
  the switch on the panel's sign-in page (it would have meant signing out). Nothing on it is wider than the screen. Not yet looked at: the users' page
  (`/me`) and the block page in this look, and Safari.
- **The letter mark**: the same pieces in Go and the web (`TestBuiltinMarksMatchWeb`), its tab icon,
  its animation on the sign-in page and the loading screen.

## Tested for 1.7.0

- **The block page** (`TestBlockPage`, `TestBlockedPage`, `internal/agent/blockpage`, `TestRenderBlockPage`,
  `TestBlockPageOutbounds`): off by default and on only with a confirmation and an https page; the
  general settings cannot change it; only the supervisor's own servers with agent 1.7.0 get it, as two
  blackhole outbounds the agent turns into redirects to its loopback service; nftables lets that mark
  reach those two ports and nothing else; the service answers only with a redirect, its certificate
  names no site, and slow or oversized requests are cut off; the built-in page escapes the
  supervisor's words and runs no script. Looked at by hand on a local demo panel (settings, page,
  speed-test button); not yet on a real server.
- **Speeds every second while watched** (`TestLiveSpeedWatch`, `TestLiveReports`): the Monitor's live
  tab and the supervisor's dashboard ask for it, a plain look or a public visitor do not; agents go
  back to their pace 15 seconds after the last ask. On the local demo: speeds changed every second
  with the tab open and every 10 seconds again after it was closed.
- **Fixed addresses in the port policy** (`TestPortPolicyFixedAddresses`), **access control**, the
  Protocols jump bar and the Servers cards: UI tests and by hand on the local demo.

## Tested for 1.6.6

- **The panel's pages** (`web/test`, the type check): every page builds as its own download; the
  Chinese catalogs hold every new text. Looked at by hand on a local demo panel (Romance and Ice):
  Overview, Servers, Users, Monitor, Settings and a server's page, whose activity loads only once
  scrolled to.
- **The light server list** (`TestServerBriefs`): what `?view=brief` carries, that it carries no
  secrets and is lighter than the full list, and that it needs a signed-in supervisor.

- **Lean parts** (`TestLiveSameLean`, `TestSameMask`): an older panel is spared only `LiveSlow`; a
  panel that answers `Lean` is spared the lean parts (as bits), an unchanged `Applied` and the speeds it
  adds up itself, and puts every part back as it was; everything again after a panel restart and
  every 5 minutes.
- **Speeds** (`TestSumRates`, `TestLeanReports`, `TestLiveSpeed`): the same per-user speeds from whole
  reports, agents without per-protocol speeds and lean reports.
- **The panel takes every age of report** (`TestLeanReports`): whole, 1.6.5's named parts and lean;
  a lean report with no copy on the panel is answered so that the next one is whole.
- **The answer** (`TestReportAnswer`): `lean`, no `server_time`, `net_flows` while Network's overview
  or connections were asked for in the last 2 minutes and while a connection rule exists.
- **Connections on request** (`TestLiveFlowsOnRequest`, `TestTableOpen`, `TestNetLiveWithoutFlows`):
  left out but still counted in the history; the open quiet ones added when wanted again.
- **Connection log** (`TestPresenceThin`): the same first, last and connections as with every report.
- **Sizes** (`TestReportSizes`, `-v` for the figures in `docs/reports-audit.md`).
- **Not tested**: the leaner reports end to end in the VM.

## Tested for 1.6.5

- **Presence** (`TestPresence`): a long connection Xray's list forgot still counts; a closed one does
  not, though Xray still lists it; two users behind one address apart; a fresh connection before
  the access log has it; an address behind a CDN and a host without the connection table by Xray's
  list.
- **Lighter reports** (`TestLiveSame`): unchanged parts left out once the panel keeps them, put back
  by the panel, a changed part sent; everything again after a panel restart or a panel without a copy.
- **Paging** (`TestPaging`), the report interval default, UI typecheck and tests, `go test -race` of
  the panel.
- **Not tested**: in a browser, and end to end in the VM (`TestSetupScript` cannot run in the sandbox
  it was built in). `make check` not run for this release.

## Tested for often visited sites (1.6.4, not released)

- **Folding** (`TestSiteOf`): YouTube's, X's, GitHub's and ChatGPT's own names into their sites,
  two-level public suffixes (bbc.co.uk, example.com.cn, example.co.jp), addresses (IPv4, IPv6,
  mapped), a single label; background names matched on the host (time.nist.gov yes, time.com no).
- **Ranking** (`TestDestSites`): older rows named by the backfill; a site visited at three hours ranks
  above a burst of 80 connections in one hour, and below it by connections; background names and
  addresses hidden by default and listed when asked; one user's sites; one site's names; a bad sort
  and a signed-out caller refused.
- **In the browser** (a local test panel with made-up reports, never production): the tab, a row's
  names and people, the sort orders, old links, a user's page, Simplified Chinese on a phone, the
  empty and no-match states; Network › Now with domains and networks and no table wider than its
  column.

## Tested for the network monitor (1.6.3)

- **Packets and connections** (`internal/netmon`): IPv4 TCP, IPv6 UDP cut short, a VLAN-tagged
  Ethernet frame and a cut header; the flow table's counts, series and limit; address sets and lists;
  filters; a PCAP file written, read back and imported with directions guessed; the IANA registry
  loaded (over 10,000 services).
- **Capture** (`internal/agent/sniff`, in a network namespace with `unshare -rn`): TCP and UDP on the
  loopback counted through the TPACKET_V3 ring, and a short recording written; skipped without the
  right to capture.
- **Panel** (`TestNetMonitor`, `TestNetListsAndFavorites`, `TestNetCapturesAndImports`): live reports
  sanitized and served per account, history counted once for a resent batch, per-server settings
  checked and sent to the agent, alert rules raising events with their cool-down, blocklists and
  favourites marking connections, recordings uploaded in pieces with wrong offsets refused and the
  file checked as PCAP, imports analysed; user sessions and read-only tokens refused.
- **Not tested yet**: real agents in the e2e VM, a busy host's drop counts, a recording resumed
  after an agent restart, other byte orders and link types in imports.

## Tested for audit and performance (1.6.1)

- **Change log** (`TestChangeLog`, `TestRedact`): browser, token and failed changes logged with who and
  how, reads not; passwords and the token itself never in the log; a change followed to the revision
  that carried it and the agent's answer (waiting for a restart); a revision listing its changes;
  search by channel and result; a token cannot turn the log off, a browser can, and that change is
  logged; nothing logged while off.
- **Gaps** (`TestCollectionGaps`): records an agent left out and reports that never came are gaps, a
  resent report adds none, unknown kinds are ignored; what the settings do not collect is listed.
- **Health history** (`TestHealthHistory`): a finding with its evidence, its condition stopping and
  holding again, a decision, a new baseline and scans that did not come.
- **Forwarding attribution** (`TestForwardAttribution`): a removed rule's traffic keeps its user,
  authorization and what it was, the late report included.
- **Agent**: the outbox is written when counts, a batch in flight or baselines changed and not for an
  idle report or an acknowledgement, a restart resends an acknowledged batch under its number, records
  over the limits are counted as dropped (`TestOutboxWrites`); WireGuard names only from answers valid
  when the connection started, never relabelled, ambiguous when shared (`TestNamesAtStart`).
- **Shared answers** (`TestSharedAnswers`): 8 viewers at once compute once; a stale answer is not
  served.
- **Measured** (`BenchmarkIngestReport`, `BenchmarkOverviewViewers` in `perf_bench_test.go`, run
  against 1.6.0 in a worktree; `TestOutboxWriteVolume`): see the changelog. `BenchmarkListeningPorts`:
  0.45 ms per read with 340 sockets here - read up to twice a second before, every 10 seconds now.
- **In a browser** (a local panel on data migrated from the previous build): the Audit page's five
  tabs, a redacted password, a change linked to its revision.
- **A simulated fleet** (`TestFleetLoad`, `MERIDIAN_FLEET=1`; the same file run against 1.6.0 in a
  worktree): 200 servers reporting every 10 seconds over HTTP, sealed and signed like agents, each
  report with 25 users online, their traffic, addresses and destinations; 10,000 users; 16 people
  with the overview and live traffic open; 2 minutes, on one 5-core arm64 machine. 1.6.0 → 1.6.1:
  processor 2.37 → 0.30 cores; heap at the peak 354 → 77 MB; reports p95 386 → 14 ms (p99 766 →
  19 ms); overview p95 338 → 51 ms, live traffic p95 247 → 51 ms. Database writes unchanged:
  about 246 KB per report under this load (16.5 GB an hour), against 80 KB when reports come one at a
  time - not explained yet. Telemetry: 8.4 KB per report, about 3 MB an hour per server.
- **Real agents** (`test/e2e/agent-measure.sh`: a panel and an agent in private
  user, network and mount namespaces, the agent's files on an overlay, no systemd; a server with two
  kernel forwards and no protocols; 5 minutes after 30 seconds' settling). 1.6.0 → 1.6.1: processor
  0.14% → 0.14% of a core; memory 14.0 → 14.9 MB on average, 16.8 → 15.2 MB at most; disk writes
  3.5 → 0.7 MB an hour; agent ↔ panel traffic 975 → 955 KB an hour. An idle server: what the agent
  saves on a busy host (socket tables read every 10 seconds, not with every live report) is not in
  these figures.
- **Not measured**: a real fleet of machines, recovery after a long outage.

## Tested for users' port forwarding (1.6.1)

- **Panel** (`TestUserForwarding`, `TestUserForwardingNeedsAgent`, `TestUserTargetChecks`): only the
  supervisor gives authorizations (a user session and a read-only token are refused); one per user
  and server; users see and change only their own rules; destinations on the server itself, private,
  link-local, metadata and local names refused unless allowed; the port range, networks and rule count
  held; a user's port refused to the supervisor's forwards; usage counted up plus down on the
  authorization, kept when a rule is removed (and counting what the server still reports for it); 80%
  and 100% events; out of data, ended, turned off, user paused and ports narrowed each stop the rules
  and the way back brings them back; a rule turned off by the supervisor stays off for the user;
  reset usage; revoking and deleting the user remove the rules; an agent without the capability gets
  none.
- **Agent** (`TestUserForwards`, `TestCutStale`): the nftables rules - shared limits, source sets,
  DNAT only to allowed addresses, the input guard, a state with the reason for each rule that can't
  run; and which forwards' connections are forgotten.
- **Port policy** (`TestUserForwardsInPortPolicy`): users' running rules are approved as kernel
  forwards in a server's port policy.
- **Both pages in a browser** (a local panel, a server marked as connected, no real agent): the
  user's Port forwarding section (rules, data meter, a private destination refused with its message)
  and the supervisor's tab (authorization, rules, turning a rule off through the confirmation, the
  server page naming the rule's owner).
- **Real traffic** (`TestForwardingNetns`, `MERIDIAN_NETNS=1` under `unshare -rnm`: the panel's
  rules compiled through the hub, applied by the agent's nftables engine, TCP and UDP between three
  network namespaces, the agent's counters reported back; passed 3 times in a row): TCP and UDP
  forwarded; usage within +0.2% (upload) and +1.9% (download) of what the client moved - the IP and
  TCP headers; the shared 16 Mbit/s limit holds at 99-102% of 2,000,000 bytes/s for one download, two
  together, an upload, and an upload and a download at once (each way on its own) - the kernel's
  limiter lets the first second or so through at about 1.5 times the rate (its bucket starts full;
  the users' own speed limits since 1.5 do the same); sources; open connections end within 50 ms
  when the user turns a rule off, the authorization ends or is turned off, a private network is
  taken back, and as soon as the allowance is used up (3 MB allowance: the download ended at
  3.05 MB, 0.1 MB counted past it, reports every 0.5 s); a rule the user turned off stays off when
  the authorization is turned off and on; reset usage brings the rules back; a rule to an address of
  the server the panel does not know is refused by the agent with its reason, and runs once "self"
  is allowed; a removed rule's last traffic counts; a supervisor's forward runs beside them.
- **Not run**: a name re-resolving to a private address on a real server.

## Tested for 1.6.0

- **Managing access** (`TestPortPolicyConvenience`): the usual ports approved in one go and the rest
  listed; approvals copied from a server with SSH on 22 to one with SSH on 2222 - SSH to 2222, the
  same program's port copied, a port another program serves there skipped; tokens refused; one entry
  on two servers with each server's own SSH port and its own credential, the same name refused; the
  server's access summary (trial, applied, the problem); an approved port taken by another program
  raising one alert and one event, not repeated for the same state.
- **The apps' scripts** take several credentials (one per server) in one setting.
- **Stranding status page in a browser** (a local panel with stand-in agents), 800 px and phone
  width: figures on one line, labels aligned, text fading under the bottom edge; the Windows rules
  checked to apply (data-os) - not on a Windows machine with its fonts.
- **Not run**: the panel's Stranding top bar in a browser; Windows itself.

## Tested for the port policy (1.6.0)

- **Real traffic on two servers** (`test/policy/netns.sh`): two network namespaces side by side, SSH
  on 22 on one and 2222 on the other, each with clients in a namespace of their own and real programs
  listening (`TestPolicyNetns`). Before the policy everything gets in; with it: an entry's IPv4 address
  and IPv6 /64 reach SSH, other addresses time out (no reset), an entry does not reach a port it is not
  bound to, a user's registered address reaches the users' port but not SSH, a port open to everyone
  takes IPv4 and IPv6, unapproved and unused ports are silent. A new address replaces the old one while
  a connection already open stays; a port another program took closes and says which program; a
  stopped service closes and opens again when it is back; a new port stays closed; nftables refusing
  the new rules (an injected failure) leaves the policy in force, reports the revision wanted and the
  error, and the next try applies; a reboot (tables gone, the hold loaded) holds everything until the
  agent applies the policy, which keeps a port another program took closed; the trial's end lets
  everything in again.
- **The agent** (a /proc made for the test): what listens with program, unit, user and family; a
  client's UDP socket left out; nothing approved lets nothing in; Hysteria2's hopping range with its
  port; entries reach their approved ports only; the relay's servers; a port taken by another program
  or the same program as another user without a unit closed; an invalid policy refused with the last
  good one kept (five kinds); none ever good: no policy, said so (`TestPolicyInventoryAndSpec`,
  `TestPolicyKeepsLastGood`).
- **The panel** (`TestPortPolicy`): candidates only until approved; approving needs a fresh inventory
  and a served port, from a browser (tokens read only); turning it on confirmed, a trial, kept, ended
  by the job; older agents refused; entries per server (another server's port refused), the
  credential shown once; reports over HTTPS only, with the credential, the IPv4 address replaced and
  the IPv6 /64 beside it, the same report and the same address later changing nothing, a late report
  refused, a private address, a server's own and a clock an hour ahead refused, another server's
  entry untouched; Applied only for the agent's report of that revision, the agent's error shown;
  users' registered addresses apart from entries; a revoked credential refused and its addresses gone,
  a new one working; a removed entry's credential refused; the apps' files carrying the DIRECT rule
  and no credential.
- **In a browser** (a local panel with a stand-in agent speaking the real protocol): ports listed,
  approved with a confirmation, an entry added with its credential shown once, the policy turned on
  as a trial, and Applied shown once the agent acknowledged the revision.
- **Not run**: the apps' files in Loon, Surge, Stash, Egern, Quantumult X and Shadowrocket themselves,
  and the scripts on Windows and macOS (built from each app's documentation - see
  docs/port-policy.md); an agent on a real server rebooting (the hold's systemd and OpenRC units were
  not started by a real init system).

## Tested for 1.5.5 (the IP allowlist)

- **The agent's table**: rendered with the allowlist and loaded by nft 1.0 (`nft -c`, every ruleset of
  `TestDumpRulesets`); real traffic between two network namespaces: an unlisted client is refused on
  a host port (SSH) and still reaches a protocol's port and a port kept open, and a listed one gets
  in - the change taking effect at once, both ways. Hostile entries, ports and interface names never
  reach the ruleset (`TestAllowFrom`, `TestRenderAllow`); a trial past its end gives no allowlist.
- **The agent**: the relay port for the relayed servers only and Let's Encrypt's check port while a
  certificate is kept (`TestAllowlistSpec`); a trial schedules its own end, keeping it cancels that
  (`TestAllowlistTrialTimer`).
- **The panel**: turned on per server, browser only and confirmed, never without an address, its
  trial, keeping it and the job that ends it; servers that did not turn it on, older agents and shared
  servers get nothing; the limit (5 to 30, the shared list and a server's own together); registering
  by token - an address confirmed, a new one added, the oldest not pinned removed from a full list,
  refused when all are pinned, read-only tokens refused; the panel's own server keeping the panel's
  ports open (`TestAllowlist`, `TestAllowlistKeepsYouIn`, `TestAllowlistLimit`,
  `TestAllowlistRegister`, `TestAllowlistPanelServer`).
- **A specific address on a specific server** by token: added, moved and removed on that server only,
  a pinned entry kept from a token (`TestAllowlistServerRoutes`).
- **Users' own device limit**: chosen on their own page only (not the supervisor's session), within
  the plan's limit (30 without one); the devices over it turned away by a routing rule for that user
  alone - another user on the same address untouched - and let back when it is removed
  (`TestUserOwnDeviceLimit`).
- **Users registering their address** (po0's way): the server's state lists only its users'
  registered addresses with the allowlist's and the panel's; an empty list applied (nobody gets in);
  registering from the page and with the personal key, confirming without the rate limit, one new
  address a minute, the oldest making way at reg_ips, IPv6 as its /64, a server's own address and a
  private one refused, each user's own, a new key stopping the old one, the supervisor's list and a
  lower reg_ips keeping the newest (`TestUsersRegisterAddresses`); the agent's `users_in` chain
  (`TestRenderUsers`, `nft -c`) and real traffic between namespaces: a protocol port refused to an
  unregistered address and to another user's, open to a registered one, SSH untouched.
- **Dynamic addresses without a switch**: a server set by IP moves to the IP its agent reports;
  a name is followed once it resolves to the server, then reported when it lags behind or does not
  resolve; a Cloudflare name is never followed; Cloudflare keeping works as before
  (`TestDynamicDNSName`, `TestCloudflareDynamicDNS`).
- **Not run**: the Loon plugin, Surge and Shadowrocket modules in the apps themselves (their syntax
  follows the apps' documented formats: network-changed scripts, DIRECT rules; the one-tap install
  links were not tried on a phone); an agent applying it on a real server (the VM); the server page's section, the new
  Settings layout and the users' page control in a browser (typechecked and built; the earlier
  Settings layout was exercised).

## Tested for 1.5.3 (DrawBridge, Servers Explorer, Monitor sessions)

- **The newest cores and apps**: every accepted protocol combination, on an IPv4 address, an IPv6
  address and a domain, checked by Xray 26.11.9 (139 server configurations, 441 proxy-pass outbounds),
  sing-box 1.12.25 and 1.14.4 (393) and mihomo 1.19.34 (447); the same with Xray 26.3.27, for servers
  not upgraded yet. Xray 26.11.9's source was read for what it changed in what the panel writes:
  X-Forwarded-For needs a trusted header now (CDN protocols name Cloudflare's), a REALITY minimum
  client version is still off by default, unencrypted VLESS and Trojan outbounds to public addresses
  are refused (the panel never writes one). Hysteria 2.14's source: one ACL key at a time.
- **Loon's lines** for mieru, Snell, XHTTP and VLESS Encryption checked field by field against its
  manual (nsloon.app, Node); not run in Loon itself (no parser to run).
- **Upgrading mieru, Snell and AnyTLS**: the panel queues it only for agents that can do it, refuses a
  read-only token, and the agent builds and vets for Linux; the upgrade itself (downloads, the users'
  processes restarting) was not run - it needs a server with systemd and users on those protocols
  (the VM).
- **Not run**: snell-server 6 (a beta whose protocol may still change: servers stay on 5.0.1).

- **DrawBridge on a local panel with 12 servers in 9 countries** (no agents: protocols wait for them):
  drew new lines on the chart, edited a line (with the warning when a server is shared with another
  line), added a backup route crossing two servers, reordered, promoted and deleted backups from their
  right-click menus, took a server out of a line, deleted a line with the clean-up of protocols made
  only for it; each change checked against the API afterwards. The map: dragging, Tidy up, and every
  strand measured clear of the boxes it passes. Romance and Stranding looks, wide and narrow windows.
- **Servers › Explorer**: every number filter, country chips (one and several), the search keys, the
  groupings and orders, and the page link keeping the view; Classic unchanged.
- **Monitor › Live › Sessions** with made-up live data for 45 users on 12 servers (the test servers
  have no agents): finding a user by name, address, place and network, Enter, the orders, the card, and
  the list view.
- **Not run**: lines and backups carrying real traffic through agents (the VM); the PostgreSQL suite; an
  upgrade on a real panel.

## Tested for 1.5.1 (the console, and reports read before their signature)

- **The console with a real agent** (a local panel, agent 1.5.0 in a Lima VM): before the fix every
  console closed 8-10 seconds after it opened (the timeline showed "closed the console after 10s");
  after it, a console stayed open over 90 seconds with idle stretches, ran commands, took Ctrl-C (a key
  event with its key code), ran top full screen and followed the window to full screen. A test checks
  that a lifted idle limit no longer ends a WebSocket read (it fails on the old code).
- **Fake reports against a local panel**: before the fix 8 unauthenticated 32 MB reports raised its
  memory from 38 to 297 MB, growing with each one. After it, reports without valid headers are refused
  unread (memory flat at 40 MB), and 40 with a real server's id and a fresh time left it around 250 MB,
  no longer growing with their number. Tests check that a report from nobody known is not read and that
  the gate's limits hold.
- **A look for other holes** (anonymous calls to every route, read-only tokens on every GET, path
  traversal on the file routes, SQL built from strings, HTML from data in the UI, the logo's SVG, the
  Telegram sign-in, plugins' API calls, agents' action results): nothing else found.
- **Not run**: the PostgreSQL suite; an upgrade on a real panel.

## Tested for 1.5.0 (the live view, fixed)

- **Every page with 700 ms of network latency at 0.5 s reports** (Chrome's network emulation, a local
  panel with the demo fleet): before the fix Monitor showed nothing in 16 seconds; after it, 18 pages and
  tabs (Overview, Servers, a server, Protocols, Routing, Users, a user, Monitor's five tabs, Access,
  Settings, the status page's overview, servers, events and a server) show their content, the live ones
  keep refreshing (Monitor: 21 answers in 5 seconds), no script errors. The only error answers were
  401s that are expected (/api/me before signing in, /api/portal/me for the supervisor).
- **Speed with a real agent in the VM**, a steady 300 KB/s download through VLESS REALITY (Vision): with
  speeds over one report, at 0.5 s the user read as idle in 24 of 50 samples and at 1 s in 22 - the
  kernel's per-address counts showed the same pauses, so the download itself comes in bursts. Over 5
  seconds at least: 0 of 50 idle at 0.5, 1, 2, 3 and 10 s in two runs (one earlier run had 4 idle
  samples at 0.5 and 1 s that did not come back), averages 309-362 KB/s. A 5 MB download at 0.5 s
  counted 5,036,238 bytes.
- **Not run**: many servers at once; agents of 1.4.9 against this panel (their speeds keep the old
  one-report measure until they upgrade); the PostgreSQL suite; an upgrade on a real panel.

## Tested for 1.4.9 (agents reporting up to twice a second)

- **A local panel and the VM's agent built from this branch**, the interval switched in the panel's
  settings: in 30 seconds the agent sent 6 reports at 10 s, 58 at 0.5 s, 31 at 1 s and 14 at 3 s
  (packets to the panel, counted in the VM). Its CPU: about 1 % at 10 s and 1.4 % at 0.5 s (2 cores);
  Xray 0.1 % at most. At 0.5 s the panel applied 6 batches and wrote the server's last-seen time 16
  times in 30 seconds. A 5 MB download through VLESS REALITY at 0.5 s counted 5,036,093 bytes for the
  user - the download and three requests, once. Settings shows the choices; Monitor said "Updates every
  0.5 s". By tests: the interval's values, what agents get, the agent's reading of it, the batch in
  flight, one rate point a second.
- **Not run**: an agent from 1.4.8 against this panel at 0.5 s (it reads only whole seconds from 5, so
  it keeps 10 s); many servers at once; the status page and the Overview checked by eye at 0.5 s; the
  PostgreSQL suite.

## Tested for 1.4.8

- **The Minecraft look** in headless Chrome on a local panel with the demo fleet: the status page's
  overview, Servers, Events, a server's details and its three tabs, the full-screen globe, the panel's
  overview, users, servers, protocols, monitor, settings, a server and the new user dialog in dark glass, mostly at 1440 px, some at 1366, 768 and 390 px; the menu's place in wide and
  upright windows. Outage days and overloaded servers were set by hand in the page to see their blocks.
- **Not run**: every width after the last changes; the users' subscription page in this look, which
  falls back to a system font; the panel's remaining pages one by one; Safari and Firefox; the PostgreSQL
  suite; an upgrade on a real panel.

## Tested for 1.4.7

- **The Time look** in headless Chrome on a local panel with the demo fleet: the status page at 1440,
  768 and 390 px, the panel's overview at 1440 and 390 px, the sign-in page at 1440 px. The dial on
  the left at each width, its hands matching the browser's time, mounted on entering Time and removed
  on leaving it. The hands' angles by `web/test/timedial.test.ts`.
- **Not run**: the panel's other pages in Time at each width, checked one by one; the users'
  subscription page's Time rules in a browser since the last changes; the PostgreSQL suite; an upgrade
  on a real panel.

## Tested for 1.4.6

- **The MCP tools** (`speed_now`, `server_network`, `update_user`'s blocked sites, `set_agent_upgrades`)
  by tests through the MCP endpoint and the real API paths: read and full tokens, the setting off,
  the address masked.
- **Not run**: with a real AI client; the PostgreSQL suite; an upgrade on a real panel.

## Tested for 1.4.5 (a local panel, a VM running the agent, real clients)

- **Agents upgrading by themselves**: a panel built as a newer version; the VM's older agent upgraded
  itself 25 seconds after the panel came up, with nobody asked. The agent's process changed; those of
  Xray, Hysteria2 and AnyTLS did not. By tests: offline, newer, shared and current agents left alone,
  the setting off, no retry within six hours.
- **Blocked sites for one user**: `test/e2e/sites-live.sh` with two users, the list on one of them on
  VLESS, AnyTLS and mieru: blocked there; not on the protocols left unticked; nothing for the other
  user. In mieru the name asked for counts, not one in the connection.
- **Overview**: 41 servers at 1440 px: the two columns equal, eight servers and a line to the rest;
  the status page's list folded at 1440 and 800 px. The user's form in a browser.
- **Speed in the list of users**: sample figures in a browser, at desktop and phone width; the figures
  themselves are Monitor › Live's, tested for 1.4.3.
- **Not run**: the PostgreSQL suite; an upgrade from 1.4.4 on a real panel.

## Tested for 1.4.4 (a local panel, a VM running agent 1.4.4, real clients)

- **Blocked sites**, `test/e2e/sites-live.sh` on VLESS REALITY, Shadowsocks, Hysteria2, AnyTLS and
  mieru: `anthropic.com` blocked by name, by subdomain and with only the address in the request;
  other sites reached; everything back after emptying the list, with nothing left in the
  configurations. Xray's process stayed the same throughout, Hysteria2 restarted once, mieru and
  AnyTLS only at the confirmed restart. Set and refused in the protocol form in a browser.
- **Network profile**: real RIPEstat, PeeringDB and list data for a public resolver's address; the
  page's DOM, API answers, scripts, styles and storage searched for the address: not found.
- **Time**: the panel, the status page, the users' pages and the sign-ins, at desktop and phone
  width.
- **Not run**: the PostgreSQL suite; VMess, Trojan, SOCKS5 and HTTP with a blocked site (the same
  rule as VLESS and Shadowsocks); an upgrade from 1.4.3 on a real panel.

## Tested for 1.4.3 (a local panel, two VMs running agents 1.4.3, real clients)

- **Speed now, through a proxy pass**: Tokyo passing a Shadowsocks protocol on to Osaka (VLESS
  REALITY), sing-box in a client namespace downloading at a set rate. A 2 MB/s download read
  2.1 MB/s for the user, once, from their one address on Tokyo; the servers' network read about
  4.4 MB/s (the data arrives at both servers). Osaka's counting table held Tokyo's address, and its
  agent left it out of the report. With a direct protocol too, the user's total was both downloads.
- **The counting table** (`inet meridian_rate`) checked by nftables 1.1.6 on Linux 7.0 and loaded in
  a network namespace: 1 MB sent through a veth counted under the sender's address.
- **Monitor** in a browser with that traffic: Live grouped by user, History's three views, old
  links (`?tab=dests`) landing in History; Destinations by visits.
- **Vampire Princess**: the panel (overview, Monitor) at 1360 px and 375 px, the status page (no
  globe) and the users' page.
- **Status page availability**: the restart and downtime rules by tests (Go and `node --test`);
  shared certificates filling in the domain by tests and in the protocol editor's logic.
- **Not run**: the PostgreSQL suite; the look on Safari's own fonts (checked in the app's browser).

## Tested for 1.4.2 (an audit's findings, each with a regression test)

- **Every fix** has a test that fails on the code before it where that could be run (Go: `make check`
  clean - race tests, vet for macOS and Linux, staticcheck, govulncheck; the UI: the first
  `node --test` tests in `web/test`, run by `make test`).
- **Firewall**: the full ruleset the agent can write - per-user speed limits on Xray's ports, users'
  own server ports and WireGuard tunnel addresses (forward hook), the country rule, SSH blocks - and
  the elements the agent adds as devices connect, checked by nftables 1.1.6 on Linux 7.0 (`nft -c`)
  and loaded in a network namespace. No traffic run through the limits.
- **Status page in a browser** (a local panel with eight servers, two of them in Tokyo, the table
  folded after six): the globe from the keyboard (Tab, arrows, Enter, F, + and -, Esc) and the mouse,
  the focus at each step; the chooser of a shared pin; full screen with `/api/status` answering 403
  on the next refresh (the sign-in, the globe closed, the page scrolls).
- **Ping page in a browser**: a target whose last round was all lost reads *no answer*; a monitor of
  2 minutes edits as *2 min*.
- **Not run**: the PostgreSQL suite (its SQL rewrite is tested), traffic through speed limits.

## Tested for 1.4.1 (local panel with the demo's servers and users)

- **Users' page**: on a phone (375 px) and on a desktop, as a user with a quota, one without a limit,
  one out of data and one whose access had ended, with and without the supervisor signed in too: the
  header keeps the clock, ended access reads *Access ended* in red.
- **Postmodern look**: the panel (overview, servers, users, a window) at 1360 px and 375 px, the
  status page's overview (no globe) and the users' page at desktop and phone width; text contrast
  4.5:1 or more on the paper and every colour block. Romance still shows the globe.
- **Confetti logo**: drawn the same by the panel and the app (`TestBuiltinMarksMatchWeb`, the tab
  icon included), checked at 16-160 px on light and dark pages and in Settings › Panel › Logo.
- **Shadowrocket and Loon subscriptions**: every share link read back (`TestShareLinksRoundTrip`,
  mieru's link included), the golden subscriptions, `go test -race ./internal/...` and
  `GOOS=linux go vet ./internal/...` clean.

## Tested for 1.4.0 (local panel 1.4.0 in an Ubuntu 26.04 VM, its 1.3.2 data upgraded in place)

- **Upgrade from 1.3.2**: the VM's panel binary replaced (migration 28 ran on its data); its agent
  upgraded from the panel. The agent prepared the server at once: Xray 26.3.27 and Hysteria 2.13.0
  *in place*, nftables, WireGuard, time and the public address checked.
- **A server that ran before gets nothing without asking**: with Hysteria's files removed (the server
  never had it, as far as the agent knows) the agent showed *Hysteria not installed* and downloaded
  nothing; **Install** downloaded it from its official GitHub release, checked, in seconds - the event
  says *installed on request*.
- **Reinstall**: every core downloaded again and checked, the proxies cleared and built again from
  the panel: Xray came back with a new process id on the same port with the same keys; no apply
  error. The same from **Servers** with the server ticked (bulk), and the setup script did not run
  again.
- **Clean reinstall**: the protocol was removed in the panel, the agent cleared its cores and set-up,
  restarted, downloaded fresh Xray and Hysteria from GitHub, and ran the setup script once more -
  after the new cores (the first try ran it seconds before them; fixed: the script waits until the
  server is prepared). Twice, through the page and through the API.
- **Setup script**: saved from the browser with a confirmation; it ran as root (`id -u` 0,
  `MERIDIAN_SETUP=1`), its output and exit code 0 shown on the page.
- **Security mode**: turned on from a signed-in browser (an API token is refused); SSH reported
  *takes keys only*; a harmless program named like a crypto-miner (it only sleeps) was stopped by
  itself within one health check and its program moved into quarantine; turned off again, SSH kept
  its own setting.
- **Cloudflare warning**: a camouflage site resolving into Cloudflare's addresses showed the red box,
  and saving asked *Save anyway*. (The lab's own DNS was rewritten by a proxy tool on the machine, so
  a hosts entry stood in for Cloudflare's answer; the unit tests cover every kind of name.)
- **Phones (375 px)**: no page wider than the screen any more (a long link in an event widened the
  server's page to 550 px); the health check's risks keep their full width; quick search, the
  reinstall dialogs, the setup script and the protocol form (Port and Name at once) checked.
- **Fixes found on the way**: a server without mieru, Snell or AnyTLS reported an error about their
  list once its folder was gone; the health check's excuse for a reinstalled core now survives the
  agent's restart and is used up at the next scan; uninstalling an agent stops users' own servers.
- **VLESS · TLS · Vision with real clients**: with a self-signed certificate, sing-box 1.14.2 and
  mihomo 1.19.32 connected through it (204 each, `test/e2e/matrix.py`); both configurations carry
  `xtls-rprx-vision` and pin the certificate, none turns certificate checks off; the share links for
  Xray-based apps leave it out (they cannot pin). REALITY on the same server: 204 in all three clients.
- **PostgreSQL 18.6**: the panel, database and backup suites, migration 28 included. `make check`
  clean; the release's SHA256SUMS.sig verifies with the key panels carry.

## Tested for 1.3.2 (local panels; Ubuntu 26.04 VMs)

- **A new panel's actions after a reinstall**: an agent that had run actions 27-31 for one panel was
  installed again for a brand-new panel at the same address and as the same server number - its
  record of done actions stays - and that panel's action 31, a restart, ran (Xray got a new process
  id); before, it was skipped as done. Installed then for a third panel at another address, the
  agent dropped its old record (written the way agents up to 1.3.1 did, without times) and its old
  state; that panel's action 27 ran too.
- **Upgrade from 1.3.1**: both lab servers' agents upgraded from the panel; Xray and the six users'
  own servers (Snell, mieru, AnyTLS) kept their process ids. The upgrade action ran once; the first
  action after it was recorded with its time.
- **IPv6-only note**: a panel reached at an IPv4 address asks for a domain name with an AAAA record,
  and no note suggests a relay.
- **PostgreSQL 18.6**: the panel, database and backup suites. `make check` clean.

## Tested for 1.3.1 (local panel; Ubuntu 26.04 VMs, real clients in a network namespace)

- **The 1.3.0 hole, shown and closed**: with agent 1.3.0, a Snell user reached a page that listened
  only on the server's loopback and SSH on a private address through their own Snell server; VLESS
  did not. After the upgrade to 1.3.1 the account `meridian-solo` appeared (no shell, no home), the
  running Snell servers kept running as root and the panel showed **restart needed**; pressed, they
  ran as `meridian-solo`, and the same probe was refused for the loopback and the private address
  while public sites by name loaded (204, 200) - DNS through the server's own resolver. mieru (mita)
  and AnyTLS (sing-box) the same. The health check did not flag the new account.
- **AnyTLS**: two users' sing-box 1.14.2 processes (checksum checked), each on its own port, the
  self-signed certificate pinned: sing-box (the PEM) and mihomo 1.19.32 (the SHA-256) connected
  (204); a wrong pin was refused by both. 50 MB at about 13.5 MB/s, counted per user (50.3 MB with
  TLS). Strict mode: the user's data ran out mid-download, the download was cut and new connections
  refused, their mieru and Snell servers stopped too; a higher quota brought them back by
  themselves. Every subscription format checked with sing-box 1.12.25 and 1.14.3 and mihomo 1.19.32.
- **Restart everything**: Xray, two Snell, two mieru and two AnyTLS processes got new process ids,
  then the agent restarted, and the result reached the panel.
- **Protective steps, on a staged break-in** (a "miner" run from `/tmp`, an SSH key added for root,
  an account that can sign in, a service started at boot, a cron file, a setuid program in `/tmp`,
  SSH passwords on, 80 failed sign-ins from one public address): the check found all of it, each
  with the right button; each step was done and checked on the server (process gone and its
  program in quarantine, key out, account locked and its processes stopped, service off, files in
  quarantine, `sshd -T` saying keys only - the SSH session in use kept working -, the address in
  nftables' SSH block), then each was undone and checked again (all back; the stopped process stays
  stopped).
- **PostgreSQL 18.6**: the panel, database and backup suites.

## Tested for 1.3 (local panel; three Ubuntu 26.04 VMs on one shared network)

- **Out of data, every protocol**: a user with a 30 MB quota downloading 90 MB through VLESS REALITY,
  Shadowsocks, VLESS XHTTP, VMess WebSocket, Trojan REALITY, SOCKS5, HTTP proxy, Hysteria2,
  WireGuard, mieru (TCP and UDP) and Snell (with mihomo and sing-box): the panel marks them out of
  data within one report, their running download is cut at once - the client's connection and the
  server's connection to the site both gone - new connections are refused, and another user keeps
  working throughout. Reset usage, a higher quota and a new cycle each bring them back at once. Xray
  and Hysteria2 keep their process (no restart).
- **Loose mode** (one minute, in the test): what was open went on after the data ran out, a new
  connection during the grace was refused, and when the minute ended everything was cut.
- **Live counting**: with Xray's zero-copy relay switched off (`XRAY_BUF_SPLICE=disable`), long
  VLESS Vision, SOCKS5 and HTTP downloads count as they flow; an already running Xray showed
  **restart needed**, and the restart from the panel applied it.
- **Speed limits, live, one download each**: 300 then 200 Mbps then none, changed in the panel while
  it ran - REALITY 306/203, Shadowsocks ~300/~200, WireGuard 304/206, mieru TCP 304/205, Snell
  306/~200 Mbps, back to full speed at once. Hysteria2 with the link's declared bandwidth: 288 and
  193 Mbps steady (behind an emulated 1 Gbit/s line with 40 ms). Without a declared bandwidth
  Hysteria2 and mieru over UDP stall under any limit - hence the rules in the changelog.
- **mieru and Snell**: each user's own process and port (mita 3.38.0, snell-server 5.0.1, checksums
  verified), connecting with mihomo (mieru TCP/UDP, Snell 4 and 5) and sing-box (Snell 4);
  counting, quota cut and live limits as above.
- **Proxy passes**: every entry (VLESS REALITY, Shadowsocks, VLESS XHTTP, VMess WebSocket, Trojan
  REALITY, SOCKS5, HTTP) through every exit on a second server (VLESS REALITY, Shadowsocks,
  Hysteria2, Trojan REALITY, VMess WebSocket): 35 of 35 reached a destination only the exit server
  can reach, and none reached one only the entry server can. Through two imported external nodes:
  6 of 6. Relay chains across three servers (entry, relay, exit): 3 of 3 left only from the last
  server. A chain back to its own server is refused.
- **Rosélune and Romance**: two panels started with 1.2 data - one still called Meridian (it took
  the name Rosélune, the rose and the Romance look), one with a name of its own and the Umbrella look
  (it kept its name, look and the umbrella) - each with one event saying so. In a browser at 1440 and
  390 px, in Romance, Umbrella, Ice and Paper: the panel's pages, windows and menus, the sign-in
  among falling petals, the status page with its globe and a server's history, a user's own page,
  subscription pages, the loading screens, the rose and umbrella assembling and opening into the
  page. Text contrast measured (4.5:1, the faintest 3:1). The guide's 29 screenshots were taken
  again from a rehearsal on a fresh panel and VM: the agent installed with the pasted command, a
  REALITY protocol, two users, a real client connected through the link, a passkey added with
  Chrome's virtual authenticator.
- **The globe** draws the earth while no server has a location yet (it waited for one before).

## Tested for 1.2 (local panel; a fresh Ubuntu 24.04 VM)

- **Passkeys**: added and used in Chrome with its virtual authenticator - on a local panel and on a
  VM panel upgraded from 1.1.0 with `install-panel.sh --upgrade` (PostgreSQL, migration 24): the
  passkey made at Settings › Security signs in from the sign-in page without the two-factor code;
  the session list marks it. Tests with a software authenticator cover a used or foreign challenge,
  another origin, no user verification, a counter going back, a turned-off account, a removed
  passkey, API tokens, IP addresses and another name than the panel's.
- **Sign-in limits**: the guard and network-ban tests (3 failures per address, 5 per username from
  new addresses, 10 per IPv4 /24 or IPv6 /24 within an hour); known addresses and passkeys get in.
- **The user guide** (doc.losantos.space) was written from a rehearsal on a fresh VM: the installer
  (with its errors for a missing root and a wrong DNS record), the first sign-in, a password change,
  two-factor sign-in, a server added with the pasted command, a VLESS · REALITY protocol, two users,
  their own page on a phone, a real client connecting with the link (204 and a 5 MB download), the
  user online in the panel, pausing and resuming, a command-line backup and a password reset.

## Tested for 1.1 (local panel)

- **Looks**: Umbrella and Romance on the panel, the status page (globe, charts, a server's history)
  and users' pages in a browser at 1280 and 390 px; Settings › Look sets what a new visitor sees
  (`data-default-tone`, before the first paint), a viewer's own pick in the palette menu wins, and
  the menu marks the look on screen wherever it was picked. The panel's tests cover the setting
  (`TestDefaultTone`).

## Tested for 1.0 (local panel; Ubuntu VM with systemd, Alpine VM with OpenRC)

- **PostgreSQL**: the whole panel test suite passes on PostgreSQL 18 as on SQLite
  (`MERIDIAN_TEST_PG`), with no statement refused. A copy of a working panel's data (36 tables)
  moved to PostgreSQL with `meridian db to-postgres`; the panel served from it (sign-in with a
  differently-cased username, servers, users, charts, status page, Telegram links) and moved back
  with `to-sqlite`: every table's count the same (bar the test's own sign-in), integrity and foreign
  key checks clean. The installer on Ubuntu set up PostgreSQL (role, database, peer sign-in over the
  local socket), started the hardened service on it, and `db status` reported it.
- **Ping monitors and a server's history**: both VMs measured ICMP every 10 s and TCP every 30 s;
  the panel was stopped for 150 s - every round measured meanwhile arrived afterwards (no gap), while
  the minute metrics show the outage hatched. The details drawer's charts (area, line, bars; smooth
  or as measured; 1 h to 30 d), the chart picker (kept per browser), the synced crosshair and the
  visitor view (only public monitors, no addresses, no count of connected people) checked in a
  browser at 1280 and 390 px.
- **Telegram**: the Mini App flow in a browser with signed launch data - not linked: the sign-in
  links the account and opens the user's page, whose Telegram panel lists it; linked: straight to
  the page; the supervisor's account lands in the panel, and creating an API token from that session
  is refused. Bot flows (codes, /usage, /unlink once a month, the supervisor's private chat, changes
  only by listed or linked accounts) are covered by tests against a stand-in Telegram API.

- **External nodes as proxy pass exits**: Alpine's VLESS REALITY, Shadowsocks 2022 and WireGuard
  protocols imported from a user's share links, and Hysteria2 written as a link with its
  certificate's SHA-256 (plain and with Salamander); a Shadowsocks protocol on the Ubuntu server passing
  through each: three requests and a 5 MB download each (204, 200), the far end's log showing the
  connections; the Ubuntu server's Xray process never restarted (same PID throughout).
- **Traffic rules, live on the servers**: a domain rule through one external node and a site-list
  rule (geosite) through another while everything else left directly; a block rule placed before
  them; a load balancer taking turns (3 and 3 connections to its two members); a rule to a protocol
  on the other server arriving there under the server's own identity (r1); all without an Xray
  restart. A fastest-first balancer asked for one restart ("latency checks for a load balancer that
  picks the fastest member"), ran at random until then, and picked by latency after the click.
- **Found and fixed by these tests**: a random or round-robin load balancer made Xray refuse the
  whole configuration (Xray needs latency checks for a balancer's fallback - only fastest-first ones
  have one now); on OpenRC a core that died and stayed a zombie counted as running (a Hysteria2
  protocol had been down since boot while the panel said running) - it now counts as dead and is
  started again.
- **Upgrade from 0.7.4**: a test opens a database made by 0.7.4 (servers with every kind of
  protocol, a proxy pass, server and protocol code, protocols on their own addresses, an IPv4-only
  server, users, a forward, a block), migrates it and compiles every server: each gets exactly what
  0.7.4 sent it.

## Tested for 0.7.4 (local panel)

- **IP addresses off the status page**: with "Show IP addresses" off (now the default) neither a
  visitor nor the supervisor got an address in the status data, and the supervisor's signed-in
  status page showed none (no address chips, no address in the text); switched on, both got every
  address again. Settings shows the switch whenever the status page is on, with what it does.

## Tested for 0.7.3

- **Addresses behind NAT**: a server's status page entry lists its address set by hand, then the
  public IPs its protocols give users (their own address or the one set for links; host names and
  private addresses left out), then the one its agent found - checked by a test, which also checks
  that none of them reaches visitors with "Show IP addresses" off. Found on a live panel: three
  servers behind the same NAT all showed only the shared outbound address.

## Tested for 0.7.2 (local panel, Ubuntu and Alpine VMs)

- **Public status page**: a visitor got the umbrella while loading, then every server: the table with
  each server's IP address and paid period ("in 4 days" in amber), cards with address, system
  (OS, architecture, cores, memory, disk), load, memory and disk used of total, bandwidth this month
  with sent / received / today and the reset, uptime, connections and "paid until"; a server's panel
  with addresses (click to copy), resources, system and bandwidth. The JSON a visitor gets has no
  price, currency, user, protocol, port or token (a server with a price set). At 390 px the cards'
  details fit. The paid-period warning appears only for the supervisor.
- **Sign in at the top right**: a user landed on their own page (servers, protocols, WireGuard
  tunnels) and kept Overview / Servers / Events, with their own use in each server's panel; signing
  out returned to the public page; the supervisor signed in from the same form and got every server.
  The sign-in page hides the button that leads to itself.
- **Switches**: with "Show IP addresses" off visitors got no addresses (the supervisor still did);
  with "Show the servers to everyone" off visitors got `401` and the sign-in only; the same on the
  status page's own domain; a wrong API token is refused rather than treated as a visitor.
- **Linux only**: `make release` builds the panel tarballs and the command-line tool for Linux
  (amd64, arm64) only; the code still builds on macOS for running the panel during development.

## Tested end to end for 0.7.1 (local VMs: Ubuntu with systemd, Alpine with OpenRC)

- **Agent upgrades** 0.7.0 -> 0.7.1 through **Upgrade all agents**, and again per server: Xray,
  every Hysteria2 node and the realm forwards kept their PIDs on both servers.
- **The operator's own inbounds** (server code, a VLESS one with its user and a SOCKS5 one with an
  account): adding, pausing and resuming a user left their listening sockets as they were (same
  socket inode, same Xray PID); changing the inbound itself re-opened it with the new user.
- **A Hysteria2 protocol Hysteria refuses** (advanced settings with an unknown bandwidth unit): the
  apply error names the protocol and gives Hysteria's reason, the server page's core row says
  "not running: failed to load server config: ..."; fixing the settings cleared both and the node
  started, without Hysteria's update check. Other cores untouched.
- **Kernel forward ports with a country rule**: allow-only JP on the server; a connection from the
  server to 1.1.1.1 / 1.0.0.1 with source port 30080 (a kernel forward's port) worked (301), no
  packets dropped by the rule; a client on a Chinese address was still refused, and got in again
  once the rule was removed. The ruleset loads on nftables (Ubuntu and Alpine).
- **Rotating the token of a proxy-pass entry**: the pass kept working after the rotation and a full
  recompile of the exit; after reinstalling the agent with the new command both ends switched to
  new credentials and the pass worked (Xray PID unchanged).
- **Protocol window**: a Hysteria2 bandwidth change asked "Restart this protocol?", a port change
  "Devices must refresh (port) ... Hysteria2 also restarts once"; Escape closed only the
  confirmation (the window kept the edit); saving restarted only that node. Making a protocol
  pass-only asked first. Labels focus their fields.
- **Proxy pass through two servers** (a third Alpine VM for the far exit): Ubuntu entry -> Alpine
  relay -> far exit carried traffic (204); the relay's log showed the entry's pass user going on to
  its own exit, the far exit's log the relay's pass user leaving directly. The entry's card showed
  the chain; the protocol window listed the relay as "Alpine Test · REALITY :10001 → C Test ·
  REALITY", offered the relay only exits that leave the internet themselves, and locked the far
  exit's pass with the reason. Far exit turned off: entry and relay both blocked (no direct exit),
  back on: 204 again, no Xray restart on either. A third pass was refused by the API.
  (Test-setup note: on Alpine VMs without nftables, plain-UDP DNS from Xray was answered by the Mac's
  network with fake addresses, which the private-address guard rightly blocked; DNS over HTTPS in
  the server's Xray code avoided it.)
- **Users' page**: WireGuard tunnels with file and QR code; protocol names as in the apps. With the
  API failing (502) the page said the panel cannot be reached and recovered by itself when it was
  back; signing out while unreachable said it failed and kept the session, and worked afterwards.
- **Certificates**: each card shows its ID; the renewal command shown (pipe + `curl -K`) replaced the
  certificate as is.

## Tested end to end this round (local VMs: Ubuntu with systemd, Alpine with OpenRC)

- **A protocol's own Xray settings** (panel 0.6.1, agent 0.5): a REALITY protocol's code added two
  outbounds and two rules - one site through its own freedom outbound, another into its own
  blackhole - live (same Xray PID), while the same sites through Shadowsocks on that server were
  untouched. The merged inbound kept REALITY, its port and its three users, with sniffing and
  sockopt merged in. Code Xray refuses (an unknown outbound protocol) showed Xray's reason on the
  server and the running configuration stayed; removing the code restored the original.

- **Every protocol with real clients** (`test/e2e/matrix.py`) on the Ubuntu server: 62 of 62 work in
  sing-box, mihomo and Xray - names without the server prefix for named protocols, WireGuard now
  IPv4 only (no `::/0`).
- **One address per protocol**: with a second address on the VM, two VLESS protocols shared port
  9443 on 192.168.64.222 and 192.168.64.2 (`ss` shows both), each with a `bind-n<id>` outbound
  sending from its address; a third on all addresses was refused. Both carried traffic.
- **Access per protocol**: a user given one protocol got exactly that one in their link and it worked;
  the same protocol refused that user's id on another protocol of the server.
- **IPv4 only**: Xray took it live (same PID) with the `direct-ipver` outbound; Hysteria2 configs got
  mode 4; traffic flowed.
- **Shared certificate** on the Alpine server: files written root-only, Xray took it live (same PID)
  and the agent reported it served within about a minute; a replacement was installed within 10 s
  and served after Xray's reload.
- **Configuration code**: a routing rule from the operator's JSON blocked one site live (same Xray
  PID) while others passed; a Hysteria2 YAML setting was merged (Meridian's auth kept) and the
  protocol restarted once and worked; a `dns` section stayed "restart needed" across the agent's
  checks (it used to drop after one) until the restart, which applied it.
- **Firewall rules** for WireGuard SNAT and IPv6 NAT checked with `nft -c` on nftables 1.1.5 and 1.1.6.

## Tested end to end in the local VM (0.4.0)

A Lima VM (Ubuntu, arm64) runs the agent; the panel runs on the Mac; real clients run in a network
namespace inside the VM (`test/e2e/`).

- **Every protocol with real clients** (`test/e2e/matrix.py`): 22 protocols on one server - VLESS
  (REALITY over raw / gRPC / XHTTP; TLS over raw with Vision / gRPC / HTTPUpgrade / XHTTP), VMess
  (raw, WebSocket+TLS, gRPC, HTTPUpgrade), Trojan (raw / WebSocket / gRPC with TLS), Shadowsocks
  (2022 and classic), SOCKS5, HTTP, Hysteria2 (plain and obfuscated), WireGuard. Each proxy in each
  subscription format was used for a real request: **53 of 53 work** - sing-box (20 proxies from the
  sing-box format), mihomo (22 from the Clash format) and Xray (11 from the share links). A format
  contains exactly the protocols the panel says it supports.
- **Never insecure**: no format contains `insecure`, `allowInsecure` or `skip-cert-verify`;
  self-signed certificates are pinned (mihomo `fingerprint`, sing-box `certificate`, Xray's
  `pinnedPeerCertSha256` checked by hand: right pin works, wrong pin is refused).
- **No restarts**: adding 18 protocols, an agent upgrade and an import with take-over all happened
  with the same Xray process (PID unchanged throughout).
- **Country rules**: a client on a Chinese address kept requesting every 2 s while CN was blocked:
  the open connection stopped within one request, the exception for its address restored it, and
  removing the rule kept it working.
- **Import with take-over**: an Xray with its own users (VMess, Shadowsocks 2022, VLESS REALITY)
  installed as `xray.service`; the scan found it running with its users; the import created the users
  and protocols, stopped and disabled the old service, and the devices' *original* configs kept
  working on the same ports.
- **Usage per user and server**: the user's own page showed the test traffic under the right server,
  today and this cycle.
- **Devices**: one client connected through VLESS REALITY and Hysteria2 at once showed as one device
  on the user's page ("Lima Test · REALITY, Hy2", 1 of 3 allowed) and on the server's row.
- **Public address behind NAT**: DB-IP and Cloudflare both answered over HTTPS with the right address.
- **The deploy skill, rehearsed from scratch** (`skills/meridian-deploy`): in the VM, the release
  archive was checked against `SHA256SUMS` and installed with the release's `install-panel.sh`; then,
  exactly as the skill says, `meridian token` (refused as root, with the fix), settings and logo
  through `api.sh` (a logo with a script refused with the reason), a server created, its install
  command run, `wait-server.sh` READY, `ports.sh`, a user created, and `check.sh` all ok.
- **Renamed back to Meridian**: binaries, services, paths, the firewall table and the agent channel;
  the agent reinstalled under the new names and all 62 proxies worked again (sing-box, mihomo, Xray).
- **Your own logo**: uploaded in Settings, shown in the panel, on both loading screens (swapped by the
  server before any script runs), on the status page, on subscription pages and in the browser tab.
- **Status page**: visitors get every server on the globe and in detail (IP addresses, load, memory,
  disk, bandwidth, the paid period's end - never prices, users or protocols) and sign in from the top
  right, or only the sign-in when the page is set so; a user gets their own page (data left, devices,
  link, usage per server); the supervisor always gets every server. Sign-in and loading show
  the umbrella assembling and opening into the page. The globe's dots stay evenly spaced from the
  small panel to full screen at the largest zoom, and a server's pin sits on its city on the
  coastline drawing (checked for Los Angeles at full zoom).

## Done earlier, still covered by tests

- Agent channel (signed, sealed, replies bound to requests), desired state with long-poll,
  exactly-once traffic accounting, verified core downloads, live pause/resume, IP blocks that cut
  open sessions, proxy pass, port forwards (nftables and realm).
- `make check`: race-enabled Go tests (API isolation, user sessions, token scopes, MCP, every route
  documented, every accepted protocol renders and works in at least one app, every format never
  insecure, the status page's data, country rules, import), vet and staticcheck for macOS and Linux,
  govulncheck, npm audit.

## Not tested live

1. Let's Encrypt certificates issued by the agent (needs a public domain pointing at a server).
2. Proxy pass across two VMs (unit-tested; one VM here).
3. Third-party apps that are not built on sing-box, mihomo or Xray (Shadowrocket, Surge, Quantumult X,
   Stash, Loon): their formats are generated and escaped by tested code, but were not run. Loon's
   output (every protocol, WireGuard included) was parsed with Sub-Store's Loon parsers: all lines
   read back with their keys, pins and REALITY settings intact.

## Hard rules

- Never pause a user automatically. Only a manual click pauses.
- Never restart a core unless the change cannot be applied live; ask first when it would drop
  connections.
- Never make a link insecure: pin self-signed certificates or leave the protocol out.
- English only. Test locally; deploy or upload nothing without being asked.
