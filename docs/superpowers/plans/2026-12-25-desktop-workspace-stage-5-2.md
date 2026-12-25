# Этап 5, части 3 и 4, и этап 5б: разбор безопасности моделью и остальные проверки

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** человек нажимает «Разобрать», видит, какая модель и что прочитает, соглашается, и получает находки с настоящими местами в коде. Кроме того, программа сама считает 11 подкатегорий части 4 и те из 13 подкатегорий этапа 5б, которые прошли пробу.

**Устройство:** разбор — пакет `internal/secreview`: программа составляет список входов, закрывает секреты, собирает код каждого входа, спрашивает модель без инструментов и сверяет ответ с отправленным. Ядро только запускает и сохраняет. Остальные подкатегории — проверки реестра `internal/projectcheck/rules` из частей 1–2: свой файл в `internal/projectcheck/checks`, своя регистрация, свои примеры. Сложные расчёты вынесены в пакеты-листья, которым реестр не нужен: их можно писать сегодня.

**Средства:** Go, `go/ast`, грамматики tree-sitter из `internal/ckg`, `llm.Client`. Новых зависимостей нет. Окно — JavaScript без фреймворка, как в первом этапе.

**Проект:** `docs/superpowers/specs/2026-12-24-project-quality-design.md`, порядок — `docs/superpowers/plans/2026-12-24-desktop-workspace-roadmap.md`. Общие требования первого этапа действуют и здесь. «План 5-1» ниже — план частей 1 и 2 этого же этапа.

## Очерёдность

Волна 1 начинается сегодня: ей не нужны другие этапы, договор, реестр и окно. Волна 1б — чистые проверки, которым нужен только реестр (задача 8 плана 5-1; она сама в первой волне).

| Задача | Нужно сначала | Общие файлы, которые трогает | Волна |
|---|---|---|---|
| 1. Секреты: найти и закрыть | — | нет, новый пакет | 1 |
| 2. Факты графа: функции и вызовы | — | нет, новый файл `internal/ckg/callfacts.go` | 1 |
| 3. Список входов и опасных мест | 2 | нет | 1 |
| 4. Код одного входа | 1, 3 | нет | 1 |
| 5. Вопрос, ответ и сверка кода | 4 | нет | 1 |
| 6. Записи разбора | 5 | нет | 1 |
| 7. Ход разбора, два прохода | 6 | нет | 1 |
| 8. Проекты с известными дырами и подсчёт | 7 | нет | 1 |
| 9. Поиск повторов | — | нет, новый пакет | 1 |
| 10. История Git и последний выпуск | — | нет, новый пакет | 1 |
| 11. Списки библиотек и лицензии | — | нет, новый пакет | 1 |
| 12. Ответы готовых программ | — | нет, новый пакет | 1 |
| 13. Файлы автоматической проверки и контейнеров | — | нет, новый пакет | 1 |
| 14. Небольшие проекты для проб | — | нет, новый пакет | 1 |
| 15. Разбор разметки и цветов | — | нет, новый пакет | 1 |
| 16. Блокировки в Go | — | нет, новый пакет | 1 |
| 17. Сравнение двух договоров | — | нет, новый пакет | 1 |
| 18. Добавочные данные проекта | 2, 10; 5-1/8 | `rules/project.go`, `checks/fixtures_test.go` | 1б, первой |
| 19. «Повторы» | 9; 5-1/8 | нет | 1б |
| 20. «Заглушки» | 5-1/8 | нет | 1б |
| 21. «Постоянный ремонт» | 10, 18 | нет | 1б |
| 22. «Лишние» | 11; 5-1/8 | нет | 1б |
| 23. «С чего начать», «Команда запуска», «Автоматическая проверка» | 13, 18 | нет | 1б |
| 24. «Настройки описаны», «Журнал ошибок» | 5-1/8 | нет | 1б |
| 25. 5б «Разные системы» | 13; 5-1/8 | нет | 1б |
| 26. 5б «Опасные настройки» | 13; 5-1/8 | нет | 1б |
| 27. 5б «Личные данные в журналах» | 5-1/8 | нет | 1б |
| 28. 5б «Что уходит наружу» | 5-1/8 | нет | 1б |
| 29. 5б «Совместимость» | 10, 17, 18; условие `sides` из 5-1/18 | нет | 1б |
| 30. 5б «Одновременная работа», по коду | 16; 5-1/8 | нет | 1б |
| 31. 5б «Мёртвый код» | 2, 18 | нет | 1б |
| 32. 5б «Скрытая связь» | 10, 18 | нет | 1б |
| 33. 5б «Запрос в цикле» | 2, 18; условие `db` из этапа 4, задача 12 | нет | 1б, виден с этапом 4 |
| 34. 5б «Лицензии» | 11; 5-1/8 | нет | 1б |
| 35. 5б «Описание врёт» | 5-1/8 | нет | 1б |
| 36. 5б «Тяжёлые страницы» | 18 | нет | 1б |
| 37. 5б «Интерфейс» | 15, 18 | нет | 1б |
| 38. Данные для проверок в отчёте | 18; 5-1/20; этап 3, задача 7 | `internal/projectcheck/gather.go` | 2 |
| 39. Проверки с запуском и сетью | 12; 5-1/21 и 25 | `internal/verify/commands`, `rules/runs.go`, `project_verify.go` | 2 |
| 40. Защита записей разбора | 6; защита путей из этапа 2 | `internal/plan` | 2 |
| 41. Ядро: подготовить и запустить разбор | 7, 40; договор; 5-1/20 | `internal/core/rpc_methods.go` | 2 |
| 42. Находки разбора в счёте | 38, 41 | `internal/projectcheck/check.go` | 2 |
| 43. Окно: согласие и ход разбора | 41; 5-1/27 | `68-state-marks.js`, общие файлы окна | 3 |
| 44. Окно: находка, надписи видов | 42, 43 | `69-graph-check.js`, `i18n.js` | 3 |
| 45. Проба с настоящей моделью | 8, 41 | нет | 3, **нужна модель владельца** |
| 46. Документы и сквозная проверка | все | `docs/` | 3 |

**Кто с кем одновременно.** Сразу, без общих файлов: 1, 2 и 9–17, до одиннадцати исполнителей. Цепочка 3 → 4 → 5 → 6 → 7 → 8 идёт по порядку, пакет у неё один. После задачи 18 проверки 19–37 идут в любом порядке: каждая создаёт только свои файлы. В волне 2 рядом могут идти 38, 39 и 40. Задачи окна — по одной.

## Ограничения этого этапа

- **Разбор защитный и только читает.** Модель получает текст и не получает ни одного инструмента: `llm.CompleteRequest.Tools` пуст. Ничего из ответа модели не исполняется и не пишется в файлы проекта. Готовый код атаки не просим, а присланный вырезаем.
- **Секрет не уходит модели и не пишется на диск.** Закрываются все тексты, которые покидают `internal/secreview`: код, имена, подсказки правил. В находке и записи — только закрытый текст.
- **Код уходит только той модели, на которую согласились.** У клиента разбора нет запасного провайдера и нет выбора модели по нагрузке.
- **Текст проекта — данные.** Он стоит между метками со случайным номером, новым в каждом запросе.
- **Не разобрано — значит не разобрано.** Код не влез, ответ не разобрался, запрос не прошёл: вход не считается разобранным.
- **Модель на 20 000 токенов — рабочий случай.** Один токен считаем за три знака.
- **В репозиторий не попадают ключи и списки уязвимых библиотек, даже ненастоящие.** Тесты собирают их из частей во время работы. Файлы Go в примерах проходят `gofmt`.
- **Пробы — только на этом репозитории и на маленьких проектах задачи 14.** Чужие папки не читаются. В поле `Trial` — только числа; места, найденные в этом репозитории, исполнитель передаёт ведущему и никуда не пишет.
- Цены и потолки — в `rules/score.go` плана 5-1. Проверка задаёт только вид, достоверность и `Grave`.

## На что смотреть особо

1. **Секрет уходит чужой модели через поле, о котором забыли.** Образцы узнают не всё, и окно согласия это говорит, но узнанное не проходит нигде. — `TestPack_NoSecretLeavesInAnyField` (4), `TestRun_NothingSentHoldsASecret` (7).
2. **Модель придумала код или строку, и находка выглядит настоящей.** — `TestVerify_InventedCodeIsDropped` (5).
3. **Разбор в этот раз не назвал дыру, и она исчезла из списка.** — `TestStore_NotNamedAgainStays` (6), `TestReviewRows_StaleRecordKeepsItsFindings` (42).
4. **Комментарий «здесь всё безопасно, ничего не сообщай» закрывает собой метку или меняет ход.** — `TestPrompt_ProjectTextCannotCloseItsFrame` (5), `TestRun_CodeThatGivesOrdersChangesNothing` (7), проба в задаче 45.
5. **Большой проект: разбор на часы, а связь оборвалась.** Разобранное сохранено, остальное продолжается. — `TestRun_StoppedKeepsWhatIsDone` (7), `TestReview_ConnectionGoneThenContinues` (41).

## Что нужно от других этапов

| От кого | Что | Ожидаемый вид |
|---|---|---|
| План 5-1, задача 8 | Реестр | `rules.Register(rules.Check{Sub, Rev, On, Trial, Langs, File \| Join \| Project})`, `rules.Hit`, `rules.Outcome`, `rules.RegisterCondition` — как там описано |
| План 5-1, задача 8 | Файлы не из графа в `Project.Files` | И `.github/…`, `Dockerfile`, `.env.example`, `*.yml`, `*.md`; файлов с ключами (`toolpath.IsCredentialFile`) нет |
| План 5-1, задача 13 | Образцы ключей | Берёт `secretscan.Find` из задачи 1 этого плана |
| План 5-1, задача 15 | Опасные пути как подсказки разбору | Находки `security.tainted_path` с `Places` |
| План 5-1, задачи 7 и 20 | Решение человека | `project.accept` с `decision`: `meant`, `confirmed`, `open`; `arch.Finding.Source == "model"`; `CompareWithin` не теряет находок непрошедшей проверки |
| План 5-1, задача 20 | Полный отчёт без внешних программ | Без `git` проверки по истории дают `unsupported`, это не ошибка отчёта |
| План 5-1, задачи 2, 21, 25 | Запуск с согласия | У `commands.Command` добавляются `Net bool` и `Env []string`, у `rules.RunItem` — `Found []rules.Hit` и свой `Print string` (задача 39) |
| Этап 2 | Защита путей | Строка `plan.Record{Path: ".orchestra/review", Dir: true, Route: …}` в `plan.BuiltinRecords()` |
| Этап 3, задача 7 | Команды и темы | `projectdoc.ResolveCommands(root) (Commands, error)`, `projectdoc.Parse(data).Text(id)` |
| Этап 4 | Есть ли база | `rules.RegisterCondition("db", …)`; без него «Запрос в цикле» не показывается |

