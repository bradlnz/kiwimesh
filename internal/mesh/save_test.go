package mesh

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestProfileSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.json")
	cfg := testConfig()
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PrivateKeyFile = filepath.Join(filepath.Dir(path), cfg.PrivateKeyFile)
	if !reflect.DeepEqual(loaded, cfg) {
		t.Fatalf("profile did not round trip: %#v", loaded)
	}
	if err := SaveConfig(path, loaded); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadConfig(path)
	if err != nil || reloaded.PrivateKeyFile != loaded.PrivateKeyFile {
		t.Fatalf("save/load changed key path: %#v, %v", reloaded, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Interface = "eth0"
	if err := SaveConfig(path, cfg); err == nil {
		t.Fatal("saved an invalid profile")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed save changed the existing profile")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("profile is not owner-only")
	}
	cfg = testConfig()
	cfg.Peers = nil
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatalf("could not save initial device setup: %v", err)
	}
	if _, err := LoadConfig(path); err != nil {
		t.Fatalf("could not reopen initial setup: %v", err)
	}
	if err := Up(cfg); err == nil {
		t.Fatal("connected without peers")
	}
	before, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PrivateKeyFile = filepath.Base(path)
	if err := SaveConfig(path, cfg); err == nil {
		t.Fatal("allowed the profile to replace its own private key")
	}
	after, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("conflicting key path changed the existing file")
	}
}
