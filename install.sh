#!/bin/bash
set -euo pipefail
umask 077
[[ $EUID == 0 ]] || { echo "Run in a root shell"; exit 1; }
. /etc/os-release
case "$ID:$VERSION_ID" in ubuntu:22.04|ubuntu:24.04|debian:12) ;; *) echo "Unsupported OS";exit 1;;esac
arch=$(dpkg --print-architecture)
[[ $arch == amd64 || $arch == arm64 ]]
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y ca-certificates curl sudo iproute2 tar
app=/opt/psiphon-manager
state=/var/lib/psiphon-manager
cfg=/etc/psiphon-manager
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
if [[ -n ${PM_LOCAL:-} ]]; then
 cp -a "$PM_LOCAL/." .
else
 base=https://github.com/DIGITALVORTEX-TEAM/psiphon-manager/releases/latest/download
 file=psiphon-manager-linux-$arch.tar.gz
 curl --proto '=https' -fsSL --retry 3 "$base/$file" -o "$file"
 curl --proto '=https' -fsSL --retry 3 "$base/SHA256SUMS" -o SHA256SUMS
 awk -v file="$file" '$2==file {print}' SHA256SUMS | sha256sum -c -
 tar xzf "$file"
fi
if [[ $arch == arm64 && -x $app/core && -z ${CORE_URL:-} ]];then cp "$app/core" core;else bash deploy/core.sh;fi
install -d -m755 "$app" "$cfg"
if ! id psimgr >/dev/null 2>&1;then useradd --system --user-group --home-dir "$state" --shell /usr/sbin/nologin psimgr;fi
install -d -m700 -o psimgr -g psimgr "$state"
if [[ ! -f $cfg/env ]];then
 bind=127.0.0.1;port=8443;domain=
 if [[ ${PM_DEFAULTS:-0} != 1 ]];then
 read -rp "Bind IPv4 [127.0.0.1]: " ip </dev/tty; bind=${ip:-127.0.0.1}
 read -rp "Panel port [8443]: " p </dev/tty;port=${p:-8443}
 read -rp "Let's Encrypt domain (required for public bind): " domain </dev/tty
 fi
 [[ $bind =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ && $port =~ ^[1-9][0-9]{3,4}$ && $port -ge 1024 && $port -le 65535 ]]
 IFS=. read -ra octets <<< "$bind"; for x in "${octets[@]}";do [[ $x -le 255 ]];done
 [[ -z $(ss -H -ltn "sport = :$port") ]] || { echo "Port occupied"; exit 1; }
 [[ $bind == 127.0.0.1 || -n $domain ]] || { echo "Public binds require TLS"; exit 1; }
 if [[ -n $domain ]];then
 [[ $domain =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]+$ ]]
 apt-get install -y certbot
 certbot certonly --standalone -d "$domain" --cert-name "$domain"
 hook=/etc/letsencrypt/renewal-hooks/deploy/psiphon-manager
 install -d -m755 "$(dirname "$hook")"
 cat > "$hook" <<END
#!/bin/bash
set -eu
for f in fullchain privkey;do install -m640 -g psimgr "/etc/letsencrypt/live/$domain/\$f.pem" "$cfg/\$f.pem";done
systemctl try-restart psiphon-manager.service || true
END
 chmod 700 "$hook"; "$hook"
 printf 'TLS_CERT=%s/fullchain.pem\nTLS_KEY=%s/privkey.pem\nDOMAIN=%s\n' "$cfg" "$cfg" "$domain" > "$cfg/env"
 fi
 printf 'LISTEN=%s:%s\nDISCOVERY_TIMEOUT=120\nCONCURRENCY=4\n' "$bind" "$port" >> "$cfg/env"
fi
if [[ -f /etc/systemd/system/psiphon-manager.service ]]; then systemctl stop psiphon-manager;systemctl stop 'psiphon-region@*.service';fi
install -m755 core manager deploy/control install.sh uninstall.sh "$app/"
install -m755 deploy/psiphon-manager /usr/local/bin/
install -m644 deploy/*.service /etc/systemd/system/
echo 'psimgr ALL=(root) NOPASSWD: /opt/psiphon-manager/control' > sudoers
visudo -cf sudoers
install -m440 sudoers /etc/sudoers.d/psiphon-manager
systemctl daemon-reload
cd "$state"
if [[ ! -s manager.db ]]; then runuser -u psimgr -- "$app/manager" reset;fi
systemctl enable psiphon-manager
systemctl restart psiphon-manager
. "$cfg/env"
url=http://$LISTEN
if [[ -n ${TLS_CERT:-} ]];then url=https://$DOMAIN:${LISTEN##*:};fi
sleep 2
systemctl is-active --quiet psiphon-manager
echo "Panel: $url"
