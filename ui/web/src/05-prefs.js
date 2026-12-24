  // The client's own settings: theme, scale, language, panel widths, the
  // browser panel's choices.
  //
  // They are kept by the server (/api/ui-state) because localStorage belongs
  // to one origin and the desktop window gets a new port on every launch.
  // localStorage is still written: it is all there is when the server has
  // nothing to keep them in, and it answers for a key the server does not have.
  //
  // Reading is synchronous: the "app" scope arrives before this script, as
  // window.ORCH_UI_STATE (/ui-state.js). Values are strings, as localStorage
  // kept them. A default the user picked is stored as a value ("system",
  // "auto", ""), never removed, or the old key would bring the last one back.
  //
  // The settings page carries this file too and only reads.

  /** @param {any} env the window: ORCH_UI_STATE, localStorage, fetch, setTimeout */
  function createPrefs(env) {
    const WAIT = 300;
    const MOVED = "orchestra.prefs.moved";
    const OLD_KEYS = [
      "theme",
      "scale",
      "lang",
      "railWidth",
      "railCollapsed",
      "browser.engine",
      "browser.exe",
      "browser.dock",
      "browser.history",
      "browser.links",
    ];

    /** @param {any} o @param {string} k */
    const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
    /** The page came with no server state: a 401, or no server at all. */
    const served = Boolean(env.ORCH_UI_STATE) && typeof env.ORCH_UI_STATE === "object";
    /** Set once the server says it has nowhere to keep them (503). */
    let noStore = false;

    /** @param {string} key @returns {string | null} */
    function local(key) {
      try {
        return env.localStorage ? env.localStorage.getItem(key) : null;
      } catch (e) {
        // A browser with site data blocked throws on access.
        return null;
      }
    }

    /** @param {string} key @param {string} value */
    function keepLocal(key, value) {
      try {
        if (env.localStorage) env.localStorage.setItem(key, value);
      } catch (e) {
        // The choice still holds for this page's lifetime.
      }
    }

    /** @param {string} scope "app" or a project id */
    function makeScope(scope) {
      const prefix = scope === "app" ? "orchestra." : "orchestra.project." + scope + ".";
      const url = "/api/ui-state?scope=" + encodeURIComponent(scope);
      /** What the server has, with this page's own writes over it. */
      const memory = Object.assign({}, scope === "app" && served ? env.ORCH_UI_STATE : {});
      /** Written here: a later answer of the server must not undo it. */
      const touched = new Set();
      /** Not sent yet. @type {Record<string, string>} */
      let pending = {};
      /** Sent, not answered. @type {Record<string, string> | null} */
      let sending = null;
      let timer = false;
      let wroteWhileSending = false;
      /** Told what each accepted PATCH carried. @type {((sent: any) => void)[]} */
      const accepted = [];

      /** @param {Record<string, string>} body @param {boolean} keepalive */
      const patch = (body, keepalive) =>
        env.fetch(url, {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
          keepalive,
        });

      function schedule() {
        if (!served || noStore || timer || sending || !Object.keys(pending).length) return;
        // Not restarted by later writes: a drag would otherwise never be saved.
        timer = true;
        env.setTimeout(() => void flush(), WAIT);
      }

      async function flush() {
        timer = false;
        if (noStore || sending || !Object.keys(pending).length) return;
        const body = pending;
        pending = {};
        sending = body;
        wroteWhileSending = false;
        let status = 0;
        try {
          const res = await patch(body, false);
          status = res.ok ? 200 : res.status;
        } catch (e) {
          // Offline, or the server went: the keys are kept below.
        }
        sending = null;
        if (status === 200) {
          for (const tell of accepted) tell(body);
          schedule();
          return;
        }
        if (status === 503) {
          noStore = true;
          return;
        }
        pending = Object.assign({}, body, pending);
        // Tried again with the next write, not on a clock of its own.
        if (wroteWhileSending) schedule();
      }

      /** @param {any} state an answer of the server */
      function absorb(state) {
        for (const k of Object.keys(state || {})) {
          if (!touched.has(k)) memory[k] = state[k];
        }
      }

      return {
        /** @param {string} key @param {string} fallback @returns {string} */
        get(key, fallback) {
          if (has(memory, key)) return String(memory[key]);
          const kept = local(prefix + key);
          return kept === null ? fallback : kept;
        },
        /** @param {string} key @param {string} value */
        set(key, value) {
          const next = String(value);
          keepLocal(prefix + key, next);
          if (has(memory, key) && String(memory[key]) === next) return;
          memory[key] = next;
          touched.add(key);
          if (!served || noStore) return;
          pending[key] = next;
          if (sending) wroteWhileSending = true;
          schedule();
        },
        /** The page is going: nothing unanswered may be left behind. */
        leave() {
          const body = Object.assign({}, sending, pending);
          if (!served || noStore || !Object.keys(body).length) return;
          patch(body, true).catch(() => {});
        },
        /** @returns {Promise<any>} the server's state, or null when it gave none */
        async load() {
          if (!served) return null;
          try {
            const res = await env.fetch(url);
            if (!res.ok) return null;
            const state = await res.json();
            absorb(state);
            return state;
          } catch (e) {
            return null;
          }
        },
        /**
         * The keys this origin has from before the server kept them, sent
         * once. The mark is written only when the server has them all.
         */
        async move() {
          if (!served || local(MOVED) !== null) return;
          if (!OLD_KEYS.some((k) => local(prefix + k) !== null)) return;
          // Asked anew: {} from /ui-state.js may be a failed read.
          const state = await this.load();
          if (!state) return;
          const missing = OLD_KEYS.filter(
            (k) => local(prefix + k) !== null && !has(state, k) && !has(pending, k) && !(sending && has(sending, k))
          );
          if (!missing.length) {
            keepLocal(MOVED, "1");
            return;
          }
          const left = new Set(missing);
          accepted.push((sent) => {
            for (const k of Object.keys(sent)) left.delete(k);
            if (!left.size) keepLocal(MOVED, "1");
          });
          for (const k of missing) {
            const value = /** @type {string} */ (local(prefix + k));
            memory[k] = value;
            pending[k] = value;
          }
          schedule();
        },
      };
    }

    const app = makeScope("app");
    /** @type {Map<string, any>} */
    const projects = new Map();

    if (env.addEventListener) {
      env.addEventListener("pagehide", () => {
        app.leave();
        for (const p of projects.values()) p.leave();
      });
    }

    return {
      get: app.get,
      set: app.set,
      move: () => app.move(),
      /**
       * One project's settings, read from the server when first asked for.
       * @param {string} id @returns {{ready: Promise<any>, get: (key: string, fallback: string) => string, set: (key: string, value: string) => void}}
       */
      project(id) {
        let scope = projects.get(id);
        if (!scope) {
          scope = makeScope(id);
          scope.ready = scope.load();
          projects.set(id, scope);
        }
        return scope;
      },
    };
  }

  const prefs = createPrefs(window);
