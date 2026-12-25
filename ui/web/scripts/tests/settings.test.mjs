// The settings panel and its page.
//
// Run: node ui/web/scripts/tests/settings.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { miniDocument } from "../mini-dom.mjs";
import {
  loadBundle,
  dispatch,
  tick,
  handshakeFor,
  openBackground,
  plain,
  attachSettingsFrame,
  repoRoot,
} from "./harness.mjs";

/**
 * A model probe: runtime.list_providers asked to call every configured
 * provider's server for its models. The slow read — a provider on a host that
 * is down holds it for as long as the HTTP timeouts allow.
 */
const isModelProbe = (m) =>
  m.method === "runtime.list_providers" && m.id !== undefined && m.params && m.params.probe === true;

/** Minimal answers for the reads pushSettingsState makes. */
function settingsAnswer(method, model) {
  switch (method) {
    case "runtime.get_llm":
      return { provider: "lmstudio", api_base: "http://localhost:1234/v1", model };
    case "runtime.list_providers":
      return {
        providers: [{ key: "lmstudio", ready: true, active: true, current_model: model }],
        active_provider: "lmstudio",
        active_model: model,
      };
    default:
      return {};
  }
}

/** Answer every unanswered request on a project's socket except a model probe. */
function answerSettingsReads(b, projectId, model) {
  if (!b.__answered) {
    b.__answered = new Set();
  }
  const on = (m) => String(m.url).includes(`project=${encodeURIComponent(projectId)}`);
  for (const req of b.sent.filter((m) => m.id !== undefined && on(m) && !isModelProbe(m))) {
    if (b.__answered.has(req.url + ":" + req.id)) {
      continue;
    }
    b.__answered.add(req.url + ":" + req.id);
    b.deliverTo(projectId, { jsonrpc: "2.0", id: req.id, result: settingsAnswer(req.method, model) });
  }
}

function probedCatalog(model) {
  return {
    providers: [{ key: "lmstudio", ready: true, active: true, models: [{ id: model }], model_count: 1 }],
    active_provider: "lmstudio",
    active_model: model,
  };
}

test("the settings panel names the workspace at once and gets its state without waiting on the model probe", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const posted = attachSettingsFrame(b);

  // The frame has loaded and asks for its state.
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();

  // Nothing has been answered, and the panel already knows whose settings it
  // is showing: the name is in the project list, no round trip needed. It
  // used to go out only after every read had answered — so while a slow read
  // held the state back, the panel kept naming the project it was opened on
  // last, over this project's settings.
  const ws = posted.find((m) => m.type === "workspace");
  assert.ok(
    ws,
    "the workspace must be named before any RPC answers; posted: " + posted.map((m) => m.type).join(", ")
  );
  assert.equal(ws.name, "a");
  assert.equal(ws.path, "/a");

  // Answer every read but the model probe. The whole panel used to wait for
  // it — half a minute for a provider on a host that is down, showing
  // nothing new the entire time.
  answerSettingsReads(b, "A", "m-a");
  await tick();
  await tick();
  const state = posted.find((m) => m.type === "state");
  assert.ok(
    state,
    "the state must arrive without the probe; posted: " + posted.map((m) => m.type).join(", ")
  );
  assert.equal(state.workspaceRoot, "/a");
  assert.equal(state.llm.model, "m-a");

  // The probe is still asked for, and its answer lands as its own message —
  // the one the Refresh button's answer already arrives in.
  const probe = b.sent.find(isModelProbe);
  assert.ok(probe, "the model probe must still be asked for");
  b.deliverTo("A", { jsonrpc: "2.0", id: probe.id, result: probedCatalog("m-a") });
  await tick();
  const catalog = posted.find((m) => m.type === "providerCatalog");
  assert.ok(catalog, "the probed catalogue must reach the panel");
  assert.equal(catalog.catalog.providers[0].models.length, 1);
});

