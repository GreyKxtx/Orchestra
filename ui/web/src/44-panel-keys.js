  // ---- Escape, one step at a time ---------------------------------------------------
  //
  // The shortcuts, those of the window's frame included, are in 83-keys.js.

  /**
   * What is open for a moment. An entry has to say that the thing is open and not
   * only that it is there: one that always fits would take every Escape. The card
   * of an agent is not here: it stands in a view, which has holdsEscape().
   */
  const PASSING_OPEN = [
    ".ui-popup", ".menu.open", ".browser-menu:not([hidden])", "#cost-popover:not(.hidden)",
    "#context-popover:not(.hidden)", "#palette-menu:not(.hidden)",
  ].join(", ");
  const PASSING = PASSING_OPEN + ", [popover]:popover-open";

  /**
   * @param {{ready: () => boolean, holdsEscape: () => boolean, stepBack: () => boolean}} o
   *   holdsEscape: the view in front has a use for the key; stepBack: one step
   *   back towards the chat, and whether there was one
   */
  function createPanelKeys(o) {
    // What was left open in a part that is covered since is seen by nobody.
    const shows = (what) => [...document.querySelectorAll(what)].some((n) => !n.closest("[inert]"));

    /**
     * Whether an Escape is for something further in than the frame: what is
     * open, what is selected, a text half written, the program in the terminal.
     * @param {any} from
     */
    const inner = (from) =>
      shows(UI.MODAL) || shows(PASSING) || o.holdsEscape() || Boolean(from?.closest?.(".desk-console") || from?.value);

    // Asked before anyone acts on the key: by the time it comes up to the
    // document the search is empty and the selection dropped, and one press
    // would do two things.
    let taken = false;
    document.addEventListener("keydown", (e) => (taken = e.key === "Escape" && inner(e.target)), true);
    document.addEventListener("keydown", (e) => {
      if (e.defaultPrevented || e.isComposing || !o.ready()) return;
      if (e.key === "Escape" && !taken && o.stepBack()) e.preventDefault();
    });
  }
