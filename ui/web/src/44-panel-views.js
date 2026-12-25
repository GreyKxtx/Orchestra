  // ---- the views in the panel: where they stand and what they are told ----------
  //
  // The one place that runs a view's hooks (the contract is in 44-panel.js). A
  // hook may throw or reject; the panel goes on without it.

  /**
   * @param {{specs: Map<string, any>, body: any, retry: (goal: any) => void}} o
   *   body: where the views stand, or null where nothing is drawn; retry: open
   *   again what did not open
   */
  function createPanelViews({ specs, body, retry }) {
    /** @type {Map<string, {node: any, mounted: boolean, tries: number, notice: any}>} */
    const hosts = new Map();
    /** The view that had onShow and not yet onHide. */
    let up = "";
    let moving = false;

    /**
     * Run a hook of a view. What goes wrong in it stays its own trouble: the
     * panel goes on, and `broke` hears of it.
     * @param {string} id @param {string} hook @param {any[]} [args] @param {() => void} [broke]
     */
    function tell(id, hook, args = [], broke) {
      const trouble = (err) => {
        console.error(`panel: ${id}.${hook}`, err);
        broke?.();
      };
      try {
        const said = specs.get(id)?.[hook]?.(...args);
        return typeof said?.then === "function" ? said.then((v) => v, trouble) : said;
      } catch (err) {
        trouble(err);
        return undefined;
      }
    }

    /** The view in front goes. @returns {Promise<any> | null} what it asks to be waited for */
    function leave() {
      const id = up;
      up = "";
      const host = hosts.get(id);
      if (host) UI.closeIn(host.node);
      if (moving) tell(id, "onMove", [false]);
      const held = tell(id, "onHide");
      return typeof held?.then === "function" ? held : null;
    }

    /** @param {string} id */
    function hostOf(id) {
      let host = hosts.get(id);
      if (!host) {
        const node = UI.el("div", "pn-view");
        node.id = "pn-view-" + id;
        node.setAttribute("role", "tabpanel");
        node.setAttribute("aria-labelledby", "pn-tab-" + id);
        host = { node, mounted: false, tries: 0, notice: null };
        hosts.set(id, host);
        body?.append(node);
      }
      return host;
    }

    /** Show a view, for the first time or again. @param {{id: string, args: any, restored: boolean, agent: boolean}} goal */
    function enter(goal) {
      const { id } = goal;
      const host = hostOf(id);
      const attempt = ++host.tries;
      host.notice?.remove();
      host.notice = null;
      delete host.node.dataset.broken;
      for (const [other, h] of hosts) h.node.hidden = other !== id;
      // A refusal that comes late may be of an attempt already made good.
      const broke = () => attempt === host.tries && showBroken(host, goal);
      if (!host.mounted) {
        host.mounted = true;
        host.node.replaceChildren();
        tell(id, "mount", [host.node], () => {
          host.mounted = false;
          broke();
        });
        if (!host.mounted) {
          up = "";
          return;
        }
      }
      if (up !== id) {
        up = id;
        if (moving) tell(id, "onMove", [true]);
      }
      tell(id, "onShow", [goal.args, { restored: goal.restored, agent: goal.agent }], broke);
    }

    /** The view did not open: say so in its place. */
    function showBroken(host, goal) {
      host.notice = UI.el("div", "pn-broken");
      host.notice.setAttribute("role", "alert");
      const again = UI.el("button", "pill small");
      again.type = "button";
      again.addEventListener("click", () => retry(goal));
      host.notice.append(UI.el("p"), again);
      nameBroken(host.notice);
      host.node.dataset.broken = "true";
      host.node.append(host.notice);
    }

    function nameBroken(notice) {
      notice.firstElementChild.textContent = i18n("panel.failed");
      notice.lastElementChild.textContent = i18n("panel.retry");
    }

    /** The panel begins to move, or stands. @param {boolean} on */
    function move(on) {
      if (moving === on) return;
      moving = on;
      if (up) tell(up, "onMove", [on]);
    }

    /** The language changed. */
    function translate() {
      for (const h of hosts.values()) if (h.notice) nameBroken(h.notice);
    }

    return { tell, leave, enter, move, translate, up: () => up, moving: () => moving };
  }
