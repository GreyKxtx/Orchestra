# Рабочее место, этап 3: документ проекта и остальные настройки

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** во вкладке «Документ» видны шесть тем `ORCHESTRA.md` с пределами. Человек правит их сам, модель только предлагает. Начало каждой темы доходит до модели, и доходит один раз. В настройках есть страницы правил доступа, пределов, памяти, хуков, языковых серверов, веба, хранения и расхода.

**Устройство:** разбор, пределы, поиск команд и запись живут в новом пакете `internal/projectdoc`. Он ничего не запускает и не обращается к модели. Память (`internal/memory`) берёт из него готовый текст для запроса, ядро — операции для окна и инструмента. Настройки меняются через `editConfig`, как остальные; новое здесь — передача их работающим инструментам между ходами.

**Средства:** Go, JavaScript без фреймворка, `node:test`. Новых зависимостей нет.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`. Порядок этапов: `docs/superpowers/plans/2026-12-24-desktop-workspace-roadmap.md`.

## Очерёдность

| Задача | Чего ждёт | Общие файлы | Волна |
|---|---|---|---|
| 1. Разбор, пределы, текст для запроса | ничего | `tests/importrules/importrules_test.go` | 1а |
| 2. «Команды» и «Стек» из файлов сборки | ничего: предел приходит параметром | нет | 1а |
| 3. Память: список, забыть | ничего | нет | 1а |
| 4. Расход за период, что хранится | ничего | нет | 1а |
| 5. Настройки: проверка, ключ поиска, доверие | ничего | `internal/config/config.go`, `trust.go` | 1а |
| 6. Настройки инструментов меняются без перезапуска | ничего | `internal/tools/runner.go`, `internal/core/core_state.go` | 1а |
| 7. Запись документа, создание, предложения, `ResolveCommands` | 1, 2 | нет | 1б |
| 8. Своя доля в запросе, документ один раз | 1, 6 | `internal/tools/runner.go`, `internal/agent/agent_prompt.go`, `agent_run.go` | 1б |
| 9. `orchestra init` с новым документом | 7 | нет | 1в |
| 10. Правило из урока идёт в «Правила кода» | 7 | нет | 1в |
| 11. Методы документа | 7, контракт v30, защита путей этапа 2 | `internal/core/rpc_methods.go`, `docs/PROTOCOL.md` | 2 |
| 12. «Заполнить» | 11 | `internal/app`, `docs/PROTOCOL.md` | 2 |
| 13. Инструмент `doc_propose` | 7, контракт v30, защита путей, счёт постоянной части (этап 2) | `internal/toolspec`, `internal/tools/registry.go`, `internal/agent` | 2 |
| 14. Методы настроек | 5, 6, контракт v30 | `internal/core/rpc_methods.go`, `docs/PROTOCOL.md` | 2 |
| 15. Методы памяти, серверов, расхода | 3, 4, 6, контракт v30 | то же | 2 |
| 16. Вкладка «Документ»: темы и правка | 11 | `44-panel.js`, список сборки, `i18n.js`, `static/` | 3 |
| 17. Вкладка: создать, заполнить, предложения | 12, 13, 16 | `i18n.js`, `static/` | 3 |
| 18. Страницы «Правила доступа», «Пределы», «Память» | 14, 15 | `settings/list.js`, `50-settings.js`, `settingsHost.js`, `coreSettings.js`, `i18n.js`, `static/` | 3 |
| 19. Страницы «Хуки», «Языковые серверы», «Веб» | 18 | то же | 3 |
| 20. Страница «Хранение и расход» | 18 | то же | 3 |
| 21. Описания и сверка | все | `docs/` | 3 |

**Волна 1 начинается сегодня:** ни контракта, ни интерфейса, ни других этапов ей не нужно.

- **1а:** шесть задач сразу, общих файлов между собой у них нет. Задачи 1 и 2 — один пакет, но разные файлы.
- **1б:** 7 и 8 сразу. Задача 7 ждёт 1 и 2; задача 8 — 1 и 6: задачи 6 и 8 обе правят `runner.go`.
- **1в:** 9 и 10 сразу, после 7.

В волне 2 задачи ядра идут по одной: все они правят таблицу методов и `docs/PROTOCOL.md`. Задачу 13 можно вести рядом с 14 или 15. В волне 3 задачи интерфейса только по одной: каждая пересобирает `ui/web/static/`.

## Общие требования этого этапа

Действуют общие требования первого этапа и `CLAUDE.md`. Новое:

- **Мера.** 1 токен = 3 знака (руны), с округлением вверх. Одна функция, `projectdoc.Tokens`; её число показывает окно, она же не даёт сохранить лишнее. Окно само токены не считает иначе, чем ядро: общий пример проверяет обе стороны.
- **Тем шесть, и их список — одно место в коде** (`projectdoc.Topics`). Ни окно, ни инструмент не передают имя заголовка, только идентификатор темы.
- **Написанное человеком не режется на диске никогда.** Предел мешает сохранить и укорачивает то, что уходит в запрос; файл остаётся прежним.
- **Модель не пишет документ.** Её текст становится черновиком или предложением. В файл его кладёт действие человека.
- **Пакет `internal/projectdoc` ничего не запускает.** Команды из документа — текст из файла репозитория, то есть чужой код. Согласие спрашивает тот, кто запускает.
- **Что запускает программы, меняется только в доверенном проекте:** хуки, свои языковые серверы, разрешающие правила, сценарии в браузере агента. Отказ — ошибкой с понятным текстом, а не молча.
- **Запись** — под замком (`fsutil.LockFile`), с проверкой пути (`fsutil.CheckWriteInWorkspace`), целиком (`fsutil.AtomicWriteFile`).
- Версию протокола ни одна задача не меняет: список добавлений ниже ведущий вносит одной задачей контракта.

## На что смотреть особо

1. **Правка человеком и окном одновременно.** Файл изменился в редакторе, окно записывает старое. Запись отклоняется, набранное остаётся в поле. — `TestSetTopic_RefusesAStaleHash` (7), `doc: a stale save keeps what was typed` (16).
2. **Текст темы ломает разбор.** Внутри темы строка `## …` или незакрытый блок кода: появляется седьмая тема или пропадают следующие. — `TestSetTopic_RefusesTextThatChangesOtherTopics` (7).
3. **`CLAUDE.md` перестаёт читаться молча.** Рядом появился пустой `ORCHESTRA.md`. — `TestFindProjectInstructions_AnEmptyDocumentShadowsNothing` (8), `TestAdopt_SaysWhatStopsBeingRead` (7).
4. **Документ ушёл дважды или не ушёл вовсе.** Главный агент получает его в начале, исполнитель без памяти — с первым чтением файла; каждый ровно один раз. — `TestProjectDoc_ReachesEachAgentOnce` (8).
5. **Настройка сохранена, а инструмент работает по старой.** Или новая настройка меняется под идущей командой. — `TestRunnerSettings_ReachTheNextTurnNotTheRunningOne` (6).

## Что нужно от других этапов

| От кого | Что | Какой вид ожидаю |
|---|---|---|
| Этап 2 | Защита путей | Одна проверка на все пути записи модели. В неё можно добавить правило вида `func(root, rel string) bool`; этот этап даёт `projectdoc.Protects` |
| Этап 2 | Счёт постоянной части запроса и тест на неё | Место, куда добавляются схема `doc_propose` и текст документа; тест падает, когда часть вырастает |
| Ведущий | Контракт v30 | Таблица «Добавления в протокол» целиком |

Задачи 11 и 13 сливаются после защиты путей: созданный документ меняет только человек.

## Что получают другие этапы

Готово после задачи 7, в волне 1. Этапы 5 и 6 пользуются только этим:

```go
package projectdoc

type CommandKind string

const (
	CommandDev   CommandKind = "dev"   // «Разработка»
	CommandTest  CommandKind = "test"  // «Тесты»
	CommandCheck CommandKind = "check" // «Проверка»
	CommandDemo  CommandKind = "demo"  // «Демо»
	CommandProd  CommandKind = "prod"  // «Прод»
)

// CommandKinds — порядок строк темы.
var CommandKinds = []CommandKind{CommandDev, CommandTest, CommandCheck, CommandDemo, CommandProd}

type CommandSource string

const (
	SourceDocument CommandSource = "document"
	SourceManifest CommandSource = "manifest"
)

type Command struct {
	Kind   CommandKind
	Lines  []string      // команды по порядку, каждая из своих обратных кавычек; пусто — запускать нечего
	Text   string        // строка документа после двоеточия, как написана
	Source CommandSource
	From   string        // "ORCHESTRA.md", "package.json", "go.mod", …
}

// Key — отпечаток текста команды (вид и Lines) и больше ничего: согласие,
// данное одному тексту, не переходит на другой.
func (c Command) Key() string

type Commands []Command

func (cs Commands) Of(kind CommandKind) (Command, bool)

// ResolveCommands — команды проекта: сначала документ, а чего в нём нет —
// из файлов сборки. Проект без того и другого даёт пустой список и nil.
func ResolveCommands(root string) (Commands, error)
```

Обещания:

- Строка документа главнее файла сборки целиком: если «Тесты» записаны, найденные `go test` не добавляются.
- Строка без обратных кавычек командой не считается: `Lines` пуст, `Text` есть. «Смотри README» запускать нельзя.
- Команды выполняются из корня проекта. Несколько пар кавычек в строке — несколько команд по порядку.
- Читается файл на диске, а не предложенные правки: команда, которую изменила модель в этом же ходе, не попадёт в проверку до принятия.
- `Key` говорит только о тексте команды. `npm test` сохраняет ключ, когда в `package.json` изменился сам сценарий; кому это важно, тот учитывает содержимое файла сборки (`From`) сам.
- Запуск, согласие и `internal/execpolicy` — дело вызывающего.

## Добавления в протокол

Типы — в новых файлах `protocol/wire/projectdoc.go` и `protocol/wire/settings.go`. Версию ставит задача контракта.

