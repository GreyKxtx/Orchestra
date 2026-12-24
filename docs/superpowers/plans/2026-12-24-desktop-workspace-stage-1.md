# Рабочее место, этап 1: новый вид, карта и состояние проекта

> **Исполнителям:** обязательный навык superpowers:subagent-driven-development. Каждую задачу делает новый субагент, после неё другой субагент её проверяет. Шаги отмечаются (`- [ ]`).

**Цель:** окно Orchestra выглядит и работает как утверждённый прототип: дерево проектов и чатов, чат с полосой стадий, панель с вкладками, карта проекта с оценкой состояния, три уровня доступа. Все данные настоящие.

**Устройство:** новое окно строится отдельными файлами веба вокруг прежнего чата; чат общий с VS Code и меняет вид, но не поведение. Недостающие данные добавляет ядро, одной версией протокола 29. Каждая задача оставляет приложение рабочим.

**Средства:** Go, JavaScript без фреймворка (одна сборка `ui/web/scripts/bundle-web.mjs`), CSS, SVG, `node:test`. Новых зависимостей нет.

**Проект:** `docs/superpowers/specs/2026-12-24-desktop-workspace-design.md`

## Общие требования

- Прототип лежит вне репозитория; его путь и адрес ведущий пишет в задании. В код, тесты, сообщения коммитов и документы не попадают местные пути, имена людей и других проектов.
- **Ни одного числа из прототипа.** Нет данных — надпись «не проверено» или элемента нет.
- `ProtocolVersion` становится 29 один раз, в задаче 7. Остальные задачи ядра дополняют запись `v29`. `MinProtocolVersion` 25, `OpsVersion` 1, `ToolsVersion` 19 не меняются.
- После правки `protocol/wire` или `protocol/version.go`: `go generate ./protocol/wire`, `node ui/web/scripts/bundle-web.mjs`, `node ui/web/scripts/check-web.mjs`; раздел в `docs/PROTOCOL.md`.
- CSP: нет `style="…"` в создаваемой разметке, нет `<style>` на лету, нет `blob:`. Размеры и цвета ставятся через `el.style.setProperty`.
- Каждый `id`, который ищет код, остаётся на странице (`ui/web/scripts/check-web.mjs`).
- Новый файл `ui/web/src/*.js` — одна фабрика с уникальным именем и строка в списке `bundle-web.mjs`. Новый CSS — копирование там же и `<link>` в `ui/web/index.src.html`. Классы — с приставкой своей части (`mn-`, `pn-`, `mp-`, `st-`, `cp-`).
- Списки обновляются по ключу (`reconcileByKey`), а не заменой `innerHTML`: фокус, прокрутка и наведение сохраняются.
- Каждая надпись — ключ в `ui/vscode/media/i18n.js`, сразу `en` и `ru`.
- Любое меню, подсказка и окно показываются через `popup` из задачи 2: браузер — отдельное окно системы, и всё прочее окажется под ним.
- Движение не дольше 250 мс и выключено при `prefers-reduced-motion`. Цвет только у состояния, и рядом всегда слово.
- `orchestra web`, `core` и окно запускаются для проверки только с отдельным `USERPROFILE` и временным проектом.
- Старый код, стиль и тест убирает та же задача, что даёт замену.

**Приёмка каждой задачи с интерфейсом** (дальше «приёмка вида»): снимки рядом с прототипом при ширине 1440, 1100 и 760; обе темы; оба языка; масштаб 100 и 125; управление с клавиатуры и видимый фокус; меню поверх открытого браузера; консоль без ошибок.

**Проверки перед каждым коммитом:**

```bash
go vet ./... && go test ./...                       # если менялся Go
cd ui/vscode && npm run compile && npm run check:webview && npm test; cd ../..
node ui/web/scripts/check-web.mjs && node ui/web/scripts/adapter-test.mjs
node ui/desktop/scripts/picker-test.mjs && node ui/desktop/scripts/paint-test.mjs
```

Исходное состояние на 2026-12-24: всё перечисленное зелёное.

## На что смотреть особо

1. **Большой проект, больше 5 000 файлов.** Карта открывается и двигается, а не замирает. — задачи 12, 14.
2. **Проект без Go, пустая папка, папка без Git.** Нет данных — «не проверено» и понятный пустой экран, а не 10 из 10. — задачи 13, 15, 22.
3. **Ход идёт в чате, который не на экране.** Дерево показывает «ждёт вас», ответ не теряется при переключении. — задачи 7, 8, 11.
4. **Русские имена, пробелы и очень длинные пути.** Подписи обрезаются, нажатие открывает тот файл. — задачи 12, 14.
5. **Ядро перезапустилось посреди хода.** Чат показывает «прервался» и кнопку «Продолжить», а не вечное «работает». — задачи 7, 11.

## Кто что делает

- Ведущий раздаёт задачи по порядку и сам правит только общие места при слиянии: `index.src.html`, список в `bundle-web.mjs`, `i18n.js`, `icons.js`, созданные файлы протокола, `ui/web/static/`.
- Работа идёт в отдельной копии рабочего дерева, на местной ветке.
- **Одно исключение из порядка:** одновременно могут идти одна задача ядра (7, 12, 13, 16, 18–22) и одна задача интерфейса, каждая в своей копии. Две задачи интерфейса сразу — никогда: они обе переписывают `ui/web/static/`. При слиянии `static/` собирается заново.
- `docs/PROTOCOL.md` и `protocol/*` в каждый момент правит одна задача ядра.

