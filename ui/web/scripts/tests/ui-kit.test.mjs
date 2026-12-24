// The shared popup, toast and keyed list (src/04-ui-kit.js).
//
// Run: node ui/web/scripts/tests/ui-kit.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, settled, tick } from "./harness.mjs";

/** The page with something to open popups from. */
async function kit(opts) {
  const b = loadBundle({ dom: true, ...opts });
  await tick();
  const UI = b.globalFn("__orchUI");
  assert.ok(UI, "the bundle does not offer the UI kit");
  const doc = b.body.ownerDocument;
  const button = (label) => {
    const el = UI.el("button", "x-anchor", label);
    b.body.append(el);
    return el;
  };
  const press = (target) => target.dispatchEvent({ type: "pointerdown" });
  const key = (name) => (doc.activeElement || b.body).dispatchEvent({ type: "keydown", key: name });
  return { b, UI, doc, button, press, key };
}

const box = (left, top, width, height) => ({ left, top, width, height, right: left + width, bottom: top + height });

test("an open popup is known to the browser view", async () => {
  const { UI, button } = await kit();
  const el = UI.el("div", "x-menu");
  const rect = box(10, 20, 200, 100);
  el.getBoundingClientRect = () => rect;
  assert.ok(!UI.popupRects().includes(rect));
  const p = UI.popup(button("open"), el);
  assert.ok(UI.popupRects().includes(rect), "the page would stay on top of the popup");
  p.close();
  assert.ok(!UI.popupRects().includes(rect), "the page would stay hidden for a popup that is gone");
});

test("a toast is known to the browser view until it goes", async () => {
  const { b, UI } = await kit();
  const before = UI.popupRects().length;
  const t = UI.toast("Saved");
  assert.equal(UI.popupRects().length, before + 1);
  assert.match(b.body.textContent, /Saved/);
  t.close();
  assert.equal(UI.popupRects().length, before);
  assert.doesNotMatch(b.body.textContent, /Saved/);
});

test("Escape closes only the top popup and returns focus", async () => {
  const { UI, doc, button, key } = await kit();
  const anchor = button("menu");
  const menu = UI.el("div", "x-menu");
  const item = UI.el("button", "x-item", "more");
  menu.append(item);
  const sub = UI.el("div", "x-sub");
  const closed = [];
  anchor.focus();
  UI.popup(anchor, menu, { onClose: () => closed.push("menu") });
  item.focus();
  UI.popup(item, sub, { onClose: () => closed.push("sub") });

  key("Escape");
  assert.deepEqual(closed, ["sub"]);
  assert.equal(doc.activeElement, item);
  assert.ok(menu.parentNode, "the popup under it closed as well");

  key("Escape");
  assert.deepEqual(closed, ["sub", "menu"]);
  assert.equal(doc.activeElement, anchor);

  key("Escape");
  assert.deepEqual(closed, ["sub", "menu"], "onClose ran twice");
});

test("one popup is open at a time, and a second one closes the first", async () => {
  const { UI, button } = await kit();
  const first = UI.el("div", "x-menu");
  const second = UI.el("div", "x-menu");
  const one = button("one");
  let closed = 0;
  UI.popup(one, first, { onClose: () => closed++ });
  assert.equal(one.getAttribute("aria-expanded"), "true");
  UI.popup(button("two"), second);
  assert.equal(closed, 1);
  assert.equal(one.getAttribute("aria-expanded"), "false");
  assert.equal(first.parentNode, null);
  assert.ok(second.parentNode);
});

test("a press outside closes the popup, a press on it or on its anchor does not", async () => {
  const { b, UI, doc, button, press } = await kit();
  const anchor = button("menu");
  const elsewhere = button("elsewhere");
  const el = UI.el("div", "x-menu");
  const item = UI.el("button", "x-item", "one");
  el.append(item);
  let closed = 0;
  UI.popup(anchor, el, { onClose: () => closed++ });
  press(item);
  press(anchor);
  assert.equal(closed, 0);
  elsewhere.focus();
  press(b.body);
  assert.equal(closed, 1);
  assert.equal(doc.activeElement, elsewhere, "focus was pulled back from where the person went");
});

