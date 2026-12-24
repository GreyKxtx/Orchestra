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
    head.appendChild(stEl("span", "st-scope", i18n(o.scope === "app" ? "st.scope.app" : "st.scope.project")));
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
   *   save?: (value: any) => (Record<string, unknown> | null)}} o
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
        st.drafts.delete(o.key);
        const message = o.save(value);
        if (!message) return field.refresh();
        field.sent = value;
        stSend(message, {
          status: o.status,
          done: () => {},
          failed: () => {
            field.sent = undefined;
            field.refresh();
          },
        });
      });
    }
    st.fields.set(o.key, field);
    field.refresh();
    return field;
  }

  /** A select's options, rebuilt only when they change, so an open list stays. */
  function stOptions(select, options) {
    const sig = JSON.stringify(options);
    if (select.getAttribute("data-options") === sig) return;
    select.setAttribute("data-options", sig);
    select.textContent = "";
    for (const [value, label] of options) {
      const o = stEl("option", "", label);
      o.value = value;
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
   * A row with a control of one kind, bound.
   * @param {any} host @param {any} o as stRow and stBind take, plus type:
   *   "switch" | "number" | "text" | "password" | "area" | "select", options, min, step, placeholder
   */
  function stSetting(host, o) {
    const r = stRow(host, { ...o, wide: o.type === "area" });
    let control;
    if (o.type === "switch") {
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
    });
    return { ...r, field, input: control };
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

  /** A button that asks once more, in place, before it does what it says. */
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
      node.append(stEl("span", "", question), yes, no);
      release = stCloser(() => (back(), button.focus()), node);
      // On the way back: the key that asked the question can still be down.
      no.focus();
    }, "danger");
    node.appendChild(button);
    return { node, button };
  }
