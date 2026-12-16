# The port policy

New to it? Start with [the tutorial](port-policy-tutorial.md): two servers, your phone and laptop, step by step.

The port policy (1.6.0) works like po0's firewall on any server whose agent is 1.6.0 or later, and
you turn it on one server at a time. While it is on, the server drops every new connection to
itself, IPv4 and IPv6 on any port, without an answer. It only lets in:

- **the ports you approved** from what its agent found listening there, each for the program that
  serves it now. Finding a port lets nobody in;
- **from whom each port takes**: *Everyone*, *Users and entries* (the users' registered addresses
  and the entries bound to the port), or *Entries only*;
- **your entries** (`management-ssh`, ...): each one reaches the ports it is bound to, from the
  address its credential last reported and from its fixed addresses, if it has any.

Some traffic always gets in:

- connections already open, and replies to the server's own connections (its agent's link to the panel among them);
- loopback, and WireGuard clients inside their tunnel;
- traffic that only passes through the server, such as containers' connections out;
- the ICMP and DHCP that IPv4 and IPv6 need (errors, path MTU, neighbour discovery);
- the relay port, from the servers it relays to the panel and from nobody else;
- Let's Encrypt's check port, and only while a certificate is being issued.

Every server has its own inventory, approvals and entries. Nothing depends on a server's name, ID or
port numbers.

## How it stays right

- **Approved means "this program"**: an approval names the program, its systemd unit (or OpenRC
  service) and, when it has no unit, its user. The agent looks at what listens every 5 seconds and
  applies the policy again whenever that changes:
  - a port another program takes, or an SSH server that moves to another port, stays closed until
    you approve it;
  - a port whose program stopped closes;
  - a new port is only a candidate.
- **Checked twice**: the panel checks every change, and the agent checks the policy again before it
  reaches nftables. A policy that is not valid is refused and the last one that worked stays. nftables
  applies a table whole or not at all, so a table it refuses leaves the one in force as it was. The
  server page shows the error.
- **Applied means applied**: the panel shows *Applied* only after the agent reports the very revision
  the panel sends. Each entry shows its reported address, the address the server has in force, and
  any error.
- **Reboots**: while the policy is on, the server installs a small boot step
  (`meridian-policy-hold.service`, or an OpenRC script in the boot runlevel). It loads a table
  (`inet meridian_hold`) before the network comes up, and that table holds every new connection
  from outside. Once the agent is running it checks again what listens and applies the policy, and only then
  deletes the hold. So after a reboot an approved port opens only when its approved program serves it
  again.
- **Separate from users**: users' registered addresses (on their page, or from their apps) only reach
  ports set to *Users and entries*. Your entries are separate and reach only the ports they are bound to.
  The older IP allowlist and *Users must register their address* can only refuse more. The policy
  runs in a chain of its own, before everything else, so nothing else can let in what it drops.

## Turn it on

1. Upgrade the server's agent to 1.6.0 (the server page). Nobody is disconnected.
2. On the server page, open **Port policy**. *Ports* lists what the agent reported, each with its
   program and unit.
3. Approve what must stay reachable:
   - your SSH port: *Entries only*;
   - your protocols' ports: *Everyone*, or *Users and entries* if your users register their
     addresses;
   - anything else the server offers, such as a website.
4. Under *Entries*, add an entry (`management-ssh`) bound to the SSH port. Its **credential is shown
   once**: the panel keeps only its hash.
5. Set up an app or script from *Apps that report an entry's address* on the device you manage the
   server from. Put the credential in the app's settings, then run it once. The entry should show your
   address under *Reported*.
6. Press **Turn it on**. A 10-minute trial starts, and the server ends it by itself even without the
   panel.

## Check it

- Wait for the **Applied** badge. The *Ports* table says *Open* for each approved port, or why it is
  closed now ("not served now", "now served by ...").
