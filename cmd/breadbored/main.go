// Package main launches the 60 FPS Ebitengine desktop & WebAssembly client for breadbored.
package main

import (
	"context"
	"flag"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/save"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/log"
)

const (
	defaultRigID        = "workbench-bit0"
	defaultRigName      = "Bit 0 Prototype Breadboard"
	defaultSlotKey      = "primary.save"
	defaultShotDir      = "/Users/weszeloos/idle/screenshots"
	defaultShotFrames   = 45
	defaultIllumStep    = 2
	autoShotWarmup      = 30 * time.Second
	autoShotWarmupSteps = 60
	windowTitle         = "breadbored — Jump hours, quiet wires."
	simTicksPerSec      = 10
)

func main() {
	ctx := context.Background()

	shotPath := flag.String("screenshot", "", "capture a PNG screenshot to this path and exit")
	shotFrames := flag.Int("screenshot-frames", defaultShotFrames, "frames to render before auto-screenshot")
	shotDir := flag.String("screenshot-dir", defaultShotDir, "directory for S-key screenshots")
	scopeMax := flag.Bool("scope-max", false, "start with the OSC-457b oscilloscope maximized over the arena")
	scopeTheme := flag.String("scope-theme", "crt", "initial oscilloscope display theme: crt, dark, p31, or dso")
	scopeIllum := flag.Int("scope-illum", defaultIllumStep, "initial oscilloscope ILLUM dial step (0=OFF .. 4=MAX)")

	flag.Parse()

	if err := runClient(ctx, *shotPath, *shotFrames, *shotDir, *scopeMax, *scopeTheme, *scopeIllum); err != nil {
		log.Error(ctx, err, "breadbored client exited with error")
		os.Exit(1)
	}
}

func runClient(ctx context.Context, shotPath string, shotFrames int, shotDir string, scopeMax bool, scopeTheme string, scopeIllum int) error {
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
	app.SetScreenshotDir(shotDir)

	if scopeMax {
		app.Scope().ToggleExpanded()
	}

	switch scopeTheme {
	case "dark":
		app.Scope().SetTheme(scope.ThemeDarkCRT)
	case "p31":
		app.Scope().SetTheme(scope.ThemeMonoP31)
	case "dso":
		app.Scope().SetTheme(scope.ThemeDigitalDSO)
	}

	app.Scope().SetIllum(scopeIllum)

	if shotPath != "" {
		_, _ = sess.JumpHours(autoShotWarmup, autoShotWarmupSteps)

		app.ScheduleAutoScreenshot(shotPath, shotFrames, true)
	}

	ebiten.SetWindowSize(client.DefaultWidth, client.DefaultHeight)
	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		return errors.NewStartError(err, "breadbored", "run client game loop")
	}

	return nil
}
