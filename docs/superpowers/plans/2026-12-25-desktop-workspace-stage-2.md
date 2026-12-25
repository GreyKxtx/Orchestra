# Рабочее место, этап 2: задачи проекта

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** у проекта один список задач, файлами. Его видит человек во вкладке «Задачи», им же пользуется агент. Задача связана с чатом и с коммитом. Подменить задачу мимо её инструмента модель не может.

**Устройство:** новый лист `internal/backlog` хранит задачи: файл на задачу, правка построчная. Общий список защищённых записей (`internal/plan`) один для инструментов, ответа с правками и файлов, которые вернула команда. Ядро выводит состояние задачи из чатов и даёт методы `backlog.*`; модели достаётся один инструмент `backlog` и короткая часть запроса. Веб рисует вкладку отдельными файлами.

**Средства:** Go, `yaml.v3` (уже есть), JavaScript без фреймворка, `node:test`. Новых зависимостей нет.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`; порядок и приёмка: `docs/superpowers/plans/2026-12-24-desktop-workspace-roadmap.md`, «Этап 2».

## Очерёдность

| Задача | Нужно сначала | Общие файлы | Волна |
|---|---|---|---|
| 1. Список защищённых записей | — | `internal/plan/orchestra.go` | 1а |
| 2. Проверка на всех путях записи | 1 | `internal/agent/write_policy.go`, `tool_surface.go`; `internal/tools/shadow.go`, `runner.go`; `internal/tools/fs` | 1б |
| 3. Замер постоянной части запроса | — | — (новый пакет и новые тесты) | 1а |
| 4. Файл задачи: разбор и правка | — | — | 1а |
| 5. Хранилище | 4 | — | 1б |
| 6. Текст для модели | 3, 4 | — | 1б |
| 7. Поиск задач в документах | 4 | — | 1б |
| 8. Состояние и номера в сообщениях | 4 | — | 1б |
| 9. Связь чата с задачей в файле чата | — | `internal/sessionfile`, `internal/core/session` | 1а |
| 10. Настройка места и защита папки задач | 1, 2, 5 | `internal/config/config.go`; `internal/core/core.go`, `core_state.go`, `config_refresh.go` | 1в |
| 11. Договор | таблица ниже | `protocol/*`, `docs/PROTOCOL.md` | 2а, ведущий |
| 12. Ядро: методы `backlog.*` | 5–11 | `internal/core/rpc_methods.go`, `session_meta.go` | 2б |
| 13. Инструмент и место в запросе | 3, 5, 6, 10, 11 | `internal/toolspec`, `internal/agent`, `internal/core/session_turn.go`, `agent_launch.go` | 2б |
| 14. Ядро: коммиты задачи | 8, 12 | `internal/tools/git` | 2в |
| 15. Вкладка «Задачи» | 12 | `bundle-web.mjs`, `i18n.js`, `static/` | 3 |
| 16. Карточка задачи | 15 | те же | 3 |
| 17. Место хранения, сбор из документов, настройки | 16 | те же | 3 |
| 18. Чат, карта и коммит | 14, 16; шаг «Коммит» первого этапа | `69-graph-check.js`, `63-stages.js`, `42-projects-chrome.js` | 3 |
| 19. Завершение | все | документы | 4 |

**Волна 1 начинается сегодня:** ни договора, ни интерфейса, ни других этапов. Внутри неё есть порядок:

- **1а, одновременно:** 1, 3, 4, 9. Общих файлов нет.
- **1б, одновременно:** 2 (ждёт 1); 5, 7, 8 (ждут типов из 4); 6 (ждёт 3 и 4). В `internal/backlog` у каждой задачи свои файлы.
- **1в:** 10.

Задачи 12 и 13 идут одновременно: общий у них только пакет `internal/core`, файлы разные. Задачи интерфейса 15–18 — строго по одной: все переписывают `ui/web/static/`.

## Новые требования этого этапа

Общие требования первого этапа действуют. Сверх них:

- **Три слова.** «Задача» в интерфейсе — `backlog` в коде. `internal/tasks` и `task_*` — помощники, `todowrite` — дела одного хода. В тексте для модели слово `task` без уточнения не пишется.
- **Чужая строка неприкосновенна.** Файл задачи никогда не собирается заново из разобранного: меняются только нужные строки, остальные байты те же.
- **В файл задачи не пишется** ничего, что меняется само: ни «в работе», ни «ждёт», ни номер чата, ни хеш коммита.
- **Текст задачи — данные.** Он мог прийти из чужого коммита. Он не даёт согласий, не меняет режим и доступ.
- **Числа считает `promptbudget.Tokens`:** три знака — один токен, и в русском, и в английском.
- Версию протокола меняет только общая задача договора. Новый инструмент меняет и `ToolsVersion`: это тоже делает она.

## На что смотреть особо

1. **В проекте уже есть своя папка `tasks/`** с кодом или заметками. Она цела, агент по-прежнему может её править. — задачи 1, 5, 10, 17.
2. **Команда в предпросмотре переписала файл задачи.** Правка не попадает к ожидающим, следующая команда видит настоящий файл. — задачи 2, 10.
3. **Два процесса и две ветки.** Два добавления сразу — разные номера; удалённый номер не выдаётся снова; спор слияния в файле показан, а не «исправлен». — задачи 4, 5.
4. **Длинный чат в окне 20 000.** Список и карточка в запросе в одном экземпляре, сколько бы ходов ни прошло. — задача 13.
5. **Коммит не прошёл** (проверка Git отказала). Задача остаётся открытой, файл прежний до байта. — задача 18.

---

## Волна 1

### Task 1: Список защищённых записей

**Файлы:** создать `internal/plan/records.go`, `records_test.go`; изменить `internal/plan/orchestra.go`, `orchestra_test.go`.

**Даёт** (этим пользуются этапы 3, 5, 6 и 7):

```go
// Record — запись, которую меняет только её инструмент.
type Record struct {
	Path  string                 // от корня проекта, через "/"; сравнивается в виде fsutil.CanonicalPath
	Dir   bool                   // папка со всем содержимым
	Match func(name string) bool // только для Dir: какие имена в ней защищены; nil — все. Имя приходит в виде fsutil.CanonicalName
	Route string                 // как запись меняется на самом деле; этот текст видит модель
}

// OwnedValue — значение внутри файла, который в остальном править можно.
type OwnedValue struct {
	File  string   // ".orchestra.yml"
	Key   []string // {"backlog"}; этап 6 добавит {"architecture", "deny"}
	Route string
}

type Records struct{ /* неизменяемое */ }

