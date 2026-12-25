  // Integrations › Plugins, what is there: the project's servers, how each of
  // them is doing. The form of one is pages-mcp-form.js, what can be added
  // pages-mcp-catalog.js, the page around them pages-mcp-page.js.

  /** What the page remembers of itself, of one project. */
  const stPlug = {
    path: "",
    tab: "plugins",
    /** The groups shown whole. */
    whole: new Set(),
    /** The servers asked whether they start, and what they answered. */
    checking: new Set(),
    answers: new Map(),
    /** The sign-ins begun here, by server (pages-mcp-signin.js). */
    signIns: new Map(),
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

  /** The command as it is typed: a word with a space or a quote in it is in quotes. */
  const stCommandLine = (command) =>
    (command || []).map((w) => (/[\s"']|^$/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(" ");

  /**
   * Whether a typed command would come apart where nobody meant it to: a quote
   * that opens inside a word or is not closed, or a word that goes on after one.
   * (An apostrophe alone, as in a name, is a letter.)
   */
  function stUnclearCommand(text) {
    const words = Array.from(text.matchAll(/("[^"]*"|'[^']*')(\S?)|(\S+)/g));
    const odd = (mark) => words.filter((m) => m[3] && m[3].split(mark).length % 2 === 0);
    return words.some((m) => m[2] || /^'/.test(m[3] || "")) || odd('"').length > 0 || odd("'").length > 1;
  }

  /**
   * How a server is doing: the word for it, and what is wrong. The answer of a
   * check stands until the core's own word of the server changes; one that came
   * before the first word (status null) does not stand against a bad one.
   * `brief` is the word where there is room for one.
   * @returns {{word: string, brief?: string, state: string, login?: boolean, error?: string, missing?: string[]}}
   */
  function stServerSays(s) {
    if (stPlug.checking.has(s.name)) return { word: i18n("st.plug.checking"), state: "" };
    if (s.disabled) return { word: i18n("st.plug.off"), state: "" };
    let a = stPlug.answers.get(s.name);
    if (a && a.status === null && !(a.ok && ["error", "stopped"].includes(s.status))) a.status = s.status;
    if (a && a.status !== s.status) {
      stPlug.answers.delete(s.name);
      a = undefined;
    }
    // One that only waits for the person is not broken.
    const broken = (error, missing) => {
      const login = stNeedsSignIn(s, String(error || ""));
      return { word: i18n(login ? "st.plug.need_login" : "st.plug.broken"), state: login ? "warn" : "error", login, error: String(error || ""), missing };
    };
    if (a && !a.ok) return broken(a.error, a.missingEnv);
    if (!a && s.status === "error") return broken(s.error, s.missing_env);
    if (!a && s.status === "stopped") return { word: i18n("set.mcp.stopped"), state: "warn" };
    const n = s.status === "running" ? Number(s.tool_count) || 0 : ((a && a.tools) || []).length;
    const missing = (a ? a.missingEnv : s.missing_env) || [];
    return { word: i18n(n === 1 ? "st.plug.works_one" : "st.plug.works_n", { n }), brief: i18n(missing.length ? "st.plug.unset" : "st.plug.works"), state: missing.length ? "warn" : "ok", missing };
  }

  const stNeedsSignIn = (s, error) => /not authenticated|orchestra mcp login/i.test(error) || Boolean(s.oauth && /\b401\b|unauthori[sz]ed/i.test(error));

  /** Why a server did not start, in words with what to do. */
  function stWhyBroken(s, error, missing) {
    if (stNeedsSignIn(s, error)) return i18n("st.plug.why.login");
    const typed = error.match(/cannot be handed to (\S+) as it was typed/);
    if (typed) return i18n("st.plug.why.typed", { name: typed[1] });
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

  /**
   * The command that signs in to a server, for any terminal: a name of plain
   * characters as it is, one with spaces or other letters in double quotes. Any
   * other has something a shell takes for its own, quoted or not: no command.
   */
  function stLoginCommand(name) {
    if (/^[A-Za-z0-9_.][A-Za-z0-9_.-]*$/.test(name)) return "orchestra mcp login " + name;
    return /^[\p{L}\p{N}_.][\p{L}\p{N}_. -]*$/u.test(name) ? `orchestra mcp login "${name}"` : "";
  }

  /** What is wrong with a server, under its name; nothing when nothing is. */
  function stTrouble(host, s, says) {
    const wrong = Boolean(says && (says.state === "error" || says.login || (says.missing || []).length));
    const sig = wrong ? JSON.stringify([s.name, says.error, says.missing, stPlug.signIns.get(s.name)]) : "";
    host.hidden = !wrong;
    if (host.getAttribute("data-sig") === sig) return;
    host.setAttribute("data-sig", sig);
    const held = host.contains(document.activeElement);
    host.textContent = "";
    if (!wrong) return;
    const why = stWhyBroken(s, says.error || "", says.missing);
    host.appendChild(stEl("p", "", why));
    if (says.login) stSignInPart(host, s.name, held);
    // What it said itself: the words above are a guess from it. The core's own
    // word that nobody has signed in yet is no more than they say.
    if (says.error && !/not authenticated, (run:|and its name)/.test(says.error)) host.appendChild(stEl("p", "st-plug-raw", says.error));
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
    const s = stServer(r.name);
    stPlug.answers.set(r.name, { ...r, status: s ? s.status : null });
    if (r.ok && s) stRevive(s);
    stPlug.update();
  }

  /**
   * A server the core could not start and that answers now is started again: a
   * package that was still downloading, a sign-in made meanwhile.
   */
  function stRevive(s) {
    if (s.disabled || !["error", "stopped"].includes(s.status) || !stTrusted()) return;
    const over = () => {
      stPlug.answers.delete(s.name);
      stPlug.update();
    };
    stSend({ type: "setMCPDisabled", name: s.name, disabled: false }, { done: over, failed: over });
  }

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
