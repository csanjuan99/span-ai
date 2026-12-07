package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"span/internal/decision"
)

const hookOutput = "git commit -m feat(payments): span x: exit status 1: \n\x1b[0;36mSTATUS: FAILED\x1b[0m\nsrc/Modal.tsx:10 - submit enabled while invalid - keep the button disabled"

// refused is a commit the hook rejected, carrying the files it was given, as adapt.Git returns it.
type refused struct {
	text  string
	files []string
}

func (e refused) Error() string { return e.text }

func (e refused) StagedFiles() []string { return e.files }

func TestTheFirstHookRejectionHoldsWithADecisionToAnswer(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	source.commitErr = refused{text: hookOutput, files: []string{"src/Modal.tsx", "src/Modal.test.tsx"}}

	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != "hold" || !strings.Contains(got.Reason, "commit rejected") {
		t.Fatalf("first rejection = %s %q", got.Verdict, got.Reason)
	}
	snap, err := Load(opt.Root, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, d := snap.Cursor.Blocker, snap.Cursor.Decision
	if b == nil || b.Class != "commit-rejected" || b.Count != 1 {
		t.Fatalf("blocker = %+v", b)
	}
	if strings.Contains(b.Evidence, "\x1b") || !strings.Contains(b.Evidence, "keep the button disabled") {
		t.Fatalf("evidence = %q", b.Evidence)
	}
	if d == nil || d.Class != "commit-rejected" || d.Validate() != nil {
		t.Fatalf("the first rejection opened no decision: %+v", d)
	}
	var said, files bool
	for _, e := range d.Evidence {
		said = said || strings.Contains(e.Excerpt, "keep the button disabled")
		files = files || (strings.Contains(e.Excerpt, "src/Modal.tsx") && strings.Contains(e.Excerpt, "src/Modal.test.tsx"))
	}
	if !said || !files {
		t.Fatalf("the decision lacks the hook output or the rejected files: %+v", d.Evidence)
	}

	// While it is open, resuming spends nothing.
	if _, err := Resume(context.Background(), opt, got.ID); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 1 || source.commits != 1 {
		t.Fatalf("resume acted on an open decision: builds %d commits %d", agents.builds, source.commits)
	}

	// Answering continues the run: the agent works again with the hook output in front of it.
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("fix-code", "rename the file")); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 2 {
		t.Fatalf("builds after fix-code = %d", agents.builds)
	}
	if last := agents.prompts[len(agents.prompts)-1]; !strings.Contains(last, "keep the button disabled") || !strings.Contains(last, "rename the file") {
		t.Fatalf("the build prompt did not carry the hook output and the answer:\n%s", last)
	}
	if cur := readCursor(t, opt, got.ID); cur.Decision == nil || cur.Blocker.Count != 1 {
		t.Fatalf("a new rejection did not ask again: %+v %+v", cur.Decision, cur.Blocker)
	}

	// The person changed the rule: only the commit is tried again, and the same output twice
	// says another build cannot pass.
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("rule-changed", "")); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 2 || source.commits != 3 {
		t.Fatalf("the commit was not retried alone: builds %d commits %d", agents.builds, source.commits)
	}
	cur := readCursor(t, opt, got.ID)
	if cur.Decision == nil || cur.Blocker.Count != 2 || !strings.Contains(cur.Reason, "cannot pass") {
		t.Fatalf("a repeated rejection = %q %+v %+v", cur.Reason, cur.Decision, cur.Blocker)
	}

	// Once what the hook rejects is fixed, the answer lets the commit through and the run goes on.
	source.commitErr = nil
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("rule-changed", "")); err != nil {
		t.Fatal(err)
	}
	cur = readCursor(t, opt, got.ID)
	if agents.builds != 2 || cur.Blocker != nil || cur.Decision != nil || cur.Stage == "build" {
		t.Fatalf("after a passing commit: builds %d stage %s blocker %+v decision %+v", agents.builds, cur.Stage, cur.Blocker, cur.Decision)
	}
}

func TestADifferentRejectionStartsTheCountOver(t *testing.T) {
	opt, _, source, _, _, _ := baseOpt(t)
	source.commitErr = errors.New(hookOutput)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	source.commitErr = errors.New("git commit -m x: exit status 1: STATUS: FAILED\nsrc/Other.tsx:3 - another rule - something else")
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("rule-changed", "")); err != nil {
		t.Fatal(err)
	}
	cur := readCursor(t, opt, got.ID)
	if cur.Blocker == nil || cur.Blocker.Count != 1 || !cur.Blocker.Retryable() {
		t.Fatalf("blocker = %+v", cur.Blocker)
	}
}

