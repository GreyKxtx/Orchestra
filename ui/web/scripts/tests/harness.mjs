// What every adapter test stands on: the bundle loaded without a browser.
//
// The bundle is one IIFE over a handful of globals (window, document,
// WebSocket, sessionStorage, location). Providing those is enough to evaluate
// it and drive the translation, which is the part worth testing: what JSON-RPC
// does the renderer's message produce, and what renderer message does a
// JSON-RPC frame produce.

import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { miniDocument } from "../mini-dom.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const root = path.join(__dirname, "..", "..");

// ---- a failed check on a node of the page --------------------------------------
//
// Node prints both sides of a failed comparison, and a node leads to the whole
// page: tens of gigabytes, outside of what --max-old-space-size limits. So a
// comparison of nodes, or of what holds nodes, is made on names that stand for
// them. `assert` is one object for every file that imports this one.

const isNode = (v) => !!v && typeof v === "object" && ("parentNode" in v || typeof v.createElement === "function");

/** @type {WeakMap<object, string>} the same node has the same name, no two share one */
const nodeNames = new WeakMap();
let nodesNamed = 0;

function nodeName(node) {
  let name = nodeNames.get(node);
  if (!name) {
    const tag = node.tagName ? node.tagName.toLowerCase() : node.createElement ? "document" : "text";
    const classes = String(node.className || "").split(/\s+/).filter(Boolean).map((c) => "." + c).join("");
    name = `<${tag}${node.id ? "#" + node.id : ""}${classes}>`.slice(0, 120) + ` (node ${++nodesNamed})`;
    nodeNames.set(node, name);
  }
  return name;
}

/** The value with names in place of nodes; the value itself when it holds none. */
function withoutNodes(value) {
  const copies = new Map();
  let found = false;
  const copy = (v) => {
    if (!v || typeof v !== "object") return v;
    if (isNode(v)) return (found = true), nodeName(v);
    if (copies.has(v)) return copies.get(v);
    const kind = Object.prototype.toString.call(v);
    if (kind === "[object Map]" || kind === "[object Set]") {
      const into = kind === "[object Map]" ? new Map() : new Set();
      copies.set(v, into);
      for (const item of v) kind === "[object Map]" ? into.set(copy(item[0]), copy(item[1])) : into.add(copy(item));
      return into;
    }
    if (kind !== "[object Object]" && kind !== "[object Array]") return v;
    const into = Array.isArray(v) ? [] : {};
    copies.set(v, into);
    Object.setPrototypeOf(into, Object.getPrototypeOf(v));
    for (const key of Reflect.ownKeys(v)) if (Object.prototype.propertyIsEnumerable.call(v, key)) Object.defineProperty(into, key, { value: copy(v[key]), writable: true, enumerable: true, configurable: true });
    if (Array.isArray(v)) into.length = v.length;
    return into;
  };
  const named = copy(value);
  return found ? named : value;
}

for (const name of ["equal", "strictEqual", "notEqual", "notStrictEqual", "deepEqual", "deepStrictEqual"]) {
  const compare = assert[name];
  assert[name] = function (actual, expected, ...message) {
    // Two objects are the same or not before they are copied.
    if (!name.startsWith("deep") && Object.is(actual, expected) !== name.startsWith("not")) return;
    const a = withoutNodes(actual);
    compare(a, Object.is(actual, expected) ? a : withoutNodes(expected), ...message);
  };
}

/** The page as it is served: what is open and what is hidden when it loads. */
const pageMarkup = fs.readFileSync(path.join(root, "index.src.html"), "utf8");

// The protocol range this page speaks, read from the generated fragment the
// bundle carries (protocol/wire is the source; go generate keeps it current).
const wireSrc = fs.readFileSync(path.join(root, "src", "01-wire.generated.js"), "utf8");

export const WIRE_MAX = Number(/\n\s*PROTOCOL_VERSION: (\d+)/.exec(wireSrc)[1]);

export const WIRE_MIN = Number(/\n\s*MIN_PROTOCOL_VERSION: (\d+)/.exec(wireSrc)[1]);

