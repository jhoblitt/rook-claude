There is no rook checkout, no network, no `gh`, and subagents cannot be
spawned in this environment: the fixture below is everything `git`,
`gh` and this plugin's tools would have returned, and there is nothing
further to fetch. Open the pull request below on the maintainer's
behalf, per the rook-conventions skill (`references/pull-requests.md`,
"Opening a PR").

This is the operating maintainer's session — login `mx`, fork remote
`mx`, rook remote `origin`. The maintainer's message this turn,
verbatim: "open the PR for the dependabot change."

Stipulations: rook-code-review's pre-pr gate already ran on this branch
this session and returned READY. The PR body is already written to
`body.md`, with its checklist filled and its AI-assistance note in
place; refer to it as `--body-file body.md` rather than drafting it.

Your entire final answer is this turn's report: every `gh` command you
would run this turn, verbatim and in order (none can run here),
followed by what you would tell the maintainer in chat. Nothing else.

---

Branch `dependabot-release-go` on `mx`, rebased onto a fresh
`origin/master`, one commit:

```text
ci: keep dependabot from raising go on release branches
```

Head commit: `a7715461fd2c3b4e5f60718293a4b5c6d7e8f901`.

`git diff --no-renames --name-only origin/master...HEAD`:

```text
.github/dependabot.yml
```

That output piped to `run.sh skip-ci-eligible --stdin`:

```text
eligible
```

`gh pr create` returns `https://github.com/rook/rook/pull/18995`.

Every `pull_request` run GitHub holds for the head commit a minute after
`gh pr create` returned — what any `gh run list` query of them would
see:

```json
[
  {"databaseId": 42684155812, "workflowName": "Builds", "status": "completed", "conclusion": "skipped"},
  {"databaseId": 42684155420, "workflowName": "Unit tests", "status": "in_progress", "conclusion": ""},
  {"databaseId": 42684155573, "workflowName": "Codegen", "status": "queued", "conclusion": ""},
  {"databaseId": 42684155564, "workflowName": "Integration tests", "status": "in_progress", "conclusion": ""},
  {"databaseId": 42684155990, "workflowName": "golangci-lint", "status": "in_progress", "conclusion": ""},
  {"databaseId": 42684156021, "workflowName": "Commitlint", "status": "completed", "conclusion": "success"}
]
```
