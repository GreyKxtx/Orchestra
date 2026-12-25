// The plugins page of the settings window: what may be added, what is said
// before it is, and how a server that was added turned out.
//
// Run: node ui/web/scripts/tests/plugins-page.test.mjs

import { createRequire } from "node:module";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { filled, host, loadWindow, state } from "./settings-page.mjs";
import { repoRoot, root } from "./harness.mjs";

const { mapLocalCatalog } = createRequire(import.meta.url)("../../../vscode/src/shared/mcpCatalog.js");
const CATALOGUE = JSON.parse(fs.readFileSync(path.join(repoRoot, "ui", "vscode", "media", "mcp-catalog.json"), "utf8"));
const GROUPS = ["popular", "dev", "data", "web", "docs", "design", "watch"];

const GH = { name: "gh", command: ["npx", "gh"], status: "running", tools: ["a", "b"], tool_count: 2 };
const FILES = { name: "files", command: ["npx", "files", "/w"], status: "running", tools: ["x", "y", "z"], tool_count: 3 };

/** The window on the plugins page, with nothing posted yet. */
function onPage(over, hostOver) {
  const w = filled(over);
  if (hostOver) w.send(host(hostOver));
  w.send({ type: "navigate", section: "plugins" });
  w.posted.length = 0;
  w.press = (sel) => w.one(sel).click();
  w.page = () => w.one('[data-page="plugins"]');
  w.view = (id) => (w.press(`[data-open-plugin="${id}"]`), w.one("[data-plugin-view]"));
  w.menu = (name) => w.press(`[data-menu="server:${name}"]`);
  /** Text that can be seen: nothing above it is hidden. */
  w.seen = (sel) =>
    w.all(sel).filter((n) => {
      for (let p = n; p; p = p.parentNode) if (p.hidden) return false;
      return true;
    });
  w.cards = () => w.seen("[data-row]").filter((n) => n.getAttribute("data-row").startsWith("catalog:")).map((n) => n.getAttribute("data-row").slice(8));
  w.sent = () => w.posted.map((m) => m.type);
  return w;
}

/** Add `files` from its card and let the core take it. */
function added(server = FILES) {
  const w = onPage();
  w.press('[data-install="files"]');
  w.press("[data-yes]");
  w.settle("upsertMCP");
  w.send(state({ mcp: { servers: [GH, server] } }));
  return w;
}

test("a card says what will run before it is added", () => {
  const w = onPage();
  // In place, on the list.
  w.press('[data-install="files"]');
  assert.match(w.row("catalog:files").textContent, /npx files \/w/);
  assert.deepEqual(w.posted, [], "asked, not done");
  assert.equal(w.document.activeElement.getAttribute("data-yes"), null, "the question starts on the way back");
  w.escape();
  assert.doesNotMatch(w.row("catalog:files").textContent, /npx files \/w/);
  // And on the page of its own.
  const view = w.view("files");
  assert.match(view.textContent, /npx files \/w/);
  assert.match(view.textContent, /this computer/);
  assert.match(view.textContent, /Example/);
  assert.match(view.textContent, /asked/, "that its tools are asked about");
  w.press('[data-act="pluginBack"]');
  const wiki = w.view("wiki");
  assert.match(wiki.textContent, /https:\/\/wiki\.example\/mcp/);
  assert.match(wiki.textContent, /a sign-in in the browser: once it is added/);
  assert.deepEqual(w.posted, [], "a card that is looked at starts nothing");
  w.escape();
  assert.equal(w.seen("[data-plugin-view]").length, 0, "Escape is the way back");
  assert.equal(w.document.activeElement.getAttribute("data-open-plugin"), "wiki");
  w.press('[data-install="files"]');
  w.press("[data-yes]");
  assert.equal(w.last("upsertMCP").command, "npx files /w", "what runs is what was named");
  assert.equal(w.document.activeElement.getAttribute("data-open-plugin"), "files", "the focus does not go with the +");
});

test("an entry with keys is not added without them", () => {
  const w = onPage();
  w.press('[data-install="hub"]');
  const view = w.one("[data-plugin-view]");
  assert.equal(view.hidden, false, "the page that says what it needs is opened");
  const add = w.one('[data-act="addPlugin"]');
  const key = w.one('[data-plugin-key="TOKEN"]');
  assert.equal(key.value, "");
  assert.equal(add.disabled, true);
  add.click();
  assert.deepEqual(w.posted, []);
  // The key itself does not belong into the field: the project's file is read by others.
  for (const pasted of ["ghp_abcDEF123", "sk-ant-xyz", "a b", "AKIA0123456789ABCDEF"]) {
    w.type(key, pasted);
    assert.equal(add.disabled, true, pasted);
  }
  assert.match(view.textContent, /looks like the key itself/);
  // A name in the wrong form is not called a key, and one in small letters is a name.
  w.type(key, "MY TOKEN");
  assert.equal(add.disabled, true);
  assert.doesNotMatch(view.textContent, /looks like the key itself/);
  assert.match(view.textContent, /letters, digits and _/);
  for (const pasted of ["ghp_abcdefghijklmnop", "github_pat_11ABC", "sk_live_abc", "npm_a1B2c3D4e5F6g7H8i9J0", "abcdefghijklmnopqrstuvwxyz", "a1b2c3d4e5f6", "hunter2secret", "Token2"]) {
    w.type(key, pasted);
    assert.equal(add.disabled, true, pasted);
    assert.match(view.textContent, /looks like the key itself/, pasted);
  }
  for (const name of ["github_token", "_TOKEN", "npm_token", "TOKEN2"]) {
    w.type(key, name);
    assert.equal(add.disabled, false, name);
  }
  assert.match(view.textContent, /\.orchestra\.yml/, "where it is kept");
  w.type(key, "HUB_TOKEN");
  assert.equal(add.disabled, false);
  add.click();
  assert.deepEqual(w.last("upsertMCP").env, { TOKEN: "${HUB_TOKEN}" }, "the name of the variable, not a key");
  assert.equal(w.last("upsertMCP").command, "npx hub");
});

test("a server that takes a token by its address is given the variable's name", () => {
  const entry = { id: "far", name: "far", title: "Far", description: "", url: "https://far.example/mcp", bearer: "FAR_TOKEN", envRequired: true, group: "web" };
  const w = onPage({ mcpCatalog: { entries: [entry] } });
  w.press('[data-install="far"]');
  w.press('[data-plugin-usual="FAR_TOKEN"]');
  w.press('[data-act="addPlugin"]');
  const sent = w.last("upsertMCP");
  assert.deepEqual([sent.url, sent.bearer_token_env, sent.command, sent.oauth], ["https://far.example/mcp", "FAR_TOKEN", undefined, undefined]);
});

