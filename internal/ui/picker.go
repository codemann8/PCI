package ui

import (
	"fmt"
	"log"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"pci/internal/latch"
	"pci/internal/procs"
)

type picker struct {
	u        *UI
	w        fyne.Window
	all      []procs.Info
	shown    []procs.Info
	selected int
	list     *widget.List
	filter   *widget.Entry
	attach   *widget.Button
	info     *widget.Label
	icons    map[string]fyne.Resource
}

func (u *UI) showPicker() {
	if u.picker != nil {
		u.picker.w.Show()
		u.picker.w.RequestFocus()
		u.picker.reload()
		return
	}
	p := &picker{u: u, selected: -1, icons: map[string]fyne.Resource{}}
	u.picker = p
	p.w = u.app.NewWindow("PCI - Attach to process")
	p.w.SetIcon(appIcon)
	p.w.SetOnClosed(func() { u.picker = nil })

	p.filter = widget.NewEntry()
	p.filter.SetPlaceHolder("Filter by name, path, window title or pid")
	p.filter.OnChanged = func(string) { p.apply() }

	p.list = widget.NewList(
		func() int { return len(p.shown) },
		func() fyne.CanvasObject {
			img := canvas.NewImageFromResource(theme.ComputerIcon())
			img.FillMode = canvas.ImageFillContain
			img.SetMinSize(fyne.NewSize(32, 32))
			name := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			name.Truncation = fyne.TextTruncateEllipsis
			path := widget.NewLabel("")
			path.Truncation = fyne.TextTruncateEllipsis
			path.SizeName = theme.SizeNameCaptionText
			return container.NewBorder(nil, nil, container.NewCenter(img), nil, container.NewVBox(name, path))
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(p.shown) {
				return
			}
			proc := p.shown[id]
			row := obj.(*fyne.Container)
			text := row.Objects[0].(*fyne.Container)
			img := row.Objects[1].(*fyne.Container).Objects[0].(*canvas.Image)
			name := proc.Name
			if proc.Title != "" && proc.Title != proc.Name {
				name += "  -  " + proc.Title
			}
			if proc.Recent {
				name = "★ " + name
			}
			text.Objects[0].(*widget.Label).SetText(name)
			text.Objects[1].(*widget.Label).SetText(fmt.Sprintf("%s   (pid %d)", proc.Path, proc.PID))
			img.Resource = p.icon(proc.Path, id)
			img.Refresh()
		},
	)
	p.list.OnSelected = func(id widget.ListItemID) {
		p.selected = id
		p.attach.Enable()
	}
	p.list.OnUnselected = func(widget.ListItemID) {
		p.selected = -1
		p.attach.Disable()
	}

	p.attach = widget.NewButtonWithIcon("Attach", theme.ConfirmIcon(), p.doAttach)
	p.attach.Importance = widget.HighImportance
	p.attach.Disable()
	refresh := widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), p.reload)
	cancel := widget.NewButton("Cancel", func() { p.w.Close() })
	p.info = widget.NewLabel("Loading processes…")

	help := widget.NewLabel("Select a game to attach to, allowing clients to access its memory.  ★ = attached before")
	help.Wrapping = fyne.TextWrapWord
	top := container.NewVBox(help, p.filter)
	bottom := container.NewBorder(nil, nil, p.info, container.NewHBox(refresh, cancel, p.attach))
	p.w.SetContent(container.NewBorder(top, bottom, nil, nil, p.list))
	p.w.Resize(fyne.NewSize(760, 560))
	p.w.CenterOnScreen()
	p.w.Show()
	p.w.Canvas().Focus(p.filter)
	p.reload()
}

// reload lists processes off the UI thread.
func (p *picker) reload() {
	p.info.SetText("Loading processes…")
	go func() {
		list, err := procs.List(p.u.Source)
		recent := p.u.Store.Get().Recent
		sorted := procs.SortForPicker(list, recent)
		fyne.Do(func() {
			if err != nil {
				p.info.SetText("Could not list processes: " + err.Error())
				return
			}
			p.all = sorted
			p.apply()
		})
	}()
}

func (p *picker) apply() {
	p.shown = procs.Filter(p.all, p.filter.Text)
	p.selected = -1
	p.list.UnselectAll()
	p.attach.Disable()
	p.list.Refresh()
	p.info.SetText(fmt.Sprintf("%d of %d processes", len(p.shown), len(p.all)))
	if len(p.shown) > 0 {
		p.list.ScrollToTop()
	}
}

// icon returns the cached icon, or the generic icon while it loads.
func (p *picker) icon(path string, id widget.ListItemID) fyne.Resource {
	if res, ok := p.icons[path]; ok {
		if res == nil {
			return theme.ComputerIcon()
		}
		return res
	}
	if png, ok := p.u.Icons.Cached(path); ok {
		p.icons[path] = toResource(path, png)
		return p.icon(path, id)
	}
	p.u.Icons.Load(path, func(png []byte) {
		fyne.Do(func() {
			if p.u.picker != p {
				return
			}
			p.icons[path] = toResource(path, png)
			p.list.RefreshItem(id)
		})
	})
	return theme.ComputerIcon()
}

func toResource(path string, png []byte) fyne.Resource {
	if len(png) == 0 {
		return nil
	}
	return fyne.NewStaticResource(baseName(path)+".png", png)
}

// doAttach is the user's approval: the only call to latch.Attach in PCI.
func (p *picker) doAttach() {
	if p.selected < 0 || p.selected >= len(p.shown) {
		return
	}
	proc := p.shown[p.selected]
	// The list may be old. Check that the pid still runs the same file.
	finder := procs.Finder{Src: p.u.Source}
	target := latch.Target{PID: proc.PID, Name: proc.Name, Path: proc.Path}
	if !finder.Alive(target) {
		dialog.ShowInformation("Process has exited", proc.Name+" is no longer running. The list was refreshed.", p.w)
		p.reload()
		return
	}
	log.Printf("ui: user attached to %s (pid %d)", proc.Path, proc.PID)
	p.u.Latch.Attach(target)
	if err := p.u.Store.AddRecent(proc.Path, proc.Name, time.Now()); err != nil {
		log.Printf("config: %v", err)
	}
	p.w.Close()
}
