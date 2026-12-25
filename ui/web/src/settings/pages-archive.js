  // Project › Archived chats: of every project, open or not. What is done to a
  // chat is done by the menu's own calls (68-app-settings.js); a project whose
  // chats could not be read says so and is never an empty one.

  const archivePage = stAppPage({
    id: "archive",
    category: "project",
    title: "arc.title",
    icon: "archive",
    rows(host) {
      const top = stRow(stCard(host, ""), { key: "app:archive", name: i18n("arc.find"), hint: i18n("arc.hint"), scope: "app" });
      const find = stEl("input", "st-input");
      find.type = "search";
      find.setAttribute("aria-labelledby", top.name.id);
      find.setAttribute("data-archive-search", "");
      top.control.append(find);
      const none = stEl("p", "st-why");
      none.setAttribute("role", "status");
      const list = stEl("div", "");
      host.append(none, list);

      /** The chat that is leaving with the focus in it: the one after it is next. */
      let at = -1;
      const buttons = () => Array.from(list.querySelectorAll('[data-act="unarchive"]'));

      const make = (projectId) => (chat) => {
        const line = stEl("div", "st-arc");
        const send = (act, o) => stSend({ type: "app", act, project: projectId, chat: chat.id }, { quiet: true, ...o });
        const status = stEl("div", "st-status");
        status.setAttribute("role", "status");
        status.hidden = true;
        const open = stEl("button", "st-arc-open");
        open.type = "button";
        open.setAttribute("data-act", "read");
        open.append(stEl("span", "st-row-name"), stEl("span", "st-meta"));
        open.addEventListener("click", () => send("read", { status }));
        /** Said at once, and over the row once it has gone. */
        const act = (button, name, done) => {
          at = buttons().indexOf(back);
          send(name, {
            status, button,
            done: () => stSay(top.status, i18n(done, { title: line.stChat.title, project: line.stProject }), "ok"),
            failed: (why) => {
              at = -1;
              stSay(status, why, "error");
              stRefocus(button);
            },
          });
          stSay(top.status, "");
          stSay(status, i18n("arc.opening"), "busy");
        };
        const back = stButton(i18n("arc.back"), () => act(back, "unarchive", "arc.returned"));
        back.setAttribute("data-act", "unarchive");
        const drop = stConfirm(i18n("menu.delete"), () => i18n(line.stChat.working ? "arc.sure_working" : "arc.sure"), () => act(drop.button, "delete", "arc.deleted"));
        drop.button.setAttribute("data-act", "delete");
        const control = stEl("div", "st-row-control");
        control.append(back, drop.node);
        line.append(open, control, status);
        line.stDraw = (title) => {
          open.setAttribute("aria-label", i18n("arc.open", { title }));
          back.setAttribute("aria-label", i18n("arc.back_of", { title }));
          drop.button.setAttribute("aria-label", i18n("arc.delete_of", { title }));
        };
        return line;
      };

      const makeProject = (p) => {
        const sect = stEl("section", "st-sect");
        const note = stEl("div", "st-arc-note");
        const again = stButton("", () => stSend({ type: "app", act: "relist", project: p.id }, { button: again, quiet: true }));
        again.setAttribute("data-act", "relist");
        note.append(stEl("span", ""), again);
        sect.append(stEl("h2", "st-sect-title"), note, stEl("div", "st-card"));
        return sect;
      };

      const draw = () => {
        const q = find.value.trim().toLowerCase();
        const all = st.app.archive;
        const shown = all
          .map((p) => ({ ...p, hits: p.chats.filter((c) => (c.title + " " + p.name).toLowerCase().includes(q)) }))
          .filter((p) => p.hits.length || p.error || p.partial);
        stKeyed(list, shown, (p) => p.id, makeProject, (sect, p) => {
          const [title, note, card] = sect.children;
          title.textContent = p.name;
          note.hidden = !p.error && !p.partial;
          note.children[0].textContent = p.error ? i18n("arc.failed", { reason: p.error }) : i18n("arc.partial");
          note.children[1].textContent = i18n(p.error ? "arc.retry" : "arc.rest");
          card.hidden = !p.hits.length;
          stKeyed(card, p.hits, (c) => c.id, make(p.id), (line, c) => {
            line.stChat = c;
            line.stProject = p.name;
            const [name, when] = line.children[0].children;
            name.textContent = c.title;
            when.textContent = c.when;
            line.stDraw(c.title);
          });
        });
        const busy = all.some((p) => p.busy);
        const any = all.some((p) => p.chats.length);
        // Empty only when every list has been read to its end.
        const words = busy ? i18n("arc.reading") : any && q && !shown.some((p) => p.hits.length) ? i18n("st.search_none", { q: find.value.trim() }) : !any && !shown.length ? i18n("arc.none") : "";
        if (none.textContent !== words) none.textContent = words;
        none.hidden = !words;
        find.disabled = !any;
        const focus = document.activeElement;
        if (at >= 0 && (!focus || focus === document.body || !focus.isConnected)) {
          const next = buttons()[Math.min(at, buttons().length - 1)];
          if (next && !next.disabled) next.focus();
          at = -1;
        }
      };
      find.addEventListener("input", draw);
      return draw;
    },
  });
