# Changelog

This file starts at the repair loop. The repository has no baseline commit yet, so
earlier work is recorded only in `odd/tasks/`, one document per feature:
`span-engine`, `harness-lessons`, `resume-waiting-run`, `repair-loop`, `agent-limit`.

## Unreleased

- **Fixed**: a decision request from the build agent that Span cannot show no longer leaves a hold with nothing to answer. It opens a decision with the reason and the request as written, whose *Build again* option lets the agent write it anew. A recommendation written as `id: reason` now counts as that option, and one that names no option is dropped instead of refusing the request.
- **Changed**: the acceptance gate no longer needs story or criterion ids in the repository. The build agent names tests by behavior and reports which tests cover each criterion in a `coverage.json` that Span keeps in the run directory; the gate passes a criterion when its mapped tests exist and passed in the run's output, fails it when one failed or does not exist, and names each criterion with no mapped test as unverified. A mapped criterion is never passed on an exit code alone: the qa command must print per-test results. Ids on test declarations still count when there is no map. Each gate check now carries a `detail`.
- **Fixed**: every commit the repository's hook rejects now holds with an open decision (`./span decision show`, `choose`) that quotes the hook and lists the files the commit carried. Before, the first rejection held with no decision and no way out. Answering *I changed the rule or the hook* retries only the commit.
- **Fixed**: a decision the build agent writes is registered. The prompt now names `.span/runs/<id>/decision.json` inside the agent's workspace, which a worktree run's agent can reach; the run directory is still read, and so is a request from an agent that failed.
- **Changed**: the build prompt tells the agent to follow the repository's `AGENTS.md` and hooks: when Span's instructions conflict with them, the repository's rule wins, and the agent never edits `AGENTS.md` to fit Span.
- **Fixed**: the agent's work log under `odd/` is never committed. List `odd/` under `commit.allow` to keep versioning it.
- **Fixed**: stopping, pausing, rewinding or relaunching a run ends every agent process it started, including children that ignore SIGTERM or outlive the agent. Each one is journaled as `agent.terminated`, and `span serve` ends what a killed Span left behind when it starts.
- **Changed**: pause now stops an agent call in flight instead of waiting for it to finish. Rewind and relaunch stop a running run instead of refusing it.
- **Added**: `span relaunch <run> [--agent name]` and the `agent` field of `POST /spans/<id>/relaunch`; the agent applies to frame, build and inspect.

- The merge stage holds when the branch a pull request targets cannot be checked, instead of merging without knowing it.
- **Changed**: every run with a branch now works in its own git worktree, from the page, `POST /spans` and `span run --branch` as `span quickstart` already did. Before, the first run of a free checkout edited it in place, and a second story could take the same checkout while the first one waited for an answer. `--in-place` (`inPlace=true` in the API) keeps the old behaviour; a checkout already on the run's branch is still used in place; `--worktree` still works. A busy checkout no longer refuses a run that gets its own tree. A launch whose branch belongs to an unfinished run is refused. Reading a Jira story again and the repository name in run lists use the project, not the worktree. A new worktree prepares itself: dependencies are installed from the lockfiles and the ignored `.env` files are copied from the checkout; `prove.prepare` still replaces the detected commands.

- **Changed**: deleting a run also removes its own worktree when nothing in it would be lost. The branch stays.

- **Fixed**: a run that edits the checkout no longer switches branches over the uncommitted changes of another unfinished run; it holds and names that run.

- **Added**: shaping a story inside Span (`/shaping`). An agent interviews you with Example Mapping: rules, examples and at most three questions per turn, each fact marked with where it came from (prompt, answer, code path, product context). An accepted assumption becomes a `Supuesto`, never a rule. The turn fails if the agent changes the repository. Additions to `span/context/product.md` are written only when you accept them. A story with two outcomes asks for a split, and a story is sealed with its digest only when no question is open. A sealed story can be created in Jira, only in the backlog of the project's Kanban board, after a preview you confirm; when the backlog is off nothing is created. It can then start a run. The skill behind it is `harness/skills/user-story` (v2).

- **Fixed**: hardening of decisions after review. Only a refused `git commit` is a hook rejection; a failed `git add` or a cancelled run keeps its own reason. The words you type on a decision card always reach the agent, whatever option you pick. A question the build agent raised about the commit is answered by trying the commit, not by another agent run. A different rule is asked about even after another was answered. Reading the same story again after frame installed criteria asks nothing. One torn line in `decisions.jsonl` no longer strands a run, and an agent's words in a decision are one bounded line. An answer names the decision it is for, so a stale page cannot answer a newer one.

- **Added**: gates before the build. Frame now reads the repository's `AGENTS.md` and reports where the story asks for what a rule forbids; Span opens a decision with both sides quoted instead of letting build choose, and an answered conflict is not asked again. `stages.plan: auto|conditional|hold` (default `auto`) holds the plan frame proposes for a person: `hold` always, `conditional` only for a story weighed `deep`. The plan is reviewed as a decision, approving it does not run frame again, and revising it runs frame with your words. `merge` keeps its default of `auto`.

- **Added**: a run keeps what people decided. Answers that steer the build go to an append-only `decisions.jsonl` and reach the prompt of every stage with who, when and where, ahead of the story and behind the repository's hooks. A decision on the same problem supersedes the earlier one without erasing it, and each version of a stage note is logged, so a second note no longer erases the first. `Reload` keeps decisions; when the story that comes back is different, the run asks whether each decision still holds before frame or build applies it.

