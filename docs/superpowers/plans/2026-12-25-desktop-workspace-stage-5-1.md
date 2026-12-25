# Рабочее место, этап 5, части 1 и 2: «Правки и ход», «Работает ли» и новый счёт

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** до принятия правок видно, что они могут задеть и собирается ли с ними проект; после хода — стало лучше или хуже и по чьей вине; вкладка «Состояние» отвечает тремя числами и раскрывается до 53 подкатегорий, из которых «Работает ли» впервые проверяется на деле.

**Устройство:** три основания, которых ждут другие. `internal/verify` запускает проверку без помощников. Граф с ещё не принятыми правками знает пакеты, импорты и удалённые файлы. `internal/projectcheck/rules` держит перечень подкатегорий, реестр проверок и счёт; каждая проверка — свой файл в `internal/projectcheck/checks`, который регистрирует себя сам. Над ними — расчёт в `internal/projectcheck`, связь с ходом в `internal/core` и новые файлы интерфейса.

**Средства:** Go, `go/ast` из стандартной библиотеки, уже подключённый tree-sitter, SQLite графа, JavaScript без фреймворка. Новых зависимостей нет.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`; категории и счёт — `docs/superpowers/specs/2026-12-24-project-quality-design.md`. Общие требования первого этапа действуют и здесь.

## Очерёдность

Волна 1 начинается сегодня: ей не нужны другие этапы, протокол и интерфейс. Волна 1б — то же самое, но после задач 7 и 8 (перечень и реестр). Волны 2 и 3 связывают готовое.

| Задача | Нужно сначала | Общие файлы, которые трогает | Волна |
|---|---|---|---|
| 1. `internal/verify` | — | `internal/tasks/worker_verify.go`, `acceptance_checks.go`, `workorder_validate.go` | 1 |
| 2. Команды проекта `internal/verify/commands` | — | нет, новый пакет | 1 |
| 3. Разбор вывода `internal/verify/parse` | — | нет, новый пакет | 1 |
| 4. Граф с правками | — | `internal/ckg/overlay.go`, `importlinks.go`; `internal/tools/nav_delegate.go` | 1 |
| 5. «Что может задеть»: обход | — | нет, новый файл `internal/ckg/impact.go` | 1 |
| 6. Сигнал об изменении файлов | — | `internal/ckg/watch.go`, `internal/tools/runner.go` | 1 |
| 7. Находка, сравнение, разница | — | `internal/arch/arch.go`, `baseline.go` | 1 |
| 8. Перечень, реестр, прогон | 7 | нет, новые пакеты | 1 |
| 9. Счёт | 8 | нет, новый файл | 1б |
| 10. Что ход изменил | — | `internal/tools/fs/overlay.go`, `layer.go`, `carried.go`, `removed.go`, `fs_extra.go`, `write.go`, `edit.go`, `apply.go`; `internal/tools/turn.go`, `exec_delegate.go`, `git_delegate.go` | 1 |
| 11. Отключённые и пустые тесты | 8 | нет | 1б |
| 12. Вызовы того, чего нет | 8 | нет | 1б |
| 13. Секреты в файлах | 8 | нет | 1б |
| 14. Слабая защита данных | 8 | нет | 1б |
| 15. Опасный путь | 8 | нет | 1б |
| 16. Проглоченные ошибки | 8 | нет | 1б |
| 17. Без предела времени, незакрытое | 8 | нет | 1б |
| 18. Контракты: имена с двух сторон | 8 | нет | 1б |
| 19. Контракты: поля | 8 | нет | 1б |
| 20. Новый отчёт | 4, 7, 8, 9 | `internal/projectcheck/{check,score,store,text,brief}.go` | 2 |
| 21. Итоги запусков в оценке | 2, 3, 20 | `internal/projectcheck/check.go`, `rules/project.go`, `checks/fixtures_test.go` | 2 |
| 22. Разница хода и история | 4, 7, 10, 11, 20 | `internal/retention` | 2 |
| 23. Договор | таблица ниже | `protocol/*`, `docs/PROTOCOL.md` — делает ведущий для всех этапов | 2 |
| 24. Ядро: влияние правок и сигнал | 5, 6, 23 | `internal/core/rpc_methods.go`, `rpc_handler.go` | 2 |
| 25. Ядро: запуск проверок и стадия «Проверка» | 1, 2, 3, 21, 23 | `internal/core/rpc_methods.go`, `internal/tools/shadow.go` | 2 |
| 26. Ядро: итог хода | 22, 23 | `internal/core/session_turn.go` | 2 |
| 27. Вкладка «Состояние» | 20, 23 | `69-graph-check.js` и общие файлы интерфейса | 3 |
| 28. Влияние на карте | 24 | `63-stages.js`, `70-graph.js` | 3 |
| 29. Стадия «Проверка» в окне | 25, 27 | `63-stages.js`, `63-stage-parts.js` | 3 |
| 30. Итог хода и живая карта | 24, 26 | `20-adapter-events.js`, `70-graph.js` | 3 |
| 31. Калибровка и завершение | всё | документы | 3 |

**Кто с кем одновременно.** Задачи 1, 2, 3, 4, 5, 6, 7 и 10 не имеют общих файлов: до восьми исполнителей сразу. Задачи 4, 5 и 6 лежат в одном пакете, но в разных файлах; тестовые помощники берут из `internal/ckg/helpers_test.go`, новые кладут в свой файл. После 8 так же идут 9 и 11–19: каждая создаёт только свои файлы. В волне 2 параллельны 21 и 22 (после 20) и 24, 25, 26 — у них общие только таблица методов и `SetNotifier` в `rpc_handler.go` (24 и 26: по одной строке). Задачи интерфейса 27–30 идут по одной: они переписывают `ui/web/static/`.

Файлы `internal/core/session_turn.go`, `internal/core/agent_launch.go` и `internal/tasks/tasks.go` сейчас меняет идущее слияние. Волна 1 их не касается; задача 26 начинается от слитой ветки.

## Новые ограничения этапа

- **Проверка сама ничего не запускает.** `project.check`, инструмент `project_check` и итог хода читают файлы и граф. Команды проекта запускает только `project.verify`, после того как человек увидел их дословно.
- **Упавшая проверка не портит ход.** Ошибка, паника, истёкшее время проверки становятся её состоянием. Ход, ответ и правки от этого не меняются.
- **Граф — одно соединение.** Под удержанным наложением не вызываются `UpdateGraph` и чтение с простым контекстом: будет взаимная блокировка. Порядок всегда такой: обновить, взять наложение, собрать факты, отпустить, считать.
- **«Не нашли» и «не смотрели» — разное.** Проверка, которая не прошла, ничего не исправляет и ничего не портит: её прежние находки остаются в базе сравнения.
- **Значение секрета не покидает функцию, которая его нашла.** Ни в находке, ни в её номере, ни в журнале, ни в ошибке.
- **Правило включается только после пробы.** Проекты пробы не называются: пишется число проектов, языки, находки, из них верных.
- Слова «может задеть», «подозрение», «проверить руками» не заменяются более сильными.
- В запрос модели этап добавляет одну строку, не больше 300 байт, и только когда стало хуже. Схемы инструментов не растут.
- Номер версии протокола ни одна задача не меняет: типы собирает задача 23.

## На что смотреть особо

1. **Чужая вина.** Два чата работают сразу, или человек правит файл посреди хода — «хуже» только у того, чей файл. — задачи 10, 22: `TestTurnDelta_AnotherTurnsCycleIsNotMine`, `TestTurnDelta_TwoSessionsDoNotMix`.
2. **Взаимная блокировка графа.** Итог хода, `explore` другого хода и обновление графа одновременно. — задачи 4, 22: `TestOverlay_FactsBesideRefreshAndExplore`, `TestTurnDelta_DoesNotHoldTheGraphWhileItThinks`.
3. **Проверка не прошла, а отчёт сказал «исправлено».** — задачи 7, 20: `TestCompareWithin_WhatDidNotRunIsNotGone`, `TestRun_AFailedCheckKeepsItsFindings`.
4. **Замкнутый круг.** Сигнал об изменении → проверка → запись отчёта → сигнал. — задачи 6, 24: `TestWatcher_OwnRecordsAreNoChange`, `TestFilesChanged_ACheckDoesNotCallItself`.
5. **Команда испортила проект или попала в правки.** Тест перезаписал эталонный файл, а окно приняло его за правку агента. — задача 25: `TestVerifyPending_WhatTheCommandWroteIsDropped`.

---

## Основания для других этапов

### Как добавить проверку

Это всё, что нужно части 3, части 4, этапу 5б, этапу 4 (база данных) и этапу 6 (границы).

1. Создать `internal/projectcheck/checks/<категория>_<имя>.go` и рядом тест. Имена внутри файла начинаются с имени проверки: пакет общий.
2. В `init()` вызвать `rules.Register(rules.Check{…})`. Подкатегория уже есть в перечне, общий список не правится.
3. Положить примеры в `checks/testdata/<id подкатегории>/fires/…` и `…/silent/…`. Общий тест сам найдёт проверку в реестре и потребует оба.
4. Провести пробу, записать итог в поле `Trial` и поставить `On: true`. С `On: false` проверка для человека остаётся «пока не умеем».

Версию правил никто не поднимает: она складывается из `Rev` включённых проверок. Изменил поведение своей проверки — подними её `Rev`.

```go
package rules // internal/projectcheck/rules

// Подкатегория: строка перечня.
type Sub struct {
    ID       string // "tests.empty"
    Category string // "tests"
    Kind     Kind   // KindFill (полнота) | KindQuality (качество) | KindNote (справка)
    Fact     bool   // достоверность по умолчанию
    Stage    string // "1" | "4" | "5" | "5b" | "6"
    Needs    Need   // NeedRun | NeedNet | NeedModel, битами
    When     string // "" | "sides" | "db" | "model" | "ui": к какому проекту относится
    Slip     bool   // входит в отбор «Ошибки модели»
}
func Catalog() []Sub                     // 54 строки в порядке показа, копия
func SubOf(id string) (Sub, bool)

type Check struct {
    Sub    string
    Rev    int      // с 1
    On     bool
    Trial  string   // итог пробы словами
    Langs  []string // языки графа ("go", "typescript", …); пусто — любые файлы проекта, и не код
    Generated bool  // видит и файлы, созданные программой; обычно нет
    // Ровно одно из трёх:
    File    func(*File) []Hit                                     // по одному файлу, без остального проекта
    Join    *Join                                                 // собрать по файлам, потом свести
    Project func(ctx context.Context, p *Project) (Outcome, error)
}
type Join struct {
    Collect func(*File) any                       // nil — нечего
    Done    func(p *Project, got []Got) Outcome   // got в порядке путей
}
type Got struct { Path string; Fact any }
func Register(c Check)                            // повтор, неизвестная подкатегория или не одно из трёх — паника при запуске программы
// Условие показа: собирает факты в том же проходе по файлам, что и проверки, и решает в конце.
type Condition struct {
    Langs   []string
    Collect func(*File) any                      // nil — условию хватает Project
    Holds   func(p *Project, got []Got) bool
}
func RegisterCondition(when string, c Condition) // второе условие на то же слово — паника при запуске
func Checks() []Check                             // только включённые, в порядке перечня

type Hit struct {
    Kind    string       // вид находки, постоянное слово: "empty_test"
    Line    int
    Symbol  string       // функция вокруг места, "" вне функций
    Subject string       // что именно; без значений секретов
    Note    string       // одна фраза, до 200 знаков
    Fact    *bool        // nil — как в перечне
    Grave   bool         // опасная: не делится на объём кода, может опустить потолок категории
    ByHand  bool         // «проверить руками»: в список, но не в оценку
}
type Outcome struct {
    State    State          // StateDone и другие, ниже
    Have, Of int            // для KindFill
    Findings []arch.Finding // собирает rules.FindingOf
    Counts   map[string]int
    Partial  string         // чего не посмотрели; непустое — категория не выше 8
    Why      string         // для всех состояний, кроме StateDone
}
func FindingOf(sub, path string, n int, h Hit) arch.Finding // n — который по счёту такой же в файле
```

Состояния: `done`; `not_applicable` (в списке и в M нет); `no_consent`, `no_network`, `unsupported`, `failed`, `not_run`, `stale` (проверка есть, здесь не прошла: не в среднем, категория не выше 8); `not_built` (пока не умеем: видна в M, оценку не режет).

```go
type File struct {
    Path, Language string
    Src            []byte
    Lines          int
    Test, Generated bool
}
func (f *File) Go() (*token.FileSet, *ast.File, error)  // разбор один раз на файл
func (f *File) Tree() (*sitter.Node, error)
type Project struct {
    Root    string
    Files   []FileInfo                 // путь, язык, строк, тест, созданный
    Lines   int                        // своего кода
    Imports []ckg.ImportLink
    Funcs   []ckg.Function
    Layers  []string
    Read    func(path string) ([]byte, bool) // с учётом правок; наружу проекта не ходит
}
// Поле Runs *Runs (итоги запусков, nil — не было) добавляет задача 21.
type FileInfo struct { Path, Language, Module string; Lines int; Test, Generated, Unreadable bool }
```

### Запуск проверки без помощников (этапы 6 и 7)

`internal/verify` из задачи 1: `Place`, `Acceptance`, `RunAcceptance`. Согласие даёт вызывающий; для ядра оно в `commandVerdict` (задача 25).

### Граф с правками (этапы 4 и 6)

`ckg.StagedFile{Path, Content, Gone}` и `Orchestrator.OverlayContext` из задачи 4: под ним верны `ImportLinks`, `FolderLinks`, `ProjectFiles`, `Functions`, `Languages`.

### Что нужно этому плану от других

| От кого | Что | Без этого |
|---|---|---|
| Этап 2 | Новые записи `check_runs.json` и `state_history.jsonl` входят в список записей ядра | Задачи 21 и 22 сами добавляют свой путь в этот список |
| Этап 2 | Тест, который считает постоянную часть запроса, — включить в него строку задачи 26 | Свой тест на 300 байт |
| Этап 3 | `projectdoc.Commands(root string) (map[string]string, error)`: ключи — «Разработка», «Тесты», «Проверка», «Демо», «Прод», значение — команда | Команды берутся из файлов сборки (задача 2) |
| Ведущий | Версия 30 и типы из таблицы договора одной задачей | Волна 2 ядра ждёт |

---

## Волна 1

### Task 1: `internal/verify`

**Файлы:** создать `internal/verify/{place,report,acceptance,golang,tsc}.go` и тесты; изменить `internal/tasks/{worker_verify,acceptance_checks,workorder_validate}.go`.

**Даёт:**

```go
type Place struct { Root string; Env []string }
func (p Place) Run(ctx context.Context, timeout time.Duration, outputLimit int, req exec.RunRequest) (*exec.RunResponse, error)
type Check struct { Name, Path string; OK bool; Detail string; Skip, NotApproved bool } // JSON как у нынешнего WorkerVerifyCheck
type Report struct { Passed bool; Checks []Check }
func (r Report) Summary() string
type Acceptance struct { Cmd string; ExpectExit int; ExpectStdout string }              // с прежним UnmarshalJSON
func RunAcceptance(ctx context.Context, at Place, a Acceptance) Check
func GoBuild(ctx context.Context, at Place, pkg, overlay string) Check
func GoTest(ctx context.Context, at Place, pkg, overlay string) Check
func Typecheck(ctx context.Context, at Place) Check
func GoPackages(paths []string) []string
func WriteGoOverlay(root string, staged map[string]string) (overlay string, cleanup func(), err error)
```

Пакет знает только стандартную библиотеку, `internal/tools/exec` и протокол ошибок. Он не импортирует `internal/tools`, `internal/tasks`, `internal/agent`, `internal/projectcheck`: `internal/tools` уже импортирует `projectcheck`, и иначе получится круг. Проверки, которым нужен `*tools.Runner` (языковой сервер, `VerificationRoot`, выбор между копией и `-overlay`), и всё согласие остаются в `internal/tasks`.

- [ ] Перенести код, не переписывая. В `internal/tasks` — псевдонимы: `type WorkerVerifyCheck = verify.Check`, `type WorkerVerifyReport = verify.Report`, `type AcceptanceCheck = verify.Acceptance`; `place` заменить на `verify.Place`.
- [ ] `TestRunAcceptance_ExitAndOutput`: неверный код и нет строки в выводе — не `OK`, `Detail` называет ожидаемое и полученное; код 3 при `ExpectExit: 3` — `OK`.
- [ ] `TestCheck_JSONIsWhatTheLeadReads`: записанный образец прежнего JSON совпадает побайтно.
- [ ] `TestPlace_RunKeepsTheEnvironment`: переменная из `Env` видна команде; без `Env` секретов окружения в ней нет.
- [ ] `TestVerifyIsALeaf` в `tests/importrules`: запрещённых импортов нет.

**Приёмка:** все прежние тесты `internal/tasks` проходят без правки ожиданий (меняются только имена неэкспортируемых помощников); повторов кода между пакетами нет.

### Task 2: Команды проекта

**Файлы:** создать `internal/verify/commands/{commands,detect,doc}.go`, тесты и `testdata`.

**Даёт:**

```go
type Kind string // Build "build", Vet "vet", Test "test", Cover "cover", Types "types"
type Command struct {
    Kind    Kind     `json:"kind"`
    Line    string   `json:"line,omitempty"`    // через оболочку, как написал человек
    Program string   `json:"program,omitempty"` // или программа с доводами
    Args    []string `json:"args,omitempty"`
    Dir     string   `json:"dir,omitempty"`     // от корня проекта
    Parser  string   `json:"parser,omitempty"`  // go_test_json | go_diag | tsc | ""
    Source  string   `json:"source"`            // detected | doc
    Script  []string `json:"script,omitempty"`  // что на деле выполнит менеджер: тексты pre-, самого скрипта и post-, вложенные `run` раскрыты
}
func Detect(root string) ([]Command, error)
func WithDoc(found []Command, lines map[string]string) []Command
func Key(list []Command) string // SHA-256 порядка и содержания вместе со Script: согласие относится ровно к этому
func (c Command) Text() string  // одной строкой, как показать человеку
```

- [ ] `Detect` читает `go.mod` и `go.work` (каждый модуль отдельно), `package.json` и `tsconfig.json`. Go: `go build ./...`, `go vet ./...`, `go test -json ./...`, `go test -coverprofile`. JavaScript и TypeScript: скрипты `build` и `test`, менеджер — по файлу блокировки (npm, pnpm, yarn, bun), `tsc --noEmit` без загрузки из сети. Каталоги `node_modules`, `vendor`, `testdata` и вложенность глубже четырёх не смотрим; команд не больше 20.
- [ ] `WithDoc`: строка «Тесты» заменяет найденные `Test`, «Проверка» — `Build` и `Vet`. Команда из документа не разбирается: у неё известен только код завершения. «Разработка», «Демо» и «Прод» не запускаются никогда.
- [ ] `TestDetect_GoModulesAndScripts` — два модуля и папка с `package.json`: ожидаемый список по порядку.
- [ ] `TestDetect_PlaceholderTestScriptIsNoTest` — скрипт `echo "Error: no test specified" && exit 1` не команда тестов.
- [ ] `TestWithDoc_NeverRunsDevOrProd`.
- [ ] `TestKey_ChangesWithAnyWord` — другой довод, папка или порядок дают другой ключ.
- [ ] `TestKey_ChangesWithTheScriptBody` — текст скрипта, `pretest` или вложенный `npm run other` другие, а команда та же: ключ другой, новый текст в `Script`. Круг скриптов кончается.
- [ ] Команда из документа, которая зовёт `make` или файл сценария, внутрь не раскрывается: в списке сказано «содержимое не показано», и в `Key` входит хеш названного файла, если он в проекте.
- [ ] `TestDetect_DoesNotLeaveTheRoot` — ссылка наружу не читается.

**Приёмка:** пустая папка даёт пустой список без ошибки; испорченный `package.json` не мешает командам Go.

### Task 3: Разбор вывода

**Файлы:** создать `internal/verify/parse/{gotest,godiag,tsc,cover}.go`, тесты, `testdata` с настоящим выводом программ без местных путей.

**Даёт:**

```go
type Diagnostic struct { File string; Line, Col int; Package, Message string }
type TestFailure struct { Package, Test, File string; Line int; Output string }
type TestRun struct { Passed, Failed, Skipped, Packages int; Failures []TestFailure; NotBuilt []Diagnostic; Truncated bool }
func GoTest(r io.Reader, root string) (TestRun, error)          // поток -json
func Go(out, root string) []Diagnostic                          // build и vet
func TSC(out, root string) []Diagnostic
type Cover struct { Covered, Total int }
func GoCover(r io.Reader, dirOf func(importPath string) string) (map[string]Cover, error)
```

- [ ] `TestGoTest_CountsSubtestsOnce` — тест с подтестами даёт одну упавшую запись, самую глубокую.
- [ ] `TestGoTest_APackageThatDoesNotBuildIsNotAFailedTest`.
- [ ] `TestGoTest_CutOutputSaysSo` — обрыв посреди строки: `Truncated`, а разобранное на месте.
- [ ] `TestDiagnostics_PathsAreOfTheProject` — пути от корня через «/», с пробелами, русскими буквами и буквой диска; путь вне проекта — без `File`.
- [ ] `TestGoCover_MergesRepeatedBlocks` — один блок из двух пакетов считается раз.

**Приёмка:** разбор ничего не запускает; вывод на 16 МБ разбирается потоком; `Output` упавшего теста — не больше 2 КБ, конец сохранён.

### Task 4: Граф с правками знает пакеты, импорты и удалённое

**Файлы:** изменить `internal/ckg/overlay.go`, `internal/ckg/importlinks.go`, `internal/tools/nav_delegate.go`; создать `internal/ckg/print.go`, `internal/ckg/overlay_imports_test.go`.

**Даёт:**

```go
type StagedFile struct { Path string; Content []byte; Gone bool } // Gone: файла в этом виде нет, Content пуст
func (o *Orchestrator) OverlayContext(ctx context.Context, files []StagedFile, read func(rel string) ([]byte, bool)) (context.Context, func(), error) // подпись прежняя
func (o *Orchestrator) FilesPrint(ctx context.Context) (string, error) // отпечаток файлов графа на диске: пути и хеши
```

- [ ] В `ov_files` и представление `files` — `package_fqn` и `linked`; хеш правки настоящий (`ContentHash`), а не слово `staged`. Представления `imports` и `file_imports` поверх одноимённых таблиц, с `ov_imports` и `ov_file_imports`: строки заменённых файлов скрыты, строки правок взяты из `parsedFile.imports` и рёбер `imports`.
- [ ] `Gone` скрывает файл, его символы, рёбра и импорты. Если строка пакета жила в удалённом файле, а другие файлы пакета остались, пакет остаётся.
- [ ] Наложение открывается и тогда, когда изменены только `go.mod`, `package.json` или `tsconfig.json`; `importResolver.read` сначала спрашивает `overlayRead(ctx, …)`. Переименование модуля в неприменённом `go.mod` не переносит в новый модуль файлы, которых правки не касались: это записано в комментарии к функции.
- [ ] `Runner.stagedFilesAt` передаёт удалённое из `Overlay.RemovedPaths()` как `Gone`.
- [ ] `TestOverlay_ImportLinksSeeStagedImport` и `TestOverlay_ImportLinksDropRemovedImport` — для Go, TypeScript и Python.
- [ ] `TestOverlay_ANewPackageIsImportable` — новый пакет в правках и новый импорт на него: `ImportLinked`, а не «чужая библиотека».
- [ ] `TestOverlay_GoneFileIsNotInAnyAnswer` — `ImportLinks`, `ProjectFiles`, `Functions`, `Languages`; остаток пакета виден.
- [ ] `TestOverlay_StagedAliasInTsconfig`.
- [ ] `TestOverlay_FolderLinksOfAStagedCycle` — круг, которого на диске нет, под наложением есть, после `release` снова нет.
- [ ] `TestOverlay_FactsBesideRefreshAndExplore` — сбор фактов под наложением, обновление графа и `explore` в трёх потоках, 50 повторов, предел 30 с.
- [ ] `TestFilesPrint_IgnoresTheOverlay` и меняется от правки на диске.

**Приёмка:** прежние тесты наложения проходят; представления сверены с настоящей схемой тестом, который читает `pragma table_info` и падает, если в таблице появился столбец, которого нет в представлении. `edges.called_as` сейчас в представлении нет: задача его добавляет.

### Task 5: «Что может задеть»: обход

**Файлы:** создать `internal/ckg/impact.go`, `internal/ckg/impact_test.go`.

**Даёт:**

```go
type FileChange struct { Path string; Before, After []byte; Created, Deleted bool }
type ImpactOptions struct { MaxDepth, MaxSymbols, MaxFiles int } // 0 — 3, 2000, 300; глубина не больше 6
type ImpactSymbol struct { FQN, Name, File string; Line int; Change string } // changed | removed
type ImpactFile struct { Path string; Depth int; Via string; Symbols []string } // Via: calls | imports; Symbols — до 5
type Impact struct {
    Changed []ImpactSymbol
    Files   []ImpactFile // без самих изменённых; ближние первыми, потом по пути
    Stopped bool         // дошли до предела: список неполон
    Blind   []string     // языки изменённых файлов, для которых связей нет
}
func (o *Orchestrator) Impact(ctx context.Context, changes []FileChange, opts ImpactOptions) (*Impact, error)
```

Обход идёт по графу **до** правок, то есть по диску: у удалённой функции после правки нет узла, а звавшие её есть. Наложение вызывающий не держит.

- [ ] Изменённые символы — разница двух разборов файла: тело стало другим (`changed`) или символ исчез (`removed`). Новые символы никого не задевают. Сдвиг строк, пробелы и комментарии вокруг — не изменение.
- [ ] Один обход вверх сразу от всех изменённых по `calls` и `instantiates`. Файлы, которые импортируют изменённый, добавляются на глубине 1 как `imports`, только если изменилось то, что не вызывается: тип или текст вне всех символов. Константы и переменные в графе не узлы, поэтому «текст вне символов» сравнивается целиком (без пробелов, комментариев и строк импорта) и даёт `ImpactSymbol` с пустым `FQN` и `Name`.
- [ ] `TestImpact_CallersOfARemovedFunction` — звавший виден, хотя в новой версии функции нет.
- [ ] `TestImpact_MovedLinesTouchNobody`.
- [ ] `TestImpact_DiamondOnceAtTheNearestDepth`, `TestImpact_CycleEnds`.
- [ ] `TestImpact_StopsAtItsLimitsAndSaysSo` — предел файлов, символов и глубины по отдельности.
- [ ] `TestImpact_AConstantReachesImporters`, `TestImpact_ANewFileTouchesNobody`.
- [ ] `TestImpact_NamesTheLanguagesItCannotFollow`.
- [ ] Тест плана запроса рядом с `query_plan_test.go`: обход не просматривает `edges` целиком.

**Приёмка:** два вызова подряд дают один и тот же порядок; отмена контекста кончает обход; слово «задевает» без «может» не встречается ни в одном тексте.

### Task 6: Сигнал об изменении файлов

**Файлы:** изменить `internal/ckg/watch.go`, `internal/tools/runner.go`; создать `internal/ckg/watch_notice.go` с тестом.

**Даёт:**

```go
type FilesChanged struct { Paths []string; More int; Whole bool } // Whole: что именно изменилось, неизвестно
func (w *Watcher) OnChange(fn func(FilesChanged)) (stop func())
func (r *Runner) FollowFiles(fn func(ckg.FilesChanged)) (stop func(), watching bool)
```

- [ ] Копить пути в `mark` и `owe`, отдавать после 400 мс тишины, но не реже раза в 2 с при непрерывных изменениях. Путей не больше 200, остальное — `More`. Вызов — из отдельного потока, никогда из `pump` и не под `mu`.
- [ ] Очередь сигнала своя: `Snapshot` и `Ack` графа её не опустошают. `retryLost` и `Retry` сигнала не дают: это память графа, а не изменения.
- [ ] `TestWatcher_NoticeAfterQuiet`, `TestWatcher_NoticeDuringALongBurst`.
- [ ] `TestWatcher_OwnRecordsAreNoChange` — запись в `.orchestra/`, `.git/`, `exclude_dirs` и игнорируемое сигнала не даёт.
- [ ] `TestWatcher_OverflowSaysWhole`.
- [ ] `TestWatcher_ASlowListenerDoesNotStopTheWatcher` — слушатель стоит, а события и `Close` проходят.
- [ ] `TestWatcher_StopAndCloseEndTheGoroutine`; `Close` зовёт `owe`, но сигнала при закрытии нет.

**Приёмка:** `go test -race -count=20 ./internal/ckg -run Watch` на Windows и Linux; без слушателей ни таймеров, ни потоков нет; `ORCHESTRA_CKG_WATCH=0` — `watching == false`.

### Task 7: Находка, сравнение, разница

**Файлы:** изменить `internal/arch/arch.go`, `baseline.go`; создать `internal/arch/delta.go`, `delta_test.go`.

Первый коммит — только новые поля: с него начинает задача 8.

**Даёт:**

```go
// arch.Finding, новые поля
Sub       string `json:"sub,omitempty"`       // подкатегория
Certainty string `json:"certainty,omitempty"` // fact | suspicion
Grave     bool   `json:"grave,omitempty"`
ByHand    bool   `json:"by_hand,omitempty"`
Note      string `json:"note,omitempty"`
Source    string `json:"source,omitempty"`    // "" — правило, "model" — разбор моделью
Confirmed bool   `json:"confirmed,omitempty"` // человек подтвердил: считается как факт
// arch.Known: Sub, Confirmed. arch.Baseline: Checks map[string]int `json:"checks,omitempty"` — что было проверено и какой Rev

func FindingID(kind string, about ...string) string
func SubOfKind(kind string) string // cycle → arch.cycles, layer_break → arch.layers, hub → arch.hubs, heavy_func → clean.heavy
func CompareWithin(now []Finding, was Baseline, ran map[string]int) (gone []Known)
type Delta struct { Added, Gone []Finding }
func DeltaOf(before, after []Finding) Delta
```

`CompareWithin` — `Compare` с двумя правилами. Известная находка пропала, только если её подкатегория прошла сейчас. Находка подкатегории, которой в базе не было или у которой был другой `Rev`, входит как `known`, а не `new`. У старой базы без `checks` проверенными считаются четыре вида первого этапа.

- [ ] `TestCompareWithin_WhatDidNotRunIsNotGone`.
- [ ] `TestCompareWithin_ANewCheckBringsNoNewProblems` и то же для поднятого `Rev`.
- [ ] `TestCompareWithin_OldBaselineStillReads` — образец нынешнего файла.
- [ ] `TestDelta_ACycleThatGrewIsAddedAndNotGone`; `TestDelta_ACycleThatShrankIsNeither`.
- [ ] `TestDelta_MovedLinesAreNoChange`; `TestDelta_AcceptedAndByHandAreLeftOut`.
- [ ] `TestFindingID_IsWhatItWas` — номера четырёх нынешних видов не изменились: иначе пропали бы принятые человеком.

**Приёмка:** пакет по-прежнему ничего не читает; прежние тесты без правок.

### Task 8: Перечень, реестр, прогон

**Нужно:** первый коммит задачи 7.

**Файлы:** создать `internal/projectcheck/rules/{catalog,registry,file,project,run,finding}.go`, `internal/projectcheck/checks/doc.go`, `internal/projectcheck/checks/{fixtures,trial}_test.go`.

**Даёт:** всё из раздела «Как добавить проверку» и

```go
type Result struct { Sub Sub; Outcome Outcome; Rev int }
func Run(ctx context.Context, p *Project) []Result              // 54 строки минус те, что не относятся
func FileFindings(path, language string, src []byte) ([]arch.Finding, map[string]int) // только проверки File; второе — что прошло
func Version(checks []Check) string                             // "1-ab12cd": формула счёта и включённые проверки
```

Перечень, слово в слово по документу о качестве:

| Категория | Подкатегории |
|---|---|
| `build` | `compiles`, `warnings`, `missing`, `platforms` |
| `tests` | `present`, `pass`, `coverage`, `disabled`, `empty` |
| `security` | `secrets`, `tainted_path`, `weak_protection`, `access`, `logic`, `foreign_text`, `settings`, `personal_logs`, `outbound` |
| `contracts` | `missing`, `unused`, `fields`, `compat` |
| `errors` | `swallowed`, `no_timeout`, `unclosed`, `races` |
| `arch` | `cycles`, `layers`, `hubs`, `bounds` |
| `clean` | `heavy`, `clones`, `stubs`, `dead` |
| `fragile` | `repairs`, `hidden` |
| `db` | `keys`, `indexes`, `queries`, `rollback`, `loop` |
| `deps` | `vulnerable`, `outdated`, `unused`, `licenses` |
| `docs` | `packages`, `start`, `lies` |
| `ready` | `settings`, `ci`, `start`, `log`, `weight`, `ui` |

- [ ] Каждый файл читается и разбирается один раз для всех проверок и отпускается: в памяти не лежит весь проект. Файлы больше 1 МиБ, двоичные и созданные программой проверки `File` не видят; созданные видит только проверка с `Generated: true`. Условия собирают факты в этом же проходе: `TestRun_AConditionDoesNotReadAgain`.
- [ ] Проверка без согласованного языка в проекте — `unsupported`; если её языки есть, но рядом больше десятой части своего кода на других, — `done` с `Partial`.
- [ ] Подкатегория с условием, для которого никто не вызвал `RegisterCondition`, не показывается: программа не знает, относится ли она к проекту.
- [ ] Паника и ошибка проверки — `failed` с причиной; остальные идут дальше. Отмена контекста возвращает ошибку прогона, а не пустой отчёт.
- [ ] `TestCatalog_IsTheDocument` — 54 строки, одна справка, 53 в «проверено»; вид, достоверность и этап сверены с таблицей в тесте.
- [ ] `TestRun_APanickingCheckIsFailedAndAlone`, `TestRun_AFileIsParsedOnce`, `TestRun_SameProjectSameOrder`.
- [ ] `TestFindingOf_StaysWhenLinesMove` и различает два одинаковых места в файле.
- [ ] `TestChecks_FireAndStaySilent` — для каждой проверки реестра есть оба примера; первый даёт находку, второй нет. Проверка без примеров роняет тест.
- [ ] `TestChecks_TrialIsWritten` — у включённой проверки `Trial` не пуст.
- [ ] `TestTrial` — работает только с `ORCH_TRIAL_DIR`: печатает находки проверки по папке, чтобы провести пробу.

**Приёмка:** две проверки, добавленные двумя ветками, сливаются без конфликта; пакет `checks` импортирует только `internal/projectcheck`, одной строкой `import _`.

### Task 9: Счёт

**Нужно:** 8.

**Файлы:** создать `internal/projectcheck/rules/score.go`, `score_test.go`.

**Даёт:**

```go
type SubMark struct {
    Sub, State, Kind string
    Slip       bool           // из перечня: отбор «Ошибки модели»
    Needs      []string       // run | net | model: где показать «Проверить»
    Fill       *float64       // проценты
    Quality    *float64       // 0..10
    Problems, Hints, New, Accepted, ByHand int
    Counts     map[string]int
    Why, Partial string
}
type CategoryMark struct { Name, State string; Score *float64; Partial bool; Capped string; Subs []SubMark; Checked, Of int; Problems, Hints, New int }
type Marks struct { Categories []CategoryMark; Total, Fill, Quality *float64; Checked, SubsChecked, SubsOf int } // Checked — категорий с оценкой, как раньше
func Score(results []Result, lines int) Marks
```

Все числа — в одном месте этого файла:

| Правило | Значение |
|---|---|
| Полнота подкатегории в оценке | `10 × have / of` |
| Цена находки: факт, подозрение | 1,0 и 0,3; круг связей и нарушение слоя 1,5; перегруженный модуль 0,25; сложная функция 0,1 |
| Деление на объём | цена × `10 000 / max(10 000, строк своего кода)` |
| Опасная находка | 3,0, на объём не делится |
| Подозрения вместе в одной подкатегории | отнимают не больше 3,0, сколько бы их ни было и что бы ни стояло рядом |
| Есть подкатегория с `no_consent`, `no_network`, `unsupported`, `failed`, `not_run`, `stale` или `Partial` | категория не выше 8 |
| Опасная находка-факт или подтверждённая, не принятая | `build` 0; `tests`, `security`, `deps` не выше 4 |

- [ ] Среднее по подкатегориям → категория; среднее по категориям с оценкой → общая; полнота и качество — среднее подкатегорий своего вида. Потолки ставятся после среднего и называют причину в `Capped`.
- [ ] `TestScore_TenByOneCheckOfFiveSaysOneOfFive`.
- [ ] `TestScore_DoesNotCompileIsZero`, `TestScore_FailingTestsAreAtMostFour`, `TestScore_AKnownKeyCapsUntilItIsAccepted`, `TestScore_ASuspicionCapsOnlyWhenConfirmed`.
- [ ] `TestScore_SuspicionsTakeAtMostThree` — одни и рядом с фактами.
- [ ] `TestScore_SizeSoftensOrdinaryFindingsAndNotGraveOnes`.
- [ ] `TestScore_NotBuiltDoesNotCapAndNotRunDoes`; `TestScore_NotApplicableIsNotInTheCount`.
- [ ] `TestScore_AcceptedAndByHandCostNothing`; `TestScore_NothingCheckedHasNoTotal`.

**Приёмка:** таблица выше и константы совпадают построчно; функция чистая.

### Task 10: Что ход изменил

**Файлы:** создать `internal/tools/fs/turn_files.go` с тестом; изменить `overlay.go`, `layer.go`, `carried.go`, `removed.go`, `fs_extra.go`, `write.go`, `edit.go`, `apply.go` — по одному вызову в каждом; `internal/tools/turn.go`, `internal/tools/exec_delegate.go`, `internal/tools/git_delegate.go`.

**Даёт:**

```go
type TurnFile struct {
    Path          string
    Before, After string
    Existed       bool // был до хода
    Exists        bool // есть после
    Known         bool // false: прежнего содержания нет, виноватых не ищем
}
type TurnChanges struct { Files []TurnFile; CommandsOnDisk, Resumed bool }
func (t *Turn) Changes() TurnChanges
func (t *Turn) MarkResumed()
```

Прежнее содержание запоминается при первом касании файла ходом: для ждавшей правки — её текст, иначе файл с диска. Запись переживает `CommitStagedPath`; новый ход (`Turn.Begin`) начинает её заново.

- [ ] Места, где файл меняется:
  - `stageFileLocked` на наложении хода;
  - `mergeLocked` и ветка удалённых в `Overlay.Commit` (`layer.go`), когда принимает наложение хода: слияние помощника пишет прямо в его карту, минуя `stageFileLocked`. Слияние в слой другого помощника не записывается;
  - `removeLocked`, удаление и переименование в `fs_extra.go` — до диска;
  - прямая запись `Write`, `Edit` и `ApplyOps` без пробного режима — до `ApplyAnyOps`. `ast_rename` идёт через `Write`.
- [ ] Чего программа не знает, о том говорит `CommandsOnDisk`: команда в ходе с немедленной записью, `git.checkout` и инструменты внешних серверов MCP, которые могут менять файлы. Исполнитель проходит таблицу инструментов и для каждого, что меняет файлы, записывает в тест, каким путём он учтён: `TestTurnChanges_EveryWritingToolIsCovered`.
- [ ] Пределы: файл 1 МиБ, всего 32 МиБ; сверх — `Known: false`. В памяти, на диск не пишется.
- [ ] `TestTurnChanges_ACarriedEditIsBefore` — правка прошлого хода, которую этот продолжил.
- [ ] `TestTurnChanges_ACarriedEditLeftAloneIsNotMine`.
- [ ] `TestTurnChanges_SurvivesTheCommit` — ход с немедленной записью: исходный текст на месте после трёх правок одного файла.
- [ ] `TestTurnChanges_DeleteRenameCreate`; `TestTurnChanges_WrittenBackIsNoChange`.
- [ ] `TestTurnChanges_AChildsEditsComeWithItsCommit`, а отброшенный слой не оставляет следа.
- [ ] `TestTurnChanges_LargeFilesAreUnknown`; `TestTurnChanges_ResumeSaysSo` — после продолжения прерванного хода уже изменённые файлы: на диске прежние — `Known`, иначе нет.

**Приёмка:** поведение инструментов не изменилось; `go test -race ./internal/tools/...`.

---

## Волна 1б: проверки

У задач 11–19 одинаковое окончание:

- [ ] примеры `fires` и `silent` в `testdata`, для каждого языка отдельно;
- [ ] проба не меньше чем на пяти проектах, из них два не на Go: сколько находок, сколько верных (при числе больше 40 смотрим 40 случайных). Верных меньше половины — `On: false`, и причина в `Trial`;
- [ ] две находки одного места от разных проверок недопустимы: правило в примечании говорит, кому место принадлежит.

Слова видов постоянны: это и номер находки, и ключ `ck.kind.*`. Имя теста — `Test<Проверка>_<Случай>`; случаи двух последних столбцов обязательны.

| Проверка | Форма | Виды (`Kind`) | Достоверность | Опасная | Срабатывает | Молчит |
|---|---|---|---|---|---|---|
| `tests.disabled` | File | `disabled_test`, `only_test` | факт | нет | `t.Skip` первой строкой; `it.only` | `testing.Short()`; условие по системе |
| `tests.empty` | Join | `empty_test` | подозрение | нет | вызов без сравнения | сравнивает помощник того же пакета |
| `build.missing` | Project | `missing_module`, `missing_file` | факт | нет | импорт пакета, которого нет в `go.mod` | `replace`; встроенный модуль Node |
| `security.secrets` | File | `known_key`, `secret_like` | факт; подозрение | `known_key` | ключ с верной суммой; PEM | `your-key-here`; хеш в файле блокировки |
| `security.weak_protection` | File | `weak_hash`, `tls_off`, `weak_random` | подозрение | нет | MD5 от `password` | MD5 содержимого файла |
| `security.tainted_path` | Join | `tainted_command`, `tainted_file`, `tainted_url`, `tainted_query` | подозрение | да | часть запроса HTTP в оболочку | `filepath.IsLocal`; довод параметром запроса |
| `errors.swallowed` | Join | `dropped_error`, `overwritten_error`, `empty_catch` | подозрение | нет | `v, _ := f()` и `v` используется | `defer x.Close()`; комментарий с причиной |
| `errors.no_timeout` | File | `no_timeout` | подозрение | нет | `http.Get`; `fetch` без `signal` | запрос с контекстом |
| `errors.unclosed` | File | `unclosed` | подозрение | нет | `os.Open` без `Close` | значение вернули |
| `contracts.missing` | Join | `missing_endpoint`, `missing_message` | факт | нет | `fetch("/a")` без `/a` на сервере | `/users/${id}` и `/users/{id}` |
| `contracts.unused` | Join | `unused_endpoint`, `unused_message` | подозрение | нет | адрес, который никто не зовёт | адрес зовёт клиент через константу |
| `contracts.fields` | Join | `field_mismatch` | подозрение | нет | поле есть только на одной стороне | `json:"-"`; `omitempty` и необязательное |

Языки: Go через `go/ast`, TypeScript и JavaScript через tree-sitter. Типов нет ни там, ни там, поэтому всё, что без типов не решить, — подозрение или «проверить руками».

### Task 11: Отключённые и пустые тесты

**Файлы:** создать `checks/tests_disabled.go`, `checks/tests_empty.go`, `internal/projectcheck/rules/testfacts.go`, тесты.

**Даёт:** `func TestFacts(f *File) Tests`, `type Tests struct { Names []string; Checks int; Disabled []string }`; `func TestsWeaker(before, after Tests) (fewerChecks int, disabled, removed []string)` — для итога хода.

- [ ] `tests.disabled`, `File`, факт. Go: `t.Skip`, `SkipNow` без условия; `if testing.Short()` и условие по системе или переменной окружения — молчит. TypeScript: `it.skip`, `xit`, `describe.skip`, `.only`, `.todo`.
- [ ] `tests.empty`, `Join`, подозрение: в тесте нет ни одного сравнения, и помощники, которых он зовёт в своём пакете, его не делают. Проверка — вызов `t.Error*`, `t.Fatal*`, `require`, `assert`, `expect`; тест с `t.Run` смотрится внутрь. Помощник из другого пакета с `t` в доводах — молчит.
- [ ] `TestTestsWeaker_CountsWhatWentAway` — удалённый тест, удалённое сравнение, добавленный `skip`; переименованный тест с тем же телом не удалён.

### Task 12: Вызовы того, чего нет

**Файлы:** создать `checks/build_missing.go`, тесты.

- [ ] `build.missing`, `Project`, факт, по `Project.Imports`. Go: импорт своего модуля, которого нет; чужой пакет, которого нет в `go.mod` (стандартная библиотека, `replace`, `go.work`, `vendor` учтены). TypeScript: относительный путь в никуда; пакета нет ни в одном `package.json` выше файла (встроенные модули Node и рабочие области учтены).
- [ ] Импорт из теста — тоже находка; файл, исключённый из сборки меткой, — нет.
- [ ] Язык, у которого связано меньше девяти десятых своих импортов (`arch.Coverage.Enough`), — `Partial`: такой промах похож на нашу слепоту. Псевдоним пути без найденных настроек — «проверить руками».
- [ ] Вызов несуществующей функции без типов не ищем: в Go его ловит сборка.

### Task 13: Секреты в файлах

**Файлы:** создать `checks/security_secrets.go`, `checks/security_secrets_patterns.go`, тесты.

- [ ] `security.secrets`, `File`, `Generated: true`, любые файлы проекта, кроме тех, что исключает Git. Ключ известного вида (по приставке, длине и, где есть, контрольной сумме; закрытый ключ PEM) — факт и `Grave`. Длинная случайная строка в поле `password`, `secret`, `token`, `api_key` — подозрение.
- [ ] Молчит: пример в документации (`your-key-here`, повторы одного знака), чтение из окружения, файл блокировки, хеш содержимого, ключ в папке тестовых данных — последнее подозрение без `Grave`.
- [ ] `Subject` — вид ключа, `Note` — без значения, номер — вид, файл и порядок.
- [ ] `TestSecrets_TheValueIsNowhere` — прогон по примерам: ни находка, ни JSON отчёта, ни ошибка не содержат ни одного куска значения длиннее четырёх знаков.
- [ ] Ложные ключи для тестов собираются из частей при запуске: в репозитории нет строки, похожей на ключ.

### Task 14: Слабая защита данных

**Файлы:** создать `checks/security_weak.go`, тесты.

- [ ] `security.weak_protection`, `File`, подозрение. Пароль под MD5, SHA-1 или одиночным SHA-256 (имя переменной или функции говорит о пароле); `InsecureSkipVerify: true`, `rejectUnauthorized: false`; `math/rand` и `Math.random` для того, что названо ключом, токеном или кодом.
- [ ] Молчит: MD5 как отпечаток файла, `math/rand` для задержки, отключённая проверка в файле теста.

### Task 15: Опасный путь

**Файлы:** создать `checks/security_tainted.go`, `checks/security_tainted_flow.go`, тесты.

- [ ] `security.tainted_path`, `Join`, подозрение, `Grave`, только Go; для остального кода — `Partial` с языками.
- [ ] Источники: части запроса HTTP, тело после разбора JSON, доводы программы, содержимое файла настроек. Места: запуск команды, запись, удаление и открытие файла, адрес запроса, текст запроса к базе. Путь — присваивания, склейка и один вызов функции своего пакета.
- [ ] Молчит, если на пути есть проверка: сравнение со списком, `filepath.IsLocal`, `os.Root`, проверка приставки корня, довод отдельным параметром запроса к базе, доводы команды без оболочки при постоянной программе.
- [ ] `Places` — от источника к месту, не больше 6. Путь длиннее одного вызова или через интерфейс не прослеживается: это сказано в `Note`.
- [ ] Потолок категории ставит только подтверждённая находка (задача 9).

### Task 16: Проглоченные ошибки

**Файлы:** создать `checks/errors_swallowed.go`, тесты.

- [ ] `errors.swallowed`, `Join`, подозрение. Go: ошибка отброшена через `_`, а другой результат того же вызова дальше используется; ошибка присвоена и перезаписана или не прочитана. Функция возвращает ошибку, если это видно по её объявлению в проекте или она в списке известных из стандартной библиотеки. TypeScript: пустой `catch`, `catch`, который только возвращает пустое значение.
- [ ] Молчит: `_ = f()` без результата, `defer x.Close()`, комментарий с причиной в той же или предыдущей строке. Каждую непроверенную ошибку бедой не считаем.

### Task 17: Без предела времени и незакрытое

**Файлы:** создать `checks/errors_timeout.go`, `checks/errors_unclosed.go`, тесты.

- [ ] `errors.no_timeout`, `File`, подозрение. Go: `http.Get` и подобные, `http.Client{}` без `Timeout`, если запрос не с контекстом; `exec.Command` без контекста; `net.Dial`. TypeScript: `fetch` без `signal`, запуск программы без `timeout`. Сервер HTTP без `ReadHeaderTimeout` — тоже.
- [ ] `errors.unclosed`, `File`, подозрение. Go: файл, тело ответа, строки запроса к базе, таймер, блокировка — открыты в функции и не закрыты ни на одном пути. Молчит, если значение вернули, положили в поле, передали дальше или закрывают в замыкании.
- [ ] Долгоживущая программа, которую ждут отдельно (`Start` и `Wait` в разных функциях), — молчит.

### Task 18: Контракты: имена с двух сторон

**Файлы:** создать `checks/contracts_names.go`, `checks/contracts_missing.go`, `checks/contracts_unused.go`, тесты.

- [ ] Общий сборщик имён двух сторон: адреса HTTP (сервер — `net/http` с образцами методов и распространённые роутеры; клиент — `fetch`, `axios`, `http.NewRequest`) и имена сообщений (таблица методов или `case` против вызова `send`, `request`, `call`). Константа в том же проекте раскрывается.
- [ ] `rules.RegisterCondition("sides", rules.Condition{…})` с тем же сборщиком: есть хотя бы одно имя на каждой стороне.
- [ ] `contracts.missing`, `Join`, факт только для целого имени; `/users/${id}` против `/users/{id}` совпадают.
- [ ] `contracts.unused`, `Join`, подозрение; в `Note` — что звать могут снаружи.
- [ ] Адрес из кусков, чужой сервер и имя из переменной — `ByHand` и ни одной находки `missing`. Проверка: `TestContracts_ABuiltAddressIsByHand`.

### Task 19: Контракты: поля

**Файлы:** создать `checks/contracts_fields.go`, тесты.

- [ ] `contracts.fields`, `Join`, подозрение: структура Go с метками `json` и тип TypeScript с тем же именем (без учёта регистра и приставок) и не меньше чем тремя общими полями. Поле, которое одна сторона пишет, а другая не описывает.
- [ ] Молчит: `json:"-"`, поля после `omitempty`, если тип TypeScript помечен необязательным с другой стороны, встроенные структуры раскрыты, созданные файлы с обеих сторон не сравниваются.
- [ ] Имена, которым соответствует больше одного типа, — «проверить руками».

---

## Волна 2: расчёт и ядро

### Task 20: Новый отчёт

**Нужно:** 4, 7, 8, 9; хорошо, если готовы 11–19, но они не обязательны.

**Файлы:** изменить `internal/projectcheck/{check,score,store,text,brief}.go`; создать `internal/projectcheck/gather.go`, `internal/projectcheck/checks/first_stage.go` (шесть нынешних подкатегорий), `testdata/check_v29.json`.

**Даёт:**

```go
type View struct { Staged []ckg.StagedFile; Read func(rel string) ([]byte, bool) } // пустой — диск
func Gather(ctx context.Context, o Options, v View) (*Facts, error) // граф не обновляет, наложение отпускает до возврата
func (f *Facts) Judge(ctx context.Context) ([]rules.Result, error)  // без графа и без замков
func Run(ctx context.Context, o Options) (*Report, error)           // обновить граф → Gather → Judge → сравнить → записать
```

В `Report` добавляются `fill`, `quality`, `rules` (версия), `more_checks` (версия другая, чем в прошлом отчёте) и у категории `subs[]`, `capped`. Новые `subs_checked` и `subs_of` — «проверено N из M»; `checked` по-прежнему число категорий с оценкой, иначе прежние клиенты покажут «29 из 12». Категорий до двенадцати.

- [ ] Шесть подкатегорий первого этапа — обычные проверки реестра; старые формулы из `score.go` удалены. Номера находок прежние.
- [ ] Порядок: `Judge` → `CompareWithin` → статусы по номеру переписываются в `Result.Outcome.Findings` → `Score`. Иначе принятая человеком находка продолжала бы снижать оценку: `TestRun_AnAcceptedFindingCostsNothing`.
- [ ] Файлы вне графа (документы, настройки) — из `Orchestrator.OtherFiles` и правок `View`, без повторов; удалённые правками убраны. Файлы, которые `OtherFiles` не отдаёт, потому что в них держат ключи, не читает и `security.secrets`; список обрезан — `Partial`. Язык у файла не кода пуст.
- [ ] `Finding.Criterion` ставит `FindingOf`: у `arch.*` и `clean.heavy` — прежние имена, у остальных — категория. По нему группируют `BriefOf` и нынешнее окно.
- [ ] Под замком `running` — только чтение и запись базы сравнения; чтение файлов и расчёт идут без него. Два расчёта сразу: второй сравнивает с тем, что записал первый.
- [ ] `project.accept` с решением: `meant` — принято, `confirmed` — подтверждено, `open` — снять решение. `Accept(root, id, decision, reason string) error`.
- [ ] `BriefOf` для модели: прежние имена критериев, «проверить руками» и подтверждённые человеком решения не показываются. Схема инструмента `project_check` не меняется.
- [ ] `TestRun_AFailedCheckKeepsItsFindings`; `TestRun_MoreChecksIsNotWorse` — новая проверка: `more_checks`, ни одной новой находки.
- [ ] `TestRun_NoGoEmptyFolderNoGit` — три проекта: «не проверено», а не 10.
- [ ] `TestRun_WithViewSeesStagedFiles` — файлы читаются с правками; удалённого нет.
- [ ] `TestReport_AnOldOneIsStillRead` — образцы версий 28 и 29.
- [ ] `TestRun_StartsNoProcess` — путь программ пуст, отчёт полный.
- [ ] `TestBrief_IsNoLongerThanItWas` на одном и том же проекте.

**Приёмка:** `orchestra check` печатает три числа и раскрытые категории; время на проекте этого размера записано до и после, рост не больше чем вдвое.

### Task 21: Итоги запусков в оценке

**Нужно:** 2, 3, 20.

**Файлы:** создать `internal/projectcheck/runs.go`, `internal/projectcheck/rules/runs.go`, `checks/{build_compiles,build_warnings,tests_pass,tests_coverage}.go`, тесты; изменить `internal/projectcheck/check.go`, `rules/project.go` (поле `Runs`), `checks/fixtures_test.go`. Виды: `build_error`, `build_warning`, `failing_test`; у покрытия находок нет.

**Даёт:**

```go
type Runs struct { At time.Time; Print string; Key string; Stale bool; Items []RunItem } // rules
type RunItem struct {
    Kind, State, Text string // State: passed | failed | refused | timeout | error
    ExitCode int; DurationMS int64
    Diagnostics []parse.Diagnostic; Tests *parse.TestRun; Cover map[string]parse.Cover
}
func SaveRuns(root string, r *rules.Runs) error // .orchestra/check_runs.json, атомарно
func LoadRuns(root string) (*rules.Runs, error)
func PrintOf(ctx context.Context, g *ckg.Orchestrator, root string) (string, error) // FilesPrint и файлы сборки
```

- [ ] Нет запуска — `not_run`; отпечаток другой — `stale`, прежнее число видно в `Why`, в среднее не входит; человек отказал — `no_consent`; программы нет или истекло время — `failed`.
- [ ] Не собралось — находка-факт `Grave`; собралось с замечаниями — обычные находки. Упавший тест — `Grave`. Покрытие — доля строк из настоящего отчёта, без порога; нет отчёта — `unsupported`.
- [ ] Команда из документа, вывод которой не разбирается, даёт «прошло» или «не прошло» без счёта.
- [ ] Четырём проверкам этой задачи примеры дают файл `runs.json` рядом с проектом: общий тест кладёт его в `Project.Runs`, программ не запускает.
- [ ] `TestRuns_StaleAfterAnEdit`, `TestRuns_AFailedBuildIsZeroAndSaysWhere`, `TestRuns_AFailingTestIsNotABrokenBuild`, `TestRuns_AMissingToolIsNotAProblemOfTheProject`, `TestRuns_NothingOfTheEnvironmentIsKept`.

### Task 22: Разница хода и история

**Нужно:** 4, 7, 10, 11, 20.

**Файлы:** создать `internal/projectcheck/turn.go`, `internal/projectcheck/history.go`, тесты; изменить `internal/retention/retention.go`.

**Даёт:**

```go
type TurnFile struct { Path, Before, After string; Existed, Exists, Known bool }
type TurnInput struct {
    SessionID, TurnID string
    Pending           []ckg.StagedFile // всё, что ждёт решения в чате, правки хода тоже
    Files             []TurnFile
    CommandsOnDisk, Resumed bool
}
type TurnDelta struct {
    TurnID, SessionID string; At time.Time
    Added, Gone []arch.Finding
    Tests    *TestsDelta // fewer_checks, disabled[], removed[]
    Checked  []string    // какие подкатегории сравнивались
    Unknown  []string    // файлы без прежнего содержания, до 20
    CommandsOnDisk, Resumed bool
    Skipped  string      // почему не посчитано; пусто — посчитано
}
func DeltaOfTurn(ctx context.Context, o Options, in TurnInput) (*TurnDelta, error) // nil, nil — код не менялся
func AppendHistory(root string, d *TurnDelta) error
func History(root, sessionID string, limit int) ([]TurnDelta, error) // новые первыми
```

`TurnFile` повторяет поля типа из задачи 10, переводит их `internal/core`: `internal/tools` импортирует `projectcheck`, обратно нельзя.

Обе стороны строятся в конце хода. «После» — диск, ждущие правки чата и файлы хода в том виде, в каком он их оставил. «До» — то же самое, но файлы хода возвращены к прежнему содержанию, созданные убраны, удалённые возвращены. Чужие изменения лежат на обеих сторонах и сокращаются.

- [ ] Один раз обновить граф, взять отпечаток, собрать факты «после», отпустить, собрать «до», отпустить, сверить отпечаток. Изменился — повторить один раз, затем `Skipped`.
- [ ] Сравниваются архитектура, сложные функции и проверки `File` по изменённым файлам. Остальные названы как не сравнённые.
- [ ] История — `.orchestra/state_history.jsonl`, 500 последних записей; старые убирает `retention`. Находка в записи: номер, вид, предмет, место, не больше 20 на сторону. Испорченная строка пропускается.
- [ ] `TestTurnDelta_AnotherTurnsCycleIsNotMine` — ход А сделал круг и оставил ждать, ход Б его не трогал: «хуже» только у А.
- [ ] `TestTurnDelta_TwoSessionsDoNotMix`; `TestTurnDelta_APersonsEditMeanwhileIsNotMine`.
- [ ] `TestTurnDelta_ApplyingTurnComparesWithWhatWasThere`.
- [ ] `TestTurnDelta_NoCodeNoRecord` — документ, пробелы, возврат к прежнему: `nil` и нет строки в истории.
- [ ] `TestTurnDelta_FewerTestChecksAreSaidAndNotScored`.
- [ ] `TestTurnDelta_DoesNotHoldTheGraphWhileItThinks` — пока идёт расчёт, `explore` отвечает.
- [ ] `TestTurnDelta_AFailedCheckIsLeftOutOfBothSides`; `TestHistory_KeepsItsLimit`.

### Task 23: Договор

Делает ведущий, одной задачей для всех этапов; отсюда — таблица «Дополнения к договору» ниже.

- [ ] Типы, методы и уведомления, созданные копии, раздел `docs/PROTOCOL.md`, заглушки обработчиков, отвечающие `available: false`: таблица методов сверяется с `wire.Methods()` тестом.
- [ ] Клиенты не падают от незнакомого уведомления: терминал (`DecodeNotification`) и расширение редактора — по тесту.

### Task 24: Ядро: влияние правок и сигнал

**Нужно:** 5, 6, 23.

**Файлы:** создать `internal/core/project_impact.go`, `internal/core/files_changed.go`, тесты; изменить `rpc_methods.go`, `rpc_handler.go`.

**Даёт:** `func (c *Core) IndexImpact(ctx, wire.IndexImpactParams) (*wire.IndexImpactResult, error)`; `func (c *Core) FollowFiles(fn func(wire.FilesChanged)) (stop func())`.

- [ ] С `session_id` изменения берутся из ждущих правок чата (`Turn.PendingOps`): «до» — диск, «после» — правка. С `paths` — только указанные из них. Граф обновляется до обхода; обход идёт вне `WithGraph`, как в `IndexGraph`.
- [ ] `RPCHandler.SetNotifier` подписывает соединение на `project/files_changed`; закрытое соединение отписывается. До `initialize` ничего не отправляется.
- [ ] `TestIndexImpact_OfPendingEdits`, `TestIndexImpact_APathOutsideIsRefused`, `TestIndexImpact_NothingPendingIsEmpty`, `TestIndexImpact_WhileATurnRuns` — не ждёт конца хода.
- [ ] `TestFilesChanged_ACheckDoesNotCallItself` — `project.check` и `index.rebuild` не рождают уведомления; `TestFilesChanged_EveryConnectionHears`; `TestFilesChanged_ClosedConnectionLeavesNothing`.

### Task 25: Ядро: запуск проверок и стадия «Проверка»

**Нужно:** 1, 2, 3, 21, 23.

**Файлы:** создать `internal/core/project_verify.go`, `internal/core/command_consent.go`, `internal/tools/shadow_fresh.go`, тесты; изменить `rpc_methods.go`.

**Даёт:**

```go
func (c *Core) ProjectVerify(ctx context.Context, p wire.ProjectVerifyParams, tell func(wire.VerifyProgress)) (*wire.ProjectVerifyResult, error)
func (r *Runner) FreshShadow(t *Turn) (root string, release func(), err error) // своя копия с правками хода, правок обратно не несёт
type verdict struct { Denied, Asks bool; Why, Kind string }
func (c *Core) commandVerdict(command string) verdict // правила доступа, exec.deny и опасность; им же пользуется этап 6
```

- [ ] Два шага. `plan: true` возвращает команды дословно и их `key`, ничего не запуская. Второй вызов передаёт этот `key`; список с тех пор другой — отказ `stale_plan` и новый список. Это и есть согласие: оно относится к тому, что человек прочитал.
- [ ] Список показывает и `Script` — что на деле выполнит скрипт. Для стадии «Проверка» `Detect` читает свежую копию с правками, а не диск; перед запуском ключ считается заново по той же копии, из которой пойдёт запуск. `TestVerifyPending_AStagedScriptAsksAgain` — правка меняет текст скрипта в `package.json`, строка команды прежняя: `stale_plan`, ничего не запущено.
- [ ] Требование `exec.confirm` соблюдено так: явное согласие — это ключ списка, который человек видел; без ключа не запускается ничего, какой бы ни была настройка, а модель этот метод вызвать не может. Список говорит и то, что тесты выполняют код проекта, в том числе код из правок.
- [ ] Недоверенная папка: запуск возможен, но показ списка обязателен каждый раз; в доверенной клиент может не спрашивать повторно, пока `key` тот же. Запрет правила или `exec.deny` не снимается согласием. Команда, отправляющая что-то наружу, не запускается.
- [ ] С `session_id` — на правках чата, в новой копии проекта, которую потом удаляют. Идёт ход этого чата — отказ `busy`. Копия невозможна (выключена, проект слишком велик) — `unavailable` с причиной, на диске ничего не запускается. Без `session_id` — в папке проекта, и итог сохраняется для оценки (`SaveRuns`).
- [ ] Итог на правках привязан к `pending_key`: правки стали другими — итог устарел. В оценку проекта он не попадает.
- [ ] Команды идут по одной: сборка, замечания, тесты, покрытие. Не собралось — тесты `skipped`. Предел 10 минут на команду, 20 на всё; отмена запроса убивает дерево процессов. Один запуск на проект; второй получает `busy`. Замки `runMu`, `running` и графа во время команды не держатся.
- [ ] Окружение — `Runner.CommandEnv()`; файл покрытия — во временной папке вне проекта.
- [ ] `TestVerify_NothingRunsBeforeThePlanIsConfirmed`, `TestVerify_AnotherListIsRefused`, `TestVerify_ADenyRuleHolds`.
- [ ] `TestVerifyPending_BuildsWithTheStagedFiles` — на диске не собирается, с правками собирается, и наоборот.
- [ ] `TestVerifyPending_WhatTheCommandWroteIsDropped` — тест переписал файл: ни на диске, ни среди правок его нет, и следующая команда агента его не приносит.
- [ ] `TestVerify_CancelKillsTheTree`, `TestVerify_ATurnMayStartMeanwhile`, `TestVerify_AProjectWithoutCommandsSaysSo`.
- [ ] `TestProjectCheck_NeverVerifies` — ни `project.check`, ни инструмент модели сюда не приходят.

### Task 26: Ядро: итог хода

**Нужно:** 22, 23; ветка с завершённым слиянием.

**Файлы:** создать `internal/core/turn_delta.go` с тестом; изменить `internal/core/session_turn.go` (`finish`, `prepare`), `core.go`, `core_agent.go` (`Close`), `rpc_methods.go`, `rpc_handler.go`.

- [ ] В `finish`, после `launch.closeTasks()` (до неё помощник ещё может слить правки) и до `Turn.End`, снять `Turn.Changes()` и ждущие правки — это копии в памяти. Расчёт — после ответа, в одной очереди ядра: предел 30 с, `Core.Close` отменяет и дожидается. Прерванный и упавший ход считаются тоже: файлы он изменил.
- [ ] Готово — запись в историю и уведомление `project/turn_delta`. Запрос хода к этому времени вернулся, поэтому доставка — подпиской соединения, как в задаче 24: `func (c *Core) FollowTurnDeltas(fn func(wire.ProjectTurnDelta)) (stop func())`, подписывает `RPCHandler.SetNotifier`, закрытое соединение отписывается. Запись чата к этому времени закрыта, поэтому это не событие хода; после перезапуска окно берёт итог из `project.history`.
- [ ] Строка агенту — в начале следующего хода того же чата, рядом с заметкой о ждущих правках, один раз и только если `Added` не пуст. Не больше 300 байт, до трёх находок; имена проекта — одной строкой, без управляющих знаков, в обратных кавычках. Отбор тестов сюда не входит.
- [ ] `TestTurnDelta_DoesNotDelayTheAnswer` — расчёт стоит, `session.message` вернулся.
- [ ] `TestTurnDelta_AFailureLeavesTheTurnAlone` — паника, ошибка и истёкшее время расчёта.
- [ ] `TestTurnDelta_HintOnceAndOnlyWhenWorse`, `TestTurnDelta_HintIsShortAndOneLine` — путь с переводом строки и имя в 500 знаков.
- [ ] `TestTurnDelta_ARewindTakesTheHintAway`; `TestTurnDelta_CloseEndsIt`.
- [ ] `TestTurnDelta_AskAndPlanTurnsSayNothing`.

---

## Волна 3: окно

Приёмка вида — как в первом этапе: 1440, 1100 и 760, обе темы, оба языка, масштаб 100 и 125, клавиатура, видимый фокус, пустой проект, консоль без ошибок.

### Task 27: Вкладка «Состояние»

**Файлы:** создать `ui/web/src/68-state-marks.js`, `ui/web/css/state-marks.css`, `ui/web/scripts/tests/state-marks.test.mjs`; изменить `69-graph-check.js` (запрос и список проблем остаются, показ оценок уходит в новый файл).

- [ ] Сверху общая оценка, полнота, качество и «проверено N из M», под общей — «известных проблем не нашли» вместо обещания идеала. Три вопроса, категории с раскрытием, у подкатегории своё число или состояние словами. Нажатие показывает места на карте и список.
- [ ] «Проверить» у того, что требует запуска: список команд дословно, «Запустить», ход, отмена. «Пока не умеем» отличается от «не запускалось».
- [ ] Отбор «Ошибки модели» — по `slip` подкатегории, кнопка «Проверить» — по `needs`: перечня в окне нет; раздел «Проверить руками» отдельно от проблем. У находки безопасности — «Подтверждаю», у всех — «Не проблема» с причиной и отмена решения.
- [ ] Незнакомая подкатегория от более нового ядра видна под своим именем; отчёт без подкатегорий рисуется по-прежнему.
- [ ] Тесты: «ten by one check of five says one of five»; «not run, not built and refused are three words»; «stricter rules are not called worse»; «nothing runs before the list is confirmed»; «an open category stays open after a new check»; «the filter of model slips goes by the mark the core gave»; «a finding to look at by hand is not among the problems».

### Task 28: Влияние на карте

**Файлы:** создать `ui/web/src/76-map-impact.js`, `ui/web/css/map-impact.css`, `ui/web/scripts/tests/map-impact.test.mjs`; изменить `70-graph.js`, `72-map-view.js` (ещё один вид отметки), `63-stages.js` (кнопка у стадии «Правки»).

- [ ] «Что может задеть» у ждущих правок: изменённые файлы и круги от них по глубине, число рядом, список под картой с причиной «вызывает» или «импортирует». На дальнем уровне отметка стоит на папке.
- [ ] Подпись: вызовы через интерфейсы и между языками не видны. Предел — «показаны первые 300».
- [ ] Тесты: «the words are may touch, never touches»; «settled edits take the marks away»; «a changed set of edits asks again»; «the limit is said»; «marks and the turn on the map do not overlap in meaning».

### Task 29: Стадия «Проверка»

**Файлы:** создать `ui/web/src/63-stage-verify.js`, `ui/web/css/stage-verify.css`, `ui/web/scripts/tests/stage-verify.test.mjs`; изменить `63-stages.js`, `63-stage-parts.js`.

- [ ] Между «Работой» и «Правками», только когда правки ждут и есть что запускать. Сама не начинается. Кнопка — список команд — запуск — «Собирается, тесты 412 из 412» или первая ошибка с переходом к строке и «Исправить» (текст в поле ввода, отправляет человек).
- [ ] Принять правки можно в любой момент: проверка советует, а не запирает. Правки изменились — «проверено до последних изменений».
- [ ] Тесты: «the check never starts by itself»; «edits can be applied while it runs»; «a result of other edits is said to be old»; «stop ends it»; «a project without commands has no such stage»; «another chat's check is not shown here».

### Task 30: Итог хода и живая карта

**Файлы:** создать `ui/web/src/77-turn-delta.js`, `ui/web/css/turn-delta.css`, `ui/web/scripts/tests/turn-delta.test.mjs`; изменить `10-adapter-session.js`, `20-adapter-events.js`, `70-graph.js`.

- [ ] Строка под ответом: «Стало хуже: +1 круг связей», «Стало лучше: −2», отдельно «В тестах стало на 3 проверки меньше». Раскрытие — список с переходом на карту и что не сравнивалось. Нечего сказать — нет и строки.
- [ ] `project/files_changed` обновляет видимую карту и вкладку «Файлы»; невидимая обновится при показе. Без сигнала — как сейчас. Место, уровень и открытое сохраняются.
- [ ] Тесты: «the line belongs to its turn and its chat»; «it comes back after a restart»; «nothing changed says nothing»; «fewer test checks is not called worse»; «a notice refreshes the map once»; «a hidden map asks nothing»; «a check does not start a circle of notices».

### Task 31: Калибровка и завершение

- [ ] Прогнать счёт на пяти разных проектах; оценки, которые удивили, разобрать: ошибка проверки или цены. Изменённая цена — новая версия формулы.
- [ ] Записать время: проверка, итог хода, влияние — на этом проекте и на проекте больше 5 000 файлов. Итог хода дольше 30 с — `Skipped` с причиной, а не тишина.
- [ ] `CLAUDE.md` (пакеты `verify`, `rules`, `checks`), `docs/PROTOCOL.md`, `docs/architecture/modules.md`, `docs/clients-coverage.md`, `docs/CHANGELOG.md`, `ui/web/README.md`; в `orchestra check` — новый вывод.
- [ ] Все проверки CI на обеих системах; просмотр всей части отдельным субагентом.

---

## Дополнения к договору

Версию поднимает задача 23. `MinProtocolVersion`, `OpsVersion` и `ToolsVersion` эта часть не меняет.

| Имя | Что | Поля |
|---|---|---|
| `index.impact` | метод | вход `IndexImpactParams{session_id, paths[], depth}`; ответ `IndexImpactResult{available, changed[]{fqn,name,file,line,change}, files[]{path,depth,via,symbols[]}, stopped, blind[]}` |
| `project.verify` | метод | вход `ProjectVerifyParams{session_id, what[], plan, key}`; ответ `ProjectVerifyResult{available, why, commands[]{kind,text,dir,source,script[]}, key, trusted, state, pending_key, items[]{kind,state,exit_code,duration_ms,passed,failed,skipped,diagnostics[],failures[]}}`; `state`: `plan`, `passed`, `failed`, `stale_plan`, `busy`, `unavailable`, `cancelled` |
| `project.history` | метод | вход `ProjectHistoryParams{session_id, limit}`; ответ `ProjectHistoryResult{turns[]}` |
| `project.accept` | поле | `decision`: `meant` (пусто — оно же), `confirmed`, `open` |
| `project.check` | отчёт | `fill`, `quality`, `subs_checked`, `subs_of`, `rules`, `more_checks`; у категории `capped`, `partial`, `subs_checked`, `subs_of`, `subs[]{sub, state, kind, slip, needs[], fill, quality, problems, hints, new, accepted, by_hand, counts{}, why, partial}`; у находки `sub`, `certainty`, `grave`, `by_hand`, `note`, `source`, `confirmed`; `checked` прежнего смысла |
| `project/files_changed` | уведомление | `FilesChanged{paths[], more, whole}` |
| `project/turn_delta` | уведомление | `ProjectTurnDelta{session_id, turn_id, at, added[], gone[], tests{fewer_checks,disabled[],removed[]}, checked[], unknown[], commands_on_disk, resumed, skipped}`; та же запись в `project.history` |
| `project/verify_progress` | уведомление | `VerifyProgress{session_id, key, kind, state, n, of}` |

## Надписи и новые файлы окна

| Часть | Файлы | Приставка классов | Область в `i18n.js` |
|---|---|---|---|
| Оценки | `68-state-marks.js`, `state-marks.css` | `ck-` | `ck.*`: `ck.cat.<категория>`, `ck.sub.<категория>_<имя>` — сразу все 54, `ck.state.*`, `ck.kind.<вид находки>` |
| Влияние | `76-map-impact.js`, `map-impact.css` | `mi-` | `impact.*` |
| Стадия «Проверка» | `63-stage-verify.js`, `stage-verify.css` | `sv-` | `verify.*`, `stage.verify` |
| Итог хода | `77-turn-delta.js`, `turn-delta.css` | `td-` | `delta.*` |

Вид находки без надписи показывается своим `note`: чужая проверка не обязана ждать перевода, но её задача добавляет `ck.kind.*` на двух языках. Общие файлы (`index.src.html`, список в `bundle-web.mjs`, `i18n.js`, `static/`) ведущий сводит при слиянии.

## Решено без владельца

| Вопрос | Решение | Сколько стоит изменить |
|---|---|---|
| Как считать «до хода» | Обе стороны в конце, назад возвращаются только файлы хода | Дорого: на этом стоят задачи 10 и 22 |
| Что с командой, которая сама пишет на диск | Не приписывать ходу, сказать об этом | Дёшево: другая надпись |
| Согласие на запуск | Точный список до запуска; в доверенной папке без повтора, пока список тот же | Дёшево: правило в одном месте |
| Где идёт стадия «Проверка» | В отдельной копии, которую удаляют; большой проект — без стадии | Средне |
| Запирает ли упавшая проверка принятие | Нет | Дёшево |
| Устаревший запуск в оценке | Не считается, категория не выше 8 | Дёшево: одна строка счёта |
| Цены и потолки | Таблица задачи 9 | Дёшево: новая версия формулы |
| Версия правил | Складывается из версий проверок | Дёшево |
| Условные подкатегории без определителя | Не показываются и не входят в M | Дёшево |
| «Заглушки» в отборе «Ошибки модели» | Отметка стоит, проверку приносит часть 4 | Ничего |
| Итог хода и проверки, которым нужен весь проект | Не сравниваются, названы | Средне: второй полный прогон |
| Строка агенту после перезапуска ядра | Теряется; человек видит итог из истории | Дёшево |
| Влияние правок как инструмент модели | Не делаем: место в запросе | Средне |

## Самопроверка

| Приёмка из плана этапов | Чем подтверждена |
|---|---|
| Перед принятием карта показывает, что зависит от правок; «может задеть» | `TestImpact_CallersOfARemovedFunction`, `TestIndexImpact_OfPendingEdits`, «the words are may touch, never touches» |
| Ход А сделал круг, ход Б не трогал — «хуже» только у А | `TestTurnDelta_AnotherTurnsCycleIsNotMine`, `TestTurnDelta_TwoSessionsDoNotMix` |
| Ход без кода не проверяется | `TestTurnDelta_NoCodeNoRecord`, `TestTurnDelta_AskAndPlanTurnsSayNothing` |
| Упавшая проверка не портит ход | `TestTurnDelta_AFailureLeavesTheTurnAlone`, `TestRun_APanickingCheckIsFailedAndAlone` |
| Агенту одна строка и только если хуже | `TestTurnDelta_HintOnceAndOnlyWhenWorse`, `TestTurnDelta_HintIsShortAndOneLine` |
| Сборка и тесты на правках до принятия, с согласия | `TestVerifyPending_BuildsWithTheStagedFiles`, `TestVerify_NothingRunsBeforeThePlanIsConfirmed` |
| Команды из темы «Команды» | `TestWithDoc_NeverRunsDevOrProd` и проверка с готовым этапом 3 в задаче 31 |
| Карта обновляется сама | `TestWatcher_NoticeAfterQuiet`, «a notice refreshes the map once» |
| На каждый признак — пример, где срабатывает, и где молчит | `TestChecks_FireAndStaySilent` обходит реестр |
| Три числа, раскрытие, версия правил | `TestScore_TenByOneCheckOfFiveSaysOneOfFive`, `TestRun_MoreChecksIsNotWorse`, тесты задачи 27 |
| 16 подкатегорий части 2 | Сборка: 12, 21; тесты: 11, 21; безопасность по правилам: 13–15; контракты: 18, 19; ошибки: 16, 17 |
| Отбор «Ошибки модели» | «the filter of model slips goes by the mark the core gave» |
| Строка, если проверок в тестах стало меньше | `TestTurnDelta_FewerTestChecksAreSaidAndNotScored` |
| Адрес из кусков и вызов снаружи — «проверить руками» | `TestContracts_ABuiltAddressIsByHand` |

Разбор безопасности моделью, остальные категории этапа и подкатегории 5б — в своих планах; отсюда им нужен только раздел «Как добавить проверку».
