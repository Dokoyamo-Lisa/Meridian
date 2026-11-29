package panel

import (
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// The apps and scripts that report a port-policy entry's address (policy.go). Each follows its app's
// own developer documentation (the references are in docs/port-policy.md and in Docs below): it runs
// when the network changes, on a schedule and on demand where the app documents those, reaches the
// panel DIRECT (a rule for the panel's host, and the app's own way to send one request directly), and
// takes the entry's credential from the app's own settings - none of these files carries one.

// policyClient is one app's way to report.
type policyClient struct {
	ID         string   `json:"id" doc:"loon, surge, stash, egern, quantumult-x, shadowrocket, mihomo, shell, powershell"`
	Name       string   `json:"name"`
	File       string   `json:"file" doc:"The file to add (empty: none - see steps)"`
	Install    string   `json:"install" doc:"A link that opens the app to add it (empty: add the file by hand)"`
	Credential string   `json:"credential" doc:"Where the credential goes"`
	Triggers   []string `json:"triggers" doc:"When it reports"`
	Steps      []string `json:"steps" doc:"What to do"`
	Minimum    string   `json:"minimum" doc:"The oldest version the app's documentation says the features need"`
	Tested     string   `json:"tested" doc:"The versions it was tested with"`
	Docs       []string `json:"docs" doc:"The app's developer documentation this follows"`
}

const notTested = "Not tested on a device yet - built from the app's documentation"

// policyClientBase is the panel's address for the apps: its public URL, over HTTPS.
func (p *Panel) policyClientBase(r *http.Request) (string, string, bool) {
	base := strings.TrimRight(p.baseURL(r), "/")
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return base, "", false
	}
	return base, u.Hostname(), true
}

// directRule is the panel's host as a DIRECT rule in the Surge / Loon / Clash way.
func directRule(host string) string {
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Is6() {
			return "IP-CIDR6," + a.String() + "/128,DIRECT,no-resolve"
		}
		return "IP-CIDR," + a.String() + "/32,DIRECT,no-resolve"
	}
	return "DOMAIN," + host + ",DIRECT"
}

