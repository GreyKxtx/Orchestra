  function appendHistoryAssistantTurn(text, opts) {
    if (!messagesEl) {
      return;
    }
    resetTurnState();
    assistantTurn = document.createElement("div");
    assistantTurn.className = "msg assistant-turn";
    assistantTurnInner = document.createElement("div");
    assistantTurnInner.className = "assistant-turn-inner";
    assistantTurn.appendChild(assistantTurnInner);
    messagesEl.appendChild(assistantTurn);

    // A saved turn keeps its reasoning as one text: one Think row at the head
    // of the trace, the way the live turn began.
    const reasoning = (opts?.reasoning || "").trim();
    if (reasoning) {
      makeThinkRow(reasoning);
    }

    const tools = Array.isArray(opts?.toolBlocks) ? opts.toolBlocks : [];
    for (const tb of tools) {
      const id = tb.id || `${tb.name}-${toolBlocks.size}`;
      handleToolBlock({ phase: "start", toolCallId: id, toolName: tb.name || "tool", restored: true });
      if (tb.argsRaw) {
        handleToolBlock({
          phase: "update",
          toolCallId: id,
          toolName: tb.name || "tool",
          argsDelta: tb.argsRaw,
          restored: true,
        });
      }
      handleToolBlock({
        phase: "complete",
        toolCallId: id,
        toolName: tb.name || "tool",
        content: tb.result || "",
        diagnostics: tb.diagnostics,
        durationMs: tb.durationMs,
        restored: true,
      });
      if (toolKind(tb.name) === "write" && (tb.diffBefore !== undefined || tb.diffAfter !== undefined)) {
        const block = toolBlocks.get(id);
        const fp = toolPathFromArgs(tb.name || "", tb.argsRaw || "", tb.result || "");
        if (fp && isMutatingToolBlock(block)) {
          rememberBlockDiff(block, tb.diffBefore || "", tb.diffAfter || "");
          void attachInlineToolDiff(block, fp, tb.diffBefore || "", tb.diffAfter || "");
        }
      }
    }

    if (text) {
      assistantBubble = document.createElement("div");
      applyAssistantMarkdown(assistantBubble, text);
      assistantTurnInner.appendChild(assistantBubble);
    }

    settleToolTrace();
    resetTurnState();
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

  /** @param {string} role @param {string} text @param {{ uiIndex?: number; files?: any[]; reasoning?: string; toolBlocks?: any[] }} [opts] */
  function appendMsg(role, text, opts) {
    if (!messagesEl) {
      return null;
    }
    // A saved answer is the stream as it came, the closing {"patches":[]}
    // included: the live bubble strips it, so a reopened chat must too.
    if (role === "assistant" && typeof text === "string") {
      text = stripFinalEnvelope(text);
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
    } else if (role === "system") {
      el.className = "msg system";
      el.textContent = text;
    } else if (role === "assistant" && (opts?.toolBlocks?.length || opts?.reasoning)) {
      appendHistoryAssistantTurn(text, opts);
      return null;
    } else if (role === "assistant") {
      applyAssistantMarkdown(el, text);
    } else {
      el.textContent = text;
    }
    messagesEl.appendChild(el);
    if (role === "user") logFollows = true;
    followLog();
    return el;
  }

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
          const d = findDiffForPath(fp);
          openDiffMessage(fp, d?.before || "", d?.after || "", e.shiftKey);
          return;
        }
        body.classList.toggle("hidden");
        head.classList.toggle("open");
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
        if (action === "format") {
          block.dataset.bodyFormat = block.dataset.bodyFormat === "raw" ? "pretty" : "raw";
        } else if (action === "expand") {
          block.dataset.bodyExpanded = block.dataset.bodyExpanded === "1" ? "0" : "1";
        } else if (action === "copy") {
          copyToolBody(block, btn);
          return;
        }
        renderToolBody(block);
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
    const host = messagesHostFor(msg);

    if (msg.phase === "start") {
      if (msg.scope !== "child") {
        commitPreToolText();
        // The next thought after this call is a row of its own, below it.
        finalizeReasoningSummary();
        bumpToolTraceCount(msg.toolName);
      } else {
        assistantBubble = null;
      }
      toolArgs.set(id, "");
      const block = document.createElement("div");
      block.className = `tool-block running kind-${kind}` + (msg.scope === "child" ? " child-tool" : "");
      block.dataset.toolId = id;
      // Restored history replays start/complete back to back, so timing it
      // would measure the replay. Only live tools carry a start stamp.
      if (!msg.restored) {
        block.dataset.startedAt = String(Date.now());
        noteTurnToolStart();
      }
      if (msg.taskId) block.dataset.taskId = msg.taskId;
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
        if (host && host !== messagesEl) host.scrollTop = host.scrollHeight;
        followLog();
        return;
      }
      buildToolRow(block, msg.toolName, kind !== "write");
      (host || messagesEl).appendChild(block);
      toolBlocks.set(id, block);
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
      if (host && host !== messagesEl) host.scrollTop = host.scrollHeight;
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
        tryShowWriteDiff(block, msg.toolName, next, "");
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
        noteTurnToolEnd();
      } else if (typeof msg.durationMs === "number" && msg.durationMs > 0) {
        // Restored from the session snapshot: the tool was timed when it ran,
        // by whichever surface ran it (sessionfile.UIToolBlock.duration_ms).
        block.dataset.durationMs = String(msg.durationMs);
      }
      updateToolHead(block, msg.toolName, argsRaw, msg.content || "", false);
      if (head && folds) head.classList.remove("open");

      if (body && msg.content && folds) {
        // The whole result, not a slice of it. It used to be cut at 8000
        // characters with an ellipsis and no way back to the rest; the
        // body now folds instead, and unfolds on request.
        setToolBodyContent(block, msg.content);
        body.classList.add("hidden");
      }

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
        tryShowWriteDiff(block, msg.toolName, argsRaw, msg.content || "");
      }

      if (msg.scope !== "child") {
        trackSubagent(msg, "complete", argsRaw);
        noteLeadActivity(msg.toolName || "", argsRaw, "complete");
        if (msg.toolName === "update_working_state") noteOrchestraPhase(argsRaw);
      } else if (msg.taskId) {
        noteChildActivity(msg.taskId, msg.toolName, argsRaw, "complete", false);
      }
      syncToolDiffStats();
      toolArgs.delete(id);
      assistantBubble = null;
      if (busy) {
        setChromeHint("", false);
      }
    }
    if (host && host !== messagesEl) host.scrollTop = host.scrollHeight;
    followLog();
  }

  function appendExecChunk(step, chunk) {
    const block = execSteps.get(step);
    if (!block) return;
    const body = block.querySelector(".tool-body");
    const head = block.querySelector(".tool-head");
    if (!body) return;
    body.classList.remove("hidden");
    if (head) head.classList.add("open");
    appendToolBodyContent(block, chunk);
    followLog();
  }
