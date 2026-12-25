// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/**
 * @typedef {import("../coreSession").ModelInfo} ModelInfo
 * @typedef {import("../coreSession").OrchestraConfigView} OrchestraConfigView
 * @typedef {import("../coreSession").OrchestraNamedProviderView} OrchestraNamedProviderView
 * @typedef {import("../coreSession").ProviderEntry} ProviderEntry
 * @typedef {{state: string, code: string, detail: string, error: string}} SignInEnd
 */

/** @param {unknown} v */
function numberOr0(v) {
  return typeof v === "number" ? v : 0;
}

/** @param {unknown} v @returns {any[]} */
function listOf(v) {
  return Array.isArray(v) ? v : [];
}

/**
 * How much a prompt can hold: the window the config asks the server for, or
 * the most the model can take, whichever is smaller. A local model run with
 * num_ctx 20000 overflows at 20000 however large its catalogue entry says it
 * could be.
 * @param {{numCtx: number, contextTokens: number}} llm
 */
function contextLimitOf(llm) {
  const known = [llm.numCtx, llm.contextTokens].filter((n) => n > 0);
  return known.length > 0 ? Math.min(...known) : 128000;
}

/**
 * The project's settings that wait for its trust, as the config names them:
 * the core adds in brackets, in English, why some of them do.
 * @param {any} st workspace.trust_status's answer @returns {string[]}
 */
function heldSettings(st) {
  if (!st || st.enforced === false || st.trusted) return [];
  return [...new Set(listOf(st.ignored).map((name) => String(name).replace(/ \((?!allow\)).*\)$/, "")))];
}

/** Whether two lists name the same settings, in whatever order. @param {string[]} a @param {string[]} b */
function sameSettings(a, b) {
  const [one, two] = [new Set(a), new Set(b)];
  return one.size === two.size && [...one].every((name) => two.has(name));
}

/** How a sign-in ended: the code is for the panel's own words, error for one it does not know. @param {any} r @returns {SignInEnd} */
function signInEnd(r) {
  const text = (/** @type {unknown} */ v) => String(v || "");
  return { state: text(r.state), code: text(r.code), detail: text(r.detail), error: text(r.error) };
}

/** @param {any} g the counts of a code graph */
function graphCounts(g) {
  return {
    files: Number(g?.files) || 0,
    nodes: Number(g?.nodes) || 0,
    edges: Number(g?.edges) || 0,
    embeddings: Number(g?.embeddings) || 0,
    missing_embeddings: Number(g?.missing_embeddings) || 0,
  };
}

/**
 * The core's settings, in the shape the settings panel and the chat read them.
 * @param {(method: string, params: Record<string, unknown>, timeoutMs: number) => Promise<any>} request
 */
