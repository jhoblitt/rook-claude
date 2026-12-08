// Package kbassemble is stage 4 of the rook-triage kb refresh
// (skills/rook-triage/references/kb-refresh.md): it merges the mined signals,
// stage 2's identity answers and stage 3's verdicts into the candidate kb.json
// that validate-kb then gates. It is a pure function of those documents, and
// this comment is where its rules are stated; kb-refresh.md points here.
//
// # Areas
//
// The area set is the previous kb's, and it must equal the one rt-analyze
// emitted: an area either lacks is a taxonomy change, whose paths and keywords
// have to be written by hand before a refresh can carry it. An area
// rt-commits, rt-issues or label-map.md names outside that set is refused for
// the same reason. Each area's paths and keywords are the previous kb's; its
// labels are the "Issue label" cells of label-map.md's rows naming it, in table
// order, less any label the live list lacks (validate-actions reports that one
// as drift, a plugin PR against the map); its recent_items are rt-analyze's.
//
// # Identities
//
// rt-commits' author rows and identities join on sample_sha, never on the
// sanitized display name, which two identities can share. A commit author's
// login is the one rt-commits read off a noreply address, else its identity's
// stage-2 answer (identities.txt, then merge_join.txt, keyed by sample_sha,
// where "null" is no answer), else an identity-unresolved verdict's. An author
// none of those name credits no one; Unresolved lists those identities, which
// is how they reach stage 3. Logins compare case-insensitively, and the
// spelling kept is GitHub's own where any signal carries it — a reviewer, a
// merged PR's author, a stage-2 answer, an issue commenter — before a
// verdict's, before the lowercase a noreply address yields.
//
// # Verdicts
//
// The verdict object, its words and the types stage 3 gives its leftovers are
// kb-refresh.md stage 3's. Here is how each type is matched and what each
// verdict does:
//
//   - identity-unknown, item a login some signal produced: drop removes it from
//     every area, a login merges its credit into that login, and keep and
//     unresolved change nothing.
//   - identity-unresolved, item a sample_sha Unresolved lists: a login credits
//     that identity's commits to it; keep, drop and unresolved leave it
//     crediting no one.
//   - bucket-ambiguity, item a class rtanalyze.BucketGroups names: an area
//     credits the reviews on the class's PRs to that area under rt-analyze's
//     own rules — rtanalyze.ReviewEvents, weighted by rtanalyze.RecencyWeight
//     at Options.Now — and keep and unresolved change nothing. On an
//     unbucketed class drop changes nothing either, its PRs counting nowhere
//     already. A class that is not unbucketed takes neither an area nor drop:
//     rt-analyze has already counted it toward every area it matches, and the
//     assembler cannot subtract.
//   - truncation, spec-boundary and coverage-gap: keep, drop or unresolved,
//     none of which changes a number. These ask what a rewrite of the mine
//     cannot answer, so their items are not checked.
//
// A type the refresh does not raise, an identity or bucket-ambiguity verdict
// naming no flag the mine could have raised, a verdict the flag's type cannot
// take, a merge onto a login another verdict drops or merges, and two verdicts
// disagreeing about one flag are problems: Assemble returns every one of them
// and no document, and they go back to the resolver.
//
// # Maintainers
//
// An area's candidates are the logins with commit or review credit in it once
// the identities and verdicts above are applied; issue participation alone
// does not make one. Review credit is what rt-analyze kept per area (its
// --top), so a login past that cut enters on its commits. Each carries:
//
//   - tier: approver or reviewer by rt-analyze's roster, else contributor;
//   - commits and reviews: raw counts — rt-commits' commits, and rt-analyze's
//     review events plus those a bucket-ambiguity verdict moved in;
//   - issues: rt-issues' distinct issues for the area;
//   - score: weighted commits + 2 × weighted reviews, to one decimal, the
//     recency-decayed score references/routing.md's Selection ranks by;
//   - last_active: the newest of its last commit month in the area, the month
//     of the last merged PR it authored and of the last merged PR it reviewed,
//     the latter two repo-wide — a maintainer who only reviews is active.
//
// They rank by score, then raw commits + 2 × reviews, then lowercased login, and
// the top Options.Top are kept.
//
// # The rest
//
// roster is rt-analyze's, verbatim; a document without one (rt-analyze
// --roster) is refused, since the tier split has nowhere else to come from, so
// a refresh runs rt-analyze with --code-owners.
// source.git is built from rt-commits' provenance, source.reviews is
// rt-analyze's generated_from followed by a parenthetical counting what the
// verdicts changed, and source.issues is built from rt-issues' provenance.
// generated is Options.Now's day.
package kbassemble

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/links"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/mentions"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtanalyze"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtcommits"
)

