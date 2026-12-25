  // The model and the effort a chat has of its own.
  //
  // The core keeps them with the chat (protocol 29) and tells them in
  // session.get. What the person picks here is sent once, with the next
  // message: a named provider also asks the core to try it anew. Until the core
  // has begun a turn with it, the pick stays and goes with the message after a
  // refused one. A chat that chose nothing follows the project's model; until the
  // core has said which of the two it is, neither is named.

  function createChatModel() {
    /** What the core holds for a chat. @type {Map<string, {provider?: string, model?: string, effort?: string}>} */
    const held = new Map();
    /** Picked, and not begun with yet. Never changed in place: `flying` compares. @type {Map<string, any>} */
    const picks = new Map();
    /** The pick a message under way carries. @type {Map<string, any>} */
    const flying = new Map();
    /** The chats whose own choice, or that they have none, is known. @type {Set<string>} */
    const known = new Set();
    /** The chats the core could not tell of when it was asked. @type {Set<string>} */
    const failed = new Set();
    /** Chats a provider was replaced in, and which: their model can be picked again to try it anew. @type {Map<string, string>} */
    const replaced = new Map();

    const hasOwn = (projectId) => (peekProjectState(projectId)?.protocol || 29) >= 29;
    const hereKey = () => chatKey(currentProjectId, peekProjectState(currentProjectId)?.sessionId || "");

    /** Why the model of a chat cannot be named, "" when nothing stands in the way. @returns {"" | "reading" | "failed"} */
    function unread(projectId, sessionId) {
      const key = chatKey(projectId, sessionId);
      if (!sessionId || !hasOwn(projectId) || known.has(key) || picks.get(key)?.model !== undefined) return "";
      return failed.has(key) ? "failed" : "reading";
    }

    /** What a chat's next turn runs on; null until that is known. */
    function of(projectId, sessionId) {
      if (unread(projectId, sessionId)) return null;
      const st = peekProjectState(projectId);
      const key = chatKey(projectId, sessionId);
      const chosen = { ...held.get(key), ...picks.get(key) };
      const own = Boolean(chosen.provider || chosen.model);
      if (!st || (!own && !st.llm)) return null;
      const provider = (own && chosen.provider) || st.llm?.provider || "";
      const model = own ? chosen.model || "" : st.llm.model;
      const row = st.models?.known.get(provider)?.models.find((m) => m.id === model);
      const same = provider === (st.llm?.provider || "") && model === st.llm?.model;
      return { provider, model, own, same, effort: chosen.effort || "", window: row?.window || 0, reasoning: row?.reasoning };
    }
    const here = () => of(currentProjectId, peekProjectState(currentProjectId)?.sessionId || "");

    /** @param {{provider?: string, model?: string, effort?: string}} change */
    function pick(change) {
      const key = hereKey();
      picks.set(key, { ...picks.get(key), ...change });
      if (change.model !== undefined) replaced.delete(key);
      postLLMInfo(currentProjectId);
      composerMenus?.redraw();
    }

    /** What the core said of a chat it was asked for. @param {any} choice session.get's model_choice */
    function saved(projectId, sessionId, choice) {
      const key = chatKey(projectId, sessionId);
      known.add(key);
      failed.delete(key);
      if (!choice) held.delete(key);
      else {
        held.set(key, { provider: String(choice.provider || ""), model: String(choice.model || ""), effort: String(choice.reasoning_effort || "") });
        // How much it holds and whether it reasons, from what is remembered.
        void absorbKeptModels(projectId).then(() => projectId === currentProjectId && postLLMInfo(projectId));
      }
      if (projectId === currentProjectId) postLLMInfo(projectId);
    }

    /** What a message about to be sent says of the model. */
    function take(projectId, sessionId) {
      const key = chatKey(projectId, sessionId);
      const p = hasOwn(projectId) ? picks.get(key) : undefined;
      if (!p) return {};
      flying.set(key, p);
      return {
        ...(p.model !== undefined ? { provider: p.provider, model: p.model } : {}),
        ...(p.effort !== undefined ? { reasoning_effort: p.effort } : {}),
      };
    }

    /** That message was answered. @param {boolean} begun whether the core began a turn with it */
    function settle(projectId, sessionId, begun) {
      const key = chatKey(projectId, sessionId);
      const p = flying.get(key);
      flying.delete(key);
      if (!p || !begun) return;
      held.set(key, { ...held.get(key), ...p });
      if (p.model !== undefined) known.add(key);
      // What was picked since goes with the next message.
      if (picks.get(key) === p) picks.delete(key);
    }

    /** Whether something was picked that the turn under way does not have. */
    function waits(projectId, sessionId) {
      const key = chatKey(projectId, sessionId);
      return hasOwn(projectId) && picks.has(key) && picks.get(key) !== flying.get(key);
    }

    /** What was picked and not begun with, to compare. */
    const picked = (projectId, sessionId) => picks.get(chatKey(projectId, sessionId));

    /**
     * Whether another model than the chat's answers in it. Nobody says which, and
     * the core goes on naming the window of the chat's: how full it is, is not known.
     */
    function answersElse(projectId, sessionId) {
      const from = replaced.get(chatKey(projectId, sessionId));
      return from !== undefined && from === (of(projectId, sessionId)?.provider || "");
    }

    /** What was picked before there was a chat is for the one made now. */
    function born(projectId, sessionId) {
      const before = chatKey(projectId, "");
      if (sessionId && picks.has(before)) picks.set(chatKey(projectId, sessionId), picks.get(before));
      picks.delete(before);
    }

    /** The core gives a branch what it holds; what is only picked goes from here. */
    function branch(projectId, from, to) {
      const p = picks.get(chatKey(projectId, from));
      if (p) picks.set(chatKey(projectId, to), p);
    }

    /** A chat is gone, or with no `sessionId` a project and all of its chats. */
    function forget(projectId, sessionId) {
      const gone = chatKey(projectId, sessionId || "");
      for (const map of [held, picks, flying, replaced, known, failed]) {
        for (const key of [...map.keys()]) if (sessionId ? key === gone : key.startsWith(gone)) map.delete(key);
      }
    }

    return {
      of, here, unread, pick, picked, saved, take, settle, waits, born, branch, forget, hasOwn,
      /** The core could not say what the chat has. */
      notRead(projectId, sessionId) {
        if (!known.has(chatKey(projectId, sessionId))) failed.add(chatKey(projectId, sessionId));
      },
      /** The core works with another provider than the chat's. */
      noteReplaced(projectId, sessionId, from) {
        const key = chatKey(projectId, sessionId);
        // A helper's provider replaced later does not bring the chat's own back.
        if (!answersElse(projectId, sessionId)) replaced.set(key, String(from || ""));
      },
      isReplaced: () => replaced.has(hereKey()),
      answersElse,
    };
  }

  const chatModel = createChatModel();

  // ---- what the core refuses because of the provider ----
  //
  // A refusal before the turn leaves nothing in the chat: the message is kept
  // with the reason (TurnHalt.offer), and goes out again or back into the
  // field, never both. After the turn has begun it is in the chat, and the turn
  // is gone on with.

  /**
   * What the person can do about a refusal, or null when it is of another kind.
   * @param {any} err
   * @returns {{act: "trust" | "model", provider: string, fallback: string, moved: boolean, unset: boolean, msg?: any, pick?: any, compact?: string, before?: any, trusted?: boolean, busy?: boolean} | null}
   */
  function offerOf(err) {
    const d = err?.rpcData?.data;
    if (!d || typeof d !== "object") return null;
    if (d.needs_trust !== true && d.reason !== "provider_unavailable" && d.reason !== "no_model") return null;
    return {
      act: d.needs_trust === true ? "trust" : "model",
      provider: String(d.provider || ""),
      fallback: String(d.fallback || ""),
      moved: d.address_changed === true,
      unset: d.reason === "no_model",
    };
  }

  /** The words over the message field for such a refusal. @param {any} offer */
  function offerWords(offer) {
    const name = offer.provider || i18n("mp.unnamed");
    const why = offer.fallback
      ? i18n("refuse.fallback", { name, spare: offer.fallback })
      : offer.act === "trust"
        ? i18n("refuse.trust", { name })
        : i18n(offer.moved ? "refuse.moved" : offer.unset ? "refuse.no_model" : "refuse.provider", { name });
    return offer.msg ? why + " " + i18n("refuse.not_sent") : why;
  }

  /** Why the chat on screen stopped, with what can be done about it. */
  function haltHere() {
    const st = projectState(currentProjectId);
    const halt = st.halts.get(st.sessionId);
    return halt?.offer ? { projectId: currentProjectId, sessionId: st.sessionId, halt } : null;
  }

  /** Whether what was refused can go again: the project is trusted by now, or another model was picked. */
  function offerReady() {
    const at = haltHere();
    if (!at) return false;
    const { offer, turnId, canResume } = at.halt;
    if (!offer.msg && offer.compact === undefined && !(turnId && canResume)) return false;
    const now = chatModel.picked(at.projectId, at.sessionId);
    return offer.trusted === true || Boolean(now && now !== offer.pick);
  }

  /** The message goes back into the field, and what stood before it stands again. */
  function haltBack() {
    const at = haltHere();
    if (!at?.halt.offer.msg) return;
    const { msg, before } = at.halt.offer;
    noteHalt(at.projectId, at.sessionId, before || null);
    toRenderer({ type: "restoreDraft", text: String(msg.text || ""), files: msg.files || [] });
    inputEl?.focus();
  }

  /** Do again what was refused, with what the chat has now. */
  function haltAgain() {
    const at = haltHere();
    if (!at) return;
    const { offer, turnId } = at.halt;
    const now = accessFlags();
    if (offer.msg) {
      const msg = { ...offer.msg, access: lowerAccess(offer.msg.access || "ask", now.access) };
      for (const flag of BROWSER_FLAGS) msg[flag] = offer.msg[flag] === true && now[flag] === true;
      // Its words are on their way again: they are not to be given back too.
      noteHalt(at.projectId, at.sessionId, offer.before || null);
      void sendTurn(msg);
    } else if (offer.compact !== undefined) {
      noteHalt(at.projectId, at.sessionId, offer.before || null);
      void compactChat(offer.compact);
    } else {
      void sendTurn({ type: "send", text: "", mode: "", profile: "", files: [], resume: turnId, ...now });
    }
  }

  /** Trust the project, and go on where it was refused. */
  async function haltTrust() {
    const at = haltHere();
    if (!at || at.halt.offer.busy) return;
    const { projectId, sessionId, halt } = at;
    const { offer } = halt;
    noteHalt(projectId, sessionId, { ...halt, refused: "", offer: { ...offer, busy: true } });
    let refused = "";
    try {
      await liveConn(projectId).send("workspace.trust", {});
    } catch (err) {
      refused = reasonOf(err);
    }
    if (!peekProjectState(projectId)?.halts.get(sessionId)?.offer?.busy) return;
    noteHalt(projectId, sessionId, { ...halt, refused, offer: { ...offer, trusted: !refused } });
    if (refused) return;
    void refreshTrustStatus(projectId);
    // In another chat by now: the button there says to send it.
    if (sessionOnScreen(projectId, sessionId)) haltAgain();
  }

