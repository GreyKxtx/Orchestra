// The renderer runs on every streamed frame of an answer, on the page's only
// thread: an input it never finishes with is a frozen window, and reopening
// the chat freezes it again. The parser is evaluated in a vm context so a
// loop that does not end is a failed test with its input, not a hung run.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import * as fs from "node:fs";
import * as path from "node:path";
import * as vm from "node:vm";

const srcPath = path.join(__dirname, "..", "..", "media", "chat-src", "03-markdown.js");

function loadRenderer(): vm.Context {
  const ctx = vm.createContext({});
  vm.runInContext(
    `function langFromPath() { return "plain"; }
     function escapeAttr(v) { return escapeHtml(v); }
     function diffExtBadgeHtml() { return ""; }
     function basename(p) { return String(p).split(/[\\\\/]/).pop() || p; }
     function i18n(k) { return k; }
     let assistantBubble = null;
     let streamRawText = "";
     ${fs.readFileSync(srcPath, "utf8")}`,
    ctx
  );
  return ctx;
}

const ctx = loadRenderer();

/** Render every input, and name the one that threw or never finished. */
function renderAll(inputs: string[], budgetMs = 3000): string[] {
  ctx.inputs = inputs;
  ctx.at = -1;
  try {
    return vm.runInContext(
      `(() => { const out = []; for (const s of inputs) { at++; out.push(renderMarkdownToHtml(s)); } return out; })()`,
      ctx,
      { timeout: budgetMs }
    ) as string[];
  } catch (err) {
    const why = err instanceof Error ? err.message : String(err);
    throw new Error(`renderMarkdownToHtml(${JSON.stringify(inputs[ctx.at as number])}): ${why}`);
  }
}

/** Small, fast and seeded: a failure is the same failure on the next run. */
function mulberry32(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

test("an empty heading does not hang the renderer", () => {
  for (const s of ["### \ntext", "# \n", "##  \r\nmore", "text\n### \nmore"]) {
    renderAll([s]);
  }
});

test("a heading with CRLF line endings renders as a heading", () => {
  const [html] = renderAll(["# Title\r\n\r\nBody\r\n"]);
  assert.ok(/<h1[^>]*>Title<\/h1>/.test(html), html);
  assert.ok(/<p[^>]*>Body<\/p>/.test(html), html);
});

// "." matches none of these either: any of them inside a heading left the
// heading unmatched and the paragraph branch refusing to take the line.
test("a heading holding another line separator does not hang the renderer", () => {
  for (const sep of ["\r", "\u2028", "\u2029"]) {
    const [html] = renderAll([`# a${sep}b\nnext`]);
    assert.ok(html.includes("a") && html.includes("b") && html.includes("next"), html);
  }
});

test("every short input finishes, and so does every prefix of it as it streams in", () => {
  const alphabet = [
    "#", "#", "-", "*", "+", "_", "`", "```", "|", "|", ">", ">", "1", "2", ".", ")", "[", "](", ":", "\\",
    " ", " ", "  ", "    ", "\t", "\r", "\n", "\n", "\n", "\r\n", "\u2028", "\u0000", "a", "b", "<", "&", "\"",
    "|-|-|\n", "- ", "1. ", "### ", "> ",
  ];
  const rand = mulberry32(20261222);
  let batch: string[] = [];
  for (let n = 0; n < 4000; n++) {
    const len = 1 + Math.floor(rand() * 14);
    let s = "";
    for (let i = 0; i < len; i++) {
      s += alphabet[Math.floor(rand() * alphabet.length)];
    }
    for (let i = 1; i <= s.length; i++) {
      batch.push(s.slice(0, i));
    }
    if (batch.length > 200) {
      renderAll(batch, 1500);
      batch = [];
    }
  }
  renderAll(batch, 1500);
});
