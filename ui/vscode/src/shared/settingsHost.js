// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/**
 * @typedef {ReturnType<typeof import("./coreSettings").coreSettings>} CoreSettings
 * @typedef {{type?: string, [field: string]: any}} SettingsMessage
 */

/**
 * What the settings panel's window brings: the panel is the same in the editor
 * and on the web, the window around it is not.
 *
 * post: a message to the panel. subject: whose settings are on screen; an
 * answer about another one is dropped. about: what the state says of the
 * window itself. section: the section to open, taken once. saveGeneral: the
 * General tab's own fields. modelSaved: the chat shows the model too.
 * mayRemove: asks before a server is taken out of the config.
 * @typedef {{post(msg: Record<string, unknown>): void, subject(): string,
 *   about(): Promise<{workspaceRoot: string, extension: Record<string, unknown>, mcpEntries: unknown[]}>,
 *   section(): string, saveGeneral?(msg: SettingsMessage): Promise<void>, modelSaved?(): void,
 *   mayRemove?(server: string): Promise<boolean>}} SettingsPage
 */

/** @param {unknown} v @returns {number | undefined} */
function numberIn(v) {
  const n = v === "" || v === null ? NaN : Number(v);
  return Number.isFinite(n) ? n : undefined;
}

/** @param {unknown} v @returns {number | undefined} a whole number above zero */
function countIn(v) {
  const n = numberIn(v);
  return n !== undefined && n > 0 ? Math.floor(n) : undefined;
}

/** @param {unknown} v @returns {number | undefined} zero for an empty field: none of its own */
function limitIn(v) {
  const n = v === undefined ? undefined : numberIn(v) ?? 0;
  return n !== undefined && n >= 0 ? Math.floor(n) : undefined;
}

/** @param {unknown} v @returns {boolean | undefined} */
function flagIn(v) {
  return v === undefined ? undefined : Boolean(v);
}

/** @param {unknown} v @returns {string | undefined} undefined for an empty one */
function textIn(v) {
  return String(v ?? "").trim() || undefined;
}

/** @param {unknown} v names in a list or in one string @returns {string[] | undefined} undefined for none */
function namesIn(v) {
  const names = (Array.isArray(v) ? v : String(v ?? "").split(/[,\s]+/)).map((x) => String(x ?? "").trim()).filter(Boolean);
  return names.length > 0 ? names : undefined;
}

/** @param {unknown} v a command line @returns {string[]} */
function commandIn(v) {
  if (Array.isArray(v)) return v.map(String); // words already
  return Array.from(String(v ?? "").matchAll(/"([^"]*)"|'([^']*)'|(\S+)/g), (m) => m[1] ?? m[2] ?? m[3]);
}

/** @param {unknown} v NAME=value lines @returns {Record<string, string> | undefined} */
function envIn(v) {
  // An object is the variables as they are: nothing is trimmed or split.
  if (v && typeof v === "object") {
    const entries = Object.entries(v).filter(([name]) => name.trim());
    return entries.length > 0 ? Object.fromEntries(entries.map(([name, value]) => [name, String(value)])) : undefined;
  }
  /** @type {Record<string, string>} */
  const env = {};
  for (const line of String(v ?? "").split(/\r?\n/)) {
    const eq = line.indexOf("=");
    if (eq > 0 && !line.trim().startsWith("#")) {
      env[line.slice(0, eq).trim()] = line.slice(eq + 1).trim();
    }
  }
  return Object.keys(env).length > 0 ? env : undefined;
}

/** Without the fields that have no value. @param {Record<string, unknown>} fields */
function given(fields) {
  return Object.fromEntries(Object.entries(fields).filter(([, v]) => v !== undefined));
}

/**
 * The settings panel's other end: it reads the core for it and saves what it is told to.
 */
class SettingsHost {
  /**
   * @param {() => CoreSettings} coreOf the core of the project on screen; an
   *   action asks for it once, and goes on with it if another project comes up
   * @param {SettingsPage} page
   */
  constructor(coreOf, page) {
    this.coreOf = coreOf;
    this.page = page;
    /** @private */
    this.pushes = 0;
  }

