// KiwiMesh manages directly connected WireGuard peers on Linux.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const owner = "kiwimesh"

var interfaceName = regexp.MustCompile(`^km-[a-zA-Z0-9_-]{1,12}$`)

type config struct {
	Interface      string `json:"interface"`
	Address        string `json:"address"`
	PrivateKeyFile string `json:"private_key_file"`
	ListenPort     int    `json:"listen_port"`
	MTU            int    `json:"mtu"`
	Peers          []peer `json:"peers"`
}

type peer struct {
	PublicKey string `json:"public_key"`
	Address   string `json:"address"`
	Endpoint  string `json:"endpoint"`
	Keepalive int    `json:"keepalive"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kiwimesh:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	const usage = "usage: kiwimesh keygen FILE | up CONFIG.json | down INTERFACE | status INTERFACE"
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) != 2 {
		return errors.New(usage)
	}
	if runtime.GOOS != "linux" {
		return errors.New("this version requires Linux")
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1], out)
	case "up":
		cfg, err := loadConfig(args[1])
		if err != nil {
			return err
		}
		return up(cfg)
	case "down", "status":
		if err := ownedInterface(args[1]); err != nil {
			return err
		}
		if args[0] == "down" {
			_, err := command("", "ip", "link", "delete", "dev", args[1])
			return err
		}
		status, err := command("", "wg", "show", args[1])
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, status)
		return err
	default:
		return errors.New(usage)
	}
}

// Commands only configure the tunnel; packet processing stays in the kernel.
func command(input, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "WG_HIDE_KEYS=always", "WG_COLOR_MODE=never")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		// A tool may echo rejected configuration containing a private key.
		if input == "" && stderr.Len() > 0 {
			return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(output), nil
}

func validKey(key string) bool {
	decoded, err := base64.StdEncoding.Strict().DecodeString(key)
	return err == nil && len(key) == 44 && len(decoded) == 32 && !bytes.Equal(decoded, make([]byte, 32))
}

func keygen(path string, out io.Writer) error {
	private, err := command("", "wg", "genkey")
	if err != nil {
		return err
	}
	if !validKey(strings.TrimSpace(private)) {
		return errors.New("wg returned an invalid private key")
	}
	public, err := command(private, "wg", "pubkey")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(f, private)
	err = errors.Join(writeErr, f.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	_, err = io.WriteString(out, public)
	return err
}

func loadConfig(path string) (config, error) {
	cfg := config{ListenPort: 51820, MTU: 1280}
	f, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return cfg, err
	}
	if len(data) > 65536 {
		return cfg, errors.New("configuration exceeds 64 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("configuration: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return cfg, errors.New("configuration must contain exactly one JSON object")
	}
	if err := cfg.validate(); err != nil {
		return cfg, err
	}
	if !filepath.IsAbs(cfg.PrivateKeyFile) {
		cfg.PrivateKeyFile = filepath.Join(filepath.Dir(path), cfg.PrivateKeyFile)
	}
	return cfg, nil
}

func tunnelAddress(value string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(value)
	if err != nil || !addr.IsGlobalUnicast() || addr.Is4In6() || addr.Zone() != "" {
		return netip.Addr{}, errors.New("tunnel address must be a unicast IPv4 or IPv6 address without a prefix or zone")
	}
	return addr, nil
}

func (cfg config) validate() error {
	if !interfaceName.MatchString(cfg.Interface) {
		return errors.New("interface must start with km- and contain 4–15 letters, digits, underscores, or hyphens")
	}
	local, err := tunnelAddress(cfg.Address)
	if err != nil {
		return fmt.Errorf("local address: %w", err)
	}
	if cfg.PrivateKeyFile == "" || cfg.ListenPort < 1 || cfg.ListenPort > 65535 || cfg.MTU < 1280 || cfg.MTU > 9000 {
		return errors.New("private_key_file is required; listen_port must be 1–65535 and mtu 1280–9000")
	}
	if len(cfg.Peers) == 0 {
		return errors.New("at least one peer is required")
	}
	addresses := map[netip.Addr]bool{local: true}
	keys := make(map[string]bool)
	for i, p := range cfg.Peers {
		addr, err := tunnelAddress(p.Address)
		if err != nil || addr.Is4() != local.Is4() || addresses[addr] {
			return fmt.Errorf("peer %d: address must be unique and use the local address family", i+1)
		}
		if !validKey(p.PublicKey) || keys[p.PublicKey] {
			return fmt.Errorf("peer %d: public_key must be a unique nonzero 32-byte base64 key", i+1)
		}
		if p.Keepalive < 0 || p.Keepalive > 65535 {
			return fmt.Errorf("peer %d: keepalive must be 0–65535 seconds", i+1)
		}
		addresses[addr], keys[p.PublicKey] = true, true
	}
	for i, p := range cfg.Peers {
		if p.Endpoint == "" {
			continue // A listening peer learns the endpoint after an authenticated handshake.
		}
		endpoint, err := netip.ParseAddrPort(p.Endpoint)
		addr := endpoint.Addr()
		if err != nil || endpoint.Port() == 0 || (!addr.IsGlobalUnicast() && !addr.IsLoopback()) ||
			addr.Is4In6() || addr.Zone() != "" || addresses[addr] {
			return fmt.Errorf("peer %d: endpoint must be a literal unicast IP:port outside the tunnel addresses", i+1)
		}
	}
	return nil
}

func readPrivateKey(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("private key must be a regular file accessible only by its owner (chmod 600)")
	}
	data, err := io.ReadAll(io.LimitReader(f, 129))
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if len(data) > 128 || !validKey(key) {
		return "", errors.New("invalid private key file")
	}
	return key, nil
}

func hostPrefix(address string) string {
	addr := netip.MustParseAddr(address) // Validated before creating a device.
	return netip.PrefixFrom(addr, addr.BitLen()).String()
}

func (cfg config) wireguardConfig(private string) string {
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

func up(cfg config) (err error) {
	if err := cfg.validate(); err != nil {
		return err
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
	if _, err = command("", "ip", "link", "add", "dev", cfg.Interface, "type", "wireguard"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_, cleanupErr := command("", "ip", "link", "delete", "dev", cfg.Interface)
			if cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback %s: %w", cfg.Interface, cleanupErr))
			}
		}
	}()
	if _, err = command("", "ip", "link", "set", "dev", cfg.Interface, "alias", owner); err != nil {
		return err
	}
	if _, err = command(cfg.wireguardConfig(private), "wg", "setconf", cfg.Interface, "/dev/stdin"); err != nil {
		return err
	}
	if _, err = command("", "ip", "address", "add", hostPrefix(cfg.Address), "dev", cfg.Interface); err != nil {
		return err
	}
	if _, err = command("", "ip", "link", "set", "dev", cfg.Interface, "mtu", strconv.Itoa(cfg.MTU), "up"); err != nil {
		return err
	}
	for _, p := range cfg.Peers {
		if _, err = command("", "ip", "route", "add", hostPrefix(p.Address), "dev", cfg.Interface); err != nil {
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
