// A command's result reads as what it printed, and no result is shown with
// entities or taken as markup.
//
// Run: node ui/web/scripts/tests/command.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, handshake, tick } from "./harness.mjs";

async function page(lang = "en") {
  const copied = [];
  const navigator = { language: lang, userAgent: "node", clipboard: { writeText: async (t) => void copied.push(t) } };
  const b = await handshake(loadBundle({ dom: true, lang, window: { navigator } }));
  b.post({ type: "uiLang", lang });
  b.post({ type: "clearMessages" });
  return { b, log: b.elementById("messages"), copied };
}

let ids = 0;
function call(b, name, result, chunks = []) {
  const head = { type: "toolBlock", toolCallId: "k" + ++ids, toolName: name };
  b.post({ ...head, phase: "start" });
  b.post({ ...head, phase: "update", argsDelta: '{"command":"go"}' });
  for (const chunk of chunks) b.post({ type: "execChunk", step: 1, toolCallId: head.toolCallId, chunk });
  if (result !== null) b.post({ ...head, phase: "complete", content: result });
  return head.toolCallId;
}

const ran = (exit_code, stdout = "", stderr = "", truncated = false) =>
  JSON.stringify({ exit_code, stdout, stderr, duration_ms: 120, truncated });
/** As the core's event carries a long one: its start, cut. */
const cut = (s, at) => s.slice(0, at) + "...(truncated)";
const row = (log, id) => log.querySelector(`.tool-block[data-tool-id="${id}"]`);
const shown = (log, id) => ({
  note: row(log, id).querySelector(".tool-body-cmd")?.hidden === false ? row(log, id).querySelector(".tool-body-cmd").textContent : "",
  text: row(log, id).querySelector(".tool-body-pre").textContent,
});
const press = (log, id, action) => row(log, id).querySelector(`[data-body-action="${action}"]`).click();
const BAD = "go nosuch: unknown command\nRun 'go help' for usage.\n";

test("a command shows what it printed, under a quiet line of how it ended", async () => {
  for (const [lang, note] of [["en", "exit 2 · 120ms"], ["ru", "код 2 · 120 мс"]]) {
    const { b, log, copied } = await page(lang);
    const id = call(b, "bash", ran(2, "building\n", BAD));
    assert.deepEqual(shown(log, id), { note, text: BAD + "building" }, lang);
    press(log, id, "copy");
    await tick();
    assert.equal(copied.at(-1), BAD + "building", "copied as shown");
    press(log, id, "format");
    assert.deepEqual(shown(log, id), { note: "", text: ran(2, "building\n", BAD) }, "as it is");
    press(log, id, "copy");
    await tick();
    assert.equal(copied.at(-1), ran(2, "building\n", BAD));
  }
});

test("a command that printed nothing says so; one cut short says that", async () => {
  const { b, log } = await page("ru");
  const none = call(b, "exec.run", ran(0));
  assert.deepEqual(shown(log, none), { note: "код 0 · 120 мс", text: "Команда ничего не вывела" });
  const part = call(b, "exec", ran(0, "a\n", "", true));
  assert.deepEqual(shown(log, part), { note: "код 0 · 120 мс · вывод обрезан", text: "a" });
});

test("the start of a long result, as the core sends it, still reads as text", async () => {
  const { b, log } = await page();
  // Go writes "<" as an escape.
  const long = ran(1, "it's <b>\n".repeat(60), "late").replace(/</g, "\\u003c");
  for (let at = long.indexOf("it's") + 1; at < long.indexOf("it's") + 24; at++) {
    const id = call(b, "bash", cut(long, at));
    const got = shown(log, id);
    assert.equal(got.note, "exit 1 · output cut off", String(at));
    assert.ok("it's <b>\nit's <b>\n".startsWith(got.text), at + ": " + JSON.stringify(got.text));
  }
  const inErr = ran(1, "out\n", "e".repeat(400));
  const id = call(b, "bash", cut(inErr, 200));
  assert.match(shown(log, id).text, /^e+\nout$/);
});

