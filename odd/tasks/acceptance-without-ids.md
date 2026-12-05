# Acceptance without story ids in the code

Objective: verify acceptance criteria through a criterion → test map kept in the run record, let the target repository's rules win, keep Span's work logs out of commits, and give every hook-rejection hold a decision.
Branch: `fix/acceptance-without-ids`. Delivery: ask-on-risk. Test runner: `go test ./...`.

## Specs

S1. Traceability lives in Span, not in the repository. "The build agent reports a map from each acceptance criterion to the tests that cover it (test file and test name, named by behavior). Span keeps that map in the run record (`.span/runs/<run>/`). The gate checks that each mapped test exists and passed in the run's test output. It never requires an id in the repository's code, test names, comments or file names. Remove the instruction that tells the agent to put ids in test declarations."
- Acceptance: "A run whose test names have no ids passes the gate when the mapped tests pass, and fails it when a mapped test fails or does not exist."
- Acceptance: "A criterion with no mapped test is reported as unverified, naming that criterion."
- Acceptance: "one test proving that a repository that does accept ids in test names still passes the gate."

S2. The repository's rules win. "The build instructions tell the agent to follow the target repository's `AGENTS.md`. When an instruction from Span conflicts with it, the repository's rule wins. Span never asks the agent to edit `AGENTS.md` to fit Span."

S3. Span commits only the agent's work on the product. "Span's own artifacts and the agent's work logs (for example `odd/`) are never staged in the target repository. Keep them in the run directory, or exclude them before staging."
- Acceptance: "Run a build on a repository whose `AGENTS.md` forbids ids in file names. No file containing a story id (for example an `odd/tasks/` log) appears in any commit."

S4. Every hold has a way out. "When a run goes to `hold` because of a hook rejection, Span opens a decision the person can see and answer with `./span decision show` and `choose`. That decision includes the hook's evidence and the files it rejected. A decision file the agent writes is registered as an open decision, never ignored."
- Acceptance: "A hook rejection leaves the run in `hold` with an open decision in `./span decision show <run>`. After `choose`, the run continues."

S5. "Add one test per behavior above, plus one test proving that a repository that does accept ids in test names still passes the gate."

## Tasks

- [x] T1 (S3, S5) inline: `git add` excludes `odd/` (unless `commit.allow` lists it) and `Dirty` ignores it. RED: hook rejected `odd/tasks/sal-14-…`; GREEN: `go test ./internal/adapt` ok.
- [x] T2 (S2, S4, S5) inline: first hook rejection opens a decision with the staged files; Retry on it is commit-only; the build agent's request files are read from its own workspace `.span/runs/<id>/`, and an agent call that errors still registers its decision; build prompt says AGENTS.md wins.
- [x] T3 (S1, S5) inline: build agent writes `coverage.json`; Span keeps it in the run dir; the gate judges mapped tests by name in the report or the go test output, falls back to ids on declarations; prompt drops the id instruction.

Route evidence: one parent, units share `engine.go` and `prompt.go`, so no parallel writers.

## Log

L1 (2026-12-04, user request verbatim, abridged headings kept): "# Span: verify acceptance criteria without story ids in the code ... Span's build and acceptance flow forces story ids into the target repository. Many repositories forbid that. Salute's repositories have a rule in their `AGENTS.md`: "Never reference a story, ticket, task or rule ID in code, tests, comments or file names." Their commit hook (Gentleman Guardian Angel) enforces it. ... 1. The acceptance gate requires ids in test names. ... 2. Span commits files the repository rejects. The build agent wrote its work log at `odd/tasks/sal-14-<slug>.md`. Span staged it with the rest of the change, and the hook rejected the commit (`commit-rejected`). 3. A hold that has no way out. ... `./span decision show <run>` answers "this run has no open decision". The agent wrote a `decision.json` with options, and Span never registered it. Every `resume` and `relaunch` fails the same way about 45 seconds later." Required behavior and Acceptance are quoted in S1-S5.

L2 Evidence (run `2026-12-04-2300-2669` in the Salute folder): the run is in worktree mode; its run dir is `<folder>/.span/runs/<id>` but the agent, confined to its worktree, wrote `<worktree>/.span/runs/<id>/decision.json`. Span only read the run dir, so the request was never registered. The first rejection opens no decision by design today (`commitBlocked` opens one only when `!Retryable()`).

L3 Decision: the request and coverage files are read from the agent's workspace `.span/runs/<id>/` (git-excluded) as well as the run dir, and the prompt names the workspace path, because an agent may not write outside its workspace.

