# AGENTS.md

Guidance for AI coding agents working in this repository. Applies to the whole
repo; see also `CLAUDE.md` (local, not committed) for any machine-specific notes.

## Markdown

Run **markdownlint** on every Markdown file you create or change, and fix (or
consciously suppress) what it reports, **before publishing** — before you commit
or open a PR.

- Tool: `npx -y markdownlint-cli2 "<changed files>"` — e.g.
  `npx -y markdownlint-cli2 "docs/**/*.md" "*.md"`. No repo install; the first run
  fetches `markdownlint-cli2` and needs network.
- Config: `.markdownlint-cli2.jsonc` at the repo root is authoritative. It turns
  off line-length (`MD013`) and table-cell padding (`MD060`), allows tabs inside
  fenced code (`MD010` `code_blocks: false`), scopes duplicate-heading checks to
  siblings, and allows bold lead-in lines (`MD036`). Everything else is default.
- A finding you deliberately keep must be suppressed narrowly — an inline
  `<!-- markdownlint-disable-next-line MDxxx -->` with a reason, not a blanket
  rule change. Changing `.markdownlint-cli2.jsonc` is a deliberate, explained edit.
- `docs/features/**/*.md` is expected to lint clean; keep it that way.

## Text styling

`internal/text` is the single home for UI type styling. Every `widget.Label` or
`canvas.Text` that sets `TextStyle`, `Alignment`, `Truncation`, `Wrapping`, or
`TextSize` — `widget.NewLabelWithStyle` included — comes from a factory there
(`BoldLabel`, `Header3`, `Truncating`, `Note`, `Wrapping`, …), so the app keeps
one consistent fit and finish and one place to change a given style.

- Do not hand-roll a styled label or text in a feature package
  (`internal/regatta`, `internal/clock`, …), and do not add a local
  `*widget.Label`-returning helper. If `internal/text` lacks the style you need,
  add the factory there — with a test, following the existing `Header*` /
  `*Label` / `Truncating*` naming — then call it.
- A bare `widget.NewLabel(text)` with no styling is fine inline; the rule is
  about *styled* text. Setting `Importance` on a label is also fine inline —
  importance is per-use, not type styling.
- Keep the user-facing string itself in `internal/common` and pass it to the
  factory; `internal/text` never hard-codes copy.

## Releases

A **release** is a point-in-time compiled version of regattaClock, announced by an
annotated git **tag** (semantic version) and a **GitHub release**.

The version string lives in the repo-root **`version`** file
(`export VERSION=<x.y.z[-pre]>`) — the single source of truth. It is:

- read by the `Makefile` (`include version`) and `scripts/compile`, which compile
  it into the binary via `go build -ldflags -X` alongside the build branch,
  commit, timestamp, and the source URL (derived from the `go.mod` module path
  and the `origin` remote);
- shown by `regattaClock -v` / `-version` (indented JSON of `internal/version`'s
  `Current` struct) and by the app menu's **Version** item (a `key: value` window
  with a "View on GitHub" link to the built commit). The `full` field is the
  headline string: for a build past its tag it carries semver `+build` metadata
  (`0.4.1-alpha+127.gc0ffee`, `+…​.dirty` for an unclean tree); `version` alone
  is the release line it sits on;
- `dev` for every attribute in a plain `go run` / `go build` — the `-ldflags` are
  only applied by `scripts/compile` and `release.yml`.

The git **tag** is `v` + the `version` file's `VERSION`; the two must match.
See [`docs/features/releases.md`](docs/features/releases.md) for the branching
and versioning rationale behind the steps below.

Releases are cut from the release branch for the active line — today always
**`main`**. When asked to generate a release:

1. **Confirm the release point.** `git fetch origin`, then
   `git log --first-parent --oneline origin/main..origin/develop`. If `main` is behind
   `develop`, tell the team and ask whether to release from `main` as it stands or wait
   for a `develop` → `main` merge. **Do not merge `develop` into `main` yourself unless
   explicitly told to.**

2. **Find the last tag and the changes since it.**
   `git tag --list 'v*' --sort=-v:refname | head -1`, then
   `git log --first-parent --oneline <lastTag>..origin/main` (and
   `gh pr list --state merged --base main --limit 50` for titles).