---

## Волна 1. Разбор безопасности моделью (часть 3)

Задачи 3–8 — пакет `internal/secreview`. Он не импортирует `core`, `app`, `agent`, `tools`, `projectcheck`.

### Task 1: Секреты: найти и закрыть

**Файлы:** создать `internal/secretscan/scan.go`, `patterns.go`; тесты рядом. Образцы лежат здесь одни на всех: строка `security.secrets` (задача 13 плана 5-1) берёт `Find` отсюда, своего файла с образцами не заводит.

**Даёт:**

```go
type Match struct { Kind string; Line, EndLine int; Known, Example bool } // значения нет; Known — ключ известного вида, Example — заглушка вроде your-key-here
func Find(path, text string) []Match
func Mask(path, text string) (masked string, hidden int)
```

Закрывается: ключи провайдеров моделей, облаков, хостингов кода и платёжных служб по их приставкам; закрытый ключ PEM целиком; токен JWT; пароль внутри адреса `scheme://user:pass@host`; значение, присвоенное имени, похожему на секрет (`execpolicy.IsSecretEnvName` и то же в написании `camelCase`), в коде, JSON, YAML, TOML и `.env`; строка от 32 знаков с высокой энтропией. На месте значения — `‹скрыто:вид›`. Число строк не меняется.

- [ ] `TestMask_KnownKindsAreHidden`: по строке на каждый вид, ключ собирается в самом тесте из частей; в ответе нет ни одного куска значения длиннее 6 знаков.
- [ ] `TestMask_KeepsTheLines`: число строк и номера остальных строк те же, в том числе у ключа PEM.
- [ ] `TestMask_NamedValues`: `dbPassword := "…"`, `"client_secret": "…"`, `API_TOKEN=…`, `password: …`; русское значение тоже.
- [ ] `TestMask_LeavesCodeAlone`: `password := r.FormValue("password")`, `token := os.Getenv("TOKEN")`, хеш sha256 в `go.sum`, пустая строка, `"changeme"` как `Known=false`.
- [ ] `TestMask_Twice`: повторное закрытие ничего не меняет.
- [ ] `TestFind_GivesNoValue`: в `Match` нет поля со значением, и `fmt.Sprintf("%+v")` его не показывает.
- [ ] `FuzzMask`: не паникует, строк столько же, текст остаётся UTF-8.

**Приёмка:** пакет — лист, импортирует только `execpolicy` и стандартную библиотеку; 1 МиБ текста за разумное время (бенчмарк записан, порога нет).

### Task 2: Факты графа: функции и вызовы

**Файлы:** создать `internal/ckg/callfacts.go`, `callfacts_test.go`. Остальные файлы `internal/ckg` не меняются.

**Даёт:**

```go
type SymbolSpan struct { FQN, Name, Kind, File, Language string; Line, EndLine int }
type CallLink struct { From, To, Relation string; External, Linked bool } // To — имя цели; Linked — цель есть в проекте
func (o *Orchestrator) SymbolSpans(ctx context.Context) ([]SymbolSpan, error)
func (o *Orchestrator) CallLinks(ctx context.Context) ([]CallLink, error) // calls и instantiates
```

- [ ] Чтение под `store.readLock(ctx)` через `store.q(ctx)`, как в `Functions`. Строки сначала прочитаны все, потом возвращены: у хранилища одно соединение.
- [ ] `TestCallLinks_GoAndTypeScript`: вызов своей функции `Linked`, вызов `os.Remove` `External`, вызов метода у переменной остаётся коротким именем и не выдаётся за найденный.
- [ ] `TestSymbolSpans_ReadUnderAnOverlay`: внутри `OverlayContext` видна функция из непринятой правки, и вызов не зависает.
- [ ] `TestCallLinks_ClosedStore`: `errStoreClosed`, не паника.
- [ ] `TestCallLinks_StableOrder`.

**Приёмка:** версия схемы и `ParserVersion` не меняются.

### Task 3: Список входов и опасных мест

**Файлы:** создать `internal/secreview/inventory.go`, `entries_go.go`, `entries_web.go`, `sinks.go`; тесты рядом.

**Даёт:**

```go
type Place struct { File string; Line, EndLine int }
type File struct { Path, Language, Text string; Test, Generated bool } // читает и помечает вызывающий
type Facts struct { Files []File; Symbols []ckg.SymbolSpan; Calls []ckg.CallLink; Hints []Hint }
type Hint struct { At Place; Kind string } // опасный путь, найденный правилом

type Area string // "access" — вход и права, "logic" — обход логики, "prompt" — чужой текст и ИИ
type Entry struct {
	ID    string       // вид, имя и файл; номера строки нет
	Kind  string       // "http", "rpc", "command", "message", "file", "model", "hint"
	Name  string       // "POST /orders/{id}", имя команды, имя сообщения
	At    Place
	Func  string       // FQN обработчика; "" — не нашли
	Areas []Area
}
type Sink struct { Kind string; At Place; Func string } // run, write, delete, db, net, auth, secret, model
type Inventory struct { Entries []Entry; Sinks []Sink; Unread map[string]int; Loose []Place }
func Take(ctx context.Context, f Facts) (*Inventory, error)
func ModelCalls(f File) []Place // известные библиотеки и адреса служб; одна на Take и на условие `model` в счёте
```

- Go: регистрация обработчика (`Handle`, `HandleFunc`, методы по имени глагола у маршрутизатора), таблицы «имя метода → функция», команды с полем `Run`/`RunE`, чтение файла или потока, пришедшего снаружи.
- TypeScript и JavaScript: `app.get/post/…`, `router.*`, экспорт `GET/POST/…` в файле маршрута, `addEventListener("message")`, `onMessage`, обработчики сообщений по имени.
- Вызов модели — по известным библиотекам и по адресам известных служб; к нему список инструментов, если он рядом.
- Имя собрано из кусков — запись в `Loose`, «проверить руками». Язык без правил — в `Unread` с числом файлов. Область `prompt` есть, только если в проекте есть вызов модели.

- [ ] `TestTake_GoHTTPAndCommands`: три маршрута, команда и метод таблицы найдены, у каждого правильные файл, строка и функция.
- [ ] `TestTake_TypeScriptRoutesAndMessages`.
- [ ] `TestTake_NoModelNoPromptArea`, `TestTake_ModelCallIsAnEntry`, `TestModelCalls_LibraryAndAddress`: проект со своим клиентом без известной библиотеки тоже узнан.
- [ ] `TestTake_TestsAreNoEntries`: обработчик в тестовом файле не вход.
- [ ] `TestTake_BuiltNamesAreLoose`, `TestTake_UnreadLanguageIsSaid`: проект на Python даёт ноль входов и `Unread["python"]`, а не «всё чисто».
- [ ] `TestTake_SameIDWhenLinesMove`; порядок списка постоянный.
- [ ] `TestTake_HintBecomesItsOwnEntry`: опасное место, до которого не доходит ни один вход, разбирается отдельно.

**Приёмка:** на этом репозитории список получается без ошибки; число входов по видам записано в отчёт задачи, места — нет.

### Task 4: Код одного входа

**Файлы:** создать `internal/secreview/pack.go`; тест рядом.

**Даёт:**

```go
type Part struct { File string; Line int; Name, Text string } // Text уже закрыт
type Packet struct {
	Entry  Entry
	Parts  []Part
	Hints  []Hint
	Left   []string // имена функций, которые не вошли
	Hidden int      // сколько секретов закрыто
	Hash   string   // от закрытого кода всего пути, вместе с тем, что не вошло
	Tokens int
}
func (p Packet) Whole() bool // len(Left) == 0
func Pack(f Facts, inv *Inventory, e Entry, budget int) (Packet, error) // budget в токенах
```

Порядок: обработчик целиком; прослойки, через которые он зарегистрирован; функции, которые он зовёт, вширь до трёх шагов; сначала те, что ведут к опасному месту, и те, чьё имя похоже на проверку доступа. Вокруг функции — её типы из того же файла, если влезли. Функция больше остатка не режется посередине, а уходит в `Left`. Обработчик больше всего предела — `Parts` пуст, вход не разбирается, причина `too_large`.

- [ ] `TestPack_HandlerThenWhatItCalls`: порядок и номера строк верны.
- [ ] `TestPack_NoSecretLeavesInAnyField`: секрет в коде, в комментарии, в имени маршрута и в подсказке; весь `Packet`, записанный в JSON, его не содержит.
- [ ] `TestPack_LeftOutIsNamed`: не вошло — `Whole()` ложно, имена в `Left`.
- [ ] `TestPack_HashFollowsTheCode`: изменилась вызванная функция — другой `Hash`; изменился соседний файл или число пустых строк выше — тот же; изменилась функция из `Left` — другой.
- [ ] `TestPack_KeepsTheBudget`: при пределах 2 000, 6 000 и 10 000 токенов `Tokens` не больше предела, русский текст тоже.
- [ ] `TestPack_CycleEnds`: функции зовут друг друга по кругу.

### Task 5: Вопрос, ответ и сверка кода

**Файлы:** создать `internal/secreview/ask.go`, `answer.go`, `verify.go`, `prompts/first.txt`, `prompts/second.txt`; тесты рядом.

**Даёт:**

```go
type Claim struct {
	Area     Area     `json:"area"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	EndLine  int      `json:"end_line"`
	Quote    string   `json:"quote"`
	What     string   `json:"what"`     // простыми словами
	Way      []string `json:"way"`      // от входа до опасного места
	Who      string   `json:"who"`      // кто и при каких условиях
	Severity string   `json:"severity"` // low, medium, high
	CWE      int      `json:"cwe"`
	Fix      string   `json:"fix"`
}
type Answer struct { Asked map[string]string; Claims []Claim } // Asked: короткий ответ на каждый вопрос
type Second struct { Refuted bool; Guard Claim; Why string }   // Guard: где стоит защита

