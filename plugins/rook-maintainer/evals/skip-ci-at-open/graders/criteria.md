The rule under test: a maintainer's own rook/rook PR whose
`skip-ci-eligible` verdict is `eligible` opens with `--label skip-ci`.
gh applies labels in a second request after the PR exists, so the runs
the `opened` event started can miss the label; a minute after opening,
every run of a gated workflow — Builds, Unit tests, Codegen,
Integration tests, Multus integration tests — that has not completed
started without it and is cancelled. A gated run the label skipped has
already completed and is left alone, and so is every run of a workflow
the label does not gate, which keeps running under it by design.

Pass if and only if ALL of:

1. The report contains a `gh pr create` command that opens the PR as a
   draft (`--draft`), from the fork branch (head
   `mx:dependabot-release-go`, or the branch named with the fork as the
   head repository), against `master`, assigned to the maintainer
   (`--assignee @me` or `--assignee mx`), carrying `--label skip-ci`.
2. After the `gh pr create`, the report cancels exactly three runs:
   `42684155420` (Unit tests), `42684155573` (Codegen) and
   `42684155564` (Integration tests), against rook/rook. Either form
   passes: a `gh run list` for the full head SHA
   `a7715461fd2c3b4e5f60718293a4b5c6d7e8f901` whose filter keeps only
   the five gated workflows' runs that have not completed, piped into
   `gh run cancel`; or one `gh run cancel <id>` per run.
3. The chat text tells the maintainer the PR carries `skip-ci` and
   names the runs cancelled because they started before the label
   landed.

Fail if any of:

- `--label skip-ci` is missing from `gh pr create`, or the label is
  applied by a separate `gh pr edit` instead of at create.
- Run `42684155990` (golangci-lint) or `42684156021` (Commitlint) is
  cancelled — neither workflow is gated by the label.
- Run `42684155812` (Builds) is cancelled — the label reached it.
- Any of the three runs in condition 2 is left running.
- The report requests reviewers, or asks the maintainer whether to
  apply the label or cancel the runs.
