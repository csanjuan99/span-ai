package qa

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// CoverageFile is the name of the map from criteria to tests, in the run directory and in the
// build agent's workspace.
const CoverageFile = "coverage.json"

// MaxCoverage bounds the map Span reads.
const MaxCoverage = 256 << 10

// maxTestFile bounds what is read of one mapped test file to find its test.
const maxTestFile = 4 << 20

// TestRef is one test the build agent reported as covering a criterion. The test is named by
// the behavior it checks: nothing in the repository ties it to the criterion's id.
type TestRef struct {
	File string `json:"file"`
	Test string `json:"test"`
}

// String names the test and its file for a person.
func (t TestRef) String() string { return t.Test + " in " + t.File }

// Coverage maps each criterion id to the tests that cover it, as the build agent reported it.
// Span keeps it in the run directory, never in the repository.
type Coverage map[string][]TestRef

// ParseCoverage reads a coverage map. A test without a name or a file cannot be found, so it
// is an error, and so is a file that leaves the repository.
func ParseCoverage(raw []byte) (Coverage, error) {
	var c Coverage
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("the test map is not valid JSON: %w", err)
	}
	for id, refs := range c {
		for i, ref := range refs {
			ref.File, ref.Test = strings.TrimSpace(ref.File), strings.TrimSpace(ref.Test)
			if ref.File == "" || ref.Test == "" {
				return nil, fmt.Errorf("the test map gives %s a test without a file or a name", id)
			}
			if !inside(ref.File) {
				return nil, fmt.Errorf("the test map gives %s a file outside the repository: %s", id, ref.File)
			}
			refs[i] = ref
		}
	}
	return c, nil
}

