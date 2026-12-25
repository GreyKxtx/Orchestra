// The colours of ui/vscode/media/tokens.css, measured, and the rules that
// would make them fainter than measured. Used by check-web.mjs.
import fs from "fs";

/** The colour declarations of every theme block, by where the block applies. */
export function themeBlocks(file) {
  const css = fs.readFileSync(file, "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  const block = (head) => {
    const at = css.indexOf(head);
    if (at < 0) throw new Error(`tokens.css: no block starts with ${JSON.stringify(head)}`);
    const from = css.indexOf("{", at + head.length - 1) + 1;
    const out = {};
    for (const m of css.slice(from, css.indexOf("}", from)).matchAll(/([\w-]+):\s*([^;]+);/g)) {
      out[m[1]] = m[2].trim();
    }
    return out;
  };
  return {
    dark: block(":root,\nbody.vscode-dark,\nbody.vscode-high-contrast {"),
    light: block(':root[data-theme="light"],\nbody.vscode-light,\nbody.vscode-high-contrast-light {'),
    system: block(':root:not([data-theme="dark"]) {'),
  };
}

function luminance(hex) {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex || "");
  if (!m) throw new Error(`not a plain colour: ${hex}`);
  const [r, g, b] = m.slice(1).map((h) => {
    const c = parseInt(h, 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast of two hex colours, 1 to 21. */
export function contrast(a, b) {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
}

const grounds = ["background", "card", "popover", "muted", "accent", "secondary"];
const states = ["success", "warning", "destructive"];

/** Every pair the client puts on screen: [front, ground, the least allowed]. */
export const PAIRS = [
  ...grounds.flatMap((g) => [["foreground", g, 4.5], ["muted-foreground", g, 4.5]]),
  ...["background", "card", "popover", "accent"].flatMap((g) => states.map((s) => [s, g, 4.5])),
  // A diff: the code, the line numbers and the sign on the row's own wash.
  ...states.flatMap((s) => [["foreground", `${s}-muted`, 4.5], ["muted-foreground", `${s}-muted`, 4.5], [s, `${s}-muted`, 4.5]]),
  ...["primary", ...states].map((s) => [`${s}-foreground`, s, 4.5]),
  ...["background", "card", "muted"].flatMap((g) => ["kw", "str", "num", "key", "cm", "cyan"].map((k) => [`syn-${k}`, g, 4.5])),
  ...["background", "card", "popover"].map((g) => ["ring", g, 3]),
  // The message field in focus: its border says so in place of an outline.
  ["ring", "input", 3],
];

/** The rules of a sheet, those inside @media too: { selectors, body }. */
export function cssRules(css) {
  const out = [];
  for (const m of css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{};]+)\{([^{}]*)\}/g)) {
    // Split at the commas between selectors, not at those inside :is().
    const selectors = [""];
    let depth = 0;
    for (const c of m[1].trim().replace(/\s+/g, " ")) {
      if (c === "(") depth++;
      if (c === ")") depth--;
      if (c === "," && depth === 0) selectors.push("");
      else selectors[selectors.length - 1] += c;
    }
    out.push({ selectors: selectors.map((one) => one.trim()), body: m[2] });
  }
  return out;
}

const ICON = "an icon or a mark, not text";
const WAITS = "cannot be used until the project has loaded";
const FILLED = "a filled button under the pointer, far above 4.5:1 with it";

/**
 * Where a rule may be seen through: PAIRS measures the colours whole, so an
 * opacity on text makes it fainter than what was measured. Disabled controls
 * (:disabled) need no entry.
 * @type {Record<string, string>}
 */
