  // Application › General: the language, what a project opens with, the key that
  // sends. The page around the frame keeps them (68-app-settings.js); `st.app`
  // is what it last said. "general" is taken: to the rest of the application it
  // means the settings wherever they were left.

  const generalPage = stAppPage({
    id: "common",
    category: "application",
    title: "gen.title",
    icon: "gear",
    rows(host) {
      const main = stCard(host, "");
      // A language names itself in its own language.
      stSetting(main, {
        key: "uiLanguage", name: i18n("set.lang.title"), hint: i18n("set.lang.hint"), scope: "app", type: "select",
        options: [["", i18n("set.lang.auto")], ...UI_LANGUAGES.map((l) => [l.id, l.label])],
        read: () => (typeof window.__ORCH_LANG === "string" ? window.__ORCH_LANG : ""),
        // Kept, it comes back as the window's language, and the pages are built anew in it.
        save: (lang) => ({ type: "setLanguage", lang }),
      });
      stAppSetting(main, "start", {
        name: i18n("gen.start"), hint: i18n("gen.start_hint"), read: () => st.app.start,
        make: () => stRadios([["new", i18n("gen.start.new")], ["last", i18n("gen.start.last")]]),
      });

      const field = stCard(host, i18n("gen.field"));
      const send = stAppSetting(field, "send", {
        name: i18n("gen.send"), hint: " ", read: () => st.app.send.value,
        make: () => stRadios([["enter", "Enter"], ["ctrl", st.app.send.ctrl]]),
      });
      return () => {
        send.hint.textContent = i18n("gen.send_hint", { keys: st.app.send.line });
      };
    },
  });
