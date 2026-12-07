// Package tui provides the interactive setup and tunnel controls.
package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"kiwimesh/internal/mesh"
)

type ui struct {
	app     *tview.Application
	pages   *tview.Pages
	menu    *tview.List
	details *tview.TextView
	profile string
	cfg     mesh.Config
	busy    bool
	dirty   bool
	small   bool
}

// Run opens a profile, or starts an unsaved setup when the file does not exist.
func Run(path string) error {
	u, err := newUI(path)
	if err != nil {
		return err
	}
	return u.app.Run()
}

func newUI(path string) (*ui, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	cfg, err := mesh.LoadConfig(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("open profile: %w", err)
		}
		cfg = mesh.Config{Interface: "km-mesh", Address: "10.77.0.1",
			PrivateKeyFile: filepath.Join(filepath.Dir(path), "node.key"), ListenPort: 51820, MTU: 1280}
	}
	u := &ui{app: tview.NewApplication(), pages: tview.NewPages(),
		menu: tview.NewList().ShowSecondaryText(false), details: tview.NewTextView().SetWrap(true),
		profile: path, cfg: cfg}
	u.menu.SetBorder(true).SetTitle(" Actions ").SetBorderColor(tcell.ColorMediumPurple)
	u.details.SetBorder(true).SetTitle(" Device & status ").SetBorderColor(tcell.ColorMediumPurple)
	u.menu.SetSelectedBackgroundColor(tcell.ColorMediumPurple).SetSelectedTextColor(tcell.ColorBlack)
	u.menu.AddItem("Set up this device", "", '1', u.deviceForm).
		AddItem("My public key", "", '2', u.publicKey).
		AddItem("Add a peer", "", '3', func() { u.peerForm(-1) }).
		AddItem("Edit / remove peers", "", '4', u.peerList).
		AddItem("Save profile", "", 's', u.save).
		AddItem("Connect", "", 'c', u.connect).
		AddItem("Test connection", "", 't', u.testPeer).
		AddItem("Refresh status", "", 'r', u.status).
		AddItem("Disconnect", "", 'd', u.disconnect).
		AddItem("Quit", "", 'q', u.quit)
	header := tview.NewTextView().SetText(" KiwiMesh · private networking\n Profile: " + path)
	header.SetTextColor(tcell.ColorAqua)
	footer := tview.NewTextView().SetText(" ↑↓ / shortcuts: choose   Enter: open   Tab: focus   Esc: back   Ctrl+C: quit")
	body := tview.NewFlex().AddItem(u.menu, 30, 0, true).AddItem(u.details, 0, 1, false)
	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 2, 0, false).AddItem(body, 0, 1, true).AddItem(footer, 1, 0, false)
	u.pages.AddPage("main", root, true, true)
	u.app.SetRoot(u.pages, true).EnablePaste(true).SetFocus(u.menu)
	u.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		width, height := screen.Size()
		u.small = width < 80 || height < 24
		_, front := u.pages.GetFrontPage()
		if _, modal := front.(*tview.Modal); modal {
			return false
		}
		if u.small {
			screen.Clear()
			tview.Print(screen, "Resize to 80×24 or larger. Ctrl+C quits.", 0, height/2, width, tview.AlignCenter, tcell.ColorWhite)
		}
		return u.small
	})
	u.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if u.busy {
			return nil // Finish or roll back the bounded operation before accepting another action.
		}
		if event.Key() == tcell.KeyCtrlC {
			u.quit()
			return nil
		}
		_, front := u.pages.GetFrontPage()
		_, modal := front.(*tview.Modal)
		if u.small && !modal {
			return nil
		}
		if name, _ := u.pages.GetFrontPage(); name == "main" && event.Key() == tcell.KeyTab {
			if u.menu.HasFocus() {
				u.app.SetFocus(u.details)
			} else {
				u.app.SetFocus(u.menu)
			}
			return nil
		}
		if event.Key() == tcell.KeyEscape {
			u.closeDialog()
			return nil
		}
		return event
	})
	u.summary("Set up this device, generate its public key, then add a peer.\n\nExchange public keys through a trusted channel. Use different tunnel IPs on each device.\n\nConnect saves the profile and starts the tunnel. Tunnel controls request administrator authorization when needed; setup and keys stay owned by your user.")
	return u, nil
}