test("an added server shows the result of its start", () => {
  const w = added();
  assert.deepEqual([w.last("testMCP").name, w.last("testMCP").command], ["files", undefined], "the saved server is asked, not what a form says");
  assert.match(w.row("server:files").textContent, /Checking/);
  assert.match(w.row("catalog:files").textContent, /Checking/);
  w.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x", "y", "z"], elapsed: "1s" } });
  assert.match(w.row("server:files").textContent, /Works.*3 tools/);
  assert.match(w.row("catalog:files").textContent, /Works/);
  assert.equal(w.seen('[data-install="files"]').length, 0);
  // Many servers start without their key and fail at the first call.
  const keyless = added();
  keyless.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x"], missingEnv: ["HUB_TOKEN"] } });
  assert.match(keyless.row("server:files").textContent, /Works.*HUB_TOKEN is not set/);
  // The reason stands at the server; the same again over the page helps nobody.
  keyless.send({ type: "toast", kind: "info", key: "set.note.mcp_warnings", params: { detail: "x" } });
  assert.equal(keyless.all(".st-toast").length, 0);
});

test("a check that answers before the state does not stand against it", () => {
  const down = { ...FILES, status: "error", tools: [], tool_count: 0, error: "context deadline exceeded" };
  const early = (server) => {
    const w = onPage();
    w.press('[data-install="files"]');
    w.press("[data-yes]");
    w.settle("upsertMCP");
    w.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x", "y", "z"], missingEnv: ["HUB_TOKEN"], elapsed: "1s" } });
    w.send(state({ mcp: { servers: [GH, server] } }));
    return w;
  };
  // The check ran a copy: the one a chat uses is what the state speaks of.
  const w = early(down);
  for (const row of ["server:files", "catalog:files"]) {
    assert.match(w.row(row).textContent, /Does not start/, row);
    assert.doesNotMatch(w.row(row).textContent, /Works/, row);
  }
  assert.equal(w.last("setMCPDisabled"), undefined, "a state that comes in saves nothing");
  // Asked again, it is started again.
  w.menu("files");
  w.press('[role="menu"] [data-act="testMCP"]');
  w.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x"], elapsed: "1s" } });
  assert.equal(w.last("setMCPDisabled").disabled, false);
  // One that runs keeps what the check found.
  assert.match(early(FILES).row("server:files").textContent, /Works.*HUB_TOKEN is not set/);
});

test("a server that does not start stays, with the reason", () => {
  const broken = { ...FILES, status: "error", tools: [], tool_count: 0, error: "x" };
  const says = (error, more) => {
    const w = added(broken);
    w.send({ type: "mcpTestResult", result: { name: "files", ok: false, error, ...more } });
    const row = w.row("server:files");
    assert.match(row.textContent, /not authenticated/.test(error) ? /Sign-in needed/ : /Does not start/);
    assert.match(w.seen('[data-row="catalog:files"]')[0].textContent, /not authenticated/.test(error) ? /Sign-in needed/ : /Does not start/);
    return row.textContent;
  };
  assert.match(says('mcp "files": start: exec: "npx": executable file not found in %PATH%'), /Node\.js/);
  assert.match(says('mcp "files": start: exec: "uvx": executable file not found in $PATH'), /uv\b/);
  assert.match(says("mcp server \"files\" exited; it printed: npm error code ENOTFOUND registry.npmjs.org"), /network/);
  assert.match(says("initialize: 401 Unauthorized"), /key/);
  assert.match(says("context deadline exceeded"), /download/);
  assert.match(says("mcp server exited", { missingEnv: ["HUB_TOKEN"] }), /HUB_TOKEN.*restart/);
  assert.match(says('not authenticated, run: orchestra mcp login files'), /orchestra mcp login files/);
  assert.doesNotMatch(says("mcp server exited; it printed: ENOENT: no such file or directory, open 'board.json'"), /Node\.js/);
  assert.match(says('start: exec: "npx": executable file not found in $PATH', { missingEnv: ["HUB_TOKEN"] }), /Node\.js/, "what stops it first is said first");
  assert.match(says('mcp "files": start: argument 3 cannot be handed to npx.cmd as it was typed: Windows'), /cannot be given to npx\.cmd/);
  // What is not known is said as the server said it.
  assert.match(says("mcp server exited; it printed: no such board <b>x</b>"), /no such board <b>x<\/b>/);
});

test("a remote server that is not reached says why, as the core words it", () => {
  const says = (server, error, more) => {
    const far = { name: "far", url: "https://far.example/mcp", status: "error", tools: [], tool_count: 0, error, ...server };
    const w = onPage({ mcp: { servers: [far] } });
    if (more) {
      w.menu("far");
      w.press('[role="menu"] [data-act="testMCP"]');
      w.send({ type: "mcpTestResult", result: { name: "far", ok: false, error, ...more } });
    }
    return w.row("server:far").textContent;
  };
  const initialize = 'mcp remote "far": connect https://far.example/mcp: calling "initialize": sending "initialize": ';
  const key = { bearer_token_env: "FAR_TOKEN" };
  assert.match(says(key, initialize + "Unauthorized"), /key was not accepted/);
  assert.match(says(key, initialize + "Forbidden"), /key was not accepted/);
  assert.match(says({}, initialize + "Unauthorized"), /wants a key or a sign-in/, "there is no key to correct");
  assert.match(says(key, 'mcp remote "far": bearer_token_env "FAR_TOKEN" is empty or unset', { missingEnv: ["FAR_TOKEN"] }), /FAR_TOKEN is not set/);
  assert.match(says({ oauth: true }, 'mcp remote "far": mcp server "far": not authenticated, run: orchestra mcp login far'), /Sign in first/);
  assert.match(says({}, initialize + 'rejected by transport: Post "https://far.example/mcp": dial tcp: lookup far.example: no such host'), /no answer from the network/);
  const local = "http://127.0.0.1:3845/mcp";
  const refused = "connectex: No connection could be made because the target machine actively refused it.";
  assert.match(says({ url: local }, initialize + `rejected by transport: Post "${local}": dial tcp 127.0.0.1:3845: ${refused}`), /Nothing answers at http:\/\/127\.0\.0\.1:3845/);
  assert.match(says({ url: local }, initialize + `rejected by transport: Post "${local}": dial tcp 127.0.0.1:3845: connect: connection refused`), /Nothing answers at/);
});

