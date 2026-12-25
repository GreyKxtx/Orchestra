  // Integrations › MCP servers, the catalogue: what comes with Orchestra, to
  // add to the project. The registry on the network cannot be reached from
  // this page, so the search is over the list it has.

  const ST_MCP_CATS = ["All", "Installable", "Featured", "Remote"];

  function stInCategory(cat, e) {
    if (cat === "All") return true;
    if (cat === "Installable") return e.installable !== false && Boolean(e.command);
    if (cat === "Featured") return e.source === "local" || (e.tags || []).includes("featured");
    return e.installable === false || (e.tags || []).includes("remote") || e.category === "Remote";
  }

  /** @param {any} installed the card of the project's servers, where a form opens */
  function stMcpCatalog(host, installed) {
    const card = stCard(host, i18n("st.mcp.catalog"));
    const sect = card.parentNode;
    const bar = stEl("div", "st-catalog-bar");
    const search = stEl("input", "st-input");
    search.type = "search";
    search.id = "st-mcp-search";
    search.placeholder = i18n("set.mcp.search_ph");
    search.setAttribute("aria-label", i18n("set.mcp.search_ph"));
    const cats = stEl("div", "st-seg");
    let cat = "All";
    const entries = () => (st.state && st.state.mcpCatalog && st.state.mcpCatalog.entries) || [];
    for (const c of ST_MCP_CATS) {
      const b = stEl("button", "st-seg-btn", i18n("set.mcp.cat." + c.toLowerCase()));
      b.type = "button";
      b.setAttribute("data-cat", c);
      b.setAttribute("aria-pressed", c === cat ? "true" : "false");
      b.addEventListener("click", () => {
        cat = c;
        for (const x of Array.from(cats.children)) x.setAttribute("aria-pressed", x === b ? "true" : "false");
        update();
      });
      cats.appendChild(b);
    }
    bar.append(search, cats);
    sect.insertBefore(bar, card);
    sect.insertBefore(stEl("p", "st-row-hint", i18n("set.note.registry_local")), card);
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    sect.appendChild(status);
    search.addEventListener("input", () => update());

    /** A new server's form, filled from an entry that needs variables first. */
    function fill(e) {
      const root = (st.state && st.state.workspaceRoot) || ".";
      st.drafts.set("mcpName:+new", e.name || e.id || "");
      st.drafts.set("mcpCommand:+new", String(e.command || "").replace(/\$\{workspaceRoot\}/g, root));
      st.drafts.set("mcpEnv:+new", stEnvText((e.env || []).join("\n")));
    }

    function install(e) {
      const name = e.name || e.id;
      fill(e);
      if (e.envRequired) {
        const item = installed.children[installed.children.length - 1];
        item.stOpen();
        for (const k of ["mcpName:+new", "mcpCommand:+new", "mcpEnv:+new"]) st.fields.get(k).refresh();
        stSay(status, i18n("set.mcp.fill_env", { name: e.title || name }), "");
        st.fields.get("mcpEnv:+new").control.focus();
        return;
      }
      const command = st.drafts.get("mcpCommand:+new");
      const env = stEnvNamed(JSON.parse(st.drafts.get("mcpEnv:+new") || "{}"));
      stForgetServer("+new");
      stSend(
        { type: "upsertMCP", name, command, env, allowed_tools: "", call_timeout_s: 0, disabled: false },
        { status }
      );
    }

    function update() {
      const q = String(search.value || "").trim().toLowerCase();
      const shown = entries().filter(
        (e) => stInCategory(cat, e) && (!q || [e.name, e.title, e.id, e.description].join(" ").toLowerCase().includes(q))
      );
      card.hidden = !shown.length;
      stKeyed(
        card,
        shown,
        (e) => e.id || e.name,
        (e) => {
          const item = stEl("div", "st-row");
          item.setAttribute("data-row", "catalog:" + (e.id || e.name));
          const text = stEl("div", "st-row-text");
          const head = stEl("div", "st-row-head");
          head.append(stEl("span", "st-row-name", e.title || e.name || e.id), stScope());
          text.append(head, stEl("div", "st-row-hint", e.description || ""));
          const control = stEl("div", "st-row-control");
          item.append(text, control);
          if (e.installable === false || !e.command) {
            const b = stEl("span", "st-meta", i18n("set.mcp.remote_only"));
            b.title = i18n("set.mcp.remote_only_title");
            control.appendChild(b);
          } else {
            const b = stButton(i18n(e.envRequired ? "set.mcp.install_env" : "set.mcp.install"), () => install(e));
            b.setAttribute("data-install", e.id || e.name);
            control.appendChild(b);
          }
          if (e.homepage) {
            const docs = stButton(i18n("set.mcp.docs"), () => vscode.postMessage({ type: "openExternal", url: e.homepage }), "quiet");
            docs.setAttribute("data-act", "openExternal");
            control.appendChild(docs);
          }
          return item;
        },
        (item, e) => {
          // The server's own row says what it does now.
          const have = stServer(e.name || e.id);
          const b = item.querySelector("[data-install]");
          if (b) {
            b.disabled = Boolean(have);
            b.textContent = have ? i18n("set.mcp.installed") : i18n(e.envRequired ? "set.mcp.install_env" : "set.mcp.install");
          }
        }
      );
    }
    return { update };
  }
