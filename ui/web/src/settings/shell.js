  // The settings window: the state the pages read, the save and its answer, the
  // categories, the search, Escape, and which page is open and where it was
  // scrolled. What the pages are is list.js; a page is one file (pages-*.js).

  const st = {
    /** The core's settings, as SettingsHost sends them. @type {any} */
    state: null,
    /** @type {any} */
    catalog: null,
    /** What the page around says of the built-in browser (pages-browser.js). @type {any} */
    browser: null,
    /** What it says of the application's own settings (pages-general.js and its kin). @type {any} */
    app: null,
    /** What the parent knows: the project, the turn, the trust, what this core lacks. @type {any} */
    host: { project: true, missing: [], trust: null, turnRunning: false },
    workspace: { name: "", path: "" },
    drafts: new Map(),
    /** "" for no server asked yet, "*" for all, or one provider's key. */
    probed: "",
    fields: new Map(),
    /** rid -> what waits for the answer */
    pending: new Map(),
    seq: 0,
    pages: [],
    current: "",
    query: "",
    /** Open questions and lists, the last opened on top: what Escape closes first. */
    closers: [],
    /** A navigation asked for before its page could be shown. */
    wanted: "",
    /** A provider to open, asked for before its row was there. */
    provider: "",
  };

  /** The names other parts of the app use for a page. */
  const ST_ALIASES = { models: "providers", agent: "agents", tools: "plugins", mcp: "plugins", skills: "plugins" };

  /** @param {string} id */
  const stNode = (id) => document.getElementById(id);

  /**
   * Send what the core has to do, and say in `status` how it went.
   * @param {Record<string, unknown>} message
   * @param {{status?: any, button?: any, done?: () => void, failed?: (error: string) => void, quiet?: boolean, refused?: string}=} o
   *   refused: the words for a failure, when "not saved" is not what happened.
   */
  function stSend(message, o = {}) {
    const rid = ++st.seq;
    st.pending.set(rid, o);
    if (o.status && !o.quiet) stSay(o.status, i18n("st.saving"), "busy");
    if (o.button) o.button.disabled = true;
    vscode.postMessage({ ...message, rid });
    return rid;
  }

  /** @param {any} msg */
  function stSettled(msg) {
    const o = st.pending.get(msg.rid);
    if (!o) return;
    st.pending.delete(msg.rid);
    if (o.button) o.button.disabled = false;
    if (msg.ok) {
      if (o.status && !o.quiet) stSay(o.status, i18n(msg.turnRunning ? "st.saved_next_turn" : "st.saved"), "ok");
      if (o.done) o.done();
    } else {
      if (o.status) stSay(o.status, i18n(o.refused || "st.not_saved", { detail: msg.error || "" }), "error");
      else stToast(String(msg.error || ""), "error");
      if (o.failed) o.failed(msg.error || "");
    }
  }

  /** @param {string} text @param {string=} kind */
  function stToast(text, kind) {
    if (!text) return;
    const host = stNode("st-toasts");
    for (const t of Array.from(host.children)) if (t.getAttribute("data-msg") === text) t.remove();
    while (host.children.length >= 3) host.children[0].remove();
    const t = stEl("div", "st-toast st-" + (kind || "info"));
    t.setAttribute("data-msg", text);
    const close = stButton("×", () => t.remove(), "quiet");
    close.setAttribute("aria-label", i18n("set.toast.close"));
    t.append(stEl("span", "", text), close);
    host.appendChild(t);
    setTimeout(() => t.remove(), 9000);
  }

  function stNotice(text) {
    const n = stNode("st-notice");
    n.textContent = text || "";
    n.hidden = !text;
  }

  // ---- what Escape closes ------------------------------------------------

  /**
   * For what is laid over a page: a question, a list to pick from. A form that
   * is open is part of its page.
   * @param {() => void} close @param {any} node what Escape would take away
   * @returns {() => void} takes it off the list
   */
  function stCloser(close, node) {
    const entry = { close, node };
    st.closers.push(entry);
    return () => {
      const at = st.closers.indexOf(entry);
      if (at >= 0) st.closers.splice(at, 1);
    };
  }

  function stEscape() {
    // Only what can be seen: not a list left open on a page that was left.
    for (let i = st.closers.length - 1; i >= 0; i--) {
      if (stOnScreen(st.closers[i].node)) return st.closers.splice(i, 1)[0].close();
    }
    if (st.query) return stSearch("");
    vscode.postMessage({ type: "backToChat" });
  }

  // ---- pages --------------------------------------------------------------

  /**
   * A page about the application: built once the page around the frame has said
   * how things stand (st.app).
   * @param {any} page `rows` puts its rows into the page and returns what draws them anew
   */
  function stAppPage(page) {
    return {
      scope: "app",
      ...page,
      build(host) {
        let update = null;
        return () => {
          if (!st.app) return;
          if (!update) update = page.rows(host) || (() => {});
          update();
        };
      },
    };
  }

  /** One of the application's settings, kept as soon as it is changed. */
  const stAppSetting = (card, key, o) =>
    stSetting(card, { key: "app:" + key, scope: "app", save: (value) => ({ type: "app", act: "set", key, value }), ...o });

  /** A page this core has every method of. */
  const stShown = (page) => !(page.needs || []).some((m) => st.host.missing.includes(m));

  /** Built once per language and project; hidden, not dropped, on leaving. */
  function stBuild() {
    const host = stNode("st-pages");
    host.textContent = "";
    st.fields.clear();
    st.closers.length = 0;
    for (const page of st.pages) {
      const scroll = stEl("div", "st-scroll");
      scroll.setAttribute("data-page", page.id);
      scroll.hidden = true;
      const box = stEl("div", "st-page");
      const head = stEl("header", "st-head");
      head.appendChild(stEl("h1", "", i18n(page.title)));
      page.said = stEl("span", "st-head-scope");
      head.appendChild(page.said);
      const reload = stButton(i18n("set.reload_all"), () => vscode.postMessage({ type: "reload" }), "quiet");
      reload.setAttribute("data-act", "reload");
      if (page.scope !== "app") head.appendChild(reload);
      // A fieldset: without a project, or before its core has answered, every
      // control of the page is off at once.
      const body = stEl("fieldset", "st-fields");
      const why = stEl("p", "st-why");
      why.hidden = true;
      box.append(head, why, body);
      scroll.appendChild(box);
      host.appendChild(scroll);
      scroll.addEventListener("scroll", () => (page.at = scroll.scrollTop));
      page.scroll = scroll;
      page.box = box;
      page.head = head;
      page.tools = [];
      page.off = false;
      page.body = body;
      page.why = why;
      page.update = page.build(body) || (() => {});
    }
    stRender();
  }

  /** Everything on screen, from the state as it is now. */
  function stRender() {
    for (const page of st.pages) {
      if (!page.body) continue;
      const project = page.scope !== "app";
      const why = !project ? "" : !st.host.project ? i18n("st.no_project") : !st.state ? i18n("st.waiting") : "";
      page.body.disabled = Boolean(why);
      // The buttons in the head are outside the fieldset.
      if (page.off !== Boolean(why)) for (const b of page.tools) b.disabled = Boolean(why);
      page.off = Boolean(why);
      // Without a project there is nothing to show: the reason stands alone.
      page.body.hidden = project && !st.host.project;
      page.why.textContent = why;
      page.why.hidden = !why;
      page.update();
      stScopeOf(page);
    }
    for (const field of st.fields.values()) field.refresh();
    stNav();
    const shown = st.pages.filter(stShown);
    const wanted = st.wanted && shown.find((p) => p.id === st.wanted);
    if (wanted) {
      st.wanted = "";
      stOpen(wanted.id);
    } else {
      stOpen(shown.some((p) => p.id === st.current) ? st.current : (shown[0] || {}).id);
    }
    if (st.query) stSearch(st.query);
    stGoProvider();
  }

  /** A button of a page, in line with its heading. */
  function stHeadTool(page, button) {
    const reload = page.head.querySelector('[data-act="reload"]');
    page.head.insertBefore(button, reload);
    page.tools.push(button);
  }

  /** When every row of a page belongs to one place, its head says it for them. */
  function stScopeOf(page) {
    const tags = Array.from(page.box.querySelectorAll(".st-scope"));
    // The project may have been named since its rows were drawn.
    for (const t of tags) t.textContent = stScopeWord(t.getAttribute("data-scope"));
    // Of a page in tabs the open one counts: the other's rows are not on screen.
    const shown = page.part ? tags.filter((t) => page.part().contains(t)) : tags;
    const found = new Set(shown.map((t) => t.getAttribute("data-scope")));
    const one = found.size === 1 ? [...found][0] : page.scope === "app" ? "app" : "";
    page.box.classList.toggle("st-one-scope", Boolean(one));
    const away = page.scope !== "app" && !st.host.project;
    page.said.textContent = !one || away ? "" : stScopeWord(one);
  }

  /**
   * The titled sections of the open page, under it in the menu. A list that
   * still says the same is left alone, with the focus that may be on it.
   */
  function stSections() {
    const nav = stNode("st-nav");
    const old = nav.querySelector(".st-sects");
    const page = st.pages.find((p) => p.id === st.current);
    const item = page && page.body && nav.querySelector(`[data-go="${page.id}"]`);
    const titles = item ? Array.from(page.body.querySelectorAll(".st-sect-title")).filter(stOnScreen) : [];
    const sig = titles.length < 2 ? "" : JSON.stringify([page.id, titles.map((t) => t.textContent)]);
    if (old && old.getAttribute("data-sig") === sig) return;
    const at = old ? Array.from(old.children).indexOf(document.activeElement) : -1;
    if (old) old.remove();
    if (!sig) return;
    const list = stEl("div", "st-sects");
    list.setAttribute("data-sig", sig);
    titles.forEach((_, i) => {
      const b = stEl("button", "st-nav-item", titles[i].textContent);
      b.type = "button";
      b.setAttribute("data-sect", "");
      b.addEventListener("click", () => {
        const title = Array.from(page.body.querySelectorAll(".st-sect-title")).filter(stOnScreen)[i];
        if (!title) return;
        title.setAttribute("tabindex", "-1");
        title.scrollIntoView({ block: "start" });
        title.focus();
      });
      list.appendChild(b);
    });
    item.parentNode.appendChild(list);
    if (at >= 0 && list.children[at]) list.children[at].focus();
  }

  function stNav() {
    const nav = stNode("st-nav");
    const groups = [];
    for (const page of st.pages.filter(stShown)) {
      let g = groups.find((x) => x.id === page.category);
      if (!g) groups.push((g = { id: page.category, pages: [] }));
      g.pages.push(page);
    }
    stKeyed(
      nav,
      groups,
      (g) => g.id,
      (g) => {
        const node = stEl("div", "st-group");
        node.append(stEl("div", "st-cap"), stEl("div", "st-group-pages"));
        return node;
      },
      (node, g) => {
        node.children[0].textContent = i18n("st.group." + g.id);
        stKeyed(
          node.children[1],
          g.pages,
          (p) => p.id,
          (p) => {
            // The button, and room under it for the page's sections.
            const entry = stEl("div", "st-nav-entry");
            const b = stEl("button", "st-nav-item");
            b.type = "button";
            b.setAttribute("data-go", p.id);
            const ico = stEl("span", "st-ico");
            ico.innerHTML = orchIconMarkup(p.icon, { size: "sm" });
            b.append(ico, stEl("span", "st-nav-label"));
            b.addEventListener("click", () => {
              stSearch("");
              stOpen(p.id);
            });
            entry.appendChild(b);
            return entry;
          },
          (entry, p) => {
            const b = entry.children[0];
            b.children[1].textContent = i18n(p.title);
            b.title = i18n(p.title);
            b.setAttribute("aria-current", p.id === st.current ? "page" : "false");
          }
        );
      }
    );
  }

  /** @param {string} id */
  function stOpen(id) {
    const page = st.pages.find((p) => p.id === id);
    if (!page || !page.scroll) return;
    const moved = st.current !== id;
    st.current = id;
    for (const p of st.pages) if (p.scroll) p.scroll.hidden = p !== page || Boolean(st.query);
    if (moved) page.scroll.scrollTop = page.at || 0;
    stNode("st-nav")
      .querySelectorAll("[data-go]")
      .forEach((b) => b.setAttribute("aria-current", b.getAttribute("data-go") === id ? "page" : "false"));
    // In a narrow window the pages are one line that scrolls: keep the open one on it.
    const item = moved && stNode("st-nav").querySelector('[aria-current="page"]');
    if (item && item.scrollIntoView) item.scrollIntoView({ block: "nearest", inline: "nearest" });
    stSections();
  }

  /** @param {string} name a page's id, or an older name of it */
  function stNavigate(name) {
    const id = ST_ALIASES[name] || name;
    const page = st.pages.find((p) => p.id === id);
    if (!page) return;
    if (page.goTab) page.goTab(name);
    stSearch("");
    if (page.scroll && stShown(page)) stOpen(id);
    else st.wanted = id;
  }

  /**
   * Open the provider asked for, once there are rows to find it among. The key
   * is compared with the rows' own, never put into a selector; one that no row
   * has leaves the person at the section.
   */
  function stGoProvider() {
    if (!st.provider || !stProviders().length) return;
    const wanted = "provider:" + st.provider;
    const page = st.pages.find((p) => p.id === "providers");
    if (!page || !page.body || !stShown(page)) return;
    st.provider = "";
    const row = Array.from(page.body.querySelectorAll("[data-row]")).find((n) => n.getAttribute("data-row") === wanted);
    if (!row) return;
    row.stOpen();
    stGoTo(page.id, row);
  }

  // ---- search -------------------------------------------------------------

  /** By name, hint, page and category, in the language on screen. */
  function stFind(query) {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    const found = [];
    for (const page of st.pages.filter((p) => stShown(p) && (st.host.project || p.scope === "app"))) {
      const where = i18n("st.group." + page.category) + " › " + i18n(page.title);
      for (const row of page.body.querySelectorAll("[data-row]")) {
        const name = row.querySelector(".st-row-name");
        if (!name) continue;
        const hint = row.querySelector(".st-row-hint");
        const text = [name.textContent, hint ? hint.textContent : "", where].join(" ").toLowerCase();
        if (words.every((w) => text.includes(w))) found.push({ page, row, name: name.textContent, where });
      }
    }
    return found;
  }

  function stSearch(query) {
    st.query = query;
    const input = stNode("st-search");
    if (input.value !== query) input.value = query;
    const results = stNode("st-results");
    results.textContent = "";
    results.hidden = !query;
    for (const p of st.pages) if (p.scroll) p.scroll.hidden = Boolean(query) || p.id !== st.current;
    // The sections are of a page on screen; results stand in its place.
    stSections();
    if (!query) return;
    const box = stEl("div", "st-page");
    const found = stFind(query);
    if (!found.length) box.appendChild(stEl("p", "st-why", i18n("st.search_none", { q: query })));
    else {
      const card = stEl("div", "st-card");
      for (const hit of found) {
        const b = stEl("button", "st-result");
        b.type = "button";
        b.append(stEl("span", "st-row-name", hit.name), stEl("span", "st-row-hint", hit.where));
        b.addEventListener("click", () => stGoTo(hit.page.id, hit.row));
        card.appendChild(b);
      }
      box.appendChild(card);
    }
    results.appendChild(box);
  }

  /** Open a page at one of its rows. */
  function stGoTo(pageId, row) {
    stSearch("");
    stOpen(pageId);
    for (let n = row; n; n = n.parentNode) if (n.hidden && n.stOpen) n.stOpen();
    row.scrollIntoView({ block: "center" });
    row.classList.add("st-found");
    setTimeout(() => row.classList.remove("st-found"), 1600);
    // A field, or the row itself: never a button, which the key that brought the
    // person here could press.
    const field = Array.from(row.querySelectorAll("input, select, textarea")).find(stOnScreen);
    if (!field) row.setAttribute("tabindex", "-1");
    (field || row).focus();
  }

  // ---- the parent's messages ----------------------------------------------

  function stLanguage() {
    const raw = typeof window !== "undefined" ? window.__ORCH_LANG : "";
    setUiLang(typeof raw === "string" ? raw : "");
    applyStaticI18n();
  }

  /** @param {any} msg */
  function stReceive(msg) {
    switch (msg.type) {
      case "state":
        st.state = msg;
        st.catalog = msg.providerCatalog || st.catalog;
        if (msg.providerCatalog) st.probed = "";
        // What was sent gives way to the core's word once its save is answered.
        for (const f of st.fields.values()) if (f.settled) f.sent = f.settled = undefined;
        stNotice("");
        stRender();
        return;
      case "providerCatalog":
        st.catalog = msg.catalog || st.catalog;
        // Whose servers have answered; the catalogue of a state asked none.
        st.probed = msg.probeKey || "*";
        stRender();
        return;
      case "host":
        st.host = { ...st.host, ...msg.host };
        stRender();
        return;
      case "browserState":
        st.browser = msg.browser;
        for (const f of st.fields.values()) if (f.settled && f.key.startsWith("browser:")) f.sent = f.settled = undefined;
        stRender();
        return;
      case "appState":
        st.app = msg.app;
        for (const f of st.fields.values()) if (f.settled && f.key.startsWith("app:")) f.sent = f.settled = undefined;
        stRender();
        return;
      case "settled":
        stSettled(msg);
        return;
      case "error":
        stNotice(String(msg.message || ""));
        return;
      case "toast":
        // A save says how it went in its own row, and a server why it is down.
        if (msg.key === "set.note.mcp_warnings") return;
        if (msg.kind === "info" || msg.kind === "error") stToast(msg.key ? i18n(msg.key, msg.params) : String(msg.message || ""), msg.kind);
        return;
      case "navigate":
        st.provider = typeof msg.provider === "string" ? msg.provider : "";
        stNavigate(String(msg.section || ""));
        stGoProvider();
        return;
      case "opened": {
        const page = st.pages.find((p) => p.id === st.current);
        // Just brought to a row: the focus and the scroll are where they belong.
        if (page && page.scroll && page.scroll.querySelector(".st-found")) return;
        if (page && page.scroll) page.scroll.scrollTop = page.at || 0;
        const item = stNode("st-nav").querySelector(`[data-go="${st.current}"]`);
        if (item) item.focus();
        return;
      }
      case "openExternalFromFrame":
        if (/^https?:\/\//i.test(String(msg.url))) window.open(msg.url, "_blank", "noopener,noreferrer");
        return;
      case "workspace": {
        // Every project page is one project's: what was typed for another one
        // must not be saved into this one.
        const path = String(msg.path || "");
        const other = st.workspace.path && path !== st.workspace.path;
        st.workspace = { name: String(msg.name || ""), path };
        const name = stNode("st-ws-name");
        name.textContent = st.workspace.name || "—";
        name.title = path;
        // The heads name the project; the first one comes after they are drawn.
        for (const page of st.pages) if (page.box) stScopeOf(page);
        if (other) {
          st.drafts.clear();
          st.pending.clear();
          st.state = null;
          st.catalog = null;
          st.probed = "";
          st.host = { ...st.host, project: true, missing: [], trust: null };
          stNotice("");
          stBuild();
        }
        return;
      }
      case "theme":
        stSetTheme(msg.theme);
        return;
      case "scale":
        stSetScale(msg.scale);
        return;
      case "language":
        window.__ORCH_LANG = typeof msg.lang === "string" ? msg.lang : "";
        stLanguage();
        stBuild();
        return;
      case "indexBusy":
      case "indexActionResult":
      case "modelsBusy":
      case "mcpTestResult":
      case "mcpSignIn":
      case "mcpSearchResult":
        for (const page of st.pages) if (page.on && page.on[msg.type]) page.on[msg.type](msg);
        return;
    }
  }

  /** @param {any[]} pages */
  function stStart(pages) {
    st.pages = pages;
    st.current = pages[0].id;
    window.addEventListener("message", (event) => {
      // Only the page around the frame: it is the one that speaks for the core.
      if (!event || event.source !== window.parent || event.origin !== window.location.origin) return;
      const msg = event && event.data;
      if (msg && typeof msg === "object") stReceive(msg);
    });
    stNode("st-search-ico").innerHTML = orchIconMarkup("search", { size: "sm" });
    const search = stNode("st-search");
    search.addEventListener("input", () => stSearch(search.value));
    search.addEventListener("keydown", (ev) => {
      if (ev.key !== "Enter") return;
      // The focus moves below; the press must not follow it.
      ev.preventDefault();
      const first = stNode("st-results").querySelector(".st-result");
      if (first) first.click();
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape" || ev.isComposing) return;
      ev.preventDefault();
      stEscape();
    });
    stLanguage();
    stBuild();
    // Held by theme-boot.js until the page speaks the chosen language.
    document.documentElement.removeAttribute("data-untranslated");
    vscode.postMessage({ type: "ready" });
  }