| Часть | Задачи | Что можно посмотреть в конце |
|---|---|---|
| А. Основа | 1–5 | Новые цвета, шрифты, логотип в прежнем окне |
| Б. Окно и чат | 6–11 | Дерево, панель с вкладками, поле ввода, полоса стадий |
| В. Карта и состояние | 12–17 | Карта с кругами, код по нажатию, оценки, проблемы, ход на карте |
| Г. Управление | 18–25 | Три уровня доступа, модель чата, коммит из чата, вкладки панели |
| Д. Завершение | 26–29 | Поиск, сочетания, настройки, собранное окно |

---

## Часть А. Основа

### Task 1: Ранние исправления

**Файлы:** изменить `internal/memory/inject.go`, `internal/memory/import.go`, `internal/memory/io.go`; тесты рядом. Отдельным первым коммитом — готовая правка `internal/ckg/store.go` и `store_indexes_test.go`.

**Даёт:** `func headBytes(s string, maxBytes int) string` — начало текста, не режет букву; `func expandImports(content, dir, root string) string`, где `root` — корень проекта, а не папка файла.

- [ ] Коммит готовой правки индексов: `ckg: drop the indexes that repeat another`.
- [ ] Тест `TestInject_KeepsTheStartOfTheInstructions`: файл из строки `НАЧАЛО`, 20 КБ русского текста и строки `КОНЕЦ`; в запросе есть `НАЧАЛО`, нет `КОНЕЦ`, `utf8.ValidString` верно, пометка об обрезке стоит в конце.
- [ ] Тест `TestInject_NotesKeepTheirTail`: заметки сессии и `agent.md` по-прежнему сохраняют конец.
- [ ] Тест `TestImport_StaysInsideItsRoot`: `@import ../../secret.md` и ссылка-выход из проекта не читаются, строка остаётся с пометкой `(import error: outside the project)`; `@import docs/a.md` работает. Для `~/.orchestra/ORCHESTRA.md` корень — его папка.
- [ ] Тест `TestInject_FullLayersStillStartAtTheStart`: все слои заполнены до предела — после общей обрезки (`FormatInjectReport`) начало инструкций на месте и весь блок не больше предела. То же для `LazyOrchestraFile`.
- [ ] Увидеть, что новые тесты падают; исправить. Обрезка с начала — только у слоёв инструкций; `tailBytes` и `truncateToMax` для заметок не менять. Путь проверяет `fsutil.ResolveInWorkspace`.
- [ ] `go test ./internal/memory ./internal/agent ./internal/ckg` проходит; `docs/memory.md` говорит, какая часть файла доходит до модели. Коммиты по одному на исправление.

### Task 2: Швы интерфейса, без видимых перемен

**Файлы:** создать `ui/web/src/04-ui-kit.js`; разрезать `ui/web/rail.css` на `ui/web/css/{menu,composer,talk,map,panel,start}.css`; вынести полосу действий из `78-workspace.js` в `76-activity.js`; разделить `adapter-test.mjs` на `ui/web/scripts/tests/*.test.mjs` с общим `harness.mjs`, прежний файл запускает их все. Изменить `bundle-web.mjs`, `watch-web.mjs`, `index.src.html`, `65-browser-panel.js`, `internal/cli/web_test.go` (он ищет `rail.css` в сборке).

**Даёт:**

```js
UI.popup(anchor, el, { onClose, align }) // → { close() }; одно открытое, Esc и нажатие мимо закрывают
UI.toast(text, { action, onAction, ms }) // ms по умолчанию 5000
UI.list(host, items, keyOf, make, update) // обновление по ключу
UI.el(tag, className, text)
UI.popupRects()                          // читает browserPopupRects()
```

- [ ] Тест «an open popup is known to the browser view»: после `UI.popup` прямоугольник окна есть в `browserPopupRects()`, после закрытия нет.
- [ ] Тест «a keyed list keeps its nodes»: после перестановки и обновления узлы те же, фокус на месте.
- [ ] Тест «Escape closes only the top popup and returns focus».
- [ ] Реализовать, перенести стили в исходном порядке. Снимки до и после при 1440 и 760 в обеих темах совпадают попиксельно.
- [ ] Число тестов не уменьшилось (182 и новые). Коммит.

### Task 3: Настройки окна, которые переживают перезапуск

**Файлы:** создать `internal/uistate/store.go` с тестом, `internal/webtransport/uistate.go` с тестом, `ui/web/src/05-prefs.js`; изменить `internal/webtransport/server.go`, `internal/cli/web.go`, `ui/web/theme-boot.js`, `index.src.html` и места, где читается `localStorage`.

**Даёт:** `uistate.Open(path string) *Store`, `(*Store).Get(scope string) (json.RawMessage, error)`, `(*Store).Merge(scope string, patch json.RawMessage) error`; маршруты `GET /api/ui-state?scope=<app|id проекта>`, `PATCH /api/ui-state?scope=…`, `GET /ui-state.js` (присваивает `window.ORCH_UI_STATE`); в клиенте `prefs.get(key, fallback)`, `prefs.set(key, value)`, `prefs.project(id)`.

