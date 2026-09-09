package mesh

import "testing"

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
