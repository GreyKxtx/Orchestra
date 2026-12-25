  // ---- the strip over the message field ---------------------------------------
  //
  // What the chat is doing and what it wants of the person, in one place: the
  // plan that waits for a word, the work and what runs now, a question, why the
  // work stopped, the edits to settle. The renderer keeps the state and its own
  // elements for the editor's panel; this page hides those (css/stages.css) and
  // draws the strip from the same state, after every message that changes it.

  /**
   * The stage the strip stands at. What needs the person goes before what goes
   * on by itself.
   * @param {any} state {ask?: {kind: string}, error?: any, running?: boolean, edits?: number, commit?: any}
   * @returns {"plan" | "work" | "ask" | "error" | "edits" | "commit" | null}
   */
  function stageOf(state) {
    const s = state && typeof state === "object" ? state : {};
    if (s.ask && typeof s.ask === "object") return s.ask.kind === "plan" ? "plan" : "ask";
    if (s.error) return "error";
    if (s.running === true) return "work";
    if (Number(s.edits) > 0) return "edits";
    if (s.commit && typeof s.commit === "object") return "commit";
    return null;
  }

  /** Why a turn ended, by what the core said of it. The first that fits. */
  const HALT_REASONS = [
    [/no checkpoint|nothing to resume|belongs to session/i, "no_resume"],
    // Before the connection: "unexpected EOF" is where the answer was cut.
    [/invalid json format|repeatedly produced invalid output|tool call name is empty|LLM response is nil|cut off at the output token limit/i, "unreadable"],
    [/unauthori[sz]ed|invalid.{0,12}api.?key|authentication|\b(401|403)\b/i, "key"],
    [/insufficient|\bbalance\b|\bcredits?\b|\bquota\b|\b402\b/i, "balance"],
    [/rate.?limit|too many requests|\b429\b/i, "limit"],
    [/context (length|window)|maximum context|too many tokens/i, "window"],
    [/deadline exceeded|timed? ?out/i, "timeout"],
    [/endpoint unreachable|connection (was )?(refused|reset|dropped)|connectex|dial tcp|no such host|https?:\/\/\S+: (unexpected )?EOF/i, "no_server"],
  ];

  /** @param {{raw: string, interrupted: boolean, offer?: any}} halt */
  function haltReason(halt) {
    if (halt.offer) return offerWords(halt.offer);
    if (halt.interrupted) return i18n("stage.halt.interrupted");
    const known = HALT_REASONS.find(([re]) => re.test(halt.raw));
    return i18n("stage.halt." + (known ? known[1] : "other"));
  }

  /** @param {any} wrap the message field's own box @param {any} field what the strip stands on */
  function createStages(wrap, field) {
    const el = UI.el;
    const { button, iconButton, put, acts, ownWords, permissionTitle, questionHead, drawPermission, drawQuestion, planText, checklist, fillChecklist, flowSteps, isRefused, statsInto, fileRow } = stageParts;
    const root = el("section", "sg");
    root.id = "stages";
    root.hidden = true;
    root.tabIndex = -1;
    const line = el("ol", "sg-line");
    const body = el("div", "sg-body");
    root.append(line, body);
    // Outside what is hidden: a screen reader hears only what changes in a
    // region that was there.
    const said = el("p", "sg-said");
    said.setAttribute("role", "status");
    wrap.insertBefore(root, field);
    wrap.insertBefore(said, field);
    wrap.dataset.stages = "";
    const look = holdPresses(root);
    /** When the body was last drawn anew or the list of files changed: the list's keys wait too. */
    let changedAt = 0;

    /** Why the last turn of the chat on screen stopped. @type {any} */
    let halt = null;
    /** The person went on to the edits past the reason. */
    let haltRead = false;
    /** How many questions of this chat wait, the one on screen among them. */
    let waiting = 0;
    /** The checklist under the work is unfolded. */
    let listOpen = false;
    /** The person has said what is wrong with the plan, or is about to. */
    let mending = false;
    /** Discarding everything waits for a second word. */
    let confirming = false;
    /** When the workflow on screen began: the renderer's clock is a turn's. */
    let flowSince = 0;

    // ---- what is shown -------------------------------------------------------

    const editCount = () => pendingState.diff.length || pendingState.ops.length || (pendingState.unlisted ? 1 : 0);
    const steps = () => todos.map((t) => ({ ...t, status: normalizeTodoStatus(t.status) })).filter((t) => t.status !== "cancelled");

    function stateNow() {
      return {
        ask: askState,
        error: haltRead ? null : halt,
        running: busy || Boolean(commandRun),
        edits: editCount(),
        commit: commits.here(),
      };
    }

    // ---- the plan ----------------------------------------------------------------

    function drawPlan() {
      const [yes, no] = askState.questions[askState.index].options;
      const box = document.createDocumentFragment();
      box.append(questionHead(i18n("stage.plan_ready")));
      const list = steps();
      if (list.length) {
        box.append(checklist(list, i18n("stage.plan")));
      } else if (planText()) {
        const text = el("div", "sg-plan md-body");
        text.tabIndex = 0;
        text.innerHTML = renderMarkdownToHtml(planText());
        box.append(text);
      }
      if (mending || askState.begun) {
        // A no in the core's own words comes first: "yes, but…" would be read
        // as a yes, and a single word would be lost.
        box.append(ownWords(i18n("stage.plan_what"), (words) => answerQuestion(words ? no + ". " + words : no)));
        return box;
      }
      const foot = el("div", "sg-row");
      foot.append(
        el("span", "sg-dim", i18n("stage.plan_note")),
        acts(
          button("", i18n("stage.mend"), () => {
            mending = true;
            draw();
            body.querySelector("input")?.focus({ preventScroll: true });
          }),
          button("sg-main", i18n("stage.start"), () => answerQuestion(yes))
        )
      );
      box.append(foot);
      return box;
    }

    // ---- the work ---------------------------------------------------------------

    /** What runs now, in the words of its row in the chat. */
    function nowText() {
      if (workflowActiveName) {
        const at = Array.from(workflowStages.values()).filter((s) => s.state === "running").pop();
        return at ? workflowActiveName + ": " + at.name : workflowActiveName;
      }
      const row = Array.from(toolBlocks.values()).filter((b) => b.isConnected && b.classList?.contains("running")).pop();
      const name = row?.querySelector(".tr-name")?.textContent;
      if (name) return (name + " " + (row.querySelector(".tr-detail")?.textContent || "")).trim();
      return (!busy && commandRun?.name) || busyStatusText || i18n("turn.working");
    }

    function clockText() {
      const from = busySince || flowSince;
      const sec = from ? Math.floor((Date.now() - from) / 1000) : 0;
      if (sec < 1) return "";
      return formatSeconds(sec);
    }

    /** @type {any} the nodes of the work's row, while it is shown */
    let work = null;

    function drawWork() {
      const row = el("div", "sg-row");
      const sign = el("span", "sg-mark");
      sign.innerHTML = mark("live");
      const now = el("button", "sg-now");
      now.type = "button";
      now.title = i18n("desk.trace");
      now.addEventListener("click", () => setView("trajectory"));
      const meta = el("span", "sg-dim sg-meta");
      const clock = el("span", "sg-dim sg-clock");
      const fold = el("button", "sg-fold");
      fold.type = "button";
      fold.addEventListener("click", () => {
        listOpen = !listOpen;
        draw();
      });
      // Stop is the message field's own button: were it here too, the next stage
      // would put "Apply" or "Allow" under a press meant for it.
      row.append(sign, now, meta, clock, fold);
      const list = checklist([], i18n("todos.aria"));
      work = { now, meta, clock, fold, list };
      const box = document.createDocumentFragment();
      box.append(row, list);
      return box;
    }

    function updateWork() {
      const list = workflowActiveName ? flowSteps() : steps();
      const helpers = Array.from(subagentByTask.values()).filter((n) => n.status === "running" || n.status === "waiting").length;
      put(work.now, "textContent", nowText());
      const meta = [helpers ? i18nCount("stage.helpers", helpers) : "", list.length ? i18n("stage.x_of_y", { x: list.filter((t) => t.status === "done").length, y: list.length }) : ""];
      put(work.meta, "textContent", meta.filter(Boolean).join(" · "));
      put(work.clock, "textContent", clockText());
      work.fold.hidden = !list.length;
      iconButton(work.fold, listOpen ? "chevron-up" : "chevron-down", i18n(listOpen ? "stage.hide_steps" : "stage.show_steps"));
      work.fold.setAttribute("aria-expanded", String(listOpen));
      work.list.hidden = !listOpen || !list.length;
      if (!work.list.hidden) fillChecklist(work.list, list);
    }

    // ---- why it stopped ------------------------------------------------------------

    function drawHalt() {
      const box = document.createDocumentFragment();
      box.append(el("p", "sg-q", haltReason(halt)));
      const words = [halt.raw, halt.refused].filter(Boolean).join("\n");
      if (words) {
        const more = el("details", "sg-more");
        const pre = el("pre", "sg-cmd");
        pre.append(el("code", "", words));
        more.append(el("summary", "", i18n("stage.details")), pre);
        box.append(more);
      }
      if (halt.offer) {
        // Over the buttons, not under "Details": the press had no other answer.
        if (halt.refused) box.append(el("p", "sg-note sg-warn", i18n(/a turn is running/.test(halt.refused) ? "refuse.trust_busy" : "refuse.trust_failed")));
        box.append(offerRow(halt.offer));
        return box;
      }
      // One turn at a time in a project: another chat's has to end first.
      const elsewhere = runningTurns.some((t) => !t.here && t.projectId === currentProjectId);
      const goes = halt.canResume && !elsewhere;
      const foot = el("div", "sg-row");
      const what = !halt.canResume ? "stage.write_to_go_on" : elsewhere ? "stage.wait_other" : halt.refused ? "stage.try_again" : "stage.goes_on_from";
      foot.append(
        el("span", "sg-dim", i18n(what)),
        acts(
          toEdits(),
          goes
            ? button("sg-main", i18n("stage.continue"), () =>
                host.postMessage({ type: "send", text: "", mode: "", profile: "", files: [], resume: halt.turnId, ...accessFlags() })
              )
            : null
        )
      );
      box.append(foot);
      return box;
    }

    /** The edits that wait are reached past the reason. */
    function toEdits() {
      if (!editCount()) return null;
      return button("", i18n("stage.to_edits"), () => {
        haltRead = true;
        draw();
      });
    }

    /** What can be done about the provider: trust the project, pick a model, send again. */
    function offerRow(offer) {
      const foot = el("div", "sg-row");
      const goOn = offer.msg ? "send" : offer.compact !== undefined ? "compact" : "continue";
      const back = offer.msg ? button("", i18n("refuse.back"), haltBack) : null;
      const again = button("sg-main", i18n("refuse." + goOn), haltAgain);
      const ready = offerReady();
      if (offer.act === "trust" && !ready) {
        const more = peekProjectState(currentProjectId)?.ignoredSettings || [];
        const yes = button("sg-main", i18n(offer.busy ? "refuse.trusting" : "refuse.trust_and_" + goOn), () => void haltTrust());
        yes.disabled = offer.busy === true;
        foot.append(el("span", "sg-dim", more.length ? i18n("refuse.trust_more", { keys: more.join(", ") }) : i18n("refuse.trust_all")), acts(toEdits(), back, yes));
        return foot;
      }
      const choose = button(ready ? "" : "sg-main", i18n("refuse.choose"), (e) => {
        e?.stopPropagation?.();
        modelPill?.click();
      });
      foot.append(el("span", "sg-dim", ""), acts(toEdits(), back, choose, ready ? again : null));
      return foot;
    }

    // ---- the edits -------------------------------------------------------------------

    /** @type {any} the nodes of the edits, while they are shown */
    let edits = null;

    function drawEdits() {
      const box = document.createDocumentFragment();
      if (confirming) {
        const row = el("div", "sg-row");
        row.append(
          el("span", "sg-q", i18n("stage.discard_all")),
          acts(
            button("", i18n("stage.keep_edits"), () => {
              confirming = false;
              draw();
            }),
            button("sg-danger", i18n("pending.discard_aria"), () => {
              confirming = false;
              discardPendingChanges();
              draw();
            })
          )
        );
        box.append(row);
        edits = null;
        return box;
      }
      const row = el("div", "sg-row");
      const label = el("button", "sg-now");
      label.type = "button";
      const fold = el("button", "sg-fold");
      fold.type = "button";
      const toggle = () => {
        pendingExpanded = !pendingExpanded;
        draw();
      };
      label.addEventListener("click", toggle);
      fold.addEventListener("click", toggle);
      const stats = el("span", "sg-stats");
      const drop = button("", i18n("pending.discard_aria"), () => {
        confirming = true;
        draw();
      });
      const apply = button("sg-main", "", () => {
        // What changed on the disk holds back all of them: the rest go without it.
        const free = pendingState.diff.map((d) => String(d.path || "")).filter((p) => !isRefused(p));
        applyPendingChanges(pendingState.refused?.length ? free : undefined);
      });
      row.append(label, stats, fold, acts(drop, apply));
      const note = el("p", "sg-note sg-warn");
      const list = el("ul", "sg-files");
      list.setAttribute("aria-label", i18n("stage.files"));
      box.append(row, note, list);
      edits = { label, stats, fold, apply, note, list };
      return box;
    }

    function updateEdits() {
      const told = new Map(waitingEdits().files.map((f) => [f.path, f]));
      const files = pendingState.diff.map((d) => ({ d, path: String(d.path || ""), stats: editCounts(told.get(normPendingPath(d.path)) || { path: d.path, ...editTexts(d) }) }));
      const n = files.length || pendingState.ops.length;
      put(edits.label, "textContent", !n ? i18n("pending.unlisted") : i18nCount("stage.changed", n));
      // The sum of what is not known for one of them would not be true.
      const known = files.every((f) => f.stats);
      statsInto(edits.stats, known ? files.reduce((sum, f) => ({ add: sum.add + f.stats.add, del: sum.del + f.stats.del }), { add: 0, del: 0 }) : null);
      const open = pendingExpanded && files.length > 0;
      edits.fold.hidden = !files.length;
      iconButton(edits.fold, open ? "chevron-up" : "chevron-down", i18n(open ? "pending.collapse" : "pending.expand"));
      edits.fold.setAttribute("aria-expanded", String(open));
      const refused = files.filter((f) => isRefused(f.path));
      edits.note.hidden = !refused.length;
      const free = files.length - refused.length;
      const note = [i18n("stage.refused", { files: refused.map((f) => f.path).join(", ") }), free ? i18n("stage.others_wait") : ""];
      put(edits.note, "textContent", refused.length ? note.filter(Boolean).join(" ") : "");
      edits.apply.hidden = refused.length > 0 && free === 0;
      put(edits.apply, "textContent", i18n(refused.length ? "stage.apply_rest" : "pending.apply_aria"));
      edits.list.hidden = !open;
      if (open) updateFiles(files);
      const off = String(settleNow().waits > 0);
      for (const b of body.querySelectorAll(".sg-acts button")) if ((b.getAttribute("aria-disabled") || "false") !== off) b.setAttribute("aria-disabled", off);
    }

    function updateFiles(files) {
      UI.list(
        edits.list,
        files,
        (f) => f.path,
        (f) => fileRow(f.path),
        (li, f) => {
          const at = files.indexOf(f);
          li.classList.toggle("is-at", at === diffReviewCursor);
          li.dataset.refused = String(isRefused(f.path));
          statsInto(li.querySelector(".sg-stats"), f.stats);
        }
      );
      edits.list.querySelector(".is-at")?.scrollIntoView({ block: "nearest" });
    }

    // ---- the line of stages -------------------------------------------------------------

    /** @param {string} stage */
    function drawLine(stage) {
      const planned = stage === "plan" || todos.length > 0;
      const changed = editCount() > 0;
      const all = [...(planned ? ["plan"] : []), "work", ...(planned || changed ? ["edits"] : []), ...(stage === "commit" ? ["commit"] : [])];
      const at = ["plan", "edits", "commit"].includes(stage) ? stage : "work";
      const going = /ing$/.test(commits.here()?.step || "");
      const tone = { ask: "ask", plan: "ask", error: "err", work: "run", edits: "ask", commit: going ? "run" : "ask" }[stage];
      line.classList.toggle("sg-slim", all.length < 2);
      UI.list(
        line,
        all,
        (id) => id,
        () => {
          const li = el("li", "sg-seg");
          li.append(el("i", "sg-bar"), el("span", "sg-label"));
          return li;
        },
        (li, id) => {
          const state = id === at ? tone : all.indexOf(id) < all.indexOf(at) ? "done" : "next";
          put(li.children[1], "textContent", i18n("stage." + id));
          li.dataset.state = state;
          if (id === at) li.setAttribute("aria-current", "step");
          else li.removeAttribute("aria-current");
        }
      );
    }

    // ---- all of it --------------------------------------------------------------------------

    let shown = "";
    /** @type {string | null} */
    let stage = null;
    let ticker = 0;
    let watcher = 0;
    let filesShown = "";

    const offerKey = (o) => JSON.stringify([o.act, o.provider, o.trusted, o.busy, modelLabelEl?.textContent, offerReady(), peekProjectState(currentProjectId)?.ignoredSettings]);

    /** What the body holds: drawn anew only when this changes. */
    function bodyKey() {
      const lang = currentUiLang();
      if (stage === "ask" || stage === "plan") return [lang, stage, askState.askId, askState.since, askState.index, mending, shortcuts.say("question")].join("|");
      if (stage === "error") return [lang, stage, halt.turnId, halt.raw, halt.refused, halt.canResume, editCount() > 0, runningTurns.length, halt.offer && offerKey(halt.offer)].join("|");
      if (stage === "commit") return [lang, stage, commits.key()].join("|");
      return [lang, stage, stage === "edits" && confirming].join("|");
    }

    /** Whether the plan's question has the two answers its buttons stand for. */
    const isPlan = () => stage === "plan" && (askState.questions[askState.index]?.options || []).length === 2;

    function drawBody() {
      if (stage === "ask" && askState.kind === "permission") return drawPermission();
      if (stage === "ask" || stage === "plan") return isPlan() ? drawPlan() : drawQuestion();
      if (stage === "error") return drawHalt();
      if (stage === "commit") return commits.draw();
      return stage === "work" ? drawWork() : drawEdits();
    }

    /** The key that leads to the question, if there is one. */
    function keyHint() {
      const keys = shortcuts.say("question");
      return keys ? " " + i18n("stage.key_hint", { keys }) : "";
    }

    /** What a screen reader is told of a new stage. Not of what goes on inside it. */
    function sayStage() {
      if (!stage) return "";
      if (stage === "plan") return i18n("stage.plan_ready") + keyHint();
      if (stage === "ask") {
        const what = askState.kind === "permission" ? permissionTitle(askState.request) : askState.questions[askState.index]?.question || "";
        return what + keyHint();
      }
      if (stage === "error") return haltReason(halt);
      if (stage === "commit") return commits.say();
      return stage === "work" ? i18n("stage.say_work") : i18n("stage.say_edits");
    }

    /** @param {any} state see stageOf */
    function render(state) {
      stage = stageOf(state);
      if (stage === "ask" && !askState.request && !askState.questions[askState.index]) return; // between the last answer and its sending
      if (stage !== "edits") confirming = false;
      const key = stage ? bodyKey() : "";
      if (key !== shown) {
        const held = root.contains(document.activeElement);
        const wasStage = root.dataset.stage;
        shown = key;
        changedAt = Date.now();
        work = edits = null;
        body.replaceChildren(...(stage ? [drawBody()] : []));
        root.hidden = !stage;
        root.dataset.stage = stage || "";
        root.setAttribute("aria-label", i18n("stage.aria"));
        // The person's keys were here: they stay, or go to the message field.
        if (held && !root.contains(document.activeElement)) {
          const safe = stage === wasStage ? body.querySelector(".cm-message") || body.querySelector(stage === "edits" ? ".sg-acts button" : "button") : null;
          (stage ? safe || root : inputEl)?.focus({ preventScroll: true });
        }
        put(said, "textContent", sayStage());
      }
      if (stage === "work" && !ticker) {
        flowSince = Date.now();
        ticker = setInterval(() => work && put(work.clock, "textContent", clockText()), 1000);
        // Under Node a live interval keeps the process from ending.
        ticker?.unref?.();
      } else if (stage !== "work" && ticker) {
        clearInterval(ticker);
        ticker = 0;
        flowSince = 0;
      }
      if (stage && !watcher) {
        // Nothing tells of a move that changes no size: the menu slides away
        // beside a wide window, the page beside the chat closes.
        watcher = setInterval(() => look(true), 100);
        watcher?.unref?.();
      } else if (!stage && watcher) {
        clearInterval(watcher);
        watcher = 0;
      }
      if (!stage) return;
      drawLine(stage);
      if (work) updateWork();
      if (edits) {
        updateEdits();
        const files = pendingState.diff.map((d) => d.path).join("\n");
        if (files !== filesShown) changedAt = Date.now();
        filesShown = files;
      }
      const count = body.querySelector("#sg-count");
      if (count) {
        const parts = askState.questions.length > 1 ? [i18n("stage.x_of_y", { x: askState.index + 1, y: askState.questions.length })] : [];
        if (waiting > 1) parts.push(i18n("stage.more_wait", { n: waiting - 1 }));
        put(count, "textContent", parts.join(" · "));
      }
      look(false);
    }

    function draw() {
      render(stateNow());
    }

    /** What takes the focus of a question. For a permission, the refusal: a yes is not given by the way. */
    function first() {
      if (stage !== "ask" && stage !== "plan") return null;
      if (askState.begun) return body.querySelector(".sg-own input");
      return body.querySelector(".sg-options button") || body.querySelector(".sg-own input") || body.querySelector(".sg-acts button");
    }

    // What streams changes nothing here, and comes many times a second.
    const STREAMS = new Set(["delta", "deltaSync", "reasoningDelta", "execChunk", "stepUsage", "trajectoryEvent", "trajectory", "highlightResult"]);

    onRendererMessage((e) => {
      const msg = e.data;
      if (!msg || STREAMS.has(msg.type)) return;
      if (msg.type === "turnHalt") {
        halt = msg.halt || null;
        haltRead = false;
      } else if (msg.type === "asksWaiting") {
        waiting = Number(msg.count) || 0;
      } else if (msg.type === "clearMessages") {
        halt = null;
        listOpen = false;
      } else if (msg.type === "permissionRequest" || msg.type === "questionAsk") {
        mending = false;
      }
      draw();
    });

    const reviewing = () => stage === "edits" && !confirming && Date.now() - changedAt >= ASK_HOLD_MS;
    const own = () => body.querySelector(".sg-own input");
    stageView = { draw, first, own, place: root, reviewing };
    return { render, draw };
  }

  const stages = (() => {
    const wrap = document.getElementById("composer-wrap");
    const field = document.getElementById("composer");
    // A page that cannot be drawn into (the tests' stub) keeps the renderer's own.
    if (!wrap?.prepend || !field) return { render() {}, draw() {} };
    return createStages(wrap, field);
  })();

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchStages = { stageOf, render: stages.render };