func (p *Panel) policyClients(r *http.Request) []policyClient {
	base, host, ok := p.policyClientBase(r)
	if !ok {
		return []policyClient{{ID: "https", Name: "HTTPS first",
			Steps: []string{"Reports reach the panel over HTTPS only: set the panel's public address to an https:// one (Settings › Panel) to get the apps' files."}}}
	}
	f := func(name string) string { return base + "/allow/v1/client/" + name }
	rule := directRule(host)
	return []policyClient{
		{ID: "loon", Name: "Loon", File: f("loon.plugin"), Install: "loon://import?plugin=" + url.QueryEscape(f("loon.plugin")),
			Credential: "The plugin's Credential setting (Plugins › the plugin › its settings)",
			Triggers:   []string{"When the network changes", "Every 30 minutes", "On demand: the script Rosélune: report now"},
			Steps:      []string{"Add the plugin (the link, or Plugins › + › its address).", "Open its settings and paste the entry's credential into Credential.", "Run Rosélune: report now once and check the entry shows the address."},
			Minimum:    "Loon 3.5.1 (983) - plugin settings passed to scripts as an object", Tested: notTested,
			Docs: []string{"https://nsloon.app/docs/Plugin/", "https://nsloon.app/docs/Script/script_v2", "https://nsloon.app/docs/Script/script_api"}},
		{ID: "surge", Name: "Surge", File: f("surge.sgmodule"), Install: "surge:///install-module?url=" + url.QueryEscape(f("surge.sgmodule")),
			Credential: "The module's parameter token (the module's parameter table)",
			Triggers:   []string{"When the network changes", "Every 30 minutes (it wakes Surge on iOS)", "On demand: the script roselune-report-now"},
			Steps:      []string{"Install the module (the link, or Modules › Install from URL).", "Edit its parameters and paste the entry's credential as token.", "Run roselune-report-now once (iOS: long-press it) and check the entry shows the address."},
			Minimum:    "Surge Mac 5.5.0 (module parameters; the manual gives no iOS version)", Tested: notTested,
			Docs: []string{"https://manual.nssurge.com/profile/module.html", "https://manual.nssurge.com/scripting/event.html", "https://manual.nssurge.com/scripting/cron.html", "https://manual.nssurge.com/scripting/api.html"}},
		{ID: "stash", Name: "Stash", File: f("stash.stoverride"),
			Credential: "The override's Credential argument (the override's arguments)",
			Triggers:   []string{"When the network changes", "Every 30 minutes (while Stash is connected)", "The tile, each time it refreshes"},
			Steps:      []string{"Add the override from its address.", "Fill in its Credential argument with the entry's credential.", "Reconnect once and check the entry shows the address."},
			Minimum:    "Stash 5.0 (override arguments, event scripts)", Tested: notTested,
			Docs: []string{"https://stash.wiki/configuration/override", "https://stash.wiki/script/event-script", "https://stash.wiki/script/scheduled-tasks", "https://stash.wiki/script/syntax-and-interface"}},
		{ID: "egern", Name: "Egern", File: f("egern.yaml"),
			Credential: "The module's Credential setting (the module's settings)",
			Triggers:   []string{"When the network changes", "Every 30 minutes", "On demand: the script Rosélune: report now"},
			Steps:      []string{"Add the module from its address.", "Set its Credential to the entry's credential.", "Run Rosélune: report now once and check the entry shows the address."},
			Minimum:    "Not stated in Egern's documentation", Tested: notTested,
			Docs: []string{"https://egernapp.com/docs/configuration/modules", "https://egernapp.com/docs/configuration/scriptings", "https://egernapp.com/docs/javascript-api"}},
		{ID: "quantumult-x", Name: "Quantumult X", File: f("quantumult-x.js"),
			Credential: "Your own copy of the script, on its TOKEN line - Quantumult X has no settings for a script",
			Triggers:   []string{"When the network changes (event-network)", "Every 30 minutes"},
			Steps: []string{"Save the script as roselune-report.js in Quantumult X's Scripts folder (iCloud Drive › Quantumult X › Scripts), and put the entry's credential between the quotes on its TOKEN line.",
				"In the configuration, add under [filter_local]: host, " + host + ", direct",
				"...and under [task_local]: event-network roselune-report.js, tag=Rosélune report, enabled=true",
				"...and: */30 * * * * roselune-report.js, tag=Rosélune every 30 minutes, enabled=true",
				"There is no documented way to run a task by hand: switch the network once (or use Shortcuts, below) and check the entry shows the address."},
			Minimum: "Quantumult X 1.0 with event-network tasks (the official sample.conf)", Tested: notTested,
			Docs: []string{"https://github.com/crossutility/Quantumult-X/blob/master/sample.conf", "https://github.com/crossutility/Quantumult-X/blob/master/sample-task.js", "https://github.com/crossutility/Quantumult-X/blob/master/sample-fetch-opts-policy.js"}},
		{ID: "shadowrocket", Name: "Shadowrocket", Credential: "The shortcut's header (on the device only)",
			Triggers: []string{"Shortcuts automation: when joining Wi-Fi, when cellular changes, at set times", "On demand: run the shortcut"},
			Steps: []string{"Shadowrocket publishes no developer documentation for scripts, so use Apple's Shortcuts:",
				"In Shadowrocket, add the rule " + rule + " (Config › Rule) so the report goes directly.",
				"In Shortcuts, make a shortcut: Get Contents of URL " + base + policyReportPath + ", method POST, header Authorization = Bearer and the credential, request body JSON with t = the current Unix time (seconds) and client = shortcuts.",
				"Add automations that run it when joining Wi-Fi and at a few set times, and run it once by hand."},
			Minimum: "iOS Shortcuts with personal automations", Tested: notTested,
			Docs: []string{"https://support.apple.com/guide/shortcuts/welcome/ios", "https://support.apple.com/guide/shortcuts/request-your-first-api-apd58d46713f/ios"}},
		{ID: "mihomo", Name: "Clash Verge Rev and other mihomo clients", File: f("report.sh"),
			Credential: "A file only you can read (see the script's first lines)",
			Triggers:   []string{"Every 10 minutes (cron, Task Scheduler)", "When the network changes (NetworkManager on Linux; a Task Scheduler network event on Windows)", "On demand: run the script"},
			Steps: []string{"mihomo runs no scripts of its own (Clash Verge Rev's scripts change the configuration only), so the report is a small script on the computer: report.sh for Linux and macOS, report.ps1 for Windows.",
				"In Clash Verge Rev, right-click the subscription › Edit rules and prepend: " + rule + " (other mihomo clients: put it first under rules).",
				"Save the credential in the file the script names, readable by you only, and run the script every 10 minutes and once by hand."},
			Minimum: "mihomo / Clash Verge Rev: any version (only the rule is needed); curl 7.55 (report.sh); PowerShell 7 (report.ps1)", Tested: notTested,
			Docs: []string{"https://wiki.metacubex.one/en/config/rules/", "https://www.clashverge.dev/guide/rules.html", "https://www.clashverge.dev/guide/script.html"}},
		{ID: "powershell", Name: "Windows (PowerShell)", File: f("report.ps1"), Credential: "A file in your profile (see the script's first lines)",
			Triggers: []string{"Every 10 minutes and at sign-in (Task Scheduler)", "When the network changes (Task Scheduler: Microsoft-Windows-NetworkProfile/Operational, event 10000)"},
			Steps:    []string{"Save the credential in the file the script names, then add the Task Scheduler task its first lines describe."},
			Minimum:  "PowerShell 7", Tested: notTested,
			Docs: []string{"https://learn.microsoft.com/powershell/module/microsoft.powershell.utility/invoke-restmethod"}},
	}
}

