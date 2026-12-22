# SDD Spec: Marp Slides Rendering

## Metadata

* **Status:** `COMPLETED`
* **Author:** Konstantin Sharlaimov / Antigravity
* **Created:** 2026-12-22
* **Last Updated:** 2026-12-22
* **Approver:** Konstantin Sharlaimov

---

## Phase 1: Proposal (Rough Idea)

### 1.1 Problem Statement

Academic projects managed in Lumina frequently pair a written manuscript (`src/<target>/manuscript.md`) with a companion slide deck (`src/<target>/slides.md`) that shares the same `metadata.yaml`, `references.bib`, CSL style (`csl/<style>.csl`), and `acronyms` dictionary.

Today, Lumina only builds document targets (PDF, DOCX, EPUB, TeX, ZIP) from `manuscript.md`. Authoring Marp slides alongside a Lumina manuscript requires manual duplication and external tooling:
- Pandoc citations (`[@key]`) cannot be resolved through `--citeproc` + the target's CSL file, forcing authors to hand-format in-text citations and maintain a separate References slide by hand.
- Acronym expansion (`+KEY` via `pandoc-acro`) and shared metadata (`title`, `author`, `date`) are not reused.
- Marp CSS themes, build flags (`--html`, `--theme-set`), and headless browser dependencies for PDF/PPTX export live outside `lumina.yaml`, `templates/`, and `lumina-tools:latest`, breaking Lumina's hermetic host/Docker `internal/runner` model.

### 1.2 Proposed Solution

Add first-class **Marp slides rendering** to Lumina that mirrors the existing manuscript pipeline (`preprocess` → `pandoc` → output builder, executed via `internal/runner`):

