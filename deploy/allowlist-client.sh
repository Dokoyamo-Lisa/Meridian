#!/bin/sh
# Rosélune IP allowlist: register the address this machine has now, as po0's firewall does.
#
# For a machine whose address changes (home, mobile): run it every five minutes from cron, e.g.
#   */5 * * * * /usr/local/bin/allowlist-client.sh >/dev/null 2>&1
#
# An address already listed is just confirmed (it becomes the newest). A new one is added, and when the
# list is full the entry confirmed longest ago that is not pinned is removed to make room.
#
# Settings come from ~/.config/meridian-allowlist.conf (chmod 600) or the environment:
#   MERIDIAN_URL=https://panel.example.com     the panel
#   MERIDIAN_TOKEN=...                         an API token with full access (Settings > API)
#   MERIDIAN_ENTRY=laptop                      optional: one entry per machine, moved by its name
#   MERIDIAN_SERVER=0                          optional: a server's own list (its id; 0 = the shared list)
#   MERIDIAN_FORCE4=1                          optional: register this machine's IPv4 address on IPv6 too
#
# The token cannot turn the allowlist on or off: that is done on each server's page, in a browser.
set -eu
CONF="${MERIDIAN_ALLOWLIST_CONF:-$HOME/.config/meridian-allowlist.conf}"
# shellcheck disable=SC1090
[ -f "$CONF" ] && . "$CONF"
: "${MERIDIAN_URL:?set MERIDIAN_URL to the panel, e.g. https://panel.example.com}"
: "${MERIDIAN_TOKEN:?set MERIDIAN_TOKEN to an API token with full access}"
ENTRY="${MERIDIAN_ENTRY:-}"
SERVER="${MERIDIAN_SERVER:-0}"

case "$MERIDIAN_URL" in https://*) ;; *) echo "MERIDIAN_URL must start with https://" >&2; exit 1 ;; esac
case "$ENTRY" in *[!a-z0-9_-]*) echo "MERIDIAN_ENTRY: lower-case letters, digits, - and _" >&2; exit 1 ;; esac
case "$SERVER" in *[!0-9]*|'') echo "MERIDIAN_SERVER must be a number" >&2; exit 1 ;; esac

set -- -fsS --max-time 20 --proto '=https'
[ "${MERIDIAN_FORCE4:-0}" = 1 ] && set -- "$@" -4

# the token goes in through stdin, so other users of this machine cannot see it in the process list
curl "$@" -X POST "${MERIDIAN_URL%/}/api/allowlist/entries" \
  -H @- -H "Content-Type: application/json" \
  --data "{\"ip\":\"auto\",\"name\":\"$ENTRY\",\"server_id\":$SERVER}" <<HDR
Authorization: Bearer $MERIDIAN_TOKEN
HDR
echo
