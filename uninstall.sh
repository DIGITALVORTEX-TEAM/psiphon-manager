#!/bin/bash
set -euo pipefail
[[ $EUID == 0 ]]
read -rp "Remove Psiphon Manager services and binaries? Type UNINSTALL: " reply
[[ $reply == UNINSTALL ]]
systemctl disable --now psiphon-manager.service
systemctl stop 'psiphon-region@*.service'
rm -f /etc/systemd/system/psiphon-{manager,region@}.service /etc/sudoers.d/psiphon-manager /usr/local/bin/psiphon-manager /etc/letsencrypt/renewal-hooks/deploy/psiphon-manager
rm -f /opt/psiphon-manager/{core,manager,install.sh,uninstall.sh,control}
systemctl daemon-reload
echo 'State, service account, certificates and settings retained.'
