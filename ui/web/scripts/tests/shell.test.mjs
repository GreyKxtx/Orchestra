// The window's frame: the menu, the chat and the panel with its tabs
// (src/44-panel.js), and what opens in the panel.
//
// Run: node ui/web/scripts/tests/shell.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { answer, dispatch, handshakeFor, loadBundle, plain, ready, settled, tick } from "./harness.mjs";
import { clock } from "./tree-kit.mjs";

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

/** A page with the frame up and two tabs of the test's own in it. */
async function shell(opts = {}) {
  const b = loadBundle({ dom: true, window: { innerWidth: 1440 }, ...opts });
  const panel = b.globalFn("__orchPanel");
  assert.ok(panel, "the bundle does not offer the panel");
  const calls = [];
  const views = {};
  const add = (id, more = {}) => {
    panel.register({
      id,
      icon: "read",
      titleKey: "files.title",
      mount(host) {
        calls.push("mount " + id);
        views[id] = b.body.ownerDocument.createElement("div");
        host.append(views[id]);
      },
      onShow: (args, how) => calls.push("show " + id + (how.restored ? " restored" : "")),
      onHide: () => void calls.push("hide " + id),
      ...more,
    });
  };
  for (const id of opts.tabs || ["one", "two"]) add(id);
  if (opts.start !== false) await ready(b);
  const doc = b.body.ownerDocument;
  const key = (init, target = b.elementById("messages")) => target.dispatchEvent({ type: "keydown", ...init });
  const names = () => plain(panel.tabs());
  calls.length = 0;
  return { b, panel, calls, views, add, doc, key, names, root: doc.documentElement };
}

/** Elements that can be animated, by a clock the test holds. */
function animated(b, ...els) {
  const running = [];
  for (const el of els) {
    el.animate = () => {
      const a = { cancelled: false, onfinish: null, cancel: () => (a.cancelled = true) };
      running.push(a);
      return a;
    };
  }
  return running;
}
const side = (b) => b.elementById("work").querySelector(".pn");

test("a tab keeps its view when another is shown", async () => {
  const { panel, calls, views } = await shell();
  panel.open("one");
  const view = views.one;
  view.scrollTop = 70;
  panel.open("two");
  assert.equal(view.closest(".pn-view").hidden, true);
  panel.open("one");
  assert.ok(views.one === view);
  assert.equal(view.scrollTop, 70);
  assert.equal(view.closest(".pn-view").hidden, false);
  assert.deepEqual(calls, ["mount one", "show one", "hide one", "mount two", "show two", "hide two", "show one"]);
});

test("Changes and Map are always there, the rest open from the plus and close", async () => {
  const { b, panel, names, calls } = await shell();
  assert.deepEqual(names(), ["changes", "map"]);
  side(b).querySelector(".pn-add").click();
  const rows = b.body.querySelectorAll(".pn-menu button");
  assert.ok(rows.length >= 4, rows.map((r) => r.textContent).join(" | "));
  assert.equal(b.body.querySelector(".pn-menu").textContent.includes("Map"), false, "what is open is offered again");
  panel.open("one");
  assert.ok(!b.body.querySelector(".pn-menu"), "the menu stayed over the panel");
  assert.deepEqual(names(), ["changes", "map", "one"]);
  panel.close("map");
  assert.deepEqual(names(), ["changes", "map", "one"]);
  panel.close("one");
  assert.deepEqual(names(), ["changes", "map"]);
  assert.equal(panel.current(), "map", "the neighbour takes the place of what was closed");
  assert.equal(calls.at(-1), "hide one");
});

test("open tabs and width are remembered per project", async () => {
  const store = new Map();
  const localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, String(v)) };
  const first = await shell({ localStorage });
  first.panel.open("two");
  first.panel.setWidth(500);
  const kept = (k) => store.get("orchestra.project.p-default.panel." + k);
  assert.deepEqual([JSON.parse(kept("tabs")), kept("current"), kept("open"), kept("width")], [["two"], "two", "1", "500"]);

  const second = await shell({ localStorage });
  assert.deepEqual(second.names(), ["changes", "map", "two"]);
  assert.equal(second.panel.current(), "two");
  assert.equal(second.panel.width(), 500);
  second.panel.toggle();
  assert.equal(second.panel.current(), "");
  const third = await shell({ localStorage });
  assert.equal(third.panel.current(), "", "a folded panel came back open");
  third.panel.toggle();
  assert.equal(third.panel.current(), "two");
});

test("a tab remembered with an unknown id is skipped", async () => {
  const stored = { tabs: '["gone","two","changes",7]', current: "gone", open: "1" };
  const localStorage = { getItem: (k) => stored[k.replace("orchestra.project.p-default.panel.", "")] ?? null, setItem() {} };
  const { panel, names } = await shell({ localStorage });
  assert.deepEqual(names(), ["changes", "map", "two"]);
  assert.equal(panel.current(), "changes");
  const broken = await shell({ localStorage: { getItem: (k) => (k.endsWith("panel.tabs") ? "{nonsense" : null), setItem() {} } });
  assert.deepEqual(broken.names(), ["changes", "map"]);
});

const TWO = {
  projects: [
    { id: "A", path: "/a", name: "a", state: "ready", sessions: 0 },
    { id: "B", path: "/b", name: "b", state: "ready", sessions: 0 },
  ],
};

test("a project switched while the panel is moving ends the movement and shows its own tabs", async () => {
  const b = loadBundle({ dom: true, window: { innerWidth: 1440 } });
  b.setFetchResponder((url) => (/ui-state/.test(url) ? {} : TWO));
  const panel = b.globalFn("__orchPanel");
  const calls = [];
  panel.register({ id: "one", icon: "read", titleKey: "files.title", mount() {},
    onShow: () => calls.push("show"), onHide: () => void calls.push("hide"), onMove: (on) => calls.push(on ? "moving" : "still") });
  await settled();
  await handshakeFor(b, "A");
  panel.toggle(false);
  await settled();
  const running = animated(b, side(b), b.elementById("app"), b.elementById("messages"), b.elementById("composer-wrap"));
  panel.open("one");
  assert.equal(panel.moving(), true);
  assert.deepEqual(calls, ["moving", "show"]);
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  assert.equal(panel.moving(), false, "the old project's movement goes on");
  assert.ok(running.every((a) => a.cancelled));
  assert.deepEqual(calls.slice(0, 4).sort(), ["hide", "moving", "show", "still"]);
  assert.deepEqual(plain(panel.tabs()), ["changes", "map"]);
  assert.equal(panel.current(), "changes");
  dispatch(b, { type: "switchProject", projectId: "A" });
  await settled();
  assert.deepEqual(plain(panel.tabs()), ["changes", "map", "one"]);
  assert.equal(panel.current(), "one");
});

/** A desktop window whose browser commands are written down. */
function desktop() {
  const bounds = [];
  const said = [];
  return {
    bounds,
    said,
    tauri: {
      core: {
        invoke: async (command, args) => {
          said.push(command);
          // What of it is seen: outside the window it stands for the agent alone.
          if (command === "browser_bounds") bounds.push(args.rect.x < 1440 ? args.rect.width : 0);
          return command === "browser_cdp" ? { data: "" } : null;
        },
      },
    },
  };
}

