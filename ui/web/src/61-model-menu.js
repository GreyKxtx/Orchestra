  // One list with the models of every provider the project can reach: found by
  // name, by owner or by provider, the recent and the pinned ones first. It is
  // drawn from what 60-composer.js knows and drawn again when that changes.
  //
  // The core says little about a model: its id, its owner and how much it holds.
  // Nothing else is shown, and an empty place stays empty.
  //
  // Names of models and providers come from outside: they are only ever text.
  function createModelPicker() {
    const RECENT = 3;
    /** The project the list was opened for. */
    let subject = "";
    const search = UI.el("input", "mp-input");
    search.type = "text";
    search.autocomplete = "off";
    search.spellcheck = false;
    const list = UI.el("div", "mp-list");
    list.id = "mp-list";
    list.setAttribute("role", "listbox");
    for (const [name, value] of [["role", "combobox"], ["aria-expanded", "true"], ["aria-controls", "mp-list"], ["aria-autocomplete", "list"]]) {
      search.setAttribute(name, value);
    }
    const node = UI.el("div", "mp");
    const why = UI.el("p", "mp-why");
    const field = UI.el("label", "mp-search");
    field.innerHTML = orchIconMarkup("search", { size: "md" });
    field.append(search);
    const foot = UI.el("div", "mp-foot");
    node.append(why, field, list, foot);
    // A click in here is not one on the page: that closes every menu.
    node.addEventListener("click", (e) => e.stopPropagation());

    /** @type {{ close: () => void } | null} */
    let shown = null;
    /** Recent and pinned as they were at opening: a row does not change its
     * place under the pointer. @type {{ recent: ModelRef[], pinned: ModelRef[] }} */
    let first = { recent: [], pinned: [] };
    /** The row Enter picks. */
    let active = "";
    /** The rows as drawn, in order. @type {any[]} */
    let rows = [];

    const refKey = (provider, id) => provider + "\n" + id;

    // ---- what to show -------------------------------------------------------

    /**
     * Where a provider runs. Its address says; the core's category is asked
     * only when there is no address, because anyone can point a "local" server
     * at another machine.
     * @param {any} p @returns {"local" | "lan" | "cloud"}
     */
    function placeOf(p) {
      let host = "";
      try {
        host = new URL(p.api_base).hostname.replace(/^\[|\]$/g, "").toLowerCase();
      } catch (e) {
        return p.category === "Local" ? "local" : "cloud";
      }
      if (host === "localhost" || host.endsWith(".localhost") || host === "::1" || /^127\./.test(host)) return "local";
      const near = /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(host) || host.endsWith(".local") || !/[.:]/.test(host);
      return near ? "lan" : "cloud";
    }

    /** @param {string} trouble */
    function reasonFor(trouble) {
      if (/^\d+$/.test(trouble)) return i18n("mp.why.http", { code: trouble });
      return i18n("mp.why." + trouble);
    }

    /** Everything there is to draw, as flat rows with a key each. */
    function build() {
      const cat = modelsOf(currentProjectId);
      const words = search.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
      const hit = (...texts) => {
        const text = texts.join(" ").toLowerCase();
        return words.every((w) => text.includes(w));
      };
      // The chat's own or what this project's core said, never the composer
      // every project shares: one that has not answered has no model in use.
      const llm = chatModel.here();
      const model = llm?.model || "";
      // A provider's key in either case names it, as in the core.
      const named = (key) => cat.providers.find((c) => c.key === key)?.key ??
        cat.providers.find((c) => c.key.toLowerCase() === key.toLowerCase())?.key ?? key;
      const provider = named(llm?.provider || cat.active || "");
      const isNow = (p, id) => id === model && p.key === provider;
      const usable = cat.providers.filter(modelsAskable);
      const byKey = new Map(usable.map((p) => [p.key, p]));
      const found = new Map(usable.map((p) => [p.key, new Map((cat.known.get(p.key)?.models || []).map((m) => [m.id, m]))]));
      const out = [];
      const drawn = new Set();
      if (cat.failed) {
        out.push({ kind: "note", key: "f:", provider: null, text: i18n("mp." + cat.failed), asking: cat.reading, wait: false });
      }

      const row = (p, m, gone) => {
        drawn.add(refKey(p.key, m.id));
        return {
          kind: "model", key: "m:" + refKey(p.key, m.id), provider: p, model: m, gone,
          trouble: cat.trouble.get(p.key) || "", now: isNow(p, m.id),
        };
      };
      const section = (key, items) => {
        if (items.length) out.push({ kind: "head", key: "h:" + key, text: i18n("mp." + key) }, ...items);
      };
      /** A kept reference as a row; null when there is nothing to pick. The
       * model in use is in the list whatever its provider lists or lacks. */
      const refRow = ([key, id], keepGone) => {
        const inUse = key === provider && id === model;
        const p = byKey.get(key) ||
          (inUse ? cat.providers.find((c) => c.key === key) || { key, name: key || i18n("mp.unnamed") } : null);
        if (!p) return null;
        const m = found.get(p.key)?.get(id);
        // Its provider has answered, and it was not there.
        const gone = !inUse && !m && cat.known.has(key) && !cat.trouble.has(key);
        if (gone && !keepGone) return null;
        if (!hit(id, m ? m.owner : "", p.name)) return null;
        return row(p, m || { id, owner: "", window: 0 }, gone);
      };

      const kept = (refs) => refs.map(([k, id]) => [named(k), id]);
      const pins = kept(first.pinned);
      const pinned = new Set(pins.map(([k, id]) => refKey(k, id)));
      // The one in use is the most recent there is, kept among them or not.
      const now = model ? [[provider, model]] : [];
      const recent = [...now, ...kept(first.recent).filter(([k, id]) => k !== provider || id !== model)]
        .filter(([k, id]) => !pinned.has(refKey(k, id)));
      section("recent", recent.map((r) => refRow(r, false)).filter(Boolean).slice(0, RECENT));
      section("pinned", pins.map((r) => refRow(r, true)).filter(Boolean));

      for (const place of ["local", "lan", "cloud"]) {
        const items = [];
        for (const p of usable) {
          if (placeOf(p) !== place) continue;
          const models = [...found.get(p.key).values()];
          let any = false;
          for (const m of models) {
            if (!hit(m.id, m.owner, p.name)) continue;
            any = true;
            if (!drawn.has(refKey(p.key, m.id))) items.push(row(p, m, false));
          }
          const trouble = cat.trouble.get(p.key);
          const asking = cat.asking.has(p.key);
          if (!any && words.length && !hit(p.name)) continue;
          if (trouble) {
            const text = i18n(models.length ? "mp.kept" : "mp.trouble", { name: p.name, reason: reasonFor(trouble) });
            items.push({ kind: "note", key: "t:" + p.key, provider: p, text, asking, wait: false });
          } else if (!models.length) {
            // Not asked yet, asked now, or it answered and has none.
            const none = cat.known.has(p.key) && !asking;
            // Nobody is asking: the note above the list says why.
            if (!none && !asking && cat.failed) continue;
            const text = none ? i18n("mp.none_at", { name: p.name }) : `${p.name}: ${i18n("mp.checking")}`;
            items.push({ kind: "note", key: "t:" + p.key, provider: p, text, asking, wait: !none });
          }
        }
        section(place, items);
      }

      const off = cat.providers.filter((p) => !modelsAskable(p));
      const connect = (p) => ({ kind: "connect", key: "c:" + p.key, provider: p });
      const wanted = off.filter((p) => (words.length ? hit(p.name) : p.configured || p.active));
      const rest = words.length ? [] : off.filter((p) => !wanted.includes(p));
      const last = wanted.map(connect);
      if (rest.length) last.push({ kind: "more", key: "x:more", text: i18n("mp.more", { names: rest.map((p) => p.name).join(", ") }) });
      section("off", last);

      if (!out.length) {
        const text = words.length
          ? i18n("model.no_match", { q: search.value.trim() })
          : cat.reading || (!cat.providers.length && !cat.failed)
            ? i18n("mp.checking")
            : i18n("model.no_providers");
        out.push({ kind: "empty", key: "e", text });
      }
      return out;
    }

    // ---- drawing ------------------------------------------------------------

    /** @param {number} n */
    function windowText(n) {
      if (n >= 1e6) return (n / 1e6).toFixed(1).replace(/\.0$/, "") + "M";
      return n >= 1000 ? Math.round(n / 1000) + "K" : String(n);
    }

    /** @param {string} cls @param {string} text @param {() => void} run */
    function button(cls, text, run) {
      const b = UI.el("button", cls, text);
      b.type = "button";
      b.addEventListener("click", run);
      return b;
    }

    function make(item) {
      if (item.kind === "head" || item.kind === "empty") {
        const el = UI.el("div", "mp-" + item.kind);
        el.setAttribute("role", "presentation");
        return el;
      }
      if (item.kind === "note") {
        const el = UI.el("div", "mp-note");
        el.setAttribute("role", "presentation");
        const again = button("mp-link", "", () => {
          if (item.provider) void askModels(currentProjectId, item.provider.key);
          else void refreshModels(currentProjectId);
        });
        el.append(UI.el("span", "mp-note-text"), again);
        return el;
      }
      const el = UI.el("div", "mp-row");
      el.id = "mp-row-" + ++made;
      el.setAttribute("role", "option");
      if (item.kind !== "model") {
        el.append(UI.el("span", "mp-logo"), UI.el("span", "mp-name"), UI.el("span", "mp-off"), UI.el("span", "mp-act", i18n("mp.connect")));
        return el;
      }
      const name = UI.el("span", "mp-name");
      name.append(UI.el("span", "mp-id"), UI.el("span", "mp-check"));
      const pin = UI.el("button", "mp-pin");
      pin.type = "button";
      pin.tabIndex = -1;
      el.append(providerLogo(item.provider, "mp-logo"), name, UI.el("span", "mp-prov"), UI.el("span", "mp-side"), pin);
      return el;
    }
    let made = 0;

    const say = putText;
    /** What a provider lacks, where that is known. @param {any} p */
    const lacks = (p) => (p.needs_key && !p.api_key_set ? i18n("mp.no_key") : p.api_base ? "" : i18n("mp.no_address"));

    function update(el, item) {
      if (item.kind === "head" || item.kind === "empty") return say(el, item.text);
      if (item.kind === "note") {
        say(el.children[0], item.text);
        const again = el.children[1];
        again.hidden = item.wait;
        again.disabled = item.asking;
        say(again, i18n(item.asking ? "mp.checking" : "mp.retry"));
        return;
      }
      if (item.kind !== "model") {
        say(el.children[1], item.kind === "more" ? item.text : item.provider.name);
        say(el.children[2], item.kind === "more" ? "" : lacks(item.provider));
        el.title = item.kind === "more" ? item.text : "";
        say(el.children[3], i18n("mp.connect"));
        return;
      }
      const { model, provider } = item;
      const [, name, prov, side, pin] = el.children;
      el.dataset.now = String(item.now);
      el.dataset.trouble = String(Boolean(item.trouble));
      el.setAttribute("aria-disabled", String(Boolean(item.gone)));
      el.title = [model.owner, model.id].filter(Boolean).join(" · ") + (model.window ? "\n" + i18n("mp.window", { n: model.window.toLocaleString() }) : "");
      say(name.children[0], model.id);
      if (item.now !== Boolean(name.children[1].firstChild)) {
        name.children[1].innerHTML = item.now ? orchIconMarkup("check", { size: "sm" }) : "";
      }
      say(prov, provider.name);
      say(side, item.gone ? i18n("mp.gone") : item.trouble ? reasonFor(item.trouble) : model.window ? windowText(model.window) : "");
      const on = pins.has(refKey(provider.key, model.id));
      pin.hidden = !provider.key;
      if (pin.dataset.on !== String(on)) {
        pin.dataset.on = String(on);
        pin.innerHTML = orchIconMarkup("pin", { size: "sm" });
      }
      pin.setAttribute("aria-pressed", String(on));
      pin.title = i18n(on ? "mp.unpin" : "mp.pin", { model: model.id });
      pin.setAttribute("aria-label", pin.title);
    }
    let pins = new Set();
    let due = false;
    const FITS = 40;

    /** The row the pointer is on. @type {any} */
    let under = null;
    list.addEventListener("pointerover", (e) => { under = e.target.closest("[data-rail-key]"); });
    list.addEventListener("pointerleave", () => { under = null; });

    const nodeOf = (key) => Array.from(list.children).find((el) => el.dataset.railKey === key);
    const pickable = (item) => item.kind === "connect" || item.kind === "more" || (item.kind === "model" && !item.gone);

    /**
     * Draw again, and keep the row under the pointer where it is: an answer of
     * one provider must not put another model under a finger already pressing.
     * @param {boolean} [hold] @param {boolean} [whole] every row now, however many
     */
    function render(hold = true, whole = false) {
      if (!shown) return;
      const held = hold && (under && under.parentNode === list ? under : nodeOf(active));
      const stood = held ? held.offsetTop - list.scrollTop : 0;
      pins = new Set(modelRefs("pinned").map(([k, id]) => refKey(k, id)));
      rows = build();
      // Hundreds of new rows: what fits is painted first, the rest after it.
      if (!whole && rows.length > FITS && list.children.length <= FITS) {
        rows.length = FITS;
        setTimeout(() => render(true, true), 20);
      }
      UI.list(list, rows, (item) => item.key, make, update);
      if (held && held.parentNode === list && list.clientHeight) {
        list.style.paddingTop = list.style.paddingBottom = "";
        const want = held.offsetTop - stood;
        // Past either end the list is lengthened, until the next search.
        if (want < 0) list.style.paddingTop = -want + "px";
        else if (want > list.scrollHeight - list.clientHeight) {
          list.style.paddingBottom = want - (list.scrollHeight - list.clientHeight) + "px";
        }
        list.scrollTop = Math.max(want, 0);
      }
      if (!rows.some((r) => r.key === active && pickable(r))) {
        active = (rows.find((r) => r.now && !search.value) || rows.find(pickable) || { key: "" }).key;
      }
      mark(false);
      drawFoot();
    }

    /** Draw once more in the next frame: every provider's answer asks for it. */
    function again() {
      if (!shown || due) return;
      due = true;
      requestAnimationFrame(() => {
        due = false;
        render();
      });
    }

    /** Show which row the keyboard is on. @param {boolean} reveal */
    function mark(reveal) {
      const before = list.querySelector(".mp-row[data-active]");
      const el = active ? nodeOf(active) : null;
      if (before && before !== el) {
        before.removeAttribute("data-active");
        before.setAttribute("aria-selected", "false");
        const pin = before.querySelector(".mp-pin");
        if (pin) pin.tabIndex = -1;
      }
      if (!el) return search.removeAttribute("aria-activedescendant");
      el.setAttribute("data-active", "");
      el.setAttribute("aria-selected", "true");
      search.setAttribute("aria-activedescendant", el.id);
      // The pin of that row is the next stop of Tab.
      const pin = el.querySelector(".mp-pin");
      if (pin) pin.tabIndex = 0;
      if (reveal) el.scrollIntoView?.({ block: "nearest" });
    }

    const reasoning = reasoningSwitch();
    const effort = effortSwitch();
    const footNote = UI.el("p", "mp-foot-note");
    // The project's model is changed by a line of its own, never by a pick.
    const forProject = button("mp-link", "", () => {
      const now = chatModel.here();
      if (now?.model) void applyModel(now.model, now.provider);
    });
    const follow = button("mp-link", "", () => chatModel.pick({ provider: "", model: "" }));
    const providers = button("mp-link", "", () => openProviders());
    foot.append(reasoning, effort, footNote, forProject, follow, providers);

    function drawFoot() {
      const now = chatModel.here();
      const own = chatModel.hasOwn(currentProjectId);
      reasoning.redraw(now, own);
      effort.redraw();
      say(footNote, [busy ? i18n("mp.busy") : "", i18n(own ? "mp.this_chat" : "mp.saved")].filter(Boolean).join(" "));
      const differs = Boolean(own && now?.own && !now.same);
      forProject.hidden = !differs || !now.model;
      follow.hidden = !(own && now?.own);
      foot.classList.toggle("has-own", !follow.hidden);
      say(forProject, i18n("mp.for_project"));
      say(follow, i18n("mp.follow_project"));
      say(providers, i18n("mp.providers"));
    }

    // ---- what the person does ------------------------------------------------

    /** @param {string} [provider] the one to open at */
    function openProviders(provider) {
      close();
      showRailSettings(true, "models", provider);
    }

    /** @param {string} key */
    function pick(key) {
      const item = rows.find((r) => r.key === key);
      if (!item || !pickable(item)) return;
      // The rows are one project's; another may have come on screen since.
      if (subject !== currentProjectId) return close();
      if (item.kind !== "model") return openProviders(item.provider?.key);
      close();
      // The one in use is picked again to have its provider asked anew.
      if (!item.now || chatModel.isReplaced() || haltHere()) chooseModel(item.model.id, item.provider.key);
      document.getElementById("input")?.focus();
    }

    /** @param {number} by */
    function step(by) {
      const can = rows.filter(pickable);
      if (!can.length) return;
      const at = can.findIndex((r) => r.key === active);
      const to = Math.abs(by) === 1 ? (at + by + can.length) % can.length : Math.max(0, Math.min(can.length - 1, at + by));
      active = can[to].key;
      mark(true);
    }

    list.addEventListener("click", (e) => {
      const el = e.target.closest(".mp-row");
      const item = el && rows.find((r) => r.key === el.dataset.railKey);
      if (!item) return;
      if (e.target.closest(".mp-pin")) {
        const ref = /** @type {ModelRef} */ ([item.provider.key, item.model.id]);
        void setModelRef("pinned", ref, !pins.has(refKey(...ref)));
        return;
      }
      pick(item.key);
    });
    search.addEventListener("input", () => {
      active = "";
      list.style.paddingTop = list.style.paddingBottom = "";
      list.scrollTop = 0;
      render(false);
    });
    node.addEventListener("keydown", (e) => {
      const by = { ArrowDown: 1, ArrowUp: -1, PageDown: 10, PageUp: -10 }[e.key];
      // The pin and the footer keep their own keys.
      if (by && !e.altKey && !foot.contains(e.target)) {
        e.preventDefault();
        search.focus();
        step(by);
      } else if (e.key === "Enter" && e.target === search && !e.isComposing) {
        e.preventDefault();
        // Still held from the press that opened the list.
        if (!e.repeat) pick(active);
      }
    });

    function close() {
      shown?.close();
    }

    return {
      node,
      isOpen: () => Boolean(shown),
      close,
      redraw: again,
      /** @param {string} projectId */
      reread(projectId) {
        if (shown && subject === projectId) void refreshModels(projectId);
      },
      /** @param {any} anchor @param {string} [reason] why it opened by itself */
      open(anchor, reason) {
        search.value = "";
        search.placeholder = i18n("mp.search");
        search.setAttribute("aria-label", search.placeholder);
        list.setAttribute("aria-label", i18n("model.menu_title"));
        why.hidden = !reason;
        why.textContent = reason || "";
        list.style.paddingTop = list.style.paddingBottom = "";
        // The rows are kept between openings; the pointer is not on one yet.
        under = null;
        first = { recent: modelRefs("recent"), pinned: modelRefs("pinned") };
        active = "";
        subject = currentProjectId;
        // The button may be hidden: then it has closed before this returns.
        let gone = false;
        const popup = UI.popup(anchor, node, { align: "end", onClose: () => { gone = true; shown = null; } });
        if (gone) return;
        shown = popup;
        list.scrollTop = 0;
        render(false);
        mark(true);
        search.focus();
        void refreshModels(currentProjectId);
      },
    };
  }

  /** Set only what differs: what is drawn again stays as it is under a press.
   * @param {any} el @param {string} text */
  function putText(el, text) {
    if (el.textContent !== text) el.textContent = text;
  }

  /**
   * A provider's logo, or its first letter where the client has none.
   * @param {any} provider @param {string} cls
   */
  function providerLogo(provider, cls) {
    const key = String((provider && provider.key) || "").toLowerCase();
    const file = key && providerIconFile(key);
    if (!file) {
      const letter = UI.el("span", cls + " mp-letter", String((provider && (provider.name || provider.key)) || "?").slice(0, 1).toUpperCase());
      letter.setAttribute("aria-hidden", "true");
      return letter;
    }
    const img = UI.el("img", cls + (MONO_ICON_FILES.has(file) ? " is-mono" : ""));
    img.alt = "";
    img.src = "provider-icons/" + file + ".svg";
    return img;
  }

  /** The chat's own effort. A model known to have none says so in its place. */
  function reasoningSwitch() {
    const node = UI.el("div", "mp-effort");
    const caption = UI.el("span", "mp-effort-name");
    const group = UI.el("div", "mp-seg");
    group.setAttribute("role", "group");
    const without = UI.el("span", "mp-effort-name");
    node.append(caption, group, without);
    for (const [id] of REASONING) {
      const b = UI.el("button", "mp-seg-item");
      b.type = "button";
      b.dataset.reasoning = id;
      b.addEventListener("click", () => chatModel.pick({ effort: id }));
      group.append(b);
    }
    node.redraw = (now, able) => {
      node.hidden = !able || !now;
      if (node.hidden) return;
      const none = now.reasoning === false;
      putText(caption, i18n("reasoning.head"));
      group.setAttribute("aria-label", caption.textContent);
      group.hidden = caption.hidden = none;
      without.hidden = !none;
      putText(without, none ? i18n("reasoning.none", { model: now.model }) : "");
      const at = REASONING_BETWEEN[now.effort] || now.effort;
      REASONING.forEach(([id, key], i) => {
        const b = group.children[i];
        putText(b, i18n(key));
        b.title = id ? "" : i18n("reasoning.project_hint");
        b.disabled = none;
        b.setAttribute("aria-pressed", String(at === id));
      });
    };
    return node;
  }

  /** How thoroughly a turn is worked through, as one switch: the same setting for
   * the models' menu and the roles'. */
  function effortSwitch() {
    const node = UI.el("div", "mp-effort");
    const caption = UI.el("span", "mp-effort-name");
    const group = UI.el("div", "mp-seg");
    group.setAttribute("role", "group");
    node.append(caption, group);
    for (const e of EFFORTS) {
      const b = UI.el("button", "mp-seg-item");
      b.type = "button";
      b.dataset.effort = e.id;
      b.addEventListener("click", () => chooseEffort(e.id));
      group.append(b);
    }
    node.redraw = () => {
      putText(caption, i18n("effort.head"));
      group.setAttribute("aria-label", caption.textContent);
      EFFORTS.forEach((e, i) => {
        const b = group.children[i];
        putText(b, i18n(e.labelKey));
        b.setAttribute("aria-pressed", String(effortId === e.id));
      });
    };
    return node;
  }
