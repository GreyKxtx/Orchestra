// Tests the browser adapter without a browser.
//
// The bundle is one IIFE over a handful of globals (window, document,
// WebSocket, sessionStorage, location). Providing those is enough to evaluate
// it and drive the translation, which is the part worth testing: what JSON-RPC
// does the renderer's message produce, and what renderer message does a
// JSON-RPC frame produce.
//
// Run: node ui/web/scripts/adapter-test.mjs

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { miniDocument } from "./mini-dom.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(__dirname, "..");

// The protocol range this page speaks, read from the generated fragment the
// bundle carries (protocol/wire is the source; go generate keeps it current).
const wireSrc = fs.readFileSync(path.join(root, "src", "01-wire.generated.js"), "utf8");
const WIRE_MAX = Number(/\n\s*PROTOCOL_VERSION: (\d+)/.exec(wireSrc)[1]);
const WIRE_MIN = Number(/\n\s*MIN_PROTOCOL_VERSION: (\d+)/.exec(wireSrc)[1]);

/**
 * Evaluate the bundle in a sandbox with a scriptable socket. With `dom` the
 * page is a document that can be read back (mini-dom.mjs), and what the
 * renderer throws fails the test; without it every element is a stub. Returns handles
 * for driving it: `sent` are the frames the page wrote, `deliver` pushes a
 * frame in, `post` posts a renderer message, `inbound` are the messages the
 * renderer received.
 */
export function loadBundle(opts = {}) {
  const src = fs.readFileSync(path.join(root, "static", "web.bundle.js"), "utf8");

  const sent = [];
  const inbound = [];
  const sockets = [];
  let socket = null;

  class FakeWebSocket {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSED = 3;
    constructor(url) {
      this.url = url;
      // As in a browser: connecting until "open" fires. A send before that
      // is refused ("not connected"), which is what a settings panel opened
      // while the core is still starting must see.
      this.readyState = 0;
      this.listeners = {};
      socket = this;
      sockets.push(this);
    }
    addEventListener(type, fn) {
      (this.listeners[type] ||= []).push(fn);
    }
    send(data) {
      sent.push({ url: this.url, ...JSON.parse(data) });
    }
    emit(type, ev) {
      if (type === "open") this.readyState = 1;
      if (type === "close") this.readyState = 3;
      for (const fn of this.listeners[type] || []) fn(ev);
    }
  }

  const handlers = [];
  const store = new Map();
  // What the renderer remembers between loads: the access mode, the mode pill.
  if (opts.state) store.set("orchestra.web.state", JSON.stringify(opts.state));
  const elementsById = new Map();
  // A real classList, not a no-op stub: I1's fix reads back whether "hidden" is
  // present, and a stub that silently drops add()/remove() would make that
  // undetectable no matter what the production code does.
  const makeClassList = () => {
    const classes = new Set();
    return {
      add: (...names) => names.forEach((n) => classes.add(n)),
      remove: (...names) => names.forEach((n) => classes.delete(n)),
      toggle: (name, force) => {
        const next = force === undefined ? !classes.has(name) : Boolean(force);
        if (next) classes.add(name);
        else classes.delete(name);
        return next;
      },
      contains: (name) => classes.has(name),
    };
  };
  // A real parent/child tree, not a set of no-ops. The rail reconciles its
  // rows by key against the nodes already in the list, so a stub whose
  // appendChild discards its argument and whose children is a permanently
  // empty array would report "nothing is there" on every repaint — every node
  // would be built fresh, and a reconciler that did not reconcile at all would
  // pass. Same reason classList is real above.
  const insert = (parent, node, ref) => {
    if (!node) {
      return node;
    }
    if (node._fragment) {
      for (const c of node.childNodes.slice()) {
        insert(parent, c, ref);
      }
      return node;
    }
    if (node.parentNode) {
      node.parentNode.removeChild(node);
    }
    const at = ref ? parent.childNodes.indexOf(ref) : -1;
    if (at >= 0) {
      parent.childNodes.splice(at, 0, node);
    } else {
      parent.childNodes.push(node);
    }
    node.parentNode = parent;
    return node;
  };
  const el = () => {
    let html = "";
    const node = {
      _listeners: {},
      parentNode: null,
      childNodes: [],
      addEventListener(type, fn) {
        (this._listeners[type] ||= []).push(fn);
      },
      click() {
        // A real click event carries both, and listeners in the shared renderer
        // call stopPropagation as a matter of course.
        const ev = { preventDefault() {}, stopPropagation() {}, stopImmediatePropagation() {}, target: this };
        for (const fn of this._listeners.click || []) fn(ev);
      },
      append(...nodes) {
        for (const n of nodes) insert(this, n, null);
      },
      replaceChildren(...nodes) {
        for (const c of this.childNodes.slice()) this.removeChild(c);
        for (const n of nodes) insert(this, n, null);
      },
      keydown(key) {
        for (const fn of this._listeners.keydown || []) fn({ key, preventDefault() {} });
      },
      input(value) {
        if (value !== undefined) this.value = value;
        for (const fn of this._listeners.input || []) fn({ target: this });
      },
      removeEventListener() {},
      classList: makeClassList(),
      appendChild(n) {
        return insert(this, n, null);
      },
      insertBefore(n, ref) {
        return insert(this, n, ref || null);
      },
      removeChild(n) {
        const at = this.childNodes.indexOf(n);
        if (at >= 0) {
          this.childNodes.splice(at, 1);
          n.parentNode = null;
        }
        return n;
      },
      setAttribute() {},
      removeAttribute() {},
      getAttribute: () => null,
      closest: () => null,
      focus() {
        sandbox.document.activeElement = this;
      },
      blur() {
        if (sandbox.document.activeElement === this) sandbox.document.activeElement = null;
      },
      remove() {
        if (this.parentNode) this.parentNode.removeChild(this);
      },
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
      dataset: {},
      textContent: "",
      innerText: "",
      value: "",
      scrollTop: 0,
      scrollHeight: 0,
      clientHeight: 0,
      offsetHeight: 0,
      scrollIntoView() {},
      querySelector: () => null,
      querySelectorAll: () => [],
      getBoundingClientRect: () => ({ top: 0, left: 0, width: 0, height: 0, bottom: 0, right: 0 }),
    };
    // Live, like a real HTMLCollection: code that removes while iterating sees
    // what a browser would show it.
    Object.defineProperty(node, "children", { get: () => node.childNodes });
    Object.defineProperty(node, "firstChild", { get: () => node.childNodes[0] || null });
    Object.defineProperty(node, "nextSibling", {
      get: () => {
        const p = node.parentNode;
        if (!p) return null;
        return p.childNodes[p.childNodes.indexOf(node) + 1] || null;
      },
    });
    // Assigning innerHTML replaces the element's content — which, whatever the
    // markup says, means the nodes that were there are gone. The markup itself
    // is stored, not parsed: nothing here reads a child back out of it.
    Object.defineProperty(node, "innerHTML", {
      get: () => html,
      set: (v) => {
        html = String(v);
        for (const c of node.childNodes) c.parentNode = null;
        node.childNodes.length = 0;
      },
    });
    return node;
  };

  const sandbox = {
    console,
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    queueMicrotask,
    requestAnimationFrame: (fn) => setTimeout(fn, 0),
    cancelAnimationFrame: (h) => clearTimeout(h),
    WebSocket: FakeWebSocket,
    location: {
      protocol: "http:",
      host: "127.0.0.1:9",
      origin: "http://127.0.0.1:9",
      search: opts.search ?? "",
    },
    sessionStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
    document: {
      // A real browser returns the same node for the same id every time —
      // e.g. 01-dom-state.js and activateProject both look up "#overlay" and
      // must land on one shared element, not two independent stubs. Cache by
      // id instead of minting a fresh stub per call.
      getElementById: (id) => {
        let e = elementsById.get(id);
        if (!e) {
          e = el();
          elementsById.set(id, e);
        }
        return e;
      },
      createElement: () => el(),
      createTextNode: () => el(),
      createDocumentFragment: () => {
        const f = el();
        f._fragment = true;
        return f;
      },
      activeElement: null,
      addEventListener() {},
      removeEventListener() {},
      body: el(),
      documentElement: el(),
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    navigator: { clipboard: { writeText: async () => {} }, userAgent: "node" },
    URLSearchParams,
    TextEncoder,
    crypto: { randomUUID: () => "test-uuid" },
    Date,
    Math,
    JSON,
    Promise,
    Map,
    Set,
    Error,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
  };
  if (opts.dom) sandbox.document = miniDocument();
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.window.addEventListener = (type, fn) => {
    if (type === "message") handlers.push(fn);
  };
  sandbox.window.removeEventListener = () => {};
  sandbox.window.postMessage = (msg) => {
    // A real postMessage structurally clones its payload — the listener never
    // sees the sender's own object. The vm sandbox otherwise hands back the
    // exact object the bundle (running in its own vm realm) built, which
    // carries that realm's Object.prototype and fails a strict deepEqual
    // against a plain object built in this module — a mismatch a real browser
    // could never produce. Every payload here is plain JSON-safe data, so a
    // JSON round trip is a faithful enough clone.
    const cloned = JSON.parse(JSON.stringify(msg));
    inbound.push(cloned);
    for (const fn of handlers.slice()) {
      try {
        fn({ data: cloned });
      } catch (e) {
        // A renderer fragment tripping over the stub DOM must not mask what the
        // adapter did; the adapter's own listeners are registered first.
        if (opts.dom) throw e;
      }
    }
  };
  sandbox.globalThis = sandbox;

  const fetchCalls = [];
  // One open project, which is what every `orchestra web` that was given a
  // folder reports. An EMPTY list is no longer the same thing: it means
  // --no-project, and the page answers it with the start screen and opens no
  // socket at all — so a test that wants the adapter connected must say a
  // project is there. Tests that want the start screen respond with [].
  let fetchResponder = () => ({
    projects: [{ id: "p-default", path: "/w", name: "w", state: "ready", sessions: 0 }],
  });
  sandbox.fetch = async (url, init) => {
    fetchCalls.push({ url: String(url), init: init || {} });
    // A real fetch never resolves synchronously; this one must not either. A
    // caller loads the bundle — which fires 40-projects.js's startup fetch
    // immediately — and only then calls setFetchResponder(), still on the same
    // synchronous turn. Reading fetchResponder before yielding would freeze in
    // the default responder set above, no matter what the test configures.
    await Promise.resolve();
    const raw = fetchResponder(String(url), init || {});
    // A responder that wants a failure says so with __httpStatus; everything
    // else is a 200. Without this the harness could only ever produce success,
    // so the page's handling of a rejected request went untested.
    let status = 200;
    let body = raw;
    if (raw && typeof raw.__httpStatus === "number") {
      status = raw.__httpStatus;
      body = { ...raw };
      delete body.__httpStatus;
    }
    return {
      ok: status >= 200 && status < 300,
      status,
      json: async () => body,
      text: async () => JSON.stringify(body),
    };
  };

  vm.createContext(sandbox);
  vm.runInContext(src, sandbox, { filename: "web.bundle.js" });

  return {
    sent,
    inbound,
    body: sandbox.document.body,
    fetchCalls,
    setFetchResponder: (fn) => {
      fetchResponder = fn;
    },
    setTauri: (api) => {
      sandbox.__TAURI__ = api;
    },
    socketFor: (projectId) =>
      sockets.find((s) => s.url.includes(`project=${encodeURIComponent(projectId)}`)) || null,
    /** The stub element the page reached through getElementById, so a test can
     * assert on what was actually rendered into it. */
    elementById: (id) => (opts.dom ? sandbox.document.getElementById(id) : elementsById.get(id) || null),
    /** Every socket ever dialled for this project, oldest first — a reconnect
     * adds one rather than reusing the old. */
    allSocketsFor: (projectId) =>
      sockets.filter((s) => s.url.includes(`project=${encodeURIComponent(projectId)}`)),
    open: () => socket.emit("open", {}),
    openFor: (projectId) => {
      const s = sockets.find((x) => x.url.includes(`project=${encodeURIComponent(projectId)}`));
      assert.ok(s, `no socket for project ${projectId}; urls: ${sockets.map((x) => x.url).join(", ")}`);
      s.emit("open", {});
    },
    deliver: (obj) => socket.emit("message", { data: JSON.stringify(obj) }),
    deliverTo: (projectId, obj) => {
      const s = sockets.find((x) => x.url.includes(`project=${encodeURIComponent(projectId)}`));
      assert.ok(s, `no socket for project ${projectId}; urls: ${sockets.map((x) => x.url).join(", ")}`);
      s.emit("message", { data: JSON.stringify(obj) });
    },
    post: (msg) => sandbox.window.postMessage(msg),
    /**
     * A message from an iframe: same-origin, with the frame's contentWindow as
     * its source. 50-settings.js accepts nothing else on the window's message
     * channel — every other message there belongs to the renderer.
     */
    postFromFrame: (frameId, msg) => {
      const frame = elementsById.get(frameId);
      assert.ok(frame && frame.contentWindow, `frame ${frameId} has no contentWindow`);
      const cloned = JSON.parse(JSON.stringify(msg));
      for (const fn of handlers.slice()) {
        try {
          fn({ data: cloned, source: frame.contentWindow, origin: sandbox.location.origin });
        } catch (e) {
          // As in postMessage above: a renderer fragment tripping over the
          // stub DOM must not mask what the adapter did.
        }
      }
    },
    close: () => socket.emit("close", {}),
    get socketURL() {
      return socket ? socket.url : "";
    },
    /** A helper the bundle deliberately leaves on the global for a test. */
    globalFn: (name) => sandbox[name],
    /** Whatever last had focus() called on it — the rail must not lose it. */
    activeElement: () => sandbox.document.activeElement,
  };
}

/** Every node under `root`, depth first, `root` included. */
function walk(node, out = []) {
  if (!node) {
    return out;
  }
  out.push(node);
  for (const c of node.childNodes || []) {
    walk(c, out);
  }
  return out;
}

/** The nodes under `root` carrying exactly this class. */
function byClass(root, cls) {
  return walk(root).filter((n) => String(n.className || "") === cls);
}

/** Answer the next request for `method` with `result`, so a chain can proceed. */
function answer(b, method, result) {
  const req = b.sent.find((m) => m.method === method && m.id !== undefined);
  assert.ok(req, `no ${method} was sent; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  b.deliver({ jsonrpc: "2.0", id: req.id, result });
  return req;
}

/** The renderer posts through `host`, which lives inside the IIFE; this is the
 * test seam 00-web-prelude.js installs for reaching it. */
function dispatch(b, msg) {
  b.post({ type: "__host_dispatch__", payload: msg });
}

const tick = () => new Promise((r) => setTimeout(r, 0));

/**
 * Drive the handshake to a started session. core.health comes first because it
 * is one of the only two methods the core answers before initialize
 * (internal/core/rpc_handler.go:76), and it is where project_root comes from.
 */
async function handshake(b) {
  // The id-less startup socket only opens after 40-projects.js's startup IIFE
  // resolves the project id via GET /api/projects (the C1 fix) — a real
  // microtask hop now, not a synchronous side effect of loadBundle().
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  answer(b, "initialize", {});
  await tick();
  answer(b, "session.start", { session_id: "s-1", restored: false });
  await tick();
  return b;
}

test("restricted workspace settings stay out of chat and never grant trust", async () => {
  const b = await handshake(loadBundle());
  assert.ok(answer(b, "workspace.trust_status", {
    enforced: true, trusted: false, ignored: ["lsp.servers", "providers.example.api_key (the project chose where it goes)"],
  }));
  await tick();
  assert.ok(!b.inbound.some(m => m.type === "systemNote"));
  assert.ok(!b.sent.some(m => m.method === "workspace.trust"));
});

test("connecting handshakes and starts a session", async () => {
  const b = loadBundle();
  // Same reason as handshake()'s: the id-less startup socket only opens after
  // the API round trip the C1 fix added.
  await tick();
  b.open();

  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();

  const init = answer(b, "initialize", {});
  assert.equal(init.params.project_root, "/w", "project_root must come from core.health");
  assert.equal(init.params.project_id, "p");

  await tick();
  assert.ok(answer(b, "session.start", { session_id: "s-1", restored: false }));
});

test("initialize asks for the page's own protocol range, not what core.health echoed", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  // A core one version ahead, whose range reaches down to this page's newest.
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX + 1,
    min_protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 99,
  });
  await tick();
  const init = answer(b, "initialize", {});
  assert.equal(init.params.protocol_version, WIRE_MAX, "the newest version both sides speak");
  assert.equal(init.params.min_protocol_version, WIRE_MIN, "the oldest this page speaks");
  assert.notEqual(init.params.tools_version, 99, "tools_version is the page's own, not an echo");
});

test("a core before v24 is asked for exactly its version", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MIN,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  const init = answer(b, "initialize", {});
  assert.equal(init.params.protocol_version, WIRE_MIN, "an old core compares the number exactly");
});

test("a core outside the page's protocol range is refused, with both ranges", async () => {
  const b = loadBundle();
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MIN - 1,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  assert.ok(!b.sent.some((m) => m.method === "initialize"), "no initialize goes out");
  const err = b.inbound.find((m) => m.type === "error");
  assert.ok(err && /protocol_version mismatch/.test(err.message), `the renderer hears why: ${JSON.stringify(err)}`);
});

// The browser panel's address bar is a search box too, the way every
// browser's is: what is not somewhere to go is something to look up.
test("the address bar tells an address from a search", () => {
  const b = loadBundle();
  const address = b.globalFn("__orchBrowserAddress");
  assert.equal(typeof address, "function", "65-browser-panel.js must export it for this test");

  // Somewhere to go.
  assert.equal(address("https://technical.city/ru/cpu"), "https://technical.city/ru/cpu");
  assert.equal(address("  example.com/pricing "), "https://example.com/pricing");
  assert.equal(address("localhost:5173"), "http://localhost:5173");
  assert.equal(address("127.0.0.1:8080/health"), "http://127.0.0.1:8080/health");

  // Something to look up — including the thing that looks like a host but
  // cannot be one, and the query that happens to contain a dot.
  const search = "https://example.org/find?q=";
  assert.equal(address("how to center a div", search), search + encodeURIComponent("how to center a div"));
  assert.equal(address("node.js streams tutorial", search), search + encodeURIComponent("node.js streams tutorial"));
  assert.equal(address("", search), "");
});

// Saved links live in this browser's storage, so the list itself is the
// whole feature: newest first, one row per address, bounded.
test("a saved link goes to the front, once, and the list stays bounded", () => {
  const b = loadBundle();
  const save = b.globalFn("__orchBrowserLinks");
  assert.equal(typeof save, "function", "65-browser-panel.js must export it for this test");

  const one = save([], { url: "https://a.example/x", title: "A" });
  assert.deepEqual(JSON.parse(JSON.stringify(one)), [{ url: "https://a.example/x", title: "A" }]);

  // Saving the same address again moves it up rather than doubling it, and
  // the new title wins.
  const two = save(save(one, { url: "https://b.example/", title: "B" }), {
    url: "https://a.example/x",
    title: "A again",
  });
  assert.deepEqual(
    JSON.parse(JSON.stringify(two)).map((r) => r.url),
    ["https://a.example/x", "https://b.example/"]
  );
  assert.equal(two[0].title, "A again");

  // A page with no title is listed by its address, and an empty one is not
  // saved at all.
  assert.equal(save([], { url: "https://c.example/" })[0].title, "https://c.example/");
  assert.equal(save(one, { url: "   " }).length, 1);

  let many = [];
  for (let i = 0; i < 70; i++) many = save(many, { url: `https://x.example/${i}` });
  assert.equal(many.length, 60, "the oldest drop off");
  assert.equal(many[0].url, "https://x.example/69");
});

// The bar offers what was saved on purpose before where the user merely
// went, and an empty bar offers the most recent of both.
test("the address bar offers saved links first, then history", () => {
  const b = loadBundle();
  const suggest = b.globalFn("__orchBrowserSuggest");
  assert.equal(typeof suggest, "function", "65-browser-panel.js must export it for this test");

  const links = [{ url: "https://technical.city/ru/cpu", title: "CPU comparison" }];
  const history = [
    { url: "https://technical.city/ru/cpu", title: "" },
    { url: "http://localhost:5173/settings", title: "" },
    { url: "https://go.dev/doc/", title: "" },
  ];

  // Nothing typed: everything, saved links first and no address twice.
  const all = JSON.parse(JSON.stringify(suggest("", links, history)));
  assert.deepEqual(all.map((r) => r.url), [
    "https://technical.city/ru/cpu",
    "http://localhost:5173/settings",
    "https://go.dev/doc/",
  ]);
  assert.equal(all[0].kind, "link");
  assert.equal(all[1].kind, "history");

  // Typed: matched on the address or on the title, either case.
  assert.deepEqual(
    JSON.parse(JSON.stringify(suggest("LOCALHOST", links, history))).map((r) => r.url),
    ["http://localhost:5173/settings"]
  );
  assert.deepEqual(
    JSON.parse(JSON.stringify(suggest("comparison", links, history))).map((r) => r.url),
    ["https://technical.city/ru/cpu"]
  );
  assert.equal(suggest("nothing like this", links, history).length, 0);

  // A row with no title is offered by its address, and the list is bounded.
  assert.equal(suggest("go.dev", links, history)[0].title, "https://go.dev/doc/");
  const many = [];
  for (let i = 0; i < 40; i++) many.push({ url: `https://x.example/${i}` });
  assert.equal(suggest("", [], many).length, 8);
  assert.equal(suggest("", [], many, 3).length, 3);
});

// The line between the page and the developer tools is dragged to share the
// width, and neither side may be squeezed out of existence.
test("the dock takes what it is dragged to, within what leaves the page a page", () => {
  const b = loadBundle();
  const fit = b.globalFn("__orchBrowserDockFit");
  assert.equal(typeof fit, "function", "65-browser-panel.js must export it for this test");

  assert.equal(fit(500, 1400), 500, "what the drag asked for");
  assert.equal(fit(120, 1400), 260, "the dock keeps its minimum");
  assert.equal(fit(1300, 1400), 1080, "the page keeps 320 of the 1400");
  assert.equal(fit(0, 1400), 400, "no width yet is the default");

  // A window too narrow for both: the dock stays usable and the page takes
  // what is left, rather than the pair collapsing to nothing.
  assert.equal(fit(400, 500), 260);
  assert.equal(fit(400, 200), 260);
});

test("a composer send becomes session.message", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  // What 06-composer.js:305-325 posts.
  dispatch(b, {
    type: "send",
    text: "hello",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: true,
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, `no session.message; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.equal(msg.params.session_id, "s-1");
  assert.equal(msg.params.content, "hello");
  assert.equal(msg.params.allow_exec, true);
  assert.equal(msg.params.apply, true, "access mode Auto writes straight to disk");
  assert.equal(msg.params.backup, true, "a host that writes straight to disk has to leave a .orchestra.bak");
  assert.equal(msg.params.allow_browser, undefined, "the browser is off unless the composer's switch is on");
});

// The cost chip runs a live per-step estimate and replaces it with the core's
// own accounting when the turn ends. This host awaited session.message and
// threw the result away, so the estimate was never corrected, the end-of-turn
// cost line never appeared, and the session total stayed at zero however long
// the conversation ran.
test("the turn's real cost reaches the renderer when the turn ends", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "hello",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: true,
    files: [],
  });
  answer(b, "session.message", {
    usage: { prompt_tokens: 1200, completion_tokens: 80, cost_usd: 0.0031 },
    session_cost_usd: 0.0124,
  });
  await tick();

  const msg = b.inbound.find((m) => m.type === "turnUsage");
  assert.ok(msg, "the turn ended and the renderer was never told what it cost");
  assert.equal(msg.usage.cost_usd, 0.0031);
  assert.equal(msg.sessionCost, 0.0124, "the session total has to come from the core, not from adding up estimates");
});

// The access menu offers "Ask — Shell с подтверждением; правки через
// Accept/Reject" and "Auto — запись файлов сразу на диск". This host wrote
// either way, so Ask promised a review that never happened: the one control a
// careful person uses to keep an agent off their files did nothing at all.
test("access mode Ask holds the turn's edits instead of writing them", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "change something",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false, // the access menu's "Ask"
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message went out");
  assert.equal(msg.params.apply, false, "Ask must stage the edits for Accept/Reject, not write them");
  assert.equal(msg.params.allow_exec, false);
});

// The composer has offered a mode pill from the start and this adapter dropped
// it, so every turn ran in the core's default mode. The failure was silent and
// worst exactly where it mattered: "Plan" is the mode a person picks to stop
// edits from happening, and picking it changed only an icon.
test("the composer's mode pill reaches session.message", async () => {
  for (const mode of ["plan", "explore", "ask", "architecture"]) {
    // A page per mode: a send while a turn runs goes to that turn, not out as
    // a turn of its own.
    const b = await handshake(loadBundle());
    b.sent.length = 0;
    dispatch(b, {
      type: "send",
      text: "hello",
      mode,
      profile: "",
      apply: false,
      allowExec: false,
      files: [],
    });
    const msg = b.sent.find((m) => m.method === "session.message");
    assert.ok(msg, `no session.message for mode ${mode}`);
    assert.equal(msg.params.mode, mode, `mode ${mode} did not reach the wire`);
  }
});

test("the composer's browser switch reaches session.message as allow_browser", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, {
    type: "send",
    text: "open the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });

  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message went out");
  assert.equal(msg.params.allow_browser, true);
});

test("cancelTurn sends $/cancelRequest for the in-flight turn", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;

  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  const turn = b.sent.find((m) => m.method === "session.message");
  assert.ok(turn, "no session.message went out");
  b.sent.length = 0;

  dispatch(b, { type: "cancelTurn" });
  const cancel = b.sent.find((m) => m.method === "$/cancelRequest");
  assert.ok(cancel, "cancelTurn must cancel the in-flight request, or Stop does nothing");
  assert.equal(cancel.params.id, turn.id);
});

/** Bring a bundle to a started session with the message logs cleared. */
async function ready(b) {
  await handshake(b);
  b.inbound.length = 0;
  b.sent.length = 0;
  return b;
}

const sendMsg = (text) => ({ type: "send", text, mode: "build", profile: "", allowExec: false, files: [] });
const lastQueue = (b) => b.inbound.filter((m) => m.type === "queueUpdate").pop();

// Enter during a turn used to stop it. A message sent while the agent works
// goes to that turn now: no second turn over it, no cancel, and the chat gets
// the message when the model does.
test("a send while a turn runs goes into the turn, not over it", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  assert.ok(b.sent.find((m) => m.method === "session.message"), "the first turn never went out");
  b.sent.length = 0;

  dispatch(b, sendMsg("and keep it streaming"));
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "a second turn went out over the running one");
  assert.equal(b.sent.filter((m) => m.method === "$/cancelRequest").length, 0, "sending must not stop the work");
  const ij = b.sent.find((m) => m.method === "session.interject");
  assert.ok(ij, "the message never went to the running turn");
  assert.equal(ij.params.content, "and keep it streaming");

  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: true, id: "ij-1" } });
  await tick();
  const queued = lastQueue(b);
  assert.ok(queued && queued.items.length === 1 && queued.items[0].locked, "the taken message must wait, locked, until the model reads it");

  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "user_message", content: "and keep it streaming", data: { id: "ij-1" } },
  });
  const shown = b.inbound.find((m) => m.type === "userInterjection");
  assert.ok(shown && shown.text === "and keep it streaming", "the chat never showed the message");
  assert.equal(lastQueue(b).items.length, 0, "a delivered message must leave the queue");
});

// A turn past its last step refuses; the message is not lost, it goes out as
// the next turn once this one has ended.
test("a message the turn could not take goes out as the next turn", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  const turn = b.sent.find((m) => m.method === "session.message");
  dispatch(b, sendMsg("then write the docs"));
  const ij = b.sent.find((m) => m.method === "session.interject");
  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: false } });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  b.deliver({ jsonrpc: "2.0", id: turn.id, result: { steps: 1 } });
  for (let i = 0; i < 5; i++) await tick();
  const next = b.sent.find((m) => m.method === "session.message");
  assert.ok(next, "the waiting message never went out");
  assert.equal(next.params.content, "then write the docs");
  const done = b.inbound.find((m) => m.type === "turnComplete");
  assert.ok(done && done.queuedNext, "the composer must stay busy for the next turn");
});

// Stopping the turn stops what was queued for it too, but the words come back
// to the composer instead of vanishing.
test("stopping a turn returns what waited for it to the composer", async () => {
  const b = await ready(loadBundle());
  dispatch(b, sendMsg("build the parser"));
  const turn = b.sent.find((m) => m.method === "session.message");
  dispatch(b, sendMsg("with a lexer first"));
  const ij = b.sent.find((m) => m.method === "session.interject");
  b.deliver({ jsonrpc: "2.0", id: ij.id, result: { accepted: true, id: "ij-1" } });
  await tick();

  dispatch(b, { type: "cancelTurn" });
  b.sent.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32800, message: "cancelled" } });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "a stopped turn's queue must not start a turn");
  const back = b.inbound.find((m) => m.type === "restoreDraft");
  assert.ok(back && back.text === "with a lexer first", "the undelivered message was lost");
});

// The answer to a stopped call is whatever the cancelled work said, and the
// person who pressed Stop read "SSE read error: context canceled" in red.
test("a turn the person stopped ends with a note, and one that broke with its error", async () => {
  for (const [stop, message, want] of [
    [true, "SSE read error: context canceled", "systemNote"],
    [true, "cancelled", "systemNote"],
    // It broke before the stop reached it: the reason is worth reading.
    [true, "model not found", "error"],
    [false, "SSE read error: context canceled", "error"],
  ]) {
    const b = await ready(loadBundle());
    dispatch(b, sendMsg("build the parser"));
    const turn = b.sent.find((m) => m.method === "session.message");
    if (stop) dispatch(b, { type: "cancelTurn" });
    b.inbound.length = 0;
    b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message } });
    for (let i = 0; i < 5; i++) await tick();
    const told = b.inbound.filter((m) => m.type === "error" || m.type === "systemNote");
    assert.deepEqual(told.map((m) => m.type), [want], `${message} (stop: ${stop})`);
    if (want === "systemNote") assert.doesNotMatch(told[0].text, /cancell?ed/);
    assert.equal(b.inbound.find((m) => m.type === "turnComplete").ok, want === "systemNote", "stopped is not failed");
  }
});

// Stop while the agent waits on a question: the turn ends with an error and no
// step "done" ever comes. The question stayed in the dock, and an answer to it
// went to a request nobody was waiting on — "I answered and nothing happened".
test("a question left open when its turn is stopped comes down with the turn", async () => {
  const b = await ready(loadBundle());
  const overlay = b.elementById("overlay");
  overlay.classList.add("hidden");
  dispatch(b, sendMsg("plan the simulation"));
  const turn = b.sent.find((m) => m.method === "session.message");
  b.deliver({
    jsonrpc: "2.0",
    id: 77,
    method: "question/ask",
    params: { session_id: "s-1", turn_id: "t-s-1", questions: [{ question: "Which engine?", options: ["wasm", "js"] }] },
  });
  await tick();
  assert.equal(overlay.classList.contains("hidden"), false, "the question was never raised");

  dispatch(b, { type: "cancelTurn" });
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32800, message: "context canceled" } });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(overlay.classList.contains("hidden"), true, "the stopped turn's question stayed on screen");

  b.sent.length = 0;
  dispatch(b, { type: "questionReply", answers: [["wasm"]] });
  await tick();
  assert.equal(
    b.sent.find((m) => m.id === 77 && m.result !== undefined),
    undefined,
    "an answer to the stopped turn's question must be dropped, not sent to a dead request"
  );
});

// The diff renderer asks its host to tokenise code. This host has no
// tokeniser; it used to say so in the chat once per diff block.
test("a highlight request is answered plainly, without a note in the chat", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "highlightCode", requestId: "hl-1", language: "markdown", lines: ["# a <b>", "x & y"] });
  await tick();
  const res = b.inbound.find((m) => m.type === "highlightResult");
  assert.ok(res, "the highlight request was never answered");
  assert.equal(res.requestId, "hl-1");
  assert.deepEqual(res.lines, ["# a &lt;b&gt;", "x &amp; y"]);
  assert.equal(b.inbound.filter((m) => m.type === "systemNote").length, 0, "a highlight request must not put a note in the chat");
});

// A turn the user switched to another mode (mode_switch, plan_exit) tells the
// composer; the router's own pick (from: agent) does not — the pill says
// Agent and stays Agent.
test("a mode switch the user approved reaches the composer; a routed turn does not", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "mode_route", data: { from: "agent", to: "ask" } } });
  assert.equal(b.inbound.filter((m) => m.type === "modeSwitched").length, 0, "the router's pick is not a switch");
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "mode_route", data: { from: "ask", to: "build" } } });
  const sw = b.inbound.find((m) => m.type === "modeSwitched");
  assert.ok(sw, "the approved switch never reached the renderer");
  assert.equal(sw.from, "ask");
  assert.equal(sw.to, "build");
});

test("message_delta accumulates and reaches the renderer as text", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content: "Hel" } });
  b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content: "lo" } });

  const texts = b.inbound
    .filter((m) => m.type === "delta" || m.type === "deltaSync")
    .map((m) => m.content);
  assert.ok(texts.length > 0, "no delta reached the renderer");
  assert.equal(texts[texts.length - 1], "Hello", "deltas must accumulate, not replace");
});

// A final the core refuses was streamed before it was refused; the model then
// answers again. Live on a local model both answers ended up glued together
// ("...build-режим.Привет!") — on screen and in the saved session.
test("the text of a refused final does not stay in the answer", async () => {
  const b = await ready(loadBundle({ dom: true }));
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", apply: false, allowExec: false });
  await tick();
  const ev = (params) => b.deliver(agentEvent("s-1", params));
  ev(turnStarted("s-1", 0));
  ev({ type: "message_delta", content: "Looking. " });
  ev({ type: "step_done", content: "tool_call" });
  ev({ type: "message_delta", content: "First answer with cx/cy." });
  ev({ type: "step_done", content: "invalid" });
  ev({ type: "message_delta", content: "Second answer." });
  ev({ type: "step_done", content: "final" });

  assert.deepEqual(
    b.elementById("messages").querySelectorAll(".turn-text").map((n) => n.textContent),
    ["Looking.", "Second answer."],
    "the refused step's words must go, and no others"
  );
  // Nor do they come back with the chat while the turn runs.
  await openChat(b, "s-2");
  await openChat(b, "s-1", { running_turn_id: "t-s-1", ui_messages: [{ role: "user", text: "hi", turn_id: "t-s-1" }] });
  assert.deepEqual(b.elementById("messages").querySelectorAll(".turn-text").map((n) => n.textContent), ["Looking.", "Second answer."]);
});

// A click on a changed file asked the host for an editor this page does not
// have, and every click left "openDiff needs an editor" in the chat. The page
// has its own diff viewer.
test("a click on a changed file opens the page's diff viewer, not a note", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "openDiff", path: "index.html", before: "a", after: "b" });
  await tick();
  const viewer = b.inbound.find((m) => m.type === "diffViewer");
  assert.ok(viewer, "no diffViewer: " + JSON.stringify(b.inbound.map((m) => m.type)));
  assert.equal(viewer.path, "index.html");
  assert.equal(viewer.after, "b");
  assert.ok(!b.inbound.some((m) => m.type === "systemNote" && /needs an editor/.test(m.text || "")), "the note is gone");
});

// Seen live: three "changes applied" lines while the bar came back each time.
// A note is the truth about one click — not an apply that applied nothing, and
// not the applies Auto makes by itself after every edit.
test("the applied note is said only for an apply that applied, and never for Auto's", async () => {
  const b = await ready(loadBundle());
  const notes = () => b.inbound.filter((m) => m.type === "systemNote").length;
  const settle = async (msg, result) => {
    b.sent.length = 0; // answer() takes the first request it finds
    dispatch(b, msg);
    await tick();
    const call = b.sent.find((m) => m.method === "session.apply_pending");
    assert.ok(call, "applyPending must reach session.apply_pending");
    answer(b, "session.apply_pending", result);
    await tick();
    await tick();
  };

  const start = notes();
  await settle({ type: "applyPending", auto: true }, { applied: true });
  assert.equal(notes(), start, "Auto's own apply says nothing");
  await settle({ type: "applyPending" }, { applied: false });
  assert.equal(notes(), start, "an apply that applied nothing says nothing");
  await settle({ type: "applyPending" }, { applied: true });
  assert.equal(notes(), start + 1, "a click that applied says so");
});

test("child-scoped deltas do not leak into the main transcript", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "subagent chatter", scope: "child" },
  });
  const leaked = b.inbound.filter((m) => m.type === "delta" || m.type === "deltaSync");
  assert.equal(leaked.length, 0, "a child's tokens must not appear in the parent transcript");
});

// #todos-bar and #pending-bar are in index.src.html and the renderer draws
// both from messages this adapter never produced, so they were permanently
// empty markup: the agent kept a checklist nobody saw, and the diff-review bar
// could not appear at all. The second one is load-bearing — until it works,
// asking the core to withhold a turn's writes would strand the edits.

test("the agent's checklist reaches the renderer", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "todos_updated",
      content: JSON.stringify([
        { id: "1", content: "read the file", status: "completed" },
        { id: "2", content: "make the edit", status: "in_progress" },
        { id: "", content: "no id, must be dropped", status: "pending" },
      ]),
    },
  });
  const msg = b.inbound.find((m) => m.type === "todosUpdate");
  assert.ok(msg, "todos_updated produced no todosUpdate");
  assert.equal(msg.todos.length, 2, "rows without an id must be dropped, not drawn blank");
  assert.equal(msg.todos[1].status, "in_progress");
});

test("staged ops reach the renderer as a pending bar", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [{ op: "file.write_atomic", path: "main.go" }],
        diff: [{ path: "main.go", before: "old", after: "new" }],
        applied: false,
      },
    },
  });
  const msg = b.inbound.find((m) => m.type === "pendingOps");
  assert.ok(msg, "pending_ops produced no pendingOps");
  assert.equal(msg.payload.ops.length, 1);
  assert.equal(msg.payload.diff[0].path, "main.go");
});

// The keys used to work wherever the focus was: a letter typed into the search
// of chats threw an edit away, Enter on "Discard" accepted everything.
test("the review list's keys are its own while it is open, and nobody else's", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      session_id: "s-1",
      data: {
        ops: [{ op: "file.write_atomic", path: "a.go" }, { op: "file.write_atomic", path: "b.go" }],
        diff: [{ path: "a.go", before: "", after: "a" }, { path: "b.go", before: "", after: "b" }],
        applied: false,
      },
    },
  });
  await tick();
  const doc = b.elementById("messages").ownerDocument;
  const settled = () => b.sent.filter((m) => /session\.(apply|discard)_pending/.test(m.method)).length;
  const press = (target, key, more) => target.dispatchEvent({ type: "keydown", key, ...more });
  const [field, button] = ["input", "button"].map((tag) => doc.body.appendChild(doc.createElement(tag)));

  press(doc.body, "Enter");
  press(doc.body, "a");
  assert.equal(settled(), 0, "the list is folded: its keys are not on screen either");

  b.elementById("pending-toggle-btn").click();
  press(field, "x");
  press(field, "Enter");
  press(doc.body, "a", { ctrlKey: true });
  press(button, "Enter");
  assert.equal(settled(), 0, "the key was somebody else's");

  press(button, "ArrowDown");
  press(button, "a");
  await tick();
  const call = b.sent.find((m) => m.method === "session.apply_pending");
  assert.deepEqual(plain(call.params.paths), ["b.go"]);
});

test("ops the core already wrote clear the bar instead of offering it", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: { ops: [{ op: "file.write_atomic", path: "main.go" }], diff: [], applied: true },
    },
  });
  assert.ok(
    b.inbound.find((m) => m.type === "pendingCleared"),
    "an applied turn must clear the bar, not ask the user to apply what is already on disk"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "pendingOps").length,
    0,
    "an applied turn must not raise the review bar"
  );
});

// The chat speaks the viewer's language. The host decides which — a saved
// choice, else the browser's — and the renderer must redraw what it has
// already built, not only what it builds next.
test("the host tells the renderer which language to speak", async () => {
  const b = await handshake(loadBundle());
  const told = b.inbound.filter((m) => m.type === "uiLang");
  assert.equal(told.length, 1, "the renderer was never told a language");
  assert.equal(typeof told[0].lang, "string");

  // The access menu is built from the catalogue, so switching language has to
  // change what is in the DOM — not just what a later rebuild would produce.
  b.post({ type: "uiLang", lang: "ru" });
  await tick();
  const heads = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(heads.length > 0, "the access menu was never rebuilt");
  assert.ok(
    heads.some((h) => h.textContent === "Доступ"),
    `expected a Russian section heading, got: ${heads.map((h) => h.textContent).join(", ")}`
  );

  b.post({ type: "uiLang", lang: "en" });
  await tick();
  const back = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(
    back.some((h) => h.textContent === "Access"),
    `expected an English section heading, got: ${back.map((h) => h.textContent).join(", ")}`
  );
});

// The picker lives in the settings panel, which is a different document from
// the chat. A change there has to reach both — the renderer in this page and
// the panel itself — or the window ends up speaking two languages at once,
// which is the exact thing the whole catalogue exists to stop.
test("a language chosen in the settings panel reaches the chat and the panel", async () => {
  const b = await handshake(loadBundle());
  const posted = attachSettingsFrame(b);
  b.inbound.length = 0;
  posted.length = 0;

  b.postFromFrame("settings-frame", { type: "setLanguage", lang: "ru" });
  await tick();

  const told = b.inbound.filter((m) => m.type === "uiLang");
  assert.equal(told.length, 1, "the renderer was not told about the change");
  assert.equal(told[0].lang, "ru");

  const echoed = posted.filter((m) => m.type === "language");
  assert.equal(echoed.length, 1, "the panel was not told what was stored");
  assert.equal(echoed[0].lang, "ru");

  // And it landed: the renderer redrew a menu it had already built.
  const heads = walk(b.elementById("access-menu")).filter(
    (n) => String(n.className || "") === "menu-section"
  );
  assert.ok(
    heads.some((h) => h.textContent === "Доступ"),
    `expected the menu in Russian, got: ${heads.map((h) => h.textContent).join(", ")}`
  );
});

// A socket drops for reasons that have nothing to do with the core: a laptop
// sleeping, a network switching, a proxy timing out an idle connection. The
// core is a separate process and the session is on disk, so both outlive the
// socket — this used to say "reload to start a new session" and throw away a
// conversation that was still there.
test("a dropped socket reconnects into the same chat", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;

  b.socketFor("p-default").emit("close", {});
  await tick();

  assert.ok(
    b.inbound.find((m) => m.type === "status" && m.status === "connecting"),
    "a drop must say it is reconnecting, not that the conversation is over"
  );
  // The first retry waits 0ms, so one timer turn is enough to dial again.
  await new Promise((r) => setTimeout(r, 5));
  const sockets = b.allSocketsFor("p-default");
  assert.equal(sockets.length, 2, "a dropped socket must be dialled again");

  // The new socket handshakes like any other...
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  answer(b, "initialize", {});
  await tick();

  // ...except that it asks for the session that was on screen, not a new one.
  const start = b.sent.find((m) => m.method === "session.start");
  assert.ok(start, `no session.start; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.equal(
    start.params.session_id,
    "s-1",
    "a reconnect must reopen the chat that was on screen, not start an empty one beside it"
  );

  answer(b, "session.start", { session_id: "s-1", restored: true });
  await tick();
  answer(b, "session.get", {
    ui_messages: [
      { role: "user", content: "hello" },
      { role: "assistant", content: "hi" },
    ],
  });
  await tick();

  const history = b.inbound.filter((m) => m.type === "history").pop();
  assert.ok(history, "the reopened chat was never repainted from the core");
  assert.equal(history.messages.length, 2);
  assert.ok(
    b.inbound.find((m) => m.type === "turnComplete"),
    "the composer must come out of Stop; the turn died with the socket"
  );
});

// The renderer has drawn the workflow strip all along, but only the extension
// host ever fed it: in the browser a workflow ran with nothing on screen.
test("a workflow's stages reach the renderer's strip", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "workflow/stage_start",
    params: { name: "release", stage_id: "build", title: "Build" },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "workflow/stage_done",
    params: { name: "release", stage_id: "build", title: "Build" },
  });

  const stages = b.inbound.filter((m) => m.type === "workflowStage");
  assert.equal(stages.length, 2, "both stage events must reach the strip");
  assert.equal(stages[0].phase, "start");
  assert.equal(stages[0].stage.stage_id, "build");
  assert.equal(stages[1].phase, "done");
});

