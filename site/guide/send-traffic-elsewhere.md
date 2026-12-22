# Send traffic elsewhere

Normally people's traffic leaves the internet from the server they connect to. Four tools change
that:

| Tool | Where | For |
|---|---|---|
| **Proxy pass** | a protocol's form | Everything of one protocol leaves through another server: people connect nearby and appear far away. |
| **Traffic rules** | **Protocols** › **Routing** | Some sites go another way - AI sites through Tokyo, ads nowhere. |
| **Load balancers** | **Protocols** › **Routing** | Spread traffic over several exits. |
| **External nodes** | **Protocols** › **Routing** | A provider's or a friend's proxy as an exit - or for your users too. |

## A proxy pass: connect nearby, leave far away

Say people in Europe should connect to Frankfurt (close and fast) but appear in Tokyo.

1. On Tokyo, have a protocol to pass through - VLESS · REALITY, for example.
2. On Frankfurt, open the protocol people use (**Edit**) › **Port, name and more**. (It must be VLESS,
   VMess, Trojan, Shadowsocks, SOCKS5 or HTTP.)
3. **Proxy pass**: pick *Tokyo · VLESS · REALITY :443*.
4. On Tokyo's protocol, choose whether **Users can also connect to the exit directly** - unticked, it
   serves only the pass and leaves people's links.
5. **Save**.

**You should see**, on a device using Frankfurt, a site such as *db-ip.com* show Tokyo's address and
country. Nobody is disconnected by the change.

**The quick way**: in **Protocols**, click the value under **Goes out** (tick several protocols first to
change them together), then **Through other servers**. The first server you click is the way out, the ones
after it are its backups. **Server lines** lists every such way: **Check** tries each step of it, and
**Backup routes** changes what takes over.

> **Good to know:** An exit may pass on once more (a relay) - a chain has two passes at most. A
> protocol ticked **Only for proxy passes** is left out of people's links and serves only passes
> from other servers.

## Traffic rules

1. **Protocols** › **Routing** › **Add rule**.
2. **Name** - *AI sites*, say.
3. **Applies to**: **Every server**, **Some servers** or **Some protocols**.
4. What it matches - **Everything**, or any of:
   - **Sites**: ready-made lists by name, such as *openai, netflix*;
   - **Domains** (one per line; *example.com* covers its subdomains), **Addresses**, **Countries**,
     **Ports**, **Network**, **BitTorrent**.
5. **Send it**: **Directly**, **Proxy pass** (choose where under **Through**), **Load balancer**, or
   **Block**.
6. **Add rule**.

![Routing: two traffic rules - AI sites through Tokyo, ads blocked - with their switches and arrows](../img/guide/routing-rules.webp)

**You should see** the rule in the list. It applies at once, without disconnecting anyone. The
**first rule that matches** decides - move rules with the arrows (**Earlier**, **Later**); what no
rule takes leaves as before.

> **Careful:** **Countries** match addresses, but most apps send names: add the country's site list
> too (for example *cn* under **Sites**). A box **What does not work as written** above the list
> says when a rule cannot do what it says, and why.

## Block sites on one protocol

To keep a single protocol away from some sites - and leave your other protocols as they are - you do
not need a rule.

1. **Protocols** › the protocol's **Edit**.
2. Near the bottom, open **Blocked sites**.
3. Write the sites, one per line or separated by commas: *anthropic.com, google.com*. Each covers its
   subdomains (*www.anthropic.com*, *api.anthropic.com*). Pasting a whole address works too.
4. **Save**.

**You should see** **Blocks** with the sites on the protocol's card. On a device using it, the site
stops loading; through your other protocols it still works. What happens next depends on the
protocol:

| Protocol | When it takes effect |
|---|---|
| VLESS, VMess, Trojan, Shadowsocks, SOCKS5, HTTP | At once, for new connections. Nobody is disconnected. |
| Hysteria2 | Saving asks first, then restarts it once: its devices reconnect by themselves. |
| mieru, AnyTLS | When you click **Restart now** on the server page: each user reconnects once. Needs agent 1.4.4 or later. |
| Snell, WireGuard | They cannot block sites: the form says so. Use another protocol, or block the addresses with a traffic rule. |

