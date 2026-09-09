package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testConfig() config {
	return config{
		Interface: "km-test", Address: "10.77.0.1", PrivateKeyFile: "node.key",
		ListenPort: 51820, MTU: 1280,
		Peers: []peer{{PublicKey: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32))), Address: "10.77.0.2", Endpoint: "192.168.1.2:51820"}},
	}
}

func TestConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*config)
		valid  bool
	}{
		{"valid", func(c *config) {}, true},
		{"IPv6", func(c *config) {
			c.Address = "fd77::1"
			c.Peers[0].Address = "fd77::2"
			c.Peers[0].Endpoint = "[2001:db8::2]:51820"
		}, true},
		{"learn endpoint", func(c *config) { c.Peers[0].Endpoint = "" }, true},
		{"unsafe interface", func(c *config) { c.Interface = "eth0" }, false},
		{"interface injection", func(c *config) { c.Interface = "km-a;id" }, false},
		{"missing key file", func(c *config) { c.PrivateKeyFile = "" }, false},
		{"bad port", func(c *config) { c.ListenPort = 65536 }, false},
		{"bad MTU", func(c *config) { c.MTU = 1279 }, false},
		{"subnet address", func(c *config) { c.Address = "10.77.0.1/24" }, false},
		{"loopback address", func(c *config) { c.Address = "127.0.0.1" }, false},
		{"no peers", func(c *config) { c.Peers = nil }, false},
		{"key injection", func(c *config) { c.Peers[0].PublicKey += "\nEndpoint=x" }, false},
		{"zero key", func(c *config) { c.Peers[0].PublicKey = base64.StdEncoding.EncodeToString(make([]byte, 32)) }, false},
		{"duplicate peer", func(c *config) { c.Peers = append(c.Peers, c.Peers[0]) }, false},
		{"local peer address", func(c *config) { c.Peers[0].Address = c.Address }, false},
		{"mixed families", func(c *config) { c.Peers[0].Address = "fd77::2" }, false},
		{"mapped address", func(c *config) { c.Peers[0].Address = "::ffff:10.77.0.2" }, false},
		{"external DNS", func(c *config) { c.Peers[0].Endpoint = "example.com:51820" }, false},
		{"recursive endpoint", func(c *config) { c.Peers[0].Endpoint = "10.77.0.2:51820" }, false},
		{"multicast endpoint", func(c *config) { c.Peers[0].Endpoint = "224.0.0.1:51820" }, false},
		{"broadcast endpoint", func(c *config) { c.Peers[0].Endpoint = "255.255.255.255:51820" }, false},
		{"unspecified endpoint", func(c *config) { c.Peers[0].Endpoint = "0.0.0.0:51820" }, false},
		{"zero endpoint port", func(c *config) { c.Peers[0].Endpoint = "192.168.1.2:0" }, false},
		{"keepalive overflow", func(c *config) { c.Peers[0].Keepalive = 65536 }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig()
			tc.change(&cfg)
			if err := cfg.validate(); (err == nil) != tc.valid {
				t.Fatalf("validate() = %v, want valid=%v", err, tc.valid)
			}
		})
	}
}

func TestConfigFileAndPrivateKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "node.json")
	cfg := testConfig()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, data string
		valid      bool
	}{
		{"valid", string(data), true},
		{"unknown field", strings.Replace(string(data), `"mtu":1280`, `"mtu":1280,"typo":true`, 1), false},
		{"trailing object", string(data) + "{}", false},
		{"trailing garbage", string(data) + "!", false},
		{"oversized", string(data) + strings.Repeat(" ", 65536), false},
		{"null", "null", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := loadConfig(path)
			if (err == nil) != tc.valid {
				t.Fatalf("loadConfig() = %v, want valid=%v", err, tc.valid)
			}
			if tc.valid && got.PrivateKeyFile != filepath.Join(dir, "node.key") {
				t.Fatalf("key path not relative to config: %s", got.PrivateKeyFile)
			}
		})
	}
	keyPath := filepath.Join(dir, "node.key")
	key := cfg.Peers[0].PublicKey
	if err := os.WriteFile(keyPath, []byte(key+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readPrivateKey(keyPath); err != nil || got != key {
		t.Fatalf("readPrivateKey() = %q, %v", got, err)
	}
	if err := os.Chmod(keyPath, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivateKey(keyPath); err == nil {
		t.Fatal("accepted a world-readable private key")
	}
	if err := os.Chmod(keyPath, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte("invalid-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivateKey(keyPath); err == nil || strings.Contains(err.Error(), "invalid-secret") {
		t.Fatalf("invalid key was accepted or exposed: %v", err)
	}
}

func TestWireGuardConfig(t *testing.T) {
	cfg := testConfig()
	want := "[Interface]\nPrivateKey = private\nListenPort = 51820\n\n[Peer]\nPublicKey = " + cfg.Peers[0].PublicKey + "\nAllowedIPs = 10.77.0.2/32\nPersistentKeepalive = 0\nEndpoint = 192.168.1.2:51820\n"
	if got := cfg.wireguardConfig("private"); got != want {
		t.Fatalf("unexpected WireGuard config: %q", got)
	}
	if got := hostPrefix("fd77::2"); got != "fd77::2/128" {
		t.Fatalf("IPv6 host route = %s", got)
	}
}
