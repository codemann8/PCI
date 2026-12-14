package ui

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

var (
	//go:embed assets/icon.png
	iconPNG []byte
	//go:embed assets/tray_idle.png
	trayIdlePNG []byte
	//go:embed assets/tray_attached.png
	trayAttachedPNG []byte
	//go:embed assets/tray_waiting.png
	trayWaitingPNG []byte

	appIcon      = fyne.NewStaticResource("pci.png", iconPNG)
	trayIdle     = fyne.NewStaticResource("pci-idle.png", trayIdlePNG)
	trayAttached = fyne.NewStaticResource("pci-attached.png", trayAttachedPNG)
	trayWaiting  = fyne.NewStaticResource("pci-waiting.png", trayWaitingPNG)
)
