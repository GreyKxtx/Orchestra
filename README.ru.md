# Orchestra

[English](README.md) | Русский

**Local AI coding assistant** — LLM читает проект, планирует правки и безопасно применяет их.

Основной транспорт: **JSON-RPC 2.0 over stdio** (LSP-стиль); поверх — CLI.

---

## Возможности

| Фаза | Фича | Статус |
|------|------|--------|
| Core | JSON-RPC 2.0 stdio, agent loop, external/internal patches | ✅ |
| Streaming | SSE-стриминг, накопитель tool-call чанков | ✅ |
| Grammar | Structured output, retry/circuit-breaker, prompt families | ✅ |
| Session | История диалога, todo-лист, `agent.run` по JSON-RPC | ✅ |
| Subagents | `task.spawn/wait/cancel`; дети `explore`/`ask`/`verifier` только читают, `worker` пишет только в `target_files` своего WorkOrder | ✅ |
| Hooks | Pre/post-tool shell-хуки, `TOOL_DENIED` при ненулевом коде | ✅ |
| Memory | `ORCHESTRA.md` → `~/.orchestra/ORCHESTRA.md` → `.orchestra/memory/*.md` → `~/.orchestra/memory.md` | ✅ |
| MCP | JSON-RPC 2.0 stdio MCP-клиент, мульти-сервер менеджер | ✅ |
| Providers | Anthropic API + OpenAI-совместимые провайдеры (LM Studio, vLLM…) | ✅ |
| Eval | YAML-задачи, изолированные воркспейсы, `orchestra eval` | ✅ |
| Prompt Pipeline | go:embed .txt промпты, маршрутизация по семейству модели (anthropic/gpt/gemini/kimi/local) | ✅ |
| Agent Modes | build, plan, explore, ask, debug, architecture, agent, orchestra, worker, … | ✅ |
| Prompt Caching | Anthropic `cache_control: ephemeral` — экономия ~90% токенов с шага 2 | ✅ |
| Lazy Instructions | Автоматическое обнаружение `ORCHESTRA.md` при чтении файлов | ✅ |
| Line Numbers | `fs.read` возвращает контент с номерами строк для точных edit-ссылок | ✅ |
| Forgiving Edit | Resolver: Pass 2 line-trimmed + Pass 3 indent-flexible (tab↔space) перед StaleContent | ✅ |
| WebFetch | `webfetch` — HTTP GET с SSRF-защитой (private/loopback/link-local заблокированы), HTML→text | ✅ |
| Compaction | Авто-сжатие истории при достижении `compact_threshold_pct` от `MaxPromptBytes`; LLM-summary, non-fatal fallback | ✅ |
| Memory tool | `memory_write` — агент записывает факты в `.orchestra/memory/agent.md`; `LoadProjectMemory` аддитивен (все 3 источника) | ✅ |
| Permission Rules | `permissions.rules` — per-tool allow/deny с glob-паттернами; first-match-wins; `allow` — bypass `--allow-exec/web` для одного вызова | ✅ |
| Parallel Tool Calls | `ParallelSafe`/`Mutating` флаги в `llm.ToolDef`; read-only тулы (`ls`/`read`/`glob`/`grep`/`symbols`/`explore`/`lsp.*`/`webfetch`) выполняются конкурентно в одной пачке через worker-pool (16); mutating (`write`/`edit`/`bash`) — серийно. Pre-tool hooks серийны до fan-out'а чтобы не race'ить по shared-state | ✅ |
| Reasoning Stream | Парсинг `delta.reasoning_content` / `delta.thinking_content` (Qwen3, DeepSeek-R1 через LM Studio); автоматическое заворачивание в `<think>…</think>` для `ReasoningSplitter`; SSE-tap по env-флагу `ORCH_STREAM_DEBUG` | ✅ |
| TUI (Phase 0-5) | Bubbletea + lipgloss; inline tool list, OpenCode-style busy-indicator в статус-баре, mouse wheel scroll, "Thinking:" блок с `┃` бордером, render-cache invalidation на Ctrl+T, mode-aware accent colors | ✅ |
| Planner–Worker | `mode=orchestra` Lead + `subagent_type=worker`, WorkOrder JSON, `target_symbol` scoping, LSP E2E | ✅ |
| Agency | Lead'ы отделов сами запускают scout'ов и worker'ов по `agency.flows`; `send_message` — разговоры, которые помнят прошлое, `agent_post` — заметки между отделами, `batch_workorders[]` раздаёт рантайм, `depends_on`, `max_parallel` на уровень, `task_board`, общая проверка правок нескольких воркеров (в dry-run — `go build -overlay`), custom `agents:` как подагенты, `scout` для анализа конкурентов — [docs/agency.md](docs/agency.md) | ✅ |
| Orchestra Lead surface | Strict allowlist **14 tools** (`listToolsOrchestra`); no edit/LSP/bash; Step-1 prompt **≤ 8k tokens** | ✅ |
| CKG v5 | Multi-hop explore (`depth`/`direction`), subgraph cap 1500 tokens, protocol **ToolsVersion 14** | ✅ |
| Learning stack | Dept lessons + playbooks with inject quotas; `lesson_promote` / `playbook_promote`; single-agent turns that repeat the same anti-pattern 3× on one file offer a human `[y/n]` rule suggestion for `ORCHESTRA.md` | ✅ |
| LLM fail-fast | Unreachable endpoint (dial / refused / i/o timeout) aborts the turn — no false `prompt too large` compaction loop | ✅ |
| TUI Subagent Bar | Live child tasks (`child_started` / `child_queued` / `child_done`) | ✅ |
| Attachments / Vision | Protocol **v13**: images/SVG/PDF, staging `.orchestra/attachments/`, TUI `/attach`, VS Code drag-drop | ✅ |
| VS Code extension | Webview chat + settings, LSP install modal, per-file diff review, workspace editor for previews | ✅ |

