# Инструменты и команды Orchestra — статус реализации

> Источник истины: `internal/toolspec` (что за инструмент: параллельность, согласие, Lead, in-process), `internal/roles` (какие инструменты у режима) и `internal/tools/registry.go` (определения). Этот документ — человекочитаемая сводка.

## CLI-команды

| Команда | Статус | Примечание |
|---------|--------|------------|
| `orchestra init` | ✅ | Создаёт `.orchestra.yml` в cwd |
| `orchestra core` | ✅ | JSON-RPC 2.0 stdio сервер; `--http` отладочный режим |
| `orchestra apply` | ✅ | Dry-run / `--apply` / `--via-core` / `--from-plan` / `--pipeline` / `--mode` / `--provider` / `--skill` / `--image` (multimodal) |
| `orchestra` | ✅ | TUI по умолчанию (консольный агент); `--apply`, `--allow-exec` |
| `orchestra tui` | ✅ | Alias того же TUI |
| `orchestra search` | ✅ | Regex-поиск с учётом `exclude_dirs` |
| `orchestra llm-ping` | ✅ | Smoke-test LLM, пишет результат в `.orchestra/` |
| `orchestra eval` | ✅ | YAML-задачи с изолированными воркспейсами |
| `orchestra runtime ingest` | ✅ | OTel → SQLite CKG |
| `orchestra ckg-ui` | ✅ | HTTP-визуализатор CKG (`:6061`) |
| `orchestra demo tiny-go` | ✅ | Smoke-test пайплайна патчей без LLM |
| `orchestra mcp list-tools` | ✅ | Перечень тулов всех enabled MCP-серверов |
| `orchestra ckg embed` | ✅ | Индексирует CKG-узлы в эмбеддинги для `semantic_search`; `--rebuild` / `--limit` / `--batch-size` |
| `orchestra skills list \| show` | ✅ | Скиллы из `.orchestra/skills/` (user + project) |
| `orchestra instrument` | ✅ | Авто-инструментация OTel для проекта |

---

## Инструменты агента (tool_call)

Имя — то, которое видит LLM (короткий alias). Внутреннее — canonical имя в `Runner.Call`.

### Файловая система

| Имя | Внутреннее | Статус | Что делает |
|-----|-----------|--------|------------|
| `ls` | `fs.list` | ✅ | Листинг файлов с exclude-правилами |
| `read` | `fs.read` | ✅ | Чтение файла; возвращает content + `file_hash` + номера строк |
| `glob` | `fs.glob` | ✅ | Поиск файлов по glob-паттерну (`**` поддерживается) |
| `write` | `fs.write` | ✅ | Атомарная запись (temp → fsync → rename); в dry-run пишет в staging overlay |
| `edit` | `fs.edit` | ✅ | Search-and-replace; строгий: StaleContent / AmbiguousMatch при несовпадении; staging в dry-run |
| `fs.delete` | `fs.delete` | ✅ | Удаление файла; respect project_root |
| `fs.rename` | `fs.rename` | ✅ | Перемещение/переименование файла |
| `diff.preview` | `diff.preview` | ✅ | Diff между текущим контентом и предложенным изменением (до apply) |

### Поиск и навигация