test("the browser view follows the panel", async () => {
  const { bounds, said, tauri } = desktop();
  const { b, panel } = await shell({ tauri });
  b.setTauri(tauri);
  b.globalFn("__orchBrowserAgentSet")({ drive: true });
  void b.globalFn("__orchBrowserPanelOp")("navigate", { url: "https://example.com" });
  await settled();
  assert.equal(panel.current(), "browser");
  const stage = side(b).querySelector(".browser-stage");
  stage.getBoundingClientRect = () => ({ left: 700, top: 80, right: 1200, bottom: 700, width: 500, height: 620 });

  const running = animated(b, side(b));
  said.length = bounds.length = 0;
  panel.toggle();
  assert.equal(running.length, 0, "the panel moves with the page still over it");
  assert.equal(said[0], "browser_hide");
  await wait(20);
  assert.equal(running.length, 1);
  running[0].onfinish();
  await settled();

  bounds.length = 0;
  panel.toggle();
  await settled();
  assert.ok(bounds.every((w) => w === 0), "the page is placed while the panel is still moving");
  running.at(-1).onfinish();
  await settled();
  assert.equal(bounds.at(-1), 500, "the page was not placed after the movement");

  // A movement whose end is never said.
  panel.toggle();
  await wait(20);
  panel.toggle();
  await wait(400);
  assert.equal(panel.moving(), false);
  assert.equal(bounds.at(-1), 500);

  bounds.length = said.length = 0;
  panel.open("map");
  await settled();
  assert.ok(said.includes("browser_hide"), "the page stayed over the next tab");
});

test("Ctrl+B and Ctrl+J fold the sides", async () => {
  const { b, panel, key } = await shell();
  const rail = b.elementById("project-rail");
  assert.equal(panel.current(), "changes");
  key({ code: "KeyJ", key: "о", ctrlKey: true });
  assert.equal(panel.current(), "", "the key goes by its place, not by its letter");
  key({ code: "KeyJ", key: "j", ctrlKey: true, repeat: true });
  key({ code: "KeyJ", key: "j", ctrlKey: true, shiftKey: true });
  key({ code: "KeyJ", key: "j", ctrlKey: true, defaultPrevented: true });
  assert.equal(panel.current(), "");
  key({ code: "KeyJ", key: "j", ctrlKey: true });
  assert.equal(panel.current(), "changes");
  key({ code: "KeyB", key: "и", ctrlKey: true });
  assert.equal(rail.dataset.collapsed, "true");
  key({ code: "KeyB", key: "b", metaKey: true });
  assert.equal(rail.dataset.collapsed, "false");
});

/** What the terminal needs of a browser. */
function shellProgram() {
  const made = [];
  /** What the box of the terminal has room for, and the face each fit was made in. */
  const room = { cols: 80, rows: 24 };
  const faces = [];
  class Terminal {
    constructor(options) {
      made.push(this);
      this.options = { ...options };
      this.cols = 100;
      this.rows = 24;
    }
    loadAddon(addon) {
      addon.term = this;
    }
    open() {}
    onData() {}
    write() {}
    writeln() {}
    focus() {}
    dispose() {
      this.gone = true;
    }
    _core = { _renderService: { _renderer: { value: { _rowFactory: {} } } } };
    attachCustomKeyEventHandler(fn) {
      this.keys = fn;
    }
  }
  class CSSStyleSheet {
    replaceSync() {}
  }
  return {
    made,
    room,
    faces,
    window: {
      innerWidth: 1440,
      Terminal,
      FitAddon: { FitAddon: class {
        fit() {
          faces.push(this.term.options.fontFamily);
          Object.assign(this.term, room);
        }
      } },
      CSSStyleSheet,
      getComputedStyle: () => ({ zoom: "1", getPropertyValue: (name) => (name === "--mono" ? "Geist Mono" : "") }),
      URL,
    },
  };
}

test("a remembered terminal tab starts no shell until the person asks", async () => {
  const { made, window } = shellProgram();
  const stored = { tabs: '["terminal"]', current: "terminal", open: "1" };
  const localStorage = { getItem: (k) => stored[k.replace("orchestra.project.p-default.panel.", "")] ?? null, setItem() {} };
  const { b, panel } = await shell({ window, localStorage });
  assert.equal(panel.current(), "terminal");
  assert.equal(made.length, 0, "a shell was started because its tab was remembered");
  side(b).querySelector(".desk-start button").click();
  assert.equal(made.length, 1);
  panel.open("map");
  panel.open("terminal");
  assert.equal(made.length, 1, "coming back to the tab started another shell");
  assert.ok(!made[0].gone);
  panel.close("terminal");
  assert.ok(made[0].gone, "closing the tab left its shell running");
});

test("Ctrl+` opens the terminal and goes back to what was there", async () => {
  const { made, window } = shellProgram();
  const { panel, key, names } = await shell({ window });
  const tick = { code: "Backquote", key: "ё", ctrlKey: true };
  panel.open("map");
  key(tick);
  assert.equal(panel.current(), "terminal");
  assert.equal(made.length, 1);
  for (const code of ["Backquote", "KeyB", "KeyJ"]) {
    assert.equal(made[0].keys({ type: "keydown", code, ctrlKey: true }), false, code + " is kept by the shell");
  }
  assert.equal(made[0].keys({ type: "keydown", code: "KeyC", ctrlKey: true }), true);
  key(tick);
  assert.equal(panel.current(), "map");
  assert.ok(names().includes("terminal"), "hiding the terminal closed it");
  panel.toggle(false);
  key(tick);
  assert.equal(panel.current(), "terminal");
  key(tick);
  assert.equal(panel.current(), "", "the panel was folded before");
});

test("at 1100 the panel lies over the chat and Escape goes back to it", async () => {
  const { b, panel, key, root } = await shell({ window: { innerWidth: 1100 } });
  assert.equal(root.dataset.fit, "over");
  assert.equal(panel.current(), "", "a panel over the chat opened by itself");
  panel.open("one");
  assert.equal(side(b).dataset.open, "true");
  assert.match(side(b).querySelector(".pn-back").textContent, /Chat/);
  const input = b.elementById("input");
  input.value = "half a thought";
  key({ key: "Escape", code: "Escape" }, input);
  assert.equal(panel.current(), "one", "Escape from a text being written closed the panel");
  key({ key: "Escape", code: "Escape" });
  assert.equal(panel.current(), "");
  panel.open("one");
  side(b).querySelector(".pn-back").click();
  assert.equal(panel.current(), "");
});

test("Escape belongs to what is open over the panel first", async () => {
  const { b, panel, key } = await shell({ window: { innerWidth: 1100 } });
  panel.open("one");
  side(b).querySelector(".pn-add").click();
  key({ key: "Escape", code: "Escape" });
  assert.ok(!b.body.querySelector(".pn-menu"));
  assert.equal(panel.current(), "one");
  key({ key: "Escape", code: "Escape" });
  assert.equal(panel.current(), "");
});

test("at 760 one thing is on screen at a time", async () => {
  const { b, panel, root, key } = await shell({ window: { innerWidth: 760 } });
  const rail = b.elementById("project-rail");
  assert.equal(root.dataset.fit, "single");
  assert.notEqual(rail.dataset.over, "true");
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(rail.dataset.over, "true");
  panel.open("one");
  assert.notEqual(rail.dataset.over, "true", "the menu and the panel are both open");
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(panel.current(), "", "the menu opened under the panel");
  key({ key: "Escape", code: "Escape" });
  assert.notEqual(rail.dataset.over, "true");
  b.resizeWindow(1440);
  assert.equal(root.dataset.fit, "wide");
  assert.equal(panel.current(), "one", "the wide window forgot that its panel was open");
});