- [ ] Сначала проверить на собранном окне, теряются ли тема и язык после перезапуска; ответ записать в отчёт. Если не теряются, маршруты всё равно нужны браузеру на другом порту, но перенос старых значений проще.
- [ ] Go-тесты: два `Merge` разных ключей одновременно сохраняют оба; `null` удаляет ключ; больше 256 КБ — отказ; испорченный файл читается как пустой; область `../x` отклоняется; запись атомарна (`fsutil.AtomicWriteFile` под `fsutil`-замком) в `~/.orchestra/ui.json`.
- [ ] Тест сервера: без токена, с чужим `Origin` и с `Sec-Fetch-Site`, отличным от `same-origin` и `none`, — отказ (скрипт с соседнего порта не присылает `Origin`); значение, записанное одним сервером, отдаёт второй на другом порту; `/ui-state.js` не может закончить скрипт раньше времени (значение `</script>` экранировано).
- [ ] Тест клиента: прежние ключи `orchestra.theme|scale|lang|railWidth|railCollapsed|browser.*` переносятся один раз; без сервера работает `localStorage`; запись не чаще раза в 300 мс.
- [ ] Тема, масштаб и язык применяются до первой отрисовки. Коммит.

### Task 4: Переименование цветов, без видимых перемен

**Файлы:** `ui/vscode/media/chat.css`, `settings.css`, `ui/web/settings-theme.css`, `ui/web/css/*.css`, `65-browser-panel.js`, `69-graph-check.js`, `70-graph.js`.

**Даёт:** имена `--muted-foreground` (бывший `--muted`), `--hover-bg` (бывший `--accent`), `--field-bg` (бывший `--input`). Имена `--muted`, `--accent`, `--input` свободны.

- [ ] Проверка в `check-web.mjs`: переменная, которую читают CSS или `getPropertyValue`, где-то объявлена; старые имена не встречаются. Увидеть падение.
- [ ] Заменить; значения не трогать. Снимки чата, графа, настроек и браузерной панели до и после совпадают. Коммит.

### Task 5: Цвета, шрифты, логотип, значки

**Файлы:** создать `ui/vscode/media/tokens.css` (подключить в `index.src.html`, странице настроек и `ui/vscode/src/chat/panel.ts`), два файла Geist Mono в `ui/vscode/media/fonts/` с лицензией, `ui/web/src/06-mark.js`; изменить `icons.js`, `ui/web/favicon.ico`, `ui/desktop/icon.svg`, `build-icons.mjs`.

**Даёт:** `--background --foreground --card --popover --primary --muted --accent --border --input --ring --success --warning --destructive`, `--sp-0-5 --sp-1 --sp-1-5 --sp-2 --sp-3 --sp-4 --sp-5 --sp-7`; `mark(state)`, где `state` — `idle | live | ask`; 18 новых значков: `window camera compare mic access-full table sidebar pin archive sun moon screen keys eye bell info coin updown`.

- [ ] Тёмная тема по умолчанию, светлая через `data-theme="light"`; класса `.dark` нет. Увеличение на широком экране одно — прежнее, через масштаб страницы.
- [ ] Тест контраста в `check-web.mjs`: текст к фону не ниже 4,5:1, вторичный не ниже 4,5:1, рамка фокуса не ниже 3:1, в обеих темах.
- [ ] Логотип: куб в круге; три состояния; при `prefers-reduced-motion` не движется; точка на значке вкладки, когда ждут ответа.
- [ ] Приёмка вида; чат в VS Code читается в светлой и тёмной теме. Коммит.

---

## Часть Б. Окно и чат

### Task 6: Каркас и панель с вкладками

**Файлы:** создать `ui/web/src/44-panel.js`, `ui/web/css/shell.css`; изменить `index.src.html`, `65-browser-panel.js`, `70-graph.js`, `78-workspace.js`, `80-workspace-files.js`.

**Даёт:** `panel.register({ id, icon, titleKey, mount(host), onShow(), onHide(), badge() })`, `panel.open(id, args)`, `panel.close(id)`, `panel.current()`; id: `changes files map terminal browser log agents`.

- [ ] Тесты: «a tab keeps its view when another is shown» (узел тот же, прокрутка на месте); «open tabs and width are remembered per project»; «the browser view follows the panel» (после анимации вызван `placeBrowser()`); «Ctrl+B and Ctrl+J fold the sides».
- [ ] Три столбца, перетаскивание ширины, свёртывание с анимацией. При 1100 панель ложится поверх чата, при 760 видно что-то одно. Прежние виды переезжают во вкладки как есть; «Журнал» и «Помощники» открываются через «+». Старый переключатель скрыт, `id` на месте.
- [ ] Приёмка вида. Коммит.

### Task 7: Ядро: чаты

**Файлы:** `protocol/version.go`, `protocol/wire/methods.go`, `signatures.go`, новый `protocol/wire/session_meta.go`; `internal/sessionfile/snapshot.go`, `store.go`; `internal/core/session/persist.go` (иначе следующее сохранение сотрёт новые поля); `protocol/wire/events.go`; `internal/core/rpc_methods.go`, новый `internal/core/session_meta.go`; `internal/webtransport/server.go`; `docs/PROTOCOL.md`.

**Даёт:** `ProtocolVersion = 29`; метод `session.set_meta {session_id, title?, pinned?, archived?}` → `{meta}` (отсутствующее поле не меняется); в `session.list` поля `pinned`, `archived`, `status` (`idle | running | waiting | interrupted`), `has_pending`; `GET /api/projects/{id}/sessions` → `{sessions[], partial}` для закрытого проекта; у `question/ask` поле `kind`: `"plan"` у вопроса `plan_exit`, иначе пусто.

- [ ] `TestPrune_KeepsPinnedAndArchived`: при `keep = 1` остаются закреплённый, архивный и новейший.
- [ ] `TestSessionList_SaysWhatEachChatIsDoing`: во время хода `running`, пока ядро ждёт ответа `waiting`, после — `idle`; сессия с незаконченным ходом от прежнего ядра — `interrupted`.
- [ ] `TestSetMeta_DoesNotTouchARunningTurn`: имя и закрепление меняются во время хода и не теряются при его сохранении; `updated_at` не сдвигается.
- [ ] `TestClosedProjectSessions`: только для проекта из известного списка; ответ в пределах `sessionDirBudget`, не успели — `partial: true`; ядро проекта не создаётся.
- [ ] `TestPlanExit_SaysItIsAPlan`: вопрос о плане приходит с `kind: "plan"`, обычный — без него.
- [ ] Реализовать, перегенерировать договор, документировать. Коммит.