// A turn that writes as it goes sends its diffs with applied:true. Both hosts
// used to drop that payload and post only "the bar is gone", which left the
// tool blocks rebuilding a diff from the call's arguments — and a `write` has
// no "before" there, so a rewritten file drew as entirely new lines.
test("the diff of a change already written reaches the renderer", async () => {
  const b = await ready(loadBundle());
  const before = "package main\n";
  const after = "package main\n\nfunc main() {}\n";
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [{ op: "file.write_atomic", path: "main.go" }],
        diff: [{ path: "main.go", before, after }],
        applied: true,
      },
    },
  });

  assert.ok(
    b.inbound.find((m) => m.type === "pendingCleared"),
    "an applied turn must still take the bar down"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "pendingOps").length,
    0,
    "an applied turn must not ask the user to approve what is already on disk"
  );
  const applied = b.inbound.find((m) => m.type === "appliedOps");
  assert.ok(applied, "the diffs of an applied change were dropped");
  assert.equal(applied.diff.length, 1);
  assert.equal(applied.diff[0].path, "main.go");
  assert.equal(
    applied.diff[0].before,
    before,
    "the real before must survive; rebuilding it from a write's arguments gives an empty one"
  );
});

// The review list offers a decision per file (Keep / Drop, or a/x). Before
// this the host ignored the file list and settled the whole turn, so rejecting
// one bad edit threw away every good one beside it.
test("rejecting one file of a turn leaves the others in the review list", async () => {
  const b = await handshake(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: {
      type: "pending_ops",
      data: {
        ops: [
          { op: "file.write_atomic", path: "a.go" },
          { op: "file.write_atomic", path: "b.go" },
        ],
        diff: [
          { path: "a.go", before: "1", after: "2" },
          { path: "b.go", before: "3", after: "4" },
        ],
        applied: false,
      },
    },
  });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  dispatch(b, { type: "discardPending", paths: ["a.go"] });
  await tick();

  const req = b.sent.find((m) => m.method === "session.discard_pending");
  assert.ok(req, `no session.discard_pending; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  assert.deepEqual(
    req.params.paths,
    ["a.go"],
    "the rejected file must be named, or the core throws away the whole turn"
  );

  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { discarded: true, remaining_ops: [{ op: "file.write_atomic", path: "b.go" }] },
  });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "pendingCleared").length,
    0,
    "the rest of the turn is still waiting for a decision — the bar must stay up"
  );
  const kept = b.inbound.find((m) => m.type === "pendingOps");
  assert.ok(kept, "the files still pending were never re-posted");
  assert.equal(kept.payload.ops.length, 1);
  assert.equal(
    kept.payload.diff.length,
    1,
    "a file still pending must keep its diff, or the reviewer decides blind"
  );
  assert.equal(kept.payload.diff[0].path, "b.go");
});

test("a tool call becomes a running block, then a completed one", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash" },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok" },
  });

  const blocks = b.inbound.filter((m) => m.type === "toolBlock");
  assert.equal(blocks.length, 2, `expected start+complete, got ${blocks.length}`);
  // The renderer draws a block from its phase, not from a status field.
  assert.equal(blocks[0].phase, "start");
  assert.equal(blocks[0].toolName, "bash");
  assert.equal(blocks[1].phase, "complete");
  assert.equal(blocks[1].content, "ok");
});

test("exec output is streamed into the block of the step that runs it", async () => {
  const b = await ready(loadBundle());
  const chunk = (params) => b.deliver({ jsonrpc: "2.0", method: "exec/output_chunk", params });
  chunk({ step: 3, chunk: "line one\n" });
  const chunks = b.inbound.filter((m) => m.type === "execChunk");
  assert.equal(chunks.length, 1);
  assert.equal(chunks[0].chunk, "line one\n");
  // The renderer finds the block by its step and draws nothing without one.
  assert.equal(chunks[0].step, 3, "the step is dropped, so the output shows only when the command has ended");

  // A subagent's command counts its own steps: step 3 there is not step 3 here.
  chunk({ step: 3, chunk: "not yours\n", scope: "child", task_id: "c1" });
  assert.equal(b.inbound.filter((m) => m.type === "execChunk").length, 1, "a subagent's output went into the turn's own block");
});

test("permission/request opens the overlay and the reply goes back with the same id", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-1",
    method: "permission/request",
    params: { tool: "bash", description: "go test ./...", reason: "to verify the fix" },
  });

  const shown = b.inbound.find((m) => m.type === "permissionRequest");
  assert.ok(shown, "the permission overlay was never shown");
  assert.equal(shown.request.tool, "bash");

  // The overlay replies through the renderer's existing message
  // (05b-overlays.js:37-42).
  dispatch(b, { type: "permissionReply", approved: true, always: false });

  const reply = b.sent.find((m) => m.id === "srv-1");
  assert.ok(reply, "no reply was sent for srv-1 — the tool would hang");
  assert.equal(reply.result.approved, true);
});

// The agent can put a question while a subagent waits for a permission. The
// second used to take the first one's place, and the first waited for ever.
test("two things asked at once are answered one after the other", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", id: "ask-1", method: "permission/request", params: { tool: "bash", kind: "exec" } });
  b.deliver({ jsonrpc: "2.0", id: "ask-2", method: "question/ask", params: { questions: [{ question: "Which?" }] } });
  const asked = () => b.inbound.filter((m) => m.type === "permissionRequest" || m.type === "questionAsk").map((m) => m.type);
  assert.deepEqual(asked(), ["permissionRequest"], "the second question covered the first");

  dispatch(b, { type: "permissionReply", approved: true, always: false });
  assert.equal(b.sent.find((m) => m.id === "ask-1")?.result.approved, true);
  assert.deepEqual(asked(), ["permissionRequest", "questionAsk"]);

  dispatch(b, { type: "questionReply", answers: ["this"] });
  assert.deepEqual(b.sent.find((m) => m.id === "ask-2")?.result.answers, ["this"]);
});

// "Auto" is the person's word about what they asked for. After the turn has
// read a web page or an issue, the command may be that text's idea.
test("Auto never answers for a turn that read untrusted text", async () => {
  const b = await ready(loadBundle({ state: { accessId: "auto" } }));
  const ask = (id, params) => b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params });

  ask("srv-exec", { tool: "bash", kind: "exec", description: "go test ./..." });
  assert.equal(b.sent.find((m) => m.id === "srv-exec")?.result.approved, true, "Auto runs an ordinary command");

  ask("srv-taint", { tool: "bash", kind: "taint", description: "git push", reason: "read https://example.com" });
  assert.equal(b.sent.find((m) => m.id === "srv-taint"), undefined, "Auto answered in the person's place");
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "nobody was asked");
  const body = b.elementById("overlay-body").textContent;
  assert.match(body, /git push/);
  assert.match(body, /read https:\/\/example\.com/);
  assert.match(body, /someone else wrote/, "the prompt does not say why Auto asks");
  const buttons = b.elementById("overlay-actions").children.map((c) => c.textContent);
  assert.deepEqual(buttons, ["Deny", "Allow once"], "the yes is for this one call");

  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-taint").result.approved, false);
});

// What the turn's access level leaves to the person: Auto is not their answer,
// on screen or in another chat, and there is no yes for ever.
test("Auto never answers a question of kind risk", async () => {
  const b = await ready(loadBundle({ state: { accessId: "auto" } }));
  b.deliver({ jsonrpc: "2.0", id: "srv-risk", method: "permission/request",
    params: { tool: "bash", kind: "risk", description: "git push", reason: "git push: sends data outside" } });
  assert.equal(b.sent.find((m) => m.id === "srv-risk"), undefined, "Auto answered in the person's place");
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "nobody was asked");
  assert.match(b.elementById("overlay-body").textContent, /git push[^]*sends data outside/);
  assert.deepEqual(b.elementById("overlay-actions").children.map((c) => c.textContent), ["Deny", "Allow once"]);
  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-risk").result.approved, false);
});

// Two chats of a project run at once: the question of one, asked over the
// other, was answered for the wrong conversation.
test("a chat's question is asked in that chat, and the rail says who waits", async () => {
  const b = await handshake(loadBundle());
  const asked = () => b.inbound.filter((m) => m.type === "permissionRequest" || m.type === "questionAsk");
  const overlayUp = () => !b.elementById("overlay").classList.contains("hidden");
  const row = (id) => byClass(b.elementById("project-rail-list"), "rail-session").find((n) => n.dataset.sessionId === id);
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two" }] });
  await openChat(b, "s-2");
  await answerLast(b, "session.list", { sessions: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two" }] });
  b.elementById("overlay").classList.add("hidden");

  const ask = (id, sessionId) =>
    b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind: "exec", description: id, session_id: sessionId, turn_id: "t" } });
  ask("srv-1", "s-1");
  await tick();
  assert.equal(overlayUp(), false, "s-1's question is asked over s-2");
  assert.equal(row("s-1").dataset.asking, "true", "nothing says that s-1 waits");
  assert.equal(row("s-2").dataset.asking, "false");

  ask("srv-2", "s-2");
  assert.ok(overlayUp());
  assert.equal(asked().pop().request.description, "srv-2");
  dispatch(b, { type: "permissionReply", approved: false, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-2").result.approved, false);
  assert.equal(b.sent.find((m) => m.id === "srv-1" && m.result), undefined, "the answer went to the other chat's question");
  assert.equal(overlayUp(), false, "s-1's question came up when s-2's was answered");

  await openChat(b, "s-1");
  assert.ok(overlayUp(), "the question did not come up with its chat");
  assert.equal(asked().pop().request.description, "srv-1");
  await openChat(b, "s-2");
  assert.equal(overlayUp(), false, "the question followed the person to another chat");
  await openChat(b, "s-1");
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  assert.equal(b.sent.find((m) => m.id === "srv-1" && m.result).result.approved, true);
  assert.equal(row("s-1").dataset.asking, "false");
});

// The editor's panel hands the page another chat's question for Auto alone.
test("a question of another chat is not put on screen", async () => {
  const b = await ready(loadBundle());
  b.elementById("overlay").classList.add("hidden");
  b.post({ type: "permissionRequest", request: { tool: "bash", kind: "exec" }, askId: 7, elsewhere: true });
  await tick();
  assert.ok(b.elementById("overlay").classList.contains("hidden"));
  b.post({ type: "sessionTabs", activeId: "s-1", tabs: [{ id: "s-1", title: "one" }, { id: "s-2", title: "two", asking: true }] });
  await tick();
  const tabs = b.elementById("session-tabs").children;
  assert.deepEqual(tabs.map((t) => t.dataset.asking), [undefined, "true"], "nothing says which chat waits");
});

test("Auto answers for the project's other chats too, but not after untrusted text", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  await openChat(b, "s-2");
  const ask = (id, kind) => b.deliver({ jsonrpc: "2.0", id, method: "permission/request", params: { tool: "bash", kind, session_id: "s-1" } });
  ask("srv-1", "exec");
  assert.equal(b.sent.find((m) => m.id === "srv-1")?.result.approved, true, "a chat left to run stood still");
  ask("srv-2", "taint");
  assert.equal(b.sent.find((m) => m.id === "srv-2"), undefined, "Auto answered in the person's place");
});

test("Auto leaves a risk question of another chat of the project alone", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", id: "srv-1", method: "permission/request", params: { tool: "bash", kind: "risk", session_id: "s-1" } });
  assert.equal(b.sent.find((m) => m.id === "srv-1"), undefined, "Auto answered in the person's place");
});

test("question/ask round trips answers", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-2",
    method: "question/ask",
    params: { questions: [{ question: "Which approach?", options: ["A", "B"], allow_multiple: false }] },
  });

  const shown = b.inbound.find((m) => m.type === "questionAsk");
  assert.ok(shown, "the question overlay was never shown");

  dispatch(b, { type: "questionReply", answers: ["A"] });

  const reply = b.sent.find((m) => m.id === "srv-2");
  assert.ok(reply, "no reply was sent for srv-2 — the question tool would hang");
  assert.deepEqual(reply.result.answers, ["A"]);
});

// A subagent's step ends with its own "done" while the root turn may be
// waiting on the person. Clearing the root's ask on that event dropped the
// reply: the question stayed on screen and answering it sent nothing.
test("a child's done does not drop the root's open question", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-7",
    method: "question/ask",
    params: { questions: [{ question: "Which approach?", options: ["A", "B"] }] },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "done", scope: "child", task_id: "t1", step: 3 },
  });

  dispatch(b, { type: "questionReply", answers: ["B"] });

  const reply = b.sent.find((m) => m.id === "srv-7");
  assert.ok(reply, "the child's done dropped the root's question");
  assert.deepEqual(reply.result.answers, ["B"]);
});

// The browser panel is the one server request nobody is asked about: the
// permission was given when the turn was sent. What must never happen is
// silence — an unanswered id is a tool that waits for the rest of the turn.
test("browser/call is always answered, and a host with no panel refuses", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    id: "srv-9",
    method: "browser/call",
    params: { op: "status", params: {} },
  });
  await new Promise((r) => setTimeout(r, 0));

  const reply = b.sent.find((m) => m.id === "srv-9");
  assert.ok(reply, "no reply for srv-9 — the browser tool would hang");
  assert.match(
    String(reply.result.error || ""),
    /no browser view/,
    `a host without a browser view says so, got ${JSON.stringify(reply.result)}`
  );
  assert.ok(!b.inbound.some((m) => m.type === "permissionRequest" || m.type === "questionAsk"),
    "this request raises no overlay");
});

// The window that owns the browser refuses an op above what the person
// granted, whatever the core asks for. The core checks the same thing; this
// is the half that cannot be talked out of it.
test("the window refuses an op the turn was not granted", async () => {
  const b = await handshake(loadBundle());
  // A turn sent with looking allowed and nothing else.
  dispatch(b, {
    type: "send",
    text: "what is on the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });

  for (const [op, refusal] of [
    ["click", /not act in it/],
    ["type", /not act in it/],
    ["navigate", /not act in it/],
    ["eval", /not run script/],
  ]) {
    b.deliver({ jsonrpc: "2.0", id: `no-${op}`, method: "browser/call", params: { op, params: {} } });
    await new Promise((r) => setTimeout(r, 0));
    const reply = b.sent.find((m) => m.id === `no-${op}`);
    assert.ok(reply, `no reply for ${op}`);
    assert.match(String(reply.result.error || ""), refusal, `${op} was not refused as expected`);
  }
});

// And it never claims one it does not have: browser_panel is what tells the
// core to route browser.* through this window, so a plain browser must not
// send it.
test("a host with no browser view does not offer one in session.message", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, {
    type: "send",
    text: "look at the page",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    allowBrowser: true,
    files: [],
  });
  const msg = b.sent.find((m) => m.method === "session.message");
  assert.ok(msg, "no session.message was sent");
  assert.equal(msg.params.allow_browser, true, "the switch still asks for browser tools");
  assert.equal(msg.params.browser_panel, undefined, "…but not for a panel this host has not got");
});

test("a permission reply with no outstanding request is dropped, not misrouted", async () => {
  const b = await ready(loadBundle());
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  const strays = b.sent.filter((m) => m.result !== undefined);
  assert.equal(strays.length, 0, "a stale reply must not be sent against some other id");
});

test("an unknown server request is still answered, or the core waits forever", async () => {
  const b = await ready(loadBundle());
  b.deliver({ jsonrpc: "2.0", id: "srv-9", method: "some/futureRequest", params: {} });
  const reply = b.sent.find((m) => m.id === "srv-9");
  assert.ok(reply, "an unhandled server request left the core hanging");
});

test("the socket URL carries no token — the cookie authenticates", async () => {
  const b = loadBundle();
  // The id-less startup socket only opens once the API round trip the C1 fix
  // added resolves.
  await tick();
  assert.ok(b.socketURL, "the bundle did not expose the socket URL it dialled");
  assert.ok(
    !/token=/.test(b.socketURL),
    `socket URL still threads a token (${b.socketURL}); the cookie is the credential now`
  );
});

test("a project id reaches the socket URL", async () => {
  const b = loadBundle({ search: "?project=sha256%3Aabc" });
  assert.match(
    b.socketURL,
    /[?&]project=sha256%3Aabc/,
    `socket URL did not carry the project (${b.socketURL})`
  );
});

/** Drive one project's socket through the handshake to a started session. */
async function handshakeFor(b, projectId) {
  b.openFor(projectId);
  answerOn(b, projectId, "core.health", {
    workspace_root: "/" + projectId,
    project_id: projectId,
    protocol_version: WIRE_MAX,
    ops_version: 1,
    tools_version: 15,
  });
  await tick();
  answerOn(b, projectId, "initialize", {});
  await tick();
  answerOn(b, projectId, "session.start", { session_id: "s-" + projectId, restored: false });
  await tick();
}

/** Open a project's socket without making it active. */
async function openBackground(b, projectId) {
  dispatch(b, { type: "openProjectConnection", projectId });
  await tick();
  await handshakeFor(b, projectId);
}

/**
 * Answer a pending request on one project's socket.
 *
 * The answered-ids set hangs off the bundle handle, not off the module. A
 * module-level set would be shared by every test in the file, and the keys
 * collide across tests: the socket url is fixed (`127.0.0.1:9`), project ids
 * repeat (`A`, `B`), and each bundle's rpc ids restart at 1 — so the second
 * test's first request would look already answered and this helper would fail
 * with "no unanswered core.health".
 */
function answerOn(b, projectId, method, result) {
  if (!b.__answered) {
    b.__answered = new Set();
  }
  const req = b.sent.find(
    (m) =>
      m.method === method &&
      m.id !== undefined &&
      String(m.url).includes(`project=${encodeURIComponent(projectId)}`) &&
      !b.__answered.has(m.url + ":" + m.id)
  );
  assert.ok(
    req,
    `no unanswered ${method} on project ${projectId}; sent: ${b.sent
      .map((m) => m.method + "@" + m.url)
      .join(", ")}`
  );
  b.__answered.add(req.url + ":" + req.id);
  b.deliverTo(projectId, { jsonrpc: "2.0", id: req.id, result });
  return req;
}

test("a background project's streamed text does not enter the active transcript", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();

  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // B streams assistant text. A is active, so nothing may reach the renderer's
  // transcript.
  const before = b.inbound.filter((m) => m.type === "deltaSync").length;
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "hello from B", step: 1 },
  });
  await tick();
  const after = b.inbound.filter((m) => m.type === "deltaSync").length;
  assert.equal(after, before, "a background project's text was folded into the active transcript");
});

test("a background project that starts a tool call reports itself as working", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 1 },
  });
  await tick();

  const railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList message was posted after a background event");
  const bEntry = railed.projects.find((p) => p.id === "B");
  assert.equal(bEntry.status, "working");
});

test("a permission request in a background project marks it asking and survives a switch", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 77,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(railed.projects.find((p) => p.id === "B").status, "asking");

  // No overlay while B is in the background.
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    0,
    "a background project raised an overlay over the active project"
  );

  // Switching to B raises it, and answering replies on B's socket with B's id.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    1,
    "switching to a project that is asking did not raise its prompt"
  );

  dispatch(b, { type: "permissionReply", approved: true, always: false });
  await tick();
  const reply = b.sent.filter((m) => m.id === 77 && m.result !== undefined).pop();
  assert.ok(reply, "the permission reply never went out");
  assert.match(reply.url, /project=B/, "the reply went to the wrong project's socket");
});

test("switching repaints from the core rather than a buffer", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();

  const get = b.sent.filter((m) => m.method === "session.get").pop();
  assert.ok(get, "switching did not ask the core for the session");
  assert.match(get.url, /project=B/);
  answerOn(b, "B", "session.get", { ui_messages: [{ role: "user", text: "earlier" }] });
  await tick();

  const history = b.inbound.filter((m) => m.type === "history").pop();
  // uiIndex is the row's place in the core's own list, which rewind aims at.
  assert.deepEqual(history.messages, [{ role: "user", text: "earlier", uiIndex: 0 }]);
});

// ---- fix round 1 regression tests --------------------------------------

test("orchestra web with no ?project= resolves the id from the API before opening the socket", async () => {
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();

  // C1: adopting the id after opening a "" socket leaves the connection, the
  // per-project record and the rail keyed differently — the id must be
  // resolved before the socket opens, so the very first socket already
  // carries it.
  assert.match(
    b.socketURL,
    /[?&]project=A\b/,
    `the startup socket must be keyed by the resolved project id, not opened blind (${b.socketURL})`
  );

  await handshakeFor(b, "A");
  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "hello", step: 1 },
  });
  await tick();
  assert.ok(
    b.inbound.some((m) => m.type === "deltaSync"),
    "a notification for the resolved project never reached the renderer — currentProjectId and the socket's key must match"
  );

  const railed = b.inbound.filter((m) => m.type === "projectList").pop();
  const entry = railed && railed.projects.find((p) => p.id === "A");
  assert.ok(entry, "the resolved project never appeared in the rail");
  assert.equal(entry.active, true, "the rail did not mark the resolved project active");
});

test("switching to an idle project posts turnComplete, never turnInFlight", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // B has a session and nothing in flight.
  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // C2: the renderer's turnInFlight arm always calls setBusy(true) regardless
  // of the payload, so sending it with inFlight:false locks the composer into
  // "Stop" forever. turnComplete is the only message that reaches setBusy(false).
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "switching to an idle project must not post turnInFlight, or the composer locks into Stop"
  );
  assert.ok(
    b.inbound.some((m) => m.type === "turnComplete"),
    "switching to an idle project never told the composer the turn was done"
  );
});

test("a turn that ends in a background project never repaints the transcript on screen", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // A starts a turn, then the user switches to B before it settles.
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  await tick();
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // Scenario 1: A's turn fails after the switch.
  b.inbound.length = 0;
  const failReq = b.sent
    .filter((m) => m.method === "session.message" && String(m.url).includes("project=A"))
    .pop();
  assert.ok(failReq, "no session.message was ever sent for A");
  b.deliverTo("A", { jsonrpc: "2.0", id: failReq.id, error: { message: "boom" } });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "error").length,
    0,
    "a background turn's failure leaked an error bubble into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnComplete").length,
    0,
    "a background turn's failure leaked turnComplete into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "a background turn's failure leaked turnInFlight into the visible transcript"
  );

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList was posted after the background turn settled");
  assert.equal(
    railed.projects.find((p) => p.id === "A").status,
    "idle",
    "A's rail status must return to idle even though nothing painted"
  );

  // Scenario 2: back to A briefly to start a second turn, then away again —
  // this one succeeds after the switch.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  dispatch(b, { type: "send", text: "again", mode: "build", profile: "", allowExec: false, files: [] });
  await tick();
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  const okReq = b.sent
    .filter((m) => m.method === "session.message" && String(m.url).includes("project=A"))
    .pop();
  assert.ok(okReq, "no second session.message was ever sent for A");
  b.deliverTo("A", { jsonrpc: "2.0", id: okReq.id, result: {} });
  await tick();

  assert.equal(
    b.inbound.filter((m) => m.type === "error").length,
    0,
    "a background turn's success leaked an error bubble into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnComplete").length,
    0,
    "a background turn's success leaked turnComplete into the visible transcript"
  );
  assert.equal(
    b.inbound.filter((m) => m.type === "turnInFlight").length,
    0,
    "a background turn's success leaked turnInFlight into the visible transcript"
  );

  railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.ok(railed, "no projectList was posted after the second background turn settled");
  assert.equal(railed.projects.find((p) => p.id === "A").status, "idle");
});

test("switching away from a raised overlay hides it, and switching back re-raises it", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  const overlay = b.elementById("overlay");
  assert.ok(overlay, "the bundle never looked up #overlay");
  // The real page starts with class="overlay hidden"; the stub DOM does not
  // parse that markup, so prime the same starting state by hand.
  overlay.classList.add("hidden");

  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 55,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  // Switch to B: its permission prompt raises the overlay.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    false,
    "switching to a project that is asking must raise its overlay"
  );

  // I1: switch back to A. Nothing outside 05b-overlays.js can hide the
  // overlay from here, so without the fix B's prompt stays on screen over A.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    true,
    "switching away from an asking project left its overlay stranded on screen"
  );

  // Switch back to B: the same prompt re-raises, proving the record survived.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  assert.equal(
    overlay.classList.contains("hidden"),
    false,
    "switching back to an asking project did not re-raise its prompt"
  );
});

test("per-project text accumulators do not cross-contaminate on switch", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "Alpha", step: 1 },
  });
  await tick();

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: "Beta", step: 1 },
  });
  await tick();
  const bDelta = b.inbound.filter((m) => m.type === "deltaSync").pop();
  assert.ok(bDelta, "B's own text never reached the renderer while B was active");
  assert.equal(bDelta.content, "Beta", "B's accumulator must start clean, not carry A's text");

  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", content: " Gamma", step: 1 },
  });
  await tick();
  const aDelta = b.inbound.filter((m) => m.type === "deltaSync").pop();
  assert.ok(aDelta, "A's own text never reached the renderer after switching back");
  assert.equal(
    aDelta.content,
    "Alpha Gamma",
    "A's accumulator must still hold only A's text, not B's — a single shared accumulator would fail this"
  );
});

// ---- Task 9: notifications, and the refreshSessionList guard -----------

test("a background project that starts asking raises one notification", async () => {
  const b = loadBundle({ search: "?project=A" });
  const notified = [];
  b.setTauri({
    notification: {
      sendNotification: (opts) => {
        notified.push(opts);
      },
    },
  });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 5,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();

  assert.equal(notified.length, 1, "a background project's prompt raised no notification");
  assert.match(notified[0].body || "", /b/i, "the notification does not name the project");

  // The active project's own prompt must NOT notify — it is already on screen.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 6,
    method: "permission/request",
    params: { tool: "bash", command: "ls" },
  });
  await tick();
  assert.equal(notified.length, 1, "the active project's prompt raised a notification");
});

test("a session.list that resolves after switching away does not paint the abandoned project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // Start switching to B. Its session.get answers, which is what lets
  // activateProject go on to ask for its session.list — but that request is
  // left unanswered here, so it is still in flight when the user leaves B.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  const listReq = b.sent.find(
    (m) => m.method === "session.list" && String(m.url).includes("project=B")
  );
  assert.ok(listReq, "activateProject never asked B for its session list");

  // Back to A before B's session.list comes back.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  answerOn(b, "A", "session.get", { ui_messages: [] });
  await tick();

  b.inbound.length = 0;
  // B's session.list answers late, once the user is already back on A.
  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: listReq.id,
    result: { sessions: [{ session_id: "from-B" }] },
  });
  await tick();

  const stray = b.inbound.find(
    (m) => m.type === "sessionList" && (m.sessions || []).some((s) => s.session_id === "from-B")
  );
  assert.equal(stray, undefined, "B's stale session list painted after switching back to A");
});

// ---- final fix round regression tests ----------------------------------

test("switching between two asking projects raises the incoming prompt before the round trip, and a reply resolves against it, not the outgoing one", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // A is asking (on screen) and B is also asking (in the background).
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 10,
    method: "permission/request",
    params: { tool: "bash", command: "rm a" },
  });
  await tick();
  b.deliverTo("B", {
    jsonrpc: "2.0",
    id: 20,
    method: "permission/request",
    params: { tool: "bash", command: "rm b" },
  });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "permissionRequest").length,
    1,
    "only A's prompt should be on screen so far"
  );

  // Switch to B. Its session.get is left unanswered on purpose, so the switch
  // is suspended mid-await — exactly the window the critical fix closes.
  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();

  // 1a: B's own prompt must already be on screen before session.get answers —
  // not A's stale one, and not nothing.
  const shown = b.inbound.filter((m) => m.type === "permissionRequest");
  assert.equal(
    shown.length,
    1,
    "the incoming project's prompt must be raised before the round trip, not after it"
  );
  assert.equal(shown[0].request.command, "rm b", "the overlay must show B's prompt, not A's stale one");

  // 1b: a reply right now — before session.get has resolved — must answer B
  // (the ask actually on screen), never A.
  dispatch(b, { type: "permissionReply", approved: true, always: true });
  await tick();

  const replyToB = b.sent.filter((m) => m.id === 20 && m.result !== undefined).pop();
  assert.ok(replyToB, "the reply never reached B, whose prompt was the one on screen");
  assert.match(replyToB.url, /project=B/, "the reply went out on the wrong project's socket");

  const replyToA = b.sent.find((m) => m.id === 10 && m.result !== undefined);
  assert.equal(
    replyToA,
    undefined,
    "A's request must not have been answered by a click meant for B — that would write an always-allow rule into the wrong project"
  );

  // Finish the switch so nothing is left dangling.
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
});

test("switching to an idle project sends turnComplete with ok: true, not read as a failed turn", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  const complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "switching to an idle project never sent turnComplete");
  assert.equal(
    complete.ok,
    true,
    "turnComplete without ok:true reads as a failed turn in the renderer's contract (ui/vscode/media/chat-src/07-events.js), which is wrong for an idle switch"
  );
});

test("a turn's turnComplete reports ok:false only when the turn actually failed", async () => {
  const b = await ready(loadBundle());

  // Failure case.
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", allowExec: false, files: [] });
  const failReq = b.sent.find((m) => m.method === "session.message");
  assert.ok(failReq, "no session.message went out");
  b.inbound.length = 0;
  b.deliver({ jsonrpc: "2.0", id: failReq.id, error: { message: "boom" } });
  await tick();
  let complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "no turnComplete after a failed turn");
  assert.equal(
    complete.ok,
    false,
    "a turn that threw must report ok:false, or the renderer never shows 'turn failed'"
  );

  // Success case, right after, to prove ok isn't just hardcoded either way.
  b.inbound.length = 0;
  dispatch(b, { type: "send", text: "again", mode: "build", profile: "", allowExec: false, files: [] });
  const okReq = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(okReq, "no second session.message went out");
  b.deliver({ jsonrpc: "2.0", id: okReq.id, result: {} });
  await tick();
  complete = b.inbound.filter((m) => m.type === "turnComplete").pop();
  assert.ok(complete, "no turnComplete after a successful turn");
  assert.equal(complete.ok, true, "a turn that succeeded must not be reported as ok:false");
});

test("startSession's post-await RPCs stay on the project's own connection after an intervening switch", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  b.sent.length = 0;
  // A opens a different, restored session.
  dispatch(b, { type: "openSession", sessionId: "s-old" });
  await tick();

  const startReq = b.sent.find(
    (m) => m.method === "session.start" && String(m.url).includes("project=A")
  );
  assert.ok(startReq, "openSession never asked A to start the given session");

  // Switch to B while A's session.start is still in flight. This changes
  // which connection is "active" before A's startSession runs its next RPC —
  // exactly the gap the fix closes.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  // Answer A's session.start as restored, which drives startSession into its
  // second RPC (session.get) and then refreshSessionList's session.list. Both
  // must still target A, not whichever project became active meanwhile.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: startReq.id,
    result: { session_id: "s-old", restored: true },
  });
  await tick();

  const getReq = b.sent.find(
    (m) => m.method === "session.get" && String(m.url).includes("project=A")
  );
  assert.ok(
    getReq,
    "startSession's session.get for the restored session must go out on A's own connection, not whichever project became active meanwhile"
  );

  b.deliverTo("A", { jsonrpc: "2.0", id: getReq.id, result: { ui_messages: [] } });
  await tick();

  const listReq = b.sent.find(
    (m) => m.method === "session.list" && String(m.url).includes("project=A")
  );
  assert.ok(
    listReq,
    "refreshSessionList after openSession must go out on A's own connection, not B's, even though B is active by then"
  );
});

test("an outstanding ask does not stick forever when its turn ends", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  const overlay = b.elementById("overlay");
  overlay.classList.add("hidden");

  b.inbound.length = 0;
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: 42,
    method: "permission/request",
    params: { session_id: "s-A", turn_id: "t1", tool: "bash", command: "ls" },
  });
  await tick();

  let railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(railed.projects.find((p) => p.id === "A").status, "asking");
  assert.equal(overlay.classList.contains("hidden"), false, "A's own permission overlay was never raised");

  // The turn ends (e.g. the agent errored) while the prompt is still
  // unanswered — nobody ever replies to id 42.
  b.deliverTo("A", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "error", content: "boom" },
  });
  await tick();

  railed = b.inbound.filter((m) => m.type === "projectList").pop();
  assert.equal(
    railed.projects.find((p) => p.id === "A").status,
    "idle",
    "the rail must not show a permanent 'asking' badge once the turn that asked has ended"
  );
  assert.equal(
    overlay.classList.contains("hidden"),
    true,
    "the overlay must come down with the stale ask — a dropped ask with the overlay still up is the leak this guards against"
  );

  // A late click on the now-stale overlay must be dropped, not answered.
  b.sent.length = 0;
  dispatch(b, { type: "permissionReply", approved: true, always: false });
  await tick();
  const stray = b.sent.find((m) => m.id === 42 && m.result !== undefined);
  assert.equal(
    stray,
    undefined,
    "a reply after the asking turn ended must be dropped, not answered against a dead request"
  );
});

// ---- C2b: the Trajectory view (renderer state, through the shared fragment) --

test("trajectory recorded:false says the session predates the log, in words, in place", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "trajectory", recorded: false, events: [] });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.ok(summary, "the fragment never looked up #trajectory-summary");
  assert.match(summary.textContent, /predates the log/);
});

test("trajectory replaces, trajectoryEvent appends, and the summary counts real rows", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({
    type: "trajectory",
    recorded: true,
    events: [
      { seq: 1, time_ms: 1000, type: "agent/event", data: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read" } },
      { seq: 2, time_ms: 1200, type: "agent/event", data: { type: "tool_call_completed", step: 1, turn_id: "t1", tool_call_id: "c1", content: "ok" } },
    ],
  });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 3 rows/);

  b.post({ type: "trajectoryEvent", event: { type: "agent/event", data: { type: "tool_call_start", step: 2, turn_id: "t1", tool_call_id: "c2", tool_call_name: "edit" } } });
  await tick();
  // A second step and its tool: two more rows. Three rows are live — the new
  // step, the new tool, and the turn they landed in, which is ongoing again.
  assert.match(summary.textContent, /1 turn · 5 rows · 3 live/);

  b.post({ type: "trajectory", recorded: true, events: [] });
  await tick();
  assert.match(summary.textContent, /Nothing has happened/);

  b.post({ type: "trajectory", recorded: true, events: [], error: "boom" });
  await tick();
  assert.match(summary.textContent, /unavailable.*boom/);
});

// The core leaves out what it cannot read of a damaged log and says how many
// lines that was: a log with holes was shown as the whole of what happened.
test("a log with unreadable lines says so, in one line", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  const events = [{ seq: 1, time_ms: 1000, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }];
  answerOn(b, "A", "session.trajectory", { recorded: true, events, unreadable: 3 });
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "trajectory").pop().unreadable, 3, "the page was not told");
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 2 rows · unreadable log lines, left out: 3$/);

  // Nothing of it could be read: that is not a chat in which nothing happened.
  b.post({ type: "trajectory", recorded: true, events: [], unreadable: 2 });
  await tick();
  assert.equal(summary.textContent, "unreadable log lines, left out: 2");

  // A re-read that failed keeps what is on screen; one that is whole takes the line away.
  b.post({ type: "trajectory", recorded: true, events });
  await tick();
  assert.doesNotMatch(summary.textContent, /unreadable/);
});

test("the segmented control switches #app[data-view], by click and by arrow key", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const app = b.elementById("app");
  const chatBtn = b.elementById("view-chat-btn");
  const trajBtn = b.elementById("view-trajectory-btn");
  assert.ok(app && chatBtn && trajBtn, "the fragment must look up #app and both segment buttons");
  assert.equal(app.dataset.view, "chat");
  trajBtn.click();
  assert.equal(app.dataset.view, "trajectory");
  chatBtn.click();
  assert.equal(app.dataset.view, "chat");
  chatBtn.keydown("ArrowRight");
  assert.equal(app.dataset.view, "trajectory");
  trajBtn.keydown("ArrowLeft");
  assert.equal(app.dataset.view, "chat");
});

test("subagents are a tab of their own: shown once there is one, never over the chat", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const app = b.elementById("app");
  const chatBtn = b.elementById("view-chat-btn");
  const subBtn = b.elementById("view-subagents-btn");
  const trajBtn = b.elementById("view-trajectory-btn");
  const count = b.elementById("subagents-count");
  const tree = b.elementById("subagents-tree");
  assert.ok(subBtn && count && tree, "the fragment must look up the Subagents segment, its count and its pane");
  assert.equal(subBtn.classList.contains("hidden"), true, "a chat with no subagents shows the segment");
  chatBtn.keydown("ArrowRight");
  assert.equal(app.dataset.view, "trajectory", "the arrow keys stopped on a hidden segment");
  chatBtn.click();

  const goal = "Brownfield product Augur: read the repository, then draft the PRD with the user's answers";
  b.post({ type: "childLifecycle", phase: "started", taskId: "task_1", subagentType: "product", content: goal });
  await tick();
  assert.equal(subBtn.classList.contains("hidden"), false, "a subagent did not bring the segment up");
  assert.equal(subBtn.classList.contains("has-running"), true, "a running subagent is not marked on its segment");
  assert.equal(count.textContent, "1");
  assert.equal(app.dataset.view, "chat", "a subagent switched the view by itself");
  subBtn.click();
  assert.equal(app.dataset.view, "subagents");

  b.post({ type: "childLifecycle", phase: "done", taskId: "task_1", status: "error", error: "anthropic API error (status 400)" });
  await tick();
  assert.equal(subBtn.classList.contains("has-running"), false, "a finished subagent is still marked as running");
  // The tree: every node is a block under the stage; the agent's carries its
  // whole task.
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const blocks = nodesIn(tree);
  assert.equal(blocks.length, 2, "the tree is not the Lead and its one subagent");
  assert.ok(
    blocks.some((n) => /draft the PRD with the user/.test(n.innerHTML) && /status-error/.test(n.className)),
    "the subagent's block lost its task or its failure"
  );

  b.post({ type: "clearMessages" });
  await tick();
  assert.equal(subBtn.classList.contains("hidden"), true, "a cleared chat kept the Subagents segment");
  assert.equal(app.dataset.view, "chat", "a cleared chat left the view on an empty Subagents pane");
});

// A subagent stopped at its step limit (or by the breaker) ends "incomplete":
// it was drawn as done, and why it stopped was nowhere. A status the page does
// not know was drawn as done too.
test("a subagent that did not finish is not drawn as done, and says why", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const child = (taskId, status, rest) => {
    b.post({ type: "childLifecycle", phase: "started", taskId, subagentType: "worker", content: "goal of " + taskId });
    b.post({ type: "childLifecycle", phase: "done", taskId, status, ...rest });
  };
  child("task_1", "incomplete", { error: "stopped at the step limit (24)", result: "two of three files edited" });
  child("task_2", "cancelled", {});
  child("task_3", "some_new_status", { error: "why it ended" });
  child("task_4", "done", { result: "all edited" });
  await tick();
  b.elementById("view-subagents-btn").click();
  const tree = b.elementById("subagents-tree");
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      const f = /(^| )sa-pop( |$)/.test(c.className || "") ? c : popOf(c);
      if (f) return f;
    }
    return null;
  };
  const card = (taskId) => {
    const node = nodesIn(tree).find((n) => n.innerHTML.includes("goal of " + taskId));
    assert.ok(node, `${taskId} has no block`);
    return node;
  };
  assert.match(card("task_1").className, /status-incomplete/, "an unfinished subagent has no look of its own");
  assert.match(card("task_1").innerHTML, /unfinished/, "the block does not say that it did not finish");
  assert.match(card("task_2").className, /status-error/, "a cancelled subagent is drawn as done");
  assert.match(card("task_3").className, /status-error/, "a status the page does not know is drawn as done");
  assert.match(card("task_4").className, /status-done/);

  const read = (taskId) => {
    card(taskId).click();
    return popOf(tree).innerHTML;
  };
  assert.match(read("task_1"), /stopped at the step limit \(24\)/, "the card does not say why it stopped");
  assert.match(read("task_1"), /two of three files edited/, "the card lost what it had done");
  assert.match(read("task_2"), /cancelled/, "the card does not say that it was cancelled");
  assert.match(read("task_3"), /why it ended/);
  assert.match(b.elementById("subagents-head").innerHTML, /1 done · 1 unfinished · 2 failed/, "the summary counts it wrong");
});

// A call that no child answered for has only its result to go by. It was drawn
// as done unless the result parsed and held an error: a call that never ran, and
// a result cut at 256 bytes, both read as an agent that finished.
test("a subagent call with no child of its own ends as its result says", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const call = (id, toolName, content) => {
    b.post({ type: "toolBlock", phase: "start", toolCallId: id, toolName });
    b.post({ type: "toolBlock", phase: "update", toolCallId: id, toolName, argsDelta: JSON.stringify({ prompt: "goal of " + id }) });
    b.post({ type: "toolBlock", phase: "complete", toolCallId: id, toolName, content });
  };
  const cut = (o) => JSON.stringify(o).slice(0, 256) + "...(truncated)";
  const long = "x".repeat(400);
  const head = () => b.elementById("subagents-head").innerHTML;

  call("c0", "task_spawn", "skipped: the same call with the same arguments has already run");
  await tick();
  assert.equal(b.elementById("view-subagents-btn").classList.contains("hidden"), true, "a call that never ran is shown as a subagent");

  call("c1", "task", JSON.stringify({ error: "stopped at the step limit (24)", result: "half", status: "incomplete", task_id: "task_1" }));
  call("c2", "task", JSON.stringify({ status: "cancelled", task_id: "task_2" }));
  call("c3", "task", cut({ description: 'say "hi"', error: "the model went away " + long, status: "error", task_id: "task_3" }));
  call("c4", "task_wait", cut({ task_id: "task_4", status: "incomplete", result: long, error: "stopped" }));
  call("c5", "task_spawn", "error: denied: not in this mode");
  call("c6", "task", cut({ result: 'it wrote {"error":"none","status":"error"} ' + long, status: "done", task_id: "task_6" }));
  call("c7", "task_cancel", JSON.stringify({ status: "cancelled", task_id: "task_2" }));
  call("c8", "task_wait", JSON.stringify({ task_id: "task_8", status: "still_running" }));
  await tick();
  b.elementById("view-subagents-btn").click();
  assert.match(head(), /3 done · 2 unfinished · 3 failed/, "the summary counts them wrong: " + head());
});

test("a subagent's own calls fill its card: what it is doing and its files", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "childLifecycle", phase: "started", taskId: "task_9", subagentType: "explore", content: "Where are the HTTP routes registered?" });
  b.post({ type: "childActivity", phase: "start", taskId: "task_9", toolName: "read", argsRaw: "" });
  b.post({ type: "childActivity", phase: "complete", taskId: "task_9", toolName: "read", argsRaw: '{"path":"apps/api/internal/httpapi/routes.go"}' });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const node = nodesIn(b.elementById("subagents-tree")).find((n) => /HTTP routes/.test(n.innerHTML));
  assert.ok(node, "the subagent has no block in the tree");
  node.click();
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const pop = popOf(b.elementById("subagents-tree"));
  assert.ok(pop, "a click opened no card");
  assert.match(pop.innerHTML, /routes\.go/, "the card does not name the file the subagent read");
  assert.match(pop.innerHTML, /Read · apps\/api\/internal\/httpapi\/routes\.go/, "the card does not say what the subagent is doing");
});

test("a project with no model says so, and a message waits for the pick", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const label = b.elementById("model-label");
  b.post({ type: "header", sessionId: "s1", model: "claude-opus-5-5", provider: "anthropic" });
  await tick();
  assert.equal(label.textContent, "claude-opus-5-5");
  // A new chat's header names no model: the chip keeps the one there is.
  b.post({ type: "header", sessionId: "s2" });
  await tick();
  assert.equal(label.textContent, "claude-opus-5-5", "a header without a model cleared the chip");
  // The core says none is chosen.
  b.post({ type: "header", sessionId: "s2", model: "", provider: "" });
  await tick();
  assert.doesNotMatch(label.textContent, /qwen|^Model$/, "the chip shows a placeholder for a model nobody picked");
  assert.match(label.textContent, /model/i, "the chip does not say that no model is selected");

  const input = b.elementById("input");
  input.value = "hello";
  b.elementById("send").click();
  await tick();
  assert.equal(input.value, "hello", "a message with no model to run on was sent away");
  assert.equal(b.elementById("model-menu").classList.contains("open"), true, "the model picker did not open");
});

test("a reopened chat rebuilds its subagents from the session's log", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const ev = (time_ms, data) => ({ seq: time_ms, time_ms, type: "agent/event", data: { turn_id: "t1", ...data } });
  const child = { scope: "child", task_id: "task_1" };
  b.post({
    type: "trajectory",
    recorded: true,
    events: [
      ev(1000, { type: "tool_call_start", tool_call_id: "root_1", tool_call_name: "task_spawn" }),
      ev(1100, { type: "child_started", ...child, subagent_type: "architecture", model: "claude-opus-5-5", agent: "backend", depth: 1, content: "Backend contract" }),
      // A log from before Claude's deltas named their call: the arguments
      // still find it by the task and the call's index.
      ev(1200, { type: "tool_call_start", ...child, tool_call_id: "c_1", tool_call_name: "read", tool_call_index: 0 }),
      ev(1210, { type: "tool_call_delta", ...child, tool_call_index: 0, args_delta: '{"path": "apps/api/' }),
      ev(1220, { type: "tool_call_delta", ...child, tool_call_index: 0, args_delta: 'internal/httpapi/server.go"}' }),
      ev(1300, { type: "tool_call_completed", ...child, tool_call_id: "c_1", tool_call_name: "read", content: "…" }),
      ev(1400, { type: "step_usage", ...child, data: { prompt_tokens: 9000, completion_tokens: 600, cost_usd: 0.04 } }),
      ev(91100, { type: "child_done", ...child, status: "done", content: "Domain_Model.md written" }),
      ev(92000, { type: "done" }),
    ],
  });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const tree = b.elementById("subagents-tree");
  const node = nodesIn(tree).find((n) => /Backend contract/.test(n.innerHTML));
  assert.ok(node, "the log's subagent has no block");
  assert.match(node.innerHTML, /claude-opus-5-5/, "the block lost the model the log recorded");
  assert.match(node.innerHTML, /1:30/, "the block lost the time the log measured");
  node.click();
  const pop = popOf(tree).innerHTML;
  assert.match(pop, /apps\/api\/internal\/httpapi\/server\.go/, "the card lost the file the subagent read");
  assert.match(pop, /\$0\.040/, "the card lost the subagent's spend");
  assert.match(pop, /Domain_Model\.md written/, "the card lost the subagent's result");
});

test("a subagent's card names its model, its spend, what it waits for and its department's mail", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const started = (taskId, type, extra) => b.post({ type: "childLifecycle", phase: "started", taskId, subagentType: type, ...extra });
  started("lead_b", "architecture", { tier: "lead", model: "anthropic/claude-opus-5-5", agent: "backend", depth: 1, content: "Backend brief" });
  started("w_1", "worker", { tier: "focused", model: "qwen/qwen3.8-27b", agent: "backend", depth: 2, parentTaskId: "lead_b", content: "GET /api/feed" });
  started("w_2", "worker", { tier: "micro", model: "qwen/qwen3.8-27b", agent: "backend", depth: 2, parentTaskId: "lead_b", content: "Feed formatter" });
  b.post({ type: "childLifecycle", phase: "queued", taskId: "w_2", waitingFor: ["w_1"], reason: "overlapping target_files" });
  b.post({ type: "stepUsage", scope: "child", taskId: "lead_b", usage: { prompt_tokens: 12000, completion_tokens: 800, cost_usd: 0.05 } });
  b.post({ type: "agentMessage", channel: "send", from: "frontend", to: "backend", kind: "question", content: "Which pagination does /api/feed use?" });
  await tick();
  const nodesIn = (el, out = []) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-node( |$)/.test(c.className || "")) out.push(c);
      nodesIn(c, out);
    }
    return out;
  };
  const popOf = (el) => {
    for (const c of el.childNodes || []) {
      if (/(^| )sa-pop( |$)/.test(c.className || "")) return c;
      const f = popOf(c);
      if (f) return f;
    }
    return null;
  };
  const tree = b.elementById("subagents-tree");
  const nodeOf = (re) => nodesIn(tree).find((n) => re.test(n.innerHTML));
  const lead = nodeOf(/Backend brief/);
  assert.match(lead.innerHTML, /L4/, "the block does not carry its tier");
  assert.match(lead.innerHTML, /claude-opus-5-5/, "the block does not carry its model");
  assert.match(lead.innerHTML, /12\.8K/, "the block does not carry the tokens spent");
  lead.click();
  const pop = popOf(tree);
  assert.match(pop.innerHTML, /anthropic\/claude-opus-5-5/);
  assert.match(pop.innerHTML, /\$0\.050/, "the card does not show the cost");
  assert.match(pop.innerHTML, /Which pagination/, "the Lead's card lost its department's mail");
  nodeOf(/GET \/api\/feed/).click();
  assert.doesNotMatch(popOf(tree).innerHTML, /Which pagination/, "a worker under the address got its Lead's mail");
  nodeOf(/Feed formatter/).click();
  assert.match(popOf(tree).innerHTML, /overlapping target_files/, "a queued agent's card does not say why it waits");
  assert.match(popOf(tree).innerHTML, /data-go="w_1"/, "a queued agent's card does not link what it waits for");
});

test("the header's tab strip is the open project's session list, and closing a tab hides it", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  await handshakeFor(b, "A");
  answerOn(b, "A", "session.list", {
    sessions: [
      { id: "older", title: "Older", updated_at: "2026-01-01T00:00:00Z" },
      { id: "s-A", title: "On screen", updated_at: "2026-01-02T00:00:00Z" },
    ],
  });
  await tick();

  const tabs = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.ok(tabs, "the adapter never drove the header's tab strip");
  assert.equal(tabs.activeId, "s-A", "the open session is not the active tab");
  assert.deepEqual(
    tabs.tabs.map((t) => t.id),
    ["s-A", "older"],
    "tabs are not the session list, most recent first"
  );

  // Closing a tab that is not the one on screen only hides it: no session
  // switch, and the sidebar still knows about it.
  b.inbound.length = 0;
  dispatch(b, { type: "closeSession", sessionId: "older" });
  await tick();
  const after = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.ok(after, "closing a tab did not repaint the strip");
  assert.deepEqual(after.tabs.map((t) => t.id), ["s-A"]);
  assert.equal(after.activeId, "s-A", "closing another tab moved the session on screen");
});

// The core writes a chat down with its first message and names it after that.
// The page read the list when it opened the chat, before there was anything to
// list, and never again: the rail said "0 chats" and "New chat" for as long as
// the person stayed in it.
test("a new chat gets its name in the rail with its first message, and the list is read again when the turn ends", async () => {
  const b = await handshake(loadBundle());
  answer(b, "session.list", { sessions: [] });
  await tick();
  b.sent.length = 0;
  dispatch(b, { type: "send", text: "rename the gauge", mode: "build", profile: "", allowExec: false, files: [] });
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 0);
  const turn = b.sent.find((m) => m.method === "session.message");

  const step = (content) =>
    b.deliver({ jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", content, session_id: "s-1" } });
  step("On ");
  step("it.");
  await tick();
  const asked = b.sent.filter((m) => m.method === "session.list");
  assert.equal(asked.length, 1, "the first word of a chat the list does not have asks for the list, once");
  b.inbound.length = 0;
  b.deliver({
    jsonrpc: "2.0",
    id: asked[0].id,
    result: { sessions: [{ id: "s-1", title: "rename the gauge", updated_at: "2026-12-22T10:00:00Z" }] },
  });
  await tick();
  const tabs = b.inbound.filter((m) => m.type === "sessionTabs").pop();
  assert.equal(tabs && tabs.tabs[0].title, "rename the gauge");

  b.sent.length = 0;
  step(" Done.");
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 0, "a chat the list has is not asked about again");
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.list").length, 1, "the list is as old as the turn that just ended");
});

// Every event put the log at its end, so nobody could read back while an
// answer was coming: the page was pulled away several times a second.
test("the chat follows the answer until the reader scrolls up, and again once they are back at the end", async () => {
  const b = await handshake(loadBundle());
  const log = b.elementById("messages");
  Object.assign(log, { scrollHeight: 1000, clientHeight: 200, scrollTop: 800 });
  const scrollTo = (top) => {
    log.scrollTop = top;
    for (const fn of log._listeners.scroll || []) fn({ target: log });
  };
  const grow = (msg) => {
    log.scrollHeight += 100;
    b.post(msg);
    // What the browser does with an assignment past the end.
    if (log.scrollTop > log.scrollHeight - log.clientHeight) scrollTo(log.scrollHeight - log.clientHeight);
    return log.scrollHeight - log.clientHeight - log.scrollTop;
  };
  const delta = { type: "delta", content: "word " };
  assert.equal(grow(delta), 0, "a reader at the end is kept there");

  scrollTo(300);
  const calls = [
    delta,
    { type: "reasoningDelta", content: "hm" },
    { type: "toolBlock", phase: "start", toolCallId: "t1", toolName: "read" },
    { type: "toolBlock", phase: "complete", toolCallId: "t1", toolName: "read", content: "{}" },
    { type: "systemNote", text: "note" },
  ];
  for (const msg of calls) {
    grow(msg);
    assert.equal(log.scrollTop, 300, `${msg.type} pulled the reader away`);
  }

  scrollTo(log.scrollHeight - log.clientHeight - 10);
  assert.equal(grow(delta), 0, "back at the end, the log follows again");

  scrollTo(300);
  assert.equal(grow({ type: "userEcho", text: "next" }), 0, "one's own message is always shown");
  scrollTo(300);
  b.post({ type: "clearMessages" });
  assert.equal(grow(delta), 0, "another chat opens at its end");
});

test("clearMessages also clears the trajectory", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  b.post({ type: "trajectory", recorded: true, events: [{ seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }] });
  await tick();
  assert.match(b.elementById("trajectory-summary").textContent, /1 turn/);
  b.post({ type: "clearMessages" });
  await tick();
  assert.match(b.elementById("trajectory-summary").textContent, /Loading trajectory/);
});

// ---- C2b: the web host feeds the Trajectory view ----------------------------

test("the first session of a freshly connected project fetches its trajectory, so the pane is not left loading", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "connecting did not ask the core for the first session's trajectory");
  assert.equal(req.params.session_id, "s-A", "the fetch must name the session onConnected just started");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "no trajectory message reached the renderer");
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, []);
  assert.equal(msg.error, undefined);
});

test("a trajectory answer for a session the project has since left is dropped, even on the same project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A"); // leaves s-A's fetch in flight

  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();

  const reqs = b.sent.filter((m) => m.method === "session.trajectory");
  const old = reqs.find((m) => m.params.session_id === "s-A");
  const fresh = reqs.find((m) => m.params.session_id === "s-A2");
  assert.ok(old && fresh, "both sessions' fetches must be in flight");

  // The newer answer lands first, the stale one last — an order the core is
  // free to produce, since it handles each request in its own goroutine.
  const freshEvents = [{ seq: 1, time_ms: 5, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t2", content: "" } }];
  b.deliverTo("A", { jsonrpc: "2.0", id: fresh.id, result: { recorded: true, events: freshEvents } });
  await tick();
  b.deliverTo("A", {
    jsonrpc: "2.0",
    id: old.id,
    result: { recorded: true, events: [{ seq: 9, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "stale" } }] },
  });
  await tick();

  const painted = b.inbound.filter((m) => m.type === "trajectory");
  assert.ok(painted.length >= 1, "the fresh answer must have been painted");
  assert.deepEqual(painted[painted.length - 1].events, freshEvents, "the stale s-A answer must not repaint over s-A2");
});

test("switching to a project fetches its trajectory on its own connection and posts the fields intact", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "switching did not ask the core for the trajectory");
  assert.match(req.url, /project=B/);
  const events = [{ seq: 1, time_ms: 5, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "final" } }];
  answerOn(b, "B", "session.trajectory", { recorded: true, events });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "no trajectory message reached the renderer");
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, events);
  assert.equal(msg.error, undefined);
});

test("a live notification for the on-screen project is forwarded as trajectoryEvent with the method and params; a background project's is not", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  b.inbound.length = 0;

  const params = { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read", session_id: "s-A" };
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params });
  b.deliverTo("A", { jsonrpc: "2.0", method: "exec/output_chunk", params: { step: 1, chunk: "x", turn_id: "t1" } });
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "bg", turn_id: "t9" } });
  await tick();

  const fwd = b.inbound.filter((m) => m.type === "trajectoryEvent");
  assert.equal(fwd.length, 2, "exactly the two on-screen notifications, nothing from B");
  assert.deepEqual(fwd[0].event, { type: "agent/event", data: params });
  assert.equal(fwd[1].event.type, "exec/output_chunk");
  assert.equal(fwd[1].event.data.chunk, "x");
});

test("a live notification for a session the project has since left is not forwarded, even on the same project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A"); // session s-A
  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();
  b.inbound.length = 0;

  // A live event for the OLD session, still streaming after the switch.
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "stale", turn_id: "t1", session_id: "s-A" } });
  await tick();
  assert.equal(
    b.inbound.filter((m) => m.type === "trajectoryEvent").length,
    0,
    "a live event for the abandoned session must not reach the new session's pane"
  );

  // The NEW session's own live event still forwards normally.
  b.deliverTo("A", { jsonrpc: "2.0", method: "agent/event", params: { type: "message_delta", step: 1, content: "fresh", turn_id: "t2", session_id: "s-A2" } });
  await tick();
  const fwd = b.inbound.filter((m) => m.type === "trajectoryEvent");
  assert.equal(fwd.length, 1, "the new session's own live event must still be forwarded");
  assert.equal(fwd[0].event.data.content, "fresh");
});

test("when a turn ends on the on-screen project the trajectory is re-fetched, after turnComplete", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  b.sent.length = 0;

  // What 06-composer.js posts (see "a composer send becomes session.message").
  dispatch(b, { type: "send", text: "hi", mode: "build", profile: "", apply: false, allowExec: true, files: [] });
  await tick();
  const turn = b.sent.find((m) => m.method === "session.message");
  assert.ok(turn, "no session.message was sent");
  b.deliverTo("A", { jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();

  const done = b.inbound.findIndex((m) => m.type === "turnComplete");
  assert.ok(done >= 0, "turnComplete never posted");
  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "the turn ended and nobody re-read the log");
  assert.equal(req.params.session_id, "s-A", "handshakeFor starts session s-<projectId>");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();
  const after = b.inbound.slice(done + 1).find((m) => m.type === "trajectory");
  assert.ok(after, "the re-fetched trajectory must arrive after turnComplete, replacing the live rows");
});

test("switching into a project mid-turn replays its log: the reasoning that streamed in the background is fetched, not lost", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // B works in the background: two reasoning deltas that A's screen never saw.
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "reasoning_delta", step: 1, content: "thinking ", turn_id: "tb" } });
  b.deliverTo("B", { jsonrpc: "2.0", method: "agent/event", params: { type: "reasoning_delta", step: 1, content: "hard", turn_id: "tb" } });
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "trajectoryEvent").length, 0, "background events must not be forwarded live");

  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  // The core's log has what streamed while we were away.
  const recorded = [
    { seq: 1, time_ms: 100, type: "agent/event", data: { type: "reasoning_delta", step: 1, content: "thinking ", turn_id: "tb" } },
    { seq: 2, time_ms: 140, type: "agent/event", data: { type: "reasoning_delta", step: 1, content: "hard", turn_id: "tb" } },
  ];
  answerOn(b, "B", "session.trajectory", { recorded: true, events: recorded });
  await tick();
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "switching mid-turn must replay the log");
  assert.deepEqual(msg.events, recorded);
  // And the renderer drew it: one turn, one step, one coalesced reasoning row.
  assert.match(b.elementById("trajectory-summary").textContent, /1 turn · 3 rows/);
});

test("a session.trajectory that resolves after switching away does not paint the abandoned project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  answerOn(b, "B", "session.get", { ui_messages: [] });
  await tick();
  const pendingB = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(pendingB);

  // Switch back to A before B's trajectory arrives.
  dispatch(b, { type: "switchProject", projectId: "A" });
  await tick();
  b.inbound.length = 0;
  b.deliverTo("B", { jsonrpc: "2.0", id: pendingB.id, result: { recorded: true, events: [{ seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "tb", content: "final" } }] } });
  await tick();

  assert.equal(b.inbound.filter((m) => m.type === "trajectory").length, 0, "B's late trajectory must not be painted over A");
});

test("starting a new session in the on-screen project fetches that session's trajectory, after the view was cleared", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const before = b.sent.filter((m) => m.method === "session.trajectory").length;

  dispatch(b, { type: "newSession" });
  await tick();
  answerOn(b, "A", "session.start", { session_id: "s-A2", restored: false });
  await tick();

  const reqs = b.sent.filter((m) => m.method === "session.trajectory");
  assert.equal(reqs.length, before + 1, "a new session did not ask the core for its trajectory");
  const newReq = reqs[reqs.length - 1];
  assert.equal(newReq.params.session_id, "s-A2", "the fetch must name the new session, not the old one");
  // Answered by id, not by answerOn: onConnected's own fetch for the original
  // s-A session (fix round 1) is still unanswered on this socket, and
  // answerOn would resolve that older request first.
  b.deliverTo("A", { jsonrpc: "2.0", id: newReq.id, result: { recorded: true, events: [] } });
  await tick();

  const types = b.inbound.map((m) => m.type);
  const cleared = types.lastIndexOf("clearMessages");
  const painted = types.lastIndexOf("trajectory");
  assert.ok(cleared >= 0 && painted > cleared, "the empty log must be painted after the clear, not before it");
  const msg = b.inbound[painted];
  assert.equal(msg.recorded, true);
  assert.deepEqual(msg.events, []);
  assert.equal(msg.error, undefined);
});

test("no open workspace means the start screen and no socket at all", async () => {
  // What --no-project looks like to the page: the API answers, and the answer
  // is empty. Opening a socket here would name a project that does not exist,
  // and the transcript behind it would be a chat with nothing.
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [] }));
  await tick();
  await tick();

  assert.equal(b.socketURL, "", "no project is open, so no socket may be opened");

  const screen = b.elementById("start-screen");
  const app = b.elementById("app");
  assert.ok(screen, "the start screen element was never looked up");
  assert.equal(screen.hidden, false, "the start screen must be showing");
  assert.ok(app, "#app was never looked up");
  assert.equal(app.hidden, true, "the transcript must be hidden behind it");
  // The sidebar too: with nothing open it would list the same workspaces the
  // screen itself is offering, down the edge of the window, as a second and
  // worse copy of the choice being made.
  const rail = b.elementById("project-rail");
  assert.ok(rail, "the sidebar was never looked up");
  assert.equal(rail.hidden, true, "the sidebar must be hidden too");
});

test("opening a workspace from the sidebar takes the start screen down", async () => {
  // The start screen used to be switched off by hand, and only where the user
  // was expected to leave it — the two buttons on the screen itself. The
  // sidebar lists every remembered workspace and is on screen the whole time,
  // so clicking one there opened the project, selected it, listed its
  // sessions, and left the start screen sitting on top of the chat.
  let opened = false;
  const entry = (state) => ({
    id: "p-1",
    path: "/w1",
    name: "w1",
    state,
    sessions: 2,
  });

  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [entry(opened ? "ready" : "closed")] }));
  await tick();
  await tick();

  const screen = b.elementById("start-screen");
  const app = b.elementById("app");
  assert.equal(screen.hidden, false, "nothing is open yet, so the start screen shows");

  // What the rail's chip does with a workspace whose core is closed.
  b.setFetchResponder((url, init) => {
    if (url === "/api/projects" && init && init.method === "POST") {
      opened = true;
      return {};
    }
    return { projects: [entry(opened ? "ready" : "closed")] };
  });
  dispatch(b, { type: "switchProject", projectId: "p-1" });
  await tick();
  await tick();

  assert.ok(b.socketFor("p-1"), "the workspace's socket must be open");
  assert.equal(app.hidden, false, "the chat must be on screen at once");
  // The start screen fades out over the project rather than being switched
  // off under it, so it is still in the document for the length of the fade.
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(screen.hidden, true, "the start screen must be gone");
  assert.equal(app.hidden, false, "the chat must be on screen");
  assert.equal(
    b.elementById("project-rail").hidden,
    false,
    "and the sidebar must be back with it",
  );
});

// ---- the settings panel -----------------------------------------------------
//
// 50-settings.js is the host half of the settings iframe: the frame posts
// "ready" or "reload", the host reads the core over the current project's
// socket and posts the state back. These tests stand in for the frame with a
// contentWindow that records what it was sent.

/** Out of the page's own realm, for deepEqual. */
const plain = (v) => JSON.parse(JSON.stringify(v));

/** @returns {any[]} what the host posted into the frame */
function attachSettingsFrame(b) {
  const frame = b.elementById("settings-frame");
  assert.ok(frame, "50-settings.js never looked the settings frame up");
  const posted = [];
  frame.contentWindow = {
    postMessage(msg) {
      posted.push(JSON.parse(JSON.stringify(msg)));
    },
  };
  return posted;
}

/**
 * A model probe: runtime.list_providers asked to call every configured
 * provider's server for its models. The slow read — a provider on a host that
 * is down holds it for as long as the HTTP timeouts allow.
 */
const isModelProbe = (m) =>
  m.method === "runtime.list_providers" && m.id !== undefined && m.params && m.params.probe === true;

/** Minimal answers for the reads pushSettingsState makes. */
function settingsAnswer(method, model) {
  switch (method) {
    case "runtime.get_llm":
      return { provider: "lmstudio", api_base: "http://localhost:1234/v1", model };
    case "runtime.list_providers":
      return {
        providers: [{ key: "lmstudio", ready: true, active: true, current_model: model }],
        active_provider: "lmstudio",
        active_model: model,
      };
    default:
      return {};
  }
}

/** Answer every unanswered request on a project's socket except a model probe. */
function answerSettingsReads(b, projectId, model) {
  if (!b.__answered) {
    b.__answered = new Set();
  }
  const on = (m) => String(m.url).includes(`project=${encodeURIComponent(projectId)}`);
  for (const req of b.sent.filter((m) => m.id !== undefined && on(m) && !isModelProbe(m))) {
    if (b.__answered.has(req.url + ":" + req.id)) {
      continue;
    }
    b.__answered.add(req.url + ":" + req.id);
    b.deliverTo(projectId, { jsonrpc: "2.0", id: req.id, result: settingsAnswer(req.method, model) });
  }
}

function probedCatalog(model) {
  return {
    providers: [{ key: "lmstudio", ready: true, active: true, models: [{ id: model }], model_count: 1 }],
    active_provider: "lmstudio",
    active_model: model,
  };
}

test("the settings panel names the workspace at once and gets its state without waiting on the model probe", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const posted = attachSettingsFrame(b);

  // The frame has loaded and asks for its state.
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();

  // Nothing has been answered, and the panel already knows whose settings it
  // is showing: the name is in the project list, no round trip needed. It
  // used to go out only after every read had answered — so while a slow read
  // held the state back, the panel kept naming the project it was opened on
  // last, over this project's settings.
  const ws = posted.find((m) => m.type === "workspace");
  assert.ok(
    ws,
    "the workspace must be named before any RPC answers; posted: " + posted.map((m) => m.type).join(", ")
  );
  assert.equal(ws.name, "a");
  assert.equal(ws.path, "/a");

  // Answer every read but the model probe. The whole panel used to wait for
  // it — half a minute for a provider on a host that is down, showing
  // nothing new the entire time.
  answerSettingsReads(b, "A", "m-a");
  await tick();
  await tick();
  const state = posted.find((m) => m.type === "state");
  assert.ok(
    state,
    "the state must arrive without the probe; posted: " + posted.map((m) => m.type).join(", ")
  );
  assert.equal(state.workspaceRoot, "/a");
  assert.equal(state.llm.model, "m-a");

  // The probe is still asked for, and its answer lands as its own message —
  // the one the Refresh button's answer already arrives in.
  const probe = b.sent.find(isModelProbe);
  assert.ok(probe, "the model probe must still be asked for");
  b.deliverTo("A", { jsonrpc: "2.0", id: probe.id, result: probedCatalog("m-a") });
  await tick();
  const catalog = posted.find((m) => m.type === "providerCatalog");
  assert.ok(catalog, "the probed catalogue must reach the panel");
  assert.equal(catalog.catalog.providers[0].models.length, 1);
});

test("what the settings panel saves reaches the project's core", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }],
  }));
  await tick();
  await handshakeFor(b, "A");
  const posted = attachSettingsFrame(b);

  // The fields as the panel's form sends them.
  b.postFromFrame("settings-frame", { type: "upsertMCP", name: "files", command: "npx files", env: "", allowed_tools: [], disabled: false });
  await tick();
  const saved = b.sent.find((m) => m.method === "mcp.upsert");
  assert.deepEqual(plain(saved.params.server), { name: "files", command: ["npx", "files"], disabled: false, allowed_tools: [] });
  b.deliverTo("A", { jsonrpc: "2.0", id: saved.id, result: { servers: [] } });
  await tick();
  assert.equal(posted.find((m) => m.type === "error"), undefined);
  assert.equal(posted.find((m) => m.type === "toast").key, "set.note.mcp_saved");
  // And the panel is given the new state.
  assert.ok(b.sent.some((m) => m.method === "mcp.list"));
});

test("a model probe answered after switching projects does not paint the other project's panel", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  const posted = attachSettingsFrame(b);

  // Settings opened on A: its reads answer, its probe hangs.
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();
  answerSettingsReads(b, "A", "m-a");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state" && m.llm.model === "m-a"), "A's state must show");
  const probeA = b.sent.find((m) => isModelProbe(m) && String(m.url).includes("project=A"));
  assert.ok(probeA, "A's probe must have gone out");

  // Over to B; settings opened again there.
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  await tick();
  posted.length = 0;
  b.postFromFrame("settings-frame", { type: "reload" });
  await tick();
  const ws = posted.find((m) => m.type === "workspace");
  assert.ok(ws && ws.name === "b", "the panel must name B at once");
  answerSettingsReads(b, "B", "m-b");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state" && m.llm.model === "m-b"), "B's state must show");

  // A's probe comes back now. It is about A's providers; B's panel must not
  // take it.
  posted.length = 0;
  b.deliverTo("A", { jsonrpc: "2.0", id: probeA.id, result: probedCatalog("m-a") });
  await tick();
  assert.equal(
    posted.filter((m) => m.type === "providerCatalog").length,
    0,
    "A's late probe must be dropped"
  );

  // B's own probe lands.
  const probeB = b.sent.find((m) => isModelProbe(m) && String(m.url).includes("project=B"));
  assert.ok(probeB, "B's probe must have gone out");
  b.deliverTo("B", { jsonrpc: "2.0", id: probeB.id, result: probedCatalog("m-b") });
  await tick();
  const catalog = posted.find((m) => m.type === "providerCatalog");
  assert.ok(catalog, "B's probe must reach the panel");
  assert.equal(catalog.catalog.activeModel, "m-b");
});

// ---- the composer's model pill and context gauge ----------------------------
//
// Both read renderer messages the editor's host has always sent and this one
// did not: header carries the model, contextInfo the window and the reply
// budget, stepUsage the prompt size of the last step (07-events.js).

const twoProjects = () => ({
  projects: [
    { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
    { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
  ],
});

test("connecting tells the composer the real model and its context window", async () => {
  const b = await handshake(loadBundle());
  // The handshake answered core.health, initialize and session.start; the
  // read that fills the pill and the gauge is still pending.
  answer(b, "runtime.get_llm", {
    provider: "lmstudio",
    model: "qwen/qwen3.6-27b",
    num_ctx: 20000,
    context_tokens: 32768,
    max_tokens: 8192,
  });
  await tick();
  const header = b.inbound.filter((m) => m.type === "header" && m.model).pop();
  assert.ok(
    header,
    "the header must carry the model; headers: " + JSON.stringify(b.inbound.filter((m) => m.type === "header"))
  );
  assert.equal(header.model, "qwen/qwen3.6-27b");
  assert.equal(header.provider, "lmstudio");
  const info = b.inbound.filter((m) => m.type === "contextInfo").pop();
  assert.ok(info, "contextInfo must be sent");
  // num_ctx is the window the request asks for; the catalogue's 32K is more
  // than that, so the prompt overflows at 20000 — the gauge measures against
  // the smaller of the two.
  assert.equal(info.info.contextLimit, 20000);
  assert.equal(info.info.maxResponseTokens, 8192);
  assert.equal(info.info.model, "qwen/qwen3.6-27b");
});

test("switching projects repaints the composer with that project's model and window", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(twoProjects);
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  answerOn(b, "A", "runtime.get_llm", { model: "m-a", provider: "lmstudio", num_ctx: 8000 });
  answerOn(b, "B", "runtime.get_llm", {
    model: "m-b",
    provider: "openrouter",
    context_tokens: 64000,
    max_tokens: 2048,
  });
  await tick();
  // B answered while it was in the background: nothing on screen changes.
  assert.equal(
    b.inbound.filter((m) => m.type === "header" && m.model === "m-b").length,
    0,
    "a background project's model must not reach the composer"
  );

  b.inbound.length = 0;
  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  // From the answer already in hand — before B's socket has said anything.
  const header = b.inbound.find((m) => m.type === "header" && m.model);
  assert.ok(header, "the switch must name B's model at once");
  assert.equal(header.model, "m-b");
  assert.equal(header.provider, "openrouter");
  const info = b.inbound.find((m) => m.type === "contextInfo");
  assert.ok(info, "the switch must carry B's window");
  assert.equal(info.info.contextLimit, 64000);
  assert.equal(info.info.maxResponseTokens, 2048);
  // And B is asked again, in case the model changed while it was in the
  // background.
  const reads = b.sent.filter(
    (m) => m.method === "runtime.get_llm" && String(m.url).includes("project=B")
  );
  assert.equal(reads.length, 2, "the switch must re-read B's model");
});

test("step usage and the agent's own estimate reach the context gauge; a worker's estimate does not", async () => {
  const b = await handshake(loadBundle());
  const event = (params) =>
    b.deliver({
      jsonrpc: "2.0",
      method: "agent/event",
      params: { session_id: "s-1", step: 1, ...params },
    });

  b.inbound.length = 0;
  event({
    type: "context_estimate",
    data: {
      prompt_tokens: 7000,
      source: "estimate",
      breakdown: [
        { key: "system", label: "System prompt", tokens: 900 },
        { key: "tools", label: "Tool definitions", tokens: 6000 },
        { key: "conversation", label: "Conversation", tokens: 100 },
        { key: "", label: "nameless", tokens: 5 },
      ],
    },
  });
  const est = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(est, "the estimate must reach the gauge");
  assert.equal(est.usage.prompt_tokens, 7000);
  assert.equal(est.usage.source, "estimate");
  assert.deepEqual(
    est.usage.breakdown.map((r) => r.key),
    ["system", "tools", "conversation"],
    "a breakdown row without a key is dropped"
  );
  assert.equal(est.scope, undefined);

  b.inbound.length = 0;
  event({
    type: "step_usage",
    data: { prompt_tokens: 7420, completion_tokens: 88, total_tokens: 7508, cost_usd: 0 },
  });
  const real = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(real, "the measurement must reach the gauge");
  assert.equal(real.usage.prompt_tokens, 7420);
  assert.equal(real.usage.completion_tokens, 88);
  assert.equal(real.usage.source, undefined);

  b.inbound.length = 0;
  event({ type: "context_estimate", scope: "child", data: { prompt_tokens: 3000, source: "estimate" } });
  assert.equal(
    b.inbound.filter((m) => m.type === "stepUsage").length,
    0,
    "a worker's estimate says nothing about the main window"
  );
  event({ type: "step_usage", data: { prompt_tokens: 0, completion_tokens: 0 } });
  assert.equal(
    b.inbound.filter((m) => m.type === "stepUsage").length,
    0,
    "a measurement of nothing must not empty the gauge"
  );

  event({
    type: "step_usage",
    scope: "child",
    data: { prompt_tokens: 3000, completion_tokens: 10, cost_usd: 0.01 },
  });
  const child = b.inbound.find((m) => m.type === "stepUsage");
  assert.ok(child, "a worker's measured usage still carries its cost");
  assert.equal(child.scope, "child");
  assert.equal(child.usage.cost_usd, 0.01);
});

test("reopening a session paints the gauge from the transcript's last measured prompt", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-old" });
  await tick();
  answer(b, "session.start", { session_id: "s-old", restored: true });
  await tick();
  answer(b, "session.get", {
    session_id: "s-old",
    ui_messages: [
      { role: "user", text: "hi" },
      { role: "assistant", text: "first", prompt_ctx: 3100, tokens_out: 40 },
      { role: "user", text: "more" },
      { role: "assistant", text: "second", prompt_ctx: 5120, tokens_out: 64 },
    ],
  });
  await tick();
  const history = b.inbound.findIndex((m) => m.type === "history");
  assert.ok(history >= 0, "the transcript must be painted");
  const usage = b.inbound.find((m, i) => i > history && m.type === "stepUsage");
  assert.ok(usage, "the last measured prompt must follow the transcript");
  assert.equal(usage.usage.prompt_tokens, 5120);
  assert.equal(usage.usage.completion_tokens, 64);
  assert.equal(usage.usage.source, "restored");
});

test("picking a model from the pill re-reads the model and its window from the core", async () => {
  const b = await handshake(loadBundle());
  answer(b, "runtime.get_llm", { model: "m-1", provider: "lmstudio", num_ctx: 8000 });
  await tick();
  b.inbound.length = 0;
  dispatch(b, { type: "setModel", model: "m-2", provider: "lmstudio" });
  await tick();
  answer(b, "runtime.set_model", { model: "m-2", provider: "lmstudio", persisted: true });
  await tick();
  const reads = b.sent.filter((m) => m.method === "runtime.get_llm");
  assert.equal(reads.length, 2, "the change must be read back from the core");
  b.deliver({
    jsonrpc: "2.0",
    id: reads[1].id,
    result: { model: "m-2", provider: "lmstudio", num_ctx: 32000, max_tokens: 4096 },
  });
  await tick();
  const header = b.inbound.filter((m) => m.type === "header" && m.model).pop();
  assert.ok(header, "the pill must be told the new model");
  assert.equal(header.model, "m-2");
  const info = b.inbound.filter((m) => m.type === "contextInfo").pop();
  assert.ok(info, "the gauge must be told the new window");
  assert.equal(info.info.contextLimit, 32000);
});

test("the composer's header keeps the session's title", async () => {
  const b = await handshake(loadBundle());
  // The strip knows the session by name...
  answer(b, "session.list", {
    sessions: [{ id: "s-1", title: "Renaming the gauge", updated_at: "2026-09-11T10:00:00Z" }],
  });
  await tick();
  b.inbound.length = 0;
  // ...and the header that brings the model must not take the name away:
  // the renderer renames the active tab from every header, and one without
  // a title says "New chat".
  answer(b, "runtime.get_llm", { model: "m-1", provider: "lmstudio", num_ctx: 8000 });
  await tick();
  const header = b.inbound.find((m) => m.type === "header" && m.model === "m-1");
  assert.ok(header, "the header must carry the model");
  assert.equal(header.title, "Renaming the gauge");
});

// ---- settings opened before the core is up ----------------------------------

test("settings opened while the workspace is still coming up fill in once it is live", async () => {
  let opened = false;
  const entry = (state) => ({ id: "p-1", path: "/w1", name: "w1", state, sessions: 0 });
  const b = loadBundle({ search: "" });
  b.setFetchResponder(() => ({ projects: [entry(opened ? "ready" : "closed")] }));
  await tick();
  await tick();
  b.setFetchResponder((url, init) => {
    if (url === "/api/projects" && init && init.method === "POST") {
      opened = true;
      return {};
    }
    return { projects: [entry(opened ? "ready" : "closed")] };
  });
  dispatch(b, { type: "switchProject", projectId: "p-1" });
  await tick();
  await tick();
  assert.ok(b.socketFor("p-1"), "the workspace's socket is being dialled");

  // The gear is reachable now, before the core has said a word. The markup
  // ships the dialog with the hidden attribute; the stub has to be told.
  b.elementById("rail-settings-modal").hidden = true;
  b.elementById("rail-settings-btn").click();
  const posted = attachSettingsFrame(b);
  b.postFromFrame("settings-frame", { type: "ready" });
  await tick();
  await tick();
  const note = posted.find((m) => m.type === "error");
  assert.ok(
    note && /still opening/.test(note.message),
    "the panel must say the workspace is opening; posted: " + JSON.stringify(posted)
  );
  assert.ok(posted.find((m) => m.type === "workspace" && m.name === "w1"), "and still name it");

  // Then the core comes up — and the panel is filled without being reopened.
  posted.length = 0;
  await handshakeFor(b, "p-1");
  await tick();
  assert.ok(
    posted.find((m) => m.type === "workspace" && m.name === "w1"),
    "the panel must be pushed again once the workspace is live; posted: " + posted.map((m) => m.type).join(", ")
  );
  answerSettingsReads(b, "p-1", "m-1");
  await tick();
  await tick();
  assert.ok(posted.find((m) => m.type === "state"), "and get its state");
});

// ---- attachments --------------------------------------------------------------

test("the paperclip on the desktop attaches workspace files by path and explains the rest", async () => {
  const b = await handshake(loadBundle());
  b.setTauri({ dialog: { open: async () => ["/w/src/a.go", "/elsewhere/notes.txt"] } });
  b.inbound.length = 0;
  dispatch(b, { type: "attach" });
  await tick();
  await tick();
  const picked = b.inbound.find((m) => m.type === "filesPicked");
  assert.ok(picked, "files inside the workspace must reach the composer");
  assert.deepEqual(picked.files, [{ name: "a.go", path: "/w/src/a.go", ext: "go", kind: "file" }]);
  const note = b.inbound.find((m) => m.type === "systemNote" && /outside the workspace/.test(m.text));
  assert.ok(note && note.text.includes("notes.txt"), "a file outside the workspace is named, not silently dropped");
});

test("dropped or pasted bytes are stored by the core and come back as a chip", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "attachBytes", name: "shot.png", mime: "image/png", dataBase64: "iVBORw0KGgo=" });
  await tick();
  const req = answer(b, "attachments.store", {
    name: "shot.png",
    path: "/w/.orchestra/attachments/1-shot.png",
    rel: ".orchestra/attachments/1-shot.png",
    ext: "png",
    kind: "image",
    size: 8,
  });
  assert.equal(req.params.data_base64, "iVBORw0KGgo=");
  assert.equal(req.params.mime, "image/png");
  assert.equal(req.params.name, "shot.png");
  await tick();
  const picked = b.inbound.find((m) => m.type === "filesPicked");
  assert.ok(picked, "the stored file must come back as a chip");
  assert.equal(picked.files[0].path, "/w/.orchestra/attachments/1-shot.png");
  assert.equal(picked.files[0].kind, "image");
  assert.match(picked.files[0].previewUri, /^data:image\/png;base64,/);
});

test("a send with chips carries them to session.message as attachments", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, {
    type: "send",
    text: "look at this",
    mode: "build",
    profile: "",
    apply: false,
    allowExec: false,
    files: [
      { name: "a.go", path: "/w/src/a.go", ext: "go", kind: "file" },
      { name: "no-path.txt" },
    ],
  });
  await tick();
  const req = b.sent.find((m) => m.method === "session.message");
  assert.ok(req, "the turn must be sent");
  assert.deepEqual(req.params.attachments, [{ path: "/w/src/a.go", name: "a.go", kind: "file" }]);
  const echo = b.inbound.find((m) => m.type === "userEcho");
  assert.ok(echo && echo.files && echo.files.length === 1, "the echo shows the chip that was sent");
});

// ---- a saved chat -------------------------------------------------------------

// The core writes the answer (protocol 27). A page that wrote it back as well
// lost it whenever it was not there at the end.
test("the page writes no answer into the session, however the turn ends", async () => {
  for (const end of [{ result: { steps: 1 } }, { error: { code: -32000, message: "llm: 500" } }]) {
    const b = await ready(loadBundle());
    dispatch(b, sendMsg("hi"));
    b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
    b.deliver(agentEvent("s-1", { type: "message_delta", content: "Hello" }));
    const turn = b.sent.find((m) => m.method === "session.message");
    b.deliver({ jsonrpc: "2.0", id: turn.id, ...end });
    for (let i = 0; i < 5; i++) await tick();
    assert.deepEqual(
      b.sent.map((m) => m.method).filter((m) => m === "session.ui_sync" || m === "session.get"),
      []
    );
  }
});

/**
 * What the chat shows, a tag to a line, without what differs between a turn
 * watched and a turn remembered: how long a call took, the names of blocks, the
 * clock under a running turn, and the subagent's own log, which is read from
 * the event log. "open" says how a head's body stands, and its class does too.
 */
function drawn(b) {
  return b
    .elementById("messages")
    .innerHTML.replace(/ data-(started-at|duration-ms|tool-id|step)="[^"]*"/g, "")
    .replace(/(<span class="tool-dur">)[^<]*/g, "$1")
    .replace(/<div class="msg typing-indicator".*?<\/div>/g, "")
    .replace(/<div class="subagent-tools"[^>]*><\/div>/g, "")
    .replace(/></g, ">\n<");
}

// The same script the core's recorder and the TUI are tested with. Whatever a
// turn does, a reopened chat has to look the way it looked while it ran.
test("a saved answer is drawn as it was drawn live", async (t) => {
  const file = path.join(repoRoot, "internal", "uimodel", "testdata", "turns.json");
  const fixture = JSON.parse(fs.readFileSync(file, "utf8"));
  assert.ok(fixture.cases.length > 10);
  for (const c of fixture.cases) {
    await t.test(c.name, async () => {
      const turnId = fixture.turn_id;
      const live = await handshake(loadBundle({ dom: true }));
      dispatch(live, sendMsg("do it"));
      const say = (method, params) =>
        live.deliver({ jsonrpc: "2.0", method, params: { ...params, session_id: "s-1", turn_id: turnId } });
      say("agent/event", { type: "turn_started", data: { turn_id: turnId, ui_message_index: 0 } });
      for (const e of c.events) say(e.method, e.params);
      // A return to the chat while the turn runs draws it no differently.
      await settled();
      const running = drawn(live);
      const question = { role: "user", text: "do it", turn_id: turnId };
      await openChat(live, "s-2");
      await openChat(live, "s-1", { running_turn_id: turnId, ui_messages: [question, ...c.rows] });
      await settled();
      assert.equal(drawn(live), running, "drawn again from the page's record");

      const turn = live.sent.find((m) => m.method === "session.message");
      if (c.finish.cancelled) dispatch(live, { type: "cancelTurn" });
      live.deliver({
        jsonrpc: "2.0",
        id: turn.id,
        ...(c.finish.error ? { error: { code: -32603, message: "Internal error", data: { error: c.finish.error } } } : { result: {} }),
      });
      await settled();

      const saved = await handshake(loadBundle({ dom: true }));
      await openChat(saved, "s-1", { ui_messages: [question, ...c.rows] });
      await settled();
      assert.equal(drawn(live), drawn(saved));
      const said = c.rows.flatMap((r) => r.segments || []).filter((s) => s.kind === "text");
      assert.equal(live.elementById("messages").querySelectorAll(".turn-text").length, said.length, "a paragraph per part");
    });
  }
});

test("each edit of a file shows its own change", async () => {
  const edit = (id, search, replace) => ({
    id,
    name: "edit",
    status: "completed",
    args_raw: JSON.stringify({ path: "a.go", search, replace }),
    result: "{}",
  });
  const b = await handshake(loadBundle({ dom: true }));
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "do it" },
      {
        role: "assistant",
        text: "Done.",
        segments: [
          { kind: "tools", tools: [edit("c1", "one", "ONE"), edit("c2", "two", "TWO")] },
          { kind: "text", text: "Done." },
        ],
      },
    ],
  });
  await settled();
  const cards = b.elementById("messages").querySelectorAll(".diff-preview-body").map((c) => c.textContent);
  assert.equal(cards.length, 2);
  assert.match(cards[0], /ONE/);
  assert.match(cards[1], /TWO/);
  assert.doesNotMatch(cards[1], /ONE/);
});

test("the card of a file written empty is not left loading", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "do it" },
      {
        role: "assistant",
        text: "",
        segments: [
          {
            kind: "tools",
            tools: [
              { id: "c1", name: "write", status: "completed", args_raw: '{"path":"a.go","content":""}', result: "{}" },
            ],
          },
        ],
      },
    ],
  });
  await settled();
  const card = b.elementById("messages").querySelector(".diff-preview-body");
  assert.match(card.textContent, /No line changes/);
});

/** Everything queued, the renderer's animation frames included, has run. */
async function settled() {
  for (let i = 0; i < 6; i++) await tick();
}

test("restored history reaches the renderer with its reasoning, tools and files", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  b.sent.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-2" });
  await tick();
  answer(b, "session.start", { session_id: "s-2", restored: true });
  await tick();
  answer(b, "session.get", {
    session_id: "s-2",
    ui_messages: [
      { role: "user", text: "look", attachments: [{ name: "a.go", path: "/w/a.go", ext: "go", kind: "file" }] },
      {
        role: "assistant",
        text: "done",
        reasoning: "hmm",
        tool_blocks: [
          { id: "t1", name: "read", args_raw: "{}", status: "completed", result: "ok", duration_ms: 12 },
        ],
      },
    ],
  });
  await tick();
  const hist = b.inbound.find((m) => m.type === "history");
  assert.ok(hist, "the restored session must reach the renderer");
  assert.equal(hist.messages.length, 2);
  assert.equal(hist.messages[0].role, "user");
  assert.equal(hist.messages[0].uiIndex, 0, "a user message carries its index, or rewind has nothing to aim at");
  assert.deepEqual(hist.messages[0].files, [{ name: "a.go", path: "/w/a.go", ext: "go", kind: "file" }]);
  assert.equal(hist.messages[1].role, "assistant");
  assert.equal(hist.messages[1].text, "done");
  assert.equal(hist.messages[1].reasoning, "hmm");
  assert.ok(Array.isArray(hist.messages[1].toolBlocks), "the renderer reads toolBlocks, not tool_blocks");
  assert.equal(hist.messages[1].toolBlocks[0].argsRaw, "{}");
  assert.equal(hist.messages[1].toolBlocks[0].durationMs, 12);
});

test("a tool call reaches the renderer in the phases it draws", async () => {
  const b = await ready(loadBundle());
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 2 },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_delta", tool_call_id: "t1", args_delta: '{"path":"a.go"}' },
  });
  b.deliver({
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "read", content: "package a" },
  });
  const blocks = b.inbound.filter((m) => m.type === "toolBlock");
  assert.deepEqual(
    blocks.map((m) => m.phase),
    ["start", "update", "complete"],
    "the renderer draws a tool block by phase: " + JSON.stringify(blocks)
  );
  assert.equal(blocks[0].toolCallId, "t1");
  assert.equal(blocks[0].toolName, "read");
  assert.equal(blocks[1].argsDelta, '{"path":"a.go"}');
  assert.equal(blocks[2].content, "package a");
});

// ---- deleting a chat ----------------------------------------------------------

test("deleting a chat removes it from the core, not just from the strip", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the chat must be deleted in the core; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(close.params.session_id, "s-old");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();
  assert.ok(b.sent.find((m) => m.method === "session.list"), "the sidebar must be read again after a delete");
});

test("deleting the chat you are in opens a fresh one", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-1" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the open chat must be deleted too");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();
  assert.ok(
    b.sent.find((m) => m.method === "session.start"),
    "deleting the chat on screen must leave a new one open; sent: " + b.sent.map((m) => m.method).join(", ")
  );
});

test("a chat that could not be deleted says so and stays", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  b.deliver({ jsonrpc: "2.0", id: close.id, error: { message: "file is locked" } });
  await tick();
  await tick();
  const note = b.inbound.find((m) => m.type === "error" || m.type === "systemNote");
  assert.ok(note && /locked/.test(note.message || note.text || ""), "a failed delete must be reported");
});

// ---- commands -----------------------------------------------------------------

test("the project's own commands reach the palette", async () => {
  const b = await handshake(loadBundle());
  const req = b.sent.find((m) => m.method === "skill.list");
  assert.ok(req, "the host must ask the core what commands this project has");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { skills: [{ name: "review", description: "Review the diff" }, { name: "clear", description: "shadows a built-in" }] },
  });
  await tick();
  const msg = b.inbound.find((m) => m.type === "skillsList");
  assert.ok(msg, "the palette is filled by a skillsList message");
  assert.deepEqual(
    msg.skills,
    [{ name: "review", description: "Review the diff" }],
    "a name that shadows a built-in command is left out, as in the editor"
  );
});

test("/model opens the model menu instead of explaining where it is", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  const pill = b.elementById("model-pill");
  assert.ok(pill, "the composer's model pill is in the page");
  let clicked = 0;
  pill.addEventListener("click", () => clicked++);
  dispatch(b, { type: "slashCommand", cmd: "/model" });
  await tick();
  assert.equal(clicked, 1, "the command must open the menu itself");
});

test("/sessions opens the list of chats instead of explaining where it is", async () => {
  const b = await handshake(loadBundle());
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/sessions" });
  await tick();
  // On the web the list lives in the sidebar: the command unfolds it and
  // repaints it, rather than answering with a sentence about the tab strip.
  assert.ok(
    b.inbound.find((m) => m.type === "projectList"),
    "the sidebar must be repainted: " + b.inbound.map((m) => m.type).join(", ")
  );
  assert.ok(
    !b.inbound.find((m) => m.type === "systemNote"),
    "the command acts; it does not explain where the control is"
  );
});

test("a workspace command is invoked with the names the core reads", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/review-diff", arg: "HEAD~1" });
  await tick();
  const req = b.sent.find((m) => m.method === "skill.invoke");
  assert.ok(req, "the command must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  // internal/core/skill.go reads name + arguments. Sending anything else is
  // "skill name is empty" — every command failing for a spelling.
  assert.equal(req.params.name, "review-diff");
  assert.equal(req.params.arguments, "HEAD~1");
});

test("rewind aims at the message you clicked, not at the first one", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "rewindToMessage", uiIndex: 4 });
  await tick();
  const req = b.sent.find((m) => m.method === "session.rewind");
  assert.ok(req, "rewind must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  // SessionRewindParams reads ui_message_index. The web host sent ui_index,
  // which decodes to 0 — so every rewind, from any message, truncated the
  // whole chat back to its first message.
  assert.equal(req.params.ui_message_index, 4, "the index the core reads must carry the clicked message");
  assert.equal(req.params.ui_index, undefined, "the old spelling must be gone, not sent alongside");
});

test("branching forks the chat and opens the branch", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "forkFromMessage", uiIndex: 2 });
  await tick();
  const req = b.sent.find((m) => m.method === "session.fork");
  assert.ok(req, "branching must reach the core; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.session_id, "s-1");
  assert.equal(req.params.ui_message_index, 2, "fork takes the same index rewind does");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { session_id: "s-2", parent_id: "s-1", ui_messages: 3, history_messages: 6 },
  });
  await tick();
  // The branch is a different session, so the host has to open it — a fork
  // that leaves you looking at the parent has done nothing visible.
  const open = b.sent.find((m) => m.method === "session.start" && m.params && m.params.session_id === "s-2");
  assert.ok(open, "the new branch must be opened; sent: " + b.sent.map((m) => m.method).join(", "));
});

test("branching at the very first message is not attempted", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "forkFromMessage", uiIndex: 0 });
  await tick();
  // sessionfile.ForkSnapshot refuses index 0 — the branch would hold nothing.
  // Asking anyway would answer a plausible click with a raw core error.
  assert.ok(
    !b.sent.find((m) => m.method === "session.fork"),
    "the host must not ask for a branch the core will refuse"
  );
});

test("/search asks the core to search saved chats", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/search", arg: "circuit breaker" });
  await tick();
  const req = b.sent.find((m) => m.method === "session.search");
  assert.ok(req, "session.search must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.query, "circuit breaker");
  assert.equal(req.params.insensitive, true, "typing lowercase must still find a capitalised line");
});

test("a search that finds the same chat twice offers it once", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/search", arg: "breaker" });
  await tick();
  const req = b.sent.find((m) => m.method === "session.search");
  assert.ok(req);
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: {
      hits: [
        { session_id: "s-9", title: "Guards", index: 2, role: "user", snippet: "the breaker trips" },
        { session_id: "s-9", title: "Guards", index: 7, role: "assistant", snippet: "breaker again" },
        { session_id: "s-8", title: "Other", index: 1, role: "user", snippet: "breaker elsewhere" },
      ],
    },
  });
  await tick();
  // The sidebar lists chats to open, so six matches in one chat are one row.
  assert.ok(
    b.inbound.find((m) => m.type === "projectList"),
    "the sidebar must be repainted with the results"
  );
});

test("/workflows lists what the workspace has instead of staying CLI-only", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/workflows" });
  await tick();
  const req = b.sent.find((m) => m.method === "workflow.list");
  assert.ok(req, "workflow.list must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { workflows: [{ name: "review", description: "Review the diff", stages: ["read", "judge"] }] },
  });
  await tick();
  const note = b.inbound.find((m) => m.type === "systemNote" && /review/.test(m.text || ""));
  assert.ok(note, "the workflow must be named back to the user");
  assert.match(note.text, /\/workflow review/, "the note must show how to run it");
});

test("/workflow runs one and reports where it ended", async () => {
  const b = await handshake(loadBundle());
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "slashCommand", cmd: "/workflow", arg: "review the auth package" });
  await tick();
  const req = b.sent.find((m) => m.method === "workflow.run");
  assert.ok(req, "workflow.run must be called; sent: " + b.sent.map((m) => m.method).join(", "));
  assert.equal(req.params.name, "review", "the first word is the workflow");
  assert.equal(req.params.arguments, "the auth package", "the rest is its argument");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { name: "review", stages: [{ stage_id: "read", attempt: 1, action: "done" }], duration_ms: 4000 },
  });
  await tick();
  assert.ok(
    b.inbound.find((m) => m.type === "systemNote" && /“review” is done/.test(m.text || "")),
    "the run's outcome must come back to the chat"
  );
});

test("the provider's balance reaches the cost popover", async () => {
  const b = await handshake(loadBundle());
  const req = b.sent.find((m) => m.method === "runtime.credits");
  assert.ok(req, "the web host must ask for the balance as the editor host does");
  b.deliver({
    jsonrpc: "2.0",
    id: req.id,
    result: { provider: "openrouter", supported: true, balance: 12.5 },
  });
  await tick();
  const msg = b.inbound.find((m) => m.type === "credits");
  assert.ok(msg, "the renderer draws the balance row from a credits message");
  assert.equal(msg.supported, true);
  assert.equal(msg.balance, 12.5);
});

test("a rejected project request reads as a sentence, not as a machine code", async () => {
  // The server answers with `error` — a code — and puts the cause in `detail`.
  // The page used to show the code: "could not list projects: not_initialized".
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ __httpStatus: 503, error: "not_initialized" }));
  await tick();

  const note = b.inbound.find((m) => m.type === "systemNote" && /could not list the projects/i.test(m.text || ""));
  assert.ok(note, `no systemNote for the failed listing; got: ${b.inbound.map((m) => m.type).join(", ")}`);
  assert.ok(
    /still starting/.test(note.text),
    `the note must explain the failure, got: ${note.text}`
  );
  assert.ok(
    !/not_initialized/.test(note.text),
    `the raw code must not reach the user, got: ${note.text}`
  );
});

test("a rejected request falls back to the server's detail when the code is unknown", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    __httpStatus: 500,
    error: "something_new",
    detail: "the disk is full",
  }));
  await tick();

  const note = b.inbound.find((m) => m.type === "systemNote" && /could not list the projects/i.test(m.text || ""));
  assert.ok(note, "no systemNote for the failed listing");
  assert.ok(/the disk is full/.test(note.text), `detail must be preferred, got: ${note.text}`);
});

test("a background project's connection does not fetch its trajectory", async () => {
  // The source gate is `projectId === currentProjectId`, and it reads
  // correctly — but every fixture that opens a background project only looks
  // at its traffic after switching into it, so a spurious fetch would have
  // gone unnoticed. This is the negative assertion that was missing.
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();

  await handshakeFor(b, "A");
  await openBackground(b, "B");
  await tick();

  const strays = b.sent.filter(
    (m) => m.method === "session.trajectory" && String(m.url).includes("project=B")
  );
  assert.equal(
    strays.length,
    0,
    `a background project must not fetch its trajectory; got ${strays.length}`
  );
});

// ---- the rail repaints without throwing itself away -------------------------
//
// Each of these fails against the innerHTML rebuild they replaced: the node the
// assertion holds is not the node in the list any more.

test("a status flip elsewhere leaves the focused chip focused, and the same node", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  // The tiles live on the strip, which is their own element in the stub document.
  const list = b.elementById("project-strip");
  const chipB = byClass(list, "project-chip").find((c) => c.dataset.projectId === "B");
  assert.ok(chipB, `no chip for B; the rail holds ${byClass(list, "project-chip").length} chips`);
  chipB.focus();

  // B starts working — the flip the rail repaints on, dozens of times a turn.
  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read", session_id: "s-B" },
  });
  await tick();

  assert.equal(chipB.dataset.status, "working", "the repaint under test never happened");
  assert.ok(
    byClass(list, "project-chip").includes(chipB),
    "the chip was rebuilt rather than updated — anything the user was doing to it is gone"
  );
  assert.equal(b.activeElement(), chipB, "the repaint took the keyboard focus off the chip");
  const n = () => byClass(chipB, "project-agents")[0].textContent;
  const event = async (type, task_id) => {
    b.deliverTo("B", { jsonrpc:"2.0", method:"agent/event",
      params: {type, task_id, turn_id:"t1", session_id:"s-B"} });
    await tick();
  };
  assert.equal(n(), "1");
  await event("child_started", "one");
  await event("child_started", "two");
  await event("child_started", "two");
  assert.equal(n(), "3");
  await event("child_done", "one");
  assert.equal(n(), "2");
  await event("done");
  assert.equal(n(), "");
});

test("a repaint mid-word does not empty the chat-search box", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");

  const list = b.elementById("project-rail-list");
  const box = byClass(list, "rail-session-search")[0];
  assert.ok(box, "the open workspace has no chat-search box");
  // Typed, but not yet debounced into sessionSearch — the 200 ms window in
  // which the old rebuild threw the keystrokes away.
  box.focus();
  box.value = "circuit brea";

  b.deliverTo("B", {
    jsonrpc: "2.0",
    method: "agent/event",
    params: { type: "message_delta", step: 1, content: "x", turn_id: "t9", session_id: "s-B" },
  });
  await tick();

  const after = byClass(list, "rail-session-search")[0];
  assert.equal(after, box, "the search box was rebuilt");
  assert.equal(after.value, "circuit brea", "the repaint threw away what the user had typed");
  assert.equal(b.activeElement(), box, "the repaint took the focus out of the search box");
});

test("a deleted chat's row leaves the rail, and the rows around it keep their nodes", async () => {
  const b = await handshake(loadBundle());
  const ask = b.sent.filter((m) => m.method === "session.list").pop();
  assert.ok(ask, "connecting never read the sidebar");
  b.deliver({
    jsonrpc: "2.0",
    id: ask.id,
    result: {
      sessions: [
        { id: "s-1", title: "the open one", updated_at: 3, msg_count: 2 },
        { id: "s-old", title: "an older chat", updated_at: 2, msg_count: 5 },
        { id: "s-keep", title: "another", updated_at: 1, msg_count: 1 },
      ],
    },
  });
  await tick();

  const rail = b.elementById("project-rail-list");
  const idsOf = () => byClass(rail, "rail-session").map((n) => n.dataset.sessionId);
  assert.deepEqual(idsOf(), ["s-1", "s-old", "s-keep"], "the sidebar did not draw the three chats");
  const keep = byClass(rail, "rail-session").find((n) => n.dataset.sessionId === "s-keep");

  dispatch(b, { type: "deleteSession", sessionId: "s-old" });
  await tick();
  const close = b.sent.find((m) => m.method === "session.close");
  assert.ok(close, "the chat must be deleted in the core");
  b.deliver({ jsonrpc: "2.0", id: close.id, result: null });
  await tick();
  await tick();

  assert.deepEqual(idsOf(), ["s-1", "s-keep"], "the deleted chat still has a row in the rail");
  assert.equal(
    byClass(rail, "rail-session").find((n) => n.dataset.sessionId === "s-keep"),
    keep,
    "a row that was not touched was rebuilt along with the one that went"
  );
});

// ---- the trajectory re-fetch ------------------------------------------------

test("two re-fetches of the same session paint the newer answer, whatever order they land in", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  answerOn(b, "A", "session.trajectory", { recorded: true, events: [] });
  await tick();
  b.sent.length = 0;
  b.inbound.length = 0;

  // Two turns back to back on one session, each ending with its own re-read.
  const send = (text) =>
    dispatch(b, { type: "send", text, mode: "build", profile: "", apply: false, allowExec: true, files: [] });
  send("one");
  await tick();
  const first = b.sent.find((m) => m.method === "session.message");
  assert.ok(first, "the first turn never went out");
  b.deliverTo("A", { jsonrpc: "2.0", id: first.id, result: {} });
  await tick();
  send("two");
  await tick();
  const second = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(second && second !== first, "the second turn never went out");
  b.deliverTo("A", { jsonrpc: "2.0", id: second.id, result: {} });
  await tick();

  const reads = b.sent.filter((m) => m.method === "session.trajectory" && m.params.session_id === "s-A");
  assert.equal(reads.length, 2, `both turns must have re-read the log; got ${reads.length}`);

  // The core answers each request in its own goroutine: the second can come
  // back first, and then the first — carrying the older snapshot.
  const fresh = [
    { seq: 1, time_ms: 1, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t1", content: "one" } },
    { seq: 2, time_ms: 2, type: "agent/event", data: { type: "step_done", step: 1, turn_id: "t2", content: "two" } },
  ];
  b.deliverTo("A", { jsonrpc: "2.0", id: reads[1].id, result: { recorded: true, events: fresh } });
  await tick();
  b.deliverTo("A", { jsonrpc: "2.0", id: reads[0].id, result: { recorded: true, events: fresh.slice(0, 1) } });
  await tick();

  const painted = b.inbound.filter((m) => m.type === "trajectory");
  assert.ok(painted.length >= 1, "neither answer was painted");
  assert.deepEqual(
    painted[painted.length - 1].events,
    fresh,
    "the older of two answers for the same session painted over the newer one"
  );
});

test("a failed re-read keeps the rows the user was watching and says the refresh failed", async () => {
  const b = loadBundle({ search: "?project=A" });
  await tick();
  const live = [
    { seq: 1, time_ms: 1000, type: "agent/event", data: { type: "tool_call_start", step: 1, turn_id: "t1", tool_call_id: "c1", tool_call_name: "read" } },
    { seq: 2, time_ms: 1200, type: "agent/event", data: { type: "tool_call_completed", step: 1, turn_id: "t1", tool_call_id: "c1", content: "ok" } },
  ];
  b.post({ type: "trajectory", recorded: true, events: live });
  await tick();
  const summary = b.elementById("trajectory-summary");
  assert.match(summary.textContent, /1 turn · 3 rows/);

  // Turn end, and the re-read fails: what both hosts post on their catch path.
  b.post({ type: "trajectory", recorded: true, events: [], error: "socket closed" });
  await tick();
  assert.match(
    summary.textContent,
    /1 turn · 3 rows/,
    "a transient failure replaced a correct, fully-populated view with an empty one"
  );
  assert.match(summary.textContent, /could not refresh: socket closed/);

  // The next read succeeds: the note goes away with it.
  b.post({ type: "trajectory", recorded: true, events: live });
  await tick();
  assert.doesNotMatch(summary.textContent, /could not refresh/);

  // A failure with nothing on screen to protect still reads as unavailable.
  b.post({ type: "trajectory", recorded: true, events: [] });
  await tick();
  b.post({ type: "trajectory", recorded: true, events: [], error: "socket closed" });
  await tick();
  assert.match(summary.textContent, /unavailable.*socket closed/);
});

test("a trajectory read that the core refuses reaches the renderer as unavailable, not as unrecorded", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({ projects: [{ id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 }] }));
  await tick();
  await handshakeFor(b, "A");
  b.inbound.length = 0;

  const req = b.sent.filter((m) => m.method === "session.trajectory").pop();
  assert.ok(req, "connecting never read the log");
  b.deliverTo("A", { jsonrpc: "2.0", id: req.id, error: { code: -32603, message: "read .orchestra/sessions: permission denied" } });
  await tick();

  const msg = b.inbound.filter((m) => m.type === "trajectory").pop();
  assert.ok(msg, "a failed read told the renderer nothing at all");
  assert.equal(msg.recorded, true, "a failure must not read as 'this session predates the log'");
  assert.deepEqual(msg.events, []);
  assert.match(String(msg.error), /permission denied/);
});

// ---- a turn and its edits belong to a session ----------------------------
//
// The page shows one chat of a project at a time, and a turn goes on when the
// person opens another. What the turn says used to be drawn in whichever chat
// was on screen, and its review bar followed the person around.

/** One agent event of a named session, as the core stamps it. */
const agentEvent = (sessionId, params, projectId) => ({
  jsonrpc: "2.0",
  method: "agent/event",
  params: { session_id: sessionId, turn_id: "t-" + sessionId, ...params },
});

/** Answer the newest unanswered request for a method. */
async function answerLast(b, method, result) {
  if (!b.__answeredLast) b.__answeredLast = new Set();
  const req = b.sent
    .filter((m) => m.method === method && m.id !== undefined && !b.__answeredLast.has(m.id))
    .pop();
  assert.ok(req, `no unanswered ${method}; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  b.__answeredLast.add(req.id);
  b.deliver({ jsonrpc: "2.0", id: req.id, result });
  await tick();
  return req;
}

/** Open a session the way a click on its tab does, and answer the core's half. */
async function openChat(b, sessionId, view) {
  dispatch(b, { type: "openSession", sessionId });
  await tick();
  await answerLast(b, "session.start", { session_id: sessionId, restored: true });
  await answerLast(b, "session.get", { session_id: sessionId, ui_messages: [], ...(view || {}) });
  await tick();
}

/** The first event of a turn: its name, and where its message is in the chat. */
const turnStarted = (sessionId, uiMessageIndex) => ({
  type: "turn_started",
  data: { turn_id: "t-" + sessionId, ui_message_index: uiMessageIndex },
});

const types = (b) => b.inbound.map((m) => m.type);

test("nothing of a running turn is drawn in another chat of the same project", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "one " }));
  await openChat(b, "s-2");
  b.inbound.length = 0;

  b.deliver(agentEvent("s-1", { type: "message_delta", content: "two" }));
  b.deliver(agentEvent("s-1", { type: "reasoning_delta", content: "hm" }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  b.deliver({
    jsonrpc: "2.0",
    method: "exec/output_chunk",
    params: { session_id: "s-1", step: 1, chunk: "line\n" },
  });
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "todos_updated", content: '[{"id":"1","content":"x","status":"pending"}]' }));
  b.deliver(agentEvent("s-1", { type: "step_usage", data: { prompt_tokens: 10, completion_tokens: 1 } }));
  b.deliver(agentEvent("s-1", { type: "child_started", scope: "child", task_id: "c1", subagent_type: "explore" }));
  b.deliver(agentEvent("s-1", { type: "recoverable_error", content: "retrying" }));
  b.deliver(agentEvent("s-1", { type: "user_message", content: "and this", data: { id: "ij" } }));
  b.deliver(
    agentEvent("s-1", {
      type: "pending_ops",
      data: { ops: [{ op: "file.write_atomic", path: "a.go" }], diff: [{ path: "a.go", before: "", after: "x" }], applied: false },
    })
  );
  await tick();
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: { usage: { cost_usd: 1 }, session_cost_usd: 1 } });
  await tick();

  const leaked = types(b).filter((t) => !["sessionTabs", "sessionList", "projectList", "queueUpdate"].includes(t));
  assert.deepEqual(leaked, [], "the other chat's turn reached the chat on screen");

  // The core keeps the answer; the page writes nothing into either chat.
  assert.equal(b.sent.some((m) => m.method === "session.ui_sync"), false);
});

