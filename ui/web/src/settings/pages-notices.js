  // Application › Notices: what a chat out of sight tells of, and whether the
  // system says it too while the window is not in front (82-notify.js).

  const noticesPage = stAppPage({
    id: "notices",
    category: "application",
    title: "ntf.title",
    icon: "bell",
    rows(host) {
      const when = stCard(host, i18n("ntf.when"));
      for (const key of ["ask", "done"]) {
        stAppSetting(when, key, { name: i18n("ntf." + key), hint: i18n(`ntf.${key}_hint`), type: "switch", read: () => st.app.notices[key] });
      }
      when.after(stEl("p", "st-why", i18n("ntf.when_hint")));

      const out = stCard(host, i18n("ntf.out"));
      const { where } = st.app.notices.system;
      if (where === "none") {
        stRow(out, { key: "app:system", name: i18n("ntf.system"), hint: i18n("ntf.none"), scope: "app" });
        return;
      }
      const system = stAppSetting(out, "system", {
        name: i18n("ntf.system"), hint: i18n("ntf.system_" + where), type: "switch", read: () => st.app.notices.system.on,
      });
      let said = false;
      return () => {
        // For as long as it is so, and not only after the press that met it.
        const { refused } = st.app.notices.system;
        if (refused) stSay(system.status, i18n("ntf.refused"), "error");
        else if (said) stSay(system.status, "");
        said = refused;
      };
    },
  });