### Task 8: Дерево проектов и чатов

**Файлы:** переписать отрисовку в `41-projects-rail.js` и `42-projects-chrome.js`, `ui/web/css/menu.css`; создать `45-account.js`; изменить `40-projects.js`, `43-start-screen.js`, `ui/web/css/start.css`.

**Использует:** `UI.list`, `UI.popup`, `UI.toast`, `prefs`, `session.set_meta`, `/api/projects/{id}/sessions`.

- [ ] Тесты: «a closed project shows its chats without opening it»; «a chat waiting for an answer is lifted under Ждут вас»; «rename in place, Escape keeps the old name»; «delete waits 8 seconds and can be undone» (`session.close` уходит только после срока; при закрытии окна чат остаётся); «archive hides the chat, search still finds it»; «an action on a chat of a closed project opens the project first, without switching to it»; «the row keeps focus through a repaint».
- [ ] Разделы: «Ждут вас», «Закреплённые», проекты с чатами по дням. Состояние — точка и слово. Меню строки: переименовать, закрепить, в архив, удалить, скопировать ссылку на чат. Внизу аккаунт: тема, масштаб, язык, настройки. Вкладки чатов в шапке скрыты, `Ctrl+Tab` листает недавние.
- [ ] Стартовый экран в новом виде; клонирование и доверие работают.
- [ ] Приёмка вида; 300 чатов в проекте прокручиваются без задержки. Коммит.

### Task 9: Поле ввода

**Файлы:** создать `61-model-menu.js`; изменить `60-composer.js`, `62-send-queue.js`, `chat-src/06-composer.js`, `chat-src/05d-tools.js` (меню контекста), `ui/web/css/composer.css`; удалить `77-composer-options.js`.

**Использует:** `runtime.list_providers`, `runtime.set_model`, `context_estimate`.

- [ ] Тесты: «one list holds the models of every provider» (одна и та же модель у двух провайдеров — две строки с именем провайдера); «search matches the name and the provider»; «recent and pinned models come first»; «a provider without a key offers to connect it, not an empty group»; «the last known list is shown when a provider does not answer», с пометкой.
- [ ] Разделы: недавние, закреплённые, «На этом компьютере», «В облаке». Поле, которого ядро не прислало, не рисуется.
- [ ] Режимы: шесть основных, Build и Explore в «Ещё». Контекст: полоса по частям и словами, что занимает место, с кнопкой «Сжать». Доступ пока два уровня: «Спрашивать» и «Полный доступ».
- [ ] То, что было в удаляемом меню, остаётся: усилие (`profile` fast / precision) — в меню модели, роли Оркестра — в меню режимов, три переключателя браузера — в меню доступа. Тест: «every control of the old options menu is reachable».
- [ ] Очередь, `@`, `/`, вставка картинки, отправка во время хода работают: их прежние тесты зелёные.
- [ ] Приёмка вида. Коммит.

### Task 10: Лента

**Файлы:** `chat-src/03-markdown.js`, `05a-subagents-turn.js`, `05b-overlays.js`, `05d-tools.js`, `05e-messages.js`, `chat.css`, `ui/web/css/talk.css`.

- [ ] Тесты: «finished steps fold into one line with a count, a failed step stays open»; «unfolding survives new steps»; «streaming does not move what is being read» (прокрутка вверх отпускает нижний край).
- [ ] Свёрнутая строка говорит словами: «Прочитал 6 файлов, изменил 2, выполнил 3 команды». Помощники показаны рядом с вызовом, который их запустил. Разрешения и вопросы пока остаются там, где были.
- [ ] Ход из 500 шагов не тормозит ввод: время обработки события меряется до и после и не растёт больше чем на 10 %.
- [ ] Приёмка вида в вебе и в VS Code. Коммит.

### Task 11: Полоса стадий

**Файлы:** создать `ui/web/src/63-stages.js`, `ui/web/css/stages.css`; изменить `30-adapter-asks.js`, `10-adapter-session.js`, `76-activity.js`, `chat-src/04-diff-tools.js` (только место показа).

**Даёт:** `stageOf(state) → "plan" | "work" | "ask" | "error" | "edits" | "commit" | null` — чистая функция; `stages.render(state)`.

- [ ] Тест-таблица `stageOf`: план ждёт решения (`kind: "plan"`); идёт работа; вопрос важнее работы; ошибка; ход прерван; правки ждут; ничего не ждёт — `null`.
- [ ] Тесты: «an answer goes to the chat that asked, after a switch»; «two questions are answered one after another»; «Continue sends resume with the turn's id»; «a request about someone else's text is never answered by the access level».
- [ ] Тест: «a running workflow shows its stage in Работа».
- [ ] Разрешения и вопросы переезжают в полосу, в ленте остаётся ответ. `#overlay` остаётся для VS Code, у которого полосы нет.
- [ ] Полоса шириной с поле ввода и прижата к нему. План: шаги, «Начать», «Поправить». Работа: что сейчас, дела, помощники, «Стоп». Вопрос: ответы и своё поле. Правки: файлы, «Применить», «Отклонить», по файлу. Ошибка: причина словами и «Продолжить». «Коммит» — в задаче 23.
- [ ] Приёмка вида. Коммит.