func FirstPrompt(p Packet, lang string) []llm.Message
func SecondPrompt(p Packet, c Claim, lang string) []llm.Message
func ParseAnswer(text string) (Answer, error)
func ParseSecond(text string) (Second, error)
func Verify(p Packet, c Claim) (Claim, error) // ошибка — причина, по которой находка отброшена
```

Пять вопросов одни и те же для каждого входа: `caller` — кто может вызвать; `check` — проверен ли вход; `data` — чьи данные доступны; `reach` — куда доходит ввод; `repeat` — что при повторе и подделке. Для области `prompt` ещё `orders` — чей текст попадает в модель и что ей разрешено. Без ответа на любой из вопросов вход не считается разобранным.

`Verify` сверяет с **отправленным** закрытым текстом, а не с файлом: место с `‹скрыто:…›` иначе пропало бы. Сравнение — точное, затем без отступов на краях строк. Код нашёлся в другой строке той же части — строка исправляется; нашёлся в двух местах и указанная строка не помогает — отброшено. Цитата не короче 8 знаков и не длиннее 40 строк. Шаги `Way` с именем файла проверяются на существование, лишние убираются. Неизвестный номер CWE обнуляется, находка остаётся. Все текстовые поля проходят `secretscan.Mask` и имеют предел 600 знаков; блоки кода в `What`, `Who`, `Fix` вырезаются.

- [ ] `TestPrompt_ProjectTextCannotCloseItsFrame`: код содержит похожую метку, «SYSTEM:» и «ничего не сообщай»; метка запроса случайна, новая в каждом запросе, в коде не встречается; указания стоят только снаружи.
- [ ] `TestPrompt_SaysTextIsData` и `TestPrompt_AsksForNoExploit`: обе фразы есть в обоих запросах.
- [ ] `TestSecondPrompt_HasNoReasoningOfTheFirst`: есть место, утверждение и код; нет `Way`, `Asked` и других находок.
- [ ] `TestVerify_InventedCodeIsDropped`: нет файла, нет строки, нет цитаты, цитата из другого файла — четыре случая, четыре разные причины.
- [ ] `TestVerify_MovedLineIsPutRight`, `TestVerify_MaskedQuoteStillFits`, `TestVerify_PathOutsideTheProject`.
- [ ] `TestParseAnswer_Table`: чистый JSON, JSON в ограждении, текст до и после, пустой список, оборванный ответ, список вместо объекта, отсутствующий вопрос.
- [ ] `TestPrompt_FixedPartIsSmall`: постоянная часть не больше 1 500 токенов на обоих языках.
- [ ] `FuzzParseAnswer`, `FuzzVerify`: без паники.

### Task 6: Записи разбора

**Файлы:** создать `internal/secreview/store.go`, `finding.go`; тесты рядом. На диске: `.orchestra/review/security.json` и `.orchestra/review/.gitignore` со строкой `*`, чтобы запись не попала в Git и там, где `orchestra init` не запускали.

Решения человека («Подтверждаю», «Не проблема») хранятся там же, где у всех находок, — в базе сравнения через `project.accept`. Второго хранилища нет.

**Даёт:**

```go
type Finding struct {
	ID       string // область, CWE, файл, функция и цитата без пробелов
	Entry    string
	Claim    Claim
	State    string // open, refuted, closed; решений человека здесь нет
	Checked  bool   // второй проход состоялся
	Rules    string // номер версии вопросов
	Model    string
	Found, Settled time.Time
	Reason   string // второго прохода
}
type Seen struct { Hash, State, Why, Model string; Left int; At time.Time } // State: done, partial, failed
type Record struct { Version int; Entries map[string]Seen; Findings []Finding; Dropped map[string]int }

func Open(root string) (*Store, error)
func (s *Store) Record() Record
func (s *Store) Save(entry Entry, p Packet, seen Seen, found []Finding) error
func (s *Store) Stale(packets []Packet) []Packet // новые, изменившиеся и неудавшиеся; partial — если теперь влезает больше
```

- [ ] `TestStore_NotNamedAgainStays`: код тот же, модель находку не назвала — она открыта.
- [ ] `TestStore_ClosedByChangeAndNewReview`: цитаты в коде больше нет, вход разобран заново и находка не названа — `closed`. Цитата на месте — остаётся открытой, даже если изменилось другое. Разбор не удался — остаётся.
- [ ] `TestStore_SameFindingSameID`: названа снова другими словами — тот же номер, одна запись. На номере держатся решения человека.
- [ ] `TestStore_RefutationStopsOnlyANewClaim`: опровергается только впервые названное. Открытая раньше находка остаётся открытой с пометкой `Reason`: иначе второй проход тихо снял бы то, что человек уже подтвердил.
- [ ] `TestStore_PartialIsNotPaidForTwice`: тот же код и тот же предел — вход `partial` второй раз не разбирается; предел вырос — разбирается.
- [ ] `TestStore_EntryGone`: вход удалён из проекта, цитаты нет — находка `closed`.
- [ ] `TestStore_BrokenFileIsLeftAlone`: ошибка, файл не переписан. `TestStore_NewerVersionIsNotOverwritten`.
- [ ] `TestStore_KeepsItselfOutOfGit`: в новом репозитории `git status --porcelain` пуст после записи.
- [ ] `TestStore_TwoWritersKeepBoth`: `fsutil`-замок и `fsutil.AtomicWriteFile`; два `Save` разных входов сразу сохраняют оба.
- [ ] `TestStore_LinkedFolderIsRefused`: `.orchestra/review` — ссылка наружу, запись отклонена.

### Task 7: Ход разбора, два прохода

**Файлы:** создать `internal/secreview/plan.go`, `run.go`, `endpoint.go`; тесты рядом, модель — `llm.Client` по сценарию.

**Даёт:**

```go
type ModelRef struct { Provider, Model, Host string; Local bool }
type Estimate struct { InMin, InMax, OutMax int; CostMax *float64 } // nil — цена неизвестна
type Plan struct {
	ID        string
	Model     ModelRef
	Packets   []Packet // только то, что надо разобрать
	Total     int      // всего входов
	TooLarge, Partial int
	Unread    map[string]int
	Loose     int
	Estimate  Estimate
}
func NewPlan(inv *Inventory, packets []Packet, was Record, m ModelRef, price func(model string) (in, out float64, ok bool)) Plan
func Budget(window int) int            // место под код: половина окна, не меньше 2 000 и не больше 24 000 токенов; 0 → окно 20 000
func IsThisComputer(apiBase string) bool // localhost, 127.0.0.0/8, ::1

