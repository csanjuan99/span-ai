package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"span/internal/policy"
	"span/internal/qa"
)

const qaCommand = "go test -v -run Acceptance ./..."

// coverageFrom reads the test map path the build prompt names, the way an agent would.
func coverageFrom(prompt string) string {
	_, rest, _ := strings.Cut(prompt, "write it as JSON to ")
	path, _, _ := strings.Cut(rest, ",")
	return strings.TrimSpace(path)
}

// mappedRun is a run whose tests are named by behavior and whose build agent maps them to the
// criteria. qaText is what the qa command prints; qaFails makes it exit 1.
func mappedRun(t *testing.T, criteria string, mapping string, qaText string, qaFails bool) (Options, *fakeAgents, *scriptCheck) {
	t.Helper()
	opt, agents, source, _, _, check := baseOpt(t)
	opt.Policy.Run = policy.Run{Weight: policy.Standard}
	opt.Policy.QA = policy.QA{Command: qaCommand}
	opt.Policy.Repair = policy.Repair{MaxAttempts: 1}
	source.stayDirty = true
	opt.Brief = "Charge the card.\n\nAcceptance criteria:\n" + criteria
	body := "package pay\n\nfunc TestChargesTheCard(t *testing.T) {}\n\nfunc TestKeepsAReceipt(t *testing.T) {}\n"
	if err := os.WriteFile(filepath.Join(opt.Workspace, "pay_test.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	agents.buildHook = func(text string) {
		if err := os.WriteFile(coverageFrom(text), []byte(mapping), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if qaFails {
		check.byCommand = map[string]int{qaCommand: 10}
		check.texts = map[string]string{qaCommand: qaText}
	} else {
		check.okText = qaText
	}
	return opt, agents, check
}

func readGate(t *testing.T, opt Options, id string) qa.Gate {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(opt.Root, id, "qa-gate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gate qa.Gate
	if err := json.Unmarshal(raw, &gate); err != nil {
		t.Fatal(err)
	}
	return gate
}

func checkOf(gate qa.Gate, id string) qa.Check {
	for _, c := range gate.Checks {
		if c.ID == id {
			return c
		}
	}
	return qa.Check{}
}

const chargesMapped = `{"AC-1":[{"file":"pay_test.go","test":"TestChargesTheCard"}]}`

func TestAMappedTestThatPassesPassesTheGateWithoutIDsInTheCode(t *testing.T) {
	opt, agents, _ := mappedRun(t, "Charges the card.\n", chargesMapped,
		"=== RUN   TestChargesTheCard\n--- PASS: TestChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n", false)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	if gate.Verdict != qa.Pass || checkOf(gate, "AC-1").Result != qa.Pass || got.Stage == qaSt {
		t.Fatalf("result %+v gate %+v", got, gate)
	}
	if _, err := os.Stat(filepath.Join(opt.Root, got.ID, qa.CoverageFile)); err != nil {
		t.Fatalf("the run record does not keep the test map: %v", err)
	}
	if path := coverageFrom(agents.prompts[len(agents.prompts)-1]); !strings.HasPrefix(path, opt.Workspace+string(filepath.Separator)) {
		t.Fatalf("the prompt names %q, outside the agent's workspace", path)
	}
}

func TestAMappedTestThatFailsFailsTheGate(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\n", chargesMapped,
		"=== RUN   TestChargesTheCard\n--- FAIL: TestChargesTheCard (0.00s)\nFAIL\nFAIL\tpay\t0.1s\n", true)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	c := checkOf(gate, "AC-1")
	if gate.Verdict != qa.Fail || c.Result != qa.Fail || !strings.Contains(c.Detail, "TestChargesTheCard") {
		t.Fatalf("gate %+v", gate)
	}
}

func TestAMappedTestThatDoesNotExistFailsTheGate(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\n", `{"AC-1":[{"file":"pay_test.go","test":"TestRefundsTheCard"}]}`,
		"=== RUN   TestChargesTheCard\n--- PASS: TestChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n", false)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	c := checkOf(gate, "AC-1")
	if gate.Verdict != qa.Fail || c.Result != qa.Fail || !strings.Contains(c.Detail, "does not exist") {
		t.Fatalf("gate %+v", gate)
	}
}

func TestACriterionWithNoMappedTestIsUnverifiedByName(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\nKeeps a receipt.\n", chargesMapped,
		"=== RUN   TestChargesTheCard\n--- PASS: TestChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n", false)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	if gate.Verdict != qa.Unverified || checkOf(gate, "AC-2").Result != qa.Unverified || !strings.Contains(gate.Reason, "AC-2") || strings.Contains(gate.Reason, "AC-1") {
		t.Fatalf("gate %+v", gate)
	}
	if !strings.Contains(got.Reason, "AC-2") {
		t.Fatalf("the run does not name the unverified criterion: %q", got.Reason)
	}
}

func TestARepositoryThatNamesTestsAfterTheIDsStillPassesTheGate(t *testing.T) {
	opt, agents, source, _, _, check := baseOpt(t)
	opt.Policy.Run = policy.Run{Weight: policy.Standard}
	opt.Policy.QA = policy.QA{Command: qaCommand}
	source.stayDirty = true
	opt.Brief = "Charge the card.\n\nAcceptance criteria:\nCharges the card.\n"
	if err := os.WriteFile(filepath.Join(opt.Workspace, "pay_test.go"), []byte("package pay\n\nfunc TestAC1_ChargesTheCard(t *testing.T) {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check.okText = "=== RUN   TestAC1_ChargesTheCard\n--- PASS: TestAC1_ChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n"
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	if gate.Verdict != qa.Pass || got.Stage == qaSt || agents.builds != 1 {
		t.Fatalf("result %+v gate %+v builds %d", got, gate, agents.builds)
	}
}

func TestAnInPlaceRunWithARelativeStateRootKeepsTheTestMap(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\n", chargesMapped,
		"=== RUN   TestChargesTheCard\n--- PASS: TestChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n", false)
	t.Chdir(opt.Workspace)
	opt.Root = filepath.Join(".span", "runs")
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if gate := readGate(t, opt, got.ID); gate.Verdict != qa.Pass {
		t.Fatalf("the test map was lost: %+v", gate)
	}
}

func TestAMappedCriterionNeedsPerTestOutput(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\n", chargesMapped, "ok  \tpay\t0.1s\n", false)
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	if gate.Verdict != qa.Unverified || !strings.Contains(gate.Reason, "AC-1") {
		t.Fatalf("an exit code alone passed a mapped criterion: %+v", gate)
	}
}

func TestAMappedCriterionIsNotPassedByReusingProve(t *testing.T) {
	opt, _, _ := mappedRun(t, "Charges the card.\n", chargesMapped,
		"=== RUN   TestChargesTheCard\n--- PASS: TestChargesTheCard (0.00s)\nPASS\nok  \tpay\t0.1s\n", false)
	opt.Policy.QA = policy.QA{Command: "go test ./..."}
	src := opt.Source.(*fakeSource)
	src.stayDirty = false
	got, err := Start(context.Background(), opt)
	if err != nil {
		t.Fatal(err)
	}
	gate := readGate(t, opt, got.ID)
	if gate.Evidence == "prove" || gate.Verdict != qa.Pass {
		t.Fatalf("the gate passed a mapped criterion without its output: %+v", gate)
	}
}
