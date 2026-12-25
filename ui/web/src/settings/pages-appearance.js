  // Application › Appearance: this window's look, kept on this computer. The
  // parent stores the choice and echoes it, so the chat and this frame agree.

  /** Choices of which one is checked. */
  function stChoices(host, attr, label, values, name, onPick) {
    const seg = stEl("div", "st-seg");
    seg.setAttribute("role", "radiogroup");
    seg.setAttribute("aria-label", label);
    for (const v of values) {
      const b = stEl("button", "st-seg-btn", name(v));
      b.type = "button";
      b.setAttribute("role", "radio");
      b.setAttribute(attr, v);
      b.addEventListener("click", () => onPick(v));
      seg.appendChild(b);
    }
    host.appendChild(seg);
  }

  const appearancePage = {
    id: "appearance",
    category: "application",
    title: "set.nav.appearance",
    icon: "sun",
    scope: "app",
    build(host) {
      const card = stCard(host, "");
      const theme = stRow(card, { key: "theme", name: i18n("set.appear.theme_aria"), hint: i18n("set.appear.system_hint"), scope: "app" });
      stChoices(theme.control, "data-theme-choice", i18n("set.appear.theme_aria"), ["system", "light", "dark"],
        (v) => i18n("set.appear." + v), (v) => {
          stSetTheme(v);
          vscode.postMessage({ type: "setTheme", theme: v });
        });
      const scale = stRow(card, { key: "scale", name: i18n("set.appear.scale"), hint: i18n("set.appear.scale_sub"), scope: "app", wide: true });
      stChoices(scale.control, "data-scale-choice", i18n("set.appear.scale"), ST_SCALES,
        (v) => (v === "auto" ? i18n("set.appear.auto") : v + "%"), (v) => {
          stSetScale(v);
          vscode.postMessage({ type: "setScale", scale: v });
        });
      return () => {
        theme.hint.textContent = i18n("set.appear." + stTheme + "_hint");
        // Built off the page, then marked: the rows are not there to be found before.
        for (const b of Array.from(host.querySelectorAll("[data-theme-choice]"))) {
          b.setAttribute("aria-checked", b.getAttribute("data-theme-choice") === stTheme ? "true" : "false");
        }
        for (const b of Array.from(host.querySelectorAll("[data-scale-choice]"))) {
          b.setAttribute("aria-checked", b.getAttribute("data-scale-choice") === stScale ? "true" : "false");
        }
      };
    },
  };
