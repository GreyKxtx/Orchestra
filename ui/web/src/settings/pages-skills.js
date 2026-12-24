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
            const r = stRow(card, { key: "skill:" + s.name, name: s.name, hint: s.description });
            r.row.appendChild(r.control);
            return r.row;
          },
          (row, s) => (row.querySelector(".st-row-control").textContent = s.origin || i18n("set.skills.badge"))
        );
      };
    },
  };