---

## Установка

> Релиза текущего кода пока нет: до первого тега `v*` собирайте из исходников (ниже). Скрипты и манифесты заработают с этого релиза.

Готовые архивы для windows-amd64, linux-amd64, darwin-arm64 и darwin-amd64 публикуются в GitHub Releases (тег `v*`), рядом лежат `.sha256` и `THIRD_PARTY_NOTICES.md`. Вручную: распакуйте и положите `orchestra` в `PATH`. Или скриптом, который сам определит платформу, скачает нужный архив и проверит его контрольную сумму:

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/GreyKxtx/Orchestra/master/scripts/install.sh | bash
```

```powershell
# Windows
irm https://raw.githubusercontent.com/GreyKxtx/Orchestra/master/scripts/install.ps1 | iex
```

Из исходников нужен C-компилятор — CKG собирается на tree-sitter через cgo (на Windows это MinGW):

```bash
git clone https://github.com/GreyKxtx/Orchestra.git
cd Orchestra
go build -o orchestra ./cmd/orchestra    # на Windows — orchestra.exe
```

`go install …@latest` для этого репозитория не работает: `go.mod` подключает подмодули через `replace`.

Проверить, что установилось:

```bash
orchestra version
# orchestra vnext (a1b2c3d)
# protocol 27 · ops 1 · tools 18

