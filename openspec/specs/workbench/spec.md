# Workbench Circuit Equilibrium Specification

## Overview
The `internal/workbench` module simulates hardware circuit equilibrium (power, thermals, SNR, bandwidth), multi-stage idle resource pipelines, hybrid protection faults, and deterministic Jump-Hour offline progression.

---

## Requirements

### Requirement: Equilibrium Physics and Bottlenecked Resource Pipeline
The workbench `Service.Step` MUST compute power draw, temperature, signal integrity, and throughput `min(SampleRate, OpsRate, BusBandwidth) × Integrity` to advance `Samples`, `Ops`, `ValidatedFrames`, and fixed-point `Credits`.

#### Scenario: Balanced nominal tick advances telemetry and funding
- **GIVEN** a `Bit 0` workbench within power and thermal limits clocked by `FakeClock`
- **WHEN** `Step(ctx, id, time.Second)` executes
- **THEN** status remains `FaultNone`, `Ops` and `ValidatedFrames` increase, `Credits` accrue in `money.ZAR()`/`CRD`, and telemetry windows record samples.

#### Scenario: Unprotected Bit 0 overload triggers Magic Smoke vs Bit 1 Polyfuse clamp
- **GIVEN** clock and voltage pushed beyond supply/thermal ratings on `Bit 0` (unprotected) versus `Bit 1` (polyfuse installed)
- **WHEN** `Step(ctx, id, time.Second)` executes
- **THEN** `Bit 0` enters `FaultMagicSmoke` halting active yield with an R&D failure insight, whereas `Bit 1` enters `FaultPolyfuseTripped` throttling safely without part loss.

### Requirement: Deterministic Jump-Hour Offline Catch-Up
`Service.JumpHours` MUST simulate elapsed offline durations in bounded deterministic chunks and return an immutable catch-up summary.

#### Scenario: Multi-hour offline catch-up
- **GIVEN** a stable workbench and an elapsed duration of `2 * time.Hour`
- **WHEN** `JumpHours(ctx, id, 2*time.Hour)` executes
- **THEN** resources and uptime streaks advance deterministically matching stepped simulation without overflow or negative drift.
