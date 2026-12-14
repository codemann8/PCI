package ui

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"pci/internal/config"
)

func (u *UI) showSettings() {
	if u.settings != nil {
		u.settings.Show()
		u.settings.RequestFocus()
		return
	}
	w := u.app.NewWindow("PCI - Settings")
	w.SetIcon(appIcon)
	u.settings = w
	w.SetOnClosed(func() { u.settings = nil })

	cur := u.Store.Get()
	minutes := widget.NewEntry()
	minutes.SetText(strconv.Itoa(cur.ReattachMinutes))
	minutes.Validator = func(s string) error {
		_, err := parseMinutes(s)
		return err
	}
	port := widget.NewEntry()
	port.SetText(strconv.Itoa(cur.Port))
	port.Validator = func(s string) error {
		_, err := parsePort(s)
		return err
	}

	var clear *widget.Button
	clearText := func() string {
		return fmt.Sprintf("Clear recent processes (%d)", len(u.Store.Get().Recent))
	}
	clear = widget.NewButton(clearText(), func() {
		dialog.ShowConfirm("Clear recent processes", "Forget every process PCI was attached to before?", func(ok bool) {
			if !ok {
				return
			}
			if err := u.Store.ClearRecent(); err != nil {
				dialog.ShowError(err, w)
			}
			clear.SetText(clearText())
		}, w)
	})

	form := widget.NewForm(
		widget.NewFormItem("Reattach window (minutes)", minutes),
		widget.NewFormItem("gRPC port", port),
	)
	form.Items[0].HintText = fmt.Sprintf("How long to wait for a closed game to start again. Default %d. 0 = detach at once.", config.DefaultReattachMinutes)
	form.Items[1].HintText = fmt.Sprintf("127.0.0.1 only. Default %d.", config.DefaultPort)
	form.SubmitText = "Save"
	form.CancelText = "Close"
	form.OnCancel = func() { w.Close() }
	form.OnSubmit = func() {
		m, err1 := parseMinutes(minutes.Text)
		p, err2 := parsePort(port.Text)
		if err := errors.Join(err1, err2); err != nil {
			dialog.ShowError(err, w)
			return
		}
		old := u.Store.Get().Port
		if err := u.Store.Update(func(s *config.Settings) { s.ReattachMinutes = m; s.Port = p }); err != nil {
			dialog.ShowError(err, w)
			return
		}
		u.Latch.SetReattachWindow(time.Duration(m) * time.Minute)
		log.Printf("ui: settings saved: reattach=%d min port=%d", m, p)
		if p != old {
			if err := u.Server.Start(p); err != nil {
				dialog.ShowError(err, w)
				u.refresh()
				return
			}
		}
		u.refresh()
		w.Close()
	}

	path := widget.NewLabel("Settings file: " + u.Store.Path())
	path.Wrapping = fyne.TextWrapBreak
	version := widget.NewLabel("PCI " + u.Version)
	w.SetContent(container.NewPadded(container.NewVBox(form, widget.NewSeparator(), clear, path, version)))
	w.Resize(fyne.NewSize(520, 0))
	w.CenterOnScreen()
	w.Show()
}

func parseMinutes(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > 24*60 {
		return 0, errors.New("reattach window must be a whole number of minutes from 0 to 1440")
	}
	return n, nil
}

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("port must be a number from 1 to 65535")
	}
	return n, nil
}
