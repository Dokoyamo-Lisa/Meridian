# Rosélune - working on this repository

Rosélune (called Meridian until 1.3) is a Go panel + Go agent + Preact UI for running proxy/VPN
servers (Xray: VLESS, VMess, Trojan, Shadowsocks, SOCKS5, HTTP over every transport with REALITY/TLS;
Hysteria2; WireGuard; mieru; Snell; AnyTLS; nftables/realm forwards). The product name in everything people
read is Rosélune; what machines and scripts know keeps `meridian`: the binaries, systemd units and
their descriptions, paths, `MERIDIAN_*` variables, the Go module, the repository, release assets, the
`X-Meridian` header, the plugin APIs (`window.Meridian`) and User-Agent strings.

One supervisor signs in to the panel; users get links and their own page (`/me`); a public status
page and country rules are built in. Read `docs/architecture.md` first; the `meridian-dev` skill has
step-by-step procedures.

## Product rules (do not break these)

- **Nothing pauses on its own.** Expiry and IP limits raise alerts; only a person pauses or resumes.
  The one exception, by the owner's decision: a user who uses up their quota is out of data - no
  server serves them until it starts over (next reset, higher quota, reset usage), then they are back
  by themselves (`outofdata.go`). Likewise users' port forwarding: an authorization's end date or
  used-up data stops its rules, and they run again by themselves once it is back (`fwdgrants.go`).
  Servers and protocols never stop on their own.
- **No needless restarts.** Apply changes through live APIs (Xray HandlerService, Hysteria HTTP auth,
  wgctrl, atomic nftables). Anything that would restart a core becomes "pending restart" and waits
  for an explicit click (one server's, or **Restart everything**). Agent restarts and upgrades must
  never touch traffic.
  The one exception, by the owner's decision: the proxy software follows its GitHub releases (`corefollow.go`,
  `coreupgrades.go`; on for new panels, a switch in Settings › Updates) - looked for once a day, installed between
  03:00 and 05:00 panel time, one server at a time, one restart per program. Finished releases only, with their
  checksums; a version that does not stay up goes back (`agent/cores/switch.go`) and is not tried anywhere else.
- **Panel and servers talk as little as possible**: what has not changed is not sent again, what needs a look now
  is asked for by a click (`checknow.go`), and nothing polls faster than somebody watches.
- **Protective steps only on a person's click.** A health finding may offer a fix (`proto.Fix`:
  stop a process, remove a key, lock an account ...); it runs only from `POST /api/risks/{id}/protect`,
  a browser session after a confirmation - never by itself, never from a token, MCP or the bot. The
  agent (`internal/agent/protect`) checks the target again, refuses Rosélune's own and the system's
  own, never locks the supervisor out, and keeps what undoing needs on the server.
  The one exception, by the owner's decision: a server added to the panel starts with the parts
  of the security mode the supervisor chose for new servers (Security › Protection, `newGuard`;
  `ssh_ban`, `keys_only`, `harden` and `updates` unless they changed it - `stop_miners`, which ends a
  program, is never on by itself); turned off on a server, they stay off there.
  The one-click setup (`tune.go`, `internal/agent/tune`) and the turtle shell (`shell.go`) follow the same rule: a browser and
  a confirmation. They never lock the supervisor out: SSH's old port closes only once the new one was seen from outside or
  the supervisor says so, and a shell starts on trial with a server left outside.
- **English is the source language** for UI text, messages, subscription group names and docs.
  The UI also supports Simplified and Traditional Chinese through `web/src/i18n.ts` and its
  catalogs; keep both catalogs and their placeholders in sync. API errors and agent reports stay
  in English. Plain words, no jargon in user-facing text; error messages say what to do.
- **Disruptive actions ask first**: UI confirms with what will happen; MCP tools need `confirm=true`.
- **Users' own servers (mieru, Snell, AnyTLS) run as `meridian-solo`**, an account without rights that
  nftables keeps from the host and private networks (`solo_out`) - like Xray's outbounds (`DirectMark`).
- **Security bar is "zero known vulnerabilities"**: validate input where it enters (panel) and again
  where it is used (agent: nft, paths, systemd); never log secrets; every route checks ownership
  (`ownServer`/`ownSub`/`ownNode`); user sessions reach only `/api/portal/*`; the dashboard data
  (`/api/status`) is public only while the status page shows the servers to everyone, has IP
  addresses only while the page shows those (off by default; then for nobody, the supervisor
  included) and never contains users, ports, protocols, keys or prices; a server's network profile
  (`netprofile.go`) holds and serves only the masked address and never sends the address out; the
  change log (`audit.go`) records every write with secret-named values redacted - name new secret
  fields so `secretName` catches them (password, token, key, secret ...); no
  subscription format ever turns certificate checks off; keep `make check` clean.