test("the columns keep their least widths, in the page's own pixels", async () => {
  const { b, panel, root } = await shell();
  const fit = (...a) => plain(b.globalFn("__orchPanelFit")(...a));
  assert.equal(fit({ page: 760 }).fit, "single");
  assert.equal(fit({ page: 761 }).fit, "over");
  assert.equal(fit({ page: 1100 }).fit, "over");
  for (const page of [761, 800, 1000, 1100, 1101, 1200, 1440, 2560]) {
    for (const menu of [74, 208, 282, 420]) {
      for (const want of [0, 100, 380, 5000]) {
        const got = fit({ page, menu, want, open: true });
        assert.equal(got.fit, page > 1100 ? "wide" : "over");
        assert.ok(got.panel >= 380, `panel ${got.panel} at ${page}`);
        // Over the chat the panel has all that the menu leaves; so has the chat.
        const chat = page - Math.min(menu, got.menuMax) - (got.fit === "wide" ? got.panel : 0);
        assert.ok(chat >= 420, `chat too narrow at ${page}/${menu}/${want}`);
        assert.ok(got.menuMax >= 208);
      }
    }
  }
  // 125%: 1300 window pixels are 1040 of the page's.
  const zoomed = await shell({ window: { innerWidth: 1300, getComputedStyle: () => ({ zoom: "1.25", getPropertyValue: () => "" }) } });
  assert.equal(zoomed.root.dataset.fit, "over");
  assert.equal(root.dataset.fit, "wide");
  const line = b.elementById("work").querySelector(".pn-grip");
  assert.equal(line.getAttribute("role"), "separator");
  assert.ok(line.getAttribute("aria-label"));
  const was = panel.width();
  line.dispatchEvent({ type: "keydown", key: "ArrowLeft" });
  assert.equal(panel.width(), was + 16, "the panel stands on the right of its line");
  line.dispatchEvent({ type: "dblclick" });
  assert.equal(panel.width(), was);
});

test("the trajectory and the agents open beside the chat", async () => {
  const { b, panel, names } = await shell();
  const app = b.elementById("app");
  const log = b.elementById("trajectory");
  b.elementById("view-trajectory-btn").click();
  assert.equal(panel.current(), "log");
  assert.equal(app.dataset.view, "chat", "the chat went away");
  assert.ok(side(b).contains(log), "the log was drawn anew and not moved");
  b.elementById("view-subagents-btn").click();
  assert.equal(panel.current(), "agents");
  assert.ok(side(b).contains(b.elementById("subagents-bar")));
  assert.ok(side(b).contains(log));
  b.elementById("view-chat-btn").click();
  assert.equal(panel.current(), "agents", "in a wide window the chat is there already");
  assert.deepEqual(names(), ["changes", "map", "log", "agents"]);
});

test("the agents' tab appears by itself and takes nothing away", async () => {
  const { b, panel, names } = await shell();
  const start = () =>
    b.post({ type: "toolBlock", phase: "start", toolName: "task_spawn", toolCallId: "c1", args: JSON.stringify({ description: "look", goal: "look" }) });
  start();
  assert.deepEqual(names(), ["changes", "map", "agents"]);
  assert.equal(panel.current(), "changes");
  panel.close("agents");
  b.post({ type: "toolBlock", phase: "start", toolName: "task_spawn", toolCallId: "c2", args: JSON.stringify({ description: "more", goal: "more" }) });
  assert.deepEqual(names(), ["changes", "map"], "a tab the person closed came back while the same agents work");
  b.post({ type: "clearMessages" });
  start();
  assert.deepEqual(names(), ["changes", "map", "agents"]);
  b.post({ type: "clearMessages" });
  assert.deepEqual(names(), ["changes", "map"], "an empty tab of agents was left");
});

test("popups opened from a view close when it goes", async () => {
  const { b, panel, views } = await shell();
  const UI = b.globalFn("__orchUI");
  panel.open("one");
  const anchor = UI.el("button", "x");
  views.one.append(anchor);
  UI.popup(anchor, UI.el("div", "x-menu"));
  panel.open("two");
  assert.ok(!b.body.querySelector(".x-menu"));
});

test("the tabs are worked from the keyboard", async () => {
  const { b, panel, doc, names } = await shell();
  panel.open("one");
  const at = () => side(b).querySelector('[role="tab"][aria-selected="true"]');
  assert.equal(side(b).querySelector('[role="tablist"]').querySelectorAll('[role="tab"]').filter((n) => n.tabIndex === 0).length, 1);
  at().focus();
  at().dispatchEvent({ type: "keydown", key: "ArrowRight" });
  assert.equal(panel.current(), "changes");
  assert.ok(doc.activeElement === at());
  at().dispatchEvent({ type: "keydown", key: "ArrowLeft" });
  assert.equal(panel.current(), "one");
  at().dispatchEvent({ type: "keydown", key: "Delete" });
  assert.deepEqual(names(), ["changes", "map"]);
  assert.ok(doc.activeElement === at(), "the focus was lost with the tab");
});

/** What the console is told while `run` goes on. */
async function complaints(b, run) {
  const said = [];
  const real = console.error;
  console.error = (...a) => said.push(a.map(String).join(" "));
  try {
    await run();
    await settled();
  } finally {
    console.error = real;
  }
  return said;
}

for (const hook of ["mount", "onShow", "onHide", "onMove", "onClose", "badge"]) {
  for (const [how, fail] of [["throws", () => { throw new Error("broken view"); }], ["rejects", () => Promise.reject(new Error("broken view"))]]) {
    test(`a view whose ${hook} ${how} does not lock the panel`, async () => {
      const { b, panel, calls, add } = await shell();
      add("bad", { [hook]: fail });
      const running = animated(b, side(b));
      const said = await complaints(b, async () => {
        panel.toggle(false);
        await wait(300);
        panel.open("bad");
        await wait(300);
        panel.open("one");
        await settled();
        panel.open("bad");
        await settled();
        panel.close("bad");
        await settled();
        panel.open("two");
      });
      assert.ok(said.some((l) => l.includes("bad." + hook)), "nobody was told: " + said.join("; "));
      assert.ok(running.length);
      assert.equal(panel.moving(), false);
      assert.equal(panel.current(), "two");
      assert.equal(calls.at(-1), "show two");
    });
  }
}

for (const hook of ["mount", "onShow"]) {
  for (const later of [false, true]) {
    test(`a tab says that its view did not open and tries again: ${hook}${later ? ", later" : ""}`, async () => {
      const { b, panel, add } = await shell();
      let sound = false;
      const got = [];
      add("bad", {
        mount(host) {
          host.append("half");
          if (hook === "mount" && !sound) {
            if (!later) throw new Error("no");
            return Promise.reject(new Error("no"));
          }
        },
        onShow(args) {
          got.push(args);
          if (hook === "onShow" && !sound) {
            if (!later) throw new Error("no");
            return Promise.reject(new Error("no"));
          }
        },
      });
      await complaints(b, async () => panel.open("bad", { file: "a" }));
      const host = side(b).querySelector("#pn-view-bad");
      assert.match(host.querySelector(".pn-broken").textContent, /could not open/);
      sound = true;
      host.querySelector(".pn-broken button").click();
      await settled();
      assert.ok(!host.querySelector(".pn-broken"));
      assert.equal(host.textContent, "half", "a failed mount left its half behind");
      assert.deepEqual(plain(got.at(-1)), { file: "a" });
    });
  }
}

test("a view that takes longer to go than the panel to move does not hold the panel", async () => {
  const { b, panel, add } = await shell();
  let gone = () => {};
  add("slow", { onHide: () => new Promise((r) => (gone = r)) });
  panel.toggle(false);
  await settled();
  const running = animated(b, side(b));
  panel.open("slow");
  assert.equal(panel.moving(), true);
  panel.open("one");
  running[0].onfinish();
  await settled();
  gone();
  await settled();
  assert.equal(panel.moving(), false, "the end came while nobody listened");
  assert.equal(panel.current(), "one");
});

test("a menu folded back before it has moved leaves nothing moving", async () => {
  const { b, panel, key } = await shell();
  const app = b.elementById("app");
  animated(b, side(b), app);
  const lefts = [282, 74, 282, 282];
  app.getBoundingClientRect = () => ({ left: lefts.shift() ?? 282, top: 0, width: 500, height: 500, right: 0, bottom: 0 });
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(panel.moving(), true);
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(panel.moving(), false);
});