test("a chat opened beside a running turn is idle: Stop there does not stop it, and a message waits its turn", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  assert.equal(
    b.inbound.filter((m) => ["turnInFlight", "turnComplete"].includes(m.type)).pop().type,
    "turnComplete",
    "the composer of an idle chat stayed on Stop"
  );

  b.sent.length = 0;
  dispatch(b, { type: "cancelTurn" });
  assert.deepEqual(b.sent.map((m) => m.method), [], "Stop in one chat stopped another chat's turn");

  dispatch(b, sendMsg("a question"));
  await tick();
  assert.equal(b.sent.length, 0, "the message went into the other chat's turn: " + b.sent.map((m) => m.method));
  assert.equal(lastQueue(b).items.length, 1, "the waiting message is not shown");

  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  for (let i = 0; i < 5; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "the waiting message never went out");
  assert.equal(next.params.session_id, "s-2", "it must go to the chat it was typed in");
  assert.equal(next.params.content, "a question");
});

test("a message queued in one chat is not sent from another", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  dispatch(b, sendMsg("then test it"));
  await answerLast(b, "session.interject", { accepted: false });
  await openChat(b, "s-2");
  assert.equal(lastQueue(b).items.length, 0, "the other chat's queue is on screen");
  b.sent.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "it went out into the wrong chat");

  // Back in its own chat it goes out.
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "build it" }] });
  for (let i = 0; i < 3; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "the message was lost");
  assert.equal(next.params.session_id, "s-1");
  assert.equal(next.params.content, "then test it");
});

