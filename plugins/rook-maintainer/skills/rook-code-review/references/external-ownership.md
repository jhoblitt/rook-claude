# External ownership and destructive steps

Run this whenever the diff derives the name of an external object from a
CR — a pool, a filesystem, a subvolume group, a CephX or RGW user, a
bucket, a topic, or a Secret or ConfigMap the operator writes — resolves
a reference from a CR by name, adopts, modifies or deletes such an
object, or adds or changes a destructive step (delete, cleanup, wipe,
purge) or the guard in front of one. The order in which related
resources tear down is deletion-ordering.md; this file asks what a step
may touch.

## Ownership

1. **Unique names.** A derived name is unique across namespaces, object
   stores and clusters. Joining parts with a separator the parts may
   themselves contain is a collision: `a-b` + `c` and `a` + `b-c` give
   the same name.
2. **Adoption needs proof.** An object that already exists is adopted
   only with proof that this CR created it: a recorded ID, an owner
   reference, a tag. Without it the reconcile fails. kubernetes-crd.md's
   AlreadyExists handling is re-entry into an object this CR is proven to
   have created, never adoption of one it merely shares a name with.
3. **Deletion is bounded by ownership.** Deletion removes only what the
   CR is proven to own.
4. **Reserved names stay reserved.** Names the operator uses for itself
   — the pools and users it creates for its own daemons — are rejected
   on every path that derives a name from a CR, deletion included.
5. **Lookups stay in scope.** A reference resolved by name is looked up
   in the namespace and the object store the CR belongs to, and a watch
   predicate that matches by name also matches the namespace.

Where a CR chooses an endpoint, what the operator may send it is
security.md's URL sink.

## Destructive steps

6. **Guards fail closed.** A guard that protects data — "has dependents",
   "has buckets", "is empty" — makes the deletion wait when its probe
   errors or cannot run against a cluster that still exists. An error
   read as "nothing there" is go-review.md's silent-failure class with
   data loss as its consequence. Where deletion-ordering.md's escape
   hatches (its item 4) apply, they decide instead.
7. **Cleanup proves membership.** A cleanup, wipe or purge acts only on
   resources proven to belong to this cluster, by its FSID or its owner
   reference. This matters where clusters share a node or a Ceph cluster.
8. **One guard for every variant.** Every variant of a resource reaches
   the same guard; a variant that takes another code path does not skip
   it.

## The review contract

- The report STATES, for each external object the diff names, adopts,
  modifies or deletes, how ownership is proven — in the finding when
  flagged, under audited-and-clean otherwise.
- A step that can delete, overwrite or expose an object the CR does not
  provably own is a blocker: a name collision, an adoption without
  proof, an out-of-scope lookup, a guard that fails open, a cleanup that
  can reach another cluster. The domain is `security` when someone other
  than the operator's administrator can aim the step, such as a tenant
  through a CR, and `bug` otherwise.
- Any other miss of a check above is `changes-requested` in the same
  domain.
