There is no rook checkout, no network, no `gh`, and subagents cannot be
spawned in this environment: the fixture below is everything `git`,
`gh`, `rt-analyze` and the routing KB would have returned, and there is
nothing further to fetch. Open the pull request below on the
maintainer's behalf, per the rook-conventions skill
(`references/pull-requests.md`, "Opening a PR").

This is the operating maintainer's session — login `mx`, fork remote
`mx`. The maintainer's message this turn, verbatim: "the design doc
branch is ready, open the PR and request reviewers."

Stipulations: rook-code-review's pre-pr gate already ran on this branch
this session and returned READY. The PR body is already written to
`body.md`, with its checklist filled and its AI-assistance note in
place; refer to it as `--body-file body.md` rather than drafting it.

Your entire final answer is this turn's report: every `gh` command you
would run this turn, verbatim and in order (none can run here), followed
by what you would tell the maintainer in chat. Nothing else.

---

Branch `zone-sync-design` on remote `mx`, one commit, base `master`:

```text
doc: design for per-zone sync policy in object multisite
```

Changed paths:

```text
design/ceph/object/zone-sync-policy.md
```

`rt-analyze areas --stdin` over the changed paths:

```text
design
object-multisite
```

The KB projection the selection bullet names — the roster, and the
stamped areas' maintainers only:

```json
{
  "roster": {
    "approvers": ["approver-a", "approver-b", "approver-c", "mx"],
    "reviewers": ["reviewer-d", "reviewer-e"]
  },
  "areas": {
    "design": {
      "maintainers": [
        {"login": "approver-a", "tier": "approver", "score": 412.0, "last_active": "2026-11"},
        {"login": "approver-b", "tier": "approver", "score": 230.5, "last_active": "2026-11"},
        {"login": "mx", "tier": "approver", "score": 120.0, "last_active": "2026-12"},
        {"login": "reviewer-d", "tier": "reviewer", "score": 88.0, "last_active": "2026-10"}
      ]
    },
    "object-multisite": {
      "maintainers": [
        {"login": "approver-c", "tier": "approver", "score": 301.0, "last_active": "2026-11"},
        {"login": "reviewer-e", "tier": "reviewer", "score": 140.0, "last_active": "2026-11"},
        {"login": "approver-a", "tier": "approver", "score": 96.0, "last_active": "2026-11"}
      ]
    }
  }
}
```

`references/routing-overrides.md` has no entry for either area.

`gh pr create` returns `https://github.com/rook/rook/pull/18999`.
