# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Orchestra is a Go CLI ("local AI coding assistant core") that lets an LLM read a project, plan edits, and apply them safely. The primary protocol surface is **JSON-RPC 2.0 over stdio** (LSP-style framing); a CLI wraps it. See `docs/PROTOCOL.md` for the wire contract and `.cursor/rules/projectrules.mdc` for hard architectural constraints.

The v0.2 → vNext move is finished. Application code lives under `internal/`; three sub-modules are importable on their own: `llm` (provider clients), `patch` (`patches`, `ops`, `resolver`, `applier`, `fsutil`) and `protocol` (`jsonrpc`, `schema`, versions). Old docs that mention `pkg/cli`, `internal/context`, `internal/gitutil`, `internal/patches` or `internal/applier` predate that move — the paths above are authoritative.

## Build & test

```bash
# Build
go build -o orchestra ./cmd/orchestra        # produces orchestra(.exe)

# Vet + tests (matches CI: ubuntu + windows)
go vet ./...
go test ./...
go test -race ./...                          # Linux/macOS or Windows w/ cgo
go test -race -count=50 ./protocol/jsonrpc ./internal/core   # stress

# Single package / single test
go test ./internal/agent -run TestAgent_Run -v
go test ./protocol/jsonrpc -race -run TestServer -count=10

# Real-LLM E2E (NOT in CI — gated by env var)
$env:ORCH_E2E_LLM = "1"                      # PowerShell
go test ./tests/e2e_real_llm -v -run TestRealLLMMinimalFlow -count=1
# Optional overrides: ORCH_E2E_LLM_API_BASE, ORCH_E2E_LLM_API_KEY, ORCH_E2E_LLM_MODEL
```

After a change to `protocol/wire` or `protocol/version.go`, regenerate the clients' copies of the contract and the web bundle that embeds them — the drift tests and `check-web.mjs` fail in CI otherwise:

```bash
go generate ./protocol/wire                  # wire.schema.json, ui/vscode/src/protocol/wire.generated.ts, ui/web/src/01-wire.generated.js
node ui/web/scripts/bundle-web.mjs           # ui/web/static (embedded into the binary)
node ui/web/scripts/check-web.mjs
```

Lint (all four modules; linters and exclusions in `.golangci.yml`):

```bash
gofmt -l $(git ls-files '*.go')                                # must print nothing
golangci-lint run ./... ./llm/... ./patch/... ./protocol/...   # v2.12: unused, staticcheck, ineffassign
go run golang.org/x/vuln/cmd/govulncheck@v1.7.0 ./... ./llm/... ./patch/... ./protocol/...
go test ./tests/importrules/... -count=1                       # layering rules
```

CI (`.github/workflows/ci.yml`) runs vet + tests (with `-race`) on Linux and Windows, plus gofmt, golangci-lint and govulncheck on Linux — keep all of them green.

## Runtime / CLI

```bash
orchestra init                               # writes .orchestra.yml in cwd
orchestra core --workspace-root .            # JSON-RPC 2.0 over stdio
orchestra core --workspace-root . --http     # debug-only HTTP (loopback + token)
orchestra apply "..."                        # dry-run by default
orchestra apply --apply "..."                # write changes (creates .orchestra.bak)
orchestra apply --via-core "..."             # run agent inside subprocess core
orchestra apply --plan-only "..."            # plan only, no LLM-driven edits
orchestra apply --from-plan plan.json        # replay a saved plan with no LLM call
orchestra apply --resume last                # continue a run its core did not finish, from its checkpoint
orchestra apply --apply --allow-exec "..."   # allow exec.run (off by default)
orchestra apply --output-patch [path] "..."  # export unified .patch; do not write workspace
orchestra apply --profile fast|precision "..." # adaptive execution presets
orchestra apply --skill <name> "..."         # run apply with a file-based skill
orchestra apply --provider <name> "..."      # override LLM provider for the run
orchestra llm-ping                           # smoke-check the configured LLM
orchestra search "regex"                     # text search using project excludes
orchestra skills list|show <name>            # introspect file-based skills
orchestra mcp list-tools                     # list tools from configured MCP servers
orchestra check [--json] [--accept <id>]     # the project's problems from its code graph, no model
orchestra trust [--status|--revoke]          # trust this workspace's machine-level settings
```

