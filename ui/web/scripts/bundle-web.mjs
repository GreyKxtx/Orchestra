// Builds ui/web/static from the shared VS Code renderer fragments plus the web's
// own host and adapter fragments.
//
// The shared fragments are read from ui/vscode/media/chat-src, and the host's
// share of the work from ui/vscode/src/shared — not copied.
// `vsce package` packages only ui/vscode/, so a fragment moved out of that
// directory would be missing from the .vsix; reading in place keeps one copy,
// which makes drift impossible rather than merely detectable.

import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";
import { sharedDir as hostDir, sharedSource } from "../../vscode/scripts/shared-source.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(__dirname, "..");
const repo = path.join(root, "..", "..");
const sharedDir = path.join(repo, "ui", "vscode", "media", "chat-src");
const mediaDir = path.join(repo, "ui", "vscode", "media");
const settingsDir = path.join(mediaDir, "settings-src");
const webDir = path.join(root, "src");
const outDir = path.join(root, "static");

// Order mirrors ui/vscode/scripts/bundle-chat.mjs, with the web's host and
// adapter fragments wrapped around the shared renderer.
const order = [
  [sharedDir, "00-header.txt"],
  [mediaDir, "i18n.js"],
  [mediaDir, "icons.js"],
  [webDir, "00-web-prelude.js"],
  [webDir, "01-wire.generated.js"],
  [webDir, "04-ui-kit.js"],
  [webDir, "05-prefs.js"],
  [webDir, "06-mark.js"],
  [hostDir, "streamSanitize.js"],
  [hostDir, "turnRecord.js"],
  [hostDir, "coreEvents.js"],
  [hostDir, "savedChat.js"],
  [hostDir, "mcpCatalog.js"],
  [hostDir, "coreSettings.js"],
  [hostDir, "settingsHost.js"],
  [sharedDir, "01-dom-state.js"],
  [sharedDir, "02-util.js"],
  [sharedDir, "03-markdown.js"],
  [sharedDir, "04-diff-tools.js"],
  [sharedDir, "05a-subagents-turn.js"],
  [sharedDir, "05b-overlays.js"],
  [sharedDir, "05c-busy-palette.js"],
  [sharedDir, "05d-tools.js"],
  [sharedDir, "05e-messages.js"],
  [sharedDir, "05f-trajectory.js"],
  [sharedDir, "06-composer.js"],
  [sharedDir, "07-events.js"],
  [webDir, "08-replay.js"],
  [webDir, "10-adapter-session.js"],
  [webDir, "20-adapter-events.js"],
  [webDir, "30-adapter-asks.js"],
  [webDir, "40-projects.js"],
  [webDir, "40-chat-actions.js"],
  [webDir, "41-projects-rail.js"],
  [webDir, "42-projects-chrome.js"],
  [webDir, "43-start-screen.js"],
  // Before the panel, which names the keys on its buttons as it is built.
  [webDir, "83-keys.js"],
  [webDir, "44-panel-motion.js"],
  [webDir, "44-panel-cover.js"],
  [webDir, "44-panel-views.js"],
  [webDir, "44-panel-keys.js"],
  [webDir, "44-panel.js"],
  [webDir, "45-account.js"],
  [webDir, "46-chat-views.js"],
  [webDir, "50-settings.js"],
  [settingsDir, "01c-provider-logos.js"],
  [webDir, "60-composer.js"],
  [webDir, "61-chat-model.js"],
  [webDir, "61-model-menu.js"],
  [webDir, "62-send-queue.js"],
  [webDir, "63-stage-parts.js"],
  [webDir, "63-commit.js"],
  [webDir, "63-stages.js"],
  [webDir, "63-composer-menus.js"],
  [webDir, "65-browser-panel.js"],
  [webDir, "66-browser-settings.js"],
  [webDir, "67-chat-access.js"],
  [webDir, "68-app-settings.js"],
  // Before 70, which registers the map's tab as it loads: one remembered as
  // open is mounted at once.
  [webDir, "71-map-model.js"],
  [webDir, "72-map-view.js"],
  [webDir, "73-map-under.js"],
  [webDir, "74-map-line.js"],
  [webDir, "74-map-turn.js"],
  [webDir, "69-graph-check.js"],
  [webDir, "70-graph.js"],
  [webDir, "75-turn-rail.js"],
  [webDir, "76-path-tree.js"],
  [webDir, "77-diff-view.js"],
  [webDir, "78-workspace.js"],
  [webDir, "79-git.js"],
  [webDir, "79-changes.js"],
  [webDir, "80-workspace-files.js"],
  [webDir, "81-search.js"],
  [webDir, "82-notify.js"],
  [sharedDir, "99-footer.txt"],
];