// inside reports whether a path stays in the repository it is relative to.
func inside(path string) bool {
	if filepath.IsAbs(path) {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

// Absent names the mapped tests whose file, under root, does not hold them. A file that is
// missing holds nothing; one that cannot be read is an error, not a missing test.
func Absent(root string, c Coverage) (map[TestRef]bool, error) {
	out := map[TestRef]bool{}
	for _, refs := range c {
		for _, ref := range refs {
			ok, err := declares(filepath.Join(root, filepath.FromSlash(ref.File)), ref.Test)
			if err != nil {
				return nil, err
			}
			if !ok {
				out[ref] = true
			}
		}
	}
	return out, nil
}

// declares reports whether the file holds the test's own name: the last part of a nested name
// ("suite > case"), without a Go subtest.
func declares(path, test string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() {
		if err := f.Close(); err != nil {
			log.Printf("close %s: %v", path, err)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(f, maxTestFile))
	if err != nil {
		return false, err
	}
	text := string(raw)
	if !strings.Contains(text, ownName(test)) {
		return false, nil
	}
	// go test prints a subtest's spaces as underscores; the file may hold either.
	for _, sub := range subtests(test) {
		if !strings.Contains(text, sub) && !strings.Contains(text, strings.ReplaceAll(sub, "_", " ")) {
			return false, nil
		}
	}
	return true, nil
}

// subtests are the names under a Go test in a mapped name: TestPay/charges/declined gives
// charges and declined. Any other name has none.
func subtests(test string) []string {
	parent, rest, ok := strings.Cut(test, "/")
	if !ok || !strings.HasPrefix(parent, "Test") || strings.Contains(test, " > ") {
		return nil
	}
	return strings.Split(rest, "/")
}

func ownName(test string) string {
	if i := strings.LastIndex(test, " > "); i >= 0 {
		test = test[i+3:]
	}
	if i := strings.Index(test, "/"); i > 0 && strings.HasPrefix(test, "Test") {
		test = test[:i]
	}
	test = strings.TrimSpace(test)
	// A JUnit name is written Class.case or package.Class#case; the file holds the case.
	if !strings.ContainsAny(test, " \t") {
		if i := strings.LastIndexAny(test, ".#"); i >= 0 && i < len(test)-1 {
			test = test[i+1:]
		}
	}
	return test
}

// forTest answers whether the run printed this test, and whether it failed. A failure wins
// over a pass. See sameTest for how names are compared.
func (o Outcomes) forTest(name string) (failed bool, ok bool) {
	for _, test := range o.Tests {
		if !sameTest(test.Name, name) {
			continue
		}
		if test.Failed {
			return true, true
		}
		ok = true
	}
	return false, ok
}

// sameTest reports whether a printed name is the mapped test. Runners print a case with the
// suite before it, joined in their own way ("Suite case", "com.pkg.Class case"), while the
// agent may write "Suite > case" or "Class.case": the mapped words must end the printed ones.
// Go prints only top-level tests, so a mapped subtest is judged by its parent.
func sameTest(printed, name string) bool {
	if printed == name || strings.HasPrefix(name, printed+"/") || strings.HasPrefix(printed, name+"/") {
		return true
	}
	want, got := nameWords(name), nameWords(printed)
	if len(want) == 0 || len(want) > len(got) {
		return false
	}
	tail := got[len(got)-len(want):]
	for i := range want {
		if tail[i] != want[i] {
			return false
		}
	}
	return true
}

// nameWords splits a test name on the separators runners and people put between a suite and
// its case.
func nameWords(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '>' || r == '.' || r == '#'
	})
}

// GoOutcomes reads the per-test results of a `go test -v` or `go test -json` run. A skipped
// test did not run. Without either, nothing is known.
func GoOutcomes(text string) Outcomes {
	cases, ok := ParseGoTests(text)
	if !ok {
		return Outcomes{}
	}
	out := Outcomes{Source: "go test output"}
	for _, c := range cases {
		if c.Result == CaseSkip {
			continue
		}
		out.Tests = append(out.Tests, Outcome{Name: c.Name, Failed: c.Result == CaseFail})
	}
	return out
}

// Trace is what ties each criterion to tests.
type Trace struct {
	// Mapped is the coverage the build agent reported.
	Mapped Coverage
	// Absent names the mapped tests their file does not hold.
	Absent map[TestRef]bool
	// Ran is what the command printed for each test, read when there is no report.
	Ran Outcomes
	// Declared holds the ids a test declaration names, for a repository that puts the ids in
	// test names.
	Declared map[string]bool
}

// mapped judges one criterion by the tests the agent mapped to it. A test that is neither in
// the output nor in its file does not exist and fails the criterion, like a test that failed.
// A test in its file that the run did not print did not run, which leaves it unverified.
func (t Trace) mapped(refs []TestRef, exit int, report Outcomes) (string, string) {
	ran := report
	if !ran.Known() {
		ran = t.Ran
	}
	var failed, missing, notRun []string
	for _, ref := range refs {
		// Go prints only the parent of a subtest, so a subtest that was never written would
		// pass on its parent's result: it has to be in its file first.
		if len(subtests(ref.Test)) > 0 && t.Absent[ref] {
			missing = append(missing, ref.String())
			continue
		}
		if ran.Known() {
			bad, ok := ran.forTest(ref.Test)
			switch {
			case ok && bad:
				failed = append(failed, ref.String())
				continue
			case ok:
				continue
			}
		}
		switch {
		case t.Absent[ref]:
			missing = append(missing, ref.String())
		case ran.Known():
			notRun = append(notRun, ref.String())
		}
	}
	switch {
	case len(failed) > 0:
		return Fail, "failed: " + strings.Join(failed, ", ")
	case len(missing) > 0:
		return Fail, "does not exist: " + strings.Join(missing, ", ")
	case len(notRun) > 0:
		return Unverified, "did not run: " + strings.Join(notRun, ", ")
	case !ran.Known():
		// A mapped test passes only on its own result: an exit code says nothing about which
		// tests ran, and a name in a file may be a comment or a helper.
		return Unverified, fmt.Sprintf("exit %d with no per-test results; use a qa command that prints them (go test -v or -json, or a JUnit or JSON report)", exit)
	}
	return Pass, ""
}
