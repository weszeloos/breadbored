# Architecture Decision Record (ADR): Workbench Circuit Equilibrium and Tick Engine

## Status
Accepted

## Context
- **Need**: A pure Go, GUI-agnostic circuit equilibrium and idle resource simulation core drivable by Ebitengine, CLI balance tools, and cloud servers.
- **Problem**: Coupling tick math or circuit physics to rendering frames breaks headless testing, server validation, and deterministic offline "Jump Hour" catch-up.
- **Constraints**: Go 1.26.6 clean layer boundaries (`model`, `repository`, `service`), zero floating-point money (`spork/pkg/money`), and `-race` safety.

## Decisions
- **Boundary**: Domain logic resides in `internal/workbench/{model,repository,service}` with zero graphics imports; `cmd/breadbored` wires the runtime entrypoint.
- **Physics Equilibrium**: Each simulation step evaluates supply power (`W`), CMOS dynamic load ($P \propto C \cdot V^2 \cdot f$), thermal dissipation (`°C`), SNR (`dB`), and bus throughput bottlenecks.
- **Operating State Machine**: `Bit 0` overloads enter `StateMagicSmoke`; `Bit 1+` protection circuits convert overloads into non-destructive `StatePolyfuseClamped` or `StateThermalThrottle` alongside `StateNominal`.
- **Telemetry & Money**: Rolling voltage/thermal traces push into `spork/pkg/ring.Window`, quantities use `spork/pkg/unit.Quantity`, and credits use `spork/pkg/money.Amount`.
- **Error Strategy**: Invalid commands, missing rigs, and insufficient funds return typed errors from `spork/pkg/errors`.

## Consequences
### Positive
- Enables millisecond execution of multi-hour simulation balance suites using `spork/pkg/chrono.FakeClock` with zero windowing dependencies.
- Guarantees identical physics behavior across native desktop/mobile Ebitengine builds, WebAssembly, and authoritative cloud saves.

### Trade-offs & Mitigations
- Explicit mapping between pure `model.Workbench` state and repository schemas adds small boilerplate; mitigated by deterministic snapshot isolation.
