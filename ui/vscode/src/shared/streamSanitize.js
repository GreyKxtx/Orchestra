// Shared: the extension imports this file, and the renderer's and the web
// page's bundles carry it. Plain JavaScript, no imports.

/** The end of the JSON object that starts at start; -1 when it is not closed. @param {string} s @param {number} start */
function matchJSONObject(s, start) {
  let depth = 0;
  let inStr = false;
  let esc = false;
  for (let j = start; j < s.length; j++) {
    const c = s[j];
    if (esc) {
      esc = false;
    } else if (c === "\\") {
      esc = true;
    } else if (c === '"') {
      inStr = !inStr;
    } else if (inStr) {
      continue;
    } else if (c === "{") {
      depth++;
    } else if (c === "}" && --depth === 0) {
      return j;
    }
  }
  return -1;
}

/**
 * The text without the agent's final-action JSON ({"patches":[]}), whole or cut
 * off at the end. The TUI's twin is ui/tui/view/chat_helpers.go.
 * @param {string} text @returns {string}
 */
function stripFinalEnvelope(text) {
  let out = text;
  for (;;) {
    const i = out.indexOf("{");
    if (i < 0) {
      return out;
    }
    const end = matchJSONObject(out, i);
    if (end < 0) {
      const tail = out.slice(i);
      const cutOff = tail.includes('"patches"') || (tail.includes('"type"') && tail.includes('"final"'));
      return cutOff ? out.slice(0, i).trimEnd() : out;
    }
    if (!out.slice(i, end + 1).includes('"patches"')) {
      return out.slice(0, end + 1) + stripFinalEnvelope(out.slice(end + 1));
    }
    out = (out.slice(0, i) + out.slice(end + 1)).trim();
  }
}

/** @param {string} s */
function digitLikeRatio(s) {
  return s.length === 0 ? 0 : (s.match(/[\d.eE+\-]/g) || []).length / s.length;
}

/** True when accumulated assistant text is mostly non-human garbage. @param {string} text */
function looksLikeCorruptedStream(text) {
  const t = text.trim();
  if (t.length < 40) {
    return false;
  }
  return (
    /0{48,}/.test(t) ||
    (t.length >= 120 && digitLikeRatio(t) > 0.75) ||
    (/Serving user request/i.test(t) && digitLikeRatio(t.slice(30)) > 0.6)
  );
}

/**
 * The text without an embedding-like tail or the broken opening quote of a
 * partial JSON string.
 * @param {string} text @returns {string}
 */
function sanitizeAssistantStream(text) {
  const unquoted = (/** @type {string} */ s) => s.trim().replace(/^"+|"+$/g, "").trim();
  let t = String(text || "").trim();
  if (t.startsWith('"') && !t.endsWith('"') && t.length < 400) {
    t = t.replace(/^"+/, "").trim();
  }
  const numericRun = t.match(/([\d.eE+\-]{80,}|0{32,})/);
  if (numericRun && numericRun.index) {
    t = unquoted(t.slice(0, numericRun.index));
  }
  if (!looksLikeCorruptedStream(t)) {
    return t;
  }
  const prefix = unquoted(t.split(/[\d.eE]{20,}/)[0] || "");
  return prefix.length < 240 && !looksLikeCorruptedStream(prefix) ? prefix : "";
}

module.exports = { stripFinalEnvelope, sanitizeAssistantStream, looksLikeCorruptedStream };
