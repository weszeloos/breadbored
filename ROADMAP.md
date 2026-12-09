# breadbored Roadmap

## Charter & Scope
`breadbored` ("Jump hours, quiet wires.") is the interactive hardware engineering, circuit equilibrium, and telemetry incremental simulation repository ("Silicon to System") within the workspace ecosystem.

## Boundary Guardrails (What This Repo Is NOT)
* **No Foundational Leaf Duplication**: Must consume `spork/pkg/errors`, `spork/pkg/chrono`, `spork/pkg/ring`, `spork/pkg/money`, and `spork/pkg/unit` rather than re-implementing foundational primitives.
* **No Generic Game-Engine Boilerplate**: Genre-agnostic simulation loops, geometric `BuyMax` curves, stat modifier pipelines, serializable PRNG/loot tables, prerequisite `dag` graphs, versioned save signing, and reusable Ebitengine widgets live in [`sprocketry`](../sprocketry/) (`pkg/...` + `pkg/ebitkit`).
* **No Tower-Defense Arena**: `breadbored` is a **pure diegetic hardware workbench & active equilibrium incremental**; arcade wave-defense / orbiting-orb gameplay is retired from this repo and reserved for a separate `sprocketry` title.
* **No Storefront or Statutory Ledger Logic**: Commercial catalogue management (`purrvey`), binary asset storage (`blobbermouth`), and double-entry accounting (`dracoinian`) remain strictly outside this repository.
* **Strict Layer Separation**: Domain simulation packages (`internal/{currency,catalog,inventory,automation,physics,pipeline,diagnostics,epoch,session,save}`) remain pure Go with zero Ebitengine/OpenGL or transport dependencies so headless CLI runners, stress bots, and servers share identical physics.

