// Package main launches the 60 FPS Ebitengine desktop & WebAssembly client for breadbored.
package main

import (
	"bytes"
	"context"
	"flag"
	"io"
	"os"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/client"
	"github.com/weszeloos/breadbored/internal/client/scope"
	"github.com/weszeloos/breadbored/internal/client/ui"
	bbidentity "github.com/weszeloos/breadbored/internal/identity"
	"github.com/weszeloos/breadbored/internal/jobs"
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
	fieldBayOpen bool
	demoEpoch    int
	demoState    string
	width        int
	height       int
	startTab     string
}

const (
	defaultRigID          = "workbench-bit0"
	defaultRigName        = "Bit 0 Prototype Breadboard"
	defaultSlotKey        = "primary.save"
	defaultPrefsKey       = "settings.json"
	defaultShotDir        = "/Users/weszeloos/idle/screenshots"
	defaultShotFrames     = 45
	defaultIllumStep      = 2
	autoShotWarmup        = 30 * time.Second
	autoShotWarmupSteps   = 60
	windowTitle           = "breadbored — Jump hours, quiet wires."
	simTicksPerSec        = 10
	demoMaxEpochBit       = 7
	demoPartLevelBase     = 2
	demoUARTLevel         = 3
	demoOverloadXtalLevel = 5
	demoBoostSteps        = 3
	demoBrickDuration     = 8 * time.Second
	demoBrickMaxSteps     = 100
	demoLogisticsWarmup   = 2 * time.Minute
	demoLogisticsSteps    = 150
	demoSpareLDOCount     = 4
	demoSpareUARTCount    = 2
	demoSalvageStepDur    = 2 * time.Second
	demoSalvageDoneDur    = 12 * time.Second
	demoSalvageDoneSteps  = 150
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
	flag.BoolVar(&opts.fieldBayOpen, "field-bay-open", false, "start with the collapsible Field Unit Bay expanded")
	flag.IntVar(&opts.demoEpoch, "demo-epoch", -1, "optional non-saving visual preview epoch bit (0..7) for screenshots")
	flag.StringVar(&opts.demoState, "demo-state", "", "optional non-saving preview state: unclipped, blown, bricked, logistics, salvage, or salvage-done")
	flag.IntVar(&opts.width, "width", client.DefaultWidth, "initial window width in logical pixels")
	flag.IntVar(&opts.height, "height", client.DefaultHeight, "initial window height in logical pixels")
	flag.StringVar(&opts.startTab, "tab", "", "optional initial HUD tab: parts, scope, tools, certify, or books")

	flag.Parse()

	if err := runClient(ctx, opts); err != nil {
		log.Error(ctx, err, "breadbored client exited with error")
		os.Exit(1)
	}
}

func runClient(ctx context.Context, opts cliOptions) error {
	ctx, _, err := bbidentity.Resolve(ctx, bbidentity.ConfigFromEnv())
	if err != nil {
		return err
	}

	clk := chrono.NewSystemClock()
	blobs := defaultBlobStore()
	slotKey := bbidentity.ScopedKey(ctx, defaultSlotKey)
	prefsKey := bbidentity.ScopedKey(ctx, defaultPrefsKey)

	packResult, syncCancel := loadStartupJobPack(ctx, clk)
	defer syncCancel()

	sess, err := session.New(session.Config{
		ID:            defaultRigID,
		Name:          defaultRigName,
		FixedDT:       time.Second / simTicksPerSec,
		Clock:         clk,
		JobPack:       packResult.Pack,
		JobPackSource: packResult.Source,
	})
	if err != nil {
		return err
	}

	store, err := save.NewStore(blobs, []byte("breadbored-local-seal"), clk)
	if err != nil {
		return err
	}

	if opts.demoEpoch < 0 && opts.demoState == "" {
		_, _ = store.Load(ctx, slotKey, sess)
	}

	app, err := client.NewApp(sess)
	if err != nil {
		return err
	}

	loadPrefs(ctx, blobs, prefsKey, app)

	if opts.demoEpoch < 0 && opts.demoState == "" {
		// Register saver close BEFORE app.Close so LIFO defers run app.Close() first,
		// flushing the final save snapshot before closing and draining the saver channel.
		defer wireAsyncSave(ctx, store, blobs, slotKey, prefsKey, sess, app)()
	}

	defer app.Close()

	app.SetScreenshotDir(opts.shotDir)
	applyStartupOverrides(app, sess, opts)

	ebiten.SetWindowSize(max(1, opts.width), max(1, opts.height))
	ebiten.SetWindowTitle(windowTitle)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		return errors.NewStartError(err, "breadbored", "run client game loop")
	}

	return nil
}

