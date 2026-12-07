package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rivo/tview"

	"kiwimesh/internal/mesh"
)

func (u *ui) summary(message string) {
	u.details.SetText(fmt.Sprintf("Interface: %s\nTunnel IP: %s\nPeers: %d\n\n%s", u.cfg.Interface, u.cfg.Address, len(u.cfg.Peers), message)).ScrollToBeginning()
}

// Only one worker runs at a time; all widget and draft updates stay on the UI loop.
func (u *ui) work(label string, task func() (string, error), saved bool) {
	if u.busy {
		return
	}
	u.busy = true
	u.summary(label + "… Please wait.")
	go func() {
		message, err := task()
		u.app.QueueUpdateDraw(func() {
			u.busy = false
			if err != nil {
				u.summary(label + " failed:\n\n" + err.Error())
				return
			}
			if saved {
				u.dirty = false
			}
			u.summary(message)
		})
	}()
}

func (u *ui) networkWork(label string, task func() (string, error), saved bool) {
	u.work(label, func() (message string, err error) {
		if !u.app.Suspend(func() { message, err = task() }) {
			return "", errors.New("could not restore the terminal for administrator authorization")
		}
		return message, err
	}, saved)
}

func (u *ui) publicKey() {
	path := u.cfg.PrivateKeyFile
	u.work("Read public key", func() (string, error) {
		key, err := mesh.PublicKey(path)
		if errors.Is(err, os.ErrNotExist) {
			var out bytes.Buffer
			err = mesh.Keygen(path, &out)
			key = strings.TrimSpace(out.String())
		}
		return "Your PUBLIC key (share with peers):\n\n" + key + "\n\nPrivate key stays in:\n" + path, err
	}, false)
}

func (u *ui) save() {
	cfg := u.cfg
	u.work("Save profile", func() (string, error) {
		return "Profile saved. Connect to apply it; disconnect an existing tunnel before changing its configuration.", mesh.SaveConfig(u.profile, cfg)
	}, true)
}

func (u *ui) connect() {
	cfg := u.cfg
	u.networkWork("Connect", func() (string, error) {
		if err := mesh.SaveConfig(u.profile, cfg); err != nil {
			return "", err
		}
		if err := mesh.Up(cfg); err != nil {
			return "", fmt.Errorf("profile saved, but tunnel setup failed: %w\n\nGenerate your key first. If the tunnel is already running, disconnect before reconnecting", err)
		}
		return "Tunnel configured. Choose Test connection to check a peer, or Refresh status to inspect handshakes.\n\nQuitting KiwiMesh leaves the tunnel running.", nil
	}, true)
}

func (u *ui) status() {
	name := u.cfg.Interface
	u.networkWork("Read status", func() (string, error) { return mesh.Status(name) }, false)
}

func (u *ui) disconnect() {
	name := u.cfg.Interface
	u.networkWork("Disconnect", func() (string, error) {
		return "Tunnel disconnected. Your saved profile and keys are kept.", mesh.Down(name)
	}, false)
}

func (u *ui) testPeer() {
	if len(u.cfg.Peers) == 0 {
		u.summary("Add a peer and connect before testing the tunnel.")
		return
	}
	list := tview.NewList()
	for _, peer := range u.cfg.Peers {
		list.AddItem(peer.Address, peer.Endpoint, 0, func() {
			u.closeDialog()
			name := u.cfg.Interface
			u.work("Test connection", func() (string, error) { return mesh.TestPeer(name, peer.Address) }, false)
		})
	}
	list.AddItem("Back", "", 0, u.closeDialog)
	u.dialog("Choose a peer to test", list)
}

func (u *ui) quit() {
	if !u.dirty {
		u.app.Stop()
		return
	}
	modal := tview.NewModal().SetText("Discard unsaved setup changes and quit? Any running tunnel will stay up.").
		AddButtons([]string{"Keep editing", "Discard and quit"}).
		SetDoneFunc(func(button int, _ string) {
			if button == 1 {
				u.app.Stop()
			} else {
				u.closeDialog()
			}
		})
	u.pages.AddPage("dialog", modal, true, true)
	u.app.SetFocus(modal)
}
