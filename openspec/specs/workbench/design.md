# Architecture Decision Record (ADR): Pure Bench Instrument Workbench, Equilibrium & Circular Respin Engine

## Status
Accepted (Updated 2026-12-05 — Pure Bench Instrument Pivot)

## Context
- **Need**: A pure Go, GUI-agnostic circuit equilibrium, active bench control, and circular Board Respin simulation core drivable by Ebitengine, CLI balance tools, stress bots, and cloud servers.
- **Problem**: Coupling tick math or circuit physics to rendering frames breaks headless testing, server validation, and deterministic offline "Jump Hour" catch-up. Additionally, tower-defense projectiles/orbs (`internal/arena`) clashed visually and mechanically with the diegetic ESD workbench and `OSC-457b` instrument aesthetic.
- **Constraints**: Go 1.26.6 clean 4-layer boundaries (`internal/{currency,catalog}` -> `{inventory,automation,physics,pipeline,diagnostics,epoch}` -> `{session,save}` -> `client/{render,scope,ui,audio}`), `sprocketry` shared game-engine primitives, zero floating-point money (`spork/pkg/money`), and `-race` safety.

## Decisions
- **Pure Bench Instrument Boundary**: Retire tower-defense wave/orb gameplay (`internal/arena` projectiles & `render/waves.go`); keep `JP1` Override Jumper and all visual feedback grounded on the physical board and earned bench instruments.
- **Bare-Bones Desk & Active Controls**: Desk instruments gate on `catalog.ToolMask` and persist across respins. Active bench setpoints (`Vcore`, `I_lim`, clock scaling, scope trigger capture) feed directly into `physics.CircuitSpec` and `diagnostics`.
- **Physics Equilibrium**: Each simulation step evaluates supply power (`W`), CMOS dynamic load ($P \propto C \cdot V^2 \cdot f$), thermal dissipation (`°C`), SNR (`dB`), and bus throughput bottlenecks.
- **Dual-Tier Operating & Failure State Machine**: Minor unprotected overloads enter `StatePartBlown` (`StateMagicSmoke`) requiring bench rework; sustained thermal runaway / `JP1` abuse degrades board integrity to `StateBoardBricked`, triggering a full **Board Respin**. `Bit 1+` protection circuits convert routine overloads into non-destructive `StatePolyfuseClamped` or `StateThermalThrottle`.
- **Circular Respin & Phased Long-Arc Epochs**: Voluntary or brick-forced Board Respins convert short-run (hours-to-days) progress into permanent `RespinMomentum` while preserving Bench Gear, Books, `R&D`, and Certified Bits. Each epoch (`Bit 0`..`Rev 7a`) advances through ordered sub-phases whose certified outcomes chain into the next epoch.
- **Telemetry & Money**: Rolling voltage/thermal traces push into `spork/pkg/ring.Window`, quantities use `spork/pkg/unit.Quantity`, and credits use `spork/pkg/money.Amount` via `internal/currency`.
- **Error Strategy**: Invalid commands, missing rigs, and insufficient funds return typed errors from `spork/pkg/errors`.

## Consequences
### Positive
- Aligns mechanics 100% with the diegetic ESD workbench, `OSC-457b` CRT, and 2U EIA Settings Rack aesthetic.
- Enables millisecond execution of multi-run / multi-month progression balance suites using `spork/pkg/chrono.FakeClock` and `sprocketry/pkg/playtest` with zero windowing dependencies.
- Guarantees identical physics behavior across native desktop/mobile Ebitengine builds, WebAssembly PWA, and authoritative cloud saves.

### Trade-offs & Mitigations
- Retiring `internal/arena` removes the existing wave-interception code path; mitigated by clean phased rollout (`r20`–`r25+`) where each session lands a self-contained, `make commit`-green slice.
