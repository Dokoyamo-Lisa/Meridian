# Tutorial: closing your servers with the port policy

This tutorial turns on the port policy step by step, on two servers, so that:

- your users still connect to every protocol;
- **only you** can open SSH, from wherever you are, because your phone and laptop tell the panel their
  address by themselves;
- every other port answers nobody, without even saying it is closed.

It takes about 20 minutes. [The port policy](port-policy.md) has the reference: every rule, endpoint
and app.

The example:

| | Tokyo | Osaka |
|---|---|---|
| SSH | port 22 | port 2222 |
| Protocols | VLESS on TCP 443, Hysteria2 on UDP 8443 | the same |
| Other | MySQL on TCP 3306, reachable only from the server itself | - |
| You | an iPhone with Loon, a laptop with Clash Verge Rev | |

---

## Before you start

- [ ] **Agents 1.6.0** (1.6.0 or later). The server page says *upgrade* otherwise, and upgrading
  disconnects nobody.
- [ ] **nftables** on the servers (`apt install nftables`, or `apk add nftables` on Alpine).
- [ ] **The panel reached over HTTPS** at its public address (**Settings › Panel**). The apps report
  over HTTPS only.
- [ ] **A way in that is not SSH**: your provider's web console (VNC, "serial console"). You will
  probably never need it, but know where it is.
- [ ] **Your current SSH session open.** Sessions already open always stay open.

---

## 1. Look at what each server serves

Open **Servers › Tokyo › Port policy**. *Ports* lists what the agent found listening, refreshed every
few seconds:

| Port | Served by | Listens on | Now |
|---|---|---|---|
| tcp/22 · SSH | sshd · ssh.service | :: both | Found |
| tcp/443 · Protocol | xray · meridian-xray.service | :: both | Found |
| udp/8443 · Protocol | hysteria · meridian-hy2@1.service | :: both | Found |
| tcp/3306 · Other | mysqld · mysql.service | 0.0.0.0 ipv4 | Found |

- **Found** means the agent saw the port. That lets nobody in on its own.
- **Served by** is what an approval will be tied to: that program, in that unit. If anything else ever
  takes the port, it closes.
- A greyed row is a port the server should serve but nothing does right now (a stopped service).
- If *Ports* is empty or says the list is old, the server is offline or its agent is older than 1.6.0.

## 2. Approve the usual ports

Press **Approve the usual ports** and confirm. The panel approves:

- **SSH** (tcp/22): *Entries only*, so only the devices you will set up in step 3;
- **The protocols, WireGuard and forwards** (tcp/443, udp/8443): *Everyone*. If the server's users
  must register their address, it chooses *Users and entries* instead;
- **The panel**, if it runs on this server: *Everyone*.

It leaves everything else alone and lists it: *tcp/3306 (mysqld): yours to decide*. MySQL here only
serves the server itself, so leave it **Closed**.

Who may connect, per port:

| Choice | Who gets in |
|---|---|
| Closed | nobody, while the policy is on (the default for every port) |
| Entries only | the devices of the entries bound to the port |
| Users and entries | the addresses your users registered, and the entries bound to it |
| Everyone | anyone |

You can change any port with its menu. Each change asks first.

## 3. Add an entry for your devices

An **entry** is a name for "me, wherever I am", such as `management-ssh`. It may reach the ports
you bind it to, from the address its credential last reported.

1. Under *Entries*, type `management-ssh` and tick **tcp/22 SSH**.
2. Under *Also add it to*, tick **Osaka**. Each server gets its own entry with its own credential,
   and *SSH* means each server's own SSH port, so Osaka's entry reaches tcp/2222.
3. Press **Add entry**.

The credentials are shown **once**, one per server, along with a line holding all of them separated
by commas. Copy that line into your password manager now. The panel keeps only a fingerprint, so it
cannot show them again. If you lose them, press **New credential** later.

> A credential lets in whoever reports with it. Never put one in a link, a chat or a public file.

