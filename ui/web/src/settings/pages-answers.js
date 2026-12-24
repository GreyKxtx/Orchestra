  // Models › Answers: how the active model is asked to answer. Each field is
  // saved by itself; the model and the provider stay as they are.

  const answersPage = {
    id: "answers",
    category: "models",
    title: "st.page.answers",
    icon: "sliders",
    needs: ["runtime.get_llm"],
    build(host) {
      const card = stCard(host, i18n("set.prov.adv"));
      const llm = () => (st.state && st.state.llm) || {};
      const save = (field, as) => (value) => ({ type: "saveModels", [field]: as ? as(value) : value });
      const number = (v) => (v === "" ? undefined : Number(v));
      stSetting(card, { key: "temperature", name: i18n("set.prov.temperature"), type: "number", step: 0.1, min: 0,
        read: () => (st.state ? llm().temperature ?? 0 : ""),
        save: (v) => (v === "" ? null : save("temperature", number)(v)) });
      stSetting(card, { key: "maxTokens", name: i18n("set.prov.max_tokens"), hint: i18n("set.prov.max_tokens_hint"), type: "number", min: 0,
        read: () => llm().maxTokens || "", save: save("maxTokens", (v) => Number(v) || 0) });
      stSetting(card, { key: "timeoutS", name: i18n("set.prov.timeout"), type: "number", min: 1,
        read: () => llm().timeoutS || "", save: (v) => (Number(v) > 0 ? save("timeoutS", number)(v) : null) });
      stSetting(card, { key: "promptFamily", name: i18n("set.prov.prompt_family"), type: "text", placeholder: "auto / local / gpt / anthropic",
        read: () => llm().promptFamily || (st.state && st.state.prompt && st.state.prompt.promptFamily) || "",
        save: save("promptFamily") });
      stSetting(card, { key: "multimodal", name: i18n("set.prov.multimodal"), type: "switch",
        read: () => Boolean(llm().multimodal), save: save("multimodal") });
    },
  };
