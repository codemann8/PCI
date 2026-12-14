// PCI is a tray app that lets client apps read and write the memory of
// one PC game that the user picked by hand.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/postfinance/single"

	"pci/internal/config"
	"pci/internal/latch"
	"pci/internal/pcmemory"
	"pci/internal/procs"
	"pci/internal/server"
	"pci/internal/ui"
)

// Set with -ldflags "-X main.version=..."
var version = "1.0.0.0"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("PCI", version)
		return
	}

	dir, err := config.Dir()
	if err != nil {
		dir = "."
	}
	_ = os.MkdirAll(dir, 0o755)
	closeLog := setupLog(dir)
	defer closeLog()
	log.Printf("PCI %s starting; config dir %s", version, dir)

	one, err := single.New("pci", single.WithLockPath(dir))
	if err == nil {
		if err = one.Lock(); err != nil {
			log.Printf("another PCI is already running: %v", err)
			ui.AlreadyRunning()
			return
		}
		defer func() { _ = one.Unlock() }()
	}

	store, err := config.Open(dir)
	if err != nil {
		log.Printf("config: %v (using defaults)", err)
	}
	settings := store.Get()

	reader := pcmemory.NewReader()
	defer reader.Close()

	l := latch.New(procs.Finder{Src: reader}, time.Duration(settings.ReattachMinutes)*time.Minute)
	l.OnChange(func(st latch.Status) {
		log.Printf("latch: %s %s pid=%d", st.State, st.Target.Path, st.Target.PID)
	})
	srv := server.New(server.NewService(l, reader))
	_ = srv.Start(settings.Port) // a failure is shown in the tray

	stop := make(chan struct{})
	go l.Run(2*time.Second, stop)

	ui.Run(ui.Deps{
		Version: version,
		Latch:   l,
		Store:   store,
		Server:  srv,
		Source:  reader,
		Icons:   procs.NewIcons(),
	})

	close(stop)
	srv.Stop()
	log.Printf("PCI exit")
}

// setupLog writes to pci.log in the config dir (a GUI build has no
// console). The previous log is kept as pci.log.old.
func setupLog(dir string) func() {
	path := filepath.Join(dir, "pci.log")
	_ = os.Rename(path, path+".old")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return func() {}
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return func() { _ = f.Close() }
}