## 4. Let your devices report their address

Each device reports by itself when its network changes, every 30 minutes, and when you ask. It
reports straight to the panel, never through your proxy. In the Port policy panel, open
*Apps that report an entry's address* for the files and links.

### iPhone or iPad with Loon (the example)

1. Tap **Add** next to Loon, or *Plugins › +* with the plugin's address.
2. Open the plugin's settings and paste the line of credentials into **Credential**.
3. In *Scripts*, run **Rosélune: report now** once. A notification says
   *"203.0.113.7 now reaches Tokyo"*, then the same for Osaka.

### The other apps

| App | Where the credential goes | Run it once by hand |
|---|---|---|
| Surge | Modules › the module › parameters › `token` | long-press `roselune-report-now` |
| Stash | the override's argument *Credential* | reconnect once |
| Egern | the module's setting *Credential* | the script *Rosélune: report now* |
| Quantumult X | your copy of the script, on its `TOKEN` line (it has no settings for scripts) | switch Wi-Fi off and on |
| Shadowrocket | a Shortcuts automation (see below) | run the shortcut |
| Clash Verge Rev, other mihomo clients | a file only you can read, used by `report.sh` / `report.ps1` | run the script |

**Shadowrocket** publishes no developer documentation for scripts, so use Apple's Shortcuts:

1. In Shadowrocket, add the rule `DOMAIN,<your panel's host>,DIRECT`.
2. In Shortcuts, create a shortcut with **Get Contents of URL**:
   - URL: `https://<your panel>/allow/v1/report`
   - Method: `POST`
   - Header: `Authorization` = `Bearer ` followed by one credential (one action per server)
   - Request body: JSON, with `t` = the current Unix time and `client` = `shortcuts`
3. Under Automation, run it when joining Wi-Fi and at a few set times.

**Clash Verge Rev** (and other mihomo clients) cannot run scripts that make requests, so the laptop
reports with a small script:

1. In Clash Verge Rev, right-click the subscription, choose **Edit rules**, and prepend
   `DOMAIN,<your panel's host>,DIRECT`.
2. Save the credentials, one per line, in a file only you can read. On macOS or Linux:
   ```bash
   mkdir -p ~/.config/roselune && (umask 077 && cat > ~/.config/roselune/entry-credential)
   ```
   Paste the credentials, then press Ctrl-D.
3. Download `report.sh` from the panel to `~/.config/roselune/report.sh` and run it once:
   `sh ~/.config/roselune/report.sh`.
4. Run it every 10 minutes: `crontab -e`, then add `*/10 * * * * sh $HOME/.config/roselune/report.sh`.

   On Windows, use `report.ps1` with Task Scheduler. Its first lines say how.

Back in the panel, each entry should now show your address under **Reported**.

## 5. Turn it on - a 10-minute trial

1. Press **Turn it on**. The confirmation lists every port that will close (here, tcp/3306).
2. Press **Start its trial**. Within seconds, the badge says **Applied**. That means the server
   reported this very policy in force.
3. Check, without closing your current session:
   - **From the phone or laptop that reported:** open a **new** SSH connection. It gets in.
   - **From another network** (the phone on cellular with Wi-Fi off, before the app reports): the
     same SSH connection waits and times out. There is no answer at all, not even "refused".
   - **A user's app:** it connects as before.
4. Everything works? Press **Keep it on**. Something is wrong? Do nothing: after 10 minutes, the
   server ends the trial by itself, even if the panel cannot reach it.

## 6. Do the same on Osaka

Osaka already has its entry (step 3). On Tokyo's Port policy panel, open
**Copy these approvals to other servers**, tick **Osaka** and press **Copy approvals**:

- SSH goes to Osaka's own SSH port, tcp/2222;
- tcp/443 and udp/8443 are copied where the same programs serve them on Osaka;
- whatever is served by something else on Osaka is skipped, and listed.

Then turn the policy on for Osaka (step 5).

---

## Living with it