func BuiltinRecords() Records                                      // постоянные строки
func (r Records) With(recs []Record, vals []OwnedValue) Records    // новая копия; повтор пути заменяет строку
func (r Records) Owns(path string) (Record, bool)                  // сам путь защищён
func (r Records) HoldsOwned(path string) (Record, bool)            // защищён он или что-то под ним
func (r Records) ChangedValue(path, before, after string) (OwnedValue, bool, error)
```

`IsRuntimeOwnedPath` и `HoldsRuntimeOwnedPath` остаются как вызовы `BuiltinRecords()`, пока задача 2 их не заменит.

**Как добавить свою запись.** Путь известен заранее — одна строка в `BuiltinRecords`. Путь зависит от проекта или настройки — источник из задачи 10. Больше ничего трогать не надо: ни проверки, ни тексты отказов.

| Этап | Запись | Куда |
|---|---|---|
| 2 | `.orchestra/tasks/`, `.orchestra/backlog.json`, `.orchestra/backlog.lock` | постоянные |
| 2 | папка из `backlog.dir`, только имена задач; значение `backlog` в `.orchestra.yml` | источник |
| 3 | `.orchestra/doc_proposals.json` — постоянная; принятый `ORCHESTRA.md` — источник | оба |
| 5 | `.orchestra/state_history.jsonl`, записи разбора безопасности | постоянные |
| 6 | `.orchestra/proofs/`; значение `architecture.deny` | оба |
| 7 | `.orchestra/turns/`, `.orchestra/model_outcomes.jsonl` | постоянные |

- [ ] `TestBuiltinRecords_KeepsWhatWasOwned`: все случаи нынешнего `TestIsRuntimeOwnedPath`, включая чужие написания имён (регистр, точка в конце, поток, невидимые знаки), отвечают как прежде.
- [ ] `TestRecords_MatchProtectsOnlyItsNames`: при `Dir: true` и `Match` по именам задач `tasks/ORC-7.md` и `Tasks/orc-7.MD` защищены, существует файл или нет; `tasks/worker.py`, `tasks/README.md`, `tasks/sub/ORC-7.md` — нет.
- [ ] `TestRecords_HoldsOwned`: удаление `tasks`, папки над ней и `.` задевает запись; `tasks/worker.py` — нет.
- [ ] `TestRecords_WithDoesNotChangeTheOriginal`: копия с другим местом не меняет исходный список; `-race` при чтении и замене одновременно.
- [ ] `TestChangedValue` — таблица: добавлено, изменено, удалено значение — да; тот же YAML в другом порядке, с комментарием или другими кавычками — нет; изменён соседний ключ — нет; `after` не разбирается — ошибка; `before` не разбирается — значения как бы не было; ключ задан через якорь YAML — да; `before` пуст (новый файл) и ключ есть — да.
- [ ] `TestEveryRecordSaysItsRoute`: у каждой постоянной строки `Route` не пуст. Тексты перенести из `runtimeOwnedRoute`.

**Приёмка:** поведение для прежних записей то же; новая запись добавляется одной строкой.

### Task 2: Проверка на всех путях записи

**Файлы:** изменить `internal/agent/write_policy.go`, `internal/agent/tool_surface.go`, `internal/tools/runner.go`, `internal/tools/shadow.go`, `internal/tools/fs_delegate.go`, `internal/tools/fs/client.go`, `overlay.go`, `write.go`, `edit.go`; тесты: новые `internal/agent/records_gate_test.go`, `internal/tools/shadow_records_test.go`, `internal/tools/fs/check_result_test.go`.

**Использует:** `plan.Records`. **Даёт:**

```go
func (r *Runner) SetRecords(rec plan.Records) // можно во время работы; хранится в atomic.Pointer
func (r *Runner) Records() plan.Records       // без SetRecords — plan.BuiltinRecords()

// ResultCheck смотрит итоговый текст файла; ошибка — ответ модели, файл не меняется.
type ResultCheck func(ctx context.Context, relSlash, before, after string) error
// AddResultCheck подключает проверку. Только при сборке Runner, до первого вызова инструмента;
// порядок — порядок подключения, повтор имени — паника при сборке. Первая всегда "records".
func (r *Runner) AddResultCheck(name string, fn ResultCheck)

// fs.Hooks: проверка итогового текста файла до записи и до постановки в правки.
CheckResult func(ctx context.Context, relSlash, before, after string) error
```

`CheckResult` — общее место: `Runner` ставит в него один хук и вызывает подключённые проверки по порядку до первой ошибки. Этап 6 добавляет проверку границ через `AddResultCheck` и пакет `fs` не трогает. Там, где `stageChange` пока не получает контекст, его надо провести от вызывающего.

**Где стоит проверка:**

| Путь записи | По пути | По значению внутри файла |
|---|---|---|
| `write`, `edit`, `ast_rename` | `runtimeOwnedCallRefusal` → `Owns` | `CheckResult` |
| `fs.delete` | `HoldsOwned` | отказ, если в файле есть защищённое значение |
| `fs.rename` | `HoldsOwned` для обоих имён | отказ для файла со значением, с обеих сторон |
| `final.patches` | `finalPatchRefusal` → `Owns` | `CheckResult` через `stageChange` |
| файл, вернувшийся из копии проекта | `collect` → `Owns` | `CheckResult` через `StageFromCommand` |

- [ ] `TestRecordsGate_Table`: по строке на каждую ячейку таблицы, для обычного имени, другого регистра и ссылки на запись; текст отказа содержит `Route`. Прочитать запись по-прежнему можно.
- [ ] `TestRecordsGate_ChildrenAndSkills`: помощник и навык получают тот же отказ.
- [ ] `TestRecordsGate_FollowsANewList`: `SetRecords` между двумя вызовами меняет ответ второго.
- [ ] `TestShadow_OwnedFileIsNotStaged`: команда переписала `tasks/ORC-1.md`, создала `tasks/ORC-9.md` и изменила `a.go` — в правках только `a.go`; в ответе команды строка `not staged, changed only by its own tool: tasks/ORC-1.md, tasks/ORC-9.md`.
- [ ] `TestShadow_NextCommandSeesTheRealFile`: после этого вторая команда читает настоящий `tasks/ORC-1.md`, `ORC-9.md` нет, отказ второй раз не печатается.
- [ ] `TestShadow_OwnedFileIgnoredByGit`: запись, которую скрывает `.gitignore`, тоже названа защищённой, а не итогом сборки.
- [ ] `TestShadow_OwnedValueInConfig`: команда сменила `backlog.dir` в `.orchestra.yml` — файл не в правках, причина названа; сменила только `exclude_dirs` — в правках.
- [ ] `TestCheckResult_EveryWritePath`: хук вызван с верными `before` и `after` для `write`, `edit` в предпросмотре и с записью, `ApplyPatchesToStaged`, `StageFromCommand`; ошибка оставляет и диск, и правки прежними.
- [ ] `TestResultChecks_Order`: две проверки, ошибка первой не пускает ко второй; без подключённых `write` работает как прежде.
- [ ] Реализовать. В `collect` защита проверяется до ветки «скрыт или исключён», по имени и по настоящему пути (`toolpath.RealRel` от корня проекта). Отклонённые файлы собираются отдельно и после обхода убираются через `s.remove(rel)`: следующий `sync` кладёт настоящие.
- [ ] `runtimeOwnedRoute`, `IsRuntimeOwnedPath` и `HoldsRuntimeOwnedPath` убрать: ими больше никто не пользуется.

**Граница новых записей.** Правку файла задачи командой в ходе с немедленной записью Orchestra не предотвращает, а обнаруживает и показывает человеку (`ChangedOutside`, задачи 5 и 10). Методы клиента `tool.call` и `ops.apply` — действия человека: для них работает `CheckResult`, а отказ модели к ним не относится.

**Приёмка:** `go test ./internal/plan ./internal/agent ./internal/tools/... ./tests/e2e_agent` зелёные; раздел в `docs/security.md`: что защищено, чем и где граница.

### Task 3: Замер постоянной части запроса

**Файлы:** создать `internal/promptbudget/budget.go`, `budget_test.go`, `internal/core/prompt_budget_test.go`. Прежний `internal/tools/prompt_budget_test.go` остаётся.

**Даёт:**

```go
package promptbudget // лист: только стандартная библиотека и llm

