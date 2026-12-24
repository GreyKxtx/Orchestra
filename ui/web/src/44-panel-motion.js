  // ---- how the panel and the menu move ------------------------------------------
  //
  // The columns take their new widths at once and what is on screen glides from
  // where it was. The chat is laid out again a single time: a column that changed
  // its width in every frame would wrap a long talk anew in each.

  /** Long enough to be followed, short enough not to be waited for. */
  const PANEL_SLIDE = 180;

  /** @param {{box: any, app: any}} o the panel and the chat */
  function createPanelMotion({ box, app }) {
    /** @type {any[]} */
    let slides = [];
    /** The panel itself is on its way, in or out. */
    let sliding = false;
    /** Tells who waits: true at the movement's own end, false when it is cut short. @type {(whole: boolean) => void} */
    let tell = () => {};
    /** Kept after it is told, so one who asks late does not wait for ever. */
    let ended = Promise.resolve(true);

    const calm = () => Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches);

    /**
     * @param {() => void} change what gives the columns their new widths
     * @param {{still: boolean, talk: boolean, panel?: {on: boolean, seen: boolean}}} o
     *   talk: the chat's text moves inside its column; panel: where the panel
     *   goes and whether it was on screen, when it is the panel that moves
     * @returns {boolean} whether anything is moving now
     */
    function glide(change, { still, talk, panel }) {
      if (still || calm() || !box.animate) {
        stop();
        change();
        return false;
      }
      const z = rootZoom();
      const parts = talk ? ["messages", "composer-wrap"].map((id) => document.getElementById(id)) : [];
      const middle = (n) => {
        const r = n.getBoundingClientRect();
        return r.left + r.width / 2;
      };
      const left = (n) => n.getBoundingClientRect().left;
      const was = { app: left(app), parts: parts.map(middle), panel: left(box) };
      const seen = panel && (panel.seen || sliding);
      const log = parts[0];
      const atEnd = log && log.scrollHeight - log.scrollTop - log.clientHeight < 2;
      stop();
      change();
      if (atEnd) log.scrollTop = log.scrollHeight;
      const shift = was.app - left(app);
      const run = (node, from, to) => {
        if (!node.animate || Math.abs(from - to) < 1) return;
        slides.push(node.animate([{ transform: `translateX(${from / z}px)` }, { transform: `translateX(${to / z}px)` }], {
          duration: PANEL_SLIDE,
          easing: "cubic-bezier(0.2, 0.8, 0.2, 1)",
          fill: "both",
        }));
      };
      if (panel) {
        const at = box.getBoundingClientRect();
        run(box, seen ? was.panel - at.left : at.width || z, panel.on ? 0 : at.width || z);
        sliding = slides.length > 0;
        box.dataset.sliding = String(sliding);
      }
      run(app, shift, 0);
      parts.forEach((n, i) => run(n, was.parts[i] - middle(n) - shift, 0));
      if (!slides.length) return false;
      ended = new Promise((r) => (tell = r));
      const mine = tell;
      slides[0].onfinish = () => mine(true);
      // A window that is not drawn never says that the movement ended.
      setTimeout(() => mine(true), PANEL_SLIDE + 60);
      return true;
    }

    /** Everything is where it belongs, whether it got there by itself or not. */
    function stop() {
      const old = slides;
      slides = [];
      for (const a of old) a.cancel();
      sliding = false;
      box.dataset.sliding = "false";
      tell(false);
    }

    return { glide, stop, active: () => slides.length > 0, ended: () => ended };
  }
