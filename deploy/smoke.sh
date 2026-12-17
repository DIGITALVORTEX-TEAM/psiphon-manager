#!/bin/bash
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ! -e /opt/psiphon-manager ]] || exit 1
tmp=$(mktemp -d)
tar xzf psiphon-manager-linux-amd64.tar.gz -C "$tmp"
sudo env PM_DEFAULTS=1 PM_LOCAL="$tmp" bash install.sh > "$tmp/setup.log"
curl -fsS http://127.0.0.1:8443/ | grep -q 'Psiphon Manager'
sudo psiphon-manager list-regions
sudo install -m755 deploy/fixture.py /opt/psiphon-manager/core
python3 deploy/lifecycle.py "$tmp/setup.log"
sudo -u psimgr sudo -n /opt/psiphon-manager/control stop NL
if sudo -u psimgr sudo -n /opt/psiphon-manager/control stop invalid; then exit 1;fi
(cd "$tmp" && sudo psiphon-manager backup)
echo RESTORE | sudo psiphon-manager restore "$tmp"/psiphon-manager-20*.tar.gz
sudo psiphon-manager restart
sudo psiphon-manager address | grep 'local only'
# A deterministic route response keeps the test independent of external IP services.
mkdir "$tmp/route"
printf '%s\n' '#!/bin/sh' 'echo "1.1.1.1 dev eth0 src 203.0.113.9"' > "$tmp/route/ip"
chmod 755 "$tmp/route/ip"
echo YES | sudo env PATH="$tmp/route:$PATH" psiphon-manager public-ip > "$tmp/address"
grep 'https://203.0.113.9:8443' "$tmp/address"
sudo psiphon-manager address | grep -i fingerprint
sudo bash -c '. /etc/psiphon-manager/env; curl -fsS --noproxy "*" --cacert "$TLS_CERT" --connect-to "$DOMAIN:8443:127.0.0.1:8443" "https://$DOMAIN:8443/" -o /dev/null'
echo NO | sudo env PATH="$tmp/route:$PATH" psiphon-manager public-http
sudo psiphon-manager address | grep 'https://'
echo HTTP | sudo env PATH="$tmp/route:$PATH" psiphon-manager public-http
sudo env PATH="$tmp/route:$PATH" psiphon-manager address | grep 'http://203.0.113.9:8443'
sudo grep -qx 'LISTEN=0.0.0.0:8443' /etc/psiphon-manager/env
curl -fsS http://127.0.0.1:8443/ | grep -q 'Psiphon Manager'
echo YES | sudo env PATH="$tmp/route:$PATH" psiphon-manager public-ip
if sudo grep -q ALLOW_PUBLIC_HTTP /etc/psiphon-manager/env; then exit 1; fi
echo UNINSTALL | sudo psiphon-manager uninstall
rm -f "$tmp/setup.log"



