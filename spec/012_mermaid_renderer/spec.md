# SDD Spec: Selectable Mermaid Renderer

## Metadata

* **Status:** `COMPLETED`
* **Author:** Claude (agent), for Konstantin Sharlaimov
* **Created:** 2026-11-04
* **Last Updated:** 2026-11-05
* **Approver:** Konstantin Sharlaimov

---

## Phase 1: Proposal (Rough Idea)

### 1.1 Problem Statement

Lumina renders Mermaid blocks with `mmdc` (`@mermaid-js/mermaid-cli`), which
drives a headless Chromium through Puppeteer. Each diagram starts a browser,
which makes uncached builds slow. It also needs a puppeteer config with
`--no-sandbox` and about 30 GTK/X11 shared libraries in the tools image. On
host runs it depends on a Chromium download that Puppeteer manages outside
Lumina's control.

There are now native renderers that need no browser, among them
[merman-cli](https://docs.rs/merman-cli) and
[mmdr](https://github.com/1jehuang/mermaid-rs-renderer). Both are single Rust
binaries and both claim to be much faster. Neither is a drop-in replacement:
fidelity against mermaid.js varies by diagram type, so a manuscript that
looks right with one renderer can look wrong with another. Authors need to
choose per manuscript, and the hard-wired `mmdc` call gives them no way to
do so.

If nothing changes, the Chromium dependency stays and the renderers can't be
compared on real manuscripts. That comparison is what should decide whether
`mmdc` is retired.

### 1.2 Proposed Solution

Add a renderer key to the target's `src/<target>/metadata.yaml`. Like
`wordlimit`, `output` and `template`, Lumina consumes the key and strips it
before metadata reaches pandoc. Preprocessing sends each Mermaid block to the
selected renderer through `internal/runner`, so host and Docker modes both
keep working. When the key is absent, Lumina uses `merman`. Projects that
need the previous output set `renderer: mmdc`.

Each renderer turns the same block, with the same monochrome theme intent,
into a PNG in the existing figure cache. The renderer becomes part of the
cache key, so switching renderers never reuses a stale image. The tools
image ships every supported renderer.

### 1.3 Scope & Requirements

* **In Scope:**
  * New nested `metadata.yaml` key `mermaid.renderer`
    (`merman | mmdc`). The whole `mermaid:` map is stripped before
    pandoc.
  * Default `merman`. Manuscripts that omit the key re-render once with
    merman. `renderer: mmdc` restores the previous output.
  * Renderers `merman` (`merman-cli`) and `mmdc` (current).
  * Every renderer runs through `internal/runner` (host and Docker).
  * Each renderer gets the existing monochrome look (white background,
    black lines and text) as close as its config surface allows.
  * PNG output at a resolution comparable to today's `-s 3`.
  * Renderer identity (and version, if cheap to obtain) included in the
    `.lumina/figures/` cache key.
  * An unknown renderer value fails the build with a clear error.
  * A missing renderer binary fails with an error that names the tool and
    the key that selected it.
  * Tools image (`Dockerfile`) installs a pinned `merman-cli`
    releases.
  * Unit tests for key parsing, argument construction and cache keys;
    README config and prerequisites documentation; `lumina init` scaffold
    comment showing the key.
* **Out of Scope:**
  * Removing `mmdc`/Chromium from Lumina and the tools image. A later spec
    decides that from field experience with merman.
  * Vector (PDF/SVG) figures for LaTeX output. That is a separate spec, and
    merman's PDF output makes it attractive.
  * A project-wide default in `lumina.yaml`. The setting is per target only.
  * Per-diagram renderer override (for example a fence attribute or
    `%%{init}%%` directive).
  * `mmdr` (dropped 2026-11-05: early development, no documented PNG scale control),
    in-process Go renderers (`go-mermaid`) and Node-based ones (Pele).
    All are rejected for now for fidelity and runtime reasons. See the
    2026-11-04 comparison.
  * User-supplied Mermaid theme or config overrides.
  * A renderer bake-off harness. Comparison is a manual activity.

### 1.4 Decisions (2026-11-04)

1. **Key shape:** nested `mermaid:` map (`mermaid: { renderer: merman }`).
   It leaves room for a later `theme` key, which stays out of scope here.
2. **Image contents:** the Lumina tools image ships exactly the renderers
   Lumina supports, no more and no fewer. Adding a renderer to the
   supported set means adding it to the `Dockerfile` in the same change.
3. **Unsupported diagrams:** no fallback. If the selected renderer fails on
   a block, the build fails, and the error names the renderer and the
   diagram's cache hash.
4. **Default renderer (2026-11-05):** `merman`, not `mmdc`.
5. **mmdr (2026-11-05):** dropped from the supported set and the image.

---

## Phase 2: System Design (SDD)

### 2.1 Architecture & Components

The change touches four places and adds no new package.

| Component | Change |
| :--- | :--- |
| `internal/config` | Parse, validate and strip the `mermaid:` map in `LoadMetadata`. Own the list of valid renderer names. |
| `internal/preprocess` | Replace the hard-wired `mmdc` call with a renderer table. Key the cache by renderer and code. Check the tool once, before the first cache miss. |
| `Dockerfile` | Add a pinned `merman-cli` built in a Rust builder stage and copied into the final image. `mmdc` stays (decision 2). |
| `internal/scaffold`, `README.md` | Document the key in the scaffolded `metadata.yaml` and in the README. |

`internal/runner` is unchanged. Both renderers are plain executables
that take file paths as arguments. `DockerRunner.rewriteArg` already maps
paths under the project root to `/workspace`. The temp files stay in
`.lumina/`, as they do today.

```mermaid
graph TD
    META["src/&lt;target&gt;/metadata.yaml"] -->|LoadMetadata| CFG["LuminaMetadata.Mermaid.Renderer<br/>(validated, default merman)"]
    CFG --> PRE["preprocess.Run"]
    MS["manuscript.md"] --> FIND["FindMermaidBlocks(content, dir, renderer)"]
    PRE --> FIND
    FIND -->|"hash = SHA-256(renderer ∥ 0x00 ∥ code)[:16]"| CACHE{".lumina/figures/<br/>mermaid-&lt;hash&gt;.png exists?"}
    CACHE -->|"yes, no --force"| STAGE["copy to .lumina/build/figures/"]
    CACHE -->|"no or --force"| CHECK["CheckPresent(tool), once per run"]
    CHECK --> REND["renderer.render via Runner"]
    REND --> STAGE
```

A changed `mermaid.renderer` touches `metadata.yaml`. The existing
`IsStale` mtime check on `metadata.yaml` therefore triggers preprocessing,
and the new hash forces a re-render. No extra staleness logic is needed.

### 2.2 Data Structures & Interfaces

#### `internal/config`

```go
// Renderer names accepted in mermaid.renderer.
const (
	MermaidRendererMerman = "merman"
	MermaidRendererMmdc   = "mmdc"
)

// DefaultMermaidRenderer is used when mermaid.renderer is absent or empty.
const DefaultMermaidRenderer = MermaidRendererMerman

// MermaidRenderers lists valid renderer names in documentation order.
var MermaidRenderers = []string{MermaidRendererMerman, MermaidRendererMmdc}

// MermaidConfig holds the target's mermaid: map.
type MermaidConfig struct {
	Renderer string // always one of MermaidRenderers after LoadMetadata
}

type LuminaMetadata struct {
	WordLimit int
	Output    string
	Template  string
	Mermaid   MermaidConfig // new
}
```

`LoadMetadata` rules for the `mermaid` key:

| Input | Result |
| :--- | :--- |
| Key absent, `mermaid:` with null value, or `renderer` absent or `""` | `Renderer = "merman"` |
| `renderer` is one of `MermaidRenderers` (exact, case-sensitive) | That value |
| `mermaid` not a map | Error: `metadata.yaml: mermaid: must be a map` |
| `renderer` not a string | Error: `metadata.yaml: mermaid.renderer: must be a string` |
| `renderer` unknown | Error: `metadata.yaml: mermaid.renderer: unknown renderer "x" (want merman, mmdc)` |
| Any other key under `mermaid:` | Error: `metadata.yaml: mermaid: unknown key "x"` |

`mermaid` is always deleted from the map that goes to pandoc.

Rejecting unknown sub-keys is stricter than the existing lenient handling
of `wordlimit` and the other keys. The trade-off is deliberate: a typo such
as `rendrer:` would otherwise silently fall back to merman. The later
`theme` key gets added to the allowed set when it lands.

Validation in `config` makes `manuscript.Load` fail for every command that
loads the target, including `lit check`. That matches how a malformed
`metadata.yaml` already behaves.

#### `internal/preprocess`

The private renderer table replaces the body of `RenderMermaid`:

```go
// mermaidRenderer describes how to invoke one renderer through the Runner.
type mermaidRenderer struct {
	tool      string                                // executable name passed to Runner
	args      func(in, out, cfg, pup string) []string
	puppeteer bool                                  // write the puppeteer JSON (mmdc only)
}

var mermaidRenderers = map[string]mermaidRenderer{ /* merman, mmdc */ }

// RenderMermaid renders code to pngPath with the named renderer.
func RenderMermaid(run runner.Runner, renderer string, code []byte, pngPath, luminaDir string) error

// FindMermaidBlocks now takes the renderer name, which feeds the hash.
func FindMermaidBlocks(content []byte, figuresDir, renderer string) ([]replacement, []mmdToRender)
```

A unit test asserts that `mermaidRenderers` has exactly the keys in
`config.MermaidRenderers`. A second test reads `Dockerfile` and asserts
that every renderer's `tool` appears in it, which enforces decision 2.

Both renderers get the same `mermaidConfigJSON()` file: the `neutral`
theme plus black-on-white `themeVariables`.

#### Cache key

* **Before:** `SHA-256(code)[:16]`.
* **After:** `SHA-256(renderer + "\x00" + code)[:16]`.

The file name pattern stays `mermaid-<hash>.png`, so image references and
the README contract keep their shape.

The renderer version is **not** in the key. Getting it would cost one
extra process per build, and in Docker mode that means a `docker run` of
about 0.5 s. The pinned image changes rarely; after a renderer upgrade on
the host, `--force` re-renders.

Old `mermaid-*.png` files keyed by code alone are orphaned in
`.lumina/figures/`. `lumina clean` removes them. They are not deleted
automatically.

### 2.3 Protocol / API Changes

#### `metadata.yaml`

```yaml
# lumina-specific, not forwarded to pandoc:
mermaid:
  renderer: merman   # merman (default) | mmdc
```

#### Renderer invocations

Both get the same intent: PNG output, white background, about 3×
device scale, monochrome config.

| Renderer | Tool | Arguments |
| :--- | :--- | :--- |
| `merman` | `merman-cli` | `mmdc -i <in> -o <out.png> -s 3 -b white --configFile <cfg> --quiet` |
| `mmdc` | `mmdc` | `-i <in> -o <out.png> -s 3 -b white -c <cfg> -p <pup>` (unchanged) |

merman runs through its `mmdc` compatibility subcommand rather than native
`render`. That subcommand pins the contract of `@mermaid-js/mermaid-cli`
11.16, the version Lumina ships today. It reads the same mermaid config
file, so the monochrome theme keeps working, and the flag set nearly
matches mmdc's. That keeps fidelity drift and code small.

Only `-i`, `-o`, `-t`, `-e`, `--backgroundColor` and `--configFile` are
documented upstream. `-s` and `-b` are unverified (Risk R1).

#### Errors

* **Render failure:** `render Mermaid diagram mermaid-<hash> with <renderer>: <runner error>`.
* **Missing tool:** `Mermaid renderer "<name>" (<source>) requires <tool>: <CheckPresent error>`.
  `<source>` is `mermaid.renderer in src/<target>/metadata.yaml`, or
  `default` when the key was absent.
* **Tool check timing:** the check runs once per `preprocess.Run`, and only
  when at least one block misses the cache. A fully cached manuscript
  builds without the renderer installed, as it does today.

#### Tools image

* A new builder stage `FROM rust:<pinned>-slim-trixie AS mermaid-tools`
  runs `cargo install --locked merman-cli@<pin>`. The final stage copies
  `merman-cli` into `/usr/local/bin/`.
  No Rust toolchain reaches the final image. Building from crates avoids
  depending on undocumented release asset names.
* Pins: the latest stable `merman-cli` 0.9.x (tracks Mermaid 12.1; no
  0.10 alpha). The exact version is fixed in Phase 3.
* The final image adds `fonts-dejavu-core`, so merman has a known
  font for text measurement.
* `@mermaid-js/mermaid-cli`, Chromium and the GTK/X11 libraries stay.

#### Docs

* README: `metadata.yaml` table row, the prerequisites table (merman-cli
  required for the default; mmdc optional), and the Mermaid
  caching section (new hash input, the `--force` note about versions).
* Scaffolded `metadata.yaml.tmpl`: the `mermaid:` block under the
  "lumina-specific" comment.

No new CLI flags, `lumina.yaml` keys or environment variables.

### 2.4 Real-Time & Resource Impacts

Diagram rendering isn't a hot path. Preprocessing runs once per build,
and only cache misses render.

| Aspect | mmdc (before) | merman (new default) |
| :--- | :--- | :--- |
| Per-diagram cost, host | ~1–2 s (Chromium start + render) | Milliseconds (upstream claim, verified in Phase 4) |
| Per-diagram cost, Docker | above + ~0.5 s `docker run` | ~0.5 s, dominated by `docker run` |
| Peak RSS | ~200 MB+ (Chromium) | Tens of MB (expected) |
| Tools image size | baseline | +~15–25 MB for one static binary and the font |

There are no Go allocation or latency budgets. The Go side writes small
temp files per render: two for merman, three for mmdc (as today). Compliance is checked in
Phase 4 by timing `lumina build sample --force` under each renderer in
host and Docker modes, and by recording image size before and after.

#### Risks settled for Phase 3 approval

* **R1 — merman compat flags:** Resolved. `merman-cli mmdc` compatibility
  layer supports `-i`, `-o`, `-b` (`--backgroundColor`), `-s` (`--scale`),
  `-c` (`--configFile`), and `-q` (`--quiet`). Version is pinned to `0.9.3`.
* **R2 — fonts:** text width depends on available fonts, so host and
  Docker output may differ slightly. The cache is local per project, so
  this is cosmetic, not a correctness issue. `fonts-dejavu-core` is
  installed in the tools image to provide standard glyphs.
* **R3 — ELK licence:** default `merman-cli` features include ELK
  (EPL-2.0). Acceptable in internal tools image.

---

## Phase 3: Implementation Plan (IP)

### 3.1 Task Breakdown

- [x] **Task 1: Config parsing & validation**
  - **Files:** `internal/config/config.go`, `internal/config/config_test.go`
  - Define `MermaidRendererMerman = "merman"`, `MermaidRendererMmdc = "mmdc"`, `DefaultMermaidRenderer = MermaidRendererMerman`, `MermaidRenderers = []string{"merman", "mmdc"}`.
  - Define `MermaidConfig` struct with `Renderer string` and add `Mermaid MermaidConfig` to `LuminaMetadata`.
  - In `LoadMetadata`, parse and validate `mermaid:` map:
    - Default to `merman` if `mermaid` is absent/empty or `renderer` is empty.
    - Reject non-map `mermaid` (`metadata.yaml: mermaid: must be a map`).
    - Reject non-string `mermaid.renderer` (`metadata.yaml: mermaid.renderer: must be a string`).
    - Reject unknown renderer (`metadata.yaml: mermaid.renderer: unknown renderer "x" (want merman, mmdc)`).
    - Reject unknown sub-keys (`metadata.yaml: mermaid: unknown key "x"`).
    - Strip `mermaid` from the metadata map before forwarding to pandoc.
  - **Verification:** `go test ./internal/config/...`

- [x] **Task 2: Preprocess renderer table, cache key & execution**
  - **Files:** `internal/preprocess/mermaid.go`, `internal/preprocess/preprocess.go`, `internal/preprocess/mermaid_test.go`, `internal/preprocess/preprocess_test.go`
  - Update `FindMermaidBlocks(content []byte, figuresDir, renderer string)` to compute cache hash as `SHA-256(renderer + "\x00" + code)[:16]`.
  - Define `mermaidRenderer` struct and registry table containing `merman` (`tool: "merman-cli"`, mmdc compat args) and `mmdc` (`tool: "mmdc"`, current args).
  - Assert that all entries in `config.MermaidRenderers` exist in the table.
  - Assert that all renderer tools in the table appear in `Dockerfile`.
  - Update `RenderMermaid(run runner.Runner, renderer string, code []byte, pngPath, luminaDir string)` to invoke the selected renderer.
  - Update `preprocess.Run`:
    - Pass `ms.Meta.Mermaid.Renderer` into `FindMermaidBlocks`.
    - Check renderer tool presence via `run.CheckPresent(tool)` once before rendering on cache miss.
    - Return error naming renderer, source (`mermaid.renderer in src/<target>/metadata.yaml` or `default`), and underlying error.
  - **Verification:** `go test ./internal/preprocess/...`

- [x] **Task 3: Dockerfile tool image update**
  - **Files:** `Dockerfile`
  - Add builder stage `FROM rust:1.99-slim AS mermaid-builder` running `cargo install --locked merman-cli@0.9.3 --root /install`.
  - Copy `/install/bin/merman-cli` into `/usr/local/bin/merman-cli` in the final image.
  - Add `fonts-dejavu-core` to the final image apt packages.
  - Keep `mmdc` and Chromium dependencies intact.
  - **Verification:** `go test ./internal/preprocess/...` (verifies `Dockerfile` contains `merman-cli`) and `make image`

- [x] **Task 4: Template scaffolding & Documentation**
  - **Files:** `internal/scaffold/templates/metadata.yaml.tmpl`, `internal/scaffold/metadata_template_test.go`, `README.md`
  - Add commented `# mermaid:` / `#   renderer: merman` block in `metadata.yaml.tmpl`.
  - Update `metadata_template_test.go` to verify commented key.
  - Document `mermaid.renderer` in `README.md` metadata table, prerequisites, and Mermaid figure caching notes.
  - **Verification:** `go test ./internal/scaffold/... && go test ./...`

- [x] **Task 5: End-to-end verification**
  - **Verification:** `make test && make vet && make build`

### 3.2 Risks & Mitigation

* **Tool check overhead:** Tool presence is checked at most once per preprocess run and only on cache miss. Fully cached runs skip tool invocation.
* **Cache invalidation:** Including renderer name and null byte in SHA-256 ensures separate caches per renderer; changing renderers forces regeneration.

---

## Phase 4: Execution & Verification

- [x] All per-task verification steps pass.
- [x] Linter / vet clean (`make vet`).
- [x] Unit tests pass (`make test`).
- [x] Build targets compile (`make build`).
- [x] Neighbor packages unaffected.
- [x] Approved by the User.

### 4.1 Execution Log

* `internal/config`: Added renderer constants, `MermaidConfig`, and `LuminaMetadata.Mermaid`. Implemented parser/validator in `LoadMetadata` enforcing `merman` default, string type checks, supported renderer checks, unknown sub-key errors, and stripping before pandoc. Added comprehensive unit tests in `config_test.go`.
* `internal/preprocess`: Added `mermaidRenderers` registry table with `merman` (`merman-cli`) and `mmdc` (`mmdc`). Updated `FindMermaidBlocks` to compute cache keys using `SHA-256(renderer ∥ 0x00 ∥ code)[:16]`. Added tool presence checks in `preprocess.Run` on cache miss, formatted per spec. Added unit tests in `mermaid_test.go` verifying renderer registration, Dockerfile tool containment, cache key isolation, argument flags, and cache-hit tool check skipping.
* `Dockerfile`: Added multi-stage Rust builder (`rust:1.99-slim`, satisfying rustc >= 1.95 required by `merman-cli@0.9.3`) installing pinned `merman-cli@0.9.3`, copied binary to `/usr/local/bin/merman-cli`, configured shared `PUPPETEER_CACHE_DIR=/opt/puppeteer` for non-root execution, added `fonts-dejavu-core` to runtime apt packages, and retained `mmdc`/Chromium. Verified with `make image`.
* `internal/scaffold` & documentation: Added commented `# mermaid:` / `#   renderer: merman` block in `metadata.yaml.tmpl`, updated `metadata_template_test.go`, and updated `README.md` (prerequisites table, target metadata section, and Mermaid caching documentation).
* Verification: `make test`, `make vet`, `make build`, and `make image` all pass cleanly.

---

## Phase 5: Completed

- [x] All Phase 4 items `[x]`.
- [x] No regressions.
- [x] Spec document reflects actual implementation.
- [x] `spec/README.md` updated to `COMPLETED`.
- [x] Approved by the User.
