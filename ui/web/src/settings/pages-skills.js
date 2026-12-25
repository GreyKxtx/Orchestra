  // Integrations › Plugins, the skills: the folders the core found. Nothing is
  // changed here.

  const skillsTab = {
    needs: ["skill.list"],
    /** @param {any} host @param {() => void} clearSearch shows what a search has hidden */
    build(host, clearSearch) {
      const sub = stEl("p", "st-why");
      sub.innerHTML = i18n("set.skills.sub");
      host.appendChild(sub);
      const card = stCard(host, "");
      card.parentNode.stOpen = clearSearch;
      const empty = stEl("p", "st-why");
      host.appendChild(empty);
      /** @param {any[]} list @param {string[]} words @param {string} query */
      return (list, words, query) => {
        stKeyed(
          card,
          list,
          (s) => s.name,
          (s) => {
            // A skill from the person's own folder or an installed pack goes
            // with every project; the tag says which.
            const own = s.origin === "user" || String(s.origin || "").startsWith("pack:");
            const row = stRow(card, { key: "skill:" + s.name, name: s.name, hint: s.description, scope: own ? "app" : "project" }).row;
            row.stOpen = clearSearch;
            return row;
          },
          (row, s) => {
            const text = [s.name, s.description].join(" ").toLowerCase();
            row.hidden = !words.every((w) => text.includes(w));
          }
        );
        const shown = Array.from(card.children).some((n) => !n.hidden);
        card.parentNode.hidden = !shown;
        empty.hidden = shown;
        empty.textContent = shown ? "" : list.length ? i18n("st.search_none", { q: query }) : i18n("set.skills.none");
      };
    },
  };
