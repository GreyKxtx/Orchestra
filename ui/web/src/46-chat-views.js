  // The log of the work and the agents, beside the chat.
  //
  // In the VS Code panel each takes the place of the messages and data-view on
  // #app says which is up. This page has a panel for them, so the chat stays:
  // what the shared code asks to be shown (setView, 05f-trajectory.js) comes
  // here through `viewHost`, and the same nodes stand in the panel's tabs.
  const NOT_CHAT = "#side-panel, #project-rail, [popover], " + PASSING_OPEN + ", " + UI.MODAL;

  function bindChatViews() {
    if (!panel.drawn) return;
    /** @type {Record<string, string>} the shared name of a view, and its tab */
    const tabs = { trajectory: "log", subagents: "agents" };
    let count = 0;
    let running = false;

    for (const [view, id, icon] of [["trajectory", "trajectory", "trajectory"], ["subagents", "subagents-bar", "task"]]) {
      const node = document.getElementById(id);
      panel.register({
        id: tabs[view],
        icon,
        titleKey: "panel." + tabs[view],
        mount(host) {
          // The tab names it now; the button it was named by is hidden.
          for (const a of ["role", "aria-labelledby"]) node.removeAttribute(a);
          host.append(node);
        },
        // Drawn from its size and by a clock that stops while it is hidden.
        onShow() {
          if (view === "subagents") renderSubagents();
        },
        holdsEscape: () => view === "subagents" && Boolean(saView.selected),
        badge: () =>
          view === "subagents" && count
            ? { text: String(count), label: subagentsSummary(), live: running }
            : null,
      });
    }

    viewHost = {
      show(view) {
        if (tabs[view]) panel.open(tabs[view]);
        else panel.showChat();
      },
      shown: (view) => (tabs[view] ? panel.current() === tabs[view] : true),
      // Beside the chat and over it stands what has keys of its own, and what
      // nobody sees takes none.
      chatKey: (target) => !panel.covers() && !document.querySelector(UI.MODAL) && !target?.closest?.(NOT_CHAT),
      agents(n, busy) {
        count = n;
        running = busy;
        if (n) panel.offer("agents");
        else panel.withdraw("agents");
      },
    };
  }
  bindChatViews();
