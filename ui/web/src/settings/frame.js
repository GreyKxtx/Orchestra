  // The settings frame's way to the page around it, on the web.
  //
  // The panel is an iframe inside the chat page and the other end is
  // ui/web/src/50-settings.js in the parent document. The messages are the ones
  // the editor's settings panel sends to its extension, so the parent answers
  // them with the same SettingsHost; what only this window needs is added there.
  //
  // An iframe rather than an inlined panel: its styles and its script are its
  // own, and nothing here can repaint or collide with the chat.

  /** The parent is same-origin; naming it beats posting to "*". */
  const PARENT_ORIGIN = window.location.origin;

  const vscode = {
    /** @param {any} msg */
    postMessage(msg) {
      try {
        window.parent.postMessage(msg, PARENT_ORIGIN);
      } catch (e) {
        // A detached frame is not worth a broken page.
      }
    },
  };

  if (!window.__ORCH_ICON_BASE) {
    window.__ORCH_ICON_BASE = "provider-icons/";
  }

  // ---- this window's look, which the parent keeps ---------------------------

  const ST_SCALES = ["auto", "100", "110", "125", "150", "175", "200"];
  let stTheme = "system";
  let stScale = "auto";

  /** @param {string} attr @param {string} value */
  function stCheck(attr, value) {
    document.querySelectorAll("[" + attr + "]").forEach((el) => {
      el.setAttribute("aria-checked", el.getAttribute(attr) === value ? "true" : "false");
    });
  }

  function stSetTheme(choice) {
    stTheme = choice === "light" || choice === "dark" ? choice : "system";
    const root = document.documentElement;
    if (stTheme === "system") root.removeAttribute("data-theme");
    else root.setAttribute("data-theme", stTheme);
    stCheck("data-theme-choice", stTheme);
  }

  // The parent's zoom scales this frame with everything else, so there is
  // nothing to stamp: only the choice to show.
  function stSetScale(choice) {
    stScale = ST_SCALES.includes(String(choice)) ? String(choice) : "auto";
    stCheck("data-scale-choice", stScale);
  }

  stSetTheme(prefs.get("theme", "system"));
  stSetScale(prefs.get("scale", "auto"));
