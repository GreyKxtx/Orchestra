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
    /** A value longer than this leaves the page in a request of its own. */
    const LARGE = 4096;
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
      /** Whether the server has answered a GET in this page's life. */
      let wasRead = false;
      /** @type {Promise<boolean> | null} */
      let reading = null;
      let wroteWhileSending = false;
      /** One save after another, in the order they were asked for. */
      let saving = Promise.resolve();
      /** Saved while an older value was on its way: that one is not sent again. */
      const outdated = new Set();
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

      /**
       * One PATCH, and what of it is to be tried again. 400 and 413 are final:
       * the server will never take that body, so its keys are sent apart and
       * the one still refused is dropped (localStorage keeps it). Kept in the
       * queue it would fail every later write with it.
       * @param {Record<string, string>} body
       * @returns {Promise<Record<string, string>>}
       */
      async function deliver(body) {
        let status = 0;
        try {
          const res = await patch(body, false);
          status = res.ok ? 200 : res.status;
        } catch (e) {
          // Offline, or the server went: the keys are kept.
        }
        if (status === 503) {
          noStore = true;
          return {};
        }
        const refused = status === 400 || status === 413;
        const keys = Object.keys(body);
        if (status === 200 || (refused && keys.length === 1)) {
          // Answered for good, taken or not.
          for (const k of keys) if (sending) delete sending[k];
          for (const tell of accepted) tell(body);
          return {};
        }
        if (!refused) return body;
        const again = {};
        for (const k of keys) {
          if (!noStore) Object.assign(again, await deliver({ [k]: body[k] }));
        }
        return again;
      }

      async function flush() {
        timer = false;
        if (noStore || sending || !Object.keys(pending).length) return;
        const body = pending;
        pending = {};
        // A copy: what is answered leaves it, and pagehide sends the rest.
        sending = Object.assign({}, body);
        wroteWhileSending = false;
        const again = await deliver(body);
        sending = null;
        for (const k of outdated) delete again[k];
        outdated.clear();
        if (noStore) return;
        const failed = Object.keys(again).length > 0;
        pending = Object.assign({}, again, pending);
        // Tried again with the next write, not on a clock of its own.
        if (!failed || wroteWhileSending) schedule();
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
        /**
         * Set, once the server has taken it. Refused or unanswered, everything
         * is as it was and the promise is broken: for a setting whose page says
         * how the save went. Without a server to keep it, this origin does.
         * @param {string} key @param {string} value @returns {Promise<void>}
         */
        save(key, value) {
          const next = String(value);
          const run = async () => {
            if (served && !noStore) {
              const status = await patch({ [key]: next }, false).then((res) => (res.ok ? 200 : res.status), () => 0);
              if (status === 503) noStore = true;
              else if (status !== 200) throw Object.assign(new Error("ui-state: " + (status || "no answer")), { unkept: true });
              delete pending[key];
              if (sending && has(sending, key)) outdated.add(key);
            }
            keepLocal(prefix + key, next);
            memory[key] = next;
            touched.add(key);
          };
          const done = saving.then(run);
          saving = done.catch(() => {});
          return done;
        },
        /** The page is going: nothing unanswered may be left behind. */
        leave() {
          const body = Object.assign({}, sending, pending);
          if (!served || noStore) return;
          // A browser refuses a keepalive body over 64 KiB, all of it: the
          // small keys go first and do not ride with a long list.
          const small = {};
          const large = [];
          for (const k of Object.keys(body)) {
            if (body[k].length > LARGE) large.push(k);
            else small[k] = body[k];
          }
          if (Object.keys(small).length) patch(small, true).catch(() => {});
          for (const k of large) {
            const one = { [k]: body[k] };
            // Refused as keepalive, it may still get through without.
            patch(one, true)
              .catch(() => patch(one, false))
              .catch(() => {});
          }
        },
        /** @returns {Promise<any>} the server's state, or null when it gave none */
        async load() {
          if (!served) return null;
          try {
            const res = await env.fetch(url);
            if (!res.ok) return null;
            const state = await res.json();
            absorb(state);
            wasRead = true;
            return state;
          } catch (e) {
            return null;
          }
        },
        /**
         * For a value that is a whole list: writing it before the server's
         * has been seen would replace that one.
         * @returns {Promise<boolean>} false when the server could not be read
         */
        read() {
          if (!served || wasRead) return Promise.resolve(true);
          if (!reading) {
            reading = this.load().then((state) => {
              reading = null;
              return state !== null;
            });
          }
          return reading;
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
      save: app.save,
      read: () => app.read(),
      move: () => app.move(),
      /**
       * One project's settings, read from the server when first asked for.
       * @param {string} id @returns {{ready: Promise<any>, read: () => Promise<boolean>, get: (key: string, fallback: string) => string, set: (key: string, value: string) => void}}
       */
      project(id) {
        let scope = projects.get(id);
        if (!scope) {
          scope = makeScope(id);
          projects.set(id, scope);
        }
        // Read once; a read that failed is not remembered as an answer.
        if (!scope.ready || scope.failed) {
          const asked = scope;
          asked.failed = false;
          asked.ready = asked.load().then((state) => {
            asked.failed = state === null;
            return state;
          });
        }
        return scope;
      },
    };
  }

  const prefs = createPrefs(window);
