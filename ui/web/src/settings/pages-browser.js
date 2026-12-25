  // Application › Browser: the built-in browser of the desktop application. The
  // page around the frame keeps the settings and asks the shell
  // (66-browser-settings.js); `st.browser` is what it last said.

  const ST_CLEAR = ["history", "site", "cache", "downloads"];
  /** Hours back; 0 is all of it. */
  const ST_BACK = [1, 24, 168, 720, 0];

  /** @param {any} b st.browser @returns {string} what decides which rows there are */
  const stBrowserShape = (b) => (b ? JSON.stringify([b.desktop, b.can, b.startError]) : "");

  const browserPage = {
    id: "browser",
    category: "application",
    title: "brs.title",
    icon: "access-browser",
    scope: "app",
    build(host) {
      let shape = null;
      let update = () => {};
      return () => {
        const b = st.browser;
        if (stBrowserShape(b) !== shape) {
          shape = stBrowserShape(b);
          host.textContent = "";
          for (const key of [...st.fields.keys()]) if (key.startsWith("browser:")) st.fields.delete(key);
          update = !b ? () => {} : b.desktop ? stBrowserRows(host, b.can || {}) : stBrowserAway(host);
        }
        update();
      };
    },
  };

  /** In a plain browser: what there is in the application, with nothing to press. */
  function stBrowserAway(host) {
    host.append(stEl("p", "st-why", i18n("brs.away")));
    const list = stEl("ul", "st-br-away");
    for (const key of ["agent", "open", "local", "engine", "full", "gpc", "clear", "history", "folder", "ask"]) {
      list.append(stEl("li", "", i18n("brs." + key)));
    }
    host.append(list);
    return () => {};
  }

  /** @param {any} host @param {any} can @returns {() => void} draws what may have changed */
  function stBrowserRows(host, can) {
    const send = (msg, o) => stSend({ type: "browser", ...msg }, o);
    const set = (key) => (value) => ({ type: "browser", act: "set", key, value: typeof value === "boolean" ? (value ? "on" : "off") : value });
    const row = (card, key, type, more) =>
      stSetting(card, {
        key: "browser:" + key, name: i18n("brs." + key), hint: i18n(`brs.${key}_hint`), scope: "app", type,
        read: () => (type === "switch" ? st.browser[key] === "on" : st.browser[key]), save: set(key), ...more,
      });

    if (st.browser.startError) {
      const why = stEl("p", "");
      why.setAttribute("role", "alert");
      stSay(why, i18n("brs.not_started", { detail: st.browser.startError }), "error");
      host.append(why);
    }

    row(stCard(host, ""), "agent", "switch");

    const main = stCard(host, i18n("brs.main"));
    const places = [row(main, "open", "select"), row(main, "local", "select")];
    row(main, "engine", "select", { options: st.browser.engines });
    row(main, "full", "switch");
    if (can.gpc) row(main, "gpc", "switch");

    const data = stCard(host, i18n("brs.data"));
    if (can.clear) stBrowserClear(data, send);
    const drawHistory = stBrowserHistory(data, send);
    const drawFolder = can.downloads ? stBrowserFolder(host, send, row) : () => {};

    return () => {
      const b = st.browser;
      places.forEach((r, i) => {
        const chosen = b[i ? "local" : "open"];
        const options = [["panel", i18n("brs.place.panel")], ["system", i18n("brs.place.system")], ...b.installed.map((x) => [x.exe, x.name])];
        // Chosen once and gone since: said, not shown as another one.
        if (!options.some(([value]) => value === chosen)) options.push([chosen, i18n("brs.place.gone", { name: chosen }), true]);
        stOptions(r.input, options);
      });
      drawHistory();
      drawFolder();
    };
  }

  /** The button was off while its work ran and lost the focus: it gets it back, unless the person has moved on. */
  function stRefocus(button) {
    const at = document.activeElement;
    if (!at || at === document.body) button.focus();
  }

  /** What to clear and for how long back; one question, which names it. */
  function stBrowserClear(card, send) {
    const head = stRow(card, { key: "browser:clear", name: i18n("brs.clear"), hint: i18n("brs.clear_hint"), scope: "app" });
    const form = stRow(card, { key: "browser:clear-what", name: i18n("brs.clear.what"), scope: "app", wide: true });
    form.row.hidden = true;
    form.row.stOpen = () => toggle(true);
    const boxes = ST_CLEAR.map((kind) => {
      const line = stEl("label", "st-br-kind");
      const box = stEl("input");
      box.type = "checkbox";
      box.checked = kind !== "site";
      box.setAttribute("data-kind", kind);
      const text = stEl("span", "st-row-text");
      text.append(stEl("span", "", i18n("brs.kind." + kind)), stEl("span", "st-row-hint", i18n(`brs.kind.${kind}_hint`)));
      line.append(box, text);
      form.control.append(line);
      return box;
    });
    const back = stEl("select", "st-input");
    back.setAttribute("data-hours", "");
    back.setAttribute("aria-label", i18n("brs.clear.since"));
    stOptions(back, ST_BACK.map((h) => [String(h), i18n("brs.back." + h)]));
    const kinds = () => boxes.filter((b) => b.checked).map((b) => b.getAttribute("data-kind"));
    const ask = () => {
      const names = kinds().map((k) => i18n("brs.kind." + k).toLowerCase()).join(", ");
      const what = i18n("brs.clear.sure", { what: names, since: i18n("brs.back." + back.value).toLowerCase() });
      return kinds().includes("site") ? what + " " + i18n("brs.clear.signins") : what;
    };
    const confirm = stConfirm(i18n("brs.clear.go"), ask, () => {
      send({ act: "clear", kinds: kinds(), hours: Number(back.value) }, {
        status: form.status, button: confirm.button, quiet: true,
        done: () => (stSay(form.status, i18n("brs.cleared"), "ok"), stRefocus(confirm.button)),
        failed: (error) => (stSay(form.status, i18n("brs.not_cleared", { detail: error }), "error"), stRefocus(confirm.button)),
      });
      stSay(form.status, i18n("brs.clearing"), "busy");
    });
    confirm.button.setAttribute("data-act", "browserClearGo");
    const actions = stEl("div", "st-actions st-br-go");
    actions.append(back, confirm.node);
    form.control.append(actions);
    // The question was about the choice that was there.
    for (const el of [...boxes, back]) {
      el.addEventListener("change", () => {
        confirm.back();
        confirm.button.disabled = !kinds().length;
      });
    }
    const open = stButton(i18n("brs.clear.open"), () => toggle(form.row.hidden));
    open.setAttribute("data-act", "browserClear");
    const toggle = (on) => {
      form.row.hidden = !on;
      open.setAttribute("aria-expanded", String(on));
    };
    toggle(false);
    head.control.append(open);
  }

  /** Where the panel has been: found, opened, forgotten. */
  function stBrowserHistory(card, send) {
    const head = stRow(card, { key: "browser:history", name: i18n("brs.history"), hint: i18n("brs.history_hint"), scope: "app" });
    const box = stEl("div", "st-br-history");
    const find = stEl("input", "st-input");
    find.type = "search";
    find.placeholder = i18n("brs.history.find");
    find.setAttribute("aria-label", i18n("brs.history.find"));
    find.setAttribute("data-history-search", "");
    const list = stEl("div", "st-picks");
    const none = stEl("p", "st-row-hint");
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    /** The place in the list the focus was at when its row was forgotten. */
    let at = -1;

    const clear = stConfirm(i18n("brs.history.clear"), i18n("brs.history.sure"), () =>
      send({ act: "clear", kinds: ["history"], hours: 0 }, {
        status, button: clear.button, quiet: true,
        done: () => stRefocus(clear.button),
        failed: (error) => (stSay(status, i18n("brs.not_cleared", { detail: error }), "error"), stRefocus(clear.button)),
      }));
    clear.button.setAttribute("data-act", "browserHistoryClear");
    const bar = stEl("div", "st-br-bar");
    bar.append(find, clear.node);
    box.append(bar, list, none, status);
    card.append(box);

    const make = (visit) => {
      const line = stEl("div", "st-br-visit");
      line.setAttribute("data-visit", visit.url);
      const open = stEl("button", "st-pick");
      open.type = "button";
      open.setAttribute("data-open-visit", "");
      open.append(stEl("span", "st-br-url"), stEl("span", "st-meta"));
      open.addEventListener("click", () => send({ act: "open", url: visit.url }, { status, quiet: true }));
      const drop = stButton("", () => {
        at = Array.from(list.children).indexOf(line);
        send({ act: "forget", url: visit.url }, { button: drop, status, quiet: true });
      }, "quiet");
      drop.innerHTML = orchIconMarkup("close", { size: "sm" });
      drop.setAttribute("data-forget", "");
      line.append(open, drop);
      return line;
    };
    const draw = () => {
      const all = st.browser.history;
      const q = find.value.trim().toLowerCase();
      const shown = all.filter((v) => (v.url + " " + v.title).toLowerCase().includes(q));
      stKeyed(list, shown, (v) => v.url, make, (line, v) => {
        const [url, when] = line.children[0].children;
        url.textContent = v.url;
        line.children[0].title = v.url;
        when.textContent = v.at ? new Date(v.at).toLocaleString(currentUiLang(), { dateStyle: "short", timeStyle: "short" }) : "";
        const name = i18n("brs.history.forget", { url: v.url });
        line.children[1].title = name;
        line.children[1].setAttribute("aria-label", name);
      });
      none.textContent = !all.length ? i18n("brs.history.none") : shown.length ? "" : i18n("st.search_none", { q: find.value.trim() });
      none.hidden = !none.textContent;
      bar.hidden = !all.length;
      if (at >= 0 && !list.contains(document.activeElement)) {
        const next = list.children[Math.min(at, list.children.length - 1)];
        (next ? next.children[1] : show).focus();
      }
      at = -1;
    };
    find.addEventListener("input", draw);
    const show = stButton(i18n("brs.history.show"), () => toggle(box.hidden));
    show.setAttribute("data-act", "browserHistory");
    const toggle = (on) => {
      box.hidden = !on;
      show.textContent = i18n(on ? "brs.history.hide" : "brs.history.show");
      show.setAttribute("aria-expanded", String(on));
    };
    toggle(false);
    head.control.append(show);
    return draw;
  }

  /** The folder, and whether to ask every time. @returns {() => void} */
  function stBrowserFolder(host, send, row) {
    const card = stCard(host, i18n("brs.downloads"));
    const folder = stRow(card, { key: "browser:folder", name: i18n("brs.folder"), hint: " ", scope: "app" });
    const act = (label, name, msg) => {
      const b = stButton(i18n(label), () => send(msg, { button: b, status: folder.status, quiet: true }));
      b.setAttribute("data-act", name);
      folder.control.append(b);
      return b;
    };
    const reset = act("brs.folder.reset", "browserFolderReset", { act: "set", key: "folder", value: "" });
    act("brs.folder.change", "browserFolder", { act: "folder" });
    row(card, "ask", "switch");
    let said = "";
    return () => {
      const { folder: path, folderError } = st.browser;
      folder.hint.textContent = path || i18n("brs.folder.system");
      reset.hidden = !path;
      // Only when it changes: the line also says how the last choice went.
      if (folderError !== said) {
        said = folderError;
        stSay(folder.status, said ? i18n("brs.folder.bad", { detail: said }) : "", "error");
      }
    };
  }
