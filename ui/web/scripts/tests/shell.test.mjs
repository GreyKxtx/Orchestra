// The window's frame: the menu, the chat and the panel with its tabs
// (src/44-panel.js), and what opens in the panel.
//
// Run: node ui/web/scripts/tests/shell.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { dispatch, handshakeFor, loadBundle, plain, ready, settled, tick } from "./harness.mjs";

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
          if (command === "browser_bounds") bounds.push(args.rect.width);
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
  class Terminal {
    constructor() {
      made.push(this);
      this.options = {};
    }
    loadAddon() {}
    open() {}
    onData() {}
    write() {}
    writeln() {}
    focus() {}
    dispose() {
      this.gone = true;
    }
    attachCustomKeyEventHandler(fn) {
      this.keys = fn;
    }
  }
  class CSSStyleSheet {
    replaceSync() {}
  }
  return {
    made,
    window: {
      innerWidth: 1440,
      Terminal,
      FitAddon: { FitAddon: class { fit() {} } },
      CSSStyleSheet,
      getComputedStyle: () => ({ zoom: "1", getPropertyValue: () => "" }),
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
  for (const page of [1101, 1200, 1440, 2560]) {
    for (const menu of [74, 208, 282, 420]) {
      for (const want of [0, 100, 380, 5000]) {
        const got = fit({ page, menu, want, open: true });
        assert.equal(got.fit, "wide");
        assert.ok(got.panel >= 380, `panel ${got.panel} at ${page}`);
        assert.ok(page - Math.min(menu, got.menuMax) - got.panel >= 420, `chat too narrow at ${page}/${menu}/${want}`);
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
