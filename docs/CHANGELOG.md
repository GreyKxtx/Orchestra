# Changelog

All notable changes to Orchestra are documented here.

Format follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

---

## [Unreleased] — vNext

### Fixed — a closed project keeps no programs (2026-12)

- **Nothing a language server, an MCP server or the browser server started outlives it**, whether it was closed, crashed or did not start (what a crashed browser server leaves ends when the project is closed). On Windows such a program kept the project's folder from being deleted or renamed. A helper an MCP server means to leave running ends with it too.
- **Closing them always ends**, also when a server reads nothing or a program it started holds its output. Language servers are closed side by side.
- **gopls is started without `-remote=auto`**: the shared daemon it starts would end with it, under other editors. The address of a daemon that runs already is kept.

### Changed — text from outside in a turn (2026-12)

- **One set of rules for text from outside.** Web pages, MCP results and errors, and notes and results of agents that read them go through `internal/defuse` before the model sees them. The mark around them stays whole when a long result is shortened. Files of the project reach the model as they are.
- **MCP tools need plain names**: letters, digits and `_ - . / :`, up to 128. A tool with another name is left out, and stderr says so.

### Added — access, a chat's model and the commit in the window (2026-12)

- **Three levels of access under the message field, each chat with its own**: Ask, Almost everything itself, Full access. The former Auto did everything without a question; where it was saved it is now the middle level, which is stricter, and the window says so once. With an older core there is no middle level.
- **The model you pick is the chat's**, from its next message on, with its own reasoning. Until a chat's own model has been read the button names none. "Make this the project's model" is a line of its own. The switch that was called Effort is now Thoroughness.
- **A provider that was refused says what can be done**: trust the project and send, choose a model, or take the message back. Nothing has to be typed again. A switch to another provider is a line in the chat.
- **After its edits are on the disk, a chat offers to commit them**: its own files only, under a message you can edit. The text of a hook that refused is shown, and the message stays. A push is asked about every time, by branch and server: the branch is the one Git says the commit was made on, and it is offered only while the repository stands on it. A new branch goes to the only server there is; where there are several you choose, and without one the window says so.
- **The context menu counts parts it does not know as Other**, in your language.
- **The VS Code panel has the levels, the chat's model and the offers to trust.** A new chat there starts at the level of the setting `orchestra.newChatAccess` (Ask unless you change it; always Ask in a project you have not trusted), not at the one chosen in another chat. The commit stage is in the window only.
- **Where the project is not trusted, the names of what is held back stand beside the offer to trust it**, in the window and in VS Code. Trusted in one place, it is not asked about again in the others. The trust is for the settings that were named: when others are held back by then, the new list is shown and asked about, and when it cannot be read nothing is trusted. The offer in the chat and `/trust` open the same list.
- **The context gauge goes by the window of the model that answers**, also when that is the fallback. Where the core cannot name it, no percentage is shown.

### Changed — secrets in logs (2026-12)

- **Logs and telemetry recognise more kinds of secrets**: private keys, JSON web tokens, passwords in addresses, Basic headers, and the key forms of the known providers of models, clouds, code hosting, payments and messages.
- **What is written stays readable.** A line of JSON is still JSON after it, and commit hashes and request ids stay.

### Fixed — hooks after an edit (2026-12)

