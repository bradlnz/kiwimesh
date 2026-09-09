package mesh

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testConfig() Config {
	return Config{
		Interface: "km-test", Address: "10.77.0.1", PrivateKeyFile: "node.key",
		ListenPort: 51820, MTU: 1280,
		Peers: []Peer{{PublicKey: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32))), Address: "10.77.0.2", Endpoint: "192.168.1.2:51820"}},
	}
}

func TestConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Config)
		valid  bool
	}{
		{"valid", func(c *Config) {}, true},
		{"IPv6", func(c *Config) {
			c.Address = "fd77::1"
			c.Peers[0].Address = "fd77::2"
			c.Peers[0].Endpoint = "[2001:db8::2]:51820"
		}, true},
		{"learn endpoint", func(c *Config) { c.Peers[0].Endpoint = "" }, true},
		{"unsafe interface", func(c *Config) { c.Interface = "eth0" }, false},
		{"interface injection", func(c *Config) { c.Interface = "km-a;id" }, false},
		{"missing key file", func(c *Config) { c.PrivateKeyFile = "" }, false},
		{"bad port", func(c *Config) { c.ListenPort = 65536 }, false},
		{"bad MTU", func(c *Config) { c.MTU = 1279 }, false},
		{"subnet address", func(c *Config) { c.Address = "10.77.0.1/24" }, false},
		{"loopback address", func(c *Config) { c.Address = "127.0.0.1" }, false},
		{"device-only profile", func(c *Config) { c.Peers = nil }, true},
		{"key injection", func(c *Config) { c.Peers[0].PublicKey += "\nEndpoint=x" }, false},
		{"zero key", func(c *Config) { c.Peers[0].PublicKey = base64.StdEncoding.EncodeToString(make([]byte, 32)) }, false},
		{"duplicate peer", func(c *Config) { c.Peers = append(c.Peers, c.Peers[0]) }, false},
		{"local peer address", func(c *Config) { c.Peers[0].Address = c.Address }, false},
		{"mixed families", func(c *Config) { c.Peers[0].Address = "fd77::2" }, false},
		{"mapped address", func(c *Config) { c.Peers[0].Address = "::ffff:10.77.0.2" }, false},
		{"external DNS", func(c *Config) { c.Peers[0].Endpoint = "example.com:51820" }, false},
		{"recursive endpoint", func(c *Config) { c.Peers[0].Endpoint = "10.77.0.2:51820" }, false},
		{"multicast endpoint", func(c *Config) { c.Peers[0].Endpoint = "224.0.0.1:51820" }, false},
		{"broadcast endpoint", func(c *Config) { c.Peers[0].Endpoint = "255.255.255.255:51820" }, false},
		{"unspecified endpoint", func(c *Config) { c.Peers[0].Endpoint = "0.0.0.0:51820" }, false},
		{"zero endpoint port", func(c *Config) { c.Peers[0].Endpoint = "192.168.1.2:0" }, false},
		{"keepalive overflow", func(c *Config) { c.Peers[0].Keepalive = 65536 }, false},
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

func TestConfigFile(t *testing.T) {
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
			got, err := LoadConfig(path)
			if (err == nil) != tc.valid {
				t.Fatalf("LoadConfig() = %v, want valid=%v", err, tc.valid)
			}
			if tc.valid && got.PrivateKeyFile != filepath.Join(dir, "node.key") {
				t.Fatalf("key path not relative to config: %s", got.PrivateKeyFile)
			}
		})
	}
}