| Имя | Параметры | Ответ |
|---|---|---|
| `project.doc_get` | — | `ProjectDoc` |
| `project.doc_set` | `ProjectDocSetParams{topic, text, hash, replaces?}` | `ProjectDoc` |
| `project.doc_adopt` | `ProjectDocAdoptParams{from, lang, hash, preview}` | `ProjectDocAdoptResult{doc?, before, after, shadows[], moved[]}` |
| `project.doc_fill` | `ProjectDocFillParams{topics?[]}` | `ProjectDocFillResult{drafts[]{topic, text, tokens, source: "manifest"\|"model", cut}, note?}` |
| `project.doc_respond` | `ProjectDocRespondParams{id, accept, line?, hash, replaces?}` | `ProjectDocRespondResult{doc, applied, full}` |
| `runtime.get_settings` | — | `RuntimeSettings` |
| `runtime.configure_settings` | `RuntimeConfigureSettingsParams` | `RuntimeSettings` |
| `memory.list` | `MemoryListParams{scope}` | `MemoryListResult{entries[]{id, scope, type, text, at?, pinned}}` |
| `memory.add` | `MemoryAddParams{scope, type, text}` | `MemoryListResult` |
| `memory.forget` | `MemoryForgetParams{scope, id}` | `MemoryListResult` |
| `lsp.status` | — | `LSPStatusResult{servers[]}` |
| `lsp.ensure` | `LSPEnsureParams{id}` | `LSPStatusResult` |
| `usage.summary` | `UsageSummaryParams{days}` | `UsageSummaryResult{models[], total, stored}` |
| `storage.prune_patches` | `StoragePrunePatchesParams{keep}` | `StoragePrunePatchesResult{removed, stored}` |
| событие `doc_proposal` в `agent/event` | `{id, topic, line, why}` | — |

Поля, у которых в таблице нет типа, — строки; `hash`, `topic`, `id`, `scope`, `lang`, `from` — строки, `preview`, `accept`, `applied`, `full`, `cut`, `pinned` — `bool`, `days`, `keep`, `removed`, `tokens` — `int`, даты — RFC 3339 строкой. Составные типы:

```go
// protocol/wire/projectdoc.go
type ProjectDoc struct {
	Kind       string               `json:"kind"` // none | template | handwritten | adopted | fallback
	File       string               `json:"file,omitempty"`     // что читает модель
	Hash       string               `json:"hash,omitempty"`     // для следующей записи
	Replaces   string               `json:"replaces,omitempty"` // этот файл перестанет читаться с первым текстом
	Topics     []ProjectDocTopic    `json:"topics"`
	Commands   []ProjectDocCommand  `json:"commands"`
	Rest       ProjectDocRest       `json:"rest"`
	SentTokens int                  `json:"sent_tokens"`
	TotalLimit int                  `json:"total_limit"`
	Shadowed   []string             `json:"shadowed,omitempty"`
	DeadPaths  []ProjectDocPath     `json:"dead_paths,omitempty"`
	Proposals  []ProjectDocProposal `json:"proposals,omitempty"`
}
type ProjectDocTopic struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Tokens int    `json:"tokens"`
	Limit  int    `json:"limit"`
	Over   bool   `json:"over,omitempty"`
}
type ProjectDocCommand struct {
	Kind   string   `json:"kind"` // dev | test | check | demo | prod
	Lines  []string `json:"lines"`
	Text   string   `json:"text,omitempty"`
	Source string   `json:"source"` // document | manifest
	From   string   `json:"from"`
}
type ProjectDocRest struct {
	Text       string `json:"text"`
	Tokens     int    `json:"tokens"`
	SentTokens int    `json:"sent_tokens"`
}
type ProjectDocPath struct {
	Topic string `json:"topic"`
	Path  string `json:"path"`
}
type ProjectDocProposal struct { // и тело события doc_proposal
	ID    string `json:"id"`
	Topic string `json:"topic"`
	Line  string `json:"line"`
	Why   string `json:"why,omitempty"`
	At    string `json:"at"`
}

// protocol/wire/settings.go
// IntSetting: Value 0 — действует Default.
type IntSetting struct {
	Value   int `json:"value"`
	Default int `json:"default"`
}
type RuntimeSettings struct {
	Trusted     bool                `json:"trusted"`
	Pending     bool                `json:"pending,omitempty"` // инструменты получат новое после идущих ходов
	Permissions PermissionsSettings `json:"permissions"`
	Limits      LimitsSettings      `json:"limits"`
	Exec        ExecSettings        `json:"exec"`
	Memory      MemorySettings      `json:"memory"`
	Hooks       HooksSettings       `json:"hooks"`
	LSP         LSPSettings         `json:"lsp"`
	Web         WebSettings         `json:"web"`
	Retention   RetentionSettings   `json:"retention"`
}
// Revision есть в каждом блоке. Ignored: блок записан в проекте, но до
// доверия не действует.
type PermissionsSettings struct {
	Revision  string           `json:"revision"`
	Ignored   bool             `json:"ignored,omitempty"`
	Rules     []SettingsRule   `json:"rules"`
	UserRules []SettingsRule   `json:"user_rules"`
}
type SettingsRule struct {
	Tool    string `json:"tool"`
	Pattern string `json:"pattern,omitempty"`
	Action  string `json:"action"` // allow | ask | deny
}
type LimitsSettings struct {
	Revision            string     `json:"revision"`
	MaxSteps            IntSetting `json:"max_steps"`
	TurnMaxTasks        IntSetting `json:"turn_max_tasks"`
	TurnMaxWallS        IntSetting `json:"turn_max_wall_s"`
	CompactThresholdPct IntSetting `json:"compact_threshold_pct"` // 0 — само, -1 — выключено
}
type ExecSettings struct {
	Revision string     `json:"revision"`
	TimeoutS IntSetting `json:"timeout_s"`
	Shadow   bool       `json:"shadow"`
}
type MemorySettings struct {
	Revision          string `json:"revision"`
	SessionEnabled    bool   `json:"session_enabled"`
	AutoSummaryMemory bool   `json:"auto_summary_memory"`
	GlobalEnabled     bool   `json:"global_enabled"`
}
type HooksSettings struct {
	Revision string                    `json:"revision"`
	Ignored  bool                      `json:"ignored,omitempty"`
	Enabled  bool                      `json:"enabled"`
	Events   map[string][]SettingsHook `json:"events"` // pre_tool, post_tool, session_start, user_prompt_submit, pre_compact, turn_end
}
type SettingsHook struct {
	Match     string   `json:"match,omitempty"`
	Command   []string `json:"command"`
	TimeoutMS int      `json:"timeout_ms,omitempty"`
}
type LSPSettings struct {
	Revision    string              `json:"revision"`
	Ignored     bool                `json:"ignored,omitempty"`
	Enabled     bool                `json:"enabled"`
	AutoInstall string              `json:"auto_install"` // ask | true | false
	Servers     []SettingsLSPServer `json:"servers"`
}
type SettingsLSPServer struct { // env и init_options файла не видны и сохраняются
	Language   string   `json:"language"`
	Extensions []string `json:"extensions,omitempty"`
	Command    []string `json:"command,omitempty"`
	Disabled   bool     `json:"disabled,omitempty"`
}
type WebSettings struct {
	Revision         string     `json:"revision"`
	SearchProvider   string     `json:"search_provider"` // "" | brave | tavily
	KeySet           bool       `json:"key_set"`         // самого ключа в ответе нет
	FetchTimeoutS    IntSetting `json:"fetch_timeout_s"`
	BrowserHeadless  bool       `json:"browser_headless"`
	BrowserTimeoutMS IntSetting `json:"browser_timeout_ms"`
	BrowserAllowEval bool       `json:"browser_allow_eval"`
}
type RetentionSettings struct {
	Revision string     `json:"revision"`
	Sessions IntSetting `json:"sessions"` // -1 — всё
	Patches  IntSetting `json:"patches"`
}

// Блок без указателя не меняется; поле без указателя в блоке — тоже.
// Списки заменяются целиком.
type RuntimeConfigureSettingsParams struct {
	Permissions *PermissionsPatch `json:"permissions,omitempty"`
	Limits      *LimitsPatch      `json:"limits,omitempty"`
	Exec        *ExecPatch        `json:"exec,omitempty"`
	Memory      *MemoryPatch      `json:"memory,omitempty"`
	Hooks       *HooksPatch       `json:"hooks,omitempty"`
	LSP         *LSPPatch         `json:"lsp,omitempty"`
	Web         *WebPatch         `json:"web,omitempty"`
	Retention   *RetentionPatch   `json:"retention,omitempty"`
}
type PermissionsPatch struct {
	Revision string          `json:"revision"`
	Rules    *[]SettingsRule `json:"rules,omitempty"`
}
type LimitsPatch struct {
	Revision            string `json:"revision"`
	MaxSteps            *int   `json:"max_steps,omitempty"`
	TurnMaxTasks        *int   `json:"turn_max_tasks,omitempty"`
	TurnMaxWallS        *int   `json:"turn_max_wall_s,omitempty"`
	CompactThresholdPct *int   `json:"compact_threshold_pct,omitempty"`
}
type ExecPatch struct {
	Revision string `json:"revision"`
	TimeoutS *int   `json:"timeout_s,omitempty"`
	Shadow   *bool  `json:"shadow,omitempty"`
}
type MemoryPatch struct {
	Revision          string `json:"revision"`
	SessionEnabled    *bool  `json:"session_enabled,omitempty"`
	AutoSummaryMemory *bool  `json:"auto_summary_memory,omitempty"`
	GlobalEnabled     *bool  `json:"global_enabled,omitempty"`
}
type HooksPatch struct {
	Revision string                     `json:"revision"`
	Enabled  *bool                      `json:"enabled,omitempty"`
	Events   *map[string][]SettingsHook `json:"events,omitempty"`
}
type LSPPatch struct {
	Revision    string               `json:"revision"`
	Enabled     *bool                `json:"enabled,omitempty"`
	AutoInstall *string              `json:"auto_install,omitempty"`
	Servers     *[]SettingsLSPServer `json:"servers,omitempty"`
}
type WebPatch struct {
	Revision         string  `json:"revision"`
	SearchProvider   *string `json:"search_provider,omitempty"`
	SearchKey        string  `json:"search_key,omitempty"`       // пусто — прежний
	SearchKeyClear   bool    `json:"search_key_clear,omitempty"` // убрать ключ
	FetchTimeoutS    *int    `json:"fetch_timeout_s,omitempty"`
	BrowserHeadless  *bool   `json:"browser_headless,omitempty"`
	BrowserTimeoutMS *int    `json:"browser_timeout_ms,omitempty"`
	BrowserAllowEval *bool   `json:"browser_allow_eval,omitempty"`
}
type RetentionPatch struct {
	Revision string `json:"revision"`
	Sessions *int   `json:"sessions,omitempty"`
	Patches  *int   `json:"patches,omitempty"`
}

type LSPStatusResult struct {
	Servers []LSPServerStatus `json:"servers"`
}
type LSPServerStatus struct {
	ID         string   `json:"id"` // для lsp.ensure; пусто у своего сервера
	Language   string   `json:"language"`
	Extensions []string `json:"extensions,omitempty"`
	Source     string   `json:"source"` // config | detected
	State      string   `json:"state"`  // off | missing | ready | running
	CanInstall bool     `json:"can_install,omitempty"`
	Error      string   `json:"error,omitempty"`
}

type UsageSummaryResult struct {
	Since  string         `json:"since,omitempty"`
	Models []UsageOfModel `json:"models"`
	Total  UsageOfModel   `json:"total"`
	Stored StoredCounts   `json:"stored"`
}
type UsageOfModel struct {
	Provider         string  `json:"provider,omitempty"`
	Model            string  `json:"model,omitempty"`
	Calls            int     `json:"calls"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	CostUSD          float64 `json:"cost_usd,omitempty"`
	Priced           bool    `json:"priced"`
}
type StoredCounts struct { // и поле stored у storage.prune_patches
	Sessions     int   `json:"sessions"`
	SessionBytes int64 `json:"session_bytes"`
	Patches      int   `json:"patches"`
	PatchBytes   int64 `json:"patch_bytes"`
}
```

Новый инструмент `doc_propose` требует новой `ToolsVersion`; её тоже ставит задача контракта.

## Новые файлы интерфейса и надписи

| Файл | Приставка классов | Область ключей в `i18n.js` |
|---|---|---|
| `ui/web/src/84-project-doc.js` (номер уточняется при слиянии) | `pd-` | `pd.*` |
| `ui/web/src/84-project-doc-parts.js` | `pd-` | `pd.*` |
| `ui/web/css/doc.css` | `pd-` | — |
| `ui/web/src/settings/pages-rules.js` | общие классы страниц | `rul.*`, `st.page.rules` |
| `ui/web/src/settings/pages-limits.js` | то же | `lim.*`, `st.page.limits` |
| `ui/web/src/settings/pages-memory.js` | то же | `mem.*`, `st.page.memory` |
| `ui/web/src/settings/pages-hooks.js` | то же | `hk.*`, `st.page.hooks` |
| `ui/web/src/settings/pages-lsp.js` | то же | `ls.*`, `st.page.lsp` |
| `ui/web/src/settings/pages-web.js` | то же | `wbs.*`, `st.page.web` |
| `ui/web/src/settings/pages-usage.js` | то же | `use.*`, `st.page.usage` |

Приставка `web.*` уже занята окном, поэтому у страницы «Веб» — `wbs.*`. Остальные сейчас свободны; исполнитель проверяет это ещё раз перед добавлением. Страницы `access` (уровень для новых чатов) и `browser` (браузер окна) из первого этапа не меняются: правила доступа — отдельная страница `rules`, поиск и браузер агента — страница `web`.

---

# Волна 1

## Задача 1. Разбор, пределы и текст для запроса

**Файлы:**
- Создать: `internal/projectdoc/doc.go`, `topics.go`, `parse.go`, `prompt.go`, `paths.go`
- Тест: `internal/projectdoc/parse_test.go`, `prompt_test.go`, `paths_test.go`, `testdata/`
- Изменить: `tests/importrules/importrules_test.go`

**Даёт:**

```go
type TopicID string

