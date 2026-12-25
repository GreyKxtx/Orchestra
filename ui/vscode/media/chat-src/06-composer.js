  /**
   * Set by a host that draws the composer's menus itself (the web client): the
   * buttons then open its menus, over the same state and the setters below.
   * redraw is called whenever that state changed.
   * @type {{ open(which: "model" | "mode" | "access" | "context" | "cost", why?: string): void, redraw(): void, close(): void } | null}
   */
  let composerMenus = null;

  function initModeMenu() {
    if (!modeMenu) {
      return;
    }
    modeMenu.innerHTML = "";
    const byId = new Map(MODES.map((m) => [m.id, m]));
    MODE_GROUPS.forEach((group) => {
      const head = document.createElement("div");
      head.className = "menu-section";
      head.textContent = i18n(group.labelKey);
      modeMenu.appendChild(head);
      group.ids.forEach((id) => {
        const m = byId.get(id);
        if (!m) {
          return;
        }
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item";
        btn.dataset.id = m.id;
        btn.title = m.mode;
        btn.innerHTML =
          `<span class="mi mode-icon mode-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>${escapeAttr(i18n("mode.name." + m.id))}`;
        modeMenu.appendChild(btn);
      });
    });
  }

  function syncModeUi() {
    const m = currentMode();
    if (modeLabel) {
      modeLabel.textContent = i18n("mode.name." + m.id);
    }
    const icon = document.getElementById("mode-icon");
    if (icon) {
      icon.innerHTML = orchIconMarkup(m.icon, { size: "sm" });
      icon.className = `ico mode-icon mode-${m.id}`;
    }
    if (modeBtn) {
      modeBtn.dataset.mode = modeId;
    }
    const app = document.getElementById("app");
    if (app) {
      app.dataset.mode = modeId;
    }
    modeMenu?.querySelectorAll(".menu-item").forEach((el) => {
      const id = el.getAttribute("data-id");
      el.classList.toggle("selected", id === modeId);
    });
    if (orchConfigBtn) {
      orchConfigBtn.hidden = modeId !== "orchestra";
    }
    // Orchestra routes work across tiers, so a single-model pill would lie
    // about which model actually runs. Swap it for the tier breakdown.
    if (modeId === "orchestra") {
      renderOrchestraPill();
      host.postMessage({ type: "listOrchestraRoles" });
    } else if (modelLabelEl) {
      setModelLabel(currentModel);
      if (modelPill) modelPill.title = i18n("model.title");
    }
    composerMenus?.redraw();
  }

  /** @param {string} id */
  function chooseMode(id) {
    if (!MODES.some((m) => m.id === id)) return;
    modeId = id;
    syncModeUi();
    host.setState({ ...(host.getState() || {}), modeId });
  }

  /** The person picked a level, the one that is there already or another. @param {string} id */
  function chooseAccess(id) {
    if (!accessModes().some((m) => m.id === id)) return;
    accessId = id;
    if (fieldHost) fieldHost.picked(id);
    else {
      accessLast = id;
      keepChatLevel(id);
    }
    syncAccessUi();
    // What waits to be sent goes out with no more than this.
    host.postMessage({ type: "accessChanged", ...accessFlags() });
    // Mid-turn, the turn's edits stop waiting. With no turn running they are
    // what was left for review before.
    if (busy) maybeAutoApplyPending();
  }

  /** @param {string} id */
  function chooseEffort(id) {
    if (!EFFORTS.some((e) => e.id === id)) return;
    effortId = id;
    syncEffortUi();
  }

  /**
   * Each step of the browser needs the ones before it, and none of them
   * survives the browser being off.
   * @param {"browser" | "drive" | "eval"} step
   */
  function toggleBrowserStep(step) {
    if (step === "browser") {
      browserOn = !browserOn;
      if (!browserOn) {
        browserDriveOn = false;
        browserEvalOn = false;
      }
    } else if (step === "drive") {
      browserDriveOn = !browserDriveOn;
      if (browserDriveOn) browserOn = true;
      else browserEvalOn = false;
    } else {
      browserEvalOn = !browserEvalOn;
      if (browserEvalOn) {
        browserOn = true;
        browserDriveOn = true;
      }
    }
    syncAccessUi();
    host.postMessage({ type: "accessChanged", ...accessFlags() });
  }

  /** The six roles the catalogue names; anything else keeps the core's label. */
  const ORCH_ROLE_KEYS = ["planner", "lead", "complex", "focused", "micro", "embed"];

  /** @param {any} r */
  function orchRoleName(r) {
    const key = r && r.key;
    if (key && ORCH_ROLE_KEYS.indexOf(key) >= 0) {
      return i18n("orch.role." + key);
    }
    return (r && (r.label || r.key)) || "";
  }

  /** Models actually configured for one orchestra role. @param {any} r */
  function orchRoleModels(r) {
    if (Array.isArray(r?.models) && r.models.length) return r.models.filter(Boolean);
    return r?.model ? [r.model] : [];
  }

  /** Footer pill in orchestra mode: "L5 <planner> +N" + full map in tooltip. */
  function renderOrchestraPill() {
    if (!modelLabelEl) return;
    const roles = orchestraRolesInfo?.roles || [];
    const planner = roles.find((r) => r.key === "planner");
    const plannerModels = planner ? orchRoleModels(planner) : [];
    const others = roles.filter((r) => r.key !== "planner" && orchRoleModels(r).length > 0);
    if (!roles.length) {
      modelLabelEl.textContent = i18n("orch.tiers");
      modelLabelEl.title = i18n("orch.loading_map");
      if (modelPill) modelPill.title = i18n("orch.tier_models");
      return;
    }
    const base = plannerModels.length
      ? `L5 ${shortModel(plannerModels[0])}`
      : i18n("orch.l5_not_set");
    modelLabelEl.textContent = others.length ? `${base} +${others.length}` : base;
    const lines = roles.map((r) => {
      const models = orchRoleModels(r);
      const tier = r.tier ? `${r.tier} · ` : "";
      return `${tier}${orchRoleName(r)}: ${models.length ? models.join(", ") : i18n("orch.fallback_main")}`;
    });
    modelLabelEl.title = lines.join("\n");
    if (modelPill) modelPill.title = i18n("orch.tier_models");
  }

  /** Read-only tier → models breakdown inside the model dropdown. */
  function renderOrchestraRolesMenu() {
    if (!modelMenuList) return;
    if (modelMenuTitle) {
      modelMenuTitle.hidden = false;
      modelMenuTitle.textContent = i18n("orch.tiers");
    }
    if (modelMenuSearch) modelMenuSearch.style.display = "none";
    modelMenuList.innerHTML = "";
    const roles = orchestraRolesInfo?.roles || [];
    if (!roles.length) {
      const hint = document.createElement("div");
      hint.className = "menu-hint";
      hint.textContent = i18n("orch.loading_map");
      modelMenuList.appendChild(hint);
    }
    roles.forEach((r) => {
      const head = document.createElement("div");
      head.className = "menu-section";
      const roleName = orchRoleName(r);
      head.textContent = r.tier ? `${roleName} · ${r.tier}` : roleName;
      modelMenuList.appendChild(head);
      const models = orchRoleModels(r);
      if (!models.length) {
        const empty = document.createElement("div");
        empty.className = "menu-hint";
        empty.textContent = i18n("orch.not_set");
        modelMenuList.appendChild(empty);
        return;
      }
      models.forEach((id, i) => {
        const row = document.createElement("div");
        row.className = "menu-hint orch-tier-model";
        row.textContent = i === 0 ? id : i18n("orch.failover_n", { id, n: i + 1 });
        row.title = id;
        modelMenuList.appendChild(row);
      });
    });
    const cfg = document.createElement("button");
    cfg.type = "button";
    cfg.className = "menu-item";
    cfg.setAttribute("data-model-action", "configure-orchestra");
    cfg.textContent = i18n("orch.configure");
    modelMenuList.appendChild(cfg);
  }

  function effortMeterHtml(id) {
    const bars = id === "low" ? 1 : id === "medium" ? 2 : 3;
    let inner = "";
    for (let b = 0; b < bars; b++) {
      inner += "<i></i>";
    }
    return `<span class="effort-meter effort-${escapeAttr(id)}">${inner}</span>`;
  }

  /** @param {HTMLElement} el @param {string} id @param {boolean} [pill] */
  function setEffortIconEl(el, id, pill) {
    el.className = pill ? `ico effort-icon effort-${id}` : `mi effort-icon effort-${id}`;
    el.innerHTML = effortMeterHtml(id);
  }

  function initEffortMenu() {
    if (!effortMenu) {
      return;
    }
    effortMenu.innerHTML = "";
    // The chat's own effort; a core before v29 has none for a chat.
    if (coreLevels) {
      const caption = document.createElement("div");
      caption.className = "menu-section";
      caption.textContent = i18n("reasoning.head");
      effortMenu.appendChild(caption);
      const row = (providerModelsCatalog?.providers || []).flatMap((p) => p.models || []).find((m) => m.id === currentModel);
      const at = REASONING_BETWEEN[chatOwn.reasoning] || chatOwn.reasoning;
      for (const [id, key] of REASONING) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item" + (id === at ? " selected" : "");
        btn.dataset.reasoning = id;
        btn.disabled = row?.reasoning === false;
        btn.textContent = i18n(key);
        if (!id) btn.title = i18n("reasoning.project_hint");
        effortMenu.appendChild(btn);
      }
    }
    const head = document.createElement("div");
    head.className = "menu-section";
    head.textContent = i18n("effort.head");
    effortMenu.appendChild(head);
    EFFORTS.forEach((e) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.dataset.effort = e.id;
      btn.innerHTML = `<span class="mi effort-icon effort-${escapeAttr(e.id)}">${effortMeterHtml(e.id)}</span>${escapeAttr(i18n(e.labelKey))}`;
      effortMenu.appendChild(btn);
    });
    const optHead = document.createElement("div");
    optHead.className = "menu-section";
    optHead.textContent = i18n("effort.options");
    effortMenu.appendChild(optHead);
    const fastRow = document.createElement("div");
    fastRow.className = "menu-row menu-row-fast";
    fastRow.innerHTML =
      '<span class="menu-row-label"><span class="mi effort-icon effort-fast" aria-hidden="true">' + orchIconMarkup("bolt", { size: "sm" }) + '</span>Fast</span>' +
      '<button type="button" id="fast-toggle" class="toggle" role="switch" aria-checked="false"></button>';
    effortMenu.appendChild(fastRow);
    fastToggleRef.el = /** @type {HTMLButtonElement | null} */ (document.getElementById("fast-toggle"));
  }

  function syncEffortUi() {
    const e = currentEffort();
    const effortName = i18n(e.labelKey);
    if (effortLabel) {
      effortLabel.textContent = effortName;
    }
    const icon = document.getElementById("effort-icon");
    if (icon) {
      setEffortIconEl(icon, e.id, true);
    }
    if (effortBtn) {
      effortBtn.dataset.effort = effortId;
      effortBtn.title = fastOn ? `${effortName} · Fast profile` : effortName;
    }
    const fastMark = document.getElementById("effort-fast-mark");
    if (fastMark) {
      fastMark.hidden = !fastOn;
    }
    effortMenu?.querySelectorAll("[data-effort]").forEach((el) => {
      const id = el.getAttribute("data-effort");
      el.classList.toggle("selected", id === effortId);
    });
    const toggle = fastToggleRef.el;
    if (toggle) {
      toggle.classList.toggle("on", fastOn);
      toggle.setAttribute("aria-checked", fastOn ? "true" : "false");
    }
    effortMenu?.querySelector(".menu-row-fast")?.classList.toggle("fast-on", fastOn);
    composerMenus?.redraw();
  }

  function ensureAssistant() {
    const inner = ensureTurn();
    if (!inner) {
      return null;
    }
    if (!assistantBubble) {
      assistantBubble = document.createElement("div");
      assistantBubble.className = "turn-text";
      inner.appendChild(assistantBubble);
    }
    return assistantBubble;
  }

  function renderFiles() {
    if (!filesEl) {
      return;
    }
    filesEl.innerHTML = "";
    filesEl.classList.toggle("has-files", files.length > 0);
    files.forEach((f, idx) => {
      const card = document.createElement("div");
      const isImage = f.kind === "image";
      card.className = "file-attach" + (isImage ? " file-attach-image" : "");

      if (isImage && f.previewUri) {
        const img = document.createElement("img");
        img.className = "file-attach-thumb";
        img.src = f.previewUri;
        img.alt = f.name;
        img.loading = "lazy";
        card.appendChild(img);
      } else if (isImage) {
        const icon = document.createElement("div");
        icon.className = "file-attach-icon kind-image";
        icon.textContent = "IMG";
        card.appendChild(icon);
      } else {
        const icon = document.createElement("div");
        icon.className = "file-attach-icon kind-" + (f.kind || "binary");
        icon.textContent = fileExtLabel(f.ext || f.name);
        card.appendChild(icon);
      }

      const meta = document.createElement("div");
      meta.className = "file-attach-meta";
      const name = document.createElement("span");
      name.className = "file-attach-name";
      name.textContent = f.name;
      name.title = f.path || f.name;
      meta.appendChild(name);
      card.appendChild(meta);

      const rm = document.createElement("button");
      rm.type = "button";
      rm.className = "file-attach-remove";
      rm.setAttribute("aria-label", i18n("attach.remove"));
      rm.textContent = "×";
      rm.addEventListener("click", (e) => {
        e.stopPropagation();
        files.splice(idx, 1);
        renderFiles();
      });
      card.appendChild(rm);
      card.style.cursor = "pointer";
      card.addEventListener("click", (e) => {
        if (e.target === rm || rm.contains(/** @type {Node} */ (e.target))) return;
        onAttachmentClick(f, isImage, e);
      });
      filesEl.appendChild(card);
    });
  }

  /** The composer holds something to send: text or an attachment. */
  function composerHasDraft() {
    return Boolean(inputEl?.value.trim()) || files.length > 0;
  }

  /**
   * Whether the field's button is Stop: while a turn or a command's run goes on
   * over an empty composer. With something typed it sends, and the host hands
   * the message to the running turn (or queues it for the next one) instead of
   * the work being thrown away.
   */
  function composerStops() {
    return (busy || Boolean(commandRun)) && !composerHasDraft();
  }

  function send() {
    if (composerStops()) {
      // Enter pressed twice sends once, and stops nothing.
      if (Date.now() - sendFacedAt < ASK_HOLD_MS) return;
      host.postMessage({ type: "cancelTurn" });
      return;
    }
    if (!inputEl) {
      return;
    }
    let text = inputEl.value.trim();
    if (!text && files.length === 0) {
      return;
    }
    if (text.startsWith("/") && !text.includes("\n")) {
      const cmd = text.split(/\s+/)[0].toLowerCase();
      const arg = text.slice(cmd.length).trim() || undefined;
      inputEl.value = "";
      hidePalette();
      autoGrow();
      host.postMessage({ type: "slashCommand", cmd, arg, access: accessLevel() });
      return;
    }
    if (!modelChosen()) {
      // Nothing to run it on: the text stays, and the picker opens on the
      // providers the user has — after the click that sent it, which would
      // otherwise reach the page and close the menu again.
      setTimeout(() => openModelPicker(i18n("model.pick_first")), 0);
      return;
    }
    const payload = {
      type: "send",
      text,
      mode: currentMode().mode,
      profile: effectiveProfile(),
      apply: false,
      ...accessFlags(),
      files: files.map((f) => ({
        name: f.name,
        path: f.path,
        ext: f.ext,
        kind: f.kind,
        previewUri: f.previewUri,
      })),
    };
    inputEl.value = "";
    autoGrow();
    files = [];
    renderFiles();
    closeMenus();
    host.postMessage(payload);
    // Told, and read: the feed goes on from here.
    accessRenamed = false;
    if (busy) updateBusyUi();
  }

  function autoGrow() {
    if (!inputEl) {
      return;
    }
    inputEl.style.height = "auto";
    inputEl.style.height = Math.min(140, Math.max(44, inputEl.scrollHeight)) + "px";
  }

  function positionAccessMenu() {
    if (!accessMenu || !accessBtn || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = accessBtn.getBoundingClientRect();
    accessMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    accessMenu.style.right = "auto";
  }

  function positionEffortMenu() {
    if (!effortMenu || !effortBtn || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = effortBtn.getBoundingClientRect();
    effortMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    effortMenu.style.right = "auto";
  }

  function positionModelMenu() {
    if (!modelMenu || !modelPill || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = modelPill.getBoundingClientRect();
    modelMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    modelMenu.style.right = "auto";
  }

  function renderProviderModels(catalog) {
    if (!modelMenuList) return;
    providerModelsCatalog = catalog;
    modelMenuList.innerHTML = "";
    const providers = Array.isArray(catalog.providers) ? catalog.providers : [];
    const activeModel = catalog.activeModel || currentModel;
    const q = (modelMenuFilter || "").trim().toLowerCase();
    if (!providers.length) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.setAttribute("data-model-action", "refresh");
      btn.textContent = i18n("model.no_providers");
      modelMenuList.appendChild(btn);
      return;
    }
    let shown = 0;
    const available = p => Array.isArray(p.models) && p.models.length > 0;
    providers.slice().sort((a, b) => Number(available(b)) - Number(available(a))).forEach((p) => {
      const models = Array.isArray(p.models) ? p.models : [];
      const filtered = q
        ? models.filter((m) => (m.id || "").toLowerCase().includes(q))
        : models;
      if (!filtered.length && q) {
        return;
      }
      const head = document.createElement("div");
      head.className = "menu-section";
      const count = filtered.length || models.length;
      head.textContent = `${p.name || p.key}${count ? ` (${count})` : ""}`;
      modelMenuList.appendChild(head);
      if (!models.length) {
        head.classList.add("provider-offline");
        const status = document.createElement("span");
        // Provider errors can contain URLs, response bodies and credentials.
        const error = String(p.models_error || "");
        const http = error.match(/\bHTTP\s+([45]\d\d)\b/i);
        if (http) status.textContent = "HTTP " + http[1];
        else if (/refused|connectex|dial tcp|timeout|no such host/i.test(error)) status.textContent = i18n("model.offline");
        else if (error) status.textContent = i18n("model.unavailable");
        else status.textContent = i18n(p.ready ? "model.none" : "model.not_configured");
        head.appendChild(status);
        return;
      }
      filtered.forEach((m) => {
        shown++;
        const id = m.id || "";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item" + (id === activeModel && p.active ? " selected" : "");
        btn.setAttribute("data-model", id);
        btn.setAttribute("data-provider", p.key);
        // textContent, not innerHTML: model ids come from a remote catalog.
        btn.textContent = id;
        btn.title = id;
        modelMenuList.appendChild(btn);
      });
    });
    // The project's model is changed by a line of its own, never by a pick.
    if (coreLevels && chatOwn.model && !q) {
      for (const [act, key] of [["project", "mp.for_project"], ["follow", "mp.follow_project"]]) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item";
        btn.setAttribute("data-model-action", act);
        btn.textContent = i18n(key);
        modelMenuList.appendChild(btn);
      }
    }
    if (shown === 0 && q) {
      const empty = document.createElement("div");
      empty.className = "menu-hint";
      empty.textContent = i18n("model.no_match", { q: modelMenuFilter });
      modelMenuList.appendChild(empty);
    }
  }

  function renderModelList(models, current) {
    if (!modelMenuList) {
      return;
    }
    if (current) {
      setModelLabel(current);
    }
    modelMenuList.innerHTML = "";
    if (!models.length) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.setAttribute("data-model-action", "refresh");
      btn.textContent = i18n("model.retry");
      modelMenuList.appendChild(btn);
      return;
    }
    models.forEach((m) => {
      const id = typeof m === "string" ? m : m.id;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item" + (id === currentModel ? " selected" : "");
      btn.setAttribute("data-model", id);
      // textContent, not innerHTML: model ids come from a remote catalog.
      btn.textContent = id;
      btn.title = id;
      modelMenuList.appendChild(btn);
    });
  }

  contextBtn?.addEventListener("mouseenter", () => composerMenus || showContextPopover(true));
  contextBtn?.addEventListener("mouseleave", () => {
    window.setTimeout(() => {
      if (!contextPopover?.matches(":hover")) showContextPopover(false);
    }, 120);
  });
  contextPopover?.addEventListener("mouseenter", () => showContextPopover(true));
  contextPopover?.addEventListener("mouseleave", () => showContextPopover(false));
  contextBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("context");
    showContextPopover(!ctxPopoverOpen);
  });

  // ---- Spend / balance chip (provider-reported cost, OpenRouter balance) ----

  /** Format a USD amount compactly: $1.24, $0.031, <$0.001. */
  function formatUsd(v) {
    if (!(typeof v === "number") || !isFinite(v) || v <= 0) {
      return "$0.00";
    }
    if (v < 0.001) {
      return "<$0.001";
    }
    if (v < 0.1) {
      return "$" + v.toFixed(3);
    }
    return "$" + v.toFixed(2);
  }

  function shortModelName(id) {
    const parts = String(id || "").split("/");
    return parts[parts.length - 1] || String(id || "");
  }

  function renderCostChip() {
    if (!costWrap) {
      return;
    }
    const liveTotal = sessionCostUSD + turnCostAccum;
    const hasSpend = liveTotal > 0 || (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0);
    const hasBalance = !!(creditsInfo && creditsInfo.supported);
    if (!hasSpend && !hasBalance) {
      costWrap.classList.add("hidden");
      return;
    }
    costWrap.classList.remove("hidden");
    if (costLabelEl) {
      costLabelEl.textContent = hasSpend ? formatUsd(liveTotal) : formatUsd(creditsInfo?.balance || 0);
      costLabelEl.title = i18n(hasSpend ? "cost.session_spend" : "cost.balance");
    }
    if (costBalanceEl) {
      costBalanceEl.textContent = hasBalance
        ? i18n("cost.balance_prefix", { amount: formatUsd(creditsInfo?.balance || 0) })
        : "";
    }
    if (costSummaryEl) {
      const bits = [];
      bits.push(i18n("cost.session", { amount: formatUsd(liveTotal) }));
      if (turnCostAccum > 0) {
        bits.push(i18n("cost.current_turn", { amount: formatUsd(turnCostAccum) }));
      } else if (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0) {
        bits.push(i18n("cost.last_turn", { amount: formatUsd(lastTurnUsage.cost_usd) }));
      }
      costSummaryEl.textContent = bits.join(" · ");
    }
    if (costRowsEl) {
      costRowsEl.innerHTML = "";
      const entries = (lastTurnUsage && Array.isArray(lastTurnUsage.entries)) ? lastTurnUsage.entries : [];
      entries.forEach((en) => {
        const row = document.createElement("div");
        row.className = "cost-row";
        const name = document.createElement("span");
        name.className = "cost-row-model";
        name.textContent = shortModelName(en.model);
        name.title = (en.provider ? en.provider + " / " : "") + (en.model || "");
        const meta = document.createElement("span");
        meta.className = "cost-row-meta";
        const calls = typeof en.calls === "number" && en.calls > 0 ? en.calls + "× · " : "";
        const toks = typeof en.total_tokens === "number" && en.total_tokens > 0
          ? Math.round(en.total_tokens / 1000) + "k tok · "
          : "";
        meta.textContent = calls + toks + formatUsd(en.cost_usd || 0);
        row.appendChild(name);
        row.appendChild(meta);
        costRowsEl.appendChild(row);
      });
    }
  }

  let costPopoverOpen = false;
  function showCostPopover(show) {
    costPopoverOpen = show;
    costPopover?.classList.toggle("hidden", !show);
    costBtn?.classList.toggle("open", show);
  }
  costBtn?.addEventListener("mouseenter", () => composerMenus || showCostPopover(true));
  costBtn?.addEventListener("mouseleave", () => {
    if (composerMenus) return;
    window.setTimeout(() => {
      if (!costPopover?.matches(":hover")) showCostPopover(false);
    }, 120);
  });
  costPopover?.addEventListener("mouseenter", () => composerMenus || showCostPopover(true));
  costPopover?.addEventListener("mouseleave", () => composerMenus || showCostPopover(false));
  costBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("cost");
    showCostPopover(!costPopoverOpen);
  });

  // One button is Send and Stop by turns, at one place. A press is for what it
  // said when it went down, if it had said it long enough to be read: a turn
  // that ends under the finger must not send the draft.
  const sendFace = () => ({ stops: composerStops(), heard: Date.now() - sendFacedAt >= ASK_HOLD_MS });
  /** @type {null | {stops: boolean, heard: boolean}} */
  let sendPress = null;
  sendBtn?.addEventListener("pointerdown", () => (sendPress = sendFace()));
  sendBtn?.addEventListener("click", (ev) => {
    const press = (ev.detail && sendPress) || sendFace();
    sendPress = null;
    if (press.heard && press.stops === composerStops()) send();
  });
  inputEl?.addEventListener("keydown", (e) => {
    if (paletteMode && paletteItems.length && (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Tab")) {
      e.preventDefault();
      if (e.key === "ArrowDown") {
        paletteIndex = (paletteIndex + 1) % paletteItems.length;
      } else if (e.key === "ArrowUp") {
        paletteIndex = (paletteIndex - 1 + paletteItems.length) % paletteItems.length;
      }
      paletteMenu?.querySelectorAll(".palette-item").forEach((el, i) => {
        el.classList.toggle("selected", i === paletteIndex);
      });
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (paletteMode && paletteItems.length) {
        applyPaletteItem(paletteIndex);
        return;
      }
      // The Enter was for the question that has just left (giveWordsBack).
      if (Date.now() - wordsCameAt < ASK_HOLD_MS) return;
      send();
    }
    if (e.key === "Escape") {
      closeMenus();
    }
  });
  inputEl?.addEventListener("input", () => {
    autoGrow();
    onInputPalette();
    // The button is Stop over an empty composer and Send over a draft. Who
    // turned it by typing knows what it says.
    const faced = sendFacedAt;
    updateBusyUi();
    if (sendFacedAt !== faced) sendFacedAt = 0;
  });

  modeBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("mode");
    const open = !modeMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      modeMenu?.classList.add("open");
      modeBtn.classList.add("open");
    }
  });

  accessBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("access");
    const open = !accessMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      positionAccessMenu();
      accessMenu?.classList.add("open");
      accessBtn.classList.add("open");
    }
  });

  accessMenu?.addEventListener("click", (e) => {
    e.stopPropagation();
    const target = /** @type {HTMLElement} */ (e.target);
    if (target.closest("#browser-toggle")) return toggleBrowserStep("browser");
    if (target.closest("#browser-drive-toggle")) return toggleBrowserStep("drive");
    if (target.closest("#browser-eval-toggle")) return toggleBrowserStep("eval");
    const heldRow = /** @type {HTMLElement | null} */ (target.closest(".access-held-row"));
    if (heldRow) {
      const sessionId = heldRow.dataset.session || "";
      const act = target.closest(".access-held-stop") ? "cancelTurn" : target.closest(".access-held-go") ? "openSession" : "";
      if (!act) return;
      closeMenus();
      host.postMessage({ type: act, sessionId });
      return;
    }
    const item = /** @type {HTMLElement | null} */ (e.target.closest("[data-access]"));
    if (!item || !accessMenu.contains(item)) {
      return;
    }
    const id = item.getAttribute("data-access");
    if (id) {
      chooseAccess(id);
      // It stays open to say what the running turn still has.
      if (!heldTurns().length) closeMenus();
    }
  });

  effortBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !effortMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      positionEffortMenu();
      effortMenu?.classList.add("open");
      effortBtn.classList.add("open");
    }
  });

  modeMenu?.addEventListener("click", (e) => {
    const t = /** @type {HTMLElement} */ (e.target);
    const item = t.closest(".menu-item");
    if (!item) {
      return;
    }
    const id = item.getAttribute("data-id");
    if (!id) {
      return;
    }
    chooseMode(id);
    closeMenus();
  });

  effortMenu?.addEventListener("click", (e) => {
    const reasons = e.target.closest("[data-reasoning]");
    if (reasons && effortMenu.contains(reasons)) {
      host.postMessage({ type: "setReasoning", effort: reasons.getAttribute("data-reasoning") || "" });
      closeMenus();
      return;
    }
    const effortItem = /** @type {HTMLElement | null} */ (e.target.closest("[data-effort]"));
    if (effortItem && effortMenu.contains(effortItem)) {
      const id = effortItem.getAttribute("data-effort");
      if (id) {
        chooseEffort(id);
        closeMenus();
      }
      return;
    }
    if (/** @type {HTMLElement} */ (e.target).closest("#fast-toggle")) {
      e.stopPropagation();
      fastOn = !fastOn;
      syncEffortUi();
    }
  });

  attachBtn?.addEventListener("click", () => {
    host.postMessage({ type: "attach" });
  });

  sessionNewBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    closeMenus();
    host.postMessage({ type: "newSession" });
  });

  sessionHistoryBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !sessionMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      sessionMenu?.classList.add("open");
      sessionHistoryBtn.classList.add("open");
      host.postMessage({ type: "listSessions" });
    }
  });

  sessionTabsEl?.addEventListener("click", (e) => {
    const t = /** @type {HTMLElement} */ (e.target);
    const closeEl = t.closest("[data-close-session]");
    if (closeEl) {
      e.stopPropagation();
      const sid = closeEl.getAttribute("data-close-session");
      if (sid) {
        host.postMessage({ type: "closeSession", sessionId: sid });
      }
      return;
    }
    const tab = t.closest(".session-tab[data-session-id]");
    if (!tab) {
      return;
    }
    const sid = tab.getAttribute("data-session-id");
    if (sid && sid !== activeSessionId) {
      host.postMessage({ type: "openSession", sessionId: sid });
    }
  });

  pendingApplyBtn?.addEventListener("click", () => applyPendingChanges());
  pendingRejectBtn?.addEventListener("click", () => discardPendingChanges());

  diffViewerCloseBtn?.addEventListener("click", hideDiffViewer);
  diffViewerEditorBtn?.addEventListener("click", () => {
    if (!diffViewerState.path) return;
    openDiffMessage(diffViewerState.path, diffViewerState.before, diffViewerState.after, false);
  });
  diffViewer?.addEventListener("click", (e) => {
    if (e.target === diffViewer) hideDiffViewer();
  });

  imagePreviewCloseBtn?.addEventListener("click", hideImagePreview);
  imagePreviewPrevBtn?.addEventListener("click", () => shiftImagePreview(-1));
  imagePreviewNextBtn?.addEventListener("click", () => shiftImagePreview(1));
  imagePreviewOpenBtn?.addEventListener("click", () => {
    const item = imagePreviewState.items[imagePreviewState.index];
    if (!item?.path) return;
    hideImagePreview();
    openExternalFile(item.path, true);
  });
  imagePreview?.addEventListener("click", (e) => {
    if (e.target === imagePreview) hideImagePreview();
  });

  composerWrap?.addEventListener("dragover", (e) => {
    e.preventDefault();
    composerWrap.classList.add("drag-over");
  });
  composerWrap?.addEventListener("dragleave", () => {
    composerWrap.classList.remove("drag-over");
  });
  composerWrap?.addEventListener("drop", (e) => {
    e.preventDefault();
    composerWrap.classList.remove("drag-over");
    void attachFilesFromDataTransfer(e.dataTransfer);
  });

  inputEl?.addEventListener("paste", (e) => {
    const items = e.clipboardData?.items;
    if (!items) return;
    let handledImage = false;
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (item && item.type.startsWith("image/")) {
        const file = item.getAsFile();
        if (!file) continue;
        if (file.size > MAX_ATTACH_BYTES) {
          appendMsg("system", i18n("paste.too_big"));
          continue;
        }
        handledImage = true;
        e.preventDefault();
        void (async () => {
          try {
            const dataBase64 = await readFileAsBase64(file);
            host.postMessage({
              type: "attachBytes",
              name: file.name || "paste.png",
              mime: item.type,
              dataBase64,
            });
          } catch {
            /* ignore */
          }
        })();
      }
    }
    if (handledImage) {
      e.preventDefault();
    }
  });

  /** A model to run the turn on: the chat's, or in orchestra mode the planner's. */
  function modelChosen() {
    if (currentModel) return true;
    if (modeId !== "orchestra") return false;
    const roles = (orchestraRolesInfo && orchestraRolesInfo.roles) || [];
    const planner = roles.find((r) => r.key === "planner");
    return Boolean(planner && orchRoleModels(planner).length);
  }

  /** Open the model menu on the providers' models, titled with why. @param {string} [why] */
  function openModelPicker(why) {
    if (composerMenus) return composerMenus.open("model", why);
    closeMenus();
    if (modelMenuTitle) {
      modelMenuTitle.hidden = !why;
      modelMenuTitle.textContent = why || i18n("model.menu_title");
    }
    if (modelMenuSearch) modelMenuSearch.style.display = "";
    modelMenuFilter = "";
    if (modelMenuSearch) modelMenuSearch.value = "";
    positionModelMenu();
    modelMenu?.classList.add("open");
    modelPill?.classList.add("open");
    host.postMessage({ type: "listProviderModels" });
    setTimeout(() => modelMenuSearch?.focus(), 30);
  }

  modelPill?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("model");
    const open = !modelMenu?.classList.contains("open");
    closeMenus();
    if (open && modeId === "orchestra") {
      renderOrchestraRolesMenu();
      positionModelMenu();
      modelMenu?.classList.add("open");
      modelPill.classList.add("open");
      host.postMessage({ type: "listOrchestraRoles" });
      return;
    }
    if (open) openModelPicker();
  });

  modelMenuSearch?.addEventListener("input", () => {
    modelMenuFilter = modelMenuSearch?.value || "";
    if (providerModelsCatalog) {
      renderProviderModels(providerModelsCatalog);
    }
  });

  modelMenuSearch?.addEventListener("click", (e) => e.stopPropagation());
  modelMenu?.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      closeMenus();
      modelPill?.focus();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const items = Array.from(modelMenu.querySelectorAll("button.menu-item"));
    const i = items.indexOf(document.activeElement);
    const next = e.key === "ArrowDown" ? items[i + 1] : items[i - 1];
    e.preventDefault();
    if (next instanceof HTMLElement) next.focus();
    else if (i === 0) modelMenuSearch?.focus();
  });

  orchConfigBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    closeMenus();
    host.postMessage({ type: "openOrchestraSettings" });
  });

  settingsBtn?.addEventListener("click", () => {
    host.postMessage({ type: "openSettings" });
  });

  todosChip?.addEventListener("click", (e) => {
    e.stopPropagation();
    todosExpanded = !todosExpanded;
    renderTodos();
  });

  sessionMenu?.addEventListener("click", (e) => {
    e.stopPropagation();
    const t = /** @type {HTMLElement} */ (e.target);
    // Delete is nested inside the row — check it first so the click does not
    // also open the session. The menu stays open; the host pushes a fresh list.
    const delEl = t.closest("[data-delete-session]");
    if (delEl) {
      const delId = delEl.getAttribute("data-delete-session");
      if (delId) {
        host.postMessage({ type: "deleteSession", sessionId: delId });
      }
      return;
    }
    const item = t.closest("[data-session-action], [data-session-id]");
    if (!item) {
      return;
    }
    const action = item.getAttribute("data-session-action");
    if (action === "new") {
      closeMenus();
      host.postMessage({ type: "newSession" });
      return;
    }
    const sid = item.getAttribute("data-session-id");
    if (sid) {
      closeMenus();
      host.postMessage({ type: "openSession", sessionId: sid });
    }
  });

  modelMenuList?.addEventListener("click", (e) => {
    e.stopPropagation();
    const t = /** @type {HTMLElement} */ (e.target);
    const item = t.closest("[data-model], [data-model-action]");
    if (!item) {
      return;
    }
    if (item.getAttribute("data-model-action") === "refresh") {
      host.postMessage({ type: "listProviderModels" });
      return;
    }
    if (item.getAttribute("data-model-action") === "configure-orchestra") {
      closeMenus();
      host.postMessage({ type: "openOrchestraSettings" });
      return;
    }
    const act = item.getAttribute("data-model-action");
    if (act === "project" || act === "follow") {
      closeMenus();
      host.postMessage(act === "follow" ? { type: "setModel", model: "", provider: "" } : { type: "setModel", model: currentModel, provider: chatOwn.provider, project: true });
      return;
    }
    const model = item.getAttribute("data-model");
    const provider = item.getAttribute("data-provider") || undefined;
    if (model) {
      closeMenus();
      host.postMessage({ type: "setModel", model, provider });
    }
  });

  paletteMenu?.addEventListener("click", (e) => e.stopPropagation());
  document.addEventListener("click", () => closeMenus());
  modeMenu?.addEventListener("click", (e) => e.stopPropagation());
  effortMenu?.addEventListener("click", (e) => e.stopPropagation());
  sessionMenu?.addEventListener("click", (e) => e.stopPropagation());
  modelMenu?.addEventListener("click", (e) => e.stopPropagation());