// The verdict words; anything else in a verdict is a replacement value.
const (
	verdictKeep       = "keep"
	verdictDrop       = "drop"
	verdictUnresolved = "unresolved"
)

// Tiers a maintainer can hold.
const (
	tierApprover    = "approver"
	tierReviewer    = "reviewer"
	tierContributor = "contributor"
)

// Inputs is every document an assembly reads, decoded.
type Inputs struct {
	Prev     Prev
	Commits  rtcommits.Doc
	Analysis Analysis
	Issues   Participation
	// Answers is stage 2's identity answers in precedence order: identities.txt,
	// then merge_join.txt.
	Answers []Answer
	PRs     []*rtanalyze.PR
	// LabelOrder is label-map.md's labels in table order (actions.ParseLabelMap)
	// and LabelAreas the areas each one maps to (actions.ParseLabelAreas).
	LabelOrder []string
	LabelAreas map[string][]string
	// Live is the repo's label list (actions.ParseLabels).
	Live     []string
	Verdicts []Verdict
}

// Prev is the part of the previous kb.json carried forward.
type Prev struct {
	Areas map[string]struct {
		Paths    []string `json:"paths"`
		Keywords []string `json:"keywords"`
	} `json:"areas"`
}

// Analysis is rt-analyze's document, bound to the fields the assembly uses:
// never flags, which stage 3 already saw through the fenced brief.
type Analysis struct {
	Data struct {
		GeneratedFrom     string            `json:"generated_from"`
		AuthorsLastMerged map[string]string `json:"authors_last_merged"`
		Areas             map[string]struct {
			Reviewers []struct {
				Login           string  `json:"login"`
				WeightedReviews float64 `json:"weighted_reviews"`
				Raw             int     `json:"raw"`
			} `json:"reviewers"`
			RecentItems []RecentItem `json:"recent_items"`
		} `json:"areas"`
	} `json:"data"`
	Roster *Roster `json:"roster"`
}

// Participation is rt-issues' document, bound the same way.
type Participation struct {
	Data struct {
		Areas      map[string]map[string]int `json:"areas"`
		Provenance struct {
			Issues          int    `json:"issues"`
			OldestCreatedAt string `json:"oldest_createdat"`
			Unlabelled      int    `json:"unlabelled"`
			WindowMonths    int    `json:"window_months"`
		} `json:"provenance"`
	} `json:"data"`
}

// Answer is one stage-2 line: an identity's sample_sha and the login GitHub
// gave for it, "null" when it gave none.
type Answer struct {
	SHA   string
	Login string
}

// Verdict is one stage-3 resolution. Note is the resolver's evidence and is not
// read.
type Verdict struct {
	Type    string `json:"type"`
	Item    string `json:"item"`
	Verdict string `json:"verdict"`
	Note    string `json:"note"`
}

// Options are the run's own parameters, as opposed to the documents it reads.
type Options struct {
	// Now dates the document and weights any review a verdict moves; pin it to
	// the miners' own.
	Now time.Time
	// Top caps each area's maintainers; zero keeps every candidate.
	Top int
}

// KB is the candidate document, in kb-refresh.md's schema.
type KB struct {
	Areas     map[string]Area `json:"areas"`
	Roster    Roster          `json:"roster"`
	Source    Source          `json:"source"`
	Generated string          `json:"generated"`
}

