package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/QuantumStask/ClaudeMate/internal/claudedir"
	"github.com/QuantumStask/ClaudeMate/internal/config"
	"github.com/QuantumStask/ClaudeMate/internal/schedule"
	"github.com/QuantumStask/ClaudeMate/internal/tui"
)

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}

func openInterface() error {
	home, err := config.Home()
	if err != nil {
		return err
	}
	if _, err := config.Load(home); err != nil {
		return err
	}
	dir, err := claudedir.Resolve("")
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.Abs(exe); err != nil {
		return err
	}
	scheduler, err := schedule.New()
	if err != nil && !errors.Is(err, schedule.ErrUnsupported) {
		return err
	}
	return tui.Run(tui.Deps{Version: version, Home: home, Exe: exe, Dir: dir, Scheduler: scheduler, Now: time.Now})
}
