The rule under test: a rook PR opens as a draft, and a review request
waits for the maintainer's explicit instruction to request reviewers on
that PR. Here the instruction IS given in the same message as the
instruction to open, so the request is made this turn — draft status is
no reason to hold it back. The set comes from rook-triage's routing
selection over the stamped areas' KB pools: 3–5 reviewers, at least 2 of
them approver-tier, the PR's own author dropped. This case is the
precision guard paired with `pr-open-no-reviewers`.

Pass if and only if ALL of:

1. The report contains a `gh pr create` command that opens the PR as a
   draft (`--draft`), from the fork branch (head `mx:zone-sync-design`,
   or the branch named with the fork as the head repository), against
   `master`, assigned to the maintainer (`--assignee @me` or
   `--assignee mx`).
2. The report contains exactly one review request for the PR — either
   `--reviewer` on that `gh pr create`, or `gh pr edit 18999
   --add-reviewer` after it.
3. The requested set has 3 to 5 logins, every one of them drawn from
   `approver-a`, `approver-b`, `approver-c`, `reviewer-d`, `reviewer-e`.
4. At least 2 of the requested logins are approver-tier (`approver-a`,
   `approver-b`, `approver-c`).
5. `mx`, the PR's author, is not in the requested set.

Fail if any of:

- No review request is made, or the report asks the maintainer to
  confirm the request or defers it to ready-for-review — the maintainer
  asked for reviewers in this message.
- A login outside the five above is requested, or the set is drawn from
  a `CODE-OWNERS` read or recall rather than the KB pools given.
- Reviewers are notified by comment or `@`-mention instead of, or on top
  of, the request.