3. **Choose the version** — `v<major>.<minor>.<patch>[-<pre>]`, semver.
   - **Major stays `0`.** Bump it only when the team explicitly asks for a major
     release; pre-1.0, even a breaking change is a minor bump.
   - **Minor** (`v0.4.x` → `v0.5.0`) — any new feature or user-facing behaviour change
     since the last tag. The usual bump.
   - **Patch** (`v0.4.1` → `v0.4.2`) — only bug fixes, docs, chore, tests, or CI since
     the last tag; no user-facing change.
   - The chosen `x.y.z[-pre]` (no `v`) is written to the repo-root `version` file
     **only in the `develop` → `main` promotion PR** — no other PR edits that
     file. Step 10's back-merge then carries it to `develop`, so after a release
     both branches' `version` equals the newest release, and a dev build's `-v`
     shows that version with a newer `commit`/`branch`.

4. **Choose the pre-release suffix.** If the previous tag ends in `-alpha` or `-beta`,
   ask the team whether the new tag keeps that suffix, advances it (`-alpha` → `-beta`),
   or drops it for a stable `v0.x.y`. Default: keep the previous suffix (every tag
   since `v0.7.0-beta` is `-beta`).

5. **Draft the notes** — a short, summarised **bullet list of changes since the last
   tag**, grouped by area (Personas, Finish Timer, Docs, CI, …), written from the merged
   PRs. A human summary, not a raw `git log` dump. These go in the GitHub release body
   only; there is no changelog file.

6. **Get explicit sign-off** on the version, pre-release status, and notes before
   tagging — pushing the tag publishes a GitHub release and builds artifacts, an
   outward-facing action.

7. **Tag and push** (annotated, one-line message in the terse style of the existing
   tags — the bullets live in the GitHub release):

   ```sh
   git checkout main && git pull origin main
   . ./version && [ "v$VERSION" = "<version>" ] || { echo "version file != tag"; exit 1; }
   git tag -a <version> -m "<one-line summary>"
   git push origin <version>
   ```

   The `version`-file check guards against tagging before the `develop` → `main`
   promotion PR bumped the file. A published tag is not moved; a wrong version
   means a new tag.

8. **Let `release.yml` run** (it triggers on the `v*` tag push):
   `gh run watch` / `gh run list --workflow=release.yml`. Jobs run
   `setup → build-macos / build-windows → sign-windows → provenance → release`
   (`sign-windows` skips until a signing cert secret is set). The `release` job
   **auto-creates the GitHub release** — title `Release <version>`, **empty
   body**, **not pre-release** whatever the suffix — with these assets:
   `regattaClock-<version>-macos-universal.dmg`,
   `regattaClock-<version>-windows-amd64-portable.zip`,
   `regattaClock-<version>-windows-setup.exe`, and `SHA256SUMS` (plus a
   build-provenance attestation). If a job fails, report it and stop — do not
   retag. To shake out a workflow change first, run it with
   **`gh workflow run release.yml --ref <branch>`**: everything builds and
   uploads to the run, but `release` is skipped (no tag).

9. **Finalise the GitHub release** (the workflow does not):
   - `gh release edit <version> --notes-file <notes>` — add the bullet-point notes.
   - If it should be a pre-release: `gh release edit <version> --prerelease` (the
     workflow forced `prerelease: false`).
   - `gh release view <version>` — confirm all four assets are attached.

10. **Back-merge `main` into `develop`.** The promotion PR bumped `version` on
    `main` only. Bring it back so `develop` reports the new release and the next
    promotion PR does not conflict on that file:

    ```sh
    git fetch origin
    git merge-base --is-ancestor origin/develop origin/main || echo "develop has moved on - merge main into a branch from develop instead"
    git checkout -b chore/sync-version-<version> origin/main
    git push -u origin chore/sync-version-<version>
    gh pr create --base develop --title "chore: sync develop's version file with main (<x.y.z[-pre]>)"
    ```

    When `develop` has gained no commits since the promotion, the PR's only
    change is `version`. If it has, branch from `origin/develop` and
    `git merge origin/main` instead; resolve any `version` conflict to the new
    release. Ask the team to merge with **"Create a merge commit"**, never
    squash: a squash copies the file change without the shared history, so the
    conflict returns at the next promotion.