- **The block page only redirects** (`blockpage.go`, `internal/agent/blockpage`): off by default and
  turned on with a confirmation; the agent's service answers blocked sites' web pages with a redirect
  and nothing else - it never connects anywhere, passes nothing of the request on and keeps none of
  it; it reads only the visitor's address (Xray's PROXY line) to ask Xray, for that visit alone,
  which user has a connection open from it, and names a user only when exactly one does, only for the panel's
  own page, in a link signed per server and good for ten minutes (`proto.BlockWho`) - the page then
  shows that user their own name and figures and nothing about anyone else; its certificate names no site; its outbounds reach only its loopback ports (`nft.BlockPageMark`) and
  stay blackholes wherever the agent has not set them up.
- **Only working protocol combinations**: `xraySettings.check` refuses anything that would not work
  on the server or in the listed apps, and app support is computed by the subscription renderers.
- **External services: reputable providers over HTTPS only** (GitHub, Let's Encrypt, DB-IP, IP2Location,
  Cloudflare). Never Chinese services, mirrors or CDNs, and never plain-HTTP endpoints.

## Commands

```bash
make                 # UI + panel + agents
make test            # go test -race ./... + UI typecheck + UI tests (web/test, node --test)
make test-pg         # the database and panel tests on PostgreSQL (MERIDIAN_TEST_PG names a server)
make check           # test + test-pg + vet, staticcheck, govulncheck (Go + Linux), npm audit
make docs            # regenerate docs/openapi.json after API changes
make release         # dist/release tarballs + Linux CLI builds + SHA256SUMS(.sig - needs the release key)
```

UI only: `cd web && npm run dev` (proxies /api to 127.0.0.1:18080).

## Conventions

- Handlers: `func (p *Panel) apiX(w, r, a *Account) error`, registered in `routes.go` through
  `authed` / `sessionOnly` (browser only: passwords, tokens, the site rule); users' handlers are
  `func (p *Panel) apiPortalX(w, r, s *Sub) error` through `portal`. Every new route must be added
  to `apiOps` in `apidoc.go` (a test fails otherwise) with request/response types that carry
  `doc:"..."` tags.
- Load objects with `ownServer` / `ownSub` / `ownNode`. In code a user is a `Sub` (table `subs`);
  in the API, UI and docs it is a "user".
- Protocols: `internal/panel/protocols.go` (settings, `check`, rendering for Xray, credentials);
  `protocols_test.go` proves every accepted combination renders and works in at least one app.
- Clean names with `cleanName`, notes with `cleanNote`, hosts with `normHost`; see `validate.go`.
- The panel <-> agent contract is `internal/proto`. Any incompatible change bumps `proto.Version`.
- Agent code must build and vet with `GOOS=linux`. Rosélune supports Linux only (panel, agent, CLI); the
  code compiles on macOS solely so the panel can run on a development Mac - never ship or document other
  systems.
- **PostgreSQL is the main database**: new panels use it, and SQLite stays for older ones. SQL is written once, for SQLite,
  and translated (`internal/db/pg.go`), so anything that touches SQL counts as tested only after `make test-pg`.
- Tests: `internal/panel/api_test.go` has an httptest harness (`newHarness`, `browser()`, `bearer()`).
- Generated files: `docs/openapi.json` (`make docs`), `web/dist` (`make web`). Do not edit them.
- The UI has two pages: the panel (`web/index.html`, `web/src/main.tsx`) and the status page / users'
  page (`web/status/index.html`, `web/src/status/`, plain DOM, and `web/public/status/globe.js`).
- The logo is the operator's (`internal/panel/brand.go`, `web/src/mark.ts`): a built-in mark - the
  rose (the default) or the umbrella, drawn from the same pieces in `brandmarks.go` and `mark.ts`
  (`TestBuiltinMarksMatchWeb`) - or an upload. Draw it with `LogoMark` (panel) or `markEl` (status
  page) and animate it with `animClass` / `openInto` - never hard-code a mark. Loading screens keep
  their mark between `<!--logo-->` markers (the panel swaps it).
- Looks: Romance is the default (`siteTones[0]`); `default_tone` "auto" follows the device (Ice or
  Paper). A panel's settings from before 1.3 are moved once by `adoptIdentity` (identity.go).
- License: PolyForm Noncommercial 1.0.0 from 1.7.5 on (`LICENSE`, `COMMERCIAL.md`), AGPL-3.0 up to 1.7.4. Take no
  outside contribution without its author's written agreement to both this license and commercial ones, and no copyleft
  code. Libraries' licenses go into a release's `THIRD-PARTY.txt` (`deploy/third-party.sh`).
- Deployment is documented for AI agents in `skills/meridian-deploy/` (and `AGENTS.md`): when the
  installer, CLI or API change, update that skill and its scripts too.

## Local end-to-end testing

`test/e2e/README.md`: a Lima VM runs the agent; the panel runs on the Mac; a network namespace in the
VM runs sing-box clients for every protocol. Never point tests at production servers.
