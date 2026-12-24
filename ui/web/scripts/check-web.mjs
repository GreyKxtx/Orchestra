// Checks the web bundle, mirroring ui/vscode/scripts/check-webview.mjs.
//
//   1. the bundle parses
//   2. the bundle is in sync with its sources
//   3. index.html carries every element id the fragments look up
//
// (3) is the anti-drift guard that matters here: the shared fragments are read
// from ui/vscode/media/chat-src, so JS drift is impossible by construction, but
// the page skeleton is the web's own — and a missing id disables a feature
// silently, with no error anywhere.
//
// Run: node ui/web/scripts/check-web.mjs   (no dependencies)

import { execFileSync } from "child_process";
import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";
import { catalogueKeys, markupKeys } from "../../vscode/scripts/i18n-keys.mjs";
import { sharedDir, sharedSource } from "../../vscode/scripts/shared-source.mjs";
import { PAIRS, contrast, themeBlocks, cssRules, fadedSelectors, FADED } from "./contrast.mjs";
import { iconNames, iconCallSites, strayIconSvgs } from "../../vscode/scripts/icon-names.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(__dirname, "..");
const repo = path.join(root, "..", "..");

let failures = 0;
const fail = (msg) => {
  console.error("FAIL " + msg);
  failures++;
};

// 1. Bundle parses.
const bundle = path.join(root, "static", "web.bundle.js");
if (!fs.existsSync(bundle)) {
  fail("static/web.bundle.js is missing — run node ui/web/scripts/bundle-web.mjs");
} else {
  try {
    execFileSync(process.execPath, ["--check", bundle], { stdio: "pipe" });
    console.log("ok   static/web.bundle.js parses");
  } catch (e) {
    fail(`static/web.bundle.js does not parse:\n${e.stderr?.toString() || e.message}`);
  }

  // 2. Bundle matches its sources.
  // Compare with line endings normalised: on Windows the file is checked out
  // CRLF and the bundler writes LF, which is not staleness.
  const eol = (s) => s.replace(/\r\n/g, "\n");
  const before = eol(fs.readFileSync(bundle, "utf8"));
  execFileSync(process.execPath, [path.join(__dirname, "bundle-web.mjs")], { stdio: "pipe" });
  const after = eol(fs.readFileSync(bundle, "utf8"));
  if (before !== after) {
    fail("static/web.bundle.js was stale — it has now been regenerated, commit it");
  } else {
    console.log("ok   static/web.bundle.js is current");
  }
}

// 3. Every id the fragments look up exists in the page.
{
  const html = fs.readFileSync(path.join(root, "static", "index.html"), "utf8");
  const present = new Set();
  for (const m of html.matchAll(/\bid="([^"]+)"/g)) {
    present.add(m[1]);
  }

  const wanted = new Set();
  // Ids the fragments inject themselves (e.g. 06-composer.js writes
  // `<button id="fast-toggle">` and looks it up two lines later) are not the
  // page's job to provide, so they are excused rather than reported.
  const injected = new Set();
  const dirs = [
    path.join(repo, "ui", "vscode", "media", "chat-src"),
    path.join(root, "src"),
  ];
  for (const dir of dirs) {
    for (const name of fs.readdirSync(dir).filter((n) => n.endsWith(".js"))) {
      const src = fs.readFileSync(path.join(dir, name), "utf8");
      for (const m of src.matchAll(/getElementById\(\s*"([^"]+)"\s*\)/g)) {
        wanted.add(m[1]);
      }
      for (const m of src.matchAll(/\bid=\\?["']([^"'\\]+)\\?["']/g)) {
        injected.add(m[1]);
      }
    }
  }

  const missing = [...wanted]
    .filter((id) => !present.has(id) && !injected.has(id))
    .sort();
  if (missing.length > 0) {
    fail(
      `index.html is missing ${missing.length} element id(s) the renderer looks up ` +
        `(each one silently disables a feature): ${missing.join(", ")}`
    );
  } else {
    console.log(`ok   index.html carries all ${wanted.size} looked-up ids`);
  }
}

