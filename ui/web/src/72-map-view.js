  // ---- the project map: the drawing ----------------------------------------------
  //
  // One SVG that shows a layout of 71-map-model.js and says what was pressed. It
  // holds what is on the screen and nothing else: no project, no core, no words
  // of its own but the names it is given.
  //
  //   view.show(layout)            draw it. Circles that stay are the same nodes and
  //                                move to their new place; the focus stays too.
  //   view.walk(path)              go there: the same as a press on that place.
  //   view.mark(paths, kind, opts) what is to be seen on the map, a kind at a time;
  //                                [] takes the kind away. A folder that is folded
  //                                away is marked on the one that stands for it.
  //                                opts.way joins the paths in their order.
  //   view.on("open", fn)          fn(id, circle): a place was pressed, or Enter.
  //   view.on("more", fn)          fn(side): "in", "out", "inside" or "top", the next part.
  //   view.on("hover", fn)         fn(thing | null): pointed at, or in focus.
  //
  // A press is resolved by geometry and not by the node under the pointer: names
  // lie over circles, small circles beside large ones, and the thousands of files
  // are no nodes at all (a path for each folder). Colours are the stylesheet's
  // (map.css): a change of the theme needs no redrawing.

  /** What a mark says, the strongest last: one place shows one. */
  const MAP_MARKS = ["seen", "read", "near", "run", "edit", "found", "finding"];

  /**
   * @param {any} host
   * @param {{tell: (thing: any, kinds: string[]) => string, rootName: () => string, corner?: () => any}} o
   *   tell: a thing in words, for who does not see the picture; corner: what
   *   lies over the drawing's lower left, which is kept free of names
   */
  function createMapView(host, o) {
    const NS = "http://www.w3.org/2000/svg";
    const { HALF } = MapModel;
    /** The relations at rest are so many paths: where they cross they add up. */
    const WEBS = 8;
    const f = (x) => (Math.round(x * 100) / 100).toString();

    /** @param {string} tag @param {string} cls @param {any} [parent] */
    function make(tag, cls, parent) {
      const node = document.createElementNS(NS, tag);
      if (cls) node.setAttribute("class", cls);
      if (parent) parent.appendChild(node);
      return node;
    }
    const setAll = (node, attrs) => {
      for (const k of Object.keys(attrs)) node.setAttribute(k, attrs[k]);
    };

    const svg = make("svg", "map-svg", host);
    setAll(svg, { role: "group", tabindex: "-1" });
    const rings = make("g", "map-rings", svg);
    const spokes = make("path", "map-spokes", svg);
    const web = make("g", "map-web", svg);
    for (let i = 0; i < WEBS; i++) make("path", "", web);
    const rays = make("g", "map-rays", svg);
    const lines = make("g", "map-lines", svg);
    const hub = make("g", "map-hub", svg);
    const nodes = make("g", "map-nodes", svg);
    const dots = make("g", "map-dots", svg);
    const words = make("g", "map-words", svg);
    const tip = make("text", "map-tip", svg);
    for (const quiet of [rings, spokes, web, rays, lines, dots, tip]) quiet.setAttribute("aria-hidden", "true");

    const refit = document.createElement("button");
    refit.type = "button";
    refit.className = "map-icon map-refit";
    refit.innerHTML = orchIconMarkup("expand", { size: 14 });
    refit.hidden = true;
    refit.addEventListener("click", () => {
      svg.focus({ preventScroll: true });
      fit(true);
    });
    host.appendChild(refit);

    /** @type {any} */ let layout = null;
    /** What the keyboard goes through, in order. @type {{key: string, thing: any, node: any}[]} */
    let stops = [];
    let stop = "";
    /** @type {any} */ let hot = null;
    /** @type {Map<string, {paths: string[], way: boolean}>} */
    const marks = new Map();
    /** @type {Record<string, ((...args: any[]) => void)[]>} */
    const listeners = {};
    const emit = (name, ...args) => (listeners[name] || []).forEach((fn) => fn(...args));

    const keyOf = (c) => c.key || c.id;
    const moreKey = (m) => "\0more:" + m.side;

    // ---- the view: how much of the drawing is on the screen -------------------------

    /** All of it, with the corner free. */
    let whole = [-HALF, -HALF, HALF * 2, HALF * 2];
    let box = whole.slice();
    let gliding = 0;
    /** The drawing's room in window pixels. @type {{w: number, h: number, corner: {w: number, h: number} | null}} */
    let room = { w: 0, h: 0, corner: null };
    const atWhole = () => box.every((x, i) => Math.abs(x - whole[i]) < 2);

    /** @param {number[]} next @param {boolean} [homing] on its way to the whole picture */
    function setBox(next, homing = false) {
      box = next;
      svg.setAttribute("viewBox", box.map(f).join(" "));
      refit.hidden = homing || atWhole();
      svg.classList.toggle("map-close", box[2] < 330);
    }

    const still = () => typeof matchMedia !== "function" || matchMedia("(prefers-reduced-motion: reduce)").matches;

    /** Back to the whole picture. @param {boolean} smooth */
    function fit(smooth) {
      cancelAnimationFrame(gliding);
      const from = box.slice();
      if (!smooth || still() || atWhole()) return setBox(whole.slice());
      let began = 0;
      const go = (now) => {
        began ||= now;
        const t = Math.min(1, (now - began) / 250); // as long as the circles take (map.css)
        const k = 1 - Math.pow(1 - t, 3);
        setBox(from.map((x, i) => x + (whole[i] - x) * k), true);
        if (t < 1) gliding = requestAnimationFrame(go);
      };
      gliding = requestAnimationFrame(go);
    }

    /**
     * Measure the room; a picture that was seen whole stays whole. `going`: to
     * another place, and fit() takes the view there with the circles, in one move.
     */
    function settle(going = false) {
      const r = svg.getBoundingClientRect();
      const c = o.corner?.();
      const k = c && !c.hidden ? c.getBoundingClientRect() : null;
      room = { w: r.width, h: r.height, corner: k && k.width ? { w: k.right - r.left, h: r.bottom - k.top } : null };
      const stood = atWhole();
      whole = MapModel.fitBox(layout, room.w, room.h, room.corner);
      if (stood && !going) setBox(whole.slice());
      else refit.hidden = going || atWhole();
    }
    if (typeof ResizeObserver === "function") new ResizeObserver(() => layout && settle()).observe(svg);

    /**
     * A pointer in the drawing's own units. Both the pointer and the rectangle are
     * in window pixels, so the page's zoom falls out by itself.
     * @returns {{x: number, y: number, scale: number} | null} null while it is not laid out
     */
    function pointOf(ev) {
      const r = svg.getBoundingClientRect();
      if (!r.width || !r.height) return null;
      const scale = Math.min(r.width / box[2], r.height / box[3]);
      return {
        x: box[0] + (ev.clientX - r.left - (r.width - box[2] * scale) / 2) / scale,
        y: box[1] + (ev.clientY - r.top - (r.height - box[3] * scale) / 2) / scale,
        scale,
      };
    }

    // ---- drawing --------------------------------------------------------------------------

    const dotPath = (list) =>
      list.map((d) => `M${f(d.x - d.r)} ${f(d.y)}a${f(d.r)} ${f(d.r)} 0 1 0 ${f(d.r * 2)} 0a${f(d.r)} ${f(d.r)} 0 1 0 ${f(-d.r * 2)} 0`).join("");

    /** A relation bows towards the middle, so many of them read as one stream. */
    const bow = (a, b) => `M${f(a.x)} ${f(a.y)}Q${f((a.x + b.x) * 0.12)} ${f((a.y + b.y) * 0.12)} ${f(b.x)} ${f(b.y)}`;

    function write(text, label) {
      setAll(text, { x: f(label.x), y: f(label.y), "text-anchor": label.anchor });
      if (label.turn) {
        // Turned about its own beginning, and centred on the ray.
        setAll(text, { transform: `rotate(${f(label.turn)} ${f(label.x)} ${f(label.y)})`, dy: "4" });
      } else {
        text.removeAttribute("transform");
        text.removeAttribute("dy");
      }
      text.classList.toggle("map-along", Boolean(label.along));
      text.textContent = label.text; // a name off the disk: text, never markup
    }

    /** The circle that stands for a path in the whole picture; the root's only for its own files. */
    function standing(path) {
      let at = path;
      while (at && !circleOf.has(at)) at = MapModel.parentOf(at);
      return circleOf.get(at || (layout.rootFiles.has(path) ? "." : "")) || null;
    }

    /** What is marked in a thing: in the whole picture one circle speaks for a path. */
    function holds(thing, path) {
      if (thing.id === path) return true;
      if (!layout.at) return standing(path) === thing;
      return thing.kind === "folder" ? MapModel.within(path, thing.id) : thing.kind === "root" && layout.rootFiles.has(path);
    }
    const kindsOf = (thing) => MAP_MARKS.filter((kind) => marks.get(kind)?.paths.some((p) => holds(thing, p)));

    /** @type {Map<string, any>} */
    let circleOf = new Map();
    /** The circles the last drawing brought in: they fade in. @type {Set<string>} */
    const fresh = new Set();

    const nodeClass = (thing) => {
      const kinds = kindsOf(thing);
      return (
        "map-node map-" + thing.kind +
        (thing.side ? " map-side" : "") + (thing.inside ? " map-inside" : "") +
        (thing.other ? " map-other" : "") + (thing.test ? " map-test" : "") +
        (thing.kind === "symbol" && !/^(func|method|test)$/.test(thing.type) ? " map-hollow" : "") +
        (kinds.length ? " map-is-" + kinds[kinds.length - 1] : "") +
        (hot === thing ? " map-hot" : "") + (fresh.has(keyOf(thing)) ? " map-new" : "")
      );
    };

    function newNode(thing) {
      const node = make("g", "");
      setAll(node, { role: "button", tabindex: "-1" });
      if (thing.kind) {
        make("circle", "map-dot", node);
        fresh.add(keyOf(thing));
      } else {
        make("rect", "", node);
        make("text", "", node);
      }
      return node;
    }

    function drawNode(node, c) {
      node.setAttribute("data-id", c.id);
      // By the style and not the attribute: only that one is animated.
      node.style.setProperty("transform", `translate(${f(c.x)}px, ${f(c.y)}px)`);
      node.firstChild.setAttribute("r", f(c.r));
      let name = node.querySelector("text");
      if (c.named && c.label) {
        name ||= make("text", "map-name", node);
        write(name, { ...c.label, x: c.label.x - c.x, y: c.label.y - c.y });
      } else name?.remove();
    }

    /** The class says what it is, the label says it in words. */
    function dressNode(node, c) {
      node.setAttribute("class", nodeClass(c));
      node.setAttribute("aria-label", o.tell(c, kindsOf(c)));
    }

    const MORE_WIDTH = 84;
    const moreLeft = (m) => (m.anchor === "end" ? m.x - MORE_WIDTH + 8 : m.anchor === "middle" ? m.x - MORE_WIDTH / 2 : m.x - 8);

    function drawMore(node, m) {
      node.setAttribute("class", "map-more");
      setAll(node.firstChild, { x: f(moreLeft(m)), y: f(m.y - 14), width: MORE_WIDTH, height: 22, rx: 4 });
      setAll(node.lastChild, { x: f(m.x), y: f(m.y), "text-anchor": m.anchor });
      node.lastChild.textContent = i18n("map.more", { n: m.n });
      node.setAttribute("aria-label", i18n("map.more_" + m.side, { n: m.n }));
    }

    function drawRays() {
      const groups = new Map();
      for (const d of layout.files) {
        const key = (d.other ? "map-other" : d.test ? "map-test" : "map-code") + "\0" + d.dir;
        if (!groups.has(key)) groups.set(key, []);
        groups.get(key).push(d);
      }
      UI.list(rays, [...groups], (g) => g[0], () => make("path", ""), (node, [key, list]) => {
        node.setAttribute("class", key.slice(0, key.indexOf("\0")));
        node.setAttribute("d", dotPath(list));
      });
    }

    function drawMarks() {
      const shown = [];
      const files = new Map(layout.files.map((d) => [d.id, d]));
      for (const kind of MAP_MARKS) {
        for (const p of new Set(marks.get(kind)?.paths || [])) {
          if (files.has(p)) shown.push({ kind, d: files.get(p) });
        }
      }
      UI.list(dots, shown, (m) => m.kind + "\0" + m.d.id, () => make("circle", ""), (node, { kind, d }) => {
        setAll(node, { class: "map-mark map-is-" + kind, cx: f(d.x), cy: f(d.y), r: f(Math.max(2.6, d.r * 1.6)) });
      });
      for (const s of stops) if (s.thing.kind) dressNode(s.node, s.thing);
    }

    /** All relations of the level, faint: how the project hangs together. */
    function drawWeb() {
      const parts = Array.from({ length: WEBS }, () => []);
      layout.web.forEach((l, i) => parts[i % WEBS].push(bow(circleOf.get(l.a), circleOf.get(l.b))));
      parts.forEach((d, i) => web.childNodes[i].setAttribute("d", d.join("")));
    }

    /** The links of the place that is chosen, or of the one pointed at. */
    function drawLines() {
      const out = [];
      if (layout.at) {
        for (const l of layout.links) {
          const s = l.side === "in" ? -1 : 1;
          const [edge, far] = [s * (layout.hub.r + 2), s * 122];
          const [mid, turn] = [s * (layout.hub.r + 36), s * 68];
          out.push({
            key: l.side + "\0" + (l.side === "in" ? l.a : l.b), cls: "map-link" + (l.both ? " map-both" : ""), w: l.w,
            d: l.side === "in"
              ? `M${far} ${f(l.y)}C${turn} ${f(l.y)} ${mid} 0 ${edge} 0`
              : `M${edge} 0C${mid} 0 ${turn} ${f(l.y)} ${far} ${f(l.y)}`,
          });
        }
      } else if (hot?.kind) {
        for (const l of layout.links) {
          if (l.a !== hot.id && l.b !== hot.id) continue;
          out.push({ key: l.a + "\0" + l.b, cls: "map-link map-bow", w: 0, d: bow(circleOf.get(l.a), circleOf.get(l.b)) });
        }
      }
      for (const [kind, m] of marks) {
        if (!m.way || layout.at) continue;
        const way = m.paths.map(standing).filter(Boolean);
        for (let i = 1; i < way.length; i++) {
          if (way[i] !== way[i - 1]) out.push({ key: kind + "\0" + i, cls: "map-link map-way map-is-" + kind, w: 0, d: bow(way[i - 1], way[i]) });
        }
      }
      UI.list(lines, out, (l) => l.key, () => make("path", ""), (node, l) => {
        // Beside a place a link is as wide as it is strong; over the whole map there
        // are too many of them for that.
        setAll(node, { class: l.cls, d: l.d, "stroke-width": l.w ? f(Math.min(3.4, 0.8 + Math.sqrt(l.w) * 0.4)) : "1" });
      });
    }

    function drawHub() {
      const h = layout.hub;
      if (!h) return hub.replaceChildren();
      if (hub.getAttribute("data-id") !== h.id || !hub.firstChild) {
        hub.replaceChildren();
        hub.setAttribute("data-id", h.id);
        make("circle", h.file ? "map-file" : "", hub).setAttribute("r", String(h.r));
        setAll(make("text", "map-hub-name", hub), { y: String(-h.r - 14), "text-anchor": "middle" });
      }
      hub.lastChild.textContent = h.id === "." ? o.rootName() : h.label;
    }

    /** @param {any} next a layout of 71-map-model.js */
    function show(next) {
      const before = layout;
      const held = svg.contains(document.activeElement);
      const moved = !before || before.at !== next.at;
      layout = next;
      hot = null;
      circleOf = new Map(next.circles.map((c) => [keyOf(c), c]));
      svg.setAttribute("aria-label", next.at ? i18n("map.at", { name: next.at === "." ? o.rootName() : next.at }) : i18n("map.title"));
      svg.classList.toggle("map-place", Boolean(next.at));
      settle(moved && Boolean(before));
      if (moved) fit(Boolean(before));

      UI.list(rings, next.rings.map((r, i) => ({ r, i })), (x) => x.i, () => make("circle", ""), (node, x) => node.setAttribute("r", f(x.r)));
      spokes.setAttribute("d", next.spokes.map((s) => `M${f(s.x1)} ${f(s.y1)}L${f(s.x2)} ${f(s.y2)}`).join(""));
      if (!before || before.files !== next.files) drawRays();
      drawWeb();
      drawHub();
      const things = [
        ...next.circles.map((c) => ({ key: keyOf(c), thing: c })),
        ...next.more.map((m) => ({ key: moreKey(m), thing: m })),
      ];
      fresh.clear();
      stops = [];
      UI.list(nodes, things, (t) => t.key, (t) => newNode(t.thing), (node, { key, thing }) => {
        if (thing.kind) drawNode(node, thing);
        else drawMore(node, thing);
        stops.push({ key, thing, node });
      });
      drawHeads();
      drawMarks();
      drawLines();
      drawTip();
      emit("hover", null);
      keepFocus(before, held);
    }

    /**
     * Over the two columns: how many use the place, and how many it uses. Those
     * that do both have a colour, and the line above says what it means.
     */
    function drawHeads() {
      const said = layout.heads.flatMap((h) => {
        const count = { key: h.side, h, y: h.y, cls: "map-head", text: i18n("map." + h.side + (h.n ? "" : "_none"), { n: h.n }) };
        return h.both ? [{ key: h.side + " both", h, y: h.y - 15, cls: "map-head map-both-word", text: i18n("map.both_n", { n: h.both }) }, count] : [count];
      });
      UI.list(words, said, (t) => t.key, () => make("text", ""), (node, t) => {
        setAll(node, { class: t.cls, x: f(t.h.x), y: f(t.y), "text-anchor": t.h.anchor });
        node.textContent = t.text;
      });
    }

    /** The name of what is pointed at, wherever its own name would be. */
    function drawTip() {
      svg.classList.toggle("map-has-hot", Boolean(hot));
      if (!hot) {
        tip.textContent = "";
        return;
      }
      let label = hot.id === "." ? { ...MapModel.labelOf(layout, { ...hot, name: o.rootName() }), text: o.rootName() } : MapModel.labelOf(layout, hot);
      if (room.corner && room.w && room.h && MapModel.nameIn(label, MapModel.cornerIn(box, room.w, room.h, room.corner))) {
        // On its ray it would lie under what is in the corner: then beside its dot.
        label = { ...label, x: hot.x + hot.r + 6, y: hot.y + 4, turn: 0, anchor: "start" };
      }
      write(tip, label);
    }

    /** @param {any} thing a circle or a file, null for nothing */
    function setHot(thing) {
      if (thing === hot) return;
      const last = hot;
      hot = thing;
      for (const s of stops) if (s.thing === last || (thing && s.thing === thing)) s.node.setAttribute("class", nodeClass(s.thing));
      drawTip();
      if (!layout.at) drawLines();
      emit("hover", thing);
    }

    // ---- the keyboard: one stop on the way through the page, arrows inside -----------------

    function setStop(key) {
      stop = stops.some((s) => s.key === key) ? key : stops[0]?.key || "";
      for (const s of stops) s.node.setAttribute("tabindex", s.key === stop ? "0" : "-1");
    }
    const focusStop = (key) => {
      setStop(key);
      (stops.find((s) => s.key === stop)?.node || svg).focus({ preventScroll: true });
    };

    /**
     * After a drawing the focus stays on its circle. One level up it goes to the
     * circle the person has come out of; where its own is gone, to the first one.
     */
    function keepFocus(before, held) {
      setStop(stop);
      if (!held) return;
      const kept = stops.find((s) => s.node === document.activeElement);
      const up = Boolean(before?.at) && before.at !== layout.at && MapModel.within(before.at, layout.at);
      if (!kept || up) focusStop(cameFrom(before?.at || ""));
      else if (kept.thing.kind && seenFocus(kept.node)) setHot(kept.thing);
    }

    const cameFrom = (place) => {
      let best = "";
      for (const s of stops) if (s.thing.kind && MapModel.within(place, s.thing.id) && s.thing.id.length > best.length) best = s.key;
      return best;
    };

    const seenFocus = (node) => {
      try {
        return node.matches(":focus-visible");
      } catch (e) {
        return true; // no such selector here
      }
    };

    nodes.addEventListener("focusin", (ev) => {
      const s = stops.find((x) => x.node.contains(ev.target));
      if (!s) return;
      setStop(s.key);
      if (seenFocus(s.node)) setHot(s.thing.kind ? s.thing : null);
    });
    nodes.addEventListener("focusout", () => setHot(null));

    svg.addEventListener("keydown", (ev) => {
      if (ev.ctrlKey || ev.altKey || ev.metaKey) return;
      const i = stops.findIndex((s) => s.node === document.activeElement);
      const to = {
        ArrowRight: i + 1, ArrowDown: i + 1, ArrowLeft: i < 0 ? stops.length - 1 : i - 1, ArrowUp: i < 0 ? stops.length - 1 : i - 1,
        Home: 0, End: stops.length - 1,
      }[ev.key];
      if (to !== undefined && stops.length) {
        ev.preventDefault();
        focusStop(stops[(to + stops.length) % stops.length].key);
      } else if ((ev.key === "Enter" || ev.key === " ") && i >= 0) {
        ev.preventDefault();
        press(stops[i].thing);
      }
    });

    // ---- the pointer ------------------------------------------------------------------------

    function press(thing) {
      if (thing.anchor) emit("more", thing.side);
      else emit("open", thing.id, thing);
    }

    /** What is at a point: a button for the rest of a list, or a thing of the map. */
    function thingAt(p) {
      const m = layout.more.find((m) => p.x >= moreLeft(m) && p.x <= moreLeft(m) + MORE_WIDTH && p.y >= m.y - 14 && p.y <= m.y + 8);
      if (m) return m;
      const named = layout.circles.find((c) => c.side && c.label && Math.abs(p.y - c.y) <= 9 && (p.x - c.x) * (c.side === "in" ? -1 : 1) >= 0 && Math.abs(p.x) <= 290);
      return named || MapModel.hit(layout, p.x, p.y);
    }

    /** @type {{id: any, x: number, y: number, box: number[], scale: number, thing: any, moved: boolean} | null} */
    let down = null;

    svg.addEventListener("pointerdown", (ev) => {
      const p = layout && !ev.button && !down ? pointOf(ev) : null;
      if (!p) return;
      cancelAnimationFrame(gliding);
      down = { id: ev.pointerId, x: ev.clientX, y: ev.clientY, box: box.slice(), scale: p.scale, thing: thingAt(p), moved: false };
    });
    svg.addEventListener("pointermove", (ev) => {
      if (!layout || (down && ev.pointerId !== down.id)) return;
      if (!down) {
        const p = pointOf(ev);
        const thing = p && thingAt(p);
        svg.classList.toggle("map-can", Boolean(thing));
        return setHot(thing && !thing.anchor ? thing : null);
      }
      const dx = ev.clientX - down.x;
      const dy = ev.clientY - down.y;
      if (!down.moved) {
        if (Math.hypot(dx, dy) < 5) return;
        down.moved = true;
        svg.classList.add("map-drag");
        setHot(null);
        try {
          svg.setPointerCapture?.(ev.pointerId);
        } catch (e) {
          // A pointer that is gone already.
        }
      }
      setBox([down.box[0] - dx / down.scale, down.box[1] - dy / down.scale, down.box[2], down.box[3]]);
    });
    const release = (ev) => {
      if (!down || ev.pointerId !== down.id) return;
      const { moved, thing } = down;
      down = null;
      svg.classList.remove("map-drag");
      if (!moved && thing && ev.type === "pointerup") press(thing);
    };
    for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) svg.addEventListener(type, release);
    svg.addEventListener("pointerleave", () => {
      if (down && !down.moved) down = null;
      if (!down) setHot(null);
    });
    // A press that no pointer made: a screen reader's, which has no place either.
    nodes.addEventListener("click", (ev) => {
      const s = ev.detail ? null : stops.find((x) => x.node.contains(ev.target));
      if (s) press(s.thing);
    });

    svg.addEventListener(
      "wheel",
      (ev) => {
        const p = layout && pointOf(ev);
        if (!p) return;
        ev.preventDefault();
        cancelAnimationFrame(gliding);
        const by = Math.max(-60, Math.min(60, ev.deltaMode ? ev.deltaY * 16 : ev.deltaY));
        const width = Math.max(60, Math.min(700, box[2] * Math.exp(by * 0.004)));
        const k = width / box[2];
        // About the pointer: what is under it stays there.
        setBox([p.x - (p.x - box[0]) * k, p.y - (p.y - box[1]) * k, width, box[3] * k]);
      },
      { passive: false }
    );
    svg.addEventListener("dblclick", (ev) => {
      const p = layout && pointOf(ev);
      if (p && !thingAt(p)) fit(true);
    });

    setBox(whole.slice());
    return {
      show,
      /** @param {string} path */
      walk: (path) => emit("open", path, null),
      /** @param {string[]} paths @param {string} kind one of MAP_MARKS @param {{way?: boolean}} [opts] */
      mark(paths, kind, opts = {}) {
        if (paths.length) marks.set(kind, { paths: paths.slice(), way: Boolean(opts.way) });
        else marks.delete(kind);
        if (!layout) return;
        drawMarks();
        drawLines();
      },
      /** @param {string} name @param {(...args: any[]) => void} fn */
      on(name, fn) {
        (listeners[name] ||= []).push(fn);
      },
      /** Put the focus on the way out of `place`. @param {string} place */
      focusFrom: (place) => focusStop(cameFrom(place)),
      /** Say everything again, in another language. */
      relabel() {
        refit.title = i18n("map.fit");
        refit.setAttribute("aria-label", refit.title);
        if (layout) show(layout);
      },
    };
  }

  // For the tests, as in 04-ui-kit.js.
  globalThis.__orchMapView = createMapView;
