package kbassemble

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtanalyze"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtcommits"
)

const fixtureNow = "2026-08-01T00:00:00Z"

const repoMetaClass = "2 PRs: no area rule matches — repo meta files (deliberately unbucketed)"

func fixturePaths() Paths {
	return Paths{
		Dir:      filepath.Join("testdata", "dir"),
		Prev:     filepath.Join("testdata", "prev.json"),
		LabelMap: filepath.Join("testdata", "label-map.md"),
		Verdicts: filepath.Join("testdata", "verdicts.json"),
	}
}

func fixture(t *testing.T) Inputs {
	t.Helper()
	in, err := Load(fixturePaths())
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func options(t *testing.T) Options {
	t.Helper()
	now, err := rtanalyze.ParseISO(fixtureNow)
	if err != nil {
		t.Fatal(err)
	}
	return Options{Now: now, Top: 4}
}

func assemble(t *testing.T, in Inputs) KB {
	t.Helper()
	res, problems, err := Assemble(in, options(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("problems: %q", problems)
	}
	return res.KB
}

// The fixture walks every rule the package doc states: the three ways a commit
// author gets a login and the one that leaves it crediting no one, a drop and a
// merge, an unbucketed class moved into an area at its PRs' own recency
// weights, the spelling precedence, the activity months, the ranking and its
// cut, the labels the repo lacks, and the source strings.
func TestAssembleAppliesEveryRule(t *testing.T) {
	got := assemble(t, fixture(t))
	want := KB{
		Areas: map[string]Area{
			"object": {
				Paths:    []string{"pkg/operator/ceph/object/**"},
				Keywords: []string{"rgw", "s3"},
				Labels:   []string{"object", "ceph-rgw"},
				Maintainers: []Maintainer{
					// 1.5 weighted commits + 2 × 3.0 weighted reviews; the reviewer's
					// spelling over the noreply lowercase; active by the PR authored.
					{Login: "Alice", Tier: tierApprover, Commits: 2, Reviews: 4, Issues: 2, Score: 7.5, LastActive: "2026-05"},
					// bob and carol-gh tie on score; bob's 2×2 raw beats carol's 3.
					{Login: "bob", Tier: tierReviewer, Commits: 0, Reviews: 2, Issues: 0, Score: 3, LastActive: "2026-07"},
					// identities.txt's answer, zed's issues merged in, active by a
					// review on an unbucketed PR.
					{Login: "carol-gh", Tier: tierContributor, Commits: 3, Reviews: 0, Issues: 5, Score: 3, LastActive: "2026-07"},
				},
				RecentItems: []RecentItem{{Number: 1, Title: "object: fix the thing"}},
			},
			"csi": {
				Paths:    []string{"pkg/operator/ceph/csi/**"},
				Keywords: []string{"csi"},
				Labels:   []string{"csi"},
				Maintainers: []Maintainer{
					// rt-analyze's 1.0 plus PR #2's review at weight 1.0.
					{Login: "bob", Tier: tierReviewer, Commits: 0, Reviews: 2, Issues: 1, Score: 4, LastActive: "2026-07"},
					{Login: "carol-gh", Tier: tierContributor, Commits: 0, Reviews: 1, Issues: 0, Score: 2, LastActive: "2026-07"},
					// Named by an identity-unresolved verdict.
					{Login: "erin", Tier: tierContributor, Commits: 1, Reviews: 0, Issues: 0, Score: 1, LastActive: "2026-01"},
					// PR #3 is past a year old: weight 0.25, so 0.5. It ties Dave-GH
					// on score and wins on 2×1 raw against 1, and Dave-GH (the
					// merge-commit join's answer) is the one --top cuts.
					{Login: "Alice", Tier: tierApprover, Commits: 0, Reviews: 1, Issues: 0, Score: 0.5, LastActive: "2026-05"},
				},
				RecentItems: []RecentItem{},
			},
		},
		Roster: Roster{Approvers: []string{"Alice"}, Reviewers: []string{"bob"}},
		Source: Source{
			Git: "24mo origin/master 0123456789ab per-area log (10 counted of 12 in window, 1 bot-excluded, " +
				"1 unmatched; 1 identities with 5 commits resolved to no login)",
			Reviews: "3 merged PRs back to 2025-01-01 (by resolver verdict: 2 unbucketed PRs credited to csi; " +
				"1 identities dropped; 1 identities merged)",
			Issues: "10 issues created back to 2025-01-02 (3 unlabelled; commenters excluding the issue author " +
				"and bots, 24mo window)",
		},
		Generated: "2026-08-01",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("candidate differs\n got: %s\nwant: %s", asJSON(t, got), asJSON(t, want))
	}
}

func TestTopZeroKeepsEveryCandidate(t *testing.T) {
	opts := options(t)
	opts.Top = 0
	res, _, err := Assemble(fixture(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	ms := res.KB.Areas["csi"].Maintainers
	if len(ms) != 5 || ms[4].Login != "Dave-GH" {
		t.Errorf("csi maintainers = %s, want all five with Dave-GH last", asJSON(t, ms))
	}
	if ms[4].LastActive != "2026-02" {
		t.Errorf("Dave-GH last_active = %q, want the authored PR's month over the commit's", ms[4].LastActive)
	}
}

func TestSummaryCarriesNoLogin(t *testing.T) {
	res, _, err := Assemble(fixture(t), options(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"Alice", "bob", "carol", "erin", "Dave", "mallory", "zed"} {
		if strings.Contains(strings.ToLower(res.Summary), strings.ToLower(login)) {
			t.Errorf("summary %q names %s", res.Summary, login)
		}
	}
	want := "areas=2 maintainers=7 identities_uncredited=1 (5 commits) verdicts=6 dropped=1 merged=1 named=1 prs_recredited=2"
	if res.Summary != want {
		t.Errorf("summary = %q, want %q", res.Summary, want)
	}
}

func TestNoVerdictsLeavesTheMineAsItIs(t *testing.T) {
	in := fixture(t)
	in.Verdicts = []Verdict{}
	kb := assemble(t, in)
	var logins []string
	for _, m := range kb.Areas["object"].Maintainers {
		logins = append(logins, m.Login)
		if m.Login == "carol-gh" && m.Issues != 1 {
			t.Errorf("carol-gh issues = %d, want 1 without zed's merged in", m.Issues)
		}
	}
	if got := strings.Join(logins, ","); got != "Alice,bob,carol-gh,mallory" {
		t.Errorf("object maintainers = %s, want mallory kept", got)
	}
	if len(kb.Areas["csi"].Maintainers) != 2 {
		t.Errorf("csi maintainers = %s, want bob and Dave-GH alone, with Erin uncredited and no class moved",
			asJSON(t, kb.Areas["csi"].Maintainers))
	}
	if kb.Source.Reviews != "3 merged PRs back to 2025-01-01" {
		t.Errorf("source.reviews = %q, want generated_from alone", kb.Source.Reviews)
	}
	if !strings.Contains(kb.Source.Git, "2 identities with 6 commits resolved to no login") {
		t.Errorf("source.git = %q, want Erin and Frank counted as uncredited", kb.Source.Git)
	}
}

func TestVerdictProblems(t *testing.T) {
	tests := []struct {
		name    string
		verdict Verdict
		want    string
	}{
		{
			"unknown type",
			Verdict{Type: "identity_unknown", Item: "mallory", Verdict: verdictDrop},
			"not a flag type the refresh raises",
		},
		{
			"abbreviated bucket item",
			Verdict{Type: "bucket-ambiguity", Item: "repo meta files", Verdict: "csi"},
			"must be the flag's item verbatim",
		},
		{
			"bucket into a non-area",
			Verdict{Type: "bucket-ambiguity", Item: repoMetaClass, Verdict: "nvmeof"},
			"not a kb area",
		},
		{
			"login never mined",
			Verdict{Type: "identity-unknown", Item: "nobody", Verdict: verdictDrop},
			"no signal produced that login",
		},
		{
			"replacement not a login",
			Verdict{Type: "identity-unknown", Item: "zed", Verdict: "Carol Smith"},
			"not a GitHub login",
		},
		{
			"unresolved sha already answered",
			Verdict{Type: "identity-unresolved", Item: "dddd333", Verdict: "dave"},
			"left without a login",
		},
		{
			"unresolved replacement not a login",
			Verdict{Type: "identity-unresolved", Item: "ffff555", Verdict: "Frank F"},
			"not a GitHub login",
		},
		{
			"advisory replaced",
			Verdict{Type: "coverage-gap", Item: "csi", Verdict: "object"},
			"takes keep, drop or unresolved",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := fixture(t)
			in.Verdicts = []Verdict{tc.verdict}
			res, problems, err := Assemble(in, options(t))
			if err != nil {
				t.Fatal(err)
			}
			if res != nil {
				t.Error("returned a document alongside problems")
			}
			if len(problems) != 1 || !strings.Contains(problems[0], tc.want) {
				t.Errorf("problems = %q, want one containing %q", problems, tc.want)
			}
		})
	}
}

func TestDisagreeingVerdictsForOneFlagAreAProblem(t *testing.T) {
	in := fixture(t)
	in.Verdicts = []Verdict{
		{Type: "identity-unknown", Item: "mallory", Verdict: verdictDrop},
		{Type: "identity-unknown", Item: "Mallory", Verdict: verdictKeep},
	}
	_, problems, err := Assemble(in, options(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "another verdict for the same flag") {
		t.Errorf("problems = %q", problems)
	}
}

func TestAMergeOntoADroppedOrMergedLoginIsAProblem(t *testing.T) {
	for name, second := range map[string]Verdict{
		"dropped": {Type: "identity-unknown", Item: "carol-gh", Verdict: verdictDrop},
		"merged":  {Type: "identity-unknown", Item: "carol-gh", Verdict: "bob"},
	} {
		t.Run(name, func(t *testing.T) {
			in := fixture(t)
			in.Verdicts = []Verdict{{Type: "identity-unknown", Item: "zed", Verdict: "carol-gh"}, second}
			_, problems, err := Assemble(in, options(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(problems) != 1 || !strings.Contains(problems[0], "itself dropped or merged") {
				t.Errorf("problems = %q", problems)
			}
		})
	}
}

func TestDropOnAnUnbucketedClassChangesNothing(t *testing.T) {
	in := fixture(t)
	in.Verdicts = []Verdict{{Type: "bucket-ambiguity", Item: repoMetaClass, Verdict: verdictDrop}}
	if got := len(assemble(t, in).Areas["csi"].Maintainers); got != 2 {
		t.Errorf("csi maintainers = %d, want rt-analyze's and the commits' 2 with no class moved", got)
	}
}

// Moving a class rt-analyze already counted toward every area it matches into
// one would double-count it there, and dropping it would mean subtracting what
// rt-analyze added; the assembler can do neither.
func TestAnAreaOrDropVerdictOnAnOvermatchClassIsAProblem(t *testing.T) {
	in := fixture(t)
	var files []string
	for _, p := range []string{
		"pkg/operator/ceph/object/a.go", "pkg/operator/ceph/csi/a.go", "pkg/operator/ceph/file/a.go",
		"pkg/operator/ceph/nfs/a.go", "deploy/charts/rook-ceph/a.yaml", "Documentation/a.md",
	} {
		files = append(files, `{"path":"`+p+`"}`)
	}
	var pr rtanalyze.PR
	if err := json.Unmarshal([]byte(`{"number":9,"mergedAt":"2026-07-01T00:00:00Z","files":{"nodes":[`+
		strings.Join(files, ",")+`]},"reviews":{"nodes":[]}}`), &pr); err != nil {
		t.Fatal(err)
	}
	in.PRs = append(in.PRs, &pr)
	var item string
	for _, g := range rtanalyze.BucketGroups(in.PRs) {
		if !g.Unbucketed {
			item = g.Item
		}
	}
	if item == "" {
		t.Fatal("the fixture PR raised no overmatch class")
	}
	for _, verdict := range []string{"csi", verdictDrop} {
		in.Verdicts = []Verdict{{Type: "bucket-ambiguity", Item: item, Verdict: verdict}}
		_, problems, err := Assemble(in, options(t))
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != 1 || !strings.Contains(problems[0], "every area it matches") {
			t.Errorf("%s: problems = %q", verdict, problems)
		}
	}
	in.Verdicts = []Verdict{{Type: "bucket-ambiguity", Item: item, Verdict: verdictKeep}}
	if _, problems, err := Assemble(in, options(t)); err != nil || len(problems) > 0 {
		t.Errorf("keep: err = %v, problems = %q; want neither", err, problems)
	}
}

func TestProblemsAreSanitized(t *testing.T) {
	in := fixture(t)
	in.Verdicts = []Verdict{{Type: "identity-unknown", Item: "evil\u202eevil", Verdict: verdictDrop}}
	_, problems, err := Assemble(in, options(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || strings.ContainsRune(problems[0], '\u202e') {
		t.Errorf("problems = %q, want the bidi override stripped", problems)
	}
}

func TestInputsTheAssemblyCannotBeBuiltFrom(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Inputs)
		want   string
	}{
		{"area rt-analyze lacks", func(in *Inputs) {
			in.Prev.Areas["helm"] = in.Prev.Areas["csi"]
		}, "rt-analyze did not emit: helm"},
		{"area the previous kb lacks", func(in *Inputs) {
			delete(in.Prev.Areas, "csi")
		}, "no paths or keywords for: csi"},
		{"label-map area outside the kb", func(in *Inputs) {
			in.LabelAreas["docs"] = []string{"docs"}
		}, "label-map.md names area(s) the kb does not have: docs"},
		{"no roster", func(in *Inputs) {
			in.Analysis.Roster = nil
		}, "re-run it with --code-owners"},
		{"answer from another refresh", func(in *Inputs) {
			in.Answers = append(in.Answers, Answer{SHA: "abcdef0", Login: "someone"})
		}, "no identity in rt_commits.json carries"},
		{"previous kb with no areas", func(in *Inputs) {
			in.Prev.Areas = nil
		}, "the previous kb has no areas"},
		{"rt-commits area outside the kb", func(in *Inputs) {
			in.Commits.Areas["helm"] = rtcommits.Area{}
		}, "rt_commits.json names area(s) the kb does not have: helm"},
		{"rt-issues area outside the kb", func(in *Inputs) {
			in.Issues.Data.Areas["helm"] = map[string]int{"bob": 1}
		}, "rt_issues_final.json names area(s) the kb does not have: helm"},
		{"no generated_from", func(in *Inputs) {
			in.Analysis.Data.GeneratedFrom = ""
		}, "no data.generated_from"},
		{"two identities under one sample_sha", func(in *Inputs) {
			in.Commits.Identities = append(in.Commits.Identities, in.Commits.Identities[0])
		}, `sample_sha "ffff555" on two identities, or one that is not a sha`},
		{"sample_sha that is not a sha", func(in *Inputs) {
			in.Commits.Identities[0].SampleSHA = "--output=x"
		}, `sample_sha "--output=x" on two identities, or one that is not a sha`},
		{"author row naming no identity", func(in *Inputs) {
			area := in.Commits.Areas["object"]
			area.Authors = append(area.Authors, rtcommits.Author{Name: "Ghost", SampleSHA: "0000000", Commits: 1})
			in.Commits.Areas["object"] = area
		}, `sample_sha "0000000", which no identity carries`},
		{"author row from an rt-commits without sample_sha", func(in *Inputs) {
			area := in.Commits.Areas["csi"]
			area.Authors[0].SampleSHA = ""
			in.Commits.Areas["csi"] = area
		}, "has to be re-run"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := fixture(t)
			tc.mutate(&in)
			_, _, err := Assemble(in, options(t))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

// rt-commits --log reads a captured dump and records no ref or head, which
// source.git has to say rather than print an empty revision.
func TestSourceGitNamesACapturedLog(t *testing.T) {
	in := fixture(t)
	in.Commits.Provenance.Ref, in.Commits.Provenance.Head = "", ""
	got := assemble(t, in).Source.Git
	if want := "24mo captured log per-area log (10 counted of 12 in window,"; !strings.HasPrefix(got, want) {
		t.Errorf("source.git = %q, want it to open %q", got, want)
	}
}

func TestLoadRefusesMissingOrMalformedInputs(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, p *Paths)
		want  string
	}{
		{"stage 2 never ran", func(t *testing.T, p *Paths) {
			p.Dir = copyDir(t, p.Dir)
			if err := os.Remove(filepath.Join(p.Dir, MergeJoinFile)); err != nil {
				t.Fatal(err)
			}
		}, MergeJoinFile},
		{"malformed answer", func(t *testing.T, p *Paths) {
			p.Dir = copyDir(t, p.Dir)
			write(t, filepath.Join(p.Dir, IdentitiesFile), "cccc222\n")
		}, IdentitiesFile + ":1"},
		{"null verdicts", func(t *testing.T, p *Paths) {
			p.Verdicts = filepath.Join(t.TempDir(), "verdicts.json")
			write(t, p.Verdicts, "null\n")
		}, "[] when stage 3 had nothing to resolve"},
		{"no live labels", func(t *testing.T, p *Paths) {
			p.Dir = copyDir(t, p.Dir)
			write(t, filepath.Join(p.Dir, LabelsFile), "[]\n")
		}, "lists no labels"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := fixturePaths()
			tc.setup(t, &p)
			if _, err := Load(p); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

// An empty answer file is what stage 2 leaves when every identity already had
// a login, and it is not an error.
func TestLoadAcceptsEmptyAnswerFiles(t *testing.T) {
	p := fixturePaths()
	p.Dir = copyDir(t, p.Dir)
	write(t, filepath.Join(p.Dir, MergeJoinFile), "")
	in, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Answers) != 3 {
		t.Errorf("answers = %d, want identities.txt's 3", len(in.Answers))
	}
}

func TestGeneratedIsTheDayOfNowInUTC(t *testing.T) {
	opts := options(t)
	opts.Now = time.Date(2026, 8, 1, 23, 30, 0, 0, time.FixedZone("west", -3*3600))
	res, _, err := Assemble(fixture(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.KB.Generated != "2026-08-02" {
		t.Errorf("generated = %q, want the UTC day", res.KB.Generated)
	}
}

func copyDir(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dst, e.Name()), string(data))
	}
	return dst
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A git author name is contributor-authored and sanitized after rt-commits
// grouped its identities, so two identities can print the same one. The join is
// on sample_sha, so a collision neither stops the refresh nor moves a commit.
func TestIdentitiesSharingADisplayNameStayApart(t *testing.T) {
	in := fixture(t)
	for i := range in.Commits.Identities {
		in.Commits.Identities[i].Name = "Same Name"
	}
	for name, area := range in.Commits.Areas {
		for i := range area.Authors {
			area.Authors[i].Name = "Same Name"
		}
		in.Commits.Areas[name] = area
	}
	if got, want := asJSON(t, assemble(t, in)), asJSON(t, assemble(t, fixture(t))); got != want {
		t.Errorf("a shared display name changed the candidate\n got: %s\nwant: %s", got, want)
	}
}

func TestUnresolvedListsWhatNeitherPassResolved(t *testing.T) {
	in := fixture(t)
	flags, err := Unresolved(in.Commits, in.Answers)
	if err != nil {
		t.Fatal(err)
	}
	var items []string
	for _, f := range flags {
		if f.Type != "identity-unresolved" {
			t.Errorf("flag type = %q", f.Type)
		}
		items = append(items, f.Item)
	}
	if got := strings.Join(items, ","); got != "ffff555,eeee444" {
		t.Errorf("unresolved = %s, want Frank's and Erin's shas in rt-commits' order", got)
	}
	brief := UnresolvedBrief(flags)
	for _, name := range []string{"Frank", "Erin", "example.com"} {
		if strings.Contains(brief, name) {
			t.Errorf("the brief carries %q:\n%s", name, brief)
		}
	}
	if !strings.Contains(brief, "<<<UNTRUSTED-") || !strings.Contains(brief, "5 commit(s) in the window, the newest in 2026-04") {
		t.Errorf("the brief is not the fenced flag list:\n%s", brief)
	}
}

// Unresolved's set is the one plan accepts identity-unresolved verdicts for, so
// a verdict for each flag it lists applies.
func TestEveryUnresolvedFlagTakesAVerdict(t *testing.T) {
	in := fixture(t)
	flags, err := Unresolved(in.Commits, in.Answers)
	if err != nil {
		t.Fatal(err)
	}
	in.Verdicts = nil
	for _, f := range flags {
		in.Verdicts = append(in.Verdicts, Verdict{Type: f.Type, Item: f.Item, Verdict: "someone"})
	}
	if _, problems, err := Assemble(in, options(t)); err != nil || len(problems) > 0 {
		t.Errorf("err = %v, problems = %q", err, problems)
	}
}
