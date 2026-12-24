// Builds the settings panel as a standalone page for the web UI.
//
//   static/settings.html        the shell + the markup both hosts share
//   static/settings.bundle.js   web prelude + ui/vscode/media/settings-src/*
//   static/tokens.css           copied from media/ — the colours both pages share
//   static/settings.css         copied from media/
//   static/settings-theme.css   copied from ui/web/ — the web's own look
//   static/provider-icons/      copied from media/
//   static/mcp-catalog.json     copied from media/ (the parent maps it)
//
// It is a separate document, loaded in an iframe by the chat page, because
// settings.css and chat.css style the same class and token names each their
// own way. See ui/web/src/settings-frame.js for the rest of the why.
//
// Run: node ui/web/scripts/bundle-settings-web.mjs   (no dependencies)

import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(__dirname, "..");
const repo = path.join(root, "..", "..");
const mediaDir = path.join(repo, "ui", "vscode", "media");
const srcDir = path.join(mediaDir, "settings-src");
const webDir = path.join(root, "src");
const outDir = path.join(root, "static");

/** The fragment order settings.bundle.js uses, with the web prelude first. */
const frameDir = path.join(webDir, "settings");
const order = [
  [srcDir, "00-header.txt"],
  // The same catalogue the chat page reads; see ui/vscode/scripts/bundle-settings.mjs.
  [mediaDir, "i18n.js"],
  [mediaDir, "icons.js"],
  [webDir, "05-prefs.js"],
  [frameDir, "frame.js"],
  [srcDir, "01-core.js"],
  [srcDir, "01b-provider-ui.js"],
  [srcDir, "01c-provider-logos.js"],
  [srcDir, "02-models.js"],
  [srcDir, "03-orchestra.js"],
  [srcDir, "04-agents-mcp.js"],
  [srcDir, "05-state.js"],
  [srcDir, "99-footer.txt"],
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
  "/* AUTO-GENERATED — do not edit. Sources: ui/vscode/media/settings-src/* + " +
  "ui/web/src/settings/frame.js  →  node ui/web/scripts/bundle-settings-web.mjs */\n";
let out =
  banner + order.map(([dir, name]) => fs.readFileSync(path.join(dir, name), "utf8").replace(/\s+$/, "")).join("\n") + "\n";

// 01-core.js binds `vscode` to acquireVsCodeApi(); the web prelude has already
// defined its own above it, so strip that one line. Fail loudly if it moves —
// two bindings in one scope is a SyntaxError, and silently shipping one that
// calls a function no browser has is worse.
{
  const stripped = out.replace(
    /^\s*const vscode = acquireVsCodeApi\(\);[ \t]*$/m,
    "  /* vscode is supplied by ui/web/src/settings-frame.js */"
  );
  if (stripped === out) {
    console.error("could not strip acquireVsCodeApi() binding — 01-core.js changed shape");
    process.exit(1);
  }
  out = stripped;
}
// Comments stripped first: the prelude explains itself by naming the function,
// and a mention is not a call. No browser defines it, so a surviving call would
// throw on load with the panel already on screen.
{
  const code = out.replace(/\/\*[\s\S]*?\*\//g, "").replace(/^\s*\/\/.*$/gm, "");
  if (/acquireVsCodeApi\s*\(/.test(code)) {
    console.error("acquireVsCodeApi is still called in the settings bundle");
    process.exit(1);
  }
}

fs.writeFileSync(path.join(outDir, "settings.bundle.js"), out);

// ---- the page -----------------------------------------------------------

const bodyFile = path.join(mediaDir, "settings-body.html");
const body = fs
  .readFileSync(bodyFile, "utf8")
  .replace(/^<!--[\s\S]*?-->\s*/, "")
  .trimEnd();

// Web-only: the theme is the page's, not the editor's, so the panel grows an
// Appearance section the VS Code build has no use for. The nav click handler in
// 01-core.js is generic over [data-section], so the tab works with no new JS;
// only the three choices need a handler, and they get one here.
const appearanceNav =
  '          <button type="button" class="nav-item" data-section="appearance">' +
  '<span class="nav-ico"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.17" ' +
  'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<circle cx="8" cy="8" r="5.5"/><path d="M8 2.5v11"/><path d="M8 2.5a5.5 5.5 0 010 11" fill="currentColor" ' +
  'stroke="none"/></svg></span><span data-i18n="set.nav.appearance">Appearance</span></button>\n';

const appearancePanel = `
      <section id="sec-appearance" class="panel">
        <h1 data-i18n="set.nav.appearance">Appearance</h1>
        <p class="sub" data-i18n="set.appear.sub">How this page looks. Remembered on this computer.</p>
        <div class="theme-choices" role="radiogroup" data-i18n-aria-label="set.appear.theme_aria" aria-label="Theme">
          <button type="button" class="theme-choice" data-theme-choice="system" role="radio" aria-checked="true">
            <span class="theme-choice-name" data-i18n="set.appear.system">Follow the system</span>
            <span class="theme-choice-hint" data-i18n="set.appear.system_hint">Whatever your OS is set to</span>
          </button>
          <button type="button" class="theme-choice" data-theme-choice="light" role="radio" aria-checked="false">
            <span class="theme-choice-name" data-i18n="set.appear.light">Light</span>
            <span class="theme-choice-hint" data-i18n="set.appear.light_hint">Always the light palette</span>
          </button>
          <button type="button" class="theme-choice" data-theme-choice="dark" role="radio" aria-checked="false">
            <span class="theme-choice-name" data-i18n="set.appear.dark">Dark</span>
            <span class="theme-choice-hint" data-i18n="set.appear.dark_hint">Always the dark palette</span>
          </button>
        </div>
        <div class="section-divider"></div>
        <h2 data-i18n="set.appear.scale">Interface scale</h2>
        <p class="sub" data-i18n="set.appear.scale_sub">How large everything is drawn. The automatic setting reads the window's
        width, which cannot know your monitor's physical size — set it yourself if the guess
        is wrong for your screen.</p>
        <div class="scale-choices" role="radiogroup" data-i18n-aria-label="set.appear.scale" aria-label="Interface scale">
          <button type="button" class="scale-choice" data-scale-choice="auto" role="radio" aria-checked="true" data-i18n="set.appear.auto">Automatic</button>
          <button type="button" class="scale-choice" data-scale-choice="100" role="radio" aria-checked="false">100%</button>
          <button type="button" class="scale-choice" data-scale-choice="110" role="radio" aria-checked="false">110%</button>
          <button type="button" class="scale-choice" data-scale-choice="125" role="radio" aria-checked="false">125%</button>
          <button type="button" class="scale-choice" data-scale-choice="150" role="radio" aria-checked="false">150%</button>
          <button type="button" class="scale-choice" data-scale-choice="175" role="radio" aria-checked="false">175%</button>
          <button type="button" class="scale-choice" data-scale-choice="200" role="radio" aria-checked="false">200%</button>
        </div>
      </section>
`;

const navAnchor = '          <button type="button" class="nav-item" data-section="tools">';
if (!body.includes(navAnchor)) {
  console.error("settings-body.html changed shape — the Tools nav item was not found");
  process.exit(1);
}
let pageBody = body.replace(navAnchor, appearanceNav + navAnchor);

// Web-only: this host has several workspaces open at once, and every screen
// in this panel writes to the open one's own .orchestra.yml. The VS Code panel
// belongs to one window and one folder, so it says nothing.
const workspaceHead =
  '        <div class="nav-workspace">\n' +
  '          <span class="nav-workspace-label" data-i18n="set.workspace">Workspace</span>\n' +
  '          <span id="navWorkspaceName" class="nav-workspace-name">—</span>\n' +
  "        </div>\n";
const shellAnchor = '        <div class="nav-items">';
if (!pageBody.includes(shellAnchor)) {
  console.error("settings-body.html changed shape — the nav items container was not found");
  process.exit(1);
}
pageBody = pageBody.replace(shellAnchor, workspaceHead + shellAnchor);

const mainClose = "    </main>";
if (!pageBody.includes(mainClose)) {
  console.error("settings-body.html changed shape — the end of <main> was not found");
  process.exit(1);
}
pageBody = pageBody.replace(mainClose, appearancePanel + mainClose);

const page = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <link rel="stylesheet" href="tokens.css" />
  <link rel="stylesheet" href="settings.css" />
  <!-- After settings.css on purpose: it restyles the panel into this app's
       shell. See the file. -->
  <link rel="stylesheet" href="settings-theme.css" />
  <title>Orchestra Settings</title>
  <!-- Stamped before the first paint, as the chat page does, or the panel
       flashes the other theme on every open. A file, not an inline block: the
       page is served under a CSP with script-src 'self'. -->
  <script src="ui-state.js"></script>
  <script src="theme-boot.js"></script>
</head>
<body>
  ${pageBody}
  <script src="settings.bundle.js"></script>
</body>
</html>
`;
fs.writeFileSync(path.join(outDir, "settings.html"), page);

// ---- the assets ---------------------------------------------------------

// The stylesheet, copied as it is, and the web's own look beside it. Nothing
// is written back into media/settings.css: the VS Code panel follows the
// editor's theme and keeps the webview's chrome, while this host dresses the
// same markup as the rest of the app. See ui/web/settings-theme.css.
fs.copyFileSync(path.join(mediaDir, "tokens.css"), path.join(outDir, "tokens.css"));
fs.copyFileSync(path.join(mediaDir, "settings.css"), path.join(outDir, "settings.css"));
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