- **Added**: decisions. A run that cannot choose for itself now asks a structured question on its page: what happened, the evidence quoted, two to four options with what each one does, a recommendation and a box for your words. A repeated commit rejection opens one, and the build agent can open one by writing `.span/runs/<id>/decision.json` instead of asking in the chat, which Span used to read as a finished build. Answering (`POST /spans/{id}/decide`) resumes where the option says: build again with your words, retry the commit alone, or stop. `Resume` does nothing while one is open. No option skips a hook.

- **Fixed**: a commit the repository's hook rejects no longer loops. It is now a classified blocker (`commit-rejected`): the hook output, cleaned of colors, is kept on the run and carried into the next build prompt, and the same output twice makes the blocker non-retryable. Resuming then retries only the commit, without another agent run, until what the hook rejects changes. A rewind clears the blocker. Before, each resume ran the whole build again and hit the same hook, and the hook's text never reached the agent.

- **Added**: a run can be deleted from the desk's list, one at a time, after a second click. Only its record goes (`POST /spans/{id}/delete`); the branch, the pull request and any worktree stay. A run being driven, here or by another process, is refused.
- **Fixed**: the model selector showed only part of a CLI's models. It was a text field with a native suggestion list, which the browser filters by the text already in the field, so a saved model hid all the others. Each CLI now has a **Browse N models** list that always opens on the whole list, with a search and a count.

- **Added**: a **metrics** page (`/metrics`, linked from the desk) that reads the runs of the server: how many finished, stopped or are held, how many finished on the first try, per stage the advances, holds, stops and the median and p90 time, which CLI and model ran how many stages and how they ended, and the recent runs. Times run from the previous seal, so they include waiting on a person. Cost and tokens are not shown because runs do not record them.

- **Fixed**: an agent or model picked on the desk while a run was going was ignored, because `span.yaml` was read once when the run's process started and the run kept the default. Each stage now reads it again, and keeps the policy it started with when the file cannot be read at that moment.

- **Added**: every agent stage records the CLI and model it ran with (`agent.run` in the journal), and the run page shows them under **ran with**. A stage with no chosen model says so.

- **Added**: the desk opens with a **setup** band that shows what a first run still needs (folder, agent and model, Jira, first story), read from the real state rather than ticked by hand. The Jira form moved from the bottom of the page into its step, with labelled fields and a link to create the API token. The band can be hidden and shown again.

- **Changed**: the access token for a remote server moved from the top of the desk to **Settings**, with an explanation of when it is needed. A server that answers 401 now opens Settings and says so, instead of failing with "the response was not JSON". Closing the Jira session is in Settings too.

- **Fixed**: in a folder of several repositories, the agent and model picked on the desk were saved in the folder's `span.yaml`, but each repository runs with its own, written with `agent: any`, so the run ignored them (a story ran on `cursor-agent` although `pi` was chosen). A repository now takes the folder's agent and models for whatever it leaves unset; its own choices still win, and a run started in the repository itself is unchanged.

- **Fixed**: when `qa` reused the passing result of `prove` and the criteria were still unverified, the hold said only "go test ./... already passed on this commit ... it was not run again" and hid the real cause. It now keeps the gate's own reason, for example "3 of 3 criteria have no test declaration".

- **Fixed**: with parallel runs on one repository, a run could be held with "the agent changed the repository structure ... packed-refs" just because git repacked refs or another run added a branch or worktree. The pin now compares the values of the branches nobody has checked out, so those are tolerated, while an agent moving a branch or editing `packed-refs` is still caught.

