  // Models › Providers: what the project talks to, its address and key, and
  // which of its models answers.

  /** A model's context, short: "128k ctx". @param {number=} n */
  function stContext(n) {
    if (!n || n <= 0) return "";
    const [unit, size] = n >= 1_000_000 ? ["M", 1_000_000] : n >= 1000 ? ["k", 1000] : ["", 1];
    const v = n / size;
    return (v >= 100 ? Math.round(v) : Math.round(v * 10) / 10) + unit + " ctx";
  }

  const stProviders = () => (st.catalog && st.catalog.providers) || [];
  const stActiveProvider = () => (st.catalog && (st.catalog.activeProvider || st.catalog.active_provider)) || "";
  const stActiveModel = () => (st.catalog && (st.catalog.activeModel || st.catalog.active_model)) || "";

  /**
   * The marks the shared set draws in colour on a tile: here the glyph alone, in
   * the colour of the text like the rest. A filter cannot take a tile away.
   */
  const ST_MARKS = {
    vllm: '<path d="M7 17 12 7l5 10h-2.2l-.8-1.6H10l-.8 1.6H7zm3.2-3.2h3.6L12 9.4 10.2 13.8z"/>',
    groq: '<path d="M8 8h8v2h-3v6h-2v-6H8V8z"/>',
    together: '<circle cx="9" cy="12" r="2.5"/><circle cx="15" cy="12" r="2.5"/>',
    moonshot: '<path d="M14 6a5.5 5.5 0 1 1-4.5 8.7A4.5 4.5 0 0 0 14 6z"/>',
    cerebras: '<path d="M7 8h10v2H7V8zm0 4h7v2H7v-2zm0 4h10v2H7v-2z"/>',
    fireworks:
      '<path d="M12 5l1 3 3 1-3 1-1 3-1-3-3-1 3-1 1-3zm-5 9 .8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2zm10 0 .8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2z"/>',
  };

  const stLogo = (key) => {
    const mark = ST_MARKS[String(key).toLowerCase()];
    return mark ? '<svg viewBox="4 4 16 16" fill="currentColor" aria-hidden="true">' + mark + "</svg>" : providerLogoHtml(key);
  };

  /** Set up by the person: it has its own card, and what is wrong with it shows. */
  const stConnected = (p) => Boolean(p.active || p.configured || p.api_key_set);

  /** @returns {[string, string]} the word and its colour */
  function stProviderState(p) {
    const lacks = p.needs_key && !p.api_key_set ? "set.badge.needs_key" : p.custom && !p.api_base ? "set.badge.needs_url" : "";
    // Nothing is wrong with a provider nobody set up: no colour, no dot.
    if (!stConnected(p)) return lacks ? [i18n(lacks), "plain"] : ["", ""];
    if (p.models_error) return [i18n("set.badge.error"), "error"];
    if (lacks) return [i18n(lacks), "warn"];
    // Green is a server's answer, not a form that is filled in.
    const heard = st.probed === "*" || st.probed === p.key;
    if (p.active) return [i18n("set.badge.active"), heard ? "ok" : ""];
    if (!heard) return [i18n("st.unchecked"), ""];
    if (p.ready && p.model_count > 0) return [i18n("set.badge.models_n", { n: p.model_count }), "ok"];
    return p.ready ? [i18n("set.badge.ready"), "ok"] : ["", ""];
  }

  /** One provider: a header that opens, and its form and models under it. */
  function stProviderItem(p) {
    const key = p.key;
    const item = stEl("div", "st-item");
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", key);
    const logo = stEl("span", "st-logo");
    logo.innerHTML = stLogo(key);
    const text = stEl("span", "st-item-text");
    text.append(stEl("span", "st-row-name"), stEl("span", "st-row-hint"));
    const pip = stEl("span", "st-pip");
    const chev = stEl("span", "st-ico st-chev");
    chev.innerHTML = orchIconMarkup("chevron-down", { size: "sm" });
    head.append(logo, text, stScope(), pip, chev);
    // A row for search: it has a name and a hint like any other.
    item.setAttribute("data-row", "provider:" + key);
    item.appendChild(head);

    const body = stEl("div", "st-item-body");
    body.hidden = true;
    item.appendChild(body);
    const now = () => stProviders().find((x) => x.key === key) || p;
    let filled = false;
    let refreshModels = () => {};

    function fill() {
      filled = true;
      const base = stSetting(body, {
        key: "apiBase:" + key,
        name: i18n("set.prov.api_base"),
        type: "text",
        placeholder: "http://127.0.0.1:8000/v1",
        read: () => now().api_base || "",
      });
      const secret = stSetting(body, {
        key: "apiKey:" + key,
        name: i18n("set.prov.api_key"),
        type: "password",
        read: () => "",
      });
      const show = stButton(i18n("set.prov.show"), () => {
        const hidden = secret.input.type === "password";
        secret.input.type = hidden ? "text" : "password";
        show.textContent = i18n(hidden ? "set.prov.hide" : "set.prov.show");
      });
      secret.control.appendChild(show);
      const form = () => ({
        provider: key,
        apiBase: st.drafts.get("apiBase:" + key) || "",
        apiKey: st.drafts.get("apiKey:" + key) || "",
      });
      const drafts = () => stDrafts("apiBase:" + key, "apiKey:" + key);
      // What the server said to the check: the core asks it before it answers.
      const checked = (keyKept) => {
        const cur = now();
        const answered = !cur.models_error && Boolean(cur.ready || cur.model_count > 0);
        const found = cur.models_error
          ? i18n("st.prov.check_failed", { detail: cur.models_error })
          : answered
            ? i18n("st.prov.check_ok", { n: cur.model_count || (cur.models || []).length })
            // Nothing was asked: there is not enough to ask with.
            : i18n("set.models.configure_first");
        // Only a key makes the check keep anything.
        const unsaved = !keyKept && st.drafts.has("apiBase:" + key);
        stSay(actions.status, found + (unsaved ? " " + i18n("st.prov.not_saved_yet") : ""), cur.models_error ? "error" : answered ? "ok" : "");
      };
      const actions = stActions(body);
      const test = stButton(i18n("st.prov.test"), () => {
        const sent = form();
        const forget = sent.apiKey ? drafts() : null;
        stSay(actions.status, i18n("st.prov.checking"), "busy");
        stSend({ type: "refreshModels", ...sent }, {
          button: test,
          status: actions.status,
          quiet: true,
          done: () => {
            if (forget) forget();
            checked(Boolean(sent.apiKey));
            stRender();
          },
        });
      });
      test.setAttribute("data-act", "refreshModels");
      const save = stButton(
        i18n("set.save"),
        () => stSend({ type: "saveModels", ...form() }, { button: save, status: actions.status, done: drafts() }),
        "primary"
      );
      save.setAttribute("data-act", "saveModels");
      actions.row.append(test, save);

      const models = stRow(body, {
        key: "model:" + key,
        name: i18n("set.prov.model"),
        hint: " ",
        wide: true,
      });
      const search = stEl("input", "st-input");
      search.type = "search";
      search.placeholder = i18n("model.search");
      search.setAttribute("aria-label", i18n("model.search"));
      const list = stEl("div", "st-picks");
      models.control.append(search, list);
      const use = (id) => {
        stSend(
          { type: "saveModels", ...form(), model: id },
          { status: models.status, done: drafts() }
        );
      };
      search.addEventListener("input", () => refreshModels());
      refreshModels = () => {
        const cur = now();
        const all = cur.models || [];
        const typed = String(search.value || "").trim();
        const shown = typed ? all.filter((m) => (m.id || "").toLowerCase().includes(typed.toLowerCase())) : all;
        models.hint.textContent = cur.models_error
          ? i18n("set.models.failed", { detail: cur.models_error })
          : !cur.ready
            ? i18n("set.models.configure_first")
            : !all.length
              ? i18n("set.models.none_returned")
              : i18n("set.models.count_from", { n: all.length, provider: cur.name || cur.key });
        // Some servers answer chat requests and list nothing: what is typed
        // can be used as the model's name.
        const items = shown.length || !typed || !cur.ready ? shown : [{ id: typed, typed: true }];
        stKeyed(
          list,
          items,
          (m) => (m.typed ? "typed:" : "model:") + m.id,
          (m) => {
            const b = stEl("button", "st-pick");
            b.type = "button";
            b.setAttribute("data-model", m.id);
            b.append(stEl("span", "st-mono", m.typed ? i18n("set.models.use_typed", { q: m.id }) : m.id), stEl("span", "st-meta"));
            b.addEventListener("click", () => use(m.id));
            return b;
          },
          (b, m) => {
            const active = cur.key === stActiveProvider() && m.id === stActiveModel();
            const context = stContext(m.context_tokens);
            b.setAttribute("aria-pressed", active ? "true" : "false");
            b.children[1].textContent = active
              ? context ? i18n("set.models.active_ctx", { ctx: context }) : i18n("set.models.active")
              : m.typed ? i18n("set.models.manual_badge") : context || m.owned_by || "";
          }
        );
        secret.input.placeholder = i18n(cur.api_key_set ? "st.prov.key_saved" : "set.prov.key_ph");
        secret.hint.hidden = false;
        secret.hint.textContent = i18n(
          cur.api_key_set ? "st.prov.key_saved_hint" : cur.needs_key ? "set.prov.key.required" : "set.prov.key.none"
        );
      };
    }

    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      if (!body.hidden) return;
      if (!filled) fill();
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      refreshModels();
    };
    body.stOpen = open;
    item.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stRefresh = (cur) => {
      text.children[0].textContent = cur.name || cur.key;
      text.children[1].textContent = i18n("set.prov.cat." + String(cur.category || "other").toLowerCase());
      stPip(pip, ...stProviderState(cur));
      pip.title = cur.models_error || "";
      if (filled) refreshModels();
    };
    return item;
  }

  const providersPage = {
    id: "providers",
    category: "models",
    title: "set.nav.providers",
    icon: "bolt",
    needs: ["runtime.list_providers"],
    on: {
      modelsBusy: (msg) => stSay(providersPage.busy, msg.busy ? i18n("set.models.loading") : "", "busy"),
    },
    build(host) {
      const actions = stActions(host);
      const refresh = stButton(i18n("set.refresh_models"), () =>
        stSend({ type: "refreshModels" }, { button: refresh, status: actions.status, quiet: true })
      );
      refresh.setAttribute("data-act", "refreshModels");
      stHeadTool(providersPage, refresh);
      providersPage.busy = actions.status;
      const configured = stCard(host, i18n("st.prov.connected"));
      const others = stCard(host, i18n("st.prov.available"));
      const empty = stEl("p", "st-why", i18n("set.prov.loading"));
      host.appendChild(empty);
      return () => {
        const all = stProviders();
        empty.hidden = all.length > 0;
        for (const [card, mine] of [[configured, true], [others, false]]) {
          const items = all.filter((p) => stConnected(p) === mine);
          card.parentNode.hidden = !items.length;
          stKeyed(card, items, (p) => p.key, (p) => {
            // It can have moved over from the other card; it keeps its node.
            const moved = [configured, others].flatMap((c) => Array.from(c.children)).find((n) => n.getAttribute("data-key") === p.key);
            return moved || stProviderItem(p);
          }, (node, p) => node.stRefresh(p));
        }
      };
    },
  };
