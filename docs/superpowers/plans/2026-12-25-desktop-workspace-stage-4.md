# Рабочее место, этап 4: база данных на карте

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** на карте рядом с кодом видна схема базы: таблицы, поля, связи, индексы и места кода, где поле используется. Состояние проекта получает категорию «База данных». Затем поле, переименование и лишний индекс превращаются в обычные правки, которые ждут решения.

**Устройство:** чистый пакет `internal/dbschema`: на входе тексты файлов, на выходе схема, использование, находки и новые тексты файлов. Он не знает ни ядра, ни графа, ни диска и не открывает базу. Ядро даёт ему файлы проекта (с правками чата поверх диска) и кладёт результат в ожидающие правки сессии. Окно только рисует.

**Средства:** Go (`go/parser`, `go/ast`), свой разбор SQL, SVG и JavaScript без фреймворка. Новых зависимостей нет. `modernc.org/sqlite`, который уже есть в `go.mod`, используется здесь только в тестах.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`; счёт — `docs/superpowers/specs/2026-12-24-project-quality-design.md`, категория 9.

## Очерёдность

| Задача | Что | Нужно | Общие файлы | Волна |
|---|---|---|---|---|
| 1 | Модель и лексер SQL | — | нет | 1 |
| 2 | Разбор описания таблиц | 1 | нет | 1 |
| 3 | SQL в строках Go | 1 | нет | 1 |
| 4 | Разбор запросов | 1 | нет | 1 |
| 5 | Находки четырёх подкатегорий | 1 | нет | 1 |
| 6 | Источники, миграции, сборка схемы | 2, 3, 4 | нет | 1 |
| 7 | Проба правил на разных проектах | 5, 6 | нет | 1 |
| 8 | Правка новой миграцией | 6 | нет | 1 |
| 9 | Правка схемы в строках Go и имён в запросах | 8 | нет | 1 |
| 10 | Ядро: `db.schema` | 6 | `rpc_methods.go`, `docs/PROTOCOL.md` | 2 |
| 11 | Ядро: `db.propose` | 9, 10 | те же | 2 |
| 12 | Категория «База данных» | 7; счёт этапа 5 | `internal/projectcheck`, `internal/arch/baseline.go`, `69-graph-check.js`, `i18n.js` | 2 |
| 13 | Окно: рисунок базы | 10 | список сборки, `index.src.html`, `70-graph.js`, `i18n.js`, `static/` | 3 |
| 14 | Окно: таблица, поле, код, проблемы | 12, 13 | `i18n.js`, `static/` | 3 |
| 15 | Окно: черновик и правка | 11, 14 | `i18n.js`, `static/` | 3 |
| 16 | Документы и сквозная приёмка | все | `docs/` | 3 |
| 17 | Числа из живой базы — **необязательно** | 15, слово владельца | договор, доверие | — |

**Волна 1 начинается сегодня**: только новая папка `internal/dbschema`, без договора, без окна, без других этапов.

- После задачи 1 одновременно идут **2, 3, 4 и 5**: у каждой свои файлы, типы заданы в задаче 1.
- После 6 одновременно идут **7 и 8**.
- 10 и 12 можно вести рядом: файлы разные. Метод ядра в задачах 10 и 11 пишется и проверяется до появления версии 30; строка в `rpcMethods` добавляется после общей задачи договора.
- Показ (1–7, 10, 12–14) выпускается без правок (8, 9, 11, 15).

## Общие требования, новые для этапа

Действуют и общие требования первого этапа.

- **Живую базу не открываем.** `internal/dbschema` не импортирует `database/sql`, драйверы, `os`, `net`, `os/exec` и пакеты `internal/`; это держит тест.
- **Не понял — промолчал и сказал об этом.** Непрочитанная часть схемы делает её неполной (`Whole: false`, причина в `Why`). На неполной схеме нет находок «поля нет» и «таблицы нет».
- **Факт и подозрение не смешиваются.** Факт — `problem`, подозрение — `hint`.
- **Прежняя миграция не меняется никогда.** Ни байта, в том числе концы строк.
- **Правка либо вся, либо никакая.** Несколько файлов попадают в ожидающие вместе.
- **После каждой собранной правки** пакет сам читает получившиеся файлы и сравнивает схему с ожидаемой. Не совпало — отказ, а не правка.
- Имена таблиц и полей — чужой текст: в окне только через `textContent`, в сообщении модели только через `quote` из `69-graph-check.js`.
- Чисел строк, размеров и «занимает места» нет нигде.
- Модели новых инструментов не даём, постоянная часть запроса не растёт (кроме одного слова в списке `criterion`, задача 12).

## На что смотреть особо

1. **Откат попал в схему.** `*.down.sql` или раздел `Down` прочитан как описание, и таблицы исчезли. — задача 6, `TestRead_DownNeverFeedsTheSchema`.
2. **Уверенная ошибка.** «Поля нет», хотя оно из вложенного запроса, временной таблицы или добавлено кодом на ходу. — задачи 4–6, `TestQuery_SilentWhereItCannotKnow`, `TestRead_DynamicAlterMakesTheSchemaPartial`.
3. **Правка сдвинулась на байт.** Файл с CRLF, кириллица или обратная косая черта в строке Go. — задача 3, `TestGoText_OffsetsPointIntoTheFile`; задача 9, `TestGoEdit_CRLFAndCyrillic`.
4. **Готовая база не получила правку.** Поле дописано в `CREATE TABLE IF NOT EXISTS`, а у людей база уже есть. — задача 9, `TestGoEdit_RefusesWithoutAWayForExistingDatabases`.
5. **Половина правки или правка без спроса.** Отказ на третьем файле оставил два; окно приняло правку само, потому что сочло её работой хода. — задача 11, `TestDBPropose_AllOrNothing`, `TestDBPropose_WaitsForThePerson`.

---

## Часть А. Пакет `internal/dbschema` (волна 1)

### Task 1: Модель и лексер

**Файлы:** создать `internal/dbschema/doc.go`, `model.go`, `lex.go`, `lex_test.go`, `imports_test.go`.

**Даёт** (на этих типах работают остальные задачи; менять их — через ведущего):

```go
// Place is where something stands. Start and End are byte offsets in the file as it is.
type Place struct {
    File  string `json:"file"`
    Line  int    `json:"line"`
    Start int    `json:"-"`
    End   int    `json:"-"`
}
type Column struct {
    Name      string  `json:"name"`
    Type      string  `json:"type,omitempty"`
    NotNull   bool    `json:"not_null,omitempty"`
    Default   *string `json:"default,omitempty"` // as written
    Generated bool    `json:"generated,omitempty"`
    At        Place   `json:"at"`
}
type Link struct { // a foreign key
    Columns  []string `json:"columns"`
    Table    string   `json:"table"`
    To       []string `json:"to"` // empty: the key of Table
    OnDelete string   `json:"on_delete,omitempty"`
    OnUpdate string   `json:"on_update,omitempty"`
    At       Place    `json:"at"`
}
type Index struct {
    Name     string   `json:"name,omitempty"` // "" for one the table makes itself
    Columns  []string `json:"columns"`        // "" stands for an expression
    Unique   bool     `json:"unique,omitempty"`
    Partial  bool     `json:"partial,omitempty"`
    Implicit bool     `json:"implicit,omitempty"` // PRIMARY KEY or UNIQUE
    Where    string   `json:"where,omitempty"`
    At       Place    `json:"at"`
}
type Table struct {
    Name    string   `json:"name"`
    Columns []Column `json:"columns"`
    Key     []string `json:"key,omitempty"`
    Links   []Link   `json:"links,omitempty"`
    Indexes []Index  `json:"indexes,omitempty"`
    Virtual bool     `json:"virtual,omitempty"`
    Whole   bool     `json:"whole"`
    Why     string   `json:"why,omitempty"` // a code, see Why*
    At      Place    `json:"at"`
}
type Migration struct {
    Version string `json:"version"`
    Name    string `json:"name"`
    Up      Place  `json:"up"`
    Down    *Place `json:"down,omitempty"` // nil or empty: it cannot be undone
}
type Database struct {
    ID         string      `json:"id"`   // the folder of its source; stays while the folder does
    Name       string      `json:"name"`
    From       string      `json:"from"` // migrations | sql | go
    Tool       string      `json:"tool,omitempty"`
    Dialect    string      `json:"dialect,omitempty"` // sqlite | postgres | mysql | ""
    Sources    []Place     `json:"sources"`
    Tables     []Table     `json:"tables"`
    Migrations []Migration `json:"migrations,omitempty"`
    Queries    []Query     `json:"-"`
    ByHand     []Hand      `json:"by_hand,omitempty"`
    Whole      bool        `json:"whole"`
    Why        string      `json:"why,omitempty"`
    Version    string      `json:"version"` // hash of the sources' paths and contents
}
type Use struct { // one mention of a table or a field in a query
    Table  string `json:"table"`
    Column string `json:"column,omitempty"` // "" the table, "*" all its fields
    How    string `json:"how"`              // read | write | filter | join
    Func   string `json:"func,omitempty"`
    At     Place  `json:"at"`
}
type Query struct {
    At      Place
    Func    string
    Whole   bool  // its text is known to the last letter
    Uses    []Use
    Missing []Use // fields no table of the query has
}
type Hand struct { // a place a person has to look at
    Table  string `json:"table,omitempty"`
    Column string `json:"column,omitempty"`
    Reason string `json:"reason"` // built_query | dynamic_ddl | mention | ambiguous | view
    At     Place  `json:"at"`
}

