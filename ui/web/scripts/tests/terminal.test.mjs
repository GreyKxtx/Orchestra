// The terminal under the page's policy.
//
// xterm.js writes its face and its colours into <style> elements, which
// style-src 'self' drops: the terminal came out in the page's own type and
// without the colours of what ran in it.

import test from "node:test";
import assert from "node:assert/strict";
import { loadBundle, ready } from "./harness.mjs";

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
