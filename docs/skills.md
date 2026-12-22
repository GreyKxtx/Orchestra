# Skills

A *skill* is a reusable bundle of (system prompt + allowed tools + optional model/provider) stored as a single Markdown file with YAML frontmatter. Skills are the file-based, shareable form of the inline `agents:` block in `.orchestra.yml`.

## Location

Skills are discovered from three sources (all optional, override precedence high → low):

1. `<project_root>/.orchestra/skills/<name>.md` — project-local.
2. `<user_home>/.orchestra/skills/<name>.md` — shared across all your projects.
3. `<user_home>/.orchestra/packs/<pack-id>/**/<name>.md` — installed third-party packs.

Use the project dir for repo-specific guidance, the user dir for skills you want everywhere, packs for skills shared by a team or community.

A skill file:

```markdown
---
name: refactor-go
description: Refactor Go code with conservative edits.
tools: [read, edit, write, grep, symbols]
model: qwen3.6-27b
provider: lmstudio   # optional; references providers: in .orchestra.yml
---
You are a careful Go refactoring assistant.
Make small, focused edits. Run tests after each change.
```

## Commands

| Command | Effect |
|---|---|
| `orchestra skills list` | List skills with `NAME / ORIGIN / DESCRIPTION` columns. |
| `orchestra skills show <name>` | Print metadata + system prompt body. |
| `orchestra apply --skill <name> "<task>"` | Run apply with this skill's prompt + tool filter + model/provider overrides. |
| `orchestra skills install <git\|archive\|path> [--yes]` | Fetch a third-party pack to `~/.orchestra/packs/`, review each skill interactively (`--yes` to skip prompts; dangerous). |
| `orchestra skills uninstall <pack-id>` | Remove an installed pack. |

## Security — packs

A skill body becomes the system prompt of a child agent with full tool access. **Installing a pack is equivalent to letting its author write your agent's instructions**, similar in trust level to running an `npm install` postinstall script (and arguably worse because the LLM can do more with tool budget than a sandboxed script).

`install` therefore prompts you per skill, showing the full body before it goes live. Vet by hand on first install of any pack you don't already trust. `--yes` exists for automation but emits a `WARNING:` line.

Packs live under their own pack id (`pack:<id>` in `skills list`), separate from the user/project dirs — so audit trails stay clean.

## What a skill builds on: `base`

Without `base` the body is the child's whole system prompt, and a skill that names no `tools` gets the read-only list (`ls`, `read`, `glob`, `grep`, `symbols`, `diff.preview`, `task_result`).

