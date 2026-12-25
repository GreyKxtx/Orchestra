  // ---- the strip over the message field ---------------------------------------
  //
  // What the chat is doing and what it wants of the person, in one place: the
  // plan that waits for a word, the work and what runs now, a question, why the
  // work stopped, the edits to settle. The renderer keeps the state and its own
  // elements for the editor's panel; this page hides those (css/stages.css) and
  // draws the strip from the same state, after every message that changes it.

  /**
   * The stage the strip stands at. What needs the person goes before what goes
   * on by itself. "commit" has nothing to stand on yet and is never returned.
   * @param {any} state {ask?: {kind: string}, error?: any, running?: boolean, edits?: number}
   * @returns {"plan" | "work" | "ask" | "error" | "edits" | "commit" | null}
   */
  function stageOf(state) {
    const s = state && typeof state === "object" ? state : {};
    if (s.ask && typeof s.ask === "object") return s.ask.kind === "plan" ? "plan" : "ask";
    if (s.error) return "error";
    if (s.running === true) return "work";
    if (Number(s.edits) > 0) return "edits";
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
    [/connection (was )?(refused|reset|dropped)|connectex|dial tcp|no such host|https?:\/\/\S+: (unexpected )?EOF/i, "no_server"],
  ];

  /** @param {{raw: string, interrupted: boolean}} halt */
  function haltReason(halt) {
    if (halt.interrupted) return i18n("stage.halt.interrupted");
    const known = HALT_REASONS.find(([re]) => re.test(halt.raw));
    return i18n("stage.halt." + (known ? known[1] : "other"));
  }

  /** @param {any} wrap the message field's own box @param {any} field what the strip stands on */
  function createStages(wrap, field) {
    const el = UI.el;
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

    // ---- what a press can hit --------------------------------------------------
    //
    // The strip changes under the person's hand: the work ends and "Apply" comes
    // up, the menu closes and "Allow always" stands where "Deny" was. A press is
    // for what the person saw, so a button takes one only when it has stood at
    // its place, with its words, for ASK_HOLD_MS. A finger's press is judged when
    // it goes down, a key's when it presses.

    /** What each button said, where, and since when. @type {WeakMap<any, {says: string, at: string, since: number}>} */
    const stood = new WeakMap();
    /** @type {{button: any, says: string, heard: boolean} | null} */
    let down = null;
    /** When the body was last drawn anew or the list of files changed: the list's keys wait too. */
    let changedAt = 0;

    /** What runs now is said on a button that does the same whatever it says. */
    const sayOf = (b) => (b.hidden ? "hidden" : b.classList.contains("sg-now") ? "" : b.textContent + "|" + (b.getAttribute("aria-label") || ""));

    /** Where a button stands; the person's own scrolling moves nothing. */
    function placeOf(b) {
      const r = b.getBoundingClientRect();
      let scrolled = 0;
      for (let n = b.parentNode; n && n !== root; n = n.parentNode) scrolled += n.scrollTop || 0;
      return [r.left, b.classList.contains("sg-now") ? r.left : r.right, r.top + scrolled].map(Math.round).join(" ");
    }

    /** Note what the buttons say, and where they stand when `places`: that costs a layout. */
    function look(places) {
      for (const b of root.querySelectorAll("button")) {
        const was = stood.get(b);
        const says = sayOf(b);
        const at = places ? placeOf(b) : was?.at || "";
        const same = was && was.says === says && (!was.at || was.at === at);
        stood.set(b, { says, at, since: same ? was.since : Date.now() });
      }
    }

    /** Whether a press now is for this button as it is. */
    function stands(b) {
      look(true);
      return Date.now() - (stood.get(b)?.since ?? Infinity) >= ASK_HOLD_MS;
    }

    root.addEventListener("pointerdown", (e) => {
      const b = e.target.closest?.("button");
      down = b ? { button: b, says: sayOf(b), heard: stands(b) } : null;
    }, true);
    root.addEventListener("click", (e) => {
      const b = e.target.closest?.("button");
      const press = down;
      down = null;
      if (!b) return;
      const heard = e.detail && press ? press.heard && press.button === b && press.says === sayOf(b) : stands(b);
      if (heard) {
        // The second half of a double click is not a second answer.
        const was = stood.get(b);
        if (was) was.since = Date.now();
        return;
      }
      e.preventDefault();
      e.stopImmediatePropagation();
    }, true);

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
      };
    }

    /** @param {string} cls @param {string} text @param {() => void} run */
    function button(cls, text, run) {
      const b = el("button", "sg-btn " + cls, text);
      b.type = "button";
      b.addEventListener("click", run);
      return b;
    }

    /** @param {any} b @param {string} name @param {string} label */
    function iconButton(b, name, label) {
      if (b.dataset.icon !== name) {
        b.dataset.icon = name;
        b.innerHTML = orchIconMarkup(name, { size: "sm" });
      }
      put(b, "title", label);
      if (b.getAttribute("aria-label") !== label) b.setAttribute("aria-label", label);
    }

    /** Written only when it is news, so nothing is read out or selected anew. */
    function put(node, prop, value) {
      if (node[prop] !== value) node[prop] = value;
    }

    /** @param {...any} buttons */
    function acts(...buttons) {
      const row = el("div", "sg-acts");
      row.append(...buttons.filter(Boolean));
      return row;
    }

    /** A field for the person's own words. @param {string} hint @param {(words: string) => void} send */
    function ownWords(hint, send) {
      const form = el("form", "sg-own");
      const input = el("input", "sg-input");
      input.type = "text";
      input.placeholder = hint;
      input.setAttribute("aria-label", hint);
      const go = el("button", "sg-btn", i18n("stage.answer"));
      go.type = "submit";
      form.append(input, go);
      form.addEventListener("submit", (e) => {
        e.preventDefault();
        send(String(input.value || "").trim());
      });
      return form;
    }

    // ---- a question -------------------------------------------------------------

    /** Who asks when it is not the chat's own agent. @param {any} request */
    function askerOf(request) {
      if (!request.agent && !request.task_id) return "";
      const label = subagentByTask.get(request.task_id)?.label || "";
      const role = subagentRoleName(request.agent || "agent");
      return i18n("stage.helper_asks", { name: label ? role + " · " + clipText(label, 80) : role });
    }

    function permissionTitle(request) {
      if (isLspAsk(request)) return i18n("perm.install_lsp");
      if (/^(bash|exec|exec\.run)$/.test(request.tool || "")) return i18n("stage.allow_command");
      return i18n("perm.allow_tool", { tool: request.tool ? toolDisplayName(request.tool) : i18n("perm.tool") });
    }

    function questionHead(title) {
      const head = el("div", "sg-head");
      head.append(el("p", "sg-q", title));
      const count = el("span", "sg-count");
      count.id = "sg-count";
      const key = el("kbd", "sg-key", "Alt+Q");
      key.title = i18n("stage.key_title");
      head.append(count, key);
      return head;
    }

    function drawPermission() {
      const request = askState.request;
      const box = document.createDocumentFragment();
      box.append(questionHead(permissionTitle(request)));
      const asker = askerOf(request);
      if (asker) box.append(el("p", "sg-who", asker));
      if (request.description) {
        // Whole, and as text: it is what the yes is given to.
        const pre = el("pre", "sg-cmd");
        pre.tabIndex = 0;
        pre.setAttribute("aria-label", i18n("stage.what_runs"));
        pre.append(el("code", "", request.description));
        box.append(pre);
      }
      const extra = isLspAsk(request) ? i18n("perm.install_extra") : request.kind === "taint" ? i18n("perm.taint_extra") : "";
      for (const text of [request.reason, extra]) if (text) box.append(el("p", "sg-note", text));
      box.append(
        acts(...permissionChoices(request).map((c) => button(c.main ? "sg-main" : c.always ? "sg-quiet" : "", c.label, () => answerPermission(c))))
      );
      return box;
    }

    function drawQuestion() {
      const q = askState.questions[askState.index];
      const box = document.createDocumentFragment();
      const asker = askerOf(askState.asker || {});
      // The core writes the helper's department before the question, for clients
      // that show the question alone.
      box.append(questionHead(asker ? String(q.question || "").replace(/^\[[^\]]+\] /, "") : q.question || ""));
      if (asker) box.append(el("p", "sg-who", asker));
      const options = q.options || [];
      if (options.length) {
        const list = el("div", "sg-options");
        options.forEach((opt, i) => {
          const b = button("sg-option", "", () => answerQuestion(opt));
          if (i < 9) b.append(el("span", "sg-digit", String(i + 1)));
          b.append(el("span", "", opt));
          list.append(b);
        });
        box.append(list);
      }
      // Nothing written answers nothing where there is something to pick.
      box.append(ownWords(i18n(options.length ? "stage.own_answer" : "stage.your_answer"), (words) => (words || !options.length) && answerQuestion(words)));
      return box;
    }

    /** The plan's text, when the agent wrote one where this chat can see it. */
    function planText() {
      const blocks = Array.from(toolBlocks.values()).filter((b) => /(^|[\\/])\.orchestra[\\/]plans[\\/][^\\/]+\.md$/.test(b.dataset?.filePath || ""));
      return blocks.length ? String(blockDiff(blocks[blocks.length - 1])?.after || "") : "";
    }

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
      if (mending) {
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

    /** @param {any[]} list @param {string} label */
    function checklist(list, label) {
      const ol = el("ol", "sg-list");
      ol.setAttribute("aria-label", label);
      ol.tabIndex = 0;
      fillChecklist(ol, list);
      return ol;
    }

    /** @param {any} ol @param {{id: string, content?: string, status: string}[]} list */
    function fillChecklist(ol, list) {
      UI.list(
        ol,
        list.map((t, i) => ({ ...t, key: (t.id || "") + "#" + i })),
        (t) => t.key,
        () => {
          const li = el("li", "sg-step");
          li.append(el("span", "sg-icon"), el("span", "sg-text"), el("span", "sg-said"));
          return li;
        },
        (li, t) => {
          if (li.dataset.status !== t.status) {
            li.dataset.status = t.status;
            li.children[0].innerHTML = orchIconMarkup(todoGlyph(t.status), { size: "sm" });
          }
          put(li.children[1], "textContent", t.content || t.id);
          put(li.children[2], "textContent", i18n("stage.step." + (t.status === "done" ? "done" : t.status === "in_progress" ? "now" : "next")));
        }
      );
    }

    /** A workflow's stages as steps. */
    const flowSteps = () =>
      Array.from(workflowStages.values()).map((s) => ({ id: s.id, content: s.name, status: s.state === "running" || s.state === "redo" ? "in_progress" : s.state === "done" ? "done" : "pending" }));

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
      return sec < 60 ? i18n("stage.seconds", { n: sec }) : i18n("stage.minutes", { m: Math.floor(sec / 60), s: String(sec % 60).padStart(2, "0") });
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
      // One turn at a time in a project: another chat's has to end first.
      const elsewhere = runningTurns.some((t) => !t.here && t.projectId === currentProjectId);
      const goes = halt.canResume && !elsewhere;
      const foot = el("div", "sg-row");
      const what = !halt.canResume ? "stage.write_to_go_on" : elsewhere ? "stage.wait_other" : halt.refused ? "stage.try_again" : "stage.goes_on_from";
      foot.append(
        el("span", "sg-dim", i18n(what)),
        acts(
          editCount()
            ? button("", i18n("stage.to_edits"), () => {
                haltRead = true;
                draw();
              })
            : null,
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

    // ---- the edits -------------------------------------------------------------------

    const isRefused = (path) => (pendingState.refused || []).some((p) => samePath(p, path));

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

    function statsInto(node, stats) {
      const html = diffStatsHtml(stats);
      if (node.dataset.html !== html) {
        node.dataset.html = html;
        node.innerHTML = html;
      }
    }

    function updateEdits() {
      const files = pendingState.diff.map((d) => ({ d, path: String(d.path || ""), stats: countDiffStats(d.before, d.after) }));
      const n = files.length || pendingState.ops.length;
      put(edits.label, "textContent", !n ? i18n("pending.unlisted") : i18nCount("stage.changed", n));
      statsInto(edits.stats, files.reduce((sum, f) => ({ add: sum.add + (f.stats.add || 0), del: sum.del + (f.stats.del || 0) }), { add: 0, del: 0 }));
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
      if (!open) return;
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

    /** @param {string} path */
    function fileRow(path) {
      const li = el("li", "sg-file");
      const name = el("button", "sg-name");
      name.type = "button";
      name.title = path + " — " + i18n("diff.open_file");
      const cut = path.lastIndexOf("/") + 1;
      name.append(el("span", "", path.slice(cut) || path), el("span", "sg-dim", path.slice(0, Math.max(0, cut - 1))));
      name.addEventListener("click", (e) => {
        const d = pendingState.diff.find((x) => x.path === path);
        if (d) openDiffMessage(path, d.before || "", d.after || "", e.shiftKey);
      });
      const keep = button("sg-small", i18n("diff.keep"), () => applyPendingChanges([path]));
      keep.title = i18n("diff.keep_title");
      const drop = button("sg-small sg-quiet", i18n("diff.drop"), () => discardPendingChanges([path]));
      drop.title = i18n("diff.drop_title");
      for (const [b, word] of [[keep, "diff.keep"], [drop, "diff.drop"]]) b.setAttribute("aria-label", i18n(word) + " " + path);
      li.append(name, el("span", "sg-stats"), acts(drop, keep));
      return li;
    }

    // ---- the line of stages -------------------------------------------------------------

    /** @param {string} stage */
    function drawLine(stage) {
      const planned = stage === "plan" || todos.length > 0;
      const changed = editCount() > 0;
      const all = [...(planned ? ["plan"] : []), "work", ...(planned || changed ? ["edits"] : [])];
      const at = stage === "plan" || stage === "edits" ? stage : "work";
      const tone = { ask: "ask", plan: "ask", error: "err", work: "run", edits: "ask" }[stage];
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

    /** What the body holds: drawn anew only when this changes. */
    function bodyKey() {
      const lang = currentUiLang();
      if (stage === "ask" || stage === "plan") return [lang, stage, askState.askId, askState.since, askState.index, mending].join("|");
      if (stage === "error") return [lang, stage, halt.turnId, halt.raw, halt.refused, halt.canResume, editCount() > 0, runningTurns.length].join("|");
      return [lang, stage, stage === "edits" && confirming].join("|");
    }

    /** Whether the plan's question has the two answers its buttons stand for. */
    const isPlan = () => stage === "plan" && (askState.questions[askState.index]?.options || []).length === 2;

    function drawBody() {
      if (stage === "ask" && askState.kind === "permission") return drawPermission();
      if (stage === "ask" || stage === "plan") return isPlan() ? drawPlan() : drawQuestion();
      if (stage === "error") return drawHalt();
      return stage === "work" ? drawWork() : drawEdits();
    }

    /** What a screen reader is told of a new stage. Not of what goes on inside it. */
    function sayStage() {
      if (!stage) return "";
      if (stage === "plan") return i18n("stage.plan_ready") + " " + i18n("stage.key_hint");
      if (stage === "ask") {
        const what = askState.kind === "permission" ? permissionTitle(askState.request) : askState.questions[askState.index]?.question || "";
        return what + " " + i18n("stage.key_hint");
      }
      if (stage === "error") return haltReason(halt);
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
          const safe = stage === wasStage ? body.querySelector(stage === "edits" ? ".sg-acts button" : "button") : null;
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
