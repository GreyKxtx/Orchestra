// The shortcuts and the table of actions behind them (src/83-keys.js).
//
// Run: node ui/web/scripts/tests/keys.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { loadBundle, plain, ready, repoRoot, settled } from "./harness.mjs";

async function page(opts = {}) {
  const b = await ready(loadBundle({ dom: true, ...opts, window: { innerWidth: 1440, ...opts.window } }));
  const doc = b.body.ownerDocument;
  const keys = b.globalFn("__orchKeys");
  assert.ok(keys, "the bundle does not offer the shortcuts");
  const ev = (key, more = {}) => ({ type: "keydown", key, code: /^[a-z]$/i.test(key) ? "Key" + key.toUpperCase() : key, ...more });
  const search = () => doc.querySelectorAll("dialog").find((d) => d.className === "sr" && d.open);
  return {
    b, doc, keys, ev, search,
    panel: b.globalFn("__orchPanel"),
    /** Whether the page took the key. */
    press(key, more, on = b.elementById("messages")) {
      let held = false;
      on.dispatchEvent({ ...ev(key, more), preventDefault: () => (held = true) });
      return held;
    },
    field(tag = "textarea") {
      const node = doc.createElement(tag);
      doc.body.append(node);
      node.focus();
      return node;
    },
    keysOf: (id) => keys.list().find((r) => r.id === id).keys,
  };
}
const ctrl = { ctrlKey: true };
const mac = { window: { navigator: { platform: "MacIntel", userAgent: "x", clipboard: {} } } };

test("a clash of shortcuts is named, not saved", async () => {
  const p = await page();
  const before = plain(p.keys.list());
  const said = await p.keys.set("map", "Ctrl+J");
  assert.match(said, /Ctrl J is taken: “.+”/);
  assert.ok(said.includes(before.find((r) => r.id === "panel").name), said);
  assert.deepEqual(plain(p.keys.list()), before);
  // Free again once its owner has another.
  assert.equal(await p.keys.set("panel", "Ctrl+Shift+J"), "");
  assert.equal(await p.keys.set("map", "Ctrl+J"), "");
  p.press("j", ctrl);
  assert.equal(p.panel.current(), "map");
  // And its owner cannot have the usual one back over the new one.
  assert.match(await p.keys.reset("panel"), /is taken/);
  await p.keys.reset();
  assert.deepEqual(plain(p.keys.list()), before);
});

test("shortcuts do not fire while typing, except those with Ctrl", async () => {
  const p = await page();
  p.panel.toggle(false);
  assert.equal(await p.keys.set("map", "Alt+C"), "");
  const field = p.field();
  assert.equal(p.press("c", { altKey: true }, field), false);
  assert.equal(p.panel.current(), "");
  assert.equal(p.press("c", { altKey: true }), true);
  assert.equal(p.panel.current(), "map");
  assert.equal(p.press("k", ctrl, field), true);
  assert.ok(p.search());
});

test("letters go by their place on a layout without Latin ones", async () => {
  const p = await page();
  assert.equal(p.press("л", { code: "KeyK", ...ctrl }), true);
  assert.ok(p.search());
  // Where the layout has the letter, by the letter: Dvorak's K is elsewhere.
  assert.equal(p.keys.read({ key: "k", code: "KeyV", ctrlKey: true }), "Ctrl+K");
});

test("AltGr types and is no shortcut", async () => {
  const p = await page();
  assert.equal(p.keys.read({ key: "ł", code: "KeyL", ctrlKey: true, altKey: true, getModifierState: (k) => k === "AltGraph" }), "");
  assert.equal(p.keys.read({ key: "Control", code: "ControlLeft", ctrlKey: true }), "");
});

test("what the system, the browser or a text needs is refused in words", async () => {
  const p = await page();
  const before = plain(p.keys.list());
  for (const [keys, why] of [
    ["Ctrl+C", /editing text/],
    ["Ctrl+Enter", /editing text/],
    ["Alt+F4", /the system/],
    ["Ctrl+T", /the browser/],
    ["Ctrl+W", /the browser/],
    ["Ctrl+Shift+=", /the browser/],
    ["Ctrl+Plus", /the browser/],
    ["K", /Add Ctrl or Alt/],
    ["Shift+K", /Add Ctrl or Alt/],
    ["", /No shortcut/],
  ]) assert.match(await p.keys.set("map", keys), why, keys);
  assert.deepEqual(plain(p.keys.list()), before);
});

test("a key the browser keeps for itself is never the only way", async () => {
  const web = await page();
  assert.equal(web.keysOf("new"), "Ctrl Shift O");
  const shell = await page({ tauri: { core: { invoke: async () => {} }, event: { listen: async () => () => {} } } });
  assert.equal(shell.keysOf("new"), "Ctrl N");
  assert.equal(await shell.keys.set("map", "Ctrl+T"), "", "in the desktop window it is free");
  // Chosen in the desktop window, it is the browser's here.
  const later = await page({ uiState: { keys: JSON.stringify({ new: "Ctrl+N" }) } });
  assert.equal(later.keysOf("new"), "Ctrl Shift O");
});

