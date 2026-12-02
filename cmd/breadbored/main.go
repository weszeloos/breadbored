// Package main launches the 60 FPS Ebitengine desktop & WebAssembly client for breadbored.
package main

import (
	"context"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/save"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/log"
)

const (
	defaultRigID   = "workbench-bit0"
	defaultRigName = "Bit 0 Prototype Breadboard"
	defaultSlotKey = "primary.save"
	windowTitle    = "breadbored — Jump hours, quiet wires."
	simTicksPerSec = 10
)

func main() {
	ctx := context.Background()

	if err := runClient(ctx); err != nil {
		log.Error(ctx, err, "breadbored client exited with error")
		os.Exit(1)
	}
}

func runClient(ctx context.Context) error {
	clk := chrono.NewSystemClock()

	sess, err := session.New(session.Config{
		ID:      defaultRigID,
		Name:    defaultRigName,
		FixedDT: time.Second / simTicksPerSec,
		Clock:   clk,
	})
	if err != nil {
		return err
	}

	store, err := save.NewStore(defaultBlobStore(), []byte("breadbored-local-seal"), clk)
	if err != nil {
		return err
	}

	_, _ = store.Load(ctx, defaultSlotKey, sess)

	app, err := client.NewApp(sess)
	if err != nil {
		return err
	}
	defer app.Close()

	app.SetOnSave(func() {
		_ = store.Save(ctx, defaultSlotKey, sess)
	})

	ebiten.SetWindowSize(client.DefaultWidth, client.DefaultHeight)
	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		return errors.NewStartError(err, "breadbored", "run client game loop")
	}

	return nil
}
