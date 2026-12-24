  // Agent › Instructions: the project's own system prompt.

  const instructionsPage = {
    id: "instructions",
    category: "agent",
    title: "st.page.instructions",
    icon: "bookmark",
    needs: ["runtime.get_system_prompt"],
    build(host) {
      const card = stCard(host, i18n("set.agent.system_prompt"));
      const prompt = stSetting(card, {
        key: "systemPrompt",
        name: i18n("set.agent.override"),
        type: "area",
        rows: 16,
        placeholder: i18n("set.agent.override_ph"),
        read: () => (st.state && st.state.prompt && st.state.prompt.content) || "",
      });
      const actions = stActions(card);
      const clear = stButton(i18n("set.agent.clear"), () =>
        stSend({ type: "clearPrompt" }, { button: clear, status: actions.status, done: stDrafts("systemPrompt") })
      );
      clear.setAttribute("data-act", "clearPrompt");
      const save = stButton(i18n("set.agent.save_prompt"), () => {
        stSend({ type: "savePrompt", content: prompt.input.value }, { button: save, status: actions.status, done: stDrafts("systemPrompt") });
      }, "primary");
      save.setAttribute("data-act", "savePrompt");
      actions.row.append(clear, save);
    },
  };