// Area is one entry of the candidate's areas map.
type Area struct {
	Paths       []string     `json:"paths"`
	Keywords    []string     `json:"keywords"`
	Labels      []string     `json:"labels"`
	Maintainers []Maintainer `json:"maintainers"`
	RecentItems []RecentItem `json:"recent_items"`
}

// Maintainer is one ranked candidate of an area; the package doc says what
// fills each field.
type Maintainer struct {
	Login      string  `json:"login"`
	Tier       string  `json:"tier"`
	Commits    int     `json:"commits"`
	Reviews    int     `json:"reviews"`
	Issues     int     `json:"issues"`
	Score      float64 `json:"score"`
	LastActive string  `json:"last_active"`
}

// RecentItem is a merged PR rt-analyze listed for an area; its title is
// contributor-authored and passes through as rt-analyze sanitized it.
type RecentItem struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// Roster is CODE-OWNERS' two tiers as rt-analyze emitted them.
type Roster struct {
	Approvers []string `json:"approvers"`
	Reviewers []string `json:"reviewers"`
}

// Source is the per-signal provenance strings.
type Source struct {
	Git     string `json:"git"`
	Reviews string `json:"reviews"`
	Issues  string `json:"issues"`
}

// Result is the candidate and the run's one-line summary, which carries counts
// and no login.
type Result struct {
	KB      KB
	Summary string
}

// Assemble builds the candidate kb. A non-nil error is an input the assembly
// cannot be built from; problems are verdicts it cannot apply, and with any of
// them there is no document.
func Assemble(in Inputs, opts Options) (*Result, []string, error) {
	names, err := areaSet(in)
	if err != nil {
		return nil, nil, err
	}
	if in.Analysis.Roster == nil {
		return nil, nil, errors.New("rt_final.json has no roster: rt-analyze ran with --roster, " +
			"which carries no tiers; re-run it with --code-owners")
	}
	if in.Analysis.Data.GeneratedFrom == "" {
		return nil, nil, errors.New("rt_final.json has no data.generated_from")
	}
	people, err := identities(in.Commits)
	if err != nil {
		return nil, nil, err
	}
	answers, err := answerMap(in.Answers, people)
	if err != nil {
		return nil, nil, err
	}

	a := &assembly{in: in, opts: opts, names: names, people: people, answers: answers}
	if problems := a.plan(); len(problems) > 0 {
		return nil, problems, nil
	}
	kb, err := a.build()
	if err != nil {
		return nil, nil, err
	}
	return &Result{KB: kb, Summary: a.summary(kb)}, nil, nil
}

// areaSet is the previous kb's areas, checked against every other document
// that names one.
func areaSet(in Inputs) (map[string]bool, error) {
	if len(in.Prev.Areas) == 0 {
		return nil, errors.New("the previous kb has no areas")
	}
	names := map[string]bool{}
	for name := range in.Prev.Areas {
		names[name] = true
	}
	mined := map[string]bool{}
	for name := range in.Analysis.Data.Areas {
		mined[name] = true
	}
	if missing := outside(mined, names); len(missing) > 0 {
		return nil, fmt.Errorf("rt-analyze emitted area(s) the previous kb has no paths or keywords for: %s; "+
			"add them to --prev by hand", strings.Join(missing, ", "))
	}
	if missing := outside(names, mined); len(missing) > 0 {
		return nil, fmt.Errorf("the previous kb has area(s) rt-analyze did not emit: %s",
			strings.Join(missing, ", "))
	}
	checks := []struct {
		what  string
		areas map[string]bool
	}{
		{"rt_commits.json", keySet(in.Commits.Areas)},
		{"rt_issues_final.json", keySet(in.Issues.Data.Areas)},
		{"label-map.md", labelMapAreas(in.LabelAreas)},
	}
	for _, c := range checks {
		if extra := outside(c.areas, names); len(extra) > 0 {
			return nil, fmt.Errorf("%s names area(s) the kb does not have: %s", c.what, strings.Join(extra, ", "))
		}
	}
	return names, nil
}

