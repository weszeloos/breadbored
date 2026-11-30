# breadbored

Jump hours, quiet wires.

<p align="center">
  <img src="docs/assets/hero.png" alt="breadbored - Jump hours, quiet wires." width="800" />
</p>

Interactive hardware engineering, circuit equilibrium, and telemetry simulation engine scaling from discrete breadboards to autonomous custom silicon fleets.

[![xc compatible](https://xcfile.dev/badge.svg)](https://xcfile.dev)

## Charter

`breadbored` is the interactive electronics workbench, circuit physics simulator, and incremental systems-engineering experience ("Silicon to System") for the workspace ecosystem. It bridges playful, long-running idle resource equilibrium with authentic electrical and systems engineering principles:
* Uses [`spork/pkg/chrono`](../spork/) for deterministic simulation ticks, jump-hour offline catch-up, and virtual time-travel testing (`FakeClock`).
* Uses [`spork/pkg/ring`](../spork/) for zero-allocation oscilloscope waveform buffers and sliding signal ripple/SNR windows.
* Uses [`spork/pkg/unit`](../spork/) for wide-range normalized SI, plain, grouped, and IEC physical/digital quantity math (`mV`, `mW`, `GHz`, `KiB`, `ops/s`).
* Uses [`spork/pkg/money`](../spork/) for exact fixed-point hardware budgets, component BOM procurement, and SLA uptime contract payouts.
* Uses [`spork/pkg/blob`](../spork/) and [`spork/pkg/signature`](../spork/) (backed locally by [`doppelbanger/blob/fs`](../doppelbanger/)) for atomic, tamper-signed save snapshots.
* Uses [`spork`](../spork/) for shared leaf primitives (`pkg/errors`, `pkg/log`, `pkg/metrics`, `pkg/trace`).

---

## Domain Lexicon

`breadbored` grounds every game and simulation mechanic in real electrical engineering, horology, and systems architecture:

| Term | Concept | Engineering & Gameplay Role |
| :--- | :--- | :--- |
| **`Workbench`** | The Active Rig | The live circuit, power rail, thermal solution, MCU/RTOS stack, and diagnostic instruments under load. |
| **`Equilibrium`** | Flow Balance | Real-time balance across Power (`W`), Thermals (`°C`), Signal-to-Noise Ratio (`dB`), and Bus Bandwidth (`B/s`). |
| **`Magic Smoke`** | Unprotected Fault | Early-epoch discrete part burnout when unprotected rails exceed current or thermal ratings before polyfuses are engineered. |
| **`Jump Hour`** | Offline Catch-Up | Precision horological & capacitor-bank time-leap evaluating deterministic elapsed simulation windows via `spork/pkg/chrono`. |
| **`Status Byte`** | The 8 Epochs | Master 8-bit register (`Bit 0` Breadboard through `Bit 7` / `Rev 7a` Custom ASIC) unlocked via multi-step burn-in certifications. |
| **`Bench Gear`** | Diagnostic Unlocks | Functional lab instruments (DMM, CC/CV Supply, Oscilloscope, Logic Analyzer, EMC Probe) that unlock telemetry visibility and control. |
| **`Reference Shelf`** | Engineering Tomes | Collected technical monographs unlocking circuit formulas, design macros, and R&D insights. |

---

## Core Capabilities

1. **Deterministic Circuit & Resource Equilibrium**: Simulates CMOS dynamic power ($P \propto C \cdot V^2 \cdot f$), thermal throttling, SNR bit-flip rates, and bottlenecked pipeline throughput (`Samples` + `Ops` + `Bandwidth` → `Validated Telemetry`).
2. **8-Bit Epoch Progression & Stress Certifications**: Multi-stage engineering transitions (`Bit 0` to `Bit 7` / `Rev 7a`) gated by physical limits (parasitic capacitance, superloop starvation, RF burst sag, silicon variance) and live burn-in tests.
3. **Hybrid Protection Evolution**: Progresses organically from raw `Bit 0` breadboard "Magic Smoke" pops to `Bit 1` PTC polyfuses/Zener clamps, `Bit 3` PID/DVFS firmware loops, and `Bit 5+` Five-Nines (`99.999%`) self-healing SLA fleets.
4. **Multi-Frontend Clean Core**: Pure headless Go domain modules (`internal/workbench`) drivable identically by CLI balance harnesses, native 60–120 FPS Ebitengine GPU viewports, and cloud synchronization APIs.

---

## Strict Boundaries (What This Repo Is NOT)

* **No Universal Infrastructure Primitives**: Generic ring buffers, fixed-point money, SI unit formatters, clocks, and error primitives live strictly upstream in [`spork`](../spork/).
* **No Storefront Checkout or Catalogue Hosting**: Physical hardware e-commerce, product ranging, digital `.glb`/PDF asset vaults, and statutory accounting belong strictly to [`purrvey`](../purrvey/), [`blobbermouth`](../blobbermouth/), and [`dracoinian`](../dracoinian/).
* **Zero Production Pollution of Sibling Services**: Operational microservices never import simulation hazards or synthetic stimuli from `breadbored`.
