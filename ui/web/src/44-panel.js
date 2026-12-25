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
  //                 Switching the project does not mount again. Only a mount that
  //                 failed is run again, on an emptied host.
  //   onShow(args, { restored, agent })
  //                 the tab is in front, `args` being what panel.open was given.
  //                 Again for every open() of a tab already in front. The panel
  //                 has its final width by now and may still be sliding.
  //                 `restored` when nobody asked for it: it was remembered, or
  //                 its neighbour was closed. Then nothing may be started that
  //                 costs or runs (a shell, a page) and the focus stays put.
  //                 `agent` when the agent asked and not the person: the focus
  //                 stays put then too.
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
  //   holdsEscape() optional: whether the next Escape is the view's own, for a
  //                 selection it drops. The panel stays open on that press.
  //   badge()       optional: { text, label, live } or null, asked after
  //                 refresh(id) and drawn on the tab.
  //
  //   onBehind()    optional: the agent opened the tab and it stays behind (below).
  //                 The person has not seen it; onShow says when they do.
  //
  // panel.open(id, args, { agent }) shows a tab; `agent` says that the agent asked,
  // who may show a thing to the person and not move their focus.
  //
  // The agent never takes a text field from under the person's keys. While the
  // focus is in one that opening the tab would cover or hide (the composer where
  // the panel lies over the chat; the terminal, or a field of another tab, at any
  // width) the tab is opened behind: what is in front stays, the focus stays, and
  // the tab is marked as opened by the agent, as is the button of a folded panel.
  // The mark goes when the tab is shown. With no such field in the way, the tab
  // comes forward. What the person opens always does.
  //
  // A hook that throws or rejects harms its own view alone. When mount or onShow
  // does, the tab says that it could not open and offers to try again; the rest
  // goes to the console.
  //
  // What the panel or the menu covers is inert: nothing is typed or sent there
  // unseen. An answer the chat waits for is announced in the panel's header.
  //
  // Beside this file: 44-panel-views.js runs the hooks, 44-panel-motion.js moves
  // the columns, 44-panel-cover.js minds what is covered, 44-panel-keys.js the keys.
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
      const menuMax = Math.min(RAIL_MAX, page - CHAT_MIN);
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
    const work = document.getElementById("work");
    const app = document.getElementById("app");
    const header = document.getElementById("chrome-inner");
    const root = document.documentElement;
    const overlay = document.getElementById("overlay");
    /** Without a page to stand in (a test of the shared code) only the state is kept. */
    const drawn = Boolean(work?.prepend && header?.prepend);

    /** @type {Map<string, any>} every view, by id, in the order they came */
    const specs = new Map();
    /** The tabs there are, in order. @type {string[]} */
    let tabs = [];
    /** Tabs that came by themselves, and those of them the person sent away. */
    const offered = new Set();
    const declined = new Set();
    /** Tabs the agent opened behind what the person was typing in, not seen yet. */
    const behind = new Set();
    /** What is to be on screen. Replaced whole: a newer one is a newer object. */
    let want = { on: false, id: "", args: /** @type {any} */ (undefined), restored: true, agent: false, jump: true };
    /** What the last view asked to be waited for when it went. @type {Promise<any> | null} */
    let leaving = null;
    /** Whether the panel has its room on screen. */
    let open = false;
    let full = false;
    let running = false;
    /** The panel's line is held by the pointer. */
    let dragged = false;
    /** Ends the wait for the movement: there is something newer to do. @type {(() => void) | null} */
    let nudge = null;
    /** @type {any} */ let scope = null;
    let project = "";
    let language = "";
    let width = 0;
    /**
     * What the person did before the project's own tabs had arrived, to be done
     * to those as well; null once they have.
     * @type {{opened: Set<string>, closed: Set<string>, picked: boolean, folded: boolean} | null}
     */
    let early = null;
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
    // Said aloud: the question itself is in the part that is covered.
    const news = UI.el("span", "pn-news");
    news.setAttribute("role", "status");
    const showMenu = tool("sidebar", "sh-menu", () => showRail(true));
    const showPanel = tool("sidebar", "sh-panel", () => toggle(true));

    if (drawn) {
      head.append(back, strip, add, UI.el("span", "pn-gap"), news, max, fold);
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
          hold(on) {
            dragged = on;
            views.move(on);
          },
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

    const motion = createPanelMotion({ box, app });
    const cover = createPanelCover({ box, app, overlay, button: showPanel, menu: () => page.fit === "single" && railShown() });
    const views = createPanelViews({
      specs,
      body: drawn ? body : null,
      retry(goal) {
        openTab(goal.id, goal.args);
        tabNode(goal.id)?.focus();
      },
    });

    /** @param {any} node @param {string} text */
    function name(node, text) {
      node.title = text;
      node.setAttribute("aria-label", text);
    }

    // ---- the tabs ------------------------------------------------------------

    const place = (id) => (PANEL_ORDER.includes(id) ? PANEL_ORDER.indexOf(id) : PANEL_ORDER.length);
    const ids = () => [...specs.keys()].sort((a, b) => place(a) - place(b));
    const fixed = () => ids().filter((id) => specs.get(id).fixed);
    const title = (id) => i18n(specs.get(id).titleKey);
    const tabNode = (id) => [...strip.children].find((n) => n.dataset.id === id)?.firstElementChild;

    function draw() {
      if (!drawn) return;
      UI.list(strip, tabs, (id) => id, makeTab, paintTab);
      add.hidden = !closed().length;
      const asked = cover.asks();
      back.lastElementChild.hidden = !asked;
      const words = i18n("chrome.view_chat") + (asked ? " " + i18n("rail.asks") : "");
      back.setAttribute("aria-label", words);
      const said = asked && cover.on() ? words : "";
      if (news.textContent !== said) news.textContent = said;
      name(showPanel, shortcuts.tip(i18n("panel.show"), "panel") + (behind.size ? " · " + i18n("panel.agent_opened") : ""));
      showPanel.dataset.news = String(behind.size > 0);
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
      const mark = views.tell(id, "badge") || null;
      const [word, badge] = [...pick.children].slice(-2);
      word.textContent = title(id);
      badge.textContent = mark ? mark.text : "";
      badge.hidden = !mark && !behind.has(id);
      badge.dataset.live = String(Boolean(mark?.live));
      badge.dataset.news = String(behind.has(id));
      pick.title = [title(id), mark?.label, behind.has(id) && i18n("panel.agent_opened")].filter(Boolean).join(" · ");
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
    const closed = () => ids().filter((id) => !tabs.includes(id));

    function openAddMenu() {
      if (addMenu) return addMenu.close();
      const menu = UI.el("div", "pn-menu");
      menu.setAttribute("role", "menu");
      for (const id of closed()) {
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

    /**
     * Whether the person is typing in what goes out of sight when `id` comes in
     * front. A field of unknown standing (a popup's) counts as one that goes.
     * @param {string} id
     */
    function wouldHideTyping(id) {
      const at = document.activeElement;
      if (!drawn || !isTextField(at) || at.closest(UI.MODAL)) return false;
      if (box.contains(at)) return current() !== id;
      if (app.contains(at)) return page.fit !== "wide";
      if (railColumn?.contains(at)) return page.fit === "single";
      return true;
    }

    /**
     * Show a view: its tab, in front, in an open panel. What the agent opens may
     * have to stay behind (see the top of this file).
     * @param {string} id @param {any} [args] @param {{agent?: boolean}} [by]
     */
    function openTab(id, args, { agent = false } = {}) {
      if (!specs.has(id)) return;
      caughtUp();
      if (!tabs.includes(id)) tabs.push(id);
      offered.delete(id);
      declined.delete(id);
      if (early) {
        early.opened.add(id);
        early.closed.delete(id);
      }
      if (agent && wouldHideTyping(id)) {
        behind.add(id);
        views.tell(id, "onBehind");
        draw();
        remember();
        return;
      }
      before = null;
      if (early) early.picked = early.folded = true;
      wish({ on: true, id, args, restored: false, agent, jump: false });
      if (!agent) takeFocus();
      remember();
    }

    /** Close a tab for good. @param {string} id */
    function closeTab(id) {
      caughtUp();
      const at = tabs.indexOf(id);
      if (at < 0 || specs.get(id).fixed) return;
      if (offered.delete(id)) declined.add(id);
      const held = drawn && strip.contains(document.activeElement);
      early?.opened.delete(id);
      early?.closed.add(id);
      drop(id);
      views.tell(id, "onClose");
      if (held) tabNode(want.id)?.focus();
      remember();
    }

    /** @param {string} id */
    function drop(id) {
      const at = tabs.indexOf(id);
      tabs = tabs.filter((t) => t !== id);
      behind.delete(id);
      if (want.id === id) wish({ ...want, id: tabs[Math.min(at, tabs.length) - 1] || tabs[0], args: undefined, restored: true, agent: false });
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
      // `on` is meant for what the person saw, whatever the window does next.
      const changes = on !== want.on;
      const wasWide = caughtUp();
      if (!changes) return;
      if (wasWide) keepBeside(on);
      if (early) early.folded = true;
      wish({ on, id: want.id, args: undefined, restored: false, agent: false, jump: false });
      if (on) takeFocus();
      remember();
    }

    /** The chat is wanted: whatever lies over it goes. */
    function showChat() {
      cover.back();
      caughtUp();
      if (page.fit === "single" && railShown()) showRail(false);
      if (page.fit === "wide") setFull(false);
      else toggle(false);
    }

    /** Over the chat, the panel covers what was pressed: the keys go on in it. */
    function takeFocus() {
      if (!drawn || page.fit === "wide" || box.contains(document.activeElement)) return;
      cover.keep();
      tabNode(want.id)?.focus({ preventScroll: true });
    }

    /** The panel over the whole of the chat, until told otherwise. @param {boolean} on */
    function setFull(on) {
      // Asked to be wider as the window stopped having room beside the chat: it
      // lies over the chat now, which is as wide as it gets.
      if (caughtUp() && on) return wish({ ...want, on: true, args: undefined, restored: true, agent: false, jump: true });
      if (full === (on && page.fit === "wide")) return;
      full = on && page.fit === "wide";
      layout();
    }

    // ---- from what is wanted to what is on screen ---------------------------------

    /** @param {typeof want} next */
    function wish(next) {
      want = next;
      if (next.on) behind.delete(next.id);
      if (drawn) cover.wanted(next.on);
      if (page.fit === "wide") wideOn = next.on;
      if (next.on && page.fit === "single") putMenuAway();
      if (!next.on) full = false;
      addMenu?.close();
      draw();
      void settle();
    }

    /** One at a time, and always towards the latest wish. */
    async function settle() {
      nudge?.();
      if (running) return;
      running = true;
      try {
        /** @type {any} */ let done = null;
        while (done !== want) {
          const goal = want;
          if (views.up() && (!goal.on || views.up() !== goal.id)) leaving = views.leave() || leaving;
          if (leaving) {
            const held = leaving;
            await Promise.race([held, new Promise((r) => setTimeout(r, PANEL_SLIDE))]);
            if (leaving === held) leaving = null;
            if (goal !== want || leaving) continue;
          }
          if (goal.on !== open) slide(goal);
          else if (goal.jump) motion.stop();
          if (!motion.active()) rest();
          if (goal.on && specs.has(goal.id)) views.enter(goal);
          if (views.moving() && motion.active()) {
            const whole = await Promise.race([motion.ended(), new Promise((r) => (nudge = () => r(false)))]);
            nudge = null;
            if (!whole) continue;
            motion.stop();
          }
          rest();
          done = goal;
        }
      } catch (err) {
        console.error("panel:", err);
        motion.stop();
        rest();
      } finally {
        running = false;
      }
    }

    // ---- movement ---------------------------------------------------------------------

    /** Nothing moves any more, unless the line is held. */
    function rest() {
      if (!dragged) views.move(false);
    }

    /** Give the panel its room or take it. @param {typeof want} goal */
    function slide(goal) {
      const seen = open;
      const talk = page.fit === "wide";
      const change = () => {
        open = goal.on;
        layout();
      };
      if (motion.glide(change, { still: !drawn || goal.jump, talk, panel: { on: goal.on, seen } })) views.move(true);
    }

    // ---- the columns ---------------------------------------------------------------------

    /**
     * The window has its new width before it says so. What is asked in between
     * is done to the window as it now is: found out later, the breakpoint it
     * crossed would undo it.
     * @returns {boolean} it was wide and no longer is
     */
    function caughtUp() {
      const inner = Number(window.innerWidth) || 0;
      const was = page.fit;
      if (!drawn || !inner || panelFit({ page: inner / rootZoom() }).fit === was) return false;
      layout();
      return was === "wide";
    }

    /**
     * What was chosen as the window stopped being wide is what it has when wide
     * again, and after a restart: remember() no longer sees a wide window.
     * @param {boolean} on
     */
    function keepBeside(on) {
      wideOn = on;
      if (scope && !early) scope.set("panel.open", on ? "1" : "0");
    }

    /** Measure the window and set the widths. Called whenever one of them may change. */
    function layout() {
      const inner = Number(window.innerWidth) || 0;
      const was = page.fit;
      const px = inner ? inner / rootZoom() : Infinity;
      // With room for one thing the menu is there or it is not: its strip alone
      // would fill the window and lead nowhere.
      const alone = panelFit({ page: px }).fit === "single";
      if (alone !== (was === "single")) applyRail(!alone && prefs.get("railCollapsed", "0") === "1");
      page = panelFit({ page: px, menu: railCollapsed() ? MENU_STRIP : railWidth(), want: width, open });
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
      if (cover.set((page.fit === "single" && railShown()) || (open && (page.fit !== "wide" || full)), open)) draw();
      if (was !== page.fit && project) refit(was);
    }

    /** The window crossed a breakpoint. @param {string} was */
    function refit(was) {
      if (page.fit !== "single") putMenuAway();
      // Over the chat it was opened for a moment; beside it, it is part of the
      // window and comes back as it was left there.
      const on = page.fit === "wide" ? wideOn || want.on : was === "wide" ? false : want.on;
      if (on !== want.on) wish({ ...want, on, args: undefined, restored: true, agent: false, jump: true });
    }

    /** @param {number} px 0 for the panel's own width */
    function setWidth(px) {
      width = px ? Math.max(PANEL_MIN, Math.round(px)) : 0;
      layout();
      scope?.set("panel.width", String(width));
    }

    /** The menu folds or comes back: the same movement, without the panel. @param {() => void} change */
    function menuMoves(change) {
      const both = () => {
        change();
        layout();
      };
      if (running) return both();
      if (!motion.glide(both, { still: !drawn || page.fit === "single", talk: true })) return rest();
      views.move(true);
      void motion.ended().then((whole) => {
        // Otherwise a newer movement has taken over, and it ends this one too.
        if (!whole || running) return;
        motion.stop();
        rest();
      });
    }

    // ---- what is remembered ------------------------------------------------------------------

    function remember() {
      // Written before the project's own have come, these would replace them.
      if (!scope || early) return;
      scope.set("panel.tabs", JSON.stringify(tabs.filter((id) => !specs.get(id).fixed && !offered.has(id))));
      scope.set("panel.current", want.id);
      // Over the chat it is open for a moment, not as a habit.
      if (page.fit === "wide") scope.set("panel.open", want.on ? "1" : "0");
    }

    /** Show what is remembered, with what the person has done meanwhile. */
    function restore() {
      let saved = [];
      try {
        const list = JSON.parse(scope.get("panel.tabs", "[]"));
        if (Array.isArray(list)) saved = list;
      } catch (e) {
        // Not a list: as if nothing were remembered.
      }
      const did = early || { opened: new Set(), closed: new Set(), picked: false, folded: false };
      const kept = [...saved.filter((id) => !did.closed.has(id)), ...did.opened, ...offered];
      tabs = [...fixed(), ...kept.filter((id, i) => specs.has(id) && !specs.get(id).fixed && kept.indexOf(id) === i)];
      width = Number(scope.get("panel.width", "0")) || 0;
      if (!did.folded) wideOn = scope.get("panel.open", "1") !== "0";
      const id = did.picked ? want.id : scope.get("panel.current", "");
      const on = did.folded ? want.on : page.fit === "wide" && wideOn;
      const next = { on, id: tabs.includes(id) ? id : tabs[0] || "", args: undefined, restored: true, agent: false, jump: true };
      layout();
      if (next.on !== want.on || next.id !== want.id || (next.on && views.up() !== next.id && !did.picked)) wish(next);
      else draw();
    }

    /** Nothing is remembered, or not known yet. */
    const blank = () => wish({ on: false, id: fixed()[0] || "", args: undefined, restored: true, agent: false, jump: true });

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
      behind.clear();
      before = null;
      full = false;
      if (views.up()) leaving = views.leave() || leaving;
      early = null;
      scope = project ? prefs.project(project) : null;
      if (!scope) return blank();
      early = { opened: new Set(), closed: new Set(), picked: false, folded: false };
      // Until the server has answered, only what this window remembers is shown:
      // the usual look would flash by and give way to the project's own.
      if (scope.get("panel.open", "")) restore();
      else blank();
      const asked = scope;
      void asked.ready.then(() => {
        if (scope !== asked || !early) return;
        restore();
        const did = early;
        early = null;
        if (did.folded || did.opened.size || did.closed.size) remember();
      });
    }

    function translate() {
      if (!drawn) return;
      box.setAttribute("aria-label", i18n("panel.aria"));
      strip.setAttribute("aria-label", i18n("panel.tabs_aria"));
      line.setAttribute("aria-label", i18n("panel.width"));
      name(add, i18n("panel.add"));
      name(fold, shortcuts.tip(i18n("panel.fold"), "panel"));
      name(showMenu, shortcuts.tip(i18n("rail.show"), "menu"));
      if (railFold) name(railFold, shortcuts.tip(i18n("rail.fold"), "menu"));
      back.children[1].textContent = i18n("chrome.view_chat");
      back.lastElementChild.textContent = i18n("rail.asks");
      views.translate();
      layout();
      draw();
    }

    // ---- keys -------------------------------------------------------------------------------------

    /** The terminal comes, or what was there before it. */
    function toggleTerminal() {
      const front = current();
      const wasWide = caughtUp();
      if (front !== "terminal") {
        const there = { on: want.on, id: want.id };
        openTab("terminal");
        before = there;
        return;
      }
      const id = before && tabs.includes(before.id) ? before.id : want.id;
      if (before?.on && id !== "terminal") {
        openTab(id);
        return;
      }
      if (early) early.folded = true;
      // Put away as it was seen: beside the chat, so it stays away there.
      if (wasWide) keepBeside(false);
      wish({ on: false, id, args: undefined, restored: false, agent: false, jump: false });
      remember();
    }

    createPanelKeys({
      ready: () => Boolean(drawn && project && !app.hidden),
      holdsEscape: () => Boolean(current() && views.tell(current(), "holdsEscape")),
      stepBack,
    });

    if (drawn) {
      window.addEventListener("resize", layout);
      if (typeof MutationObserver === "function") {
        // The page's zoom is a saved setting; no resize tells of it.
        new MutationObserver(layout).observe(root, { attributes: true, attributeFilter: ["data-scale"] });
        // Someone waits for an answer in the chat that the panel covers.
        if (overlay) new MutationObserver(draw).observe(overlay, { attributes: true, attributeFilter: ["class"] });
        // What is put into the chat while it is covered.
        new MutationObserver(() => cover.on() && layout()).observe(app, { childList: true });
      }
      layout();
      draw();
    }

    /** One step back towards the chat. @returns {boolean} whether there was one */
    function stepBack() {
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
      toggleTerminal,
      /** A shortcut is another one now: the buttons name it. */
      renamed: translate,
      /** Sliding or being dragged: what lies over the page keeps away. */
      moving: views.moving,
      /** The panel or the menu lies over the chat. */
      covers: cover.on,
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
