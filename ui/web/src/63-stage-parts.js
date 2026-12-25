  // ---- what the stage strip is made of -----------------------------------------
  //
  // The drawings of the strip over the message field (63-stages.js) and the hold
  // its buttons keep. They remember nothing of the stage: what is asked, run and
  // changed is the renderer's own state, and which stage is on is the strip's.

  const stageParts = (() => {
    const el = UI.el;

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
      // Drawn again, or back from another chat, the question has them still.
      input.value = askState.words;
      input.addEventListener("input", () => askState && (askState.words = input.value));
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
      const key = el("kbd", "sg-key", shortcuts.say("question"));
      key.hidden = !key.textContent;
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
      const push = pushTarget(request);
      if (push) box.append(el("p", "sg-note", push));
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

    // ---- the edits -------------------------------------------------------------------

    const isRefused = (path) => (pendingState.refused || []).some((p) => samePath(p, path));

    function statsInto(node, stats) {
      const html = stats ? diffStatsHtml(stats) : "";
      if (node.dataset.html !== html) {
        node.dataset.html = html;
        node.innerHTML = html;
      }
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

    return { button, iconButton, put, acts, ownWords, askerOf, permissionTitle, questionHead, drawPermission, drawQuestion, planText, checklist, fillChecklist, flowSteps, isRefused, statsInto, fileRow };
  })();

  // ---- what a press can hit ------------------------------------------------------
  //
  // The strip changes under the person's hand: the work ends and "Apply" comes
  // up, the menu closes and "Allow always" stands where "Deny" was. A press is
  // for what the person saw, so a button takes one only when it has stood at
  // its place, with its words, for ASK_HOLD_MS. A finger's press is judged when
  // it goes down, a key's when it presses. Until then the button is a little
  // dimmed (sg-held), and not disabled, which would drop the focus.

  /** @param {any} root the strip @returns {(places: boolean) => void} to be called when its buttons may have changed */
  function holdPresses(root) {
    /** What each button said, where, and since when. @type {WeakMap<any, {says: string, at: string, since: number}>} */
    const stood = new WeakMap();
    /** @type {{button: any, says: string, heard: boolean} | null} */
    let down = null;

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
        const since = same ? was.since : Date.now();
        stood.set(b, { says, at, since });
        b.classList.toggle("sg-held", Date.now() - since < ASK_HOLD_MS);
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
    return look;
  }
