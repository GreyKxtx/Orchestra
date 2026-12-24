  // Keep the existing controls and their command/permission handlers. The
  // popover only arranges them and never owns a second copy of their state.
  function composerOptions(node, action) {
    const panel = node("div", "studio-options");
    if (!panel.showPopover) return { close() {}, translate() {} };
    panel.popover = "auto";
    panel.setAttribute("role", "group");
    const button = action("sliders", "", () => closeMenus());
    button.classList.add("studio-options-trigger");
    button.popoverTargetElement = panel;
    const summary = node("span", "");
    button.append(summary);
    let parentControl;
    function goBack(e) {
      e.preventDefault();
      e.stopPropagation();
      closeMenus();
      parentControl?.focus();
    }
    const back = action("arrow-left", "", goBack, true);
    back.classList.add("studio-back");
    panel.append(back);
    panel.addEventListener("keydown", e => {
      const open = panel.querySelector(".menu.open");
      if (e.key === "Escape" && open) goBack(e);
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      const buttons = [...(open || panel).querySelectorAll("button")].filter(b => b.offsetHeight && !b.disabled);
      if (!buttons.length) return;
      e.preventDefault();
      const index = buttons.indexOf(document.activeElement);
      const next = index + (e.key === "ArrowDown" ? 1 : -1);
      buttons[(next + buttons.length) % buttons.length].focus();
    });
    const rows = [];
    for (const [id, key] of [["mode","studio.mode"],["effort","studio.effort"],["access","studio.access"],["orch-config","studio.advanced"]]) {
      const control = document.getElementById(id + "-btn");
      const menu = document.getElementById(id + "-menu");
      const row = node("div","studio-control");
      const label = node("span","studio-key");
      control.prepend(label);
      row.append(control);
      if (menu) {
        row.append(menu);
        control.addEventListener("click", () => {
          parentControl = control;
          back.querySelector("span").textContent = i18n(key);
          panel.scrollTop = 0;
          menu.scrollTop = 0;
          back.focus({preventScroll:true});
        });
        menu.addEventListener("click", () => {
          if (!menu.classList.contains("open")) control.focus({preventScroll:true});
        });
      } else control.addEventListener("click", () => panel.hidePopover());
      rows.push({label,key});
      panel.append(row);
    }
    document.body.append(panel);
    document.getElementById("toolbar-left").prepend(button);
    // Dismiss only our submenu. A click outside may already have opened the model picker.
    panel.onbeforetoggle = e => {
      if (e.newState === "closed" && panel.querySelector(".menu.open")) closeMenus();
    };
    panel.ontoggle = e => {
      const open = e.newState === "open";
      button.setAttribute("aria-expanded", String(open));
      if (browserViewActive()) placeBrowser();
    };
    const update = () => {
      const values = ["mode","effort","access"].map(id => document.getElementById(id + "-label").textContent);
      summary.textContent = values[0];
      button.dataset.auto = String(document.getElementById("access-btn").dataset.access === "auto");
      if (button.dataset.auto === "true") summary.textContent += " · " + values[2];
      button.title = i18n("studio.options") + " · " + values.join(" / ");
      button.setAttribute("aria-label",button.title);
    };
    new MutationObserver(update).observe(panel,{subtree:true,childList:true,characterData:true,attributes:true,attributeFilter:["data-access"]});
    return {
      translate() {
        back.title = i18n("studio.back");
        back.setAttribute("aria-label", back.title);
        panel.setAttribute("aria-label",i18n("studio.options"));
        for (const row of rows) row.label.textContent = i18n(row.key);
        update();
      },
      close() { if (panel.matches(":popover-open")) panel.hidePopover(); }
    };
  }