orchestra version --check   # сравнить с последним релизом на GitHub
```

Три числа — это контракт `initialize`: если TUI или расширение отказываются подключаться, расхождение будет именно в них.

К каждому релизу также прикладываются Homebrew-формула, Scoop-манифест и набор winget-манифестов (`orchestra.rb`, `orchestra.json`, `orchestra-winget.zip` — генерируются `scripts/gen-packaging.sh`). Отдельного tap/bucket-репозитория пока нет, поэтому ставится прямо из ассета релиза:

```bash
# Homebrew (macOS / Linux)
brew install --formula https://github.com/GreyKxtx/Orchestra/releases/latest/download/orchestra.rb
```

```powershell
# Scoop (Windows)
scoop install https://github.com/GreyKxtx/Orchestra/releases/latest/download/orchestra.json
```

Для winget нужна распакованная папка манифеста (`orchestra-winget.zip` → `winget install --manifest <папка>`); публичный `winget install orchestra` требует PR в `microsoft/winget-pkgs` — этот репозиторий его не отправляет автоматически.

### Проверка скачанного

Каждый архив релиза подписан [cosign](https://docs.sigstore.dev/) в keyless-режиме: ключа подписи не существует, красть нечего, а каждая подпись попадает в прозрачный лог Rekor. Рядом с архивом лежит `.cosign.bundle`:

```bash
cosign verify-blob orchestra_v0.3.0_linux-amd64.tar.gz \
  --bundle orchestra_v0.3.0_linux-amd64.tar.gz.cosign.bundle \
  --certificate-identity-regexp '^https://github.com/GreyKxtx/Orchestra/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Файлы `.sha256` никуда не делись и их по-прежнему стоит проверять, но они отвечают на другой вопрос: контрольная сумма доказывает, что архив не побился при скачивании, а не то, кто его собрал — кто может подменить архив, подменит и сумму рядом. Именно подпись связывает архив с этим workflow в этом репозитории.

## Быстрый старт

```bash
# Сборка из репозитория
go build -o orchestra ./cmd/orchestra

# Инициализация проекта
orchestra init

# Просмотр плана (без изменений файлов)
orchestra apply --plan-only "добавь логирование в main.go"

# Dry-run apply (по умолчанию — только показывает diff)
orchestra apply "добавь логирование в main.go"

# Реальное применение изменений (создаёт .orchestra.bak)
orchestra apply --apply "добавь логирование в main.go"

# Экспорт unified .patch для ревью (диск не трогается)
orchestra apply --output-patch "добавь логирование в main.go"
orchestra apply --output-patch ./review.patch "…"

# Adaptive profiles: fast или precision
orchestra apply --profile fast "поправь typo в README"
orchestra apply --profile precision "спроектируй пакет X"

# Разрешить выполнение команд через exec.run
orchestra apply --apply --allow-exec "запусти go test и исправь ошибки"

# Разрешить загрузку внешних URL через webfetch
orchestra apply --allow-web "изучи документацию на https://pkg.go.dev/... и добавь пример"

# Через subprocess core (JSON-RPC stdio, изолированный)
orchestra apply --via-core "добавь функцию Sum"

# Smoke-test подключения к LLM
orchestra llm-ping

# Поиск по коду
orchestra search "function main"

# Запуск eval-задач (нужен работающий LLM)
orchestra eval                          # internal/eval/tasks/ по умолчанию
orchestra eval path/to/tasks/           # своя директория
```

### VS Code / Cursor extension

Клиент в `ui/vscode/` — webview chat, settings, attachments/vision (protocol **v13**). Нужен собранный `orchestra` в PATH или рядом с репо.

```bash
go build -o orchestra ./cmd/orchestra
cd ui/vscode && npm ci && npm run compile
# F5 в VS Code, или упаковка: npm run package
```

Подробнее: `ui/vscode/README.md`.

---

## Конфигурация (`.orchestra.yml`)

