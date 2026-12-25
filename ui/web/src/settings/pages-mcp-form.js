  // Integrations › Plugins, the form of one server: how it is started or
  // reached, its variables, and which of its tools the model gets.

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
   * Whether a value would put a secret into the project's file: it stands under
   * the name of one, or has a password in an address, and names no variable.
   */
  function stBareSecret(name, value) {
    if (!value || /\$\{\w+\}|^\$\w+$/.test(value)) return false;
    return /((key|secret|passw(or)?d|pwd)s?|token)(_|$)/i.test(name.trim()) || /:\/\/[^/\s:@]*:[^\s@]+@/.test(value);
  }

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
    /** Warns at a row of a key that would be saved in the clear; it is saved all the same. */
    function warn(row) {
      const name = nameOf(row).trim();
      const bare = stBareSecret(name, valueOf(row));
      row.stBare.textContent = bare ? i18n("st.mcp.env_bare", { name }) : "";
      row.stBare.hidden = !bare;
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
        warn(row);
      });
      row.stBare = stEl("p", "st-why st-env-why st-env-bare");
      row.stBare.setAttribute("data-env-bare", "");
      row.stBare.setAttribute("role", "status");
      row.stWhy = stEl("p", "st-why st-env-why");
      row.stWhy.setAttribute("data-env-why", "");
      row.stWhy.setAttribute("role", "alert");
      row.stWhy.hidden = true;
      row.stValue = several
        ? field("textarea", "", value, "data-env-value", i18n("st.mcp.env_value"))
        : field("input", "password", value, "data-env-value", i18n("st.mcp.env_value"));
      row.stValue.addEventListener("input", () => {
        row.stRaw = null;
        warn(row);
      });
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
      row.append(show, remove, row.stWhy, row.stBare);
      warn(row);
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
   * One server, or the form of a new one (name ""): the source, and a switch
   * per tool it offers.
   * @param {(name: string) => void=} onAdded told of a new server that is saved
   */
  function stServerForm(body, name, onAdded) {
    const id = name || "+new";
    const now = () => stServer(name) || { name: "", command: [], env: {}, allowed_tools: [] };
    const called = stSetting(body, { key: "mcpName:" + id, name: i18n("set.mcp.name"), type: "text", placeholder: "filesystem", read: () => now().name });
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
    const signIn = name && !url ? null : stSetting(body, { key: "mcpOauth:" + id, name: i18n("st.plug.oauth"),
      hint: i18n(name ? "st.plug.oauth_far" : "st.plug.oauth_hint"), type: "switch", read: () => Boolean(now().oauth) });
    const env = stSetting(body, { key: "mcpEnv:" + id, name: i18n("st.mcp.env"), hint: i18n("st.mcp.env_hint"), wide: true,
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

    /** Another name is another server to the core: say so before it is saved. */
    function sayRenamed() {
      const renamed = Boolean(name) && ![name, ""].includes(called.input.value.trim());
      called.hint.textContent = renamed ? i18n("st.plug.renamed", { name }) + (url ? " " + i18n("st.plug.renamed_far") : "") : "";
      called.hint.hidden = !renamed;
    }
    called.input.addEventListener("input", sayRenamed);

    // One with both quotes in a word cannot be typed: untouched, it goes back as it was.
    const words = () => {
      const was = now().command || [];
      const typed = command.input.value;
      return typed === stCommandLine(was) && was.some((w) => w.includes('"') && w.includes("'")) ? was : typed;
    };
    const unclear = () => (typeof words() === "string" && stUnclearCommand(command.input.value) ? i18n("st.mcp.command_quotes") : "");
    const payload = () => ({
      name: called.input.value.trim(),
      command: words(),
      env: stEnvNamed(JSON.parse(env.input.value)),
      call_timeout_s: Number((stServer(name) || {}).call_timeout_s) || 0,
    });
    /** Where a remote one is; a command takes the place of an address. */
    const address = () => {
      if (command.input.value.trim()) return {};
      // How it is opened goes too: under a new name the core has none of it. A
      // sign-in that is taken back is said, one that never was is not.
      const oauth = signIn && signIn.input.checked ? true : now().oauth ? false : undefined;
      if (!far) return { url: now().url, bearer_token_env: (!oauth && now().bearer_token_env) || undefined, oauth };
      return { url: far.url.input.value.trim() || undefined, bearer_token_env: far.bearer.input.value.trim() || undefined, oauth };
    };
    /** Why this form cannot be saved, or "". */
    function bad(p, at) {
      if (!stTrusted()) return i18n("st.plug.untrusted");
      if (p.name !== name) {
        const reason = stBadServerName(p.name);
        if (reason) return reason;
      }
      if (!command.input.value.trim() && !at.url) return i18n("st.plug.own_missing");
      if (unclear()) return unclear();
      if (!far || !at.bearer_token_env) return "";
      return at.oauth ? i18n("st.plug.own_both") : stBadVariable(at.bearer_token_env);
    }

    const actions = stActions(body);
    const check = stButton(i18n("st.mcp.check"), () => {
      const p = payload();
      if ((!p.name && !p.command) || env.input.stRepeated()) return;
      if (!stTrusted()) return stSay(actions.status, i18n("st.plug.untrusted"), "error");
      // Only a saved server is asked at its address, and by its name.
      if (far && !command.input.value.trim()) return stSay(actions.status, i18n("st.plug.own_save_first"), "error");
      if (unclear()) return stSay(actions.status, unclear(), "error");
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
      show() {
        if (signIn && name) signIn.hint.textContent = i18n(now().oauth ? "st.plug.oauth_on" : "st.plug.oauth_far");
        sayRenamed();
        showTools();
      },
      answer(r) {
        if (!asked || r.name !== asked) return; // of another form
        asked = "";
        if (r.ok && Array.isArray(r.tools)) found = r.tools.slice();
        sig = "";
        showTools();
        if (!r.ok && stNeedsSignIn(stServer(name) || {}, String(r.error || ""))) return stSay(actions.status, i18n("st.plug.why.login"));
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

  const ST_SERVER_FIELDS = ["mcpName:", "mcpCommand:", "mcpEnv:", "mcpUrl:", "mcpBearer:", "mcpOauth:"];