export const FADED = {
  ".chrome-logo": ICON,
  ".session-tab-icon": ICON,
  ".session-tab.active .session-tab-icon": ICON,
  ".session-tab:hover .session-tab-close": ICON,
  ".session-tab.active .session-tab-close": ICON,
  ".trace-summary::after": ICON,
  ".tool-trace-list .tool-head:hover .tool-chev": ICON,
  ".tool-trace-list .tool-head.open .tool-chev": ICON,
  ".pill .chev": ICON,
  ".pill .ico": ICON,
  "#send.is-busy:hover::after": ICON,
  ".menu-item .mi:not(.mode-icon)": ICON,
  ".menu-item .mi.mode-icon": ICON,
  ".menu-item .mi.effort-icon": ICON,
  ".menu-row-fast .effort-fast": ICON,
  ".effort-fast-mark": ICON,
  ".session-row:hover .session-row-del": ICON,
  ".sa-edge.dim": ICON,
  ".sa-now span": ICON,
  ".todos-chip-chev": ICON,
  ".tool-chev": ICON,
  ".nav-logo": ICON,
  ".nav-ico": ICON,
  ".stat-ico": ICON,
  ".orch-row-dot": ICON,
  ".rail-session::before": ICON,
  ".rail-session-row:hover .rail-session-del": ICON,
  ".rail-session-del:focus-visible": ICON,
  "button.primary:hover": FILLED,
  ".start-action-primary:hover": FILLED,
  '#app[data-loading="true"] #composer-wrap': WAITS,
  '.project-chip[data-opening="true"] .project-glyph': WAITS,
  '.start-card[data-busy="true"] .start-brand': WAITS,
  '.start-card[data-busy="true"] .start-lead': WAITS,
  '.start-card[data-busy="true"] .start-actions': WAITS,
  '.start-card[data-busy="true"] .start-recent': WAITS,
  '.start-card[data-busy="true"] .start-action': WAITS,
  '.start-card[data-busy="true"] .start-recent-item': WAITS,
  ".orch-model-row.dimmed": "cannot be chosen: the list is full",
  ".sa-node.dim": "steps back while another agent is chosen, whole again after",
  '.project-chip[data-state="closed"] .project-tile': "a letter in a square; the name beside it is whole",
  '.project-chip[data-state="closed"]:hover .project-tile': "a letter in a square; the name beside it is whole",
};

/** The selectors a sheet makes see-through, frames of a movement left out. */
export function fadedSelectors(css) {
  const out = [];
  for (const { selectors, body } of cssRules(css)) {
    const value = (body.match(/(?:^|[;\s])opacity\s*:\s*([^;]+)/) || [])[1];
    if (!value || /^(?:0|1|1\.0|0%|100%)\s*(?:!important)?$/.test(value.trim())) continue;
    for (const one of selectors) {
      if (!/^(?:from|to|[\d.]+%)$/.test(one) && !/:disabled/.test(one)) out.push(one);
    }
  }
  return out;
}

// ---- the terminal ------------------------------------------------------------
//
// xterm.js names a cell's colours in its classes: 0-15 are the sixteen a program
// names, 257 is the ground and the text changed over; a colour of its own (24
// bits, a selection) is set on the cell and has no class. What the page's sheet
// prints on top of the theme is resolved here as the browser would.

export const ANSI = [
  "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
  "bright-black", "bright-red", "bright-green", "bright-yellow", "bright-blue", "bright-magenta", "bright-cyan", "bright-white",
];

const TERM_CELL = ".desk-console .xterm-rows ";

/** Whether one compound selector fits the cell: the few forms panel.css uses. */
function compoundFits(compound, cell) {
  let rest = compound;
  const take = (re) => {
    const m = re.exec(rest);
    if (m) rest = rest.slice(m[0].length);
    return m;
  };
  let specificity = 0;
  while (rest) {
    let m;
    if ((m = take(/^\.([\w-]+)/))) {
      if (!cell.classes.has(m[1])) return 0;
      specificity++;
    } else if ((m = take(/^:not\(\[class\*="([\w-]+)"\]\)/))) {
      if ([...cell.classes].some((c) => c.includes(m[1]))) return 0;
      specificity++;
    } else if ((m = take(/^:where\(:not\(\[style\*="background"\]\)\)/))) {
      if (cell.painted) return 0;
    } else if ((m = take(/^:is\(([^()]*)\)/))) {
      if (!m[1].split(",").some((one) => compoundFits(one.trim(), cell))) return 0;
      specificity++;
    } else {
      throw new Error("a terminal selector this cannot read: " + compound);
    }
  }
  return specificity;
}

