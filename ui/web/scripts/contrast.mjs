// The colours of ui/vscode/media/tokens.css, measured. Used by check-web.mjs.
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
];