test("what was chosen is kept, and a spoilt record is the usual keys", async () => {
  const p = await page({ uiState: { keys: JSON.stringify({ find: "Ctrl+Shift+F" }) } });
  assert.equal(p.press("k", ctrl), false);
  assert.equal(p.press("f", { ...ctrl, shiftKey: true }), true);
  assert.ok(p.search());
  assert.equal(p.b.elementById("mn-seek-key").textContent, "Ctrl Shift F");
  for (const keys of ["{", "[]", "null", '{"find":7}']) assert.equal((await page({ uiState: { keys } })).keysOf("find"), "Ctrl K", keys);
});

test("on a Mac the shortcuts are given with Cmd", async () => {
  const p = await page(mac);
  assert.equal(p.keysOf("find"), "⌘K");
  assert.equal(p.press("k", ctrl), false, "Ctrl+K cuts a line there");
  assert.equal(p.press("k", { metaKey: true }), true);
  assert.equal(p.keysOf("terminal"), "⌃`");
});

test("in the terminal only the keys that fold the window are the window's", async () => {
  const p = await page();
  const box = p.doc.createElement("div");
  box.className = "desk-console";
  const inside = p.doc.createElement("textarea");
  box.append(inside);
  p.doc.body.append(box);
  for (const key of ["k", "p"]) {
    assert.equal(p.keys.overTerminal(p.ev(key, ctrl)), false, key);
    assert.equal(p.press(key, ctrl, inside), false, key);
  }
  assert.ok(!p.search());
  for (const key of ["b", "j"]) assert.equal(p.keys.overTerminal(p.ev(key, ctrl)), true, key);
  assert.equal(p.press("j", ctrl, inside), true);
});

test("a held key does it once, and nothing is done under a window that waits", async () => {
  const p = await page();
  p.panel.toggle(false);
  p.press("j", ctrl);
  const was = p.panel.current();
  assert.ok(was);
  assert.equal(p.press("j", { ...ctrl, repeat: true }), true);
  assert.equal(p.panel.current(), was);
  p.press("k", ctrl);
  p.press("j", ctrl);
  assert.equal(p.panel.current(), was, "the panel folded under the search");
});

test("every action has a name in both languages and only what can be done is offered", async () => {
  const p = await page();
  const ids = p.keys.actions().map((a) => a.id);
  assert.ok(!ids.includes("find"), "the search offers itself");
  assert.ok(!ids.includes("browser"));
  const catalogue = fs.readFileSync(path.join(repoRoot, "ui", "vscode", "media", "i18n.js"), "utf8");
  for (const { name } of p.keys.actions()) assert.equal(catalogue.split(`"${name}":`).length, 3, name);
  p.b.elementById("app").hidden = true;
  await settled();
  assert.deepEqual(plain(p.keys.actions().map((a) => a.id)), ["add", "theme", "settings"]);
});

test("the key that leads to the question is one of the table", async () => {
  const p = await page();
  const input = p.b.elementById("input");
  const ask = async (id) => {
    p.b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind: "exec", command: "x" } });
    await settled();
    input.focus();
  };
  const led = () => p.doc.activeElement !== input;
  // With no question it is a key like any other.
  assert.equal(p.press("q", { altKey: true }, input), false);
  await ask("q-1");
  assert.equal(p.press("q", { altKey: true }, input), true, "not from a text field");
  assert.ok(led());
  assert.match(await p.keys.set("map", "Alt+Q"), /Alt Q is taken: “Go to the question”/);
  assert.equal(await p.keys.set("question", "Ctrl+Shift+Y"), "");
  input.focus();
  assert.equal(p.press("q", { altKey: true }, input), false, "the old key still leads there");
  assert.equal(p.press("y", { ctrlKey: true, shiftKey: true }, input), true);
  assert.ok(led());
  const named = () => p.doc.querySelector(".sg-key");
  assert.equal(named().textContent, "Ctrl Shift Y", "the question names the old key");
  assert.equal(await p.keys.clear("question"), "");
  assert.equal(named().hidden, true);
});

test("a shortcut taken away stays away, and its keys are free", async () => {
  const p = await page();
  assert.equal(await p.keys.clear("panel"), "");
  assert.equal(p.keysOf("panel"), "");
  assert.equal(p.press("j", ctrl), false);
  assert.equal(await p.keys.set("map", "Ctrl+J"), "");
  assert.equal(await p.keys.clear("nothing"), "No shortcut was pressed.");
  // One with no usual keys has none again.
  assert.equal(await p.keys.reset("map"), "");
  assert.equal(p.keysOf("map"), "");
  assert.equal(await p.keys.reset("panel"), "");
  assert.equal(p.keysOf("panel"), "Ctrl J");
  // Two at once: the second is made to what the first one left.
  assert.deepEqual(await Promise.all([p.keys.set("map", "Ctrl+M"), p.keys.set("files", "Ctrl+M")]).then((a) => a.map(Boolean)), [false, true]);
});
