# breadbored Roadmap

## Charter & Scope
`breadbored` ("Jump hours, quiet wires.") is the interactive hardware engineering, circuit equilibrium, and telemetry incremental simulation repository ("Silicon to System") within the workspace ecosystem.

## Boundary Guardrails (What This Repo Is NOT)
* **No Foundational Leaf Duplication**: Must consume `spork/pkg/errors`, `spork/pkg/chrono`, `spork/pkg/ring`, `spork/pkg/money`, and `spork/pkg/unit` rather than re-implementing foundational primitives.
* **No Generic Game-Engine Boilerplate**: Genre-agnostic simulation loops, geometric `BuyMax` curves, stat modifier pipelines, serializable PRNG/loot tables, prerequisite `dag` graphs, versioned save signing, and reusable Ebitengine widgets belong in the **shared game-foundation sibling repository** (see [`../notes/architecture/game_simulation_architecture.md`](../notes/architecture/game_simulation_architecture.md)).
* **No Storefront or Statutory Ledger Logic**: Commercial catalogue management (`purrvey`), binary asset storage (`blobbermouth`), and double-entry accounting (`dracoinian`) remain strictly outside this repository.
* **Strict Layer Separation**: Domain simulation models (`internal/<module>/model`) remain pure Go with zero Ebitengine/OpenGL or transport dependencies so headless CLI runners, tests, and servers share identical physics.

> **Architecture & Handoff Blueprint**: Before refactoring `internal/workbench`, review the proposed **12-module 4-layer decomposition** (`currency`, `catalog` → `inventory`, `automation`, `physics`, `pipeline`, `diagnostics`, `epoch`, `arena` → `session`, `save` → `client/{render,scope,ui,audio}`) and multi-conversation execution plan in [`../notes/architecture/game_simulation_architecture.md`](../notes/architecture/game_simulation_architecture.md).

---

## Trajectory & Horizons

### Horizon 1: Headless Clean Core & `Bit 0`–`Bit 1` Physics (In-Flight)
* **Workbench Equilibrium Engine (`internal/workbench`)**:
  * Domain models (`model`) for 8-Bit Status Register (`Bit 0`..`Bit 7` / `Rev 7a`), Power/Thermal/SNR/Bandwidth equilibrium flows, `OperatingState` (`StateNominal`, `StateMagicSmoke`, `StatePolyfuseClamped`, `StateThermalThrottle`, `StateBrownout`), and stockpiled resources (`Samples`, `Ops`, `Frames`, `Credits`, `RnD`).
  * Deterministic tick & Jump-Hour offline catch-up service (`service`) powered by `spork/pkg/chrono.Clock`, `spork/pkg/ring.Window`, `spork/pkg/unit.Quantity`, and `spork/pkg/money.Amount`.
  * In-memory state repository (`repository/memory`) and CLI simulation runner (`cmd/breadbored`).
* **Catalog & Bench Gear Foundation**:
  * Declarative definitions for discrete `Bit 0` components, `Bit 1` PCB protection circuits, bench diagnostic instruments (DMM, CC/CV Supply, Oscilloscope, Logic Analyzer), and reference bookshelf monographs.

### Horizon 2: Ebitengine 60 FPS GPU Client & Full 8-Bit Epochs (Next Planned)
* **Interactive Visual Arena & Oscilloscope HUD**:
  * Hardware-accelerated Ebitengine client rendering the central silicon die/breadboard node, DMA rings, transient EMI/voltage waves, live `spork/pkg/ring` oscilloscope traces, and workshop upgrade cards.
* **Epochs `Bit 2` through `Bit 7` (`Rev 7a`) & Certification Gates**:
  * Bare-metal MCU buses (`SPI`/`I2C`/`UART`), preemptive RTOS task scheduler & PID auto-tuners, RF burst banks & binary framing, time-series SLA streaks, Silicon Lottery binning rigs, and custom ASIC tape-out with Ant-Colony (`ACO`) routing.
* **Signed Save Snapshots (`internal/save`)**:
  * Versioned save serialization backed by `spork/pkg/blob` (`doppelbanger/blob/fs` locally) and authenticated with `spork/pkg/signature`.

### Horizon 3: Connected Cloud Sync & Hardware Ecosystem Bridge (Long-Term)
* **Cloud Sync, Leaderboards & Benchmark Records**:
  * Optional server sync over `octapii` (`REST` + `pkg/ws`) validating benchmark runs and offline Jump-Hour progressions deterministically.
* **Field Guide & Real-World Lab Companion**:
  * Optional non-intrusive codex linking mastered engineering concepts to real-world lab guides and kits served via `purrvey` and `blobbermouth`.

---

## Technical Debt & Maintenance
* Target Go 1.26.6 with strict module boundary isolation.
* Maintain >90% unit test coverage on simulation packages with table-driven tests and `go test -race` compliance.
