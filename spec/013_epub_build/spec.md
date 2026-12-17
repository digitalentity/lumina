# SDD Spec: EPUB Build Support

## Metadata

* **Status:** `COMPLETED`
* **Author:** Antigravity (agent), for Konstantin Sharlaimov
* **Created:** 2026-12-17
* **Last Updated:** 2026-12-17
* **Approver:** Konstantin Sharlaimov

---

## Phase 1: Proposal (Rough Idea)

### 1.1 Problem Statement

Lumina currently compiles manuscripts to PDF, DOCX, TeX, and ZIP submission
archives. Authors who want to read, review, or distribute manuscripts on
e-readers, tablets, or reflowable reading apps have no EPUB output format.
Running pandoc manually against `.lumina/build/` bypasses Lumina's pipeline,
staging, Docker runner, and template conventions, and produces inconsistent
results.

Without first-class EPUB support, reflowable ebook output cannot be generated
alongside the other target artifacts or controlled through `lumina.yaml` and
`metadata.yaml`.

### 1.2 Proposed Solution

Add `epub` as a supported output format in `lumina build <target>`, selectable
via a `--epub` flag and included in the default `formats` list (`pdf`, `docx`,
`tex`, `zip`, `epub`). EPUB builds run through the existing preprocessing and
pandoc pipeline (`pandoc-acro`, `pandoc-crossref`, `--citeproc`) via
`internal/runner`, so both host and Docker modes work without new external
dependencies.

If the target's template directory contains an `epub.css` stylesheet, Lumina
applies it automatically. If `metadata.yaml` specifies a `cover-image`, Lumina
resolves and stages it so pandoc embeds the cover in the EPUB regardless of
working directory or runner mode.

### 1.3 Scope & Requirements

* **In Scope:**
  * New `--epub` flag on `lumina build <target>`, producing `build/<stem>.epub`.
  * Add `epub` to the default `formats` list in config defaults and the
    scaffolded `lumina.yaml` template (`pdf`, `docx`, `tex`, `zip`, `epub`).
  * Full pipeline parity with existing formats: preprocessing (Mermaid
    rendering, figures, bibliography, CSL), `pandoc-acro`, `pandoc-crossref`,
    `--citeproc`, and `numbersections` support.
  * Automatic stylesheet loading when `templates/<template>/epub.css` exists,
    tracked by staleness detection.
  * Cover image support via standard pandoc `cover-image` key in
    `metadata.yaml`, resolved relative to the target directory (and `figures/`)
    and staged for both host and Docker runners.
  * Unit tests covering EPUB flag construction, asset resolution/staging, and
    default config/scaffold updates.
  * Documentation updates in `README.md`, `AGENTS.md`, and the scaffolded
    `metadata.yaml.tmpl` (commented `cover-image` example).
