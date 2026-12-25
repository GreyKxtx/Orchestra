// The terminal under the page's policy.
//
// xterm.js writes its face and its colours into <style> elements, which
// style-src 'self' drops: the terminal came out in the page's own type and
// without the colours of what ran in it.

import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { loadBundle, ready, repoRoot } from "./harness.mjs";
import { ANSI, cssRules, terminalProblems, termSelection, themeBlocks } from "../contrast.mjs";

test("the terminal's own rules reach the page without a <style>", async () => {
  const b = await ready(loadBundle());
  const made = [];
  class Doc {
    adoptedStyleSheets = ["page"];
    defaultView = { CSSStyleSheet: class { replaceSync(text) { this.text = text; } } };
    createElement(tag) {
      assert.ok(this instanceof Doc, "called on something that is not the document");
      const el = { tag, removed: false, remove() { this.removed = true; } };
      made.push(tag);
      return el;
    }
  }
  const real = new Doc();
  const doc = b.globalFn("__orchTerminalDocument")(real);
  assert.ok(doc instanceof Doc, "xterm.js takes nothing but a Document");
  assert.equal(doc.createElement("div").tag, "div");

  const style = doc.createElement("style");
  assert.ok(!made.includes("style"));
  style.textContent = ".a{}";
  style.textContent = ".b{}";
  assert.equal(real.adoptedStyleSheets.length, 2);
  assert.equal(real.adoptedStyleSheets[1].text, ".b{}");
  style.remove();
  assert.equal(real.adoptedStyleSheets.join(), "page", "a closed terminal leaves its rules behind");
  assert.equal(style.removed, true);
});

// A cell's colour of its own (24 bits, a selection) is written by xterm.js as a
// style attribute, by cells it makes with the page's own document.
test("a cell's colour reaches it without a style attribute", async () => {
  const b = await ready(loadBundle());
  const cells = { _addStyle: () => assert.fail("still a style attribute") };
  b.globalFn("__orchTerminalStyles")({ _core: { _renderService: { _renderer: { value: { _rowFactory: cells } } } } });
  const el = { style: { cssText: "" } };
  cells._addStyle(el, "background-color:#d6d9d7");
  cells._addStyle(el, "color:#ff7800");
  assert.equal(el.style.cssText, "background-color:#d6d9d7;color:#ff7800;");
  const xterm = fs.readFileSync(path.join(repoRoot, "ui", "web", "static", "xterm.js"), "utf8");
  for (const name of ["_core", "_renderService", "_renderer", "_rowFactory"]) assert.ok(xterm.includes(name), name);
  // The one place that writes such an attribute is the one that is replaced.
  assert.ok(xterm.includes('_addStyle(e,t){e.setAttribute("style",'), "the style attribute is written elsewhere");
  assert.equal(xterm.match(/setAttribute\("style"/g).length, 1, "another place writes a style attribute");
});

test("an xterm.js that writes its styles elsewhere is said", async (t) => {
  const b = await ready(loadBundle());
  const said = [];
  t.mock.method(console, "warn", (text) => said.push(String(text)));
  b.globalFn("__orchTerminalStyles")({});
  assert.equal(said.length, 1);
  assert.match(said[0], /xterm/);
});

// FitAddon counts the box around the terminal as room for it, padding and all.
test("the box the terminal is fitted to has no padding of its own", () => {
  const rules = cssRules(fs.readFileSync(path.join(repoRoot, "ui", "web", "css", "panel.css"), "utf8"));
  const padded = (selector) => rules.filter((r) => r.selectors.includes(selector) && /(^|[;\s])padding/.test(r.body));
  assert.equal(padded(".desk-console").length, 0);
  assert.ok(padded(".desk-console .xterm").length > 0, "the text stands against the panel's edge");
});

test("selected text reads in both themes, whatever its colour", () => {
  const rules = cssRules(fs.readFileSync(path.join(repoRoot, "ui", "web", "css", "panel.css"), "utf8"));
  const selection = termSelection(fs.readFileSync(path.join(repoRoot, "ui", "web", "src", "78-workspace.js"), "utf8"));
  assert.deepEqual(selection, { ink: "--foreground", ground: "--input" });
  const { dark, light } = themeBlocks(path.join(repoRoot, "ui", "vscode", "media", "tokens.css"));
  for (const colours of [dark, light]) {
    assert.deepEqual(terminalProblems(rules, colours, selection), []);
    // Left in their own colours, they would not: the check looks at each.
    const left = terminalProblems(rules, colours, { ...selection, ink: "" }).filter(([, bg]) => bg === "selection");
    assert.ok(left.length > 0);
  }
});

// The terminal's colours are its own: a label's colour is not a program's.
// What reads on what is measured by check-web.mjs.
test("the terminal is given sixteen colours of its own, in both themes", async () => {
  const b = await ready(loadBundle());
  const { dark, light } = themeBlocks(path.join(repoRoot, "ui", "vscode", "media", "tokens.css"));
  for (const [name, tokens] of [["dark", dark], ["light", light]]) {
    const theme = b.globalFn("__orchTerminalColours")((role) => tokens[role]);
    assert.equal(theme.background, tokens["--card"]);
    assert.equal(theme.selectionBackground, tokens["--input"]);
    assert.equal(theme.selectionForeground, tokens["--foreground"]);
    for (const [i, colour] of ANSI.entries()) {
      const key = colour.replace(/-(\w)/g, (_, c) => c.toUpperCase());
      assert.equal(theme[key], tokens["--term-" + colour], name + ": " + i + " " + key);
      assert.match(theme[key], /^#[0-9a-f]{6}$/);
    }
  }
});
