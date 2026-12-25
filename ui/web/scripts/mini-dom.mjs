// A document small enough to read and real enough to draw the chat into: it
// parses the markup the renderer writes and answers the selectors it asks for.
// The stub in tests/harness.mjs does neither, so nothing the renderer draws can
// be read back out of it.

const VOID = new Set(["br", "hr", "img", "input", "path", "circle", "rect", "line", "polyline", "polygon", "ellipse"]);
const ENTITIES = { amp: "&", lt: "<", gt: ">", quot: '"', "#39": "'", nbsp: "\u00a0" };

const decode = (s) => s.replace(/&(#?\w+);/g, (m, e) => (e in ENTITIES ? ENTITIES[e] : m));
const encode = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");


/** One compound selector: tag, #id, .class, [attr], [attr="v"], :not(.x), :popover-open. */
function compound(sel) {
  const tests = [];
  const re = /:not\(([^)]*)\)|:(popover-open)|#([\w-]+)|\.([\w-]+)|\[([\w-]+)(?:="([^"]*)")?\]|([\w-]+)|\*/y;
  let at = 0;
  while (at < sel.length) {
    re.lastIndex = at;
    const m = re.exec(sel);
    if (!m) throw new Error("mini-dom: selector not understood: " + sel);
    at = re.lastIndex;
    const [, not, popover, id, cls, attr, value, tag] = m;
    if (not !== undefined) {
      const inner = compound(not);
      tests.push((n) => !inner(n));
    } else if (popover) tests.push((n) => n.popoverOpen === true);
    else if (id) tests.push((n) => n.id === id);
    else if (cls) tests.push((n) => n.classList.contains(cls));
    else if (attr) tests.push((n) => (value === undefined ? n.getAttribute(attr) !== null : n.getAttribute(attr) === value));
    else if (tag) tests.push((n) => n.tagName === tag.toUpperCase());
  }
  return (n) => tests.every((t) => t(n));
}

/** Descendant (" ") and child (">") combinators, and commas. */
function matcher(selector) {
  const alternatives = selector.split(",").map((alt) => {
    const parts = alt.trim().replace(/\s*>\s*/g, " > ").split(/\s+/);
    const steps = [];
    let child = false;
    for (const p of parts) {
      if (p === ">") child = true;
      else {
        steps.push({ test: compound(p), child });
        child = false;
      }
    }
    const fits = (n, i) => {
      if (!n || !n.tagName || !steps[i].test(n)) return false;
      if (i === 0) return true;
      if (steps[i].child) return fits(n.parentNode, i - 1);
      for (let p = n.parentNode; p; p = p.parentNode) {
        if (fits(p, i - 1)) return true;
      }
      return false;
    };
    return (n) => fits(n, steps.length - 1);
  });
  return (n) => alternatives.some((f) => f(n));
}

class Text {
  constructor(data) {
    this.data = data;
    this.parentNode = null;
    this.childNodes = [];
    unprinted(this, ["parentNode", "childNodes"]);
  }
  get textContent() {
    return this.data;
  }
  get outerHTML() {
    return encode(this.data);
  }
}

/**
 * Keep these of a node out of what is printed of it. A check that fails on a
 * node prints it, and through its links the whole page with every listener on
 * it: tens of gigabytes. assert asks no node how it wants to be printed.
 */
function unprinted(node, names) {
  for (const name of names) Object.defineProperty(node, name, { value: node[name], writable: true, configurable: true, enumerable: false });
}

export class Element {
  constructor(doc, tag) {
    this.ownerDocument = doc;
    this.tagName = String(tag || "div").toUpperCase();
    this.parentNode = null;
    this.childNodes = [];
    this.attrs = new Map();
    this.listeners = {};
    this.style = { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" };
    this.value = "";
    this.scrollTop = 0;
    this.scrollHeight = 0;
    this.clientHeight = 0;
    this.offsetHeight = 0;
    const attrs = this.attrs;
    this.dataset = new Proxy(
      {},
      {
        get: (_, k) => attrs.get("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())),
        set: (_, k, v) => {
          attrs.set("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase()), String(v));
          return true;
        },
        deleteProperty: (_, k) => {
          attrs.delete("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase()));
          return true;
        },
        has: (_, k) => attrs.has("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())),
      }
    );
    const names = () => (attrs.get("class") || "").split(/\s+/).filter(Boolean);
    const put = (list) => attrs.set("class", list.join(" "));
    this.classList = {
      contains: (n) => names().includes(n),
      add: (...ns) => put([...new Set([...names(), ...ns])]),
      remove: (...ns) => put(names().filter((n) => !ns.includes(n))),
      toggle: (n, force) => {
        const on = force === undefined ? !names().includes(n) : Boolean(force);
        if (on) this.classList.add(n);
        else this.classList.remove(n);
        return on;
      },
    };
    unprinted(this, ["ownerDocument", "parentNode", "childNodes", "listeners"]);
  }

  get className() {
    return this.attrs.get("class") || "";
  }
  set className(v) {
    this.attrs.set("class", String(v));
  }
  get id() {
    return this.attrs.get("id") || "";
  }
  set id(v) {
    this.attrs.set("id", String(v));
  }
  // Both are read by selectors as attributes and set as properties.
  get hidden() {
    return this.attrs.has("hidden");
  }
  set hidden(on) {
    this.toggleAttribute("hidden", Boolean(on));
  }
  get inert() {
    return this.attrs.has("inert");
  }
  set inert(on) {
    this.toggleAttribute("inert", Boolean(on));
  }
  toggleAttribute(k, on = !this.attrs.has(k)) {
    if (on) this.attrs.set(k, "");
    else this.attrs.delete(k);
    return on;
  }
  setAttribute(k, v) {
    this.attrs.set(k, String(v));
    this.ownerDocument.retold(this, k);
  }
  getAttribute(k) {
    return this.attrs.has(k) ? this.attrs.get(k) : null;
  }
  getAttributeNames() {
    return [...this.attrs.keys()];
  }
  hasAttribute(k) {
    return this.attrs.has(k);
  }
  removeAttribute(k) {
    this.attrs.delete(k);
  }

  get children() {
    return this.childNodes.filter((n) => n instanceof Element);
  }
  get childElementCount() {
    return this.children.length;
  }
  get firstChild() {
    return this.childNodes[0] || null;
  }
  get lastChild() {
    return this.childNodes[this.childNodes.length - 1] || null;
  }
  get firstElementChild() {
    return this.children[0] || null;
  }
  get lastElementChild() {
    return this.children[this.children.length - 1] || null;
  }
  get parentElement() {
    return this.parentNode;
  }
  sibling(step) {
    const p = this.parentNode;
    return p ? p.childNodes[p.childNodes.indexOf(this) + step] || null : null;
  }
  get nextSibling() {
    return this.sibling(1);
  }
  get previousSibling() {
    return this.sibling(-1);
  }
  get previousElementSibling() {
    let n = this.sibling(-1);
    while (n && !(n instanceof Element)) n = n.parentNode.childNodes[n.parentNode.childNodes.indexOf(n) - 1];
    return n || null;
  }
  get nextElementSibling() {
    let n = this.sibling(1);
    while (n && !(n instanceof Element)) n = n.parentNode.childNodes[n.parentNode.childNodes.indexOf(n) + 1];
    return n || null;
  }
  get isConnected() {
    let top = this;
    while (top.parentNode) top = top.parentNode;
    return this.ownerDocument.isRoot(top);
  }

  insertBefore(node, ref) {
    if (typeof node === "string") node = new Text(node);
    if (node.tagName === "#FRAGMENT") {
      for (const c of node.childNodes.slice()) this.insertBefore(c, ref);
      return node;
    }
    if (node.parentNode) node.parentNode.removeChild(node);
    const at = ref ? this.childNodes.indexOf(ref) : -1;
    if (at >= 0) this.childNodes.splice(at, 0, node);
    else this.childNodes.push(node);
    node.parentNode = this;
    this.ownerDocument.mutated(this);
    return node;
  }
  appendChild(node) {
    return this.insertBefore(node, null);
  }
  append(...nodes) {
    for (const n of nodes) this.insertBefore(n, null);
  }
  prepend(...nodes) {
    const first = this.firstChild;
    for (const n of nodes) this.insertBefore(n, first);
  }
  after(...nodes) {
    const next = this.nextSibling;
    for (const n of nodes) this.parentNode.insertBefore(n, next);
  }
  before(...nodes) {
    for (const n of nodes) this.parentNode.insertBefore(n, this);
  }
  removeChild(node) {
    const at = this.childNodes.indexOf(node);
    if (at >= 0) {
      this.childNodes.splice(at, 1);
      node.parentNode = null;
      // As in a browser: what leaves the page takes the focus off it, and a
      // node that is put back does not get it back by itself.
      if (node.contains && node.contains(this.ownerDocument.activeElement)) {
        this.ownerDocument.activeElement = null;
      }
      this.ownerDocument.mutated(this);
    }
    return node;
  }
  remove() {
    if (this.parentNode) this.parentNode.removeChild(this);
  }
  replaceWith(...nodes) {
    this.before(...nodes);
    this.remove();
  }
  replaceChildren(...nodes) {
    for (const c of this.childNodes.slice()) this.removeChild(c);
    this.append(...nodes);
  }
  contains(node) {
    for (let n = node; n; n = n.parentNode) if (n === this) return true;
    return false;
  }

  get textContent() {
    return this.childNodes.map((n) => n.textContent).join("");
  }
  set textContent(v) {
    this.replaceChildren();
    if (v !== null && v !== undefined && String(v) !== "") this.append(new Text(String(v)));
  }
  get innerText() {
    return this.textContent;
  }
  set innerText(v) {
    this.textContent = v;
  }
  get innerHTML() {
    return this.childNodes.map((n) => n.outerHTML).join("");
  }
  set innerHTML(html) {
    this.replaceChildren();
    this.ownerDocument.parseInto(this, String(html));
  }
  insertAdjacentHTML(where, html) {
    const box = this.ownerDocument.createElement("div");
    box.innerHTML = html;
    const nodes = box.childNodes.slice();
    if (where === "beforeend") this.append(...nodes);
    else if (where === "afterbegin") this.prepend(...nodes);
    else if (where === "beforebegin") this.before(...nodes);
    else this.after(...nodes);
  }
  get outerHTML() {
    const tag = this.tagName.toLowerCase();
    const attrs = [...this.attrs].map(([k, v]) => ` ${k}="${encode(v).replace(/"/g, "&quot;")}"`).join("");
    return VOID.has(tag) ? `<${tag}${attrs}>` : `<${tag}${attrs}>${this.innerHTML}</${tag}>`;
  }

  descendants(out = []) {
    for (const c of this.childNodes) {
      if (c instanceof Element) {
        out.push(c);
        c.descendants(out);
      }
    }
    return out;
  }
  querySelectorAll(selector) {
    return this.descendants().filter(matcher(selector));
  }
  querySelector(selector) {
    return this.querySelectorAll(selector)[0] || null;
  }
  matches(selector) {
    return matcher(selector)(this);
  }
  closest(selector) {
    const fits = matcher(selector);
    for (let n = this; n && n.tagName; n = n.parentNode) if (fits(n)) return n;
    return null;
  }

  addEventListener(type, fn, opts) {
    const into = opts === true || opts?.capture ? (this.capturing ||= {}) : this.listeners;
    (into[type] ||= []).push(fn);
  }
  removeEventListener(type, fn) {
    for (const from of [this.listeners, this.capturing || {}]) from[type] = (from[type] || []).filter((f) => f !== fn);
  }
  dispatchEvent(ev) {
    let stopped = false;
    let halted = false;
    const event = { preventDefault() {}, target: this, ...ev, stopPropagation: () => (stopped = true), stopImmediatePropagation: () => (stopped = halted = true) };
    // The document hears it first when it asked to (capture), as in a browser.
    for (const fn of this.ownerDocument.capturing[ev.type] || []) if (!halted) fn(event);
    // The way up is fixed before anyone is told, as in a browser: a listener
    // that takes the node off the page does not cut it short.
    const way = [];
    for (let n = this; n; n = n.parentNode) way.push(n);
    for (const n of way.slice().reverse()) {
      if (stopped) break;
      for (const fn of n.capturing?.[ev.type] || []) if (!halted) fn({ ...event, currentTarget: n });
    }
    for (const n of way) {
      if (stopped) break;
      for (const fn of (n.listeners && n.listeners[ev.type]) || []) fn({ ...event, currentTarget: n });
    }
    if (!stopped) for (const fn of this.ownerDocument.listeners[ev.type] || []) fn(event);
    return true;
  }
  click() {
    if (!this.disabled) this.dispatchEvent({ type: "click" });
  }
  focus() {
    if (this.ownerDocument.activeElement === this) return;
    this.ownerDocument.activeElement = this;
    this.dispatchEvent({ type: "focusin" });
  }
  blur() {
    if (this.ownerDocument.activeElement === this) this.ownerDocument.activeElement = null;
  }
  // A dialog keeps what had the focus and gives it back. Escape is the test's.
  get open() {
    return this.attrs.has("open");
  }
  showModal() {
    if (this.open) throw new Error("mini-dom: the dialog is open already");
    this.before_ = this.ownerDocument.activeElement;
    this.attrs.set("open", "");
  }
  close() {
    if (!this.open) return;
    this.attrs.delete("open");
    this.before_?.focus();
    // As in a browser, told of after the code that did it.
    queueMicrotask(() => this.dispatchEvent({ type: "close" }));
  }
  scrollIntoView() {}
  getBoundingClientRect() {
    return { top: 0, left: 0, width: 0, height: 0, bottom: 0, right: 0 };
  }
}

/**
 * A document whose getElementById makes what it is asked for. With the page's
 * `markup` it starts as it does there: with its classes, hidden or not.
 */
export function miniDocument(markup = "") {
  const byId = new Map();
  /** @type {Map<string, {class: string, hidden: boolean}>} */
  const starts = new Map();
  for (const [tag] of markup.matchAll(/<\w[^>]*\sid="[^"]+"[^>]*>/g)) {
    const attr = (name) => tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1] || "";
    starts.set(attr("id"), { class: attr("class"), hidden: /\shidden[\s>]/.test(tag.replace(/"[^"]*"/g, '""')) });
  }
  /** All that stands in the page, wherever it hangs: see isRoot. */
  const everything = () => {
    const seen = new Set();
    for (const root of [doc.documentElement, doc.body, ...byId.values()]) {
      if (seen.has(root) || !root.isConnected) continue;
      seen.add(root);
      for (const n of root.descendants()) seen.add(n);
    }
    return [...seen];
  };
  const doc = {
    activeElement: null,
    // The page's own markup is not here, so what it is asked for by id stands
    // for a node of the page.
    isRoot: (node) => node === doc.body || node === doc.documentElement || byId.get(node.id) === node,
    /** Who watches for nodes that come and go, and for attributes that are set. */
    observers: new Map(),
    retold(node, name) {
      this.mutated(node, name);
    },
    mutated(parent, attribute) {
      for (const [observer, seen] of this.observers) {
        const watched = (s) => (attribute ? s.filter?.includes(attribute) : s.childList) &&
          (s.target === parent || (s.subtree && s.target.contains(parent)));
        if (observer.queued || !seen.some(watched)) continue;
        // After the code that did it has run, as in a browser: a node that was
        // taken out and put back is back by then.
        observer.queued = true;
        queueMicrotask(() => {
          observer.queued = false;
          if (this.observers.has(observer)) observer.fn([], observer);
        });
      }
    },
    /** Who watches the size of what. Nothing is laid out here, so a test says
     * when a size has changed: resized(node). */
    sizers: new Map(),
    resized(node) {
      for (const [observer, seen] of this.sizers) if (seen.has(node)) observer.fn([{ target: node }], observer);
    },
    listeners: {},
    capturing: {},
    createElement: (tag) => new Element(doc, tag),
    createElementNS: (_, tag) => new Element(doc, tag),
    createTextNode: (s) => new Text(String(s)),
    createDocumentFragment: () => new Element(doc, "#fragment"),
    addEventListener(type, fn, opts) {
      const into = opts === true || (opts && opts.capture) ? this.capturing : this.listeners;
      (into[type] ||= []).push(fn);
    },
    removeEventListener(type, fn) {
      for (const from of [this.listeners, this.capturing]) from[type] = (from[type] || []).filter((f) => f !== fn);
    },
    getElementById(id) {
      if (!byId.has(id)) {
        const n = new Element(doc, "div");
        n.id = id;
        const start = starts.get(id);
        if (start?.class) n.className = start.class;
        if (start?.hidden) n.hidden = true;
        byId.set(id, n);
      }
      return byId.get(id);
    },
    querySelector: (selector) => doc.querySelectorAll(selector)[0] || null,
    querySelectorAll: (selector) => everything().filter(matcher(selector)),
    parseInto(parent, html) {
      const re = /<!--[\s\S]*?-->|<\/([\w-]+)\s*>|<([\w-]+)((?:\s+[\w:-]+(?:="[^"]*"|='[^']*')?)*)\s*(\/?)>|([^<]+|<)/g;
      let into = parent;
      for (const m of html.matchAll(re)) {
        if (m[1]) {
          for (let n = into; n && n !== parent; n = n.parentNode) {
            if (n.tagName === m[1].toUpperCase()) {
              into = n.parentNode;
              break;
            }
          }
        } else if (m[2]) {
          const el = new Element(doc, m[2]);
          for (const a of m[3].matchAll(/([\w:-]+)(?:=(?:"([^"]*)"|'([^']*)'))?/g)) {
            el.attrs.set(a[1], decode(a[2] ?? a[3] ?? ""));
          }
          into.appendChild(el);
          if (!m[4] && !VOID.has(m[2].toLowerCase())) into = el;
        } else if (m[5]) {
          into.appendChild(new Text(decode(m[5])));
        }
      }
    },

  };
  doc.MutationObserver = class {
    constructor(fn) {
      this.fn = fn;
    }
    observe(target, opts = {}) {
      const { childList, subtree, attributeFilter: filter } = opts;
      if (childList || filter) doc.observers.set(this, [...(doc.observers.get(this) || []), { target, subtree, childList, filter }]);
    }
    disconnect() {
      doc.observers.delete(this);
    }
  };
  doc.ResizeObserver = class {
    constructor(fn) {
      this.fn = fn;
    }
    observe(target) {
      doc.sizers.set(this, (doc.sizers.get(this) || new Set()).add(target));
    }
    disconnect() {
      doc.sizers.delete(this);
    }
  };
  doc.body = new Element(doc, "body");
  doc.documentElement = new Element(doc, "html");
  return doc;
}