With `base: build` the child is the build agent with one more thing to mind: the build system prompt stays (a project's `.orchestra/system.txt` included), a skill that names no `tools` gets build's, and the body goes into the user turn together with the task — at `$ARGUMENTS` when the body has it, in front of the task otherwise.

```markdown
---
name: careful-fix
description: Fix a bug without touching the public API.
base: build
---
$ARGUMENTS

Do not change exported names. Say which callers you checked.
```

`base: build` works where a skill runs as a child: `skill_invoke`, `skill.invoke`, a workflow stage. `apply --skill` refuses it. `build` is the only value.

## `$ARGUMENTS` substitution

If the body contains the literal token `$ARGUMENTS`, it is replaced with the user query before the body becomes the system prompt. Useful for templated skills:

```markdown
---
name: refactor
description: Refactor a single file.
tools: [read, edit, write]
---
Refactor the following file with small, focused edits, then run tests:
$ARGUMENTS
```

`orchestra apply --skill refactor "internal/foo.go"` → the system prompt becomes `Refactor the following file ... internal/foo.go`. Skills without the marker pass the query through unchanged as the regular user message.

## LLM-invokable skills (`skill_invoke`)

When `.orchestra/skills/` is non-empty, every `orchestra apply` run automatically exposes a `skill_invoke` tool to the model and lists available skills in the system prompt:

```
<available_skills>
- refactor — Refactor a single file.
- review — Review changes for risks.
</available_skills>
```

The model invokes a skill mid-run with `skill_invoke{skill: "<name>", task: "<text>"}`. A fresh child agent is spawned synchronously with that skill's body as the system prompt (with `$ARGUMENTS` substituted from `task`), its tools as the tool filter, and its `model`/`provider` overrides applied. The child cannot recursively spawn skills or subtasks. The tool returns the child's final result text.

Use `--skill <name>` (CLI-driven) when you want to commit a whole run to one skill from the start; use the in-process `skill_invoke` tool when the *parent* agent should orchestrate and only delegate certain subtasks.

## Workflows: skills in a fixed order

A *workflow* runs skills one after another, side by side, or in a loop, in an order that is written down rather than left to the model. Each stage is a skill, run as a child agent of its own. Workflows are YAML files:

1. `<project_root>/.orchestra/workflows/<name>.yaml`
2. `<user_home>/.orchestra/workflows/<name>.yaml`
3. built into the program: `pipeline`

The first one found under a name wins, so a project can put its own `pipeline.yaml` in the built-in's place.

```yaml
name: fix
description: Plan, fix, review.
stages:
  - id: plan
    skill: planner
    inputs: ["$ARGUMENTS"]

  - id: fix
    skill: fixer
    depends_on: [plan]
    inputs:
      - "Task: $ARGUMENTS"
      - "Plan:\n{plan.output}"
      - "The reviewer sent this back (round $RETRY):\n{review.output}"

  - id: review
    skill: reviewer
    depends_on: [fix]
    verdict: true
    loop_until_marker: "## ACCEPTED"
    on_marker: {"## REJECTED": "redo:fix"}
    max_attempts: 3
    inputs:
      - "Task: $ARGUMENTS"
      - "Changed files:\n{fix.changes}"
```

| Command | Effect |
|---|---|
| `orchestra workflow list` | Every workflow, the built-in ones marked as such. |
| `orchestra workflow show <name>` | Its stages, in order. |
| `orchestra workflow run <name> "<task>"` | Run it. `--apply` writes; `--allow-exec`, `--allow-web`, `--allow-browser` as for `apply`. |
| `orchestra apply --pipeline "<task>"` | Run `pipeline`, and keep `apply`'s output and artifacts. |

Workflow fields: `name`, `description`, `stages`, and `apply`. By default a run with `--apply` writes as the stages go, so a later stage can build or commit what an earlier one wrote; `apply: at_end` keeps every edit staged and writes once, after the last stage — and nothing when the workflow fails. Over RPC (`workflow.run`) every workflow applies at its end.

Stage fields:

| Field | Meaning |
|---|---|
| `id`, `skill` | The stage's name in this file, and the skill it runs. |
| `depends_on` | Stages that must be done first. Stages with nothing left to wait for run side by side. |
| `inputs` | The parts of the user turn, a blank line apart. Without any, the stage gets the task. |
| `max_steps` | Step limit of the stage's agent. Default: `agent.max_steps`. A stage that reaches it has not finished and fails the workflow. |
| `parallel` | Run the stage N times with the same input; the answers are joined. |
| `loop_until_marker` | Repeat until a line of the answer equals this marker. The skill has to list its markers in `completion_markers`. |
| `on_marker` | What another marker does: `redo:<stage id>` runs that stage again and everything after it, `fail` stops. Without an entry the stage itself runs again. |
| `max_attempts` | How often the stage may run, whether it repeats itself or sends an earlier one back. Default 3 with `loop_until_marker`. |
| `on_exhausted` | When the attempts are used up: `fail` (default) stops the workflow, `accept` goes on with the last answer. |
| `verdict` | The stage is a review. Its answer — `{"status":"accept"\|"reject","reason":"…","issues":["…"]}`, or words that say accept or reject — becomes the marker `## ACCEPTED` or `## REJECTED`, and its output the reason and the issues. The statuses `accepted`, `approve` and `approved` accept too; any other is a rejection. Only an answer given through `task_result` is read; without one the stage accepts. Not together with `parallel`. |

References in `inputs`:

| Reference | Filled with |
|---|---|
| `$ARGUMENTS` | The task the workflow was started with. |
| `{ID.output}` | What stage ID last answered. |
| `{ID.changes}` | The files stage ID last changed, one per line (ten at most). |
| `{ID.output:N}`, `{ID.changes:N}` | The first N bytes of it. |
| `$RETRY` | Which attempt of this stage it is, from the second on; empty on the first. |
| `$RUNTIME_EVIDENCE` | The spans of `--trace-id` (`apply --pipeline`). |

A stage that has not run yet is empty, and **an input whose references are all empty is left out whole** — in the example the fixer hears of the reviewer only once there is a review. An input without references always stays. What a reference is filled with is passed on as it is: a `$ARGUMENTS` or `{plan.output}` inside an answer is not expanded again. A name in braces that is not a stage of the file is ordinary text.

## Rules

- `name` and `description` are required; `name` must not collide with a built-in mode (`build`, `plan`, `explore`, `ask`, `debug`, `architecture`, `general`, `agent`, `orchestra`, `worker`, `compaction`, `title`, `summary`) or with any entry in `agents:` in `.orchestra.yml`.
- `tools` is optional. Omitted: a child gets the read-only list, or build's with `base: build`; `apply --skill` gives the run build's. When set, every name must be in the same allow-list as inline `agents:` (see `config.ValidAgentTool`).
- `model` is optional; overrides the model on the selected provider.
- `provider` is optional; must reference a key in the top-level `providers:` map in `.orchestra.yml`.
- `--skill` and `--mode` are mutually exclusive.
- Duplicate skill names across files cause `Discover` to error.
- Files with extensions other than `.md` and directories under `.orchestra/skills/` are ignored.

## Implementation notes

- CLI path (`--skill`) materialises the skill as a `config.AgentDefinition`, appends it to `cfg.Agents` for the run, and resolves it through the same code as `--mode <name>` for inline custom agents.
- `skill_invoke`, the RPC `skill.invoke` and every workflow stage run through one `skillrun.Runner` (`internal/skillrun`, one child through `app.RunChild`), which spawns a child agent with the skill's prompt/tools/model/provider and returns the result synchronously. Whichever door it came through, the child has the project's step limit (`agent.max_steps`, 24 when unset), budgets, `llm.timeout_s`, permission rules, tool hooks and compaction model, and its tokens are counted in `usage.jsonl`. The child runs with `SubtaskRunner=nil` and `SkillRunner=nil` to prevent recursive spawning. It writes into a layer of its own: its edits reach the turn only when it succeeds, and a skill whose child failed leaves nothing behind. The client sees the skill as a child (`child_started` / `child_done` and its stream).
- Tool-name validation is shared via `config.ValidAgentTool`.