test("after a project switch the next tab waits for the last one to be gone", async () => {
  // The panel waits for a view so long and no longer: on a busy computer that
  // was over before the test had looked. This clock stands still.
  const b = loadBundle({ dom: true, window: { innerWidth: 1440, ...clock().window } });
  b.setFetchResponder((url) => (/ui-state/.test(url) ? {} : TWO));
  const panel = b.globalFn("__orchPanel");
  const calls = [];
  let gone = () => {};
  panel.register({ id: "one", icon: "read", titleKey: "files.title", mount() {}, onShow() {},
    onHide: () => new Promise((r) => (gone = () => (calls.push("gone"), r()))) });
  panel.register({ id: "changes", icon: "diff", titleKey: "panel.changes", fixed: true, mount() {}, onShow: () => calls.push("changes") });
  await settled();
  await handshakeFor(b, "A");
  panel.open("one");
  await settled();
  calls.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await settled();
  assert.deepEqual(calls, [], "the next tab came up under the page of the last");
  gone();
  await settled();
  assert.deepEqual(calls, ["gone", "changes"]);
});

test("what is done before the project's settings arrive is added to them", async () => {
  let answer = () => {};
  const store = {};
  const b = loadBundle({ dom: true, window: { innerWidth: 1440 }, uiState: { theme: "dark" } });
  b.setFetchResponder((url, init) => {
    if (!/ui-state/.test(url)) return { projects: [{ id: "p-default", path: "/w", name: "w", state: "ready", sessions: 0 }] };
    if (init.method === "PATCH") return Object.assign(store, JSON.parse(init.body)), {};
    return /scope=p-default/.test(url) ? new Promise((r) => (answer = r)) : {};
  });
  const panel = b.globalFn("__orchPanel");
  for (const id of ["one", "two", "three"]) panel.register({ id, icon: "read", titleKey: "files.title", mount() {} });
  await settled();
  panel.open("three");
  panel.setWidth(500);
  await wait(350);
  assert.equal(store["panel.tabs"], undefined, "the saved tabs were written over");
  answer({ "panel.tabs": '["one","two"]', "panel.current": "one", "panel.open": "1", "panel.width": "700" });
  await wait(350);
  assert.deepEqual(plain(panel.tabs()), ["changes", "map", "one", "two", "three"]);
  assert.equal(panel.current(), "three");
  assert.equal(panel.width(), 500);
  assert.deepEqual(JSON.parse(store["panel.tabs"]), ["one", "two", "three"]);
});

test("a terminal opened by a click has nothing to go back to", async () => {
  const { window } = shellProgram();
  const { panel, key } = await shell({ window });
  const tick = { code: "Backquote", key: "`", ctrlKey: true };
  panel.open("map");
  key(tick);
  panel.open("one");
  panel.open("terminal");
  key(tick);
  assert.equal(panel.current(), "", "it went back to what was there the time before");
});

test("one Escape does one thing, the innermost first", async () => {
  const { b, panel, key, doc } = await shell({ window: { innerWidth: 760 } });
  const rail = b.elementById("project-rail");
  const esc = { key: "Escape", code: "Escape" };
  key({ code: "KeyB", key: "b", ctrlKey: true });
  const search = rail.appendChild(doc.createElement("input"));
  search.value = "core";
  search.addEventListener("keydown", () => (search.value = ""));
  key(esc, search);
  assert.equal(rail.dataset.over, "true", "clearing the search closed the menu as well");
  key(esc, search);
  assert.notEqual(rail.dataset.over, "true");

  let selected = true;
  panel.register({ id: "pick", icon: "read", titleKey: "files.title", mount() {}, holdsEscape: () => selected });
  doc.addEventListener("keydown", () => (selected = false));
  panel.open("pick");
  key(esc);
  assert.equal(panel.current(), "pick", "dropping the selection closed the panel as well");
  key(esc);
  assert.equal(panel.current(), "");
});

test("what is covered cannot be reached, and gets its focus back", async () => {
  const { b, panel, doc, key } = await shell({ window: { innerWidth: 1100 } });
  const [app, wrap, input, viewer] = ["app", "composer-wrap", "input", "diff-viewer"].map((id) => b.elementById(id));
  const ask = b.elementById("overlay");
  ask.classList.add("hidden");
  wrap.append(input);
  app.append(wrap, viewer);
  input.focus();
  panel.open("one");
  assert.equal(wrap.inert, true, "a message can be sent from under the panel");
  assert.ok(!viewer.inert, "what lies over everything is shut as well");
  assert.ok(side(b).contains(doc.activeElement));
  assert.equal(side(b).inert, false);
  const said = () => side(b).querySelector('.pn-head [role="status"]').textContent;
  assert.equal(said(), "");
  ask.classList.remove("hidden");
  panel.refresh("one");
  assert.equal(said(), "Chat asks you");
  assert.equal(side(b).querySelector(".pn-back-ask").hidden, false);
  ask.classList.add("hidden");
  key({ key: "Escape", code: "Escape" });
  assert.equal(wrap.inert, false);
  assert.ok(doc.activeElement === input, "the focus did not come back");

  // A question that came meanwhile is what the person goes back for.
  panel.open("one");
  ask.classList.remove("hidden");
  const answer = doc.createElement("button");
  ask.querySelector = () => answer;
  wrap.append(answer);
  side(b).querySelector(".pn-back").click();
  assert.ok(doc.activeElement === answer);
  ask.classList.add("hidden");

  // The menu over the chat, and the widened panel.
  b.resizeWindow(760);
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(wrap.inert, true, "the chat takes keys under the menu");
  key({ key: "Escape", code: "Escape" });
  assert.equal(wrap.inert, false);
  b.resizeWindow(1440);
  panel.open("one");
  assert.equal(wrap.inert, false);
  side(b).querySelector(".pn-max").click();
  assert.equal(wrap.inert, true);
  side(b).querySelector(".pn-back").click();
  assert.equal(wrap.inert, false);
  assert.equal(panel.current(), "one");
});

test("a menu folded in a wide window is whole where there is room for one thing", async () => {
  const { b, key } = await shell();
  const rail = b.elementById("project-rail");
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(rail.dataset.collapsed, "true");
  b.resizeWindow(760);
  assert.equal(rail.dataset.collapsed, "false", "only the strip of projects would fill the window");
  key({ code: "KeyB", key: "b", ctrlKey: true });
  assert.equal(rail.dataset.over, "true");
  b.resizeWindow(1440);
  assert.equal(rail.dataset.collapsed, "true", "the wide window forgot that its menu was folded");
});

test("the review list's keys are not pressed from beside the chat, nor under what covers it", async () => {
  const { b, panel, doc, views } = await shell();
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "pending_ops", session_id: "s-1", data: {
    ops: [{ op: "file.write_atomic", path: "a.go" }], diff: [{ path: "a.go", before: "", after: "a" }], applied: false } } });
  await tick();
  b.elementById("pending-toggle-btn").click();
  b.read();
  const count = () => b.sent.filter((m) => /session\.(apply|discard)_pending/.test(m.method)).length;
  panel.open("one");
  const menuButton = b.elementById("project-rail").appendChild(doc.createElement("button"));
  for (const from of [views.one, side(b).querySelector('[role="tab"]'), menuButton]) {
    for (const k of ["x", "a", "Enter"]) from.dispatchEvent({ type: "keydown", key: k });
  }
  await tick();
  assert.equal(count(), 0, "a key pressed beside the chat settled its files");
  b.resizeWindow(1100);
  panel.open("one");
  doc.body.dispatchEvent({ type: "keydown", key: "x" });
  await tick();
  assert.equal(count(), 0, "a key settled files nobody sees");
  panel.toggle(false);
  doc.body.dispatchEvent({ type: "keydown", key: "x" });
  await tick();
  assert.equal(count(), 1);
});

