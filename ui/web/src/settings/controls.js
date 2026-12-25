  // What the pages are made of: rows, fields bound to what the core says, and
  // lists that keep their nodes. shell.js holds the state they read.

  /** @param {string} tag @param {string=} className @param {string=} text @returns {any} */
  function stEl(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== "") node.textContent = text;
    return node;
  }

  /** @param {string} label @param {(() => void)=} onClick @param {string=} kind "primary" | "danger" | "quiet" */
  function stButton(label, onClick, kind) {
    const b = stEl("button", "st-btn" + (kind ? " st-btn-" + kind : ""), label);
    b.type = "button";
    if (onClick) b.addEventListener("click", onClick);
    return b;
  }

  /** A word with a dot in the colour of its state: never the colour alone. */
  function stPip(node, text, state) {
    node.className = "st-pip" + (state ? " st-" + state : "");
    node.textContent = text;
    node.hidden = !text;
  }

  /**
   * Show `items` in `host`, one node per key. A node that is still wanted is
   * kept, with its focus, its caret and its listeners; `update` runs for new
   * and kept ones alike.
   */
  function stKeyed(host, items, keyOf, make, update) {
    const spare = new Map();
    for (const node of Array.from(host.children)) spare.set(node.getAttribute("data-key"), node);
    let at = 0;
    for (const item of items) {
      const key = String(keyOf(item));
      let node = spare.get(key);
      spare.delete(key);
      if (!node) {
        node = make(item);
        node.setAttribute("data-key", key);
      }
      if (update) update(node, item);
      if (host.children[at] !== node) host.insertBefore(node, host.children[at] || null);
      at++;
    }
    for (const node of spare.values()) node.remove();
  }

  /** A titled group of rows. @returns {any} where the rows go */
  function stCard(host, title, className) {
    const sect = stEl("section", "st-sect");
    if (title) sect.appendChild(stEl("h2", "st-sect-title", title));
    const card = stEl("div", "st-card" + (className ? " " + className : ""));
    sect.appendChild(card);
    host.appendChild(sect);
    return card;
  }

  /** What a setting belongs to: every project, or the one that is open. */
  const stScopeWord = (scope) => (scope === "app" ? i18n("st.scope.all") : st.workspace.name || i18n("st.scope.project"));

  /** What a row belongs to; a page of one kind says it at its head instead. */
  function stScope(scope = "project") {
    const tag = stEl("span", "st-scope", stScopeWord(scope));
    tag.setAttribute("data-scope", scope);
    return tag;
  }

  /**
   * One setting: its name, what it means, what it belongs to, the control, and
   * the line where a save says how it went. `key` is how search, tests and a
   * save find the row.
   * @param {any} host
   * @param {{key: string, name: string, hint?: string, scope?: "app" | "project", wide?: boolean}} o
   */
  function stRow(host, o) {
    const row = stEl("div", "st-row" + (o.wide ? " st-row-wide" : ""));
    row.setAttribute("data-row", o.key);
    const text = stEl("div", "st-row-text");
    const head = stEl("div", "st-row-head");
    const name = stEl("span", "st-row-name", o.name);
    name.id = "st-name-" + o.key;
    head.appendChild(name);
    head.appendChild(stScope(o.scope));
    text.appendChild(head);
    const hint = stEl("div", "st-row-hint", o.hint || "");
    hint.hidden = !o.hint;
    text.appendChild(hint);
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    const control = stEl("div", "st-row-control");
    row.append(text, control, status);
    host.appendChild(row);
    return { row, control, status, name, hint };
  }

  /** @param {any} status @param {string} text @param {string=} state "ok" | "error" | "busy" */
  function stSay(status, text, state) {
    status.textContent = text;
    status.hidden = !text;
    status.className = "st-status" + (state ? " st-" + state : "");
  }

  /**
   * A control bound to one value. What the person has typed and not saved stays
   * in st.drafts, over whatever the core sends meanwhile; what was sent shows
   * until the core's next state; a refused save puts the core's value back.
   *
   * auto: saved as soon as it changes, with the message `save` returns (null for
   * nothing to save). Without it the value waits for a button (stSubmit).
   * @param {{key: string, control: any, read: () => any, status?: any, type?: "check" | "select" | "text",
   *   save?: (value: any) => (Record<string, unknown> | null), check?: (value: any) => string}} o
   *   check says why a value cannot be saved; it stays where it was typed.
   */
  function stBind(o) {
    const control = o.control;
    const check = o.type === "check";
    const get = () => (check ? Boolean(control.checked) : control.value);
    const set = (v) => {
      if (check) control.checked = Boolean(v);
      else if (control.value !== String(v ?? "")) control.value = String(v ?? "");
    };
    const field = {
      key: o.key,
      control,
      sent: undefined,
      /** The save that carries `sent`, and whether the core has answered it. */
      rid: 0,
      settled: false,
      /** What the control stands for now: what was sent, else what the core has. */
      value: () => (field.sent !== undefined ? field.sent : o.read()),
      refresh() {
        if (st.drafts.has(o.key)) set(st.drafts.get(o.key));
        else if (field.sent !== undefined) set(field.sent);
        else set(o.read());
      },
    };
    const typed = () => st.drafts.set(o.key, get());
    control.addEventListener("input", typed);
    if (!o.save) {
      control.addEventListener("change", typed);
    } else {
      control.addEventListener("change", () => {
        const value = get();
        const reason = o.check ? o.check(value, control) : "";
        if (reason) {
          st.drafts.set(o.key, value);
          return stSay(o.status, reason, "error");
        }
        st.drafts.delete(o.key);
        const message = o.save(value);
        if (!message) return field.refresh();
        field.sent = value;
        field.settled = false;
        // An older save's answer says nothing about a newer one's value.
        const rid = stSend(message, {
          status: o.status,
          done: () => {
            if (field.rid === rid) field.settled = true;
          },
          failed: () => {
            if (field.rid !== rid) return;
            field.sent = undefined;
            field.refresh();
          },
        });
        field.rid = rid;
      });
    }
    st.fields.set(o.key, field);
    field.refresh();
    return field;
  }

  /** A select's options, rebuilt only when they change, so an open list stays.
   * A third `true` leaves an option there to be shown, not picked. */
  function stOptions(select, options) {
    const sig = JSON.stringify(options);
    if (select.getAttribute("data-options") === sig) return;
    select.setAttribute("data-options", sig);
    select.textContent = "";
    for (const [value, label, shown] of options) {
      const o = stEl("option", "", label);
      o.value = value;
      if (shown) o.disabled = true;
      select.appendChild(o);
    }
  }

  /** A switch: a checkbox drawn as one. @returns {{wrap: any, box: any}} */
  function stSwitch(label) {
    const wrap = stEl("label", "st-switch");
    const box = stEl("input");
    box.type = "checkbox";
    if (label) box.setAttribute("aria-label", label);
    wrap.append(box, stEl("span", "st-switch-ui"));
    return { wrap, box };
  }

  /**
   * Why a number field's value cannot be saved, or "". Without a step it takes
   * whole numbers only; emptyOk says an empty field is a setting of its own.
   * @param {string} value @param {{min?: number, step?: number, emptyOk?: boolean}} o
   * @param {any} control a number field gives "" for text it cannot read, too
   */
  function stBadNumber(value, o, control) {
    const unreadable = Boolean(control.validity && control.validity.badInput);
    if (value === "") return o.emptyOk && !unreadable ? "" : i18n("st.number.missing");
    const n = Number(value);
    const min = o.min || 0;
    const whole = o.step === undefined;
    if (Number.isFinite(n) && n >= min && (!whole || Number.isInteger(n))) return "";
    return i18n(whole ? "st.number.whole" : "st.number.any", { min });
  }

  /**
   * The drafts a button is about to send. The function it returns drops them
   * once saved, but not one that was typed over meanwhile.
   * @param {string[]} keys
   */
  function stDrafts(...keys) {
    const was = keys.map((key) => [key, st.drafts.get(key)]);
    return () => {
      for (const [key, value] of was) if (st.drafts.get(key) === value) st.drafts.delete(key);
    };
  }

  /**
   * The tool switches the person has moved and not saved, kept across a list
   * that is drawn again. A switch says in data-was what the core had.
   * @param {any} host @returns {[string, boolean][]}
   */
  const stMoved = (host) =>
    Array.from(host.querySelectorAll("[data-tool]"))
      .filter((b) => b.checked !== ((b.getAttribute("data-sent") || b.getAttribute("data-was")) === "on"))
      .map((b) => [b.getAttribute("data-tool"), b.checked]);

  /**
   * Note what a save carries, so that a switch moved after it counts as moved
   * from that. The function it returns takes the note back: nothing was saved.
   * @param {any} host
   */
  function stSent(host) {
    const boxes = Array.from(host.querySelectorAll("[data-tool]"));
    for (const b of boxes) b.setAttribute("data-sent", b.checked ? "on" : "off");
    return () => {
      for (const b of boxes) b.removeAttribute("data-sent");
    };
  }

  /** @param {any} host @param {[string, boolean][]} moved */
  function stMove(host, moved) {
    const to = new Map(moved);
    for (const b of Array.from(host.querySelectorAll("[data-tool]"))) {
      if (to.has(b.getAttribute("data-tool"))) b.checked = to.get(b.getAttribute("data-tool"));
    }
  }

  /**
   * A row with a control of one kind, bound.
   * @param {any} host @param {any} o as stRow and stBind take, plus type:
   *   "switch" | "number" | "text" | "password" | "area" | "select", options, min, step, placeholder
   */
  function stSetting(host, o) {
    const r = stRow(host, { ...o, wide: o.wide || o.type === "area" });
    let control;
    if (o.make) {
      control = o.make();
      r.control.appendChild(control);
    } else if (o.type === "switch") {
      const s = stSwitch("");
      control = s.box;
      r.control.appendChild(s.wrap);
    } else {
      control = stEl(o.type === "area" ? "textarea" : o.type === "select" ? "select" : "input", "st-input");
      if (o.type === "area") control.rows = o.rows || 4;
      else if (o.type !== "select") control.type = o.type;
      if (o.min !== undefined) control.min = String(o.min);
      if (o.step !== undefined) control.step = String(o.step);
      if (o.placeholder) control.placeholder = o.placeholder;
      control.autocomplete = "off";
      control.spellcheck = false;
      if (o.options) stOptions(control, o.options);
      r.control.appendChild(control);
    }
    control.setAttribute("aria-labelledby", r.name.id);
    const field = stBind({
      key: o.key,
      control,
      read: o.read,
      status: r.status,
      type: o.type === "switch" ? "check" : o.type,
      save: o.save,
      check: o.type === "number" ? (v, c) => stBadNumber(v, o, c) : undefined,
    });
    return { ...r, field, input: control };
  }

  /**
   * One of a few values, as buttons in a row or, with `draw`, as lines of its
   * own making. It has a value and tells of a change, so stBind takes it for a
   * field. The arrows move along it and choose nothing.
   * @param {[string, string][]} options value and name
   * @param {{className?: string, item?: string, draw?: (button: any, value: string) => void,
   *   may?: (value: string, choose: () => void) => boolean}=} o
   *   may: false holds a choice back until `choose` is called
   */
  function stRadios(options, o = {}) {
    const group = stEl("div", o.className || "st-seg");
    group.setAttribute("role", "radiogroup");
    let value = "";
    const buttons = options.map(([v, name]) => {
      const b = stEl("button", o.item || "st-seg-btn", o.draw ? "" : name);
      b.type = "button";
      b.setAttribute("role", "radio");
      b.setAttribute("data-value", v);
      if (o.draw) o.draw(b, v);
      const choose = () => {
        group.value = v;
        group.dispatchEvent(new Event("change"));
      };
      b.addEventListener("click", () => {
        if (v !== value && (!o.may || o.may(v, choose))) choose();
      });
      group.appendChild(b);
      return b;
    });
    Object.defineProperty(group, "value", {
      get: () => value,
      set(v) {
        value = String(v);
        const on = buttons.find((b) => b.getAttribute("data-value") === value);
        for (const b of buttons) {
          b.setAttribute("aria-checked", b === on ? "true" : "false");
          b.tabIndex = b === (on || buttons[0]) ? 0 : -1;
        }
      },
    });
    group.addEventListener("keydown", (ev) => {
      const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
      const at = buttons.indexOf(document.activeElement);
      if (!step || at < 0) return;
      ev.preventDefault();
      buttons[(at + step + buttons.length) % buttons.length].focus();
    });
    group.value = "";
    return group;
  }

  /** The button was off while its work ran and lost the focus: it gets it back, unless the person has moved on. */
  function stRefocus(button) {
    const at = document.activeElement;
    if (!at || at === document.body) button.focus();
  }

  /** A row of buttons under a form, with the line that says how it went. */
  function stActions(host) {
    const row = stEl("div", "st-actions");
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    host.appendChild(row);
    host.appendChild(status);
    return { row, status };
  }

  /** Whether nothing above `node` hides it. @param {any} node */
  function stOnScreen(node) {
    for (let n = node; n; n = n.parentNode) if (n.hidden) return false;
    return true;
  }

  /**
   * A button that asks once more, in place, before it does what it says.
   * `question` may be a function: asked when the button is pressed. `back` takes
   * the question away unanswered.
   */
  function stConfirm(label, question, onYes) {
    const node = stEl("span", "st-confirm");
    let release = () => {};
    const back = () => {
      release();
      node.textContent = "";
      node.appendChild(button);
    };
    const button = stButton(label, () => {
      node.textContent = "";
      const yes = stButton(label, () => {
        back();
        onYes();
      }, "danger");
      yes.setAttribute("data-yes", "");
      const no = stButton(i18n("start.cancel"), () => (back(), button.focus()));
      node.append(stEl("span", "", typeof question === "function" ? question() : question), yes, no);
      release = stCloser(() => (back(), button.focus()), node);
      // On the way back: the key that asked the question can still be down.
      no.focus();
    }, "danger");
    node.appendChild(button);
    return { node, button, back };
  }

  /** A button that is a drawing; `label` is its name for everyone else. */
  function stIconButton(icon, label, onClick) {
    const b = stButton("", onClick, "icon");
    b.innerHTML = orchIconMarkup(icon, { size: "md" });
    b.title = label;
    b.setAttribute("aria-label", label);
    return b;
  }

  /**
   * Ask in a place of its own before doing something, and give the focus back.
   * @param {any} slot an empty node, hidden until there is a question
   * @param {any} question a node @param {string} label the yes
   * @param {any} back what gets the focus after a no @param {() => void} onYes
   * @param {string=} kind the yes button's
   */
  function stAsk(slot, question, label, back, onYes, kind = "primary") {
    if (!slot.hidden) return;
    let release = () => {};
    const close = () => {
      release();
      slot.textContent = "";
      slot.hidden = true;
    };
    const no = () => (close(), back.focus());
    const yes = stButton(label, () => (no(), onYes()), kind);
    yes.setAttribute("data-yes", "");
    const cancel = stButton(i18n("start.cancel"), no);
    const row = stEl("div", "st-ask-row");
    row.append(cancel, yes);
    slot.append(question, row);
    slot.hidden = false;
    release = stCloser(no, slot);
    // On the way back: the key that asked the question can still be down.
    cancel.focus();
  }

  /**
   * A button that opens a list of actions under it.
   * @param {any} button @param {() => [string, string, () => void, string?][]} items
   *   data-act, label, what it does, "danger"; read each time it opens
   * @returns {any} the node to put on the page
   */
  function stMenu(button, items) {
    const node = stEl("span", "st-menu-at");
    node.appendChild(button);
    button.setAttribute("aria-haspopup", "menu");
    button.setAttribute("aria-expanded", "false");
    let menu = null;
    let release = () => {};
    const outside = (ev) => node.contains(ev.target) || close();
    function close() {
      if (!menu) return;
      menu.remove();
      menu = null;
      release();
      button.setAttribute("aria-expanded", "false");
      document.removeEventListener("pointerdown", outside);
    }
    const back = () => (close(), button.focus());
    button.addEventListener("click", () => {
      if (menu) return back();
      menu = stEl("div", "st-menu");
      menu.setAttribute("role", "menu");
      menu.setAttribute("aria-label", button.getAttribute("aria-label") || button.textContent);
      for (const [act, label, run, kind] of items()) {
        const b = stEl("button", "st-menu-item" + (kind ? " st-menu-" + kind : ""), label);
        b.type = "button";
        b.setAttribute("role", "menuitem");
        b.setAttribute("tabindex", "-1");
        b.setAttribute("data-act", act);
        b.addEventListener("click", () => (back(), run()));
        menu.appendChild(b);
      }
      menu.addEventListener("keydown", (ev) => {
        const all = Array.from(menu.children);
        const at = all.indexOf(document.activeElement);
        // The key that opened the menu, still held, presses nothing in it.
        if (ev.repeat && (ev.key === "Enter" || ev.key === " ")) return ev.preventDefault();
        if (ev.key === "Tab") return close();
        const to = { ArrowDown: (at + 1) % all.length, ArrowUp: (at - 1 + all.length) % all.length, Home: 0, End: all.length - 1 }[ev.key];
        if (to === undefined) return;
        ev.preventDefault();
        all[to].focus();
      });
      node.appendChild(menu);
      release = stCloser(back, menu);
      button.setAttribute("aria-expanded", "true");
      document.addEventListener("pointerdown", outside);
      menu.children[0].focus();
      if (menu.scrollIntoView) menu.scrollIntoView({ block: "nearest" });
    });
    return node;
  }