func loadStartupJobPack(ctx context.Context, clk chrono.Clock) (jobs.SyncResult, context.CancelFunc) {
	syncer := jobs.NewSyncer(
		jobs.SyncConfigFromEnv(),
		defaultJobPackCache(),
		jobs.VerifierFromEnv(),
		nil,
		clk,
	)

	immediate := syncer.LoadImmediate(ctx)
	syncCtx, cancel := context.WithCancel(ctx)

	go func() {
		_, _, _ = syncer.SyncRemoteIfModified(syncCtx, immediate.ContentSHA256)
	}()

	return immediate, cancel
}

func applyStartupOverrides(app *client.App, sess *session.Session, opts cliOptions) {
	if opts.scopeMax {
		_ = sess.Diagnostics().UnlockTool(catalog.ToolOscilloscope)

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

	if opts.fieldBayOpen {
		app.Viewport().SetFieldBayOpen(true)
	}

	applyStartTab(app, opts.startTab)
	applyDemoAndShotOverrides(app, sess, opts)
}

func applyStartTab(app *client.App, tab string) {
	switch tab {
	case "parts":
		app.HUD().SetTab(ui.TabWorkshop)
	case "scope":
		app.HUD().SetTab(ui.TabScope)
	case "tools":
		app.HUD().SetTab(ui.TabTools)
	case "certify":
		app.HUD().SetTab(ui.TabCertify)
	case "books":
		app.HUD().SetTab(ui.TabBookshelf)
	}
}

func applyDemoAndShotOverrides(app *client.App, sess *session.Session, opts cliOptions) {
	if opts.demoEpoch >= 0 && opts.demoEpoch <= demoMaxEpochBit {
		applyDemoEpoch(sess, opts.demoEpoch)
	}

	if opts.demoState != "" {
		applyDemoState(sess, opts.demoState)
	} else if opts.shotPath != "" {
		_, _ = sess.JumpHours(autoShotWarmup, autoShotWarmupSteps)
	}

	if opts.shotPath != "" {
		app.ScheduleAutoScreenshot(opts.shotPath, opts.shotFrames, true)
	}
}

func applyDemoEpoch(sess *session.Session, bitIdx int) {
	ep := catalog.EpochBit(1 << uint(bitIdx))
	_ = sess.Epoch().Restore(ep, uint8(ep-1))

	if ep >= catalog.Bit1MultiLayerPCB {
		_ = sess.Rack().SetCount("xtal_osc", demoPartLevelBase)
		_ = sess.Rack().SetCount("ldo_rail", demoPartLevelBase)
		_ = sess.Rack().SetCount("heatsink_fin", demoPartLevelBase)
		_ = sess.Rack().SetCount("uart_fifo", demoUARTLevel)
		_ = sess.Rack().SetCount("ptc_polyfuse", 1)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolMultimeter)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolSolderingStation)
	}

	if ep >= catalog.Bit2BareMetalMCU {
		_ = sess.Rack().SetCount("spi_dma_ring", demoPartLevelBase)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolOscilloscope)
	}

	if ep >= catalog.Bit3EmbeddedRTOS {
		_ = sess.Diagnostics().UnlockTool(catalog.ToolLogicAnalyzer)
	}

	if ep >= catalog.Bit5TelemetryBroker {
		_ = sess.Diagnostics().UnlockTool(catalog.ToolEMCProbe)
	}

	sess.SetOverrideJumper(false)
}