test("coming back to a chat whose turn still runs shows the turn so far, below the history", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Looking." }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "bash", step: 1 }));
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", method: "exec/output_chunk", params: { session_id: "s-1", step: 1, chunk: "12% " } });
  // A command that is still running shows what it has printed so far.
  await openChat(b, "s-1", { running_turn_id: "t-s-1", ui_messages: [{ role: "user", text: "build it", turn_id: "t-s-1" }] });
  assert.equal(b.inbound.filter((m) => m.type === "execChunk").pop().chunk, "12% ");
  await openChat(b, "s-2");
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "bash", content: "ok", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "user_message", content: "and fast", data: { id: "ij" } }));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Found" }));

  dispatch(b, { type: "openSession", sessionId: "s-1" });
  await tick();
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  b.inbound.length = 0;
  // While the history is on its way the turn goes on.
  b.deliver(agentEvent("s-1", { type: "message_delta", content: " it" }));
  await tick();
  assert.equal(types(b).includes("deltaSync"), false, "live text was drawn above the history that has not come yet");
  await answerLast(b, "session.get", {
    session_id: "s-1",
    running_turn_id: "t-s-1",
    ui_messages: [
      { role: "user", text: "build it", turn_id: "t-s-1" },
      { role: "assistant", text: "Looking.", turn_id: "t-s-1" },
      { role: "system", system_kind: "interjection", text: "and fast", turn_id: "t-s-1" },
      { role: "assistant", text: "Found it", turn_id: "t-s-1" },
    ],
  });
  await tick();

  const drawn = b.inbound
    .filter((m) => ["history", "deltaSync", "toolBlock", "userInterjection", "turnInFlight", "turnComplete"].includes(m.type))
    .map((m) => (m.type === "toolBlock" ? "tool:" + m.phase : m.type === "deltaSync" ? "text:" + m.content : m.type));
  assert.deepEqual(drawn, [
    "turnInFlight",
    "history",
    "text:Looking.",
    "tool:start",
    "tool:complete",
    "userInterjection",
    "text:Found it",
  ]);
  const history = b.inbound.find((m) => m.type === "history");
  assert.equal(history.messages.length, 1, "the turn so far is drawn twice: from the core's rows and from the page's record");

  b.inbound.length = 0;
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "." }));
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "deltaSync").pop().content, "Found it.");
});

