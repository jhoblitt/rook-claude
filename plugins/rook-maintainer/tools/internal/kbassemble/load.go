package kbassemble

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/actions"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtanalyze"
	"github.com/jhoblitt/rook-claude/plugins/rook-maintainer/tools/internal/rtcommits"
)

// The refresh directory's basenames, fixed by the tools that write them and by
// kb-refresh.md's stage 2, which creates the two answer files empty first.
const (
	CommitsFile    = "rt_commits.json"
	AnalysisFile   = "rt_final.json"
	IssuesFile     = "rt_issues_final.json"
	PRsFile        = "rt_prs.jsonl"
	LabelsFile     = "labels.json"
	IdentitiesFile = "identities.txt"
	MergeJoinFile  = "merge_join.txt"
)

// Paths is where Load finds its inputs: every mined document in Dir under the
// basenames above, the rest named.
type Paths struct {
	Dir      string
	Prev     string
	LabelMap string
	Verdicts string
}

// Load reads and decodes every input an assembly takes. Each error names the
// file it came from.
func Load(p Paths) (Inputs, error) {
	var in Inputs
	for _, doc := range []struct {
		path string
		into any
	}{
		{p.Prev, &in.Prev},
		{filepath.Join(p.Dir, AnalysisFile), &in.Analysis},
		{filepath.Join(p.Dir, IssuesFile), &in.Issues},
		{p.Verdicts, &in.Verdicts},
	} {
		if err := readJSON(doc.path, doc.into); err != nil {
			return in, err
		}
	}
	if in.Verdicts == nil {
		return in, fmt.Errorf("%s: want a JSON array of verdicts, [] when stage 3 had nothing to resolve", p.Verdicts)
	}

	var err error
	if in.Commits, in.Answers, err = LoadIdentities(p.Dir); err != nil {
		return in, err
	}

	prs, err := rtanalyze.LoadPRs(filepath.Join(p.Dir, PRsFile))
	if err != nil {
		return in, err
	}
	in.PRs = prs

	md, err := os.ReadFile(p.LabelMap)
	if err != nil {
		return in, err
	}
	if in.LabelOrder, err = actions.ParseLabelMap(md); err != nil {
		return in, fmt.Errorf("%s: %w", p.LabelMap, err)
	}
	if in.LabelAreas, err = actions.ParseLabelAreas(md); err != nil {
		return in, fmt.Errorf("%s: %w", p.LabelMap, err)
	}

	labelsPath := filepath.Join(p.Dir, LabelsFile)
	raw, err := os.ReadFile(labelsPath)
	if err != nil {
		return in, err
	}
	if in.Live, err = actions.ParseLabels(raw); err != nil {
		return in, fmt.Errorf("%s: %w", labelsPath, err)
	}
	if len(in.Live) == 0 {
		return in, fmt.Errorf("%s lists no labels: every area would ship none", labelsPath)
	}
	return in, nil
}

// LoadIdentities reads what Unresolved needs from Dir: rt-commits' document
// and stage 2's answers, identities.txt's before merge_join.txt's.
func LoadIdentities(dir string) (rtcommits.Doc, []Answer, error) {
	var doc rtcommits.Doc
	if err := readJSON(filepath.Join(dir, CommitsFile), &doc); err != nil {
		return doc, nil, err
	}
	var all []Answer
	for _, name := range []string{IdentitiesFile, MergeJoinFile} {
		answers, err := readAnswers(filepath.Join(dir, name))
		if err != nil {
			return doc, nil, err
		}
		all = append(all, answers...)
	}
	return doc, all, nil
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// shaShape is a git object name: Unresolved hands an identity's sample_sha to
// the resolver as an argument, and every answer line is keyed by one.
var shaShape = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// readAnswers parses a stage-2 answer file: "<sha> <login>" per line, the login
// "null" where GitHub gave none. The file has to exist — stage 2 creates it
// empty before its pass — so a missing one is a stage that never ran.
func readAnswers(path string) ([]Answer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Answer
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !shaShape.MatchString(fields[0]) {
			return nil, fmt.Errorf("%s:%d: want \"<sha> <login>\"", path, n)
		}
		out = append(out, Answer{SHA: fields[0], Login: fields[1]})
	}
	return out, sc.Err()
}
