# Runs a real panel and a real agent inside private user, network and mount namespaces and measures
# the agent: processor, memory, disk writes, and the traffic between agent and panel.
# usage (unprivileged): unshare -rnm --propagation private bash test/e2e/agent-measure.sh NAME PANEL_BIN AGENT_BIN AGENT_DIR SECONDS
set -u
NAME=$1 PANEL=$2 AGENT=$3 ADIR=$4 SECS=$5
S=${WORK:-/tmp/meridian-measure}/agentfs-$NAME
rm -rf "$S"; mkdir -p "$S"
ip link set lo up
ip link add d0 type dummy; ip addr add 203.0.113.10/24 dev d0; ip link set d0 up; ip route add default dev d0
for d in /etc /var/lib /usr/local/bin /var/log; do
  k=$(echo $d | tr / _); mkdir -p $S/$k/u $S/$k/w
  mount -t overlay overlay -o lowerdir=$d,upperdir=$S/$k/u,workdir=$S/$k/w $d || { echo "overlay $d failed"; exit 1; }
done
mount -t tmpfs tmpfs /run   # no systemd, no D-Bus: nothing reaches the host's services
mkdir -p /run/meridian-agent
MERIDIAN_NO_GEO_DOWNLOAD=1 $PANEL serve --listen 127.0.0.1:18080 --data $S/pdata --agent-dir $ADIR > $S/panel.log 2>&1 &
PP=$!
for i in $(seq 50); do curl -s -o /dev/null 127.0.0.1:18080/ && break; sleep 0.2; done
TOKEN=$(python3 - "$S/pdata/initial-admin.txt" <<'EOF'
import json, re, sys, urllib.request, http.cookiejar
pw = [l.split(":", 1)[1].strip() for l in open(sys.argv[1]) if l.lower().startswith("password")][0]
jar = http.cookiejar.CookieJar()
op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
def call(m, path, body=None):
    r = urllib.request.Request("http://127.0.0.1:18080" + path, method=m, data=json.dumps(body).encode() if body is not None else None,
        headers={"Content-Type": "application/json", "X-Meridian": "1"})
    return json.loads(op.open(r).read() or b"{}")
call("POST", "/api/login", {"username": "admin", "password": pw})
m = call("POST", "/api/servers", {"name": "node", "address": "203.0.113.10"})
sid = m["server"]["id"]
for port in (21001, 21002):
    call("POST", "/api/servers/%d/forwards" % sid, {"listen_port": port, "target": "198.51.100.7:443"})
print(re.search(r"MERIDIAN_TOKEN='?([^' ]+)", m["install"]).group(1))
EOF
)
[ -n "$TOKEN" ] || { echo "no token"; cat $S/panel.log; exit 1; }
mkdir -p /etc/meridian-agent /var/lib/meridian-agent
printf '{"panel":"http://127.0.0.1:18080","token":"%s"}\n' "$TOKEN" > /etc/meridian-agent/agent.json
$AGENT run > $S/agent.log 2>&1 &
AP=$!
sleep 30  # settle: first state, first table, first reports
cpu() { awk '{print $14+$15}' /proc/$AP/stat; }
rss() { awk '/VmRSS/{print $2}' /proc/$AP/status; }
wb()  { awk '/^write_bytes/{print $2}' /proc/$AP/io; }
lo()  { awk '/lo:/{print $2}' /proc/net/dev; }   # every byte on loopback: agent <-> panel, both ways
HZ=$(getconf CLK_TCK)
c0=$(cpu); w0=$(wb); l0=$(lo); maxrss=0; sum=0; n=0
for i in $(seq $((SECS/5))); do
  sleep 5
  r=$(rss); sum=$((sum+r)); n=$((n+1)); [ $r -gt $maxrss ] && maxrss=$r
done
c1=$(cpu); w1=$(wb); l1=$(lo)
python3 - <<EOF
secs=$SECS; hz=$HZ
cpu=($c1-$c0)/hz
print("$NAME agent over %ds: processor %.3f%% of a core (%.2f s); memory %.1f MB on average, %.1f MB at most;" % (secs, cpu*100/secs, cpu, $sum/$n/1024, $maxrss/1024))
print("$NAME   disk writes %.1f KB (%.0f KB an hour); agent<->panel traffic %.1f KB (%.0f KB an hour)" % (($w1-$w0)/1024, ($w1-$w0)/1024*3600/secs, ($l1-$l0)/1024, ($l1-$l0)/1024*3600/secs))
EOF
grep -ciE 'error|panic' $S/agent.log | sed "s/^/$NAME agent log lines with error or panic: /"
grep -iE 'panic' $S/agent.log | head -3
kill $AP $PP 2>/dev/null; sleep 1
