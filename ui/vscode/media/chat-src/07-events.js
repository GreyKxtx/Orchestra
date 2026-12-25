  // The web page hears only itself here (onRendererMessage, its prelude); in
  // the editor the host's messages come from another window.
  const hear = typeof onRendererMessage === "function" ? onRendererMessage : (fn) => window.addEventListener("message", fn);
  hear((event) => {
    const msg = event.data;
    if (!msg || typeof msg !== "object") {
      return;
    }
    switch (msg.type) {
      case "status": {
        const st = msg.status || "";
        if (st === "error") {
          setChromeHint(msg.detail || i18n("conn.error"), true);
        } else if (st === "connecting") {
          busyStatusText = msg.detail || i18n("conn.connecting");
          setChromeHint(msg.detail || i18n("conn.connecting"), false);
        } else if (st === "running") {
          busyStatusText = i18n("turn.working");
          setChromeHint(i18n("turn.working"), false);
        } else {
          setChromeHint("", false);
        }
        setBusy(st === "running" || st === "connecting");
        break;
      }
      case "ready":
        setChromeHint("", false);
        setBusy(false);
        noteAccessRenamed();
        break;
      case "turnInFlight":
        // Webview was rebuilt (e.g. returning from Settings) while the agent
        // turn is still running — re-arm the busy UI before the replayed
        // projection arrives.
        setBusy(true);
        break;
      case "header":
        if (typeof msg.levels === "boolean") setCoreLevels(msg.levels);
        setActiveSession(msg.sessionId || activeSessionId);
        if (msg.newAccess) showChatLevel(msg.newAccess);
        if (typeof msg.ownModel === "boolean") {
          chatOwn = { model: msg.ownModel, provider: msg.provider || "", reasoning: msg.reasoning || "" };
          initEffortMenu();
          syncEffortUi();
        }
        updateActiveTabTitle(msg.title || i18n("chrome.new_chat"));
        // A header that names no model at all (a new chat) keeps the chip;
        // one that names an empty model means none is chosen.
        setModelLabel(msg.model || "", Object.prototype.hasOwnProperty.call(msg, "model"), msg.unread);
        if (modelLabelEl && msg.provider) {
          modelLabelEl.title = `${msg.provider} · ${msg.model || ""}`;
        }
        if (typeof msg.sessionCost === "number") {
          sessionCostUSD = msg.sessionCost;
          renderCostChip();
        }
        if (modeId === "orchestra") {
          // Keep the tier breakdown pill; header carries the single main model.
          renderOrchestraPill();
        }
        break;
      case "sessionList": {
        if (!sessionMenuList) {
          break;
        }
        sessionMenuList.innerHTML = "";
        const sessions = Array.isArray(msg.sessions) ? msg.sessions : [];
        if (sessions.length === 0) {
          const empty = document.createElement("div");
          empty.className = "menu-section";
          empty.textContent = i18n("session.none");
          sessionMenuList.appendChild(empty);
          break;
        }
        /** Timestamp for grouping: prefer updated_at, fall back to the id (YYYYMMDDTHHMMSS-xxxx). */
        const sessionDate = (s) => {
          const iso = s.updated_at || s.created_at || "";
          const d = iso ? new Date(iso) : null;
          if (d && !Number.isNaN(d.getTime())) {
            return d;
          }
          const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})/.exec(s.id || "");
          return m ? new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]) : null;
        };
        const dayKey = (d) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
        const now = new Date();
        const todayKey = dayKey(now);
        const yesterdayKey = dayKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1));
        const dayLabel = (d) => {
          const k = dayKey(d);
          if (k === todayKey) {
            return i18n("session.today");
          }
          if (k === yesterdayKey) {
            return i18n("session.yesterday");
          }
          return d.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
        };
        let lastGroup = "";
        sessions.slice(0, 100).forEach((s) => {
          const d = sessionDate(s);
          const group = d ? dayLabel(d) : i18n("session.older");
          if (group !== lastGroup) {
            lastGroup = group;
            const header = document.createElement("div");
            header.className = "menu-section";
            header.textContent = group;
            sessionMenuList.appendChild(header);
          }
          const row = document.createElement("div");
          row.className = "menu-item session-row";
          row.setAttribute("role", "button");
          row.setAttribute("tabindex", "0");
          row.setAttribute("data-session-id", s.id);
          row.title = [s.model, s.msg_count ? i18n("session.messages_n", { n: s.msg_count }) : ""].filter(Boolean).join(" · ");

          const label = document.createElement("span");
          label.className = "session-row-title";
          label.textContent = s.title || s.id;
          row.appendChild(label);

          if (d) {
            const time = document.createElement("span");
            time.className = "session-row-time";
            time.textContent = d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
            row.appendChild(time);
          }

          const del = document.createElement("span");
          del.className = "session-row-del";
          del.setAttribute("data-delete-session", s.id);
          del.title = i18n("session.delete");
          del.innerHTML = orchIconMarkup("close", { size: "sm" });
          row.appendChild(del);

          sessionMenuList.appendChild(row);
        });
        break;
      }
      case "sessionTabs": {
        renderSessionTabs(msg.tabs, msg.activeId);
        break;
      }
      case "models": {
        renderModelList(Array.isArray(msg.models) ? msg.models : [], msg.current || currentModel);
        break;
      }
      case "providerModels":
        renderProviderModels(msg);
        if (modelMenu?.classList.contains("open")) placeMenu(modelMenu, modelPill);
        break;
      case "orchestraRoles": {
        orchestraRolesInfo = {
          roles: Array.isArray(msg.roles) ? msg.roles : [],
          defaultTier: msg.defaultTier || "",
          error: msg.error || "",
        };
        composerMenus?.redraw();
        if (modeId === "orchestra") {
          renderOrchestraPill();
          if (modelMenu?.classList.contains("open")) {
            renderOrchestraRolesMenu();
            placeMenu(modelMenu, modelPill);
          }
        }
        break;
      }
      case "pendingOps": {
        const payload = msg.payload || {};
        pendingState = {
          ops: Array.isArray(payload.ops) ? payload.ops : [],
          diff: Array.isArray(payload.diff) ? payload.diff : [],
          sessionId: String(msg.sessionId || ""),
          projectId: String(msg.projectId || ""),
          unlisted: msg.unlisted === true,
          turnPaths: Array.isArray(payload.turnPaths) ? payload.turnPaths.map(String) : null,
          refused: Array.isArray(payload.refused) ? payload.refused.map(String) : [],
        };
        diffReviewCursor = 0;
        renderPendingBar();
        void syncToolDiffPreviews();
        // A bar that comes back with its chat stages nothing new: what was left
        // for review then is not accepted on its own now.
        if (msg.restored !== true) {
          maybeAutoApplyPending();
        }
        break;
      }
      // The host decides the language — the editor's display language, the
      // browser's, or what the user chose — and says so here. Sent once on
      // startup and again whenever it changes, so this has to redraw what was
      // already built rather than only affect what is built next.
      case "uiLang": {
        if (!setUiLang(msg.lang)) {
          break;
        }
        applyStaticI18n();
        initModeMenu();
        initAccessMenu();
        initEffortMenu();
        syncModeUi();
        syncAccessUi();
        syncEffortUi();
        feedReword();
        // The context popover is built from labels, not from markup, so it
        // keeps the old language until something recomputes it.
        renderContextUi();
        if (!busy) {
          busyStatusText = i18n("turn.working");
        }
        // These are written as the turn goes, not from the markup's keys.
        renderSendQueue();
        break;
      }
      case "pendingCleared":
        clearPending();
        syncToolDiffStats();
        break;
      // Changes the turn wrote to disk itself. Nothing to approve, so the bar
      // stays down — but the tool blocks get the core's own before/after and
      // upgrade to the same inline diff a dry run shows.
      case "appliedOps": {
        const incoming = Array.isArray(msg.diff) ? msg.diff : [];
        if (incoming.length === 0) break;
        const byPath = new Map(appliedDiffs.map((d) => [String(d.path || ""), d]));
        for (const d of incoming) {
          byPath.set(String(d.path || ""), d);
        }
        appliedDiffs = Array.from(byPath.values());
        void syncToolDiffPreviews();
        break;
      }
      case "permissionRequest": {
        const req = msg.request || {};
        if (autoApprovesPermission(req, msg.elsewhere ? chatLevelOf(msg.sessionId) : accessLevel())) {
          host.postMessage({ type: "permissionReply", approved: true, always: false, askId: msg.askId });
          break;
        }
        // Another chat's question is asked there; here it is only answered for the person.
        if (!msg.elsewhere) showPermissionOverlay(req, msg.askId);
        break;
      }
      case "questionAsk":
        showQuestionOverlay(Array.isArray(msg.questions) ? msg.questions : [], msg.askId, msg.kind, msg.asker, msg.sessionId);
        break;
      case "asksDropped":
        dropAsks(msg.askIds);
        break;
      case "clearMessages":
        resetTrajectory();
        sendQueue = [];
        renderSendQueue();
        resetContextUsage();
        if (messagesEl) {
          messagesEl.innerHTML = "";
        }
        assistantBubble = null;
        resetTurnState();
        logFollows = true;
        feedLater.clear();
        feedRows.clear();
        feedNewTurn();
        feedLatest();
        toolBlocks.clear();
        echoedMessages.clear();
        toolArgs.clear();
        execSteps.clear();
        // The blocks these described are gone with the transcript.
        appliedDiffs = [];
        // The bar is the chat's as much as its messages are. Left up, it
        // offered the last chat's edits over the next one; the host sends them
        // again when it draws the chat they belong to.
        clearPending();
        todos = [];
        todosExpanded = false;
        todosHadOpen = false;
        subagents = [];
        subagentByTask.clear();
        saUsage.clear();
        saMessages.length = 0;
        saTurnGoal = "";
        Object.assign(saLead, { startedAt: 0, endedAt: 0, calls: 0, now: "" });
        orchestraPhase = "";
        renderSubagents();
        renderTodos();
        setWorkflow("", false);
        noteAccessRenamed();
        break;
      case "attachmentData":
        shotCame(msg);
        break;
      case "trajectory":
        replaceTrajectory(msg.recorded, msg.events, msg.error, msg.unreadable);
        if (!msg.error) saRebuildFromLog(msg.events);
        break;
      case "trajectoryEvent":
        appendTrajectoryEvent(msg.event);
        break;
      case "history": {
        const list = Array.isArray(msg.messages) ? msg.messages : [];
        // What is drawn below is this chat's, though its header may follow.
        if (msg.sessionId) setActiveSession(msg.sessionId);
        const renderOne = (m) => {
          if (m.role === "user") {
            appendMsg("user", m.text || "", {
              uiIndex: typeof m.uiIndex === "number" ? m.uiIndex : undefined,
              files: Array.isArray(m.files) ? m.files : undefined,
            });
          } else if (m.role === "system") {
            // A line a client kept in the chat: what a command answered, why
            // something did not go. Only the second is a failure.
            appendMsg(m.systemKind === "error" ? "error" : "system", noticeWords(m.text || ""));
          } else {
            drawSavedAnswer(m);
          }
        };
        // Long sessions: render only the tail eagerly. Hundreds of markdown
        // bubbles + diff cards freeze the webview for seconds; older messages
        // expand on demand.
        const HISTORY_RENDER_CAP = 60;
        if (list.length > HISTORY_RENDER_CAP) {
          const hidden = list.slice(0, list.length - HISTORY_RENDER_CAP);
          const shown = list.slice(list.length - HISTORY_RENDER_CAP);
          const moreBtn = document.createElement("button");
          moreBtn.type = "button";
          moreBtn.className = "history-more";
          moreBtn.textContent = i18n("msg.show_older", { n: hidden.length });
          moreBtn.addEventListener("click", () => {
            // What the reader has in front of them stays there, the button's
            // own room included: the browser's anchoring does not hold at the
            // very top.
            const first = moreBtn.nextSibling;
            const stood = first?.getBoundingClientRect?.().top;
            moreBtn.remove();
            const frag = document.createDocumentFragment();
            const anchor = messagesEl?.firstChild || null;
            // Temporarily redirect appendMsg output by rendering then moving:
            // simplest correct approach — render into the live container and
            // reinsert before the previously-first node in order.
            const beforeCount = messagesEl ? messagesEl.childNodes.length : 0;
            besideRunningTurn(() => hidden.forEach(renderOne));
            if (messagesEl && anchor) {
              const added = [];
              for (let i = beforeCount; i < messagesEl.childNodes.length; i++) {
                added.push(messagesEl.childNodes[i]);
              }
              added.forEach((n) => frag.appendChild(n));
              messagesEl.insertBefore(frag, anchor);
              if (first) feedStay(first, stood);
            }
            void syncToolDiffPreviews();
          });
          messagesEl?.appendChild(moreBtn);
          shown.forEach(renderOne);
        } else {
          list.forEach(renderOne);
        }
        noteAccessRenamed();
        void syncToolDiffPreviews();
        giveBegunWords();
        break;
      }
      case "queueUpdate":
        sendQueue = Array.isArray(msg.items) ? msg.items : [];
        renderSendQueue();
        break;
      case "turnAccess":
        runningTurns = Array.isArray(msg.turns) ? msg.turns : [];
        syncAccessUi();
        break;
      case "turnStart":
        beginTurn();
        noteLeadTurn("start");
        break;
      case "userInterjection":
        // A message the user sent during the turn reached the model. It goes
        // into the chat where the model got it, and what the agent does next
        // starts below it rather than streaming into the part above.
        closeAnswer();
        appendMsg("user", msg.text, {
          files: Array.isArray(msg.files) ? msg.files : undefined,
        });
        break;
      case "stepDone":
        endStep(msg.invalid === true);
        break;
      case "turnNotice":
        drawNotice(String(msg.kind || ""), String(msg.text || ""));
        break;
      case "restoreDraft":
        // Messages that never reached the turn come back to the composer
        // rather than being lost (the person stopped the turn).
        if (inputEl && typeof msg.text === "string" && msg.text) {
          inputEl.value = inputEl.value.trim() ? `${inputEl.value}\n\n${msg.text}` : msg.text;
          autoGrow();
        }
        for (const f of Array.isArray(msg.files) ? msg.files : []) {
          addFileRef(f);
        }
        updateBusyUi();
        break;
      case "turnNamed":
        feedNewTurn(msg.turnId);
        break;
      case "userEcho": {
        feedNewTurn();
        saTurnGoal = String(msg.text || "");
        const el = appendMsg("user", msg.text, {
          uiIndex: typeof msg.uiIndex === "number" ? msg.uiIndex : undefined,
          files: Array.isArray(msg.files) ? msg.files : undefined,
          own: true,
        });
        feedLatest();
        if (el && msg.echoId) {
          echoedMessages.set(msg.echoId, el);
        }
        break;
      }
      case "trusted":
        // Given anywhere, it is not asked for again in the feed.
        projectTrusted = msg.yes === true;
        if (projectTrusted) messagesEl?.querySelectorAll(".notice-act").forEach((n) => n.remove());
        break;
      case "echoGone": {
        // The core took no such message: the host keeps its words.
        echoedMessages.get(msg.echoId)?.remove();
        echoedMessages.delete(msg.echoId);
        break;
      }
      case "userIndex": {
        // Where a message drawn by userEcho has ended up in the chat: from now
        // on it can be rewound to and branched from.
        const el = echoedMessages.get(msg.echoId);
        echoedMessages.delete(msg.echoId);
        if (el && typeof msg.uiIndex === "number") {
          addCheckpointButtons(el, msg.uiIndex);
        }
        break;
      }
      case "reasoningDelta": {
        if (typeof msg.content === "string") {
          appendReasoning(msg.content);
          followLog();
        }
        break;
      }
      case "delta":
      case "deltaSync": {
        // The answer began: the thought before it is a finished row.
        if (typeof msg.content === "string" && msg.content.trim()) {
          finalizeReasoningSummary();
        }
        if (busy) {
          busyStatusText = i18n("turn.writing");
          updateBusyUi();
        }
        const bubble = ensureAssistant();
        if (bubble && typeof msg.content === "string") {
          if (msg.type === "deltaSync") {
            streamRawText = msg.content;
          } else {
            streamRawText += msg.content;
          }
          scheduleAssistantMarkdown(
            bubble,
            sanitizeAssistantStream(stripFinalEnvelope(streamRawText))
          );
          followLog();
        }
        break;
      }
      case "attachmentPreview":
        if (msg.path) {
          openExternalFile(msg.path, false);
        } else {
          appendMsg("system", i18n("composer.cannot_open_attachment", { name: msg.name || "" }));
        }
        break;
      case "childLifecycle":
        handleChildLifecycle(msg);
        break;
      case "agentMessage":
        noteAgentMessage(msg);
        break;
      case "childActivity":
        // A subagent's own tool call, from the web host, which keeps them
        // out of the chat: the Subagents tab shows what it is doing.
        noteChildActivity(msg.taskId || "", msg.toolName || "", msg.argsRaw || "", msg.phase === "complete" ? "complete" : "start", msg.phase === "start");
        break;
      case "modeSwitched": {
        // The user approved a switch (mode_switch, plan_exit). A pinned mode
        // follows it, so the next message goes on in the mode the user chose;
        // Agent stays Agent — routing is what it is for.
        const to = MODES.find((m) => m.id === msg.to);
        if (to && modeId !== "agent") {
          modeId = to.id;
          syncModeUi();
          host.setState({ ...(host.getState() || {}), modeId });
        }
        break;
      }
      case "diffViewer":
        showDiffViewer(msg.path || "", msg.before || "", msg.after || "", msg.language || "");
        break;
      case "highlightResult": {
        const cb = highlightWaiters.get(msg.requestId || "");
        if (cb) {
          highlightWaiters.delete(msg.requestId || "");
          cb(Array.isArray(msg.lines) ? msg.lines : []);
        }
        break;
      }
      case "toolBlock":
        handleToolBlock(msg);
        break;
      case "execChunk":
        if (typeof msg.step === "number" && typeof msg.chunk === "string") {
          appendExecChunk(msg.step, msg.chunk, msg.toolCallId || "");
        }
        break;
      case "todosUpdate":
        todos = Array.isArray(msg.todos) ? msg.todos : [];
        renderTodos();
        break;
      case "stepUsage": {
        const u = msg.usage || {};
        if (msg.scope !== "child") {
          // Context gauge tracks the main agent only; worker windows differ.
          ctxState.prompt = typeof u.prompt_tokens === "number" ? u.prompt_tokens : 0;
          ctxState.completion = typeof u.completion_tokens === "number" ? u.completion_tokens : 0;
          ctxState.estimated = u.source === "estimate";
          // Measured against the model the turn ran on: the project's llm:
          // can name another one (a Lead on Claude over a local llm: model).
          if (typeof u.context_tokens === "number") {
            ctxState.limitKnown = u.context_tokens > 0;
            if (ctxState.limitKnown) ctxState.limit = u.context_tokens;
          }
          if (Array.isArray(u.breakdown) && u.breakdown.length > 0) {
            ctxState.breakdown = u.breakdown;
          }
          renderContextUi();
        }
        // Live spend: each finished LLM call (planner step, worker step)
        // reports its cost here — update the chip mid-turn instead of
        // waiting for the end-of-turn turnUsage summary.
        if (typeof u.cost_usd === "number" && u.cost_usd > 0) {
          turnCostAccum += u.cost_usd;
          renderCostChip();
        }
        if (msg.scope === "child" && msg.taskId && u.source !== "estimate") noteChildUsage(msg.taskId, u);
        break;
      }
      case "turnUsage": {
        // Server total is authoritative — drop the live per-step estimate.
        turnCostAccum = 0;
        lastTurnUsage = msg.usage || null;
        if (typeof msg.sessionCost === "number" && msg.sessionCost > 0) {
          sessionCostUSD = msg.sessionCost;
        } else if (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0) {
          sessionCostUSD += lastTurnUsage.cost_usd;
        }
        renderCostChip();
        appendTurnCostNote(lastTurnUsage);
        break;
      }
      case "credits": {
        creditsInfo = {
          supported: msg.supported === true,
          provider: msg.provider || "",
          balance: typeof msg.balance === "number" ? msg.balance : 0,
        };
        renderCostChip();
        break;
      }
      case "contextInfo": {
        const info = msg.info || {};
        if (typeof info.contextLimit === "number" && info.contextLimit > 0) {
          ctxState.limit = info.contextLimit;
          ctxState.limitKnown = info.limitKnown !== false;
        }
        if (typeof info.maxResponseTokens === "number" && info.maxResponseTokens > 0) {
          ctxState.maxResponse = info.maxResponseTokens;
        }
        renderContextUi();
        break;
      }
      case "workflowStage": {
        const st = msg.stage || {};
        const stageId = st.stage_id || st.stageId || "";
        if (msg.phase === "start") {
          if (st.name && st.name !== workflowActiveName) {
            workflowActiveName = st.name;
            workflowStages.clear();
          }
          setWorkflow(st.name || "workflow", true);
          if (stageId) {
            workflowStages.set(stageId, {
              id: stageId,
              name: stageId,
              state: "running",
              attempt: st.attempt || 0,
            });
            renderWorkflowStages();
          }
        } else if (msg.phase === "done" && stageId) {
          const slot = workflowStages.get(stageId) || {
            id: stageId,
            name: stageId,
            state: "pending",
            attempt: st.attempt || 0,
          };
          const action = (st.action || "").toLowerCase();
          if (action.startsWith("redo")) {
            slot.state = "redo";
          } else if (action === "fail") {
            slot.state = "fail";
          } else {
            slot.state = "done";
          }
          workflowStages.set(stageId, slot);
          renderWorkflowStages();
        }
        break;
      }
      case "commandRun":
        // What it has shown of its stages comes after it, anew.
        commandRun = msg.run || null;
        setWorkflow("", false);
        updateBusyUi();
        break;
      case "healthStatus":
        setLspStatus(msg.lspStatus || "");
        break;
      case "systemNote":
        appendMsg("system", msg.text || "");
        break;
      case "skillsList":
        SKILL_CMDS = (Array.isArray(msg.skills) ? msg.skills : []).map((s) => ({
          cmd: "/" + (s.name || ""),
          desc: s.description || "",
        }));
        break;
      case "mentionResults": {
        const hit = inputEl ? detectPaletteQuery(inputEl.value) : null;
        if (!hit || hit.mode !== "mention" || hit.query !== (msg.query ?? "")) {
          break;
        }
        renderPalette("mention", Array.isArray(msg.files) ? msg.files : []);
        break;
      }
      case "tool": {
        const toolName = msg.toolName || "tool";
        const line = msg.done
          ? `✓ ${toolName}${msg.detail ? `: ${msg.detail}` : ""}`
          : `→ ${toolName}${msg.detail ? `: ${msg.detail}` : ""}`;
        appendMsg("tool", line);
        assistantBubble = null;
        break;
      }
      case "error":
        appendMsg("error", msg.message || "error");
        break;
      case "turnComplete":
        noteLeadTurn("end");
        closeAnswer();
        if (!msg.queuedNext) {
          setBusy(false);
        }
        if (!msg.ok) {
          setChromeHint(i18n("turn.failed"), true);
        }
        break;
      case "filesPicked": {
        if (Array.isArray(msg.files)) {
          for (const f of msg.files) {
            addFileRef(f);
          }
        }
        break;
      }
      default:
        break;
    }
  });

  /**
   * Small grey transcript note with the turn cost. In orchestra mode (or any
   * multi-model turn) each model gets its own "model $cost · N×" segment so
   * it is clear what each tier position cost.
   */
  function appendTurnCostNote(usage) {
    if (!messagesEl || !usage) {
      return;
    }
    const cost = typeof usage.cost_usd === "number" ? usage.cost_usd : 0;
    if (cost <= 0) {
      return;
    }
    const entries = Array.isArray(usage.entries) ? usage.entries : [];
    const parts = [i18n("cost.turn", { amount: formatUsd(cost) })];
    // Prompt-cache hit, when the provider reports one (Anthropic via a
    // gateway or native). Local models never set this. Without it, a long
    // Anthropic-through-OpenRouter turn that re-billed its whole transcript
    // every step looked the same as one that cached it — this is what would
    // have shown the field run's $2.18 turn was paying full price.
    const cached = typeof usage.cached_prompt_tokens === "number" ? usage.cached_prompt_tokens : 0;
    const promptTotal = typeof usage.prompt_tokens === "number" ? usage.prompt_tokens : 0;
    if (cached > 0 && promptTotal > 0) {
      parts.push(i18n("cost.turn_cache", { pct: Math.round((cached / promptTotal) * 100) }));
    }
    if (entries.length > 1 || (modeId === "orchestra" && entries.length > 0)) {
      entries.forEach((en) => {
        const calls = typeof en.calls === "number" && en.calls > 1 ? " ×" + en.calls : "";
        parts.push(shortModelName(en.model) + " " + formatUsd(en.cost_usd || 0) + calls);
      });
    }
    const el = document.createElement("div");
    el.className = "usage-note";
    el.textContent = parts.join("   ·   ");
    messagesEl.appendChild(el);
    followLog();
  }

  document.addEventListener("keydown", (e) => {
    if (!isDiffReviewKey(e)) return;
    const n = pendingState.diff.length;
    if (e.key === "ArrowUp") {
      e.preventDefault();
      diffReviewCursor = Math.max(0, diffReviewCursor - 1);
      renderPendingReviewList();
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      diffReviewCursor = Math.min(n - 1, diffReviewCursor + 1);
      renderPendingReviewList();
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      applyPendingChanges();
      return;
    }
    // Per-file decisions: keep this one, throw this one away. Everything else
    // in the turn stays pending, which is the whole point of the review list.
    if (e.key === "a" || e.key === "A") {
      e.preventDefault();
      settleSelectedPendingFile(true);
      return;
    }
    if (e.key === "x" || e.key === "X") {
      e.preventDefault();
      settleSelectedPendingFile(false);
    }
  });

  // The environment's own language is the starting point, so the first frame
  // is already right for most people; the host may correct it (a VS Code
  // setting, a saved choice) with a "uiLang" message straight after.
  setUiLang("");
  applyStaticI18n();
  initModeMenu();
  initEffortMenu();
  initAccessMenu();
  syncModeUi();
  syncEffortUi();
  syncAccessUi();
  renderContextUi();
  autoGrow();
  host.postMessage({ type: "ready" });
