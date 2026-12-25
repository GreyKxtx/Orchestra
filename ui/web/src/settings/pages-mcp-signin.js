  // Integrations › Plugins, the sign-in to a server in the browser. The core
  // begins it and waits for its end; the page to sign in at is opened from here,
  // and only for a sign-in that was pressed here.

  /** @param {string} name */
  function stSignIn(name) {
    const failed = (error) => {
      stPlug.signIns.set(name, { state: "failed", error });
      stPlug.update();
    };
    if (!stTrusted()) return failed(i18n("st.plug.untrusted"));
    stPlug.signIns.set(name, { state: "starting" });
    // A refusal is said at the server: this status is on no page.
    stSend({ type: "signInMCP", name }, { status: stEl("div"), quiet: true, failed });
    stPlug.update();
  }

  const stOpenSignIn = (at) => vscode.postMessage({ type: "openExternal", url: at.url });

  /** What the core says of a sign-in. @param {any} msg */
  function stSignInTold(msg) {
    const at = stPlug.signIns.get(msg.name);
    if (!at) return; // another project's
    if (msg.state === "waiting") {
      if (at.state !== "starting") return;
      const web = /^https?:\/\//i.test(String(msg.url));
      const now = web ? { state: "waiting", id: msg.id, url: msg.url } : { state: "failed", error: i18n("st.plug.login.bad_page") };
      stPlug.signIns.set(msg.name, now);
      if (web) stOpenSignIn(now);
    } else {
      if (at.id !== msg.id) return; // an older one
      if (msg.state === "signed_in") {
        stPlug.signIns.delete(msg.name);
        return stCheckServer(msg.name); // started again when it answers, see stRevive
      }
      stPlug.signIns.set(msg.name, { state: msg.state === "cancelled" ? "cancelled" : "failed", error: msg.error });
    }
    stPlug.update();
  }

  /** The sign-in under the words that it is needed; `held`: the focus was here. */
  function stSignInPart(host, name, held) {
    const at = stPlug.signIns.get(name) || { state: "" };
    const row = stEl("div", "st-plug-login");
    const act = (id, label, does, kind) => {
      const b = stButton(i18n(label), does, kind);
      b.setAttribute("data-act", id);
      row.appendChild(b);
    };
    const words = {
      starting: () => i18n("st.plug.login.start"),
      waiting: () => i18n("st.plug.login.wait"),
      failed: () => i18n("st.plug.login.failed", { detail: at.error || i18n("set.mcp.unknown") }),
      cancelled: () => i18n("st.plug.login.cancelled"),
    }[at.state];
    const said = stEl("p", at.state === "failed" ? "st-plug-bad" : "", words ? words() : "");
    said.setAttribute("role", "status");
    said.setAttribute("tabindex", "-1");
    if (at.state === "waiting") {
      act("signInAgain", "st.plug.login.again", () => stOpenSignIn(at));
      act("signInCancel", "st.plug.login.cancel", () => stSend({ type: "cancelSignInMCP", name, id: at.id }, { quiet: true }), "quiet");
    } else if (at.state !== "starting") act("signInMCP", "st.plug.login.go", () => stSignIn(name), "primary");
    if (words) host.appendChild(said);
    if (row.children.length) host.appendChild(row);
    const command = stLoginCommand(name);
    if (command && at.state !== "starting" && at.state !== "waiting") {
      const line = stEl("div", "st-plug-login");
      stCommandToCopy(line, command);
      host.append(stEl("p", "st-row-hint", i18n("st.plug.login.or")), line);
    }
    // The button that was pressed has gone; the words are where it went.
    if (held) (words ? said : row.children[0]).focus();
  }