test("a popup closed by its owner gives focus back only if it had it", async () => {
  const { UI, doc, button } = await kit();
  const anchor = button("menu");
  const elsewhere = button("elsewhere");
  const el = UI.el("div", "x-menu");
  const item = UI.el("button", "x-item", "one");
  el.append(item);
  const p = UI.popup(anchor, el);
  item.focus();
  p.close();
  assert.equal(doc.activeElement, anchor);
  const q = UI.popup(anchor, el);
  elsewhere.focus();
  q.close();
  assert.equal(doc.activeElement, elsewhere);
});

test("a toast's action runs once and takes the toast down; without one it goes by itself", async () => {
  const { b, UI } = await kit();
  let undone = 0;
  UI.toast("Deleted", { action: "Undo", onAction: () => undone++, ms: 60000 });
  const undo = b.body.descendants().find((n) => n.tagName === "BUTTON" && n.textContent === "Undo");
  undo.click();
  undo.click();
  assert.equal(undone, 1);
  assert.doesNotMatch(b.body.textContent, /Deleted/);
  UI.toast("Copied", { ms: 5 });
  await new Promise((r) => setTimeout(r, 30));
  assert.doesNotMatch(b.body.textContent, /Copied/);
});

test("a toast leaves an open popup open", async () => {
  const { UI, button } = await kit();
  const el = UI.el("div", "x-menu");
  UI.popup(button("menu"), el);
  UI.toast("Saved").close();
  assert.ok(el.parentNode);
});

test("a keyed list keeps its nodes", async () => {
  const { b, UI, doc } = await kit();
  const host = UI.el("div", "x-list");
  b.body.append(host);
  let made = 0;
  const show = (items) =>
    UI.list(
      host,
      items,
      (it) => it.id,
      () => {
        made++;
        return UI.el("button", "x-row");
      },
      (node, it) => {
        node.textContent = it.name;
      }
    );
  show([{ id: 1, name: "a" }, { id: 2, name: "b" }, { id: 3, name: "c" }]);
  const [a, , c] = host.children;
  c.focus();
  show([{ id: 3, name: "C" }, { id: 1, name: "a" }, { id: 4, name: "d" }]);
  assert.deepEqual(host.children.map((n) => n.textContent), ["C", "a", "d"]);
  assert.equal(host.children[0], c);
  assert.equal(host.children[1], a);
  assert.equal(made, 4);
  assert.equal(doc.activeElement, c, "the row under the keyboard lost it");
});

test("a keyed list does not move the rows that stay where one above them goes", async () => {
  const { UI } = await kit();
  const host = UI.el("div", "x-list");
  const show = (ids) => UI.list(host, ids, (id) => id, () => UI.el("div", "x-row"));
  show(["a", "b", "c"]);
  let moved = 0;
  const insert = host.insertBefore.bind(host);
  host.insertBefore = (n, ref) => (moved++, insert(n, ref));
  show(["b", "c"]);
  assert.equal(moved, 0);
});

test("a popup goes with the anchor it was opened from", async () => {
  const { b, UI, doc, button } = await kit();
  const watching = doc.observers.size;
  const anchor = button("row menu");
  const menu = UI.el("div", "x-menu");
  const item = UI.el("button", "x-item", "more");
  menu.append(item);
  const sub = UI.el("div", "x-sub");
  const closed = [];
  UI.popup(anchor, menu, { onClose: () => closed.push("menu") });
  UI.popup(item, sub, { onClose: () => closed.push("sub") });
  item.focus();
  anchor.focus = () => assert.fail("focus was given to a button that is gone");
  anchor.remove();
  await tick();
  assert.deepEqual(closed, ["sub", "menu"]);
  assert.equal(menu.parentNode, null);
  assert.equal(sub.parentNode, null);
  assert.equal(doc.observers.size, watching, "the page is watched with nothing open");

  // Somewhere else on the page, nothing is closed.
  const other = button("other");
  const el = UI.el("div", "x-menu");
  UI.popup(other, el);
  const row = UI.el("div", "x-row");
  b.body.append(row);
  row.remove();
  await tick();
  assert.ok(el.parentNode);
});