func applyDemoState(sess *session.Session, mode string) {
	switch mode {
	case "unclipped":
		sess.SetLeadConnected(false)
	case "blown":
		// Push unprotected Bit 0 board past supply rating to trigger a real single-part blowout.
		_ = sess.Rack().SetCount("xtal_osc", demoOverloadXtalLevel)
		sess.SetOverrideJumper(true)
		_, _ = sess.Step(time.Second)
	case "bricked":
		// Drive sustained thermal runaway with JP1 override until board integrity hits 0%.
		_ = sess.Rack().SetCount("xtal_osc", demoOverloadXtalLevel)
		_ = sess.Rack().SetCount("ptc_polyfuse", 1)
		_ = sess.Diagnostics().UnlockTool(catalog.ToolBenchSupply)
		sess.StepTargetVcore(demoBoostSteps)
		sess.StepClockMultiplier(demoBoostSteps)
		sess.SetOverrideJumper(true)
		_, _ = sess.JumpHours(demoBrickDuration, demoBrickMaxSteps)
	case "logistics":
		// Populate Parts Bin spares, active bench build queue, and in-transit single + bulk reel orders.
		_, _ = sess.JumpHours(demoLogisticsWarmup, demoLogisticsSteps)
		_ = sess.Rack().SetCount("xtal_osc", 1)
		_ = sess.Rack().AddSpare("ldo_rail", demoSpareLDOCount)
		_ = sess.Rack().AddSpare("uart_fifo", demoSpareUARTCount)
		_, _ = sess.InstallFromBin("ldo_rail")
		_, _ = sess.InstallFromBin("uart_fifo")
		_, _ = sess.OrderPart("xtal_osc", session.OrderOptions{AutoInstall: true})
		_, _ = sess.OrderPart("heatsink_fin", session.OrderOptions{BulkReel: true})
		_, _ = sess.Step(time.Second)
	case "salvage", "salvage-done":
		applyDemoSalvageState(sess, mode == "salvage-done")
	}
}

func applyDemoSalvageState(sess *session.Session, complete bool) {
	_, _ = sess.JumpHours(demoLogisticsWarmup, demoLogisticsSteps)
	if !complete {
		_ = sess.Rack().AddSpare("ldo_rail", demoSpareUARTCount)
		_, _ = sess.InstallFromBin("ldo_rail")
	}

	_, _ = sess.MountScrapBoard()
	_ = sess.ToggleSalvageDMM()
	_ = sess.SetPSULeadTarget(session.PSULeadSide)
	_ = sess.StartSalvage()

	if complete {
		_, _ = sess.JumpHours(demoSalvageDoneDur, demoSalvageDoneSteps)

		return
	}

	_, _ = sess.Step(demoSalvageStepDur)
}

func loadPrefs(ctx context.Context, blobs blob.Store, prefsKey string, app *client.App) {
	rc, _, err := blobs.Get(ctx, prefsKey)
	if err != nil {
		return
	}
	defer func() { _ = rc.Close() }()

	raw, err := io.ReadAll(rc)
	if err == nil && app.HUD().Settings().UnmarshalPrefs(raw) == nil {
		app.ApplyPreferences()
	}
}

func wireAsyncSave(
	ctx context.Context,
	store *save.Store,
	blobs blob.Store,
	slotKey, prefsKey string,
	sess *session.Session,
	app *client.App,
) func() {
	saver := newAsyncSaver(ctx, store, blobs, slotKey, prefsKey)

	app.SetOnSave(func() {
		snap := sess.Snapshot()
		prefsRaw, _ := app.HUD().Settings().MarshalPrefs()
		saver.Enqueue(&snap, prefsRaw)
	})

	return saver.Close
}

type savePayload struct {
	snap     *session.StateSnapshot
	prefsRaw []byte
}

type asyncSaver struct {
	mu       sync.Mutex
	closed   bool
	store    *save.Store
	blobs    blob.Store
	slotKey  string
	prefsKey string
	pending  chan savePayload
	done     chan struct{}
}

func newAsyncSaver(
	ctx context.Context,
	store *save.Store,
	blobs blob.Store,
	slotKey, prefsKey string,
) *asyncSaver {
	s := &asyncSaver{
		store:    store,
		blobs:    blobs,
		slotKey:  slotKey,
		prefsKey: prefsKey,
		pending:  make(chan savePayload, 1),
		done:     make(chan struct{}),
	}

	go s.run(context.WithoutCancel(ctx))

	return s
}

func (s *asyncSaver) Enqueue(snap *session.StateSnapshot, prefsRaw []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}

	payload := savePayload{snap: snap, prefsRaw: prefsRaw}

	select {
	case s.pending <- payload:
	default:
		// Coalesce: drop older queued snapshot and enqueue the latest one.
		select {
		case <-s.pending:
		default:
		}

		select {
		case s.pending <- payload:
		default:
		}
	}
}

func (s *asyncSaver) Close() {
	s.mu.Lock()

	if s.closed {
		s.mu.Unlock()

		return
	}

	s.closed = true
	close(s.pending)
	s.mu.Unlock()

	<-s.done
}

func (s *asyncSaver) run(ctx context.Context) {
	defer close(s.done)

	for payload := range s.pending {
		_ = s.store.SaveSnapshot(ctx, s.slotKey, payload.snap)

		if len(payload.prefsRaw) > 0 {
			_, _ = s.blobs.Put(ctx, s.prefsKey, bytes.NewReader(payload.prefsRaw))
		}
	}
}
