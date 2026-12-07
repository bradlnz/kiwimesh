package mesh

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

const owner = "kiwimesh"

func hostPrefix(address string) string {
	addr := netip.MustParseAddr(address) // Validated before creating a device.
	return netip.PrefixFrom(addr, addr.BitLen()).String()
}

func (cfg Config) wireguardConfig(private string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[Interface]\nPrivateKey = %s\nListenPort = %d\n", private, cfg.ListenPort)
	for _, p := range cfg.Peers {
		fmt.Fprintf(&b, "\n[Peer]\nPublicKey = %s\nAllowedIPs = %s\nPersistentKeepalive = %d\n", p.PublicKey, hostPrefix(p.Address), p.Keepalive)
		if p.Endpoint != "" {
			fmt.Fprintf(&b, "Endpoint = %s\n", p.Endpoint)
		}
	}
	return b.String()
}

// Up creates a new WireGuard interface and rolls it back if configuration fails.
func Up(cfg Config) (err error) {
	if err := cfg.validate(); err != nil {
		return err
	}
	if len(cfg.Peers) == 0 {
		return errors.New("add at least one peer before connecting")
	}
	private, err := readPrivateKey(cfg.PrivateKeyFile)
	if err != nil {
		return err
	}
	public, err := command(private, "wg", "pubkey")
	if err != nil {
		return err
	}
	for _, p := range cfg.Peers {
		if p.PublicKey == strings.TrimSpace(public) {
			return errors.New("peer public key matches the local key")
		}
	}
	if err = authorize(); err != nil {
		return err
	}
	if _, err = privilegedCommand("", "ip", "link", "add", "dev", cfg.Interface, "type", "wireguard"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_, cleanupErr := privilegedCommand("", "ip", "link", "delete", "dev", cfg.Interface)
			if cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback %s: %w", cfg.Interface, cleanupErr))
			}
		}
	}()
	if _, err = privilegedCommand("", "ip", "link", "set", "dev", cfg.Interface, "alias", owner); err != nil {
		return err
	}
	if _, err = privilegedCommand(cfg.wireguardConfig(private), "wg", "setconf", cfg.Interface, "/dev/stdin"); err != nil {
		return err
	}
	if _, err = privilegedCommand("", "ip", "address", "add", hostPrefix(cfg.Address), "dev", cfg.Interface); err != nil {
		return err
	}
	if _, err = privilegedCommand("", "ip", "link", "set", "dev", cfg.Interface, "mtu", strconv.Itoa(cfg.MTU), "up"); err != nil {
		return err
	}
	for _, p := range cfg.Peers {
		if _, err = privilegedCommand("", "ip", "route", "add", hostPrefix(p.Address), "dev", cfg.Interface); err != nil {
			return err
		}
	}
	return nil
}

func ownedInterface(name string) error {
	if !interfaceName.MatchString(name) {
		return errors.New("invalid KiwiMesh interface name")
	}
	output, err := command("", "ip", "-details", "-json", "link", "show", "dev", name)
	if err != nil {
		return err
	}
	var links []struct {
		Alias string `json:"ifalias"`
		Info  struct {
			Kind string `json:"info_kind"`
		} `json:"linkinfo"`
	}
	if err := json.Unmarshal([]byte(output), &links); err != nil {
		return err
	}
	if len(links) != 1 || links[0].Alias != owner || links[0].Info.Kind != "wireguard" {
		return errors.New("refusing to manage an interface not marked as KiwiMesh WireGuard")
	}
	return nil
}

// Down removes an interface owned by KiwiMesh, including its routes.
func Down(name string) error {
	if err := ownedInterface(name); err != nil {
		return err
	}
	if err := authorize(); err != nil {
		return err
	}
	_, err := privilegedCommand("", "ip", "link", "delete", "dev", name)
	return err
}

// Status reports WireGuard's status without revealing the private key.
func Status(name string) (string, error) {
	if err := ownedInterface(name); err != nil {
		return "", err
	}
	if err := authorize(); err != nil {
		return "", err
	}
	return privilegedCommand("", "wg", "show", name)
}

// TestPeer sends a bounded ICMP check through the selected KiwiMesh interface.
func TestPeer(name, address string) (string, error) {
	addr, err := tunnelAddress(address)
	if err != nil {
		return "", err
	}
	if err := ownedInterface(name); err != nil {
		return "", err
	}
	result, err := command("", "ping", "-n", "-c", "3", "-W", "2", "-I", name, addr.String())
	if err != nil {
		return "", fmt.Errorf("no ping reply: %w\nCheck the peer's configuration and firewall; ICMP may be blocked even when a WireGuard handshake succeeds", err)
	}
	return result, nil
}