| Имя | Внутреннее | Статус | Что делает |
|-----|-----------|--------|------------|
| `grep` | `search.text` | ✅ | Regex-поиск; авто-fallback на ripgrep если есть в PATH |
| `symbols` | `code.symbols` | ✅ | Символы / outline файла; позиции `start_line`/`start_col`/`end_line`/`end_col` с 1, как у `read` (ToolsVersion 15) |
| `explore` | `explore_codebase` | ✅ | CKG: пакет / тип / символ — авто-выбор уровня по форме запроса. В ходе отвечает по графу со staged-правками хода (и слоя задачи) вместо дисковых версий тех же файлов: символ, который модель только что написала, уже виден, удалённый — исчез; сниппеты — из staged-содержимого. Ядро следит за деревом через уведомления ФС (`ckg.Watch`): refresh перед ответом смотрит только на изменившиеся файлы, на нетронутом дереве — ни на один; без наблюдателя (`ORCHESTRA_CKG_WATCH=0`, лимит watch'ей ОС) — обход, как раньше |
| `project_check` | — | ✅ | Проблемы проекта по графу кода: круги зависимостей и какой импорт дешевле разорвать, перегруженные модули, слишком сложные функции. Тот же список, что у человека в «Состоянии проекта» и в `orchestra check`; не больше 20 находок, принятые человеком не показываются. Считает по файлам на диске, без staged-правок |
| `semantic_search` | — | ✅ | Cosine-поиск по эмбеддингам CKG-узлов; требует `embed.model` в config + `orchestra ckg embed` для индексации. В чате со своей моделью, пока проекту не доверяют, ищет по словам в именах символов (`degraded`) |

### LSP (feedback после правок)

| Имя | Статус | Что делает |
|-----|--------|------------|
| `lsp.definition` | ✅ | Перейти к определению |
| `lsp.references` | ✅ | Где используется символ |
| `lsp.hover` | ✅ | Hover-инфо для символа |
| `lsp.diagnostics` | ✅ | Получить диагностику файла; авто-injection в history после write/edit |
| `lsp.rename` | ✅ | Rename refactor через LSP |

### Выполнение

| Имя | Внутреннее | Статус | Что делает |
|-----|-----------|--------|------------|
| `bash` | `exec.run` | ✅ | Shell-команда, timeout + output cap; требует `--allow-exec`. Таймаут и «Стоп» завершают команду вместе со всем, что она запустила; сервер, оставленный через `&`, останавливается вместе с командой. С `run_in_background: true` — возвращает `bg_id` сразу. В preview-ходе ядра (apply off) команда выполняется в теневой копии рабочего пространства со staged-правками хода (`exec.shadow`, по умолчанию on): видит правки модели, её записи возвращаются staged-правками (кроме того, что называет `.gitignore`, бинарных и > 1 МиБ — они остаются в тени), диск не трогается; без `.git`; из `exclude_dirs` каталоги зависимостей (`node_modules`, `vendor`) подлинкованы, остальные (`dist`, `build`) копируются, пока невелики |
| `bash.output` | — | ✅ | Новый stdout/stderr с прошлого опроса + статус/exit code для bg-процесса; `peek: true` без сдвига курсора |
| `bash.kill` | — | ✅ | Завершает фоновый процесс и всё, что он запустил |
| `webfetch` | `web.fetch` | ✅ | HTTP GET URL → текст; SSRF-защита; требует `--allow-web` (в `core` — `web.confirm: false`) |
| `websearch` | `web.search` | ✅ | Поиск через Tavily / Brave (provider в `.orchestra.yml`); требует `--allow-web` (в `core` — `web.confirm: false`) |
| `memory_write` | `memory.write` | ✅ | `scope=project` → `.orchestra/memory/agent.md`; `session` → session file; `<dept>` → `.orchestra/memory/lessons/<dept>.md` (400 chars, 3/run) |
| `memory_read` | `memory.read` | ✅ | Слои: `orchestra`, `session`, `repo`, `lessons`, `global`, `all`; без args — список источников |
| `memory_search` | `memory.search` | ✅ | Substring-поиск по agent/session/global/ORCHESTRA + dept lessons |
| `lesson_promote` | — | ✅ | Dept/Orchestra Lead: draft local playbook overlay из pattern lesson; Question Barrier auto-seals `decision_ref` |
| `playbook_promote` | — | ✅ | Dept/Orchestra Lead: merge approved overlay → L2 `.orchestra/playbooks/<dept>.md` |

Согласие на веб проверяется при каждом вызове — и в последовательном пути, и когда модель
зовёт несколько инструментов за шаг: пакет, где хоть одному вызову нужна проверка (правило
`permissions.rules`, веб или браузер без согласия), идёт последовательно. `tool.call` держит
`webfetch`/`websearch` за `web.confirm`, как `bash` за `exec.confirm`.

### Git и GitHub

| Имя | Статус | Что делает |
|-----|--------|------------|
| `git.status` | ✅ | `git status --short --branch`; `remotes` — имена удалённых репозиториев, без адресов; подмодуль виден по коммиту, правки внутри него — нет |
| `git.log` | ✅ | История коммитов |
| `git.diff` | ✅ | Diff staged/unstaged/против ref |
| `git.commit` | ✅ | Создать коммит (`--allow-exec`; только режимы build/debug/general). На коммит с хуками — 5 минут. Клиенту через `tool.call` доступен `only`: закоммитить только файлы из `add`; модели он не предлагается |
| `git.branch` | ✅ | Список / создание веток (`--allow-exec`; только build/debug/general) |
| `git.checkout` | ✅ | Переключение / создание ветки (`--allow-exec`; только build/debug/general) |
| `git.push` | ✅ | Push с гардами (`--allow-exec`; только build/debug/general) |
| `gh.pr.list` | ✅ | Список PR (через `gh`) |
| `gh.pr.create` | ✅ | Создать PR (`--allow-exec`; только build/debug/general) |
| `gh.pr.view` | ✅ | Просмотр PR |
| `gh.issue.list` | ✅ | Список issues |
| `gh.issue.view` | ✅ | Просмотр issue |

> Инструменты, меняющие git-состояние (commit/branch/checkout/push, worktree add/remove/prune) и создающие PR, доступны только верхнеуровневым пользовательским режимам. Сабагенты (worker, verifier, product, documentation) их не получают: дети делят рабочее дерево с родителем и сиблингами, поэтому `git.checkout` у одного переключил бы ветку у всех, а работа воркера заканчивается патчем — коммит и публикация остаются за пользователем. `bash` при этом у них есть. В preview-ходе ядра (apply off) эти инструменты отклоняются при любом `exec.shadow` и не предлагаются; `git.branch` остаётся ради списка веток, если команды идут в копии. Превью `orchestra apply` в терминале их не запрещает.

### Браузер (Playwright MCP)

Регистрируются только при `--allow-browser` (требует Node.js + `npx`). Сервер закреплён на
версии `browser.PlaywrightMCPPackage` (`@playwright/mcp@0.0.81`): между версиями он меняет
имена аргументов, поэтому перенос версии — это перезапись
`internal/tools/web/testdata/playwright-mcp-tools.json` и прогон
`ORCH_E2E_BROWSER=1 go test ./internal/tools/web -run TestBrowserE2E`. Файлы сервера
(снимки, логи, скриншоты) пишутся в `.orchestra/browser`.

Где доступны: `orchestra apply` и `orchestra workflow` с `--allow-browser`; в `orchestra core` —
`agent.run`, `session.message`, `skill.invoke` и `workflow.run` с `allow_browser: true`
(протокол v19). В клиентах: VS Code и веб — переключатель «Браузер» в меню «Доступ», TUI —
`/browser`. Профиль `fast` браузер не даёт. У `core` один Runner на все сессии, поэтому
разрешение проверяет агент на каждом вызове `browser.*`, а не наличие клиента: запуск без
`allow_browser` получает отказ, даже если назовёт инструмент сам. `tool.call` браузерные
инструменты не выполняет.

В режиме `agent` маршрутизатор выбирает режим только по тексту запроса, а у `ask`, `explore`
и `plan` браузера нет. Поэтому ход с включённым браузером, который ушёл бы в один из них,
остаётся в режиме `agent` (инструменты `build`) — в ядре и в `orchestra apply`.

Действие на странице (`click`, `type`, `fill`, `select`) считается работой хода, как `write` или
`memory_write`: запрос «нажми Create account» содержит слова, по которым проверка финала ждёт
правок кода, и без этого ответ после заполнения формы отклонялся. Чтение страницы
(`navigate`, `snapshot`, `screenshot`, `eval`, `wait`) работой не считается.

Повторный `browser.snapshot {}` после действия на странице — не дубликат: действие
(`navigate`, `click`, `type`, …) сбрасывает счётчик чтений страницы, а одинаковые вызовы
без действий между ними по-прежнему упираются в лимит повторов.

| Имя | Статус |
|-----|--------|
| `browser.navigate` | ✅ |
| `browser.snapshot` | ✅ |
| `browser.screenshot` | ✅ + pipe в history когда `llm.multimodal: true` |
| `browser.click` | ✅ |
| `browser.type` | ✅ |
| `browser.fill` | ✅ |
| `browser.select` | ✅ |
| `browser.eval` | ✅ |
| `browser.wait` | ✅ |
| `browser.close` | ✅ |

### Задачи и сессия

| Имя | Внутреннее | Статус | Что делает |
|-----|-----------|--------|------------|
| `todowrite` | `todo.write` | ✅ | Обновить чеклист (rich prompt; `completed`→`done`) |
| `todoread` | `todo.read` | ✅ | Прочитать чеклист |
| `task` | — | ✅ | Синхронный subagent (spawn+wait); `subagent_type`: роль (explore/scout/architecture/worker/…) или custom-агент; `dept`, `depends_on[]` |
| `task_spawn` | `task.spawn` | ✅ | Async: создать дочерний агент; `workorders[]` (пачка, упорядочивается по `depends_on`), `dept`, `key`, `depends_on[]` |
| `task_wait` | `task.wait` | ✅ | Async: дождаться результата; `task_ids[]` → `{results[], integration}` — общая проверка правок нескольких воркеров |
| `send_message` | — | ✅ | Агентство: разговор с отделом/агентом, переписка пары сохраняется ([agency.md](agency.md)) |
| `agent_post` | — | ✅ | Агентство: заметка без ожидания (`note/question/contract_change_request/finding/handoff`) |
| `task_board` | — | ✅ | Агентство: все задачи хода со статусами и зависимостями |
| `task_cancel` | `task.cancel` | ✅ | Async: отменить задачу |
| `task_result` | `task.result` | ✅ | Вернуть результат родительскому агенту (subagent path) |
| `skill_invoke` | `skill_invoke` | ✅ | Синхронный вызов скилла как child-agent с его prompt/tools/model/provider |

### Режимы и планирование

| Имя | Статус | Что делает |
|-----|--------|------------|
| `plan_exit` | ✅ | Выйти из `plan`, запросить переключение в `build` (core auto-restart) |
| `mode_switch` | ✅ | Любой режим верхнего уровня (кроме Lead): попросить пользователя переключить ход в другой режим; на «да» ход продолжается в нём. Отказ в инструменте ради режима (например, `write` в `ask`) задаёт тот же вопрос сам |
| `tool_load` | ✅ | Только в чате с малым окном: вернуть схему редкого инструмента или вызвать его ([modes.md](./modes.md)) |
| `question` | ✅ | Задать уточняющий вопрос пользователю (блокирует до ответа) |

### Runtime / CKG

| Имя | Статус | Что делает |
|-----|--------|------------|
| `runtime_query` | ✅ | OTel-spans с привязкой к CKG-узлам по `trace_id` |

### MCP-server tools

Тулы внешних MCP-серверов из `mcp:` в `.orchestra.yml` подключаются под именами `mcp:<server>:<tool>`. Перечень — `orchestra mcp list-tools`.

MCP-тул исполняется по-настоящему, мимо staging-оверлея. Тул, который сервер не пометил `readOnlyHint: true`, спрашивает разрешение пользователя на каждый вызов (`permission/request`, `kind: "mcp.tool"`); без интерфейса вызов отклоняется, если его не разрешает правило в `permissions.rules` (например `{tool: "mcp:fs:*", action: allow}`). Режимы без свободной записи (`ask`, `plan`, `explore`, `architecture`, `verifier`, `product`, `documentation`) получают только читающие MCP-тулы.

---

## Конфигурация и роадмапы

- **Core-parity roadmap A–G** — закрыт. Tool aliases, forgiving resolver (LineTrimmed + IndentationFlexible), compaction-агент, кастомные агенты, permission ruleset, webfetch, memory tool, LSP.
- **Competitive gap roadmap 1–6** — закрыт. ripgrep, GitHub tools, LSP diagnostics, MCP-CLI, multi-provider auth, skills (CLI + `skill_invoke` + `$ARGUMENTS` + user-global dir).
- **Двухслойная архитектура патчей + staging overlay в dry-run** — `--apply` корректно отделяет план от записи; `write`/`edit` в dry-run пишут в memory overlay, на диск не попадают.
- **Orchestra Lead (`--mode orchestra`)** — `listToolsOrchestra()` ≤ 14 инструментов; Worker-тулы (edit/LSP/bash/`task_result`) не входят в схему Лида. Step-1 budget ≤ 8k tokens.
