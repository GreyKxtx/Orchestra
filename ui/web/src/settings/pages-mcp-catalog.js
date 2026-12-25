  // Integrations › Plugins, what can be added: the list that comes with the
  // program, in groups, and the page of one entry. A card only shows; the one
  // way to a start is stAddServer, and it is pressed under the words that say
  // what will run.

  const ST_PLUGIN_GROUPS = ["popular", "dev", "data", "web", "docs", "design", "watch"];
  /** How many cards a group shows until its head is pressed. */
  const ST_GROUP_SHOWS = 6;

  const stCatalogue = () => ((st.state && st.state.mcpCatalog && st.state.mcpCatalog.entries) || []).filter((e) => e.name || e.id);
  const stEntryId = (e) => String(e.id || e.name);
  const stEntryName = (e) => String(e.name || e.id);
  const stEntryTitle = (e) => String(e.title || e.name || e.id);

  /** What an entry says in the window's language: a text or a list of them. */
  function stInLanguage(said) {
    if (!said || typeof said !== "object" || Array.isArray(said)) return said;
    return said[currentUiLang()] || said.en;
  }
  const stEntryLine = (e) => String(stInLanguage(e.descriptions) || e.description || "");

  /** The words an entry is found by: in every language it has, whatever the window speaks. */
  function stEntryWords(e) {
    const texts = (v) => (v && typeof v === "object" ? Object.values(v).map(texts).join(" ") : String(v || ""));
    return texts([e.name, e.title, e.id, e.publisher, e.description, e.descriptions, e.can]).toLowerCase();
  }

  /**
   * What a command runs, without its version and its arguments: the package for
   * npx and uv, the whole line for anything else.
   */
  function stRunsWhat(command) {
    const words = Array.isArray(command) ? command : String(command || "").trim().split(/\s+/);
    const program = String(words[0] || "").replace(/^.*[\\/]/, "").replace(/\.(exe|cmd)$/i, "").toLowerCase();
    if (!["npx", "uvx", "uv"].includes(program)) return words.join(" ");
    const from = words.findIndex((w) => /^--(from|with)$/.test(w));
    const at = from > 0 ? words[from + 1] : words.slice(1).find((w) => w !== "run" && !w.startsWith("-"));
    return (program === "npx" ? "npm:" : "py:") + String(at || "").replace(/(.)@[^/]*$/, "$1");
  }
  const stSameAddress = (a, b) => String(a || "").replace(/\/+$/, "") === String(b || "").replace(/\/+$/, "");

  /** Whether a server of the project is this entry: by what it runs, not by its name. */
  function stIsEntry(s, e) {
    if (e.url) return Boolean(s.url) && stSameAddress(s.url, e.url);
    return Boolean((s.command || []).length && e.command) && stRunsWhat(s.command) === stRunsWhat(e.command);
  }
  const stServerOf = (e) => stServers().find((s) => stIsEntry(s, e));
  const stEntryOf = (s) => stCatalogue().find((e) => stIsEntry(s, e));

  /** A name no server of the project has yet. */
  function stFreeName(name) {
    if (!stServer(name)) return name;
    let n = 2;
    while (stServer(name + "-" + n)) n++;
    return name + "-" + n;
  }

  /** Why a server cannot be added under a name, or "". */
  function stBadServerName(name) {
    if (!name) return i18n("st.plug.name_missing");
    if (name.includes(":")) return i18n("st.plug.name_colon");
    return stServer(name) ? i18n("st.plug.name_taken", { name }) : "";
  }

  /**
   * Why a text is not the name of an environment variable, or "". A key pasted
   * in its place would be written into the project's file for anyone to read.
   */
  function stBadVariable(text) {
    if (!text) return i18n("st.plug.var_missing");
    // The marks of a key: how the known ones begin, a part no word is as long
    // as, or small letters in one piece, which a short key has and hardly a name.
    const known = /^(gh[pousr]_|github_pat_|(sk|pk|rk)(-|_live_|_test_)|AKIA|AIza)/.test(text);
    const piece = /^[A-Za-z][A-Za-z0-9]*$/.test(text) && /[a-z]/.test(text);
    if (known || piece || text.split("_").some((part) => part.length >= 20 || (part.length >= 16 && /\d/.test(part)))) return i18n("st.plug.var_key");
    return /^[A-Za-z_][A-Za-z0-9_]*$/.test(text) ? "" : i18n("st.plug.var_form");
  }

  /** The drawing of an entry in one colour, or the first letter of its name. */
  function stPluginIcon(mark, title) {
    const tile = stEl("span", "st-plug-ico");
    tile.setAttribute("aria-hidden", "true");
    const [kind, name] = String(mark || "").split(":");
    if (kind === "mark" && Object.hasOwn(ST_PLUGIN_MARKS, name)) {
      tile.innerHTML = `<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="${ST_PLUGIN_MARKS[name]}"/></svg>`;
    } else if (kind === "icon" && /^[a-z-]+$/.test(name || "")) {
      tile.innerHTML = orchIconMarkup(name, { size: 18 });
    }
    if (!tile.children.length) tile.textContent = (String(title || "").match(/[\p{L}\p{N}]/u) || ["·"])[0].toUpperCase();
    return tile;
  }

  /** What an entry has to be told before it can be added. */
  const stAsksFirst = (e) => Boolean(e.envRequired || e.bearer || e.oauth || (e.env || []).length);

  /**
   * Save a server and ask it at once whether it starts.
   * @param {Record<string, unknown>} server @param {{status: any, button?: any, done?: () => void, failed?: () => void}} o
   */
  function stAddServer(server, o) {
    if (!stTrusted()) return stSay(o.status, i18n("st.plug.untrusted"), "error");
    stSay(o.status, i18n("st.plug.adding"), "busy");
    stSend(
      { type: "upsertMCP", allowed_tools: "", call_timeout_s: 0, disabled: false, ...server },
      {
        status: o.status,
        button: o.button,
        quiet: true,
        refused: "st.plug.not_added",
        done: () => {
          stSay(o.status, "");
          if (o.done) o.done();
          stCheckServer(String(server.name));
        },
        failed: o.failed,
      }
    );
  }

  /** What an entry is saved as. @param {Record<string, string>} env @param {string=} bearer */
  const stEntryServer = (e, name, env, bearer) =>
    e.url
      ? { name, url: e.url, bearer_token_env: bearer || undefined, oauth: e.oauth || undefined, env }
      : { name, command: String(e.command || ""), env };

  /** What will run here, or whom it talks to: the same words in place and on the entry's page. */
  function stWhatRuns(e) {
    const node = stEl("div", "st-runs");
    node.append(stEl("span", "", i18n(e.url ? "st.plug.talks_to" : "st.plug.will_run")), stEl("code", "st-runs-line", e.url || e.command));
    return node;
  }

  /** The page of one entry. @returns {{node: any, update: () => void, focus: () => void}} */
  function stEntryView(e) {
    const node = stEl("div", "st-plug-view");
    const head = stEl("div", "st-plug-top");
    const names = stEl("div", "st-plug-names");
    const title = stEl("h2", "", stEntryTitle(e));
    title.setAttribute("tabindex", "-1");
    names.append(title, stEl("p", "st-row-hint", stEntryLine(e)));
    head.append(stPluginIcon(e.mark, stEntryTitle(e)), names);
    node.appendChild(head);

    const by = stEl("div", "st-plug-by");
    if (e.publisher) by.appendChild(stEl("span", "", i18n("st.plug.by", { name: e.publisher })));
    if (/^https?:\/\//i.test(String(e.homepage || ""))) {
      const home = stButton(i18n("st.plug.home", { host: e.homepage.split("/")[2] }), () => vscode.postMessage({ type: "openExternal", url: e.homepage }), "quiet");
      home.title = e.homepage;
      home.setAttribute("data-act", "openExternal");
      by.appendChild(home);
    }
    node.appendChild(by);

    /** A titled part of the page. */
    const part = (label) => {
      const box = stEl("section", "st-plug-part");
      box.appendChild(stEl("h3", "", label));
      node.appendChild(box);
      return box;
    };
    const can = stInLanguage(e.can);
    if (Array.isArray(can) && can.length) {
      const list = stEl("ul", "st-plug-can");
      for (const line of can) list.appendChild(stEl("li", "", String(line)));
      part(i18n("st.plug.can")).appendChild(list);
    }

    const runs = part(i18n("st.plug.how"));
    if (e.blocked) runs.appendChild(stEl("p", "st-row-hint", stBlockedWords(e.blocked)));
    else runs.appendChild(stWhatRuns(e));
    const program = String(e.command || "").split(/\s+/)[0];
    const hints = e.blocked ? [stInLanguage(e.note)] : [
      i18n(e.url ? "st.plug.remote_hint" : "st.plug.local_hint"),
      program === "npx" ? i18n("st.plug.needs_node") : /^uvx?$/.test(program) ? i18n("st.plug.needs_uv") : "",
      i18n("st.plug.asked"),
      String(stInLanguage(e.note) || ""),
    ];
    for (const hint of hints.filter(Boolean)) runs.appendChild(stEl("p", "st-row-hint", hint));

    // ---- what it has to be told ----
    const form = stEl("div", "st-plug-form");
    node.appendChild(form);
    const fields = [];
    function field(label, hint, o) {
      const box = stEl("label", "st-plug-field");
      const input = stEl("input", "st-input" + (o.mono ? " st-mono" : ""));
      input.type = "text";
      input.autocomplete = "off";
      input.spellcheck = false;
      input.placeholder = o.placeholder || "";
      input.value = o.value || "";
      input.setAttribute(o.attr, o.name);
      const why = stEl("span", "st-plug-bad");
      why.setAttribute("role", "status");
      const line = stEl("span", "st-plug-line");
      line.appendChild(input);
      box.append(stEl("span", "", label), line, stEl("span", "st-row-hint", hint), why);
      form.appendChild(box);
      const f = {
        name: o.name,
        kind: o.kind,
        input,
        box,
        bad: () => o.bad(input.value.trim()),
        value: () => input.value.trim(),
        /** An empty field says nothing: the button that waits is enough. */
        show: () => (why.textContent = input.value.trim() ? f.bad() : ""),
      };
      input.addEventListener("input", () => update());
      if (o.usual) {
        const usual = stButton(i18n("st.plug.var_usual", { name: o.usual }), () => {
          input.value = o.usual;
          update();
          input.focus();
        }, "quiet");
        usual.setAttribute("data-plugin-usual", o.usual);
        line.appendChild(usual);
      }
      fields.push(f);
      return f;
    }
    const keys = e.keys || [];
    const variable = (name, kind) =>
      field(kind === "bearer" && e.foreign ? i18n("st.plug.bearer") : i18n("st.plug.var", { name }), i18n("st.plug.var_hint"), {
        attr: "data-plugin-key", name, kind, usual: e.foreign ? "" : name, mono: true, placeholder: i18n("st.plug.var_ph"), bad: stBadVariable,
      });
    if (e.bearer) variable(e.bearer, "bearer");
    for (const line of e.env || []) {
      const [name, ...rest] = String(line).split("=");
      if (keys.includes(name)) variable(name, "key");
      else {
        field(name, i18n("st.plug.setting_hint"), {
          attr: "data-plugin-setting", name, kind: "setting", value: rest.join("="), mono: true,
          bad: (v) => (v ? "" : i18n("st.plug.setting_missing")),
        });
      }
    }
    const taken = Boolean(stServer(stEntryName(e)) && !stServerOf(e));
    const called = field(i18n("set.mcp.name"), taken ? i18n("st.plug.taken_hint", { name: stEntryName(e) }) : "", {
      attr: "data-plugin-name", name: "", kind: "name", value: stFreeName(stEntryName(e)), bad: stBadServerName,
    });
    called.box.hidden = !taken;

    if (e.oauth) form.appendChild(stEl("p", "st-row-hint", i18n("st.plug.sign_in")));

    const actions = stActions(node);
    const add = stButton(i18n("st.plug.add_this"), () => {
      if (!ready() || sending) return;
      const env = {};
      for (const f of fields) {
        if (f.kind === "key") env[f.name] = "${" + f.value() + "}";
        if (f.kind === "setting") env[f.name] = f.value();
      }
      const bearer = fields.find((f) => f.kind === "bearer");
      sending = true;
      stAddServer(stEntryServer(e, called.value(), env, bearer && bearer.value()), {
        status: actions.status,
        failed: () => {
          sending = false;
          update();
        },
      });
      update();
      title.focus(); // the button is about to go
    }, "primary");
    add.setAttribute("data-act", "addPlugin");
    let sending = false;
    const ready = () => !e.blocked && stTrusted() && !stServerOf(e) && fields.every((f) => !f.bad());

    // ---- once it is there ----
    const have = stEl("div", "st-plug-have");
    const pip = stEl("span", "st-pip");
    const why = stEl("div", "st-plug-why");
    const check = stButton(i18n("st.mcp.check"), () => stCheckServer((stServerOf(e) || {}).name), "");
    check.setAttribute("data-act", "checkPlugin");
    const show = stButton(i18n("st.plug.to_server"), () => stGoServer((stServerOf(e) || {}).name), "quiet");
    have.append(pip, check, show);
    actions.row.append(have, add);
    node.insertBefore(why, actions.row);

    function update() {
      const s = stServerOf(e);
      const says = s ? stServerSays(s) : null;
      form.hidden = Boolean(s) || Boolean(e.blocked);
      have.hidden = !s;
      add.hidden = Boolean(s) || Boolean(e.blocked);
      if (says) stPip(pip, says.word, says.state);
      stTrouble(why, s, says);
      check.disabled = !stTrusted() || Boolean(s && s.disabled);
      add.disabled = sending || !ready();
      for (const f of fields) f.show();
    }
    update();
    return { node, update, focus: () => title.focus() };
  }

  /** The groups of cards. @returns {{update: (words: string[]) => number}} how many are shown */
  function stPluginGroups(host, openEntry, clearSearch) {
    const box = stEl("div", "st-groups");
    host.appendChild(box);

    function card(e) {
      const id = stEntryId(e);
      const node = stEl("div", "st-plug");
      node.setAttribute("data-row", "catalog:" + id);
      node.stOpen = clearSearch;
      const open = stEl("button", "st-plug-open");
      open.type = "button";
      open.setAttribute("data-open-plugin", id);
      const text = stEl("span", "st-plug-text");
      text.append(stEl("span", "st-row-name", stEntryTitle(e)), stEl("span", "st-row-hint", stEntryLine(e)));
      open.append(stPluginIcon(e.mark, stEntryTitle(e)), text);
      open.addEventListener("click", () => openEntry(node.stEntry, open));
      const pip = stEl("span", "st-pip");
      const status = stEl("div", "st-status");
      status.setAttribute("role", "status");
      status.hidden = true;
      const ask = stEl("div", "st-ask");
      ask.hidden = true;
      const plus = stIconButton("plus", i18n("st.plug.add_named", { name: stEntryTitle(e) }), () => {
        const it = node.stEntry;
        if (stAsksFirst(it) || stServer(stEntryName(it)) || !stTrusted()) return openEntry(it, open);
        stSay(status, "");
        stAsk(ask, stWhatRuns(it), i18n("st.plug.add"), plus, () => {
          stAddServer(stEntryServer(it, stEntryName(it), {}), { status, button: plus });
          open.focus(); // the + is about to go
        });
      });
      plus.setAttribute("data-install", id);
      const side = stEl("span", "st-plug-side");
      side.append(stScope(), pip, plus);
      node.append(open, side, ask, status);
      node.stRefresh = () => {
        const s = stServerOf(node.stEntry);
        plus.hidden = Boolean(s);
        if (s) {
          const says = stServerSays(s);
          stPip(pip, says.brief || says.word, says.state);
        } else stPip(pip, "", "");
      };
      return node;
    }

    function group(id) {
      const sect = stEl("section", "st-sect");
      sect.stOpen = clearSearch;
      const title = stEl("h2", "st-sect-title");
      const cards = stEl("div", "st-plugs");
      const more = stEl("div", "st-plugs");
      more.id = "st-more-" + id;
      sect.append(title, cards, more);
      const word = i18n("st.plug.group." + id);
      let head = null;
      const whole = () => stPlug.whole.has(id);
      more.stOpen = () => {
        stPlug.whole.add(id);
        stPlug.update();
      };
      sect.stFill = (entries, searched) => {
        // A head with nothing more to show is a title, not a button.
        const long = entries.length > ST_GROUP_SHOWS;
        if (Boolean(head) !== long || !title.childNodes.length) {
          title.textContent = "";
          head = null;
          if (long) {
            head = stEl("button", "st-group-head", word);
            head.type = "button";
            head.setAttribute("data-group", id);
            head.setAttribute("aria-controls", more.id);
            const chev = stEl("span", "st-ico st-chev");
            chev.innerHTML = orchIconMarkup("chevron-right", { size: "sm" });
            head.appendChild(chev);
            head.addEventListener("click", () => {
              if (!stPlug.whole.delete(id)) stPlug.whole.add(id);
              stPlug.update();
            });
            title.appendChild(head);
          } else title.textContent = word;
        }
        const put = (host, list) =>
          stKeyed(host, list, stEntryId, card, (node, e) => {
            node.stEntry = e;
            node.hidden = !searched(e);
            node.stRefresh();
          });
        put(cards, entries.slice(0, ST_GROUP_SHOWS));
        put(more, entries.slice(ST_GROUP_SHOWS));
      };
      sect.stShow = (searching) => {
        const found = [...cards.children, ...more.children].filter((n) => !n.hidden).length;
        more.hidden = !(searching || whole()) || !more.children.length;
        if (head) head.setAttribute("aria-expanded", more.hidden ? "false" : "true");
        sect.hidden = !found;
        return found;
      };
      return sect;
    }

    return {
      update(words) {
        const entries = stCatalogue();
        const groupOf = (e) => (ST_PLUGIN_GROUPS.includes(e.group) ? e.group : ST_PLUGIN_GROUPS[0]);
        const texts = new Map(entries.map((e) => [e, words.length ? stEntryWords(e) : ""]));
        let found = 0;
        stKeyed(box, ST_PLUGIN_GROUPS, (id) => id, group, (node, id) => {
          node.stFill(entries.filter((e) => groupOf(e) === id), (e) => words.every((w) => texts.get(e).includes(w)));
          found += node.stShow(words.length > 0);
        });
        return found;
      },
    };
  }