L4 T1 done in 307ee36. The repo's own hook (GGA) asked for doc comments on `RefusedCommit` methods; added.

L5 T2: every hook rejection opens `decision.FromCommit` (first one titled "rejected", repeats "keeps rejecting"), with a "files in the rejected commit" evidence entry from `adapt.RefusedCommit.StagedFiles`. Retry on a commit-rejected decision is commit-only. The prompt names `<workspace>/.span/runs/<id>/decision.json`; Span reads it and the run dir, and also after an agent call that failed. Decision: `TestARequestFileFromARunThatDiedIsNotTakenByTheNextBuild` encoded "a crashed agent's request is dropped", which S4 forbids; it now pins the real protection (a file left by a process that died before Span read it is removed before the next build) because the old assertion contradicts "never ignored". RED: 9 failures (no decision on first rejection, path outside workspace, failed agent's request dropped). GREEN: engine, prompt, blocker, decision ok.

L6 T2 done in 23b9e5f.

L7 T3: the build prompt asks for `coverage.json` in `<workspace>/.span/runs/<id>/` and tells the agent to name tests by behavior; `keepCoverage` moves it to the run dir after each build (a build that writes none keeps the last map; one over 256 KiB holds). `qa.JudgeTrace` judges a mapped criterion by its tests in the report or, without one, in the `go test -v`/`-json` output (`qa.GoOutcomes`); failed or absent (not in output nor in its file) fails, in its file but not printed is unverified; a criterion without a map falls back to the id-on-declaration check. Reasons name the criteria; each check carries `detail`. A map the gate cannot parse makes the gate unverified with what is wrong and returns to build. Decision: the Go output is used only for mapped criteria, because ids in Go subtests (`t.Run("AC-1")`) are not top-level cases and would turn passing id-named criteria unverified. RED: compile failure on the missing API, then the pass/fail/absent/unmapped assertions; GREEN: qa, prompt, engine ok.
Follow-ups (not in scope): `provePlan` still scopes the focused band only by id declarations (`qa.Scope`), and the page's file/line column (`qa.Present`) shows nothing for a mapped criterion.

L8 T3 done in 1d97c7b. The repo hook asked that read errors not be swallowed: `qa.Absent` now returns a read error instead of calling the test absent; the pre-existing acceptance scan and promote receipt check log their errors with the same behavior.

L9 Verification (independent verifier, item 3): S2, S3, S4 PASS; S1 FAIL on two blockers. B1: an in-place run with a relative state root (`span serve`'s default `.span/runs`) copied the map onto itself and deleted it; fixed with `sameFile` (absolute paths, then `os.SameFile`) in `keepCoverage` and `decisionPaths`. B2: a test mapped by its runner name (`ChargeTest.chargesTheCard`, `Charges > charges the card`) did not match `com.pay.ChargeTest chargesTheCard`/`Charges charges the card` and failed as absent; fixed by matching the mapped name's words against the end of the printed name's words, and `ownName` dropping a `Class.` prefix. Recheck: both FIXED. The recheck found the B2 parent rule let a never-written Go subtest pass on its parent; fixed inline (a mapped subtest must be in its file). The verifier's probes are kept as regression tests. Remaining nits, not fixed: a one-word mapped name matches any printed test ending in that word; only the root `odd/` is excluded; a repository that tracks `odd/` (Span itself) must list `odd/` under `commit.allow` to keep committing it.

L10 Native review (granted; lenses risk, reliability; lineage review-98ece7ee63cc9190): one candidate-caused CRITICAL, R3-001: a mapped criterion passed on exit 0 with no per-test results (prove reuse, or plain `go test ./...`), against S1 "passed in the run's test output". Correction: `Trace.mapped` leaves it unverified without per-test results and says which command form prints them; the qa stage no longer reuses prove when any criterion is mapped. RED: three tests; GREEN: qa, engine ok.

L11 Review approved after the correction (3b9451e) and acknowledged; authority burned. Seven non-blocking warnings stay as follow-ups (R1-001..003, R3-002..005). Commits: T1 307ee36, T2 23b9e5f, T3 1d97c7b, verification fixes 71a5649, review fix 3b9451e. Next: push and PR are the person's call.

L12 Follow-up of R1-003/R3-005, inside S3's "never staged": a work log the agent staged itself stayed in the index and was committed. `guardStaged` now unstages anything under a work-log folder, unless `commit.allow` lists it. RED: `TestAWorkLogTheAgentStagedItselfIsStillLeftOut`; GREEN: adapt ok. The other advisory findings stay as follow-ups.
