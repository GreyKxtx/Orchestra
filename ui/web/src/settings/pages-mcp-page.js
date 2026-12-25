  // Integrations › Plugins: the page that holds the project's servers, the list
  // to add from and, on a tab of its own, the skills.

  const pluginsPage = {
    id: "plugins",
    category: "integrations",
    title: "st.page.plugins",
    icon: "mcp",
    needs: ["mcp.list"],
    on: {
      mcpTestResult: (msg) => {
        const r = msg.result || {};
        stCheckAnswered(r);
        for (const item of Array.from(pluginsPage.installed.children)) item.stAnswer(r);
        if (pluginsPage.own) pluginsPage.own.answer(r);
      },
      mcpSignIn: (msg) => stSignInTold(msg),
      mcpSearchResult: (msg) => stFoundInRegistry(msg),
    },
    /** What the head speaks for: the tab that is open. */
    part: () => pluginsPage.panels[stPlug.tab],
    /** @param {string} name the page's name or an older one: each had its tab */
    goTab: (name) => pluginsPage.show && pluginsPage.show(name === "skills" ? "skills" : "plugins"),
    build(host) {
      if (stPlug.path !== st.workspace.path) {
        stPlug.path = st.workspace.path;
        stPlug.whole.clear();
        stPlug.checking.clear();
        stPlug.answers.clear();
        stPlug.signIns.clear();
        Object.assign(stReg, { seq: stReg.seq + 1, query: "", busy: false, result: null, error: "" });
      }
      pluginsPage.own = null;

      // ---- the head ----
      const find = stEl("span", "st-search-box");
      const lens = stEl("span", "st-ico");
      lens.innerHTML = orchIconMarkup("search", { size: "sm" });
      const search = stEl("input", "st-input");
      search.type = "search";
      search.id = "st-mcp-search";
      search.autocomplete = "off";
      find.append(lens, search);
      const addButton = stButton(i18n("st.plug.add"), undefined, "primary");
      addButton.setAttribute("data-act", "addMenu");
      addButton.classList.add("st-btn-menu");
      addButton.insertAdjacentHTML("beforeend", orchIconMarkup("chevron-down", { size: "sm" }));
      const add = stMenu(addButton, () => [
        ["fromList", i18n("st.plug.from_list"), () => {
          show("plugins");
          search.focus();
        }],
        ["fromRegistry", i18n("st.plug.reg.title"), () => {
          show("plugins");
          registry.focus();
        }],
        ["ownServer", i18n("st.plug.own"), () => {
          show("plugins");
          openOwn();
        }],
      ]);
      pluginsPage.head.classList.add("st-plug-head");
      pluginsPage.head.append(find, add);
      pluginsPage.tools.push(search, addButton);

      // ---- the tabs ----
      const tabs = stEl("div", "st-tabs");
      tabs.setAttribute("role", "tablist");
      tabs.setAttribute("aria-label", i18n("st.page.plugins"));
      host.appendChild(tabs);
      const panels = {};
      const buttons = {};
      for (const [id, label] of [["plugins", "st.page.plugins"], ["skills", "set.skills.title"]]) {
        const b = stEl("button", "st-tab", i18n(label));
        b.type = "button";
        b.id = "st-tab-" + id;
        b.setAttribute("role", "tab");
        b.setAttribute("data-tab", id);
        b.setAttribute("aria-controls", "st-panel-" + id);
        b.addEventListener("click", () => show(id));
        tabs.appendChild(b);
        const panel = stEl("div", "st-panel");
        panel.id = "st-panel-" + id;
        panel.setAttribute("role", "tabpanel");
        panel.setAttribute("aria-labelledby", b.id);
        panel.stOpen = () => show(id);
        host.appendChild(panel);
        panels[id] = panel;
        buttons[id] = b;
      }
      pluginsPage.panels = panels;
      tabs.addEventListener("keydown", (ev) => {
        if (ev.key !== "ArrowLeft" && ev.key !== "ArrowRight") return;
        const other = stPlug.tab === "plugins" ? "skills" : "plugins";
        if (buttons[other].hidden) return;
        ev.preventDefault();
        show(other);
        buttons[other].focus();
      });

      // ---- the plugins ----
      const trust = stEl("div", "st-plug-trust");
      trust.setAttribute("role", "note");
      const goTrust = stButton(i18n("st.plug.go_trust"), () => stNavigate("trust"));
      goTrust.setAttribute("data-act", "goTrust");
      trust.append(stEl("span", "", i18n("st.plug.untrusted")), goTrust);
      const list = stEl("div", "st-plug-list");
      const view = stEl("div", "st-plug-page");
      view.hidden = true;
      view.setAttribute("data-plugin-view", "");
      panels.plugins.append(trust, list, view);
      const installed = stCard(list, i18n("set.mcp.tab_installed"));
      pluginsPage.installed = installed;
      const clear = () => {
        search.value = "";
        stPlug.update();
      };
      installed.parentNode.stOpen = clear;
      const groups = stPluginGroups(list, openEntry, clear);
      const nothing = stEl("p", "st-why");
      list.appendChild(nothing);
      const registry = stRegistryPart(list, openEntry);
      const skills = skillsTab.build(panels.skills, clear);

      // ---- one entry, or a server of one's own, in the place of the list ----
      let opened = null;
      let closeView = () => {};
      list.stOpen = () => closeView();
      function openView(made, from) {
        closeView();
        const scroll = pluginsPage.scroll;
        const at = scroll ? scroll.scrollTop : 0;
        const back = stButton("", () => closeView(true), "quiet");
        back.classList.add("st-back");
        back.innerHTML = orchIconMarkup("arrow-left", { size: "sm" });
        back.appendChild(stEl("span", "", i18n("st.plug.back")));
        back.setAttribute("data-act", "pluginBack");
        view.append(back, made.node);
        view.hidden = false;
        list.hidden = true;
        opened = made;
        const release = stCloser(() => closeView(true), view);
        closeView = (focus) => {
          release();
          closeView = () => {};
          opened = null;
          if (made.gone) made.gone();
          view.textContent = "";
          view.hidden = true;
          list.hidden = false;
          stSections();
          if (scroll) scroll.scrollTop = at;
          if (focus && from) from.focus();
        };
        if (scroll) scroll.scrollTop = 0;
        stSections();
        made.focus();
      }
      function openEntry(entry, from) {
        openView(stEntryView(entry), from);
      }
      function openOwn() {
        const node = stEl("div", "st-plug-view");
        node.setAttribute("data-row", "server:+new");
        const title = stEl("h2", "st-row-name", i18n("st.plug.own"));
        node.append(title, stEl("p", "st-row-hint", i18n("st.plug.own_hint")));
        const card = stEl("div", "st-card st-own");
        node.appendChild(card);
        const form = stServerForm(card, "", () => closeView(true));
        pluginsPage.own = form;
        openView(
          {
            node,
            update: form.show,
            focus: () => st.fields.get("mcpName:+new").control.focus(),
            gone: () => {
              pluginsPage.own = null;
              for (const k of ST_SERVER_FIELDS) st.fields.delete(k + "+new");
            },
          },
          addButton
        );
        form.show();
      }

      function show(id) {
        closeView();
        stPlug.tab = id;
        stPlug.update();
      }
      pluginsPage.show = show;
      /** The form of a server, wherever the page is. */
      pluginsPage.goServer = (name) => {
        const item = Array.from(installed.children).find((n) => n.getAttribute("data-key") === "server:" + name);
        if (item) stGoTo("plugins", item);
      };
      search.addEventListener("input", () => {
        closeView();
        stPlug.update();
      });

      stPlug.update = () => {
        // The page is built before the project is named.
        stPlug.path = stPlug.path || st.workspace.path;
        const hasSkills = stShown(skillsTab);
        if (!hasSkills && st.state) stPlug.tab = "plugins";
        tabs.hidden = !hasSkills;
        buttons.skills.hidden = !hasSkills;
        for (const id of Object.keys(panels)) {
          const on = id === stPlug.tab;
          panels[id].hidden = !on;
          buttons[id].setAttribute("aria-selected", on ? "true" : "false");
          buttons[id].setAttribute("tabindex", on ? "0" : "-1");
        }
        const asks = i18n(stPlug.tab === "skills" ? "st.plug.search_skills" : "st.plug.search");
        search.placeholder = asks;
        search.setAttribute("aria-label", asks);
        const query = search.value.trim();
        const words = query.toLowerCase().split(/\s+/).filter(Boolean);

        const t = st.host.trust;
        trust.hidden = !t || stTrusted();
        const servers = stServers();
        stKeyed(installed, servers.map((s) => s.name), (n) => "server:" + n, stServerItem, (node, name) => {
          node.stRefresh();
          const e = stEntryOf(stServer(name));
          const text = [name, node.textContent, e ? stEntryWords(e) : ""].join(" ").toLowerCase();
          node.hidden = !words.every((w) => text.includes(w));
        });
        const found = Array.from(installed.children).filter((n) => !n.hidden).length;
        installed.parentNode.hidden = !found;
        const shown = found + groups.update(words);
        registry.update(query);
        nothing.hidden = shown > 0;
        nothing.textContent = shown ? "" : words.length ? i18n("st.search_none", { q: query }) : i18n("st.plug.no_list");
        skills(hasSkills ? (st.state && st.state.skills) || [] : [], words, query);
        if (opened) opened.update();
        stScopeOf(pluginsPage);
        stSections();
      };
      return () => stPlug.update();
    },
  };

  /** @param {string} name */
  const stGoServer = (name) => name && pluginsPage.goServer(name);
