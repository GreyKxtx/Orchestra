// Builds the settings window as a standalone page for the web UI.
//
//   static/settings.html        the head and ui/web/src/settings/page.html
//   static/settings.bundle.js   the shared catalogue and icons, then settings/*.js
//   static/tokens.css           copied from media/ — the colours both pages share
//   static/settings-theme.css   copied from ui/web/ — this page's own sheet
//   static/provider-icons/      copied from media/
//   static/mcp-catalog.json     copied from media/ (the parent maps it)
//
// It is a separate document, loaded in an iframe by the chat page. The editor's
// settings panel is another page (media/settings-body.html, media/settings-src);
// the two share the messages they send and SettingsHost, which answers them.
//
// Run: node ui/web/scripts/bundle-settings-web.mjs   (no dependencies)

import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(__dirname, "..");
const repo = path.join(root, "..", "..");
const mediaDir = path.join(repo, "ui", "vscode", "media");
const webDir = path.join(root, "src");
const pageDir = path.join(webDir, "settings");
const outDir = path.join(root, "static");

/** Every pages-*.js is a page; list.js, last, says which are shown and where. */
const pageFiles = fs.readdirSync(pageDir).filter((n) => /^pages-.*\.js$/.test(n)).sort();

const order = [
  // The same catalogue and icons the chat page reads.
  [mediaDir, "i18n.js"],
  [mediaDir, "icons.js"],
  [webDir, "05-prefs.js"],
  [pageDir, "frame.js"],
  [path.join(mediaDir, "settings-src"), "01c-provider-logos.js"],
  [pageDir, "controls.js"],
  [pageDir, "shell.js"],
  ...pageFiles.map((n) => [pageDir, n]),
  [pageDir, "list.js"],
];

for (const [dir, name] of order) {
  const p = path.join(dir, name);
  if (!fs.existsSync(p)) {
    console.error("missing fragment:", path.relative(repo, p));
    process.exit(1);
  }
}

fs.mkdirSync(outDir, { recursive: true });

// ---- the script ---------------------------------------------------------

const banner =
  "/* AUTO-GENERATED — do not edit. Sources: ui/web/src/settings/*  →  " +
  "node ui/web/scripts/bundle-settings-web.mjs */\n";
const out =
  banner +
  "(function () {\n" +
  order.map(([dir, name]) => fs.readFileSync(path.join(dir, name), "utf8").replace(/\s+$/, "")).join("\n") +
  "\n})();\n";
fs.writeFileSync(path.join(outDir, "settings.bundle.js"), out);

// ---- the page -----------------------------------------------------------

const body = fs
  .readFileSync(path.join(pageDir, "page.html"), "utf8")
  .replace(/^<!--[\s\S]*?-->\s*/, "")
  .trimEnd();

const page = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <link rel="stylesheet" href="tokens.css" />
  <link rel="stylesheet" href="settings-theme.css" />
  <title>Orchestra Settings</title>
  <!-- Stamped before the first paint, as the chat page does, or the panel
       flashes the other theme on every open. A file, not an inline block: the
       page is served under a CSP with script-src 'self'. -->
  <script src="ui-state.js"></script>
  <script src="theme-boot.js"></script>
</head>
<body>
${body}
  <script src="settings.bundle.js"></script>
</body>
</html>
`;
fs.writeFileSync(path.join(outDir, "settings.html"), page);

// ---- the assets ---------------------------------------------------------

fs.copyFileSync(path.join(mediaDir, "tokens.css"), path.join(outDir, "tokens.css"));
fs.copyFileSync(path.join(root, "settings-theme.css"), path.join(outDir, "settings-theme.css"));
// The head above loads it; bundle-web.mjs copies it too, so either bundler run
// on its own still produces a page that can boot.
fs.copyFileSync(path.join(root, "theme-boot.js"), path.join(outDir, "theme-boot.js"));

const catalog = path.join(mediaDir, "mcp-catalog.json");
if (fs.existsSync(catalog)) {
  fs.copyFileSync(catalog, path.join(outDir, "mcp-catalog.json"));
}

const icons = path.join(mediaDir, "provider-icons");
if (fs.existsSync(icons)) {
  const dest = path.join(outDir, "provider-icons");
  fs.mkdirSync(dest, { recursive: true });
  for (const name of fs.readdirSync(icons)) {
    const from = path.join(icons, name);
    if (fs.statSync(from).isFile()) {
      fs.copyFileSync(from, path.join(dest, name));
    }
  }
}

console.log(
  "bundled static/settings.html + settings.bundle.js (" + out.split("\n").length + " lines of JS)"
);
