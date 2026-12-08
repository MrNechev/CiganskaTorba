# Security policy

## Threat model in one paragraph

CiganskaTorba runs scripts on your server from a web page. That is remote code
execution **as a feature**. It is designed for a LAN or a Tailscale tailnet and
must never be exposed to the public internet. Read
[docs/security.md](docs/security.md) before installing it.

## Supported versions

Only the latest minor release receives security fixes.

## Reporting a vulnerability

Please **do not open a public issue**. Report it privately through
[GitHub security advisories](https://github.com/MrNechev/CiganskaTorba/security/advisories/new).
You should get an answer within a week. Include the version, a description and,
if possible, steps to reproduce.