func labelMapAreas(byLabel map[string][]string) map[string]bool {
	out := map[string]bool{}
	for _, areas := range byLabel {
		for _, a := range areas {
			out[a] = true
		}
	}
	return out
}

// outside is the sorted, sanitized members of a that b lacks.
func outside(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, links.Sanitize(k))
		}
	}
	slices.Sort(out)
	return out
}

func keySet[V any](m map[string]V) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

// identities indexes rt-commits' identities by sample_sha, the key an area's
// author row carries. Each identity's newest commit is its own, so a repeat
// means the document was not written by rt-commits. Errors here quote the
// sample_sha field and never a name: a git author name is contributor-authored,
// and this error reaches the orchestrator unfenced.
func identities(doc rtcommits.Doc) (map[string]rtcommits.Identity, error) {
	out := make(map[string]rtcommits.Identity, len(doc.Identities))
	for _, id := range doc.Identities {
		if _, dup := out[id.SampleSHA]; dup || !shaShape.MatchString(id.SampleSHA) {
			return nil, fmt.Errorf("rt_commits.json carries sample_sha %q on two identities, or one that is not a sha",
				links.Sanitize(id.SampleSHA))
		}
		out[id.SampleSHA] = id
	}
	return out, nil
}

// unresolved is the identities with no login from rt-commits and no non-null
// stage-2 answer, in rt-commits' order: the set an identity-unresolved verdict
// may name.
func unresolved(doc rtcommits.Doc, answers map[string]string) []rtcommits.Identity {
	var out []rtcommits.Identity
	for _, id := range doc.Identities {
		if id.Login == nil && answers[id.SampleSHA] == "" {
			out = append(out, id)
		}
	}
	return out
}

// Unresolved is the identities neither rt-commits nor stage 2 resolved, as
// identity-unresolved flags for stage 3's brief: the item is the sample_sha, and
// the evidence carries counts only, never a name or an address.
func Unresolved(doc rtcommits.Doc, answers []Answer) ([]rtanalyze.Flag, error) {
	people, err := identities(doc)
	if err != nil {
		return nil, err
	}
	known, err := answerMap(answers, people)
	if err != nil {
		return nil, err
	}
	var flags []rtanalyze.Flag
	for _, id := range unresolved(doc, known) {
		flags = append(flags, rtanalyze.Flag{
			Type:     "identity-unresolved",
			Item:     id.SampleSHA,
			Evidence: fmt.Sprintf("%d commit(s) in the window, the newest in %s", id.Commits, id.LastActive),
			Question: "Which GitHub login authored this commit? git show on the sha names the author.",
		})
	}
	return flags, nil
}

// UnresolvedBrief renders Unresolved's flags fenced, like the miners' briefs.
func UnresolvedBrief(flags []rtanalyze.Flag) string {
	return rtanalyze.FlagBriefFor(flags, "rt_commits.json and stage 2's answers — commit shas and counts")
}

// answerMap is stage 2's first non-null answer per sample_sha. A sha no
// identity carries means the answer files belong to another refresh.
func answerMap(answers []Answer, people map[string]rtcommits.Identity) (map[string]string, error) {
	known := map[string]bool{}
	for _, id := range people {
		known[id.SampleSHA] = true
	}
	out := map[string]string{}
	for _, ans := range answers {
		if !known[ans.SHA] {
			return nil, fmt.Errorf("a stage-2 answer names sample_sha %s, which no identity in rt_commits.json carries",
				links.Sanitize(ans.SHA))
		}
		if _, done := out[ans.SHA]; done || ans.Login == "null" {
			continue
		}
		out[ans.SHA] = ans.Login
	}
	return out, nil
}

type assembly struct {
	in      Inputs
	opts    Options
	names   map[string]bool
	people  map[string]rtcommits.Identity
	answers map[string]string

	// From the verdicts, keyed by lowercased login or by sample_sha.
	drops   map[string]bool
	merges  map[string]string
	named   map[string]string
	recount map[string][]rtanalyze.BucketGroup

	canon      map[string]string
	uncredited struct{ identities, commits int }
}

