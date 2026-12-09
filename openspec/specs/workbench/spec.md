# Workbench Circuit Equilibrium Specification

## Overview
The `breadbored` domain core (`internal/{physics,pipeline,epoch,diagnostics,session,save}`) simulates a pure diegetic hardware workbench: electrical/thermal/SNR/bandwidth equilibrium, active bench controls, bare-bones desk instrument unlocks, dual-tier failure (part blowout rework & thermal runaway brick), circular Board Respin momentum, phased 8-epoch progression, and deterministic Jump-Hour offline catch-up.

---

## Requirements

### Requirement: Equilibrium Physics and Bottlenecked Resource Pipeline
The workbench simulation MUST compute power draw ($P \propto C \cdot V^2 \cdot f$), temperature, signal integrity, and throughput `min(SampleRate, EffectiveClock, BusBandwidth) × Integrity` to advance `Samples`, `Ops`, `ValidatedFrames`, and `CRD` credits.

#### Scenario: Balanced nominal tick advances telemetry and funding
- **GIVEN** a `Bit 0` workbench within power and thermal limits clocked by `FakeClock`
- **WHEN** a simulation step of `time.Second` executes
- **THEN** operating state remains `StateNominal`, `Ops` and `ValidatedFrames` increase, `Credits` accrue, and telemetry windows record samples.

### Requirement: Active Bench Controls and Bare-Bones Instrument Gating
A fresh workbench MUST start bare-bones (fixed 5V rail, basic status indicators) and unlock desk instruments (`DMM`, `CC/CV PSU`, `Soldering Station`, `OSC-457b`, `Logic Analyzer`, `EMC Probe`) as permanent tools. Once unlocked, bench controls MUST allow tuning `Vcore`, `I_lim`, clock scaling, `JP1` override, and scope trigger anomaly capture (`R&D`).

#### Scenario: Unlocking bench tools expands instrumentation and persists across respins
- **GIVEN** a bare-bones `Bit 0` bench with no tools unlocked
- **WHEN** the player purchases `ToolBenchSupply` and later executes a Board Respin
- **THEN** programmable `Vcore`/`I_lim` controls become active and remain unlocked after the respin.

### Requirement: Dual-Tier Failure (Single-Part Rework vs. Thermal Runaway Brick)
Unprotected minor overloads MUST pop a specific component (`StatePartBlown` / `StateMagicSmoke`), halting output until reworked from the Parts Bin and granting first-time Failure Post-Mortem `R&D`. Sustained thermal runaway (ignoring critical heat warnings or abusing `JP1` override) MUST degrade board integrity to zero and brick the board (`StateBoardBricked`), requiring a full Board Respin. Engineered `Bit 1+` protection (`PTC Polyfuse`, `CC/CV`, `PID`) MUST clamp routine overloads non-destructively (`StatePolyfuseClamped` / `StateThermalThrottle`) unless `JP1` override is engaged.

#### Scenario: Minor Bit 0 overload pops a reworkable part vs. sustained runaway bricks the board
- **GIVEN** an unprotected `Bit 0` breadboard pushed slightly above rating
- **WHEN** overload triggers a blowout
- **THEN** the board enters `StatePartBlown`, logs a Failure Post-Mortem `R&D` insight, and resumes once powered down and reworked.
- **WHEN** critical thermal runaway (`>= 105°C`) is sustained until board integrity reaches `0%`
- **THEN** the board enters `StateBoardBricked` and requires a Board Respin to rebuild.

### Requirement: Circular Board Respin Momentum and Phased Epoch Sub-Goals
Both voluntary and brick-forced Board Respins MUST reset the active board's installed parts, temporary credits, and uptime streak while preserving Bench Tools, Reference Books, `R&D`, Certified Epoch Bits, and awarding permanent `RespinMomentum` multipliers. Each epoch (`Bit 0`..`Rev 7a`) MUST progress through ordered sub-phases (*Bring-Up -> Stabilize -> Optimize -> Burn-In Certification*) whose certified outcome feeds permanently into the next epoch.

#### Scenario: Voluntary respin builds momentum while preserving bench gear
- **GIVEN** a `Bit 0` run with unlocked `ToolMultimeter` and earned telemetry progress
- **WHEN** the player triggers a Board Respin
- **THEN** board parts reset to baseline, `ToolMultimeter` and `R&D` persist, and `RespinMomentum` increases for the next build.

### Requirement: Deterministic Jump-Hour Offline Catch-Up
`Session.JumpHours` MUST simulate elapsed offline durations in bounded deterministic chunks and return an immutable catch-up summary.

#### Scenario: Multi-hour offline catch-up
- **GIVEN** a stable workbench and an elapsed duration of `2 * time.Hour`
- **WHEN** `JumpHours(2*time.Hour)` executes
- **THEN** resources and uptime streaks advance deterministically matching stepped simulation without overflow or negative drift.
