  // ---- the commit stage of the strip ----------------------------------------------
  //
  // After its edits are on the disk, a chat offers to commit them: the files this
  // chat changed and no others, under a message the person can edit. The core
  // commits only the files it is given (`only`, protocol 29); an older one would
  // take whatever else is staged, so nothing is offered there.
  //
  // The commit has gone nowhere until it is sent, and that is asked every time,
  // by name, at every level of access: the core does not ask about a call the
  // window makes itself. The branch is the one Git says the commit was made on,
  // the server the one that branch follows. A new branch follows none: it goes to
  // the only server there is, or to the one the person chooses.

  function createCommits() {
    const el = UI.el;
    const KEPT = 40;
    /** What each chat has written and nobody has committed, newest chat last. @type {Map<string, Set<string>>} */
    const written = new Map();
    /**
     * The stage of each chat.
     * step: "message", "running", "sent", "where" (to which server), "ask" (whether to push) or "pushing";
     * add: the names Git is given, both of a renamed file;
     * branch: where the commit would be made, then where it was, "" for none;
     * at: once it is made, where the repository stands, what that follows, and the servers there are;
     * to: the server the person chose for a branch that follows none.
     * @type {Map<string, {step: string, count: number, add: string[], branch: string, message: string, at?: {branch: string, remote: string, follows: string, remotes: string[]}, to?: string,
     *   why?: string, text?: string, id?: any, stopped?: boolean}>}
     */
    const stages = new Map();

    const kept = host.getState()?.chatFiles;
    if (Array.isArray(kept)) {
      for (const one of kept) if (Array.isArray(one) && Array.isArray(one[1])) written.set(String(one[0]), new Set(one[1].map(String)));
    }
    function remember() {
      const rows = [...written].filter(([, files]) => files.size).slice(-KEPT).map(([key, files]) => [key, [...files].slice(0, 500)]);
      host.setState({ ...(host.getState() || {}), chatFiles: rows });
    }

    const redraw = (projectId, sessionId) => {
      if (sessionOnScreen(projectId, sessionId)) toRenderer({ type: "commitStage" });
    };
    const call = (projectId, name, input) => liveConn(projectId).sendCancellable("tool.call", { name, input });

    /** The chat's edits have reached the disk. @param {any[]} paths */
    function wrote(projectId, sessionId, paths) {
      const key = chatKey(projectId, sessionId);
      const files = written.get(key) || new Set();
      const names = paths.map(normPendingPath).filter(Boolean);
      if (!names.length) return;
      for (const p of names) files.add(p);
      written.delete(key);
      written.set(key, files);
      remember();
      // What was put away for later is news again.
      if (["message", "later", "sent"].includes(stages.get(key)?.step || "")) {
        const message = stages.get(key)?.step === "sent" ? "" : stages.get(key)?.message;
        stages.delete(key);
        if (message) drafts.set(key, message);
      }
    }
    /** A message the person has edited, by chat, while the files under it change. @type {Map<string, string>} */
    const drafts = new Map();

    /** A file that went or was renamed is in no diff: its call says so when it worked. @param {any} ev */
    function heard(projectId, sessionId, ev) {
      if (!/^fs[._](delete|rename)$/.test(ev.tool_call_name || "")) return;
      let done;
      try {
        done = JSON.parse(String(ev.content || ""));
      } catch {
        return; // it says why it did not work
      }
      if (done?.path) wrote(projectId, sessionId, [done.path, done.new_path]);
    }

    const STATUS = { all_untracked: true };
    /** What Git says of the project's files, and the server the branch follows. @param {any} answer git.status's */
    function read(answer) {
      const said = String(answer?.output || "");
      const git = parseGitStatus(said);
      const follows = /^## (?:(?:No commits yet|Initial commit) on )?\S+?\.\.\.(\S+)/.exec(said)?.[1] || "";
      const remotes = (Array.isArray(answer?.remotes) ? answer.remotes : []).map(String);
      // The name of a server may have a slash in it, and so may a branch of this repository.
      const [remote = ""] = remotes.filter((r) => follows.startsWith(r + "/")).sort((a, b) => b.length - a.length);
      return { ...git, remote, follows, remotes };
    }
    const look = (projectId) => call(projectId, "git.status", STATUS).done.then(read, () => null);

    /** Where the branch goes: "" while the person has to choose, or there is nowhere. */
    const target = ({ at, to }) => at?.remote || (at?.remotes.length === 1 ? at.remotes[0] : at?.remotes.find((r) => r === to) || "");
    const sendable = (c) => Boolean(c.branch && c.at?.branch === c.branch && c.at.remotes.length);
    /** Where the repository stands since the commit: what can be sent depends on it. */
    function stands(c, at) {
      c.at = at || undefined;
      if (!sendable(c)) c.step = "sent";
      else if (c.step === "ask" && !target(c)) c.step = "where";
    }
    async function lookAgain(projectId, sessionId, c) {
      const at = await look(projectId);
      if (!["sent", "where", "ask"].includes(c.step)) return;
      stands(c, at);
      redraw(projectId, sessionId);
    }

    /** Offer what this chat has written and Git sees as changed; what is offered already is looked at anew. */
    async function offer(projectId, sessionId) {
      const key = chatKey(projectId, sessionId);
      const files = written.get(key);
      const st = peekProjectState(projectId);
      const before = stages.get(key);
      if (!st || (st.protocol || 0) < 29 || turnRunsIn(projectId, sessionId)) return;
      if (["sent", "where", "ask"].includes(before?.step || "")) return void lookAgain(projectId, sessionId, before);
      if (!files?.size || (before && before.step !== "message")) return;
      const git = await look(projectId);
      // No repository, or Git is not there: there is nothing to offer.
      if (!git || stages.get(key) !== before || (before && before.step !== "message") || turnRunsIn(projectId, sessionId) || written.get(key) !== files) return;
      const mine = git.rows.filter((r) => files.has(r.path) || (r.from && files.has(r.from)));
      if (!git.partial) {
        // Committed or taken back elsewhere: a later change of it is not this chat's.
        const still = new Set(mine.flatMap((r) => [r.path, r.from]));
        for (const p of [...files]) if (!still.has(p)) files.delete(p);
        remember();
      }
      if (!mine.length) {
        if (stages.delete(key)) redraw(projectId, sessionId);
        return;
      }
      const row = (sessionsByProject.get(projectId) || []).find((s) => s && s.id === sessionId);
      const now = {
        count: new Set(mine.map((r) => r.path)).size,
        add: [...new Set(mine.flatMap((r) => [r.path, r.from]).filter(Boolean))],
        branch: git.branch,
      };
      if (before) Object.assign(before, now);
      else stages.set(key, { step: "message", ...now, message: drafts.get(key) ?? String(row?.title || "").trim() });
      drafts.delete(key);
      redraw(projectId, sessionId);
    }

    const keyHere = () => chatKey(currentProjectId, peekProjectState(currentProjectId)?.sessionId || "");
    function here() {
      const c = stages.get(keyHere());
      return c && c.step !== "later" ? c : null;
    }

    /** What went wrong, in plain words where they are known, and Git's own. @param {any} err */
    function trouble(err, what) {
      const data = err?.rpcData?.data || {};
      // Git's note on line ends comes for every file, and is not why it failed.
      const plain = (t) => String(t || "").split("\n").filter((l) => !/^warning: in the working copy of .* will be replaced by /.test(l)).join("\n").trim();
      const text = [data.stderr, data.stdout].map(plain).filter(Boolean).join("\n");
      const lock = /Unable to create '([^']+\.lock)'/.exec(text);
      return { why: lock ? i18n("commit.locked", { path: lock[1] }) : i18n(what), text: text || reasonOf(err) };
    }

    /**
     * Run a call for a chat; the stage says it runs until the answer. A hook has
     * minutes, and one that leaves a program behind answers seconds late.
     * @param {any} c @param {string} step @param {string} name @param {any} input
     * @returns {Promise<any>} null when it failed, or was stopped
     */
    async function run(projectId, sessionId, c, step, name, input, back, what) {
      Object.assign(c, { step, why: "", text: "", stopped: false });
      try {
        const sent = call(projectId, name, input);
        c.id = sent.id;
        redraw(projectId, sessionId);
        return (await sent.done) || {};
      } catch (err) {
        Object.assign(c, { step: back }, c.stopped ? { why: i18n("commit.stopped") } : trouble(err, what));
        redraw(projectId, sessionId);
        return null;
      }
    }

    /**
     * What Git says it has made: "[main 1a2b3c4] …", among the words of the
     * hooks. The core's own `hash` is wrong for a first commit, so it only
     * picks between two lines that look alike.
     * @returns {{branch: string, hash: string}} the branch is "" on none, or when it is not certain
     */
    function madeIn(r) {
      const all = [...String(r.output || "").matchAll(/^\[(.+?)(?: \(root-commit\))? ([0-9a-f]{4,64})\] /gm)].map(([, branch, hash]) => ({ branch, hash }));
      const named = all.filter((m) => m.hash === r.hash);
      const [first, ...rest] = named.length ? named : all;
      if (!first) return { branch: "", hash: /^[0-9a-f]{4,64}$/.test(r.hash || "") ? r.hash : "" };
      const sure = rest.every((m) => m.branch === first.branch) && !/\s/.test(first.branch);
      return { branch: sure ? first.branch : "", hash: first.hash };
    }

    async function commit() {
      const c = here();
      const message = c?.message.trim();
      if (c?.step !== "message" || !message) return;
      const projectId = currentProjectId;
      const sessionId = projectState(projectId).sessionId;
      // What a turn writes from here on is not in this commit.
      const files = written.get(chatKey(projectId, sessionId));
      for (const p of c.add) files?.delete(p);
      const r = await run(projectId, sessionId, c, "running", "git.commit", { message, add: c.add, only: true }, "message", "commit.failed");
      if (!r) {
        for (const p of c.add) files?.add(p);
        // Committed or taken back elsewhere since it was offered.
        if (/no changes to commit/.test(c.text || "")) {
          drafts.set(chatKey(projectId, sessionId), c.message);
          leave(projectId, sessionId);
        } else void offer(projectId, sessionId); // a turn may have written more meanwhile
        return;
      }
      remember();
      const made = madeIn(r);
      Object.assign(c, { step: "sent", branch: made.branch });
      toRenderer({ type: "committed", projectId });
      tell(projectId, sessionId, { type: "systemNote", text: i18n("commit.note", { message: message.split("\n")[0] }) + (made.hash ? " · " + made.hash.slice(0, 8) : "") });
      redraw(projectId, sessionId);
      if (made.branch) await lookAgain(projectId, sessionId, c);
    }

    async function push() {
      const c = here();
      if (c?.step !== "ask") return;
      const projectId = currentProjectId;
      const sessionId = projectState(projectId).sessionId;
      const { branch } = c;
      const remote = target(c);
      // The repository may have left the branch since, in a terminal.
      const said = await run(projectId, sessionId, c, "pushing", "git.status", STATUS, "ask", "commit.push_failed");
      if (!said) return;
      c.step = "ask";
      // Its answer may have been on its way when Stop was pressed.
      if (c.stopped) {
        c.why = i18n("commit.stopped");
        return redraw(projectId, sessionId);
      }
      stands(c, read(said));
      // Another server than the one the person said yes to is asked about anew.
      if (c.step !== "ask" || target(c) !== remote) return redraw(projectId, sessionId);
      // What the branch follows is set by its first push; one here stays as it is.
      const first = c.at?.follows ? {} : { set_upstream: true };
      const r = await run(projectId, sessionId, c, "pushing", "git.push", { remote, branch, ...first }, "ask", "commit.push_failed");
      if (!r) return;
      tell(projectId, sessionId, { type: "systemNote", text: i18n("commit.pushed", { branch, remote }) });
      leave(projectId, sessionId);
    }

    function stop() {
      const c = here();
      if (!c || c.stopped) return;
      c.stopped = true;
      connFor(currentProjectId)?.notify("$/cancelRequest", { id: c.id });
      redraw(currentProjectId, projectState(currentProjectId).sessionId);
    }

    /** The stage is over; what was written since may be offered. */
    function leave(projectId, sessionId) {
      stages.delete(chatKey(projectId, sessionId));
      redraw(projectId, sessionId);
      void offer(projectId, sessionId);
    }

    function forget(projectId, sessionId) {
      const gone = chatKey(projectId, sessionId || "");
      for (const map of [written, stages, drafts]) {
        for (const key of [...map.keys()]) if (sessionId ? key === gone : key.startsWith(gone)) map.delete(key);
      }
      remember();
    }

    // ---- drawing ------------------------------------------------------------------

    function goTo(step) {
      const c = here();
      if (!c) return;
      Object.assign(c, { step, why: "", text: "" });
      redraw(currentProjectId, projectState(currentProjectId).sessionId);
    }

    /** The person wants to send it: where to is asked first when there is a choice. */
    function send() {
      const c = here();
      if (!c) return;
      c.to = "";
      goTo(target(c) ? "ask" : "where");
    }

    /** What the stage shows now: drawn anew only when this changes. */
    function key() {
      const c = here();
      return c ? [c.step, c.count, c.branch, c.at?.branch, c.at?.remotes.join(" "), c.at && target(c), c.why, c.text, c.stopped].join("|") : "";
    }

    function draw() {
      const { button, acts } = stageParts;
      const c = /** @type {any} */ (here());
      const box = document.createDocumentFragment();
      const row = (...parts) => {
        const node = el("div", "sg-row");
        node.append(...parts);
        box.append(node);
      };
      if (c.why) box.append(el("p", "sg-q", c.why));
      if (c.text) {
        const pre = el("pre", "sg-cmd");
        pre.tabIndex = 0;
        pre.setAttribute("aria-label", i18n("commit.said"));
        pre.append(el("code", "", c.text));
        box.append(pre);
      }
      if (c.step === "running" || c.step === "pushing") {
        const sign = el("span", "sg-mark");
        sign.innerHTML = mark("live");
        const halt = button("", i18n(c.stopped ? "commit.stopping" : "commit.stop"), stop);
        halt.disabled = Boolean(c.stopped);
        row(sign, el("span", "", i18n(c.step === "running" ? "commit.running" : "commit.pushing")), el("span", "sg-dim", c.step === "running" ? i18n("commit.hooks") : ""), acts(halt));
      } else if (c.step === "message") {
        const form = el("form", "cm-form");
        const field = el("input", "sg-input cm-message");
        field.type = "text";
        field.placeholder = i18n("commit.message");
        field.setAttribute("aria-label", field.placeholder);
        field.value = c.message;
        const go = button("sg-main", i18n("commit.do"), () => void commit());
        const able = () => (go.disabled = !c.message.trim());
        field.addEventListener("input", () => {
          c.message = field.value;
          able();
        });
        able();
        form.append(field);
        form.addEventListener("submit", (e) => {
          e.preventDefault();
          void commit();
        });
        box.append(form);
        const where = i18nCount("commit.files", c.count) + (c.branch ? " · " + c.branch : "");
        const about = el("span", "sg-dim", where);
        about.title = c.add.join("\n");
        row(about, acts(button("", i18n("commit.later"), () => goTo("later")), go));
      } else if (c.step === "sent") {
        const done = el("span", "cm-done");
        done.innerHTML = orchIconMarkup("check", { size: "sm" });
        done.append(el("span", "", c.branch ? i18n("commit.done_in", { branch: c.branch }) : i18n("commit.done")));
        row(
          done,
          acts(
            button("", i18n("commit.close"), () => leave(currentProjectId, projectState(currentProjectId).sessionId)),
            sendable(c) ? button("sg-main", i18n("commit.push"), send) : null
          )
        );
        if (c.branch && c.at && !sendable(c)) box.append(el("p", "sg-note", i18n(c.at.branch === c.branch ? "commit.no_server" : "commit.left", { branch: c.branch })));
      } else if (c.step === "where") {
        row(el("span", "sg-q", i18n("commit.where", { branch: c.branch })), acts(button("", i18n("commit.not_now"), () => goTo("sent"))));
        const list = el("div", "sg-options");
        for (const name of c.at.remotes) {
          list.append(
            button("sg-option", name, () => {
              c.to = name;
              goTo("ask");
            })
          );
        }
        box.append(list);
      } else {
        row(
          el("span", "sg-q", i18n("commit.push_ask", { branch: c.branch, remote: target(c) })),
          acts(button("", i18n("commit.not_now"), () => goTo("sent")), button("sg-main", i18n("commit.send"), () => void push()))
        );
      }
      return box;
    }

    /** What a screen reader is told of the step. */
    function say() {
      const c = here();
      if (!c) return "";
      if (c.why) return c.why;
      if (c.step === "where") return i18n("commit.where", { branch: c.branch });
      if (c.step === "ask") return i18n("commit.push_ask", { branch: c.branch, remote: target(c) });
      return i18n({ message: "commit.say", running: "commit.running", pushing: "commit.pushing" }[c.step] || "commit.done");
    }

    return { wrote, heard, offer, here, key, draw, say, forget };
  }

  const commits = createCommits();

