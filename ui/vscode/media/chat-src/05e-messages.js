  /** One saved call, drawn by the messages that drew it live. @param {any} tb */
  function drawSavedCall(tb) {
    const id = tb.id || `${tb.name}-${toolBlocks.size}`;
    const head = { toolCallId: id, toolName: tb.name || "tool", restored: true };
    handleToolBlock({ ...head, phase: "start" });
    if (tb.argsRaw) {
      handleToolBlock({ ...head, phase: "update", argsDelta: tb.argsRaw });
    }
    const block = toolBlocks.get(id);
    if (tb.status === "running") {
      if (tb.result) showCommandOutput(block, tb.result);
      return;
    }
    handleToolBlock({
      ...head,
      phase: "complete",
      content: tb.result || "",
      diagnostics: tb.diagnostics,
      durationMs: tb.durationMs,
      attachments: tb.attachments,
    });
  }

  /**
   * The parts of a saved answer in the order it was made. One saved before the
   * order was kept has its thoughts, its calls and its words, and no more.
   * @param {any} m a "history" row
   */
  function savedParts(m) {
    if (Array.isArray(m.segments) && m.segments.length) {
      return m.segments;
    }
    const parts = [];
    if (m.reasoning) parts.push({ kind: "reasoning", text: m.reasoning });
    if (Array.isArray(m.toolBlocks) && m.toolBlocks.length) parts.push({ kind: "tools", tools: m.toolBlocks });
    if (m.text) parts.push({ kind: "text", text: m.text });
    return parts;
  }

  /**
   * A saved answer, drawn as it was drawn live: the same parts in the same
   * order through the same functions, so a reopened chat looks the way it did.
   * @param {any} m a "history" row
   */
  function drawSavedAnswer(m) {
    feedRestoring = true;
    try {
      drawSavedParts(m);
    } finally {
      feedRestoring = false;
    }
  }

  /** @param {any} m a "history" row */
  function drawSavedParts(m) {
    resetTurnState();
    feedNewTurn(m.turnId);
    for (const part of savedParts(m)) {
      switch (part.kind) {
        case "reasoning":
          appendReasoning(part.text || "");
          finalizeReasoningSummary();
          break;
        case "text":
          if (ensureAssistant()) {
            streamRawText = part.text || "";
            commitPreToolText();
          }
          break;
        case "tools":
          (part.tools || []).forEach(drawSavedCall);
          break;
        case "notice":
          drawNotice(part.noticeKind || "retry", part.text || "");
          break;
        default:
          break;
      }
    }
    closeAnswer();
    void syncToolDiffPreviews();
    followLog();
  }

  /** The words of a user message and its buttons, side by side. @param {HTMLElement} el */
  function userWrapOf(el) {
    let wrap = userWraps.get(el);
    if (!wrap) {
      wrap = document.createElement("div");
      wrap.className = "user-wrap";
      userWraps.set(el, wrap);
      el.appendChild(wrap);
    }
    return wrap;
  }

  /** @param {string} text */
  function userTextNode(text) {
    const body = document.createElement("div");
    body.className = "user-text";
    body.textContent = text;
    return body;
  }

  /**
   * Rewind and Branch on a user message. They aim at its index in the core's
   * list, so a message gets them once that is known: with the history, or
   * after its turn for one just sent.
   * @param {HTMLElement} el @param {number} uiIndex
   */
  function addCheckpointButtons(el, uiIndex) {
    if (el.dataset.uiIndex !== undefined) {
      return;
    }
    el.dataset.uiIndex = String(uiIndex);
    const wrap = userWrapOf(el);
    const button = (cls, title, label, message) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = cls;
      btn.title = title;
      btn.textContent = label;
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        btn.disabled = true;
        host.postMessage({ type: message, uiIndex });
      });
      wrap.appendChild(btn);
    };
    button("rewind-btn", i18n("msg.rewind_title"), i18n("msg.rewind"), "rewindToMessage");
    // Rewind truncates this chat; branching keeps it and continues the
    // conversation in a copy, which is what you want when the question is
    // "what if I had asked differently" rather than "undo that".
    //
    // Not on the first message: the branch is everything BEFORE the point
    // (sessionfile.ForkSnapshot), so branching there would produce an
    // empty chat — the core rejects it, and a button that can only fail is
    // worse than no button. Starting over from nothing is /clear.
    if (uiIndex > 0) {
      button("fork-btn", i18n("msg.branch_title"), i18n("msg.branch"), "forkFromMessage");
    }
  }

  /** @param {string} role @param {string} text @param {{ uiIndex?: number; files?: any[] }} [opts] */
  function appendMsg(role, text, opts) {
    if (!messagesEl) {
      return null;
    }
    const el = document.createElement("div");
    el.className = `msg ${role}`;
    if (role === "user") {
      if (opts?.files?.length) {
        renderMsgAttachments(el, opts.files);
      }
      if (text) {
        userWrapOf(el).appendChild(userTextNode(text));
      }
      if (typeof opts?.uiIndex === "number") {
        addCheckpointButtons(el, opts.uiIndex);
      }
    } else {
      el.textContent = text;
    }
    messagesEl.appendChild(el);
    // One's own message is always shown; one drawn from the history moves nobody.
    if (opts?.own) logFollows = true;
    followLog();
    return el;
  }

  /* ---- following the end ----------------------------------------------------
   * 02-util keeps the log at its end until the reader is 40px off it. Here any
   * move up of theirs lets go, and a button leads back.
   */
  let feedTop = 0;
  /** The end was let go of only while something in the log is being pressed. */
  let feedResume = false;

  // What comes in would move the pressed button from under the pointer, and the
  // click would be lost.
  messagesEl?.addEventListener("pointerdown", (e) => {
    if (!logFollows || !e.target?.closest?.("button, a")) return;
    feedResume = true;
    logFollows = false;
  });
  function feedPressOver() {
    if (!feedResume) return;
    feedResume = false;
    logFollows = true;
    followLog();
    feedLatest();
  }
  for (const type of ["pointerup", "pointercancel"]) {
    document.addEventListener(type, () => setTimeout(feedPressOver, 0), true);
  }
  // A release that will not be heard: the window was left, or the pointer
  // taken away.
  window.addEventListener("blur", feedPressLost);
  messagesEl?.addEventListener("lostpointercapture", () => setTimeout(feedPressLost, 0));
  function feedPressLost() {
    feedPressOver();
    feedPressed = null;
    feedRelease();
  }

  const feedSlot = document.createElement("div");
  feedSlot.className = "st-latest-slot";
  const feedLatestEl = document.createElement("button");
  feedLatestEl.type = "button";
  feedLatestEl.className = "st-latest";
  feedLatestEl.textContent = i18n("feed.latest");
  // The language is settled after this is built: the markup pass words it.
  feedLatestEl.setAttribute("data-i18n", "feed.latest");
  feedLatestEl.hidden = true;
  feedSlot.appendChild(feedLatestEl);
  (messagesEl?.parentElement || document.body)?.insertBefore(feedSlot, messagesEl?.parentElement ? messagesEl.nextSibling : null);

  function feedLatest() {
    feedLatestEl.hidden = logFollows;
    if (logFollows && feedLater.size) {
      feedRelease();
      followLog();
    }
  }

  feedLatestEl.addEventListener("click", () => {
    logFollows = true;
    followLog();
    feedLatest();
    inputEl?.focus({ preventScroll: true });
  });

  messagesEl?.addEventListener("scroll", () => {
    const top = messagesEl.scrollTop;
    // At the very end after a move up, the log got shorter under the reader.
    if (top < feedTop && messagesEl.scrollHeight - top - messagesEl.clientHeight >= 2) {
      // A reader who moved while pressing has said where they want to be.
      logFollows = false;
      feedResume = false;
    }
    feedTop = top;
    feedLatest();
  });

  // The wheel says so before the scroll does, and the next piece of the answer
  // may come in between.
  messagesEl?.addEventListener("wheel", (e) => {
    if (!(e.deltaY < 0) || messagesEl.scrollHeight <= messagesEl.clientHeight) return;
    // A list or an output inside the log that can still go up takes the wheel.
    for (let el = e.target; el && el !== messagesEl; el = el.parentElement) {
      if (el.scrollTop > 0 && el.scrollHeight > el.clientHeight) return;
    }
    logFollows = false;
    feedResume = false;
    feedLatest();
  }, { passive: true });

  /**
   * The row of a call: its head and, when it folds, the body its result goes
   * into. An edit has a card of its own instead of a body.
   */
  function buildToolRow(block, name, folds) {
    const head = document.createElement("button");
    head.type = "button";
    head.className = "tool-head";
    head.innerHTML =
      `<span class="tool-icon" data-icon-for="${escapeAttr(name || "")}">${toolIconMarkup(name)}</span>` +
      `<span class="tool-label">${escapeAttr(toolDisplayName(name))}</span>` +
      `<span class="tool-sub"></span>` +
      `<span class="tool-dur"></span>` +
      `<span class="tool-stats"></span>` +
      `<span class="tool-spinner"></span>` +
      (!folds ? "" : `<span class="tool-chev">${orchIconMarkup("chevron-down", { size: "sm" })}</span>`);
    let body = null;
    if (folds) {
      // A wrapper, not the <pre> itself: the result needs a strip of its
      // own (how much there is, how to read it, how to copy it) and a
      // footer that unfolds the rest. The <pre> is one child of it.
      body = document.createElement("div");
      body.className = "tool-body hidden";
      body.innerHTML =
        `<div class="tool-body-bar">` +
        `<span class="tool-body-meta"></span>` +
        `<span class="tool-body-acts">` +
        `<button type="button" class="tool-body-btn" data-body-action="format" hidden></button>` +
        `<button type="button" class="tool-body-btn" data-body-action="copy" data-i18n="tool.body.copy">${escapeAttr(i18n("tool.body.copy"))}</button>` +
        `</span></div>` +
        `<pre class="tool-body-pre"></pre>` +
        `<button type="button" class="tool-body-more" data-body-action="expand" hidden></button>`;
      head.addEventListener("click", (e) => {
        const stats = e.target.closest?.(".tool-stats");
        const fp = block.dataset.filePath || "";
        if (stats && fp && stats.textContent.trim()) {
          e.preventDefault();
          e.stopPropagation();
          const d = blockDiff(block);
          openDiffMessage(fp, d?.before || "", d?.after || "", e.shiftKey);
          return;
        }
        const stood = head.getBoundingClientRect().top;
        body.classList.toggle("hidden");
        head.classList.toggle("open");
        feedRowChoice(block, head.classList.contains("open"));
        feedStay(head, stood);
      });
      // The body's own controls. Delegated from the wrapper so the three
      // buttons need no separate bookkeeping, and stopped here so a click
      // inside the result never reaches the head and folds it shut.
      body.addEventListener("click", (e) => {
        const btn = e.target.closest?.("[data-body-action]");
        if (!btn) return;
        e.preventDefault();
        e.stopPropagation();
        const action = btn.dataset.bodyAction;
        const stood = head.getBoundingClientRect().top;
        if (action === "format") {
          block.dataset.bodyFormat = block.dataset.bodyFormat === "raw" ? "pretty" : "raw";
        } else if (action === "expand") {
          block.dataset.bodyExpanded = block.dataset.bodyExpanded === "1" ? "0" : "1";
        } else if (action === "copy") {
          copyToolBody(block, btn);
          return;
        }
        renderToolBody(block);
        // Longer or shorter now: the reader keeps their place.
        feedStay(head, stood);
      });
    } else {
      bindWriteToolHead(block, head);
    }
    block.appendChild(head);
    if (body) block.appendChild(body);
  }

  /**
   * An edit that was refused or failed changed no file, so it is told as a
   * step with its reason. Its card was drawn while the arguments came in, and
   * left standing it read as one more change to the file.
   */
  function showRefusedWrite(block, name) {
    block.replaceChildren();
    block.classList.remove("write-card-only", "kind-write");
    delete block.dataset.diffBefore;
    delete block.dataset.diffAfter;
    buildToolRow(block, name, true);
  }

  /** @param {{ phase: string; toolCallId?: string; toolName: string; content?: string; argsDelta?: string; step?: number; diagnostics?: any[]; restored?: boolean; durationMs?: number }} msg */
  function handleToolBlock(msg) {
    if (!messagesEl) return;
    const id = toolBlockKey(msg);
    const kind = toolKind(msg.toolName);
    if (msg.phase === "start") {
      if (msg.scope !== "child") {
        commitPreToolText();
        // The next thought after this call is a row of its own, below it.
        finalizeReasoningSummary();
      }
      const host = messagesHostFor(msg);
      toolArgs.set(id, "");
      const block = document.createElement("div");
      block.className = `tool-block running kind-${kind}` + (msg.scope === "child" ? " child-tool" : "");
      block.dataset.toolId = id;
      // Restored history replays start/complete back to back, so timing it
      // would measure the replay. Only live tools carry a start stamp.
      if (!msg.restored) {
        block.dataset.startedAt = String(Date.now());
        feedFresh(block);
      }
      if (msg.taskId) block.dataset.taskId = msg.taskId;
      block.dataset.tool = msg.toolName || "";
      feedMark(block, id);
      if (typeof msg.step === "number") {
        block.dataset.step = String(msg.step);
        if (msg.scope !== "child") {
          execSteps.set(msg.step, block);
        }
      }
      if (kind === "write" && msg.scope !== "child") {
        block.classList.add("write-card-only");
        (host || messagesEl).appendChild(block);
        toolBlocks.set(id, block);
        feedStart(block, msg);
        if (msg.scope === "child" && msg.taskId) {
          const node = subagentByTask.get(msg.taskId);
          if (node) {
            node.toolCount = (node.toolCount || 0) + 1;
            renderSubagents();
          }
        } else {
          trackSubagent(msg, "start", "");
          noteLeadActivity(msg.toolName || "", "", "start");
        }
        // A restored turn is a replay, not work in progress: narrating it
        // leaves "Ls…" in the chrome strip of a session that is sitting idle.
        if (!msg.restored) {
          setChromeHint(toolDisplayName(msg.toolName) + "…", false);
        }
        followLog();
        return;
      }
      buildToolRow(block, msg.toolName, kind !== "write");
      (host || messagesEl).appendChild(block);
      toolBlocks.set(id, block);
      feedStart(block, msg);
      if (msg.scope === "child" && msg.taskId) {
        const node = subagentByTask.get(msg.taskId);
        if (node) {
          node.toolCount = (node.toolCount || 0) + 1;
          renderSubagents();
        }
      } else {
        trackSubagent(msg, "start", "");
        noteLeadActivity(msg.toolName || "", "", "start");
      }
      // A restored turn is a replay, not work in progress: narrating it
        // leaves "Ls…" in the chrome strip of a session that is sitting idle.
        if (!msg.restored) {
          setChromeHint(toolDisplayName(msg.toolName) + "…", false);
        }
      followLog();
      return;
    }

    const block = toolBlocks.get(id);
    if (!block) return;

    if (msg.phase === "update" && msg.argsDelta) {
      const prev = toolArgs.get(id) || "";
      const next = prev + msg.argsDelta;
      toolArgs.set(id, next);
      updateToolHead(block, msg.toolName, next, "", true);
      if (toolKind(msg.toolName) === "write") {
        tryShowWriteDiff(block, msg.toolName, next, "", false);
      }
      if (msg.scope !== "child") {
        trackSubagent(msg, "update", next);
      }
      syncToolDiffStats();
      return;
    }

    const argsRaw = toolArgs.get(id) || "";

    if (msg.phase === "complete") {
      const refused = kind === "write" && toolCallOutcome(msg.content) !== "ok";
      const folds = kind !== "write" || refused;
      block.classList.remove("running");
      block.classList.add("done", `kind-${kind}`);
      if (refused) showRefusedWrite(block, msg.toolName);
      const body = block.querySelector(".tool-body");
      const head = block.querySelector(".tool-head");
      const spinner = block.querySelector(".tool-spinner");
      if (spinner) spinner.remove();
      if (block.dataset.startedAt) {
        block.dataset.durationMs = String(Date.now() - Number(block.dataset.startedAt));
      } else if (typeof msg.durationMs === "number" && msg.durationMs > 0) {
        // Restored from the session snapshot: the tool was timed when it ran,
        // by whichever surface ran it (sessionfile.UIToolBlock.duration_ms).
        block.dataset.durationMs = String(msg.durationMs);
      }
      updateToolHead(block, msg.toolName, argsRaw, msg.content || "", false);
      if (block.dataset.startedAt) feedFresh(block, "st-done");
      if (head && folds) head.classList.remove("open");

      if (body && msg.content && folds) {
        // The whole result, not a slice of it. It used to be cut at 8000
        // characters with an ellipsis and no way back to the rest; the
        // body now folds instead, and unfolds on request. What the command
        // printed was whole while it ran; from here it is one more result.
        delete block.dataset.bodyExpanded;
        setToolBodyContent(block, msg.content);
        body.classList.add("hidden");
        // Its reason is in sight from the start; what the person chose holds.
        const chosen = block.dataset.opened ?? feedChoices.get("row|" + feedKey(block));
        // Refused too: the reason is what the person needs.
        const open = chosen === undefined ? toolCallOutcome(msg.content, msg.toolName) !== "ok" && !refusedByPerson(msg.content) : chosen === "1" || chosen === true;
        if (chosen !== undefined) block.dataset.opened = open ? "1" : "0";
        if (open) {
          body.classList.remove("hidden");
          head?.classList.add("open");
        }
      }

      showShots(block, msg.attachments);

      if (msg.diagnostics && msg.diagnostics.length) {
        const diag = document.createElement("div");
        diag.className = "tool-diags";
        msg.diagnostics.slice(0, 6).forEach((d) => {
          const line = document.createElement("div");
          line.className = "tool-diag " + (d.severity || "");
          line.textContent = `L${d.start_line}: ${d.message}`;
          diag.appendChild(line);
        });
        block.appendChild(diag);
      }

      if (!folds) {
        tryShowWriteDiff(block, msg.toolName, argsRaw, msg.content || "", true);
      }

      if (msg.scope !== "child") {
        trackSubagent(msg, "complete", argsRaw);
        noteLeadActivity(msg.toolName || "", argsRaw, "complete");
        if (msg.toolName === "update_working_state") noteOrchestraPhase(argsRaw);
      } else if (msg.taskId) {
        noteChildActivity(msg.taskId, msg.toolName, argsRaw, "complete", false);
      }
      if (msg.scope !== "child") feedCount(block, msg.toolName, argsRaw, msg.target, msg.content || "");
      feedKeep(block);
      syncToolDiffStats();
      toolArgs.delete(id);
      if (msg.scope !== "child") commitPreToolText();
      if (busy) {
        setChromeHint("", false);
      }
    }
    followLog();
  }

  /** A row drawn now, or just ended: it may move once. */
  function feedFresh(row, how = "st-new") {
    row.classList.add(how);
    setTimeout(() => row.classList.remove(how), 400);
  }

  /** A new row takes its place in the feed, with the subagents already known to be its own. */
  function feedStart(block, msg) {
    if (msg.scope !== "child") feedAdd(block);
    for (const node of subagentByTask.values()) {
      const task = msg.scope === "child" ? msg.taskId : "";
      const mine = node.parentToolCallId === msg.toolCallId && (node.parentTaskId || "") === (task || "");
      if (mine && (!node.turn || node.turn === block.dataset.turn)) feedHelper(node);
    }
  }

  /** @param {number} step @param {string} chunk @param {string} id the call's, when the host knows it */
  function appendExecChunk(step, chunk, id) {
    showCommandOutput((id && toolBlocks.get(id)) || execSteps.get(step), chunk);
  }

  /** What a running command prints, under its open head. @param {any} block @param {string} chunk */
  function showCommandOutput(block, chunk) {
    if (!block) return;
    const body = block.querySelector(".tool-body");
    const head = block.querySelector(".tool-head");
    if (!body) return;
    body.classList.remove("hidden");
    if (head) head.classList.add("open");
    appendToolBodyContent(block, chunk);
    followLog();
  }
