# Reports between agents and the panel: audit (1.6.6)

What an agent sends the panel, how often, how big it is, who reads it, and what 1.6.6 changed.
Sizes are JSON bytes measured on a typical server (`TestReportSizes` and the figures below it in
`internal/agent/reportsize_test.go`): three protocols, 50 users online from 70 addresses, the
connection and destination logs on (the defaults), the server prepared by the agent, the security
mode on with 5 addresses banned, reports every 5 seconds (the default), and the network monitor on
(200 connections a report, the default) or off.

## The result

| Typical server, one report (every 5 s) | 1.6.5 agent and panel | 1.6.6 agent and panel | Saved |
| --- | --- | --- | --- |
| Network monitor off | 31.6 KB (6.3 KB/s, 546 MB a day) | 23.0 KB, 23.5 KB with the devices' minute (4.7 KB/s, 405 MB a day) | 26% |
| Network monitor on, nobody looking at it | 74.1 KB (14.8 KB/s, 1.28 GB a day) | 23.4 KB, 23.9 KB with the devices' minute (4.8 KB/s, 413 MB a day) | 68% |
| Network monitor on, its live view open | 74.1 KB | ~66 KB (the connections as before) | 10% |

"With the devices' minute": a report carries no device that stays online, but each of them goes once
a minute - 5.7 KB once a minute, about 0.5 KB a report on average. The baseline is already 1.6.5's: ports, inventory, policy, certificates, taken ports and shares
only when they change. Against an agent before 1.6.5 (the port inventory, 3 KB, in every report too),
the saving is bigger still.

What the panel saves besides bytes, per server and report:

