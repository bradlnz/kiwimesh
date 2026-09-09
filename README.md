<p align="center">
  <img src="assets/kiwimesh-logo.png" alt="A purple kiwi joining cyan and lime Ethernet cables" width="180">
</p>

<h1 align="center">KiwiMesh</h1>

<p align="center"><strong>Private networking on your own infrastructure.</strong></p>
<p align="center">A Go terminal app for connecting Linux machines securely with WireGuard.</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/guide.md#source-layout">Source layout</a>
</p>

## Quick start

Build: Go 1.26 or newer. Run: Linux with WireGuard support, `ip` (iproute2),
`wg` (wireguard-tools), and `ping` for connection checks.

```sh
go build -o kiwimesh .
sudo ./kiwimesh
```

The TUI guides setup without editing JSON:

1. **Set up this device** with its own tunnel IP, such as `10.77.0.1` on one
   machine and `10.77.0.2` on the other.
2. **My public key** generates a key if needed. Exchange public keys through a
   trusted channel; private keys stay on their originating machines.
3. **Add a peer** with the other machine's public key, tunnel IP, and reachable
   address, such as `192.168.1.11:51820`.
4. **Connect** on both machines, then **Test connection** or **Refresh status**.

Use arrow keys and Enter, or the menu shortcuts. Tab moves between fields;
Escape goes back. Setup is saved to `node.json`. For an existing profile, run
`sudo ./kiwimesh tui /path/to/node.json`.

Peers need a reachable UDP path and firewall rules allowing the configured port
(default `51820`). Use tunnel addresses that do not overlap existing networks.
[Configuration, CLI commands, and troubleshooting →](docs/guide.md)

## What works

- Guided device setup, key generation, peer editing, and saved profiles.
- Direct encrypted IPv4 or IPv6 connections using Linux WireGuard.
- Status, connection checks, and safe tunnel teardown from the terminal.
- Private networks without external identity, coordination, or relay providers.

Go handles configuration; the kernel handles packets. The UI stays outside the
packet path. [Initial local performance measurements](docs/guide.md#checks-and-performance).

## Development

```sh
go test ./...
go vet ./...
go test -race ./...
```

[Network integration checks](docs/guide.md#checks-and-performance) ·
[Code organization](docs/guide.md#source-layout) · [Development guidelines](AGENTS.md)

This is an early implementation. Peer key exchange is manual; automatic discovery,
NAT traversal, relays, and centralized policy are not implemented. The project
license remains to be selected before an open source release.