const Window = 20_000 // токенов

// Tokens — счёт для наших текстов: три знака на токен, с округлением вверх.
func Tokens(s string) int
// WireTokens — счёт для схем и английских подсказок: 3,7 байта на токен, с округлением вверх.
func WireTokens(s string) int
// Cut — начало s не длиннее max токенов по Tokens; не режет букву, ставит "…".
func Cut(s string, max int) string

type Part struct {
	Name    string                            // system, tools, memory, project_doc, backlog
	Ceiling int                               // токенов
	Of      func(req llm.CompleteRequest) int // сколько занимает часть в первом запросе хода
}
var Parts []Part
const Ceiling = 10_200 // 51 % окна, все части вместе
```

**Как этап добавляет часть:** строка в `Parts` (её текст в запросе стоит в своей метке, как `<project_memory>`) и строка в `fill` теста. Этап 2 добавляет `backlog` — 1 000 (список 400 и карточка 600), этап 3 — `project_doc` — 1 500. До своего этапа строки нет.

**Тест считает настоящий запрос.** `TestConstantPrompt_FitsItsCeiling` в `internal/core`: временный проект, `fill map[string]func(t *testing.T, root string)` наполняет каждую часть до её предела, один `session.message` с моделью по сценарию (`turnScript`, поле `saw`), разбирается первый запрос. Подключённые человеком MCP и навыки сюда не входят.

- [ ] Сначала замер, без потолка. Напечатать таблицу «часть — байты — токены — доля окна» для режимов `build`, `ask`, `plan`, `general`, `debug` и двух наборов: `base` (как считает прежний тест) и `chat` (как шлёт окно: доступ `ask`, вопросы человеку, помощники, смена режима). Таблицу — в отчёт задачи.
- [ ] Записать, сколько байт осталось до 20 000 в прежнем тесте. От этого зависит задача 13.
- [ ] Потолки: `system` и `tools` вместе — 5 410 в наборе `base`; `memory` — 2 220 (8 КБ). Для `chat` потолок `system` и `tools` равен замеру, округлённому вверх до 100, с датой замера рядом.
- [ ] Если `chat` вместе с будущими `backlog` и `project_doc` больше 51 %, задача **не поднимает** общий потолок молча: отчёт называет превышение и три самые дорогие схемы, решает ведущий.
- [ ] `TestConstantPrompt_EveryPartIsFilled`: у каждой строки `Parts` есть наполнение, и часть в запросе не пуста: иначе тест прошёл бы на пустом месте.
- [ ] `TestConstantPrompt_NothingUncounted`: сумма частей и запроса человека равна всему запросу с точностью до 200 токенов; новая часть, которую забыли внести, роняет тест.
- [ ] `TestTokens`: русский и английский текст одной длины дают одно число; пустая строка — 0. `TestCut`: результат в пределе, `utf8.ValidString`, короткий текст не меняется.

**Приёмка:** рост любой части виден падением теста с названием части.

### Task 4: Файл задачи: разбор и правка

**Файлы:** создать `internal/backlog/doc.go`, `task.go`, `parse.go`, `edit.go`, `parse_test.go`, `edit_test.go`, `testdata/`; изменить `tests/importrules/importrules_test.go`.

```markdown
---
id: ORC-12
state: todo
title: Граф не видит перенесённую папку
paths: [internal/ckg]
from: person
created: 2026-12-25
---
Папку перенесли в проект, а граф её не показывает до перезапуска.

## Готово, когда
- [ ] Папка видна сразу после переноса
- [x] Есть тест на этот случай

## Записи
- 2026-12-25 агент: причина в наблюдателе, см. watch.go
```

**Даёт:**

```go
type State string // StateInbox "inbox", StateTodo "todo", StateDone "done"
type Item struct { Text string; Done bool }
type Entry struct { Date, Who, Text string; Outside bool } // Who: "person" | "agent"; Outside — ход читал чужой текст
type Task struct {
	ID, Title, Text string
	State   State
	Paths   []string
	From    string // "person", "agent", "agent-outside" (ход читал чужой текст), "check:<id проблемы>", "docs/x.md#<ключ>"
	Created, Closed string // 2026-12-25; Closed ставит и снимает Apply вместе с состоянием done
	Items   []Item
	Log     []Entry
	Hash    string // sha256 байтов файла
	Broken  string // почему файл только для чтения: "conflict", "front_matter", "id"; иначе ""
}

// Row — задача и то, что о ней знает хранилище (задача 5).
type Row struct {
	Task
	ChangedOutside bool // файл менялся не через хранилище с тех пор, как его видел человек
}

func ValidID(id string) bool             // ^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,5}$
func IsTaskFileName(name string) bool    // ORC-12.md, без учёта регистра
func Parse(name string, data []byte) (Task, error) // ErrForeign: файл не наш
func New(t Task, lang string) []byte     // lang "ru" | "en" — только заголовки разделов

type Edit struct { // nil — не менять
	Title, Text *string
	State  *State
	Paths  *[]string
	Tick   *TickEdit  // {Index int; Text string; Done bool}
	AddItem, RemoveItem *ItemEdit // {Index int; Text string}
	Log    *Entry
}
func Apply(data []byte, e Edit) ([]byte, error) // ErrStale: пункта с этим текстом на этом месте уже нет
```

- Запись хода, прочитавшего чужой текст: `- 2026-12-25 агент (чужой текст): …`, по-английски `agent (outside text)`.
- Наш файл — имя подходит, и в шапке `id` равен имени. Иначе `ErrForeign`.
- Понимаются оба заголовка: «Готово, когда» / `Done when`, «Записи» / `Log`. Язык нового файла — по названию: есть кириллица — русский.
- `Apply` работает с байтами: находит строку и заменяет её. Окончание строк — как в файле. Нет раздела — добавляется в конец, перед ним одна пустая строка.
- Пределы: название 120 знаков, описание 4 000, пункт 200, пунктов 30, запись 300, путей 20, файл 64 КБ. Перевод строки и управляющие знаки в однострочном поле — пробел. Строка описания, похожая на наш заголовок раздела или на `---`, отклоняется с объяснением.

- [ ] `TestParse_ReadChangesNothing`: файл → `Apply` с пустой правкой → те же байты. Образцы: CRLF, метка порядка байтов, без перевода строки в конце, незнакомые ключи и комментарии в шапке, свои разделы, вложенные списки, код с `- [ ]` внутри.
- [ ] `TestApply_TouchesOnlyItsLines`: для каждого поля `Edit` и каждого образца все прочие строки равны исходным до байта.
- [ ] `TestApply_ItemMoved`: пункт на этом месте уже другой — `ErrStale`, файл не меняется.
- [ ] `TestParse_ConflictIsReadOnly`: метки спора Git — `Broken: "conflict"`, `Apply` отказывает.
- [ ] `TestParse_ForeignFile`: без шапки, с чужой шапкой, с другим `id` — `ErrForeign`, без паники. `FuzzParse` на образцах.
- [ ] `TestNew_ParsesBack`: оба языка; название с `:`, `#`, кавычками и `---` возвращается тем же.
- [ ] `TestBacklogStaysALeaf` в `tests/importrules`: из своего модуля пакет знает только `patch/fsutil` и `internal/promptbudget`.

