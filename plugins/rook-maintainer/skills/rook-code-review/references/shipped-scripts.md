# Scripts shipped for users to run

Apply these checks to every `*.sh` and `*.py` file the diff adds or
changes under `deploy/examples/`; reading the file is the review, never
running it. These are programs, not documentation: they run with an
administrator's credentials, and some — the external-cluster scripts —
run in one administrative domain while their output is consumed in
another. security.md's classes apply to them as to the operator, its
secret-leak check to every output mode, verbose, debug and dry-run
included. These are the checks a script adds:

1. **Shell output is quoted.** Output the documentation tells the user to
   `eval`, `source` or paste into a shell is quoted with the language's
   own quoting function (`shlex.quote`, `printf %q`), value by value.
2. **Structured output is encoded.** Values written into YAML or JSON,
   through heredocs or string formatting, go through an encoder
   (`json.dumps`, a YAML emitter), never interpolation.
3. **Subprocesses inherit the connection.** Every subprocess the script
   starts receives the same connection arguments as the script itself —
   config file, keyring, user — so it talks to the same cluster as the
   same entity.
4. **Booleans parse as booleans.** An option that reads as a boolean is
   parsed as one: a string option makes `false` truthy.
5. **Crossing domains is untrusted both ways.** When the script's output
   crosses to another administrative domain, everything that crosses is
   untrusted, in both directions: what the script reads from the other
   side, and what its output feeds there.

An unquoted or unencoded value in output a user is told to run or
apply is a blocker (`security`). The other checks are
`changes-requested` (`bug`, or `security` where the miss reaches a
credential or a privileged command).
