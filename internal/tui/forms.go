package tui

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"kiwimesh/internal/mesh"
)

func (u *ui) closeDialog() {
	u.pages.RemovePage("dialog")
	u.app.SetFocus(u.menu)
}

func (u *ui) dialog(title string, content tview.Primitive) {
	frame := tview.NewFrame(content).SetBorders(0, 0, 0, 0, 1, 1)
	frame.SetBorder(true).SetTitle(" " + title + " ").SetBorderColor(tcell.ColorMediumPurple)
	column := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).AddItem(frame, 20, 0, true).AddItem(nil, 0, 1, false)
	row := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(column, 76, 0, true).AddItem(nil, 0, 1, false)
	u.pages.AddPage("dialog", row, true, true)
	u.app.SetFocus(content)
}

func field(form *tview.Form, label, value string) *tview.InputField {
	input := tview.NewInputField().SetLabel(label).SetText(value).SetFieldWidth(0)
	form.AddFormItem(input)
	return input
}

func (u *ui) deviceForm() {
	form := tview.NewForm().SetItemPadding(1).SetCancelFunc(u.closeDialog)
	name := field(form, "Interface", u.cfg.Interface)
	address := field(form, "My tunnel IP", u.cfg.Address)
	key := field(form, "Private key file", u.cfg.PrivateKeyFile)
	port := field(form, "UDP listen port", strconv.Itoa(u.cfg.ListenPort))
	mtu := field(form, "MTU", strconv.Itoa(u.cfg.MTU))
	form.AddButton("Use settings", func() {
		p, err := strconv.Atoi(port.GetText())
		m, mtuErr := strconv.Atoi(mtu.GetText())
		if err != nil || mtuErr != nil || p < 1 || p > 65535 || m < 1280 || m > 9000 {
			form.SetTitle("Port: 1–65535; MTU: 1280–9000").SetBorder(true)
			return
		}
		keyPath := strings.TrimSpace(key.GetText())
		if keyPath != "" && !filepath.IsAbs(keyPath) {
			keyPath = filepath.Join(filepath.Dir(u.profile), keyPath)
		}
		u.cfg.Interface, u.cfg.Address = strings.TrimSpace(name.GetText()), strings.TrimSpace(address.GetText())
		u.cfg.PrivateKeyFile, u.cfg.ListenPort, u.cfg.MTU = keyPath, p, m
		u.dirty = true
		u.closeDialog()
		u.summary("Device settings updated in the draft. Use My public key, add your peers, then Save profile or Connect.")
	}).AddButton("Cancel", u.closeDialog)
	u.dialog("This device", form)
}

func (u *ui) peerList() {
	if len(u.cfg.Peers) == 0 {
		u.summary("No peers yet. Choose Add a peer and paste the other device's public key.")
		return
	}
	list := tview.NewList()
	for i, p := range u.cfg.Peers {
		list.AddItem(p.Address, p.Endpoint, 0, func() { u.peerForm(i) })
	}
	list.AddItem("Back", "", 0, u.closeDialog)
	u.dialog("Select a peer to edit or remove", list)
}

func (u *ui) peerForm(index int) {
	p := mesh.Peer{}
	if index >= 0 {
		p = u.cfg.Peers[index]
	}
	form := tview.NewForm().SetItemPadding(1).SetCancelFunc(u.closeDialog)
	address := field(form, "Peer tunnel IP", p.Address)
	key := field(form, "Peer public key", p.PublicKey)
	endpoint := field(form, "Reachable IP:port", p.Endpoint)
	keepalive := field(form, "Keepalive seconds", strconv.Itoa(p.Keepalive))
	form.AddTextView("Hint", "Use the peer's LAN/public IP and UDP port, e.g. 192.168.1.11:51820. An empty endpoint waits for the peer to connect.", 0, 3, true, false)
	form.AddButton("Use peer", func() {
		seconds, err := strconv.Atoi(keepalive.GetText())
		if err != nil || seconds < 0 || seconds > 65535 {
			form.SetTitle("Keepalive: 0–65535 seconds").SetBorder(true)
			return
		}
		p = mesh.Peer{Address: strings.TrimSpace(address.GetText()), PublicKey: strings.TrimSpace(key.GetText()),
			Endpoint: strings.TrimSpace(endpoint.GetText()), Keepalive: seconds}
		if index < 0 {
			u.cfg.Peers = append(u.cfg.Peers, p)
		} else {
			u.cfg.Peers[index] = p
		}
		u.dirty = true
		u.closeDialog()
		u.summary("Peer updated in the draft. Save profile or Connect to validate and save your setup.")
	})
	if index >= 0 {
		form.AddButton("Remove peer", func() {
			u.cfg.Peers = append(u.cfg.Peers[:index], u.cfg.Peers[index+1:]...)
			u.dirty = true
			u.closeDialog()
			u.summary("Peer removed from the draft. Disconnect and reconnect to apply the change to a running tunnel.")
		})
	}
	form.AddButton("Cancel", u.closeDialog)
	u.dialog("Peer connection", form)
}