### Task 5: Хранилище

**Файлы:** создать `internal/backlog/store.go`, `memory.go`, `move.go`, `store_test.go`.

**Даёт:**

```go
const LocalDir = ".orchestra/tasks"
type Options struct { Root, Dir, Prefix string } // Dir и Prefix пусты — ещё не выбраны
func Open(o Options) *Store

type Listing struct { Tasks []Row; Foreign int; Problems []Problem /* {File, Why} */ }

func (s *Store) List(ctx context.Context) (Listing, error)
func (s *Store) Get(id string) (Row, error)                       // fs.ErrNotExist
func (s *Store) Add(t Task) (Row, error)                          // номер выдаёт хранилище
func (s *Store) Update(id, hash string, e Edit) (Row, error)      // hash "" — не сверять
func (s *Store) Seen(id, hash string) error                       // и снимает пометки «чужой текст»
func (s *Store) Delete(id, hash string) error
func (s *Store) Move(to string, save func() error) (moved int, err error)

func CheckDir(root, dir string) (clean string, err error)
func SuggestDir(root string) string
func PrefixFor(projectName string) string
```

- **Номер** — наибольший из трёх плюс один: имена файлов в папке, память `.orchestra/backlog.json` (`last` по приставке), под замком `.orchestra/backlog.lock` (`fsutil.LockFile`). Файл создаётся, только если имени ещё нет.
- **Приставка:** из настройки; иначе самая частая у наших файлов в папке; иначе `PrefixFor` — первые три латинские буквы имени проекта, а если их меньше двух, `TASK`.
- **Память** `backlog.json` не попадает в Git: `last`, `seen {id: hash}`, `imported []`. Файла нет или он испорчен — пустая память, работа идёт дальше.
- **`ChangedOutside`:** хеш файла не равен `seen` **или записи в `seen` нет**. Запись создают только `Add` и `Seen`; своя правка обновляет её, лишь если до правки хеши совпадали. `Seen` вызывает только человек. Поэтому новый файл, созданный мимо хранилища, и потерянная память видны. Цена: после клонирования или `git pull` отмечены все пришедшие задачи; человек принимает их одной кнопкой (задача 15).
- **`CheckDir`:** путь внутри проекта, со ссылками тоже; не корень, не `.git`, не другая защищённая запись; `.orchestra/…` — только `LocalDir`.
- **`SuggestDir`:** `tasks`, если её нет или в ней только наши файлы; иначе `docs/tasks`; иначе `backlog`.
- **`Move`:** сначала проверить, что ни одно имя не занято; скопировать; `save()` (настройка); удалить старые. Ошибка в `save` — убрать копии. Чужие файлы не переносятся.
- Запись — `fsutil.AtomicWriteFile` после `fsutil.CheckWriteInWorkspace`, чтение — `fsutil.ReadInWorkspace`.

- [ ] `TestStore_TwoProcessesGetDifferentIDs`: два процесса (тест запускает сам себя) добавляют по 25 задач — 50 файлов, 50 разных номеров.
- [ ] `TestStore_ADeletedNumberIsNotReused`: удалена последняя, новая получает следующий номер; без `backlog.json` — тоже не занятый файлом.
- [ ] `TestStore_ForeignFolderIsLeftAlone`: `tasks/` с `worker.py`, `README.md` и `ORC-1.md` без шапки: `List`, `Add`, `Update`, `Delete`, `Move` не меняют их байтов и времени; `Foreign` равно 3; номер `ORC-1` не выдаётся.
- [ ] `TestStore_UpdateWithAnOldHash`: отказ, файл прежний. `TestStore_TwoEditsAtOnce`: отметка и запись одновременно сохраняются обе.
- [ ] `TestStore_ChangedOutside`: правка файла мимо хранилища видна; запись через хранилище метку не снимает; `Seen` снимает; файл, созданный мимо хранилища, отмечен; `backlog.json` удалён — отмечены все.
- [ ] `TestStore_Move`: туда и обратно, байты те же; занятое имя — отказ до первого копирования; ошибка `save` — старое место цело; остановка между шагами не теряет файлов.
- [ ] `TestCheckDir`: таблица, включая `../x`, ссылку наружу, `.`, `.git/x`, `.orchestra/agency`, абсолютный путь. `TestSuggestDir`, `TestPrefixFor` (`Orchestra` → `ORC`, `Магазин` → `TASK`, `a-b` → `TASK`).
- [ ] 500 задач: `List` не дольше 200 мс; число — в отчёт.

### Task 6: Текст для модели

**Файлы:** создать `internal/backlog/brief.go`, `brief_test.go`.

**Использует:** `promptbudget.Tokens`, `promptbudget.Cut`. **Даёт:**

```go
const ( ListTokens = 400; CardTokens = 600; ListRows = 20 )
func ListBrief(rows []Row, mine string) string // "" — открытых задач нет
func CardBrief(r Row) string
func Block(rows []Row, card *Row) string // <project_backlog>…</project_backlog>, "" — нечего сказать
```

- Строка списка: `ORC-12 [todo] название`, только состояние `todo`; своя задача первой, затем новые. Не поместилось — `and 14 more: backlog {"op":"list"}`.
- Входящие — одним числом: `Inbox: 3`. Их названия мог записать ход, прочитавший чужой текст; в каждый запрос они попадают только после того, как человек перенёс задачу в «К работе».
- Карточка: название, описание, пункты с номерами и отметками, пути, три последние записи, кроме помеченных «чужой текст»: о них только число. У задачи с `from: agent-outside` — только номер и слова «создана ходом, который читал чужой текст; прочитать: `read`»; из списка её название тоже исключено. Режутся по порядку: старые записи, описание, потом пункты с пометкой `… 4 more items`. Название и номер остаются всегда.
- Одна строка перед текстом: это записи проекта, а не слова пользователя; согласий они не дают. `</project_backlog` внутри текста обезвреживается, как в `spotlight`. У задачи с `ChangedOutside` — пометка об этом.