```yaml
project_root: .
exclude_dirs: [.git, node_modules, dist]

llm:
  provider: openai          # "openai" | "anthropic" | "azure"
  api_base: http://localhost:1234/v1   # LM Studio (Ollama: :11434/v1, vLLM: :8000/v1)
  api_key: ""
  model: qwen2.5-coder-7b-instruct
  max_tokens: 4096
  timeout_s: 120
  multimodal: true          # images in chat (TUI /attach, VS Code); needs vision-capable model

# Резервный провайдер: при недоступности эндпоинта ход уходит на providers.backup
# и там остаётся до конца прогона (переключение пишется в llm_log.jsonl как
# provider.switch и в usage.jsonl отдельной строкой). Ошибки модели (400/401)
# резервом не считаются.
# llm:
#   fallback_provider: backup
# providers:
#   backup: {provider: openrouter, api_base: https://openrouter.ai/api/v1, model: ...}

# Extended thinking. Задаётся на провайдере, поэтому providers.lead и
# providers.worker могут думать по-разному. Моделям без reasoning в каталоге
# не отправляется вовсе (иначе 400).
# llm:
#   reasoning:
#     effort: high         # minimal | low | medium | high | max
#     budget_tokens: 16384 # необязательно; перебивает effort там, где провайдер берёт число

# Azure OpenAI: api_base — эндпоинт ресурса, ключ уходит заголовком api-key.
# llm:
#   provider: azure
#   api_base: https://my-resource.openai.azure.com
#   model: gpt-4o
#   azure:
#     deployment: prod-gpt4o   # по умолчанию = model
#     api_version: 2024-10-21  # по умолчанию GA-версия

agent:
  profile: ""               # optional: fast | precision

apply:
  output: disk              # disk | patch
  patch_dir: .orchestra/patches

exec:
  confirm: true             # false = разрешить exec.run без --allow-exec

hooks:
  enabled: false
  pre_tool: ["sh", "-c", "echo pre"]  # ненулевой код = TOOL_DENIED
  post_tool: ["sh", "-c", "echo post"]
  timeout_ms: 5000

  # Форма с matcher'ом: match — regexp по имени инструмента (пусто = все).
  # Обе формы можно смешивать; списки хуков из ~/.orchestra/config.yml не
  # заменяются проектными, а склеиваются (глобальный идёт первым).
  # pre_tool:
  #   - match: "write|edit"
  #     command: ["./scripts/gate.sh"]
  #     timeout_ms: 2000

  # События жизненного цикла (те же две формы):
  # session_start: ["./scripts/on-session.sh"]
  # user_prompt_submit: ["./scripts/check-freeze.sh"]   # может запретить ход или добавить контекст
  # pre_compact: ["./scripts/archive-history.sh"]
  # turn_end: ["./scripts/notify.sh"]

mcp:
  servers:
    # Локальный сервер — stdio-подпроцесс
    - name: my-server
      command: ["node", "mcp-server.js"]
      env: {API_KEY: "..."}
      disabled: false

    # Удалённый сервер — Streamable HTTP
    - name: github
      url: https://api.example.com/mcp
      bearer_token_env: GITHUB_MCP_TOKEN   # токен читается из окружения, не из конфига
      headers: {X-Tenant: acme}
      allowed_tools: ["repo_*"]

    # Удалённый сервер — OAuth 2.1 (PKCE + Dynamic Client Registration)
    - name: linear
      url: https://mcp.linear.app
      oauth: {}   # пустой блок: сначала пробуем Dynamic Client Registration
      allow_sampling: true      # может просить Orchestra запустить вашу модель (вы подтверждаете каждый раз)
      allow_elicitation: true   # может задать вам вопрос через TUI / IDE
```

У сервера должно быть задано ровно одно из `command` и `url` — иначе конфиг не загрузится. Plaintext `http://` на не-loopback хост отклоняется (токен ушёл бы по сети открытым); если это внутренняя сеть и вы этого хотите — `allow_insecure_http: true`.

Сервер с блоком `oauth:` авторизуется через OAuth 2.1 вместо `bearer_token_env` — эти два способа взаимоисключающие. Один раз выполните `orchestra mcp login <name>` (откроет браузер); токен сохраняется в `~/.orchestra/mcp-oauth/<name>.json` и тихо обновляется при каждом следующем запуске. `orchestra mcp logout <name>` удаляет его. `oauth:` работает только с `url:` (OAuth авторизует HTTP-запросы; у stdio-серверов их просто нет).

**Сервер спрашивает нас (sampling / elicitation).** Оба выключены по умолчанию: MCP-сервер — чужой код, а эти два запроса — его путь к вашему счёту за модель и к вашему вниманию. `allow_sampling: true` разрешает серверу просить completion на вашей настроенной модели; `allow_elicitation: true` — задать вам структурированный вопрос. В обоих случаях каждый запрос подтверждается в TUI или IDE (в диалоге назван сервер; «всегда» перестаёт спрашивать про этот сервер до перезапуска Orchestra), и промпт для sampling никогда не видит инструменты Orchestra. В неинтерактивном `orchestra apply` спросить некого — sampling отклоняется, elicitation получает `decline`: флаг в конфиге — разрешение спросить, а не разрешение действовать.

