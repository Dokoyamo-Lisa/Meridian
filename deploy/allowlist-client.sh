#!/bin/sh
# Rosélune IP allowlist: move one named entry to the address this machine has now.
#
# For a machine whose address changes (home, mobile): run it every five minutes from cron, e.g.
#   */5 * * * * /usr/local/bin/allowlist-client.sh >/dev/null 2>&1
#
# Settings come from ~/.config/meridian-allowlist.conf (chmod 600) or the environment:
#   MERIDIAN_URL=https://panel.example.com     the panel
#   MERIDIAN_TOKEN=...                         an API token with full access (Settings > API)
#   MERIDIAN_ENTRY=home                        the entry's name (it must exist in the allowlist)
#   MERIDIAN_SERVER=0                          a server's own entry: its id (0 = the shared list)
#   MERIDIAN_FORCE4=1                          register this machine's IPv4 address even on IPv6
#
# The token can only move an entry that exists: it cannot add or remove one, or turn the allowlist off.
set -eu
CONF="${MERIDIAN_ALLOWLIST_CONF:-$HOME/.config/meridian-allowlist.conf}"
# shellcheck disable=SC1090
[ -f "$CONF" ] && . "$CONF"
: "${MERIDIAN_URL:?set MERIDIAN_URL to the panel, e.g. https://panel.example.com}"
: "${MERIDIAN_TOKEN:?set MERIDIAN_TOKEN to an API token with full access}"
: "${MERIDIAN_ENTRY:?set MERIDIAN_ENTRY to the entry name, e.g. home}"
SERVER="${MERIDIAN_SERVER:-0}"

case "$MERIDIAN_URL" in https://*) ;; *) echo "MERIDIAN_URL must start with https://" >&2; exit 1 ;; esac
case "$MERIDIAN_ENTRY" in *[!a-z0-9_-]*|'') echo "MERIDIAN_ENTRY: lower-case letters, digits, - and _" >&2; exit 1 ;; esac
case "$SERVER" in *[!0-9]*|'') echo "MERIDIAN_SERVER must be a number" >&2; exit 1 ;; esac

set -- -fsS --max-time 20 --proto '=https'
[ "${MERIDIAN_FORCE4:-0}" = 1 ] && set -- "$@" -4

# the token goes in through stdin, so other users of this machine cannot see it in the process list
curl "$@" -X PUT "${MERIDIAN_URL%/}/api/allowlist/entries/$MERIDIAN_ENTRY" \
  -H @- -H "Content-Type: application/json" -H "X-Meridian: 1" \
  --data "{\"ip\":\"auto\",\"server_id\":$SERVER}" <<HDR
Authorization: Bearer $MERIDIAN_TOKEN
HDR
echo
