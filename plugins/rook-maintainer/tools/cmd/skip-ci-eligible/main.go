// skip-ci-eligible: whether a rook/rook pull request may carry the skip-ci
// label, decided from the paths it changes rather than by judgment.
//
//	git diff --no-renames --name-only origin/master...HEAD | run.sh skip-ci-eligible --stdin
//	run.sh skip-ci-eligible PATH [PATH...]
//
// The first output line is the verdict, `eligible` or `ineligible`; an
// ineligible verdict is followed by each path that blocks it, one per line.
// Which paths are eligible, and why, is internal/skipci.
//
// Exit status is 0 for either verdict, 1 for unreadable input or an empty path
// set, 2 for a usage error. An empty set is a failure rather than a vacuous
// `eligible`, because it is what a diff command that failed upstream of the
// pipe hands over.
//
// Spec: skills/rook-conventions/references/pull-requests.md, "The skip-ci
// label". Callers: the same file, "Opening a PR" and "Updating an open PR".
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/skipci"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout))
}

func fail(format string, args ...any) int {
	_, _ = fmt.Fprintf(os.Stderr, "skip-ci-eligible: "+format+"\n", args...)
	return 1
}

func run(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("skip-ci-eligible", flag.ContinueOnError)
	fromStdin := fs.Bool("stdin", false, "read the paths from stdin, one per line, instead of from PATH arguments")
	fs.Usage = func() {
		_, _ = fmt.Fprint(os.Stderr, "usage: skip-ci-eligible PATH [PATH...]\n"+
			"       skip-ci-eligible --stdin\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	paths := fs.Args()
	// Parsing stops at the first PATH, so a flag written after one would
	// otherwise be judged as a file name.
	for _, p := range paths {
		if strings.HasPrefix(p, "-") {
			_, _ = fmt.Fprintf(os.Stderr, "skip-ci-eligible: flag %q must come before the PATH arguments\n", p)
			fs.Usage()
			return 2
		}
	}
	switch {
	case *fromStdin && len(paths) > 0:
		_, _ = fmt.Fprint(os.Stderr, "skip-ci-eligible: --stdin takes no PATH arguments\n")
		fs.Usage()
		return 2
	case !*fromStdin && len(paths) == 0:
		_, _ = fmt.Fprint(os.Stderr, "skip-ci-eligible: the following arguments are required: PATH (or --stdin)\n")
		fs.Usage()
		return 2
	}

	if *fromStdin {
		sc := bufio.NewScanner(stdin)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			if p := strings.TrimSpace(sc.Text()); p != "" {
				paths = append(paths, p)
			}
		}
		if err := sc.Err(); err != nil {
			return fail("reading paths from stdin: %v", err)
		}
		if len(paths) == 0 {
			return fail("no paths on stdin; an empty change cannot be judged")
		}
	}

	blocking := skipci.Ineligible(paths)
	verdict := "eligible"
	if len(blocking) > 0 {
		verdict = "ineligible"
	}
	if _, err := fmt.Fprintln(stdout, verdict); err != nil {
		return fail("writing verdict: %v", err)
	}
	for _, p := range blocking {
		if _, err := fmt.Fprintln(stdout, p); err != nil {
			return fail("writing paths: %v", err)
		}
	}
	return 0
}
