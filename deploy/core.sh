#!/bin/bash
set -euo pipefail
url=https://raw.githubusercontent.com/Psiphon-Labs/psiphon-tunnel-core-binaries/5ef8dc79dc7cb19b0db998bbe6c595e856f49439/linux/psiphon-tunnel-core-x86_64
sha=1bc1bffba94284562e3387e45be184ccfc9edbd753da6f9d058d4c9c167e3cfb
if [[ $(uname -m) != x86_64 || -n ${CORE_URL:-} ]]; then
 url=${CORE_URL:?Supply a compatible Core HTTPS URL}
 sha=${CORE_SHA256:?Supply its SHA256}
fi
[[ $sha =~ ^[a-fA-F0-9]{64}$ ]]
curl --proto '=https' -fsSL --retry 3 "$url" -o core
echo "$sha  core" | sha256sum -c -
chmod 755 core
./core -version