* **Out of Scope:**
  * Including EPUB in `lumina build <target> --pub` dated release artifacts
    (`--pub` remains PDF + ZIP only).
  * Custom MathML (`--mathml`) or math rendering overrides for EPUB.
  * Custom EPUB HTML templates (`epub.html`), embedded fonts, or EPUB2 output
    (pandoc's default EPUB3 is used).
  * `epubcheck` validation gate or adding new tools to the `Dockerfile`.
  * Multi-file chapter splitting configuration beyond pandoc's standard
    metadata forwarding.

---

## Phase 2: System Design (SDD)

### 2.1 Architecture & Components

EPUB support extends the existing `preprocess` → `pandoc` → `cmd/build`
pipeline without adding any new packages or external tools.

| Component | Change |
| :--- | :--- |
| `internal/config` | Add `"epub"` to `defaultCfg.Formats` (`[]string{"pdf", "docx", "tex", "zip", "epub"}`). |
| `internal/preprocess` | Stage `templates/<template>/epub.css` alongside `template.tex` in `styles.go` and expose `EpubCSSPath(ms)`. Resolve and stage `cover-image` from `metadata.yaml` into `.lumina/build/` and rewrite `ms.RawMeta["cover-image"]` to its basename. Track both `epub.css` and `cover-image` in `IsStale`. |
| `internal/pandoc` | Add `CSS string` field to `Invocation`, forwarded as `--css <path>` and rewritten via `rewriteToWorkspace` under `DockerRunner`. |
| `internal/docx` | Broaden `AuthorFilter`'s format guard (`FORMAT ~= "docx" and not FORMAT:match("^epub")`) so structured `author` maps render cleanly in EPUB as well as DOCX. |
| `cmd/build` | Add `--epub` flag and `"epub"` dispatch case in `build.go`. Add `epub.go` implementing `BuildEPUB(ms, force)` and `epubFlags(ms)`. |
| `internal/scaffold`, docs | Add `- epub` to `lumina.yaml.tmpl`, add commented `# cover-image:` example to `metadata.yaml.tmpl`, update `README.md` and `AGENTS.md`. |

```mermaid
graph TD
    META["src/&lt;target&gt;/metadata.yaml"] -->|LoadMetadata| RAW["ms.RawMeta<br/>(cover-image, numbersections, toc, author)"]
    TPL["templates/&lt;template&gt;/epub.css"] --> STAGE["preprocess.Run"]
    COV["cover-image<br/>(TargetDir / FiguresDir / Root)"] --> STAGE
    RAW --> STAGE
    STAGE -->|"copy + rewrite basename"| BUILDDIR[".lumina/build/<br/>manuscript.md, metadata.yaml,<br/>epub.css, &lt;cover&gt;, figures/"]
    BUILDDIR --> EPUB["cmd/build.BuildEPUB"]
    EPUB -->|"pandoc-acro, pandoc-crossref,<br/>--citeproc, --css, --number-sections,<br/>--toc, authors.lua"| PANDOC["pandoc.Invocation.Run<br/>(host or Docker)"]
    PANDOC --> OUT["build/&lt;stem&gt;.epub"]
```

#### Trade-offs & Design Notes

* **Staging `cover-image` in `preprocess.Run` vs. passing `--epub-cover-image`:**
  Staging `cover-image` in `preprocess.Run` (matching `csl` and `bibliography`)
  and rewriting `ms.RawMeta["cover-image"]` to its staged basename keeps
  `.lumina/build/` self-contained, avoids Docker path-rewriting edge cases when
  the cover lives outside `.lumina/build/`, and lets pandoc consume the
  standard metadata key directly. Pandoc's PDF/DOCX/TeX writers ignore
  `cover-image`, so forwarding it in `.lumina/build/metadata.yaml` has no
  side effects on other formats.
* **Reusing `docx.AuthorFilter` for EPUB:**
  Empirical check against pandoc 3.1.3 shows that structured `author` maps
  (`name`, `affiliation`, ...) render as `<p class="author">true</p>` in EPUB3
  and omit `<dc:creator>` in `content.opf`. Allowing `authors.lua` to run on
  `FORMAT:match("^epub")` reuses the existing tested filter instead of
  duplicating Lua code.
* **Explicit `--number-sections` and `--toc` flags:**
  Pandoc's EPUB3 writer ignores `numbersections: true` in YAML metadata and
  only inserts the navigation document into `<spine>` when `--toc` is passed
  on the CLI (once enabled, `toc-depth` and `toc-title` are read from
  metadata). `epubFlags` maps both boolean metadata keys to their CLI flags.

### 2.2 Data Structures & Interfaces

#### `internal/pandoc`

```go
// Invocation describes a single pandoc execution.
type Invocation struct {
	Input        string
	MetadataFile string
	Output       string
	Filters      []string
	ExtraFlags   []string
	Template     string
	ReferenceDoc string
	CSS          string // new: passed as --css <path>, rewritten for Docker
}
```

When `inv.CSS != ""`, `Invocation.Run` appends `"--css", css` (after
`rewriteToWorkspace` under `DockerRunner`).

#### `internal/preprocess`

```go
const epubCSSFileName = "epub.css"

// EpubCSSPath returns the staged path of epub.css in .lumina/build,
// or "" if the manuscript's template directory has no epub.css.
func EpubCSSPath(ms *manuscript.Manuscript) string
```

Staging & staleness rules:
* **`epub.css`:** `stageStyleFiles(ms)` copies `filepath.Join(ms.TemplateDir, "epub.css")`
  to `.lumina/build/epub.css` if present. `IsStale(ms)` checks `epub.css`
  mtime and deletion alongside `template.tex` and `styleExtensions`.
* **`cover-image`:** When `ms.RawMeta["cover-image"]` is a non-empty string:
  * Resolution order for relative paths:
    1. `filepath.Join(ms.TargetDir, coverPath)`
    2. `filepath.Join(ms.FiguresDir, coverPath)`
    3. `filepath.Join(ms.Root, coverPath)`
  * Absolute paths are used as-is.
  * `preprocess.Run` copies the resolved file to
    `filepath.Join(ms.LuminaBuildDir(), filepath.Base(coverPath))` and rewrites
    `ms.RawMeta["cover-image"]` to `filepath.Base(coverPath)`. If the copy
    fails (e.g., file not found), `preprocess.Run` returns
    `fmt.Errorf("failed to copy cover image: %w", err)`.
  * `IsStale(ms)` resolves `cover-image` with the same order and returns
    `true` if its mtime is newer than `.lumina/build/manuscript.md`.

#### `cmd/build`

```go
// BuildEPUB compiles the EPUB artifact for the manuscript.
func BuildEPUB(ms *manuscript.Manuscript, force bool) error

// epubFlags returns the pandoc ExtraFlags for EPUB output:
// --citeproc, plus --number-sections (if numbersections: true),
// --toc (if toc: true), and --lua-filter authors.lua (if structured authors).
func epubFlags(ms *manuscript.Manuscript) ([]string, error)
```

`BuildEPUB`:
1. Calls `preprocess.Run(ms, preprocess.Options{Force: force})`.
2. Checks `pandoc.CheckPresent(ms.Runner, "pandoc", "pandoc-acro", "pandoc-crossref")`.
3. Builds `flags, err := epubFlags(ms)`.
4. Ensures `ms.BuildDir` exists (`os.MkdirAll`).
5. Runs `&pandoc.Invocation{Input: ms.IntermediateSource(), MetadataFile: ms.IntermediateMeta(), Output: ms.BuildPath("epub"), Filters: []string{"pandoc-acro", "pandoc-crossref"}, ExtraFlags: flags, CSS: preprocess.EpubCSSPath(ms)}`.
6. Logs `EPUB created: build/<stem>.epub`.

### 2.3 Protocol / API Changes

* **CLI flag:** `lumina build <target> --epub` — builds `build/<stem>.epub`.
* **`lumina.yaml`:** `formats` default becomes `["pdf", "docx", "tex", "zip", "epub"]`.
  Existing projects with an explicit `formats` list in `lumina.yaml` are
  unaffected until they add `epub` or pass `--epub`.
* **`metadata.yaml`:** Forwarded pandoc key `cover-image` is now resolved and
  staged automatically (documented as a commented example in `metadata.yaml.tmpl`).
* **Template directory:** Optional `templates/<template>/epub.css` is staged
  and passed via `--css` on EPUB builds.
* **No new environment variables, `Dockerfile` changes, or external tools.**

### 2.4 Real-Time & Resource Impacts

EPUB generation is a single pandoc invocation producing a ZIP-compressed EPUB3
archive from the already-preprocessed `.lumina/build/` directory. No extra
external processes or container layers are introduced. Staging `epub.css` and
`cover-image` adds at most two small file copies during preprocessing.

---

## Phase 3: Implementation Plan (IP)

### 3.1 Task Breakdown

- [x] **Task 1: Add `epub` to default config formats**
  - **Files:** `internal/config/config.go`, `internal/config/config_test.go`
  - Add `"epub"` to `defaultCfg.Formats` (`[]string{"pdf", "docx", "tex", "zip", "epub"}`).
  - Update `TestLoadConfig` expected default formats.
  - **Verification:** `go test ./internal/config/...`

- [x] **Task 2: Add `CSS` field to `pandoc.Invocation`**
  - **Files:** `internal/pandoc/pandoc.go`, `internal/pandoc/pandoc_test.go`
  - Add `CSS string` to `Invocation`; rewrite via `rewriteToWorkspace` under `DockerRunner`; emit `--css <path>` when non-empty.
  - Add unit test covering `--css` in `pandoc_test.go`.
  - **Verification:** `go test ./internal/pandoc/...`

- [x] **Task 3: Stage `epub.css` and `cover-image` in `internal/preprocess`**
  - **Files:** `internal/preprocess/styles.go`, `internal/preprocess/styles_test.go`, `internal/preprocess/preprocess.go`, `internal/preprocess/preprocess_test.go`
  - Add `epubCSSFileName = "epub.css"` and `EpubCSSPath(ms)` in `styles.go`; stage `epub.css` in `stageStyleFiles(ms)` and track modification/deletion in `IsStale(ms)`.
  - Resolve `cover-image` (`TargetDir` → `FiguresDir` → `Root`), copy to `.lumina/build/<basename>`, rewrite `ms.RawMeta["cover-image"]`, and track mtime in `IsStale(ms)`.
  - Add unit tests for `EpubCSSPath`, `epub.css` staging/staleness, and `cover-image` resolution/staging/staleness/missing-file error.
  - **Verification:** `go test ./internal/preprocess/...`

- [x] **Task 4: Extend `authors.lua` format guard for EPUB**
  - **Files:** `internal/docx/authors.go`, `internal/docx/authors_test.go`
  - Update `AuthorFilter` Lua guard from `FORMAT ~= "docx"` to `FORMAT ~= "docx" and not FORMAT:match("^epub")`.
  - Add pandoc test verifying structured authors render properly in EPUB output (skipped if `pandoc` not on host `$PATH`).
  - **Verification:** `go test ./internal/docx/...`

- [x] **Task 5: Implement `BuildEPUB` and `--epub` CLI flag**
  - **Files:** `cmd/build/epub.go`, `cmd/build/epub_test.go`, `cmd/build/build.go`
  - Add `epubFlag` (`--epub`), update help text/examples, and add `"epub"` dispatch case in `cmd/build/build.go`.
  - Implement `BuildEPUB(ms, force)` and `epubFlags(ms)` (`--citeproc`, `--number-sections`, `--toc`, `authors.lua`, `--css`) in `cmd/build/epub.go`.
  - Add unit tests in `cmd/build/epub_test.go` covering `epubFlags`, `BuildEPUB` pandoc arguments (with and without `epub.css`, `toc`, `numbersections`, structured authors), and an end-to-end host pandoc EPUB generation check (verifying `cover-image`, `epub.css`, TOC spine entry, section numbering, and author metadata inside the generated `.epub` ZIP).
  - **Verification:** `go test ./cmd/build/...`

- [x] **Task 6: Update scaffold templates and documentation**
  - **Files:** `internal/scaffold/templates/lumina.yaml.tmpl`, `internal/scaffold/templates/metadata.yaml.tmpl`, `internal/scaffold/metadata_template_test.go`, `README.md`, `AGENTS.md`
  - Add `- epub` to `lumina.yaml.tmpl`.
  - Add commented `# cover-image: "figures/cover.png"` to `metadata.yaml.tmpl` and check it in `metadata_template_test.go`.
  - Document `--epub`, `epub.css`, and `cover-image` in `README.md` and `AGENTS.md`.
  - **Verification:** `go test ./internal/scaffold/...`

- [x] **Task 7: Full verification**
  - **Verification:** `make test && make vet && make build`

### 3.2 Risks & Mitigation

* **`cover-image` filename collision in `.lumina/build/`:** Standard cover names (`cover.png`, `cover.jpg`) do not collide with `manuscript.md`, `metadata.yaml`, `references.bib`, or `epub.css`. Rewriting to basename matches existing `csl` and `bibliography` staging conventions.
* **Existing projects with default `formats`:** Projects without a `formats:` key in `lumina.yaml` will now also emit `build/<stem>.epub`. Since pandoc is already required for PDF/DOCX/TeX and EPUB adds no new external dependencies, this will not break existing environments.
* **Host vs. Docker path rewriting:** Passing `CSS` through `pandoc.Invocation` ensures `rewriteToWorkspace` rewrites the path under `DockerRunner`; `cover-image` is staged into `.lumina/build/` as a local filename, matching `csl` and `bibliography`.

---

## Phase 4: Execution & Verification

- [x] All per-task verification steps pass.
- [x] Linter / vet clean (`make vet`).
- [x] Unit tests pass (`make test`).
- [x] Build targets compile (`make build`).
- [x] Neighbor packages unaffected.
- [x] Approved by the User.

### 4.1 Execution Log

* `internal/config`: Added `"epub"` to default `Formats` and updated `TestLoadConfig`.
* `internal/pandoc`: Added `CSS` field to `Invocation` (`--css`, Docker path rewrite) and `TestInvocationCSS`.
* `internal/preprocess`: Added `EpubCSSPath(ms)`, staged `templates/<template>/epub.css`, resolved and staged `cover-image` (`TargetDir` → `FiguresDir` → `Root`) without mutating `ms.RawMeta`, and tracked both in `IsStale`. Added unit tests in `styles_test.go` and `preprocess_test.go`.
* `internal/docx`: Broadened `AuthorFilter` Lua format guard to also match `^epub` and extended `TestAuthorFilterWithPandoc` to cover both `docx` and `epub`.
* `cmd/build`: Added `--epub` flag and `"epub"` format dispatch in `build.go`, implemented `BuildEPUB` and `epubFlags` in `epub.go`, and added unit + host-pandoc E2E tests in `epub_test.go` verifying `cover-image`, `epub.css`, `toc`, `numbersections`, and structured authors inside the generated EPUB3 ZIP.
* `internal/scaffold` & docs: Added `- epub` to `lumina.yaml.tmpl`, added commented `# cover-image` to `metadata.yaml.tmpl` + `metadata_template_test.go`, and updated `README.md` and `AGENTS.md`.
* Verification: `go test -count=1 ./...`, `make vet`, and `make build` all pass cleanly.

---

## Phase 5: Completed

- [x] All Phase 4 items `[x]`.
- [x] No regressions.
- [x] Spec document reflects actual implementation.
- [x] `spec/README.md` updated to `COMPLETED`.
- [x] Approved by the User.

