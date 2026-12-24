  // ---- the frame of the window: the menu, the chat, the panel with its tabs ----
  //
  // The chat stands in the middle and is always the same page. What is looked
  // at beside it is a view in the panel on the right, one tab per view, and
  // panel.* is the only way to show one.
  //
  // panel.register({ id, icon, titleKey, mount, onShow, onHide, badge, … })
  //   A view announces itself once, while the page loads. The ids are changes,
  //   files, map, terminal, browser, log, agents. Those marked `fixed` are
  //   always there, the others open from the plus.
  //
  // What the panel calls, and when:
  //   mount(host)   once in the life of the window, the first time the tab is
  //                 shown. The view puts its nodes into `host` and they stay
  //                 there: a tab that is not looked at is hidden, never drawn
  //                 anew, so its scroll, its text and its selection are kept.
  //                 Switching the project does not mount again.
  //   onShow(args, { restored })
  //                 the tab is in front, `args` being what panel.open was given.
  //                 Again for every open() of a tab already in front. The panel
  //                 has its final width by now and may still be sliding.
  //                 `restored` when nobody asked for it: it was remembered, or
  //                 its neighbour was closed. Then nothing may be started that
  //                 costs or runs (a shell, a page) and the focus stays put.
  //   onHide()      before the tab goes out of sight: another one comes, the
  //                 panel folds, the project changes. It may stop its clocks. It
  //                 may not open, close or measure the panel, take its nodes
  //                 down or move the focus: they are still on the screen. A
  //                 promise is waited for, briefly, before anything moves; only
  //                 what lies over this page and not in it needs that.
  //   onMove(on)    optional, for the same kind of view: the panel begins to
  //                 move or to be dragged with this tab in front, and has
  //                 stopped. Always called with false in the end, whether the
  //                 movement finished, was cut short or never took place.
  //   onClose()     optional: the person closed the tab. What closing ends, ends
  //                 here; onHide alone ends nothing.
  //   badge()       optional: { text, label, live } or null, asked after
  //                 refresh(id) and drawn on the tab.
  //
  // When the project is switched, the view in front gets onHide, a movement
  // under way ends at once, and the other project's tabs, its tab in front and
  // its width come back; the view in front gets onShow with restored: true. The
  // panel does not know what a view holds: a view that shows a project's things
  // drops them itself, before panel.sync() (see 80-workspace-files.js).

  const PANEL_MIN = 380;
  const CHAT_MIN = 420;
  /** The folded menu: the strip of projects (--rail-strip-w). */
  const MENU_STRIP = 74;

  /**
   * How the three columns share `page` pixels. The chat's least width comes
   * first, then the panel's; the menu gives way to both.
   * @param {{page: number, menu?: number, want?: number, open?: boolean}} o
   *   menu: the width the menu asks for; want: the panel's, 0 for its own.
   * @returns {{fit: "wide" | "over" | "single", panel: number, panelMax: number, menuMax: number}}
   */
  function panelFit({ page, menu = 0, want = 0, open = false }) {
    if (page <= 760) return { fit: "single", panel: page, panelMax: page, menuMax: page };
    if (page <= 1100) {
      const menuMax = Math.min(RAIL_MAX, page - PANEL_MIN);
      const panelMax = page - Math.min(menu, menuMax);
      return { fit: "over", panel: panelMax, panelMax, menuMax };
    }
    const own = Math.max(PANEL_MIN + 60, Math.min(680, page * 0.4));
    const menuMax = Math.min(RAIL_MAX, page - CHAT_MIN - (open ? PANEL_MIN : 0));
    const panelMax = page - Math.min(menu, menuMax) - CHAT_MIN;
    return { fit: "wide", panel: Math.round(Math.min(panelMax, Math.max(PANEL_MIN, want || own))), panelMax, menuMax };
  }

  /** The views in the order they are offered; the fixed ones stand first. */
  const PANEL_ORDER = ["changes", "files", "map", "terminal", "browser", "log", "agents"];

  const panel = createPanel();

  function createPanel() {
    /** Long enough to be followed, short enough not to be waited for. */
    const SLIDE = 180;
    const work = document.getElementById("work");
    const app = document.getElementById("app");
    const header = document.getElementById("chrome-inner");
    const root = document.documentElement;
    /** Without a page to stand in (a test of the shared code) only the state is kept. */
    const drawn = Boolean(work?.prepend && header?.prepend);

    /** @type {Map<string, any>} every view, by id, in the order they came */
    const specs = new Map();
    /** @type {Map<string, any>} the hosts of the views mounted so far */
    const hosts = new Map();
    /** The tabs there are, in order. @type {string[]} */
    let tabs = [];
    /** Tabs that came by themselves, and those of them the person sent away. */
    const offered = new Set();
    const declined = new Set();
    /** What is to be on screen. Replaced whole: a newer one is a newer object. */
    let want = { on: false, id: "", args: undefined, restored: true, jump: true };
    /** The view that had onShow and not yet onHide. */
    let up = "";
    /** Whether the panel has its room on screen. */
    let open = false;
    let full = false;
    let running = false;
    let moving = false;
    /** The panel itself is on its way, in or out. */
    let sliding = false;
    /** Ends the wait for the movement; true when it came to its end. @type {((done: boolean) => void) | null} */
    let endSlide = null;
    /** @type {any[]} */
    let slides = [];
    /** @type {any} */ let scope = null;
    let project = "";
    let language = "";
    let width = 0;
    /** The person has touched the tabs since the project came up. */
    let touched = false;
    /** What the wide window has, kept while a narrow one shows less. */
    let wideOn = false;
    let page = panelFit({ page: Infinity });
    /** Where Ctrl+` goes back to. @type {{on: boolean, id: string} | null} */
    let before = null;
    /** @type {any} */ let addMenu = null;

    // ---- what is on the page -------------------------------------------------

    const box = UI.el("aside", "pn");
    box.id = "side-panel";
    const line = UI.el("div", "pn-grip sh-grip");
    const head = UI.el("div", "pn-head");
    const back = tool("arrow-left", "pn-back", () => showChat());
    back.append(UI.el("span", "pn-back-word"), UI.el("span", "pn-back-ask"));
    const strip = UI.el("div", "pn-tabs");
    strip.setAttribute("role", "tablist");
    const add = tool("plus", "pn-add", openAddMenu);
    add.setAttribute("aria-haspopup", "menu");
    const max = tool("expand", "pn-max", () => setFull(!full));
    const fold = tool("sidebar", "pn-fold", () => toggle(false));
    const body = UI.el("div", "pn-body");
    const showMenu = tool("sidebar", "sh-menu", () => showRail(true));
    const showPanel = tool("sidebar", "sh-panel", () => toggle(true));

    if (drawn) {
      head.append(back, strip, add, UI.el("span", "pn-gap"), max, fold);
      box.append(line, head, body);
      work.append(box);
      header.prepend(showMenu);
      header.append(showPanel);
      strip.addEventListener("keydown", stripKey);
      // The strip is one row: a wheel over it goes along it.
      strip.addEventListener("wheel", (e) => {
        if (!e.deltaY || strip.scrollWidth <= strip.clientWidth) return;
        strip.scrollLeft += e.deltaY;
        e.preventDefault();
      }, { passive: false });
    }
    const edge = drawn
      ? UI.grip(line, {
          side: -1,
          get: () => page.panel,
          range: () => ({ min: PANEL_MIN, max: page.panelMax }),
          set: setWidth,
          reset: () => setWidth(0),
          hold: (on) => move(on),
        })
      : null;

    /** @param {string} icon @param {string} cls @param {() => void} run */
    function tool(icon, cls, run) {
      const b = UI.el("button", "pn-tool " + cls);
      b.type = "button";
      b.innerHTML = orchIconMarkup(icon, { size: "md" });
      b.addEventListener("click", run);
      return b;
    }

    /** @param {any} node @param {string} text */
    function name(node, text) {
      node.title = text;
      node.setAttribute("aria-label", text);
    }

    // ---- the tabs ------------------------------------------------------------

    const place = (id) => (PANEL_ORDER.includes(id) ? PANEL_ORDER.indexOf(id) : PANEL_ORDER.length);
    const views = () => [...specs.keys()].sort((a, b) => place(a) - place(b));
    const fixed = () => views().filter((id) => specs.get(id).fixed);
    const title = (id) => i18n(specs.get(id).titleKey);
    const tabNode = (id) => [...strip.children].find((n) => n.dataset.id === id)?.firstElementChild;

    function draw() {
      if (!drawn) return;
      UI.list(strip, tabs, (id) => id, makeTab, paintTab);
      add.hidden = !rest().length;
      back.lastElementChild.hidden = !document.getElementById("overlay") || document.getElementById("overlay").classList.contains("hidden");
      const shown = tabNode(want.id)?.parentNode;
      if (want.on) shown?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
    }

    /** @param {string} id */
    function makeTab(id) {
      const node = UI.el("div", "pn-tab");
      node.dataset.id = id;
      node.setAttribute("role", "presentation");
      const pick = UI.el("button", "pn-pick");
      pick.type = "button";
      pick.id = "pn-tab-" + id;
      pick.setAttribute("role", "tab");
      pick.setAttribute("aria-controls", "pn-view-" + id);
      pick.innerHTML = orchIconMarkup(specs.get(id).icon, { size: "md" });
      pick.append(UI.el("span", "pn-name"), UI.el("span", "pn-badge"));
      pick.addEventListener("click", () => openTab(id));
      node.append(pick);
      if (!specs.get(id).fixed) {
        const x = tool("close", "pn-x", () => closeTab(id));
        // Delete on the tab does the same; a second stop per tab is one too many.
        x.tabIndex = -1;
        node.append(x);
        node.addEventListener("auxclick", (e) => e.button === 1 && closeTab(id));
      }
      return node;
    }

    /** @param {any} node @param {string} id */
    function paintTab(node, id) {
      const [pick, x] = node.children;
      const on = id === want.id;
      const mark = specs.get(id).badge?.() || null;
      const [word, badge] = [...pick.children].slice(-2);
      word.textContent = title(id);
      badge.textContent = mark ? mark.text : "";
      badge.hidden = !mark;
      badge.dataset.live = String(Boolean(mark?.live));
      pick.title = title(id) + (mark ? " · " + mark.label : "");
      pick.setAttribute("aria-label", pick.title);
      pick.setAttribute("aria-selected", String(on));
      pick.tabIndex = on ? 0 : -1;
      if (x) name(x, i18n("panel.close_tab", { name: title(id) }));
    }

    /** @param {any} e */
    function stripKey(e) {
      const at = tabs.indexOf(e.target.closest?.(".pn-tab")?.dataset.id);
      if (at < 0 || e.ctrlKey || e.altKey || e.metaKey) return;
      if (e.key === "Delete") {
        closeTab(tabs[at]);
      } else {
        const to = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: tabs.length - 1 }[e.key];
        if (to === undefined) return;
        openTab(tabs[(to + tabs.length) % tabs.length]);
      }
      e.preventDefault();
      tabNode(want.id)?.focus();
    }

    /** The views that have no tab. */
    const rest = () => views().filter((id) => !tabs.includes(id));

    function openAddMenu() {
      if (addMenu) return addMenu.close();
      const menu = UI.el("div", "pn-menu");
      menu.setAttribute("role", "menu");
      for (const id of rest()) {
        const row = UI.el("button", "pn-menu-row");
        row.type = "button";
        row.setAttribute("role", "menuitem");
        row.innerHTML = orchIconMarkup(specs.get(id).icon, { size: "md" });
        row.append(UI.el("span", "", title(id)));
        row.addEventListener("click", () => {
          addMenu?.close();
          openTab(id);
        });
        menu.append(row);
      }
      menu.addEventListener("keydown", (e) => {
        const rows = [...menu.children];
        const at = rows.indexOf(document.activeElement);
        const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        rows[(to + rows.length) % rows.length].focus();
      });
      let gone = false;
      const shown = UI.popup(add, menu, { align: "end", onClose: () => ((gone = true), (addMenu = null)) });
      if (gone) return;
      addMenu = shown;
      menu.firstElementChild?.focus();
    }

    // ---- what the views and the page ask for -----------------------------------

    /** @param {any} spec */
    function register(spec) {
      specs.set(spec.id, spec);
      tabs = [...fixed(), ...tabs.filter((id) => !specs.get(id).fixed)];
      if (!want.on) want.id = tabs[0] || "";
      draw();
    }

    /** Show a view: its tab, in front, in an open panel. @param {string} id @param {any} [args] */
    function openTab(id, args) {
      if (!specs.has(id)) return;
      if (!tabs.includes(id)) tabs.push(id);
      offered.delete(id);
      declined.delete(id);
      wish({ on: true, id, args, restored: false, jump: false });
      takeFocus();
      remember();
    }

    /** Close a tab for good. @param {string} id */
    function closeTab(id) {
      const at = tabs.indexOf(id);
      if (at < 0 || specs.get(id).fixed) return;
      if (offered.delete(id)) declined.add(id);
      const held = drawn && strip.contains(document.activeElement);
      drop(id);
      specs.get(id).onClose?.();
      if (held) tabNode(want.id)?.focus();
      remember();
    }

    /** @param {string} id */
    function drop(id) {
      const at = tabs.indexOf(id);
      tabs = tabs.filter((t) => t !== id);
      if (want.id === id) wish({ ...want, id: tabs[Math.min(at, tabs.length) - 1] || tabs[0], args: undefined, restored: true });
      else draw();
    }

    /** A view has something to say: its tab appears and takes nothing away. @param {string} id */
    function offer(id) {
      if (tabs.includes(id) || declined.has(id)) return refresh(id);
      tabs.push(id);
      offered.add(id);
      draw();
    }

    /** It has nothing any more. A tab the person opened stays. @param {string} id */
    function withdraw(id) {
      declined.delete(id);
      if (offered.delete(id)) drop(id);
      else refresh(id);
    }

    /** @param {string} id */
    function refresh(id) {
      if (tabs.includes(id)) draw();
    }

    /** Fold the panel or bring it back. @param {boolean} [on] */
    function toggle(on = !want.on) {
      if (on === want.on) return;
      if (!on) giveFocusBack();
      wish({ on, id: want.id, args: undefined, restored: false, jump: false });
      if (on) takeFocus();
      remember();
    }

    /** The chat is wanted: whatever lies over it goes. */
    function showChat() {
      if (page.fit === "single" && railShown()) showRail(false);
      if (page.fit === "wide") setFull(false);
      else toggle(false);
    }

    /** Over the chat, the panel covers what was pressed: the keys go on in it. */
    function takeFocus() {
      if (drawn && page.fit !== "wide" && !box.contains(document.activeElement)) tabNode(want.id)?.focus({ preventScroll: true });
    }

    /** The focus must not stay on what is about to be out of sight. */
    function giveFocusBack() {
      if (drawn && box.contains(document.activeElement)) {
        // Hidden until the panel is folded, and a hidden button takes no focus.
        showPanel.hidden = false;
        showPanel.focus({ preventScroll: true });
      }
    }

    /** The panel over the whole of the chat, until told otherwise. @param {boolean} on */
    function setFull(on) {
      if (full === (on && page.fit === "wide")) return;
      full = on && page.fit === "wide";
      layout();
    }

    // ---- from what is wanted to what is on screen ---------------------------------

    /** @param {typeof want} next */
    function wish(next) {
      want = next;
      if (page.fit === "wide") wideOn = next.on;
      if (next.on && page.fit === "single") putMenuAway();
      if (!next.on) full = false;
      addMenu?.close();
      draw();
      void settle();
    }

    /** One at a time, and always towards the latest wish. */
    async function settle() {
      endSlide?.(false);
      if (running) return;
      running = true;
      /** @type {any} */ let done = null;
      while (done !== want) {
        const goal = want;
        const folds = goal.on !== open;
        if (up && (!goal.on || up !== goal.id)) {
          const held = leave();
          if (held) {
            await Promise.race([held, new Promise((r) => setTimeout(r, SLIDE))]);
            if (goal !== want) continue;
          }
        }
        if (folds) slide(goal.on, goal.jump);
        else if (goal.jump) stopSlide();
        if (!slides.length) arrive();
        if (goal.on) enter(goal);
        if (moving && slides.length) {
          const ended = await new Promise((r) => (endSlide = r));
          endSlide = null;
          if (!ended) continue;
          stopSlide();
        }
        arrive();
        done = goal;
      }
      running = false;
    }

    function leave() {
      const id = up;
      up = "";
      const host = hosts.get(id);
      if (host) UI.closeIn(host);
      if (moving) specs.get(id).onMove?.(false);
      const held = specs.get(id).onHide?.();
      return held && typeof held.then === "function" ? held : null;
    }

    /** @param {typeof want} goal */
    function enter(goal) {
      const spec = specs.get(goal.id);
      if (!spec) return;
      if (up !== goal.id) {
        let host = hosts.get(goal.id);
        if (!host) {
          host = UI.el("div", "pn-view");
          host.id = "pn-view-" + goal.id;
          host.setAttribute("role", "tabpanel");
          host.setAttribute("aria-labelledby", "pn-tab-" + goal.id);
          hosts.set(goal.id, host);
          if (drawn) body.append(host);
          spec.mount?.(host);
        }
        for (const [id, h] of hosts) h.hidden = id !== goal.id;
        up = goal.id;
        if (moving) spec.onMove?.(true);
      }
      spec.onShow?.(goal.args, { restored: goal.restored });
    }

    /** The movement is over, or there was none. */
    function arrive() {
      if (!moving) return;
      moving = false;
      specs.get(up)?.onMove?.(false);
    }

    /** @param {boolean} on a drag begins, or ends */
    function move(on) {
      if (moving === on) return;
      moving = on;
      specs.get(up)?.onMove?.(on);
    }

    // ---- movement ---------------------------------------------------------------------

    const calm = () => Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches);

    /**
     * Give the panel its room or take it, once, and let what is on screen glide
     * from where it was. The chat is laid out again a single time: a column that
     * changed its width in every frame would wrap a long talk anew in each.
     * @param {boolean} on @param {boolean} jump
     */
    function slide(on, jump) {
      glide(() => {
        open = on;
        layout();
      }, jump, on);
    }

    /**
     * @param {() => void} change @param {boolean} jump
     * @param {boolean} [on] where the panel goes, when it is the panel that moves
     */
    function glide(change, jump, on) {
      const panelMoves = on !== undefined;
      const still = jump || !drawn || calm() || !box.animate;
      if (still) {
        stopSlide();
        change();
        return;
      }
      const z = rootZoom();
      const parts = panelMoves && page.fit !== "wide" ? [] : ["messages", "composer-wrap"].map((id) => document.getElementById(id));
      const middle = (n) => {
        const r = n.getBoundingClientRect();
        return r.left + r.width / 2;
      };
      const left = () => app.getBoundingClientRect().left;
      const was = { app: left(), parts: parts.map(middle), panel: box.getBoundingClientRect().left };
      const seen = open || sliding;
      const talk = parts[0];
      const atEnd = talk && talk.scrollHeight - talk.scrollTop - talk.clientHeight < 2;
      stopSlide();
      change();
      if (atEnd) talk.scrollTop = talk.scrollHeight;
      const shift = was.app - left();
      const run = (node, from, to) => {
        if (!node.animate || Math.abs(from - to) < 1) return;
        slides.push(node.animate([{ transform: `translateX(${from / z}px)` }, { transform: `translateX(${to / z}px)` }], {
          duration: SLIDE,
          easing: "cubic-bezier(0.2, 0.8, 0.2, 1)",
          fill: "both",
        }));
      };
      if (panelMoves) {
        const at = box.getBoundingClientRect();
        run(box, seen ? was.panel - at.left : at.width || z, on ? 0 : at.width || z);
        sliding = slides.length > 0;
        box.dataset.sliding = String(sliding);
      }
      run(app, shift, 0);
      parts.forEach((n, i) => run(n, was.parts[i] - middle(n) - shift, 0));
      if (!slides.length) return;
      move(true);
      const mine = slides;
      const end = () => mine === slides && (endSlide ? endSlide(true) : running || stopMenu());
      slides[0].onfinish = end;
      // A window that is not drawn never says that the movement ended.
      setTimeout(end, SLIDE + 60);
    }

    function stopSlide() {
      const old = slides;
      slides = [];
      for (const a of old) a.cancel();
      sliding = false;
      box.dataset.sliding = "false";
    }

    /** The end of a movement of the menu alone. */
    function stopMenu() {
      stopSlide();
      arrive();
    }

    // ---- the columns ---------------------------------------------------------------------

    /** Measure the window and set the widths. Called whenever one of them may change. */
    function layout() {
      const inner = Number(window.innerWidth) || 0;
      const was = page.fit;
      page = panelFit({ page: inner ? inner / rootZoom() : Infinity, menu: railCollapsed() ? MENU_STRIP : railWidth(), want: width, open });
      if (!inner) page = { ...page, panel: width || PANEL_MIN + 60 };
      if (!drawn) return;
      if (page.fit !== "wide") full = false;
      root.dataset.fit = page.fit;
      // On its way out the panel keeps the width it had.
      if (open) root.style.setProperty("--pn-w", page.panel + "px");
      root.style.setProperty("--sh-menu-max", page.menuMax + "px");
      work.dataset.panel = String(open);
      box.dataset.open = String(open);
      box.dataset.full = String(full);
      box.inert = !open;
      showPanel.hidden = open;
      showMenu.hidden = railShown();
      max.innerHTML = orchIconMarkup(full ? "collapse" : "expand", { size: "md" });
      name(max, i18n(full ? "panel.unmax" : "panel.max"));
      edge?.refresh();
      limitRail(page.menuMax);
      if (was !== page.fit && project) refit(was);
    }

    /** The window crossed a breakpoint. @param {string} was */
    function refit(was) {
      if (page.fit !== "single") putMenuAway();
      // Over the chat it was opened for a moment; beside it, it is part of the
      // window and comes back as it was left there.
      const on = page.fit === "wide" ? wideOn || want.on : was === "wide" ? false : want.on;
      if (on !== want.on) wish({ ...want, on, args: undefined, restored: true, jump: true });
    }

    /** @param {number} px 0 for the panel's own width */
    function setWidth(px) {
      width = px ? Math.max(PANEL_MIN, Math.round(px)) : 0;
      layout();
      touched = true;
      scope?.set("panel.width", String(width));
    }

    /** The menu folds or comes back: the same movement, without the panel. @param {() => void} change */
    function menuMoves(change) {
      if (running) {
        change();
        layout();
        return;
      }
      glide(() => {
        change();
        layout();
      }, page.fit === "single");
    }

    // ---- what is remembered ------------------------------------------------------------------

    function remember() {
      touched = true;
      if (!scope) return;
      scope.set("panel.tabs", JSON.stringify(tabs.filter((id) => !specs.get(id).fixed && !offered.has(id))));
      scope.set("panel.current", want.id);
      // Over the chat it is open for a moment, not as a habit.
      if (page.fit === "wide") scope.set("panel.open", want.on ? "1" : "0");
    }

    function restore() {
      let saved = [];
      try {
        const list = JSON.parse(scope.get("panel.tabs", "[]"));
        if (Array.isArray(list)) saved = list;
      } catch (e) {
        // Not a list: as if nothing were remembered.
      }
      const known = saved.filter((id, i) => specs.has(id) && !specs.get(id).fixed && saved.indexOf(id) === i);
      tabs = [...fixed(), ...known, ...[...offered].filter((id) => !known.includes(id))];
      width = Number(scope.get("panel.width", "0")) || 0;
      wideOn = scope.get("panel.open", "1") !== "0";
      const id = scope.get("panel.current", "");
      const next = { on: page.fit === "wide" && wideOn, id: tabs.includes(id) ? id : tabs[0] || "", args: undefined, restored: true, jump: true };
      layout();
      if (next.on !== want.on || next.id !== want.id || (next.on && up !== next.id)) wish(next);
      else draw();
    }

    /** The project or the language may have changed. */
    function sync() {
      if (language !== currentUiLang()) {
        language = currentUiLang();
        translate();
      }
      if (project === currentProjectId) return;
      project = currentProjectId;
      offered.clear();
      declined.clear();
      before = null;
      full = false;
      if (up) leave();
      touched = false;
      scope = project ? prefs.project(project) : null;
      if (!scope) {
        wish({ on: false, id: fixed()[0] || "", args: undefined, restored: true, jump: true });
        return;
      }
      // Until the server has answered, only what this window remembers is shown:
      // the usual look would flash by and give way to the project's own.
      if (scope.get("panel.open", "")) restore();
      else wish({ on: false, id: fixed()[0] || "", args: undefined, restored: true, jump: true });
      const asked = scope;
      void asked.ready.then(() => {
        // The server's answer, unless the person was quicker.
        if (scope === asked && !touched) restore();
      });
    }

    function translate() {
      if (!drawn) return;
      box.setAttribute("aria-label", i18n("panel.aria"));
      strip.setAttribute("aria-label", i18n("panel.tabs_aria"));
      line.setAttribute("aria-label", i18n("panel.width"));
      name(add, i18n("panel.add"));
      name(fold, i18n("panel.fold"));
      name(showPanel, i18n("panel.show"));
      name(showMenu, i18n("rail.show"));
      back.children[1].textContent = i18n("chrome.view_chat");
      back.lastElementChild.textContent = i18n("rail.asks");
      layout();
      draw();
    }

    // ---- keys -------------------------------------------------------------------------------------

    /** What takes the window for itself, and what only the next Escape is for. */
    const MODAL = ".rail-modal:not([hidden]), #diff-viewer:not(.hidden), #image-preview:not(.hidden), dialog[open]";
    const LIGHT = [
      ".ui-popup", ".menu.open", ".project-menu:not([hidden])", ".browser-menu:not([hidden])", "#cost-popover:not(.hidden)",
      "#context-popover:not(.hidden)", "#palette-menu:not(.hidden)", ".sa-pop:not([hidden])", "[popover]:popover-open",
    ].join(", ");
    const shows = (what) => Boolean(document.querySelector(what));

    /**
     * A key of the window's own. Ctrl+B and Ctrl+J are the window's in the
     * terminal too: folding a side is wanted most while a program runs there.
     * What it costs is that a shell's own Ctrl+B and Ctrl+J do not reach it
     * (tmux's prefix, a second Enter).
     * @param {any} e @returns {(() => void) | null}
     */
    function hotkey(e) {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return null;
      if (e.code === "KeyB") return () => showRail(!railShown());
      if (e.code === "KeyJ") return () => toggle();
      if (e.code === "Backquote" && e.ctrlKey) return toggleTerminal;
      return null;
    }

    /** The terminal comes, or what was there before it. */
    function toggleTerminal() {
      if (current() !== "terminal") {
        before = { on: want.on, id: want.id };
        openTab("terminal");
        return;
      }
      const id = before && tabs.includes(before.id) ? before.id : want.id;
      if (before?.on && id !== "terminal") {
        openTab(id);
        return;
      }
      giveFocusBack();
      wish({ on: false, id, args: undefined, restored: false, jump: false });
      remember();
    }

    if (drawn) {
      let taken = false;
      document.addEventListener("keydown", (e) => (taken = e.key === "Escape" && (shows(MODAL) || shows(LIGHT))), true);
      document.addEventListener("keydown", (e) => {
        if (e.defaultPrevented || e.isComposing || !project || app.hidden) return;
        const run = hotkey(e);
        if (run) {
          if (shows(MODAL)) return;
          e.preventDefault();
          if (!e.repeat) run();
        } else if (e.key === "Escape" && !taken && escapes(e.target)) {
          e.preventDefault();
        }
      });
      window.addEventListener("resize", layout);
      if (typeof MutationObserver === "function") {
        // The page's zoom is a saved setting; no resize tells of it.
        new MutationObserver(layout).observe(root, { attributes: true, attributeFilter: ["data-scale"] });
        // Someone waits for an answer in the chat that the panel covers.
        const ask = document.getElementById("overlay");
        if (ask) new MutationObserver(draw).observe(ask, { attributes: true, attributeFilter: ["class"] });
      }
      layout();
      draw();
    }

    /** One step back towards the chat. @param {any} from @returns {boolean} whether there was one */
    function escapes(from) {
      // A shell has its own use for the key, and so has a text half written.
      if (from?.closest?.(".desk-console") || from?.value) return false;
      if (page.fit === "single" && railShown()) showRail(false);
      else if (full) setFull(false);
      else if (page.fit !== "wide" && want.on) toggle(false);
      else return false;
      return true;
    }

    /** The tab in front of an open panel, or "". */
    function current() {
      return want.on ? want.id : "";
    }

    return {
      register,
      open: openTab,
      close: closeTab,
      current,
      toggle,
      showChat,
      offer,
      withdraw,
      refresh,
      sync,
      layout,
      menuMoves,
      setWidth,
      hotkey,
      /** Sliding or being dragged: what lies over the page keeps away. */
      moving: () => moving,
      fit: () => page.fit,
      menuMax: () => page.menuMax,
      width: () => page.panel,
      tabs: () => tabs.slice(),
      /** Whether the panel is laid out at all, and not only kept in mind. */
      drawn,
    };
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchPanel = panel;
  globalThis.__orchPanelFit = panelFit;
