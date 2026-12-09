//go:build stress

package session_test

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/sprocketry/pkg/playtest"
	"github.com/weszeloos/sprocketry/pkg/rng"
)

type botAction struct {
	kind   string
	partID string
	tool   catalog.BenchTool
}

func stressTicks() int {
	switch os.Getenv("STRESS_TIER") {
	case "heavy":
		return 2000
	case "soak":
		return 10000
	default:
		return 300
	}
}

func TestStressFourArchetypeBots(t *testing.T) {
	t.Parallel()

	ticks := stressTicks()

	t.Run("BalancedEngineer", func(t *testing.T) {
		t.Parallel()

		sess, err := session.New(session.Config{ID: "bot-balanced", FixedDT: time.Second, Seed: 101})
		require.NoError(t, err)

		partCycle := []string{"ldo_rail", "heatsink_fin", "uart_fifo", "xtal_osc", "ptc_polyfuse", "spi_dma_ring"}
		bot := playtest.NewPolicyFunc("BalancedEngineer", func(tick uint64, s *session.Session) (botAction, bool) {
			if st, err := s.CheckCertification(); err == nil && st.ReadyToCertify {
				return botAction{kind: "certify"}, true
			}

			// Perform one voluntary respin after Bit 1 certification to compound RespinMomentum.
			if s.Epoch().Active() >= catalog.Bit1MultiLayerPCB &&
				s.Ledger().RespinCount == 0 &&
				s.RespinPreview().SchematicsGain > 0 {
				return botAction{kind: "respin"}, true
			}

			for _, tool := range s.Catalog().AllTools() {
				if tool.UnlockEpoch <= s.Epoch().Active() && !s.Diagnostics().HasTool(tool.Tool) && s.Ledger().Credits.CanAfford(tool.Cost) {
					return botAction{kind: "tool", tool: tool.Tool}, true
				}
			}

			partID := partCycle[int(tick)%len(partCycle)]

			return botAction{kind: "buy", partID: partID}, true
		})

		rep, err := playtest.Run(context.Background(), playtest.RunConfig[*session.Session, botAction]{
			Name:         "BalancedEngineer",
			Ticks:        ticks,
			FixedDT:      time.Second,
			InitialState: sess,
			Policy:       bot,
			Step:         applyBotStep,
			Invariants: []playtest.Invariant[*session.Session]{
				playtest.NewEpochWindow("certify_bit0", 30, uint64(ticks), func(s *session.Session) bool {
					return s.Epoch().Active() >= catalog.Bit1MultiLayerPCB
				}),
			},
		})
		require.NoError(t, err)
		assert.GreaterOrEqual(t, rep.FinalState.Epoch().Active(), catalog.Bit1MultiLayerPCB)
		assert.Positive(t, rep.FinalState.Ledger().RespinCount)
		assert.Greater(t, rep.FinalState.Ledger().EffectiveMomentum(), 1.0)
		assert.True(t, rep.FinalState.Epoch().Grade(catalog.Bit0Breadboard).Passed())
	})

	t.Run("RecklessOverclocker", func(t *testing.T) {
		t.Parallel()

		sess, err := session.New(session.Config{ID: "bot-overclock", FixedDT: time.Second, Seed: 202})
		require.NoError(t, err)
		sess.SetOverrideJumper(true)

		bot := playtest.NewPolicyFunc("RecklessOverclocker", func(_ uint64, _ *session.Session) (botAction, bool) {
			return botAction{kind: "buy", partID: "xtal_osc"}, true
		})

		rep, err := playtest.Run(context.Background(), playtest.RunConfig[*session.Session, botAction]{
			Name:         "RecklessOverclocker",
			Ticks:        ticks,
			FixedDT:      time.Second,
			InitialState: sess,
			Policy:       bot,
			Step:         applyBotStep,
		})
		require.NoError(t, err)
		assert.Positive(t, rep.FinalState.Ledger().MagicSmokeCount)
		assert.False(t, rep.FinalState.Ledger().RnDInsights.IsZero())
	})

	t.Run("IdleJumpHour", func(t *testing.T) {
		t.Parallel()

		sess, err := session.New(session.Config{ID: "bot-idle", FixedDT: time.Second, Seed: 303})
		require.NoError(t, err)

		jumpStep := func(_ context.Context, _ time.Duration, _ uint64, s **session.Session, _ botAction, _ bool) error {
			_, err := (*s).JumpHours(10*time.Second, 20)

			return err
		}

		rep, err := playtest.Run(context.Background(), playtest.RunConfig[*session.Session, botAction]{
			Name:         "IdleJumpHour",
			Ticks:        ticks / 5,
			FixedDT:      10 * time.Second,
			InitialState: sess,
			Step:         jumpStep,
			Invariants: []playtest.Invariant[*session.Session]{
				playtest.NewMonotonicProgress("idle_credits", func(s *session.Session) float64 {
					return s.Ledger().Credits.Quantity().Float64()
				}),
			},
		})
		require.NoError(t, err)
		assert.False(t, rep.FinalState.Ledger().Credits.IsZero())
	})

	t.Run("SeededFuzz", func(t *testing.T) {
		t.Parallel()

		sess, err := session.New(session.Config{ID: "bot-fuzz", FixedDT: time.Second, Seed: 404})
		require.NoError(t, err)

		fuzzRNG := rng.New(404)
		parts := sess.Catalog().AllParts()

		bot := playtest.NewPolicyFunc("SeededFuzz", func(_ uint64, _ *session.Session) (botAction, bool) {
			roll, _ := fuzzRNG.Intn(4)
			switch roll {
			case 0:
				idx, _ := fuzzRNG.Intn(len(parts))

				return botAction{kind: "buy", partID: parts[idx].ID}, true
			case 1:
				return botAction{kind: "certify"}, true
			case 2:
				return botAction{kind: "toggle_override"}, true
			default:
				return botAction{}, false
			}
		})

		rep, err := playtest.Run(context.Background(), playtest.RunConfig[*session.Session, botAction]{
			Name:         "SeededFuzz",
			Ticks:        ticks,
			FixedDT:      time.Second,
			InitialState: sess,
			Policy:       bot,
			Step:         applyBotStep,
		})
		require.NoError(t, err)
		eq := rep.FinalState.Equilibrium()
		assert.False(t, math.IsNaN(eq.TempCelsius))
		assert.False(t, math.IsNaN(eq.PowerDrawWatts))
	})
}

func applyBotStep(_ context.Context, dt time.Duration, _ uint64, s **session.Session, act botAction, hasAction bool) error {
	sess := *s

	if hasAction {
		switch act.kind {
		case "buy":
			_ = sess.BuyPart(act.partID, 1)
		case "tool":
			_ = sess.UnlockTool(act.tool)
		case "certify":
			_, _ = sess.CertifyEpoch()
		case "respin":
			_ = sess.RespinBoard()
		case "toggle_override":
			sess.SetOverrideJumper(!sess.OverrideJumper())
		}
	}

	_, err := sess.Step(dt)

	return err
}
