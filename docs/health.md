# Health checks

Every 15 minutes each server's agent looks for signs that the server was broken into or is being
abused: a crypto-miner, a program running from a temporary folder, a port nobody opened or
another program took, a new account or SSH key, an account without a password, SSH that lets passwords in, changed sign-in
rules, start-up files, scheduled tasks or services, SSH sign-ins and password guessing, traffic
Rosélune does not account for, Rosélune's own programs changed. What it finds becomes a **risk** in
the panel, and you decide about each one.

Health checks only tell. Nothing is ever stopped, blocked or paused because of a risk by itself.
Where the server can do something about a risk, the risk has a button that says what - **Stop it**,
**Remove this key**, **Lock** the account, **Turn it off**, **Move to quarantine**, **SSH: keys
only**, **Block** the addresses - and it happens only when you press it and confirm (see
[Protective steps](#protective-steps)).

Agents 1.0 and later run the checks; an older agent shows "Health checks need agent 1.0 or later" on
its server page (**More actions › Upgrade agent** - nobody is disconnected). The checks marked
*1.3.1* below and the protective steps need agent 1.3.1; those marked *1.7.5* need agent 1.7.5.

## How it works

- **The first check records what is normal.** A minute after the agent starts, the first check
  notes the server's accounts, SSH keys, scheduled tasks, services, kernel modules, listening ports
  and Rosélune's own programs - the *baseline* - and keeps it on the server
  (`/var/lib/meridian-agent/health.json`, readable by root only). From then on, every check (every
  15 minutes; every five before agent 1.7.5) reports what changed since.
- **Some things are bad in themselves** and are reported even by the first check: a crypto-miner, a
  connection to a mining pool, `/etc/ld.so.preload`, a program running from `/tmp`, `/var/tmp` or
  `/dev/shm` or whose file was deleted, a program posing as a kernel thread, a second account with
  full rights (uid 0).
- **It is light.** It reads `/proc` and a few files, at the lowest processor and disk priority, and
  hashes Rosélune's programs only when they change (and once a day). It runs no shell; the only
  programs it starts are `journalctl`, to read the SSH server's messages, and `sshd -T`, to read the
  SSH server's settings (both with fixed arguments).
- **An upgrade adds without noise.** Files a newer agent watches that an older one did not (the
  sign-in rules, start-up files) are learned quietly at the first check after the upgrade; only
  changes after that are reported. So it is with who holds each port and how far it reaches (1.7.5):
  the ports accepted before stay accepted, and what holds them at that first check is what later
  checks compare with. What you marked expected stays expected.
- **It says what it could not see** (1.7.5). When the agent lacks a right, or a list is longer than it
  reads, the panel names the part - programs, open ports, the firewall, connections, sign-ins - why, and
  when that part was last read whole. A port whose holder could not be read is **owner unknown**; an
  incomplete look raises no new finding about ports and clears none.
- **It has limits**: how many processes, open files, connections, ports and changed files one check reads. Past
  a limit it says what it left out.
- **It sends little.** Each finding is a title and a short detail. Command lines, file contents and
  password hashes never leave the server: a changed file is described by how many lines were added
  and removed; a password change is noticed from a digest of the hash.
- **Nothing is lost.** Findings wait on the server until the panel has them, so a panel that was
  unreachable gets them later, and none is counted twice.

## What it looks for

| Finding | Severity |
| --- | --- |
| A known crypto-miner (xmrig, kinsing, kdevtmpfsi, minerd, cpuminer, nanominer and others), or a program whose command line is a miner's | critical |
| A connection a program made to a port mining pools use (3333, 4444, 5555, 14444, ...), when the program is a known miner or has something else against it: it runs from a temporary folder or a deleted file, poses as a kernel thread, or keeps using the processor. The port alone is no finding, nor is a visitor's connection to a port the server listens on | critical for a known miner, high otherwise |
| A program running from `/tmp`, `/var/tmp` or `/dev/shm`, or one posing as a kernel thread | high |
| A program whose file was deleted - *judged on what else there is since 1.7.5*, see [below](#programs-without-a-file) | warning; high with two signs against it |
| A program running from memory, never from a file - *1.7.5* | high; info for a container's runtime that proves to be one |
| A program - not Rosélune's (agent, Xray, Hysteria, realm) and not a common system service - that kept using over 30% of one processor core for 10 minutes. It is told once, and again only after it was calm (below 20%) | warning, and notified |
| A port that opened after the baseline and is not Rosélune's (protocols, WireGuard, forwards, the agent) or a system service's (sshd, resolvers, time servers ...) | warning; high for a port made for managing the server that everyone can reach |
| Another program took a port than the one that held it - *1.7.5*, see [ports](#who-holds-a-port-and-who-can-reach-it) | warning; high for a management port or one of Rosélune's own |
| More of the world can reach a port than before: it listens on more addresses, or the host's firewall let go - *1.7.5* | warning; high for a management port open to every address |
| A management port answers from outside that did not before - seen by the panel, *1.7.5* | high |
| A protection you turned on is not in force - *1.7.5* | high; warning for the kernel's settings and the updates |
| A second account with uid 0 | critical |
| A new account | high if it can sign in, warning if it cannot |
| An account that gained a login shell, or a password where it had none | high |
| A password changed | warning (high for root) |
| Administrator rights changed: `/etc/sudoers`, `/etc/sudoers.d/` | high |
| A new SSH key in `authorized_keys` of root or any account that can sign in - one finding per key | high |
| SSH keys removed | info |
| `/etc/ld.so.preload` with anything in it (every program then loads that library - how rootkits hide) | critical |
| An account that can sign in has no password at all (an empty password field) - *1.3.1* | critical |
| SSH lets passwords sign in (`PasswordAuthentication` or keyboard-interactive on) - *1.3.1* | warning |
| SSH lets accounts without a password sign in (`PermitEmptyPasswords yes`) - *1.3.1* | critical |
| The sign-in rules changed: `/etc/pam.d/`, `/etc/security/*.conf` - *1.3.1* | high (warning for `/etc/security`) |
| What every sign-in runs changed: `/etc/profile`, `/etc/profile.d/`, `/etc/bash.bashrc`, `/etc/environment`, root's `.bashrc`, `.profile`, `.bash_profile` - *1.3.1* | warning |
| Where programs find their libraries changed: `/etc/ld.so.conf.d/` - *1.3.1* | warning |
| A program with administrator rights (setuid or setgid) in `/tmp`, `/var/tmp` or `/dev/shm` - *1.3.1* | high |
| Updates installed that take effect only after a restart of the server (`/var/run/reboot-required`, Debian and Ubuntu) - *1.3.1* | info |
| Scheduled tasks changed: `/etc/crontab`, `/etc/cron.d/` and `cron.hourly` ... `cron.monthly`, `/etc/anacrontab` | warning |
| A person's own scheduled tasks changed (`crontab -e`: `/var/spool/cron`) | high |
| A service set to start at boot (systemd or OpenRC), a service's settings changed (`/etc/systemd/system/*.d/`), `/etc/rc.local` changed | warning |
| The SSH server's settings changed (`/etc/ssh/sshd_config`, `sshd_config.d/`) | warning |
| A kernel module loaded - except the many loaded on demand (firewall, tunnels, file systems, encryption, drivers) | warning |
| Someone signed in over SSH with a key | info |
| Someone signed in over SSH with a password | warning (high for root) |
| Many failed SSH sign-ins (on average 60 or more in 5 minutes) | warning |
| The server sent far more than Rosélune's protocols and forwards carried and than it received - over 1 GB more, and three times as much, in 10 minutes (a DDoS bot) | high |
| A load average above twice the processor cores over 15 minutes | warning |
| The agent's program file replaced while it runs (not by its own upgrade) | high |
| The agent's program is not this panel's build of its version | critical |
| A core's program file changed after the agent installed it; a Hysteria program that is not the published release | high; critical |

SSH sign-ins come from the system journal (systemd) or from `/var/log/auth.log`, `/var/log/secure`
or `/var/log/messages`.

### Who holds a port, and who can reach it

*Agent 1.7.5.* For each listening port the agent notes the program's real file (never the name a program gives
itself), the systemd service or the container it belongs to, and how far the port reaches over IPv4 and IPv6 apart:
this server only, its private network, or every address. Ports that containers publish are read from the host's
own forwarding rules.

- **A restart or an upgrade is no finding.** The same file, the same service, the same package's program in a new
  version, or a new process of it: nothing is said.
- **Rosélune's own ports are checked too.** If another program answers where a protocol should, two checks in a row, it is high.
- **What makes it worse** is independent evidence, each counted once: the program's file is not the one its package
  installed, it is a known miner, it runs from a temporary folder or from memory, it poses as a kernel thread, or it
  talks to a mining pool. One makes a finding high, two critical. That it runs as root, that its file was deleted, or that
  its service is new is only named as worth a look.

**Security › Listening** keeps three things apart that are easily taken for one another:

| Column | Says | Comes from |
| --- | --- | --- |
| **Listens on** | the addresses the program listens on | the server's kernel |
| **Host's firewall** | whom the host's own rules let in: anyone, only some addresses, nobody - or *unknown* when the rules are more than the agent can judge | nftables or iptables on the server |
| **From outside** | whether the port answered when it was tried | one TCP connection from the panel, or from another server you choose |

The panel tries by itself once a day and after the ports of a server changed; **Try from outside** does it now. It opens one
connection to each TCP port, sends nothing and closes it, and only ever tries the server's own public addresses. What was not
tried says **not verified**; where only one of IPv4 and IPv6 could be tried it says **not fully verified**. UDP cannot be tried
this way. A port counts as closed only after two looks in a row, so one lost packet is no news.

### Programs without a file

*Agent 1.7.5.* A program whose file is `(deleted)` is usually one that an upgrade replaced while it ran. So that alone is a
warning. It becomes high with two of these: its file lay outside the system's folders; no service or container started it;
others can reach it or it talks to a mining pool.

A program that never had a file (`memfd`) is high. Container runtimes start containers that way: it is only noted when its
memory file, the runtime's own installed program started by its own service, **and** the container it is in all agree. A name or a path
alone is never enough.

### What was seen

*Agent 1.7.5.* A finding about a process keeps what was seen the first time, so it can still be read once the process is gone:
the time (UTC), the process and when it started, whose rights it had, its program's file, its service or container, what started it,
what it listened on, and what spoke against it. If another process causes the same finding later, that one is kept beside it. No
command lines, environment variables or keys are ever read into it.

## Deciding about a risk

Each risk can be:

- **Acknowledged** - you have seen it. If it happens again, it is flagged again.
- **Expected** - it is yours: it is never flagged again on its server, or - if you choose so - on
  **every server**, including servers you add later. Expected on every server asks first and says
  what it means: a risk may be a real break-in, so only mark expected what you know is yours.
- **Opened again** - undoes either.

Who decided and when is kept with the risk and in the activity timeline.

A risk is recognised by its **key**, shown under each risk, so the same thing found again is the
same risk. Keys are specific, so *expected* covers exactly one thing:

| Key | What expected means |
| --- | --- |
| `port:tcp:8080` | that port may be open on this server |
| `port-owner:tcp:8080:/usr/sbin/nginx` | that program may hold that port (another one is still flagged) |
| `port-wider:tcp:5432`, `port-reach:tcp:5432` | that port may be reached by more than before, or from outside |
| `ssh-login:root:SHA256:...` | root signing in with that SSH key, from anywhere |
| `ssh-password:root:203.0.113.5` | root signing in with a password from that address |
| `ssh_keys:root:SHA256:...` | that one key in root's `authorized_keys` (a key added later is still flagged) |
| `account:deploy`, `service:docker.service`, `module:zfs`, `cpu:ffmpeg` | that account, service, module or busy program |
| `file:/etc/crontab` | changes to that file are never flagged again - acknowledge instead to hear about the next one |

Some risks *still hold* (a process runs, a port is open): the panel shows "still so" until the
agent no longer sees it. Others happened once (a sign-in, a changed file).

## Protective steps

A risk that the server can do something about shows a button. Pressing it opens a confirmation that
says exactly what will happen, on which server, and whether it can be undone; nothing happens until
you confirm. The server's agent then checks everything again before it acts - the process, file,
key or account as it is now - and does nothing (and says why) if what was found is gone or changed.

| Button | On | What happens | Undo |
| --- | --- | --- | --- |
| **Stop it** | a crypto-miner, a program from a temporary folder or one whose file was deleted, one posing as a kernel thread, a busy or listening program | stops that process at once (the same one: its number, start time and program must match, and the agent holds on to that very process while it checks, so a number the system gave to another program meanwhile is never hit); where its program sits outside the system folders (a temporary folder, a home, `/opt` ...) every process running it is stopped too and the program goes into **quarantine** | the program comes back from quarantine; the process stays stopped |
| **Remove this key** | a new SSH key | takes that key out of that `authorized_keys` file | the key goes back in |
| **Lock** *account* | a new account that can sign in, a second uid 0 account, an account without a password | locks its password and expires the account (no SSH key gets in either), and stops what it runs - not for a uid 0 account, whose processes cannot be told from root's | unlocked, with the expiry it had |
| **Turn it off** | a service set to start at boot | stops it and keeps it from starting at boot | on again (and started, if it ran) |
| **Move to quarantine** | a new file in `/etc/cron.d`, `cron.hourly`...`cron.monthly`, a user's crontab, `/etc/sudoers.d`, `/etc/profile.d`, `/etc/rc.local`, a service's settings in `/etc/systemd/system/*.d/`; `/etc/ld.so.preload`; a program with administrator rights in a temporary folder | moves the file - only the file as it was found - into the agent's quarantine, where nothing can use it | put back, unless something else is in its place by then |
| **SSH: keys only** | SSH that lets passwords (or empty passwords) in | writes `PasswordAuthentication no`, `KbdInteractiveAuthentication no` and `PermitEmptyPasswords no` to `/etc/ssh/sshd_config.d/00-meridian-keys-only.conf`, checks it with `sshd -t` and `sshd -T`, and lets SSH read it again - sessions already open stay | the file is removed and SSH reads its own settings again |
| **Block** *n addresses* | many failed SSH sign-ins | refuses the addresses that tried most (10 failures or more) on the SSH server's ports, with nftables | the addresses may reach SSH again |

What it never does:

- **Nothing happens by itself** - except what is on in the security mode (below): blocking SSH password
  guessing, from the start on a new server, and what a supervisor turned on.
  Only a person signed in to the panel in a browser can take a step:
  API tokens, assistants (MCP) and the Telegram bot cannot - they can only tell you which button to
  press. The rule is in the panel and in the agent's design: the agent acts only on a step the panel
  sends for a confirmed click.
- **It never locks you out.** *SSH: keys only* is refused unless an account that may sign in over SSH
  has a key, and unless the server's SSH settings read `/etc/ssh/sshd_config.d` - make sure one of
  those keys is yours. *Remove this key* keeps the last key of root while SSH takes no passwords.
  *Block* never blocks a private address, an address that signed in over SSH in the last 90 days, or
  the address you use the panel from.
- **It never touches what is not its business.** Rosélune's own programs, services and files, root,
  the system's own services (SSH, systemd, the network, cron, the firewall ...) and program files in
  system folders are refused; files are moved only from the places listed above.
- **What undoing needs stays on the server**, readable by root only (`/var/lib/meridian-agent/protect`):
  the quarantined files and the lines of a removed key never travel to the panel.

A step that is done marks its risk acknowledged by whoever asked for it. The risk shows how the step
went - *on its way to the server*, *done*, *not done* with the server's reason, *undone* - and who
asked; the timeline has each request and its result.

## The security mode

For what production servers meet every day, a supervisor can let a server's agent act by itself
(agent 1.4; **Security mode** on the server's page, or `PUT /api/servers/{id}/guard` from a signed-in
browser with `confirm: true` - never a token, an assistant or the bot):

| Part | What the agent does by itself |
| --- | --- |
| `ssh_ban` | counts failed SSH sign-ins every minute (every 20 seconds before agent 1.7.5); 5 within 10 minutes shut the address out of SSH for an hour (nftables, the SSH ports only), a day once it was blocked 3 times in a day. Never a private address, one that signed in over SSH lately, the panel's own addresses or the one the mode was turned on from (`trusted`). |
| `keys_only` | makes SSH take keys only, the way **SSH: keys only** does - after the same check that an account which may sign in has a key - and keeps it so; `guard_now.keys_only` says *on* or why not. |
| `stop_miners` | stops a known crypto-miner (by its name or its command line) once a health check sees it at work - it uses over 10% of a core, or is connected to a mining pool port - and quarantines its program, the way **Stop it** does: the same checks, the same undo. Never one marked **expected**, and never a program for its connections or its processor use alone. |
| `harden` | *1.7.5:* keeps some kernel settings safe - forged routes are refused, ordinary accounts cannot look into the kernel. Turned off, the settings from before come back. |
| `updates` | *1.7.5:* has Debian and Ubuntu install their security updates every day. It never restarts the server or Rosélune's services. |

### Is it in force?

What is asked for and what holds are two things. Since 1.7.5 the agent looks at the server itself - the firewall's rules, what
SSH says of its settings, the kernel's values, the update timers - and the panel shows for each protection:

| | |
| --- | --- |
| **in force** | the agent found it working, with when it looked |
| **not in force** | asked for, but the server does not have it - with the reason. It becomes a risk ("Protections not in force") and goes when it works again |
| **waiting** | not yet, for a good reason: nobody signed in with a key yet, say |
| **last look too old** | the server is offline or its agent silent: what is shown is what was last seen |
| **unknown** | the agent does not check this (older than 1.7.5) |

What it does now is in `guard_now` on the server (blocked addresses with until when, SSH, miners
stopped); every block and stop is in the timeline. Turned off, the blocks go and SSH takes passwords
again where its own settings allow them. Everything else still waits for a person's click.

**Security › Protection** shows these parts, and everything the health check can tell you of, for every server: tick them for one server,
for all of them, or for the servers you add later, and save once.

**A new server starts with `ssh_ban`, `keys_only`, `harden` and `updates` on**, and with every watch, or with what you
chose for new servers there. `stop_miners` is yours to turn on: it ends a program without asking
(`PUT /api/security/new-servers`, from a signed-in browser): it works as soon as its agent connects,
with nothing to install. The address you add the server from is trusted. Turned off on a server, it
stays off there. `keys_only` waits until somebody signed in with a key. Servers added before this version, and servers shared with you, are left as they were.

## One-click setup

Four steps, for one server or many (agent 1.7.5; when a server is added, in **Audit › Limits › Servers**, or on its page). What is so already is
skipped, step by step and server by server; `host_now` on the server says how it stands.

| Step | What happens |
| --- | --- |
| BBR + fq | set live and for every restart (`/etc/sysctl.d`), for new connections; nobody is disconnected. In a container whose host decides this, it says so. |
| fail2ban | `ssh_ban` of the security mode (above), with nothing to install. A fail2ban of the server's own counts, unless SSH's port changes: it watches the old one. |
| SSH on a high port | see below |
| SSH by keys only | `keys_only` of the security mode: passwords stop once a key has signed in. A public key given with it may sign in as root. |

**SSH's port moves in two steps.** The agent checks the settings, opens the port in ufw, firewalld and SELinux where they are used, and has SSH
answer on the new port **and** the old ones. The panel then tries the new port from outside, four times within a minute and then every five minutes for a
day. Once an SSH server answers there, the old ports are closed. Where the panel cannot see that - it runs on that server, or the provider's firewall keeps the port shut -
both stay open, and the server's page offers **It works - finish** and **Go back**. If anything fails on the way, the old settings come back.
A port Rosélune or another program uses is refused, and on a server whose provider decides the ports only a forwarded one is taken. A port
policy lets the new port in as it did the old one. Rosélune does not open ports in a provider's firewall.

`POST /api/servers/{id}/tune` and `POST /api/servers/{id}/tune/port`, from a signed-in browser with `confirm: true` only.

## The IP allowlist

On a server where you turn it on, only the addresses you list can open connections to its own
ports - SSH and whatever else runs there besides Rosélune - so to everyone else those ports look
closed (agent 1.5.5). It touches nothing else: what Rosélune serves stays open to everyone
(protocols, WireGuard, forwards, the relay port for the servers relayed there, Let's Encrypt's check
while a certificate is kept), the agent's link to the panel goes on as before, and on the server
the panel itself runs on, the panel's ports stay open. Connections already open stay open, and the
panel's own addresses are always let in.

- **Turned on server by server**: the server's page › **IP allowlist** › *Use the IP allowlist on
  this server*. There it also takes addresses of its own and ports kept open to everyone (a
  website). **Security › IP allowlist** has the shared list every such server lets in,
  the limit, and which servers use it.
- **A 10-minute trial.** Turning it on for a server starts a trial: open a new SSH connection; if
  you get in, press **Keep it on**. If you do not, the server turns it off by itself at the end -
  even without the panel. The panel refuses a list that leaves out the public address you are
  using, and the server's console works whatever happens: it goes through the agent.
- **A limit you choose**: each server lets in at most 5 addresses by default - the shared list and
  its own entries together, the panel's own not counted - up to 30.
- **Like po0's firewall, the oldest makes way.** When an address is registered in a full list, the
  entry confirmed longest ago is removed to make room - unless it is **pinned**. Pin your own
  addresses; when every entry is pinned, a new one is refused.
- **Browser only** for turning it on and off, the lists and the limit - never a token, an
  assistant or the bot. An API token with full access can register an address and nothing more:
  `POST /api/allowlist/entries` with `{"ip":"auto"}` registers the caller's (one already listed is
  just confirmed; `"name"` keeps one entry per machine, `"server_id"` uses a server's own list).
  For one server, `POST /api/servers/{id}/allowlist/entries` takes a specific address (`{"ip":
  "203.0.113.7"}`) into that server's own list; `PUT` and `DELETE .../entries/{name}` move and remove
  one (a token cannot remove a pinned entry). `deploy/allowlist-client.sh` does it from cron:

  ```
  */5 * * * * MERIDIAN_URL=https://panel.example.com MERIDIAN_ENTRY=laptop /usr/local/bin/allowlist-client.sh
  ```

  with `MERIDIAN_TOKEN` in `~/.config/meridian-allowlist.conf` (`chmod 600`).

## The turtle shell

A server in its **turtle shell** lets only your other servers and the panel reach its own ports; to everyone else, your own
computer included, SSH and the rest look closed. What it serves your users is untouched, exactly as with the IP allowlist, whose rules the
agent uses for it (1.5.5) and whose lists wait meanwhile. Ports kept open to everyone there stay open.

- **Who gets in**: the public addresses of every server that connected to this panel, and the panel's own. Not servers shared with
  you: others have them too. When a server is added, removed or gets a new address, the shells follow within a minute.
- **The way in** is over one of your other servers (`ssh -J`), or the panel's console, which the agent opens from inside. At least one
  server has to be online and outside a shell; the panel refuses otherwise.
- **A 10-minute trial**, as for the allowlist: **Keep it on** once you got in, or it ends by itself, even without the panel.
- With a **port policy** on, SSH must be open to everyone there first: both rules hold, and the policy would shut your servers out.
- A server let in is trusted: whoever takes over one of them can try the SSH of the others. Keep SSH by keys only on.
- Turned on under **Access control** on the server's page, or for several in **Audit › Limits › Servers**; `PUT /api/servers/{id}/shell`
  and `POST /api/servers/{id}/shell/keep`, from a signed-in browser with `confirm: true` only. With agents before 1.7.5 the first 64
  addresses count (servers outside a shell come first), later ones take 512.

### Users register their own address (po0's way)

On a server where you tick **Users must register their address** (its page › IP allowlist), the
protocols, WireGuard and forwards take new connections only from addresses your users registered,
plus your allowlist and the panel's addresses. Connections already open stay; SSH, the agent's link
to the panel and other servers are not affected - and users who registered nothing are cut off
there until they do, so tell them first.

- **On their own page** (**Your addresses**): *Add my current address*, their list, *Remove*.
- **By their app, by itself**: *Add to Loon* (a plugin), *Add to Surge* / *Add to Shadowrocket* (a
  module). It runs when the network changes and every 30 minutes, sends the panel's host DIRECT and
  calls `POST /u/{key}/register` with the user's personal key - so the panel sees the user's own
  address, never a server's (an address of one of your servers is refused). *New key* stops the old
  plugin.
- **How many**: `reg_ips` per user and per plan, 3 by default, 1 to 30. A new address replaces the
  one seen longest ago; confirming one already there just marks it seen. One new address a minute
  per user. An IPv6 address counts as its /64 (phones change theirs within it).
- **The supervisor**: `GET` / `POST /api/users/{id}/registered`, `POST .../registered/remove`.

If the panel's name has an IPv6 address but the servers' links are IPv4, a phone on both may register
its IPv6 network and still connect over IPv4: give users an IPv4-only name for the panel, or links
over IPv6 too.

Docker containers' published ports pass the kernel's forwarding, not the host's input, so the
allowlist does not cover them; publish them on `127.0.0.1` or behind the host's web server. A cloud
provider's firewall still applies on top.

## Where you see them

- **Audit › Health**: every server's risks, open ones first, with filters by status, severity and
  server, and the buttons to decide. **Mark all as read** acknowledges everything listed at once; each
  is flagged again if it happens again. **History** keeps what became of each.
- **The server page**: only while a high or critical risk is open there, with its buttons.
- **The overview**: open high and critical risks are in **Needs attention**.
- **Notifications** (Settings › Notifications): the **Health risks** group sends high and critical
  risks as they are found, and programs that keep using the processor; it is on by default.
- **Telegram**: with the bot answering commands and changes allowed, each high or critical risk
  arrives with **Acknowledge** and **Expected…** buttons, and `/risks` lists the open ones - see
  [the Telegram bot](telegram.md).

## The API and MCP

| | |
| --- | --- |
| `GET /api/risks?status=open&severity=high&server=3` | risks, most serious first (`status`: open - the default -, acknowledged, expected or all) |
| `POST /api/risks/{id}/decide` | `{"decision": "expected" \| "acknowledged" \| "open", "scope": "server" \| "all"}` |
| `POST /api/risks/read` | `{"ids": [1, 2]}`: acknowledge these open risks at once - browser sessions only |
| `POST /api/risks/{id}/protect` | take the protective step the risk offers - browser sessions only |
| `POST /api/protections/{id}/undo` | undo a step - browser sessions only |
| `GET /api/protections?server=3` | the steps taken, newest first, and how each went |
| `GET /api/servers/{id}/health` | when the server's check last ran, what it could not see (`coverage`), and everything it found |
| `GET /api/security/listening`, `GET /api/servers/{id}/listening` | what listens, whom the host lets in, and what was seen from outside |
| `POST /api/servers/{id}/listening/check` | try the server's ports now, from the panel or from another server (`{"from": 3}`) |
| MCP `list_risks` | the same list, for an assistant - with each risk's protective step (`fix`) and how the last one went (`step`); the assistant can only tell you to press the button |
| MCP `decide_risk` | a decision; expected on every server needs `confirm=true` |

Read-only tokens can list risks but not decide. Details are in the API reference (Settings › API &
MCP).

## If a server was broken into

The check tells you something is wrong; it cannot tell you everything an intruder changed. When a
risk looks real (a miner, a key or account you did not add, `ld.so.preload`):

1. Do not mark it expected. Look at what it names on the server (`ps -fp <pid>`, the file, the key).
2. Stop what runs (**Stop it**), remove what keeps bringing it back - **Remove this key**, **Lock**
   the accounts, **Turn it off** for services, **Move to quarantine** for scheduled tasks - and change
   the passwords of the accounts that can sign in.
3. Turn password sign-ins off (**SSH: keys only**), **Block** the addresses that keep guessing, and
   let SSH be reached only from your own addresses.
4. If the server's own programs were changed, or you are not sure you found everything, move its
   users to another server and reinstall the system - then add it to the panel again.
