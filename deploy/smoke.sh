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
echo UNINSTALL | sudo psiphon-manager uninstall
rm -f "$tmp/setup.log"