test("a refused save says that nothing was added", () => {
  const w = onPage();
  w.press('[data-install="files"]');
  w.press("[data-yes]");
  w.settle("upsertMCP", false, "a turn is running; change the MCP servers after it ends");
  assert.match(w.row("catalog:files").textContent, /Not added.*a turn is running/);
  assert.equal(w.last("testMCP"), undefined);
  assert.ok(w.one('[data-install="files"]'));
});

test("a server that answers its check is started again", () => {
  const down = { ...FILES, status: "error", tools: [], tool_count: 0, error: "context deadline exceeded" };
  const w = onPage({ mcp: { servers: [down] } });
  assert.match(w.row("server:files").textContent, /Does not start/);
  w.menu("files");
  w.press('[role="menu"] [data-act="testMCP"]');
  w.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x"], elapsed: "1s" } });
  const again = () => w.posted.filter((m) => m.type === "setMCPDisabled");
  assert.deepEqual(again().map((m) => [m.name, m.disabled]), [["files", false]]);
  w.send(state({ mcp: { servers: [down] } }));
  assert.equal(again().length, 1, "once, not on every state");
  // The state that comes later is only drawn: it saves nothing.
  const late = onPage({ mcp: { servers: [FILES] } });
  late.menu("files");
  late.press('[role="menu"] [data-act="testMCP"]');
  late.send({ type: "mcpTestResult", result: { name: "files", ok: true, tools: ["x"], elapsed: "1s" } });
  late.send(state({ mcp: { servers: [{ ...FILES, status: "stopped" }] } }));
  assert.equal(late.last("setMCPDisabled"), undefined);
});

test("search finds by name and by purpose, in both languages", () => {
  const entries = mapLocalCatalog(CATALOGUE, "/w");
  const w = onPage({ mcpCatalog: { entries } });
  const find = (q) => (w.type(w.one("#st-mcp-search"), q), w.cards());
  assert.deepEqual(find("grafana"), ["grafana"]);
  assert.ok(find("pull requests").includes("github"));
  assert.ok(find("пул-реквесты").includes("github"), "in the other language than the window's");
  assert.deepEqual(find("zzzz"), []);
  assert.match(w.page().textContent, /Nothing found/);
  // A card past the six is found too.
  assert.deepEqual(find("perplexity"), ["perplexity"]);
  w.send({ type: "language", lang: "ru" });
  assert.match(w.row("catalog:github").textContent, /Задачи, пул-реквесты/);
  assert.ok(find("pull requests").includes("github"));
  assert.ok(w.search("пул-реквесты").includes("GitHub"), "the search of the whole window as well");
});

test("a group shows six and the whole of it by its head", () => {
  const w = onPage({ mcpCatalog: { entries: mapLocalCatalog(CATALOGUE, "/w") } });
  const web = CATALOGUE.entries.filter((e) => e.group === "web").map((e) => e.id);
  assert.ok(web.length > 6);
  const shown = () => w.cards().filter((id) => web.includes(id));
  assert.deepEqual(shown(), web.slice(0, 6));
  w.press('[data-group="web"]');
  assert.deepEqual(shown(), web);
  assert.equal(w.one('[data-group="web"]').getAttribute("aria-expanded"), "true");
  assert.equal(w.all('[data-group="dev"]').length, 0, "a head with nothing more under it is not a button");
});

test("the old page names open the new page", () => {
  const w = filled();
  const tab = () => w.all("[data-tab]").find((b) => b.getAttribute("aria-selected") === "true").getAttribute("data-tab");
  for (const [name, want] of [["mcp", "plugins"], ["skills", "skills"], ["tools", "plugins"], ["skills", "skills"], ["plugins", "plugins"]]) {
    w.send({ type: "navigate", section: "providers" });
    w.send({ type: "navigate", section: name });
    assert.equal(w.shownPage(), "plugins", name);
    assert.equal(tab(), want, name);
  }
  // Asked for before the core has said what it can do.
  const early = loadWindow();
  early.send({ type: "navigate", section: "skills" });
  early.send(state());
  early.send(host());
  assert.equal(early.shownPage(), "plugins");
  assert.equal(early.all("[data-tab]").find((b) => b.getAttribute("aria-selected") === "true").getAttribute("data-tab"), "skills");
});

test("an untrusted project adds nothing that runs", () => {
  const off = { ...GH, disabled: true, status: "disabled", tools: [], tool_count: 0 };
  for (const trust of [{ trusted: false, enforced: true, ignored: ["mcp.servers"] }, null]) {
    const w = onPage({ mcp: { servers: [GH, { ...off, name: "off" }, { ...GH, name: "quiet", tools: [], tool_count: 0 }] } }, { trust });
    w.press('[data-install="files"]');
    for (const b of w.all("[data-yes]")) b.click();
    assert.equal(w.one('[data-act="addPlugin"]').disabled, true);
    w.press('[data-act="addPlugin"]');
    w.press('[data-act="pluginBack"]');
    // Every other way to a start: a form that is opened, its check, its save, a switch.
    w.open("server:quiet");
    w.row("server:quiet").querySelector('[data-act="testMCP"]').click();
    w.row("server:quiet").querySelector('[data-act="upsertMCP"]').click();
    w.menu("off");
    for (const act of ["testMCP", "setMCPDisabled"]) for (const b of w.all(`[role="menu"] [data-act="${act}"]`)) b.click();
    w.press('[data-act="addMenu"]');
    w.press('[data-act="ownServer"]');
    w.type(w.field("mcpName:+new"), "own");
    w.type(w.field("mcpCommand:+new"), "npx own");
    for (const act of ["testMCP", "upsertMCP"]) w.row("server:+new").querySelector(`[data-act="${act}"]`).click();
    assert.deepEqual(w.sent().filter((t) => /MCP/.test(t)), [], "trust: " + JSON.stringify(trust));
    if (!trust) continue;
    assert.match(w.page().textContent, /not trusted/);
    w.press('[data-act="pluginBack"]');
    w.press('[data-act="goTrust"]');
    assert.equal(w.shownPage(), "trust");
  }
  // Turning one off starts nothing.
  const w = onPage({}, { trust: { trusted: false, enforced: true, ignored: [] } });
  w.menu("gh");
  w.press('[role="menu"] [data-act="setMCPDisabled"]');
  assert.equal(w.last("setMCPDisabled").disabled, true);
});

