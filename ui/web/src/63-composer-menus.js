  // The message field's controls: what stands where in its bottom row, and the
  // menus they open. State and its setters belong to the shared renderer
  // (chat-src/06-composer.js): a menu reads them when it is drawn and keeps
  // nothing of its own, so it cannot disagree with what the next turn sends.
  composerMenus = (() => {
    const left = document.getElementById("toolbar-left");
    const right = document.getElementById("toolbar-right");
    if (!left?.append || !left.contains || !right || !modelPill || !contextBtn) return null;

    // ---- the bottom row -------------------------------------------------------

    // The page's markup is the editor's, where these stand differently.
    left.append(...[attachBtn, modeBtn, accessBtn].filter(Boolean));
    right.append(...[document.getElementById("cost-wrap"), document.getElementById("context-wrap"), modelPill, sendBtn].filter(Boolean));
    // Effort is a switch in the models' menu, roles a view of their own.
    for (const gone of [effortBtn, orchConfigBtn]) gone?.classList.add("cp-moved");
    const percent = UI.el("span", "cp-pct");
    contextBtn.append(percent);
    const pillLogo = UI.el("span", "cp-logo");
    modelPill.prepend(pillLogo);
    const pillEffort = UI.el("span", "cp-effort");
    modelPill.insertBefore(pillEffort, modelPill.querySelector(".chev"));
    let logoOf = null;

    function drawRow() {
      const known = ctxState.prompt > 0 && ctxState.limitKnown;
      const share = Math.min(100, Math.round((ctxState.prompt / Math.max(1, ctxState.limit)) * 100));
      percent.textContent = known ? share + "%" : "";
      contextBtn.title = known ? i18n("ctx.pct_full", { n: share }) : i18n("ctx.title");
      contextBtn.dataset.full = String(known && share >= 85);
      // Read aloud also where a narrow row leaves only the icon.
      modeBtn?.setAttribute("aria-label", `${i18n("mode.menu")}: ${i18n("mode.name." + modeId)}`);
      accessBtn?.setAttribute("aria-label", `${i18n("access.section")}: ${i18n(currentAccess().labelKey)}`);
      contextBtn.setAttribute("aria-label", contextBtn.title);
      const llm = peekProjectState(currentProjectId)?.llm;
      const key = modeId === "orchestra" || !currentModel ? "" : (llm && llm.provider) || "";
      if (key !== logoOf) {
        logoOf = key;
        pillLogo.replaceChildren(...(key ? [providerLogo({ key }, "cp-logo-img")] : []));
      }
      const effort = EFFORTS.find((e) => e.id === effortId);
      pillEffort.textContent = effort && effort.id !== "medium" ? i18n(effort.labelKey) : "";
      modelPill.title = [modelLabelEl?.title || "", effort ? `${i18n("effort.head")}: ${i18n(effort.labelKey)}` : ""].filter(Boolean).join("\n");
    }

    // ---- one popup at a time --------------------------------------------------

    const picker = createModelPicker();
    /** @type {{ which: string, close: () => void, draw: () => void } | null} */
    let shown = null;

    const button = (cls, text) => {
      const b = UI.el("button", cls, text);
      b.type = "button";
      return b;
    };

    // A click in a menu is not one on the page: that closes every menu.
    const keepClick = (e) => e.stopPropagation();

    /**
     * @param {string} which @param {any} anchor @param {any} node @param {() => void} draw
     * @param {{ align?: "start" | "end", onClose?: () => void }} [opts]
     */
    function show(which, anchor, node, draw, opts = {}) {
      node.addEventListener("click", keepClick);
      draw();
      const popup = UI.popup(anchor, node, {
        align: opts.align,
        onClose: () => {
          if (shown?.which === which) shown = null;
          opts.onClose?.();
        },
      });
      shown = { which, close: popup.close, draw };
    }

    /** Arrows go over what can be pressed. @param {any} node */
    function arrows(node) {
      node.addEventListener("keydown", (e) => {
        const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
        if (!by && e.key !== "Home" && e.key !== "End") return;
        const all = walkButtons(node);
        if (!all.length) return;
        e.preventDefault();
        const at = all.indexOf(document.activeElement);
        const to = e.key === "Home" ? 0 : e.key === "End" ? all.length - 1 : (at + by + all.length) % all.length;
        all[to].focus();
      });
    }
    const walkButtons = (node) => Array.from(node.querySelectorAll("button")).filter((b) => !b.disabled);

    /**
     * A line of a menu: an icon, a name, what it means, and a tick or a switch.
     * @param {{ icon?: string, name: string, about?: string, on?: boolean, role: string, run: () => void, key?: string }} o
     */
    function item(o) {
      const b = button("cp-item");
      b.setAttribute("role", o.role);
      if (o.key) b.dataset.key = o.key;
      if (o.on !== undefined) b.setAttribute("aria-checked", String(o.on));
      const icon = UI.el("span", "cp-ico");
      if (o.icon) icon.innerHTML = orchIconMarkup(o.icon, { size: "md" });
      const text = UI.el("span", "cp-text");
      text.append(UI.el("span", "cp-name", o.name));
      if (o.about) text.append(UI.el("span", "cp-about", o.about));
      const end = UI.el("span", o.role === "menuitemcheckbox" ? "cp-switch" : "cp-tick");
      if (o.role === "menuitemradio" && o.on) end.innerHTML = orchIconMarkup("check", { size: "md" });
      if (o.role === "menuitem") end.innerHTML = orchIconMarkup("chevron-right", { size: "sm" });
      b.append(icon, text, end);
      b.addEventListener("click", o.run);
      return b;
    }

    /** Draw a menu's lines anew with the focus on the same one. */
    function fill(node, items) {
      const key = document.activeElement?.dataset?.key;
      const held = node.contains(document.activeElement);
      node.replaceChildren(...items);
      if (held) (walkButtons(node).find((b) => b.dataset.key === key) || walkButtons(node)[0])?.focus();
    }

    const heading = (text) => UI.el("div", "cp-head", text);
    const rule = () => UI.el("div", "cp-rule");

    // ---- modes ------------------------------------------------------------------

    function openModes() {
      const node = UI.el("div", "cp-menu cp-modes");
      node.setAttribute("role", "menu");
      node.setAttribute("aria-label", i18n("mode.menu"));
      arrows(node);
      const extra = MODE_GROUPS[1].ids;
      let more = extra.includes(modeId);
      const line = (id) => {
        const mode = MODES.find((m) => m.id === id);
        return item({
          key: id, icon: mode.icon, name: i18n("mode.name." + id), about: i18n("mode.about." + id), on: modeId === id, role: "menuitemradio",
          run: () => {
            shown?.close();
            chooseMode(id);
          },
        });
      };
      const draw = () => {
        const items = MODE_GROUPS[0].ids.map(line);
        items.push(rule());
        if (more) items.push(heading(i18n("mode.group.more")), ...extra.map(line));
        else {
          const names = extra.map((id) => i18n("mode.name." + id)).join(", ");
          items.push(item({
            key: "more", icon: "dots", name: i18n("mode.group.more"), about: names, role: "menuitem",
            run: () => {
              more = true;
              draw();
              walkButtons(node).find((b) => b.dataset.key === extra[0])?.focus();
            },
          }));
        }
        items.push(rule(), item({
          key: "roles", icon: "sliders", name: i18n("mp.roles"), about: i18n("mp.roles_hint"), role: "menuitem",
          run: () => openRoles(),
        }));
        fill(node, items);
      };
      show("mode", modeBtn, node, draw);
      walkButtons(node).find((b) => b.dataset.key === modeId)?.focus();
    }

    // ---- access -----------------------------------------------------------------

    function openAccess() {
      const node = UI.el("div", "cp-menu cp-access");
      node.setAttribute("aria-label", i18n("access.menu_title"));
      arrows(node);
      let asking = false;
      const settle = () => {
        shown?.close();
        accessBtn?.focus();
      };
      const drawQuestion = () => {
        node.setAttribute("role", "alertdialog");
        const no = button("cp-btn", i18n("access.confirm.no"));
        const yes = button("cp-btn cp-btn-warn", i18n("access.confirm.yes"));
        no.dataset.key = "no";
        yes.dataset.key = "yes";
        no.addEventListener("click", settle);
        yes.addEventListener("click", () => {
          host.setState({ ...(host.getState() || {}), fullAccessOk: true });
          settle();
          chooseAccess("auto");
        });
        const row = UI.el("div", "cp-btns");
        row.append(no, yes);
        fill(node, [
          UI.el("div", "cp-title", i18n("access.confirm.title")),
          UI.el("p", "cp-say", i18n("access.confirm.body")),
          UI.el("p", "cp-say", i18n("access.confirm.taint")),
          row,
        ]);
      };
      const steps = [
        ["browser", "access.browser", () => browserOn],
        ["drive", "access.browser.drive", () => browserDriveOn],
        ["eval", "access.browser.eval", () => browserEvalOn],
      ];
      const draw = () => {
        if (asking) return drawQuestion();
        node.setAttribute("role", "menu");
        fill(node, [
          heading(i18n("access.menu_title")),
          ...ACCESS_MODES.map((m) => item({
            key: m.id, icon: m.icon, name: i18n(m.labelKey), about: i18n(m.hintKey), on: accessId === m.id, role: "menuitemradio",
            run: () => {
              // Asked once for a window: it holds for every chat in it.
              if (m.id === "auto" && accessId !== "auto" && !host.getState()?.fullAccessOk) {
                asking = true;
                draw();
                walkButtons(node)[0].focus();
                return;
              }
              settle();
              chooseAccess(m.id);
            },
          })),
          rule(),
          heading(i18n("access.browser.label")),
          ...steps.map(([step, key, on]) => item({
            key: step, icon: step === "browser" ? "access-browser" : "", name: i18n(key + (step === "browser" ? ".look" : ".label")),
            about: i18n(key + ".hint"), on: on(), role: "menuitemcheckbox", run: () => toggleBrowserStep(step),
          })),
        ]);
      };
      show("access", accessBtn, node, draw);
      walkButtons(node).find((b) => b.dataset.key === accessId)?.focus();
    }

    // ---- roles, in Orchestra mode -----------------------------------------------

    function openRoles() {
      const node = UI.el("div", "cp-menu cp-roles");
      node.setAttribute("role", "dialog");
      node.setAttribute("aria-label", i18n("mp.roles"));
      const rows = UI.el("div", "cp-role-list");
      const effort = effortSwitch();
      const main = button("mp-link");
      const setup = button("mp-link");
      main.addEventListener("click", () => {
        shown?.close();
        picker.open(modelPill);
      });
      setup.addEventListener("click", () => {
        shown?.close();
        host.postMessage({ type: "openOrchestraSettings" });
      });
      const foot = UI.el("div", "mp-foot");
      foot.append(effort, main, setup);
      const title = heading("");
      node.append(title, rows, foot);
      const draw = () => {
        title.textContent = i18n("mp.roles");
        main.textContent = i18n("mp.main");
        setup.textContent = i18n("orch.configure");
        effort.redraw();
        const info = orchestraRolesInfo;
        if (!info || info.error || !info.roles.length) {
          rows.replaceChildren(UI.el("p", "cp-say", (info && info.error) || i18n(info ? "orch.not_set" : "orch.loading_map")));
          return;
        }
        rows.replaceChildren(...info.roles.map((r) => {
          const row = UI.el("div", "cp-role");
          const models = orchRoleModels(r);
          const names = UI.el("span", "cp-role-models", models.join(", ") || i18n("orch.not_set"));
          names.title = names.textContent;
          row.append(UI.el("span", "cp-role-name", orchRoleName(r) + (r.tier ? ` · ${r.tier}` : "")), names);
          return row;
        }));
      };
      show("roles", modelPill, node, draw, { align: "end" });
      main.focus();
      host.postMessage({ type: "listOrchestraRoles" });
    }

    // ---- context ------------------------------------------------------------------

    /** Why compacting has to wait, or "". */
    function noCompact() {
      if (busy) return i18n("ctx.compact_busy");
      if (!document.getElementById("messages")?.querySelector(".msg") && ctxState.prompt <= 0) return i18n("ctx.compact_empty");
      return "";
    }

    function openContext() {
      const node = UI.el("div", "cp-menu cp-context");
      node.setAttribute("role", "dialog");
      node.setAttribute("aria-label", i18n("ctx.menu_title"));
      const head = UI.el("div", "cp-ctx-head");
      const bar = UI.el("div", "cp-ctx-bar");
      const note = UI.el("p", "cp-say");
      const rows = UI.el("div", "cp-ctx-rows");
      const act = button("cp-item cp-compact");
      act.addEventListener("click", () => {
        if (act.getAttribute("aria-disabled") !== "true") void compactChat();
      });
      node.append(head, bar, note, rows, act);
      /** Light up a part in the bar and in the list at once. */
      const light = (key) => {
        for (const el of [...bar.children, ...rows.children]) el.dataset.lit = String(Boolean(key) && el.dataset.part === key);
      };
      for (const area of [bar, rows]) {
        area.addEventListener("pointerover", (e) => light(e.target.closest("[data-part]")?.dataset.part || ""));
        area.addEventListener("pointerleave", () => light(""));
      }
      const count = (n) => Math.round(n).toLocaleString(currentUiLang());
      const draw = () => {
        const { prompt, limit, limitKnown, estimated } = ctxState;
        const parts = contextParts().sort((a, b) => b.tokens - a.tokens);
        const total = (estimated ? "~" : "") + count(prompt);
        head.replaceChildren(
          UI.el("span", "cp-title", i18n("ctx.menu_title")),
          UI.el("span", "cp-num", prompt > 0 ? (limitKnown ? i18n("ctx.of", { used: total, limit: count(limit) }) : total) : "")
        );
        bar.hidden = prompt <= 0;
        // Without a window the bar is the prompt alone, by its parts.
        const whole = limitKnown ? Math.max(limit, prompt) : prompt;
        UI.list(bar, parts, (p) => p.key + p.label, () => UI.el("span", "cp-ctx-seg"), (el, p) => {
          el.dataset.part = p.key + p.label;
          el.style.setProperty("--cp-share", (p.tokens / Math.max(1, whole)) * 100 + "%");
        });
        note.textContent =
          prompt <= 0
            ? i18n("ctx.empty")
            : [limitKnown ? i18n("ctx.free", { n: count(Math.max(0, limit - prompt)) }) : i18n("ctx.no_window"), i18n(estimated ? "ctx.is_estimate" : "ctx.is_measured")].join(" ");
        const top = parts.length ? parts[0].tokens : 1;
        UI.list(rows, parts, (p) => p.key + p.label, () => {
          const row = UI.el("div", "cp-ctx-row");
          row.append(UI.el("span", "cp-ctx-name"), UI.el("span", "cp-ctx-line"), UI.el("span", "cp-num"));
          return row;
        }, (row, p) => {
          row.dataset.part = p.key + p.label;
          row.children[0].textContent = p.label;
          row.children[1].style.setProperty("--cp-share", (p.tokens / Math.max(1, top)) * 100 + "%");
          row.children[2].textContent = count(p.tokens);
        });
        const running = compacting.has(projectState(currentProjectId).sessionId);
        const reason = running ? "" : noCompact();
        // Kept in the tab order: why it cannot be pressed is read there.
        act.setAttribute("aria-disabled", String(running || Boolean(reason)));
        const icon = UI.el("span", "cp-ico");
        icon.innerHTML = orchIconMarkup("collapse", { size: "md" });
        const text = UI.el("span", "cp-text");
        text.append(UI.el("span", "cp-name", i18n(running ? "ctx.compacting" : "ctx.compact")), UI.el("span", "cp-about", reason || i18n("ctx.compact_hint")));
        act.replaceChildren(icon, text);
      };
      show("context", contextBtn, node, draw, { align: "end" });
      act.focus({ preventScroll: true });
    }

    // ---- spend --------------------------------------------------------------------

    function openCost() {
      if (!costBtn || !costPopover) return;
      // The renderer fills this node by its id, so it is lent and put back.
      const home = costPopover.parentNode;
      costPopover.classList.remove("hidden");
      show("cost", costBtn, costPopover, () => {}, {
        align: "end",
        onClose: () => {
          costPopover.classList.add("hidden");
          home.append(costPopover);
        },
      });
    }

    // ---- the seam --------------------------------------------------------------------

    const menus = {
      /** @param {string} which @param {string} [why] */
      open(which, why) {
        const again = which === "model" ? picker.isOpen() || shown?.which === "roles" : shown?.which === which;
        closeMenus();
        if (again && !why) return;
        if (which === "mode") openModes();
        else if (which === "access") openAccess();
        else if (which === "context") openContext();
        else if (which === "cost") openCost();
        // A turn that waits for a model needs the models, whatever the mode.
        else if (modeId === "orchestra" && !why) openRoles();
        else picker.open(modelPill, why);
      },
      redraw() {
        drawRow();
        picker.redraw();
        shown?.draw();
      },
      close() {
        picker.close();
        shown?.close();
      },
    };
    drawRow();
    return menus;
  })();
