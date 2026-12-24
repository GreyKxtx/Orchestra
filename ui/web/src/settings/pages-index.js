  // Project › Index: the code graph and the embeddings, what goes into them.

  const ST_STATS = [
    ["files", "files"], ["nodes", "symbols"], ["edges", "links"], ["embeddings", "embeddings"],
    ["funcs", "functions"], ["types", "types"], ["tests", "tests"], ["packages", "packages"],
  ];

  const stIndex = () => (st.state && st.state.index) || {};

  /** What index.configure is sent: it replaces the excluded folders whole. */
  function stIndexMessage(over) {
    const ix = stIndex();
    const value = (key, fallback) => (st.fields.has(key) ? st.fields.get(key).value() : fallback);
    return {
      type: "saveIndex",
      excludeDirs: value("excludeDirs", (ix.excludeDirs || []).join("\n")),
      contextLimitKB: Number(value("contextLimitKB", ix.contextLimitKB)) || undefined,
      limitsMaxFiles: Number(value("limitsMaxFiles", ix.limits && ix.limits.max_files)) || undefined,
      embedBatchSize: Number(value("embedBatchSize", ix.embed && ix.embed.batch_size)) || undefined,
      semanticAutoExplore: value("semanticAutoExplore", !ix.embed || ix.embed.semantic_auto_explore !== false),
      ...over,
    };
  }

  const indexPage = {
    id: "index",
    category: "project",
    title: "st.page.index",
    icon: "graph",
    needs: ["index.status"],
    on: {
      indexBusy: (msg) => stSay(indexPage.out, msg.busy ? msg.message || i18n("turn.working") : "", "busy"),
      indexActionResult: (msg) => {
        if (msg.action === "embed" && msg.result) stSay(indexPage.out, i18n("set.index.embed_result", msg.result), "ok");
        if (msg.action === "rebuild" && msg.graph) stSay(indexPage.out, i18n("set.index.graph_result", msg.graph), "ok");
      },
    },
    build(host) {
      const card = stCard(host, i18n("st.index.graph"));
      const stats = stEl("div", "st-stats");
      const cells = ST_STATS.map(([field, label]) => {
        const cell = stEl("div", "st-stat");
        const value = stEl("span", "st-stat-val", "—");
        cell.append(value, stEl("span", "st-row-hint", i18n("set.index.stat." + label)));
        stats.appendChild(cell);
        return [field, value];
      });
      const langs = stEl("p", "st-row-hint");
      const graph = stEl("p", "st-row-hint");
      const embed = stEl("p", "st-row-hint");
      const info = stEl("div", "st-row st-row-wide");
      info.setAttribute("data-row", "indexStats");
      info.append(stEl("span", "st-row-name", i18n("set.nav.index")), stats, langs, graph, embed);
      card.appendChild(info);
      const actions = stActions(card);
      const out = actions.status;
      indexPage.out = out;
      const action = (label, message, busy) => {
        const b = stButton(i18n(label), () => {
          stSend(message, { button: b, status: out, quiet: true });
          if (busy) stSay(out, i18n(busy), "busy");
        });
        b.setAttribute("data-act", message.type);
        actions.row.appendChild(b);
      };
      action("set.index.rebuild", { type: "rebuildGraph" }, "set.index.rebuilding");
      action("set.index.run_embed", { type: "runEmbed", rebuild: false }, "set.index.embedding");
      const open = stButton(i18n("set.index.open_graph"), () => vscode.postMessage({ type: "openGraphViewer" }), "quiet");
      open.setAttribute("data-act", "openGraphViewer");
      actions.row.appendChild(open);

      const scope = stCard(host, i18n("set.index.scope"));
      const number = (key, label, read, hint) =>
        stSetting(scope, { key, name: i18n(label), hint, type: "number", min: 1, read,
          save: (v) => (Number(v) > 0 ? stIndexMessage({ [key]: Number(v) }) : null) });
      stSetting(scope, { key: "excludeDirs", name: i18n("set.index.exclude"), type: "area", rows: 5,
        placeholder: ".git\nnode_modules", read: () => (stIndex().excludeDirs || []).join("\n"),
        save: (v) => stIndexMessage({ excludeDirs: v }) });
      number("contextLimitKB", "set.index.ctx_limit", () => stIndex().contextLimitKB || "");
      number("limitsMaxFiles", "set.index.max_files", () => (stIndex().limits && stIndex().limits.max_files) || "");

      const semantic = stCard(host, i18n("set.index.semantic"));
      stSetting(semantic, { key: "embedBatchSize", name: i18n("set.index.batch"), type: "number", min: 1,
        read: () => (stIndex().embed && stIndex().embed.batch_size) || "",
        save: (v) => (Number(v) > 0 ? stIndexMessage({ embedBatchSize: Number(v) }) : null) });
      stSetting(semantic, { key: "semanticAutoExplore", name: i18n("set.index.auto_explore"), type: "switch",
        read: () => !stIndex().embed || stIndex().embed.semantic_auto_explore !== false,
        save: (v) => stIndexMessage({ semanticAutoExplore: v }) });

      return () => {
        const g = stIndex().graph || {};
        for (const [field, value] of cells) value.textContent = g.available ? String(Number(g[field]) || 0) : "—";
        const found = Object.entries((g.available && g.langs) || {}).filter(([, n]) => Number(n) > 0);
        const total = found.reduce((sum, [, n]) => sum + Number(n), 0);
        langs.textContent = found
          .sort((a, b) => Number(b[1]) - Number(a[1]))
          .slice(0, 6)
          .map(([name, n]) => `${name} ${Math.round((Number(n) / total) * 100)}%`)
          .join(" · ");
        const missing = g.missing_embeddings || 0;
        const path = g.db_path || ".orchestra/ckg.db";
        graph.textContent = !g.available
          ? i18n("set.index.no_ckg")
          : missing > 0 ? i18n("set.index.need_embed", { n: missing, path }) : i18n("set.index.graph_ready", { path });
        const e = stIndex().embed || {};
        embed.textContent = !e.model
          ? i18n("st.index.no_embed_model")
          : e.provider ? i18n("set.index.embed_model_via", e) : i18n("set.index.embed_model", e);
      };
    },
  };