  /** The whole state, read again. */
  async push() {
    const push = ++this.pushes;
    const subject = this.page.subject();
    // The panel can be on another project, or read again, before this answers.
    const current = () => push === this.pushes && subject === this.page.subject();
    const core = this.coreOf();
    try {
      const [llm, prompt, agents, mcp, index, skills, providerCatalog, orchestra, about] = await Promise.all([
        core.getLLM(),
        core.getSystemPrompt(),
        core.listAgents(),
        core.listMCP(),
        core.getIndexStatus(),
        core.listSkills(),
        // As the config has it, answered at once; the models follow in a
        // message of their own. Asking every provider's server for them takes
        // as long as the timeouts allow when one is down, and the whole panel
        // used to wait on it.
        core.listProviders({ includeSecrets: true }),
        core.getOrchestra().catch(() => null),
        this.page.about(),
      ]);
      if (!current()) return;
      const navigateSection = this.page.section();
      this.page.post({
        type: "state",
        llm,
        prompt,
        agents,
        mcp,
        index,
        skills,
        providerCatalog,
        orchestra,
        ...(navigateSection ? { navigateSection } : {}),
        extension: about.extension,
        workspaceRoot: about.workspaceRoot,
        mcpCatalog: { version: 1, entries: about.mcpEntries, source: "local" },
      });
      void this.probeProviders(core, current);
    } catch (err) {
      if (current()) this.fail(err);
    }
  }

  /** @private @param {CoreSettings} core @param {() => boolean} current */
  async probeProviders(core, current) {
    this.page.post({ type: "modelsBusy", busy: true });
    try {
      const catalog = await core.listProviders({ probe: true, includeSecrets: true });
      if (current()) this.page.post({ type: "providerCatalog", catalog });
    } catch (err) {
      if (current()) this.note("set.note.models_failed", "error", { detail: String(/** @type {any} */ (err)?.message || err) });
    } finally {
      if (current()) this.page.post({ type: "modelsBusy", busy: false });
    }
  }

  /** A toast, in the panel's language. @param {string} key @param {"ok" | "info" | "error"=} kind @param {Record<string, unknown>=} params */
  note(key, kind, params) {
    this.page.post({ type: "toast", kind: kind || "ok", key, params });
  }

  /** @private @param {any} err */
  fail(err) {
    this.page.post({ type: "error", message: String(err?.message || err) });
  }

  /** @param {SettingsMessage} msg @param {CoreSettings} core */
  async saveRoles(msg, core) {
    await core.configureOrchestra(
      given({
        roles: msg.roles.map((/** @type {any} */ r) =>
          given({ key: r.key, label: r.label, provider: r.provider, model: r.model, models: r.models?.length ? r.models : undefined })
        ),
        default_tier: textIn(msg.defaultTier),
        max_worker_retries: countIn(msg.maxWorkerRetries),
        worker_verify_enabled: flagIn(msg.workerVerifyEnabled),
        max_worker_verify_retries: countIn(msg.maxWorkerVerifyRetries),
        worker_llm_verify_enabled: flagIn(msg.workerLLMVerifyEnabled),
      })
    );
    // A provider without its key fails every request of the role with a bare 401.
    const { roles, named } = await core.getOrchestra();
    const keyless = roles.map((r) => r.provider.trim()).filter((p) => named[p]?.needsKey && !named[p].apiKeySet);
    if (keyless.length > 0) {
      this.note("set.note.no_key", "info", { providers: [...new Set(keyless)].join(", ") });
    }
  }

  /**
   * Does what the panel asks and answers it. false: the message is not one of
   * the settings', the window has to know it. A message with a `rid` also gets
   * a "settled" one back that says whether it was done, so the panel can show it
   * where it was asked; a failure is then told there and nowhere else.
   * @param {SettingsMessage} msg @returns {Promise<boolean>}
   */
  async handle(msg) {
    const does = SETTINGS_ACTIONS[String(msg.type)];
    if (!does) return false;
    /** @param {string=} error */
    const settle = (error) => {
      if (msg.rid !== undefined) this.page.post({ type: "settled", rid: msg.rid, ok: error === undefined, error });
    };
    try {
      const note = await does(this, msg, this.coreOf());
      settle();
      if (note === false) return true;
      if (note) this.note(note);
      await this.push();
    } catch (err) {
      if (msg.rid === undefined) this.fail(err);
      else settle(String(/** @type {any} */ (err)?.message || err));
      this.page.post({ type: "indexBusy", busy: false });
      this.page.post({ type: "modelsBusy", busy: false });
    }
    return true;
  }
}