- **A formatter in `post_tool` works in a turn that applies its edits.** The hook of `write`, `edit` and `ast_rename` runs once the edit is on disk, not before, and the model goes on from what the hook left. A formatter used to change the old text, after which the edit could not be written and stayed waiting.
- **It runs over the work of subagents, skills and workflows too**, once per file, when that work is written to disk. See [hooks.md](hooks.md#when-a-post_tool-hook-runs).

### Changed — a chat with a small window (2026-12)

- **A model with up to 32,768 tokens of context starts with more of them free.** The tools a chat seldom needs (git, GitHub, language server, semantic search, web, browser, background tasks) are named in the prompt, and the model asks for one with `tool_load` when it wants it. The project's memory takes half of `memory.inject_kb` there and says when something was left out. With a larger window, or one that is not known, everything is sent as before.
- **Shorter descriptions of `task`, `task_spawn`, `todowrite`, `memory_write` and `explore`** for every model.
- **A chat's history no longer breaks a strict provider** when it names a tool the present mode or model does not have.

### Added — access levels (2026-12)

- **A turn can be given an access level**: `session.message` takes `access`. `ask` keeps edits waiting and asks about every command; `auto` acts at once and asks about risky commands and the web; `full` asks only before something leaves the machine. No level lifts a deny rule or the question after untrusted text.
- **`orchestra apply --resume` takes `--apply` and the patch path from the command.** Give `--apply` again for a run that had it; without it the edits stay a preview. The same holds for `resume` in `agent.run` and `session.message`.
- **Your time is not the subagent's.** While its question waits for your answer, a subagent's time limit stands still.
- **A question nobody waits for is taken back.** The core sends `$/cancelRequest` with the id of its request when the turn or the subagent that asked has ended.
- **An `ask` rule asks once.** After your yes to it, the same call is not asked about again as a command or a web request.

### Added — the names of the remotes (2026-12)

- **`git.status` answers `remotes`**, the names of the repository's remotes, sorted, so that a client can offer the first push of a new branch. No address is in the answer: one may hold a password.

### Added — a model for every chat (2026-12)

- **A chat can have its own provider, model and reasoning effort.** `session.message` takes `provider`, `model` and `reasoning_effort`, and the chat keeps them, also after a restart. The config is not changed, and a chat that has chosen nothing follows the project's model.
- **Two chats work at once on two models.** The context window, the compaction and the subagents of each go by its own.
- **A provider that is gone is named.** The message is refused with the reason; no other provider is asked instead.
- **The list of models says what is known of each**: a name, the price, images, tools, reasoning, and whether it runs locally. What is not known is left out.
- **A switch to the fallback provider is said in the chat's events** (`provider_switched`), once in every chat it concerns. Choosing the provider again asks it again, and says it again if it is still down. From the switch on, the chat is measured and compacted by the window of the model that answers, and the notice stays in the chat after a reload.
- **The window a server reported for the project's model is not lent to another provider.** Only a `num_ctx` you wrote under `llm:` is.
- **A project's file cannot quietly move a provider you chose for a chat.** If it gives the name another address than your own settings do, the message is refused until you trust the project or choose another provider. Run `orchestra trust` once in a project whose providers you wrote into its file by hand, or trusted before this version. If the project moves the provider after you chose it, choose it again to accept the new address.
- **"Trusted" means that nothing is held back.** `workspace.trust_status` and `orchestra trust --status` now also name an address the project gives a provider, and a helper that only the project names. A project that worked without the question may ask once.
- **Nor can it send such a chat to others.** A fallback, a fast model, or the model of an agent, a skill or a tier that only an untrusted project names or addresses does not get the chat's text. The chat's own model does the work, and the chat is told once; with the provider down, the message is refused instead of going to the fallback. The same goes for the project's embedding service (`embed`): until you trust the project, `semantic_search` and `memory_search` in such a chat go by words and say so. A project trusted before this version needs `orchestra trust` once more for that.
- **The effort `xhigh` works with Claude models up to 4.6**, and the thinking budget stays within what the model can put out.

### Added — the state of a project (2026-12)

- **"Project state" on the graph** says what is wrong with the project, by criterion, and shows a finding on the picture. Explain and Fix put it into the message box; "Meant to be so" takes it off the list, with your reason. `orchestra check` prints the same in the terminal.
- **It is worked out by algorithms.** Circles of dependencies with the import cheapest to break, modules everything goes through, functions too heavy to change, dependencies against `architecture.layers`. No model is asked and nothing of the project is run.
- **You can say which folders stay apart.** `architecture.deny` in `.orchestra.yml` lists pairs `{from, to, why}`: code in `from` must not import code in `to`. Your own list, the project's and `.orchestra.local.yml` hold together. A boundary changed in the settings holds from the next check. What crossed it before is known, what comes after is new. The structure is called good only when both folders of every boundary have code and all of it was read; else the check names the boundary and what it did not see: a folder that is not there or differs in letter case, ignored code, `build`, `dist`, `vendor` and the like, a file over 512 KiB, a language whose imports are not read, an import that leads nobody knows where (with file and line). Tests make no side count as code. What a build wrote (`dist`, `build` and the like) is only a note when git ignores it and tracks nothing of it; a crossing whose file went away beside such a folder stays known until you say with `--accept` that it was deleted, or check once without the folder.
- **A new import across a boundary is not written.** The model's edits, renames, final patches and what its commands change in a preview are checked before they are taken, and the refusal tells it the file, the line and your reason. An import the project already has may stay and be edited, also after the model moves the file. A changed `tsconfig.json`, `package.json` or `go.mod` is not refused; the model is told that older imports were not checked again. New code under a boundary is also refused in folders the checks do not read (`node_modules`, `dist`, ignored ones) and in files over 512 KiB. What cannot be told, as while the graph is being built, goes through and is said. Your own accepting of edits is not held up, and commands that run right in the project are not checked this way.
- **With `project_root` in a folder, the state is kept in that folder's `.orchestra`.** What was accepted before has to be accepted again; `arch_baseline.json` and `check.json` in the workspace's own `.orchestra` can be deleted.
- **What is new stands apart.** The first check is what later ones are compared with.
- **What was not looked at is not called good.** Build, tests, duplicates, security and fragile places say "not checked" for now.
- **The model sees the same list** through the `project_check` tool.
- **The code graph follows imports in TypeScript, JavaScript and Python**, not in Go alone.
- **More ways to import are seen in TypeScript and JavaScript**: ``import(`./x`)``, a comment inside `import(…)` or `require(…)`, `import x = require("./x")`, `createRequire`, a worker's `new URL("./x.js", import.meta.url)`, `export … from "./x" with {…}`, and `.mjs`, `.cjs`, `.mts` and `.cts` files. `require(name)` and the like, whose target only running the code tells, are named beside the state of the architecture. The graph reads every file once more.
- **A file that was broken before your edit can be edited.** Only a syntax error that the edit brings refuses it, and `export import x = require(…)` and import attributes are no errors. `.mjs`, `.cjs`, `.mts` and `.cts` files are checked for errors like the others, and get the same language server.

### Fixed — workspace trust, API keys and what a command may do (2026-12)

- **A cloned repository cannot trust itself.** `orchestra init` vouches only for the config it writes, not for an `.mcp.json` or `.orchestra.local.yml` that was already there; saving a setting vouches for that change alone, not for what a pull or an agent put on disk meanwhile; a YAML key that is not text is an error instead of a way past the check.
- **Your API key goes only where you configured it.** A project that names its own endpoint no longer receives the key from `~/.orchestra/config.yml` before you trust it, through `llm`, `embed` or any provider. The same holds for embeddings, `llm.router`, the model list and the credits of a provider: an entry of yours without an address goes to the provider's default one until you trust the project. The terminal takes a key only together with the address it is stored for, at its start and in its dialogs; a dialog says that a key is saved and does not hold it, and asks for the key again when you change the address. The settings panel in VS Code sends a key or an address only when you typed one, and a late answer does not undo what you are typing.
- **A stored key stays with the address it was stored for**, in the web app, VS Code and the terminal alike, in trusted projects too. Give a provider a new address, and you are asked to type the key for it; until you do, the old address and its key stay in use and in the file. A sign-in, or a text in `extra_body` that may be a secret, is changed in the file it is written in. This is looked at after every change of a setting, not only at the start.
- **Switching providers keeps every key.** Choosing Anthropic in a project on OpenAI wrote the Anthropic key over the OpenAI one and could send it to OpenAI. Each provider now has its own variable, and one your shell already sets is not fought over.
- **Saving a setting writes that setting.** The rest of `.orchestra.yml` stays byte for byte, with what you edited by hand while Orchestra was running, and nothing from `.orchestra.local.yml` or your own config is copied into it. `orchestra model` does the same. A file that does not parse is left alone, and you are told why.
- **A provider goes to its own address.** Choosing a provider that has no address no longer sends its key to the one you were using: it goes to its default address, or you are told that the address is missing. A project you have not trusted no longer gets the `extra_body` of your own config for a server it names itself, and may ask for trust where a text in it would go there.
- **A provider is its name.** Its address, key, sign-in and `extra_body` go with it and with nothing else. Switching away and back, in one session or after a restart, gives the same as before, also when two providers share one address; each of the two has its own key now, and choosing one without a key does not give it the other's. (An agent or a role that names a provider without a key still uses the one of `llm` at the same address.)
  - **Changed for existing projects:** where the project's `llm.provider` is not the one your own config names and the project gives no `llm.api_base`, requests go to the project's provider: the address in its `providers` entry, or its default. They used to go to the address in your config, with the key typed for the other. Without either address the config does not load, and the message names the provider. Where both name the same provider nothing changes. The `extra_body` of the `llm` in your config belongs to the provider named there and no longer follows a switch; an `llm` with `extra_body` alone, no provider, address or key, still gives it to every one, unless there may be a secret in it (see `docs/security.md`).
  - **An `llm` with an address or a key and no `provider:` is an endpoint of its own.** A provider named in a layer above it (your config, then the project's, then `.orchestra.local.yml`) gets nothing of it and goes to its own address. If that provider needs a key and has none, nothing is sent and the message names the file to add `provider:` to; a key typed for the provider settles it. The other way round nothing changed: an unnamed `llm` above a named one still refines that provider, and a project's address for your provider is still asked about.
  - Choosing another provider is refused while the project's `llm` has an address or a key and no `provider:`: there would be no name to keep them under. `orchestra init` writes the name now.
  - **A login (`orchestra auth login`) is for the provider it was made for**, also where two providers use one OAuth client. The logins stored until now do not say whose they are: log in once more, the message names the command.
  - Choosing a provider no longer changes the `model` of its entry under `providers`, and a switch and back keeps the `provider` and the address the project's own file states. A choice that cannot be saved is not in effect either.
  - An address typed over the one `.orchestra.local.yml` has for the provider is saved, with the key typed for it in `.orchestra.env`. Leaving that provider is then refused with the name of the line, since the two could not be kept.
  - A save that is refused leaves everything as it was: the files, the settings in effect and the connection to the model.
  - An entry under another name for the same provider (`provider:` in it) is shown as the one in use, and you can go back from it to the provider itself. It can also be chosen when its key is a `${NAME}` and your own `llm` has the provider's key, before the project is trusted too.
    While it is in use, its key is not lent to the provider's own entry at another address.
  - Where the project gives a provider an address of its own, a key typed for another provider stays with that one after you switch back, before and after the trust question. If the provider had no key at that address, a switch away and back leaves it without one.
  - A provider, an address or a key written as a number, `true` or a date is read as text everywhere, by the trust question too.
  - Saving with a long list of providers takes less than half the time.
  - An `extra_body` that nobody gets, because a text in it may be a secret and the `llm` it is in names no provider, is said at the start with the file and the setting. A time like `24h` or `1h30m` is no secret.
  - The question whether to trust a project does not ask about a key that would not be sent. **For projects trusted before:** where the project uses another provider than your own config, the question may come once more.
  - `key: null` in `extra_body` is sent as `null`. Taking out a key that another file sets is refused with the name of that file.
  - The trust question names `extra_body` when it is about a text in there, and a plain word such as `reasoning_effort: high` no longer causes one.
- **No MCP server starts in a project you have not trusted**, whichever way it is asked for: added, turned on or tried. The answer says how to trust the project. A server can be saved turned off meanwhile.
- **Sign in to an MCP server from the window.** The plugins page has a Sign in button where a server waits for one: it opens the page in your browser, says how it went, and starts the server. `orchestra mcp login` does the same in a terminal. A sign-in can be turned off in the server's form.
  - A stored sign-in belongs to the address it was made for and is sent to no other. **One stored earlier has no address: sign in once more.**
- **Search the public MCP registry** from the plugins page. The registry is sent the text you typed, when you press Search, and nothing else. A server found there is added like one from the list: you see the whole command or the address first. What cannot be added from there says why. Only a command with one exact version and plain characters can be, and you name the variable a key is in yourself.
- **On Windows the arguments of an MCP server run through `npx` reach it as they are typed**, or the server does not start and the page says which cannot. A closing remote server is given two seconds to say goodbye.
- **A server that is down is shown as down**, also when a check of it answered first.
- **The shell switch is yours, not the project's.** The TUI keeps it in your own directory; `ui.allow_exec: true` in a repository needs trust. A project can no longer lift your `exec.deny` or your permission rules.
- **After reading a web page or an issue, the agent asks a person.** Commands, pushes and pull requests then carry `kind: "taint"`, which auto mode does not answer, and the question shows the whole command.
- **Nothing the model writes runs by itself.** File tools and final patches stay out of `.git`; looking at a repository's status or diff starts no program its config names, its filters included (your own, such as Git LFS, still run; changes inside a submodule are not looked for); `tsc` after a worker needs consent to run commands.
- **The git and GitHub tools and gopls need git 2.31 or newer**, and say so when it is older. `orchestra apply --git-strict` refuses to start when git gives no answer about the repository.
- **`project_root` and `apply.patch_dir` stay in the project.** A root outside the config's folder needs trust. Patches are exported inside the project unless you name another place, and pruning deletes only its own exports.
- **The command allowlist reads a line as its shell does**, on cmd.exe too; what it cannot follow, such as `$'…'`, it refuses.
- **A preview in a chat does not work on your repository.** Until you let a turn apply its changes, its git and GitHub tools only read, whether or not commands run in a copy of the project. Git started in that copy no longer finds a repository of the project, in linked worktrees, submodules and dependency folders too. The copy is no sandbox (`docs/security.md`).
- **Commands run without your tokens.** `GITHUB_TOKEN`, `GH_TOKEN`, `NPM_TOKEN` and other `…_TOKEN` variables are removed like API keys; name the ones you need in `exec.env_passthrough`. The git and GitHub tools keep them.
- **`.orchestra.env` stays unread** under any spelling, through a link, and by `grep`.
- **A permission rule holds however the model spells it:** a command with its arguments apart, `./config/x`, another case on Windows and macOS, a link or a short name (`PRIVAT~1`), or a patch in the final answer.
- **The run's own records stay the run's.** `.orchestra/decisions.md.` with a dot at the end, `.orchestra/state.md::$DATA`, a short name or a link let a model write the file where your answers are kept, and so approve its own requests. The product and documentation roles can no longer leave their folders with `docs/../main.go`.
- **Windows junctions out of the workspace** are refused again.
- **`qwen2.5-coder-7b` on your own server** is no longer cleared on every load.
- **Error texts in `llm_log.jsonl` and in OpenTelemetry traces** are stripped of keys.
- **Saving an MCP server keeps its allowed tools.** While the settings did not know the server's tools — it was off, in error or still being asked — Save allowed all of them. The list now stays unless you move a switch, and patterns such as `read_*` show as the tools they allow. Switching every tool off is refused: turn the server off instead.
- **A department lead's final patch asks what its `write` asks.** Accepted risks in a playbook and a local overlay need your word in `decisions.md`; returned as `final.patches`, they went past that.
- **On Windows `a.txt.` and `a.txt` are one staged file.** Under two names it was two edits, and one of them was lost.
- **A setting changed while you edit `.orchestra.yml` by hand no longer replaces the file.** When the file does not parse at that moment, the save is refused and says which file and which line, and an API key typed with it is not stored; it used to write the whole configuration over yours.

### Changed — the core keeps the chat (2026-12)

- **An answer is kept by the core as it is written.** Until now the window that showed a turn saved its answer. Close it or lose the connection, and the chat had the question alone. Now the whole answer is there, whoever was watching; if the core itself is killed, all but its last seconds.
- **A chat opened again looks as it did.** Thoughts, text, tool calls and notes stand in the order they came, with why the turn stopped and the edits that still wait, in the browser, VS Code and the terminal.
- **A question is asked in its own chat.** With several chats running, the web and VS Code show the prompt in the chat whose turn asks and mark the one that waits.
- **A stopped chat does not wait for another chat's question.** While one chat's question was open, a second chat that also wanted to ask something could not be stopped until the first was answered.
- **Auto accepts what the turn changed, nothing older.** Edits left from before stay in the review bar until you decide.
- **A subagent that ran out of steps is shown as unfinished**, with why it stopped and what it had done. It was drawn as done, and so was a call that never ran or was cancelled.
- **The Trajectory view says when part of the log could not be read.**
- **The last words before Stop are in the chat, and text stays before the call that followed it.** Text on its way to the chat at that moment could be left out or land after the call.
- **An answer that breaks off and starts again is shown once.** The piece that had arrived stayed above the whole one, in the saved chat too.
- **Long turns stay quick.** Each piece of a call's arguments made the core build the whole answer again, which after a few hundred calls slowed every word.
- **TUI: rewind and branch go to the message you picked**, also in a chat with notes or a diff in it.
- **TUI: a message sent right after Esc is not lost**, and a subagent's words no longer slip into the answer.
- **Protocol 27** (minimum 25): `turn_started`, `turn_id` on chat rows, `running_turn_id`, `turn_paths`, `session_id` in questions; `session.ui_sync` is a merge that cannot change the conversation. Older clients keep working.

### Fixed — the chat in the browser, VS Code and the desktop app (2026-12)

- **An answer with an empty heading no longer freezes the window.** `### ` at the end of a streamed line sent the markdown parser into an endless loop, and reopening the chat froze it again.
- **Answers show tables, small headings, quotes and lists inside lists.** Numbered steps keep their numbers around what is written under them. Everything stays escaped.
- **A turn stays in its own chat.** Its words, tools, spend, answer and end were drawn in whichever chat was open. Coming back to a chat whose turn still runs shows the turn so far. Web and VS Code.
- **The review bar stays with the chat its edits came from**, and Accept and Discard act on that chat alone.
- **A message sent while disconnected goes back into the composer** with its files, and the page reconnects at once.
- **A rewound chat is drawn whole**, with its tool blocks, files and buttons; a message just sent gets Rewind and Branch when its turn ends.
- **A command's output is live again on the web**, and a subagent's no longer lands in the main turn's block in VS Code.
- **After untrusted text the prompt says why it is asked**, Auto never answers it, and a yes counts for that one call.
- **Two questions asked at once are answered one after the other.** On the web the first used to wait for ever.
- **A change's card shows its own file.** Cards were matched to diffs by file name: of two `same.txt` in two folders, both showed the first one's text. The line break that ends a file is no longer counted as a line.
- **A refused or failed edit is a step with its reason**, not one more card that reads as a change to the file.
- **Every refused call ends in the chat.** A call a permission rule refused inside a batch, and a read repeated too many times, never reported their end: their rows spun until the step was over.
- **One can read back while an answer comes in.** Every word put the chat at its end. It follows again once you are back there, and a question or the list of edits opening under the chat no longer covers its last lines.
- **A stopped turn is not a failed one.** The header said "turn failed" after Stop, and the web page showed `SSE read error: context canceled`.
- **Web: a new chat gets its name in the list with its first message**, not when the page is opened again.
- **Settings: the roles in Orchestra routing are told apart.** Three rows were cut to the same "Worker · …".
- **VS Code: the Subagents tab has its names and its tree**, the browser switches work, and the context gauge moves before the answer.
- **The page and the VS Code panel speak the reader's language** in notes, errors and lists; the conversation is announced to screen readers.
- **Desktop: no black console window beside the app.** A core that stops by itself is reported with its last words and an offer to start again; a core of another version gets a warning.
- **Settings in the browser and the desktop app can add an MCP server and save an agent.** Both always failed: the panel and the page behind it named the fields differently. VS Code and the page now run one code for the settings, the saved chat and the running turn (`ui/vscode/src/shared/`).
- **Saving in the settings keeps what the form does not show.** An agent's model, base role and limits, an MCP server's address, headers and sampling were erased by Save; a server with a `url` could not be saved at all, and a path with a space in the command was split.
- **"Max tokens" can be emptied.** The old number stayed without a word.
- **The settings open at once in VS Code** and do not wait for every provider's server; a late answer no longer overwrites an address or a key being typed.
- **Two edits of one file each show their own change** in a reopened chat on the web; both showed the first. The card of a file written empty no longer says "Loading".
- **A page closed or reloaded while the agent works can be opened again.** What the turn still had to say to the closed page waited for ever, the project stayed taken, and the page said "Reconnecting" until Orchestra was restarted.
- **A stray key no longer accepts or discards edits.** While edits waited for review, `Enter`, `A` and `X` worked on the whole page: a letter typed into the search of chats threw an edit away, and `Enter` on "Discard" accepted everything. They now work only while the review list is open, and never in a text field.
- **The context gauge in VS Code measures against `num_ctx`** when it is smaller than what the model could take.
- **VS Code: the end of a turn, Stop, Rewind and Branch act on the chat they belong to**, also when you open another chat at that moment. After the core stops by itself, the next message goes to the chat on screen.
- **"Show older messages" during a turn leaves the answer alone.** The words that followed were written into an old message.
- **Web: a permission prompt no longer shows the options of the question before it.**
- **A subagent's checklist no longer replaces the turn's own.**
- **Settings: a model picked while the list is still loading stays picked**, and "Loading models…" ends when a provider does not answer.
- **"Test" works for MCP servers with a `url`.** It said "command is empty" whatever was wrong with the server.
- **TUI: a message sent while the core starts again is not lost.** After a change of provider, model or MCP server it was answered "echo: …" and gone. It now waits and is sent; if the core does not start, it returns to the input. A message sent during a rewind waits too.
- **TUI: edits left by a stopped turn no longer show up in the chat opened after it**, and a rewind goes to the right message when a turn was stopped at its very start.

### Fixed — edits and the code graph (2026-12)

- **An edit whose search is slightly off lands where it should or not at all.** With an indent the file does not have, the replacement was glued to the end of the line above; `x = 1 ` was replaced inside `x = 10`; a blank line that held spaces gave its spaces to the replacement as an indent, in a CRLF file also when the search was right.
- **A unified diff can remove an SQL comment and change the last line break.** A removed `-- note` was taken for the header of another file and the diff refused; a line break added to or taken from the end of a file was dropped without a word.
- **A unified diff leaves the other lines alone in a file with mixed line endings.** One Windows line break in a file turned every line of it into a Windows one, and the whole file showed as changed.
- **A block that fits in two overlapping places is ambiguous.** The first was edited without a word.
- **`orchestra mcp list-tools` lists remote servers.** One with a `url` was called misconfigured; one that did not start is now shown as such, there and in the TUI, whose test said "MCP OK".
- **An edit with a typo in its search no longer glues the next line on.** When only the fuzzy passes found the block, the line break after it was replaced too, and `}` and the next statement ended up on one line. A match now ends where the search ends, as an exact one does.
- **The code graph leaves out build output.** `.next`, `target`, `.venv` and the like are skipped (`!target/` in an ignore file takes one back), every `.gitignore` in the project is followed by git's own rules, and files over 512 KB are left out. `/orchestra` in a `.gitignore` no longer hides `cmd/orchestra`. What becomes ignored leaves the graph, and the database shrinks.
- **Go modules below the project's root are linked.** Each file is named by the nearest `go.mod`, so calls between packages, and between the modules of one repository, are in the graph.
- **A call is linked only to code it can reach.** A JavaScript call to `render` could be linked to a Go function of that name. Calls now stay within related languages and prefer the same file, the package and the imports; an ambiguous name is left unlinked.
- **More of each language is in the graph.** Classes in plain JavaScript, Elixir modules and functions, Swift calls, Rust method calls and Kotlin packages were missing, and calls were credited to the class instead of the method. Existing graphs are read again once.
- **A damaged `ckg.db` no longer stops Orchestra.** The file is set aside as `ckg.db.bad` and the graph is built again; if that fails, Orchestra works without it and says so. A database made by a newer version is left where it is: the older one keeps its own graph beside it, `ckg.v6.db`, and says so.
- **A function declared once per system is known in each of its files.** Of `open_windows.go` and `open_linux.go` the code graph kept the one it read last. Now each has its own calls, `explore` shows all the bodies, and a call leads to every one of them. The graph is built again once; the traces you recorded stay. An older Orchestra that is running at that moment cannot refresh its graph until it is started again.
- **A Go call on a field or a result is not taken for your own function of that name.** `c.in.Close()` was put down as a call of the package's own `Close`.
- **The graph no longer goes stale quietly.** A file saved while it was being read is read again, a file locked for a moment keeps its symbols, and saving one file of a Go package keeps what the other files import.
- **The file watcher closes cleanly on Windows** while folders are being created, and one folder it cannot follow no longer costs it the folders next to it.
- **A project folder with `#` in its name** keeps its code graph inside the project.
- **`ast_rename` works on what the turn has already changed.** It read the disk past the turn's own edits: a second rename in one file failed as stale for good, a name the turn had just introduced had "0 occurrences", and a file it had just created was "not found".
- **Windows: a folder of an open project can be renamed.** The watcher held every directory open, and Windows refuses to rename a folder that has an open one below it. One watch on the project's root now sees the whole tree.
- **`ckg-ui`, `ckg embed` and the `runtime` commands** set a damaged graph aside and build it again too.
- **`explore` no longer hangs beside another agent.** With edits waiting, it and an update of the graph could each wait for what the other held; from then on every look at the graph waited too, until a restart.
- **A renamed folder keeps its place in the graph on Linux.** Changes in it were noted under the folder's old name.

### Fixed — edits that wait for you, and chats that do not get in each other's way (2026-12)

- **Edits you have not accepted survive the next message.** Sending another message dropped them. They now wait until you accept or discard them, across messages, failed turns, rewind and a restart, and the model works on top of them.
- **Resuming a turn that an earlier version left unfinished keeps its edits.** They were in the checkpoint alone and were dropped. What you discarded after the crash stays discarded.
- **Accepting or discarding one file touches that file only.** Files with the same name in other folders were accepted or discarded with it.
- **Accepting never overwrites a newer version of a file.** After a restart, an edit was written over changes made by hand since. It is now refused, the file is named, and nothing is written.
- **Accepting while the agent works is safe.** A newer version the agent has made meanwhile keeps waiting.
- **Changing the model or a setting no longer waits for other chats.** It takes effect from the next message; a running turn keeps the model it started with. MCP servers cannot be changed during a turn, and the call says so at once.
- **Compacting a chat keeps other messages out until it is done, and can be cancelled.** If the result cannot be saved, the history stays as it was and you are told.
- **A deleted chat stays deleted.** A turn still running could write it back.
- **Opening an old chat no longer deletes it.** With `retention.session_max_age_days` set, or more chats than `retention.sessions` keeps, opening one past the limit right after a start removed it.
- **Two windows with the same chat no longer lose each other's answers.** With a chat open in the terminal and in VS Code, a note, a rewind or an accepted edit in the window that was behind wrote its old copy over an answer just made in the other. It now takes up the newer chat first. While the other window's turn runs, rewinding, accepting and discarding in this chat are refused with the reason.
- **Model calls stay in the telemetry trace after the model is changed.**
- **The event log says how many of its lines could not be read**, and starting a turn no longer reads the whole log.
- **Saving or accepting a file while the model finishes no longer fails the turn.** The edit waits as before, and accepting it says that the file changed.

### Fixed — agents, subagents and providers (2026-12)

- **A local model behind an OpenAI-compatible address gets the patience of a local model.** Without a provider of its own it went by "openai" and by the limits of a frontier model: the second malformed answer ended the turn, not the sixth.
- **A subagent that ran out of steps is not "done".** One stopped by its step limit or the circuit breaker ends as `incomplete`: its edits are kept, the agent that started it is told what is unfinished, and tasks that depend on it do not start. A skill, a workflow stage or a pipeline stage stopped that way is an error with what it had so far.
- **A stopped turn names the subagents it cancelled.**
- **An error or Stop after a mode switch keeps the turn.** The conversation after the switch was lost. The new mode also gets its planner, its plan file and its agency, and a resumed turn starts in it.
- **"Да нет, не надо" is a no.** A mode switch needs a clear yes.
- **Deleting or renaming a large file no longer breaks the TUI and `--via-core`.** Files over 256 KB are summarised, messages go up to 64 MB, and a larger one fails its own request instead of the connection.
- **Cloudflare answers are no longer cut at 256 tokens**, and five of its models have their real context windows.
- **A prompt limit you set is a limit.** `context_kb` and `max_prompt_bytes` grew to the model's window whatever they said.
- **One worker no longer overwrites a file another has just created** without reading it.
- **`src/App.tsx` and `src/app.tsx` are one file on Windows** in a turn's edits.
- **An edit by a quick command in a preview is not lost.** On Linux a file's time moves in steps of some milliseconds; a command that changed a file right after it was copied, without changing its length, went unnoticed.
- **A build in a preview is not an edit.** What `.gitignore` covers stays in the preview's copy of the project.
- **A preview does not touch your files under `dist`, `build` or `node_modules`.** Those folders were links to your own: an edit waiting for review was written there by the next command, and a build replaced your output. Only dependencies are linked now, and edits never go through a link.
- **An edit a command made in a preview does not overwrite what you saved meanwhile.** Accepting it then says the file changed.
- **A subagent that fails deletes nothing.** Its deletion of a file that waited for review took effect at once.
- **An edit made on top of one you accepted meanwhile can be accepted too.**
- **`apply --pipeline` and workflows that apply at their end delete and rename at the end as well**, with their other changes. Over RPC a run that failed left the files deleted; at the terminal the deletion was dropped and the run said it had succeeded.
- **A file that is not on disk yet can be renamed.**
- **Previews on Windows see `node_modules`** without symlink rights, try again after a failure, and clean up after a crash.
- **The orchestrator cannot wave itself past the PRD and the contract.** Once a job goes by the phases, skipping them, switching to a hotfix and approving the PRD are questions to you. A small job still starts at once.
- **A worker's result is no longer lost from a department's notes** when the lead writes them at the same moment.
- **A playbook that could not be read is not overwritten.** A locked or unreadable department playbook was taken for a missing one, and the merge wrote a fresh one over it.
- **The checks on a worker's result get the worker's environment**, `exec.env_passthrough` included. Work that needs such a variable was sent back as failing.
- **Linux: a folder moved into the project stays in the graph.** Now and then its later changes did not reach it: the system tells such a folder of its own move, and that was taken for its leaving.
- **A timeout and Stop end the whole command.** Only the shell used to end; the server or test run it had started went on and held its output, so the turn waited without a limit, and `bash.kill` left a dev server running. This covers `bash`, hooks, git, `gh`, clones, language server installs and the browser tools' server. A server left with `&` in a foreground command is stopped with it, and the answer says to use `run_in_background`. On Windows a program that insists on starting outside the job of the command that starts it does not start.
- **On Windows commands end with the core**, also when it is killed.
- **A `token_command` that hangs is given up after two minutes** instead of holding every request.

### Changed — two ways to work in several steps instead of four (2026-12)

- `apply --pipeline` is now a workflow that comes with Orchestra: `orchestra workflow run pipeline "..."` runs the same thing, and a `pipeline.yaml` in `.orchestra/workflows/` replaces it.
- With `--pipeline --apply` nothing is written before the critic is done, whatever tools the coder uses, and `plan.json` and the summary list every file its attempts changed.
- `apply --pipeline --apply` no longer writes over a file you saved while it was running: it stops and says so, and `plan.json` keeps its work.
- A workflow that sends work back stops at `max_attempts`; `on_exhausted: accept` lets it go on with the last answer.
- A reviewer that answers `approved` or `accepted` instead of `accept` has accepted; its answer used to send the work back.
- Workflow stages can be reviews (`verdict: true`), have their own `max_steps`, see the files an earlier stage changed (`{stage.changes}`), and leave out an input that refers to a stage with nothing to say.
- `workflow.run` with `apply: true` writes the result; it used to report success and write nothing.
- Skills and workflow stages run under the project's tool hooks, and their tokens are counted, whether they are started from a chat, a client or the terminal.
- A skill without a step limit has 24 steps, not 12.
- A skill can build on the build agent (`base: build`): it keeps that agent's prompt and tools and adds its own instructions.
- `apply --pipeline` without `--apply` shows its diff and the files it would change; it said that none changed.

### Changed — building and releasing (2026-12)

- **Go 1.26.12 and `golang.org/x/net` 0.64** close the 17 known vulnerabilities `govulncheck` found in the code Orchestra calls.
- **A release is tested before it is published**, only a version tag starts one, and the installers say what to do while there is no release to download.

### Fixed — edits that landed off their place in CRLF files (2026-12)

- **A search block with a typo in it lands where it belongs in a CRLF file.** When neither the exact nor the whitespace passes find the block, the anchor and fuzzy passes do; they took its place from a copy of the file with LF endings, so the edit landed one byte early for every line above it, cut the text before the block and left the block's own tail behind — with no error, since the applier re-checks the text cut from that same place. Offsets are now into the file as it is.
- **A search that begins with a line break** matched between the `\r` and the `\n` of a CRLF file, in every pass, and left a stray `\r` in front of the edit. The match takes the whole line break.
- **A search with more blank lines around it than the file has** counts a CRLF as one line break: it left an extra blank line behind, and a block of several lines took the blank line after it.

### Changed — no model until the user picks one (2026-10)

- **A project starts with no model.** `orchestra init`, and the app opening a folder with no `.orchestra.yml`, wrote `http://localhost:1234/v1` + `qwen2.5-coder-7b` whether or not anything served it; a project then moved to Anthropic kept asking it for qwen. Now `llm.model` stays empty until the user picks a model from the providers they connected. A running local server still gives `llm.api_base` and has its models listed, but none is picked for the user.
- **No model is a state, not an error.** A config with no model loads (a model with no `api_base` is still refused). Its client answers `llm.ErrNoModel` to every call, with no standby or router in front; a turn is refused before it starts with "no model selected" (`InvalidLLMOutput`, `data.reason: "no_model"`) — in orchestra mode a planner model is enough.
- **The placeholder left in old projects is dropped.** `qwen2.5-coder-7b` on an endpoint that is not this machine's (Augur's `provider: anthropic`) loads as no model, in `llm:` and in `providers:`; the next save writes it out. LM Studio serving it on localhost keeps it.
- **The chip says "No model selected"**, in the warning colour, instead of keeping the last model or showing "Model". A message sent with no model to run on stays in the composer and opens the model picker on the providers' models.

### Changed — the Orchestrator reads the request before it sizes it (2026-10)

- **"What next" opens discovery with the user.** `orchestra.txt` sized every request as a job, so "what is this project and where could it go" was answered as a reference question: a menu of six directions and a prose question at the end, no discovery. The Lead now tells three requests apart before sizing: a question about what exists is answered from reads with no spawn; a request with no goal chosen (an idea, "what next", "what could we add") is discovery — a short summary of where the project stands, then 2–4 `question`s on what the user wants, with the directions found as options, and a large answer goes to `product` with the answers; a task is sized as before. Redundant clauses elsewhere in the prompt went to keep the Lead's first step under its 8k-token budget (7956).
- **Claude stops cutting its own answers short.** Models that think by default (Claude 4.6 and later) spend `max_tokens` on thinking and answer together, and got 32000 only when it was unset: a `max_tokens: 4096` left in `llm:` by a local model cut an Opus Lead's final, and `product`'s PRD, at the output limit three times running. A smaller cap is raised to 32000 for them; a larger one is kept — it is a ceiling, not a spend.
- **Thinking goes back where the model put it.** Claude 4.6 and later think between tool calls, so one answer can be thinking, tool_use, thinking, tool_use. The history replayed every thinking block first, and the API refused the next step — "messages.1.content.1: `thinking` or `redacted_thinking` blocks in the latest assistant message cannot be modified" — which killed an architecture Lead on its second step. A `ThinkingBlock` records how many tool calls and whether text came before it, and goes back in that place.
- **A thinking model is not a stalled stream.** The stall watchdog counted only the events it passed on, and Opus thinking for minutes sends nothing but Anthropic's `ping`: a live stream was cut as "no data from server for 2m0s" and the step retried. Pings and signature-only deltas are now a keepalive event that resets the watchdog and goes no further.
- **Subagents are a tab, drawn as a tree.** The list sat in a box over the chat — twelve rows, goals cut at 48 characters — and covered the conversation it reported on. "Subagents N" is now a segment beside Chat and Trajectory, shown once the chat has one and marked while any runs. Its pane is the delegation top down: the Lead, under it the agents it started, under each the ones that agent started (`parent_task_id`), every one a block with its role's icon and colour, its status, its clock and its task — the task, not the "You are the Backend Lead…" its prompt opens with; the edge to a running agent moves. The wheel moves the tree and Ctrl+wheel zooms it (the card under the pointer scrolls as text); the stage fits itself until the user moves it. A click opens a card beside the block, not a modal: what the role does, the task, what the agent is doing now (its last call) or why it failed, its result, the files it read and wrote, model, tier, time, calls, who started it and whom it started, and a way back to its calls in the chat; its branch lights up and the rest dims. Over the tree, the counts and the phase line from the state.md the Lead writes. Both hosts pass `parent_task_id`, `depth` and the child's result through, and the web host the tier, model and promote hints it dropped; the web host keeps a subagent's own calls out of the chat and sends them to the tab as `childActivity`.
- **A reopened chat knows its subagents.** Claude's tool-argument deltas named no call (`tool_call_id` was empty), and both hosts drop a delta without one: a Claude turn's tool blocks were saved with no arguments, and a reopened chat showed every subagent as "agent · Task". The Anthropic parser names the call, as the OpenAI one does; `session.get` fills a block saved without arguments from the call of the same id in the session's history, so chats saved before the fix come back whole. A spawn whose result is `{"error": …}` counts as failed.
- **A subagent shows what it runs on.** A block under its task carries the tier (L1–L5), the model and the tokens spent; its name says the department ("Lead · backend"). The card opens with the model and what its tier is for, then the task, what it waits for when its files overlap a running task's (`child_queued`: the tasks, as links, and why), its spend (tokens in and out, cost, model calls, the last context against the window), the messages it sent and got through the agency (`agent_message`), and its department. The Orchestrator's card adds up every subagent's spend and lists the turn's messages. Both hosts now pass the child's `agent`, `child_queued`, `agent_message` and the task of a child's `step_usage`, which they used to drop.
- **Three ways to draw the agents, and the turn played back.** Over the graph: Rays (each department a wedge of the circle, a ring per level of delegation), Tree, and Constellation (the rays relaxed by a small simulation, so clusters form where the work is); the choice is remembered. "Replay the turn" plays the agents back as they started and finished, about forty times faster. A new block grows out of the one that started it, a change of layout moves the blocks rather than redrawing them, and a chip in a card brings that agent to the middle. The card lists the agent's steps (each tool call and what it ran on), says what a waiting agent waits for, and the Orchestrator's card names the message the turn answers. The counts tell waiting agents from running ones. A department's mail is its Lead's: the workers under its address no longer show it.
- **A subagent is named after the model it runs on.** A child with no tier model of its own (an architect, an explorer) runs on the turn's client — in orchestra mode the planner — but was announced with the project's `llm.model`: Backend Leads that ran on Claude Opus showed up as `qwen2.5-coder-7b`, the placeholder `orchestra init` writes. The turn's task runner now takes the labels of the client the turn resolved (`turnLabelsFor`), and so does the turn itself.
- **The cards carry what the prototype did.** The Orchestrator's card: the turn's goal, what it is doing now, and its details — model and tier (the planner, L5, in orchestra mode), time on the turn, its calls, the subagents' tally — then their spend, whom it started, the messages and "Open in chat". An agent's details list model and tier first (a tier-less agent says it runs on its spawner's model; a model the log never recorded says so). A long task folds to seven lines. The card is placed once its block has finished moving, so it no longer covers it.
- **A reopened chat's tab is rebuilt from the session's log.** The chat keeps the spawn calls, not what the subagents did; `session.trajectory` keeps every event. When the log arrives the tab replays it: each agent's model, tier, start and end (so its time and the replay work), its calls and files, its spend and its mail, and the Orchestrator's last turn. An agent the log saw start and never end, in a turn that is over, is marked as cut off. Logs written before Claude's argument deltas named their call tie each delta to its call by task and index.
- **The composer stays in the chat.** The Subagents and Trajectory tabs no longer carry the message box and the checklist under them; a question or a permission the agent waits on still shows there, without the input.

### Fixed — the review bar in the desktop app (2026-10)

- **Accepted changes stayed pending.** `session.apply_pending` cleared the session's pending ops in memory and never wrote the session file, which the chat reloads the bar from: the applied edits came back as pending, and a file created by them could not be "applied" again. The session file is written after every apply (discard already was).
- **"Changes applied" only when they were.** The web/desktop host said so for an apply that applied nothing; it now says it only for a click that applied something, and not for the applies Auto makes.
- **Auto applies to the turn already running.** A turn keeps the access it was sent with, so switching to Auto mid-turn changed nothing: the bar kept asking for every edit and every command asked for consent. Under Auto the bar now settles itself (what waits, and each edit after it) and a command's consent answers itself; an install or an MCP call still asks.
- **The review bar is one line.** "N files changed · +a −d" with show, apply and discard; the diffs open on demand, shorter. A click on a changed file in the web/desktop app opens the page's own diff viewer instead of a note that there is no editor.
- **A change in the chat is a compact card.** One line of code is one row (long lines scroll sideways instead of wrapping), the head names the file with its folder after it in grey, hunks are parted by `⋯`, a replaced line reads − then +, and a card past eight rows folds to its first six with "show N more". A new file no longer opens with a "−" for an empty line. Overlapping draws of a card (its pending diff arriving more than once) appended every row again — each line showed up three times; the newest draw now replaces the rows, and the review list likewise. The bar's show, apply and discard are icons of the set instead of ▾ ✓ ✗ glyphs.
- **Each provider gets the request it accepts** (`llm/provider_spec.go`, chosen by the endpoint — a local vLLM configured as `provider: openai` is not OpenAI). Anthropic's models are listed at `/v1/models` with `x-api-key` and `anthropic-version` (a Bearer key was refused, and the 404 of the fallback path was the error the settings showed); Azure's with `api-key`; a hosted base's listing is right under it. A refused key is reported as such, not hidden behind the next path's 404. OpenAI gets `max_completion_tokens` (its reasoning models refuse `max_tokens`), Azure for its reasoning deployments; OpenAI's reasoning models (o-series, gpt-5) get no temperature, which they refuse. A hosted provider with no `max_tokens` of its own sends none and answers up to its model's limit — it inherited the local model's 4096 from `llm:` and cut long answers short; temperature is not inherited either, and switching the main provider to a hosted one drops the local values. Anthropic's temperature is sent (it never was) when thinking is off. `orchestra init` no longer writes `max_tokens: 4096`; a local server still gets it as the default.
- **An agent is measured against the model it runs on.** The window came from `num_ctx` alone, a local server's setting: an orchestra turn on Claude Opus in a project whose `llm:` still named a 32K local model showed "26.5K / 32.8K" and, with no `num_ctx` for Claude, budgeted its history at `limits.context_kb` (50 KB, ~12K tokens) — "context nearly full" after a few reads. `app.FitWindow` sizes the turn and every child to its own client's window, with a history budget that fills it; the Anthropic client reports its model's window, a hosted OpenAI-compatible one ignores a leftover `num_ctx`, and `EffectiveNumCtx` is 0 for a hosted endpoint. `step_usage` and `context_estimate` carry `context_tokens` — the window of the model that answered — and the gauge measures against it. The catalogue gives the current Claude lineup (Opus 5.5, Sonnet 5.5, Haiku 5.5, Fable 5.1) its 1M window (it said 200K), and Anthropic's `max_input_tokens` from the Models API is read.
- **A model stays with its provider in Settings.** Picking a provider whose models were not listed yet (no key entered) kept the model picked for the provider being left, and Save wrote it as the new one's: a project ended up on `anthropic` with `qwen2.5-coder-7b`, the local placeholder `orchestra init` writes, and the composer showed that model. A provider now starts with its own saved model, the first one it lists, or none — and with none, Save stores the key without switching to it.
- **API keys from the settings panel stay out of `.orchestra.yml`.** The panel saved a key straight into the committed config, beside a comment promising keys never go there. Every save from the core now moves literal keys into the gitignored `.orchestra.env` and writes `${NAME}` in their place, as `orchestra auth` does; the running config keeps the key.
- **Tests no longer write into the developer's `~/.orchestra/trusted-workspaces.json`** (the TUI's config-store tests saved new configs, which records them as trusted, with the real home).
- **Settings say what went wrong.** Errors are toasts in the bottom-right corner with the whole message, a close button and a timeout. The strip they replace turned the host's "clear" into the bare word "error" and kept it; and its `.error` rule stretched a provider's error badge across the card. Providers are a grid of cards by group instead of rows in a 220px scroll box; a failed model listing reads in the error colour; the model list is taller. The web and desktop host sent every note — "Orchestra settings saved" included — as an error; saves are now a green "Done" in the interface's language, hints a neutral note, and only failures red. A role's info tip in Orchestra routing is drawn above the rows below it instead of under their buttons, and larger.
- **Cloning from the start screen finishes.** The clone itself took seconds; opening it hung forever. The code graph's file watcher followed the tree before anything read the notifier's events, and a fresh clone is busy (its new `.orchestra.yml`, its `ckg.db`): the notifier blocked handing over an event nobody took and never answered the next `Add`. Events are now taken by a pump that only queues them, from before the first `Add`; a worker handles them (and follows new directories). The cloned project also opens on the server's context, as an opened folder does — on the request's, its graph and language-server warmups were cancelled as soon as the response went out.
- **A plainer chat.** The views are text tabs with a blue line under the chosen one instead of a segmented control with icons. A turn's tools are one list under "N tool calls" (counted in the language's plural forms) over a hairline: a grey icon, the tool, a dot, and what it ran on — the path as given, a search's pattern (its folder in the tooltip), a command's own description (the command in the tooltip). The model's reasoning is a "Think · …" row between the calls it led to instead of one fold above them all, one line until clicked. The list stays open while the turn runs and after it unless it ran more than twelve calls. The turn's progress is one line under it — "Grep… 2s", with a clock — instead of the same words in the header, over the composer and in the chat.
- **`mode_switch` to the mode the turn is in is no error.** The tool now says which mode the turn is in and does not offer it; a call that names it anyway is told to go on. A turn routed to build after a conversation in plan reached for it and showed the user a red "already in build mode".

