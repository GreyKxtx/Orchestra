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
    /** Chats another provider answers in: their model can be picked again to try its own anew. @type {Set<string>} */
    const replaced = new Set();
    /** The window the core last named in a chat, 0 for one it cannot, and the model that was set then. @type {Map<string, {window: number, of: string}>} */
    const measured = new Map(Array.isArray(host.getState()?.windows) ? host.getState().windows : []);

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
      if (change.model !== undefined) {
        replaced.delete(key);
        measured.delete(key);
      }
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

    const setNow = (projectId, sessionId) => {
      const now = of(projectId, sessionId);
      return [now?.provider, now?.model].join("\n");
    };
    /**
     * The window of what answers in a chat, which may be a fallback: the core
     * names it with every step. Undefined until it has, for the model set now.
     */
    function windowOf(projectId, sessionId) {
      const m = measured.get(chatKey(projectId, sessionId));
      return m && m.of === setNow(projectId, sessionId) ? m.window : undefined;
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
      for (const map of [held, picks, flying, replaced, measured, known, failed]) {
        for (const key of [...map.keys()]) if (sessionId ? key === gone : key.startsWith(gone)) map.delete(key);
      }
    }

    return {
      of, here, unread, pick, picked, saved, take, settle, waits, born, branch, forget, hasOwn,
      /** The core could not say what the chat has. */
      notRead(projectId, sessionId) {
        if (!known.has(chatKey(projectId, sessionId))) failed.add(chatKey(projectId, sessionId));
      },
      /** The core works with another provider than one it was told. */
      noteReplaced: (projectId, sessionId) => void replaced.add(chatKey(projectId, sessionId)),
      isReplaced: () => replaced.has(hereKey()),
      noteWindow(projectId, sessionId, window) {
        const key = chatKey(projectId, sessionId);
        const now = { window, of: setNow(projectId, sessionId) };
        const was = measured.get(key);
        if (was?.window === now.window && was.of === now.of) return;
        measured.delete(key);
        measured.set(key, now);
        // The core says it with the next step only: a page loaded again would not know.
        host.setState({ ...(host.getState() || {}), windows: [...measured].slice(-40) });
      },
      windowOf,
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
    const why = offer.trusted
      ? i18n("refuse.now_trusted")
      : offer.fallback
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

  /**
   * Trust a project, for the settings the person was shown and no others: with
   * others held back by now nothing is given, and the caller shows those. What
   * waited for the trust in any of its chats only has to be sent then.
   * @param {string} projectId @param {string[]} named the settings that were on the screen
   * @returns {Promise<{said: "" | "changed" | "unread" | "busy" | "failed", why: string, warnings: string[]}>}
   *   said: why it was not given ("refuse.trust_" + said), "" when it was; why: the core's own words
   */
  async function giveTrust(projectId, named) {
    const answer = (said, why = "", warnings = []) => ({ said, why, warnings });
    let now;
    try {
      now = await readTrust(projectId);
    } catch (err) {
      return answer("unread", reasonOf(err));
    }
    let warnings = [];
    if (!now.trusted) {
      if (!sameSettings(named, now.held)) return answer("changed");
      try {
        const r = await liveConn(projectId).send("workspace.trust", {});
        warnings = (r && r.warnings) || [];
      } catch (err) {
        const why = reasonOf(err);
        return answer(/a turn is running/.test(why) ? "busy" : "failed", why);
      }
      void refreshTrustStatus(projectId);
    }
    trustGiven(projectId, true);
    return answer("", "", warnings);
  }

  /** The person has trusted the project, or taken that back. @param {string} projectId @param {boolean} yes */
  function trustGiven(projectId, yes) {
    const st = peekProjectState(projectId);
    if (!st) return;
    if (projectId === currentProjectId) toRenderer({ type: "trusted", yes });
    if (!yes) return;
    for (const [sessionId, halt] of [...st.halts]) {
      const offer = halt.offer;
      // A busy one is the press that gave it, and goes on by itself.
      if (offer?.act === "trust" && !offer.trusted && !offer.busy) noteHalt(projectId, sessionId, { ...halt, refused: "", trustSaid: "", offer: { ...offer, trusted: true } });
    }
  }

  /** Trust the project, and go on where it was refused. @param {string[]} named what the offer said it turns on */
  async function haltTrust(named) {
    const at = haltHere();
    if (!at || at.halt.offer.busy) return;
    const { projectId, sessionId, halt } = at;
    const { offer } = halt;
    noteHalt(projectId, sessionId, { ...halt, refused: "", trustSaid: "", offer: { ...offer, busy: true } });
    const { said, why } = await giveTrust(projectId, named);
    if (!peekProjectState(projectId)?.halts.get(sessionId)?.offer?.busy) return;
    noteHalt(projectId, sessionId, { ...halt, refused: why, trustSaid: said, offer: { ...offer, trusted: !said } });
    if (said) return;
    // In another chat by now: the button there says to send it.
    if (sessionOnScreen(projectId, sessionId)) haltAgain();
  }

