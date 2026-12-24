  // Integrations › Skills: the folders the core found. Nothing is changed here.

  const skillsPage = {
    id: "skills",
    category: "integrations",
    title: "set.skills.title",
    icon: "skill",
    needs: ["skill.list"],
    build(host) {
      const sub = stEl("p", "st-why");
      sub.innerHTML = i18n("set.skills.sub");
      host.appendChild(sub);
      const card = stCard(host, "");
      const empty = stEl("p", "st-why", i18n("set.skills.none"));
      host.appendChild(empty);
      return () => {
        const list = (st.state && st.state.skills) || [];
        empty.hidden = list.length > 0;
        card.parentNode.hidden = !list.length;
        stKeyed(
          card,
          list,
          (s) => s.name,
          (s) => {
            // A skill from the person's own folder or an installed pack goes
            // with every project; the tag says which.
            const own = s.origin === "user" || String(s.origin || "").startsWith("pack:");
            return stRow(card, { key: "skill:" + s.name, name: s.name, hint: s.description, scope: own ? "app" : "project" }).row;
          }
        );
      };
    },
  };