> **Master Design & Session Plans**: Full core-concept specification, bare-bones desk progression, circular Board Respin economy, and per-session `r20+` plans live in [`/Users/weszeloos/idle/IDEAS.md`](file:///Users/weszeloos/idle/IDEAS.md) and [`../notes/architecture/game_simulation_architecture.md`](../notes/architecture/game_simulation_architecture.md).

---

## Trajectory & Horizons

### Horizon 1: Clean Core, `sprocketry` Integration & Diegetic Lab Client (`r01`–`r19` — Complete)
* **Headless 4-Layer Domain Core (`a3d3fcc`)**: Decomposed `breadbored` onto `sprocketry` (`currency`, `catalog`, `inventory`, `automation`, `physics`, `pipeline`, `diagnostics`, `epoch`, `session`, `save`) with `//go:build stress` 4-bot progression suite and signed snapshots.
* **60 FPS Ebitengine Lab Client & Wasm PWA (`r01`–`r19`)**:
  * `OSC-457b` 5:4 center-CRT oscilloscope (`crt.kage`, phosphor trails, 4 display themes, `PERS`/`ILLUM` dials, `AC/DC`, `GAIN`, `TRIG`, `VIEW: MAX`).
  * Split 2U 19-inch EIA Settings Rack (`r17`–`r18`) with 3D bat switches, spoked EIA-481 SMD reels, clear acrylic faceplate swatch drawer, RFID access badge, and hazard-guarded `Bench Wipe`.
  * ESD-Safe Mat workbench (`r19`) with `Rev 0` breadboard through `Rev 7a` ENIG custom ASIC centerpieces and built-in PNG screenshot capture.

### Horizon 2: Pure Bench Instrument Pivot, Logistics & Field-Unit Arc (`r20`–`r36` — In Progress)
Each phase is scoped as an independent, single-session implementation pass:
* **Phase 1 (`r20`) — Retire Arena, Bare-Bones Desk Progression & Bench Polish *(Built in Working Tree)***: Remove tower-defense waves/orbs (`internal/arena` & `render/waves.go`); gate physical desk instruments/props (`DMM`, `CC/CV PSU`, `Iron`, `OSC-457b`, `Logic Analyzer`, `EMC Probe`) on unlocked tools; add grounded power leads, clickable `JP1` shunt, cm ruler + molded parts tray, 8 epoch boards (`Rev 0`–`Rev 7a`), and clock-synced LEDs + thermal glow.
* **Phase 2 (`r21`) — Active Bench Controls & Live Inspection *(Built in Working Tree)***: Add tunable `Vcore`, `I_lim`, and clock controls on the PSU/bench, interactive component/tool hover & click readouts, and clickable `OSC-457b` transient glitch trigger capture awarding `R&D Insights`.
* **Phase 3 (`r22`) — Dual-Tier Failure (Rework & Thermal Brick) *(Built in Working Tree)***: Implement physical Bench PSU chassis (fixed `+5V` → programmable `CC/CV` PSU with board lead clip/unclip + rail toggle), single-part blowout (`StatePartBlown` + Magic Smoke + bench rework swap + Failure Post-Mortem `R&D`), sustained thermal runaway / `JP1` override board bricking (`StateBoardBricked` + Board Respin), and save schema v2 migration.
* **Phase 4 (`r23`) — Parts Bin Reserves, Order Lead Times & Workbench Build Queue *(Built in Working Tree)***: Separate Parts Bin spare stock from ordered parts (shipping/fab lead time + `CRD` rush premium + bulk MOQ reels) and add a persistent single-bench build queue advancing deterministically across Jump Hours (save schema v3 migration).
* **Phase 5 (`r24`) — Finite Board Real Estate & Tethered Field-Unit Bay *(Built in Working Tree)***: Add finite board slot/footprint budgets per epoch (`Rev 0` tie-point rows → `Rev 1+` PCB `mm²`) with spatial trade-offs, plus the tethered Autonomous Field Unit electronics bay beside the ESD mat (`UnitRole` / `CreatureArchetype` persisted in save schema v4).
* **Phase 6 (`r25`) — Circular Board Respin, Qualification Stress Profiles & Grading Bands *(Built in Working Tree)***: Add EVT/DVT Qualification Stress Profiles (*Thermal Soak*, *Load-Step/Burst*, *EMI Immunity*) with `Standard`/`Spec-Grade`/`Golden` bands, plus Voluntary & Brick-Forced Respins preserving Bench Gear, Books, R&D, Certified Bits, and Parts Bin spares while granting `RespinMomentum` (save schema v5 migration).
* **Phase 7 (`r26`) — Bench Tasks Tier 1: Mat Contention & Board Salvage / Recycling *(Built in Working Tree)***: Add physical ESD mat side-board slot + shared instrument locking (`PSU`/`DMM`/`Iron`/`Scope`/`LA`), and Tier 1 Scrap Board Salvage (reflow/desolder + optional `DMM` verification) to harvest spares into the Parts Bin as an active counter to lead times (save schema v6 migration).
* **Phase 8 (`r27`) — Bench Tasks Tiers 2–3: Ad-Hoc Repairs, Commissions & Fair Local Decks *(Built in Working Tree)***: Add `internal/jobs` for tool-gated repairs and custom commissions competing for spares/tools in exchange for `CRD`, donor parts, `R&D`, and Supplier Rep (shorter lead times / lower bulk reel MOQ), dealt fairly via a deterministic Shuffle-Bag cohort deck (`sprocketry/pkg/rng`, save schema v7 migration).
* **Phase 9 (`r28`) — Externalized Ecosystem Job Pack Contract & Sync *(Built in Working Tree)***: Define signed declarative job-pack DTOs in `breadbored/pkg/api/jobpack` (`platato`-compatible), verified via `spork/pkg/signature`, cached in `doppelbanger/blob/fs`, and synced from `octapii`/`blobbermouth` with equalized cohort reward budgets.
* **Phase 10 (`r29`) — Epoch Sub-Phase Framework & `Bit 0` Analog Macros**: Break epochs into ordered sub-phases (*Bring-Up -> Stabilize -> Optimize -> Qualify*) across `catalog`, `epoch`, `session`, `save`, and `ui`, plus `Bit 0` graded Analog Reference Macros.
* **Phase 11 (`r30`) — `Bit 1` Power Architecture & `Bit 2` MCU Buses**: `Bit 1` LDO vs. Buck trade-off + Polyfuses + Certified Power Brick carryover, and `Bit 2` MCU Clock Prescaler + `UART`/`SPI`/`I2C` Logic Analyzer timing + HAL Driver carryover.
* **Phase 12 (`r31`) — `Bit 3` Deep Subsystem: Embedded RTOS**: Zero-sum RTOS task time-slicing, SRAM/CPU budgets, and tunable PID/DVFS thermal-control curves.
* **Phase 13 (`r32`) — `Bit 4` Deep Subsystem: Edge RF**: Capacitor Burst Banks, impedance/EMC shielding trade-offs, and Binary/CRC packet framing over noisy channels.
* **Phase 14 (`r33`) — `Bit 5` Deep Subsystem: Telemetry Broker**: Five-Nines (`99.999%`) stability streams, SLA drop budgets, and live telemetry broker ingestion.
* **Phase 15 (`r34`) — `Bit 6` Deep Subsystem: Automated Fab & Silicon Binning**: Pick-and-Place Fab queues, automated BOM procurement, and Silicon Lottery die binning (`STD` / `GOLDEN` / `SCRAP`).
* **Phase 16 (`r35`) — `Bit 7` / `Rev 7a` ASIC Synthesis & Core Spec Export**: Custom ASIC Mask Synthesis, `ACO` routing heuristics, full autonomous field-unit wake-up, and `spork/pkg/signature`-signed `Rev 7a` Core Spec export in `breadbored/pkg/api`.
* **Phase 17 (`r36`) — Cosmetic Faceplates, Calibration Decals & Ecosystem Sync**: Unlockable instrument faceplate finishes & calibration decals (`CAL DUE: REV 7a`, `"SKIP 8 — DO NOT RELABEL"`) plus optional offline-first `octapii`/`blobbermouth` cloud save & benchmark sync hooks.

### Horizon 3: Connected Cloud Sync & Hardware Ecosystem Bridge (Long-Term)
* **Cloud Sync, Leaderboards & Benchmark Records**:
  * Optional server sync over `octapii` (`REST` + `pkg/ws`) validating benchmark runs and offline Jump-Hour progressions deterministically.
* **Cosmetic Skins, Contests & Field Guide**:
  * Optional non-intrusive codex and community faceplate skins/contests backed by `blobbermouth`, `purrvey`, and `dracoinian`.

---

## Technical Debt & Maintenance
* Target Go 1.26.6 with strict module boundary isolation.
* Maintain >90% unit test coverage on simulation packages with table-driven tests and `go test -race` compliance.
