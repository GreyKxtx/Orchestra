  function escapeHtml(text) {
    // Quotes must be escaped too: escaped text is interpolated into
    // attribute values (e.g. link href) — an unescaped `"` would break out
    // of the attribute (XSS defense-in-depth on top of the CSP).
    return String(text || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  /** Only allow benign navigation schemes in model-authored links. */
  function safeLinkHref(url) {
    return /^(https?:|mailto:)/i.test(url) ? url : "";
  }

  /** A code span: closed by as many backticks as opened it. */
  const MD_CODE_SPAN = /(?<!`)(`+)(?!`)(.+?)(?<!`)\1(?!`)/g;

  /** @param {string} x Escaped text. */
  function markdownEmphasis(x) {
    return x
      .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
      .replace(/(?<!\*)\*(?![\s*])([^*\n]*[^*\s])\*(?!\*)/g, "<em>$1</em>");
  }

  /** @param {string} s */
  function markdownInline(s) {
    // Code and links are set aside, each under a mark, and put back last: the
    // rules for bold and italic must not read into them (`*.go` and `*.ts`,
    // an address with asterisks).
    const kept = [];
    const keep = (html) => `\u0000${kept.push(html) - 1}\u0000`;
    const restore = (x) => x.replace(/\u0000(\d+)\u0000/g, (_m, n) => restore(kept[n] || ""));
    let x = escapeHtml(s);
    x = x.replace(MD_CODE_SPAN, (_m, _ticks, code) =>
      keep(`<code class="md-code">${code.replace(/^ (.*[^ ].*) $/, "$1")}</code>`)
    );
    // The length is bounded because every "[a](" of an answer looks for its end.
    x = x.replace(/\[([^\[\]]+)\]\(([^)\s\u0000]{1,4096})\)/g, (_m, label, url) => {
      const href = safeLinkHref(url);
      if (!href) {
        // javascript:, command:, data: etc. — render as plain text.
        return `${label} (${url})`;
      }
      return keep(
        `<a class="md-link" href="${href}" target="_blank" rel="noopener noreferrer">${markdownEmphasis(label)}</a>`
      );
    });
    return restore(markdownEmphasis(x));
  }

  function pathLooksLikeFile(s) {
    const t = (s || "").trim();
    return /[./\\]/.test(t) || /\.[a-z0-9]{1,6}$/i.test(t);
  }

  /** @returns {{ lang?: string; path?: string; startLine?: number; endLine?: number }} */
  function parseCodeFenceMeta(openRest) {
    const raw = (openRest || "").trim();
    if (!raw) {
      return { lang: "plain" };
    }
    const gh = raw.match(/^(\d+):(\d+):(.+)$/);
    if (gh) {
      const fp = gh[3].trim();
      return { lang: langFromPath(fp), path: fp, startLine: +gh[1], endLine: +gh[2] };
    }
    const parts = raw.split(/\s+/);
    const first = parts[0] || "";
    const rest = parts.slice(1).join(" ").trim();

    /** @param {string} s */
    function parsePathLines(s) {
      const m1 = s.match(/^(.+?)\s+[Ll]ines?\s+(\d+)\s*[-–]\s*(\d+)$/);
      if (m1) {
        return { path: m1[1].trim(), startLine: +m1[2], endLine: +m1[3] };
      }
      const m2 = s.match(/^(.+?):(\d+)\s*[-–]\s*(\d+)$/);
      if (m2) {
        return { path: m2[1].trim(), startLine: +m2[2], endLine: +m2[3] };
      }
      const m3 = s.match(/^(.+?):(\d+)$/);
      if (m3) {
        return { path: m3[1].trim(), startLine: +m3[2], endLine: +m3[2] };
      }
      if (pathLooksLikeFile(s)) {
        return { path: s.trim() };
      }
      return null;
    }

    const combined = rest ? `${first} ${rest}` : first;
    const pl =
      parsePathLines(combined) ||
      parsePathLines(rest) ||
      (pathLooksLikeFile(first) && !rest ? parsePathLines(first) : null) ||
      (pathLooksLikeFile(rest) ? parsePathLines(rest) : null);

    if (pl?.path) {
      const lang =
        first && !pathLooksLikeFile(first) && first !== pl.path ? first : langFromPath(pl.path);
      return {
        lang,
        path: pl.path,
        startLine: pl.startLine,
        endLine: pl.endLine,
      };
    }
    if (first && !pathLooksLikeFile(first)) {
      return { lang: first };
    }
    return { lang: "plain" };
  }

  function codeRefTitle(filePath, startLine, endLine) {
    const base = basename(filePath);
    if (startLine && endLine && endLine !== startLine) {
      return `${base} Lines ${startLine}-${endLine}`;
    }
    if (startLine) {
      return `${base} Line ${startLine}`;
    }
    return base;
  }

  function buildCodeRefCardHtml(filePath, lang, startLine, endLine, code) {
    const title = codeRefTitle(filePath, startLine, endLine);
    return (
      `<div class="code-ref-card diff-preview-card"` +
      ` data-path="${escapeAttr(filePath)}" data-lang="${escapeAttr(lang || langFromPath(filePath))}"` +
      (startLine ? ` data-start-line="${startLine}"` : "") +
      (endLine ? ` data-end-line="${endLine}"` : "") +
      `>` +
      `<div class="diff-preview-head code-ref-head">` +
      diffExtBadgeHtml(filePath) +
      `<button type="button" class="diff-preview-name code-ref-title" title="${escapeAttr(i18n("code.open_file"))}">${escapeAttr(title)}</button>` +
      `</div>` +
      `<pre class="code-ref-body md-pre"><code>${escapeHtml(code)}</code></pre>` +
      `</div>`
    );
  }

  function bindCodeRefCard(card) {
    if (!card || card.dataset.bound === "1") {
      return;
    }
    card.dataset.bound = "1";
    const path = card.dataset.path || "";
    card.querySelector(".code-ref-title")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (!path) {
        return;
      }
      if (/** @type {MouseEvent} */ (e).shiftKey) {
        openExternalFile(path, true);
      } else {
        openExternalFile(path, true);
      }
    });
  }

  const cardSources = new WeakMap();

  async function enhanceCodeRefCards(root) {
    if (!root) {
      return;
    }
    const cards = root.querySelectorAll(".code-ref-card:not([data-enhanced])");
    for (const card of cards) {
      // As it was written, to know it again when the answer is drawn anew.
      cardSources.set(card, card.outerHTML);
      card.dataset.enhanced = "1";
      bindCodeRefCard(card);
      const path = card.dataset.path || "";
      const lang = card.dataset.lang || langFromPath(path);
      const pre = card.querySelector(".code-ref-body code");
      if (!pre) {
        continue;
      }
      const code = pre.textContent || "";
      const lines = code.split("\n");
      const startLine = Number(card.dataset.startLine) || 1;
      const htmlLines = await requestHighlight(lines, lang);
      const body = document.createElement("div");
      body.className = "code-ref-body diff-preview-body";
      lines.forEach((line, idx) => {
        const row = document.createElement("div");
        row.className = "code-ref-row";
        row.innerHTML =
          `<span class="code-ref-ln">${startLine + idx}</span>` +
          `<span class="code-ref-code">${htmlLines[idx] || escapeHtml(line) || "&nbsp;"}</span>`;
        body.appendChild(row);
      });
      pre.closest(".code-ref-body")?.replaceWith(body);
    }
  }

  /** Lists and quotes nest this deep; what is deeper is shown as text. */
  const MD_MAX_DEPTH = 12;

  const MD_RULE = /^(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$/;
  const MD_HEADING = /^ {0,3}(#{1,6})(?:\s+(.*))?$/;
  // ">=" at the start of a line is a comparison: "- >= 1.20".
  const MD_QUOTE = /^\s*>(?!=) ?/;

  /** The columns of white space a line starts with; a tab goes to the next stop of four. */
  function mdIndent(line) {
    let col = 0;
    for (const ch of line) {
      if (ch.trim()) {
        break;
      }
      col += ch === "\t" ? 4 - (col % 4) : 1;
    }
    return col;
  }

  /** The line without its first `cols` columns of white space, or without all it has. */
  function mdDedent(line, cols) {
    let col = 0;
    let at = 0;
    while (col < cols && at < line.length && !line[at].trim()) {
      col += line[at] === "\t" ? 4 - (col % 4) : 1;
      at++;
    }
    return " ".repeat(Math.max(0, col - cols)) + line.slice(at);
  }

  /** @returns {{ indent: number; mark: string; info: string } | null} */
  function mdFenceOpen(line) {
    const m = /^(`{3,}|~{3,})(.*)$/.exec(line.trim());
    if (!m || (m[1][0] === "`" && m[2].includes("`"))) {
      return null;
    }
    return { indent: mdIndent(line), mark: m[1], info: m[2].trim() };
  }

  /** A fence closes on a line of nothing but its own character, as many or more. */
  function mdFenceCloses(line, fence) {
    const t = line.trim();
    return t.length >= fence.mark.length && t === fence.mark[0].repeat(t.length);
  }

  /**
   * A line that starts a list item. An item without text counts only where a
   * list is already open: "42." by itself is an answer, not an empty step.
   * @returns {{ indent: number; column: number; number: number | null; text: string } | null}
   */
  function mdListItem(line, inList) {
    const m = /^(\s*)([-*+]|\d{1,9}[.)])(?:(\s+)(.*))?$/.exec(line);
    if (!m || (!inList && !m[4]) || MD_RULE.test(line.trim())) {
      return null;
    }
    return {
      indent: mdIndent(m[1]),
      column: mdIndent(m[1] + " ".repeat(m[2].length) + (m[3] || " ")),
      number: /\d/.test(m[2]) ? parseInt(m[2], 10) : null,
      text: m[4] || "",
    };
  }

  /** The cells of a table's line. A pipe in a code span, or after "\", is text. */
  function mdCells(line) {
    return line
      .trim()
      .replace(MD_CODE_SPAN, (code) => code.replace(/\\?\|/g, "\u0000"))
      .replace(/\\\|/g, "\u0000")
      .replace(/^\|/, "")
      .replace(/\|$/, "")
      .split("|")
      .map((cell) => cell.trim().replace(/\u0000/g, "|"));
  }

  /** @returns {{ cells: string[]; classes: string[] } | null} The head of a table that starts at lines[at]. */
  function mdTableHead(lines, at) {
    const rule = (lines[at + 1] || "").trim();
    if (!lines[at].includes("|") || !rule.includes("|") || !/^[|:\-\s]+$/.test(rule)) {
      return null;
    }
    const marks = mdCells(rule);
    const cells = mdCells(lines[at]);
    if (marks.length !== cells.length || !marks.every((mark) => /^:?-+:?$/.test(mark))) {
      return null;
    }
    // By class: the page's policy refuses inline styles.
    const classes = marks.map((mark) =>
      !mark.endsWith(":") ? "" : mark.startsWith(":") ? ' class="md-center"' : ' class="md-right"'
    );
    return { cells, classes };
  }

  /** Whether lines[at] ends the paragraph or the table above it. */
  function mdStartsBlock(lines, at) {
    const line = lines[at];
    return Boolean(
      mdFenceOpen(line) ||
        MD_RULE.test(line.trim()) ||
        MD_HEADING.test(line) ||
        MD_QUOTE.test(line) ||
        mdListItem(line, false) ||
        mdTableHead(lines, at)
    );
  }

  /**
   * The list that starts at lines[start], with all that is indented under its items.
   * @returns {{ html: string; next: number }}
   */
  function mdList(lines, start, depth) {
    const first = mdListItem(lines[start], false);
    const ordered = first.number !== null;
    const items = [];
    let at = start;
    for (let item = first; item && (item.number !== null) === ordered; item = at < lines.length ? mdListItem(lines[at], true) : null) {
      const body = [item.text];
      let fence = mdFenceOpen(item.text);
      let cut = item.column;
      let blank = 0;
      let loose = false;
      for (at++; at < lines.length; at++) {
        const line = lines[at];
        if (!line.trim()) {
          blank++;
          continue;
        }
        if (!fence) {
          // Two columns are enough to belong to the item, though "1. " is
          // three wide: that is how models indent what is under a number.
          const indent = mdIndent(line);
          if (indent < item.indent + 2) {
            break;
          }
          cut = Math.min(cut, indent);
          loose = loose || blank > 0;
        }
        for (; blank > 0; blank--) {
          body.push("");
        }
        const inner = mdDedent(line, cut);
        body.push(inner);
        if (!fence) {
          fence = mdFenceOpen(inner);
        } else if (mdFenceCloses(inner, fence)) {
          fence = null;
        }
      }
      items.push(`<li>${mdBlocks(body, depth + 1, !loose)}</li>`);
    }
    // A list that something interrupted goes on from its own number.
    const from = ordered && first.number !== 1 ? ` start="${first.number}"` : "";
    const html = ordered
      ? `<ol class="md-ol"${from}>${items.join("")}</ol>`
      : `<ul class="md-ul">${items.join("")}</ul>`;
    return { html, next: at };
  }

  /** @returns {{ html: string; next: number }} */
  function mdTable(lines, start, head) {
    const row = (tag, cells) =>
      `<tr>${cells.map((cell, n) => `<${tag}${head.classes[n] || ""}>${markdownInline(cell)}</${tag}>`).join("")}</tr>`;
    const rows = [];
    let at = start + 2;
    while (at < lines.length && lines[at].includes("|") && !mdStartsBlock(lines, at)) {
      const cells = mdCells(lines[at]);
      while (cells.length < head.cells.length) {
        cells.push("");
      }
      rows.push(row("td", cells));
      at++;
    }
    const html =
      `<div class="md-table-wrap"><table class="md-table"><thead>${row("th", head.cells)}</thead>` +
      `<tbody>${rows.join("")}</tbody></table></div>`;
    return { html, next: at };
  }

  /** @returns {{ html: string; next: number }} */
  function mdFence(lines, start, fence) {
    const code = [];
    let at = start + 1;
    while (at < lines.length && !mdFenceCloses(lines[at], fence)) {
      code.push(mdDedent(lines[at], fence.indent));
      at++;
    }
    const text = code.join("\n");
    const meta = parseCodeFenceMeta(fence.info);
    const html = meta.path
      ? buildCodeRefCardHtml(meta.path, meta.lang || langFromPath(meta.path), meta.startLine, meta.endLine, text)
      : `<pre class="md-pre"><code>${escapeHtml(text)}</code></pre>`;
    // Past the closing line, if the answer has got to it.
    return { html, next: at + 1 };
  }

  /**
   * Every turn of the loop takes at least one line, whatever the line holds:
   * the paragraph at the end takes its first line without a condition. One
   * that looked like the start of another block and was none used to be
   * refused by both, and the loop never moved on.
   * @param {string[]} lines
   * @param {number} depth How many lists and quotes these lines are inside.
   * @param {boolean} tight In a list item without blank lines: its text is no paragraph.
   */
  function mdBlocks(lines, depth, tight) {
    const out = [];
    const nests = depth < MD_MAX_DEPTH;
    let at = 0;
    while (at < lines.length) {
      const line = lines[at];
      if (!line.trim()) {
        at++;
        continue;
      }
      const fence = mdFenceOpen(line);
      if (fence) {
        const block = mdFence(lines, at, fence);
        out.push(block.html);
        at = block.next;
        continue;
      }
      if (MD_RULE.test(line.trim())) {
        out.push('<hr class="md-hr">');
        at++;
        continue;
      }
      const heading = MD_HEADING.exec(line);
      if (heading) {
        const level = heading[1].length;
        const title = (heading[2] || "").trim().replace(/(^|\s)#+$/, "").trim();
        if (title) {
          out.push(`<h${level} class="md-h${level}">${markdownInline(title)}</h${level}>`);
        }
        at++;
        continue;
      }
      if (nests && MD_QUOTE.test(line)) {
        const quoted = [];
        while (at < lines.length && MD_QUOTE.test(lines[at])) {
          quoted.push(lines[at].replace(MD_QUOTE, ""));
          at++;
        }
        out.push(`<blockquote class="md-quote">${mdBlocks(quoted, depth + 1, false)}</blockquote>`);
        continue;
      }
      if (nests && mdListItem(line, false)) {
        const block = mdList(lines, at, depth);
        out.push(block.html);
        at = block.next;
        continue;
      }
      const head = mdTableHead(lines, at);
      if (head) {
        const block = mdTable(lines, at, head);
        out.push(block.html);
        at = block.next;
        continue;
      }
      const para = [line.trim()];
      at++;
      while (at < lines.length && lines[at].trim() && !mdStartsBlock(lines, at)) {
        para.push(lines[at].trim());
        at++;
      }
      const html = markdownInline(para.join(" "));
      out.push(tight ? html : `<p class="md-p">${html}</p>`);
    }
    return out.join("");
  }

  /** @param {string} raw */
  function renderMarkdownToHtml(raw) {
    // NUL marks what the renderer set aside; the model's own must not pass for it.
    const text = String(raw || "").replace(/\u0000/g, "\uFFFD");
    if (!text.trim()) {
      return "";
    }
    // Every separator "." refuses to match, not only "\n": a heading with one
    // of them left on its line is not matched as a heading.
    return mdBlocks(text.split(/\r\n|[\r\n\u2028\u2029]/), 0, false);
  }

  /** @param {HTMLElement} el @param {string} raw */
  function applyAssistantMarkdown(el, raw) {
    el.classList.add("turn-text", "md-body");
    const next = document.createElement("div");
    next.innerHTML = renderMarkdownToHtml(raw);
    morphNodes(el, next);
    void enhanceCodeRefCards(el);
  }

  /**
   * Makes what `from` holds read as `to`, keeping the nodes that are already
   * right: the answer is drawn again with every piece of it that arrives, and a
   * link or a button being pressed must be the same one when it is let go.
   */
  function morphNodes(from, to) {
    const want = [...to.childNodes];
    for (let i = 0; i < want.length; i++) {
      const have = from.childNodes[i];
      const node = want[i];
      if (!have) from.appendChild(node);
      else if (have.tagName !== node.tagName) from.insertBefore(node, have), from.removeChild(have);
      else if (!node.tagName) {
        if (have.textContent !== node.textContent) have.data = node.textContent;
      } else if (have.outerHTML !== node.outerHTML && cardSources.get(have) !== node.outerHTML) {
        const names = new Set([...have.getAttributeNames(), ...node.getAttributeNames()]);
        // One whose attributes differ, such as a card drawn further, is new.
        if ([...names].some((n) => have.getAttribute(n) !== node.getAttribute(n))) {
          from.insertBefore(node, have);
          from.removeChild(have);
        } else morphNodes(have, node);
      }
    }
    while (from.childNodes.length > want.length) from.removeChild(from.childNodes[want.length]);
  }

  /** @type {number | null} */
  let mdRenderPending = null;

  /** @param {HTMLElement} el @param {string} raw */
  function scheduleAssistantMarkdown(el, raw) {
    if (mdRenderPending !== null) {
      cancelAnimationFrame(mdRenderPending);
    }
    mdRenderPending = requestAnimationFrame(() => {
      mdRenderPending = null;
      applyAssistantMarkdown(el, raw);
      followLog();
    });
  }

  function flushAssistantMarkdown() {
    if (mdRenderPending !== null) {
      cancelAnimationFrame(mdRenderPending);
      mdRenderPending = null;
    }
    if (assistantBubble) {
      applyAssistantMarkdown(assistantBubble, sanitizeAssistantStream(stripFinalEnvelope(streamRawText)));
    }
  }

  function highlightCode(line, lang) {
    let s = escapeHtml(line);
    if (lang === "plain" || !line.trim()) return s;
    const strRe = /(&quot;[^&]*?&quot;|'[^']*?'|`[^`]*?`)/g;
    const apply = (text, re, cls) => text.replace(re, (m) => `<span class="syn-${cls}">${m}</span>`);
    s = apply(s, strRe, "str");
    if (lang === "go") {
      s = apply(
        s,
        /\b(func|return|if|else|for|range|package|import|type|struct|interface|var|const|go|defer|switch|case|default|map|chan|select)\b/g,
        "kw"
      );
    } else if (lang === "ts" || lang === "tsx" || lang === "js" || lang === "jsx") {
      s = apply(
        s,
        /\b(const|let|var|function|return|if|else|for|while|import|export|from|class|interface|type|async|await|new|this)\b/g,
        "kw"
      );
    } else if (lang === "py") {
      s = apply(s, /\b(def|return|if|elif|else|for|while|import|from|class|with|as|pass|None|True|False)\b/g, "kw");
    } else if (lang === "rust") {
      s = apply(s, /\b(fn|let|mut|pub|use|struct|enum|impl|match|if|else|return|mod|crate)\b/g, "kw");
    }
    s = apply(s, /(\/\/.*$|#.*$)/g, "cm");
    return s;
  }

