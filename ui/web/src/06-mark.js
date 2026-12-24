  // The mark: a cube in a ring, in three parts.
  //
  // The parts are what lets one drawing say three things: at rest they stand
  // together, at work they step out one after another, and while a chat waits
  // for the person the lid stays up. css/menu.css moves them; here is the
  // drawing and what follows the projects' state: the sidebar's mark, its
  // title, and a dot on the tab's icon, which is all that is seen of a window
  // behind another one.

  const orchestraMark = (() => {
    const PARTS = [
      "M15.21 29.55L3.88 23.00L3.88 9.91L9.42 13.11L9.42 19.80L15.21 23.14z",
      "M28.12 9.91L28.12 23.00L16.79 29.55L16.79 23.14L22.58 19.80L22.58 13.11z",
      "M4.66 8.54L16.00 2.00L27.34 8.54L21.79 11.74L16.00 8.40L10.21 11.74z",
    ];
    const parts = PARTS.map((d) => `<g><path d="${d}"/></g>`).join("");

    /**
     * No id and no style in it: it may stand on a page more than once, and the
     * page's policy refuses a style attribute.
     * @param {string} state "idle" | "live" | "ask" @returns {string} SVG markup
     */
    function mark(state) {
      const known = state === "live" || state === "ask" ? state : "idle";
      return (
        `<svg class="rail-mark" data-state="${known}" viewBox="0 0 32 32" fill="currentColor" aria-hidden="true">` +
        `${parts}</svg>`
      );
    }

    // Outside the page there are no tokens, so these are the dark theme's
    // --background and --warning as colours, on the app icon's own square.
    const waitingIcon =
      "data:image/svg+xml," +
      encodeURIComponent(
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">' +
          '<rect width="32" height="32" rx="7" fill="#1b1c1f"/>' +
          `<g fill="#fff" transform="translate(4 4) scale(.75)">${parts}</g>` +
          '<circle cx="25" cy="25" r="6" fill="#d9ab58" stroke="#1b1c1f" stroke-width="2"/></svg>'
      );

    let shown = "idle";
    let restIcon = "";

    /** @param {string[]} statuses each project's: "asking" | "working" | "idle" | "closed" */
    function show(statuses) {
      const state = statuses.includes("asking") ? "ask" : statuses.includes("working") ? "live" : "idle";
      // Every time, not on a change alone: the language may be another one.
      const brand = document.getElementById("rail-brand");
      if (brand) brand.title = state === "idle" ? "Orchestra" : "Orchestra: " + i18n("brand." + state);
      if (state === shown) return;
      const slot = document.getElementById("brand-mark");
      if (slot) slot.innerHTML = mark(state);
      const icon = /** @type {HTMLLinkElement | null} */ (document.getElementById("page-icon"));
      if (icon && state === "ask") {
        restIcon = icon.href;
        icon.href = waitingIcon;
      } else if (icon && shown === "ask") {
        icon.href = restIcon;
      }
      shown = state;
    }

    return { mark, show };
  })();

  /** @param {string} state "idle" | "live" | "ask" */
  function mark(state) {
    return orchestraMark.mark(state);
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchMark = mark;