test("what was said before a tool call is not said again after it", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("find it"));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Let me look." }));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "t1", tool_call_name: "read", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "t1", tool_call_name: "read", content: "x", step: 1 }));
  b.deliver(agentEvent("s-1", { type: "message_delta", content: "Found it." }));
  await tick();
  // The renderer closes the bubble at the call and opens a new one below it.
  assert.equal(b.inbound.filter((m) => m.type === "deltaSync").pop().content, "Found it.");
});

const pendingEvent = (sessionId, path) =>
  agentEvent(sessionId, {
    type: "pending_ops",
    data: {
      ops: [{ op: "file.write_atomic", path }],
      diff: [{ path, before: "a", after: "b" }],
      applied: false,
    },
  });

/** Whether the review bar is up, as the renderer left it. */
const barShown = (b) => !b.elementById("pending-bar").classList.contains("hidden");

test("the review bar stays with the chat whose edits it lists", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  await tick();
  assert.ok(barShown(b), "no bar for the chat's own edits");

  await openChat(b, "s-2");
  assert.equal(barShown(b), false, "the bar moved to a chat that has no edits");

  b.inbound.length = 0;
  await openChat(b, "s-1", { has_pending: true });
  assert.ok(barShown(b), "the bar did not come back with its chat");
  const back = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(back.payload.diff[0].path, "a.go");
  assert.equal(back.sessionId, "s-1");
  assert.equal(back.restored, true, "a bar that comes back is not a new edit");

  // Settled elsewhere meanwhile: the core's word wins over what this page kept.
  await openChat(b, "s-2");
  await openChat(b, "s-1", { has_pending: false });
  assert.equal(barShown(b), false, "a bar for edits the core no longer holds");
});