const (
	TopicAbout, TopicStack, TopicArchitecture TopicID = "about", "stack", "architecture"
	TopicCommands, TopicRules, TopicDecisions TopicID = "commands", "rules", "decisions"
)

type Topic struct {
	ID      TopicID
	Titles  map[string]string // "ru", "en"
	Limit   int               // токенов
}

var Topics []Topic       // шесть, в порядке файла
const TotalLimit = 1500
const FileName = "ORCHESTRA.md"
const Marker = "<!-- orchestra:project-doc v1 -->"

func TopicByID(id TopicID) (Topic, bool)
func Tokens(s string) int // (руны+2)/3

type Document struct { /* неэкспортируемые части файла, в порядке файла */ }

func Parse(data []byte) Document
func (d Document) Bytes() []byte               // байт в байт то, что было
func (d Document) Adopted() bool               // есть Marker
func (d Document) Lang() string                // язык заголовков; без них — ""
func (d Document) Has(id TopicID) bool
func (d Document) Text(id TopicID) string      // тело без крайних пустых строк
func (d Document) Rest() string                // всё, что вне шести тем
func (d Document) Empty() bool                 // нет ни текста тем, ни остального
func (d Document) With(id TopicID, text string) Document

type PromptOptions struct {
	Topics    []TopicID           // пусто — все и остальное; иначе только они
	MaxTokens int                 // 0 — TotalLimit
	Expand    func(string) string // вставка файлов по @-ссылке; nil — нет
}
func (d Document) ForPrompt(o PromptOptions) string

type DeadPath struct{ Topic TopicID; Path string }
func DeadPaths(root string, d Document) []DeadPath
```

**Решения:**

| Тема | Заголовки | Предел |
|---|---|---|
| `about` | `## Что это`, `## About` | 150 |
| `stack` | `## Стек`, `## Stack` | 150 |
| `architecture` | `## Архитектура`, `## Architecture` | 300 |
| `commands` | `## Команды`, `## Commands` | 250 |
| `rules` | `## Правила кода`, `## Code rules` | 400 |
| `decisions` | `## Решения`, `## Decisions` | 250 |

