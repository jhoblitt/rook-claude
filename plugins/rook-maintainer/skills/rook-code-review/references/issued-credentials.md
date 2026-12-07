# Issued credentials

Run this whenever the diff creates or edits a CephX user, an RGW user or
subuser, or the capabilities of either, or issues, rotates or stores a
key for one. security.md's credential canon decides what is secret and
where it may travel; this file asks what the credential grants and when
it ends.

## CephX capabilities

Checks 1–4 apply least-privilege.md to a Ceph user, and are graded
there.

1. **Least capability.** Each capability (`mon`, `mgr`, `osd`, `mds`) is
   the least the holder's function uses. A profile (`profile rbd`,
   `profile rbd-read-only`) is preferred to `allow rw` or `allow *`.
2. **Scope in every capability.** A user described as restricted to a
   pool, a RADOS namespace or a filesystem carries that scope in every
   capability, not in one. Ceph reads a grant without `pool=`,
   `namespace=` or `fsname=` as covering all of them, and an
   unconstrained `mgr 'allow rw'` or `allow command` grant reaches the
   whole cluster.
3. **Updates replace.** A path that updates an existing user (upgrade,
   re-run, rotation) sets its whole capability set. Appending to or
   merging with the old set keeps the older, wider grant.
4. **No admin where a scoped key works.** No daemon or client gets
   `client.admin` where a scoped key would serve. Which containers mount
   a keyring is privileged-containers.md's.
5. **One entity per consumer.** Two consumers are never handed the same
   entity: a user's name meets external-ownership.md's "Unique names",
   and that file's contract grades a collision.

## Lifecycle

A credential ends when the reason for it ends. For every key or user the
diff issues:

6. **Deletion revokes.** When the CR is deleted, the credential is
   revoked in Ceph or RGW, not only its Secret removed.
7. **Withdrawal revokes.** When the access that justified it is
   withdrawn — a namespace leaves an allow list, a reference changes —
   it is revoked.
8. **Features own their users.** A user is created when the feature that
   needs it is enabled, and removed when it is disabled.
9. **Rotation retires.** When a key is rotated, the previous one is
   retired, at once or after an overlap the API bounds (CSI's
   `keepPriorKeyCountMax`).
10. **No stale pickup.** A CR created again does not pick up a credential
    left by its earlier incarnation: a Secret that survived it, or an
    RGW or CephX user whose keys were never revoked.

## The review contract

- The report STATES, for each credential the diff issues, its
  capabilities and what revokes it — in the finding when flagged, under
  audited-and-clean otherwise.
- A credential that outlives its reason (6–10) is `changes-requested`
  (`security`), and a blocker when someone whose access was withdrawn
  can still use it.