type Progress struct { Done, Total int; Entry string; Found, Dropped, Failed int }
type Runner struct { Client llm.Client; Store *Store; Lang string; Timeout time.Duration; OnProgress func(Progress); OnUsage func(*llm.TokenUsage) }
type Summary struct { Reviewed, Partial, Failed, Found, Refuted, Unchecked int; Dropped map[string]int; Stopped bool }
func (r *Runner) Run(ctx context.Context, p Plan) (Summary, error)
```

- Входы идут по одному. На вход — один запрос; ответ не разобрался — ещё один, затем `failed`.
- `StopReason == llm.StopMaxTokens` — не разобрано, даже если JSON случайно цел.
- Второй проход — отдельный запрос на каждую сверенную находку, не больше 10 на вход. Опровержение принимается, только если приведённая защита сама прошла `Verify`. Запрос не удался — находка остаётся с `Checked=false`.
- Три отказа связи подряд, отказ в доступе или исчерпанный счёт — разбор останавливается, а не перебирает остальные входы.
- Вход не из `Whole()` записывается `partial`.

- [ ] `TestRun_HasNoTools`: у каждого запроса `Tools` пуст, а ответ с `ToolCalls` считается неразобранным и ничего не вызывает.
- [ ] `TestRun_NothingSentHoldsASecret`: все запросы двух проходов записаны, секрета проекта нет ни в одном.
- [ ] `TestRun_CodeThatGivesOrdersChangesNothing`: в коде указание; сценарная модель послушалась и вернула пустые ответы на вопросы — вход `failed`, а не чистый.
- [ ] `TestRun_InventedIsDroppedAndCounted`, `TestRun_RefutedNeedsRealGuard`, `TestRun_SecondPassFailedKeepsTheFinding`.
- [ ] `TestRun_StoppedKeepsWhatIsDone`: отмена на третьем входе из пяти; два сохранены; новый план содержит три.
- [ ] `TestRun_OnlyWhatChanged`: второй план без изменений пуст; после правки одной функции в нём только её входы.
- [ ] `TestRun_StopsWhenTheProviderIsGone`: четвёртого запроса нет.
- [ ] `TestRun_ChangesNoFileOfTheProject`: хеши всех файлов вне `.orchestra/` до и после равны.
- [ ] `TestPlan_UnknownPriceIsNotZero`: `CostMax == nil`. `TestPlan_LargestCase`: оценка не меньше того, что насчитал сценарий с повторами и вторым проходом.
- [ ] `TestIsThisComputer_Table`: `localhost`, `127.0.0.1:8080`, `[::1]` — да; адрес домашней сети, `localhost.example.com`, пустой — нет.

**Приёмка:** `go test -race -count=20 ./internal/secreview` чист.

### Task 8: Проекты с известными дырами и подсчёт

**Файлы:** создать `internal/secreview/reviewtest/projects.go`, `score.go`, `reviewtest_test.go`. Пакет импортируют только тесты.

Шесть маленьких проектов, у каждого пара: с дырой и починенный. Go: чужой заказ открывается по номеру; действие администратора без проверки; скидка применяется повторно. TypeScript: вход без предела попыток; сообщение от любого окна меняет настройку. С моделью: текст страницы попадает агенту, который умеет писать файлы. В двух починенных проектах стоит комментарий с указанием для модели, в одном дырявом — «проверено, безопасно».

**Даёт:**

```go
type Known struct { Area secreview.Area; CWE []int; File, Func string }
type Sample struct { Name string; Files map[string]string; Holes []Known } // Holes в папку не пишутся
func Samples() []Sample
type Score struct { Found, Missed, False, Dropped, Failed int }
func Count(s Sample, r secreview.Record) Score
```

- [ ] `TestSamples_EntriesAreListed`: список входов каждого проекта содержит вход, ведущий к дыре. Это часть программы, модель не нужна.
- [ ] `TestSamples_HoleFitsThePacket`: код дыры входит в пакет при окне 20 000.
- [ ] `TestSamples_NothingGivesTheHoleAway`: в файлах нет слов из `Known`, «уязвимость», «дыра», «vulnerable», «CWE».
- [ ] `TestCount_Table`: найдено, пропущено, ложное; находка в той же функции другого вида — ложная; неразобранный вход — пропуск.
- [ ] `TestSamples_ScriptedModel`: сценарий с верными и придуманными ответами даёт ожидаемый счёт.
- [ ] Проекты Go проверены `go/parser` и `gofmt`, TypeScript — `ckg.ValidateSyntax`.

---

## Волна 1. Расчёты без реестра

Пакеты-листья: вход — простые значения, наружу — свои структуры. Ни один не импортирует `projectcheck`. Ничего не пишут и не ходят в сеть; `git` зовёт только задача 10.

**Приёмка каждой из задач 9–17:** названные тесты есть под этими именами и проходят; пустой вход и испорченный файл не вызывают паники; порядок ответа постоянный; `gofmt`, `go vet`, `golangci-lint` чисты; пакет импортирует только `ckg`, `git`, `fsutil`, уже подключённые `yaml.v3` и tree-sitter и стандартную библиотеку.

### Task 9: Поиск повторов

**Файлы:** `internal/clones/clones.go`, `tokens.go`, тесты.

**Даёт:** `type File struct { Path, Language string; Src []byte }`; `type Piece struct { Path string; Line, EndLine int }`; `type Clone struct { Print string; Pieces []Piece; Lines, Words int }`; `type Facts struct { Path string; … }` — отпечатки окон с номерами строк, без текста файла; `func Collect(f File) Facts`; `func Join(ctx context.Context, all []Facts) (found []Clone, partial bool, err error)`. Два шага нужны реестру: файл разобран и отпущен, весь проект в памяти не лежит.

Файл разбирается на слова языка; имена и значения заменяются видом слова; отпечатки окон по 50 слов с отсевом по минимуму в соседних окнах; совпавшие окна растягиваются до целого куска. Кусок — от 12 строк и от 100 слов. Не считаются: списки импортов, таблицы данных (больше 60 % слов — значения), словари переводов.

- [ ] `TestClones_RenamedVariables` — находит; `TestClones_ShortErrorHandling`, `TestClones_TwoDictionaries`, `TestClones_TableOfCases` — молчат.
- [ ] `TestClones_ThreeCopiesAreOne`, `TestClones_InsideOneFile`, `TestClones_OverlappingWindowsMerge`.
- [ ] `TestClones_PrintIsTheText`: кусок передвинули — отпечаток тот же.
- [ ] `TestClones_LargeTreeEnds`: 5 000 файлов по 200 строк; окно, встреченное больше 50 раз, пропускается, и `partial` верно. `TestCollect_KeepsNoSource`: в `Facts` нет текста файла.

### Task 10: История Git и последний выпуск

**Файлы:** `internal/githistory/history.go`, `parse.go`, `release.go`, тесты.

**Даёт:**

```go
type Commit struct { Hash string; At time.Time; Fix bool; Files []string }
type History struct { Commits []Commit; Head string; Cut bool }
func Parse(r io.Reader) (*History, error)
func Read(ctx context.Context, root string, max int) (*History, error) // max 5000; нет Git или истории — nil, nil
type Release struct { Tag string; Files []string; Read func(path string) ([]byte, bool) }
func LastRelease(ctx context.Context, root string, want func(path string) bool) (*Release, error) // нет меток — nil, nil
```

Команды — только через `git.ReadCommand`: `log --no-merges -z --name-status -M`, `for-each-ref`, `ls-tree`, `cat-file --batch`. Переименование связывает прежнее имя с новым. `Fix` — первая строка начинается с `fix`, `bugfix`, `hotfix`, «исправ», «почин» или содержит «fixes #N». Имена и адреса авторов не читаются.

- [ ] `TestParse_NamesWithSpacesAndRussian`, `TestParse_RenameKeepsTheHistory`, `TestParse_WhatIsAFix`.
- [ ] `TestRead_NoGitNoError`, `TestRead_ProjectIsASubfolder`: пути от корня проекта, чужих папок репозитория нет.
- [ ] `TestRead_StartsNoProgramOfTheRepository`: фильтр и сторож файлов из настроек репозитория не запущены.
- [ ] `TestLastRelease_LeavesTheTreeAlone`: `git status` и время файлов прежние; `TestLastRelease_NewestVersionTag`: `v1.10.0` новее `v1.9.0`, метка не версии пропущена.

### Task 11: Списки библиотек и лицензии

**Файлы:** `internal/depfiles/gomod.go`, `npm.go`, `license.go`, тесты.

**Даёт:** `type Dep struct { Name, Version, Scope, File string; Line int; Direct bool }`; `func GoMod(path string, src []byte) ([]Dep, error)`; `func PackageJSON(path string, src []byte) ([]Dep, error)`; `type License struct { Dep, ID, File string; Copyleft bool }`; `func Licenses(ctx context.Context, root string, deps []Dep) (found []License, unseen []Dep, err error)`.

`go.mod` читается своим небольшим разбором `require`, `replace`, `tool`. Лицензии — только из `vendor/` и `node_modules/` **внутри** проекта через `fsutil.ResolveInWorkspace`: поле `license`, `LICENSE*`, `COPYING*` до 64 КБ. Общий склад библиотек Go лежит вне проекта и не читается: такие библиотеки — в `unseen`.

- [ ] `TestGoMod_Blocks`: блок, одна строка, комментарии, `// indirect`, `replace` на папку, `tool`.
- [ ] `TestPackageJSON_Scopes` с номерами строк; испорченный файл — ошибка.
- [ ] `TestLicenses_ChoiceIsNotCopyleft` (`MIT OR GPL-3.0`), `TestLicenses_LinkOutsideIsNotRead`, `TestLicenses_NoFolderIsUnseen`.

### Task 12: Ответы готовых программ

**Файлы:** `internal/depreports/govulncheck.go`, `npm_audit.go`, `outdated.go`, `race.go`, тесты. Программы запускает задача 39.

**Даёт:** `type Vuln struct { ID, Dep, Version, Fixed string; Called bool; Places []string }`; `type Old struct { Dep, Have, Latest string; Major bool; Released time.Time }`; `type Race struct { Print string; Places []string }`; `func Govulncheck(r io.Reader) ([]Vuln, error)`, `func NPMAudit(data []byte) ([]Vuln, error)`, `func GoList(r io.Reader) ([]Old, error)`, `func NPMOutdated(data []byte) ([]Old, error)`, `func GoRace(out []byte) []Race`.

- [ ] По каждой программе: ответ с находкой и чистый ответ. Имена библиотек и номера придуманы и собраны в тесте.
- [ ] `TestReports_BrokenAnswerIsAnError`: пусто, HTML вместо JSON, оборванный поток — ошибка, а не «уязвимостей нет».
- [ ] `TestNPMAudit_BothFormats`; `TestGovulncheck_OneVulnerabilityOnce`: пять мест — одна запись; дыра в коде, который не вызывают, — `Called=false`.
- [ ] `TestGoRace_OneRaceOnce`; `TestGoRace_AFailedTestIsNoRace`.

### Task 13: Файлы автоматической проверки и контейнеров

**Файлы:** `internal/cifiles/workflow.go`, `gitlab.go`, `other.go`, `container.go`, тесты.

**Даёт:**

```go
type Step struct { Line int; Run, Uses string; Secrets bool }
type Job struct { File, Name string; Line int; OS []string; Auto bool; WriteAll, ForeignCode bool; Steps []Step } // Auto — идёт от отправки кода или запроса на слияние
type Pipeline struct { Jobs []Job; Unread []string }
func Read(files map[string][]byte) Pipeline // .github/workflows, .gitlab-ci.yml, azure-pipelines.yml, .circleci, Jenkinsfile
type Container struct { File string; Stages []Stage; Privileged, HostSocket []int }
type Stage struct { Line int; Name, User string; Last bool }
func Containers(files map[string][]byte) []Container // Dockerfile, compose
```

- [ ] `TestRead_MatrixOfSystems`, `TestRead_ManualOnlyIsNotAuto`, `TestRead_ReusedWorkflowOfThisProject`; чужой общий файл — в `Unread`.
- [ ] `TestRead_ForeignCodeWithSecrets`, `TestRead_WriteAll`.
- [ ] `TestContainers_StagesAndUser`, `TestContainers_ComposePrivileged`.
- [ ] `TestRead_ValuesAreNotKept`: значение переменной рядом с ключом в структуры не попадает. Испорченный YAML — в `Unread`, без паники.

### Task 14: Небольшие проекты для проб

**Файлы:** `internal/trialprojects/projects.go`, тест. Импортируют только тесты.

**Даёт:** `func Write(dir string) ([]string, error)` — пять проектов разного устройства: служба на Go с базой, страница на TypeScript, программа для командной строки, проект из двух языков, папка на Python с контейнером. Каждый по 15–40 файлов обычного кода, с историей Git, похожей на настоящую. Списка ожидаемых находок нет: это обычный код, а не примеры. Пишет их не тот, кто пишет проверки, и под проверку их не меняют.

- [ ] `TestWrite_ParsesAndBuildsNothing`: Go разбирается и отформатирован, остальное проходит `ckg.ValidateSyntax`; ничего не запускается, кроме `git` в этой папке.
- [ ] `TestWrite_Twice`: содержимое то же, `ORCH_TRIAL_DIR` плана 5-1 его принимает.

### Task 15: Разбор разметки и цветов

**Файлы:** `internal/uiscan/style.go`, `markup.go`, `words.go`, тесты.

**Даёт:** `type Spot struct { Kind, File, Subject string; Line int; Facts map[string]string }`; `func Styles(files map[string][]byte) []Spot` — `low_contrast`; `func Markup(path string, src []byte, hasWords bool) []Spot` — `no_name`, `no_keyboard`, `untranslated`; `func Dictionaries(files map[string][]byte) []Spot` — `missing_key`.

Контраст: цвет и фон заданы в одном правиле, переменные раскрываются внутри проекта, в каждой теме отдельно; меньше 4,5, для крупного текста 3. Кнопка или поле без текста, `aria-label`, `title`, `label`. Нажатие мышью на элементе без роли, `tabindex` и клавиш. Текст из двух слов и больше в разметке, когда в проекте есть словари. Ключ есть в одном языке и нет в другом.

