# TUI Pipeline — As-Is Architecture

Аудит пайплайна: чат → контекст/память → таски → применение изменений.
Дата аудита: 2026-08-05 (обновлено после M2–M4). Источник истины — код в `ui/tui`, `internal/core`, `internal/agent`, `internal/tasks`.

## 1. Компоненты

| Слой | Пакет / файлы | Роль |
|------|---------------|------|
| TUI | `ui/tui` (Bubble Tea) | Интерактивный чат; default-команда `orchestra` / `orchestra tui` |
| Chat rows | `internal/uimodel` + `internal/sessionfile` | `TurnRecorder` (события хода → строки чата) и схема файла сессии |
| RPC client | `ui/tui/rpcclient` | Спавн `orchestra core`, `session.*`, события `agent/event` |
| Core | `internal/core` | JSON-RPC handler; `AgentRun`, `SessionMessage`, `runMu` |
| Core sessions | `internal/core/session` | Multi-turn LLM history + todos + pending ops |
| Agent loop | `internal/agent` | LLM ↔ tools ↔ final patches |
| Tasks | `internal/tasks` | Child agents (`task_spawn` / `wait` / `cancel`) |
| Patches → ops | `patch/patches`, `patch/resolver`, `patch/ops`, `patch/applier` | Двухслойное применение изменений |
| Staging | `internal/tools/fs/overlay.go`, `internal/tools/turn.go` | Overlay для dry-run |

## 2. Data flow (текущий TUI-путь)

```mermaid
sequenceDiagram
  participant User
  participant TUI as BubbleTea_App
  participant RPC as rpcclient
  participant Core as Core_SessionMessage
  participant Agent as Agent_Run
  participant Tasks as TaskRunner

  User->>TUI: Enter (query)
  TUI->>TUI: TurnFSM composing→running
  TUI->>TUI: AppendMessage + state.Session.BeginTurn
  TUI->>RPC: session.message(session_id, content)
  RPC->>Core: SessionMessage
  Core->>Core: runMu.RLock, строка вопроса + turn_id в файл
  Core-->>TUI: turn_started
  Core->>Agent: Run(ctx, inHistory, content)
  loop MaxSteps
    Agent->>Agent: compact/truncate + LLM step
    alt tool_call
      Agent->>Agent: Runner.Call / parallel batch
      opt task_spawn
        Agent->>Tasks: Spawn child goroutine
      end
    else final
      Agent->>Agent: resolve patches / staging → FSApplyOps
    end
    Agent-->>RPC: agent/event notifications
    RPC-->>TUI: Events channel (coalesce on backpressure)
    Core->>Core: TurnRecorder → строки ответа в файл
    TUI->>TUI: handleRPCEvent → тот же TurnRecorder
  end
  Core->>Core: AppendHistory + Snapshot v2
  Core-->>RPC: SessionMessageResult
  RPC-->>TUI: EventAgentRunCompleted
  TUI->>TUI: TurnFSM running→idle, state.Session.EndTurn
  opt есть собственные строки TUI
    TUI->>RPC: session.ui_sync
  end
```

### Flowchart (упрощённо)

```mermaid
flowchart TD
  input[User_input] --> handleEnter
  handleEnter --> turnGate{TurnFSM_blocks_submit?}
  turnGate -->|yes| drop[Ignore_Enter]
  turnGate -->|no| uiAppend[Append_UI_message]
  uiAppend --> rpcRun[session.message_goroutine]
  rpcRun --> coreRun[SessionMessage_runMu]
  coreRun --> agentLoop[Agent_Run_with_history]
  agentLoop --> tools[Tool_calls_and_tasks]
  agentLoop --> final[Final_patches]
  final --> dryOrApply{Apply?}
  dryOrApply -->|false| staging[Staging_overlay_dry_run]
  dryOrApply -->|true| writeDisk[Resolve_and_FSApplyOps]
  staging --> events[Stream_events_to_TUI]
  writeDisk --> events
  events --> render[Update_chat_viewport]
  render --> persistDone[session.ui_sync_own_rows]
  pendingOps[pending_ops] --> applyGate{TurnFSM_can_apply?}
  applyGate -->|yes| applying[TurnFSM_applying]
  applying --> opsApply[ops.apply]
  opsApply --> idle[TurnFSM_idle]
```

