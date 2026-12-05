// Package main launches the 60 FPS Ebitengine desktop & WebAssembly client for breadbored.
package main

import (
	"bytes"
	"context"
	"flag"
	"io"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/save"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/blob"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/log"
)

type cliOptions struct {
	shotPath     string
	shotFrames   int
	shotDir      string
	scopeMax     bool
	scopeTheme   string
	scopeIllum   int
	openSettings bool
	guardOpen    bool
	demoEpoch    int
}

const (
	defaultRigID        = "workbench-bit0"
	defaultRigName      = "Bit 0 Prototype Breadboard"
	defaultSlotKey      = "primary.save"
	defaultPrefsKey     = "settings.json"
	defaultShotDir      = "/Users/weszeloos/idle/screenshots"
	defaultShotFrames   = 45
	defaultIllumStep    = 2
	autoShotWarmup      = 30 * time.Second
	autoShotWarmupSteps = 60
	windowTitle         = "breadbored — Jump hours, quiet wires."
	simTicksPerSec      = 10
	demoMaxEpochBit     = 7
	demoPartLevelBase   = 2
	demoUARTLevel       = 3
)

func main() {
	ctx := context.Background()

	var opts cliOptions

	flag.StringVar(&opts.shotPath, "screenshot", "", "capture a PNG screenshot to this path and exit")
	flag.IntVar(&opts.shotFrames, "screenshot-frames", defaultShotFrames, "frames to render before auto-screenshot")
	flag.StringVar(&opts.shotDir, "screenshot-dir", defaultShotDir, "directory for S-key screenshots")
	flag.BoolVar(&opts.scopeMax, "scope-max", false, "start with the OSC-457b oscilloscope maximized over the arena")
	flag.StringVar(&opts.scopeTheme, "scope-theme", "", "override oscilloscope display theme: crt, dark, p31, or dso")
	flag.IntVar(&opts.scopeIllum, "scope-illum", defaultIllumStep, "initial oscilloscope ILLUM dial step (0=OFF .. 4=MAX)")
	flag.BoolVar(&opts.openSettings, "open-settings", false, "open the 19-inch Workbench Settings Rack on startup")
	flag.BoolVar(&opts.guardOpen, "guard-open", false, "lift the red bench-wipe safety guard when --open-settings is active")
	flag.IntVar(&opts.demoEpoch, "demo-epoch", -1, "optional non-saving visual preview epoch bit (0..7) for screenshots")

	flag.Parse()

	if err := runClient(ctx, opts); err != nil {
		log.Error(ctx, err, "breadbored client exited with error")
		os.Exit(1)
	}
}

func runClient(ctx context.Context, opts cliOptions) error {
	clk := chrono.NewSystemClock()
	blobs := defaultBlobStore()

	sess, err := session.New(session.Config{
		ID:      defaultRigID,
		Name:    defaultRigName,
		FixedDT: time.Second / simTicksPerSec,
		Clock:   clk,
	})
	if err != nil {
		return err
	}

	store, err := save.NewStore(blobs, []byte("breadbored-local-seal"), clk)
	if err != nil {
		return err
	}

	if opts.demoEpoch < 0 {
		_, _ = store.Load(ctx, defaultSlotKey, sess)
	}

	app, err := client.NewApp(sess)
	if err != nil {
		return err
	}
	defer app.Close()

	loadPrefs(ctx, blobs, app)

	if opts.demoEpoch < 0 {
		app.SetOnSave(func() {
			_ = store.Save(ctx, defaultSlotKey, sess)
			savePrefs(ctx, blobs, app)
		})
	}

	app.SetScreenshotDir(opts.shotDir)
	applyStartupOverrides(app, sess, opts)

	ebiten.SetWindowSize(client.DefaultWidth, client.DefaultHeight)
	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		return errors.NewStartError(err, "breadbored", "run client game loop")
	}

	return nil
}

func applyStartupOverrides(app *client.App, sess *session.Session, opts cliOptions) {
	if opts.scopeMax {
		app.Scope().ToggleExpanded()
	}

	switch opts.scopeTheme {
	case "crt":
		app.Scope().SetTheme(scope.ThemeTealCRT)
	case "dark":
		app.Scope().SetTheme(scope.ThemeDarkCRT)
	case "p31":
		app.Scope().SetTheme(scope.ThemeMonoP31)
	case "dso":
		app.Scope().SetTheme(scope.ThemeDigitalDSO)
	}

	app.Scope().SetIllum(opts.scopeIllum)

	if opts.openSettings {
		app.HUD().Settings().SetOpen(true)
		app.HUD().Settings().SetSafetyGuardOpen(opts.guardOpen)
	}

	if opts.demoEpoch >= 0 && opts.demoEpoch <= demoMaxEpochBit {
		applyDemoEpoch(sess, opts.demoEpoch)
	}

	if opts.shotPath != "" {
		_, _ = sess.JumpHours(autoShotWarmup, autoShotWarmupSteps)

		app.ScheduleAutoScreenshot(opts.shotPath, opts.shotFrames, true)
	}
}

func applyDemoEpoch(sess *session.Session, bitIdx int) {
	ep := catalog.EpochBit(1 << uint(bitIdx))
	_ = sess.Epoch().Restore(ep, uint8(ep-1))
	_ = sess.Rack().SetCount("xtal_osc", demoPartLevelBase)
	_ = sess.Rack().SetCount("ldo_rail", demoPartLevelBase)
	_ = sess.Rack().SetCount("heatsink_fin", demoPartLevelBase)
	_ = sess.Rack().SetCount("uart_fifo", demoUARTLevel)

	if ep >= catalog.Bit1MultiLayerPCB {
		_ = sess.Rack().SetCount("ptc_polyfuse", 1)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolMultimeter)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply)
	}

	if ep >= catalog.Bit2BareMetalMCU {
		_ = sess.Rack().SetCount("spi_dma_ring", demoPartLevelBase)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolSolderingStation)
	}

	sess.SetOverrideJumper(false)
}

func loadPrefs(ctx context.Context, blobs blob.Store, app *client.App) {
	rc, _, err := blobs.Get(ctx, defaultPrefsKey)
	if err != nil {
		return
	}
	defer func() { _ = rc.Close() }()

	raw, err := io.ReadAll(rc)
	if err == nil && app.HUD().Settings().UnmarshalPrefs(raw) == nil {
		app.ApplyPreferences()
	}
}

func savePrefs(ctx context.Context, blobs blob.Store, app *client.App) {
	raw, err := app.HUD().Settings().MarshalPrefs()
	if err == nil {
		_, _ = blobs.Put(ctx, defaultPrefsKey, bytes.NewReader(raw))
	}
}