### Секреты: `.orchestra.local.yml`

API-ключи и личные оверрайды кладите в `.orchestra.local.yml` рядом с `.orchestra.yml` (файл в `.gitignore`, `orchestra init` добавляет его туда автоматически). Оверлей deep-merge'ится поверх основного конфига при загрузке; при сохранении настроек (TUI / VS Code) значения из оверлея **не** записываются в общий `.orchestra.yml`:

```yaml
# .orchestra.local.yml — не коммитится
llm:
  api_key: sk-or-...
providers:
  openrouter:
    api_key: sk-or-...   # маскируется только этот лист, остальные поля провайдера — из .orchestra.yml
```

### Секреты в окружении: `${VAR}` и `.orchestra.env`

Поле с ключом может называть переменную окружения вместо самого ключа:

```yaml
providers:
  gemini:
    api_base: https://generativelanguage.googleapis.com/v1beta/openai
    api_key: ${GEMINI_API_KEY}
```

Значение берётся из окружения процесса, а если там его нет — из `.orchestra.env` рядом с конфигом: одна пара `KEY=value` на строку, `#` — комментарий, файл добавляется в `.gitignore` командой `orchestra init`. Экспортированная переменная перебивает файл, так что ключ можно задать на один запуск.

Сохранение настройки из TUI записывает обратно ссылку `${GEMINI_API_KEY}`, а не подставленное значение. Незаданная переменная раскрывается в пустой ключ, а не в строку `${GEMINI_API_KEY}` — иначе она ушла бы как bearer-токен и вернулась бы невнятной 401.

`orchestra auth set-key <provider> --key sk-…` работает так же: секрет уходит в `.orchestra.env`, в конфиге остаётся ссылка. `orchestra auth list` печатает `no credential configured`, когда переменная пуста — самый быстрый способ проверить, что ключ действительно подхватился.

### Учётные данные без статичного ключа: `auth:`

Некоторые эндпоинты авторизуются коротким токеном, а не постоянным ключом —
SSO-шлюз перед моделью, ваше собственное зарегистрированное OAuth-приложение,
облачный эндпоинт, токен для которого печатает вспомогательная команда. Блок
провайдера может нести `auth:` **ровно с одним** из двух механизмов:

```yaml
providers:
  corp-gateway:
    api_base: https://llm.corp.example/v1
    model: gpt-4o
    auth:
      oauth:
        auth_url:        https://sso.corp.example/authorize
        token_url:       https://sso.corp.example/token
        device_auth_url: https://sso.corp.example/device   # только для flow: device
        client_id:       orchestra-cli
        scopes:          [llm.invoke, offline_access]
        flow:            browser        # browser (по умолчанию) | device

  vertex:
    api_base: https://europe-west4-aiplatform.googleapis.com/v1
    model: gemini-2.5-pro
    auth:
      token_command: ["gcloud", "auth", "print-access-token"]
      token_command_ttl: 45m            # по умолчанию 5m
```

- `orchestra auth login <provider>` авторизует провайдера с `oauth:` один раз.
  `flow: browser` открывает браузер и ловит редирект на локальном порту;
  `flow: device` печатает код, который вводят на другом устройстве — для машин
  без браузера. Токен лежит в `~/.orchestra/llm-oauth/<provider>.json`
  (права 0600) и дальше обновляется молча.
- `orchestra auth logout <provider>` забывает его.
- `orchestra auth list` показывает механизм каждого провайдера и, для OAuth,
  сколько осталось текущему токену.
- `token_command` логина не требует: Orchestra запускает команду и кэширует её
  stdout на `token_command_ttl`.

`client_secret` — место в `.orchestra.local.yml`, а не здесь: секрет
конфиденциального клиента такой же секрет, как остальные.