test("what the settings panel saves reaches the project's core", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const posted = attachSettingsFrame(b);

  // The fields as the panel's form sends them.
  b.postFromFrame("settings-frame", { type: "upsertMCP", name: "files", command: "npx files", env: "", allowed_tools: [], disabled: false });
  await tick();
  const saved = b.sent.find((m) => m.method === "mcp.upsert");
  assert.deepEqual(plain(saved.params.server), { name: "files", command: ["npx", "files"], disabled: false, allowed_tools: [] });
  b.deliverTo("A", { jsonrpc: "2.0", id: saved.id, result: { servers: [] } });
  await tick();
  assert.equal(posted.find((m) => m.type === "error"), undefined);
  assert.equal(posted.find((m) => m.type === "toast").key, "set.note.mcp_saved");
  // And the panel is given the new state.
  assert.ok(b.sent.some((m) => m.method === "mcp.list"));
});

test("a model probe answered after switching projects does not paint the other project's panel", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  const posted = attachSettingsFrame(b);

  // Settings opened on A: its reads answer, its probe hangs.
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();
  answerSettingsReads(b, "A", "m-a");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state" && m.llm.model === "m-a"), "A's state must show");
  const probeA = b.sent.find((m) => isModelProbe(m) && String(m.url).includes("project=A"));
  assert.ok(probeA, "A's probe must have gone out");

  // Over to B; settings opened again there.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  await tick();
  posted.length = 0;
  b.postFromFrame("settings-frame", { type: "reload" });
  await tick();
  const ws = posted.find((m) => m.type === "workspace");
  assert.ok(ws && ws.name === "b", "the panel must name B at once");
  answerSettingsReads(b, "B", "m-b");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state" && m.llm.model === "m-b"), "B's state must show");

  // A's probe comes back now. It is about A's providers; B's panel must not
  // take it.
  posted.length = 0;
  b.deliverTo("A", { jsonrpc: "2.0", id: probeA.id, result: probedCatalog("m-a") });
  await tick();
  assert.equal(
    posted.filter((m) => m.type === "providerCatalog").length,
    0,
    "A's late probe must be dropped"
  );

  // B's own probe lands.
  const probeB = b.sent.find((m) => isModelProbe(m) && String(m.url).includes("project=B"));
  assert.ok(probeB, "B's probe must have gone out");
  b.deliverTo("B", { jsonrpc: "2.0", id: probeB.id, result: probedCatalog("m-b") });
  await tick();
  const catalog = posted.find((m) => m.type === "providerCatalog");
  assert.ok(catalog, "B's probe must reach the panel");
  assert.equal(catalog.catalog.activeModel, "m-b");
});

// ---- settings opened before the core is up ----------------------------------

test("settings opened while the workspace is still coming up fill in once it is live", async () => {
  let opened = false;
  const entry = (state) => ({ id: "p-1", path: "/w1", name: "w1", state, sessions: 0 });
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [entry(opened ? "ready" : "closed")] }));
  await tick();
  await tick();
  b.setFetchResponder((url, init) => {
    if (url === "/api/projects" && init && init.method === "POST") {
      opened = true;
      return {};
    }
    return { projects: [entry(opened ? "ready" : "closed")] };
  });
  dispatch(b, { type: "switchProject", projectId: "p-1" });
  await tick();
  await tick();
  assert.ok(b.socketFor("p-1"), "the workspace's socket is being dialled");

  // The gear is reachable now, before the core has said a word. The markup
  // ships the dialog with the hidden attribute; the stub has to be told.
  b.elementById("rail-settings-modal").hidden = true;
  dispatch(b, { type: "openSettings" });
  const posted = attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();
  await tick();
  const note = posted.find((m) => m.type === "error");
  assert.ok(
    note && /still opening/.test(note.message),
    "the panel must say the workspace is opening; posted: " + JSON.stringify(posted)
  );
  assert.ok(posted.find((m) => m.type === "workspace" && m.name === "w1"), "and still name it");

  // Then the core comes up — and the panel is filled without being reopened.
  posted.length = 0;
  await handshakeFor(b, "p-1");
  await tick();
  assert.ok(
    posted.find((m) => m.type === "workspace" && m.name === "w1"),
    "the panel must be pushed again once the workspace is live; posted: " + posted.map((m) => m.type).join(", ")
  );
  answerSettingsReads(b, "p-1", "m-1");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state"), "and get its state");
});

