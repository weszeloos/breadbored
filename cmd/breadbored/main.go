// Package main provides the headless simulation runner entrypoint for breadbored.
package main

import (
	"context"
	"os"
	"time"

	"github.com/weszeloos/breadbored/internal/workbench/repository/memory"
	"github.com/weszeloos/breadbored/internal/workbench/service"
	"github.com/weszeloos/spork/pkg/chrono"
	"github.com/weszeloos/spork/pkg/log"
	"github.com/weszeloos/spork/pkg/unit"
)

const (
	defaultRigID   = "workbench-bit0"
	defaultRigName = "Starter Breadboard"
	bootStep       = time.Second
)

func main() {
	ctx := context.Background()

	if err := runBootstrap(ctx); err != nil {
		log.Error(ctx, err, "breadbored bootstrap failed")
		os.Exit(1)
	}
}

func runBootstrap(ctx context.Context) error {
	clk := chrono.NewSystemClock()
	repo := memory.New()

	svc, err := service.New(repo, clk)
	if err != nil {
		return err
	}

	if _, err := svc.CreateStarter(ctx, defaultRigID, defaultRigName); err != nil {
		return err
	}

	wb, err := svc.Step(ctx, defaultRigID, bootStep)
	if err != nil {
		return err
	}

	log.Info(
		ctx,
		"breadbored workbench initialized",
		log.Any("epoch", wb.ActiveEpoch.SilkscreenLabel()).
			Any("frames", unit.FormatPlain(wb.Ledger.ValidatedFrames, unit.Ops, 0)).
			Any("budget", wb.Ledger.Budget.String()),
	)

	return nil
}
