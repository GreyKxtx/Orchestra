  // Application › Shortcuts: the table of 83-keys.js, by its groups. The keys are
  // only read here: what they are, whether they may be had and whose they are
  // already is the page around the frame's to say.

  const ST_KEY_GROUPS = ["chat", "project", "window"];

  /**
   * A button that listens for keys once it is pressed. It goes on listening
   * after keys that could not be had, so that others can be tried; Escape, a
   * second press and leaving the button end it. What is pressed before the last
   * keys have been answered is not heard: they may have been taken.
   * @param {any} button @param {(press: any, answered: () => void) => void} send
   */
  function stCatch(button, send) {
    let on = false;
    let waits = false;
    const listen = (ev) => {
      if (!button.isConnected) return stop();
      // The way on for the keyboard: it leaves the button, and that ends it.
      if (ev.key === "Tab" && !ev.ctrlKey && !ev.altKey && !ev.metaKey) return;
      // A modifier alone too: Alt would open the browser's menu.
      ev.preventDefault();
      ev.stopPropagation();
      if (ev.repeat || ev.isComposing || waits) return;
      if (ev.key === "Escape") return stop();
      if (["Control", "Shift", "Alt", "AltGraph", "Meta"].includes(ev.key)) return;
      waits = true;
      send({
        key: ev.key, code: ev.code, ctrlKey: ev.ctrlKey, altKey: ev.altKey, shiftKey: ev.shiftKey, metaKey: ev.metaKey,
        altGraph: Boolean(ev.getModifierState && ev.getModifierState("AltGraph")),
      }, () => (waits = false));
    };
    const start = () => {
      on = true;
      button.setAttribute("aria-pressed", "true");
      document.addEventListener("keydown", listen, true);
      stRender();
    };
    const stop = () => {
      if (!on) return;
      on = false;
      button.setAttribute("aria-pressed", "false");
      document.removeEventListener("keydown", listen, true);
      stRender();
    };
    button.addEventListener("click", () => (on ? stop() : start()));
    button.addEventListener("blur", stop);
    return { stop, on: () => on };
  }

  const shortcutsPage = stAppPage({
    id: "shortcuts",
    category: "application",
    title: "kbd.title",
    icon: "keys",
    rows(host) {
      host.append(stEl("p", "st-why", i18n("kbd.hint")));
      const send = (msg, o) => stSend({ type: "app", ...msg }, o);

      const cards = ST_KEY_GROUPS.map((group) => stCard(host, i18n("kbd.group." + group)));
      // The message field's own two, chosen on another page and said here as well.
      const field = ["send", "line"].map((key) => {
        const r = stRow(cards[0], { key: "app:keys." + key, name: i18n("kbd." + key), scope: "app" });
        const keys = stEl("kbd", "st-kbd");
        r.control.append(keys);
        return () => (keys.textContent = st.app.send[key]);
      });
      const go = stButton(i18n("kbd.in_general"), () => stOpen("common"), "quiet");
      go.setAttribute("data-act", "toGeneral");
      cards[0].children[0].querySelector(".st-row-control").prepend(go);

      const rows = st.app.keys.map(({ id, group, name: first }) => {
        const r = stRow(cards[ST_KEY_GROUPS.indexOf(group)], { key: "key:" + id, name: first, scope: "app" });
        const button = stButton("", undefined, "keys");
        const act = (icon, kind) => {
          const b = stButton("", () => {
            send({ act: kind, id }, { button: b, status: r.status, quiet: true, done: () => (said(""), button.focus()), failed: (why) => (said(why), stRefocus(b)) });
          }, "quiet");
          b.innerHTML = orchIconMarkup(icon, { size: "sm" });
          b.setAttribute("data-act", kind);
          return b;
        };
        const said = (why) => stSay(r.status, why, "error");
        const clear = act("close", "clearKey");
        const usual = act("reload", "resetKey");
        const taking = stCatch(button, (press, answered) => {
          send({ act: "press", id, press }, {
            status: r.status, quiet: true,
            done: () => (answered(), said(""), taking.stop()),
            failed: (why) => (answered(), said(why)),
          });
          stSay(r.status, i18n("st.saving"), "busy");
        });
        r.control.append(usual, clear, button);
        return () => {
          const row = st.app.keys.find((k) => k.id === id);
          const keys = row.keys || i18n("kbd.unset");
          // After a change of language the names come later than the page is built.
          const { name } = row;
          r.name.textContent = name;
          for (const [b, label] of [[clear, "kbd.clear"], [usual, "kbd.reset"]]) {
            b.title = i18n(label, { name });
            b.setAttribute("aria-label", b.title);
          }
          button.textContent = taking.on() ? i18n("kbd.press") : keys;
          button.setAttribute("aria-label", taking.on() ? i18n("kbd.press") : i18n("kbd.change", { name, keys }));
          button.classList.toggle("st-unset", !row.keys && !taking.on());
          clear.hidden = !row.keys;
          usual.hidden = !row.own;
        };
      });

      const all = stCard(host, "");
      const back = stRow(all, { key: "app:keys.all", name: i18n("kbd.reset_all"), hint: i18n("kbd.reset_all_hint"), scope: "app" });
      const confirm = stConfirm(i18n("kbd.reset_all"), i18n("kbd.reset_all_sure"), () =>
        send({ act: "resetKeys" }, { button: confirm.button, status: back.status, done: () => host.querySelector(".st-btn-keys").focus() }));
      confirm.button.setAttribute("data-act", "resetKeys");
      back.control.append(confirm.node);

      return () => {
        for (const draw of [...field, ...rows]) draw();
        // Nothing to restore while all are the usual ones.
        all.parentNode.hidden = !st.app.keys.some((k) => k.own);
      };
    },
  });