type verdictKey struct{ kind, item string }

// keyOf is the flag a verdict answers: logins compare case-insensitively.
func keyOf(v Verdict) verdictKey {
	if v.Type == "identity-unknown" {
		return verdictKey{v.Type, strings.ToLower(v.Item)}
	}
	return verdictKey{v.Type, v.Item}
}

// plan reads the verdicts into the maps build applies, collecting every
// problem rather than stopping at the first.
func (a *assembly) plan() []string {
	a.drops, a.merges, a.named = map[string]bool{}, map[string]string{}, map[string]string{}
	a.recount = map[string][]rtanalyze.BucketGroup{}

	groups := map[string]rtanalyze.BucketGroup{}
	for _, g := range rtanalyze.BucketGroups(a.in.PRs) {
		groups[g.Item] = g
	}
	mined := a.minedLogins()
	leftover := map[string]bool{}
	for _, id := range unresolved(a.in.Commits, a.answers) {
		leftover[id.SampleSHA] = true
	}

	var problems []string
	bad := func(v Verdict, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s %q → %q: ", links.Sanitize(v.Type),
			links.Sanitize(v.Item), links.Sanitize(v.Verdict))+fmt.Sprintf(format, args...))
	}
	seen := map[verdictKey]string{}
	for _, v := range a.in.Verdicts {
		key := keyOf(v)
		if prior, ok := seen[key]; ok {
			if prior != v.Verdict {
				bad(v, "another verdict for the same flag says %q", links.Sanitize(prior))
			}
			continue
		}
		seen[key] = v.Verdict
		word := v.Verdict == verdictKeep || v.Verdict == verdictDrop || v.Verdict == verdictUnresolved

		switch v.Type {
		case "identity-unknown":
			item := strings.ToLower(v.Item)
			switch {
			case !mined[item]:
				bad(v, "no signal produced that login")
			case v.Verdict == verdictDrop:
				a.drops[item] = true
			case word:
			case !mentions.ValidLogin(v.Verdict):
				bad(v, "the replacement is not a GitHub login")
			case !strings.EqualFold(v.Verdict, item):
				a.merges[item] = v.Verdict
			}
		case "identity-unresolved":
			switch {
			case !leftover[v.Item]:
				bad(v, "not the sample_sha of an identity rt-commits and stage 2 left without a login")
			case word:
			case !mentions.ValidLogin(v.Verdict):
				bad(v, "the replacement is not a GitHub login")
			default:
				a.named[v.Item] = v.Verdict
			}
		case "bucket-ambiguity":
			g, ok := groups[v.Item]
			switch {
			case !ok:
				bad(v, "no bucket-ambiguity class has that item; it must be the flag's item verbatim")
			case v.Verdict == verdictKeep || v.Verdict == verdictUnresolved:
			case !g.Unbucketed:
				bad(v, "rt-analyze already counts the class toward every area it matches, which the assembler cannot undo")
			case v.Verdict == verdictDrop:
			case !a.names[v.Verdict]:
				bad(v, "the replacement is not a kb area")
			default:
				a.recount[v.Verdict] = append(a.recount[v.Verdict], g)
			}
		case "truncation", "spec-boundary", "coverage-gap":
			if !word {
				bad(v, "this flag type takes keep, drop or unresolved; nothing in the mine is replaced")
			}
		default:
			bad(v, "not a flag type the refresh raises")
		}
	}
	for item, target := range a.merges {
		t := strings.ToLower(target)
		if a.drops[t] || a.merges[t] != "" {
			problems = append(problems, fmt.Sprintf("identity-unknown %q → %q: the target is itself dropped or merged",
				links.Sanitize(item), links.Sanitize(target)))
		}
	}
	slices.Sort(problems)
	return problems
}