/** A desktop whose agent may drive the browser; every command is written down with what it was given. */
async function driven(innerWidth, opts = {}) {
  const said = [];
  /** What the page listens for from the desktop. */
  const heard = {};
  /** Addresses the view will not open. */
  const refused = new Set();
  const tauri = {
    core: { invoke: async (command, args) => {
      said.push([command, args]);
      if (command === "browser_open" && refused.has(args.url)) throw new Error("no such page");
      return command === "browser_cdp" ? JSON.stringify({ result: { value: true } }) : null;
    } },
    event: { listen: async (name, fn) => void (heard[name] = fn) },
  };
  const s = await shell({ tauri, ...opts, window: { ...opts.window, innerWidth } });
  // The page as it is nested.
  s.b.elementById("app").append(s.b.elementById("input"));
  s.b.elementById("input").tagName = "TEXTAREA";
  let calls = 0;
  /** What the agent asks of the browser, as the core sends it. */
  const op = async (name, args = {}) => {
    // Not the last socket: that may be the terminal's.
    s.b.deliverTo("p-default", { jsonrpc: "2.0", id: "call-" + ++calls, method: "browser/call", params: { op: name, params: args } });
    await settled();
    await wait(20);
  };
  dispatch(s.b, { type: "send", text: "look", mode: "build", profile: "", allowBrowser: true, allowBrowserDrive: true, files: [] });
  const over = async () => {
    answer(s.b, "session.message", {});
    await settled();
    await wait(20);
  };
  const tab = () => side(s.b).querySelector('.pn-tab[data-id="browser"] .pn-pick');
  return {
    ...s,
    said,
    heard,
    refused,
    tab,
    op,
    /** The turn ends. */
    over,
    navigate: (url = "https://example.com") => op("navigate", { url }),
    marked: () => Boolean(tab()) && /agent opened a page/i.test(tab().getAttribute("aria-label")) && tab().querySelector(".pn-badge").hidden === false,
    last: (command) => said.filter(([c]) => c === command).at(-1)?.[1],
  };
}

test("the agent opens a page and the person's focus stays", async () => {
  for (const url of ["https://example.com", "   "]) {
    const s = await driven(1440);
    const input = s.b.elementById("input");
    input.focus();
    await s.navigate(url);
    assert.equal(s.panel.current(), "browser", "beside the chat it covers nothing");
    assert.ok(!s.marked());
    assert.ok(s.doc.activeElement === input);
  }
  const s = await driven(1100);
  await s.navigate();
  assert.equal(s.panel.current(), "browser", "nobody was typing");
  const { tauri } = desktop();
  const { b, panel, doc } = await shell({ tauri });
  panel.open("browser");
  assert.ok(doc.activeElement === side(b).querySelector(".browser-url"), "a person who opens it types an address");
});

test("the agent's page stays behind what the person is typing in, and is marked", async () => {
  for (const innerWidth of [1100, 760]) {
    const s = await driven(innerWidth);
    const input = s.b.elementById("input");
    const button = s.b.elementById("chrome-inner").querySelector(".sh-panel");
    input.focus();
    await s.navigate();
    assert.equal(s.panel.current(), "", `the page covered the composer at ${innerWidth}`);
    assert.ok(s.doc.activeElement === input);
    assert.ok(!input.inert);
    assert.ok(s.marked(), "nothing says that a page was opened");
    assert.match(button.getAttribute("aria-label"), /agent opened a page/i, "the folded panel does not say it");
    assert.equal(button.dataset.news, "true");
    // Opening the panel shows what was there, and the mark waits for its tab.
    button.click();
    await settled();
    assert.equal(s.panel.current(), "changes");
    assert.ok(s.marked());
    s.tab().click();
    await settled();
    assert.equal(s.panel.current(), "browser");
    assert.ok(!s.marked(), "the mark stayed after the tab was opened");
    assert.doesNotMatch(button.getAttribute("aria-label"), /agent/i);
  }
});

test("the agent's page does not take the panel from under a field there", async () => {
  const { window } = shellProgram();
  const s = await driven(1440, { window });
  s.panel.open("terminal");
  const typing = side(s.b).querySelector(".desk-console").appendChild(s.doc.createElement("textarea"));
  typing.focus();
  await s.navigate();
  assert.equal(s.panel.current(), "terminal", "the terminal went from under the person's keys");
  assert.ok(s.doc.activeElement === typing);
  assert.ok(s.marked());

  s.panel.open("one");
  const field = s.views.one.appendChild(s.doc.createElement("input"));
  field.focus();
  await s.navigate();
  assert.equal(s.panel.current(), "one");
  assert.ok(s.marked());
  // What is not typed in may give way.
  field.type = "checkbox";
  await s.navigate();
  assert.equal(s.panel.current(), "browser");
  assert.ok(!s.marked());
  // Its own address field is in no danger.
  side(s.b).querySelector(".browser-url").focus();
  await s.navigate();
  assert.equal(s.panel.current(), "browser");
});

test("a page behind its tab has a place to be drawn in, outside the window", async () => {
  const s = await driven(1100);
  s.b.elementById("input").focus();
  await s.navigate();
  const opened = s.last("browser_open");
  assert.equal(opened.focus, false, "the new page takes the keyboard of the whole window");
  for (const rect of [opened.rect, s.last("browser_bounds").rect]) {
    assert.ok(rect.x >= 3 * 1100, "a window that grows would show the page before it is moved");
    assert.ok(rect.x + rect.width < 32768, "further than the system counts");
    assert.ok(rect.width >= 380 && rect.height >= 380, "the page has no size to be laid out in");
  }
  assert.ok(!s.said.some(([c]) => c === "browser_hide"));
  s.panel.close("browser");
  await wait(20);
  assert.equal(s.last("browser_bounds").rect.width, 0, "a closed tab left its page running at full size");

  await s.navigate();
  assert.ok(s.last("browser_bounds").rect.x >= 1100);
  s.panel.open("browser");
  await wait(20);
  assert.ok(s.last("browser_bounds").rect.x < 1100, "the opened page is still outside the window");

  const person = await driven(1440);
  person.panel.open("browser");
  side(person.b).querySelector(".browser-url").value = "https://example.com";
  person.b.globalFn("__orchBrowserAgentSet")({ drive: true });
  side(person.b).querySelector(".browser-url").dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  assert.equal(person.last("browser_open")?.focus, true);
});

test("back to the chat from the widened panel, by the keyboard", async () => {
  const { b, panel, doc } = await shell();
  const [app, wrap, input] = ["app", "composer-wrap", "input"].map((id) => b.elementById(id));
  const ask = b.elementById("overlay");
  ask.classList.add("hidden");
  const other = doc.createElement("button");
  wrap.append(input, other);
  app.append(wrap);
  panel.open("one");
  const [max, back] = [".pn-max", ".pn-back"].map((c) => side(b).querySelector(c));
  /** As Enter does it: the button has the focus first. */
  const press = (node) => (node.focus(), node.click());

  other.focus();
  press(max);
  assert.equal(wrap.inert, true);
  press(back);
  assert.equal(wrap.inert, false);
  assert.ok(doc.activeElement === other, "the focus stayed on a button that is gone");

  press(max);
  const answer = doc.createElement("button");
  wrap.append(answer);
  ask.querySelector = () => answer;
  ask.classList.remove("hidden");
  press(back);
  assert.ok(doc.activeElement === answer, "the question waits");
  ask.classList.add("hidden");

  // Nothing of the chat was ever held: then what the chat is there for.
  const fresh = await shell();
  fresh.b.elementById("overlay").classList.add("hidden");
  fresh.b.elementById("app").append(fresh.b.elementById("input"));
  fresh.panel.open("one");
  press(side(fresh.b).querySelector(".pn-max"));
  press(side(fresh.b).querySelector(".pn-back"));
  assert.ok(fresh.doc.activeElement === fresh.b.elementById("input"));

  // The other way back moves nothing: its button is still there.
  press(max);
  press(max);
  assert.ok(doc.activeElement === max);
});

