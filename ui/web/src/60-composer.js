  // ---- the composer's own messages ---------------------------------------
  //
  // Everything the chat input asks for that is not a turn: the model pill, the
  // Orchestra role breakdown, slash commands, @-file mentions, rewind, the
  // pending-diff bar. 10-adapter-session.js routes here before it gives up on
  // a message, so anything handled below stops being "not available in the
  // web UI yet".
  //
  // All of it is core RPC — runtime.list_providers, runtime.set_model,
  // runtime.get_orchestra, session.compact, session.rewind,
  // session.apply_pending, skill.invoke, tool.call — which is why the VS Code
  // host and this one can answer the same renderer with the same shapes. The
  // handful that genuinely cannot work here (opening an editor, a native diff
  // view) still fall through to the note, and say which.

  /**
   * Route one renderer message. Returning false means "not mine", and the
   * caller says so to the user.
   * @param {any} msg @returns {boolean}
   */
  function handleComposerMessage(msg) {
    switch (msg.type) {
      case "listProviderModels":
        void refreshModels(currentProjectId);
        return true;

      case "setModel":
        void applyModel(String(msg.model || ""), msg.provider);
        return true;

      case "accessChanged":
        // The queue here reads the menu as it is; the browser view is told.
        lowerTurnBrowser(msg);
        return true;

      case "listOrchestraRoles":
        void pushOrchestraRoles();
        return true;

      case "openSettings":
        showRailSettings(true, typeof msg.section === "string" ? msg.section : "general");
        return true;

      case "openOrchestraSettings":
        showRailSettings(true, "general");
        return true;

      case "slashCommand":
        void runSlashCommand(String(msg.cmd || ""), msg.arg);
        return true;

      case "mentionSearch":
        void searchMentions(String(msg.query || ""));
        return true;

      case "rewindToMessage":
        void rewindToMessage(msg.uiIndex);
        return true;

      case "forkFromMessage":
        void forkFromMessage(msg.uiIndex);
        return true;

      case "applyPending":
        void settlePending(true, msg);
        return true;

      case "discardPending":
        void settlePending(false, msg);
        return true;

      case "cancelQueuedSend":
        // A message waiting for the next turn (62-send-queue.js); one the
        // running turn already took cannot be called back.
        cancelQueuedSend(currentProjectId, String(msg.id || ""));
        return true;

      case "attach":
        void pickAttachments();
        return true;

      case "attachBytes":
        void storeAttachmentBytes(msg);
        return true;

      default:
        return false;
    }
  }

  /* ---- attachments -------------------------------------------------------- */
  //
  // The paperclip posts "attach"; dropping or pasting a file posts
  // "attachBytes" with its contents. The editor's host answers the first
  // with the editor's file dialog and the second by writing the bytes into
  // the workspace itself (ui/vscode/src/chat/panel.ts). This host has neither
  // a dialog of its own nor a filesystem: the desktop shell lends it a native
  // picker (Tauri's dialog plugin), a browser has <input type=file>, and the
  // bytes go to the core — attachments.store keeps them under
  // .orchestra/attachments, inside the workspace, where a turn can read them.

  const IMAGE_ATTACHMENT_EXTS = new Set(["png", "jpg", "jpeg", "gif", "webp", "bmp", "avif", "svg"]);
  /** An image this small travels as a data: URL so the chip can show it. */
  const ATTACHMENT_PREVIEW_MAX_BYTES = 2 * 1024 * 1024;

  /** @param {string} ext */
  function attachmentKind(ext) {
    return IMAGE_ATTACHMENT_EXTS.has(String(ext || "").toLowerCase()) ? "image" : "file";
  }

  /** The renderer's file chip for a path on disk. @param {string} p */
  function attachmentRefFromPath(p) {
    const norm = String(p || "").replace(/\\/g, "/");
    const name = norm.slice(norm.lastIndexOf("/") + 1) || norm;
    const dot = name.lastIndexOf(".");
    const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
    return { name, path: p, ext: ext || undefined, kind: attachmentKind(ext) };
  }

  /**
   * Whether p lies inside root. Paths from the desktop's picker are absolute
   * and spelled as the OS spells them; both sides are folded to forward
   * slashes and, when a drive letter says this is Windows, to one case.
   * @param {string} root @param {string} p
   */
  function pathInsideWorkspace(root, p) {
    let r = String(root || "").replace(/\\/g, "/").replace(/\/+$/, "");
    let q = String(p || "").replace(/\\/g, "/");
    if (!r || !q) {
      return false;
    }
    if (/^[a-z]:/i.test(r)) {
      r = r.toLowerCase();
      q = q.toLowerCase();
    }
    return q === r || q.startsWith(r + "/");
  }

  function workspaceRootNow() {
    return currentProjectId ? projectState(currentProjectId).workspaceRoot || "" : "";
  }

  async function pickAttachments() {
    if (!composerConn()) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    const t = window.__TAURI__;
    if (t && t.dialog && t.dialog.open) {
      let picked;
      try {
        picked = await t.dialog.open({
          multiple: true,
          directory: false,
          title: i18n("composer.attach"),
          defaultPath: workspaceRootNow() || undefined,
        });
      } catch (err) {
        toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_attach"), err) });
        return;
      }
      const paths = (Array.isArray(picked) ? picked : picked ? [picked] : [])
        .map((p) => String(p || ""))
        .filter(Boolean);
      if (!paths.length) {
        return; // cancelled
      }
      // A file inside the workspace is attached where it is — the agent then
      // reads and edits the real file, not a copy. One outside it cannot be
      // read from here: the shell grants this page a picker, not the disk.
      const root = workspaceRootNow();
      const inside = paths.filter((p) => pathInsideWorkspace(root, p));
      const outside = paths.filter((p) => !pathInsideWorkspace(root, p));
      if (inside.length) {
        toRenderer({ type: "filesPicked", files: inside.map(attachmentRefFromPath) });
      }
      if (outside.length) {
        const names = outside.map((p) => attachmentRefFromPath(p).name).join(", ");
        toRenderer({
          type: "systemNote",
          text: i18n("web.not_attached_outside", { names }),
        });
      }
      return;
    }
    // A browser: the page's own file input, made for this click and removed
    // after it. Its files come as bytes, which is the attachBytes path.
    if (!document.body || !document.body.appendChild) {
      return;
    }
    const input = document.createElement("input");
    input.type = "file";
    input.multiple = true;
    input.hidden = true;
    input.addEventListener("change", () => {
      const files = Array.from(input.files || []);
      if (input.remove) {
        input.remove();
      }
      for (const file of files) {
        void storeAttachmentFile(file);
      }
    });
    document.body.appendChild(input);
    input.click();
  }

  /** @param {File} file */
  async function storeAttachmentFile(file) {
    if (!file) {
      return;
    }
    if (file.size > 20 * 1024 * 1024) {
      toRenderer({ type: "systemNote", text: i18n("web.file_too_big", { name: file.name || "file" }) });
      return;
    }
    let dataBase64 = "";
    try {
      dataBase64 = await new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          const s = String(reader.result || "");
          resolve(s.slice(s.indexOf(",") + 1));
        };
        reader.onerror = () => reject(reader.error || new Error("read failed"));
        reader.readAsDataURL(file);
      });
    } catch (err) {
      toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_attach_named", { name: file.name || "file" }), err) });
      return;
    }
    await storeAttachmentBytes({ name: file.name || "attachment", mime: file.type || undefined, dataBase64 });
  }

  /**
   * Bytes to the core, an attachment back. The chip gets a data: preview for
   * a small image — the bytes are right here, and this host serves no files.
   * @param {{name?: string, mime?: string, dataBase64?: string}} msg
   */
  async function storeAttachmentBytes(msg) {
    const dataBase64 = String((msg && msg.dataBase64) || "");
    if (!dataBase64) {
      return;
    }
    const name = String((msg && msg.name) || "attachment");
    const mime = msg && msg.mime ? String(msg.mime) : "";
    const params = { name, data_base64: dataBase64 };
    if (mime) {
      params.mime = mime;
    }
    const r = await composerRpc("attachments.store", params, i18n("web.do_attach"));
    if (!r || !r.path) {
      return; // composerRpc has already said what went wrong
    }
    const ref = {
      name: String(r.name || name),
      path: String(r.path),
      ext: r.ext ? String(r.ext) : undefined,
      kind: r.kind === "image" ? "image" : "file",
    };
    if (ref.kind === "image" && mime.startsWith("image/") && dataBase64.length <= (ATTACHMENT_PREVIEW_MAX_BYTES * 4) / 3) {
      ref.previewUri = `data:${mime};base64,${dataBase64}`;
    }
    toRenderer({ type: "filesPicked", files: [ref] });
  }

  /** The connection for the project on screen, or null. */
  function composerConn() {
    return currentProjectId ? connFor(currentProjectId) : null;
  }

  /** "Could not {what}: {reason}". @param {string} what in the reader's language @param {any} err */
  function actionFailed(what, err) {
    return i18n("web.action_failed", { what, reason: reasonOf(err) });
  }

  /** The chat on screen now, for what is said in it later: see tell. */
  function chatNow() {
    const projectId = currentProjectId;
    const sessionId = projectId ? projectState(projectId).sessionId : "";
    return (/** @type {any} */ msg) => tell(projectId, sessionId, msg);
  }

  /**
   * Run one core method for the composer. Failures are reported in the chat
   * the click was made in.
   * @param {string} method @param {any} params
   * @param {string} what the action, as "could not …" names it
   * @param {string} [projectId] the project on screen when left out
   */
  async function composerRpc(method, params, what, projectId) {
    const say = chatNow();
    try {
      return await liveConn(projectId || currentProjectId).send(method, params || {});
    } catch (err) {
      say({ type: "systemNote", text: actionFailed(what, err) });
      return null;
    }
  }

  /* ---- the models of every provider ------------------------------------- */
  //
  // The picker (61-model-menu.js) draws what is known here and never waits. The
  // providers come first; each is then asked for its models on its own, so one
  // that does not answer holds back nobody else's. What a provider said last is
  // kept with the project's settings and shown until it answers again.

  const MODELS_KEPT = "models.known";
  /** One scope of settings holds 256 KB, the panel's own among them. */
  const MODELS_KEPT_MAX = 100 * 1024;

  /**
   * @typedef {{ id: string, owner: string, window: number, reasoning?: boolean }} ModelRow
   * @typedef {{ base: string, models: ModelRow[] }} KnownModels
   * @typedef {{ providers: any[], active: string, known: Map<string, KnownModels>,
   *   trouble: Map<string, string>, asking: Map<string, string>, reading: boolean, failed: "" | "lost" | "unread", absorbed: Promise<boolean> | null }} ModelCatalogue
   * providers: what the core lists; trouble: why a provider gave no models, as
   * troubleOf names it; asking: the address each open question went to; failed:
   * the providers were not read, because the connection was lost or the core
   * refused.
   */

  /** @param {string} projectId @returns {ModelCatalogue} */
  function modelsOf(projectId) {
    const st = projectState(projectId);
    if (!st.models) {
      st.models = {
        providers: [], active: "", known: new Map(), trouble: new Map(), asking: new Map(),
        reading: false, failed: "", absorbed: null,
      };
    }
    return st.models;
  }

  /** @param {string} projectId */
  function modelsChanged(projectId) {
    if (projectId === currentProjectId) composerMenus?.redraw();
  }

  /** An address as it may be kept: no user, password or query. @param {any} base */
  function plainAddress(base) {
    try {
      const url = new URL(String(base || ""));
      return url.origin + url.pathname.replace(/\/+$/, "");
    } catch (e) {
      return "";
    }
  }

  /**
   * Why a provider gave no models, in a word. Its own text can hold addresses,
   * response bodies and credentials, so only its kind is kept.
   * @param {any} error
   */
  function troubleOf(error) {
    const text = String(error || "");
    const http = /\bHTTP\s+([45]\d\d)\b/i.exec(text);
    if (http) return http[1];
    return /refused|connectex|dial tcp|timeout|deadline|no such host/i.test(text) ? "offline" : "refused";
  }

  /** @param {any} list @returns {ModelRow[]} */
  function modelRows(list) {
    const seen = new Set();
    /** @type {ModelRow[]} */
    const rows = [];
    for (const m of Array.isArray(list) ? list : []) {
      const id = String((m && m.id) || "");
      if (!id || seen.has(id)) continue;
      seen.add(id);
      const row = { id, owner: String(m.owned_by || ""), window: Number(m.context_tokens) || 0 };
      // Whether it takes an effort; absent where nobody has said.
      rows.push(typeof m.reasoning === "boolean" ? { ...row, reasoning: m.reasoning } : row);
    }
    return rows;
  }

  /** Whether the project uses this provider and could reach it. @param {any} p */
  const modelsAskable = (p) => Boolean(p.ready && (p.configured || p.active));

  /** What was kept from last time, under what has been answered since. @param {string} projectId */
  function absorbKeptModels(projectId) {
    const cat = modelsOf(projectId);
    if (!cat.absorbed) cat.absorbed = readKeptModels(projectId, cat);
    return cat.absorbed;
  }

  /**
   * Whether the store was read. When it was not, what this origin has of it is
   * still shown, and it is read again the next time.
   * @param {string} projectId @param {ModelCatalogue} cat @returns {Promise<boolean>}
   */
  async function readKeptModels(projectId, cat) {
    const scope = prefs.project(projectId);
    await scope.ready;
    const read = await scope.read();
    if (!read) cat.absorbed = null;
    let kept;
    try {
      kept = JSON.parse(scope.get(MODELS_KEPT, "{}"));
    } catch (e) {
      return read;
    }
    for (const [key, one] of Object.entries(kept && typeof kept === "object" ? kept : {})) {
      if (cat.known.has(key) || !one || !Array.isArray(one.models)) continue;
      const models = one.models.filter(Array.isArray).map((m) => ({ id: m[0], owned_by: m[1], context_tokens: m[2], reasoning: m[3] }));
      cat.known.set(key, { base: String(one.base || ""), models: modelRows(models) });
    }
    dropMovedModels(cat);
    modelsChanged(projectId);
    return read;
  }

  /** What a provider offered at another address says nothing about this one. @param {ModelCatalogue} cat */
  function dropMovedModels(cat) {
    for (const p of cat.providers) {
      const known = cat.known.get(p.key);
      if (known && known.base !== plainAddress(p.api_base)) cat.known.delete(p.key);
    }
  }

  /** @param {string} projectId @param {ModelCatalogue} cat */
  function keepModels(projectId, cat) {
    /** @type {Record<string, any>} */
    const kept = {};
    let room = MODELS_KEPT_MAX;
    // The short lists first: a very long one is what is left out.
    const known = [...cat.known].filter(([key]) => key).sort((a, b) => a[1].models.length - b[1].models.length);
    for (const [key, one] of known) {
      const models = one.models.map((m) => [m.id, m.owner, m.window, ...(m.reasoning === undefined ? [] : [m.reasoning])]);
      room -= JSON.stringify(models).length + one.base.length + key.length + 24;
      if (room < 0) break;
      kept[key] = { base: one.base, models };
    }
    prefs.project(projectId).set(MODELS_KEPT, JSON.stringify(kept));
  }

  /**
   * Ask one provider for its models.
   * @param {string} projectId @param {string} key
   */
  async function askModels(projectId, key) {
    const cat = modelsOf(projectId);
    const entry = cat.providers.find((p) => p.key === key);
    const conn = connFor(projectId);
    if (!entry) return;
    if (!conn || !conn.isOpen()) return modelsUnread(projectId, "lost");
    const base = String(entry.api_base || "");
    if (cat.asking.get(key) === base) return;
    cat.asking.set(key, base);
    modelsChanged(projectId);
    let found;
    let error = "";
    let lost = false;
    try {
      const r = await (key ? conn.send("runtime.list_providers", { probe_key: key }) : conn.send("runtime.list_models", {}));
      found = key ? (Array.isArray(r && r.providers) ? r.providers : []).find((p) => p.key === key) : r;
      if (!found) return;
      error = key ? String(found.models_error || "") : "";
    } catch (err) {
      error = reasonOf(err);
      lost = err.rpcCode === undefined;
    } finally {
      // The address was changed meanwhile: another question is on its way.
      if (cat.asking.get(key) === base) cat.asking.delete(key);
      modelsChanged(projectId);
    }
    const now = cat.providers.find((p) => p.key === key);
    if (!now || String(now.api_base || "") !== base) return;
    // Our own connection went: that says nothing about the provider.
    if (lost) return modelsUnread(projectId, "lost");
    if (cat.failed === "lost") cat.failed = "";
    if (error) {
      cat.trouble.set(key, troubleOf(error));
    } else {
      cat.trouble.delete(key);
      cat.known.set(key, { base: plainAddress(base), models: modelRows(found.models) });
      // The whole store is written, so what is in it is read first.
      if (key) void absorbKeptModels(projectId).then((read) => read && keepModels(projectId, cat));
    }
    modelsChanged(projectId);
  }

  /** @param {string} projectId @param {"lost" | "unread"} why */
  function modelsUnread(projectId, why) {
    modelsOf(projectId).failed = why;
    modelsChanged(projectId);
  }

  /** Read the providers again, and ask each for its models. @param {string} projectId */
  async function refreshModels(projectId) {
    if (!projectId) return;
    const conn = connFor(projectId);
    const cat = modelsOf(projectId);
    void absorbKeptModels(projectId);
    if (!conn || !conn.isOpen()) return modelsUnread(projectId, "lost");
    if (cat.reading) return;
    cat.reading = true;
    modelsChanged(projectId);
    try {
      const r = (await conn.send("runtime.list_providers", {})) || {};
      const providers = Array.isArray(r.providers) ? r.providers.filter((p) => p && p.key) : [];
      const active = providers.find((p) => p.active);
      if (!active) {
        const own = await configuredEndpoint(conn);
        if (own) providers.unshift(own);
      }
      cat.providers = providers;
      cat.active = String(r.active_provider || (active && active.key) || "");
      cat.failed = "";
      dropMovedModels(cat);
    } catch (err) {
      cat.failed = err.rpcCode === undefined ? "lost" : "unread";
    } finally {
      cat.reading = false;
      modelsChanged(projectId);
    }
    if (cat.failed) return;
    for (const p of cat.providers) if (modelsAskable(p)) void askModels(projectId, p.key);
  }

  /**
   * The endpoint the configuration on disk names, as one provider.
   *
   * A project may set llm.api_base and llm.model and leave llm.provider empty:
   * it works, but nothing in the catalogue is then active. runtime.list_models
   * asks that endpoint directly. The entry has no key, so picking a model from
   * it is a plain change of llm.model, which is what the config is.
   * @param {any} conn @returns {Promise<any|null>}
   */
  async function configuredEndpoint(conn) {
    let llm;
    try {
      llm = (await conn.send("runtime.get_llm", {})) || {};
    } catch (err) {
      return null;
    }
    const base = plainAddress(llm.api_base);
    if (!base) return null;
    return {
      key: "",
      name: i18n("web.configured_endpoint_base", { base: base.replace(/^https?:\/\//, "") }),
      api_base: llm.api_base,
      active: true,
      ready: true,
      configured: true,
    };
  }

  /* ---- recent and pinned ---- */

  /** @typedef {[string, string]} ModelRef provider, model */

  /** The same in every project: they name a provider and a model, and one this
   * project does not have is not drawn. @param {"recent" | "pinned"} which @returns {ModelRef[]} */
  function modelRefs(which) {
    try {
      const list = JSON.parse(prefs.get("models." + which, "[]"));
      return (Array.isArray(list) ? list : []).filter((r) => Array.isArray(r) && r[0] && r[1]).map((r) => [String(r[0]), String(r[1])]);
    } catch (e) {
      return [];
    }
  }

  /**
   * Put a model at the head of a list, or take it out.
   * @param {"recent" | "pinned"} which @param {ModelRef} ref @param {boolean} on
   */
  async function setModelRef(which, ref, on) {
    if (!ref[0]) return;
    // A whole list is written, so the server's has to be seen first.
    if (!(await prefs.read())) {
      if (which === "pinned") UI.toast(i18n("mp.pin_failed"));
      return;
    }
    const rest = modelRefs(which).filter((r) => r[0] !== ref[0] || r[1] !== ref[1]);
    prefs.set("models." + which, JSON.stringify((on ? [ref, ...rest] : rest).slice(0, which === "recent" ? 8 : 40)));
    composerMenus?.redraw();
  }

  /** The model of the chat on screen, from its next message on. @param {string} model @param {string} provider */
  function chooseModel(model, provider) {
    // A core before v29 has one model for the whole project.
    if (!chatModel.hasOwn(currentProjectId)) return void applyModel(model, provider);
    chatModel.pick({ provider, model });
    void setModelRef("recent", [provider, model], true);
  }

  /** The project's model, for every chat that has none of its own. @param {string} model @param {string} [provider] */
  async function applyModel(model, provider) {
    if (!model) {
      return;
    }
    // The answer belongs to the project the pick was made in.
    const projectId = currentProjectId;
    const say = chatNow();
    const params = { model, persist: true };
    if (provider) {
      params.provider = provider;
    }
    const r = await composerRpc("runtime.set_model", params, i18n("web.do_set_model"), projectId);
    if (!r) {
      return;
    }
    say({
      type: "systemNote",
      text: i18n(r.persisted ? "model.changed_saved" : "model.changed", { model: r.model || model }),
    });
    if (provider) {
      const cat = peekProjectState(projectId)?.models;
      if (cat) cat.active = provider;
      void setModelRef("recent", [provider, model], true);
    }
    // The pill reads its label off the header message and the gauge its
    // ceiling off contextInfo. Both come from the core's own answer, which
    // now names the new model and the window that goes with it — without
    // this the core had saved the change and the pill still showed the old
    // name over the old window.
    await pushLLMInfo(projectId);
  }

  /* ---- compacting ---- */

  /** The chats being compacted now. @type {Set<string>} */
  const compacting = new Set();

  /** @param {string} [query] what the summary should keep */
  async function compactChat(query) {
    const projectId = currentProjectId;
    const sessionId = projectState(projectId).sessionId;
    if (compacting.has(sessionId)) return;
    const say = chatNow();
    compacting.add(sessionId);
    composerMenus?.redraw();
    let r = null;
    try {
      r = await liveConn(projectId).send("session.compact", { session_id: sessionId, query: query || "" });
    } catch (err) {
      const offer = offerOf(err);
      const before = projectState(projectId).halts.get(sessionId);
      if (offer) {
        noteHalt(projectId, sessionId, {
          turnId: "", raw: reasonOf(err), interrupted: false, canResume: false, offer: { ...offer, pick: chatModel.picked(projectId, sessionId), compact: query || "", before: before?.offer ? null : before },
        });
        if (offer.act === "trust") void refreshTrustStatus(projectId);
      } else say({ type: "systemNote", text: actionFailed(i18n("web.do_compact"), err) });
    }
    compacting.delete(sessionId);
    if (r) {
      say({ type: "systemNote", text: i18n("web.compacted") });
      // What the gauge showed is the history before; the next step counts anew.
      if (sessionOnScreen(projectId, sessionId)) resetContextUsage();
    }
    composerMenus?.redraw();
  }

  /* ---- the Orchestra pill ------------------------------------------------ */

  async function pushOrchestraRoles() {
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "orchestraRoles", roles: [], defaultTier: "", error: i18n("web.no_workspace") });
      return;
    }
    try {
      const r = (await conn.send("runtime.get_orchestra", {})) || {};
      toRenderer({
        type: "orchestraRoles",
        roles: Array.isArray(r.roles) ? r.roles : [],
        defaultTier: String(r.default_tier || ""),
      });
    } catch (err) {
      // The pill shows the reason in place of the breakdown, so this is not a
      // chat note as well.
      toRenderer({
        type: "orchestraRoles",
        roles: [],
        defaultTier: "",
        error: String((err && err.message) || err),
      });
    }
  }

  /* ---- slash commands ---------------------------------------------------- */

  // A function, not a constant: the language can change while the page is up,
  // and /help must answer in the language the reader has chosen now.
  const slashHelp = () => i18n("web.slash_help");

  /** What "/" already means, so a workspace command of the same name is not
   * offered twice — the same rule the editor's skillSlashNames applies. */
  const BUILTIN_SLASH_NAMES = [
    "clear",
    "compact",
    "help",
    "model",
    "rewind",
    "search",
    "sessions",
    "settings",
    "trust",
    "workflow",
    "workflows",
  ];

  /**
   * This workspace's own commands — skills under .orchestra/skills and
   * ~/.orchestra/skills, plus .claude/commands — into the "/" palette. Only
   * the core can enumerate them, and without this the palette offered the
   * seven built-ins and nothing else, so a project's own command could only
   * be run by typing its whole name and hoping.
   * @param {string} projectId
   */
  async function pushSkillCommands(projectId) {
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) {
      return;
    }
    try {
      const r = (await conn.send("skill.list", {})) || {};
      if (projectId !== currentProjectId) {
        return;
      }
      const skills = (Array.isArray(r.skills) ? r.skills : [])
        .map((s) => ({
          name: String((s && s.name) || "").trim(),
          description: String((s && s.description) || ""),
        }))
        .filter((s) => s.name && BUILTIN_SLASH_NAMES.indexOf(s.name.toLowerCase()) === -1);
      toRenderer({ type: "skillsList", skills });
    } catch (err) {
      // A workspace with no commands — or a core that cannot list them —
      // simply leaves the palette with its built-ins.
    }
  }

  /** @param {string} cmd @param {string} [arg] */
  async function runSlashCommand(cmd, arg) {
    const name = cmd.trim().toLowerCase();
    switch (name) {
      case "/clear":
        await startSession(undefined);
        return;
      case "/compact":
        await compactChat(arg);
        return;
      // These two used to answer with a sentence about where the control is,
      // which reads as a command that does nothing. They open it instead.
      case "/sessions": {
        // The sidebar is where the web keeps the list; the header's button
        // for it is hidden here, so fall back to it only if there is no rail.
        if (revealSessionList()) {
          return;
        }
        const btn = document.getElementById("session-history-btn");
        if (btn && btn.click) {
          btn.click();
          return;
        }
        toRenderer({ type: "systemNote", text: i18n("web.switch_tabs") });
        return;
      }
      case "/model": {
        const pill = document.getElementById("model-pill");
        if (pill && pill.click) {
          pill.click();
          return;
        }
        toRenderer({ type: "systemNote", text: i18n("web.use_model_pill") });
        return;
      }
      case "/settings":
        showRailSettings(true, "general");
        return;
      case "/trust": {
        // The workspace's own settings take effect (or, with revoke, stop)
        // without restarting the core (docs/security.md).
        // Giving it is the offer's, which names what it turns on.
        if ((arg || "").trim().toLowerCase() !== "revoke") return void workspaceFiles.offerTrust();
        const projectId = currentProjectId;
        const r = await composerRpc("workspace.trust", { revoke: true }, i18n("web.do_trust"));
        if (r) {
          trustGiven(projectId, false);
          void refreshTrustStatus(projectId);
          const warnings = Array.isArray(r.warnings) && r.warnings.length ? " " + r.warnings.join("; ") : "";
          toRenderer({ type: "systemNote", text: i18n("web.trust_revoked") + warnings });
        }
        return;
      }
      case "/help":
        toRenderer({ type: "systemNote", text: slashHelp() });
        return;
      case "/rewind":
        toRenderer({
          type: "systemNote",
          text: i18n("web.rewind_hint"),
        });
        return;
      case "/search":
        search.open({ text: arg || "" });
        return;
      case "/workflows":
        await listWorkflows();
        return;
      case "/workflow":
        await runWorkflow(arg || "");
        return;
      default:
        await runSkillCommand(name.replace(/^\//, ""), arg || "");
    }
  }

  /**
   * A slash command that is not built in is a skill name — the same fallback
   * the VS Code panel and the TUI make.
   * @param {string} name @param {string} args
   */
  async function runSkillCommand(name, args) {
    if (!name) {
      return;
    }
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    if (runGoesOn(conn.projectId)) return;
    const say = chatNow();
    try {
      // name + arguments: what internal/core/skill.go reads, and what the
      // editor host sends. Any other spelling arrives as an empty name and
      // the command fails before it starts.
      const r = await sendRun(conn, "skill.invoke", { name, arguments: args });
      const head = i18n("web.skill_result", {
        name: r.skill || name,
        steps: r.steps || 0,
        marker: r.marker || i18n("web.no_marker"),
      });
      say({ type: "systemNote", text: `${head}\n---\n${r.output || ""}` });
    } catch (err) {
      // A name that is not a skill is a typo, not a failure worth a stack.
      say({
        type: "systemNote",
        text: /not found|unknown skill/i.test(reasonOf(err))
          ? i18n("web.unknown_command", { name })
          : actionFailed(i18n("web.do_run_skill", { name }), err),
      });
    }
  }

  /** One such run at a time: Stop is for the one that goes on. Says so when there is one. @param {string} projectId */
  function runGoesOn(projectId) {
    const run = projectState(projectId).commandRun;
    if (run) toRenderer({ type: "systemNote", text: i18n("web.run_goes_on", { name: run.name }) });
    return Boolean(run);
  }

  /**
   * A skill or a workflow run by a command. What it asks the person names no
   * chat, and goes with it.
   * @param {any} conn @param {string} method @param {any} params
   */
  async function sendRun(conn, method, params) {
    const st = projectState(conn.projectId);
    // It may do what the chat that starts it may. An older core has no word for that here.
    const access = chatAccess.take(conn.projectId, st.sessionId);
    const call = conn.sendCancellable(method, chatAccess.hasLevels(conn.projectId) ? { ...params, access } : params);
    const run = { id: call.id, name: String(params.name || ""), sessionId: st.sessionId, stopped: false, stages: [] };
    st.commandRun = run;
    // The person goes on past what stopped the last turn.
    noteHalt(conn.projectId, run.sessionId, null);
    postCommandRun(conn.projectId);
    renderProjects();
    let failed = false;
    try {
      const r = (await call.done) || {};
      failed = Boolean(r.failure_reason);
      return r;
    } catch (err) {
      failed = true;
      throw run.stopped && saysCancelled(reasonOf(err)) ? new Error(i18n("turn.stopped")) : err;
    } finally {
      if (st.commandRun === run) st.commandRun = null;
      dropTurnAsk(conn.projectId, "");
      postCommandRun(conn.projectId);
      renderProjects();
      if (!run.stopped) notices.ended(conn.projectId, run.sessionId, failed);
    }
  }

  /* ---- workflows --------------------------------------------------------- */

  /** The workspace's multi-stage workflows, which until now ran only from the CLI. */
  async function listWorkflows() {
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    let rows = [];
    try {
      const r = (await conn.send("workflow.list", {})) || {};
      rows = Array.isArray(r.workflows) ? r.workflows : [];
    } catch (err) {
      toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_list_workflows"), err) });
      return;
    }
    if (rows.length === 0) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.no_workflows"),
      });
      return;
    }
    const lines = rows.map((w) => {
      const name = String((w && w.name) || "").trim();
      const desc = String((w && w.description) || "").trim();
      const stages = Array.isArray(w && w.stages) ? w.stages.length : 0;
      return `/workflow ${name} — ${desc || i18n("web.no_description")} · ${i18n("web.stages_n", { n: stages })}`;
    });
    toRenderer({ type: "systemNote", text: [i18n("web.workflows_head"), ...lines].join("\n") });
  }

  /**
   * Runs one workflow. Everything after the name is its argument, so
   * "/workflow review the auth package" runs "review" with "the auth package".
   * @param {string} arg
   */
  async function runWorkflow(arg) {
    const raw = String(arg || "").trim();
    if (!raw) {
      await listWorkflows();
      return;
    }
    const space = raw.search(/\s/);
    const name = space === -1 ? raw : raw.slice(0, space);
    const args = space === -1 ? "" : raw.slice(space + 1).trim();
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    if (runGoesOn(conn.projectId)) return;
    const say = chatNow();
    say({ type: "systemNote", text: i18n("web.running_workflow", { name }) });
    try {
      // Workflows run stage by stage against the model, so this waits for as
      // long as the run takes; the socket call carries no deadline of its own.
      const r = await sendRun(conn, "workflow.run", { name, arguments: args });
      const stages = Array.isArray(r.stages) ? r.stages : [];
      const took = Number(r.duration_ms) || 0;
      const head = r.failure_reason
        ? i18n("web.workflow_stopped", { name: r.name || name, stage: r.final_stage || "?", reason: r.failure_reason })
        : i18n("web.workflow_done", { name: r.name || name, seconds: Math.round(took / 1000) });
      const body = stages.map((s) => {
        const attempt = s.attempt > 1 ? ` (${i18n("web.attempt_n", { n: s.attempt })})` : "";
        return `  ${s.stage_id}${attempt} → ${s.action}${s.marker ? ` · ${s.marker}` : ""}`;
      });
      say({ type: "systemNote", text: [head, ...body].join("\n") });
    } catch (err) {
      say({
        type: "systemNote",
        text: /not found|unknown workflow/i.test(reasonOf(err))
          ? i18n("web.unknown_workflow", { name })
          : actionFailed(i18n("web.do_run_workflow", { name }), err),
      });
    }
  }

  /* ---- @file mentions ---------------------------------------------------- */

  /**
   * Files for the @ palette. The VS Code panel asks the editor's own index;
   * here the core's glob tool walks the workspace, which is the same set of
   * files the agent can see — and it already honours the project's excludes.
   * @param {string} query
   */
  async function searchMentions(query) {
    const q = query.trim();
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "mentionResults", query, files: [] });
      return;
    }
    // A bare @ lists the first files it finds; a query matches anywhere in the
    // name, which is what someone typing three letters expects.
    const pattern = q ? "**/*" + q.replace(/\\/g, "/") + "*" : "**/*";
    let files = [];
    try {
      const r = (await conn.send("tool.call", {
        name: "glob",
        input: { pattern, limit: 200 },
      })) || {};
      const raw = Array.isArray(r.files) ? r.files : [];
      files = raw
        .map((f) => String((f && f.path) || ""))
        .filter(Boolean)
        .map((p) => {
          const norm = p.replace(/\\/g, "/");
          const name = norm.slice(norm.lastIndexOf("/") + 1);
          const dot = name.lastIndexOf(".");
          return { name, path: p, ext: dot > 0 ? name.slice(dot + 1).toLowerCase() : "" };
        })
        // Name matches first, then path matches, each already in glob's order.
        .sort((a, b) => {
          const an = q ? (a.name.toLowerCase().includes(q.toLowerCase()) ? 0 : 1) : 0;
          const bn = q ? (b.name.toLowerCase().includes(q.toLowerCase()) ? 0 : 1) : 0;
          return an - bn;
        })
        .slice(0, 40);
    } catch (err) {
      // An empty palette is the honest answer; the composer stays usable.
      files = [];
    }
    toRenderer({ type: "mentionResults", query, files });
  }

  /* ---- rewind and the pending bar ---------------------------------------- */

  /** @param {any} uiIndex */
  async function rewindToMessage(uiIndex) {
    if (typeof uiIndex !== "number" || uiIndex < 0) {
      return;
    }
    const projectId = currentProjectId;
    const st = projectState(projectId);
    const sessionId = st.sessionId;
    if (!sessionId) {
      return;
    }
    // ui_message_index is what internal/core reads (SessionRewindParams), and
    // what the editor host and the TUI send. Any other spelling decodes as 0,
    // which silently rewinds the whole chat to its first message.
    const r = await composerRpc(
      "session.rewind",
      { session_id: sessionId, ui_message_index: uiIndex },
      i18n("web.do_rewind")
    );
    if (!r) {
      return;
    }
    // The turns that were cut, and the edits they left for review, are gone.
    forgetTurnRecords(projectId, sessionId);
    keepPending(projectId, sessionId, null);
    if (projectId !== currentProjectId || st.sessionId !== sessionId) {
      return;
    }
    // The transcript is now a prefix of what is on screen; repaint it from the
    // core rather than trying to trim the DOM to match.
    await paintSession(projectId, { clear: true });
    void refreshTrajectory(projectId, connFor(projectId), sessionId);
  }

  /**
   * Branch a new chat from a checkpoint, leaving this one intact. The core has
   * had session.fork since protocol v14 and only the TUI ever called it, so in
   * the app the only way to revisit a decision was rewind — which throws the
   * rest of the conversation away.
   * @param {number} uiIndex
   */
  async function forkFromMessage(uiIndex) {
    // Index 0 is refused by the core: the branch is everything BEFORE the
    // point, so it would be an empty chat.
    if (typeof uiIndex !== "number" || uiIndex < 1) {
      return;
    }
    const projectId = currentProjectId;
    const st = projectState(projectId);
    const from = st.sessionId;
    if (!from) {
      return;
    }
    // ui_message_index, exclusive, pointing at a user message — the same
    // index rewind takes (SessionForkParams).
    const r = await composerRpc(
      "session.fork",
      { session_id: from, ui_message_index: uiIndex },
      i18n("web.do_branch")
    );
    const branchId = String((r && r.session_id) || "");
    if (!branchId) {
      return;
    }
    chatAccess.branch(projectId, from, branchId);
    chatModel.branch(projectId, from, branchId);
    await openSessionRow(projectId, branchId);
    toRenderer({
      type: "systemNote",
      text: i18n("web.branched"),
    });
  }

  /** Strip the spelling differences between an op path and a diff path. */
  function normPendingPath(p) {
    return String(p || "").trim().replace(/\\/g, "/").replace(/^\.\//, "");
  }

  /** What is being settled now: a second press for the same waits for the first one's answer. */
  const settling = new Set();

  /**
   * Settle edits waiting for review. The renderer sends back whose edits its
   * bar was showing: by the time the click arrives here the person can be in
   * another chat, or another project, and those edits are not this click's.
   * @param {boolean} apply true applies the staged changes, false discards.
   * @param {{sessionId?: string, projectId?: string, paths?: string[], auto?: boolean}} msg
   *   paths: settle only these files and leave the rest of the turn pending —
   *   the review list's per-file Keep / Drop. auto: an apply the renderer made
   *   itself (access Auto), with no note in the chat for it.
   */
  async function settlePending(apply, msg) {
    const projectId = String(msg.projectId || "") || currentProjectId;
    const st = peekProjectState(projectId);
    if (!st) {
      return; // the project was closed under the click
    }
    const sessionId = String(msg.sessionId || "") || st.sessionId;
    const key = projectId + "\0" + sessionId;
    const now = settles.get(key) || { waits: 0, error: "" };
    // The buttons are off while an answer is awaited; a key pressed meanwhile
    // is no answer either. What Auto accepts is not a press and is not lost.
    if (now.waits && msg.auto !== true) return;
    settles.set(key, now);
    const tellPage = () => sessionOnScreen(projectId, sessionId) && toRenderer({ type: "pendingSettling" });
    now.waits++;
    now.error = "";
    tellPage();
    try {
      now.error = (await askToSettle(apply, msg, projectId, sessionId, st)) || "";
    } finally {
      now.waits--;
      tellPage();
    }
  }

  /** Answers the core still owes, and its last refusal, by chat. @type {Map<string, {waits: number, error: string}>} */
  const settles = new Map();

  /** The same for the chat on screen: whoever offers the two answers is off while `waits`. */
  function settleNow() {
    const sessionId = peekProjectState(currentProjectId)?.sessionId;
    return settles.get(currentProjectId + "\0" + sessionId) || { waits: 0, error: "" };
  }

  /** @returns {Promise<string | void>} why the core refused, when it did */
  async function askToSettle(apply, msg, projectId, sessionId, st) {
    const quiet = msg.auto === true;
    const method = apply ? "session.apply_pending" : "session.discard_pending";
    const only = Array.isArray(msg.paths) ? msg.paths.filter((p) => String(p || "").trim()) : [];
    const say = chatNow();
    const key = JSON.stringify([projectId, sessionId, method, only]);
    if (settling.has(key)) return;
    settling.add(key);
    let r;
    try {
      // backup asks the applier for .orchestra.bak. The same call in VS Code
      // asks for one; this host wrote without it, so a user whose files are
      // not in git had no way back from an applied change.
      r = await liveConn(projectId).send(method, {
        session_id: sessionId,
        ...(apply ? { backup: true } : {}),
        ...(only.length ? { paths: only } : {}),
      });
    } catch (err) {
      const held = st.pending.get(sessionId);
      const changed = err && err.rpcData && err.rpcData.data && err.rpcData.data.paths;
      if (apply && held && Array.isArray(changed) && changed.length) {
        // The files changed on the disk under the edits. Nothing was written
        // and all of them still wait; the strip says which stand in the way.
        keepPending(projectId, sessionId, { ...held, refused: changed.map(String) });
        if (sessionOnScreen(projectId, sessionId)) postPending(projectId, sessionId, { restored: true });
        return;
      }
      const text = actionFailed(i18n(apply ? "web.do_apply" : "web.do_discard"), err);
      say({ type: "systemNote", text });
      return text;
    } finally {
      settling.delete(key);
    }
    if (!r) {
      return;
    }
    if (apply && r.applied === true) {
      const held = st.pending.get(sessionId) || { ops: [], diff: [] };
      const left = new Set((Array.isArray(r.remaining_ops) ? r.remaining_ops : []).map((op) => normPendingPath(op && op.path)));
      commits.wrote(projectId, sessionId, [...held.diff, ...held.ops].map((one) => normPendingPath(one?.path)).filter((p) => !left.has(p)));
      if (!left.size) void Promise.resolve().then(() => commits.offer(projectId, sessionId));
      // Files on the disk changed, all of the edits or some: the map reads them again.
      toRenderer({ type: "filesApplied", projectId });
    }
    const remaining = Array.isArray(r.remaining_ops) ? r.remaining_ops : [];
    const onScreen = sessionOnScreen(projectId, sessionId);
    if (remaining.length) {
      // What remains is what the core says, whatever was asked for.
      // The core answers with ops only. The diffs for the files still pending
      // are the ones this page kept, so carry them over filtered down —
      // otherwise the review list would empty out after the first per-file
      // decision and the rest of the turn would lose its diffs.
      const kept = new Set(remaining.map((op) => normPendingPath(op && op.path)));
      const held = st.pending.get(sessionId) || { ops: [], diff: [] };
      const diff = held.diff.filter((d) => kept.has(normPendingPath(d.path)));
      const [turnPaths, refused] = [held.turnPaths, held.refused].map((list) => list && list.filter((p) => kept.has(normPendingPath(p))));
      keepPending(projectId, sessionId, { ops: remaining, diff, turnPaths, refused });
      if (onScreen) {
        // restored: what is left was there before, for Auto too.
        postPending(projectId, sessionId, { restored: true });
      }
    } else {
      keepPending(projectId, sessionId, null);
      if (onScreen) {
        // pendingCleared is what the renderer listens for (07-events.js). The
        // message posted here was "pending", which that switch has no case for,
        // so the bar stayed on screen after the user had applied or discarded.
        toRenderer({ type: "pendingCleared" });
      }
    }
    // "Changes applied" when nothing was applied told the person their click
    // worked while the edits came back; and under Auto it is every edit.
    const settled = apply ? r.applied === true : r.discarded === true;
    if (quiet || !settled || !onScreen) {
      return;
    }
    toRenderer({
      type: "systemNote",
      text: only.length
        ? i18n(apply ? "web.file_applied" : "web.file_discarded", {
            path: only.length === 1 ? only[0] : i18n("web.files_n", { n: only.length }),
          })
        : i18n(apply ? "web.changes_applied" : "web.changes_discarded"),
    });
  }
