package main

import (
	"bytes"
	"strings"
	"testing"
)

func eligible(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out)
	return code, out.String()
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		args  []string
		want  string
	}{
		{"eligible from arguments", "", []string{".github/dependabot.yml"}, "eligible\n"},
		{"eligible from stdin", ".github/dependabot.yml\nDocumentation/a.md\n", []string{"--stdin"}, "eligible\n"},
		{"blocking paths follow the verdict", "Documentation/a.md\npkg/x.go\nMakefile\n", []string{"--stdin"},
			"ineligible\npkg/x.go\nMakefile\n"},
		{"blank lines and surrounding space are ignored", "\n  README.md  \n\n", []string{"--stdin"}, "eligible\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, got := eligible(t, tc.stdin, tc.args...)
			if code != 0 {
				t.Fatalf("exit = %d, want 0", code)
			}
			if got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFailures(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		args  []string
		code  int
	}{
		// What a failed `git diff` upstream of the pipe leaves behind.
		{"empty stdin is not eligible", "", []string{"--stdin"}, 1},
		{"whitespace-only stdin is not eligible", "\n \n", []string{"--stdin"}, 1},
		{"no paths at all", "", nil, 2},
		{"stdin and arguments together", "README.md\n", []string{"--stdin", "README.md"}, 2},
		{"a flag after a path", "", []string{"README.md", "--stdin"}, 2},
		{"unknown flag", "", []string{"--json"}, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, got := eligible(t, tc.stdin, tc.args...)
			if code != tc.code {
				t.Errorf("exit = %d, want %d", code, tc.code)
			}
			if got != "" {
				t.Errorf("output = %q, want none on failure", got)
			}
		})
	}
}