test("a digit answers the question only from the chat, and only when it is seen", async () => {
  const { b, panel, doc, views } = await shell();
  let n = 0;
  const ask = async () => {
    b.deliver({ jsonrpc: "2.0", id: "ask-" + ++n, method: "question/ask", params: { questions: [{ question: "Which?", options: ["A", "B"] }] } });
    await tick();
    assert.ok(!b.elementById("overlay").classList.contains("hidden"));
    // A question that has just come takes no answer yet.
    await new Promise((r) => setTimeout(r, 450));
  };
  const answered = () => b.sent.some((m) => m.id === "ask-" + n && m.result);
  await ask();
  panel.open("one");
  const at = (parent, tag = "button", set = {}) => {
    const box = Object.assign(doc.createElement(tag), set);
    parent.append(box);
    return box.appendChild(doc.createElement("button"));
  };
  const dialog = at(doc.body, "dialog");
  const settings = at(doc.body, "div", { className: "rail-modal", hidden: true });
  const from = {
    "the panel": views.one,
    "a tab": side(b).querySelector('[role="tab"]'),
    "the menu": at(b.elementById("project-rail")),
    "a popup": at(doc.body, "div", { className: "ui-popup" }),
    "a menu of the composer": at(b.elementById("app"), "div", { className: "menu open" }),
  };
  for (const [where, node] of Object.entries(from)) {
    node.dispatchEvent({ type: "keydown", key: "1" });
    await tick();
    assert.ok(!answered(), "answered from " + where);
  }
  dialog.parentNode.setAttribute("open", "");
  dialog.dispatchEvent({ type: "keydown", key: "1" });
  dialog.parentNode.removeAttribute("open");
  settings.parentNode.hidden = false;
  settings.dispatchEvent({ type: "keydown", key: "1" });
  settings.parentNode.hidden = true;
  await tick();
  assert.ok(!answered(), "answered from a dialog");
  side(b).querySelector(".pn-max").click();
  doc.body.dispatchEvent({ type: "keydown", key: "1" });
  await tick();
  assert.ok(!answered(), "a covered question was answered");
  side(b).querySelector(".pn-back").click();
  // A dialog is open and the focus is on nothing in it.
  dialog.parentNode.setAttribute("open", "");
  doc.body.dispatchEvent({ type: "keydown", key: "1" });
  await tick();
  assert.ok(!answered(), "answered from under a dialog");
  dialog.parentNode.removeAttribute("open");
  doc.body.dispatchEvent({ type: "keydown", key: "2" });
  await tick();
  assert.deepEqual(plain(b.sent.find((m) => m.id === "ask-" + n && m.result).result.answers), ["B"]);
});

test("an Escape elsewhere leaves the selection of an agent nobody looks at", async () => {
  const { b, panel, doc } = await shell();
  b.post({ type: "toolBlock", phase: "start", toolName: "task_spawn", toolCallId: "c1", args: JSON.stringify({ description: "look", goal: "look" }) });
  panel.open("agents");
  await settled();
  // Whether one is selected shows in whom the next Escape is for.
  const agent = b.elementById("subagents-tree").querySelectorAll("[data-key]").at(-1);
  assert.ok(agent, "no agent was drawn");
  agent.click();
  panel.open("one");
  await settled();
  doc.body.dispatchEvent({ type: "keydown", key: "Escape" });
  panel.open("agents");
  await settled();
  b.resizeWindow(1100);
  panel.open("agents");
  doc.body.dispatchEvent({ type: "keydown", key: "Escape", code: "Escape" });
  assert.equal(panel.current(), "agents", "the selection was dropped while another tab was in front");
});

test("Escape leads back to the chat in a session that has had an agent", async () => {
  const esc = { type: "keydown", key: "Escape", code: "Escape" };
  for (const innerWidth of [1100, 1440, 760]) {
    const { b, panel, doc, key } = await shell({ window: { innerWidth } });
    b.post({ type: "toolBlock", phase: "start", toolName: "task_spawn", toolCallId: "c1", args: JSON.stringify({ description: "look", goal: "look" }) });
    panel.open("agents");
    await settled();
    assert.ok(b.elementById("subagents-tree").querySelector(".sa-pop"), "the agent's card was not made");
    panel.open("one");
    if (innerWidth === 1440) side(b).querySelector(".pn-max").click();
    if (innerWidth === 760) key({ code: "KeyB", key: "b", ctrlKey: true });
    assert.equal(panel.covers(), true);
    doc.body.dispatchEvent(esc);
    await settled();
    assert.equal(panel.covers(), false, "Escape did nothing at " + innerWidth);
  }
});

test("what was left open under the panel does not hold its Escape", async () => {
  const { b, panel, doc, key } = await shell({ window: { innerWidth: 1100 } });
  const wrap = b.elementById("composer-wrap");
  b.elementById("app").append(wrap);
  const [menu, cost] = [b.elementById("mode-menu"), b.elementById("cost-popover")];
  wrap.append(menu, cost);
  menu.className = "menu open";
  cost.classList.remove("hidden");
  key({ key: "Escape", code: "Escape" });
  panel.open("one");
  doc.body.dispatchEvent({ type: "keydown", key: "Escape", code: "Escape" });
  assert.equal(panel.current(), "", "a menu nobody sees took the key");
  // Seen, it is the innermost thing.
  b.resizeWindow(1440);
  panel.open("one");
  side(b).querySelector(".pn-max").click();
  const popup = doc.body.appendChild(Object.assign(doc.createElement("div"), { className: "ui-popup" }));
  doc.body.dispatchEvent({ type: "keydown", key: "Escape", code: "Escape" });
  assert.equal(panel.covers(), true);
  popup.remove();
});

test("a page behind its tab is drawn only while a turn uses it", async () => {
  const s = await driven(1100);
  const place = () => s.last("browser_bounds");
  s.b.elementById("input").focus();
  await s.navigate();
  assert.ok(place().rect.x > 1100);
  assert.equal(place().muted, false);
  await s.over();
  assert.equal(place().rect.width, 0, "the turn is over and its page is still drawn");
  assert.equal(place().muted, true, "a page nobody has opened can be heard");
  assert.ok(s.marked(), "the mark went with the turn");
  s.tab().click();
  await settled();
  await wait(20);
  assert.equal(place().muted, false);
  assert.ok(s.last("browser_bounds").rect.x < 1100);
  assert.ok(!s.marked());

  // Looked at and left while the turn goes on.
  const t = await driven(1440);
  await t.navigate();
  assert.equal(t.panel.current(), "browser");
  const at = () => t.last("browser_bounds").rect;
  t.panel.open("one");
  await settled();
  await wait(20);
  assert.ok(at().x > 1440 && at().width >= 380, "the agent's page is not drawn once its tab is left");
  await t.over();
  assert.equal(at().width, 0);
  assert.equal(t.last("browser_bounds").muted, false, "the person has opened it: its sound is theirs");
});

test("a page the person left is drawn again before the agent looks at it", async () => {
  const s = await driven(1440);
  await s.navigate();
  await s.over();
  s.panel.open("one");
  await settled();
  await wait(20);
  assert.equal(s.last("browser_bounds").rect.width, 0, "nobody works in it");
  dispatch(s.b, { type: "send", text: "again", mode: "build", profile: "", allowBrowser: true, files: [] });
  s.said.length = 0;
  await s.op("screenshot");
  const at = (what) => s.said.findIndex(what);
  const placed = at(([c, a]) => c === "browser_bounds" && a.rect.x > 1440);
  assert.ok(placed >= 0, "a picture is taken of a page that is not drawn");
  assert.ok(placed < at(([c]) => c === "browser_cdp"));
});

/** A live terminal in front, and the sizes its process has been told. */
async function live(opts = {}) {
  const program = shellProgram();
  const s = await shell({ window: program.window, ...opts });
  s.panel.open("terminal");
  await settled();
  const terminal = s.b.allSocketsFor("p-default").at(-1);
  terminal.emit("open", {});
  // The terminal hears its socket by its on* properties.
  terminal.onopen();
  await settled();
  const sizes = () => s.b.sent.filter((m) => m.url.includes("/terminal")).map((m) => m.cols + "x" + m.rows);
  return { ...s, ...program, term: program.made[0], socket: () => s.b.allSocketsFor("p-default").at(-1), sizes };
}

