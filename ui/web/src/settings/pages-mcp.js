  // Integrations › Plugins, what is there: the project's servers, how each of
  // them is doing, and the form of one. What can be added is
  // pages-mcp-catalog.js, the page around both pages-mcp-page.js.

  /** What the page remembers of itself, of one project. */
  const stPlug = {
    path: "",
    tab: "plugins",
    /** The groups shown whole. */
    whole: new Set(),
    /** The servers asked whether they start, and what they answered. */
    checking: new Set(),
    answers: new Map(),
    update: () => {},
  };

  /**
   * Whether this project's servers may run at all. Until the core has said, no;
   * a core that knows no trust asks for none.
   */
  function stTrusted() {
    const t = st.host.trust;
    if (!t) return st.host.missing.includes("workspace.trust_status");
    return !t.enforced || Boolean(t.trusted);
  }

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

  /**
   * How a server is doing: the word for it, and what is wrong. The answer of a
   * check stands until the core's own word of the server changes.
   * `brief` is the word where there is room for one.
   * @returns {{word: string, brief?: string, state: string, error?: string, missing?: string[]}}
   */
  function stServerSays(s) {
    if (stPlug.checking.has(s.name)) return { word: i18n("st.plug.checking"), state: "" };
    if (s.disabled) return { word: i18n("st.plug.off"), state: "" };
    let a = stPlug.answers.get(s.name);
    if (a && a.status === undefined) a.status = s.status;
    if (a && a.status !== s.status) {
      stPlug.answers.delete(s.name);
      a = undefined;
    }
    const broken = (error, missing) => ({ word: i18n("st.plug.broken"), state: "error", error: String(error || ""), missing });
    if (a && !a.ok) return broken(a.error, a.missingEnv);
    if (!a && s.status === "error") return broken(s.error);
    if (!a && s.status === "stopped") return { word: i18n("set.mcp.stopped"), state: "warn" };
    const n = s.status === "running" ? Number(s.tool_count) || 0 : ((a && a.tools) || []).length;
    const missing = (a && a.missingEnv) || [];
    return { word: i18n(n === 1 ? "st.plug.works_one" : "st.plug.works_n", { n }), brief: i18n("st.plug.works"), state: missing.length ? "warn" : "ok", missing };
  }

  /** Why a server did not start, in words with what to do. */
  function stWhyBroken(s, error, missing) {
    if (/not authenticated|orchestra mcp login/i.test(error) || (s.oauth && /\b401\b|unauthori[sz]ed/i.test(error))) return i18n("st.plug.why.login");
    // Of the start alone: a program that ran can miss a file of its own.
    if (/executable file not found|cannot find the (file|path)|no such file or directory/i.test(error.split("it printed:")[0])) {
      const program = (error.match(/exec: "([^"]+)"/) || [])[1] || (s.command || [])[0] || "";
      if (/^(npx|npm|node)\b/i.test(program)) return i18n("st.plug.why.node");
      if (/^uvx?\b/i.test(program)) return i18n("st.plug.why.uv");
      if (program) return i18n("st.plug.why.program", { name: program });
    }
    if (missing && missing.length) return i18n("st.plug.why.missing", { name: missing.join(", ") });
    if (/\b(401|403)\b|unauthori[sz]ed|forbidden|(invalid|bad|wrong) (api[ _-]?)?(key|token|credentials)/i.test(error)) {
      const keyed = s.bearer_token_env || Object.keys(s.env || {}).length;
      return i18n(!s.url || keyed ? "st.plug.why.key" : "st.plug.why.refused");
    }
    if (/ENOTFOUND|EAI_AGAIN|ECONNREFUSED|ECONNRESET|ETIMEDOUT|getaddrinfo|dial tcp|connectex|no such host|connection refused|network is unreachable|dns error|error sending request/i.test(error)) {
      if (/^https?:\/\/(127\.0\.0\.1|localhost)\b/.test(s.url || "")) return i18n("st.plug.why.local", { url: s.url });
      return i18n("st.plug.why.network");
    }
    if (/deadline exceeded|timed? ?out/i.test(error)) return i18n(s.url ? "st.plug.why.silent" : "st.plug.why.slow");
    return i18n("st.plug.why.other");
  }

  /** A command to run by hand, copied by a press. */
  function stCommandToCopy(host, command) {
    if (host.getAttribute("data-command") === command) return;
    host.setAttribute("data-command", command);
    host.textContent = "";
    const copy = stButton(i18n("st.plug.copy"), () =>
      navigator.clipboard.writeText(command).then(
        () => (copy.textContent = i18n("st.plug.copied")),
        () => stToast(i18n("st.plug.copy_failed"), "error")
      )
    );
    copy.setAttribute("data-copy", "");
    host.append(stEl("code", "", command), copy);
  }

  /** What is wrong with a server, under its name; nothing when nothing is. */
  function stTrouble(host, s, says) {
    const wrong = Boolean(says && (says.state === "error" || (says.missing || []).length));
    const sig = wrong ? JSON.stringify([s.name, says.error, says.missing]) : "";
    host.hidden = !wrong;
    if (host.getAttribute("data-sig") === sig) return;
    host.setAttribute("data-sig", sig);
    host.textContent = "";
    if (!wrong) return;
    const why = stWhyBroken(s, says.error || "", says.missing);
    host.appendChild(stEl("p", "", why));
    if (why === i18n("st.plug.why.login")) {
      const login = stEl("div", "st-plug-login");
      stCommandToCopy(login, "orchestra mcp login " + s.name);
      host.appendChild(login);
    }
    // What it said itself: the words above are a guess from it.
    if (says.error) host.appendChild(stEl("p", "st-plug-raw", says.error));
  }

  /** Start a saved server for a moment and see what comes of it. */
  function stCheckServer(name) {
    if (!name || !stTrusted()) return;
    stPlug.checking.add(name);
    stPlug.answers.delete(name);
    const over = () => {
      stPlug.checking.delete(name);
      stPlug.update();
    };
    stSend({ type: "testMCP", name }, { quiet: true, failed: over });
    stPlug.update();
  }

  /** What the check found. @param {any} r */
  function stCheckAnswered(r) {
    if (!stPlug.checking.delete(r.name)) return; // a form's own check, or another project's
    stPlug.answers.set(r.name, { ...r });
    stPlug.update();
  }

  /**
   * A server the core could not start and that answers now is started again: a
   * package that was still downloading, a sign-in made meanwhile.
   */
  function stRevive(s) {
    const a = stPlug.answers.get(s.name);
    if (!a || !a.ok || a.revived || s.disabled || !["error", "stopped"].includes(s.status) || !stTrusted()) return;
    a.revived = true;
    const over = () => {
      stPlug.answers.delete(s.name);
      stPlug.update();
    };
    stSend({ type: "setMCPDisabled", name: s.name, disabled: false }, { done: over, failed: over });
  }

  /**
   * One server, or the form of a new one (name ""): the source, and a switch
   * per tool it offers.
   * @param {(name: string) => void=} onAdded told of a new server that is saved
   */
  function stServerForm(body, name, onAdded) {
    const id = name || "+new";
    const now = () => stServer(name) || { name: "", command: [], env: {}, allowed_tools: [] };
    stSetting(body, { key: "mcpName:" + id, name: i18n("set.mcp.name"), type: "text", placeholder: "filesystem", read: () => now().name });
    const url = now().url;
    if (url) stRow(body, { key: "mcpUrl:" + id, name: i18n("set.mcp.address"), hint: url });
    if (now().bearer_token_env) stRow(body, { key: "mcpBearer:" + id, name: i18n("st.plug.bearer"), hint: now().bearer_token_env });
    const command = stSetting(body, { key: "mcpCommand:" + id, name: i18n("set.mcp.command"), type: "text",
      placeholder: "npx -y @modelcontextprotocol/server-filesystem .", read: () => stCommandLine(now().command) });
    // A server of one's own is a command here or an address elsewhere.
    const far = name ? null : {
      url: stSetting(body, { key: "mcpUrl:" + id, name: i18n("set.mcp.address"), hint: i18n("st.plug.own_url"), type: "text", placeholder: "https://…/mcp", read: () => "" }),
      bearer: stSetting(body, { key: "mcpBearer:" + id, name: i18n("st.plug.bearer"), hint: i18n("st.plug.var_hint"), type: "text", placeholder: i18n("st.plug.var_ph"), read: () => "" }),
    };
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
        : i18n(s.disabled ? "set.mcp.turn_on" : "st.plug.no_tools");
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
    /** Where a remote one is; a command takes the place of an address. */
    const address = () => {
      if (command.input.value.trim()) return {};
      // How it is opened goes too: under a new name the core has none of it.
      if (!far) return { url: now().url, bearer_token_env: now().bearer_token_env || undefined, oauth: now().oauth || undefined };
      return { url: far.url.input.value.trim() || undefined, bearer_token_env: far.bearer.input.value.trim() || undefined };
    };
    /** Why this form cannot be saved, or "". */
    function bad(p, at) {
      if (!stTrusted()) return i18n("st.plug.untrusted");
      if (p.name !== name) {
        const reason = stBadServerName(p.name);
        if (reason) return reason;
      }
      if (!p.command.trim() && !at.url) return i18n("st.plug.own_missing");
      return far && at.bearer_token_env ? stBadVariable(at.bearer_token_env) : "";
    }

    const actions = stActions(body);
    const check = stButton(i18n("st.mcp.check"), () => {
      const p = payload();
      if ((!p.name && !p.command) || env.input.stRepeated()) return;
      if (!stTrusted()) return stSay(actions.status, i18n("st.plug.untrusted"), "error");
      // Only a saved server is asked at its address, and by its name.
      if (far && !p.command.trim()) return stSay(actions.status, i18n("st.plug.own_save_first"), "error");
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
      const p = payload();
      const at = address();
      const reason = bad(p, at);
      if (reason) return stSay(actions.status, reason, "error");
      const s = stServer(name);
      const isNew = p.name !== name;
      const unsent = stSent(list);
      const saved = stDrafts(...ST_SERVER_FIELDS.map((k) => k + id));
      stSend(
        { type: "upsertMCP", ...p, ...at, allowed_tools: allowed, disabled: Boolean(s && s.disabled) },
        {
          button: save,
          status: actions.status,
          done: () => {
            saved();
            stPlug.answers.delete(p.name);
            if (isNew && onAdded) onAdded(p.name);
            if (isNew && !(s && s.disabled)) stCheckServer(p.name);
          },
          failed: unsent,
        }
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
        if (stTrusted() && s && !s.disabled && !(s.tools || []).length && (s.url || (s.command || []).length)) check.click();
      },
    };
  }

  const ST_SERVER_FIELDS = ["mcpName:", "mcpCommand:", "mcpEnv:", "mcpUrl:", "mcpBearer:"];

  /** A server of the project: how it is doing, what can be done with it, its form. */
  function stServerItem(name) {
    const item = stEl("div", "st-item");
    item.setAttribute("data-row", "server:" + name);
    const bar = stEl("div", "st-item-bar");
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", "server:" + name);
    const icon = stEl("span", "st-ico");
    const text = stEl("span", "st-item-text");
    const title = stEl("span", "st-row-name", name);
    const line = stEl("span", "st-row-hint");
    text.append(title, line);
    const pip = stEl("span", "st-pip");
    head.append(icon, text, stScope(), pip);
    const status = stEl("div", "st-status");
    status.hidden = true;
    status.setAttribute("role", "status");
    const why = stEl("div", "st-plug-why");
    const ask = stEl("div", "st-ask");
    ask.hidden = true;
    const body = stEl("div", "st-item-body");
    body.hidden = true;

    const dots = stIconButton("dots", i18n("st.plug.actions", { name }));
    dots.setAttribute("data-menu", "server:" + name);
    function turn(on) {
      if (on && !stTrusted()) return stSay(status, i18n("st.plug.untrusted"), "error");
      const forget = () => {
        stPlug.answers.delete(name);
        stSay(status, "");
      };
      stSend({ type: "setMCPDisabled", name, disabled: !on }, { status, done: forget });
    }
    const menu = stMenu(dots, () => {
      const off = Boolean((stServer(name) || {}).disabled);
      return [
        ["setMCPDisabled", i18n(off ? "set.mcp.enable" : "set.mcp.disable"), () => turn(off)],
        ...(off ? [] : [["testMCP", i18n("st.mcp.check"), () => (stTrusted() ? stCheckServer(name) : stSay(status, i18n("st.plug.untrusted"), "error"))]]),
        ["editMCP", i18n("st.plug.edit"), () => item.stOpen()],
        ["deleteMCP", i18n("set.mcp.remove"), () =>
          stAsk(ask, stEl("span", "", i18n("st.confirm_delete", { name })), i18n("set.mcp.remove"), dots, () =>
            stSend({ type: "deleteMCP", name }, { status }), "danger"), "danger"],
      ];
    });
    bar.append(head, menu);
    item.append(bar, status, why, ask, body);

    let form = null;
    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      item.hidden = false;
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
    let drawn = null;
    item.stRefresh = () => {
      const s = stServer(name);
      if (!s) return;
      stRevive(s);
      const e = stEntryOf(s);
      const sig = e ? stEntryId(e) : "";
      if (drawn !== sig) {
        drawn = sig;
        icon.textContent = "";
        icon.appendChild(stPluginIcon(e && e.mark, name));
      }
      // Its own name when it has one: two of a kind are told apart by it.
      title.textContent = e && stEntryName(e) === s.name ? stEntryTitle(e) : s.name;
      line.textContent = (e && stEntryLine(e)) || s.url || stCommandLine(s.command);
      const says = stServerSays(s);
      stPip(pip, says.word, says.state);
      stTrouble(why, s, says);
      if (form) form.show();
    };
    return item;
  }
