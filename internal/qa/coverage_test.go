package qa

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAMappedTestNamedAsTheRunnerPrintsItIsFound(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"ChargeTest.java": "void chargesTheCard() {}",
		"pay.test.ts":     "describe('Charges', () => { it('charges the card', () => {}) })",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	junit := Outcomes{Source: "junit", Tests: []Outcome{{Name: "com.pay.ChargeTest chargesTheCard"}}}
	vitest := Outcomes{Source: "vitest-json", Tests: []Outcome{{Name: "Charges charges the card"}}}
	for _, c := range []struct {
		ref TestRef
		out Outcomes
	}{
		{TestRef{File: "ChargeTest.java", Test: "ChargeTest.chargesTheCard"}, junit},
		{TestRef{File: "ChargeTest.java", Test: "com.pay.ChargeTest.chargesTheCard"}, junit},
		{TestRef{File: "ChargeTest.java", Test: "chargesTheCard"}, junit},
		{TestRef{File: "pay.test.ts", Test: "Charges > charges the card"}, vitest},
		{TestRef{File: "pay.test.ts", Test: "charges the card"}, vitest},
	} {
		cov := Coverage{"AC-1": {c.ref}}
		absent, err := Absent(dir, cov)
		if err != nil {
			t.Fatal(err)
		}
		if gate := JudgeTrace([]Line{{ID: "AC-1"}}, 0, Trace{Mapped: cov, Absent: absent}, c.out); gate.Verdict != Pass {
			t.Fatalf("%q: %s %q", c.ref.Test, gate.Verdict, gate.Reason)
		}
	}
}

func TestAMappedGoSubtestIsJudgedByItsParent(t *testing.T) {
	cov := Coverage{"AC-1": {{File: "pay_test.go", Test: "TestCharges/declined card"}}}
	ran := GoOutcomes("=== RUN   TestCharges\n--- FAIL: TestCharges (0.00s)\nFAIL\n")
	if gate := JudgeTrace([]Line{{ID: "AC-1"}}, 1, Trace{Mapped: cov, Ran: ran}, Outcomes{}); gate.Verdict != Fail {
		t.Fatalf("%s %q", gate.Verdict, gate.Reason)
	}
}

func TestAMappedGoSubtestThatWasNeverWrittenFails(t *testing.T) {
	dir := t.TempDir()
	body := "package pay\n\nfunc TestPay(t *testing.T) {\n\tt.Run(\"charges the card\", func(t *testing.T) {})\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "pay_test.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ran := GoOutcomes("=== RUN   TestPay\n--- PASS: TestPay (0.00s)\nPASS\n")
	for test, want := range map[string]string{"TestPay/refunds": Fail, "TestPay/charges_the_card": Pass} {
		cov := Coverage{"AC-1": {{File: "pay_test.go", Test: test}}}
		absent, err := Absent(dir, cov)
		if err != nil {
			t.Fatal(err)
		}
		if gate := JudgeTrace([]Line{{ID: "AC-1"}}, 0, Trace{Mapped: cov, Absent: absent, Ran: ran}, Outcomes{}); gate.Verdict != want {
			t.Fatalf("%s: %s %q", test, gate.Verdict, gate.Reason)
		}
	}
}

func TestAMappedTestIsNotPassedOnAnExitCodeAlone(t *testing.T) {
	cov := Coverage{"AC-1": {{File: "pay_test.go", Test: "TestCharges"}}}
	gate := JudgeTrace([]Line{{ID: "AC-1"}}, 0, Trace{Mapped: cov, Absent: map[TestRef]bool{}}, Outcomes{})
	if gate.Verdict != Unverified || gate.Checks[0].Result != Unverified || gate.Checks[0].Detail == "" {
		t.Fatalf("%+v", gate)
	}
}
