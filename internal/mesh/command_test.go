package mesh

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnprivilegedTunnelControls(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("exercises normal-user authorization; namespace checks cover root")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "commands")
	config := filepath.Join(dir, "wireguard.conf")
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("KIWI_TEST_LOG", log)
	t.Setenv("KIWI_TEST_CONFIG", config)
	t.Setenv("KIWI_TEST_KEY", key)
	tools := map[string]string{
		"sudo": `#!/bin/sh
echo "sudo $*" >> "$KIWI_TEST_LOG"
if [ "$1" = -v ]; then exit "${KIWI_TEST_DENY:-0}"; fi
[ "$1" = -n ] && [ "$2" = -- ] || exit 90
shift 2
export KIWI_TEST_ELEVATED=1
exec "$@"
`,
		"ip": `#!/bin/sh
echo "ip $*" >> "$KIWI_TEST_LOG"
if [ "$1" = -details ]; then
  printf '[{"ifalias":"%s","linkinfo":{"info_kind":"wireguard"}}]\n' "${KIWI_TEST_OWNER:-kiwimesh}"
  exit 0
fi
[ "$KIWI_TEST_ELEVATED" = 1 ] || exit 91
if [ "$1" = route ] && [ "$KIWI_TEST_FAIL" = route ]; then exit 1; fi
`,
		"wg": `#!/bin/sh
echo "wg $*" >> "$KIWI_TEST_LOG"
case "$1" in
  genkey) printf '%s\n' "$KIWI_TEST_KEY" ;;
  pubkey) cat >/dev/null; printf '%s\n' "$KIWI_TEST_KEY" ;;
  setconf)
    [ "$KIWI_TEST_ELEVATED" = 1 ] || exit 92
    cat > "$KIWI_TEST_CONFIG"
    if [ "$KIWI_TEST_FAIL" = setconf ]; then cat "$KIWI_TEST_CONFIG" >&2; exit 1; fi
    ;;
  show)
    [ "$KIWI_TEST_ELEVATED" = 1 ] && [ "$WG_HIDE_KEYS" = always ] || exit 93
    printf 'latest handshake: now\n'
    ;;
esac
`,
	}
	for name, script := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	cfg := testConfig()
	cfg.PrivateKeyFile = filepath.Join(dir, "node.key")
	var public strings.Builder
	if err := Keygen(cfg.PrivateKeyFile, &public); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(log), "sudo") {
		t.Fatal("key generation requested elevation")
	}
	for _, failure := range []string{"denied", "setconf", "route", ""} {
		t.Run(failure, func(t *testing.T) {
			if err := os.WriteFile(log, nil, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("KIWI_TEST_FAIL", failure)
			if failure == "denied" {
				t.Setenv("KIWI_TEST_DENY", "1")
			}
			err := Up(cfg)
			if (err != nil) != (failure != "") {
				t.Fatalf("Up() = %v", err)
			}
			calls := read(log)
			if strings.Contains(calls, key) || (err != nil && strings.Contains(err.Error(), key)) {
				t.Fatal("private key leaked into arguments or error")
			}
			if failure == "denied" {
				if strings.Contains(calls, "ip ") {
					t.Fatal("changed the network after authorization was denied")
				}
				return
			}
			if read(config) != cfg.wireguardConfig(key) {
				t.Fatal("elevated wg did not receive configuration on stdin")
			}
			if failure != "" && !strings.Contains(calls, "sudo -n -- ip link delete dev km-test") {
				t.Fatal("failed setup did not roll back with elevation")
			}
		})
	}
	t.Setenv("WG_HIDE_KEYS", "never")
	if status, err := Status(cfg.Interface); err != nil || !strings.Contains(status, "handshake") {
		t.Fatalf("Status() = %q, %v", status, err)
	}
	if err := Down(cfg.Interface); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KIWI_TEST_OWNER", "another-app")
	if err := os.WriteFile(log, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Down(cfg.Interface); err == nil || strings.Contains(read(log), "sudo") {
		t.Fatal("requested elevation for an unowned interface")
	}
}
