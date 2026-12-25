// What the page says, in the reader's language.
//
// Run: node ui/web/scripts/tests/language.test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import {
  loadBundle,
  walk,
  dispatch,
  tick,
  handshake,
  ready,
  attachSettingsFrame,
  agentEvent,
  repoRoot,
  said,
} from "./harness.mjs";

// The chat speaks the viewer's language. The host decides which — a saved
// choice, else the browser's — and the renderer must redraw what it has
// already built, not only what it builds next.
test("the host tells the renderer which language to speak", async () => {
  const b = await handshake(loadBundle());
  const told = b.inbound.filter((m) => m.type === "uiLang");
  assert.equal(told.length, 1, "the renderer was never told a language");
  assert.equal(typeof told[0].lang, "string");

  // The access menu is built from the catalogue, so switching language has to
  // change what is in the DOM — not just what a later rebuild would produce.
  b.post({ type: "uiLang", lang: "ru" });
  await tick();
  const heads = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(heads.length > 0, "the access menu was never rebuilt");
  assert.ok(
    heads.some((h) => h.textContent === "Доступ"),
    `expected a Russian section heading, got: ${heads.map((h) => h.textContent).join(", ")}`
  );

  b.post({ type: "uiLang", lang: "en" });
  await tick();
  const back = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(
    back.some((h) => h.textContent === "Access"),
    `expected an English section heading, got: ${back.map((h) => h.textContent).join(", ")}`
  );
});

// The picker lives in the settings panel, which is a different document from
// the chat. A change there has to reach both — the renderer in this page and
// the panel itself — or the window ends up speaking two languages at once,
// which is the exact thing the whole catalogue exists to stop.
test("a language chosen in the settings panel reaches the chat and the panel", async () => {
  const b = await handshake(loadBundle());
  const posted = attachSettingsFrame(b);
  b.inbound.length = 0;
  posted.length = 0;

  b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru" });
  await tick();

  const told = b.inbound.filter((m) => m.type === "uiLang");
  assert.equal(told.length, 1, "the renderer was not told about the change");
  assert.equal(told[0].lang, "ru");

  const echoed = posted.filter((m) => m.type === "language");
  assert.equal(echoed.length, 1, "the panel was not told what was stored");
  assert.equal(echoed[0].lang, "ru");

  // And it landed: the renderer redrew a menu it had already built.
  const heads = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(
    heads.some((h) => h.textContent === "Доступ"),
    `expected the menu in Russian, got: ${heads.map((h) => h.textContent).join(", ")}`
  );
});

test("every text the page asks the catalogue for is there in both languages", () => {
  const box = { navigator: { language: "en" } };
  vm.createContext(box);
  vm.runInContext(
    fs.readFileSync(path.join(repoRoot, "ui/vscode/media/i18n.js"), "utf8") + "\n;this.catalogue = I18N_CATALOGUE;",
    box
  );
  const missing = [];
  for (const dir of ["ui/vscode/media/chat-src", "ui/web/src"]) {
    for (const file of fs.readdirSync(path.join(repoRoot, dir)).filter((f) => f.endsWith(".js"))) {
      const src = fs.readFileSync(path.join(repoRoot, dir, file), "utf8");
      for (const m of src.matchAll(/\bi18n\(\s*"([^"]+)"\s*[,)]/g)) {
        for (const lang of ["en", "ru"]) {
          if (box.catalogue[lang][m[1]] === undefined) missing.push(`${file}: ${m[1]} (${lang})`);
        }
      }
    }
  }
  assert.deepEqual(missing, []);
});

test("what the page says about a command is in Russian for a Russian reader", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "uiLang", lang: "ru" });
  const answersIn = async (msg, method, message) => {
    b.inbound.length = 0;
    dispatch(b, msg);
    await tick();
    if (method) {
      const req = b.sent.filter((m) => m.method === method).pop();
      assert.ok(req, `${method} was not called`);
      b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message } });
      await tick();
    }
    const last = said(b).pop() || "";
    assert.match(last, /[а-яё]{3,}/i, `${msg.cmd || msg.type} answers in English: ${last}`);
    return last;
  };
  await answersIn({ type: "slashCommand", cmd: "/rewind" });
  await answersIn({ type: "slashCommand", cmd: "/nope" }, "skill.invoke", "skill not found: nope");
  assert.match(await answersIn({ type: "slashCommand", cmd: "/deploy" }, "skill.invoke", "no model"), /no model/);
  await answersIn({ type: "slashCommand", cmd: "/workflow", arg: "nope" }, "workflow.run", "workflow not found");
  await answersIn({ type: "slashCommand", cmd: "/workflows" }, "workflow.list", "broken");
  await answersIn({ type: "slashCommand", cmd: "/compact" }, "session.compact", "session is busy");
  b.inbound.length = 0;
  b.deliver(agentEvent("s-1", { type: "recoverable_error", content: "CONTEXT_PRESSURE" }));
  assert.match(b.elementById("messages").childNodes.at(-1).textContent, /[а-яё]{3,}/i);
});

test("a refused project says why in Russian", async () => {
  const b = loadBundle();
  b.setFetchResponder(() => ({ __httpStatus: 503, error: "not_initialized" }));
  b.post({ type: "uiLang", lang: "ru" });
  await tick();
  await tick();
  const note = said(b).pop() || "";
  assert.match(note, /[а-яё]{3,}/i);
  assert.doesNotMatch(note, /[a-z]{4,}/i, note);
});

test("the list of chats and the queue are in the reader's language", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "uiLang", lang: "ru" });
  const now = new Date();
  const day = (n) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - n, 12).toISOString();
  b.post({
    type: "sessionList",
    sessions: [
      { id: "s-1", title: "a", updated_at: day(0), msg_count: 3 },
      { id: "s-2", title: "b", updated_at: day(1) },
      { id: "s-3", title: "c" },
    ],
  });
  const rows = b.elementById("session-menu-list").children;
  assert.deepEqual(rows.filter((r) => r.className === "menu-section").map((r) => r.textContent), ["Сегодня", "Вчера", "Раньше"]);
  assert.match(rows.find((r) => r.className === "menu-item session-row").title, /сообщ/);
  b.post({ type: "queueUpdate", items: [{ id: "q1", preview: "", fileCount: 2 }, { id: "q2", preview: "x" }] });
  const words = walk(b.elementById("message-queue")).map((n) => n.textContent).join(" ");
  assert.doesNotMatch(words, /message|attachment|queued/, words);
  assert.match(b.elementById("send").title, /[а-яё]{3,}/i, "the send button");
});

// The tab beside the chat calls them «Помощники»; a second word for the same
// thing reads as a second thing.
test("a helper of the agent has one name in Russian", () => {
  const catalogue = fs.readFileSync(path.join(repoRoot, "ui", "vscode", "media", "i18n.js"), "utf8");
  const others = catalogue.split("\n").filter((l) => /(под|суб|саб)-?агент/i.test(l));
  assert.deepEqual(others, []);
});

test("the page names its language, from the start and when it changes", async () => {
  const b = loadBundle({ dom: true, lang: "ru", window: { navigator: { language: "ru", userAgent: "node" } } });
  const doc = b.document;
  assert.equal(doc.documentElement.lang, "ru");
  await handshake(b);
  b.post({ type: "uiLang", lang: "ru" });
  assert.equal(doc.documentElement.lang, "ru");
  b.post({ type: "uiLang", lang: "en" });
  assert.equal(doc.documentElement.lang, "en");
});
