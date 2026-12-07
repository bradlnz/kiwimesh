<p align="center">
  <img src="assets/kiwimesh-logo.png" alt="A purple kiwi joining cyan and lime Ethernet cables" width="180">
</p>

<h1 align="center">KiwiMesh</h1>

<p align="center"><strong>Private networking on your own infrastructure.</strong></p>
<p align="center">A Go terminal app for connecting Linux machines securely with WireGuard.</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-a3e635?style=flat-square" alt="License: Apache-2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-22d3ee?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Go 1.26 or newer"></a>
  <img src="https://img.shields.io/badge/platform-Linux-a78bfa?style=flat-square" alt="Platform: Linux">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/guide.md#source-layout">Source layout</a>
</p>

## Quick start

Build: Go 1.26 or newer. Run: Linux with WireGuard support, `ip` (iproute2),
`wg` (wireguard-tools), `sudo` for tunnel controls, and `ping` for connection checks.

```sh
git clone https://github.com/bradlnz/kiwimesh.git
cd kiwimesh
go build -o kiwimesh .
./kiwimesh
```

The TUI guides setup without editing JSON:

1. **Set up this device** with its own tunnel IP, such as `10.77.0.1` on one
   machine and `10.77.0.2` on the other.
2. **My public key** generates a key if needed. Exchange public keys through a
   trusted channel; private keys stay on their originating machines.
3. **Add a peer** with the other machine's public key, tunnel IP, and reachable
   address, such as `192.168.1.11:51820`.
4. **Connect** on both machines, then **Test connection** or **Refresh status**.

Launch normally: setup, profile saving, and key generation need no administrator
access. Connect, Disconnect, and Refresh status use `sudo` and may ask for your
password; the terminal UI resumes afterward. Your account must be allowed to use
`sudo` for `ip` and `wg`.

Use arrow keys and Enter, or the menu shortcuts. Tab moves between fields;
Escape goes back. Setup is saved to `node.json`. For an existing profile, run
`./kiwimesh tui /path/to/node.json`.

Peers need a reachable UDP path and firewall rules allowing the configured port
(default `51820`). Use tunnel addresses that do not overlap existing networks.
[Configuration, CLI commands, and troubleshooting →](docs/guide.md)

## What you can do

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

## Project status

This is an early implementation. Peer key exchange is manual; automatic discovery,
NAT traversal, relays, and centralized policy are not implemented.

## Contributing and license

[Issues](https://github.com/bradlnz/kiwimesh/issues) and focused pull requests are welcome.
Read the [development guidelines](AGENTS.md) and run the checks above.

KiwiMesh is licensed under the [Apache License 2.0](LICENSE).
Third-party dependencies retain their own licenses.
