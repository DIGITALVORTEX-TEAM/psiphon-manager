# Psiphon Manager

Independent self-hosted dashboard for the Psiphon Console Client. Linux with systemd. The Go executable embeds a React UI and SQLite engine. This project is not affiliated with Psiphon Inc.

## Install

On Ubuntu 22.04, Ubuntu 24.04 or Debian 12, inspect install.sh and run in a root Bash shell with curl. This command requires a published release.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/DIGITALVORTEX-TEAM/psiphon-manager/main/install.sh)
```

The installer verifies the release tarball against SHA256SUMS and separately downloads a pinned official AMD64 Core. On ARM64, set CORE_URL and CORE_SHA256 to a trusted compatible Linux Console Client before installation. No official Linux ARM64 build was listed at the pinned revision.

Save the generated administrator password. For the default bind run `ssh -L 8443:127.0.0.1:8443 user@server` and open http://127.0.0.1:8443. For public access use a DNS name pointing to the server, allow inbound TCP 80 for standalone Certbot issuance and renewals, and restrict the panel port to trusted clients. Supply the domain at installation.

### Direct HTTPS by IPv4

Enter `auto` at the bind prompt or run `psiphon-manager public-ip` as root after installation. Restrict the panel port to your management IP before typing YES. The command keeps your port, replaces loopback access with HTTPS on all IPv4 interfaces, and prints the URL and SHA-256 certificate fingerprint. Compare the browser certificate to the fingerprint over trusted SSH before entering credentials. Run `psiphon-manager address` to see it again. Repeat public-ip before the one-year self-signed certificate expires or after your IP changes. Existing domain certificates are preserved.

The installer checks the default source IPv4, then queries api.ipify.org or ipv4.icanhazip.com over HTTPS if needed. Behind NAT the outbound address can differ from the inbound IP. Configure forwarding separately. No firewall rules are changed. For trusted browser certificates use the domain option.

On v1.0.0 use the following command directly to configure IP access without replacing the panel or database.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/DIGITALVORTEX-TEAM/psiphon-manager/main/install.sh) --public-ip
```

### Optional HTTP

For a trusted network only, run `psiphon-manager public-http` and type `HTTP`. Older installations can run the install command with `--public-http` appended to upgrade first. This binds all IPv4 interfaces on the existing panel port. Passwords, session cookies and configuration travel unencrypted. Restrict access before enabling this mode. Return to HTTPS with `psiphon-manager public-ip`. SOCKS listeners remain local.

## Operate

1. Import an authorized Psiphon configuration in Settings. Core validates it during discovery. Both RemoteServerListUrl and RemoteServerListURLs pass to Core. An empty notice triggers continued waiting. Every 35 seconds the client can reopen its persistent store until the discovery deadline.
2. Select locations and start. Ports begin at 20888 and skip conflicts. Stop before changing a port. A blank selection targets all locations. Each region has its own systemd instance, configuration and data directory. The panel restores enabled instances at boot. Core reconnects and systemd restarts crashed clients.
3. Online means a recent HTTPS check via SOCKS matched the requested region. Latency includes TLS and the HTTP request. Counters accumulate Core BytesTransferred notices, including checks. Uptime tracks the worker. Events omit raw notice payloads.
4. Use Xray exports for verified locations. Merge outbounds manually into Xray, Rebecca or Marzban. Routing examples expect inbound tags like in-NL. Keep the advertised host at 127.0.0.1 for same-host consumers. For remote consumers use a secure private forward. The panel never edits Xray files.

Edit /etc/psiphon-manager/env to adjust DISCOVERY_TIMEOUT (1–600 seconds), CONCURRENCY (1–16) and LISTEN. Restart after changes. Run as root:

```bash
psiphon-manager status
psiphon-manager start
psiphon-manager stop
psiphon-manager restart
psiphon-manager logs
psiphon-manager list-regions
psiphon-manager reset-password
psiphon-manager backup
psiphon-manager restore /private/path/backup.tar.gz
psiphon-manager update
psiphon-manager uninstall
```

Backup stops the panel and managed exits temporarily. It archives /var/lib/psiphon-manager in the current directory and restarts the manager. Save /etc/psiphon-manager separately. Restore only trusted archives. Update backs up first. Uninstall retains state and settings.

## Development

Use Node 24 and Go 1.25 or newer. Run `npm ci && npm run build && go test ./... && go build -o manager .`. For an optional live check set PM_TEST_CONFIG to an absolute path outside the repository and PM_TEST_CORE to the official binary, then run `go test -count=1 -run TestLocalCore`. Never use private configurations in CI. Push a tested v-prefixed tag to build release archives.

Original code is MIT. Core is downloaded separately and remains subject to [upstream licensing](https://github.com/Psiphon-Labs/psiphon-tunnel-core-binaries/blob/master/LICENSE). Obtain a valid configuration from Psiphon and follow applicable service terms, local laws and network policies.
See [OpenAPI](openapi.json) for the REST interface and [security](SECURITY.md) for permissions, privacy and limitations.