---

## Часть В. Карта и состояние

### Task 12: Ядро: данные карты

**Файлы:** `internal/ckg/ui.go`, новые `internal/ckg/foldergraph.go`, `internal/ckg/filesize.go`; `internal/core/runtime_index.go`; `protocol/wire/index.go`; `docs/PROTOCOL.md`; проверить читателей `meta`: `internal/ckg/ui/index.html`, `70-graph.js`, панель VS Code.

**Даёт:**

```go
type FolderLink struct { Source, Target string; Weight int } // json: source, target, weight
func (o *Orchestrator) FolderLinks(ctx context.Context) ([]FolderLink, error)
type FileSize struct { Lines, Bytes int }
func (o *Orchestrator) FileSizes(ctx context.Context) (map[string]FileSize, error) // кэш по времени и размеру файла
```

`IndexGraphResult` получает `folder_links[]`, `other_files[{path, bytes}]`, `other_truncated`; узел файла — `lines`, `bytes`, `language`. `IndexOutlineParams.Symbol` (fqn) возвращает полный текст одной функции, не больше 256 КБ; у символа есть `complexity`. Новый метод `index.search {query, limit}` → `{symbols[{name, fqn, kind, path, line}]}`: функции и типы по части имени.

- [ ] `TestFolderLinks_SeeAGoImportWithoutCalls`: пакет `a` только импортирует `b` в двух файлах — одна связь `a → b` весом 2; ссылок папки на себя нет.
- [ ] `TestIndexGraph_SizesMatchTheDisk`; `TestIndexGraph_OtherFiles`: `README.md` есть, исключённые папки, `.orchestra` и файлы с ключами — нет; больше 20 000 — обрезано и сказано.
- [ ] `TestIndexOutline_WholeSymbol`: функция в 200 строк целиком; путь вне проекта отклонён.
- [ ] `TestIndexSearch`: точное имя выше начала, начало выше середины; без учёта регистра; `%` и `_` — обычные знаки; не больше 50.
- [ ] `TestGraphData_DuringARefresh`: одновременные обновление и чтение под `-race` не дают неполного ответа (чтение под `readLock`).
- [ ] Ключи `meta` — английские слова вместо русских надписей; клиенты переводят сами.
- [ ] Замерить на этом репозитории и на созданном проекте из 5 000 файлов; числа — в отчёт. Дольше 2 с на повторном вызове — исправить до сдачи. Коммит.

### Task 13: Ядро: оценка, объём, тип архитектуры

**Файлы:** создать `internal/projectcheck/score.go`, `size.go`, `shape.go`, `packages.go` с тестами; изменить `check.go`, `docs/PROTOCOL.md`, `docs/superpowers/specs/2026-12-22-architecture-check-design.md`.

**Даёт:** в `Report`:

```go
Categories []Category // build tests security arch clean fragile deps docs, всегда восемь
Total      *float64   // среднее по категориям с оценкой; nil, если их нет
Checked    int
Size       Size       // files, lines, folders, links, languages[{name, files, lines}]
Shape      *Shape     // kind: library | monolith | modular_monolith | several_programs; layered; programs; modules
type Category struct {
	Name    string
	State   string   // good | hints | problems | unchecked
	Score   *float64 // от 0 до 10, один знак
	Partial bool
	Problems, Hints, New int
	Counts  map[string]int // packages, without_tests, without_docs, heavy, cycles …
}
```

- [ ] `TestScore_Table` — формулы и потолки из раздела «Оценка состояния»: один круг — 8,5; десять кругов — 0; 23 сложные функции без поиска повторов — 7,7 и `Partial`; ни одной — 8,0 и `Partial`; 12 пакетов из 107 без тестов — 8,0 и `Partial`; принятая находка не считается.
- [ ] Категория `clean` собирает находки `logic` и `clones`; прежнее поле `criteria` остаётся как было, старые клиенты его читают.
- [ ] `TestScore_NothingCheckedHasNoTotal`; `TestScore_NoGoMeansTestsUnchecked`; `TestScore_BlindGraphIsNotTen`.
- [ ] `TestReport_OldFileStillReads`: `check.json` прежней версии читается.
- [ ] `TestShape`: библиотека; одна программа; одна программа и от пяти папок со своим кодом; две программы; проект с кругом на десятую часть папок и больше — без `layered`.
- [ ] Модель по-прежнему получает проблемы, а не баллы: текст `project_check` не меняется, тест на это.
- [ ] Обновить три места прежнего проекта. Коммит.

### Task 14: Карта

**Файлы:** создать `71-map-model.js` (раскладка, без DOM), `72-map-view.js` (SVG), `ui/web/scripts/tests/map.test.mjs`; переписать `ui/web/css/map.css`; удалить рисование из `70-graph.js`, загрузку оставить.

**Даёт:** `mapLayout(nodes, folderLinks, { level, at }) → { circles[{id, x, y, r, depth}], links[], files[] }`; `under(layout, x, y) → id`; `mapView.show(layout)`, `.walk(path)`, `.mark(paths, kind)`, `.on("open", fn)`.

- [ ] Тесты: «the same project is laid out the same way twice»; «circles of one parent do not overlap»; «a click in the centre of every circle opens that circle» — для всех папок этого репозитория; «names with Cyrillic, spaces and 200 characters»; «an empty project says so».
- [ ] Уровни «− / +», «Файлы», вход в круг по нажатию, хлебные крошки, `Esc` и «назад» — выше; лучи файлов внутри папки; связи только у выбранного; имя под указателем и у клавиатурного фокуса.
- [ ] Обновление при открытии, после хода и после принятия правок: `index.rebuild`, затем `index.graph`; место и уровень не сбиваются.
- [ ] 5 000 файлов: открытие меньше 1 с после ответа ядра, перемещение не ниже 30 кадров в секунду. Для этого рисуется только видимый уровень. Коммит.

