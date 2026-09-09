package mesh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateKeyProtection(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "node.key")
	key := testConfig().Peers[0].PublicKey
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