// handlePolicyClient serves the apps' files. They carry the panel's address only: no credential.
func (p *Panel) handlePolicyClient(w http.ResponseWriter, r *http.Request) {
	base, host, ok := p.policyClientBase(r)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if !ok {
		http.Error(w, "Set the panel's public address to an https:// one first: reports reach the panel over HTTPS only", http.StatusConflict)
		return
	}
	report := base + policyReportPath
	script := base + "/allow/v1/client/report.js"
	rule := directRule(host)
	name := cleanName(p.settings().SiteTitle, 40)
	if name == "" {
		name = "Rosélune"
	}
	var body string
	switch r.PathValue("file") {
	case "loon.plugin":
		body = fmt.Sprintf(`#!name = %[1]s: server access
#!desc = Reports this device's address to %[2]s for one entry of a server's port policy - when the network changes, every 30 minutes and on demand. Paste the entry's credential in this plugin's settings.
#!loon_version = 3.5.1(983)

[Argument]
token = input,"",tag=Credential,desc=The entry's credential from the server's page (rlp_...) - several, one per server, separated by commas

[Rule]
%[3]s

[Script]
network-changed then script("%[4]s", {${token}}) with tag="Rosélune: network changed", timeout=30
cron "*/30 * * * *" then script("%[4]s", {${token}}) with tag="Rosélune: every 30 minutes", timeout=30
generic then script("%[4]s", {${token}}) with tag="Rosélune: report now", timeout=30
`, name, host, rule, script)
	case "surge.sgmodule":
		body = fmt.Sprintf(`#!name=%[1]s: server access
#!desc=Reports this device's address to %[2]s for one entry of a server's port policy - when the network changes, every 30 minutes and on demand. Put the entry's credential in the token parameter.
#!arguments=token:
#!arguments-desc=token: the entry's credential from the server's page (rlp_...) - several, one per server, separated by commas

[Rule]
%[3]s

[Script]
roselune-report-network = type=event,event-name=network-changed,script-path=%[4]s,argument="token={{{token}}}",timeout=30
roselune-report-cron = type=cron,cronexp="*/30 * * * *",script-path=%[4]s,argument="token={{{token}}}",timeout=30,wake-system=1
roselune-report-now = type=generic,script-path=%[4]s,argument="token={{{token}}}",timeout=30
`, name, host, rule, script)
	case "stash.stoverride":
		body = fmt.Sprintf(`name: "%[1]s: server access"
desc: "Reports this device's address to %[2]s for one entry of a server's port policy - when the network changes and every 30 minutes. Fill in the Credential argument."
arguments-version: 1
arguments:
  token:
    type: input
    title: Credential
    default: ""
rules:
  - %[3]s
event:
  script:
    - name: roselune-report
      event: network-changed
      argument: '{"token":${args.token|json}}'
      timeout: 30
cron:
  script:
    - name: roselune-report
      cron: '*/30 * * * *'
      argument: '{"token":${args.token|json}}'
      timeout: 30
tiles:
  - name: roselune-report
    title: "%[1]s"
    interval: 1800
    argument: '{"token":${args.token|json}}'
script-providers:
  roselune-report:
    url: %[4]s
    interval: 86400
`, yamlText(name), host, rule, script)
	case "egern.yaml":
		body = fmt.Sprintf(`name: "%[1]s: server access"
description: "Reports this device's address to %[2]s for one entry of a server's port policy - when the network changes, every 30 minutes and on demand. Set the module's Credential."
env_schema:
  TOKEN:
    name: Credential
    description: "The entry's credential from the server's page (rlp_...) - several, one per server, separated by commas"
rules:
  - domain_suffix:
      match: "%[2]s"
      policy: DIRECT
scriptings:
  - network:
      name: "Rosélune: network changed"
      script_url: "%[3]s"
      timeout: 30
  - schedule:
      name: "Rosélune: every 30 minutes"
      cron: "*/30 * * * *"
      script_url: "%[3]s"
      timeout: 30
  - generic:
      name: "Rosélune: report now"
      script_url: "%[3]s"
      timeout: 30
`, yamlText(name), host, base+"/allow/v1/client/egern.js")
	case "report.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		body = fmt.Sprintf(policyReportJS, report)
	case "egern.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		body = fmt.Sprintf(policyEgernJS, report)
	case "quantumult-x.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		body = fmt.Sprintf(policyQXJS, report)
	case "report.sh":
		body = fmt.Sprintf(policyShell, report, host)
	case "report.ps1":
		body = fmt.Sprintf(policyPS, report, host)
	default:
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(body))
}

