  // ---- the account menu ------------------------------------------------------
  //
  // At the foot of the side menu: the theme, the zoom, the language and the way
  // into the settings. No name and no address: the core sends none.

  const accountMenu = createAccountMenu();

  function createAccountMenu() {
    const button = document.getElementById("rail-settings-btn");
    let popup = null;

    /** @param {string} label @param {string} value @param {[string, string][]} choices @param {(v: string) => void} choose */
    function select(label, value, choices, choose) {
      const row = UI.el("label", "mn-field");
      row.append(UI.el("span", "", label));
      const pick = UI.el("select", "mn-select");
      for (const [id, text] of choices) {
        const option = UI.el("option", "", text);
        option.value = id;
        pick.append(option);
      }
      pick.value = value;
      pick.addEventListener("change", () => choose(pick.value));
      row.append(pick);
      return row;
    }

    /** Theme and zoom go the way the settings page's own do, and it is told. */
    function themeRow() {
      const row = UI.el("div", "mn-field");
      row.append(UI.el("span", "", i18n("account.theme")));
      const seg = UI.el("div", "mn-seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", i18n("account.theme"));
      const buttons = ["system", "light", "dark"].map((id) => {
        const b = UI.el("button", "mn-seg-item", i18n("account.theme_" + id));
        b.type = "button";
        b.setAttribute("aria-pressed", String(savedTheme() === id));
        b.addEventListener("click", () => {
          chooseTheme(id);
          postToSettings({ type: "theme", theme: id });
          for (const other of buttons) other.setAttribute("aria-pressed", String(other === b));
        });
        return b;
      });
      seg.append(...buttons);
      row.append(seg);
      return row;
    }

    function open() {
      const box = UI.el("div", "mn-menu mn-account-menu");
      box.setAttribute("role", "dialog");
      box.setAttribute("aria-label", i18n("account.button"));
      const zoom = [["auto", i18n("account.zoom_auto")], ...SCALE_CHOICES.map((v) => [v, v + "%"])];
      const langs = [["", i18n("account.lang_auto")], ...UI_LANGUAGES.map((l) => [l.id, l.label])];
      const settings = UI.el("button", "mn-item");
      settings.type = "button";
      const icon = UI.el("span", "mn-item-icon");
      icon.innerHTML = orchIconMarkup("gear", { size: "sm" });
      settings.append(icon, UI.el("span", "mn-item-text", i18n("account.all_settings")));
      settings.addEventListener("click", () => {
        popup?.close();
        showRailSettings(true, "general");
      });
      box.append(
        themeRow(),
        select(i18n("account.zoom"), savedScale(), zoom, (v) => {
          chooseScale(v);
          postToSettings({ type: "scale", scale: savedScale() });
        }),
        select(i18n("account.language"), savedUiLang(), langs, (v) => {
          popup?.close();
          applyUiLanguageChoice(v);
          open();
        }),
        UI.el("hr", "mn-menu-line"),
        settings
      );
      popup = UI.popup(button, box, { onClose: () => (popup = null) });
      box.querySelector?.("button")?.focus();
    }

    button?.addEventListener?.("click", () => (popup ? popup.close() : open()));
    return { open };
  }
