// The web client's settings window: its own page, and what the page around it
// does for it. The editor's panel is settings.test.mjs.
//
// Run: node ui/web/scripts/tests/settings-window.test.mjs

import { createRequire } from "node:module";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { miniDocument } from "../mini-dom.mjs";
import { PROVIDERS, appState, filled, host, loadWindow, state } from "./settings-page.mjs";
import { loadBundle, dispatch, tick, handshake, handshakeFor, plain, attachSettingsFrame, answerLast, settled, byClass, root, repoRoot } from "./harness.mjs";

const read = (...p) => fs.readFileSync(path.join(...p), "utf8");

// ---- every setting of the old page ------------------------------------------

/** Where each field of the editor's panel is on this page. */
const FIELD_AT = {
  uiLanguage: (w) => w.field("uiLanguage"),
  orchDefaultTier: (w) => w.field("orchDefaultTier"),
  orchVerifyEnabled: (w) => w.field("orchVerifyEnabled"),
  orchLLMVerify: (w) => w.field("orchLLMVerify"),
  orchMaxRetries: (w) => w.field("orchMaxRetries"),
  orchMaxVerifyRetries: (w) => w.field("orchMaxVerifyRetries"),
  orchModelSearch: (w) => (w.one('[data-pick="planner"]').click(), w.row("role:planner").querySelector('input[type="search"], .st-picker input')),
  orchContextFilter: (w) => w.row("role:planner").querySelector(".st-picker select"),
  apiBase: (w) => (w.open("p"), w.field("apiBase:p")),
  apiKey: (w) => w.field("apiKey:p"),
  modelSearch: (w) => w.row("model:p").querySelector("input"),
  promptFamily: (w) => w.field("promptFamily"),
  temperature: (w) => w.field("temperature"),
  maxTokens: (w) => w.field("maxTokens"),
  timeoutS: (w) => w.field("timeoutS"),
  multimodal: (w) => w.field("multimodal"),
  excludeDirs: (w) => w.field("excludeDirs"),
  contextLimitKB: (w) => w.field("contextLimitKB"),
  limitsMaxFiles: (w) => w.field("limitsMaxFiles"),
  embedBatchSize: (w) => w.field("embedBatchSize"),
  semanticAutoExplore: (w) => w.field("semanticAutoExplore"),
  systemPrompt: (w) => w.field("systemPrompt"),
  agentName: (w) => (w.open("agent:reviewer"), w.field("agentName:reviewer")),
  agentPrompt: (w) => w.field("agentPrompt:reviewer"),
  mcpCatalogSearch: (w) => w.one("#st-mcp-search"),
  mcpEnabled: (w) => (w.one('[data-menu="server:gh"]').click(), w.one('[role="menu"] [data-act="setMCPDisabled"]')),
  mcpName: (w) => (w.open("server:gh"), w.field("mcpName:gh")),
  mcpCommand: (w) => w.field("mcpCommand:gh"),
  // With no variable yet, the row is its "add" button.
  mcpEnv: (w) => w.row("mcpEnv:gh").querySelector("[data-env-add]"),
};

/** Fields of the editor's panel with nothing behind them on the web. */
const FIELD_NOT_HERE = {
  binaryPath: "a setting of the editor: the server is already running",
  projectRoot: "a setting of the editor: the server was given the folder",
  model: "a hidden field; the model is picked from the list",
  provider: "a hidden field; the provider is picked from the list",
};

const needsSignIn = (w) => w.send(state({ mcp: { servers: [{ name: "far", url: "https://far.example/mcp", oauth: true, status: "error", error: "not authenticated" }] } }));

/** What each message of the old page is done with on this one. */
const SENDS = {
  ready: () => {},
  reload: (w) => w.one('[data-page="providers"] [data-act="reload"]').click(),
  backToChat: (w) => w.escape(),
  setTheme: (w) => w.one('[data-theme-choice="dark"]').click(),
  setScale: (w) => w.one('[data-scale-choice="125"]').click(),
  setLanguage: (w) => w.change(w.field("uiLanguage"), "ru"),
  saveOrchestra: (w) => w.change(w.field("orchLLMVerify"), true),
  saveModels: (w) => w.change(w.field("temperature"), "0.5"),
  refreshModels: (w) => (w.open("p"), w.row("provider:p").querySelector('[data-act="refreshModels"]').click()),
  refreshOrchModels: (w) => w.one('[data-act="refreshOrchModels"]').click(),
  saveIndex: (w) => w.change(w.field("contextLimitKB"), "32"),
  rebuildGraph: (w) => w.one('[data-act="rebuildGraph"]').click(),
  runEmbed: (w) => w.one('[data-act="runEmbed"]').click(),
  openGraphViewer: (w) => w.one('[data-act="openGraphViewer"]').click(),
  savePrompt: (w) => w.one('[data-act="savePrompt"]').click(),
  clearPrompt: (w) => w.one('[data-act="clearPrompt"]').click(),
  upsertAgent: (w) => (w.open("agent:reviewer"), w.row("agent:reviewer").querySelector('[data-act="upsertAgent"]').click()),
  deleteAgent: (w) => {
    w.open("agent:reviewer");
    w.one('[data-act="deleteAgent"]').click();
    w.one("[data-yes]").click();
  },
  upsertMCP: (w) => (w.open("server:gh"), w.row("server:gh").querySelector('[data-act="upsertMCP"]').click()),
  testMCP: (w) => (w.open("server:gh"), w.row("server:gh").querySelector('[data-act="testMCP"]').click()),
  setMCPDisabled: (w) => (w.one('[data-menu="server:gh"]').click(), w.one('[role="menu"] [data-act="setMCPDisabled"]').click()),
  deleteMCP: (w) => {
    w.open("server:gh");
    w.one('[data-act="deleteMCP"]').click();
    w.one("[data-yes]").click();
  },
  signInMCP: (w) => {
    needsSignIn(w);
    w.one('[data-act="signInMCP"]').click();
  },
  cancelSignInMCP: (w) => {
    needsSignIn(w);
    w.one('[data-act="signInMCP"]').click();
    w.send({ type: "mcpSignIn", name: "far", rid: w.last("signInMCP").rid, state: "waiting", id: "one", url: "https://sign.example/a" });
    w.one('[data-act="signInCancel"]').click();
  },
  searchRegistry: (w) => {
    w.type(w.one("[data-registry-query]"), "x");
    w.one('[data-act="searchRegistry"]').click();
  },
  openExternal: (w) => (w.one('[data-open-plugin="files"]').click(), w.one('[data-act="openExternal"]').click()),
};

const SENDS_NOT_HERE = {
  saveGeneral: "the editor's General tab; its roles are saved as saveOrchestra",
  fetchMcpRegistry: "it read the list again; the registry is asked by searchRegistry, for a text",
};