func TestARewindClearsTheBlockerSoTheAgentRunsAgain(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	source.commitErr = errors.New(hookOutput)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resume(context.Background(), opt, got.ID); err != nil {
		t.Fatal(err)
	}
	if err := Rewind(opt.Root, got.ID, build); err != nil {
		t.Fatal(err)
	}
	if cur := readCursor(t, opt, got.ID); cur.Blocker != nil {
		t.Fatalf("rewind kept the blocker: %+v", cur.Blocker)
	}
	before := agents.builds
	if _, err := Resume(context.Background(), opt, got.ID); err != nil {
		t.Fatal(err)
	}
	if agents.builds != before+1 {
		t.Fatalf("the rewound run did not build again: %d -> %d", before, agents.builds)
	}
}

// parked returns a run held on a commit the hook rejected, with its decision open.
func parked(t *testing.T) (Options, *fakeAgents, *fakeSource, Result) {
	t.Helper()
	opt, agents, source, _, _, _ := baseOpt(t)
	source.commitErr = errors.New(hookOutput)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	return opt, agents, source, got
}

func TestARepeatedRejectionRaisesAStructuredDecision(t *testing.T) {
	opt, agents, source, got := parked(t)
	cur := readCursor(t, opt, got.ID)
	d := cur.Decision
	if d == nil || d.Class != "commit-rejected" || d.Validate() != nil {
		t.Fatalf("decision = %+v", d)
	}
	if d.Recommendation != "fix-code" || len(d.Evidence) == 0 || !strings.Contains(d.Evidence[0].Excerpt, "keep the button disabled") {
		t.Fatalf("decision lacks its evidence or recommendation: %+v", d)
	}
	for _, option := range d.Options {
		if strings.Contains(strings.ToLower(option.Label+option.Consequence), "no-verify") {
			t.Fatalf("an option offers to skip the hook: %+v", option)
		}
	}
	// While it is open, resuming does nothing: neither the agent nor the commit runs.
	builds, commits := agents.builds, source.commits
	if _, err := Resume(context.Background(), opt, got.ID); err != nil {
		t.Fatal(err)
	}
	if agents.builds != builds || source.commits != commits {
		t.Fatalf("resume acted on an open decision: builds %d->%d commits %d->%d", builds, agents.builds, commits, source.commits)
	}
}

func TestAnsweringRetryOnlyRetriesTheCommit(t *testing.T) {
	opt, agents, source, got := parked(t)
	source.commitErr = nil
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("rule-changed", "")); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 1 {
		t.Fatalf("builds = %d", agents.builds)
	}
	cur := readCursor(t, opt, got.ID)
	if cur.Decision != nil || cur.Blocker != nil || cur.Stage == "build" {
		t.Fatalf("cursor after retry = stage %s decision %v blocker %v", cur.Stage, cur.Decision, cur.Blocker)
	}
}

func TestAnsweringFixCodeRunsTheAgentAgainWithTheWordsGiven(t *testing.T) {
	opt, agents, source, got := parked(t)
	source.commitErr = nil
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("fix-code", "keep the button disabled")); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 2 {
		t.Fatalf("builds = %d", agents.builds)
	}
	last := agents.prompts[len(agents.prompts)-1]
	if !strings.Contains(last, "keep the button disabled") || !strings.Contains(last, "Change the work to satisfy the hook") {
		t.Fatalf("the answer did not reach the build:\n%s", last)
	}
	if cur := readCursor(t, opt, got.ID); cur.Decision != nil || cur.Blocker != nil {
		t.Fatalf("cursor kept %v %v", cur.Decision, cur.Blocker)
	}
}

func TestAnsweringStopEndsTheRun(t *testing.T) {
	opt, _, _, got := parked(t)
	res, err := Decide(context.Background(), opt, got.ID, decisionAnswer("stop", ""))
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != "stop" {
		t.Fatalf("verdict = %s", res.Verdict)
	}
}

func TestAnAnswerThatIsNotAnOptionChangesNothing(t *testing.T) {
	opt, agents, _, got := parked(t)
	before := readCursor(t, opt, got.ID)
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("skip-the-hook", "")); err == nil {
		t.Fatal("an unknown option was accepted")
	}
	after := readCursor(t, opt, got.ID)
	if after.Decision == nil || after.Decision.ID != before.Decision.ID || agents.builds != 1 {
		t.Fatalf("state changed: %+v builds %d", after.Decision, agents.builds)
	}
	if _, err := Decide(context.Background(), opt, "no-such-run", decisionAnswer("stop", "")); err == nil {
		t.Fatal("a run without a decision was accepted")
	}
}

func decisionAnswer(option, text string) decision.Answer {
	return decision.Answer{Option: option, Text: text}
}

const conflictFile = `{"class":"spec-conflict","title":"AC 400 contradicts AGENTS.md","happened":"The brief wants the button enabled and AGENTS.md wants it disabled.",
"evidence":[{"ref":"brief:AC 400","excerpt":"muestra el rechazo al pulsar"},{"ref":"AGENTS.md:12","excerpt":"disable submit while invalid"}],
"options":[{"id":"follow-rule","label":"Follow AGENTS.md","consequence":"The button is disabled; AC 400 is not met as written.","reversible":true,"then":"build"},
{"id":"stop","label":"Stop","consequence":"The run ends.","reversible":false,"then":"stop"}],"recommendation":"follow-rule"}`

