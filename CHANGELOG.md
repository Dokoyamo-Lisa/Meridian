# Changelog

## 1.7.7 - 2026-12-22

- **"Mark all as read" on Audit › Health works on PostgreSQL**: it ended in "internal error" there. Every
  operation of the API and every periodic job is now tried on both databases (`make test-pg`), with
  sensible and with odd input.
- **Odd characters no longer stop a panel on PostgreSQL**: a zero byte in a search, or in a name a server
  reports, made the whole statement fail. It is left out now.
- **A health finding about a file with unprintable characters in its name** stays open while the file is
  there; it was shown as gone.
- **Protections that cannot be set up are tried again a day later**, not every few minutes: SSH by keys only,
  the kernel's settings, the daily security updates and a miner that could not be stopped. Security › Protection
  says when. Turning a protection off and on again tries it at once, and so does the first sign-in with a key where
  SSH was waiting for one. Blocking addresses from SSH and the port policy are watched every minute as before.
  Servers need the new agent for this.
- **The proxy software follows its releases on GitHub**: once a day the panel looks for new releases of Xray, Hysteria,
  realm, mieru and sing-box (AnyTLS), and servers install them between 03:00 and 05:00 panel time - when the panel
  updates too - one at a time. Each program restarts once. Only finished releases count, with their checksums. When a
  new version does not run on a server, the server goes back to the one before, the panel tells you, and no other
  server installs it. Settings › Updates shows every version and has the switch: on for new panels; **a panel you
  already have keeps its setting**. Needs the new agent for all but Xray. Snell is closed source and not on GitHub:
  its version comes with Rosélune.
- **Hysteria, realm, mieru, Snell and AnyTLS go back to the version before** when a new one does not stay up, as
  Xray did already - when you upgrade by hand, too.
- **Check now** on Security › Protection and Audit › Health has servers look at once, instead of waiting for the next look.
- **Servers send less**: the state of the protections is sent when it changes, not every minute.
- **Moving SSH's port**: when a server cannot close the old port, the panel asks three times, tells you, and
  then tries once a day, instead of having SSH read its settings again every minute. A new port that does not answer
  from outside is tried once a day too, after the first day.
- **Changing several users at once**: when it ends early, the servers hear of the users already changed.
- **Ticks show again in Farewell Letter by night**: on Security › Protection and Audit › Limits a ticked box looked
  empty. They are clearer in Minecraft and Silent Night too.
- Removed what nothing uses any more: functions, names, styles, two pictures and 95 translations.

## 1.7.6 - 2026-12-22

- **PostgreSQL upgrade:** migration 43 now creates the port reachability table without SQLite’s
  `WITHOUT ROWID` clause. Panels whose upgrade stopped at schema 42 can continue with this release.

## 1.7.5 - 2026-12-22

