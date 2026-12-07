# Trace-level logging of secrets

Run this whenever a secret-tainted value reaches a trace-level log line,
or the diff changes how the log level is gated or parsed. security.md's
secret-leak check flags every print of a secret-tainted value; trace is
its one exception.

Trace is rook's insecure level: `ROOK_LOG_LEVEL=TRACE_INSECURE` exists to
enable it (`pkg/util/logging.go`). A secret-tainted value may be logged
at trace and at no other level. Each such line:

1. **Is gated by the logger's own level** (`Tracef`,
   `LevelAt(capnslog.TRACE)`), never by a second condition. A helper
   installed at debug level that prints at trace is one edit away from a
   leak.
2. **Has a guard that covers every spelling.** Where a guard compares a
   user-supplied level string, it covers every spelling the logging
   library parses as that level, not one literal: capnslog's
   `ParseLevel` reads `TRACE`, `T` and `5` as trace.
3. **Is pinned by a test** showing it prints at trace and at no lower
   level.

A secret-tainted value printed below trace is security.md's secret leak.
A trace line that misses 1–3 is `changes-requested` (`security`), and a
blocker when the miss lets the value print below trace.