test("a popup opened from inside another goes alone when only its own anchor does", async () => {
  const { UI, button } = await kit();
  const menu = UI.el("div", "x-menu");
  const item = UI.el("button", "x-item", "more");
  menu.append(item);
  const sub = UI.el("div", "x-sub");
  UI.popup(button("menu"), menu);
  UI.popup(item, sub);
  item.remove();
  await tick();
  assert.equal(sub.parentNode, null);
  assert.ok(menu.parentNode, "the menu under it closed as well");
});

test("a row that is only moved keeps its popup", async () => {
  const { b, UI } = await kit();
  const host = UI.el("div", "x-list");
  b.body.append(host);
  const show = (ids) => UI.list(host, ids, (id) => id, (id) => UI.el("button", "x-row", id));
  show(["a", "b", "c"]);
  const c = host.children[2];
  const el = UI.el("div", "x-menu");
  let closed = 0;
  UI.popup(c, el, { onClose: () => closed++ });
  show(["c", "a", "b"]);
  await tick();
  assert.equal(host.children[0], c);
  assert.equal(closed, 0);
  assert.ok(el.parentNode);
  show(["a", "b"]);
  await tick();
  assert.equal(closed, 1);
});

test("a window that changes its size closes the popup of an anchor that is gone", async () => {
  const { b, UI, button } = await kit();
  const anchor = button("menu");
  const el = UI.el("div", "x-menu");
  let closed = 0;
  UI.popup(anchor, el, { onClose: () => closed++ });
  anchor.getBoundingClientRect = () => assert.fail("a button that is gone was measured");
  anchor.remove();
  b.resizeWindow();
  assert.equal(closed, 1);
  assert.equal(el.parentNode, null);
});

test("a popup for an anchor that is not on the page does not stay", async () => {
  const { UI } = await kit();
  const before = UI.popupRects().length;
  const el = UI.el("div", "x-menu");
  let closed = 0;
  const p = UI.popup(UI.el("button", "x-anchor"), el, { onClose: () => closed++ });
  assert.equal(closed, 1, "it stands in the corner, with nothing to close it from");
  p.close();
  assert.equal(closed, 1);
  assert.equal(el.parentNode, null);
  assert.equal(UI.popupRects().length, before);
});

test("a toast stays while the pointer or the focus is on it, whichever leaves first", async () => {
  const { b, UI } = await kit();
  const later = () => new Promise((r) => setTimeout(r, 40));
  for (const [hold, release] of [
    [["focusin", "pointerenter"], ["pointerleave", "focusout"]],
    [["pointerenter", "focusin"], ["focusout", "pointerleave"]],
  ]) {
    UI.toast("Deleted", { action: "Undo", ms: 10 });
    const node = b.body.descendants().find((n) => n.className === "ui-toast");
    for (const type of hold) node.dispatchEvent({ type });
    node.dispatchEvent({ type: release[0] });
    await later();
    assert.ok(node.parentNode, `it went on ${release[0]}, while it was still held`);
    node.dispatchEvent({ type: release[1] });
    await later();
    assert.equal(node.parentNode, null);
  }
});

test("a popup that grows over the browser's page sends the page aside", async () => {
  const bounds = [];
  const tauri = {
    core: {
      invoke: async (command, args) => {
        if (command === "browser_bounds") bounds.push(args.rect.width);
        return command === "browser_cdp" ? { data: "" } : null;
      },
    },
  };
  const { b, UI, doc, button } = await kit({ tauri });
  b.globalFn("__orchBrowserAgentSet")({ drive: true });
  void b.globalFn("__orchBrowserPanelOp")("navigate", { url: "https://example.com" });
  await settled();
  const stage = b.elementById("work").descendants().find((n) => n.className === "browser-stage");
  assert.ok(stage, "the browser view is not up");
  stage.getBoundingClientRect = () => box(0, 300, 800, 600);

  const watching = doc.sizers.size;
  const el = UI.el("div", "x-menu");
  let rect = box(10, 20, 200, 100);
  el.getBoundingClientRect = () => rect;
  const p = UI.popup(button("open"), el);
  await settled();
  assert.equal(bounds.at(-1), 800, "the page went for a popup that does not reach it");
  rect = box(10, 20, 200, 400);
  doc.resized(el);
  await settled();
  assert.equal(bounds.at(-1), 0, "the page stayed on top of the popup");
  rect = box(10, 20, 200, 100);
  doc.resized(el);
  await settled();
  assert.equal(bounds.at(-1), 800, "the page did not come back");
  p.close();
  assert.equal(doc.sizers.size, watching, "a closed popup is still watched");
});