// minedLogins is every login a signal produced, lowercased: what an
// identity-unknown verdict may name.
func (a *assembly) minedLogins() map[string]bool {
	out := map[string]bool{}
	add := func(login string) { out[strings.ToLower(login)] = true }
	for _, area := range a.in.Analysis.Data.Areas {
		for _, r := range area.Reviewers {
			add(r.Login)
		}
	}
	for _, area := range a.in.Issues.Data.Areas {
		for login := range area {
			add(login)
		}
	}
	for _, id := range a.in.Commits.Identities {
		if id.Login != nil {
			add(*id.Login)
		}
	}
	for _, login := range a.answers {
		add(login)
	}
	for _, login := range slices.Concat(a.in.Analysis.Roster.Approvers, a.in.Analysis.Roster.Reviewers) {
		add(login)
	}
	return out
}

// resolve is the key a login's credit lands under, false when a verdict
// dropped it.
func (a *assembly) resolve(login string) (string, bool) {
	key := strings.ToLower(login)
	if target, ok := a.merges[key]; ok {
		key = strings.ToLower(target)
	}
	return key, !a.drops[key]
}

// spell records a login's spelling; the first source to name one wins, so
// callers go in the package doc's precedence order.
func (a *assembly) spell(login string) {
	if key := strings.ToLower(login); a.canon[key] == "" {
		a.canon[key] = login
	}
}

func (a *assembly) spellings() {
	a.canon = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(a.in.Analysis.Data.Areas)) {
		for _, r := range a.in.Analysis.Data.Areas[name].Reviewers {
			a.spell(r.Login)
		}
	}
	for _, login := range slices.Sorted(maps.Keys(a.in.Analysis.Data.AuthorsLastMerged)) {
		a.spell(login)
	}
	for _, ans := range a.in.Answers {
		if ans.Login != "null" {
			a.spell(ans.Login)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(a.in.Issues.Data.Areas)) {
		for _, login := range slices.Sorted(maps.Keys(a.in.Issues.Data.Areas[name])) {
			a.spell(login)
		}
	}
	for _, sha := range slices.Sorted(maps.Keys(a.named)) {
		a.spell(a.named[sha])
	}
	for _, item := range slices.Sorted(maps.Keys(a.merges)) {
		a.spell(a.merges[item])
	}
	for _, id := range a.in.Commits.Identities {
		if id.Login != nil {
			a.spell(*id.Login)
		}
	}
}

// commitLogin is the login an author row credits, empty when none names one.
func (a *assembly) commitLogin(author rtcommits.Author) (string, error) {
	if author.Login != nil {
		return *author.Login, nil
	}
	id, ok := a.people[author.SampleSHA]
	if !ok {
		return "", fmt.Errorf("rt_commits.json has an author row with sample_sha %q, which no identity carries; "+
			"an rt-commits from before author rows carried one has to be re-run", links.Sanitize(author.SampleSHA))
	}
	if id.Login != nil {
		return *id.Login, nil
	}
	if login := a.answers[id.SampleSHA]; login != "" {
		return login, nil
	}
	return a.named[id.SampleSHA], nil
}

type credit struct {
	weightedCommits, weightedReviews float64
	commits, reviews                 int
	lastCommit                       string
}