// ---- the settings panel ----------------------------------------------------

/** The settings panel on its own: what it is told, what it asks for, what it shows. */
function loadSettings() {
  const document = miniDocument();
  const listeners = [];
  const posted = [];
  const page = {
    document,
    console,
    setTimeout,
    clearTimeout,
    navigator: { language: "en" },
    localStorage: { getItem: () => null, setItem() {} },
    requestAnimationFrame: (f) => setTimeout(f, 0),
    acquireVsCodeApi: () => ({ postMessage: (m) => posted.push(m), getState: () => null, setState() {} }),
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
  };
  page.window = page.parent = page;
  vm.createContext(page);
  vm.runInContext(fs.readFileSync(path.join(repoRoot, "ui/vscode/media/settings.bundle.js"), "utf8"), page);
  const id = (x) => document.getElementById(x);
  const send = (msg) => listeners.forEach((f) => f({ data: msg, source: page, origin: "null" }));
  const llm = (models) => ({
    activeProvider: "p",
    activeModel: "old",
    providers: [{ key: "p", name: "p", active: true, ready: true, current_model: "old", api_base: "http://x", models }],
  });
  return {
    id,
    send,
    posted,
    llm,
    state: (servers) =>
      send({
        type: "state",
        llm: {},
        prompt: {},
        agents: { agents: [] },
        index: {},
        skills: [],
        extension: {},
        providerCatalog: llm(undefined),
        mcp: { servers },
        mcpCatalog: { entries: [] },
      }),
    openServer: (n) => id("mcpList").querySelectorAll(".mcp-installed-row-main")[n].click(),
    toolBoxes: () => id("mcpToolsList").querySelectorAll("input"),
    /** What Save sends as the server's allow-list. */
    savedTools: () => {
      posted.length = 0;
      id("saveMCP").click();
      const sent = posted.find((m) => m.type === "upsertMCP");
      return sent && plain(sent.allowed_tools);
    },
  };
}

const limited = { name: "gh", command: ["npx", "gh"], allowed_tools: ["read_*"] };

test("Save keeps a server's allowed tools that nobody has switched", () => {
  for (const [what, server] of [
    ["off", { ...limited, disabled: true, status: "disabled" }],
    ["its tools still loading", { ...limited, status: "error" }],
    ["its tools known, one allowed by a pattern", { ...limited, status: "running", tools: ["read_issue", "close_issue"] }],
  ]) {
    const s = loadSettings();
    s.state([server]);
    s.openServer(0);
    assert.deepEqual(s.savedTools(), ["read_*"], what);
  }
});

test("the switches of a server's tools say what is allowed, and Save sends what they say", () => {
  const s = loadSettings();
  const server = { ...limited, status: "running", tools: ["read_issue", "close_issue"] };
  s.state([server]);
  s.openServer(0);
  assert.deepEqual(s.toolBoxes().map((b) => b.checked), [true, false]);
  s.toolBoxes()[1].checked = true;
  assert.deepEqual(s.savedTools(), [], "every tool of a known list is all of them");

  s.openServer(0);
  s.toolBoxes()[0].checked = false;
  s.toolBoxes()[1].checked = true;
  assert.deepEqual(s.savedTools(), ["close_issue"]);

  // No tool at all has no word in the config: an empty list allows every one.
  s.openServer(0);
  s.toolBoxes()[0].checked = false;
  assert.equal(s.savedTools(), undefined, "all switched off was saved as all allowed");
});