func yamlText(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }

// policyReportJS is Loon's, Surge's and Stash's script: the credential comes as the argument the
// plugin, module or override passes (Loon: an object; Stash: JSON; Surge: token=...).
const policyReportJS = `// Rosélune: reports this device's address for the entries of servers' port policies (Loon, Surge,
// Stash). The credentials come from the plugin's, module's or override's settings - one, or several
// separated by commas (one per server) - never from this file.
const REPORT = %q;
const app = typeof $loon !== "undefined" ? "loon"
  : (typeof $environment !== "undefined" && $environment["stash-version"]) ? "stash"
  : typeof $rocket !== "undefined" ? "shadowrocket" : "surge";
function credentials() {
  let a = typeof $argument === "undefined" ? null : $argument;
  if (a && typeof a === "object") a = a.token;
  if (typeof a !== "string") a = "";
  a = a.trim();
  if (a.charAt(0) === "{") { try { a = String(JSON.parse(a).token || ""); } catch (e) { a = ""; } }
  else if (a.indexOf("token=") === 0) a = a.slice(6);
  if (a.indexOf("{{{") >= 0 || a.indexOf("${") >= 0) a = "";
  if (!a.trim()) a = $persistentStore.read("roselune-policy-credential") || "";
  return a.split(/[\s,;]+/).filter(function (t) { return /^rlp_[a-z0-9]{20,80}$/.test(t); });
}
function say(title, body) {
  if (typeof $notification !== "undefined") $notification.post("Rosélune", title, body || "");
}
const tokens = credentials();
const told = [];
function next(i) {
  if (i >= tokens.length) {
    if (told.length) say(told.length === 1 ? told[0][0] : "Server access", told.map(function (t) { return t[1]; }).join("\n"));
    $done();
    return;
  }
  const req = {
    url: REPORT,
    headers: { "Authorization": "Bearer " + tokens[i], "Content-Type": "application/json", "X-Stash-Selected-Proxy": "DIRECT" },
    body: JSON.stringify({ t: Date.now(), client: app }),
    timeout: app === "loon" ? 15000 : 15,
    policy: "DIRECT", // Surge
    node: "DIRECT"    // Loon
  };
  $httpClient.post(req, function (err, resp, data) {
    let j = {};
    try { j = JSON.parse(data || "{}"); } catch (e) {}
    if (err) told.push(["Report failed", String(err)]);
    else if (resp.status !== 200) told.push(["Report refused", j.message || ("HTTP " + resp.status)]);
    else if (j.changed) told.push(["Address reported", j.message]);
    next(i + 1);
  });
}
if (!tokens.length) {
  say("No credential", "Paste the entry's credential into this " + (app === "loon" ? "plugin's" : app === "stash" ? "override's" : "module's") + " settings");
  $done();
} else {
  next(0);
}
`