test("the terminal lives while its tab is hidden", async () => {
  const s = await live();
  const socket = s.socket();
  assert.ok(socket.url.includes("/terminal"));
  assert.equal(s.sizes().at(-1), "80x24");
  const told = s.sizes().length;
  Object.assign(s.room, { cols: 61, rows: 30 });
  s.panel.open("map");
  await settled();
  assert.ok(!s.term.gone && !socket.closed, "hiding the tab ended the shell");
  assert.equal(s.sizes().length, told, "a terminal out of sight was measured");
  s.panel.open("terminal");
  await settled();
  assert.equal(s.made.length, 1);
  assert.equal(s.sizes().at(-1), "61x30", "the process was not told what it has room for now");
  s.panel.toggle(false);
  await settled();
  Object.assign(s.room, { cols: 90 });
  s.panel.toggle(true);
  await settled();
  assert.equal(s.sizes().at(-1), "90x30");
  s.panel.close("terminal");
  assert.ok(s.term.gone && socket.closed, "closing the tab left its shell running");
});

test("the terminal takes its face once it is there to be measured", async () => {
  const program = shellProgram();
  const s = await shell({ window: program.window });
  let arrived;
  const asked = [];
  s.doc.fonts = { load: (spec, text) => (asked.push([spec, text]), new Promise((r) => (arrived = r))) };
  s.panel.open("terminal");
  await settled();
  const term = program.made[0];
  assert.match(asked[0][0], /Geist Mono/);
  assert.match(asked[0][1], /[а-яё]/i, "the Cyrillic of the face is a file of its own");
  // Hidden, a letter measures nothing: the face waits for the tab.
  s.panel.open("map");
  await settled();
  arrived();
  await settled();
  assert.equal(term.options.fontFamily, "monospace");
  s.panel.open("terminal");
  await settled();
  assert.equal(term.options.fontFamily, "Geist Mono");
  assert.equal(program.faces.at(-1), "Geist Mono", "the size was not computed again in the new face");
});

test("a theme switch repaints the live terminal and keeps it", async () => {
  const s = await live();
  const before = s.term.options.theme;
  s.doc.documentElement.setAttribute("data-theme", "light");
  await settled();
  assert.notEqual(s.term.options.theme, before);
  assert.equal(s.made.length, 1);
  assert.ok(!s.term.gone);
});

/** The browser of a desktop window, opened by the person, with a page in it. */
async function browsing(innerWidth = 1440, opts = {}) {
  const s = await driven(innerWidth, opts);
  s.panel.open("browser");
  await settled();
  const q = (what) => side(s.b).querySelector(what);
  const url = q(".browser-url");
  url.value = "https://example.com";
  url.dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  q(".browser-stage").getBoundingClientRect = () => ({ left: 700, top: 80, right: 1200, bottom: 700, width: 500, height: 620 });
  const tool = (key) => q('.browser-toolbar [data-i18n-title="' + key + '"]');
  const menu = () => s.b.body.querySelector(".browser-menu.ui-popup");
  return { ...s, q, url, tool, menu };
}

const named = (el) => el.getAttribute("aria-label") || el.textContent.trim();

test("every button of the old browser bar is there", async () => {
  const s = await browsing();
  const bar = ["browser.back", "browser.forward", "browser.reload", "browser.links", "browser.pick", "browser.console", "browser.more"];
  for (const key of bar) assert.ok(s.tool(key)?.getAttribute("aria-label"), key);
  assert.ok(s.url.getAttribute("aria-label"), "the address field has no name");
  s.tool("browser.more").click();
  await settled();
  const controls = [...s.menu().querySelectorAll("button"), ...s.menu().querySelectorAll("select")];
  for (const c of controls) assert.match(named(c), /\p{L}{2}/u, "a control of the menu has no name: " + c.className);
  const names = controls.map(named).join(" | ");
  for (const word of [/Take screenshot/, /Capture area/, /Hard reload/, /Copy current URL/, /Open in a browser/, /Zoom out/, /Zoom in/, /100%/,
    /Search with/, /Outside browser/, /Clear cookies/, /Clear cache/, /Clear this site/]) assert.match(names, word);
});

test("the browser's own menus stay above the page", async () => {
  for (const key of ["browser.more", "browser.links"]) {
    const s = await browsing(1100);
    const button = s.tool(key);
    s.said.length = 0;
    button.focus();
    button.click();
    const menu = s.menu();
    assert.ok(menu, key + " is not shown through the kit, which tells the page to step aside");
    menu.getBoundingClientRect = () => ({ left: 800, top: 100, right: 1100, bottom: 400, width: 300, height: 300 });
    await wait(30);
    assert.equal(button.getAttribute("aria-expanded"), "true");
    assert.ok(menu.contains(s.doc.activeElement), "the keyboard does not go into the menu");
    assert.equal(s.last("browser_bounds")?.rect.width, 0, "the page lies over the menu");
    // Escape closes the menu, and the next one leads back to the chat.
    const esc = { key: "Escape", code: "Escape" };
    s.key(esc, s.doc.activeElement);
    await wait(30);
    assert.equal(s.menu(), null);
    assert.equal(s.panel.current(), "browser", "one Escape did two things");
    assert.ok(s.doc.activeElement === button);
    assert.ok(s.last("browser_bounds").rect.width > 0, "the page did not come back");
    s.key(esc, button);
    await settled();
    assert.equal(s.panel.current(), "");
  }
});

test("the search stays above the page", async () => {
  const s = await browsing(1100);
  const open = () => s.key({ key: "k", code: "KeyK", ctrlKey: true });
  open();
  const found = s.doc.querySelectorAll("dialog").find((d) => d.open);
  assert.ok(found, "Ctrl+K opened nothing");
  found.getBoundingClientRect = () => ({ left: 0, top: 0, right: 1100, bottom: 900, width: 1100, height: 900 });
  s.key({ key: "Escape", code: "Escape" }, s.doc.activeElement);
  await wait(30);
  s.said.length = 0;
  open();
  await wait(30);
  assert.equal(s.last("browser_bounds")?.rect.width, 0, "the page lies over the search");
  s.key({ key: "Escape", code: "Escape" }, s.doc.activeElement);
  await wait(30);
  assert.ok(!found.open);
  assert.equal(s.panel.current(), "browser", "one Escape did two things");
  assert.ok(s.last("browser_bounds").rect.width > 0, "the page did not come back");
});

test("a menu of the browser goes with its tab, and its button closes it", async () => {
  const s = await browsing();
  s.tool("browser.more").click();
  s.tool("browser.more").click();
  assert.equal(s.menu(), null);
  s.tool("browser.links").click();
  s.panel.open("map");
  await settled();
  assert.equal(s.menu(), null, "the menu stayed over the next tab");
});

test("an address the agent opens does not overwrite the one being typed", async () => {
  const s = await browsing();
  s.url.focus();
  s.url.value = "half a th";
  await s.navigate("https://other.example");
  assert.equal(s.url.value, "half a th");
  assert.ok(s.doc.activeElement === s.url);
});

test("a title a page gives itself is text in the saved links", async () => {
  const s = await browsing(1440, {
    localStorage: { getItem: (k) => (k.endsWith("browser.links") ? JSON.stringify([{ url: "https://x.example", title: "<img src=x>" }]) : null), setItem() {} },
  });
  await settled();
  s.tool("browser.links").click();
  assert.match(s.menu().textContent, /<img src=x>/);
  assert.equal(s.menu().querySelector("img"), null);
});

