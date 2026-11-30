package service

import (
	"context"
	"sync"
	"time"

	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/breadbored/internal/workbench/repository"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
	"github.com/weszeloos/spork/pkg/ring"
)

// JumpSummary reports deterministic offline catch-up progress across a Jump-Hour window.
type JumpSummary struct {
	Workbench      model.Workbench
	Elapsed        time.Duration
	StepsSimulated int
}

// Service orchestrates workbench lifecycle, deterministic circuit ticks,
// Jump-Hour offline catch-up, and rolling oscilloscope telemetry windows.
type Service interface {
	CreateStarter(ctx context.Context, id, name string) (model.Workbench, error)
	Get(ctx context.Context, id string) (model.Workbench, error)
	UpdateSpec(ctx context.Context, id string, spec model.CircuitSpec, epoch model.EpochBit) (model.Workbench, error)
	Step(ctx context.Context, id string, dt time.Duration) (model.Workbench, error)
	JumpHours(ctx context.Context, id string, elapsed time.Duration) (JumpSummary, error)
	TelemetryStats(id string) (ring.Stats, ring.Stats, bool)
}

type telemetryBuffers struct {
	powerWatts *ring.Window
	tempC      *ring.Window
}

type workbenchService struct {
	repo    repository.Repository
	clock   chrono.Clock
	mu      sync.RWMutex
	windows map[string]*telemetryBuffers
}

const (
	serviceObject       = "workbench_service"
	defaultWindowLength = 128
	jumpChunkDuration   = time.Minute
	maxOfflineHorizon   = 24 * time.Hour
)

// New constructs a workbench Service backed by repo and deterministic clock.
//
//nolint:ireturn // Returns exported Service interface contract per AGENTS.md.
func New(repo repository.Repository, clock chrono.Clock) (Service, error) {
	if repo == nil || clock == nil {
		return nil, errors.NewInitializationError(nil, serviceObject, "repository and clock are required")
	}

	return &workbenchService{
		repo:    repo,
		clock:   clock,
		windows: make(map[string]*telemetryBuffers),
	}, nil
}

func (s *workbenchService) CreateStarter(ctx context.Context, id, name string) (model.Workbench, error) {
	if id == "" || name == "" {
		return model.Workbench{}, errors.NewAssertionError(nil, serviceObject, "id and name are required")
	}

	wb, err := model.NewStarterWorkbench(id, name, s.clock.Now())
	if err != nil {
		return model.Workbench{}, err
	}

	if err := s.repo.Save(ctx, wb); err != nil {
		return model.Workbench{}, err
	}

	if err := s.ensureWindows(id); err != nil {
		return model.Workbench{}, err
	}

	return wb, nil
}

func (s *workbenchService) Get(ctx context.Context, id string) (model.Workbench, error) {
	return s.repo.Get(ctx, id)
}

func (s *workbenchService) UpdateSpec(
	ctx context.Context,
	id string,
	spec model.CircuitSpec,
	epoch model.EpochBit,
) (model.Workbench, error) {
	wb, err := s.repo.Get(ctx, id)
	if err != nil {
		return model.Workbench{}, err
	}

	wb.Spec = spec
	wb.ActiveEpoch = epoch
	wb.UpdatedAt = s.clock.Now()

	if err := s.repo.Save(ctx, wb); err != nil {
		return model.Workbench{}, err
	}

	return wb, nil
}

func (s *workbenchService) Step(ctx context.Context, id string, dt time.Duration) (model.Workbench, error) {
	if dt <= 0 {
		return model.Workbench{}, errors.NewAssertionError(nil, serviceObject, "step duration must be positive")
	}

	wb, err := s.repo.Get(ctx, id)
	if err != nil {
		return model.Workbench{}, err
	}

	if err := evaluateEquilibrium(&wb, dt); err != nil {
		return model.Workbench{}, err
	}

	wb.UpdatedAt = s.clock.Now()
	if err := s.repo.Save(ctx, wb); err != nil {
		return model.Workbench{}, err
	}

	s.recordTelemetry(id, wb.State)

	return wb, nil
}

func (s *workbenchService) JumpHours(ctx context.Context, id string, elapsed time.Duration) (JumpSummary, error) {
	if elapsed <= 0 {
		return JumpSummary{}, errors.NewAssertionError(nil, serviceObject, "elapsed duration must be positive")
	}

	wb, err := s.repo.Get(ctx, id)
	if err != nil {
		return JumpSummary{}, err
	}

	capped := min(elapsed, maxOfflineHorizon)
	remaining := capped
	steps := 0

	for remaining > 0 {
		step := min(remaining, jumpChunkDuration)
		if err := evaluateEquilibrium(&wb, step); err != nil {
			return JumpSummary{}, err
		}

		remaining -= step
		steps++
	}

	wb.UpdatedAt = s.clock.Now()
	if err := s.repo.Save(ctx, wb); err != nil {
		return JumpSummary{}, err
	}

	s.recordTelemetry(id, wb.State)

	return JumpSummary{
		Workbench:      wb,
		Elapsed:        capped,
		StepsSimulated: steps,
	}, nil
}

func (s *workbenchService) TelemetryStats(id string) (ring.Stats, ring.Stats, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	win, ok := s.windows[id]
	if !ok {
		return ring.Stats{}, ring.Stats{}, false
	}

	return win.powerWatts.Stats(), win.tempC.Stats(), true
}

func (s *workbenchService) ensureWindows(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.windows[id]; exists {
		return nil
	}

	pw, err := ring.NewWindow(defaultWindowLength)
	if err != nil {
		return err
	}

	tw, err := ring.NewWindow(defaultWindowLength)
	if err != nil {
		return err
	}

	s.windows[id] = &telemetryBuffers{
		powerWatts: pw,
		tempC:      tw,
	}

	return nil
}

func (s *workbenchService) recordTelemetry(id string, state model.Equilibrium) {
	if err := s.ensureWindows(id); err != nil {
		return
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if win, ok := s.windows[id]; ok {
		win.powerWatts.Push(state.PowerDrawWatts)
		win.tempC.Push(state.TempCelsius)
	}
}