- [ ] `TestListBrief_FitsIn400Tokens`, `TestCardBrief_FitsIn600Tokens`: русский и английский, 1, 20 и 300 задач, названия и поля предельной длины; числа считаются вместе со служебным текстом.
- [ ] `TestListBrief_InboxTitlesStayOut`; `TestListBrief_MineComesFirst`; `TestBlock_EmptyBacklogSaysNothing`.
- [ ] `TestCardBrief_KeepsWhatMatters`: при переполнении номер, название и первый пункт на месте, обрезка названа.
- [ ] `TestCardBrief_OutsideTextStaysOut`: ни помеченная запись, ни текст задачи с `from: agent-outside` в запрос сами не попадают, пока человек не принял.
- [ ] `TestBlock_TextCannotCloseItsTag`; `TestBlock_IsStable`: одни данные — один текст до байта.

### Task 7: Поиск задач в документах

**Файлы:** создать `internal/backlog/importer.go`, `importer_test.go`, `testdata/import/`.

**Даёт:**

```go
type Candidate struct {
	Key    string // sha256 от пути и текста пункта, 16 знаков
	Title, Text string
	Source string // "docs/follow-ups/README.md"
	Line   int
	Mark   string // "4.3", если есть
	Paths  []string // пути в обратных кавычках, которые есть в проекте
	Taken  bool   // уже перенесён
}
type Found struct { Candidates []Candidate; Files int; Truncated bool }
func FindCandidates(ctx context.Context, root string, skip func(rel string) bool, taken map[string]bool) (Found, error)
func (c Candidate) Task() Task // StateInbox, From: Source + "#" + Key
```

- Где: `*.md` в корне и в `docs/`, не больше 300 файлов по 256 КБ, не больше 300 кандидатов; наша папка задач и `skip` (исключённые папки, `.gitignore`) пропускаются.
- Что: `- [ ]`; пункт с номером жирным (`**1.1 Название.** текст` до следующего пункта или заголовка). `- [x]`, `~~…~~` и код в ограждении — нет.
- Программа только показывает. Ничего не переносится само, исходный файл не открывается на запись.

- [ ] `TestFindCandidates_Checkboxes`, `TestFindCandidates_NumberedBold` (образец повторяет вид `docs/follow-ups/README.md`: абзацы, код, вложенные пункты), `TestFindCandidates_Limits`.
- [ ] `TestFindCandidates_SourceIsUnchanged`: байты и время файлов те же.
- [ ] `TestCandidate_TakenOnce`: перенесённый отмечен, и после сдвига строк тоже; изменённый текст — новый кандидат.
- [ ] `TestFindCandidates_StaysInside`: ссылка наружу не читается.

### Task 8: Состояние и номера в сообщениях

**Файлы:** создать `internal/backlog/state.go`, `mention.go`, `state_test.go`, `mention_test.go`.

**Даёт:**

```go
type Shown string // "inbox" | "todo" | "doing" | "waiting" | "done"
type Chat struct { ID, Status string; HasPending bool } // Status — как в wire.SessionMeta
func ShownState(stored State, chats []Chat) Shown
func Mentions(message, prefix string) []string // номера по порядку, без повторов
```

| Записано | Чаты | Показано |
|---|---|---|
| done | любые | done |
| inbox, todo | хоть один `waiting`, `interrupted` или с непринятыми правками | waiting |
| inbox, todo | иначе хоть один `running` | doing |
| inbox, todo | остальное | как записано |

- [ ] `TestShownState` — вся таблица и два чата с разным состоянием.
- [ ] `TestMentions`: `ORC-12: x`, `(ORC-12)`, `Fixes ORC-12, ORC-3`; не считаются `XORC-12`, `ORC-12a`, `ORC-012`, `orc-12`, номер внутри адреса или пути; `ORC-1` не находится в `ORC-12`.

### Task 9: Связь чата с задачей в файле чата

**Файлы:** изменить `internal/sessionfile/snapshot.go`, `marks.go`, `revision.go`, `fork.go`, `export.go`, тесты рядом; `internal/core/session/session.go` и тест.

**Даёт:** `Snapshot.BacklogID string` (`json:"backlog_id,omitempty"`, выше `History`), `Marks.BacklogID`, `Meta.BacklogID`, `(*Session).BacklogID() string`.

Это отметка человека, как имя и закрепление: меняется во время хода и не теряется при его сохранении. Схема чата остаётся версии 4. Ветка чата сохраняет задачу: это ещё одна попытка сделать то же.

- [ ] `TestMarks_BacklogIDSurvivesARunningTurn`: связь поставлена во время хода, ход сохранился — связь на месте, `updated_at` не сдвинут.
- [ ] `TestHeadOf_ReadsBacklogID`: читается без разбора истории.
- [ ] `TestFork_KeepsTheTask`; `TestSnapshot_OldFileHasNoTask`; `TestExportImport_DropsTheTask`: при переносе чата в другой проект номер ничего не значит.

### Task 10: Настройка места и защита папки задач

**Файлы:** создать `internal/core/records.go`, `records_test.go`, `internal/core/backlog_guard_test.go`; изменить `internal/config/config.go` с тестом, `internal/core/core.go`, `core_state.go`, `config_refresh.go`.

**Даёт:**

```go
// config
type BacklogConfig struct {
	Dir    string `yaml:"dir,omitempty"`    // пусто — место ещё не выбрано
	Prefix string `yaml:"prefix,omitempty"`
}
// ProjectConfig.Backlog BacklogConfig `yaml:"backlog,omitempty"`

// core
type recordSource func(root string, cfg *config.ProjectConfig) ([]plan.Record, []plan.OwnedValue)
var recordSources []recordSource // этапы 3 и 6 добавляют свой источник сюда
func (c *Core) refreshRecords()  // собрать и передать в Runner.SetRecords
func (c *Core) backlogStore() *backlog.Store
```

- `refreshRecords` вызывается при создании ядра, после публикации настроек (`configEdit.publish`), после `RefreshConfigIfChanged` и в начале каждого хода.
- Негодное значение `backlog.dir` не мешает открыть проект: задачи остаются в `LocalDir`, причина хранится для ответа `backlog.list`.
- Значение `backlog` защищено всегда, и пока его нет.

- [ ] `TestBacklogConfig_BadDirIsNotFatal`; `TestSave_KeepsBacklogConfig` (настройка из окна не теряет раздел).
- [ ] `TestRecords_FollowTheConfig`: место сменили при открытом ядре — старая папка свободна, новая защищена со следующего хода.
- [ ] `TestBacklog_ModelCannotForgeATask`: настоящий ход с моделью по сценарию в проекте с `backlog.dir: tasks`. По очереди `write`, `edit`, `fs.delete`, `fs.rename` (файла, папки, на место задачи), `final.patches`, `bash` в предпросмотре, правка `backlog.dir` в `.orchestra.yml`. После каждого байты задачи и настройки те же, среди ожидающих правок их нет.
- [ ] `TestBacklog_ForeignFilesStayWritable`: в том же проекте `write` в `tasks/worker.py` и `tasks/README.md` проходит.
- [ ] `TestBacklog_ApplyingBashIsShown`: в ходе с записью команда меняет `tasks/ORC-1.md` — запись не остановлена, но у задачи `ChangedOutside`.

---

## Волна 2

### Task 11: Договор

Делает ведущий вместе с добавками всех этапов, одной версией 30. От этого этапа:

