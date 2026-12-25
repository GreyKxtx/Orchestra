import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import { test } from "node:test";
import { contextLimitOf, coreSettings } from "./coreSettings";
import { SettingsHost } from "./settingsHost";

const ui = path.join(__dirname, "..", "..", "..");
const agent = { name: "critic", system_prompt: "old", tools: ["read"], model: "m-big", base: "explore", max_steps: 7 };

/** A core that answers from a table, and a panel that keeps what it is sent. */
function panel(answers: Record<string, (params: any) => unknown> = {}) {
  const calls: Array<{ method: string; params: any }> = [];
  const posted: any[] = [];
  const core = coreSettings(async (method, params) => {
    calls.push({ method, params });
    return answers[method]?.(params) ?? (method === "agents.list" ? { agents: [agent] } : {});
  });
  const host = new SettingsHost(() => core, {
    post: (msg) => void posted.push(msg),
    subject: () => "p",
    about: async () => ({ workspaceRoot: "/p", extension: {}, mcpEntries: [] }),
    section: () => "",
  });
  return {
    host,
    posted,
    sent: (method: string) => calls.filter((c) => c.method === method).map((c) => c.params),
    toast: () => posted.find((m) => m.type === "toast"),
    error: () => posted.find((m) => m.type === "error")?.message as string | undefined,
  };
}

test("what the MCP form sends reaches the core as a server", async () => {
  const p = panel();
  const form = {
    name: "files",
    command: `"C:\\Program Files\\srv.exe" --root 'my dir'`,
    env: "# note\nTOKEN=a=b\n",
    allowed_tools: ["read_file"],
    call_timeout_s: 0,
    disabled: false,
  };
  await p.host.handle({ type: "upsertMCP", ...form });
  const server = {
    name: "files",
    command: ["C:\\Program Files\\srv.exe", "--root", "my dir"],
    env: { TOKEN: "a=b" },
    disabled: false,
    allowed_tools: ["read_file"],
  };
  assert.deepEqual(p.sent("mcp.upsert"), [{ server, persist: true }]);
  assert.equal(p.toast().key, "set.note.mcp_saved");

  await p.host.handle({ type: "testMCP", ...form });
  await p.host.handle({ type: "testMCP", name: "remote", command: "" });
  assert.equal(p.sent("mcp.test")[0].server.command[0], "C:\\Program Files\\srv.exe");
  assert.deepEqual(p.sent("mcp.test")[1], { name: "remote" });
  assert.equal(p.error(), undefined);
});

test("an allow-list that is empty is sent, one the form does not have is not", async () => {
  const p = panel();
  for (const allowed_tools of ["", [], undefined, "read_file"]) {
    await p.host.handle({ type: "upsertMCP", name: "files", command: "srv", allowed_tools });
  }
  assert.deepEqual(p.sent("mcp.upsert").map((x) => x.server.allowed_tools), [[], [], undefined, ["read_file"]]);
});

test("the test of a server answers the form that asked, also when it cannot be made", async () => {
  const p = panel({
    "mcp.test": () => {
      throw new Error("mcp server not found");
    },
  });
  await p.host.handle({ type: "testMCP", name: "far", command: "" });
  assert.deepEqual(p.posted, [{ type: "mcpTestResult", result: { ok: false, name: "far", error: "mcp server not found" } }]);
});

test("saving an agent's prompt keeps the rest of it", async () => {
  const p = panel();
  await p.host.handle({ type: "upsertAgent", name: "critic", system_prompt: "new", tools: "read, grep" });
  await p.host.handle({ type: "upsertAgent", name: "fresh", system_prompt: "hi", tools: "" });
  assert.deepEqual(p.sent("agents.upsert").map((x) => x.agent), [
    { ...agent, system_prompt: "new", tools: ["read", "grep"] },
    { name: "fresh", system_prompt: "hi" },
  ]);
});

test("an emptied token limit is sent as none, an untouched one is not sent", async () => {
  const p = panel();
  await p.host.handle({ type: "saveModels", model: "m", maxTokens: 0, timeoutS: 0 });
  await p.host.handle({ type: "saveModels", model: "m" });
  const [cleared, untouched] = p.sent("runtime.configure_llm");
  assert.equal(cleared.max_tokens, 0);
  assert.equal("timeout_s" in cleared, false, "a request without a timeout is not a thing");
  assert.equal("max_tokens" in untouched, false);
});

test("the panel fills in before the providers' servers answer", async () => {
  let answer = (_: unknown) => {};
  const p = panel({
    "runtime.list_providers": (q) => (q.probe ? new Promise((r) => (answer = r)) : { active_model: "m" }),
  });
  await p.host.handle({ type: "ready" });
  assert.deepEqual(p.posted.map((m) => m.type), ["state", "modelsBusy"]);
  answer({ active_model: "m", providers: [{ key: "a" }] });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(p.posted.slice(2).map((m) => m.type), ["providerCatalog", "modelsBusy"]);
});

