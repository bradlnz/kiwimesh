package tui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"kiwimesh/internal/mesh"
)

func TestSetupAndSave(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "node.json")
	u, err := newUI(profile)
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	u.app.SetScreen(screen)
	screen.SetSize(80, 24)
	done := make(chan error, 1)
	go func() { done <- u.app.Run() }()
	t.Cleanup(func() {
		u.app.Stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("TUI did not stop")
		}
	})
	wait := func(label string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			var ok bool
			u.app.QueueUpdate(func() { ok = ready() })
			if ok {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", label)
	}
	event := func(key tcell.Key, r rune) { u.app.QueueEvent(tcell.NewEventKey(key, r, tcell.ModNone)) }
	input := func(label, value string) {
		t.Helper()
		wait(label, func() bool {
			f, ok := u.app.GetFocus().(*tview.InputField)
			return ok && f.GetLabel() == label
		})
		u.app.QueueUpdate(func() { u.app.GetFocus().(*tview.InputField).SetText(value) })
		event(tcell.KeyTab, 0)
	}
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	event(tcell.KeyRune, '3')
	input("Peer tunnel IP", "10.77.0.2")
	input("Peer public key", key)
	input("Reachable IP:port", "192.168.1.11:51820")
	input("Keepalive seconds", "0")
	wait("Use peer button", func() bool {
		button, ok := u.app.GetFocus().(*tview.Button)
		return ok && button.GetLabel() == "Use peer"
	})
	event(tcell.KeyEnter, 0)
	wait("draft peer", func() bool { return len(u.cfg.Peers) == 1 && u.dirty })
	event(tcell.KeyRune, 's')
	wait("saved profile", func() bool { return !u.busy && !u.dirty })
	loaded, err := mesh.LoadConfig(profile)
	if err != nil || len(loaded.Peers) != 1 || loaded.Peers[0].PublicKey != key {
		t.Fatalf("TUI did not save peer setup: %#v, %v", loaded, err)
	}
	u.app.QueueUpdate(func() {
		u.networkWork("Authorization", func() (string, error) { return "Terminal restored", nil }, false)
	})
	wait("resume after authorization", func() bool {
		return !u.busy && strings.Contains(u.details.GetText(false), "Terminal restored")
	})
	// Exercise the worker error path without changing the host network.
	u.app.QueueUpdate(func() { u.cfg.Interface = "eth0"; u.dirty = true })
	event(tcell.KeyRune, 's')
	wait("validation error", func() bool {
		return !u.busy && strings.Contains(u.details.GetText(false), "Save profile failed")
	})
	loaded, err = mesh.LoadConfig(profile)
	if err != nil || loaded.Interface != "km-mesh" {
		t.Fatal("failed TUI save replaced valid profile")
	}
	event(tcell.KeyRune, 'q')
	wait("discard prompt", func() bool {
		_, front := u.pages.GetFrontPage()
		_, ok := front.(*tview.Modal)
		return ok
	})
	event(tcell.KeyEscape, 0)
	wait("back to menu", func() bool { return u.menu.HasFocus() })
	// Drawing a small terminal must remain safe and give usable feedback.
	screen.SetSize(60, 15)
	u.app.QueueUpdateDraw(func() {})
	wait("small terminal guard", func() bool { return u.small })
}

func TestMalformedProfileIsNotReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.json")
	if err := os.WriteFile(path, []byte("not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := newUI(path); err == nil {
		t.Fatal("opened an invalid profile as a new setup")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "not-json" {
		t.Fatal("opening the TUI changed a malformed profile")
	}
}