function coreSettings(request) {
  /** @param {string} method @param {number} seconds @param {Record<string, unknown>=} params */
  const ask = async (method, seconds, params) => (await request(method, params || {}, seconds * 1000)) || {};

  return {
    async getLLM() {
      const r = await ask("runtime.get_llm", 15);
      return {
        provider: String(r.provider || ""),
        apiBase: String(r.api_base || ""),
        model: String(r.model || ""),
        apiKeySet: Boolean(r.api_key_set),
        apiKeyHint: String(r.api_key_hint || ""),
        temperature: numberOr0(r.temperature),
        maxTokens: numberOr0(r.max_tokens),
        timeoutS: numberOr0(r.timeout_s),
        promptFamily: String(r.prompt_family || ""),
        multimodal: Boolean(r.multimodal),
        numCtx: numberOr0(r.num_ctx),
        contextTokens: numberOr0(r.context_tokens),
      };
    },

    /** @param {Record<string, unknown>} params as runtime.configure_llm takes them */
    configureLLM: (params) => ask("runtime.configure_llm", 60, params),

    async getSystemPrompt() {
      const r = await ask("runtime.get_system_prompt", 15);
      return {
        content: String(r.content || ""),
        hasOverride: Boolean(r.has_override),
        promptFamily: String(r.prompt_family || ""),
        path: String(r.path || ""),
      };
    },

    /** @param {{content?: string, clear?: boolean, prompt_family?: string}} change */
    setSystemPrompt: (change) => ask("runtime.set_system_prompt", 30, { ...change, persist: true }),

    async listAgents() {
      const r = await ask("agents.list", 15);
      return {
        agents: listOf(r.agents),
        builtInModes: listOf(r.built_in_modes),
        availableTools: listOf(r.available_tools),
      };
    },

    /** @param {Record<string, unknown>} agent all of it: the core replaces the one of that name */
    upsertAgent: (agent) => ask("agents.upsert", 30, { agent, persist: true }),

    /** @param {string} name */
    deleteAgent: (name) => ask("agents.delete", 30, { name, persist: true }),

    async listMCP() {
      return { servers: listOf((await ask("mcp.list", 30)).servers) };
    },

    /** @param {Record<string, unknown>} server @returns {Promise<{warnings: string[]}>} */
    async upsertMCP(server) {
      return { warnings: listOf((await ask("mcp.upsert", 120, { server, persist: true })).warnings) };
    },

    /** @param {string} name */
    deleteMCP: (name) => ask("mcp.delete", 60, { name, persist: true }),

    /** @param {string} name @param {boolean} disabled */
    setMCPDisabled: (name, disabled) => ask("mcp.set_disabled", 60, { name, disabled, persist: true }),

    /** @param {{name?: string, server?: Record<string, unknown>}} what a saved server by its name, or one described here */
    async testMCP(what) {
      const r = await ask("mcp.test", 60, what);
      return {
        ok: Boolean(r.ok),
        name: String(r.name || ""),
        tools: listOf(r.tools),
        error: String(r.error || ""),
        elapsed: String(r.elapsed || ""),
        missingEnv: listOf(r.missing_env),
      };
    },

    /**
     * Begins a sign-in in the browser: a page to open, or the end of it at once.
     * @param {string} name @returns {Promise<{id: string, url: string} & Partial<SignInEnd>>}
     */
    async signInMCP(name) {
      const r = await ask("mcp.sign_in", 60, { name });
      return { id: String(r.id || ""), url: String(r.url || ""), ...(r.state ? signInEnd(r) : {}) };
    },

    /** How it ended, once it has: a person can take minutes. @param {string} id @returns {Promise<SignInEnd>} */
    async waitSignInMCP(id) {
      const r = await ask("mcp.sign_in_wait", 360, { id });
      return signInEnd(r);
    },

    /** One without an id yet is known by its server. @param {string} id @param {string} name */
    cancelSignInMCP: (id, name) => ask("mcp.sign_in_cancel", 30, id ? { id } : { name }),

    /**
     * Servers of the public registry. It is sent the text and nothing else, and
     * only when a person asks: call it for nothing else.
     * @param {string} query
     */
    async searchMCP(query) {
      const r = await ask("mcp.search", 30, { query });
      return { servers: listOf(r.servers), more: Boolean(r.more), problem: String(r.problem || "") };
    },

    async listSkills() {
      return listOf((await ask("skill.list", 30)).skills).map((s) => ({
        name: String(s.name || ""),
        description: String(s.description || ""),
        origin: s.origin,
      }));
    },

    /**
     * probe asks every configured provider's server for its models, probeKey one
     * provider's; without either the catalogue is as the config has it.
     * @param {{probe?: boolean, probeKey?: string, includeSecrets?: boolean}=} options
     * @returns {Promise<{providers: ProviderEntry[], activeProvider: string, activeModel: string}>}
     */
    async listProviders(options) {
      /** @type {Record<string, unknown>} */
      const params = {};
      if (options?.probe) params.probe = true;
      if (options?.probeKey?.trim()) params.probe_key = options.probeKey.trim();
      if (options?.includeSecrets) params.include_secrets = true;
      const r = await ask("runtime.list_providers", 90, params);
      return {
        providers: listOf(r.providers),
        activeProvider: String(r.active_provider || ""),
        activeModel: String(r.active_model || ""),
      };
    },

    async getIndexStatus() {
      const r = await ask("index.status", 30);
      const { graph = {}, embed = {}, limits = {} } = r;
      return {
        projectRoot: String(r.project_root || ""),
        excludeDirs: listOf(r.exclude_dirs),
        contextLimitKB: Number(r.context_limit_kb) || 0,
        limits: {
          context_kb: Number(limits.context_kb) || undefined,
          max_files: Number(limits.max_files) || undefined,
          max_bytes_per_file: Number(limits.max_bytes_per_file) || undefined,
        },
        embed: {
          provider: String(embed.provider || ""),
          api_base: String(embed.api_base || ""),
          model: String(embed.model || ""),
          batch_size: Number(embed.batch_size) || undefined,
          timeout_s: Number(embed.timeout_s) || undefined,
          semantic_auto_explore:
            embed.semantic_auto_explore === undefined ? undefined : Boolean(embed.semantic_auto_explore),
          semantic_auto_explore_top_k: Number(embed.semantic_auto_explore_top_k) || undefined,
        },
        graph: {
          ...graphCounts(graph),
          available: Boolean(graph.available),
          db_path: String(graph.db_path || ""),
          funcs: Number(graph.funcs) || 0,
          types: Number(graph.types) || 0,
          packages: Number(graph.packages) || 0,
          tests: Number(graph.tests) || 0,
          langs: graph.langs && typeof graph.langs === "object" ? graph.langs : {},
        },
        graphUIPort: Number(r.graph_ui_port) || 6061,
      };
    },

    /** @param {Record<string, unknown>} params as index.configure takes them */
    configureIndex: (params) => ask("index.configure", 60, { ...params, persist: true }),

    async rebuildIndex() {
      return graphCounts((await ask("index.rebuild", 5 * 60)).graph);
    },

    /** @param {boolean} rebuild */
    async embedIndex(rebuild) {
      const r = await ask("index.embed", 10 * 60, rebuild ? { rebuild } : {});
      return {
        model: String(r.model || ""),
        embedded: Number(r.embedded) || 0,
        total: Number(r.total) || 0,
        remaining: Number(r.remaining) || 0,
        elapsed: String(r.elapsed || ""),
      };
    },

    /** @returns {Promise<OrchestraConfigView>} */
    async getOrchestra() {
      const r = await ask("runtime.get_orchestra", 15);
      /** @type {Record<string, OrchestraNamedProviderView>} */
      const named = {};
      for (const [key, p] of Object.entries(/** @type {Record<string, any>} */ (r.named || {}))) {
        named[key] = {
          key,
          apiBase: String(p?.api_base || ""),
          apiKeySet: Boolean(p?.api_key_set),
          model: String(p?.model || ""),
          needsKey: Boolean(p?.needs_key),
          label: String(p?.label || key),
          configured: Boolean(p?.configured),
        };
      }
      return {
        roles: listOf(r.roles).map((o) => ({
          key: String(o.key || ""),
          label: String(o.label || ""),
          tier: String(o.tier || ""),
          provider: String(o.provider || ""),
          model: String(o.model || ""),
          models: listOf(o.models).filter((m) => typeof m === "string"),
        })),
        defaultTier: String(r.default_tier || "focused"),
        tiers: listOf(r.tiers).map(String),
        maxWorkerRetries: typeof r.max_worker_retries === "number" ? r.max_worker_retries : 3,
        workerVerifyEnabled: r.worker_verify_enabled !== false,
        maxWorkerVerifyRetries: typeof r.max_worker_verify_retries === "number" ? r.max_worker_verify_retries : 1,
        workerLLMVerifyEnabled: Boolean(r.worker_llm_verify_enabled),
        mainProvider: String(r.main_provider || ""),
        mainModel: String(r.main_model || ""),
        fastProvider: String(r.fast_provider || ""),
        named,
      };
    },

    /** @param {Record<string, unknown>} params as runtime.configure_orchestra takes them */
    configureOrchestra: (params) => ask("runtime.configure_orchestra", 30, { ...params, persist: true }),
  };
}

module.exports = { contextLimitOf, coreSettings, heldSettings, sameSettings };
