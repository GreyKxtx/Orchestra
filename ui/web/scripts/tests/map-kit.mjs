// A small project on the map, for the tests of the map and of what is under it.

import { loadBundle, tick, ready, answerLast } from "./harness.mjs";

export const model = loadBundle().globalFn("__orchMapModel");
export const filesOf = (paths) => paths.map((id) => ({ id, group: "file", name: id, lines: 40 }));

export const EVIL = "<img src=x onerror=alert(1)>";
export const project = () => ({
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

export const requests = (b, method) => b.sent.filter((m) => m.method === method).length;
export const refuse = async (b, method, message) => {
  const req = b.sent.filter((m) => m.method === method).pop();
  b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message } });
  await tick();
};

/** One round of the map's questions, answered. */
export async function round(b, graph) {
  await answerLast(b, "index.rebuild", {});
  await answerLast(b, "index.graph", graph);
}

/** The map open on a project, and hands to work it with. */
export async function openMap(graph = project()) {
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
    panel: () => pane.querySelectorAll(".mu-panel").find((p) => !p.hidden),
    tab: (name) => pane.querySelectorAll(".mu-tab").find((t) => t.textContent.startsWith(name)),
    box: pane.querySelector(".map-find-box"),
    crumbs: () => pane.querySelectorAll(".map-crumb").map((c) => c.textContent),
  };
}