- **Connection log writes**: each device online was upserted into `ip_log` with every batch (70
  rows every 5 seconds here). Now a device that stays online is written once a minute: 12 times
  fewer writes, and batches of an idle but connected server are no longer "material" every 5 s
  (the agent's outbox file is written less often too).
- **Network monitor**: 200 connections decoded, cleaned and merged into the live table every report,
  only while someone has the view open or an alert rule needs them.
- **Applied**: the applied revision compared and its errors put into words only when it changed.

## Every part of a report

"Before" is 1.6.5 talking to a 1.6.5 panel; "after" is 1.6.6 with a 1.6.6 panel. Decisions: **keep**,
**on change** (sent when it changed, and whole every 5 minutes; the panel keeps its copy), **less
often**, **on demand** (only while the panel asks), **drop**.

### `Report`

| Field | Sent when (before → after) | Size | Who reads it | Decision |
| --- | --- | --- | --- | --- |
| `instance` | every report | 30 B | ingest: a reinstalled agent starts a new sequence | keep |
| `hello` (version, host, OS, kernel, CPU, memory, disk, addresses, caps, virt, boot and start times) | every 10 min, and when caps or addresses change | ~1.2 KB | ingest → `servers` row (Servers, Server page, status page), place lookup, address moves, agent upgrades, reboot/restart events | keep (rare already) |
| `batch` | see below | | | |
| `live` | see below | | | |
| `applied` (rev, ok, errors, at, pending) | every report → when it changed (lean panels) | 56 B and up | ingest → `servers.applied_rev/apply_errors/pending_restart`, revision audit, `apply_failed` event | **on change** |
| `action_results` | when an action finished, until delivered | varies | ingest → `actions`, events, scans, takeovers, protective steps | keep |
| `health` | after each scan, while findings are pending | varies | health checks (`health.go`) | keep (sent only when new) |

### `Batch` (counted exactly once: sequence numbers, on-disk outbox)

| Field | Sent when | Size | Who reads it | Decision |
| --- | --- | --- | --- | --- |
| `seq`, `from`, `to` | with each batch (every 5 s with traffic; interface counters alone once a minute) | 30 B | exact accounting, gaps (`seqGap`) | keep |
| `traffic` (user × protocol up/down) | each batch | 2.3 KB (60 entries) | usage, quotas, out of data, protocol limits, Monitor | keep - accounting |
| `forwards` | each batch with forward bytes | 40 B each | `forward_daily`, users' forwarding data | keep - accounting |
| `ips` (connection log) | each batch, **every device online in every batch** → new devices and new connections at once, a device that stays online once a minute and once more with its last time when it leaves | 5.7 KB → ~0.5 KB on average | `ip_log`: IP history, devices in 24 h (users list, a user, MCP) | **less often** (first seen and connection counts exact; last seen exact once the device left, to the minute while it stays) |
| `dests` | each batch | 9 KB (100 entries) | `dest_log`: visited sites, names and ports, a user's sites | keep |
| `nic` | each batch | 29 B | `servers.cycle_rx/tx`, `server_daily` (bandwidth) | keep; left out when zero (`omitzero`) |
| `events` | when there are some | varies | events timeline, notifications | keep |
| `geo_drops` | when the country rule dropped packets | 15 B | country-rule figures | keep |
| `pings` | ping monitor rounds | varies | ping monitor | keep |
| `dropped` | when the agent hit a limit | small | collection gaps (`audit.go`) | keep |
| `net` (minutes, hosts, services, programs, protos, rest) | once a minute (1.6.4) | varies | network history (`net_minutes`, `net_use`) | keep |

### `Live` (the panel keeps the last one per server in memory)

| Field | Sent when (before → after) | Size | Who reads it | Decision |
| --- | --- | --- | --- | --- |
| `ts` | every report → never | 17 B | **nobody** (the panel notes when a report came) | **drop** |
| `sys` | every report | 300 B | Servers, Server page, status page, Monitor, metrics each minute, Telegram | keep |
| `online` | every report | 5.8 KB (60 users × protocol) | online devices everywhere, IP limits, metrics, speeds per address, Telegram | keep - devices and their "last" must stay as shown |
| `cores` | every report → on change | 150 B (2 cores; one per user of mieru/Snell/AnyTLS more) | Server page, status page, Setup, core upgrades, the download mirror | **on change** |
| `ports` | on change (1.6.5) | 110 B | port conflicts (`hostPorts`), relay port, Server page | on change |
| `certs` | on change (1.6.5) | 190 B | certificate status (`certs.go`) | on change |
| `panel_path`, `relay_error`, `relay_conns`, `panel_conn`, `conn_error` | every report → on change | 50 B | Server › Panel link, relay warnings (`relay.go`) | **on change** ("link") |
| `shares`, `taken` | on change (1.6.5) | small | Sharing, port checks on shared servers | on change |
| `prepare` | every report, for ever once the server was prepared → on change | 410 B | Servers, Server page, Setup, Server preparation | **on change** |
| `guard` | every report while the security mode is on → on change | 290 B (5 bans; up to 50) | Security mode | **on change** |
| `setup` | every report, for ever once a setup script ran → on change | up to 16 KB (the script's output) | Server preparation | **on change** |
| `rates` | every report → only users whose speed is not the sum of their `node_rates` (truncating per protocol can lose a byte a second) | 1.5 KB → ~0 | Monitor › Speed, Users (`/api/live/speed`): the panel adds up `node_rates` (`proto.SumRates`) | **drop** the derivable part (lean panels) |
| `ip_rates` | every report | 3.1 KB | speeds per address | keep |
| `node_rates` | every report | 2.2 KB | speeds per protocol, and now per user | keep |
| `inventory`, `policy` | on change (1.6.5) | 3 KB / small | Access › port policy, policy events | on change |
| `fwds` | every report → on change | 40 B per rule | users' forwarding status | **on change** |
| `usage` | every report (measured every 30 s) → on change | 160 B | `GET /api/servers/{id}` only - **no page shows it** | **on change** |
| `outbox` | every report → measured every 30 s, on change | 60 B | `GET /api/servers/{id}` only - **no page shows it** | **less often**, on change |
| `net` | every report | see below | | |
| `same` | 1.6.5: the names of the parts left out | 63 B → 140 B with the new parts | `KeepSame` | names to 1.6.5 panels; **as bits** (`same_mask`, ~17 B) to lean panels |

### `Live.Net` (network monitor, home panel only)

| Field | Sent when (before → after) | Size | Who reads it | Decision |
| --- | --- | --- | --- | --- |
| `flows` | every report → while the panel asks (`ReportAck.NetFlows`: the live view of the server - Network's overview or connections - was asked for in the last 2 minutes, or an alert rule of kind blocklist, favorite or suspicious covers it); the first report that has them again adds the open connections that carried nothing since, so the view is whole at once | 42 KB (200 × 210 B) | Network › Now (connections, busiest hosts, services, programs, countries, networks), flow alert rules | **on demand** |
| `series` | every report (the seconds since the last report) | 320 B | Network chart, rate and packet alert rules | keep |
| `rest` | every report | 42 B | **nobody** | **drop** |
| `ifaces` | on change and once a minute (1.6.4) | small | Network settings and overview | keep |
| `on`, `error`, `open`, `packets`, `drops`, `memory`, `since` | every report | 50 B | Network overview | keep; zeros left out |
| `captures` | while a recording exists | small | recordings | keep |

### The panel's answer (`ReportAck`)

| Field | Before → after | Who reads it | Decision |
| --- | --- | --- | --- |
| `ack` | always | the outbox: the batch is done | keep |
| `server_time` | always → never | **no agent ever** | **drop** |
| `same` | always (1.6.5) | `livesame.go` | keep |
| `lean` | new: `1` | the agent: what else the panel takes | new |
| `net_flows` | new, only when true | the agent: send the network monitor's connections | new |

65 B → 49 B with the new fields.

## Compatibility

- **Older agents, newer panel**: whole reports, or 1.6.5's `same` names, are taken as before. A
  report with `rates` for everyone gives the same speeds (`SumRates` takes a user's `rates` entry
  where there is one). `applied` in every report is compared as before. Connections always come and
  are taken as before; `lean` and `net_flows` in the answer are ignored.
- **Newer agents, older panel**: everything new waits for `ReportAck.Lean`. A 1.6.5 panel gets the
  1.6.5 report (its `same` names, `applied`, all `rates`, connections in every report); a panel before
  1.6.5 gets whole reports. What a 1.6.6 agent changes for every panel reads the same to them: `ts`
  and `live.net.rest` were never read by any panel (checked through the whole history), a zero `nic`
  or monitor counter decodes as zero, and the thinner connection log ends with the same first seen,
  connections and last seen (the panel keeps the earliest first and the latest last).
- **A panel that starts again, or goes back to an older version**: its answer changes `same` (and
  `lean`), and the next report is whole; a report with parts the panel has no copy of is answered
  with an empty `same`, and the one after is whole (as in 1.6.5).
- **Shared servers** (guest panels): their reports are whole as before; the connection log's
  thinning is done before the agent splits what it collected, so it holds for them too.
- **`proto.Version` stays 4**: nothing is incompatible. Every change is a field an older side
  ignores or does not miss, or is used only after the other side announced it.

## Exactness

- Traffic, forwards, destinations and the network history are untouched: same batches, same sequence
  numbers, same on-disk outbox. The connection log's thinning happens before a batch is made, so a
  thinned entry is in the outbox like any other.
- Online devices and speeds read the same: `online` is in every report; per-user speed is either
  the agent's figure or exactly the sum the agent itself would have sent.
- An agent restart loses no device's first seen or connections; a device online through the
  restart is sent again as new (as before, every report sent it).

## Considered and left as they are

- **Compressing reports**: would shrink what is left by 4 to 8 times, but reports can hold
  credentials (a scan's output) beside text others choose (the destinations users visit): compressing
  before sealing would let someone who sees the sealed sizes guess at secrets (the CRIME/BREACH kind
  of attack). Not done.
- **`online` only when it changes**: its `last` changes with every report and Monitor shows it.
- **`sys` zeros left out**: the panel serves `proto.Sys` to the UI as it is; leaving zeros out would
  change what pages get.
- **`hello` less often**: 1.2 KB every 10 minutes, and it keeps the server's row right after a
  restore.

## For the UI

- `usage` and `outbox` in `GET /api/servers/{id}` are read by no page: they are in the API only.
- Network › Now fills its connections a report or two after it opens (the first answer asks the
  agent for them; the seconds' chart is there at once). Pages that poll the overview or connections
  keep the connections coming; nothing else needs to.
