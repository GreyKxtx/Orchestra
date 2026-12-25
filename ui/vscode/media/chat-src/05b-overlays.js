  /**
   * What the agent asks the person now, or null. One question, whoever draws
   * it: the card over the composer, or the web page's stage strip (stageView).
   * @type {null | {askId: any, kind: "permission" | "question" | "plan", request?: any, asker?: any, questions: any[], index: number, answers: string[], since: number, chat: string, words: string, begun: boolean}}
   *   chat: whose question it is; words: what the person has begun to write in
   *   answer to this step; begun: the question came back with such words.
   */
  let askState = null;

  /**
   * Answers begun and not given, by the question's id: its chat was left, and
   * they stand in the question again when it does. asked: the questions, as
   * another core may give the same id to others. gone: the question was
   * withdrawn meanwhile, and the words are for the chat's message field.
   * @type {Map<any, {chat: string, asked: string, index: number, answers: string[], words: string, gone: boolean}>}
   */
  const begunAnswers = new Map();

  /**
   * The web page's strip over the message field, which says in one place what
   * the card, the line under the chat, the checklist and the bar of edits say
   * here. draw: what it shows has changed; first: what takes the focus of a
   * question; own: the field for the person's own words, when there is one;
   * place: the element it stands in; reviewing: whether it lists the edits now.
   * @type {null | {draw: () => void, first: () => any, own: () => any, place: any, reviewing: () => boolean}}
   */
  let stageView = null;

  /** How long a question that has just come takes no answer: the press may be for the one before it. */
  const ASK_HOLD_MS = 400;

  /** When the message field's button last turned from Send into Stop or back. */
  let sendFacedAt = 0;

  /** Whether an answer given now is for the question on screen. */
  function askHeard() {
    return Boolean(askState) && Date.now() - askState.since >= ASK_HOLD_MS;
  }

  /** When the words of an answer came into the message field by themselves. */
  let wordsCameAt = 0;

  /**
   * The question goes and the person had not answered it. The words they were
   * writing wait for it, or, when nobody waits for the answer, go to the
   * message field. The person's keys go there either way: left where the
   * question was, the next letter would answer the question that comes after it.
   * @param {boolean} gone nobody waits for the answer any more
   */
  function leaveQuestion(gone) {
    if (!askState || !inputEl) return;
    const { askId, chat, questions, index, answers } = askState;
    const field = stageView ? stageView.own() : overlayInput?.classList.contains("hidden") ? null : overlayInput;
    const words = String(field?.value || "").trim();
    if (gone) wordsToMessage(answers, words, false);
    else if (words || index) begunAnswers.set(askId, { chat, asked: JSON.stringify(questions), index, answers: [...answers], words, gone: false });
    if (field && field === document.activeElement) {
      wordsCameAt = Date.now();
      inputEl.focus({ preventScroll: true });
    }
  }

  /**
   * An answer nobody waits for goes to the message field, under what is written
   * there already: what was answered to the steps before, a line for each, and
   * then the words begun. A line in the chat says so when the person may not
   * see it happen: the field had words of its own, they were in another chat,
   * or what comes back had left the screen steps ago.
   * @param {string[]} answers @param {string} words @param {boolean} late
   */
  function wordsToMessage(answers, words, late) {
    const given = [...answers, words].filter((a) => String(a || "").trim()).join("\n");
    if (!given || !inputEl) return;
    const draft = inputEl.value.trimEnd();
    inputEl.value = draft ? draft + "\n\n" + given : given;
    wordsCameAt = Date.now();
    autoGrow();
    updateBusyUi();
    if (!draft && !late && !answers.length) return;
    endAnswerPart();
    appendMsg("system", i18n("question.words_kept"));
  }

  /**
   * The host takes the question off the screen: its chat was left, or, with
   * ids, these questions, on the screen or not, wait for no answer any more.
   * @param {any[]} [ids]
   */
  function dropAsks(ids) {
    if (!Array.isArray(ids)) return hideOverlay();
    if (askState && ids.includes(askState.askId)) hideOverlay(false, true);
    for (const id of ids) {
      const begun = begunAnswers.get(id);
      if (begun) begun.gone = true;
    }
    giveBegunWords();
  }

  /** The chat on screen gets the words of its questions that were withdrawn while it was not. */
  function giveBegunWords() {
    for (const [id, begun] of begunAnswers) {
      if (!begun.gone || begun.chat !== activeSessionId) continue;
      begunAnswers.delete(id);
      wordsToMessage(begun.answers, begun.words, true);
    }
  }

  /**
   * @param {boolean} [answered] by the person, and not taken back or replaced
   * @param {boolean} [gone] nobody waits for the answer any more
   */
  function hideOverlay(answered, gone) {
    if (!answered) leaveQuestion(Boolean(gone));
    overlay?.classList.add("hidden");
    if (overlayOptions) overlayOptions.innerHTML = "";
    if (overlayActions) overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
    askState = null;
    sayWhatWaits();
    stageView?.draw();
  }

  /** @param {any} request */
  function isLspAsk(request) {
    return request.kind === "lsp.install" || request.tool === "lsp.install";
  }

  /**
   * What a permission can be answered with. One of them is the main one: a yes
   * for ever is not given by the way.
   * @param {any} request
   * @returns {{label: string, approved: boolean, always?: boolean, main?: boolean}[]}
   */
  function permissionChoices(request) {
    if (isLspAsk(request)) {
      return [
        { label: i18n("perm.skip"), approved: false },
        { label: i18n("perm.install_always"), approved: true, always: true },
        { label: i18n("perm.install_once"), approved: true, main: true },
      ];
    }
    // After untrusted text each call is asked about: a yes for ever is what
    // that text would want. So is each risky one.
    const each = request.kind === "taint" || request.kind === "risk";
    return [
      { label: i18n("perm.deny"), approved: false },
      ...(each ? [] : [{ label: i18n("perm.allow_always"), approved: true, always: true }]),
      { label: i18n("perm.allow_once"), approved: true, main: true },
    ];
  }

  /** @param {{approved: boolean, always?: boolean}} choice */
  function answerPermission(choice) {
    if (!askHeard() || askState.kind !== "permission") return;
    const askId = askState.askId;
    hideOverlay(true);
    host.postMessage({ type: "permissionReply", approved: choice.approved, always: Boolean(choice.always), askId });
  }

  /** The answer to the step on screen; the last one sends them all. @param {string} text */
  function answerQuestion(text) {
    if (!askHeard() || askState.kind === "permission") return;
    askState.answers.push(text);
    askState.index += 1;
    askState.words = "";
    askState.begun = false;
    askState.since = Date.now();
    renderQuestionStep();
  }

  /** @param {any} request @param {any} [askId] */
  function showPermissionOverlay(request, askId) {
    if (!overlay || !overlayTitle || !overlayBody || !overlayActions) return;
    hideOverlay(); // nothing of the prompt before it stays
    askState = { askId, kind: "permission", request, questions: [], index: 0, answers: [], since: Date.now(), chat: activeSessionId, words: "", begun: false };
    const isLSP = isLspAsk(request);
    overlayTitle.textContent = isLSP
      ? i18n("perm.install_lsp")
      : i18n("perm.allow_tool", { tool: request.tool || i18n("perm.tool") });
    const extra = isLSP ? i18n("perm.install_extra") : request.kind === "taint" ? i18n("perm.taint_extra") : "";
    overlayBody.textContent = [request.description, pushTarget(request), request.reason, extra]
      .filter(Boolean)
      .join("\n\n");
    overlayActions.innerHTML = "";
    permissionChoices(request).forEach((choice) => {
      const el = document.createElement("button");
      el.type = "button";
      el.className = "pill" + (choice.main ? " primary" : "");
      el.textContent = choice.label;
      el.addEventListener("click", () => answerPermission(choice));
      overlayActions.appendChild(el);
    });
    overlay.classList.remove("hidden");
    sayWhatWaits();
    stageView?.draw();
  }

  /**
   * @param {any[]} questions @param {any} [askId]
   * @param {string} [kind] "plan" for the plan's own question
   * @param {{agent?: string, task_id?: string}} [asker] the subagent whose question it is
   * @param {string} [chat] whose turn asks
   */
  function showQuestionOverlay(questions, askId, kind, asker, chat) {
    hideOverlay();
    const kept = begunAnswers.get(askId);
    begunAnswers.delete(askId);
    const { index, answers, words } = kept && kept.asked === JSON.stringify(questions) ? kept : { index: 0, answers: [], words: "" };
    askState = {
      askId, kind: kind === "plan" ? "plan" : "question", asker, questions, index, answers, since: Date.now(),
      chat: chat || activeSessionId, words, begun: Boolean(words),
    };
    renderQuestionStep();
    sayWhatWaits();
  }

  function renderQuestionStep() {
    const q = askState?.questions[askState.index];
    if (!q || !overlay || !overlayTitle || !overlayBody || !overlayOptions || !overlayActions) {
      const { answers = [], askId } = askState || {};
      hideOverlay(true);
      host.postMessage({ type: "questionReply", answers, askId });
      return;
    }
    overlayTitle.textContent = i18n("question.step", {
      n: askState.index + 1,
      total: askState.questions.length,
    });
    overlayBody.textContent = q.question || "";
    overlayOptions.innerHTML = "";
    overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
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
        btn.addEventListener("click", () => answerQuestion(opt));
        overlayOptions.appendChild(btn);
      });
    } else {
      overlayInput?.classList.remove("hidden");
      if (overlayInput) overlayInput.value = askState.words;
      const next = document.createElement("button");
      next.type = "button";
      next.className = "pill primary";
      next.textContent = i18n("question.next");
      next.addEventListener("click", () => answerQuestion(overlayInput?.value || ""));
      overlayActions.appendChild(next);
    }
    overlay.classList.remove("hidden");
    stageView?.draw();
    // The question takes the focus so the keyboard answers it (a digit picks
    // an option, Enter sends a typed answer), but never out of a text the
    // person is writing: the next key would be the answer.
    if (!isTextField(document.activeElement) || askPlace()?.contains(document.activeElement)) focusAsk();
  }

  /** Where the question stands. */
  function askPlace() {
    return stageView ? stageView.place : overlay;
  }

  /** Put the focus where the question is answered; for a permission, on the refusal. */
  function focusAsk() {
    const typed = overlayInput && !overlayInput.classList.contains("hidden") ? overlayInput : null;
    const at = stageView ? stageView.first() : overlayOptions?.querySelector("button") || typed || overlayActions?.querySelector("button");
    at?.focus({ preventScroll: true });
  }

  overlayInput?.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.isComposing) {
      ev.preventDefault();
      /** @type {HTMLElement | null} */ (overlayActions?.querySelector("button.primary"))?.click();
    }
  });

  // A key that is held down answers one question, not every one that follows.
  document.addEventListener(
    "keydown",
    (ev) => {
      if (ev.repeat && askState && (ev.key === "Enter" || ev.key === " ") && askPlace()?.contains(ev.target)) ev.preventDefault();
    },
    true
  );

  // 1…9 picks the numbered option of the question on screen, unless the key is
  // meant for a text field (the composer, the answer input) or for what stands
  // beside the chat or over it. Alt+Q leads to the question from anywhere,
  // a text field included; a host that lets the person choose the keys has it
  // in its own table (83-keys.js).
  document.addEventListener("keydown", (ev) => {
    if (!askState || ev.ctrlKey || ev.metaKey || ev.isComposing || ev.repeat) return;
    if (ev.altKey) {
      if (!fieldHost && ev.code === "KeyQ" && !ev.shiftKey) {
        ev.preventDefault();
        focusAsk();
      }
      return;
    }
    if (askState.kind === "permission" || !/^[1-9]$/.test(ev.key)) return;
    if (isTextField(/** @type {any} */ (ev.target))) return;
    if (viewHost && !viewHost.chatKey(ev.target)) return;
    const opt = askState.questions[askState.index]?.options?.[Number(ev.key) - 1];
    if (opt !== undefined) {
      ev.preventDefault();
      answerQuestion(opt);
    }
  });
