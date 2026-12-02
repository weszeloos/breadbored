package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/weszeloos/breadbored/internal/workbench/model"
	"github.com/weszeloos/breadbored/internal/workbench/repository/memory"
	"github.com/weszeloos/breadbored/internal/workbench/service"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/errors"
)

func TestService_StepAndOperatingStates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		epoch      model.EpochBit
		clockHz    float64
		supplyW    float64
		polyfuse   bool
		wantState  model.OperatingState
		wantSmoke  uint64
		wantLabel  string
		skip       bool
		skipReason string
	}{
		{
			name:      "nominal bit 0 breadboard accrues ops frames and credits",
			epoch:     model.Bit0Breadboard,
			clockHz:   1_000_000,
			wantState: model.StateNominal,
			wantLabel: "Rev 0",
		},
		{
			name:      "unprotected bit 0 overload pops magic smoke and grants rnd insight",
			epoch:     model.Bit0Breadboard,
			clockHz:   50_000_000,
			wantState: model.StateMagicSmoke,
			wantSmoke: 1,
			wantLabel: "Rev 0",
		},
		{
			name:      "protected bit 1 pcb clamps polyfuse safely without magic smoke",
			epoch:     model.Bit1MultiLayerPCB,
			clockHz:   50_000_000,
			polyfuse:  true,
			wantState: model.StatePolyfuseClamped,
			wantLabel: "Rev 1",
		},
		{
			name:      "eighth epoch rev 7a silkscreen label",
			epoch:     model.Bit7CustomASIC,
			clockHz:   2_000_000,
			polyfuse:  true,
			wantState: model.StateNominal,
			wantLabel: "Rev 7a",
		},
		{
			name:      "bench supply at 8 mhz triggers thermal throttle above 85c",
			epoch:     model.Bit1MultiLayerPCB,
			clockHz:   8_000_000,
			supplyW:   2.0,
			polyfuse:  true,
			wantState: model.StateThermalThrottle,
			wantLabel: "Rev 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.skip {
				t.Skipf("skipping %s: %s", tt.name, tt.skipReason)
			}

			clk := chrono.NewFakeClock(time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC))
			svc, err := service.New(memory.New(), clk)
			require.NoError(t, err)

			ctx := context.Background()
			wb, err := svc.CreateStarter(ctx, "rig-1", "Bench Alpha")
			require.NoError(t, err)

			spec := wb.Spec
			spec.ClockHertz = tt.clockHz
			spec.HasPolyfuse = tt.polyfuse
			if tt.supplyW > 0 {
				spec.SupplyWatts = tt.supplyW
			}

			_, err = svc.UpdateSpec(ctx, "rig-1", spec, tt.epoch)
			require.NoError(t, err)

			clk.Advance(time.Second)
			updated, err := svc.Step(ctx, "rig-1", time.Second)
			require.NoError(t, err)

			assert.Equal(t, tt.wantState, updated.State.OperatingState)
			assert.Equal(t, tt.wantSmoke, updated.Ledger.MagicSmokeCount)
			assert.Equal(t, tt.wantLabel, updated.ActiveEpoch.SilkscreenLabel())

			pw, tw, ok := svc.TelemetryStats("rig-1")
			require.True(t, ok)
			assert.Equal(t, 1, pw.Count)
			assert.Equal(t, 1, tw.Count)

			if tt.wantState == model.StateNominal {
				assert.True(t, updated.Ledger.Budget.IsPositive())
				assert.False(t, updated.Ledger.ValidatedFrames.IsZero())
			}
		})
	}
}

func TestService_JumpHoursAndValidationErrors(t *testing.T) {
	t.Parallel()

	_, err := service.New(nil, nil)
	require.ErrorIs(t, err, errors.ErrInitializationFailure)

	clk := chrono.NewFakeClock(time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC))
	svc, err := service.New(memory.New(), clk)
	require.NoError(t, err)

	ctx := context.Background()

	_, err = svc.CreateStarter(ctx, "", "")
	require.ErrorIs(t, err, errors.ErrAssertionFailure)

	_, err = svc.Get(ctx, "missing")
	require.ErrorIs(t, err, errors.ErrNotFound)

	_, _, ok := svc.TelemetryStats("missing")
	assert.False(t, ok)

	_, err = svc.CreateStarter(ctx, "rig-jump", "Jump Hour Rig")
	require.NoError(t, err)

	_, err = svc.Step(ctx, "rig-jump", 0)
	require.ErrorIs(t, err, errors.ErrAssertionFailure)

	_, err = svc.JumpHours(ctx, "rig-jump", -time.Minute)
	require.ErrorIs(t, err, errors.ErrAssertionFailure)

	clk.Advance(2 * time.Hour)
	summary, err := svc.JumpHours(ctx, "rig-jump", 2*time.Hour)
	require.NoError(t, err)

	assert.Equal(t, 2*time.Hour, summary.Elapsed)
	assert.Equal(t, 120, summary.StepsSimulated)
	assert.Equal(t, 2*time.Hour, summary.Workbench.Ledger.UptimeStreak)
	assert.True(t, summary.Workbench.Ledger.Budget.IsPositive())
}