// 3b. The page links every stylesheet of ui/web/css, and only what is there.
//
// The bundler copies the whole directory, so a file nobody linked would ship
// and style nothing, with no error anywhere.
{
  const html = fs.readFileSync(path.join(root, "static", "index.html"), "utf8");
  const linked = [...html.matchAll(/<link rel="stylesheet" href="([^"]+)"/g)].map((m) => m[1]);
  const gone = linked.filter((href) => !fs.existsSync(path.join(root, "static", href)));
  const unlinked = fs
    .readdirSync(path.join(root, "css"))
    .map((name) => "css/" + name)
    .filter((href) => !linked.includes(href));
  if (gone.length > 0) fail(`index.html links stylesheets that are not built: ${gone.join(", ")}`);
  if (unlinked.length > 0) fail(`index.html does not link ${unlinked.join(", ")}`);
  if (gone.length + unlinked.length === 0) {
    console.log(`ok   index.html links all ${linked.length} stylesheets`);
  }
}

// 4. No fragment redeclares another's top-level name.
//
// Every fragment is concatenated into ONE function scope, so two files
// declaring the same name is not a clash the engine reports — the later one
// silently replaces the earlier. That has bitten twice: a duplicate const
// threw at load (caught by check 1), and a duplicate `function
// renderSessionTabs` replaced the renderer's with the adapter's, which turned
// one message into an endless loop and painted nothing. Neither parsing nor
// the id check can see it.
//
// Top level inside the IIFE is exactly one indent, which every fragment
// follows; anything deeper is a real nested scope and is left alone. The
// bundle is what gets read, not the sources, because the bundler deliberately
// drops one line on the way in — 01-dom-state.js's `host = acquireVsCodeApi()`,
// which 00-web-prelude.js replaces — and that is not a clash. Sources are read
// only to say which file each surviving duplicate came from.
if (fs.existsSync(bundle)) {
  const topLevel = / {2}(?:async )?(?:function\*? |const |let |class )([A-Za-z_$][\w$]*)/;
  const counts = new Map();
  for (const line of fs.readFileSync(bundle, "utf8").split(/\r?\n/)) {
    const m = topLevel.exec(line);
    if (m && line.startsWith("  " + line.trim().slice(0, 1))) {
      counts.set(m[1], (counts.get(m[1]) || 0) + 1);
    }
  }
  const duplicated = [...counts.entries()].filter(([, n]) => n > 1).map(([id]) => id);

  /** @type {Map<string, string[]>} */
  const declaredIn = new Map();
  const dirs = [
    path.join(repo, "ui", "vscode", "media", "chat-src"),
    path.join(root, "src"),
    sharedDir,
  ];
  for (const dir of dirs) {
    for (const name of fs.readdirSync(dir).filter((n) => n.endsWith(".js"))) {
      const src = dir === sharedDir ? sharedSource(name) : fs.readFileSync(path.join(dir, name), "utf8");
      for (const id of duplicated) {
        const re = new RegExp(`^ {2}(?:async )?(?:function\\*? |const |let |class )${id}\\b`, "m");
        if (re.test(src)) {
          declaredIn.set(id, (declaredIn.get(id) || []).concat(name));
        }
      }
    }
  }

  if (duplicated.length > 0) {
    const where = duplicated
      .map((id) => `${id} (${(declaredIn.get(id) || ["?"]).join(", ")})`)
      .sort();
    fail(
      `${duplicated.length} name(s) are declared at the top level of more than one ` +
        `fragment; they share one scope, so the last one silently wins: ${where.join("; ")}`
    );
  } else {
    console.log(`ok   ${counts.size} top-level names, each declared once`);
  }
}

