# Рабочее место, этапы 6 и 7: доказательства, границы, возврат, модель по опыту, проба голоса

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** пункт приёмки закрывает только проверка, которую запустило ядро; запрещённая человеком связь между папками не появляется; возврат к сообщению возвращает и файлы, ничего чужого не затирая; рядом с моделью видно, сколько её правок принято в этом проекте; про голос известно достаточно, чтобы решить, делать ли его.

**Устройство:** четыре независимые части и одна проба. Каждая часть — самостоятельный пакет с собственными тестами (`internal/arch`, `internal/turnstore`, `internal/modelstats`, `internal/proof`), который потом подключается к ядру в немногих названных местах, а затем получает методы и вид.

**Средства:** Go, SQLite графа кода, JavaScript без фреймворка, `node:test`. Новых зависимостей в продукте нет. Проба голоса живёт вне продукта.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`, счёт — `docs/superpowers/specs/2026-12-24-project-quality-design.md`, порядок этапов — `docs/superpowers/plans/2026-12-24-desktop-workspace-roadmap.md`.

## Очерёдность

| Задача | Нужно сначала | Общие файлы | Волна |
|---|---|---|---|
| 1. Граница как правило проверки | — | `internal/arch/arch.go`, `internal/projectcheck/*` (с этапом 5) | 1 |
| 2. Граница в настройках | — | `internal/config/config.go`, `user_policy.go` | 1 |
| 3. Импорты ещё не записанного текста | — | нет: новый файл в `internal/ckg` | 1 |
| 4. Журнал изменений хода | — | нет: новый пакет | 1 |
| 5. Список, возврат и отмена | 4 | нет: тот же новый пакет | 1 |
| 6. Счёт правок модели | — | нет: новый пакет | 1 |
| 7. Доказательство как данные | — | нет: новый пакет | 1 |
| 8. Голос: микрофон и стенд | — | нет: вне продукта | 1 |
| 9. Одни правила у всех, кто проверяет | 1, 2 | `internal/tools/runner.go`, `internal/core/core.go` | 2 |
| 10. Отказ новой запрещённой связи | 3, 9 | `internal/tools/fs/*`, `internal/tools/shadow.go` | 2 |
| 11. Границу снимает только человек | 2, 10 | `internal/tools/fs/*`, `internal/core/session_turn.go` | 2 |
| 12. Запись каждого изменения на диске | 4, 11 | `internal/tools/fs/*`, `internal/tools/turn.go`, `internal/app/child.go` | 2 |
| 13. Возврат в ядре | 5, 12 | `internal/core/session_rewind.go`, `session_turn.go`, `session_pending.go` | 2 |
| 14. Учёт решений о правках | 6, 13 | `internal/core/session_pending.go`, `session_turn.go` | 2 |
| 15. Голос: замер распознавания | 8, **согласие владельца на загрузку** | нет | 2 |
| 16. Методы границ, возврата и счёта | 9–14, договор 30 | `internal/core/rpc_methods.go`, `docs/PROTOCOL.md` | 3 |
| 17. Границы на карте и в документе | 16, этап 3 | `72-map-view.js`, `73-map-under.js` | 3 |
| 18. Окно возврата | 16 | `60-composer.js` | 3 |
| 19. Счёт рядом с моделью | 16 | `61-model-menu.js` | 3 |
| 20. Запуск доказательств | 7, этап 2, этап 5 (`internal/verify`), договор 30 | `internal/core/rpc_methods.go` | 3 |
| 21. Доказательства, инструмент модели и коммит | 20, этапы 2 и 3 | файлы `internal/backlog` | 3 |
| 22. Доказательства в задаче | 21 | страница задач этапа 2 | 3 |
| 23. Приёмка этапов | все | — | 3 |

**Одновременно, не трогая одних файлов:** 1, 2, 3, 4, 6, 7, 8. Задача 5 продолжает 4 и идёт после неё. Задачи 10, 11, 12 правят одни файлы `internal/tools/fs` и идут строго друг за другом; 13 и 14 — тоже. В волне 2 рядом с ними можно вести только 15. Две задачи интерфейса сразу — никогда.

**Проверка независимости.** Границы, возврат и модель по опыту действительно не ждут этапов 2, 3 и 5: правило, настройка, чтение импортов, журнал и счёт опираются на то, что уже есть. От других этапов зависят только показ в документе (этап 3), подкатегория в счёте (этап 5) и общий список защищённых записей (этап 2). Волна 2 не ждёт их данных, но правит с ними одни файлы: ведущий пускает её, когда в этих файлах никто не работает. Доказательства целиком зависят от этапов 2 и 5, поэтому сейчас начинается только их пакет данных.

## Общие требования

Требования первого этапа действуют. Новое:

- **План не поднимает версию протокола.** Все типы и методы сведены в таблицу ниже; ведущий вносит их одной задачей в версию 30.
- **Ядро называет только то, что знает.** Нет графа, нет записи, нет проверки — «не проверено» с причиной. Не «границы целы» и не «пройдено».
- **Правку из-за неизвестности не отклоняем.** Отказ даёт только найденная запрещённая связь. Недоступный граф — пометка «границы не проверены».
- **Чужое не затирается.** Любая запись при возврате сверяет хеш файла непосредственно перед заменой; запись — `fsutil.AtomicWriteFile`, путь — `fsutil.ResolveInWorkspace`.
- **Записи `.orchestra/turns/`, `.orchestra/proofs/`, `.orchestra/model_outcomes.jsonl`, `.orchestra/architecture_held.json`** меняет только ядро. Пути добавляются в список защиты этапа 2.
- **Постоянная часть запроса не растёт.** Новых инструментов модели нет; поле `proof` у инструмента этапа 2 входит в его замер. Проходит `TestStepZeroFitsASmallLocalWindow`.
- Новая подкатегория проверки имеет два примера: где срабатывает и где молчит.
- Звук, тексты и счёт не покидают компьютер и не входят в `internal/telemetry`.

## На что смотреть особо

1. **Человек правил файл между двумя ходами.** Последний хеш на диске совпадает с записью, но в середине цепочки разрыв. Возврат пропускает файл и говорит почему. — задача 5, `TestPlan_EditBetweenTurnsBreaksTheChain`.
2. **Граница обойдена не через `write`.** Правка, итоговые патчи, перенос файла, команда из копии проекта, помощник со своим слоем проходят одну проверку. — задача 10, `TestGate_EveryRouteIsChecked`.
3. **Старая связь мешает работать.** Файл, который уже нарушает границу, правится, пока не прибавляет новой связи; первая проверка после появления границы не объявляет старое новым. — задачи 1 и 10, `TestBaseline_RuleSeenFirstMakesItsFindingsKnown`, `TestGate_OldCrossingMayBeEdited`.
4. **Ядро остановилось посреди возврата.** Повтор доводит его до конца, отмена возвращает исходное; половины не остаётся незамеченной. — задача 5, `TestRestore_InterruptedCanBeRepeatedOrUndone`.
5. **Чужая команда прошла без вопроса.** Полный доступ, «всегда», правило разрешения и `exec.confirm: false` не отвечают за человека; спросить некого — «не выполнена». — задача 20, `TestVerify_GitTaskAsksEveryTime`.

## Решения, общие для задач

**Граница.** Пара папок «`from` не использует `to`». Обе — пути от корня проекта с `/`; граница действует и на вложенные папки. Если одна папка лежит внутри другой, файл относится к самой длинной подходящей. Импорты только в тестах не считаются; импорты только типов и отложенные считаются.

**Новая связь** одна для отчёта и для отказа: пара *единиц* `internal/arch` (для Go — папка пакета, для остальных — файл), которой нет в проекте на диске. Поэтому перенести строку, повторить импорт в соседнем файле того же пакета или убрать и вернуть его в одном ходе можно. При переносе файла связи сравниваются со связями на старом месте, а граница — по новому.

**Возврат.** Возвращается состояние *на начало хода*, который открыло выбранное сообщение: файлы на диске и непринятые правки. Правка принадлежит ходу, который создал эту версию, а не моменту, когда её приняли: принятое позже из оставшегося хода не отменяется.

**Задача для счёта модели** — ход, в котором человек решил судьбу хотя бы одной правки.

---

## Волна 1

### Задача 1: Граница как правило проверки

**Файлы:** создать `internal/arch/boundary.go`, `internal/arch/boundary_test.go`; изменить `internal/arch/arch.go` (поле `Rules`, строка в `Analyze`), `internal/arch/baseline.go`, `internal/projectcheck/check.go`, `score.go`, `text.go`, `brief.go`; дополнить тесты этих пакетов.

**Даёт:**

```go
const KindBoundary = "boundary"

// Boundary says From must not use To. Both are slash paths from the root.
type Boundary struct{ From, To, Why string }
func (b Boundary) ID() string // depends on From and To, never on Why

type Rules struct { Layers []string; Deny []Boundary }

func Crossed(from, to string, deny []Boundary) (Boundary, bool)

type Crossing struct { Boundary Boundary; Dep Dep }
// NewCrossings are the crossings in after whose pair of units before lacks.
func NewCrossings(before, after []Dep, deny []Boundary) []Crossing

// DepsOf turns resolved imports into dependencies of units; internal/projectcheck.
func DepsOf(links []ckg.ImportLink) []arch.Dep

// Baseline gains the boundaries it has already seen, by ID.
type Baseline struct { Findings []Known; Boundaries []string }
```

- [ ] Место файла определяет самый длинный подходящий путь, как `layerOf`; общий разбор не копировать.
- [ ] `projectcheck.DepsOf` вынимается из `gather`: единица (пакет Go или файл), тест, только тип, отложенный. Им пользуются и отчёт, и отказ задачи 10; второго такого перевода в коде нет.
- [ ] Находка: `LevelProblem`, `CriterionArch`, одна на пару единиц, `findingID(KindBoundary, from, to)`, места импортов в `Places`. Одна пара, нарушающая и слои, и границу, даёт две находки, но в счёт идёт один раз.
- [ ] `Baseline.Boundaries`: находки границы, которой в списке ещё нет, записываются известными. Так работает и граница, вписанная в файл руками, и прежний `arch_baseline.json` без этого поля. Удалённая граница уходит из списка: вернули её — снова первая встреча.
- [ ] `archMark`: счётчик `boundaries` рядом с `layer_breaks`; цена — как у слоёв. После нового счёта этапа 5 это строка его реестра, подкатегория «Границы».
- [ ] `text.go` и `brief.go`: предложение с обеими папками и причиной человека. Причина — данные: длина ограничена, переводы строк убраны.

**Тесты:**
- [ ] `TestBoundary_FiresAndStaysSilent`: `web → store` запрещена; импорт из `web/a` в `store/b` — находка; `store → web`, `webapp → store` и `web → web/x` — нет.
- [ ] `TestBoundary_NestedFolderTakesTheLongestPath`: `from: app`, `to: app/private`; `app/x → app/private/y` — находка, `app/private/y → app/private/z` — нет.
- [ ] `TestBoundary_TestImportsAreSilentTypesAreNot`.
- [ ] `TestDepsOf_IsWhatTheReportUses`: зависимости отчёта равны `DepsOf` от тех же импортов.
- [ ] `TestNewCrossings_PairOfUnits`: та же пара в другой строке не новая; другая единица за той же границей новая.
- [ ] `TestBaseline_RuleSeenFirstMakesItsFindingsKnown`: первая проверка с границей — `known`; связь, добавленная после, — `new`.
- [ ] `TestBaseline_OldFileWithoutBoundariesLoads`.
- [ ] `TestScore_PairBreakingLayerAndBoundaryCountsOnce`.

**Приёмка:** без `Deny` отчёт и прежние снимки тестов не меняются ни в одном байте. Коммит.

### Задача 2: Граница в настройках

**Файлы:** создать `internal/config/architecture.go`, `internal/config/architecture_test.go`; изменить `internal/config/config.go` (`ArchitectureConfig`, вызов в `Validate`), `internal/config/user_policy.go` (`keepDenies`, `dropKeptDenies`), `internal/config/config_keys_test.go`.

**Использует:** `loadLayers`, `readLayers`, `parseLayer`, `LocalOverlayName`.

**Даёт:**

```yaml
architecture:
  deny:
    - {from: internal/web, to: internal/store, why: "только через core"}
```

```go
type BoundaryRule struct {
    From string `yaml:"from"`
    To   string `yaml:"to"`
    Why  string `yaml:"why,omitempty"`
}
// ArchitectureConfig gains: Deny []BoundaryRule `yaml:"deny,omitempty"`

type ArchitectureDiff struct {
    Layers         bool
    Added, Removed []BoundaryRule
    Hidden         []string // boundary folders exclude_dirs would now hide
}
func (d ArchitectureDiff) Empty() bool
// DiffArchitecture compares what applies now with what would apply after next:
// file name -> new text, nil for a removed file.
func DiffArchitecture(root string, next map[string][]byte) (ArchitectureDiff, error)
```

- [ ] `Validate`: отказ для пустого пути, `.`, `..` в любом месте, абсолютного пути, буквы диска, `*`, `?`, `[`, одинаковых `from` и `to`. Повтор пары внутри одного файла — тоже отказ, а одна и та же пара в разных слоях — нет: при сложении остаётся одна, причина берётся из файла проекта. Поэтому повтор ищется в слое до сложения, а не в готовых настройках. `\` приводится к `/`, завершающий `/` убирается. Несуществующая папка — не ошибка: её могли ещё не создать.
- [ ] `why` — до 200 знаков, одна строка.
- [ ] **Слои настроек границы складывают, а не заменяют**: списки пользователя, проекта и `.orchestra.local.yml` объединяются, как `exec.deny`. Пустой список в верхнем слое ничего не снимает. `dropKeptDenies` не даёт унаследованному попасть в файл проекта при сохранении.
- [ ] `DiffArchitecture` сравнивает действующие настройки, а не строки YAML: перестановка ключей и комментарии — не изменение. Неразбираемый новый текст при существующих границах — ошибка, вызывающий читает её как «нельзя».
- [ ] Новые ключи внести в проверку ключей с объяснением: граница только запрещает, поэтому доверия не требует.

**Тесты:**
- [ ] `TestDeny_ValidationNamesTheEntry`: таблица отказов; в тексте номер записи и поле.
- [ ] `TestDeny_LayersAreUnited`: `deny: []` в локальном файле не снимает границу проекта.
- [ ] `TestDeny_SamePairInTwoLayersLoads`: одна граница, причина из файла проекта; повтор внутри файла — отказ.
- [ ] `TestDeny_SaveKeepsInheritedOutOfTheProjectFile`.
- [ ] `TestDiffArchitecture_SeesWhatApplies`: снятие, добавление, правка `layers`, удаление файла, `exclude_dirs` с папкой границы; комментарий и порядок — `Empty()`.
- [ ] `TestDiffArchitecture_BrokenYAMLIsAnError`.

**Приёмка:** проект без `architecture` загружается и сохраняется байт в байт как раньше. Коммит.

### Задача 3: Импорты ещё не записанного текста

**Файлы:** создать `internal/ckg/fileimports.go`, `internal/ckg/fileimports_test.go`. Остальные файлы пакета не менять: их правят этапы 4 и 5.

**Использует:** `(*Orchestrator).parseSource`, `importResolver`, `ImportLink`, `StagedFile`, `Store.readLock`.

**Даёт:**

```go
var ErrImportsUnavailable = errors.New("the graph cannot answer about imports now")

// FileImports parses the given texts and resolves their imports against the
// graph's files and the texts themselves.
func (o *Orchestrator) FileImports(ctx context.Context, files []StagedFile) ([]ImportLink, error)

// UnitImports are the imports the graph holds for the folder's files.
func (o *Orchestrator) UnitImports(ctx context.Context, folder string) ([]ImportLink, error)
```

- [ ] Текст берётся из аргумента, диск не читается, в граф ничего не пишется.
- [ ] Импорт пакета собственного модуля, которого ещё нет в графе, получает папку по пути модуля; для TS и JS — по относительному пути и псевдонимам `tsconfig`. Целью остаётся папка или файл внутри проекта; внешнее — пустая цель.
- [ ] Блокировки в порядке пакета: `refreshMu` → `indexMu` → соединение. Метод не вызывается под удерживаемым наложением. Обычный `readLock` не следит за `ctx`, поэтому ожидание ограничено попытками до срока `ctx`; занят или ещё строится — `ErrImportsUnavailable`.
- [ ] Язык без разбора импортов — пустой ответ с `State`, отличающим «импортов нет» от «не умеем».

**Тесты:**
- [ ] `TestFileImports_NewPackageHasItsFolder`: импорт пакета, существующего только среди переданных файлов, и пакета, которого нет нигде, дают папку.
- [ ] `TestFileImports_TypeScriptRelativeAndAlias`.
- [ ] `TestFileImports_LeavesTheGraphAlone`: таблицы до и после равны.
- [ ] `TestFileImports_GivesUpInTimeWhileTheGraphIsBuilt`: занятая блокировка и срок 50 мс — `ErrImportsUnavailable`, без зависшей горутины.
- [ ] `TestFileImports_UnknownLanguageSaysSo`.

**Приёмка:** `go test -race ./internal/ckg` зелёный; один файл на прогретом графе — не дольше 50 мс (замер в отчёте задачи). Коммит.

### Задача 4: Журнал изменений хода

**Файлы:** создать `internal/turnstore/store.go`, `blobs.go`, `prune.go` и тесты рядом.

**Использует:** `fsutil.AtomicWriteFile`, `ResolveInWorkspace`, `IsGitPath`, `ComputeSHA256`, `LockFile`.

**Даёт:**

```go
type State struct {
    Absent bool
    Hash   string
    Size   int64
    Mode   uint32
    Kept   bool   // the bytes are in the store
    Why    string // why they are not: "size", "total", "not_regular", "unreadable"
}
type Source string // "write", "delete", "rename", "accept", "ops", "rewind"
type Origin struct{ Turn, Provider, Model, Mode string; Mixed bool }
type Change struct {
    Seq           int64
    Session, Turn string
    Path          string
    Source        Source
    Before, After State
    Owner         Origin // who made After, settled when it was recorded
    At            time.Time
}
type Next struct { Path string; Absent bool; Hash string; Data []byte }
type Limits struct{ File, Total int64 } // 0 -> 8 MiB, 512 MiB

func Open(root string, lim Limits) (*Store, error)
func (s *Store) Record(ctx context.Context, session, turn string, src Source, next []Next, do func() error) error
func (s *Store) TurnStarted(session, turn string, pending []byte) error
func (s *Store) NoteVersion(session, path, hash string, o Origin) error
func (s *Store) OriginOf(session, path, hash string) (Origin, bool)
func (s *Store) NoteOutside(session, turn, kind, what string) error // "command", "commit", "sent"
func (s *Store) DropSession(session string) error
func (s *Store) Prune(keep map[string]bool) error
```

- [ ] Хранилище: `.orchestra/turns/<session>/log.jsonl` и общие тела `.orchestra/turns/blobs/<sha256>`, права 0600.
- [ ] `Record` читает **сырые байты** с диска, кладёт тело прежней версии и запись о намерении с ожидаемым хешем, вызывает `do`, затем пишет исход. Порядок обязателен: сначала тело, потом намерение, потом диск.
- [ ] **Владелец версии определяется при записи**, а не при возврате: `Record` берёт последнюю к этому мигу `NoteVersion` с этим путём и хешем, а без неё — ход, который пишет. Иначе содержимое, которое вернулось к прежнему, сменило бы владельца задним числом.
- [ ] Незавершённое намерение разбирается при открытии: диск равен `After` — состоялось; равен `Before` — не состоялось; иное — «неизвестно», и цепочка файла разорвана. `do` с ошибкой разбирается так же: часть файлов могла записаться.
- [ ] Файл больше предела, сверх общего объёма, ссылка или не обычный файл записывается без тела, с причиной. Ход из-за журнала не останавливается: сбой записи журнала делает файл невозвратимым и виден в списке.
- [ ] Путь разрешается внутри корня заново; `.git` и собственные записи `.orchestra` не журналируются.
- [ ] Тело при чтении сверяется с именем. Уборка удаляет только тела, на которые не ссылается ни один оставшийся чат.
- [ ] Хвост журнала, оборванный посреди строки, отбрасывается, остальное читается.

**Тесты:**
- [ ] `TestRecord_KeepsRawBytes`: двоичный файл и CRLF возвращаются байт в байт.
- [ ] `TestRecord_BodyAndIntentComeBeforeTheDisk`: внутри `do` тело и намерение уже на диске.
- [ ] `TestOpen_JudgesAnUnfinishedIntent`: три исхода.
- [ ] `TestRecord_OwnerIsSettledAtOnce`: ход 1 даёт B, ход 2 — C, ход 3 — снова B; первая запись остаётся за ходом 1.
- [ ] `TestRecord_TooLargeIsSaidNotKept`; `TestRecord_JournalFailureDoesNotStopTheWrite`.
- [ ] `TestRecord_RefusesOutsideTheRootAndGit`: ссылка наружу и `.git/config`.
- [ ] `TestBlob_WrongHashIsRefused`; `TestPrune_KeepsWhatAnotherChatNames`; `TestLog_TornTailIsDropped`.
- [ ] `TestRecord_TwoSessionsAtOnce` с `-race`.

**Приёмка:** пакет не импортирует `internal/core`, `internal/tools` и `internal/agent`. Коммит.

### Задача 5: Список, возврат и отмена

**Файлы:** создать `internal/turnstore/plan.go`, `internal/turnstore/restore.go` и тесты рядом.

**Использует:** задачу 4.

**Даёт:**

```go
type Verdict string // "restore", "same", "changed", "cannot"
type Item struct { Path string; Verdict Verdict; Reason string; Now, Then State }
type Outside struct{ Turn, Kind, What string }
type Plan struct {
    Session string
    Turns   []string
    Items   []Item
    Outside []Outside
    Pending []byte // the undecided edits at the start of the first cut turn
    Known   bool   // false: this chat has no record from that time
    Digest  string
}
func (s *Store) Plan(ctx context.Context, session string, cut []string) (Plan, error)

var ErrPlanMoved = errors.New("the files changed since the list was shown")

type Result struct { ID string; Restored []string; Skipped []Item }
func (s *Store) Restore(ctx context.Context, p Plan, digest string, conversation []byte) (Result, error)
func (s *Store) Undo(ctx context.Context, session, id string) (Result, []byte, error)
func (s *Store) Body(ctx context.Context, st State) ([]byte, error) // checked against its hash
func (s *Store) Undoable(session string) (id string, ok bool)
func (s *Store) CloseUndo(session string) error
```

- [ ] **Правило цепочки.** Файл возвращается, только если для всех вырезаемых записей `After` каждой равен `Before` следующей, а `After` последней равен файлу на диске. Разрыв в любом месте — `changed`: между ходами файл менял кто-то другой, пусть потом его и правила модель.
- [ ] Запись принадлежит ходу `Change.Owner.Turn`; `OriginOf` при составлении списка не спрашивают. Принятая сейчас версия оставшегося хода не вырезается; если она стоит посреди вырезаемых, это разрыв.
- [ ] Созданный после файл удаляется, удалённый возвращается с прежними правами. Опустевшие папки остаются.
- [ ] `Restore` под замком проекта: сверить `Digest`, записать намерение с текущими телами, перед **каждой** записью ещё раз сверить хеш; не сошёлся — файл пропущен и назван. Тело проверено по хешу до начала.
- [ ] Прерванный возврат: повторный `Restore` продолжает ту же запись, `Undo` возвращает исходное. `Undo` держится того же правила: файл, изменённый после возврата, не трогается.
- [ ] Вырезанные записи помечаются отменёнными, пропущенные остаются действующими; `Undo` снимает метку.
- [ ] `conversation` — непрозрачные байты: вырезанный разговор хранит и возвращает вызывающий. `CloseUndo` вызывает следующий ход чата.

**Тесты:**
- [ ] `TestPlan_FourVerdicts`; `TestPlan_NoRecordIsNotKnown`: старый чат — `Known == false`, а не «вернётся ноль файлов».
- [ ] `TestPlan_EditBetweenTurnsBreaksTheChain`: ход 2 пишет A→B, человек B→C, ход 3 C→D; диск D — `changed`, файл не тронут.
- [ ] `TestPlan_AcceptedLaterBelongsToItsTurn`: правка хода 2, принятая после хода 4, при возврате к началу хода 3 остаётся.
- [ ] `TestPlan_SameContentAgain`: A→B→C→B, всё принято по ходам; возврат к началу хода 2 оставляет B хода 1.
- [ ] `TestRestore_ChangedBetweenListAndPress`: `ErrPlanMoved`, ни одной записи.
- [ ] `TestRestore_ChecksAgainBeforeEachWrite`: файл изменён после сверки списка — пропущен, остальные вернулись.
- [ ] `TestRestore_InterruptedCanBeRepeatedOrUndone`: остановка после каждого из файлов по очереди.
- [ ] `TestUndo_ReturnsFilesAndConversation`; `TestUndo_LeavesAFileChangedSince`.
- [ ] `TestRestore_LinkPutInPlaceOfAFolder`: папку подменили ссылкой наружу — отказ.

**Приёмка:** во всех тестах байты, записанные не агентом, целы. Коммит.

### Задача 6: Счёт правок модели

**Файлы:** создать `internal/modelstats/stats.go`, `internal/modelstats/stats_test.go`.

**Даёт:**

```go
const MinTasks = 5

type Outcome string // "accepted", "rejected", "undone", "redone", "auto"
type Event struct {
    At              time.Time
    Session, Turn   string
    Provider, Model string
    Mode, Path      string
    Hash            string
    Outcome         Outcome
}
func Append(root string, ev ...Event) error

type Summary struct {
    Provider, Model    string
    Tasks              int
    Accepted, Rejected int // of the edits a person decided
    Auto               int
}
func (s Summary) Enough() bool // Tasks >= MinTasks
func Read(ctx context.Context, root string) ([]Summary, error)
```

- [ ] `.orchestra/model_outcomes.jsonl`: одна строка — одно решение об одном файле. Ни текста разговора, ни содержимого. Права 0600; свёртка старых строк в итоги при 4 МБ не меняет чисел.
- [ ] «Принято» — последнее решение о версии: принятая и потом отменённая возвратом правка уходит из принятых в отклонённые; отмена возврата (`redone`) возвращает её. Повтор события ничего не прибавляет.
- [ ] Автоматически принятое (`auto`) не входит ни в «принято», ни в задачи: человек его не решал.
- [ ] Модель — пара «провайдер, имя». Без имени модели событие не пишется.
- [ ] Повреждённая строка пропускается.

**Тесты:**
- [ ] `TestSummary_FourTasksIsNotEnoughFiveIs`.
- [ ] `TestSummary_UndoneLeavesAcceptedAndRedoneReturns`.
- [ ] `TestSummary_AutoCountsForNobody`.
- [ ] `TestSummary_SameNameOtherProviderIsAnotherModel`.
- [ ] `TestAppend_HoldsNoContent`: набор ключей строки равен списку.
- [ ] `TestFold_KeepsTheNumbers`; `TestAppend_ManyWriters` с `-race`.

**Приёмка:** пакет не импортирует `internal/telemetry` и сеть; это держит `TestStats_NoNetworkNoTelemetry` в самом пакете. Коммит.

### Задача 7: Доказательство как данные

**Файлы:** создать `internal/proof/claim.go`, `record.go`, `digest.go` и тесты рядом.

**Даёт:**

```go
type Kind string // "command", "shot", "code"
type Claim struct {
    Kind         Kind
    Command      string
    ExpectExit   int
    ExpectStdout string
    Shot         string   // name of a stored picture
    Path, Quote  string   // a place in the code: the file and its text
    Scope        []string // set by a person only; empty is the whole project
    ByModel      bool
}
func (c Claim) Validate() error
func (c Claim) Digest() string

type Result string // "passed", "failed", "not_run"
type Record struct {
    Task, Item, Claim string
    Result            Result
    Reason, Output    string // Output is a file under .orchestra/proofs
    ExitCode          int
    CodeDigest        string
    Commit            string
    ConfirmedBy       string // "person" for a shot or a place
    At                time.Time
}
type Status string // "none", "unchecked", "waiting", "passed", "failed", "not_run", "stale"
func StatusOf(c *Claim, r *Record, codeNow string) Status

type View interface {
    Files(ctx context.Context) ([]string, error)
    Hash(ctx context.Context, path string) (string, error)
    Read(ctx context.Context, path string) ([]byte, error)
}
func CodeDigest(ctx context.Context, v View, c Claim) (string, error)

func OpenStore(root string) (*Store, error)
func (s *Store) Put(r Record, output []byte) error
func (s *Store) Latest(task, item string) (*Record, bool)
```

- [ ] **Правда — только местная запись ядра.** Слово «пройдено» в файле задачи, пришедшем из Git, не читается: без своей записи пункт — `unchecked`, «здесь не проверялось».
- [ ] Команда доказывает сама. Снимок и место в коде показывают, что смотреть: до нажатия человека — `waiting`.
- [ ] Устаревание. Команда и снимок — при любом изменении кода проекта (файлы без `.git`, `.orchestra`, `exclude_dirs`, всего, что не отслеживает Git по `.gitignore`, файлов списка задач и текстов `*.md`); сузить область может только человек. Место в коде — когда цитаты в файле больше нет или она уже не одна; сдвиг строк не старит.
- [ ] `CodeDigest` считается по виду «принятое вместе с непринятым», поэтому само принятие правки доказательство не старит. Для запуска берётся до команды и ещё раз после: изменился — результат записывается сразу устаревшим.
- [ ] Собранное самой проверкой (`dist/`, отчёт покрытия, `.tsbuildinfo`) её не старит, пока оно в `.gitignore`; изменила отслеживаемый код — причина результата называет файл.
- [ ] Хеши файлов помнятся по размеру и времени изменения: состояние показывается у каждого пункта, и перечитывать проект ради этого нельзя.
- [ ] Запись относится к `Claim.Digest()`: сменили команду или ожидание — прежний результат не действует.
- [ ] Вывод — до 256 КБ начала и конца, хранятся десять последних запусков пункта.

**Тесты:**
- [ ] `TestStatus_ClaimWithoutLocalRecordIsUnchecked`.
- [ ] `TestStatus_CodeChangeMakesItStale`; `TestStatus_AcceptingAnEditDoesNot`; `TestStatus_ReadmeDoesNot`.
- [ ] `TestStatus_BuildOutputDoesNot`: команда создала игнорируемые файлы — результат свежий.
- [ ] `TestCodeDigest_ReadsOnlyWhatChanged`: второй подсчёт не читает ни одного файла.
- [ ] `TestStatus_PlaceInCode`: сдвиг — свежо; правка цитаты и вторая такая же цитата — устарело.
- [ ] `TestStatus_ChangedCommandForgetsTheResult`.
- [ ] `TestStatus_ShotWaitsForThePerson`.
- [ ] `TestClaim_Validate`: пустая команда, `..` в пути, пустая цитата, область от модели — отказ.
- [ ] `TestStore_KeepsTheLastTenAndCutsOutput`.

**Приёмка:** пакет ничего не запускает и не спрашивает; ни `os/exec`, ни `internal/permission` в импортах. Коммит.

### Задача 8: Голос: микрофон и стенд

Проба, а не часть продукта. Код пробы в репозиторий не входит; в `docs/architecture/voice-trial.md` попадает только итог задачи 15. **В этой задаче ничего не загружается.**

**Вопросы пробы микрофона** в настольном окне и отдельно в обычном браузере:
- [ ] Есть ли у страницы `http://127.0.0.1:<порт>` доступ к `navigator.mediaDevices.getUserMedia({audio: true})` и кто спрашивает разрешение. В закреплённом `wry` 0.55.1 обработчика разрешений нет; в более новой паре `tauri` 2.13.0 и `wry` 0.58.2 он есть. Выяснить, хватает ли поведения системы по умолчанию или нужно обновление.
- [ ] Держится ли разрешение после перезапуска, когда порт другой.
- [ ] Что видно, когда микрофон запрещён в параметрах системы, отсутствует или занят.
- [ ] Остаётся ли панель встроенного браузера без доступа: у неё свой профиль и чужие страницы.
- [ ] Работает ли запись при нынешнем CSP без `blob:` — `AudioWorklet` из отдельного файла, 16 кГц моно. Что именно понадобилось бы добавить; ослаблять нельзя.

**Стенд:**
- [ ] Сценарий принимает папку с WAV и эталонными текстами, запускает распознаватель отдельным процессом и пишет: долю ошибок в словах, долю верных терминов кода, время на секунду речи, время первого запуска, память, число потоков.
- [ ] Нормализация текста одна для всех: регистр, «ё», знаки препинания, числа словами. Проверяется на готовых парах строк без звука.
- [ ] Список из 40 фраз: 20 обычных, 20 с терминами («открой `session_turn.go`», «добавь mutex в Runner»); тихая комната и шум. Говорит владелец или тот, кого он попросит; записи остаются на его компьютере и удаляются после пробы.

**Приёмка:** на каждый вопрос — ответ «да», «нет» или «не удалось узнать, потому что»; стенд показывает верные числа на заранее посчитанных парах.

---

## Волна 2

### Задача 9: Одни правила у всех, кто проверяет

**Файлы:** создать `internal/projectcheck/rules.go`; изменить `internal/cli/check.go`, `internal/cli/runner_options.go`, `internal/core/core.go`, `internal/core/core_state.go`, `internal/core/runtime_check.go`, `internal/tools/runner.go`, `internal/tools/project_check.go`; тесты рядом.

**Даёт:**

```go
// internal/projectcheck; the rules held by task 11, else the settings
func RulesFor(root string, a config.ArchitectureConfig) (arch.Rules, error)
// RunnerOptions.ArchLayers []string becomes Architecture arch.Rules
func (r *Runner) SetArchitecture(rules arch.Rules)        // atomic
func (r *Runner) Architecture() arch.Rules
```

- [ ] Перевод стоит в `internal/projectcheck`, а не в `internal/config`: тот остаётся листом (`TestConfigStaysALeaf`).
- [ ] `arch.Rules` строится только в `RulesFor`: `project.check`, `orchestra check`, `project_check` модели и отказ из задачи 10 судят по одному.
- [ ] Ядро вызывает `SetArchitecture` везде, где публикует новые настройки: `editConfig` и `RefreshConfigIfChanged`. Идущий ход видит новую границу со следующей правки.

**Тесты:**
- [ ] `TestRulesAreBuiltInOnePlace`: разбор исходников; составной литерал `arch.Rules` вне `internal/projectcheck`, `internal/arch` и тестов — ошибка.
- [ ] `TestRunner_ArchitectureFollowsTheSettings`: граница добавлена на ходу; отчёт человека и инструмент модели дают одну находку.

**Приёмка:** `orchestra check --json` показывает границы. Коммит.

### Задача 10: Отказ новой запрещённой связи

**Файлы:** создать `internal/tools/boundary_gate.go`, `internal/tools/boundary_gate_test.go`; изменить `internal/tools/fs/client.go` (`Hooks`), `overlay.go`, `write.go`, `edit.go`, `fs_extra.go`, `removed.go`, `internal/tools/fs_delegate.go`, `internal/tools/shadow.go`.

**Использует:** `ckg.FileImports`, `UnitImports`, `projectcheck.DepsOf`, `arch.NewCrossings`, `Runner.WithGraph`, `Runner.Architecture`.

**Даёт:**

```go
// fs.Hooks gains:
//   GateChange judges a file about to be written. o is the overlay it goes to,
//   nil for the disk; was is its old path when it moves, else "".
GateChange func(ctx context.Context, o *Overlay, was, relSlash, content string) (note string, err error)

type BoundaryError struct { Crossings []arch.Crossing } // internal/tools
```

- [ ] Одна проверка на все пути: `stageChange` (`write`, `edit`, `final.patches`, `StageFromCommand`), прямые ветви `write.go` и `edit.go`, `ast_rename` через `Write`, перенос в черновике (`stageMoved`) и на диске (`Rename`), перенос папки — каждый её файл. Вызов до `o.mu.Lock()`; от `ASTGate` он не зависит.
- [ ] У `stageChange` нет `ctx`. `Client.at(ctx)` всегда возвращает копию на один вызов с неэкспортируемым `call` — контекст, журнал (задача 12) и собранные пометки; `stageChange` берёт их у клиента. `StageFromCommand` получает клиента через `at`. Клиент `nil` бывает только в тестах слоя.
- [ ] Пометка доходит до модели полем `boundaries` (`omitempty`) в `FSWriteResponse`, `FSEditResponse`, `FSRenameResponse`, а для итоговых патчей и команды — строкой в их ответе.
- [ ] Слияние слоя помощника (`Overlay.Commit`) не проверяется второй раз: каждая его правка проверена при записи.
- [ ] Хук живёт в `Client`, а не в `Overlay`: `Fork` и `NewTurn` создают новый слой, но не нового клиента.
- [ ] «До» — диск: разбор файла на диске и `UnitImports` его единицы. «После» — новый текст с учётом черновиков.
- [ ] Нет границ или файл не лежит ни под одним `from` — ни графа, ни разбора.
- [ ] Срок 2 с. `ErrImportsUnavailable` пропускает правку с пометкой «границы не проверены» в ответе инструмента.
- [ ] Отказ называет файл, строку, обе папки и причину человека и говорит, что делать: идти через разрешённую папку или предложить человеку снять границу; самой модели снять её нельзя.
- [ ] Команда из копии проекта: отклонённый файл возвращается в копию в прежнем виде и называется с причиной «нарушает границу», отдельно от двоичных и больших. Если этап 2 уже дал возврат отклонённых файлов, использовать его.
- [ ] Не проверяются действия человека: `session.apply_pending`, восстановление черновиков, возврат.
- [ ] Удаление файла проверки не требует.

**Тесты:**
- [ ] `TestGate_EveryRouteIsChecked`: таблица `write`, `edit`, итоговый патч, `ast_rename`, `fs.rename` файла и папки, команда из копии; каждый — в черновике и, где бывает, прямо на диск. Новая связь отклонена, диск и черновик прежние.
- [ ] `TestGate_ChildLayerIsChecked`: помощник в слое `ForkLayer` и ход из `NewTurn` получают тот же отказ.
- [ ] `TestGate_OldCrossingMayBeEdited`: файл со старой связью правится; вторая такая связь в том же пакете Go проходит, в другую запрещённую единицу — нет.
- [ ] `TestGate_MoveIntoTheForbiddenFolderIsNew`; `TestGate_NewPackageInTheSameTurn`.
- [ ] `TestGate_CostsNothingWithoutBoundaries`: счётчик обращений к графу равен нулю.
- [ ] `TestGate_GraphNotReadyLetsThroughAndSays`.
- [ ] `TestShadow_RefusedFileIsPutBackAndNamed`: следующая команда видит прежний файл.
- [ ] `TestGate_PersonsAcceptIsNotJudged`.

**Приёмка:** `go test -race ./internal/tools/...`; запись файла без границ не стала медленнее. Коммит.

### Задача 11: Границу снимает только человек

**Файлы:** создать `internal/tools/architecture_guard.go`, `internal/core/architecture_watch.go` и тесты; изменить `internal/tools/boundary_gate.go`, `internal/tools/fs/fs_extra.go`, `internal/core/session_turn.go`.

**Использует:** `config.DiffArchitecture`; `StageFromCommand` и возврат отклонённого из задачи 10.

**Даёт:** `func (r *Runner) refuseArchitectureChange(next map[string][]byte) error`; `type ArchitectureMoved struct{ Removed []config.BoundaryRule; Layers bool; Hidden []string }` в ядре.

- [ ] Правка, перенос или удаление `.orchestra.yml` и `.orchestra.local.yml` агентом отклоняются, если `DiffArchitecture` не пуст или вернул ошибку. Прочие настройки этих файлов идут прежними правилами. Имена сравниваются с учётом регистра файловой системы.
- [ ] Блок `architecture` целиком — человека: добавить границу модель тоже может только предложить. Предложение — обычный текст ответа с готовой записью.
- [ ] Команда в ходе с немедленной записью пишет на диск сама. Ядро сравнивает правила в начале и в конце хода; изменилось — событие «граница снята во время хода» и готовый откат, решение за человеком. До решения действуют правила начала хода.
- [ ] Удержанные правила лежат в `.orchestra/architecture_held.json`: прежний блок, что изменилось, какой ход. `projectcheck.RulesFor` читает их раньше настроек, поэтому ни `RefreshConfigIfChanged`, ни перезапуск ядра, ни `orchestra check` их не обходят. Снимает удержание только решение человека. Файл — в списке защиты; пропал или испорчен, пока решения нет, — в текущем ядре правила остаются прежними.
- [ ] Граница, которую человек сам изменил через ядро во время хода, обновляет снимок начала хода и удержания не вызывает.

**Тесты:**
- [ ] `TestModelCannotChangeArchitecture`: таблица маршрутов задачи 10 на обоих файлах; снятие, правка `layers`, `exclude_dirs` с папкой границы, испорченный YAML, удаление файла — отказ.
- [ ] `TestModelMayChangeOtherSettings`: `exec.timeout_s` в том же файле проходит эту проверку.
- [ ] `TestTurnEnd_SaysABoundaryWentAway`: команда переписала файл; событие есть; прежние правила действуют в следующем ходе, после обновления настроек с диска и после перезапуска ядра.
- [ ] `TestTurnEnd_PersonsOwnChangeIsNotHeld`.

**Приёмка:** ни один инструмент модели не меняет действующие границы без нажатия человека. Коммит.

### Задача 12: Запись каждого изменения на диске

**Файлы:** создать `internal/tools/fs/journal.go`, `internal/tools/fs/journal_test.go`; изменить `internal/tools/fs/apply.go`, `write.go`, `edit.go`, `fs_extra.go`, `removed.go`, `internal/tools/turn.go`, `internal/tools/runner.go`, `internal/app/child.go`.

**Даёт:**

```go
type Journal interface {
    Record(ctx context.Context, src string, next []JournalNext, do func() error) error
    // Staged tells a version that entered an overlay, with who made it.
    Staged(path, hash string)
}
type JournalNext struct{ Path string; Absent bool; Hash string; Data []byte }

func WithJournal(ctx context.Context, j Journal) context.Context
func JournalFrom(ctx context.Context) Journal // never nil: a journal that only calls do
```

- [ ] Оборачиваются все места, где инструмент меняет диск: `ApplyOps` (через него `CommitStagedPath`, итог хода, `apply_pending`, `ops.apply`), прямые `Write` и `Edit`, `Delete` файла и папки, `Rename`, удаления в `ApplyStaged`. Папка раскладывается по файлам, перенос — два изменения одной записи.
- [ ] `do` вызывается ровно один раз, каким бы ни был журнал; ошибка `do` возвращается как есть.
- [ ] `Staged` сообщает хеш каждой версии в черновике: по нему известно, какой ход её создал. Журнал помощника — обёртка над журналом хода с его собственной моделью: её кладёт в контекст `app.RunChild`, поэтому слияние слоя авторство не меняет.
- [ ] Команды, `git` и отправка вовне не журналируются: вызывающий пишет их `NoteOutside`.

**Тесты:**
- [ ] `TestJournal_EveryDiskRoute`: таблица маршрутов; каждый даёт запись с верными `before` и `after`.
- [ ] `TestJournal_NoRouteAroundIt`: разбор исходников пакета; вызов `os.Remove`, `os.RemoveAll`, `os.Rename` или `applier.ApplyAnyOps` вне списка обёрнутых функций — ошибка.
- [ ] `TestJournal_FolderIsItsFiles`; `TestJournal_DoRunsOnce`.
- [ ] `TestJournal_ChildsVersionKeepsItsModel`: помощник с другой моделью, слияние, принятие.
- [ ] `TestJournal_DryRunRecordsNothing`: в черновике записей диска нет, версии сообщены.

**Приёмка:** без журнала в контексте поведение и ошибки прежние. Коммит.

### Задача 13: Возврат в ядре

**Файлы:** создать `internal/core/session_rewind_files.go`, `internal/core/turn_journal.go` и тесты; изменить `internal/core/session_rewind.go`, `session_turn.go`, `session_pending.go`, `session_rpc.go` (уборка), `core.go` (`OpsApply`), `internal/core/session/session.go`.

**Использует:** задачи 5 и 12; `Turn.PendingOps`, `Turn.RestorePending`, `Core.updateSession`, `claimSession`, `truncateHistoryForUIPrefix`.

**Даёт** (пока без протокола):

```go
func (c *Core) sessionRewindPlan(ctx context.Context, id string, uiIndex int) (turnstore.Plan, error)
func (c *Core) sessionRewindFiles(ctx context.Context, id string, uiIndex int, digest string) (rewindOutcome, error)
func (c *Core) sessionRewindDiff(ctx context.Context, id string, uiIndex int, path string) (now, then []byte, err error)
func (c *Core) sessionRewindUndo(ctx context.Context, id string) (rewindOutcome, error)
type rewindOutcome struct { Rewind SessionRewindResult; Files turnstore.Result; PendingPaths []string }
```

- [ ] Начало хода: `TurnStarted` с непринятыми правками чата. Журнал кладётся в контекст хода и `apply_pending`; `ops.apply` без чата пишется под пустым чатом: это чужое изменение, и оно рвёт цепочку.
- [ ] Команды, коммиты и отправленное (`exec.run`, `git.*`, `gh.*`, `webfetch` с отправкой, инструменты MCP и браузера) попадают в `NoteOutside` одной строкой без секретов.
- [ ] Порядок возврата: занять чат → сверить список → файлы → непринятые правки → разговор последним. Ход идёт — отказ «чат занят».
- [ ] Непринятые правки становятся такими, какими были на начало хода; уже принятые и совпавшие с диском из них выпадают; устаревшая называется.
- [ ] Сохраняются сообщения чата, история, начала ходов и дела — всё, что режет `rewindLocked`; отмена возвращает их. Отмена доступна до следующего сообщения в этом чате и переживает перезапуск ядра.
- [ ] Возврат без файлов работает как раньше, непринятые правки остаются, и он тоже отменяется.
- [ ] Чат без записей (`Known == false`) честно говорит, что вернуть можно только разговор.
- [ ] Удаление чата и уборка по `retention.sessions` вызывают `DropSession` и `Prune`. Ответвление чата не наследует журнал.

**Тесты:**
- [ ] `TestRewind_FilesPendingAndConversation`: три хода с принятыми и непринятыми правками; диск, черновик, история и дела равны снимку начала второго.
- [ ] `TestRewind_UndoReturnsEverything`, то же после перезапуска ядра.
- [ ] `TestRewind_UndoClosesWithTheNextMessage`.
- [ ] `TestRewind_ListNamesCommandsAndCommits`.
- [ ] `TestRewind_FileFormattedByACommandIsLeft`.
- [ ] `TestRewind_OtherChatsFileIsLeft`: второй чат правил тот же файл — пропущен и назван.
- [ ] `TestRewind_WithoutFilesIsWhatItWas`; `TestRewind_OldChatHasNoRecord`.
- [ ] `TestDeleteSession_DropsItsJournal`.

**Приёмка:** `go test -race ./internal/core/...`; начало хода дороже не больше чем на 10 мс при сотне черновиков. Коммит.

### Задача 14: Учёт решений о правках

**Файлы:** создать `internal/core/model_outcomes.go` и тест; изменить `internal/core/session_pending.go`, `session_turn.go`, `session_rewind_files.go`.

**Использует:** `modelstats.Append`, `turnstore.OriginOf`, `usage.Tracker.Snapshot`.

- [ ] Модель принятой версии — `Change.Owner`, отклонённой — `OriginOf`; второй раз не записывается. Правка помощника принадлежит модели помощника. В ходе с запасным клиентом или маршрутизатором автора версии однозначно не назвать — `Mixed`, правка не считается никому.
- [ ] Принятие и отклонение человеком — событие на файл. Черновик, заменённый следующей версией до решения, не считается никому.
- [ ] Автоматически принятое и ходы с немедленной записью — `auto`. Кто принял, внутренний вызов сообщает тремя значениями: человек, сам клиент, неизвестно. Неизвестно — события нет: лучше нет числа, чем неверное. До задачи 16 так выглядит любое принятие.
- [ ] Возврат пишет `undone`, его отмена — `redone`.
- [ ] Сбой записи счёта не мешает принятию правки.

**Тесты:**
- [ ] `TestOutcome_GoesToTheModelThatWroteTheVersion`: модель сменили между ходом и принятием.
- [ ] `TestOutcome_ChildsEditIsItsModels`; `TestOutcome_MixedTurnCountsForNobody`.
- [ ] `TestOutcome_AutoIsNotAccepted`; `TestOutcome_RewindAndUndo`.
- [ ] `TestOutcome_FailureToRecordDoesNotStopTheAccept`.

**Приёмка:** в событиях нет текста правок. Коммит.

### Задача 15: Голос: замер распознавания

**Начинается только после согласия владельца на загрузку.** Источники — страницы выпусков авторов; размеры в МБ по 10⁶ байт, хеш сверяется до распаковки. Каждый архив — в свою пустую папку.

| Набор | Файл | Откуда | МБ | SHA-256 |
|---|---|---|---|---|
| Первый | `whisper-bin-x64.zip`, выпуск `b4938` | `github.com/ggml-org/whisper.cpp` | 8,4 | `c2a4b60edb11f7e11a9191ffb50929535527d4d91c9903dbe3e554583bbbc63d` |
| Первый | `ggml-small-q5_1.bin` | `huggingface.co/ggerganov/whisper.cpp` | 190,1 | `ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb` |
| Первый | `sherpa-onnx-v2.0.4-win-x64-shared-MD-Release-no-tts.tar.bz2` | `github.com/k2-fsa/sherpa-onnx` | 27,6 | `1499cb2ef70798fec2cd9061ef7d632b4cd437bb6505d253d19f8fa4156bba24` |
| Первый | `sherpa-onnx-nemo-transducer-punct-giga-am-v4-ru-en-2026-11-28.tar.bz2` | там же, выпуск `asr-models` | 167,0 | `e4221f872c942dd8b552df3c855eb7a7a01ab11893a0aceae7578bef2b5b2b23` |
| Второй | `ggml-large-v3-turbo-q5_0.bin` | `huggingface.co/ggerganov/whisper.cpp` | 574,0 | `394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2` |
| Второй | `sherpa-onnx-nemo-transducer-punct-giga-am-v3-russian-2025-12-16.tar.bz2` | `github.com/k2-fsa/sherpa-onnx`, `asr-models` | 170,2 | `f9620a0099019c6afcee26525ef9ed3297fa50dd5691c1902af0c948fc1a470b` |

Первый набор — около 393 МБ. Второй — ещё около 744 МБ, вторым вопросом и только если первый не дал ответа.

- [ ] До замера проверить лицензию каждой модели в её архиве и у авторов: можно ли распространять. Нельзя — модель в замер не идёт.
- [ ] Одни записи, четыре потока, графический ускоритель выключен, сеть у процесса закрыта. Три прогона, берётся середина.
- [ ] Итог — `docs/architecture/voice-trial.md`: таблица чисел, ответы задачи 8, размер загрузки у пользователя, предложение «делать» или «не делать». Без записей, имён и сведений о компьютере, кроме класса процессора.

**Пороги для «делать»:** ошибок в словах не больше 12 %; верных терминов кода не меньше 80 %; не больше 0,5 с работы на секунду речи; память до 1 ГБ; загрузка до 250 МБ; доступ к микрофону без ослабления CSP и без доступа у панели браузера. Не выполнен хотя бы один — «не делать сейчас» с названной причиной.

**Приёмка:** владелец может решить по одной странице. Файлы пробы и записи удалены. Кода продукта нет.

---

## Волна 3

### Задача 16: Методы границ, возврата и счёта

**Файлы:** создать `internal/core/project_boundary.go`, `internal/core/runtime_model_stats.go` и тесты; изменить `internal/core/rpc_methods.go`, `session_rewind.go`, `session_pending.go`, `docs/PROTOCOL.md`. Типы — из договора версии 30 (таблица ниже).

- [ ] `project.boundary_set` и `project.boundary_remove` идут через `Core.editConfig` и пишут в файл проекта. Граница из другого слоя настроек этим методом не снимается: ответ называет файл, где она записана.
- [ ] `project.boundaries_settle` возвращает в файлы прежний блок `architecture` и убирает из `exclude_dirs` папки границ либо принимает новые правила; затем снимает удержание задачи 11.
- [ ] `boundary_set` возвращает, сколько связей уже есть: они станут известными.
- [ ] `session.rewind` с `restore_files` требует `digest`; не сошёлся — ошибка с новым списком.
- [ ] `session.apply_pending` получает `auto` с тремя значениями (`*bool`): старый клиент без поля принимает правку как раньше, но в счёт она не идёт.
- [ ] `runtime.model_stats` отдаёт только модели с `Enough()`.
- [ ] Методы доступны клиенту, а не модели: среди инструментов их нет.

**Тесты:**
- [ ] `TestBoundaryRPC_SetCheckRemove`: граница сохранена, проверка видит её без перезапуска, снятие действует сразу.
- [ ] `TestBoundaryRPC_InheritedIsNotRemovedHere`.
- [ ] `TestBoundaryRPC_SettleBothWays`: возвращаются и граница, и `layers`, и скрытая папка; прочие настройки файла целы.
- [ ] `TestRewindRPC_DiffOnlyForTheList`: путь не из списка — отказ.
- [ ] `TestRewindRPC_OldDigestIsRefused`; `TestRewindRPC_OldClientStillRewinds`: без новых полей поведение прежнее.
- [ ] `TestApplyPending_AutoAbsentIsUnknown`: нет поля — нет события; `false` — принято человеком; `true` — `auto`.
- [ ] `TestModelStatsRPC_SilentBelowFive`.
- [ ] `TestRPCHandler_ServesExactlyTheWireMethods` проходит.

**Приёмка:** проверки договора и созданных файлов зелёные. Коммит.

### Задача 17: Границы на карте и в документе

**Файлы:** создать `ui/web/src/74-map-borders.js`, `ui/web/css/borders.css`, `ui/web/scripts/tests/map-borders.test.mjs`; изменить `72-map-view.js`, `73-map-under.js`, `69-graph-check.js`, `80-workspace-files.js` (документ — по файлам этапа 3).

**Даёт:** `createMapBorders({ map, conn, redraw })` с `draw()`, `start(path)`, `list(path)`.

- [ ] На карте граница — перечёркнутая линия между папками; нарушенная старая и нарушенная новая отличаются видом и словом, не только цветом.
- [ ] «Провести границу» — в сведениях о папке: выбрать вторую папку на карте или в списке, указать причину, увидеть «таких связей уже N, они останутся». Всё доступно с клавиатуры.
- [ ] Снятие — с подтверждением, где названы обе папки. Унаследованная граница показана с местом, без кнопки.
- [ ] В документе раздел «Правила кода» получает созданный ядром список границ со ссылкой на карту; руками он не правится. Интерфейс — от этапа 3.
- [ ] Событие «граница снята во время хода» — в чате и в «Изменениях», с кнопками «Вернуть» и «Оставить как стало» (`project.boundaries_settle`). После перезагрузки окна берётся из `moved`.

**Тесты:** `borders: draw, reason, count of old links`; `borders: remove asks and names both`; `borders: inherited has no button`; `borders: the document lists them`; `borders: keyboard draws one`; `borders: hidden folder is told, not drawn`.

**Приёмка:** приёмка вида первого этапа. Коммит.

### Задача 18: Окно возврата

**Файлы:** создать `ui/web/src/84-rewind.js`, `ui/web/css/rewind.css`, `ui/web/scripts/tests/rewind.test.mjs`; изменить `60-composer.js` (`rewindToMessage`, `settlePending`).

**Даёт:** `createRewind({ conn, popup, onDone })` с `open(sessionId, uiIndex)`.

- [ ] Перед возвратом — четыре списка: «вернётся», «уже как было», «меняли после — не тронем», «вернуть нельзя». Выбор: «Разговор и файлы» или «Только разговор». Пустые списки не показываются.
- [ ] Отдельной строкой — непринятые правки, которые исчезнут или появятся снова.
- [ ] Нажатие на файл открывает сравнение (`77-diff-view.js`) с текстами из `session.rewind_diff`.
- [ ] Список изменился, пока окно открыто, — новый список и просьба нажать ещё раз.
- [ ] После возврата в чате строка «Возвращено N файлов, пропущено M» и «Отменить», пока отмена доступна; она видна и после перезагрузки окна.
- [ ] Сведения о непринятых правках после возврата берутся из `pending_paths` ответа, а не из памяти страницы.
- [ ] `settlePending` передаёт `auto`.

**Тесты:** `rewind: four lists and their words`; `rewind: nothing is sent before the press`; `rewind: moved list asks again`; `rewind: undo until the next message`; `rewind: only the conversation`; `rewind: drafts that go and return are told`; `rewind: an old chat says it has no record`; `accept: auto is told to the core`.

**Приёмка:** приёмка вида; 500 файлов в списке открываются без задержки. Коммит.

### Задача 19: Счёт рядом с моделью

**Файлы:** создать `ui/web/src/61-model-stats.js`, `ui/web/scripts/tests/model-stats.test.mjs`; изменить `61-model-menu.js`.

- [ ] Под именем модели: «принято 34 из 41 правки, 12 задач». Меньше пяти задач — ничего, даже пустого места.
- [ ] Подсказка: «В этом проекте, только на этом компьютере. Принятое автоматически не считается». Ни порядка, ни цвета, ни совета «лучшая».
- [ ] Меню открывается сразу; числа приходят позже и не двигают строки под указателем.

**Тесты:** `model stats: below five says nothing`; `model stats: plural forms in both languages`; `model stats: the order and the choice stay`; `model stats: a slow answer does not hold the menu`.

**Приёмка:** приёмка вида. Коммит.

### Задача 20: Запуск доказательств

**Файлы:** создать `internal/core/backlog_proof.go`, `internal/core/backlog_proof_test.go`; изменить `internal/core/rpc_methods.go`.

**Использует:** `internal/proof`; `internal/verify` (этап 5); `internal/backlog` (этап 2); `Runner.VerificationRoot`, `Runner.CommandEnv`, `permission.KindRisk`.

**Даёт:** обработчики `backlog.verify`, `backlog.attach_proof`, `backlog.confirm_proof`.

- [ ] Вид задаёт `session_id`: диск вместе с непринятыми правками этого чата, без него — только диск. Правки другого чата в проверку не входят; запись хранит, какой вид проверяли, а после принятия правок хеш кода тот же и результат остаётся свежим.
- [ ] Запускает и записывает ядро, там же, где команды хода: в копии проекта, если правки не приняты. Время 120 с по умолчанию, вывод ограничен, окружение без секретов.
- [ ] **Задача из Git:** вопрос вида `KindRisk` перед каждым запуском, с полным текстом команды и местом запуска. Не отвечают за человека ни `full`, ни `auto`, ни «всегда», ни правило разрешения, ни `exec.confirm: false`, ни согласие на такую же команду минуту назад. Запускается ровно показанная строка: сменилась, пока ждали, — вопрос заново.
- [ ] Команда, которую предложила модель в местной задаче, один раз утверждается человеком как доказательство; утверждение привязано к `Claim.Digest()`. Совпадающая с темой «Команды» документа утверждения не требует, но документ из Git снимает только его, а не согласие на запуск.
- [ ] Отказ, спросить некого, нет разрешения на команды — `not_run` с причиной, не `failed`.
- [ ] «Проверить все» спрашивает о каждой чужой команде отдельно.
- [ ] Снимок принимается, только если его сделало ядро и он есть в хранилище снимков; место в коде — если цитата найдена ровно один раз.

**Тесты:**
- [ ] `TestVerify_GitTaskAsksEveryTime`: таблица уровней доступа, правил и `exec.confirm`; два запуска подряд — два вопроса.
- [ ] `TestVerify_NobodyToAskIsNotRun`; `TestVerify_RunsExactlyWhatWasShown`.
- [ ] `TestVerify_CoreWritesTheResult`: код выхода и ожидаемый вывод решают; `passed` из файла задачи не читается.
- [ ] `TestVerify_ModelsCommandNeedsOneApproval`: смена команды требует нового.
- [ ] `TestVerify_CodeChangedDuringTheRunIsStale`.
- [ ] `TestVerify_ViewIsTheChatsOrTheDisk`: правка ждёт в чате; с `session_id` проверяется она, без него — диск, другой чат её не видит.
- [ ] `TestVerify_AllAsksForEach`; `TestConfirm_OnlyAPersonConfirmsAShot`.

**Приёмка:** нет пути, которым команда из Git запускается без нажатия. Коммит.

### Задача 21: Доказательства, инструмент модели и коммит

**Файлы:** создать `internal/backlog/proof.go` и тест; изменить инструмент `backlog_update` и закрытие задачи коммитом — по файлам этапа 2.

- [ ] В `backlog_update` — необязательное поле `proof` у пункта: модель *предлагает*, чем доказать. Полей «пройдено» и «отмечено» у модели для такого пункта нет; присланное отклоняется с объяснением.
- [ ] Коммит закрывает задачу, только если у всех пунктов `passed` и ничего не устарело. Иначе — «в коммите, не доказано N». Пункт без привязки считается недоказанным.
- [ ] Человек может закрыть задачу сам; запись хранит, что закрыл человек и сколько не доказано.
- [ ] У закрытой задачи показано «доказано на коммите …»: позднейшие правки её не открывают.
- [ ] Задача без пунктов приёмки закрывается по правилам этапа 2.

**Тесты:**
- [ ] `TestModelCannotSayPassed`: через инструмент, `write`, итоговый патч и файл от команды.
- [ ] `TestCommit_UnprovenStaysInTheCommit`: `N` верно для `failed`, `stale`, `unchecked`, `waiting` и пункта без привязки.
- [ ] `TestCommit_AllProvenCloses`; `TestPerson_ClosesUnproven`.
- [ ] `TestClosed_LaterEditsDoNotReopen`.
- [ ] `TestStepZeroFitsASmallLocalWindow` проходит с новым полем.

**Приёмка:** замер постоянной части запроса приложен к отчёту задачи. Коммит.

### Задача 22: Доказательства в задаче

**Файлы:** создать `ui/web/src/85-proof.js`, `ui/web/css/proof.css`, `ui/web/scripts/tests/proof.test.mjs`; подключить к странице задач этапа 2.

**Даёт:** `createProof({ conn, open })` с `row(task, item)`.

- [ ] У пункта — состояние словом: «пройдено», «не прошло», «не выполнена», «устарело», «здесь не проверялось», «ждёт вас», «нечем проверить»; время, команда, вывод по нажатию.
- [ ] Действия: «Проверить», «Привязать проверку» (команда, снимок, место в коде), «Подтверждаю» — только для снимка и места, после их показа.
- [ ] Вопрос о чужой команде: текст целиком, «команда пришла с проектом из Git», место запуска; кнопки «всегда» нет.
- [ ] Команда, вывод и цитата вставляются как текст, не как разметка.

**Тесты:** `proof: seven states have words`; `proof: foreign command has no always`; `proof: confirm comes after the picture is shown`; `proof: output is text`; `proof: running state survives a redraw`.

**Приёмка:** приёмка вида. Коммит.

### Задача 23: Приёмка этапов

- [ ] Собранное приложение, отдельный `USERPROFILE`, временный проект на Go и TypeScript с Git, настоящая модель, `num_ctx` 20 000.
- [ ] Граница: провести на карте; попросить модель нарушить её всеми путями; попросить снять; снять самому.
- [ ] Возврат: пять ходов с командой и коммитом, ручная правка в середине, возврат, отмена, перезапуск посреди возврата.
- [ ] Доказательства: задача из Git с командой, три уровня доступа, правка кода после проверки, коммит с недоказанным пунктом.
- [ ] Счёт: четыре задачи — пусто, пятая — числа, возврат меняет их.
- [ ] Проект без Git, проект без Go, чат, созданный до этих этапов.
- [ ] Дополнить `docs/PROTOCOL.md`, `docs/security.md`, `docs/tools-status.md`, `docs/CHANGELOG.md` и `CLAUDE.md` в местах, которые стали неверны.

**Приёмка:** каждая строка самопроверки ниже отмечена с ссылкой на тест или снимок. Все проверки перед коммитом зелёные.

---

## Дополнения договора (версия 30, вносит ведущий)

| Вид | Имя | Поля |
|---|---|---|
| Метод | `project.boundary_set` | вход `from`, `to`, `why?`; выход `boundaries[]`, `existing` |
| Метод | `project.boundary_remove` | вход `from`, `to`; выход `boundaries[]` |
| Метод | `project.boundaries` | выход `boundaries[]`, `moved?` (`BoundariesMoved`, пока человек не решил) |
| Метод | `project.boundaries_settle` | вход `restore` (`true` — вернуть прежние правила, `false` — согласиться с новыми); выход `boundaries[]` |
| Тип | `BoundariesMoved` | `turn_id`, `removed[]`, `hidden?[]`, `layers?` |
| Тип | `Boundary` | `from`, `to`, `why?`, `source` (`project`, `local`, `global`), `crossings` |
| Метод | `session.rewind_preview` | вход `session_id`, `ui_message_index`; выход `known`, `digest`, `items[]`, `outside[]`, `drafts[]` |
| Тип | `RewindDraft` | `path`, `change` (`returns`, `goes`): непринятая правка появится снова или исчезнет |
| Метод | `session.rewind_diff` | вход `session_id`, `ui_message_index`, `path`; выход `now`, `then` (тексты), `binary?`, `too_large?` |
| Тип | `RewindItem` | `path`, `verdict` (`restore`, `same`, `changed`, `cannot`), `reason?` |
| Тип | `RewindOutside` | `kind` (`command`, `commit`, `sent`), `what` |
| Поля | `SessionRewindParams` | `restore_files?`, `digest?` |
| Поля | `SessionRewindResult` | `restored?[]`, `skipped?[]`, `undo?`, `pending_paths[]`: что ждёт решения после возврата |
| Метод | `session.rewind_undo` | вход `session_id`; выход — `SessionRewindResult` |
| Поле | `SessionApplyPendingParams` | `auto?`: `true` — принял клиент сам, `false` — нажал человек, нет поля — неизвестно и в счёт не идёт |
| Поле | ответ `session.history` | `rewind_undo?`: отмена ещё доступна |
| Метод | `runtime.model_stats` | выход `models[]`: `provider`, `model`, `tasks`, `accepted`, `decided` |
| Метод | `backlog.verify` | вход `id`, `item?` (без него — все), `session_id?` (чьи непринятые правки учесть; без него — только диск); выход `proofs[]` |
| Метод | `backlog.attach_proof` | вход `id`, `item`, `claim` (пустой — снять) |
| Метод | `backlog.confirm_proof` | вход `id`, `item`, `claim_digest` |
| Тип | `ProofClaim` | `kind`, `command?`, `expect_exit?`, `expect_stdout?`, `shot?`, `path?`, `quote?`, `scope?[]` |
| Тип | `ProofState` | `item`, `claim?`, `claim_digest?`, `status`, `reason?`, `at?`, `commit?`, `output?`, `session_id?` (проверено вместе с непринятыми правками этого чата) |
| Уведомление | `backlog.proof_changed` | `id`, `proofs[]` |
| Уведомление | `project.boundaries_moved` | `BoundariesMoved` |

Все новые поля старых методов необязательны, `MinProtocolVersion` не меняется.

## Надписи и файлы интерфейса

| Часть | Ключи `i18n.js` | Новые файлы | Классы |
|---|---|---|---|
| Границы | `border.*` | `74-map-borders.js`, `css/borders.css` | `bd-` |
| Возврат | `rewind.*` | `84-rewind.js`, `css/rewind.css` | `rw-` |
| Счёт модели | `modelstats.*` | `61-model-stats.js` | `ms-` |
| Доказательства | `proof.*` | `85-proof.js`, `css/proof.css` | `pf-` |

## Что нужно от других этапов

- **Этап 2:** список защищённых записей принимает `.orchestra/turns/`, `.orchestra/proofs/`, `.orchestra/model_outcomes.jsonl`, `.orchestra/architecture_held.json`; отклонённый файл из копии проекта возвращается на место и называется с причиной ошибки `StageFromCommand`. `internal/backlog`: у пункта постоянный `id` и поле для `proof.Claim`; у задачи — признак, что её файл отслеживает Git; одна функция закрытия коммитом, которой можно передать число недоказанных.
- **Этап 3:** `internal/projectdoc` отдаёт команды темы «Команды» списком строк и показывает в «Правилах кода» раздел, который создаёт ядро.
- **Этап 5:** `internal/verify` запускает одну проверку: место, окружение, команда, ожидаемый код и вывод, срок, предел вывода — и возвращает код, вывод и различие «не прошла» и «не запускалась». Реестр счёта принимает строку «Границы» категории «Архитектура». Итог хода показывает `KindBoundary`, когда новую связь записала команда.

## Самопроверка

| Строка приёмки | Чем покрыта |
|---|---|
| Пункт связан с командой, снимком или местом в коде | `TestClaim_Validate`, `proof: seven states have words` |
| Запускает и записывает ядро | `TestVerify_CoreWritesTheResult` |
| Модель не может написать «пройдено» | `TestModelCannotSayPassed`, `TestStatus_ClaimWithoutLocalRecordIsUnchecked` |
| Изменился код — доказательство устарело | `TestStatus_CodeChangeMakesItStale`, `TestVerify_CodeChangedDuringTheRunIsStale` |
| Команда из Git — согласие каждый раз | `TestVerify_GitTaskAsksEveryTime`, `proof: foreign command has no always` |
| Коммит не закрывает недоказанное, человек может | `TestCommit_UnprovenStaysInTheCommit`, `TestPerson_ClosesUnproven` |
| Граница рисуется на карте | `borders: draw, reason, count of old links` |
| Хранится в `.orchestra.yml` | `TestBoundaryRPC_SetCheckRemove`, `TestDeny_LayersAreUnited` |
| Видна в документе | `borders: the document lists them` (задача 17, вместе с разделом этапа 3) |
| Новая запрещённая связь не проходит | `TestGate_EveryRouteIsChecked`, `TestGate_ChildLayerIsChecked` |
| Старая не мешает | `TestGate_OldCrossingMayBeEdited`, `TestBaseline_RuleSeenFirstMakesItsFindingsKnown` |
| Модель не может снять границу | `TestModelCannotChangeArchitecture`, `TestTurnEnd_SaysABoundaryWentAway` |
| Перед возвратом список из трёх частей | `TestPlan_FourVerdicts`, `TestRewind_ListNamesCommandsAndCommits`, `rewind: four lists and their words` |
| Изменённый с тех пор файл не перезаписывается | `TestPlan_EditBetweenTurnsBreaksTheChain`, `TestRestore_ChecksAgainBeforeEachWrite`, `TestRewind_OtherChatsFileIsLeft` |
| Возврат можно отменить | `TestUndo_ReturnsFilesAndConversation`, `TestRewind_UndoReturnsEverything` |
| Сколько правок модели принято в проекте | `TestOutcome_GoesToTheModelThatWroteTheVersion`, `model stats: plural forms in both languages` |
| Меньше пяти задач — ничего | `TestSummary_FourTasksIsNotEnoughFiveIs`, `TestModelStatsRPC_SilentBelowFive` |
| Данные не покидают компьютер, модель не меняется | `TestStats_NoNetworkNoTelemetry`, `model stats: the order and the choice stay` |
| Голос: речь, микрофон, размер | задачи 8 и 15, `docs/architecture/voice-trial.md` |
| Звук не покидает компьютер, текст сам не отправляется | в пробе сеть у процесса закрыта (задача 15); отправка появится только в плане самого голоса, если его решат делать |

**Граница честности:** команда в ходе с немедленной записью может сама записать запрещённую связь или изменить `.orchestra.yml`. Это показывается после, а не предотвращается: так решено в общей основе этапов.

## Решено без владельца

| Решение | Почему | Сколько стоит изменить |
|---|---|---|
| Новая связь считается по единицам: для Go — пакет, для остальных — файл | Одинаково в отчёте и в отказе | Одна функция `NewCrossings` |
| Импорты в тестах границу не нарушают | Так же считаются слои | Одно условие |
| Весь блок `architecture`, включая добавление границы, меняет только человек | Проще объяснить и проверить | Мало: ослабить сравнение |
| Списки границ из разных слоёв настроек складываются | Иначе местный файл молча снимает границу проекта | Мало |
| Граф недоступен — правка проходит с пометкой | Иначе работа встаёт на время построения графа | Одно условие |
| Возвращаются и непринятые правки, какими были на начало хода | Иначе черновик не подходит к возвращённому файлу | Средне: порядок в ядре и слова в окне |
| Файл, который переформатировала команда, не возвращается | Нельзя отличить команду от человека | Дорого: нужен учёт изменений от команд |
| Отмена возврата — до следующего сообщения | Дальше разговор уже другой | Средне |
| Файл до 8 МБ, всего 512 МБ на проект | Место на диске | Две константы |
| «Задача» — ход с решением человека; автоматически принятое не считается | Иначе полный доступ даёт всем 100 % | Мало; прежние события сохраняют вид решения |
| Доказательство стареет от любой правки кода, кроме текстов | Надёжнее угадывания, что задето; область сужает человек | Мало; точнее — после графа этапа 5 |
| Снимок и место в коде подтверждает человек | Сами по себе они ничего не проверяют | Мало |
| Пороги для голоса | Нужна мера до замера, а не после | Ничего |
