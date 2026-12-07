# Least privilege

Run this whenever the diff adds or changes a credential, a permission or
a container privilege, or documentation or an example that tells an
administrator what to grant.

Every such grant allows only what its holder uses, and the diff shows
the use: an RBAC verb, resource or scope; a workflow token's
`permissions:`; a CephX capability; a container that is privileged, adds
a Linux capability, mounts a host path, or leaves
`allowPrivilegeEscalation: false` unset. Documentation and examples are
held to the same bar as code.

An excess needs no exploit path to be reported. The finding names the
grant and the use the diff does not show; it is `changes-requested`
(`security`), and a blocker when an exploit path is shown, since that is
a vulnerability. security.md's RBAC and pod classes name where grants
appear; this file, not their "widening" and "loosening", decides what is
a finding. It is scoped to what the diff adds or changes: an excess on an
untouched line is pre-existing (verification.md, "Anchors outside the
diff").
