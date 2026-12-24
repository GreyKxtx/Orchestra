// The terminal under the page's policy.
//
// xterm.js writes its face and its colours into <style> elements, which
// style-src 'self' drops: the terminal came out in the page's own type and
// without the colours of what ran in it.

import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { loadBundle, ready, repoRoot } from "./harness.mjs";
import { ANSI, themeBlocks } from "../contrast.mjs";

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

undefined// A cell's colour of its own (24 bits, a selection) comes as a style attribute.
test("a cell's colour reaches it without a style attribute", async () => {
  const set = [];
  class Element {
    setAttribute(name, value) {
      set.push([name, value]);
    }
  }
  const b = await ready(loadBundle({ window: { Element } }));
  const doc = b.globalFn("__orchTerminalDocument")({ createElement: () => Object.assign(new Element(), { style: {} }) });
  const cell = doc.createElement("span");
  cell.setAttribute("style", "background-color:#d6d9d7;");
  cell.setAttribute("aria-hidden", "true");
  assert.equal(cell.style.cssText, "background-color:#d6d9d7;");
  assert.deepEqual(set, [["aria-hidden", "true"]]);
});

// The terminal's colours are its own: a label's colour is not a program's.
// What reads on what is measured by check-web.mjs.
test("the terminal is given sixteen colours of its own, in both themes", async () => {
  const b = await ready(loadBundle());
  const { dark, light } = themeBlocks(path.join(repoRoot, "ui", "vscode", "media", "tokens.css"));
  for (const [name, tokens] of [["dark", dark], ["light", light]]) {
    const theme = b.globalFn("__orchTerminalColours")((role) => tokens[role]);
    assert.equal(theme.background, tokens["--card"]);
    for (const [i, colour] of ANSI.entries()) {
      const key = colour.replace(/-(\w)/g, (_, c) => c.toUpperCase());
      assert.equal(theme[key], tokens["--term-" + colour], name + ": " + i + " " + key);
      assert.match(theme[key], /^#[0-9a-f]{6}$/);
    }
  }
});