const policyEgernJS = `// Rosélune: reports this device's address for the entries of servers' port policies (Egern). The
// credentials come from the module's Credential setting - one, or several separated by commas.
const REPORT = %q;
function notify(ctx, title, body) {
  try { ctx.notify({ title: "Rosélune: " + title, body: body || "" }); } catch (e) {}
}
export default async function (ctx) {
  const raw = String((ctx.env && ctx.env.TOKEN) || ctx.storage.get("roselune-policy-credential") || "");
  const tokens = raw.split(/[\s,;]+/).filter((t) => /^rlp_[a-z0-9]{20,80}$/.test(t));
  if (!tokens.length) {
    notify(ctx, "No credential", "Set the module's Credential to the entry's credential");
    return;
  }
  const told = [];
  for (const token of tokens) {
    try {
      const resp = await ctx.http.post(REPORT, {
        headers: { "Authorization": "Bearer " + token, "Content-Type": "application/json" },
        body: JSON.stringify({ t: Date.now(), client: "egern" }),
        timeout: 15000,
        policy: "DIRECT"
      });
      let j = {};
      try { j = JSON.parse(await resp.text()); } catch (e) {}
      if (resp.status !== 200) told.push(j.message || ("refused: HTTP " + resp.status));
      else if (j.changed) told.push(j.message);
    } catch (e) {
      told.push("failed: " + String(e));
    }
  }
  if (told.length) notify(ctx, "Server access", told.join("\n"));
}
`

const policyQXJS = `// Rosélune: reports this device's address for the entries of servers' port policies (Quantumult X).
// Quantumult X has no settings for a script: in YOUR copy of this file (Quantumult X's Scripts folder),
// put the credential between the quotes below - several, one per server, separated by commas. Never
// put it in a URL.
const TOKEN = "";
const REPORT = %q;
const tokens = (TOKEN || $prefs.valueForKey("roselune-policy-credential") || "").split(/[\s,;]+/)
  .filter(function (t) { return /^rlp_[a-z0-9]{20,80}$/.test(t); });
const told = [];
function next(i) {
  if (i >= tokens.length) {
    if (told.length) $notify("Rosélune", "Server access", told.join("\n"));
    $done();
    return;
  }
  $task.fetch({
    url: REPORT,
    method: "POST",
    headers: { "Authorization": "Bearer " + tokens[i], "Content-Type": "application/json" },
    body: JSON.stringify({ t: Date.now(), client: "quantumult-x" }),
    opts: { policy: "direct" }
  }).then(function (resp) {
    let j = {};
    try { j = JSON.parse(resp.body || "{}"); } catch (e) {}
    if (resp.statusCode !== 200) told.push(j.message || ("refused: HTTP " + resp.statusCode));
    else if (j.changed) told.push(j.message);
    next(i + 1);
  }, function (reason) {
    told.push("failed: " + String(reason.error));
    next(i + 1);
  });
}
if (!tokens.length) {
  $notify("Rosélune", "No credential", "Put the entry's credential on this script's TOKEN line");
  $done();
} else {
  next(0);
}
`

