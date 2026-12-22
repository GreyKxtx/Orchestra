// The renderer runs on every streamed frame of an answer, on the page's only
// thread: an input it never finishes with is a frozen window, and reopening
// the chat freezes it again.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderAll } from "../testing/markdown";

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

const ownTag =
  /<(\/?)(h[1-6]|p|ul|ol|li|blockquote|div|table|thead|tbody|tr|th|td|pre|code|strong|em|a|hr|button)((?: [a-z-]+="[^"<>]*")*)>/g;

/** Only the renderer's own tags, each closed where it was opened. */
function assertOwnMarkup(html: string, input: string): void {
  const open: string[] = [];
  const rest = html.replace(ownTag, (_m, close: string, tag: string) => {
    if (close) {
      assert.equal(open.pop(), tag, `closes what is not open: ${JSON.stringify(input)} -> ${html}`);
    } else if (tag !== "hr") {
      open.push(tag);
    }
    return "";
  });
  assert.deepEqual(open, [], `left open: ${JSON.stringify(input)} -> ${html}`);
  assert.ok(!/[<>"\u0000]/.test(rest), `markup of its own: ${JSON.stringify(input)} -> ${html}`);
}

test("every short input finishes, and so does every prefix of it as it streams in", () => {
  const alphabet = [
    "#", "#", "-", "*", "+", "_", "`", "```", "|", "|", ">", ">", "1", "2", ".", ")", "[", "](", ":", "\\",
    " ", " ", "  ", "    ", "\t", "\r", "\n", "\n", "\n", "\r\n", "\u2028", "\u0000", "a", "b", "<", "&", "\"",
    "|-|-|\n", "- ", "1. ", "### ", "> ",
  ];
  const rand = mulberry32(20261222);
  let batch: string[] = [];
  const check = (): void => {
    renderAll(batch, 1500).forEach((html, i) => assertOwnMarkup(html, batch[i]));
    batch = [];
  };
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
      check();
    }
  }
  check();
});
