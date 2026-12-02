// Package main provides the headless simulation runner entrypoint for breadbored.
package main

import (
	"context"
	"os"
	"time"

	"github.com/weszeloos/breadbored/internal/currency"
	"github.com/weszeloos/breadbored/internal/session"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/log"
)

const (
	defaultRigID     = "workbench-bit0"
	defaultRigName   = "Bit 0 Prototype Breadboard"
	demoJumpDuration = 60 * time.Second
	demoMaxSteps     = 120
)

func main() {
	ctx := context.Background()

	if err := runBootstrap(ctx); err != nil {
		log.Error(ctx, err, "breadbored bootstrap failed")
		os.Exit(1)
	}
}

func runBootstrap(ctx context.Context) error {
	sess, err := session.New(session.Config{
		ID:      defaultRigID,
		Name:    defaultRigName,
		FixedDT: time.Second,
		Clock:   chrono.NewSystemClock(),
	})
	if err != nil {
		return err
	}

	res, err := sess.JumpHours(demoJumpDuration, demoMaxSteps)
	if err != nil {
		return err
	}

	eq := sess.Equilibrium()
	ledger := sess.Ledger()

	log.Info(
		ctx,
		"breadbored headless simulation complete",
		log.Any("epoch", sess.Epoch().Active().SilkscreenLabel()).
			Any("steps", res.Steps).
			Any("state", eq.OperatingState.String()).
			Any("credits", ledger.Credits.FormatSI(currency.DefaultPrecision)),
	)

	return nil
}
