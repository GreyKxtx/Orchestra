// The extension host's half of the UI language.
//
// The webviews have their own catalogue (media/i18n.js, shared by the chat
// bundle and the settings bundle) because they run in another context with no
// access to this module; the two share a key space on purpose, so a string
// moved between host and webview keeps its key.
// This file holds only the keys the host itself produces — the notices it
// posts into the transcript and the messages it puts in dialogs.
//
// Adding a language is one more entry in CATALOGUE plus one more value in the
// `orchestra.language` setting's enum. English is the fallback: a key missing
// from another language renders in English rather than as the key itself.

export type UiLang = "en" | "ru";

export const UI_LANGUAGES: UiLang[] = ["en", "ru"];

const FALLBACK: UiLang = "en";

const CATALOGUE: Record<UiLang, Record<string, string>> = {
  en: {
    "trust.ignored":
      "Orchestra: this workspace is not trusted, so its settings that act on this machine are not in effect — {ignored}. Trust it if the project is yours.",
    "trust.turns_on": "The trust turns on these settings of the project: {names}",
    "trust.action": "Trust workspace",
    "trust.granted": "Orchestra: workspace trusted — its settings are in effect.",
    "trust.revoked": "Orchestra: trust revoked — the workspace's machine-level settings are no longer in effect.",
    "notice.turn_interrupted":
      "The previous turn was interrupted (the process died). History is kept up to the last completed step.",
    "notice.background_turn_done": "A background turn finished — history has been refreshed.",
    "notice.background_turn_running":
      "A previous turn of this session is still finishing in a background process. History will refresh when it does.",
    "notice.bad_stream":
      "The model returned a malformed stream instead of calling edit/write. Try again, make the request more specific, or switch model in the composer.",
    "notice.session_busy":
      "session is busy: the previous turn is still running. Press Stop to interrupt it.",
    "notice.turn_stopped": "Turn stopped.",
    "notice.core_keeps_no_answers":
      "Orchestra: the core on this machine is older than the extension (protocol {version}) and does not save answers in chats. Update it.",
    "notice.chat_asks": "Orchestra: the chat “{title}” is waiting for your answer.",
    "notice.open_chat": "Open chat",
    "settings.mcp_remove": "Remove MCP server “{name}” from .orchestra.yml?",
    "settings.mcp_remove_yes": "Remove",
    "slash.sessions": "Open the session menu (↑ title bar) to switch chats.",
    "slash.model": "Use the model pill in the composer to change model.",
    "slash.rewind": "Hover one of your messages and click ↩ Rewind to take the chat back to it.",
    "slash.unknown": "Unknown command: {name}. Try /help",
    "slash.skill_result": "/{name} · {steps} step(s) · {marker}",
    "slash.no_marker": "no marker",
    "slash.skill_failed": "Could not run /{name}: {reason}",
    "slash.help": [
      "Slash commands:",
      "/clear — new chat",
      "/compact [hint] — compress LLM context",
      "/sessions — switch session (title menu)",
      "/model — change model (composer pill)",
      "/settings — Orchestra settings",
      "/trust [revoke] — trust this workspace's settings (MCP servers, hooks, consent)",
      "/<skill-name> args — run a loaded skill",
      "Rewind: hover a user message → ↩ Rewind",
      "@file — mention files in composer",
    ].join("\n"),
    "permission.taint":
      "This turn has read text that someone else wrote (a web page, an issue, a tool's answer), and the action could come from that text. Allow it only if it is what you want done.",
    "notice.waits_for_other_chat":
      "Another chat of this project is working. This message waits here and goes out when that turn ends.",
    "notice.memory_written": "Memory: note written to agent.md ({source})",
    "notice.memory_failed": "Memory: could not write — {detail}",
    "memory.source.model": "the model's own summary",
    "memory.source.digest": "the turn digest",
    "refuse.trust":
      "Only the files of this project say where {name} is, and the project is not trusted yet.",
    "refuse.fallback":
      "{name} does not answer. The spare provider, {spare}, is named only by this project, and the project is not trusted yet.",
    "refuse.trust_and_send":
      "Trust the project and send",
    "refuse.trust_and_continue":
      "Trust the project and continue",
    "refuse.back": "Put the message back",
    "refuse.not_now": "Not now",
    "refuse.trust_busy": "The project is not trusted yet: a turn is running. Try again when it ends.",
    "refuse.trust_changed": "The project's settings have changed, and it is not trusted yet. Look at what the trust turns on now.",
    "refuse.trust_unread": "The project is not trusted yet: what it would turn on could not be read. Try again.",
    "trust.ask": "Trust this project? Do it if the project is yours.",
    "trust.turns_on_all": "The trust turns on the project's own settings: programs it starts, addresses, keys.",
    "refuse.trust_failed": "The core did not take the trust. Its reason is in the Orchestra output channel.",
    "notice.chat_deleted": "The chat was deleted, so the message was not sent. Its words are in the field.",
    "refuse.moved":
      "This project has changed the address of {name}. If you trust the new address, choose the model again and send a message.",
    "refuse.no_model":
      "No model is chosen for {name}.",
    "refuse.provider":
      "{name} cannot be used now. The core's reason is in the Orchestra output channel.",
    "model.set": "Orchestra model: {model}",
    "model.set_saved": "Orchestra model: {model} (saved to .orchestra.yml)",
  },
  ru: {
    "trust.ignored":
      "Orchestra: рабочая область не доверена, её настройки, влияющие на машину, не применяются — {ignored}. Доверьте её, если проект ваш.",
    "trust.turns_on": "С доверием заработают эти настройки проекта: {names}",
    "trust.action": "Доверить рабочей области",
    "trust.granted": "Orchestra: рабочая область доверена — её настройки применены.",
    "trust.revoked": "Orchestra: доверие снято — настройки рабочей области, влияющие на машину, больше не применяются.",
    "notice.turn_interrupted":
      "Предыдущий ход был прерван (процесс завершился аварийно). История сохранена до последнего выполненного шага.",
    "notice.background_turn_done": "Фоновый ход завершён — история обновлена.",
    "notice.background_turn_running":
      "Предыдущий ход этой сессии ещё завершается в фоновом процессе. История обновится автоматически, когда он закончит.",
    "notice.bad_stream":
      "Модель вернула некорректный поток вместо вызова edit/write. Попробуйте ещё раз, уточните запрос или смените модель в composer.",
    "notice.session_busy":
      "session is busy: предыдущий ход ещё выполняется. Нажмите Stop, чтобы прервать его.",
    "notice.turn_stopped": "Ход остановлен.",
    "notice.core_keeps_no_answers":
      "Orchestra: core на этой машине старше расширения (протокол {version}) и не сохраняет ответы в чатах. Обновите его.",
    "notice.chat_asks": "Orchestra: чат «{title}» ждёт вашего ответа.",
    "notice.open_chat": "Открыть чат",
    "settings.mcp_remove": "Удалить MCP-сервер «{name}» из .orchestra.yml?",
    "settings.mcp_remove_yes": "Удалить",
    "slash.sessions": "Чаты переключаются в меню в заголовке (↑).",
    "slash.model": "Модель меняется кнопкой модели под полем ввода.",
    "slash.rewind": "Наведите курсор на своё сообщение и нажмите ↩ Откат, чтобы вернуть чат к нему.",
    "slash.unknown": "Неизвестная команда: {name}. Список команд — /help",
    "slash.skill_result": "/{name} · шагов: {steps} · {marker}",
    "slash.no_marker": "без отметки",
    "slash.skill_failed": "Не удалось выполнить /{name}: {reason}",
    "slash.help": [
      "Команды со слешем:",
      "/clear — новый чат",
      "/compact [подсказка] — сжать контекст модели",
      "/sessions — переключить чат (меню в заголовке)",
      "/model — сменить модель (кнопка под полем ввода)",
      "/settings — настройки Orchestra",
      "/trust [revoke] — доверять настройкам рабочей области (MCP-серверы, хуки, разрешения)",
      "/<имя-навыка> аргументы — выполнить навык",
      "Откат: наведите курсор на своё сообщение → ↩ Откат",
      "@файл — упомянуть файл",
    ].join("\n"),
    "permission.taint":
      "В этом ходе прочитан чужой текст (веб-страница, issue, ответ инструмента), и действие могло прийти из него. Разрешайте, только если вам самим это нужно.",
    "notice.waits_for_other_chat":
      "Сейчас работает другой чат этого проекта. Сообщение ждёт здесь и уйдёт, когда тот ход закончится.",
    "notice.memory_written": "Память: заметка записана в agent.md ({source})",
    "notice.memory_failed": "Память: запись не удалась — {detail}",
    "memory.source.model": "сводка модели",
    "memory.source.digest": "из дайджеста хода",
    "refuse.trust":
      "Адрес {name} есть только в файлах проекта, а проекту ещё не доверяют.",
    "refuse.fallback":
      "{name} не отвечает. Запасного провайдера, {spare}, назвал только сам проект, а ему ещё не доверяют.",
    "refuse.trust_and_send":
      "Доверять проекту и отправить",
    "refuse.trust_and_continue":
      "Доверять проекту и продолжить",
    "refuse.back": "Вернуть в поле",
    "refuse.not_now": "Не сейчас",
    "refuse.trust_busy": "Доверия проекту ещё нет: сейчас идёт ход. Попробуйте снова, когда он закончится.",
    "refuse.trust_changed": "Настройки проекта изменились, доверия ему ещё нет. Посмотрите, что заработает с доверием теперь.",
    "refuse.trust_unread": "Доверия проекту ещё нет: не удалось прочитать, что с ним заработает. Попробуйте ещё раз.",
    "trust.ask": "Доверять этому проекту? Соглашайтесь, если он ваш.",
    "trust.turns_on_all": "С доверием заработают собственные настройки проекта: программы, которые он запускает, адреса, ключи.",
    "refuse.trust_failed": "Ядро не приняло доверие. Причина, как её назвало ядро, — в канале вывода Orchestra.",
    "notice.chat_deleted": "Чат удалён, поэтому сообщение не отправлено. Его текст в поле.",
    "refuse.moved":
      "Проект сменил адрес {name}. Если новому адресу можно верить, выберите модель ещё раз и отправьте сообщение.",
    "refuse.no_model":
      "Для {name} не выбрана модель.",
    "refuse.provider":
      "Сейчас {name} использовать нельзя. Причина, как её назвало ядро, — в канале вывода Orchestra.",
    "model.set": "Модель Orchestra: {model}",
    "model.set_saved": "Модель Orchestra: {model} (сохранено в .orchestra.yml)",
  },
};

