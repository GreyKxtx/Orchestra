  // Models › Roles: which models the orchestrator, the department leads, the
  // workers and the embeddings use, and how a worker's result is checked.

  const ST_ROLES = ["planner", "lead", "complex", "focused", "micro", "embed"];
  const ST_TIERS = { planner: "L5", lead: "L4", complex: "L3", focused: "L3", micro: "L1", embed: "EMB" };

  const stRoleSlots = (role) => (role.key === "embed" ? 1 : 3);
  const stRoleModels = (role) => (role.models && role.models.length ? role.models : role.model ? [role.model] : []);
  const stRoleName = (role) => (ST_ROLES.includes(role.key) ? i18n("orch.role." + role.key) : role.label || role.key);

  /** The provider a role's requests go to. */
  const stRoleProvider = (role) =>
    String(role.provider || "").trim() || (st.state.orchestra && st.state.orchestra.mainProvider) || stActiveProvider();

  const stProviderChoices = () => [
    ["", i18n("set.prov.main_global")],
    ...stProviders()
      .filter((p) => p.ready || p.configured || p.active)
      .map((p) => [p.key, p.name || p.key]),
  ];

  /** The roles as the core has them, or as just sent. */
  let stRolesSent = null;
  /** The save that carries them, and whether the core has answered it. */
  let stRolesRid = 0;
  let stRolesSettled = false;
  const stRoles = () => stRolesSent || (st.state && st.state.orchestra && st.state.orchestra.roles) || [];

  /**
   * What a save of roles carries. The core writes every role it is given, so a
   * planner or embeddings change goes alone and a tier takes only the tiers,
   * which it replaces together.
   * @param {any[]} roles @param {string=} key the role changed; none for all
   */
  function stRolesToSend(roles, key) {
    if (!key) return roles;
    if (key === "planner" || key === "embed") return roles.filter((r) => r.key === key);
    return roles.filter((r) => r.key !== "planner" && r.key !== "embed");
  }

  /** @param {any[]} roles @param {any} status @param {string=} key */
  function stSaveRoles(roles, status, key) {
    stRolesSent = roles;
    stRolesSettled = false;
    const rid = stSend({ type: "saveOrchestra", roles: stRolesToSend(roles, key) }, {
      status,
      done: () => {
        if (stRolesRid === rid) stRolesSettled = true;
      },
      failed: () => {
        if (stRolesRid !== rid) return;
        stRolesSent = null;
        stRender();
      },
    });
    stRolesRid = rid;
    stRender();
  }

  /** The list a role's models are picked from, under its row. */
  function stRolePicker(row, key) {
    const panel = stEl("div", "st-picker");
    panel.hidden = true;
    const search = stEl("input", "st-input");
    search.type = "search";
    search.placeholder = i18n("model.search");
    search.setAttribute("aria-label", i18n("model.search"));
    const context = stEl("select", "st-input");
    context.setAttribute("aria-label", i18n("set.orch.ctx_filter_aria"));
    stOptions(context, [
      ["0", i18n("set.orch.ctx_any")],
      ...[32768, 65536, 131072, 262144, 524288, 1000000].map((n) => [String(n), n >= 1000000 ? "1M+" : n / 1024 + "k+"]),
    ]);
    const hint = stEl("p", "st-row-hint");
    const list = stEl("div", "st-picks");
    const bar = stEl("div", "st-actions");
    panel.append(search, context, hint, list, bar);
    let chosen = [];
    let release = () => {};
    const role = () => stRoles().find((r) => r.key === key);
    const close = () => {
      panel.hidden = true;
      release();
    };

    function paint() {
      const r = role();
      if (!r) return close();
      const max = stRoleSlots(r);
      const provider = stProviders().find((p) => p.key === stRoleProvider(r));
      const min = Number(context.value) || 0;
      const q = String(search.value || "").trim().toLowerCase();
      let models = ((provider && provider.models) || []).filter(
        (m) => (!q || m.id.toLowerCase().includes(q)) && (!min || (m.context_tokens || 0) >= min)
      );
      if (r.key === "embed") {
        const embedding = models.filter((m) => /embed|nomic|bge-|e5-|gte-|minilm|voyage/i.test(m.id));
        if (embedding.length) models = embedding;
      }
      context.hidden = r.key === "embed";
      hint.textContent = !(provider && provider.models && provider.models.length)
        ? (provider && provider.models_error) || i18n("set.orch.no_models")
        : r.key === "embed"
          ? i18n("set.orch.hint_embed")
          : chosen.length >= max ? i18n("set.orch.hint_max") : i18n("set.orch.hint_select", { max });
      stKeyed(
        list,
        models,
        (m) => m.id,
        (m) => {
          const b = stEl("button", "st-pick");
          b.type = "button";
          b.setAttribute("data-model", m.id);
          b.append(stEl("span", "st-slot"), stEl("span", "st-mono", m.id), stEl("span", "st-meta", stContext(m.context_tokens)));
          b.addEventListener("click", () => {
            const at = chosen.indexOf(m.id);
            if (at >= 0) chosen.splice(at, 1);
            else if (chosen.length < stRoleSlots(role())) chosen.push(m.id);
            paint();
          });
          return b;
        },
        (b, m) => {
          const at = chosen.indexOf(m.id);
          b.children[0].textContent = at >= 0 ? String(at + 1) : "";
          b.setAttribute("aria-pressed", at >= 0 ? "true" : "false");
          b.disabled = at < 0 && chosen.length >= max;
        }
      );
    }
    search.addEventListener("input", paint);
    context.addEventListener("change", paint);
    const apply = stButton(i18n("set.apply"), () => {
      const roles = stRoles().map((r) => (r.key === key ? { ...r, models: chosen.slice(), model: chosen[0] || "" } : r));
      close();
      stSaveRoles(roles, row.status, key);
    }, "primary");
    apply.setAttribute("data-act", "saveOrchestra");
    bar.append(apply, stButton(i18n("start.cancel"), close));

    return {
      panel,
      paint: () => !panel.hidden && paint(),
      toggle() {
        if (!panel.hidden) return close();
        chosen = stRoleModels(role() || {}).slice(0, stRoleSlots(role() || {}));
        search.value = "";
        context.value = "0";
        panel.hidden = false;
        release = stCloser(close, panel);
        paint();
      },
    };
  }

  /** One role: its provider, and its models in the order they are tried. */
  function stRoleRow(host, r) {
    const key = r.key;
    const known = ST_ROLES.includes(key);
    const row = stRow(host, {
      key: "role:" + key,
      name: stRoleName(r),
      hint: known ? i18n("set.role." + key + ".desc") + " " + i18n("set.role." + key + ".example") : "",
      wide: true,
    });
    const tier = r.tier || ST_TIERS[key];
    if (tier) row.name.parentNode.insertBefore(stEl("span", "st-tier", tier), row.name);
    const provider = stEl("select", "st-input");
    provider.setAttribute("aria-label", stRoleName(r) + " · " + i18n("set.prov.provider"));
    const models = stButton("", () => picker.toggle());
    models.classList.add("st-mono");
    models.setAttribute("data-pick", key);
    row.control.append(provider, models);
    const picker = stRolePicker(row, key);
    row.row.appendChild(picker.panel);
    provider.addEventListener("change", () => {
      const roles = stRoles().map((x) => (x.key === key ? { ...x, provider: provider.value, models: [], model: "" } : x));
      stSaveRoles(roles, row.status, key);
    });
    const node = stEl("div", "st-contents");
    host.insertBefore(node, row.row);
    node.appendChild(row.row);
    node.stRefresh = (role) => {
      stOptions(provider, stProviderChoices());
      provider.value = role.provider || "";
      const list = stRoleModels(role);
      models.textContent = list.length
        ? list.map((m, i) => (list.length > 1 ? `${i + 1}. ${m}` : m)).join("  ")
        : i18n("set.orch.pick_models");
      picker.paint();
    };
    return node;
  }

  /** The worker tiers by name, with the level each stands for. */
  const ST_WORKER_TIERS = { lead: "lead · L4", complex: "complex · L3", focused: "focused · L3", micro: "micro · L1" };

  const rolesPage = {
    id: "roles",
    category: "models",
    title: "st.page.roles",
    icon: "role-lead",
    needs: ["runtime.get_orchestra"],
    build(host) {
      const actions = stActions(host);
      const refresh = stButton(i18n("set.refresh_models"), () =>
        stSend({ type: "refreshOrchModels" }, { button: refresh, status: actions.status, quiet: true })
      );
      refresh.setAttribute("data-act", "refreshOrchModels");
      stHeadTool(rolesPage, refresh);

      const shared = stCard(host, i18n("set.orch.title"));
      const all = stRow(shared, {
        key: "orchSharedProvider",
        name: i18n("set.orch.shared_provider"),
        hint: i18n("set.orch.shared_hint"),
      });
      const select = stEl("select", "st-input");
      select.setAttribute("aria-labelledby", all.name.id);
      // It takes every role's models with it, so it waits for a button.
      const give = stButton(i18n("st.roles.to_all"), () =>
        stSaveRoles(stRoles().map((r) => ({ ...r, provider: select.value, models: [], model: "" })), all.status)
      );
      give.setAttribute("data-act", "saveOrchestra");
      all.control.append(select, give);

      const roles = stCard(host, i18n("st.roles.title"));
      const knobs = stCard(host, i18n("set.orch.verify_summary"));
      const o = () => (st.state && st.state.orchestra) || {};
      // A switch or a number says nothing about the roles.
      const save = (field) => (value) => ({ type: "saveOrchestra", roles: [], [field]: value });
      stSetting(knobs, { key: "orchVerifyEnabled", name: i18n("set.orch.verify_det"), type: "switch",
        read: () => o().workerVerifyEnabled !== false, save: save("workerVerifyEnabled") });
      stSetting(knobs, { key: "orchLLMVerify", name: i18n("set.orch.verify_llm"), type: "switch",
        read: () => Boolean(o().workerLLMVerifyEnabled), save: save("workerLLMVerifyEnabled") });
      stSetting(knobs, { key: "orchMaxRetries", name: i18n("set.orch.max_retries"), type: "number", min: 1,
        read: () => o().maxWorkerRetries ?? "", save: (v) => save("maxWorkerRetries")(Number(v)) });
      stSetting(knobs, { key: "orchMaxVerifyRetries", name: i18n("set.orch.max_verify_retries"), type: "number", min: 1,
        read: () => o().maxWorkerVerifyRetries ?? "", save: (v) => save("maxWorkerVerifyRetries")(Number(v)) });
      // Only a tier the config has can be its default: all four when it has none.
      const tiers = () => (o().tiers && o().tiers.length ? o().tiers : Object.keys(ST_WORKER_TIERS));
      // The config reads a tier's name in either case.
      const picked = () => {
        const set = String(o().defaultTier || "focused");
        return tiers().find((name) => name.toLowerCase() === set.toLowerCase()) || set;
      };
      const tier = stSetting(knobs, { key: "orchDefaultTier", name: i18n("set.orch.default_tier"), type: "select",
        read: () => (tiers().includes(picked()) ? picked() : ""),
        // None is not something the core can be told: it keeps the tier it has.
        save: (name) => (name ? save("defaultTier")(name) : null) });
      const offer = () =>
        stOptions(tier.input, [
          ...(tiers().includes(picked()) ? [] : [["", "—", true]]),
          ...tiers().map((name) => [name, ST_WORKER_TIERS[name] || name]),
        ]);

      stRolesSent = null;
      stRolesSettled = false;
      let seen = null;
      return () => {
        // A fresh read of the core replaces what was sent, once it was saved.
        if (st.state !== seen) {
          seen = st.state;
          if (stRolesSettled) stRolesSent = null;
          stRolesSettled = false;
        }
        stKeyed(roles, stRoles(), (r) => r.key, (r) => stRoleRow(roles, r), (node, r) => node.stRefresh(r));
        stOptions(select, stProviderChoices());
        offer();
        const used = [...new Set(stRoles().map((r) => r.provider || ""))];
        if (document.activeElement !== select && used.length === 1) select.value = used[0];
      };
    },
  };