const policyShell = `#!/bin/sh
# Rosélune: reports this computer's address for one entry of a server's port policy - for Clash Verge
# Rev and other mihomo clients (which run no scripts of their own), or any Linux or macOS computer.
#
# The credential is read from a file only you can read - never an argument, a URL or a log:
#   mkdir -p ~/.config/roselune && (umask 077 && printf '%%s\n' 'rlp_...' > ~/.config/roselune/entry-credential)
# Run it every 10 minutes:   crontab -e   then   */10 * * * * sh $HOME/.config/roselune/report.sh
# ...and when the network changes (Linux with NetworkManager: call it from a dispatcher script).
# It reaches the panel directly (--noproxy); in a client's TUN mode, add the rule DOMAIN,%[2]s,DIRECT first.
set -eu
REPORT='%[1]s'
FILE="${ROSELUNE_CREDENTIAL_FILE:-$HOME/.config/roselune/entry-credential}"
if [ ! -r "$FILE" ]; then echo "no credential in $FILE" >&2; exit 1; fi
# One credential per line (one per server).
tr ',; \r' '\n\n\n\n' < "$FILE" | while read -r TOKEN; do
  case "$TOKEN" in rlp_*) ;; "") continue ;; *) echo "a credential in $FILE does not look right" >&2; continue ;; esac
  T=$(( $(date +%%s) * 1000 ))
  printf 'Authorization: Bearer %%s\n' "$TOKEN" | curl --noproxy '*' -sS --max-time 20 -H @- \
    -H 'Content-Type: application/json' -X POST --data "{\"t\":$T,\"client\":\"shell\"}" "$REPORT"
  echo
done
`

const policyPS = `# Rosélune: reports this computer's address for one entry of a server's port policy - for Clash Verge
# Rev and other mihomo clients on Windows (which run no scripts of their own). PowerShell 7 or later.
#
# The credential is read from a file in your profile - never an argument, a URL or a log:
#   New-Item -ItemType Directory -Force "$env:APPDATA\Roselune" | Out-Null
#   Set-Content -NoNewline "$env:APPDATA\Roselune\entry-credential" 'rlp_...'
# Task Scheduler: run   pwsh -NoProfile -File "<this file>"   every 10 minutes and at sign-in, and on
# the event Microsoft-Windows-NetworkProfile/Operational, source NetworkProfile, event ID 10000 (a
# network connected). It reaches the panel directly (-NoProxy); in a client's TUN mode, add the rule
# DOMAIN,%[2]s,DIRECT first.
$ErrorActionPreference = 'Stop'
$Report = '%[1]s'
$File = if ($env:ROSELUNE_CREDENTIAL_FILE) { $env:ROSELUNE_CREDENTIAL_FILE } else { Join-Path $env:APPDATA 'Roselune\entry-credential' }
# One credential per line (one per server).
foreach ($Token in ((Get-Content -LiteralPath $File -Raw) -split '[\s,;]+' | Where-Object { $_ })) {
  if (-not $Token.StartsWith('rlp_')) { Write-Warning "a credential in $File does not look right"; continue }
  $Body = @{ t = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds(); client = 'powershell' } | ConvertTo-Json -Compress
  $Answer = Invoke-RestMethod -Method Post -Uri $Report -NoProxy -Headers @{ Authorization = "Bearer $Token" } -ContentType 'application/json' -Body $Body -TimeoutSec 20 -SkipHttpErrorCheck
  $Answer.message
}
`
