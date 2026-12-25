# Orchestra core protocol (vNext)

Этот документ фиксирует **контракт** между client ↔ core на уровне JSON-RPC 2.0.

## Версии

- **`protocol.ProtocolVersion`**: `29` — core говорит на диапазоне `MinProtocolVersion..ProtocolVersion` = `25..29`
- **`protocol.OpsVersion`**: `1`
- **`protocol.ToolsVersion`**: `19`

Совместимость проверяется в `initialize` (с v24 — по диапазону):

- `protocol_version` — самая новая версия, которую говорит клиент; `min_protocol_version` (опционально, v24+) — самая старая. Core отвечает самой новой версией, которая есть у обеих сторон; если общих нет — `ProtocolMismatch` с `data.{client_min, client_max, core_min, core_max}`. `MinProtocolVersion` двигается, когда core перестаёт обслуживать таких клиентов, а не с каждой версией: v27 принимает то, что присылают клиенты v25 и v26. Клиент без `min_protocol_version` (до v24) говорит ровно одну версию, и core принимает её, если она в диапазоне.
- `ops_version` — опционален, но если передан, то **должен** совпасть: internal ops — то, что попадает на диск.
- `tools_version` — информационный (v24+): core записывает его и отвечает своим; клиенту, которому нужен конкретный инструмент, достаточно ответа. До v24 требовалось совпадение, и расширение, отставшее от core на один коммит с правкой инструментов, не подключалось вовсе.

**Контракт — один.** Имена методов, уведомлений и запросов, все `*Params` / `*Result` и форма событий определены в Go-пакете `protocol/wire`; core отвечает и уведомляет его типами, TUI и CLI импортируют его. Из его исходников генерируются `ui/vscode/src/protocol/wire.generated.ts` (TypeScript для расширения), `ui/web/src/01-wire.generated.js` (версии и имена для веба) и `protocol/wire/wire.schema.json` (JSON Schema с сигнатурами методов): `go generate ./protocol/wire/...`; тест `protocol/wire/gen_test.go` падает, пока сгенерированные файлы устарели. Типы, несущие `ops.AnyOp` / `patches.Patch` (модуль `patch` стоит выше `protocol`), конфиг, снапшот сессии или граф кода — `agent.run`, `session.message`, `session.get`, `ops.apply`, результаты `agents.*` / `index.*` — остаются в `internal/core` и описаны в этом документе.

### История ProtocolVersion

- **v29** (2026-12-24): рабочее место в окне приложения. Клиенту v28 менять нужно одно, если он читал `meta` у узлов `index.graph`: ключи там переименованы (см. ниже). Остальное — новые методы и дополнительные поля.
  - `project.check`: в отчёте появились `categories` (восемь оценок из 10), `total`, `checked`, `size` и `shape`. `criteria` и остальные поля прежние.
  - `session.set_meta` меняет название чата, закрепляет его и убирает в архив, в том числе во время хода. Закреплённые и архивные чаты `retention.*` не удаляет.
  - `session.list`: у чата появились `pinned`, `archived`, `status` (`idle` | `running` | `waiting` | `interrupted`) и `has_pending`.
  - `child_queued` приходит и задаче, которая ждёт `depends_on`, и называет её место в дереве и задание. Поля прежние.
  - `question/ask`: `kind: "plan"` у вопроса `plan_exit`; `agent` и `task_id` называют подагента, чей это вопрос.
  - Ошибка `session.message` говорит, можно ли продолжить ход: `data.can_resume`. Checkpoint хода пишется до первого ответа модели, так что продолжить можно и ход, прерванный на первом шаге.
  - `tool.call` с `git.commit` принимает `only: true` — в коммит идут только файлы из `add` (см. `tool.call`).
  - `workspace.trust_status`: `trusted: true` — ничего из проекта не удерживается из-за недоверия. `ignored` называет теперь и адрес, который проект дал провайдеру, и помощников, которых назвал только проект. Поля прежние.
  - `tool.call` с `git.status` отвечает ещё и `remotes` — имена удалённых репозиториев, без адресов.
  - `context_estimate`: в `breakdown` вместо `rules` — `project_doc` и `memory`, вместо `conversation` — `files`, `commands`, `web`, `summary` и `messages`. Часть с незнакомым `key` клиент показывает по её `label`.
  - `session.message` принимает `access` — уровень доступа хода: `ask` | `auto` | `full`. То, что уровень оставляет человеку, приходит в `permission/request` с `kind: "risk"`. Без `access` всё как раньше, и такого вопроса не бывает. Уровень действует и на подагентов, скиллы и проверки хода, а `resume` продолжает ход на более строгом из двух уровней — записанном и присланном; без присланного ход с уровнем идёт на `ask`. `apply` и `patch_path` присылает сам запрос с `resume`. Тот же `access` принимают `skill.invoke` и `workflow.run`. `permission/request` называет подагента, который спрашивает: `agent` и `task_id`.
  - У чата может быть своя модель: `session.message` принимает `provider`, `model` и `reasoning_effort`, чат их помнит, `session.get` отдаёт `model_choice`. Чат без своей модели идёт за моделью проекта, как раньше.
  - `runtime.list_models` и `runtime.list_providers`: у модели появились `name`, `price_in`, `price_out`, `vision`, `tools`, `reasoning`, `local`. Чего никто не сообщил, того в ответе нет.
  - `agent/event`: новый тип `provider_switched` — провайдер не отвечает, и дальше работает `fallback_provider`; или помощника назвал только проект, которому не доверяли, и вместо него работает модель чата. После перехода на запасного `context_tokens` в `step_usage` и `context_estimate` — окно его модели (поля нет, если оно неизвестно), и сжатие считает по нему; сам переход остаётся в ответе чата строкой `notice` вида `info`: `provider: <from> → <to> (<reason>)`.
  - Данные карты проекта: `index.graph` на уровне `file` даёт `folder_links`, `other_files`, `other_truncated` и у узла файла `lines`, `bytes`, `language`; ключи `meta` — английские слова вместо русских надписей, клиент переводит их сам. `index.outline` принимает `symbol` и отдаёт текст этого символа целиком, у функций есть `complexity`. Новый метод `index.search`.
  - `$/cancelRequest` приходит и от core: на запрос, который он задал клиенту (`permission/request`, `question/ask`, `browser/call`), ответа больше не ждут, и вопрос можно убрать с экрана.
  - `agent/event`: новый тип `tool_call_ready`; поле `target` у него и у `tool_call_completed`; у `tool_call_completed` ещё `exit_code`, `duration_ms`, `attachments`. `exec/output_chunk` называет свой вызов (`tool_call_id`). `session.trajectory` принимает `turn_id`. `attachments.get` отдаёт картинку из `.orchestra/attachments`; снимки браузера теперь сохраняются туда.
  - `index.status` и `index.configure`: `limits` и `embed` приходят под теми именами, под которыми клиенты их читают (`context_kb`, `max_files`, `semantic_auto_explore`…), без ключа; раньше — под именами полей Go.
  - `runtime.configure_orchestra`: `default_tier` читается и без `tiers`; свои `embed.api_base` и `embed.api_key` остаются, пока провайдер и модель эмбеддингов те же; модель провайдера по умолчанию задают только изменённые строки ролей.
  - `runtime.get_orchestra`: поле `tiers` — имена уровней, описанных в конфиге.
  - `needs_key` (`runtime.list_providers`, `runtime.get_orchestra`) говорит об используемом адресе: по своему адресу провайдер подключён и без ключа.
  - `mcp.upsert` и `mcp.test` принимают сервер по адресу: `url`, `bearer_token_env`, `headers`, `oauth`; `mcp.list` говорит `bearer_token_env` и `oauth`; `mcp.list` и `mcp.test` называют незаданные переменные (`missing_env`). То, что сервер напечатал при неудачном запуске, приходит в `error` без переданных ему значений.
  - Новые методы `mcp.sign_in`, `mcp.sign_in_wait`, `mcp.sign_in_cancel` — вход в браузере на MCP-сервер, и `mcp.search` — поиск в общем каталоге серверов. `mcp.upsert` с `oauth: false` снимает вход.
  - Изменение настроек, которое само сделало бы конфиг незагружаемым или недопустимым, отклоняется с причиной и ничего не меняет; ошибка, бывшая в файлах до изменения, ему не мешает.
- **v28** (2026-12-22): состояние проекта. `project.check` проверяет проект по графу кода и отвечает итогом по критериям и одним списком находок; `project.accept` помечает находку как задуманную. Модель в проверке не участвует. Клиенту v27 ничего менять не нужно.
- **v27** (2026-12-22): ответ хода записывает core. До этого в `ui_messages` он клал только сообщение пользователя, а ответ собирал и присылал обратно через `session.ui_sync` тот клиент, который его показывал; закрытое окно или обрыв связи — и ответа в чате нет. Теперь строки ответа появляются в сессии по мере хода, а `session.ui_sync` сливает собственные строки клиента и разговор не меняет, так что клиент v25/v26, присылающий весь чат, ничего не теряет и не удваивает. Новое: событие `turn_started` (`{turn_id, ui_message_index}`), поле `turn_id` у строк `ui_messages`, `running_turn_id` в `session.get`, `turn_paths` в `pending_ops` и `session.get.pending` (какие из ждущих правок сделал сам ход), `session_id` / `turn_id` в `permission/request` и `question/ask`. Всё это — дополнительные поля; клиент, который их не знает, работает как раньше.
- **v26** (2026-10): `session.interject` — сообщение идущему ходу; событие `user_message` говорит, что оно дошло до модели.
- **v25** (2026-09-26): resume для сессии. `session.message` принимает `resume` — `turn_id` хода этой сессии или `"last"` — и продолжает ход, который его core не довёл до конца, с его checkpoint'а (тот же механизм, что у `agent.run`: `.orchestra/runs/<turn_id>.checkpoint.json` пишется после каждого шага и при каждом изменении графа задач). Ответ `session.message` содержит `turn_id`; `session.start` переоткрытой сессии — `resumable_turn_id`, если у сессии есть ход, который можно продолжить. Сессия продолжает только свои ходы, `agent.run` — только свои прогоны.
- **v24** (2026-09-25): рукопожатие по диапазону версий. `initialize` принимает `min_protocol_version` и отвечает согласованной `protocol_version`, своей `tools_version` и `capabilities` (`{methods[], notifications[], requests[]}` — что именно обслуживает этот core, чтобы клиент спрашивал про нужную возможность по имени, а не сравнивал числа); `tools_version` — информационная; `core.health` несёт `min_protocol_version`. Контракт целиком — пакет `protocol/wire` и сгенерированные из него TS / JS / JSON Schema (см. «Версии»). `agent/event` и `exec/output_chunk` — `wire.AgentEvent` и `wire.ExecOutputChunk`: те же поля и значения, что и раньше; `step`, `type`, `content` и `tool_call_index` есть всегда, остальные поля приходят только с непустым значением.
- **v23** (2026-09-25): `agent.run` принимает `resume` — `run_id` хода или `"last"` — и продолжает ход, который его core не довёл до конца (крах, `kill -9`), с его checkpoint'а (`.orchestra/runs/<run_id>.checkpoint.json`). Ответ `agent.run` содержит `run_id`. Подробности — в описании `agent.run` ниже.
- **v22** (2026-09-25): доверие к рабочей области. Новые методы `workspace.trust_status` и `workspace.trust` (`{revoke?: bool}`) — см. ниже. Настройки проекта, которые действуют на машину (MCP-серверы из `.orchestra.yml` и `.mcp.json`, `hooks`, `lsp.servers`, `exec.confirm` / `exec.allow` / `exec.env_passthrough`, `web.confirm`, правила `permissions` с `action: allow`, блоки `auth`, а также endpoint проекта, куда ушёл бы ключ пользователя — `${VAR}` или ключ из `~/.orchestra/config.yml`), вступают в силу только в доверенной рабочей области; до этого core их не применяет и пишет в stderr, что проигнорировано. `session.start` отклоняет `session_id`, который не является простым именем (буквы, цифры, `.`, `_`, `-`), с `InvalidParams`.
- **v21** (2026-09-20): `agent.run` и `session.message` принимают `browser_panel` — `browser.*` хода действуют на браузерную панель, которую открыл сам клиент, через server-initiated запрос `browser/call`, а не на браузер, запущенный core. Клиент, который не отвечает на этот запрос, не должен передавать флаг.
- **v20** (2026-09-18): `session.discard_pending` принимает `paths[]` и отвечает `remaining_ops[]` — ровно так же, как `session.apply_pending`. До этого отклонить один плохой файл хода было нельзя: отклонялся весь ход целиком. Пустой `paths` — прежнее «отклонить всё».
- **v19** (2026-09-15): `agent.run` и `session.message` принимают `allow_browser` — ход, его подагенты и skills получают `browser.*` (кроме профиля `fast`). Разрешение проверяет агент на каждом вызове: ход без `allow_browser` получает отказ, даже назвав инструмент сам. `tool.call` на `browser.*` отвечает `ExecDenied`. Клиенты: VS Code и веб — переключатель «Браузер» в меню «Доступ», TUI — `/browser`.
- **v18** (2026-09-11): `index.graph` дополнительно возвращает `stats` — тот же набор счётчиков, что и `index.status` (файлы, узлы, рёбра, функции, типы, тесты, языки), чтобы вкладка Graph показывала их рядом с картинкой без второго запроса. `index.outline` — символы одного файла с первыми строками исходника каждого символа.
- **v17** (2026-09-11): `index.graph` — граф знаний о коде в том виде, в котором его рисует вкладка Graph: на уровне `file` (папки, файлы и взвешенные связи файл→файл) или `symbol` (каждый проиндексированный символ). `attachments.store` — клиент без своей файловой системы (браузер, web view десктопа) отдаёт core байты файла и получает вложение под `<workspace>/.orchestra/attachments/`, которое можно передать в `session.message.attachments[]`. Хост VS Code делает то же самое сам (panel.ts, `attachBytes`).
- **v16** (2026-09-10): `session.trajectory` — читает append-only per-session event log (`.orchestra/sessions/<id>.events.jsonl`) обратно как `{recorded, events[]}`. Снапшот сессии на диске не меняется и остаётся на v4 — лог это sidecar-файл рядом со снапшотом, а не часть его схемы. Также добавлен тип агентского события `context_estimate` — байтовая оценка размера промпта, отдельная от `step_usage` (реальных цифр, которые сообщил провайдер): их нельзя суммировать или подменять друг другом, и только `step_usage` может записываться как измеренный расход.
- **v15** (2026-09-08): транспорт `/ws` — двунаправленный JSON-RPC поверх WebSocket (`orchestra web`); один message на фрейм, без `Content-Length`. Методы не менялись.
- **v14** (2026-09-06): `session.fork` — ветка от user-чекпоинта без разрушения оригинала; `session.search` — поиск по тексту сообщений во всех сохранённых сессиях.
- **v13** (2026-08-09): `attachments[]` on `agent.run` and `session.message`; `UIMessage.attachments` in session schema v4.
- **v12** (2026-08-09): `agent/event` child scope fields (`scope`, `task_id`, `parent_tool_call_id`, `subagent_type`); `child_started` / `child_done`.
- **v11** (2026-08-08): `runtime.list_providers` — provider catalog + named entries, optional `/models` probe per provider.
- **v10** (2026-08-08): `index.status` / `index.configure` / `index.rebuild` / `index.embed` — CKG graph stats, scope/embed config, rescan, vector indexing.
- **v9** (2026-08-08): `mcp.list` / `mcp.upsert` / `mcp.delete` / `mcp.set_disabled` / `mcp.test`; `agents.list` / `agents.upsert` / `agents.delete`; `runtime.get_system_prompt` / `runtime.set_system_prompt`; `runtime.configure_llm.prompt_family`.
- **v8** (2026-08-08): `runtime.set_model`, `runtime.list_models`, `runtime.get_llm`, `runtime.configure_llm`; `core.health` включает `model` / `provider`.
- **v7** (2026-08): `session.rewind` — truncate UI + LLM history to a user checkpoint.
- **v6** (2026-08-05): unified session schema v2 (`.orchestra/sessions/<id>.json` with `ui_messages` + `history`); `session.start` accepts optional `session_id`; new methods `session.get`, `session.list`, `session.ui_sync`.
- **v5** (2026-08-05): `agent.run` / `session.message` — поля `apply_output` (`disk`|`patch`), `patch_path`, `profile` (`fast`|`precision`); в result может быть `patch_path` при `apply_output=patch`.
- **v4** (2026-05-18): добавлены методы `workflow.list`, `workflow.run`, `skill.list`, `skill.invoke`; streaming events `workflow/stage_start` и `workflow/stage_done`.
- **v3** (2026-05-07): добавлены agent-level streaming events (`tool_call_completed`, `step_done`, `pending_ops`, `recoverable_error`) и bidirectional `permission/request` method.
- **v2** (2026-05-06): добавлено опциональное поле `mode` в `agent.run` и `session.message` для custom-agents (Sub-project D).
- **v1**: первоначальный набор методов.

### История ToolsVersion