### Added — React components in the code graph's styling (2026-10)

- **`className` is linked to the rules that style it.** A `.jsx`/`.tsx`/`.js`/`.ts` file that imports a stylesheet of the workspace (`import './App.css'`) gets an `imports` edge to it and an element per class or id a rule of that sheet styles — from `className="a b"`, `{"a"}`, `{clsx("a", on && "b")}`, `` {`a ${x}`} `` — with `styled_by` edges to the rules, as a page's `class` attribute has. A change to the stylesheet parses the component again. Classes no imported rule styles (utility classes) add nothing; a stylesheet imported only by another file (a global `index.css` in `main.tsx`) is not followed.
- **A new parser re-reads an existing graph.** The store keeps `ckg.ParserVersion` (`ckg_meta`); when the graph was made by another version every file's stamp is cleared once, and the next pass parses each file again — an unchanged page or component used to keep what the old parser saw until it was edited. The tables are not dropped.

### Fixed — tests that read the developer's machine (2026-10)

- **Six tests failed on any machine with gopls on `PATH` or skills in `~/.orchestra/skills`.** The core's tests now run with a home directory of their own, and the language-server provisioning tests with an empty `PATH`; the local run is green like CI's.
- **A whole file in `final.patches` gets the project's line endings** too, the way `write` does.
- **The grounding check again catches an invented directory in a list of real ones**: in a list whose items start with paths that exist, an item that starts with a path is taken as one ("- web/static — …" beside "- internal/core — …"); prose inside an item is not.
- **VS Code: "Orchestra model: … (saved)" is in the UI language** and says where it was saved.

### Fixed — what a live session on a one-page project turned up (2026-10)

- **A refused final no longer stays glued to the answer.** The core refuses a final it cannot accept (an unknown path, an open checklist) after the text has streamed; the model answers again, and the web/desktop chat and the VS Code panel showed both answers run together ("…build-режим.Привет!") and saved them so. On `step_done` `invalid` the clients now drop that step's words.
- **`bash` on Windows is bash.** The tool is called bash and models write bash — `'…'`, `\"` inside double quotes, `=>` — while the line went to `cmd.exe`: every `node -e "…"` failed ("Unterminated string constant"), and a model worked around it with a helper script. Where Git for Windows is installed its `bash.exe` now runs the line (`internal/execshell`: beside the `git` on `PATH` or where the installer puts it, never the WSL `bash.exe` in the Windows directory; `ORCHESTRA_EXEC_SHELL=cmd` or a path decides instead), with `MSYS_NO_PATHCONV` so `cmd /c exit 3` reaches `cmd` as written. Without Git Bash `cmd.exe` still runs it, now verbatim (`cmd /s /c`, not Go's backslash-escaped quoting). The environment the model is shown names the shell the tool really uses instead of `ComSpec`. The auto-router sends a request to run a command to Build.
- **A delete or a rename is in the turn's changes.** With `--apply` they go straight to disk, and the result knew only about writes and edits: a helper a model wrote, ran and deleted was reported as changed, a real deletion was not reported. A file created and deleted in the same turn is now no change; a deleted file's diff ends empty, a renamed one moves.
- **The grounding check took "центр `cx/cy`" for a path.** A two-part name whose halves the conversation already holds as words (variables the model just read) is a pair of names. The price: an invented two-segment directory whose halves both occur as words in what the model read passes too.
- **`exec.allow` / `exec.deny` read the line in the language of the shell that runs it**, not the OS: under Git Bash `^` is an ordinary character, and `echo ^; rm -rf x` would have been judged as one `echo` by the cmd.exe lexer.
- **A reopened chat no longer shows `{"patches":[]}`** at the end of an answer: the live bubble stripped the final envelope, the saved one did not.
- **`ORCHESTRA.md` does not vote on line endings.** In a one-page CRLF project the LF file `orchestra init` wrote tied the vote, and new files came out LF.

### Fixed — the rest of what the live runs turned up (2026-10)

- **A turn that applied its edits names them.** With `--apply` (and `agent.run apply: true`, `session.message apply: true`) each `write`/`edit` is committed the moment it lands, so the final's apply found nothing staged and the result carried no `apply_response`: the CLI printed `Changed files: (none)` after a turn that had changed files. The agent now keeps what it committed during the turn and adds it to the result on every return path — the final, max_steps, the breaker — one diff per file from its first version to its last; a turn continued in another mode reports both halves.
- **A refused `write` says what to send next.** Overwriting without `file_hash` answered "requires file_hash (for overwrite) or must_not_exist=true (for create)", and the model tried `must_not_exist` on a file that was there. The refusal now names the file, says it exists and that write replaces all of it, and points at `read` for the hash or `edit` for a part; a stale hash says the file changed since it was read. A file only this turn has staged can be written again without a hash. `final.patches` refusals name the file too.
- **A new file gets the project's line endings.** `write` fits its content to the file it replaces, or, for a new file, to the text files beside it (the nearest directory up that has any, one vote per file, files of its own extension first): a new `game.js` in a CRLF project is CRLF now. A shell script (`.sh`, or any `#!` file) stays LF. `final.patches` of type `file.write_atomic` are not fitted.
- **The grounding check leaves two words alone.** "sample/eval" was flagged whenever the answer named a real path anywhere else. A real path now marks only a name listed with it ("internal/agent and pkg/mcp"). The price: one invented two-segment directory on its own bullet line beside real ones is no longer caught unless it is in backticks, has an extension or a third segment, or its first segment is named again.
- **The auto-router sees the conversation.** It was given the new message alone, so "задай мне вопрос" in a build conversation went to Ask, read-only. A session's turn now shows it the last exchange (the user's message and the end of the answer), the router prompt says a continuation takes the mode of the work, and "ask me / задай мне / спроси меня" is never Ask — the heuristic sends it to Plan.

### Added — pages and stylesheets in the code graph (2026-10)

- **A web page is no longer invisible to the graph.** `.html`/`.htm` and `.css` are indexed (`internal/ckg/web.go`): a page's inline `<script>` is parsed as JavaScript on the page's own lines, so its functions and calls are symbols of the page; each CSS rule — from `<style>` or a `.css` file — is a `style` symbol; elements a rule or a script can name (`#id`, `.class`, and the `<tag>`s a rule styles) are `element` symbols. Relations: element `styled_by` the rules whose selector ends on it (inline or in a linked stylesheet), a function `uses` the elements it looks up — directly or through a variable that holds the lookup — and the page `imports` its `<script src>` and stylesheets, which draws the file links. A stylesheet that changes re-parses the pages that link it. The Graph view's detail pane lists a symbol's relations (`index.outline` symbols carry `links`). Templates and JSON `<script>`s are skipped; selectors match by id, class and tag, not by DOM structure.

### Fixed — what live runs on a local 27B turned up (2026-10)