func TestABuildThatWritesADecisionFileParksTheRunInsteadOfCommitting(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	var written string
	agents.buildHook = func(text string) {
		written = decisionPathFrom(text)
		if err := os.WriteFile(written, []byte(conflictFile), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != "hold" || !strings.Contains(got.Reason, "decision needed") {
		t.Fatalf("result = %s %q", got.Verdict, got.Reason)
	}
	if source.commits != 0 {
		t.Fatalf("a run with an open question committed %d times", source.commits)
	}
	cur := readCursor(t, opt, got.ID)
	if cur.Decision == nil || cur.Decision.Class != "spec-conflict" || cur.Decision.Stage != "build" || len(cur.Decision.Evidence) != 2 {
		t.Fatalf("decision = %+v", cur.Decision)
	}
	if _, err := os.Stat(filepath.Join(opt.Root, got.ID, "decision.json")); err == nil {
		t.Fatal("the request file was left behind to be read twice")
	}
	if _, err := os.Stat(written); err == nil {
		t.Fatal("the request file was left behind to be read twice")
	}
	if !strings.HasPrefix(written, opt.Workspace+string(filepath.Separator)) {
		t.Fatalf("the prompt names %s, outside the agent's workspace %s", written, opt.Workspace)
	}
}

func TestADecisionFileLeftInTheRunDirectoryIsStillRegistered(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	agents.buildHook = func(text string) {
		id := filepath.Base(filepath.Dir(decisionPathFrom(text)))
		if err := os.WriteFile(filepath.Join(opt.Root, id, "decision.json"), []byte(conflictFile), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if cur := readCursor(t, opt, got.ID); cur.Decision == nil || source.commits != 0 {
		t.Fatalf("an agent's request was ignored: %q decision %+v commits %d", got.Reason, cur.Decision, source.commits)
	}
}

func TestADecisionFileFromAnAgentThatFailedIsStillRegistered(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	agents.buildErr = errors.New("claude exited 1")
	agents.buildHook = func(text string) {
		if err := os.WriteFile(decisionPathFrom(text), []byte(conflictFile), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	cur := readCursor(t, opt, got.ID)
	if got.Verdict != "hold" || cur.Decision == nil || cur.Decision.Class != "spec-conflict" || source.commits != 0 {
		t.Fatalf("an agent's request was ignored: %s %q decision %+v", got.Verdict, got.Reason, cur.Decision)
	}
}

func TestAnInvalidDecisionFileHoldsWithWhatIsWrong(t *testing.T) {
	opt, agents, _, _, _, _ := baseOpt(t)
	agents.buildHook = func(text string) {
		path := decisionPathFrom(text)
		bad := `{"title":"x","happened":"y","options":[{"id":"a","label":"A","consequence":"c","then":"skip-hook"},{"id":"b","label":"B","consequence":"c","then":"stop"}]}`
		if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if got.Verdict != "hold" || !strings.Contains(got.Reason, "does something Span does not offer") {
		t.Fatalf("result = %s %q", got.Verdict, got.Reason)
	}
	// The hold still has a way out: a decision that says what is wrong with the request.
	d := readCursor(t, opt, got.ID).Decision
	if d == nil || d.Class != decision.Refused || d.Validate() != nil {
		t.Fatalf("an invalid request left a hold with no decision: %+v", d)
	}
	var why, asked bool
	for _, e := range d.Evidence {
		why = why || strings.Contains(e.Excerpt, "does something Span does not offer")
		asked = asked || strings.Contains(e.Excerpt, "skip-hook")
	}
	if !why || !asked {
		t.Fatalf("the decision lacks the error or the request: %+v", d.Evidence)
	}
	agents.buildHook = nil
	if _, err := Decide(context.Background(), opt, got.ID, decisionAnswer("ask-again", "")); err != nil {
		t.Fatal(err)
	}
	if agents.builds != 2 || !strings.Contains(agents.prompts[len(agents.prompts)-1], "does something Span does not offer") {
		t.Fatalf("the agent did not run again with the reason: builds %d", agents.builds)
	}
}

func TestARequestWhoseRecommendationExplainsItselfIsRegistered(t *testing.T) {
	opt, agents, source, _, _, _ := baseOpt(t)
	agents.buildHook = func(text string) {
		raw := strings.Replace(conflictFile, `"recommendation":"follow-rule"`, `"recommendation":"follow-rule: it keeps the repo rule intact."`, 1)
		if err := os.WriteFile(decisionPathFrom(text), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	d := readCursor(t, opt, got.ID).Decision
	if d == nil || d.Class != "spec-conflict" || d.Recommendation != "follow-rule" || source.commits != 0 {
		t.Fatalf("result %q decision %+v", got.Reason, d)
	}
}

// decisionPathFrom reads the request file the build prompt names, the way an agent would.
func decisionPathFrom(prompt string) string {
	_, rest, _ := strings.Cut(prompt, "Write this JSON to ")
	path, _, _ := strings.Cut(rest, " and stop")
	return path
}