- **v19** (2026-12-22): `project_check` — проблемы проекта по критериям: тот же список, что `project.check` показывает человеку, не больше 20 находок. Читает файлы с диска, без staged-правок хода. Есть в режимах, где есть `explore`, кроме `orchestra`, `worker` и `documentation`.
- **v18** (2026-09-25): `timeout_ms` у `task_wait` ограничивает ожидание, а не задачу: задача, не успевшая закончиться, возвращается со `status: "still_running"` и продолжает работать (синхронный `task` по-прежнему отменяет ребёнка, которого перестал ждать); у `task_wait{task_ids}` общий дедлайн тоже ничего не отменяет, а `integration` считается, только когда закончились все задачи набора; `task_wait` по уже собранной задаче возвращает её результат вместо «not found». `agent.turn_budget` (`max_tasks` 64, `max_tokens` без ограничения, `max_wall_s` 7200) ограничивает дерево задач хода: сверх бюджета новая задача не стартует, а по истечении времени оставшиеся отменяются. Задача, идентичная уже работающей (та же роль и тот же goal; WorkOrder сравнивается по содержимому), отклоняется, как и третья попытка задачи, дважды провалившейся в этом ходу.
- **v17** (2026-09-25): инструмент, которого режим не предложил, отклоняется («not available in … mode»); `final.patches` проходят те же правила записи, что `write` на тот же путь (режим без `write` патчей не возвращает); plan, architecture и ask на верхнем уровне делегируют только читателям (explore, ask, scout, verifier); `exec.allow` проверяет каждую команду shell-строки и не принимает путь вместо имени программы; `bash` запускается без переменных окружения, похожих на секреты (`…_API_KEY`, `…SECRET…`, `…_PASSWORD`), кроме названных в `exec.env_passthrough`; финал агента верхнего уровня ждёт незавершённые задачи хода.
- **v16** (2026-09-24): агентство (`agency:` в `.orchestra.yml`, см. [agency.md](agency.md)). Новые инструменты `send_message` (разговор с другим агентом/отделом; переписка пары сохраняется в `.orchestra/agency/threads/`), `agent_post` (заметка без ожидания: живому получателю — на следующем шаге, остальным — в `.orchestra/agency/inbox/`; `contract_change_request` требует `artifact` и копируется Orchestrator'у), `task_board` (все задачи хода со статусами). Они предлагаются только когда агентство включено для хода. `task` / `task_spawn` принимают `dept` и `depends_on[]`, `task_spawn` — ещё `key`; WorkOrder JSON принимает `depends_on[]` (по `task_id` других WorkOrder'ов). `task_wait` принимает `task_ids[]` и отвечает `{results[], integration}` — `integration` появляется, когда два и более воркера изменили файлы, и содержит общую проверку их правок. `subagent_type` принимает `scout` (Market Scout: веб-исследование конкурентов) и имена custom-агентов из `agents:`; enum сужается до агентов, до которых этот агент может дотянуться по `agency.flows`. Дочерние агенты получают `task` / `task_spawn` / `task_wait`, когда flows разрешают им делегировать, вплоть до `agency.max_depth`. Результат Dept Lead'а с `batch_workorders[]` рантайм раздаёт воркерам сам и возвращает `relayed.task_ids`.
- **v15** (2026-09-15): `symbols` отвечает `start_line` / `start_col` / `end_line` / `end_col` с отсчётом от 1 — как префиксы строк `read` и позиции `lsp.*` — вместо `range` во внутренних 0-based координатах ops. Модель получала номер строки на единицу меньше, чем у `read`, и ничто не говорило ей об этом.
- **v14** (2026-08-16): Learning stack — `lesson_promote` / `playbook_promote` (Dept/Orchestra Lead); dept-scoped `memory_write` → `.orchestra/memory/lessons/<dept>.md`; `memory_read` layer `lessons`; `memory_search` hybrid semantic ranking when `embed.model` is configured (substring fallback); worker spawn injects `<explore_first_policy>`; `playbook_promote` uses single User approval (`promotion_ref` optional, defaults to overlay `decision_ref`); merged local overlays removed from `.orchestra/playbooks/local/`; `child_done` agent/event may carry `lesson_promote_suggestion` / `playbook_promote_suggestion` for UI badges.
- **v13** (2026-08-12): `task` / `task_spawn` accept optional `task_type` — Orchestra routing key; при наличии `orchestra_routing.yaml` пустые `subagent_type` / `tier` / `provider` / `model` заполняются из правила маршрутизации (`routing.<task_type>` → `required_tier` → role binding). Новый `subagent_type: product` — Product Lead: чтение репозитория, запись только в `.orchestra/product/`, websearch/webfetch в списке инструментов. `task_spawn` принимает `workorders[]` (batch, только worker): один воркер на WorkOrder, ответ `{"task_ids": [...]}`; WorkOrders с пересекающимися `target_files` сериализуются рантаймом. `update_working_state` принимает опциональный `dept` (`frontend`, `frontend@web`) — запись в dept-scratchpad `.orchestra/depts/{instance}.md` вместо `.orchestra/state.md`; WorkOrder `context.scratchpad` с путём под `.orchestra/depts/` включает авто-append компактного результата воркера в `## Done` этого файла. Новый `subagent_type: documentation` — Docs Lead: чтение репозитория, запись только в `.orchestra/playbooks/conventions.md`, `.orchestra/docs/*` и `docs/**` (кроме `docs/operations/runbooks/`); при наличии `.orchestra/playbooks/conventions.md` рантайм инжектит блок `<project_conventions>` в промпт architecture/general/debug-детей. Contract layer: WorkOrder JSON принимает опциональные `contract_refs[]` (`{path, sha256}`) и `acceptance_checks[]` (`{cmd, expect_exit, expect_stdout}`); при наличии `.orchestra/contract/EPOCH.yaml` рантайм сверяет `contract_refs` с эпохой при spawn воркера и повторно при успехе (`stale_contract` → результат отбрасывается); в `phase: execution` при существующем EPOCH WorkOrder без `contract_refs` отклоняется, `phase: maintenance` обходит проверку. `acceptance_checks` исполняет рантайм после зелёных детерминированных проверок (нужен exec-consent: `--allow-exec` / `exec.confirm: false`, иначе skip; в dry-run — skip); арбитраж: красный check → `verification_failed` (приоритет над LLM-verifier), зелёные checks + красный verifier → `status: needs_review`. Worker Verify расширен: `go test` затронутых пакетов и `tsc --noEmit` при правках frontend-файлов (`orchestra.worker_verify_affected_tests` / `worker_verify_frontend_typecheck`, default true, самогейтятся по go.mod/tsconfig.json). Успешная запись артефакта в `.orchestra/contract/` (apply-режим, EPOCH существует) детерминированно обновляет EPOCH.yaml (`version++`, `epoch++`) и отменяет running-воркеров с устаревшими `contract_refs` (staged-патчи отбрасываются). Новый инструмент `contract_freeze` (orchestra Lead, без аргументов): Artifact Verify встроенными проверками (+ дубликаты сущностей Domain_Model; spectral lint через `npx @stoplight/spectral-cli` при exec-consent, недоступный toolchain — skip) → human gate G6 (`orchestra.gates.contract_freeze: required`) → `contract.FreezeAll` пишет EPOCH.yaml и синхронизирует `contract_epoch` в state.md. Question Barrier (spec §4.3): `open_questions[]` из `task_result` ретранслируются рантаймом пользователю (нужен интерактивный канал; в core stdio выключено), Q/A дословно аппендятся в `.orchestra/decisions.md` (append-only, runtime-owned), `answers[]` + `decisions_ref` прикладываются к task_result родителя; бюджет `orchestra.max_clarification_rounds` (default 2, счётчик `clarification_rounds` в state.md) — при исчерпании вместо вопроса приходит `clarification_budget_exhausted: true` с инструкцией работать на записанных допущениях; `orchestra.relay_via_llm: true` отключает барьер. Хвост `decisions.md` (4KB) инжектится блоком `<decision_log>` в промпт Lead-grade детей. `blocked_reason` в `task_result` валидируется по закрытой таксономии `stale_contract | missing_answer | verify_failed | permission_denied | tier_exhausted | dependency_unmet` — иное значение отклоняется до принятия task_result. Waivers: `waivers: [prd|contract|playbooks|doc_debt]` во frontmatter state.md легально обходят соответствующие гварды (фиксируются пользователем; human gates G2–G4 не waiver'ятся). Context budget: при превышении `orchestra.state_max_bytes` (default 16384) после `update_working_state` рантайм архивирует старую голову тела state.md в `.orchestra/archive/state-<ts>.md` и оставляет ссылку. Dept Lead surface: `subagent_type: architecture` пишет, помимо plan-файлов, свой L2 playbook `.orchestra/playbooks/{dept}.md` (`conventions.md` запрещён — L1 принадлежит Docs Lead) и `.orchestra/specs/**`; запись playbook с непустым `accepted_risks[]` во frontmatter отклоняется, пока каждый риск не подтверждён записью в `.orchestra/decisions.md` («только сужать» — детерминированный пол). Brief completeness gate: если `.orchestra/playbooks/{dept}.md` (или `{dept}@{instance}.md`) объявляет `brief_required_fields[]`, spawn воркера с WorkOrder `context.scratchpad` под `.orchestra/depts/{instance}.md` блокируется, пока `.orchestra/specs/{dept}/brief.md` не содержит все обязательные секции непустыми (loose-сопоставление заголовков; `phase: maintenance` и waiver `brief_completeness` обходят гейт — waivable-набор расширен этим именем). Doc debt: backtick-глобы в колонке Update trigger файла `.orchestra/docs/MANIFEST.md` сопоставляются с путями верифицированных правок воркера; совпадение кладёт doc-путь строки в `doc_debt` state.md (правка самого doc-файла в том же батче долг не создаёт). `project_profile` читается из frontmatter `.orchestra/product/PRD.md` (default при отсутствии); `enterprise` требует в NFR.md секции compliance и data residency — проверяется в Artifact Verify / `contract_freeze`. Schema-enforced task_result: воркер, запущенный из WorkOrder JSON, обязан вернуть в `task_result` JSON-объект со `status` из `success|ok|done|error|blocked` (для `blocked` — обязательный `blocked_reason` из таксономии); свободный текст отклоняется с шаблоном для повторной отправки. Phase timeouts (`orchestra.phase_timeouts`, spec §4.5): рантайм ведёт `phase_since` в state.md (штамп обновляется при смене фазы — и через Save, и после записи state.md через `update_working_state`); фаза discovery/contract старше `discovery_s`/`contract_s` (default 900) добавляет advisory-поле `phase_timeout` в JSON task_result детей. `blocked_since`: первый blocked-результат открывает окно, не-blocked закрывает; повторный blocked дольше `blocked_escalate_s` (default 300) вызывает принудительный вопрос пользователю через рантайм (ответ дословно в decisions.md + поле `escalation_answer` в task_result); без интерактивного канала — advisory `blocked_escalation`. `lead_brief_s` (default 600) — wall-clock cap для architecture-детей без явного `timeout_ms` в оркестрированной сессии; отрицательное значение в конфиге отключает соответствующий таймаут.
- **v11** (2026-05-21): unified `task` tool (sync subagent); `todowrite` accepts `completed` status alias; plan mode uses `.orchestra/plans/<session-id>.md`.
- **v10**: `gh.pr.*`, `gh.issue.*` (allowExec-gated).
- **v6** (2026-05-15): добавлен инструмент `diff.preview`.
- **v5**: добавлены `lsp.definition`, `lsp.references`, `lsp.hover`, `lsp.diagnostics`, `lsp.rename`; поле `diagnostics` в ответах `fs.write` и `fs.edit`.
- **v4** (2026-05-05): `fs.read` content field now prefixed with 1-based line
  numbers (`1: line`, `2: line`). The `sha256`/`file_hash` fields are still
  computed from the raw file bytes. Do NOT include line-number prefixes in
  `fs.edit` search strings.
- **v3** (2026-05-05): имена tools переключены на короткие алиасы
  (`read`/`ls`/`glob`/`write`/`edit`/`grep`/`symbols`/`bash`/`explore`/
  `runtime`/`todowrite`/`todoread`/`task_spawn`/`task_wait`/`task_cancel`/
  `task_result`). Канонические имена (`fs.read`, `search.text`, `exec.run`
  и т.д.) по-прежнему принимаются в `tool.call` для обратной совместимости.
- **v2**: добавлены `runtime.query`, `task.*`, `plan_enter`/`plan_exit`,
  `question`.
- **v1**: первоначальный набор `fs.*` / `search.*` / `code.*` / `exec.*`.

## Транспорт

### `stdio` (основной режим)

Фрейминг как в LSP:

```
Content-Length: <bytes>\r\n
\r\n
<json payload bytes>
```

Ограничения (защита от DoS/аллоцирования бесконечности):

- `Content-Length` обязателен, дубликаты запрещены (регистр не важен).
- Лимиты заголовков: `maxHeaderLines=64`, `maxHeaderLineBytes=8KiB`, `maxHeaderBytes=32KiB`.
- Лимит payload: `DefaultMaxContentBytes=64MiB`, в обе стороны. Результат длиннее приходит как ошибка этого запроса (`-32603`, `Message too large`, в `data` — `bytes` и `limit`); слишком длинный запрос получает такую же ошибку со своим `id`. Соединение живёт дальше.
- `\r\n` и `\n` принимаются, пробелы вокруг `:` допускаются.

### HTTP (debug-only, not the supported transport)

Включается флагом `orchestra core --http`. Биндится только на `127.0.0.1`, требует token. Пишет discovery в `.orchestra/core.http.json`. Для production-клиентов используйте **stdio** (см. выше).

- Bind: **только** `127.0.0.1`.
- Token обязателен (если не задан, генерируется).
- Auth:
  - `Authorization: Bearer <token>`
  - или `X-Orchestra-Token: <token>`

Endpoints:

- `GET /health` — возвращает `core.health` (удобно для проверки/мониторинга)
- `POST /rpc` — JSON-RPC 2.0
  - notification — `204 No Content`
  - request — `200 OK` + JSON-RPC response

Файл `.orchestra/core.http.json` — **временный discovery для отладки**, создаётся только пока процесс жив (удаляется при завершении).

Содержит:
- `protocol_version` — версия JSON-RPC протокола (то же значение, что `protocol.ProtocolVersion`)
- `url` — базовый URL сервера (например `http://127.0.0.1:12345`)
- `token` — токен для авторизации (в plain text, т.к. debug режим; файл защищён правами 0600 и в `.gitignore`)
- `instance_id` — UUID-like идентификатор экземпляра (защита от PID reuse)
- `pid` — PID процесса core
- `started_at_unix` — Unix timestamp (seconds) когда процесс core запустился
- `written_at_unix` — Unix timestamp (seconds) когда discovery файл был записан (для диагностики)

При старте core автоматически очищает stale discovery файлы (процесс мёртв или PID невалидный + файл старше 1 часа).

### WebSocket (`orchestra web`) — v15+

Включается командой `orchestra web`. В отличие от `POST /rpc`, это
**поддерживаемый** транспорт: двунаправленный, то есть по нему работают
`agent/event`, `permission/request` и `question/ask` — всё, чего HTTP-режим дать
не может.

- Bind: **только** `127.0.0.1`.
- Endpoint: `GET /ws` (WebSocket upgrade).
- Token обязателен. Принимаются три формы:
  - `Authorization: Bearer <token>`
  - `X-Orchestra-Token: <token>`
  - `?token=<token>` в query — единственная форма, доступная браузерному
    `WebSocket` API, который не умеет задавать заголовки запроса. Трафик
    loopback-only, страницу отдаёт тот же сервер.
  - cookie `orchestra=<token>` — см. ниже; для браузера это основная форма.

**Cookie.** Отдавая страницу по ссылке с `?token=`, сервер ставит
`orchestra=<token>; HttpOnly; SameSite=Strict; Path=/` и редиректит на тот же
путь без токена — чтобы тот не оседал в адресной строке и истории. Дальше
браузер сам прикладывает cookie и к `fetch`, и к WebSocket-хендшейку; странице
не нужно хранить учётные данные в JavaScript.

CSRF на `/api/*` закрывает проверка заголовка `Origin`: если браузер его прислал,
он должен называть этот же сервер (`requireSameOrigin`), иначе `403`. Одного
`SameSite=Strict` для этого недостаточно — на loopback «сайт» не различает
порты, и страница с `127.0.0.1:<другой порт>` считается same-site. Запросы без
`Origin` (curl, скрипты) проходят по токену как раньше. WebSocket ограничен
same-origin на уровне `Accept` (`internal/webtransport/server.go`, `cookieName`,
`authorized`, `requireSameOrigin`).

Имя cookie фиксировано (`orchestra`), а cookie привязана к хосту без порта:
два одновременно запущенных `orchestra web` в одном браузерном профиле
перезаписывают cookie друг друга, и первая вкладка получает `401` при следующем
`fetch`. Ограничение известно и принято для v1: один `orchestra web` на профиль
браузера.

**Выбор проекта.** `GET /ws?project=<id>` подключает к конкретному проекту;
`id` — это `project_id` из `core.health` (`sha256:…`). Без параметра — проект,
в котором запущен сервер, как и раньше. Правило «одно живое соединение»
действует **на проект**: у каждого проекта своё ядро, и перехватывать чужие
MCP-промпты им нечем. Проекты открывают, перечисляют и закрывают через
`GET|POST /api/projects` и `DELETE /api/projects/{id}` — контракт в
`docs/superpowers/specs/2026-09-09-project-registry-design.md`, раздел
«The contract»; реализация — `internal/projects` (реестр) и
`internal/webtransport/server.go` (`handleOpenProject`). Сверх контракта:
`POST` с пустым или нечитаемым телом отвечает `400 {"error":"bad_request"}`.

`DELETE` проекта с живой вкладкой сначала убирает проект из реестра (новое
`/ws?project=` уже получает `404`), затем обрывает сокет вкладки (клиент видит
обычный disconnect, висящие `permission/request` падают закрытыми) и только
после возврата хендлера закрывает ядро — иначе запрос, пришедший на закрытое
ядро, уронил бы весь процесс. Если соединение не завершилось за 5 секунд,
ответ всё равно `204`, а ядро закрывается в момент, когда соединение наконец
завершится, — не раньше.

Версия протокола при этом **не меняется** (остаётся 15): `/ws` получил
query-параметр, а не новый метод или новую форму сообщения.

**Фоновое соединение.** `/ws?project=<id>&window=<метка страницы>&background=1`
держит проект, который окно не показывает. Соединение того окна, которое проект
показывает (без `background=1`, тот же токен и тот же origin), забирает слот:
фоновому сокет закрывается с кодом `4001`. У ядра, где идёт ход (в том числе
ждущий человека), слот не отбирается — ход живёт на контексте своего
соединения, и обрыв сокета его бы завершил; ответ, как прежде, `409`.
`POST /api/projects/{id}/view {"window": "…", "shown": true|false}` — окно
сообщает, показывает ли оно проект, чей сокет держит; от чужой метки
игнорируется; ответ `204`.

`GET /api/projects` возвращает сначала открытые проекты, упорядоченные по
`opened_at`, затем запомненные, которых ядро не держит, — упорядоченные по
пути. У запомненной записи `state: "closed"`, `opened_at: 0` и тот же `id`,
который был бы у неё в открытом виде, поэтому клиенту достаточно одного id.
Список **не** сверяется с файловой системой: запомненный путь на недоступной
сетевой шаре не должен подвешивать этот запрос, поэтому существование каталога
выясняется в момент открытия проекта, а не здесь.

`GET /api/projects/{id}/sessions` — чаты проекта без сокета:
`{"sessions": [...], "partial": false}`, строки — как в `session.list`. У
открытого проекта отвечает его ядро, и в ответе есть `busy`: ядро занято
работой, которую нельзя оборвать (окно, которому отказали в сокете, причины из
отказа прочитать не может). У запомненного, но не открытого, Core не
запускается: читаются файлы проекта, поэтому ход, который
ведёт другой процесс, — `running`, даже если он ждёт ответа. На чтение отведено
столько же времени, сколько на подсчёт чатов в `GET /api/projects`
(`sessionDirBudget`), начиная с записанных последними; `partial: true` — не
успели или папку не удалось прочитать, в списке не всё. `404 unknown_project` —
такого id нет ни среди открытых, ни среди запомненных.

`DELETE /api/projects/{id}` закрывает проект и оставляет его в списке.
`DELETE /api/projects/{id}?forget=1` закрывает, если проект открыт, и убирает
его из списка запомненных; на уже закрытый проект отвечает `204`, а `404` —
только когда id не знает ни реестр, ни список запомненных.

`POST /api/projects` записывает то, что открыл, поэтому список переживает
перезапуск.

`orchestra web` больше не переоткрывает запомненные проекты на старте. Он
открывает только тот workspace, который ему передали; остальные открываются
тогда, когда их попросит клиент.

**Настройки окна.** Тему, масштаб, язык и ширину панелей хранит сервер:
`localStorage` принадлежит одному порту. Файл — `~/.orchestra/ui.json`, один
объект, ключи которого — области: `app` или id проекта. Предел — 256 КБ и на
тело запроса, и на файл (файл, уже превысивший предел, можно только
уменьшать). Чтение и запись идут под файловым замком (файл общий для всех
`orchestra web`; чтение ждёт замок не дольше 2 секунд); неразбираемый файл читается как пустой, а перед первой
записью поверх него копируется в `ui.json.damaged`.

- `GET /api/ui-state?scope=<app|id>` — объект области, `{}`, если в ней пусто.
- `PATCH /api/ui-state?scope=<app|id>` — тело — JSON-объект, накладывается по
  ключам верхнего уровня, `null` удаляет ключ; ответ — состояние области после
  записи.
- Оба запроса принимают id только того проекта, который у сервера открыт или
  запомнен.
- `GET /ui-state.js` — `window.ORCH_UI_STATE = <область app>;` для `<script>` в
  `<head>`: тема и язык применяются до первой отрисовки. Нечитаемые настройки
  дают пустой объект, а не ошибку.

Отказы — `{"error": …, "detail": …}`: `400 bad_scope`, `400 bad_patch`,
`400 bad_request` (тело не прочитано), `404 unknown_project`, `413 too_large`,
`500 read_failed` (только `GET`) и `write_failed`, `503 no_store` (нет домашнего каталога;
чтение при этом отвечает `{}`). Кроме токена и `Origin` все три маршрута
отклоняют (`403`) запрос с `Sec-Fetch-Site`, отличным от `same-origin` и
`none`: `<script>` со страницы соседнего порта несёт cookie и не несёт
`Origin`.

**Фрейминг: один JSON-RPC message на один текстовый фрейм.** `Content-Length` на
проводе нет — WebSocket уже фреймирован, повторять LSP-обрамление незачем.
Лимит размера сообщения тот же, что у stdio: `DefaultMaxContentBytes = 4MiB`.

**Сессия — это соединение.** Один WebSocket = один `jsonrpc.Server` = одна
клиентская сессия. Разрыв завершает её, и все висящие server-initiated запросы
падают с ошибкой (fail closed): закрытая вкладка не оставляет инструмент ждать
разрешения навсегда. Одного EOF для этого мало — `Serve` дожидается своих
in-flight хендлеров, а хендлер, заблокированный в `Server.Request`, ждёт контекст,
производный от того самого, который отменяют после возврата `Serve`; поэтому
транспорт отменяет контекст соединения по смерти сокета, не дожидаясь `Serve`
(`internal/webtransport/conn.go`, `Pipe.Done`).

**Одно активное соединение на проект.** Второе соединение к тому же проекту
получает `409 Conflict` до upgrade'а; к другому проекту — принимается. Причина
не в транспорте: MCP-хост ядра привязывается к requester'у одного соединения
(`internal/core/rpc_handler.go:46-52`), и второй клиент молча перехватывал бы
MCP-промпты первого. Неизвестный `project` — `404 project_not_open`.

Discovery: `.orchestra/web.json` (0600, удаляется при выходе) — `url`, `port`,
`token`, `pid`, `protocol_version`, метки времени. Формат и очистка stale-файлов
по живости PID — как у `.orchestra/core.http.json`.

**Sidecar-режим (`--announce`, `--init`).** `orchestra web --announce` печатает
в stdout ровно одну строку — JSON того же объекта, что пишется в
`.orchestra/web.json` (`protocol_version`, `workspace_root`, `url`, `port`,
`token`, `pid`, `started_at_unix`, `written_at_unix`) — сразу после того, как
сервер начал слушать; больше в stdout ничего не пишется (всё остальное уходит
в stderr). EOF на stdin в этом режиме — сигнал завершения: сервер закрывается
штатно, список открытых проектов сохраняется, discovery-файл удаляется. Так
desktop-оболочка (`ui/desktop`) узнаёт адрес и токен и гасит ядро без
`SIGTERM`, которого на Windows нет. `--init` инициализирует стартовый
воркспейс без `.orchestra.yml` (тем же кодом, что `orchestra init` и
`POST /api/projects {"init":true}`); существующий конфиг не трогается. Без
этих флагов поведение прежнее.

## JSON-RPC правила

### Batch

Top-level JSON массив (**batch**) **не поддерживается**.

- Ответ: `-32600 Invalid Request` с `id: null`.
- **Причина**: упрощение реализации и предсказуемость поведения. Batch requests добавляют сложность в обработку ошибок и порядок выполнения, что не требуется для текущего use case (одиночные запросы от клиента).

### `id` / notifications

- **Notification** — это request **без поля `id`**.
- `"id": null` — **это request**, на него **отвечаем** (ответ с `id: null`).
- **Важно**: `id: null` не является notification. Это валидный request ID (согласно JSON-RPC 2.0), и ответ обязателен.

Валидные типы `id`:

- string
- number
- null

Любой другой тип (например `{}` / `[]`) — `-32600 Invalid Request` с `id: null`.

### Базовая валидация request

Для того, чтобы request считался валидным:

- `jsonrpc` должен быть строкой `"2.0"`
- `method` должен быть **непустой строкой**

Иначе: `-32600 Invalid Request` с `id: null`.

## Handshake: `initialize`

- До `initialize` разрешены только:
  - `core.health`
  - `initialize`
- Любой другой метод до handshake возвращает ошибку Orchestra `NotInitialized` (см. ниже).

`initialize` идемпотентен:

- тот же набор параметров — OK (`tools_version` не сравнивается: она информационная)
- несовпадение параметров — hard fail (состояние уже инициализированного core не ломается)

Версия протокола (v24+) согласуется так: клиент называет диапазон `min_protocol_version..protocol_version`, core — свой `MinProtocolVersion..ProtocolVersion`; обе стороны говорят на самой новой версии, которая есть у обеих. Клиент, который умеет несколько версий, может выбрать нужную ещё до `initialize`: `core.health` отвечает `protocol_version` и `min_protocol_version` core. Core до v24 сравнивал число точно и называл своё в отказе — клиент v24+ (TUI, расширение, веб) просит у такого core ровно его версию, если сам её говорит.

## Методы

### `$/cancelRequest`

Client-initiated notification (no `id` field) that asks the server to cancel
an in-flight request. Matches LSP semantics: unknown / already-completed
ids are silently ignored.

`params`:

- `id` (string | number, required) — the `id` of the original request to cancel.

The server cancels the per-request `context.Context` it derived for the
target dispatch. Handlers that honour ctx (`agent.run`, `workflow.run`,
`skill.invoke`, every tool inside the agent loop) unwind promptly and the
original request returns a response — typically an error wrapping
`context.Canceled` or an `ExecFailed` / domain-specific code.

The reference TUI client wires this automatically: cancelling the Go ctx
passed to `Client.Call` fires `$/cancelRequest` on the wire as the call
returns `ctx.Err()`. Custom clients should follow the same pattern.

The core sends the same notification about its own requests, see
[Server-initiated requests](#server-initiated-requests).

Dispatch is asynchronous on the server side specifically so a cancel
notification arriving mid-call is read and processed without waiting for
the long-running handler to return. Response order is therefore not
guaranteed to match request order — multiple in-flight requests may
complete in any order.

### `core.health`

Request:

```json
{"jsonrpc":"2.0","id":1,"method":"core.health","params":{}}
```

Response `result`:

```json
{
  "status": "ok",
  "core_version": "vnext",
  "protocol_version": 24,
  "min_protocol_version": 23,
  "ops_version": 1,
  "tools_version": 18,
  "workspace_root": "...",
  "project_id": "sha256:...",
  "model": "claude-opus-5-5",
  "provider": "anthropic"
}
```

`model` is `""` while the project has no model chosen (a new project starts with none). A turn on
such a project — `agent.run`, `session.message` — is refused before it starts with
`InvalidLLMOutput` and `data.reason: "no_model"`; in orchestra mode a configured planner model is
enough.

### `runtime.set_model`

Hot-swap active LLM model for this core process (no client respawn). Optionally persists to `.orchestra.yml` (default `persist: true`), same intent as TUI `/model`.

Настройки меняются сразу, даже когда идут ходы (`runtime.set_model`, `runtime.configure_llm`, `runtime.configure_orchestra`, `runtime.set_system_prompt`, `agents.upsert` / `agents.delete`, `index.configure`): идущий ход дорабатывает на той конфигурации и той модели, с которыми начался, следующий начинается на новых. Ни один из этих методов не ждёт конца хода. Правка `.orchestra.yml`, сделанная другой программой во время хода, при сохранении не теряется: изменение накладывается на файл, каким он стал.

`params`:

- `model` (string, required)
- `provider` (string, optional) — key from `providers:` map; empty keeps current `llm` credentials
- `persist` (bool, optional; default `true`)

Response `result`:

```json
{
  "model": "…",
  "provider": "…",
  "api_base": "…",
  "persisted": true,
  "context_tokens": 32768
}
```

### `runtime.list_models`

Lists models from the OpenAI-compatible `/models` endpoint for the current (or named) provider.

`params`:

- `provider` (string, optional) — catalog key (e.g. `openai`, `ollama`) or named `providers:` entry

Response `result`:

```json
{
  "models": [{"id": "…", "owned_by": "…", "context_tokens": 200000, "name": "…", "price_in": 3, "price_out": 15, "vision": true, "tools": true, "reasoning": true, "local": false}],
  "provider": "…",
  "api_base": "…",
  "current": "…"
}
```

A model has an `id`; everything else is there only when somebody has said it. A field that is absent is unknown: it is neither `false` nor `0`, and a client says nothing of it. (v29+, except `id`, `owned_by` and `context_tokens`.)

- `name` — a name for people
- `price_in`, `price_out` — list price, USD per million tokens; `0` is a model its provider calls free. The project's own `pricing:` is not here
- `vision`, `tools`, `reasoning` — takes images, calls tools, takes a `reasoning_effort`
- `local` — whether the server is on this machine or its own network, by its address; absent for an address that does not tell (a tunnel)

They come from the provider's own listing (OpenRouter, Anthropic) and, for the clouds of the catalogue only, from the snapshot of models built into the core. A local model has no price even when it shares a hosted one's name.

### `runtime.list_providers`

Returns the built-in provider catalog (same list as TUI) plus extra named `providers:` entries from YAML. Optional probe calls `/models` for configured providers.

`params`:

- `probe` (bool, optional; default `false`) — when true, fetches models for every **ready** provider (`api_base` set; API key present when required)
- `probe_key` (string, optional) — probe only this provider key (implies fetch even if `probe` is false)

Response `result`:

```json
{
  "active_provider": "openai",
  "active_model": "gpt-4o",
  "providers": [{
    "key": "openai",
    "name": "OpenAI",
    "category": "Cloud",
    "api_base": "https://api.openai.com/v1",
    "active": true,
    "ready": true,
    "api_key_set": true,
    "needs_key": true,
    "named": false,
    "custom": false,
    "current_model": "gpt-4o",
    "model_count": 42,
    "models": [{"id": "gpt-4o", "owned_by": "openai"}],
    "models_error": ""
  }]
}
```

`needs_key` is about the address in use: true for a provider's own cloud address, false at an address of one's own (a local server, a proxy), except providers that have no single address (azure, cloudflare) (v29+). `ready` means credentials are sufficient to call `/models`. `models_error` is set when probe fails. `active_provider` — запись, которую выбрали: у провайдера с двумя записями (своей и под другим именем, с `provider:`) это та, чьи адрес и ключ действуют (v29+). `models` are as in `runtime.list_models`.

### `runtime.get_llm`

Returns active LLM connection settings. API key is never returned in full — only `api_key_set` + `api_key_hint`.

### `runtime.configure_llm`

Updates `api_base` / `api_key` / `model` / `provider` / temperature / max_tokens / `prompt_family` (hot-swap client). Empty `api_key` keeps the existing key; `max_tokens: 0` clears the limit. Default `persist: true` writes `.orchestra.yml`.

Отказ сохранить («config not saved: …») ничего не меняет (v29+): ни `.orchestra.yml`, ни `.orchestra.env`, ни действующие настройки и клиент модели. Адрес, введённый для провайдера из `.orchestra.local.yml`, сохраняется вместе с его ключом: ключ уходит в `.orchestra.env`, в файле проекта — имя переменной.

### `runtime.get_system_prompt`

Returns `.orchestra/system.txt` override (if any), `has_override`, and current `llm.prompt_family`.

### `runtime.set_system_prompt`

Writes or clears `.orchestra/system.txt` (`content` / `clear`). Optional `prompt_family` updates YAML. Does not restart core.

### `workspace.trust_status`

Возвращает `{enforced, trusted, ignored[], hash}`. `trusted: true` — ничего из проекта не удерживается из-за недоверия (v29+). Иначе `ignored` называет, что удерживается: настройки, которые влияют на машину (`mcp.servers`, `hooks`, `llm.api_key (the project chose where it goes)`); адрес, который файл проекта дал провайдеру, а пользователь за него не ручался (`providers.lab.api_base (the project chose where it goes)`); помощника, которого назвал только проект (`llm.fallback_provider`, `agents.<имя>.provider`, `embed.provider`, файл скилла). Самих адресов в ответе нет. Два последних вида касаются только чатов со своим провайдером: MCP-серверы, хуки и остальное из-за них не выключены. Отказ с `needs_trust: true` и `trusted: true` вместе не бывают, а `workspace.trust` снимает всё, что названо. `enforced: false` — проверка выключена пользователем (`security.workspace_trust: off` в `~/.orchestra/config.yml` или `ORCHESTRA_WORKSPACE_TRUST=off`).

### `workspace.trust`

`{revoke?: bool}`. Записывает текущий «опасный срез» конфигурации рабочей области адреса её провайдеров и имена помощников, которых она назначает (см. `needs_trust` в `session.message`) как доверенные (или, с `revoke: true`, забывает её) в `~/.orchestra/trusted-workspaces.json`, перечитывает конфиг и перезапускает MCP-серверы без перезапуска core. Ответ — тот же, что у `workspace.trust_status`, плюс `warnings[]` запуска MCP. Пока идёт ход, отвечает ошибкой: доверие меняется между ходами. Любое последующее изменение среза (pull, правка агента) снова требует доверия. CLI: `orchestra trust [--status|--revoke]`.

### `mcp.list`

Returns configured MCP servers with runtime `status` (`running` | `disabled` | `error` | `stopped`), `tool_count`, and last error if any. У удалённого сервера вместо `command` — `url` (v27+). `missing_env` (v29+) — незаданные переменные, как у `mcp.test`: и работающий сервер может быть без ключа.

### `mcp.upsert` / `mcp.delete` / `mcp.set_disabled`

Mutate `mcp.servers` in `.orchestra.yml` (default `persist: true`) and **hot-reload** the in-process MCP manager (`ReplaceMCP`) without killing chat sessions. Идущий ход пользуется этими серверами, поэтому во время хода вызов сразу отклоняется: `ExecFailed`, «a turn is running; change the MCP servers after it ends». Startup failures are non-fatal and surfaced as `warnings` / per-server `error`.

В недоверенной рабочей области core не запускает серверы по просьбе клиента (v29+): `mcp.upsert` и `mcp.set_disabled`, после которых сервер работал бы, и `mcp.test` отвечают `ExecFailed` со словами «is not started: this workspace is not trusted» и с тем, как ей доверять; ничего не пишется, работающие серверы остаются. Сохранить выключенный сервер, выключить и удалить можно и без доверия. Серверы из `~/.orchestra/config.yml` работают и здесь, но `mcp.test` и для них ждёт доверия.

Server fields: `name`, `command[]`, `env`, `disabled`, `call_timeout_s`, `allowed_tools`; у удалённого сервера вместо `command` — `url`, а с ним `bearer_token_env` (имя переменной с токеном, не сам токен), `headers` и `oauth: true` (нужен вход в браузере: `mcp.sign_in` или `orchestra mcp login <name>`) (v29+). `command` вместе с `url`, как и `bearer_token_env` вместе с `oauth`, отклоняются.

`mcp.upsert` меняет у уже настроенного сервера только присланное; `url`, `headers`, `bearer_token_env` и `oauth`, которых в запросе нет, а также `allow_sampling` и `allow_elicitation` остаются как в конфиге; `oauth: false` снимает вход (сохранённый токен остаётся у пользователя, но серверу не шлётся). Другой `url` заменяет адрес вместе с токеном, заголовками и входом: старый токен на новый адрес не уходит. `command`, присланный удалённому серверу, заменит адрес. Без поля `allowed_tools` список разрешённых инструментов остаётся прежним; пустой список (`[]`) разрешает все. До этого отсутствие поля тоже означало «все».

### `mcp.test`

Temporary connect (or use named cfg entry) and list tool names; does not persist. По `name` проверяется и удалённый сервер (`url`) — с его заголовками, токеном или сохранённым входом OAuth. `tools` — все инструменты сервера, включая не входящие в `allowed_tools`. Запросы самого сервера (sampling, elicitation) при проверке не обслуживаются и не объявляются. `missing_env` (v29+) — переменные, на которые ссылаются настройки сервера и которых нет там, где работает core; сервер может запуститься и без ключа, поэтому поле бывает и при `ok: true`. Аргументы `.cmd` и `.bat` в Windows (`npx` — это `npx.cmd`) доходят до программы такими, как записаны; те, что передать так нельзя (имя переменной между двумя `%`, на место которого Windows подставит её значение, перевод строки, знак командной строки рядом с кавычкой), не передаются, и сервер не запускается. Если локальный сервер не запустился, в `error` попадает конец того, что он напечатал в stderr; переданные ему значения (переменные, токен, заголовки, пароль из адреса) от 6 байт длиной заменены на `***`.

### `mcp.sign_in` / `mcp.sign_in_wait` / `mcp.sign_in_cancel` (v29+)

Вход в браузере на настроенный сервер с `oauth` — тот же, что `orchestra mcp login`.

- `mcp.sign_in` `{name}` → `{id, name, url}`: вход начат, `url` — страница входа. Core браузер не открывает: это делает клиент, и только когда человек сам нажал «Войти». Новый вход на тот же сервер отменяет прежний. Если до страницы не дошло (сервер за 30 секунд не сказал, где входить, вход не настроен, отменён), в ответе нет `url`, а есть `state` и остальное, как у `mcp.sign_in_wait`. Неизвестный сервер и недоверенная рабочая область — ошибка.
- `mcp.sign_in_wait` `{id}` → `{id, name, state, code?, detail?, error?}` — отвечает, когда вход закончился, и сразу, если уже закончился. `state`: `signed_in` | `failed` | `cancelled`. `code` — почему не удалось: `timeout`, `no_page`, `bad_page`, `refused`, `no_token`, `again`, `not_asked` (сервер работает без входа), `not_saved`, `no_sign_in`, `no_secret`, `closing`, `server`; `detail` — слова сервера или имя переменной, `error` — вся причина по-английски. Кто перестал ждать, вход этим не отменяет.
- `mcp.sign_in_cancel` `{id}` или, пока `id` ещё нет, `{name}` → то же, что `mcp.sign_in_wait`.

На вход даётся 5 минут. Ответ браузера core принимает только на `127.0.0.1` (поэтому браузер должен работать на той же машине, что и core) и только со своим `state`; вход идёт с PKCE. Токен хранится в `~/.orchestra/mcp-oauth/<name>.json` вместе с адресом сервера, другому адресу не отправляется и ни в ответах, ни в ошибках, ни в логах не появляется. В недоверенной рабочей области вход отклоняется так же, как `mcp.test`. После входа сервер запускает `mcp.set_disabled` с `disabled: false`. `mcp.upsert` с `oauth: false` вход снимает.

### `mcp.search` (v29+)

Поиск в общем каталоге MCP-серверов (registry.modelcontextprotocol.io) по имени сервера. Каталогу уходит только `query`; клиент вызывает метод, только когда человек сам попросил искать.

`params`: `{query}` — от 1 до 100 видимых символов.

Response `result`:

- `servers` — до 30 записей: `id`, `name` (имя для конфига), `title`, `description`, `publisher`, `version`, `homepage`; `command[]` (npm через `npx`, PyPI через `uvx`, с точной версией: `x.y.z` по semver или релиз PEP 440 хотя бы из двух чисел) или `url`; `bearer` — адрес требует токен; `env[]` `{name, value?, secret?}` — переменные, без которых сервер не работает; `optional[]` — имена остальных. Запись, которую нельзя добавить как есть, приходит без команды и адреса, с `blocked`: `package` (Orchestra не может это запустить), `arguments` (нужно что-то заполнить), `version` (версия не точная: тег, диапазон, часть), `characters` (в команде есть что-то, кроме латинских букв, цифр и `. _ - / @ : = + ,`), `unsafe`.
- `more` — найдено больше.
- `problem` — почему ответа нет: `offline` | `slow` (12 секунд) | `refused` | `unreadable`.

Все тексты написаны посторонними, публиковать в каталоге может кто угодно: клиент показывает их текстом, а не разметкой, и перед добавлением показывает команду целиком. Метод ничего не запускает и не пишет.

### `mcp.prompts`

Возвращает промпты, предлагаемые запущенными MCP-серверами (палитра команд спрашивает безусловно, поэтому отсутствие серверов — пустой список, а не ошибка).

`params`: `{}`

Response `result`:

- `prompts` (array of `{server, name, description}`)

### `mcp.prompt.get`

Рендерит промпт MCP-сервера в текст пользовательского хода.

`params`:

- `server` (string)
- `name` (string)
- `args` (string, optional) — сырой текст после команды; ядро раскладывает его по объявленным аргументам промпта

Response `result`:

- `text` (string)

### `runtime.get_orchestra`

Возвращает настройки оркестрации для UI настроек: роли и их привязки к провайдерам/моделям.

`params`: `{}`

Response `result`:

- `roles` (array) — `{key, label, provider, model, ...}`
- `default_tier` (string)
- `tiers` (array of string, optional; v29+) — уровни, описанные в `orchestra.tiers`; без него — ни одного
- `max_worker_retries` (int)
- `worker_verify_enabled` (bool), `max_worker_verify_retries` (int), `worker_llm_verify_enabled` (bool)
- `main_provider` / `main_model` (string), `fast_provider` (string, optional)
- `named` (map, optional) — именованные провайдеры

### `runtime.configure_orchestra`

Обновляет то же самое. Поля-указатели меняются только когда переданы; `provider_patches` правит записи `providers:`. `default_tier` читается и без `tiers` (v29+). Модель провайдера по умолчанию меняют только те роли, чей провайдер или модель отличаются от записанных. Default `persist: true` пишет `.orchestra.yml`.

Перед тем как принять изменение, core спрашивает, не приносит ли его само изменение (v29+). Значение, недопустимое само по себе, отклоняется всегда. Когда изменение сохраняется (`persist`, по умолчанию да), проверяется ещё файл, каким он стал бы вместе со слоями (`.orchestra.local.yml`, `~/.orchestra/config.yml`, `.mcp.json`), теми же проверками, что и загрузка. Отказ — ошибка `ExecFailed` с причиной, ничего не пишется и не меняется; если причина в другом слое, она называет его файл, без пути к нему. Ошибка, с которой файлы не загружаются и без изменения (та же причина), отказом не считается: изменение принимается и пишется. В `.orchestra.yml` пишется только само изменение: остальное в файле — чужие правки, комментарии, порядок, незнакомые ключи — остаётся как есть, а значения других слоёв в него не попадают; если тот же ключ правили и руками, остаётся сохранённое последним. Файл, который не разбирается, не переписывается: ответ — ошибка с причиной. Список `agents` или `mcp.servers`, который задан только в `~/.orchestra/config.yml`, отсюда не меняется: список в проекте заменил бы его целиком. Отказом же, с именем файла, отвечает сохранение того, что задаёт `.orchestra.local.yml` или `.mcp.json`, и того, что недоверенная рабочая папка пока не применяет; с `persist: false` такое изменение действует до перезапуска. Введённый ключ пишется вместе с провайдером и адресом, для которых его ввели. Чужое для проекта — ключ, `auth`, заголовки, `env`, адрес с учётными данными из другого слоя — не копируется и при этом: оно опускается, а если без него ключ ушёл бы не туда, сохранение отклоняется с именем настройки и файла. `extra_body` сравнивается и пишется по ключам: в файл попадает только изменённый; `ключ: null` — обычное значение и отправляется модели как `null`, а удаление ключа, который задан в другом слое, отклоняется с именем настройки и файла. Провайдер — это его имя: адрес, ключ, `auth` и `extra_body` переходят вместе с ним и ни с чем другим, и два провайдера на одном адресе имеют каждый свой ключ. Выбранный провайдер (`runtime.set_model`, `runtime.configure_llm`) получает их из своей записи в любом слое или из `llm` того слоя, где назван он, а если адреса там нет — адрес по умолчанию из каталога; без адреса запрос отклоняется с `InvalidLLMOutput`. Прежний провайдер сохраняет своё: в файл пишется только то, чего после перезапуска не дали бы другие слои. Так же проверяются `runtime.set_model`, `runtime.configure_llm`, `runtime.set_system_prompt` (`prompt_family`), `index.configure`, `agents.upsert` / `agents.delete` и изменения `mcp.*`.

`params`: `roles`, `default_tier?`, `max_worker_retries?`, `worker_verify_enabled?`, `max_worker_verify_retries?`, `worker_llm_verify_enabled?`, `provider_patches?`, `persist?`

Response `result`:

- `saved` (bool)

### `runtime.credits`

Спрашивает у провайдера баланс/кредиты (OpenRouter). `supported=false` означает, что у провайдера нет известного нам API баланса — локальные серверы и обычный OpenAI base сюда попадают.

`params`:

- `provider` (string, optional) — по умолчанию активный

Response `result`:

- `provider` (string)
- `supported` (bool)
- `total_credits`, `total_usage`, `balance` (float, optional)

### `ops.apply`

Применяет список внутренних ops к рабочей копии. Предназначен для потока «подтвердить применение»: клиент получил ops событием `pending_ops`, пользователь подтвердил, клиент присылает их обратно.

`params`:

- `ops` (array of internal ops)
- `backup` (bool)

Response `result`:

- `applied` (bool)
- `changed_files` (array of string)

### `lesson.rule_respond`

Ответ человека на предложенное правило. `accept=true` добавляет `rule_line` пунктом в «Правила кода» документа проекта, а в другом файле инструкций — в конец (по умолчанию `ORCHESTRA.md`, если своего нет). Если документ ещё пуст, а модель пока читает другой файл (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), правило идёт в конец того файла: с первым текстом в документе модель перестала бы его читать. Отказ не трогает файлы. После записи или отказа сигнал `(dept, file, verify)` сбрасывается, и та же комбинация должна повториться трижды, прежде чем спросят снова. Если записать не вышло (например, тема полна — `InvalidParams` с `{topic, tokens, limit}`, или файл менялся при каждой попытке — `StaleContent`), сигнал остаётся.

`params`:

- `accept` (bool)
- `dept`, `file`, `verify`, `rule_line` (string)

Response `result`:

- `applied` (bool)

### `agents.list` / `agents.upsert` / `agents.delete`

CRUD for custom `agents[]` in `.orchestra.yml`. Built-in mode names are reserved (`built_in_modes` in list). Agent fields: `name`, `system_prompt`, `tools`, `model`, `provider`, and (optional, tools v16) `description`, `base` (built-in role the agent follows as a subagent: `explore|ask|debug|architecture|general|worker|verifier|product|documentation|scout`, default `general`), `tier`, `max_steps`.

### `index.status`

Returns CKG graph counters (`files`, `nodes`, `edges`, `embeddings`, `missing_embeddings`), `exclude_dirs`, `context_limit_kb`, `limits` (`context_kb`, `max_files`, `max_bytes_per_file`), and `embed` config as it resolves (`provider`, `api_base`, `model`, `dimensions`, `batch_size`, `timeout_s`, `auto_index`, `semantic_auto_explore`, `semantic_auto_explore_top_k`; a setting the config does not state is absent; the key is never part of it). `graph_ui_port` defaults to `6061` for `orchestra ckg-ui`. `graph.watching` (bool) says the core follows the tree with file notifications, so a refresh looks only at what changed; false when it walks the tree (`ORCHESTRA_CKG_WATCH=0`, or a tree the OS cannot follow).

### `index.configure`

Hot-save index scope + embed settings to `.orchestra.yml` (default `persist: true`). Updates in-process runner exclude list and embed client config.

### `index.rebuild`

Synchronous incremental CKG rescan (`UpdateGraph`). Returns updated graph stats. Runs beside turns, as `index.embed` does.

### `index.embed`

Vector-index CKG nodes using configured `embed.model`. Params: `rebuild` (clear model vectors first), `limit` (max nodes, 0 = all missing).

### `initialize`

`params` (`wire.InitializeParams`):

- `project_root` (string)
- `project_id` (string)
- `protocol_version` (int) — самая новая версия, которую говорит клиент
- `min_protocol_version` (int, optional; v24+) — самая старая; без неё клиент говорит ровно `protocol_version`
- `ops_version` (int, optional) — должна совпасть с core
- `tools_version` (int, optional) — информационная

Response `result` (`wire.InitializeResult`):

```json
{
  "status": "ok",
  "protocol_version": 24,
  "tools_version": 18,
  "capabilities": {
    "methods": ["$/cancelRequest", "agent.run", "agents.delete", "..."],
    "notifications": ["$/cancelRequest", "agent/event", "exec/output_chunk", "workflow/stage_done", "workflow/stage_start"],
    "requests": ["browser/call", "permission/request", "question/ask"]
  },
  "health": {"...": "как core.health"}
}
```

`protocol_version` — версия, на которой говорят обе стороны (v24+); `capabilities` — методы, которые этот core отвечает, уведомления, которые шлёт, и запросы, которые задаёт клиенту (`wire.Methods()`, `wire.Notifications()`, `wire.Requests()`; тест `internal/core/wire_contract_test.go` не даёт списку разойтись с обработчиком). Ошибки: `ProtocolMismatch` с `data.{client, core, client_min, client_max, core_min, core_max}`, когда у диапазонов нет общей версии или не совпала `ops_version`; `project_root` / `project_id` проверяются как раньше.

### `agent.run`

`params` (основные):

- `query` (string)
- `apply` (bool, optional; default=false)
- `backup` (bool, optional)
- `allow_exec` (bool, optional; default=false)
- `allow_browser` (bool, optional; default=false; v19+) — дать ходу инструменты `browser.*` (Playwright MCP); не действует при профиле `fast`. При `mode: "agent"` ход, который маршрутизатор отправил бы в режим без браузера (`ask`, `explore`, `plan`), остаётся в режиме `agent` (инструменты `build`); `effective_mode` тогда `agent`, причина — в событии `mode_route`
- `debug` (bool, optional)
- `mode` (string, optional) — имя built-in режима (`build`, `plan`, `explore`, …) или custom-агента, определённого в `agents:` в `.orchestra.yml`; пустая строка → поведение `build` по умолчанию.
- `apply_output` (string, optional; default=`disk`) — `disk` (запись/dry-run как раньше) или `patch` (экспорт unified `.patch`, диск не трогается; mutually exclusive с `apply=true`).
- `patch_path` (string, optional) — путь для `.patch` при `apply_output=patch` (иначе `apply.patch_dir` / `.orchestra/patches/orchestra-<ts>.patch`).
- `profile` (string, optional) — adaptive preset `fast` | `precision` (см. `docs/architecture/tui-pipeline.md` §9).
- `attachments` (array, optional) — файлы/изображения для multimodal хода. Элемент: `{ "path": "...", "kind": "image"|"file", "mime": "...", "name": "..." }`. `kind=image` требует `llm.multimodal: true` и vision-модель.
- `resume` (string, optional; v23+) — продолжить ход, который не завершился, с его checkpoint'а: `run_id` или `"last"` (последний ход, который можно продолжить). Checkpoint пишется атомарно после каждого шага агента верхнего уровня и при каждом изменении графа задач. В нём история агента, staged-правки хода с версией диска, от которой они сделаны, и граф задач. При resume ход работает со своими `query`, `mode`, `profile`, `apply_output` и лимитами из checkpoint'а. Разрешить что-либо запись не может, потому что checkpoint — файл в проекте: согласие (`allow_exec`, `allow_web`, `allow_browser`) и `patch_path` берутся только из этого запроса, правки пишутся на диск, только если `apply` есть и в записи, и в запросе (в записи остаётся тот, с которым ход начали), а `backup` действует, если он есть хотя бы в одном из них. Staged-правки возвращаются. Завершённые задачи сохраняют результат и повторно не запускаются. Прерванные задачи стартуют заново под теми же id, если их запустил агент верхнего уровня и этот id есть в его истории или если их спавнер завершился. Прерванные задачи прерванного спавнера не перезапускаются: спавнер запустит их сам. Агент получает `<resume_notice>` со списком того, что вернулось. Ход, который уже завершился, продолжить нельзя (`InvalidParams`). `session.message` продолжает ходы сессии так же (`resume`, v25+); `agent.run` не продолжает ход сессии, а сессия — прогон `agent.run`.

> **Skills:** CLI также принимает `--skill <name>`, который загружает file-based agent definition из `<project>/.orchestra/skills/<name>.md`. Скилл резолвится в синтетический `AgentDefinition` и идёт через тот же путь `--mode`, поэтому JSON-RPC surface не меняется — это CLI-side loader поверх существующего `AgentOptions`. См. `docs/skills.md`.

Лимиты (опционально):

- `max_steps`
- `max_invalid_retries`
- `max_prompt_bytes`

Response `result`:

- `run_id` (string; v23+) — имя хода: его лог `.orchestra/runs/<run_id>.events.jsonl` и checkpoint для `resume`
- `steps` (int)
- `applied` (bool)
- `patches` (optional)
- `ops` (optional)
- `apply_response` (optional)
- `patch_path` (optional) — абсолютный путь к записанному `.patch` при `apply_output=patch`
- `todos` (optional) — чеклист после хода (`todowrite`)
- `plan_path` (optional) — путь plan-файла при `mode: plan`
- `switch_to_build` (optional, legacy) — true если переключение в `build` одобрено, а продолжение не выполнено; core обычно уже выполнил его in-process (о каждом переключении — событие `mode_route`)
- `usage` (optional) — token summary

Журнал хода. `agent.run` пишет те же события, что сессия пишет в свой `session.trajectory`, в `.orchestra/runs/<turn_id>.events.jsonl` (хранятся последние 50 файлов). Строки `.orchestra/llm_log.jsonl` любого хода несут `run_id` (его `turn_id`), а строки подагентов ещё `task_id`, `parent_task_id` и `depth`: один файл пишут все агенты дерева параллельно, и эти поля говорят, чья строка.

> Важно: по умолчанию `apply=false` — это dry-run (core ничего не пишет на диск, возвращает diff/план). `apply_output=patch` всегда dry-run для workspace и дополнительно пишет unified diff.

События агентства (`agent/event`, tools v16; клиент, который их не знает, может их пропускать):

- `child_started` дополнительно несёт `agent` (адрес: отдел, custom-агент или роль), `depth` (дети корня — 1) и, для вложенных детей, `parent_agent` / `parent_task_id` — по ним дерево строится без `parent_tool_call_id`, который у внуков принадлежит вызову Lead'а, а не корня.
- `child_done` несёт те же `depth` и `parent_task_id`, что и `child_started`, и приходит ровно один раз на каждую задачу — в том числе на отменённую до старта (в очереди за конфликтующей WorkOrder, в ожидании слота, при проваленной зависимости). `status`: `done`, `incomplete` (агент остановлен лимитом шагов или предохранителем, не закончив; причина — в `error`, что он успел — в `content`), `error`, `timeout`, `cancelled` (в том числе когда остановили ход; тогда первая строка `error` — `context canceled`, а при другой причине — её слова; под ней может стоять, что задача успела). Задача, которая ещё ждала слота, зависимости или конфликтующей WorkOrder, кончается так же, а `timeout` у неё — только истёкшее время. Тот же `status` приходит модели в ответах `task` / `task_wait` и в `task_board`. По парам `child_started` / `child_done` дерево делегирования восстанавливается из лога целиком.
- `child_queued` — задача поставлена, но ещё не началась. `reason` говорит почему, `waiting_for` — за какими задачами она стоит: `depends_on…` — ждёт незаконченных зависимостей (v29+), `overlapping target_files…` — задач, которые правят те же файлы, `…agency.max_parallel…` — свободного слота, без `waiting_for`. Одна задача может прислать его несколько раз: дождалась зависимостей — ждёт слота. С v29 несёт и то, что скажет `child_started`: `subagent_type`, `agent`, `depth`, `parent_task_id`, `content` (задание) — остановленная в очереди задача `child_started` не присылает.
- `agent_message` — `{channel: send|reply|post, from, to, kind, content, task_id?}`: переписка между агентами (`content` урезан до 600 байт).
- `workorders_relayed` — `{agent, task_ids[], rejected}`: рантайм раздал `batch_workorders[]` Lead'а.
- `integration_verify` — `{status: passed|failed, workers, files, summary}`: общая проверка правок нескольких воркеров после `task_wait{task_ids}`.

### `tool.call`

`params`:

- `name` (string) — имя инструмента (например `fs.*`, `exec.run`)
- `input` (json) — вход конкретного инструмента

Response `result` — JSON-объект/массив (ответ инструмента).

`browser.*` через `tool.call` не выполняются: ответ `ExecDenied`. У `tool.call` нет
`allow_browser`, а браузер `core` общий для всех сессий, поэтому он доступен только агентам
запусков, получивших `allow_browser: true` (`agent.run`, `session.message`, `skill.invoke`,
`workflow.run`).

`webfetch` и `websearch` через `tool.call` выполняются только при `web.confirm: false`, иначе
ответ `ExecDenied` — так же, как `bash` при `exec.confirm`. Тот же `web.confirm: false` даёт
веб-инструменты ходам `agent.run` и `session.message`, их подагентам и skills.

`git.status` отвечает `{output, branch?, clean, remotes[]}`. `remotes` (v29+) — имена удалённых репозиториев
по алфавиту, пустой список, если их нет. Адресов в ответе нет: в них бывает пароль.

`git.commit` принимает `only: true` — для кнопки коммита в клиенте; в схеме инструмента для
модели этого поля нет. В коммит идут только файлы из `add`, такими, какие они на диске; всё, что
подготовил кто-то другой, остаётся подготовленным — и после отказа хука, и после отмены запроса.
Пути берутся буквально, без шаблонов; у переименованного файла называют оба имени. Пустой `add`,
`.`, папка с изменённым файлом ключей Orchestra и коммит посреди слияния — отказ. Хуки выполняются всегда; на коммит с ними отведено 5 минут,
`$/cancelRequest` останавливает его раньше. Незаписанных на диск правок хода коммит не видит.

`git.push` через `tool.call` `core` выполняет без вопроса: спросить человека, назвав ветку и
удалённый репозиторий, обязан клиент, и каждый раз заново.

## Методы сессий

Сессия инкапсулирует multi-turn диалог. С **ProtocolVersion 6** состояние персистится в `.orchestra/sessions/<id>.json` (schema **v2**): `history` (LLM-память), `ui_messages` (TUI projection), `pending_ops`, `todos`, `plan_path`.

### `session.start`

Создаёт новую сессию или переоткрывает существующую по id.

`params`:

- `session_id` (string, optional) — если задан, core вызывает `LoadOrCreate` и восстанавливает snapshot v2 с диска

Response `result`:

```json
{"session_id": "20260805T150405-7f3a", "restored": true}
```

- `restored` — true когда на диске уже был snapshot с history и/или ui_messages
- `resumable_turn_id` (string, optional; v25+) — последний ход этой сессии, который её core не довёл до конца и который `session.message` с `resume` продолжит; отсутствует, если такого нет. Только для переоткрытой сессии.

### `session.get`

Возвращает unified v2 view (для reopen TUI).

Блок инструмента в `ui_messages`, сохранённый без `args_raw` / `args_preview`, получает `args_raw` из вызова с тем же id в истории сессии (сам файл сессии не меняется): так сессии, где аргументы потерялись при сохранении, открываются с ними.

`params`: `{ "session_id": "..." }`

Response `result`:

```json
{
  "session_id": "...",
  "title": "...",
  "model": "...",
  "ui_messages": [],
  "history_len": 4,
  "has_pending": false,
  "pending": {"ops": [], "diff": [], "applied": false, "turn_paths": []},
  "restored": true,
  "running_turn_id": "..."
}
```

- `ui_messages` — чат, как его показывать; схема строки — `docs/architecture/tui-chat-segments.md`. Разговор в нём записывает core (v27+): строку `role: "user"` — когда ход начался, ниже — ответ по мере хода, в порядке, в котором он был сделан (`segments`), с `mode`, `model`, `tokens_in` / `tokens_out`. У строк хода одинаковый `turn_id`; у строк, записанных до v27, и у собственных строк клиента его нет. Сообщение, отправленное во время хода, стоит там, где его получила модель, и ответ продолжается новой строкой под ним. Ход, который не закончился сам, кончается сегментом `notice`: `error` с причиной, если он упал, `info`, если его остановили. Вызов, до конца которого ход не дошёл, — `failed` с результатом `interrupted`; если core умер посреди хода, так помечаются вызовы последнего сохранённого снимка.
- `title` — если названия нет, core берёт его из первой строки первого сообщения.
- `model_choice` (optional; v29+) — своя модель чата: `{provider, model, reasoning_effort}`, как их запомнил `session.message`. Поля, которого чат не выбирал, нет; нет и всего объекта, если чат идёт за моделью проекта. `model` рядом — только то, что последним показал клиент (`session.ui_sync`), на ход оно не влияет.
- `todos`, `plan_path`, `cost_usd` (optional) — чеклист, план и стоимость сессии.
- `pending` — непринятые правки сессии в форме данных события `pending_ops` (diff от диска), чтобы открытый заново чат показал панель их проверки; отсутствует, когда `has_pending` ложно.
- `running_turn_id` (string, optional; v27+) — ход, который этот core сейчас выполняет в сессии: последние строки `ui_messages` — его ответ на этот момент, события хода приходят с тем же `turn_id`.
- `external_turn`, `external_pid` (optional) — ход этой сессии заканчивает другой процесс core. Событий от него здесь не будет: клиент показывает уведомление и повторяет `session.get`, пока флаг не снят.
- `interrupted` (bool, optional) — процесс, который вёл ход, умер; история цела до последнего сохранённого шага.

### `session.list`

Список сессий для picker (meta без полной history).

`params`: `{}`

Response `result`: `{ "sessions": [ { "id", "title", "model", "created_at", "updated_at", "msg_count", "pinned", "archived", "status", "has_pending" }, ... ] }`, последний изменённый — первым.

- `pinned`, `archived` (bool; v29+) — отметки пользователя, их ставит `session.set_meta`. На порядок списка они не влияют.
- `has_pending` (bool; v29+) — в чате есть непринятые правки.
- `status` (string; v29+) — чем чат занят:
  - `running` — идёт ход или сжатие истории, в этом core или в другом процессе;
  - `waiting` — ход этого core ждёт ответа пользователя на `question/ask` или `permission/request`, в том числе в очереди за вопросом другого чата. Вопрос, который MCP-сервер задаёт от себя, ни к какому чату не относится и сюда не попадает; ход другого процесса — всегда `running`;
  - `interrupted` — core, который вёл последний ход чата, умер, не закончив его. Ход, который остановили или который упал с ошибкой, закончился: это `idle`. Так же и ход, который core успел остановить, закрываясь. Признак держится, пока в чат не отправят следующее сообщение или не продолжат этот ход (`session.message` с `resume`), и от `session.get` не зависит. Для чатов, записанных до v27, его нет;
  - `idle` — всё остальное.

**Одна сессия в нескольких core.** TUI и расширение VS Code могут держать открытым один чат, каждый в своём процессе. Core, у которого копия чата старее файла, перечитывает файл и делает изменение поверх него: чужой ответ не пропадает. Пока ход сессии выполняет другой процесс (`external_turn`), `session.message`, `session.compact`, `session.rewind`, `session.ui_sync`, `session.apply_pending`, `session.discard_pending` и `session.close` отвечают ошибкой `ExecFailed` с `data.holder_pid`; ничего не меняется, вызов можно повторить, когда тот ход закончится.

**Файловая система без блокировок.** Некоторые сетевые и смонтированные диски не дают заблокировать файл. На таком диске `session.set_meta` отвечает ошибкой, а `retention.*` не удаляет ни одного чата: отметки пользователя без блокировки не переписать и не проверить.

### `session.ui_sync`

Сохраняет то, что в чате принадлежит клиенту: его собственные строки, что в нём развёрнуто, название и модель. Разговор — сообщения и ответы — записывает core (v27+), и этим вызовом его не изменить: ни добавить, ни убрать, ни переписать.

`params`:

- `session_id` (string)
- `title` (string, optional) — пустое не меняет названия
- `model` (string, optional)
- `ui_messages` (array, optional) — чат, как его видит клиент. Собственные строки клиента (`role: "system"` кроме `interjection`, `role: "diff"`, без `turn_id`) заменяют прежние строки клиента и встают после той строки разговора, за которой следуют в этом списке. Остальные нужны, чтобы найти место: core сопоставляет их со своими (`turn_id`, у старых клиентов — порядок и текст) и берёт из них только флаги развёрнутости. Поля нет — строки клиента остаются как были; `[]` — их больше нет.
- `cost_usd` (number, optional) — только для сессии, у которой core стоимости не считал.

Клиент до v27 присылает весь чат вместе с ответом, который собрал сам. Такой ответ берётся лишь для сообщения без `turn_id`, под которым у core ответа нет, — то есть записанного до v27.

Response `result`: `{ "session_id": "...", "saved": true }`

### `session.set_meta`

Меняет то, что о чате говорит пользователь: название, закрепление, архив (v29+).

`params`:

- `session_id` (string)
- `title` (string, optional) — пустое название — ошибка `InvalidParams`
- `pinned` (bool, optional)
- `archived` (bool, optional)

Поле, которого нет, не меняется. Response `result`: `{ "meta": { ... } }` — строка чата в том же виде, что в `session.list`.

Работает и во время хода, в том числе хода другого процесса: в файл пишутся только отметки, а ход, сохраняя чат, их не теряет. `updated_at` не сдвигается. Название у чата одно: `title` в `session.ui_sync` меняет его же, остаётся последнее. Закреплённый или архивный чат `retention.sessions` и `retention.session_max_age_days` не удаляют, и в число хранимых он не входит.

### `session.message`

Выполняет один агентный ход в рамках сессии.

`params`:

- `session_id` (string, обязательный)
- `content` (string) — текст пользователя (может быть пустым, если есть `attachments`)
- `attachments` (array, optional) — как у `agent.run` (`path`, `kind`, `mime`, `name`)
- `apply` (bool, optional; default=false) — применить изменения на диск
- `backup` (bool, optional) — делать резервные копии изменённых файлов
- `allow_exec` (bool, optional) — разрешить инструмент `exec.run`
- `access` (string, optional; v29+) — уровень доступа хода. Он сам решает, что даёт `apply` и `allow_exec`: эти поля при нём не читаются. Другое значение — `InvalidParams`; пустое или отсутствующее — решают старые поля.

  | `access` | правки | команды | о чём спрашивает |
  |---|---|---|---|
  | `ask` | ждут | в копии проекта (`exec.shadow`) | о каждой команде, о сети и о глобальной заметке `memory_write` |
  | `auto` | сразу | сразу | о командах, которые удаляют, перезаписывают, устанавливают, ходят в сеть или отправляют наружу; о `webfetch`, `websearch` и чтении `gh.*` |
  | `full` | сразу | сразу | о командах, которые отправляют наружу, о `git.push` и `gh.pr.create` |

  Уровень ничего не ослабляет: правила `deny`, вопросы `taint` и MCP, `orchestra.gates` и доверие к рабочей области действуют на каждом. Если спросить некого, вызов отклоняется.

  Уровень общий для всего, что ход запускает: подагентов любой глубины, скиллов и команд `acceptance_checks`. Они спрашивают того же клиента, а вопрос называет спросившего (`agent`, `task_id`). `git.push` и `gh.pr.create` подагенты и скиллы не получают ни на одном уровне. То, что запустил агент, прочитавший чужой текст, спрашивает о командах с `kind: "taint"`, как он сам.

  Уровень записан в checkpoint'е хода. При `resume` действует более строгий из записанного и присланного (`ask` строже `auto`, `auto` строже `full`); незнакомое записанное значение — `ask`. Если `access` не прислан, ход с записанным уровнем идёт на `ask`: checkpoint — файл в проекте и сам ничего не разрешает. Что прочитано из чужого текста, записано там же; если checkpoint более старого ядра этого не говорит, ход смотрит на разметку в своей истории (`docs/security.md`). Ход, записанный без уровня, идёт на присланном, а без присланного — на старых полях. Ход, записанный как предпросмотр, на любом уровне остаётся предпросмотром (`ask`). Ход, который прочитал чужой текст, на уровне продолжает спрашивать с `kind: "taint"`, как и его перезапущенные задачи; запись об этом, которую не удалось прочитать, значит, что текст был. Подробнее — в `docs/security.md`.
- `provider`, `model`, `reasoning_effort` (string, optional; v29+) — своя модель чата, начиная с этого хода. Чат их запоминает (в файле сессии, не в конфиге), выбор переживает перезапуск, ветка чата (`session.fork`) его наследует. Идущий ход остаётся на модели, с которой начался.

  | прислано | что будет у чата |
  |---|---|
  | ничего | то, что было |
  | `provider` и `model` | они |
  | только `model` | эта модель у провайдера чата, а если его нет — у того, который сейчас у проекта; имя провайдера запоминается |
  | только `provider` | его модель из конфига (`providers.<имя>.model`); нет её — ошибка `no_model` |
  | `provider: ""` или `model: ""`, второго нет или он тоже пуст | модель проекта, какой бы она ни была и ни стала |
  | `provider: ""` и непустой `model` | эта модель у провайдера, который сейчас у проекта |
  | `reasoning_effort` | `minimal` \| `low` \| `medium` \| `high` \| `xhigh` \| `max`; `""` — как у проекта |

  `provider` и `model` — один выбор, `reasoning_effort` — отдельный: он остаётся при смене модели и снимается только сам. Модели, о которой известно, что она его не принимает, он не отправляется.

  Модель чата занимает место `llm:` проекта: на ней идут ход, его подагенты без своей модели, сжатие и окно контекста. То, что конфиг называет отдельно, остаётся как в конфиге: модели `agents`, скиллов, ролей и уровней, `orchestra.planner`, быстрая модель, `fallback_provider`.

  Но в чате, для которого выбран провайдер или модель, такой помощник получает текст чата, только если за его имя и адрес поручился пользователь: они в его `~/.orchestra/config.yml`, проекту доверяют (`workspace.trust`) или их сохранили через Orchestra. Иначе вместо него работает модель чата, и об этом один раз на чат приходит `provider_switched` с `reason: "untrusted"`. Запасной провайдер в этом случае не подменяется ничем: если провайдер чата недоступен, ход и `session.compact` завершаются ошибкой `provider_unavailable` с `needs_trust: true` и именем запасного в `data.fallback`. То же с сервисом эмбеддингов проекта (`embed`): без поручительства `semantic_search` и `memory_search` такого чата ищут по словам и говорят об этом в поле `degraded` результата. Чат без выбора или только с `reasoning_effort` работает, как раньше.

  Ключ для провайдера берётся по тем же правилам, что и для модели проекта (`runtime.set_model`), в том числе в рабочей области, которой не доверяют. Отказ — `InvalidParams`, до начала хода (кроме отказа с `data.fallback`, о котором узнают, только спросив провайдера): чат, его сообщения и прежний выбор не меняются, другой провайдер вместо названного не берётся. `data.reason`:

  - `provider_unavailable` (с `provider`) — провайдера больше нет в конфиге, у него нет адреса или ключа, или его настройки не действуют без доверия к рабочей области; сообщение называет провайдера и причину. Чат продолжает работать с другим `provider` или с `provider: ""`. С `needs_trust: true` отказ снимает и доверие к проекту (`workspace.trust`): файл проекта даёт этому имени адрес, которого нет в настройках пользователя, а без доверия провайдера чата спрашивают только по адресу из них (или из каталога). Ничего при этом не отправлено. `workspace.trust_status` в это время отвечает `trusted: false` и называет этот адрес в `ignored`. Адрес, который пользователь сохранил через Orchestra, доверия не просит, а собственный `llm:` проекта действует, как раньше. С `address_changed: true`: файл проекта дал провайдеру другой адрес после того, как его выбрали для чата, и пользователь за новый адрес не ручался; повторный выбор (`provider` или `model` в сообщении) его принимает. Адрес, который пользователь сменил сам, вопросов не вызывает;
  - `no_model` (с `provider`) — у провайдера нет своей модели, а `model` не прислан.

  Незнакомый `reasoning_effort` — тоже `InvalidParams`. При `resume` действует присланный выбор, а без него — запомненный чатом.

  Окно модели чата core узнаёт у провайдера уже внутри хода (до 4 с при первом обращении): `session.cancel` обрывает и это ожидание, а второе сообщение занятому чату отклоняется сразу.

  Непустой `provider` или `model` в сообщении — ещё и просьба обратиться к провайдеру заново: если его клиент уже перешёл на `fallback_provider`, создаётся новый. Без них чат остаётся на запасном, пока живёт клиент. О запасном тогда говорится снова, даже если чат о нём уже слышал. Присланный выбор принимает и новый адрес провайдера (`address_changed`). Поэтому клиент присылает их, когда человек выбрал модель, а не с каждым сообщением.
- `allow_browser` (bool, optional; v19+) — как у `agent.run`
- `max_steps` (int, optional)
- `max_invalid_retries` (int, optional)
- `max_prompt_bytes` (int, optional)
- `apply_output` / `patch_path` / `profile` — как у `agent.run`
- `resume` (string, optional; v25+) — продолжить ход этой сессии, который не завершился, с его checkpoint'а: `turn_id` (из ответа `session.message` или `resumable_turn_id` в `session.start`) или `"last"`. Ход — тот, что записан в checkpoint'е: его сообщение, `mode`, `profile`, `apply_output` и лимиты; `content` может быть пустым. Запись может только сдержать ход: согласие (`allow_exec`, `allow_browser`) и `patch_path` берутся из этого запроса, правки пишутся на диск, только если `apply` есть и в записи, и в запросе, а `backup` действует, если он есть хотя бы в одном из них. Уровень доступа — см. `access`. Возвращаются staged-правки и граф задач (как у `agent.run`), агент получает `<resume_notice>`; в чат сессии добавляется системное сообщение о продолжении, а вопрос пользователя — только если крах случился до того, как snapshot сессии его записал. Ход другой сессии или прогон `agent.run` — `InvalidParams`; завершённый ход продолжить нельзя. Если в checkpoint'е нет разговора (его писал более старый core, а ход не закончил ни одного шага), он берётся из истории сессии до начала хода; если чат с тех пор ушёл дальше — `InvalidParams`, и история не меняется.

Ошибка хода, который начался (`turn_started` уже был), несёт `data.can_resume` (bool; v29+): есть ли checkpoint, с которого `resume` пойдёт дальше. У отказа до начала хода (сессия занята, нечего продолжать) поля нет; у core до v29 его нет никогда.

Response `result`:

- `turn_id` (string; v25+) — имя хода: его checkpoint для `resume`, его строки в логе событий сессии
- `steps` (int) — число шагов агента
- `applied` (bool)
- `patches` (optional) — diff/patches (при `apply=false`)
- `ops` (optional) — сырые операции
- `apply_response` (optional) — при `apply=true`
- `patch_path` (optional) — при `apply_output=patch`
- `todos` (optional) — чеклист сессии после хода
- `plan_path` (optional) — canonical plan markdown path (`.orchestra/plans/<session-id>.md`)
- `switch_to_build` (optional, legacy) — см. `agent.run`
- `usage` (optional)

Пока ход выполняется, core отправляет уведомления `agent/event` по тому же JSON-RPC соединению; первое — `turn_started` (v27+). Ответ хода core записывает в `ui_messages` сам, чем бы ход ни закончился и есть ли у него ещё клиент: сохранять его клиенту не нужно.

Структура уведомления:

```json
{
  "jsonrpc": "2.0",
  "method": "agent/event",
  "params": {
    "step": 1,
    "type": "message_delta | tool_call_start | tool_call_end | done",
    "content": "...",
    "tool_call_name": "..."
  }
}
```

**Что и где делает вызов (v29+).** Все поля необязательны; клиент, который их не знает, работает как раньше.

- `tool_call_ready` — аргументы вызова разобраны; приходит один раз на вызов, до того как его проверят, спросят о нём или откажут. Несёт `tool_call_id`, `tool_call_name` и `target`. Самих аргументов в нём нет: там бывают тексты файлов и секреты. Согласия он не даёт и не просит.
- `target` (у `tool_call_ready` и `tool_call_completed`): `{path?, start_line?, end_line?, action}`. `action`: `read` (`read`), `create` или `edit` (`write` — `create`, когда файла для этого хода не было, с учётом его непринятых правок), `edit` (`edit`, `fs.rename` с новым именем), `delete` (`fs.delete`), `search` (`grep`, `glob`, `symbols`, `explore`), `run` (`bash`, без пути). `path` — от корня проекта с прямыми слэшами; его нет, когда вызов не называет одного места (поиск по всему проекту, по нескольким путям). У прочих инструментов `target` нет. Его нет и тогда, когда вызов называет путь вне проекта — сам по себе или через ссылку.
- `start_line`, `end_line` (с 1, включительно) — только у `tool_call_completed` удавшихся `write` и `edit`: строки, которые инструмент назвал изменёнными. Когда строки только убраны, есть один `start_line`.
- **Границы проекта** (`architecture.deny`): `write`, `edit`, `fs.rename`, `ast_rename`, `final.patches` и файлы, которые команда изменила в копии проекта, проверяются до записи. Новый импорт через границу отклоняется: ошибка называет файл, строку, обе папки и причину человека; ничего не записано. Связь, которая уже есть в проекте на диске (в Go — у пакета, иначе у файла), новой не считается; при переносе граница судится по новому месту, а то, что файл импортировал через ту же границу до переноса инструментом, новым не считается и после него. Отклоняется и новый код под границей там, где его не прочтёт проверка: в пропускаемой папке или в файле больше 512 КиБ. Если судить нельзя (граф не готов за 2 с, изменены настройки, цель импорта не определить, импорты такого языка не читаются, файлы одного вызова заняли больше 15 с), правка проходит, а ответ инструмента несёт `boundaries` (string, optional) с причиной; для `final.patches` это поле `apply_response.boundaries`, для команды — строка в `stderr`. Правка, перенос или удаление (`fs.delete`) `tsconfig*.json`, `jsconfig*.json`, `package.json`, `go.mod`, `go.work` тоже несёт `boundaries`: импорты, которые от них зависят, заново не проверялись. `session.apply_pending` не проверяется.
- **Результат команды** (`bash`, `exec`, `exec.run`; v29+): `content` — тот же JSON, что вернул инструмент (`exit_code`, `stdout`, `stderr`, `duration_ms`, `truncated`), всегда целиком разбираемый. `stdout` и `stderr` вместе не больше 16 КиБ: `stderr` берёт нужное до половины, остальное — `stdout`; у урезанного потока остаются начало и конец (конца больше), между ними строка `[... N bytes left out ...]`, и `truncated: true`. Разрез идёт по границам символов UTF-8. Ошибка самого вызова (`error: …`, отказ, пропуск), фоновый запуск и остальные инструменты — 256 байт, как раньше. Так же у команды субагента и в `session.trajectory`. В `ui_messages` (и так в `session.get`) у команды остаётся меньше, чем было в событии: `stdout` и `stderr` вместе не больше 4 КиБ, по тому же правилу и тем же JSON с `truncated: true`; `stderr` — не больше половины. Строка о пропущенном там одна, и `N` в ней считается от того вывода, что сохранил инструмент, а не от урезанного для события. У команды, до конца которой ход не дошёл, от напечатанного по ходу так же остаётся 4 КиБ (начало, строка о пропущенном, конец), за ними — `[interrupted]`. Сам инструмент берёт только начало вывода, не больше своего предела (`exec.output_limit_kb`, по умолчанию 100 КиБ на `stdout` и `stderr` вместе; вызов может задать `output_limit_kb`), и остальное отбрасывает с `truncated: true`: у такой команды «конец» — это конец сохранённого, а напечатанного позже (и в `stderr`) нет.
- `exit_code` — только у команды, которая сама завершилась с кодом; у остановленной, прерванной по времени и фоновой его нет.
- **Остановленный вызов** (v29+): когда ход остановили (`session.cancel`, отмена запроса) и вызов из-за этого не дошёл до конца, его `content` — `interrupted`, у команды — то, что она успела напечатать, и последней строкой `[interrupted]`. Так же кончается начатый вызов субагента, когда отменили самого субагента: остановкой хода, `task_cancel`, сменой контракта (`contract_refs`), бюджетом хода или потому, что его перестали ждать; причина — в `error` его `child_done`. Это не ошибка: `error: …` остаётся за вызовом, который не удался сам, в том числе не уложился в отведённое время. Вызов, который к остановке уже закончился удачно, сохраняет свой результат. Те же слова стоят в `ui_messages`.
- `duration_ms` — время самого инструмента, без ожидания ответа человека. Нет у вызова, который не выполнялся (отказ, пропуск), у инструментов, которые спрашивают человека или ждут другого агента, а тот может спросить: `question`, `plan_exit`, `mode_switch`, `contract_freeze`, `update_working_state`, `task`, `task_wait`, `skill_invoke`, `send_message`, `agent_post`, а также у вызова `mcp:*`, во время которого сервер спросил человека (согласие на sampling или elicitation).
- `attachments` — `[{path, mime}]`: снимок `browser.screenshot`, сохранённый в `.orchestra/attachments/` (и в прогоне без `apply`: это запись чата, а не правка проекта). Читается `attachments.get`. Те же `attachments` лежат у блока инструмента в `ui_messages`. Модель получает от инструмента то же, что и раньше. Снимок живёт, пока его называет хоть один сохранённый чат (в сообщениях или в журнале событий: снимок субагента есть только там): удаление чата (`session.close`, очистка по `retention.sessions`) убирает его снимки, кроме тех, что называет другой чат, например ветка; снимок крупнее 10 МБ не сохраняется и не называется. Снимок, оставшийся без чата, core убирает при запуске, когда ему больше недели. Если другой чат не прочитать, снимок остаётся. Файлы, приложенные человеком, по-прежнему убираются при запуске, когда им больше недели.
- `exec/output_chunk` несёт `tool_call_id` своей команды.

**Непринятые правки (pending).** Всё, что ход оставил staged и чего нет на диске, ждёт решения пользователя: `session.apply_pending` или `session.discard_pending`. Это верно для хода, закончившегося как угодно, — ошибкой, отменой, остановкой по лимиту.

- Следующее сообщение непринятые правки не сбрасывает: модель читает и меняет файлы поверх них, а в начале хода получает `<pending_edits>` — список этих файлов. После хода pending — объединение прежних и новых правок, одна запись на файл, diff считается от диска.
- Ход с `apply: true` пишет на диск только то, что изменил сам. Файл, изменённый поверх непринятой правки, записывается целиком, вместе с ней; остальные продолжают ждать.
- `session.rewind` непринятые правки сохраняет; `session.fork` в новую сессию их не копирует.
- Правки переживают перезапуск core: они лежат в снапшоте сессии вместе с хешем той версии файла, от которой сделаны.
- Событие `pending_ops` с `applied: false` заменяет список клиента целиком: в нём все ждущие правки сессии, а не только сделанные этим ходом; пустые `ops` и `diff` — больше ничего не ждёт. `applied: true` говорит о том, что записал ход; если после него что-то ещё ждёт, в конце хода придёт `pending_ops` с `applied: false`.
- `turn_paths` (string[]; v27+) — файлы, в которых ждёт только сделанное последним ходом. В остальных есть правка одного из прежних ходов — и в тех, которые этот ход менял дальше: принять такой файл значит принять и её. Клиент, который принимает правки сам (доступ «Авто»), принимает только эти пути — `session.apply_pending` с `paths`; пустой список — ничего. До v27 поля нет.

### `session.cancel`

Прерывает текущий ход (no-op, если сессия простаивает).

`params`:

- `session_id` (string)

Response `result`: `null`

### `session.interject`

Передаёт сообщение идущему ходу сессии (v26). Ход не прерывается: модель получает сообщение на следующем шаге — перед очередным вызовом модели, никогда посреди ответов на её tool calls. Финальный ответ, пришедший, пока сообщение ждёт, ход не завершает: модель получает сообщение и отвечает снова.

`params`:

- `session_id` (string)
- `content` (string)

Response `result`:

- `accepted` (bool) — ход взял сообщение. `false`, если хода нет или он уже за последним шагом: тогда клиент отправляет сообщение следующим ходом (`session.message`).
- `id` (string, при `accepted`) — вернётся в событии `user_message`, когда сообщение дойдёт до модели.

Принятое сообщение, до которого ход так и не дошёл (отмена, ошибка, лимит шагов), core не хранит: клиент знает, что отправлял, и по `user_message` видит, что дошло. В `ui_messages` дошедшее сообщение записывается строкой `{role: "system", system_kind: "interjection", text}` там, где его получила модель: `role: "user"` сдвинул бы подсчёт ходов, по которому работают `session.fork` и `session.rewind`.

### `session.apply_pending`

Записывает непринятые правки сессии на диск — все или только названные. Запись атомарна: либо все выбранные файлы, либо ни одного. Файл, изменённый на диске с тех пор, как правка сделана, — ошибка `StaleContent`, `data.paths` называет такие файлы; ничего не записано, правки продолжают ждать.

`params`:

- `session_id` (string)
- `backup` (bool, optional)
- `paths` (string[], optional) — применить только правки этих файлов; пустой список — применить все. Путь — относительно workspace или абсолютный внутри него; имя без каталога принимается, только если так заканчивается путь ровно одного ждущего файла. Путь, который не называет ни одной правки или подходит нескольким, — ошибка `InvalidParams`, и не применяется ничего

Response `result`:

- `applied` (bool) — false, если ничего не ждало
- `apply_response` (optional) — при `applied=true`
- `remaining_ops` (optional) — что осталось в pending после выборочного применения

### `session.discard_pending`

Отбрасывает непринятые правки сессии, ничего не записывая на диск («отклонить всё» в VS Code / TUI). С `paths` отклоняет только эти файлы, остальные продолжают ждать.

`params`:

- `session_id` (string)
- `paths` (string[], optional) — отклонить только правки этих файлов, пути — как у `session.apply_pending`; пустой список — отклонить всё

Response `result`:

- `discarded` (bool) — false если отклонять было нечего
- `remaining_ops` (optional) — что осталось в pending после выборочного отклонения

### `session.compact`

Принудительно запускает ModeCompaction над LLM-историей сессии и сохраняет sticky-checkpoint. `ui_messages` не трогаются: сжимается то, что уходит в модель, а не то, что видит пользователь.

Пока идёт сжатие, сессия занята, как во время хода: `session.message` отвечает «session is busy», `session.cancel` останавливает сжатие. Отменённое, неудавшееся или не записанное на диск сжатие — ошибка, и история остаётся прежней.

`params`:

- `session_id` (string)
- `query` (string, optional) — подсказка о цели для саммари

Response `result`:

- `session_id` (string)
- `before_msgs` / `after_msgs` (int)
- `before_bytes` / `after_bytes` (int, optional)

### `session.history`

Возвращает накопленную историю сообщений сессии.

`params`:

- `session_id` (string)

Response `result`:

- `session_id` (string)
- `messages` (array of `{role, content}`)

### `session.rewind`

Откатывает UI-проекцию и LLM history к user-checkpoint (сообщения после индекса удаляются; assistant-ответы после checkpoint тоже).

`params`:

- `session_id` (string)
- `ui_message_index` (int) — inclusive; должен указывать на `role=user` в `ui_messages`

Response `result`:

- `session_id` (string)
- `ui_messages` (int)
- `history_messages` (int)

### `session.fork`

Копирует историю сессии до (но не включая) user-checkpoint в новую сессию, не трогая оригинал. Ненавязчивый аналог `session.rewind` — читает исходную сессию из памяти (Manager); если её с тех пор сохранил другой процесс, core сначала перечитывает файл.

Возвращённая ветка **не регистрируется** в Manager — клиент подхватывает её следующим `session.start`.

`params`:

- `session_id` (string)
- `ui_message_index` (int) — exclusive; должен указывать на `role=user` в `ui_messages`

Response `result`:

- `session_id` (string) — id новой ветки
- `parent_id` (string)
- `ui_messages` (int)
- `history_messages` (int)

Пример:

```json
{"method": "session.fork", "params": {"session_id": "abc123", "ui_message_index": 2}}
```

```json
{"result": {"session_id": "def456", "parent_id": "abc123", "ui_messages": 2, "history_messages": 2}}
```

### `session.search`

Ищет сообщения, содержащие запрос, во всех сохранённых сессиях воркспейса.

`params`:

- `query` (string) — обязателен, непустой после `TrimSpace`
- `insensitive` (bool, optional) — регистронезависимый поиск (по умолчанию false)
- `include_all` (bool, optional) — искать также в reasoning/tool-блоках, а не только в тексте сообщений
- `limit` (int, optional) — максимум хитов; 0 — без ограничения

Response `result`:

- `hits` (array of `{session_id, title, updated_at, msg_count, model, index, role, snippet}`) — `index` — позиция в `ui_messages`, тот же индекс, что принимают `session.fork` и `session.rewind`. `msg_count`/`model` (оба `omitempty`) — то же, что рисует пикер сессий рядом с заголовком; они едут вместе с хитом, потому что поиск и так распарсил весь файл, иначе клиент читает все сессии второй раз ради двух полей

Пример:

```json
{"method": "session.search", "params": {"query": "u2"}}
```

```json
{"result": {"hits": [{"session_id": "abc123", "title": "original task", "updated_at": "2026-09-06T12:00:00Z", "index": 2, "role": "user", "snippet": "u2"}]}}
```

### `session.trajectory`

Возвращает append-only событийный лог сессии — sidecar-файл `.orchestra/sessions/<id>.events.jsonl`, который core пишет рядом со снапшотом сессии. Схема снапшота (`session.get`/`session.history`) этим не затрагивается и остаётся на v4 — лог не часть неё, а отдельный файл.

`params`:

- `session_id` (string) — обязателен, непустой после `TrimSpace`
- `turn_id` (string, optional; v29+) — только события этого хода: те, что его называют, и не называющие никакого, пока он шёл. Без поля — всё. Неизвестный ход — `events: []`, не ошибка.

Response `result`:

- `recorded` (bool) — `false` означает, что для этой сессии лога нет и не будет: сессия либо создана до появления этой фичи (у неё есть история, но нет sidecar-файла), либо не существует. Сессия, у которой ещё не было ни одного хода, — это `recorded: true, events: []`: лог заводится первым запуском агента, и до этого «ничего не произошло» — правда, а «сессия старше лога» — нет. Клиент должен показать разные сообщения для `false` и для пустого `true`, а не одну пустую таблицу.
- `events` (array of `{seq, time_ms, type, source, data}`) — никогда не `null`, пустой лог сериализуется как `[]`
- `unreadable` (int, опционально) — сколько строк лога не удалось разобрать; их нет в `events`. Поля нет, когда лог цел: клиент, получивший его, показывает неполный лог и должен об этом сказать

Пример:

```json
{"method": "session.trajectory", "params": {"session_id": "abc123"}}
```

```json
{"result": {"recorded": true, "events": [{"seq": 1, "time_ms": 1757500000000, "type": "agent/event", "source": "core", "data": {"type": "done"}}]}}
```

### `session.close`

Останавливает текущий ход (если есть), дожидается его конца (до 10 секунд) и удаляет сессию. Идемпотентен — если сессия не найдена, возвращает OK. Если ход не остановился, файлы не удалились или ход этой сессии заканчивает другой процесс, возвращает `ExecFailed`; сессия остаётся целой, вызов можно повторить.

`params`:

- `session_id` (string)

Response `result`: `null`

### `index.graph`

Граф знаний о коде (CKG) для вкладки Graph. Читается из `.orchestra/ckg.db` рабочего пространства (если его сделала более новая версия — из `.orchestra/ckg.v6.db`, см. `db_path` в `index.status`); ничего не индексирует.

`params`:

- `level` (string, optional) — `file` (по умолчанию) или `symbol`.

Response `result`:

- `available` (bool) — `false`, если у рабочего пространства ещё нет графа; `nodes` и `links` тогда пустые (`[]`, никогда не `null`).
- `level` (string) — уровень, на котором построен ответ.
- `nodes` (array of `{id, group, name, meta}`) — на уровне `file` группы `folder` и `file`; на уровне `symbol` ещё `func`, `method`, `struct`, `interface`, `test`. `id` файла и папки — путь от корня с прямыми слэшами; `id` символа — его FQN.
- `links` (array of `{source, target, relation, weight?}`) — на уровне `file`: `in_folder` (файл или папка → родительская папка) и отношения между файлами (`calls`, `uses`, …) с `weight` — числом символьных связей, которые они заменяют; на уровне `symbol`: `in_file` и отношения между символами без `weight`.
- `stats` (object) — счётчики индекса: `available`, `files`, `nodes`, `edges`, `embeddings`, `missing_embeddings`, `funcs`, `types`, `packages`, `tests`, `langs` (`{язык: файлов}`). Тот же набор, что у `index.status`, без `db_path`.
- `meta` узла (ключи v29+): у файла `file`, `language`, `symbols`; у папки `path`, `files`; у символа `name`, `fqn`, `file`, `line_start`, `line_end`, у функций и методов ещё `calls_out`, `calls_in`.
- У узла `file` (v29+): `lines`, `bytes` — по файлу на диске сейчас (последняя строка без перевода строки тоже строка; пустой файл — `0`), `language`. Если файла на диске уже нет, `lines` и `bytes` отсутствуют; у файла крупнее 8 МБ есть `bytes`, а `lines` отсутствует — строки не считались.
- `folder_links` (v29+; array of `{source, target, weight}`) — импорты между папками; `"."` — корень, узла папки у него нет. `weight` — число разных пар «файл → то, что он импортирует там». Ссылок папки на себя нет, `testdata` и `vendor` не считаются. Связи есть только у языков, импорты которых читаются (Go, Python, JavaScript, TypeScript): Go-импорт называет пакет, поэтому суммой связей файлов это не получить.
- `other_files` (v29+; array of `{path, bytes}`) — файлы проекта, у которых нет узла `file`: документы, настройки, данные, код крупнее 512 КБ, `testdata`. Только имена и размеры. Исключённое `exclude_dirs` и ignore-файлами (`.gitignore`, `.orchestraignore`), `.git`, `.orchestra`, `node_modules` и файлы с ключами (`.orchestra.env`, `.orchestra.local.yml`) не входят; ссылки не проходятся. Сначала файлы верхних папок. Не больше 20 000; `other_truncated` — были ещё.
- На уровне `symbol` и без графа `folder_links` и `other_files` — `[]`. `other_files` — `[]` и пока проект не проиндексирован (в графе нет файлов и этот core ещё не проходил по дереву): иначе «прочими» оказались бы все файлы.

Пример:

```json
{"method": "index.graph", "params": {"level": "file"}}
```

```json
{"result": {"available": true, "level": "file", "nodes": [{"id": "internal/core", "group": "folder", "name": "core"}, {"id": "internal/core/core.go", "group": "file", "name": "core.go"}], "links": [{"source": "internal/core/core.go", "target": "internal/core", "relation": "in_folder"}, {"source": "internal/core/core.go", "target": "internal/core/rpc_handler.go", "relation": "calls", "weight": 12}]}}
```

### `index.outline`

Символы одного файла из графа плюс превью исходника каждого символа. Вкладка Graph читает это, когда выбран файл: список функций, типов и тестов и первые строки каждого.

`params`:

- `path` (string) — путь файла от корня рабочего пространства с прямыми слэшами (`id` узла-файла из `index.graph`). Путь наружу рабочего пространства отклоняется (`PathTraversal`).
- `symbol` (string, optional; v29+) — `fqn` символа этого файла. В ответе только он, и `preview` — весь его текст, не больше 256 КБ (обрезается по границе символа UTF-8, тогда `truncated: true`). Нет такого символа в проиндексированном файле — `InvalidParams`; файла нет в графе — пустой ответ, как без `symbol`.
- Строки символов граф берёт из того содержимого, которое он прочитал. Если файл на диске с тех пор изменился (v29+), core сначала заново читает в граф этот один файл и строит ответ по нему. Если и после этого содержимое не совпадает (файл меняется прямо сейчас, перечитать не вышло, файла нет или он крупнее 2 МБ) или запрошенный символ из файла пропал, символ приходит без `preview` и с `stale: true`; `line_start` и `line_end` у него тогда старые. То же для превью в 40 строк. С `preview: false` файл не сверяется.
- `preview` (bool, optional) — `false` возвращает список символов, не читая файл.

Response `result`:

- `available` (bool) — файл есть в графе.
- `path`, `language` (string)
- `lines`, `bytes` (int) — размер файла; `0`, если файл не прочитан (нет на диске, каталог, больше 2 МБ).
- `symbols` (array of `{name, fqn, kind, line_start, line_end, calls_out, calls_in, complexity?, links?, preview?, truncated?, stale?}`) — по возрастанию `line_start`. `complexity` (v29+) — число ветвлений функции или метода (`0` — их нет); поля нет у остальных символов и там, где ветвления не считаются. `preview` — не больше 40 строк символа, суммарно не больше 2000 строк на ответ; `truncated` — превью обрывается раньше `line_end`, в том числе когда на символ не осталось строк и `preview` нет вовсе.
- `links` (array of `{relation, dir, name, path, line}`, optional) — связи символа страницы и стилей (`kind`: `element`, `style`, функции скрипта страницы): `relation` — `styled_by` (элемент → правило CSS) или `uses` (функция → элемент); `dir` — `out`, если символ источник, `in` — если цель; `name`, `path`, `line` — другой конец. Не больше 30 на символ.

Пример:

```json
{"method": "index.outline", "params": {"path": "internal/core/core.go"}}
```

```json
{"result": {"available": true, "path": "internal/core/core.go", "language": "go", "lines": 412, "bytes": 11238, "symbols": [{"name": "New", "fqn": "internal/core.New", "kind": "func", "line_start": 61, "line_end": 140, "calls_out": 18, "calls_in": 4, "complexity": 9, "preview": "func New(cfg *config.ProjectConfig) (*Core, error) {", "truncated": true}]}}
```

### `index.search`

Функции и типы проекта по части имени (v29+). Читается из графа; ничего не индексирует.

`params`:

- `query` (string) — часть имени. Регистр не важен, в том числе у кириллицы; все знаки, включая `%`, `_` и `\`, означают сами себя. Пустая строка или пробелы — пустой ответ.
- `limit` (int, optional) — не больше 50; `0` или нет поля — 50.

Response `result`:

- `available` (bool) — есть граф кода.
- `symbols` (array of `{name, fqn, kind, path, line}`, `[]` когда ничего нет) — сначала имя, равное запросу, потом начинающиеся с него, потом содержащие его; у метода учитывается и его имя без типа. `kind`: `func`, `method`, `struct`, `interface`, `type`. `testdata` и `vendor` не входят.

```json
{"method": "index.search", "params": {"query": "reload", "limit": 20}}
```

### `project.check`

Состояние проекта: что в нём не так, по критериям. Обновляет граф кода, считает по нему находки и сравнивает их с тем, что было известно раньше. Модель не участвует, команды проекта не запускаются, поэтому ни согласие, ни доверие не нужны. Последний отчёт лежит в `.orchestra/check.json`, то, с чем сравнивают, — в `.orchestra/arch_baseline.json`.

`params`:

- `last` (bool, optional) — вернуть последний отчёт, ничего не проверяя.

Response `result`:

- `available` (bool) — есть граф кода. Без него проверять нечего.
- `report` (object, optional) — нет, если графа нет или с `last` ещё не было ни одной проверки:
  - `at` (string, RFC 3339), `first` (bool) — первая проверка: сравнивать было не с чем, всё найденное записано как известное.
  - `criteria` (array of `{name, state, problems?, hints?, new?, accepted?, why?}`) — `name`: `build`, `tests`, `arch`, `logic`, `clones`, `security`, `fragile`. `state`: `good`, `problems`, `hints` или `unchecked`; `why` говорит, чего проверка не видела; рядом с `good` это пометка, а не оговорка. Сейчас проверяются `arch` и `logic`, остальные отвечают `unchecked`.
  - `findings` (array) — `id` (не меняется, пока жива сама находка, даже если строки сдвинулись), `criterion`, `kind` (`cycle`, `layer_break`, `hub`, `heavy_func`), `level` (`problem` или `hint`), `status` (`new`, `known`, `accepted`), `subject`, `units[]`, `places[{file, line}]`; у `cycle` — `circle[]` и `cut[{from, to, at}]`, самый дешёвый найденный набор импортов, которые его разрывают; у `hub` — `in`, `out`; у `heavy_func` — `lines`, `complexity`.
  - `fixed` (array, optional) — было известно, теперь не находится.
  - `coverage` — по языкам: `linked`, `external`, `unresolved` импорты; `unread` — языки, импорты которых не читаются, с числом файлов.
  - `categories` (v29+; array of `{name, state, score?, partial?, problems?, hints?, new?, counts?}`) — всегда восемь, по порядку: `build`, `tests`, `security`, `arch`, `clean`, `fragile`, `deps`, `docs`. `state` — те же четыре значения, что у `criteria`; `score` — от 0 до 10 с одним знаком, нет его только у `unchecked`; `partial` — проверено не всё, и оценка не выше 8. Принятые находки не считаются. Сейчас оцениваются:
    - `arch`: 10 − 1,5 за проблему − 0,25 за подсказку; `counts`: `cycles`, `layer_breaks`, `hubs`. Если связано слишком мало импортов, то без находок категория `unchecked`, а с находками — `partial`. `partial` она и тогда, когда среди своего кода проекта (не тесты, не генерируемое, не html и не css) есть языки, импорты которых не читаются.
    - `clean` (находки `logic` и `clones`): 10 − 0,1 за сложную функцию − 0,05 за повтор; `counts.heavy`. Повторы пока не ищутся, поэтому всегда `partial`.
    - `tests` и `docs` — `unchecked`, если Go меньше половины строк своего кода проекта (не тесты, не генерируемое, не html и не css).
    - `tests` (только Go): 10 − 10 × доля пакетов без `_test.go`; `counts`: `packages`, `without_tests`. Тесты не запускаются, поэтому всегда `partial`.
    - `docs` (только Go): 10 × доля пакетов с комментарием перед `package`; `counts`: `packages`, `without_docs`. Пакет, ни один файл которого не прочитан, в долю не входит; если что-то не прочитано — `partial`, а если не прочитано ничего — `unchecked`.
    - `build`, `security`, `fragile`, `deps` — пока `unchecked`.
  - `total` (v29+, number, optional) — среднее по категориям с оценкой; нет, если таких нет. `checked` (v29+) — сколько их; поля нет, если ни одной.
  - `size` (v29+, optional: нет, когда в графе нет файлов) — по файлам графа кода (с учётом `exclude_dirs` и ignore-файлов): `files`, `lines`, `folders` (папки, в которых или ниже которых есть такие файлы, без корня), `links` (разные пары «файл → что из проекта он импортирует»; в Go — пакет), `languages[{name, files, lines}]` по убыванию строк (`tsx` входит в `typescript`, `jsx` — в `javascript`).
  - `shape` (v29+, optional) — тип архитектуры, только если есть пакеты Go, Go — не меньше половины строк своего кода и хоть один пакет прочитан: `kind` (`library`, `monolith`, `modular_monolith`, `several_programs`), `layered` (от пяти папок со своим кодом на языках, импорты которых читаются, и в круги входит меньше десятой части таких папок; круг между файлами одной папки считает и её; `false`, если связано слишком мало импортов), `programs` (пакеты `main`, кроме лежащих в тестах и примерах), `modules` (модули Go). `modular_monolith` — одна программа и от пяти таких папок.
  - В отчёте, записанном прежней версией, полей v29 нет. Модели (`project_check`) оценки не передаются.

Порядок слоёв берётся из `architecture.layers` в `.orchestra.yml` (префиксы путей сверху вниз), границы — из `architecture.deny` (`{from, to, why?}`: код из `from` не импортирует код из `to`; списки пользователя, проекта и `.orchestra.local.yml` действуют вместе). `good` у `arch` — только если у каждой границы код есть с обеих сторон и весь прочитан. Иначе `why` называет границу и то, чего проверка не видела (папки нет или имя отличается регистром, код закрыт ignore-файлом или `exclude_dirs`, лежит в `build`, `dist`, `vendor` и подобных, файл больше 512 КиБ, импорты языка не читаются, импорт из `from` никуда не привязан — тогда с файлом и строкой; относительный путь явно мимо `to`, стили, картинки и данные не считаются), без находок состояние — `unchecked`, а пропавшее нарушение такой границы остаётся известным и не попадает в `fixed`. То же, если `project_root` в настройках сменился: ядро нужно перезапустить. Тесты кодом стороны не считаются. Папка с именем вывода сборки (`build`, `dist`, `target`, `.venv` и подобные, но не `vendor`), которую git сам игнорирует (правилом о ней или её собственным `.gitignore` на всё содержимое) и в которой у него ничего нет, оценку не меняет: `why` её только называет. Пока такая папка с кодом лежит под `from`, нарушение исправлено, лишь если его файл на месте и прочитан без этого импорта или виден под новым именем; иначе оно остаётся известным, `arch` — `unchecked`, а `why` называет его `id`, все такие папки и оба выхода: `project.accept` или одна проверка без этих папок. Без git, без его ответа (за 10 с — тогда `why` говорит о времени), во вложенном репозитории, для папки, названной самой границей, или если другого кода у стороны нет, — `unchecked`. Не видны проверке и не называются: импорты в `<script type="module">` файлов HTML, импорты файлов в UTF-16, `import(переменная)` и имя пакета, которого никто не знает (оно считается чужим). То же из терминала: `orchestra check [--json] [--all] [--accept <id> --reason "…"]`.

### `project.accept`

`{id, reason?}`. Помечает находку последней проверки как задуманную: дальше она показывается отдельно, с причиной, и не считается проблемой. Нарушение границы, которого последняя проверка не видела, так не помечается, а забывается: человек говорит, что файл удалён; если оно появится снова, оно новое. Ответ `{accepted: true}`; неизвестный `id` — ошибка `ExecFailed`.

### `attachments.store`

Сохраняет байты файла под `<workspace>/.orchestra/attachments/<unix-ms>-<имя>` и возвращает вложение для `session.message.attachments[]`. Для клиентов без своей файловой системы — браузера и web view десктопа, где перетаскивание, вставка и выбор файла дают байты, но не путь в рабочем пространстве. Core пишет только внутрь рабочего пространства; лимит 20 МБ, как у хоста VS Code и у рендерера.

`params`:

- `name` (string) — имя файла от клиента; берётся только базовое имя, небезопасные символы заменяются на `_`, пробелы на `-`; без расширения оно берётся из `mime` (`image/png` → `.png`), иначе `.bin`.
- `mime` (string, optional)
- `data_base64` (string) — содержимое в base64, непустое.

Response `result`:

- `name` (string) — имя, под которым файл сохранён (без метки времени)
- `path` (string) — абсолютный путь
- `rel` (string) — путь от корня рабочего пространства с прямыми слэшами
- `ext` (string, optional) — расширение без точки, в нижнем регистре
- `kind` (string) — `image` или `file`
- `size` (int) — байт записано

Ошибки: `InvalidParams` для пустых, не-base64 и слишком больших данных; `PathTraversal`, если итоговый путь вышел бы за корень (по построению не случается).

### `attachments.get`

v29+. Отдаёт картинку из `<workspace>/.orchestra/attachments/`; только читает.

`params`:

- `path` (string) — путь, как его назвали событие или строка чата: от корня проекта (`.orchestra/attachments/…`) или абсолютный внутри этой папки (так отвечает `attachments.store`).

Response `result`:

- `mime` (string) — по содержимому, а не по имени: `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/bmp`
- `data` (string) — содержимое в base64

Ошибки: `PathTraversal` — путь вне папки, с `..`, с другим регистром имени папки, через ссылку, ведущую из неё, или не файл; `NotFound` — файла нет; `InvalidParams` — не картинка или больше 10 МБ.

## Ошибки

### Стандартные JSON-RPC

- `-32700` Parse error
- `-32600` Invalid Request
- `-32601` Method not found
- `-32603` Internal error

Для `Parse error` и `Invalid Request` `id` в ответе всегда `null` (если id определить нельзя или request некорректный).

### Ошибки Orchestra (server errors)

Orchestra использует диапазон `-32000..-32099`.

| protocol.ErrorCode | JSON-RPC error.code |
|---|---:|
| `InvalidLLMOutput` | `-32001` |
| `StaleContent` | `-32002` |
| `AmbiguousMatch` | `-32003` |
| `PathTraversal` | `-32004` |
| `ExecTimeout` | `-32005` |
| `ExecFailed` | `-32006` |
| `NotInitialized` | `-32007` |
| `ExecDenied` | `-32008` |
| `AlreadyInitialized` | `-32009` |
| `ProtocolMismatch` | `-32010` |
| `AlreadyExists` | `-32011` |
| `NotFound` | `-32012` |
| `InvalidParams` | `-32602` (JSON-RPC standard) |
| (прочее) | `-32099` |

Payload (в `error.data`) для ошибок из `protocol/`:

```json
{
  "code": "NotInitialized",
  "data": {"method":"agent.run"}
}
```

## Workflow methods (v4+)

Workflows orchestrate skills as a DAG of stages defined by YAML in
`.orchestra/workflows/<name>.yaml` (project) or `~/.orchestra/workflows/`
(user), or are built into the program (`pipeline`). The runner executes stages
in cohort-parallel topological order with marker-based completion routing
(advance / loop / fail / redo:<id>). The file format is in `docs/skills.md`.

### `workflow.list`

`params`: `{}` (or omit)

Response `result`:

```json
{
  "workflows": [
    {"name": "tdd_feature", "description": "...", "stages": ["spec","tests","execute"], "source": "/path/to/file.yaml"},
    {"name": "pipeline", "description": "Built in: ...", "stages": ["investigator","coder","critic"], "source": "built-in"}
  ]
}
```

`source` is the file, or `"built-in"` for a workflow that comes with the
program. A file of the same name takes the built-in's place.

### `workflow.run`

`params`:

- `name` (string, required) — workflow name as registered by `workflow.list`.
- `arguments` (string, required) — user task; passed to every stage as the initial `$ARGUMENTS`.
- `apply` (bool, optional, default false) — when true, what the stages staged is written to disk once, with backups, after the last stage; a workflow that fails writes nothing. Otherwise nothing is written. While the workflow runs its stages stage either way: a stage's command runs in a shadow of the workspace that carries the staged edits (see "Commands in a preview").
- `allow_exec` / `allow_web` / `allow_browser` (bool, optional) — per-call policy that filters the tool list each stage may invoke.
- `access` (string, optional; v29+) — `ask` | `auto` | `full`, as in `session.message`: the level every stage runs at. It decides in place of `apply`, `allow_exec` and `allow_web`, which are then not read, and over `exec.confirm: false` and `web.confirm: false`: at `ask` nothing is written, at `auto` and `full` what the stages staged is written after the last one. What it leaves to the person arrives as `permission/request` with `agent: "stage:<skill>"`. Any other value is `InvalidParams`; empty or absent, the flags decide as before.

Each stage runs as a child of the call, on a layer of its own that commits into the workflow's turn when the stage succeeds and is dropped when it fails. Beside `workflow/stage_start` / `workflow/stage_done`, the client receives the child's `agent/event` stream: `child_started` (`subagent_type: "stage:<skill>"`), its step events scoped to the child, and `child_done`.

Errors:

- `NotFound` (-32012) — workflow or one of its stages' skills is unknown.
- `InvalidParams` (-32602) — empty name/arguments, or `loop_until_marker` references a skill without `completion_markers` (a `verdict` stage needs none).
- A stage whose child was stopped before it finished (step limit, circuit breaker) fails the workflow; the error carries what the child had so far.

Response `result`:

```json
{
  "name": "tdd_feature",
  "outputs": {"spec": "...", "tests": "...", "execute": "..."},
  "final_stage": "execute",
  "failure_reason": "",
  "stages": [{"stage_id":"spec","attempt":1,"marker":"PLAN READY","action":"advance","output_kb":2}],
  "duration_ms": 41213
}
```

Streaming: emits `workflow/stage_start` and `workflow/stage_done` notifications.

### `skill.list`

`params`: `{}` (or omit)

Response `result`:

```json
{
  "skills": [
    {
      "name": "spec_writer", "description": "...", "tools": ["read","grep"],
      "provider": "", "model": "", "completion_markers": ["PLAN READY"],
      "origin": "project"
    }
  ]
}
```

### Commands in a preview

A turn with `apply: false` (`agent.run`, `session.message`) stages its edits and, with `exec.shadow` on (the default), runs its commands in a shadow of the workspace: a copy that carries the turn's staged edits and leaves out `.git`, `.orchestra` and `exclude_dirs`. The command sees the edits the model made; the files it writes come back as staged edits (a `tool_call_completed` for `bash` says which in its stderr trailer) — except build output: what the project's `.gitignore` files name or an excluded directory holds, a binary, a file over 1 MiB stays in the shadow, and the trailer says so — and the workspace is untouched. An excluded directory of dependencies (`node_modules`, `vendor`, `.venv`) is linked in, not copied, so a command that writes *into* one (`npm install`) writes into the workspace's own; the turn's staged edits never do. One in which a search of three levels and at most 50,000 directories finds a repository is not linked whole: the directories on the way to it are real in the shadow, without the `.git`; the directories in them are linked and the files copied. So an entry a command adds or a file it changes in such a directory itself stays in the shadow (`npm install` there does not reach the workspace's own), while a write into a directory that is still linked reaches the workspace. git in the shadow looks for no repository above the shadow, the workspace or a linked directory (`GIT_CEILING_DIRECTORIES`); a command for which that list would pass 30,000 characters is refused, with the reason. Any other excluded directory (`dist`, `build`) is copied while all of them together stay within 5000 files / 128 MiB; past that the commands do not see it, and the trailer says so. With `exec.shadow: false` the core refuses every command in a preview, as before. A workspace too large to copy (20k files / 512 MiB) is refused the same way, with the reason. The git and gh tools that change the repository (`git.commit`, `git.checkout`, `git.push`, `git.worktree.add/remove/prune`, `gh.pr.create`, and `git.branch` to create or delete) have no copy to work on and are refused in a preview whatever `exec.shadow` says.

A worker's verification runs in the same place: in a preview, `go build`, the affected tests, `tsc --noEmit` and the WorkOrder's `acceptance_checks` run in the worker's own shadow (each task layer has one), and the integration check of `task_wait` in the turn's, against the staged edits. Without a shadow the preview keeps the `go build -overlay` path and reports `tsc` and the acceptance checks as skipped. An integration check the turn ended before is reported with `"status": "skipped"` and the reason, not omitted. A task layer's commands run in the layer's shadow in any turn that stages, `apply: true` included: the layer's edits are on no disk until it commits.

### `skill.invoke`

Runs a single skill end-to-end as one child agent turn — the same runner
the `skill_invoke` tool uses inside a turn. Always dry-run (the child writes
to the in-memory overlay). Useful for one-shot subtasks without spinning up a
full workflow. The client sees the skill as a child: `child_started`
(`subagent_type: "skill:<name>"`), its step events scoped to the child,
`child_done`.

`params`:

- `name` (string, required)
- `arguments` (string, optional) — то, что человек набрал после имени команды; подставляется в `$ARGUMENTS`. Пустое значение допустимо: файл команды несёт свои инструкции сам.

`output` — ответ ребёнка: его `task_result`, иначе его заключительные слова (final-конверт разворачивается до `summary`).
- `allow_exec` / `allow_web` / `allow_browser` (bool, optional)
- `access` (string, optional; v29+) — `ask` | `auto` | `full`, as in `session.message`. It decides in place of `allow_exec` and `allow_web`, and over `exec.confirm: false` and `web.confirm: false`. The skill's edits stay a preview at every level. What the level leaves to the person arrives as `permission/request` with `agent: "skill:<name>"`. Any other value is `InvalidParams`; empty or absent, the flags decide as before.

Errors: `NotFound` (-32012), `InvalidParams` (-32602).

Response `result`:

```json
{
  "skill": "debugger",
  "output": "...assistant final text or task_result payload...",
  "marker": "ROOT CAUSE",
  "steps": 6
}
```

## Streaming events (server → client notifications)

While `agent.run` or `session.message` is in progress, the core may emit
JSON-RPC notifications to the client (no `id` field, one-way).

### `agent/event`

The params are `wire.AgentEvent` (protocol/wire/events.go; `AgentEvent` in the generated TypeScript). `step`, `type`, `content` and `tool_call_index` are always present; every other field only when it has a value.

| Field | Type | Description |
|---|---|---|
| `step` | int | Current agent loop step number |
| `type` | string | One of the kinds below (`wire.EventTypes()`) |
| `content` | string | Type-specific payload (string), used for most kinds |
| `data` | object | Type-specific structured payload: `wire.PendingOps` for `pending_ops`, `wire.Usage` for `step_usage` / `context_estimate`, `wire.ModeRoute` for `mode_route`, `wire.TurnStarted` for `turn_started`, `wire.UserMessage` for `user_message`, `wire.ProviderSwitched` for `provider_switched` |
| `error` | string | The message of an `error` event, or a failed child's error on `child_done` |
| `session_id` | string | Present for `session.message` turns; omitted for one-shot `agent.run` |
| `turn_id` | string | Sortable id for this `agent.run` or `session.message` invocation |
| `tool_call_id`, `tool_call_name`, `tool_call_index`, `args_delta`, `diagnostics` | optional | Set for tool-call-related kinds; `diagnostics` is `[]wire.ToolDiagnostic` after an edit |
| `scope`, `task_id`, `parent_tool_call_id`, `parent_task_id`, `subagent_type`, `tier`, `model`, `status`, `depth`, `agent`, `parent_agent`, `waiting_for`, `reason`, `lesson_promote_suggestion`, `playbook_promote_suggestion` | optional | Child scope (v12+, `scope: "child"` on every event a subagent emits) and the `child_*` lifecycle |
| `channel`, `from`, `to`, `kind` | optional | `agent_message` |
| `task_ids`, `rejected` | optional | `workorders_relayed` |
| `workers`, `files`, `summary` | optional | `integration_verify` |

### Event types

| `type` | Emitted when | Notable fields |
|---|---|---|
| `turn_started` | A session's turn began: the first event, right after the person's message got its place in the chat (v27) | `data` = `{turn_id, ui_message_index}` — the index `session.rewind` and `session.fork` take |
| `message_delta` | LLM streamed a token of assistant text | `content` |
| `reasoning_delta` | LLM streamed a token of its visible reasoning; what a model writes between `<think>` tags at the start of its text comes as this too | `content` |
| `tool_call_start` | LLM declared intent to call a tool | `tool_call_name`, `tool_call_id` |
| `tool_call_delta` | More argument bytes for in-progress call | `args_delta` |
| `tool_call_ready` | The call's arguments are whole; it has not been checked or run yet (v29) | `tool_call_name`, `tool_call_id`, `target` — never the arguments |
| `tool_call_completed` | Agent loop finished `tools.Call` | `tool_call_name`, `tool_call_id`, `content` (truncated preview, 256 bytes; v29: a command's result is JSON, see «Результат команды»); v29: `target`, `exit_code`, `duration_ms`, `attachments` — see «Что и где делает вызов» |
| `step_done` | End of one agent loop iteration | `content` ∈ {tool_call, final, invalid, final_retry} |
| `pending_ops` | Agent finalized patches (dry-run or pre-apply) | `data` = `{ops: [...], diff: [{path, before, after}], applied: bool, turn_paths: [...]}`; see «Непринятые правки» for `turn_paths` (v27) |
| `step_usage` | Provider reported token usage for a completed LLM call | `data` = `{prompt_tokens, completion_tokens, total_tokens, cached_prompt_tokens, cache_write_tokens, cost_usd, context_tokens?}` — measured, provider-reported numbers only; `context_tokens` is the window of the model that answers (the gauge's ceiling) — the fallback's from a `provider_switched` on — absent when unknown |
| `context_estimate` | Agent refreshed its byte-derived guess at the current prompt size (every step; not a provider measurement) | `data` = `{prompt_tokens, source: "estimate", breakdown: [{key, label, tokens}], context_tokens?}`; `key` is `system`, `tools`, `project_doc`, `memory`, `skills`, `agents`, `files`, `commands`, `web`, `summary` or `messages`, a part that is empty is left out, and a client draws a key it does not know by its `label` — must never be summed with, or substituted for, `step_usage` |
| `recoverable_error` | StaleContent / AmbiguousMatch / schema invalid; loop will retry. A `content` that begins with `LLM stream cut off mid-answer` takes back the text the step has streamed so far: the answer comes again from its beginning, and the calls it had begun were not run | `content` (short message) |
| `done` | LLM stream ended | (full assembled response in agent state) |
| `error` | LLM-stream-level error (different from `recoverable_error`) | `content`, `error` |
| `todos_updated` | The model rewrote its checklist (`todowrite`) | `content` = JSON `[]wire.TodoItem` |
| `mode_route` | A `mode: "agent"` turn was routed to its effective mode (`from` = `agent`), or the user approved switching the turn to another mode — `mode_switch`, `plan_exit`, or a call refused for the mode's sake — and it goes on in `to` (`from` = the mode it left) | `data` = `{from, to, reason, confidence}` |
| `provider_switched` | A model's provider could not be reached, and `fallback_provider` answers in its place for as long as the core keeps that client (v29). Chats on the same model share the switch: a chat is told in the turn whose call met it, or at the start of its next turn when another chat's call did — and not again until its own turn has been answered without the fallback, or its message names the provider or model again. With `reason: "untrusted"`: a helper (`from`: a fast model, a router, a model of an agent, a skill or a tier) is named or addressed only by a project nobody has trusted, and the chat's own provider (`to`) works in its place. Or a helper could not be reached and its fallback (`from`) is such a one: it was not asked, and the call failed unless the chat's own model can do that work (compaction). When that helper runs the turn itself, the turn is refused with `data.fallback` instead. Once in a chat, for the first of these | `data` = `{from, to, reason}`: the two providers' names, and `unreachable` or `untrusted`. What the provider said is in `llm_log.jsonl`. The chat's saved answer keeps it in its place as an `info` notice, `provider: <from> → <to> (<reason>)` |
| `child_started`, `child_queued`, `child_done`, `agent_message`, `workorders_relayed`, `integration_verify` | The task runtime: see `agent.run` above | child scope fields |
| `user_message` | A message the user sent during the turn (`session.interject`) reached the model (v26) | `content` (the text), `data` = `{id}` — the id `session.interject` answered |

### `exec/output_chunk`

Streamed during `bash` (alias for `exec.run`) tool execution. The params are `wire.ExecOutputChunk`.

| Field | Type | Description |
|---|---|---|
| `step` | int | Current agent loop step |
| `chunk` | string | Raw stdout/stderr chunk |
| `session_id` | string | Present for `session.message` turns; omitted for one-shot `agent.run` |
| `turn_id` | string | Sortable id for this turn |
| `tool_call_id` | string | The command's call, as on `agent/event` (v29) |
| `scope`, `task_id`, `parent_tool_call_id`, `subagent_type` | optional | Child scope, as on `agent/event`, when a subagent's command is running |

### `workflow/stage_start` (v4+)

Emitted right before a stage begins execution (including each redo iteration).

| Field | Type | Description |
|---|---|---|
| `name` | string | Workflow name |
| `stage_id` | string | Stage id from the YAML |
| `attempt` | int | 1-based lifetime attempt counter for this stage |

### `workflow/stage_done` (v4+)

Emitted after the stage's child agent has produced output and the runner has decided the next action.

| Field | Type | Description |
|---|---|---|
| `name` | string | Workflow name |
| `stage_id` | string | Stage id |
| `attempt` | int | Attempt that just finished |
| `marker` | string | Completion marker matched in the output, or "" |
| `action` | string | "advance" / "loop" / "fail" / "redo:<id>" |
| `output_kb` | int | Output size in KB (rounded up) |

## Server-initiated requests

Requests where the server initiates and the client must respond. Use JSON-RPC `id` fields to correlate. Server uses `srv-N`-prefixed IDs to avoid collision with client-initiated requests.

When the core stops waiting for an answer — the turn or the subagent that asked
was stopped or ran out of time — it sends the notification `$/cancelRequest`
(v29):

```json
{"jsonrpc": "2.0", "method": "$/cancelRequest", "params": {"id": "srv-7"}}
```

`params.id` (string) is the `id` of the `permission/request`, `question/ask` or
`browser/call`. The client takes the question off the screen and does not have to
answer; an answer sent anyway is ignored. A request that was answered is not
cancelled. A client that does not know the notification can ignore it.

### `permission/request`

Asks the user (via TUI/IDE) for interactive consent before running a sensitive tool.

Params:

```json
{"tool": "bash", "description": "go test ./...", "reason": "to verify the fix", "session_id": "...", "turn_id": "..."}
```

`session_id` and `turn_id` (v27) say whose turn asks, on `question/ask` too: a client that shows several chats shows the prompt in that one. They are absent when no turn of a session asks — `agent.run` has no `session_id`, an MCP server asking on its own has neither.

`agent` and `task_id` (v29) name the subagent, skill or workflow stage that asks, in a turn with an access level: `agent` is its department, role, custom agent, `skill:<name>` or `stage:<skill>`, `task_id` the one of its `child_started`. `reason` begins with the same (`asked by the subagent general (task_1_2): …`), so a client that does not know the fields shows it too; `description` stays the call alone. Both are absent when the turn's own agent asks.

Optional `kind` names the consent flow so a client can render it differently: absent/`"exec"` (shell), `"taint"`, `"risk"`, `"lsp.install"`, `"lesson_rule"`, `"mcp.tool"`, and the two MCP kinds below. A `permissions.rules` entry that asks about another tool sends that tool's name.

**A tainted turn (`kind: "taint"`).** Once a turn has read text a third party wrote (web, an MCP answer, a PR, or a subagent that read one), every `bash`, `git.push` and `gh.pr.create` call is asked about under this kind, whatever the static consent, the client's mode or an earlier answer. `description` is the call and the source, `reason` says why it is asked. **Only the person may answer it**: a client's auto mode, "always" list or shell switch must not, and `always: true` has no effect. An `allow` rule in `permissions.rules` that matches the call is the user's answer given in advance. In a turn with `access` the same holds for the commands of everything the tainted agent starts (tasks, `send_message` recipients, relayed WorkOrders, skills, later workflow stages) and for their `acceptance_checks`; at `ask` a rule does not answer.

**What the access level leaves to the person (`kind: "risk"`).** A turn started with `access` asks under this kind about a command that deletes, overwrites, installs, uses the network or sends data outside, about `git.push` and `gh.pr.create`, and about `webfetch`, `websearch` and the `gh.*` queries, as its level says. `description` is the call, `reason` says what was seen in it and never repeats an argument. As with `"taint"`, **only the person may answer it**, for one call: no auto mode, "always" list or shell switch, and `always: true` has no effect. An `allow` rule does not answer it either; the yes to an `ask` rule does. A tainted turn asks once, under `"taint"`. With no client to ask, the call is refused. An ordinary command at `access: "ask"` keeps the ordinary kind. A command from a WorkOrder's `acceptance_checks` is asked about the same way, with a `reason` that says it is an acceptance check; without a yes, or when a `deny` rule matches it, it is reported as not run (`skip` and `not_approved` in the worker's verification), neither passed nor failed.

**MCP tool calls.** An MCP server tool runs for real, outside the staging overlay, so in a turn that does not apply changes too. Unless its server marks it `annotations.readOnlyHint: true`, the agent sends `permission/request` before **each** call, with `tool` set to `mcp:<server>:<tool>`, `kind: "mcp.tool"`, and `description` holding the call's arguments (clipped). A matching `permissions.rules` entry decides instead (`allow` runs it unasked, `deny` refuses, `ask` asks). With no client to ask, the call is refused. Modes that only read (`ask`, `plan`, `explore`, `architecture`, `verifier`, `product`, `documentation`) are offered only the read-only MCP tools, and refuse a call to any other without asking.

Expected response (`result`):

```json
{"approved": true, "reason": "ok"}
```

`always: true` in the response means "approve, and stop asking": for `lsp.install` the client persists `lsp.auto_install`; for `mcp.sampling` / `mcp.elicitation` the core remembers the (server, kind) pair for the rest of the process; for `mcp.tool` the agent stops asking about that tool for the rest of the turn.

If no client request handler is registered (`Client.SetRequestHandler` not called), the client returns method-not-found and the server falls back to the static permission gate (config `exec.confirm` / `--allow-exec`).

**MCP servers asking back.** A configured MCP server with `allow_sampling: true` / `allow_elicitation: true` may send `sampling/createMessage` / `elicitation/create` to Orchestra. Each such request reaches the user through this same method first, with `tool` set to `mcp:<server>` and `kind` one of:

- `mcp.sampling` — the server wants a completion on the user's configured model. `description` summarises the request (message count, token cap, last line of the prompt).
- `mcp.elicitation` — the server wants to ask the user a question. `description` is the first line of the server's message.

A refusal (or no client handler) is reported to the server as declined; nothing runs. This is deliberately not a new protocol method: every client that implements `permission/request` and `question/ask` already supports it.

### `question/ask`

Interactive Q&A for the `question` tool and for mode switches: `plan_exit` (plan → build), `mode_switch`, and the agent's own question when a call is refused for the mode's sake.

Params:

```json
{
  "questions": [
    {"question": "Which approach?", "options": ["A", "B"]}
  ],
  "session_id": "...",
  "turn_id": "..."
}
```

`kind` (v29) is `"plan"` when the question is `plan_exit`'s — whether to carry out the plan the turn has written — and is absent from every other question.

`agent` and `task_id` (v29) name the subagent, skill or workflow stage whose question it is, in the same words as on `permission/request`. One case is a department's open question that the runtime puts to the person: its text begins with the department in brackets (`[backend] …`), for a client that does not know the fields. Both are absent when the turn's own agent asks.

Expected response (`result`):

```json
{"answers": ["A"]}
```

TUI shows a blocking modal; CLI `apply --mode plan` uses stdin when TTY.

Also used for MCP elicitation (after the `mcp.elicitation` consent above): the server's `requestedSchema` becomes one question per property in schema order — enums and booleans arrive with `options` (`yes`/`no` for booleans), strings and numbers as free text; the server's message is prepended to the first question. A schema with no properties is a single confirmation with options `ok`/`decline`. Answers are sent back verbatim; the core coerces them (a typed `2` against options means the second option, `да`/`yes` is `true`) before replying to the server. Empty `answers` is reported to the server as `cancel`; a required field left blank as `decline`.

### `browser/call`

The turn's `browser.*` tools acting on the browser the **client** has open,
rather than on one the core starts. Sent only when that turn's params carried
`browser_panel: true` (ProtocolVersion 21), which only a client that answers
this request may send.

Params:

```json
{"op": "snapshot", "params": {}}
```

Expected response (`result`) — the op's own result object:

```json
{"snapshot": "page https://example.com/ — \"Example Domain\"
[a1] heading \"Example Domain\""}
```

Ops, and what each answers with:

| `op` | params | result | needs |
|---|---|---|---|
| `status` | — | `{open, url, title}` | `allow_browser` |
| `snapshot` | — | `{snapshot}` — the page's accessibility tree as text, each line addressable by its `[ref]` | `allow_browser` |
| `screenshot` | `{full_page}` | `{image}` — base64 PNG | `allow_browser` |
| `wait` | `{url, selector, text, timeout_ms}` | `{found, result}` | `allow_browser` |
| `navigate` | `{url}` | `{result}` | `allow_browser_drive` |

`navigate` is the one op that does not need a page already open — it is how
the first one arrives — and a client may bring its browser view up to serve
it, so that what is driven is also what is seen. Asked for the page already
open, it reloads past the cache: that is the edit-and-look loop, and a reload
that honoured the cache would show what was already on screen. It answers once
the page reports itself loaded, so a screenshot taken next is of the page.
| `click` | `{ref}` or `{element}` (a selector) | `{result}` | `allow_browser_drive` |
| `type` | `{ref\|element, text}` | `{result}` | `allow_browser_drive` |
| `fill` | `{fields: [{ref\|element, value}]}` | `{filled}` | `allow_browser_drive` |
| `select` | `{ref\|element, value}` | `{result}` | `allow_browser_drive` |
| `eval` | `{expression}` | `{result}` — JSON of the value | `allow_browser_eval` |

Three levels, because they are three different acts against the person's own
session: looking at the page, acting in it, and running the model's own script
in it. Each is a separate parameter on the turn, and `allow_browser_eval` is
not implied by `allow_browser_drive`. `wait` only watches — the conditions
cross as data and the client checks them with a script of its own — so it
needs no more than looking does. `browser.close` is refused against a panel:
the view is the person's window, not a tab the tools opened.

They gate the panel alone. A browser the core starts for itself is empty and
ours, and `allow_browser` has always meant all ten tools against it.

A client whose browser view is closed answers with an error, and the model is
told so: this is a normal answer, not a protocol failure. The same is true of
an op above what the turn was granted — the client checks that itself, as well
as the core, because it is the side that owns the browser.

The refs in a `snapshot` are the client's own and mean nothing to the browser
the core starts: a turn uses one browser or the other, never both.

---

Если хочется расширять контракт — меняем `protocol.ProtocolVersion` и обновляем этот документ вместе с тестами.
