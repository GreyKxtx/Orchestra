  // Integrations › MCP servers: the project's servers, and the form of one.
  // The catalogue under them is pages-mcp-catalog.js.

  const stServers = () => (st.state && st.state.mcp && st.state.mcp.servers) || [];
  const stServer = (name) => stServers().find((s) => String(s.name || "").toLowerCase() === String(name || "").toLowerCase());

  /** The command as it is typed: a word with a space in it is in quotes. */
  const stCommandLine = (command) =>
    (command || []).map((w) => (/\s|^$/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(" ");

  /** NAME=value lines, as the catalogue and an older core write them. */
  const stEnvLines = (lines) =>
    Object.fromEntries(
      lines
        .filter((line) => line.trim())
        .map((line) => {
          const eq = line.indexOf("=");
          return eq < 0 ? [line, ""] : [line.slice(0, eq), line.slice(eq + 1)];
        })
    );

  /** The variables as the editor holds them: one text a draft can be kept in. */
  const stEnvText = (env) => JSON.stringify(typeof env === "string" ? stEnvLines(env.split("\n")) : env || {});

  /** The variables as they are sent: a name loses its outer spaces, a value nothing. */
  const stEnvNamed = (env) => Object.fromEntries(Object.entries(env).map(([name, value]) => [name.trim(), value]));

  /**
   * The variables as a row each, the value covered until it is asked for. A
   * value that was not typed over goes back exactly as it came, whatever a
   * field would make of it; one of several lines is edited in a text area.
   * `changed` is told of a removed row, which no typing announces.
   * @param {() => void} changed
   */
  function stEnvEditor(changed) {
    const node = stEl("div", "st-env");
    const rows = stEl("div", "st-env-rows");
    const valueOf = (row) => (row.stRaw === null ? row.stValue.value : row.stRaw);
    const read = () =>
      JSON.stringify(
        Object.fromEntries(
          Array.from(rows.children)
            .map((row) => [nameOf(row), valueOf(row)])
            .filter(([name, value]) => name || value)
        )
      );

    const nameOf = (row) => (row.stRaw === null || row.stTyped ? row.stName.value : row.stKey);
    /** Says at its row every name that is there already: one value would be lost. */
    function repeated() {
      const seen = new Set();
      let found = false;
      for (const row of rows.children) {
        const name = nameOf(row).trim();
        const again = Boolean(name) && seen.has(name);
        row.stWhy.textContent = again ? i18n("st.mcp.env_twice", { name }) : "";
        row.stWhy.hidden = !again;
        seen.add(name);
        found = found || again;
      }
      return found;
    }
    const recheck = () => {
      if (Array.from(rows.children).some((row) => !row.stWhy.hidden)) repeated();
    };

    function line(name, value) {
      const row = stEl("div", "st-env-row");
      const field = (tag, type, text, attr, label) => {
        const input = stEl(tag, "st-input st-mono");
        if (type) input.type = type;
        input.value = text;
        input.autocomplete = "off";
        input.spellcheck = false;
        input.setAttribute(attr, "");
        input.setAttribute("aria-label", label);
        return input;
      };
      const lines = () => String(valueOf(row)).split("\n").length;
      const several = String(value).includes("\n");
      row.stKey = name;
      row.stTyped = false;
      row.stRaw = value;
      row.stName = field("input", "text", name, "data-env-name", i18n("st.mcp.env_name"));
      row.stName.addEventListener("input", () => {
        row.stTyped = true;
        recheck();
      });
      row.stWhy = stEl("p", "st-why st-env-why");
      row.stWhy.setAttribute("data-env-why", "");
      row.stWhy.setAttribute("role", "alert");
      row.stWhy.hidden = true;
      row.stValue = several
        ? field("textarea", "", value, "data-env-value", i18n("st.mcp.env_value"))
        : field("input", "password", value, "data-env-value", i18n("st.mcp.env_value"));
      row.stValue.addEventListener("input", () => (row.stRaw = null));
      // Several lines have no covered field of their own: a line stands for them.
      let cover = null;
      const count = () => (cover.textContent = "•••••• · " + i18n("st.mcp.env_lines", { n: lines() }));
      if (several) {
        row.stValue.rows = 4;
        row.stValue.hidden = true;
        cover = stEl("span", "st-env-cover");
        count();
      }
      const show = stButton(i18n("set.prov.show"), () => {
        let covered;
        if (cover) {
          covered = row.stValue.hidden;
          row.stValue.hidden = !covered;
          cover.hidden = covered;
          count();
        } else {
          covered = row.stValue.type === "password";
          row.stValue.type = covered ? "text" : "password";
        }
        show.textContent = i18n(covered ? "set.prov.hide" : "set.prov.show");
      }, "quiet");
      show.setAttribute("data-env-show", "");
      const remove = stButton(i18n("st.mcp.env_remove"), () => {
        const at = Array.from(rows.children).indexOf(row);
        row.remove();
        recheck();
        changed();
        // A field, never a button: the key that removed this can still be down.
        // With none left an empty row stands in; it is not part of the value.
        (rows.children[at] || rows.children[at - 1] || line("", "")).stName.focus();
      }, "quiet");
      remove.setAttribute("data-env-remove", "");
      row.append(row.stName, row.stValue);
      if (cover) row.append(cover);
      row.append(show, remove, row.stWhy);
      rows.appendChild(row);
      return row;
    }

    const add = stButton(i18n("st.mcp.env_add"), () => line("", "").stName.focus(), "quiet");
    add.setAttribute("data-env-add", "");
    node.append(rows, add);
    Object.defineProperty(node, "value", {
      get: read,
      set: (text) => {
        if (text === read()) return;
        rows.textContent = "";
        for (const [name, value] of Object.entries(JSON.parse(text || "{}"))) line(name, String(value));
      },
    });
    node.stRepeated = repeated;
    node.focus = () => {
      const first = rows.children[0];
      (first ? (first.stValue.hidden ? first.stName : first.stValue) : add).focus();
    };
    return node;
  }

  /** Whether an allow-list lets a tool through: names, or patterns with * and ?. */
  function stToolAllowed(allowed, name) {
    return allowed.some((p) => {
      const re = p.replace(/[.+^${}()|\\]/g, "\\$&").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]");
      try {
        return p === name || new RegExp(`^${re}$`).test(name);
      } catch {
        return false; // an unfinished [
      }
    });
  }

  function stMcpStatus(s) {
    if (s.disabled) return [i18n("set.mcp.off"), ""];
    if (s.status === "error") return [i18n("set.mcp.error"), "error"];
    const n = Number(s.tool_count) || 0;
    if (s.status === "running" || n > 0) return [i18n(n === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n }), "ok"];
    if (s.status === "stopped") return [i18n("set.mcp.stopped"), "warn"];
    return [s.status || i18n("set.mcp.installed"), ""];
  }

  /**
   * One server, or the form of a new one (name ""): the source, and a switch
   * per tool it offers.
   */
  function stServerForm(body, name) {
    const id = name || "+new";
    const now = () => stServer(name) || { name: "", command: [], env: {}, allowed_tools: [] };
    stSetting(body, { key: "mcpName:" + id, name: i18n("set.mcp.name"), type: "text", placeholder: "filesystem", read: () => now().name });
    const url = now().url;
    if (url) stRow(body, { key: "mcpUrl:" + id, name: i18n("set.mcp.address"), hint: url });
    const command = stSetting(body, { key: "mcpCommand:" + id, name: i18n("set.mcp.command"), type: "text",
      placeholder: "npx -y @modelcontextprotocol/server-filesystem .", read: () => stCommandLine(now().command) });
    const env = stSetting(body, { key: "mcpEnv:" + id, name: i18n("st.mcp.env"), wide: true,
      make: () => stEnvEditor(() => st.drafts.set("mcpEnv:" + id, env.input.value)), read: () => stEnvText(now().env) });

    const tools = stRow(body, { key: "mcpTools:" + id, name: i18n("set.mcp.tools"), hint: i18n("set.mcp.tools_hint"), wide: true });
    const list = stEl("div", "st-tool-list");
    const note = stEl("p", "st-row-hint");
    tools.control.append(note, list);

    // The saved list goes back as it was unless a switch was moved: the
    // server's tools may be unknown, and a pattern in it is more than what it
    // matches now.
    let saved = [];
    let known = false;
    let found = null; // the tools the last check of this form answered
    let asked = "";
    let sig = "";
    const boxes = () => Array.from(list.querySelectorAll("[data-tool]"));

    function showTools() {
      const s = stServer(name) || now();
      const allowed = s.allowed_tools || [];
      const names = found || (s.tools && s.tools.length ? s.tools : allowed);
      const next = JSON.stringify([names, allowed, asked, s.disabled]);
      if (next === sig) return;
      sig = next;
      const moved = stMoved(list);
      saved = allowed.slice();
      known = Boolean((found && found.length) || (s.tools && s.tools.length));
      // The switches stand while the server is asked: one moved and not saved
      // is read from them when its answer comes.
      if (asked) {
        note.textContent = i18n("set.mcp.loading_tools");
        return;
      }
      list.textContent = "";
      note.textContent = names.length
        ? i18n(names.length === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n: names.length })
        : i18n(s.disabled ? "set.mcp.turn_on" : "set.mcp.no_tools");
      for (const tool of names) {
        const row = stEl("div", "st-tool");
        const sw = stSwitch(tool);
        sw.box.setAttribute("data-tool", tool);
        sw.box.checked = !allowed.length || stToolAllowed(allowed, tool);
        sw.box.setAttribute("data-was", sw.box.checked ? "on" : "off");
        row.append(stEl("span", "st-mono", tool), sw.wrap);
        list.appendChild(row);
      }
      stMove(list, moved);
    }

    /** @returns {string[] | null} null for no tool at all */
    function allowedTools() {
      const all = boxes();
      if (all.every((b) => b.checked === (b.getAttribute("data-was") === "on"))) return saved;
      const on = all.filter((b) => b.checked).map((b) => b.getAttribute("data-tool"));
      if (!on.length) return null;
      return known && on.length === all.length ? [] : on;
    }

    const payload = () => ({
      name: (st.fields.get("mcpName:" + id).control.value || "").trim(),
      command: command.input.value,
      env: stEnvNamed(JSON.parse(env.input.value)),
      call_timeout_s: Number((stServer(name) || {}).call_timeout_s) || 0,
    });

    const actions = stActions(body);
    const check = stButton(i18n("st.mcp.check"), () => {
      const p = payload();
      if ((!p.name && !p.command) || env.input.stRepeated()) return;
      asked = p.name || "test"; // as SettingsHost names it
      found = null;
      showTools();
      stSend({ type: "testMCP", ...p }, { status: actions.status, quiet: true });
    });
    check.setAttribute("data-act", "testMCP");
    const save = stButton(i18n("set.save"), () => {
      const allowed = allowedTools();
      if (!allowed) return stSay(actions.status, i18n("set.mcp.none_allowed"), "error");
      if (env.input.stRepeated()) return;
      const s = stServer(name);
      const unsent = stSent(list);
      stSend(
        { type: "upsertMCP", ...payload(), allowed_tools: allowed, disabled: Boolean(s && s.disabled) },
        { button: save, status: actions.status, done: stDrafts("mcpName:" + id, "mcpCommand:" + id, "mcpEnv:" + id), failed: unsent }
      );
    }, "primary");
    save.setAttribute("data-act", "upsertMCP");
    if (name) {
      const remove = stConfirm(i18n("set.mcp.remove"), i18n("st.confirm_delete", { name }), () =>
        stSend({ type: "deleteMCP", name }, { status: actions.status })
      );
      remove.button.setAttribute("data-act", "deleteMCP");
      actions.row.appendChild(remove.node);
    }
    actions.row.append(check, save);

    return {
      status: actions.status,
      show: showTools,
      answer(r) {
        if (!asked || r.name !== asked) return; // of another form
        asked = "";
        if (r.ok && Array.isArray(r.tools)) found = r.tools.slice();
        sig = "";
        showTools();
        stSay(
          actions.status,
          r.ok
            ? i18n((r.tools || []).length === 1 ? "set.mcp.test_ok_one" : "set.mcp.test_ok_n", { elapsed: r.elapsed, n: (r.tools || []).length })
            : i18n("set.mcp.test_failed", { detail: r.error || i18n("set.mcp.unknown") }),
          r.ok ? "ok" : "error"
        );
      },
      /** Ask a server that is on what it offers, when nothing says yet. */
      probe() {
        const s = stServer(name);
        if (s && !s.disabled && !(s.tools || []).length && (s.url || (s.command || []).length)) check.click();
      },
    };
  }

  function stForgetServer(id) {
    for (const k of ["mcpName:", "mcpCommand:", "mcpEnv:"]) st.drafts.delete(k + id);
    for (const k of ["mcpName:", "mcpCommand:", "mcpEnv:"]) {
      const f = st.fields.get(k + id);
      if (f) f.refresh();
    }
  }

  function stServerItem(name) {
    const item = stEl("div", "st-item");
    item.setAttribute("data-row", "server:" + (name || "+new"));
    const bar = stEl("div", "st-item-bar");
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", "server:" + name);
    const text = stEl("span", "st-item-text");
    text.append(stEl("span", "st-row-name", name || i18n("set.mcp.add_custom").replace(/^\+\s*/, "")), stEl("span", "st-row-hint"));
    const pip = stEl("span", "st-pip");
    const chev = stEl("span", "st-ico st-chev");
    chev.innerHTML = orchIconMarkup(name ? "chevron-down" : "plus", { size: "sm" });
    head.append(text, stScope(), pip, chev);
    bar.appendChild(head);
    let toggle = null;
    let toggling = 0; // its own saves on the way
    const status = stEl("div", "st-status");
    status.hidden = true;
    status.setAttribute("role", "status");
    if (name) {
      toggle = stSwitch(i18n("set.mcp.enable_title") + ": " + name);
      toggle.box.setAttribute("data-server", name);
      toggle.box.addEventListener("change", () => {
        const on = toggle.box.checked;
        toggling++;
        stSend({ type: "setMCPDisabled", name, disabled: !on }, {
          status,
          done: () => toggling--,
          failed: () => {
            toggling--;
            toggle.box.checked = !on;
          },
        });
      });
      bar.appendChild(toggle.wrap);
    }
    const body = stEl("div", "st-item-body");
    body.hidden = true;
    item.append(bar, status, body);
    let form = null;
    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      if (!body.hidden) return;
      const first = !form;
      if (first) form = stServerForm(body, name);
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      form.show();
      if (first) form.probe();
    };
    body.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stOpen = open;
    item.stAnswer = (r) => form && form.answer(r);
    item.stRefresh = () => {
      const s = stServer(name);
      text.children[1].textContent = s ? s.url || stCommandLine(s.command) : "";
      stPip(pip, ...(s ? stMcpStatus(s) : ["", ""]));
      pip.title = (s && s.error) || "";
      if (toggle && s && !toggling) toggle.box.checked = !s.disabled;
      if (form) form.show();
    };
    return item;
  }

  const mcpPage = {
    id: "mcp",
    category: "integrations",
    title: "st.page.mcp",
    icon: "mcp",
    needs: ["mcp.list"],
    on: {
      mcpTestResult: (msg) => {
        for (const item of Array.from(mcpPage.installed.children)) item.stAnswer(msg.result || {});
      },
    },
    build(host) {
      const installed = stCard(host, i18n("set.mcp.tab_installed"));
      mcpPage.installed = installed;
      const empty = stEl("p", "st-why", i18n("set.mcp.none_installed"));
      host.insertBefore(empty, installed.parentNode);
      const catalog = stMcpCatalog(host, installed);
      return () => {
        const names = stServers().map((s) => s.name);
        empty.hidden = names.length > 0;
        stKeyed(installed, [...names, ""], (n) => "server:" + n, stServerItem, (node) => node.stRefresh());
        catalog.update();
      };
    },
  };
