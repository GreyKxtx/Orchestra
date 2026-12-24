// Stamps the saved theme, scale and language before the first paint.
//
// This is a file rather than an inline <script> in the page head because both
// pages are served under a Content-Security-Policy with script-src 'self': an
// inline block would be dropped, and the page would flash the wrong theme on
// every load — the exact thing this code exists to prevent. A classic <script>
// in <head> blocks rendering the same way inline does, so nothing flashes.
//
// The values are the server's (/ui-state.js, loaded just before), and this
// origin's localStorage where the server has none: the same rule as
// src/05-prefs.js, which is in the bundle and so not here yet.
//
// Web-only: the VS Code webview follows the editor's theme instead.
(function () {
  var server = window.ORCH_UI_STATE || {};
  function saved(key) {
    if (Object.prototype.hasOwnProperty.call(server, key)) {
      return String(server[key]);
    }
    try {
      return localStorage.getItem("orchestra." + key) || "";
    } catch (e) {
      // Storage can throw outright in a locked-down browser.
      return "";
    }
  }
  var theme = saved("theme");
  if (theme === "light" || theme === "dark") {
    document.documentElement.setAttribute("data-theme", theme);
  }
  // Same reason, and more visible: the scale changes every measurement on
  // the page, so applying it after the first paint reflows the lot.
  var scale = saved("scale");
  if (/^(100|110|125|150|175|200)$/.test(scale)) {
    document.documentElement.setAttribute("data-scale", scale);
  }
  // The bundles translate as they are evaluated; this is what they read.
  var lang = saved("lang");
  window.__ORCH_LANG = lang;
  if (lang) {
    document.documentElement.lang = lang;
  }
  // The markup is English until the bundle at the end of <body> has run, and
  // the browser paints before that. For a language the catalogue has, the body
  // waits: the bundle releases it, and "load" does if the bundle never ran.
  // Any other stays English, so there is nothing to wait for. "ru" is every
  // catalogue language but English (UI_LANGUAGES, ui/vscode/media/i18n.js).
  var want = /^(en|ru)([-_]|$)/i.test(lang) ? lang : navigator.language || "";
  if (/^ru([-_]|$)/i.test(want)) {
    document.documentElement.setAttribute("data-untranslated", "");
    window.addEventListener("load", function () {
      document.documentElement.removeAttribute("data-untranslated");
    });
  }
})();