> **Good to know:** Traffic rules cannot get around this list, and protocols that pass through this
> one are held to it too. A page already open may keep working until its connection ends: close and
> reopen the app to test. *google.com* does not cover Google's other domains, such as
> *youtube.com* or *googleapis.com*: add those too, or use a **Traffic rule** with the *google* site
> list under **Sites**.

> **If it still loads:** check that the device really uses this protocol (a device on **Auto** may
> pick another), give it a few seconds, and look for **Restart now** on the server page for mieru
> and AnyTLS. An app that connects to a bare address without naming the site is not
> stopped: block that address with a traffic rule.

### For one user only

1. **Users** › the person › **Edit**.
2. Open **Blocked sites** and write the sites, as above.
3. Under **On these protocols**, tick one or several (**All** ticks every one that can).
4. **Save**.

**You should see** **Blocked sites (2 on 3 protocols)**, say, when you open **Edit** again. That person
no longer reaches the sites through those protocols; everyone else still does. Xray protocols take
it at once; for mieru and AnyTLS click **Restart now** on the server page.

> **Good to know:** Hysteria2's rules are the same for everyone, so its box is greyed out here: block
> sites for the whole protocol instead. Snell and WireGuard cannot block sites at all.

> **If it says *choose the protocols*:** tick at least one protocol, or empty the sites to remove
> the block.

## Load balancers

1. **Protocols** › **Routing** › **Add load balancer**.
2. A **Name**, and how it **Picks**: **At random**, **Taking turns**, or **The fastest**.
3. **Members**: exits on your servers, external nodes, a whole subscription link (all of its nodes,
   as they come and go), or **The server itself (directly)**.
4. **Add**, then make a traffic rule send traffic to it (**Send it** › **Load balancer**).

> **Good to know:** **The fastest** needs one Xray restart on each server that uses it - the server
> shows **restart needed** and waits for your click. Until then it picks at random. Choose what
> happens **When no member answers the latency checks**: **Block** or **Leave directly**.

## External nodes

Proxies that are not yours, as exits.

**A provider's subscription link** (its nodes follow the provider by themselves):

1. **Protocols** › **Routing** › **Add subscription link**.
2. A **Name**, the **Subscription address** (HTTPS only) and how often to **Read it again**.
3. Optional: **Only names with** (*HK, JP*), **Leave out names with** (*expire, remaining*), and
   **Put in front of each name**.
4. **Give its nodes to users too**: they then appear in people's links next to your protocols -
   **Every user**, or **Chosen users and plans**. Rosélune cannot count or limit what goes through
   them - the provider does.
5. **Add and read it**.

**Single nodes, once**: **Protocols** › **Routing** › **Import nodes** › **Paste links** (*vless://*, *trojan://*,
*hy2://*, a Clash file...) or **Subscription address**, then **Import**.

**You should see** the nodes in the list, each with a switch. **Check** asks one of your servers
whether it can reach a node - nothing is sent through it.

> **Good to know:** Nodes that turn certificate checks off or send traffic unencrypted are left out,
> and so are kinds your servers' Xray cannot connect to - each with the reason. Their passwords and
> keys are never shown again.

## If something goes wrong

| What you see | What to do |
|---|---|
| A rule's target is red: *Its exit cannot be used now: this traffic is blocked* | The exit was turned off or removed: turn it on, or send the rule elsewhere. |
| A site does not take its rule | An earlier rule matched first - move this one **Earlier**. Or the app sends names: use **Domains** or **Sites** rather than **Addresses** or **Countries**. |
| A proxy pass is refused | The exit is on the same server, passes on twice already, or the two servers have no IP version in common (IPv4 only to IPv6 only) - the message says which. |
| **Check** says a node cannot be reached | The node is down, or the server's network blocks it - try **Check** from another server. |
| A subscription link reads no nodes | The provider refused the request: under **Ask as**, pick another app. |