test("the tools of one server are not drawn in another's form", () => {
  const s = loadSettings();
  s.state([
    { ...limited, status: "error" },
    { name: "docs", command: ["npx", "docs"], allowed_tools: ["search"], disabled: true, status: "disabled" },
  ]);
  s.openServer(0);
  assert.equal(s.posted.find((m) => m.type === "testMCP").name, "gh");
  s.openServer(1);
  s.send({ type: "mcpTestResult", result: { ok: true, name: "gh", tools: ["read_issue"] } });
  assert.deepEqual(s.toolBoxes().map((b) => b.getAttribute("data-tool")), ["search"]);
  assert.deepEqual(s.savedTools(), ["search"]);
});

test("a model picked while the providers are asked for theirs stays picked", () => {
  const s = loadSettings();
  s.state([]);
  s.id("modelSearch").value = "new-model";
  (s.id("modelSearch").listeners.input || []).forEach((f) => f({ target: s.id("modelSearch") }));
  s.id("modelList").querySelector("button").click();
  assert.equal(s.id("model").value, "new-model");
  s.send({ type: "providerCatalog", catalog: s.llm([{ id: "old" }, { id: "new-model" }]) });
  assert.equal(s.id("model").value, "new-model");
  // Read again after Save, the panel shows what the core has.
  s.state([]);
  assert.equal(s.id("model").value, "old");
});

test("the panel stops saying that models load when they could not be had", () => {
  const s = loadSettings();
  s.state([]);
  s.send({ type: "modelsBusy", busy: true });
  assert.match(s.id("modelsStatus").textContent, /Loading/);
  s.send({ type: "modelsBusy", busy: false });
  assert.doesNotMatch(s.id("modelsStatus").textContent, /Loading/);
});

test("the panel sends an address and a key only when they were typed, and keeps what is being typed", () => {
  const open = () => {
    const s = loadSettings();
    const provider = { ...s.llm([{ id: "old" }]).providers[0], api_key: "made-up-stored", api_key_set: true };
    const catalog = { ...s.llm(undefined), providers: [provider] };
    const type = (id, value) => {
      s.id(id).value = value;
      (s.id(id).listeners.input || []).forEach((f) => f({ target: s.id(id) }));
    };
    const sent = (button) => {
      s.posted.length = 0;
      s.id(button).click();
      const m = s.posted.find((p) => p.type === button);
      return [m.apiBase, m.apiKey];
    };
    s.state([]);
    s.send({ type: "providerCatalog", catalog });
    return { ...s, catalog, type, sent };
  };
  for (const button of ["saveModels", "refreshModels"]) {
    let s = open();
    assert.equal(s.id("apiKey").value, "made-up-stored", "the stored key is shown beside its own address");
    assert.deepEqual(s.sent(button), ["", ""], button + ": nothing was typed, and the core has both");

    s.type("apiBase", "http://y");
    assert.equal(s.id("apiKey").value, "", "the stored key is not for the typed address");
    assert.deepEqual(s.sent(button), ["http://y", ""], button + ": an address typed over the stored one");
    s.send({ type: "providerCatalog", catalog: s.catalog });
    assert.deepEqual(s.sent(button), ["http://y", ""], button + ": and the providers answered meanwhile");

    s.type("apiKey", "made-up-typed");
    s.send({ type: "providerCatalog", catalog: s.catalog });
    assert.deepEqual(s.sent(button), ["http://y", "made-up-typed"], button + ": a key typed for the typed address");

    s = open();
    s.type("apiBase", "http://y");
    s.type("apiKey", "made-up-stored");
    assert.deepEqual(s.sent(button), ["http://y", "made-up-stored"], button + ": the same key, typed again for it");

    s = open();
    s.catalog.providers[0].api_key = "";
    s.state([]);
    s.type("apiKey", "made-up-typed");
    s.send({ type: "providerCatalog", catalog: s.catalog });
    assert.deepEqual(s.sent(button), ["", "made-up-typed"], button + ": the first key, and a late answer");

    s = open();
    s.type("apiKey", "made-up-typed");
    s.type("apiBase", "http://y");
    assert.deepEqual(s.sent(button), ["http://y", "made-up-typed"], button + ": the key typed first");
  }
});