> **The license changes with this version.** Rosélune is now under the PolyForm Noncommercial License 1.0.0: free for private
> and other noncommercial use, while **commercial use, such as selling access or running servers for paying customers, needs
> permission first** ([Commercial use](https://github.com/Dokoyamo-Lisa/Meridian/blob/main/COMMERCIAL.md)). Versions up to 1.7.4 stay under the AGPL-3.0:
> if you use Rosélune commercially, ask before you upgrade.

**Silent Night (平安夜), a new look for Christmas, all in blue: the servers are presents on a map of the
world under snow, with Santa on his round between them, and the panel is laid out anew. By morning or
at the blue hour, as the device is set or as you switch it.**

- **The map** shows the whole world: every server is a present on its very place, grey while it is
  offline, with a golden thread from the panel and lights running along it as its traffic goes.
  Santa's sleigh flies from one to the next. Drag and zoom it; open a present for the server's
  details, on a card along the bottom.
- **The panel has no bar and no side columns in this look**: its pages are in a dock at the foot of
  the window, the overview opens on the map, everything else follows in bands as wide as the page,
  and the rows of a table are separate strips.
- **The status page** opens on the whole map in one window, with **the last 30 days as a string of
  lights** across the sky: a bulb a day, dim or dark when a server was down, and what happened that
  day when you choose it. Under it every server has one line, and the page ends on a frozen lake: two
  people with a lantern, a lit cabin on the far shore and the latest events.
- Both sign-in pages look over a frozen lake to one lit house.
- **An icon of its own, the lantern**: night blue, snow on its cap, and a heart for a flame. It comes
  down swinging as the page loads, its flame catches and beats, and its light opens the page - in full
  the first time in a tab, without a wait after that. It shows in the browser's tab too, and can be
  chosen as the panel's logo in any look (Settings › Panel › Logo).
- **Fewer false alarms about crypto-miners**: a mining pool's port alone is no finding any more, and
  visitors' connections never count. The security mode stops only a known miner that is at work, never
  one you marked as expected. Before, it could stop a harmless program for the port it talked to.
- **Security has its own page**, out of Settings. **Protection** lists every server with a tick for
  each thing it may do by itself - block SSH guessing, SSH by keys only, stop crypto-miners, keep the kernel's
  settings safe, install security updates - and for each thing the health check can tell you of, for one
  server or all of them at once, and for the servers you add later. One Save, after a confirmation
  that says what changes where. Your sign-in, the IP allowlist, countries (the Access page before) and
  the block page are there too; old links still lead to them.
- **Health checks moved to Audit**, with their history beside them and **Mark all as read** for
  everything listed. A server's page speaks of them only while something high or critical is open.
- **Change many at once, where the value stands.** **Audit › Limits** lists every user with their
  devices, speed, data, end date, blocked sites and access. Click a value to change it; tick several
  users and it changes for all of them - add a site to everyone's blocked list, give 30 more days,
  put them on a plan, pause them. What you leave alone stays as each user has it. **Servers** beside it
  does the same for traffic allowance, renewal, country rule and status page.
- **Monitor is what happens now; Audit is what was recorded.** Visited sites, addresses, events and
  blocked addresses moved to Audit, in four parts: Limits, Activity, Health, Changes.
- **Protocols are one list** under their servers: search, filter by what needs a look, and click a value -
  who uses it, where it goes out, its backup routes, blocked sites, on or off - to change it, for one
  protocol or for all the ticked ones. Cards and the board (Modern before) are still there.
- **Server lines**, a tab of Protocols, is what DrawBridge became: every way through your servers with
  its backups, **Check** to see whether each answers and how fast, and one button that gives a backup
  to every line without one. The route map is folded under the list.
- **Add a protocol to several servers at once**, or copy several protocols to several servers.
- **Editing a user, a server or the panel's settings** shows each part on a line with what it holds now;
  open the one you want to change. Lists of servers can be searched, and a window's buttons stay in reach however
  many servers you have.
- **Routing is a tab of Protocols** now. Old links to both still lead to the right place.
- **Live speeds twice a second, and far less work for the servers.** While you watch, a server sends its
  traffic counters on a channel of their own; before, it made its whole report every second. The channel
  keeps the agent's own part under 5% of a core and slows down by itself. Reports are lighter too: firewall counters
  are read from the kernel instead of starting a program each time. Needs this version's agent.
- **Users' places from IP2Location**, if DB-IP is often wrong for them: save the download token of a free
  IP2Location account in Settings › Panel › Monitoring. Country rules stay with DB-IP.
- **The panel is faster with many servers and users**: its lists cross the network compressed (47 KB
  of servers becomes 8), pages share what is already loaded, and each part loads when it is opened.
- **API**: `PATCH /api/users/limits` changes the limits of several users in one request.
- **New servers start protected**: SSH password guessing is blocked, as fail2ban does and with nothing to
  install; SSH takes keys only once you signed in with one; the kernel's settings are kept safe; security
  updates install themselves; and the health check tells of everything it can. Stopping crypto-miners by itself
  stays off until you tick it. Choose what new servers start with under Security › Protection.
  Servers you already have stay as they are.
- **What listens, and who can really reach it**: **Security › Listening** shows every port with its program and
  service or container, the addresses it listens on, whom the server's own firewall lets in, and whether it answered from
  outside - tried by the panel once a day, or now from the panel or another server. What nobody could try says so.
- **The health check tells when another program takes a port, or more of the world can reach it**, over IPv4 and
  IPv6 and for containers' published ports. Restarts and upgrades of the same program are no news. Rosélune's own ports are
  checked too. Needs this version's agent; the ports you have now are taken as they are.
- **Fewer false alarms about programs whose file was deleted**: that alone, as an upgrade leaves it, is a warning. It is
  high only together with where the file was, who started it and whom it talks to.
- **What was seen is kept**: a finding about a program holds which one it was, since when, with whose rights and who
  started it, also after it is gone.
- **Every protection says whether it is in force**, when the server last looked, and why not. One that stops working is
  a risk like any other. A check that could not see everything says what it missed.
- **Stopping a process can no longer hit another one** that got the same number in the meantime.
- **The agents do less by themselves**: the security check runs every 15 minutes (5 before), failed SSH sign-ins are counted
  once a minute (every 20 seconds before), and ports are listed once a minute (every 5 seconds before) where no port policy is on.
- **A program that keeps using over 30% of a processor core for ten minutes is reported and
  notified** (before: 90%, and shown in the panel only). Needs this version's agent on the server.
- **One-click setup** for a server: BBR with fq, blocking addresses that guess SSH passwords (what fail2ban does), SSH on a high
  port and SSH by keys only. What a server has already is skipped. Choose it while adding a server (done once it connects), in
  **Audit › Limits › Servers** for as many as you tick, or on a server's page. Nobody is locked out: SSH answers on the new port and
  the old one until the panel saw the new one work from outside, or you say that you signed in on it; passwords stop only once a key has
  signed in; and a step that fails leaves things as they were. Needs this version's agent.
- **Turtle shell**: a server whose own ports - SSH and whatever else runs there - let in only your other servers and the panel. To
  everyone else they look closed. Its proxies and users are not affected. It follows your servers' addresses by itself, starts
  with a 10-minute trial, and at least one server that is online stays outside as your way in. On a server's page under Access control, or for
  several servers in Audit. Agents from 1.5.5 on can do it.
- **Who is online, redrawn** (Monitor › Online now): users on the left, servers on the right, and between them a band per
  connection as wide as its traffic, with light moving along it. Coming online, leaving, changing places and new figures are all
  animated; the order changes calmly and holds still while you point at it. The list moves the same way. With reduced motion set on the device, nothing moves.
- **Fixed in Farewell Letter**: with reduced motion set on the device, the rain now stops.
- **Links for Shadowrocket and Loon** (mieru, AnyTLS, XHTTP) come from code written anew; what the apps get is the same.
- **Releases** carry the licenses of the libraries in them (`THIRD-PARTY.txt`).

## 1.7.4 - 2026-12-17

**Farewell Letter finished to its drafts: the status page, the panel and both sign-in pages; the
night map's lines move; a place with many servers opens a list; and a block page that says hello
and why, with kinds of site you set.**

- **The status page**:
  - **The night lines move.** A fine line in each server's colour, with a thin pulse running from
    the panel out to the server, faster the more it carries. The headlights and the day face's
    envelopes move again too: a bug froze them all.
  - **Many servers in one place**: a place with more than one server is always one marker. Clicked,
    nearby cities zoom apart; servers in one city, or in places no zoom can tell apart, open a list
    beside the map with each server's state and speeds; a row opens its details. Before, four
    servers in one city could not all be shown, and markers folded the wrong ones together.
  - **The night map up close**: zoomed in, the city lights turn into sharp dots, and the land is
    drawn on the map's own canvas instead of a stretched picture.
  - **Day and night keep the map**: switching keeps the zoom, the list and the open details.
  - **The opening** fades in from the loading screen, by day like a print being developed and by
    night as the city's lights come on.
  - **The top of the page**: the panel's mark and name on the left; Overview, Servers and Events
    scroll smoothly to their part of the page and show where you are.
  - **Fewer words**: subtitles and labels that only repeated what was already shown are gone.
  - **On a phone**: tapping a city's light opens it (only its name did before), the list is a sheet
    at the bottom, and the map redraws only what moved.
  - **The users' sign-in** matches the panel's.
- **The panel in Farewell Letter**: both sign-in pages follow the drafts - by day the sign-in picture
  with the form on the right and the date below, by night the crowd in the rain with the time -
  with a language menu in the corner. The dashboard opens with a full-width band, today's date, large
  figures and numbered attention items. The attention list no longer shows a sideways scrollbar (in
  every look).
- **The block page** says hello - "Hello, Ava! Rosélune Demo has blocked your visit to this page",
  with the user's name when the page knows it and your panel's name - then why: the reason, the kind
  of site, who blocked it and when, and what to do. It still never shows the address that was
  asked for.
- **Kinds of site for the block page** (Settings › Security › Block page): turn a built-in kind
  (speed tests, torrents, gambling, adult sites) off, add sites to it or leave some out, give each
  its own reason, and add up to 20 kinds of your own with a name, sites and a reason. Blocked-site
  lists offer each kind in one click. API: `kinds` in `PUT /api/block-page`.

## 1.7.3 - 2026-12-17

**A new look, Farewell Letter (诀别书): everything in blue, except love. A logo of its own, a loading
screen that fades away from the sign-in picture, and the block page redone.**

- **Farewell Letter**, a look with two faces that follow your device's light or dark setting - or
  the switch in the top-right corner, a sun by day and a moon among stars by night:
  - **By day**, a cyanotype on paper: Prussian blue printed on a warm sheet, serif type, lines ruled in
    blue. Signing in shows a rose printed in blue, with the form on the right and the one red button.
  - **By night**, the city: a street of lit windows behind the pages, and signing in over a crowd in
    the rain.
  - **The status page is laid out anew**, alike by day and by night: the count, four figures, a map
    of the world with a road from the panel to every city along the course a plane would fly, every
    server with its 30 days, and the events. By day it is told in letters: a postal map printed in
    blue, with blue envelopes coming in for what comes down and envelopes sealed in crimson going out
    for what goes up, as many as the traffic now, the panel a wax seal and each city a postmark; each
    server's 30 days are 30 stamps, cancelled in crimson where it went down; the events are two
    letters on ruled paper with an airmail edge. By night the count lights up like a sign; the roads
    are seen as in a long exposure - white headlights for what comes down, red taillights for what
    goes up - and go dark while a city is offline; each server's 30 days are 30 stations with a
    train running as fast as its traffic, and two departure boards show the latest events and the
    month.
  - **The map moves and opens, in levels**: servers close together at the current zoom - one city's,
    or nearby cities' - share one round marker: a ring in their line's colour for those online and
    red for the rest, how many in the middle, the place and "2 of 3 online" beside it. Clicked, it
    zooms in until they stand apart (again, while some still share one); then each server has its own
    card with its place and what it carries now - a postcard by day, rounded glass with a light in its
    line's colour by night, downloads white as headlights and uploads red as taillights. By night the
    map is a dot matrix of city light, each city a light with contour rings going out as fast as its
    traffic. A server's card opens its details beside the map, only as tall as they need: its state,
    place and local time, speeds and availability in a grid, thin bars for its load and month's data,
    its 30 days, with previous and next. Drag it,
    zoom with its buttons, a double click, a pinch or Ctrl or ⌘ and the wheel (the wheel alone still
    scrolls the page); Escape closes the details, then goes back to the whole map. On a phone the
    cards are small and markers at the sides lead to the cities out of view.
    Visitors see only what the status page's settings let them see, and never addresses.
  - **Day or night by a switch**: in the top-right corner of the panel, its sign-in page, the status
    page and the users' page. The other face spreads out from it; your browser remembers the choice,
    and picking your device's own face again goes back to following the device.
  - **Pages the panel writes** (users' subscription pages, the block page) take its colours, by day or
    by night (as the device is set), and its letter in place of the rose (Minecraft's pages now show its pixel rose there too).
- **A new logo, the farewell letter**: an envelope in Prussian blue sealed with crimson wax, a heart in
  the seal. The Farewell Letter look shows it in place of the rose. It moves its own way: the flap
  closes, the seal is stamped, the heart beats twice, and the letter is sent off. Choose it for every
  look in Settings › Panel › Logo; the browser tab gets it too.
- **Loading by day fades from the sign-in picture**: in Farewell Letter the loading screen is the
  sign-in picture with the letter turning over it, and it fades away onto the page. With less motion
  asked for, it simply goes.
- **Block page, redone**: it now looks like the users' own page, in the site's look and logo, and
  says what to do next. When a user's device is the only one connected from its address, the page
  also shows them their own name, usage and end date, through a link their server signs that works
  for 10 minutes; anyone else sees the page without it, and a page of the supervisor's own never
  learns who the visitor is. Needs the agent upgrade.
- **Pages no longer stay on their loading lines**: a page whose code arrived just as it was drawn
  could keep showing its grey loading lines until you went to another page and back.
- **More kinds of blocked sites**: besides speed tests, torrent sites, gambling and adult sites can be
  added to a protocol's or user's blocked sites in one click, and the block page says why for each,
  in English and Chinese (your own words, if you write some, in Settings).

**Subscriptions for the apps of December 2026.** Each app's current manual was read again (Surge 6.1,
Loon 3.5.4, Quantumult X 1.9.1, Shadowrocket 2.2.93, Stash 5.1, mihomo 1.19.35, sing-box 1.14.9, and the
share-link apps), and the subscriptions now send what each app reads. Upgrade the panel (**Settings ›
Updates** - nobody is disconnected); devices get the new lines when they refresh their subscription.

- **Surge: VLESS** (iOS 6.0, Mac 6.12 and later). VLESS with REALITY (over raw TCP, gRPC or XHTTP), TLS
  (a self-signed certificate pinned with `server-cert-fingerprint-sha256`), the Vision flow, VLESS
  Encryption, and WebSocket, HTTPUpgrade, gRPC and XHTTP - so the default VLESS · REALITY protocol now
  works in Surge. VMess and Trojan get HTTPUpgrade (`ws-http-upgrade`), and Hysteria2 with Salamander
  obfuscation is no longer left out (`salamander-password`). What Surge's manual does not allow stays
  out with its reason: the Vision flow over gRPC, gRPC without TLS, Trojan with REALITY. The profile no
  longer writes `loglevel`, which Surge 6.1 ignores. An older Surge does not know the new lines:
  update Surge before refreshing.
- **Loon: gRPC, and REALITY on more transports** (3.5.4). VLESS, VMess and Trojan over gRPC (with TLS,
  REALITY or plain HTTP/2), and REALITY with VLESS and Trojan over gRPC and XHTTP besides raw TCP.
  `path`, `host` and the gRPC service name are quoted, as the manual writes them now.
- **Quantumult X: Hysteria2, mieru and AnyTLS** (1.9, and 1.7 for AnyTLS). Hysteria2 with Salamander,
  port hopping and the download bandwidth; mieru over TCP; AnyTLS. Quantumult X checks certificates
  only when told to, so every line that uses TLS says `tls-verification=true`, and a self-signed
  certificate is pinned with `tls-cert-sha256` - never accepted unchecked.
- **The protocol form names the right apps**: the mieru, Snell and AnyTLS starting points, the VLESS
  Encryption hint and the Salamander hint (which said Surge could not use it) list the apps that take
  them now, in English and both Chinese catalogs.
- **Security: the UI's build tools** - vite 8.4.4 (GHSA-p4f5-76q4-ffq7, its development server only),
  semver 6.3.2 (GHSA-rfgr-cjwv-66j6) and node-html-parser 9.0.22 with css-what 8.1.0
  (GHSA-4x64-245j-54h4 and two more). Nothing that runs in the panel used them; `npm audit` is clean
  again.
- **Tests on Linux**: the setup-script test waited for a server preparation that never happens in a
  test, and needs root for the script's /root; it now marks the preparation done and runs that part
  as root only, so `make check` also passes on a Linux workstation.
- **No change needed** for Shadowrocket, Stash, the mihomo apps, sing-box and the share-link apps:
  what they gained since (Shadowrocket's XHTTP download settings and Sudoku, Stash's TUIC, MASQUE and
  Snell 6, mihomo's Snell 6 and XHTTP options, sing-box's `certificate_public_key_sha256`) is either
  already sent or not something Rosélune runs. Still left out because the apps have no field for it:
  VLESS Encryption, XHTTP and mieru in sing-box and the apps built on it; Snell in Shadowrocket and
  Quantumult X; self-signed certificates in share links. mihomo's warning about REALITY with Xray
  26.7.11 and later concerns a minimum client version that Xray 26.11.9 still leaves off and that
  Rosélune never sets: REALITY keeps working in the mihomo apps.

## 1.7.1 - 2026-12-16

- **Block page no longer times out**: Xray (26.10.31 and later) held a proxy user's connection to the
  agent's block-page service for 30 to 90 seconds, as it does with every private address, so the
  browser gave up. The two block-page outbounds now let exactly their own port on 127.0.0.1 through,
  and nothing else; every other outbound keeps Xray's private-address block. Needs the agent upgrade.

## 1.7.0 - 2026-12-16

**A block page that says why a site is blocked, speeds every second while you watch, fallback routes
you can set where you edit a protocol, a plain change log, and a panel made for iPhone and iPad.**

- **Fallback routes**: a protocol that passes its traffic to another server lists its fallback routes
  in its own window - other exits tried in order while the main one does not answer, and, last,
  leaving directly from its own server. Traffic moves by itself and comes back when the main exit
  answers; users keep the same link. Cards and list rows say how many fallbacks a protocol has.
- **DrawBridge**: the route map opens by itself once anything passes traffic on, and stays as you
  leave it. On a touch screen, holding a node opens its menu.
- **Audit**: changes are a timeline by day in plain words ("Changed protocol #12 · Tokyo") with one
  result each (Applied, Waits for a restart, Refused). The request, each server's revision and the
  technical record are one click away; less used filters fold away. The tabs read Changes, Health
  history, Forwarding usage, Server configurations, Missing records.
- **Monitor**: the live graph fits phones and iPads in split view (the servers' column was pushed out
  of sight below about 660 pixels), and with many sessions only the ones pointed at carry moving
  light.
- **Motion**: pages and tabs ease in, the line under the chosen tab slides, protocol cards rise in
  and show their state on their edge. Devices set to reduce motion get none of it.
- **iPhone and iPad**: windows rise from the bottom on phones with their buttons always in reach,
  heights follow the visible screen, nothing sits under the notch or the home indicator, fields no
  longer zoom the page when tapped, and buttons are bigger for fingers.
- **Speeds every second while you watch**: with Monitor › Live or the status page's dashboard open,
  the servers report every second (agent 1.7.0), and go back to their usual pace by themselves
  soon after you close it. Only the live speeds change: traffic is counted exactly as before, and
  nothing extra runs while nobody is watching. Each speed still covers the last 5 seconds, so a
  short pause in a download does not read as idle.
- **Block page**: sites blocked on a protocol or for a user can lead to a page that says why - the
  panel's built-in one (English, Simplified and Traditional Chinese) or your own. The server answers
  blocked web pages with a redirect there; a server cannot show a site's certificate, so the
  browser warns first and only a person who goes on sees it. Declining, apps, sites browsers know
  must be secure and older agents stay blocked as before. Off by default, turned on in Settings ›
  Security with a confirmation; needs agent 1.7.0.
- **Speed tests in one click**: a protocol's and a user's blocked sites can take the usual
  speed-test sites at once.
- **Servers as small cards**: the Servers page shows the table or small cards like the Protocols
  page's - state as the edge, place, protocols, who is on, speed, data and load - and remembers the
  choice and the grouping. Grouped by country, status or agent, a bar of the groups stays at the top
  to jump to one, with Fold all; selecting picks every server shown in one click.
- **Protocols: finding a server among many**: a bar of the servers stays at the top of the page and
  jumps to one (it follows as you scroll). Server sections fold to one line saying what they run -
  folded from the start once there are 24 protocols or more, as you left them after that - and the
  route map folds away as in the Modern layout.
- **Access control**: a server's page puts who may reach it in one panel with three parts:
  *Management ports* (the port policy, or the IP allowlist where the agent is older than 1.6.0),
  *Who can use the proxies* (users must register their address) and *Protection* (the security
  mode), each saying where it stands.
- **Fixed addresses in the port policy**: an entry can let in up to 6 addresses or networks written
  in, besides what its credential reports, for machines whose address does not change. They take
  over from the older IP allowlist: a server that still uses it can move its addresses into the
  policy in one click, then stop using the allowlist once the policy is applied.
- **Loading**: the panel asks who is signed in, fetches the language's words and the code of the
  page it opens all at once instead of one after another; the route map's styles come with the pages
  that use them (the first visit's styles are about 20 KB compressed instead of 26 KB).

## 1.6.6 - 2026-12-06

**A tidier panel that loads in steps, and leaner reports from the agents.** The panel keeps its looks;
its pages are arranged by what you do, say each thing once, and load what is on the screen first.

- **The pages in groups**: the top line reads Overview · Servers, Protocols, Routing · Users ·
  Monitor, Audit · Access, Settings, with a hairline between the groups.
- **Overview**: the line under the title says whether anything needs you. One traffic chart with two
  spans (all servers, the last 30 minutes; users, 14 days) replaces the two charts. Recent activity
  loads when it is scrolled to.
- **Servers**: Classic and Explorer are one list. The figures on top count and filter (online,
  offline, waiting, need a look, older agent, data 80%+, ends in 14 days), then search, group and
  order, all kept in the address. Each server shows one note (apply error, restart needed, missing
  software, port policy problem or older agent) and at most three protocols, the rest as +N. The
  country chips and protocol buttons are gone: `cc:` and `kind:` in the search do the same.
- **Users**: the same figures on top (online, need a look, paused, out of data, expiring), a search
  and an order (most connected, busiest now, most data used, ends soonest, refreshed lately,
  newest), kept in the address. The sign-in name is under the user's name; the addresses of the last
  24 hours are on the user's page. Speeds are asked for only while somebody is online. Long lists
  draw 50 rows at a time and more as you scroll.
- **Settings**: the tabs go Panel, Security, API & MCP, Notifications, then Certificates, Dynamic
  DNS, then Backups, Updates, Plugins.
- **Loading in steps**: every page is its own download. The first visit fetches the frame and the
  page it opens (about 26 KB of compressed script instead of one bundle of about 1 MB); the pages
  people open most follow while the panel is idle, the others when a link is pointed at. The
  console's terminal downloads with the first console. Pages share what they fetched and keep it for
  a moment, so going back shows it at once while it refreshes. The panel asks who is signed in and
  the site's settings at the same time, and the site's settings only once.
- **A light server list**: `GET /api/servers?view=brief` has what lists and pickers need (names,
  state, place, protocols, load, data used). Monitor, Audit, users' pages and the user, plan and
  forwarding forms use it instead of the full list. On a server's page, the connected-addresses chart
  and the activity load when they are scrolled to.

**Leaner reports from the agents.** Every part of a report was checked against who reads it
(`docs/reports-audit.md`). A typical server (3 protocols, 50 users online) now sends about 23 KB every
5 seconds instead of 32 KB, or 74 KB with the network monitor on. Traffic accounting is unchanged,
and so are online devices and speeds.

- **The network monitor's connections only while someone looks**: an agent sends the live
  connections while Network's overview or connection list for that server was opened in the last 2
  minutes, or while an alert rule on blocklisted addresses, favourites or suspicious ports covers it.
  When the view opens, the next reports carry the connections again, together with the open ones
  that were quiet in the meantime. The seconds' traffic, the history and the other alerts don't change.
- **More of a report goes only when it changes**: the cores' state, users' forwards, server
  preparation, the security mode, the setup script's result (up to 16 KB, until now with every
  report), the agent's and cores' use of the server, the outbox figures, how the agent reaches the
  panel, and the applied configuration. Everything is still sent whole every 5 minutes.
- **The connection log is written once a minute** for a device that stays online, instead of with
  every report. New devices and new connections still go at once, and when a device leaves, its
  last time goes too, so first seen, last seen and connections end up the same.
- **Dropped what nobody read**: the report's timestamp, the monitor's live "rest" counts, each user's
  speed where it is exactly the sum of their speeds per protocol (the panel adds those up), and the
  panel's clock in its answer.
- **Compatibility**: the new behaviour starts only once the panel's answer says it takes it
  (`ReportAck.Lean`). Older panels get the reports they got before, and the panel still takes
  reports from older agents. `proto.Version` is unchanged. Needs agents and panel 1.6.6 for the
  full effect.

## 1.6.5 - 2026-12-06

**A faster panel, and devices counted from the connections themselves.** Long lists load as you
scroll, live pages follow the agents' reports, slow-changing pages ask far less often, and agents
send what changes seldom only when it changes.

- **Who is connected, exactly** (Xray): an address counts for a user while one of their connections
  from it is open - read from the server's table of open TCP connections and the access log, which
  names each connection's user. A device on one long connection (a stream, a call, a gRPC or XHTTP
  tunnel) no longer drops off, and a device that left is gone at the next report; two users behind
  one address stay apart. UDP transports and addresses behind a CDN or relay go by Xray's online list
  as before (`agent/xray/presence.go`). Needs agents 1.6.5.
- **Reports every 5 seconds** by default for new panels (was 10). Existing panels keep their
  setting: Settings › Panel › Agent reports.
- **Long lists load 20 rows, then more as you scroll**: Monitor's visited sites, names and ports, IP
  history, events and live users; Network's connections, history and recording hosts. The API takes
  `offset` and `limit` on `GET /api/ips`, `/api/dests`, `/api/dests/sites` (now with `total`; no
  longer cut at 300), `/api/net/flows` and a user's `/ips` and `/dests`; without them, answers are
  as before.
- **Refresh paces**: live pages (overview, servers, a server, a user, live users, network) refresh as
  often as agents report and never faster - asking sooner only fetched the same data again.
  Health, protocols, the users list, access, plugins, ping, server charts and users' forwards
  refresh every 5 minutes; event lists and certificates every 30 minutes. Every page still reloads
  when opened, when its tab comes back and after your own changes.
- **Users' own page** refreshes at the supervisor's live pace, answered from one computation per user
  per report interval; a change the user makes shows at once.
- **Lighter reports**: the ports in use, the port inventory and policy, certificates, ports other
  panels take and shares go only when they change (and whole every 5 minutes), once the panel says it
  keeps them (`ReportAck.Same`). Older agents and older panels keep sending whole reports.

## 1.6.4 - 2026-12-05

**Monitor opens on the sites people visit.** What users reached, folded into websites and ranked by how
often - the packet-level tools move to the end and are off until you turn them on.

- **Monitor › Visited sites** (the new first tab; also on each user's page): every name a site loads
  from counts for the site - www.youtube.com, i.ytimg.com and rr3---sn-x.googlevideo.com are
  youtube.com, pbs.twimg.com is x.com, raw.githubusercontent.com is github.com; bbc.co.uk and
  example.com.cn stay whole. Sites are ranked by **how often**: on how many days and at how many hours
  of those days they were visited, then by connections - one page that opens 80 connections at once
  no longer outranks a site visited every day. Sort by connections, people or the latest visit
  instead; filter by period, user, server or text. Connectivity checks, clocks, certificate checks,
  encrypted DNS and push channels, and addresses without a name, are hidden unless you ask for them.
  A row opens to the site's names and ports and to each person's days, hours and share; a person's
  name filters the list to them. **Names and ports** keeps the detailed list.
- **Network monitor**: off by default for new panels, and last on the page (Network, Alerts,
  Recordings), with a note that says how to turn it on. Network › Now shows **domains** and
  **networks (AS)** - who the other side is - instead of the hosts, services, servers and protocols
  tables; connections lead with the name and show the network's owner and number; history groups by
  domain, network, country or program. A server's monitor settings are by the traffic chart.
- **Lighter reporting**: agents send the network monitor's history once a minute instead of every few
  seconds, a connection's program and name only when they are new (and every 5 minutes), the
  interfaces only when they change, and 200 connections per report by default instead of 500.
- API: `GET /api/dests/sites`, `GET /api/dests?site=`, `GET /api/net/history?by=domains`, `domains`
  and `asns` in `GET /api/net/overview`; MCP tool `top_sites`. Old Monitor links (`?tab=dests`,
  `?tab=users&view=dests`, `?tab=network` ...) still land in the right place.

## 1.6.3 - 2026-12-05

A **network monitor** on every server: what crosses its network, connection by connection, read from
packet headers by the agent - the ideas of [Sniffnet](https://github.com/GyulyVGC/sniffnet) rewritten
for many servers at once. It needs agents 1.6.3 (servers with older agents say so and keep working).

- **Monitor › Network › Now**: traffic in and out per second for the last 10 minutes, in bytes or
  packets; the busiest hosts with their country and network, services named from IANA's port
  registry, programs on the servers, countries, protocols and where the traffic goes (Internet,
  local network, the server itself, multicast). Each server's interfaces, packets read and packets
  the capture could not keep up with.
- **Connections**: every connection of the last hour with both ends, the reverse-DNS name, country,
  network, service, the program that owns it, who opened it, bytes and packets each way, speed now,
  TCP flags - filtered by protocol, where, marks or free text, sorted five ways.
- **History**: traffic per minute for up to 30 days (per hour or day beyond), and per host, country,
  network, service, program and protocol (Settings › Monitoring: kept 30 days by default).
- **Alerts** (notification group "Network"): rules on speed, packet rate, a day's data, an address on
  a blocklist, an active favourite or a port with reported misuse. **Blocklists** pasted or read from a
  file (addresses, CIDR and first-last ranges); **favourites** for hosts, services and programs. Alerts
  only tell - nothing is blocked by them.
- **Recordings**: a server records packet headers (never their content) for up to 10 minutes to a PCAP
  file you can download for Wireshark or open in the panel; **import** your own PCAP files and read
  them the same way.
- **Per server** (the gear on Network › Now): leave a server out, choose its interfaces, and count
  only some traffic (protocols, ports, addresses, IP version, or everything except them). Applied
  live - nothing restarts and nobody is disconnected; reading packets never touches the traffic.
- **The users' view** of Monitor (online now, addresses, destinations, blocked) moved to Monitor ›
  Users; old links still land there.
- **The users' own page, redesigned to be read at a glance**: a greeting with one word on whether
  they can connect (ready to use, data running low, ends soon, paused ...), then plain sections -
  overview (data left, when it renews, when access ends, devices online, and the link in one tap),
  connect (three steps and the apps), usage, devices, port forwarding (only for users who have it)
  and account (password, Telegram, sign out). Nothing is said twice, plain words replace "cycle",
  each section has its own address (`/me#/me/connect`), and it fits phones and all eleven looks;
  the bar no longer shows the page through it, and a menu of one page is left out.
- **API and MCP**: `/api/net/*` (overview, connections, history, minutes, lists, favourites, rules,
  recordings, imports) and the tools `network_now`, `network_connections` and `network_history`.

## 1.6.2 - 2026-12-05

Rosélune now speaks **English, Simplified Chinese and Traditional Chinese**. Choose a language
from the globe menu on the panel, status page or users' page; your browser remembers the choice.
English remains the default for new and existing panels.

- **Chinese interfaces** across the panel, status page and users' own pages, including forms,
  confirmations, charts, forwarding rules and navigation. Dates, durations and region names follow
  the chosen language. API errors, agent reports and plugin-provided text may still be in English.
- **A site-wide default language** in Settings: English, Simplified Chinese, Traditional Chinese,
  or Follow browser. A visitor's saved choice takes priority. The settings API exposes this as
  `default_lang` (`en`, `zh-Hans`, `zh-Hant` or `auto`).
- **Subscription pages** have a language picker, translated usage and import instructions, and
  support `?lang=en`, `?lang=zh-Hans` and `?lang=zh-Hant`. Region-denied notices follow the site's
  language setting, including browser detection when it is set to auto.
- **Chinese typography for all eleven looks**, using local system fonts, adjusted spacing and
  upright Chinese headings. Chinese translation catalogs load only when needed.
- **Translation checks** cover catalog keys, placeholders, language switching and regional
  terminology; panel tests cover saving and serving the default language.

This release changes the panel and its web pages; it requires no new agent capabilities.

## 1.6.1 - 2026-12-05

**Port forwarding for users**, an **audit trail** of what changed and what the servers did with it,
and a **lighter panel and agent**. Upgrade the panel (**Settings › Updates** - nobody is
disconnected); agents follow by themselves. Users' forwarding rules, per-core resource use, the agent's
gap reports and the lighter outbox need agents 1.6.1 (users' rules also need nftables).

### Port forwarding for users

Let a user forward ports of a server themselves, within limits you set, from their own page. It
stands apart from their link and plan.

- **Authorizations per user and server** (user page › Port forwarding): the networks (TCP, UDP or
  both), the entry ports (a range, or any free port), how many rules, a data allowance (upload plus
  download, all rules together, optionally starting over on a day of the month), a shared speed limit
  each way, an end date, and a note. Turn one off, reset its usage, change it or revoke it.
- **Users make their own rules** on their page: from a server port - picked for them or chosen in
  the range - to a host and port, TCP and/or UDP, optionally only from addresses they list. They see
  where devices connect, whether the rule runs (and why not), the addresses it leads to, and its
  traffic today and all time, and can change, turn off and remove their rules. They see nothing of
  anyone else's, and nothing of the server's administration.
- **Safe destinations**: rules never lead to the server itself, private networks, link-local
  addresses (the cloud's metadata service) or reserved ranges - checked when saved and again on the
  server on the addresses a name resolves to now. You can allow chosen networks (or the server
  itself) per authorization.
- **Stops when it should, and only then**: turning an authorization off, revoking it, its end date
  and its data running out stop its rules at once and end the connections open through them;
  nothing else on the server is touched. Data again (next cycle, a higher allowance, usage reset) or
  a later end date and they run again by themselves. A rule the user turned off stays off; one you
  turned off only you turn on.
- **Usage that sticks**: removing a rule, restarting the agent or the server never gives data back.
  Events at 80% and 100% of the data and when an authorization ends (notification group "users").
- Your own forwards and users' rules never share a port; the server page shows users' rules with
  their owner. Removing or turning off any forward now also ends the connections open through it.
- API: `/api/forward-grants`, `/api/portal/forwards`; MCP tools `list_forward_grants`,
  `set_forward_grant`, `reset_forward_usage` and `revoke_forward_grant` (needs confirm=true).

### Audit

A new **Audit** page. Each record says what was observed, where, and what is not known.

- **Changes**: every change made through the API - in the panel, with a token, by a plugin, by the
  assistant (MCP) or by a user on their own page - with who made it and how (tokens named, never
  shown), what it asked for with secret values redacted, the answer (refusals and failures too) and
  the servers it touched. Each change leads to the configuration revision that carried it to each
  server and what the agent said: applied, applied with errors, waiting for a restart, replaced before
  it was applied, or not known. Searchable by time, channel, server, user, protocol, forward, result
  and text. The values before a change are not kept, nor changes made outside the API (the Telegram
  bot, the panel's own jobs - those are in the timeline).
- **Revisions**: every configuration each server was given, when, what its agent said, and which
  changes it carried.
- **Gaps**: what was not collected - client addresses or destinations an agent left out over its
  limits, reports that never came, health scans that did not come - per server, with when and how
  much; and what your settings do not collect at all. A gap is not a measured zero; traffic and usage
  are never left out.
- **Health history**: each finding's history beside its status - every report with its evidence
  (process and start time, program, file hash, key fingerprint, account, unit), when the condition
  stopped or held again, who acknowledged or marked it expected, protective steps and undos with the
  agent's answer, and whether the first scan after a step still found the condition. New baselines
  (with why, as far as the panel can tell), scans that did not come and findings left out are there
  too.
- **Forwarding usage** per day and rule, with the user and authorization of the day - removed rules
  keep what they were - set against each authorization's billable count.
- **Destinations** say where they come from: what the device asked a proxy for, or a connection the
  server's kernel saw (WireGuard). A WireGuard name now comes only from a DNS answer that was valid
  when the connection started, a later lookup never renames it, and the address it went to stays
  beside the name; an address several names shared (a CDN) is shown as the address, with the names.
- Settings: the change log on or off (turning it off needs a signed-in browser), whether it keeps
  requests, and how long audit records are kept (180 days by default). MCP tools `audit_changes` and
  `collection_gaps`; API under `/api/audit/`.

### Lighter

Measured against 1.6.0 with the same fleet (40 servers, 3000 users):

- **Reports**: 16.5 → 1.5 ms of processor time per report. A report reads only the users it names,
  and device limits are checked at most every 2 seconds per account (the last report always), not
  with every server's report.
- **Overview with 16 viewers at once**: 307 → 34 ms per refresh. The overview and live traffic are
  computed once per moment and shared by everyone looking; the 14-day history at most once a minute.
- **Agent outbox on disk**, one hour of reports every 10 seconds: idle 720 → 60 writes (97 → 10 KB),
  busy 720 → 360 writes. Everything that counts is still on disk before it is sent.
- **Agent**: the listening ports (read from the kernel's socket tables, megabytes on a busy server)
  and what the host supports are looked up every 10 seconds, not with every report - a live view
  reports up to twice a second. An idle server's reports carry no batch until there is something to
  count (interface counters at least once a minute).
- **What each core takes**: the server page shows processor and memory for the agent, Xray,
  Hysteria2, realm and the users' own servers, and what the agent's report queue wrote.
- **A simulated fleet** of 200 servers reporting every 10 seconds, 10,000 users and 16 people with the
  overview open, for 2 minutes: processor 2.37 → 0.30 cores, memory at the peak 354 → 77 MB, reports
  answered in 14 ms instead of 386 (p95), the overview in 51 ms instead of 338.
- **A real agent** on an idle server for 5 minutes: disk writes 3.5 → 0.7 MB an hour; processor,
  memory and traffic to the panel unchanged.

### Fixed

- **Stranding look**: the Look and Account menus in the panel's top bar opened unseen, so another look
  could not be picked. They show again.

## 1.6.0 - 2026-11-29

A **port policy** for any server: po0's way of keeping a server closed to everyone but what you
approve, with your own devices reporting where you are. Managing who reaches your servers takes
fewer clicks, and the Stranding look and Windows get their fonts right. Upgrade the panel
(**Settings › Updates** - nobody is disconnected); agents follow by themselves, and a server can use
the port policy once its agent is 1.6.0. Start with [the tutorial](docs/port-policy-tutorial.md).

- **What listens, reported**: each agent reports the ports its server serves - SSH, the protocols,
  WireGuard, forwards and anything else - with the program, its unit, the address family and whether
  it runs. They are candidates on the server's page: finding a port lets nobody in.
- **Approve ports, choose who connects**: everyone, users' registered addresses and your entries, or
  your entries only. While the policy is on, everything else is dropped without an answer, IPv4 and
  IPv6. An approval is for the program serving the port now: a port another program takes, an SSH
  server that moves and a service that stops are closed until you approve them again - checked every
  few seconds on the server.
- **Entries with their own credential** (`management-ssh`): bound to the ports you choose, one
  server each. The credential is shown once and goes in the app's own settings - never in a link or
  a downloaded file. Loon, Surge, Stash, Egern and Quantumult X report the device's address by
  themselves when the network changes and on a schedule; Shadowrocket through Shortcuts; Clash Verge
  Rev and other mihomo clients with a small script. A report replaces the entry's address of its
  kind; the same report again changes nothing, a late one never brings an older address back.
- **Applied means applied**: the page says *Applied* only once the server reports the very policy
  the panel sends, and shows the reported and the active address of each entry and any error. A
  policy the server cannot apply leaves the last one that worked in force.
- **Safe to try and to undo**: turning it on starts a 10-minute trial the server ends by itself
  unless you keep it; on the panel's own server, the panel stays reachable from where you are. After
  a reboot, the server holds every new connection until its agent has checked its ports again.
- Changes only from a signed-in browser; tokens and the assistant (MCP tool `port_policy`) can read it.

Managing access, simpler:

- **Approve the usual ports** in one click: SSH for your entries, the protocols, WireGuard, forwards
  and the panel for everyone (or your users' registered addresses where they must register). The rest
  is listed for you to decide.
- **Copy approvals to other servers**: each port where the same program serves it there, and SSH to
  each server's own SSH port, whatever its number.
- **One entry on several servers** at once, each with its own credential. One plugin or module takes
  them all in its setting, separated by commas, and reports to every server.
- **At a glance**: the server list marks servers with a port policy - applied, on trial, or what is
  wrong. Alerts and notifications (group *servers*) say when a server could not apply its policy or an
  approved port closed because another program took it.
- Under the hood: the IP allowlist and the port policy share one trial, and handlers share one way of
  loading the server from the address.

Looks:

- **Stranding**: figures no longer break between the number and its unit, labels over figures keep
  the figures on one line, long titles wrap evenly, and text scrolling under the bottom edge (and the
  panel's top bar) fades and blurs away instead of running into its words.
- **Windows**: every look picks its fonts from what Windows has - Segoe UI Variable for the plain
  looks, Bahnschrift for Umbrella and Postmodern, Sitka for the serif looks (Paper, Ink, Romance,
  Time), Cascadia Mono for code and Minecraft. The Stranding look sets its thin, wide capitals for
  Segoe UI on Windows.

## 1.5.5 - 2026-11-28

An IP allowlist for your servers' own ports, turned on server by server. Upgrade the panel
(**Settings › Updates** - nobody is disconnected); agents follow by themselves, and a server applies
the allowlist once its agent is 1.5.5.

- **Upgrading from 1.5.4:** The panel carries the active shared allowlist over to each server it
  covered and keeps any remaining trial time. Server exclusions, additional addresses and open ports
  carry over as well.
- **IP allowlist** (each server's page, and Settings › Security): on a server where you turn it on,
  SSH and every other port Rosélune does not serve let in only the addresses you list - to everyone
  else they look closed. Nothing else changes: users connect as before (protocols, WireGuard,
  forwards and relays stay open everywhere), the agent keeps its link to the panel, and on the
  panel's own server the panel's ports stay open. One shared list applies to every such server; each
  adds addresses of its own and can keep ports open to everyone.
- **A trial first**: turning it on for a server starts 10 minutes that the server ends by itself -
  even without the panel - unless you press **Keep it on** after checking SSH. The panel refuses a list
  without the address you are using, and turning it on, the lists and the limit need a signed-in
  browser.
- **The oldest makes way, like po0's firewall**: each server lets in at most 5 addresses by default
  (up to 30, your choice). A machine can register its address from cron with an API token
  (`POST /api/allowlist/entries`, `deploy/allowlist-client.sh`); when the list is full, the entry seen
  longest ago is removed to make room - unless you pinned it.
- **A specific address on a specific server** through the API: `POST /api/servers/{id}/allowlist/entries`
  (and `PUT` / `DELETE .../entries/{name}`) with an API token of full access; a token cannot remove a
  pinned entry.
- **Users register their own address, like po0** (a server's page › IP allowlist › *Users must register
  their address*): on a server where you turn it on, its protocols, WireGuard and forwards let in only
  the addresses your users registered - plus your allowlist and the panel's. Users register on their
  own page (**Your addresses › Add my current address**) or let their app do it: a one-tap **Loon
  plugin** and **Surge / Shadowrocket module** register the address by themselves whenever the network
  changes (and every 30 minutes), reaching the panel DIRECT so it sees the user's own address - one
  that is one of your servers' is refused. How many addresses each user may register is set per user
  and plan (3 by default, up to 30); a new one replaces the one seen longest ago, at most one a minute
  per user, and an IPv6 address counts as its /64. Each user's addresses are theirs alone. SSH, the
  panel's link and other servers are not affected.
- **Dynamic IP addresses follow by themselves.** Nothing to tick any more: when a server's agent
  reports a new IP address, a server set by IP (or with no address) moves to it, and users' links,
  other servers' proxy passes and traffic rules and forwards to it use it at once. A name as the
  address is followed once it resolves to the server (never a CDN's): the panel checks it after every
  change and says when it lags behind. Keeping the name in Cloudflare stays your choice. The API's
  `ddns` is set by the panel now; sent, it changes nothing.
- **Users limit their own devices**: on their own page (**Connected now › Limit my devices**), each user
  can choose how many devices may use their account at once - in case someone else got their link.
  More than that are turned away (the first ones keep working) until one goes offline, for that user
  alone: nobody else is affected, even behind the same address. It can be lower than the plan's limit,
  never higher, and the user's page in the panel shows it.

## 1.5.3 - 2026-11-25

DrawBridge - lines of servers with backup routes - new ways to find servers and users among many, and
the cores of November 2026, two of them with security fixes. Upgrade the panel (**Settings › Updates** -
nobody is disconnected); agents follow by themselves. Then upgrade Xray on each server (its page ›
More actions, or at night with automatic core upgrades): it restarts once.

- **Security: Xray 26.11.9.** Xray 26.10.21 dropped three root certificates whose private keys were
  broken, and 26.10.31 turned MPTCP off, which a Linux kernel flaw made a way in (update the servers'
  kernels too). A panel whose Xray version in Settings is older than 26.10.31 moves to 26.11.9 by
  itself; servers upgrade only on a click, as always. New servers also get Hysteria 2.14.0, mieru
  3.40.0 (it fixes a way around its private-address check - Rosélune's own firewall rule for users'
  servers already closed it) and sing-box 1.14.4.
- **Upgrade mieru, Snell and AnyTLS on running servers** (the server's page › More actions, or
  `upgrade_solo` in the API and MCP): they switch to the versions in Settings, and each user's own
  server of a program that changes restarts once - its users reconnect by themselves. Needs agent
  1.5.3.
- **Security: golang.org/x/net 0.62.0 and golang.org/x/crypto 0.59.0** (GO-2026-6866, GO-2026-6860,
  GO-2026-5932). Rosélune did not call the affected code; the libraries are updated all the same.
- **The real addresses of users behind Cloudflare.** Xray 26.10 and later ignore X-Forwarded-For
  unless told whom to trust, so behind the CDN every user looked like Cloudflare: Monitor showed its
  addresses and IP limits counted them. CDN protocols now trust Cloudflare's CF-Connecting-IP (it
  takes effect live).
- **Loon: mieru, Snell, XHTTP and VLESS Encryption.** Loon's subscriptions now carry mieru (over TCP),
  Snell, VMess, VLESS and Trojan over XHTTP, and VLESS Encryption, in the lines Loon's manual writes -
  the newest of them reached Loon's TestFlight builds first.
- **Hysteria 2.14's new rule syntax** (acl.rules, acl.rulesFile) in a protocol's own configuration is
  refused with a reason, as acl.file was: the private-address rules cannot be put in front of it.
  Write the rules under acl.inline.
- **Fixed: a protocol with backup routes could not be changed in its form** (leaving directly, or
  making a backup the main exit, answered with an error). The backups now follow: leaving directly
  takes them along, and a backup made the main exit leaves the list.
- **Fixed: a backup route could lead back to a server before it** in the line (A to B, then by B's
  backup to C and back to A). Such a pass is now refused, backups included.

- **DrawBridge: chains of servers.** On the Protocols page, draw a line: choose the servers traffic
  should cross, in order, on a chart of all of them, pick a protocol on each (or have one made from a
  preset), and lower the bridge. Each hop can prefer IPv4 or IPv6, or use only one, to reach the next
  server, and the last server can do the same to reach sites. Applied live; raising a bridge takes its
  first pass away.
- **Backup lines.** Any hop can have backup exits in order of priority - ending at the same exit or
  another, or as a last resort leaving directly. Xray checks every line each minute and traffic takes
  the first that answers, going back as soon as the main line does (one Xray restart the first time,
  on your click).
- **Proxy pass chains have no length limit** (two passes at most before). Every hop still goes to
  another server, and a chain never comes back to one it crossed.
- **Choose the address traffic leaves from** on a server with several.
- **DrawBridge's route map.** The passes between your servers are drawn as a route graph - from where
  users connect to the Internet, backups dashed and ranked. Point at a server to light its lines, choose
  it to set its backups, IP versions and the address it leaves from, drag it to arrange the picture.
  Right-click a server, a strand or a line for what can be done there: edit the line or a backup
  route, add a backup, make a backup the main line or change its place, take a server out, stop
  passing on, delete - each asking first.
- **One editor for lines and backup routes.** Choose servers on a chart of all of them (grouped by
  country, with search and filters), open one to see its protocols, and pick one, have the panel make
  a new one, or write your own from a template. A backup route can cross as many servers as a line;
  hops can be dragged into another order, taken off or given another protocol, and every protocol on
  the route can be named there - the one users connect to with the name their apps show. What a
  change leaves unused - protocols made only for chains - is removed. The Lines list shows every
  backup under its line.
- **A Modern layout for the Protocols page** (Classic stays the default): one row per server with its
  protocols as compact chips, numbers that filter, and the route map folded above - made for many
  servers and long chains.
- **The drawbridge as a built-in logo** (**Settings › Panel › Logo**), drawn like DrawBridge's own mark.
- **Servers: an Explorer layout** (Classic stays the default). Numbers on top that filter (offline,
  waiting, need a look, older agent, data nearly used, ending soon), countries as chips, protocol
  filters, a search that also takes keys (`cc:jp`, `status:offline`, `kind:vless`, `is:v6`, `is:nat`),
  groups by country, status or agent version, and nine orders. The page's link keeps the view.
- **Monitor › Live: Sessions.** Everyone online drawn as sessions between users and servers, the
  busiest first, each strand as thick as what it carries now. Type part of a name, an address, a place
  or a network to find someone among many (Enter opens them); a user's card has their speed over the
  last minutes, each server and protocol, and each address with where it is. The list is one click
  away.
- **The Stranding map stays readable with many servers.** Points of neighbouring countries move apart
  instead of covering each other, and every name finds a free place around its point - further out
  with a line to it when needed, the name alone where there is little room, and only on pointing where
  there is none. Names stay where they are as the numbers update.
- **The Stranding look in the panel.** The panel can now wear the Stranding look too (the palette
  button, or as the site's default in **Settings**).

## 1.5.1 - 2026-11-12

Two fixes, one of them for security. Upgrade the panel (**Settings › Updates** - nobody is
disconnected); the agents need nothing.

- **The console works again.** It closed about ten seconds after it opened, whatever was typed: the
  time limit for the browser's first message stayed on the connection after it was meant to be lifted.
  Consoles now stay open until the shell ends, the window is closed or nothing is typed for 30 minutes.
- **Security: fake agent reports can no longer fill the panel's memory.** A report sent over HTTP was
  read whole (up to 32 MB) before its signature was checked, so anyone could send many at once and
  make the panel run out of memory. A report is now read only once its headers name a known server
  with a close clock, and all report bodies read before their signature is checked take at most
  128 MB, two at a time from one address. Agents report over their WebSocket in any case, which is
  checked before anything is read.
- **Security: built with Go 1.27.4,** which fixes an HTTP/1 server crash in the standard library
  (GO-2026-6859).

## 1.5.0 - 2026-11-08

The live view, fixed. Upgrade the panel (**Settings › Updates** - nobody is disconnected); the agents
follow by themselves.

- **Monitor, Servers and the other live pages work at any report interval.** When pages asked faster
  than the panel answered (the live view, over a distant connection), they kept only the newest
  request's answer - which never came in time - and showed nothing or stopped updating. A page now asks
  again only once its last answer is in, and shows every answer that arrives. The status page waits for
  each answer too.
- **Users no longer read as idle in the live view.** A speed was measured over one report: at half a
  second that was too short to count at all, and at a second or two a pause in a download read as
  idle. Speeds are now measured over the last 5 seconds at least, and still change with every report.
  At 5 seconds and slower nothing changes.

## 1.4.9 - 2026-11-08

A live view: agents can report up to twice a second. Upgrade the panel (**Settings › Updates** -
nobody is disconnected); the agents follow by themselves.

- **A live view: agents can report up to twice a second.** **Settings › Panel › Agent reports** offers
  0.5, 1, 2 and 3 seconds besides 5 seconds to 2 minutes (10 seconds stays the default). The Overview,
  Servers, a server's page, Users' speed and Monitor then refresh just as often, and the status page, for the
  supervisor, as often down to once a second. Servers do more work and so does the panel, so it is meant for while you
  watch; traffic is still recorded every few seconds and exactly as before. Agents need 1.4.9 for it
  (they upgrade by themselves); older ones keep reporting every 10 seconds.

## 1.4.8 - 2026-11-07

A new look, Minecraft, and a logo for it. Upgrade the panel (**Settings › Updates** - nobody is
disconnected); the agents follow by themselves.

- **A new look: Minecraft,** laid out anew. The pages' menu leaves the top and becomes a hotbar of
  slots along the bottom of the screen, the page you are on in the white frame. Every section and
  dialog is dark glass over the world, white type with a hard shadow on it, and what sits in it (cards,
  switches, figures) a darker well. Titles stand centred in
  block type with a hard shadow beside a small grass block, the page's buttons under them; tabs are
  an inventory's tabs; tables on the page stand in a dark well. The status page's overview is a
  game's screen: a bar over the Earth, a block in the middle; resources as debug text; events as chat; and
  servers listed as the game lists multiplayer servers, each with a block for its state, its load and
  bars of signal. Each server has a material of its own; its Servers and Events pages keep that dark glass, with traffic and load in slots and each event a line with its block, and a server's details open as a small dark window in three tabs. In a wide window the menu moves to the top right. Nothing is a progress bar there: a day is a block - grass, gold, or a zombie
  for an outage - and a day's traffic, or the last half hour's, a column of ground. Every movement is in whole steps, screens
  change at once, and notices slide in at the top right. Behind it all, a world of blocks drawn in the
  browser - hills, trees, sea and clouds that pan slowly, a sky, sun and moon that follow the browser's
  clock - with the sign-in page a title screen on it. Buttons are stone (emerald for the main one) with a white frame under the
  pointer, fields are black wells, bars fill like the experience bar. In the palette
  button, in **Settings › Panel › Look**, on users' pages and subscription pages; `default_tone` and
  the MCP tool accept `minecraft`. Nothing is fetched from other sites: the textures are tiny pixel
  drawings inside the stylesheet. It moves in small jumps, as a game of blocks does: the block beside a title floats, windows and the
  hotbar arrive, bars fill a segment at a time and what you press gives way - and all of it stands
  still for anyone who asked their device for less motion. All type, figures included, is Monocraft
  (open licence, served by the panel itself), and on the status page the Earth is a block: the same
  places on the six faces of a cube of water, land and ice, its lines streams of square particles. The status page's charts now take their
  colours from the panel they are drawn in.
- **A new logo: the Pixel rose,** the rose in square pixels with the crescent moon at its heart, in
  **Settings › Panel › Logo** and in `logo_mark` as `pixel`. The Minecraft look shows it in place of the
  rose.

## 1.4.7 - 2026-11-07

Time is drawn again, and Postmodernism has its right name. Upgrade the panel (**Settings ›
Updates** - nobody is disconnected); the agents follow by themselves.

- **Time, drawn again.** Three quarters of a very large, plain watch dial now stand, slightly
  tilted, at the left edge of every page, on near black: a double ring, a minute track, applied
  batons and faceted leaf hands, telling the browser's time. The status page's clock shows the
  browser's time too, in every look; in Time the dial takes its place and the masthead keeps only
  the date. Over it the pages are laid out anew, like a fine journal: a masthead with the menu
  beneath it, great titles and figures in a bold high-contrast serif, fine rules and double rules,
  on thin black sheets over the dial.
- **The look's name is Postmodernism** everywhere people read it (`postmodern` stays the value in
  settings and the API, so nothing needs changing).

## 1.4.6 - 2026-11-07

An assistant can now do what 1.4.4 and 1.4.5 added to the pages. Upgrade the panel (**Settings ›
Updates** - nobody is disconnected); the agents follow by themselves.

- **The MCP server catches up.** `speed_now` gives each user's speed in total, per protocol and per
  address; `server_network` a server's network profile, the address masked; `update_user` takes
  `blocked_sites` and `blocked_on` for one user's blocked sites, and `get_user` shows them;
  `set_agent_upgrades` turns automatic agent upgrades on or off.

## 1.4.5 - 2026-11-07

Agents that keep up by themselves, blocked sites for one user, each user's speed in the list of users,
and an Overview that keeps its shape. Upgrade the panel (**Settings › Updates** - nobody is
disconnected): from then on the agents follow by themselves. Blocking sites for one user on mieru or
AnyTLS takes the restart the page asks for.

- **Block sites for one user.** A user's **Edit** has **Blocked sites** too: write the sites, tick one
  protocol or several, and that user alone no longer reaches them there - nobody else is affected.
  It works on VLESS, VMess, Trojan, Shadowsocks, SOCKS5, HTTP (at once) and mieru and AnyTLS (at the
  next **Restart now**). Hysteria2's rules are the same for everyone, so it can only block for the
  whole protocol; Snell and WireGuard cannot block sites.
- **A README worth reading,** with pictures of the panel from the demo fleet. The demo agents report
  speed now as real ones do.
- **Monitor › Live takes less room.** An address connected through several protocols is one line now,
  with each protocol and its own speed beside it (from agents 1.4.5) and the address's speed at the
  end. Each user's total stands out on their own band, in larger figures.
- **Agents upgrade by themselves.** An agent older than the panel is now upgraded without asking,
  within minutes and at any hour - a server that was offline when it comes back. Upgrading an agent
  never touches traffic, so nobody is disconnected; it is only noted in the timeline. On by default;
  **Settings › Updates › Upgrade agents by themselves** turns it off. Agents are only ever moved up,
  and servers shared by another panel follow that panel.
- **The Overview's list of servers stays short.** It shows eight servers, those in trouble first,
  then the busiest, and a line to the rest; **Needs attention** scrolls inside its panel. The page
  keeps its shape with any number of servers.
- **Speed now in the list of users.** **Users** has a new column with each user's download and
  upload right now, over all their servers and protocols, updated every 5 seconds: the same figures
  as Monitor › Live, each user counted once.

## 1.4.4 - 2026-11-07

Block sites on one protocol, a network profile on the status page, and a new look. Upgrade the panel
(**Settings › Updates** - nobody is disconnected). The agents only need upgrading (server page ›
More actions › Upgrade agent - nobody is disconnected) to block sites on mieru and AnyTLS.

- **Block sites on one protocol.** A protocol's form has a new part, **Blocked sites**: write
  *anthropic.com, google.com* and that protocol alone no longer reaches them or their subdomains,
  whatever traffic rules say. VLESS, VMess, Trojan, Shadowsocks, SOCKS5 and HTTP take it at once with
  nothing restarted, Hysteria2 by restarting once (saving asks first), mieru and AnyTLS at the next
  **Restart now** (they need agent 1.4.4). Snell and WireGuard cannot tell sites apart, so they
  refuse a list rather than pretend. It works on the name the app asks for, and on the name in the
  connection for all but mieru; open connections keep going until they end. Also in the API
  (`blocked_sites`) and MCP (`add_protocol`, `update_protocol`).
- **A new look: Time, in place of Vampire Princess.** The slow build of a film score: near-black with
  a cold steel cast, titles in thin wide capitals that close in as they appear, a crescendo of fine
  bars under them, one amber note for what matters, hairlines instead of boxes, and a streak of light
  that swells behind the page. The sign-in opens between black bars. Like Postmodern it has no globe.
  Vampire Princess is gone: a panel set to it opens with Romance, and anyone who had picked it gets
  the panel's look, until a new one is chosen.
- **A server's network profile on the status page** (Settings › Status page › Show each server's
  network profile, off by default). A server's details gain its network (ASN and holder), what the
  address is used for, an IP score from 0 to 100 with what took points off, what public lists say
  about its /24, and a graph of its BGP routes. The address stays hidden: the page gets it with its
  last four digits masked (the last four groups for IPv6), for the supervisor too, and the panel
  never sends it anywhere - RIPE is asked about its /24, PeeringDB about its network, and the public
  lists are downloaded and compared on the panel. The score is Rosélune's own reading of those
  lists, once a day; IPv6 addresses have no score, because the lists cover IPv4 only.

## 1.4.3 - 2026-10-30

Live speed per user and per address, a calmer Monitor, a new look, and fixes. Upgrade the panel
(**Settings › Updates** - nobody is disconnected), then the agents (server page › More actions ›
Upgrade agent - nobody is disconnected): speed now is measured by agents 1.4.3; until then the
Monitor names the servers that do not measure it yet.

- **Speed now, per user and per address** (Monitor › Live). Each user's download and upload right
  now, over all their servers and protocols, and under it each address they connect from with its
  speed on that server. A user going through a proxy pass is counted once - on the server they
  connect to, not again on the exit (the exit counts that traffic as the pass's own, never a
  user's, and its view of the entry server is no device). The servers' network rates and the
  bandwidth counters are unchanged. Agents measure it from 1.4.3: per user from what their
  protocols carried, per address with a small firewall table of its own (`inet meridian_rate`,
  counting only the users' protocols' ports) that cannot touch the main one. *Needs agent 1.4.3.*
- **Monitor, calmer: five tabs instead of eight.** **Live** puts who is online and how fast in one
  table, by user; **History** holds addresses, destinations and blocked addresses behind one switch;
  **Events**, **Health** and **Ping** stay. The servers' network rate is a line under the figures,
  saying that a proxy pass counts there twice. Old links still land in the right place.
- **A new look: Vampire Princess.** Black velvet with a plum depth, moonlit ivory type in a
  high-contrast Didone, blood crimson and antique gold, under a crescent moon and a scatter of
  stars. It lays the pages out anew: on a wide screen the panel's name sits centred between gold
  rules with the menu in small capitals beneath it; panels are arched boards in a double gold
  frame; figures sit in gold corner brackets; buttons are crimson velvet; tables have gold
  small-capital headers over a double rule; the sign-in is a portrait under the moon. The status
  page shows no globe in this look (the moon moves beside the clock), and the users' page and
  subscription pages follow. Text keeps 4.5:1 (WCAG AA). Pick it with the palette button, or make
  it everyone's in **Settings › Panel › Look**. Romance stays the default.
- **Status page: a day is red only when it was a bad day.** The availability bars went by each
  day's share of the time measured, so just after midnight one minute offline read as 80% - red -
  and the bar for all servers averaged them, so one server down turned it red. After the panel
  itself was down (an update, a restart), every server counted as "stopped reporting" until its
  agent reconnected: an offline event for each, and minutes of downtime that never happened. Now
  a server's silence counts only from when the panel started; a day's colour goes by its minutes
  down (up to 1: good, up to 14: trouble, more: bad); and the bar for all servers is red only
  when every server had a bad day.
- **Destinations count visits.** The list had a Traffic column, but only WireGuard measures bytes
  per site: every Xray and Hysteria2 destination showed "—", and ranking by bytes put every
  WireGuard site above them all. Destinations are now listed and ranked by visits (connections),
  which every protocol counts; bytes are not shown.
- **Shared certificates fill in the domain.** Choosing a shared certificate for a protocol still
  asked for its domain, though the certificate names it. It is now filled in: the server's own
  domain when the certificate covers it, else the certificate's name, else - a wildcard alone - the
  server's name under it (Tokyo 2 with *.example.com: tokyo-2.example.com). A name typed in that the
  certificate covers stays; the API fills it in the same way when none is sent.

## 1.4.2 - 2026-10-30

Security and reliability fixes from an audit of the panel, the agent, the status page and the users'
area. Upgrade the panel (**Settings › Updates** - nobody is disconnected), then the agents (server
page › More actions › Upgrade agent - nobody is disconnected): the fixes that end in *Needs agent
1.4.2* (the country rule, speed limits, shared servers' checks) take effect only then.

- **Security: a shared server's guest panel cannot reach this host through DNS rebinding.** A guest's
  ping monitor was checked against public addresses by name, then each probe looked the name up
  again - an answer that changed in between could send it to this host or a private network. A round
  now resolves once and probes the address it checked. The guest's camouflage check works the same
  way: Xray gets the checked address, not the name. Needs agent 1.4.2.
- **Security: the status page no longer shows a ping monitor's target as its name.** A monitor added
  with only a target is named after it and shown to visitors by default, so the public charts read
  "1.1.1.1" although visitors are never to see the target. Visitors now read "Probe 1", "Probe 2" ...
  for any monitor whose name is empty, contains its target or holds an IP address; the panel shows
  both as before. A monitor named after its target keeps following it when the target changes, so an
  old (perhaps internal) address never stays behind as its name.
- **Security: a disabled account's WireGuard files are no longer served.** `/s/{token}/wg/{node}.conf`
  checked only the token and whether the user was paused; a still-known link of a user whose
  account is disabled returned the full configuration, private key included. Every subscription
  route now goes through the same check (rate limit, token, account enabled), and a paused user's
  page never shows WireGuard keys as QR codes or links.
- **Security: a country rule stays in force when its list cannot be read.** After an agent restart,
  with the server's copy of the country list missing or damaged and the panel out of reach, the
  agent replaced its firewall table with one without the rule - the server was open to every country
  until the list came back. And when a changed rule's new list could not be fetched, the newest list
  on disk was applied under the new rule - a block list for one country could end up as the rule for
  others, or as an allow rule. The agent now records the rule nftables last applied (countries, mode,
  exceptions) next to its list; until the new list can be read that rule stays in force, after a
  restart and after a reboot too, and a list on disk that was never applied is never used for another
  rule. With no rule in force it leaves the firewall as it was (and says so); re-applying the firewall
  for SSH blocks follows the same rule. Needs agent 1.4.2.
- **Security: a disabled account's users are shut out of their own page and the bot.** Disabling an
  account stopped its subscription links, but its users could still sign in, keep an open session
  reading their page and link, and use the Telegram bot. Signing in (password or Telegram), every
  request of an open session and the bot's commands now need the account enabled; enabling it again
  lets them back in as they were.
- **Security: a disabled supervisor's account cannot use the Telegram bot.** A browser session, a
  token and the Mini App already refused it, but its linked Telegram account and its chat still got
  commands (servers, users, traffic, events) and could press a button handed out before - pausing a
  user, say. Commands and buttons, in private and in the chat, now need the account enabled.
- **Ping history: a late round no longer rewrites an older five-minute step.** Rounds are kept one
  by one for 49 hours and as five-minute steps for a month; a round older than 49 hours arriving
  late (a server that could not reach the panel for days) refolded its step from the rounds still
  kept - only itself - so a step of 6 answered probes became "3 sent, 3 lost". Such a round is now
  added to the step's totals.
- **Status page: the full-screen globe closes when the status goes away.** A refresh answered with
  "not allowed" (a session that ended, a disabled account, a region refused) switched to the sign-in
  with the globe still "open": the page stayed locked from scrolling with no close button in view.
  Leaving the overview or losing the status now closes it.
- **Ping monitors: editing one measured from a deleted server works again.** Deleting a server left
  it in the lists of the monitors measured from it, and saving such a monitor was refused ("there
  is no server ..."). It now saves with its list as it was (never widened to all servers); the edit
  dialog shows the deleted server as "Removed server #n", to untick.
- **Ping page: "no answer" when the last round had none.** A target that answered earlier in the
  hour and then stopped showed "0.0 ms · 50% lost". The list now has each server's last round's loss
  (`last_loss`): it says "no answer" from that, and the hour's loss reads "lost in the last hour" (in
  the bot too). Editing a monitor set to another interval through the API (2 minutes, say) showed
  "1 min" selected while saving kept 2 minutes; the dialog now shows that interval as a choice of its
  own. The Name hint says visitors never read the address.
- **Ping charts no longer hatch a slow monitor's normal rounds as outages.** Gaps went by the chart's
  step (a minute on the hour's chart), so a monitor measuring every 10 minutes was hatched between
  each of its rounds as "the server did not report". Each monitor's gaps now go by its own interval:
  only a missed round is hatched, and the note no longer says why data is missing.
- **Server history: a failed load no longer passes for the range you picked.** Picking 1 h when its
  request failed left the selector on 1 h and the 24 h charts on screen, with no sign. The charts
  that stay are now dimmed, and a note names the range they really show and says it is trying again.
- **Status page globe: a shared pin lists its servers, and the globe works from the keyboard.**
  Clicking a pin of several servers only highlighted their rows in the server table, which may have
  them folded away (or, at full screen, out of view). It now opens a small list with a link to each.
  The globe can be reached with Tab: the arrow keys go from city to city (and say which), Enter
  opens it, F or the new full-screen button goes full screen, + and - zoom, Esc leaves - and the
  focus comes back to where it was.
- **Status page globe: pins follow their servers.** A server replaced by another in the same city, or
  a server joining a shared pin, left the pin's hover and click naming the old servers; and a pin
  whose local time was unknown at first never showed it once known. Both now update in place.
- **The ping legend counts probes, not chart steps.** The latency and loss under a ping chart averaged
  each step's figures equally, so a step with one lost probe weighed as much as one with six answered
  (50% lost instead of 1 in 7). The panel now sends each monitor's totals for the range (`sent`,
  `lost`, `avg_ms`), and the legend shows those.
- **Backups: retention removes only this panel's own encrypted backups.** Two panels sending
  backups to the same WebDAV folder or S3 prefix counted - and removed - each other's; and a plain
  ZIP took one of the kept places while only encrypted backups were removed, so fewer were kept
  than set. Now only names this panel makes count and go.
- **Backups made close together no longer overwrite each other.** Names carried the time to the
  second, so two backups in the same second went to one file and the destination kept only the
  second. Names now carry milliseconds and never repeat; retention orders old and new names together.
- **Backups › Test checks that the destination really lists and removes files.** A destination that
  took the test file but listed nothing - or answered a removal but kept the file - was reported as
  working, though it would show no backups to restore and never remove old ones. Test now says what
  is wrong with it.
- **Quotas and limits read as entered.** A 1500 GB quota or bandwidth limit showed as "1 TB" or
  "1.5 TB" - on the panel's users, user, plans and servers pages, the status page and users' page,
  subscription pages, alerts, events and Telegram messages; it now shows "1500 GB", and 1.5 TB
  "1.5 TB". Traffic charts label their gridlines with a decimal where rounding misled (a line at
  1.4 TB read "1 TB").
- **Monitor › Online now** shows the IPs and users online and what all servers receive and send right
  now, refreshed every 10 seconds.
- **A speed limit no longer slows down other people on the same network.** Limits were enforced on
  the addresses a limited user connected from, for every protocol - so anyone else behind that
  address (one home or office network, a carrier's shared address) was slowed down too, and two
  limited users there shared one rate. Now WireGuard is limited by the person's tunnel address and
  mieru, Snell and AnyTLS by their own port - exact wherever they connect from; Hysteria2 keeps its
  own per-user check at sign-in; and on VLESS, VMess, Trojan and Shadowsocks an address another user
  is connected from too is left unlimited, with a note on the user's timeline. Needs agent 1.4.2.
- **Plans counted in months end in the right month.** A one-month plan starting on Jan 31 ran until
  Mar 3, one starting on Mar 31 until May 1. A month from the 29th-31st now ends on the shorter
  month's last day (Feb 28 or 29, Apr 30), as the monthly usage reset already did.
- **Traffic from before a reset no longer fills the new cycle.** A server that was offline and sent
  what it had counted after the user's usage was reset (or a new cycle began) added it to the new
  cycle - the user could find themselves out of data at once. It now stays in their totals and
  history only; "last online" no longer moves back with such a report either.
- **Users' page: each server's traffic this cycle restarts with a usage reset.** It was summed from
  whole days since the cycle began, so after a reset in the middle of a day the user saw that day's
  earlier traffic still counted on their servers while their data left showed it gone. It now comes
  from the same counters as the quota, which every reset clears at once.
- **A user's page:** the Online now tab counts devices as the IP limit does (one per address, however
  many servers it is connected to), and Usage by protocol gives each protocol's share of the cycle's
  traffic both ways - shares add up to 100% - and says when the quota counts only one way.

## 1.4.1 - 2026-10-29

A new look, a new logo, fixes and more apps; upgrade the panel (**Settings › Updates** - nobody is
disconnected). Agents need nothing new.

- **Security: built with Go 1.27.3.** It distrusts compromised intermediate certificates
  ([GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809)); the panel reaches that check when it talks
  TLS to its agents, so 1.4.1 is the one to run.
- **A new built-in logo: Confetti.** A cobalt crescent moon cradling a canary sun with a black rim,
  a mint zigzag, a pink triangle and a cobalt dot - the Postmodern look's colours. Like the rose and
  the umbrella, its pieces fly in from every side as pages load, and it is the browser tab's icon
  when chosen. Pick it in **Settings › Panel › Logo**; the rose stays Rosélune's own.
- **A new look: Postmodern.** Cream paper, solid black outlines, hard offset shadows and blocks of
  canary, bubblegum, mint and sky around a cobalt accent, in a geometric display face. It goes
  further than the other looks: on a wide screen the panel's menu becomes a canary rail down the left
  side; panels become outlined boards with a coloured header, figures sit on blocks of colour, tables
  have a black header band, and buttons press into their shadow. The status page keeps its one-screen
  layout without the globe (the figures and the servers take the middle column); the users' page
  and users' subscription pages follow too. Text keeps 4.5:1 everywhere (WCAG AA). Pick it with the
  palette button, or make it everyone's in **Settings › Panel › Look**. Romance stays the default.
- **Users' page on a phone: the clock is no longer hidden.** A long name, or the supervisor's own
  button next to the user's, pushed the header's buttons over the clock and the live dot. On a phone
  the buttons now show only the initial (screen readers still read the name).
- **Users' page: ended access says so.** A user whose access period had ended read *Access until*
  with the date in amber, as if it were still to come; it now reads *Access ended* in red, as on the
  status page's card, and the line under the greeting says *access ended* (next to *out of data* or
  *paused*, when those hold too).
- **More for Shadowrocket**: VLESS Encryption (from Shadowrocket 2.2.78), mieru and VLESS over XHTTP (2.2.81), HTTPUpgrade, and
  AnyTLS with a domain's certificate (2.2.65). Trojan with REALITY, and REALITY over anything but raw TCP, stay out.
- **AnyTLS for Loon** (Build 945 and later), a self-signed certificate pinned.
- Servers with a self-signed certificate never become share links, and an app without a field for a protocol is not given it.

## 1.4.0 - 2026-10-12

Upgrade the panel, then the agents (**Settings › Updates** - nobody is disconnected). The new server
features need agent 1.4; on servers added before, nothing new is installed until you ask (**Servers ›
Install missing software**).

- **Security mode** (per server, **Security mode** on its page): what the agent does by itself
  against what production servers meet every day - blocks addresses that keep guessing SSH
  passwords (5 failures in 10 minutes: an hour out of SSH, a day after 3 blocks in a day; never a
  private address, one that signed in lately, the panel's own or the one you turned it on from),
  makes SSH take keys only (after checking that an account which may sign in has a key, so nobody is
  locked out), and stops a known crypto-miner the health check finds, quarantining its program. It
  does nothing until a person turns it on in a browser and confirms - never an API token, an
  assistant or the bot - and everything it does is in the timeline. Needs agent 1.4.
- **The agent prepares a new server by itself**: once it has its first state it makes sure Xray and
  Hysteria are in place - from their **official GitHub releases**, checked against their published
  checksums - and looks at what the host offers (nftables, WireGuard, a clock kept in time, a public
  address). The panel shows every step as it goes (in the setup guide right after the agent
  connects, and on the server's page), with the download's progress, and says what to do about
  anything the host lacks. A core the server had whose program file goes missing later is installed
  again by itself, and so is one a protocol needs.
- **Servers that ran before get nothing new without asking**: on a server added before 1.4, the agent
  shows the cores it lacks as missing, with an **Install** button on the server's page - and
  **Install missing software** on **Servers** does it on every such server at once (nobody is
  disconnected).
- **Reinstall, or start a server over** (**⋯ › Reinstall…** / **Clean reinstall…** on the server's
  page, or several servers at once from **Servers**): a reinstall downloads every core again from
  its official release and sets every proxy the panel has for the server up again - the same ports,
  keys and links; when a download fails nothing changes. A clean reinstall starts the server over as
  if just added: its protocols and forwards are removed (in the panel too - after typing the server's
  name), the cores and everything Rosélune set up there are cleared, fresh cores come from the
  official releases and the setup script runs once more. One core alone (Xray or Hysteria) can be
  installed again too. Needs agent 1.4; also as the assistants' **reinstall_server**.
- **Cores come from their official release first**, with the panel's copy only as a fallback (it was
  the other way round), and a source whose file does not match its checksum is passed over for the
  next.
- **Cores that upgrade themselves** (optional, **Settings › Cores**): off by default; on, Xray and
  Hysteria follow the versions in Settings at night, one server at a time - each restarts once.
- **Servers with several IP addresses**: a protocol can be given one of its own even behind a
  cloud's elastic or floating IP - the agent asks, from that address, which public address its
  traffic leaves with, and links then give that one. An address devices could not reach is refused.
- **A warning about Cloudflare**: when you add or change a protocol, the domains it depends on are
  looked up. A REALITY camouflage site behind Cloudflare, a domain pointed at Cloudflare's proxy (the
  orange cloud), the address in its links proxied by Cloudflare, or a CDN domain on Cloudflare is
  shown in red in the form, and saving asks once more - it risks being taken for abuse (saving still
  works). *www.cloudflare.com* is no longer picked as a camouflage site by itself.
- **A setup script per server** (1.4 agents): a script the agent runs after the cores are in place,
  as root, once for each version - to install a package, open a port at the host's firewall or tune
  the kernel. Its output and exit code come back to the panel. Browser sessions only, confirmed. It is
  also where proxy software Rosélune does not manage can be installed - the page says plainly what
  that costs (Rosélune cannot audit it: no counting, quotas, limits, rules or logs for it, and the
  health check cannot vouch for its programs) and that support for a missing proxy can be asked for
  from @JensenSu on Telegram.
- **VLESS · TLS · Vision** is offered as a starting point in the protocol form.
- **The protocol form shows Port and Name at once**, right under the choice of protocol (they were
  folded away), and on a server with several usable addresses the address too - a private one with
  the public address devices reach it at.
- **Phones**: long words (addresses, links in error messages) no longer widen the page; the health
  check's risks keep their full width with the buttons below them; the health intro is folded; a
  scrolling tab strip keeps the chosen tab in view.
- **Quick search**: **Ctrl K** or **⌘K** (or **/**, or the magnifier at the top on a phone) finds a
  server, a user, a protocol or a page and opens it.
- **Copy a user's link from the list** (the copy button by their name), and **copy a protocol to other
  servers** (its **⋯** menu): the same settings with keys of their own, on the same port where it is
  free there.
- **Several servers at once**: tick servers on **Servers** to install missing software, reinstall or
  start them over together.
- Fixes: a server with no mieru, Snell or AnyTLS protocol could report an error about their list after
  its folder was cleared; uninstalling an agent now also stops users' own servers (mieru, Snell,
  AnyTLS).

## 1.3.2 - 2026-10-10

Fixes; upgrade the panel, then the agents (**Settings › Updates** - nobody is disconnected).

- **An agent installed again for another panel no longer skips that panel's first actions.** Agents
  remembered which actions they had done by number only, and a new panel numbers its actions from 1
  again: an agent reinstalled for a new panel (or a panel restored from an older backup) ignored
  restarts and upgrades whose numbers it had seen before. Actions now carry when they were made, and
  an install for another panel or server forgets the old panel's actions, its state and the relay it
  reached that panel through. Tested: a new panel's action 31 and another's action 27 both ran on an
  agent that had done actions 27-31 for an earlier panel.
- **The note for servers with IPv6 only** (the **Add a server** dialog, and the page of such a server
  that cannot reach the panel) no longer suggests a relay, which such a server could never learn of,
  and makes sense when the panel is reached at an IPv4 address: it asks for a domain name with an
  AAAA record.
- **Certificates**: the page now says that AnyTLS uses them too and reads a replaced one at once.
- The guide covers every feature: more protocols, a port for each person (mieru, Snell, AnyTLS),
  certificates, the server's page, servers in special places, importing a setup, sharing servers,
  traffic splitting, a person's page, limits, monitoring, health checks and protective steps,
  country rules, sign-in safety, the status page, branding, the Telegram bot, and automation.

## 1.3.1 - 2026-10-10

**Security: upgrade every server's agent, then press restart needed.** In 1.3.0, the users of mieru
and Snell could reach the server itself and the private network behind it through their own
server: their processes ran as root and lacked the guard Xray's traffic has - tested: a Snell user
opened a page that listened only on the server's loopback, and SSH on a private address. Agent 1.3.1
runs every user's own server (mieru, Snell and the new AnyTLS) as the account `meridian-solo`,
without any rights, and nftables refuses that account's new connections to the server itself and to
private, link-local and cloud-metadata networks (DNS to the server's own resolver excepted) - what
users ask for reaches the public internet only. New and changed servers start that way at once;
those already running move over when you press **restart needed** on the server (or **Restart
everything**). Servers without mieru or Snell were never affected.

- **AnyTLS**: a new protocol - TLS whose padding hides the tell-tale pattern of TLS inside TLS. Like
  mieru and Snell, each user gets their own port and a small server (sing-box 1.14.2, from its GitHub
  releases, checked against its checksum; about 15-25 MB of memory each), so usage, speed limits,
  device limits and cuts are exact per user. The certificate is self-signed (no domain; pinned by
  the mihomo apps, sing-box and Surge - iOS 5.17, Mac 6.4.3 and later), from Let's Encrypt, your own,
  or a shared one (then Stash and the Hiddify apps - Hiddify, NekoBox, Karing - can use it too); a
  renewed certificate is read again without a restart. Tested end to end with mihomo and sing-box:
  connecting, a wrong pin refused, the server's own and private addresses out of reach, counting,
  the quota cut and coming back. Needs agent 1.3.1 and nftables.
- **Restart everything** - on a server (**More actions**), on every server at once (**Servers**, and
  Settings › When a user's data runs out): Xray, Hysteria2, every user's own server and the realm
  forwards restart once, with whatever waited for a restart, then the agent - after a confirmation
  that says everyone reconnects. Use it after upgrading agents: until Xray restarts, a long
  connection's data is counted only when it ends, so strict mode cuts late there. Never automatic.
  Needs agent 1.3.1 (older ones are named and left out). The assistant has it too
  (`restart_all_servers`, `server_action restart_all`), only after your yes.
- **The health check looks further**: SSH that lets passwords sign in (or accounts without a
  password), accounts with an empty password, programs with administrator rights in `/tmp`,
  `/var/tmp` or `/dev/shm`, changed sign-in rules (`/etc/pam.d`, `/etc/security`), start-up files
  (`/etc/profile`, `/etc/profile.d`, `bash.bashrc`, `/etc/environment`, root's `.bashrc` and
  `.profile`), library paths (`/etc/ld.so.conf.d`), and updates waiting for a restart of the server.
  Files newly watched are learned quietly at the first check after the upgrade.
- **Protective steps**: where the server can do something about a risk, the risk has a button that
  says what - **Stop it** (the process; its program goes into quarantine when it sits outside the
  system folders), **Remove this key**, **Lock** the account (its processes stop too), **Turn it
  off** (a service started at boot), **Move to quarantine** (a planted scheduled task, sudoers or
  profile file, `ld.so.preload`, a program with administrator rights in a temporary folder), **SSH:
  keys only**, **Block** the addresses that keep guessing SSH passwords. Nothing happens until you
  press it and confirm - in the browser only: tokens, assistants and the bot cannot. The server
  checks everything again first (the same process, the file as it was found), refuses Rosélune's own
  and the system's own, never removes the last way in (keys only needs an account with a key; never
  blocks your own address, a private one or one that signed in), and every step but stopping a
  process can be undone from the risk. Each request, its result and who asked are in the timeline.
  Needs agent 1.3.1.
- **Fixed**: a device limit was not enforced for mieru and Snell users unless they also had Hysteria2
  on the same server - devices over it are now turned away on their own servers too.
- **Fixed**: sing-box apps before 1.14 refused a whole subscription that contained Snell (an outbound
  type sing-box 1.14 brought); Snell now goes only to sing-box apps that say they run 1.14 or later.
- The assistant can set how many users mieru, Snell and AnyTLS have room for (`users`) and mieru's
  transport (`transport: tcp` or `udp`).

## 1.3.0 - 2026-10-10

**Meridian is now Rosélune - in the Romance look, with a rose of its own.** A panel still called
Meridian takes the new name, the rose and the Romance look by itself (a look someone had picked
stays); a panel with a name of its own keeps its name, the umbrella and the look it had. Either way
the timeline says so, and Settings › Panel changes any of it. The programs, services, paths, settings
files and this repository keep the name `meridian`, so nothing changes on the servers.

**A user who uses up their data is now suspended by itself.** After the upgrade, anyone already over
their quota stops being served at once, until their data starts over. Agents need no upgrade.

- **Out of data**: once a user has used all of their quota, no server serves them - from the report
  that used it up, on every server, live (nothing restarts, nobody else is touched). They are back
  by themselves when their data starts over: at their next reset (now checked every minute, not
  every hour), or at once when you raise their quota, reset their usage or start a new period on a
  plan. A quota that never resets keeps them out until you do one of those. A pause stays yours:
  nothing resumes a paused user.
- **Strict or loose** (Settings › Panel › When a user's data runs out): **strict**, the default, cuts
  everything they have open at once, on every protocol; **loose** refuses new connections at once and
  lets what is open go on for at most 10 minutes or 5 GB more (both adjustable), whichever comes
  first - then cuts it.
- **Cut means cut, on every protocol.** A user taken off a server - out of data, paused, deleted, their
  credentials reset, their access narrowed - loses what they still had open there too, within
  seconds: their connections to VLESS, VMess, Trojan, Shadowsocks, SOCKS5 and HTTP are closed (only
  theirs, even behind an address others share - the agent knows each connection's user from Xray's
  log), Hysteria2 sessions are ended, WireGuard devices removed with the connections they had open
  through the server. The server's own connections to the sites end with them. Before, connections
  already open ran on until they ended by themselves. Needs agent 1.3 (Settings › Updates › Upgrade
  all agents); older agents only refuse new connections.
- **Traffic counted as it flows, everywhere.** Xray counted long VLESS Vision, SOCKS5 and HTTP
  downloads only when they ended (its zero-copy relay), so a quota could not stop one in time. Agent
  1.3 starts Xray so it counts everything as it flows. On a server whose Xray is already running this
  waits for a restart, shown as **restart needed** - press it when it suits you.
- Everyone sees it: a red **Out of data** in Users and on the user's page (with **Raise quota** and
  **Reset usage…** right there), the count on the Overview, the alert *Sam used all of their 100 GB -
  suspended, back on 1 Nov*, the notification, and the Telegram bot. The user's own page, their
  link's page and `/usage` in Telegram tell them when they can connect again. Their link keeps
  working, so their apps keep the profile and connect again the moment the data is back.
- **mieru and Snell**: two new protocols. Each user gets their own port and a small server
  process (mieru's server mita, from its GitHub releases; Surge's snell-server 5, from Surge's
  site, checked against pinned checksums), so usage, speed limits, device limits and cuts are exact
  per user. A protocol has room for 50 users by default (1-1000), on the ports from its port on.
  Links: mieru for the mihomo apps (Clash Verge Rev, FlClash, Mihomo Party) and Stash; Snell, as
  version 4, for Surge, Stash, the mihomo apps and sing-box. Tested end to end with mihomo and
  sing-box: connecting, counting, the quota cut, live speed limits. mieru over UDP is left out for
  users with a speed limit (it stalls under one). Needs agent 1.3 and nftables.
- **Speed limits and Hysteria2**: a Hysteria2 transfer of a user with a speed limit stalled
  completely (its apps declare no bandwidth by default, and their congestion control does not
  survive a limit that drops what goes over). A limited user's Hysteria2 links now declare 95% of
  the limit, and the server lets in only Hysteria2 apps that declare a rate within it - tested at 200
  and 300 Mbps. After a limit is lowered, an app still on the old link is turned away until it takes
  the new one, and the timeline says which user. Everything else follows a changed limit within
  seconds, downloads already running included.
- **Rosélune**: the name on every page, message, notification, guide page and help text, and the
  name a new panel starts with.
- **Romance, refined, is the default look** of the panel, the status page and users' pages: the name
  in italic serif under a frosted top bar, navigation in the serif with a fading rose underline,
  tables headed in small capitals, cushioned cards and windows over a softly blurred page, and a
  sign-in on a card of frosted paper among falling petals (none with reduced motion). Text now reads
  at 4.5:1 or more on the blush paper (the faintest, timestamps and chart labels, at 3:1), and the
  accent is the rose of the logo.
  Loading screens, the browser's bar on phones, subscription pages and the region notice follow the
  site's look too (they were always dark Ice or Paper).
- **The rose**, Rosélune's own logo: five rose petals, a blush bloom inside them and the moon at its
  heart - its petals fly in while pages load, and signing in opens the page as a rising moon. The
  umbrella stays one click away (Settings › Panel › Name and logo), and an uploaded logo works as
  before.
- **Follow the device**: a site's look can be Ice for devices set to dark and Paper for those set to
  light - what pages opened with before 1.3 (`default_tone` `auto`).
- API: a user's `status` can be `out_of_data`, and the overview counts `out_of_data`. Settings have
  `logo_mark` (`rose` | `umbrella`); `default_tone` is `romance` by default and refuses an unknown look
  with the list of looks. The MCP tool `set_branding` takes `mark`. The MCP tools and the assistant
  skills describe the rules.
- Fixed: the status page's globe stayed empty - not even the earth - while no server had a known
  location.
- Fixed: the sign-in page's title took the top bar's letter spacing in the Romance and Umbrella
  looks.
- Fixed: resetting the usage of a user whose limit on a protocol had stopped that protocol serves
  them there again at once (the servers waited for the next change before).

## 1.2.0 - 2026-10-10

**Upgrading keeps everything as it is.** Agents need no upgrade (nothing changed for them); the
panel's database gets one new table for passkeys.

- **Passkeys**: sign in to the panel with Face ID, a fingerprint, Windows Hello or a security key
  instead of the password and code - **Settings › Security › Passkeys**, then **Sign in with a
  passkey** on the sign-in page. A passkey cannot be guessed or phished, works only at the panel's
  own address, and counts as both factors (no two-factor code). Passwords keep working beside it.
  Adding and removing passkeys is notified with the other sign-in events.
- **Tighter sign-in limits**: three tries per address and five per username from new addresses
  within 15 minutes; three wrong passwords shut an address out (15 minutes, longer if it comes
  back); ten from one network - its IPv4 /24 or IPv6 /24 - within an hour keep the whole network out
  for a day, and the supervisor is told. Addresses that signed in to the account before are never
  held back by their network or slowed down at their own username, and passkeys always get in.
- The account menu's **Passkeys & password** opens Settings › Security, whose sections are numbered
  in order again (two were both 03). Signed-in browsers show which ones signed in with a passkey.

Also in the repository, outside the panel and the agents:

- **The guide as a website**: [doc.losantos.space](https://doc.losantos.space), built from these very
  documents (`site/`: `cd site && go run ./build`).
- **A public demo** (retired since) - eight servers and sixteen
  people that do not exist, a month of history and agents reporting live, on a panel visitors may
  look around in and nobody can change. `demo/` is the kit to run one.

## 1.1.0 - 2026-10-09

**Upgrading keeps everything as it is.** Nothing changed for agents: 1.0.0 agents keep working, and
upgrading them is optional.

- **Two new looks**: **Umbrella** - black glass, white type and one signal red, a laboratory's grid
  and hazard tape - and **Romance** - blush paper, rose ink, a serif voice, rounded and soft. Both
  dress the panel, the status page (its globe and charts too) and users' pages; anyone can pick
  them with the palette button.
- **The site's look**: Settings › Panel › Name and logo › **Look** sets what people see before they
  pick one themselves (`default_tone`; MCP `set_branding` takes `look`).
- The palette button's menu is called **Look**, as in Settings, and always marks the look on screen
  (it kept marking the one from when the page opened after a look was picked in Settings).

## 1.0.0 - 2026-10-09

**Upgrading keeps everything as it is**: an existing panel keeps its SQLite database (move it to
PostgreSQL whenever you like: `meridian db to-postgres`), and agents from 0.7 keep working - upgrade
them for the new features (Settings › Updates › Upgrade all agents - nobody is disconnected).
**One change of behaviour**: changes from Telegram (pausing users, deciding about health risks) now
need a listed Telegram user or your own linked Telegram account - an empty list no longer lets
everyone in the chat make changes.

### New

- **PostgreSQL**: a new panel keeps its data in PostgreSQL, installed from the distribution's
  packages and reached over its local socket without a password (`--database sqlite` keeps SQLite).
  `meridian db status`, `meridian db to-postgres URL` and `meridian db to-sqlite` move the data either
  way, with the counts checked and the old database kept. Backups are SQLite files either way and
  restore into either. Settings › Updates shows the database.
- **A server's history on the status page**: a server's details have charts of processor, memory,
  disk, disk activity, network, load, connections and temperature (where the host has sensors), from
  an hour to 30 days, as areas, lines or bars, smoothed or as measured, with the time a server did
  not report hatched; hovering one chart shows the same moment on all of them. Each viewer picks the
  charts they want; you decide which visitors get (Settings › Panel › Status page). An icon for each
  operating system, what the host runs in (KVM, Xen, OpenVZ, LXC ...) and its kernel.
- **Ping monitors** (Monitor › Ping): the servers measure the way to addresses you choose, every 10
  seconds to an hour - three ICMP echoes or three TCP connections a round. Rounds measured while a
  server cannot reach the panel arrive later, so no gap is left that the server did not have. Their
  charts are in each server's details (visitors see public monitors by name, never their address);
  `/ping` in the Telegram bot.
- **Telegram for users**: users link up to two Telegram accounts - signing in once in the bot's Mini
  App (the password goes to the panel, never through the chat) or with a code from their page - and
  ask the bot for their data left (`/usage`) and devices (`/devices`), or open their page in
  Telegram. They can unlink one a month; you can unlink any at any time (Settings › Notifications).
- **The panel in Telegram**: your own linked Telegram accounts open the panel in the Mini App and use
  the bot's commands in a private chat (allowed only from a signed-in browser). A sign-in from
  Telegram cannot change passwords, two-factor, API tokens, sessions, the console, plugins or the
  site rule. Sign-ins from Telegram are guarded like the sign-in page.
- **Shared servers**: a server can report to up to two more panels. The other panel adds it as
  shared and gives a code; with it the agent runs that panel's protocols, users, forwards and rules
  too - everything but the console, upgrades, the country rule and relaying, which stay with the
  server's own panel. Ports and networks in use are refused to the other panel.
- **Limits per protocol**: at most so much data through one protocol each cycle, for a user or in a
  plan, with alerts when one is used up - or the protocol stops serving them until the cycle starts
  over. The users' circles show what is left: full at the start of a cycle, running down.
- **Traffic in colour**: users' charts show what each protocol (or server) carried.
- **Subscription links**: a provider's subscription read on a schedule; its nodes work as exits, in
  load balancers and for users.
- **The console**: a root shell on each server, in the panel, for the supervisor only (with the
  password asked again).
- **Backups**: download, or WebDAV and S3 on a schedule (encrypted), and restore from the panel.
- **Users**: what counts toward the quota, a start date, resets every N days, speed and device limits
  enforced by the servers, preset plans.
- **Sign-in protection**: escalating shut-outs, no lockout of the owner, Cloudflare Turnstile on the
  panel's own pages, and maintenance mode.
- **Your own styles**: CSS for the panel and for the status page and users' pages.
- **Status page switches**: whether visitors and users get the overview and the events.
- **Protocols page**: search, filters, and choosing who gets each protocol in a few clicks.
- Also in 1.0 (merged earlier): agent relays and a WebSocket link to the panel, health checks and the
  Telegram bot, plugins, traffic splitting with external nodes, dynamic DNS and IPv6-only servers,
  VLESS Encryption, Hysteria2 port hopping and Trojan with REALITY.

### Security

- Changes from Telegram need an explicitly allowed account (see above).
- The health check reads only regular files, opened without blocking: an `authorized_keys` turned
  into a FIFO can no longer hang it, and a linked one is followed only to another `authorized_keys`.
- A server shared with the panel cannot be set to use or to be a relay (its agent ignored it).

### API and MCP

New endpoints: ping monitors (`/api/ping-monitors`), a server's charts (`/api/servers/{id}/series`,
and for the status page `/api/status/servers/{id}/series`), Telegram links (`/api/telegram/*`,
`/api/portal/telegram*`, the Mini App's `/api/tg/*`); `status_charts`, `telegram_user_link` and
`telegram_panel` in the settings; `database` in `GET /api/update`. MCP tools: `list_ping_monitors`,
`set_ping_monitor`, `remove_ping_monitor`, `server_charts`, `list_telegram_links`,
`unlink_telegram`; `set_status_page` takes `charts`, `set_notifications` takes `user_link`.

## 0.7.4 - 2026-10-08

**Security: upgrade the panel and the agents** (Settings › Updates › Upgrade all agents - nobody is
disconnected). Meridian is now built with Go 1.27.2 and golang.org/x/net 0.60.0, which fix twelve
published issues in Go's HTTP server and client, HTTP/2, TLS, header parsing and HTML templates
(GO-2026-6599, 6600, 6603, 6605, 6607 to 6613 and 6617). `go.mod` names the toolchain, so builds
from source use it.

- **IP addresses are off the status page by default**, and the switch now applies to everyone who
  opens it - you included (the panel always shows them). A panel that never changed the switch
  stops showing addresses when it upgrades; to show them again, turn on Settings › Panel › Status
  page › **Show IP addresses**.

## 0.7.3 - 2026-10-08

The agents have no changes in this version: upgrading them is optional.

- **Every IP address on the status page**: a server's list now also has the addresses its protocols
  give users - an address of their own, or one set for their links. Behind NAT these differ from the
  address the agent finds, which is the one the server reaches the internet from (servers behind
  the same NAT showed only that shared address). For a server behind NAT without protocols, set
  **Address clients connect to** on its page to show where it is reached.

## 0.7.2 - 2026-10-08

**After upgrading, a status page that is turned on shows every server to everyone, IP addresses
included.** To keep the addresses to yourself turn off Settings › Panel › Status page › **Show IP
addresses**; to give visitors only the sign-in, as before, turn off **Show the servers to everyone**.
The agents have no changes in this version: upgrading them is optional.

- **The status page is a probe page**: after the umbrella loads, visitors see every server on the
  live globe and in detail - where it is and its IP addresses, up or down, availability, throughput,
  load, memory, disk, connections, the system it runs, bandwidth and traffic this month and the day
  its paid period ends (the server's Renews on date). Prices, users, protocols and ports are never
  shown. **Sign in** at the top right takes users to their own page, with their own use shown on
  each server too; the supervisor signs in from the same button.
- **More detail per server**: cards show the addresses (click one to copy it), the system, load,
  memory and disk used of total, bandwidth used with what was sent, received and today and when it
  resets, how long the machine has been running, connections and "paid until"; the servers table has
  an Expires column; a server's panel adds its addresses, resources (all three load averages, swap),
  system (OS, architecture, cores, processor, memory, disk, paid until) and what its bandwidth
  counts. A paid period ending within a week, or ended, is shown to the supervisor as needing
  attention.
- API: `GET /api/status` and `/api/status/live` answer visitors while the status page shows the
  servers (`status_public`, and the addresses with `status_ips`); a wrong API token is refused, not
  treated as a visitor. New fields per server: `addrs`, `host`, `cycle`, `expires`, `bandwidth.mode`,
  and in `sys` the load averages, memory, swap and disk used and total, connections and `booted`;
  `supervisor` says whether the supervisor is signed in. MCP: `set_status_page` takes `public` and
  `show_ips`.
- **Linux only**: Meridian runs on Linux - the panel, the agent and the command-line tool. Releases
  no longer include command-line builds for macOS or Windows; to connect an AI assistant from a
  desktop, use the panel's MCP address over HTTPS (docs/mcp.md).

## 0.7.1 - 2026-10-08

Upgrade the agents too (Settings › Updates › Upgrade all agents - nobody is disconnected): several
fixes below are theirs. Apps now name servers by the name users see (Server › Status page › Name
users see) where one is set, so such entries are renamed once in users' apps.

- **What a change does to devices is said before saving**: the protocol window asks "Devices must
  refresh" for every change apps connect with - now also the port, the address, the address override
  and Hysteria2's obfuscation - and a Hysteria2 change that restarts it asks first and says so
  (it used to say nothing restarted). Changing a server's IP version asks before Hysteria2 restarts.
  Making a protocol, or the exit of a proxy pass, serve only proxy passes asks first: its users are
  cut off.
- **MCP: update_protocol and remove_protocol** change or remove a protocol in place (assistants used
  to add a second protocol to change one). update_protocol asks for confirm=true when devices must
  refresh or Hysteria2 restarts. find_sharing looks at the whole period asked for (a link shared last
  week was missed when only one device connected today).
- **WireGuard on the users' page**: each WireGuard tunnel with its file and a QR code for the
  WireGuard app, which does not take the link. The users' page names protocols as their apps do.
- **Certificates**: a self-signed certificate pasted as an own or shared certificate is refused (no
  app can check it - the Self-signed option makes one apps pin); a protocol whose certificate comes
  from a private authority, or lacks its intermediate, says on its card that apps refuse it. An
  imported self-signed certificate is kept and pinned in links. A certificate pasted into a protocol
  (or imported from certbot's files) raises an alert 14 days before it expires - nothing renews it.
  Each shared certificate shows its ID, and the renewal command comes ready for it.
- **Proxy pass through two servers**: an exit may pass on once more, so a chain can have two passes
  (entry › relay › exit, each on another server) - for example a relay nearby in front of a far exit.
  The list of exits shows where a relay leads; a protocol's card shows its whole chain; a relay can
  serve only proxy passes. Longer chains, and chains back to a server they passed, are refused - they
  used to be accepted half-way and then left traffic blocked or going out directly. Removing an exit
  protocol blocks the protocols that passed through it until they get another exit (it used to send
  their users out directly from their own servers), as removing its server does. Rotating a server's
  agent token no longer breaks its proxy passes: they switch to new credentials when the reinstalled
  agent connects.
- **Import** says who must refresh: users of a VLESS protocol with a flow other than the one
  Meridian keeps, devices of a single-user Shadowsocks 2022 server, and when a certificate read from
  files expires (Meridian does not renew it).
- Agent: inbounds from a server's own Xray configuration are no longer closed and reopened on every
  user change; a Hysteria2 protocol that Hysteria refuses to run says why (on the server page, and as
  an apply error naming the protocol) instead of restarting in a loop unnoticed; reports go on while
  a new Xray is downloaded (a slow download marked the server offline); with a country rule or IP
  blocks, the server's own outgoing connections that happened to get a kernel forward's port as
  their source port were dropped at random. Hysteria no longer checks its developers' server for
  updates (versions are the panel's to choose; this takes effect when a Hysteria2 protocol restarts).
- A protocol's own address and Hysteria2's own settings are refused on servers whose agent is older
  than 0.6 (it would leave them out without a word); the server page says what waits for the upgrade.
  A WireGuard protocol with IPv6 on stays editable when its server no longer routes IPv6.
- Status page and users' page: when the panel cannot be reached (it restarts), the page says so and
  tries again by itself instead of showing the sign-in; "Signed out" only when signing out worked;
  a wrong two-factor code keeps the code step; users allowed in from abroad are no longer told the
  site is not available in their region; daily bars show their values on a tap; the dashboard fits
  from 1280 px.
- Panel: Escape closes only the confirmation, not the window under it; "Another site" keeps the
  camouflage's forward address; Manage certificates opens in a new tab and the protocol window keeps
  its draft; form fields are tied to their labels for screen readers; the Access page counts the
  exceptions before warning about a lock-out; the API reference states who may call /mcp and the
  protocol check; ports.sh opens SOCKS5 UDP and the port Let's Encrypt checks. Docs keep private
  keys and tokens off command lines.

## 0.7.0 - 2026-10-08

Upgrade the agents too (Settings › Updates › Upgrade all agents - nobody is disconnected): the
security fixes below are theirs. After the agent upgrade, servers with Hysteria2 protocols show
"Waiting for a restart" once, for its stricter blocks: click Restart now when convenient.

- **The panel updates itself.** Settings › Updates shows the newest release and installs it with one
  click: the panel downloads it, checks that it carries Meridian's release signature (a key built
  into the panel; a release without it is never installed) and its checksum, backs up its database,
  and a small updater service installs it - checking all of it again - with the release's own
  install-panel.sh. If the new version does not stay up, the previous one is put back by itself.
  Proxies keep running; the panel restarts once. **Install new releases by themselves** does the same
  at night (03:00-05:00 panel time). Run install-panel.sh --upgrade once from this release to set up
  the updater. New MCP tools: check_updates, update_panel.
- **Upgrade all agents** at once (Settings › Updates, or the button on Servers when some are older);
  offline servers upgrade as soon as they connect. Agents restart themselves; nobody is disconnected.
  MCP: upgrade_all_agents.
- **Usage by protocol**: each user's page shows their usage on every protocol - this cycle and all
  time, exact as each server counted it - and users see the same on their own page. Usage so far is
  filled in from the daily records. Also in the API (/api/users/{id} usage) and MCP (get_user).
- **The status page on its own domain** is a choice of its own (Settings › Status page › Its own
  domain): visitors see the sign-in, users their own page and links, and you see every server on
  the live globe when you sign in there. The panel and its API still never open on that domain.
- **Hysteria and realm keep their version** until you upgrade them (server page › More actions ›
  Upgrade Hysteria / Upgrade realm): a new version in Settings used to reach running servers at
  once, and a download that failed held back every other change on them. Now a failed download
  holds back only that core.

- **Security: users can no longer reach the server itself through a proxy.** The block of private
  addresses only matched addresses typed as numbers, so a user who asked for `localhost` (or any
  name that resolves to the server, a private network or the cloud's metadata address) reached them -
  including Xray's API, which runs without a password on loopback. The agent now marks every
  connection Xray makes for users, and the kernel refuses those that lead to this host or to a
  private, link-local or metadata address, whatever name was asked for. Hysteria2 always keeps its
  blocks first, even when a protocol's own settings bring an `acl` (an `acl.file` is refused), and
  also refuses `0.0.0.0` and `::`, which Linux treats as this host. WireGuard devices reach the
  internet only: not private networks, the metadata address, each other, or the server's own
  services (DNS aside). Without nftables, Xray resolves names before its routing rules instead.
  No inbound, fallback, REALITY site or Hysteria2 masquerade may send strangers to the agent's own
  ports.
- **Changes that need a restart wait for one - Hysteria2 too.** An upgraded agent that writes a
  Hysteria2 protocol's configuration differently no longer restarts it: the server page shows what
  waits, and **Restart now** restarts exactly that (Xray only when its own settings wait).
- **`meridian restore`**: restoring a backup by copying it over the database could be undone - or the
  database damaged - by the old write-ahead log, which SQLite lays over the copy on the next start.
  `meridian restore FILE` refuses while the panel runs, checks the backup, removes what must not
  survive and keeps the replaced database. The panel also closes its database cleanly when it stops,
  and two panels can no longer run on the same data directory.
- **Removing a server or protocol takes it out of users' access.** Before, its id stayed behind: such
  users could not be edited any more ("there is no protocol 12"), a user left with nothing could only
  be given everything, and - since ids were handed out again - the next new protocol went to whoever
  had the removed one. Ids are now never reused; a user whose every server and protocol was removed
  has no access (the timeline says so) instead of everything; editing a user leaves their access as
  it is unless it is changed. In MCP, `update_user` with two empty lists is refused - `everything:
  true` says "every server".
- **Timed IP blocks end on time.** "For 1 day" stayed in force until something else changed the
  servers; expired blocks are lifted within seconds and no longer listed or counted.
- **Changing the time zone no longer resets this month's usage** of every user and server.
  Next-reset dates for reset days 29-31 match the day the reset really happens, and "today" /
  "tomorrow" are counted by calendar day in the panel's time zone (the day before a reset said
  "today").
- **WireGuard and forward traffic is counted once across agent restarts and upgrades.** A restarted
  agent counted again everything the kernel still held (weeks of WireGuard traffic, forwards, the
  country rule's refusals) and read the access logs again from the start. Where counting stood is now
  saved with the data, before each report goes out.
- **Live routing changes keep balancers**: with balancers in the server's configuration code, any
  change to the rules wiped them and left Xray with a partial rule list (and the error vanished a
  minute later). Rules now go with the running balancers; a rule for a new balancer waits for the
  restart; a change that could not be applied is retried and keeps being reported.
- VLESS protocols without Vision (WebSocket, gRPC, XHTTP, HTTPUpgrade, CDN) could not be saved any
  more: the form turned Vision on for every VLESS protocol it opened. A protocol keeps the flow it has;
  a change that leaves no room for Vision takes it away.
- The copy button in "What the server runs for it" saved the protocol and closed the window.
- "Reset credentials" now also retires the credentials a user kept from an import, which kept working.
- Stash: WireGuard got mihomo's key names, so the pre-shared key was dropped and the tunnel never
  connected. Loon: WireGuard on an IPv6 address was written without brackets.
- With the status page on its own domain, users who sign in there get links that work there (they
  answered 404), and `status.example.com.` (with a trailing dot) no longer opens the panel.
- **Notifications** (Settings › Notifications): what needs you reaches you outside the panel - a
  Telegram chat and/or an HTTPS webhook (Slack, Discord and Mattermost work as they are). Choose the
  groups: servers (offline and back, a machine that restarted, a refused configuration, a crashed
  core), users (data used up, access ended or ending within 3 days, too many devices), certificates
  (shared ones expiring within 14 days), and optionally sign-ins and security changes. "Find chats"
  picks the Telegram chat for you; "Send a test message" checks each channel. Events go out in order,
  never twice, and never from before notifications were on; nothing is ever paused by them. The
  timeline now also records used-up quotas, ended and ending access, and expiring certificates. New
  MCP tools: get_notifications, set_notifications, test_notifications.
- **A protocol bound to an address the server does not have no longer takes Xray down**: after a
  reboot (or when an address was removed), Xray refused to start at all and every protocol on the
  server stayed down. The agent now leaves out only that protocol, says so on the server's page (by
  name), and adds it back by itself, live, as soon as the address returns. Agents report a change of
  addresses at once instead of within 10 minutes.
- **Proxy pass never leaks to the entry's own address**: while an exit is turned off (or its server
  was removed) the entry blocks its traffic instead of quietly leaving from the entry server - and its
  card says why. Every change to an exit (turned on or off, its port, address or address override)
  now reaches the protocols that pass through it at once; before, only changes to its settings did.
  Turning off or removing an exit names the protocols that pass through it.
- A server that rebooted is reported as rebooted, not as "agent restarted (traffic was not affected)".
- A shared certificate that apps will refuse (self-signed, a private CA, or a missing intermediate)
  is flagged on its card: links never pin shared certificates.
- Monitor and users' pages name protocols as their cards do ("REALITY", "VLESS gRPC TLS" or their own
  name) instead of "VLESS"; "1 IP on 1 user" instead of "1 IPs on 1 users"; a subscription page says
  "2 servers, 34 ways to connect" instead of "34 servers available".
- Phone width: the server page's section buttons and a certificate's fingerprint no longer push the
  page wider than the screen.
- A reused two-factor code is explained ("already used - wait for the next one") instead of being
  called wrong.

- **Advanced settings have their own place**: a protocol's window shows its form on the left and its
  advanced settings (Xray JSON or Hysteria2 YAML) on the right, switched on and off there. They take
  precedence: while they are on, the form's settings are locked and greyed out (port, name, address
  and proxy pass stay editable); turning them off removes them when you save. "What the server runs
  for it" shows the protocol's saved configuration under the editor.
- Saving a protocol without touching how apps connect asked "Devices must refresh" anyway (an unset
  CDN option counted as a change); it now asks only when something changed.

- Ports: editing a running realm forward (or giving a protocol its own address, or turning on SOCKS5
  UDP) failed with "port in use by another program" - the program was the forward or protocol itself.
- Switching a TLS protocol to REALITY kept its TLS domain as the camouflage (often this server's
  own, so REALITY handed every stranger to itself); a well-known site is used now, and the server
  tries the usual ones.
- Importing: users matched by name who could only use other servers get the imported protocol (their
  devices were cut off after a takeover); two new users whose names make the same sign-in name both
  import (the import failed); REALITY with eight short ids (3x-ui's default) imports; an inbound that
  listened only on loopback (behind nginx) is no longer opened to the internet.
- Throughput charts: the status page's total showed one server at a time, and the overview counted a
  server once per report (about three times the real throughput).
- Proxy pass: a server's first contact, a new address, and an exit's automatic camouflage switch now
  reach the protocols that pass through it, and country rules let every address of the panel's
  servers in (a protocol's own address included).
- Surge and sing-box profiles with no protocol the app can use refuse traffic instead of sending
  everything out directly. Hysteria2 speed limits reach apps the right way round. Expiry dates on
  the link's page and in Shadowrocket follow the panel's time zone. Loon has its one-tap import on
  the users' page.
- Security: the agent's install command passes the server's token in the environment, never on a
  command line other users can read; two-factor sign-in cannot be replaced without turning it off
  (which asks for the password); the core mirror fetches only versions the panel uses (anyone may
  ask it); port forwards may not lead to this server or the cloud's metadata, also through a name
  (refused when saved, and checked again by the agent on every pass); MCP calls that restart
  Hysteria2 need confirm=true; get_server no longer hands configuration code to assistants.
- A country rule stays on its servers when the panel restarts before its country database is back
  (it was taken off until something else changed them).
- A shared certificate replaced with the same certificate and its intermediate added now reaches the
  servers. An agent too old for its panel no longer asks for the state in a tight loop. Read-only API
  tokens can check protocols (check_protocol). Addresses of containers, VPNs and tunnels are not
  offered as a protocol's own address.
- Small things: cancelling "Turn off?" no longer says it was turned off; a WireGuard protocol's IPv6
  box can be unticked when the server no longer uses IPv6; a REALITY protocol with its own site
  opens showing it; an empty username keeps a user's sign-in (or makes one from the name) instead of
  removing it; quotas below a GB are kept as they are; Add forward starts with realm on servers
  without nftables; the API example and the user actions in the API reference are right.

## 0.6.2 - 2026-10-07

Panel only: agents stay as they are.

- **WireGuard in Loon**: Loon was sent WireGuard as a `wireguard://` share link, which it does not
  read, so the tunnel never showed up. Loon now gets every protocol in its own proxy format (as its
  manual and Sub-Store write it): WireGuard appears, self-signed certificates are pinned
  (`tls-cert-sha256`), and gRPC, HTTPUpgrade and XHTTP - which Loon's format does not have - are
  listed as not working in Loon instead of being sent. Loon has a one-tap import button now.
- **Shadowsocks 2022 in Surge and Quantumult X**: their lines turned the `=` at the end of the keys
  into `-`, so those protocols could not connect; WebSocket paths with `=` (such as `?ed=2048`) were
  changed the same way. Values now go in as they are; one with a comma, a double quote or a line
  break - which these formats cannot carry - leaves that protocol out with the reason.
- **A protocol that does not work cannot be saved**: the Save button only looked faded (and still
  lit up under the mouse), so "This combination does not work" seemed to be ignored. It is now grey,
  says "Does not work yet - see why", and a click points at the warning instead of doing nothing.
- **The check matches saving**: when editing, the check now knows the stored protocol - leaving the
  key empty to keep the current one no longer shows a false warning (which blocked saving), and the
  server's IP version and shared certificates count when adding. Switching a self-signed protocol to
  "My own certificate" no longer pre-fills (or keeps) the self-signed certificate and key: an
  unpinned self-signed certificate would have failed in every app. The certificate choices wrap
  instead of running out of the form. Assistants can check a change with `check_protocol
  {protocol_id, ...}`.

## 0.6.1 - 2026-10-07

Panel only: agents stay as they are - 0.5 and 0.6 agents both take everything here.

- **Advanced Xray settings for each protocol** (a protocol's *Port, name and more*): JSON, comments
  allowed, merged into that protocol alone - fields of its inbound such as `sniffing`,
  `streamSettings.sockopt` or `fallbacks`, outbounds of your own, and routing rules for its traffic
  only (private addresses stay blocked). Its tag, port and users stay the panel's. Only the syntax is
  checked: what Xray refuses shows on the server's page and the running configuration stays as it
  was. Protocols with their own settings say so on their cards; assistants set them with the new
  `set_protocol_code` MCP tool.
- A protocol's app list put the reason an app cannot use it on top of the app's name; it now sits
  under it.

## 0.6.0 - 2026-10-07

Upgrade agents for the new server-side parts (server page › More actions › Upgrade agent - nobody is
disconnected): own addresses for protocols, IPv6 through WireGuard and shared certificates need
agent 0.6. 0.5 agents keep working with this panel for everything else.

- **What each user gets, per protocol**: a user's access is everything, or any mix of whole servers
  (with protocols added to them later) and single protocols. Their links and the servers carry
  exactly that.
- **One address per protocol**: on a server with several IP addresses each protocol can have its
  own - it listens there, its traffic leaves from there, and links use it, so several protocols can
  each have port 443 on their own address. The agent lists the server's addresses.
- **IPv4 or IPv6 only**: a server's IP version decides how its protocols reach sites, which address
  links use and whether WireGuard routes IPv6. A server whose kernel has IPv6 off is used as IPv4
  only by itself, so applying a configuration never fails over IPv6. Xray takes a change live;
  Hysteria2 protocols restart once.
- **WireGuard carries IPv4 unless asked to carry IPv6**: tunnels used to hand devices an IPv6
  address and route `::/0` that the server never forwarded, so devices' IPv6 went nowhere. Now
  tunnels are IPv4 only by default (devices keep their own IPv6), and **IPv6 through the tunnel**
  really routes it (the agent turns on IPv6 forwarding - keeping routes learnt from router
  advertisements - and NATs it). Every app format follows the tunnel's routes.
- **Shared certificates** (Settings › Certificates): keep a certificate once, use it in protocols on
  any server, replace it once - in the panel or with one API call from a renewal hook - and every
  server gets it: Xray loads it within ten minutes without disconnecting anyone, Hysteria2 restarts
  once. Each server reports what it holds and what each TLS port serves, so the list shows where
  the new one is live. A replacement that drops a domain in use is refused.
- **Configuration as code**: a server's Xray configuration can take your own JSON (comments
  allowed) on top of what the panel generates - outbounds, routing rules (first), changes to a
  protocol by its tag, your own inbounds, dns and more - and a Hysteria2 protocol its own YAML. Only
  the syntax is checked; the cores decide the rest, and a refusal leaves the running configuration
  as it was. "What the server gets" shows the merged result.
- **Proxy pass exits for passes only**: an exit can stop taking direct connections - it leaves users'
  links and accepts only the pass. The entry's proxy pass setting offers it right there.
- **Names in links**: a protocol with a name is listed in apps under that name alone (no server
  prefix). Repeated names are numbered: apps such as Clash refused a list with two equal names.
- WireGuard links fetched while the server was being prepared could give a user keys the server
  never got; keys and addresses are now chosen in one step.

## 0.5.0 - 2026-10-07

The agent contract is unchanged: 0.4 agents keep working with this panel. Upgrade an agent when
convenient (server page › More actions › Upgrade agent - nobody is disconnected); Alpine servers
and servers whose provider decides the ports install the new one anyway.

- **The status page's globe keeps its room**: with a dozen servers the list under it squeezed the
  globe to a sliver on wide screens. Long lists now fold - the servers, resources, bandwidth and
  events show what fits the screen (the first few on phones and tablets) and "Show all" opens the
  rest - so the dashboard is one screen again. The throughput chart has a sensible height and the
  events moved under it, instead of one tall, mostly empty chart on the right. Servers close
  together share one pin on the globe, and DB-IP's district names are left out of places ("Los
  Angeles", not "Los Angeles (Central-Alameda)").
- **Alpine Linux**: the agent runs on Alpine (OpenRC) as well as on every systemd distribution. The
  install command works with busybox's `wget` and plain `sh`; the agent, Xray, Hysteria2 and each
  realm forward run as OpenRC services (`rc-status` lists them), realm as `nobody`. Upgrading the
  agent still disconnects nobody. On Alpine the proxies work as the system comes; WireGuard, kernel
  port forwards, country rules and IP blocks also need `apk add nftables iproute2` - until then the
  server's page says what does not apply, those are refused with that command, and forwards use
  realm. Installing nftables later is noticed within seconds.
- **Servers whose provider decides the ports** (NAT servers, LXC and Incus containers): **Ports
  from the provider** on the server (when adding it, or in its Edit dialog; `public_ports` in the
  API and MCP) takes the ports exactly as the provider lists them - `20000-20019`, or
  `40001-40010:10001-10010` when the provider's numbers differ from the server's, with `/tcp` or
  `/udp` where only one is forwarded. New protocols and forwards get one of those ports (a usual
  public number first), other ports are refused with the list, and links and proxy passes carry the
  number devices connect to. Let's Encrypt certificates work where the provider forwards port 80,
  to any port. Changing the list restarts nothing; protocols left outside it are listed on the
  server's page.
- **An IP set by hand is where the server is**: typing an IP as a server's address looks it up in
  DB-IP right away (and on later reports), so the map and the status page show where devices
  actually connect; the server's page says which address its place comes from. A location set by
  hand still wins; a domain leaves the place to the IP the agent reports.
- Proxy passes follow their exit server when its address, IP or ports change.
- Activity shows a camouflage-site check you started in words instead of its raw data (automatic
  checks already had their own line), and a form's error scrolls into view when it appears above
  the button you pressed.

## 0.4.3 - 2026-10-07

- The agent's firewall rules load on every nftables version: nft before 1.1 (Ubuntu 24.04, Debian 12)
  refused how the agent wrote its address and port sets, so those servers reported "could not apply
  its configuration" (nothing was changed on them - nft applies all or nothing). Upgrade the agent
  on such servers (server page › More actions › Upgrade agent - nobody is disconnected).

## 0.4.2 - 2026-10-07

- **Agent ports are a setting** (Settings › Panel › Cores › Agent ports; `agent_port` in the API):
  new agents put the Xray API on that port and Hysteria2's auth hook on the next, both on 127.0.0.1
  only. The default moves from 62789 - the port x-ui and 3x-ui use for their own Xray API - to
  50000, so Meridian runs beside them. The installer takes the first free pair from there; agents
  already installed keep their ports (moving them would restart Xray and Hysteria2), and each
  server's page shows its own.

## 0.4.1 - 2026-10-07

- The status page's header is simpler: the brand block in its middle (logo, name, "Service status"
  and its outline) is gone - the clock and the page links sit on the left, the buttons on the right.
  The sign-in page still shows your logo and name.

## 0.4.0 - 2026-10-07

One supervisor, users with their own page, a status page, country rules and every Xray protocol.
The agent contract is now version 4: upgrade each server's agent after upgrading the panel (server
page › More actions › Upgrade agent - nobody is disconnected).

- **Accounts**: one supervisor runs the panel; the people who connect are **users**. Each user has a
  subscription link and, optionally, a username and password for their own page (`/me`) with their
  usage per server and per day, the devices connected now, their link with QR code and one-tap
  import, and a password change. Users can be created in batches with generated passwords (shown
  once). Earlier admin accounts are folded into the supervisor's on upgrade.
- **Protocols**: VLESS, VMess, Trojan, Shadowsocks (2022 and classic ciphers), SOCKS5 and HTTP on
  Xray over raw, WebSocket, gRPC, HTTPUpgrade or XHTTP, with REALITY, TLS or none, Vision flow and
  CDN mode; Hysteria2; WireGuard. Only combinations that work can be saved, and each shows which
  apps can use it - computed from the same code that writes the configs. TLS certificates can be
  self-signed and pinned, obtained from Let's Encrypt by the agent, or pasted. REALITY can front your
  own website on the server.
- **Import**: the agent finds Xray, V2Ray, x-ui, 3x-ui, sing-box and Hysteria2 already on a server;
  their protocols are imported with the same keys, and users keep their IDs and passwords. **Take
  over** stops the old service and serves the same ports.
- **Status page** (the former stand-alone status site, merged in): the site's front page, at
  `/status`, on its own domain, or only at `/me`. Visitors see a sign-in form; users see their own
  page (data left, devices, link, usage per server); the supervisor sees every server on a live
  globe with availability per day, throughput, load, monthly bandwidth and outages. Server
  locations can be set by hand where IP databases are wrong; the panel can be drawn on the globe.
- **No insecure links**: self-signed certificates are pinned in the formats that can pin them and left
  out of the others; nothing ever turns certificate checks off. (Xray 26 also refuses
  `allowInsecure`, which share links used for VMess before.)
- **Country rules**: block countries (or allow only some) on every server, enforced by nftables in
  both directions so open connections stop at once; per-server rules; and a rule for who may open
  the panel, the users' pages, the status page and links. `meridian reset-site-access` recovers from
  a lockout.
- **Add server** is now a guide that follows the agent live and lists what to check if it does not
  connect. New **Protocols** and **Access** pages.
- **Your name, logo and animation** (Settings › Panel › Name and logo): upload your own logo - SVG,
  PNG, JPEG or WebP - and choose how it moves while pages load and when someone signs in (Assemble,
  Rise, Pulse, Spin or None). It replaces the umbrella everywhere: top bar, sign-in and loading
  screens, the status page, subscription pages and the browser tab. Uploaded SVGs are rebuilt from
  drawing elements only and served sandboxed, so a logo can never run code.
- **Made for AI agents too**: `AGENTS.md` and the `meridian-deploy` skill walk Codex, Claude Code and
  other agents through installing, configuring, upgrading and backing up a panel step by step,
  through supported interfaces only. `meridian token` creates an API token on the panel's host
  (no browser needed).
- The installer checks first that the domain points at the server and the ports are free, and a
  re-run with new settings applies them. The supervisor's first password is no longer written to
  the service log - only to the note the installer shows.
- MCP: 42 tools, including users' passwords, imports, country rules, the status page and branding.
- A new logo - an umbrella seen from above - that assembles panel by panel while pages load and,
  after signing in, opens: the page spreads out of it. Sign-in forms sit on the page (no pop-ups).
- **Globe**: the dots are spread evenly at a spacing that suits the globe's size on screen (no
  more grain on the small globe), coastlines are drawn exactly (Natural Earth 1:50m), every server
  city has an exact pin - dashed while its place comes only from the IP database - with a label
  joined to it by a leader line, and links to the panel fade out at the horizon. Servers in the same
  city share one pin; moving a server or setting its place by hand updates the globe at once.
- **Devices** are counted the way the IP limit counts them - one per address - everywhere: a phone
  on two protocols or two servers is one device on the user's page (listing each server and
  protocol it uses), in the overview and in country counts. IPv4 addresses that arrive in IPv6 form
  (`::ffff:1.2.3.4`) are the same device.
- **Server locations**: a server whose address changes never keeps the old address's coordinates;
  IPv6-only servers are located by their IPv6 address; a server first seen before the location
  database finished downloading is located as soon as it is there; without the city database the
  country still shows.
- Connection logs and destinations now also cover imported SOCKS5 and HTTP users (they were
  dropped), and are attributed to the protocol the connection really came in on.
- The agent finds its public address behind NAT by asking DB-IP or Cloudflare over HTTPS only (an
  answer ends up in users' links); Surge configs test connectivity over HTTPS.
- The agent no longer reports Xray's deprecation warnings as failed changes, and finds proxy
  programs under renamed binaries (`xray-linux-amd64`, `Xray`, ...) when scanning; it forgets
  Hysteria2 devices unseen for a week (memory stays bounded).
- English only throughout.

## 0.3.0 - 2026-10-06

First complete version.

- Web UI: overview, servers (protocols, proxy pass, forwards, actions), subscriptions (sharing page,
  QR codes, import buttons, IPs, destinations, traffic, config preview), monitor (online now, IP
  history, destinations, events, blocked IPs), accounts, settings. Five colour tones, phone layout.
- API tokens (read-only or full access, with expiry) and a generated OpenAPI 3.1 reference.
- MCP server at `/mcp` (30 tools; disruptive ones need `confirm=true`) and a stdio bridge
  (`meridian mcp`). Claude skills for operating a panel and for developing Meridian.
- Automatic HTTPS (`--domain`), panel installer with a hardened systemd unit, `meridian backup`.
- Security: replies on the agent channel are bound to each request (contract version 3); installer,
  agent upgrades and core downloads are checksum-pinned through the signed channel; loopback control
  ports reachable by root only; TOTP replay protection; session list and sign-out-others; strict
  validation of names, addresses, camouflage targets and forward targets; escaping in every
  subscription format.
- Hysteria2: resuming a subscription reconnects instantly (online-only kicks).
