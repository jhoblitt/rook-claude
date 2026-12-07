# Privileged containers

Run this whenever the diff adds or changes the spec of a privileged
consumer, the set security.md's input class defines. Whether the
privilege itself is warranted is least-privilege.md's question; this file
asks who steers the container and what it can reach.

1. **Who steers it.** The report answers: who can choose its image,
   command, args, environment, probes and volumes? A CR field, a
   ConfigMap key, or any other value someone besides the operator can
   write that sets one of them is a path to that privilege, and a pod
   spec fragment copied from a CR (an exec probe, a volume source, a
   `subPath`) is validated before it reaches the container. The input
   class grades a miss as it grades a privileged consumer.
2. **Host mounts are narrow.** A host directory is mounted at the
   narrowest path the container uses, read-only where the container only
   reads.
3. **Root does not write where others can.** A process running as root
   does not create, chown or write files in a directory a less
   privileged user can write, unless it refuses to follow symlinks. A
   miss is `changes-requested` (`security`), and a blocker when the diff
   shows a writer outside the operator who can use it.
4. **Keyrings go only where they are used.** A keyring is mounted only
   into the containers that use it.

Checks 2 and 4 apply least-privilege.md, which grades them.