func (a *assembly) build() (KB, error) {
	a.spellings()
	for _, id := range a.in.Commits.Identities {
		if id.Login == nil && a.answers[id.SampleSHA] == "" && a.named[id.SampleSHA] == "" {
			a.uncredited.identities++
			a.uncredited.commits += id.Commits
		}
	}

	lastActive, err := a.lastActivity()
	if err != nil {
		return KB{}, err
	}
	byNumber := make(map[int]*rtanalyze.PR, len(a.in.PRs))
	for _, pr := range a.in.PRs {
		byNumber[pr.Number] = pr
	}
	labels := a.areaLabels()
	approvers := lowered(a.in.Analysis.Roster.Approvers)
	reviewers := lowered(a.in.Analysis.Roster.Reviewers)

	kb := KB{
		Areas: map[string]Area{},
		Roster: Roster{
			Approvers: orEmpty(a.in.Analysis.Roster.Approvers),
			Reviewers: orEmpty(a.in.Analysis.Roster.Reviewers),
		},
		Generated: a.opts.Now.UTC().Format(time.DateOnly),
	}
	for name := range a.names {
		pool := map[string]*credit{}
		at := func(key string) *credit {
			if pool[key] == nil {
				pool[key] = &credit{}
			}
			return pool[key]
		}
		for _, author := range a.in.Commits.Areas[name].Authors {
			login, err := a.commitLogin(author)
			if err != nil {
				return KB{}, err
			}
			if login == "" {
				continue
			}
			if key, ok := a.resolve(login); ok {
				c := at(key)
				c.weightedCommits += author.WeightedCommits
				c.commits += author.Commits
				c.lastCommit = max(c.lastCommit, author.LastActive)
			}
		}
		for _, r := range a.in.Analysis.Data.Areas[name].Reviewers {
			if key, ok := a.resolve(r.Login); ok {
				c := at(key)
				c.weightedReviews += r.WeightedReviews
				c.reviews += r.Raw
			}
		}
		for _, g := range a.recount[name] {
			for _, n := range g.Numbers {
				pr := byNumber[n]
				merged, err := rtanalyze.ParseISO(pr.MergedAt)
				if err != nil {
					return KB{}, fmt.Errorf("PR #%d mergedAt: %w", n, err)
				}
				w := rtanalyze.RecencyWeight(rtanalyze.AgeDays(a.opts.Now, merged))
				for _, login := range rtanalyze.ReviewEvents(pr) {
					if key, ok := a.resolve(login); ok {
						c := at(key)
						c.weightedReviews += w
						c.reviews++
					}
				}
			}
		}
		issues := map[string]int{}
		for login, n := range a.in.Issues.Data.Areas[name] {
			if key, ok := a.resolve(login); ok {
				issues[key] += n
			}
		}

		maintainers := make([]Maintainer, 0, len(pool))
		for key, c := range pool {
			tier := tierContributor
			switch {
			case approvers[key]:
				tier = tierApprover
			case reviewers[key]:
				tier = tierReviewer
			}
			maintainers = append(maintainers, Maintainer{
				Login:      cmp.Or(a.canon[key], key),
				Tier:       tier,
				Commits:    c.commits,
				Reviews:    c.reviews,
				Issues:     issues[key],
				Score:      round1(c.weightedCommits + 2*c.weightedReviews),
				LastActive: max(c.lastCommit, lastActive[key]),
			})
		}
		Rank(maintainers)
		if a.opts.Top > 0 && len(maintainers) > a.opts.Top {
			maintainers = maintainers[:a.opts.Top]
		}

		prev := a.in.Prev.Areas[name]
		kb.Areas[name] = Area{
			Paths:       orEmpty(prev.Paths),
			Keywords:    orEmpty(prev.Keywords),
			Labels:      orEmpty(labels[name]),
			Maintainers: maintainers,
			RecentItems: orEmpty(a.in.Analysis.Data.Areas[name].RecentItems),
		}
	}
	kb.Source = Source{
		Git:     a.gitSource(),
		Reviews: a.in.Analysis.Data.GeneratedFrom + a.reviewsNote(),
		Issues:  a.issuesSource(),
	}
	return kb, nil
}

// lastActivity is each login's newest repo-wide merged-PR month, authored or
// reviewed.
func (a *assembly) lastActivity() (map[string]string, error) {
	out := map[string]string{}
	note := func(login, month string) {
		if key, ok := a.resolve(login); ok {
			out[key] = max(out[key], month)
		}
	}
	for login, month := range a.in.Analysis.Data.AuthorsLastMerged {
		note(login, month)
	}
	for _, pr := range a.in.PRs {
		if _, err := rtanalyze.ParseISO(pr.MergedAt); err != nil {
			return nil, fmt.Errorf("PR #%d mergedAt: %w", pr.Number, err)
		}
		month := pr.MergedAt[:min(len(pr.MergedAt), len("2006-01"))]
		for _, login := range rtanalyze.ReviewEvents(pr) {
			note(login, month)
		}
	}
	return out, nil
}

