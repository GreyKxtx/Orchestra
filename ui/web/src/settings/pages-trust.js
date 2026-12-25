  // Project › Trust: whether this folder's own machine-level settings (servers
  // it starts, hooks, consent, an endpoint that gets the key) are in effect.
  // The core decides and keeps that. The trust goes out with the settings that
  // stand here: with others held back by now the page shows those and asks again.

  const trustPage = {
    id: "trust",
    category: "project",
    title: "st.page.trust",
    icon: "shield",
    needs: ["workspace.trust_status"],
    build(host) {
      const card = stCard(host, "");
      const row = stRow(card, { key: "trust", name: i18n("st.trust.name"), hint: i18n("st.trust.hint") });
      const pip = stEl("span", "st-pip");
      row.control.appendChild(pip);
      const list = stEl("ul", "st-ignored st-mono");
      const actions = stActions(card);
      card.insertBefore(list, actions.row);
      /** @type {string[]} */
      let named = [];
      const grant = stButton(i18n("st.trust.grant"), () =>
        stSend({ type: "trust", named }, { button: grant, status: actions.status }), "primary");
      grant.setAttribute("data-act", "trust");
      const revoke = stConfirm(i18n("st.trust.revoke"), i18n("st.trust.revoke_sure"), () =>
        stSend({ type: "trust", revoke: true }, { status: actions.status })
      );
      revoke.button.setAttribute("data-act", "revokeTrust");
      actions.row.append(revoke.node, grant);
      return () => {
        const t = st.host.trust;
        const trusted = Boolean(t && t.trusted);
        if (!t) stPip(pip, i18n("st.unchecked"), "");
        else if (!t.enforced) stPip(pip, i18n("st.trust.not_enforced"), "");
        else stPip(pip, i18n(trusted ? "st.trust.yes" : "st.trust.no"), trusted ? "ok" : "warn");
        const ignored = (t && !trusted && t.ignored) || [];
        named = ignored;
        list.hidden = !ignored.length;
        list.textContent = "";
        for (const key of ignored) list.appendChild(stEl("li", "", key));
        grant.hidden = !t || trusted || !t.enforced;
        revoke.node.hidden = !trusted;
      };
    },
  };
