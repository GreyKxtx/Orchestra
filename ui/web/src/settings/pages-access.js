  // Agent › Default access: the level a new chat starts with. Which chats are
  // new, and what an untrusted folder gets, is 67-chat-access.js.

  const accessPage = stAppPage({
    id: "access",
    category: "agent",
    title: "dfl.title",
    icon: "shield",
    rows(host) {
      const card = stCard(host, "");
      const LEVELS = {
        "": ["sliders", "dfl.menu", "dfl.menu_hint"],
        ask: ["access-ask", "access.ask.label", "access.ask.hint"],
        auto: ["access-auto", "access.auto.label", "access.auto.hint"],
        full: ["access-full", "access.full.label", "access.full.hint"],
      };
      /** The question about full access, while it is open. */
      let release = () => {};
      let choose = () => {};
      const level = stAppSetting(card, "access", {
        name: i18n("dfl.level"), wide: true, read: () => st.app.access, save: (value) => ({ type: "app", act: "access", level: value }),
        make: () =>
          stRadios(Object.keys(LEVELS).map((v) => [v, ""]), {
            className: "st-levels",
            item: "st-level",
            draw(button, v) {
              const [icon, name, hint] = LEVELS[v];
              const ico = stEl("span", "st-ico");
              ico.innerHTML = orchIconMarkup(icon, { size: "sm" });
              const text = stEl("span", "st-item-text");
              text.append(stEl("span", "", i18n(name)), stEl("span", "st-level-hint", i18n(hint)));
              button.append(ico, text, stEl("span", "st-level-mark"));
            },
            may(v, go) {
              leave();
              if (v !== "full") return true;
              choose = go;
              level.control.append(sure);
              release = stCloser(() => (leave(), back()), sure);
              // On the way back: the key that asked the question can still be down.
              no.focus();
              return false;
            },
          }),
      });
      const back = () => level.input.querySelector('[data-value="full"]').focus();
      const leave = () => {
        release();
        release = () => {};
        sure.remove();
      };
      const sure = stEl("div", "st-sure");
      sure.setAttribute("role", "alertdialog");
      const words = stEl("p", "", i18n("dfl.full_sure"));
      words.id = "st-access-sure";
      sure.setAttribute("aria-labelledby", words.id);
      const yes = stButton(i18n("access.confirm.yes"), () => (leave(), back(), choose()), "danger");
      yes.setAttribute("data-yes", "");
      const no = stButton(i18n("access.confirm.no"), () => (leave(), back()));
      no.setAttribute("data-no", "");
      const actions = stEl("div", "st-sure-actions");
      actions.append(no, yes);
      sure.append(words, actions);

      const about = stCard(host, i18n("dfl.about"), "st-notes");
      for (const key of ["new_only", "in_chat"]) about.append(stEl("p", "", i18n("dfl." + key)));
      const trust = stEl("p", "");
      about.append(trust, stEl("p", "", i18n("dfl.restart")));
      return () => {
        const t = st.host.trust;
        trust.textContent = t && t.enforced && !t.trusted ? i18n("dfl.trust_now", { name: st.workspace.name }) : i18n("dfl.trust");
      };
    },
  });