### Task 15: Под картой: «Состояние», «Проблемы», «Внутри»

**Файлы:** переписать `69-graph-check.js`; создать `73-map-under.js`; `map.css`.

- [ ] Тесты: «an unchecked category is grey and says so, never 10»; «the total always stands beside проверено N из 8»; «a partial category says it is partial»; «a problem opens its place on the map and its lines»; «the filter Чистота кода shows findings of logic»; «an accepted problem leaves the count and can be seen»; «code opens for a function of 300 lines whole».
- [ ] «Состояние»: кольцо из восьми частей, тип архитектуры, восемь строк с объяснением оценки словами и числами из `counts`, объём и языки. «Проблемы»: отбор по категории, «Исправить» (готовит сообщение в поле ввода, не отправляет), «Так задумано». «Внутри»: файлы папки, функции файла, код с номерами строк, «Открыть в «Файлах»».
- [ ] Нажатие на категорию отмечает места на карте. Приёмка вида. Коммит.

### Task 16: Ядро: что и где делает агент

**Файлы:** `protocol/wire/events.go`, новый `protocol/wire/attachments_get.go`, `internal/agent/tool_event.go` и места отправки, `internal/tools/web/browser.go`, `internal/core/trajectory_rpc.go`, `docs/PROTOCOL.md`.

**Даёт:** у `tool_call_completed` поля `target {path, start_line, end_line, action: read | edit | create | delete | run | search}`, `exit_code`, `duration_ms`; те же `target` в новом `tool_call_ready`, как только аргументы разобраны; `tool_call_id` у `exec/output_chunk`; `turn_id` в параметрах `session.trajectory`; снимок браузера сохраняется в `.orchestra/attachments`, у события `attachments[{path, mime}]`; метод `attachments.get {path}` → `{mime, data}`, только из этой папки.

- [ ] `TestToolEvent_Targets` — таблица по `read write edit fs.delete fs.rename grep bash`; то же от помощника; путь вне проекта не попадает.
- [ ] `TestToolEvent_FailedCommandHasItsCode`; `TestExecOutput_NamesItsCall` при двух командах сразу; `TestTrajectory_OneTurn`.
- [ ] `TestScreenshot_IsKeptWithTheChat`: файл есть, событие и `session.get` его называют, удаляется вместе с чатом; `attachments.get` отклоняет путь вне папки и файл больше 10 МБ.
- [ ] Старый клиент (протокол 25) работает: новые поля необязательны. Коммит.

### Task 17: Ход на карте

**Файлы:** создать `74-map-turn.js`; изменить `20-adapter-events.js`, `73-map-under.js`, `chat-src/05e-messages.js`, `map.css`.

**Даёт:** `turnTimeline(events) → { duration, agents[], steps[{t, agent, path, action, ok}] }` — чистая функция.

- [ ] Тесты: ход с двумя помощниками; ход без времён; незаконченный ход; событие неизвестного вида пропускается; «the map follows the turn of the chat on screen only».
- [ ] Во время хода карта сама показывает, где агент: читает, правит, запускает; словами внизу. Указатель пользователя важнее: пока человек смотрит другое место, карта не уезжает. Вкладка «Ход»: дорожки агентов, ползунок, воспроизведение. Старый чат без записи так и говорит.
- [ ] Снимок браузера показан в ленте миниатюрой и открывается крупно (`data:`, CSP это разрешает). Тест: «a screenshot of the agent's browser opens in the chat, a missing file says so».
- [ ] Приёмка вида. Коммит.

---

## Часть Г. Управление

### Task 18: Ядро: какая команда опасна

**Файлы:** создать `internal/execpolicy/risk.go` с тестом.

**Даёт:**

```go
type Risk int // RiskNone, RiskChange (удаление, установка, переписывание истории, сеть), RiskSend (отправка наружу)
func RiskOf(command string, args []string, windows bool) (Risk, string)
```

`windows` — как в `lexesAsCmd` (Git Bash — не cmd). Строка — это наибольший риск её команд. Чего не разобрать: `RiskSend`, если есть слово отправки, иначе `RiskChange`. Код в строке (`python -c`, `node -e`) — `RiskChange`. Незнакомая программа или свой скрипт — `RiskNone`: увидеть, что внутри, нельзя, и об этом сказано в `docs/security.md`.

- [ ] `TestRiskOf` — таблица для `sh` и `cmd.exe`.
  - `RiskChange`: `rm -rf x`, `go test ./... && rm x`, `Remove-Item`, `powershell -Command "Remove-Item x"`, `git reset --hard`, `git clean`, `npm install`, `go get`, `curl url`.
  - `RiskSend`: `git push`, `git` + `["push"]`, `git -C d push`, `sh -c "git push"`, `env A=1 git push`, `$(echo git) push`, `gh pr create`, `npm publish`, `docker push`, `scp`, `curl -T f url`, `curl -d @f url`.
  - `RiskNone`: `go test ./...`, `ls`, `git status`, `git commit`.
- [ ] Коммит.

### Task 19: Ядро: три уровня доступа

**Файлы:** `internal/core/session_turn.go`, `agent_launch.go`, `internal/agent/options.go`, `tool_gates.go`, `agent_prompt.go`, `tool_surface.go`, `internal/app`, `internal/permission/permission.go`, `protocol/wire/events.go`, `ui/tui/app_prefs.go`, `docs/PROTOCOL.md`, `docs/security.md`.