- **`orchestra eval` never saw an answer.** The harness collected `message_delta` from notifications it read as `map[string]any`, and the core sends typed `wire.AgentEvent`s: every `answer_matches` / `answer_not_empty` check failed whatever the model said (3 of 10 tasks on the local model, all of them correct answers). `apply`'s `[auto_router]` line had the same bug and was never printed; it now also prints an approved mode switch.
- **An edit keeps the file's line endings.** A replacement written with `\n` went into a CRLF file as is, and a line-trimmed match left the `\r` it took off the line it ended: a live run left 56 bare-LF lines in a CRLF `index.html`. `patch/resolver` now writes the replacement in the file's line endings and gives back a swallowed `\r`.
- **Arguments a local model gets slightly wrong are mended against the tool's schema** before the call (`agent/tool_args.go`): an array or object sent as a JSON string — including one whose Cyrillic was read as Latin-1 on the way — is unwrapped, `path` goes to a schema's `paths`, and an option at the top level goes under the object that holds it (`grep`'s `context_lines` → `options`). Each had cost a refused call.
- **gopls' "missing metadata for import" is no longer reported as an error.** It is gopls between an edit that adds an import and its reload; a model reverted a correct fix over it.
- **The build prompts no longer end a turn on an open checklist.** `build-local` told the model to finish one todo and leave the rest to the next turn while the final guard refused a final with open todos; both build prompts now say to work through the whole list in the turn and finish with a short report in the user's language — what changed, how to check it, what is left. Ask points at `mode_switch` for a change.

### Added — every mode can ask to become another (2026-10)

- **A mode no longer ends a turn on what it may not do.** A top-level turn with a user to ask gets `mode_switch {mode, reason}`; the user answers "switch?" above the composer, and on yes the turn goes on in the new mode with its conversation (`agent.ContinueInSwitchedMode`, up to three switches a turn). A model that does not think of it calls the tool it needs — `write` in Ask, an edit outside the plan in Plan — and the agent asks the user itself instead of only refusing; a no stands for the rest of the turn. `plan_exit` is the plan → build case of the same switch, and its question is in the user's language now. The client hears each switch as `mode_route` with `from` the mode the turn left; the composer follows it unless it is on Agent. The Orchestra Lead is not given the tool (its step-1 budget), but its refused writes still ask.

### Fixed — a local model is no longer asked the same question in a loop (2026-10)

- **`question` takes its array sent as a string.** A local model often writes `{"questions": "[{…}]"}`; that failed to unmarshal, the model called again, and the user answered the same question two or three times.
- **The grounding check stopped refusing plans.** It took "VS Build Tools/MinGW" and "Canvas2D/WebGL" for directories, kept a sentence's full stop on the end of a path, and called a file the conversation's own plan proposes (`phys/blackhole.cpp`) invented. Two capitalised names joined by a slash are now alternatives unless code formatting says otherwise, the full stop is dropped, and a path the conversation already named — a message, a tool call's arguments — is not the answer's invention. The refusal had sent the model back to ask its question again.
- **Every tool row in the chat finishes.** A call the gates refused (`write` in Ask) and one the agent answers itself (`question`, `memory_write`, `todowrite`) never sent `tool_call_completed`, so their rows spun until the turn ended.

### Fixed — the desktop window no longer stays scrolled (2026-10)

- **The whole page could shift up and stay there**, the header cut off and an empty band below: a `focus()` or `scrollIntoView()` moves even an `overflow: hidden` root. The web shell's `html`/`body` never scroll now, and the page puts the root back the moment something moves it.

### Added — a message sent while the agent works goes into its turn (2026-10)

- **Enter during a turn no longer stops it.** The composer's button is Stop only over an empty input; with something typed it sends. The web and desktop host hands the message to the running turn through the new `session.interject` (ProtocolVersion 26): the agent takes it before its next step — never in the middle of answering its tool calls — as `<user_message>`, and a final that arrives with a message pending does not end the turn. `agent/event user_message` tells the client when the model received it; the chat shows it there, and `ui_messages` keeps it as `{role: system, system_kind: interjection}` so fork and rewind still count turns right. A turn past its last step refuses, and the message goes out as the next turn; stopping the turn puts what waited for it back into the composer. Compaction keeps these messages with the user's other words. The VS Code panel queues such a message for the next turn; the TUI already did.

### Changed — questions and permissions sit above the composer (2026-10)

- **The agent's question and a permission request are no longer a modal over the chat.** They dock directly above the input, the conversation stays readable, long options wrap instead of spilling over each other, and an option is picked with its number key; a typed answer goes with Enter.

### Fixed — an answered question reaches the agent (2026-10)

- **The web and desktop host dropped the answer.** The renderer's reply reached a handler only the test seam ever called, so `question/ask` and `permission/request` were never answered and the turn waited until it was cancelled. A subagent's `done` no longer clears the root turn's open question either.
- **A turn stopped while it waited on a question took the question down with it** only when a step `done` happened to follow; a Stop never sends one, so the question stayed docked above the composer and an answer to it went to a request nobody was waiting on. The prompt now comes down whenever the turn ends. A diff no longer puts a `"highlightCode" needs an editor` note into the chat per block: the web host answers the request with plain lines.

### Changed — language servers install as languages are found (2026-10)

- **No prompt on every turn.** `orchestra init` writes `lsp.auto_install: true`: the servers for the languages found at the first scan install in the background, and a language that appears later is picked up on the next turn. `.orchestra.yml` itself no longer counts as a YAML project. With `ask`, "Always" now holds for the rest of the session and "Skip" is not asked again.

### Fixed — the config file lock on a loaded Windows machine (2026-09)

- **A read the antivirus holds is retried.** `UpdateFile` read `.orchestra.yml` under its lock right after another writer's atomic rename, and on Windows the new file can be held for a moment by a scan (a sharing violation): the read is retried with a short backoff, the way the rename itself is; a lock stolen past the acquire timeout no longer spins while something else still holds the lock file.

### Changed — agent notes travel on a typed bus (2026-09)

- **A question to the Lead is a question for the user.** `agent_post{kind: question, to: lead}` used to land in the Orchestrator's inbox like any note, past the Question Barrier and past `decisions.md`, and the worker went on without an answer. The runtime now puts it to the user through the barrier — one round at a time, a question already answered this turn answered from that answer, within `max_clarification_rounds` — records the Q/A in `decisions.md`, answers the sender in the receipt (`delivered: answered`, `answer`) and tells the Orchestrator what was asked. Without an interactive channel the question reaches the Orchestrator as before and the receipt says so; past the budget it is `unanswered` with an assumption on the record.
- **Every note carries its provenance.** `internal/tasks/bus.go` routes `agent_post` by kind from one spec table (what a kind needs, who hears of it besides its recipient); a note names the sender's task and depth, and a note the runtime writes is marked `origin: runtime`; `<agent_messages>` shows both. The Orchestrator's copy of a contract change request is a subscription of the kind, not a special case in the post.

### Changed — the task graph is one object (2026-09)

- **`tasks.taskGraph`.** A turn's tasks — every task in start order, the live ones a waiter can collect, the `depends_on` names per spawner, the slots per depth, the id sequence, the budget's wall clock — were fields of the `TaskRunner`, touched from four files under the lock that also guarded the agency's message budget and the root's inbox. They are now one type under its own lock (`internal/tasks/graph.go`): `register` admits a task against the budget and the stall rule (an identical task running, or failed twice), resolves its dependencies and finds the scopes it conflicts with in one step; `board` and `records` are its views; the inbox delivery reads it. The runner runs the children and asks the graph. Behaviour is unchanged; the graph has tests of its own that run no child.

### Added — each turn leaves as an OpenTelemetry trace (2026-09)

- **`telemetry.otlp_endpoint` / `OTEL_EXPORTER_OTLP_ENDPOINT`.** The core sends every turn as one trace over OTLP/HTTP JSON, named by the GenAI semantic conventions: `invoke_agent <mode>` for the turn, `invoke_agent <role>` for each subagent under the task that started it, `chat <model>` for each model call with its tokens, cache hits, finish reason and endpoint, `execute_tool <name>` for each tool call with its duration and error. The turn's stop reason, a failed call, a failed task and a failed turn are error statuses on their spans. The exporter reads the model calls and tool calls from the lines the logger already writes (`llm.Logger.Observe`) and the subagents from the turn's notifications, so nothing else in the run changed; `llm_log.jsonl` gains the model, the token counts and the stop reason on `llm_response`. No SDK: one JSON document per turn, sent when the turn ends; a collector that fails is reported once. `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_SERVICE_NAME` and `OTEL_SDK_DISABLED` are honoured; a workspace's own `telemetry:` block is trust-gated like its other endpoints.

### Changed — the code graph follows the tree (2026-09)

- **A refresh looks at what changed.** Every `explore` and every agent run refreshed the code graph, and each refresh walked the tree to find out that nothing had changed (45 ms on Orchestra's own tree, more on a large one, under the refresh lock). The core's runner now follows the workspace with the OS's file notifications (`ckg.Watch`, fsnotify): the scanner takes the changed paths from the watcher and stats those alone, an unchanged tree costs no walk, a directory that went takes what the graph had under it, one that appeared is walked once. The watcher owes a walk when it cannot know what changed — at start, after the kernel dropped notifications, when closed, and after a pass that failed before writing — so the graph is right either way. `index.status` reports `graph.watching`; `ORCHESTRA_CKG_WATCH=0` keeps the walk; a tree the OS cannot follow (too many directories for its limit) falls back to it with a note on stderr.

### Added — a preview runs its commands in a shadow of the workspace (2026-09)

- **`bash` in a preview.** A core turn with apply off refused every command, so the model could not run the tests of the edits it had just staged — and at the terminal a preview's `go test` ran against the code on disk, not the staged one. A preview's commands now run in a shadow of the workspace (`exec.shadow`, default on): a copy without `.git`, `.orchestra` and `exclude_dirs` (those are linked in), brought up to date with the disk and with the turn's staged edits before each command. The command sees the model's edits; the files it writes come back as staged edits, like an edit the model made, and the tool's result says which; a binary or a file over 1 MiB stays in the shadow, and so does a deletion. The workspace is never touched. A workspace over 20 000 files or 512 MiB is refused as before, with the reason. `orchestra apply --allow-exec` at the terminal keeps running commands on the real tree.
- **A worker is verified where its commands run.** In a core turn every worker previews, so its WorkOrder's `acceptance_checks` were always skipped and `tsc` too — and the task still came back `verified_success`. A worker's verification (`go build`, the affected tests, `tsc --noEmit`, the acceptance checks) now runs in the worker's own shadow, against its staged edits; each task layer has a shadow of its own, so parallel workers do not undo each other's. A staged `go.mod` no longer skips the build. The integration check after `task_wait` runs in the turn's shadow. Without a shadow the preview keeps the `go build -overlay` path and says what it skipped. An integration check the turn ended before is reported as skipped with the reason instead of vanishing, which read as "the pieces fit".

### Added — the clients ask for trust (2026-09)

- **An untrusted workspace is noticed.** The core left a workspace's machine-level settings — its MCP servers, hooks, exec and web consent, allow rules — out until the workspace was trusted, and said so only on stderr; the clients showed nothing. When a session opens, the TUI and the web page now ask `workspace.trust_status` and, when settings are being ignored, say which in the chat and offer `/trust` (`/trust revoke` forgets the trust); VS Code shows a warning with a "Trust workspace" button once per core, has an "Orchestra: Trust Workspace" command and the same `/trust` in its chat. The core reloads its config without a restart.

### Added — a session's turn can be resumed (2026-09)

- **`session.message` resumes a turn its core did not finish.** A session kept its history after each step, but not the turn's staged edits or its task graph: after a crash the next message started over. A session turn now writes the same checkpoint an `agent.run` does — after each step and each change of the task graph — and `session.message{resume: "<turn_id>" | "last"}` goes on from it: the staged edits come back, finished tasks keep their results, interrupted ones start again, and the model is told. `session.message` answers with the turn's `turn_id`; `session.start` of a reopened session names its `resumable_turn_id` when there is one. A session resumes only its own turns and `agent.run` only its own runs. ProtocolVersion 25. The TUI says so when it reopens such a session and offers `/resume`.

### Fixed — a language server answers about the file that exists (2026-09)

- **A document changed under the server is sent again.** A file the language server was given once stayed that version for the life of the server: an edit on disk, or a staged edit that reached the overlay without a sync, left `lsp.definition`, `lsp.hover` and the diagnostics answering about a text that was gone. Every request now compares the file as the turn sees it with what the server was last given and sends it again when it differs, and only then. A document opened for a request now counts toward the open-document cap like a staged one.
- **A run's instruction memo goes with the run.** Which directories' `ORCHESTRA.md` each agent had been given was remembered for the life of the core, up to a cap; the memo is dropped when the run's launch closes.

### Changed — the code graph sees the turn's edits (2026-09)

- **`explore` answers from the staged files.** The code graph indexed the disk, so in a turn a symbol the model had just written was unknown to `explore` and one it had just removed was still there, with the disk's line numbers and snippets; the model then edited against what it saw and got `StaleContent`. In a turn, `explore` and the file outline now answer from the graph with the turn's staged files (a task's layer included) in place of the disk's versions: their symbols, their edges — a call from an untouched file into a staged one reaches the staged symbol — and their snippets. Nothing is written to the graph; the shadow lives on the store's connection for the length of the answer and is dropped with it.

### Changed — a worker is gated however its task is put (2026-09)

- **A worker in prose meets the gates.** Only a WorkOrder JSON was judged by the contract gate and the brief gate, so a Lead could spawn a worker around both by describing the task in prose. A prose goal is judged as an empty WorkOrder now: in execution with a frozen contract it is refused the way a WorkOrder without `contract_refs` is, and a department whose playbook demands a brief gets no worker without one.
- **A worker's commands run in its layer's shadow, whatever the turn does.** A task layer's edits are on no disk until the layer commits, even in a turn that applies as it goes; its `bash` ran on the real tree there, missed the layer's edits and wrote past the layer. A command from a task layer of any staging turn now runs in the layer's shadow, and what it writes is staged in the layer. The turn's own commands in an applying turn run on the real tree, as before.

### Changed — the RPC handler is a table; consent is the turn's (2026-09)

- **The task runner, the turn launch and the TUI read in phases.** `TaskRunner.spawnFrom` and `runChild` were 300 lines each: a spawn now goes through admission (`admit`, `admitWorker`), registration and the task's goroutine as named steps, and a child's run through its preparation, its goal, its run and its outcome (`childRun`). `Core.prepareAgentLaunch` resolves a `turnPrep` — consents, budget, recorder, route, agent, task runner — before it builds the options. The TUI's key router is six routers by key family, its `Update` four updaters by message family. Same keys, same messages, same behaviour.
- **The agent loop and the applier read in phases.** `Agent.run` was 417 lines; it is now the loop over a `turnLoop` whose methods are its phases — the history's preparation before a step (prune, the context-pressure notice, compaction with its convergence guard, the agency inbox, the step-limit reminder), the model step with its overflow recovery, the tool step, the final step, the end on max steps — with the same events, breakers and returns. `ApplyAnyOps` was 339 lines; it runs an `applyBatch` through collect, plan, preview, revalidate, mkdir, backups and writes, in that order, with the same error codes.
- **`orchestra apply` is four short functions.** `runApply` was 445 lines that read the flags, ran one of four modes and printed the summary in one body. The flags and the config now resolve into one `applyRun` before anything runs (the refusals — no query, an unknown profile or provider, a subagent-only mode — live there, with tests), each mode fills an `applyOutcome`, and one report prints it. Same flags, same output, same artifacts.

- **One decode for every method.** `RPCHandler.Handle` was a 538-line switch that repeated the same decode-and-refuse block for each of its 52 methods. The methods are a table now (`rpcMethods`), one line each, built by a generic `serve` that decodes the params once; a test holds the table to the wire's method list. Same methods, same params, same errors — `ops.apply`'s `InvalidParams` now names the method in its data like every other.
- **A consent prompt reaches the turn that raised it.** The client that answers permission requests was set on the shared tool runner by whichever turn started last, so a language server the LSP manager had to install under one session's tool call could ask another session's client. The requester rides in the turn's context now; the runner has no consent setter.

### Changed — one launcher for every child (2026-09)

- **Every child agent is started the same way.** The task runner, the skills (`skill_invoke` and the RPC `skill.invoke`), the workflow stages and the pipeline's three stages each built and ran their child by hand, and only the task runner gave its child a layer of its own, a trace of its own and a start and an end the client could see. They all go through `app.RunChild` now, and a test keeps it so. A skill or a workflow stage writes into a layer over its caller's view: its edits reach the turn when it succeeds, and a child that fails takes them with it — a failed skill used to leave its half-done write in the parent's view as if the parent had made it; a file a sibling committed under the child in the meantime is a merge conflict, as it is for tasks. Its model calls are logged under its own identity, below its caller. A panic on the child's path is the child's error.
- **`skill.invoke` is `skill_invoke`.** The RPC ran a copy of the skill runner that had drifted from the one the tool uses: no request log, no history budgets, no interactive consent for the child. One runner serves both doors, with the project's budgets, the user's consent and the empty-tools-after-policy guard on each. The client now sees the skill, and each workflow stage, as a child — `child_started`, its stream, `child_done` — where it used to see nothing until the result came back; `output` is the child's closing words, not the JSON envelope around them.

### Changed — sessions run at once (2026-09)

- **A turn's state is the turn's.** The core's one `tools.Runner` held the dry-run flag, the staging overlay and the session memory context, so every turn of every session took one mutex for its whole length: a second session waited on the first one's model, and its turn wiped the first one's staged edits. Each session now has a `tools.Turn` of its own — its overlay, its flags, its memory — carried in the context; `agent.run`, `workflow.run` and `skill.invoke` get a fresh one. Two sessions' turns run at the same time; `session.apply_pending` and `session.discard_pending` act on that session's edits alone. A change to the core's shared state (the model, the config, the MCP servers, the index) still waits for the turns in flight. `ops.apply` no longer queues behind a running turn either.

### Changed — less to carry (2026-09)

- **What nothing reaches is gone.** 126 functions no code path reached, four shim files, the v0.3 file cache (`patch/cache`; `patch/fsutil` keeps its two hash helpers), `--no-daemon`, `cli/metrics.go` and the `plan_enter` stub are removed. What remains unreachable is test infrastructure. The docs name the packages that exist.
- **One atomic writer.** The applier, the worktree registry, the prompt override and the instrumenter each wrote a temp file and renamed it their own way; all of them go through `fsutil.AtomicWriteFile`, and an import-rules test keeps it so. `orchestra model` edits `.orchestra.yml` under the config's lock. A `plan.json` that could not be written is the command's error instead of a silent "Plan saved to:".
- **Stores that stop growing.** `retention:` in `.orchestra.yml` — `sessions` (200), `session_max_age_days`, `patches` (50); `-1` lifts a bound. Session snapshots are pruned on `session.start`, sessions idle for half an hour leave the core's memory, the patch directory keeps its newest exports, `decisions.md` archives its older half past 512 KB, the lessons signal logs keep their tail. A session's event log rotates past 32 MB and a payload past 1 MB is recorded as a truncation marker; one over-long line no longer ends recording for the session.
- **One refresh per grant.** Two Orchestra processes sharing an OAuth grant both refreshed it; with a rotating refresh token the second one got `invalid_grant` and was logged out. A refresh now takes the token file's lock and adopts the token another process already refreshed.

### Changed — the code graph keeps up without getting in the way (2026-09)

- **A refresh costs what changed.** Every explore and every agent run — every child of a fan-out — refreshed the code graph under its write lock, and the refresh hashed every file and re-resolved every dangling call edge with up to three queries each: on Orchestra's own tree 3.2 s per pass on an unchanged tree, 49 s for the first index. The graph now keeps each file's mtime and size beside its hash and reads only files whose stamp moved; a pass relinks only the edges that name a symbol it inserted, in one transaction; the walk and the parsing run outside the write lock, which is taken for the writes alone; the database runs in WAL mode so the TUI, the extension and ckg-ui read while a refresh writes. Step-1 context answers from the graph as it is and refreshes it behind the answer. On this repository: empty refresh 45 ms, one changed file 169 ms, first index 41 s with readers held out for 14 s of it.
- **explore answers in milliseconds.** The one-hop queries behind it scanned every edge on every hop; both lookups are index lookups now, and a test reads the query plan to keep them so. Depth-2 explore p95: 303 ms → 7 ms. `grep` enriches the matches it returns instead of every match in the tree, and `rg` is killed when the turn is cancelled.
- **semantic_search follows the tree, and a query decodes nothing.** Vectors are cached under the hash of the symbol's text, so a re-index sends the endpoint only what changed; a symbol spanning a generated file no longer fails the pass (input capped at 8 KB); the model's vectors live in memory as one normalized matrix and a query is a pass of dot products into a bounded heap — every query used to decode every vector from the database; and a refresh that changed the graph runs an embedding pass behind it, where the index used to be filled once at warmup.
- **Language servers stop drifting.** Dropping a turn's staged edits closes their documents in the servers, which kept answering from drafts that no longer existed; past 64 open documents the least recently used one is closed.

### Changed — one wire contract, a handshake by range (2026-09)

- **The client↔core contract has one definition** (`protocol/wire`). Every client kept its own copy of the JSON shapes by hand — the TUI declared 28 types again, the VS Code extension mirrored the TUI, the web mirrored the extension — and the core built its notifications as untyped maps, so nothing held the copies together. The names of every method, notification and request, the params and results of the methods, and the payloads of `agent/event` and `exec/output_chunk` are Go structs now: the core answers and notifies with them, the TUI and the CLI import them, and the TypeScript for the extension (`ui/vscode/src/protocol/wire.generated.ts`), the constants for the web page and a JSON Schema are generated from the same source, with a test that fails while they are stale. The 25 types that carry an internal op, a patch, a config or a session snapshot stay in `internal/core`; `docs/PROTOCOL.md` describes them.
- **A client and a core one release apart connect** (ProtocolVersion 24). `initialize` used to compare three numbers for equality, so an extension one commit behind the core could not connect at all — and `tools_version`, which moves with tools no client calls, failed the handshake the same way. The client now names the range of protocol versions it speaks, the core answers with the newest both have, and `tools_version` is informational: the answer carries the core's. The support window is one version. `core.health` reports the range before `initialize`, so the TUI, the extension and the web pick the version to ask for; a core from before v24 names its own version in the refusal, and a client that still speaks it asks for exactly that. The answer also lists the core's capabilities — the methods, notifications and requests it serves — so a client checks for the feature it needs by name.
- **Typed events.** `agent/event` is `wire.AgentEvent` everywhere it is made: the stream events, `mode_route`, the child lifecycle, agent messages, relayed work orders and integration verdicts. Pending ops and usage go out as their structs. Same fields and values as before; a field with no value is absent rather than empty.

### Fixed — the LLM pipeline (2026-09)

- **A stream cut off is an error, not the answer.** An OpenAI-compatible stream that ended without `[DONE]` and an Anthropic stream without `message_stop` were taken as the model's whole answer — half a sentence, or a tool call with its arguments cut short. With neither a terminal event nor a stop reason the stream is now a retryable error, and the agent retries the step even after text has streamed (the client is told the partial answer was dropped). The stop reason travels with every answer (`end`, `max_tokens`, `tool_use`, `filtered`); an answer cut at `max_tokens` is never taken — the lenient JSON repair used to make one parse — and the retry says why. A server that ignores `stream: true` is read as one ordinary completion; its words were dropped.
- **Retries that listen.** 429s wait out the `Retry-After` / `retry-after-ms` the server sends (a request for more than a minute is not waited for inside a step). The Anthropic client now retries overloaded and 5xx answers and has the same stall watchdog as the OpenAI-compatible one. A client marks the error it already retried, and the agent does not retry it again — that made up to nine requests of one step. Compaction runs under the step timeout, and the auto-router under a 30s limit after which the heuristic decides.
- **Anthropic thinking works with tools.** Thinking blocks and their signatures were streamed to the UI and dropped; on any model that thinks — every Claude 5 model does by default — the step after a tool call was a 400. They are kept with the history and sent back unmodified. Claude 4.7 and later reject `{type:"enabled", budget_tokens}` and 4.6 deprecates it: from 4.6 on the client sends `{type:"adaptive"}` and the effort level, and those models get a 32k default `max_tokens`. Images — screenshots, MCP images, `--image` — reach Anthropic as image blocks, and the query text that rode along with them does too.
- **The request log for every provider.** With `provider: anthropic`, `llm_log.jsonl` stayed empty: the logger was reachable only through the concrete OpenAI-compatible client. Callers now ask the client stack (`llm.LoggerOf`, `ContextTokensOf`, `DiscoverLimits`). A model switch at runtime (`runtime.set_model`) no longer drops the log, the fallback provider and the router for the rest of the process.
- **Edits.** The resolver's anchor passes check the lines between their anchors: a search block with a different body between two unique lines replaced that body silently. A wrapped final the schema refused no longer loses its patches. A staged `edit` checks the `file_hash` it is given. A dry run's `grep` searches the staged files as `read` and `edit` see them.
- **Turns.** `session.message` refuses a mode a turn cannot run in, as `agent.run` does. `MaxFinalFailures` trips on a loop of failed finals — a successful read no longer resets it, and refused finals count. `general` and `explore` run as the main agent end without `task_result`.

### Added — a run survives its core (2026-09)

- **`agent.run` keeps a checkpoint and can be resumed** (ProtocolVersion 23). A turn used to live only in memory: a core killed mid-way took every finished task's result and every staged edit with it. Now `.orchestra/runs/<run_id>.checkpoint.json` is rewritten atomically after each step of the top-level agent and each change of its task graph. It holds the history, the turn's staged edits with the disk version each was made against, and the graph. `agent.run {resume: <run_id>|"last"}` — `orchestra apply --resume last` — puts it back: the staged edits return, finished tasks keep their results without running again, interrupted ones start again under the ids their spawner is waiting on, and the agent goes on from its last completed step with a `<resume_notice>` of what came back. A run keeps its own query, mode and `apply`; consent comes only from the resuming request, since a checkpoint is a file in the project. The result carries `run_id`; a failed `orchestra apply` prints the command that resumes it.

### Added — the agent can look at the page you are on (2026-09)

- **`browser.*` act on the Browser view, not on a browser of their own** (ProtocolVersion 21). Until now those ten tools started `npx @playwright/mcp` — a second browser, its own profile, nothing signed in. A turn sent with `browser_panel: true` gets the panel instead: the page the person is actually looking at, with their session. The core reaches it through a server-initiated request (`browser/call`) on the connection that asked for the turn, which is the same rail `question/ask` and `permission/request` ride. Deliberately not an MCP server in the shell and not the devtools port straight from the core: either would let a model drive a logged-in browser with no window open to show what it was doing.
- **What the model is shown** — `snapshot` is the page's accessibility tree, flattened to one line per element with a `[ref]` to address it by, with the text a run is laid out in and the labels a node already carries dropped: Google's home page is 34 lines rather than hundreds. `screenshot` is the page as a PNG. Read-only this far; a ref belongs to the panel that made it and means nothing to any other browser.
- **Three permissions, not one** — looking at the page, acting in it (`allow_browser_drive`: click, type, fill, select, navigate) and running the model's own script in it (`allow_browser_eval`) are asked for separately in the composer's access menu, and script is off even when driving. They gate the panel alone: a browser the core starts for itself is empty and ours, and `--allow-browser` still means all ten tools against it. Both sides check — the core, and the window that owns the browser, which is the half that cannot be talked out of it.
- **A click is a click.** The panel finds the element's box and dispatches a real press where it is, so a page listening for a press, a hover or a focus gets what it is listening for; typing focuses the field and inserts text, then fires `input` and `change` for the frameworks that watch the property. `browser.close` is refused: the view belongs to the person, not to the tools.
- **Edit, reload, look** — `browser.navigate` to the page already open reloads it past the cache and answers once the page says it has loaded, so `browser.screenshot` on the next step shows the edit rather than the old paint or a white frame. It is also the one op that works before there is a page: it opens the Browser view and brings it up, because a browser being driven should be one the person can see.
- **Nothing it does is invisible** — while an op is in flight the stage is outlined in the mode accent (dashed while acting) and the toolbar says whether the agent is looking or acting.
- **A refusal is an answer.** The view being closed, consent taken back mid-turn, or an op above what the turn was granted comes back as the tool's error with the reason in it — never as silence, which would be a tool waiting for the rest of the turn.

### Added — the Browser view, with an element picker and a console (2026-09)

- **A fourth segment beside Chat, Trajectory and Graph** (`ui/web/src/65-browser-panel.js`, `ui/desktop/src-tauri/src/browser.rs`) — a real browser inside the desktop app. The page draws the chrome and leaves a stage empty; what fills it is a child webview the shell keeps over that rectangle (`Window::add_child`, tauri's `unstable` feature). Not an iframe: the sites worth inspecting refuse to be framed. Leaving the view hides the webview rather than closing it, so coming back does not reload the page.
- **The eyedropper** (`ui/desktop/picker.js`) — armed from the toolbar, it highlights what the mouse is over and turns a click into an attachment in the composer: the element's markup and the CSS rules that apply to it, which is what F12 shows. The injected script is handed no token, no core address and no IPC bridge — it shares a world with the page's own scripts, so arming is an `eval` and collecting is a poll, and what comes back is text the user still sends by hand.
- **The address bar is a search box** — anything that is not somewhere to go is looked up with the chosen engine (Google, Bing, DuckDuckGo, Yandex). `localhost:5173` is a host and a port, not a scheme; covered by a test.
- **The browser's own developer tools, docked beside the page** — the `>_` button puts the real Chromium DevTools — the ones behind F12 in Chrome and in Edge, which WebView2 is — in a pane to the right of the stage: Elements with the live DOM, Console, Network, Sources, everything. Not the separate window WebView2 opens by itself, and not a hand-drawn copy of a few of its panes. Their frontend is a page served by the browser process the panel runs in, so it is shown in a webview of ours over the dock's rectangle; the page gives up the width rather than being covered, because both are OS views and nothing drawn here can sit on top of them. They open on the DOM, without Edge's welcome tab and without the picture of the page beside it that a remote target otherwise gets: the page is right there to the left, so that picture only costs width. They are painted in this app's colours, light or dark as the window has it: a painter inside their page reads every colour they define as a token — Chromium's and Edge's own layer over them — and restates it, a grey as our grey of the same depth, the browser's blue as our accent; errors, diffs and syntax keep their colours. Colour only: their type, icons and the arrangement of the panels stay Chromium's. A menu opened over the page no longer takes the page away: it leaves its picture behind for as long as the menu is open, and a menu over the tools leaves the page alone. The line between the two is dragged to share the width, and where it is left is remembered; the panes step aside for the drag, since the mouse belongs to whichever view is under it.
- **The panel has a WebView2 profile of its own**, which is what makes that safe: the tools need a debugging port, a debugging port drives every page of its environment, and the page holding this app's capabilities must not be one of them. What is reachable on it is the site being browsed, from this machine only. Two more things it needs: `--remote-allow-origins` for its own address, or the protocol server answers 403 to the frontend's WebSocket, and the same arguments on every webview of that profile, or WebView2 refuses the second one.
- **Superseded: the page's own developer tools** — the `>_` button opens WebView2's F12 for the page (elements, console, network) in a window of its own; a drawer of ours was a lesser copy. The picker's console tap stays in the page (`drainLog`), for the day a page's log is handed to the model.
- **Popups step over the webview** — the webview is an OS view over the page, so nothing drawn here can appear on top of it; while a menu or the bar's list is open the webview is hidden and comes back untouched when it closes. The stage's rectangle is sent in physical pixels (`devicePixelRatio`), so the display's scaling and the app's own zoom no longer put the webview off its stage.
- **A ⋯ menu** — screenshot of the page or of a dragged area (both land in the composer as PNG), reload past the cache, copy the address, open the page in one of the machine's own browsers (read out of the registry), zoom, the two choices above, and clearing cookies, cache or the site's data. WebView2 has no API for most of these: they are devtools-protocol calls (`browser_cdp`). Clearing the whole profile is deliberately not offered; the three above cover what a page leaves behind.
- **Saved links** — a bookmark menu beside the reload button: the page open now is kept with one
  click and comes back with another. Newest first, one row per address, at most 60, in this
  browser's own storage beside the theme and the language.
- **The bar offers what it knows** — typing into the address bar drops a list under it: the saved
  links first, because they were kept on purpose, then where the panel has been (the last 200
  addresses). Arrows walk it, Enter takes the highlighted row or the typed text, and a query that
  is not an address is offered as a search with the chosen engine.
- **`ORCH_DEBUG_PORT=<port>`** opens WebView2's remote debugging on loopback for the whole shell, so a
  script can drive it the way a person would and look at the result with `PrintWindow` — which is
  how the resize, the menu and the bar's list above were checked. WebView2 runs one browser process
  per user-data folder and refuses a second environment with different arguments, so the panel is
  built with exactly the main window's (`browser::browser_args`); with the flag on only one side its
  controller never came up and the stage stayed dark.
- **Every command is `async`** — a plain Tauri command runs on the main thread and creating a webview waits for that same thread, so the first version deadlocked the window on open.

### Fixed — one parallel step is one step for the breaker; children log their tools (2026-09)

- **A parallel tool batch moves the consecutive-error counter once** — `CircuitBreaker.RecordToolErrorBatch`. Every failed call in a batch used to count as a separate consecutive error, so a Lead that read nine files in one step to see which existed yet (six NotFound) tripped the limit of six on that single step and the run stopped. Each failure is still classified into the log; a batch with any success resets the counter, as a serial success does.
- **The Lead sizes the job before it spawns anything** — `orchestra.txt` now opens the phase machine with a choice: a brief that names its own deliverables and fits a handful of files is declared `phase: execution` with `waivers: [prd, contract]` and goes straight to workers; a new product or a goal it cannot restate in one sentence runs the full `discovery → … → delivery`; unsure asks. The depth of ceremony is the model's call, not a mode the user configures. No runtime change was needed — the quick shape already passes every guard, now held by `TestQuickShape_ExecutionWithWaiversAdmitsAWorker` — but the `prd` / `contract` refusals no longer call them "user waiver", since the Lead grants those itself.
- **`grep` accepts a bare string for `paths` / `exclude_dirs`** — `fs.PathList`; a Lead wrote `"paths": "internal/api"` and the whole search was lost to "cannot unmarshal string into Go struct field". A number is still an error.
- **`acceptance_checks[]` accepts bare command strings** — `AcceptanceCheck.UnmarshalJSON`; a string is a command expected to exit 0. The prompt lists the field without a shape and a 27B Lead wrote `["go build ./..."]`, which refused two whole WorkOrders.
- **Children write tool_call / tool_result to llm_log.jsonl** — `tasks.ChildAgentConfig.AgentLogger`, set by `apply` and core. A worker's LLM requests were logged and nothing it did with the answers.
- **Nested-directory instructions are not the root's twice** — `Runner.discoverInstructions` only credits a directory with a file that is in it; `LazyOrchestraFile` walks up on its own, so a read under `internal/api/` injected the root ORCHESTRA.md under a label naming a file that did not exist, then again under its own.

### Fixed — a 27B Lead can keep its workers alive and its history sendable (2026-09)

- **`agent.child_timeout_s` (default 600)** — the child lifetime and the sync `task` wait when the model omits `timeout_ms` were hard-coded to 120 s. A worker on a local 27B model spends 20-100 s per step, so every worker that read two files before writing one was cancelled mid-write and the Lead respawned it into the same wall: eight children lost in one 50-minute run. `agent.Options.ChildTimeoutMS` carries the value; the `task` / `task_spawn` schemas and `task.txt` say ten minutes.
- **Tool arguments that are not JSON are wrapped on the wire** — `llm.ToolArguments.MarshalJSON` sends `{"_invalid_json": "<text>"}` for arguments that do not parse (a garbled or cut-short tool call). vLLM's Qwen chat template json-loads every historic tool call, so one broken entry made every later request fail with HTTP 400 "Unterminated string" and the run could never recover. `Raw()` still hands the tool the original text, so the model still gets "invalid input".
- **An expired context is not "LLM Endpoint unreachable"** — `llm.IsUnreachableError` returns false for `context.DeadlineExceeded` / `context.Canceled`; a child whose lifetime ran out mid-POST reported the server down while it was idle.

### Fixed — cache counters reach the UI on the streaming path (2026-08)

- **`Agent.emitStepUsage` now fires on the streaming path too** — it was gated on `!canStream`, and core synthesised a `step_usage` notification from `StreamEventDone` instead, rebuilding the payload field by field. That hand-built copy never learned about `cached_prompt_tokens` / `cache_write_tokens`, so the prompt-cache observability added with the cache work was invisible on the path every interactive run takes. The synthesis in `core/agent_events.go` is gone (it would now only duplicate the agent's own event) and `rpcclient.UsageTurnPayload` carries the two counters.
- **Wire-level tests** — `llm/anthropic_wire_test.go` inspects the JSON that actually leaves the Anthropic client (system/tools/rolling cache breakpoints, alternating roles, cache counters through the SSE parser); `tests/e2e_agent/e2e_prompt_cache_wire_test.go` drives a real `OpenAIClient` over httptest for four steps and compares the serialized request prefixes. The second one is what caught the defect above.
- **`TestCompactThresholdRoundTrip`** covers the `0 = auto` / `-1 = disabled` sentinel across Save→Load→Save.

### Changed — family tuning reaches every mode, and children resolve their own (2026-08)

- **Shared family addendum** (`prompt/files/addendum-local.txt`) — family-specific prompts existed only for build (`build-anthropic/gpt/gemini/kimi/local`) and plan, so a worker, verifier or debug run on a local model got the family-neutral text; `build-local.txt`, the most detailed prompt in the set, was lost the moment the agent left build mode. A mode without its own `{mode}-{family}.txt` now gets a short shared addendum appended. Internal single-shot contracts (compaction/title/summary) are excluded — tool discipline does not apply to them.
- **Child agents resolve their prompt family from their own model** — `internal/tasks` never set `PromptFamily` at all, so every subagent used the neutral prompt regardless of the tier model it was running on. Worker, verifier (`worker_verify.go`) and workflow stages (`stageinvoke`) now resolve it.

### Changed — prompts are English throughout (2026-08)

- **20 prompt files translated** — the set was split down the middle: build\*, plan\*, explore, ask, debug, general, architecture, verifier, compaction, summary, title and the reminders were Russian (50-100% Cyrillic) while orchestra, worker, product, documentation, task, todowrite and auto-router were English, so one pipeline (Lead → worker → verifier → compaction) switched language twice. A prompt's language also pulls the model's output with it — Russian comments and commit messages in an English codebase — and Cyrillic costs more tokens on the local tokenizers these prompts target. Markers and placeholders are unchanged (`{{PLAN_PATH}}`, `## VERIFICATION PASSED/FAILED`, `Context Manager`, `{"patches":[]}`). Guarded by `TestPromptFilesAreEnglish`.

### Changed — tool catalog only where the model needs it (2026-08)

- **`<available_tools>` is now family-conditional** (`agent.needsToolCatalog`) — the block restates `tools[]` in prose for models that under-use the schema, and on build mode it is ~5 KB, 2.5× the base prompt, on top of ~32 KB of schemas already on the wire. Anthropic / GPT / Gemini / Kimi skip it (build-mode system prompt 6.7 KB → ~1.9 KB); local and unknown families keep it, as does anything with an unset family.
- **Prompt files no longer point at a block that may be absent** — build-anthropic/gpt/gemini/kimi, build.txt, explore, general and plan referred the model to `<available_tools>`; those that can run with a catalog-free family now say `tools[]`. Guarded by `TestPromptsDoNotReferenceAbsentCatalog` over every mode × family pair.

### Changed — exec consent no longer implies commit/push/PR rights (2026-08)

- **`appendExecTools` split** (`internal/tools/registry.go`) — one `caps.Exec` flag used to advertise `bash` *and* `git.commit/branch/checkout/push`, worktree management and `gh.pr.create` together. Command execution and read-only GitHub queries stay under `appendExecTools`; the repo-mutating set moved to `appendRepoMutatingTools`, which only build, debug, general and the maximal `ListTools` surface use.
- **Subagents lost git-mutating tools** — worker (31 → 22 tools) and verifier (30 → 22). Children share the parent's `tools.Runner` and therefore its working tree, so `git.checkout` in one child switched the branch under its siblings; and verifier's own prompt and reminder say read-only while its schema offered commit and push. Both keep `bash`, `git.diff`/`git.status` and the read-only `gh` queries.

### Fixed — prompt/mode wiring (2026-08)

- **`{{PLAN_PATH}}` no longer leaks to the model** — `buildSystemPrompt` substituted only for `ModePlan` or an explicit `PlanPath`, so architecture mode shipped the literal placeholder while its own reminder showed the resolved path. Substitution now runs for every mode.
- **One mode registry** (`config.builtInAgentModes` → `map[string]ModeKind`) — `product` and `documentation` existed as real modes with their own tool sets and write scopes but were missing from the reserved-name list, so a custom agent or skill could take those names and shadow them. `agent.IsKnownMode` now derives from the same registry instead of a second hardcoded list.
- **Child-only modes are refused top-level with the reason** — `--mode worker|verifier|product|documentation` and the equivalent `agent.run` used to report "unknown agent mode"; they now say the mode runs only as a subagent and list the selectable ones (`config.IsUserSelectableMode`).
- **`.orchestra/system.txt` no longer overrides child-only prompts** — an override written for build mode silently replaced the worker/verifier prompt that carries the WorkOrder + `task_result` contract. Per-mode `.orchestra/system.<mode>.txt` is the supported way to override those.

### Changed — a failed subagent reports what it got done (2026-08)

- **`FormatSubagentFiles` / `FormatSubagentProgress`** (`internal/agent/history/subagent.go`) — the child's history was discarded on failure, so the Lead saw an error string and redid the task from nothing. A failing child's error now carries the files it touched (with the tools used on each), the findings it had, and what it was doing last. The success summary for explore subagents gains the same "Files touched" section.

### Changed — first-step token estimate follows the script of the prompt (2026-08)

- **`detectBytesPerToken`** (`internal/agent/context_estimate.go`) — before the provider reports any usage, bytes-per-token is estimated from the prompt itself: a predominantly non-ASCII prompt (≥30% non-ASCII bytes — Cyrillic, CJK) uses 3 instead of the Latin-shaped default of 4. Applies to step 1 only; `calibrateFromRealPrompt` supersedes it from the first response on, and an explicit `agent.bytes_per_context_token` still wins when it is more pessimistic.

### Changed — the cheap model does the compacting everywhere (2026-08)

- **Child agents, pipeline stages and workflow stages now inherit the compaction client** (`tasks.ChildAgentConfig`, `pipeline.Options`, `stageinvoke.Config`) — only the top-level agent got `llm.router.fast_provider` / `providers.fast`, so every worker, stage and skill run paid the main model to summarise its own transcript. CLI paths share one resolver, `compactionClientFor`, mirroring `Core.compactionClientWithContext`.
- **`llm.ContextTokensFromConfig`** now resolves a model preset and falls back to the static model catalog instead of only reading `extra_body.num_ctx` — a cloud fast-provider reported 0, so the compaction corpus was sized against the *main* model's window and could overflow the smaller model answering it.

### Changed — failed edits explain themselves (2026-08)

- **`nearest` region on StaleContent** (`patch/resolver/nearest.go`) — a search block that matches nothing now comes back with a numbered excerpt of the file text it most resembles (Levenshtein line similarity, ±6/10 lines, ≤1.2 KB), so the model can fix the block instead of re-reading the whole file. Silent when nothing in the file resembles the search.
- **Tool errors keep their structured detail** (`internal/agent/tool_parallel.go`) — `formatToolErrorJSON` dropped `protocol.Error.Data` entirely, so the resolver's nearest-region excerpt and the ambiguous-match line numbers never reached the model. Details are now passed through with per-value clipping.
- **`ApplyErrorCompact`** appends the nearest region to the StaleContent hint on the final-patch path.

### Changed — truncation leaves a visible gap marker (2026-08)

- **`TruncateMessages` no longer drops the middle silently** (`internal/agent/history/history.go`) — it inserts a `[history trimmed: N earlier step(s) …]` user message naming the dropped step count and the files those steps touched, plus an explicit "re-read before editing" instruction. Markers replace each other instead of stacking, and the byte budget reserves room for one.

### Changed — prompt cache: stable prefix + Anthropic breakpoints (2026-08)

- **Volatile context moved behind the history** (`internal/agent/agent_step.go`) — todos, `<working_state>`, turn digests and the mode reminder were rebuilt into the *leading* user message on every step, so the common prefix broke at message #2 and no provider prompt cache could match past the system block. They are now appended after the history, leaving a stable append-only prefix (and landing in the freshest part of the attention window).
- **Anthropic cache breakpoints** (`llm/anthropic.go`) — added `cache_control` on the last tool schema and a rolling breakpoint on the last message before the volatile tail, next to the existing system-block marker. `convertToAnthropic` now folds a trailing user message into the preceding one (the API requires alternating roles).
- **Cache observability** — `TokenUsage.CachedPromptTokens` / `CacheWriteTokens` parsed from Anthropic `cache_read_input_tokens` / `cache_creation_input_tokens` and OpenAI-compatible `prompt_tokens_details.cached_tokens`; both are emitted in the per-step usage event. Previously a cache hit was invisible.
- **Docs** — `docs/architecture/prompt-cache.md`.

### Changed — agent working memory: real context window, later & partial compaction (2026-08)

- **Static model-window catalog** (`llm/model_context.go`, `llm.ResolveModelLimits`) — cloud providers do not report a window through `/v1/models`, so the history budget silently fell back to the flat `limits.context_kb` (128 KB ≈ 30k tokens) even on a 200k-token model. Discovery now falls back to a per-family catalog (Claude, GPT, Gemini, DeepSeek, Grok, Kimi, Mistral, Qwen, Llama…).
- **`apply` resolves the window too** — the direct CLI path never called discovery; only `core` did. Both now go through `llm.ResolveModelLimits`.
- **`compact_threshold_pct: 0` = auto** — the trigger scales with the window (60% under 32k, 75% under 100k, 85% above) instead of a fixed 60%. A positive value still pins it; `-1` disables compaction.
- **Compaction keeps the recent tail verbatim** (`splitHistoryForCompaction`) — it summarises only the older history and carries over the tail (30% of the prompt budget, min `history_prune_keep_recent` tool atoms, capped at half the history). Previously the whole transcript was replaced by a summary plus 2 tool atoms.
- **`history_prune_keep_recent` default 2 → 6**, **`child_max_steps` default 12 → 24** — a worker that reads, edits and then validates its own change ran out of steps mid-task.

### Added — Orchestra Lead token budget, CKG v5, LLM fail-fast (2026-08)

- **Lead tool isolation** — `listToolsOrchestra()` allowlist of **14** tools (orchestration + read-only research + plan write + memory/promote). Worker extras (`edit`, `lsp_*`, `bash`, `task_result`, MCP) are stripped from the Lead schema.
- **Step-1 budget ≤ 8k tokens** — compact Lead schemas, capped lessons (5/dept, ~1000 tok) and playbooks (~1000 tok), CKG subgraph ≤ 1500, no duplicate `<available_tools>` / skills dump on Orchestra Lead.
- **LLM unreachable fail-fast** — `dial tcp` / `connection refused` / `i/o timeout` abort the turn with `LLM Endpoint unreachable at <url>…`; LLM compaction is skipped after infrastructure errors.
- **CKG v5** — multi-hop traversal (`explore` depth/direction), TUI Subagent Bar, `ToolsVersion` **14** handshake.

### Added — Phase 11 (local model stability)

- **Forgiving edit 7-pass** — `patch/resolver`: passes 4–6 (whitespace/escape/trimmed-boundary) + **BlockAnchor** strict (A2); `strategy` in ambiguous errors.
- **`orchestra eval`** — column **RESOLVE** (`resolve_failed` from `llm_log.jsonl`); avg summary line.
- **`permissions.rules` `ask`** — interactive consent for matched tools (edit/write/…) via TUI/IDE `PermissionRequester`.
- **`orchestra auth list` / `orchestra auth set-key`** — provider API key management (E2 lite).
- **`orchestra session list|export|import`** — portable session bundles (`orchestra.session.v1`) for backup/transfer (E1).
- **`orchestra worktree list|add|remove|prune|path`** — orchestra-managed git worktrees under `.orchestra/worktrees/` (E3); agent tools `git.worktree.*`; `orchestra apply --worktree <name>`.
- **Resolver 9-pass forgiving edit** — passes 8–9: `fuzzy-block` (bounded Levenshtein) + `double-anchor` (E4).
- **Grep** — default cap 200 matches, sort by file mtime (newer first).
- **Prompts** — `build-local.txt` / `orchestra.txt`: repo_map → explore before blind grep; Lead delegates broad search to `explore` subagent.
- **Docs** — `docs/architecture/forgiving-edit.md`, Phase 11 section in `ROADMAP.md`, CKG embed ops in `planner-worker.md`.

### Changed — Phase 11 streaming (C5)

- **Core `agent/event` debounce** — `buildAgentOnEvent` batches consecutive `message_delta` / `reasoning_delta` (~30 ms default) before JSON-RPC notify; tool boundaries flush immediately. Env: `ORCH_STREAM_DEBOUNCE_MS` (`0` = disable).

### Added — Attachments & vision (protocol v13)

Multimodal user messages: images (PNG/JPEG/GIF/WebP), SVG, PDF; staging under `.orchestra/attachments/`; RPC `session.message` / `agent.run` param `attachments[]`.

- **`internal/attachments`** — path validation, MIME detection, workspace-safe staging copy.
- **TUI** — `/attach <path>`, chips in user bubble, persist in session v4 `UIMessage.attachments`.
- **VS Code extension** (`ui/vscode/`) — drag-drop / picker, open attachment or diff in workspace editor (not webview), LSP install modal, per-file diff review (↑↓ a x Enter), `@`-mention without webview reload.
- **VS Code Marketplace packaging** — bundled `orchestra` core in `bin/<platform>-<arch>/`; CI workflow `.github/workflows/vscode-vsix.yml` (matrix: win/linux/mac → merge → `.vsix` artifact; optional `VSCE_PAT` publish on tag `vscode-v*`).
- **Session roundtrip** — `llm.Message` JSON unmarshals multimodal `parts` for reload.
- **E2E** — `tests/e2e_real_llm/vision_test.go` (gated by `ORCH_E2E_LLM=1`).

### Changed — Phase 0 stabilization

- **`code.symbols`** — documented three-tier resolution (LSP → tree-sitter when CGO → regex); method vs function kinds in regex fallback; CGO integration test.
- **`orchestra core --http`** — explicitly debug-only in CLI help and stderr notice; stdio remains the supported transport.

### Changed — Phase 2 streaming ✅

- **Always-stream agent path** — `CompleteStream` whenever client implements `Streamer`; `OnEvent` controls UI only (fixes LM Studio tool_calls without dummy callback).
- **Unified `Complete()`** — OpenAI + Anthropic clients drain `CompleteStream`; removed separate non-streaming OpenAI POST from production path.
- **Anthropic streaming** — `ParseAnthropicSSEStream` + `AnthropicClient.CompleteStream`.
- **CLI** — `→ tool` / `← preview` rendering; TTY detection on stdout **or** stderr.
- **Docs** — `docs/architecture/streaming.md` (architecture + operational notes: backpressure, cancel, partial streams).

### Changed — Roadmap / product scope

- **Dropped `orchestra chat` REPL** from scope — multi-turn UX is TUI + VS Code (+ future IDE); `session.*` API remains the contract. ROADMAP Phase 3 rewritten accordingly.

### Changed — Architecture cleanup (pre field-test)

- **Removed `internal/daemon`** — v0.3 HTTP daemon; benchmarks use direct search only.
- **Docs** — new `docs/architecture/paths.md`; updated live paths (`protocol/`, `patch/`, `llm/`); fixed stale OpenCode gap list in `commands-and-modes.md`.
- **CI** — `TestNoLegacyInternalSubmodules` also bans `internal/daemon` imports.

- **Documented complete** — `protocol/`, `patch/`, `llm/` sub-modules + `go.work`; `internal/tools` split; legacy `internal/{protocol,llm,ops,...}` removed.
- **CI** — `TestNoLegacyInternalSubmodules` bans reintroducing deleted import paths.

### Changed — Phase 1 local-model hardening ✅

- **Provider-aware retry limits** — `FillRetryLimits` / `RetryLimitsForProvider`; config `0` = auto (frontier → 1, local → 5). Wired in core, apply, pipeline.
- **`ResolveResponseFormat`** — shared helper; **auto `json_schema` for local providers** unless `supports_json_schema: false`.
- **Prompts** — deprioritize `file.unified_diff` in build-gpt/gemini/kimi; per-family templates via `internal/prompt/files/*-{family}.txt`.
- **Eval harness** — 5 Phase-1 tasks (`rename_func`, `add_func`, `fix_bug`, `add_test`, `refactor`); `ParseLLMLog` metrics; `orchestra eval` RETRIES column + avg summary.

- **`call_dispatch.go`** — table-driven tool dispatch via `toolDispatchTable` + generic `dispatchRunnerTool`.
- **Test colocation** — browser tests moved to `internal/tools/web/browser_test.go`; root duplicates removed.
- **Removed `orchestra daemon` CLI** — `internal/cli/daemon.go` and daemon client discovery in `orchestra search`; `internal/daemon` package kept for in-repo benchmarks only.


`internal/core` split: `runtime_agents.go`, `runtime_llm.go`, `runtime_mcp.go`, `runtime_providers.go`, `runtime_prompt.go`, `runtime_index.go`, `message_attachments.go`. CI adds `vscode-extension` job (`npm ci` + `compile`).

### Changed — Phase 0 module layout (`internal/uimodel`)

Neutral chat DTOs moved to **`internal/uimodel`**. `internal/sessionstore` no longer imports `ui/tui/state`. Layer rules: `docs/architecture/modules.md`.

### Changed — Phase 4 tools subpackages (`internal/tools/*`)

Split tool implementations into subpackages while keeping the registry and public `tools` API at package root:

- **`internal/tools/exec/`** — `Run`, background bash registry, tool defs (`ToolExecRun`, …)
- **`internal/tools/git/`** — git + `gh` CLI tools, tool defs
- **`internal/tools/web/`** — `webfetch`, `websearch`, Playwright browser tools, tool defs
- **`internal/tools/toolslsp/`** — LSP tool implementations + defs (avoids clash with `internal/lsp`)
- **`internal/tools/toolpath/`**, **`internal/tools/toolschema/`** — shared path + JSON-schema helpers
- **`internal/tools/fs/`** — filesystem tools (`Client`, `Overlay`, staging, list/read/write/edit/glob/grep, delete/rename, diff.preview, ast_rename) + tool defs
- Root **`registry.go`** — `ListTools*` / `allToolDefsMap` / parallel flags; delegates to subpackage `Tool*` constructors
- Root **`aliases.go`**, **`*_delegate.go`** — backward-compatible types and `Runner` methods

### Changed — Phase 4b tools nav/session (`internal/tools/nav`, `internal/tools/session`)

- **`internal/tools/nav/`** — explore, symbols, semantic_search, repo_map, CKG admin; tool defs in `nav/registry.go`
- **`internal/tools/session/`** — todo types/validation, memory_*, runtime_query, question; tool defs in `session/registry.go`
- Root **`nav_delegate.go`**, **`session_delegate.go`**; monolith **`registry.go`** delegates tool defs to subpackages

### Changed — Phase 4c tools task subpackage (`internal/tools/task`)

- **`internal/tools/task/`** — subagent tools (`task`, `task_spawn/wait/cancel/result`), plan mode (`plan_enter/exit`), `ToolSkillInvoke`
- Removed root **`path_shim.go`**; skill tests moved to `task/skill_invoke_test.go`

### Changed — Phase 6 tools cleanup (partial)

- Split **`internal/tools/call.go`** → `call_dispatch.go`, `call_decode.go`
- Moved tests: **`git/github_test.go`**, **`web/webfetch_ssrf_test.go`**, **`session/memory_write_test.go`**
- **`internal/daemon/doc.go`** — explicit deprecated package doc


- **`tests/importrules/`** + CI job — enforce layer import direction from `modules.md`
- **`internal/core/session_rpc.go`** — Session JSON-RPC surface extracted from `core.go`
- **`internal/core/core_agent.go`** — `AgentRun`, `ToolCall`, usage/MCP/custom-agent helpers
- **`internal/agent/tool_parallel.go`** — parallel tool batch + JSON error/denial helpers
- **`internal/agent/agent_run.go`**, **`agent_step.go`**, **`agent_prompt.go`** — split from monolith `agent.go`

### Changed — Phase 3 LLM module (`llm/`)

Extracted **`github.com/orchestra/orchestra/llm`** (clients, streaming, catalog, `LLMConfig`/`RouterConfig`/`ModelPreset`, `lmstudio/`). `internal/config` type-aliases LLM types; `ProjectConfig.LLMRegistry()` feeds provider resolution without config↔llm import cycle.

### Changed — Phase 2 patch module (`patch/`)

Extracted **`github.com/orchestra/orchestra/patch`** (`ops`, `patches`, `resolver`, `applier`, `fsutil`, `cache`, `relpath`); depends on `protocol/`; added to `go.work`.

### Changed — Phase 1 wire module (`protocol/`)

Extracted **`github.com/orchestra/orchestra/protocol`** sub-module (`protocol`, `jsonrpc`, `schema`); root **`go.work`**; main module `replace => ./protocol`.

### Added — Skill packs: install/uninstall + per-skill review (2026-05-18)

Third-party skill bundles can be installed from git URLs, HTTP(S) zip/tar archives, or local directories. Installed packs live under `~/.orchestra/packs/<id>/`; `Discover` adds a third tier (project > user > pack) and tags each skill with its `Origin`.

**Security gate** — a skill body becomes a system prompt for a child agent with full tool access. Install therefore prints every skill's metadata + full body and prompts `y/N` per skill. `--yes` bypasses the prompt with a visible warning.

- `internal/packs/` — `ParseSource` (git/http/local), `Fetch` (git clone --depth 1, http archive download with zip + tar/tar.gz support and zip-slip guard, local recursive copy that skips .git and symlinks). Deterministic `Source.ID()` via sanitised name + SHA1 prefix.
- `internal/skills/` — `Skill.Origin` field; `DiscoverFromAll(packsRoot, userDir, projectDir)`; project > user > pack precedence; per-pack duplicate-name check; recursive `*.md` scan inside each pack.
- `orchestra skills install <source> [--yes]` — fetch, validate, per-skill review.
- `orchestra skills uninstall <pack-id>` — `rm -rf` the pack dir.
- `orchestra skills list` now has an `ORIGIN` column (`project` / `user` / `pack:<id>`).
- Out-of-scope follow-ups: `update` (git pull + re-confirm changed skills), version pinning, integrity hashes, signature verification.

### Added — Image input: --image flag + browser.screenshot pipe (2026-05-18)

The agent now accepts images. Two entry points:

1. **CLI: `orchestra apply --image foo.png "what's wrong here?"`** — repeatable flag, supports PNG/JPEG/GIF/WebP, attached to the first user message as multimodal Parts.
2. **`browser.screenshot` pipe** — when the configured LLM is multimodal, the base64 PNG returned by `browser.screenshot` is automatically injected as a `PartImage` in a synthetic follow-up user message, so the model can actually "see" the page on the next step.

- `llm.Message` gains `Parts []ContentPart`; when non-empty, OpenAI-compatible clients serialise the array form (`[{type:"text"}, {type:"image_url"}]`) via a custom `MarshalJSON`. Existing text-only path unchanged.
- `llm.ContentPart{Kind, Text, ImageURL, ImageData, ImageMIME}` — PartImage accepts either a remote/data URI or raw bytes (the client builds the data URI).
- `Message.TextLen()` + `HasImages()` — compaction/truncation count text bytes only; image parts get a fixed 4 KB per-part budget so massive base64 doesn't dominate `estimateMessageSize`.
- `config.LLMConfig.Multimodal bool` — must be set true for image flows to fire; CLI fails fast on `--image` against a text-only LLM.
- `agent.Options.UserImages []llm.ContentPart` + `MultimodalLLM bool` — agent gates both initial-message images and screenshot piping on the flag.
- Anthropic encoding, TUI clipboard paste, and other multimodal tool returns are documented follow-ups.

### Added — Semantic search over CKG (sub-project 4 of CKG roadmap, 2026-05-18)

Long-tail concept search complements text grep and CKG explore. Embed all
function/method/type nodes, then query by natural-language concept:

- `internal/embed/` — OpenAI-compatible embeddings HTTP client (works
  with OpenAI, Ollama, LM Studio, Voyage) + cosine similarity helper.
- `internal/ckg/embed_store.go` — `node_embeddings(node_id, model, dim,
  vector BLOB)` table; `SaveEmbeddings`/`SearchSimilar`/`MissingEmbeddings`
  with brute-force cosine. Schema bumped v3→v4 (drop+recreate as before,
  local cache rebuilds).
- `orchestra ckg embed` (`--rebuild`, `--limit`, `--batch-size`) — reads
  the source range of every indexable node and embeds it in batches.
- `semantic_search {query, top_k, snippet}` tool — embeds the query,
  returns top-K nearest CKG nodes (`fqn`, `kind`, `path`, line range,
  cosine score, optional snippet). Registered only when `embed.model`
  is set in `.orchestra.yml`.
- New config block: `embed: {api_base, api_key, model, dimensions,
  batch_size, timeout_s}`.

Closes CKG runtime roadmap sub-project 4 (Vector DB / semantic search).

### Added — Background bash: run_in_background, bash.output, bash.kill (2026-05-18)

Long-running commands (build, test loops, dev servers, watch processes) no longer block the agent. The existing `bash` tool gains an optional `run_in_background: true` parameter; when set, it returns immediately with a `bg_id` instead of waiting for completion.

- `bash {run_in_background: true, command, args, workdir, timeout_ms}` — spawns under context cancellation, registers in a per-Runner registry, returns `{bg_id, status, command, started}`.
- `bash.output {bg_id, peek}` — returns *new* stdout/stderr since the last poll (per-process cursor), plus current status (`running`/`done`/`killed`/`timed_out`/`error`), exit code when finished, and per-stream truncation flags. `peek: true` reads without advancing the cursor.
- `bash.kill {bg_id}` — terminates the process; no-op (returns current status) when already finished.
- Per-stream buffer cap: 256 KB (truncates oldest content, flagged in response).
- `Runner.Close()` kills every still-running background process — no leaks between runs.
- All three tools gated by `--allow-exec` (same as `bash` itself).
- No protocol/tools version bump: pure additive extension, same `bash` schema with one new optional field.

### Added — Skills follow-ups: user-global, $ARGUMENTS, skill_invoke (2026-05-18)

- `Discover` now scans both `<userHome>/.orchestra/skills/` and `<project>/.orchestra/skills/`; project skills override user skills with the same `name`. Internal: `DiscoverFrom(userDir, projectDir)` is the testable entry point.
- `$ARGUMENTS` in a skill body is replaced with the user query (`--skill` flow) or with the `task` parameter (`skill_invoke` flow). Skills without the marker are unchanged.
- New `skill_invoke` tool: when any skill is discovered, every `apply` run exposes `skill_invoke{skill, task}` to the model and advertises available skills in the system prompt via a `<available_skills>` block. The handler runs a fresh child agent synchronously with the skill's prompt + tool filter + model + provider, returning its result. Child runs with no SubtaskRunner / SkillRunner (no recursion).
- `internal/cli/skill_runner.go` — `cliSkillRunner` implementing `agent.SkillRunner`; resolves per-skill LLM client via `cfg.FindProvider` + `llm.NewClient`, mirroring the `--skill`/`--agent` model/provider override semantics.
- `internal/tools/registry.go` — `ToolSkillInvoke(names)` builds the JSON-Schema with an `enum` of allowed skill names (when supplied), tagged Mutating.
- No ToolsVersion bump: `skill_invoke` is registered dynamically per-run (only when skills exist) and is dispatched in-process — it never crosses the JSON-RPC tools surface.

### Added — Skills loader (2026-05-17)

File-based, discoverable agent skills loaded from `<project>/.orchestra/skills/*.md`. A skill is a Markdown file with a YAML frontmatter header (`name`, `description`, `tools`, `model`, `provider`) and a Markdown body used as the agent system prompt. Skills are the shareable, file-based form of the inline `agents:` block in `.orchestra.yml` — same merge semantics into `agent.Options`.

- `internal/skills/` — `Skill` struct, `Parse(source, r)`, `Load(path)`, `Discover(projectRoot)`, `Find`. Discovery validates required `name` and rejects duplicate names across files.
- `orchestra skills list` — prints discovered skills as a NAME/DESCRIPTION table.
- `orchestra skills show <name>` — prints full metadata + prompt body.
- `orchestra apply --skill <name> "<task>"` — runs apply with the skill's prompt, tool filter, model and provider overrides. Mutually exclusive with `--mode`.
- Tool names in a skill's `tools:` list are validated against the same allow-list used by inline `agents:` (new exported `config.ValidAgentTool`).
- No protocol/tools version bump — skills are a CLI-side loader on top of existing `agent.Options`; the LLM tool surface is unchanged.

See `docs/skills.md`.

### Added — Staging overlay: dry-run write/edit safety (2026-05-15)

До этого `write`/`edit` писали напрямую на диск даже в режиме `--plan-only`, обходя `--apply`-флаг. Теперь в dry-run режиме все записи накапливаются в памяти (overlay) и на диск не попадают.

#### Архитектура (Variant C — full staging)

- **`internal/tools/staging.go`** (новый файл) — `stagedFile`, методы `stageFile`, `stagedContent`, `currentHash`, `StagedOps`, `ApplyPatchesToStaged`, `ClearStaged`, `HasStagedChanges`. `sync.RWMutex` — read-методы используют `RLock`.
- **`internal/tools/runner.go`** — поля `dryRun bool`, `staged map[string]*stagedFile`, `stagedMu sync.RWMutex`; опция `RunnerOptions.DryRun`; метод `SetDryRun`; в `FSRead` — overlay-check перед чтением диска.
- **`internal/tools/write.go`** — dry-run ветка: проверяет `must_not_exist` и `file_hash` в overlay, пишет в `staged`.
- **`internal/tools/edit.go`** — dry-run ветка: читает из overlay или диска, применяет search/replace через `resolver.ApplySearchReplace`, пишет результат в `staged`.
- **`internal/agent/agent.go`** — `StepFinal` разделён на два пути:
  - **DRY-RUN:** `ApplyPatchesToStaged(finalPatches)` → `StagedOps()` → `FSApplyOps(DryRun=true)`. `plan.json` получает `write_atomic` ops с `diskHash`-условиями для stale-detection при `--from-plan`.
  - **APPLY:** старый путь `ResolveExternalPatches` → `FSApplyOps(DryRun=false)`.
- **`internal/cli/apply.go`** — `DryRun: dryRun` передаётся во все три `NewRunner`-вызова (from-plan, via-core, direct).
- **`internal/core/core.go`** — перед каждым `agent.Run`: `SetDryRun(!params.Apply)` + `ClearStaged()`.

#### Что проверяется

- `--plan-only` создаёт `plan.json` с `ops` (не пустой) и НЕ изменяет файлы на диске.
- `--from-plan --apply` применяет план; повторный вызов даёт `StaleContent` без побочных эффектов.
- `TestRealLLMMinimalFlow` и `TestStaleScenario` — оба проходят с реальной моделью.

---

### Added — LSP включён + полное тестовое покрытие инструментов (2026-05-15)

#### LSP (gopls)

- **`.orchestra.yml`** — добавлена секция `lsp.servers` с gopls: `command: ["gopls", "serve"]`, extensions `[".go"]`, `diagnostics_timeout_ms: 5000`. Агент теперь может использовать все 5 LSP-инструментов на реальном gopls.

#### Новые тесты

**`internal/tools/webfetch_test.go`:**
- Пустой URL, неверная схема (`ftp://`)
- SSRF блокировка: `127.0.0.1` (loopback), `10.x` (private A), `192.168.x` (private C), `[::1]` (IPv6 loopback), `169.254.x` (link-local)
- HTML extraction (`extractTextFromHTML`) — script-теги вырезаются, `<title>` извлекается
- `isLikelyHTML` — 6 cases (html/doctype/head/body vs JSON/plain text)

**`internal/tools/lsp_tools_test.go`** (с реальным gopls, skip при `-short`):
- `TestLSP_NoServerConfigured_ReturnsError` — без конфига → "no servers configured"
- `TestLSP_Definition` → возвращает позицию объявления функции `Greet`
- `TestLSP_Hover` → возвращает сигнатуру и doc-комментарий
- `TestLSP_References` → 2 локации (объявление + вызов)
- `TestLSP_Diagnostics_ValidFile` → 0 error-диагностик на корректном файле
- `TestLSP_Diagnostics_BrokenFile` → compiler error на type mismatch
- `TestLSP_Rename` → edits для переименования `Add` → `Sum`

#### Покрытие инструментов после этой сессии

Все инструменты покрыты тестами. Единственный пробел — `question` (интерактивный stdin, тест невозможен без рефакторинга).

---

### Added — Parallel tool execution (2026-05-13)

The agent now executes ParallelSafe tool calls (read-only: `ls`, `read`, `glob`, `grep`, `symbols`, `explore`, `lsp.*`, `todoread`, `task.result`, `runtime.query`, `webfetch`) **concurrently** when the model emits several in a single response. On read-heavy "analyze the project" turns this collapses what used to be 10-20 sequential LLM round-trips into a single batch with a worker-pool fan-out — typically 5-10× speedup.

#### `llm.ToolDef` — declarative concurrency flags

- **`ParallelSafe bool`** — pure reads with no shared-state risk; can run alongside other ParallelSafe tools in one batch.
- **`Mutating bool`** — has observable side effects (file writes, shell commands); always runs one-at-a-time.

Both fields are in-process metadata (`json:"-"`) — the wire format is unchanged.

#### `internal/tools/registry.go` — central classifier

- **`applyParallelFlags(defs []llm.ToolDef) []llm.ToolDef`** — switch keyed on tool name; called by every `ListToolsXXX` constructor. Single source of truth — adding a new tool means one switch update, not edits across every list function.
- Read-only set (ParallelSafe): `ls`, `read`, `glob`, `grep`, `symbols`, `explore`, `todoread`, `task.result`, `runtime.query`, `webfetch`, `lsp.definition`, `lsp.references`, `lsp.hover`, `lsp.diagnostics`.
- Mutating set: `write`, `edit`, `bash`, `todowrite`, `memory_write`, `lsp.rename`, `plan.enter`, `plan.exit`, `task.spawn`, `task.wait`, `task.cancel`, `question`.

#### `internal/agent/types.go` — `Step.Tools`

- **`Step.Tools []ToolCall`** — parallel batch slot. Populated by `NormalizeLLMWithDefs` only when the response carries ≥2 calls **and** every one is ParallelSafe.
- **`Step.Tool *ToolCall`** — preserved for the legacy single-tool serial path; also used as fallback when a batch mixes read-only with mutating (we execute the first call and drop the rest).
- **`ToolCall.ID string`** — now propagated through the type so per-tool replies use the original `tool_call_id`.

#### `internal/agent/step_adapter.go`

- **`NormalizeLLMWithDefs(v, resp, defs []llm.ToolDef)`** — new flag-aware variant. Picks parallel-batch path when `allParallelSafe(calls, defs)` holds, else falls back to first-tool-only.
- **`NormalizeLLM`** — thin wrapper for callers that don't have a tool definition slice.
- **`allParallelSafe(calls, defs)`** — defensive default (unknown tool ⇒ NOT parallel-safe) so MCP/plugin tools never get raced unintentionally.

#### `internal/agent/agent.go` — `runParallelToolBatch`

- Worker pool capped by **`parallelBatchWorkerLimit = 16`** (`chan struct{}` semaphore).
- **PreTool hooks run SERIALLY** before the parallel fan-out. Most hooks aren't reentrant (shared log file, slow subprocess startup); 16 concurrent `powershell -Command Add-Content` invocations would file-lock against each other and time out at the 5 s hook timeout. Serial hooks + parallel tools keeps correctness while still capturing the I/O speedup that actually matters.
- Results collected by index → tool replies are stitched into history in the same order as the assistant message's `tool_calls`, satisfying the OpenAI contract.

#### `internal/agent/agent.go` — serial-fallback orphan cleanup

When the model emits a mixed batch (e.g. `[read, read, edit]`), `NormalizeLLM` keeps only the first call. The SSE parser already surfaced `tool_call_start` for every call, so the TUI would have stranded "running" blocks for the dropped extras. The agent emits synthetic `tool_call_completed` events with a `"skipped: …"` prefix for those orphans (see `ToolBlockSkipped` below).

#### `internal/llm/stream.go` — full tool-call surfacing

- Removed `primaryToolIdx` suppression that hid all but the first parallel `tool_call`. The stream now emits `tool_call_start`/`tool_call_delta` for every call so the TUI can render the full batch.
- Added **`reasoning_content` / `thinking_content` field parsing** for reasoning models (Qwen3, DeepSeek-R1 via LM Studio). When present, the parser wraps these chunks in synthetic `<think>…</think>` tags and feeds them into the same `MessageDelta` channel the TUI's `ReasoningSplitter` already understands — no new event kind needed.
- Added `ORCH_STREAM_DEBUG=path/to/file` env-flag SSE-tap for diagnosing what providers actually send.

#### Prompt updates (`internal/prompt/files/build*.txt`)

- All six build-mode prompts (`build.txt`, `build-local.txt`, `build-anthropic.txt`, `build-gemini.txt`, `build-gpt.txt`, `build-kimi.txt`) rewritten: **explicit encouragement of multi-call batches** for independent reads, with the rule "mutating (write/edit/bash) — strictly one per step, don't mix with other tools in the same batch". Replaces the old "не более одного tool call за шаг" wording that prevented the model from using the new parallel path.

### Changed — TUI: visual polish & UX (2026-05-12 / 2026-05-13)

#### Tool rendering (`ui/tui/view/`)

- **`renderBlockTool`** — removed `BackgroundSecondary` fill from completed exec/write tool panels. Now a plain left `┃` thick-border in `TextMuted` with no panel chrome. Body lines truncated to 20 (was 50).
- **`renderBlockTool`** — title is `<icon> <preview>`, not `# <preview>`.
- **`isBlockStyleTool(tb, streaming)`** — stricter: only `exec.run`, `fs.write`, `file.write_atomic` ever get block style; only when not streaming and not currently running. `read`/`list`/`search`/`symbols`/`glob` stay inline forever — their preview already carries a useful summary (`(N entries)`, `(N matches)`).
- **`renderToolGroup`** — collapsed view shows the **inline per-tool list** plus a compact muted footer (`└ N toolcalls · 7.0s · 1 failed · 2 skipped`); the "Build Task — query" header removed (the user's request panel above already shows the query).
- **`renderInlineTool`** — when `tb.Status == ToolBlockSkipped`, the label renders muted + `Faint` + `Strikethrough` so the user immediately recognizes "intentionally not executed" vs "errored".
- **`renderReasoning`** — wraps the "Thinking: …" block in a muted thick `┃` left-border (no fill) matching the user-message panel style.
- **Icon set unified** (`toolIcon`) — every tool's icon is a single-width single-rune from the same stylistic family. Glyph map: `→` read, `≡` list, `←` write, `✱` grep, `✦` glob (new), `◈` symbols, `$` exec, `▣` task, `•` unknown (was `⚙`). Added Claude-Code aliases to `toolKind` (`Read`, `Write`, `Edit`, `MultiEdit`, `Glob`, `LS`, `TodoWrite`).

#### Render cache (`ui/tui/view/render_cache.go`)

- **`renderCache.delete(key int64)`** — new method. `Chat.ExpandTurn` now invalidates the cached entry for that turn so Ctrl+T actually re-renders with the new expand state. Before this fix, Ctrl+T on a non-last completed assistant message was a visual no-op because the cache returned the old un-expanded render.
- **`Chat.SetMessages`** — expanded turns are never cached. Previously the cache would store an expanded render then return it after the user collapsed.

#### Streaming cursor removed (`view/message_assistant.go`)

- Dropped the `▋` cursor appended to the last assistant token while streaming. With `cursorBlink` toggling every ~500 ms, the cursor would alternately push text past the wrap point and back, causing visible screen jitter on every blink. The status bar's animated busy block now signals "agent is working" without reflowing chat content.

#### Text-from-non-final-step truncation (`app_rpc.go`)

- **`stepTextLen int`** field on `App` tracks the assistant text length at the start of each LLM step. On `EventStepDone(reason != "final")` the assistant message's `Text` is truncated back to `stepTextLen`, dropping pre-tool chatter and invalid-retry scratch output. Previously, when the model said "let me check that" then made a tool call then said "actually here's the answer", both texts ended up concatenated.
- Critical ordering fix: `stepTextLen` is updated in `EventStepDone` **after** truncation, not in `EventDone` (which fires earlier in the stream lifecycle).

#### Status bar redesign (`view/statusbar.go`)

- Two-row layout: top row is a blank gap (visual breathing room from the input box), bottom row is the actual status content.
- Left side reserved for live agent state — info parts (project, tokens, ctx) when idle, **OpenCode-style busy block** (`⠋ ▰▱▱ Read internal/agent/agent.go`) when `agentBusy`. Three accent glyphs cycle in/out with `spinFrame % 3` for a moving-block animation.
- Right side now hosts the context-sensitive hint ("Ctrl+K commands", "Esc cancel", …) — previously these took over the entire bar.
- **`SetActiveTool(name, path string)`** — `app_rpc.go` calls this on `EventToolCallStart`/`EventToolCallDelta` and clears it on `EventToolCallCompleted` / `EventStepDone`.

#### Chat area gutter (`app_view.go`)

- New `chatVerticalPad = 1` constant — 1-row blank gutter above and below the chat viewport so the first message doesn't kiss the top edge and the last message has breathing room from the input box. `layout()` subtracts `2*chatVerticalPad` from `chatHeight` so the input box doesn't get pushed off-screen.

#### Mouse wheel scroll (`ui/tui/app.go`)

- `tea.NewProgram` now starts with `tea.WithMouseCellMotion()`. The `MouseMsg` handler was already wired (`ScrollUp(3)` / `ScrollDown(3)` on wheel-up/down), it just never received events because the program wasn't subscribed to mouse motion.

### Added — Session `ToolBlockSkipped` status

- **`state.ToolBlockSkipped ToolBlockStatus = "skipped"`** — distinct from `Failed`. Set when `tool_call_completed.content` starts with `"skipped: "` (the prefix the agent uses for serial-fallback orphan extras). The TUI renders these muted + strikethrough so the user distinguishes "intentionally not executed" from "errored out".
- Removed the legacy auto-expand logic in `Session.UpdateToolBlock` that set `Expanded = true` on any tool whose result had ≤10 lines. With the new compact inline list as the default view, auto-expanding short results just put noise back in the chat.
- New helpers: `Session.TruncateAssistantText(n)`, `Session.AssistantTextLen()`, `Session.FindToolBlock(id)`, `renderCache.delete(key)`.

---

### Added — Sub-project G: Native LSP integration

#### New package `internal/lsp`

- **`framing.go`** — Content-Length framing: `ReadMessage(r *bufio.Reader) ([]byte, error)` and `WriteMessage(w io.Writer, body []byte) error`.
- **`protocol.go`** — LSP wire types: `Position`, `Range`, `Location`, `LocationLink`, `Diagnostic`, `TextEdit`, `WorkspaceEdit`, `MarkupContent`, `DiagnosticSeverity` (1–4 with `String()`).
- **`positions.go`** — Coordinate helpers: `PathToURI`, `URIToPath`, `ToolPosition` (1-based), `ToLSP`/`ToolPositionFrom` with UTF-16↔byte offset conversion.
- **`client.go`** — `Client` — persistent LSP subprocess client over stdio JSON-RPC 2.0. Methods: `Start`, `StartFromConn`, `Request`, `Notify`, `DidOpen/DidChange/DidClose`, `Close`. `readLoop` routes responses to pending channels and notifications to `notifyCh`.
- **`diagnostics.go`** — `DiagnosticsCache` — push-based diagnostics store. `Update/Get` for cached reads; `WaitForUpdate(ctx, uri)` channel-per-waiter pattern for async `publishDiagnostics` notifications.
- **`manager.go`** — `Manager` — multi-server routing by file extension. Inline `LSPConfig`/`LSPServerConfig` (no import cycle). Methods: `Definition`, `References`, `Hover`, `GetDiagnostics`, `Rename`, `SyncAndDiagnose`. Returns `ToolLocation`, `ToolDiagnostic`, `ProposedEdit` output types. Graceful degradation if no server handles the file.

#### New package `internal/lsp/lsptest`

- **`server.go`** — `Server` — in-process mock LSP server for tests. `New(conn)` / `NewConn()`, `SetHandler(method, fn)`, `PushDiagnostics(uri, diags)`. Auto-handles `initialize` (returns `utf-8` posEncoding), `shutdown`, `exit`.

#### New tools (5 LSP tools)

- **`lsp.definition`** — jump to definition via LSP.
- **`lsp.references`** — find all references via LSP.
- **`lsp.hover`** — hover documentation/type via LSP.
- **`lsp.diagnostics`** — get compiler/linter diagnostics for a file via LSP.
- **`lsp.rename`** — project-wide rename; returns `[]ProposedEdit` for the agent to apply via `fs.edit`/`fs.write`.

Added to: `listToolsBuild` (all 5), `listToolsPlan` / `listToolsExplore` (4, no rename), `listToolsGeneral` (all 5), `ListTools` base, `allToolDefsMap`. `ListToolsForChild` unchanged.

#### Auto-diagnostics on write/edit

- **`FSWriteResponse.Diagnostics []lsp.ToolDiagnostic`** — populated (when LSP is configured) by `SyncAndDiagnose` after every successful `fs.write`.
- **`FSEditResponse.Diagnostics []lsp.ToolDiagnostic`** — same for `fs.edit`. Gives the agent immediate error feedback without an extra tool call.

#### Config (`internal/config/config.go`)

- **`LSPServerConfig`** — `language`, `extensions`, `command`, `env`, `disabled`, `init_options`.
- **`LSPConfig`** — `enabled`, `servers`, `diagnostics_timeout_ms`.
- **`LSP LSPConfig`** field added to `ProjectConfig`.
- 5 LSP tool names added to `validAgentToolNames`.

#### Protocol bump

- `ToolsVersion` **4 → 5**: 5 new LSP tools + `diagnostics` field on write/edit responses.

#### Init template

- `orchestra init` now appends a commented-out `lsp:` block with gopls, typescript-language-server, pylsp, rust-analyzer examples.

### Added — Sub-project D: Custom agents in `.orchestra.yml`

#### Config (`internal/config/config.go`)

- **`AgentDefinition`** struct — `name`, `system_prompt`, `tools []string`, `model` per agent.
- **`agents:`** field on `ProjectConfig`; validated at `config.Load` time via `validateAgents()`:
  - empty name → error; collision with built-in mode name → error; duplicate names → error.
  - `tools: []` (explicit empty) → error ("omit to inherit"); `tools: null` → inherit full build toolset.
  - unknown tool name → error (guards against typos without import cycle).
- **`FindAgent(name) *AgentDefinition`** — O(n) lookup.
- **`IsBuiltInMode(name) bool`** — public predicate over the reserved-names map.

#### Tools registry (`internal/tools/registry.go`)

- **`ResolveToolNames(names []string) ([]llm.ToolDef, error)`** — maps short tool names to `llm.ToolDef` slices; returns error on unknown name.

#### Agent (`internal/agent/agent.go`)

- **`Options.SystemPromptOverride string`** — when non-empty, replaces the built-in mode system prompt before `.orchestra/system.txt` override.

#### Core (`internal/core/core.go`)

- **`AgentRunParams.Mode` / `SessionMessageParams.Mode`** — new optional field; enables custom agent by name on the JSON-RPC path.
- **`resolveCustomAgentOpts`** helper — centralises model override + tool resolution + MCP auto-append for both `AgentRun` and `SessionMessage`.
- Unknown `Mode` → `InvalidLLMOutput` protocol error.

#### CLI (`internal/cli/apply.go`)

- `--mode X` validation: unknown mode that is neither built-in nor in `agents:` → early error with helpful message.
- Direct mode: custom agent system_prompt + tool override + model override wired in.
- `--via-core` path: `Mode` forwarded in `agent.run` params.

#### Protocol bump

- `ProtocolVersion` **1 → 2**: `mode` field added to `agent.run` and `session.message` params (additive, `omitempty`).

#### Init template (`internal/cli/init.go`)

- `.orchestra.yml` generated by `orchestra init` now includes a commented-out advisor example in `agents:`.

### Added — Sub-project E: Permission ruleset per tool + glob

#### `permissions:` config block (`internal/config/config.go`, `internal/agent/permissions.go`)

- **`PermissionRule`** — ordered per-tool rule: `tool` (name or `*`), `pattern` (glob against subject), `action` (`allow` | `deny`).
- **`PermissionsConfig`** — list of rules, added as `permissions:` to `ProjectConfig`.
- **Subject table**: `bash` → command string; `webfetch` → URL; `write/edit/read/ls/grep/symbols` → file path; `glob` → glob pattern; `explore` → symbol name.
- **Glob semantics**: file-path subjects use `path.Match` (`*` does not cross `/`); non-path subjects (bash, webfetch, explore) use a simple wildcard where `*` matches any sequence including `/`.
- **First-match-wins** evaluation order (like iptables): rules are evaluated in order; the first matching rule's action wins.
- **`allow` → bypasses `--allow-exec` / `--allow-web` gates for that specific call only** — does not mutate `agent.Options`.
- **`deny` → always TOOL_DENIED**, regardless of `--allow-exec` / `--allow-web`.
- **No rules → no change** in behavior (existing consent gates are unchanged).
- Propagated through `apply.go`, `core.go`, `pipeline.go` (all three execution modes).

Example config:
```yaml
permissions:
  rules:
    - tool: bash
      pattern: "go test *"
      action: allow
    - tool: bash
      action: deny
    - tool: write
      pattern: "*.go"
      action: allow
    - tool: write
      action: deny
```

### Added — Sub-projects C+G: Compaction agent & Memory tool

#### Memory tool (`internal/tools/memory_write.go`)

- **`memory_write` tool** — агент записывает факты в `.orchestra/memory/agent.md` с ISO-timestamp. Файл создаётся автоматически; записи аппендятся.
- **`LoadProjectMemory` — аддитивный режим** — теперь читает ВСЕ три источника (ORCHESTRA.md + `.orchestra/memory/*.md` + `~/.orchestra/memory.md`) и конкатенирует их (ранее первый непустой выигрывал). Лимит поднят с 2 KB до 8 KB.
- `memory_write` добавлен в `ListTools`, `listToolsBuild`, `listToolsGeneral`.

#### Compaction agent (`internal/agent/compact.go`)

- **`historyBytes(history)`** — подсчёт размера истории в байтах (content + tool call args).
- **`compactHistory(ctx, userQuery, history)`** — вызывает LLM в режиме `ModeCompaction` (`compaction.txt` промпт, до 600 слов), сжимает историю в один `user`-message. Сбой — non-fatal (fallback на truncation).
- **`CompactThresholdPct int`** добавлен в `agent.Options` и `config.AgentConfig` (`compact_threshold_pct`). 0 = выключено, рекомендуется 70.
- Триггер срабатывает **только в начале итерации цикла** (история в консистентном состоянии — нет orphan tool_calls без tool_results).
- `CompactThresholdPct` пробрасывается через `cli/apply.go`, `internal/core/core.go`, `internal/pipeline/pipeline.go`.

### Added — Sub-project F: WebFetch tool

#### `webfetch` (`internal/tools/webfetch.go`)

- **`webfetch` tool** — HTTP GET любого `http://` или `https://` URL; возвращает `{url, title, content, truncated}`.
- **SSRF-защита** — custom `DialContext` резолвит DNS сам и блокирует private, loopback, link-local, multicast и unspecified адреса перед установкой соединения; raw IP-литералы проверяются напрямую.
- **HTML → текст** — `golang.org/x/net/html` парсит DOM; пропускаются `<script>`, `<style>`, `<noscript>`, `<iframe>`, `<svg>`, `<canvas>`; `<title>` извлекается отдельно.
- **Consent-гейт** — `--allow-web` CLI-флаг (зеркалит `--allow-exec`); дефолт `web.confirm: true`; отключается через `web.confirm: false` в `.orchestra.yml`.
- **Лимиты** — `web.fetch_timeout_s` (дефолт 30 с), `web.max_content_bytes` (дефолт 512 КБ); оба настраиваемы в конфиге.
- **`WebConfig`** добавлен в `internal/config/config.go`.
- **`AllowWeb bool`** добавлен в `agent.Options`; защитный check в агент-луп аналогичен bash/AllowExec.
- **`golang.org/x/net v0.53.0`** добавлен в go.mod.

### Added — Post Phase 9: Prompt pipeline, tool aliases, line numbers, forgiving resolver

#### Prompt pipeline (`internal/prompt/`)

- **go:embed промпты** — все промпты перенесены в `internal/prompt/files/*.txt` и встраиваются через `//go:embed files/*.txt`; никаких захардкоженных строк в Go-коде.
- **Маршрутизация по семейству модели** — `BuildSystemPromptForMode(mode, family)` ищет `{mode}-{family}.txt → {mode}.txt → build.txt`; `DetectPromptFamily(modelName)` автоматически определяет семейство.
- **Поддерживаемые семейства:** `anthropic`, `gpt`, `gemini`, `kimi` (Moonshot), `local` (qwen/llama/mistral/deepseek/phi).
- **7 режимов агента** — добавлены константы `ModeGeneral`, `ModeCompaction`, `ModeTitle`, `ModeSummary` к уже существующим `ModeBuild`, `ModePlan`, `ModeExplore`; промпты для каждого встроены через embed.
- **Max-steps reminder** — при достижении 2/3 лимита шагов в историю инжектируется синтетическое `role: assistant` сообщение из `max-steps.txt`, предотвращающее расходование последних шагов на исследование.
- **Lazy ORCHESTRA.md discovery** — `Runner.discoverInstructions` обходит от директории читаемого файла до `workspaceRoot` и инжектирует `<system-reminder>` в ответ `fs.read`; `seenInstructionDirs sync.Map` исключает повторы в рамках сессии.
- **Workspace system prompt override** — `.orchestra/system.txt` полностью заменяет встроенный системный промпт; `LoadSystemOverride(workspaceRoot)` читается в начале каждого шага.
- **Промпты разделены по файлам** — `system.go`, `family.go`, `reminders.go`, `snapshot.go`, `user.go` вместо монолитного `agent_prompt.go`.

#### Anthropic prompt caching (`internal/llm/anthropic.go`)

- Системный промпт оборачивается в `[]anthropicSystemBlock` с `cache_control: {type:"ephemeral"}`.
- Заголовок `anthropic-beta: prompt-caching-2024-07-31` добавлен к каждому запросу.
- Экономия: кэш-запись стоит ~25% дороже, но кэш-чтение экономит ~90% токенов; на сессии из 24 шагов это окупается со шага 2.

#### Tool aliases / short names (`internal/tools/registry.go`)

- Переименованы tool-имена, видимые LLM, в соответствии с конвенцией OpenCode:
  `fs.list` → `ls`, `fs.read` → `read`, `fs.glob` → `glob`, `fs.write` → `write`, `fs.edit` → `edit`, `search.text` → `grep`, `code.symbols` → `symbols`, `explore_codebase` → `explore`, `exec.run` → `bash`.
- `task.spawn/wait/cancel/result` → `task_spawn/wait/cancel/result`.
- `ToolsVersion` bumped `3 → 4`.

#### fs.read line numbers (`internal/tools/fs_read.go`)

- Каждая строка возвращается с префиксом `N: ` (例: `1: package main`).
- Модель видит номера строк для точных ссылок в `edit`; сами префиксы не входят в файл.
- `ToolsVersion` bumped `2 → 3`.

#### Forgiving resolver (`internal/resolver/`)

- При `StaleContent` резолвер делает второй проход с `lineTrimmedFind` (игнорирует хвостовые пробелы) перед тем как вернуть ошибку модели.
- **Pass 3 — IndentationFlexible**: третий проход `indentFlexibleFind` нормализует ведущие отступы (табы → 4 пробела), закрывая разрыв когда файл использует `\t`, а LLM прислал пробелы или наоборот.
- **Защита от ложных срабатываний**: совпадение принимается только если начинается на границе строки (`absJ==0 || normHay[absJ-1]=='\n'`), что не даёт 4-пробельной игле матчиться внутри 8-пробельной строки.
- Сокращает число «рибаундов» к LLM при незначительных расхождениях форматирования, сохраняя `file_hash`-гарантию.

#### Прочие изменения

- **`.gitignore`** — паттерн `orchestra` заменён на `/orchestra` и `/orchestra.exe`, чтобы директория `cmd/orchestra/` не исключалась из git.
- **`cmd/orchestra/main.go`** добавлен в tracking (ранее не коммитился из-за неверного gitignore).
- Удалены легаси-пакеты: `internal/applier`, `internal/parser`, пустые переходные пакеты, `testdata/`, `.eval_test/`.

### Added — Phase 9: Eval harness & provider support

- **Anthropic provider** (`internal/llm/anthropic.go`) — full OpenAI↔Anthropic message conversion; system prompt extracted separately; consecutive `role:tool` messages grouped into a single `tool_result` user message per API requirements; provider selected via `cfg.LLM.Provider = "anthropic"`.
- **Eval harness** (`tests/eval/`) — YAML task definitions, isolated temp workspaces, file-based checks (`file_exists`, `file_not_exists`, `file_contains`, `file_not_contains`), `LoadTasks()`, `Runner.RunTask()`.
- **`orchestra eval [tasks-dir]`** CLI command — runs eval tasks against the configured LLM, tab-formatted pass/fail report.
- Example eval tasks: `tests/eval/tasks/rename_func.yaml`, `add_func.yaml`.

### Added — Phase 8: MCP bridge

- **`internal/mcp/client.go`** — stdio subprocess JSON-RPC 2.0 MCP client; async pending map with channels; `Start()` → initialize handshake → `tools/list`.
- **`internal/mcp/manager.go`** — multi-server manager; `ListToolDefs()` prefixes tools as `mcp:<server>:<tool>`; `Call()` routes via server name; non-fatal per-server startup errors.
- `MCPCaller` interface on `tools.Runner`; routing via `strings.HasPrefix(name, "mcp:")` in `tools/call.go`.
- `MCPConfig` in config (servers with `command`, `env`, `disabled`).
- MCP tools appear as `ExtraTools` in `agent.Options`; `Core.mcpManager` started in `New()`, stopped in `Close()`.

### Added — Phase 7: Project memory

- **`internal/prompt/memory.go`** — `LoadProjectMemory(workspaceRoot, maxBytes)` reads from `ORCHESTRA.md` → `.orchestra/memory/*.md` (sorted, concatenated) → `~/.orchestra/memory.md`; caps at `maxBytes`; wraps in `<project_memory>` block.
- Memory automatically injected into the system prompt at each agent step.

### Added — Phase 6: Hooks

- **`internal/hooks/hooks.go`** — `Runner` executes pre/post tool call shell commands as subprocesses; `RunPreTool` non-zero exit → `TOOL_DENIED`; `RunPostTool` non-zero exit → warning log only (never blocks).
- `HooksConfig` in config (`enabled`, `pre_tool`, `post_tool`, `timeout_ms`).
- `HooksRunner` interface in `agent.Options`; nil-safe assignment in `core.go` prevents non-nil interface with nil pointer.
- Env vars set for hook scripts: `ORCH_TOOL_NAME`, `ORCH_TOOL_INPUT`, `ORCH_WORKSPACE_ROOT`.

### Added — Phase 5: Subagents

- **`internal/tasks/tasks.go`** — `TaskRunner` implements `agent.SubtaskRunner`; `Spawn()` starts child agent in a goroutine with optional timeout; `Wait()` blocks until done or times out; `Cancel()` cancels the child context.
- Child agents run with a read-only tool set (`ListToolsForChild`: `fs.list/read/glob`, `search.text`, `code.symbols`, `task.result`) and `SubtaskRunner: nil` to prevent recursive spawning.
- `task.result` tool — child calls it to return a string; parent agent intercepts and exits the loop with `Result.SubtaskResult`.
- `task.spawn / task.wait / task.cancel` tool definitions in `internal/tools/registry.go`.
- `ToolsVersion` bumped to `2` in `internal/protocol/version.go`.

### Added — New tools

- **`fs.write`** (`internal/tools/fs_write.go`) — atomic file write with optional backup.
- **`fs.edit`** (`internal/tools/fs_edit.go`) — search-and-replace within a file.
- **`fs.glob`** (`internal/tools/fs_glob.go`) — glob pattern file listing.
- **`todo.read / todo.write`** (`internal/tools/todo.go`) — in-process session task list (no filesystem).

### Added — Phase 3: Session API

- `internal/core/session/` — session state: history, todos, last result.
- Stateless `Agent.Run` — takes and returns `[]llm.Message` history slice; Core owns session.
- `OnEvent` callback for streaming events; `AgentLogger` writes `tool_call/tool_result` to `llm_log.jsonl`.

### Added — Phases 1–2: Streaming & grammar

- SSE stream parser, `StreamAccumulator` for tool call assembly across chunks.
- Grammar-constrained sampling (`ResponseFormat`); retry/circuit-breaker config; prompt families.

### Added — Phase 0: vNext core

- JSON-RPC 2.0 over stdio (`internal/jsonrpc`); `orchestra core --workspace-root .` server.
- `Core` + `RPCHandler` (`internal/core`): `initialize`, `agent.run`, `tool.call`, `core.health`.
- `internal/resolver` — `ExternalPatch` → `InternalOp` conversion; `file_hash` consistency checks.
- `internal/patches`, `internal/ops` — two-layer patch model.
- `orchestra daemon` — legacy v0.3 HTTP daemon (loopback-only, for backwards compatibility).

### Changed

- `ToolsVersion` → `2` (was `1`) due to new tool additions.
- Config: added `mcp`, `hooks`, `tasks` sections; `llm.provider` field.
- All disk writes go through atomic temp-file → fsync → rename.

### Tests

- New test packages for all vNext additions:
  - `internal/hooks` — pre/post subprocess, env vars, timeout, nil runner.
  - `internal/prompt` — all 3 memory sources, priority, truncation.
  - `internal/llm` — Anthropic conversion (system extraction, tool_result grouping, schema defaults).
  - `internal/mcp` — tool name parsing, nil-safe Manager, invalid routes.
  - `internal/tasks` — Spawn/Wait/Cancel lifecycle, mock LLM with `task.result`.
  - `tests/eval` — all check types, `LoadTasks`, `RunTask` with mock agent.

---

## [0.2.0] — Initial release

- v0.2 architecture: `pkg/cli`, `internal/context` builder, `internal/gitutil`, plan/apply pipeline.
- `orchestra apply`, `orchestra search`, `orchestra init`.
- OpenAI-compatible LLM client.
- Search with exclusion rules, diff-based apply with backup.