for (const [dir, name] of order) {
  const p = path.join(dir, name);
  if (!fs.existsSync(p)) {
    console.error("missing fragment:", path.relative(repo, p));
    process.exit(1);
  }
}

fs.mkdirSync(outDir, { recursive: true });

const banner =
  "/* AUTO-GENERATED — do not edit. Sources: ui/vscode/media/chat-src/* + ui/vscode/src/shared/* + ui/web/src/*  →  node ui/web/scripts/bundle-web.mjs */\n";
const parts = order.map(([dir, name]) =>
  (dir === hostDir ? sharedSource(name) : fs.readFileSync(path.join(dir, name), "utf8")).replace(/\s+$/, "")
);
let out = banner + parts.join("\n") + "\n";

// 01-dom-state.js binds `host` to acquireVsCodeApi(); the web prelude has
// already defined its own `host` above it, so strip that one line.
{
  const stripped = out.replace(
    /^\s*const host = acquireVsCodeApi\(\);[ \t]*$/m,
    "  /* host is supplied by ui/web/src/00-web-prelude.js */"
  );
  if (stripped === out) {
    console.error("could not strip acquireVsCodeApi() binding — 01-dom-state.js changed shape");
    process.exit(1);
  }
  out = stripped;
}

// 07-events.js translates the page as it is evaluated, in the environment's
// language; this host already knows the saved one (theme-boot.js), and saying
// it later would show the other language first. The VS Code bundle keeps "".
{
  const boot = 'setUiLang("");';
  if (out.split(boot).length !== 2) {
    console.error("could not stamp the saved language — 07-events.js changed shape");
    process.exit(1);
  }
  out = out.replace(boot, "setUiLang(window.__ORCH_LANG);");
}

fs.writeFileSync(path.join(outDir, "web.bundle.js"), out);

// Static assets: the page, the stylesheet (portable as-is — chat.css has zero
// --vscode-* references) and the logo.
fs.copyFileSync(path.join(root, "index.src.html"), path.join(outDir, "index.html"));
// The colours, sizes and faces every page is drawn with; linked first.
fs.copyFileSync(path.join(repo, "ui", "vscode", "media", "tokens.css"), path.join(outDir, "tokens.css"));
fs.copyFileSync(path.join(repo, "ui", "vscode", "media", "chat.css"), path.join(outDir, "chat.css"));
fs.copyFileSync(path.join(repo, "ui", "vscode", "media", "logo.png"), path.join(outDir, "logo.png"));
fs.copyFileSync(path.join(root, "rail.css"), path.join(outDir, "rail.css"));
// The parts' own stylesheets. The directory is emptied first: a file dropped
// from the sources must not go on being embedded.
{
  const cssSrc = path.join(root, "css");
  const cssOut = path.join(outDir, "css");
  fs.rmSync(cssOut, { recursive: true, force: true });
  fs.mkdirSync(cssOut, { recursive: true });
  for (const name of fs.readdirSync(cssSrc)) {
    fs.copyFileSync(path.join(cssSrc, name), path.join(cssOut, name));
  }
}
// Both pages load this one before anything else; see the file for why it is
// not inline. Copied by this bundler and by bundle-settings-web.mjs, so either
// one run on its own still produces a page that can boot.
fs.copyFileSync(path.join(root, "theme-boot.js"), path.join(outDir, "theme-boot.js"));
// Built by ui/desktop/scripts/build-icons.mjs from the same mark the app icon
// uses. Without it the page asks for /favicon.ico and takes a 404 on every
// load — visible in the desktop window's console, which is where it was found.
fs.copyFileSync(path.join(root, "favicon.ico"), path.join(outDir, "favicon.ico"));

// tokens.css resolves @font-face against its own URL, so the fonts directory
// has to sit beside the copied stylesheet.
{
  const fontsSrc = path.join(repo, "ui", "vscode", "media", "fonts");
  const fontsOut = path.join(outDir, "fonts");
  fs.mkdirSync(fontsOut, { recursive: true });
  for (const name of fs.readdirSync(fontsSrc)) {
    fs.copyFileSync(path.join(fontsSrc, name), path.join(fontsOut, name));
  }
}

console.log("bundled ui/web/static (" + out.split(/\r?\n/).length + " lines of JS)");
