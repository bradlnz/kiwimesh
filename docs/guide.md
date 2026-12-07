# KiwiMesh guide

[Back to README](../README.md)

## Engineering priorities

- **Independent operation:** coordination, identity, discovery, and any relay or
  NAT traversal services must run on operator-controlled infrastructure. No
  required SaaS accounts, hosted identity providers, public discovery services,
  external DNS services, or telemetry endpoints. Support operation on private
  networks without internet access.
- **Clean code:** small, cohesive packages; clear names; explicit control flow and
  errors. Introduce interfaces only when a concrete consumer needs them.
- **Minimal scope:** build for current requirements. Reuse the standard library
  and existing code before adding dependencies or abstractions.
- **Performance:** measure throughput, latency, allocations, and resource use on
  representative workloads. Keep blocking work out of packet processing and bound
  queues and concurrency. Optimize measured bottlenecks.
- **Security and correctness:** use established cryptography, validate untrusted
  input, and test authentication and network failure behavior.

## Connect two machines with the CLI

Build with Go 1.26 or newer on each machine:

```sh
go build -o kiwimesh .
./kiwimesh keygen node.key
```

Key generation writes a new private key with mode `0600`, refuses to overwrite an
existing file, and prints only the public key. Exchange public keys through a
trusted channel. Anyone holding a configured peer's private key has that peer's
access; keep private keys on their originating machines.

For this example, machine A is reachable at `192.168.1.10` and machine B at
`192.168.1.11`. Replace these with your own reachable addresses, and choose tunnel
addresses that do not overlap your existing networks. Permit inbound UDP port
51820 between the machines in your firewall, along with the desired tunnel traffic.
KiwiMesh does not change firewall rules.

On A, save `node.json` next to `node.key`, replacing `B_PUBLIC_KEY`:

```json
{
  "interface": "km-mesh",
  "address": "10.77.0.1",
  "private_key_file": "node.key",
  "peers": [{
    "public_key": "B_PUBLIC_KEY",
    "address": "10.77.0.2",
    "endpoint": "192.168.1.11:51820"
  }]
}
```

On B, save `node.json` next to its own `node.key`, replacing `A_PUBLIC_KEY`:

```json
{
  "interface": "km-mesh",
  "address": "10.77.0.2",
  "private_key_file": "node.key",
  "peers": [{
    "public_key": "A_PUBLIC_KEY",
    "address": "10.77.0.1",
    "endpoint": "192.168.1.10:51820"
  }]
}
```

On both machines:

```sh
./kiwimesh up node.json
./kiwimesh status km-mesh
```

From A, run `ping 10.77.0.2`. A successful `up` means the local interface is
configured; ping and the latest handshake in `status` verify peer connectivity.
Stop with `./kiwimesh down km-mesh`. To change peers, stop the interface, edit
the configuration, and bring it up again. KiwiMesh uses `sudo` to authorize tunnel
setup, teardown, and WireGuard status when running as a normal user. Interfaces
persist until stopped or the machine reboots.

## Terminal interface

Run `./kiwimesh` to open `node.json` in the current directory, or
`./kiwimesh tui /path/to/node.json` to choose a profile. A missing profile
starts a new setup; malformed profiles are reported without overwriting them.
Use a terminal at least 80 columns wide and 24 rows high.

Setup, profile saves, and key generation run as your normal user. Connect,
Disconnect, and Refresh status temporarily restore the terminal for `sudo`
authorization, then resume the UI. Only the required `ip` and `wg` commands run
with administrator privileges. Your account needs permission to run these tools
through sudo; no sudoers changes or file capabilities are installed by KiwiMesh.
Authentication can wait up to two minutes; cancelling or failing it does not
start network changes. Profiles and keys created by a previous root launch may
need their ownership corrected by an administrator before normal-user access.

| Key | Action |
| --- | --- |
| `1` | Set this device's tunnel address, interface, key path, port, and MTU |
| `2` | Show the public key, generating a private key only if none exists |
| `3` | Add a peer with its public key, tunnel address, and reachable IP:port |
| `4` | Edit or remove an existing peer |
| `s` | Validate and save the profile |
| `c` | Save the profile and connect |
| `t` | Select a peer and test traffic through the tunnel |
| `r` | Refresh interface status and WireGuard handshakes |
| `d` | Disconnect the configured interface |
| `q` | Quit, checking for unsaved draft changes |

Arrow keys and Enter also select actions. Tab moves between fields or the menu
and status pane; Shift+Tab moves backward through forms. Escape goes back.
Public keys and endpoints can be pasted into fields. Select text using your
terminal's normal selection controls to copy a public key.

Device and peer forms update a draft. Save writes a validated profile atomically;
Connect saves it before starting the tunnel. A profile can be saved before adding
peers, but connecting requires at least one. Generate your key with `2` before
connecting. Existing key files are never replaced by this action.

