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
- Every query is compiled against its grammar in a test (`TestQueries_CompileAgainstTheirGrammars`), and `TestParseSource_Languages` holds what each language's parser must find
- A call is linked only within its language family (JS/JSX/TS/TSX/HTML, C/C++, Java/Kotlin/Scala, every other language alone), the nearest symbol first; an ambiguous name stays unlinked
- `.mjs` and `.cjs` are read as JavaScript, `.mts` and `.cts` as TypeScript. Whatever uses `require`, `import(…)`, a function of `import.meta`, `createRequire` or `new URL(…, import.meta.url)`, by its own name or by one that is given to it in the file, is read as an import, or told as one whose target nobody can say, or only looks at it (`typeof require`, a condition, `require.main`). Not looked for are `define([…])`, `importScripts(…)`, `jest.mock(…)`, `vi.mock(…)`, `Module._load(…)`, `eval("require")`, `module[name]`, such a word written with escapes, `import.meta`, `module` or `module.parent` handed on whole or given to a name, `import.meta.url` handed to a function or kept in a property, and `/// <reference/>` and `import(…)` in comments; that a property is given `require` is told, what is loaded through it is not. A change to a file of a kind that only a bundler loads (`.mdx`, `.yaml`, `.svg`) is held against such an import only where the ending is written in it (``import(`./${x}.mdx`)``), not against `import(name)`. Not indexed: files over 512 KB, and what `.gitignore` or `.orchestraignore` names. JS/TS imports are kept as written and do not point at a file yet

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
