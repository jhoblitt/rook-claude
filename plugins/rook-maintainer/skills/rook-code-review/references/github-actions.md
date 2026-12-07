# GitHub Actions workflow review

Triggers: `.github/workflows/**`, `.mergify.yml`, scripts invoked by
workflows. Security angle (secrets, pull_request_target, injection) lives in
`security.md`; this file owns correctness and convention.

## The oracle rule is inverted here

rook CI does NOT lint its own workflows. Run the linters as part of the
review and triage their output (locally against the changed files — this is
read-only and allowed even for others' PRs, on a scratch copy):

```sh
actionlint <changed workflow files>      # with shellcheck installed, it
                                         # also lints inline run: scripts
GITHUB_TOKEN=$(gh auth token) pinact run --check --verify <changed workflow files>
```

Report what they find (neither is CI-covered): actionlint's diagnostics, and
pinact's diff — a tag or branch ref (`@v4`, `@main`) comes back as a `-`/`+`
rewrite and is a finding; a `# vX.Y.Z` comment disagreeing with its SHA comes
back as a mismatch error and is a lesser one. Then the judgment checks below
that neither tool makes.

## Pinning

Check the diff does not drop `dependabot.yml`'s `github-actions` entry — the
bump loop the `# vX.Y.Z` comments exist for is rook-conventions
`references/workflows-and-ci.md`.

## Logic review (what actionlint misses)

- **Trigger/context mismatch**: `github.event` payload fields differ by
  trigger (`pull_request` vs `push` vs `workflow_dispatch` vs `schedule`) —
  a step reading `github.event.pull_request.*` in a workflow also triggered
  by push gets empty strings, which then flow into conditions silently.
- **`if:` semantics**: expressions vs strings (`if: ${{ false }}` vs
  `if: "false"`), missing `always()`/`failure()` where cleanup must run,
  `cancelled()` handling; job-level vs step-level condition placement.
- **Output plumbing**: `$GITHUB_OUTPUT` written names match
  `needs.<job>.outputs.<name>` / `steps.<id>.outputs.<name>` readers; a
  renamed output with a stale reader fails silently to empty-string.
- **Concurrency groups**: new long-running workflows set `concurrency` so
  superseded runs cancel; the group key actually varies by ref (a constant
  key serializes ALL runs).
- **`permissions:`**: the bar and the grade are least-privilege.md's; a
  new job that writes (comments, checks, packages) declares exactly
  that, and a workflow without a permissions block inherits the repo
  defaults, which counts as a grant.
- **Cache correctness**: `actions/cache` keys include the lockfile/toolchain
  hash they guard; restore-keys don't resurrect poisoned/stale caches across
  major toolchain bumps.
- **Artifacts**: upload/download names paired; retention deliberate.

## Matrix logic

- Every matrix dimension is actually CONSUMED by the job (an unused
  dimension multiplies CI cost for nothing).
- `include`/`exclude` produce the intended combinations — enumerate them
  when non-trivial; `fail-fast` and `max-parallel` are deliberate choices
  (burn-in style matrices want `fail-fast: false`).
- **Job names are status checks.** Which changes rename a check, and the
  `.mergify.yml` reconciliation they owe, is rook-conventions
  `references/workflows-and-ci.md`, "Workflow changes and `.mergify.yml`",
  as is how a clean check is reported. In review an unreconciled pin is a
  finding; a job absent from `.mergify.yml` is not one (label-gated and
  nightly suites are typically absent).

## Rook conventions

- **Kubernetes versions in matrices are deliberate coverage.** What a
  downgrade may not dodge, and what a new pin confirms first, is
  rook-conventions `references/workflows-and-ci.md`, "CI Kubernetes
  versions". In review, a downgrade is a finding, and so is a new pin
  whose image nobody confirmed exists.
- **`GOFLAGS=-tags=ceph_preview`** (or equivalent TAGS plumbing) must
  survive workflow edits — rook-conventions
  `references/building-and-testing.md` "The build tag" is why removing it on
  a green run is not safe.
- **`go-version` tracks `go.mod`.** The pin and its matrix exception are
  rook-conventions `references/workflows-and-ci.md`, "GitHub Actions
  workflows". In review, a pin that drifts from `go.mod`, or a matrix
  that omits its version, is a finding.
- Label-gated and nightly-only suites (tmate `debug-ci`, `TestCephMgrSuite`)
  exist — a workflow change that silently promotes one into the PR-gating
  set (or demotes a gate) is a finding.
- Burn-in matrices (dummy `instance: [1..N]` dimensions) are a sanctioned
  TEMPORARY flake-measurement pattern — flag one appearing in a PR that is
  headed for merge; they must be dropped before merge.