test("live, stored and watched as it streamed, a command reads the same", async () => {
  const { b, log } = await page();
  const result = ran(0, "one\ntwo\n");
  const watched = call(b, "bash", null, ['{"a":', "1}\n"]);
  assert.equal(shown(log, watched).text, '{"a":1}\n', "while it runs, as printed");
  assert.equal(shown(log, watched).note, "");
  b.post({ type: "toolBlock", toolCallId: watched, toolName: "bash", phase: "complete", content: result });
  const live = shown(log, watched);
  assert.deepEqual(live, { note: "exit 0 · 120ms", text: "one\ntwo" });
  b.post({ type: "history", messages: [{ role: "assistant", segments: [{ kind: "tools", tools: [{ id: "s1", name: "bash", argsRaw: "{}", status: "completed", result }] }] }] });
  assert.deepEqual(shown(log, "s1"), live);
  b.post({ type: "uiLang", lang: "ru" });
  assert.equal(shown(log, "s1").note, "код 0 · 120 мс", "said again in the other language");
});

test("what is not that shape is shown as before", async () => {
  const { b, log } = await page();
  for (const raw of ["error: denied: no", '{"bg_id":"b1","status":"running"}', '{"exit_code":"x"}', '{"exit_code":1,"std', "{broken"]) {
    const id = call(b, "bash", raw);
    assert.equal(shown(log, id).note, "", raw);
    assert.ok(shown(log, id).text.length > 0, raw);
  }
});

test("no result is shown with entities or taken as markup", async () => {
  const { b, log } = await page();
  const hostile = `it's "x" <img src=x onerror=alert(1)> &lt; 39`;
  for (const name of ["ls", "bash"]) {
    const id = call(b, name, name === "bash" ? ran(0, hostile) : JSON.stringify({ note: hostile, n: 39, ok: true }));
    const pre = row(log, id).querySelector(".tool-body-pre");
    assert.equal(pre.querySelector("img"), null, name);
    assert.ok(pre.textContent.includes(name === "bash" ? hostile : JSON.stringify(hostile)), name + ": " + pre.textContent);
    assert.doesNotMatch(pre.textContent, /&#\d+;|&quot;/, name);
  }
});

test("a cut after the last of what was printed is not said to have lost any", async () => {
  const { b, log } = await page();
  const long = ran(0, "out\n", "err\n");
  const id = call(b, "bash", cut(long, long.indexOf('"duration_ms"') + 4));
  assert.deepEqual(shown(log, id), { note: "exit 0", text: "err\nout" });
});

test("a command that printed nothing has no count of lines above it", async () => {
  const { b, log } = await page();
  const id = call(b, "bash", ran(0));
  assert.equal(row(log, id).querySelector(".tool-body-meta").textContent, "");
});

test("the buttons of a command that printed nothing stand on its one line, with no bar over it", async () => {
  const { b, log } = await page("ru");
  const none = row(log, call(b, "bash", ran(0)));
  const line = none.querySelector(".tool-body-cmd").parentNode;
  assert.equal(line.querySelectorAll(".tool-body-btn").length, 2, "the line and its buttons are apart");
  assert.equal(line.classList.contains("tool-body-line"), true, "it is drawn as a bar");
  assert.equal(none.querySelectorAll(".tool-body-bar").length, 1);
  none.querySelector('[data-body-action="format"]').click();
  assert.equal(none.querySelector(".tool-body-bar").classList.contains("tool-body-line"), false, "as it is, it has a count to name");
  none.querySelector('[data-body-action="format"]').click();
  assert.equal(line.classList.contains("tool-body-line"), true);

  const some = row(log, call(b, "bash", ran(0, "a\n")));
  assert.equal(some.querySelector(".tool-body-bar").classList.contains("tool-body-line"), false);
  assert.equal(some.querySelector(".tool-body-bar").querySelector(".tool-body-cmd"), null, "under the bar, as before");
});
