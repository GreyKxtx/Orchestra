// The map and the project's state.
//
// Run: node ui/web/scripts/tests/map.test.mjs

import assert from "node:assert/strict";
import test from "node:test";
import { loadBundle, tick, handshake, ready, answerLast } from "./harness.mjs";

// ---- the project's state, on the graph ---------------------------------------

const checkReport = () => ({
  available: true,
  report: {
    at: "2026-12-22T20:00:00Z",
    criteria: [
      { name: "arch", state: "problems", problems: 1, new: 1 },
      { name: "tests", state: "unchecked", why: "this version does not check it" },
    ],
    findings: [
      {
        id: "cycle-1", criterion: "arch", kind: "cycle", level: "problem", status: "new", subject: "a, b",
        units: ["src/a.ts", "src/b.ts"], circle: ["src/a.ts", "src/b.ts", "src/a.ts"],
        cut: [{ from: "src/b.ts", to: "src/a.ts", at: { file: "src/b.ts", line: 1 } }],
      },
    ],
    coverage: { typescript: { linked: 2, unresolved: 0 } },
  },
});

/** The page with the state panel open and the check answered. */
async function openState() {
  const b = await ready(loadBundle({ dom: true }));
  b.globalFn("__orchPanel").open("map");
  const side = () => b.elementById("work").querySelector(".graph-side");
  const press = (text, among = b.elementById("work")) => {
    const btn = among.querySelectorAll("button").find((x) => x.textContent === text);
    assert.ok(btn, `no button "${text}"; there are: ${among.querySelectorAll("button").map((x) => x.textContent).join(" | ")}`);
    btn.click();
  };
  press("Project state");
  await tick();
  return { b, side, press };
}

test("the project's state is asked of the core and drawn by criterion", async () => {
  const { b, side } = await openState();
  assert.match(side().textContent, /Checking/);
  await answerLast(b, "project.check", checkReport());
  const rows = side().querySelectorAll(".graph-criterion").map((r) => r.className + ": " + r.textContent);
  assert.equal(rows.length, 2);
  assert.match(rows[0], /problems: .*Architecture/);
  assert.match(rows[1], /unchecked: .*Tests/, "what was not checked must not look good");
  assert.equal(side().querySelectorAll(".graph-finding").length, 1);
});

test("a finding explained goes to the composer and is sent by the person", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  side().querySelector(".graph-finding").click();
  assert.match(side().textContent, /src\/a\.ts → src\/b\.ts → src\/a\.ts/);
  press("Explain", side());
  assert.match(b.elementById("input").value, /src\/b\.ts:1/);
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "nothing is sent by itself");
});

test("a finding said to be meant is accepted with its reason, and the state is asked again", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  side().querySelector(".graph-finding").click();
  press("Meant to be so", side());
  side().querySelector(".graph-finding-why").value = " one module ";
  press("Save", side());
  const sent = await answerLast(b, "project.accept", { accepted: true });
  assert.deepEqual({ ...sent.params }, { id: "cycle-1", reason: "one module" });
  assert.equal(b.sent.filter((m) => m.method === "project.check").length, 2);
});

test("a check that failed says so and keeps the last report", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  press("Check again", side());
  await tick();
  const req = b.sent.filter((m) => m.method === "project.check").pop();
  b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message: "disk is full" } });
  await tick();
  assert.match(side().textContent, /disk is full/);
  assert.equal(side().querySelectorAll(".graph-finding").length, 1);
});

test("a graph opened before its project is reads it once the project is open", async () => {
  const stored = { open: "1", current: "map" };
  const localStorage = { getItem: (k) => stored[k.replace("orchestra.project.p-default.panel.", "")] ?? null, setItem() {} };
  const b = loadBundle({ dom: true, localStorage });
  await tick();
  assert.equal(b.globalFn("__orchPanel").current(), "map");
  assert.equal(b.sent.filter((m) => m.method === "index.graph").length, 0, "there is nothing to ask yet");
  await handshake(b);
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "index.graph").length, 1);
});

test("a fitted map follows its column's width until the person moves it", async () => {
  const b = await ready(loadBundle({ dom: true }));
  b.globalFn("__orchPanel").open("map");
  const canvas = b.elementById("work").querySelector(".graph-canvas");
  let width = 800;
  let middle = null; // the first shift of a drawing is the whole map's, the rest are labels
  const ctx = new Proxy({}, {
    get: (_, k) => (k === "translate" ? (x) => { middle ??= x; } : k === "measureText" ? () => ({ width: 10 }) : () => {}),
    set: () => true,
  });
  canvas.getContext = () => ctx;
  canvas.getBoundingClientRect = () => ({ top: 0, left: 0, width, height: 400, bottom: 400, right: width });
  await answerLast(b, "index.graph", {
    available: true,
    nodes: [{ id: "a", group: "folder" }, { id: "a/x.go", group: "file" }],
    links: [],
  });
  const links = b.elementById("work").querySelectorAll("button").find((x) => x.textContent === "Links");
  const draw = async () => { middle = null; links.click(); await new Promise((r) => setTimeout(r, 10)); return middle; };
  assert.equal(await draw(), 400);
  width = 500;
  assert.equal(await draw(), 250, "the map stays in the middle of a narrower column");
  const at = (type, x) => canvas.dispatchEvent({ type, clientX: x, clientY: 100, pointerId: 1, preventDefault() {} });
  at("pointerdown", 10); at("pointermove", 60); at("pointerup", 60);
  assert.equal(await draw(), 300);
  width = 700;
  assert.equal(await draw(), 300, "where the person put it is theirs");
});
