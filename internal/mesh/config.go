package mesh

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
)

var interfaceName = regexp.MustCompile(`^km-[a-zA-Z0-9_-]{1,12}$`)

// Config describes one local device and its directly connected peers.
type Config struct {
	Interface      string `json:"interface"`
	Address        string `json:"address"`
	PrivateKeyFile string `json:"private_key_file"`
	ListenPort     int    `json:"listen_port"`
	MTU            int    `json:"mtu"`
	Peers          []Peer `json:"peers"`
}

// Peer binds an authenticated public key to one tunnel address.
type Peer struct {
	PublicKey string `json:"public_key"`
	Address   string `json:"address"`
	Endpoint  string `json:"endpoint"`
	Keepalive int    `json:"keepalive"`
}

// LoadConfig reads and validates a profile and resolves its private key path.
func LoadConfig(path string) (Config, error) {
	cfg := Config{ListenPort: 51820, MTU: 1280}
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
	cfg.PrivateKeyFile, err = filepath.Abs(cfg.PrivateKeyFile)
	return cfg, err
}

// SaveConfig atomically replaces a validated profile without exposing partial writes.
// Relative private key paths are interpreted relative to the profile, as in LoadConfig.
func SaveConfig(path string, cfg Config) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	profilePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	keyPath := cfg.PrivateKeyFile
	if !filepath.IsAbs(keyPath) {
		keyPath = filepath.Join(filepath.Dir(profilePath), keyPath)
	}
	profileInfo, profileErr := os.Stat(profilePath)
	keyInfo, keyErr := os.Stat(keyPath)
	if filepath.Clean(keyPath) == profilePath ||
		(profileErr == nil && keyErr == nil && os.SameFile(profileInfo, keyInfo)) {
		return errors.New("profile and private key must be different files")
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > 65536 {
		return errors.New("configuration exceeds 64 KiB")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".kiwimesh-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	err = errors.Join(writeErr, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func tunnelAddress(value string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(value)
	if err != nil || !addr.IsGlobalUnicast() || addr.Is4In6() || addr.Zone() != "" {
		return netip.Addr{}, errors.New("tunnel address must be a unicast IPv4 or IPv6 address without a prefix or zone")
	}
	return addr, nil
}

func (cfg Config) validate() error {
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
