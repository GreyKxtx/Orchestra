// The chat's markdown renderer (media/chat-src/03-markdown.js) for the tests.
// It is evaluated in a vm context so that a loop which does not end is a
// failed test with its input, not a hung run.
import * as fs from "node:fs";
import * as path from "node:path";
import * as vm from "node:vm";

const srcPath = path.join(__dirname, "..", "..", "media", "chat-src", "03-markdown.js");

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

/** Render every input, and name the one that threw or never finished. */
export function renderAll(inputs: string[], budgetMs = 3000): string[] {
  ctx.inputs = inputs;
  ctx.at = -1;
  try {
    // Copied out: an array of the other context is not deepEqual to one of ours.
    return [
      ...(vm.runInContext(
        `(() => { const out = []; for (const s of inputs) { at++; out.push(renderMarkdownToHtml(s)); } return out; })()`,
        ctx,
        { timeout: budgetMs }
      ) as string[]),
    ];
  } catch (err) {
    const why = err instanceof Error ? err.message : String(err);
    const input = JSON.stringify(inputs[ctx.at as number]);
    throw new Error(`renderMarkdownToHtml(${input.length > 200 ? `${input.slice(0, 200)}… (${input.length})` : input}): ${why}`);
  }
}
