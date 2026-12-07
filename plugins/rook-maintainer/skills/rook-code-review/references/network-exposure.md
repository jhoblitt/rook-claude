# Network exposure and insecure defaults

Run this whenever the diff adds a Service, port or socket, or a link
between daemons or sites, or sets how a credential-bearing channel or a
security setting defaults, or how a reconcile writes one. security.md's
TLS class covers what a client verifies; this file asks what the diff
exposes and what it leaves unset.

1. **Listeners authenticate.** A new Service, port or socket that serves
   a control or admin API has authentication and TLS, or the report says
   why its network position is enough.
2. **Peers authenticate.** A link between daemons or sites that carries
   cluster state authenticates its peer.
3. **Credentials travel encrypted.** A channel that carries credentials —
   an admin API, a key management service, a replication link — uses TLS
   by default.
4. **Unset means secure.** When a security setting is unset, the default
   is the secure value.
5. **Reconcile keeps the administrator's setting.** A reconcile does not
   remove or reset a security setting the administrator applied through
   another documented route. A documented route is not the out-of-band
   mutation verification.md excludes.

A miss is `changes-requested` (`security`), and a blocker when it puts a
credential or an admin API within reach of someone the deployment does
not trust.