## 3. Unified session (v2, M2)

Один файл `.orchestra/sessions/<id>.json`, schema **version 3** (`internal/sessionfile`):
chronological `ui_messages[].segments` (assistant parts). Flat text/reasoning/tool_blocks remain as projections.

- `history` — LLM-память (writer: core после `session.message`)
- `ui_messages` — чат, как его видят. Сообщения и ответы пишет core по ходу работы (protocol 27); `session.ui_sync` вливает собственные строки клиента (заметки, диф на ревью) и то, что в чате развёрнуто
- `pending_ops`, `todos`, `plan_path`, `profile`, `apply_output`

**ID:** sortable `20260805T150405-7f3a` — `currentSessionID == coreSessionID`.

**TUI flow:** `session.start(session_id?)` → `session.get` → ходы через `session.message`. Чат из picker открывается только через core: `session.get` отдаёт строки, `pending` (правки, которые ждут решения) и todos. TUI сам файлы сессий не пишет; `session.ui_sync` уходит, только когда у него есть собственные строки (`ownRows` в `ui/tui/sessionconv.go`): они — целиком, строки core — по `turn_id`, для места. rewind и fork ищут сообщение в строках core по `turn_id` (`app_rewind.go`): номера строк в чате TUI другие.

Legacy v0 (до core) и v1 (core-only) мигрируют автоматически при load.

## 5. Task engine

`internal/tasks.TaskRunner`:

1. `task_spawn` → `Spawn` → `task_id`, `go runChild`
2. Child: `agent.New(..., IsChild: true, SubtaskRunner: nil)` — без рекурсии
3. Завершение через `task_result` / timeout / error
4. `task_wait` блокируется на `entry.done`
5. Sync `task` = spawn + wait

Параллельные tool calls родителя: `runParallelToolBatch` (semaphore + WaitGroup). Глобальной очереди/брокера нет.

## 6. Concurrency map

| Место | Примитив | Назначение |
|-------|----------|------------|
| TUI `handleEnter` | `go func` + `context.WithCancel` | Фоновый `session.message` / workflow / skill |
| `rpcclient` | `events` chan (buf 64), coalesce deltas on full | Streaming UI |
| Core | `runMu` (RWMutex) | Ходы и `OpsApply` держат его совместно; монопольно — только замена того, чем ход пользуется (MCP-серверы, доверие, перечитанный конфиг), и только попыткой: в очередь за ходом никто не встаёт |
| Core | `cfgMu`, `cfgWriter` | Опубликованный конфиг неизменяем: правка делается на копии (`editConfig`) и публикуется; ход держит свою пару конфиг + клиент (`Core.pinned`) |
| Core | `initMu` | Initialize handshake |
| Core session | `Session.mu`, `Manager.mu` | History / busy / cancel |
| TUI | `state.TurnFSM` | idle → composing → running → applying |
| TaskRunner | `mu` + map + `done` chan | Child lifecycle |
| Applier | `applyMu` + `.orchestra/apply.lock` | H9: in-process + cross-process flock (fail-closed) |
| Bubble Tea | single-threaded `Update` | UI mutations |

## 7. Application of changes (единый semantic pipeline)

```
edit/write (during turn) → staging overlay → AST-Gate → LSP SyncAndDiagnose
  → agent LSP_ERRORS hint loop (model fixes until green or gives up)
  → final step → FSApplyOps (commit when apply=true)
```

| Entry | `apply` flag | Поведение |
|-------|--------------|-----------|
| **TUI** | always `true` | staging + LSP во время хода; **commit на final** (без PREVIEW/LIVE toggle) |
| `orchestra apply` | default `false` | dry-run, артефакты в `.orchestra/`, диск не трогается |
| `orchestra apply --apply` | `true` | staging + LSP во время хода; commit на final |