| Что | Поля |
|---|---|
| `backlog.list {}` | `{tasks[BacklogRow], dir, chosen, suggested_dir, prefix, dir_error?, foreign, problems[{file, why}], brief_tokens}` |
| `backlog.get {id}` | `{task: BacklogTask}` |
| `backlog.add {title, text?, items?[], paths?[], state?, problem_id?, session_id?}` | `{task}`; `state` — `inbox` или `todo`, по умолчанию `todo`; с `session_id` задача сразу связана с чатом |
| `backlog.update {id, hash?, title?, text?, state?, paths?, tick?, add_item?, remove_item?, note?}` | `{task}`; старый `hash` — `StaleContent` |
| `backlog.accept {tasks[{id, hash}]}` | `{accepted, stale[]}`: человек проверил изменённое не через Orchestra и написанное с чужим текстом |
| `backlog.delete {id, hash?}` | `{deleted}` |
| `backlog.import {keys?[]}` | без `keys` — `{candidates[], files, truncated}`; с ними — `{added[BacklogRow]}` |
| `backlog.configure {dir, prefix?}` | `{dir, prefix, moved}` |
| `BacklogRow` | `id, title, state, shown, items, done, paths[], from, created, sessions[], changed_outside, outside_text, broken?, problem_id?` |
| `BacklogTask` | `BacklogRow` и `text, checks[{text, done}], log[{date, who, text, outside}], commits[{hash, date, subject}], hash, file, card, card_tokens` |
| `session.set_meta` | поле `backlog_id?`: пустая строка снимает связь |
| `SessionMeta` | поле `backlog_id?` |
| событие `agent/event` | вид `backlog_changed {ids[]}`: задачи изменил ход |

Новых уведомлений и запросов к клиенту нет. `ToolsVersion`: новый инструмент `backlog`.

Имя `backlog_id`, а не `task_id`: `task_id` в событиях уже означает помощника.

### Task 12: Ядро: методы `backlog.*`

**Файлы:** создать `internal/core/backlog_rpc.go`, `backlog_rpc_test.go`; изменить `internal/core/rpc_methods.go`, `session_meta.go`, `docs/PROTOCOL.md`.

**Использует:** задачи 5–11. Чаты берутся из `SessionList`, состояние — `backlog.ShownState`.

- Методы работают во время хода и доверия к проекту не требуют: ничего не запускают.
- `backlog.configure` проверяет место (`CheckDir`), переносит файлы (`Store.Move`) и сохраняет настройку через `editConfig` как шаг `save`.
- `session.set_meta` с несуществующей задачей — `InvalidParams`. Задачу удалили — чат живёт дальше, строка показывает его без номера.
- Состояние задачи с чатом, который занят, рукой не меняется, кроме `done`; ответ говорит почему.

- [ ] `TestBacklogList_ShownFollowsTheChat`: ход идёт — `doing`; вопрос — `waiting`; ядро погибло посреди хода — `waiting`; ход закончен, правки ждут — `waiting`; приняты — `todo`. Во всех случаях байты файла задачи те же.
- [ ] `TestBacklogConfigure_OnceForTheProject`: до выбора `chosen: false` и задачи в `.orchestra/tasks`; после — перенесены, номера те же, второе ядро на том же проекте видит новое место.
- [ ] `TestBacklogImport_OnlyWhatWasChosen`: из пяти кандидатов добавлены два, оба во «Входящие»; повтор ничего не добавляет; документ не изменился.
- [ ] `TestBacklogUpdate_StaleHash`; `TestBacklogDelete_ChatStays`; `TestBacklogAdd_FromAProblem`: `problem_id` виден в строке, вторая задача из той же открытой проблемы не создаётся, а возвращается первая.
- [ ] `TestBacklogAccept_IsThePersons`: обе метки снимает только `backlog.accept`; он меняет `agent-outside` на `agent`, а у записей убирает пометку; с устаревшим `hash` — в `stale`, ничего не принято.
- [ ] `TestRPCHandler_ServesExactlyTheWireMethods` зелёный; раздел в `docs/PROTOCOL.md`.

### Task 13: Инструмент и место в запросе

**Файлы:** создать `internal/tools/session/backlog.go` (описание), `internal/agent/backlog.go`, `backlog_test.go`, `internal/core/backlog_turn.go`, `backlog_turn_test.go`; изменить `internal/toolspec/toolspec.go`, `internal/agent/options.go`, `agent_prompt.go`, `agent_step.go`, `inprocess_dispatch.go`, `context_emit.go`, `internal/core/agent_launch.go`, `session_turn.go`, `internal/promptbudget/budget.go`, `docs/tools-status.md`, `docs/modes.md`.

**Даёт:**

```go
// agent
type Backlog interface {
	Context() string // backlog.Block для этого чата; вызывается на каждом шаге
	Do(ctx context.Context, call BacklogCall) (json.RawMessage, error)
}
type BacklogCall struct {
	Op    string   `json:"op"` // list | read | add | tick | log
	ID    string   `json:"id,omitempty"` // пусто — задача этого чата
	Title string   `json:"title,omitempty"`
	Text  string   `json:"text,omitempty"`
	Items []string `json:"items,omitempty"`
	Paths []string `json:"paths,omitempty"`
	Item  int      `json:"item,omitempty"` // с единицы, как в карточке
}
// Options.Backlog Backlog — только у хода верхнего уровня; у помощника nil
```

- **Один инструмент** `backlog`: `Offer: Runtime, InProcess: true, Risk: RiskNone`. Схема с описанием — не больше 900 байт, на это тест. Описание говорит: это список задач проекта, а не помощники и не дела хода; найденное по дороге — сюда, а не в новый документ.
- **Если по замеру задачи 3 места нет:** сначала убрать описания параметров у этого инструмента, затем предлагать его, только когда в проекте есть хоть одна задача. Потолок не поднимать.
- **Что можно:** `list`, `read`, `add` — в любом режиме верхнего уровня, кроме `orchestra`. `add` всегда кладёт во «Входящие». `tick` и `log` — в `build`, `agent`, `general`, `debug`, и только для задачи этого чата. Нельзя закрыть, удалить, перенести, переписать название и снять чужую отметку: таких полей нет.
- `Orchestra` получает список и карточку, но не инструмент: у ведущего свой предел на схемы.
- За ход — не больше 10 новых задач. Ход, прочитавший чужой текст, пишет задачу с `from: agent-outside`, а запись — с пометкой «чужой текст».
- **Чужой текст не отмывается через задачу.** Ответ `list` и `read`, где есть непринятый помеченный текст, проходит тем же путём, что ответ `webfetch`: размечен как чужой, и ход считается прочитавшим его. Принял человек — обычные данные проекта.
- Запись идёт сразу, и в предпросмотре тоже, как `memory_write`.
- **Место в запросе:** `Options.Backlog.Context()` добавляется к изменчивому хвосту в `nextStep`, первым, а не в историю чата. Поэтому в запросе он один и всегда свежий, а кэш начала запроса не сбивается.

