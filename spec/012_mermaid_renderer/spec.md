# SDD Spec: Selectable Mermaid Renderer

## Metadata

* **Status:** `PROPOSAL`
* **Author:** Claude (agent), for Konstantin Sharlaimov
* **Created:** 2026-11-04
* **Last Updated:** 2026-11-04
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
keep working. When the key is absent, Lumina uses `mmdc`, so existing
projects behave exactly as before.

Each renderer turns the same block, with the same monochrome theme intent,
into a PNG in the existing figure cache. The renderer becomes part of the
cache key, so switching renderers never reuses a stale image. The tools
image ships every supported renderer.

### 1.3 Scope & Requirements

* **In Scope:**
  * New nested `metadata.yaml` key `mermaid.renderer`
    (`mmdc | merman | mmdr`). The whole `mermaid:` map is stripped before
    pandoc.
  * Default `mmdc`, with output unchanged for manuscripts that omit the key.
  * Renderers `mmdc` (current), `merman` (`merman-cli`) and `mmdr`.
  * Every renderer runs through `internal/runner` (host and Docker).
  * Each renderer gets the existing monochrome look (white background,
    black lines and text) as close as its config surface allows.
  * PNG output at a resolution comparable to today's `-s 3`.
  * Renderer identity (and version, if cheap to obtain) included in the
    `.lumina/figures/` cache key.
  * An unknown renderer value fails the build with a clear error.
  * A missing renderer binary fails with an error that names the tool and
    the key that selected it.
  * Tools image (`Dockerfile`) installs pinned `merman-cli` and `mmdr`
    releases.
  * Unit tests for key parsing, argument construction and cache keys;
    README config and prerequisites documentation; `lumina init` scaffold
    comment showing the key.
* **Out of Scope:**
  * Changing the default renderer or removing `mmdc`/Chromium from the tools
    image. A later spec decides that from bake-off results.
  * Vector (PDF/SVG) figures for LaTeX output. That is a separate spec, and
    merman's PDF output makes it attractive.
  * A project-wide default in `lumina.yaml`. The setting is per target only.
  * Per-diagram renderer override (for example a fence attribute or
    `%%{init}%%` directive).
  * In-process Go renderers (`go-mermaid`) and Node-based ones (Pele),
    rejected for now for fidelity and runtime reasons. See the 2026-11-04
    comparison.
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