**Удалено из TUI:** `/live`, `/preview`, `ui.auto_apply` — один пайплайн, модель сама завершает через `final`.

Артефакты CLI: `plan.json`, `diff.txt`, `last_result.json`, `last_run.jsonl`.

## 8. Реестр проблем

| ID | Severity | Описание | Где |
|----|----------|----------|-----|
| P1 | **Resolved upstream (2bd96e6)** | TUI now uses `session.start` + `session.message` for multi-turn agent history (`ui/tui/app_session.go`, `rpcclient.SessionMessage`). One-shot `agent.run` remains as fallback when core session id is missing. | was: `handleEnter` → `AgentRun` only |
| P2 | **Resolved (M2)** | Unified v2 schema in `internal/sessionfile`; core owns disk writes, с protocol 27 — и ответов; `session.ui_sync` только вливает строки клиента | was: dual schema overwrite |
| P3 | **Resolved (M2)** | `loadSession` → `session.start(session_id)` + `session.get` restore UI **and** agent history | was: UI-only restore |
| P4 | Medium | `events` chan coalesce-on-backpressure for token/tool-arg deltas (merged instead of dropped) | `rpcclient/client.go` |
| P5 | Low (mitigated) | H9 concurrent `.orchestra.bak` — in-process `applyMu` + `.orchestra/apply.lock` flock | `patch/applier/ops_applier.go` |
| P6 | **Resolved** | Docs updated: `patch/patches` + `patch/applier` | docs |
| P7 | **Resolved (M4)** | `SessionMessage` / `SessionApplyPending` hold `runMu` for full turn like `AgentRun` | `core.go` |
| P8 | **Resolved (M3)** | Turn lifecycle via `TurnFSM` (idle/composing/running/applying) replaces ad-hoc `agentBusy` | `ui/tui/state/turn.go` |

### Race / leak notes

- `syncOwnRowsCmd` собирает строки до goroutine — корректно против мутаций UI.
- Событие чужой сессии и поздние события остановленного хода не рисуются (`handleRPCEvent`, `state.Session.takes`). Сообщение сразу после Esc ждёт, пока core закончит остановленный ход (`rpcclient.SessionMessage`).
- Отмена: `clearActiveCancel` на `EventAgentRunCompleted` / Error — ок.
- Полный `go test -race` по `internal/agent`/`core` на данной Windows-машине без C toolchain не прогонялся (tree-sitter/cgo). UI-пакеты без cgo: `ok`.

## 9. Modes vs profiles

**Modes** (typed agent behaviour):

- `build` / `plan` / `explore` / `general` / …
- `ListToolsForMode`, config `agents:` + `providers:` + `llm.router`

**Profiles** (`agent.profile`, `--profile`, `SessionMessageParams.profile`):

- `fast` — меньше steps/context, без LSP/browser
- `precision` — больше steps/context, json_schema если доступно
- Реализация: `internal/agent/profiles.go`, `agent.ApplyProfile`

**Apply output** (`apply.output`, `--output-patch`):

- `disk` (default) — dry-run staging / `--apply` write + `.orchestra.bak`
- `patch` — unified `.patch` в `patch_dir`, без write на диск
- Реализация: `patch/applier/patch_export.go`, `config.Apply.Output`

## 10. Migration status (M1–M4)

| Phase | Статус | Ключевые артефакты |
|-------|--------|-------------------|
| M1 Wire TUI → session.* | DONE | `ui/tui/app_session.go`, `session.message` |
| M2 Unified schema v2 | DONE | `internal/sessionfile`, ProtocolVersion **6**, `session.ui_sync` |
| M3 Turn FSM | DONE | `ui/tui/state/turn.go`, `app_turn.go`, delta coalesce in `rpcclient` |
| M4 Hardening | DONE | `SessionMessage`/`SessionApplyPending` under `runMu`, race tests |

Миграция M1–M4 завершена (2026-08). Исторический to-be doc удалён; актуальный контракт — этот файл + `tui-chat-segments.md`.
