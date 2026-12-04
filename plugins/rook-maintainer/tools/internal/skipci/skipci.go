// Package skipci decides whether a rook/rook pull request may carry the
// skip-ci label: true only when every path it changes is one the label's
// gated suites cannot exercise.
//
// The gated suites are the rook/rook workflows whose jobs all test
// `!contains(github.event.pull_request.labels.*.name, 'skip-ci')`: build.yml,
// codegen.yml, unit-test.yml, integration-tests.yaml with the reusable
// canary-integration-test.yml it calls, and multus.yaml. Every rule below was
// read against those workflows, the Makefile targets and scripts they run, at
// rook master e62638171ec4 (2026-12-03). The skill's run-cancel filter names the
// same workflows by display name (skills/rook-conventions/references/
// pull-requests.md, "The skip-ci label"), so a workflow rook gates later
// belongs in both.
//
// The table is an allowlist. A path no rule names is ineligible, so a path
// rook adds later costs a CI run until it is confirmed and listed, never a
// merge the suites did not see.
package skipci

import (
	"path"
	"strings"
)

// A rule matches one path by exactly one of its fields.
type rule struct {
	exact string // the whole repo-relative path
	dir   string // a directory prefix, ending in "/"
	base  string // a file name at any depth
	ext   string // a file extension at any depth, with its dot
}

func (r rule) matches(p string) bool {
	switch {
	case r.exact != "":
		return p == r.exact
	case r.dir != "":
		return strings.HasPrefix(p, r.dir)
	case r.base != "":
		return path.Base(p) == r.base
	default:
		return path.Ext(p) == r.ext
	}
}

// matchesFold is matches under ASCII case folding. The gated macos-build job
// checks out onto a case-insensitive filesystem, where a name differing from a
// denied one only in case is opened as that file.
func (r rule) matchesFold(p string) bool {
	return rule{
		exact: strings.ToLower(r.exact),
		dir:   strings.ToLower(r.dir),
		base:  strings.ToLower(r.base),
		ext:   strings.ToLower(r.ext),
	}.matches(strings.ToLower(p))
}

// denied wins over allowed: each names something a gated job reads even
// where it sits under an allowed directory.
var denied = []rule{
	// Any Go file joins the root module, which the gated build's
	// `go mod tidy` and `golangci-lint fmt` load wherever it sits.
	{ext: ".go"},
	// A module file anywhere moves the root module's boundary.
	{base: "go.mod"},
	{base: "go.sum"},
	{base: "go.work"},
	{base: "go.work.sum"},
	// validate_modified_files.sh fails the gated build and codegen jobs on
	// any `git status --porcelain` output, and these decide what git reports.
	{base: ".gitignore"},
	{base: ".gitattributes"},
	// Make reads whichever makefile a gated target includes.
	{base: "Makefile"},
	{ext: ".mk"},
	// build.yml's `make crds` regenerates this from the API types and the
	// templates below, then fails on drift.
	{exact: "Documentation/CRDs/specification.md"},
	{dir: "Documentation/gen-crd-api-reference-docs/"},
}

var allowed = []rule{
	// Dependabot reads its config from the default branch; no workflow,
	// script, or Makefile target does.
	{exact: ".github/dependabot.yml"},
	// Repository metadata GitHub reads, never a build.
	{exact: "CODE-OWNERS"},
	{exact: ".github/ISSUE_TEMPLATE.md"},
	{dir: ".github/ISSUE_TEMPLATE/"},
	{exact: ".github/PULL_REQUEST_TEMPLATE.md"},
	{exact: "PendingReleaseNotes.md"},
	// Prose. Its generated parts are denied above; the Helm chart pages are
	// regenerated only by docs-check.yml, which the label does not gate.
	{dir: "Documentation/"},
	{dir: "design/"},
	{exact: "ADOPTERS.md"},
	{exact: "AGENTS.md"},
	{exact: "CODE_OF_CONDUCT.md"},
	{exact: "CONTRIBUTING.md"},
	{exact: "DCO"},
	{exact: "GOVERNANCE.md"},
	{exact: "INSTALL.md"},
	{exact: "LICENSE"},
	{exact: "OWNERS.md"},
	{exact: "README.md"},
	{exact: "ROADMAP.md"},
	{exact: "SECURITY.md"},
	// Configuration for tools only ungated workflows, or no workflow, run.
	{exact: "mkdocs.yml"},
	{dir: ".docs/"},
	{exact: ".mergify.yml"},
	{exact: ".commitlintrc.json"},
	{exact: ".markdownlint-cli2.cjs"},
	{exact: ".yamllint"},
	{exact: ".snyk"},
	{exact: "checkmake.ini"},
	{exact: ".github/actionlint.yaml"},
	{dir: ".vscode/"},
}

// Eligible reports whether the gated suites cannot exercise the change of p,
// a repo-relative path as `git diff --name-only` prints it. A path in any
// other form, including one git quoted for its unusual bytes, is ineligible.
func Eligible(p string) bool {
	clean := path.Clean(p)
	if clean != p || clean == "." || path.IsAbs(clean) || strings.HasPrefix(clean, "../") || clean == ".." {
		return false
	}
	for _, r := range denied {
		if r.matchesFold(clean) {
			return false
		}
	}
	for _, r := range allowed {
		if r.matches(clean) {
			return true
		}
	}
	return false
}

// Ineligible returns the paths that keep a change from carrying skip-ci, in
// input order, each once. An empty result means every path is eligible.
func Ineligible(paths []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, p := range paths {
		if seen[p] || Eligible(p) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