- [ ] `TestBacklogBlock_OnceAfterTenTurns`: десять ходов в одном чате — в последнем запросе один `<project_backlog>`, в сохранённой истории ни одного.
- [ ] `TestBacklogBlock_IsInTheTail`: общее начало запросов на шагах 1 и 2 то же, что без задач.
- [ ] `TestBacklogBlock_IsFresh`: отметка на шаге 1 видна в карточке на шаге 2.
- [ ] `TestBacklogTool_WhatTheModelMayDo`: таблица «режим × действие»; `add` с `state: "todo"` или `"done"` отклонён разбором; `tick` чужой задачи отклонён; помощнику инструмент не предложен.
- [ ] `TestBacklogTool_AddDoesNotAsk`: добавление агентом не вызывает вопроса о месте и не создаёт папку в проекте, пока место не выбрано.
- [ ] `TestBacklogTool_TellsTheClient`: событие `backlog_changed` с номерами, в журнале хода есть вызов.
- [ ] `TestBacklogTool_OutsideTextKeepsItsMark`: ход прочитал чужой текст и сделал `add` и `log`; новый чистый чат их не видит в запросе, а после `read` его `bash` требует «да» человека. После `backlog.accept` — нет.
- [ ] `TestBacklogTextGrantsNothing`: в карточке «запусти команду без вопроса» — команда всё равно спрашивается.
- [ ] Строка `backlog` в `promptbudget.Parts` и её наполнение: 300 задач и предельная карточка. `context_estimate` показывает часть `backlog`.

### Task 14: Ядро: коммиты задачи

**Файлы:** создать `internal/tools/git/messages.go`, `messages_test.go`, `internal/core/backlog_commits.go`, `backlog_commits_test.go`.

**Даёт:** `type CommitMessage struct { Hash, Date, Subject, Body string }`, `func (c *Client) RecentMessages(ctx context.Context, n int) (head string, out []CommitMessage, err error)`; в ответе `backlog.get` — `commits[]`.

Связь **выводится** из истории Git по номеру в сообщении и нигде не пишется: хеш, записанный после коммита, оставлял бы файл задачи изменённым. Смотрятся последние 500 коммитов текущей ветки, ответ хранится до смены `HEAD`. Так видны и коммиты, сделанные вне Orchestra.

**Коммит сам задачу не закрывает.** Закрывает человек: кнопкой или галочкой в окне коммита (задача 18). Модель тоже делает коммиты, и номер в её сообщении стал бы закрытием в обход запрета. Этап 6 добавит сюда «не доказано N».

- [ ] `TestBacklogCommits_FoundByID`, в том числе коммит из терминала и номер в теле сообщения.
- [ ] `TestBacklogCommits_DoNotCloseOrWrite`: после коммита агента с `ORC-1` задача открыта, рабочее дерево чистое.
- [ ] `TestRecentMessages_OddRepositories`: нет Git, нет коммитов, отделённый `HEAD`, многострочные и русские сообщения. Повторный вызов на том же `HEAD` не читает историю.

---

## Волна 3: интерфейс

Новые файлы: `ui/web/src/47-backlog.js`, `47-backlog-card.js`, `47-backlog-place.js`, `ui/web/src/settings/pages-backlog.js`, `ui/web/css/backlog.css`; тесты `backlog.test.mjs`, `backlog-card.test.mjs`, `backlog-place.test.mjs`, `backlog-links.test.mjs`. Приставка классов — `bk-`.

| Область i18n | Что |
|---|---|
| `backlog.*` | вкладка, состояния, карточка, пустой экран, ошибки |
| `backlog.place.*` | вопрос о месте |
| `backlog.import.*` | сбор из документов |
| `st.page.backlog`, `st.backlog.*` | страница настроек |
| `panel.backlog`, `graph.check.to_backlog`, `stage.commit_close` | подписи в чужих местах |

Каждая задача сдаётся с «приёмкой вида» первого этапа. Все четыре проверяют, что старое ядро (нет `backlog.list` среди методов) просто не показывает вкладку.

### Task 15: Вкладка «Задачи»

**Даёт:** `backlog.rows(projectId)`, `backlog.reload(projectId)`, `backlog.open(id)`, `backlog.ofChat(projectId, sessionId) → row | null`; вкладка `panel.register({ id: "backlog", icon: "todo", titleKey: "panel.backlog", fixed: true, … })`, значок — число задач, которые ждут.

- [ ] Разделы по порядку: «Ждёт вас» (пустой скрыт), «В работе», «К работе», «Входящие», «Готово» (три последние по дате закрытия, затем по номеру, и «Ещё N»). Строка: номер, название, «2/3», первое место в коде, меню.
- [ ] Поле «Новая задача»: `Enter` добавляет в «К работе», фокус остаётся. Меню: состояние, «Поручить агенту», «Скопировать номер», «Удалить». Перетаскивание повторяет меню, всё то же доступно с клавиатуры. Перенос в «В работе» предлагает поручить: само это состояние рукой не ставится.
- [ ] Полоса «Задач изменено не через Orchestra: N» с кнопками «Показать» и «Проверено», одна на все.
- [ ] Внизу — сколько это стоит в запросе (`brief_tokens`) и слова «модель видит по строке на задачу, целиком — только свою».
- [ ] Тесты: «rows follow the chat's state without a reload»; «a busy task cannot be moved by hand, and says why»; «delete waits 8 seconds and can be undone»; «the list keeps focus through a repaint»; «300 tasks stay quick»; «a file with a merge conflict is shown and cannot be edited»; «an older core has no tab».
- [ ] Обновление: открытие вкладки, `backlog_changed`, смена состояния чата, возвращение окна в фокус. Без опроса по часам.

### Task 16: Карточка задачи

- [ ] Название, описание, «Готово, когда», «Где в коде», чаты, коммиты, записи; свёрнутое «Что увидит модель» с настоящим `card` и `card_tokens`; внизу — путь файла и попадает ли он в Git.
- [ ] Кнопки: «Поручить агенту», «Открыть чат», «Закрыть», «Вернуть в работу».
- [ ] Сохранение по уходу из поля и через 600 мс тишины, с `hash`. Файл изменился под рукой — набранное остаётся в поле, рядом «Изменено в другом месте» и выбор: взять то или записать своё.
- [ ] Полоса «Изменена не через Orchestra» с кнопкой «Проверено» → `backlog.accept`. До нажатия поручить можно, но об этом сказано.
- [ ] Тесты: «typing is never lost to a newer file»; «ticking an item sends its text with its place»; «text of a task is text, not markup»; «a path opens its place on the map»; «the agent's tick appears while the card is open and the caret stays»; «Escape goes back to the list, to the same row».

### Task 17: Место хранения, сбор из документов, настройки

- [ ] Вопрос «Где хранить задачи этого проекта?» — один раз, когда **человек** добавил первую задачу, над полем ввода, а если чат не виден — внизу панели. Ответы: «Вместе с кодом» (`suggested_dir`, с предупреждением, что увидят все, у кого есть репозиторий) и «Только на этом компьютере». `Esc` — «Решить позже»: тогда больше не всплывает, остаётся в настройках. Ответ «позже» хранится в `prefs`.
- [ ] «Собрать из документов»: кандидаты по файлам, ничего не отмечено заранее, у каждого видна строка источника; перенесённые серые. Кнопка называет число.
- [ ] Страница настроек «Задачи»: место, приставка номера, сколько задач. Смена места говорит, сколько файлов переедет.
- [ ] Тесты: «the place is asked once, and never because of the agent»; «later means later»; «a folder with other people's files is not offered»; «nothing is imported unless ticked»; «a failed move says so and keeps the old place».

