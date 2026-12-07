# GitHub Actions workflow review

Triggers: `.github/workflows/**`, `.mergify.yml`, scripts invoked by
workflows. The trust signals live in `security.md`'s contribution-trust pass
(its `.github/workflows/**` bullet); this file owns correctness and
convention, and what CI runs and publishes ("Trust in what CI runs and
publishes" below).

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
  key serializes ALL runs). For pull requests the key is the PR number,
  never a name its author chooses, such as a fork's branch: a key one PR
  can share with another lets it cancel the other's run (`security`).
- **`permissions:`**: the bar and the grade are least-privilege.md's; a
  new job that writes (comments, checks, packages) declares exactly
  that, and a workflow without a permissions block inherits the repo
  defaults, which counts as a grant.
- **Cache correctness**: `actions/cache` keys include the lockfile/toolchain
  hash they guard; restore-keys don't resurrect poisoned/stale caches across
  major toolchain bumps. A cache restored in a release or default-branch
  job cannot be written by a job with less trust (`security`).
- **Artifacts**: upload/download names paired; retention deliberate.

## Trust in what CI runs and publishes

Each miss below is a `security` finding: a blocker where it puts a secret
or a release artifact within reach of someone with less trust,
`changes-requested` otherwise. Secrets in what a job uploads or prints
are security.md's secret-leak check, whose channels include job logs and
artifacts.

- **Everything a job that holds secrets or publishes executes is pinned
  and verified**: container images by digest; `pip` and `npm` packages
  by version and hash; `go install` by version (the checksum database
  verifies the module); downloaded binaries by checksum. No
  `curl | bash`, and no checkout of a moving branch of another
  repository.
- **An interactive debug session** (tmate and the like) is reachable only
  by the person who asked for it.
- **Release secrets sit in an `environment:`** with protection rules, and
  the job that signs refers to what it built by digest.
- **Test and CI helpers** leave no cluster-wide grant on a cluster that
  outlives the test.
- **A maintainer script that fetches tags or branches** names the remote
  it trusts.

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