Disconnect before changing a running tunnel's configuration, especially its
interface name. Save and Connect use the currently edited profile; editing a
profile alone does not change a running tunnel. If connection fails, the saved
profile remains available for correction and retry. Quitting leaves tunnels up.

Long operations run one at a time; input waits until they complete or fail, so a
second action cannot interrupt configuration halfway through. Most command steps
have a ten-second timeout. This UI invokes local tools only: `sudo`, `ip`, `wg`, and
`ping` for connection checks. A firewall blocking ICMP can prevent a ping response
even when the peer has completed an authenticated handshake.

## Configuration rules

- Interface names start with `km-` and are at most 15 characters. Existing
  interfaces are never replaced. Teardown requires KiwiMesh's interface marker and
  the WireGuard device type.
- Each node has one IPv4 or IPv6 tunnel address. Peers use the same tunnel address
  family, unique addresses, and unique public keys. Each peer gets only its own
  `/32` or `/128` route and WireGuard allowed address. Add peers to the array to
  configure more direct connections; every participant must configure its peers.
- Endpoints use literal IP addresses and ports (`192.168.1.11:51820` or
  `[2001:db8::11]:51820`), so DNS is unnecessary. The underlay may use a different
  address family from the tunnel. An omitted endpoint is learned from an
  authenticated incoming handshake; at least one side must know how to reach the
  other. Endpoints cannot be tunnel addresses.
- `listen_port` defaults to `51820`. `mtu` defaults to `1280` and accepts
  `1280–9000`; tune it for the underlying path, allowing room for encapsulation.
  A peer's `keepalive` defaults to `0` (disabled). Set it to `25` seconds when an
  existing NAT mapping needs to remain open. This does not provide NAT traversal.
- Private key paths resolve relative to the configuration file. Group-readable or
  world-readable key files are rejected. Keys are passed to `wg` through standard
  input, and status hides the private key even if `WG_HIDE_KEYS=never` is set.
- Invalid configuration is rejected before creating an interface. Setup failure
  removes the newly created interface and its routes; existing conflicting routes
  remain intact. Keep configuration files under trusted administrative control.

## Checks and performance

```sh
go test ./...
go vet ./...
go build -o kiwimesh .
bash scripts/check-connectivity.sh
```

The integration check requires Bash, iproute2, wireguard-tools, ping, and util-linux
with permission to create user, mount, and network namespaces. It creates two
isolated network stacks connected by a veth pair, leaving the host's network
configuration alone. It checks IPv4/IPv6 connectivity, rejection of an untrusted
key, key-file protection, route-conflict rollback, interface ownership, teardown,
and full-MTU packets. Expected failure cases print errors before the PASS lines.

Ping reports latency. When `iperf3` is installed, the same check compares direct
veth TCP throughput with encrypted IPv4 and IPv6 tunnel throughput using one
stream, a one-second warmup, and a three-second measurement. These are local smoke
measurements; use longer runs between real machines before making capacity claims.

Initial local run on 2026-09-09: Intel Core i5-8350U, Linux `7.1.9-arch1-2`,
wireguard-tools `1.0.20260223`, iperf `3.21+`, tunnel MTU 1280, IPv4 underlay.
Receiver throughput from one run (not repeated medians):

| Path | TCP throughput |
| --- | ---: |
| Direct veth | 17.9 Gbit/s |
| WireGuard, IPv4 tunnel | 1.36 Gbit/s |
| WireGuard, IPv6 tunnel | 1.31 Gbit/s |

## Current scope

Peer provisioning is manual, and peers need a reachable UDP path. Automatic
discovery, enrollment, NAT traversal, relays, access policies beyond peer address
binding, subnet routes, DNS, service installation, and a web UI are not implemented.
An authenticated peer can reach services exposed on your tunnel address, subject
to your host firewall. This is an initial implementation, not a security-audited
replacement for a deployed mesh platform. KiwiMesh is licensed under the [Apache License 2.0](../LICENSE).

## Source layout

- `main.go`: CLI dispatch and default TUI entry point.
- `internal/mesh/config.go`: profile parsing, validation, and atomic persistence.
- `internal/mesh/keys.go`: private key files and public key derivation.
- `internal/mesh/wireguard.go`: tunnel lifecycle, status, and connectivity checks.
- `internal/mesh/command.go`: bounded execution of local networking tools.
- `internal/tui/tui.go`: terminal layout and event loop.
- `internal/tui/forms.go`: device and peer editing.
- `internal/tui/actions.go`: menu actions and background work.
- `scripts/check-connectivity.sh`: isolated network integration check.

The TUI uses tview and tcell; versions and checksums are pinned in `go.mod` and
`go.sum`. Building initially needs these modules downloaded, or an already
populated module cache. Running KiwiMesh needs no external providers or internet
access when connecting machines on a private network.

Run `go test -race ./...` when changing the UI worker or other concurrent code.