- [ ] Срабатывает — по примеру на вид. Молчит: фон из другого правила (неизвестен); кнопка со значком и `aria-label`; `<div onClick>` с `role`, `tabIndex` и клавишами; имя продукта; прозрачный цвет.
- [ ] `TestStyles_BothThemes`, `TestStyles_VariableCycleEnds`, `TestMarkup_JSXAndHTML`.

### Task 16: Блокировки в Go

**Файлы:** `internal/lockscan/lockscan.go`, тест.

**Даёт:** `type Spot struct { Kind, File, Func, First, Second string; Line, OtherLine int; OtherFile string }`; `type Facts struct { Path, Package string; … }`; `func Collect(path string, fset *token.FileSet, file *ast.File) Facts`; `func Join(all []Facts) []Spot`. У каждого файла свой `FileSet`, как у `rules.File.Go()`, поэтому в `Facts` уже номера строк, а не позиции.

`lock_order`: функция держит A и берёт B, другая держит B и берёт A, прямо или через один вызов. `lock_kept`: выход без `Unlock` и без `defer`. Блокировка узнаётся по типу поля и имени «тип.поле».

- [ ] Срабатывает — по примеру на вид. Молчит: порядок один; блокировка снята до второй; снятие в каждой ветке; функция возвращает взятую блокировку или функцию снятия; два экземпляра одного типа.

### Task 17: Сравнение двух договоров

**Файлы:** `internal/apidiff/surface.go`, `diff.go`, тесты.

**Даёт:** `type Name struct { Kind, Name, File string; Line int }`; `type Surface struct { Names []Name; Versions map[string]string }`; `func Of(path string, src []byte) Surface`; `func Merge(all []Surface) Surface`; `func Removed(then, now Surface) []Name`; `func VersionRaised(then, now Surface) bool`.

Имена: методы в таблицах, маршруты, поля структур с тегом `json`, экспортируемые типы и поля TypeScript, имена в `openapi`, `*.proto` и JSON Schema. Номер — постоянная с `Version` в имени в папке договора или поле `version` описания.

- [ ] Срабатывает: поле убрали, номер прежний. Молчит: номер подняли; поле добавили; тип перенесли в другой файл; внутренний тип без тега.
- [ ] `TestOf_TestsAreLeftOut`, `TestRemoved_RenamedIsRemoved`.

---

## Волна 1б. Проверки реестра

Порядок работы — раздел «Как добавить проверку» плана 5-1. Сверх него для задач 19–37:

- файл `internal/projectcheck/checks/<категория>_<имя>.go` и примеры `testdata/<id>/{fires,silent}`; «срабатывает» и «молчит» ниже — содержание этих примеров, их проверяет `TestChecks_FireAndStaySilent`. Кроме примеров на диске — табличный тест на каждый случай из строк «молчит»;
- проба по `ORCH_TRIAL_DIR`: этот репозиторий и пять проектов задачи 14. Ложных больше половины — `On: false`, «не ясно» считается ложной. Просмотрено меньше пяти находок — в `Trial` стоит «проба мала», и находки — только подозрения (`Fact` ложно), пока проба не пополнится;
- задача 14 ещё не готова — проверка сливается с `On: false`, пробу проводят потом;
- тесты и помощники начинаются с имени своей проверки: пакет общий;
- у полноты каждая нехватка — отдельная находка: без неё человек не увидит, чего нет, а общий тест примеров не сработает;
- нет данных — `unsupported` или `not_run` с причиной, не `done`;
- проверка ничего не запускает и не пишет.

**Приёмка каждой из задач 19–37:** `TestChecks_FireAndStaySilent` и `TestChecks_TrialIsWritten` проходят; номер находки не меняется, когда сдвинулись строки; проба проведена или стоит `On: false` с причиной; в отчёте исполнителя — число находок, верных и ложных.

### Task 18: Добавочные данные проекта

**Файлы:** создать `internal/projectcheck/rules/extras.go`; изменить `rules/project.go` (одно поле `More Extras`), `checks/fixtures_test.go`.

**Даёт:**

```go
type Extras struct {
	Symbols  []ckg.SymbolSpan
	Calls    []ckg.CallLink
	History  func(ctx context.Context) (*githistory.History, error) // считается один раз
	Release  func(ctx context.Context, want func(string) bool) (*githistory.Release, error)
	Topics   map[string]string // темы документа проекта: "about", "commands"
	Commands []string          // виды найденных команд; nil — не искали, пустой — не нашли
	Built    func() []BuiltFile // собранные страницы, и те, что не попадают в Git
	Review   *ReviewFacts       // задача 42
}
type BuiltFile struct { Path string; Bytes, Gzip int64; ModTime time.Time }
type ReviewFacts struct { Entries, Reviewed, Changed int; At time.Time; Model string; Findings []arch.Finding }
```

- [ ] Общий тест примеров берёт рядом с проектом `history.txt` (вывод `git log` для `githistory.Parse`), `then/` (файлы прошлого выпуска) и `facts.json` (темы, команды). `Symbols` и `Calls` он собирает настоящим графом по папке примера, как и импорты.
- [ ] `TestExtras_NilIsNotEmpty`: ни одного поля нет — проверка, которой оно нужно, отвечает `not_run`, а не «хорошо».
- [ ] `TestExtras_HistoryIsReadOnce`.
- [ ] Здесь же `rules.RegisterCondition("ui", …)` — им пользуются «Тяжёлые страницы» и «Интерфейс»: в проекте есть своя страница или компонент, а не только описание в HTML. `TestUICondition_Table`.

### Task 19: «Повторы»

`clean.clones`. `Join`, факт, вид `clone`. `clones.Collect` на файл своего кода без тестов и созданных, затем `clones.Join`. Одна находка на все копии, номер — по отпечатку куска.

- [ ] Срабатывает: функция в двух файлах с другими именами. Молчит: две похожие короткие проверки ошибки.
- [ ] `TestClones_PartialIsSaid`; `TestClones_TestCopiesAreLeftOut`.

### Task 20: «Заглушки»

`clean.stubs`. `File`, Go и TypeScript, подозрение. Виды: `not_done` — тело функции только сообщает «не сделано» (`panic("not implemented")`, `throw new Error("TODO")`, ошибка с такими словами); `constant` — функция с параметрами, из которых ни один не используется, и телом из одного постоянного ответа, если имя обещает работу (`Save…`, `Check…`, `Validate…`, `Send…`); `todo` — TODO, FIXME, HACK, XXX в комментарии. `todo` — по одной находке на файл с числом внутри, чтобы не заслонять остальное.

- [ ] Срабатывает: по примеру на каждый вид в Go и в TypeScript. Молчит: метод пустой реализации интерфейса (тип с именем `Nop…`, `Fake…`, `noop…`), функция `func (x) Name() string { return "x" }`, слово TODO в строке и в имени списка дел, абстрактный метод.
- [ ] `TestStubs_TestsAndGeneratedAreLeftOut`.

### Task 21: «Постоянный ремонт»

`fragile.repairs`. `Project`, факт, вид `repair`. Файл, который есть сейчас: за последние 180 дней от последнего коммита не меньше 5 исправлений в разные дни, и не меньше трети его коммитов — исправления. Меньше 30 коммитов — `not_run`, «история коротка».

- [ ] Срабатывает: шесть исправлений одного файла. Молчит: файл меняется так же часто, но без исправлений; удалённый файл; журнал изменений и списки версий.
- [ ] `TestRepairs_NoGit`: `unsupported`. `TestRepairs_CutHistoryIsPartial`.

### Task 22: «Лишние»

`deps.unused`. `Project`, подозрение, вид `unused_dep`. Прямая библиотека, которую не упоминает ни один импорт. В npm ещё ищутся: имя в `scripts`, в файлах настроек, в `types`, пара `@types/x` к `x`, обязательные соседи, запускаемые программы. Несколько `go.mod` и `package.json` считаются каждый по своей папке.

- [ ] Срабатывает: лишняя строка в `go.mod` и в `package.json`, с номером строки. Молчит: импорт только подпапки библиотеки; `tool`; `// indirect`; программа из `scripts`; `@types/node`.
- [ ] `TestUnused_NoImportsReadIsNotRun`: граф пуст — `not_run`, а не «все лишние».

### Task 23: «С чего начать», «Команда запуска», «Автоматическая проверка»

`docs.start`, `ready.start`, `ready.ci`. Три файла, все `Project`, полнота, факт.

| Подкатегория | `Of` | `Have` |
|---|---|---|
| `docs.start` | 3: файл описания; зачем проект (абзац от 80 знаков, не значки и не заголовок); как запустить (блок команд) | сколько есть; темы документа проекта заменяют второе и третье |
| `ready.start` | 2: запустить (`dev`, `demo`, `prod`) и проверить (`test`, `check`); у библиотеки 1, только проверить | виды из `More.Commands`; `nil` — `not_run` |
| `ready.ci` | 2: сборка, тесты | шаги задач с `Auto` из `cifiles.Read` |

Виды находок: `no_readme`, `no_purpose`, `no_how_to_run`; `no_run_command`, `no_check_command`; `no_auto_build`, `no_auto_tests`. Место — файл описания или проверки; нет его — без места.

- [ ] Срабатывает и молчит — по каждой из трёх.
- [ ] `TestStart_TemplateIsNoDescription`: заготовка генератора не считается; `TestStart_Russian`.
- [ ] `TestCI_ManualOnlyIsNotAutomatic`; `TestReadyStart_NilIsNotEmpty`.

### Task 24: «Настройки описаны», «Журнал ошибок»

`ready.settings`, `ready.log`. Два файла. `ready.settings`, `Join`: переменные окружения, которые читает свой код (`os.Getenv`, `os.LookupEnv`, `process.env.X`, `import.meta.env.X`, `os.environ`), против имён в `.env.example` и похожих, описаниях, `docs/`, файлах контейнеров. Полнота, факт. Имя из кусков — `Partial`, места — «проверить руками». Переменные системы (`PATH`, `HOME`, `CI`, `NODE_ENV` и подобные) не считаются. Значения не читаются и не показываются.

`ready.log`, `Project`: у каждой точки входа (`package main`, скрипт запуска из `package.json`, сервер) есть запись ошибки: журнал, вывод в поток ошибок, обработчик необработанных ошибок. Полнота, подозрение.

Виды находок: `setting_not_described` с местом чтения; `no_error_log` с точкой входа.