/**
 * What each message of the panel does. The state is read again after it, and
 * the note it returns is shown; false for one that changes nothing.
 * @type {Record<string, (host: SettingsHost, msg: SettingsMessage, core: CoreSettings) => Promise<string | false | void>>}
 */
const SETTINGS_ACTIONS = {
  ready: async () => {},
  reload: async () => {},

  async saveGeneral(host, msg, core) {
    await host.page.saveGeneral?.(msg);
    // The tab has the roles too: one Save covers all of it.
    if (Array.isArray(msg.roles)) await host.saveRoles(msg, core);
    return "set.note.general_saved";
  },

  async saveOrchestra(host, msg, core) {
    if (!Array.isArray(msg.roles)) throw new Error("roles required");
    await host.saveRoles(msg, core);
    return "set.note.orchestra_saved";
  },

  async saveModels(host, msg, core) {
    const model = textIn(msg.model);
    await core.configureLLM(
      given({
        persist: true,
        provider: textIn(msg.provider),
        api_base: textIn(msg.apiBase),
        api_key: textIn(msg.apiKey),
        model,
        temperature: numberIn(msg.temperature),
        max_tokens: limitIn(msg.maxTokens),
        timeout_s: countIn(msg.timeoutS),
        prompt_family: msg.promptFamily === undefined ? undefined : String(msg.promptFamily),
        multimodal: flagIn(msg.multimodal),
      })
    );
    host.page.modelSaved?.();
    return model ? "set.note.model_saved" : "set.note.provider_saved";
  },

  async refreshModels(host, msg, core) {
    const provider = textIn(msg.provider);
    const api_base = textIn(msg.apiBase);
    const api_key = textIn(msg.apiKey);
    if (provider && (api_base || api_key)) {
      // The provider is asked with what is on screen; only a key is kept.
      await core.configureLLM(given({ persist: Boolean(api_key), provider, api_base, api_key }));
    }
    host.page.post({ type: "modelsBusy", busy: true });
    const catalog = await core.listProviders(
      provider ? { probeKey: provider, includeSecrets: true } : { probe: true, includeSecrets: true }
    );
    host.page.post({ type: "providerCatalog", catalog, probeKey: provider });
    host.page.post({ type: "modelsBusy", busy: false });
    return false;
  },

  async refreshOrchModels(host, _msg, core) {
    host.page.post({ type: "modelsBusy", busy: true });
    host.page.post({ type: "providerCatalog", catalog: await core.listProviders({ probe: true, includeSecrets: true }) });
    host.page.post({ type: "modelsBusy", busy: false });
    return false;
  },

  async saveIndex(_host, msg, core) {
    const dirs = String(msg.excludeDirs || "").split(/\r?\n/);
    await core.configureIndex(
      given({
        exclude_dirs: dirs.map((d) => d.trim()).filter(Boolean),
        context_limit_kb: countIn(msg.contextLimitKB),
        limits_max_files: countIn(msg.limitsMaxFiles),
        embed_batch_size: countIn(msg.embedBatchSize),
        semantic_auto_explore: flagIn(msg.semanticAutoExplore),
      })
    );
    return "set.note.index_saved";
  },

  async rebuildGraph(host, _msg, core) {
    host.page.post({ type: "indexActionResult", action: "rebuild", graph: await core.rebuildIndex() });
  },

  async runEmbed(host, msg, core) {
    host.page.post({ type: "indexActionResult", action: "embed", result: await core.embedIndex(Boolean(msg.rebuild)) });
  },

  async savePrompt(_host, msg, core) {
    await core.setSystemPrompt(
      given({
        content: String(msg.content ?? ""),
        prompt_family: msg.promptFamily === undefined ? undefined : String(msg.promptFamily),
      })
    );
    return "set.note.prompt_saved";
  },

  async clearPrompt(_host, _msg, core) {
    await core.setSystemPrompt({ clear: true });
    return "set.note.prompt_cleared";
  },

  async upsertAgent(_host, msg, core) {
    const name = String(msg.name || "").trim();
    // The panel shows a part of an agent; its model, its base role and the rest
    // stay as they are in the config.
    const { agents } = await core.listAgents();
    const saved = agents.find((/** @type {any} */ a) => a?.name === name);
    await core.upsertAgent(
      given({ ...saved, name, system_prompt: String(msg.system_prompt || ""), tools: namesIn(msg.tools) })
    );
    return "set.note.agent_saved";
  },

  async deleteAgent(_host, msg, core) {
    await core.deleteAgent(String(msg.name || "").trim());
    return "set.note.agent_deleted";
  },

  async upsertMCP(host, msg, core) {
    const { warnings } = await core.upsertMCP(
      given({
        name: String(msg.name || "").trim(),
        command: commandIn(msg.command),
        // How a remote server is reached; left out, the core keeps what it has.
        url: textIn(msg.url),
        bearer_token_env: textIn(msg.bearer_token_env),
        oauth: typeof msg.oauth === "boolean" ? msg.oauth : undefined,
        env: envIn(msg.env),
        disabled: Boolean(msg.disabled),
        call_timeout_s: countIn(msg.call_timeout_s),
        // An empty list allows every tool, and none sent keeps the saved one.
        allowed_tools: msg.allowed_tools === undefined ? undefined : (namesIn(msg.allowed_tools) ?? []),
      })
    );
    if (warnings.length > 0) {
      host.note("set.note.mcp_warnings", "info", { detail: warnings.join("; ") });
      return "";
    }
    return "set.note.mcp_saved";
  },

  async deleteMCP(host, msg, core) {
    const name = String(msg.name || "").trim();
    if (!name || (host.page.mayRemove && !(await host.page.mayRemove(name)))) return false;
    await core.deleteMCP(name);
    return "set.note.mcp_removed";
  },

  async setMCPDisabled(_host, msg, core) {
    await core.setMCPDisabled(String(msg.name || "").trim(), Boolean(msg.disabled));
  },

  async testMCP(host, msg, core) {
    const name = String(msg.name || "").trim();
    const command = commandIn(msg.command);
    const server = given({ name: name || "test", command, env: envIn(msg.env), call_timeout_s: countIn(msg.call_timeout_s) });
    const result = await core
      .testMCP(command.length > 0 ? { server } : { name })
      .catch((/** @type {any} */ err) => ({ ok: false, error: String(err?.message || err) }));
    // The form waits for an answer about the server it has asked for.
    host.page.post({ type: "mcpTestResult", result: { ...result, name: server.name } });
    return false;
  },

  // The panel opens the page: it knows whether somebody pressed for it. How the
  // sign-in ended follows in a message of its own.
  async signInMCP(host, msg, core) {
    const name = String(msg.name || "").trim();
    const { id, url, ...ended } = await core.signInMCP(name);
    // The press is named: the panel may have cancelled it, and pressed again.
    /** @param {Record<string, unknown>} how */
    const tell = (how) => host.page.post({ type: "mcpSignIn", name, rid: msg.rid, id, ...how });
    if (ended.state) {
      tell(ended);
      return false;
    }
    tell({ state: "waiting", url });
    core
      .waitSignInMCP(id)
      .catch((/** @type {any} */ err) => ({ state: "failed", error: String(err?.message || err) }))
      .then(tell);
    return false;
  },

  async cancelSignInMCP(_host, msg, core) {
    await core.cancelSignInMCP(String(msg.id || ""), String(msg.name || "").trim());
    return false;
  },

  async searchRegistry(host, msg, core) {
    const result = await core.searchMCP(String(msg.query || "").trim());
    host.page.post({ type: "mcpSearchResult", seq: msg.seq, result });
    return false;
  },
};

module.exports = { SettingsHost };