test("a popup goes with an anchor that is hidden and still on the page", async () => {
  const { UI, doc, button } = await kit();
  const anchor = button("menu");
  let seen = true;
  anchor.checkVisibility = () => seen;
  const watching = doc.sizers.size;
  const el = UI.el("div", "x-menu");
  let closed = 0;
  UI.popup(anchor, el, { onClose: () => closed++ });
  doc.resized(anchor);
  assert.equal(closed, 0, "a button that only changed its size lost its menu");
  seen = false;
  doc.resized(anchor);
  assert.equal(closed, 1);
  assert.equal(el.parentNode, null);
  assert.equal(doc.sizers.size, watching, "the anchor of a closed popup is still watched");
});

test("a part of the page that is put away takes the popups opened from it", async () => {
  const { b, UI, button } = await kit();
  const view = UI.el("div", "x-view");
  const inside = UI.el("button", "x-anchor", "inside");
  view.append(inside);
  b.body.append(view);
  const el = UI.el("div", "x-menu");
  UI.popup(inside, el);
  UI.closeIn(view);
  assert.equal(el.parentNode, null);
  UI.popup(button("outside"), el);
  UI.closeIn(view);
  assert.ok(el.parentNode, "a popup from elsewhere closed with it");
});

/** A line of 400, between 380 and 600, that gives way to the left. */
async function line() {
  const k = await kit();
  const node = k.UI.el("div", "x-line");
  k.b.body.append(node);
  const seen = [];
  let width = 400;
  const grip = k.UI.grip(node, {
    side: -1,
    get: () => width,
    range: () => ({ min: 380, max: 600 }),
    set: (px) => (width = px),
    reset: () => (width = 500),
    hold: (on) => seen.push(on),
  });
  const point = (type, clientX) => node.dispatchEvent({ type, clientX, button: 0, pointerId: 1 });
  const key = (name) => node.dispatchEvent({ type: "keydown", key: name });
  return { ...k, node, grip, point, key, seen, now: () => width };
}

test("a line between two panes is dragged in the page's own pixels, and stops at its limits", async () => {
  const { b, node, point, seen, now } = await line();
  b.globalFn("window").getComputedStyle = () => ({ zoom: "1.25" });
  point("pointermove", 10);
  assert.equal(now(), 400, "it moved without being held");
  point("pointerdown", 1000);
  point("pointermove", 900);
  assert.equal(now(), 480, "100 window pixels at 125% are 80 of the page's");
  assert.equal(node.getAttribute("aria-valuenow"), "480");
  point("pointermove", 100);
  assert.equal(now(), 600);
  point("pointerup", 100);
  point("pointermove", 1000);
  assert.equal(now(), 600, "it moved after it was let go");
  assert.deepEqual(seen, [true, false]);
});

test("a line between two panes answers the arrows, and a double click puts it back", async () => {
  const { node, key, point, now } = await line();
  assert.equal(node.getAttribute("role"), "separator");
  assert.deepEqual(["min", "max", "now"].map((k) => node.getAttribute("aria-value" + k)), ["380", "600", "400"]);
  key("ArrowLeft");
  assert.equal(now(), 416, "the pane is on the right: its line goes left to widen it");
  key("ArrowRight");
  key("ArrowRight");
  key("ArrowRight");
  assert.equal(now(), 380);
  key("End");
  assert.equal(now(), 600);
  point("dblclick", 0);
  assert.equal(now(), 500);
  assert.equal(node.getAttribute("aria-valuenow"), "500");
});