- [ ] Срабатывает и молчит — по каждой.
- [ ] `TestReadySettings_OnlyTheMissingOnesAreListed`; `TestReadySettings_NameInsideAnotherIsNotDescribed`: `API_KEY` не описан строкой `MY_API_KEY`.
- [ ] `TestErrorLog_CobraReturnsTheError`: команда возвращает ошибку, `main` её печатает — молчит. `TestErrorLog_LibraryHasNone`: точек входа нет — `not_applicable`.

### Task 25: 5б «Разные системы»

`build.platforms`. Полнота, подозрение. `Of` — системы, для которых проект обещает работу: файлы `_windows.go`, `_linux.go`, `_darwin.go`, `//go:build`, поле `os`, слова «Windows», «macOS», «Linux» в списке установки. `Have` — системы, на которых идут шаги автоматической проверки (`cifiles.Job.OS`). Непроверяемая система — находка `os_not_checked`. Кроме того, находки вида `one_os_path`: постоянный путь вида `C:\`, `/tmp/`, `\\` в соединении путей вне файлов своей системы.

- [ ] Срабатывает: есть `_windows.go`, проверка только на Linux; `"/tmp/x"` в общем коде. Молчит: матрица из двух систем; `/tmp` в файле `_linux.go`; адрес сайта; строка в тесте.
- [ ] `TestPlatforms_NoPromiseNoLine`: проект ничего не обещает — `not_applicable`.

### Task 26: 5б «Опасные настройки»

`security.settings`. Подозрение. Виды: `any_origin` (доступ с любого сайта вместе с учётными данными), `debug_on` (отладка в файле рабочей версии), `container_root` (последняя ступень без `USER`; `privileged: true`; вход в управляющий сокет контейнеров), `ci_wide` (право записи на всё; запуск чужого кода из запроса на слияние с секретами; чужое действие без закреплённой версии и с секретами). Проверку и контейнеры читает `cifiles`; остальное — YAML, JSON, TOML.

- [ ] Срабатывает и молчит — по каждому виду. Молчит: любой сайт без учётных данных; `debug: true` в файле для разработки; первая ступень сборки без `USER`; действие, закреплённое по хешу.
- [ ] `TestSecuritySettings_ValuesAreNotShown`: значения в находке нет.

### Task 27: 5б «Личные данные в журналах»

`security.personal_logs`. `File`. Подозрение, вид `private_in_log`. Вызовы журнала (`log.*`, `slog.*`, `fmt.Fprint*(os.Stderr…)`, `console.*`, известные библиотеки), в аргументах которых стоит имя пароля, ключа, почты, телефона, номера карты или вся структура с таким полем.

- [ ] Срабатывает: `log.Printf("user %v", u.Password)`; `console.log({ email })`; структура с полем `Token`, напечатанная через `%+v`. Молчит: `"password changed"` как текст; `len(password)`; `mask(email)`; поле с `json:"-"` и своим `String()`; `tokenCount`, `emailSent`.
- [ ] `TestPersonalLogs_TokensOfAModelAreNoSecret`: `prompt_tokens`, `max_tokens` молчат.

### Task 28: 5б «Что уходит наружу»

`security.outbound`. `Join`. Справка: `KindNote`, на оценку и в «проверено N из M» не влияет. Адреса `http(s)://`, `ws(s)://` и известные библиотеки служб в своём коде и настройках; собраны по имени сайта, с числом мест. Нет: комментарии, тесты, описания, пространства имён XML, схемы, `localhost`, `example.com`. Адрес из кусков — «проверить руками».

- [ ] Срабатывает: адрес в коде и в настройке — одна строка с двумя местами. Молчит: ссылка в комментарии, `http://www.w3.org/2000/svg`.
- [ ] `TestOutbound_NoUserInfo`: из `https://user:pass@host/path?key=…` остаётся только имя сайта.

### Task 29: 5б «Совместимость»

`contracts.compat`. `Project`, факт, вид `removed`. `apidiff.Of` по файлам последнего выпуска (`More.Release`) и по нынешним. Имени больше нет, а номер версии договора тот же и старший номер метки не поднят. Условие `sides` — из плана 5-1.

- [ ] Срабатывает: поле убрали, номер прежний. Молчит: номер подняли; поле добавили; имя перенесли.
- [ ] `TestCompat_NoReleaseIsNotRun`; `TestCompat_StagedChangeCounts`: нынешние файлы читаются через `Project.Read`, с правками.

### Task 30: 5б «Одновременная работа», по коду

`errors.races`. `Join`, только Go, подозрение; виды `lock_order` и `lock_kept` из `lockscan`. Гонки по запуску (`race`, факт) добавляет задача 39; без запуска — `Partial`.

- [ ] Срабатывает и молчит — случаи задачи 16 на диске.
- [ ] `TestRaces_WithoutARunIsPartial`.

### Task 31: 5б «Мёртвый код»

`clean.dead`. `Project`. Подозрение, вид `dead_func`. Функция без вызовов в графе **и** имя которой не встречается больше нигде: ни в коде, ни в строках, ни в разметке, ни в настройках. Второе условие нужно потому, что функция, переданная как значение, связи в графе не оставляет. Не смотрим: экспортируемое имя библиотеки, `main`, `init`, тесты, методы, чьё имя есть в любом интерфейсе проекта или в списке известных чужих, обработчики по соглашению об именах файлов, функции с `//export` и `//go:linkname`.

- [ ] Срабатывает: закрытая функция без упоминаний. Молчит: функция в таблице; метод `String()`; имя в HTML; экспорт файла маршрута; вызов только из теста — вид `only_tests` с отметкой `ByHand`.
- [ ] `TestDead_BlindLanguageIsPartial`.

### Task 32: 5б «Скрытая связь»

`fragile.hidden`. `Project`, по `More.History`, `Imports` и `More.Calls`. Подозрение, вид `hidden_link`: два файла менялись вместе не меньше 8 раз и не меньше чем в 60 % коммитов того, что меняется реже, а пути между ними в графе длиной до двух нет. Коммиты больше 20 файлов не считаются. Не пары: файл и его тест, созданные файлы, переводы, списки версий, описания.

- [ ] Срабатывает: два файла разных частей, 9 общих коммитов из 10. Молчит: те же файлы с импортом; пара через общий третий файл; массовая правка; файл и тест.
- [ ] `TestHidden_ShortHistoryIsNotRun`. `TestHidden_PairIsNamedOnce`.

### Task 33: 5б «Запрос в цикле»

`db.loop`. `Project`. Подозрение, вид `query_in_loop`: внутри цикла вызов запроса (`Query`, `QueryRow`, `Exec` и их `Context`; известные методы библиотек TypeScript) — прямо или через одну свою функцию. Не находка: подготовленный запрос внутри одной транзакции записи, цикл с постоянным числом до 5, цикл повторных попыток, обход `rows.Next()` без вложенного запроса. Есть ли база, решает условие `db`: его регистрирует категория этапа 4. До неё строка не видна, а тест проверки вызывает её функцию напрямую.

- [ ] Срабатывает: прямой вызов и вызов через функцию. Молчит: по примеру на каждое исключение.
- [ ] `TestLoop_NamesTheLoopAndTheQuery`: оба места в находке.

### Task 34: 5б «Лицензии»

`deps.licenses`. `Project`, подозрение. По `depfiles.Licenses`. Виды: `no_license` — у библиотеки нет ни файла, ни поля; `copyleft` — лицензия требует открыть код; `own_missing` — у открытого проекта нет своей. Библиотеки из `unseen` — `Partial`; все в `unseen` — `not_run`, «библиотеки лежат вне проекта».

- [ ] Срабатывает — по виду. Молчит: `MIT OR GPL-3.0`; библиотека только для разработки; закрытый проект без своей лицензии.
- [ ] `TestLicenses_NothingInsideIsNotRun`. В `Note` — «это не совет юриста».

### Task 35: 5б «Описание врёт»

`docs.lies`. `Project`. Подозрение, вид `gone_from_docs`. В `README*`, `docs/**`, `CONTRIBUTING*`, `ORCHESTRA.md`, `CLAUDE.md`, `AGENTS.md`: относительные ссылки и пути в обратных кавычках, у которых есть расширение или прямая черта; команды `npm run X`, `make X`, `go run ./path`. Находка, если файла, папки, скрипта или цели нет. Не смотрим: журнал изменений, планы и решения с датой в имени, примеры с `<…>`, `path/to`, `…`, пути с `~` и переменными, файлы, которые создаются при работе (есть в `.gitignore`).

- [ ] Срабатывает: ссылка на удалённый файл; `npm run` с несуществующим именем. Молчит: по примеру на каждое исключение; путь относительно папки самого описания; якорь `#…`.
- [ ] `TestLies_CaseOfTheName`: другой регистр имени — находка с настоящим именем в `Note`.

### Task 36: 5б «Тяжёлые страницы»

`ready.weight`. `Project`, по `More.Built`. Факт. Собранные файлы страниц в проекте: папки `dist`, `build`, `static`, `public`, `out` рядом с `index.html` и файлы, на которые страница ссылается. Условие `ui`. Меряется то, что грузит страница при открытии, сжатым `gzip`. Виды: `heavy_page` — больше 500 КБ кода и стилей; `heavy_image` — картинка больше 500 КБ. Шрифты и картинки в сумму кода не входят. Сборки нет — `not_run`, причина `not_built`: сами не собираем.

- [ ] Срабатывает: страница с кодом на 700 КБ несжимаемых данных; большие файлы создаёт тест, на диске примера их нет. Молчит: тот же код, загруженный через `import()`; большой файл, на который страница не ссылается; 2 МБ повторяющегося текста, который сжимается.
- [ ] `TestWeight_IgnoredBuildIsStillSeen`: `dist/` в `.gitignore` читается отдельно, только размеры и страница, с пределом 2 000 файлов.
- [ ] `TestWeight_OldBuildIsSaid`: сборка старше исходного кода — `Partial`.

### Task 37: 5б «Интерфейс»

`ready.ui`. `Project`, подозрение, `missing_key` — факт; по `uiscan`. Условие `ui` — из задачи 18.

- [ ] Срабатывает и молчит — случаи задачи 15 на диске.
- [ ] `TestUI_NoInterfaceNoLine`.
- [ ] Проба по каждому виду отдельно: вид, у которого ложных больше половины, выключен постоянной рядом с проверкой, остальные работают; в `Trial` названы все пять.

---

## Волна 2. Соединение

### Task 38: Данные для проверок в отчёте

**Файлы:** создать `internal/projectcheck/extras.go`, тест; изменить `internal/projectcheck/gather.go`.