test("a failed action says why and lets the panel go", async () => {
  const p = panel({
    "index.rebuild": () => {
      throw new Error("no graph");
    },
  });
  await p.host.handle({ type: "rebuildGraph" });
  assert.equal(p.error(), "no graph");
  assert.ok(p.posted.some((m) => m.type === "indexBusy" && m.busy === false));
});

test("a role given to a provider without its key is pointed out", async () => {
  const p = panel({
    "runtime.get_orchestra": () => ({
      roles: [{ key: "worker", provider: "openai" }, { key: "critic", provider: "openai" }],
      named: { openai: { needs_key: true, api_key_set: false } },
    }),
  });
  await p.host.handle({ type: "saveOrchestra", roles: [{ key: "worker", provider: "openai" }] });
  const [note] = p.posted.filter((m) => m.type === "toast");
  assert.deepEqual([note.key, note.params], ["set.note.no_key", { providers: "openai" }]);
});

// A message nobody answers fails in silence: the button does nothing.
test("every message of the panel has somebody to answer it, in the editor and on the web", async () => {
  const src = path.join(ui, "vscode", "media", "settings-src");
  const panelSource = fs.readdirSync(src).map((f) => fs.readFileSync(path.join(src, f), "utf8")).join("\n");
  const types = new Set(Array.from(panelSource.matchAll(/postMessage\(\{\s*type:\s*"(\w+)"/g), (m) => m[1]));
  assert.ok(types.size > 15, `only ${types.size} messages found`);
  const read = (file: string) => fs.readFileSync(path.join(ui, file), "utf8");
  const windows = {
    // backToChat is the chat's to answer there.
    "the editor": read("vscode/src/chat/settings.ts") + read("vscode/src/chat/panel.ts"),
    "the web page": read("web/src/50-settings.js"),
  };
  for (const type of types) {
    if (await panel().host.handle({ type })) continue;
    for (const [name, source] of Object.entries(windows)) {
      assert.ok(source.includes(`"${type}"`), `${name} does not know "${type}"`);
    }
  }
});

test("a prompt has to fit the window asked for and the model's own", () => {
  assert.equal(contextLimitOf({ numCtx: 20000, contextTokens: 131072 }), 20000);
  assert.equal(contextLimitOf({ numCtx: 200000, contextTokens: 64000 }), 64000);
  assert.equal(contextLimitOf({ numCtx: 0, contextTokens: 64000 }), 64000);
  assert.equal(contextLimitOf({ numCtx: 20000, contextTokens: 0 }), 20000);
  assert.equal(contextLimitOf({ numCtx: 0, contextTokens: 0 }), 128000);
});

test("a sign-in goes on after it has begun, and its end is told whatever it is", async () => {
  let end = (_: unknown) => {};
  const p = panel({
    "mcp.sign_in": () => ({ id: "one", name: "far", url: "https://sign.example/a" }),
    "mcp.sign_in_wait": () => new Promise((r) => (end = r)),
  });
  await p.host.handle({ type: "signInMCP", name: "far", rid: 1 });
  assert.deepEqual(p.posted.map((m) => m.type), ["mcpSignIn", "settled"], "the panel is not held up");
  end({ id: "one", name: "far", state: "failed", code: "refused", detail: "denied", error: "refused: denied" });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(p.posted.at(-1), { type: "mcpSignIn", name: "far", rid: 1, id: "one", state: "failed", code: "refused", detail: "denied", error: "refused: denied" });
  const lost = panel({
    "mcp.sign_in": () => ({ id: "two", name: "far", url: "https://sign.example/a" }),
    "mcp.sign_in_wait": () => {
      throw new Error("the core has gone");
    },
  });
  await lost.host.handle({ type: "signInMCP", name: "far", rid: 1 });
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(lost.posted.at(-1), { type: "mcpSignIn", name: "far", rid: 1, id: "two", state: "failed", error: "the core has gone" });
  // One that came to no page has nothing to wait for.
  const none = panel({
    "mcp.sign_in": () => ({ id: "", name: "far", state: "failed", code: "no_secret", detail: "FAR_SECRET", error: "it is not set" }),
  });
  await none.host.handle({ type: "signInMCP", name: "far", rid: 7 });
  assert.deepEqual(none.posted, [
    { type: "mcpSignIn", name: "far", rid: 7, id: "", state: "failed", code: "no_secret", detail: "FAR_SECRET", error: "it is not set" },
    { type: "settled", rid: 7, ok: true, error: undefined },
  ]);
});
