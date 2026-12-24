// The terminal under the page's policy.
//
// xterm.js writes its face and its colours into <style> elements, which
// style-src 'self' drops: the terminal came out in the page's own type and
// without the colours of what ran in it.

import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { loadBundle, ready, repoRoot } from "./harness.mjs";
import { contrast, themeBlocks } from "../contrast.mjs";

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

// Labels are printed as black on a colour. Black was the second text's grey,
// which is as bright as the colours are.
test("black reads on every colour of the terminal, in both themes", async () => {
  const b = await ready(loadBundle());
  const { dark, light } = themeBlocks(path.join(repoRoot, "ui", "vscode", "media", "tokens.css"));
  // The light theme's colours are dark enough to be read as text on a white
  // ground, so black on them stays weak: 2.23 on green is what there is.
  for (const [name, tokens, least] of [["dark", dark, 4.5], ["light", light, 2.2]]) {
    const theme = b.globalFn("__orchTerminalColours")((role) => tokens[role]);
    for (const ground of ["green", "yellow", "red", "blue", "magenta", "cyan"]) {
      const got = contrast(theme.black, theme[ground]);
      assert.ok(got >= least, `${name}: black on ${ground} is ${got.toFixed(2)}:1`);
    }
    assert.ok(contrast(theme.brightBlack, theme.background) >= 4.5, name + ": bright black is the grey text");
  }
  assert.equal(dark["--term-black"], dark["--card"]);
  assert.equal(light["--term-black"], light["--foreground"]);
});