- Тема — только заголовок второго уровня, точно по списку, без учёта регистра и крайних пробелов. Она длится до следующего заголовка первого или второго уровня. Заголовки внутри блока кода (``` и ~~~) не считаются. Второй такой же заголовок — остальной текст, а не вторая тема.
- Окончания строк (`\n`, `\r\n`), метка BOM, пустые строки и чужие разделы сохраняются. `With` меняет тело одной темы; если темы нет, добавляет её заголовок на место по порядку тем, на языке документа.
- `ForPrompt`: сначала раскрываются `@`-ссылки **внутри тела темы**, затем тело режется с конца до предела темы. Так вставленный файл с заголовками не создаёт тем. Остальной текст получает то, что осталось от общего предела, и режется с конца. Пометка обрезанного — отдельная строка со ссылкой на файл. Пустые темы и метка в запрос не идут. Порядок — порядок файла.
- Документ без известных заголовков — весь «остальной текст», до 1 500 токенов.
- Заголовки и пометки обрезки сверх предела тем занимают не больше 200 знаков: это проверяется.
- Путь — текст в обратных кавычках вида `^[\w.-]+(\/[\w.-]+)+\/?$`. Проверяется через `fsutil.ResolveInWorkspace`; путь вне проекта считается неживым. Неживой путь показывается, но сохранять не мешает.
- Пакет зависит только от стандартной библиотеки и `patch/fsutil`.

**Шаги:**
- [ ] Примеры в `testdata/`: русский, английский, с CRLF и BOM, с чужими разделами, с блоками кода, прежний шаблон, пустой.
- [ ] Тесты разбора, затем `parse.go`. Тесты текста, затем `prompt.go`. Тесты путей, затем `paths.go`.
- [ ] Правило слоёв: `TestProjectDocStaysALeaf`.

**Тесты:**
- `TestParse_RoundTripsByteForByte` — каждый пример: `Bytes()` равен входу.
- `TestParse_KnowsTheSixTopicsInBothLanguages`.
- `TestParse_HeadingInsideAFenceIsText`; `TestParse_SecondHeadingOfATopicIsRest`.
- `TestTopics_LimitsAddUpToTheTotal` — сумма пределов равна `TotalLimit`.
- `TestTokens_CountsLettersNotBytes` — 300 русских и 300 латинских букв дают по 100.
- `TestWith_LeavesOtherBytesAlone` — вне темы ни один байт не изменился, в том числе при CRLF.
- `TestForPrompt_StartOfEveryTopicIsThere` — все шесть тем втрое длиннее предела, по-русски и по-английски: первая строка каждой есть в тексте, последних нет. **Приёмка: «начало каждой темы доходит до модели».**
- `TestForPrompt_StaysInItsShare` — не больше 4 700 знаков при любом входе.
- `TestForPrompt_AnImportCannotAddATopic`.
- `TestForPrompt_HandwrittenKeepsItsStart`.
- `TestDeadPaths_FindsOnlyPathsThatAreGone`.
- `FuzzParse_RoundTrips`.

**Готово, когда** пакет собран, тесты зелёные на Linux и Windows, посторонних зависимостей нет.

## Задача 2. «Команды» и «Стек» из файлов сборки

**Файлы:**
- Создать: `internal/projectdoc/commands.go`, `detect.go`
- Тест: `internal/projectdoc/commands_test.go`, `detect_test.go`

**Даёт:** типы и `Key`, `Of` из раздела «Что получают другие этапы» и

```go
// ParseCommands читает тело темы «Команды».
func ParseCommands(text, from string) Commands
// DetectCommands и DetectStack читают файлы сборки в корне проекта.
func DetectCommands(root string) Commands
// maxRunes — предел темы в знаках: пакет тем этой функции не нужен.
func DetectStack(root, lang string, maxRunes int) string
// RenderCommands — тело темы с найденными командами; ненайденного вида нет.
func RenderCommands(cs Commands, lang string) string
```

**Решения:**
- Строка темы: необязательный маркер списка, название, двоеточие. Названия: «Разработка / Dev», «Тесты / Tests», «Проверка / Check», «Демо / Demo», «Прод / Prod», без учёта регистра. Повтор вида — действует первая строка.
- Смотрим только корень проекта, файл не больше 1 МиБ, чтение через `fsutil.ReadInWorkspace`. Битый файл пропускается.

| Файл | Разработка | Тесты | Проверка | Демо | Прод |
|---|---|---|---|---|---|
| `go.mod` | `go run ./cmd/<имя>`, если в `cmd` ровно одна программа | `go test ./...` | `go vet ./...` | — | — |
| `package.json`, `scripts` | `dev`, иначе `start` | `test`, кроме заглушки npm | `check`, `typecheck`, `lint` — все, что есть | `demo`, иначе `preview` | `deploy` |
| `Cargo.toml` | `cargo run`, если есть `src/main.rs` | `cargo test` | `cargo clippy`, если есть `clippy.toml`, иначе `cargo check` | — | — |
| `pyproject.toml`, `requirements*.txt` | — | `pytest`, если он упомянут | `ruff check .`, если он упомянут | — | — |
| `Makefile` | цель `dev`, `run` | `test` | `check`, `lint` | `demo` | `deploy` |

- Несколько файлов: команды одного вида складываются в порядке таблицы. `Makefile` заполняет только виды, которых не нашлось. Чего нет — того нет, догадок не делаем.
- Менеджер пакетов — по файлу блокировки: `pnpm-lock.yaml`, `yarn.lock`, `bun.lock`/`bun.lockb`, иначе `npm`.
- Имя сценария и цели попадает в команду, только если состоит из `[A-Za-z0-9:_.-]`: чужое имя не должно дописать к команде вторую.
- «Стек»: язык и его версия из файла, менеджер пакетов, до восьми прямых зависимостей по порядку в файле. Лишнее отбрасывается целыми строками до `maxRunes`. Косвенные зависимости Go не показываются.

**Шаги:**
- [ ] Тесты таблицей с временными папками, затем `detect.go` и `commands.go`.

**Тесты:**
- `TestParseCommands_OnlyBackticksAreCommands` — «Тесты: смотри README» даёт пустой `Lines` и непустой `Text`.
- `TestParseCommands_SeveralSpansKeepTheirOrder`; `TestParseCommands_BothLanguages`.
- `TestCommandKey_ChangesWithAnyEdit`.
- `TestDetectCommands_ByManifest` — строка на каждую клетку таблицы.
- `TestDetectCommands_SkipsTheNpmPlaceholder`; `TestDetectCommands_PackageManagerFromTheLockFile`.
- `TestDetectCommands_RefusesAScriptNameThatIsMoreThanAName` — `"dev && x"`.
- `TestDetectCommands_BrokenManifestIsSkipped`; `TestDetectCommands_EmptyFolder`.
- `TestDetectStack_FitsItsTopic` — 200 зависимостей, итог не длиннее `maxRunes`, последняя строка целая.
- `TestRenderCommands_ReadsBack` — `ParseCommands(RenderCommands(x))` даёт те же команды, оба языка.

**Готово, когда** таблица покрыта, ни один тест не запускает программ.

## Задача 3. Память: список и «Забыть»

**Файлы:**
- Создать: `internal/memory/manage.go`
- Тест: `internal/memory/manage_test.go`

**Берёт:** `splitEntries`, `EntryTypeOf`, `entryTimestamp`, `entryBody`, `IsPinnedEntry`, `(*Store).AppendEntry`.

**Даёт:**

```go
type Entry struct {
	ID     string    // первые 12 знаков sha256 записи целиком
	Scope  string    // "project" | "global"
	Type   string
	Text   string    // без служебной строки
	At     time.Time // нулевое, если даты нет
	Pinned bool
}
func (s *Store) Entries(scope string) ([]Entry, error) // новые первыми
func (s *Store) Forget(scope, id string) error
var ErrNoEntry error
```

**Решения:** `project` — `.orchestra/memory/agent.md`, `global` — `~/.orchestra/memory.md`; другая область — ошибка. `Forget` держит тот же замок (`<файл>.lock`), что `AppendEntry`, и пишет через `fsutil.AtomicWriteFile`. Остальные записи сохраняются байт в байт. Одинаковые записи имеют один идентификатор; удаляется одна. Файл, ведущий за пределы проекта, не читается и не пишется.

**Тесты:** `TestEntries_NewestFirstWithTypeAndDate`; `TestForget_LeavesTheOthersByteForByte`; `TestForget_UnknownIDChangesNothing`; `TestForget_AndAppendTogether` (`-race`: удаление и двадцать добавлений, ни одно не потеряно); `TestEntries_LinkOutOfTheProjectIsNotRead`; `TestForget_IsGoneFromTheNextInject`.

**Готово, когда** забытая запись не попадает в следующий запрос, а соседние не изменились.

## Задача 4. Расход за период и что хранится

**Файлы:**
- Создать: `internal/usage/period.go`, `internal/retention/stored.go`
- Тест: `internal/usage/period_test.go`, `internal/retention/stored_test.go`

**Даёт:**

```go
// usage
type Summary struct {
	Models []ModelUse
	Total  Entry
	Since  time.Time // начало периода или первая запись, если она позже
}
type ModelUse struct {
	Entry
	Priced bool // цена известна; иначе показываются только токены
}
func Since(records []Record, from time.Time) []Record
func Summarize(records []Record, from time.Time) Summary

// retention
type Stored struct{ Files int; Bytes int64 }
func Patches(dir string) Stored                   // только файлы с именем выгрузки
func Matching(dir, suffix string) Stored
func RemovePatches(dir string, keep int) (removed int)
```

**Решения:** запись относится к периоду по `finished_at`; без разборчивой даты она не входит ни в один период. `Priced` ложно, когда вся стоимость модели за период 0: окно пишет токены без цены, а не «$0». Счёт денег не меняется. `RemovePatches` удаляет только файлы, которые назвала сама программа (`exportName`), старые первыми; `keep` меньше нуля ничего не удаляет.

**Тесты:** `TestSummarize_CountsOnlyThePeriod`; `TestSummarize_NoPriceIsNotZeroDollars`; `TestSummarize_UndatedRecordIsInNoPeriod`; `TestStored_CountsOnlyExports`; `TestRemovePatches_LeavesTheUsersOwnFiles`; `TestStored_MissingFolderIsZero`.

**Готово, когда** рядом с выгрузками лежит чужой `.patch` и он остаётся.

## Задача 5. Настройки: проверка, ключ поиска, доверие

**Файлы:**
- Создать: `internal/config/settings_check.go`, `internal/config/gated.go`
- Изменить: `internal/config/env_keys.go`, `key_owner.go`, `trust.go`, `config.go` (`Validate`)
- Тест: `internal/config/settings_check_test.go`, `gated_test.go`, `search_key_test.go`

**Даёт:**

```go
// CheckRule, CheckHook и CheckLSPServer говорят о значении, которое задаёт человек.
func CheckRule(r PermissionRule) error
func CheckHook(h HookSpec) error
func CheckLSPServer(s LSPServerConfig) error

// Gated: блок действует только в доверенном проекте.
type GatedBlock string // "hooks", "lsp.servers", "permissions.allow", "browser.allow_eval"
func (c *ProjectConfig) MayChange(b GatedBlock) error // ErrNotTrusted
var ErrNotTrusted error

// ProjectBlocks — хуки, серверы и правила так, как они записаны в файлах
// проекта, до отсева по доверию. Только для показа: действует cfg из Load.
type ProjectBlocks struct {
	Hooks   HooksConfig
	Servers []LSPServerConfig
	Rules   []PermissionRule
}
func ReadProjectBlocks(configPath string) (ProjectBlocks, error)
```

**Решения:**
- Ключ поиска хранится как остальные ключи: значение живёт в `.orchestra.env`, в `.orchestra.yml` остаётся `${ORCHESTRA_SEARCH_API_KEY}`. Для этого поле входит в `eachKeyField`, `expandEnvRefs` и `restoreEnvRefs`; адрес владельца — адрес службы поиска. Ключ, уже записанный в файле, продолжает работать.
- До доверия в этом поле раскрывается только его собственная переменная, `ORCHESTRA_SEARCH_API_KEY`; ссылка на любую другую — после доверия. Поэтому ключ, сохранённый из окна, работает сразу.
- Правило: инструмент не пуст, действие `allow`, `deny` или `ask`, образец разбирается тем же способом, что в `internal/agent/guard`. Проверку образца пакет настроек делает сам, чужого импорта не добавляет (`TestConfigStaysALeaf`).
- `MayChange` отказывает, когда доверие требуется и его нет. В проекте без опасных настроек доверие уже есть, и первый хук из окна сохраняется вместе с ним (`savedByUser`).
- `ReadProjectBlocks` ничего не раскрывает и не запускает. Действующую настройку читают только через `Load`.
- Копию для команд (`exec.shadow`) и `lsp.auto_install` доверие не держит: копия и сейчас не в списке опасных настроек, а ставить серверы самому — значение по умолчанию, и ставятся только серверы из встроенного списка.

**Тесты:** `TestSearchKey_GoesToTheEnvFile` — после сохранения в `.orchestra.yml` нет значения ключа; `TestSearchKey_LiteralInTheFileStillWorks`; `TestSearchKey_OnlyItsOwnVariableBeforeTrust`; `TestSearchKey_SavedBeforeTrustWorks`; `TestReadProjectBlocks_ShowsWhatLoadIgnores` — и `Load` по-прежнему без них; `TestCheckRule_SaysWhatIsWrong`; `TestMayChange_RefusesBeforeTrust` — по строке на каждый блок; `TestFirstHookFromTheUserKeepsTrust`; `TestTrustHash_UnchangedForProjectsWithoutASearchKey`.

**Готово, когда** ни одно сохранение не оставляет ключ в `.orchestra.yml`, а доверие прежних проектов не слетело.

## Задача 6. Настройки инструментов меняются без перезапуска

**Файлы:**
- Создать: `internal/tools/runner_settings.go`
- Изменить: `internal/tools/runner.go`, `exec_delegate.go`, `web_delegate.go`, `shadow.go`, `turn.go`; остальные обращения к `r.lspManager` в `internal/tools`; `internal/tools/browser` — только если нужно закрыть клиент
- Изменить: `internal/core/core.go`, `core_state.go`, `workspace_trust.go`
- Тест: `internal/tools/runner_settings_test.go`, `internal/core/runner_settings_test.go`

**Даёт:**

```go
// tools
type RunnerSettings struct {
	ExecTimeout        time.Duration
	ExecOutputLimit    int
	ExecEnvPassthrough []string
	ShadowExec         bool
	WebFetchTimeout    time.Duration
	WebMaxContentBytes int
	WebSearch          config.WebSearchConfig
	LSP                config.LSPConfig
	Browser            config.BrowserConfig
	ArchLayers         []string
}
// Reconfigure зовут, когда ни один ход не идёт. Меняется только то, что
// отличается: прежние языковые серверы и браузер закрываются.
func (r *Runner) Reconfigure(s RunnerSettings)

// core
func runnerSettings(cfg *config.ProjectConfig) tools.RunnerSettings // её же берёт newToolsRunner
func (c *Core) runnerStale() bool
```

**Решения:**
- Путь тот же, что у настроек указателя кода: `publish` сравнивает `runnerSettings` прежней и новой настройки и ставит отметку; `flushIndexRuntime` под исключительным `runMu` передаёт её инструментам перед следующим запросом или ходом. Идущий ход дорабатывает на прежних.
- Простые значения лежат одной неизменяемой структурой в `atomic.Pointer`. `lspManager` и `browserClient` читаются через методы под своим `RWMutex`: состояние ядра спрашивают и без хода. Новый менеджер получает `SetContentProvider`.
- `workspace.trust` ставит ту же отметку: доверие и его отзыв доходят до языковых серверов сразу.
- Пределы, правила, хуки, память и хранение ход и так берёт из закреплённой настройки; для них ничего не делаем и проверяем это тестом.

**Шаги:**
- [ ] Тест на закреплённые настройки: пределы, правила, хуки, память (должен пройти сразу).
- [ ] Тесты замены, затем `runner_settings.go` и доступ к полям, затем ядро.

**Тесты:** `TestReconfigure_ChangesOnlyWhatDiffers` — при новом времени команды менеджер серверов тот же; `TestReconfigure_ClosesTheOldServers`; `TestReconfigure_WhileStatusIsRead` (`-race`); `TestRunnerSettings_ReachTheNextTurnNotTheRunningOne`; `TestRunnerSettings_AtStartEqualReconfigured` — оба пути дают одно; `TestWorkspaceTrust_ReachesTheLanguageServers`, в обе стороны; `TestSettingsPinnedPerTurn`.

**Готово, когда** `go test -race ./internal/tools ./internal/core` зелёный и ни одно поле настроек не читается мимо методов.

## Задача 7. Запись, создание, предложения

**Файлы:**
- Создать: `internal/projectdoc/new.go`, `store.go`, `adopt.go`, `proposals.go`, `resolve.go`, `template.go`
- Тест: `store_test.go`, `adopt_test.go`, `proposals_test.go`, `resolve_test.go`; `new_test.go`; прежние шаблоны — `old/template-1.md`, `old/template-2.md`, встроены в пакет. Это `docs/examples/ORCHESTRA.template.md` из коммитов `4a4899c8` и `35b5e509` (`git show <коммит>:docs/examples/ORCHESTRA.template.md`)

**Берёт:** задачи 1 и 2, `fsutil`.

**Даёт:** `ResolveCommands` и

```go
// New — метка, шесть заголовков, «Стек» и «Команды» из файлов сборки.
func New(root, lang string) Document

type Kind string // "none" | "template" | "handwritten" | "adopted" | "fallback"

type State struct {
	Kind     Kind
	File     string   // какой файл читает модель; "" — никакого
	Hash     string   // ORCHESTRA.md, если он есть, иначе File; "" — нет ни одного
	Replaces string   // документ пуст, читается этот файл; с первым текстом перестанет
	Doc      Document
	Shadowed []string // файлы инструкций с текстом, которых модель не видит
}

type Store struct{ /* корень */ }
func Open(root string) *Store
func (s *Store) Read() (State, error)

// Write — на что опирается запись. Replaces — файл, об отключении которого
// человеку сказали и он согласился; "" — не говорили.
type Write struct{ Hash, Replaces string }
func (s *Store) SetTopic(id TopicID, text string, w Write) (State, error)
func (s *Store) AddLine(id TopicID, line string, w Write) (State, error)

type AdoptRequest struct {
	From string // "" — пустой документ; иначе имя файла из State
	Lang string // "ru" | "en"
	Hash string // файла From, а для From == "" — ORCHESTRA.md
}
type AdoptPreview struct {
	Before, After string
	Shadows       []string // что перестанет читаться
	Moved         []string // заголовки, ставшие «остальным текстом»
}
func (s *Store) PreviewAdopt(r AdoptRequest) (AdoptPreview, error)
func (s *Store) Adopt(r AdoptRequest) (State, error)

type Proposal struct {
	ID, Line, Why, RunID, SessionID string
	Topic TopicID
	At    time.Time
}
type ProposeResult string // "recorded" | "already_open" | "declined_before" | "in_document" | "too_many"
func (s *Store) Propose(p Proposal) (Proposal, ProposeResult, error)
func (s *Store) Proposals() ([]Proposal, error)
func (s *Store) Accept(id, line string, w Write) (State, error) // line "" — как предложено
func (s *Store) Decline(id string) error

func Protects(root, rel string) bool

var ErrStale, ErrNotAdopted, ErrUnknownTopic, ErrBreaksTopics, ErrNoProposal error
type OverLimitError struct{ Topic TopicID; Tokens, Limit int }
type ReplacesError struct{ File string } // первый текст отключит этот файл, а согласия нет
```

**Решения:**
- `SetTopic` проверяет по порядку: тема известна; документ создан программой (`Marker`); хэш совпал; предел; после записи разбор даёт те же темы и то же содержимое остальных. Последнее одной проверкой закрывает строку `## …`, незакрытый блок кода и метку внутри текста. Чтение, проверки и запись идут под одним замком `.orchestra/ORCHESTRA.md.lock`.
- **Пустой созданный документ рядом с `CLAUDE.md`.** Модель читает `CLAUDE.md` (задача 8), поэтому `Kind` — `adopted`, `File` и `Replaces` — `CLAUDE.md`, `Shadowed` пуст. Первая запись текста без `Write.Replaces` с этим именем возвращает `ReplacesError` и ничего не пишет. После неё `File` — `ORCHESTRA.md`, а `CLAUDE.md` в `Shadowed`.
- `AddLine` добавляет один пункт списка; перевод строки внутри пункта становится пробелом. Нет места — `OverLimitError`, старое не вытесняется. Для «Решений» впереди ставится дата.
- `Read` определяет вид: метка — `adopted`; текст равен одному из прежних шаблонов с любой строкой языков — `template`; другой непустой `ORCHESTRA.md` — `handwritten`; иначе первый из `AGENTS.md`, `CLAUDE.md`, `.cursorrules` — `fallback`. Список и порядок имён сверяются тестом с `memory.FallbackNames`.
- **Создание:**
  - `none` — шесть заголовков, «Стек» и «Команды» из файлов сборки.
  - `template` — то же, вместо шаблона; строка языков не теряется: её заменяет найденный «Стек».
  - `handwritten` — известные темы остаются на месте, прочее байт в байт остаётся остальным текстом; добавляется метка и недостающие заголовки. Ничего не переписывается и не сокращается.
  - `fallback` — содержимое копируется в новый `ORCHESTRA.md` по тем же правилам, исходный файл не меняется. Он попадает в `Shadows`.
  - После добавления метки и заголовков действует та же проверка разбором, что у `SetTopic`: новые заголовки видны, прежний текст цел. Файл с незакрытым блоком кода не создаётся, ошибка называет строку, где блок начат.
  - Тема сверх предела не мешает созданию: файл целый, окно показывает превышение, сохранить её можно, только уложившись.
- Созданный документ — `ORCHESTRA.md` в корне. Символьная ссылка наружу — отказ.
- Предложения — `.orchestra/doc_proposals.json`: открытых не больше 10, отклонённых помним 500. Сравнение без учёта регистра, пробелов, даты впереди и точки в конце. Битый файл — ошибка с его именем, а не пустой список: иначе отклонённое вернулось бы.
- Предлагать можно в три темы: «Решения», «Правила кода», «Архитектура». «Команды» и «Стек» берутся из файлов сборки, «Что это» пишет человек. Строка не длиннее 200 знаков, `why` — 300.
- `Accept` сначала пишет документ, потом убирает предложение; переполненная тема оставляет предложение на месте.
- `Protects` истинно для `.orchestra/doc_proposals.json` всегда и для `ORCHESTRA.md` в корне, когда на диске документ с меткой. Регистр букв не важен.

**Тесты:**
- `TestSetTopic_RefusesASeventhTopic` — неизвестный идентификатор. **Приёмка: «седьмую тему не добавить через окно»**, вместе со следующим.
- `TestSetTopic_RefusesTextThatChangesOtherTopics` — `## Новая`, `# Новая`, незакрытый блок, метка.
- `TestSetTopic_RefusesOverTheLimit` — ровно предел проходит, на токен больше нет, файл не изменился. **Приёмка: «сверх предела не сохранить».**
- `TestSetTopic_RefusesAStaleHash`; `TestSetTopic_TwoAtOnceLoseNothing` (`-race`: один прошёл, второй получил `ErrStale`).
- `TestSetTopic_HandwrittenFileIsNotTouched`.
- `TestRead_KnowsTheOldTemplates` — обе версии, со строкой языков и без; шаблон с одной правкой человека уже `handwritten`.
- `TestAdopt_SaysWhatStopsBeingRead` — `CLAUDE.md` назван в `Shadows`, сам файл не изменился. **Приёмка: «чужой `CLAUDE.md` не отключается молча».**
- `TestSetTopic_FirstTextAsksBeforeAFileStopsBeingRead` — пустой документ и `CLAUDE.md`: без согласия `ReplacesError`, с согласием файл в `Shadowed`. То же для `AddLine` и `Accept`.
- `TestAdopt_UnclosedFenceIsRefused`; `TestNew_FillsStackAndCommands`; `TestNew_EmptyFolderHasSixEmptyTopics`.
- `TestAdopt_KeepsHandwrittenTextByteForByte`; `TestAdopt_PreviewWritesNothing`; `TestAdopt_StaleSourceIsRefused`.
- `TestPropose_DeclinedIsNotProposedAgain` — с другим регистром и точкой; `TestPropose_StopsAtTen`; `TestPropose_OnlyThreeTopics`.
- `TestAccept_FullTopicKeepsTheProposal`; `TestAccept_DatesADecision`.
- `TestProposals_BrokenFileIsAnError`.
- `TestResolveCommands_DocumentWinsPerKind`; `TestResolveCommands_NothingFound`; `TestResolveCommands_ReadsAnyKnownHeading` — без метки тоже.
- `TestProtects_OnlyTheProjectsOwnDocument` — вложенный `pkg/ORCHESTRA.md` и файл без метки свободны.
- `TestLockOrder_NoDeadlockBetweenDocumentAndProposals`.

**Готово, когда** этапы 5 и 6 могут взять `ResolveCommands`, а каждый отказ оставляет файлы нетронутыми.

## Задача 8. Своя доля в запросе, документ один раз

**Файлы:**
- Изменить: `internal/memory/inject.go`, `io.go`, `config.go`; `internal/agent/agent_prompt.go`, `agent_run.go`; `internal/tools/runner.go` (`discoverInstructions`)
- Создать: `internal/memory/projectdoc.go`, `internal/tools/project_doc_seen.go`
- Тест: `internal/memory/projectdoc_test.go`, `internal/agent/project_doc_once_test.go`, `internal/tools/discover_instructions_test.go`

**Берёт:** `Document.ForPrompt`.

**Даёт:**

```go
// memory
type ProjectDocOptions struct{ Lead bool }
func (s *Store) ProjectDoc(o ProjectDocOptions) (text, file string)
// Injected получает поле ProjectDoc string — отдельно от Block.

// tools
// ProjectDocGiven: агент из ctx получил документ проекта в начале запроса.
func (r *Runner) ProjectDocGiven(ctx context.Context)
```

**Решения:**
- Документ уходит из доли памяти: у него свои 1 500 токенов, от `inject_kb` они не зависят. Освободившаяся доля **не** раздаётся заметкам: постоянная часть не должна расти дважды. Личный файл человека и `ORCHESTRA.local.md` делят прежнюю долю личных правил (треть от 35 %), половина обещана каждому, если есть оба.
- Правило для всех режимов памяти, и для `lazy`.
- Ведущему агенту — «Что это» и «Команды», не больше 400 токенов; без известных тем — начало файла в том же пределе.
- `FindProjectInstructions` пропускает документ с меткой, если он пуст: читается следующий файл цепочки.
- Повтор: корневой документ отдаётся и с первым чтением файла. В `beginTurn`, до `InstructionsForQuery`, агент, чей запрос несёт документ, вызывает `ProjectDocGiven`; корень помечается в `seenInstructionDirs`. Условие то же, что у вставки памяти, одной функцией на оба места. Агент без памяти метку не ставит и получает документ с первым чтением — тем же `ForPrompt`.
- Документ пуст или не найден — метка не ставится.
- Правила вложенных папок работают как раньше.
- В расходе контекста часть `project_doc` считает документ, личные правила и правила папок, как сейчас.

**Тесты:**
- `TestProjectDoc_HasItsOwnShare` — `inject_kb` 1 и 32 дают один текст документа.
- `TestProjectDoc_StartOfEveryTopicReachesThePrompt` — собранный системный запрос, русский и английский. **Приёмка: «начало каждой темы доходит до модели».**
- `TestProjectDoc_ReachesEachAgentOnce` — уникальная строка документа во всём запросе после двух чтений и `@`-ссылки встречается один раз: главный агент, исполнитель без памяти, вложенный агент. **Приёмка: «документ не уходит в запрос дважды».**
- `TestProjectDoc_NextRunGetsItAgain`.
- `TestProjectDoc_LeadGetsAboutAndCommands`.
- `TestFindProjectInstructions_AnEmptyDocumentShadowsNothing`.
- `TestInject_NotesDoNotTakeTheFreedShare`; `TestInject_UserRulesAndLocalFileShareTheirPart`.
- `TestConstantPart_WithAFullDocument` — рост запроса от полного документа не больше 4 700 знаков.
- Прежние тесты `discover_instructions_test.go` и `instructions_cut_test.go` правятся только там, где изменилось само правило; каждая правка объяснена в сообщении коммита.

**Готово, когда** ни в одном режиме документ не повторяется и ни один агент его не потерял.

## Задача 9. `orchestra init` с новым документом

**Файлы:**
- Изменить: `internal/cli/init_orchestra_md.go`, `docs/examples/ORCHESTRA.template.md` и файл, который его встраивает
- Тест: `internal/cli/init_orchestra_md_test.go`, `docs/examples` — тест рядом со встраиванием

**Берёт:** `projectdoc.New`, `projectdoc.Parse`.

**Решения:**
- Новый проект без файлов инструкций получает новый документ; язык заголовков в командной строке английский. При наличии любого файла инструкций `init` ничего не создаёт и не заменяет — как сейчас. Про прежний шаблон он печатает одну строку: заменить можно во вкладке «Документ».
- Прежний шаблон перестаёт быть заготовкой. Его строки — советы по инструментам — сверяются по одной с системными запросами в `internal/prompt`. Чего там нет и что верно, исполнитель перечисляет в сообщении коммита; сами запросы эта задача не меняет, чтобы постоянная часть не выросла незаметно.
- `docs/examples/ORCHESTRA.template.md` становится примером заполненного документа из шести тем; тест сверяет его с пределами.
- Запись через `fsutil.AtomicWriteFile`.

**Тесты:** `TestEnsureOrchestraMD_CreatesTheSixTopics`; `TestEnsureOrchestraMD_LeavesTheOldTemplate`; `TestExampleDocument_FitsItsLimits`; прежние `TestEnsureOrchestraMD_DoesNotOverwriteExisting`, `…SkipsWhenAgentsMDAlreadyHasContent`, `…DryRunDoesNotWrite`, `…DanglingLink`, `…LinkOutOfTheProject` остаются.

**Готово, когда** свежий проект сразу имеет команды, а существующий не изменился ни на байт.

## Задача 10. Правило из урока идёт в «Правила кода»

**Файлы:**
- Изменить: `internal/core/lesson_rule.go`
- Тест: `internal/core/lesson_rule_test.go`, `lesson_rule_links_test.go`

**Берёт:** `Store.Read`, `Store.AddLine`.

**Решения:** в документе с меткой правило добавляется пунктом в «Правила кода»; полная тема — понятная ошибка. В прочих файлах строка добавляется в конец, как сейчас, но под замком и целой записью. Счётчик повторов сбрасывается после удачной записи или отказа человека, а не до неё. Протокол не меняется.

**Тесты:** `TestLessonRule_GoesToTheRulesTopic`; `TestLessonRule_FullTopicKeepsTheSignal`; `TestLessonRule_FailedWriteKeepsTheSignal`; `TestLessonRule_HandwrittenFileGetsALine`; прежние тесты файла зелёные.

**Готово, когда** неудачная запись не теряет предложенное правило.

---

# Волна 2

Нужны контракт v30 и, для задач 11 и 13, защита путей этапа 2.

## Задача 11. Методы документа

**Файлы:**
- Создать: `internal/core/project_doc.go`
- Изменить: `internal/core/rpc_methods.go`, место регистрации защищённых путей (этап 2), `docs/PROTOCOL.md`
- Тест: `internal/core/project_doc_test.go`, `internal/agent/project_doc_guard_test.go`

**Берёт:** `projectdoc.Store`, `Protects`; типы из `protocol/wire/projectdoc.go`.

**Даёт:** `project.doc_get`, `project.doc_set`, `project.doc_adopt`, `project.doc_respond`.

**Решения:**
- `doc_get` ничего не пишет. `sent_tokens` — сколько уйдёт в запрос главного агента, той же `ForPrompt`.
- Ошибки пакета становятся ошибками протокола: `ErrStale` — `StaleContent`, превышение — `InvalidParams` с `{topic, tokens, limit}`, неизвестная тема и чужой заголовок — `InvalidParams`, не найдено — `NotFound`; `ReplacesError` — `InvalidParams` с `{replaces}`: окно спрашивает и повторяет с этим именем.
- `doc_adopt` с `preview: true` только показывает. Запись требует того же `hash`, что был в просмотре.
- `doc_respond` на полную тему отвечает `applied: false, full: true`; предложение остаётся.
- Правка документа не ждёт хода и не прерывает его: идущий ход дорабатывает с прежним текстом, следующий берёт новый.
- `projectdoc.Protects` подключается к общей проверке путей. Отказ для `ORCHESTRA.md` говорит, что делать: предложить строку через `doc_propose`.

**Тесты:** `TestRPC_DocSet_RefusesASeventhTopic`, `…RefusesOverTheLimit`, `…StaleHash`; `TestRPC_DocAdopt_PreviewThenWrite`; `TestRPC_DocRespond_FullTopic`; `TestRPC_DocGet_WritesNothing`; `TestProjectDoc_ModelCannotWriteIt` — `write`, `edit`, `fs.delete`, `fs.rename`, итоговая правка, команда в копии: файл прежний, отказ назван; `TestProjectDoc_HandwrittenFileStaysEditable`.

**Готово, когда** человек меняет темы через ядро, а модель не меняет их никаким путём.

## Задача 12. «Заполнить»

**Файлы:**
- Создать: `internal/core/project_doc_fill.go`, `internal/projectdoc/draft.go`, `internal/prompt/files/doc_fill.txt` (расширение — как у соседних)
- Изменить: `internal/app/app.go` (`DocFillOptions(s *Settings) agent.Options`), `internal/core/rpc_methods.go`, `docs/PROTOCOL.md`
- Тест: `internal/projectdoc/draft_test.go`, `internal/core/project_doc_fill_test.go`

**Даёт:** `project.doc_fill`; `func ParseDraft(text string, want []TopicID) map[TopicID]Draft`, где `Draft{Text string; Cut bool}`.

**Решения:**
- Только пустые темы созданного документа. «Стек» и «Команды» — из файлов сборки, `source: "manifest"`; если пусты только они, модель не вызывается вовсе. Остальные четыре пишет модель.
- «Решения» модель заполняет только тем, что записано в проекте; ничего нет — тема остаётся пустой. Выдуманное решение хуже пустого места.
- Запуск как у `skill.invoke`: `enterTurn`, `pinned`, свой ход в режиме просмотра, учёт расхода с меткой `doc_fill`, `app.RunChild`. Инструменты роли `explore`, без команд, веба, браузера, MCP и подзадач; не больше 16 шагов.
- Ответ модели — текст с заголовками тем; `ParseDraft` берёт только запрошенные, лишние отбрасывает, длинное укорачивает по целым строкам и ставит `cut`.
- **В файл не пишется ничего.** Черновики живут в окне до «Записать»; закрытое окно их теряет, и это сказано в подсказке.
- Одно заполнение на проект: второе получает отказ. Отмена — `$/cancelRequest`. Ошибка модели не отнимает «Стек» и «Команды»: они приходят с `note`.

**Тесты:** `TestDocFill_WritesNothing` — хэш документа и дерево прежние; `TestDocFill_ManifestTopicsNeedNoModel` — поддельный клиент не вызван; `TestDocFill_LeavesFilledTopicsAlone`; `TestDocFill_ReadOnlyTools`; `TestDocFill_ModelFailureStillGivesTheManifestTopics`; `TestDocFill_CancelEndsIt`; `TestDocFill_SecondIsRefused`; `TestParseDraft_DropsUnknownTopicsAndCutsAtALine`.

**Готово, когда** после любого исхода документ на диске прежний.

## Задача 13. Инструмент `doc_propose`

**Файлы:**
- Создать: `internal/agent/doc_propose.go`, `internal/tools/registry_doc.go`
- Изменить: `internal/toolspec/toolspec.go`, `internal/tools/registry.go`, `internal/tools/prompt_budget_test.go`, `internal/agent/inprocess_dispatch.go`, `agent_prompt.go`, `options.go`, `internal/core/agent_launch.go`, `docs/tools-status.md`
- Тест: `internal/agent/doc_propose_test.go`

**Даёт:** инструмент `doc_propose{topic, line, why}`; `topic` — перечисление `decisions`, `rules`, `architecture`.

```go
type DocProposer interface {
	ProposeDocLine(ctx context.Context, topic projectdoc.TopicID, line, why string) (projectdoc.ProposeResult, error)
}
// agent.Options.DocProposer; nil — инструмента нет.
```

**Решения:**
- Строка таблицы: `Offer: Runtime, Lead: true, InProcess: true, Risk: RiskNone`. Согласия не требует: инструмент создаёт только предложение.
- Предлагается, когда документ создан программой, агент верхнего уровня и его режим не только для чтения. Подзадачи его не видят: решает тот, кто говорит с человеком.
- Схема вместе с описанием — не больше 700 байт; ограничение в тесте постоянной части. В описании одно правило: предлагать после принятого человеком решения, одной строкой, не пересказывать код.
- Ответы инструмента: записано; уже ждёт; уже есть в документе; раньше отклонено — не предлагай снова; ждут десять, пусть человек разберёт.
- Записанное предложение посылает событие `doc_proposal`. Не больше двух предложений за ход.

**Тесты:** `TestDocPropose_RefusesASeventhTopic` — в схеме и при вызове в обход схемы. **Приёмка: «седьмую тему не добавить через инструмент».** `TestDocPropose_NeverWritesTheDocument`; `TestDocPropose_DeclinedStaysDeclined`; `TestDocPropose_OfferedOnlyWithAnAdoptedDocument`; `TestDocPropose_ChildrenDoNotGetIt`; `TestDocPropose_TwoPerTurn`; `TestDocPropose_SchemaFitsItsBudget`; проверка полноты `TestEveryRegisteredToolIsReachable` зелёная.

**Готово, когда** без документа постоянная часть запроса не выросла ни на байт.

## Задача 14. Методы настроек

**Файлы:**
- Создать: `internal/core/runtime_settings.go`
- Изменить: `internal/core/rpc_methods.go`, `docs/PROTOCOL.md`
- Тест: `internal/core/runtime_settings_test.go`

**Берёт:** `editConfig`, `saveOrDrop`; `CheckRule`, `CheckHook`, `CheckLSPServer`, `MayChange` (5); отметку `runnerStale` (6).

**Даёт:** `runtime.get_settings`, `runtime.configure_settings`.

| Блок | Поля | Пределы и правила |
|---|---|---|
| `permissions` | `rules[]{tool, pattern, action}`, `user_rules[]` только для чтения | список целиком; `allow` — в доверенном проекте |
| `limits` | `max_steps`, `turn_max_tasks`, `turn_max_wall_s`, `compact_threshold_pct` | 0 — по умолчанию; шаги 1–1000; задачи до 1000; время до 86 400; порог 30–95, −1 выключает |
| `exec` | `timeout_s`, `shadow` | 1–3600; — |
| `memory` | `session_enabled`, `auto_summary_memory`, `global_enabled` | — |
| `hooks` | `enabled`, шесть списков `{match, command[], timeout_ms}` | всё в доверенном |
| `lsp` | `enabled`, `auto_install`, `servers[]` | `servers` — в доверенном |
| `web` | `search_provider`, `search_key`, `search_key_clear` (только запись), `fetch_timeout_s`, `browser_headless`, `browser_timeout_ms`, `browser_allow_eval` | поставщик из известных; `allow_eval` — в доверенном |
| `retention` | `sessions`, `patches` | −1 — всё; 1 и больше; 0 отклоняется |

**Решения:**
- Каждый блок проверяется до первого изменения: либо принято всё присланное, либо ничего.
- `revision` — хэш блока на момент чтения. Не совпал — `StaleContent`: два окна не затирают списки друг друга.
- Правила из личного файла человека показываются отдельно и не сохраняются в проект.
- Недоверенный проект: чтение отдаёт то, что в файле (`ReadProjectBlocks`), с `ignored: true`; изменение отвечает отказом с кодом причины, чтобы окно показало кнопку доверия.
- `pending: true`, пока инструменты не получили новое.
- Пустой `search_key` ключ не меняет, `search_key_clear` удаляет; вместе — ошибка. Ключ сохраняется и до доверия.
- Сервер, у которого в файле есть `env` или `init_options`, сохраняет их: они ищутся по языку.

**Тесты:** `TestSettings_AllOrNothing`; `TestSettings_StaleRevisionIsRefused`; `TestSettings_GatedBlocksNeedTrust` — по строке на блок, файл прежний; `TestSettings_UserRulesStayWithTheUser`; `TestSettings_SearchKeyIsNeverReturned`; `TestSettings_SearchKeySavedBeforeTrust`; `TestSettings_ShowsIgnoredBlocks`; `TestSettings_ServerKeepsItsEnv`; `TestSettings_ZeroRetentionIsRefused`; `TestSettings_LimitReachesTheNextTurn`; `TestSettings_PendingUntilTheTurnEnds`; `TestSettings_RoundTripKeepsTheRestOfTheFile`.

**Готово, когда** страницы задач 18–20 обходятся этими методами и методами задачи 15.

## Задача 15. Методы памяти, языковых серверов и расхода

**Файлы:**
- Создать: `internal/core/memory_rpc.go`, `lsp_rpc.go`, `usage_rpc.go`
- Изменить: `internal/core/rpc_methods.go`, `docs/PROTOCOL.md`
- Тест: рядом, по файлу на каждый

**Берёт:** задачи 3 и 4; `provision.InspectConfigured`, `provision.CanEnsure`, `provision.Ensure`, `provision.MergeServersForWorkspace`.

**Решения:**
- `memory.add` идёт через `AppendEntry`: те же очистка, повторы и предел. Источник записи — «человек».
- `lsp.status`: язык, расширения, откуда сервер, состояние `off`, `missing`, `ready`, `running`, можно ли поставить, текст ошибки. Ничего не ставит и не запускает.
- `lsp.ensure` принимает только идентификатор из встроенного списка, отменяется через `$/cancelRequest`; второй вызов того же сервера ждёт первого. `ORCHESTRA_LSP_AUTO_INSTALL=false` запрещает и его.
- `usage.summary`: 1–90 дней; рядом — сколько хранится чатов и выгрузок.
- `storage.prune_patches` удаляет только свои выгрузки; папку берёт из настройки через `cfg.PatchExportDir`, наружу проекта не выходит.

**Тесты:** `TestRPC_MemoryForget`; `TestRPC_MemoryAdd_GoesThroughTheStore`; `TestRPC_LSPStatus_StartsNothing`; `TestRPC_LSPEnsure_OnlyFromTheBuiltInList`; `TestRPC_UsageSummary`; `TestRPC_PrunePatches_KeepsForeignFiles`; `TestRPCHandler_ServesExactlyTheWireMethods` зелёный.

**Готово, когда** ни один метод чтения не меняет файлов и не запускает программ.

---

# Волна 3

Каждая задача проходит «приёмку вида» первого этапа. Все строки из файлов и от модели ставятся как текст, не как разметка.

## Задача 16. Вкладка «Документ»: темы и правка

**Файлы:**
- Создать: `ui/web/src/84-project-doc.js` (`createProjectDoc`), `ui/web/src/84-project-doc-parts.js`, `ui/web/css/doc.css`
- Изменить: `ui/web/src/44-panel.js` (`PANEL_ORDER`: `doc` после `map`), `ui/web/scripts/bundle-web.mjs`, `ui/web/index.src.html`, `ui/vscode/media/i18n.js`, `icons.js`
- Тест: `ui/web/scripts/tests/project-doc.test.mjs`

**Берёт:** `project.doc_get`, `project.doc_set`; `panel.register`, `UI`, `reconcileByKey`.

**Что видно:**
- Строка: имя файла, «Скопировать», «Открыть файл», «Настроить» (страница «Память»).
- Мера «≈N из 1 500 токенов уходит с каждым запросом». Число — `sent_tokens`.
- Шесть тем: название, счётчик `N / предел`, карандаш. Правка — поле на месте; счёт идёт по мере набора, за пределом «Записать» выключено и словом сказано, на сколько больше. Escape закрывает правку; с изменённым текстом сначала спрашивает.
- «Команды» — таблица из пяти строк: из документа, из файлов сборки («найдено в `package.json`») или «не задано». Строка без обратных кавычек помечена «это не команда».
- Остальной текст файла — свёрнут, только для чтения, со словами, сколько его доходит до модели.
- Документ пуст, а рядом `CLAUDE.md`: «Сейчас модель читает `CLAUDE.md`». Первое «Записать» спрашивает: «Модель перестанет читать `CLAUDE.md`. Записать?»
- Неживые пути: «Устарело: …». Файлы, которых модель не видит: «`CLAUDE.md` не читается: есть `ORCHESTRA.md`».
- «Из кода»: тип архитектуры из последнего `project.check {last: true}`. Нет проверки — раздела нет. Рядом: «не уходит в запрос».
- Документ написан руками или это `CLAUDE.md`: текст показан, правки тем нет, есть «Создать документ» (задача 17).

**Решения:** документ читается при открытии вкладки, после хода и после записи. Счёт токенов в окне сверяется с ядром общим примером. Старое ядро без метода — вкладки нет. Проект сменился во время набора: черновик остаётся у своего проекта, ответ чужого проекта отбрасывается.

**Тесты:** `doc: six topics and no way to add a seventh`; `doc: save is off over the limit and says by how much`; `doc: the counter agrees with the core` — общий пример; `doc: a stale save keeps what was typed`; `doc: escape asks when something was typed`; `doc: a line without backticks is not a command`; `doc: a shadowed CLAUDE.md is named`; `doc: the first text asks before CLAUDE.md stops being read`; `doc: text from the file is never markup`; `doc: an answer for another project is dropped`; `doc: no tab on an old core`.

**Готово, когда** темы правятся с клавиатуры и вид принят.

## Задача 17. Создать, заполнить, предложения

**Файлы:**
- Изменить: файлы задачи 16; `ui/web/src/20-adapter-events.js` (событие `doc_proposal`)
- Тест: `ui/web/scripts/tests/project-doc-fill.test.mjs`

**Берёт:** `project.doc_adopt`, `project.doc_fill`, `project.doc_respond`, событие `doc_proposal`.

**Что видно:**
- **Создать.** Нет документа — «Создать документ». `AGENTS.md`, `CLAUDE.md` — «Сделать документ из него». Прежний шаблон — «Заменить шаблон». Всегда просмотр «было / станет» через `DiffView` (`ui/web/src/77-diff-view.js`) и строка «Модель перестанет читать `CLAUDE.md`». Записывает только кнопка в просмотре.
- **Заполнить.** «Пустые темы может заполнить модель, вы проверите». Пока идёт — «Модель читает проект» и «Остановить». Черновик стоит в своей теме: «Предложила модель» или «Из файлов сборки», действия «Записать», «Изменить», «Не нужно». «Записать всё» нет: каждую тему человек видит.
- **Предложения.** Карточка вверху: тема, строка, причина, «Записать», «Изменить», «Не нужно». На вкладке число ожидающих. Тема полна — открывается её правка со словами «сначала уберите старое», предложение остаётся.

**Тесты:** `adopt: nothing is written before the preview is confirmed`; `adopt: says CLAUDE.md stops being read`; `fill: a draft is not saved until it is`; `fill: stop leaves the page as it was`; `fill: a draft over the limit cannot be saved as it is`; `proposal: declined goes and does not come back`; `proposal: a full topic opens the topic and keeps the card`; `proposal: arrives while the tab is closed and shows on its badge`.

**Готово, когда** нет пути, которым текст модели попадает в файл без нажатия человека.

## Задача 18. Страницы «Правила доступа», «Пределы», «Память»

**Файлы:**
- Создать: `ui/web/src/settings/pages-rules.js`, `pages-limits.js`, `pages-memory.js`
- Изменить: `ui/web/src/settings/list.js`, `controls.js` (только `stGated(host, reason)`), `ui/web/src/50-settings.js` (`SETTINGS_READS`), `ui/vscode/src/shared/settingsHost.js`, `coreSettings.js`, `ui/vscode/media/i18n.js`
- Тест: `ui/web/scripts/tests/settings-project-pages.test.mjs`, тесты `settingsHost` рядом с прежними

**Берёт:** `runtime.get_settings`, `runtime.configure_settings`, `memory.*`; `stSetting`, `stKeyed`, `stDrafts`, `stConfirm`.

**Что видно:**
- **Правила доступа:** список «инструмент, образец, Можно / Спросить / Нельзя»; добавить, удалить, поднять, опустить. Пояснение: запрет сильнее разрешения, из разрешений действует первое подходящее. Личные правила — ниже, только для чтения. Ещё копия для команд и время команды. Рядом ссылка на страницу «Доступ» с уровнем для новых чатов.
- **Пределы:** шаги за ход, помощники за ход, время хода, когда сжимать разговор. У каждого поля «по умолчанию N» и возврат к нему.
- **Память:** память чата, запись итогов, общая для всех проектов; список записей проекта и общих с «Забыть» (с подтверждением) и «Добавить». Ссылка на вкладку «Документ».
- Сохранено, а ход идёт: «Подействует после этого хода».

**Решения:** `stGated` — одна плашка с причиной и кнопкой доверия для всех страниц этапа. Отказ из-за чужой правки перечитывает блок и оставляет набранное. Страницы работают и в панели VS Code: методы идут через `settingsHost`. Категория всех трёх — «Проект».

**Тесты:** `rules: allow is refused before trust and says why`; `rules: order is kept and moved by keyboard`; `rules: the person's own rules cannot be edited here`; `limits: empty means the default`; `limits: a bad number is not sent`; `memory: forget asks and removes one row`; `settings: a stale list keeps the draft`; `settings: pending is said while a turn runs`; `settings: pages are absent on an old core`.

**Готово, когда** каждая настройка после сохранения действует в следующем ходе.

## Задача 19. Страницы «Хуки», «Языковые серверы», «Веб»

**Файлы:**
- Создать: `ui/web/src/settings/pages-hooks.js`, `pages-lsp.js`, `pages-web.js`
- Изменить: как в задаче 18
- Тест: `ui/web/scripts/tests/settings-programs.test.mjs`

**Что видно:**
- **Хуки:** общий выключатель; шесть событий, у каждого — на что, команда по частям, время. Команда показана так, как запустится. До доверия — плашка, строки видны, правки нет.
- **Языковые серверы:** язык, состояние словом («работает», «запустится, когда понадобится», «выключен», «не установлен»), «Установить»; ставить самому: спрашивать, да, нет; свой сервер.
- **Веб:** поиск (нет, Brave, Tavily), ключ («сохранён», значение не показывается), время загрузки страницы; браузер агента: без окна, время, выполнение сценариев. Пояснение: это браузер агента, встроенный настраивается на странице «Браузер».

**Тесты:** `hooks: nothing can be changed before trust`; `hooks: a command is kept as its parts`; `lsp: install is offered only for a known server`; `lsp: a failed install says why and can be tried again`; `web: the key is never in the page`; `web: an empty key field keeps the key`; `web: scripts in the browser need trust`.

**Готово, когда** в недоверенном проекте ни одна из трёх страниц не добавляет запускаемую программу.

## Задача 20. Страница «Хранение и расход»

**Файлы:**
- Создать: `ui/web/src/settings/pages-usage.js`
- Изменить: как в задаче 18
- Тест: `ui/web/scripts/tests/settings-usage.test.mjs`

**Что видно:** расход за 7 или 30 дней по моделям: токены и сумма; нет цены — «цена неизвестна». Сколько хранить чатов и выгрузок, «хранить всё» отдельным выбором; сколько хранится сейчас. «Удалить старые выгрузки» с числом файлов в подтверждении. Уменьшение предела чатов предупреждает, что лишние удалятся при следующем открытии чата.

**Тесты:** `usage: an unknown price is not zero`; `usage: nothing yet is said in words`; `retention: keep everything is a choice, not a number`; `retention: a smaller number warns first`; `patches: removing asks and shows how many went`.

**Готово, когда** числа страницы равны ответу ядра и нет ни одного придуманного.

## Задача 21. Описания и сверка

**Файлы:** `docs/memory.md`, `docs/hooks.md`, `docs/security.md`, `docs/tools-status.md`, `docs/clients-coverage.md`, `docs/PROTOCOL.md`, `docs/CHANGELOG.md`, `CLAUDE.md` (абзац о пакете `projectdoc` и о передаче настроек инструментам).

**Шаги:**
- [ ] Описать документ: темы, пределы, метка, что доходит до модели, три пути создания.
- [ ] Прогнать все проверки первого этапа и `go test -race ./internal/projectdoc ./internal/memory ./internal/tools ./internal/core ./internal/agent`.
- [ ] Пройти руками: пустая папка; проект с одним `CLAUDE.md`; прежний шаблон; недоверенный проект; правка файла в редакторе при открытой вкладке.
- [ ] Проверить, что в описаниях нет местных путей и имён.

**Готово, когда** таблица ниже подтверждена прогоном, а не чтением.

---

## Сверка с приёмкой этапа

| Приёмка | Тест | Задача |
|---|---|---|
| Седьмую тему не добавить через окно | `TestSetTopic_RefusesASeventhTopic`, `TestSetTopic_RefusesTextThatChangesOtherTopics`, `TestRPC_DocSet_RefusesASeventhTopic`, `doc: six topics and no way to add a seventh` | 7, 11, 16 |
| Седьмую тему не добавить через инструмент | `TestDocPropose_RefusesASeventhTopic`, `TestProjectDoc_ModelCannotWriteIt` | 13, 11 |
| Сверх предела не сохранить | `TestSetTopic_RefusesOverTheLimit`, `TestRPC_DocSet_RefusesOverTheLimit`, `doc: save is off over the limit and says by how much` | 7, 11, 16 |
| Начало каждой темы доходит до модели | `TestForPrompt_StartOfEveryTopicIsThere`, `TestProjectDoc_StartOfEveryTopicReachesThePrompt` | 1, 8 |
| Чужой `CLAUDE.md` не отключается молча | `TestAdopt_SaysWhatStopsBeingRead`, `TestFindProjectInstructions_AnEmptyDocumentShadowsNothing`, `TestSetTopic_FirstTextAsksBeforeAFileStopsBeingRead`, `doc: the first text asks before CLAUDE.md stops being read`, `adopt: says CLAUDE.md stops being read`, `doc: a shadowed CLAUDE.md is named` | 7, 8, 16, 17 |
| Документ не уходит в запрос дважды | `TestProjectDoc_ReachesEachAgentOnce` | 8 |

| Итог этапа | Где |
|---|---|
| 1 500 токенов по-русски и по-английски | 1, 8 |
| Проверка путей | 1, 16 |
| Модель предлагает, человек записывает | 12, 17 |
| «Стек» и «Команды» без модели | 2, 12 |
| Отклонённую строку не предлагать | 7, 13 |
| Прежний шаблон — после согласия; написанное руками остаётся | 7, 9, 17 |
| Страницы настроек | 14, 15, 18–20 |
| Запуск программ — только в доверенном проекте | 5, 14, 15, 19 |

## Решено без владельца

| Решение | Почему | Сколько стоит изменить |
|---|---|---|
| Созданный документ отмечен строкой `<!-- orchestra:project-doc v1 -->` | Иначе пределы и защита накрыли бы чужой `ORCHESTRA.md` | Дорого после выпуска: метка окажется в файлах людей |
| Заголовки признаются на русском и английском. Из окна — язык окна, из `init` — английский | Один файл читают люди с разным языком окна | Дёшево: таблица тем |
| Модель предлагает строки только в «Решения», «Правила кода» и «Архитектуру» | Команду потом запускают; её не должна подсказывать модель | Дёшево: одно перечисление, новая версия инструментов |
| Команда — только текст в обратных кавычках | Обычную фразу нельзя запускать | Средне: правило обещано этапам 5 и 6 |
| Файлы сборки ищутся только в корне | В больших деревьях догадки о папках ошибаются | Дёшево: только `DetectCommands` |
| Черновики «Заполнить» не хранятся | Не заводить третье место для текста документа | Средне: файл рядом с предложениями |
| Нет «Записать всё» | Человек должен увидеть каждую тему | Дёшево |
| Освободившаяся доля памяти не отдаётся заметкам | Постоянная часть запроса и так растёт на документ | Дёшево: одна строка расчёта |
| Ведущий агент получает только «Что это» и «Команды» | Его запрос держат коротким, остальное он прочтёт сам | Дёшево |
| Правила доступа — отдельная страница, не часть «Доступа» | Уровень новых чатов — выбор окна, правила — файл проекта | Дёшево |
| «Установить» языковой сервер доверия не требует; свой сервер в настройках — требует | Ставятся только серверы из встроенного списка, и сама программа делает это по умолчанию. Опасно то, что назвал проект | Дёшево: одна проверка |
| Настройки инструментов применяются между ходами, без перезапуска | Иначе половина страниц заканчивалась бы словом «перезапустите» | Средне |