// A minimised window draws no frames.
test("a turn that ends with no frame to come still mutes and puts away the page", async () => {
  const frames = { on: true };
  const s = await driven(1100, { window: { requestAnimationFrame: (fn) => (frames.on ? setTimeout(fn, 0) : 0) } });
  s.b.elementById("input").focus();
  await s.navigate();
  assert.ok(s.last("browser_bounds").rect.width > 0);
  frames.on = false;
  await s.over();
  assert.equal(s.last("browser_bounds").rect.width, 0, "the page stayed drawn");
  assert.equal(s.last("browser_bounds").muted, true, "a page nobody has seen goes on making sound");
});

test("a browser tab with no page says so, and has no page to go back in", async () => {
  const s = await driven(1440);
  s.panel.open("browser");
  await settled();
  const q = (what) => side(s.b).querySelector(what);
  const moves = ["browser.back", "browser.forward", "browser.reload"].map((key) => q('.browser-toolbar [data-i18n-title="' + key + '"]'));
  const empty = q(".browser-empty");
  assert.match(empty.textContent, /No page open/);
  assert.ok(!empty.hidden);
  for (const b of moves) assert.equal(b.disabled, true, b.title);
  await s.navigate();
  assert.equal(empty.hidden, true);
  for (const b of moves) assert.equal(b.disabled, false, b.title);
});

test("a field only clicked into follows the page; a typed one is kept until it is left", async () => {
  const s = await browsing();
  await settled();
  const bar = (url) => s.heard["orchestra://browser-url"]({ payload: { url } });
  s.url.focus();
  await s.navigate("https://other.example");
  assert.equal(s.url.value, "https://other.example", "the bar names a page that is not open");
  bar("https://third.example/");
  assert.equal(s.url.value, "https://third.example/");
  s.url.value = "half a th";
  bar("https://fourth.example/");
  assert.equal(s.url.value, "half a th");
  s.url.dispatchEvent({ type: "blur" });
  assert.equal(s.url.value, "half a th", "what was typed is thrown away");
  // Typed and taken back: nothing was edited.
  s.url.value = "https://third.example/";
  s.url.dispatchEvent({ type: "blur" });
  assert.equal(s.url.value, "https://fourth.example/");
});

test("the browser's menus are walked with the arrows", async () => {
  const s = await browsing();
  s.tool("browser.more").click();
  await settled();
  const rows = [...s.menu().querySelectorAll("button")];
  for (const row of rows) assert.equal(row.getAttribute("role"), "menuitem", row.textContent);
  const press = (key) => s.doc.activeElement.dispatchEvent({ type: "keydown", key });
  assert.ok(s.doc.activeElement === rows[0]);
  press("ArrowDown");
  assert.ok(s.doc.activeElement === rows[1]);
  press("ArrowUp");
  press("ArrowUp");
  assert.ok(s.doc.activeElement === rows.at(-1));
  press("Home");
  assert.ok(s.doc.activeElement === rows[0]);
  press("End");
  assert.ok(s.doc.activeElement === rows.at(-1));
});

test("forgetting a link leaves the keyboard in the menu", async () => {
  const kept = new Map();
  const links = [{ url: "https://a.example", title: "a" }, { url: "https://b.example", title: "b" }];
  const s = await browsing(1440, {
    localStorage: {
      getItem: (k) => kept.get(k) ?? (k.endsWith("browser.links") ? JSON.stringify(links) : null),
      setItem: (k, v) => kept.set(k, String(v)),
    },
  });
  await settled();
  s.tool("browser.links").click();
  const drop = s.menu().querySelectorAll(".browser-link-x")[0];
  drop.focus();
  drop.click();
  await settled();
  await wait(20);
  assert.equal(s.menu().querySelectorAll(".browser-link-x").length, 1);
  assert.ok(s.menu().contains(s.doc.activeElement), "the focus fell out of the menu");
  assert.equal(s.doc.activeElement.getAttribute("role"), "menuitem");
});

// The window has its new width before it says so, and a key or a click may come between.
test("a panel opened as the window narrows stays open", async () => {
  const s = await shell();
  s.b.resizedUntold(1100);
  s.panel.open("one");
  await settled();
  s.b.resizeWindow();
  await settled();
  assert.equal(s.panel.current(), "one");
  assert.equal(s.panel.fit(), "over");
});

test("a panel closed as the window is resized stays closed", async () => {
  for (const [from, to] of [[1440, 1100], [1100, 1440]]) {
    const s = await shell({ window: { innerWidth: from } });
    s.panel.open("one");
    await settled();
    s.b.resizedUntold(to);
    s.panel.toggle(false);
    await settled();
    s.b.resizeWindow();
    await settled();
    assert.equal(s.panel.current(), "", from + " to " + to);
    s.b.resizeWindow(1440);
    await settled();
    assert.equal(s.panel.current(), "", "it came back by itself, " + from + " to " + to);
  }
});

test("a panel made wider as the window narrows is not folded", async () => {
  const s = await shell();
  s.panel.open("one");
  await settled();
  s.b.resizedUntold(1100);
  side(s.b).querySelector(".pn-max").click();
  await settled();
  s.b.resizeWindow();
  await settled();
  assert.equal(s.panel.current(), "one");
});

test("a panel opened as the window widens is open", async () => {
  const s = await shell({ window: { innerWidth: 1100 } });
  s.b.resizedUntold(1440);
  s.panel.open("one");
  await settled();
  s.b.resizeWindow();
  await settled();
  assert.equal(s.panel.current(), "one");
  assert.equal(s.panel.fit(), "wide");
});

test("the terminal's head says whose rights its shell has", async () => {
  const s = await live();
  assert.match(side(s.b).querySelector(".desk-bar").textContent, /with your rights/);
});

test("the terminal put away by its key as the window narrows stays away", async () => {
  const s = await live();
  s.b.resizedUntold(1100);
  s.key({ code: "Backquote", key: "`", ctrlKey: true });
  await settled();
  s.b.resizeWindow();
  await settled();
  assert.equal(s.panel.current(), "");
  s.b.resizeWindow(1440);
  await settled();
  assert.equal(s.panel.current(), "", "it came back by itself");
});

test("a tab closed as the window narrows is gone, and closed once", async () => {
  const s = await shell();
  let closed = 0;
  s.add("three", { onClose: () => void closed++ });
  s.panel.open("three");
  await settled();
  s.b.resizedUntold(1100);
  s.panel.close("three");
  await settled();
  s.b.resizeWindow();
  await settled();
  assert.ok(!s.names().includes("three"));
  assert.equal(closed, 1);
});

test("an address that would not open is not put back as the page", async () => {
  const s = await browsing();
  await settled();
  s.refused.add("https://nowhere.example");
  s.url.value = "https://nowhere.example";
  s.url.dispatchEvent({ type: "keydown", key: "Enter" });
  await settled();
  s.url.dispatchEvent({ type: "blur" });
  assert.equal(s.url.value, "https://example.com", "the bar names a page that is not open");
});

test("an address the agent could not open does not stay over the old page", async () => {
  const s = await browsing();
  await settled();
  s.refused.add("https://nowhere.example");
  s.b.elementById("input").focus();
  await s.navigate("https://nowhere.example");
  assert.equal(s.url.value, "https://example.com", "the bar names a page that is not open");
});

test("a panel closed as the window narrows is remembered as closed", async () => {
  for (const by of ["button", "terminal key"]) {
    const kept = new Map();
    const localStorage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => void kept.set(k, String(v)) };
    const s = by === "button" ? await shell({ localStorage }) : await live({ localStorage });
    if (by === "button") s.panel.open("one");
    await settled();
    assert.equal(kept.get("orchestra.project.p-default.panel.open"), "1", by);
    s.b.resizedUntold(1100);
    if (by === "button") s.panel.toggle(false);
    else s.key({ code: "Backquote", key: "`", ctrlKey: true });
    await settled();
    assert.equal(kept.get("orchestra.project.p-default.panel.open"), "0", by);
  }
});
