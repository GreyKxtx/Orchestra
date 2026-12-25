// The map and the project's state.
//
// Run: node ui/web/scripts/tests/map.test.mjs

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { loadBundle, tick, handshake, ready, answerLast, plain, root } from "./harness.mjs";

// ---- where everything stands (71-map-model.js) --------------------------------

const model = loadBundle().globalFn("__orchMapModel");
const filesOf = (paths) => paths.map((id) => ({ id, group: "file", name: id, lines: 40 }));
const many = (n, name) => Array.from({ length: n }, (_, i) => name(i));

/** This repository, by the files Git has: a real tree, the same on every machine. */
const ownFiles = () =>
  execFileSync("git", ["ls-files", "-z"], { cwd: root + "/../..", encoding: "utf8", maxBuffer: 1 << 26 }).split("\0").filter(Boolean);

/** Every picture there is of a project: all levels, and every place in it. */
function* pictures(nodes, links = []) {
  const levels = model.mapLayout(nodes, links).levels;
  for (let level = 1; level <= Math.max(1, levels); level++) yield model.mapLayout(nodes, links, { level });
  for (const id of model.treeOf(nodes).dirs.keys()) yield model.mapLayout(nodes, links, { at: id || "." });
}

function assertApart(layout, what) {
  const { circles } = layout;
  for (let i = 0; i < circles.length; i++) {
    for (let j = 0; j < i; j++) {
      const [a, b] = [circles[i], circles[j]];
      if (!layout.at && model.parentOf(a.id) !== model.parentOf(b.id)) continue;
      assert.ok(Math.hypot(a.x - b.x, a.y - b.y) >= a.r + b.r - 1e-6, `${what}: ${a.id} lies on ${b.id}`);
    }
  }
}

test("the same project is laid out the same way twice", () => {
  const files = ownFiles();
  const links = [{ source: "internal/core", target: "llm", weight: 3 }, { source: "internal/core", target: "patch/ops", weight: 1 }];
  const first = model.mapLayout(filesOf(files), links);
  // The core may name its files in another order.
  const again = model.mapLayout(filesOf(files.slice().reverse()), links.slice().reverse());
  assert.deepEqual(plain(again), plain(first));
});

test("circles of one parent do not overlap", () => {
  for (const layout of pictures(filesOf(ownFiles()))) assertApart(layout, layout.at || "level " + layout.level);
  assertApart(model.mapLayout(filesOf(many(400, (i) => `d${i}/f.go`)), []), "400 folders");
});

test("a click in the centre of every circle opens that circle", () => {
  const nodes = filesOf(ownFiles());
  let n = 0;
  for (const layout of pictures(nodes)) {
    for (const c of layout.circles) {
      assert.equal(model.under(layout, c.x, c.y), c.id);
      n++;
    }
  }
  assert.ok(n > model.treeOf(nodes).dirs.size, "every folder was pressed");
});

test("a small circle beside a large one opens itself", () => {
  const layout = { circles: [{ id: "big", x: 0, y: 0, r: 12 }, { id: "small", x: 11, y: 0, r: 2 }], files: [] };
  assert.equal(model.under(layout, 11, 0), "small");
  assert.equal(model.under(layout, 3, 0), "big");
  assert.equal(model.under(layout, 60, 0), "");
});

test("names with Cyrillic, spaces and 200 characters", () => {
  const long = "д".repeat(200);
  const nodes = filesOf(["Мои документы/план работ.md", `${long}/a.go`, `x/${long}/b.go`, "x/😀 smile/c.go"]);
  for (const layout of pictures(nodes)) {
    for (const c of layout.circles) {
      assert.equal(model.under(layout, c.x, c.y), c.id);
      if (c.label) assert.ok(Array.from(c.label.text).length <= 24, c.label.text);
    }
  }
  assert.ok(model.mapLayout(nodes, []).circles.some((c) => c.name === "Мои документы"));
  assert.equal(model.mapLayout(nodes, [], { at: long }).at, long);
});