// areaLabels is each area's labels in label-map.md's table order, less the ones
// the repo lacks.
func (a *assembly) areaLabels() map[string][]string {
	live := map[string]bool{}
	for _, l := range a.in.Live {
		live[l] = true
	}
	out := map[string][]string{}
	for _, label := range a.in.LabelOrder {
		if !live[label] {
			continue
		}
		for _, area := range a.in.LabelAreas[label] {
			if !slices.Contains(out[area], label) {
				out[area] = append(out[area], label)
			}
		}
	}
	return out
}

// Rank sorts an area's maintainers in place into the order the package doc's
// Maintainers section states. It is the one ranking the kb's maintainers carry,
// and validate-kb's approver check reuses it so the gate judges the same ranked
// head routing's Selection draws from. Keys are unique per area once
// lowercased, so the order is total.
func Rank(ms []Maintainer) {
	slices.SortFunc(ms, func(x, y Maintainer) int {
		return cmp.Or(
			cmp.Compare(y.Score, x.Score),
			cmp.Compare(y.Commits+2*y.Reviews, x.Commits+2*x.Reviews),
			cmp.Compare(strings.ToLower(x.Login), strings.ToLower(y.Login)),
		)
	})
}

func (a *assembly) gitSource() string {
	p := a.in.Commits.Provenance
	rev := strings.TrimSpace(p.Ref + " " + p.Head[:min(len(p.Head), 12)])
	if rev == "" {
		rev = "captured log"
	}
	s := fmt.Sprintf("%smo %s per-area log (%d counted of %d in window, %d bot-excluded, %d unmatched",
		strconv.FormatFloat(p.Months, 'f', -1, 64), rev,
		p.CommitsCounted, p.CommitsInWindow, p.CommitsBot, p.CommitsUnmatched)
	if n := a.uncredited.identities; n > 0 {
		s += fmt.Sprintf("; %d identities with %d commits resolved to no login", n, a.uncredited.commits)
	}
	return s + ")"
}

func (a *assembly) reviewsNote() string {
	var parts []string
	for _, area := range slices.Sorted(maps.Keys(a.recount)) {
		n := 0
		for _, g := range a.recount[area] {
			n += len(g.Numbers)
		}
		parts = append(parts, fmt.Sprintf("%d unbucketed PRs credited to %s", n, area))
	}
	if n := len(a.drops); n > 0 {
		parts = append(parts, fmt.Sprintf("%d identities dropped", n))
	}
	if n := len(a.merges); n > 0 {
		parts = append(parts, fmt.Sprintf("%d identities merged", n))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (by resolver verdict: " + strings.Join(parts, "; ") + ")"
}

func (a *assembly) issuesSource() string {
	p := a.in.Issues.Data.Provenance
	return fmt.Sprintf("%d issues created back to %s (%d unlabelled; commenters excluding the issue author and bots, %dmo window)",
		p.Issues, strings.SplitN(p.OldestCreatedAt, "T", 2)[0], p.Unlabelled, p.WindowMonths)
}

func (a *assembly) summary(kb KB) string {
	maintainers, recounted := 0, 0
	for _, area := range kb.Areas {
		maintainers += len(area.Maintainers)
	}
	for _, gs := range a.recount {
		for _, g := range gs {
			recounted += len(g.Numbers)
		}
	}
	return fmt.Sprintf("areas=%d maintainers=%d identities_uncredited=%d (%d commits) "+
		"verdicts=%d dropped=%d merged=%d named=%d prs_recredited=%d",
		len(kb.Areas), maintainers, a.uncredited.identities, a.uncredited.commits,
		len(a.in.Verdicts), len(a.drops), len(a.merges), len(a.named), recounted)
}

func lowered(logins []string) map[string]bool {
	out := make(map[string]bool, len(logins))
	for _, l := range logins {
		out[strings.ToLower(l)] = true
	}
	return out
}

// orEmpty keeps an absent list a JSON [] rather than null.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