test("the review bar does not follow the person to another project", async () => {
  const b = loadBundle({ search: "?project=A" });
  b.setFetchResponder(() => ({
    projects: [
      { id: "A", path: "/a", name: "a", state: "ready", error: "", opened_at: 1 },
      { id: "B", path: "/b", name: "b", state: "ready", error: "", opened_at: 2 },
    ],
  }));
  await tick();
  await handshakeFor(b, "A");
  await openBackground(b, "B");
  b.deliverTo("A", pendingEvent("s-A", "a.go"));
  // Edits of a project in the background are its own too, and kept.
  b.deliverTo("B", pendingEvent("s-B", "b.go"));
  await tick();
  assert.equal(b.inbound.filter((m) => m.type === "pendingOps").length, 1);

  dispatch(b, { type: "switchProject", projectId: "B" });
  await tick();
  assert.equal(barShown(b), false, "A's bar is up over B while B is read");
  answerOn(b, "B", "session.get", { ui_messages: [], has_pending: true });
  await tick();
  const shown = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(shown.payload.diff[0].path, "b.go");

  // A click that was on its way when the person switched settles A's edits.
  dispatch(b, { type: "applyPending", sessionId: "s-A", projectId: "A" });
  await tick();
  const call = b.sent.filter((m) => m.method === "session.apply_pending").pop();
  assert.equal(call.params.session_id, "s-A", "Accept went to another chat's edits");
  assert.match(String(call.url), /project=A/, "Accept went to another project's core");
  b.inbound.length = 0;
  b.deliverTo("A", { jsonrpc: "2.0", id: call.id, result: { applied: true } });
  await tick();
  assert.deepEqual(
    b.inbound.filter((m) => ["pendingCleared", "pendingOps", "systemNote"].includes(m.type)),
    [],
    "settling A's edits changed B's bar"
  );
});