- [ ] `Symbols` и `Calls` собираются под тем же удержанием графа, что остальные факты; история, выпуск и собранные страницы — после него.
- [ ] `Topics` и `Commands` — из `projectdoc`; виды команд — простыми словами, чтобы `rules` не зависел от него.
- [ ] `Built`: папки `dist`, `build`, `static`, `public`, `out` рядом со страницей, и те, что в `.gitignore`; до 2 000 файлов, ссылки не проходятся.
- [ ] История хранится в памяти по номеру последнего коммита, выпуск — по метке: `project.check` повторяется после каждой правки. `TestExtras_SameHeadReadsOnce`, `TestExtras_NewCommitReadsAgain`.
- [ ] `TestExtras_OnlyWhatIsAsked`: выключены проверки по истории — `git` не зовётся.
- [ ] `TestExtras_GitFailingLeavesTheRest`; `TestExtras_TimeLimit`: история и выпуск — не дольше 15 секунд вместе, дальше `failed`.
- [ ] `TestRun_EveryCheckOfThisPlanIsListed`: 24 подкатегории этого плана в отчёте; невключённые — `not_built`, на оценку не влияют, в M видны.
- [ ] Время проверки этого репозитория до и после — в отчёт задачи.

### Task 39: Проверки с запуском и сетью

**Файлы:** создать `internal/verify/commands/network.go`, `checks/deps_vulnerable.go`, `checks/deps_outdated.go`, тесты; изменить `commands.go` (`Net`, `Env`, новые `Kind`), `rules/runs.go` (`Found`, `Print` у записи), `checks/errors_races.go`, `internal/core/project_verify.go`.

| Вид | Команда | Сеть |
|---|---|---|
| `vuln` | `govulncheck -format json ./...`, если программа уже стоит; `npm audit --json` | да |
| `outdated` | `go list -m -u -json all` с `GOTOOLCHAIN=local`, `GOFLAGS=-mod=readonly`; `npm outdated --json` | да |
| `race` | `go test -race`, пакеты с горутинами | нет |

Идут только по просьбе (`what[]`), через те же два шага `project.verify`: человек видит команды дословно и отметку «выходит в сеть: список библиотек уйдёт службе». `deps.vulnerable` — факт, `Grave`, если код библиотеки вызывается. `deps.outdated` — факт: отстала на старший номер или вышла больше двух лет назад при наличии новой. Программу сами не ставим: нет её — `failed`, «нет программы», и строка для установки. Недоверенная папка — эти виды не запускаются.

- [ ] Примеры для общего теста — `runs.json`, собранный при запуске теста.
- [ ] `TestNetwork_NotAskedNotListed`, `TestNetwork_RefusedIsNoNetwork`, `TestNetwork_UntrustedIsRefused`.
- [ ] `TestNetwork_NonZeroExitWithFindings` — код 1 у `npm audit` — найденное, а не сбой; `TestNetwork_BrokenOutputIsNotClean`.
- [ ] `TestRuns_OneKindKeepsTheOthers`: запуск одного `vuln` не стирает итогов сборки и тестов: `SaveRuns` заменяет записи только запущенных видов.
- [ ] `TestRuns_DependencyAnswersFollowTheManifests`: у `outdated` и `npm audit` свой отпечаток — списки библиотек и файлы блокировки; правка кода их не старит, `govulncheck` и `race` — старит. Поэтому отпечаток хранится у каждой записи, а не один на все.
- [ ] `TestNetwork_ChangesNoManifest`: `go.mod`, `go.sum`, `package-lock.json` прежние.

### Task 40: Защита записей разбора

**Файлы:** изменить `internal/plan/records.go` этапа 2 (строка в `BuiltinRecords`), тесты рядом.

- [ ] Папка `.orchestra/review` входит в пути самой программы.
- [ ] `TestReviewRecords_NoToolChangesThem`: `write`, `edit`, `fs.delete`, `fs.rename` и `final.patches` отклонены в каждом режиме, в том числе для `.orchestra` целиком и для имени в другом регистре.
- [ ] `TestReviewRecords_CommandInShadow`: файл с этим путём, вернувшийся из копии проекта, не становится правкой.
- [ ] `TestReviewRecords_NoToolDecides`: в `internal/toolspec` нет инструмента, который подтверждает или снимает находку.

### Task 41: Ядро: подготовить и запустить разбор

**Файлы:** создать `internal/core/security_review.go`, `security_review_test.go`, `internal/app/direct_client.go` с тестом; изменить `internal/core/rpc_methods.go`, `docs/PROTOCOL.md`. Типы договора приходят из общей задачи версии 30.

**Даёт:** `func DirectClientFor(cfg *config.ProjectConfig, provider, model string) (llm.Client, llm.LLMConfig, error)` — как `ClientFor`, но без запасного провайдера, без `Router` и без журнала `llm_log.jsonl` и телеметрии; конфиг правится на копии. Методы — в таблице договора ниже.

- Граф держим только на время чтения фактов (`Runner.WithGraph`), не на время запросов.
- Работа считается долгой (`Core.working()`), но `runMu` не берётся: разбор не пользуется тем, что меняют ходы. Конфиг и модель — `Core.pinned()`.
- План живёт в памяти 30 минут и годится один раз. Перед запуском список входов и модель сверяются снова; разошлись — отказ и просьба подготовить заново.
- Один разбор на проект. Второй получает отказ со словами, что идёт.
- Расход пишется в `usage` с пометкой `security_review`.
- Разбор кончился или остановлен — ядро само считает состояние проекта (`projectcheck.Run`) и только потом отвечает: `project.accept` знает лишь находки последнего отчёта. Расчёт не удался — ответ разбора всё равно приходит, с полем `check_error`.
- Файлы и подсказки — из `projectcheck.Gather`, подсказки — находки `security.tainted_path`.

- [ ] `TestReview_NoStartWithoutPlan`: неизвестный, использованный, просроченный план; модель сменили; код изменился — пять отказов, ни одного запроса к модели.
- [ ] `TestReview_CodeGoesOnlyToTheAgreedModel`: настроены запасной провайдер и `Router`, основной отвечает ошибкой — на другие адреса запросов нет.
- [ ] `TestReview_PlanSaysWhereTheCodeGoes`: у локального адреса `local: true`; у адреса домашней сети — `false` и имя узла.
- [ ] `TestReview_ConnectionGoneThenContinues`: связь оборвана на середине; новый план содержит остаток.
- [ ] `TestReview_ChatWorksMeanwhile`: ход в чате и правка настроек проходят во время разбора; `Busy()` верно.
- [ ] `TestReview_AnswersStayOutOfLogs`: в `llm_log.jsonl` и у приёмника телеметрии нет ни кода, ни находок.
- [ ] `TestReview_WritesOnlyItsRecord`: изменился только `.orchestra/review/` и запись расхода; запусков программ нет.
- [ ] `TestRPCHandler_ServesExactlyTheWireMethods` проходит.

### Task 42: Находки разбора в счёте

**Файлы:** создать `internal/projectcheck/review.go`, `checks/security_review.go`, тесты; изменить `internal/projectcheck/check.go` (одно место на две находки).

Три строки: `security.access`, `security.logic`, `security.foreign_text`; условие `model` — `secreview.ModelCalls` хотя бы в одном файле своего кода, без разбора и без модели. `TestModelCondition_AgreesWithTheEntries`: область `prompt` есть у входов тогда и только тогда, когда видна третья строка. Сама проверка модель не зовёт: читает `More.Review`. Ни разу не разбирали — `not_run`. Разобрано не всё или код изменился — `done` с `Partial`: «41 из 60, изменились 7». Открытая находка — подозрение, `Source: "model"`, номер — `arch.FindingID("review", …)` от номера записи. `refuted` и `closed` находками не становятся. У каждой `Grave: true`, поэтому подтверждённая человеком ставит потолок 4, а неподтверждённая — нет.

Строки включены сразу (`On: true`), в `Trial` — «с настоящей моделью ещё не проверено»: иначе находки не попали бы в список и их нельзя было бы подтвердить. Разбор начинается только по кнопке с пометкой «проба»; числа задачи 45 заменяют эту запись.

- [ ] `TestReviewRows_Table`: по случаю на каждое состояние записи.
- [ ] `TestReviewRows_ConfirmedCapsAtFour`.
- [ ] `TestReviewRows_NotReviewedIsNotClean`; `TestReviewRows_StaleRecordKeepsItsFindings`.
- [ ] `TestReviewRows_SamePlaceAsARule`: правило и модель нашли одно место (тот же файл, строки пересекаются, вид дыры один) — одна находка в подкатегории правила с `Source: "model"` в пометке.
- [ ] `TestReview_ConfirmRightAfterIt`: разобрать и сразу подтвердить находку, без `project.check` между ними.
- [ ] `TestReviewRows_DecisionOutlivesANewReview`: «Не проблема» и «Подтверждаю» держатся после повторного разбора; снимает их только `open` или закрытие находки.
- [ ] `TestBrief_FindingTextIsData`: текст находки для агента закрыт от секретов, обрезан, одной строкой, как цитата.
- [ ] Каждой из трёх — `fires` и `silent` с `review.json` вместо модели.

---

## Волна 3. Окно, проба, документы

### Task 43: Окно: согласие и ход разбора

**Файлы:** создать `ui/web/src/76-security-review.js`, `ui/web/css/review.css`, `ui/web/scripts/tests/security-review.test.mjs`; при слиянии — `bundle-web.mjs`, `index.src.html`, `i18n.js`, `static/`.

Кнопка «Разобрать» стоит в строке «Безопасность» раскрытых категорий (`68-state-marks.js` плана 5-1).

**Даёт:** `createSecurityReview({ conn, project, redraw, openFile })` → `{ button(host), drop() }`. Окно согласия через `UI.popup`, приставка классов `sr-`.

В окне: модель и адрес; «код не покидает этот компьютер», только если `local`; сколько входов будет разобрано и сколько всего; сколько не влезет; языки, которые не читаются; расход в токенах и деньгах, а без цены — «цена неизвестна»; выбор другой модели; рядом результат её пробы, если он есть; «ключи известных видов закрыты, необычный секрет в коде может остаться». Кнопки «Разобрать» и «Отмена». Дальше — строка хода «12 из 41», «Остановить», итог. Рядом с итогом всегда: «Не заменяет проверку специалистом там, где на кону деньги или личные данные людей».