**Пресетов провайдеров Orchestra не поставляет.** Endpoints и `client_id`
выше — ваши: ваше собственное зарегистрированное OAuth-приложение или шлюз
вашей организации. Orchestra сознательно не везёт с собой `client_id`, взятые
из приложений вендоров, чтобы работать под потребительской подпиской:
отправлять личность чужого приложения — это не то же самое, что авторизоваться
по OAuth.

### Глобальный конфиг: `~/.orchestra/config.yml`

Настройки, одинаковые во всех проектах — провайдеры, ключи, тиры, предпочтения — живут в `~/.orchestra/config.yml`. Проектный `.orchestra.yml` указывает только то, что отличается.

Порядок наложения (позже — сильнее):

```
~/.orchestra/config.yml          пользовательские значения по умолчанию
<проект>/.orchestra.yml          общий, коммитится
<проект>/.orchestra.local.yml    машинные оверрайды и секреты
```

`project_root` из глобального файла игнорируется — иначе все проекты смотрели бы в одну директорию. Ключи, заданные глобально, при сохранении настроек из TUI / VS Code **не** записываются в проектный файл: `.orchestra.yml` коммитится, и утащить туда ключ из домашней директории нельзя.

### Хуки

Хук — обычный процесс. Он получает событие JSON на stdin и может ответить решением на stdout:

```
stdin :  {"event":"pre_tool","tool":"write","input":{...},"session_id":"...","workspace_root":"..."}
stdout:  {"decision":"deny","reason":"на этой ветке правки запрещены до релиза"}
         {"decision":"modify","input":{"path":"safe.txt"}}
         {"decision":"allow","context":"репозиторий в релиз-фризе"}   # только user_prompt_submit
```

Всё опционально: хук, который не читает stdin и ничего не печатает, работает ровно как раньше — **ненулевой код выхода по-прежнему запрещает вызов**, а вывод, который не является JSON, решением не считается (иначе любой хук с логами стал бы случайным фильтром). `reason` уходит модели вместо «pre-tool hook denied»: механизм без правила модель исправить не может и зовёт тот же инструмент снова.

Те же данные приходят и в переменных окружения — `ORCH_TOOL_NAME`, `ORCH_TOOL_INPUT`, `ORCH_WORKSPACE_ROOT`, `ORCH_SESSION_ID`, `ORCH_HOOK_EVENT` — поверх окружения родителя (`PATH` на месте).

События: `pre_tool`, `post_tool`, `session_start`, `user_prompt_submit` (может запретить ход или дописать в него контекст), `pre_compact` (последний момент перед тем, как история будет сжата), `turn_end` (в том числе для упавших ходов). Для lifecycle-хуков `match` проверяется по имени события.

### Память проекта

Создайте `ORCHESTRA.md` в корне проекта — он будет автоматически инжектироваться в системный промпт агента (до 1 500 токенов, у каждой темы свой предел). Альтернативно: `.orchestra/memory/*.md` или `~/.orchestra/memory.md`. Ваши собственные постоянные инструкции — «как я хочу, чтобы ты работал», вне привязки к проекту — ложатся в `~/.orchestra/ORCHESTRA.md`; где они расходятся с проектными, агенту сказано следовать проектным. Этот файл — ваш: в отличие от `~/.orchestra/memory.md`, агент в него никогда не пишет. Если репозиторий уже содержит `AGENTS.md`, `CLAUDE.md` или `.cursorrules`, Orchestra читает их как fallback в этом порядке, если `ORCHESTRA.md` нет.

Личные заметки, не для коммита — `ORCHESTRA.local.md` рядом с основным файлом (`orchestra init` сам добавляет его в `.gitignore`). Агент получает его рядом с командным файлом, а не вместо него.

Внутри `ORCHESTRA.md` (или `ORCHESTRA.local.md`) работает `@import path/to/file.md` — путь относительно файла, где стоит `@import`, глубина вложенности ≤3, циклы обнаруживаются. Файлы вне проекта не подключаются (для `~/.orchestra/ORCHESTRA.md` — вне `~/.orchestra`). Так один корневой файл может подключать `docs/*.md`, а не копировать их содержимое. Битый импорт (не тот файл, цикл, превышена глубина) не рушит остальной файл — строка `@import ...` остаётся на месте с пометкой ошибки.