- Open a **new** SSH connection from the device whose address the entry reported. It should get in.
- From a network the entry did not report (a phone's cellular data, say), the same SSH connection
  should time out with no answer: not *refused*, just nothing.
- Connect with a user's app to each protocol.
- If all is well, press **Keep it on**. Otherwise do nothing: the trial ends by itself.

## Roll it back

- **From the panel**: press **Turn it off** on the server page. The server lets everything in
  again within seconds. Taking one port's approval away (*Closed*) or removing an entry undoes just
  that.
- **On its own**: a trial that was not kept ends on the server by itself, even while the panel cannot
  reach it.
- **From the provider's console** (when the panel cannot reach the server):
  `nft delete table inet meridian; nft delete table inet meridian_hold`. That lets everything in until the
  agent applies its state again. To keep it off, turn it off in the panel. To stop the boot step:
  `systemctl disable meridian-policy-hold` (OpenRC: `rc-update del meridian-policy-hold boot`).

## Entries and their credentials

- A credential belongs to **one entry on one server**. The panel shows it once and keeps only its
  hash. It is accepted only in the `Authorization: Bearer rlp_...` header of
  `POST /allow/v1/report`: never in a URL, a downloaded file or a log.
- **New credential** stops the old one at once, and the address in force stays until the new one
  reports. **Revoke** stops the credential and also takes its addresses away.
- A report goes **directly to the panel over HTTPS**, never through a proxy: each app's file adds a
  DIRECT rule for the panel's host, and the panel refuses an address that is one of your servers. The
  panel takes the address the connection comes from, through trusted proxies only.
- A report **replaces the entry's address of its kind**: its IPv4 address, or the /64 of its IPv6 one.
  The same report again changes nothing. A report made before the one in force, by the client's own
  clock (`t`, Unix milliseconds), is refused, so a late report never brings an older address back.
  A clock more than 5 minutes ahead, or a report older than 10 minutes, is refused too.
- Up to 12 reports a minute per entry, and up to 64 entries per server.

## Fixed addresses

An entry can also let in up to 6 **fixed addresses**: addresses or networks you write in, such as
`203.0.113.10` or `198.51.100.0/24` (at least /8 for IPv4, /16 for IPv6). They suit a machine
whose address does not change, like an office or another server. They work with or without a
credential: what the credential reports is let in besides them, and a report never replaces them.

Fixed addresses take over what the older **IP allowlist** did. On a server that still uses it, the
port policy offers **Move its addresses here**. That turns the shared list's addresses and the
server's own into entries named `allowlist` (six addresses each), bound to every approved port that
is not open to everyone. Nothing changes on the server until the policy is on. Once the policy is on
and applied, **Stop using the older allowlist** turns the allowlist off there. Until then both apply,
and an address must pass both. Servers whose agent is older than 1.6.0 keep the IP allowlist.

On each server's page these settings sit together under **Access control**: *Management ports*
(the port policy, or the IP allowlist on older agents), *Who can use the proxies* (users must
register their address) and *Protection* (the security mode).

## The apps

Each app's file follows that app's own developer documentation. None carries a credential, and every
one reaches the panel DIRECT.

| App | How it reports | Where the credential goes | Needs | Documentation |
|---|---|---|---|---|
| Loon | network change, every 30 min, *Rosélune: report now* | the plugin's *Credential* setting (`[Argument]`) | Loon 3.5.1 (983) | [Plugin](https://nsloon.app/docs/Plugin/), [Scripts](https://nsloon.app/docs/Script/script_v2), [Script API](https://nsloon.app/docs/Script/script_api) |
| Surge | network change, every 30 min (wakes iOS), `roselune-report-now` | the module parameter `token` | Surge Mac 5.5.0 (module parameters; the manual gives no iOS version) | [Module](https://manual.nssurge.com/profile/module.html), [Event](https://manual.nssurge.com/scripting/event.html), [Cron](https://manual.nssurge.com/scripting/cron.html), [API](https://manual.nssurge.com/scripting/api.html) |
| Stash | network change, every 30 min, the tile | the override's *Credential* argument | Stash 5.0 | [Override](https://stash.wiki/configuration/override), [Event scripts](https://stash.wiki/script/event-script), [Scheduled tasks](https://stash.wiki/script/scheduled-tasks) |
| Egern | network change, every 30 min, *Rosélune: report now* | the module's *Credential* (`env_schema`) | not stated | [Modules](https://egernapp.com/docs/configuration/modules), [Scriptings](https://egernapp.com/docs/configuration/scriptings), [JavaScript API](https://egernapp.com/docs/javascript-api) |
| Quantumult X | network change (`event-network`), every 30 min | your own copy of the script (its `TOKEN` line): Quantumult X has no script settings | `event-network` tasks | [sample.conf](https://github.com/crossutility/Quantumult-X/blob/master/sample.conf), [sample-task.js](https://github.com/crossutility/Quantumult-X/blob/master/sample-task.js), [fetch policy](https://github.com/crossutility/Quantumult-X/blob/master/sample-fetch-opts-policy.js) |
| Shadowrocket | Shortcuts automations (joining Wi-Fi, set times), run by hand | the shortcut's header, on the device | iOS Shortcuts | Shadowrocket publishes no developer documentation, so this uses [Shortcuts](https://support.apple.com/guide/shortcuts/welcome/ios) with a DIRECT rule in Shadowrocket |
| Clash Verge Rev, mihomo | `report.sh` / `report.ps1`: every 10 min, on network change, by hand | a file only you can read | curl 7.55 / PowerShell 7 | mihomo and Clash Verge Rev run no scripts that make requests ([Clash Verge Rev scripts](https://www.clashverge.dev/guide/script.html)); add the DIRECT rule there ([rules](https://www.clashverge.dev/guide/rules.html), [mihomo rules](https://wiki.metacubex.one/en/config/rules/)) |

**Fallback**: Apple Shortcuts can stand in for a manual or scheduled report in any iOS app.
Shadowrocket and Quantumult X have no documented way to run a task by hand. Set up a shortcut that
calls `POST /allow/v1/report` with the header `Authorization: Bearer <credential>` and the JSON body
`{"t": <Unix seconds or milliseconds>, "client": "shortcuts"}`, and make sure the proxy app sends the
panel's host DIRECT.

**Tested versions**: none yet. The files and scripts were built from the documentation above and
checked for what they contain (`TestPortPolicy`), but not yet run in the apps themselves. Record the
app versions here once they have been.

## Tested

See `docs/STATUS.md`. `test/policy/netns.sh` runs the policy on a real network stack as two
servers with different SSH ports, side by side.