- **Fixed**: the conflict phase could not fetch the base from a private origin on macOS, because it switched off the system git config that holds the keychain credential helper. Only the fetch keeps it now.
- **Fixed**: right after a resolved merge commit was pushed, GitHub still called the change conflicting, so the run held with "merge conflict reported by the host, but origin/dev merges cleanly here". The merge is now retried for about half a minute in that case.
- **Fixed**: a run whose process was killed looked alive forever and `resume` refused it ("this run is not paused"). It is now shown as interrupted, with a reason, and can be resumed.
- **Fixed**: an agent left running by a killed Span kept editing the tree. The next run of that tree ends it first, after checking the pid still names the agent.
- **Fixed**: the `agent:` line of `span.yaml` was validated and shown but never used, so `agent: claude` still ran on the first ready CLI. A per-stage choice still wins; the policy is now the fallback.
- **Fixed**: acceptance criterion ids (`AC-1`) were read as a Jira key and became the branch name (`feat/AC-1-...`). A real key such as `SAL-3` is still found.
- **Fixed**: the frame prompt asked for `claims` without saying what they are, so a simple story came back with none and the run held with no way forward. The prompt now explains them and the hold says what to do.
- **Fixed**: `.atl/` (the agent tooling's skill registry) was committed into every pull request of a project that does not ignore it. It is now left uncommitted like other caches.
- **Added**: `span run --branch <name>` runs in its own worktree when another run holds the checkout, instead of holding. Without `--branch` it refuses and says to pass one.
- **Added**: `span serve --max-parallel N` limits how many runs one server drives at once, so a burst of stories does not exhaust the agent CLI quota. Default 0 is no limit.
- **Fixed**: runs in parallel worktrees lost each other's lessons. The lesson book now lives in the project checkout, not in the run's tree, and each write re-reads it under a lock. A test now creates 12 worktrees at once to pin that git absorbs simultaneous starts.
- **Added**: a run journal, `events.jsonl`, numbered and hash-chained, with every stage transition and every action a person took on the page. `GET /spans/<id>/events` serves it and the Audit panel lists the human actions and warns when the chain is broken. Typed text is never stored, only its length.
- **Added**: `limits.stageTimeout` in `span.yaml` stops an agent call (frame, build or inspect) that runs past it and holds the stage, without spending a repair. Absent means no limit. Spend is not limited: Span does not read cost from the CLIs.
- **Documented**: `span serve` reads `.span/runs` relative to the folder it starts in, not to a workspace, unlike `run` and `resume`. The flag help and USAGE now say so.
- **Fixed**: commands could not express a quoted argument or an environment variable. `pytest -k "a and b"` is now one argument, and `CI=1 pnpm test` runs with `CI=1` set for that command. Commands without quotes or a leading assignment run as before. There is still no shell, so `cd web && npm test` is written `npm --prefix web test`.
- **Fixed**: the commit took whatever the agent left in the tree. It now leaves build output and caches (`__pycache__`, `*.pyc`, `node_modules`, `.DS_Store`) uncommitted, and holds the run, committing nothing, when a staged file looks like a secret (an `.env`, a key file, or an added line shaped like an AWS key, a private key, a GitHub token or a quoted credential). `commit.allow` in `span.yaml` lets a reviewed path through.
- **Added**: the Implementation tab opens with a report: a risk verdict, every risk Span detects (size, sensitive paths, dependencies, committed build output, missing tests, secret-shaped strings, repeated inspect returns), what the story asked, the decisions and risks the agent recorded, the checks that ran, and what could not be checked. The audit trail and the raw transcript are below it, closed. `GET /spans/<id>/feature` serves the feature document.
- **Changed**: build is asked to write `Decision:` and `Risk:` lines in the feature document log, which the report shows as assumed or reported by the agent.
- **Fixed**: restarting a run from a stage kept the commit and the change link of the earlier attempt. The run now reads the commit the branch is on when it continues, and a restart before open drops the old change link. The branch and working tree are never reset.
- **Changed**: the Ledger tab groups records into rounds (a new round starts when a stage repeats), with a verdict icon, short copyable commit and digest chips, the pull request as `PR #n`, and each command as a terminal line that shows its output when it fails.
- **Changed**: the Implementation tab shows the patch as a code diff: one card per file with its status, `+n −n` counts and a change bar, hunks with line numbers on both sides, and the files a cut patch did not reach listed with their counts.
- **Fixed**: when inspect sent a change back to build, build was never told why: it rebuilt without the finding, so the same problem could come back until the third block held the run. The finding now opens the next build prompt ("Inspect sent this change back") and is cleared when inspect passes.
- **Changed**: resuming a run held at `inspect cap:` gives build another round with the finding and restarts the count of blocks, instead of re-running inspect to the same verdict. Each extra round still needs a person to resume.

- **Added**: one model per CLI. `models:` in `span.yaml` maps a CLI id to a model, and Span passes it as `--model <name>` whenever that CLI runs; a CLI with no entry keeps the model Gentle AI configured. The desk shows a model field per CLI under the Agent picker, with suggestions from `cursor-agent --list-models` and `pi --list-models`, the aliases `opus`, `sonnet` and `haiku` for Claude, and a typed name for Codex. The page says Gentle AI and its configuration are required, and refuses a model for a CLI that is not ready. A name must be letters, digits and `. _ : / @ + -`, never start with a dash, and is checked on load, on save and before the CLI starts. New: `GET /agent/models`, `POST /agent/model`, and `models` in `GET /agent`.

- **Fixed**: `span resume <id>` without `--spans` looked for the run in an empty path and resumed an isolated run in the project checkout, where git refused its branch. It now reads `.span/runs` of the workspace and resumes in the run's worktree.
- **Fixed**: a repository whose `.gitignore` already covers `.span` or `span.yaml` stopped every run at its first commit, because `git add` exits 1 when an excluded path is ignored. Those excludes are now left out when the path is ignored.
- **Fixed**: `codex exec` was started with `--sandbox workspace-write --approve-for-me`, which codex 0.170 rejects as conflicting. `--approve-for-me` already implies that sandbox.

- **Changed**: the commit made when a conflict with the base is resolved reads `merge: bring <base> into <branch> (resolve conflicts)`, a conventional commit subject.
- **Fixed**: the merge stage closed a run as merged when its change had been merged into another branch (a change meant for `dev` merged into `main`). It now compares the branch the change targets with the run's base, before merging and when the change is already merged, and holds naming both; approving the merge stage goes on. Approving a change still open takes its target as the run's base. Only a host that reports the target is checked.
- **Fixed**: every run in a project shared the `feature:` of `span.yaml`, which quickstart wrote once from the first story, so parallel runs wrote the same `odd/tasks/<feature>.md` in their branches and opened pull requests with one title, and their merges conflicted. A run now takes a feature unique to its branch name, recorded in the cursor and kept on resume (an older cursor reads it from its branch): `feat/x` is `x`, `fix/x` is `fix-x`, `hotfix/x` is `hotfix-x`; a name that had to be lowercased or slugged gets six hex digits of its SHA-1, and a run on `dev`, `main` or a detached `HEAD` is named by its run id. It names the feature document `odd/tasks/<feature>.md` and the commit `feat(<feature>): span <id>`. The pull request title is the story's first line, joined with the next one when it is only a story key, and gh gets it as `--title=<t>` and the brief as `--body=<b>`, so neither can be read as a flag.
- **Changed**: `span.yaml` is optional. A run, resume, wake, or isolated launch without it uses the policy quickstart would write, without writing it; a file that exists but does not load, or a `--policy <path>` that does not exist, is still an error. A launch from the desk or `./span quickstart` in a free checkout still writes `span.yaml` when it is missing, now without `feature:`. An old `feature:` line is ignored and no longer validated. Choosing an agent on the desk creates `span.yaml` (mode 0644) with that one line, only in a git repository or a folder with `.span/`.
- **Fixed**: pull requests were opened without `--base`, so GitHub sent every change to the default branch (`main`) whatever branch the run was cut from, and a change landed there. Open now always runs `gh pr create --base=<base> --head=<branch>` with the run's base, and holds instead when the run has no base or its base is its own branch.
- **Added**: a base can be any branch. `--base` on `quickstart` and `run`, the desk's **Base branch** field (suggestions from the new `GET /branches?path=`), or `base:` in `span.yaml` choose where the branch starts and where its pull request goes; `dev` for `feat/`/`fix/` and `master` for `hotfix/` remain the defaults. A `base:` line applies to `feat/` and `fix/` only and never makes a story a hotfix. Stacked work starts from another feature branch. The span page shows the branch and its base.
- **Security**: a base is refused before git or gh sees it unless it is a branch name: not an option (`--upload-pack=...`, `--repo=...`), `HEAD`, a commit or padded with spaces. Every git call that takes a ref puts it after `--` or as a full `refs/...` name, and gh gets `--base=<x>` as one argument.
- **Fixed**: the base is fetched from `origin` before every new branch, and a new branch is cut from `origin/<base>` when origin has it, so a stale local base no longer decides where work starts. The local base branch is never moved; offline, the local branch is used.
- **Fixed**: the base must exist on `origin` (a local branch when there is no remote). It is checked before the first stage and again before the push at open; otherwise the run holds with "base branch <x> does not exist on origin; push it or choose another base". Tags, commits and local-only branches no longer pass.
- **Fixed**: an open pull request on another base was reused silently. Open now checks every open pull request for the branch, reuses one on the run's base, and otherwise holds naming each with the `gh pr edit <n> --base <base>` to run; it never edits a pull request itself.
- **Fixed**: a base deleted on origin mid-run counted as present (its stale `origin/<base>` ref decided), so the run pushed and `gh pr create` failed. The open-stage check now asks origin with `git ls-remote --exit-code`, drops the stale ref when origin says the branch is gone, and keeps the known refs only when origin cannot be reached.
- **Changed**: `span run --branch X` without `--worktree` used to ignore the branch; it is now the run's branch, checked out from the base when new. Without `--branch`, the checked-out branch's prefix chooses the default base, so a run on `hotfix/...` opens into `master`.
- **Security**: `gh pr view` and `gh pr merge` only take an http(s) change URL, after `--`; the bare name `HEAD` is never a valid branch name.
- **Changed**: `span run` without `--base` used to open into GitHub's default branch. It now opens into `base:` from `span.yaml`, else `dev` (`master` for `--branch hotfix/...`), holds before the first stage when that base is missing or is the checked-out branch, and records the base, so the diff focus compares against it.
- **Fixed**: a stage held by its mode (`merge: hold`, `open: hold`, a promote environment in `hold`) could never be released: the page offered "Fix and retry", which reached the same hold again. The page now offers an approval (`POST /spans/{id}/approve`), bound to the commit it showed and spent when the stage advances.
- **Fixed**: `span.yaml` was staged into the story's branch by the commit, so a checkout of another branch lost it and a run recorded without a project could not be resumed (`open .../span.yaml: no such file`).

### Merge conflicts are resolved on cards

- **Detected before the merge, without touching the tree.** The merge stage runs `git
  merge-tree --write-tree HEAD origin/<base>` after fetching the base (single-branch clones
  included). A clean base is left to the host exactly as before: no merge commit, no extra
  prove. No base, no fetch, or a git older than 2.38 skips the check and says so. A `gh pr
  merge` refused for conflicts (read from gh's stderr only) is classified as a conflict, never
  as `merge outcome unknown`; branch policy, required checks and reviews stay plain failures.
- **Any conflict.** Content, add/add, modify/delete, rename/rename, rename/delete, mode,
  binary, lockfiles, generated files, and type conflicts (file against symlink or directory,
  submodules), which keep their real path and mode. The build agent groups the files and
  proposes 2 to 4 options per group; span computes each option's diff from the bytes.
- **Span's risk, not the agent's.** `combine` and `keep` can be low, `ours` is at least
  medium, `theirs`, `delete` and `regenerate` are always high.
- **Nothing written without a choice, nothing published without prove.** The run holds with
  `conflict: choose how to resolve`. Choose per group, give the agent a hint, or abort
  (`git merge --abort`, with tracked leftovers put back). Applying stages through git itself,
  commits the merge and sends the run back to `prove`; the merge commit is pushed only right
  before the host merge, once prove, QA and inspect passed on it. At most three resolutions
  per run.
- **The checkout stays honest.** What the agent or a regenerate command changes is put back:
  files, the index, commits, resets, branch checkouts, the merge state, every ref, hooks,
  config and `.git/info`, the git directory first and without running git, then with hardened
  git commands (no hooks, fsmonitor, pager or `ext::`) and never through a planted symlink;
  ignored files are named, never deleted. The merge commit runs no hooks and is accepted only
  with the run's head and the base as its parents. No resolution writes or deletes through a
  symlink, including a parent that becomes one while the choice is applied.
- **A pinned repository.** The conflict phase pins `.git` and its git directories, checks their
  shape without git before running git again, and fails closed (no git, no abort) when the
  agent redirected or replaced them. Every git command span runs, ordinary commits and pushes
  included, is hardened: no fsmonitor, pager, `ext::` transport or submodule recursion. Repository
  hooks are off only during the conflict phase; span's own commits and pushes still run them.
- **Behind is not unknown.** A host refusal because the change is behind its base holds with
  its own reason; span does not update the change.
- **Regenerate, never on its own.** Lockfiles and generated files can offer a `regenerate`
  command from an allowlist of package managers and build tools, shown on the card and run
  without a shell only after it is chosen.
- **Policy.** `stages.conflict: hold|auto`, default `hold`. `auto` applies the first options
  only when span's risk for every group is low.
- **Routes.** `POST /spans/<id>/conflict/choose`, `/hint` and `/abort`; the cursor carries
  `conflict`, `resolutions` and `unpushed`, and the socket sends `conflict` frames.
### The desk survives a dropped socket, lost frames, a render crash and a failing endpoint

- **Reconnect with backoff.** The span page reopens a closed socket after 0.5 s, doubling to
  a 10 s cap with jitter, and resyncs from the replay that starts every connection. The
  backoff resets only after 5 s of a healthy connection, so a failing server is not hammered.
- **Numbered frames.** The hub stamps every live frame with `seq`, one counter per run, and
  the replay carries the `seq` it covers. The page drops frames at or below it and resyncs
  on a gap (at once for the first gap, with the backoff for the next ones within 5 s). The
  replay is sent even when the run cannot be loaded, without a span but with the
  transcript tail: the page takes the tail, keeps its baseline unless the server
  restarted, and reloads the run.
- **No repeated transcript lines.** Transcript frames carry `start` and `offset`, their
  byte range in `transcript.log`, and the replay carries the size its tail ends at.
  Flushes publish in take order. The server cuts, per connection, the lines of a flush
  the replay tail already holds and still sends the frame, so seq has no hole.
- **Write failures.** A short or failed transcript write sends only the lines written
  whole; the agent is not stopped, and `Close` reports the error.
- **No silent drops.** A subscriber whose 32-frame buffer is full is cut, and a socket
  write has a 10 s deadline: the socket ends, the page reconnects and replays, instead of
  missing frames for good.
- **Token redaction.** The replay and the live frames have `SPAN_TOKEN` replaced inside
  their string values (keys and the `type`, `stage` and `verdict` fields untouched,
  JSON-escaped tokens found); a token under 8 characters is not redacted. `SPAN_TOKEN` joins the secrets the transcript redacts.
- **Error boundary.** A render fault shows the error with **Try again** and **Reload page**
  instead of a blank app; each page has its own boundary, reset when the route changes.
- **Partial loads.** The span page loads the run, the implementation and the acceptance
  independently (`Promise.allSettled`); only an unreadable run is an error, and an older
  acceptance reply never overwrites a newer one. **Find repos** keeps the repositories
  when Jira fails and the reverse. A malformed live frame is ignored.

### Repairs prove only what the change can affect

- **A focused band from the diff.** When neither the criteria nor `prove.focused` name one
  and a baseline was recorded, prove derives it from `git diff <base>...HEAD`: `go test` runs the changed packages and
  every package that imports them, test-only imports included; `vitest` runs
  `related --run` and `jest` runs `--findRelatedTests` on the changed files. Anything it
  cannot reason about (a deleted or renamed path, `go.mod`, a `.md` inside a package, config
  files, lockfiles, assets, `-args`, more than 200 files, an unknown runner, Python, no
  baseline) keeps the wide band deciding as before.
- **The wide band still guards.** It runs once per commit after the focused band passes, and
  a wide failure the base commit did not have blocks and spends a repair. The fingerprint
  ignores the narrowed package list, so the same failure twice is still `no progress`.
- **Off switch.** `prove.diff: false` turns the derivation off.

### A second Ctrl-C ends every command Span started

- **Graceful first, forced second.** The first interrupt still cancels and gives each command
  its grace period. A second one kills every tracked process tree at once and exits with 130,
  so an agent or test runner cannot keep editing the tree after Span is gone. Before, the
  second Ctrl-C killed Span and left them running.
- **Windows builds again.** The process check moved to `proc.Alive`, which has a Windows
  implementation; `internal/agent` no longer calls `syscall.Kill` directly.

### Parallel stories run side by side instead of queueing

- **The lock follows the tree.** A second story launched from the page while a checkout is
  held no longer ends in a hold: it gets its own git worktree under `.span/worktrees/` and
  starts at once. Nothing is written into the busy checkout. A free checkout is still edited
  in place, and the CLI releases the checkout as soon as its run has a worktree, so the next
  story is not blocked for the whole run.
- **`prove.prepare`.** A command, for example `pnpm install --frozen-lockfile`, that runs once
  in a run's own worktree before its baseline and first build. It never runs in your checkout.
- **No baseline on an unprepared tree.** If `prepare` fails, or a worktree has a `package.json`
  and no `node_modules` and no `prepare`, no baseline is recorded and the transcript says why.
  Otherwise the environment would look broken on the base commit and every later failure
  would be excused.

### A failure the base commit already had does not spend a repair

- **Baseline.** Before the first build, the run executes once, on the base commit, the
  `fast`, `acceptance`, and `qa.command` lines this story would use, and stores what failed in
  `.span/runs/<id>/baseline.json`: per command, the exit code and the failure lines as a
  multiset. Only colors, parenthesised durations, and the `go test` package timing column are
  removed; values inside messages are kept. `go test` output, with or without `-v`, is read
  per test and package: every line a failing test printed is included, a passing test's log
  is not. A package with `[build failed]` or `[setup failed]` is never excused. Focused commands are not
  recorded: they depend on the diff. A checkout with uncommitted changes gets no baseline,
  and the frame prompt now says not to edit files.
- **Judged as fail-to-pass and pass-to-pass.** A failing command is excused only when it
  also failed on the base commit and every failure line it prints now was already there, at
  least as many times. It is kept on the statement with `preexisting: true`, the reason
  counts it, and it never reaches the repair loop or the next build prompt. One new line, no
  comparable line, an output cut at the capture limit (`prove.Output.Truncated`) on either
  side, or no record for that exact command fails exactly as before.
- **QA.** An excused QA exit is judged as exit 0: without a per-test report the criteria pass
  on it; with one, each criterion still decides. An inconclusive result still wins.
- The baseline survives rewind and resume. A run already past build gets none and is judged
  as before. A command that does not start never holds the run; a cancelled baseline stops
  the run before the build agent starts.
- **Cost:** one extra run of those commands per run. `prove.baseline: false` turns it off.

### One driver per run, one run per checkout, one run per click

- **Run lock.** `Resume`, `Continue`, `Reload`, and `Rewind` take a non-blocking `flock` on
  `.span/runs/<id>/lock`. `serve` plus `span resume` on one run, or two `serve` processes,
  no longer race on `cursor.json`; the second is refused with the holder's pid. The kernel
  frees the lock when the process dies, so a crash leaves nothing to clean up.
- **Checkout lock.** A run takes `<workspace>/.span/workspace.lock` when work starts. A
  second run in the same checkout holds with `another run is active in this checkout`
  instead of checking out its branch under the first and committing its files. Resume it
  from the page once the other run ends. `beginOne` refuses before writing anything.
- **Double submit.** `POST /quickstart` starts one run for identical submissions inside
  10 s, or for one `Idempotency-Key` inside 10 min. A refused launch is not remembered, so
  a retry after fixing the cause works.
- **Every repo's run is reported.** The response keeps `id` and `stage` (the first run)
  and adds `runs: [{id, stage, repo}]`. If repo N fails to start, the runs already started
  are returned with a note instead of being dropped.
- A busy run or checkout answers `409 busy` with the holder named, and a wake from the page
  is refused up front when `span resume` holds the run, so answers are not silently lost.
- If repo N cannot start, the other repos still do. The response sets `partial: true`, is
  not remembered by the double-submit window, and lists what failed in `notes`.
- A filesystem without `flock` (some network mounts) runs unlocked instead of refusing.
- **The checkout is taken before anything is written into it.** `beginOne` claims
  `.span/workspace.lock` first, then configures the project, and hands the claim to the run
  (`Options.HeldWorkspace`). Before, two launches could both pass a check and the second
  rewrote `span.yaml` and the brief under the run that was starting.
- **A resumed run drops the "checkout is busy" reason** instead of showing it while it runs.
- **`<workspace>/.span` ignores itself** whatever the state root is, so the lock files no
  longer show up as untracked in the project.
- **A reused `Idempotency-Key` with another story is refused** (`422 idempotency_mismatch`)
  instead of replaying the old run. The same key with the same story still replays it.
- **The desk shows every run a submission started.** With several repos, or a partial start,
  it stays on the desk and lists each run with its repo and what failed to start. A run held
  because the checkout was taken says "Resume when the other run ends".
- Windows has no `flock` in the standard library, so the two locks are not enforced there.

### Stop ends the whole process tree, and the local server refuses other sites

- **Stop works from the first frame.** A run started from the page now registers its stop
  handle through `live.Hub.Fly`, the same path a woken run uses. Before, Stop answered
  "nothing is running this span" until the run had held once.
- **Cancel reaches the grandchildren.** `proc.Tame` puts every agent, check, and release
  command in its own process group. Cancel sends SIGTERM to the group and SIGKILL after
  `proc.Grace` (5 s); `Wait` is bounded so an orphan holding the pipes cannot hang it.
- **Ctrl-C still stops everything.** Because those groups no longer share the terminal's,
  `run`, `resume`, and `serve` catch SIGINT/SIGTERM and cancel their flights first. A
  second Ctrl-C kills the process at once.
- **No cross-site POST.** The server wraps its routes in `http.CrossOriginProtection`, so a
  page on another site cannot start an agent on `127.0.0.1`. Without `SPAN_TOKEN`, `serve`
  also refuses any `Host` that is not `localhost` or a loopback IP (DNS rebinding). The
  token is compared in constant time.

### A failing check returns to build with its evidence

The engine no longer throws a failing check's output away. `adapt.Exec` captures both
streams (the last 1 MiB), writes the whole capture to `.span/runs/<id>/iter/<n>/logs/`,
and keeps a 4 KiB tail on the statement. The next build prompt carries the command, the
exit code, the tail, the log path, and the attempt counter.

`prove` and `qa` share one repair edge (`engine.repair`): a failure returns to `build`,
not `frame`, and `qa` no longer holds with no way out. Three stops bound the loop:

- `no progress`: the same failure fingerprint twice in a row. The fingerprint is the
  command plus the lines that name what broke, computed with no model.
- `inconclusive`: the same command passed and failed on one commit, so the result is not
  attributable to the change.
- `iteration cap`: `repair.maxAttempts`, 1 to 8, default 3. There is no unlimited mode.

`Cursor.repairs` is the durable ledger of attempts, written before the next build starts.

### A process exit no longer marks every criterion failed

`qa.Judge` is now a table over evidence. An id is `fail` only when a per-test report names
the test that ran and failed. `qa.report` accepts JUnit XML or Vitest/Jest JSON; with no
path set, Span looks in `test-results/junit.xml`, `junit.xml`, `test-results/vitest.json`,
`test-results/results.json`, `test-results.json`, and `report.json`. A report older than
the command is ignored.

Without a report, a zero exit marks declared ids `pass` and a non-zero exit marks them
`unverified`. The previous behavior — 22 criteria painted red because one process exited
1 — is gone, and a test pins it.

### QA does not repeat the fast suite

When `prove` already ran that exact command on this commit in a clean tree, the gate reads
that result and checks only the declarations. A dirty tree or a different commit runs it
again. The gate records `evidence` as `prove`, `junit`, `vitest-json`, or `exit-only`.

### Four agents, one registry, and a picker on the page

Cursor, Claude, Codex, and Pi are first-class. `internal/agent/registry.go` is a single
table: id, label, binary, headless arguments, and the marker that proves that harness has
Gentle AI. Detection, selection, invocation, the policy check, and the page all read it,
so adding an agent no longer means editing four switches.

- Pi runs as `pi --print --approve`: one shot, and project-local files trusted because
  nobody is present to answer a prompt.
- `agent:` accepts the id, the legacy binary name (`cursor-agent`), `auto`, and `any`.
  `Validate` rejects anything else and names the allowed values.
- `GET /agent?path=<folder>` and `POST /agent` back an **Agent** picker on the desk. It
  lists all four with the reason each one cannot run, and saving rewrites the one
  `agent:` line in `span.yaml`, comments intact, after validating the result.
- A requested agent that cannot run now says why: `<binary> is not on PATH` or
  `<Label> does not have Gentle AI installed`.

### Parallel runs are isolated in git worktrees

`internal/worktree` holds the whole surface Span uses — `add` (new or existing branch),
`list --porcelain`, `remove --force`, `prune` — and it is implemented, not inferred. `span
run --branch <name> --worktree` and `quickstart` when it derives a branch check the run out
at `<repo>/.span/worktrees/<branch>`; the state directory and `span.yaml` stay in the
repository, and the shared checkout is never switched. Reusing a path lands on the same
tree, and `remove` keeps the branch.

A run in a worktree is recorded as such (`cursor.worktree`) and the build prompt states the
rules: the branch is already checked out, do not switch, do not stash, `Span commits`.

### A commit belongs to the person the checkout is configured with

`adapt.Git` forced `GIT_AUTHOR_NAME=Span` and `GIT_COMMITTER_NAME=Span` on every git
invocation, so every commit was attributed to a fictional identity. The overrides are gone:
the author and committer are the configured `user.name` and `user.email`, nothing is added
as a co-author, and the message still names the session (`feat(<feature>): span <id>`) so
traceability does not depend on authorship.

### The flow adapts to the weight of the story

`run.weight` is `light`, `standard`, or `deep`, derived from the story unless declared:
criteria count and whether the handoff is a design file. A fix earns two repairs and skips
the whole suite; a module with twenty criteria and a design handoff earns six repairs and
the wide suite once per commit. The weight is read as the run walks, so criteria installed
by frame count. A prove pass is never left with no command: a light story with nothing to
focus on falls back to the whole suite.

### Restart from a stage, and stop what is running

**Restart from a stage** rewinds a run to any stage that does work, with an instruction that
stage reads when it starts. The cursor moves there, the iteration goes up by one so the
earlier attempt stays on disk, and the repair ledger, `wideSHA`, the agent block, and open
questions are cleared: a deliberate restart gets its own budget, which is why
`repair.maxAttempts` now counts repairs rather than iterations (`Cursor.Repairs` is the
ledger, cleared by a restart). A restart refuses to run beside a live stage.

**Stop now** cancels the flight. `live.Hub` keeps the cancel handle for each run that the
server launched, `POST /spans/{id}/stop` fires it, and the engine's `run` wrapper turns the
cancelled loop into a hold with the reason, so a stopped run is never left looking idle.

### The check runs the story's tests, not the whole repository

The band is scoped to the test files that declare this story's acceptance criteria, a map
Span already built for the QA gate. It is derived from the wide command (`npm test` becomes
`npm test -- <files>`, and the same for vitest, jest, pytest, and playwright), so a project
that configures nothing still gets its own tests. `prove.focused` with `{files}` overrides
the derivation, and an unknown runner keeps the wide band deciding. When a focused band
is configured it blocks and the wide `fast` list only reports, so a failure in another
module cannot spend a repair attempt or paint the criteria. Without `focused`, behavior is
unchanged.

The wide suite runs once per commit (`Cursor.wideSHA`): the same bytes cannot produce a
different answer, so a repair that commits again pays for it and one that does not, doesn't.

Two defects found while doing it:

- `qa.testFile` did not recognize `*.test.tsx` (the jest and vitest convention), only
  `*.spec.*` and `*_test.*`. A story whose declarations live in `statement.test.tsx`
  reported zero declarations.
- A wide-suite failure is recorded with its own band, so the log and the page can show it
  without it being the verdict.

### The agent can be chosen per stage, and the flow can be paused for it

On a started span the ledger tab offers **Agent for a stage of this run**: frame, build,
or inspect, and one of the four CLIs or the policy default. The choice is written to
`.span/runs/<id>/agents.json` and read at each stage boundary, so it applies the next time
that stage starts. Resolution order per stage: the run's choice, then `agent:` from the
policy, then the first ready CLI.

**Pause after this stage** writes `.span/runs/<id>/pause`. The runner consumes it at the
next stage boundary and holds with `paused before <stage>`, which is the moment a person
needs to change the model. Resume discards a pause written while the run was already
stopped.

Both requests are files, not cursor fields, because the cursor belongs to the runner: a
cursor written by the page would be erased by the runner's next save. `POST
/spans/{id}/agent` and `POST /spans/{id}/pause` back the controls, and the snapshot
carries `stageAgents`.

Fixed while doing it: the page offered a `Resume` button on a run that was still running.

### An agent that runs out of quota or credentials is named

`agent.Classify` reads the CLI's own output against a curated phrase list and returns a
typed `*agent.Blocked`. The engine records `Cursor.agentBlock` with the kind (`quota` or
`credentials`), the CLI, and the matching line, then holds with the action that fixes it:
resume after the limit resets or switch CLI, or log in. No model, no extra process. An
ordinary failure that happens to print a status code stays an ordinary failure.

### The page shows the evidence and always offers an action

A held stage renders the failing command, its exit code, the output tail in a monospace
block with scroll, the attempt counter, a sentence when the result is inconclusive, and
the log path. Every hold offers exactly one action: `Fix and retry`, `Re-verify`,
`Answer and continue`, or `Resume`. A blocked agent gets its own banner above it.

### Files

- `internal/adapt/adapt.go`: `Exec.Run` returns `prove.Output`, `OutputCap`, `tailBuffer`.
- `internal/prove/prove.go`: `Output`, `Checker`, `Fingerprint`, `Report.Fingerprint`.
- `internal/qa/qa.go`, `internal/qa/report.go`: the `Judge` table, `Outcomes`, `Find`, JUnit
  and JSON parsing, `Gate.Evidence` and `Gate.Report`.
- `internal/statement/statement.go`: `Command.Output/LogPath/Fingerprint`,
  `Statement.Fingerprint/Inconclusive/Cap`, `Tail`, `Signature`.
- `internal/engine/engine.go`: `Cursor.Repairs`, `Cursor.AgentBlock`, `repair`,
  `failurePacket`, `agentBlocked`, QA evidence reuse, shared `stamp`/`writeLog`.
- `internal/agent/limit.go`: `Classify`, `Blocked`, `AsBlocked`, `tailOutput`.
- `internal/qa/qa.go`: `Scope`, and `.test.tsx` recognized as a test file.
- `internal/prove/prove.go`: `Plan`, `DeriveFocus`, a blocking focused band, a reporting wide band.
- `internal/agent/registry.go`: `Spec`, `Specs`, `Find`, `Known`, `Report`, `Available`, `Home`.
- `internal/engine/agents.go`: `AgentStages`, `UsesAgent`, `ReadStageAgents`, `SetStageAgent`, `RequestPause`, `pick`.
- `internal/engine/rewind.go`: `Rewind`, and the cursor file helpers it shares.
- `internal/policy/weight.go`: `Derive`, `RepairCapFor`, `WideOn`.
- `internal/worktree/worktree.go`: `Add`, `List`, `At`, `Remove`, `Prune`, `Path`.
- `internal/adapt/adapt.go`: `IsWorktree`, `Git`.
- `internal/live/live.go`: `WatchStop`, `Stop`.
- `web/src/components/rewind/Rewind.tsx`.
- `web/src/components/stage-agent/StageAgent.tsx`, `web/src/lib/stage-agents.ts`.
- `internal/serve/agentcfg.go`: `GET /agent`, `POST /agent`.
- `web/src/components/agent-picker/AgentPicker.tsx`.
- `internal/policy/policy.go`: `repair.maxAttempts`, `qa.report`.
- `web/src/lib/failure.ts`, `web/src/lib/agent-block.ts`,
  `web/src/components/failure/FailureCard.tsx`, `web/src/pages/SpanPage.tsx`.
- `USAGE.md`, `README.md`, `span.example.yaml`.