**Даёт:** `SessionMessageParams.Access`: `ask | auto | full`, пусто — прежние флаги; `permission.KindRisk = "risk"` — вопрос, на который не отвечают ни авто-режим клиента, ни «всегда».

| | правки | команды | спрашивает |
|---|---|---|---|
| `ask` | ждут решения | в копии проекта | каждую команду и веб |
| `auto` | сразу | сразу | `RiskChange`, `RiskSend`, веб |
| `full` | сразу | сразу | `RiskSend` |

Инструменты `git.push` и `gh.pr.create` — тоже `RiskSend`; в `ask` они, как и сейчас, не предлагаются.

- [ ] `TestAccess_Levels`: каждый уровень для `bash`, `git.push`, `gh.pr.create`, `webfetch`, `write`; веб в `ask` и `auto` предложен модели и спрашивается; «нет» на отправку останавливает только её.
- [ ] `TestAccess_RiskIsNotAnsweredByAuto`: вопрос приходит с `kind: "risk"`; TUI и VS Code показывают его, а не принимают сами.
- [ ] `TestAccess_NeverLoosens`: правило `deny`, чтение чужого текста, `orchestra.gates` и вопрос MCP действуют на всех уровнях; проект без доверия не получает больше прежнего; спросить некого — опасное отклоняется; явный `ask` сильнее `exec.confirm: false` и `web.confirm: false`.
- [ ] `TestAskRule_AsksOnce`: «да» на правило `action: ask` не вызывает второй вопрос и разрешает `webfetch`.
- [ ] `exec.allow` не меняется: клиент, который умеет спрашивать, по-прежнему спрашивает. Коммит.

### Task 20: Ядро: доступ у помощников, проверок и продолжения

**Файлы:** `internal/tasks/tasks.go`, `worker_verify.go`, `acceptance_checks.go`, `internal/skillrun/runner.go`, `internal/core/session_turn.go`, `docs/security.md`.

- [ ] `TestAccess_ChildAsksTheTurnsClient`: помощник на уровне `auto` спрашивает через клиента хода, вопрос называет помощника; `git.push` и `gh.pr.create` ему не предлагаются.
- [ ] `TestAcceptanceCheck_RiskyCommandNeedsAYes`: команда проверки, которую написала модель, проходит `RiskOf` по уровню хода; без согласия — «не выполнена», а не «пройдена».
- [ ] `TestResume_TakesTheStricterLevel`: ход начат в `auto`, продолжен в `ask` — правки ждут, команды спрашиваются; наоборот — тоже `ask`.
- [ ] Проследить `skill.invoke` и `workflow.run`, запущенные из окна: они получают тот же уровень или отклоняют опасное. Тест на оба.
- [ ] Коммит. Затем проверка задач 18–20 по навыку `security-review`; замечания исправляются до задачи 23.

### Task 21: Ядро: модель у каждого чата

**Файлы:** `internal/core/session_turn.go`, `agent_launch.go`, `runtime_providers.go`, `internal/sessionfile/snapshot.go`, `internal/core/session/persist.go`, `protocol/wire/runtime_llm.go`, `events.go`, `internal/app/app.go`, `docs/PROTOCOL.md`.

**Даёт:** параметры `session.message` `provider`, `model`, `reasoning_effort`, хранятся в чате; в списке моделей `name`, `price_in`, `price_out`, `vision`, `tools`, `reasoning`, `local`; событие `provider_switched {from, to, reason}`.

- [ ] `TestTwoChats_TwoModels`: каждый запрос идёт своему клиенту; выбор переживает перезапуск; проект по умолчанию не меняется.
- [ ] `TestChatModel_ProviderGone`: провайдера убрали — понятная ошибка, а не тихая замена.
- [ ] `TestModels_UnknownFieldsAreAbsent`: у местной модели нет цены, а не 0; `TestProviderSwitched_SaidOnce`.
- [ ] Проект без доверия не отправляет ключ пользователя на чужой адрес: прежние тесты доверия и новый для модели чата. Коммит.

### Task 22: Ядро: коммит и расход контекста

**Файлы:** `internal/tools/git/git.go`, `internal/agent/context_emit.go`, `docs/tools-status.md`, `docs/PROTOCOL.md`.

**Даёт:** `GitCommitRequest.Only bool` (`only`) — в коммит идут только `add`, чужое подготовленное остаётся подготовленным; в `context_estimate` части `project_doc`, `memory`, `files`, `commands`, `web`, `messages`, `summary` вместо `rules` и `conversation`. `only` не входит в схему для модели, поэтому `ToolsVersion` прежняя.

- [ ] Долгая проверка в Git (hook) не обрывается через 30 секунд: срок коммита — 5 минут, «Стоп» работает.
- [ ] `TestGitCommit_OnlyThePathsGiven`: подготовлен `a`, коммит `b` с `only` — в коммите только `b`, `a` остался подготовленным; удалённый и переименованный файл; папка без Git и первый коммит в репозитории — понятный ответ.
- [ ] `TestContextParts_SumIsTheSame`: история с чтением, командой и двумя сообщениями; сумма частей равна прежней, расхождение не больше числа частей.
- [ ] VS Code и терминал показывают неизвестные им части без ошибки. Коммит.

### Task 23: Доступ, модель чата и коммит в окне