test("every setting of the old page is on the new one", () => {
  const media = path.join(repoRoot, "ui", "vscode", "media");
  // Fields: what the old page's markup lets a person set.
  const fields = [...read(media, "settings-body.html").matchAll(/<(?:input|select|textarea)\b[^>]*?\bid="([^"]+)"/g)].map((m) => m[1]);
  assert.ok(fields.length > 25, "the old markup was not read: " + fields.length);
  assert.deepEqual(
    fields.filter((id) => !FIELD_AT[id] && !FIELD_NOT_HERE[id]),
    [],
    "fields of the old page with no place on the new one"
  );
  const w = filled();
  for (const id of fields.filter((id) => FIELD_AT[id])) assert.ok(FIELD_AT[id](w), id + " is not on the page");

  // Actions: every message the old page's script sends, every one SettingsHost
  // does, and every one the page around the frame answers.
  const srcDir = path.join(media, "settings-src");
  const scripts = fs.readdirSync(srcDir).filter((n) => n.endsWith(".js")).map((n) => read(srcDir, n)).join("\n");
  const hostSrc = read(repoRoot, "ui/vscode/src/shared/settingsHost.js");
  const actionsAt = hostSrc.indexOf("const SETTINGS_ACTIONS");
  const parent = read(root, "src", "50-settings.js");
  const types = new Set([
    ...[...scripts.matchAll(/postMessage\(\{\s*type:\s*"(\w+)"/g)].map((m) => m[1]),
    ...[...hostSrc.slice(actionsAt).matchAll(/^  (?:async )?(\w+)[(:]/gm)].map((m) => m[1]),
    ...[...parent.matchAll(/case "(\w+)":/g)].map((m) => m[1]).filter((t) => t !== "trust"),
  ]);
  assert.ok(types.size > 20, "the old messages were not read: " + [...types]);
  assert.deepEqual([...types].filter((t) => !SENDS[t] && !SENDS_NOT_HERE[t]), [], "actions of the old page with no way to do them on the new one");
  for (const type of [...types].filter((t) => SENDS[t])) {
    const page = filled();
    page.posted.length = type === "ready" ? page.posted.length : 0;
    SENDS[type](page);
    assert.ok(page.last(type), type + " is not sent: " + page.posted.map((m) => m.type).join(", "));
  }
});

// ---- search -----------------------------------------------------------------

test("search finds a setting by its hint", () => {
  const w = filled();
  assert.deepEqual(w.search("hosted model answers"), ["Max tokens"]);
  assert.equal(w.shownPage(), undefined, "the results stand in place of the page");
  w.one(".st-result").click();
  assert.equal(w.shownPage(), "answers");
  assert.equal(w.document.activeElement, w.field("maxTokens"), "opened at the row");
});

test("search finds by category and in the language on screen", () => {
  const w = filled();
  assert.ok(w.search("integrations").includes("debugger"));
  assert.deepEqual(w.search("zzz"), []);
  w.send({ type: "language", lang: "ru" });
  assert.deepEqual(w.search("таймаут"), ["Таймаут (с)"]);
});

// ---- saves ------------------------------------------------------------------

test("a failed save says so and puts the value back, and keeps what is being typed", () => {
  const w = filled();
  w.type(w.field("promptFamily"), "gp");
  w.change(w.field("temperature"), "1.5");
  assert.equal(w.status("temperature"), "Saving…");
  // Meanwhile the core's state comes again: neither field is overwritten.
  w.send(state());
  assert.equal(w.field("promptFamily").value, "gp");
  w.settle("saveModels", false, "disk is read-only");
  assert.equal(w.field("temperature").value, "0.2", "the core's value is back");
  assert.match(w.status("temperature"), /Not saved: disk is read-only/);
  assert.equal(w.field("promptFamily").value, "gp");
});

test("a save says when it takes effect from the next turn", () => {
  const w = filled();
  w.change(w.field("temperature"), "0.7");
  w.settle("saveModels", true, undefined, { turnRunning: true });
  assert.match(w.status("temperature"), /next turn/);
  assert.equal(w.field("temperature").value, "0.7", "shown until the core's next state");
});

test("an index setting is saved with the excluded folders as they are", () => {
  const w = filled();
  w.change(w.field("contextLimitKB"), "32");
  w.change(w.field("limitsMaxFiles"), "5");
  const sent = w.last("saveIndex");
  assert.equal(sent.excludeDirs, ".git\nnode_modules");
  assert.equal(sent.contextLimitKB, undefined, "the core keeps what a save leaves out");
  assert.equal(sent.limitsMaxFiles, 5);
});

test("an index save leaves alone what was not changed", () => {
  const w = filled();
  w.change(w.field("limitsMaxFiles"), "32");
  const sent = w.last("saveIndex");
  for (const key of ["contextLimitKB", "embedBatchSize", "semanticAutoExplore"]) {
    assert.equal(sent[key], undefined, key + " is not overwritten by a save of something else");
  }
});

test("a role's models are saved with the rows that are saved with it, no more", () => {
  const w = filled();
  const pick = (key, model = "new") => {
    w.one(`[data-pick="${key}"]`).click();
    w.row("role:" + key).querySelector(`[data-model="${model}"]`).click();
    w.row("role:" + key).querySelector('[data-act="saveOrchestra"]').click();
    return w.last("saveOrchestra");
  };
  // The tiers are replaced as a whole, so they go together.
  assert.deepEqual(pick("focused").roles.map((r) => [r.key, r.models]), [["focused", ["old", "new"]]]);
  assert.deepEqual(pick("planner").roles.map((r) => r.key), ["planner"]);
  assert.deepEqual(pick("embed", "nomic-embed").roles.map((r) => r.key), ["embed"]);
  for (const key of ["maxWorkerRetries", "defaultTier", "workerVerifyEnabled"]) assert.equal(w.last("saveOrchestra")[key], undefined, key);
});

test("a switch or a number on Roles is saved with no role at all", () => {
  const w = filled();
  for (const [key, field, value] of [["orchVerifyEnabled", "workerVerifyEnabled", false], ["orchLLMVerify", "workerLLMVerifyEnabled", true], ["orchMaxRetries", "maxWorkerRetries", "5"], ["orchDefaultTier", "defaultTier", "micro"]]) {
    w.change(w.field(key), value);
    const sent = w.last("saveOrchestra");
    assert.deepEqual(sent, { type: "saveOrchestra", roles: [], [field]: field === "maxWorkerRetries" ? 5 : value, rid: sent.rid }, key);
  }
});

test("an older save's answer and a later state do not take back what a newer one sent", () => {
  const w = filled();
  w.change(w.field("temperature"), "0.5");
  const first = w.last("saveModels").rid;
  w.change(w.field("temperature"), "0.9");
  w.send({ type: "settled", rid: first, ok: true });
  w.send(state({ llm: { temperature: 0.5, maxTokens: 0, timeoutS: 60 } }));
  assert.equal(w.field("temperature").value, "0.9");
  w.settle("saveModels", true);
  w.send(state({ llm: { temperature: 0.9, maxTokens: 0, timeoutS: 60 } }));
  assert.equal(w.field("temperature").value, "0.9");
  // The same for the roles, which are sent from what is on screen.
  w.one('[data-pick="focused"]').click();
  w.row("role:focused").querySelector('[data-model="new"]').click();
  w.row("role:focused").querySelector('[data-act="saveOrchestra"]').click();
  w.send(state());
  assert.match(w.one('[data-pick="focused"]').textContent, /new/, "still shown while its save runs");
  w.settle("saveOrchestra", true);
  w.send(state());
  assert.doesNotMatch(w.one('[data-pick="focused"]').textContent, /new/, "then the core has the word");
});

test("what is typed while a save runs stays", () => {
  const w = filled();
  const cases = [
    ["systemPrompt", "savePrompt", () => w.one('[data-act="savePrompt"]')],
    ["apiBase:p", "saveModels", () => (w.open("p"), w.row("provider:p").querySelector('[data-act="saveModels"]'))],
    ["agentPrompt:reviewer", "upsertAgent", () => (w.open("agent:reviewer"), w.row("agent:reviewer").querySelector('[data-act="upsertAgent"]'))],
    ["mcpCommand:gh", "upsertMCP", () => (w.open("server:gh"), w.row("server:gh").querySelector('[data-act="upsertMCP"]'))],
  ];
  for (const [field, type, button] of cases) {
    const save = button();
    w.type(w.field(field), "first");
    save.click();
    w.type(w.field(field), "first and second");
    w.settle(type, true);
    w.send(state());
    assert.equal(w.field(field).value, "first and second", field);
  }
});

test("a tool switched while an agent or a server is being saved stays switched", () => {
  const w = filled();
  for (const [open, row, type, tool, next] of [
    ["agent:reviewer", "agent:reviewer", "upsertAgent", "write", { agents: { agents: [{ name: "reviewer", system_prompt: "review", tools: ["read", "grep"] }], availableTools: ["read", "write", "grep"] } }],
    ["server:gh", "server:gh", "upsertMCP", "close_issue", { mcp: { servers: [{ name: "gh", command: ["npx", "gh"], allowed_tools: [], status: "running", tools: ["read_issue", "close_issue"], tool_count: 2 }] } }],
  ]) {
    w.open(open);
    w.row(row).querySelector(`[data-act="${type}"]`).click();
    const box = () => w.row(row).querySelector(`[data-tool="${tool}"]`);
    w.change(box(), true);
    w.settle(type, true);
    w.send(state(next));
    assert.equal(box().checked, true, type);
  }
});

test("a number that cannot be saved stays in the field, says why, and is not sent", () => {
  const w = filled();
  w.posted.length = 0;
  for (const [key, value] of [["maxTokens", "-5"], ["timeoutS", "0.5"], ["temperature", ""], ["temperature", "-1"], ["limitsMaxFiles", "0"], ["contextLimitKB", "2.5"], ["embedBatchSize", ""], ["orchMaxRetries", "0"]]) {
    w.change(w.field(key), value);
    assert.equal(w.field(key).value, value, key + " keeps what was typed");
    assert.match(w.status(key), /number/, key);
    w.send(state());
    assert.equal(w.field(key).value, value, key + " keeps it over the next state");
  }
  assert.deepEqual(w.posted, []);
  w.change(w.field("maxTokens"), "");
  assert.equal(w.last("saveModels").maxTokens, 0, "empty is no limit of its own");
});

test("checking a connection says what came of it and keeps an address that is not saved", () => {
  const w = filled();
  w.open("p");
  const check = w.row("provider:p").querySelector('[data-act="refreshModels"]');
  const answer = (over) => {
    check.click();
    w.send({ type: "providerCatalog", probeKey: "p", catalog: { providers: [{ ...PROVIDERS[0], ...over }, PROVIDERS[1]], activeProvider: "p", activeModel: "old" } });
    w.settle("refreshModels", true);
    return w.row("provider:p").querySelector(".st-actions").parentNode.textContent;
  };
  w.type(w.field("apiBase:p"), "http://two");
  const failed = answer({ models: [], ready: false, models_error: "connection refused" });
  assert.match(failed, /connection refused/);
  assert.doesNotMatch(failed, /Saved/);
  assert.match(failed, /not saved yet/);
  assert.equal(w.field("apiBase:p").value, "http://two");
  const fine = answer({ models: [{ id: "a" }, { id: "b" }], model_count: 2 });
  assert.match(fine, /Answers, models: 2/);
  assert.match(fine, /not saved yet/);
  assert.equal(w.field("apiBase:p").value, "http://two");
  // A key is kept by the check itself.
  w.type(w.field("apiKey:p"), "sk-test");
  const kept = answer({ models: [{ id: "a" }], model_count: 1 });
  assert.doesNotMatch(kept, /not saved yet/);
  assert.equal(w.field("apiKey:p").value, "");
});

test("one server's switch waits for its own answer only", () => {
  const w = filled();
  const servers = [{ name: "gh", command: ["npx"], status: "running" }, { name: "docs", command: ["npx"], status: "running" }];
  w.send(state({ mcp: { servers } }));
  const says = (name) => w.row("server:" + name).querySelector(".st-pip").textContent;
  w.one('[data-menu="server:gh"]').click();
  w.one('[role="menu"] [data-act="setMCPDisabled"]').click();
  assert.equal(w.last("setMCPDisabled").disabled, true);
  // Something else is pending; docs still follows the core.
  w.send(state({ mcp: { servers: [servers[0], { ...servers[1], disabled: true }] } }));
  assert.equal(says("docs"), "Off");
  assert.match(w.status("server:gh"), /Saving/, "the one being saved is left alone");
  assert.equal(w.status("server:docs"), "");
});

test("opening a provider changes nothing, and a model goes with its own provider", () => {
  const w = filled();
  w.posted.length = 0;
  w.open("q");
  assert.deepEqual(w.posted, []);
  w.type(w.field("apiKey:q"), "sk-test");
  w.row("provider:q").querySelector('[data-act="saveModels"]').click();
  const saved = w.last("saveModels");
  assert.equal(saved.provider, "q");
  assert.equal(saved.model, undefined);
  w.open("p");
  w.row("model:p").querySelector('[data-model="new"]').click();
  assert.deepEqual([w.last("saveModels").provider, w.last("saveModels").model, w.last("saveModels").apiKey], ["p", "new", ""]);
});

test("a saved key is not put into the field", () => {
  const w = filled();
  w.open("p");
  w.send({ type: "providerCatalog", catalog: { providers: [{ ...PROVIDERS[0], api_key: "sk-secret", api_key_set: true }], activeProvider: "p", activeModel: "old" } });
  assert.equal(w.field("apiKey:p").value, "");
  assert.ok(!w.document.body.outerHTML.includes("sk-secret"));
});

// ---- what a server is allowed -----------------------------------------------

test("a server's allowed tools are kept unless a switch is moved, and not all can be off", () => {
  const w = filled();
  w.open("server:gh");
  // The button waits for the answer to the save before the next one.
  const save = () => {
    if (w.last("upsertMCP")) w.settle("upsertMCP");
    w.row("server:gh").querySelector('[data-act="upsertMCP"]').click();
  };
  save();
  assert.deepEqual(w.last("upsertMCP").allowed_tools, ["read_*"]);
  const [first, second] = w.row("mcpTools:gh").querySelectorAll("input");
  assert.deepEqual([first.checked, second.checked], [true, false]);
  second.checked = true;
  save();
  assert.deepEqual(w.last("upsertMCP").allowed_tools, [], "every tool of a known list is all of them");
  first.checked = false;
  second.checked = false;
  w.settle("upsertMCP");
  w.posted.length = 0;
  save();
  assert.equal(w.last("upsertMCP"), undefined, "no tool at all was saved as all of them");
});

test("the tools of one server are not drawn in another's form", () => {
  const w = loadWindow();
  w.send(state({ mcp: { servers: [{ name: "gh", command: ["gh"] }, { name: "docs", command: ["docs"], allowed_tools: ["search"], disabled: true }] } }));
  w.send(host());
  w.open("server:gh"); // nothing known of it: it is asked
  assert.equal(w.last("testMCP").name, "gh");
  w.open("server:docs");
  w.send({ type: "mcpTestResult", result: { ok: true, name: "gh", tools: ["read_issue"] } });
  const tools = (name) => w.row("mcpTools:" + name).querySelectorAll("input").map((b) => b.getAttribute("data-tool"));
  assert.deepEqual(tools("docs"), ["search"]);
  assert.deepEqual(tools("gh"), ["read_issue"]);
});

// ---- what is shown ------------------------------------------------------------

test("a page without a method in this core is not shown", () => {
  const w = filled();
  assert.ok(w.pages().includes("agents"));
  w.send(host({ missing: ["agents.list"] }));
  assert.ok(!w.pages().includes("agents"), w.pages().join(", "));
  // The skills are a tab of the plugins: the rest of that page stays.
  assert.equal(w.one('[data-tab="skills"]').hidden, false);
  w.send(host({ missing: ["skill.list"] }));
  assert.equal(w.one('[data-tab="skills"]').hidden, true);
  assert.ok(w.pages().includes("plugins"));
  assert.deepEqual(w.search("debugger"), []);
});

test("without a project its pages are off and say why; the application's work", () => {
  const w = loadWindow();
  w.send(host({ project: false, trust: null }));
  const fields = w.one('[data-page="providers"] .st-fields');
  assert.equal(fields.disabled, true);
  assert.match(w.one('[data-page="providers"] .st-why').textContent, /Open a project/);
  assert.equal(fields.hidden, true, "no rows of a project that is not there");
  assert.equal(w.one('[data-page="appearance"] .st-fields').disabled, false);
});

test("every row says what it belongs to", () => {
  const w = filled();
  for (const key of ["provider:p", "provider:q", "agent:reviewer", "server:gh"]) assert.ok(w.row(key).querySelector(".st-scope"), key);
  for (const r of w.all("[data-row]")) {
    assert.ok(r.querySelector(".st-scope"), r.getAttribute("data-row") + " does not say");
  }
});

test("trust is granted and revoked only by its buttons", () => {
  const w = filled();
  w.send(host({ trust: { trusted: false, enforced: true, ignored: ["mcp.servers"] } }));
  w.send({ type: "navigate", section: "trust" });
  assert.equal(w.shownPage(), "trust");
  assert.match(w.one('[data-page="trust"]').textContent, /not trusted.*mcp\.servers/);
  w.one('[data-act="trust"]').click();
  assert.equal(w.last("trust").revoke, undefined);
  w.settle("trust", false, "a turn is running; change workspace trust after it ends");
  assert.match(w.one('[data-page="trust"]').textContent, /a turn is running/);
  w.send(host({ trust: { trusted: true, enforced: true, ignored: [] } }));
  w.one('[data-act="revokeTrust"]').click();
  w.posted.length = 0;
  w.one("[data-yes]").click();
  assert.equal(w.last("trust").revoke, true);
});

// ---- Escape, the open page, another project -----------------------------------

// An expanded form is part of its page, not something laid over it: only the
// question before a removal and the list of a role's models take Escape first.
test("Escape closes a question or a list, then the search, then the window", () => {
  const w = filled();
  w.open("p");
  w.one('[data-go="roles"]').click();
  w.one('[data-pick="focused"]').click();
  w.posted.length = 0;
  w.escape();
  assert.equal(w.row("role:focused").querySelector(".st-picker").hidden, true);
  assert.deepEqual(w.posted, []);
  w.search("temp");
  w.escape();
  assert.equal(w.one("#st-search").value, "");
  assert.deepEqual(w.posted, []);
  w.escape();
  assert.equal(w.last("backToChat").type, "backToChat");
  assert.equal(w.row("provider:p").querySelector(".st-item-body").hidden, false, "the form stays as it was");
});

test("a list that is not on screen does not take an Escape", () => {
  const w = filled();
  w.one('[data-go="roles"]').click();
  w.one('[data-pick="focused"]').click();
  w.one('[data-go="appearance"]').click();
  w.posted.length = 0;
  w.escape();
  assert.equal(w.last("backToChat")?.type, "backToChat");
});

test("Enter in the search opens the place and presses nothing there", () => {
  for (const query of ["read files", "theme", "max tokens"]) {
    const w = filled();
    w.search(query);
    let kept = false;
    w.fire(w.one("#st-search"), "keydown", { key: "Enter", preventDefault: () => (kept = true) });
    assert.ok(kept, query + ": the key press goes on to whatever gets the focus");
    assert.notEqual(w.document.activeElement.tagName, "BUTTON", query);
    assert.equal(w.one("#st-search").value, "", query);
  }
});

test("a question starts on the way back, not on yes", () => {
  const w = filled();
  w.open("server:gh");
  w.one('[data-act="deleteMCP"]').click();
  const at = w.document.activeElement;
  assert.equal(at.getAttribute("data-yes"), null);
  assert.equal(at.textContent, "Cancel");
});

test("the open page and its scroll are there again when the window is opened again", () => {
  const w = filled();
  w.one('[data-go="index"]').click();
  const scroll = w.one('[data-page="index"]');
  scroll.scrollTop = 240;
  w.fire(scroll, "scroll");
  scroll.scrollTop = 0; // as a browser leaves a frame that was not shown
  w.send({ type: "opened" });
  w.send(state());
  assert.equal(w.shownPage(), "index");
  assert.equal(scroll.scrollTop, 240);
});

test("what was typed for one project is not there for another", () => {
  const w = filled();
  w.type(w.field("systemPrompt"), "for w only");
  w.send({ type: "workspace", name: "other", path: "/other" });
  w.send(state({ prompt: { content: "" } }));
  assert.equal(w.field("systemPrompt").value, "");
});

test("an older name of a page still opens it", () => {
  const w = filled();
  for (const [name, page] of [["tools", "plugins"], ["mcp", "plugins"], ["skills", "plugins"], ["agent", "agents"], ["models", "providers"], ["index", "index"]]) {
    w.send({ type: "navigate", section: name });
    assert.equal(w.shownPage(), page, name);
  }
});

// ---- the page around the frame -------------------------------------------------

async function inChat(results = {}) {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  const posted = attachSettingsFrame(b);
  const done = new Set();
  const answer = async () => {
    for (let i = 0; i < 4; i++) {
      await tick();
      for (const req of b.sent.filter((m) => m.id !== undefined && m.method && !done.has(m))) {
        if (!(req.method in results) && !/^(runtime|agents|mcp|index|skill|workspace)\./.test(req.method)) continue;
        done.add(req);
        const result = results[req.method] ?? {};
        // The newest socket: after a reconnect the first one is gone.
        b.deliver({ jsonrpc: "2.0", id: req.id, ...(result.error ? result : { result }) });
      }
    }
  };
  return { b, posted, answer };
}

test("no key reaches the settings page", async () => {
  const s = await inChat({
    "runtime.get_llm": { provider: "p", model: "m", api_key_set: true, api_key_hint: "sk-…cret" },
    "runtime.list_providers": { providers: [{ key: "p", api_key_set: true, api_key: "sk-secret" }] },
  });
  s.b.postFromFrame("settings-frame", { type: "ready" });
  await s.answer();
  assert.ok(s.posted.some((m) => m.type === "providerCatalog"), s.posted.map((m) => m.type).join(", "));
  assert.doesNotMatch(JSON.stringify(s.posted), /sk-/);
  for (const req of s.b.sent.filter((m) => m.method === "runtime.list_providers")) assert.equal(req.params.include_secrets, undefined);
});

test("a method this core does not have is named to the page", async () => {
  const s = await inChat({ "skill.list": { error: { code: -32601, message: "method not found" } } });
  s.b.postFromFrame("settings-frame", { type: "ready" });
  await s.answer();
  assert.ok(s.posted.some((m) => m.type === "state"), "one missing method blanked the window");
  const last = s.posted.filter((m) => m.type === "host").pop();
  assert.deepEqual(last.host.missing, ["skill.list"]);
});

test("a save from the page is answered with how it went", async () => {
  const s = await inChat({ "mcp.set_disabled": { error: { code: -32000, message: "a turn is running" } } });
  s.b.postFromFrame("settings-frame", { type: "setMCPDisabled", name: "gh", disabled: true, rid: 7 });
  await s.answer();
  const settled = s.posted.find((m) => m.type === "settled");
  assert.equal(settled.rid, 7);
  assert.equal(settled.ok, false);
  assert.match(settled.error, /a turn is running/);
  assert.equal(s.posted.find((m) => m.type === "error"), undefined, "said twice");
});

test("a server from the page reaches the core with its address, and a check comes back with what is missing", async () => {
  const s = await inChat({ "mcp.test": { ok: true, name: "far", tools: ["t"], elapsed: "1s", missing_env: ["FAR_TOKEN"] } });
  const params = (method) => plain(s.b.sent.filter((m) => m.method === method).at(-1).params);
  const far = { url: "https://far.example/mcp", env: {}, disabled: false, call_timeout_s: 0, allowed_tools: [] };
  s.b.postFromFrame("settings-frame", { type: "upsertMCP", rid: 1, name: "far", command: "", bearer_token_env: "FAR_TOKEN", ...far });
  await s.answer();
  const token = params("mcp.upsert");
  assert.equal(token.persist, true);
  assert.deepEqual([token.server.name, token.server.url, token.server.bearer_token_env, token.server.oauth], ["far", far.url, "FAR_TOKEN", undefined]);
  s.b.postFromFrame("settings-frame", { type: "upsertMCP", rid: 2, name: "far", command: "", oauth: true, ...far });
  await s.answer();
  const signIn = params("mcp.upsert").server;
  assert.deepEqual([signIn.oauth, "bearer_token_env" in signIn], [true, false]);
  s.b.postFromFrame("settings-frame", { type: "upsertMCP", rid: 4, name: "far", command: "", oauth: false, ...far });
  await s.answer();
  assert.equal(params("mcp.upsert").server.oauth, false, "a sign-in that is taken back is said");
  s.b.postFromFrame("settings-frame", { type: "testMCP", rid: 3, name: "far" });
  await s.answer();
  assert.deepEqual(params("mcp.test"), { name: "far" });
  assert.deepEqual(s.posted.find((m) => m.type === "mcpTestResult").result.missingEnv, ["FAR_TOKEN"]);
});

test("the words of a server's command come to the core as they are shown and typed", async () => {
  const s = await inChat({ "mcp.upsert": { warnings: [] } });
  const reach = async (message, rid) => {
    s.b.postFromFrame("settings-frame", { ...plain(message), rid });
    await s.answer();
    return plain(s.b.sent.filter((m) => m.method === "mcp.upsert").at(-1).params).server.command;
  };
  const form = (command) => {
    const w = filled({ mcp: { servers: [{ name: "gh", command, status: "running", tools: ["a"], tool_count: 1 }] } });
    w.open("server:gh");
    w.save = () => (w.row("server:gh").querySelector('[data-act="upsertMCP"]').click(), w.last("upsertMCP"));
    return w;
  };
  let rid = 0;
  for (const words of [["npx", "my dir", ""], ["npx", '{"a":1}', '{"a": 1}'], ["npx", '"', "O'Brien", "it's here"], ["npx", `both "of' them`, "x&y"], ["C:\\a b\\x.exe", "--root=my dir"]]) {
    assert.deepEqual(await reach(form(words).save(), ++rid), words, "saved untouched");
    if (words.some((word) => /".*'/.test(word))) continue; // no way to type it
    const w = form(words);
    w.type(w.field("mcpCommand:gh"), w.field("mcpCommand:gh").value + " more");
    assert.deepEqual(await reach(w.save(), ++rid), [...words, "more"], "with a word added");
  }
  // One that would come apart is not guessed at.
  for (const lang of ["en", "ru"]) {
    for (const unclear of ['npx --root="my dir"', "npx --root='my dir'", 'npx "my dir"x', 'npx "my dir']) {
      const w = form(["npx"]);
      w.send({ type: "language", lang });
      w.open("server:gh");
      w.type(w.field("mcpCommand:gh"), unclear);
      assert.equal(w.save(), undefined, unclear);
      w.row("server:gh").querySelector('[data-act="testMCP"]').click();
      assert.equal(w.last("testMCP"), undefined, unclear);
      assert.match(w.row("server:gh").textContent, lang === "en" ? /whole argument in quotes/ : /аргумент в кавычки целиком/);
    }
  }
  const w = form(["npx"]);
  w.type(w.field("mcpCommand:gh"), 'npx "--root=my dir" C:\\Users\\O\'Brien');
  assert.deepEqual(await reach(w.save(), ++rid), ["npx", "--root=my dir", "C:\\Users\\O'Brien"]);
});

test("a sign-in and a search from the page reach the core, and only the panel hears the answers", async () => {
  const s = await inChat({
    "mcp.sign_in": { id: "one", name: "far", url: "https://sign.example/a" },
    "mcp.sign_in_wait": { id: "one", name: "far", state: "signed_in" },
    "mcp.search": { servers: [{ id: "io.example/board", name: "board" }], more: true },
  });
  const params = (method) => plain(s.b.sent.filter((m) => m.method === method).at(-1).params);
  s.b.postFromFrame("settings-frame", { type: "signInMCP", rid: 1, name: "far" });
  await s.answer();
  await s.answer();
  assert.deepEqual([params("mcp.sign_in"), params("mcp.sign_in_wait")], [{ name: "far" }, { id: "one" }]);
  assert.deepEqual(s.posted.filter((m) => m.type === "mcpSignIn").map((m) => [m.name, m.rid, m.id, m.state, m.url]), [
    ["far", 1, "one", "waiting", "https://sign.example/a"],
    ["far", 1, "one", "signed_in", undefined],
  ]);
  s.b.postFromFrame("settings-frame", { type: "cancelSignInMCP", rid: 2, name: "far", id: "one" });
  await s.answer();
  assert.deepEqual(params("mcp.sign_in_cancel"), { id: "one" });
  s.b.postFromFrame("settings-frame", { type: "cancelSignInMCP", rid: 5, name: "far" });
  await s.answer();
  assert.deepEqual(params("mcp.sign_in_cancel"), { name: "far" }, "before there is an id");
  s.b.postFromFrame("settings-frame", { type: "searchRegistry", rid: 3, seq: 4, query: " board " });
  await s.answer();
  assert.deepEqual(params("mcp.search"), { query: "board" }, "the text and nothing else");
  const found = s.posted.find((m) => m.type === "mcpSearchResult");
  assert.deepEqual([found.seq, found.result.servers.length, found.result.more], [4, 1, true]);
});

test("trust from the settings page is the core's workspace.trust", async () => {
  const s = await inChat({ "workspace.trust": { trusted: true }, "workspace.trust_status": { trusted: false, enforced: true, ignored: ["hooks", "mcp.servers"] } });
  // Only for what the page had named.
  s.b.postFromFrame("settings-frame", { type: "trust", named: ["mcp.servers"], rid: 2 });
  await s.answer();
  assert.equal(s.b.sent.some((m) => m.method === "workspace.trust"), false);
  const no = s.posted.find((m) => m.type === "settled" && m.rid === 2);
  assert.equal(no.ok, false);
  assert.match(no.error, /changed/);
  s.posted.length = 0;
  s.b.postFromFrame("settings-frame", { type: "trust", named: ["mcp.servers", "hooks"], rid: 3 });
  await s.answer();
  assert.deepEqual(plain(s.b.sent.find((m) => m.method === "workspace.trust").params), {});
  assert.equal(s.posted.find((m) => m.type === "settled").ok, true);
  s.b.postFromFrame("settings-frame", { type: "trust", revoke: true, rid: 4 });
  await s.answer();
  assert.deepEqual(plain(s.b.sent.filter((m) => m.method === "workspace.trust")[1].params), { revoke: true });
});

// ---- the editor's panel over the same host code -----------------------------

/** The editor's own settings panel, over a page of its own. */
function editorPanel() {
  const vscode = path.join(root, "..", "vscode", "media");
  const document = miniDocument();
  document.parseInto(document.body, fs.readFileSync(path.join(vscode, "settings-body.html"), "utf8"));
  const made = document.getElementById;
  document.getElementById = (id) => document.body.descendants().find((n) => n.id === id) || made.call(document, id);
  document.querySelectorAll = (s) => document.body.querySelectorAll(s);
  const listeners = [];
  const posted = [];
  const page = {
    document,
    console,
    setTimeout,
    clearTimeout,
    navigator: { language: "en" },
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
    acquireVsCodeApi: () => ({ postMessage: (m) => posted.push(plain(m)), getState: () => undefined, setState() {} }),
  };
  page.window = page;
  vm.createContext(page);
  vm.runInContext(fs.readFileSync(path.join(vscode, "settings.bundle.js"), "utf8"), page);
  const give = (msg) => listeners.forEach((f) => f({ data: plain(msg) }));
  return { document, posted, give };
}

test("the editor's panel saves auto-explore as the config states it", async () => {
  const { coreSettings } = createRequire(import.meta.url)("../../../vscode/src/shared/coreSettings.js");
  // index.status as the core words it, with the setting switched off.
  const core = coreSettings(async () => ({ embed: { model: "m", semantic_auto_explore: false }, limits: {}, graph: {} }));
  const index = await core.getIndexStatus();
  assert.equal(index.embed.semantic_auto_explore, false);

  const { document, posted, give } = editorPanel();
  give({ type: "state", index });
  document.getElementById("saveIndex").click();
  const sent = posted.find((m) => m.type === "saveIndex");
  assert.ok(sent, "the panel posted no save");
  assert.equal(sent.semanticAutoExplore, false);
});

const PANEL_ENV = {
  PEM: "-----BEGIN KEY-----\nSECRETBODY\n-----END KEY-----",
  CRLF: "one\r\ntwo\r\n",
  SPACED: "  a b  ",
  QUOTED: '"as quoted"',
  WRAPPED: JSON.stringify("x\ny"),
  EQUALS: "k=v==",
  EMPTY: "",
};

/** The panel with one server open in its form. */
function panelWithServer(env) {
  const panel = editorPanel();
  const { document, posted, give } = panel;
  give({ type: "state", mcp: { servers: [{ name: "gh", command: ["npx"], env, status: "running", tools: ["t"] }] } });
  document.body.querySelector(".mcp-installed-row-main").click();
  const area = document.getElementById("mcpEnv");
  const sent = (button, type) => {
    posted.length = 0;
    document.getElementById(button).click();
    return posted.find((m) => m.type === type)?.env;
  };
  return { ...panel, area, save: () => sent("saveMCP", "upsertMCP"), check: () => sent("reloadMCP", "testMCP") };
}

test("the editor's panel sends back the variables nobody touched, byte for byte", () => {
  const w = panelWithServer(PANEL_ENV);
  assert.deepEqual(w.save(), PANEL_ENV);
  assert.deepEqual(w.check(), PANEL_ENV);
});

test("the editor's panel keeps a value of several lines while another is edited", () => {
  const w = panelWithServer(PANEL_ENV);
  // A line each, so a value of several lines is whole in the editor.
  assert.equal(w.area.value.split("\n").length, Object.keys(PANEL_ENV).length);
  w.area.value = w.area.value.replace("EQUALS=k=v==", "EQUALS=changed") + '\nNEW="foo"\n# a note\n\n SPACE = y ';
  assert.deepEqual(w.save(), { ...PANEL_ENV, EQUALS: "changed", NEW: '"foo"', SPACE: "y" });
});

test("a server's variables are covered until asked for, and saved exactly as they are", () => {
  const w = filled();
  const env = { API_TOKEN: "planted-token-value", PLAIN: "a=b c" };
  w.send(state({ mcp: { servers: [{ name: "gh", command: ["npx"], env, status: "running" }] } }));
  w.open("server:gh");
  const row = w.row("mcpEnv:gh");
  const inputs = () => row.querySelectorAll("input");
  const value = (at) => row.querySelectorAll("[data-env-value]")[at];
  assert.deepEqual(row.querySelectorAll("[data-env-name]").map((i) => i.value), ["API_TOKEN", "PLAIN"]);
  assert.deepEqual([value(0).type, value(1).type], ["password", "password"]);
  assert.equal(row.querySelectorAll("textarea").length, 0);
  assert.doesNotMatch(w.row("server:gh").textContent, /planted-token/);
  const save = () => (w.row("server:gh").querySelector('[data-act="upsertMCP"]').click(), w.last("upsertMCP").env);
  assert.deepEqual(save(), env, "covered is how it looks, not what is saved");
  w.settle("upsertMCP", true);
  row.querySelector("[data-env-show]").click();
  assert.deepEqual([value(0).type, value(1).type], ["text", "password"], "one value at a time");
  row.querySelector("[data-env-show]").click();
  assert.equal(value(0).type, "password");
  // One is added, one taken away; a state that comes meanwhile takes neither back.
  row.querySelector("[data-env-add]").click();
  w.type(inputs()[4], "NEW");
  w.type(inputs()[5], "1");
  row.querySelector("[data-env-remove]").click();
  w.send(state({ mcp: { servers: [{ name: "gh", command: ["npx"], env, status: "running" }] } }));
  assert.deepEqual(save(), { PLAIN: "a=b c", NEW: "1" });
});

// ---- the window and the page around it --------------------------------------

test("only the page around the frame is listened to", () => {
  const w = filled();
  w.send({ type: "workspace", name: "elsewhere", path: "/x" }, { source: {} });
  w.send({ type: "workspace", name: "elsewhere", path: "/x" }, { origin: "http://y" });
  assert.equal(w.one("#st-ws-name").textContent, "w");
});

test("a link the parent hands back opens without a way back, and only a web one", () => {
  const w = filled();
  const opened = [];
  w.page.open = (...args) => opened.push(args);
  w.send({ type: "openExternalFromFrame", url: "https://example.com/docs" });
  w.send({ type: "openExternalFromFrame", url: "javascript:alert(1)" });
  w.send({ type: "openExternalFromFrame", url: "file:///etc/passwd" });
  assert.deepEqual(opened, [["https://example.com/docs", "_blank", "noopener,noreferrer"]]);
});

test("a write this core does not have is a failed save, not a saved one", async () => {
  const s = await inChat({ "mcp.set_disabled": { error: { code: -32601, message: "method not found" } } });
  s.b.postFromFrame("settings-frame", { type: "setMCPDisabled", name: "gh", disabled: true, rid: 9 });
  await s.answer();
  const settled = s.posted.find((m) => m.type === "settled");
  assert.equal(settled.ok, false);
  assert.match(settled.error, /method not found/);
});

test("the reads that may be missing are the ones the pages say they need", () => {
  const needed = fs
    .readdirSync(path.join(root, "src", "settings"))
    .flatMap((f) => [...read(root, "src", "settings", f).matchAll(/needs: \[([^\]]*)\]/g)])
    .flatMap((m) => m[1].match(/[\w.]+/g));
  const listed = read(root, "src", "50-settings.js").match(/SETTINGS_READS = \[([^\]]*)\]/)[1].match(/[\w.]+/g);
  assert.deepEqual([...listed].sort(), [...new Set(needed)].sort());
});

test("a link is opened by the desktop shell where there is one", async () => {
  const invoked = [];
  const b = loadBundle({ tauri: { core: { invoke: async (name, args) => (["browser_installed", "browser_configure"].includes(name) ? [] : invoked.push(plain([name, args]))) } } });
  await tick();
  const posted = attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "openExternal", url: "https://example.com/d" });
  b.postFromFrame("settings-frame", { type: "openExternal", url: "file:///etc/passwd" });
  await tick();
  assert.deepEqual(invoked, [["browser_external", { url: "https://example.com/d", exe: "" }]]);
  assert.deepEqual(posted, []);
  const plainPage = loadBundle();
  await tick();
  const back = attachSettingsFrame(plainPage);
  plainPage.postFromFrame("settings-frame", { type: "openExternal", url: "https://example.com/d" });
  await tick();
  assert.deepEqual(back, [{ type: "openExternalFromFrame", url: "https://example.com/d" }]);
});

test("the page is told where to go before it is told it was opened", async () => {
  const s = await inChat();
  s.b.postFromFrame("settings-frame", { type: "ready" });
  await s.answer();
  const types = s.posted.map((m) => m.type);
  assert.ok(types.includes("opened"));
  // Nothing was asked for here; the order is read from the source.
  const source = read(root, "src", "50-settings.js");
  const ready = source.slice(source.indexOf('case "ready":'), source.indexOf('case "trust":'));
  assert.ok(ready.indexOf('type: "navigate"') < ready.indexOf('type: "opened"'), "opened comes first");
});

test("nothing behind the window takes the keyboard while it is up", async () => {
  const s = await inChat();
  const behind = () => ["project-rail", "rail-resizer", "work", "start-screen"].map((id) => Boolean(s.b.elementById(id).inert));
  s.b.elementById("rail-settings-modal").hidden = true;
  dispatch(s.b, { type: "openSettings" });
  assert.deepEqual(behind(), [true, true, true, true]);
  s.b.postFromFrame("settings-frame", { type: "backToChat" });
  await tick();
  assert.deepEqual(behind(), [false, false, false, false]);
});

test("what a core lacked is asked again of the core that answers the reconnect", async () => {
  const results = { "skill.list": { error: { code: -32601, message: "method not found" } } };
  const s = await inChat(results);
  s.b.postFromFrame("settings-frame", { type: "ready" });
  await s.answer();
  assert.deepEqual(s.posted.filter((m) => m.type === "host").pop().host.missing, ["skill.list"]);
  results["skill.list"] = {};
  s.b.socketFor("A").emit("close", {});
  await new Promise((r) => setTimeout(r, 5));
  s.b.open();
  await answerLast(s.b, "core.health", { workspace_root: "/A", project_id: "A" });
  await answerLast(s.b, "initialize", {});
  await answerLast(s.b, "session.start", { session_id: "s-A", restored: true });
  s.posted.length = 0;
  s.b.postFromFrame("settings-frame", { type: "reload" });
  await s.answer();
  assert.deepEqual(s.posted.filter((m) => m.type === "host").pop().host.missing, []);
});

// ---- how a page reads ---------------------------------------------------------

const pageOf = (w, id) => w.one(`[data-page="${id}"]`);
const headScope = (w, id) => pageOf(w, id).querySelector(".st-head-scope").textContent;

test("a page whose rows all belong to one place says so once, at its head", () => {
  const w = filled();
  for (const [id, said] of [["appearance", "All projects"], ["providers", "w"], ["index", "w"]]) {
    assert.equal(headScope(w, id), said, id);
    assert.ok(pageOf(w, id).querySelector(".st-page").classList.contains("st-one-scope"), id);
  }
  // The first project is named after the page was drawn.
  const late = loadWindow();
  late.send(state());
  late.send(host());
  late.send({ type: "workspace", name: "later", path: "/l" });
  assert.equal(headScope(late, "providers"), "later");
});

test("a provider that can be connected is not coloured, and one never asked is not called ready", () => {
  const w = filled();
  const pip = (key) => w.row("provider:" + key).querySelector(".st-pip");
  assert.equal(pip("q").textContent, "needs key");
  assert.equal(pip("q").className, "st-pip st-plain");
  const local = { key: "r", name: "Third", category: "Local", ready: true, configured: true, models: [] };
  const catalog = { providers: [...PROVIDERS, local], activeProvider: "p", activeModel: "old" };
  w.send(state({ providerCatalog: catalog }));
  assert.equal(pip("r").textContent, "not checked");
  assert.equal(pip("r").className, "st-pip");
  w.send({ type: "providerCatalog", catalog });
  assert.equal(pip("r").textContent, "ready");
  assert.equal(pip("r").className, "st-pip st-ok");
});

test("rereading a page and its models stand in one line, and both wait for a project", () => {
  const w = filled();
  for (const [id, act] of [["providers", "refreshModels"], ["roles", "refreshOrchModels"]]) {
    const head = pageOf(w, id).querySelector(".st-head");
    const button = head.querySelector(`[data-act="${act}"]`);
    assert.ok(button && head.querySelector('[data-act="reload"]'), id);
    assert.equal(Boolean(button.disabled), false);
  }
  w.send(host({ project: false, trust: null }));
  assert.equal(pageOf(w, "providers").querySelector('.st-head [data-act="refreshModels"]').disabled, true);
});

test("the sections of the open page are listed under it and lead to them", () => {
  const w = filled();
  w.send({ type: "navigate", section: "index" });
  const listed = () => w.all("[data-sect]").map((b) => b.textContent);
  const titles = pageOf(w, "index").querySelectorAll(".st-sect-title").map((t) => t.textContent);
  assert.ok(titles.length > 1);
  assert.deepEqual(listed(), titles);
  w.all("[data-sect]")[1].click();
  assert.equal(w.document.activeElement.textContent, titles[1]);
  w.send({ type: "navigate", section: "instructions" });
  assert.deepEqual(listed(), [], "one section needs no list");
  // A section a state takes away is not listed.
  w.send({ type: "navigate", section: "providers" });
  assert.equal(listed().length, 2);
  w.send({ type: "providerCatalog", catalog: { providers: [PROVIDERS[0]], activeProvider: "p", activeModel: "old" } });
  assert.deepEqual(listed(), []);
});

test("the list of sections steps aside for a search and comes back after it", () => {
  const w = filled();
  w.send({ type: "navigate", section: "index" });
  const listed = () => w.all("[data-sect]").length;
  assert.ok(listed() > 1);
  w.search("size");
  assert.equal(listed(), 0, "its entries would lead to a page that is not shown");
  w.send(state());
  w.search("");
  assert.ok(listed() > 1);
});

test("text a number field cannot read is not taken for an empty one", () => {
  const w = filled();
  w.posted.length = 0;
  const field = w.field("maxTokens");
  // What a browser gives for "4096e": no value, and the field says why.
  field.validity = { badInput: true };
  w.change(field, "");
  assert.deepEqual(w.posted, []);
  assert.match(w.status("maxTokens"), /number/);
});

test("the active provider is not green before it is heard from, nor without its key", () => {
  const w = filled();
  const pip = () => w.row("provider:p").querySelector(".st-pip");
  const catalog = (over) => ({ providers: [{ ...PROVIDERS[0], ...over }, PROVIDERS[1]], activeProvider: "p", activeModel: "old" });
  w.send(state({ providerCatalog: catalog() }));
  assert.equal(pip().textContent, "active");
  assert.equal(pip().className, "st-pip");
  w.send({ type: "providerCatalog", catalog: catalog() });
  assert.equal(pip().className, "st-pip st-ok");
  w.send({ type: "providerCatalog", catalog: catalog({ needs_key: true, api_key_set: false }) });
  assert.equal(pip().textContent, "needs key");
  assert.equal(pip().className, "st-pip st-warn");
});

test("a tool switched back while its save runs stays switched back", () => {
  const w = filled();
  for (const [open, type, tool, next] of [
    ["agent:reviewer", "upsertAgent", "write", { agents: { agents: [{ name: "reviewer", system_prompt: "review", tools: ["read", "write"] }], availableTools: ["read", "write", "grep"] } }],
    ["server:gh", "upsertMCP", "close_issue", { mcp: { servers: [{ name: "gh", command: ["npx", "gh"], allowed_tools: [], status: "running", tools: ["read_issue", "close_issue"], tool_count: 2 }] } }],
  ]) {
    w.open(open);
    const box = () => w.row(open).querySelector(`[data-tool="${tool}"]`);
    w.change(box(), true);
    w.row(open).querySelector(`[data-act="${type}"]`).click();
    w.change(box(), false);
    w.settle(type, true);
    w.send(state(next));
    assert.equal(box().checked, false, type);
  }
});

test("removing a variable leaves the focus where a held key presses nothing", () => {
  const w = filled();
  w.send(state({ mcp: { servers: [{ name: "gh", command: ["npx"], env: { A: "1", B: "2" }, status: "running" }] } }));
  w.open("server:gh");
  const row = w.row("mcpEnv:gh");
  for (const left of [1, 1]) {
    row.querySelector("[data-env-remove]").click();
    assert.equal(w.document.activeElement.tagName, "INPUT");
    assert.equal(row.querySelectorAll("[data-env-name]").length, left);
  }
  w.row("server:gh").querySelector('[data-act="upsertMCP"]').click();
  assert.deepEqual(w.last("upsertMCP").env, {});
});

test("a skill of the person's own is not said to belong to the project", () => {
  const w = filled();
  w.send({ type: "navigate", section: "skills" });
  const skills = [{ name: "mine", origin: "user" }, { name: "theirs", origin: "project" }, { name: "packed", origin: "pack:x" }];
  w.send(state({ skills }));
  const tag = (name) => w.row("skill:" + name).querySelector(".st-scope").getAttribute("data-scope");
  assert.deepEqual(["mine", "theirs", "packed"].map(tag), ["app", "project", "app"]);
  assert.equal(headScope(w, "plugins"), "");
  w.send(state({ skills: [skills[0]] }));
  assert.equal(headScope(w, "plugins"), "All projects");
  assert.doesNotMatch(w.row("skill:mine").textContent, /\buser\b/);
});

test("a coloured mark is drawn as its glyph, in the colour of the text", () => {
  const w = filled();
  w.page.__ORCH_ICON_BASE = "provider-icons";
  w.send(state({ providerCatalog: { providers: ["vllm", "openai"].map((key) => ({ key, name: key })), activeProvider: "", activeModel: "" } }));
  const logo = (key) => w.row("provider:" + key).querySelector(".st-logo").innerHTML;
  assert.match(logo("vllm"), /<svg/);
  assert.match(logo("vllm"), /currentColor/);
  assert.doesNotMatch(logo("vllm"), /<img|<rect|#F59E0B/i);
  assert.match(logo("openai"), /<img/);
});

// ---- opened at one provider -------------------------------------------------

/** The focus is in the open form of a provider's row. */
function atProvider(w, key) {
  assert.equal(w.shownPage(), "providers");
  assert.equal(w.row("provider:" + key).querySelector(".st-item-head").getAttribute("aria-expanded"), "true");
  assert.equal(w.document.activeElement, w.field("apiBase:" + key));
}

test("told of a provider before there are rows, the window goes to it once there are", () => {
  const w = loadWindow();
  w.send({ type: "workspace", name: "w", path: "/w" });
  w.send({ type: "navigate", section: "models", provider: "q" });
  w.send({ type: "opened" });
  w.send(state());
  w.send(host());
  atProvider(w, "q");
  // Once: a later state does not bring the person back.
  w.send({ type: "navigate", section: "answers" });
  w.send(state());
  assert.equal(w.shownPage(), "answers");
});

test("told of a provider while open, the window goes to it and keeps what was typed", () => {
  const w = filled();
  w.open("p");
  w.type(w.field("apiBase:p"), "http://half-typed");
  w.send({ type: "navigate", section: "answers" });
  w.send({ type: "navigate", section: "models", provider: "q" });
  w.send({ type: "opened" });
  atProvider(w, "q");
  assert.equal(w.field("apiBase:p").value, "http://half-typed");
});

test("a provider the window does not know leaves it at the section", () => {
  for (const provider of ["nobody", 'q"], [data-act="deleteMCP', "<img>", { key: "q" }, ""]) {
    const w = filled();
    w.send({ type: "navigate", section: "answers" });
    w.posted.length = 0;
    w.send({ type: "navigate", section: "models", provider });
    assert.equal(w.shownPage(), "providers", String(provider));
    for (const key of ["p", "q"]) {
      assert.equal(w.row("provider:" + key).querySelector(".st-item-head").getAttribute("aria-expanded"), "false", String(provider));
    }
    assert.deepEqual(w.posted, []);
  }
  // Nor is it kept for rows that come later.
  const early = loadWindow();
  early.send({ type: "navigate", section: "models", provider: "nobody" });
  early.send(state());
  early.send(host());
  early.send(state({ providerCatalog: { providers: [...PROVIDERS, { key: "nobody", name: "Late" }], activeProvider: "p" } }));
  assert.equal(early.row("provider:nobody").querySelector(".st-item-head").getAttribute("aria-expanded"), "false");
});

// ---- defaults, variables of several lines, what stays put --------------------

test("the default tier is picked among the tiers the config has", () => {
  const w = filled();
  const offered = () => w.field("orchDefaultTier").querySelectorAll("option").map((o) => o.value);
  const orchestra = (over) => state({ orchestra: { ...state().orchestra, ...over } });
  assert.deepEqual(offered(), ["lead", "complex", "focused", "micro"], "all four when it has none");
  w.send(orchestra({ tiers: ["complex", "focused"] }));
  assert.deepEqual(offered(), ["complex", "focused"]);
  assert.equal(w.field("orchDefaultTier").value, "focused");
  // A name is a name in either case, as the config reads it.
  w.send(orchestra({ tiers: ["Complex", "focused"], defaultTier: "complex" }));
  assert.equal(w.field("orchDefaultTier").value, "Complex");
  // One the config does not have is not shown as if it were picked.
  w.send(orchestra({ tiers: ["complex"], defaultTier: "focused" }));
  assert.deepEqual(offered(), ["", "complex"]);
  assert.equal(w.field("orchDefaultTier").value, "");
  // It stands for what is there, and is not something to pick: the core keeps
  // the tier it has when it is sent none.
  assert.equal(w.field("orchDefaultTier").querySelector("option").disabled, true);
  w.posted.length = 0;
  w.change(w.field("orchDefaultTier"), "");
  assert.equal(w.last("saveOrchestra"), undefined, "nothing is sent");
  assert.doesNotMatch(w.row("orchDefaultTier").textContent, /Saved|Saving/);
});

const PEM = "-----BEGIN KEY-----\nSECRETBODY\n-----END KEY-----";
const AWKWARD = { PEM, SPACED: "  a b  ", EQUALS: "k=v==", EMPTY: "" };
const withEnv = (env) => state({ mcp: { servers: [{ name: "gh", command: ["npx"], env, status: "running" }] } });

test("a value of several lines is covered, counted, and goes back as it came", () => {
  const w = filled();
  w.send(withEnv(AWKWARD));
  w.open("server:gh");
  const row = w.row("mcpEnv:gh");
  const names = () => row.querySelectorAll("[data-env-name]").map((i) => i.value);
  assert.deepEqual(names(), ["PEM", "SPACED", "EQUALS", "EMPTY"]);
  const onScreen = () => row.textContent + row.querySelectorAll("input, textarea").filter((i) => i.type !== "password" && !i.hidden).map((i) => i.value).join(" ");
  assert.doesNotMatch(onScreen(), /SECRETBODY/);
  assert.match(row.textContent, /3 lines/);
  const save = () => (w.row("server:gh").querySelector('[data-act="upsertMCP"]').click(), w.last("upsertMCP").env);
  assert.deepEqual(save(), AWKWARD);
  w.settle("upsertMCP", true);
  // A switch of a tool, or another row, leaves it alone.
  w.type(row.querySelectorAll("[data-env-value]")[1], "changed");
  assert.deepEqual(save(), { ...AWKWARD, SPACED: "changed" });
  w.settle("upsertMCP", true);
  w.send(withEnv(AWKWARD));
  // Shown, it is edited where lines can be.
  const show = row.querySelectorAll("[data-env-show]")[0];
  show.click();
  const area = row.querySelector("textarea");
  assert.equal(area.value, PEM);
  assert.equal(area.hidden, false);
  w.type(area, PEM + "\nmore");
  show.click();
  assert.equal(area.hidden, true);
  assert.doesNotMatch(onScreen(), /SECRETBODY/);
  assert.match(row.textContent, /4 lines/);
  assert.equal(save().PEM, PEM + "\nmore");
});

test("a variable's name goes without its outer spaces, and no name goes twice", () => {
  const w = filled();
  w.send(withEnv({ PLAIN: "  kept as is  " }));
  w.open("server:gh");
  const row = w.row("mcpEnv:gh");
  const inputs = () => row.querySelectorAll("input");
  const act = (name) => w.row("server:gh").querySelector(`[data-act="${name}"]`).click();
  const why = () => row.querySelectorAll("[data-env-why]").filter((n) => !n.hidden);
  row.querySelector("[data-env-add]").click();
  w.type(inputs()[2], " PLAIN ");
  w.type(inputs()[3], "second");
  w.posted.length = 0;
  act("upsertMCP");
  act("testMCP");
  assert.equal(w.last("upsertMCP"), undefined, "one of the two would be lost");
  assert.equal(w.last("testMCP"), undefined);
  assert.equal(why().length, 1);
  assert.match(why()[0].textContent, /PLAIN/);
  assert.equal(why()[0].parentNode.querySelector("[data-env-name]").value, " PLAIN ", "at the row that repeats it");
  w.type(inputs()[2], " OTHER ");
  assert.equal(why().length, 0, "typing a name takes the line away");
  act("upsertMCP");
  assert.deepEqual(w.last("upsertMCP").env, { PLAIN: "  kept as is  ", OTHER: "second" });
});

test("variables reach the core as they are, from the page and from the editor's text", async () => {
  const s = await inChat();
  const sent = async (env) => {
    s.b.postFromFrame("settings-frame", { type: "upsertMCP", name: "gh", command: "npx", env, rid: 1 });
    await s.answer();
    return plain([...s.b.sent].reverse().find((m) => m.method === "mcp.upsert").params.server.env);
  };
  assert.deepEqual(await sent(AWKWARD), AWKWARD);
  assert.deepEqual(await sent("A=1\nB=x=y"), { A: "1", B: "x=y" });
});

test("a check that did not happen is not coloured as one that passed", () => {
  const w = filled();
  w.open("q");
  w.row("provider:q").querySelector('[data-act="refreshModels"]').click();
  w.send({ type: "providerCatalog", probeKey: "q", catalog: { providers: PROVIDERS, activeProvider: "p", activeModel: "old" } });
  w.settle("refreshModels", true);
  const line = w.row("provider:q").querySelector(".st-actions").nextElementSibling;
  assert.match(line.textContent, /credentials/i);
  assert.equal(line.classList.contains("st-ok"), false, line.className);
});

test("checking a server keeps a tool switch that was not saved", () => {
  const w = filled();
  w.open("server:gh");
  const box = () => w.row("server:gh").querySelector('[data-tool="read_issue"]');
  w.change(box(), false);
  w.row("server:gh").querySelector('[data-act="testMCP"]').click();
  w.send({ type: "mcpTestResult", result: { name: "gh", ok: true, tools: ["read_issue", "close_issue"], elapsed: "1s" } });
  assert.equal(box().checked, false);
});

test("the focus stays on a section link when a state arrives", () => {
  const w = filled();
  w.one('[data-go="index"]').click();
  const link = w.all("[data-sect]")[1];
  link.focus();
  w.send(state());
  w.send(host());
  assert.ok(w.document.activeElement === w.all("[data-sect]")[1], "the focus fell off");
  assert.equal(w.document.activeElement.textContent, link.textContent);
});

test("a row's tag says what a page's head says", () => {
  const w = loadWindow();
  w.send(state({ skills: [{ name: "mine", origin: "user" }, { name: "theirs", origin: "project" }] }));
  w.send(host());
  // The project is named after its rows were drawn.
  w.send({ type: "workspace", name: "shop", path: "/shop" });
  const tag = (name) => w.row("skill:" + name).querySelector(".st-scope").textContent;
  assert.deepEqual(["mine", "theirs"].map(tag), ["All projects", "shop"]);
  w.open("server:gh");
  assert.equal(w.row("mcpEnv:gh").querySelector(".st-scope").textContent, "shop");
  assert.equal(headScope(w, "appearance"), "All projects");
});

// ---- from "Connect" in the message field to the open row ----------------------

/** A chat whose model list offers to connect a provider, and the press on it. */
async function pressConnect() {
  const b = loadBundle({ dom: true });
  await handshake(b);
  const posted = attachSettingsFrame(b);
  const reply = (method, result) => {
    for (const req of b.sent.filter((m) => m.method === method && m.id !== undefined && !m.answered)) {
      req.answered = true;
      b.deliver({ jsonrpc: "2.0", id: req.id, result });
    }
  };
  reply("runtime.get_llm", { model: "qwen", provider: "lmstudio", num_ctx: 20000 });
  await settled();
  const press = async () => {
    b.elementById("model-pill").click();
    await settled();
    reply("runtime.list_providers", { active_provider: "lmstudio", active_model: "qwen", providers: [{ key: "lmstudio", name: "LM Studio", category: "Local", api_base: "http://127.0.0.1:1234/v1", configured: true, active: true, ready: true }, { key: "mistral", name: "Mistral", category: "Cloud", api_base: "https://api.mistral.ai/v1", configured: true, needs_key: true, api_key_set: false, ready: false }] });
    await settled();
    byClass(byClass(b.body, "mp ui-popup")[0], "mp-row").find((r) => r.dataset.railKey[0] === "c").click();
    await settled();
  };
  const ready = async () => {
    b.postFromFrame("settings-frame", { type: "ready" });
    await settled();
  };
  /** What the frame was told about where to go and that it was opened. */
  const told = () => posted.splice(0).filter((m) => m.type === "navigate" || m.type === "opened");
  return { b, press, ready, told };
}

/** Give the settings page what the frame was told, then what the core says. */
function arrive(w, told) {
  for (const m of told) w.send(m);
  w.send(state({ providerCatalog: { providers: [...PROVIDERS, { key: "mistral", name: "Mistral", needs_key: true, models: [] }], activeProvider: "p" } }));
  w.send(host());
}

const LED = [{ type: "navigate", section: "models", provider: "mistral" }, { type: "opened" }];

test("Connect opens the provider's row, in settings that had not loaded yet", async () => {
  const s = await pressConnect();
  await s.press();
  assert.deepEqual(s.told(), [], "the page was not there to hear it");
  await s.ready();
  const told = s.told();
  assert.deepEqual(told, LED, "one message, before the page is told it was opened");
  const w = loadWindow();
  w.send({ type: "workspace", name: "w", path: "/w" });
  arrive(w, told);
  atProvider(w, "mistral");
});

test("Connect opens the provider's row in settings that are there already", async () => {
  const s = await pressConnect();
  dispatch(s.b, { type: "openSettings" });
  await s.ready();
  s.b.postFromFrame("settings-frame", { type: "backToChat" });
  await settled();
  s.told();
  await s.press();
  const told = s.told();
  assert.deepEqual(told, LED);
  // The page has its rows already.
  const w = filled();
  arrive(w, []);
  arrive(w, told);
  atProvider(w, "mistral");
});

test("a Connect pressed again before the settings loaded is not lost", async () => {
  const s = await pressConnect();
  await s.press();
  s.b.postFromFrame("settings-frame", { type: "backToChat" });
  await settled();
  await s.press();
  await s.ready();
  assert.deepEqual(s.told(), LED);
});

// ---- the browser ---------------------------------------------------------------

const browserState = (over = {}) => ({
  type: "browserState",
  browser: {
    desktop: true,
    can: { downloads: true, clear: true, gpc: true },
    agent: "off", open: "panel", local: "panel", engine: "google", full: "on", gpc: "off", ask: "off",
    engines: [["google", "Google"], ["bing", "Bing"]],
    installed: [{ name: "One", exe: "C:\\one.exe" }],
    folder: "", folderError: "",
    history: [{ url: "https://a.example/", title: "https://a.example/", at: 1000 }, { url: "https://b.example/docs", title: "https://b.example/docs" }],
    ...over,
  },
});

function browserWindow(over) {
  const w = loadWindow();
  w.send({ type: "host", host: { project: false } });
  w.send(browserState(over));
  w.one('[data-go="browser"]').click();
  return w;
}

const browserRows = (w) => w.one('[data-page="browser"]').querySelectorAll("[data-row]").map((r) => r.getAttribute("data-row"));

test("the browser's settings save as they change and show what the page around says", () => {
  const w = browserWindow();
  for (const [key, value, control] of [["agent", "on", true], ["open", "system", "system"], ["local", "C:\\one.exe", "C:\\one.exe"], ["engine", "bing", "bing"], ["full", "off", false], ["gpc", "on", true], ["ask", "on", true]]) {
    w.change(w.field("browser:" + key), control);
    const sent = w.last("browser");
    assert.deepEqual(sent, { type: "browser", act: "set", key, value, rid: sent.rid });
  }
  w.settle("browser", false, "too old");
  w.send(browserState());
  assert.equal(w.field("browser:ask").checked, false);
  assert.match(w.status("browser:ask"), /too old/);
  // A browser that is no longer there is said to be so, not shown as another.
  w.send(browserState({ open: "C:\\gone.exe" }));
  assert.match(w.field("browser:open").querySelectorAll("option").at(-1).textContent, /gone\.exe.*not installed/i);
});

test("clearing names what will be lost and asks once", () => {
  const w = browserWindow();
  w.one('[data-act="browserClear"]').click();
  const go = () => w.one('[data-act="browserClearGo"]');
  for (const kind of ["history", "site", "cache", "downloads"]) w.change(w.one(`[data-kind="${kind}"]`), kind === "cache");
  w.change(w.one("[data-hours]"), "24");
  go().click();
  const question = () => w.row("browser:clear-what").querySelector(".st-confirm span").textContent;
  assert.match(question(), /cached files/i);
  assert.match(question(), /24 hours/);
  assert.doesNotMatch(question(), /sign/i, "a cache holds no sign-in");
  assert.equal(w.last("browser"), undefined, "nothing goes before the answer");
  // Another choice takes the question back: it was about something else.
  w.change(w.one('[data-kind="site"]'), true);
  assert.equal(w.all("[data-yes]").length, 0);
  go().click();
  assert.match(question(), /signed out/i);
  w.one("[data-yes]").click();
  assert.deepEqual(w.last("browser"), { type: "browser", act: "clear", kinds: ["site", "cache"], hours: 24, rid: w.last("browser").rid });
  assert.equal(w.posted.filter((m) => m.type === "browser").length, 1);
  assert.match(w.status("browser:clear-what"), /Clearing/);
  w.settle("browser");
  assert.match(w.status("browser:clear-what"), /Cleared/);
  assert.ok(w.document.activeElement === go(), "the focus comes back from a button that was off meanwhile");
  go().click();
  w.one("[data-yes]").click();
  w.settle("browser", false, "busy");
  assert.match(w.status("browser:clear-what"), /Could not clear.*busy/);
  // Nothing chosen, nothing to ask about.
  for (const kind of ["site", "cache"]) w.change(w.one(`[data-kind="${kind}"]`), false);
  assert.ok(go().disabled);
});

test("the history is searched, opened, and forgotten row by row", () => {
  const w = browserWindow();
  w.one('[data-act="browserHistory"]').click();
  const urls = () => w.all("[data-visit]").map((r) => r.getAttribute("data-visit"));
  assert.equal(urls().length, 2);
  w.type(w.one("[data-history-search]"), "DOCS");
  assert.deepEqual(urls(), ["https://b.example/docs"]);
  w.one("[data-visit] [data-open-visit]").click();
  assert.deepEqual(w.last("browser"), { type: "browser", act: "open", url: "https://b.example/docs", rid: w.last("browser").rid });
  w.one("[data-visit] [data-forget]").click();
  assert.equal(w.last("browser").act, "forget");
  w.send(browserState({ history: [] }));
  assert.deepEqual(urls(), []);
  assert.match(w.one('[data-page="browser"]').textContent, /No pages/);
});

test("clearing the history asks once and gives the focus back, done or not", () => {
  const w = browserWindow();
  w.one('[data-act="browserHistory"]').click();
  const go = () => w.one('[data-act="browserHistoryClear"]');
  for (const ok of [true, false]) {
    go().click();
    w.one("[data-yes]").click();
    const sent = w.last("browser");
    assert.deepEqual(sent, { type: "browser", act: "clear", kinds: ["history"], hours: 0, rid: sent.rid });
    assert.ok(go().disabled);
    w.settle("browser", ok, "busy");
    assert.ok(w.document.activeElement === go());
  }
  assert.match(w.one('[data-page="browser"]').textContent, /Could not clear.*busy/);
});

test("in a plain browser the page says what needs the application", () => {
  const w = browserWindow({ desktop: false, can: null });
  const page = w.one('[data-page="browser"]');
  assert.deepEqual(browserRows(w), []);
  assert.equal(page.querySelectorAll("input, select, .st-switch").length, 0, "no dead switch");
  assert.match(page.textContent, /Orchestra application/);
  assert.match(page.textContent, /Where links open/);
  assert.ok(!w.search("links open").length, "nor does the search lead to one");
});

test("what this system's engine cannot do has no row", () => {
  const w = browserWindow({ can: { downloads: false, clear: false, gpc: false }, installed: [] });
  assert.deepEqual(browserRows(w), ["browser:agent", "browser:open", "browser:local", "browser:engine", "browser:full", "browser:history"]);
  assert.equal(w.field("browser:open").querySelectorAll("option").length, 2);
});

test("rows that are missing for a failed start are said to be, with the reason", () => {
  const w = browserWindow({ can: null, startError: "the panel did not answer" });
  const page = () => w.one('[data-page="browser"]').textContent;
  assert.match(page(), /downloads.*the panel did not answer/i);
  w.send(browserState());
  assert.doesNotMatch(page(), /did not answer/);
  assert.ok(browserRows(w).includes("browser:folder"));
  assert.doesNotMatch(browserWindow({ can: { downloads: false, clear: false, gpc: false } }).one('[data-page="browser"]').textContent, /did not/);
});

test("the hints say what the switch and the signal do not reach", () => {
  const page = browserWindow().one('[data-page="browser"]').textContent;
  assert.match(page, /new chat.*window that has just been opened/i);
  assert.match(page, /WebSocket.*may go without it/);
});

test("a folder that is gone is said to be, and the system's one can be taken back", () => {
  const w = browserWindow({ folder: "D:\\files", folderError: "D:\\files: there is no such folder" });
  assert.match(w.row("browser:folder").textContent, /D:\\files/);
  assert.match(w.status("browser:folder"), /cannot be used/);
  w.one('[data-act="browserFolder"]').click();
  assert.equal(w.last("browser").act, "folder");
  w.one('[data-act="browserFolderReset"]').click();
  assert.deepEqual(w.last("browser"), { type: "browser", act: "set", key: "folder", value: "", rid: w.last("browser").rid });
});

// ---- the application itself -----------------------------------------------------

/** The pages stand without a project: they are about the window. */
function appWindow(page, over) {
  const w = loadWindow();
  w.send({ type: "host", host: { project: false } });
  w.send(appState(over));
  w.one(`[data-go="${page}"]`).click();
  return w;
}
/** The keys of an action, as its button has them. */
const keysAt = (w, id) => w.row("key:" + id).querySelector(".st-btn-keys");
const pressIn = (w, more) => w.fire(w.document.activeElement || w.document.body, "keydown", { code: "Key" + more.key.toUpperCase(), ...more });

test("a clash of shortcuts is named where it is set", () => {
  const w = appWindow("shortcuts");
  keysAt(w, "map").focus();
  keysAt(w, "map").click();
  assert.equal(keysAt(w, "map").textContent, "Press the keys");
  // A modifier alone is the beginning of a shortcut.
  pressIn(w, { key: "Control", code: "ControlLeft", ctrlKey: true });
  assert.equal(w.last("app"), undefined);
  let reached = false;
  w.document.addEventListener("keydown", () => (reached = true));
  pressIn(w, { key: "j", ctrlKey: true });
  assert.equal(reached, false, "the key did what it does elsewhere as well");
  assert.deepEqual(w.last("app"), {
    type: "app", act: "press", id: "map", rid: w.last("app").rid,
    press: { key: "j", code: "KeyJ", ctrlKey: true, altGraph: false },
  });
  w.settle("app", false, "Ctrl J is taken: “Side panel”. Pick another.");
  w.send(appState());
  assert.equal(w.status("key:map"), "Ctrl J is taken: “Side panel”. Pick another.");
  assert.equal(w.status("key:panel"), "", "it was said at the other action");
  assert.equal(keysAt(w, "panel").textContent, "Ctrl J", "the keys were taken from their action");
  // It still listens; keys that are free end it and what was said.
  assert.equal(keysAt(w, "map").textContent, "Press the keys");
  pressIn(w, { key: "m", ctrlKey: true });
  // They may be the action's by now: what follows before the answer is not heard.
  pressIn(w, { key: "y", ctrlKey: true });
  assert.equal(w.last("app").press.key, "m");
  w.settle("app");
  w.send(appState({ keys: [{ id: "question", name: "Go to the question", group: "chat", keys: "Alt Q" }, { id: "map", name: "Map", group: "project", keys: "Ctrl M", own: true }, { id: "panel", name: "Side panel", group: "window", keys: "Ctrl J" }] }));
  assert.equal(keysAt(w, "map").textContent, "Ctrl M");
  assert.equal(w.status("key:map"), "");
});

test("the shortcuts are named in the language that was chosen", () => {
  const w = appWindow("shortcuts");
  // The pages are built anew before the page around has said the new names.
  w.send({ type: "language", lang: "ru" });
  w.send(appState({ keys: appState().app.keys.map((k) => (k.id === "map" ? { ...k, name: "Карта", keys: "Ctrl M", own: true } : k)) }));
  const row = w.row("key:map");
  assert.equal(row.querySelector(".st-row-name").textContent, "Карта");
  for (const b of row.querySelectorAll("button")) assert.match(b.getAttribute("aria-label"), /Карта/);
  for (const act of ["clearKey", "resetKey"]) assert.match(row.querySelector(`[data-act="${act}"]`).title, /Карта/);
});

test("Escape and leaving the button end the wait for keys, and the window stays", () => {
  const w = appWindow("shortcuts");
  for (const end of [() => pressIn(w, { key: "Escape", code: "Escape" }), () => (pressIn(w, { key: "Tab", code: "Tab" }), w.fire(keysAt(w, "panel"), "blur")), () => w.fire(keysAt(w, "panel"), "blur"), () => keysAt(w, "panel").click()]) {
    keysAt(w, "panel").focus();
    keysAt(w, "panel").click();
    assert.equal(keysAt(w, "panel").getAttribute("aria-pressed"), "true");
    end();
    assert.equal(keysAt(w, "panel").textContent, "Ctrl J");
    assert.equal(w.last("backToChat"), undefined, "the window was closed");
  }
  pressIn(w, { key: "x", ctrlKey: true });
  assert.equal(w.last("app"), undefined, "it listens after its end");
  w.escape();
  assert.ok(w.last("backToChat"));
});

test("a shortcut can be taken away and brought back, and so can all of them", () => {
  const w = appWindow("shortcuts");
  assert.equal(keysAt(w, "map").textContent, "Not set");
  assert.equal(w.row("key:map").querySelector('[data-act="clearKey"]').hidden, true);
  assert.equal(w.row("key:panel").querySelector('[data-act="resetKey"]').hidden, true);
  assert.equal(w.one('[data-act="resetKeys"]').closest(".st-sect").hidden, true, "there is nothing to bring back");
  w.row("key:panel").querySelector('[data-act="clearKey"]').click();
  assert.deepEqual([w.last("app").act, w.last("app").id], ["clearKey", "panel"]);
  w.settle("app");
  const gone = appState().app.keys.map((k) => (k.id === "panel" ? { ...k, keys: "", own: true } : k));
  w.send(appState({ keys: gone }));
  w.row("key:panel").querySelector('[data-act="resetKey"]').click();
  assert.deepEqual([w.last("app").act, w.last("app").id], ["resetKey", "panel"]);
  w.settle("app", false, "Ctrl J is taken: “Map”. Pick another.");
  assert.match(w.status("key:panel"), /is taken: “Map”/);
  w.one('[data-act="resetKeys"]').click();
  assert.equal(w.last("app").act, "resetKey", "all are dropped only once that is asked");
  w.one("[data-yes]").click();
  assert.equal(w.last("app").act, "resetKeys");
});

test("the key that sends is one choice, and the shortcuts name the same", () => {
  const w = appWindow("common");
  const pick = (key, v) => w.row(key).querySelector(`[data-value="${v}"]`);
  assert.match(w.row("app:send").querySelector(".st-row-hint").textContent, /Shift Enter/);
  pick("app:send", "ctrl").click();
  assert.deepEqual(w.last("app"), { type: "app", act: "set", key: "send", value: "ctrl", rid: w.last("app").rid });
  assert.equal(pick("app:send", "ctrl").getAttribute("aria-checked"), "true");
  // Not kept: back to what is so.
  w.settle("app", false, "the app could not keep the setting");
  assert.equal(pick("app:send", "enter").getAttribute("aria-checked"), "true");
  assert.match(w.status("app:send"), /Not saved.*could not keep/);
  w.send(appState({ send: { value: "ctrl", ctrl: "Ctrl Enter", send: "Ctrl Enter", line: "Enter" } }));
  const said = (key) => w.row("app:keys." + key).querySelector("kbd").textContent;
  assert.deepEqual([said("send"), said("line")], ["Ctrl Enter", "Enter"]);
  assert.equal(w.all('[data-page="shortcuts"] [data-value]').length, 0, "a second control for one setting");
  // The arrows move and choose nothing.
  const before = w.posted.length;
  pick("app:start", "new").focus();
  w.fire(pick("app:start", "new"), "keydown", { key: "ArrowRight" });
  assert.ok(w.document.activeElement === pick("app:start", "last"));
  assert.equal(w.posted.length, before);
});

test("the language is chosen in one place and changes once it is kept", () => {
  const w = appWindow("common");
  assert.equal(w.all('[data-row="uiLanguage"]').length, 1);
  w.change(w.field("uiLanguage"), "ru");
  assert.equal(w.one('[data-page="common"] h1').textContent, "General");
  w.settle("setLanguage", false, "the app could not keep the setting");
  assert.equal(w.field("uiLanguage").value, "");
  w.send({ type: "language", lang: "ru" });
  assert.equal(w.one('[data-page="common"] h1').textContent, "Общие");
});

test("a refusal of the browser stands on the page for as long as it is so", () => {
  const w = appWindow("notices");
  w.change(w.field("app:system"), true);
  assert.deepEqual([w.last("app").key, w.last("app").value], ["system", true]);
  const refused = appState({ notices: { ask: true, done: true, system: { where: "browser", on: false, refused: true } } });
  w.settle("app", false, "x");
  w.send(refused);
  assert.equal(w.field("app:system").checked, false);
  assert.match(w.status("app:system"), /refuses.*site settings/i);
  const later = loadWindow();
  later.send(refused);
  assert.match(later.status("app:system"), /refuses/, "it is said only to the one who has just pressed");
  // Allowed since in the browser's own settings.
  later.send(appState({ notices: { ask: true, done: true, system: { where: "browser", on: true, refused: false } } }));
  assert.equal(later.status("app:system"), "", "the refusal outlived itself");
  // Where there is none, there is no switch either.
  const none = appWindow("notices", { notices: { ask: true, done: true, system: { where: "none", on: false, refused: false } } });
  assert.ok(!none.row("app:system").querySelector("input"));
});

test("full access by default is asked about once and says what it means", () => {
  const w = appWindow("access");
  const pick = (v) => w.row("app:access").querySelector(`[data-value="${v}"]`);
  const asked = () => w.all('[role="alertdialog"]');
  assert.equal(asked().length, 0);
  pick("full").click();
  assert.match(asked()[0].textContent, /delete.*install.*without asking/i);
  assert.ok(w.document.activeElement === w.one("[data-no]"), "a key that is still down would say yes");
  assert.equal(w.last("app"), undefined);
  w.escape();
  assert.equal(asked().length, 0);
  assert.equal(w.last("backToChat"), undefined);
  pick("full").click();
  w.one("[data-yes]").click();
  assert.deepEqual(w.last("app"), { type: "app", act: "access", level: "full", rid: w.last("app").rid });
  w.settle("app");
  w.send(appState({ access: "full" }));
  assert.equal(pick("full").getAttribute("aria-checked"), "true");
  pick("auto").click();
  assert.equal(w.last("app").level, "auto", "less is asked about");
  const said = w.one('[data-page="access"]').textContent;
  assert.match(said, /Only chats started from now on/);
  assert.match(said, /not trusted/);
});

const arcWindow = (over) => appWindow("archive", over);
const titles = (w) => w.all('[data-page="archive"] .st-arc .st-row-name').map((n) => n.textContent);

test("the archive finds, returns, and asks before it deletes", () => {
  const w = arcWindow();
  assert.deepEqual(titles(w), ["Put away", "At work"]);
  w.type(w.one("[data-archive-search]"), "work");
  assert.deepEqual(titles(w), ["At work"]);
  w.one('.st-arc [data-act="delete"]').click();
  assert.match(w.one(".st-arc .st-confirm span").textContent, /stopped.*for good/);
  assert.equal(w.last("app"), undefined);
  w.one("[data-yes]").click();
  assert.deepEqual(w.last("app"), { type: "app", act: "delete", project: "A", chat: "a-2", rid: w.last("app").rid });
  w.settle("app", false, "Could not delete the chat: held");
  assert.match(w.one(".st-arc .st-status").textContent, /held/);
  w.type(w.one("[data-archive-search]"), "");
  w.one('.st-arc [data-act="unarchive"]').click();
  assert.deepEqual([w.last("app").act, w.last("app").chat], ["unarchive", "a-1"]);
  w.settle("app");
  const [a, b] = appState().app.archive;
  w.send(appState({ archive: [{ ...a, chats: a.chats.slice(1) }, b] }));
  assert.deepEqual(titles(w), ["At work"]);
  assert.match(w.status("app:archive"), /“Put away” is back in “alpha”/);
});

test("an empty archive says so only when all of it was read", () => {
  const b = { id: "B", name: "beta", chats: [], busy: false, error: "", partial: false };
  const words = (over) => {
    const w = arcWindow({ archive: [{ ...b, ...over }] });
    return w.one('[data-page="archive"]').textContent;
  };
  assert.match(words({}), /The archive is empty/);
  assert.doesNotMatch(words({ busy: true }), /is empty/);
  assert.match(words({ error: "no answer" }), /could not be read: no answer/);
  assert.doesNotMatch(words({ error: "no answer" }), /is empty/);
  assert.match(words({ partial: true }), /Not all chats/);
  assert.doesNotMatch(words({ partial: true }), /is empty/);
  const w = arcWindow({ archive: [{ ...b, partial: true }] });
  w.one('[data-act="relist"]').click();
  assert.deepEqual([w.last("app").act, w.last("app").project], ["relist", "B"]);
});
