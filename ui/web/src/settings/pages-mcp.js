  // Integrations › MCP servers: the project's servers, and the form of one.
  // The catalogue under them is pages-mcp-catalog.js.

  const stServers = () => (st.state && st.state.mcp && st.state.mcp.servers) || [];
  const stServer = (name) => stServers().find((s) => String(s.name || "").toLowerCase() === String(name || "").toLowerCase());

  /** The command as it is typed: a word with a space in it is in quotes. */
  const stCommandLine = (command) =>
    (command || []).map((w) => (/\s|^$/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(" ");

  const stEnvText = (env) =>
    typeof env === "string" ? env : Object.keys(env || {}).map((k) => `${k}=${env[k]}`).join("\n");

  /**
   * NAME=value lines as a row each, the value covered until it is asked for. It
   * reads and writes the text a text area would, so what is saved is what the
   * config has, not what is on screen. `changed` is told of a removed row,
   * which no typing announces.
   * @param {() => void} changed
   */
  function stEnvEditor(changed) {
    const node = stEl("div", "st-env");
    const rows = stEl("div", "st-env-rows");
    const parse = (text) =>
      String(text)
        .split("\n")
        .filter((line) => line.trim())
        .map((line) => {
          const eq = line.indexOf("=");
          return eq < 0 ? [line, ""] : [line.slice(0, eq), line.slice(eq + 1)];
        });
    const join = (pairs) => pairs.filter(([n, v]) => n || v).map(([n, v]) => n + "=" + v).join("\n");
    const read = () => join(Array.from(rows.children).map((r) => [r.stName.value, r.stValue.value]));

    function line(name, value) {
      const row = stEl("div", "st-env-row");
      const field = (type, text, attr, label) => {
        const input = stEl("input", "st-input st-mono");
        input.type = type;
        input.value = text;
        input.autocomplete = "off";
        input.spellcheck = false;
        input.setAttribute(attr, "");
        input.setAttribute("aria-label", label);
        return input;
      };
      row.stName = field("text", name, "data-env-name", i18n("st.mcp.env_name"));
      row.stValue = field("password", value, "data-env-value", i18n("st.mcp.env_value"));
      const show = stButton(i18n("set.prov.show"), () => {
        const covered = row.stValue.type === "password";
        row.stValue.type = covered ? "text" : "password";
        show.textContent = i18n(covered ? "set.prov.hide" : "set.prov.show");
      }, "quiet");
      show.setAttribute("data-env-show", "");
      const remove = stButton(i18n("st.mcp.env_remove"), () => {
        const at = Array.from(rows.children).indexOf(row);
        row.remove();
        changed();
        // A field, never a button: the key that removed this can still be down.
        // With none left an empty row stands in; it is not part of the value.
        (rows.children[at] || rows.children[at - 1] || line("", "")).stName.focus();
      }, "quiet");
      remove.setAttribute("data-env-remove", "");
      row.append(row.stName, row.stValue, show, remove);
      rows.appendChild(row);
      return row;
    }

    const add = stButton(i18n("st.mcp.env_add"), () => line("", "").stName.focus(), "quiet");
    add.setAttribute("data-env-add", "");
    node.append(rows, add);
    Object.defineProperty(node, "value", {
      get: read,
      set: (text) => {
        const pairs = parse(text);
        if (join(pairs) === read()) return;
        rows.textContent = "";
        for (const [name, value] of pairs) line(name, value);
      },
    });
    node.focus = () => (rows.children[0] ? rows.children[0].stValue : add).focus();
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
      list.textContent = "";
      if (asked) {
        note.textContent = i18n("set.mcp.loading_tools");
        return;
      }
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
      env: env.input.value,
      call_timeout_s: Number((stServer(name) || {}).call_timeout_s) || 0,
    });

    const actions = stActions(body);
    const check = stButton(i18n("st.mcp.check"), () => {
      const p = payload();
      if (!p.name && !p.command) return;
      asked = p.name || "test"; // as SettingsHost names it
      found = null;
      showTools();
      stSend({ type: "testMCP", ...p }, { status: actions.status, quiet: true });
    });
    check.setAttribute("data-act", "testMCP");
    const save = stButton(i18n("set.save"), () => {
      const allowed = allowedTools();
      if (!allowed) return stSay(actions.status, i18n("set.mcp.none_allowed"), "error");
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
