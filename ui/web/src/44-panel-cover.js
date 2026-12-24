  // ---- what lies over the chat, and the focus -------------------------------------
  //
  // The panel, or the menu in a narrow window, may cover the chat. What nobody
  // sees takes no key: a message could be sent from there unseen. It is inert,
  // and has its focus back when it is seen again.

  /** What the chat's markup holds and lays over the whole window. */
  const OVER_ALL = ["diff-viewer", "image-preview"];

  /** Whether keys pressed in `node` write a text. The terminal takes them in a textarea too. @param {any} node */
  function isTextField(node) {
    if (node?.tagName === "INPUT") return !/^(button|checkbox|color|file|image|radio|range|reset|submit)$/.test(node.type || "");
    return node?.tagName === "TEXTAREA" || Boolean(node?.isContentEditable);
  }

  /**
   * @param {{box: any, app: any, overlay: any, button: any, menu: () => boolean}} o
   *   overlay: the question the chat waits with; button: what brings the panel
   *   back; menu: whether it is the menu that covers the chat
   */
  function createPanelCover({ box, app, overlay, button, menu }) {
    let covered = false;
    /** What had the focus in the chat. @type {any} */
    let left = null;
    /** The panel had the focus when it was told to go. */
    let returning = false;
    /** The person asked for the chat: the keys go there, wherever they were. */
    let asked = false;
    /** What had the focus in the chat last, however long ago. @type {any} */
    let last = null;
    app?.addEventListener?.("focusin", (e) => (last = e.target));

    const asks = () => Boolean(overlay && !overlay.classList.contains("hidden"));

    /** Remember what has the focus in the chat. */
    function keep() {
      if (app.contains(document.activeElement)) left = document.activeElement;
    }

    /** The panel is to be there, or to go. @param {boolean} on */
    function wanted(on) {
      returning = !on && (returning || box.contains(document.activeElement));
      if (on) asked = false;
    }

    /** The chat is asked for. When it is seen again it has the focus. */
    function back() {
      asked = covered;
    }

    /**
     * The columns have their places.
     * @param {boolean} now the chat is covered @param {boolean} open the panel is there
     * @returns {boolean} whether that is news
     */
    function set(now, open) {
      const was = covered;
      covered = now;
      if (covered) keep();
      for (const n of app.children) if (!OVER_ALL.includes(n.id)) n.inert = covered;
      if (covered) {
        if (!was && left && menu()) railFold?.focus({ preventScroll: true });
        return !was;
      }
      const at = document.activeElement;
      const lost = !at || at === document.body || Boolean(railAlone() && railColumn?.contains(at));
      if ((was && (lost || asked)) || (returning && !open)) giveBack(was);
      left = null;
      asked = false;
      if (!open) returning = false;
      return was;
    }

    /**
     * To the question that waits, to what had the focus before, or to the button.
     * Who asked for the chat is put into it in any case.
     * @param {boolean} was covered
     */
    function giveBack(was) {
      const ask = was && asks()
        ? overlay.querySelector("#overlay-options button, #overlay-input:not(.hidden), #overlay-actions button")
        : null;
      for (const n of [ask, left, ...(asked ? [last, inputEl] : []), button.hidden ? null : button]) {
        if (!n?.isConnected) continue;
        n.focus({ preventScroll: true });
        // What is hidden does not take it.
        if (document.activeElement === n) return;
      }
    }

    return { asks, keep, wanted, back, set, on: () => covered };
  }
