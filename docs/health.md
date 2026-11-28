# Health checks

Every few minutes each server's agent looks for signs that the server was broken into or is being
abused: a crypto-miner, a program running from a temporary folder, a port nobody opened, a new
account or SSH key, an account without a password, SSH that lets passwords in, changed sign-in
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
*1.3.1* below and the protective steps need agent 1.3.1.

## How it works

- **The first check records what is normal.** A minute after the agent starts, the first check
  notes the server's accounts, SSH keys, scheduled tasks, services, kernel modules, listening ports
  and Rosélune's own programs - the *baseline* - and keeps it on the server
  (`/var/lib/meridian-agent/health.json`, readable by root only). From then on, every check (every
  five minutes) reports what changed since.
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
  changes after that are reported.
- **It sends little.** Each finding is a title and a short detail. Command lines, file contents and
  password hashes never leave the server: a changed file is described by how many lines were added
  and removed; a password change is noticed from a digest of the hash.
- **Nothing is lost.** Findings wait on the server until the panel has them, so a panel that was
  unreachable gets them later, and none is counted twice.

## What it looks for

| Finding | Severity |
| --- | --- |
| A known crypto-miner (xmrig, kinsing, kdevtmpfsi, minerd, cpuminer, nanominer and others), or a program whose command line is a miner's | critical |
| A connection from a program that is not Rosélune's to a port mining pools use (3333, 4444, 5555, 14444, ...) | high (critical for a miner) |
| A program running from `/tmp`, `/var/tmp` or `/dev/shm`, one whose file was deleted, or one posing as a kernel thread | high |
| A program - not Rosélune's (agent, Xray, Hysteria, realm) and not a common system service - that kept a processor busy for 10 minutes | warning |
| A port that opened after the baseline and is not Rosélune's (protocols, WireGuard, forwards, the agent) or a system service's (sshd, resolvers, time servers ...) | warning |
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
| **Stop it** | a crypto-miner, a program from a temporary folder or one whose file was deleted, one posing as a kernel thread, a busy or listening program | stops that process at once (the same one: its number, start time and program must match); where its program sits outside the system folders (a temporary folder, a home, `/opt` ...) every process running it is stopped too and the program goes into **quarantine** | the program comes back from quarantine; the process stays stopped |
| **Remove this key** | a new SSH key | takes that key out of that `authorized_keys` file | the key goes back in |
| **Lock** *account* | a new account that can sign in, a second uid 0 account, an account without a password | locks its password and expires the account (no SSH key gets in either), and stops what it runs - not for a uid 0 account, whose processes cannot be told from root's | unlocked, with the expiry it had |
| **Turn it off** | a service set to start at boot | stops it and keeps it from starting at boot | on again (and started, if it ran) |
| **Move to quarantine** | a new file in `/etc/cron.d`, `cron.hourly`...`cron.monthly`, a user's crontab, `/etc/sudoers.d`, `/etc/profile.d`, `/etc/rc.local`, a service's settings in `/etc/systemd/system/*.d/`; `/etc/ld.so.preload`; a program with administrator rights in a temporary folder | moves the file - only the file as it was found - into the agent's quarantine, where nothing can use it | put back, unless something else is in its place by then |
| **SSH: keys only** | SSH that lets passwords (or empty passwords) in | writes `PasswordAuthentication no`, `KbdInteractiveAuthentication no` and `PermitEmptyPasswords no` to `/etc/ssh/sshd_config.d/00-meridian-keys-only.conf`, checks it with `sshd -t` and `sshd -T`, and lets SSH read it again - sessions already open stay | the file is removed and SSH reads its own settings again |
| **Block** *n addresses* | many failed SSH sign-ins | refuses the addresses that tried most (10 failures or more) on the SSH server's ports, with nftables | the addresses may reach SSH again |

What it never does:

- **Nothing happens by itself** - except what a supervisor turned on in the security mode (below).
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
| `ssh_ban` | counts failed SSH sign-ins every 20 seconds; 5 within 10 minutes shut the address out of SSH for an hour (nftables, the SSH ports only), a day once it was blocked 3 times in a day. Never a private address, one that signed in over SSH lately, the panel's own addresses or the one the mode was turned on from (`trusted`). |
| `keys_only` | makes SSH take keys only, the way **SSH: keys only** does - after the same check that an account which may sign in has a key - and keeps it so; `guard_now.keys_only` says *on* or why not. |
| `stop_miners` | when the health check finds a known crypto-miner, stops it at once and quarantines its program, the way **Stop it** does - the same checks, the same undo. |

What it does now is in `guard_now` on the server (blocked addresses with until when, SSH, miners
stopped); every block and stop is in the timeline. Turned off, the blocks go and SSH takes passwords
again where its own settings allow them. Everything else still waits for a person's click.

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
  website). **Settings › Security › IP allowlist** has the shared list every such server lets in,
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

- **Monitor › Health**: every server's risks, open ones first, with filters by status, severity and
  server, and the buttons to decide.
- **The server page**: a line under the numbers - "Health · nothing needs you · checked 2m ago" -
  that opens into the server's risks (by itself when something serious is open).
- **The overview**: open high and critical risks are in **Needs attention**.
- **Notifications** (Settings › Notifications): the **Health risks** group sends high and critical
  risks as they are found; it is on by default.
- **Telegram**: with the bot answering commands and changes allowed, each high or critical risk
  arrives with **Acknowledge** and **Expected…** buttons, and `/risks` lists the open ones - see
  [the Telegram bot](telegram.md).

## The API and MCP

| | |
| --- | --- |
| `GET /api/risks?status=open&severity=high&server=3` | risks, most serious first (`status`: open - the default -, acknowledged, expected or all) |
| `POST /api/risks/{id}/decide` | `{"decision": "expected" \| "acknowledged" \| "open", "scope": "server" \| "all"}` |
| `POST /api/risks/{id}/protect` | take the protective step the risk offers - browser sessions only |
| `POST /api/protections/{id}/undo` | undo a step - browser sessions only |
| `GET /api/protections?server=3` | the steps taken, newest first, and how each went |
| `GET /api/servers/{id}/health` | when the server's check last ran, and everything it found |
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
