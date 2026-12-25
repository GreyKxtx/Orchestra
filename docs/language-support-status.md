# Language Support Status

Two independent subsystems: **CKG** (code graph / parser) and **OTel Instrumentation** (`orchestra init --instrument`).

---

## CKG — Code Knowledge Graph

| Language | tree-sitter | FQN | containers | defs | imports | calls | complexity |
|----------|-------------|-----|------------|------|---------|-------|------------|
| Go | ✅ | ✅ | ✅ (via parseGoFile) | ✅ | ✅ | ✅ | ✅ |
| TypeScript / TSX | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| JavaScript / JSX | ✅ | ✅ (shared with TS) | ✅ | ✅ | ✅ | ✅ | ❌ |
| Python | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| Rust | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| Java | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ❌ |
| C | ✅ | ✅ | ✅ (struct/union/enum) | ✅ | ✅ (#include) | ✅ | ✅ |
| C++ | ✅ | ✅ | ✅ (class/struct/enum) | ✅ | ✅ (#include) | ✅ | ✅ |
| C# | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Kotlin | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Scala | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Ruby | ✅ | ✅ | ✅ (class/module) | ✅ | ❌ (no import syntax) | ✅ | ✅ |
| PHP | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| Elixir | ✅ | ✅ | ✅ (defmodule) | ✅ (def/defp) | ✅ (alias/import/use/require) | ✅ | ✅ |
| Swift | ✅ | ✅ | ✅ (class/struct/protocol/enum/extension) | ✅ | ✅ | ✅ | ✅ |

**Notes:**
- Go has a dedicated parser (`parseGoFile`) with full type/interface/struct/method support
- All other supported languages use the generic tree-sitter pipeline (`parseGenericFile`)
- C/C++ FQN uses file-relative path as prefix (e.g. `src/main.c::func`)
- C# / Kotlin / Scala / PHP FQN uses dotted namespace (e.g. `com.example.ClassName.method`)
- Ruby / Elixir FQN uses file-relative path or module name
- Complexity scoring (`countComplexity`) is available for all supported languages
- Parsing is bounded (`internal/treeparse`): a text of more than 1 MB, a tree deeper than 5,000 levels, a text that can be read in too many ways or keeps too many strings open, and a parse of more than ten seconds are refused; so is a file whose symbols take more than ten seconds or more than 32 MB to read out, all parts of a page and the full names its relations point at counted (its syntax is still checked). A text waits for its place among the parses for thirty seconds; one that got none was not tried, is not remembered, and is unknown like the others. The graph keeps what it had of such a file and goes on with the others; an answer from the graph names it; the syntax check says that it was not checked. A refusal for time is tried again with the same text, after a pause that doubles each time. A graph pass saves what it has read whenever that reaches 64 MB, and links the calls once at the end; one that ends before that is completed by the next pass, and until then answers from the graph say that it has only a part. The edited files a turn's view of the graph takes in have the same 64 MB together; one that does not fit is named
- A selector of more than 1 KB is in the name of its rule by its start and a hash; a call to a symbol whose full name is longer than that stays unlinked
- Every query is compiled against its grammar in a test (`TestQueries_CompileAgainstTheirGrammars`), and `TestParseSource_Languages` holds what each language's parser must find
- A call is linked only within its language family (JS/JSX/TS/TSX/HTML, C/C++, Java/Kotlin/Scala, every other language alone), the nearest symbol first; an ambiguous name stays unlinked
- Not indexed: `.mjs`, `.cjs`, `.mts` and `.cts` files, files over 512 KB, and what `.gitignore` or `.orchestraignore` names. JS/TS imports are kept as written and do not point at a file yet

---

## OTel Instrumentation — `orchestra init --instrument`

| Language | Detect | Install | telemetry file | Entry patch | Phase |
|----------|--------|---------|---------------|-------------|-------|
| Go | ✅ (`go.mod`) | ✅ `go get` | ✅ `internal/telemetry/otel.go` | ✅ injects `InitTracer` + import | 1 ✅ |
| Python | ✅ (`requirements.txt`, `pyproject.toml`, `setup.py`) | ✅ `pip install` | ✅ `telemetry.py` | ✅ injects `init_tracer` call | 1 ✅ |
| TypeScript | ✅ (`tsconfig.json`) | ✅ `npm install` | ✅ `telemetry.ts` | ❌ (loaded via `--require`, no code patch) | 1 ✅ |
| JavaScript | ✅ (`package.json`) | ✅ `npm install` | ✅ `telemetry.js` | ❌ (loaded via `--require`, no code patch) | 1 ✅ |
| Java | ✅ (`pom.xml`, `build.gradle`) | ✅ (instructions in file) | ✅ `src/main/java/telemetry/OtelConfig.java` | ❌ (manual) | 2 ✅ |
| Kotlin | ✅ (`build.gradle.kts`) | ✅ (instructions in file) | ✅ `src/main/kotlin/telemetry/OtelConfig.kt` | ❌ (manual) | 2 ✅ |
| Scala | ✅ (`build.sbt`) | ✅ (instructions in file) | ✅ `src/main/scala/telemetry/OtelConfig.scala` | ❌ (manual) | 2 ✅ |
| C# / .NET | ✅ (`*.csproj`, `*.sln`) | ✅ `dotnet add package` | ✅ `Telemetry/OtelConfig.cs` | ❌ (manual) | 2 ✅ |
| Rust | ✅ (`Cargo.toml`) | ✅ `cargo add` | ✅ `src/telemetry.rs` | ❌ (manual) | 3 ✅ |
| Ruby | ✅ (`Gemfile`) | ✅ `bundle add` | ✅ `lib/telemetry.rb` | ❌ (manual) | 3 ✅ |
| PHP | ✅ (`composer.json`) | ✅ `composer require` | ✅ `src/Telemetry/OtelConfig.php` | ❌ (manual) | 3 ✅ |
| Elixir | ✅ (`mix.exs`) | ✅ (instructions in file) | ✅ `lib/telemetry/otel.ex` | ❌ (manual) | 3 ✅ |
| C | ✅ (`CMakeLists.txt`, `Makefile`) | ✅ (instructions in file) | ✅ `telemetry/otel.c` | ❌ (manual) | 3 ✅ |
| C++ | ✅ (`CMakeLists.txt`, `vcpkg.json`) | ✅ (instructions in file) | ✅ `telemetry/otel.hpp` | ❌ (manual) | 3 ✅ |
| Erlang | ❌ | ❌ | ❌ | ❌ | 4 ❌ |
| Swift | ❌ | ❌ | ❌ | ❌ | 4 ❌ |
| Dart | ❌ | ❌ | ❌ | ❌ | 4 ❌ |

**Notes:**
- Phase 1 langs (`Go`, `Python`, `TypeScript`, `JavaScript`) fully implemented including entry-point patching
- Phase 2 (`Java`, `Kotlin`, `Scala`, `C#`) and Phase 3 (`Rust`, `Ruby`, `PHP`, `Elixir`) write the telemetry file and run package install; entry-point patching is manual (architecture varies too much per framework)
- Architecture is data-driven (`LangConfig` struct) — adding a language = one struct, no logic changes
- C# detection uses glob patterns (`*.csproj`) via updated `Detect` function
- TS/JS don't patch the entry point (loaded via Node.js `--require`), so `MainPatch` is empty

---

## Summary

| | CKG | OTel Instrument |
|---|-----|----------------|
| Go | ✅ full | ✅ done |
| TypeScript / JavaScript | ✅ full | ✅ done |
| Python | ✅ full | ✅ done |
| Rust | ✅ full (CKG) | ✅ done |
| Java | ✅ full (CKG) | ✅ done |
| C / C++ | ✅ full (CKG) | ✅ done |
| C# | ✅ full (CKG) | ✅ done |
| Kotlin | ✅ full (CKG) | ✅ done |
| Scala | ✅ full (CKG) | ✅ done |
| Ruby | ✅ full (CKG) | ✅ done |
| PHP | ✅ full (CKG) | ✅ done |
| Elixir | ✅ full (CKG) | ✅ done |
| Swift | ✅ full (CKG) | ❌ not done |
| Dart / Erlang | ❌ not done | ❌ not done |