// 5. The settings page, which is its own document and its own bundle.
{
  const settingsBundle = path.join(root, "static", "settings.bundle.js");
  if (!fs.existsSync(settingsBundle)) {
    fail("static/settings.bundle.js is missing — run node ui/web/scripts/bundle-settings-web.mjs");
  } else {
    try {
      execFileSync(process.execPath, ["--check", settingsBundle], { stdio: "pipe" });
    } catch (e) {
      fail(`static/settings.bundle.js does not parse:\n${e.stderr?.toString() || e.message}`);
    }
    const eol = (s) => s.replace(/\r\n/g, "\n");
    const page = path.join(root, "static", "settings.html");
    const theme = path.join(root, "static", "settings-theme.css");
    const generated = [settingsBundle, page, theme];
    const before = generated.map((f) => (fs.existsSync(f) ? eol(fs.readFileSync(f, "utf8")) : ""));
    execFileSync(process.execPath, [path.join(__dirname, "bundle-settings-web.mjs")], {
      stdio: "pipe",
    });
    const after = generated.map((f) => eol(fs.readFileSync(f, "utf8")));
    if (before.some((s, i) => s !== after[i])) {
      fail("the settings page was stale — it has now been regenerated, commit it");
    } else {
      console.log("ok   static/settings.html and its bundle parse and are current");
    }

    // Its markup comes from ui/vscode/media/settings-body.html, which the VS
    // Code panel reads too — so a missing id here means the shared file and the
    // fragments have drifted, in both hosts at once.
    const html = fs.readFileSync(page, "utf8");
    const present = new Set([...html.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
    const wanted = new Set();
    const injected = new Set();
    const dir = path.join(repo, "ui", "vscode", "media", "settings-src");
    for (const name of fs.readdirSync(dir).filter((n) => n.endsWith(".js"))) {
      const s = fs.readFileSync(path.join(dir, name), "utf8");
      for (const m of s.matchAll(/getElementById\(\s*"([^"]+)"\s*\)/g)) wanted.add(m[1]);
      for (const m of s.matchAll(/\bel\(\s*"([^"]+)"\s*\)/g)) wanted.add(m[1]);
      for (const m of s.matchAll(/\b(?:input|area)\(\s*"([^"]+)"\s*\)/g)) wanted.add(m[1]);
      for (const m of s.matchAll(/\bid=\\?["']([^"'\\]+)\\?["']/g)) injected.add(m[1]);
    }
    const missing = [...wanted].filter((id) => !present.has(id) && !injected.has(id)).sort();
    if (missing.length > 0) {
      fail(
        `settings.html is missing ${missing.length} element id(s) the panel looks up: ${missing.join(", ")}`
      );
    } else {
      console.log(`ok   settings.html carries all ${wanted.size} looked-up ids`);
    }
  }
}

// 6. Every data-i18n key on the generated pages exists in the catalogue.
//
// Same reason as in ui/vscode/scripts/check-webview.mjs: a mistyped key is not
// an error, it is a screen that reads "start.clone" where it should say
// "Clone". Last, because it reads the pages the checks above have just
// regenerated — including the Appearance section bundle-settings-web.mjs
// injects, which exists in no source file.
{
  const known = catalogueKeys(path.join(repo, "ui", "vscode", "media"));
  if (known.size === 0) {
    fail("no keys could be read out of ui/vscode/media/i18n.js");
  }
  const pages = [
    path.join(root, "static", "index.html"),
    path.join(root, "static", "settings.html"),
  ].filter((f) => fs.existsSync(f));
  let used = 0;
  const missing = [];
  for (const file of pages) {
    for (const { key, line } of markupKeys(file)) {
      used++;
      if (!known.has(key)) {
        missing.push(`${path.relative(root, file)}:${line} ${key}`);
      }
    }
  }
  if (missing.length > 0) {
    fail(
      `${missing.length} data-i18n key(s) are not in ui/vscode/media/i18n.js — each one renders ` +
        `as the key itself: ${missing.join(", ")}`
    );
  } else {
    console.log(`ok   ${used} data-i18n keys on the pages, all in the catalogue`);
  }
}

// 7. The icon set, on this side of the fence.
//
// Same two silent failures as the webview check: a name the set does not know
// draws nothing, and an <svg> written by hand only reads as wrong beside its
// neighbours. The page checked here is the GENERATED one, so a drawing that
// slipped into index.src.html is caught where it is actually served.
{
  const mediaDir = path.join(repo, "ui", "vscode", "media");
  const known = iconNames(mediaDir);
  const srcFiles = fs
    .readdirSync(path.join(root, "src"))
    .filter((n) => n.endsWith(".js"))
    .map((n) => path.join(root, "src", n))
    .concat([path.join(root, "src", "settings", "frame.js")].filter((f) => fs.existsSync(f)));
  let used = 0;
  const unknown = [];
  for (const file of srcFiles) {
    for (const { name, line } of iconCallSites(file)) {
      used++;
      if (!known.has(name)) unknown.push(`${path.relative(root, file)}:${line} ${name}`);
    }
  }
  if (unknown.length > 0) {
    fail(
      `${unknown.length} icon name(s) are not in media/icons.js — each one renders as ` +
        `nothing at all: ${unknown.join(", ")}`
    );
  } else {
    console.log(`ok   ${used} icon names in the web sources, all in the set (${known.size} icons)`);
  }

  const page = path.join(root, "static", "index.html");
  const stray = strayIconSvgs(page);
  if (stray.length > 0) {
    fail(
      `${stray.length} hand-drawn <svg> in the served page — fix them in index.src.html ` +
        `and use a media/icons.js drawing at stroke 1.75 on the 24 grid: ` +
        stray.map((x) => `index.html:${x.line}`).join(", ")
    );
  } else {
    console.log("ok   every <svg> on the served page is one of the set's");
  }
}

// 8. Every CSS variable a page reads is declared by something that page loads.
//
// A read of a name nobody declares is not an error: CSS quietly takes the
// fallback, or nothing, and a canvas takes the colour written beside the call.
// So a renamed or mistyped variable shows only as a wrong colour, on whichever
// screen happens to use it. There are four pages, and each is held against its
// own files: a name declared only in the web's theme is undeclared in VS Code.
// The --vscode-* names are the editor's to declare, not ours.
{
  const media = path.join(repo, "ui", "vscode", "media");
  const built = path.join(root, "static");
  const webPage = (page, bundleName) => {
    const html = fs.readFileSync(path.join(built, page), "utf8");
    const sheets = [...html.matchAll(/<link rel="stylesheet" href="([^"]+)"/g)].map((m) => path.join(built, m[1]));
    // xterm.css is copied into static by hand, not built; a link to a missing
    // file is check 3b's to report.
    return { sheets: sheets.filter((f) => fs.existsSync(f)), scripts: [path.join(built, bundleName)] };
  };
  const pages = {
    "the web page": webPage("index.html", "web.bundle.js"),
    "the web settings page": webPage("settings.html", "settings.bundle.js"),
    "the VS Code chat panel": {
      sheets: [path.join(media, "tokens.css"), path.join(media, "chat.css")],
      scripts: [path.join(media, "chat.bundle.js")],
    },
    "the VS Code settings panel": {
      sheets: [path.join(media, "tokens.css"), path.join(media, "settings.css")],
      scripts: [path.join(media, "settings.bundle.js")],
    },
  };
  let clean = true;
  for (const [page, { sheets, scripts }] of Object.entries(pages)) {
    const declared = new Set();
    const read = new Set();
    const reads = (text) => {
      for (const m of text.matchAll(/var\(\s*(--[\w-]+)/g)) read.add(m[1]);
    };
    for (const file of sheets) {
      const css = fs.readFileSync(file, "utf8").replace(/\/\*[\s\S]*?\*\//g, " ");
      for (const m of css.matchAll(/(?<=[{;\s])(--[\w-]+)\s*:/g)) declared.add(m[1]);
      reads(css);
    }
    for (const js of scripts.map((f) => fs.readFileSync(f, "utf8"))) {
      reads(js);
      // A script names a variable as a whole string: to set it, which declares
      // it, or to read it, through getPropertyValue or a helper or a table.
      const set = /setProperty\(\s*["'`](--[\w-]+)["'`]/g;
      for (const m of js.matchAll(set)) declared.add(m[1]);
      for (const m of js.replace(set, "").matchAll(/["'`](--[A-Za-z][\w-]*)["'`]/g)) read.add(m[1]);
    }
    const unknown = [...read].filter((n) => !declared.has(n) && !n.startsWith("--vscode-")).sort();
    if (unknown.length > 0) {
      clean = false;
      fail(`${page} reads ${unknown.length} CSS variable(s) nothing it loads declares: ${unknown.join(", ")}`);
    }
  }
  if (clean) console.log("ok   every CSS variable the four pages read is declared");
}

// 9. The tokens: readable, one light palette, plain where a script reads them.
//
// media/tokens.css is where every page takes its colours. A grey that reads on
// the page's ground can fall short on the row under the pointer, so each pair
// the client really draws is measured, in both themes.
{
  const media = path.join(repo, "ui", "vscode", "media");
  const themes = themeBlocks(path.join(media, "tokens.css"));
  const { system, ...measured } = themes;
  let clean = true;
  for (const [theme, colours] of Object.entries(measured)) {
    for (const [front, ground, least] of PAIRS) {
      const got = contrast(colours["--" + front], colours["--" + ground]);
      if (got < least) {
        clean = false;
        fail(`tokens.css, ${theme}: --${front} on --${ground} is ${got.toFixed(2)}:1, at least ${least}:1 is needed`);
      }
    }
  }
  const differs = [...new Set([...Object.keys(system), ...Object.keys(themes.light)])].filter(
    (n) => system[n] !== themes.light[n]
  );
  if (differs.length > 0) {
    clean = false;
    fail(`tokens.css: the system's light palette and the pinned one differ in ${differs.join(", ")}`);
  }

  // getPropertyValue gives a mix back as it is written, and neither a canvas
  // nor the browser's tools (ui/desktop/devtools-paint.js) can read that. The
  // old names stand for a role, in chat.css; the role must be a plain colour.
  const roles = new Map();
  const chat = fs.readFileSync(path.join(media, "chat.css"), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  for (const m of chat.matchAll(/(--[\w-]+):\s*var\((--[\w-]+)\);/g)) roles.set(m[1], m[2]);
  const readers = ["65-browser-panel.js", "69-graph-check.js", "70-graph.js", "78-workspace.js"];
  for (const file of readers) {
    const js = fs.readFileSync(path.join(root, "src", file), "utf8");
    for (const m of js.matchAll(/"(--[\w-]+)"/g)) {
      if (m[1] === "--mono") continue; // a face, not a colour
      const role = roles.get(m[1]) || m[1];
      for (const [theme, colours] of Object.entries(measured)) {
        if (!/^#[0-9a-f]{6}$/i.test(colours[role] || "")) {
          clean = false;
          fail(`${file} reads ${m[1]}, which is not a plain colour in ${theme}: ${colours[role] || "not in tokens.css"}`);
        }
      }
    }
  }
  if (clean) console.log(`ok   ${PAIRS.length} pairs of text and ground are readable in both themes`);
}

// 10. Two faces, both bundled. A face named in one sheet and nowhere shipped
// is a different letter on every machine, so the sheets ask for --sans and
// --mono and tokens.css alone says what they are.
{
  const media = path.join(repo, "ui", "vscode", "media");
  const tokens = fs.readFileSync(path.join(media, "tokens.css"), "utf8");
  let clean = true;
  const faces = [...tokens.matchAll(/url\("(fonts\/[^"]+)"\)/g)].map((m) => m[1]);
  for (const face of faces) {
    for (const dir of [media, path.join(root, "static")]) {
      if (!fs.existsSync(path.join(dir, face))) {
        clean = false;
        fail(`tokens.css names ${face}, which is not in ${path.relative(repo, dir)}`);
      }
    }
  }
  for (const [name, face] of [["--sans", "Geist Variable"], ["--mono", "Geist Mono"]]) {
    const value = (tokens.match(new RegExp(`${name}:\\s*([^;]+);`)) || [])[1] || "";
    if (!value.startsWith(`"${face}"`) || !tokens.includes(`font-family: "${face}";`)) {
      clean = false;
      fail(`tokens.css: ${name} does not start with ${face}, or ${face} has no @font-face`);
    }
  }
  const sheets = [path.join(media, "chat.css"), path.join(media, "settings.css"), path.join(root, "rail.css"), path.join(root, "settings-theme.css")];
  for (const name of fs.readdirSync(path.join(root, "css"))) sheets.push(path.join(root, "css", name));
  for (const file of sheets) {
    const css = fs.readFileSync(file, "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
    const own = css.match(/\b(?:monospace|sans-serif|Consolas|Segoe UI)\b/g) || [];
    if (own.length > 0) {
      clean = false;
      fail(`${path.relative(repo, file)} names a face of its own ${own.length} time(s); use var(--sans) or var(--mono)`);
    }
  }
  if (clean) console.log(`ok   the sheets use the two bundled faces, ${faces.length} files`);
}

// The sheets the pages are drawn with, tokens.css aside.
const drawn = [
  ...["chat.css", "settings.css"].map((name) => path.join(repo, "ui", "vscode", "media", name)),
  ...["rail.css", "settings-theme.css"].map((name) => path.join(root, name)),
  ...fs.readdirSync(path.join(root, "css")).map((name) => path.join(root, "css", name)),
].map((file) => ({ name: path.relative(repo, file), css: fs.readFileSync(file, "utf8") }));

// 11. What moves once is over in a quarter of a second, the wait before it
// included. What repeats while something runs is a sign of work, not a
// movement, and is left alone.
{
  const tokens = fs.readFileSync(path.join(repo, "ui", "vscode", "media", "tokens.css"), "utf8");
  const steps = new Map([...tokens.matchAll(/(--t-[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2]]));
  const times = (text) =>
    [...text.matchAll(/(\d*\.?\d+)(ms|s)\b/g)].map((t) => Number(t[1]) * (t[2] === "s" ? 1000 : 1));
  // Rows are staggered by their number, so a row's delay belongs to the
  // movement its list declares.
  const list = (selector) => selector.replace(/:nth-(?:last-)?child\([^)]*\)/g, "");
  let clean = true;
  for (const { name, css } of drawn) {
    /** @type {Map<string, { endless: boolean, runs: number, waits: number }>} */
    const moves = new Map();
    const parts = [];
    for (const { selectors, body } of cssRules(css)) {
      const plain = body.replace(/cubic-bezier\([^)]*\)/g, "ease").replace(/var\((--t-[\w-]+)\)/g, (all, n) => steps.get(n) || all);
      for (const m of plain.matchAll(/(?:^|[;\s])(transition|animation)(-delay|-duration)?\s*:\s*([^;]+)/g)) {
        for (const selector of selectors) {
          const key = m[1] + " " + list(selector);
          if (m[2]) {
            parts.push({ key, selector, part: m[2], time: Math.max(0, ...times(m[3])) });
            continue;
          }
          for (const one of m[3].split(",")) {
            const [runs = 0, waits = 0] = times(one);
            const endless = /\binfinite\b/.test(one);
            if (!endless && runs + waits > 250.5) {
              clean = false;
              fail(`${name} moves for ${Math.round(runs + waits)} ms: ${selector}`);
            }
            const had = moves.get(key);
            if (!had || runs > had.runs) moves.set(key, { endless, runs, waits });
          }
        }
      }
    }
    for (const { key, selector, part, time } of parts) {
      const move = moves.get(key);
      if (move && move.endless) continue;
      const total = !move ? Infinity : part === "-delay" ? move.runs + time : move.waits + time;
      if (total > 250.5) {
        clean = false;
        fail(`${name} ${move ? `moves for ${Math.round(total)} ms` : "times a movement no rule here declares"}: ${selector}`);
      }
    }
  }
  if (clean) console.log("ok   nothing that moves once takes longer than 250 ms, its delay included");
}

// 12. Text is drawn as strong as section 9 measured it. An opacity on it is
// not in the measure, so each one is named in contrast.mjs with its reason.
{
  let clean = true;
  const seen = new Set();
  for (const { name, css } of drawn) {
    for (const selector of fadedSelectors(css)) {
      seen.add(selector);
      if (!Object.hasOwn(FADED, selector)) {
        clean = false;
        fail(`${name}: ${selector} is see-through; give text a colour that reads, or name it in FADED`);
      }
    }
  }
  for (const selector of Object.keys(FADED)) {
    if (!seen.has(selector)) {
      clean = false;
      fail(`contrast.mjs: FADED names ${selector}, which no sheet makes see-through`);
    }
  }
  if (clean) console.log(`ok   no text is see-through; ${seen.size} other places are, each with a reason`);
}

// 13. The chosen row of a menu is told from the row under the pointer, which
// has the same wash, by a bar. The button that opened the menu has none.
{
  const chat = cssRules(drawn[0].css);
  const bar = (selector) => chat.some((r) => r.selectors.includes(selector) && /box-shadow\s*:\s*inset 2px 0/.test(r.body));
  if (!bar(".menu-item.selected")) fail("chat.css: .menu-item.selected has no bar, so it looks like the row under the pointer");
  else if (bar(".pill.open")) fail("chat.css: .pill.open has the bar of a chosen row");
  else console.log("ok   the chosen row of a menu has a bar of its own");
}

// 14. The terminal's black and white are also its ground and its text, so
// what a program prints in them takes its colour from what it stands on.
{
  const panel = cssRules(drawn.find((sheet) => sheet.name.endsWith("panel.css")).css);
  const { dark, light } = themeBlocks(path.join(repo, "ui", "vscode", "media", "tokens.css"));
  const plain = ':not([class*="xterm-fg-"])';
  const bare = ':not([class*="xterm-bg-"])';
  // [cell, the ground it stands on, the least contrast allowed]
  const cells = [
    [".xterm-fg-0" + bare, "--card", 4.5],
    [".xterm-fg-257" + bare, "--input", 3], // inverted text, selected
    ...[7, 15, 257].flatMap((g) => [".xterm-fg-0", plain].map((f) => [`.xterm-bg-${g}${f}`, "--foreground", 3])),
    ...[".xterm-fg-7", ".xterm-fg-15", ".xterm-fg-257", plain].map((f) => [".xterm-bg-0" + f, "--term-black", 3]),
  ];
  let clean = true;
  for (const [cell, ground, least] of cells) {
    const rule = panel.find((r) => r.selectors.includes(".desk-console .xterm-rows " + cell));
    const front = rule && (rule.body.match(/(?:^|[;\s])color\s*:\s*var\((--[\w-]+)\)/) || [])[1];
    if (!front) {
      clean = false;
      fail(`panel.css gives ${cell} no colour of its own`);
      continue;
    }
    for (const [theme, colours] of Object.entries({ dark, light })) {
      const got = contrast(colours[front], colours[ground]);
      if (got < least) {
        clean = false;
        fail(`terminal, ${theme}: ${cell} is ${got.toFixed(2)}:1, at least ${least}:1 is needed`);
      }
    }
  }
  if (clean) console.log("ok   black and white in the terminal read on its ground and on each other");
}

if (failures > 0) {
  console.error(`\n${failures} check(s) failed`);
  process.exit(1);
}
console.log("\nweb checks passed");
