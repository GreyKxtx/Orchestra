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
      putText(percent, known ? share + "%" : "");
      contextBtn.title = known ? i18n("ctx.pct_full", { n: share }) : i18n("ctx.title");
      contextBtn.dataset.full = String(known && share >= 85);
      // Read aloud also where a narrow row leaves only the icon.
      modeBtn?.setAttribute("aria-label", `${i18n("mode.menu")}: ${i18n("mode.name." + modeId)}`);
      contextBtn.setAttribute("aria-label", contextBtn.title);
      const llm = chatModel.here();
      const key = modeId === "orchestra" || !currentModel ? "" : (llm && llm.provider) || "";
      if (key !== logoOf) {
        logoOf = key;
        pillLogo.replaceChildren(...(key ? [providerLogo({ key }, "cp-logo-img")] : []));
      }
      const effort = EFFORTS.find((e) => e.id === effortId);
      const reasons = modeId === "orchestra" || !llm || llm.reasoning === false ? "" : llm.effort;
      const level = REASONING.find(([id]) => id === (REASONING_BETWEEN[reasons] || reasons));
      const said = [reasons && level ? i18n(level[1]) : "", effort && effort.id !== "medium" ? i18n(effort.labelKey) : ""];
      putText(pillEffort, said.filter(Boolean).join(" · "));
      modelPill.title = [modelLabelEl?.title || "", said[0] ? `${i18n("reasoning.head")}: ${said[0]}` : "", effort ? `${i18n("effort.head")}: ${i18n(effort.labelKey)}` : ""].filter(Boolean).join("\n");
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
    // Enter still held from the press that opened the menu takes no line of it.
    const dropHeld = (e) => {
      if (e.key === "Enter" && e.repeat) e.preventDefault();
    };

    /**
     * @param {string} which @param {any} anchor @param {any} node @param {() => void} draw
     * @param {{ align?: "start" | "end", onClose?: () => void }} [opts]
     */
    function show(which, anchor, node, draw, opts = {}) {
      node.addEventListener("click", keepClick);
      node.addEventListener("keydown", dropHeld);
      draw();
      let gone = false;
      const popup = UI.popup(anchor, node, {
        align: opts.align,
        onClose: () => {
          gone = true;
          if (shown?.which === which) shown = null;
          opts.onClose?.();
        },
      });
      // The button may be hidden: then it has closed before this line.
      if (!gone) shown = { which, close: popup.close, draw };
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
     * One line of a menu, by its key. With a role it is a button: an icon, a
     * name, what it means, and a tick or a switch. Without one it is text of a
     * class, with buttons in it when there are any.
     * @typedef {{ key: string, cls?: string, text?: string, buttons?: { key: string, cls: string, text: string, run: () => void }[],
     *   role?: string, icon?: string, about?: string, on?: boolean, run?: () => void }} Line
     */

    /** What each button does now. @type {WeakMap<any, () => void>} */
    const does = new WeakMap();

    /** @param {string} cls @param {string} key */
    function acting(cls, key) {
      const b = button(cls);
      b.dataset.key = key;
      b.addEventListener("click", () => does.get(b)?.());
      return b;
    }

    /** @param {Line} o */
    function makeLine(o) {
      if (!o.role) {
        const node = UI.el("div", o.cls);
        if (o.buttons) node.append(UI.el("span", "cp-line-text"), ...o.buttons.map((x) => acting(x.cls, x.key)));
        return node;
      }
      const b = acting("cp-item", o.key);
      b.setAttribute("role", o.role);
      const icon = UI.el("span", "cp-ico");
      if (o.icon) icon.innerHTML = orchIconMarkup(o.icon, { size: "md" });
      const text = UI.el("span", "cp-text");
      text.append(UI.el("span", "cp-name"), UI.el("span", "cp-about"));
      const end = UI.el("span", o.role === "menuitemcheckbox" ? "cp-switch" : "cp-tick");
      if (o.role === "menuitem") end.innerHTML = orchIconMarkup("chevron-right", { size: "sm" });
      b.append(icon, text, end);
      return b;
    }

    /** @param {any} node @param {Line} o */
    function updateLine(node, o) {
      if (!o.role) {
        putText(o.buttons ? node.children[0] : node, o.text || "");
        (o.buttons || []).forEach((x, i) => {
          putText(node.children[i + 1], x.text);
          does.set(node.children[i + 1], x.run);
        });
        return;
      }
      does.set(node, o.run);
      const [, text, end] = node.children;
      putText(text.children[0], o.text);
      putText(text.children[1], o.about || "");
      if (o.on === undefined) return;
      const on = String(o.on);
      if (node.getAttribute("aria-checked") === on) return;
      node.setAttribute("aria-checked", on);
      if (o.role === "menuitemradio") end.innerHTML = o.on ? orchIconMarkup("check", { size: "md" }) : "";
    }

    /**
     * Draw a menu's lines. A line that stays is the same node: the answer
     * streams under an open menu, and a button replaced between the press and
     * the release gets no click.
     * @param {any} node @param {Line[]} lines
     */
    function fill(node, lines) {
      const held = node.contains(document.activeElement);
      UI.list(node, lines, (o) => o.key, makeLine, updateLine);
      // The line the focus was on is gone.
      if (held && !node.contains(document.activeElement)) walkButtons(node)[0]?.focus();
    }

    /** @param {string} key @param {string} text @returns {Line} */
    const heading = (key, text) => ({ key: "head-" + key, cls: "cp-head", text });
    /** @param {string} key @returns {Line} */
    const rule = (key) => ({ key: "rule-" + key, cls: "cp-rule" });

    // ---- modes ------------------------------------------------------------------

    function openModes() {
      const node = UI.el("div", "cp-menu cp-modes");
      node.setAttribute("role", "menu");
      node.setAttribute("aria-label", i18n("mode.menu"));
      arrows(node);
      const extra = MODE_GROUPS[1].ids;
      let more = extra.includes(modeId);
      /** @param {string} id @returns {Line} */
      const line = (id) => ({
        key: id, icon: MODES.find((m) => m.id === id).icon, text: i18n("mode.name." + id), about: i18n("mode.about." + id), on: modeId === id, role: "menuitemradio",
        run: () => {
          shown?.close();
          chooseMode(id);
        },
      });
      const draw = () => {
        const lines = [heading("modes", i18n("mode.menu")), ...MODE_GROUPS[0].ids.map(line), rule("more")];
        if (more) lines.push(heading("more", i18n("mode.group.more")), ...extra.map(line));
        else {
          lines.push({
            key: "more", icon: "dots", text: i18n("mode.group.more"), about: extra.map((id) => i18n("mode.name." + id)).join(", "), role: "menuitem",
            run: () => {
              more = true;
              draw();
              walkButtons(node).find((b) => b.dataset.key === extra[0])?.focus();
            },
          });
        }
        lines.push(rule("roles"), {
          key: "roles", icon: "sliders", text: i18n("mp.roles"), about: i18n("mp.roles_hint"), role: "menuitem",
          run: () => openRoles(),
        });
        fill(node, lines);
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
        fill(node, [
          { key: "title", cls: "cp-title", text: i18n("access.confirm.title") },
          { key: "body", cls: "cp-say", text: i18n("access.confirm.body") },
          { key: "taint", cls: "cp-say", text: i18n("access.confirm.taint") },
          {
            key: "answer", cls: "cp-btns",
            buttons: [
              { key: "no", cls: "cp-btn", text: i18n("access.confirm.no"), run: settle },
              {
                key: "yes", cls: "cp-btn cp-btn-warn", text: i18n("access.confirm.yes"),
                run: () => {
                  host.setState({ ...(host.getState() || {}), fullAccessOk: true });
                  settle();
                  chooseAccess("full");
                },
              },
            ],
          },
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
          ...heldTurns().map((t) => {
            const at = { projectId: t.projectId, sessionId: t.sessionId };
            const stop = { key: "stop", cls: "cp-btn", text: i18n("composer.stop"), run: () => host.postMessage({ type: "cancelTurn", ...at }) };
            const go = {
              key: "go", cls: "cp-btn", text: i18n("access.held.go"),
              run: () => {
                shown?.close();
                host.postMessage({ type: "openSession", ...at });
              },
            };
            return { key: `held:${t.here}:${t.projectId}:${t.sessionId}`, cls: "cp-held", text: heldText(t), buttons: t.here ? [stop] : [go, stop] };
          }),
          heading("access", i18n("access.menu_title")),
          ...accessModes().map((m) => ({
            key: m.id, icon: m.icon, text: i18n(m.labelKey), about: i18n(m.hintKey), on: accessLevel() === m.id, role: "menuitemradio",
            run: () => {
              // What it means is said once for a window.
              if (m.id === "full" && accessLevel() !== "full" && !host.getState()?.fullAccessOk) {
                asking = true;
                draw();
                walkButtons(node)[0].focus();
                return;
              }
              chooseAccess(m.id);
              // It stays to say what a running turn still has.
              if (!heldTurns().length) settle();
            },
          })),
          rule("browser"),
          heading("browser", i18n("access.browser.label")),
          ...steps.map(([step, key, on]) => ({
            key: step, icon: step === "browser" ? "access-browser" : "", text: i18n(key + (step === "browser" ? ".look" : ".label")),
            about: i18n(key + ".hint"), on: on(), role: "menuitemcheckbox", run: () => toggleBrowserStep(step),
          })),
        ]);
      };
      show("access", accessBtn, node, draw);
      walkButtons(node).find((b) => b.dataset.key === accessLevel())?.focus();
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
      const title = UI.el("div", "cp-head");
      node.append(title, rows, foot);
      const draw = () => {
        putText(title, i18n("mp.roles"));
        putText(main, i18n("mp.main"));
        putText(setup, i18n("orch.configure"));
        effort.redraw();
        const info = orchestraRolesInfo;
        const known = info && !info.error ? info.roles : [];
        const lines = known.length
          ? known.map((r) => ({
              key: "role:" + r.key, name: orchRoleName(r) + (r.tier ? ` · ${r.tier}` : ""), models: orchRoleModels(r).join(", ") || i18n("orch.not_set"),
            }))
          : [{ key: "say", name: (info && info.error) || i18n(info ? "orch.not_set" : "orch.loading_map"), models: "" }];
        UI.list(rows, lines, (o) => o.key, (o) => {
          if (o.key === "say") return UI.el("p", "cp-say");
          const row = UI.el("div", "cp-role");
          row.append(UI.el("span", "cp-role-name"), UI.el("span", "cp-role-models"));
          return row;
        }, (row, o) => {
          putText(row.children[0] || row, o.name);
          if (!row.children[1]) return;
          putText(row.children[1], o.models);
          row.children[1].title = o.models;
        });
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
      const used = UI.el("span", "cp-num");
      head.append(UI.el("span", "cp-title"), used);
      const icon = UI.el("span", "cp-ico");
      icon.innerHTML = orchIconMarkup("collapse", { size: "md" });
      const actText = UI.el("span", "cp-text");
      actText.append(UI.el("span", "cp-name"), UI.el("span", "cp-about"));
      act.append(icon, actText);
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
        putText(head.children[0], i18n("ctx.menu_title"));
        putText(used, prompt > 0 ? (limitKnown ? i18n("ctx.of", { used: total, limit: count(limit) }) : total) : "");
        bar.hidden = prompt <= 0;
        // Without a window the bar is the prompt alone, by its parts.
        const whole = limitKnown ? Math.max(limit, prompt) : prompt;
        UI.list(bar, parts, (p) => p.key + p.label, () => UI.el("span", "cp-ctx-seg"), (el, p) => {
          el.dataset.part = p.key + p.label;
          el.style.setProperty("--cp-share", (p.tokens / Math.max(1, whole)) * 100 + "%");
        });
        putText(
          note,
          prompt <= 0
            ? i18n("ctx.empty")
            : [limitKnown ? i18n("ctx.free", { n: count(Math.max(0, limit - prompt)) }) : i18n("ctx.no_window"), i18n(estimated ? "ctx.is_estimate" : "ctx.is_measured")].join(" ")
        );
        const top = parts.length ? parts[0].tokens : 1;
        UI.list(rows, parts, (p) => p.key + p.label, () => {
          const row = UI.el("div", "cp-ctx-row");
          row.append(UI.el("span", "cp-ctx-name"), UI.el("span", "cp-ctx-line"), UI.el("span", "cp-num"));
          return row;
        }, (row, p) => {
          row.dataset.part = p.key + p.label;
          putText(row.children[0], p.label);
          row.children[1].style.setProperty("--cp-share", (p.tokens / Math.max(1, top)) * 100 + "%");
          putText(row.children[2], count(p.tokens));
        });
        const running = compacting.has(projectState(currentProjectId).sessionId);
        const reason = running ? "" : noCompact();
        // Kept in the tab order: why it cannot be pressed is read there.
        act.setAttribute("aria-disabled", String(running || Boolean(reason)));
        putText(actText.children[0], i18n(running ? "ctx.compacting" : "ctx.compact"));
        putText(actText.children[1], reason || i18n("ctx.compact_hint"));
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
      /** @param {string} projectId its connection is back */
      connected(projectId) {
        picker.reread(projectId);
      },
    };
    drawRow();
    return menus;
  })();