`.orchestra.yml` (created by `init`) configures `project_root`, `exclude_dirs`, `llm.*`, `agent.profile`, `apply.output` / `apply.patch_dir`, `exec.*`, `retention.*` (how many session snapshots and exported patches are kept; `-1` lifts a bound), `telemetry.otlp_endpoint` (each turn as an OpenTelemetry trace, `internal/telemetry`; also `OTEL_EXPORTER_OTLP_ENDPOINT`), etc. — see `internal/config/config.go` for the full schema. `.orchestra/` is the per-project artifact dir (gitignored): `plan.json`, `diff.txt`, `last_run.jsonl`, `last_result.json`, `llm_log.jsonl`, `sessions/<id>.json` with its event log `sessions/<id>.events.jsonl` (rotated past 32 MB, one older generation kept; the store is pruned to `retention.sessions` on `session.start`), `runs/<run_id>.events.jsonl` (the newest 50 kept) and `runs/<run_id>.checkpoint.json` (what `agent.run resume` and `session.message resume` continue from: history, staged edits, task graph — `internal/checkpoint`; a session's turn records its session, and each side resumes only its own), plus debug discovery files. TUI pipeline audit: `docs/architecture/tui-pipeline.md`.

## Architecture (the bits that need multiple files to understand)

**Two patch layers — keep them separate.** This is the central abstraction:

- **External Patches** (`patch/patches`): the *flexible*, LLM-facing format. The agent only ever returns `final.patches` of type `file.search_replace`, `file.unified_diff`, or `file.write_atomic`. Each carries a `file_hash` (sha256) of the version the LLM read.
- **Internal Ops** (`patch/ops`): the *strict*, deterministic format that actually mutates disk — `file.replace_range`, `file.write_atomic`, `file.mkdir_all`. Coordinates are 0-based, end-exclusive. Every mutating op carries `conditions.file_hash` and the applier (`patch/applier`) re-checks before writing.
- `patch/resolver` is the bridge: `ResolveExternalPatches` turns external patches into internal ops by re-reading files and locating the search string via three-pass matching (exact → line-trimmed → indent-flexible). On ambiguity or no match it returns `AmbiguousMatch` / `StaleContent` errors that the agent loop feeds back as hints. The agent loop never emits internal ops directly.
- `applier.ApplyAnyOps` runs an `applyBatch` through its phases in order: `collect` (ops grouped by kind and canonical path, every path checked against the root), `plan` (the file after its ops, with `must_not_exist` and `file_hash`), `preview` (diffs and changed files, in path order), and — outside a dry run — `revalidate` (a file that drifted since it was planned is `StaleContent`), `applyMkdirs`, `writeBackups`, `writeFiles`. Nothing is written before every op has been checked.

**Agent loop** (`internal/agent/agent_run.go`, `Agent.Run`): system+user prompt → call `llm.Complete` with OpenAI-style tool defs (`internal/tools/registry.go`) → handle either `tool_call` (execute via `tools.Runner.Call`, append assistant+tool messages to history, loop) or `final` (resolve patches → `tools.FSApplyOps` with dry-run flag). `run` is the loop over a `turnLoop` whose methods are its phases: `prepareHistory` (retroactive prune, context-pressure notice, `compact` with its convergence guard, the agency inbox, the max-steps reminder), `modelStep` (the model call with overflow recovery), `toolStep`, `finalStep`, `invalidStep`, `finishOnMaxSteps`; `beginTurn` resets the per-turn state. A phase returns the history and says whether the turn ends there. Recoverable errors (`StaleContent`, `AmbiguousMatch`) feed compact hints back into history and the loop continues. Hard caps: `MaxSteps` (default 24), `MaxInvalidRetries` (3), `MaxFinalFailures` (6), `MaxDeniedToolRepeats` (2), `MaxToolErrorRepeats` (6), `LLMStepTimeout` (per step). `truncateMessages` keeps assistant+tool pairs together when shrinking history.

**Three execution modes for `apply`** (`internal/cli/apply.go`): `resolveApplyRun` reads the flags and the config into one `applyRun` (the checks that refuse a command live there), `runApply` picks the mode, and each mode — `runFromPlan`, `runViaCore`, `runPipeline`, `runDirect` — fills an `applyOutcome` that `report` prints and `writeApplyArtifacts` records, whatever the mode:
1. `direct` — runs a `core.Core` in the same process (`runApplyInProcess` → `Core.AgentRun`): the same launch `agent.run` gets over RPC, with the terminal as client (`core.Options{Config, ExecInDryRun}`, `AgentRunParams.AllowWeb/OnAgentEvent/UserImages`). Do not build `agent.Options` in the CLI.
2. `via-core` (`--via-core`) — spawns `orchestra core` as a subprocess and drives it via `protocol/jsonrpc` (`initialize` → `agent.run`). Use this when isolation matters; real-LLM E2E tests use it.
3. `from-plan` (`--from-plan`) — no LLM call; loads a saved `plan.json` and replays its `ops` through the same applier. Critical for deterministic re-application and for the stale-content E2E tests.

**Core / RPC** (`internal/core`, `protocol/jsonrpc`, `protocol`): `Core` owns `cfg`, `llmClient`, `tools.Runner`, `schema.Validator`. `RPCHandler` serves the methods of `rpcMethods` (`internal/core/rpc_methods.go`): one table entry per method, built by the generic `serve[P]` that decodes the params once for all of them; `TestRPCHandler_ServesExactlyTheWireMethods` holds the table to `wire.Methods()`. Add a method there, in `protocol/wire/methods.go` and in `docs/PROTOCOL.md`. Pre-`initialize`, only `core.health` and `initialize` are allowed (others return `NotInitialized`). `initialize` is idempotent for the same params and hard-fails on mismatched `protocol_version` / `ops_version` / `tools_version` / `project_root` / `project_id`. Versions live in `protocol/version.go` — bump them together when the contract changes and update `docs/PROTOCOL.md`.

**Modes and tools are data.** `internal/roles` holds one `roles.Spec` per mode (kind, prompt file, tool list, write policy, spawnability, default flows, model tier); config, the tool registry, the dispatcher, tasks and the phase gate all read it — a mode with no bespoke behaviour is its Spec plus its prompt file. `internal/toolspec` is the one table of tool metadata (parallel-safe, consent group, Lead allowlist, in-process). Both are import-free leaves so `internal/config` can validate against them.

**Composition root** (`internal/app`): the only place `agent.Options` are made (`TestAgentOptionsAreBuiltOnlyInApp`). `app.SettingsFrom(cfg)` resolves the config once; `app.TurnOptions` builds a top-level turn (the core's launch; the CLI goes through the core), `app.ChildOptions` every subagent (task children, the worker verifier, skills, workflow stages), `app.ClientFor` any named provider/model client with its fallback and router. New knobs go into `Settings`, not into a call site. **`app.RunChild` runs every child agent** (`TestChildAgentsAreBuiltOnlyInApp`): the task runner and `skillrun` hand it a `ChildRun` (client, options, goal, kind, events) and get a `ChildOutcome`. It runs the child on a layer of its own over the caller's view (`tools.ForkLayer`), commits the layer when the child succeeds and drops it when it fails, traces the child under its caller in `llm_log.jsonl`, contains a panic, and emits `child_started` / `child_done`. The task runner forks the layer at spawn and commits on its own terms (`CallerOwnsLayer`); the core builds only the turn. `app.CommitLayer` is the one commit with its conflict and cancellation rules.

**Two mechanisms for multi-step work.** Work the model shapes as it goes is `internal/tasks`; work in a fixed order is `internal/workflow`: a YAML graph of stages with loops (`loop_until_marker`, `on_marker: redo:<id>`, bounded by `max_attempts`, ended by `on_exhausted`), reviews (`verdict: true` reads accept/reject into a marker) and inputs filled from earlier stages (`{ID.output}`, `{ID.changes}`; an input whose references are all empty is dropped). A stage is a skill, and **`skillrun.Runner` runs every skill** — `skill_invoke`, `skill.invoke`, a stage (`InvokeStage` → `workflow.StageOutcome` with output, steps, patches, ops) — with one set of tools, model, budgets, hooks and usage. `internal/workflow/catalog` finds a workflow: the project's file, the user's, then the ones embedded in the binary. `apply --pipeline` is the embedded `pipeline` (Investigator → Coder → Critic, `catalog/builtin/`); its skills are found by the catalog alone, never by `skills.Discover`. A skill with `base: build` keeps the build agent's prompt and tools and puts its body into the user turn. Format: `docs/skills.md`.

**A turn is an object** (`internal/tools/turn.go`): `tools.Turn` holds one turn's staging overlay, its dry-run / apply / allow-exec flags and the session whose memory it writes. It rides in the context (`tools.WithTurn`); `Runner.TurnAt(ctx)` falls back to the runner's default turn for calls that carry none (the CLI direct path, `tool.call`). Every session owns a Turn (`coresession.Session.Turn`, closed with the session); `agent.run`, `workflow.run` and `skill.invoke` each get a fresh one. A turn's launch is prepared in phases (`internal/core/agent_launch.go`: `turnPrep` — `newTurnPrep`, `recordTurn`, `routeTurn`, `resolveTurnAgent`, `newTurnTaskRunner`, `turnOptions`); a task's spawn and a child's run likewise (`internal/tasks/tasks.go`: `spawnPlan` — `admit`, `admitWorker`, `register`, `runTask`; `childRun` — `newChildRun`, `childGoal`, `runChildAgent`, `childFailed`, `childDone`). The turn's tasks are data in `tasks.taskGraph` (`internal/tasks/graph.go`): every task in start order, the live set a waiter can collect, `depends_on` keys per spawner, the per-depth slots, the id sequence and the budget's wall clock, under its own lock; `register` admits a task (budget, an identical task running or failed twice, dependencies that would wait forever, overlapping scopes) in one step, `board` and `records` are its views. `TaskRunner` runs the children and asks the graph; its own `mu` guards only the messaging state (message budget, root inbox). `Core.runMu` is an RWMutex: turns hold it shared, so sessions run concurrently. The published config is never changed in place: a setting is edited on a copy and published (`editConfig`, `internal/core/core_state.go`), and a turn works on the config and the client it was pinned to (`Core.pinned`), so settings change while turns run and take effect from the next one. What cannot be copied (MCP servers) takes the lock exclusively, and only if it is free: it is refused during a turn, never queued. `session.message` runs through the phases of `sessionTurn` (`internal/core/session_turn.go`). Edits the user has not settled are carried from turn to turn in the session's overlay (`internal/tools/fs/carried.go`): `StagedOps` is what this turn changed, `PendingOps` everything that waits. Task layers (`ForkLayer`) fork from the turn's overlay. The client that answers a turn's consent prompts rides in its context too (`permission.WithRequester`, set by the launch's `RunContext`): a language server the LSP manager has to install under a tool call asks that turn's client, never a requester stored on the shared runner.

**Telemetry** (`internal/telemetry`): with an endpoint, the core exports every turn as one OTLP/HTTP JSON trace (gen_ai.* spans: `invoke_agent` per turn and per subagent, `chat` per model call, `execute_tool` per tool call). It is fed by `llm.Logger.Observe` (the same lines as `llm_log.jsonl`; `loggerFor` in `internal/core/core.go` attaches it to every logger the core makes), by the turn's notifications (`teeToTelemetry`, subagent lifecycle) and by the launch (`TurnStarted` after `turnOptions`, `TurnEnded` from `agentLaunch.Close` with the outcome `noteOutcome` recorded). No SDK; `telemetry` is a trust-gated config key.

**Tool dispatch** (`internal/agent/tool_gates.go`, `inprocess_dispatch.go`, `tool_dispatch.go`): every call, serial or in a parallel batch, passes the one `toolGates` chain (surface → explore-first → permission rules → MCP/exec/web consent → mode write scope → human gates); then the `inProcessTools` table or `tools.Runner`. Add a gate to the chain, not to a path.

**Tools** (`internal/tools`): the model-facing surface is large and grows by feature flag. `ListToolsForMode` builds a mode's list from its `roles.Spec`; `ListTools`, `ListToolsWithSubtasks`, `ListToolsForChild` cover the mode-less surfaces. Full per-tool status: `docs/tools-status.md`. Headline groups:

- **Filesystem**: `ls/read/glob/write/edit/fs.delete/fs.rename/diff.preview`. `write`/`edit` write to a per-run **staging overlay** in dry-run mode (`internal/tools/fs/overlay.go`) — disk is only touched when `--apply` is set or `agent.run apply: true`.
- **Search/nav**: `grep` (auto-fallback to `rg`), `symbols`, `explore` (CKG: package / type / symbol level). In a turn, `explore` and the file outline answer from the graph with the turn's staged files in place of the disk's (`internal/ckg/overlay.go`: `Orchestrator.OverlayContext` shadows `files`/`nodes`/`edges` with temp views on the store's one connection for the length of the answer; reads go through `Store.q(ctx)`; the runner hands the staged files over via `nav.Client.WithStaged`). Never read the graph with a plain context beside a held overlay on the same goroutine: the store is one connection. The store's locks go in one order, `refreshMu` → `indexMu` → the connection; an overlay holds the last two until its release, so a read that locks the graph does it with `Store.readLock(ctx)`, which takes nothing under an overlay. The core's runner follows the tree with file notifications (`internal/ckg/watch.go`, `RunnerOptions.WatchCKG`, `ORCHESTRA_CKG_WATCH=0` turns it off): the store's `ChangeFeed` names what changed, so a refresh on an unchanged tree walks nothing and one after an edit stats that file alone; the watcher owes a walk at start, after an overflow, when closed, and after a pass that failed (`RefreshStats.Walked`, `index.status.graph.watching`).
- **LSP**: `lsp.definition/references/hover/diagnostics/rename`; diagnostics auto-injected into agent history after successful `edit`/`write`. Before each request the manager sends the document again if it changed under the server since it was last given (on disk, or staged without a sync); `serverEntry.sent` holds the hash of what was sent.
- **Exec / web**: `bash` (`exec.run`, gated by `--allow-exec` or `exec.confirm:false`), `webfetch`, `websearch` (`--allow-web`). In a core preview turn (apply off) a command runs in a **shadow of the workspace** (`internal/tools/shadow.go`, `exec.shadow`, default on): a copy without `.git`, `.orchestra` and `exclude_dirs` (linked in), brought up to date with the disk and the turn's staged edits before each command; what the command writes comes back as staged edits (binary or > 1 MiB stays in the shadow), and the workspace is untouched. A workspace over 20k files / 512 MiB keeps refusing commands in a preview. A task layer's commands run in the layer's own shadow in any staging turn, even one that applies as it goes (`Runner.commandsInShadow`): the layer's edits are on no disk until it commits.
- **Git / GitHub**: read-only `git.status/log/diff`, mutating `git.commit/branch/checkout/push` (allowExec-gated), `gh.pr.list/view/create`, `gh.issue.list/view`.
- **Browser**: 10 Playwright-MCP tools registered only under `--allow-browser`.
- **Subagents/session**: `task_spawn/wait/cancel/result`, `todowrite/todoread`, `memory_write`, `plan_exit` (plan mode), `question`, `runtime_query`.
- **Agency** (`agency:` config, on by default in `mode=orchestra`; `internal/tasks/agency*.go`, `internal/agent/agency.go`, `docs/agency.md`): children delegate along `agency.flows` down to `max_depth` through a `scopedRunner`; `send_message` (threaded conversations in `.orchestra/agency/threads/`), `agent_post` (live or `.orchestra/agency/inbox/`; routed by the bus in `internal/tasks/bus.go` — typed kinds with a spec table, provenance on every note, kind subscribers: a contract change request is copied to the hub, a question to `lead` is put to the user through the Question Barrier and answered in the receipt, on the record in `decisions.md`), `task_board`, `task_wait{task_ids}` with an integration check; a Lead's `batch_workorders[]` are spawned by the runtime (`batch_relay.go`); `depends_on` and per-depth `max_parallel`. Custom `agents:` run as subagents by `base` role; `scout` is the built-in market-research role. A worker whose goal is prose is judged by the contract and brief gates as an empty WorkOrder (`proseWorkOrder`). A worker's verification (`internal/tasks/worker_verify.go`: `go build`, affected tests, `tsc`, the WorkOrder's `acceptance_checks`) and the integration check after `task_wait` run where the turn's commands do — in a preview, the layer's shadow workspace (`Runner.VerificationRoot`); without a shadow the preview keeps the `go build -overlay` path and skips `tsc` and the acceptance checks with a note.
- **Skills** (`internal/skills/`): file-based agent bundles in `~/.orchestra/skills/` (user-global) and `<project>/.orchestra/skills/` (project overrides user). Invokable two ways — CLI `apply --skill <name>` (whole run uses the skill), or in-process `skill_invoke{skill, task}` (model delegates a subtask synchronously). When any skill is discovered, the agent advertises them in a `<available_skills>` block and gets the `skill_invoke` tool. `$ARGUMENTS` in a skill body is substituted with the user query / task arg. See `docs/skills.md`.
- **MCP**: external server tools appear as `mcp:<server>:<tool>`; `orchestra mcp list-tools` introspects.

`Runner` enforces `project_root` containment, `exec.run` timeout/output caps, and per-tool permission rules from `cfg.Permissions.Rules` (allow/deny by tool name + glob path).

**Safety invariants** (from `.cursor/rules/projectrules.mdc` — treat as binding):
- All disk writes are atomic: temp file → fsync → rename. Use `fsutil.AtomicWriteFile` for artifacts; the ops applier handles file content.
- Never read or write outside `project_root`. Resolve symlinks/junctions and fail closed on escape.
- `file.replace_range` requires `before_anchor` + `after_anchor`; mismatched/ambiguous → fail with diagnostic, not best-effort.
- `apply` is dry-run unless `--apply` (or `agent.run` `apply: true`); on write, backup to `*.orchestra.bak` by default.
- `exec.run` requires explicit consent — `--allow-exec` on the CLI, or `exec.confirm: false` in config; the JSON-RPC handler also blocks it when `cfg.Exec.Confirm` is true.
- Top-level JSON-RPC arrays (batch) are *not* supported — return `-32600` with `id: null`. `id: null` is a request, not a notification.
- `.orchestra/` runtime records (`state.md`, `depts/`, `decisions.md`, `contract/EPOCH.yaml`, `agency/`, `tasks/`, `check.json`, `arch_baseline.json`, `sessions/`, `runs/`, `proofs/`, `model_outcomes.jsonl`) change only through their own tools; model file tools and `final.patches` refuse them in every mode, and a command's change to one is not staged from a preview. The list is `plan.Records` (`internal/plan/records.go`): a record of every project is one line in `BuiltinRecords`, one that depends on the project goes in through `Runner.SetRecords`. Ask it through `Runner.PlacedRecords`, which also knows where a listed place that is a link leads now. A protected value inside an editable file (`plan.OwnedValue`) is held by the runner's result checks (`Runner.AddResultCheck`, `internal/tools/records.go`), which see every text a tool is about to write or stage. Runtime checks (spawn/phase/brief gates, `contract_freeze`, `contract_refs`) read through `tools.Runner.View(ctx)` — the task's layer over the turn's overlay over disk — never straight from disk.
- Workspace trust (`internal/config/trust.go`, `docs/security.md`): a project's machine-level settings (MCP servers, hooks, lsp.servers, exec/web consent, allow rules, auth commands, an endpoint that would receive the user's key) apply only once the workspace is trusted (`orchestra trust`, `workspace.trust`). Never read them around `config.Load`. A mode's tool list is enforced at dispatch, and `final.patches` meet the same write rules as `write`.

## Test seams worth knowing

- `internal/cli.SetTestClient(llm.Client)` / `ResetTestClient()` — DI hook so tests can inject a mock LLM into `apply` without spinning up a real provider.
- `tests/e2e_agent` — the agent over a scripted `llm.Client` (`e2e_fake_llm_test.go`); no network. `tests/e2e_nollm` needs no model at all.
- `tests/e2e_real_llm` is gated by `ORCH_E2E_LLM=1` and expects a built `orchestra` binary on PATH or in repo root. It uses `--via-core` to exercise the JSON-RPC subprocess path.
- Per `.cursor/rules`: no network in unit tests, no real-LLM in benchmarks.

## Conventions to preserve

- Idiomatic Go, no panics for expected failures, errors wrap with `fmt.Errorf("...: %w", err)`. Concurrency uses `context.Context` + `sync.Mutex/RWMutex`; goroutines must have a stop path.
- Don't reintroduce the removed v0.2 patterns: `pkg/cli`, `internal/context` builder, the old `daemon.json`/`cache.json` discovery dance. The HTTP debug endpoint on `core --http` is debug-only; the supported transport is stdio JSON-RPC. **`internal/daemon` and `orchestra daemon` are removed** — see `docs/architecture/paths.md`.
- Public CLI flags and the JSON-RPC method names/params are part of the contract. Bump `ProtocolVersion` / `OpsVersion` / `ToolsVersion` rather than silently changing them.
