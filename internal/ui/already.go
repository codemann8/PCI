package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// AlreadyRunning tells the user that PCI is in the tray already.
func AlreadyRunning() {
	a := app.NewWithID("io.github.codemann8.pci.notice")
	a.SetIcon(appIcon)
	w := a.NewWindow("PCI")
	w.SetContent(container.NewPadded(container.NewVBox(
		widget.NewLabel("PCI is already running. Use its icon in the system tray."),
		widget.NewButton("OK", func() { a.Quit() }),
	)))
	w.Resize(fyne.NewSize(380, 0))
	w.CenterOnScreen()
	w.ShowAndRun()
}