| What happens | What to do |
|---|---|
| You move between networks | Nothing. The app reports the new address and the old one is replaced. |
| You travel (a hotel, another country) | Nothing, as long as the app runs. Shortcuts and scripts report on their schedule. |
| You add a protocol | Its port is **Found**, then closed. Press **Approve the usual ports** again. |
| You put a website on a server | Approve tcp/80 and tcp/443 for *Everyone* (if Rosélune does not use them). |
| You move SSH to another port | The new port is closed until you approve it. Approve it before you close your session. |
| sshd is updated | Nothing: the program and unit stay the same, so the port stays open. |
| A port says **Another program** | Something else took it. If that is expected, approve it again. If not, find out what runs there. |
| The server reboots | It holds every new connection until its agent has checked its ports, a few seconds after boot. |
| A new phone | Press **New credential** on each entry, and put the new ones in the new phone. |
| A phone is lost | Press **Revoke** on each entry. Its addresses are taken away at once. |
| Someone else needs SSH | Give them an entry of their own, so you can revoke it alone. |

You will hear about trouble, as an alert and on Telegram or your webhook if notifications are on
(group *servers*):

- *"Tokyo did not apply its port policy: ..."*: the server kept the last policy that worked;
- *"tcp/22 on Tokyo closed: now served by ..."*: another program took an approved port.

The server list marks each server with a policy: **policy** (applied), **policy trial**, or red when
something is wrong (hover to see what).

## Users who register their address

If your users must register their address (*Users must register their address* on the server's
page), set the protocol ports to **Users and entries**. They then take connections only from
addresses users registered, on their page or from their own Loon plugin or Surge module. Your entries
stay apart from theirs: a user's address never reaches SSH.

## When it goes wrong

| Symptom | Likely cause | Fix |
|---|---|---|
| The entry shows *Nothing reported yet* | The app has no credential, or reports through the proxy | Check the credential in the app's settings, and that the panel's host is DIRECT (the files set that up) |
| The app says *"This came through one of your servers"* | The report went through your proxy | Add the DIRECT rule for the panel's host |
| The app says *"A newer report is in force already"* | Two reports crossed; the later one won | Nothing to do |
| The app says *"This device's clock is ahead"* | The device's clock is wrong | Set the time automatically |
| *Waiting for the server* does not go away | The server is offline, or its agent is busy | Check the server is online; its page shows when it last reported |
| *Not applied* in red | The server refused the rules (shown underneath) | It keeps the last policy that worked; the message says what to fix |
| SSH times out from where you are | Your address is not the one reported, or the app has not reported yet | Run the app's *report now*, then try again |
| Users cannot connect | A protocol port is not approved | Press **Approve the usual ports** |

## Locked out?

1. **From the panel:** **Turn it off** on the server's page. Within seconds the server lets
   everything in again.
2. **During a trial:** wait. It ends by itself after 10 minutes.
3. **From the provider's console**, if the panel cannot reach the server:
   ```bash
   nft delete table inet meridian; nft delete table inet meridian_hold
   ```
   That lets everything in until the agent applies the policy again, so turn it off in the panel too.
   To stop the hold at boot: `systemctl disable meridian-policy-hold`.

## Questions

**Does it change how users connect?** No. Approved protocol ports take connections as before, and
connections already open are never cut.

**Is the panel's link to the server affected?** No. The agent connects out to the panel, and
replies are always let in. Relays keep working too.

**What about IPv6?** Everything works the same on IPv6. An IPv6 report counts as its /64, because
phones change their IPv6 address often within it.

**How is it different from the IP allowlist?** The IP allowlist only closes ports Rosélune does not
serve, to a fixed list of addresses. The port policy closes everything except what you approve,
follows your devices as they move, and checks which program is behind each port. While the port
policy is on, the IP allowlist can only refuse more. You don't need both.

**Can an API token or an assistant change it?** No. Tokens and the assistant can read it, but
approving, adding entries and turning it on or off happen only in a signed-in browser.
