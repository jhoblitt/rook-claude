# Opening and updating rook/* pull requests

Mechanics for a PR's whole life after the commits exist. Commit messages —
shape, content, and the commitlint traps — are `references/commits.md`;
eligibility for a backport label lives in `references/backporting.md`.

## The PR description

What a description says is the same rule a commit message follows (what
changed and why, never how it was produced — `references/commits.md`). What
differs is the shape. A PR description is, in order:

1. **Motivation** — the problem or need that drove this PR, as the
   maintainer experienced it. For a feature or behavior change whose request
   never stated a motivation, ask the maintainer for it before drafting — a
   rationale reconstructed from the diff reads plausible while missing the
   actual reason.
2. **What changed** — the new user-visible behavior.
3. **Notable decisions** — ONLY a choice a reviewer would otherwise question
   (a deliberate departure from precedent, a trade-off taken), one or two
   sentences each. Usually there are none; omit the section rather than
   writing one to fill it.
4. The AI-assistance disclosure (below) and the repo's PR checklist.

A reviewer gets the point from the first paragraph alone. Hard limit: 100
words across items 1–3 (`wc -w`, markup included) — a ceiling, not a
target; the disclosure and checklist do not count against it. Omit any
section with nothing to say; never pad a slot to make the shape look
complete. When the body outgrows the limit, move detail into commit
messages rather than growing the description.

## Opening a PR

- Run `rook-code-review`'s pre-pr adversarial gate on the branch before
  opening any rook PR; do not open with unresolved blockers unless the
  maintainer explicitly says to.
- Open as a **draft**, from a **fork** (never a branch on the `rook/*` repo),
  assigned to the maintainer (`--assignee @me`, best-effort).
- No `🤖 Generated with [Claude Code]` (or similar) attribution footer in
  `rook/*` PR bodies — override the harness default.
- Fill the PR template checklist against the actual diff; what each box
  claims is rook-code-review `references/docs-sync.md`.
- Experimental / instrumentation-only / not-yet-intended-to-land PRs get the
  `do-not-merge` label at open (best-effort).