test("folders are linked by what the core says, and files by the links of files", () => {
  const g = model.fromGraph({
    nodes: [...filesOf(["a/in/x.go", "b/y.go", "main.go"]), { id: "a", group: "folder" }],
    links: [{ source: "a/in/x.go", target: "b/y.go", relation: "calls", weight: 9 }, { source: "b/y.go", target: "b", relation: "in_folder" }],
    folder_links: [{ source: "a/in", target: ".", weight: 2 }],
  });
  const at = (id) => model.mapLayout(g.nodes, g.folderLinks, { at: id, fileLinks: g.fileLinks });
  // A folder without files of its own has the links of what lies in it.
  assert.deepEqual(plain(at("a").links.map((l) => [l.a, l.b, l.w])), [["a", ".", 2]], "never added up from files");
  assert.deepEqual(plain(at(".").links.map((l) => [l.a, l.b])), [["a/in", "."]]);
  assert.deepEqual(plain(at("a/in/x.go").links.map((l) => [l.a, l.b, l.w])), [["a/in/x.go", "b/y.go", 9]]);
  assert.deepEqual(plain(model.mapLayout(g.nodes, g.folderLinks, { level: 1 }).links), [{ a: "a", b: ".", w: 2 }], "a folded folder speaks for its own");
  // A core from before v29 has none, and then nothing is said about them.
  const old = model.fromGraph({ nodes: g.nodes, links: [] });
  assert.equal(old.folderLinks, null);
  assert.equal(model.mapLayout(old.nodes, null, { at: "a" }).heads.length, 0);
});

test("what does not fit is counted", () => {
  const links = many(20, (i) => ({ source: `u${i}`, target: "a", weight: 1 }));
  const nodes = filesOf([...many(3000, (i) => `a/f${i}.go`), ...many(20, (i) => `u${i}/x.go`)]);
  const place = model.mapLayout(nodes, links, { at: "a" });
  assert.deepEqual(plain(place.more.map((m) => [m.side, m.n])), [["inside", 2760], ["in", 6]]);
  const seen = new Set();
  for (let inside = 0; inside < 13; inside++) for (const c of model.mapLayout(nodes, links, { at: "a", page: { inside } }).circles) seen.add(c.id);
  assert.equal([...seen].filter((id) => id.startsWith("a/")).length, 3000, "and all of it can be turned to");
  const huge = model.mapLayout(filesOf(many(20000, (i) => `m${i % 40}/p${i % 700}/f${i}.go`)), []);
  assert.equal(huge.files.length + huge.hidden.files, 20000);
  assert.equal(huge.circles.length + huge.hidden.folders, huge.counts.folders);
});

test("files outside the graph, a project without folders and one with no files", () => {
  const g = model.fromGraph({ nodes: filesOf(["a.go"]), other_files: [{ path: "docs/readme.md", bytes: 9000 }, { path: "a.go", bytes: 1 }], other_truncated: true });
  const all = model.mapLayout(g.nodes, g.folderLinks);
  assert.deepEqual(plain(all.files.map((f) => [f.id, f.other])), [["a.go", false], ["docs/readme.md", true]]);
  assert.ok(all.circles.some((c) => c.id === "docs"), "a folder without code is there");
  assert.equal(g.truncated, true);
  const flat = model.mapLayout(filesOf(["a.go", "b.go"]), []);
  assert.deepEqual(plain(flat.circles.map((c) => c.id)), ["."]);
  assert.equal(flat.files.length, 2);
  assert.equal(model.mapLayout([], []).circles.length, 0);
});

test("a place that is gone leads to its nearest living parent", () => {
  const nodes = filesOf(["a/b/x.go"]);
  assert.equal(model.placeOf(nodes, "a/b/gone/deep"), "a/b");
  assert.equal(model.placeOf(nodes, "gone/deep"), "");
  assert.equal(model.placeOf(nodes, "."), "");
});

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