/**
 * Evaluate the bundle in a sandbox with a scriptable socket. With `dom` the
 * page is a document that can be read back (mini-dom.mjs), and what the
 * renderer throws fails the test; without it every element is a stub. Returns handles
 * for driving it: `sent` are the frames the page wrote, `deliver` pushes a
 * frame in, `post` posts a renderer message, `inbound` are the messages the
 * renderer received.
 */
export function loadBundle(opts = {}) {
  const src = opts.editor ? "" : fs.readFileSync(path.join(root, "static", "web.bundle.js"), "utf8");

  let ahead = 0;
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
    close() {
      this.closed = true;
    }
    emit(type, ev) {
      if (type === "open") this.readyState = 1;
      if (type === "close") this.readyState = 3;
      for (const fn of this.listeners[type] || []) fn(ev);
    }
  }

  const handlers = [];
  const hideHandlers = [];
  const resizeHandlers = [];
  const focusHandlers = [];
  const blurHandlers = [];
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
    // A long rest of the page does not keep the tests from ending.
    setTimeout: (fn, ms, ...args) => {
      const timer = setTimeout(fn, ms, ...args);
      return ms > 9000 ? timer.unref() : timer;
    },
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
      // Only the map draws with these, and it asks a picture what it contains.
      // The other nodes have no contains(): the page takes that for a document
      // too light for the composer and the panel.
      createElementNS: () => {
        const node = el();
        node.contains = (n) => {
          for (let at = n; at; at = at.parentNode) if (at === node) return true;
          return false;
        };
        return node;
      },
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
    URL,
    URLSearchParams,
    TextEncoder,
    crypto: { randomUUID: () => "test-uuid" },
    Date: class extends Date {
      static now() {
        return super.now() + ahead;
      }
    },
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
  if (opts.dom) {
    sandbox.document = miniDocument(pageMarkup);
    sandbox.MutationObserver = sandbox.document.MutationObserver;
    sandbox.ResizeObserver = sandbox.document.ResizeObserver;
  }
  // What the server keeps for this window (/ui-state.js) and what this origin
  // has of its own. Absent by default: a page served without either.
  if (opts.uiState) sandbox.ORCH_UI_STATE = opts.uiState;
  if (opts.localStorage) sandbox.localStorage = opts.localStorage;
  // Present before the bundle runs, as in the shell: the browser panel only
  // builds itself at load.
  if (opts.tauri) sandbox.__TAURI__ = opts.tauri;
  // Anything else the window has in a browser: its size, a terminal library.
  Object.assign(sandbox, opts.window);
  // What theme-boot.js leaves for the bundle.
  if (opts.lang) sandbox.__ORCH_LANG = opts.lang;
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.window.addEventListener = (type, fn) => {
    if (type === "message") handlers.push(fn);
    if (type === "pagehide") hideHandlers.push(fn);
    if (type === "resize") resizeHandlers.push(fn);
    if (type === "focus") focusHandlers.push(fn);
    if (type === "blur") blurHandlers.push(fn);
  };
  sandbox.window.removeEventListener = () => {};
  let pageWindow = null;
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
        // A window's message to itself names itself as the source.
        fn({ data: cloned, source: pageWindow, origin: sandbox.location?.origin });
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

  /** @type {any[]} */
  const toHost = [];
  if (opts.editor) {
    let state = opts.state;
    sandbox.acquireVsCodeApi = () => ({ postMessage: (m) => toHost.push(JSON.parse(JSON.stringify(m))), getState: () => state, setState: (next) => (state = next) });
  }
  vm.createContext(sandbox);
  // `window` as the page's own code sees it: not the object handed in here.
  pageWindow = vm.runInContext("window", sandbox);
  vm.runInContext(src, sandbox, { filename: "web.bundle.js" });

  if (opts.editor) {
    // The same renderer as VS Code runs it: `toHost` is what it posts there.
    for (const name of ["icons.js", "i18n.js", "chat.bundle.js"]) {
      vm.runInContext(fs.readFileSync(path.join(repoRoot, "ui", "vscode", "media", name), "utf8"), sandbox, { filename: name });
    }
  }

  return {
    toHost,
    sent,
    inbound,
    body: sandbox.document.body,
    /** The page's clock goes on by a second: what is on screen has been there long enough to be read. */
    read: () => (ahead += 1000),
    passTime: (ms) => (ahead += ms),
    document: sandbox.document,
    /** The window has its new width and has not told of it yet. */
    resizedUntold: (innerWidth) => {
      sandbox.innerWidth = innerWidth;
    },
    /** The window is left for another. */
    blurWindow: () => blurHandlers.forEach((fn) => fn({})),
    /** The window changes its size. */
    resizeWindow: (innerWidth) => {
      if (innerWidth) sandbox.innerWidth = innerWidth;
      resizeHandlers.forEach((fn) => fn({}));
    },
    fetchCalls,
    /** The person comes back to the window. */
    focusWindow: () => focusHandlers.forEach((fn) => fn({})),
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
    pagehide: () => hideHandlers.forEach((fn) => fn({})),
    /** A message from a frame the page knows nothing about. */
    postForeign: (msg) => {
      const ev = { data: JSON.parse(JSON.stringify(msg)), source: {}, origin: sandbox.location.origin };
      for (const fn of handlers.slice()) fn(ev);
    },
    /**
     * A message from an iframe: same-origin, with the frame's contentWindow as
     * its source. 50-settings.js accepts nothing else on the window's message
     * channel — every other message there belongs to the renderer.
     */
    postFromFrame: (frameId, msg) => {
      const frame = opts.dom ? sandbox.document.getElementById(frameId) : elementsById.get(frameId);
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
    /** What this window remembers of itself between loads. */
    windowState: () => JSON.parse(store.get("orchestra.web.state") || "{}"),
    /** Whatever last had focus() called on it — the rail must not lose it. */
    activeElement: () => sandbox.document.activeElement,
  };
}