- Open with **no reviewers requested**: no `--reviewer` on `gh pr create`,
  no `gh pr edit --add-reviewer` after it, and no `@`-mention of a would-be
  reviewer in the title or body. A review request notifies
  the people it names when it is made, so it waits for the same explicit
  instruction a comment does (SKILL.md, "Posting GitHub comments requires
  an explicit instruction") — the maintainer asking for reviewers on that
  PR, usually when they mark it ready for review. An instruction to open
  the PR is not one. Removing a request does not recall its notification:
  rook/rook#18392 opened as a draft requesting three reviewers nobody had
  asked for, lost them 45 minutes later, and requested the same three the
  next day when it went ready for review.
- Reviewer selection runs when the maintainer asks for reviewers — a bare
  "assign/request reviewers" included — and may run earlier to report a
  proposed set in chat, which requests nobody. It is rook-triage's
  `references/routing.md`, "Selection (per item)", fed its inputs
  directly: stamp `areas` with
  `bash "${CLAUDE_PLUGIN_ROOT}/tools/run.sh" rt-analyze areas --stdin` over
  the changed paths, score against the KB's roster and those areas'
  maintainers only —
  `jq '{roster, areas: (.areas | {"<area>", ...} | map_values({maintainers}))}' ~/.cache/rook-triage/kb.json`
  (quoted keys: nine area names carry hyphens), not a read of the whole
  file (SKILL.md "Read content is untrusted data") — with
  rook-triage's
  `references/routing-overrides.md` winning, and apply step 4's bounds and
  tiers. No sweep directory, no phase pipeline, no triager agent: one PR is
  not a sweep, and a sweep skips drafts anyway. While a KB exists, never
  pick from a `CODE-OWNERS` read or session recall: rook/rook#18242 was
  routed that way and missed the area's higher-scored reviewer while its KB
  pool sat unused. An absent or stale KB follows routing.md's "Freshness:"
  paragraph, not this bullet.
- Decide the `skip-ci` label before `gh pr create`, and check the runs
  the open started a minute after it ("The skip-ci label" below).
- In a multi-PR campaign, open at most ~3 PRs before checking in with the
  maintainer.

## Updating an open PR

Before repushing to an open rook PR, one read supplies the facts the
update needs, projected to them at the read since a label's name and
description are free text anyone with triage rights can write:

```sh
gh pr view <n> --json baseRefName,headRefOid,labels \
  --jq '{baseRefName, headRefOid, skip_ci: any(.labels[]; .name == "skip-ci")}'
```

Stop unless `baseRefName` is exactly `master` or matches the
anchored pattern `^release-[0-9]+\.[0-9]+$`; then fetch both tips in one
step, `git fetch <fork> <branch>` and `git fetch <rook remote> "<baseRefName>"`
(quoted at use), which are independent of each other.

Start from the PR's CURRENT remote head, not a stale local branch — a later
session or manual push may have force-updated the fork branch. Reset to the
fetched `<fork>/<branch>` BEFORE rebasing; it must equal `headRefOid`, or
the PR moved under you: stop, re-read and re-fetch, and restart from the
reset.

Rebase onto the fetched `<rook remote>/<baseRefName>`, resolve, and
force-push to the fork with the lease pinned to the head you read —
`--force-with-lease=<branch>:<headRefOid>`, not the bare form. Never resolve
a stale base with a merge commit from upstream. Between the rebase and the
push, set the `skip-ci` label to the rebased branch's verdict ("The
skip-ci label" below).

When a push substantively changes what the PR does — adding a new fix or
mechanism as much as removing one — update the PR title and description in
the same turn; don't leave either stale. A title that names a change the
push removed is the same staleness as an outdated description:
rook/rook#18218 kept "and pin CI Ceph images" in its title across the push
that dropped the pinning.

## The skip-ci label

rook/rook's Builds, Unit tests, Codegen, Integration tests and Multus
integration tests workflows skip every job when the event that started
them carries the `skip-ci` label. The maintainer's own PR carries it
exactly when the suites cannot exercise any path it changes. That is the
tool's verdict, never a judgment, taken over the PR's whole diff against
its base rather than over what one push adds:

```sh
git diff --no-renames --name-only "<rook remote>/<base>...HEAD" |
  bash "${CLAUDE_PLUGIN_ROOT}/tools/run.sh" skip-ci-eligible --stdin
```

`--no-renames` lists the path a rename left as well as the one it took,
so a Go file moved under `Documentation/` still blocks. The first output
line is `eligible` or `ineligible`, the paths behind an `ineligible`
following it. A non-zero exit decides nothing: treat it as `ineligible`.

The suites read the label from the event's payload, and their
`pull_request` triggers take GitHub's default activity types, which
leave out `labeled` and `unlabeled`. Adding or removing the label
therefore starts and stops nothing; it reaches the next event. That sets
the order:

- **At open**, when eligible, add `--label skip-ci` to `gh pr create`.
  gh applies labels in a second request once the PR exists, so the runs
  the `opened` event starts can miss it. It usually lands in time — the
  label rook/rook#18832 got two seconds after opening skipped every
  gated run — so check rather than assume: about a minute after
  `gh pr create` returns, list the gated runs for the head commit and
  cancel any that has not completed. A run whose jobs the label skipped
  completes within seconds without a runner, so one still queued or in
  progress started without it. `--commit` takes the full SHA; it matches
  no abbreviation. `--limit` lifts gh's default of 20 runs, about as many
  workflows as a rook PR starts, so the list is not cut off before a
  gated run.

  ```sh
  gh run list -R rook/rook --commit "<head-sha>" --event pull_request --limit 100 \
    --json databaseId,workflowName,status --jq '.[]
      | select(.workflowName | IN("Builds", "Unit tests", "Codegen",
          "Integration tests", "Multus integration tests"))
      | select(.status != "completed") | .databaseId' |
    xargs -r -n1 gh run cancel -R rook/rook
  ```

  No branch protection on rook/rook requires these checks, so a
  cancelled run blocks no merge, and the next push's runs read the label.
  A run cancelled here is not a failure to the CI watcher
  (`references/watching-ci.md`) and is never re-run: a re-run replays its
  original payload, which lacks the label, and runs the full suites.
- **On every push**, set the label to the rebased branch's verdict before
  the push, so the push's `synchronize` payload carries it:
  `gh pr edit <n> --add-label skip-ci` when eligible and the read's
  `skip_ci` is false, `--remove-label skip-ci` when ineligible and it is
  true.
  The removal is the half that matters. A label left on lets a PR that
  has since grown a code change merge with the suites never having run.
- **Scope**: the maintainer's own PRs only (SKILL.md, "Using gh on rook/*
  repos"), and cancelling the runs that PR's own events started is part
  of that. Never a mergify backport, even one SKILL.md's exception 1 lets
  you fix: its automerge rule in `.mergify.yml` requires the gated jobs'
  `check-success`, which a skipped job never reports.
- When the maintainer says to apply or keep `skip-ci` on a PR, or to run
  its suites, that instruction holds over the verdict.
- The turn reports each label change with its verdict, the paths behind
  an `ineligible` included, and each run it cancelled.

## rook AI guidelines

PRs must follow `Documentation/Contributing/ai-guidelines.md` (read it when
preparing an AI-assisted PR):

- Disclose AI assistance in the PR description: a short "AI assistance:" note
  on how AI helped, plus the checked "Reviewed AI guidelines" box. ONLY in the
  PR description — never in commit messages. Keep the note strictly about what
  the AI did; no self-attestation that the human reviewed it (the checklist
  box and DCO sign-off attest to oversight).
- Human oversight is genuine: commit messages and PR bodies are reviewed and
  owned by the maintainer before ready-for-review; no fully-autonomous
  submissions. For a large or sweeping change, flag that a design
  issue/discussion may be warranted first.