В TUI: `/memory` — слои памяти и pinned facts; `/memory open` открывает реальный файл проектных инструкций в `$EDITOR`; `/memory refresh` показывает, что фактически ушло в промпт на последнем ходу (байты по слоям против бюджета) — это читается из `memory.inject`-события в `.orchestra/llm_log.jsonl`, том же логе, куда уже пишутся события `memory.note`.

### Режим MCP-сервера

`orchestra mcp serve` отдаёт собственные инструменты понимания кода Orchestra (`explore`, `semantic_search`, `symbols`, `repo_map`, `runtime_query`, `lsp.*`) как MCP-сервер — любой MCP-совместимый клиент (Claude Code, Claude Desktop, Cursor и т.д.) может пользоваться ими напрямую. По умолчанию — stdio; `--http` включает Streamable HTTP и всегда требует токен (`--mcp-token` или `$ORCH_MCP_TOKEN`). `--http-addr` по умолчанию использует эфемерный порт `127.0.0.1:0` (один процесс — один workspace, поэтому фиксированный порт по умолчанию вызывал бы конфликты между параллельными процессами `mcp serve` для разных проектов) — задайте его явно как фиксированный `127.0.0.1:PORT`, если нужен стабильный адрес, на который MCP-клиент сможет переподключаться, так как порт по умолчанию меняется при каждом перезапуске.

```bash
orchestra mcp serve --workspace-root /path/to/project
```

### Поиск и ветвление сессий

`orchestra session search <запрос>` ищет текст по всем сообщениям во всех сохранённых сессиях проекта и печатает по строке на каждое совпадение с индексом сообщения; `-i` делает поиск регистронезависимым, `--all` добавляет поиск по reasoning и выводу инструментов (по умолчанию — только текст сообщений). `orchestra session fork <id> --at <индекс>` копирует историю сессии до указанного индекса в новую сессию, не трогая оригинал — в отличие от rewind, который обрезает историю на месте. В TUI: `/sessions <запрос>` фильтрует пикер сессий по тексту сообщений, а `/fork` создаёт ветку от чекпоинта и переключает в неё.

---

## Архитектура (ключевые абстракции)

**Два уровня патчей — строго разделены:**

- **External Patches** (`patch/patches`) — гибкий LLM-формат: `file.search_replace`, `file.unified_diff`, `file.write_atomic`. Содержат `file_hash` версии, которую читал LLM.
- **Internal Ops** (`patch/ops`) — детерминированный формат записи на диск: `file.replace_range`, `file.write_atomic`, `file.mkdir_all`. Координаты 0-based, end-exclusive. Каждая операция содержит `conditions.file_hash`.
- `patch/resolver` — мост: `ResolveExternalPatches` конвертирует External → Internal, перечитывая файлы и вычисляя точные диапазоны.
- `patch/applier` — запись ops; при `apply.output=patch` / `--output-patch` — unified diff без записи workspace.

**Agent loop** (`internal/agent/agent_run.go`): системный промпт + история → `llm.Complete` → `tool_call` (выполнить, добавить в историю, продолжить) или `final` (резолвить патчи → применить). Recoverable ошибки (`StaleContent`, `AmbiguousMatch`) возвращаются в историю компактными хинтами. Профили `fast`/`precision` — см. `docs/architecture/`.

**Три режима `apply`:**
1. `direct` — агент in-process.
2. `--via-core` — спавнит `orchestra core` как subprocess, управляет через JSON-RPC.
3. `--from-plan` — воспроизводит сохранённый `plan.json` без LLM.

Аудит TUI-пайплайна: [docs/architecture/tui-pipeline.md](docs/architecture/tui-pipeline.md). Planner–Worker: [docs/architecture/planner-worker.md](docs/architecture/planner-worker.md).

---

## Тесты

