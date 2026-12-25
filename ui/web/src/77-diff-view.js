  // ---- a difference: its lines, what is folded in it, what is said of it --------
  //
  // One view for both kinds there are: an edit that waits, of which both texts
  // are known, and a patch from Git, which holds the changed places alone. Both
  // become a model: blocks of rows with folds between them. What the person did
  // to a difference (a fold opened, more lines asked for) is kept apart from
  // it, so a list read again changes neither.

  /** @typedef {{type: string, left?: string, right?: string, leftNum?: number, rightNum?: number, other?: any, words?: any, bare?: boolean}} DiffRow */

  const DiffView = (() => {
    /** Unchanged lines left at either side of a change. */
    const AROUND = 3;
    /** Folding fewer lines than this saves nothing. */
    const FOLD = 4;
    /** So many lines of a difference at first, and with each press. */
    const LINES = 400;
    const STEP = 200;
    const CHUNK = 100;
    /** So many replaced lines of one difference are compared by words. */
    const PAIRS = 500;

    let models = 0;

    /**
     * Which line took the place of which: the n-th removed of a run is told
     * against the n-th added after it.
     * @param {DiffRow[]} rows
     */
    function pair(rows) {
      let pairs = 0;
      for (let i = 0; i < rows.length; ) {
        if (rows[i].type !== "del") {
          i++;
          continue;
        }
        let add = i;
        while (rows[add]?.type === "del") add++;
        let end = add;
        while (rows[end]?.type === "add") end++;
        for (let k = 0; i + k < add && add + k < end && pairs < PAIRS; k++, pairs++) {
          rows[i + k].other = rows[add + k];
          rows[add + k].other = rows[i + k];
        }
        i = end;
      }
      return rows;
    }

    /** Whether the sides differ in how their lines end and in nothing else. @param {DiffRow[]} rows */
    function onlyLineEnds(rows) {
      const text = (r) => (r.type === "del" ? r.left : r.right).replace(/\r$/, "");
      const changed = rows.filter((r) => r.type !== "same");
      return changed.length > 0 && changed.every((r) => r.other && text(r) === text(r.other));
    }

    /**
     * The difference of two texts.
     * @param {string} before @param {string} after
     * @param {boolean} [cut] of one of them there is the beginning alone: the
     *   other is cut at the same length, and what differs up to the very end
     *   may be the cut and not a change
     */
    function ofTexts(before, after, cut) {
      if (cut) {
        const least = Math.min(before.length, after.length);
        [before, after] = [before, after].map((t) => t.slice(0, t.lastIndexOf("\n", least) + 1));
      }
      const rows = pair(alignDiffLines(before, after));
      if (cut && rows.some((r) => r.type === "same")) while (rows[rows.length - 1].type !== "same") rows.pop();
      const blocks = [];
      let from = 0;
      const fold = (a, b) => {
        if (b - a < FOLD) return;
        if (a > from) blocks.push({ rows: rows.slice(from, a) });
        blocks.push({ fold: "f" + a, count: b - a, rows: rows.slice(a, b) });
        from = b;
      };
      for (let i = 0; i < rows.length; ) {
        if (rows[i].type !== "same") {
          i++;
          continue;
        }
        let end = i;
        while (rows[end]?.type === "same") end++;
        fold(i ? i + AROUND : 0, end < rows.length ? end - AROUND : end);
        i = end;
      }
      if (from < rows.length) blocks.push({ rows: rows.slice(from) });
      const changed = rows.some((r) => r.type !== "same");
      return { id: ++models, blocks: changed ? blocks : [], changed, lineEnds: onlyLineEnds(rows) };
    }

    /**
     * The difference as Git tells it. What stands between its hunks is not in
     * it: those folds have no rows, only the line of the new text they start at.
     * @param {any} section one file of parseGitDiff
     */
    function ofPatch(section) {
      const blocks = [];
      let next = 1;
      for (const h of section.hunks) {
        if (h.newStart > next) blocks.push({ fold: "g" + next, count: h.newStart - next, at: next, shift: h.oldStart - h.newStart });
        pair(h.rows);
        blocks.push({ rows: h.rows });
        next = h.newStart + h.newCount;
      }
      const lastHunk = section.hunks[section.hunks.length - 1];
      // Fewer unchanged lines than Git shows around a change: the file ended.
      const tail = lastHunk && lastHunk.rows.slice(-AROUND);
      // Of a patch that was cut nobody knows what follows.
      if (lastHunk && !section.cut && section.kind !== "add" && section.kind !== "del" && tail.length === AROUND && tail.every((r) => r.type === "same")) {
        blocks.push({ fold: "g" + next, count: 0, at: next, shift: lastHunk.oldStart + lastHunk.oldCount - next, tail: true });
      }
      const rows = section.hunks.flatMap((h) => h.rows);
      return { id: ++models, blocks, changed: rows.length > 0, lineEnds: onlyLineEnds(rows) };
    }

    /** What the person did to one difference. */
    const fresh = () => ({ folds: /** @type {Map<string, number>} */ (new Map()), limit: LINES, asked: false });

    /** Text with its changed places marked. @param {any} code @param {string} text @param {[number, number][]} marks */
    function write(code, text, marks) {
      let end = 0;
      for (const [from, to] of marks) {
        if (from > end) code.append(shownText(text.slice(end, from)));
        code.append(UI.el("span", "cg-word", shownText(text.slice(from, to))));
        end = to;
      }
      if (end < text.length || !marks.length) code.append(shownText(text.slice(end)));
    }

    /** @param {DiffRow} row */
    function rowNode(row) {
      const node = UI.el("div", "cg-line cg-is-" + row.type);
      let words = null;
      if (row.other) {
        if (row.words === undefined) {
          const [del, add] = row.type === "del" ? [row, row.other] : [row.other, row];
          del.words = add.words = diffWords(del.left.replace(/\r$/, ""), add.right.replace(/\r$/, ""));
        }
        words = row.words;
      }
      const text = String((row.type === "del" ? row.left : row.right) ?? "").replace(/\r$/, "");
      const code = UI.el("span", "cg-code");
      write(code, text, words ? words[row.type === "del" ? "left" : "right"] : []);
      node.append(
        UI.el("i", "", row.leftNum ? String(row.leftNum) : ""),
        UI.el("i", "", row.type !== "del" && row.rightNum ? String(row.rightNum) : ""),
        UI.el("b", "", row.type === "add" ? "+" : row.type === "del" ? "−" : ""),
        code
      );
      if (row.bare) code.append(UI.el("em", "cg-bare", i18n("cg.no_newline")));
      return node;
    }

    /** The rows of a fold, when they are there to be shown. */
    function foldRows(block, lines) {
      if (block.rows) return block.rows;
      if (!lines) return null;
      const to = block.tail ? lines.length : Math.min(lines.length, block.at - 1 + block.count);
      return lines.slice(block.at - 1, to).map((text, i) => ({ type: "same", left: text, right: text, leftNum: block.at + i + block.shift, rightNum: block.at + i }));
    }

    /**
     * What to draw, for UI.draw.
     * @param {any} model
     * @param {{folds: Map<string, number>, limit: number, asked: boolean}} st
     * @param {{redraw: () => void, room?: {left: number}, lines?: string[] | null, open?: ((go: () => void) => void) | null, name: string}} o
     *   room: lines the whole list may still draw by itself; lines: the new text,
     *   for the folds of a patch; open: gets that text, then calls back. Without
     *   either a fold of a patch only says how much it hides.
     */
    function specs(model, st, o) {
      const limit = st.asked || !o.room ? st.limit : Math.min(st.limit, Math.max(0, o.room.left));
      const out = [];
      let shown = 0;
      let total = 0;
      const lines = (key, rows) => {
        total += rows.length;
        const fit = Math.min(rows.length, limit - shown);
        for (let at = 0; at < fit; at += CHUNK) {
          const to = Math.min(fit, at + CHUNK);
          out.push({
            cls: "cg-lines", key: key + ":" + at, of: model.id + ":" + to + ":" + currentUiLang(),
            fill: (node) => node.replaceChildren(...rows.slice(at, to).map(rowNode)),
          });
        }
        shown += Math.max(0, fit);
      };
      model.blocks.forEach((block, n) => {
        if (!block.fold) return lines("b" + n, block.rows);
        const opened = st.folds.get(block.fold) || 0;
        const rows = opened ? foldRows(block, o.lines) : null;
        if (rows) lines(block.fold, rows.slice(0, opened));
        const left = rows ? rows.length - opened : block.count;
        if (left <= 0 && !(block.tail && !rows)) return;
        // Past what is drawn, a fold has no place yet.
        if (shown >= limit) return;
        const text = block.tail && !rows ? i18n("cg.fold_tail") : i18nCount("cg.fold", left);
        const more = () => {
          st.folds.set(block.fold, opened + STEP);
          st.limit += STEP;
          st.asked = true;
          o.redraw();
        };
        const can = block.rows || o.lines || o.open;
        out.push({
          tag: can ? "button" : "div", cls: "cg-fold", key: "fold " + block.fold, attrs: { "data-fold": block.fold },
          kids: [{ tag: "span", cls: "cg-i", icon: "updown" }, { tag: "span", text }],
          on: can ? () => (block.rows || o.lines ? more() : o.open(more)) : undefined,
        });
      });
      if (o.room) o.room.left -= shown;
      const rest = total - shown;
      return [
        shown > 0 && { cls: "cg-scroll", key: "code", attrs: { tabindex: "0", role: "region", "aria-label": o.name }, kids: [{ cls: "cg-diff", key: "in", kids: out }] },
        rest > 0 && { tag: "button", cls: "cg-link cg-rest", key: "rest", text: i18nCount(shown ? "cg.more_lines" : "cg.show_lines", rest), on: () => ((st.asked = true), (st.limit = Math.max(LINES, shown + LINES)), o.redraw()) },
      ];
    }

    return { ofTexts, ofPatch, fresh, specs, LINES };
  })();
