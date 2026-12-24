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
    resetTurnState();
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
          const d = blockDiff(block);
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
    if (msg.phase === "start") {
      if (msg.scope !== "child") {
        commitPreToolText();
        // The next thought after this call is a row of its own, below it.
        finalizeReasoningSummary();
        // A diff lives outside the fold. Finish the preceding group so a
        // later test run cannot appear above the edit it was testing.
        if (kind === "write") {
          settleToolTrace();
          toolTraceEl = toolTraceSummary = null;
          turnToolCount = { read: 0, search: 0, write: 0, other: 0 };
        }
      }
      const host = messagesHostFor(msg);
      if (msg.scope !== "child" && kind !== "write") bumpToolTraceCount(msg.toolName);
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
        // body now folds instead, and unfolds on request. What the command
        // printed was whole while it ran; from here it is one more result.
        delete block.dataset.bodyExpanded;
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
        tryShowWriteDiff(block, msg.toolName, argsRaw, msg.content || "", true);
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
      if (msg.scope !== "child") commitPreToolText();
      if (busy) {
        setChromeHint("", false);
      }
    }
    const parent = block.parentElement;
    if (parent && parent !== messagesEl) parent.scrollTop = parent.scrollHeight;
    followLog();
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
