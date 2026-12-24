  // ---- what every part of the client opens, lists and says with --------------
  //
  // The page of the Browser view is an OS window over this one: nothing drawn
  // here can appear on top of it. It steps aside for what browserPopupRects()
  // names, so whatever floats — a menu, a dialog, a toast — is shown through
  // this kit, which keeps that list, and not by hand.
  const UI = (() => {
    const GAP = 6;
    const EDGE = 8;

    /** @param {string} tag @param {string} [className] @param {string} [text] */
    function el(tag, className, text) {
      const node = document.createElement(tag);
      if (className) node.className = className;
      if (text) node.textContent = text;
      return node;
    }

    /** What the page opens over everything and takes the window for itself. */
    const MODAL = ".rail-modal:not([hidden]), #diff-viewer:not(.hidden), #image-preview:not(.hidden), dialog[open]";

    // ---- what floats, and the browser view under it ---------------------------

    /**
     * Name a floating element to the browser view. `close`, when given, is what
     * a menu of the browser's own toolbar calls when it opens.
     * @param {any} node @param {() => void} [close]
     */
    function float(node, close) {
      const entry = { menu: node, close };
      browserPopups.push(entry);
      const tell = () => {
        // Its picture is taken before the page goes, or it would leave a hole.
        if (browserPopupsOver(browserStage)) void browserCover().then(placeBrowser);
        else placeBrowser();
      };
      tell();
      // A list that fills up may reach the page only then. Telling moves the
      // page and never the node, so it cannot call itself back.
      const grown = typeof ResizeObserver === "function" ? new ResizeObserver(tell) : null;
      grown?.observe(node);
      return () => {
        grown?.disconnect();
        browserPopups.splice(browserPopups.indexOf(entry), 1);
        placeBrowser();
      };
    }

    // ---- popups ----------------------------------------------------------------

    /**
     * The open popups, the top one last. More than one only where a popup was
     * opened from inside another.
     * @type {{anchor: any, el: any, align: string, close: (how?: string) => void}[]}
     */
    const open = [];

    /** Close the popups from `from` up, the top one first. */
    function closeFrom(from, how) {
      while (open.length > from) open[open.length - 1].close(how);
    }

    // A list that is drawn again may drop the row a menu was opened from, and
    // the menu would act on what is gone. This runs after the change is
    // complete, so a row that was only moved is back on the page by then.
    const watch =
      typeof MutationObserver === "function"
        ? new MutationObserver(() => {
            const gone = open.findIndex((p) => !p.anchor.isConnected);
            if (gone >= 0) closeFrom(gone);
          })
        : null;

    /** Off the page, or on it and not drawn. */
    const unseen = (node) => !node.isConnected || node.checkVisibility?.() === false;

    /** The innermost popup `node` is in, or -1. With `orAnchor`, one whose
     * anchor it is in counts too. */
    function popupOf(node, orAnchor = false) {
      for (let i = open.length - 1; i >= 0; i--) {
        if (open[i].el.contains(node) || (orAnchor && open[i].anchor.contains(node))) return i;
      }
      return -1;
    }

    /**
     * Under the anchor, or over it where there is no room under it. Rectangles
     * are in window pixels and the page may be zoomed (rootZoom), so what is
     * written back is divided by the zoom. A popup whose anchor is gone or
     * hidden has no place and closes.
     */
    function place(p) {
      if (unseen(p.anchor)) return p.close();
      const z = rootZoom();
      const width = window.innerWidth || 0;
      const height = window.innerHeight || 0;
      const a = p.anchor.getBoundingClientRect();
      const below = height - a.bottom - (GAP + EDGE) * z;
      const above = a.top - (GAP + EDGE) * z;
      const style = p.el.style;
      style.setProperty("--ui-room", Math.max(below, above, 0) / z + "px");
      // Measured from the left edge: where it stood last time would squeeze it.
      style.left = "0";
      const size = p.el.getBoundingClientRect();
      const up = size.height > below && above > below;
      // Held by the edge next to the anchor: a list that grows while it is open
      // grows away from the button.
      style.top = up ? "auto" : a.bottom / z + GAP + "px";
      style.bottom = up ? (height - a.top) / z + GAP + "px" : "auto";
      const left = p.align === "end" ? a.right - size.width : a.left;
      style.left = Math.max(EDGE * z, Math.min(left, width - size.width - EDGE * z)) / z + "px";
    }

    /**
     * Show `node` at `anchor`. One popup is open at a time: another one closes
     * it, unless it is opened from inside it. Escape closes the top one and
     * gives the focus back to its anchor; a press outside closes it and leaves
     * the focus where the person put it. A press on the anchor is the anchor's
     * own business, so a button can close what it opened. A popup goes with its
     * anchor: when that leaves the page or is hidden, the popup closes.
     *
     * An anchor that is not on the page to begin with closes it at once: then
     * onClose runs before this returns, so it may not count on the value
     * returned here.
     *
     * A menu whose rows come later needs a width of its own: it is placed by
     * the size it opens with.
     *
     * The focus is not moved into the popup: it stays on the anchor, and a
     * caller whose popup is worked from the keyboard focuses what comes first
     * in it, after this returns.
     * @param {any} anchor @param {any} node
     * @param {{onClose?: () => void, align?: "start" | "end"}} [opts]
     */
    function popup(anchor, node, opts = {}) {
      open.find((p) => p.el === node)?.close();
      closeFrom(popupOf(anchor) + 1);
      if (browserPopups.some((p) => p.btn && !p.menu.hidden && !p.menu.contains(anchor))) {
        browserClosePopups();
      }
      const p = { anchor, el: node, align: opts.align || "start", close };
      let sink = () => {};
      // What is hidden loses its size, and nothing is added or removed then.
      const hidden = typeof ResizeObserver === "function" ? new ResizeObserver(() => unseen(anchor) && close()) : null;
      function close(how) {
        const at = open.indexOf(p);
        if (at < 0) return;
        closeFrom(at + 1, how);
        open.splice(at, 1);
        const held = node.contains(document.activeElement);
        if (!open.length) watch?.disconnect();
        hidden?.disconnect();
        node.remove();
        sink();
        anchor.setAttribute("aria-expanded", "false");
        if (anchor.isConnected && (how === "escape" || (held && how !== "press"))) {
          anchor.focus({ preventScroll: true });
        }
        if (opts.onClose) opts.onClose();
      }
      open.push(p);
      if (open.length === 1) watch?.observe(document.body, { childList: true, subtree: true });
      node.classList.add("ui-popup");
      document.body.appendChild(node);
      anchor.setAttribute("aria-expanded", "true");
      place(p);
      if (open.includes(p)) {
        sink = float(node, close);
        hidden?.observe(anchor);
      }
      return { close: () => close() };
    }

    /** `part` of the page is put away: what was opened from it closes. */
    function closeIn(part) {
      const at = open.findIndex((p) => part.contains(p.anchor));
      if (at >= 0) closeFrom(at);
    }

    document.addEventListener(
      "pointerdown",
      (ev) => {
        if (open.length) closeFrom(popupOf(ev.target, true) + 1, "press");
      },
      true
    );
    // Before anyone else hears it: the same key closes the review list, the
    // side panel and the settings, and only the popup is meant.
    document.addEventListener(
      "keydown",
      (ev) => {
        if (ev.key !== "Escape" || ev.isComposing || !open.length) return;
        ev.preventDefault();
        ev.stopImmediatePropagation();
        open[open.length - 1].close("escape");
      },
      true
    );
    window.addEventListener("resize", () => {
      // A copy: placing closes the popup of an anchor that is gone.
      for (const p of open.slice()) if (open.includes(p)) place(p);
    });

    // ---- toasts ----------------------------------------------------------------

    // There from the start: a screen reader announces what appears in a live
    // region, not the region itself.
    const toasts = el("div", "ui-toasts");
    toasts.setAttribute("role", "status");
    document.body?.appendChild(toasts);
    let dropToast = () => {};

    /**
     * One line about what has just happened, with one thing to do about it at
     * most. A new one takes the place of the last. It waits while the pointer
     * or the focus is on it.
     * @param {string} text
     * @param {{action?: string, onAction?: () => void, ms?: number}} [opts]
     */
    function toast(text, opts = {}) {
      dropToast();
      const node = el("div", "ui-toast");
      node.append(el("span", "", text));
      let timer = 0;
      const holding = new Set();
      const wait = () => {
        clearTimeout(timer);
        if (!holding.size) timer = setTimeout(close, opts.ms ?? 5000);
      };
      if (opts.action) {
        const act = el("button", "ui-toast-action", opts.action);
        act.type = "button";
        act.addEventListener("click", () => {
          if (!node.parentNode) return;
          close();
          if (opts.onAction) opts.onAction();
        });
        node.append(act);
      }
      for (const [by, on, off] of [
        ["pointer", "pointerenter", "pointerleave"],
        ["focus", "focusin", "focusout"],
      ]) {
        node.addEventListener(on, () => (holding.add(by), wait()));
        node.addEventListener(off, () => (holding.delete(by), wait()));
      }
      toasts.append(node);
      const sink = float(node);
      function close() {
        clearTimeout(timer);
        if (!node.parentNode) return;
        node.remove();
        sink();
      }
      dropToast = close;
      wait();
      return { close };
    }

    // ---- the line between two panes ----------------------------------------------

    /**
     * Make `node` the separator that sets one pane's width: dragged, moved with
     * the arrows, put back by a double click. Widths are the page's own pixels;
     * a pointer is read in window pixels, which the page's zoom sets apart.
     * `refresh` is for when the width or its limits changed some other way.
     * @param {any} node
     * @param {{side: 1 | -1, get: () => number, range: () => {min: number, max: number},
     *   set: (px: number) => void, reset: () => void, hold?: (on: boolean) => void}} o
     *   side: 1 when the pane is on the left of its line, -1 when on the right;
     *   hold: a drag begins, and ends; a press that never moved is neither.
     */
    function grip(node, o) {
      /** @type {{x: number, width: number, moved: boolean} | null} */
      let from = null;
      node.setAttribute("role", "separator");
      node.setAttribute("aria-orientation", "vertical");
      node.tabIndex = 0;

      function refresh() {
        const { min, max } = o.range();
        node.setAttribute("aria-valuemin", String(Math.round(min)));
        node.setAttribute("aria-valuemax", String(Math.round(max)));
        node.setAttribute("aria-valuenow", String(Math.round(o.get())));
      }
      function set(px) {
        const { min, max } = o.range();
        o.set(Math.round(Math.max(min, Math.min(max, px))));
        refresh();
      }
      function hold(on) {
        node.dataset.dragging = String(on);
        // The pointer owns the window meanwhile, or text is selected on the way.
        document.body.dataset.gripDrag = String(on);
        o.hold?.(on);
      }
      function end() {
        const moved = from?.moved;
        from = null;
        if (moved) hold(false);
      }

      node.addEventListener("pointerdown", (ev) => {
        if (ev.button || from) return;
        from = { x: ev.clientX, width: o.get(), moved: false };
        // The drag goes on over the panes, and over the browser's page.
        try {
          node.setPointerCapture?.(ev.pointerId);
        } catch (e) {
          // A pointer that is gone already.
        }
      });
      node.addEventListener("pointermove", (ev) => {
        if (!from || (!from.moved && ev.clientX === from.x)) return;
        if (!from.moved) {
          from.moved = true;
          hold(true);
        }
        set(from.width + (o.side * (ev.clientX - from.x)) / rootZoom());
      });
      for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) node.addEventListener(type, end);
      node.addEventListener("dblclick", () => {
        o.reset();
        refresh();
      });
      node.addEventListener("keydown", (ev) => {
        const to = {
          ArrowLeft: () => o.get() - 16 * o.side,
          ArrowRight: () => o.get() + 16 * o.side,
          Home: () => o.range().min,
          End: () => o.range().max,
        }[ev.key];
        if (!to || ev.ctrlKey || ev.altKey || ev.metaKey) return;
        ev.preventDefault();
        set(to());
      });
      refresh();
      return { refresh };
    }

    // ---- lists -----------------------------------------------------------------

    /**
     * Show `items` in `host`, one node per key. A node that is still wanted is
     * kept, with its focus, its caret and its listeners; `update` runs for new
     * and kept ones alike.
     * @template T
     * @param {any} host @param {T[]} items @param {(item: T) => string | number} keyOf
     * @param {(item: T) => any} make @param {(node: any, item: T) => void} [update]
     */
    function list(host, items, keyOf, make, update) {
      reconcileByKey(
        host,
        items.map((item) => ({
          key: String(keyOf(item)),
          render: (existing) => {
            const node = existing || make(item);
            if (update) update(node, item);
            return node;
          },
        }))
      );
    }

    return { MODAL, el, popup, closeIn, toast, grip, list, popupRects: () => browserPopupRects() };
  })();

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchUI = UI;
