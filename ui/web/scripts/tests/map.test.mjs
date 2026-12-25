// The map and the project's state.
//
// Run: node ui/web/scripts/tests/map.test.mjs

import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import test from "node:test";
import { loadBundle, tick, handshake, ready, answerLast, plain, root, settled, attachSettingsFrame, dispatch } from "./harness.mjs";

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

test("the name in the middle leaves the lines beside it free", () => {
  const nodes = filesOf(["internal/core/core.go", "packages/workspace/interface/a.go"]);
  assert.equal(model.mapLayout(nodes, [], { at: "internal/core/core.go" }).hub.label, "core.go", "the path is in the crumbs");
  assert.equal(model.mapLayout(nodes, [], { at: "internal/core" }).hub.label, "internal/core");
  assert.ok(Array.from(model.mapLayout(nodes, [], { at: "packages/workspace/interface" }).hub.label).length <= 18);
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

test("top-level folders that do not fit are on the next pages, all of them", () => {
  const nodes = filesOf([...many(2000, (i) => `t${i}/x.go`), ...many(400, (i) => `big/s${i}/x.go`), "main.go"]);
  const seen = new Set();
  let pages = 0;
  for (let top = 0; top === 0 || top < pages; top++) {
    const layout = model.mapLayout(nodes, [], { level: 1, page: { top } });
    const tops = layout.circles.filter((c) => c.kind === "folder").map((c) => c.id);
    assertApart(layout, "page " + top);
    assert.deepEqual(plain(layout.more.map((x) => [x.side, x.n])), [["top", 2001 - tops.length]]);
    assert.equal(layout.files.length + layout.hidden.files, layout.circles.reduce((n, c) => n + c.n, 0), "each page counts what it leaves out");
    tops.forEach((id) => seen.add(id));
    pages ||= Math.ceil(1701 / 300) + 1;
  }
  assert.equal(seen.size, 2001);
  assert.deepEqual(plain(model.mapLayout(ownFiles(), []).more), [], "a project that fits has no pages");
});

test("a long name is cut between its folders", () => {
  const label = (id) => model.mapLayout(filesOf(many(9, (i) => `${id}/f${i}.go`)), [], { level: 9 }).circles.find((c) => c.id === id).label.text;
  const cut = label("ui/web/scripts/fixtures/of/tests");
  assert.match(cut, /^…\/(\w+\/)*tests$/);
  assert.equal(label("a/" + "x".repeat(40)).slice(-1), "…", "one that is a single word is cut in it");
});

test("the control in the corner lies over no file and no name, whatever the size of the panel", () => {
  const nodes = ownFiles();
  for (const [w, h] of [[575, 445], [575, 600], [380, 445], [760, 445], [450, 343], [304, 356], [1440, 700]]) {
    for (const level of [0, 1, 3]) {
      const layout = model.mapLayout(nodes, [], { level });
      const corner = { w: 218, h: 38 };
      const box = model.fitBox(layout, w, h, corner);
      const taken = model.cornerIn(box, w, h, corner);
      const under = layout.circles.filter((c) => c.named && c.label && model.nameIn(c.label, taken)).map((c) => c.label.text);
      assert.deepEqual(plain(under), [], `${w}×${h}, level ${level}`);
      assert.ok(!layout.files.some((f) => f.x < taken[2] && f.y > taken[1]), `files at ${w}×${h}`);
    }
  }
  assert.deepEqual(plain(model.fitBox(model.mapLayout(nodes, []), 575, 445, null)), [-298, -298, 596, 596]);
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

// ---- the picture and what is around it (72-map-view.js, 70-graph.js) -------------

const EVIL = "<img src=x onerror=alert(1)>";
const project = () => ({
  available: true,
  nodes: [
    ...filesOf(["internal/core/core.go", "internal/core/rpc.go", "internal/tools/read.go", "llm/client.go", EVIL + "/x.go", "main.go"]),
    { id: "internal", group: "folder" },
  ],
  links: [{ source: "internal/core/core.go", target: "internal/tools/read.go", relation: "calls", weight: 5 }],
  folder_links: [{ source: "internal/core", target: "internal/tools", weight: 2 }, { source: "internal/core", target: "llm", weight: 1 }],
  other_files: [{ path: "docs/guide.md", bytes: 4096 }],
  other_truncated: false,
  stats: { files: 6 },
});

const requests = (b, method) => b.sent.filter((m) => m.method === method).length;
const refuse = async (b, method, message) => {
  const req = b.sent.filter((m) => m.method === method).pop();
  b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message } });
  await tick();
};

/** One round of the map's questions, answered. */
async function round(b, graph) {
  await answerLast(b, "index.rebuild", {});
  await answerLast(b, "index.graph", graph);
}

/** The map open on a project, and hands to work it with. */
async function openMap(graph = project()) {
  const b = await ready(loadBundle({ dom: true }));
  b.globalFn("__orchPanel").open("map");
  await answerLast(b, "index.graph", graph);
  await round(b, graph);
  const pane = b.elementById("work").querySelector(".map-pane");
  const svg = pane.querySelector(".map-svg");
  // A square as large as the drawing: a point of it is 298 away from the corner.
  svg.getBoundingClientRect = () => ({ left: 0, top: 0, width: 596, height: 596, right: 596, bottom: 596 });
  const layout = (at = "", o = {}) => {
    const g = model.fromGraph(graph);
    return model.mapLayout(g.nodes, g.folderLinks, { at, fileLinks: g.fileLinks, ...o });
  };
  const at = (type, x, y, more = {}) =>
    svg.dispatchEvent({ type, clientX: x + 298, clientY: y + 298, pointerId: 1, button: 0, preventDefault() {}, ...more });
  const press = (x, y) => (at("pointerdown", x, y), at("pointerup", x, y));
  const node = (id) => svg.querySelectorAll(".map-node").find((n) => n.dataset.id === id);
  const key = (k, on = b.activeElement() || b.body) => on.dispatchEvent({ type: "keydown", key: k, preventDefault() {} });
  const button = (label) => pane.querySelectorAll("button").find((x) => x.textContent === label || x.getAttribute("aria-label") === label);
  return {
    b, pane, svg, layout, at, press, node, key, button,
    hint: () => pane.querySelector(".map-hint").textContent,
    stale: () => (pane.querySelector(".map-stale").hidden ? "" : pane.querySelector(".map-stale").textContent),
    note: () => (pane.querySelector(".map-note").hidden ? "" : pane.querySelector(".map-note").textContent),
    side: () => pane.querySelector(".graph-side"),
    crumbs: () => pane.querySelectorAll(".map-crumb").map((c) => c.textContent),
  };
}

test("a press on a circle goes inside, and Escape and Back go up", async () => {
  const m = await openMap();
  const circle = m.layout().circles.find((c) => c.id === "internal/core");
  m.press(circle.x, circle.y);
  assert.deepEqual(m.crumbs(), ["w", "internal", "core"]);
  assert.match(m.hint(), /internal\/core · 2 files · used by: 0 · uses: 2/);
  assert.equal(m.svg.querySelectorAll(".map-link").length, 2, "the links of the chosen place");
  m.key("Escape", m.b.body);
  assert.deepEqual(m.crumbs(), ["w", "internal"]);
  assert.equal(m.b.globalFn("__orchPanel").current(), "map", "the panel stays open on that press");
  m.button("One level up").click();
  assert.deepEqual(m.crumbs(), ["w"]);
  assert.equal(m.svg.querySelectorAll(".map-link").length, 0, "nothing is chosen, no links are drawn");
});

test("a drag moves the map and is not a press", async () => {
  const m = await openMap();
  const c = m.layout().circles.find((x) => x.id === "internal");
  m.at("pointerdown", c.x, c.y);
  m.at("pointermove", c.x + 40, c.y);
  m.at("pointerup", c.x + 40, c.y);
  assert.deepEqual(m.crumbs(), ["w"]);
  assert.equal(m.svg.getAttribute("viewBox"), "-338 -298 596 596");
  // Where the person put it is theirs, whatever is read again.
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  await round(m.b, project());
  assert.equal(m.svg.getAttribute("viewBox"), "-338 -298 596 596");
  m.button("Show the whole map").click();
  assert.equal(m.svg.getAttribute("viewBox"), "-298 -298 596 596");
});

test("the map is worked from the keyboard, and every circle can be reached", async () => {
  const m = await openMap();
  const ids = m.layout().circles.map((c) => c.id);
  assert.equal(m.svg.querySelectorAll('[tabindex="0"]').length, 1, "one stop on the way through the page");
  m.svg.querySelector('[tabindex="0"]').focus();
  const seen = new Set();
  for (let i = 0; i < ids.length; i++) {
    seen.add(m.b.activeElement().dataset.id);
    m.key("ArrowRight");
  }
  assert.deepEqual([...seen].sort(), plain(ids).sort());
  m.node("internal/core").focus();
  assert.match(m.hint(), /internal\/core/, "the name of what is in focus is said");
  assert.match(m.node("internal/core").getAttribute("aria-label"), /internal\/core, folder, 2 files/);
  m.key("Enter");
  assert.deepEqual(m.crumbs(), ["w", "internal", "core"]);
  assert.ok(m.svg.contains(m.b.activeElement()), "the focus goes inside too");
  m.key("Escape");
  m.key("Escape");
  assert.equal(m.b.activeElement().dataset.id, "internal", "and comes back to the circle one came out of");
});

test("half a message is not lost to the map's Escape", async () => {
  const m = await openMap();
  m.node("internal").click();
  const input = m.b.elementById("input");
  input.value = "half";
  input.focus();
  m.key("Escape", input);
  assert.deepEqual(m.crumbs(), ["w", "internal"]);
});

test("levels open and close the circles, and the files can be put away", async () => {
  const m = await openMap();
  assert.ok(m.node("internal/core"));
  m.button("One level of nesting less").click();
  assert.equal(m.node("internal/core"), undefined);
  assert.match(m.pane.querySelector(".map-level").textContent, /1 of 2/);
  assert.equal(m.button("One level of nesting less").disabled, true);
  assert.ok(m.svg.querySelectorAll(".map-rays path").length > 0);
  m.button("Files").click();
  assert.equal(m.svg.querySelectorAll(".map-rays path").length, 0);
});

test("a name from the project is text and never markup", async () => {
  const m = await openMap();
  assert.equal(m.pane.querySelectorAll("img").length, 0);
  m.node(EVIL).click();
  assert.equal(m.pane.querySelectorAll("img").length, 0);
  assert.ok(m.crumbs().includes(EVIL));
});

test("the map is asked for again after a turn, and the place, the level and the focus stay", async () => {
  const m = await openMap();
  m.node("internal").click();
  const core = m.node("internal/core");
  core.focus();
  const [rebuilt, read] = [requests(m.b, "index.rebuild"), requests(m.b, "index.graph")];
  m.b.post({ type: "turnComplete", ok: true });
  m.b.post({ type: "filesApplied", projectId: "p-default" });
  m.b.post({ type: "filesApplied", projectId: "p-default" });
  await tick();
  assert.equal(requests(m.b, "index.rebuild"), rebuilt + 1, "one at a time");
  await round(m.b, project());
  assert.equal(requests(m.b, "index.rebuild"), rebuilt + 2, "and once more for what was asked meanwhile");
  await round(m.b, project());
  assert.equal(requests(m.b, "index.rebuild"), rebuilt + 2);
  assert.equal(requests(m.b, "index.graph"), read + 2);
  assert.deepEqual(m.crumbs(), ["w", "internal"]);
  assert.equal(m.node("internal/core"), core, "the same node");
  assert.equal(m.b.activeElement(), core);
});

test("a closed panel, or the chat over it, leaves the map alone and Escape to the chat", async () => {
  // Beside the chat the map is still seen; on a narrow window the chat takes its place.
  for (const [hide, width] of [["toggle", 1440], ["showChat", 700]]) {
    const m = await openMap();
    m.b.resizeWindow(width);
    m.b.globalFn("__orchPanel").open("map");
    await round(m.b, project());
    m.press(...(({ x, y }) => [x, y])(m.layout().circles.find((c) => c.id !== ".")));
    const at = m.crumbs().length;
    assert.ok(at > 1, "inside a folder");
    await tick();
    m.b.globalFn("__orchPanel")[hide]();
    await tick();
    const n = requests(m.b, "index.rebuild");
    m.b.post({ type: "turnComplete", ok: true });
    m.key("Escape", m.b.body);
    await tick();
    assert.equal(requests(m.b, "index.rebuild"), n, hide);
    assert.equal(m.crumbs().length, at, hide + ": the place is kept");
  }
});

test("a folder that is gone takes the person to its nearest living parent", async () => {
  const m = await openMap();
  m.node("internal/core").click();
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  const less = project();
  less.nodes = less.nodes.filter((n) => !n.id.startsWith("internal/core"));
  await round(m.b, less);
  assert.deepEqual(m.crumbs(), ["w", "internal"]);
});

test("a map that failed to open breaks no turn, and opens the next time", async () => {
  const b = await ready(loadBundle({ dom: true }));
  const doc = b.body.ownerDocument;
  const make = doc.createElementNS;
  doc.createElementNS = () => { throw new Error("no pictures"); };
  b.globalFn("__orchPanel").open("map");
  await tick();
  b.post({ type: "turnComplete", ok: true });
  await tick();
  assert.equal(requests(b, "index.graph"), 0, "nothing to draw on, nothing asked");
  doc.createElementNS = make;
  b.globalFn("__orchPanel").open("map");
  await tick();
  assert.ok(b.elementById("work").querySelector(".map-svg"));
  assert.equal(requests(b, "index.graph"), 1);
});

test("nothing is asked for a map nobody sees", async () => {
  const m = await openMap();
  m.b.globalFn("__orchPanel").open("changes");
  await tick();
  const n = requests(m.b, "index.rebuild");
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  assert.equal(requests(m.b, "index.rebuild"), n);
  m.b.globalFn("__orchPanel").open("map");
  await tick();
  assert.equal(requests(m.b, "index.rebuild"), n + 1, "it is asked for when it is shown");
});

test("an empty project says so, and so do one not indexed, one being read and one that failed", async () => {
  const none = { available: true, nodes: [], links: [], folder_links: [], other_files: [] };
  const b = await ready(loadBundle({ dom: true }));
  b.globalFn("__orchPanel").open("map");
  const note = () => b.elementById("work").querySelector(".map-note").textContent;
  await answerLast(b, "index.graph", none);
  assert.match(note(), /first time this can take a minute/);
  await round(b, none);
  assert.match(note(), /no files in this project/);

  const cold = await openMap({ ...none, available: false });
  assert.match(cold.note(), /not been indexed yet/);

  const bad = await ready(loadBundle({ dom: true }));
  bad.globalFn("__orchPanel").open("map");
  await refuse(bad, "index.graph", "disk is full");
  await answerLast(bad, "index.rebuild", {});
  await refuse(bad, "index.graph", "disk is full");
  assert.match(bad.elementById("work").querySelector(".map-note").textContent, /disk is full.*Refresh/);
});

test("a refresh that failed keeps the map and says so", async () => {
  const m = await openMap();
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  await refuse(m.b, "index.rebuild", "busy");
  await answerLast(m.b, "index.graph", project());
  assert.ok(m.node("internal"));
  assert.match(m.stale(), /Could not refresh.*busy/);
});

test("a refresh that failed is said inside a folder too, and while something is pointed at", async () => {
  const m = await openMap();
  m.node("internal").click();
  assert.equal(m.stale(), "");
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  await refuse(m.b, "index.rebuild", "busy");
  await answerLast(m.b, "index.graph", project());
  assert.match(m.stale(), /Could not refresh.*busy/);
  const c = m.layout("internal").circles.find((c) => c.id === "internal/core");
  m.at("pointermove", c.x, c.y);
  assert.match(m.hint(), /internal\/core/);
  assert.match(m.stale(), /busy/);
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  await round(m.b, project());
  assert.equal(m.stale(), "", "and is gone with the next good one");
});

test("a refresh that takes its time says so, and one that is over at once does not", async () => {
  const m = await openMap();
  const busy = () => m.pane.querySelector(".map-busy").textContent;
  m.b.post({ type: "turnComplete", ok: true });
  await tick();
  assert.equal(busy(), "");
  await new Promise((r) => setTimeout(r, 300));
  assert.equal(busy(), "refreshing");
  await round(m.b, project());
  assert.equal(busy(), "");
});

test("accepted edits are read into the map, all of them or some; dropped ones and a failure are not", async () => {
  const m = await openMap();
  const settle = async (apply, paths, result) => {
    const n = requests(m.b, "index.rebuild");
    m.b.inbound.length = 0;
    m.b.post({ type: "pendingOps", sessionId: "s-1", restored: true, payload: { ops: ["a.go", "b.go"].map((path) => ({ op: "file.write_atomic", path })), diff: [] } });
    dispatch(m.b, { type: apply ? "applyPending" : "discardPending", sessionId: "s-1", paths });
    await tick();
    const method = apply ? "session.apply_pending" : "session.discard_pending";
    if (result) await answerLast(m.b, method, result);
    else await refuse(m.b, method, "stale");
    await tick();
    const said = m.b.inbound.filter((x) => x.type === "filesApplied").map((x) => x.projectId);
    const asked = requests(m.b, "index.rebuild") - n;
    if (asked) await round(m.b, project());
    return [said, asked, requests(m.b, "index.rebuild") - n];
  };
  const left = [{ op: "file.write_atomic", path: "b.go" }];
  assert.deepEqual(await settle(true, ["a.go"], { applied: true, remaining_ops: left }), [["p-default"], 1, 1], "a part");
  assert.deepEqual(await settle(true, undefined, { applied: true }), [["p-default"], 1, 1], "all, asked for once");
  assert.deepEqual(await settle(true, undefined, { applied: false }), [[], 0, 0], "nothing was applied");
  assert.deepEqual(await settle(true, undefined, null), [[], 0, 0], "the core refused");
  assert.deepEqual(await settle(false, undefined, { discarded: true }), [[], 0, 0], "dropped");
  m.b.post({ type: "filesApplied", projectId: "another" });
  await tick();
  assert.equal(requests(m.b, "index.rebuild"), 3, "another project's files");
});

test("the project's root is marked for its own files only", () => {
  const b = loadBundle({ dom: true });
  const host = b.globalFn("document").createElement("div");
  const view = b.globalFn("__orchMapView")(host, { tell: (t, kinds) => [t.id, ...kinds].join(), rootName: () => "root" });
  const label = () => host.querySelectorAll(".map-node").find((n) => n.dataset.id === ".")?.getAttribute("aria-label");
  const nodes = filesOf(["a/y.go", "llm/c.go", "main.go"]);
  for (const o of [{}, { at: "a" }]) {
    view.show(model.mapLayout(nodes, [{ source: "a", target: "." }], o));
    for (const [path, said] of [["llm", "."], ["gone", "."], ["main.go", ".,finding"], [".", ".,finding"]]) {
      view.mark([path], "finding");
      assert.equal(label(), said, path + " at " + (o.at || "the top"));
    }
  }
});

test("two folders that use each other are told so in words, beside the colour", async () => {
  const graph = project();
  graph.folder_links.push({ source: "internal/tools", target: "internal/core", weight: 1 });
  for (const lang of ["en", "ru"]) {
    const m = await openMap(graph);
    if (lang === "ru") {
      attachSettingsFrame(m.b);
      m.b.postFromFrame("settings-frame", { type: "setLanguage", lang });
      await settled();
    }
    m.node("internal/core").click();
    const words = lang === "ru" ? /нужны друг другу/ : /use each other/;
    const sides = m.svg.querySelectorAll(".map-side").map((n) => [n.dataset.id, words.test(n.getAttribute("aria-label"))]);
    assert.deepEqual(plain(sides), [["internal/tools", true], ["internal/tools", true], ["llm", false]]);
    assert.equal(m.svg.querySelectorAll(".map-both-word").length, 2);
    assert.match(m.svg.querySelector(".map-both-word").textContent, lang === "ru" ? /^Нужны друг другу: 1$/ : /^Use each other: 1$/);
    const c = m.layout("internal/core").circles.find((x) => x.side === "out" && x.id === "internal/tools");
    m.at("pointermove", c.x, c.y);
    assert.match(m.hint(), new RegExp("^internal/tools · " + words.source), "where a narrow line does not cut it");
    if (lang === "ru") assert.match(m.hint(), /нужно этим: 1 · использует: 1/);
  }
});

test("all relations of the level are drawn faintly at rest, and none inside a folder", async () => {
  const m = await openMap();
  const drawn = () => m.svg.querySelectorAll(".map-web path").map((p) => (p.getAttribute("d") || "").split("M").length - 1).reduce((a, b) => a + b, 0);
  assert.equal(drawn(), 2);
  const web = m.svg.querySelector(".map-web");
  assert.equal(web.getAttribute("aria-hidden"), "true");
  m.node("internal").click();
  assert.equal(drawn(), 0);
  const links = many(90000, (i) => ({ source: "d" + Math.floor(i / 300), target: "d" + (i % 300), weight: i }));
  const huge = model.mapLayout(filesOf(many(300, (i) => `d${i}/x.go`)), links);
  assert.equal(huge.web.length, 3000);
  assert.ok(huge.links.length > 3000, "a pointed circle still has all of its links");
  assert.ok(Math.min(...huge.web.map((l) => l.w)) > 80000, "the strongest");
});

test("the links of a pointed circle are thin, those beside a place as wide as they are strong", async () => {
  const m = await openMap();
  const c = m.layout().circles.find((x) => x.id === "internal/core");
  m.at("pointermove", c.x, c.y);
  assert.deepEqual(plain(m.svg.querySelectorAll(".map-bow").map((l) => l.getAttribute("stroke-width"))), ["1", "1"]);
  m.node("internal/core").click();
  assert.ok(m.svg.querySelectorAll(".map-link").every((l) => Number(l.getAttribute("stroke-width")) > 1));
});

test("Escape closes the popover that is open over the map, and not the folder", async () => {
  const m = await openMap();
  m.node("internal").click();
  const over = m.b.elementById("work").ownerDocument.createElement("div");
  over.setAttribute("popover", "auto");
  m.b.body.append(over);
  over.popoverOpen = true;
  m.key("Escape", m.b.body);
  assert.equal(m.crumbs().length, 2);
  over.popoverOpen = false;
  m.key("Escape", m.b.body);
  assert.equal(m.crumbs().length, 1);
});

test("a folder with nothing of the index in it is not counted as indexed", async () => {
  const m = await openMap();
  const row = m.side().querySelectorAll(".graph-ro").find((n) => /folders/.test(n.textContent));
  // internal, internal/core, internal/tools, llm, and the one with a tag for a name (two levels).
  assert.equal(row.querySelector(".graph-ro-v").textContent, String(new Set([...m.layout().circles].filter((c) => c.kind === "folder" && c.id !== "docs").map((c) => c.id)).size));
  assert.ok(m.node("docs"), "the map has it");
});

test("a core that does not tell folder links still gives a map", async () => {
  const old = project();
  delete old.folder_links;
  delete old.other_files;
  const m = await openMap(old);
  m.node("internal/core").click();
  assert.equal(m.svg.querySelectorAll(".map-link").length, 0);
  assert.equal(m.svg.querySelectorAll(".map-head").length, 0, "and it is not said that nobody uses it");
});

test("a file opens with what is in it, and a symbol without its text says why", async () => {
  const m = await openMap();
  m.node("internal/core").click();
  m.node("internal/core/core.go").click();
  await tick();
  const symbol = (name, more) => ({ name, fqn: "core." + name, kind: "func", line_start: 1, line_end: 60, ...more });
  await answerLast(m.b, "index.outline", {
    available: true, path: "internal/core/core.go",
    symbols: [symbol("New", { preview: "func New() {\n}", truncated: true }), symbol("Old", { stale: true }), symbol("Big", { truncated: true })],
  });
  assert.equal(m.svg.querySelectorAll(".map-symbol").length, 3);
  m.node("internal/core/core.go#0").click();
  assert.match(m.side().textContent, /func New\(\)/);
  assert.match(m.side().textContent, /The first 2 of 60 lines/);
  m.node("internal/core/core.go#1").click();
  assert.match(m.side().textContent, /has changed since it was read/);
  m.node("internal/core/core.go#2").click();
  assert.doesNotMatch(m.side().textContent, /The first/, "no text, so no part of it");
});

test("a finding is marked on the map, with the way round a circle", async () => {
  const graph = { ...project(), nodes: filesOf(["src/a.ts", "lib/b.ts"]), other_files: [] };
  const m = await openMap(graph);
  m.button("Project state").click();
  await tick();
  const report = checkReport();
  report.report.findings[0].circle = ["src/a.ts", "lib/b.ts", "src/a.ts"];
  report.report.findings[0].units = ["src/a.ts", "lib/b.ts"];
  await answerLast(m.b, "project.check", report);
  m.side().querySelector(".graph-finding").click();
  assert.ok(m.node("src").classList.contains("map-is-finding"));
  assert.match(m.node("src").getAttribute("aria-label"), /a problem is here/, "a word beside the colour");
  assert.equal(m.svg.querySelectorAll(".map-way").length, 2);
  assert.equal(m.svg.querySelectorAll(".map-mark").length, 2, "and the files themselves");
  m.side().querySelector(".graph-finding").click();
  assert.equal(m.svg.querySelectorAll(".map-is-finding").length, 0);
});

test("marks fold with their folders, and walk() goes where a press would", () => {
  const b = loadBundle({ dom: true });
  const host = b.globalFn("document").createElement("div");
  const view = b.globalFn("__orchMapView")(host, { tell: (t, kinds) => [t.id, ...kinds].join(), rootName: () => "root" });
  const nodes = filesOf(["a/b/x.go", "c/y.go", "z.go"]);
  const label = (id) => host.querySelectorAll(".map-node").find((n) => n.dataset.id === id)?.getAttribute("aria-label");
  view.show(model.mapLayout(nodes, [], { level: 1 }));
  view.mark(["a/b/x.go", "z.go"], "read");
  view.mark(["a/b/x.go"], "edit");
  assert.deepEqual([label("a"), label("c"), label(".")], ["a,read,edit", "c", ".,read"]);
  view.show(model.mapLayout(nodes, [], { level: 2 }));
  assert.deepEqual([label("a"), label("a/b")], ["a", "a/b,read,edit"], "the closest circle speaks for it");
  view.show(model.mapLayout(nodes, [], { at: "a/b" }));
  assert.equal(label("a/b/x.go"), "a/b/x.go,read,edit");
  view.mark([], "edit");
  assert.equal(label("a/b/x.go"), "a/b/x.go,read");
  const went = [];
  view.on("open", (id) => went.push(id));
  view.walk("c");
  assert.deepEqual(went, ["c"]);
});

test("the rest of a long list is a button", async () => {
  const graph = project();
  graph.nodes.push(...filesOf(many(20, (i) => `users/u${i}/x.go`)));
  graph.folder_links = many(20, (i) => ({ source: "users/u" + i, target: "llm", weight: 1 }));
  const m = await openMap(graph);
  m.node("llm").click();
  const more = m.layout("llm").more[0];
  assert.equal(m.svg.querySelector(".map-more").textContent, "6 more");
  assert.ok(m.node("users/u0"));
  m.press(more.x - 10, more.y - 4);
  assert.equal(m.node("users/u0"), undefined);
  assert.equal(m.svg.querySelectorAll(".map-side").length, 6);
});

test("in Russian the map has no English words and shows no path of this computer", async () => {
  const m = await openMap();
  // Switched while the map is open: it says itself anew.
  attachSettingsFrame(m.b);
  m.b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru" });
  await settled();
  const said = () => m.pane.querySelectorAll("*")
    .flatMap((n) => [n.childNodes.length === 1 && !n.children.length ? n.textContent : "", n.getAttribute("title"), n.getAttribute("aria-label")])
    .filter(Boolean).join("\n");
  const names = /internal|core|tools|read|llm|client|docs|guide|main|rpc|\.go|\.md|\bgo\b|\bmd\b|<img[^\n]*|\/x|calls|\bw\b/g;
  assert.doesNotMatch(said().replace(names, ""), /[a-z]{2,}/i);
  m.node("internal/core").click();
  assert.doesNotMatch(said().replace(names, ""), /[a-z]{2,}/i);
  assert.doesNotMatch(said(), /\/w\b/);
});