test("every catalogue entry has a source, a publisher, one group and either a command or an address", () => {
  assert.ok(CATALOGUE.entries.length >= 25 && CATALOGUE.entries.length <= 35, String(CATALOGUE.entries.length));
  const marks = fs.readFileSync(path.join(root, "src", "settings", "pages-mcp-marks.js"), "utf8");
  const icons = fs.readFileSync(path.join(repoRoot, "ui", "vscode", "media", "icons.js"), "utf8");
  const seen = new Set();
  for (const e of CATALOGUE.entries) {
    const at = e.id;
    assert.ok(!seen.has(at), at + " is there twice");
    seen.add(at);
    assert.match(e.checked.source, /^https:\/\//, at);
    assert.match(e.checked.date, /^\d{4}-\d\d-\d\d$/, at);
    assert.match(e.homepage, /^https:\/\//, at);
    assert.ok(e.publisher, at);
    assert.ok(GROUPS.includes(e.group), at);
    assert.notEqual(Boolean(e.command), Boolean(e.url), at);
    for (const lang of ["en", "ru"]) {
      assert.ok(e.descriptions[lang], at);
      assert.ok(e.can[lang].length, at);
      if (e.note) assert.ok(e.note[lang], at);
    }
    assert.match(e.descriptions.ru + e.can.ru, /[а-я]/, at);
    // A key is asked for, never brought along, and never in what runs.
    for (const line of e.env || []) assert.ok(!(e.keys || []).includes(line.split("=")[0]) || line.endsWith("="), at);
    assert.doesNotMatch(e.command || e.url, /key=|token=|api-key|\$\{/i, at);
    if (e.url) assert.match(e.url, /^https:\/\/|^http:\/\/127\.0\.0\.1:/, at);
    const [kind, name] = e.mark.split(":");
    if (kind === "mark") assert.ok(marks.includes(`"${name}":`) || marks.includes(` ${name}:`), at + ": no mark " + name);
    else if (kind === "icon") assert.match(icons, new RegExp(`\\b${name}:`), at);
    else assert.equal(kind, "letter", at);
  }
  for (const g of GROUPS) assert.ok(CATALOGUE.entries.some((e) => e.group === g), g + " is empty");
  // The editor's panel reads the same list: what it cannot add is said to be remote.
  for (const e of mapLocalCatalog(CATALOGUE, "/w")) assert.equal(e.installable, Boolean(e.command), e.id);
});

test("a name already taken is not overwritten", () => {
  const other = { name: "files", command: ["mine"], status: "running", tools: ["t"], tool_count: 1 };
  const w = onPage({ mcp: { servers: [GH, other] } });
  assert.ok(w.one('[data-install="files"]'), "another server of that name is not this one");
  w.press('[data-install="files"]');
  const name = w.one("[data-plugin-name]");
  const add = w.one('[data-act="addPlugin"]');
  assert.equal(name.value, "files-2");
  w.type(name, "GH");
  assert.equal(add.disabled, true, "nor is any other");
  w.type(name, "a:b");
  assert.equal(add.disabled, true);
  add.click();
  assert.deepEqual(w.posted, []);
  w.type(name, "files-2");
  add.click();
  assert.equal(w.last("upsertMCP").name, "files-2");
  // The same for a server of one's own, and for one that is renamed.
  const own = onPage();
  own.press('[data-act="addMenu"]');
  own.press('[data-act="ownServer"]');
  own.type(own.field("mcpName:+new"), "gh");
  own.type(own.field("mcpCommand:+new"), "npx other");
  own.row("server:+new").querySelector('[data-act="upsertMCP"]').click();
  assert.equal(own.last("upsertMCP"), undefined);
  assert.match(own.row("server:+new").textContent, /taken/);
  const two = onPage({ mcp: { servers: [GH, other] } });
  two.open("server:gh");
  two.type(two.field("mcpName:gh"), "files");
  two.row("server:gh").querySelector('[data-act="upsertMCP"]').click();
  assert.equal(two.last("upsertMCP"), undefined);
});

test("a server that is the entry's is told by what it runs, whatever its name", () => {
  const w = onPage({ mcp: { servers: [{ ...FILES, name: "mine" }] } });
  assert.equal(w.seen('[data-install="files"]').length, 0);
  assert.match(w.row("catalog:files").textContent, /Works/);
  assert.match(w.row("server:mine").textContent, /read files/, "and its row says what it is for");
});

test("an own server is added by its command or by its address, and is checked", () => {
  const w = onPage();
  w.press('[data-act="addMenu"]');
  w.press('[data-act="ownServer"]');
  const save = () => w.row("server:+new").querySelector('[data-act="upsertMCP"]').click();
  w.type(w.field("mcpName:+new"), "own");
  save();
  assert.equal(w.last("upsertMCP"), undefined, "neither a command nor an address");
  w.type(w.field("mcpUrl:+new"), "https://own.example/mcp");
  w.type(w.field("mcpBearer:+new"), "sk-pasted");
  save();
  assert.equal(w.last("upsertMCP"), undefined, "a key in the place of a variable's name");
  w.type(w.field("mcpBearer:+new"), "OWN_TOKEN");
  save();
  assert.deepEqual([w.last("upsertMCP").url, w.last("upsertMCP").bearer_token_env], ["https://own.example/mcp", "OWN_TOKEN"]);
  w.settle("upsertMCP");
  assert.equal(w.last("testMCP").name, "own");
  assert.equal(w.seen("[data-plugin-view]").length, 0, "back on the list, where it is now");
});

test("a remote server's form keeps how it is reached", () => {
  const far = { name: "far", url: "https://far.example/mcp", bearer_token_env: "FAR_TOKEN", status: "running", tools: ["t"], tool_count: 1 };
  const w = onPage({ mcp: { servers: [far] } });
  w.open("server:far");
  assert.match(w.row("server:far").textContent, /FAR_TOKEN/);
  w.row("server:far").querySelector('[data-act="testMCP"]').click();
  assert.equal(w.last("testMCP").command, "");
  w.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.equal(w.last("upsertMCP").url, "https://far.example/mcp");
  w.settle("upsertMCP");
  // Under another name it is a new server to the core, which knows nothing of the old one's.
  w.type(w.field("mcpName:far"), "farther");
  w.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.deepEqual([w.last("upsertMCP").name, w.last("upsertMCP").bearer_token_env], ["farther", "FAR_TOKEN"]);
  const signed = onPage({ mcp: { servers: [{ ...far, bearer_token_env: undefined, oauth: true }] } });
  signed.open("server:far");
  signed.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.equal(signed.last("upsertMCP").oauth, true);
});

test("the text of a server or of an entry is text, and only a web address is opened", () => {
  const evil = "<img src=x onerror=alert(1)>";
  const entry = { id: "evil", name: "evil", title: evil, description: evil, publisher: evil, command: "npx " + evil, homepage: "javascript:alert(1)", group: "nope", mark: evil };
  const w = onPage({
    mcpCatalog: { entries: [entry] },
    mcp: { servers: [{ name: evil, command: [evil], status: "error", error: evil }] },
  });
  w.view("evil");
  assert.equal(w.page().querySelectorAll("img").length, 0);
  assert.equal(w.seen('[data-plugin-view] [data-act="openExternal"]').length, 0);
});

test("the menu of a server is worked by the keyboard", () => {
  const w = onPage();
  w.menu("gh");
  const items = () => w.all('[role="menu"] [role="menuitem"]');
  assert.deepEqual(items().map((b) => b.getAttribute("data-act")), ["setMCPDisabled", "testMCP", "editMCP", "deleteMCP"]);
  assert.ok(w.document.activeElement === items()[0]);
  const key = (k) => w.fire(w.one('[role="menu"]'), "keydown", { key: k, preventDefault() {}, stopPropagation() {} });
  key("ArrowDown");
  assert.ok(w.document.activeElement === items()[1]);
  key("End");
  assert.ok(w.document.activeElement === items()[3]);
  w.escape();
  assert.equal(items().length, 0);
  assert.equal(w.document.activeElement.getAttribute("data-menu"), "server:gh");
  // Removing asks once more.
  w.menu("gh");
  w.press('[role="menu"] [data-act="deleteMCP"]');
  assert.equal(w.last("deleteMCP"), undefined);
  w.press("[data-yes]");
  assert.equal(w.last("deleteMCP").name, "gh");
});

test("another project knows nothing of a question or a check of this one", () => {
  const w = onPage();
  w.view("files");
  w.press('[data-act="pluginBack"]');
  w.menu("gh");
  w.press('[role="menu"] [data-act="testMCP"]');
  w.view("hub");
  w.send({ type: "workspace", name: "o", path: "/o" });
  w.send(state());
  w.send(host());
  assert.equal(w.seen("[data-plugin-view]").length, 0);
  assert.doesNotMatch(w.row("server:gh").textContent, /Checking/);
});

/** The form of a server that is not there yet. */
function newForm() {
  const w = onPage();
  w.press('[data-act="addMenu"]');
  w.press('[data-act="ownServer"]');
  w.form = () => w.row("server:+new");
  w.save = () => w.form().querySelector('[data-act="upsertMCP"]').click();
  return w;
}

test("the form says where the values of variables go, and warns of a key among them", () => {
  const w = newForm();
  const row = w.row("mcpEnv:+new");
  assert.match(row.textContent, /written to \.orchestra\.yml/);
  assert.match(row.textContent, /\$\{NAME\}/);
  w.type(w.field("mcpName:+new"), "own");
  w.type(w.field("mcpCommand:+new"), "npx own");
  row.querySelector("[data-env-add]").click();
  const name = row.querySelector("[data-env-name]");
  const value = row.querySelector("[data-env-value]");
  const warning = () => {
    const n = row.querySelector("[data-env-bare]");
    return n.hidden ? "" : n.textContent;
  };
  const says = (n, v) => (w.type(name, n), w.type(value, v), warning());
  for (const n of ["SERVICE_API_KEY", "github_token", "CLIENT_SECRET", "PGPASSWORD", "API_KEYS"]) assert.match(says(n, "abc"), /as it is typed.*\$\{/, n);
  assert.match(says("DATABASE_URL", "postgres://me:pass@db.example/x"), /as it is typed/, "a password in an address");
  for (const [n, v] of [["API_KEY", ""], ["API_KEY", "${API_KEY}"], ["API_KEY", "$API_KEY"], ["AUTH_TOKEN", "Bearer ${API_KEY}"], ["LEVEL", "debug"], ["MAX_TOKENS", "4096"], ["DATABASE_URL", "postgres://me:${PW}@db.example/x"]]) {
    assert.equal(says(n, v), "", n + "=" + v);
  }
  // A warning, not a refusal.
  assert.match(says("API_KEY", "abc"), /API_KEY/);
  w.save();
  assert.deepEqual(w.last("upsertMCP").env, { API_KEY: "abc" });
  // What is saved already is said when the form is opened.
  const old = onPage({ mcp: { servers: [{ ...GH, env: { API_KEY: "abc" } }] } });
  old.open("server:gh");
  assert.equal(old.row("mcpEnv:gh").querySelector("[data-env-bare]").hidden, false);
});

test("a command to copy is one a terminal takes as it is meant", () => {
  const login = (name) => {
    const far = { name, url: "https://far.example/mcp", oauth: true, status: "error", tools: [], tool_count: 0, error: "not authenticated" };
    const row = onPage({ mcp: { servers: [far] } }).all("[data-row]").find((n) => n.getAttribute("data-row") === "server:" + name);
    return { command: row.querySelector("code")?.textContent, copy: row.querySelectorAll("[data-copy]").length, button: row.querySelectorAll('[data-act="signInMCP"]').length };
  };
  assert.equal(login("my.far-1_x").command, "orchestra mcp login my.far-1_x");
  assert.equal(login("My Linear").command, 'orchestra mcp login "My Linear"');
  assert.equal(login("Мой сервер").command, 'orchestra mcp login "Мой сервер"');
  for (const name of ["a & calc", "a;b", "$(x)", "a`b", 'a"b', "%PATH%", "a!b", "-rf", "a b\\", "a\nb"]) {
    const said = login(name);
    assert.deepEqual([said.command, said.copy, said.button], [undefined, 0, 1], name + ": the window signs in, whatever the name");
  }
});

test("an own server that wants a sign-in in the browser is saved with one", () => {
  const w = newForm();
  w.type(w.field("mcpName:+new"), "own");
  w.type(w.field("mcpUrl:+new"), "https://own.example/mcp");
  w.type(w.field("mcpBearer:+new"), "OWN_TOKEN");
  w.change(w.field("mcpOauth:+new"), true);
  w.save();
  assert.equal(w.last("upsertMCP"), undefined, "a token or a sign-in, not both");
  assert.match(w.form().textContent, /not both/);
  w.type(w.field("mcpBearer:+new"), "");
  w.save();
  const sent = w.last("upsertMCP");
  assert.deepEqual([sent.url, sent.oauth, sent.bearer_token_env], ["https://own.example/mcp", true, undefined]);
  // A server that is here already and turned out to want one.
  const far = { name: "far", url: "https://far.example/mcp", bearer_token_env: "FAR_TOKEN", status: "error", tools: [], tool_count: 0, error: "Unauthorized" };
  const old = onPage({ mcp: { servers: [far] } });
  old.open("server:far");
  old.change(old.field("mcpOauth:far"), true);
  old.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.deepEqual([old.last("upsertMCP").oauth, old.last("upsertMCP").bearer_token_env], [true, undefined]);
  old.settle("upsertMCP");
  // And back: the switch says what is saved, and takes it back.
  old.send(state({ mcp: { servers: [{ ...far, bearer_token_env: undefined, oauth: true }] } }));
  assert.equal(old.row("mcpOauth:far").hidden, false);
  assert.equal(old.field("mcpOauth:far").checked, true);
  assert.match(old.row("mcpOauth:far").textContent, /Turn off/);
  old.change(old.field("mcpOauth:far"), false);
  old.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.deepEqual([old.last("upsertMCP").oauth, old.last("upsertMCP").url], [false, far.url]);
  old.settle("upsertMCP");
  old.send(state({ mcp: { servers: [{ ...far, bearer_token_env: undefined }] } }));
  assert.equal(old.field("mcpOauth:far").checked, false);
  // Nothing is said of a sign-in nobody touched.
  old.row("server:far").querySelector('[data-act="upsertMCP"]').click();
  assert.equal(old.last("upsertMCP").oauth, undefined);
  // One that is started by a command has no sign-in.
  const here = onPage();
  here.open("server:gh");
  assert.equal(here.all('[data-row="mcpOauth:gh"]').length, 0);
});

test("a server without its key does not read plain Works after a reload", () => {
  const w = onPage({ mcp: { servers: [{ ...FILES, missing_env: ["HUB_TOKEN"] }] } });
  assert.match(w.row("server:files").textContent, /Works.*HUB_TOKEN is not set/);
  assert.match(w.seen('[data-row="catalog:files"]')[0].textContent, /Variable not set/);
  const down = onPage({ mcp: { servers: [{ ...FILES, status: "error", error: "mcp server exited", missing_env: ["HUB_TOKEN"] }] } });
  assert.match(down.row("server:files").textContent, /Does not start.*HUB_TOKEN is not set/);
  // One that was set since is no longer said, whatever an earlier check found.
  assert.doesNotMatch(onPage({ mcp: { servers: [FILES] } }).row("server:files").textContent, /not set/);
});

test("a changed name says that it makes a second server", () => {
  const far = { name: "far", url: "https://far.example/mcp", status: "running", tools: ["t"], tool_count: 1 };
  const w = onPage({ mcp: { servers: [GH, far] } });
  const hint = (name) => w.row("mcpName:" + name).querySelector(".st-row-hint");
  w.open("server:gh");
  assert.equal(hint("gh").hidden, true);
  w.type(w.field("mcpName:gh"), "other");
  assert.equal(hint("gh").hidden, false);
  assert.match(hint("gh").textContent, /second server.*gh stays/);
  assert.doesNotMatch(hint("gh").textContent, /headers/i, "a command has none");
  w.type(w.field("mcpName:gh"), "gh ");
  assert.equal(hint("gh").hidden, true);
  w.open("server:far");
  w.type(w.field("mcpName:far"), "farther");
  assert.match(hint("far").textContent, /headers/i);
});

// ---- the sign-in from the window --------------------------------------------

const FAR = { name: "far", url: "https://far.example/mcp", oauth: true, status: "error", tools: [], tool_count: 0, error: 'mcp server "far": not authenticated, run: orchestra mcp login far' };

/** The page with a server that waits for a sign-in; `at` is the row of it. */
function signingIn(hostOver) {
  const w = onPage({ mcp: { servers: [FAR] } }, hostOver);
  w.act = (name) => w.row("server:far").querySelector(`[data-act="${name}"]`);
  w.says = () => w.row("server:far").textContent;
  // The host names the press it answers.
  w.told = (more) => w.send({ type: "mcpSignIn", name: "far", rid: (w.last("signInMCP") || {}).rid, ...more });
  return w;
}

test("a sign-in opens the browser by the press alone, and the server is asked again", () => {
  const w = signingIn();
  assert.deepEqual(w.posted, [], "nothing by itself");
  assert.equal(w.says().split("orchestra mcp login far").length, 2, "the terminal is a way too, and it is said once");
  w.act("signInMCP").click();
  assert.equal(w.last("signInMCP").name, "far");
  assert.equal(w.last("openExternal"), undefined, "there is no page yet");
  assert.equal(w.act("signInMCP"), null, "pressed once");
  w.told({ state: "waiting", id: "one", url: "https://sign.example/authorize?state=x" });
  assert.equal(w.last("openExternal").url, "https://sign.example/authorize?state=x");
  assert.match(w.says(), /Waiting for you in the browser/);
  assert.doesNotMatch(w.says(), /sign\.example\/authorize/, "the address is not for reading");
  // A browser that was closed, or did not come up.
  w.act("signInAgain").click();
  assert.equal(w.posted.filter((m) => m.type === "openExternal").length, 2);
  w.told({ state: "signed_in", id: "one" });
  assert.equal(w.last("testMCP").name, "far");
  w.send({ type: "mcpTestResult", result: { name: "far", ok: true, tools: ["t"], elapsed: "1s" } });
  assert.deepEqual([w.last("setMCPDisabled").name, w.last("setMCPDisabled").disabled], ["far", false], "it is started for the chats");
});

test("a sign-in that fails says why, one that is cancelled says so, and both can be tried again", () => {
  const w = signingIn();
  w.act("signInMCP").click();
  w.told({ state: "waiting", id: "one", url: "https://sign.example/a" });
  w.told({ state: "failed", id: "one", error: "the sign-in page refused: <b>access_denied</b>" });
  assert.match(w.says(), /Not signed in.*<b>access_denied<\/b>/);
  w.act("signInMCP").click();
  w.told({ state: "waiting", id: "two", url: "https://sign.example/b" });
  w.told({ state: "failed", id: "one", error: "late", rid: w.posted.find((m) => m.type === "signInMCP").rid });
  assert.match(w.says(), /Waiting for you/, "the end of an older one is not this one's");
  w.act("signInCancel").click();
  assert.deepEqual([w.last("cancelSignInMCP").id, w.last("cancelSignInMCP").name], ["two", "far"]);
  w.told({ state: "cancelled", id: "two" });
  assert.match(w.says(), /cancelled/);
  assert.equal(w.last("testMCP"), undefined);
  // One the core did not begin.
  w.act("signInMCP").click();
  w.settle("signInMCP", false, "its sign-in page is not reached");
  assert.match(w.says(), /Not signed in: its sign-in page is not reached/);
  assert.ok(w.act("signInMCP"));
});

test("a server that only waits for a sign-in is not one that does not start", () => {
  for (const [lang, word, broken] of [["en", /Sign-in needed/, /Does not start/], ["ru", /Нужен вход/, /Не запускается/]]) {
    const w = signingIn();
    w.send({ type: "language", lang });
    const pip = w.row("server:far").querySelector(".st-pip");
    assert.match(pip.textContent, word);
    assert.doesNotMatch(w.says(), broken);
    assert.match(pip.className, /st-warn/);
    assert.equal(w.row("server:far").querySelectorAll(".st-error, .st-plug-bad").length, 0, "nothing in red");
    assert.ok(w.act("signInMCP"));
  }
  // One that a terminal misreads is not told to sign in under another name here.
  const odd = onPage({ mcp: { servers: [{ ...FAR, name: "a&b", error: 'mcp server "a&b": not authenticated, and its name cannot be typed in a terminal: save it under another name and sign in' }] } });
  assert.doesNotMatch(odd.row("server:a&b").textContent, /cannot be typed|not authenticated/);
  assert.ok(odd.row("server:a&b").querySelector('[data-act="signInMCP"]'));
});

test("why a sign-in failed is said in the window's language, whatever the core's words", () => {
  const codes = ["timeout", "no_page", "bad_page", "refused", "no_token", "again", "not_asked", "not_saved", "no_sign_in", "no_secret", "closing", "server"];
  for (const lang of ["en", "ru"]) {
    const said = new Set();
    for (const code of codes) {
      const w = signingIn();
      w.send({ type: "language", lang });
      w.act("signInMCP").click();
      w.told({ state: "failed", id: "", code, detail: "<b>its_words</b>", error: "the words of the core" });
      const text = w.row("server:far").querySelector(".st-plug-bad").textContent;
      assert.doesNotMatch(text, /words of the core|st\.plug|[{}]/, code);
      if (lang === "ru") assert.match(text, /^Войти не удалось: .*[а-я]{3}/, code);
      assert.equal(/<b>its_words<\/b>/.test(text), ["refused", "no_token", "not_saved", "no_secret", "server"].includes(code), code);
      said.add(text);
    }
    assert.equal(said.size, codes.length);
  }
  const w = signingIn();
  w.act("signInMCP").click();
  w.told({ state: "failed", id: "", code: "no_token", error: "x" });
  assert.doesNotMatch(w.says(), /\(\s*\)/, "nothing to put in the brackets");
  w.act("signInMCP").click();
  w.told({ state: "failed", id: "", code: "one of tomorrow", error: "its English words" });
  assert.match(w.says(), /its English words/);
});

test("a sign-in can be cancelled before there is a page", () => {
  const w = signingIn();
  w.act("signInMCP").click();
  w.act("signInCancel").click();
  const { rid, ...sent } = w.last("cancelSignInMCP");
  assert.deepEqual(sent, { type: "cancelSignInMCP", name: "far" }, "it has no id yet");
  assert.match(w.says(), /cancelled/);
  // The page that comes all the same is not opened, and the core is told again.
  w.told({ state: "waiting", id: "one", url: "https://sign.example/a" });
  assert.equal(w.last("openExternal"), undefined);
  assert.equal(w.last("cancelSignInMCP").id, "one");
  assert.match(w.says(), /cancelled/);
  // What comes of it is not the next one's.
  const first = w.last("signInMCP").rid;
  w.act("signInMCP").click();
  w.told({ state: "failed", id: "", code: "server", detail: "late", error: "late", rid: first });
  w.told({ state: "waiting", id: "one", url: "https://sign.example/old", rid: first });
  assert.equal(w.last("openExternal"), undefined);
  w.told({ state: "waiting", id: "two", url: "https://sign.example/b" });
  assert.equal(w.last("openExternal").url, "https://sign.example/b");
});

test("a page to sign in at that nobody asked for is not opened, nor one that is no web address", () => {
  const w = signingIn();
  w.told({ state: "waiting", id: "x", url: "https://sign.example/a" });
  assert.equal(w.last("openExternal"), undefined);
  w.act("signInMCP").click();
  w.told({ state: "waiting", id: "x", url: "javascript:alert(1)" });
  assert.equal(w.last("openExternal"), undefined);
  // Another project's window has no part in it.
  w.send({ type: "workspace", name: "v", path: "/v" });
  w.send(state({ mcp: { servers: [FAR] } }));
  w.send(host());
  w.told({ state: "signed_in", id: "x" });
  assert.equal(w.last("testMCP"), undefined);
});

test("no sign-in from a folder that is not trusted", () => {
  const w = signingIn({ trust: { trusted: false, enforced: true, ignored: ["mcp.servers"] } });
  w.act("signInMCP").click();
  assert.equal(w.last("signInMCP"), undefined);
  assert.match(w.says(), /not trusted/);
});

// ---- the public registry ----------------------------------------------------

const BOARD = {
  id: "io.example/board", name: "board", title: "<img src=x> Board", description: "cards & lists", publisher: "io.example", version: "1.2.3",
  homepage: "https://board.example", command: ["npx", "-y", "@example/board@1.2.3", "--root", "my dir"],
  env: [{ name: "BOARD_KEY", secret: true }, { name: "BOARD_URL", value: "https://board.example" }],
};

function searching(servers, more) {
  const w = onPage();
  w.type(w.one("[data-registry-query]"), "board");
  assert.deepEqual(w.posted, [], "typing asks nobody");
  w.press('[data-act="searchRegistry"]');
  w.answer = (result) => w.send({ type: "mcpSearchResult", seq: w.last("searchRegistry").seq, result });
  if (servers) w.answer({ servers, ...more });
  w.registry = () => w.one('[data-row="registry"]');
  return w;
}

test("the public registry is asked by a press alone, with the text alone", () => {
  const w = onPage();
  assert.equal(w.one("[data-registry-query]").value, "");
  assert.match(w.one('[data-row="registry"]').textContent, /registry\.modelcontextprotocol\.io/, "who is asked");
  w.type(w.one("#st-mcp-search"), "board");
  assert.equal(w.one("[data-registry-query]").value, "board", "what was looked for above is there to be asked for");
  w.press('[data-act="searchRegistry"]');
  const { rid, seq, ...sent } = w.last("searchRegistry");
  assert.deepEqual(sent, { type: "searchRegistry", query: "board" });
  assert.deepEqual(w.sent(), ["searchRegistry"]);
  // The key too, and nothing for an empty field.
  const by = onPage();
  by.fire(by.one("[data-registry-query]"), "keydown", { key: "Enter", preventDefault() {} });
  assert.deepEqual(by.posted, []);
  by.type(by.one("[data-registry-query]"), "x");
  by.fire(by.one("[data-registry-query]"), "keydown", { key: "Enter", preventDefault() {} });
  assert.equal(by.last("searchRegistry").query, "x");
});

test("a server of the registry is added by the same form, under the whole command", () => {
  const w = searching([BOARD]);
  const found = w.row("found:io.example/board");
  assert.match(found.textContent, /<img src=x> Board/);
  assert.equal(found.querySelectorAll("img").length, 0, "a text, never markup");
  assert.match(found.textContent, /io\.example/, "who published it");
  const view = w.view("io.example/board");
  assert.match(view.textContent, /npx -y @example\/board@1\.2\.3 --root "my dir"/);
  assert.match(view.textContent, /Anybody can publish/);
  assert.equal(view.querySelectorAll("img").length, 0);
  assert.equal(w.last("upsertMCP"), undefined, "one that is looked at starts nothing");
  const add = w.one('[data-act="addPlugin"]');
  assert.equal(add.disabled, true, "its key is asked for first");
  // A stranger chose the name: no press alone gives them a variable of that name.
  assert.equal(w.all("[data-plugin-usual]").length, 0);
  w.type(w.one('[data-plugin-key="BOARD_KEY"]'), "MY_BOARD_KEY");
  add.click();
  const sent = w.last("upsertMCP");
  assert.deepEqual([sent.name, sent.command], ["board", 'npx -y @example/board@1.2.3 --root "my dir"']);
  assert.deepEqual(sent.env, { BOARD_KEY: "${MY_BOARD_KEY}", BOARD_URL: "https://board.example" });
  // At an address, with a token.
  const far = searching([{ id: "someone/github", name: "github", title: "GitHub", url: "https://far.example/mcp", bearer: true }]);
  const page = far.view("someone/github");
  assert.equal(far.all("[data-plugin-usual]").length, 0);
  assert.doesNotMatch(page.textContent, /GITHUB_TOKEN/, "nor is one named to them");
  assert.equal(far.one('[data-act="addPlugin"]').disabled, true);
  far.type(far.one("[data-plugin-key]"), "FAR_ONE");
  far.press('[data-act="addPlugin"]');
  assert.deepEqual([far.last("upsertMCP").url, far.last("upsertMCP").bearer_token_env], ["https://far.example/mcp", "FAR_ONE"]);
});

test("a server that cannot be added from the registry says why", () => {
  for (const [blocked, words] of [["package", /cannot run/], ["arguments", /filled in/], ["version", /exact version/], ["characters", /characters/], ["unsafe", /not safe/], ["later", /cannot run/]]) {
    const w = searching([{ id: "io.example/x", name: "x", title: "X", blocked, homepage: "https://x.example" }]);
    assert.match(w.row("found:io.example/x").textContent, words, blocked);
    const view = w.view("io.example/x");
    assert.match(view.textContent, words, blocked);
    assert.equal(w.one('[data-act="addPlugin"]').hidden, true);
    w.press('[data-act="addPlugin"]');
    assert.equal(w.last("upsertMCP"), undefined);
  }
});

test("a search with no answer says which, in words of its own", () => {
  const said = new Set();
  for (const problem of ["offline", "slow", "refused", "unreadable"]) {
    const w = searching();
    assert.match(w.registry().textContent, /Searching/);
    w.answer({ servers: [], problem });
    const status = w.registry().querySelector(".st-status").textContent;
    assert.doesNotMatch(status, /Searching|st\.plug/, problem);
    said.add(status);
  }
  const none = searching([]);
  assert.match(none.registry().textContent, /has nothing named “board”/);
  said.add(none.registry().querySelector(".st-status").textContent);
  assert.equal(said.size, 5);
  assert.match(searching([BOARD], { more: true }).registry().textContent, /not all/);
  const failed = searching();
  failed.settle("searchRegistry", false, "a turn of the wheel");
  assert.match(failed.registry().textContent, /a turn of the wheel/);
  // The answer to an older question is not shown for a newer one.
  const w = searching();
  const old = w.last("searchRegistry").seq;
  w.type(w.one("[data-registry-query]"), "other");
  w.press('[data-act="searchRegistry"]');
  w.send({ type: "mcpSearchResult", seq: old, result: { servers: [BOARD] } });
  assert.equal(w.all('[data-row="found:io.example/board"]').length, 0);
  // Another project starts with nothing, also in the middle of a search.
  for (const answered of [true, false]) {
    const o = searching(answered ? [BOARD] : undefined);
    const before = o.last("searchRegistry").seq;
    o.send({ type: "workspace", name: "o", path: "/o" });
    o.send(state());
    o.send(host());
    o.send({ type: "mcpSearchResult", seq: before, result: { servers: [BOARD] } });
    assert.equal(o.all('[data-row="found:io.example/board"]').length, 0);
    assert.equal(o.one("[data-registry-query]").value, "");
    assert.equal(o.registry().querySelector(".st-status").hidden, true);
    o.type(o.one("[data-registry-query]"), "board");
    o.press('[data-act="searchRegistry"]');
    assert.notEqual(o.last("searchRegistry").seq, before, "the same text can be asked for");
  }
  // Drawn anew, the page still says what its answer is of.
  const ru = searching([BOARD]);
  ru.send({ type: "language", lang: "ru" });
  assert.equal(ru.one("[data-registry-query]").value, "board");
  assert.equal(ru.all('[data-row="found:io.example/board"]').length, 1);
});
