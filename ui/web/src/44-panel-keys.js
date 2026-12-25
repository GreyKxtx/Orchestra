  // ---- the keys of the window's frame ---------------------------------------------

  /**
   * What is open for a moment. An entry has to say that the thing is open and not
   * only that it is there: one that always fits would take every Escape. The card
   * of an agent is not here: it stands in a view, which has holdsEscape().
   */
  const PASSING_OPEN = [
    ".ui-popup", ".menu.open", ".project-menu:not([hidden])", ".browser-menu:not([hidden])", "#cost-popover:not(.hidden)",
    "#context-popover:not(.hidden)", "#palette-menu:not(.hidden)",
  ].join(", ");
  const PASSING = PASSING_OPEN + ", [popover]:popover-open";

  /**
   * @param {{ready: () => boolean, toggle: () => void, terminal: () => void,
   *   holdsEscape: () => boolean, stepBack: () => boolean}} o
   *   holdsEscape: the view in front has a use for the key; stepBack: one step
   *   back towards the chat, and whether there was one
   * @returns {(e: any) => (() => void) | null} what a key does to the frame
   */
  function createPanelKeys(o) {
    // What was left open in a part that is covered since is seen by nobody.
    const shows = (what) => [...document.querySelectorAll(what)].some((n) => !n.closest("[inert]"));

    /**
     * A key of the window's own. Ctrl+B and Ctrl+J are the window's in the
     * terminal too: folding a side is wanted most while a program runs there.
     * What it costs is that a shell's own Ctrl+B and Ctrl+J do not reach it
     * (tmux's prefix, a second Enter).
     * @param {any} e
     */
    function hotkey(e) {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return null;
      if (e.code === "KeyB") return () => showRail(!railShown());
      if (e.code === "KeyJ") return o.toggle;
      if (e.code === "Backquote" && e.ctrlKey) return o.terminal;
      return null;
    }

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
      const run = hotkey(e);
      if (run) {
        if (shows(UI.MODAL)) return;
        e.preventDefault();
        if (!e.repeat) run();
      } else if (e.key === "Escape" && !taken && o.stepBack()) {
        e.preventDefault();
      }
    });
    return hotkey;
  }
