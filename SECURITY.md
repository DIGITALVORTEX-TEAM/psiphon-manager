# Security and privacy

Use a dedicated host. SOCKS5 is unauthenticated and reachable by every local user. Never forward a port to a public listener. Use HTTPS or loopback through SSH. Admin sessions expire in eight hours, use HttpOnly and SameSite Strict and set Secure over TLS. Login attempts are limited globally to ten per minute. Changing credentials clears sessions and tokens. Use the CLI to reset a forgotten password. Issue read or operate tokens only to trusted clients. Tokens expire after 30 days.

The manager and Core run as psimgr. A root-owned helper accepts only start, stop and restart against two-letter psiphon-region units. Protect the service account, installer, release provenance and root-owned configuration. Release checksums detect corruption. A compromised GitHub account could replace both archives and checksums.

Treat Psiphon-issued JSON as privileged input. It can affect network destinations and Core behavior. Never import untrusted files. State and backup archives include plaintext configuration, SQLite data, administrator password hash, token hashes and exit IPs. Use encrypted storage, private backups, and secure deletion on retirement. The audit trail shares the local database with the service and is not tamper-proof. Events retain the most recent 50,000 rows. Raw Core payloads are discarded.

Automatic verification sends requests via each SOCKS proxy to https://api.country.is/ and falls back to the Cloudflare HTTPS trace endpoint for unavailable or invalid responses. These providers observe the exit address. Verification depends on third-party availability and geolocation accuracy. A mismatch or expired check prevents export. Psiphon itself contacts upstream infrastructure according to your configuration.

Report issues privately to the repository owner. Never include a real config, password, cookie, token, server list or backup in an issue.
