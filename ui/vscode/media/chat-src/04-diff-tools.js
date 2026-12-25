  function isMutatingToolBlock(block) {
    return block?.classList?.contains("kind-write") === true;
  }

  /**
   * How a finished call ended: "ok", "failed", "skipped" (refused, or never
   * run) or "stopped" (the turn was, under it). The core says so in the
   * result's text rather than out of band, so this is the only signal a
   * renderer has.
   */
  function toolCallOutcome(result, name) {
    const s = String(result || "").trimStart();
    // Before the exit code: what a stopped command had printed may hold one.
    if (stoppedCall(s) !== null) return "stopped";
    // A command that ran answers normally whatever it exited with. The key is
    // looked for unescaped: what the command printed cannot hold it so.
    if (/^(bash|exec|exec\.run)$/i.test(name || "")) {
      const code = /(?<!\\)"exit_code"\s*:\s*(-?\d+)/.exec(s);
      if (code && Number(code[1]) !== 0) return "failed";
    }
    if (s.startsWith("skipped: ")) return "skipped";
    if (/^error[:\s]/i.test(s) || /^\{"(error"|ok":false)/i.test(s)) return "failed";
    return "ok";
  }

  /**
   * What a stopped call had printed by then, or null when the call was not
   * stopped. "interrupted" is the core's word (wire.ResultInterrupted), under
   * a command's output in brackets.
   *
   * An older core said "error: context canceled" of every stopped call, and a
   * chat keeps that. The core now says it only of a call that was cancelled
   * within itself with nobody stopping it, which is a failure: here it reads
   * as stopped too. That is rare, and the old chats are many.
   */
  function stoppedCall(result) {
    const s = String(result || "").trim();
    if (s === "interrupted" || /^error: ([^\n]*: )?context canceled$/.test(s)) return "";
    const mark = "\n[interrupted]";
    return s.endsWith(mark) ? s.slice(0, -mark.length) : null;
  }

  /**
   * Whether two paths name one file. The core speaks in paths from the
   * project's root and a model may give the full one, so a full path matches
   * the relative one it ends with. Nothing less will do: by name alone, or by
   * the end of a relative path, src/b/x.txt was shown the diff of src/a/x.txt.
   */
  function samePath(a, b) {
    const clean = (p) => String(p || "").replace(/\\/g, "/").replace(/^(\.\/)+/, "");
    const isFull = (p) => /^([a-z]:)?\//i.test(p);
    const x = clean(a);
    const y = clean(b);
    if (!x || !y) return false;
    if (x === y) return true;
    if (isFull(x) === isFull(y)) return false;
    return isFull(x) ? x.endsWith("/" + y) : y.endsWith("/" + x);
  }

  /** The file's change as the core computed it. @param {string} filePath */
  function coreDiffForPath(filePath) {
    if (!filePath) return null;
    // Changes already written to disk come second. The core computes the same
    // before/after it computes for a dry run, so a turn that applies as it goes
    // shows the same diff as one that waits for approval. Without this the
    // block falls back to what it can rebuild from the call's arguments — for
    // `write` that is before="" and a rewritten file renders as entirely new
    // lines.
    for (const known of [pendingState.diff, appliedDiffs]) {
      const hit = known.find((d) => samePath(d.path, filePath));
      if (hit) return hit;
    }
    return null;
  }

  /**
   * What an edit's card shows: the file's change, or while the core has not
   * told it, what this call asked for. Not what another call asked for: two
   * edits of one file both showed the first.
   */
  function blockDiff(block) {
    const path = block.dataset.filePath || "";
    const known = coreDiffForPath(path);
    if (known) return known;
    if (block.dataset.diffBefore === undefined && block.dataset.diffAfter === undefined) return null;
    return { path, before: block.dataset.diffBefore || "", after: block.dataset.diffAfter || "" };
  }

  function extractDiffFromTool(name, argsRaw, result) {
    const path = toolPathFromArgs(name, argsRaw, result || "");
    if (!path) {
      return null;
    }
    const args = parseToolArgs(argsRaw);
    const n = (name || "").toLowerCase();
    if (n === "write" || n === "fs.write" || n === "file.write_atomic") {
      const content = typeof args.content === "string" ? args.content : "";
      return { path, before: "", after: content };
    }
    if (n === "edit" || n === "fs.edit") {
      const search = typeof args.search === "string" ? args.search : "";
      const replace = typeof args.replace === "string" ? args.replace : "";
      if (search || replace) {
        return { path, before: search, after: replace };
      }
    }
    return null;
  }

  function rememberBlockDiff(block, before, after) {
    if (!block) return;
    block.dataset.diffBefore = before || "";
    block.dataset.diffAfter = after || "";
  }

  function syncToolDiffStats() {
    for (const block of toolBlocks.values()) {
      if (!isMutatingToolBlock(block)) continue;
      const diff = blockDiff(block);
      if (!diff) continue;
      const stats = countDiffStats(diff.before, diff.after);
      const el = block.querySelector(".tool-stats");
      if (el) el.innerHTML = statsHtml(stats);
    }
  }

  /** Upgrade write/edit tool blocks to Cursor-style inline diff when pending data arrives. */
  async function syncToolDiffPreviews() {
    syncToolDiffStats();
    const jobs = [];
    for (const block of toolBlocks.values()) {
      if (!isMutatingToolBlock(block)) continue;
      const fp = block.dataset.filePath || "";
      if (!fp) continue;
      const diff = blockDiff(block);
      if (!diff || (!diff.before && !diff.after)) continue;
      block.querySelector(".file-change-card")?.remove();
      jobs.push(attachInlineToolDiff(block, fp, diff.before || "", diff.after || ""));
    }
    if (jobs.length) {
      await Promise.all(jobs);
    }
  }

  /**
   * The head of an edit's card: built for a file once, then only its numbers
   * change, so the name is the same button however often the card is drawn.
   * @param {string} counts markup for what stands after the name
   */
  function drawDiffHead(block, head, filePath, counts) {
    if (head.dataset.path !== filePath) {
      head.dataset.path = filePath;
      delete head.dataset.counts;
      head.innerHTML = diffExtBadgeHtml(filePath) + diffNameHtml(filePath) + `<span class="diff-head-counts"></span>`;
      head.querySelector(".diff-preview-name")?.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const d = blockDiff(block);
        openDiffMessage(filePath, d?.before || "", d?.after || "", /** @type {MouseEvent} */ (e).shiftKey);
      });
    }
    const slot = head.querySelector(".diff-head-counts");
    if (slot && head.dataset.counts !== counts) {
      head.dataset.counts = counts;
      slot.innerHTML = counts;
    }
  }

  function attachToolDiffShell(block, filePath) {
    if (!block || !filePath) return;
    if (block.querySelector(".tool-diff-body.diff-preview-card")) return;
    block.querySelector(".file-change-card")?.remove();
    block.querySelector(".tool-head")?.remove();
    const body = block.querySelector(".tool-body");
    const diffWrap = document.createElement("div");
    diffWrap.className = "tool-body tool-diff-body diff-preview-card";
    const head = document.createElement("div");
    head.className = "diff-preview-head";
    drawDiffHead(block, head, filePath, `<span class="tool-diff-pending">…</span>`);
    const lines = document.createElement("div");
    lines.className = "diff-preview-body tool-diff-pending-body";
    lines.textContent = i18n("diff.loading");
    diffWrap.appendChild(head);
    diffWrap.appendChild(lines);
    if (body) {
      body.replaceWith(diffWrap);
    } else {
      block.appendChild(diffWrap);
    }
    block.classList.add("write-card-only");
  }

  /** Nothing waits for review in the chat on screen. */
  function clearPending() {
    pendingState = NO_PENDING;
    pendingExpanded = false;
    diffReviewCursor = 0;
    renderPendingBar();
  }

  /** Whose edits a click on the bar settles, for the host. */
  function pendingOwner() {
    const owner = {};
    if (pendingState.sessionId) owner.sessionId = pendingState.sessionId;
    if (pendingState.projectId) owner.projectId = pendingState.projectId;
    return owner;
  }

  function renderPendingBar() {
    const n = pendingState.diff.length || pendingState.ops.length;
    if (!pendingBar) return;
    if (!n && !pendingState.unlisted) {
      pendingBar.classList.add("hidden");
      return;
    }
    pendingBar.classList.remove("hidden");
    const fileCount = pendingState.diff.length;
    let add = 0;
    let del = 0;
    for (const d of pendingState.diff) {
      const s = countDiffStats(d.before, d.after);
      add += s.add || 0;
      del += s.del || 0;
    }
    if (pendingLabel) {
      pendingLabel.innerHTML =
        escapeAttr(!n ? i18n("pending.unlisted") : fileCount ? i18n("pending.files_changed", { n: fileCount }) : i18n("pending.changes", { n })) +
        diffStatsHtml({ add, del });
    }
    ensurePendingToggle();
    // Nothing to unfold when the files are not known.
    document.getElementById("pending-toggle-btn")?.classList.toggle("hidden", !n);
    pendingBar.classList.toggle("collapsed", !pendingExpanded);
    if (pendingExpanded) {
      renderPendingReviewList();
    }
  }

  /** The bar's show/hide button beside Apply and Discard. */
  function ensurePendingToggle() {
    if (!pendingLabel) return;
    const btn = document.getElementById("pending-toggle-btn");
    if (!btn) return;
    if (!btn.dataset.bound) {
      btn.dataset.bound = "1";
      btn.addEventListener("click", () => {
        pendingExpanded = !pendingExpanded;
        renderPendingBar();
      });
      pendingLabel.addEventListener("click", () => btn.click());
    }
    // The set's icons, not ▾ ✓ ✗: font glyphs come out at a different size
    // and weight in every font and sat crooked in their boxes.
    btn.innerHTML = pendingExpanded
      ? orchIconMarkup("chevron-up", { size: "sm" })
      : orchIconMarkup("chevron-down", { size: "sm" });
    const applyBtn = document.getElementById("pending-apply-btn");
    if (applyBtn && !applyBtn.querySelector("svg")) applyBtn.innerHTML = orchIconMarkup("check", { size: "sm" });
    const rejectBtn = document.getElementById("pending-reject-btn");
    if (rejectBtn && !rejectBtn.querySelector("svg")) rejectBtn.innerHTML = orchIconMarkup("close", { size: "sm" });
    btn.title = i18n(pendingExpanded ? "pending.collapse" : "pending.expand");
    btn.setAttribute("aria-label", btn.title);
    btn.setAttribute("aria-expanded", String(pendingExpanded));
  }

  // Above Ask the edits are not the person's to accept one by one. A turn keeps
  // the level it was sent with, so raising it in the middle of one changed
  // nothing: the bar kept asking to accept every edit. Raised, the bar settles
  // what the running turn did — and only that: an edit left waiting from
  // before is the person's to decide, as it is when the turn itself writes to
  // disk.
  function maybeAutoApplyPending() {
    if (accessLevel() === "ask" || !(pendingState.ops.length || pendingState.diff.length)) return;
    // null: a core before protocol 27, which does not say whose edits these are.
    const own = pendingState.turnPaths;
    if (own && !own.length) return;
    // auto: no "changes applied" line per edit: here that is every edit.
    host.postMessage({ type: "applyPending", auto: true, ...pendingOwner(), ...(own ? { paths: own } : {}) });
  }

  /**
   * Where a push of the agent goes. A call that names neither has them from the
   * tool: origin, and the branch the project is on.
   * @param {{tool?: string, description?: string}} request
   */
  function pushTarget(request) {
    if (!/^git[._]push$/.test(request.tool || "")) return "";
    const text = String(request.description || "");
    let input;
    try {
      input = JSON.parse(text.slice(text.indexOf("{"), text.lastIndexOf("}") + 1) || "{}");
    } catch {
      return ""; // the call as it stands is all there is to show
    }
    const branch = String(input.branch || "") || i18n("commit.current_branch");
    return i18n(input.force === true ? "commit.goes_to_force" : "commit.goes_to", { remote: String(input.remote || "") || "origin", branch });
  }

  /**
   * Whether a question is answered for the person. A core that knows the levels
   * asks only what the turn's level leaves to the person, so there it never is.
   * An older one asks about every command: under full access that consent is
   * given already, for these kinds and no other. "taint" must never join them:
   * the turn has read text someone else wrote, and the core asks because the
   * command may be that text's idea and not the person's. Nor may "risk".
   * @param {any} request @param {string=} level the asking chat's, when it is not the one on screen
   * @param {boolean=} levels whether the asking core knows the levels
   */
  function autoApprovesPermission(request, level = accessLevel(), levels = coreLevels) {
    const kind = request && request.kind;
    return !levels && level === "full" && (!kind || kind === "exec");
  }

  function diffExtBadgeHtml(filePath) {
    const ext = fileExtLabel(filePath || "");
    const lang = langFromPath(filePath || "");
    return `<span class="diff-ext-badge lang-${escapeAttr(lang)}">${escapeAttr(ext)}</span>`;
  }

  /** The file's name, then its folder in grey: a card names the file at a
   *  glance and still tells two index.html apart. */
  function diffNameHtml(filePath) {
    const p = String(filePath || "").replace(/\\/g, "/");
    const name = basename(p) || "file";
    const dir = p.length > name.length ? p.slice(0, p.length - name.length).replace(/\/+$/, "") : "";
    return (
      `<button type="button" class="diff-preview-name" title="${escapeAttr((p ? p + " — " : "") + i18n("diff.open_file"))}">${escapeAttr(name)}</button>` +
      (dir ? `<span class="diff-preview-dir">${escapeAttr(dir)}</span>` : "")
    );
  }

  // A card in the chat shows the first few changed lines and folds the rest:
  // a new 200-line file was a wall of green between two sentences.
  const DIFF_FOLD_ROWS = 6;

  const diffFolds = new WeakMap();

  function applyDiffFold(block, card, lines, stats) {
    let btn = card.querySelector(".diff-fold-btn");
    const rows = lines.querySelectorAll(".diff-u-row").length;
    const total = Math.max(rows, (stats?.add || 0) + (stats?.del || 0));
    // Folding away one or two lines costs a click and saves nothing.
    const foldable = rows > DIFF_FOLD_ROWS + 2;
    const open = block.dataset.diffOpen === "1";
    card.classList.toggle("folded", foldable && !open);
    if (!foldable) {
      btn?.remove();
      return;
    }
    // The same button however often the card is drawn: it may be pressed
    // while the edit is still coming in.
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.className = "diff-fold-btn";
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const stood = card.getBoundingClientRect().top;
        block.dataset.diffOpen = block.dataset.diffOpen === "1" ? "0" : "1";
        const now = diffFolds.get(btn);
        applyDiffFold(block, card, now.lines, now.stats);
        feedStay(card, stood);
      });
    }
    // What the card holds now, not what it held when the button was made.
    diffFolds.set(btn, { lines, stats });
    btn.textContent = open ? i18n("diff.fold") : i18n("diff.unfold", { n: total - DIFF_FOLD_ROWS });
    btn.setAttribute("aria-expanded", String(open));
    if (btn.parentNode !== card) card.appendChild(btn);
    if (!lines.dataset.foldBound) {
      lines.dataset.foldBound = "1";
      lines.addEventListener("click", () => {
        if (card.classList.contains("folded")) card.querySelector(".diff-fold-btn")?.click();
      });
    }
  }

  function diffStatsHtml(stats) {
    if (!stats || (!stats.add && !stats.del)) return "";
    return (
      `<span class="fcc-stats">` +
      (stats.add ? `<span class="fcc-add">+${stats.add}</span>` : "") +
      (stats.del ? `<span class="fcc-del">−${stats.del}</span>` : "") +
      `</span>`
    );
  }

  async function renderPendingReviewList() {
    if (stageView) return stageView.draw();
    if (!pendingReviewListEl) return;
    bindPendingReviewListEvents();
    pendingReviewListEl.innerHTML = "";
    if (!pendingState.diff.length) {
      return;
    }
    // Two overlapping draws (pending data twice in quick succession) each
    // appended the whole list; a draw that a newer one replaced stops.
    const draw = {};
    pendingReviewListEl._draw = draw;
    for (let idx = 0; idx < pendingState.diff.length; idx++) {
      if (pendingReviewListEl._draw !== draw) return;
      const d = pendingState.diff[idx];
      const stats = countDiffStats(d.before, d.after);
      const item = document.createElement("div");
      item.className = "pending-review-item diff-preview-card";
      item.setAttribute("data-idx", String(idx));
      if (idx === diffReviewCursor) item.classList.add("selected");

      const head = document.createElement("div");
      head.className = "diff-preview-head";
      head.innerHTML =
        diffExtBadgeHtml(d.path || "") +
        diffNameHtml(d.path || "") +
        diffStatsHtml(stats) +
        // Per-file decisions, the same two the a/x keys make. Without them the
        // only discoverable choice is all-or-nothing on the bar below.
        `<span class="pending-item-acts">` +
        `<button type="button" class="pending-item-act pending-item-keep" data-act="keep" title="${escapeAttr(i18n("diff.keep_title"))}">${escapeAttr(i18n("diff.keep"))}</button>` +
        `<button type="button" class="pending-item-act pending-item-drop" data-act="drop" title="${escapeAttr(i18n("diff.drop_title"))}">${escapeAttr(i18n("diff.drop"))}</button>` +
        `</span>`;

      const body = document.createElement("div");
      body.className = "diff-preview-body";

      item.appendChild(head);
      item.appendChild(body);
      pendingReviewListEl.appendChild(item);
      await renderUnifiedDiffLines(body, d.before || "", d.after || "", d.path || "", 14);
      if (idx === diffReviewCursor) {
        item.scrollIntoView({ block: "nearest", behavior: "smooth" });
      }
    }
  }

  // Both take an optional file list. Without one the host applies or rejects
  // the whole turn (the bar's two buttons); with one it settles just those
  // files and the core hands back what is still pending, so a reviewer can
  // keep the good edits of a turn and throw away the bad one.
  function applyPendingChanges(paths) {
    host.postMessage({ type: "applyPending", ...pendingOwner(), ...(paths && paths.length ? { paths } : {}) });
  }

  function discardPendingChanges(paths) {
    host.postMessage({ type: "discardPending", ...pendingOwner(), ...(paths && paths.length ? { paths } : {}) });
  }

  /** Apply or reject the file the review cursor is on. */
  function settleSelectedPendingFile(apply) {
    const d = pendingState.diff[diffReviewCursor];
    const path = d && d.path ? String(d.path) : "";
    if (!path) return;
    // The cursor stays put: the list shrinks under it, so the next file slides
    // into the selected slot and a reviewer can hold the key down.
    if (apply) applyPendingChanges([path]);
    else discardPendingChanges([path]);
  }

  /**
   * Both sides of a diff as lines. An empty side has none — a new file is all
   * "+", without a "−" for a blank line that never was — and the line break
   * that ends a file starts no line after it. It is kept as one only where the
   * sides differ in it, so that a break that came or went still shows.
   */
  function diffSides(before, after) {
    const ended = [before, after].every((t) => !t || t.endsWith("\n"));
    return [before, after].map((t) => (t ? (ended ? t.slice(0, -1) : t).split("\n") : []));
  }

  function countDiffStats(before, after) {
    const [bLines, aLines] = diffSides(before, after);
    const freq = new Map();
    for (const line of bLines) {
      freq.set(line, (freq.get(line) || 0) + 1);
    }
    let add = 0;
    for (const line of aLines) {
      const c = freq.get(line) || 0;
      if (c > 0) {
        freq.set(line, c - 1);
      } else {
        add++;
      }
    }
    let del = 0;
    for (const c of freq.values()) {
      del += c;
    }
    return { add, del };
  }

  function toolBlockKey(msg) {
    const id = msg.toolCallId || `${msg.toolName}-${msg.step ?? toolBlocks.size}`;
    if (msg.scope === "child" && msg.taskId) {
      return `${msg.taskId}:${id}`;
    }
    return id;
  }

  function requestHighlight(lines, lang) {
    const requestId = `hl-${++highlightSeq}`;
    return new Promise((resolve) => {
      highlightWaiters.set(requestId, resolve);
      host.postMessage({
        type: "highlightCode",
        requestId,
        language: lang || "plaintext",
        lines: Array.isArray(lines) ? lines : [],
      });
      setTimeout(() => {
        if (highlightWaiters.has(requestId)) {
          highlightWaiters.delete(requestId);
          resolve(lines.map((l) => escapeHtml(String(l || ""))));
        }
      }, 8000);
    });
  }

  /** How many pairs of lines one difference may compare: its time and its memory. */
  const DIFF_CELLS = 4e6;

  /**
   * Line alignment of the two sides of a difference. What the sides begin and
   * end with alike is set aside; the rest is compared line by line while that
   * is affordable. Over the bound it is cut at the lines that stand once on
   * both sides, and what is left between two such lines is shown as replaced.
   */
  function alignDiffLines(before, after) {
    const [olds, news] = diffSides(before, after);
    // Numbers in place of the lines: they are compared millions of times.
    const numbers = new Map();
    const [a, b] = [olds, news].map((lines) => lines.map((line) => numbers.get(line) ?? (numbers.set(line, numbers.size), numbers.size - 1)));
    const rows = [];
    const same = (i, j) => rows.push({ type: "same", left: olds[i], right: news[j], leftNum: i + 1, rightNum: j + 1 });
    const del = (i) => rows.push({ type: "del", left: olds[i], leftNum: i + 1 });
    const add = (j) => rows.push({ type: "add", right: news[j], rightNum: j + 1 });
    let cells = DIFF_CELLS;

    function compare(i, n, j, m) {
      const width = m - j + 1;
      const best = new Uint32Array((n - i + 1) * width);
      for (let x = n - i - 1; x >= 0; x--) {
        for (let y = m - j - 1; y >= 0; y--) {
          const at = x * width + y;
          const down = best[at + width];
          const right = best[at + 1];
          best[at] = a[i + x] === b[j + y] ? best[at + width + 1] + 1 : down > right ? down : right;
        }
      }
      let at = 0;
      while (i < n || j < m) {
        if (i < n && j < m && a[i] === b[j]) {
          same(i++, j++);
          at += width + 1;
        } else if (i < n && (j >= m || best[at + width] >= best[at + 1])) {
          // On a tie the old line goes first: a replaced line reads − then +.
          del(i++);
          at += width;
        } else {
          add(j++);
          at++;
        }
      }
    }

    function range(i, n, j, m, depth) {
      while (i < n && j < m && a[i] === b[j]) same(i++, j++);
      let tail = 0;
      while (i < n - tail && j < m - tail && a[n - tail - 1] === b[m - tail - 1]) tail++;
      const [end, stop] = [n - tail, m - tail];
      const size = (end - i) * (stop - j);
      if (size <= cells) {
        cells -= size;
        compare(i, end, j, stop);
      } else {
        for (const [x, y] of depth < 8 ? sharedLines(a, i, end, b, j, stop) : []) {
          range(i, x, j, y, depth + 1);
          same(x, y);
          [i, j] = [x + 1, y + 1];
        }
        while (i < end) del(i++);
        while (j < stop) add(j++);
      }
      for (let k = 0; k < tail; k++) same(end + k, stop + k);
    }

    range(0, a.length, 0, b.length, 0);
    return rows;
  }

  /**
   * The lines that stand exactly once in both ranges, as many of them as keep
   * their order. @returns {[number, number][]} their places
   */
  function sharedLines(a, i, n, b, j, m) {
    const seen = new Map();
    for (let x = i; x < n; x++) seen.set(a[x], { x, y: -1, once: !seen.has(a[x]) });
    for (let y = j; y < m; y++) {
      const s = seen.get(b[y]);
      if (!s) continue;
      if (s.y >= 0) s.once = false;
      s.y = y;
    }
    // The longest run of them that goes down on both sides.
    const tops = [];
    for (const s of seen.values()) {
      if (!s.once || s.y < 0) continue;
      let low = 0;
      let high = tops.length;
      while (low < high) {
        const mid = (low + high) >> 1;
        if (tops[mid].y < s.y) low = mid + 1;
        else high = mid;
      }
      s.before = tops[low - 1];
      tops[low] = s;
    }
    const out = [];
    for (let s = tops[tops.length - 1]; s; s = s.before) out.push([s.x, s.y]);
    return /** @type {[number, number][]} */ (out.reverse());
  }

  /** Longer lines are not compared by words. */
  const WORD_LINE = 400;

  /**
   * What differs inside a line that was replaced: the places in the old line
   * and in the new one. Null when the lines are too long to compare, or have
   * too little in common for the marks to say anything.
   * @returns {{left: [number, number][], right: [number, number][]} | null}
   */
  function diffWords(left, right) {
    if (left.length > WORD_LINE || right.length > WORD_LINE) return null;
    const cut = (s) => s.match(/[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu) || [];
    const [a, b] = [cut(left), cut(right)];
    const width = b.length + 1;
    const best = new Uint16Array((a.length + 1) * width);
    for (let i = a.length - 1; i >= 0; i--) {
      for (let j = b.length - 1; j >= 0; j--) {
        const at = i * width + j;
        best[at] = a[i] === b[j] ? best[at + width + 1] + 1 : Math.max(best[at + width], best[at + 1]);
      }
    }
    const out = { left: [], right: [] };
    const mark = (list, from, word) => {
      const last = list[list.length - 1];
      if (last && last[1] === from) last[1] += word.length;
      else list.push([from, from + word.length]);
    };
    let [i, j, l, r, shared] = [0, 0, 0, 0, 0];
    while (i < a.length || j < b.length) {
      if (i < a.length && j < b.length && a[i] === b[j]) {
        shared += a[i].trim().length;
        l += a[i++].length;
        r += b[j++].length;
      } else if (i < a.length && (j >= b.length || best[(i + 1) * width + j] >= best[i * width + j + 1])) {
        mark(out.left, l, a[i]);
        l += a[i++].length;
      } else {
        mark(out.right, r, b[j]);
        r += b[j++].length;
      }
    }
    const weight = (s) => s.replace(/\s+/g, "").length;
    return shared * 3 >= Math.max(weight(left), weight(right)) ? out : null;
  }

  async function renderDiffPanes(before, after, lang) {
    if (!diffPaneBefore || !diffPaneAfter) return;
    const rows = alignDiffLines(before, after);
    const leftLines = rows.map((r) => (r.type === "add" ? "" : r.left ?? ""));
    const rightLines = rows.map((r) => (r.type === "del" ? "" : r.right ?? ""));
    const [leftHtml, rightHtml] = await Promise.all([
      requestHighlight(leftLines, lang),
      requestHighlight(rightLines, lang),
    ]);
    diffPaneBefore.innerHTML = "";
    diffPaneAfter.innerHTML = "";
    rows.forEach((r, idx) => {
      const lRow = document.createElement("div");
      lRow.className = "diff-sbs-row" + (r.type === "del" ? " del" : r.type === "same" ? " same" : " empty");
      lRow.innerHTML =
        `<span class="diff-ln">${r.leftNum || ""}</span>` +
        `<span class="diff-code">${leftHtml[idx] || "&nbsp;"}</span>`;
      diffPaneBefore.appendChild(lRow);
      const rRow = document.createElement("div");
      rRow.className = "diff-sbs-row" + (r.type === "add" ? " add" : r.type === "same" ? " same" : " empty");
      rRow.innerHTML =
        `<span class="diff-ln">${r.rightNum || ""}</span>` +
        `<span class="diff-code">${rightHtml[idx] || "&nbsp;"}</span>`;
      diffPaneAfter.appendChild(rRow);
    });
  }

  function showDiffViewer(path, before, after, language) {
    if (!diffViewer) return;
    diffViewerState = { path: path || "", before: before || "", after: after || "" };
    if (diffViewerTitle) {
      diffViewerTitle.textContent = basename(path) || path || "Diff";
      diffViewerTitle.title = path || "";
    }
    diffViewer.classList.remove("hidden");
    void renderDiffPanes(before, after, language || langFromPath(path));
  }

  function hideDiffViewer() {
    diffViewer?.classList.add("hidden");
  }

  function openExternalFile(filePath, focus) {
    if (!filePath) return;
    host.postMessage({ type: "openFile", path: filePath, focus: Boolean(focus) });
  }

  function openDiffMessage(path, before, after, sideBySide) {
    host.postMessage({
      type: "openDiff",
      path,
      before: before || "",
      after: after || "",
      focus: !sideBySide,
      sideBySide: Boolean(sideBySide),
    });
  }