**Файлы:** `chat-src/01-dom-state.js`, `02-util.js`, `04-diff-tools.js` (`autoApprovesPermission`), `05d-tools.js` (`contextRowsData`), `06-composer.js`, `ui/vscode/src/chat/panel.ts`, `ui/vscode/src/coreSession.ts`, `10-adapter-session.js`, `30-adapter-asks.js`, `61-model-menu.js`, `63-stages.js`.

- [ ] Тесты: «three levels send access, an older core gets the old flags and no middle level»; «the level of one chat does not change another»; «full access says what it still asks about»; «push is always asked»; «VS Code sends the level too, and has no middle level with an older core»; «a question of kind risk waits for the person at every level»; «commit takes the files of this chat only»; «commit is offered after the edits are applied, with a message to edit»; «a failed hook shows its text and keeps the message».
- [ ] Подписи: «Спрашивать» — перед каждой командой, правки ждут вас; «Почти всё сам» — спросит об удалении, установке, сети и отправке; «Полный доступ» — спросит только перед отправкой наружу и после чтения чужого текста.
- [ ] Прежний «Авто» означал «всё без вопросов». Сохранённое значение `auto` становится средним уровнем, то есть строже; об этом один раз говорит подсказка.
- [ ] Меню контекста: названия и цвета новых частей на двух языках, лишней строки «Разговор» нет, неизвестная часть показана как «Прочее».
- [ ] Модель меняется у чата, рядом усилие (`reasoning_effort`), если модель его понимает; «Сделать моделью проекта» — отдельная строка. Автоматическая смена провайдера видна в ленте.
- [ ] Приёмка вида. Коммит.

### Task 24: Вкладки «Изменения» и «Файлы»

**Файлы:** `79-git.js`, `80-workspace-files.js`, `chat-src/04-diff-tools.js`, `ui/web/css/panel.css`.

- [ ] Тесты: «changes show waiting edits and Git apart» (разделы «Ждут решения» и «Уже на диске»); «a waiting edit is seen in Files with a mark»; «the tree opens to the file and keeps what was open»; «a binary and a very long file say so».
- [ ] Файлы деревом, разница по словам. Приёмка вида. Коммит.

### Task 25: Вкладки «Терминал» и «Браузер»

**Файлы:** `78-workspace.js`, `65-browser-panel.js`, `ui/web/css/panel.css`.

- [ ] Тесты: «the terminal lives while its tab is hidden»; «the browser's own menus stay above the page»; «every button of the old browser bar is there».
- [ ] Терминал берёт шрифт и цвета темы: сейчас шрифт неверный из-за запрета встроенных стилей, поэтому правила идут файлом. Приёмка вида. Коммит.

---

## Часть Д. Завершение

### Task 26: Поиск, уведомления, сочетания

**Использует:** `session.search`, `index.search`, `prefs`.

**Файлы:** создать `81-search.js`, `82-notify.js`, `83-keys.js`, `ui/web/css/search.css`.

- [ ] Тесты: «one search over chats, files, functions and actions, each group capped»; «a slow group does not hold the others»; «no notification for the chat on screen»; «a clash of shortcuts is named, not saved»; «shortcuts do not fire while typing, except those with Ctrl».
- [ ] `Ctrl+K` — поиск по всему, `Ctrl+P` — файлы. Уведомление, когда нужен ответ или ход закончен, а окно свёрнуто. Приёмка вида. Коммит.

### Task 27: Окно настроек: оболочка и нынешние страницы

**Файлы:** создать `ui/web/src/settings/page.html`, `shell.js`, `pages-*.js`; изменить `bundle-settings-web.mjs`, `50-settings.js`, `settings-theme.css`. Файлы настроек VS Code не менять.

- [ ] Тесты: «every setting of the old page is on the new one» (список ключей прежней страницы сверяется с новой); «search finds a setting by its hint»; «a failed save says so and puts the value back»; «a page without a method in this core is not shown».
- [ ] Шесть нынешних страниц в новых разделах: Модели (провайдеры, роли, ответы), Агент (свои агенты, инструкции), Интеграции (MCP, навыки), Проект (индекс, доверие), Приложение (оформление). У каждой строки видно, к чему она относится: приложение или проект.
- [ ] Приёмка вида. Коммит.

### Task 28: Окно настроек: новые страницы

**Файлы:** `ui/web/src/settings/pages-*.js`, `settings-theme.css`.

- [ ] Тесты: «the default level applies to new chats only»; «a clash of shortcuts is named where it is set»; «an archived chat comes back to its project».
- [ ] Страницы: Общие (язык, что открыть при запуске, клавиша отправки), Уведомления, Сочетания, Доступ по умолчанию, Архив чатов. Приёмка вида. Коммит.

### Task 29: Завершение

- [ ] Удалить мёртвый код и стили: ни одного класса и `id` без употребления среди новых приставок; остаток `rail.css`; скрытые вкладки и переключатель — вместе с кодом, который их ищет, если он не нужен VS Code.
- [ ] Пройти таблицу «Что есть сегодня и куда переезжает» по строкам в работающем окне; каждую строку подтвердить снимком или шагами.
- [ ] Собрать окно Windows (`build-sidecar.mjs`, сборка Tauri), запустить с отдельным профилем и временным проектом: от чата до коммита, перезапуск, три ширины.
- [ ] Все проверки CI, `gofmt`, `golangci-lint`, `govulncheck`, `go test ./tests/importrules/...`.
- [ ] Обновить `docs/ui-design-system.md`, `ui/web/README.md`, `docs/clients-coverage.md`, `docs/CHANGELOG.md`, `CLAUDE.md` (новые пакеты).
- [ ] Проверка всей ветки отдельным субагентом; замечания исправить; показать владельцу.
