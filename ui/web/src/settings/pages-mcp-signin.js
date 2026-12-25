  // Integrations › Plugins, the sign-in to a server in the browser. The core
  // begins it and waits for its end; the page to sign in at is opened from here,
  // and only for a sign-in that was pressed here.

  /** @param {string} name */
  function stSignIn(name) {
    const one = { state: "starting", rid: 0, id: "", error: "" };
    const failed = (error) => {
      if (one.state !== "starting" || stPlug.signIns.get(name) !== one) return; // cancelled, or another took its place
      Object.assign(one, { state: "failed", error });
      stPlug.update();
    };
    stPlug.signIns.set(name, one);
    if (!stTrusted()) return failed(i18n("st.plug.untrusted"));
    // A refusal is said at the server: this status is on no page.
    one.rid = stSend({ type: "signInMCP", name }, { status: stEl("div"), quiet: true, failed });
    stPlug.update();
  }

  /** End it; before there is a page the core knows it by the server alone. */
  function stCancelSignIn(name, at) {
    const quietly = { status: stEl("div"), quiet: true };
    if (at.id) return stSend({ type: "cancelSignInMCP", name, id: at.id }, quietly);
    at.state = "cancelled";
    stSend({ type: "cancelSignInMCP", name }, quietly);
    stPlug.update();
  }

  /** The reasons the core has a code for; one with words of the server has them in brackets. */
  const ST_SIGN_IN_WHY = ["timeout", "no_page", "bad_page", "refused", "no_token", "again", "not_asked", "not_saved", "no_sign_in", "no_secret", "closing", "server"];
  const stSignInWhy = (msg) =>
    ST_SIGN_IN_WHY.includes(msg.code) ? i18n("st.plug.login.why." + msg.code, { detail: msg.detail || "" }).replace(/ \(\)$/, "") : String(msg.error || "");

  const stOpenSignIn = (at) => vscode.postMessage({ type: "openExternal", url: at.url });

  /** What the core says of a sign-in. @param {any} msg */
  function stSignInTold(msg) {
    const at = stPlug.signIns.get(msg.name);
    if (!at || at.rid !== msg.rid) return; // another project's, or an older one
    if (msg.state === "waiting") {
      at.id = msg.id;
      if (at.state === "cancelled") return void stCancelSignIn(msg.name, at); // the page came all the same
      if (at.state !== "starting") return;
      const web = /^https?:\/\//i.test(String(msg.url));
      if (web) {
        Object.assign(at, { state: "waiting", url: msg.url });
        stOpenSignIn(at);
      } else {
        Object.assign(at, { state: "failed", code: "bad_page" });
        stSend({ type: "cancelSignInMCP", name: msg.name, id: msg.id }, { status: stEl("div"), quiet: true });
      }
    } else if (msg.state === "signed_in") {
      stPlug.signIns.delete(msg.name);
      return stCheckServer(msg.name); // started again when it answers, see stRevive
    } else if (at.state !== "failed") {
      Object.assign(at, { state: msg.state === "cancelled" ? "cancelled" : "failed", code: msg.code, detail: msg.detail, error: msg.error });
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
      failed: () => i18n("st.plug.login.failed", { detail: stSignInWhy(at) || i18n("set.mcp.unknown") }),
      cancelled: () => i18n("st.plug.login.cancelled"),
    }[at.state];
    const said = stEl("p", at.state === "failed" ? "st-plug-bad" : "", words ? words() : "");
    said.setAttribute("role", "status");
    said.setAttribute("tabindex", "-1");
    if (at.state === "waiting") act("signInAgain", "st.plug.login.again", () => stOpenSignIn(at));
    if (at.state === "waiting" || at.state === "starting") act("signInCancel", "st.plug.login.cancel", () => stCancelSignIn(name, at), "quiet");
    else act("signInMCP", "st.plug.login.go", () => stSignIn(name), "primary");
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