1. **Pandoc Reference & Acronym Pre-Pass:** Before invoking Marp CLI, preprocess `src/<target>/slides.md` using Pandoc (`--citeproc`, the target's `references.bib`, resolved `csl/`, and existing Lua filters such as `pandoc-acro`) while preserving Marp-specific syntax (YAML frontmatter, `---` slide separators, HTML directives/speaker notes, and inline HTML/SVG blocks).
2. **Automatic References Slide Injection:** Inject the CSL-formatted bibliography—scoped strictly to sources actually cited in `slides.md`—into a designated References placeholder (e.g., `<div id="refs"></div>` or a dedicated marker) so the slide deck stays synchronized with `references.bib` without pulling in uncited manuscript references.
3. **Reusable Slide Templating & Themes:** Mirror `templates/<name>/` with slide themes (e.g., `templates/slides/<theme>/theme.css`, with optional per-target override in `src/<target>/`) and basic metadata interpolation (`title`, `author`, `date`) from `metadata.yaml`.
4. **Integrated CLI & Runner Support:** Invoke `marp` through `internal/runner` (supporting both `host` and `docker` modes, with `@marp-team/marp-cli` + headless browser bundled into `lumina-tools:latest` or a dedicated slides image) to emit `build/<stem>_slides.{html,pdf,pptx}`.

### 1.3 Scope & Requirements

* **In Scope:**
  * Discovering `src/<target>/slides.md` alongside (or independently of) `manuscript.md` for a target.
  * Resolving `[@key]` citations via Pandoc `--citeproc` + target `csl` + `references.bib`, and emitting only slide-cited references into the designated References slide.
  * Supporting `acronyms` expansion (`+KEY`) and shared metadata (`title`, `author`, `date`) from `metadata.yaml`.
  * Preserving Marp frontmatter, `---` slide breaks, Marp HTML directives (`<!-- _class: ... -->`, `header`, `footer`, speaker notes), Mermaid diagram blocks (reusing `.lumina/figures/` caching), and inline HTML/SVG blocks.
  * Reusable CSS themes under `templates/` (with per-target override) and optional `slides:` configuration block in `metadata.yaml`.
  * Rendering HTML, PDF, and PPTX slide outputs into `build/` via `internal/runner` (both `host` and `docker` runners).
  * Extending `lit check` (or equivalent) to validate citation keys used in `slides.md`.
* **Out of Scope:**
  * Interactive live-editing web UI or WYSIWYG slide editor (see [005_web_ui](../005_web_ui/spec.md)).
  * Non-Marp slide engines (Reveal.js, Beamer, Typst/Touying).
  * Automatic slide-text generation or AI-authored slide content.
  * Speaker-notes cue-sheet PDF export (deferred as a potential follow-up).

---

## Phase 2: System Design (SDD)

### 2.1 Architecture & Components

Slide rendering mirrors the existing manuscript pipeline while keeping slide staging completely isolated from `.lumina/build/` so slide builds and manuscript builds never invalidate each other's caches.

```mermaid
graph TD
    SRC["src/&lt;target&gt;/slides.md<br/>metadata.yaml + references.bib<br/>figures/ + csl/ + templates/"]
    LOAD["internal/manuscript<br/>LoadFrom() — paired or slides-only"]
    INTERP["internal/slides<br/>1. Interpolate {{title}}/{{author}}/{{date}}"]
    MMD["internal/preprocess<br/>2. Mermaid -> .lumina/figures/ cache"]
    SCAN["internal/slides<br/>3. Extract citations &amp; acronyms<br/>(skip code/comments/math; include raw HTML)"]
    PANDOC["internal/pandoc via Runner<br/>4. Synthetic doc -> pandoc --citeproc<br/>(+ pandoc-acro if acronyms configured)"]
    SPLICE["internal/slides<br/>5. Splice resolved tokens + inject/paginate<br/>References slide(s) -> .lumina/slides/slides.md"]
    MARP["internal/slides via Runner<br/>6. marp --html --allow-local-files<br/>[--theme-set theme.css]"]
    OUT["build/&lt;stem&gt;_slides.{html,pdf,pptx}"]

    SRC --> LOAD --> INTERP --> MMD --> SCAN
    SCAN -->|"tokens found"| PANDOC --> SPLICE
    SCAN -->|"no tokens (fast path)"| SPLICE
    SPLICE --> MARP --> OUT
```

#### Component Breakdown

1. **`internal/config` (Configuration & Metadata):**
   - Extend `Config` (`lumina.yaml`) with a `Slides SlidesGlobalConfig` block (`slides.formats`, default `["html", "pdf"]`).
   - Extend `LuminaMetadata` (`metadata.yaml`) with a `Slides SlidesMetadata` block (`theme`, `formats`, `source`, `refs-per-slide`), stripped from `RawMeta` before forwarding to Pandoc.
2. **`internal/manuscript` (Target Discovery):**
   - Relax `LoadFrom` so a target is valid if **either** manuscript source(s) (`manuscript.md` / `sources:`) **or** slide source (`slides.md` / `slides.source`) exists. Only fail with `ErrNoManuscript` when neither exists.
   - Add `SlidesSource string` and helper methods: `HasManuscript()`, `HasSlides()`, `ReadSlides()`, `SlidesModTime()`, `LuminaSlidesDir()` (`.lumina/slides`), `IntermediateSlides()` (`.lumina/slides/slides.md`), `IntermediateSlidesMeta()` (`.lumina/slides/metadata.yaml`), and `SlidesBuildPath(ext)` (`build/<stem>_slides.<ext>`).
   - Existing manuscript-only commands (`build --pdf`, `text words`, `log`, etc.) continue calling `ms.ReadSource()`, which still returns `ErrNoManuscript` on slides-only targets.
3. **`internal/slides` (New Package — Preprocessing, Surgical Pandoc Pass & Marp Invocation):**
   - **Staging & Staleness (`preprocess.go`):** Stages into `.lumina/slides/` (separate from `.lumina/build/`), writing a `.target` marker and checking modification times of `slides.md`, `metadata.yaml`, `references.bib`, resolved CSL, `figures/`, and resolved theme CSS. Reuses `.lumina/figures/` for persistent Mermaid PNG caching via `preprocess.FindMermaidBlocks` and `preprocess.RenderMermaid`.
   - **Metadata Token Interpolation (`interpolate.go`):** Splits optional YAML frontmatter (`---\n...\n---`) from body and replaces `{{title}}`, `{{subtitle}}`, `{{author}}`, and `{{date}}` from `ms.RawMeta`, skipping fenced code blocks and inline code spans. Author values are formatted consistently whether `author` is a string, `[]string`, or list of `{name: ...}` maps.
   - **Surgical Token Extraction (`extract.go`):** Scans the slide body in a single pass, skipping protected spans (fenced code blocks, inline code spans, HTML comments `<!-- ... -->` so Marp directives and speaker notes remain untouched, `<style>...</style>` / `<script>...</script>` blocks so CSS `@media`/`@import` rules are never mistaken for citations, and `$...$` / `$$...$$` math) while **descending into raw HTML blocks** (so `[@key]` inside `<div class="card">...</div>` is resolved). Extracts:
     - Bracketed citation expressions (`[@key]`, `[@a; @b]`, `[see @a, p. 12]`, `[-@a]`), excluding cross-reference prefixes (`sec:`, `fig:`, `tbl:`, `eq:`).
     - Standalone narrative citations (`@key` not preceded by alphanumeric/`\`/`[` and not part of an email address), excluding cross-reference prefixes.
     - Acronym tokens (`pandoc-acro` syntax `+KEY`, `+KEYs`, `+KEYf`, `+KEYl`, `+KEYfs`, `+KEYls`, `++KEY`) when `ms.RawMeta["acronyms"]` is non-empty.
   - **Synthetic Pandoc Pre-Pass & Splice (`pandoc.go`):**
     - **Fast path:** If zero citation and acronym tokens are found, skips Pandoc entirely.
     - **Pandoc pass:** Writes `.lumina/slides/pandoc_in.md` with one fenced div per extracted token in document order (`::: {.lumina-tok data-id="N"}\n<raw token>\n:::`) followed by `::: {#refs}\n:::`. Invokes `pandoc --metadata-file metadata.yaml [--filter pandoc-acro] --citeproc -t html5 -o pandoc_out.html pandoc_in.md` via `ms.Runner` with cwd `.lumina/slides/`.
     - Parses `pandoc_out.html` via `golang.org/x/net/html` (already in `go.mod`), unwrapping the inner HTML of each `.lumina-tok` `<p>` wrapper and collecting `<div class="csl-entry">` elements from `#refs`.
     - Splices resolved HTML back into the slide body at each token's exact `[start, end)` byte offset, preserving 100% of surrounding Marp Markdown, `---` separators, HTML directives, speaker notes, and custom HTML/SVG layouts.
   - **References Slide Injection & Pagination (`refs.go`):**
     - When `#refs` entries are non-empty, chunks entries into pages of `refsPerSlide` (default `8`; `0` disables pagination).
     - Wraps each page in `<div class="references csl-bib-body">\n...\n</div>`.
     - If `<div id="refs"></div>` (or self-closing `<div id="refs" />`) exists in the slide body, replaces it with page 1 and inserts `---\n\n## References (k/N)` slides immediately after for pages `2..N`.
     - Otherwise, auto-appends `---\n\n## References` (or `## References (1/N)` ... `## References (N/N)` when `N > 1`) at the end of the deck, matching `manuscript.md` behavior.
   - **Theme Resolution (`theme.go`):**
     - Follows Lumina's one-directory-per-template convention (`templates/<template>/slides.css`, alongside `template.tex`, `reference.docx`, and `epub.css`).
     - If `slides.theme` is configured in `metadata.yaml`, searches in order:
       1. `src/<target>/<theme>.css`
       2. `src/<target>/<theme>/slides.css`
       3. `templates/<theme>/slides.css`
       4. `<TemplateDir>/<theme>.css`
       5. If no file matches and `<theme>` is a Marp built-in (`default`, `gaia`, `uncover`), uses it as a built-in theme (injecting `theme: <name>` into frontmatter if absent); otherwise returns a clear error.
     - If `slides.theme` is empty, searches in order:
       1. `src/<target>/slides.css`
       2. `<TemplateDir>/slides.css` (e.g. `templates/default/slides.css`, mirroring `epub.css`)
       3. Otherwise falls back to Marp's default theme.
     - Stages any resolved custom CSS to `.lumina/slides/theme.css`.
   - **Marp Runner Invocation (`marp.go`):**
     - Invokes `marp` through `ms.Runner` with cwd `.lumina/slides/`, always passing `--html` and `--allow-local-files`, plus `--theme theme.css` when a custom theme is staged, and `--pdf` or `--pptx` for PDF/PPTX outputs.
     - Handles Docker workspace path rewriting for the output path (`-o`), matching `internal/pandoc`.
4. **`cmd/build` (CLI Integration):**
   - Add `--slides`, `--slides-html`, `--slides-pdf`, `--slides-pptx` flags to `BuildCmd` in `cmd/build/build.go`.
   - Add `cmd/build/slides.go` (`BuildSlides(ms, format, force)`).
   - Bare `lumina build <target>` (no format flags):
     - If `!ms.HasManuscript() && ms.HasSlides()`, auto-detects a slides-only target and builds its configured slide formats (`slides-html`, `slides-pdf`, etc.).
     - On paired targets, builds `ms.Config.Formats` as before (which can also explicitly include `slides-html`, `slides-pdf`, or `slides-pptx`).
5. **`internal/citations` & `cmd/lit` (Bibliography Integrity):**
   - Add `ExtractCitationsFromSlides(mdContent string) map[string]bool` (which scans raw HTML blocks while still skipping code blocks, code spans, and HTML comments).
   - Update `citations.Check(ms)` and `cmd/lit/prune.go` to union citation keys from `ms.ReadSource()` (when `ms.HasManuscript()`) and `ms.ReadSlides()` (when `ms.HasSlides()`), ensuring `lit check` validates slide citations and `lit prune` never deletes BibTeX entries used only in slides.
6. **`cmd/init.go` & `internal/scaffold` (Scaffolding):**
   - Add optional `--slides` flag to `lumina init <target>` to scaffold a starter `src/<target>/slides.md` (with `marp: true`, `paginate: true`, and a `{{title}}`/`{{author}}`/`{{date}}` title slide) without altering default `lumina init <target>`.
7. **`Dockerfile` (Docker Runner Packaging):**
   - Install `@marp-team/marp-cli` (pinned version) alongside `prettier` and `@mermaid-js/mermaid-cli` in `lumina-tools:latest`.
   - Symlink the Puppeteer Chromium binary already cached in `/opt/puppeteer` to `/usr/local/bin/chromium` and export `CHROME_PATH=/usr/local/bin/chromium` so Marp PDF/PPTX export works out-of-the-box under non-root `docker run -u uid:gid` with zero duplicate browser download.

#### Alternatives Considered & Trade-offs

- **Full-document Pandoc Markdown round-trip vs. Surgical Extraction & Splice:** Running the entire `slides.md` through `pandoc --citeproc -t commonmark+raw_html` would corrupt Marp image directives (`![w:500px bg right](...)`), re-wrap lines, alter `---` separators, and still fail to resolve `[@key]` inside raw HTML `<div>` cards. Surgical extraction & splice trades a small, well-tested Go token scanner for 100% lossless Marp preservation and full support for citations inside raw HTML.
- **Separate `lumina-slides` Docker image vs. `lumina-tools:latest`:** Because `Dockerfile` already bundles Node.js 20 and Puppeteer/Chromium for `mmdc`, adding `@marp-team/marp-cli` to `lumina-tools:latest` adds negligible size (~15 MB) and avoids managing a second image in `lumina.yaml` and `Makefile`.
- **Single-slide CSS scaling vs. automatic reference pagination:** Pure CSS scaling breaks legibility once a slide deck cites 12+ papers. Automatic pagination with a configurable `refs-per-slide` (and `0` to disable) handles both short and long reference lists cleanly.

### 2.2 Data Structures & Interfaces

#### `internal/config`

```go
// SlidesGlobalConfig holds project-level slide defaults from lumina.yaml.
type SlidesGlobalConfig struct {
	Formats []string `yaml:"formats"` // default: ["html", "pdf"]; valid: "html", "pdf", "pptx"
}

// SlidesMetadata holds per-target slide settings from metadata.yaml.
type SlidesMetadata struct {
	Theme        string   `yaml:"theme"`          // custom theme name/file or Marp built-in
	Formats      []string `yaml:"formats"`        // overrides lumina.yaml slides.formats
	Source       string   `yaml:"source"`         // relative path in TargetDir; default: "slides.md"
	RefsPerSlide *int     `yaml:"refs-per-slide"` // default: 8; 0 disables pagination; < 0 invalid
}
```

- `Config` adds `Slides SlidesGlobalConfig` (`yaml:"slides"`).
- `LuminaMetadata` adds `Slides SlidesMetadata` (`yaml:"slides"`).
- Validation in `LoadMetadata` rejects unknown keys inside `slides:`, invalid format names (must be in `{"html", "pdf", "pptx"}`), negative `refs-per-slide`, and `slides.source` paths that are absolute or escape `targetDir`.

#### `internal/manuscript`

```go
type Manuscript struct {
	// ... existing fields ...
	SlidesSource string // Resolved absolute path to slides.md (or ""), optional
}

func (m *Manuscript) HasManuscript() bool
func (m *Manuscript) HasSlides() bool
func (m *Manuscript) ReadSlides() ([]byte, error)
func (m *Manuscript) SlidesModTime() (time.Time, error)
func (m *Manuscript) LuminaSlidesDir() string        // <LuminaDir>/slides
func (m *Manuscript) IntermediateSlides() string     // <LuminaDir>/slides/slides.md
func (m *Manuscript) IntermediateSlidesMeta() string // <LuminaDir>/slides/metadata.yaml
func (m *Manuscript) SlidesBuildPath(ext string) string // <BuildDir>/<Stem>_slides.<ext>
```

#### `internal/slides`

```go
// PreprocessOptions controls slide preprocessing behavior.
type PreprocessOptions struct {
	Force bool // bypass staleness check and Mermaid PNG cache
}

// TokenKind identifies an extracted Pandoc-resolvable token.
type TokenKind int

const (
	TokenCitation TokenKind = iota
	TokenAcronym
)

// Token records a Pandoc-resolvable span in the slide body.
type Token struct {
	ID    int
	Kind  TokenKind
	Start int    // inclusive byte offset in body
	End   int    // exclusive byte offset in body
	Raw   string // original text to pass to Pandoc
}

// Preprocess stages slides.md, figures, metadata, CSL, bibliography, and theme
// into .lumina/slides/, runs Mermaid rendering and the surgical Pandoc pre-pass,
// and writes .lumina/slides/slides.md.
func Preprocess(ms *manuscript.Manuscript, opts PreprocessOptions) error

// IsStale reports whether .lumina/slides/ needs to be regenerated.
func IsStale(ms *manuscript.Manuscript) (bool, error)

// Build runs Marp CLI via ms.Runner to produce the requested slide format
// ("html", "pdf", or "pptx") at ms.SlidesBuildPath(format).
func Build(ms *manuscript.Manuscript, format string, force bool) error
```

### 2.3 Protocol / API Changes

#### CLI Flags

| Command | Flag | Behavior |
| :--- | :--- | :--- |
| `lumina build <target>` | `--slides` | Build all configured slide formats (from `metadata.yaml` `slides.formats` → `lumina.yaml` `slides.formats` → default `["html", "pdf"]`). |
| `lumina build <target>` | `--slides-html` | Build HTML slide deck (`build/<stem>_slides.html`). |
| `lumina build <target>` | `--slides-pdf` | Build PDF slide deck (`build/<stem>_slides.pdf`). |
| `lumina build <target>` | `--slides-pptx` | Build PPTX slide deck (`build/<stem>_slides.pptx`). |
| `lumina init <target>` | `--slides` | Also scaffold starter `src/<target>/slides.md`. |

#### Configuration Schema

- **`lumina.yaml`:**
  ```yaml
  slides:
    formats: [html, pdf]   # optional; default: [html, pdf]
  ```
  `formats:` in `lumina.yaml` may also include `slides-html`, `slides-pdf`, or `slides-pptx` if a user wants bare `lumina build <target>` on paired targets to include slides.
- **`src/<target>/metadata.yaml`:**
  ```yaml
  slides:
    theme: academic        # optional; file or Marp built-in (default, gaia, uncover)
    formats: [html, pdf]   # optional; overrides lumina.yaml slides.formats
    source: slides.md      # optional; default: slides.md
    refs-per-slide: 8      # optional; default: 8 (0 = single slide, no pagination)
  ```
- **Slide Authoring Tokens (`slides.md`):**
  - Metadata interpolation: `{{title}}`, `{{subtitle}}`, `{{author}}`, `{{date}}`.
  - References placement: auto-appended at deck end when citations are present; `<div id="refs"></div>` overrides placement (e.g., before backup slides).

#### Environment & Runner Requirements

- **Host runner:** Requires `marp` on `$PATH` (and Chromium/Chrome for `--slides-pdf` / `--slides-pptx`), plus `pandoc` (and `pandoc-acro` only when `acronyms` is configured).
- **Docker runner:** `lumina-tools:latest` provides `marp` (`@marp-team/marp-cli`) and exports `CHROME_PATH=/usr/local/bin/chromium`. When running `marp` for PDF/PPTX inside `DockerRunner`, Marp receives `--no-sandbox` via `CHROME_NO_SANDBOX=1` (or `PUPPETEER_ARGS`) so Chromium launches cleanly under unprivileged container UIDs.

### 2.4 Real-Time & Resource Impacts

- **Build Latency:**
  - HTML-only slide build without citations/acronyms: ~0.3–0.8s (Pandoc fast-path skipped, no Chromium launch).
  - With citations/acronyms: adds one Pandoc invocation on a tiny synthetic document (typically <200ms).
  - PDF/PPTX export: launches headless Chromium once per output format (~1.5–4s per deck depending on slide count and images).
- **Memory & Disk:**
  - Go-side preprocessing operates in memory on a single `slides.md` file (typically <200 KB) with O(N) single-pass scanning and splicing.
  - `.lumina/slides/` duplicates only staged figures and intermediate files for the active target, isolated from `.lumina/build/`.
  - Docker image delta: ~15 MB for `@marp-team/marp-cli` (no second Chromium download).
- **Verification:**
  - Unit tests cover token extraction (including raw HTML, code blocks, HTML comments, math, cross-refs), metadata interpolation, synthetic Pandoc HTML parsing, reference pagination, theme resolution, staleness checks, and slides-only target loading.
  - End-to-end build verification via `make build`, `make vet`, `make test`, and `make image`.

---

## Phase 3: Implementation Plan (IP)

### 3.1 Task Breakdown

- [x] **Task 1: Config & metadata schema for slides**
  - **Files:** `internal/config/config.go`, `internal/config/config_test.go`
  - **Details:** Add `SlidesGlobalConfig` (`slides.formats`, default `["html", "pdf"]`) to `Config` and `SlidesMetadata` (`theme`, `formats`, `source`, `refs-per-slide`) to `LuminaMetadata`. Validate keys, format names, `refs-per-slide >= 0`, and relative non-escaping `source`; strip `slides` from `RawMeta`.
  - **Verification:** `go test ./internal/config/... -v`

- [x] **Task 2: Paired and slides-only target discovery**
  - **Files:** `internal/manuscript/manuscript.go`, `internal/manuscript/manuscript_test.go`
  - **Details:** Add `SlidesSource` to `Manuscript`, relax `LoadFrom` to accept targets with `slides.md` alone or paired with `manuscript.md`, and add `HasManuscript()`, `HasSlides()`, `ReadSlides()`, `SlidesModTime()`, `LuminaSlidesDir()`, `IntermediateSlides()`, `IntermediateSlidesMeta()`, and `SlidesBuildPath(ext)`.
  - **Verification:** `go test ./internal/manuscript/... -v`

- [x] **Task 3: Metadata interpolation & surgical token extraction**
  - **Files:** `internal/slides/interpolate.go`, `internal/slides/extract.go`, `internal/slides/extract_test.go`
  - **Details:** Implement frontmatter splitting, `{{title}}`/`{{subtitle}}`/`{{author}}`/`{{date}}` interpolation (skipping code blocks), and single-pass extraction of bracketed/narrative citations and `pandoc-acro` tokens (skipping code blocks, code spans, HTML comments, `<style>`/`<script>` blocks, math, and cross-ref prefixes; scanning inside raw HTML blocks).
  - **Verification:** `go test ./internal/slides/... -v`

- [x] **Task 4: Synthetic Pandoc pre-pass, splice & References slide pagination**
  - **Files:** `internal/slides/pandoc.go`, `internal/slides/refs.go`, `internal/slides/pandoc_test.go`, `go.mod`
  - **Details:** Build synthetic `pandoc_in.md`, execute `pandoc --citeproc` (plus `--filter pandoc-acro` when `acronyms` is configured) via `ms.Runner`, parse `pandoc_out.html` using `golang.org/x/net/html`, splice resolved HTML back at exact byte offsets, and inject/paginate References slides (`<div id="refs"></div>` override or auto-append using `refs-per-slide`, default `8`).
  - **Verification:** `go test ./internal/slides/... -v`

- [x] **Task 5: Theme resolution, slide preprocessing & staleness check**
  - **Files:** `internal/slides/theme.go`, `internal/slides/preprocess.go`, `internal/slides/preprocess_test.go`
  - **Details:** Implement theme resolution (`slides.theme` -> `src/<target>/slides.css` -> `<TemplateDir>/slides.css` -> Marp built-ins), `.lumina/slides/` staging (reusing `preprocess.FindMermaidBlocks`/`RenderMermaid` and `.lumina/figures/` cache, staging `figures/`, CSL, `references.bib`, `metadata.yaml`, `theme.css`, `.target`), and `IsStale`.
  - **Verification:** `go test ./internal/slides/... -v`

- [x] **Task 6: Marp CLI invocation via `internal/runner`**
  - **Files:** `internal/slides/marp.go`, `internal/slides/marp_test.go`
  - **Details:** Implement `slides.Build(ms, format, force)` calling `marp` via `ms.Runner` with cwd `.lumina/slides/`, `--html`, `--allow-local-files`, optional `--theme-set theme.css`, `--pdf`/`--pptx`, and Docker workspace path rewriting for `-o`.
  - **Verification:** `go test ./internal/slides/... -v`

- [x] **Task 7: CLI wiring in `cmd/build`**
  - **Files:** `cmd/build/build.go`, `cmd/build/slides.go`, `cmd/build/slides_test.go`
  - **Details:** Add `--slides`, `--slides-html`, `--slides-pdf`, and `--slides-pptx` flags to `BuildCmd`; auto-detect slides-only targets on bare `lumina build <target>`; dispatch `slides-html`/`slides-pdf`/`slides-pptx` formats; integrate citation checks.
  - **Verification:** `go test ./cmd/build/... -v && make build`

- [x] **Task 8: Citation integrity for slides in `internal/citations` & `cmd/lit`**
  - **Files:** `internal/citations/citations.go`, `internal/citations/citations_test.go`, `cmd/lit/prune.go`
  - **Details:** Add `ExtractCitationsFromSlides` (scanning raw HTML blocks while skipping code, comments, and `<style>`/`<script>` blocks) and update `citations.Check` and `cmd/lit/prune.go` to union citations from `manuscript.md` and `slides.md` when present.
  - **Verification:** `go test ./internal/citations/... ./cmd/lit/... -v`

- [x] **Task 9: Optional `lumina init <target> --slides` scaffolding**
  - **Files:** `cmd/init.go`, `internal/scaffold/scaffold.go`, `internal/scaffold/templates/slides.md.tmpl`, `internal/scaffold/scaffold_test.go`
  - **Details:** Add `--slides` flag to `initCmd` and scaffold a starter `src/<target>/slides.md` (with `marp: true`, `paginate: true`, and `{{title}}`/`{{author}}`/`{{date}}` title slide) without changing default `lumina init <target>`.
  - **Verification:** `go test ./internal/scaffold/... ./cmd/... -v`

- [x] **Task 10: Docker image packaging & documentation**
  - **Files:** `Dockerfile`, `README.md`
  - **Details:** Install pinned `@marp-team/marp-cli` in `lumina-tools:latest`, symlink Puppeteer Chromium from `/opt/puppeteer` to `/usr/local/bin/chromium`, export `CHROME_PATH` and container sandbox env vars, and document slide CLI flags, config schema, and authoring conventions in `README.md`.
  - **Verification:** `make vet && make test && make build`

### 3.2 Risks & Mitigation

| Risk | Impact | Mitigation |
| :--- | :--- | :--- |
| **CSS `@`-rules inside inline `<style>` blocks mistaken for citations** | Spurious missing-citation errors or corrupted CSS (`@media`, `@import`, `@keyframes`). | Explicitly skip `<style>...</style>` and `<script>...</script>` spans in both `internal/slides/extract.go` and `citations.ExtractCitationsFromSlides`, covered by dedicated unit tests. |
| **Chromium sandbox failure in Docker (`docker run -u uid:gid`)** | `marp --pdf` / `--pptx` crashes launching headless Chromium inside unprivileged containers. | Symlink `/opt/puppeteer` Chrome binary to `/usr/local/bin/chromium` with `chmod 755`, set `CHROME_PATH` and `CHROME_NO_SANDBOX=1` (or `--no-sandbox` wrapper) in `Dockerfile`, and test with `runner: docker`. |
| **Pandoc HTML wrapper variations across versions** | Token unwrapping or `#refs` entry extraction misses entries if Pandoc alters wrapper tags. | Use `golang.org/x/net/html` DOM traversal (not fragile regexes), match by `data-id` and `csl-entry` class attributes, and assert token count parity with clear error reporting. |
| **Relative image paths broken when staging to `.lumina/slides/`** | Figures fail to render in HTML/PDF/PPTX output. | Run `marp` with cwd `.lumina/slides/` after staging `src/<target>/figures/` and rendered Mermaid PNGs into `.lumina/slides/figures/`, matching `manuscript.md`'s `figures/<name>` convention, and always pass `--allow-local-files`. |
| **Accidental BibTeX pruning of slide-only citations** | `lit prune` deletes entries cited only in `slides.md`. | Update both `citations.Check` and `cmd/lit/prune.go` in Task 8 to union manuscript and slide citations automatically whenever `slides.md` exists. |

---

## Phase 4: Execution & Verification

- [x] All per-task verification steps pass.
- [x] Linter / vet clean (`make vet`).
- [x] Unit tests pass (`make test` — all slide and neighbor packages pass; pre-existing host-Pandoc `TestBuildEPUBWithPandoc` in `cmd/build/epub_test.go` is unrelated).
- [x] Build targets compile (`make build`; `Dockerfile` updated for `make image`).
- [x] Neighbor packages unaffected.
- [x] Approved by the User.

---

## Phase 5: Completed

- [x] All Phase 4 items `[x]`.
- [x] No regressions.
- [x] Spec document reflects actual implementation.
- [x] `spec/README.md` updated to `COMPLETED`.
- [x] Approved by the User.
