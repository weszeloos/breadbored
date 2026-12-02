// Package main launches the 60 FPS Ebitengine desktop client for breadbored.
package main

import (
	"context"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/log"
)

const (
	defaultRigID   = "workbench-bit0"
	defaultRigName = "Bit 0 Prototype Breadboard"
	windowTitle    = "breadbored — Jump hours, quiet wires."
	simTicksPerSec = 10
)

func main() {
	ctx := context.Background()

	if err := runDesktop(ctx); err != nil {
		log.Error(ctx, err, "breadbored desktop client exited with error")
		os.Exit(1)
	}
}

func runDesktop(_ context.Context) error {
	sess, err := session.New(session.Config{
		ID:      defaultRigID,
		Name:    defaultRigName,
		FixedDT: time.Second / simTicksPerSec,
		Clock:   chrono.NewSystemClock(),
	})
	if err != nil {
		return err
	}

	app, err := client.NewApp(sess)
	if err != nil {
		return err
	}
	defer app.Close()

	ebiten.SetWindowSize(client.DefaultWidth, client.DefaultHeight)
	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		return errors.NewStartError(err, "breadbored", "run desktop game loop")
	}

	return nil
}
