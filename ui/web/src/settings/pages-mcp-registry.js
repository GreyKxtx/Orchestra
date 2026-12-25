  // Integrations › Plugins, the public registry of MCP servers. The core asks it
  // for the text in the field, by a press alone. Everything in an answer was
  // written by strangers: it is put on the page as text, and what is added goes
  // through the page of an entry (stEntryView) like one that comes with the
  // program.

  /** The last question and its answer. */
  const stReg = { seq: 0, query: "", busy: false, result: null, error: "" };

  /** Why an entry cannot be added from here. @param {string} blocked */
  const stBlockedWords = (blocked) =>
    i18n("st.plug.reg.blocked." + (["arguments", "version", "characters", "unsafe"].includes(blocked) ? blocked : "package"));

  /** A server of the registry as an entry of the list. */
  function stFoundEntry(s) {
    const env = s.env || [];
    const runs = Boolean(s.url || (s.command || []).length);
    const blocked = s.blocked || (runs ? "" : "package");
    return {
      id: s.id,
      name: s.name,
      title: s.title,
      description: s.description,
      publisher: s.publisher,
      homepage: s.homepage,
      url: s.url,
      command: s.url ? undefined : stCommandLine(s.command),
      // A stranger chose the names: which variable goes there, the person types.
      foreign: true,
      bearer: s.bearer ? "token" : undefined,
      env: env.map((v) => v.name + "=" + (v.value || "")),
      keys: env.filter((v) => v.secret).map((v) => v.name),
      envRequired: env.length > 0,
      blocked,
      note: [
        i18n("st.plug.reg.note", { id: s.id, version: s.version || "" }),
        blocked ? "" : i18n("st.plug.reg.care"),
        (s.optional || []).length ? i18n("st.plug.reg.optional", { names: s.optional.join(", ") }) : "",
      ].filter(Boolean).join(" "),
    };
  }

  /** @param {any} msg */
  function stFoundInRegistry(msg) {
    if (msg.seq !== stReg.seq) return; // of an older question
    stReg.busy = false;
    stReg.result = msg.result || {};
    stPlug.update();
  }

  /** @returns {{update: (query: string) => void, focus: () => void}} */
  function stRegistryPart(host, openEntry) {
    const sect = stEl("section", "st-sect");
    sect.setAttribute("data-row", "registry");
    const label = stEl("label", "st-plug-field");
    const field = stEl("input", "st-input");
    field.type = "search";
    field.autocomplete = "off";
    field.maxLength = 100;
    field.value = stReg.query; // the page is drawn anew in another language
    field.setAttribute("data-registry-query", "");
    const line = stEl("span", "st-plug-line");
    const go = stButton(i18n("st.plug.reg.go"), ask);
    go.setAttribute("data-act", "searchRegistry");
    line.append(field, go);
    const name = stEl("span", "st-plug-line");
    name.append(stEl("span", "st-row-name", i18n("st.plug.reg.name")), stScope());
    label.append(name, stEl("span", "st-row-hint", i18n("st.plug.reg.hint")));
    label.setAttribute("for", (field.id = "st-registry-query"));
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    const cards = stEl("div", "st-plugs");
    const box = stEl("div", "st-plug-reg");
    box.append(label, line, status);
    sect.append(stEl("h2", "st-sect-title", i18n("st.plug.reg.title")), box, cards);
    host.appendChild(sect);
    field.addEventListener("keydown", (ev) => {
      if (ev.key !== "Enter") return;
      ev.preventDefault();
      ask();
    });

    function ask() {
      const query = field.value.trim();
      if (!query || (stReg.busy && query === stReg.query)) return;
      Object.assign(stReg, { seq: stReg.seq + 1, query, busy: true, result: null, error: "" });
      const seq = stReg.seq;
      stSend({ type: "searchRegistry", query, seq }, {
        status: stEl("div"), // said in the part's own words
        quiet: true,
        failed: (error) => {
          if (seq !== stReg.seq) return;
          Object.assign(stReg, { busy: false, error });
          stPlug.update();
        },
      });
      stPlug.update();
    }

    function card(s) {
      const node = stEl("div", "st-plug");
      node.setAttribute("data-row", "found:" + s.id);
      const open = stEl("button", "st-plug-open");
      open.type = "button";
      open.setAttribute("data-open-plugin", s.id);
      const text = stEl("span", "st-plug-text");
      const e = stFoundEntry(s);
      text.append(stEl("span", "st-row-name", stEntryTitle(e)), stEl("span", "st-row-hint", stEntryLine(e)), stEl("span", "st-row-hint st-mono", String(s.id)));
      if (e.blocked) text.appendChild(stEl("span", "st-plug-no", stBlockedWords(e.blocked)));
      open.append(stPluginIcon("", stEntryTitle(e)), text);
      open.addEventListener("click", () => openEntry(node.stEntry, open));
      const pip = stEl("span", "st-pip");
      const side = stEl("span", "st-plug-side");
      side.append(stScope(), pip);
      node.append(open, side);
      node.stRefresh = () => {
        const there = stServerOf(node.stEntry);
        const says = there && stServerSays(there);
        stPip(pip, says ? says.brief || says.word : "", says ? says.state : "");
      };
      return node;
    }

    let filter = "";
    return {
      focus: () => field.focus(),
      update(query) {
        // What was looked for in the list is there to be asked for, until
        // something else is typed here.
        if (query !== filter && field.value === filter) field.value = query;
        filter = query;
        const r = stReg.result || {};
        const servers = r.servers || [];
        if (stReg.busy) stSay(status, i18n("st.plug.reg.busy"), "busy");
        else if (stReg.error) stSay(status, i18n("st.plug.reg.failed", { detail: stReg.error }), "error");
        else if (r.problem) stSay(status, i18n("st.plug.reg.problem." + (["offline", "slow", "refused"].includes(r.problem) ? r.problem : "unreadable")), "error");
        else if (stReg.result && !servers.length) stSay(status, i18n("st.plug.reg.none", { q: stReg.query }));
        else stSay(status, r.more ? i18n("st.plug.reg.more") : "");
        stKeyed(cards, [...new Map(servers.map((s) => [s.id, s])).values()], (s) => s.id, card, (node, s) => {
          node.stEntry = stFoundEntry(s);
          node.stRefresh();
        });
      },
    };
  }