type tokenKind int // word, quoted, text, number, punct, param, comment
type token struct { kind tokenKind; text string; start, end int }
func lex(sql string) (toks []token, ok bool) // ok false: a string or a comment is not closed
func split(toks []token) [][]token           // statements by ";", not inside BEGIN … END of a trigger
func sameName(dialect, a, b string) bool
```

- [ ] `TestLex_Table`: слова; `"x"`, `` `x` ``, `[x]`; `'a''b'`; `$1`, `?`, `:a`, `@a`; `--`, `/* /* */ */` в PostgreSQL; `$$ … $$`; числа. У каждого куска `sql[start:end]` равно исходному тексту.
- [ ] `TestLex_UnclosedIsNotOK`; `TestSplit_TriggerIsOneStatement`; `TestSplit_SemicolonInTextAndDollarQuotes`.
- [ ] `FuzzLex`: не падает, смещения не убывают и не выходят за текст.
- [ ] `TestSameName_ByDialect`: без кавычек регистр не важен; в PostgreSQL имя в кавычках сравнивается точно.
- [ ] `TestPackage_ImportsNoDatabase`: `go list -json` этого пакета — без `database/sql`, `modernc.org`, `os`, `net`, `os/exec` и `internal/`.

**Приёмка:** `go test ./internal/dbschema`, `golangci-lint run ./internal/dbschema/...`. Неиспользованные пока функции лексера линтер отметит: на них ссылаются тесты, а задача 1 сливается вместе с задачей 2.

**Почему свой разбор.** Готовая грамматика SQL в закреплённой версии `go-tree-sitter` не знает слов `AUTOINCREMENT`, `ROWID` и `PRAGMA`, то есть не читает обычную схему SQLite. Правке нужны точные байты внутри строки Go. Отдельной пробы двух способов не будет.

### Task 2: Описание таблиц

**Файлы:** создать `internal/dbschema/ddl.go`, `ddl_test.go`, `sqlite_test.go` (общий помощник).

**Берёт:** `lex`, `split`, типы задачи 1.

**Даёт:**

```go
type schemaState struct { tables []Table; dialect string; whole bool; why string; hand []Hand }
// apply takes one statement in; places are made by at from offsets in sql.
func (s *schemaState) apply(stmt []token, at func(start, end int) Place)
func dialectOf(sql string) string
```

Читаются `CREATE TABLE` (ключ, `UNIQUE`, `REFERENCES`, `FOREIGN KEY`, `CHECK`, `DEFAULT`, `GENERATED`, `WITHOUT ROWID`, `STRICT`, `ENGINE=`), `CREATE [UNIQUE] INDEX` (`CONCURRENTLY`, `USING`, `WHERE`, выражения), `ALTER TABLE` (`ADD`/`DROP`/`RENAME COLUMN`, `RENAME TO`, `ADD CONSTRAINT`, `ALTER COLUMN`), `DROP TABLE`, `DROP INDEX`, `COMMENT ON` (пропуск). `TEMP`-таблицы и виды в схему не входят. `CREATE TABLE … AS SELECT`, `LIKE`, `INHERITS`, `PARTITION OF` — таблица есть, `Whole: false`. Незнакомая инструкция, которая называет таблицу, делает её неполной; `INSERT`, `PRAGMA`, `GRANT`, `SET`, функции и триггеры — нет.

- [ ] `TestDDL_AgreesWithSQLite`: не меньше 12 схем `testdata/ddl/*.sql` создаются в SQLite в памяти; поля, обязательность, ключ, связи и индексы из `pragma_table_info`, `pragma_foreign_key_list`, `pragma_index_list`/`_info` совпадают с разобранными.
- [ ] `TestDDL_PostgresAndMySQL`: `testdata/ddl/{postgres,mysql}/*.sql` сравниваются с `*.want.json` целиком. Здесь судья — ожидаемый файл, а не база; это записано в тесте.
- [ ] `TestDDL_AlterSequence`: добавить, переименовать, удалить поле; переименовать таблицу — связи других таблиц идут за ней; пересоздание через `new_x` даёт одну `x`.
- [ ] `TestDDL_UnknownMakesTheTablePartial`, `TestDDL_TempAndViewsAreNoTables`.
- [ ] `TestDDL_PlacesPointAtTheText`: байты по `At` каждого поля начинаются с его имени.
- [ ] `FuzzDDL`: не падает.

**Приёмка:** все тесты проходят; ни одна схема SQLite из `testdata/ddl` не помечена неполной.

### Task 3: SQL в строках Go

**Файлы:** создать `internal/dbschema/gotext.go`, `gotext_test.go`.

**Даёт:**

```go
// goText is a string of a Go file with the way back to its bytes.
type goText struct {
    SQL   string
    Whole bool   // every part of it is known
    Func  string // the function around it, "Type.Method" for a method
    Line  int
    raw   bool
    at    []int  // offset in the file of every byte of SQL, and one past the last
}
func (t goText) place(file string, start, end int) Place
func (t goText) editable(start, end int) bool // one literal, no escape inside
type goFile struct { Package string; Imports, Embeds []string; Texts []goText; Lists []columnList; Versions []versionNumber }
// columnList: a composite literal whose elements begin with {"table", "column", "definition"}.
type columnList struct { Rows []columnRow; End Place }
type columnRow struct { Table, Column, Def string; At [3]Place }
type versionNumber struct { Value int; At Place } // compared with, or written to, PRAGMA user_version
func readGo(path string, src []byte, consts map[string]string) (goFile, error)
func goConsts(files map[string][]byte) map[string]string // of one package
```

Правила: соединение через `+` складывается, если все части — строки или известные константы пакета; `fmt.Sprintf` с подстановкой, переменная, `strings.Builder` дают `Whole: false`, известные части остаются. Берутся только строки, которые начинаются словом SQL и дальше на него похожи: `select one of them` — не запрос.

- [ ] `TestGoText_OffsetsPointIntoTheFile`: сырая строка с CRLF (Go выбрасывает `\r`), обычная строка с `\"`, `\t` и `\u0416`, кириллица перед SQL, константа из соседнего файла: `src[at[i]]` — тот самый байт.
- [ ] `TestGoText_EscapesAreNotEditable`.
- [ ] `TestGoText_ConcatenationAndSprintf`: таблица из восьми случаев, у каждого ожидаемый `Whole`.
- [ ] `TestGoText_FunctionNames`: функция, метод, замыкание, переменная пакета.
- [ ] `TestGoText_ColumnListAndVersion`: список полей и номер найдены; список пар из двух строк — нет.
- [ ] `TestGoText_ProseIsNotSQL`: десять английских фраз.
- [ ] `TestGoText_BrokenFileIsAnError`: файл с ошибкой даёт ошибку, а не пустоту.

**Приёмка:** тесты проходят на Windows и Linux.

### Task 4: Разбор запросов

**Файлы:** создать `internal/dbschema/query.go`, `query_test.go`.

**Даёт:** `func readQuery(toks []token, tables []Table, dialect string) (uses, missing []Use, hand []Hand)`; места — смещения в SQL, в файл их переводит вызывающий.

Поле с именем таблицы или её заменой (`u.email`) относится к ней. Поле без имени относится к таблице, если во всём запросе она одна его имеет; если несколько — `ambiguous`. Поле пропало, только если **все** таблицы запроса известны и прочитаны целиком и ни в одной его нет.

- [ ] `TestQuery_Uses`: таблица примеров — `JOIN` с заменами, `UPDATE … SET … WHERE`, `INSERT (…) … ON CONFLICT(…) DO UPDATE SET x = excluded.x`, `RETURNING`, `USING (…)`, `SELECT *`, `DELETE`, вложенный запрос. Вид (`read`, `write`, `filter`, `join`) у каждого.
- [ ] `TestQuery_MissingColumn`: `u.emial`, `emial` при одной таблице, поле в `INSERT` и в `SET` — найдены.
- [ ] `TestQuery_SilentWhereItCannotKnow`: `WITH`, запрос в `FROM`, функция-таблица, `rowid`/`oid`/`ctid`/`xmin`, `excluded`, `new`/`old`, `sqlite_master`, `information_schema`, `pragma_*`, имя из `AS` в `ORDER BY`, `"слово"` в SQLite (там это может быть строка), `CURRENT_TIMESTAMP`, неполная таблица, неизвестная таблица, скрытые поля виртуальной таблицы — `missing` пусто.
- [ ] `TestQuery_AgreesWithSQLite`: 30 запросов к одной схеме; `missing` непусто тогда и только тогда, когда SQLite при подготовке отвечает `no such column`.
- [ ] `FuzzQuery`: не падает.

**Приёмка:** в `TestQuery_AgreesWithSQLite` нет ни одного исключения.

### Task 5: Находки четырёх подкатегорий

**Файлы:** создать `internal/dbschema/judge.go`, `judge_test.go`. Работает на моделях, собранных в тесте руками, поэтому не ждёт задач 2–4.

**Даёт:**

```go
type Finding struct {
    Kind    string // no_key | dead_link | link_no_index | filter_no_index | index_repeated | unknown_column | no_rollback
    Part    string // keys | indexes | queries | rollback
    Fact    bool
    DB, Table, Column, Index, Other string // Other: the index or the table it is about
    N       int
    At      []Place
}
type Part struct {
    Name     string
    Share    bool   // completeness: Have of Of; otherwise quality
    Applies  bool   // false: it has no place in this project and is not shown
    Checked  bool
    Why      string // why not, or not all of it
    Have, Of int
}
func Judge(dbs []Database) (parts []Part, found []Finding)
func (f Finding) About() []string // what names it: never a line, so the finding outlives an edit above it
```

| Признак | Срабатывает | Молчит |
|---|---|---|
| `no_key`, факт | Нет ни ключа, ни `UNIQUE` по обязательным полям | Виртуальная, неполная, служебная таблица миграций |
| `dead_link`, факт | Таблицы или поля, на которые указывает связь, нет; поле там не ключ и не уникальное | Схема неполна |
| `link_no_index`, подозрение | Ни один индекс не начинается с полей связи | Начинается ключ или `UNIQUE`; условие индекса — только «поле не пусто»; MySQL (строит сам) |
| `filter_no_index`, подозрение | По полю отбирают запросы трёх и больше разных функций, индекса с него нет | Меньше трёх; поле уже названо в `link_no_index` |
| `index_repeated`, подозрение | Поля индекса — начало другого индекса той же таблицы | Уникальный, с условием, с выражением; из двух одинаковых назван один |
| `unknown_column`, факт | `Query.Missing` у целого запроса | Схема или запрос неполны — место уходит в «проверить руками» |
| `no_rollback`, полнота | У миграции нет отката или он пуст | Инструмент откатов не знает, или схема не из миграций: `Applies: false` |

- [ ] `TestJudge_EveryKindFiresAndIsSilent`: по каждой строке таблицы хотя бы один пример «да» и по одному на каждое «нет»; тест сверяется со списком всех `Kind`, поэтому новый признак без примеров не пройдёт.
- [ ] `TestJudge_NoDatabaseNoParts`: пустой вход — пустые ответы.
- [ ] `TestJudge_PartialSchemaIsNotClean`: неполная схема — `queries` с `Checked: false` и причиной.
- [ ] `TestJudge_StableOrderAndIDs`: тот же вход — тот же порядок; `About()` не меняется от сдвига строк.

**Приёмка:** тесты; признаки включены списком `enabled` в одном месте (нужно задаче 7).

### Task 6: Источники, миграции, сборка схемы

**Файлы:** создать `internal/dbschema/source.go`, `migrations.go`, `read.go`, тесты рядом, `testdata/projects/*`.

**Берёт:** `schemaState.apply`, `dialectOf`, `readGo`, `goConsts`, `readQuery`.

**Даёт:**

```go
type Input struct {
    Files     []string // paths under the project, "/" between the parts
    Read      func(path string) ([]byte, error)
    Truncated bool     // not all the files of the project are listed
}
type Reader struct{ /* what each content was read as, by its hash */ }
func NewReader() *Reader
func (r *Reader) Read(ctx context.Context, in Input) ([]Database, error)
```

**Что считается базой.** Папка миграций — одна база; узнаются по именам и меткам: пары `N_x.up.sql`/`.down.sql`; файл с разделами `-- +goose Up`/`Down`, `-- migrate:up`/`down`, `-- +migrate Up`/`Down`; `V1__x.sql` с `U1__x.sql`; `N_x.sql` подряд; `<время>_x/migration.sql` и папка с `meta/_journal.json` (их создаёт генератор). Нет миграций — файл `.sql` с `CREATE TABLE`. Нет и его — пакет Go, в строках которого есть `CREATE TABLE`. Если таблицы `.sql`-файла есть и в миграциях, это снимок схемы, второй базой он не становится. Файлы `.sql` без описания таблиц — запросы.

**Порядок.** Миграции — по номеру как по числу. В одной строке Go — по порядку. Между строками Go порядок запуска неизвестен: `CREATE` и `ADD COLUMN` складываются, `DROP` и переименование не выполняются. `ALTER` с именем из переменной — `dynamic_ddl` и `Whole: false`, если поля не описаны списком `columnList`; описанные списком входят в схему.

Не читаются `_test.go`, `testdata`, `vendor`, `node_modules`, примеры, созданные файлы и файлы больше 1 МБ. Код на других языках даёт только `mention`: слово-имя таблицы и поля рядом, без вывода.

- [ ] `TestRead_Projects`: `testdata/projects/<имя>` сравнивается с `want.json` целиком: пары up/down; разделы в одном файле; только строки Go; миграции вместе со снимком и строками Go; две базы в двух папках; повреждённый файл; без базы; TypeScript с миграциями.
- [ ] `TestRead_DownNeverFeedsTheSchema`: по примеру на каждый вид; пустой раздел и `SELECT 1` — отката нет.
- [ ] `TestRead_TenComesAfterNine`; `TestRead_TwoMigrationsWithOneNumberMakeItPartial`.
- [ ] `TestRead_DropInAnotherStringDoesNotDelete`: `DROP TABLE` стоит в файле выше `CREATE` — таблица есть.
- [ ] `TestRead_DynamicAlterMakesTheSchemaPartial`; `TestRead_ColumnListIsPartOfTheSchema`.
- [ ] `TestRead_QueryGoesToTheDatabaseThatHasTheTable`; таблица есть в двух базах — место уходит в `ambiguous`.
- [ ] `TestRead_BuiltQueryIsByHand`, `TestRead_OtherLanguagesAreMentions`.
- [ ] `TestRead_UnreadableAndTruncated`: ошибка чтения или `Truncated` — `Whole: false`, а не пустая схема.
- [ ] `TestReader_ReadsAgainOnlyWhatChanged` (счётчик разборов); `TestReader_ForgetsWhatIsGone`; `TestReader_Cancel`.
- [ ] `TestRead_OwnGraphSchema`: файлы `internal/ckg` этого репозитория — таблицы `nodes`, `edges`, `files`, `embedding_cache` есть, связи `edges → nodes` две, временных видов нет.
- [ ] `BenchmarkRead`: 5 000 файлов Go по 300 строк. Записать время; второй проход без изменений — не больше 200 мс.

**Приёмка:** тесты; числа замера в отчёте.

### Task 7: Проба правил

Правило из документа о качестве: больше половины находок ложные — правило не включается, и это записано.

**Файлы:** создать `internal/dbschema/trial_test.go`; `docs/superpowers/specs/2026-12-25-dbschema-trial.md`; при необходимости изменить `enabled` в `judge.go`.

- [ ] `TestTrial` запускается только с `ORCH_DBSCHEMA_TRIAL=<папка с проектами>` и печатает по признакам число находок и места. В обычном прогоне и в CI пропускается.
- [ ] Прогон на этом репозитории и не меньше чем на пяти открытых проектах, папку с которыми готовит ведущий (чужие проекты с компьютера владельца не читаются): пары up/down с PostgreSQL, разделы в одном файле, MySQL, SQLite в строках Go, приложение не на Go с миграциями. Код проектов не запускается и в репозиторий не попадает.
- [ ] По каждому признаку просмотреть руками все находки, но не больше 40: настоящая или ложная. Таблица в документе: признак, проектов, находок, просмотрено, ложных, решение. Проекты описаны видом, а не именем.
- [ ] Ложных больше половины — убрать признак из `enabled`; исправимая причина — пример в тест задачи, где ошибка, и новый прогон.
- [ ] `TestJudge_DisabledKindIsNotReported`.

**Приёмка:** таблица заполнена; ни один включённый признак не ошибается больше чем в половине случаев. Для признака, давшего меньше пяти находок, записано «мало данных». Нет папки с проектами — задача закрывается только для этого репозитория, и так и записано: остальное остаётся долгом до задачи 12.

### Task 8: Правка новой миграцией

**Файлы:** создать `internal/dbschema/edit.go`, `edit_migration.go`, `compare.go`, тесты рядом.

**Даёт:**

```go
type Edit struct {
    Kind    string  `json:"kind"` // add_column | rename_column | drop_index
    Table   string  `json:"table"`
    Column  string  `json:"column,omitempty"`
    To      string  `json:"to,omitempty"`
    Type    string  `json:"type,omitempty"`
    NotNull bool    `json:"not_null,omitempty"`
    Default *string `json:"default,omitempty"`
    Index   string  `json:"index,omitempty"`
}
type FileChange struct { Path, Before, After string; New bool }
type Proposal struct { Files []FileChange; ByHand []Hand; Notes []string } // Notes are codes
type Refusal struct { Code string; Edit int; At *Place } // implements error
func (r *Reader) Propose(ctx context.Context, in Input, dbID, version string, edits []Edit, now time.Time) (*Proposal, error)
type Change struct { Table, Column, Index, What string } // added | removed | renamed | changed
func Compare(before, after []Database) []Change
```

Несколько правок сразу дают одну миграцию. Имя — как у соседей: номер той же ширины или время, вид пары или раздела тот же. Откат пишется всегда, если инструмент его знает. Слова SQL — по диалекту: в MySQL `DROP INDEX i ON t`.

**Отказ** (`Refusal.Code`): `stale` — `version` не та; `generated_migrations` — миграции создаёт генератор, свой файл его запутает; `unknown_dialect` там, где слова различаются; `partial_table`; `bad_name`, `name_taken`; `not_null_needs_default`; `default_not_plain` — допускаются число, строка, `NULL`, `TRUE`, `FALSE`; `bad_type`; `unique_index` — это не лишний индекс, а правило для данных; `implicit_index`; `key_column` — переименование поля, на которое ссылаются.

- [ ] `TestPropose_MigrationMatchesSQLite`: для каждого вида правки и каждого вида папки все миграции с новой выполняются в пустой SQLite; схема равна ожидаемой. Затем откат — схема равна прежней.
- [ ] `TestPropose_OldMigrationsKeepTheirHashes`.
- [ ] `TestPropose_NameFollowsTheNeighbours`: `0009` → `0010`, `9` → `10`, время, `V9__` → `V10__`.
- [ ] `TestPropose_SecondProposalTakesTheNextNumber`: в `Input` уже есть ожидающая миграция.
- [ ] `TestPropose_Refusals`: по примеру на каждый код.
- [ ] `TestPropose_DialectWords`: PostgreSQL и MySQL — сравнение с ожидаемым текстом.
- [ ] `TestPropose_TypeIsOneType`: `TEXT); DROP TABLE users; --` в поле «тип» — `bad_type`.
- [ ] `TestCompare`: добавлено, убрано, переименовано; порядок постоянен.

**Приёмка:** тесты; после каждой правки пакет сам перечитал файлы и сравнил.

### Task 9: Правка схемы в строках Go и имён в запросах

**Файлы:** создать `internal/dbschema/edit_go.go`, `edit_go_test.go`; изменить `edit.go`.

**Правило готовых баз.** Правка текста `CREATE TABLE` не меняет базу, которая уже есть у людей. Поэтому:

| Правка | Когда можно | Что меняется |
|---|---|---|
| Поле | В пакете есть `columnList` с этой таблицей | `CREATE TABLE` и строка в списке |
| Поле, переименование | Таблица пересоздаётся: `CREATE` без `IF NOT EXISTS`, в тексте пакета есть её `DROP TABLE`, номер версии ровно один | Текст, строка списка, если поле в нём есть, и номер версии на единицу больше |
| Лишний индекс | Всегда | Убирается `CREATE INDEX`; заметка `old_databases_keep_index` |
| Остальное | Нельзя: `no_upgrade_path` | Окно предлагает поручить агенту |

Заметка `table_is_rebuilt` при смене версии: данные таблицы в готовых базах будут созданы заново.

**Переименование в запросах** (для схемы и из миграций, и из Go): меняются только места целых запросов, где поле однозначно. Собранные из кусков запросы, `ambiguous`, `mention`, виды, триггеры и строки с экранированием не трогаются и перечисляются в `ByHand`. Запросы из `.sql`-файлов меняются, миграции — нет. Тесты Go тоже читаются здесь: их места — в `ByHand`.

- [ ] `TestGoEdit_MatchesSQLite`: после каждой правки SQL достаётся из нового файла Go, выполняется в пустой SQLite и даёт ожидаемую схему.
- [ ] `TestGoEdit_RefusesWithoutAWayForExistingDatabases`: `IF NOT EXISTS`, два номера версии, нет `DROP` — три отказа.
- [ ] `TestGoEdit_CRLFAndCyrillic`: меняются только нужные байты, концы строк и комментарии на месте.
- [ ] `TestGoEdit_EscapedStringIsByHand`; `TestGoEdit_ResultStillParses` (`go/parser`).
- [ ] `TestRename_QueriesFollow`: `JOIN`, `ON CONFLICT`, `excluded.x`; одноимённое поле другой таблицы не тронуто; каждый новый запрос SQLite принимает.
- [ ] `TestRename_BuiltQueriesAreListedAndUntouched`.
- [ ] `TestRename_OneFileManyPlaces`: три места в одном файле — одно изменение файла.

**Приёмка:** тесты; ни один файл вне `Proposal.Files` не упомянут как изменённый.

---

## Часть Б. Ядро (волна 2)

### Task 10: `db.schema`

**Файлы:** создать `internal/projectcheck/dbinput.go`, `internal/core/runtime_db.go`, тесты рядом; изменить `internal/core/core.go` (поле `db *dbschema.Reader`), после договора — `rpc_methods.go`, `docs/PROTOCOL.md`.

**Берёт:** `Runner.WithGraph`, `Orchestrator.FileMap`, `Orchestrator.OtherFiles`, `Turn.ListStagedPaths`, `Overlay.ReadFile`, `Overlay.RemovedPaths`.

**Даёт:**

```go
type DBSchemaResult struct {
    Available bool                `json:"available"` // there is a code graph
    Databases []dbschema.Database `json:"databases"`
    Uses      []dbschema.Use      `json:"uses"`      // of the table asked for
    UseCounts map[string]int      `json:"use_counts"` // places by table
    Unused    []DBField           `json:"unused"`
    Waiting   []dbschema.Change   `json:"waiting"`   // what the chat's pending edits change
}
type DBField struct { Database, Table, Column string } // database, table, column on the wire
// DBInput lists the project's files for package dbschema; it lives in projectcheck,
// so the check of task 12 and the core read the same ones.
func DBInput(ctx context.Context, g *ckg.Orchestrator, m *ckg.ProjectMap, root string) (dbschema.Input, error)
func (c *Core) DBSchema(ctx context.Context, p DBSchemaParams) (*DBSchemaResult, error)
func (c *Core) dbInput(ctx context.Context, turn *tools.Turn) (dbschema.Input, bool, error) // DBInput with the chat's edits over it
```

Файлы `.sql` в граф не входят, поэтому список берётся из `FileMap` вместе с `OtherFiles`: те же исключения, без файлов с ключами, ссылки не проходятся. Под `WithGraph` берутся только граф и карта; диск читается после, как в `IndexGraph`. Каждый путь идёт через `fsutil.ResolveInWorkspace`. С `session_id` читаются правки чата поверх диска, `Waiting` — разница с диском. С `table` приходят и `Uses`; без неё — только `UseCounts`, чтобы ответ не рос вместе с кодом. Списки «проверить руками» — не больше 200 мест на базу, с числом остальных. Находок здесь нет: их даёт только `project.check`, иначе у одной проблемы было бы два списка.

`Unused` — «возможно, не читается». Поле попадает сюда, только если схема полна, нет ни одного `SELECT *` по таблице, ни одного чтения и отбора, и слово-имя поля не встречается ни в одном другом файле кода. Это подсказка у поля; в находки и в оценку она не идёт.

- [ ] `TestDBSchema_ReadsSQLFilesTheGraphDoesNotHave`; `TestDBSchema_ExcludedAndIgnoredAreLeftOut`.
- [ ] `TestDBSchema_LinkOutOfTheProjectIsNotRead`.
- [ ] `TestDBSchema_ShowsWhatWaits`: ожидающая миграция видна с `session_id` и не видна без него.
- [ ] `TestDBSchema_UnusedIsCareful`: `SELECT *`, имя в шаблоне страницы, имя в теге поля — молчит; настоящий случай — есть.
- [ ] `TestDBSchema_NoDatabase`: пустые списки, не `null`; `TestDBSchema_NoGraph`: `available: false`.
- [ ] `TestDBSchema_DoesNotHoldTheGraph`: пока идёт чтение диска, другой вызов `WithGraph` проходит.
- [ ] `TestDBSchema_Untrusted`: работает в недоверенном проекте — ничего не запускается.

**Приёмка:** `go test -race ./internal/core ./internal/dbschema`; время первого и второго ответа на этом репозитории — в отчёте.

### Task 11: `db.propose`

**Файлы:** изменить `internal/core/runtime_db.go`; создать `internal/core/runtime_db_propose_test.go`. `session_pending.go` не меняется: берутся `pendingView` и `savePending`.

**Даёт:** `func (c *Core) DBPropose(ctx context.Context, p DBProposeParams) (*DBProposeResult, error)`; ответ — `{session_id, pending: wire.PendingOps, by_hand[], notes[]}`.

Порядок: `claimSession`; занята — «session is busy»; `SetCancel`; `enterTurn`, как в `SessionCompact`; замок решений `LockSettling`; чтение через правки чата; `Propose`; слой `Overlay().Fork()` в контексте `tools.WithLayer`; каждое изменение — `patches.Patch` вида `file.write_atomic` с `must_not_exist` или `file_hash` исходного текста через `Runner.ApplyPatchesToStaged`; `app.CommitLayer`; `Overlay().CarryStaged()`; `savePending`. Ошибка на любом шаге — `Runner.DropLayer`.

`CarryStaged` нужен, чтобы правка с карты не считалась работой хода: клиент, который сам принимает работу хода, эту не примет. Сессию создаёт клиент обычным `session.start`; строки в разговор ядро не пишет, модель узнаёт о правке из `<pending_edits>`.

- [ ] `TestDBPropose_WaitsForThePerson`: на диске ничего нового; `session.get` показывает правку; `turn_paths` пуст.
- [ ] `TestDBPropose_AllOrNothing`: третий файл изменился между чтением и записью — в ожидающих ни одного.
- [ ] `TestDBPropose_StaleFileAndStaleDraft`: файл изменён после `db.schema` — отказ `StaleContent`.
- [ ] `TestDBPropose_AcceptWritesWithBackup`: `session.apply_pending` пишет обычным путём; прежние миграции сохранили хеши.
- [ ] `TestDBPropose_OverPendingEdits`: файл уже с ожидающей правкой агента — обе правки в нём.
- [ ] `TestDBPropose_TwoInARow`: у миграций разные номера.
- [ ] `TestDBPropose_BusySession`; `TestDBPropose_HeldByAnotherCore`; `TestDBPropose_SurvivesARestart`.
- [ ] `TestDBPropose_RefusalNamesTheReason`: код и место в `data` ошибки `InvalidParams`.
- [ ] `TestDBPropose_NextTurnIsTold`: сообщение следующего хода содержит `<pending_edits>` с этим файлом.

**Приёмка:** `go test -race ./internal/core -run DB -count=10`.

### Task 12: Категория «База данных»

**Файлы:** создать `internal/projectcheck/db.go`, `db_test.go`; изменить `check.go`, `text.go`, `brief.go`, `internal/arch/baseline.go`, `internal/arch/arch.go` (`FindingID` наружу), `internal/tools/nav/registry.go` (`"db"` в `criterion`), `ui/web/src/69-graph-check.js`, `i18n.js`, `docs/PROTOCOL.md`.

**Нужно от этапа 5** (новый счёт), в таком виде:

1. реестр: `projectcheck.Register(projectcheck.Check{ID, Category, Sub, Kind, Certainty, Needs, Run})`, где `Run(ctx, projectcheck.Input) projectcheck.Result`; здесь четыре строки категории `db`: `keys`, `indexes`, `queries`, `rollback`;
2. у `Result` — «проверено», «частично», «здесь не запускалась», «не относится», причина, «есть N из M», находки `arch.Finding`;
3. база читается один раз на все четыре строки: `Input` хранит общий ответ на время одной проверки;
4. версия правил в отчёте и правило «новая проверка не делает находки новыми».

Пятая строка категории, «Запрос в цикле», приходит с этапом 5б и берёт наличие базы отсюда.

`dbRows(parts []dbschema.Part, found []dbschema.Finding)` в `db.go` переводит одно в другое; цены берутся у этапа 5, своих здесь нет.

**Если счёта этапа 5 ещё нет**, категория встаёт в нынешний `score()`:

- база есть — девятая запись `Category{Name: "db"}` в конце списка, и `checked` идёт из девяти; базы нет — записи нет, прежние тесты «всегда восемь» верны;
- подкатегория качества: 10 − `costProblem` за факт − `costHint` за подозрение; одни подозрения не опускают её ниже 7. «Изменения с откатом»: 10 × доля;
- категория — среднее проверенных подкатегорий; применимая не проверена или схема неполна — `partial`, не выше 8; ни одна не проверена — `unchecked`;
- `counts`: `no_key`, `dead_links`, `no_index`, `repeated_indexes`, `unknown_columns`, `migrations`, `without_rollback`.

С приходом нового счёта `dbMark` удаляется, `dbRows` остаётся. Задачу лучше делать сразу после него: тогда временного кода нет. Вести её отдельно стоит, только если этап 5 задержится.

**Первое появление.** В проекте, который уже проверяли, находки базы иначе все станут «новыми». `arch.Baseline` получает `Criteria []string` — что сравнивали; у критерия, которого там нет, находки первый раз становятся известными. Нет поля — считается `arch` и `logic`. Критерий, который в этот раз не проверен, не даёт строк «исчезло». Если этап 5 решит это иначе, берётся его способ.

- [ ] `TestDB_NoDatabaseNoCategory`; `TestDB_CategoryAppearsWithADatabase`.
- [ ] `TestDB_ScoreTable`: чисто; один факт; десять фактов; сто подозрений — не ниже 7; откатов 3 из 10; неполная схема — не выше 8; откат не применим.
- [ ] `TestDB_FirstSightIsKnownNotNew`; `TestDB_UncheckedIsNotFixed`.
- [ ] `TestDB_AcceptedCountsForNothing`; `TestDB_FindingIDSurvivesALineShift`.
- [ ] `TestBrief_WithoutADatabaseIsTheSame`: текст для модели без базы прежний до байта; `TestStepZeroFitsASmallLocalWindow` проходит.
- [ ] `TestDescribe_EveryDBKind`: у каждого признака есть своя фраза в терминале.
- [ ] Окно, `tests/map-under.test.mjs`: «the database stands under "is it easy to change"»; «every kind of a database finding has words in both languages»; «a finding of a table names it in backticks for the model».

**Приёмка:** отчёт версии 29 по-прежнему читается; `orchestra check` на проекте с миграциями показывает строку базы; время проверки до и после — в отчёте.

---

## Часть В. Окно (волна 3)

Во всех трёх задачах действует «приёмка вида» первого этапа. Две задачи окна одновременно не идут.

### Task 13: Рисунок базы

**Файлы:** создать `ui/web/src/76-db-model.js`, `76-db-view.js`, `76-db.js`, `ui/web/css/db.css`, `ui/web/scripts/tests/db-model.test.mjs`, `db-view.test.mjs`, `db-kit.mjs`; изменить `70-graph.js` (переключатель), `bundle-web.mjs` (новые файлы — перед `70-graph.js`), `index.src.html`, `i18n.js`.

**Даёт:**

```js
DbModel.layout(database, { selected, field, waiting }) // → { tables: [{name,x,y,w,h,rows,free}], links: [...], w, h }
createDbView(host, { tell })                          // → { show(layout), on(type, fn), focus(table), relabel() }
createDb(o)                                           // → { root, has(), show(), refresh(), pick(table, field), draw() }
```

Переключатель «Код | База» в полосе карты; без базы его нет. Таблица — справа от тех, на кого ссылается; круг ссылок не зацикливает раскладку. Таблицы без связей — рядом снизу с подписью. Видны ключ, связи и выбранное поле. Несколько баз — выбор по имени. Неполная схема — строка «прочитано не всё» с причиной. Масштаб, сдвиг, «показать всё», клавиатура — как у карты кода. Место и выбор помнятся по проекту.

`db.schema` спрашивается после чтения карты и там же, где она обновляется: конец хода, принятие и отклонение правок. Ответ чужого проекта или чата отбрасывается.

- [ ] «the switch is there only with a database»; «two databases can be chosen between».
- [ ] «a table stands right of what it points at»; «a circle of links has a layout»; «a table that points at itself».
- [ ] «200 tables are laid out within 50 ms»; «names are cut and whole in the title».
- [ ] «names of the project are text, never markup» (имя таблицы — разметка с обработчиком).
- [ ] «an answer for another project is dropped»; «the choice outlives a refresh».
- [ ] «arrows and Enter reach every table»; «the language changes in place».

**Приёмка:** приёмка вида; на схеме из 200 таблиц движение без рывков.

### Task 14: Таблица, поле, код, проблемы

**Файлы:** создать `ui/web/src/76-db-under.js`, `ui/web/scripts/tests/db-under.test.mjs`; изменить `76-db.js`, `69-graph-check.js` (находка базы открывает таблицу), `80-workspace-files.js` или его нынешний способ открыть файл на строке, `i18n.js`.

Под рисунком: без выбора — «Состояние» (сколько таблиц, связей, миграций, чем описана), «Проблемы», «Таблицы»; у таблицы — «Поля», «Код», «Проблемы». У поля: тип, ключ, связь, где читается и пишется, «проверить руками» отдельным списком, «возможно, не читается». Место открывает файл на строке. Проблемы — те же находки `project.check`, с «Исправить» и «Так задумано». «В задачи» — только если этап 2 уже дал вызов.

- [ ] «a field says where it is read and written»; «built queries stand apart and say why».
- [ ] «possibly unread is worded as a guess and has no mark».
- [ ] «a finding of the state opens its table»; «a place opens the file at its line».
- [ ] «what was not read is said, not shown as nothing»; «no number of rows anywhere».

**Приёмка:** приёмка вида.

### Task 15: Черновик и правка

**Файлы:** создать `ui/web/src/76-db-edit.js`, `ui/web/scripts/tests/db-edit.test.mjs`; изменить `76-db.js`, `76-db-under.js`, `i18n.js`.

Черновик живёт в окне, привязан к проекту и `version` базы; изменилась схема — черновик помечен, собрать его нельзя, пока человек не подтвердит заново. «Собрать правку»: открытый чат, если он свободен, иначе новый (`session.start`) с именем через `session.set_meta`. Ответ кладётся через `keepPending` и `postPending`, открывается вкладка «Изменения». Рядом сказано, сколько мест проверить руками и что будет с готовыми базами. Ожидающее видно на рисунке пометкой и словом.

При отказе — причина словами. Где правку сделать нельзя, есть «Поручить агенту»: текст попадает в поле ввода, сам не отправляется.

- [ ] «a draft is sent with the version it was drawn on»; «a changed schema holds the draft back».
- [ ] «a busy chat is left alone: a new one takes the edit».
- [ ] «the edit waits in Changes and is not accepted by itself, with full access too».
- [ ] «what waits is marked with a word, not only a colour».
- [ ] «every refusal has words in both languages»; тест сверяет коды Go и ключи.
- [ ] «to the agent fills the field and sends nothing».
- [ ] «Escape closes the form first, then the field, then the table».

**Приёмка:** приёмка вида; полный путь: поле → черновик → «Изменения» → принять → поле на рисунке без пометки.

### Task 16: Документы и сквозная приёмка

**Файлы:** `docs/PROTOCOL.md`, `docs/CHANGELOG.md`, `docs/clients-coverage.md`, `ui/web/README.md`, `docs/architecture/modules.md`, `CLAUDE.md` (одна строка о пакете).

- [ ] Сквозной прогон в `tests/e2e_nollm`: временный проект с миграциями, `db.schema` → `db.propose` → `session.apply_pending` → `db.schema`; живой модели и базы нет.
- [ ] Все проверки общего списка, `golangci-lint`, `gofmt`, `tests/importrules`.
- [ ] Поиск по диффу: местных путей, имён людей и других проектов нет.

### Task 17: Числа из живой базы. Необязательно, сейчас не делать

**Ответ на вопрос владельца.** Отдельная кнопка только для чтения возможна, но сейчас не стоит своей цены:

- без новой зависимости читается только SQLite; для PostgreSQL и MySQL нужны драйверы и чужие пароли;
- из кода обычно не видно, где лежит база;
- «только чтение» не бесплатно: рядом с базой в режиме WAL могут появиться служебные файлы, а счёт строк в большой таблице долог;
- ни одна подкатегория оценки этих чисел не требует.

Если владелец решит делать: отдельный пакет, а не `dbschema`; только SQLite; файл выбирает человек; согласие каждый раз и только в доверенном проекте; `mode=ro` и `query_only`; предел 5 секунд на таблицу; дата снимка рядом с числом; числа не сохраняются и модели не уходят. Перед началом — проба, что файл базы и папка рядом не изменились. Размер S–M и новый метод договора.

---

## Договор: что добавляется в версию 30

| Имя | Вид | Поля |
|---|---|---|
| `db.schema` | метод | `DBSchemaParams{session_id?, database?, table?}`; ответ `DBSchemaResult` остаётся в `internal/core` (несёт типы `dbschema`), в `signatures.go` второе имя пустое |
| `db.propose` | метод | `DBProposeParams{session_id, database, version, edits: DBEdit[]}` → `DBProposeResult{session_id, pending: PendingOps, by_hand: DBPlace[], notes: string[]}` |
| `DBEdit` | тип | `kind, table, column?, to?, type?, not_null?, default?, index?` |
| `DBPlace` | тип | `table?, column?, reason, file, line` |
| `project.check` | поле отчёта | категория и критерий `db`, только когда база есть; виды находок `db_*`; если счёт этапа 5 не готов, `categories` — восемь или девять |
| `project_check` | инструмент | `"db"` в `criterion`; нужна ли новая `ToolsVersion`, решает общая задача договора |

Уведомлений и запросов к клиенту нет. `OpsVersion` не меняется.

## Надписи и новые файлы окна

| Область `i18n.js` | Где |
|---|---|
| `db.*` | рисунок, таблица, поле, код |
| `db.edit.*`, `db.refuse.<код>`, `db.note.<код>` | черновик, отказы, заметки |
| `db.why.<код>`, `db.hand.<причина>` | что не прочитано и что проверить руками |
| `mu.cat.db`, `mu.raise.db`, `mu.why_not.db`, `mu.part.db`, `mu.why.db_*`, `mu.find.db_*`, `graph.check.kind.db_*` | состояние и проблемы |

Новые файлы: `76-db-model.js`, `76-db-view.js`, `76-db-under.js`, `76-db-edit.js`, `76-db.js`, `css/db.css`. Приставка классов — `db-`.

## Что нужно от других этапов

| От кого | Что | Без этого |
|---|---|---|
| Этап 5, части 1–2 | Новый счёт (вид — в задаче 12) | Временная девятая категория |
| Этап 2 | Вызов «В задачи» | Кнопки нет |
| Общая задача договора | Версия 30 с таблицей выше | Методы ядра готовы, но не названы в договоре |

Защита путей этапа 2 не нужна: своих записей в проекте этап не заводит.

## Проверка себя по приёмке

| Приёмка из плана этапов и проекта | Тест |
|---|---|
| Своя подборка примеров | `TestRead_Projects`, `TestDDL_AgreesWithSQLite`, `TestDDL_PostgresAndMySQL` |
| Таблицы, поля, связи, индексы из `*.sql` и строк Go | `TestRead_Projects`, `TestRead_OwnGraphSchema` |
| Где поле используется | `TestQuery_Uses`; «a field says where it is read and written» |
| Схема после каждой правки создаётся в пустой SQLite и сравнивается | `TestPropose_MigrationMatchesSQLite`, `TestGoEdit_MatchesSQLite` |
| На каждый признак — пример «срабатывает» и «молчит» | `TestJudge_EveryKindFiresAndIsSilent` |
| Новая миграция, прежние не меняются | `TestPropose_OldMigrationsKeepTheirHashes`, `TestDBPropose_AcceptWritesWithBackup` |
| Обычные правки, которые ждут решения | `TestDBPropose_WaitsForThePerson` |
| Нет базы — нет строки | `TestDB_NoDatabaseNoCategory`, `TestJudge_NoDatabaseNoParts` |
| Живую базу не открываем | `TestPackage_ImportsNoDatabase` |
| Чисел строк нет | «no number of rows anywhere» |
| «Не читается» — подозрение | `TestDBSchema_UnusedIsCareful`; «possibly unread is worded as a guess and has no mark» |
| Собранные запросы — «проверить руками» | `TestRead_BuiltQueryIsByHand`, `TestRename_BuiltQueriesAreListedAndUntouched` |
| Правило включается после пробы | задача 7, `TestJudge_DisabledKindIsNotReported` |

**Чего приёмка не покрывает.** Для PostgreSQL и MySQL исполнить правку в тесте нечем: сравнивается текст с ожидаемым. Это видно в `TestPropose_DialectWords` и `TestDDL_PostgresAndMySQL` и должно быть сказано в `docs/CHANGELOG.md`.

## Решено без владельца

| Решение | Почему | Цена перемены |
|---|---|---|
| Числа строк из живой базы сейчас не делаем | Задача 17 | S–M, отдельная задача |
| «Возможно, не читается» — подсказка у поля, без оценки | В документе о качестве такой подкатегории нет | Мала: признак в `Judge` и пример |
| Инструмента `db_schema` для модели нет | План этапов его не просит, а место в запросе занято; находки модель видит через `project_check` | Мала: описание, строка в `toolspec`, версия инструментов |
| Свой разбор SQL без пробы двух способов | Готовая грамматика не знает слов SQLite | Велика после задачи 4 |
| Инструмент без откатов — подкатегории «Изменения с откатом» нет | Иначе проект наказан за выбор инструмента | Мала |
| Лишний индекс — в подкатегории «Индексы», подозрением | Правка для него есть, а признака в документе не было | Мала |
| В схему из строк Go поле добавляется, только если готовые базы его получат | Иначе правка выглядит сделанной и ломается у людей | Мала: снять отказ и оставить заметку |
| Миграции генераторов не пишем | Свой файл расходится с их журналом | Средняя, по одному генератору |
| Использование полей точно — только в Go и `.sql`; в других языках — упоминания | План этапов: остальные способы по одному, по просьбе | Средняя на язык |
| Правка идёт в открытый свободный чат, иначе в новый | Не мешает ходу | Мала |