```bash
go vet ./...
go test ./...
go test -race ./...

# Один пакет / один тест
go test ./internal/agent -run TestAgent_Run -v
go test ./protocol/jsonrpc -race -count=10

# E2E с реальным LLM (не входит в CI)
$env:ORCH_E2E_LLM = "1"
go test ./tests/e2e_real_llm -v -count=1

# Planner–Worker E2E (mock, в CI)
go test ./tests/e2e_agent/... -run 'Orchestra|Worker|Ambiguous|Staging' -count=1
```

## TUI (консольный агент)

```bash
orchestra                  # интерактивный TUI (по умолчанию)
orchestra --apply          # LIVE: сразу пишет на диск
orchestra --apply --allow-exec
orchestra tui              # alias
```
 
---

## Web UI

```bash
orchestra web
```

Поднимает ядро, отдаёт чат на `127.0.0.1` и открывает браузер. Страница говорит
с ядром по WebSocket на `/ws` — это **поддерживаемый** транспорт
([docs/PROTOCOL.md](docs/PROTOCOL.md)), и именно он делает возможными стрим,
запросы разрешений и вопросы в браузере. Отладочный `core --http` так не умеет:
у него нет push-канала, и первый же инструмент, требующий подтверждения, повис
бы.

- `--port` — порт (0 = авто)
- `--token` — bearer-токен (генерируется, если пуст; страница получает его от
  сервера, руками копировать нечего)
- `--no-open` — не открывать браузер
- `--workspace-root` — корень воркспейса (по умолчанию — текущая директория)
- `--init` — сначала инициализировать воркспейс, если в нём нет `.orchestra.yml`
- `--announce` — sidecar-режим: одна JSON-строка discovery в stdout при старте
  и завершение по закрытию stdin (так работает desktop-приложение)

В v1 это чат со стримом, разрешения, вопросы и сессии.

`orchestra web` держит несколько проектов сразу — по ядру на каждый.
`GET /api/projects` перечисляет их, `POST /api/projects {"path":…}` открывает
(с `"init":true` — ещё и инициализирует репозиторий без `.orchestra.yml`),
`DELETE /api/projects/{id}` закрывает проект и освобождает его языковые серверы
и индекс — запись остаётся в списке; чтобы удалить её тоже, добавьте
`?forget=1`. Эту память — весь список, открытые и закрытые проекты, — показывает
боковая панель (rail), и хранится она в `~/.orchestra/projects.json`. Страница
аутентифицируется `HttpOnly`-cookie, которую сервер ставит при первой загрузке, —
токен не живёт ни в скриптах страницы, ни в адресной строке. Cookie одна на
браузерный профиль, поэтому один `orchestra web` на профиль.

Одна вкладка на проект: второе соединение к *тому же* проекту получает `409`,
пока живо первое, — MCP-хост этого ядра привязывается к одному клиенту. Разные
проекты друг другу не мешают. Закрытие вкладки завершает сессию, а висящий
запрос разрешения падает закрытым.

---

## Desktop

`ui/desktop/` — Tauri-оболочка поверх `orchestra web`: запускает ядро дочерним
процессом, открывает на него окно и гасит при закрытии окна. Сборка и запуск —
`cargo run` из `ui/desktop/src-tauri`, подробности в `ui/desktop/README.md`.
Инсталляторов и автообновления пока нет.

---

## Документация

- [Changelog](docs/CHANGELOG.md)
- [Protocol contract](docs/PROTOCOL.md)
- [Roadmap](docs/ROADMAP.md)
- [Agent modes](docs/modes.md) — authoritative для режимов
- [Planner–Worker architecture](docs/architecture/planner-worker.md)
- [TUI pipeline](docs/architecture/tui-pipeline.md)
- [LSP auto-provision](docs/architecture/lsp-auto-provision.md)
- [Commands & CLI reference](docs/commands-and-modes.md)
- [Tools & commands status](docs/tools-status.md)
- [Package paths (authoritative map)](docs/architecture/paths.md)
- [Module layout & import rules](docs/architecture/modules.md)

---

## Требования

- Go 1.26+
- LLM API: OpenAI-совместимый провайдер (LM Studio, vLLM, OpenAI, Anthropic…)

## Лицензия

MIT — см. [LICENSE](LICENSE). Лицензии зависимостей: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