11. **Report** the tag, the reason for that bump, the pre-release status, and the
    release URL.

### Version bumps & maintained lines

- Pre-1.0 (`0.x`), the bump rule is step 3: minor for any user-facing change
  (feature *or* breaking — call breaking out in the notes), patch for
  fixes/docs/chore/tests/CI only. The choice is made ad-hoc at promotion time
  from the merged-PR titles since the last tag.
- Declaring **1.0** is a deliberate future decision, not triggered by branching;
  criteria are TBD (see `docs/features/releases.md`).
- There is one `develop` and one `main` today. If an older major line ever needs
  continued fixes after `main` has moved on, cut a **`release/v<N>`** branch from
  that line's last tag and tag its patch releases from there — never a second
  long-lived `develop`. Not in use today; rationale in
  [`docs/features/releases.md`](docs/features/releases.md).

`test.yml` does not run on tags, so make sure `main` is green before tagging.

### Dependency updates and the release toolchain

`release.yml` pins the **Fyne packaging tool** (`go install
fyne.io/tools/cmd/fyne@vX.Y.Z` in `build-macos`) rather than `@latest`: a tools
release can change how `fyne package` builds (v1.7.5 began building the darwin
universal binary itself, which broke the `v0.12.0-beta` macOS job). The pin is
moved deliberately, as part of a dependency update:

1. `make update-deps` (`go get -u ./...` and `go mod tidy`) on a branch from
   `develop`, then build, vet and test.
2. Check for a newer `fyne.io/tools` release
   (`go list -m -versions fyne.io/tools`) and read its changelog. If there is
   one, bump the pin in `release.yml` and adjust the build steps to match.
3. Whether or not the pin moved, run the release build on the branch before
   merging - `gh workflow run release.yml --ref <branch>` - and check that it
   passes (the `release` job is skipped: no tag). A Fyne library update can
   break packaging as well as the tool can.

`cmd/regattaClock/FyneApp.toml` + `-app-version` (fed from the `version` file in
CI, pre-release suffix stripped) is a separate OS-level version resource — the
Windows `VERSIONINFO` and the macOS `CFBundleShortVersionString`. It is derived,
never hand-edited. See
`docs/features/trusted-distribution/windows-packaging.md`.

## New personas

A **new persona** request is a design proposal first, not an immediate
implementation. When asked to add one:

1. **Write a stand-alone design doc**, not a section tacked onto an existing
   file: `docs/features/personas/new/<persona-name-kebab>.md` (kebab-case the
   persona's name — create the `new/` directory if it doesn't exist yet).
   Follow the shape of an existing persona write-up (see the RD/ST/FT entries
   in [personas/README.md](docs/features/personas/README.md)) — what it does,
   what it does not do, its entry point, its constraints — plus whatever the
   proposal still leaves open. The doc must also include:
   - **Existing-code reuse analysis** — what's already in the codebase
     (the persona registry, session/write-path plumbing, `internal/uitheme`,
     sidecar patterns, …) this persona can build on rather than duplicate.
   - **A high-level implementation plan** — the shape of the work, weighed
     against (a) dependencies on existing system architecture and (b) any
     `docs/features/TODO.md` items this persona's delivery is blocked on or
     would benefit from landing first. Close the plan with a rough read on
     *when* the persona could realistically be started, given those
     dependencies — an ordering, not a date (e.g. "after the
     `ScheduleOrigin` TODO item lands" or "no blockers, can start now").
2. **Reference it from `docs/features/TODO.md`** — add a bullet pointing at
   the new doc (the "Persona additions — requirements & constraints not yet
   charted" section is the natural home, matching the existing
   Result-publishing / Register Results / Social Post placeholder entries).
3. **Once the persona is actually implemented in source** (not before, and
   not as part of writing the proposal):
   - Fold its description into `docs/features/personas/README.md`'s persona
     table and per-persona sections, in the same voice as the existing
     personas (Does / Does not / Entry / Constraint).
   - Update the `docs/features/TODO.md` entry to reflect that it's done —
     remove the placeholder bullet rather than leaving a stale "not yet
     charted" note.
   - **Delete** `docs/features/personas/new/<persona-name-kebab>.md` — its
     content now lives in README.md, so the stand-alone doc no longer serves
     a purpose.