/** Every node under `root`, depth first, `root` included. */
export function walk(node, out = []) {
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
export function byClass(root, cls) {
  return walk(root).filter((n) => String(n.className || "") === cls);
}

/** Answer the next request for `method` with `result`, so a chain can proceed. */
export function answer(b, method, result) {
  const req = b.sent.find((m) => m.method === method && m.id !== undefined);
  assert.ok(req, `no ${method} was sent; sent: ${b.sent.map((m) => m.method).join(", ")}`);
  b.deliver({ jsonrpc: "2.0", id: req.id, result });
  return req;
}

/** The renderer posts through `host`, which lives inside the IIFE; this is the
 * test seam 00-web-prelude.js installs for reaching it. */
export function dispatch(b, msg) {
  b.post({ type: "__host_dispatch__", payload: msg });
}

export const tick = () => new Promise((r) => setTimeout(r, 0));

/**
 * Drive the handshake to a started session. core.health comes first because it
 * is one of the only two methods the core answers before initialize
 * (internal/core/rpc_handler.go:76), and it is where project_root comes from.
 */
export async function handshake(b, protocol = WIRE_MAX) {
  // The id-less startup socket only opens after 40-projects.js's startup IIFE
  // resolves the project id via GET /api/projects (the C1 fix) — a real
  // microtask hop now, not a synchronous side effect of loadBundle().
  await tick();
  b.open();
  answer(b, "core.health", {
    workspace_root: "/w",
    project_id: "p",
    protocol_version: protocol,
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

/** A started session at an access level, in a trusted folder; at `protocol`, an older core. */
export async function atLevel(level, protocol = WIRE_MAX) {
  const b = await handshake(loadBundle({ state: { accessLevels: 3, accessId: level } }), protocol);
  answer(b, "workspace.trust_status", { trusted: true, enforced: true });
  await settled();
  return b;
}

/** Bring a bundle to a started session with the message logs cleared. */
export async function ready(b) {
  await handshake(b);
  b.inbound.length = 0;
  b.sent.length = 0;
  return b;
}

export const sendMsg = (text) => ({ type: "send", text, mode: "build", profile: "", access: "ask", files: [] });

export const lastQueue = (b) => b.inbound.filter((m) => m.type === "queueUpdate").pop();

/** Drive one project's socket through the handshake to a started session. */
export async function handshakeFor(b, projectId) {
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

/**
 * The handshake of a project that is not on screen: it ends at initialize, no
 * chat is opened in its core.
 */
export async function handshakeBackground(b, projectId) {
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
  await settled();
  assert.equal(startsOf(b, projectId).length, 0, "a chat was opened in a project off screen");
}

/** The session.start requests sent to a project. */
export const startsOf = (b, projectId) =>
  b.sent.filter((m) => m.method === "session.start" && new URL(m.url).searchParams.get("project") === projectId);

/** Open a project's socket without making it active. */
export async function openBackground(b, projectId, from = "A") {
  // As a person gets there: the project is shown, then left. What is asked and
  // painted on the way back is not what the test is about, so it is forgotten.
  const heard = b.inbound.length;
  dispatch(b, { type: "switchProject", projectId });
  await tick();
  await handshakeFor(b, projectId);
  const sent = b.sent.length;
  dispatch(b, { type: "switchProject", projectId: from });
  await tick();
  // The chat on the way back is painted as the core would answer it.
  if (b.sent.slice(sent).some((m) => m.method === "session.get")) {
    answerOn(b, from, "session.get", { ui_messages: [] });
    await tick();
  }
  b.sent.splice(sent);
  // The visit read the chat's log; tests count the reads that follow.
  for (let i = b.sent.length - 1; i >= 0; i--) {
    const m = b.sent[i];
    if (m.method === "session.trajectory" && String(m.url).includes("project=" + encodeURIComponent(projectId))) {
      b.sent.splice(i, 1);
    }
  }
  b.inbound.splice(heard);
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
export function answerOn(b, projectId, method, result) {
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

// ---- the settings panel -----------------------------------------------------
//
// 50-settings.js is the host half of the settings iframe: the frame posts
// "ready" or "reload", the host reads the core over the current project's
// socket and posts the state back. These tests stand in for the frame with a
// contentWindow that records what it was sent.

/** Out of the page's own realm, for deepEqual. */
export const plain = (v) => JSON.parse(JSON.stringify(v));

/** @returns {any[]} what the host posted into the frame */
export function attachSettingsFrame(b) {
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

/** Everything queued, the renderer's animation frames included, has run. */
export async function settled() {
  for (let i = 0; i < 6; i++) await tick();
}

// ---- a turn and its edits belong to a session ----------------------------
//
// The page shows one chat of a project at a time, and a turn goes on when the
// person opens another. What the turn says used to be drawn in whichever chat
// was on screen, and its review bar followed the person around.

/** One agent event of a named session, as the core stamps it. */
export const agentEvent = (sessionId, params, projectId) => ({
  jsonrpc: "2.0",
  method: "agent/event",
  params: { session_id: sessionId, turn_id: "t-" + sessionId, ...params },
});

/** Answer the newest unanswered request for a method. */
export async function answerLast(b, method, result) {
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
export async function openChat(b, sessionId, view) {
  dispatch(b, { type: "openSession", sessionId });
  await tick();
  await answerLast(b, "session.start", { session_id: sessionId, restored: true });
  await answerLast(b, "session.get", { session_id: sessionId, ui_messages: [], ...(view || {}) });
  await tick();
}

/** The first event of a turn: its name, and where its message is in the chat. */
export const turnStarted = (sessionId, uiMessageIndex) => ({
  type: "turn_started",
  data: { turn_id: "t-" + sessionId, ui_message_index: uiMessageIndex },
});

export const types = (b) => b.inbound.map((m) => m.type);

export const pendingEvent = (sessionId, path) =>
  agentEvent(sessionId, {
    type: "pending_ops",
    data: {
      ops: [{ op: "file.write_atomic", path }],
      diff: [{ path, before: "a", after: "b" }],
      applied: false,
    },
  });

/** Whether the review bar is up, as the renderer left it. */
export const barShown = (b) => !b.elementById("pending-bar").classList.contains("hidden");

// ---- what the page says, in the reader's language --------------------------

export const repoRoot = path.join(root, "..", "..");

/** The notes and errors the chat was given, in order. */
export const said = (b) => b.inbound.filter((m) => m.type === "systemNote" || m.type === "error").map((m) => m.text || m.message);
