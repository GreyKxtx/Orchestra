// The web client's settings window on its own, for the tests of its pages: what
// it is told, what it asks for, and what is on it.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { miniDocument } from "../mini-dom.mjs";
import { plain, root } from "./harness.mjs";

const read = (...p) => fs.readFileSync(path.join(...p), "utf8");

/** The page of the settings window: what it is told, what it asks for, what it shows. */
export function loadWindow() {
  const document = miniDocument();
  const html = read(root, "static", "settings.html");
  document.parseInto(document.body, html.slice(html.indexOf("<body>") + 6, html.indexOf('<script src="settings.bundle.js">')));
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
    localStorage: { getItem: () => null, setItem() {} },
    location: { origin: "http://x" },
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
  };
  page.window = page;
  page.parent = { postMessage: (m) => posted.push(plain(m)) };
  vm.createContext(page);
  vm.runInContext(read(root, "static", "settings.bundle.js"), page);

  const all = (s) => document.body.querySelectorAll(s);
  const one = (s) => {
    const n = document.body.querySelector(s);
    assert.ok(n, "nothing on the page matches " + s);
    return n;
  };
  const send = (msg, from = {}) => listeners.forEach((f) => f({ data: plain(msg), source: page.parent, origin: "http://x", ...from }));
  const fire = (node, type, more) => node.dispatchEvent({ type, ...more });
  const row = (key) => one(`[data-row="${key}"]`);
  const w = {
    page,
    document,
    posted,
    send,
    all,
    one,
    row,
    fire,
    /** The control of a row. */
    field: (key) => row(key).querySelector("input, textarea, select"),
    type(node, value) {
      node.value = value;
      fire(node, "input");
    },
    change(node, value) {
      if (node.getAttribute("type") === "checkbox" || node.type === "checkbox") node.checked = value;
      else node.value = value;
      fire(node, "input");
      fire(node, "change");
    },
    open: (key) => one(`[data-open="${key}"]`).click(),
    /** The last message of a type the page posted. */
    last: (type) => [...posted].reverse().find((m) => m.type === type),
    settle: (type, ok = true, error, more) => send({ type: "settled", rid: w.last(type).rid, ok, error, ...more }),
    status: (key) => row(key).querySelector(".st-status").textContent,
    shownPage: () => all("[data-page]").find((p) => !p.hidden)?.getAttribute("data-page"),
    pages: () => all("[data-go]").map((b) => b.getAttribute("data-go")),
    escape: () => fire(document.body, "keydown", { key: "Escape" }),
    search(q) {
      w.type(one("#st-search"), q);
      return all(".st-result").map((r) => r.querySelector(".st-row-name").textContent);
    },
  };
  return w;
}

export const PROVIDERS = [
  { key: "p", name: "Local One", category: "Local", active: true, ready: true, configured: true, current_model: "old", api_base: "http://one", models: [{ id: "old" }, { id: "new", context_tokens: 128000 }, { id: "nomic-embed" }] },
  { key: "q", name: "Cloud Two", category: "Cloud", needs_key: true, models: [] },
];

const role = (key) => ({ key, label: key, provider: "", model: "old", models: ["old"] });

/** Everything SettingsHost sends, with something in every list. */
export function state(over = {}) {
  return {
    type: "state",
    llm: { temperature: 0.2, maxTokens: 0, timeoutS: 60, promptFamily: "local", multimodal: false },
    prompt: { content: "be brief" },
    agents: { agents: [{ name: "reviewer", system_prompt: "review", tools: ["read"] }], availableTools: ["read", "write", "grep"] },
    mcp: { servers: [{ name: "gh", command: ["npx", "gh"], allowed_tools: ["read_*"], status: "running", tools: ["read_issue", "close_issue"], tool_count: 2 }] },
    index: { excludeDirs: [".git", "node_modules"], contextLimitKB: 64, limits: { max_files: 100 }, embed: { batch_size: 16, semantic_auto_explore: true }, graph: { available: true, files: 3 } },
    skills: [{ name: "debugger", description: "finds the cause", origin: "user" }],
    providerCatalog: { providers: PROVIDERS, activeProvider: "p", activeModel: "old" },
    orchestra: { roles: ["planner", "focused", "embed"].map(role), defaultTier: "focused", maxWorkerRetries: 3, maxWorkerVerifyRetries: 1, workerVerifyEnabled: true, workerLLMVerifyEnabled: false, mainProvider: "p" },
    workspaceRoot: "/w",
    mcpCatalog: {
      entries: [
        { id: "files", name: "files", title: "Files", description: "read files", command: "npx files /w", homepage: "http://docs", source: "local", group: "popular", publisher: "Example" },
        { id: "hub", name: "hub", title: "Hub", description: "pull requests", command: "npx hub", env: ["TOKEN="], keys: ["TOKEN"], envRequired: true, group: "dev", publisher: "Example" },
        { id: "wiki", name: "wiki", title: "Wiki", description: "pages", url: "https://wiki.example/mcp", oauth: true, group: "docs", publisher: "Example" },
      ],
    },
    ...over,
  };
}

/** A project that is trusted, on a core that has every method. */
export const host = (over = {}) => ({ type: "host", host: { project: true, missing: [], trust: { trusted: true, enforced: true, ignored: [] }, turnRunning: false, ...over } });

export function filled(over = {}) {
  const w = loadWindow();
  w.send({ type: "workspace", name: "w", path: "/w" });
  w.send(state(over));
  w.send(host());
  return w;
}