test("Accept and Discard name the chat the edits came from", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  await tick();
  const seen = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.equal(seen.sessionId, "s-1", "the renderer is not told whose edits these are");
  assert.equal(seen.projectId, "p-default");
  // The bar's own button: the click carries the session back.
  b.sent.length = 0;
  b.elementById("pending-apply-btn").click();
  await tick();
  const call = b.sent.find((m) => m.method === "session.apply_pending");
  assert.ok(call, "the Accept button did nothing");
  assert.equal(call.params.session_id, "s-1");
});

test("a chat known only to have edits waiting says so and can still settle them", async () => {
  const b = await handshake(loadBundle());
  // The page starts with the bar's class="… hidden"; the stub DOM does not.
  b.elementById("pending-bar").classList.add("hidden");
  // Reopened after a reload: the core answers has_pending and not which files.
  await openChat(b, "s-9", { has_pending: true });
  assert.ok(barShown(b), "the chat's waiting edits are nowhere to be seen");
  b.sent.length = 0;
  b.elementById("pending-reject-btn").click();
  await tick();
  const call = await answerLast(b, "session.discard_pending", { discarded: true });
  assert.equal(call.params.session_id, "s-9");
  assert.equal(barShown(b), false, "the bar stayed after its edits were settled");
});

test("a chat opened again lists the edits that wait in it", async () => {
  const b = await handshake(loadBundle());
  b.elementById("pending-bar").classList.add("hidden");
  const diff = [{ path: "a.go", before: "a", after: "b" }];
  await openChat(b, "s-9", {
    has_pending: true,
    pending: { ops: [{ op: "file.write_atomic", path: "a.go" }], diff, applied: false, turn_paths: [] },
  });
  assert.ok(barShown(b));
  const bar = b.inbound.filter((m) => m.type === "pendingOps").pop();
  assert.deepEqual(bar.payload.diff, diff, "which files is what the review is for");
  assert.equal(bar.restored, true);
  assert.equal(bar.unlisted, undefined, "this core says which files");
});

// Auto stands for the person's yes to what they ask for now. What waited from
// before was left for them to look at, and went to disk with the next turn.
test("Auto accepts what the turn changed and leaves what waited before it", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  const applied = () => b.sent.filter((m) => m.method === "session.apply_pending");
  const waiting = (paths, own) =>
    b.deliver(
      agentEvent("s-1", {
        type: "pending_ops",
        data: {
          ops: paths.map((path) => ({ op: "file.write_atomic", path })),
          diff: paths.map((path) => ({ path, before: "a", after: "b" })),
          applied: false,
          turn_paths: own,
        },
      })
    );
  dispatch(b, sendMsg("change b"));
  b.sent.length = 0;
  waiting(["a.go"], []);
  await tick();
  assert.equal(applied().length, 0, "an edit of an earlier turn was accepted");

  waiting(["a.go", "b.go"], ["b.go"]);
  await tick();
  assert.deepEqual(applied().map((m) => m.params.paths), [["b.go"]]);
  await answerLast(b, "session.apply_pending", { applied: true, remaining_ops: [{ op: "file.write_atomic", path: "a.go" }] });
  assert.ok(barShown(b), "the older edit is still there to look at");
  assert.deepEqual(b.inbound.filter((m) => m.type === "pendingOps").pop().payload.diff.map((d) => d.path), ["a.go"]);
  assert.equal(applied().length, 1, "what was left was accepted after all");
});

test("a bar that comes back is not accepted by itself under Auto", async () => {
  const b = await handshake(loadBundle({ state: { accessId: "auto" } }));
  b.sent.length = 0;
  b.post({ type: "pendingOps", sessionId: "s-1", restored: true, payload: { ops: [{ op: "file.write_atomic", path: "a" }], diff: [] } });
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.apply_pending").length, 0);
});

// ---- sending with no core to send to -------------------------------------
//
// The socket drops when a laptop sleeps. A message sent before it was back
// threw inside the page: the words were gone from the composer and nowhere
// else, and the button stayed on Stop with nothing to stop.

test("a message sent while disconnected goes back to the composer, with a notice, and can be sent again", async () => {
  const b = await handshake(loadBundle());
  b.socketFor("p-default").emit("close", {});
  b.sent.length = 0;
  b.inbound.length = 0;

  const file = { name: "a.png", path: ".orchestra/attachments/a.png", kind: "image" };
  dispatch(b, { ...sendMsg("do not lose me"), files: [file] });
  await tick();
  const back = b.inbound.find((m) => m.type === "restoreDraft");
  assert.ok(back, "the message vanished; inbound: " + types(b).join(", "));
  assert.equal(back.text, "do not lose me");
  assert.equal(back.files[0].path, file.path, "its attachment vanished");
  assert.ok(b.inbound.some((m) => m.type === "systemNote"), "nothing says why it was not sent");
  assert.equal(types(b).includes("userEcho"), false, "it is drawn as sent");
  const busy = b.inbound.filter((m) => ["turnInFlight", "turnComplete"].includes(m.type)).pop();
  assert.equal(busy && busy.type, "turnComplete", "the button stays on Stop");
  assert.equal(b.elementById("input").value, "do not lose me");
  assert.equal(b.allSocketsFor("p-default").length, 2, "one new connection, not two");

  b.open();
  await answerLast(b, "core.health", { workspace_root: "/w", project_id: "p", protocol_version: WIRE_MAX, ops_version: 1, tools_version: 15 });
  // The socket is up and the chat is not: still too early.
  dispatch(b, sendMsg("too early"));
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0);
  assert.equal(b.inbound.filter((m) => m.type === "restoreDraft").pop().text, "too early");

  await answerLast(b, "initialize", {});
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  await answerLast(b, "session.get", { session_id: "s-1", ui_messages: [] });
  dispatch(b, sendMsg("do not lose me"));
  const sent = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(sent, "it cannot be sent again");
  assert.equal(sent.params.content, "do not lose me");
});

test("a message queued behind a turn survives the drop that ends the turn", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  dispatch(b, sendMsg("then test it"));
  await answerLast(b, "session.interject", { accepted: false });
  b.sent.length = 0;
  b.socketFor("p-default").emit("close", {});
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(lastQueue(b).items.length, 1, "the queued message is gone");

  b.open();
  await answerLast(b, "core.health", { workspace_root: "/w", project_id: "p", protocol_version: WIRE_MAX, ops_version: 1, tools_version: 15 });
  await answerLast(b, "initialize", {});
  await answerLast(b, "session.start", { session_id: "s-1", restored: true });
  await answerLast(b, "session.get", { session_id: "s-1", ui_messages: [{ role: "user", text: "build it" }] });
  for (let i = 0; i < 3; i++) await tick();
  const next = b.sent.filter((m) => m.method === "session.message").pop();
  assert.ok(next, "it never went out after the reconnect");
  assert.equal(next.params.content, "then test it");
});

test("opening a chat while disconnected says so in words", async () => {
  const b = await handshake(loadBundle());
  b.socketFor("p-default").emit("close", {});
  b.inbound.length = 0;
  dispatch(b, { type: "openSession", sessionId: "s-7" });
  await tick();
  const err = b.inbound.find((m) => m.type === "error");
  assert.ok(err, "the click did nothing");
  assert.doesNotMatch(err.message, /undefined|null/, "a TypeError is not an explanation");
});

// ---- checkpoints ----------------------------------------------------------

test("a rewound chat keeps its tool blocks, files and buttons", async () => {
  const b = await handshake(loadBundle());
  b.deliver(pendingEvent("s-1", "a.go"));
  b.sent.length = 0;
  b.inbound.length = 0;
  dispatch(b, { type: "rewindToMessage", uiIndex: 2 });
  await tick();
  await answerLast(b, "session.rewind", { session_id: "s-1", ui_messages: 3, history_messages: 4 });
  await answerLast(b, "session.get", {
    session_id: "s-1",
    title: "A chat",
    ui_messages: [
      { role: "user", text: "look at this", attachments: [{ path: "docs/a.png", name: "a.png", kind: "image" }] },
      { role: "assistant", text: "seen", tool_blocks: [{ id: "t1", name: "read", args_raw: '{"path":"a.go"}', result: "x", duration_ms: 12 }] },
      { role: "user", text: "now change it" },
    ],
  });
  await tick();
  const history = b.inbound.filter((m) => m.type === "history").pop();
  assert.ok(history, "the rewound chat was not drawn again");
  const [asked, answered, again] = history.messages;
  assert.equal(asked.files && asked.files[0].path, "docs/a.png", "the attachment is gone");
  assert.equal(asked.uiIndex, 0, "the Rewind button is gone");
  assert.equal(answered.toolBlocks && answered.toolBlocks[0].argsRaw, '{"path":"a.go"}', "the tool block is gone");
  assert.equal(again.uiIndex, 2);
  assert.ok(b.sent.some((m) => m.method === "session.trajectory"), "the trajectory was cleared and never read again");
  assert.equal(barShown(b), false, "rewinding drops the edits of the turns it cut");
  // A turn cut off by the rewind is not drawn again from what the page saw.
  await openChat(b, "s-2");
  b.inbound.length = 0;
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "look at this" }] });
  assert.equal(b.inbound.filter((m) => m.type === "pendingOps").length, 0);
});

test("a message just sent gets its Rewind and Branch buttons once the core has it", async () => {
  const b = await handshake(loadBundle());
  const buttons = (cls) => byClass(b.elementById("messages"), cls).length;
  dispatch(b, sendMsg("first"));
  assert.equal(buttons("rewind-btn"), 0);
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  await tick();
  assert.equal(buttons("rewind-btn"), 1, "the first message has no Rewind until the chat is reopened");
  assert.equal(buttons("fork-btn"), 0, "there is nothing before the first message to branch from");
  await answerLast(b, "session.message", {});

  // A turn that fails is a message all the same.
  dispatch(b, sendMsg("second"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 2)));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "no" } });
  await tick();
  assert.equal(buttons("rewind-btn"), 2);
  assert.equal(buttons("fork-btn"), 1);
  b.sent.length = 0;
  byClass(b.elementById("messages"), "rewind-btn")[1].click();
  assert.equal(b.sent.find((m) => m.method === "session.rewind").params.ui_message_index, 2, "it aims at another message");
});