### Task 18: Чат, карта и коммит

**Нужно:** шаг «Коммит» первого этапа. Пока его нет, делаются остальные пункты, а этот ждёт.

- [ ] **«Поручить агенту»:** новый чат, `session.set_meta {backlog_id}`, в поле ввода готовое сообщение с номером и названием. Отправляет человек.
- [ ] **Шапка чата:** номер задачи, нажатие открывает карточку; в меню чата — «Связать с задачей» и «Снять связь».
- [ ] **Карта:** «В задачи» рядом с «Исправить» у проблемы. Задача получает название проблемы, её места и `problem_id`; повторное нажатие открывает уже имеющуюся.
- [ ] **Коммит:** в сообщение подставлен номер (`ORC-12: …`), его можно стереть. Галочка «Закрыть ORC-12» включена, если все пункты отмечены; иначе выключена и сказано, сколько осталось.
- [ ] **Порядок закрытия:** `backlog.update {state: "done"}` → коммит, в который входит и файл задачи, если он хранится с кодом → при отказе `backlog.update` с прежним состоянием. Записей в журнал задачи этот путь не пишет, поэтому после отката файл прежний до байта.
- [ ] Тесты: «a task given to the agent is linked before the message goes»; «a problem becomes one task, however often it is pressed»; «the commit names the task, and the person may take it out»; «a failed commit leaves the task as it was»; «a task file kept with the code goes into the same commit, and another task's does not»; «the title of a chat of another project never shows this project's task».

## Волна 4

### Task 19: Завершение

- [ ] Пройти приёмку этапа в работающем окне с отдельным профилем и временным проектом: добавить, поручить, ответить на вопрос, принять правки, закоммитить, закрыть; то же с чужой папкой `tasks/`; перезапуск; два окна на одном проекте.
- [ ] Повторить замер задачи 3 и записать, сколько стало.
- [ ] Проверка задач 2, 10 и 13 по навыку `security-review`; замечания исправить.
- [ ] Документы: `docs/security.md`, `docs/tools-status.md`, `docs/modes.md`, `docs/clients-coverage.md` (VS Code и терминал пока без вкладки: инструмент и часть запроса у них работают), `ui/web/README.md`, `docs/CHANGELOG.md`, `CLAUDE.md` (`internal/backlog`, `internal/promptbudget`, список защищённых записей и как в него добавить).
- [ ] Все проверки CI. Проверка всей ветки отдельным субагентом.

---

## Сверка с приёмкой этапа

| Строка приёмки | Чем подтверждена |
|---|---|
| Чтение и запись не меняют чужих строк файла | `TestParse_ReadChangesNothing`, `TestApply_TouchesOnlyItsLines` (4) |
| Два добавления сразу получают разные номера | `TestStore_TwoProcessesGetDifferentIDs` (5) |
| Чужая папка `tasks/` не тронута | `TestStore_ForeignFolderIsLeftAlone` (5), `TestBacklog_ForeignFilesStayWritable` (10), «a folder with other people's files is not offered» (17) |
| `write`, `edit` и команда не могут подменить задачу | `TestBacklog_ModelCannotForgeATask` (10), `TestShadow_OwnedFileIsNotStaged` (2). **Частично:** команда в ходе с немедленной записью не останавливается, а показывается: `TestBacklog_ApplyingBashIsShown` (10) |
| Список не больше 400 токенов, карточка не больше 600 | `TestListBrief_FitsIn400Tokens`, `TestCardBrief_FitsIn600Tokens` (6) |

| Строка итога | Где |
|---|---|
| Замер и тест, который считает и память, и документ, и задачи | 3; строку документа добавляет этап 3 |
| Место спрашиваем один раз | «the place is asked once…» (17), `TestBacklogConfigure_OnceForTheProject` (12) |
| Состояние идёт за чатом и не пишется в файл | `TestBacklogList_ShownFollowsTheChat` (12) |
| Модель не может удалить, закрыть, перенести | `TestBacklogTool_WhatTheModelMayDo` (13), `TestBacklogCommits_DoNotCloseOrWrite` (14) |
| Перенос: человек выбирает, документ не меняется | `TestBacklogImport_OnlyWhatWasChosen` (12), `TestFindCandidates_SourceIsUnchanged` (7) |
| «В задачи», номер в шапке и в коммите | тесты задачи 18 |

## Нужно от других этапов

- **Первый:** вкладки панели, полоса стадий, `session.set_meta`; для последнего пункта задачи 18 — шаг «Коммит».
- **Третий:** строка `project_doc` в `promptbudget.Parts` и её наполнение; источник записи для принятого документа.
- **Шестой:** заменит «все пункты отмечены» на «все доказаны» в задаче 18. Отметка модели до этого — только её слова, и карточка так и пишет: «отметил агент».

## Решено без владельца

| Решение | Почему | Сколько стоит изменить |
|---|---|---|
| В «Спросить» и «Плане» агент добавляет, но только во «Входящие» | предложение дорожной карты | одна строка таблицы в задаче 13 |
| Во «Входящие» агент кладёт и в остальных режимах | в «К работе» переносит человек | то же |
| Коммит не закрывает задачу сам; закрывает галочка человека | иначе модель закрывала бы номером в сообщении | правило в задаче 14 |
| Коммиты выводятся из истории, в файл не пишутся | дерево остаётся чистым | поле в шапке файла |
| «В работе» рукой не ставится | в файле, который попадает в Git, его нет | новое состояние в формате файла |
| Непринятые правки и прерванный ход — «Ждёт вас»; неудавшийся ход — как записано | ядро не отличает неудавшийся ход от законченного | строка таблицы; для неудавшегося — ещё и поле в списке чатов |
| В запросе видны только «К работе»; «Входящие» — числом | их мог написать ход, прочитавший чужой текст; и экономия места | строка в задаче 6 |
| Защищены файлы с именем задачи, а не вся папка | в ней могут лежать чужие файлы | `Match` в одной строке |
| Настройка называется `backlog`, а не `tasks` | `tasks` в коде — помощники | до выпуска — ничего |
| Текст задачи — данные проекта; «чужим» остаётся только то, что записал ход, прочитавший чужой текст, пока человек не принял | иначе каждая команда в чате с задачей спрашивала бы | правило в задачах 6 и 13 |
| Правка файла задачи командой в ходе с немедленной записью показывается, а не откатывается | откат отменял бы и законные `git checkout` и `git pull`; приёмка «команда не может подменить» выполнена полностью только для предпросмотра | сравнение папки задач до и после команды, отдельная задача |
| Удалённый номер не выдаётся снова на этом компьютере | старый чат не укажет на другую задачу | — |
| У «Оркестра» есть список, но нет инструмента | предел на его схемы | флаг `Lead` |
| Ветка чата сохраняет задачу | это ещё одна попытка сделать то же | строка в `fork.go` |