let current: UiLang = FALLBACK;

/**
 * Read the `orchestra.language` setting, fall back to the editor's display
 * language, apply it to this module and hand it back so the caller can tell
 * the webview the same thing. Imported lazily so this module stays testable
 * without the vscode API.
 */
export function applyUiLanguageFromSettings(): UiLang {
  // eslint-disable-next-line @typescript-eslint/no-var-requires
  const vscode = require("vscode") as typeof import("vscode");
  const setting = vscode.workspace.getConfiguration("orchestra").get<string>("language");
  const lang = resolveLang(setting, vscode.env.language);
  setLang(lang);
  return lang;
}

/** "ru-RU" → "ru"; a language we do not carry → undefined. */
export function normaliseLang(raw: string | undefined): UiLang | undefined {
  const s = String(raw || "").toLowerCase().replace("_", "-");
  return UI_LANGUAGES.find((id) => s === id || s.startsWith(id + "-"));
}

/**
 * Resolve the language from the setting, falling back to the editor's own
 * display language and then to English. "auto" and an unknown value both mean
 * "follow the editor".
 */
export function resolveLang(setting: string | undefined, editorLang: string | undefined): UiLang {
  if (setting && setting !== "auto") {
    const chosen = normaliseLang(setting);
    if (chosen) {
      return chosen;
    }
  }
  return normaliseLang(editorLang) ?? FALLBACK;
}

export function setLang(lang: UiLang): void {
  current = lang;
}

export function getLang(): UiLang {
  return current;
}

/** One string; `vars` fills {placeholders}. An unknown key returns itself. */
export function t(key: string, vars?: Record<string, string | number>): string {
  const table = CATALOGUE[current] ?? CATALOGUE[FALLBACK];
  let s = Object.prototype.hasOwnProperty.call(table, key)
    ? table[key]
    : Object.prototype.hasOwnProperty.call(CATALOGUE[FALLBACK], key)
      ? CATALOGUE[FALLBACK][key]
      : key;
  if (vars) {
    for (const name of Object.keys(vars)) {
      s = s.split("{" + name + "}").join(String(vars[name]));
    }
  }
  return s;
}