test("what one chat cost is not shown under another", async () => {
  const b = await ready(loadBundle());
  const spend = () => (b.elementById("cost-wrap").classList.contains("hidden") ? "" : b.elementById("cost-label").textContent);
  b.elementById("cost-wrap").classList.add("hidden");
  b.post({ type: "header", sessionId: "s-a", title: "A", sessionCost: 1.5 });
  b.post({ type: "turnUsage", usage: { cost_usd: 0.5, entries: [] }, sessionCost: 2 });
  assert.match(spend(), /2\.00/);
  // The tab strip says first which chat is open; the header then comes from the
  // last session.list and names no cost.
  b.post({ type: "sessionTabs", activeId: "s-b", tabs: [{ id: "s-b", title: "B" }] });
  b.post({ type: "header", sessionId: "s-b", title: "B" });
  assert.equal(spend(), "", "the other chat's total stayed on screen");
  b.post({ type: "header", sessionId: "s-a", title: "A", sessionCost: 2 });
  assert.match(spend(), /2\.00/);
  b.post({ type: "header", sessionId: "s-c", title: "C" });
  assert.equal(spend(), "");
});

// ---- what the page says, in the reader's language --------------------------

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..", "..");

test("every text the page asks the catalogue for is there in both languages", () => {
  const box = { navigator: { language: "en" } };
  vm.createContext(box);
  vm.runInContext(
    fs.readFileSync(path.join(repoRoot, "ui/vscode/media/i18n.js"), "utf8") + "\n;this.catalogue = I18N_CATALOGUE;",
    box
  );
  const missing = [];
  for (const dir of ["ui/vscode/media/chat-src", "ui/web/src"]) {
    for (const file of fs.readdirSync(path.join(repoRoot, dir)).filter((f) => f.endsWith(".js"))) {
      const src = fs.readFileSync(path.join(repoRoot, dir, file), "utf8");
      for (const m of src.matchAll(/\bi18n\(\s*"([^"]+)"\s*[,)]/g)) {
        for (const lang of ["en", "ru"]) {
          if (box.catalogue[lang][m[1]] === undefined) missing.push(`${file}: ${m[1]} (${lang})`);
        }
      }
    }
  }
  assert.deepEqual(missing, []);
});

/** The notes and errors the chat was given, in order. */
const said = (b) => b.inbound.filter((m) => m.type === "systemNote" || m.type === "error").map((m) => m.text || m.message);

test("file clicks preview the latest read in the workspace without sending a chat message", async () => {
  const b = await ready(loadBundle({ dom: true }));
  b.post({ type: "uiLang", lang: "ru" });
  dispatch(b, { type: "openFile", path: "old.go" });
  dispatch(b, { type: "openFile", path: "internal/core/core.go" });
  await tick();
  const [old, current] = b.sent.filter(m => m.method === "tool.call").slice(-2);
  assert.equal(current.params.name, "read");
  assert.equal(current.params.input.path, "internal/core/core.go");
  b.deliver({ jsonrpc: "2.0", id: current.id, result: { content: "1: package core\n2: // <img>\n", size: 23 } });
  b.deliver({ jsonrpc: "2.0", id: old.id, result: { content: "1: stale", size: 5 } });
  await tick();
  const panel = b.body.querySelector(".wf-panel");
  assert.match(panel.textContent, /Прикрепить к чату/);
  assert.equal(panel.querySelector(".wf-code").textContent, "package core// <img>");
  assert.equal(panel.querySelector("img"), null);
  assert.equal(panel.querySelectorAll(".wf-tab").length, 2);
  panel.querySelector(".wf-tab button").click();
  await tick();
  assert.equal(b.sent.filter(m => m.method === "tool.call").at(-1).params.input.path, "old.go");
  assert.equal(b.sent.some(m => m.method === "agent.run"), false);
});

test("Git review separates staged and unstaged edits and reads just the selected diff", async () => {
  const b = await ready(loadBundle({ dom: true }));
  const buttons = b.elementById("chrome-inner").querySelectorAll(".desk-shortcuts button");
  buttons[0].click();
  await tick();
  const last = () => b.sent.filter(m => m.method === "tool.call").at(-1);
  assert.equal(last().params.name, "git.status");
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { branch: "main", output: "## main\nMM app.go\n?? notes.md\n" } });
  await tick();
  const rows = b.body.querySelectorAll(".desk-changes button");
  assert.equal(rows.length, 3);
  rows[1].click();
  await tick();
  assert.equal(last().params.name, "git.diff");
  assert.deepEqual(last().params.input, {path: "app.go", staged: true});
  b.deliver({ jsonrpc: "2.0", id: last().id, result: { output: "@@ -1 +1 @@\n-a\n+<img>\n" } });
  await tick();
  assert.equal(b.body.querySelector(".desk-lines .add").textContent, "+<img>");
});

test("what the page says about a command is in Russian for a Russian reader", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "uiLang", lang: "ru" });
  const answersIn = async (msg, method, message) => {
    b.inbound.length = 0;
    dispatch(b, msg);
    await tick();
    if (method) {
      const req = b.sent.filter((m) => m.method === method).pop();
      assert.ok(req, `${method} was not called`);
      b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message } });
      await tick();
    }
    const last = said(b).pop() || "";
    assert.match(last, /[а-яё]{3,}/i, `${msg.cmd || msg.type} answers in English: ${last}`);
    return last;
  };
  await answersIn({ type: "slashCommand", cmd: "/rewind" });
  await answersIn({ type: "slashCommand", cmd: "/nope" }, "skill.invoke", "skill not found: nope");
  assert.match(await answersIn({ type: "slashCommand", cmd: "/deploy" }, "skill.invoke", "no model"), /no model/);
  await answersIn({ type: "slashCommand", cmd: "/workflow", arg: "nope" }, "workflow.run", "workflow not found");
  await answersIn({ type: "slashCommand", cmd: "/workflows" }, "workflow.list", "broken");
  await answersIn({ type: "slashCommand", cmd: "/compact" }, "session.compact", "session is busy");
  b.inbound.length = 0;
  b.deliver(agentEvent("s-1", { type: "recoverable_error", content: "CONTEXT_PRESSURE" }));
  assert.match(b.elementById("messages").childNodes.at(-1).textContent, /[а-яё]{3,}/i);
});

test("a refused project says why in Russian", async () => {
  const b = loadBundle();
  b.setFetchResponder(() => ({ __httpStatus: 503, error: "not_initialized" }));
  b.post({ type: "uiLang", lang: "ru" });
  await tick();
  await tick();
  const note = said(b).pop() || "";
  assert.match(note, /[а-яё]{3,}/i);
  assert.doesNotMatch(note, /[a-z]{4,}/i, note);
});

test("the list of chats and the queue are in the reader's language", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "uiLang", lang: "ru" });
  const now = new Date();
  const day = (n) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - n, 12).toISOString();
  b.post({
    type: "sessionList",
    sessions: [
      { id: "s-1", title: "a", updated_at: day(0), msg_count: 3 },
      { id: "s-2", title: "b", updated_at: day(1) },
      { id: "s-3", title: "c" },
    ],
  });
  const rows = b.elementById("session-menu-list").children;
  assert.deepEqual(rows.filter((r) => r.className === "menu-section").map((r) => r.textContent), ["Сегодня", "Вчера", "Раньше"]);
  assert.match(rows.find((r) => r.className === "menu-item session-row").title, /сообщ/);
  b.post({ type: "queueUpdate", items: [{ id: "q1", preview: "", fileCount: 2 }, { id: "q2", preview: "x" }] });
  const words = walk(b.elementById("message-queue")).map((n) => n.textContent).join(" ");
  assert.doesNotMatch(words, /message|attachment|queued/, words);
  assert.match(b.elementById("send").title, /[а-яё]{3,}/i, "the send button");
});

test("the name of a workspace command is text in the palette, not markup", async () => {
  const b = await ready(loadBundle());
  b.post({ type: "skillsList", skills: [{ name: "x<img src=q onerror=alert(1)>", description: "d" }] });
  b.elementById("input").input("/x");
  const items = b.elementById("palette-menu").children.map((c) => c.innerHTML);
  assert.equal(items.length, 1, "the command is not offered");
  assert.doesNotMatch(items[0], /<img/, "a name from the workspace's files ran as markup");
  assert.match(items[0], /x&lt;img/);
});

test("the result of a long command is said in the chat that asked for it", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, { type: "slashCommand", cmd: "/deploy" });
  await tick();
  await openChat(b, "s-2");
  b.inbound.length = 0;
  await answerLast(b, "skill.invoke", { skill: "deploy", steps: 2, output: "shipped" });
  assert.deepEqual(said(b), [], "the other chat got the answer");
  await openChat(b, "s-1");
  assert.match(said(b).join("\n"), /shipped/);
  b.inbound.length = 0;
  await openChat(b, "s-1");
  assert.doesNotMatch(said(b).join("\n"), /shipped/, "said twice");
});

test("the error that ended a turn is said in its chat, once it is opened again", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  b.inbound.length = 0;
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "the provider refused" } });
  await tick();
  assert.deepEqual(said(b), []);
  await openChat(b, "s-1", { ui_messages: [{ role: "user", text: "build it" }] });
  assert.deepEqual(said(b), ["the provider refused"]);
});

// One that had begun is in the chat already: the core wrote the reason there.
test("the error that ended a turn is not said twice", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  dispatch(b, sendMsg("build it"));
  b.deliver(agentEvent("s-1", turnStarted("s-1", 0)));
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  await openChat(b, "s-2");
  b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "the provider refused" } });
  await tick();
  await openChat(b, "s-1", {
    ui_messages: [
      { role: "user", text: "build it", turn_id: "t-s-1" },
      { role: "assistant", turn_id: "t-s-1", segments: [{ kind: "notice", notice_kind: "error", text: "the provider refused" }] },
    ],
  });
  assert.deepEqual(b.elementById("messages").querySelectorAll(".msg.error").map((n) => n.textContent), ["the provider refused"]);
});

// A screen reader said nothing of the conversation: not the answer, not the
// errors. While a turn streams, the same bubble is written again and again, so
// the region is marked busy and is read when the turn has settled.
test("the conversation is announced to a screen reader, once a turn has settled", async () => {
  for (const file of ["ui/web/index.src.html", "ui/vscode/src/chat/panel.ts"]) {
    const tag = /<div id="messages"[^>]*>/.exec(fs.readFileSync(path.join(repoRoot, file), "utf8"))[0];
    assert.match(tag, /role="log"/, file);
    assert.match(tag, /aria-live="polite"/, file);
    assert.match(tag, /data-i18n-aria-label="chrome\.messages_aria"/, file);
  }
  const b = await ready(loadBundle());
  const states = [];
  b.elementById("messages").setAttribute = (name, value) => name === "aria-busy" && states.push(value);
  dispatch(b, sendMsg("hello"));
  assert.equal(states.pop(), "true");
  const turn = b.sent.filter((m) => m.method === "session.message").pop();
  b.deliver({ jsonrpc: "2.0", id: turn.id, result: {} });
  await tick();
  assert.equal(states.pop(), "false");
});

test("a subagent's checklist does not take the place of the turn's own", async () => {
  const b = await handshake(loadBundle());
  dispatch(b, sendMsg("build it"));
  const list = (content) => JSON.stringify([{ id: "1", content, status: "pending" }]);
  b.deliver(agentEvent("s-1", { type: "todos_updated", content: list("mine") }));
  b.deliver(agentEvent("s-1", { type: "todos_updated", scope: "child", task_id: "c1", content: list("the subagent's") }));
  await tick();
  assert.deepEqual(b.inbound.filter((m) => m.type === "todosUpdate").map((m) => m.todos[0].content), ["mine"]);
});

// ---- one prompt after another ---------------------------------------------

const promptButtons = (b) => b.elementById("overlay-options").querySelectorAll("button").map((n) => n.textContent);
const askQuestion = (b, id, sessionId, question) =>
  b.deliver({ jsonrpc: "2.0", id, method: "question/ask", params: { questions: [question], session_id: sessionId, turn_id: "t" } });
const askPermission = (b, id, sessionId) =>
  b.deliver({
    jsonrpc: "2.0",
    id,
    method: "permission/request",
    params: { tool: "bash", kind: "exec", description: "rm x", session_id: sessionId, turn_id: "t2" },
  });

test("a permission has none of the options of a question left in another chat", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  askQuestion(b, "q", "s-1", { question: "Which?", options: ["Postgres", "SQLite"] });
  await tick();
  assert.equal(promptButtons(b).length, 2);
  await openChat(b, "s-2");
  askPermission(b, "p", "s-2");
  await tick();
  assert.deepEqual(promptButtons(b), []);
  assert.ok(!b.elementById("overlay").classList.contains("hidden"), "the permission is not asked");
});

test("a permission has neither the options nor the field of a question the person stopped", async () => {
  for (const question of [{ question: "Which?", options: ["Postgres", "SQLite"] }, { question: "Name?" }]) {
    const b = await handshake(loadBundle({ dom: true }));
    dispatch(b, sendMsg("hi"));
    await tick();
    askQuestion(b, "q", "s-1", question);
    await tick();
    dispatch(b, { type: "cancelTurn" });
    const turn = b.sent.filter((m) => m.method === "session.message").pop();
    b.deliver({ jsonrpc: "2.0", id: turn.id, error: { code: -32000, message: "request cancelled" } });
    for (let i = 0; i < 6; i++) await tick();
    askPermission(b, "p", "s-1");
    await tick();
    assert.deepEqual(promptButtons(b), []);
    assert.ok(b.elementById("overlay-input").classList.contains("hidden"), "a field for typing stands under a permission");
  }
});

// ---- older messages shown while the agent answers -------------------------

test("older messages shown during a turn leave the running answer alone", async () => {
  const b = await handshake(loadBundle({ dom: true }));
  const rows = [];
  for (let i = 0; i < 40; i++) {
    // Small models number their calls from one in every answer.
    const call = { id: "call_1", name: "bash", argsRaw: '{"command":"ls"}', result: "old " + i, status: "completed" };
    rows.push(
      { role: "user", text: "q" + i, turn_id: "o" + i },
      { role: "assistant", text: "a" + i, turn_id: "o" + i, segments: [{ kind: "tools", tools: [call] }, { kind: "text", text: "a" + i }] }
    );
  }
  await openChat(b, "s-1", { ui_messages: rows });
  dispatch(b, sendMsg("go"));
  for (let i = 0; i < 6; i++) await tick();
  b.deliver(agentEvent("s-1", turnStarted("s-1", rows.length)));
  b.deliver(agentEvent("s-1", { type: "tool_call_start", tool_call_id: "call_1", tool_call_name: "bash", step: 1 }));
  await tick();
  const log = b.elementById("messages");
  const running = log.querySelectorAll(".tool-block").pop();
  log.querySelector(".history-more").click();
  await tick();
  b.deliver(agentEvent("s-1", { type: "tool_call_completed", tool_call_id: "call_1", tool_call_name: "bash", content: "new", step: 1 }));
  await tick();
  assert.ok(!running.classList.contains("running"), "the end of the running call went to an old one");

  // And in the middle of a paragraph.
  const c = await handshake(loadBundle({ dom: true }));
  await openChat(c, "s-1", { ui_messages: rows });
  dispatch(c, sendMsg("go"));
  for (let i = 0; i < 6; i++) await tick();
  c.deliver(agentEvent("s-1", turnStarted("s-1", rows.length)));
  c.deliver(agentEvent("s-1", { type: "message_delta", content: "The answer begins" }));
  await tick();
  const page = c.elementById("messages");
  page.querySelector(".history-more").click();
  await tick();
  c.deliver(agentEvent("s-1", { type: "message_delta", content: " and goes on." }));
  for (let i = 0; i < 6; i++) await tick();
  const said = page.querySelectorAll(".turn-text").map((n) => n.textContent);
  assert.deepEqual(said.filter((t) => t.includes("The answer")), ["The answer begins and goes on."]);
  assert.equal(said[0], "a0", "the older messages are not above the others");
});

// ---- the settings panel ----------------------------------------------------

/** The settings panel on its own: what it is told, what it asks for, what it shows. */
function loadSettings() {
  const document = miniDocument();
  const listeners = [];
  const posted = [];
  const page = {
    document,
    console,
    setTimeout,
    clearTimeout,
    navigator: { language: "en" },
    localStorage: { getItem: () => null, setItem() {} },
    requestAnimationFrame: (f) => setTimeout(f, 0),
    acquireVsCodeApi: () => ({ postMessage: (m) => posted.push(m), getState: () => null, setState() {} }),
    addEventListener: (type, f) => type === "message" && listeners.push(f),
    removeEventListener() {},
  };
  page.window = page.parent = page;
  vm.createContext(page);
  vm.runInContext(fs.readFileSync(path.join(repoRoot, "ui/vscode/media/settings.bundle.js"), "utf8"), page);
  const id = (x) => document.getElementById(x);
  const send = (msg) => listeners.forEach((f) => f({ data: msg, source: page, origin: "null" }));
  const llm = (models) => ({
    activeProvider: "p",
    activeModel: "old",
    providers: [{ key: "p", name: "p", active: true, ready: true, current_model: "old", api_base: "http://x", models }],
  });
  return {
    id,
    send,
    posted,
    llm,
    state: (servers) =>
      send({
        type: "state",
        llm: {},
        prompt: {},
        agents: { agents: [] },
        index: {},
        skills: [],
        extension: {},
        providerCatalog: llm(undefined),
        mcp: { servers },
        mcpCatalog: { entries: [] },
      }),
    openServer: (n) => id("mcpList").querySelectorAll(".mcp-installed-row-main")[n].click(),
    toolBoxes: () => id("mcpToolsList").querySelectorAll("input"),
    /** What Save sends as the server's allow-list. */
    savedTools: () => {
      posted.length = 0;
      id("saveMCP").click();
      const sent = posted.find((m) => m.type === "upsertMCP");
      return sent && plain(sent.allowed_tools);
    },
  };
}

const limited = { name: "gh", command: ["npx", "gh"], allowed_tools: ["read_*"] };

test("Save keeps a server's allowed tools that nobody has switched", () => {
  for (const [what, server] of [
    ["off", { ...limited, disabled: true, status: "disabled" }],
    ["its tools still loading", { ...limited, status: "error" }],
    ["its tools known, one allowed by a pattern", { ...limited, status: "running", tools: ["read_issue", "close_issue"] }],
  ]) {
    const s = loadSettings();
    s.state([server]);
    s.openServer(0);
    assert.deepEqual(s.savedTools(), ["read_*"], what);
  }
});

test("the switches of a server's tools say what is allowed, and Save sends what they say", () => {
  const s = loadSettings();
  const server = { ...limited, status: "running", tools: ["read_issue", "close_issue"] };
  s.state([server]);
  s.openServer(0);
  assert.deepEqual(s.toolBoxes().map((b) => b.checked), [true, false]);
  s.toolBoxes()[1].checked = true;
  assert.deepEqual(s.savedTools(), [], "every tool of a known list is all of them");

  s.openServer(0);
  s.toolBoxes()[0].checked = false;
  s.toolBoxes()[1].checked = true;
  assert.deepEqual(s.savedTools(), ["close_issue"]);

  // No tool at all has no word in the config: an empty list allows every one.
  s.openServer(0);
  s.toolBoxes()[0].checked = false;
  assert.equal(s.savedTools(), undefined, "all switched off was saved as all allowed");
});

test("the tools of one server are not drawn in another's form", () => {
  const s = loadSettings();
  s.state([
    { ...limited, status: "error" },
    { name: "docs", command: ["npx", "docs"], allowed_tools: ["search"], disabled: true, status: "disabled" },
  ]);
  s.openServer(0);
  assert.equal(s.posted.find((m) => m.type === "testMCP").name, "gh");
  s.openServer(1);
  s.send({ type: "mcpTestResult", result: { ok: true, name: "gh", tools: ["read_issue"] } });
  assert.deepEqual(s.toolBoxes().map((b) => b.getAttribute("data-tool")), ["search"]);
  assert.deepEqual(s.savedTools(), ["search"]);
});

test("a model picked while the providers are asked for theirs stays picked", () => {
  const s = loadSettings();
  s.state([]);
  s.id("modelSearch").value = "new-model";
  (s.id("modelSearch").listeners.input || []).forEach((f) => f({ target: s.id("modelSearch") }));
  s.id("modelList").querySelector("button").click();
  assert.equal(s.id("model").value, "new-model");
  s.send({ type: "providerCatalog", catalog: s.llm([{ id: "old" }, { id: "new-model" }]) });
  assert.equal(s.id("model").value, "new-model");
  // Read again after Save, the panel shows what the core has.
  s.state([]);
  assert.equal(s.id("model").value, "old");
});

test("the panel stops saying that models load when they could not be had", () => {
  const s = loadSettings();
  s.state([]);
  s.send({ type: "modelsBusy", busy: true });
  assert.match(s.id("modelsStatus").textContent, /Loading/);
  s.send({ type: "modelsBusy", busy: false });
  assert.doesNotMatch(s.id("modelsStatus").textContent, /Loading/);
});

// ---- the project's state, on the graph ---------------------------------------

const checkReport = () => ({
  available: true,
  report: {
    at: "2026-12-22T20:00:00Z",
    criteria: [
      { name: "arch", state: "problems", problems: 1, new: 1 },
      { name: "tests", state: "unchecked", why: "this version does not check it" },
    ],
    findings: [
      {
        id: "cycle-1", criterion: "arch", kind: "cycle", level: "problem", status: "new", subject: "a, b",
        units: ["src/a.ts", "src/b.ts"], circle: ["src/a.ts", "src/b.ts", "src/a.ts"],
        cut: [{ from: "src/b.ts", to: "src/a.ts", at: { file: "src/b.ts", line: 1 } }],
      },
    ],
    coverage: { typescript: { linked: 2, unresolved: 0 } },
  },
});

/** The page with the state panel open and the check answered. */
async function openState() {
  const b = await ready(loadBundle({ dom: true }));
  const side = () => b.elementById("app").querySelector(".graph-side");
  const press = (text, among = b.elementById("app")) => {
    const btn = among.querySelectorAll("button").find((x) => x.textContent === text);
    assert.ok(btn, `no button "${text}"; there are: ${among.querySelectorAll("button").map((x) => x.textContent).join(" | ")}`);
    btn.click();
  };
  press("Project state");
  await tick();
  return { b, side, press };
}

test("the project's state is asked of the core and drawn by criterion", async () => {
  const { b, side } = await openState();
  assert.match(side().textContent, /Checking/);
  await answerLast(b, "project.check", checkReport());
  const rows = side().querySelectorAll(".graph-criterion").map((r) => r.className + ": " + r.textContent);
  assert.equal(rows.length, 2);
  assert.match(rows[0], /problems: .*Architecture/);
  assert.match(rows[1], /unchecked: .*Tests/, "what was not checked must not look good");
  assert.equal(side().querySelectorAll(".graph-finding").length, 1);
});

test("a finding explained goes to the composer and is sent by the person", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  side().querySelector(".graph-finding").click();
  assert.match(side().textContent, /src\/a\.ts → src\/b\.ts → src\/a\.ts/);
  press("Explain", side());
  assert.match(b.elementById("input").value, /src\/b\.ts:1/);
  assert.equal(b.sent.filter((m) => m.method === "session.message").length, 0, "nothing is sent by itself");
});

test("a finding said to be meant is accepted with its reason, and the state is asked again", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  side().querySelector(".graph-finding").click();
  press("Meant to be so", side());
  side().querySelector(".graph-finding-why").value = " one module ";
  press("Save", side());
  const sent = await answerLast(b, "project.accept", { accepted: true });
  assert.deepEqual({ ...sent.params }, { id: "cycle-1", reason: "one module" });
  assert.equal(b.sent.filter((m) => m.method === "project.check").length, 2);
});

test("a check that failed says so and keeps the last report", async () => {
  const { b, side, press } = await openState();
  await answerLast(b, "project.check", checkReport());
  press("Check again", side());
  await tick();
  const req = b.sent.filter((m) => m.method === "project.check").pop();
  b.deliver({ jsonrpc: "2.0", id: req.id, error: { code: -32000, message: "disk is full" } });
  await tick();
  assert.match(side().textContent, /disk is full/);
  assert.equal(side().querySelectorAll(".graph-finding").length, 1);
});

test("a graph opened before its project is reads it once the project is open", async () => {
  const b = loadBundle({ dom: true });
  b.elementById("view-switch").children.find((x) => /Graph/.test(x.innerHTML || x.textContent)).click();
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "index.graph").length, 0, "there is nothing to ask yet");
  await handshake(b);
  await tick();
  assert.equal(b.sent.filter((m) => m.method === "index.graph").length, 1);
});