/**
 * The two roles the terminal is given for a selection, read where it is given
 * them: no ink of its own means selected text keeps its colour.
 * @param {string} source src/78-workspace.js
 */
export function termSelection(source) {
  const role = (key) => new RegExp(key + ': read\\("(--[\\w-]+)"\\)').exec(source)?.[1] || "";
  return { ink: role("selectionForeground"), ground: role("selectionBackground") };
}

/**
 * The text and the ground of a cell as they are seen.
 * @param {ReturnType<typeof cssRules>} rules panel.css
 * @param {Record<string, string>} colours one theme of tokens.css
 * @param {{fg?: number | null, bg?: number | null, selected?: {ink: string, ground: string} | null, painted?: string}} c
 *   selected: what termSelection read; painted: a ground set on the cell itself
 */
export function termCell(rules, colours, { fg = null, bg = null, selected = null, painted = "" }) {
  // Both are then set on the cell itself, over anything a sheet says.
  if (selected?.ink) return { ink: colours[selected.ink], ground: colours[selected.ground] };
  const classes = new Set();
  if (fg !== null) classes.add("xterm-fg-" + fg);
  if (bg !== null) classes.add("xterm-bg-" + bg);
  if (selected) classes.add("xterm-decoration-top");
  if (selected) painted = colours[selected.ground];
  const cell = { classes, painted: Boolean(painted) };
  const theme = (n, plain) => (n === null ? plain : n === 257 ? null : colours["--term-" + ANSI[n]]);
  // 257 is the other of the pair: the ground as ink, the ink as ground.
  let ink = theme(fg, colours["--foreground"]) ?? colours["--card"];
  const ground = painted || (theme(bg, colours["--card"]) ?? colours["--foreground"]);
  let best = 0;
  for (const { selectors, body } of rules) {
    const colour = /(?:^|[;\s])color\s*:\s*var\((--[\w-]+)\)/.exec(body);
    if (!colour) continue;
    for (const selector of selectors) {
      if (!selector.startsWith(TERM_CELL)) continue;
      const weight = compoundFits(selector.slice(TERM_CELL.length), cell);
      if (weight && weight >= best) {
        best = weight;
        ink = colours[colour[1]];
      }
    }
  }
  return { ink, ground };
}

/** Every text of the terminal that has to read and does not: [theme, fg, bg, ratio]. */
export function terminalProblems(rules, colours, selection, least = 4.5) {
  const out = [];
  const check = (fg, bg) => {
    const cell = bg === "selection" ? { fg, selected: selection } : { fg, bg };
    const { ink, ground } = termCell(rules, colours, cell);
    const got = contrast(ink, ground);
    if (got < least) out.push([fg ?? "plain", bg ?? "ground", Number(got.toFixed(2))]);
  };
  const all = ANSI.map((_, i) => i);
  // The ground: whatever a program writes in.
  for (const fg of [null, ...all]) check(fg, null);
  // On a ground it chose, and on the two changed over: plain text, black and
  // the whites. A colour on itself is the program's own choice.
  for (const bg of [...all, 257]) {
    for (const fg of [null, 0, 7, 15]) {
      if (fg === bg) continue;
      check(fg, bg);
    }
  }
  // And every colour on black.
  for (const fg of all.slice(1)) check(fg, 0);
  // Selected: whatever a program writes in.
  for (const fg of [null, ...all]) check(fg, "selection");
  return out;
}