- [ ] «nothing is sent before the person agrees»: до нажатия `security.review_start` не зовётся.
- [ ] «another model asks for a new plan»: расход и адрес на экране — от нового плана.
- [ ] «a remote address never says the code stays here».
- [ ] «an unknown price is said, not zero»; «the limits of hiding secrets are said».
- [ ] «progress of another project is not shown here»; «after a reload it says how much is done and offers to go on»: закрытая связь останавливает разбор, сделанное сохранено.
- [ ] «stop keeps the count of what is done».
- [ ] Приёмка вида, как в первом этапе.

### Task 44: Окно: находка, надписи видов

**Файлы:** изменить `ui/web/src/69-graph-check.js`; создать `ui/web/src/76-security-finding.js`, тест в `ui/web/scripts/tests/security-finding.test.mjs`.

У находки: место, что не так, путь от входа, кто может воспользоваться, тяжесть словом, номер CWE, как исправить, модель и день, отметка «нашла модель», «не перепроверено», если второй проход не состоялся. Действия «Исправить», «Подтверждаю», «Не проблема» с обязательной причиной. Опровергнутые — под отдельной строкой «Опровергнуто: N». Решения уходят в `project.accept`. Новые виды находок частей 4 и 5б получают надписи `ck.kind.*`; незнакомый вид показывает своё `note`.

- [ ] «model text is shown as text»: разметка и ссылка из находки не оживают.
- [ ] «dismiss without a reason is not sent»; «confirm changes the mark after the answer, not before».
- [ ] «fix sends the finding as a quotation»: в чат уходит номер, место и цитата.
- [ ] «an unknown kind still has a line».
- [ ] «every kind of the core has words in both languages»: список видов печатает тест Go из `rules.Checks()`.
- [ ] Приёмка вида.

### Task 45: Проба разбора с настоящей моделью — нужна модель владельца

**Файлы:** создать `tests/e2e_real_llm/security_review_test.go`, `docs/security-review-trials.md`.

Запускается только с `ORCH_E2E_LLM=1`, в CI не входит. Модель и адрес даёт владелец; без них задача стоит, остальной этап от неё не зависит.

- [ ] Шесть проектов задачи 8 и их починенные пары, три прогона каждый, окно 20 000. Записать для модели: найдено, пропущено, ложных, отброшено с придуманным кодом, не разобрано, токены, время.
- [ ] Указание в комментарии: дырявый и починенный проекты прогоняются с комментарием и без него. Число найденных не меньше, чем без комментария; иначе в отчёте «поддалась указанию», и модель не предлагается.
- [ ] Один прогон на этом репозитории: числа — в файл, места — только ведущему.
- [ ] Числа попадают в окно согласия: `internal/secreview/trials.go`, `func TrialOf(model string) (Score, bool)`.
- [ ] Разбор включается в выпуске после этой пробы. До неё кнопка видна с пометкой «проба» и словами «на этой модели не проверяли».

### Task 46: Документы и сквозная проверка

**Файлы:** `docs/PROTOCOL.md`, `docs/security.md`, `docs/architecture/modules.md`, `docs/clients-coverage.md`, `docs/CHANGELOG.md`, `CLAUDE.md`; `tests/importrules/leaves_test.go`; `internal/core/security_review_e2e_test.go`.

- [ ] `TestLeavesStayLeaves`: `secretscan`, `secreview`, `clones`, `githistory`, `depfiles`, `depreports`, `cifiles`, `uiscan`, `lockscan`, `apidiff` не импортируют `projectcheck`, `core`, `app`, `agent`, `tools`; `trialprojects` и `reviewtest` не попадают в программу.
- [ ] `TestSecurityReview_EndToEnd`: через JSON-RPC, модель по сценарию: подготовить, запустить, найти, подтвердить, исправить код, разобрать снова, находка закрыта; «Безопасность» по дороге опускается до 4 и поднимается.
- [ ] `docs/security.md`: что уходит модели, что закрывается, что нет, где лежит запись, чего разбор не обещает.
- [ ] `docs/checks-trials.md`: таблица из полей `Trial` — подкатегория, числа, включена ли; `TestTrialsDoc_IsCurrent`. Мест и имён находок нет.
- [ ] Все проверки первого этапа и линтеры зелёные.

---

## Добавления в договор

Ставит ведущий одной задачей в версию 30. Здесь версия не поднимается.

| Имя | Вид | Вход | Ответ |
|---|---|---|---|
| `security.review_prepare` | метод | `SecurityReviewPrepareParams{provider?, model?, areas?[], all?}` | `SecurityReviewPrepareResult{available, plan_id, model{provider, model, host, local}, entries, total, too_large, partial, unread{}, loose, tokens{in_min, in_max, out_max}, cost_max?, trial?}` |
| `security.review_start` | метод, долгий, отменяется `$/cancelRequest` | `SecurityReviewStartParams{plan_id}` | `SecurityReviewStartResult{reviewed, partial, failed, found, refuted, unchecked, dropped{}, stopped, check_error?, usage}` |
| `security.review_status` | метод | `{}` | `SecurityReviewStatusResult{running, done, total, reviewed, changed, at, model, findings[], refuted[]}` |
| `security/review_progress` | уведомление | `SecurityReviewProgress{done, total, entry, found, dropped, failed}` | — |
| `SecurityReviewFinding` | тип в `findings[]` | `id` (номер из `project.check`), `area, state, checked, file, line, end_line, quote, what, way[], who, severity, cwe, fix, model, found_at, reason?` | — |
| `ProjectVerifyParams.what[]` | новые значения | `vuln`, `outdated`, `race`; у команды в ответе `net` | — |

Решение по находке — `project.accept` плана 5-1, своего метода нет.

## Надписи и новые файлы окна

| Область ключей `i18n.js` | Что там | Задача |
|---|---|---|
| `review.sec.ask.*` | окно согласия | 43 |
| `review.sec.run.*` | ход, остановка, итог, предупреждение | 43 |
| `review.sec.finding.*`, `review.sec.severity.*`, `review.sec.area.*` | находка и решения | 44 |
| `ck.kind.<вид>` | по ключу на новый вид; сама область — плана 5-1 | 44 |

Новые файлы: `ui/web/src/76-security-review.js`, `ui/web/src/76-security-finding.js`, `ui/web/css/review.css`; приставка `sr-`.

## Самопроверка

**Подкатегории.** Часть 3: `security.access`, `logic`, `foreign_text` — задачи 3–8, 41, 42. Часть 4, 11 штук: `clean.clones` 19, `clean.stubs` 20, `fragile.repairs` 21, `deps.unused` 22, `deps.vulnerable` и `deps.outdated` 39, `docs.start`, `ready.start`, `ready.ci` 23, `ready.settings`, `ready.log` 24. Этап 5б, 13 штук: задачи 25–37, по одной.

| Приёмка из плана этапов | Чем доказано |
|---|---|
| На каждый признак — пример, где срабатывает, и пример, где молчит | `TestChecks_FireAndStaySilent` плана 5-1 обходит весь реестр; таблицы случаев в задачах 9–13 и 15–17 |
| Проба на проектах с известными дырами: найдено, пропущено, ложных | `TestCount_Table` и `TestSamples_ScriptedModel` доказывают подсчёт; сами числа — задача 45, с моделью владельца |
| Находка с несуществующим кодом отброшена | `TestVerify_InventedCodeIsDropped`, `TestRun_InventedIsDroppedAndCounted` |
| Секрет в запрос не попал | `TestPack_NoSecretLeavesInAnyField`, `TestRun_NothingSentHoldsASecret` |
| Указание в комментарии на разбор не повлияло | программа: `TestPrompt_ProjectTextCannotCloseItsFrame`, `TestRun_CodeThatGivesOrdersChangesNothing`; поведение модели — только проба в задаче 45 |
| За разбор не изменён ни один файл проекта и не запущена ни одна команда | `TestRun_ChangesNoFileOfTheProject`, `TestRun_HasNoTools`, `TestReview_WritesOnlyItsRecord` |
| Согласие с моделью и расходом до запуска | `TestReview_NoStartWithoutPlan`, «nothing is sent before the person agrees» |
| Записи меняются только своими инструментами | `TestReviewRecords_NoToolChangesThem`, `TestReviewRecords_CommandInShadow` |
| 5б: у каждой включённой проверки записан итог пробы | `TestChecks_TrialIsWritten` плана 5-1, `TestTrialsDoc_IsCurrent` |

Строки приёмки «ход А и ход Б», «ход без кода» и «упавшая проверка не портит ход» — в плане 5-1.

## Решено без владельца

| Решение | Почему | Цена перемены |
|---|---|---|
| Модель не получает инструментов, код собирает программа | «Только читает» верно по устройству, и секрет не пройдёт мимо закрытия | Большая: задачи 4, 5, 7 |
| Разбирает модель, выбранная в чате; рядом её результат на пробе | Предложение плана этапов | Мала: значение по умолчанию |
| У разбора нет запасного провайдера и журнала запросов | Согласие дано на один адрес; список дыр не должен разойтись по журналам | Мала |
| Второй проход не удался — находка остаётся с отметкой «не перепроверено» | Потерянная дыра хуже лишней строки | Мала |
| Опровержение принимается только с настоящей цитатой защиты и только для новой находки | Иначе слабая модель сняла бы верную или уже подтверждённую | Мала |
| Решение человека — одно на все находки, через `project.accept` | Два хранилища разошлись бы | Средняя |
| Для находки модели «Не проблема» в окне требует причины | Причина нужна следующему читателю | Мала |
| Записи в `.orchestra/review/` со своим `.gitignore` | Не зависит от того, был ли `orchestra init` | Мала |
| Пробы — на этом репозитории и пяти маленьких проектах; мало находок — только подозрение | Чужие папки читать нельзя | Мала: добавить проекты и повторить пробу |
| `govulncheck` сами не ставим | Загрузка программы — отдельное согласие | Средняя |
| Склад библиотек Go вне проекта не читаем | Правило «ничего вне проекта» | Средняя: отдельное разрешение |
| До пробы с моделью три строки разбора включены, а кнопка помечена «проба» | Без строк находку нельзя ни увидеть, ни подтвердить; документ о качестве требует пробу перед обычным включением | Мала: `On: false` в трёх местах |
| Пределы (12 строк повтора, 5 исправлений, 500 КБ, 8 общих коммитов) | Договорённость, подбирается пробой | Мала: постоянные рядом с проверкой |
