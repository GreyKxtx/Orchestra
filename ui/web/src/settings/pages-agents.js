  // Agent › Own agents: the project's subagents, their prompt and their tools.

  const ST_TOOL_GROUPS = [
    ["fs", ["ls", "read", "glob", "write", "edit", "fs.delete", "fs.rename", "diff.preview", "ast_rename"]],
    ["search", ["grep", "symbols", "explore", "semantic_search", "repo_map"]],
    ["exec", /^bash(\.|$)/],
    ["web", ["webfetch", "websearch"]],
    ["browser", /^browser\./],
    ["lsp", /^lsp\./],
    ["git", /^git\./],
    ["github", /^gh\./],
    ["session", /^(todowrite|todoread|runtime_query|question|memory_.*)$/],
    ["tasks", /^(task_|plan_)/],
    ["other", /./],
  ];

  const stToolGroup = (name) =>
    ST_TOOL_GROUPS.find(([, m]) => (Array.isArray(m) ? m.includes(name) : m.test(name)))[0];

  const stAgents = () => (st.state && st.state.agents && st.state.agents.agents) || [];
  const stToolCatalog = () => {
    const a = (st.state && st.state.agents) || {};
    return a.availableTools || a.available_tools || [];
  };

  /**
   * The tools of one agent, by group. `saved` is its list; empty for all of
   * them. read(): "" for all, a list, null for none, which a list cannot say.
   */
  function stToolChecks(host) {
    const hint = stEl("p", "st-row-hint");
    const groups = stEl("div", "st-tools");
    host.append(hint, groups);
    let sig = "";
    const boxes = () => Array.from(groups.querySelectorAll("[data-tool]"));
    const count = () => {
      for (const g of Array.from(groups.children)) {
        const mine = Array.from(g.querySelectorAll("[data-tool]"));
        const on = mine.filter((b) => b.checked).length;
        const master = g.querySelector("[data-group]");
        master.checked = on === mine.length;
        master.indeterminate = on > 0 && on < mine.length;
        g.querySelector(".st-meta").textContent = on + "/" + mine.length;
      }
      const all = boxes();
      const on = all.filter((b) => b.checked).length;
      hint.textContent = !all.length
        ? i18n("set.agent.catalog_na")
        : on === all.length ? i18n("set.agent.tools_full", { n: all.length }) : i18n("set.agent.tools_on", { on, total: all.length });
    };
    return {
      show(saved) {
        const catalog = stToolCatalog().length ? stToolCatalog() : saved || [];
        const next = JSON.stringify([catalog, saved || []]);
        if (next === sig) return;
        sig = next;
        const moved = stMoved(groups);
        groups.textContent = "";
        const all = !saved || !saved.length;
        for (const [group] of ST_TOOL_GROUPS) {
          const mine = catalog.filter((n) => stToolGroup(n) === group).sort();
          if (!mine.length) continue;
          const box = stEl("div", "st-group-tools");
          const head = stEl("div", "st-tool-head");
          const open = stEl("button", "st-btn st-btn-quiet", i18n("st.tools." + group));
          open.type = "button";
          open.setAttribute("aria-expanded", "false");
          const body = stEl("div", "st-tool-list");
          body.hidden = true;
          open.addEventListener("click", () => {
            body.hidden = !body.hidden;
            open.setAttribute("aria-expanded", body.hidden ? "false" : "true");
          });
          const master = stSwitch(i18n("set.agent.toggle_all", { cat: i18n("st.tools." + group) }));
          master.box.setAttribute("data-group", group);
          master.box.addEventListener("change", () => {
            for (const b of Array.from(body.querySelectorAll("[data-tool]"))) b.checked = master.box.checked;
            count();
          });
          head.append(open, stEl("span", "st-meta"), master.wrap);
          for (const name of mine) {
            const row = stEl("div", "st-tool");
            const s = stSwitch(name);
            s.box.setAttribute("data-tool", name);
            s.box.checked = all || saved.includes(name);
            s.box.setAttribute("data-was", s.box.checked ? "on" : "off");
            s.box.addEventListener("change", count);
            row.append(stEl("span", "st-mono", name), s.wrap);
            body.appendChild(row);
          }
          box.append(head, body);
          groups.appendChild(box);
        }
        stMove(groups, moved);
        count();
      },
      read() {
        const all = boxes();
        const on = all.filter((b) => b.checked).map((b) => b.getAttribute("data-tool"));
        return on.length === all.length ? "" : on.length ? on : null;
      },
    };
  }

  /** One agent's form; `name` is "" for a new one. */
  function stAgentItem(name) {
    const item = stEl("div", "st-item");
    item.setAttribute("data-row", "agent:" + (name || "+new"));
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", "agent:" + name);
    const text = stEl("span", "st-item-text");
    text.append(stEl("span", "st-row-name", name || i18n("set.agent.new")), stEl("span", "st-row-hint"));
    const chev = stEl("span", "st-ico st-chev");
    chev.innerHTML = orchIconMarkup(name ? "chevron-down" : "plus", { size: "sm" });
    head.append(text, stScope(), chev);
    const body = stEl("div", "st-item-body");
    body.hidden = true;
    item.append(head, body);
    let tools = null;
    let form = null;
    const now = () => stAgents().find((a) => a.name === name) || { name: "", system_prompt: "", tools: [] };
    const id = name || "+new";

    function fill() {
      const who = stSetting(body, { key: "agentName:" + id, name: i18n("set.agent.name"), type: "text", placeholder: "reviewer", read: () => now().name });
      const prompt = stSetting(body, { key: "agentPrompt:" + id, name: i18n("set.agent.system_prompt"), type: "area", rows: 6, read: () => now().system_prompt || "" });
      const picks = stRow(body, { key: "agentTools:" + id, name: i18n("set.agent.tools"), hint: i18n("set.agent.tools_hint"), wide: true });
      tools = stToolChecks(picks.control);
      const actions = stActions(body);
      const save = stButton(i18n("set.agent.save"), () => {
        const list = tools.read();
        if (list === null) return stSay(actions.status, i18n("set.agent.need_one_tool"), "error");
        const forget = stDrafts("agentName:" + id, "agentPrompt:" + id);
        const done = () => {
          forget();
          // A new agent's form closes, unless the next one is already being typed.
          if (!name && !["agentName:", "agentPrompt:"].some((k) => st.drafts.has(k + id))) close();
        };
        const unsent = stSent(picks.control);
        stSend({ type: "upsertAgent", name: who.input.value, system_prompt: prompt.input.value, tools: list }, { button: save, status: actions.status, done, failed: unsent });
      }, "primary");
      save.setAttribute("data-act", "upsertAgent");
      if (name) {
        const remove = stConfirm(i18n("set.agent.delete"), i18n("st.confirm_delete", { name }), () =>
          stSend({ type: "deleteAgent", name }, { status: actions.status })
        );
        remove.button.setAttribute("data-act", "deleteAgent");
        actions.row.appendChild(remove.node);
      }
      actions.row.appendChild(save);
      form = { status: actions.status };
    }

    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      if (!body.hidden) return;
      if (!form) fill();
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      tools.show(now().tools);
    };
    body.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stRefresh = () => {
      const a = now();
      const n = (a.tools || []).length;
      text.children[1].textContent = name ? (n ? i18n("set.agent.tools_n", { n }) : i18n("set.agent.tools_all")) : "";
      if (form) tools.show(a.tools);
    };
    return item;
  }

  const agentsPage = {
    id: "agents",
    category: "agent",
    title: "set.agent.custom",
    icon: "mode-agent",
    needs: ["agents.list"],
    build(host) {
      const card = stCard(host, "");
      const empty = stEl("p", "st-why", i18n("set.agent.none"));
      host.insertBefore(empty, card.parentNode);
      return () => {
        const names = stAgents().map((a) => a.name);
        empty.hidden = names.length > 0;
        stKeyed(card, [...names, ""], (n) => "agent:" + n, stAgentItem, (node) => node.stRefresh());
      };
    },
  };
