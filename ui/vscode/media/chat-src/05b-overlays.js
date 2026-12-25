  function hideOverlay() {
    overlay?.classList.add("hidden");
    if (overlayOptions) overlayOptions.innerHTML = "";
    if (overlayActions) overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
    questionState.mode = "";
  }

  /** @param {any} request */
  function showPermissionOverlay(request) {
    if (!overlay || !overlayTitle || !overlayBody || !overlayActions) return;
    hideOverlay(); // nothing of the prompt before it stays
    const isLSP = request.kind === "lsp.install" || request.tool === "lsp.install";
    overlayTitle.textContent = isLSP
      ? i18n("perm.install_lsp")
      : i18n("perm.allow_tool", { tool: request.tool || i18n("perm.tool") });
    const isTaint = request.kind === "taint";
    const extra = isLSP ? i18n("perm.install_extra") : isTaint ? i18n("perm.taint_extra") : "";
    overlayBody.textContent = [request.description, request.reason, extra]
      .filter(Boolean)
      .join("\n\n");
    overlayActions.innerHTML = "";
    const buttons = isLSP
      ? [
          { label: i18n("perm.skip"), approved: false },
          { label: i18n("perm.install_once"), approved: true },
          { label: i18n("perm.install_always"), approved: true, always: true },
        ]
      : [
          { label: i18n("perm.deny"), approved: false },
          { label: i18n("perm.allow_once"), approved: true },
          // After untrusted text each call is asked about: a yes for ever is what
          // that text would want. So is each risky one.
          ...(isTaint || request.kind === "risk" ? [] : [{ label: i18n("perm.allow_always"), approved: true, always: true }]),
        ];
    buttons.forEach((btn) => {
      const el = document.createElement("button");
      el.type = "button";
      el.className = "pill" + (btn.approved ? " primary" : "");
      el.textContent = btn.label;
      el.addEventListener("click", () => {
        hideOverlay();
        host.postMessage({
          type: "permissionReply",
          approved: btn.approved,
          always: Boolean(btn.always),
        });
      });
      overlayActions.appendChild(el);
    });
    overlay.classList.remove("hidden");
  }

  /** @param {any[]} questions */
  function showQuestionOverlay(questions) {
    if (!questions.length) {
      host.postMessage({ type: "questionReply", answers: [] });
      return;
    }
    hideOverlay();
    questionState = { questions, index: 0, answers: [], mode: "question" };
    renderQuestionStep();
  }

  function renderQuestionStep() {
    const q = questionState.questions[questionState.index];
    if (!q || !overlay || !overlayTitle || !overlayBody || !overlayOptions || !overlayActions) {
      host.postMessage({ type: "questionReply", answers: questionState.answers });
      hideOverlay();
      return;
    }
    overlayTitle.textContent = i18n("question.step", {
      n: questionState.index + 1,
      total: questionState.questions.length,
    });
    overlayBody.textContent = q.question || "";
    overlayOptions.innerHTML = "";
    overlayActions.innerHTML = "";
    if (q.options && q.options.length) {
      q.options.forEach((opt, i) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "pill";
        if (i < 9) {
          const key = document.createElement("span");
          key.className = "opt-key";
          key.textContent = String(i + 1);
          btn.appendChild(key);
        }
        const label = document.createElement("span");
        label.textContent = opt;
        btn.appendChild(label);
        btn.addEventListener("click", () => {
          questionState.answers.push(opt);
          questionState.index += 1;
          renderQuestionStep();
        });
        overlayOptions.appendChild(btn);
      });
    } else {
      overlayInput?.classList.remove("hidden");
      if (overlayInput) overlayInput.value = "";
      const next = document.createElement("button");
      next.type = "button";
      next.className = "pill primary";
      next.textContent = i18n("question.next");
      next.addEventListener("click", () => {
        questionState.answers.push(overlayInput?.value || "");
        questionState.index += 1;
        overlayInput?.classList.add("hidden");
        renderQuestionStep();
      });
      overlayActions.appendChild(next);
    }
    overlay.classList.remove("hidden");
    // The panel sits above the composer; take the focus so the keyboard
    // answers it (a digit picks an option, Enter sends a typed answer).
    if (q.options && q.options.length) {
      /** @type {HTMLElement | null} */ (overlayOptions.querySelector("button"))?.focus({ preventScroll: true });
    } else {
      overlayInput?.focus({ preventScroll: true });
    }
  }

  overlayInput?.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.isComposing) {
      ev.preventDefault();
      /** @type {HTMLElement | null} */ (overlayActions?.querySelector("button.primary"))?.click();
    }
  });

  // 1…9 picks the numbered option of the question on screen, unless the key is
  // meant for a text field (the composer, the answer input) or for what stands
  // beside the chat or over it.
  document.addEventListener("keydown", (ev) => {
    if (!overlay || overlay.classList.contains("hidden") || questionState.mode !== "question") return;
    if (ev.ctrlKey || ev.metaKey || ev.altKey || ev.isComposing) return;
    const t = /** @type {HTMLElement | null} */ (ev.target);
    if (t && (t.tagName === "TEXTAREA" || t.tagName === "INPUT" || t.isContentEditable)) return;
    if (!/^[1-9]$/.test(ev.key)) return;
    if (viewHost && !viewHost.chatKey(ev.target)) return;
    const btn = overlayOptions?.querySelectorAll("button")[Number(ev.key) - 1];
    if (btn) {
      ev.preventDefault();
      /** @type {HTMLElement} */ (btn).click();
    }
  });

