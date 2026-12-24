/* AUTO-GENERATED — do not edit. Sources: ui/vscode/media/chat-src/* + ui/vscode/src/shared/* + ui/web/src/*  →  node ui/web/scripts/bundle-web.mjs */
//@ts-check
/* Generated from media/chat-src — edit fragments there, then: npm run bundle:webview */
(function () {
  // Everything the user reads goes through i18n(). Two languages now, more later:
  // a language is one more object in CATALOGUE plus one more entry in
  // UI_LANGUAGES, and nothing else changes.
  //
  // This file is not part of chat-src or settings-src: both bundles include it,
  // on both hosts, so the chat window and the settings panel read one catalogue
  // and a string that moves between them keeps its key.
  //
  // Why a catalogue compiled into the bundle rather than files fetched at
  // runtime: the VS Code webview has no network of its own and the browser page
  // is served under a CSP with default-src 'none', so a fetch would be blocked
  // in one host and, in the other, would paint one frame in the wrong language
  // before the answer arrived.
  //
  // English is the fallback: a key missing from another language falls back to
  // it rather than showing the key, so a half-translated language degrades to
  // a readable screen instead of "composer.access.hint".

  const I18N_FALLBACK_LANG = "en";
  /** The languages offered, in menu order. */
  const UI_LANGUAGES = [
    { id: "en", label: "English" },
    { id: "ru", label: "Русский" },
  ];

  const I18N_CATALOGUE = {
    en: {
      "mode.group.core": "Core",
      "mode.group.more": "More",

      "access.section": "Access",
      "access.ask.hint": "Shell with confirmation; edits go through Accept/Reject",
      "access.auto.hint": "Shell, and file writes land on disk immediately (no Accept/Reject)",
      "access.note": "Ask: edits are staged for Accept/Reject. Auto: edits are written straight to disk.",
      "access.tools.section": "Tools",
      "access.browser.label": "Browser",
      "access.browser.hint":
        "The agent may look at the page: its elements and a screenshot. With the Browser view open that is your page, with your session; otherwise one it starts for itself. Not available under Fast.",
      "access.browser.on": "{hint} · browser on",
      "access.browser.drive.label": "…and act in it",
      "access.browser.drive.hint":
        "Click, type, fill forms and open other addresses in the Browser view. The view shows when the agent is doing it.",
      "access.browser.eval.label": "…and run script in it",
      "access.browser.eval.hint":
        "Run the agent's own JavaScript in the page, with your session. Stronger than everything else together — off unless you turn it on for this.",

      "turn.working": "Working…",
      "turn.running_tools": "Running tools…",
      "turn.queued": " · {n} queued",
      "turn.tasks_done": "✓ Tasks done",

      "tool.failed": "failed",
      "tool.skipped": "skipped",
      "tool.body.lines": "{n} lines",
      "tool.body.copy": "Copy",
      "tool.body.copied": "Copied",
      "tool.body.copy_failed": "Copy failed",
      "tool.body.raw": "Raw",
      "tool.body.pretty": "Formatted",
      "tool.body.show_all": "Show all {n} lines",
      "tool.body.collapse": "Collapse",
      "tool.body.capped": "First {n} lines — the rest is too long to show",

      "diff.loading": "Loading diff preview…",
      "diff.more_lines": "… {n} more changed lines",
      "diff.unfold": "Show {n} more",
      "diff.fold": "Collapse",
      "diff.open_file": "Open file (Shift+click: side-by-side diff)",
      "diff.keep": "Keep",
      "diff.drop": "Drop",
      "diff.keep_title": "Apply just this file (a)",
      "diff.drop_title": "Reject just this file (x)",

      "conn.connecting": "Connecting…",
      "conn.reconnecting": "Reconnecting…",
      "conn.reconnecting_n": "Reconnecting… ({n})",
      "conn.lost": "lost the connection to the core — reload the page to try again",
      "conn.reopen_failed": "Reconnected, but this chat could not be read back: {detail}",

      "notice.turn_interrupted":
        "The previous turn was interrupted (the process died). History is kept up to the last completed step.",
      "notice.background_turn_done": "A background turn finished — history has been refreshed.",
      "notice.background_turn_running":
        "A previous turn of this session is still finishing in a background process. History will refresh when it does.",
      "notice.bad_stream":
        "The model returned a malformed stream instead of calling edit/write. Try again, make the request more specific, or switch model in the composer.",
      "notice.session_busy":
        "session is busy: the previous turn is still running. Press Stop to interrupt it.",
      "notice.memory_written": "Memory: note written to agent.md ({source})",
      "notice.memory_failed": "Memory: could not write — {detail}",
      "memory.source.model": "the model's own summary",
      "memory.source.digest": "the turn digest",
      "notice.context_nearly_full": "Context is nearly full — the chat history will be summarised",
      "notice.compaction_done": "Chat summarised: history compressed, work continues",
      "notice.compaction": "Chat summary — {detail}",

      // ---- the window's own chrome --------------------------------------
      "chrome.messages_aria": "Conversation",
      "chrome.new_chat": "New chat",
      "studio.demo": "Agent demo",
      "studio.chats": "Chats",
      "studio.lines": "lines",
      "studio.again": "Replay",
      "studio.offline": "Simulation · no model or file changes",
      "studio.pause": "Pause",
      "studio.resume": "Resume",
      "studio.speed": "Playback speed",
      "studio.exit": "Close demo",
      "studio.done": "Finished",
      "studio.parallel": "2 parallel calls",
      "studio.running": "Running",
      "studio.agents": "Active agents: {n}",
      "studio.options": "Agent settings",
      "studio.mode": "Mode",
      "studio.effort": "Reasoning",
      "studio.access": "Permissions",
      "studio.advanced": "Roles",
      "studio.apply": "Done",
      "studio.other": "More settings",
      "studio.monitor": "Terminal",
      "studio.fileSearch": "Search files",
      "studio.tabs": "Open tabs",
      "desk.git": "Git changes",
      "desk.quality": "Project quality",
      "desk.restart": "Restart shell",
      "panel.aria": "Side panel",
      "panel.tabs_aria": "Views in the panel",
      "panel.changes": "Changes",
      "panel.map": "Map",
      "panel.terminal": "Terminal",
      "panel.log": "Log",
      "panel.agents": "Agents",
      "panel.add": "Open a view",
      "panel.close_tab": "Close tab: {name}",
      "panel.width": "Panel width",
      "panel.fold": "Hide the panel (Ctrl + J)",
      "panel.show": "Show the panel (Ctrl + J)",
      "panel.max": "Widen over the chat",
      "panel.unmax": "Back to the usual width",
      "desk.start": "Start the terminal",
      "desk.start_note": "The terminal is not running.",
      "desk.ended": "Shell exited. Restart to reconnect.",
      "desk.offline": "Terminal unavailable. Start Orchestra with web --terminal.",
      "desk.closeTab": "Close tab",
      "desk.working": "Working tree",
      "desk.staged": "Staged",
      "desk.untracked": "Untracked",
      "desk.clean": "Working tree clean",
      "desk.truncated": "Diff truncated",
      "desk.checked": "Criteria checked",
      "desk.problems": "Problems",
      "desk.hints": "Suggestions",
      "desk.all": "All criteria",
      "desk.trace": "Open the log",
      "desk.empty": "No active findings",
      "desk.activity": "Activity",
      "chrome.all_sessions": "All sessions",
      "chrome.settings": "Settings",
      "chrome.sessions_aria": "Chat sessions",
      "chrome.view_aria": "View",
      "chrome.view_chat": "Chat",
      "chrome.view_trajectory": "Trajectory",
      "chrome.subagents": "Subagents",
      "subagents.running": "{n} running",
      "subagents.done": "{n} done",
      "subagents.failed": "{n} failed",
      "subagents.unfinished": "{n} unfinished",
      "subagents.learning": "A subagent suggests keeping what it learnt ({hints}). The Lead decides.",
      "subagents.lead": "Lead",
      "subagents.seconds": "{n}s",
      "subagents.phase": "Phase",
      "subagents.zoom_in": "Zoom in",
      "subagents.zoom_out": "Zoom out",
      "subagents.fit": "Fit",
      "subagents.open_chat": "Open in chat",
      "subagents.close": "Close",
      "subagents.sec.task": "Task",
      "subagents.sec.now": "Now",
      "subagents.sec.error": "Why it failed",
      "subagents.sec.incomplete": "Why it stopped",
      "subagents.sec.result": "Result",
      "subagents.sec.files": "Files",
      "subagents.sec.facts": "Details",
      "subagents.sec.started": "Started ({n})",
      "subagents.fact.model": "Model",
      "subagents.fact.tier": "Tier",
      "subagents.fact.time": "Time",
      "subagents.fact.calls": "Tool calls",
      "subagents.fact.parent": "Started by",
      "subagents.fact.dept": "Department",
      "subagents.fact.tokens": "Tokens",
      "subagents.fact.cost": "Cost",
      "subagents.fact.model_calls": "Model calls",
      "subagents.fact.context": "Context",
      "subagents.sec.model": "Model",
      "subagents.sec.spend": "Spend",
      "subagents.sec.spend_all": "Subagents' spend",
      "subagents.sec.waiting": "Waiting for",
      "subagents.sec.messages": "Messages ({n})",
      "subagents.tok.in": "in",
      "subagents.tok.out": "out",
      "subagents.tok.short": "{n} tok",
      "subagents.waiting": "{n} waiting",
      "subagents.layout": "Graph layout",
      "subagents.layout.rays": "Rays",
      "subagents.layout.tree": "Tree",
      "subagents.layout.constellation": "Constellation",
      "subagents.replay": "Replay the turn",
      "subagents.replay_stop": "Stop",
      "subagents.sec.goal": "Goal of the turn",
      "subagents.sec.waits_on": "What it waits for",
      "subagents.sec.steps": "Steps ({n})",
      "subagents.steps": "Steps ({n})",
      "subagents.fact.agents": "Subagents",
      "subagents.more": "Show all",
      "subagents.less": "Show less",
      "subagents.tier.parent": "its spawner's model",
      "subagents.model_unknown": "not recorded",
      "subagents.cut_off": "The turn ended before this agent finished.",
      "subagents.file.write": "write",
      "subagents.file.read": "read",
      "role.explore": "Explorer",
      "role.explore.desc": "searches the code: files, symbols, lines",
      "role.scout": "Scout",
      "role.scout.desc": "web research: competitors, market, prices",
      "role.ask": "Ask",
      "role.ask.desc": "answers questions about the code",
      "role.product": "Product Lead",
      "role.product.desc": "turns the idea into a PRD and user stories",
      "role.documentation": "Docs Lead",
      "role.documentation.desc": "conventions, manifest and docs",
      "role.architecture": "Dept Lead",
      "role.architecture.desc": "brief, spec and WorkOrders for a department",
      "role.worker": "Worker",
      "role.worker.desc": "makes one change from a WorkOrder",
      "role.verifier": "Verifier",
      "role.verifier.desc": "checks finished work, read-only",
      "role.debug": "Debugger",
      "role.debug.desc": "finds the root cause of a failure and fixes it",
      "role.general": "General",
      "role.general.desc": "multi-step reading and writing",
      "role.agent": "Subagent",
      "role.agent.desc": "a task the Lead handed out",
      "subagents.status.running": "running",
      "subagents.status.waiting": "waiting",
      "subagents.status.done": "done",
      "subagents.status.error": "failed",
      "subagents.status.incomplete": "unfinished",
      "subagents.lead_desc": "talks to you and hands out the work",
      "subagents.count.one": "{n} subagent",
      "subagents.count.other": "{n} subagents",

      "traj.scale_aria": "Timeline scale",
      "traj.duration": "Duration",
      "traj.turns": "Turns",
      "traj.calls": "Calls",
      "traj.search": "Search",
      "traj.search_aria": "Filter trajectory rows",
      "traj.row_aria": "Selected row",
      "traj.close_details": "Close details",
      "traj.detail_aria": "Detail view",
      "traj.tab_summary": "Summary",
      "traj.tab_preview": "Preview",
      "traj.tab_raw": "Raw",

      "pending.apply_title": "Apply changes",
      "pending.apply_aria": "Apply",
      "pending.discard_title": "Discard changes",
      "pending.discard_aria": "Discard",
      "pending.files_changed": "{n} files changed",
      "pending.changes": "{n} pending changes",
      "pending.unlisted": "This chat has changes waiting for review",
      "pending.expand": "Show the changes",
      "pending.collapse": "Hide the changes",

      "diff.open_in_editor": "Open in editor",
      "diff.close": "Close",
      "diff.before": "Before",
      "diff.after": "After",

      "image.prev": "Previous image",
      "image.next": "Next image",
      "image.open_file": "Open file",
      "image.close": "Close",

      "todos.more_n": "{n} more",
      "todos.aria": "Task checklist",
      "model.menu_title": "Models",
      "model.search": "Search models…",
      "model.refresh": "Refresh list",
      "model.changed": "Model: {model}",
      "model.changed_saved": "Model: {model} · saved",
      "mode.switched": "Mode: {from} → {to}",
      "model.title": "Model",
      "queue.head_n": "Queued messages: {n}",
      "queue.files_n": "Attachments: {n}",
      "queue.aria": "Queued messages",
      "composer.placeholder": "Message, @ for files, / for commands…",
      "composer.stop": "Stop",
      "composer.cannot_open_attachment": "Cannot open the attachment {name}.",
      "composer.attach": "Attach files",
      "browser.title": "Browser",
      "browser.back": "Back",
      "browser.forward": "Forward",
      "browser.reload": "Reload",
      "browser.pick": "Pick an element on the page",
      "browser.url_hint": "Address or search",
      "browser.links": "Saved links",
      "browser.suggest_search": "{engine}: {q}",
      "browser.links_empty": "Nothing saved yet",
      "browser.link_save": "Save this page",
      "browser.link_saved": "Saved",
      "browser.link_too_long": "This address is too long to save",
      "browser.links_unread": "The saved links could not be read, so nothing was changed. Try again.",
      "browser.link_forget": "Forget this link",
      "browser.agent_reading": "The agent is looking at this page",
      "browser.agent_driving": "The agent is acting on this page",
      "browser.console": "Developer tools",
      "browser.eval_hint": "Run JavaScript on the page",
      "browser.more": "More",
      "browser.shot": "Take screenshot",
      "browser.shot_area": "Capture area",
      "browser.shooting": "Taking the screenshot…",
      "browser.shot_taken": "Screenshot attached as {name}",
      "browser.shot_failed": "The page gave no screenshot",
      "browser.area_hint": "Drag a rectangle over the page. Escape cancels.",
      "browser.hard_reload": "Hard reload",
      "browser.copy_url": "Copy current URL",
      "browser.copied": "Address copied",
      "browser.open_outside": "Open in a browser",
      "browser.opened_outside": "Opened outside",
      "browser.zoom": "Zoom",
      "browser.zoom_reset": "Back to 100%",
      "browser.engine": "Search with",
      "browser.app": "Open links in",
      "browser.app_default": "The system's browser",
      "browser.clear_cookies": "Clear cookies",
      "browser.clear_cache": "Clear cache",
      "browser.clear_site": "Clear this site's data",
      "browser.cleared": "Cleared",
      "browser.picking": "Click an element in the browser panel. Escape cancels.",
      "browser.picked": "Picked {tag} from {url} — attached as {name}",
      "composer.send": "Send",
      "composer.orchestra_title": "Orchestra roles & tiers",
      "cost.aria": "Spend and balance",
      "cost.title": "Spend",
      "cost.note": "Provider-reported cost · OpenRouter usage accounting",
      "ctx.aria": "Context usage",
      "ctx.title": "Context",
      "ctx.note": "Estimate from last LLM step · conversation grows during the turn",
      "ctx.row.conversation": "Conversation",
      "ctx.row.prompt": "Prompt context",
      "ctx.row.completion": "Completion",
      "ctx.row.reserved": "Reserved for reply",

      "cmd.clear": "New chat",
      "cmd.compact": "Compress LLM context",
      "cmd.trust": "Trust this workspace's settings",
      "cmd.help": "Show commands",
      "cmd.model": "Change model",
      "cmd.rewind": "Checkpoint rewind help",
      "cmd.sessions": "Switch session",
      "cmd.settings": "Open settings",

      "tab.close": "Close session",
      "code.open_file": "Open file",
      "reason.brief": "Thought briefly",
      "reason.for": "Thought for {n}s",
      "trace.calls.one": "{n} tool call",
      "trace.calls.other": "{n} tool calls",
      "think.label": "Think",
      "diff.no_changes": "No line changes detected",
      "diff.unavailable": "Diff preview unavailable",

      "perm.install_lsp": "Install language server?",
      "perm.allow_tool": "Allow {tool}?",
      "perm.tool": "tool",
      "perm.install_extra": "Install the language server for this workspace, or skip.",
      "perm.taint_extra":
        "Asked even under Auto: this turn has read text that someone else wrote (a web page, an issue, a tool's answer), and the action could come from that text. Allow it only if it is what you want done.",
      "perm.skip": "Skip",
      "perm.install_once": "Install once",
      "perm.install_always": "Install always",
      "perm.deny": "Deny",
      "perm.allow_once": "Allow once",
      "perm.allow_always": "Allow always",
      "question.step": "Question {n}/{total}",
      "question.next": "Next",

      "queue.remove": "Remove from queue",
      "queue.next_step": "reaches the agent at its next step",
      "typing.aria": "Assistant is working",
      "palette.files": "Files",
      "palette.no_files": "No files found",
      "palette.no_matches": "No matches",
      "attach.remove": "Remove file",
      "paste.too_big": "Pasted image exceeds 20 MB limit",

      "msg.rewind_title": "Rewind to here",
      "msg.rewind": "↩ Rewind",
      "msg.branch_title": "Branch a new chat from here",
      "msg.branch": "⑂ Branch",
      "msg.show_older": "Show {n} older messages",

      "traj.shell_output": "shell output",
      "traj.unavailable": "Trajectory unavailable: {detail}",
      "traj.not_recorded": "No trajectory was recorded for this session — it predates the log.",
      "traj.loading": "Loading trajectory…",
      "traj.empty": "Nothing has happened in this session yet.",
      "traj.turns_one": "1 turn",
      "traj.turns_n": "{n} turns",
      "traj.rows_n": "{n} rows",
      "traj.live_n": "{n} live",
      "traj.matching_n": "{n} matching",
      "traj.refresh_failed": "could not refresh: {detail}",
      "traj.unreadable": "unreadable log lines, left out: {n}",
      "traj.fact.kind": "kind",
      "traj.fact.label": "label",
      "traj.fact.outcome": "outcome",
      "traj.fact.offset": "offset",
      "traj.fact.duration": "duration",
      "traj.fact.tokens_in": "tokens in",
      "traj.fact.tokens_out": "tokens out",
      "traj.fact.live": "live",
      "traj.fact.yes": "yes",
      "traj.fact.event": "event",
      "traj.fact.seq": "seq",
      "traj.no_payload": "This row records that the event happened; it carries no payload.",
      "traj.no_preview": "Nothing to preview for this row.",
      "traj.open_full_diff": "Open full diff",
      "traj.too_large": "The file is too large to align inline ({n} lines) — open the full diff.",
      "traj.no_line_changed": "No line changed in this file.",
      "traj.recorded_event": "recorded event",
      "traj.live_row": "row (live — not yet read back from the log)",
      "traj.result": "result",

      "orch.tiers": "Orchestra tiers",
      "orch.loading_map": "Loading tier map…",
      "orch.tier_models": "Orchestra tier models",
      "orch.l5_not_set": "L5 not set",
      "orch.fallback_main": "— (main model fallback)",
      "orch.not_set": "not set — falls back to the main model",
      "orch.failover_n": "{id} (failover {n})",
      "orch.configure": "Configure tiers…",

      "effort.head": "Effort",
      "effort.options": "Options",
      "effort.low": "Low",
      "effort.medium": "Medium",
      "effort.high": "High",
      // The core names these roles; the catalogue names them again so the panel
      // can read in the reader's language. A role the core adds later falls
      // back to whatever label it sends.
      "orch.role.planner": "Orchestrator",
      "orch.role.lead": "Dept Leads",
      "orch.role.complex": "Worker · complex",
      "orch.role.focused": "Worker · focused",
      "orch.role.micro": "Worker · micro",
      "orch.role.embed": "Embeddings",
      "model.no_providers": "No providers — open Settings",
      "model.not_selected": "No model selected",
      "model.pick_hint": "Pick a model from your providers",
      "model.pick_first": "Pick a model to send the message",
      "model.none": "No models",
      "model.not_configured": "Not configured",
      "model.no_match": "No models match “{q}”",
      "model.retry": "No models — retry",

      "cost.turn": "turn {amount}",
      "cost.turn_cache": "cache {pct}%",
      "cost.session_spend": "Session spend",
      "cost.balance": "Balance",
      "cost.balance_prefix": "balance {amount}",
      "cost.session": "session {amount}",
      "cost.current_turn": "current turn {amount}",
      "cost.last_turn": "last turn {amount}",

      "conn.error": "connection error",
      "conn.not_connected": "not connected to the core",
      "conn.dropped": "the connection to the core was lost",
      "conn.send_refused":
        "Not connected to the core, so the message was not sent. It is back in the composer: send it again once the connection is up.",
      "conn.send_too_early":
        "The chat is still being opened, so the message was not sent. It is back in the composer: try again in a moment, or reload the page if this stays.",
      "session.none": "No saved sessions",
      "session.today": "Today",
      "session.yesterday": "Yesterday",
      "session.older": "Older",
      "session.messages_n": "messages: {n}",
      "session.delete": "Delete chat",
      "turn.failed": "turn failed",
      "turn.stopped": "Turn stopped.",
      "turn.writing": "Writing…",

      // ---- the sidebar and the start screen (the browser and the desktop) ---
      "brand.live": "an agent is working",
      "brand.ask": "a chat is waiting for you",
      "rail.aria": "Projects and sessions",
      "rail.asks": "asks you",
      "rail.waiting": " — waiting for you",
      "menu.opening": "Opening the project…",
      "menu.opening_short": "opening",
      "menu.not_done": "Not done: {reason}",
      "menu.not_set_up": "the folder is not set up for Orchestra; open the project first",
      "menu.loading": "Reading the chats…",
      "menu.list_failed": "Could not read the chats: {reason}",
      "menu.retry": "Retry",
      "menu.partial": "The list is not complete.",
      "menu.load_rest": "Open the project and read all",
      "menu.folder_gone": "The folder is not there any more.",
      "menu.folder_gone_short": "folder is gone",
      "menu.waiting": "Waiting for you",
      "menu.pinned": "Pinned",
      "menu.projects": "Projects",
      "menu.found": "Found",
      "menu.st_waiting": "waiting",
      "menu.st_running": "running",
      "menu.st_interrupted": "interrupted",
      "menu.in_archive": "archived",
      "menu.today": "Today",
      "menu.yesterday": "Yesterday",
      "menu.this_week": "This week",
      "menu.earlier": "Earlier",
      "menu.more": "{n} more",
      "menu.recent": "Recent chats",
      "menu.view": "How the list is shown",
      "menu.show": "Show",
      "menu.by_projects": "By project",
      "menu.one_list": "As one list",
      "menu.order": "Order",
      "menu.newest": "Newest first",
      "menu.by_name": "By name",
      "menu.fold_all": "Fold all projects",
      "menu.chat_actions": "Chat actions",
      "menu.project_actions": "Project actions",
      "menu.new_chat_in": "New chat in {name}",
      "menu.open_project": "Open",
      "menu.forget_hint": "The files stay on disk",
      "menu.rename": "Rename",
      "menu.rename_label": "Chat name",
      "menu.pin": "Pin",
      "menu.unpin": "Unpin",
      "menu.archive": "Archive",
      "menu.unarchive": "Take out of the archive",
      "menu.copy_link": "Copy link to the chat",
      "menu.delete": "Delete",
      "menu.undo": "Undo",
      "menu.archived_toast": "Chat archived",
      "menu.deleted": "Deleted “{title}”",
      "menu.deleted_running": "Deleted “{title}”; its work will be stopped",
      "menu.link_copied": "Link copied",
      "menu.link_not_copied": "Could not copy the link",
      "menu.link_no_project": "The project of that link is not in your list",
      "menu.link_no_chat": "The chat of that link is not there",
      "menu.search_aria": "Search the chats, or paste a chat link",
      "menu.search": "Search",
      "menu.searching": "Searching…",
      "menu.search_failed": "Could not search the text of every chat.",
      "menu.note_of": "{name}: {note}",
      "menu.only_waiting": "waiting: {n}",
      "menu.held_elsewhere": "in another window",
      "menu.open_timeout": "the project took too long to open",
      "conn.busy_elsewhere": "another window is working in this project — wait for it to finish, then reload",
      "account.button": "Appearance and settings",
      "account.theme": "Theme",
      "account.theme_system": "System",
      "account.theme_light": "Light",
      "account.theme_dark": "Dark",
      "account.zoom": "Zoom",
      "account.zoom_auto": "Automatic",
      "account.language": "Language",
      "account.lang_auto": "As the system",
      "account.all_settings": "All settings",
      "rail.close_settings": "Close settings",
      "rail.width": "Menu width",
      "rail.show": "Show the menu (Ctrl + B)",
      "rail.fold": "Fold the menu (Ctrl + B)",
      "rail.search_chats": "Search chats",
      "rail.add_workspace": "Add a workspace folder",
      "files.title": "Files",
      "files.open": "Open file",
      "files.search": "Find by name or path",
      "files.empty": "No files found",
      "files.more": "Showing the first 25,000 files",
      "files.next": "Show more",
      "files.partial": "Preview limited to 256 KiB",
      "files.binary": "Only text files can be previewed",
      "files.attach": "Attach to chat",
      "files.reload": "Refresh",
      "files.home": "What shall we work on?",
      "files.graph": "Explore graph",
      "files.wait": "Loading…",
      "rail.workspaces_aria": "Workspaces",
      "rail.no_sessions": "No sessions yet",
      "rail.no_match": "No chat mentions “{q}”",
      "rail.chats_one": "1 chat",
      "rail.chats_n": "{n} chats",
      "rail.close_project": "Close project",
      "rail.forget_project": "Remove from list",
      "rail.delete_failed": "Could not delete the chat: {detail}",

      "start.lead": "Open a workspace to start working in it.",
      "start.open_folder": "Open folder…",
      "start.clone_github": "Clone from GitHub…",
      "start.clone_url_label": "Repository URL",
      "start.clone": "Clone",
      "start.cloning": "Cloning…",
      "start.cloning_url": "Cloning {url}…",
      "start.cancel": "Cancel",
      "start.clone_hint":
        "You will be asked where to put it. Private repositories need git credentials already set up on this machine.",
      "start.recent": "Recent workspaces",
      "start.none": "No workspaces yet — open a folder or clone a repository.",
      "start.opening": "Opening {name}…",
      "start.could_not_open": "Could not open {path}.",
      "start.opened_not_listed": "Opened {path}, but it is not in the workspace list.",
      "start.opened_not_switched": "Opened {path}, but could not switch to it.",
      "start.enter_url": "Enter a repository URL.",
      "start.clone_where": "Clone into which folder? (absolute path)",
      "start.project_folder": "Project folder (absolute path)",
      "start.folder_missing": "The folder for {name} is not there any more. ",
      "start.remove_from_list": "Remove from the list",
      "start.opening_note":
        "The workspace is still opening — its settings will load as soon as it is ready.",
      "start.no_project": "no project is open",

      "web.no_workspace": "No workspace is open.",
      "web.no_editor": "This page has no editor to open {path} in. Open it in your own.",
      "web.no_editor_action": "This needs an editor, which this page does not have.",
      "web.action_failed": "Could not {what}: {reason}",
      "web.do_list_providers": "list the providers",
      "web.do_set_model": "change the model",
      "web.do_compact": "compact the chat",
      "web.do_trust": "change the trust in this workspace",
      "web.do_attach": "attach the file",
      "web.do_attach_named": "attach {name}",
      "web.do_rewind": "rewind the chat",
      "web.do_branch": "branch the chat",
      "web.do_apply": "apply the changes",
      "web.do_discard": "discard the changes",
      "web.do_browser": "do this in the browser view",
      "web.files_n": "{n} files",
      "web.do_run_skill": "run /{name}",
      "web.do_list_workflows": "list the workflows",
      "web.do_run_workflow": "run the workflow “{name}”",
      "web.file_too_big": "{name} is not attached: it is larger than 20 MB.",
      "web.not_attached_outside":
        "Not attached — outside the workspace: {names}. Drag the file into the chat or paste it instead; a copy is kept in .orchestra/attachments.",
      "web.rewind_hint": "Hover one of your messages and click ↩ Rewind to take the chat back to it.",
      "web.unknown_command": "Unknown command: /{name}. Try /help",
      "web.unknown_workflow": "Unknown workflow: {name}. Try /workflows",
      "web.skill_result": "/{name} · {steps} step(s) · {marker}",
      "web.no_marker": "no marker",
      "web.workflow_stopped": "Workflow “{name}” stopped at {stage}: {reason}",
      "web.workflow_done": "Workflow “{name}” is done in {seconds} s",
      "web.attempt_n": "attempt {n}",
      "web.branched":
        "Branched: this chat has everything up to that message, and the original is untouched. Ask it differently here.",
      "web.waiting_for_answer": "{name} is waiting for your answer",
      "notice.max_steps": "The turn reached its step limit. The history is saved: write “continue” to go on.",
      "web.projects_not_listed": "Could not list the projects: {reason}",
      "web.project_not_opened": "Could not open {path}: {reason}",
      "web.project_not_closed": "Could not close the project: {reason}",
      "web.project_not_removed": "Could not remove the project: {reason}",
      "web.project_not_initialized": "{path} is not an Orchestra project yet. Open it again and agree to set it up.",
      "web.err_already_open": "that project is already open",
      "web.err_no_such_dir": "there is no folder at that path",
      "web.err_project_not_open": "that project is not open",
      "web.err_core_starting": "the core is still starting — try again in a moment",
      "web.err_clone_disabled": "cloning is turned off in this build",
      "web.err_open_failed": "the project could not be opened",
      "web.err_forget_failed": "the project could not be removed from the list",
      "web.err_clone_failed": "the clone did not finish",
      "web.err_bad_request": "the request was rejected",
      "web.err_status": "request failed ({status})",
      "web.opening": "The workspace is still opening…",
      "web.compacted": "Context compacted.",
      "web.waits_for_other_chat":
        "Another chat of this project is working. This message waits here and goes out when that turn ends.",
      "studio.restricted": "Restricted mode",
      "studio.restrictedInfo": "This project is not trusted. The following project settings are disabled.",
      "studio.trustHelp": "If you trust this project, type /trust in chat. Use /trust revoke to undo.",
      "studio.back": "Back",
      "model.offline": "Offline",
      "model.unavailable": "Unavailable",
      "web.trusted": "Workspace trusted: its settings are in effect.",
      "web.trust_revoked": "Trust revoked: the workspace's machine-level settings are no longer in effect.",
      "web.switch_tabs": "Switch chats from the tabs in the title bar.",
      "web.use_model_pill": "Use the model pill in the composer to change model.",
      "web.search_usage": "/search text — find text across this workspace's chats.",
      "web.no_workflows": "No workflows in this workspace. They live in .orchestra/workflows.",
      "web.workflows_head": "Workflows:",
      "web.no_description": "(no description)",
      "web.stages_n": "{n} stage(s)",
      "web.running_workflow": "Running workflow “{name}”…",
      "web.changes_applied": "Changes applied.",
      "web.changes_discarded": "Changes discarded.",
      "web.file_applied": "{path} applied.",
      "web.file_discarded": "{path} discarded.",
      "web.configured_endpoint": "Configured endpoint",
      "web.configured_endpoint_base": "Configured endpoint · {base}",
      "web.slash_help": [
        "Slash commands:",
        "/clear — new chat",
        "/compact [hint] — compress LLM context",
        "/trust [revoke] — trust this workspace's settings (MCP servers, hooks, consent)",
        "/search text — find text across saved chats",
        "/sessions — open the list of chats",
        "/model — open the model menu",
        "/workflows — list this workspace's workflows",
        "/workflow name [args] — run one",
        "/settings — Orchestra settings",
        "/<command> args — run one of this workspace's own commands",
        "Rewind: hover a user message → ↩ Rewind",
        "Branch: hover a user message → ⑂ Branch",
        "Delete a chat: hover it in the sidebar → ×",
        "@file — mention files in composer",
      ].join("\n"),

      "graph.depth_less": "One level of nesting less",
      "graph.depth_more": "One level of nesting more",
      "graph.files": "Files",
      "graph.files_title": "Draw the files, not only the folders",
      "graph.links": "Links",
      "graph.links_title": "Draw the calls between files",
      "graph.fit": "Fit",
      "graph.fit_title": "Fit the whole graph in view",
      "graph.refresh": "Refresh",
      "graph.refresh_title": "Read the graph again",
      "graph.levels": "levels {n}/{max}",
      "graph.levels_title": "How many levels of nesting the rings go out to",
      "graph.files_on_title": "Draw folders only, with the calls between them summed up",
      "graph.files_off_title": "Draw every file, not only the folders",
      "graph.links_on_title": "Leave out the calls between files, keeping the nesting",
      "graph.links_off_title": "Draw the calls between files again",
      "graph.stats_links": "{folders} folders · {files} files · {n} links",
      "graph.stats_heaviest":
        "{folders} folders · {files} files · the {drawn} heaviest of {total} links",
      "graph.reading": "Reading the project graph…",
      "graph.read_failed": "Could not read the graph: {detail}",
      "graph.workspace_root": "(workspace root)",
      "graph.row.file": "file",
      "graph.row.workspace": "workspace",
      "graph.row.folder": "folder",
      "graph.row.folded_in": "folded in",
      "graph.row.links": "links",
      "graph.row.out_in": "{out} out · {in} in",
      "graph.symbols_n": "{n} symbols",
      "graph.files_n": "{n} files",
      "graph.files_deeper": "{n} files deeper",
      "graph.check.title": "Project state",
      "graph.check.button_title": "Check the project: what is wrong with it, by criterion",
      "graph.check.busy": "Checking the project…",
      "graph.check.failed": "The check did not finish: {detail}",
      "graph.check.no_graph": "There is no code graph to check yet. Settings → Index & Graph → Rebuild graph.",
      "graph.check.at": "Checked {time}",
      "graph.check.first": "This is the first check: later ones are compared with it.",
      "graph.check.again": "Check again",
      "graph.check.group.new": "New · {n}",
      "graph.check.group.known": "Known · {n}",
      "graph.check.group.accepted": "Meant to be so · {n}",
      "graph.check.group.fixed": "Gone · {n}",
      "graph.check.more": "{n} more",
      "graph.check.coverage": "Imports traced",
      "graph.check.unread": "Imports are not read for: {langs}",
      "graph.check.criterion.build": "Build and types",
      "graph.check.criterion.tests": "Tests",
      "graph.check.criterion.arch": "Architecture",
      "graph.check.criterion.logic": "Logic",
      "graph.check.criterion.clones": "Duplicates",
      "graph.check.criterion.security": "Security",
      "graph.check.criterion.fragile": "Fragile places",
      "graph.check.state.good": "good",
      "graph.check.state.problems": "there are problems",
      "graph.check.state.hints": "there are hints",
      "graph.check.state.unchecked": "not checked",
      "graph.check.problems_n": "problems: {n}",
      "graph.check.hints_n": "hints: {n}",
      "graph.check.new_n": "new: {n}",
      "graph.check.kind.cycle": "Circle of dependencies, parts: {n} ({name})",
      "graph.check.kind.layer_break": "Against the order of layers: {name}",
      "graph.check.kind.hub": "{name}: used by {in}, uses {out}. A change anywhere reaches it, and a change in it reaches everything",
      "graph.check.kind.heavy_func": "{name}: lines {lines}, complexity {complexity}",
      "graph.check.cut": "Break {from} → {to} at {at}",
      "graph.check.fix": "Fix",
      "graph.check.explain": "Explain",
      "graph.check.accept": "Meant to be so",
      "graph.check.accept_why": "Why (optional)",
      "graph.check.accept_ok": "Save",
      "graph.check.fix_prompt": "Fix this without changing what the code does: {what}",
      "graph.check.explain_prompt": "Explain why this is a problem here and what the options are, without changing anything: {what}",
      "graph.section.indexed": "What is indexed",
      "graph.section.file_types": "File types",
      "graph.section.most_connected": "Most connected",
      "graph.section.selection": "Selection",
      "graph.section.file": "File",
      "graph.section.folder": "Folder",
      "graph.section.wired_to": "Wired to",
      "graph.section.inside": "Inside this file",
      "graph.link.styled_by": "styled by",
      "graph.link.styles": "styles",
      "graph.link.uses": "uses",
      "graph.link.used_by": "used by",
      "graph.ro.files": "files",
      "graph.ro.folders": "folders",
      "graph.ro.symbols": "symbols",
      "graph.ro.functions": "functions",
      "graph.ro.types": "types",
      "graph.ro.tests": "tests",
      "graph.ro.packages": "packages",
      "graph.ro.relations": "relations",
      "graph.ro.file_links": "file links",
      "graph.ro.embeddings": "embeddings",
      "graph.ro.nesting": "nesting",
      "graph.ro.levels_n": "{n} levels",
      "graph.ro.missing": " (+{n} missing)",
      "graph.ro.type": "type",
      "graph.ro.folded_away": "folded away",
      "graph.ro.links_out": "links out",
      "graph.ro.links_in": "links in",
      "graph.ro.lines": "lines",
      "graph.select_hint": "Click a node to see what is inside it and what it is wired to.",
      "graph.reading_short": "Reading…",
      "graph.no_symbols": "No symbols indexed in this file.",
      "graph.not_indexed": "This file is not in the index.",

      // ---- the settings panel -------------------------------------------
      "set.error": "error",
      "set.toast.error": "Something went wrong",
      "set.toast.ok": "Done",
      "set.toast.info": "Note",
      "set.toast.close": "Close",
      "set.note.orchestra_saved": "Orchestra settings saved",
      "set.note.index_saved": "Index settings saved",
      "set.note.prompt_saved": "System prompt saved",
      "set.note.prompt_cleared": "System prompt cleared",
      "set.note.agent_saved": "Agent saved",
      "set.note.agent_deleted": "Agent deleted",
      "set.note.mcp_saved": "MCP server saved",
      "set.note.mcp_removed": "MCP server removed",
      "set.note.mcp_warnings": "MCP server saved, with warnings: {detail}",
      "set.note.general_saved": "Settings saved",
      "set.note.no_key": "No API key for {providers}: requests will fail (401). Add it on the Providers tab.",
      "set.note.provider_saved": "Provider saved — pick a model and save again to use it",
      "set.note.graph_viewer":
        "The graph viewer runs as its own local server: start it with `orchestra ckg-ui`. This page cannot start programs.",
      "set.note.registry_local":
        "The remote registry cannot be browsed from this page yet — this is the catalogue that comes with Orchestra.",
      "set.note.model_saved": "Model settings saved",
      "set.note.models_failed": "Could not load models: {detail}",
      "set.nav.general": "General",
      "set.nav.providers": "Providers",
      "set.nav.index": "Index & Graph",
      "set.nav.agent": "Agent",
      "set.nav.tools": "Tools & MCP",
      "set.nav.appearance": "Appearance",
      "set.back_aria": "Back to chat",
      "set.back": "Chat",
      "set.workspace": "Workspace",
      "set.save": "Save",
      "set.apply": "Apply",
      "set.close": "Close",
      "set.reload_all": "Reload all",
      "set.refresh_models": "Refresh models",

      "set.general.sub": "Workspace and Orchestra core connection",
      "set.general.binary": "Binary path",
      "set.general.binary_ph": "auto-detect orchestra.exe",
      "set.general.root": "Project root",
      "set.general.root_ph": "workspace folder",
      "set.general.restart_hint": "Restart core after changing binary or project root.",

      "set.lang.title": "Interface language",
      "set.lang.hint": "English and Russian for now. Anything not translated yet stays English.",
      "set.lang.auto": "Automatic",

      "set.orch.title": "Orchestra routing",
      "set.orch.sub":
        "Orchestrator (L5), department leads (L4), worker tiers, and the embedding model for semantic search. Pick models from the same provider — hover the <em>i</em> icon for what each role does.",
      "set.orch.shared_provider": "Shared provider",
      "set.orch.shared_hint":
        "Pick one gateway (OpenRouter) and assign different models per role. Primary model = first selected.",
      "set.orch.verify_summary": "Verification & retries",
      "set.orch.verify_det": "Deterministic worker verify (LSP + go build)",
      "set.orch.verify_llm": "LLM verifier after deterministic pass",
      "set.orch.max_retries": "Max worker retries",
      "set.orch.max_verify_retries": "Max verify retries",
      "set.orch.default_tier": "Default tier",
      "set.orch.modal_title": "Pick models",
      "set.orch.ctx_filter_aria": "Minimum context window",
      "set.orch.ctx_any": "Any context",
      "set.orch.pick_models": "Pick models…",
      "set.orch.slot.primary": "Primary",
      "set.orch.slot.fallback2": "Fallback 2",
      "set.orch.slot.fallback3": "Fallback 3",
      "set.orch.slot.embed": "Embedding model",
      "set.orch.slot.n": "Slot {n}",
      "set.orch.tier_title": "Orchestra tier {tier} (see orchestra-routing §1)",
      "set.orch.pick_embed": "Pick an embedding model",
      "set.orch.pick_up_to_3": "Pick up to 3 models (failover order)",
      "set.orch.hint_embed":
        "Pick one embedding model (text-embedding-…, nomic, bge). Chat models fail on /v1/embeddings.",
      "set.orch.hint_max": "Maximum 3 models — click a selected row to remove",
      "set.orch.hint_select": "Select up to {max} models in failover order (primary first)",
      "set.orch.modal_title_role": "Models · {role}",
      "set.orch.no_models": "Configure provider & refresh models first",
      "set.orch.filter_empty": "No models match the selected name and context window.",

      "set.role.planner.title": "L5 · Orchestrator",
      "set.role.planner.desc":
        "Reads the PRD, plans epics, splits work into WorkOrders and coordinates every department. Never edits code itself. Use your strongest reasoning model — it drives the whole run.",
      "set.role.planner.example": "e.g. Claude Sonnet / Opus, GPT-5, DeepSeek-R1",
      "set.role.lead.title": "L4 · Department Leads",
      "set.role.lead.desc":
        "Product & Documentation leads: write PRD.md, user stories, L1 conventions and decompose work for workers. Needs solid reasoning, but cheaper than L5.",
      "set.role.lead.example":
        "e.g. Claude Sonnet, GPT-5 mini, Qwen3-235B · empty = uses the Orchestrator model",
      "set.role.complex.title": "L3 · Worker (complex)",
      "set.role.complex.desc":
        "Big multi-file WorkOrders: new features, cross-module refactors, tricky bug fixes. Strongest of the worker tiers.",
      "set.role.complex.example": "e.g. Qwen3-Coder-32B, DeepSeek-V3, Claude Haiku",
      "set.role.focused.title": "L3 · Worker (focused)",
      "set.role.focused.desc":
        "Default tier: standard single-scope tasks — one function / file / test per WorkOrder. Most of the work runs here.",
      "set.role.focused.example": "e.g. Qwen2.5-Coder-14B/32B, Codestral",
      "set.role.micro.title": "L1 · Worker (micro)",
      "set.role.micro.desc":
        "Mechanical micro-edits: renames, comments, config tweaks, tiny fixes. Pick the cheapest / fastest model — quality demands are minimal.",
      "set.role.micro.example": "e.g. Qwen2.5-Coder-7B, Llama-3.1-8B, local LM Studio model",
      "set.role.embed.title": "Embeddings",
      "set.role.embed.desc":
        "Vector model for semantic_search and Index → Run embed. Must support POST /v1/embeddings — a chat model will fail. Uses the same provider credentials as Orchestra (OpenRouter, LM Studio, …).",
      "set.role.embed.example": "e.g. openai/text-embedding-3-small, nomic-embed-text, bge-m3",

      "set.prov.sub": "LLM provider and model — saved to <code>.orchestra.yml</code>",
      "set.prov.provider": "Provider",
      "set.prov.api_base": "API base",
      "set.prov.api_key": "API key",
      "set.prov.key_ph": "paste API key",
      "set.prov.show": "Show",
      "set.prov.hide": "Hide",
      "set.prov.model": "Model",
      "set.prov.adv": "Advanced generation",
      "set.prov.prompt_family": "Prompt family",
      "set.prov.temperature": "Temperature",
      "set.prov.max_tokens": "Max tokens",
      "set.prov.max_tokens_hint": "Empty: a hosted model answers up to its own limit; a local server gets 4096.",
      "set.prov.timeout": "Timeout (s)",
      "set.prov.multimodal": "Vision / multimodal (image attachments)",
      "set.prov.loading": "Loading providers…",
      "set.prov.main_global": "Main (global llm)",
      "set.prov.status.active": "Active provider",
      "set.prov.status.ready": "Configured — models loaded when available",
      "set.prov.status.need_key": "Enter API key and save to enable",
      "set.prov.status.need_base": "Enter API base URL for custom provider",
      "set.prov.status.none": "Not configured",
      "set.prov.key.loaded": "Saved key loaded — edit and Save to update",
      "set.prov.key.saved": "Key saved — click Show to view",
      "set.prov.key.required": "API key required",
      "set.prov.key.none": "No API key needed",
      "set.badge.error": "error",
      "set.badge.active": "active",
      "set.badge.models_n": "{n} models",
      "set.badge.ready": "ready",
      "set.badge.needs_key": "needs key",
      "set.badge.needs_url": "needs URL",

      "set.models.select_provider": "Select a provider",
      "set.models.failed": "Failed to load models: {detail}",
      "set.models.configure_first": "Configure credentials and save, then refresh",
      "set.models.none_returned": "No models returned — try Refresh",
      "set.models.count_from": "{n} models from {provider}",
      "set.models.no_match": "No models match “{q}”",
      "set.models.none_listed": "No models listed",
      "set.models.not_ready": "Provider not ready",
      "set.models.filtered": "{shown} / {total} models (filtered)",
      "set.models.refreshing": "Refreshing models…",
      "set.models.loading": "Loading models…",
      "set.models.active": "active",
      "set.models.active_ctx": "active · {ctx}",
      "set.models.use_typed": "Use “{q}” as the model ID",
      "set.models.manual_badge": "manual",

      "set.index.sub":
        "CKG structural graph + semantic embeddings for <code>explore</code> / <code>semantic_search</code>",
      "set.index.stat.files": "indexed files",
      "set.index.stat.symbols": "symbols",
      "set.index.stat.links": "links",
      "set.index.stat.embeddings": "embeddings",
      "set.index.stat.functions": "functions",
      "set.index.stat.types": "types",
      "set.index.stat.tests": "tests",
      "set.index.stat.packages": "packages",
      "set.index.rebuild": "Rebuild graph",
      "set.index.run_embed": "Run embed",
      "set.index.open_graph": "Open graph viewer",
      "set.index.scope": "Scope & limits",
      "set.index.exclude": "Exclude dirs (one per line)",
      "set.index.ctx_limit": "Context limit (KB)",
      "set.index.max_files": "Max files",
      "set.index.optional": "optional",
      "set.index.semantic": "Semantic search options",
      "set.index.batch": "Batch size",
      "set.index.auto_explore": "Auto-explore top semantic hits",
      "set.index.save": "Save index settings",
      "set.index.rebuilding": "Rebuilding graph…",
      "set.index.embedding": "Running embed (may take a while)…",
      "set.index.no_ckg": "CKG store not available — start core first.",
      "set.index.need_embed": "{n} symbols need embedding — press “Run embed” · {path}",
      "set.index.graph_ready": "Graph ready · {path}",
      "set.index.no_embed_model":
        "No embedding model selected — pick one in General, then press Run embed.",
      "set.index.embed_model": "Embedding model: {model}",
      "set.index.embed_model_via": "Embedding model: {model} · via {provider}",
      "set.index.embed_result": "Embed: +{embedded} ({total} total, {remaining} remaining, {elapsed})",
      "set.index.graph_result": "Graph: {files} files, {nodes} nodes, {edges} edges",
      "set.index.files_n": "{n} files",

      "set.agent.system_prompt": "System prompt",
      "set.agent.override": "Project override",
      "set.agent.override_ph": "Leave empty to use the built-in / shared prompt…",
      "set.agent.clear": "Clear override",
      "set.agent.save_prompt": "Save prompt",
      "set.agent.custom": "Custom agents",
      "set.agent.name": "Name",
      "set.agent.tools": "Tools",
      "set.agent.tools_hint": "Toggle tools for this agent. All on = inherit full build toolset.",
      "set.agent.new": "New",
      "set.agent.delete": "Delete",
      "set.agent.save": "Save agent",
      "set.agent.none": "No custom agents yet",
      "set.agent.tools_n": "{n} tools",
      "set.agent.tools_all": "all tools",
      "set.agent.need_one_tool":
        "Enable at least one tool, or turn all on to inherit the full set.",
      "set.agent.catalog_na": "Tool catalog unavailable — start core and reload.",
      "set.agent.tools_full": "{n} tools · inherit full set",
      "set.agent.tools_on": "{on} / {total} tools enabled",
      "set.agent.toggle_all": "Toggle all {cat}",

      "set.mcp.sub":
        "Browse the official MCP Registry (plus featured locals) — install into <code>.orchestra.yml</code>. Installed servers use on/off toggles; open one to configure tools.",
      "set.mcp.cat.all": "All",
      "set.mcp.cat.installable": "Installable",
      "set.mcp.cat.featured": "Featured",
      "set.mcp.cat.remote": "Remote",
      "set.prov.cat.local": "Local",
      "set.prov.cat.cloud": "Cloud",
      "set.prov.cat.gateway": "Gateway",
      "set.prov.cat.other": "Other",
      "set.prov.cat.named": "Named",
      "set.mcp.tab_browse": "Browse",
      "set.mcp.tab_installed": "Installed",
      "set.mcp.search_ph": "Search registry (filesystem, github, slack…)",
      "set.mcp.loading_catalog": "Loading catalog…",
      "set.mcp.prev": "Prev",
      "set.mcp.next": "Next",
      "set.mcp.add_custom": "+ Custom server",
      "set.skills.title": "Skills",
      "set.skills.sub":
        "File-based agent bundles discovered in <code>~/.orchestra/skills</code> and <code>.orchestra/skills</code>. Read-only here — add one by dropping a folder in either place.",
      "set.skills.none": "No skills discovered — try orchestra skills install",
      "set.skills.badge": "skill",
      "set.hooks.summary": "Hooks, Git, Browser",
      "set.hooks.hint":
        "Configure <code>hooks</code>, <code>exec</code>, <code>web</code>, and <code>browser</code> in <code>.orchestra.yml</code>. UI editors coming later.",
      "set.mcp.configure": "Configure",
      "set.mcp.source": "Source",
      "set.mcp.source_hint": "Command and environment for this MCP server.",
      "set.mcp.server": "Server",
      "set.mcp.enable_title": "Enable server",
      "set.mcp.name": "Name",
      "set.mcp.command": "Command",
      "set.mcp.address": "Address",
      "set.mcp.env": "Env (KEY=VAL per line)",
      "set.mcp.tools": "Tools",
      "set.mcp.tools_hint": "Enable or disable individual tools.",
      "set.mcp.remove": "Remove",
      "set.mcp.reload": "Reload",
      "set.mcp.done": "Done",
      "set.mcp.configure_named": "Configure {name}",
      "set.mcp.configure_custom": "Configure custom server",
      "set.mcp.new_server": "New server",
      "set.mcp.custom": "Custom",
      "set.mcp.enter_command": "Enter command below",
      "set.mcp.enter_command_done": "Enter a custom command, then Done.",
      "set.mcp.off": "Off",
      "set.mcp.error": "Error",
      "set.mcp.stopped": "Stopped",
      "set.mcp.installed": "Installed",
      "set.mcp.tool_one": "1 tool",
      "set.mcp.tool_n": "{n} tools",
      "set.mcp.loading_tools": "Loading tools…",
      "set.mcp.turn_on": "Turn the server on to load tools.",
      "set.mcp.none_allowed": "Leave at least one tool on, or turn the server off.",
      "set.mcp.no_tools": "No tools discovered yet — use Reload after save.",
      "set.mcp.reloading": "Reloading tools…",
      "set.mcp.registry_loading": "Loading MCP Registry…",
      "set.mcp.src_registry": "Official MCP Registry",
      "set.mcp.src_mixed": "Featured + Official MCP Registry",
      "set.mcp.src_local": "Local featured catalog",
      "set.mcp.loaded_n": " · {n} loaded",
      "set.mcp.loading_more": " · loading more…",
      "set.mcp.search_note": " · search “{q}”",
      "set.mcp.empty_loading": "Loading…",
      "set.mcp.empty_search": "No MCP servers match this search",
      "set.mcp.empty_catalog": "No MCP servers in catalog",
      "set.mcp.kind_remote": "remote",
      "set.mcp.kind_featured": "featured",
      "set.mcp.remote_only": "remote only",
      "set.mcp.remote_only_title": "Orchestra currently installs stdio MCP servers",
      "set.mcp.install": "Install",
      "set.mcp.install_env": "Install…",
      "set.mcp.docs": "Docs",
      "set.mcp.remote_not_supported":
        "This registry entry is remote-only — stdio install not available yet.",
      "set.mcp.fill_env": "Fill required env for {name}, then Done.",
      "set.mcp.installing": "Installing {name}…",
      "set.mcp.none_installed": "No MCP servers installed — browse the catalog to add some",
      "set.mcp.remove_server": "Remove server",
      "set.mcp.remove_named": "Remove {name}",
      "set.mcp.enable": "Enable",
      "set.mcp.disable": "Disable",
      "set.mcp.test_ok_one": "OK ({elapsed}): 1 tool",
      "set.mcp.test_ok_n": "OK ({elapsed}): {n} tools",
      "set.mcp.test_failed": "Failed: {detail}",
      "set.mcp.unknown": "unknown",

      "set.appear.sub": "How this page looks. Remembered on this computer.",
      "set.appear.theme_aria": "Theme",
      "set.appear.system": "Follow the system",
      "set.appear.system_hint": "Whatever your OS is set to",
      "set.appear.light": "Light",
      "set.appear.light_hint": "Always the light palette",
      "set.appear.dark": "Dark",
      "set.appear.dark_hint": "Always the dark palette",
      "set.appear.scale": "Interface scale",
      "set.appear.scale_sub":
        "How large everything is drawn. The automatic setting reads the window's width, which cannot know your monitor's physical size — set it yourself if the guess is wrong for your screen.",
      "set.appear.auto": "Automatic",
    },
    ru: {
      "mode.group.core": "Основные",
      "mode.group.more": "Дополнительные",

      "access.section": "Доступ",
      "access.ask.hint": "Подтверждать команды и правки",
      "access.auto.hint": "Выполнять команды и сохранять правки без подтверждения",
      "access.note": "Ask: правки в staging + Accept/Reject. Auto: правки пишутся на диск сразу.",
      "access.tools.section": "Инструменты",
      "access.browser.label": "Браузер",
      "access.browser.hint":
        "Агент может смотреть на страницу: её элементы и снимок. Когда открыта вкладка «Браузер» — это ваша страница с вашей сессией, иначе он поднимет свою. Не действует при Fast.",
      "access.browser.on": "{hint} · браузер включён",
      "access.browser.drive.label": "Управлять страницей",
      "access.browser.drive.hint":
        "Нажимать, вводить текст, заполнять формы и открывать другие адреса во вкладке «Браузер». Вкладка показывает, когда это делает агент.",
      "access.browser.eval.label": "Выполнять JavaScript",
      "access.browser.eval.hint":
        "Выполнять собственный JavaScript агента на странице, с вашей сессией. Сильнее всего остального вместе взятого — выключено, пока не включите отдельно.",

      "turn.working": "Работаю…",
      "turn.running_tools": "Выполняю инструменты…",
      "turn.queued": " · {n} в очереди",
      "turn.tasks_done": "✓ Задачи выполнены",

      "tool.failed": "ошибка",
      "tool.skipped": "пропущено",
      "tool.body.lines": "строк: {n}",
      "tool.body.copy": "Копировать",
      "tool.body.copied": "Скопировано",
      "tool.body.copy_failed": "Не скопировалось",
      "tool.body.raw": "Как есть",
      "tool.body.pretty": "Форматированно",
      "tool.body.show_all": "Показать все {n} строк",
      "tool.body.collapse": "Свернуть",
      "tool.body.capped": "Первые {n} строк — остальное слишком длинное",

      "diff.loading": "Готовлю показ изменений…",
      "diff.more_lines": "… ещё {n} изменённых строк",
      "diff.unfold": "Развернуть · ещё {n}",
      "diff.fold": "Свернуть",
      "diff.open_file": "Открыть файл (Shift+клик: дифф в две колонки)",
      "diff.keep": "Принять",
      "diff.drop": "Отклонить",
      "diff.keep_title": "Применить только этот файл (a)",
      "diff.drop_title": "Отклонить только этот файл (x)",

      "conn.connecting": "Подключаюсь…",
      "conn.reconnecting": "Переподключаюсь…",
      "conn.reconnecting_n": "Переподключаюсь… ({n})",
      "conn.lost": "связь с ядром потеряна — перезагрузите страницу, чтобы попробовать снова",
      "conn.reopen_failed": "Переподключился, но этот чат не удалось прочитать: {detail}",

      "notice.turn_interrupted":
        "Предыдущий ход был прерван (процесс завершился аварийно). История сохранена до последнего выполненного шага.",
      "notice.background_turn_done": "Фоновый ход завершён — история обновлена.",
      "notice.background_turn_running":
        "Предыдущий ход этой сессии ещё завершается в фоновом процессе. История обновится автоматически, когда он закончит.",
      "notice.bad_stream":
        "Модель вернула некорректный поток вместо вызова edit/write. Попробуйте ещё раз, уточните запрос или смените модель в composer.",
      "notice.session_busy":
        "session is busy: предыдущий ход ещё выполняется. Нажмите Stop, чтобы прервать его.",
      "notice.memory_written": "Память: заметка записана в agent.md ({source})",
      "notice.memory_failed": "Память: запись не удалась — {detail}",
      "memory.source.model": "сводка модели",
      "memory.source.digest": "из дайджеста хода",
      "notice.context_nearly_full": "Контекст почти заполнен — история чата будет суммаризирована",
      "notice.compaction_done": "Суммаризация чата: история сжата, работа продолжается",
      "notice.compaction": "Суммаризация чата — {detail}",

      // ---- the window's own chrome --------------------------------------
      "chrome.messages_aria": "Переписка",
      "chrome.new_chat": "Новый чат",
      "studio.demo": "Демо агента",
      "studio.chats": "Чаты",
      "studio.lines": "стр.",
      "studio.again": "Повторить",
      "studio.offline": "Симуляция · без модели и изменений файлов",
      "studio.pause": "Пауза",
      "studio.resume": "Продолжить",
      "studio.speed": "Скорость",
      "studio.exit": "Закрыть демо",
      "studio.done": "Готово",
      "studio.parallel": "2 параллельных вызова",
      "studio.running": "В работе",
      "studio.agents": "Активных агентов: {n}",
      "studio.options": "Настройки агента",
      "studio.mode": "Режим",
      "studio.effort": "Глубина рассуждения",
      "studio.access": "Разрешения",
      "studio.advanced": "Роли",
      "studio.apply": "Готово",
      "studio.other": "Другие настройки",
      "studio.monitor": "Терминал",
      "studio.fileSearch": "Поиск по файлам",
      "studio.tabs": "Открытые вкладки",
      "desk.git": "Изменения Git",
      "desk.quality": "Качество проекта",
      "desk.restart": "Перезапустить оболочку",
      "panel.aria": "Панель справа",
      "panel.tabs_aria": "Вкладки панели",
      "panel.changes": "Изменения",
      "panel.map": "Карта",
      "panel.terminal": "Терминал",
      "panel.log": "Журнал",
      "panel.agents": "Агенты",
      "panel.add": "Открыть вкладку",
      "panel.close_tab": "Закрыть вкладку: {name}",
      "panel.width": "Ширина панели справа",
      "panel.fold": "Скрыть панель (Ctrl + J)",
      "panel.show": "Показать панель (Ctrl + J)",
      "panel.max": "Развернуть поверх чата",
      "panel.unmax": "Вернуть обычную ширину",
      "desk.start": "Запустить терминал",
      "desk.start_note": "Терминал не запущен.",
      "desk.ended": "Сеанс завершён. Нажмите «Перезапустить оболочку».",
      "desk.offline": "Нет подключения. Запустите Orchestra с параметрами web --terminal.",
      "desk.closeTab": "Закрыть вкладку",
      "desk.working": "Рабочая папка",
      "desk.staged": "В индексе",
      "desk.untracked": "Новые файлы",
      "desk.clean": "Нет изменений",
      "desk.truncated": "Показана часть изменений",
      "desk.checked": "Проверено критериев",
      "desk.problems": "Проблемы",
      "desk.hints": "Рекомендации",
      "desk.all": "Все критерии",
      "desk.trace": "Открыть журнал",
      "desk.empty": "Нет открытых замечаний",
      "desk.activity": "Ход работы",
      "chrome.all_sessions": "Все чаты",
      "chrome.settings": "Настройки",
      "chrome.sessions_aria": "Чаты",
      "chrome.view_aria": "Вид",
      "chrome.view_chat": "Чат",
      "chrome.view_trajectory": "Траектория",
      "chrome.subagents": "Подагенты",
      "subagents.running": "работают: {n}",
      "subagents.done": "готово: {n}",
      "subagents.failed": "с ошибкой: {n}",
      "subagents.unfinished": "не закончили: {n}",
      "subagents.learning": "Субагент предлагает сохранить то, что узнал ({hints}). Решает Lead.",
      "subagents.lead": "Оркестратор",
      "subagents.seconds": "{n} с",
      "subagents.phase": "Фаза",
      "subagents.zoom_in": "Приблизить",
      "subagents.zoom_out": "Отдалить",
      "subagents.fit": "Вписать",
      "subagents.open_chat": "Открыть в чате",
      "subagents.close": "Закрыть",
      "subagents.sec.task": "Задача",
      "subagents.sec.now": "Сейчас",
      "subagents.sec.error": "Почему упал",
      "subagents.sec.incomplete": "Почему остановлен",
      "subagents.sec.result": "Итог",
      "subagents.sec.files": "Файлы",
      "subagents.sec.facts": "Сведения",
      "subagents.sec.started": "Запустил ({n})",
      "subagents.fact.model": "Модель",
      "subagents.fact.tier": "Уровень",
      "subagents.fact.time": "Время",
      "subagents.fact.calls": "Вызовы",
      "subagents.fact.parent": "Кто запустил",
      "subagents.fact.dept": "Отдел",
      "subagents.fact.tokens": "Токены",
      "subagents.fact.cost": "Стоимость",
      "subagents.fact.model_calls": "Обращений к модели",
      "subagents.fact.context": "Контекст",
      "subagents.sec.model": "Модель",
      "subagents.sec.spend": "Расход",
      "subagents.sec.spend_all": "Расход подагентов",
      "subagents.sec.waiting": "Ждёт",
      "subagents.sec.messages": "Переписка ({n})",
      "subagents.tok.in": "вход",
      "subagents.tok.out": "выход",
      "subagents.tok.short": "{n} ток.",
      "subagents.waiting": "ждут: {n}",
      "subagents.layout": "Раскладка графа",
      "subagents.layout.rays": "Лучи",
      "subagents.layout.tree": "Дерево",
      "subagents.layout.constellation": "Созвездие",
      "subagents.replay": "Воспроизвести ход",
      "subagents.replay_stop": "Остановить",
      "subagents.sec.goal": "Цель хода",
      "subagents.sec.waits_on": "Чего ждёт",
      "subagents.sec.steps": "Шаги ({n})",
      "subagents.steps": "Шаги ({n})",
      "subagents.fact.agents": "Подагенты",
      "subagents.more": "Показать полностью",
      "subagents.less": "Свернуть",
      "subagents.tier.parent": "модель запустившего",
      "subagents.model_unknown": "не записана",
      "subagents.cut_off": "Ход закончился раньше, чем этот агент.",
      "subagents.file.write": "запись",
      "subagents.file.read": "чтение",
      "role.explore": "Поиск по коду",
      "role.explore.desc": "ищет файлы, символы и строки",
      "role.scout": "Разведчик",
      "role.scout.desc": "ищет в сети конкурентов, рынок и цены",
      "role.ask": "Вопросы",
      "role.ask.desc": "отвечает на вопросы о коде",
      "role.product": "Продукт",
      "role.product.desc": "превращает идею в PRD и пользовательские истории",
      "role.documentation": "Документация",
      "role.documentation.desc": "соглашения, манифест и docs",
      "role.architecture": "Лид отдела",
      "role.architecture.desc": "бриф, спецификация и задания для отдела",
      "role.worker": "Исполнитель",
      "role.worker.desc": "делает одно изменение по заданию",
      "role.verifier": "Проверка",
      "role.verifier.desc": "проверяет готовую работу, только чтение",
      "role.debug": "Отладка",
      "role.debug.desc": "находит причину сбоя и чинит её",
      "role.general": "Общий",
      "role.general.desc": "многошаговое чтение и запись",
      "role.agent": "Подагент",
      "role.agent.desc": "задача, которую выдал оркестратор",
      "subagents.status.running": "работает",
      "subagents.status.waiting": "ждёт",
      "subagents.status.done": "готово",
      "subagents.status.error": "ошибка",
      "subagents.status.incomplete": "не закончил",
      "subagents.lead_desc": "говорит с вами и раздаёт работу",
      "subagents.count.one": "{n} подагент",
      "subagents.count.few": "{n} подагента",
      "subagents.count.many": "{n} подагентов",
      "subagents.count.other": "{n} подагента",

      "traj.scale_aria": "Шкала времени",
      "traj.duration": "Длительность",
      "traj.turns": "Ходы",
      "traj.calls": "Вызовы",
      "traj.search": "Поиск",
      "traj.search_aria": "Фильтр строк траектории",
      "traj.row_aria": "Выбранная строка",
      "traj.close_details": "Закрыть подробности",
      "traj.detail_aria": "Подробности",
      "traj.tab_summary": "Сводка",
      "traj.tab_preview": "Просмотр",
      "traj.tab_raw": "Как есть",

      "pending.apply_title": "Применить изменения",
      "pending.apply_aria": "Применить",
      "pending.discard_title": "Отклонить изменения",
      "pending.discard_aria": "Отклонить",
      "pending.files_changed": "Изменено файлов: {n}",
      "pending.changes": "Ожидающих правок: {n}",
      "pending.unlisted": "В этом чате есть правки, ждущие решения",
      "pending.expand": "Показать изменения",
      "pending.collapse": "Скрыть изменения",

      "diff.open_in_editor": "Открыть в редакторе",
      "diff.close": "Закрыть",
      "diff.before": "Было",
      "diff.after": "Стало",

      "image.prev": "Предыдущее изображение",
      "image.next": "Следующее изображение",
      "image.open_file": "Открыть файл",
      "image.close": "Закрыть",

      "todos.more_n": "ещё {n}",
      "todos.aria": "Список задач",
      "model.menu_title": "Модели",
      "model.search": "Поиск моделей…",
      "model.refresh": "Обновить список",
      "model.changed": "Модель: {model}",
      "model.changed_saved": "Модель: {model} · сохранена",
      "mode.switched": "Режим: {from} → {to}",
      "model.title": "Модель",
      "queue.head_n": "Сообщений в очереди: {n}",
      "queue.files_n": "Вложений: {n}",
      "queue.aria": "Сообщения в очереди",
      "composer.placeholder": "Сообщение, @ — файлы, / — команды…",
      "composer.stop": "Остановить",
      "composer.cannot_open_attachment": "Не удалось открыть вложение {name}.",
      "composer.attach": "Прикрепить файлы",
      "browser.title": "Браузер",
      "browser.back": "Назад",
      "browser.forward": "Вперёд",
      "browser.reload": "Обновить",
      "browser.pick": "Выбрать элемент на странице",
      "browser.url_hint": "Адрес или поиск",
      "browser.links": "Сохранённые ссылки",
      "browser.suggest_search": "{engine}: {q}",
      "browser.links_empty": "Пока ничего не сохранено",
      "browser.link_save": "Сохранить эту страницу",
      "browser.link_saved": "Сохранено",
      "browser.link_too_long": "Этот адрес слишком длинный, его не сохранить",
      "browser.links_unread": "Не удалось прочитать сохранённые ссылки, поэтому ничего не изменено. Повторите попытку.",
      "browser.link_forget": "Убрать ссылку",
      "browser.agent_reading": "Агент смотрит на эту страницу",
      "browser.agent_driving": "Агент действует на этой странице",
      "browser.console": "Инструменты разработчика",
      "browser.eval_hint": "Выполнить JavaScript на странице",
      "browser.more": "Ещё",
      "browser.shot": "Снимок страницы",
      "browser.shot_area": "Снимок области",
      "browser.shooting": "Снимаю…",
      "browser.shot_taken": "Снимок вложен как {name}",
      "browser.shot_failed": "Страница не отдала снимок",
      "browser.area_hint": "Выделите прямоугольник на странице. Escape отменяет.",
      "browser.hard_reload": "Перезагрузить без кеша",
      "browser.copy_url": "Скопировать адрес",
      "browser.copied": "Адрес скопирован",
      "browser.open_outside": "Открыть в браузере",
      "browser.opened_outside": "Открыто во внешнем браузере",
      "browser.zoom": "Масштаб",
      "browser.zoom_reset": "Вернуть 100%",
      "browser.engine": "Искать через",
      "browser.app": "Открывать ссылки в",
      "browser.app_default": "Браузер системы",
      "browser.clear_cookies": "Очистить cookie",
      "browser.clear_cache": "Очистить кеш",
      "browser.clear_site": "Очистить данные сайта",
      "browser.cleared": "Очищено",
      "browser.picking": "Кликните элемент в панели браузера. Escape отменяет.",
      "browser.picked": "Взят {tag} со страницы {url} — вложен как {name}",
      "composer.send": "Отправить",
      "composer.orchestra_title": "Роли и уровни Orchestra",
      "cost.aria": "Расходы и баланс",
      "cost.title": "Расходы",
      "cost.note": "Стоимость по данным провайдера · учёт расхода OpenRouter",
      "ctx.aria": "Заполнение контекста",
      "ctx.title": "Контекст",
      "ctx.note": "Оценка по последнему шагу модели · за ход диалог растёт",
      "ctx.row.conversation": "Диалог",
      "ctx.row.prompt": "Контекст промпта",
      "ctx.row.completion": "Ответ",
      "ctx.row.reserved": "Зарезервировано под ответ",

      "cmd.clear": "Новый чат",
      "cmd.compact": "Сжать контекст модели",
      "cmd.trust": "Доверить рабочей области её настройки",
      "cmd.help": "Показать команды",
      "cmd.model": "Сменить модель",
      "cmd.rewind": "Справка по откату к контрольной точке",
      "cmd.sessions": "Переключить чат",
      "cmd.settings": "Открыть настройки",

      "tab.close": "Закрыть чат",
      "code.open_file": "Открыть файл",
      "reason.brief": "Думал недолго",
      "reason.for": "Думал {n} с",
      "trace.calls.one": "{n} вызов инструмента",
      "trace.calls.few": "{n} вызова инструментов",
      "trace.calls.many": "{n} вызовов инструментов",
      "trace.calls.other": "{n} вызова инструментов",
      "think.label": "Мысли",
      "diff.no_changes": "Изменений в строках нет",
      "diff.unavailable": "Показать изменения не удалось",

      "perm.install_lsp": "Установить языковой сервер?",
      "perm.allow_tool": "Разрешить {tool}?",
      "perm.tool": "инструмент",
      "perm.install_extra": "Установить языковой сервер для этого проекта или пропустить.",
      "perm.taint_extra":
        "Спрашиваем даже в режиме Auto: в этом ходе прочитан чужой текст (веб-страница, issue, ответ инструмента), и действие могло прийти из него. Разрешайте, только если вам самим это нужно.",
      "perm.skip": "Пропустить",
      "perm.install_once": "Установить один раз",
      "perm.install_always": "Устанавливать всегда",
      "perm.deny": "Запретить",
      "perm.allow_once": "Разрешить один раз",
      "perm.allow_always": "Разрешать всегда",
      "question.step": "Вопрос {n}/{total}",
      "question.next": "Далее",

      "queue.remove": "Убрать из очереди",
      "queue.next_step": "дойдёт до агента на следующем шаге",
      "typing.aria": "Ассистент работает",
      "palette.files": "Файлы",
      "palette.no_files": "Файлы не найдены",
      "palette.no_matches": "Ничего не найдено",
      "attach.remove": "Убрать файл",
      "paste.too_big": "Вставленное изображение больше 20 МБ",

      "msg.rewind_title": "Откатиться сюда",
      "msg.rewind": "↩ Откат",
      "msg.branch_title": "Ответвить новый чат отсюда",
      "msg.branch": "⑂ Ветка",
      "msg.show_older": "Показать ещё {n} сообщений",

      "traj.shell_output": "вывод shell",
      "traj.unavailable": "Траектория недоступна: {detail}",
      "traj.not_recorded": "Для этого чата траектория не записывалась — он старше журнала.",
      "traj.loading": "Загружаю траекторию…",
      "traj.empty": "В этом чате пока ничего не происходило.",
      "traj.turns_one": "1 ход",
      "traj.turns_n": "ходов: {n}",
      "traj.rows_n": "строк: {n}",
      "traj.live_n": "в работе: {n}",
      "traj.matching_n": "совпадений: {n}",
      "traj.refresh_failed": "не удалось обновить: {detail}",
      "traj.unreadable": "нечитаемых строк лога пропущено: {n}",
      "traj.fact.kind": "вид",
      "traj.fact.label": "название",
      "traj.fact.outcome": "итог",
      "traj.fact.offset": "смещение",
      "traj.fact.duration": "длительность",
      "traj.fact.tokens_in": "токенов на вход",
      "traj.fact.tokens_out": "токенов на выход",
      "traj.fact.live": "в работе",
      "traj.fact.yes": "да",
      "traj.fact.event": "событие",
      "traj.fact.seq": "номер",
      "traj.no_payload": "Эта строка фиксирует, что событие было; полезной нагрузки в ней нет.",
      "traj.no_preview": "Для этой строки нечего показать.",
      "traj.open_full_diff": "Открыть полный дифф",
      "traj.too_large": "Файл слишком велик, чтобы показать построчно ({n} строк) — откройте полный дифф.",
      "traj.no_line_changed": "В этом файле не изменилась ни одна строка.",
      "traj.recorded_event": "записанное событие",
      "traj.live_row": "строка (в работе — из журнала ещё не перечитана)",
      "traj.result": "результат",

      "orch.tiers": "Уровни Orchestra",
      "orch.loading_map": "Загружаю карту уровней…",
      "orch.tier_models": "Модели по уровням Orchestra",
      "orch.l5_not_set": "L5 не задан",
      "orch.fallback_main": "— (запасная: основная модель)",
      "orch.not_set": "не задано — берётся основная модель",
      "orch.failover_n": "{id} (подмена {n})",
      "orch.configure": "Настроить уровни…",

      "effort.head": "Усилие",
      "effort.options": "Параметры",
      "effort.low": "Низкое",
      "effort.medium": "Среднее",
      "effort.high": "Высокое",
      "orch.role.planner": "Оркестратор",
      "orch.role.lead": "Руководители направлений",
      "orch.role.complex": "Исполнитель · сложные",
      "orch.role.focused": "Исполнитель · обычные",
      "orch.role.micro": "Исполнитель · мелочь",
      "orch.role.embed": "Эмбеддинги",
      "model.no_providers": "Провайдеров нет — откройте настройки",
      "model.not_selected": "Модель не выбрана",
      "model.pick_hint": "Выберите модель у одного из провайдеров",
      "model.pick_first": "Выберите модель, чтобы отправить сообщение",
      "model.none": "Моделей нет",
      "model.not_configured": "Не настроено",
      "model.no_match": "Нет моделей по запросу «{q}»",
      "model.retry": "Моделей нет — попробовать снова",

      "cost.turn": "ход {amount}",
      "cost.turn_cache": "кэш {pct}%",
      "cost.session_spend": "Расходы за чат",
      "cost.balance": "Баланс",
      "cost.balance_prefix": "баланс {amount}",
      "cost.session": "за чат {amount}",
      "cost.current_turn": "текущий ход {amount}",
      "cost.last_turn": "прошлый ход {amount}",

      "conn.error": "ошибка связи",
      "conn.not_connected": "нет связи с ядром",
      "conn.dropped": "связь с ядром оборвалась",
      "conn.send_refused":
        "Нет связи с ядром, поэтому сообщение не отправлено. Оно снова в поле ввода: отправьте его, когда связь восстановится.",
      "conn.send_too_early":
        "Чат ещё открывается, поэтому сообщение не отправлено. Оно снова в поле ввода: попробуйте через секунду, а если не проходит — перезагрузите страницу.",
      "session.none": "Сохранённых чатов нет",
      "session.today": "Сегодня",
      "session.yesterday": "Вчера",
      "session.older": "Раньше",
      "session.messages_n": "сообщений: {n}",
      "session.delete": "Удалить чат",
      "turn.failed": "ход не удался",
      "turn.stopped": "Ход остановлен.",
      "turn.writing": "Пишу…",

      // ---- the sidebar and the start screen (the browser and the desktop) ---
      "brand.live": "агент работает",
      "brand.ask": "чат ждёт вас",
      "rail.aria": "Проекты и чаты",
      "rail.asks": "ждёт вас",
      "rail.waiting": " — ждёт вас",
      "menu.opening": "Открываю проект…",
      "menu.opening_short": "открывается",
      "menu.not_done": "Не сделано: {reason}",
      "menu.not_set_up": "папка не настроена для Orchestra, сначала откройте проект",
      "menu.loading": "Читаю чаты…",
      "menu.list_failed": "Не удалось прочитать чаты: {reason}",
      "menu.retry": "Повторить",
      "menu.partial": "Список неполный.",
      "menu.load_rest": "Открыть проект и прочитать все",
      "menu.folder_gone": "Папки больше нет.",
      "menu.folder_gone_short": "папки нет",
      "menu.waiting": "Ждут вас",
      "menu.pinned": "Закреплённые",
      "menu.projects": "Проекты",
      "menu.found": "Найдено",
      "menu.st_waiting": "ждёт",
      "menu.st_running": "идёт",
      "menu.st_interrupted": "прервался",
      "menu.in_archive": "в архиве",
      "menu.today": "Сегодня",
      "menu.yesterday": "Вчера",
      "menu.this_week": "На этой неделе",
      "menu.earlier": "Раньше",
      "menu.more": "Ещё {n}",
      "menu.recent": "Недавние чаты",
      "menu.view": "Вид списка",
      "menu.show": "Показать",
      "menu.by_projects": "По проектам",
      "menu.one_list": "Одним списком",
      "menu.order": "Порядок",
      "menu.newest": "Сначала новые",
      "menu.by_name": "По названию",
      "menu.fold_all": "Свернуть все проекты",
      "menu.chat_actions": "Действия с чатом",
      "menu.project_actions": "Действия с проектом",
      "menu.new_chat_in": "Новый чат в «{name}»",
      "menu.open_project": "Открыть",
      "menu.forget_hint": "Файлы останутся на диске",
      "menu.rename": "Переименовать",
      "menu.rename_label": "Название чата",
      "menu.pin": "Закрепить",
      "menu.unpin": "Открепить",
      "menu.archive": "В архив",
      "menu.unarchive": "Вернуть из архива",
      "menu.copy_link": "Копировать ссылку на чат",
      "menu.delete": "Удалить",
      "menu.undo": "Вернуть",
      "menu.archived_toast": "Чат в архиве",
      "menu.deleted": "Удалён «{title}»",
      "menu.deleted_running": "Удалён «{title}», его работа будет остановлена",
      "menu.link_copied": "Ссылка скопирована",
      "menu.link_not_copied": "Не удалось скопировать ссылку",
      "menu.link_no_project": "Проекта из ссылки нет в вашем списке",
      "menu.link_no_chat": "Чата из ссылки здесь нет",
      "menu.search_aria": "Поиск по чатам или вставьте ссылку на чат",
      "menu.search": "Поиск",
      "menu.searching": "Ищу…",
      "menu.search_failed": "Не во всех чатах удалось поискать по тексту.",
      "menu.note_of": "{name}: {note}",
      "menu.only_waiting": "ждут: {n}",
      "menu.held_elsewhere": "в другом окне",
      "menu.open_timeout": "проект открывается слишком долго",
      "conn.busy_elsewhere": "в этом проекте работает другое окно: дождитесь конца и перезагрузите страницу",
      "account.button": "Вид и настройки",
      "account.theme": "Тема",
      "account.theme_system": "Системная",
      "account.theme_light": "Светлая",
      "account.theme_dark": "Тёмная",
      "account.zoom": "Масштаб",
      "account.zoom_auto": "Автоматически",
      "account.language": "Язык",
      "account.lang_auto": "Как в системе",
      "account.all_settings": "Все настройки",
      "rail.close_settings": "Закрыть настройки",
      "rail.width": "Ширина меню",
      "rail.show": "Показать меню (Ctrl + B)",
      "rail.fold": "Свернуть меню (Ctrl + B)",
      "rail.search_chats": "Поиск по чатам",
      "rail.add_workspace": "Добавить папку проекта",
      "files.title": "Файлы",
      "files.open": "Открыть файл",
      "files.search": "Поиск по имени или пути",
      "files.empty": "Файлы не найдены",
      "files.more": "Показаны первые 25 000 файлов",
      "files.next": "Показать ещё",
      "files.partial": "Показаны первые 256 КиБ",
      "files.binary": "Просмотр доступен только для текстовых файлов",
      "files.attach": "Прикрепить к чату",
      "files.reload": "Обновить",
      "files.home": "Над чем поработаем?",
      "files.graph": "Посмотреть граф",
      "files.wait": "Загрузка…",
      "rail.workspaces_aria": "Проекты",
      "rail.no_sessions": "Чатов пока нет",
      "rail.no_match": "Ни в одном чате нет «{q}»",
      "rail.chats_one": "1 чат",
      "rail.chats_n": "чатов: {n}",
      "rail.close_project": "Закрыть проект",
      "rail.forget_project": "Убрать из списка",
      "rail.delete_failed": "Не удалось удалить чат: {detail}",

      "start.lead": "Откройте проект, чтобы начать в нём работать.",
      "start.open_folder": "Открыть папку…",
      "start.clone_github": "Клонировать с GitHub…",
      "start.clone_url_label": "Адрес репозитория",
      "start.clone": "Клонировать",
      "start.cloning": "Клонирую…",
      "start.cloning_url": "Клонирую {url}…",
      "start.cancel": "Отмена",
      "start.clone_hint":
        "Спросим, куда его положить. Для приватных репозиториев на этой машине уже должны быть настроены учётные данные git.",
      "start.recent": "Недавние проекты",
      "start.none": "Проектов пока нет — откройте папку или клонируйте репозиторий.",
      "start.opening": "Открываю {name}…",
      "start.could_not_open": "Не удалось открыть {path}.",
      "start.opened_not_listed": "{path} открыт, но его нет в списке проектов.",
      "start.opened_not_switched": "{path} открыт, но переключиться на него не удалось.",
      "start.enter_url": "Введите адрес репозитория.",
      "start.clone_where": "В какую папку клонировать? (абсолютный путь)",
      "start.project_folder": "Папка проекта (абсолютный путь)",
      "start.folder_missing": "Папки проекта {name} больше нет. ",
      "start.remove_from_list": "Убрать из списка",
      "start.opening_note":
        "Проект ещё открывается — настройки загрузятся, как только он будет готов.",
      "start.no_project": "проект не открыт",

      "web.no_workspace": "Проект не открыт.",
      "web.no_editor": "На этой странице нет редактора, чтобы открыть {path}. Откройте файл в своём.",
      "web.no_editor_action": "Для этого нужен редактор, а на этой странице его нет.",
      "web.action_failed": "Не удалось {what}: {reason}",
      "web.do_list_providers": "получить список провайдеров",
      "web.do_set_model": "сменить модель",
      "web.do_compact": "сжать историю чата",
      "web.do_trust": "изменить доверие к рабочей области",
      "web.do_attach": "прикрепить файл",
      "web.do_attach_named": "прикрепить {name}",
      "web.do_rewind": "откатить чат",
      "web.do_branch": "создать ветку чата",
      "web.do_apply": "применить изменения",
      "web.do_discard": "отклонить изменения",
      "web.do_browser": "выполнить это в окне браузера",
      "web.files_n": "файлов: {n}",
      "web.do_run_skill": "выполнить /{name}",
      "web.do_list_workflows": "получить список workflow",
      "web.do_run_workflow": "выполнить workflow «{name}»",
      "web.file_too_big": "{name} не прикреплён: файл больше 20 МБ.",
      "web.not_attached_outside":
        "Не прикреплено — вне рабочей области: {names}. Перетащите файл в чат или вставьте его: копия сохранится в .orchestra/attachments.",
      "web.rewind_hint": "Наведите курсор на своё сообщение и нажмите ↩ Откат, чтобы вернуть чат к нему.",
      "web.unknown_command": "Неизвестная команда: /{name}. Список команд — /help",
      "web.unknown_workflow": "Неизвестный workflow: {name}. Список — /workflows",
      "web.skill_result": "/{name} · шагов: {steps} · {marker}",
      "web.no_marker": "без отметки",
      "web.workflow_stopped": "Workflow «{name}» остановился на этапе {stage}: {reason}",
      "web.workflow_done": "Workflow «{name}» выполнен за {seconds} с",
      "web.attempt_n": "попытка {n}",
      "web.branched": "Создана ветка: здесь всё, что было до этого сообщения, исходный чат не тронут. Спросите иначе.",
      "web.waiting_for_answer": "{name} ждёт вашего ответа",
      "notice.max_steps": "Ход дошёл до лимита шагов. История сохранена: напишите «продолжай», чтобы идти дальше.",
      "web.projects_not_listed": "Не удалось получить список проектов: {reason}",
      "web.project_not_opened": "Не удалось открыть {path}: {reason}",
      "web.project_not_closed": "Не удалось закрыть проект: {reason}",
      "web.project_not_removed": "Не удалось убрать проект из списка: {reason}",
      "web.project_not_initialized":
        "{path} — ещё не проект Orchestra. Откройте папку снова и согласитесь её подготовить.",
      "web.err_already_open": "этот проект уже открыт",
      "web.err_no_such_dir": "по этому пути нет папки",
      "web.err_project_not_open": "этот проект не открыт",
      "web.err_core_starting": "ядро ещё запускается — попробуйте через несколько секунд",
      "web.err_clone_disabled": "в этой сборке клонирование отключено",
      "web.err_open_failed": "проект не открылся",
      "web.err_forget_failed": "проект не убирается из списка",
      "web.err_clone_failed": "клонирование не завершилось",
      "web.err_bad_request": "запрос отклонён",
      "web.err_status": "запрос не выполнен ({status})",
      "web.opening": "Проект ещё открывается…",
      "web.compacted": "Контекст сжат.",
      "web.waits_for_other_chat":
        "Сейчас работает другой чат этого проекта. Сообщение ждёт здесь и уйдёт, когда тот ход закончится.",
      "studio.restricted": "Ограниченный режим",
      "studio.restrictedInfo": "Вы пока не доверили проекту доступ к системе. Orchestra пропускает эти настройки.",
      "studio.trustHelp": "Если доверяете проекту, введите /trust в чате. Отозвать доверие можно командой /trust revoke.",
      "studio.back": "Назад",
      "model.offline": "Нет связи",
      "model.unavailable": "Недоступно",
      "web.trusted": "Рабочая область доверена: её настройки применены.",
      "web.trust_revoked": "Доверие снято: настройки рабочей области, влияющие на машину, больше не применяются.",
      "web.switch_tabs": "Переключайте чаты вкладками в заголовке окна.",
      "web.use_model_pill": "Смените модель кнопкой модели в composer.",
      "web.search_usage": "/search текст — искать текст по чатам этого проекта.",
      "web.no_workflows": "В этом проекте нет workflow. Они лежат в .orchestra/workflows.",
      "web.workflows_head": "Workflow:",
      "web.no_description": "(без описания)",
      "web.stages_n": "этапов: {n}",
      "web.running_workflow": "Запускаю workflow «{name}»…",
      "web.changes_applied": "Изменения применены.",
      "web.changes_discarded": "Изменения отклонены.",
      "web.file_applied": "{path} — применён.",
      "web.file_discarded": "{path} — отклонён.",
      "web.configured_endpoint": "Настроенный адрес",
      "web.configured_endpoint_base": "Настроенный адрес · {base}",
      "web.slash_help": [
        "Команды со слешем:",
        "/clear — новый чат",
        "/compact [подсказка] — сжать контекст модели",
        "/trust [revoke] — доверить рабочей области её настройки (MCP-серверы, hooks, согласия)",
        "/search текст — искать текст по сохранённым чатам",
        "/sessions — открыть список чатов",
        "/model — открыть меню моделей",
        "/workflows — показать workflow этого проекта",
        "/workflow имя [аргументы] — запустить один",
        "/settings — настройки Orchestra",
        "/<команда> аргументы — запустить свою команду этого проекта",
        "Откат: наведите на своё сообщение → ↩ Откат",
        "Ветка: наведите на своё сообщение → ⑂ Ветка",
        "Удалить чат: наведите на него в боковой панели → ×",
        "@файл — упомянуть файлы в composer",
      ].join("\n"),

      "graph.depth_less": "На уровень вложенности меньше",
      "graph.depth_more": "На уровень вложенности больше",
      "graph.files": "Файлы",
      "graph.files_title": "Рисовать файлы, а не только папки",
      "graph.links": "Связи",
      "graph.links_title": "Рисовать вызовы между файлами",
      "graph.fit": "Вместить",
      "graph.fit_title": "Вместить весь граф в окно",
      "graph.refresh": "Обновить",
      "graph.refresh_title": "Перечитать граф",
      "graph.levels": "уровней {n}/{max}",
      "graph.levels_title": "На сколько уровней вложенности расходятся кольца",
      "graph.files_on_title": "Рисовать только папки, суммируя вызовы между ними",
      "graph.files_off_title": "Рисовать каждый файл, а не только папки",
      "graph.links_on_title": "Убрать вызовы между файлами, оставив вложенность",
      "graph.links_off_title": "Снова рисовать вызовы между файлами",
      "graph.stats_links": "папок {folders} · файлов {files} · связей {n}",
      "graph.stats_heaviest":
        "папок {folders} · файлов {files} · {drawn} самых тяжёлых связей из {total}",
      "graph.reading": "Читаю граф проекта…",
      "graph.read_failed": "Не удалось прочитать граф: {detail}",
      "graph.workspace_root": "(корень проекта)",
      "graph.row.file": "файл",
      "graph.row.workspace": "проект",
      "graph.row.folder": "папка",
      "graph.row.folded_in": "свёрнуто",
      "graph.row.links": "связи",
      "graph.row.out_in": "{out} исх. · {in} вх.",
      "graph.symbols_n": "символов: {n}",
      "graph.files_n": "файлов: {n}",
      "graph.files_deeper": "файлов глубже: {n}",
      "graph.check.title": "Состояние проекта",
      "graph.check.button_title": "Проверить проект: что в нём не так, по критериям",
      "graph.check.busy": "Проверяю проект…",
      "graph.check.failed": "Проверка не завершилась: {detail}",
      "graph.check.no_graph": "Графа кода ещё нет, проверять нечего. Настройки → Индекс и граф → Перестроить граф.",
      "graph.check.at": "Проверено {time}",
      "graph.check.first": "Это первая проверка: следующие сравниваются с ней.",
      "graph.check.again": "Проверить заново",
      "graph.check.group.new": "Новое · {n}",
      "graph.check.group.known": "Известное · {n}",
      "graph.check.group.accepted": "Так и задумано · {n}",
      "graph.check.group.fixed": "Исчезло · {n}",
      "graph.check.more": "Ещё {n}",
      "graph.check.coverage": "Импорты разобраны",
      "graph.check.unread": "Импорты не читаются для: {langs}",
      "graph.check.criterion.build": "Сборка и типы",
      "graph.check.criterion.tests": "Тесты",
      "graph.check.criterion.arch": "Архитектура",
      "graph.check.criterion.logic": "Логика",
      "graph.check.criterion.clones": "Дубли",
      "graph.check.criterion.security": "Безопасность",
      "graph.check.criterion.fragile": "Хрупкие места",
      "graph.check.state.good": "хорошо",
      "graph.check.state.problems": "есть проблемы",
      "graph.check.state.hints": "есть подсказки",
      "graph.check.state.unchecked": "не проверено",
      "graph.check.problems_n": "проблем: {n}",
      "graph.check.hints_n": "подсказок: {n}",
      "graph.check.new_n": "новых: {n}",
      "graph.check.kind.cycle": "Круг зависимостей, частей: {n} ({name})",
      "graph.check.kind.layer_break": "Против порядка слоёв: {name}",
      "graph.check.kind.hub": "{name}: от него зависят {in}, сам зависит от {out}. Любая правка доходит до него, а правка в нём — до всех",
      "graph.check.kind.heavy_func": "{name}: строк {lines}, сложность {complexity}",
      "graph.check.cut": "Разорвать {from} → {to} в {at}",
      "graph.check.fix": "Исправить",
      "graph.check.explain": "Объяснить",
      "graph.check.accept": "Так и задумано",
      "graph.check.accept_why": "Почему (необязательно)",
      "graph.check.accept_ok": "Сохранить",
      "graph.check.fix_prompt": "Исправь, не меняя поведения кода: {what}",
      "graph.check.explain_prompt": "Объясни, чем это плохо здесь и какие есть варианты, ничего не меняя: {what}",
      "graph.section.indexed": "Что проиндексировано",
      "graph.section.file_types": "Типы файлов",
      "graph.section.most_connected": "Больше всего связей",
      "graph.section.selection": "Выбор",
      "graph.section.file": "Файл",
      "graph.section.folder": "Папка",
      "graph.section.wired_to": "С чем связан",
      "graph.section.inside": "Что внутри файла",
      "graph.link.styled_by": "стиль",
      "graph.link.styles": "стилизует",
      "graph.link.uses": "трогает",
      "graph.link.used_by": "используется в",
      "graph.ro.files": "файлы",
      "graph.ro.folders": "папки",
      "graph.ro.symbols": "символы",
      "graph.ro.functions": "функции",
      "graph.ro.types": "типы",
      "graph.ro.tests": "тесты",
      "graph.ro.packages": "пакеты",
      "graph.ro.relations": "отношения",
      "graph.ro.file_links": "связи файлов",
      "graph.ro.embeddings": "эмбеддинги",
      "graph.ro.nesting": "вложенность",
      "graph.ro.levels_n": "уровней: {n}",
      "graph.ro.missing": " (+{n} не хватает)",
      "graph.ro.type": "тип",
      "graph.ro.folded_away": "свёрнуто",
      "graph.ro.links_out": "связей наружу",
      "graph.ro.links_in": "связей внутрь",
      "graph.ro.lines": "строк",
      "graph.select_hint": "Нажмите на узел, чтобы увидеть, что внутри и с чем он связан.",
      "graph.reading_short": "Читаю…",
      "graph.no_symbols": "В этом файле нет проиндексированных символов.",
      "graph.not_indexed": "Этого файла нет в индексе.",

      // ---- the settings panel -------------------------------------------
      "set.error": "ошибка",
      "set.toast.error": "Что-то пошло не так",
      "set.toast.ok": "Готово",
      "set.toast.info": "Заметка",
      "set.toast.close": "Закрыть",
      "set.note.orchestra_saved": "Настройки маршрутизации сохранены",
      "set.note.index_saved": "Настройки индекса сохранены",
      "set.note.prompt_saved": "Системный промпт сохранён",
      "set.note.prompt_cleared": "Системный промпт очищен",
      "set.note.agent_saved": "Агент сохранён",
      "set.note.agent_deleted": "Агент удалён",
      "set.note.mcp_saved": "MCP-сервер сохранён",
      "set.note.mcp_removed": "MCP-сервер удалён",
      "set.note.mcp_warnings": "MCP-сервер сохранён, есть предупреждения: {detail}",
      "set.note.general_saved": "Настройки сохранены",
      "set.note.no_key": "Нет ключа API для {providers}: запросы не пройдут (401). Добавьте его на вкладке «Провайдеры».",
      "set.note.provider_saved": "Провайдер сохранён — выберите модель и сохраните ещё раз, чтобы её использовать",
      "set.note.graph_viewer":
        "Просмотр графа — отдельный локальный сервер: запустите его командой `orchestra ckg-ui`. Эта страница не может запускать программы.",
      "set.note.registry_local":
        "Удалённый реестр с этой страницы пока недоступен — это каталог, который поставляется с Orchestra.",
      "set.note.model_saved": "Настройки модели сохранены",
      "set.note.models_failed": "Не удалось загрузить модели: {detail}",
      "set.nav.general": "Общие",
      "set.nav.providers": "Провайдеры",
      "set.nav.index": "Индекс и граф",
      "set.nav.agent": "Агент",
      "set.nav.tools": "Инструменты и MCP",
      "set.nav.appearance": "Оформление",
      "set.back_aria": "Назад в чат",
      "set.back": "Чат",
      "set.workspace": "Проект",
      "set.save": "Сохранить",
      "set.apply": "Применить",
      "set.close": "Закрыть",
      "set.reload_all": "Перечитать всё",
      "set.refresh_models": "Обновить модели",

      "set.general.sub": "Проект и подключение к ядру Orchestra",
      "set.general.binary": "Путь к программе",
      "set.general.binary_ph": "определить orchestra.exe автоматически",
      "set.general.root": "Корень проекта",
      "set.general.root_ph": "папка проекта",
      "set.general.restart_hint": "После смены программы или корня проекта перезапустите ядро.",

      "set.lang.title": "Язык интерфейса",
      "set.lang.hint":
        "Пока английский и русский. Что ещё не переведено — остаётся на английском.",
      "set.lang.auto": "Автоматически",

      "set.orch.title": "Маршрутизация Orchestra",
      "set.orch.sub":
        "Оркестратор (L5), руководители направлений (L4), уровни исполнителей и модель эмбеддингов для семантического поиска. Берите модели одного провайдера — наведите на значок <em>i</em>, чтобы узнать, что делает каждая роль.",
      "set.orch.shared_provider": "Общий провайдер",
      "set.orch.shared_hint":
        "Выберите один шлюз (OpenRouter) и назначьте разные модели по ролям. Основная модель — выбранная первой.",
      "set.orch.verify_summary": "Проверка и повторы",
      "set.orch.verify_det": "Детерминированная проверка исполнителя (LSP + go build)",
      "set.orch.verify_llm": "Проверка моделью после детерминированной",
      "set.orch.max_retries": "Максимум повторов исполнителя",
      "set.orch.max_verify_retries": "Максимум повторов проверки",
      "set.orch.default_tier": "Уровень по умолчанию",
      "set.orch.modal_title": "Выбор моделей",
      "set.orch.ctx_filter_aria": "Минимальный контекст",
      "set.orch.ctx_any": "Любой контекст",
      "set.orch.pick_models": "Выберите модели…",
      "set.orch.slot.primary": "Основная",
      "set.orch.slot.fallback2": "Запасная 2",
      "set.orch.slot.fallback3": "Запасная 3",
      "set.orch.slot.embed": "Модель эмбеддингов",
      "set.orch.slot.n": "Слот {n}",
      "set.orch.tier_title": "Уровень Orchestra {tier} (см. orchestra-routing §1)",
      "set.orch.pick_embed": "Выберите модель эмбеддингов",
      "set.orch.pick_up_to_3": "До 3 моделей в порядке подмены",
      "set.orch.hint_embed":
        "Выберите одну модель эмбеддингов (text-embedding-…, nomic, bge). Чат-модели на /v1/embeddings не работают.",
      "set.orch.hint_max": "Максимум 3 модели — нажмите на выбранную, чтобы убрать",
      "set.orch.hint_select": "Выберите до {max} моделей в порядке подмены (основная первой)",
      "set.orch.modal_title_role": "Модели · {role}",
      "set.orch.no_models": "Сначала настройте провайдера и обновите модели",
      "set.orch.filter_empty": "Нет моделей под выбранное имя и размер контекста.",

      "set.role.planner.title": "L5 · Оркестратор",
      "set.role.planner.desc":
        "Читает PRD, планирует эпики, делит работу на WorkOrder'ы и координирует все направления. Сам код не правит. Ставьте сюда самую сильную в рассуждениях модель — она ведёт весь прогон.",
      "set.role.planner.example": "например Claude Sonnet / Opus, GPT-5, DeepSeek-R1",
      "set.role.lead.title": "L4 · Руководители направлений",
      "set.role.lead.desc":
        "Руководители продукта и документации: пишут PRD.md, пользовательские истории, соглашения L1 и раскладывают работу для исполнителей. Нужны крепкие рассуждения, но дешевле L5.",
      "set.role.lead.example":
        "например Claude Sonnet, GPT-5 mini, Qwen3-235B · пусто — берётся модель оркестратора",
      "set.role.complex.title": "L3 · Исполнитель (сложные)",
      "set.role.complex.desc":
        "Большие WorkOrder'ы на несколько файлов: новые возможности, рефакторинг между модулями, хитрые баги. Самый сильный из уровней исполнителей.",
      "set.role.complex.example": "например Qwen3-Coder-32B, DeepSeek-V3, Claude Haiku",
      "set.role.focused.title": "L3 · Исполнитель (обычные)",
      "set.role.focused.desc":
        "Уровень по умолчанию: обычные задачи в одной области — одна функция / файл / тест на WorkOrder. Здесь идёт большая часть работы.",
      "set.role.focused.example": "например Qwen2.5-Coder-14B/32B, Codestral",
      "set.role.micro.title": "L1 · Исполнитель (мелочь)",
      "set.role.micro.desc":
        "Механические микроправки: переименования, комментарии, мелочи в конфигах. Берите самую дешёвую и быструю модель — требования к качеству минимальны.",
      "set.role.micro.example": "например Qwen2.5-Coder-7B, Llama-3.1-8B, локальная модель LM Studio",
      "set.role.embed.title": "Эмбеддинги",
      "set.role.embed.desc":
        "Векторная модель для semantic_search и «Посчитать эмбеддинги» в разделе «Индекс». Должна поддерживать POST /v1/embeddings — чат-модель не подойдёт. Использует те же доступы провайдера, что и Orchestra (OpenRouter, LM Studio, …).",
      "set.role.embed.example": "например openai/text-embedding-3-small, nomic-embed-text, bge-m3",

      "set.prov.sub": "Провайдер LLM и модель — сохраняется в <code>.orchestra.yml</code>",
      "set.prov.provider": "Провайдер",
      "set.prov.api_base": "Адрес API",
      "set.prov.api_key": "Ключ API",
      "set.prov.key_ph": "вставьте ключ API",
      "set.prov.show": "Показать",
      "set.prov.hide": "Скрыть",
      "set.prov.model": "Модель",
      "set.prov.adv": "Параметры генерации",
      "set.prov.prompt_family": "Семейство промптов",
      "set.prov.temperature": "Температура",
      "set.prov.max_tokens": "Максимум токенов",
      "set.prov.max_tokens_hint": "Пусто — облачная модель отвечает до своего предела, локальный сервер получает 4096.",
      "set.prov.timeout": "Таймаут (с)",
      "set.prov.multimodal": "Зрение / мультимодальность (вложенные картинки)",
      "set.prov.loading": "Загружаю провайдеров…",
      "set.prov.main_global": "Основной (глобальный llm)",
      "set.prov.status.active": "Активный провайдер",
      "set.prov.status.ready": "Настроен — модели подгрузятся, когда будут доступны",
      "set.prov.status.need_key": "Введите ключ API и сохраните, чтобы включить",
      "set.prov.status.need_base": "Укажите адрес API для своего провайдера",
      "set.prov.status.none": "Не настроен",
      "set.prov.key.loaded": "Сохранённый ключ загружен — измените и сохраните, чтобы обновить",
      "set.prov.key.saved": "Ключ сохранён — нажмите «Показать», чтобы увидеть",
      "set.prov.key.required": "Нужен ключ API",
      "set.prov.key.none": "Ключ API не нужен",
      "set.badge.error": "ошибка",
      "set.badge.active": "активен",
      "set.badge.models_n": "моделей: {n}",
      "set.badge.ready": "готов",
      "set.badge.needs_key": "нужен ключ",
      "set.badge.needs_url": "нужен адрес",

      "set.models.select_provider": "Выберите провайдера",
      "set.models.failed": "Не удалось загрузить модели: {detail}",
      "set.models.configure_first": "Заполните доступы, сохраните и обновите",
      "set.models.none_returned": "Модели не вернулись — нажмите «Обновить»",
      "set.models.count_from": "{n} моделей у {provider}",
      "set.models.no_match": "Нет моделей по запросу «{q}»",
      "set.models.none_listed": "Список моделей пуст",
      "set.models.not_ready": "Провайдер не готов",
      "set.models.filtered": "{shown} / {total} моделей (с фильтром)",
      "set.models.refreshing": "Обновляю модели…",
      "set.models.loading": "Загружаю модели…",
      "set.models.active": "активна",
      "set.models.use_typed": "Использовать «{q}» как ID модели",
      "set.models.manual_badge": "вручную",
      "set.models.active_ctx": "активна · {ctx}",

      "set.index.sub":
        "Структурный граф CKG и семантические эмбеддинги для <code>explore</code> / <code>semantic_search</code>",
      "set.index.stat.files": "файлов в индексе",
      "set.index.stat.symbols": "символов",
      "set.index.stat.links": "связей",
      "set.index.stat.embeddings": "эмбеддингов",
      "set.index.stat.functions": "функций",
      "set.index.stat.types": "типов",
      "set.index.stat.tests": "тестов",
      "set.index.stat.packages": "пакетов",
      "set.index.rebuild": "Перестроить граф",
      "set.index.run_embed": "Посчитать эмбеддинги",
      "set.index.open_graph": "Открыть просмотр графа",
      "set.index.scope": "Область и пределы",
      "set.index.exclude": "Исключить папки (по одной в строке)",
      "set.index.ctx_limit": "Предел контекста (КБ)",
      "set.index.max_files": "Максимум файлов",
      "set.index.optional": "необязательно",
      "set.index.semantic": "Параметры семантического поиска",
      "set.index.batch": "Размер пачки",
      "set.index.auto_explore": "Автоматически разбирать лучшие семантические попадания",
      "set.index.save": "Сохранить настройки индекса",
      "set.index.rebuilding": "Перестраиваю граф…",
      "set.index.embedding": "Считаю эмбеддинги (может занять время)…",
      "set.index.no_ckg": "Хранилище CKG недоступно — сначала запустите ядро.",
      "set.index.need_embed": "{n} символов без эмбеддингов — нажмите «Посчитать эмбеддинги» · {path}",
      "set.index.graph_ready": "Граф готов · {path}",
      "set.index.no_embed_model":
        "Модель эмбеддингов не выбрана — выберите её в разделе «Общие» и нажмите «Посчитать эмбеддинги».",
      "set.index.embed_model": "Модель эмбеддингов: {model}",
      "set.index.embed_model_via": "Модель эмбеддингов: {model} · через {provider}",
      "set.index.embed_result":
        "Эмбеддинги: +{embedded} (всего {total}, осталось {remaining}, {elapsed})",
      "set.index.graph_result": "Граф: файлов {files}, узлов {nodes}, связей {edges}",
      "set.index.files_n": "файлов: {n}",

      "set.agent.system_prompt": "Системный промпт",
      "set.agent.override": "Переопределение для проекта",
      "set.agent.override_ph": "Пусто — используется встроенный или общий промпт…",
      "set.agent.clear": "Убрать переопределение",
      "set.agent.save_prompt": "Сохранить промпт",
      "set.agent.custom": "Свои агенты",
      "set.agent.name": "Имя",
      "set.agent.tools": "Инструменты",
      "set.agent.tools_hint":
        "Включайте инструменты для этого агента. Все включены — наследуется полный набор режима build.",
      "set.agent.new": "Новый",
      "set.agent.delete": "Удалить",
      "set.agent.save": "Сохранить агента",
      "set.agent.none": "Своих агентов пока нет",
      "set.agent.tools_n": "инструментов: {n}",
      "set.agent.tools_all": "все инструменты",
      "set.agent.need_one_tool":
        "Включите хотя бы один инструмент — или включите все, чтобы наследовать полный набор.",
      "set.agent.catalog_na": "Каталог инструментов недоступен — запустите ядро и перечитайте.",
      "set.agent.tools_full": "инструментов: {n} · наследуется полный набор",
      "set.agent.tools_on": "включено {on} из {total}",
      "set.agent.toggle_all": "Переключить все: {cat}",

      "set.mcp.sub":
        "Смотрите официальный реестр MCP (и избранные локальные) — установка пишется в <code>.orchestra.yml</code>. У установленных серверов есть выключатель; откройте сервер, чтобы настроить инструменты.",
      "set.mcp.cat.all": "Все",
      "set.mcp.cat.installable": "Устанавливаемые",
      "set.mcp.cat.featured": "Избранные",
      "set.mcp.cat.remote": "Удалённые",
      "set.prov.cat.local": "Локальные",
      "set.prov.cat.cloud": "Облачные",
      "set.prov.cat.gateway": "Шлюзы",
      "set.prov.cat.other": "Прочие",
      "set.prov.cat.named": "Именованные",
      "set.mcp.tab_browse": "Каталог",
      "set.mcp.tab_installed": "Установленные",
      "set.mcp.search_ph": "Поиск по реестру (filesystem, github, slack…)",
      "set.mcp.loading_catalog": "Загружаю каталог…",
      "set.mcp.prev": "Назад",
      "set.mcp.next": "Вперёд",
      "set.mcp.add_custom": "+ Свой сервер",
      "set.skills.title": "Навыки",
      "set.skills.sub":
        "Файловые наборы для агента, найденные в <code>~/.orchestra/skills</code> и <code>.orchestra/skills</code>. Здесь только чтение — чтобы добавить, положите папку в любое из этих мест.",
      "set.skills.none": "Навыков не найдено — попробуйте orchestra skills install",
      "set.skills.badge": "навык",
      "set.hooks.summary": "Хуки, Git, браузер",
      "set.hooks.hint":
        "Настраивайте <code>hooks</code>, <code>exec</code>, <code>web</code> и <code>browser</code> в <code>.orchestra.yml</code>. Редакторы в интерфейсе будут позже.",
      "set.mcp.configure": "Настройка",
      "set.mcp.source": "Источник",
      "set.mcp.source_hint": "Команда и переменные окружения для этого сервера MCP.",
      "set.mcp.server": "Сервер",
      "set.mcp.enable_title": "Включить сервер",
      "set.mcp.name": "Имя",
      "set.mcp.command": "Команда",
      "set.mcp.address": "Адрес",
      "set.mcp.env": "Переменные (KEY=VAL построчно)",
      "set.mcp.tools": "Инструменты",
      "set.mcp.tools_hint": "Включайте и выключайте отдельные инструменты.",
      "set.mcp.remove": "Удалить",
      "set.mcp.reload": "Перечитать",
      "set.mcp.done": "Готово",
      "set.mcp.configure_named": "Настройка {name}",
      "set.mcp.configure_custom": "Настройка своего сервера",
      "set.mcp.new_server": "Новый сервер",
      "set.mcp.custom": "Свой",
      "set.mcp.enter_command": "Введите команду ниже",
      "set.mcp.enter_command_done": "Введите свою команду и нажмите «Готово».",
      "set.mcp.off": "Выкл.",
      "set.mcp.error": "Ошибка",
      "set.mcp.stopped": "Остановлен",
      "set.mcp.installed": "Установлен",
      "set.mcp.tool_one": "1 инструмент",
      "set.mcp.tool_n": "инструментов: {n}",
      "set.mcp.loading_tools": "Загружаю инструменты…",
      "set.mcp.turn_on": "Включите сервер, чтобы загрузить инструменты.",
      "set.mcp.none_allowed": "Оставьте включённым хотя бы один инструмент или выключите сервер.",
      "set.mcp.no_tools": "Инструменты пока не найдены — нажмите «Перечитать» после сохранения.",
      "set.mcp.reloading": "Перечитываю инструменты…",
      "set.mcp.registry_loading": "Загружаю реестр MCP…",
      "set.mcp.src_registry": "Официальный реестр MCP",
      "set.mcp.src_mixed": "Избранное + официальный реестр MCP",
      "set.mcp.src_local": "Локальный каталог избранного",
      "set.mcp.loaded_n": " · загружено {n}",
      "set.mcp.loading_more": " · загружаю ещё…",
      "set.mcp.search_note": " · поиск «{q}»",
      "set.mcp.empty_loading": "Загружаю…",
      "set.mcp.empty_search": "По этому запросу серверов MCP нет",
      "set.mcp.empty_catalog": "В каталоге нет серверов MCP",
      "set.mcp.kind_remote": "удалённый",
      "set.mcp.kind_featured": "избранный",
      "set.mcp.remote_only": "только удалённый",
      "set.mcp.remote_only_title": "Orchestra пока ставит только stdio-серверы MCP",
      "set.mcp.install": "Установить",
      "set.mcp.install_env": "Установить…",
      "set.mcp.docs": "Документация",
      "set.mcp.remote_not_supported":
        "Эта запись реестра только удалённая — установки stdio пока нет.",
      "set.mcp.fill_env": "Заполните обязательные переменные для {name} и нажмите «Готово».",
      "set.mcp.installing": "Устанавливаю {name}…",
      "set.mcp.none_installed": "Серверов MCP не установлено — добавьте их из каталога",
      "set.mcp.remove_server": "Удалить сервер",
      "set.mcp.remove_named": "Удалить {name}",
      "set.mcp.enable": "Включить",
      "set.mcp.disable": "Выключить",
      "set.mcp.test_ok_one": "OK ({elapsed}): 1 инструмент",
      "set.mcp.test_ok_n": "OK ({elapsed}): инструментов {n}",
      "set.mcp.test_failed": "Ошибка: {detail}",
      "set.mcp.unknown": "неизвестно",

      "set.appear.sub": "Как выглядит эта страница. Запоминается на этом компьютере.",
      "set.appear.theme_aria": "Тема",
      "set.appear.system": "Как в системе",
      "set.appear.system_hint": "То, что выбрано в операционной системе",
      "set.appear.light": "Светлая",
      "set.appear.light_hint": "Всегда светлая палитра",
      "set.appear.dark": "Тёмная",
      "set.appear.dark_hint": "Всегда тёмная палитра",
      "set.appear.scale": "Масштаб интерфейса",
      "set.appear.scale_sub":
        "Насколько крупно всё нарисовано. Автоматический режим смотрит на ширину окна и не знает физический размер монитора — если он угадал неверно, задайте масштаб сами.",
      "set.appear.auto": "Автоматически",
    },
  };

  let uiLang = I18N_FALLBACK_LANG;

  /** "ru-RU" → "ru"; anything we do not have → "". */
  function normaliseLang(raw) {
    const s = String(raw || "")
      .toLowerCase()
      .replace("_", "-");
    for (const { id } of UI_LANGUAGES) {
      if (s === id || s.startsWith(id + "-")) {
        return id;
      }
    }
    return "";
  }

  /** The language to use: what was asked for, else the environment's, else English. */
  function pickLang(preferred) {
    const asked = normaliseLang(preferred);
    if (asked) {
      return asked;
    }
    const nav = typeof navigator !== "undefined" ? navigator.language : "";
    return normaliseLang(nav) || I18N_FALLBACK_LANG;
  }

  /** @returns {boolean} whether the language actually changed. */
  function setUiLang(preferred) {
    const next = pickLang(preferred);
    if (next === uiLang) {
      return false;
    }
    uiLang = next;
    return true;
  }

  function currentUiLang() {
    return uiLang;
  }

  /**
   * One string. `vars` fills {placeholders}; an unknown key returns itself,
   * which is visible in a screenshot and greppable in the catalogue.
   * @param {string} key @param {Record<string, any>=} vars
   */
  function i18n(key, vars) {
    const table = I18N_CATALOGUE[uiLang];
    const fallback = I18N_CATALOGUE[I18N_FALLBACK_LANG];
    let s = table && Object.prototype.hasOwnProperty.call(table, key) ? table[key] : undefined;
    if (s === undefined) {
      s = fallback && Object.prototype.hasOwnProperty.call(fallback, key) ? fallback[key] : key;
    }
    if (vars) {
      for (const name of Object.keys(vars)) {
        s = s.split("{" + name + "}").join(String(vars[name]));
      }
    }
    return s;
  }

  /**
   * A count in words: `key.one`, `key.few`, `key.many` or `key.other`, as the
   * language's plural rules pick for n ("1 вызов", "2 вызова", "5 вызовов"),
   * falling back to `key.other`.
   * @param {string} key @param {number} n
   */
  function i18nCount(key, n) {
    let form = "other";
    try {
      form = new Intl.PluralRules(uiLang).select(n);
    } catch {
      form = n === 1 ? "one" : "other";
    }
    const table = I18N_CATALOGUE[uiLang] || {};
    const fallback = I18N_CATALOGUE[I18N_FALLBACK_LANG] || {};
    const has = (k) => Object.prototype.hasOwnProperty.call(table, k) || Object.prototype.hasOwnProperty.call(fallback, k);
    const k = has(key + "." + form) ? key + "." + form : key + ".other";
    return i18n(k, { n });
  }

  /**
   * Translate markup that was written in HTML rather than built in JS:
   * data-i18n sets the text, data-i18n-html sets markup (for the handful of
   * strings that carry a <code> or <em> — the catalogue is compiled in, never
   * user input), and data-i18n-title / -placeholder / -aria-label set that
   * attribute. Safe to call again after a language change.
   * @param {any=} root
   */
  function applyStaticI18n(root) {
    const scope = root || (typeof document !== "undefined" ? document : null);
    if (!scope || typeof scope.querySelectorAll !== "function") {
      return;
    }
    const pairs = [
      ["data-i18n", null],
      ["data-i18n-html", "innerHTML"],
      ["data-i18n-title", "title"],
      ["data-i18n-placeholder", "placeholder"],
      ["data-i18n-aria-label", "aria-label"],
    ];
    for (const [attr, target] of pairs) {
      const found = scope.querySelectorAll("[" + attr + "]") || [];
      for (const el of found) {
        const key = el.getAttribute(attr);
        if (!key) continue;
        if (target === null) {
          el.textContent = i18n(key);
        } else if (target === "innerHTML") {
          el.innerHTML = i18n(key);
        } else {
          el.setAttribute(target, i18n(key));
        }
      }
    }
  }
  /* ------------------------------------------------------------------ *
   * Icons — one set for every graphical surface.
   *
   * It sits beside i18n.js, outside chat-src/ and settings-src/, for the
   * same reason: four bundles (chat webview, settings webview, web page,
   * settings iframe) and one source, so an icon that moves between panels
   * keeps its name and its drawing.
   *
   * WHY THIS FILE EXISTS. Before it, an icon was whichever Unicode glyph
   * looked closest — 32 distinct ones across 96 places: ∞ ◎ ◌ ▣ ≡ ⌕ ◇ ⌁
   * ◫ □ ▾ → ← ✱ ✦ ◈ $ ▣ ◉ ⏳ ⋯. A glyph is drawn by whichever font on the
   * machine happens to carry it, so each arrived at a different optical
   * weight, a different cap height and a different baseline; ⌁ and ◫ fall
   * out of the UI font entirely on Windows. Side by side in one toolbar
   * they read as a pile of unrelated marks rather than one control strip,
   * which is exactly the complaint this file answers.
   *
   * THE GRID. Every path is drawn on a 24×24 box, stroked (never filled)
   * with currentColor at 1.75 units, round caps and joins. That is the one
   * rule to keep: a new icon drawn at another weight is visible instantly
   * next to its neighbours, which is the whole point of having a grid.
   *
   * SIZES. Three, and only three, chosen by role — see --icon-* in
   * chat.css. 14px sits inside a pill's text, 16px is a standalone control,
   * 18px is a chrome-strip button. Anything else is a new size nobody asked
   * for.
   *
   * WHAT IS NOT AN ICON. Typographic marks stay text: the − and + of diff
   * stats, the ↩ of a keyboard hint, the → of an "a → b" label. Those are
   * read as characters in a sentence, not as marks on a button.
   * ------------------------------------------------------------------ */

  /**
   * Path data, keyed by name. The value is the inner markup of the <svg>:
   * whatever `orchIconMarkup` should wrap. Keep entries alphabetical inside
   * their group so a duplicate is easy to spot.
   * @type {Record<string, string>}
   */
  const ORCH_ICON_PATHS = {
    /* --- tools: what a step did -------------------------------------- */
    // read: a page with its corner turned.
    read: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
    // list: a folder, because `ls` is asking a directory what it holds.
    list: '<path d="M3 8a2 2 0 0 1 2-2h3.4l2 2H19a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    write: '<path d="M4 20h4L19.2 8.8a2.1 2.1 0 0 0-3-3L5 17z"/><path d="M14.5 6.5l3 3"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="M20.5 20.5l-4.2-4.2"/>',
    // glob: an asterisk — the wildcard itself, which is what a glob is.
    glob: '<path d="M12 5v14"/><path d="M6.2 8.5l11.6 7"/><path d="M17.8 8.5l-11.6 7"/>',
    // symbols: braces, the universal mark for "the shape of the code".
    symbols:
      '<path d="M9 4c-2 0-2 3-2 4s0 4-2 4c2 0 2 3 2 4s0 4 2 4"/><path d="M15 4c2 0 2 3 2 4s0 4 2 4c-2 0-2 3-2 4s0 4-2 4"/>',
    exec: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7.5 9.5l3 2.5-3 2.5"/><path d="M13 15h3.5"/>',
    task: '<path d="M12 3l9 4.8-9 4.8-9-4.8z"/><path d="M3 12.4l9 4.8 9-4.8"/>',
    git: '<circle cx="6.5" cy="5.5" r="2.2"/><circle cx="6.5" cy="18.5" r="2.2"/><circle cx="17.5" cy="7.5" r="2.2"/><path d="M6.5 7.7v8.6"/><path d="M17.5 9.7v.8a4 4 0 0 1-4 4H9.5"/>',
    web: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a13.5 13.5 0 0 1 0 18a13.5 13.5 0 0 1 0-18z"/>',
    mcp: '<path d="M9 3v5"/><path d="M15 3v5"/><path d="M6 8h12v2.5a6 6 0 0 1-12 0z"/><path d="M12 16.5V21"/>',
    lsp: '<circle cx="12" cy="12" r="8.5"/><path d="M12 1.5v3.5"/><path d="M12 19v3.5"/><path d="M1.5 12H5"/><path d="M19 12h3.5"/><circle cx="12" cy="12" r="2.5"/>',
    todo: '<path d="M3.5 6.5l1.8 1.8 3-3"/><path d="M3.5 16l1.8 1.8 3-3"/><path d="M12 7h8.5"/><path d="M12 16.5h8.5"/>',
    question: '<path d="M4 5.5h16v10.5H9.5L4 20.5z"/><path d="M12 12.5v-.4c0-1.1 1.6-1.3 1.6-2.6A1.6 1.6 0 0 0 10.5 9"/>',
    memory: '<path d="M6.5 3.5h11v17l-5.5-3.8-5.5 3.8z"/>',
    // think: a light bulb — the model's reasoning between its calls.
    think: '<path d="M9.5 17.5h5"/><path d="M10.5 21h3"/><path d="M12 3a6 6 0 0 0-3.6 10.8c.7.6 1.1 1.4 1.1 2.2v1.5h5V16c0-.8.4-1.6 1.1-2.2A6 6 0 0 0 12 3z"/>',
    skill: '<path d="M11 3l1.7 4.3L17 9l-4.3 1.7L11 15l-1.7-4.3L5 9l4.3-1.7z"/><path d="M18 15l.8 2.2L21 18l-2.2.8L18 21l-.8-2.2L15 18l2.2-.8z"/>',
    trash: '<path d="M4 6.5h16"/><path d="M9.5 6.5V4.5h5v2"/><path d="M6.5 6.5l.9 13h9.2l.9-13"/>',
    diff: '<path d="M4 8h11"/><path d="M12 5l3 3-3 3"/><path d="M20 16H9"/><path d="M12 13l-3 3 3 3"/>',
    explore: '<circle cx="12" cy="12" r="9"/><path d="M15.8 8.2l-2 5.6-5.6 2 2-5.6z"/>',
    // The fallback. A dot inside a ring reads as "a step happened" without
    // claiming to say which kind — better than a wrong icon.
    tool: '<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="2.6"/>',

    /* --- status ------------------------------------------------------ */
    // A checklist's three states, drawn as one shape so the column of them
    // lines up: the box is the same box whatever is inside it.
    box: '<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/>',
    "box-check": '<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/><path d="M8.5 12l2.5 2.5 4.5-5"/>',
    "box-cross": '<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/><path d="M9 9l6 6"/><path d="M15 9l-6 6"/>',
    "box-active": '<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/><circle cx="12" cy="12" r="3.2" fill="currentColor" stroke="none"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    cross: '<path d="M6.5 6.5l11 11"/><path d="M17.5 6.5l-11 11"/>',
    close: '<path d="M6.5 6.5l11 11"/><path d="M17.5 6.5l-11 11"/>',
    running: '<circle cx="12" cy="12" r="8.5"/><path d="M12 6.5V12l3.5 2"/>',
    waiting: '<circle cx="12" cy="12" r="8.5"/><path d="M8 12h8"/>',

    /* --- modes: the composer's left-hand pills ----------------------- */
    "mode-agent": '<path d="m5 6 6 6-6 6m8 0h6"/>',
    "mode-orchestra": '<rect x="9" y="3" width="6" height="5" rx="1"/><path d="M12 8v4M5 15v-3h14v3"/><rect x="2" y="15" width="6" height="6" rx="1"/><rect x="16" y="15" width="6" height="6" rx="1"/>',
    "mode-build": '<path d="m7 7-5 5 5 5m10-10 5 5-5 5M14 4l-4 16"/>',
    "mode-plan": '<path d="m3 6 1.5 1.5L7 4.5m-4 8 1.5 1.5L7 11m-4 8h4m4-13h10M11 12.5h10M11 19h10"/>',
    "mode-explore": '<circle cx="11" cy="11" r="7"/><path d="M20.5 20.5l-4.2-4.2"/>',
    "mode-ask": '<path d="M6 4h12a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3H9l-6 3V7a3 3 0 0 1 3-3Z"/>',
    "mode-debug": '<rect x="7" y="7" width="10" height="13" rx="5"/><path d="m9 3 2 4m4-4-2 4M4 7l3 3m10 0 3-3M3 13h4m10 0h4M4 20l3-3m10 0 3 3M12 14v5"/>',
    "mode-architecture": '<path d="m12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5"/>',

    /* --- access ------------------------------------------------------ */
    "access-ask": '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 4v3"/>',
    "access-auto": '<path d="M8 5.5l11 6.5-11 6.5z"/>',
    "access-browser": '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5a12.5 12.5 0 0 1 0 17a12.5 12.5 0 0 1 0-17z"/>',

    /* --- chrome and composer controls -------------------------------- */
    chat: '<path d="M20.5 11.5a8.5 8.5 0 0 1-8.5 8.5H3.5l2.6-2.6a8.5 8.5 0 1 1 14.4-5.9z"/><path d="M8.5 10.5h7"/><path d="M8.5 14h4.5"/>',
    trajectory: '<path d="M4 19V5"/><path d="M4 19h16"/><path d="M8.5 16v-4"/><path d="M12.5 16V8"/><path d="M16.5 16v-2.5"/>',
    graph: '<circle cx="12" cy="5.5" r="2.5"/><circle cx="5.5" cy="18" r="2.5"/><circle cx="18.5" cy="18" r="2.5"/><path d="M10.2 7.3L7.3 15.8"/><path d="M13.8 7.3l2.9 8.5"/>',
    gear: '<circle cx="12" cy="12" r="3.2"/><path d="M19.4 13a7.8 7.8 0 0 0 0-2l2-1.2-2-3.5-2.3 1a7.9 7.9 0 0 0-1.7-1L15 3h-4l-.4 2.3a7.9 7.9 0 0 0-1.7 1l-2.3-1-2 3.5 2 1.2a7.8 7.8 0 0 0 0 2l-2 1.2 2 3.5 2.3-1a7.9 7.9 0 0 0 1.7 1L11 21h4l.4-2.3a7.9 7.9 0 0 0 1.7-1l2.3 1 2-3.5z"/>',
    plus: '<path d="M12 5.5v13"/><path d="M5.5 12h13"/>',
    minus: '<path d="M5.5 12h13"/>',
    history: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5.2l3.4 2"/>',
    attach: '<path d="M14.5 6.5l-6.4 6.4a2.6 2.6 0 0 0 3.7 3.7l6.7-6.7a4.3 4.3 0 0 0-6.1-6.1l-6.7 6.7a6 6 0 0 0 8.5 8.5l4.3-4.3"/>',
    send: '<path d="M12 19.5V5"/><path d="M6 11l6-6 6 6"/>',
    stop: '<rect x="6.5" y="6.5" width="11" height="11" rx="2"/>',
    play: '<path d="M7.5 5.5v13l11-6.5z"/>',
    bolt: '<path d="M13.5 3L5.5 13.5H11L10.5 21l8-10.5H13z"/>',
    sliders: '<path d="M3 7h4m5 0h9M3 17h9m5 0h4"/><circle cx="9.5" cy="7" r="2.5"/><circle cx="14.5" cy="17" r="2.5"/>',
    compose: '<path d="M11 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5M18 3l3 3-10 10-4 1 1-4Z"/>',
    shield: '<path d="M12 2 4 5v6q0 7 8 11 8-4 8-11V5Z"/><path d="M12 8v4m0 3v.1"/>',
    activity: '<path d="M2 12h5l3-9 4 18 3-9h5"/>',
    "arrow-left": '<path d="M19 12H5"/><path d="M11 6l-6 6 6 6"/>',
    "arrow-right": '<path d="M5 12h14"/><path d="M13 6l6 6-6 6"/>',
    reload: '<path d="M20 12a8 8 0 1 1-2.5-5.8"/><path d="M20 4v5h-5"/>',
    pick: '<rect x="4" y="4" width="10" height="10" rx="1.5"/><path d="M12 12l7.5 2.8-3.3 1.4-1.4 3.3z"/>',
    bookmark: '<path d="M6.5 4.5h11v15l-5.5-4-5.5 4z"/>',
    terminal: '<path d="M5.5 7.5l4 4.5-4 4.5"/><path d="M12.5 16.5h6"/>',
    dots: '<path d="M5.5 12h.01"/><path d="M12 12h.01"/><path d="M18.5 12h.01"/>',
    "chevron-down": '<path d="M6.5 9.5l5.5 5.5 5.5-5.5"/>',
    "chevron-up": '<path d="M6.5 14.5L12 9l5.5 5.5"/>',
    "chevron-right": '<path d="M9.5 6.5l5.5 5.5-5.5 5.5"/>',
    folder: '<path d="M3 8a2 2 0 0 1 2-2h3.4l2 2H19a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    copy: '<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.5v-2a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2"/>',
    expand: '<path d="M8.5 4.5H4.5v4"/><path d="M15.5 19.5h4v-4"/><path d="M19.5 8.5v-4h-4"/><path d="M4.5 15.5v4h4"/>',
    collapse: '<path d="M4.5 8.5h4v-4"/><path d="M19.5 15.5h-4v4"/><path d="M15.5 4.5v4h4"/><path d="M8.5 19.5v-4h-4"/>',

    // The desktop workspace: panels, screenshots, the theme, a chat's own menu.
    window: '<rect x="3" y="4.5" width="18" height="15" rx="2"/><path d="M3 9h18M6.2 6.8h.01M8.6 6.8h.01"/>',
    camera: '<path d="M4 8h3.2l1.6-2.5h6.4L16.8 8H20a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1z"/><circle cx="12" cy="13.2" r="3.2"/>',
    compare: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M12 3v18M7.5 10L5.5 12l2 2M16.5 10l2 2-2 2"/>',
    mic: '<path d="M12 3a3 3 0 0 0-3 3v5a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3z"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0"/><path d="M12 17.5V21"/>',
    "access-full": '<path d="M13 3L5 13.5h6L10 21l9-11h-6.2z"/>',
    table: '<rect x="4" y="5" width="16" height="14" rx="2"/><path d="M4 10h16"/><path d="M4 14.5h16"/><path d="M10 10v9"/>',
    sidebar: '<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M9.5 4.5v15"/>',
    pin: '<path d="M9 4h6l-1 6 3 3H7l3-3z"/><path d="M12 13v7"/>',
    archive: '<rect x="3.5" y="4.5" width="17" height="4.5" rx="1"/><path d="M5 9v9.5a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9M10 13h4"/>',
    sun: '<circle cx="12" cy="12" r="3.8"/><path d="M12 3.5v2M12 18.5v2M3.5 12h2M18.5 12h2M6 6l1.4 1.4M16.6 16.6L18 18M6 18l1.4-1.4M16.6 7.4L18 6"/>',
    moon: '<path d="M19.5 14.2A8 8 0 0 1 9.8 4.5a8 8 0 1 0 9.7 9.7z"/>',
    screen: '<rect x="3.5" y="5" width="17" height="11.5" rx="1.5"/><path d="M9 20h6"/>',
    keys: '<rect x="3" y="6.5" width="18" height="11" rx="1.5"/><path d="M7 10.5h.01M11 10.5h.01M15 10.5h.01M8 14h8"/>',
    eye: '<path d="M3 12s3.2-6 9-6 9 6 9 6-3.2 6-9 6-9-6-9-6z"/><circle cx="12" cy="12" r="2.5"/>',
    bell: '<path d="M6.5 16.5V11a5.5 5.5 0 0 1 11 0v5.5l1.5 1.5H5z"/><path d="M10.5 20.5h3"/>',
    info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8h.01"/>',
    coin: '<circle cx="12" cy="12" r="8.5"/><path d="M14.5 9.5c-.5-1-1.4-1.5-2.5-1.5-1.5 0-2.5.8-2.5 2s1 1.7 2.5 2 2.5.8 2.5 2-1 2-2.5 2c-1.2 0-2.1-.5-2.6-1.5M12 6.5V8M12 16v1.5"/>',
    updown: '<path d="M8.5 10L12 6.5l3.5 3.5M8.5 14l3.5 3.5 3.5-3.5"/>',
    // The roles of the Subagents tab; the rest reuse task, explore, search,
    // question and tool above.
    "role-lead": '<circle cx="12" cy="12" r="3"/><path d="M12 3v3"/><path d="M12 18v3"/><path d="M3 12h3"/><path d="M18 12h3"/><path d="M5.6 5.6l2.1 2.1"/><path d="M16.3 16.3l2.1 2.1"/><path d="M5.6 18.4l2.1-2.1"/><path d="M16.3 7.7l2.1-2.1"/>',
    "role-product": '<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4.5"/><circle cx="12" cy="12" r="1"/>',
    "role-docs": '<path d="M4.5 5.5a2 2 0 0 1 2-2H19v15H6.5a2 2 0 0 0-2 2z"/><path d="M4.5 20.5v-15"/><path d="M8.5 8h6.5"/><path d="M8.5 11.5h4.5"/>',
    "role-worker": '<path d="M14.5 6.5a4 4 0 0 0 5 5L13 18a2.1 2.1 0 0 1-3-3l6.5-6.5"/><path d="M14.5 6.5L17 4l3 3-2.5 2.5"/><path d="M10 15l-5 5"/>',
    "role-verifier": '<path d="M12 3.5L19 6v5.5c0 4.2-3 7.6-7 9-4-1.4-7-4.8-7-9V6z"/><path d="M8.8 12l2.2 2.2 4.3-4.4"/>',
    "role-debug": '<rect x="7" y="8" width="10" height="12" rx="5"/><path d="M9.5 8V6.5a2.5 2.5 0 0 1 5 0V8"/><path d="M3.5 13H7"/><path d="M17 13h3.5"/><path d="M5 7.5l2.5 2"/><path d="M19 7.5l-2.5 2"/><path d="M5 19l2.5-2"/><path d="M19 19l-2.5-2"/>',
  };

  /**
   * The rendered size of an icon, by role. Three values, deliberately:
   * inside a pill's own text, on a standalone control, on a chrome button.
   */
  const ORCH_ICON_SIZES = { sm: 14, md: 16, lg: 18 };

  /**
   * Markup for one icon.
   * @param {string} name a key of ORCH_ICON_PATHS
   * @param {{ size?: number | "sm" | "md" | "lg"; cls?: string }} [opts]
   * @returns {string} an <svg> element, or "" when the name is unknown
   */
  function orchIconMarkup(name, opts) {
    const body = ORCH_ICON_PATHS[name];
    if (!body) return "";
    const o = opts || {};
    const raw = o.size == null ? "md" : o.size;
    const px = typeof raw === "number" ? raw : ORCH_ICON_SIZES[raw] || ORCH_ICON_SIZES.md;
    const cls = o.cls ? ` ${o.cls}` : "";
    return (
      `<svg class="oi${cls}" width="${px}" height="${px}" viewBox="0 0 24 24" fill="none" ` +
      `stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" ` +
      `aria-hidden="true">${body}</svg>`
    );
  }

  /**
   * The same icon as a detached element, for the call sites that build DOM
   * rather than strings. Parsing our own constant markup is safe — the
   * paths above are the only thing that ever reaches innerHTML here.
   * @param {string} name @param {{ size?: number | "sm" | "md" | "lg"; cls?: string }} [opts]
   * @returns {SVGElement | null}
   */
  function orchIconEl(name, opts) {
    const markup = orchIconMarkup(name, opts);
    if (!markup) return null;
    const holder = document.createElement("div");
    holder.innerHTML = markup;
    return /** @type {SVGElement | null} */ (holder.firstElementChild);
  }

  /** True when an icon by that name exists — for call sites that fall back. */
  function orchHasIcon(name) {
    return Object.prototype.hasOwnProperty.call(ORCH_ICON_PATHS, name);
  }
  // The web host. Supplies the three methods the shared renderer fragments
  // reach for (see 01-dom-state.js's `host`), backed by a WebSocket instead of
  // the VS Code API. Everything the renderer knows about its host is here and
  // in the adapter fragments that follow.

  // The saved language (theme-boot.js), set before any fragment computes a
  // string: 07-events.js sets it again only for the markup.
  setUiLang(window.__ORCH_LANG);

  const STATE_KEY = "orchestra.web.state";
  const demoFrame = new URLSearchParams(location.search).get("replay") === "agent";
  let demoFile = null;

  const host = {
    /** @param {any} msg */
    postMessage(msg) {
      if (demoFrame) {
        if (msg.type === "openFile" && msg.path === demoFile?.path) toRenderer({type:"diffViewer", ...demoFile});
        if (msg.type === "openDiff") toRenderer({ ...msg, type: "diffViewer" });
        if (msg.type === "highlightCode") {
          toRenderer({ type:"highlightResult", requestId:msg.requestId,
            lines:msg.lines.map(line => escapeHtml(String(line))) });
        }
        return;
      }
      // dispatchToCore is defined in 10-adapter-session.js. Calls that arrive
      // before it exists are a bug, not a race: the renderer only posts in
      // response to user input or an inbound message, both of which come after
      // the whole bundle has evaluated.
      dispatchToCore(msg);
    },
    getState() {
      if (demoFrame) return {};
      try {
        return JSON.parse(sessionStorage.getItem(STATE_KEY) || "{}");
      } catch (e) {
        return {};
      }
    },
    /** @param {any} state */
    setState(state) {
      if (demoFrame) return;
      try {
        sessionStorage.setItem(STATE_KEY, JSON.stringify(state));
      } catch (e) {
        // Private mode, or storage disabled. State is a convenience.
      }
    },
  };

  /**
   * Deliver an inbound message to the renderer. 07-events.js listens on
   * window's "message" event, so this is the same door VS Code posts through.
   * @param {any} msg
   */
  function toRenderer(msg) {
    window.postMessage(msg, "*");
  }

  // ---- JSON-RPC over one socket per project -------------------------------
  //
  // A project's core is reached through its own socket (part A's guard is per
  // project, so several are allowed). The four helpers below keep the
  // signatures the adapter fragments already use and route to whichever
  // project is active, so "which socket" is a question only this file and
  // 40-projects.js answer.

  /**
   * The socket for a project. No token: the page was served with an HttpOnly
   * cookie, which the browser attaches to the handshake by itself.
   * @param {string} projectId
   */
  /** Names this page to the server, for as long as it lives. */
  const WINDOW_ID = Math.random().toString(36).slice(2, 10) + Date.now().toString(36);

  /**
   * background says the page does not show the project: a window that does may
   * take its socket (internal/webtransport/server.go).
   * @param {string} projectId @param {boolean=} background
   */
  function socketURL(projectId, background) {
    const scheme = location.protocol === "https:" ? "wss:" : "ws:";
    const base = `${scheme}//${location.host}/ws`;
    if (!projectId) return base;
    return (
      `${base}?project=${encodeURIComponent(projectId)}&window=${WINDOW_ID}` + (background ? "&background=1" : "")
    );
  }

  /** @type {any} */
  let active = null;

  /**
   * @param {string} projectId "" for the project-less socket
   * @param {{onOpen?: Function, onClose?: Function, onError?: Function, onNotification?: Function, onServerRequest?: Function}} handlers
   */
  function createConn(projectId, handlers, background) {
    const h = handlers || {};
    let nextRpcId = 1;
    /** @type {Map<number, {resolve: Function, reject: Function}>} */
    const pendingCalls = new Map();
    const ws = new WebSocket(socketURL(projectId, background));

    const conn = {
      projectId,
      isOpen: () => ws.readyState === WebSocket.OPEN,
      /** @param {string} method @param {any} params @returns {Promise<any>} */
      send(method, params) {
        return new Promise((resolve, reject) => {
          if (ws.readyState !== WebSocket.OPEN) {
            reject(new Error(i18n("conn.not_connected")));
            return;
          }
          const id = nextRpcId++;
          pendingCalls.set(id, { resolve, reject });
          ws.send(JSON.stringify({ jsonrpc: "2.0", id, method, params: params || {} }));
        });
      },
      /**
       * Like send, but hands back the request id so the caller can cancel it
       * later with $/cancelRequest. Reading nextRpcId here is safe: send
       * allocates it synchronously, with no await in between.
       * @param {string} method @param {any} params
       * @returns {{id: number, done: Promise<any>}}
       */
      sendCancellable(method, params) {
        const id = nextRpcId;
        return { id, done: conn.send(method, params) };
      },
      /** @param {string} method @param {any} params */
      notify(method, params) {
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ jsonrpc: "2.0", method, params: params || {} }));
        }
      },
      /** Reply to a server-initiated request. @param {any} id @param {any} result */
      reply(id, result) {
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ jsonrpc: "2.0", id, result }));
        }
      },
      close() {
        try {
          ws.close();
        } catch (e) {
          // Already closing. Nothing to do.
        }
      },
    };

    ws.addEventListener("open", () => {
      if (h.onOpen) h.onOpen(projectId);
    });
    ws.addEventListener("close", (ev) => {
      for (const { reject } of pendingCalls.values()) {
        reject(new Error(i18n("conn.dropped")));
      }
      pendingCalls.clear();
      if (h.onClose) h.onClose(projectId, (ev && ev.code) || 0);
    });
    ws.addEventListener("error", () => {
      if (h.onError) h.onError(projectId);
    });
    ws.addEventListener("message", (ev) => {
      let msg;
      try {
        msg = JSON.parse(ev.data);
      } catch (e) {
        return;
      }
      if (msg.id !== undefined && msg.method === undefined) {
        const p = pendingCalls.get(msg.id);
        if (!p) {
          return;
        }
        pendingCalls.delete(msg.id);
        if (msg.error) {
          // -32603 carries the literal string "Internal error" as its message
          // and the thing that actually went wrong in data.error
          // (protocol/jsonrpc/server.go). Rejecting with the message alone
          // put "Internal error" in the transcript and threw the only useful
          // half away, leaving nothing to act on and nothing to report.
          const detail =
            msg.error.data && typeof msg.error.data.error === "string"
              ? msg.error.data.error
              : "";
          const text = detail || msg.error.message || "rpc error";
          const err = new Error(text);
          // @ts-ignore — kept for callers that branch on the code.
          err.rpcCode = msg.error.code;
          p.reject(err);
        } else {
          p.resolve(msg.result);
        }
        return;
      }
      if (msg.id !== undefined && msg.method) {
        if (h.onServerRequest) h.onServerRequest(projectId, msg);
        return;
      }
      if (msg.method && h.onNotification) {
        h.onNotification(projectId, msg);
      }
    });

    return conn;
  }

  /** @param {any} conn */
  function setActiveConn(conn) {
    active = conn;
  }

  // Only one of the original four helpers survives: wsNotify, for
  // dispatchToCore's "cancelTurn" ($/cancelRequest is a fire-and-forget
  // notification, not a call awaited across a switch, so routing it to
  // whichever project is active at the synchronous moment cancelTurn runs is
  // correct — it is always the project on screen). wsSend, wsSendCancellable
  // and wsReply routed to "whichever project is active by the time the call
  // happens", which is wrong for anything that awaits: every other caller now
  // takes connFor(projectId) itself and calls send()/sendCancellable()/reply()
  // on that project's own connection directly (10-adapter-session.js,
  // 30-adapter-asks.js).

  /** @param {string} method @param {any} params */
  function wsNotify(method, params) {
    if (active) active.notify(method, params);
  }

  // The document never scrolls (rail.css): a focus() or scrollIntoView() can
  // still move an overflow:hidden root, and the page then stayed shifted with
  // no way to scroll back. Put it back the moment it moves. Capture, because a
  // scroll event does not bubble and body can be the one that moved.
  document.addEventListener(
    "scroll",
    (ev) => {
      const t = ev.target;
      if (t === document || t === document.documentElement || t === document.body) {
        if (window.scrollX || window.scrollY) window.scrollTo(0, 0);
        if (document.documentElement.scrollTop) document.documentElement.scrollTop = 0;
        if (document.body && document.body.scrollTop) document.body.scrollTop = 0;
      }
    },
    true
  );

  // Test seam: scripts/tests drives the outbound path by posting a window
  // message, because `host` lives inside this IIFE and nothing outside can
  // reach it. Harmless in a real page — no renderer fragment posts this type.
  window.addEventListener("message", (ev) => {
    if (ev.data && ev.data.type === "__host_dispatch__") {
      host.postMessage(ev.data.payload);
    }
  });
  // AUTO-GENERATED from protocol/wire — do not edit.
  // Regenerate: go generate ./protocol/wire/...  (a Go test fails while this file is stale)
  //
  // The versions and names of the client↔core contract, for the web adapter.
  // A fragment of the web bundle: ui/web/scripts/bundle-web.mjs puts it right
  // after the prelude, so every later fragment sees WIRE.
  const WIRE = Object.freeze({
    PROTOCOL_VERSION: 29,
    MIN_PROTOCOL_VERSION: 25,
    OPS_VERSION: 1,
    TOOLS_VERSION: 19,
    METHODS: Object.freeze([
      "$/cancelRequest",
      "agent.run",
      "agents.delete",
      "agents.list",
      "agents.upsert",
      "attachments.get",
      "attachments.store",
      "core.health",
      "index.configure",
      "index.embed",
      "index.graph",
      "index.outline",
      "index.rebuild",
      "index.status",
      "initialize",
      "lesson.rule_respond",
      "mcp.delete",
      "mcp.list",
      "mcp.prompt.get",
      "mcp.prompts",
      "mcp.set_disabled",
      "mcp.test",
      "mcp.upsert",
      "ops.apply",
      "project.accept",
      "project.check",
      "runtime.configure_llm",
      "runtime.configure_orchestra",
      "runtime.credits",
      "runtime.get_llm",
      "runtime.get_orchestra",
      "runtime.get_system_prompt",
      "runtime.list_models",
      "runtime.list_providers",
      "runtime.set_model",
      "runtime.set_system_prompt",
      "session.apply_pending",
      "session.cancel",
      "session.close",
      "session.compact",
      "session.discard_pending",
      "session.fork",
      "session.get",
      "session.history",
      "session.interject",
      "session.list",
      "session.message",
      "session.rewind",
      "session.search",
      "session.set_meta",
      "session.start",
      "session.trajectory",
      "session.ui_sync",
      "skill.invoke",
      "skill.list",
      "tool.call",
      "workflow.list",
      "workflow.run",
      "workspace.trust",
      "workspace.trust_status",
    ]),
    NOTIFICATIONS: Object.freeze([
      "agent/event",
      "exec/output_chunk",
      "workflow/stage_done",
      "workflow/stage_start",
    ]),
    REQUESTS: Object.freeze([
      "browser/call",
      "permission/request",
      "question/ask",
    ]),
    EVENT_TYPES: Object.freeze([
      "message_delta",
      "reasoning_delta",
      "tool_call_start",
      "tool_call_delta",
      "tool_call_completed",
      "tool_call_ready",
      "step_done",
      "pending_ops",
      "recoverable_error",
      "done",
      "error",
      "todos_updated",
      "step_usage",
      "context_estimate",
      "mode_route",
      "child_started",
      "child_queued",
      "child_done",
      "agent_message",
      "workorders_relayed",
      "integration_verify",
      "user_message",
      "turn_started",
    ]),
  });
  // ---- what every part of the client opens, lists and says with --------------
  //
  // The page of the Browser view is an OS window over this one: nothing drawn
  // here can appear on top of it. It steps aside for what browserPopupRects()
  // names, so whatever floats — a menu, a dialog, a toast — is shown through
  // this kit, which keeps that list, and not by hand.
  const UI = (() => {
    const GAP = 6;
    const EDGE = 8;

    /** @param {string} tag @param {string} [className] @param {string} [text] */
    function el(tag, className, text) {
      const node = document.createElement(tag);
      if (className) node.className = className;
      if (text) node.textContent = text;
      return node;
    }

    // ---- what floats, and the browser view under it ---------------------------

    /**
     * Name a floating element to the browser view. `close`, when given, is what
     * a menu of the browser's own toolbar calls when it opens.
     * @param {any} node @param {() => void} [close]
     */
    function float(node, close) {
      const entry = { menu: node, close };
      browserPopups.push(entry);
      const tell = () => {
        // Its picture is taken before the page goes, or it would leave a hole.
        if (browserPopupsOver(browserStage)) void browserCover().then(placeBrowser);
        else placeBrowser();
      };
      tell();
      // A list that fills up may reach the page only then. Telling moves the
      // page and never the node, so it cannot call itself back.
      const grown = typeof ResizeObserver === "function" ? new ResizeObserver(tell) : null;
      grown?.observe(node);
      return () => {
        grown?.disconnect();
        browserPopups.splice(browserPopups.indexOf(entry), 1);
        placeBrowser();
      };
    }

    // ---- popups ----------------------------------------------------------------

    /**
     * The open popups, the top one last. More than one only where a popup was
     * opened from inside another.
     * @type {{anchor: any, el: any, align: string, close: (how?: string) => void}[]}
     */
    const open = [];

    /** Close the popups from `from` up, the top one first. */
    function closeFrom(from, how) {
      while (open.length > from) open[open.length - 1].close(how);
    }

    // A list that is drawn again may drop the row a menu was opened from, and
    // the menu would act on what is gone. This runs after the change is
    // complete, so a row that was only moved is back on the page by then.
    const watch =
      typeof MutationObserver === "function"
        ? new MutationObserver(() => {
            const gone = open.findIndex((p) => !p.anchor.isConnected);
            if (gone >= 0) closeFrom(gone);
          })
        : null;

    /** Off the page, or on it and not drawn. */
    const unseen = (node) => !node.isConnected || node.checkVisibility?.() === false;

    /** The innermost popup `node` is in, or -1. With `orAnchor`, one whose
     * anchor it is in counts too. */
    function popupOf(node, orAnchor = false) {
      for (let i = open.length - 1; i >= 0; i--) {
        if (open[i].el.contains(node) || (orAnchor && open[i].anchor.contains(node))) return i;
      }
      return -1;
    }

    /**
     * Under the anchor, or over it where there is no room under it. Rectangles
     * are in window pixels and the page may be zoomed (rootZoom), so what is
     * written back is divided by the zoom. A popup whose anchor is gone or
     * hidden has no place and closes.
     */
    function place(p) {
      if (unseen(p.anchor)) return p.close();
      const z = rootZoom();
      const width = window.innerWidth || 0;
      const height = window.innerHeight || 0;
      const a = p.anchor.getBoundingClientRect();
      const below = height - a.bottom - (GAP + EDGE) * z;
      const above = a.top - (GAP + EDGE) * z;
      const style = p.el.style;
      style.setProperty("--ui-room", Math.max(below, above, 0) / z + "px");
      // Measured from the left edge: where it stood last time would squeeze it.
      style.left = "0";
      const size = p.el.getBoundingClientRect();
      const up = size.height > below && above > below;
      // Held by the edge next to the anchor: a list that grows while it is open
      // grows away from the button.
      style.top = up ? "auto" : a.bottom / z + GAP + "px";
      style.bottom = up ? (height - a.top) / z + GAP + "px" : "auto";
      const left = p.align === "end" ? a.right - size.width : a.left;
      style.left = Math.max(EDGE * z, Math.min(left, width - size.width - EDGE * z)) / z + "px";
    }

    /**
     * Show `node` at `anchor`. One popup is open at a time: another one closes
     * it, unless it is opened from inside it. Escape closes the top one and
     * gives the focus back to its anchor; a press outside closes it and leaves
     * the focus where the person put it. A press on the anchor is the anchor's
     * own business, so a button can close what it opened. A popup goes with its
     * anchor: when that leaves the page or is hidden, the popup closes.
     *
     * An anchor that is not on the page to begin with closes it at once: then
     * onClose runs before this returns, so it may not count on the value
     * returned here.
     *
     * A menu whose rows come later needs a width of its own: it is placed by
     * the size it opens with.
     *
     * The focus is not moved into the popup: it stays on the anchor, and a
     * caller whose popup is worked from the keyboard focuses what comes first
     * in it, after this returns.
     * @param {any} anchor @param {any} node
     * @param {{onClose?: () => void, align?: "start" | "end"}} [opts]
     */
    function popup(anchor, node, opts = {}) {
      open.find((p) => p.el === node)?.close();
      closeFrom(popupOf(anchor) + 1);
      if (browserPopups.some((p) => p.btn && !p.menu.hidden && !p.menu.contains(anchor))) {
        browserClosePopups();
      }
      const p = { anchor, el: node, align: opts.align || "start", close };
      let sink = () => {};
      // What is hidden loses its size, and nothing is added or removed then.
      const hidden = typeof ResizeObserver === "function" ? new ResizeObserver(() => unseen(anchor) && close()) : null;
      function close(how) {
        const at = open.indexOf(p);
        if (at < 0) return;
        closeFrom(at + 1, how);
        open.splice(at, 1);
        const held = node.contains(document.activeElement);
        if (!open.length) watch?.disconnect();
        hidden?.disconnect();
        node.remove();
        sink();
        anchor.setAttribute("aria-expanded", "false");
        if (anchor.isConnected && (how === "escape" || (held && how !== "press"))) {
          anchor.focus({ preventScroll: true });
        }
        if (opts.onClose) opts.onClose();
      }
      open.push(p);
      if (open.length === 1) watch?.observe(document.body, { childList: true, subtree: true });
      node.classList.add("ui-popup");
      document.body.appendChild(node);
      anchor.setAttribute("aria-expanded", "true");
      place(p);
      if (open.includes(p)) {
        sink = float(node, close);
        hidden?.observe(anchor);
      }
      return { close: () => close() };
    }

    /** `part` of the page is put away: what was opened from it closes. */
    function closeIn(part) {
      const at = open.findIndex((p) => part.contains(p.anchor));
      if (at >= 0) closeFrom(at);
    }

    document.addEventListener(
      "pointerdown",
      (ev) => {
        if (open.length) closeFrom(popupOf(ev.target, true) + 1, "press");
      },
      true
    );
    // Before anyone else hears it: the same key closes the review list, the
    // side panel and the settings, and only the popup is meant.
    document.addEventListener(
      "keydown",
      (ev) => {
        if (ev.key !== "Escape" || ev.isComposing || !open.length) return;
        ev.preventDefault();
        ev.stopImmediatePropagation();
        open[open.length - 1].close("escape");
      },
      true
    );
    window.addEventListener("resize", () => {
      // A copy: placing closes the popup of an anchor that is gone.
      for (const p of open.slice()) if (open.includes(p)) place(p);
    });

    // ---- toasts ----------------------------------------------------------------

    // There from the start: a screen reader announces what appears in a live
    // region, not the region itself.
    const toasts = el("div", "ui-toasts");
    toasts.setAttribute("role", "status");
    document.body?.appendChild(toasts);
    let dropToast = () => {};

    /**
     * One line about what has just happened, with one thing to do about it at
     * most. A new one takes the place of the last. It waits while the pointer
     * or the focus is on it.
     * @param {string} text
     * @param {{action?: string, onAction?: () => void, ms?: number}} [opts]
     */
    function toast(text, opts = {}) {
      dropToast();
      const node = el("div", "ui-toast");
      node.append(el("span", "", text));
      let timer = 0;
      const holding = new Set();
      const wait = () => {
        clearTimeout(timer);
        if (!holding.size) timer = setTimeout(close, opts.ms ?? 5000);
      };
      if (opts.action) {
        const act = el("button", "ui-toast-action", opts.action);
        act.type = "button";
        act.addEventListener("click", () => {
          if (!node.parentNode) return;
          close();
          if (opts.onAction) opts.onAction();
        });
        node.append(act);
      }
      for (const [by, on, off] of [
        ["pointer", "pointerenter", "pointerleave"],
        ["focus", "focusin", "focusout"],
      ]) {
        node.addEventListener(on, () => (holding.add(by), wait()));
        node.addEventListener(off, () => (holding.delete(by), wait()));
      }
      toasts.append(node);
      const sink = float(node);
      function close() {
        clearTimeout(timer);
        if (!node.parentNode) return;
        node.remove();
        sink();
      }
      dropToast = close;
      wait();
      return { close };
    }

    // ---- the line between two panes ----------------------------------------------

    /**
     * Make `node` the separator that sets one pane's width: dragged, moved with
     * the arrows, put back by a double click. Widths are the page's own pixels;
     * a pointer is read in window pixels, which the page's zoom sets apart.
     * `refresh` is for when the width or its limits changed some other way.
     * @param {any} node
     * @param {{side: 1 | -1, get: () => number, range: () => {min: number, max: number},
     *   set: (px: number) => void, reset: () => void, hold?: (on: boolean) => void}} o
     *   side: 1 when the pane is on the left of its line, -1 when on the right;
     *   hold: a drag begins, and ends; a press that never moved is neither.
     */
    function grip(node, o) {
      /** @type {{x: number, width: number, moved: boolean} | null} */
      let from = null;
      node.setAttribute("role", "separator");
      node.setAttribute("aria-orientation", "vertical");
      node.tabIndex = 0;

      function refresh() {
        const { min, max } = o.range();
        node.setAttribute("aria-valuemin", String(Math.round(min)));
        node.setAttribute("aria-valuemax", String(Math.round(max)));
        node.setAttribute("aria-valuenow", String(Math.round(o.get())));
      }
      function set(px) {
        const { min, max } = o.range();
        o.set(Math.round(Math.max(min, Math.min(max, px))));
        refresh();
      }
      function hold(on) {
        node.dataset.dragging = String(on);
        // The pointer owns the window meanwhile, or text is selected on the way.
        document.body.dataset.gripDrag = String(on);
        o.hold?.(on);
      }
      function end() {
        const moved = from?.moved;
        from = null;
        if (moved) hold(false);
      }

      node.addEventListener("pointerdown", (ev) => {
        if (ev.button || from) return;
        from = { x: ev.clientX, width: o.get(), moved: false };
        // The drag goes on over the panes, and over the browser's page.
        try {
          node.setPointerCapture?.(ev.pointerId);
        } catch (e) {
          // A pointer that is gone already.
        }
      });
      node.addEventListener("pointermove", (ev) => {
        if (!from || (!from.moved && ev.clientX === from.x)) return;
        if (!from.moved) {
          from.moved = true;
          hold(true);
        }
        set(from.width + (o.side * (ev.clientX - from.x)) / rootZoom());
      });
      for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) node.addEventListener(type, end);
      node.addEventListener("dblclick", () => {
        o.reset();
        refresh();
      });
      node.addEventListener("keydown", (ev) => {
        const to = {
          ArrowLeft: () => o.get() - 16 * o.side,
          ArrowRight: () => o.get() + 16 * o.side,
          Home: () => o.range().min,
          End: () => o.range().max,
        }[ev.key];
        if (!to || ev.ctrlKey || ev.altKey || ev.metaKey) return;
        ev.preventDefault();
        set(to());
      });
      refresh();
      return { refresh };
    }

    // ---- lists -----------------------------------------------------------------

    /**
     * Show `items` in `host`, one node per key. A node that is still wanted is
     * kept, with its focus, its caret and its listeners; `update` runs for new
     * and kept ones alike.
     * @template T
     * @param {any} host @param {T[]} items @param {(item: T) => string | number} keyOf
     * @param {(item: T) => any} make @param {(node: any, item: T) => void} [update]
     */
    function list(host, items, keyOf, make, update) {
      reconcileByKey(
        host,
        items.map((item) => ({
          key: String(keyOf(item)),
          render: (existing) => {
            const node = existing || make(item);
            if (update) update(node, item);
            return node;
          },
        }))
      );
    }

    return { el, popup, closeIn, toast, grip, list, popupRects: () => browserPopupRects() };
  })();

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchUI = UI;
  // The client's own settings: theme, scale, language, panel widths, the
  // browser panel's choices.
  //
  // They are kept by the server (/api/ui-state) because localStorage belongs
  // to one origin and the desktop window gets a new port on every launch.
  // localStorage is still written: it is all there is when the server has
  // nothing to keep them in, and it answers for a key the server does not have.
  //
  // Reading is synchronous: the "app" scope arrives before this script, as
  // window.ORCH_UI_STATE (/ui-state.js). Values are strings, as localStorage
  // kept them. A default the user picked is stored as a value ("system",
  // "auto", ""), never removed, or the old key would bring the last one back.
  //
  // The settings page carries this file too and only reads.

  /** @param {any} env the window: ORCH_UI_STATE, localStorage, fetch, setTimeout */
  function createPrefs(env) {
    const WAIT = 300;
    /** A value longer than this leaves the page in a request of its own. */
    const LARGE = 4096;
    const MOVED = "orchestra.prefs.moved";
    const OLD_KEYS = [
      "theme",
      "scale",
      "lang",
      "railWidth",
      "railCollapsed",
      "browser.engine",
      "browser.exe",
      "browser.dock",
      "browser.history",
      "browser.links",
    ];

    /** @param {any} o @param {string} k */
    const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
    /** The page came with no server state: a 401, or no server at all. */
    const served = Boolean(env.ORCH_UI_STATE) && typeof env.ORCH_UI_STATE === "object";
    /** Set once the server says it has nowhere to keep them (503). */
    let noStore = false;

    /** @param {string} key @returns {string | null} */
    function local(key) {
      try {
        return env.localStorage ? env.localStorage.getItem(key) : null;
      } catch (e) {
        // A browser with site data blocked throws on access.
        return null;
      }
    }

    /** @param {string} key @param {string} value */
    function keepLocal(key, value) {
      try {
        if (env.localStorage) env.localStorage.setItem(key, value);
      } catch (e) {
        // The choice still holds for this page's lifetime.
      }
    }

    /** @param {string} scope "app" or a project id */
    function makeScope(scope) {
      const prefix = scope === "app" ? "orchestra." : "orchestra.project." + scope + ".";
      const url = "/api/ui-state?scope=" + encodeURIComponent(scope);
      /** What the server has, with this page's own writes over it. */
      const memory = Object.assign({}, scope === "app" && served ? env.ORCH_UI_STATE : {});
      /** Written here: a later answer of the server must not undo it. */
      const touched = new Set();
      /** Not sent yet. @type {Record<string, string>} */
      let pending = {};
      /** Sent, not answered. @type {Record<string, string> | null} */
      let sending = null;
      let timer = false;
      /** Whether the server has answered a GET in this page's life. */
      let wasRead = false;
      /** @type {Promise<boolean> | null} */
      let reading = null;
      let wroteWhileSending = false;
      /** Told what each accepted PATCH carried. @type {((sent: any) => void)[]} */
      const accepted = [];

      /** @param {Record<string, string>} body @param {boolean} keepalive */
      const patch = (body, keepalive) =>
        env.fetch(url, {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
          keepalive,
        });

      function schedule() {
        if (!served || noStore || timer || sending || !Object.keys(pending).length) return;
        // Not restarted by later writes: a drag would otherwise never be saved.
        timer = true;
        env.setTimeout(() => void flush(), WAIT);
      }

      /**
       * One PATCH, and what of it is to be tried again. 400 and 413 are final:
       * the server will never take that body, so its keys are sent apart and
       * the one still refused is dropped (localStorage keeps it). Kept in the
       * queue it would fail every later write with it.
       * @param {Record<string, string>} body
       * @returns {Promise<Record<string, string>>}
       */
      async function deliver(body) {
        let status = 0;
        try {
          const res = await patch(body, false);
          status = res.ok ? 200 : res.status;
        } catch (e) {
          // Offline, or the server went: the keys are kept.
        }
        if (status === 503) {
          noStore = true;
          return {};
        }
        const refused = status === 400 || status === 413;
        const keys = Object.keys(body);
        if (status === 200 || (refused && keys.length === 1)) {
          // Answered for good, taken or not.
          for (const k of keys) if (sending) delete sending[k];
          for (const tell of accepted) tell(body);
          return {};
        }
        if (!refused) return body;
        const again = {};
        for (const k of keys) {
          if (!noStore) Object.assign(again, await deliver({ [k]: body[k] }));
        }
        return again;
      }

      async function flush() {
        timer = false;
        if (noStore || sending || !Object.keys(pending).length) return;
        const body = pending;
        pending = {};
        // A copy: what is answered leaves it, and pagehide sends the rest.
        sending = Object.assign({}, body);
        wroteWhileSending = false;
        const again = await deliver(body);
        sending = null;
        if (noStore) return;
        const failed = Object.keys(again).length > 0;
        pending = Object.assign({}, again, pending);
        // Tried again with the next write, not on a clock of its own.
        if (!failed || wroteWhileSending) schedule();
      }

      /** @param {any} state an answer of the server */
      function absorb(state) {
        for (const k of Object.keys(state || {})) {
          if (!touched.has(k)) memory[k] = state[k];
        }
      }

      return {
        /** @param {string} key @param {string} fallback @returns {string} */
        get(key, fallback) {
          if (has(memory, key)) return String(memory[key]);
          const kept = local(prefix + key);
          return kept === null ? fallback : kept;
        },
        /** @param {string} key @param {string} value */
        set(key, value) {
          const next = String(value);
          keepLocal(prefix + key, next);
          if (has(memory, key) && String(memory[key]) === next) return;
          memory[key] = next;
          touched.add(key);
          if (!served || noStore) return;
          pending[key] = next;
          if (sending) wroteWhileSending = true;
          schedule();
        },
        /** The page is going: nothing unanswered may be left behind. */
        leave() {
          const body = Object.assign({}, sending, pending);
          if (!served || noStore) return;
          // A browser refuses a keepalive body over 64 KiB, all of it: the
          // small keys go first and do not ride with a long list.
          const small = {};
          const large = [];
          for (const k of Object.keys(body)) {
            if (body[k].length > LARGE) large.push(k);
            else small[k] = body[k];
          }
          if (Object.keys(small).length) patch(small, true).catch(() => {});
          for (const k of large) {
            const one = { [k]: body[k] };
            // Refused as keepalive, it may still get through without.
            patch(one, true)
              .catch(() => patch(one, false))
              .catch(() => {});
          }
        },
        /** @returns {Promise<any>} the server's state, or null when it gave none */
        async load() {
          if (!served) return null;
          try {
            const res = await env.fetch(url);
            if (!res.ok) return null;
            const state = await res.json();
            absorb(state);
            wasRead = true;
            return state;
          } catch (e) {
            return null;
          }
        },
        /**
         * For a value that is a whole list: writing it before the server's
         * has been seen would replace that one.
         * @returns {Promise<boolean>} false when the server could not be read
         */
        read() {
          if (!served || wasRead) return Promise.resolve(true);
          if (!reading) {
            reading = this.load().then((state) => {
              reading = null;
              return state !== null;
            });
          }
          return reading;
        },
        /**
         * The keys this origin has from before the server kept them, sent
         * once. The mark is written only when the server has them all.
         */
        async move() {
          if (!served || local(MOVED) !== null) return;
          if (!OLD_KEYS.some((k) => local(prefix + k) !== null)) return;
          // Asked anew: {} from /ui-state.js may be a failed read.
          const state = await this.load();
          if (!state) return;
          const missing = OLD_KEYS.filter(
            (k) => local(prefix + k) !== null && !has(state, k) && !has(pending, k) && !(sending && has(sending, k))
          );
          if (!missing.length) {
            keepLocal(MOVED, "1");
            return;
          }
          const left = new Set(missing);
          accepted.push((sent) => {
            for (const k of Object.keys(sent)) left.delete(k);
            if (!left.size) keepLocal(MOVED, "1");
          });
          for (const k of missing) {
            const value = /** @type {string} */ (local(prefix + k));
            memory[k] = value;
            pending[k] = value;
          }
          schedule();
        },
      };
    }

    const app = makeScope("app");
    /** @type {Map<string, any>} */
    const projects = new Map();

    if (env.addEventListener) {
      env.addEventListener("pagehide", () => {
        app.leave();
        for (const p of projects.values()) p.leave();
      });
    }

    return {
      get: app.get,
      set: app.set,
      read: () => app.read(),
      move: () => app.move(),
      /**
       * One project's settings, read from the server when first asked for.
       * @param {string} id @returns {{ready: Promise<any>, get: (key: string, fallback: string) => string, set: (key: string, value: string) => void}}
       */
      project(id) {
        let scope = projects.get(id);
        if (!scope) {
          scope = makeScope(id);
          projects.set(id, scope);
        }
        // Read once; a read that failed is not remembered as an answer.
        if (!scope.ready || scope.failed) {
          const asked = scope;
          asked.failed = false;
          asked.ready = asked.load().then((state) => {
            asked.failed = state === null;
            return state;
          });
        }
        return scope;
      },
    };
  }

  const prefs = createPrefs(window);
  // The mark: a cube in a ring, in three parts.
  //
  // The parts are what lets one drawing say three things: at rest they stand
  // together, at work they step out one after another, and while a chat waits
  // for the person the lid stays up. css/menu.css moves them; here is the
  // drawing and what follows the projects' state: the sidebar's mark, its
  // title, and a dot on the tab's icon, which is all that is seen of a window
  // behind another one.

  const orchestraMark = (() => {
    const PARTS = [
      "M15.21 29.55L3.88 23.00L3.88 9.91L9.42 13.11L9.42 19.80L15.21 23.14z",
      "M28.12 9.91L28.12 23.00L16.79 29.55L16.79 23.14L22.58 19.80L22.58 13.11z",
      "M4.66 8.54L16.00 2.00L27.34 8.54L21.79 11.74L16.00 8.40L10.21 11.74z",
    ];
    const parts = PARTS.map((d) => `<g><path d="${d}"/></g>`).join("");

    /**
     * No id and no style in it: it may stand on a page more than once, and the
     * page's policy refuses a style attribute.
     * @param {string} state "idle" | "live" | "ask" @returns {string} SVG markup
     */
    function mark(state) {
      const known = state === "live" || state === "ask" ? state : "idle";
      return (
        `<svg class="rail-mark" data-state="${known}" viewBox="0 0 32 32" fill="currentColor" aria-hidden="true">` +
        `${parts}</svg>`
      );
    }

    // Outside the page there are no tokens, so these are the dark theme's
    // --background and --warning as colours, on the app icon's own square.
    const waitingIcon =
      "data:image/svg+xml," +
      encodeURIComponent(
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">' +
          '<rect width="32" height="32" rx="7" fill="#1b1c1f"/>' +
          `<g fill="#fff" transform="translate(4 4) scale(.75)">${parts}</g>` +
          '<circle cx="25" cy="25" r="6" fill="#d9ab58" stroke="#1b1c1f" stroke-width="2"/></svg>'
      );

    let shown = "idle";
    let restIcon = "";

    /** @param {string[]} statuses each project's: "asking" | "working" | "idle" | "closed" */
    function show(statuses) {
      const state = statuses.includes("asking") ? "ask" : statuses.includes("working") ? "live" : "idle";
      // Every time, not on a change alone: the language may be another one.
      const brand = document.getElementById("rail-brand");
      if (brand) brand.title = state === "idle" ? "Orchestra" : "Orchestra: " + i18n("brand." + state);
      if (state === shown) return;
      const slot = document.getElementById("brand-mark");
      if (slot) slot.innerHTML = mark(state);
      const icon = /** @type {HTMLLinkElement | null} */ (document.getElementById("page-icon"));
      if (icon && state === "ask") {
        restIcon = icon.href;
        icon.href = waitingIcon;
      } else if (icon && shown === "ask") {
        icon.href = restIcon;
      }
      shown = state;
    }

    return { mark, show };
  })();

  /** @param {string} state "idle" | "live" | "ask" */
  function mark(state) {
    return orchestraMark.mark(state);
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchMark = mark;
  // Shared: the extension imports this file, and the renderer's and the web
  // page's bundles carry it. Plain JavaScript, no imports.

  /** The end of the JSON object that starts at start; -1 when it is not closed. @param {string} s @param {number} start */
  function matchJSONObject(s, start) {
    let depth = 0;
    let inStr = false;
    let esc = false;
    for (let j = start; j < s.length; j++) {
      const c = s[j];
      if (esc) {
        esc = false;
      } else if (c === "\\") {
        esc = true;
      } else if (c === '"') {
        inStr = !inStr;
      } else if (inStr) {
        continue;
      } else if (c === "{") {
        depth++;
      } else if (c === "}" && --depth === 0) {
        return j;
      }
    }
    return -1;
  }

  /**
   * The text without the agent's final-action JSON ({"patches":[]}), whole or cut
   * off at the end. The TUI's twin is ui/tui/view/chat_helpers.go.
   * @param {string} text @returns {string}
   */
  function stripFinalEnvelope(text) {
    let out = text;
    for (;;) {
      const i = out.indexOf("{");
      if (i < 0) {
        return out;
      }
      const end = matchJSONObject(out, i);
      if (end < 0) {
        const tail = out.slice(i);
        const cutOff = tail.includes('"patches"') || (tail.includes('"type"') && tail.includes('"final"'));
        return cutOff ? out.slice(0, i).trimEnd() : out;
      }
      if (!out.slice(i, end + 1).includes('"patches"')) {
        return out.slice(0, end + 1) + stripFinalEnvelope(out.slice(end + 1));
      }
      out = (out.slice(0, i) + out.slice(end + 1)).trim();
    }
  }

  /** @param {string} s */
  function digitLikeRatio(s) {
    return s.length === 0 ? 0 : (s.match(/[\d.eE+\-]/g) || []).length / s.length;
  }

  /** True when accumulated assistant text is mostly non-human garbage. @param {string} text */
  function looksLikeCorruptedStream(text) {
    const t = text.trim();
    if (t.length < 40) {
      return false;
    }
    return (
      /0{48,}/.test(t) ||
      (t.length >= 120 && digitLikeRatio(t) > 0.75) ||
      (/Serving user request/i.test(t) && digitLikeRatio(t.slice(30)) > 0.6)
    );
  }

  /**
   * The text without an embedding-like tail or the broken opening quote of a
   * partial JSON string.
   * @param {string} text @returns {string}
   */
  function sanitizeAssistantStream(text) {
    const unquoted = (/** @type {string} */ s) => s.trim().replace(/^"+|"+$/g, "").trim();
    let t = String(text || "").trim();
    if (t.startsWith('"') && !t.endsWith('"') && t.length < 400) {
      t = t.replace(/^"+/, "").trim();
    }
    const numericRun = t.match(/([\d.eE+\-]{80,}|0{32,})/);
    if (numericRun && numericRun.index) {
      t = unquoted(t.slice(0, numericRun.index));
    }
    if (!looksLikeCorruptedStream(t)) {
      return t;
    }
    const prefix = unquoted(t.split(/[\d.eE]{20,}/)[0] || "");
    return prefix.length < 240 && !looksLikeCorruptedStream(prefix) ? prefix : "";
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

  /**
   * @typedef {import("../protocol/events").AgentEventParams} AgentEventParams
   * @typedef {import("../protocol/events").ChatFileRef} ChatFileRef
   * @typedef {import("../protocol/events").ExecChunkPayload} ExecChunkPayload
   * @typedef {import("../protocol/events").HostToWebview} HostToWebview
   * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
   * @typedef {import("../protocol/events").TodoItemPayload} TodoItemPayload
   * @typedef {import("../protocol/events").ToolDiagnosticPayload} ToolDiagnosticPayload
   */

  /**
   * A call of the running turn.
   * named: some models stream their calls without an id; the core names them
   * when it runs them. output: what its command has printed so far; the result
   * replaces it.
   * @typedef {{id: string, named: boolean, name: string, step?: number, argsRaw: string,
   *   running: boolean, result: string, output: string, diagnostics?: ToolDiagnosticPayload[],
   *   startedAt: number, durationMs?: number}} TurnCall
   */

  /**
   * at counts the steps that ended before the part: text goes on only within its step.
   * @typedef {{kind: "text" | "reasoning", at: number, text: string}
   *   | {kind: "user", at: number, text: string}
   *   | {kind: "notice", at: number, notice: string, text: string}
   *   | {kind: "tool", at: number, call: TurnCall}} TurnPart
   */

  /** How the core begins to tell of an answer cut off on its way (uimodel.CutOffNotice). */
  const CUT_OFF = "LLM stream cut off mid-answer";

  let turnEchoes = 0;
  let unnamedCalls = 0;

  /**
   * The running turn as this window has seen it, so that it can be drawn again
   * when its chat comes back on screen. It saves nothing: the core writes the
   * answer into the chat by the same rules (internal/uimodel.TurnRecorder), and
   * testdata/turns.json there holds the two together.
   *
   * What happens in the turn goes through event, output, notice and interrupt;
   * each answers with the messages that draw it.
   */
  class TurnRecord {
    /**
     * @param {{text: string, files?: ChatFileRef[]} | null} prompt what the person
     *   asked; null for what this window did not start
     * @param {string=} echoId the question's name in the page until it has a place
     *   in the session; "" when the page does not have it
     */
    constructor(prompt, echoId) {
      this.prompt = prompt;
      this.echoId = echoId ?? `e${++turnEchoes}`;
      /** The core's name for the turn, once it has begun there. */
      this.turnId = "";
      /** @private @type {TurnPart[]} */
      this.parts = [];
      /** @private */
      this.at = 0;
      /** Diffs of what the turn wrote itself. @private @type {HostToWebview[]} */
      this.applied = [];
      /** @private @type {StepUsagePayload | undefined} */
      this.gauge = undefined;
      /** @private @type {TodoItemPayload[] | undefined} */
      this.todos = undefined;
    }

    /** What the person asked, for the page to draw. @returns {HostToWebview} */
    echo() {
      const files = this.prompt?.files;
      return {
        type: "userEcho",
        text: this.prompt?.text || "",
        files: files && files.length > 0 ? files : undefined,
        echoId: this.echoId,
      };
    }

    /**
     * Where the turn's question is in the session's saved messages; -1 while it
     * is not there.
     * @param {Array<{role?: string, turn_id?: string, text?: string, content?: string}>} rows
     */
    questionIn(rows) {
      const byName = this.turnId ? rows.findIndex((m) => m.role === "user" && m.turn_id === this.turnId) : -1;
      if (byName >= 0) {
        return byName;
      }
      // Its name is not here yet, or the core is older than protocol 27 and does
      // not name turns; the question is written first and nothing after it.
      const last = rows[rows.length - 1];
      return last?.role === "user" && (last.text || last.content || "").trim() === (this.prompt?.text || "").trim()
        ? rows.length - 1
        : -1;
    }

    /** Everything the answer has said so far. */
    text() {
      return this.parts.map((p) => (p.kind === "text" ? p.text.trim() : "")).filter(Boolean).join("\n\n");
    }

    /** Whether it has made a call. */
    hasCalls() {
      return this.parts.some((p) => p.kind === "tool");
    }

    /**
     * Takes an event of the turn itself, not one of a subagent's.
     * @param {AgentEventParams} ev @returns {HostToWebview[]}
     */
    event(ev) {
      switch (ev.type) {
        case "turn_started": {
          const d = /** @type {{turn_id?: string, ui_message_index?: number}} */ (ev.data || {});
          this.turnId = d.turn_id || ev.turn_id || "";
          // From now on it can be rewound to and branched from, however it ends.
          return this.echoId && typeof d.ui_message_index === "number"
            ? [{ type: "userIndex", echoId: this.echoId, uiIndex: d.ui_message_index }]
            : [];
        }
        case "message_delta": {
          if (!ev.content) return [];
          const part = this.open("text");
          part.text += ev.content;
          return [{ type: "deltaSync", content: part.text }];
        }
        case "reasoning_delta":
          if (!ev.content) return [];
          this.open("reasoning").text += ev.content;
          return [{ type: "reasoningDelta", content: ev.content }];
        case "tool_call_start": {
          if (this.calls().some((c) => c.running && c.named && c.id === ev.tool_call_id)) {
            return []; // announced twice
          }
          const call = this.addCall(ev);
          call.startedAt = Date.now();
          return [this.started(call)];
        }
        case "tool_call_delta": {
          const call = ev.args_delta ? this.runningCall(ev) : undefined;
          if (!call || !ev.args_delta) return [];
          call.argsRaw += ev.args_delta;
          return [{ ...this.head(call), phase: "update", argsDelta: ev.args_delta }];
        }
        case "tool_call_completed": {
          /** @type {HostToWebview[]} */
          const out = [];
          let call = this.runningCall(ev);
          if (!call) {
            call = this.addCall(ev);
            out.push({ ...this.started(call), restored: true });
          }
          call.diagnostics = Array.isArray(ev.diagnostics) ? ev.diagnostics : undefined;
          out.push(this.end(call, ev.content || ""));
          return out;
        }
        case "step_done":
          return this.endStep(ev.content || "");
        // Not "error": it is why the turn failed, and session.message answers
        // with that.
        case "recoverable_error": {
          const text = ev.content || "";
          // Cut off, the answer is asked for again from its beginning: what came
          // of it goes, as with a refused one.
          return [...(text.startsWith(CUT_OFF) ? this.endStep("invalid") : []), ...this.notice("", text)];
        }
        case "mode_route": {
          // A switch the person approved; from "agent" is the router's pick.
          const d = /** @type {{from?: string, to?: string}} */ (ev.data || {});
          if (!d.from || d.from === "agent" || !d.to) return [];
          return [
            { type: "modeSwitched", from: d.from, to: d.to },
            ...this.notice("info", `mode: ${d.from} → ${d.to}`),
          ];
        }
        case "user_message":
          this.parts.push({ kind: "user", at: this.at, text: ev.content || "" });
          return [{ type: "userInterjection", text: ev.content || "" }];
        default:
          return [];
      }
    }

    /**
     * @private @param {string} how "final", "tool_call" or "invalid"
     * @returns {HostToWebview[]}
     */
    endStep(how) {
      // A refused final (a path the core could not find, an open checklist)
      // was already streamed; the model answers again.
      const invalid = how === "invalid";
      if (invalid) {
        this.parts = this.parts.filter((p) => p.kind !== "text" || p.at !== this.at);
      }
      // Begun in an answer that was cut off or refused.
      const out = how === "final" ? [] : this.endOpenCalls(() => "skipped: the call was not run");
      this.at++;
      out.push({ type: "stepDone", invalid });
      return out;
    }

    /**
     * What a command of the turn prints while it runs.
     * @param {ExecChunkPayload} chunk @returns {HostToWebview[]}
     */
    output(chunk) {
      // Calls of one step run side by side; the output is a command's.
      const inStep = this.calls().filter((c) => c.running && c.step === chunk.step);
      const call = inStep.filter((c) => c.name === "bash" || c.name === "exec.run").pop() ?? inStep.pop();
      if (call) {
        call.output += chunk.chunk;
      }
      return [{ type: "execChunk", step: chunk.step, toolCallId: call?.id, chunk: chunk.chunk }];
    }

    /**
     * A line about the turn itself: why it stopped, that its context was
     * compacted. In the core's words; the page puts it in the reader's.
     * @param {string} kind "error", "info", or "" for an event, which does not say
     * @param {string} text @returns {HostToWebview[]}
     */
    notice(kind, text) {
      this.parts.push({ kind: "notice", at: this.at, notice: kind, text });
      return [{ type: "turnNotice", kind, text }];
    }

    /** The turn is over: what still ran did not get to its end. @returns {HostToWebview[]} */
    interrupt() {
      return this.endOpenCalls((c) => (c.output ? c.output.replace(/\n+$/, "") + "\n[interrupted]" : "interrupted"));
    }

    /** @param {HostToWebview} msg */
    noteApplied(msg) {
      this.applied.push(msg);
    }

    /** @param {TodoItemPayload[]} todos */
    noteTodos(todos) {
      this.todos = todos;
    }

    /** The gauge alone: drawn again, the cost would be counted twice. @param {StepUsagePayload} usage */
    noteUsage(usage) {
      this.gauge = { ...usage, cost_usd: undefined };
    }

    /** The turn so far, with the messages that drew it live. @returns {HostToWebview[]} */
    replay() {
      /** @type {HostToWebview[]} */
      const out = [];
      let at = 0;
      const stepTo = (/** @type {number} */ step) => {
        if (step !== at) {
          at = step;
          out.push({ type: "stepDone" });
        }
      };
      for (const p of this.parts) {
        stepTo(p.at);
        switch (p.kind) {
          case "text":
            out.push({ type: "deltaSync", content: p.text });
            break;
          case "reasoning":
            out.push({ type: "reasoningDelta", content: p.text });
            break;
          case "user":
            out.push({ type: "userInterjection", text: p.text });
            break;
          case "notice":
            out.push({ type: "turnNotice", kind: p.notice, text: p.text });
            break;
          case "tool":
            out.push(...this.replayCall(p.call));
            break;
        }
      }
      stepTo(this.at);
      out.push(...this.applied);
      if (this.gauge) out.push({ type: "stepUsage", usage: this.gauge });
      if (this.todos) out.push({ type: "todosUpdate", todos: this.todos });
      return out;
    }

    /**
     * A finished call is marked restored: the page must not time the replay.
     * @private @param {TurnCall} call @returns {HostToWebview[]}
     */
    replayCall(call) {
      const restored = call.running ? undefined : true;
      /** @type {HostToWebview[]} */
      const out = [{ ...this.started(call), restored }];
      if (call.argsRaw) {
        out.push({ ...this.head(call), phase: "update", argsDelta: call.argsRaw, restored });
      }
      if (!call.running) {
        out.push({ ...this.completed(call), restored, durationMs: call.durationMs });
      } else if (call.output && call.step !== undefined) {
        out.push({ type: "execChunk", step: call.step, toolCallId: call.id, chunk: call.output });
      }
      return out;
    }

    /** @private @returns {TurnCall[]} */
    calls() {
      return this.parts.flatMap((p) => (p.kind === "tool" ? [p.call] : []));
    }

    /**
     * The part that takes more text: the last one, if it is of that kind and step.
     * @private @param {"text" | "reasoning"} kind @returns {{text: string}}
     */
    open(kind) {
      const last = this.parts[this.parts.length - 1];
      if (last && last.kind === kind && last.at === this.at) {
        return last;
      }
      const part = { kind, at: this.at, text: "" };
      this.parts.push(part);
      return part;
    }

    /** @private @param {AgentEventParams} ev @returns {TurnCall} */
    addCall(ev) {
      /** @type {TurnCall} */
      const call = {
        id: ev.tool_call_id || `call-${++unnamedCalls}`,
        named: Boolean(ev.tool_call_id),
        name: ev.tool_call_name || "tool",
        step: ev.step,
        argsRaw: "",
        running: true,
        result: "",
        output: "",
        startedAt: 0,
      };
      this.parts.push({ kind: "tool", at: this.at, call });
      return call;
    }

    /**
     * The call an event is about: the one it names, or the oldest that began
     * without a name, of that tool when there is one.
     * @private @param {AgentEventParams} ev @returns {TurnCall | undefined}
     */
    runningCall(ev) {
      const running = this.calls().filter((c) => c.running);
      const unnamed = running.filter((c) => !c.named);
      return (
        running.find((c) => c.named && c.id === ev.tool_call_id) ??
        unnamed.find((c) => c.name === ev.tool_call_name) ??
        unnamed[0]
      );
    }

    /** @private @param {TurnCall} call @param {string} result @returns {HostToWebview} */
    end(call, result) {
      call.running = false;
      call.result = result;
      call.output = "";
      // Only when this window saw it start.
      call.durationMs = call.startedAt ? Date.now() - call.startedAt : undefined;
      return this.completed(call);
    }

    /** @private @param {(call: TurnCall) => string} resultOf @returns {HostToWebview[]} */
    endOpenCalls(resultOf) {
      return this.calls()
        .filter((c) => c.running)
        .map((c) => this.end(c, resultOf(c)));
    }

    /** @private @param {TurnCall} call */
    head(call) {
      return { type: /** @type {const} */ ("toolBlock"), toolCallId: call.id, toolName: call.name, step: call.step };
    }

    /** @private @param {TurnCall} call */
    started(call) {
      return { ...this.head(call), phase: /** @type {const} */ ("start") };
    }

    /** @private @param {TurnCall} call */
    completed(call) {
      return {
        ...this.head(call),
        phase: /** @type {const} */ ("complete"),
        content: call.result,
        diagnostics: call.diagnostics,
      };
    }
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

  /**
   * @typedef {import("../protocol/events").AgentEventParams} AgentEventParams
   * @typedef {import("../protocol/events").HostToWebview} HostToWebview
   * @typedef {import("../protocol/events").PendingOpsPayload} PendingOpsPayload
   * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
   * @typedef {import("../protocol/events").TodoItemPayload} TodoItemPayload
   */

  /** @param {unknown} v @returns {number | undefined} */
  function finiteOrNone(v) {
    return typeof v === "number" && Number.isFinite(v) ? v : undefined;
  }

  /** @param {unknown} v @returns {string | undefined} */
  function stringOrNone(v) {
    return typeof v === "string" ? v : undefined;
  }

  /** @param {unknown} v @returns {any} an object's fields, none for anything else */
  function fieldsOf(v) {
    return v && typeof v === "object" ? v : {};
  }

  /** @param {unknown} v @returns {any} undefined for what is not JSON */
  function parsedJSON(v) {
    if (typeof v !== "string") {
      return v;
    }
    try {
      return JSON.parse(v);
    } catch {
      return undefined;
    }
  }

  /**
   * The edits a pending_ops event or a session.get answer carries, as an object
   * or as JSON.
   * @param {unknown} data @returns {PendingOpsPayload | undefined}
   */
  function parsePendingOps(data) {
    const d = parsedJSON(data);
    if (!d || typeof d !== "object") {
      return undefined;
    }
    return {
      ops: Array.isArray(d.ops) ? d.ops : [],
      diff: (Array.isArray(d.diff) ? d.diff : [])
        .map(fieldsOf)
        .filter((/** @type {any} */ x) => typeof x.path === "string" && x.path)
        .map((/** @type {any} */ x) => ({ path: x.path, before: stringOrNone(x.before), after: stringOrNone(x.after) })),
      applied: d.applied === true,
      // Whose edits these are: Auto accepts the turn's own, and no others.
      turnPaths: Array.isArray(d.turn_paths) ? d.turn_paths.map(String) : undefined,
    };
  }

  /**
   * The message a todos_updated event makes, if any: the turn's checklist. A
   * subagent's is its own. A row without an id or a text is dropped rather than
   * drawn blank.
   * @param {AgentEventParams} ev @returns {{type: "todosUpdate", todos: TodoItemPayload[]} | undefined}
   */
  function todosMessage(ev) {
    const rows = ev.scope === "child" ? undefined : parsedJSON(ev.content);
    const todos = (Array.isArray(rows) ? rows : [])
      .map(fieldsOf)
      .filter((t) => typeof t.id === "string" && t.id && typeof t.content === "string" && t.content)
      .map((t) => ({ id: t.id, content: t.content, status: stringOrNone(t.status) ?? "pending" }));
    return todos.length > 0 ? { type: "todosUpdate", todos } : undefined;
  }

  /**
   * The usage in a step_usage or context_estimate event. What is not a number is
   * left out rather than zeroed; a breakdown row without a key or tokens is
   * dropped.
   * @param {unknown} data @returns {StepUsagePayload | undefined}
   */
  function parseStepUsage(data) {
    if (!data || typeof data !== "object") {
      return undefined;
    }
    const d = fieldsOf(data);
    const breakdown = (Array.isArray(d.breakdown) ? d.breakdown : [])
      .map(fieldsOf)
      .map((/** @type {any} */ b) => ({
        key: stringOrNone(b.key) ?? "",
        label: stringOrNone(b.label) ?? "",
        tokens: finiteOrNone(b.tokens) ?? 0,
      }))
      .filter((/** @type {any} */ b) => b.key !== "" && b.tokens > 0);
    // The window of the model that answered: the gauge's ceiling.
    const window = finiteOrNone(d.context_tokens);
    return {
      prompt_tokens: finiteOrNone(d.prompt_tokens),
      completion_tokens: finiteOrNone(d.completion_tokens),
      total_tokens: finiteOrNone(d.total_tokens),
      cost_usd: finiteOrNone(d.cost_usd),
      source: stringOrNone(d.source),
      breakdown: breakdown.length > 0 ? breakdown : undefined,
      context_tokens: window && window > 0 ? window : undefined,
    };
  }

  /**
   * The message a step_usage or context_estimate event makes, if any.
   *
   * step_usage is what the server counted; context_estimate is the agent's own
   * count of what it is about to send, and must never touch the spend counters.
   * A subagent's usage counts only as spend, so its estimate is of no use here.
   * Nor is a measurement of nothing: a server that reports no usage must not
   * empty the gauge.
   * @param {AgentEventParams} ev
   * @returns {{type: "stepUsage", usage: StepUsagePayload, scope?: string, taskId?: string} | undefined}
   */
  function usageMessage(ev) {
    const usage = parseStepUsage(ev.data);
    const child = ev.scope === "child";
    if (!usage || (!child && !(usage.prompt_tokens && usage.prompt_tokens > 0))) {
      return undefined;
    }
    if (ev.type === "context_estimate") {
      return child ? undefined : { type: "stepUsage", usage: { ...usage, cost_usd: undefined, source: "estimate" } };
    }
    return { type: "stepUsage", usage, scope: ev.scope, taskId: ev.task_id };
  }

  /**
   * What the Subagents view draws an event with: a subagent queued, begun or
   * done, a message between two of them. undefined for any other event.
   * @param {AgentEventParams} ev @returns {HostToWebview | undefined}
   */
  function subagentMessage(ev) {
    const about = {
      type: /** @type {const} */ ("childLifecycle"),
      taskId: ev.task_id || "",
      parentToolCallId: ev.parent_tool_call_id,
    };
    switch (ev.type) {
      case "child_queued":
        return { ...about, phase: "queued", waitingFor: ev.waiting_for, reason: ev.reason };
      case "child_started":
        return {
          ...about,
          phase: "started",
          parentTaskId: ev.parent_task_id,
          depth: ev.depth,
          subagentType: ev.subagent_type,
          tier: ev.tier,
          model: ev.model,
          agent: ev.agent,
          parentAgent: ev.parent_agent,
          content: ev.content,
        };
      case "child_done":
        return {
          ...about,
          phase: "done",
          parentTaskId: ev.parent_task_id,
          depth: ev.depth,
          subagentType: ev.subagent_type,
          status: ev.status,
          error: ev.error,
          result: ev.content,
          lessonPromoteSuggestion: ev.lesson_promote_suggestion,
          playbookPromoteSuggestion: ev.playbook_promote_suggestion,
        };
      case "agent_message":
        return {
          type: "agentMessage",
          channel: ev.channel,
          from: ev.from,
          to: ev.to,
          kind: ev.kind,
          content: ev.content,
          taskId: ev.task_id,
        };
      default:
        return undefined;
    }
  }

  /** Whether an error is what cancelled work says last, whichever part of it answered. @param {string} message */
  function saysCancelled(message) {
    return /\bcancell?ed\b/i.test(message);
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.
  //
  // The session file keeps a message the way Go writes it — tool_blocks,
  // args_raw, duration_ms — and the renderer reads toolBlocks, argsRaw,
  // durationMs. What is not carried over here is missing from a reopened chat.

  /**
   * @typedef {import("../protocol/events").ChatFileRef} ChatFileRef
   * @typedef {import("../protocol/events").ChatHistoryMessage} ChatHistoryMessage
   * @typedef {import("../protocol/events").ChatHistoryPart} ChatHistoryPart
   * @typedef {import("../protocol/events").ChatHistoryToolBlock} ChatHistoryToolBlock
   * @typedef {import("../protocol/events").StepUsagePayload} StepUsagePayload
   * @typedef {import("../protocol/events").ToolDiagnosticPayload} ToolDiagnosticPayload
   */

  /**
   * A saved call (sessionfile.UIToolBlock).
   * @typedef {{id?: string, name?: string, args_preview?: string, args_raw?: string, status?: string,
   *   result?: string, diagnostics?: ToolDiagnosticPayload[], duration_ms?: number}} RawToolBlock
   */

  /**
   * A row of session.get's ui_messages. turn_id: the turn the core recorded it
   * in. system_kind: what a "system" row is; "interjection" is the person's, said
   * during a turn.
   * @typedef {{role?: string, turn_id?: string, system_kind?: string, text?: string, content?: string,
   *   reasoning?: string, tool_blocks?: RawToolBlock[],
   *   segments?: Array<{kind?: string, text?: string, notice_kind?: string, tools?: RawToolBlock[]}>,
   *   attachments?: Array<{path?: string, name?: string, kind?: string, ext?: string, mime?: string}>,
   *   prompt_ctx?: number, tokens_in?: number, tokens_out?: number}} RawUIMessage
   */

  /** @param {RawUIMessage} m */
  function savedRole(m) {
    const role = String(m.role || "").toLowerCase();
    return role === "user" || role === "system" ? role : "assistant";
  }

  /** @param {RawUIMessage} m */
  function savedText(m) {
    return String(m.text || m.content || "").trim();
  }

  /** @param {RawUIMessage} m */
  function reasoningFromUIMessage(m) {
    const said = (m.segments || []).map((seg) => (seg?.kind === "reasoning" && seg.text) || "");
    return (m.reasoning || "").trim() || said.join("").trim();
  }

  /** @param {RawUIMessage} m @returns {RawToolBlock[]} */
  function toolBlocksFromUIMessage(m) {
    const flat = m.tool_blocks || [];
    const all = flat.length > 0 ? flat : (m.segments || []).flatMap((seg) => (seg?.kind === "tools" && seg.tools) || []);
    return all.filter((t) => t?.name);
  }

  /** @param {RawToolBlock} t @returns {ChatHistoryToolBlock} */
  function savedCall(t) {
    return {
      id: t.id,
      name: t.name || "tool",
      argsRaw: t.args_raw || t.args_preview,
      status: t.status || "completed",
      result: t.result,
      diagnostics: t.diagnostics && t.diagnostics.length > 0 ? t.diagnostics : undefined,
      durationMs: t.duration_ms || undefined,
    };
  }

  /**
   * The parts of a saved answer in the order it was made; none for one saved
   * before the order was kept, its flat fields are all there is.
   * @param {RawUIMessage} m @returns {ChatHistoryPart[]}
   */
  function savedPartsOf(m) {
    /** @type {ChatHistoryPart[]} */
    const out = [];
    for (const seg of m.segments || []) {
      if (seg?.kind === "tools") {
        const tools = (seg.tools || []).filter((t) => t?.name).map(savedCall);
        if (tools.length > 0) out.push({ kind: "tools", tools });
      } else if (seg?.kind === "notice" && seg.text) {
        out.push({ kind: "notice", noticeKind: seg.notice_kind || "", text: seg.text });
      } else if ((seg?.kind === "text" || seg?.kind === "reasoning") && seg.text) {
        out.push({ kind: seg.kind, text: seg.text });
      }
    }
    return out;
  }

  /**
   * A saved message as the renderer draws it; undefined for one with nothing in it.
   * @param {RawUIMessage} m
   * @param {number} index its place among all of the session's: rewind aims at it
   * @param {string} text its words as this client shows them
   * @param {ChatFileRef[]=} files
   * @returns {ChatHistoryMessage | undefined}
   */
  function savedMessage(m, index, text, files) {
    const role = savedRole(m);
    const segments = role === "assistant" ? savedPartsOf(m) : [];
    const reasoning = reasoningFromUIMessage(m);
    const toolBlocks = toolBlocksFromUIMessage(m).map(savedCall);
    if (!text && !files?.length && segments.length === 0 && !reasoning && toolBlocks.length === 0) {
      return undefined;
    }
    // Sent during a turn: the person's words, but not a turn of their own.
    const interjection = role === "system" && m.system_kind === "interjection";
    return {
      role: interjection ? "user" : role,
      text,
      uiIndex: role === "user" ? index : undefined,
      files: files?.length ? files : undefined,
      systemKind: role === "system" && !interjection ? m.system_kind : undefined,
      segments: segments.length > 0 ? segments : undefined,
      reasoning: reasoning || undefined,
      toolBlocks: toolBlocks.length > 0 ? toolBlocks : undefined,
    };
  }

  /** Fixed system+tools overhead — mirrors agent.promptOverheadBytes / 4 B per token. */
  const PROMPT_OVERHEAD_BYTES = 32 * 1024;
  const BYTES_PER_CONTEXT_TOKEN = 4;

  /** @param {string | undefined} s */
  function utf8Bytes(s) {
    return new TextEncoder().encode(s || "").length;
  }

  /**
   * Rough prompt size of a chat by what is saved of it (LM Studio often omits usage).
   * @param {RawUIMessage[]} msgs
   */
  function estimatePromptTokensFromUI(msgs) {
    if (msgs.length === 0) {
      return 0;
    }
    let bytes = PROMPT_OVERHEAD_BYTES;
    for (const m of msgs) {
      bytes += utf8Bytes(savedText(m)) + utf8Bytes(reasoningFromUIMessage(m));
      for (const t of toolBlocksFromUIMessage(m)) {
        bytes += utf8Bytes(t.args_raw || t.args_preview) + utf8Bytes(t.result);
      }
    }
    return Math.floor(bytes / BYTES_PER_CONTEXT_TOKEN);
  }

  /** Completion tokens of the saved answers, by their text where none were counted. @param {RawUIMessage[]} msgs */
  function sumCompletionTokensFromUI(msgs) {
    return msgs
      .filter((m) => savedRole(m) === "assistant")
      .reduce((sum, m) => sum + (m.tokens_out || Math.ceil(utf8Bytes(savedText(m)) / BYTES_PER_CONTEXT_TOKEN)), 0);
  }

  /**
   * The context gauge of a reopened chat: what its last answers measured, or an
   * estimate by its text when nothing was measured.
   * @param {RawUIMessage[]} msgs @returns {StepUsagePayload}
   */
  function restoredUsage(msgs) {
    let prompt = 0;
    let completion = 0;
    for (const m of msgs) {
      if (savedRole(m) !== "assistant") continue;
      prompt = m.prompt_ctx || prompt || m.tokens_in || 0;
      completion = m.tokens_out || completion;
    }
    const measured = prompt > 0;
    prompt = prompt || estimatePromptTokensFromUI(msgs);
    return {
      prompt_tokens: prompt,
      completion_tokens: completion || sumCompletionTokensFromUI(msgs),
      source: measured ? "restored" : prompt > 0 ? "estimate" : "session",
    };
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

  /** @typedef {import("../chat/mcpRegistry").McpCatalogEntry} McpCatalogEntry */

  /**
   * The bundled catalogue of MCP servers (media/mcp-catalog.json) as the settings
   * panel lists it, with ${workspaceRoot} in the commands filled in.
   * @param {{entries?: unknown[]} | null | undefined} file @param {string=} workspaceRoot
   * @returns {McpCatalogEntry[]}
   */
  function mapLocalCatalog(file, workspaceRoot) {
    /** @type {any[]} */
    const entries = Array.isArray(file?.entries) ? file.entries : [];
    return entries
      .filter((e) => String(e?.id || e?.name || "").trim())
      .map((e) => {
        const id = String(e.id || e.name).trim();
        const command = String(e.command || "").replace(/\$\{workspaceRoot\}/g, () => workspaceRoot || ".");
        const tags = ["featured", String(e.category || "").toLowerCase(), e.envRequired ? "needs-key" : "", "stdio"];
        return {
          id,
          name: String(e.name || id),
          title: String(e.title || e.name || id),
          description: String(e.description || ""),
          category: String(e.category || "Local"),
          command,
          env: Array.isArray(e.env) ? e.env.map(String) : [],
          envRequired: Boolean(e.envRequired),
          homepage: e.homepage ? String(e.homepage) : undefined,
          icon: e.icon ? String(e.icon) : undefined,
          tags: Array.isArray(e.tags) ? e.tags.map(String) : [...new Set(tags.map((t) => t.trim()).filter(Boolean))],
          version: e.version ? String(e.version) : undefined,
          installable: e.installable !== false && Boolean(command),
          source: /** @type {const} */ ("local"),
        };
      });
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

  /**
   * @typedef {import("../coreSession").ModelInfo} ModelInfo
   * @typedef {import("../coreSession").OrchestraConfigView} OrchestraConfigView
   * @typedef {import("../coreSession").OrchestraNamedProviderView} OrchestraNamedProviderView
   * @typedef {import("../coreSession").ProviderEntry} ProviderEntry
   */

  /** @param {unknown} v */
  function numberOr0(v) {
    return typeof v === "number" ? v : 0;
  }

  /** @param {unknown} v @returns {any[]} */
  function listOf(v) {
    return Array.isArray(v) ? v : [];
  }

  /**
   * How much a prompt can hold: the window the config asks the server for, or
   * the most the model can take, whichever is smaller. A local model run with
   * num_ctx 20000 overflows at 20000 however large its catalogue entry says it
   * could be.
   * @param {{numCtx: number, contextTokens: number}} llm
   */
  function contextLimitOf(llm) {
    const known = [llm.numCtx, llm.contextTokens].filter((n) => n > 0);
    return known.length > 0 ? Math.min(...known) : 128000;
  }

  /** @param {any} g the counts of a code graph */
  function graphCounts(g) {
    return {
      files: Number(g?.files) || 0,
      nodes: Number(g?.nodes) || 0,
      edges: Number(g?.edges) || 0,
      embeddings: Number(g?.embeddings) || 0,
      missing_embeddings: Number(g?.missing_embeddings) || 0,
    };
  }

  /**
   * The core's settings, in the shape the settings panel and the chat read them.
   * @param {(method: string, params: Record<string, unknown>, timeoutMs: number) => Promise<any>} request
   */
  function coreSettings(request) {
    /** @param {string} method @param {number} seconds @param {Record<string, unknown>=} params */
    const ask = async (method, seconds, params) => (await request(method, params || {}, seconds * 1000)) || {};

    return {
      async getLLM() {
        const r = await ask("runtime.get_llm", 15);
        return {
          provider: String(r.provider || ""),
          apiBase: String(r.api_base || ""),
          model: String(r.model || ""),
          apiKeySet: Boolean(r.api_key_set),
          apiKeyHint: String(r.api_key_hint || ""),
          temperature: numberOr0(r.temperature),
          maxTokens: numberOr0(r.max_tokens),
          timeoutS: numberOr0(r.timeout_s),
          promptFamily: String(r.prompt_family || ""),
          multimodal: Boolean(r.multimodal),
          numCtx: numberOr0(r.num_ctx),
          contextTokens: numberOr0(r.context_tokens),
        };
      },

      /** @param {Record<string, unknown>} params as runtime.configure_llm takes them */
      configureLLM: (params) => ask("runtime.configure_llm", 60, params),

      async getSystemPrompt() {
        const r = await ask("runtime.get_system_prompt", 15);
        return {
          content: String(r.content || ""),
          hasOverride: Boolean(r.has_override),
          promptFamily: String(r.prompt_family || ""),
          path: String(r.path || ""),
        };
      },

      /** @param {{content?: string, clear?: boolean, prompt_family?: string}} change */
      setSystemPrompt: (change) => ask("runtime.set_system_prompt", 30, { ...change, persist: true }),

      async listAgents() {
        const r = await ask("agents.list", 15);
        return {
          agents: listOf(r.agents),
          builtInModes: listOf(r.built_in_modes),
          availableTools: listOf(r.available_tools),
        };
      },

      /** @param {Record<string, unknown>} agent all of it: the core replaces the one of that name */
      upsertAgent: (agent) => ask("agents.upsert", 30, { agent, persist: true }),

      /** @param {string} name */
      deleteAgent: (name) => ask("agents.delete", 30, { name, persist: true }),

      async listMCP() {
        return { servers: listOf((await ask("mcp.list", 30)).servers) };
      },

      /** @param {Record<string, unknown>} server @returns {Promise<{warnings: string[]}>} */
      async upsertMCP(server) {
        return { warnings: listOf((await ask("mcp.upsert", 120, { server, persist: true })).warnings) };
      },

      /** @param {string} name */
      deleteMCP: (name) => ask("mcp.delete", 60, { name, persist: true }),

      /** @param {string} name @param {boolean} disabled */
      setMCPDisabled: (name, disabled) => ask("mcp.set_disabled", 60, { name, disabled, persist: true }),

      /** @param {{name?: string, server?: Record<string, unknown>}} what a saved server by its name, or one described here */
      async testMCP(what) {
        const r = await ask("mcp.test", 60, what);
        return {
          ok: Boolean(r.ok),
          name: String(r.name || ""),
          tools: listOf(r.tools),
          error: String(r.error || ""),
          elapsed: String(r.elapsed || ""),
        };
      },

      async listSkills() {
        return listOf((await ask("skill.list", 30)).skills).map((s) => ({
          name: String(s.name || ""),
          description: String(s.description || ""),
          origin: s.origin,
        }));
      },

      /**
       * probe asks every configured provider's server for its models, probeKey one
       * provider's; without either the catalogue is as the config has it.
       * @param {{probe?: boolean, probeKey?: string, includeSecrets?: boolean}=} options
       * @returns {Promise<{providers: ProviderEntry[], activeProvider: string, activeModel: string}>}
       */
      async listProviders(options) {
        /** @type {Record<string, unknown>} */
        const params = {};
        if (options?.probe) params.probe = true;
        if (options?.probeKey?.trim()) params.probe_key = options.probeKey.trim();
        if (options?.includeSecrets) params.include_secrets = true;
        const r = await ask("runtime.list_providers", 90, params);
        return {
          providers: listOf(r.providers),
          activeProvider: String(r.active_provider || ""),
          activeModel: String(r.active_model || ""),
        };
      },

      async getIndexStatus() {
        const r = await ask("index.status", 30);
        const { graph = {}, embed = {}, limits = {} } = r;
        return {
          projectRoot: String(r.project_root || ""),
          excludeDirs: listOf(r.exclude_dirs),
          contextLimitKB: Number(r.context_limit_kb) || 0,
          limits: {
            context_kb: Number(limits.context_kb) || undefined,
            max_files: Number(limits.max_files) || undefined,
            max_bytes_per_file: Number(limits.max_bytes_per_file) || undefined,
          },
          embed: {
            provider: String(embed.provider || ""),
            api_base: String(embed.api_base || ""),
            model: String(embed.model || ""),
            batch_size: Number(embed.batch_size) || undefined,
            timeout_s: Number(embed.timeout_s) || undefined,
            semantic_auto_explore:
              embed.semantic_auto_explore === undefined ? undefined : Boolean(embed.semantic_auto_explore),
            semantic_auto_explore_top_k: Number(embed.semantic_auto_explore_top_k) || undefined,
          },
          graph: {
            ...graphCounts(graph),
            available: Boolean(graph.available),
            db_path: String(graph.db_path || ""),
            funcs: Number(graph.funcs) || 0,
            types: Number(graph.types) || 0,
            packages: Number(graph.packages) || 0,
            tests: Number(graph.tests) || 0,
            langs: graph.langs && typeof graph.langs === "object" ? graph.langs : {},
          },
          graphUIPort: Number(r.graph_ui_port) || 6061,
        };
      },

      /** @param {Record<string, unknown>} params as index.configure takes them */
      configureIndex: (params) => ask("index.configure", 60, { ...params, persist: true }),

      async rebuildIndex() {
        return graphCounts((await ask("index.rebuild", 5 * 60)).graph);
      },

      /** @param {boolean} rebuild */
      async embedIndex(rebuild) {
        const r = await ask("index.embed", 10 * 60, rebuild ? { rebuild } : {});
        return {
          model: String(r.model || ""),
          embedded: Number(r.embedded) || 0,
          total: Number(r.total) || 0,
          remaining: Number(r.remaining) || 0,
          elapsed: String(r.elapsed || ""),
        };
      },

      /** @returns {Promise<OrchestraConfigView>} */
      async getOrchestra() {
        const r = await ask("runtime.get_orchestra", 15);
        /** @type {Record<string, OrchestraNamedProviderView>} */
        const named = {};
        for (const [key, p] of Object.entries(/** @type {Record<string, any>} */ (r.named || {}))) {
          named[key] = {
            key,
            apiBase: String(p?.api_base || ""),
            apiKeySet: Boolean(p?.api_key_set),
            model: String(p?.model || ""),
            needsKey: Boolean(p?.needs_key),
            label: String(p?.label || key),
            configured: Boolean(p?.configured),
          };
        }
        return {
          roles: listOf(r.roles).map((o) => ({
            key: String(o.key || ""),
            label: String(o.label || ""),
            tier: String(o.tier || ""),
            provider: String(o.provider || ""),
            model: String(o.model || ""),
            models: listOf(o.models).filter((m) => typeof m === "string"),
          })),
          defaultTier: String(r.default_tier || "focused"),
          maxWorkerRetries: typeof r.max_worker_retries === "number" ? r.max_worker_retries : 3,
          workerVerifyEnabled: r.worker_verify_enabled !== false,
          maxWorkerVerifyRetries: typeof r.max_worker_verify_retries === "number" ? r.max_worker_verify_retries : 1,
          workerLLMVerifyEnabled: Boolean(r.worker_llm_verify_enabled),
          mainProvider: String(r.main_provider || ""),
          mainModel: String(r.main_model || ""),
          fastProvider: String(r.fast_provider || ""),
          named,
        };
      },

      /** @param {Record<string, unknown>} params as runtime.configure_orchestra takes them */
      configureOrchestra: (params) => ask("runtime.configure_orchestra", 30, { ...params, persist: true }),
    };
  }
  // Shared: the extension imports this file and the web page's bundle carries it
  // (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

  /**
   * @typedef {ReturnType<typeof import("./coreSettings").coreSettings>} CoreSettings
   * @typedef {{type?: string, [field: string]: any}} SettingsMessage
   */

  /**
   * What the settings panel's window brings: the panel is the same in the editor
   * and on the web, the window around it is not.
   *
   * post: a message to the panel. subject: whose settings are on screen; an
   * answer about another one is dropped. about: what the state says of the
   * window itself. section: the section to open, taken once. saveGeneral: the
   * General tab's own fields. modelSaved: the chat shows the model too.
   * mayRemove: asks before a server is taken out of the config.
   * @typedef {{post(msg: Record<string, unknown>): void, subject(): string,
   *   about(): Promise<{workspaceRoot: string, extension: Record<string, unknown>, mcpEntries: unknown[]}>,
   *   section(): string, saveGeneral?(msg: SettingsMessage): Promise<void>, modelSaved?(): void,
   *   mayRemove?(server: string): Promise<boolean>}} SettingsPage
   */

  /** @param {unknown} v @returns {number | undefined} */
  function numberIn(v) {
    const n = v === "" || v === null ? NaN : Number(v);
    return Number.isFinite(n) ? n : undefined;
  }

  /** @param {unknown} v @returns {number | undefined} a whole number above zero */
  function countIn(v) {
    const n = numberIn(v);
    return n !== undefined && n > 0 ? Math.floor(n) : undefined;
  }

  /** @param {unknown} v @returns {number | undefined} zero for an empty field: none of its own */
  function limitIn(v) {
    const n = v === undefined ? undefined : numberIn(v) ?? 0;
    return n !== undefined && n >= 0 ? Math.floor(n) : undefined;
  }

  /** @param {unknown} v @returns {boolean | undefined} */
  function flagIn(v) {
    return v === undefined ? undefined : Boolean(v);
  }

  /** @param {unknown} v @returns {string | undefined} undefined for an empty one */
  function textIn(v) {
    return String(v ?? "").trim() || undefined;
  }

  /** @param {unknown} v names in a list or in one string @returns {string[] | undefined} undefined for none */
  function namesIn(v) {
    const names = (Array.isArray(v) ? v : String(v ?? "").split(/[,\s]+/)).map((x) => String(x ?? "").trim()).filter(Boolean);
    return names.length > 0 ? names : undefined;
  }

  /** @param {unknown} v a command line @returns {string[]} */
  function commandIn(v) {
    return Array.from(String(v ?? "").matchAll(/"([^"]*)"|'([^']*)'|(\S+)/g), (m) => m[1] ?? m[2] ?? m[3]).filter(Boolean);
  }

  /** @param {unknown} v NAME=value lines @returns {Record<string, string> | undefined} */
  function envIn(v) {
    /** @type {Record<string, string>} */
    const env = {};
    for (const line of String(v ?? "").split(/\r?\n/)) {
      const eq = line.indexOf("=");
      if (eq > 0 && !line.trim().startsWith("#")) {
        env[line.slice(0, eq).trim()] = line.slice(eq + 1).trim();
      }
    }
    return Object.keys(env).length > 0 ? env : undefined;
  }

  /** Without the fields that have no value. @param {Record<string, unknown>} fields */
  function given(fields) {
    return Object.fromEntries(Object.entries(fields).filter(([, v]) => v !== undefined));
  }

  /**
   * The settings panel's other end: it reads the core for it and saves what it is told to.
   */
  class SettingsHost {
    /**
     * @param {() => CoreSettings} coreOf the core of the project on screen; an
     *   action asks for it once, and goes on with it if another project comes up
     * @param {SettingsPage} page
     */
    constructor(coreOf, page) {
      this.coreOf = coreOf;
      this.page = page;
      /** @private */
      this.pushes = 0;
    }

    /** The whole state, read again. */
    async push() {
      const push = ++this.pushes;
      const subject = this.page.subject();
      // The panel can be on another project, or read again, before this answers.
      const current = () => push === this.pushes && subject === this.page.subject();
      const core = this.coreOf();
      try {
        const [llm, prompt, agents, mcp, index, skills, providerCatalog, orchestra, about] = await Promise.all([
          core.getLLM(),
          core.getSystemPrompt(),
          core.listAgents(),
          core.listMCP(),
          core.getIndexStatus(),
          core.listSkills(),
          // As the config has it, answered at once; the models follow in a
          // message of their own. Asking every provider's server for them takes
          // as long as the timeouts allow when one is down, and the whole panel
          // used to wait on it.
          core.listProviders({ includeSecrets: true }),
          core.getOrchestra().catch(() => null),
          this.page.about(),
        ]);
        if (!current()) return;
        const navigateSection = this.page.section();
        this.page.post({
          type: "state",
          llm,
          prompt,
          agents,
          mcp,
          index,
          skills,
          providerCatalog,
          orchestra,
          ...(navigateSection ? { navigateSection } : {}),
          extension: about.extension,
          workspaceRoot: about.workspaceRoot,
          mcpCatalog: { version: 1, entries: about.mcpEntries, source: "local" },
        });
        void this.probeProviders(core, current);
      } catch (err) {
        if (current()) this.fail(err);
      }
    }

    /** @private @param {CoreSettings} core @param {() => boolean} current */
    async probeProviders(core, current) {
      this.page.post({ type: "modelsBusy", busy: true });
      try {
        const catalog = await core.listProviders({ probe: true, includeSecrets: true });
        if (current()) this.page.post({ type: "providerCatalog", catalog });
      } catch (err) {
        if (current()) this.note("set.note.models_failed", "error", { detail: String(/** @type {any} */ (err)?.message || err) });
      } finally {
        if (current()) this.page.post({ type: "modelsBusy", busy: false });
      }
    }

    /** A toast, in the panel's language. @param {string} key @param {"ok" | "info" | "error"=} kind @param {Record<string, unknown>=} params */
    note(key, kind, params) {
      this.page.post({ type: "toast", kind: kind || "ok", key, params });
    }

    /** @private @param {any} err */
    fail(err) {
      this.page.post({ type: "error", message: String(err?.message || err) });
    }

    /** @param {SettingsMessage} msg @param {CoreSettings} core */
    async saveRoles(msg, core) {
      await core.configureOrchestra(
        given({
          roles: msg.roles.map((/** @type {any} */ r) =>
            given({ key: r.key, label: r.label, provider: r.provider, model: r.model, models: r.models?.length ? r.models : undefined })
          ),
          default_tier: textIn(msg.defaultTier),
          max_worker_retries: countIn(msg.maxWorkerRetries),
          worker_verify_enabled: flagIn(msg.workerVerifyEnabled),
          max_worker_verify_retries: countIn(msg.maxWorkerVerifyRetries),
          worker_llm_verify_enabled: flagIn(msg.workerLLMVerifyEnabled),
        })
      );
      // A provider without its key fails every request of the role with a bare 401.
      const { roles, named } = await core.getOrchestra();
      const keyless = roles.map((r) => r.provider.trim()).filter((p) => named[p]?.needsKey && !named[p].apiKeySet);
      if (keyless.length > 0) {
        this.note("set.note.no_key", "info", { providers: [...new Set(keyless)].join(", ") });
      }
    }

    /**
     * Does what the panel asks and answers it. false: the message is not one of
     * the settings', the window has to know it.
     * @param {SettingsMessage} msg @returns {Promise<boolean>}
     */
    async handle(msg) {
      const does = SETTINGS_ACTIONS[String(msg.type)];
      if (!does) return false;
      try {
        const note = await does(this, msg, this.coreOf());
        if (note === false) return true;
        if (note) this.note(note);
        await this.push();
      } catch (err) {
        this.fail(err);
        this.page.post({ type: "indexBusy", busy: false });
        this.page.post({ type: "modelsBusy", busy: false });
      }
      return true;
    }
  }

  /**
   * What each message of the panel does. The state is read again after it, and
   * the note it returns is shown; false for one that changes nothing.
   * @type {Record<string, (host: SettingsHost, msg: SettingsMessage, core: CoreSettings) => Promise<string | false | void>>}
   */
  const SETTINGS_ACTIONS = {
    ready: async () => {},
    reload: async () => {},

    async saveGeneral(host, msg, core) {
      await host.page.saveGeneral?.(msg);
      // The tab has the roles too: one Save covers all of it.
      if (Array.isArray(msg.roles)) await host.saveRoles(msg, core);
      return "set.note.general_saved";
    },

    async saveOrchestra(host, msg, core) {
      if (!Array.isArray(msg.roles)) throw new Error("roles required");
      await host.saveRoles(msg, core);
      return "set.note.orchestra_saved";
    },

    async saveModels(host, msg, core) {
      const model = textIn(msg.model);
      await core.configureLLM(
        given({
          persist: true,
          provider: textIn(msg.provider),
          api_base: textIn(msg.apiBase),
          api_key: textIn(msg.apiKey),
          model,
          temperature: numberIn(msg.temperature),
          max_tokens: limitIn(msg.maxTokens),
          timeout_s: countIn(msg.timeoutS),
          prompt_family: msg.promptFamily === undefined ? undefined : String(msg.promptFamily),
          multimodal: flagIn(msg.multimodal),
        })
      );
      host.page.modelSaved?.();
      return model ? "set.note.model_saved" : "set.note.provider_saved";
    },

    async refreshModels(host, msg, core) {
      const provider = textIn(msg.provider);
      const api_base = textIn(msg.apiBase);
      const api_key = textIn(msg.apiKey);
      if (provider && (api_base || api_key)) {
        // The provider is asked with what is on screen; only a key is kept.
        await core.configureLLM(given({ persist: Boolean(api_key), provider, api_base, api_key }));
      }
      host.page.post({ type: "modelsBusy", busy: true });
      const catalog = await core.listProviders(
        provider ? { probeKey: provider, includeSecrets: true } : { probe: true, includeSecrets: true }
      );
      host.page.post({ type: "providerCatalog", catalog, probeKey: provider });
      host.page.post({ type: "modelsBusy", busy: false });
      return false;
    },

    async refreshOrchModels(host, _msg, core) {
      host.page.post({ type: "modelsBusy", busy: true });
      host.page.post({ type: "providerCatalog", catalog: await core.listProviders({ probe: true, includeSecrets: true }) });
      host.page.post({ type: "modelsBusy", busy: false });
      return false;
    },

    async saveIndex(_host, msg, core) {
      const dirs = String(msg.excludeDirs || "").split(/\r?\n/);
      await core.configureIndex(
        given({
          exclude_dirs: dirs.map((d) => d.trim()).filter(Boolean),
          context_limit_kb: countIn(msg.contextLimitKB),
          limits_max_files: countIn(msg.limitsMaxFiles),
          embed_batch_size: countIn(msg.embedBatchSize),
          semantic_auto_explore: flagIn(msg.semanticAutoExplore),
        })
      );
      return "set.note.index_saved";
    },

    async rebuildGraph(host, _msg, core) {
      host.page.post({ type: "indexActionResult", action: "rebuild", graph: await core.rebuildIndex() });
    },

    async runEmbed(host, msg, core) {
      host.page.post({ type: "indexActionResult", action: "embed", result: await core.embedIndex(Boolean(msg.rebuild)) });
    },

    async savePrompt(_host, msg, core) {
      await core.setSystemPrompt(
        given({
          content: String(msg.content ?? ""),
          prompt_family: msg.promptFamily === undefined ? undefined : String(msg.promptFamily),
        })
      );
      return "set.note.prompt_saved";
    },

    async clearPrompt(_host, _msg, core) {
      await core.setSystemPrompt({ clear: true });
      return "set.note.prompt_cleared";
    },

    async upsertAgent(_host, msg, core) {
      const name = String(msg.name || "").trim();
      // The panel shows a part of an agent; its model, its base role and the rest
      // stay as they are in the config.
      const { agents } = await core.listAgents();
      const saved = agents.find((/** @type {any} */ a) => a?.name === name);
      await core.upsertAgent(
        given({ ...saved, name, system_prompt: String(msg.system_prompt || ""), tools: namesIn(msg.tools) })
      );
      return "set.note.agent_saved";
    },

    async deleteAgent(_host, msg, core) {
      await core.deleteAgent(String(msg.name || "").trim());
      return "set.note.agent_deleted";
    },

    async upsertMCP(host, msg, core) {
      const { warnings } = await core.upsertMCP(
        given({
          name: String(msg.name || "").trim(),
          command: commandIn(msg.command),
          env: envIn(msg.env),
          disabled: Boolean(msg.disabled),
          call_timeout_s: countIn(msg.call_timeout_s),
          // An empty list allows every tool, and none sent keeps the saved one.
          allowed_tools: msg.allowed_tools === undefined ? undefined : (namesIn(msg.allowed_tools) ?? []),
        })
      );
      if (warnings.length > 0) {
        host.note("set.note.mcp_warnings", "info", { detail: warnings.join("; ") });
        return "";
      }
      return "set.note.mcp_saved";
    },

    async deleteMCP(host, msg, core) {
      const name = String(msg.name || "").trim();
      if (!name || (host.page.mayRemove && !(await host.page.mayRemove(name)))) return false;
      await core.deleteMCP(name);
      return "set.note.mcp_removed";
    },

    async setMCPDisabled(_host, msg, core) {
      await core.setMCPDisabled(String(msg.name || "").trim(), Boolean(msg.disabled));
    },

    async testMCP(host, msg, core) {
      const name = String(msg.name || "").trim();
      const command = commandIn(msg.command);
      const server = given({ name: name || "test", command, env: envIn(msg.env), call_timeout_s: countIn(msg.call_timeout_s) });
      const result = await core
        .testMCP(command.length > 0 ? { server } : { name })
        .catch((/** @type {any} */ err) => ({ ok: false, error: String(err?.message || err) }));
      // The form waits for an answer about the server it has asked for.
      host.page.post({ type: "mcpTestResult", result: { ...result, name: server.name } });
      return false;
    },
  };
  /* host is supplied by ui/web/src/00-web-prelude.js */

  /** @typedef {{ id: string; label: string; icon: string; mode: string }} ModeOpt */
  /* `icon` is a NAME in media/icons.js, never a character. A Unicode glyph
     is drawn by whichever font on the machine carries it, so eight modes
     picked from eight blocks arrived at eight different weights — and ⌁
     and ◫ fall out of the UI font on Windows entirely. */
  /** @typedef {{ id: string; label: string; profile: string }} EffortOpt */

  /** @type {ModeOpt[]} — must match TUI `agentModes` / docs/modes.md top-level modes */
  const MODES = [
    { id: "build", label: "Build", icon: "mode-build", mode: "build" },
    { id: "plan", label: "Plan", icon: "mode-plan", mode: "plan" },
    { id: "explore", label: "Explore", icon: "mode-explore", mode: "explore" },
    { id: "ask", label: "Ask", icon: "mode-ask", mode: "ask" },
    { id: "debug", label: "Debug", icon: "mode-debug", mode: "debug" },
    { id: "architecture", label: "Architecture", icon: "mode-architecture", mode: "architecture" },
    { id: "agent", label: "Agent", icon: "mode-agent", mode: "agent" },
    { id: "orchestra", label: "Orchestra", icon: "mode-orchestra", mode: "orchestra" },
  ];

  /** @type {{ label: string; ids: string[] }[]} */
  const MODE_GROUPS = [
    { labelKey: "mode.group.core", ids: ["agent", "orchestra", "build", "plan"] },
    { labelKey: "mode.group.more", ids: ["explore", "ask", "debug", "architecture"] },
  ];

  /** @typedef {{ id: string; label: string; hint: string; icon: string }} AccessOpt */

  /** @type {AccessOpt[]} */
  const ACCESS_MODES = [
    {
      id: "ask",
      label: "Ask",
      hintKey: "access.ask.hint",
      icon: "access-ask",
    },
    {
      id: "auto",
      label: "Auto",
      hintKey: "access.auto.hint",
      icon: "access-auto",
    },
  ];

  /** @typedef {{ id: string; label: string; profile: string }} EffortOpt */

  /** @type {EffortOpt[]} */
  // Plain adjectives, so they translate. The mode names beside them (Agent,
  // Orchestra, Plan) and the access levels (Ask, Auto) do not: those are this
  // product's own vocabulary, the same words the CLI flags and the docs use.
  const EFFORTS = [
    { id: "low", labelKey: "effort.low", profile: "fast" },
    { id: "medium", labelKey: "effort.medium", profile: "" },
    { id: "high", labelKey: "effort.high", profile: "precision" },
  ];

  const chromeHint = document.getElementById("chrome-hint");
  const messagesEl = document.getElementById("messages");
  const inputEl = /** @type {HTMLTextAreaElement | null} */ (document.getElementById("input"));
  const sendBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("send"));
  const modeBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("mode-btn"));
  const accessBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("access-btn"));
  const accessMenu = document.getElementById("access-menu");
  const accessLabel = document.getElementById("access-label");
  const effortBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("effort-btn"));
  const modeMenu = document.getElementById("mode-menu");
  const effortMenu = document.getElementById("effort-menu");
  const modeLabel = document.getElementById("mode-label");
  const effortLabel = document.getElementById("effort-label");
  const costWrap = document.getElementById("cost-wrap");
  const costBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("cost-btn"));
  const costLabelEl = document.getElementById("cost-label");
  const costPopover = document.getElementById("cost-popover");
  const costBalanceEl = document.getElementById("cost-balance");
  const costSummaryEl = document.getElementById("cost-summary");
  const costRowsEl = document.getElementById("cost-rows");
  const contextBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("context-btn"));
  const contextRingFill = document.getElementById("context-ring-fill");
  const contextPopover = document.getElementById("context-popover");
  const ctxPct = document.getElementById("ctx-pct");
  const ctxSummary = document.getElementById("ctx-summary");
  const ctxBar = document.getElementById("ctx-bar");
  const ctxRows = document.getElementById("ctx-rows");
  const attachBtn = document.getElementById("attach-btn");
  const filesEl = document.getElementById("chip-files");
  const fastToggleRef = /** @type {{ el: HTMLButtonElement | null }} */ ({ el: null });
  const composerWrap = document.getElementById("composer-wrap");
  const composerStatus = document.getElementById("composer-status");
  const composerStatusLabel = document.getElementById("composer-status-label");
  const messageQueueEl = document.getElementById("message-queue");
  const sessionTabsEl = document.getElementById("session-tabs");
  const sessionNewBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("session-new-btn"));
  const sessionHistoryBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("session-history-btn"));
  const settingsBtn = document.getElementById("settings-btn");
  const sessionMenu = document.getElementById("session-menu");
  const sessionMenuList = document.getElementById("session-menu-list");
  const modelLabelEl = document.getElementById("model-label");
  const modelPill = /** @type {HTMLButtonElement | null} */ (document.getElementById("model-pill"));
  const modelMenu = document.getElementById("model-menu");
  const modelMenuTitle = document.getElementById("model-menu-title");
  const modelMenuList = document.getElementById("model-menu-list");
  const modelMenuSearch = /** @type {HTMLInputElement | null} */ (document.getElementById("model-menu-search"));
  const orchConfigBtn = /** @type {HTMLButtonElement | null} */ (document.getElementById("orch-config-btn"));
  const pendingBar = document.getElementById("pending-bar");
  const pendingLabel = document.getElementById("pending-label");
  const pendingReviewListEl = document.getElementById("pending-review-list");
  const pendingApplyBtn = document.getElementById("pending-apply-btn");
  const pendingRejectBtn = document.getElementById("pending-reject-btn");
  const overlay = document.getElementById("overlay");
  const overlayTitle = document.getElementById("overlay-title");
  const overlayBody = document.getElementById("overlay-body");
  const overlayOptions = document.getElementById("overlay-options");
  const overlayInput = /** @type {HTMLInputElement | null} */ (document.getElementById("overlay-input"));
  const overlayActions = document.getElementById("overlay-actions");
  const paletteMenu = document.getElementById("palette-menu");
  const todosBar = document.getElementById("todos-bar");
  const todosList = document.getElementById("todos-list");
  const todosChip = document.getElementById("todos-chip");
  const todosChipGlyph = document.getElementById("todos-chip-glyph");
  const todosChipSummary = document.getElementById("todos-chip-summary");
  const todosChipChev = document.getElementById("todos-chip-chev");
  const workflowBar = document.getElementById("workflow-bar");
  const workflowLabel = document.getElementById("workflow-label");
  const workflowStagesEl = document.getElementById("workflow-stages");
  const subagentsBar = document.getElementById("subagents-bar");
  const subagentsTree = document.getElementById("subagents-tree");
  const subagentsHead = document.getElementById("subagents-head");
  const viewSubagentsBtn = document.getElementById("view-subagents-btn");
  const subagentsCountEl = document.getElementById("subagents-count");
  const diffViewer = document.getElementById("diff-viewer");
  const diffViewerTitle = document.getElementById("diff-viewer-title");
  const diffPaneBefore = document.getElementById("diff-pane-before");
  const diffPaneAfter = document.getElementById("diff-pane-after");
  const diffViewerCloseBtn = document.getElementById("diff-viewer-close-btn");
  const diffViewerEditorBtn = document.getElementById("diff-viewer-editor-btn");
  const imagePreview = document.getElementById("image-preview");
  const imagePreviewTitle = document.getElementById("image-preview-title");
  const imagePreviewImg = /** @type {HTMLImageElement | null} */ (document.getElementById("image-preview-img"));
  const imagePreviewCloseBtn = document.getElementById("image-preview-close-btn");
  const imagePreviewOpenBtn = document.getElementById("image-preview-open-btn");
  const imagePreviewPrevBtn = document.getElementById("image-preview-prev-btn");
  const imagePreviewNextBtn = document.getElementById("image-preview-next-btn");
  const imagePreviewCounter = document.getElementById("image-preview-counter");
  const statusLsp = document.getElementById("status-lsp");

  /**
   * The built-in slash commands. `descKey` rather than `desc` because the
   * palette is rebuilt on every keystroke and the language can change under
   * it — resolving the text at render time is what makes that work.
   * @type {{ cmd: string; descKey: string }[]}
   */
  const SLASH_CMDS = [
    { cmd: "/clear", descKey: "cmd.clear" },
    { cmd: "/compact", descKey: "cmd.compact" },
    { cmd: "/help", descKey: "cmd.help" },
    { cmd: "/model", descKey: "cmd.model" },
    { cmd: "/rewind", descKey: "cmd.rewind" },
    { cmd: "/sessions", descKey: "cmd.sessions" },
    { cmd: "/settings", descKey: "cmd.settings" },
    { cmd: "/trust", descKey: "cmd.trust" },
  ];

  /** Loaded skills, each usable as its own "/<name>" command. Replaced
   * wholesale on every "skillsList" message — it is its own array (not
   * appended to SLASH_CMDS) so a refresh can't accumulate stale entries.
   * @type {{ cmd: string; desc: string }[]} */
  let SKILL_CMDS = [];

  /** @type {Map<string, HTMLElement>} */
  const toolBlocks = new Map();
  /** Messages drawn before the host knew their place in the chat, by echoId. */
  const echoedMessages = new Map();
  /** A user message's row of words and buttons (05e-messages.js). @type {WeakMap<HTMLElement, HTMLElement>} */
  const userWraps = new WeakMap();
  /** @type {Map<string, string>} */
  const toolArgs = new Map();
  /** @type {Map<number, HTMLElement>} step → tool body pre */
  const execSteps = new Map();
  /** @type {{ id: string; content: string; status: string }[]} */
  let todos = [];
  let todosExpanded = false;
  let todosHadOpen = false;
  let todosDoneFlashTimer = 0;
  let paletteMode = "";
  let paletteIndex = 0;
  /** @type {any[]} */
  let paletteItems = [];
  let mentionTimer = 0;
  /** @type {{ prompt: number; completion: number; limit: number; maxResponse: number; estimated: boolean; breakdown: { key: string; label: string; tokens: number }[] }} */
  let ctxState = { prompt: 0, completion: 0, limit: 128000, maxResponse: 4096, estimated: false, breakdown: [] };
  let ctxPopoverOpen = false;

  /** @type {{ ops: any[]; diff: { path?: string; before?: string; after?: string; reviewStatus?: string }[] }} */
  /**
   * The edits waiting for review in the chat on screen. They belong to the
   * session whose turn staged them, so its name travels with them and back to
   * the host with the click that settles them. unlisted: the core says edits
   * wait, and the host does not know which files. turnPaths: the files in
   * which nothing but the running turn's work waits; null when nobody said.
   */
  const NO_PENDING = { ops: [], diff: [], sessionId: "", projectId: "", unlisted: false, turnPaths: null };
  let pendingState = NO_PENDING;
  // The review bar opens as one line — files, +/− and the two buttons — and
  // shows its diffs only when asked: the full list took half the window.
  let pendingExpanded = false;
  // Diffs for changes the turn already wrote to disk. Kept apart from
  // pendingState on purpose: these need no decision from the user, so they must
  // never raise the apply bar — they only give the tool blocks a real diff to
  // draw instead of one rebuilt from the call's arguments.
  /** @type {{ path?: string; before?: string; after?: string }[]} */
  let appliedDiffs = [];
  let diffReviewCursor = 0;
  /** @type {{ id: string; type: string; label: string; status: string; taskId?: string; parentToolCallId?: string; toolsEl?: HTMLElement; toolCount?: number }[]} */
  let subagents = [];
  /** @type {Map<string, { taskId: string; parentToolCallId?: string; type: string; label: string; status: string; toolsEl?: HTMLElement; rowEl?: HTMLElement; toolCount: number }>} */
  const subagentByTask = new Map();
  /** @type {Map<string, (lines: string[]) => void>} */
  const highlightWaiters = new Map();
  let highlightSeq = 0;
  let diffViewerState = { path: "", before: "", after: "" };
  /** @type {{ items: { name: string; path?: string; previewUri?: string }[]; index: number }} */
  let imagePreviewState = { items: [], index: 0 };

  /** 20 MB — must match core `attachments.MaxImageBytes`. */
  const MAX_ATTACH_BYTES = 20 * 1024 * 1024;
  /** @type {Map<string, { id: string; name: string; state: string; attempt: number }>} */
  const workflowStages = new Map();
  let workflowActiveName = "";
  /** @type {{ questions: any[]; index: number; answers: string[]; mode: string }} */
  let questionState = { questions: [], index: 0, answers: [], mode: "" };

  const saved = host.getState() || {};
  let accessId =
    typeof saved.accessId === "string" && ACCESS_MODES.some((m) => m.id === saved.accessId)
      ? saved.accessId
      : "ask";
  // Browser tools for the turn (allow_browser). Off until the user turns it on.
  let browserOn = saved.browserOn === true;
  // Acting in the page, and running script in it: each asked for on its own.
  let browserDriveOn = saved.browserDrive === true;
  let browserEvalOn = saved.browserEval === true;
  let assistantBubble = null;
  /** @type {HTMLElement | null} */
  let assistantTurn = null;
  /** @type {HTMLElement | null} */
  let assistantTurnInner = null;
  /** @type {HTMLDetailsElement | null} */
  let toolTraceEl = null;
  /** @type {HTMLElement | null} */
  let toolTraceSummary = null;
  /** The "Think" row of the thought being streamed, in the turn's trace. @type {HTMLElement | null} */
  let reasoningDetails = null;
  /** @type {HTMLElement | null} */
  let reasoningBody = null;
  let reasoningStarted = 0;
  /** @type {{ read: number; search: number; write: number; other: number }} */
  let turnToolCount = { read: 0, search: 0, write: 0, other: 0 };
  // Wall time of the turn's tool work: first tool start to last tool finish.
  // Zero means no live tool ran in this turn — restored history included,
  // which is timed by nobody and must not report a duration.
  let turnToolFirstStart = 0;
  let turnToolLastEnd = 0;
  let busy = false;
  let busyStatusText = i18n("turn.working");
  // When the running turn began, for the status line's clock, and the timer
  // that ticks it. Both zero while idle.
  let busySince = 0;
  let busyTicker = 0;
  /** @type {Array<{ id: string; preview: string; fileCount?: number }>} */
  let sendQueue = [];
  /** @type {HTMLElement | null} */
  let typingIndicatorEl = null;
  /** Raw streamed assistant text before final-envelope stripping. */
  let streamRawText = "";
  /** The bubbles of the step being answered: an answer the core refuses takes them back. @type {HTMLElement[]} */
  let stepTexts = [];
  /** What the turn being drawn has been said to do already: each notice stands once. */
  let turnNotices = new Set();
  let modeId = typeof saved.modeId === "string" && MODES.some((m) => m.id === saved.modeId) ? saved.modeId : "agent";
  let providerModelsCatalog = null;
  let modelMenuFilter = "";
  /** @type {{ roles: any[]; defaultTier: string } | null} Orchestra tier map for the footer pill. */
  let orchestraRolesInfo = null;
  let effortId = "medium";
  let fastOn = false;
  let currentModel = "";
  /** Accumulated session spend in USD (provider-reported). */
  let sessionCostUSD = 0;
  /**
   * Live cost of the in-flight turn, summed from per-step step_usage events
   * (each LLM call reports its cost when its stream finishes). Replaced by
   * the authoritative server total on turnUsage, then reset to 0.
   */
  let turnCostAccum = 0;
  /** @type {{ cost_usd?: number; total_tokens?: number; entries?: any[] } | null} Last turn usage summary. */
  let lastTurnUsage = null;
  /** @type {{ supported: boolean; provider?: string; balance?: number } | null} Provider balance (OpenRouter). */
  let creditsInfo = null;
  let activeSessionId = "";
  /** @type {{ name: string; path?: string; ext?: string; kind?: string; previewUri?: string }[]} */
  let files = [];
  /** Whether the log keeps to its end. Not while the reader has scrolled up. */
  let logFollows = true;
  let logTop = 0;

  /** Something was added to the log: show it, unless the reader is elsewhere. */
  function followLog() {
    if (messagesEl && logFollows) messagesEl.scrollTop = messagesEl.scrollHeight;
  }

  messagesEl?.addEventListener("scroll", () => {
    const top = messagesEl.scrollTop;
    // The log growing under the reader is not the reader leaving its end: only
    // a move up is.
    if (messagesEl.scrollHeight - top - messagesEl.clientHeight < 40) logFollows = true;
    else if (top < logTop) logFollows = false;
    logTop = top;
  });

  // A question or the list of edits opening under the log takes its height
  // from it, and covered the lines the question was about.
  if (messagesEl && typeof ResizeObserver === "function") new ResizeObserver(followLog).observe(messagesEl);

  function escapeAttr(value) {
    return String(value || "")
      .replace(/&/g, "&amp;")
      .replace(/"/g, "&quot;")
      .replace(/</g, "&lt;");
  }

  function fileExtLabel(nameOrExt) {
    const raw = (nameOrExt || "").trim();
    if (!raw) {
      return "FILE";
    }
    if (raw.includes(".")) {
      const ext = raw.split(".").pop() || "";
      return ext.slice(0, 4).toUpperCase() || "FILE";
    }
    return raw.slice(0, 4).toUpperCase();
  }

  function relPathDisplay(fullPath) {
    if (!fullPath) {
      return "";
    }
    const parts = fullPath.replace(/\\/g, "/").split("/");
    if (parts.length <= 2) {
      return fullPath;
    }
    return parts.slice(-3).join("/");
  }

  function addFileRef(f) {
    if (!f || typeof f.name !== "string") {
      return;
    }
    const key = f.path || f.name;
    if (files.some((x) => (x.path || x.name) === key)) {
      return;
    }
    files.push({
      name: f.name,
      path: typeof f.path === "string" ? f.path : undefined,
      ext: typeof f.ext === "string" ? f.ext : undefined,
      kind: typeof f.kind === "string" ? f.kind : undefined,
      previewUri: typeof f.previewUri === "string" ? f.previewUri : undefined,
    });
    renderFiles();
  }

  function truncateTabTitle(title) {
    const t = (title || i18n("chrome.new_chat")).trim() || i18n("chrome.new_chat");
    return t.length > 22 ? t.slice(0, 20) + "…" : t;
  }

  /**
   * Another chat is on screen from now on. What the last one cost goes with it:
   * the host names this one's total when it knows it (header.sessionCost).
   * @param {string} id
   */
  function setActiveSession(id) {
    if (id === activeSessionId) {
      return;
    }
    activeSessionId = id;
    sessionCostUSD = 0;
    turnCostAccum = 0;
    lastTurnUsage = null;
    renderCostChip();
  }

  /** @param {{ id: string; title?: string; model?: string }[]} tabs @param {string} activeId */
  function renderSessionTabs(tabs, activeId) {
    if (!sessionTabsEl) {
      return;
    }
    setActiveSession(activeId || "");
    sessionTabsEl.innerHTML = "";
    const list = Array.isArray(tabs) ? tabs : [];
    if (list.length === 0) {
      const empty = document.createElement("div");
      empty.className = "session-tabs-empty";
      empty.textContent = i18n("chrome.new_chat");
      sessionTabsEl.appendChild(empty);
      return;
    }
    list.forEach((s) => {
      const tab = document.createElement("button");
      tab.type = "button";
      tab.className = "session-tab" + (s.id === activeId ? " active" : "");
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-selected", s.id === activeId ? "true" : "false");
      tab.setAttribute("data-session-id", s.id);
      tab.title = (s.title || s.id) + (s.asking ? "\n" + i18n("rail.asks") : "");
      // Its turn waits for an answer; the question comes up with the chat.
      if (s.asking) tab.dataset.asking = "true";

      const icon = document.createElement("span");
      icon.className = "session-tab-icon";
      icon.innerHTML =
        '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" aria-hidden="true">' +
        '<path d="M7 9.5h10M7 13.5h6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>' +
        '<path d="M5 5.5h14a2 2 0 012 2v8.5a2 2 0 01-2 2H9.5L6 21v-3H5a2 2 0 01-2-2V7.5a2 2 0 012-2z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/>' +
        "</svg>";

      const label = document.createElement("span");
      label.className = "session-tab-label";
      label.textContent = truncateTabTitle(s.title);

      const close = document.createElement("span");
      close.className = "session-tab-close";
      close.setAttribute("data-close-session", s.id);
      close.setAttribute("role", "button");
      close.setAttribute("aria-label", i18n("tab.close"));
      close.textContent = "×";

      tab.appendChild(icon);
      tab.appendChild(label);
      tab.appendChild(close);
      sessionTabsEl.appendChild(tab);
    });

    const activeTab = sessionTabsEl.querySelector(".session-tab.active");
    if (activeTab && typeof activeTab.scrollIntoView === "function") {
      activeTab.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }

  function updateActiveTabTitle(title) {
    if (!sessionTabsEl || !activeSessionId) {
      return;
    }
    const tab = sessionTabsEl.querySelector(`[data-session-id="${activeSessionId}"]`);
    if (!tab) {
      return;
    }
    const label = tab.querySelector(".session-tab-label");
    if (label) {
      label.textContent = truncateTabTitle(title);
    }
    tab.title = title || activeSessionId;
  }

  /** Short label for long provider/model ids (Cursor-style). */
  function shortModel(id) {
    if (!id) {
      return "Model";
    }
    const parts = String(id).split(/[/\\]/);
    const last = parts[parts.length - 1] || id;
    return last.length > 28 ? last.slice(0, 25) + "…" : last;
  }

  /**
   * The composer's model chip. A host that says which model the project has
   * (explicit) may say none: the model is then not chosen, and the chip says
   * so instead of keeping the last one or showing a placeholder.
   * @param {string} id @param {boolean} [explicit]
   */
  function setModelLabel(id, explicit) {
    currentModel = explicit ? String(id || "") : id || currentModel;
    if (modelLabelEl) {
      modelLabelEl.textContent = currentModel ? shortModel(currentModel) : i18n("model.not_selected");
      modelLabelEl.title = currentModel || i18n("model.pick_hint");
    }
    if (modelPill && modelPill.classList) modelPill.classList.toggle("no-model", !currentModel);
  }

  function currentMode() {
    return MODES.find((m) => m.id === modeId) || MODES[0];
  }

  function currentEffort() {
    return EFFORTS.find((e) => e.id === effortId) || EFFORTS[1];
  }

  function effectiveProfile() {
    if (fastOn) {
      return "fast";
    }
    return currentEffort().profile;
  }

  function currentAccess() {
    return ACCESS_MODES.find((m) => m.id === accessId) || ACCESS_MODES[0];
  }

  function initAccessMenu() {
    if (!accessMenu) {
      return;
    }
    accessMenu.innerHTML = "";
    const head = document.createElement("div");
    head.className = "menu-section";
    head.textContent = i18n("access.section");
    accessMenu.appendChild(head);
    ACCESS_MODES.forEach((m) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item access-item";
      btn.dataset.access = m.id;
      btn.title = i18n(m.hintKey);
      btn.innerHTML =
        `<span class="mi access-icon access-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>` +
        `<span class="access-item-text"><span class="access-item-label">${escapeAttr(m.label)}</span>` +
        `<span class="access-item-hint">${escapeAttr(i18n(m.hintKey))}</span></span>`;
      accessMenu.appendChild(btn);
    });
    const note = document.createElement("div");
    note.className = "menu-hint access-menu-note";
    note.textContent =
      i18n("access.note");
    accessMenu.appendChild(note);
    const optHead = document.createElement("div");
    optHead.className = "menu-section";
    optHead.textContent = i18n("access.tools.section");
    accessMenu.appendChild(optHead);
    const browserRow = document.createElement("div");
    browserRow.className = "menu-row menu-row-browser";
    browserRow.title =
      i18n("access.browser.hint");
    browserRow.innerHTML =
      `<span class="menu-row-label"><span class="mi" aria-hidden="true">${orchIconMarkup("access-browser", { size: "sm" })}</span>${escapeAttr(i18n("access.browser.label"))}</span>` +
      `<button type="button" id="browser-toggle" class="toggle" role="switch" aria-checked="false" aria-label="${escapeAttr(i18n("access.browser.label"))}"></button>`;
    accessMenu.appendChild(browserRow);
    // Two more, each a step further into the person's own browser. A child
    // switched on switches its parents on: nobody means "act in the page but
    // do not look at it".
    for (const level of [
      { id: "browser-drive-toggle", key: "access.browser.drive" },
      { id: "browser-eval-toggle", key: "access.browser.eval" },
    ]) {
      const row = document.createElement("div");
      row.className = "menu-row menu-row-browser menu-row-browser-level";
      row.title = i18n(`${level.key}.hint`);
      row.innerHTML =
        `<span class="menu-row-label">${escapeAttr(i18n(`${level.key}.label`))}</span>` +
        `<button type="button" id="${level.id}" class="toggle" role="switch" aria-checked="false" ` +
        `aria-label="${escapeAttr(i18n(`${level.key}.label`))}"></button>`;
      accessMenu.appendChild(row);
    }
  }

  function syncAccessUi() {
    const m = currentAccess();
    if (accessLabel) {
      accessLabel.textContent = m.label;
    }
    const icon = document.getElementById("access-icon");
    if (icon) {
      icon.innerHTML = orchIconMarkup(m.icon, { size: "sm" });
      icon.className = `ico access-icon access-${m.id}`;
    }
    if (accessBtn) {
      accessBtn.dataset.access = accessId;
      accessBtn.title = i18n(m.hintKey);
    }
    accessMenu?.querySelectorAll("[data-access]").forEach((el) => {
      const id = el.getAttribute("data-access");
      el.classList.toggle("selected", id === accessId);
    });
    for (const [id, on] of [
      ["browser-toggle", browserOn],
      ["browser-drive-toggle", browserDriveOn],
      ["browser-eval-toggle", browserEvalOn],
    ]) {
      const toggle = document.getElementById(id);
      if (!toggle) continue;
      toggle.classList.toggle("on", on);
      toggle.setAttribute("aria-checked", on ? "true" : "false");
    }
    if (accessBtn) {
      accessBtn.title = browserOn
        ? i18n("access.browser.on", { hint: i18n(m.hintKey) })
        : i18n(m.hintKey);
    }
    host.setState({ ...(host.getState() || {}), accessId, browserOn, browserDrive: browserDriveOn, browserEval: browserEvalOn });
  }

  function statsHtml(stats) {
    if (!stats || (!stats.add && !stats.del)) return "";
    return (
      `<span class="fcc-stats">` +
      (stats.add ? `<span class="fcc-add">+${stats.add}</span>` : "") +
      (stats.del ? `<span class="fcc-del">−${stats.del}</span>` : "") +
      `</span>`
    );
  }

  function langFromPath(filePath) {
    const ext = (filePath || "").split(".").pop()?.toLowerCase() || "";
    const map = {
      go: "go",
      ts: "ts",
      tsx: "tsx",
      js: "js",
      jsx: "jsx",
      py: "py",
      rs: "rust",
      md: "md",
      json: "json",
      yml: "yaml",
      yaml: "yaml",
      css: "css",
      html: "html",
      sh: "bash",
    };
    return map[ext] || "plain";
  }
  function escapeHtml(text) {
    // Quotes must be escaped too: escaped text is interpolated into
    // attribute values (e.g. link href) — an unescaped `"` would break out
    // of the attribute (XSS defense-in-depth on top of the CSP).
    return String(text || "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  /** Only allow benign navigation schemes in model-authored links. */
  function safeLinkHref(url) {
    return /^(https?:|mailto:)/i.test(url) ? url : "";
  }

  /** A code span: closed by as many backticks as opened it. */
  const MD_CODE_SPAN = /(?<!`)(`+)(?!`)(.+?)(?<!`)\1(?!`)/g;

  /** @param {string} x Escaped text. */
  function markdownEmphasis(x) {
    return x
      .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
      .replace(/(?<!\*)\*(?![\s*])([^*\n]*[^*\s])\*(?!\*)/g, "<em>$1</em>");
  }

  /** @param {string} s */
  function markdownInline(s) {
    // Code and links are set aside, each under a mark, and put back last: the
    // rules for bold and italic must not read into them (`*.go` and `*.ts`,
    // an address with asterisks).
    const kept = [];
    const keep = (html) => `\u0000${kept.push(html) - 1}\u0000`;
    const restore = (x) => x.replace(/\u0000(\d+)\u0000/g, (_m, n) => restore(kept[n] || ""));
    let x = escapeHtml(s);
    x = x.replace(MD_CODE_SPAN, (_m, _ticks, code) =>
      keep(`<code class="md-code">${code.replace(/^ (.*[^ ].*) $/, "$1")}</code>`)
    );
    // The length is bounded because every "[a](" of an answer looks for its end.
    x = x.replace(/\[([^\[\]]+)\]\(([^)\s\u0000]{1,4096})\)/g, (_m, label, url) => {
      const href = safeLinkHref(url);
      if (!href) {
        // javascript:, command:, data: etc. — render as plain text.
        return `${label} (${url})`;
      }
      return keep(
        `<a class="md-link" href="${href}" target="_blank" rel="noopener noreferrer">${markdownEmphasis(label)}</a>`
      );
    });
    return restore(markdownEmphasis(x));
  }

  function pathLooksLikeFile(s) {
    const t = (s || "").trim();
    return /[./\\]/.test(t) || /\.[a-z0-9]{1,6}$/i.test(t);
  }

  /** @returns {{ lang?: string; path?: string; startLine?: number; endLine?: number }} */
  function parseCodeFenceMeta(openRest) {
    const raw = (openRest || "").trim();
    if (!raw) {
      return { lang: "plain" };
    }
    const gh = raw.match(/^(\d+):(\d+):(.+)$/);
    if (gh) {
      const fp = gh[3].trim();
      return { lang: langFromPath(fp), path: fp, startLine: +gh[1], endLine: +gh[2] };
    }
    const parts = raw.split(/\s+/);
    const first = parts[0] || "";
    const rest = parts.slice(1).join(" ").trim();

    /** @param {string} s */
    function parsePathLines(s) {
      const m1 = s.match(/^(.+?)\s+[Ll]ines?\s+(\d+)\s*[-–]\s*(\d+)$/);
      if (m1) {
        return { path: m1[1].trim(), startLine: +m1[2], endLine: +m1[3] };
      }
      const m2 = s.match(/^(.+?):(\d+)\s*[-–]\s*(\d+)$/);
      if (m2) {
        return { path: m2[1].trim(), startLine: +m2[2], endLine: +m2[3] };
      }
      const m3 = s.match(/^(.+?):(\d+)$/);
      if (m3) {
        return { path: m3[1].trim(), startLine: +m3[2], endLine: +m3[2] };
      }
      if (pathLooksLikeFile(s)) {
        return { path: s.trim() };
      }
      return null;
    }

    const combined = rest ? `${first} ${rest}` : first;
    const pl =
      parsePathLines(combined) ||
      parsePathLines(rest) ||
      (pathLooksLikeFile(first) && !rest ? parsePathLines(first) : null) ||
      (pathLooksLikeFile(rest) ? parsePathLines(rest) : null);

    if (pl?.path) {
      const lang =
        first && !pathLooksLikeFile(first) && first !== pl.path ? first : langFromPath(pl.path);
      return {
        lang,
        path: pl.path,
        startLine: pl.startLine,
        endLine: pl.endLine,
      };
    }
    if (first && !pathLooksLikeFile(first)) {
      return { lang: first };
    }
    return { lang: "plain" };
  }

  function codeRefTitle(filePath, startLine, endLine) {
    const base = basename(filePath);
    if (startLine && endLine && endLine !== startLine) {
      return `${base} Lines ${startLine}-${endLine}`;
    }
    if (startLine) {
      return `${base} Line ${startLine}`;
    }
    return base;
  }

  function buildCodeRefCardHtml(filePath, lang, startLine, endLine, code) {
    const title = codeRefTitle(filePath, startLine, endLine);
    return (
      `<div class="code-ref-card diff-preview-card"` +
      ` data-path="${escapeAttr(filePath)}" data-lang="${escapeAttr(lang || langFromPath(filePath))}"` +
      (startLine ? ` data-start-line="${startLine}"` : "") +
      (endLine ? ` data-end-line="${endLine}"` : "") +
      `>` +
      `<div class="diff-preview-head code-ref-head">` +
      diffExtBadgeHtml(filePath) +
      `<button type="button" class="diff-preview-name code-ref-title" title="${escapeAttr(i18n("code.open_file"))}">${escapeAttr(title)}</button>` +
      `</div>` +
      `<pre class="code-ref-body md-pre"><code>${escapeHtml(code)}</code></pre>` +
      `</div>`
    );
  }

  function bindCodeRefCard(card) {
    if (!card || card.dataset.bound === "1") {
      return;
    }
    card.dataset.bound = "1";
    const path = card.dataset.path || "";
    card.querySelector(".code-ref-title")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (!path) {
        return;
      }
      if (/** @type {MouseEvent} */ (e).shiftKey) {
        openExternalFile(path, true);
      } else {
        openExternalFile(path, true);
      }
    });
  }

  async function enhanceCodeRefCards(root) {
    if (!root) {
      return;
    }
    const cards = root.querySelectorAll(".code-ref-card:not([data-enhanced])");
    for (const card of cards) {
      card.dataset.enhanced = "1";
      bindCodeRefCard(card);
      const path = card.dataset.path || "";
      const lang = card.dataset.lang || langFromPath(path);
      const pre = card.querySelector(".code-ref-body code");
      if (!pre) {
        continue;
      }
      const code = pre.textContent || "";
      const lines = code.split("\n");
      const startLine = Number(card.dataset.startLine) || 1;
      const htmlLines = await requestHighlight(lines, lang);
      const body = document.createElement("div");
      body.className = "code-ref-body diff-preview-body";
      lines.forEach((line, idx) => {
        const row = document.createElement("div");
        row.className = "code-ref-row";
        row.innerHTML =
          `<span class="code-ref-ln">${startLine + idx}</span>` +
          `<span class="code-ref-code">${htmlLines[idx] || escapeHtml(line) || "&nbsp;"}</span>`;
        body.appendChild(row);
      });
      pre.closest(".code-ref-body")?.replaceWith(body);
    }
  }

  /** Lists and quotes nest this deep; what is deeper is shown as text. */
  const MD_MAX_DEPTH = 12;

  const MD_RULE = /^(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$/;
  const MD_HEADING = /^ {0,3}(#{1,6})(?:\s+(.*))?$/;
  // ">=" at the start of a line is a comparison: "- >= 1.20".
  const MD_QUOTE = /^\s*>(?!=) ?/;

  /** The columns of white space a line starts with; a tab goes to the next stop of four. */
  function mdIndent(line) {
    let col = 0;
    for (const ch of line) {
      if (ch.trim()) {
        break;
      }
      col += ch === "\t" ? 4 - (col % 4) : 1;
    }
    return col;
  }

  /** The line without its first `cols` columns of white space, or without all it has. */
  function mdDedent(line, cols) {
    let col = 0;
    let at = 0;
    while (col < cols && at < line.length && !line[at].trim()) {
      col += line[at] === "\t" ? 4 - (col % 4) : 1;
      at++;
    }
    return " ".repeat(Math.max(0, col - cols)) + line.slice(at);
  }

  /** @returns {{ indent: number; mark: string; info: string } | null} */
  function mdFenceOpen(line) {
    const m = /^(`{3,}|~{3,})(.*)$/.exec(line.trim());
    if (!m || (m[1][0] === "`" && m[2].includes("`"))) {
      return null;
    }
    return { indent: mdIndent(line), mark: m[1], info: m[2].trim() };
  }

  /** A fence closes on a line of nothing but its own character, as many or more. */
  function mdFenceCloses(line, fence) {
    const t = line.trim();
    return t.length >= fence.mark.length && t === fence.mark[0].repeat(t.length);
  }

  /**
   * A line that starts a list item. An item without text counts only where a
   * list is already open: "42." by itself is an answer, not an empty step.
   * @returns {{ indent: number; column: number; number: number | null; text: string } | null}
   */
  function mdListItem(line, inList) {
    const m = /^(\s*)([-*+]|\d{1,9}[.)])(?:(\s+)(.*))?$/.exec(line);
    if (!m || (!inList && !m[4]) || MD_RULE.test(line.trim())) {
      return null;
    }
    return {
      indent: mdIndent(m[1]),
      column: mdIndent(m[1] + " ".repeat(m[2].length) + (m[3] || " ")),
      number: /\d/.test(m[2]) ? parseInt(m[2], 10) : null,
      text: m[4] || "",
    };
  }

  /** The cells of a table's line. A pipe in a code span, or after "\", is text. */
  function mdCells(line) {
    return line
      .trim()
      .replace(MD_CODE_SPAN, (code) => code.replace(/\\?\|/g, "\u0000"))
      .replace(/\\\|/g, "\u0000")
      .replace(/^\|/, "")
      .replace(/\|$/, "")
      .split("|")
      .map((cell) => cell.trim().replace(/\u0000/g, "|"));
  }

  /** @returns {{ cells: string[]; classes: string[] } | null} The head of a table that starts at lines[at]. */
  function mdTableHead(lines, at) {
    const rule = (lines[at + 1] || "").trim();
    if (!lines[at].includes("|") || !rule.includes("|") || !/^[|:\-\s]+$/.test(rule)) {
      return null;
    }
    const marks = mdCells(rule);
    const cells = mdCells(lines[at]);
    if (marks.length !== cells.length || !marks.every((mark) => /^:?-+:?$/.test(mark))) {
      return null;
    }
    // By class: the page's policy refuses inline styles.
    const classes = marks.map((mark) =>
      !mark.endsWith(":") ? "" : mark.startsWith(":") ? ' class="md-center"' : ' class="md-right"'
    );
    return { cells, classes };
  }

  /** Whether lines[at] ends the paragraph or the table above it. */
  function mdStartsBlock(lines, at) {
    const line = lines[at];
    return Boolean(
      mdFenceOpen(line) ||
        MD_RULE.test(line.trim()) ||
        MD_HEADING.test(line) ||
        MD_QUOTE.test(line) ||
        mdListItem(line, false) ||
        mdTableHead(lines, at)
    );
  }

  /**
   * The list that starts at lines[start], with all that is indented under its items.
   * @returns {{ html: string; next: number }}
   */
  function mdList(lines, start, depth) {
    const first = mdListItem(lines[start], false);
    const ordered = first.number !== null;
    const items = [];
    let at = start;
    for (let item = first; item && (item.number !== null) === ordered; item = at < lines.length ? mdListItem(lines[at], true) : null) {
      const body = [item.text];
      let fence = mdFenceOpen(item.text);
      let cut = item.column;
      let blank = 0;
      let loose = false;
      for (at++; at < lines.length; at++) {
        const line = lines[at];
        if (!line.trim()) {
          blank++;
          continue;
        }
        if (!fence) {
          // Two columns are enough to belong to the item, though "1. " is
          // three wide: that is how models indent what is under a number.
          const indent = mdIndent(line);
          if (indent < item.indent + 2) {
            break;
          }
          cut = Math.min(cut, indent);
          loose = loose || blank > 0;
        }
        for (; blank > 0; blank--) {
          body.push("");
        }
        const inner = mdDedent(line, cut);
        body.push(inner);
        if (!fence) {
          fence = mdFenceOpen(inner);
        } else if (mdFenceCloses(inner, fence)) {
          fence = null;
        }
      }
      items.push(`<li>${mdBlocks(body, depth + 1, !loose)}</li>`);
    }
    // A list that something interrupted goes on from its own number.
    const from = ordered && first.number !== 1 ? ` start="${first.number}"` : "";
    const html = ordered
      ? `<ol class="md-ol"${from}>${items.join("")}</ol>`
      : `<ul class="md-ul">${items.join("")}</ul>`;
    return { html, next: at };
  }

  /** @returns {{ html: string; next: number }} */
  function mdTable(lines, start, head) {
    const row = (tag, cells) =>
      `<tr>${cells.map((cell, n) => `<${tag}${head.classes[n] || ""}>${markdownInline(cell)}</${tag}>`).join("")}</tr>`;
    const rows = [];
    let at = start + 2;
    while (at < lines.length && lines[at].includes("|") && !mdStartsBlock(lines, at)) {
      const cells = mdCells(lines[at]);
      while (cells.length < head.cells.length) {
        cells.push("");
      }
      rows.push(row("td", cells));
      at++;
    }
    const html =
      `<div class="md-table-wrap"><table class="md-table"><thead>${row("th", head.cells)}</thead>` +
      `<tbody>${rows.join("")}</tbody></table></div>`;
    return { html, next: at };
  }

  /** @returns {{ html: string; next: number }} */
  function mdFence(lines, start, fence) {
    const code = [];
    let at = start + 1;
    while (at < lines.length && !mdFenceCloses(lines[at], fence)) {
      code.push(mdDedent(lines[at], fence.indent));
      at++;
    }
    const text = code.join("\n");
    const meta = parseCodeFenceMeta(fence.info);
    const html = meta.path
      ? buildCodeRefCardHtml(meta.path, meta.lang || langFromPath(meta.path), meta.startLine, meta.endLine, text)
      : `<pre class="md-pre"><code>${escapeHtml(text)}</code></pre>`;
    // Past the closing line, if the answer has got to it.
    return { html, next: at + 1 };
  }

  /**
   * Every turn of the loop takes at least one line, whatever the line holds:
   * the paragraph at the end takes its first line without a condition. One
   * that looked like the start of another block and was none used to be
   * refused by both, and the loop never moved on.
   * @param {string[]} lines
   * @param {number} depth How many lists and quotes these lines are inside.
   * @param {boolean} tight In a list item without blank lines: its text is no paragraph.
   */
  function mdBlocks(lines, depth, tight) {
    const out = [];
    const nests = depth < MD_MAX_DEPTH;
    let at = 0;
    while (at < lines.length) {
      const line = lines[at];
      if (!line.trim()) {
        at++;
        continue;
      }
      const fence = mdFenceOpen(line);
      if (fence) {
        const block = mdFence(lines, at, fence);
        out.push(block.html);
        at = block.next;
        continue;
      }
      if (MD_RULE.test(line.trim())) {
        out.push('<hr class="md-hr">');
        at++;
        continue;
      }
      const heading = MD_HEADING.exec(line);
      if (heading) {
        const level = heading[1].length;
        const title = (heading[2] || "").trim().replace(/(^|\s)#+$/, "").trim();
        if (title) {
          out.push(`<h${level} class="md-h${level}">${markdownInline(title)}</h${level}>`);
        }
        at++;
        continue;
      }
      if (nests && MD_QUOTE.test(line)) {
        const quoted = [];
        while (at < lines.length && MD_QUOTE.test(lines[at])) {
          quoted.push(lines[at].replace(MD_QUOTE, ""));
          at++;
        }
        out.push(`<blockquote class="md-quote">${mdBlocks(quoted, depth + 1, false)}</blockquote>`);
        continue;
      }
      if (nests && mdListItem(line, false)) {
        const block = mdList(lines, at, depth);
        out.push(block.html);
        at = block.next;
        continue;
      }
      const head = mdTableHead(lines, at);
      if (head) {
        const block = mdTable(lines, at, head);
        out.push(block.html);
        at = block.next;
        continue;
      }
      const para = [line.trim()];
      at++;
      while (at < lines.length && lines[at].trim() && !mdStartsBlock(lines, at)) {
        para.push(lines[at].trim());
        at++;
      }
      const html = markdownInline(para.join(" "));
      out.push(tight ? html : `<p class="md-p">${html}</p>`);
    }
    return out.join("");
  }

  /** @param {string} raw */
  function renderMarkdownToHtml(raw) {
    // NUL marks what the renderer set aside; the model's own must not pass for it.
    const text = String(raw || "").replace(/\u0000/g, "\uFFFD");
    if (!text.trim()) {
      return "";
    }
    // Every separator "." refuses to match, not only "\n": a heading with one
    // of them left on its line is not matched as a heading.
    return mdBlocks(text.split(/\r\n|[\r\n\u2028\u2029]/), 0, false);
  }

  /** @param {HTMLElement} el @param {string} raw */
  function applyAssistantMarkdown(el, raw) {
    el.classList.add("turn-text", "md-body");
    el.innerHTML = renderMarkdownToHtml(raw);
    void enhanceCodeRefCards(el);
  }

  /** @type {number | null} */
  let mdRenderPending = null;

  /** @param {HTMLElement} el @param {string} raw */
  function scheduleAssistantMarkdown(el, raw) {
    if (mdRenderPending !== null) {
      cancelAnimationFrame(mdRenderPending);
    }
    mdRenderPending = requestAnimationFrame(() => {
      mdRenderPending = null;
      applyAssistantMarkdown(el, raw);
      followLog();
    });
  }

  function flushAssistantMarkdown() {
    if (mdRenderPending !== null) {
      cancelAnimationFrame(mdRenderPending);
      mdRenderPending = null;
    }
    if (assistantBubble) {
      applyAssistantMarkdown(assistantBubble, sanitizeAssistantStream(stripFinalEnvelope(streamRawText)));
    }
  }

  function highlightCode(line, lang) {
    let s = escapeHtml(line);
    if (lang === "plain" || !line.trim()) return s;
    const strRe = /(&quot;[^&]*?&quot;|'[^']*?'|`[^`]*?`)/g;
    const apply = (text, re, cls) => text.replace(re, (m) => `<span class="syn-${cls}">${m}</span>`);
    s = apply(s, strRe, "str");
    if (lang === "go") {
      s = apply(
        s,
        /\b(func|return|if|else|for|range|package|import|type|struct|interface|var|const|go|defer|switch|case|default|map|chan|select)\b/g,
        "kw"
      );
    } else if (lang === "ts" || lang === "tsx" || lang === "js" || lang === "jsx") {
      s = apply(
        s,
        /\b(const|let|var|function|return|if|else|for|while|import|export|from|class|interface|type|async|await|new|this)\b/g,
        "kw"
      );
    } else if (lang === "py") {
      s = apply(s, /\b(def|return|if|elif|else|for|while|import|from|class|with|as|pass|None|True|False)\b/g, "kw");
    } else if (lang === "rust") {
      s = apply(s, /\b(fn|let|mut|pub|use|struct|enum|impl|match|if|else|return|mod|crate)\b/g, "kw");
    }
    s = apply(s, /(\/\/.*$|#.*$)/g, "cm");
    return s;
  }
  function isMutatingToolBlock(block) {
    return block?.classList?.contains("kind-write") === true;
  }

  /**
   * How a finished call ended: "ok", "failed" or "skipped" (refused, or never
   * run). The core says so in the result's text rather than out of band, so
   * this is the only signal a renderer has. One the turn ended without says
   * "interrupted", under what its command had printed.
   */
  function toolCallOutcome(result) {
    const s = String(result || "").trimStart();
    if (s.startsWith("skipped: ")) return "skipped";
    if (/^error[:\s]/i.test(s) || /^\{"(error"|ok":false)/i.test(s)) return "failed";
    if (s === "interrupted" || s.endsWith("\n[interrupted]")) return "failed";
    return "ok";
  }

  /**
   * Whether two paths name one file. The core speaks in paths from the
   * project's root and a model may give the full one, so a full path matches
   * the relative one it ends with. Nothing less will do: by name alone, or by
   * the end of a relative path, src/b/x.txt was shown the diff of src/a/x.txt.
   */
  function samePath(a, b) {
    const clean = (p) => String(p || "").replace(/\\/g, "/").replace(/^(\.\/)+/, "");
    const isFull = (p) => /^([a-z]:)?\//i.test(p);
    const x = clean(a);
    const y = clean(b);
    if (!x || !y) return false;
    if (x === y) return true;
    if (isFull(x) === isFull(y)) return false;
    return isFull(x) ? x.endsWith("/" + y) : y.endsWith("/" + x);
  }

  /** The file's change as the core computed it. @param {string} filePath */
  function coreDiffForPath(filePath) {
    if (!filePath) return null;
    // Changes already written to disk come second. The core computes the same
    // before/after it computes for a dry run, so a turn that applies as it goes
    // shows the same diff as one that waits for approval. Without this the
    // block falls back to what it can rebuild from the call's arguments — for
    // `write` that is before="" and a rewritten file renders as entirely new
    // lines.
    for (const known of [pendingState.diff, appliedDiffs]) {
      const hit = known.find((d) => samePath(d.path, filePath));
      if (hit) return hit;
    }
    return null;
  }

  /**
   * What an edit's card shows: the file's change, or while the core has not
   * told it, what this call asked for. Not what another call asked for: two
   * edits of one file both showed the first.
   */
  function blockDiff(block) {
    const path = block.dataset.filePath || "";
    const known = coreDiffForPath(path);
    if (known) return known;
    if (block.dataset.diffBefore === undefined && block.dataset.diffAfter === undefined) return null;
    return { path, before: block.dataset.diffBefore || "", after: block.dataset.diffAfter || "" };
  }

  function extractDiffFromTool(name, argsRaw, result) {
    const path = toolPathFromArgs(name, argsRaw, result || "");
    if (!path) {
      return null;
    }
    const args = parseToolArgs(argsRaw);
    const n = (name || "").toLowerCase();
    if (n === "write" || n === "fs.write" || n === "file.write_atomic") {
      const content = typeof args.content === "string" ? args.content : "";
      return { path, before: "", after: content };
    }
    if (n === "edit" || n === "fs.edit") {
      const search = typeof args.search === "string" ? args.search : "";
      const replace = typeof args.replace === "string" ? args.replace : "";
      if (search || replace) {
        return { path, before: search, after: replace };
      }
    }
    return null;
  }

  function rememberBlockDiff(block, before, after) {
    if (!block) return;
    block.dataset.diffBefore = before || "";
    block.dataset.diffAfter = after || "";
  }

  function syncToolDiffStats() {
    for (const block of toolBlocks.values()) {
      if (!isMutatingToolBlock(block)) continue;
      const diff = blockDiff(block);
      if (!diff) continue;
      const stats = countDiffStats(diff.before, diff.after);
      const el = block.querySelector(".tool-stats");
      if (el) el.innerHTML = statsHtml(stats);
    }
  }

  /** Upgrade write/edit tool blocks to Cursor-style inline diff when pending data arrives. */
  async function syncToolDiffPreviews() {
    syncToolDiffStats();
    const jobs = [];
    for (const block of toolBlocks.values()) {
      if (!isMutatingToolBlock(block)) continue;
      const fp = block.dataset.filePath || "";
      if (!fp) continue;
      const diff = blockDiff(block);
      if (!diff || (!diff.before && !diff.after)) continue;
      block.querySelector(".file-change-card")?.remove();
      jobs.push(attachInlineToolDiff(block, fp, diff.before || "", diff.after || ""));
    }
    if (jobs.length) {
      await Promise.all(jobs);
    }
  }

  function attachToolDiffShell(block, filePath) {
    if (!block || !filePath) return;
    if (block.querySelector(".tool-diff-body.diff-preview-card")) return;
    block.querySelector(".file-change-card")?.remove();
    block.querySelector(".tool-head")?.remove();
    const body = block.querySelector(".tool-body");
    const diffWrap = document.createElement("div");
    diffWrap.className = "tool-body tool-diff-body diff-preview-card";
    const head = document.createElement("div");
    head.className = "diff-preview-head";
    head.innerHTML =
      diffExtBadgeHtml(filePath) +
      diffNameHtml(filePath) +
      `<span class="tool-diff-pending">…</span>`;
    const lines = document.createElement("div");
    lines.className = "diff-preview-body tool-diff-pending-body";
    lines.textContent = i18n("diff.loading");
    diffWrap.appendChild(head);
    diffWrap.appendChild(lines);
    head.querySelector(".diff-preview-name")?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      const d = blockDiff(block);
      openDiffMessage(filePath, d?.before || "", d?.after || "", /** @type {MouseEvent} */ (e).shiftKey);
    });
    if (body) {
      body.replaceWith(diffWrap);
    } else {
      block.appendChild(diffWrap);
    }
    block.classList.add("write-card-only");
  }

  /** Nothing waits for review in the chat on screen. */
  function clearPending() {
    pendingState = NO_PENDING;
    pendingExpanded = false;
    diffReviewCursor = 0;
    renderPendingBar();
  }

  /** Whose edits a click on the bar settles, for the host. */
  function pendingOwner() {
    const owner = {};
    if (pendingState.sessionId) owner.sessionId = pendingState.sessionId;
    if (pendingState.projectId) owner.projectId = pendingState.projectId;
    return owner;
  }

  function renderPendingBar() {
    const n = pendingState.diff.length || pendingState.ops.length;
    if (!pendingBar) return;
    if (!n && !pendingState.unlisted) {
      pendingBar.classList.add("hidden");
      return;
    }
    pendingBar.classList.remove("hidden");
    const fileCount = pendingState.diff.length;
    let add = 0;
    let del = 0;
    for (const d of pendingState.diff) {
      const s = countDiffStats(d.before, d.after);
      add += s.add || 0;
      del += s.del || 0;
    }
    if (pendingLabel) {
      pendingLabel.innerHTML =
        escapeAttr(!n ? i18n("pending.unlisted") : fileCount ? i18n("pending.files_changed", { n: fileCount }) : i18n("pending.changes", { n })) +
        diffStatsHtml({ add, del });
    }
    ensurePendingToggle();
    // Nothing to unfold when the files are not known.
    document.getElementById("pending-toggle-btn")?.classList.toggle("hidden", !n);
    pendingBar.classList.toggle("collapsed", !pendingExpanded);
    if (pendingExpanded) {
      renderPendingReviewList();
    }
  }

  /** The bar's show/hide button beside Apply and Discard. */
  function ensurePendingToggle() {
    if (!pendingLabel) return;
    const btn = document.getElementById("pending-toggle-btn");
    if (!btn) return;
    if (!btn.dataset.bound) {
      btn.dataset.bound = "1";
      btn.addEventListener("click", () => {
        pendingExpanded = !pendingExpanded;
        renderPendingBar();
      });
      pendingLabel.addEventListener("click", () => btn.click());
    }
    // The set's icons, not ▾ ✓ ✗: font glyphs come out at a different size
    // and weight in every font and sat crooked in their boxes.
    btn.innerHTML = pendingExpanded
      ? orchIconMarkup("chevron-up", { size: "sm" })
      : orchIconMarkup("chevron-down", { size: "sm" });
    const applyBtn = document.getElementById("pending-apply-btn");
    if (applyBtn && !applyBtn.querySelector("svg")) applyBtn.innerHTML = orchIconMarkup("check", { size: "sm" });
    const rejectBtn = document.getElementById("pending-reject-btn");
    if (rejectBtn && !rejectBtn.querySelector("svg")) rejectBtn.innerHTML = orchIconMarkup("close", { size: "sm" });
    btn.title = i18n(pendingExpanded ? "pending.collapse" : "pending.expand");
    btn.setAttribute("aria-label", btn.title);
    btn.setAttribute("aria-expanded", String(pendingExpanded));
  }

  // Access "Auto" is the person's word that the agent writes and runs without
  // asking. A turn keeps the flags it was sent with, so switching to Auto in
  // the middle of one changed nothing: the bar kept asking to accept every
  // edit. Under Auto the bar settles what the running turn did — and only
  // that: an edit left waiting from before is the person's to decide, as it is
  // when the turn itself writes to disk.
  function maybeAutoApplyPending() {
    if (accessId !== "auto" || !(pendingState.ops.length || pendingState.diff.length)) return;
    // null: a core before protocol 27, which does not say whose edits these are.
    const own = pendingState.turnPaths;
    if (own && !own.length) return;
    // auto: no "changes applied" line per edit — under Auto that is every edit.
    host.postMessage({ type: "applyPending", auto: true, ...pendingOwner(), ...(own ? { paths: own } : {}) });
  }

  /**
   * A command's consent under Auto is already given. Auto answers these kinds
   * and no other, so a kind the core adds later is asked about. "taint" must
   * never join them: the turn has read text someone else wrote, and the core
   * asks because the command may be that text's idea and not the person's. Nor
   * may "risk": it is what the turn's access level leaves to the person.
   * @param {any} request
   */
  function autoApprovesPermission(request) {
    const kind = request && request.kind;
    return accessId === "auto" && (!kind || kind === "exec");
  }

  function diffExtBadgeHtml(filePath) {
    const ext = fileExtLabel(filePath || "");
    const lang = langFromPath(filePath || "");
    return `<span class="diff-ext-badge lang-${escapeAttr(lang)}">${escapeAttr(ext)}</span>`;
  }

  /** The file's name, then its folder in grey: a card names the file at a
   *  glance and still tells two index.html apart. */
  function diffNameHtml(filePath) {
    const p = String(filePath || "").replace(/\\/g, "/");
    const name = basename(p) || "file";
    const dir = p.length > name.length ? p.slice(0, p.length - name.length).replace(/\/+$/, "") : "";
    return (
      `<button type="button" class="diff-preview-name" title="${escapeAttr((p ? p + " — " : "") + i18n("diff.open_file"))}">${escapeAttr(name)}</button>` +
      (dir ? `<span class="diff-preview-dir">${escapeAttr(dir)}</span>` : "")
    );
  }

  // A card in the chat shows the first few changed lines and folds the rest:
  // a new 200-line file was a wall of green between two sentences.
  const DIFF_FOLD_ROWS = 6;

  function applyDiffFold(block, card, lines, stats) {
    card.querySelector(".diff-fold-btn")?.remove();
    const rows = lines.querySelectorAll(".diff-u-row").length;
    const total = Math.max(rows, (stats?.add || 0) + (stats?.del || 0));
    // Folding away one or two lines costs a click and saves nothing.
    const foldable = rows > DIFF_FOLD_ROWS + 2;
    const open = block.dataset.diffOpen === "1";
    card.classList.toggle("folded", foldable && !open);
    if (!foldable) return;
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "diff-fold-btn";
    btn.textContent = open ? i18n("diff.fold") : i18n("diff.unfold", { n: total - DIFF_FOLD_ROWS });
    btn.setAttribute("aria-expanded", String(open));
    btn.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
      block.dataset.diffOpen = open ? "0" : "1";
      applyDiffFold(block, card, lines, stats);
    });
    card.appendChild(btn);
    if (!lines.dataset.foldBound) {
      lines.dataset.foldBound = "1";
      lines.addEventListener("click", () => {
        if (card.classList.contains("folded")) card.querySelector(".diff-fold-btn")?.click();
      });
    }
  }

  function diffStatsHtml(stats) {
    if (!stats || (!stats.add && !stats.del)) return "";
    return (
      `<span class="fcc-stats">` +
      (stats.add ? `<span class="fcc-add">+${stats.add}</span>` : "") +
      (stats.del ? `<span class="fcc-del">−${stats.del}</span>` : "") +
      `</span>`
    );
  }

  async function renderPendingReviewList() {
    if (!pendingReviewListEl) return;
    bindPendingReviewListEvents();
    pendingReviewListEl.innerHTML = "";
    if (!pendingState.diff.length) {
      return;
    }
    // Two overlapping draws (pending data twice in quick succession) each
    // appended the whole list; a draw that a newer one replaced stops.
    const draw = {};
    pendingReviewListEl._draw = draw;
    for (let idx = 0; idx < pendingState.diff.length; idx++) {
      if (pendingReviewListEl._draw !== draw) return;
      const d = pendingState.diff[idx];
      const stats = countDiffStats(d.before, d.after);
      const item = document.createElement("div");
      item.className = "pending-review-item diff-preview-card";
      item.setAttribute("data-idx", String(idx));
      if (idx === diffReviewCursor) item.classList.add("selected");

      const head = document.createElement("div");
      head.className = "diff-preview-head";
      head.innerHTML =
        diffExtBadgeHtml(d.path || "") +
        diffNameHtml(d.path || "") +
        diffStatsHtml(stats) +
        // Per-file decisions, the same two the a/x keys make. Without them the
        // only discoverable choice is all-or-nothing on the bar below.
        `<span class="pending-item-acts">` +
        `<button type="button" class="pending-item-act pending-item-keep" data-act="keep" title="${escapeAttr(i18n("diff.keep_title"))}">${escapeAttr(i18n("diff.keep"))}</button>` +
        `<button type="button" class="pending-item-act pending-item-drop" data-act="drop" title="${escapeAttr(i18n("diff.drop_title"))}">${escapeAttr(i18n("diff.drop"))}</button>` +
        `</span>`;

      const body = document.createElement("div");
      body.className = "diff-preview-body";

      item.appendChild(head);
      item.appendChild(body);
      pendingReviewListEl.appendChild(item);
      await renderUnifiedDiffLines(body, d.before || "", d.after || "", d.path || "", 14);
      if (idx === diffReviewCursor) {
        item.scrollIntoView({ block: "nearest", behavior: "smooth" });
      }
    }
  }

  // Both take an optional file list. Without one the host applies or rejects
  // the whole turn (the bar's two buttons); with one it settles just those
  // files and the core hands back what is still pending, so a reviewer can
  // keep the good edits of a turn and throw away the bad one.
  function applyPendingChanges(paths) {
    host.postMessage({ type: "applyPending", ...pendingOwner(), ...(paths && paths.length ? { paths } : {}) });
  }

  function discardPendingChanges(paths) {
    host.postMessage({ type: "discardPending", ...pendingOwner(), ...(paths && paths.length ? { paths } : {}) });
  }

  /** Apply or reject the file the review cursor is on. */
  function settleSelectedPendingFile(apply) {
    const d = pendingState.diff[diffReviewCursor];
    const path = d && d.path ? String(d.path) : "";
    if (!path) return;
    // The cursor stays put: the list shrinks under it, so the next file slides
    // into the selected slot and a reviewer can hold the key down.
    if (apply) applyPendingChanges([path]);
    else discardPendingChanges([path]);
  }

  /**
   * Both sides of a diff as lines. An empty side has none — a new file is all
   * "+", without a "−" for a blank line that never was — and the line break
   * that ends a file starts no line after it. It is kept as one only where the
   * sides differ in it, so that a break that came or went still shows.
   */
  function diffSides(before, after) {
    const ended = [before, after].every((t) => !t || t.endsWith("\n"));
    return [before, after].map((t) => (t ? (ended ? t.slice(0, -1) : t).split("\n") : []));
  }

  function countDiffStats(before, after) {
    const [bLines, aLines] = diffSides(before, after);
    const freq = new Map();
    for (const line of bLines) {
      freq.set(line, (freq.get(line) || 0) + 1);
    }
    let add = 0;
    for (const line of aLines) {
      const c = freq.get(line) || 0;
      if (c > 0) {
        freq.set(line, c - 1);
      } else {
        add++;
      }
    }
    let del = 0;
    for (const c of freq.values()) {
      del += c;
    }
    return { add, del };
  }

  function toolBlockKey(msg) {
    const id = msg.toolCallId || `${msg.toolName}-${msg.step ?? toolBlocks.size}`;
    if (msg.scope === "child" && msg.taskId) {
      return `${msg.taskId}:${id}`;
    }
    return id;
  }

  function requestHighlight(lines, lang) {
    const requestId = `hl-${++highlightSeq}`;
    return new Promise((resolve) => {
      highlightWaiters.set(requestId, resolve);
      host.postMessage({
        type: "highlightCode",
        requestId,
        language: lang || "plaintext",
        lines: Array.isArray(lines) ? lines : [],
      });
      setTimeout(() => {
        if (highlightWaiters.has(requestId)) {
          highlightWaiters.delete(requestId);
          resolve(lines.map((l) => escapeHtml(String(l || ""))));
        }
      }, 8000);
    });
  }

  /** Myers-style line alignment for side-by-side diff panes. */
  function alignDiffLines(before, after) {
    const [a, b] = diffSides(before, after);
    const n = a.length;
    const m = b.length;
    const dp = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) {
        dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
      }
    }
    const rows = [];
    let i = 0;
    let j = 0;
    while (i < n || j < m) {
      if (i < n && j < m && a[i] === b[j]) {
        rows.push({ type: "same", left: a[i], right: b[j], leftNum: i + 1, rightNum: j + 1 });
        i++;
        j++;
      } else if (i < n && (j >= m || dp[i + 1][j] >= dp[i][j + 1])) {
        // On a tie the old line goes first: a replaced line reads − then +.
        rows.push({ type: "del", left: a[i], leftNum: i + 1 });
        i++;
      } else if (j < m) {
        rows.push({ type: "add", right: b[j], rightNum: j + 1 });
        j++;
      }
    }
    return rows;
  }

  async function renderDiffPanes(before, after, lang) {
    if (!diffPaneBefore || !diffPaneAfter) return;
    const rows = alignDiffLines(before, after);
    const leftLines = rows.map((r) => (r.type === "add" ? "" : r.left ?? ""));
    const rightLines = rows.map((r) => (r.type === "del" ? "" : r.right ?? ""));
    const [leftHtml, rightHtml] = await Promise.all([
      requestHighlight(leftLines, lang),
      requestHighlight(rightLines, lang),
    ]);
    diffPaneBefore.innerHTML = "";
    diffPaneAfter.innerHTML = "";
    rows.forEach((r, idx) => {
      const lRow = document.createElement("div");
      lRow.className = "diff-sbs-row" + (r.type === "del" ? " del" : r.type === "same" ? " same" : " empty");
      lRow.innerHTML =
        `<span class="diff-ln">${r.leftNum || ""}</span>` +
        `<span class="diff-code">${leftHtml[idx] || "&nbsp;"}</span>`;
      diffPaneBefore.appendChild(lRow);
      const rRow = document.createElement("div");
      rRow.className = "diff-sbs-row" + (r.type === "add" ? " add" : r.type === "same" ? " same" : " empty");
      rRow.innerHTML =
        `<span class="diff-ln">${r.rightNum || ""}</span>` +
        `<span class="diff-code">${rightHtml[idx] || "&nbsp;"}</span>`;
      diffPaneAfter.appendChild(rRow);
    });
  }

  function showDiffViewer(path, before, after, language) {
    if (!diffViewer) return;
    diffViewerState = { path: path || "", before: before || "", after: after || "" };
    if (diffViewerTitle) {
      diffViewerTitle.textContent = basename(path) || path || "Diff";
      diffViewerTitle.title = path || "";
    }
    diffViewer.classList.remove("hidden");
    void renderDiffPanes(before, after, language || langFromPath(path));
  }

  function hideDiffViewer() {
    diffViewer?.classList.add("hidden");
  }

  function openExternalFile(filePath, focus) {
    if (!filePath) return;
    host.postMessage({ type: "openFile", path: filePath, focus: Boolean(focus) });
  }

  function openDiffMessage(path, before, after, sideBySide) {
    host.postMessage({
      type: "openDiff",
      path,
      before: before || "",
      after: after || "",
      focus: !sideBySide,
      sideBySide: Boolean(sideBySide),
    });
  }
  /** Canonical Orchestra tier label (L1–L5) from a legacy band name. */
  function subagentTierLabel(tier) {
    const t = String(tier || "").trim();
    if (!t) return "";
    if (/^L[1-5]$/i.test(t)) return t.toUpperCase();
    const map = { planner: "L5", lead: "L4", complex: "L3", focused: "L3", micro: "L1", explore: "L2" };
    return map[t.toLowerCase()] || "";
  }

  /**
   * Worker goals are often raw WorkOrder JSON ('{ "intent": "...", ... }').
   * Extract the human field instead of showing the JSON blob.
   */
  function humanizeTaskLabel(text) {
    const t = String(text || "").trim();
    if (!t.startsWith("{")) return t;
    try {
      const o = JSON.parse(t);
      const s = o.intent || o.goal || o.title || o.description || o.task_id || "";
      if (s) return String(s).trim();
    } catch {
      // Partial/invalid JSON — best-effort regex extraction.
      const m = t.match(/"(?:intent|goal|title|description)"\s*:\s*"((?:[^"\\]|\\.)*)/);
      if (m && m[1]) return m[1].replace(/\\"/g, '"');
    }
    return t;
  }

  function upsertSubagentTask(taskId, fields) {
    if (!taskId) return;
    const prev =
      subagentByTask.get(taskId) ||
      ({
        taskId,
        type: "agent",
        label: taskId,
        status: "running",
        toolCount: 0,
      });
    Object.assign(prev, fields);
    subagentByTask.set(taskId, prev);
    let idx = subagents.findIndex((s) => s.taskId === taskId);
    if (idx < 0 && prev.parentToolCallId) {
      // Upgrade the generic tool-call row (created on task/task_spawn start)
      // in place instead of appending a duplicate.
      idx = subagents.findIndex((s) => !s.taskId && s.id === prev.parentToolCallId);
    }
    const row = {
      id: prev.parentToolCallId || taskId,
      taskId,
      type: prev.type,
      label: prev.label,
      tier: prev.tier,
      model: prev.model,
      agent: prev.agent,
      waitingFor: prev.waitingFor,
      waitReason: prev.waitReason,
      status: prev.status,
      error: prev.error,
      goal: prev.goal,
      result: prev.result,
      parentTaskId: prev.parentTaskId,
      depth: prev.depth,
      startedAt: prev.startedAt,
      endedAt: prev.endedAt,
      lessonPromote: prev.lessonPromote,
      playbookPromote: prev.playbookPromote,
      parentToolCallId: prev.parentToolCallId,
      toolsEl: prev.toolsEl,
      toolCount: prev.toolCount,
    };
    if (idx >= 0) subagents[idx] = row;
    else subagents.push(row);
    renderSubagents();
  }

  function ensureSubagentToolsHost(taskId, parentToolCallId) {
    const node = subagentByTask.get(taskId);
    if (!node || node.toolsEl) return node?.toolsEl;
    const parentBlock = parentToolCallId ? toolBlocks.get(parentToolCallId) : null;
    if (parentBlock) {
      let host = parentBlock.querySelector(".subagent-tools");
      if (!host) {
        host = document.createElement("div");
        host.className = "subagent-tools";
        host.dataset.taskId = taskId;
        parentBlock.appendChild(host);
      }
      node.toolsEl = host;
      return host;
    }
    if (!messagesEl) return undefined;
    const panel = document.createElement("div");
    panel.className = "subagent-panel";
    panel.dataset.taskId = taskId;
    const tierL = subagentTierLabel(node.tier);
    const tierHtml = tierL
      ? `<span class="subagent-tier subagent-tier-${tierL.toLowerCase()}" title="${escapeAttr(node.model || "")}">${tierL}</span>`
      : "";
    panel.innerHTML =
      `<div class="subagent-panel-head">` +
      `<span class="subagent-type">${escapeAttr(node.type || "agent")}</span>` +
      tierHtml +
      `<span class="subagent-label">${escapeAttr(node.label || taskId)}</span>` +
      `</div>`;
    const host = document.createElement("div");
    host.className = "subagent-tools";
    panel.appendChild(host);
    messagesEl.appendChild(panel);
    node.toolsEl = host;
    return host;
  }

  function handleChildLifecycle(msg) {
    const taskId = msg.taskId || "";
    if (!taskId) return;
    if (msg.phase === "started") {
      const label = humanizeTaskLabel(msg.content || "");
      upsertSubagentTask(taskId, {
        parentToolCallId: msg.parentToolCallId,
        parentTaskId: msg.parentTaskId || "",
        depth: Number(msg.depth) || 0,
        type: msg.subagentType || "agent",
        tier: msg.tier || "",
        model: msg.model || "",
        agent: msg.agent || "",
        waitingFor: [],
        waitReason: "",
        label: label.length > 48 ? label.slice(0, 45) + "…" : label || taskId,
        goal: label,
        startedAt: msg.at || Date.now(),
        endedAt: 0,
        status: "running",
        toolCount: 0,
      });
      // A chat rebuilt from its log already has its blocks; no panel of its own.
      if (!msg.quiet) ensureSubagentToolsHost(taskId, msg.parentToolCallId);
    } else if (msg.phase === "queued") {
      // Held back until the tasks whose files it overlaps are through.
      const patch = {
        status: "waiting",
        waitingFor: Array.isArray(msg.waitingFor) ? msg.waitingFor.map(String) : [],
        waitReason: String(msg.reason || ""),
      };
      if (msg.parentToolCallId) patch.parentToolCallId = msg.parentToolCallId;
      upsertSubagentTask(taskId, patch);
    } else if (msg.phase === "done") {
      // "incomplete" was stopped with work left. What is not known to have
      // ended well did not: "timeout", "cancelled" and whatever comes later.
      const st = msg.status === "done" || msg.status === "incomplete" ? msg.status : "error";
      const patch = { status: st, endedAt: msg.at || Date.now(), waitingFor: [], waitReason: "" };
      if (msg.result) patch.result = String(msg.result);
      if (st !== "done") {
        patch.error = String(msg.error || (st === "error" && msg.status !== "error" && msg.status) || "");
      }
      const lessonHint = String(msg.lessonPromoteSuggestion || "").trim();
      const playbookHint = String(msg.playbookPromoteSuggestion || "").trim();
      if (lessonHint) patch.lessonPromote = lessonHint;
      if (playbookHint) patch.playbookPromote = playbookHint;
      upsertSubagentTask(taskId, patch);
      const hints = [];
      if (lessonHint) hints.push("lesson_promote");
      if (playbookHint) hints.push("playbook_promote");
      if (hints.length && !msg.quiet) {
        appendMsg("system", i18n("subagents.learning", { hints: hints.join(", ") }));
      }
    }
  }

  function resetTurnState() {
    assistantTurn = null;
    assistantTurnInner = null;
    assistantBubble = null;
    streamRawText = "";
    toolTraceEl = null;
    toolTraceSummary = null;
    reasoningDetails = null;
    reasoningBody = null;
    reasoningStarted = 0;
    turnToolCount = { read: 0, search: 0, write: 0, other: 0 };
    turnToolFirstStart = 0;
    turnToolLastEnd = 0;
    stepTexts = [];
    turnNotices = new Set();
  }

  /**
   * Draw saved messages while a turn may be running: what it says next goes on
   * in its own answer, and what its calls answer goes to its own calls, though
   * an old call had the same id.
   * @param {() => void} draw
   */
  function besideRunningTurn(draw) {
    flushAssistantMarkdown();
    const turn = [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl, toolTraceSummary];
    const thought = [reasoningDetails, reasoningBody, reasoningStarted];
    const calls = [turnToolCount, turnToolFirstStart, turnToolLastEnd];
    const said = [stepTexts, turnNotices];
    const blocks = [...toolBlocks];
    const args = [...toolArgs];
    const lead = { ...saLead };
    resetTurnState();
    draw();
    [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl, toolTraceSummary] = turn;
    [reasoningDetails, reasoningBody, reasoningStarted] = thought;
    [turnToolCount, turnToolFirstStart, turnToolLastEnd] = calls;
    [stepTexts, turnNotices] = said;
    blocks.forEach(([id, block]) => toolBlocks.set(id, block));
    args.forEach(([id, raw]) => toolArgs.set(id, raw));
    Object.assign(saLead, lead);
  }

  // noteTurnToolStart/End track the group's wall clock. The TUI's tool group
  // shows this in its footer (ui/tui/view/tool_group.go); without it the
  // webview could say a turn ran nine tools but never how long that cost.
  function noteTurnToolStart() {
    if (!turnToolFirstStart) {
      turnToolFirstStart = Date.now();
    }
  }

  function noteTurnToolEnd() {
    turnToolLastEnd = Date.now();
    updateToolTraceSummary();
  }

  /** @returns {HTMLElement | null} */
  function ensureTurn() {
    if (assistantTurnInner) {
      return assistantTurnInner;
    }
    if (!messagesEl) {
      return null;
    }
    assistantTurn = document.createElement("div");
    assistantTurn.className = "msg assistant-turn";
    assistantTurnInner = document.createElement("div");
    assistantTurnInner.className = "turn-inner";
    assistantTurn.appendChild(assistantTurnInner);
    messagesEl.appendChild(assistantTurn);
    followLog();
    return assistantTurnInner;
  }

  function commitPreToolText() {
    flushAssistantMarkdown();
    if (!assistantBubble) {
      streamRawText = "";
      return;
    }
    const visible = sanitizeAssistantStream(stripFinalEnvelope(streamRawText)).trim();
    if (!visible) {
      assistantBubble.remove();
      assistantBubble = null;
      streamRawText = "";
      return;
    }
    assistantBubble.classList.add("turn-text-segment");
    stepTexts.push(assistantBubble);
    assistantBubble = null;
    streamRawText = "";
  }

  /**
   * A step of the turn ended: what the next one says is a paragraph of its
   * own. The words of an answer the core refused (a path it could not find, an
   * open checklist) go: the model answers again.
   * @param {boolean} invalid
   */
  function endStep(invalid) {
    commitPreToolText();
    finalizeReasoningSummary();
    if (invalid) {
      for (const el of stepTexts) el.remove();
    }
    stepTexts = [];
  }

  /** What is drawn next belongs below what is there, not into it. */
  function closeAnswer() {
    commitPreToolText();
    finalizeReasoningSummary();
    settleToolTrace();
    resetTurnState();
  }

  // Housekeeping the core tells of in words of its own: news, not a failure.
  // The rest of a turn's notices are what went wrong, in the core's words.
  const NOTICE_LINES = [
    ["CONTEXT_PRESSURE", "notice.context_nearly_full"],
    ["CONTEXT_COMPACTED", "notice.compaction_done"],
    ["контекст переполнен", "notice.compaction"],
    ["MAX_STEPS", "notice.max_steps"],
    ["the turn was stopped", "turn.stopped"],
  ];

  /**
   * One line about the turn itself, where it happened: live from the event,
   * and from the saved answer alike (uimodel.noticeOf in the core reads an
   * event the same way).
   * @param {string} kind "info", "retry", "error"; "" for an event, which has none
   * @param {string} raw the core's own text
   */
  function drawNotice(kind, raw) {
    const text = String(raw || "").trim();
    if (!text || text.includes("Model returned an empty response") || turnNotices.has(text)) {
      return;
    }
    turnNotices.add(text);
    // It happened after what stands above it, and the answer goes on below.
    commitPreToolText();
    finalizeReasoningSummary();
    const known = NOTICE_LINES.find(([start]) => text.startsWith(start));
    const moved = /^mode: (\S+) → (\S+)$/.exec(text);
    let line = text;
    if (known) line = i18n(known[1], { detail: text });
    else if (moved) line = i18n("mode.switched", { from: modeName(moved[1]), to: modeName(moved[2]) });
    appendMsg(known || kind === "info" || kind === "success" ? "system" : "error", line);
  }

  /** @param {string} id */
  function modeName(id) {
    return (MODES.find((m) => m.id === id) || { label: id }).label;
  }

  /** @returns {HTMLElement | null} */
  function ensureToolTraceList() {
    const inner = ensureTurn();
    if (!inner) {
      return null;
    }
    if (!toolTraceEl) {
      toolTraceEl = document.createElement("details");
      toolTraceEl.className = "tool-trace trace-details";
      toolTraceSummary = document.createElement("summary");
      toolTraceSummary.className = "trace-summary";
      toolTraceSummary.textContent = i18n("turn.running_tools");
      const list = document.createElement("div");
      list.className = "tool-trace-list";
      toolTraceEl.appendChild(toolTraceSummary);
      toolTraceEl.appendChild(list);
      inner.appendChild(toolTraceEl);
      // Open while the turn works: the rows are what the person watches.
      toolTraceEl.open = true;
    }
    return toolTraceEl.querySelector(".tool-trace-list");
  }

  function bumpToolTraceCount(name) {
    const kind = toolKind(name);
    if (kind === "read" || kind === "list") {
      turnToolCount.read++;
    } else if (kind === "search" || kind === "glob") {
      turnToolCount.search++;
    } else if (kind === "write") {
      turnToolCount.write++;
    } else {
      turnToolCount.other++;
    }
    updateToolTraceSummary();
  }

  // A finished group stays open when it is short enough to read at a glance;
  // a long one folds to its "N tool calls" line. Thoughts do not count.
  const TRACE_OPEN_MAX_CALLS = 12;

  function settleToolTrace() {
    if (!toolTraceEl) return;
    const calls = toolTraceEl.querySelectorAll(".tool-trace-list > .tool-block:not(.think-row)").length;
    toolTraceEl.open = calls <= TRACE_OPEN_MAX_CALLS;
  }

  function updateToolTraceSummary() {
    if (!toolTraceSummary) {
      return;
    }
    // "8 tool calls": the count is the one thing the folded group has to say;
    // the per-kind breakdown ("Explored 3 reads, 2 searches, 1 tool") is
    // what the rows below already show. A group of thoughts and no tools is
    // named by the thinking.
    const n = turnToolCount.read + turnToolCount.search + turnToolCount.write + turnToolCount.other;
    toolTraceSummary.textContent = n ? i18nCount("trace.calls", n) : i18n("reason.brief");
  }

  /**
   * A "Think · …" row in the turn's trace, between the tool calls it led to.
   * The model's reasoning used to be one fold above all the tools, so what
   * it thought before the fifth call sat four rows away from that call.
   * One line, ellipsised; a click shows the whole of it.
   * @param {string=} text a whole thought (restored history)
   * @returns {HTMLElement | null}
   */
  function makeThinkRow(text) {
    const list = ensureToolTraceList();
    if (!list) return null;
    const row = document.createElement("div");
    row.className = "tool-block done think-row";
    const head = document.createElement("button");
    head.type = "button";
    head.className = "tool-head";
    head.innerHTML =
      `<span class="tool-icon">${orchIconMarkup("think", { size: "sm" })}</span>` +
      `<span class="tool-label"><span class="tr-name"></span><span class="tr-detail"></span></span>`;
    const nameEl = head.querySelector(".tr-name");
    if (nameEl) nameEl.textContent = i18n("think.label");
    const body = document.createElement("pre");
    body.className = "trace-body think-body hidden";
    head.addEventListener("click", () => {
      body.classList.toggle("hidden");
      head.classList.toggle("open");
    });
    row.appendChild(head);
    row.appendChild(body);
    list.appendChild(row);
    if (text) {
      body.textContent = text;
      setThinkLine(row, false);
    }
    updateToolTraceSummary();
    return row;
  }

  /** The row's one line: the start of the thought, or its newest words while it streams. */
  function setThinkLine(row, live) {
    const body = row.querySelector(".think-body");
    const detail = row.querySelector(".tr-detail");
    if (!body || !detail) return;
    const flat = (body.textContent || "").replace(/\s+/g, " ").trim();
    detail.textContent = live && flat.length > 240 ? "…" + flat.slice(-240) : flat;
  }

  /** @returns {HTMLElement | null} the body of the thought being streamed. */
  function ensureReasoning() {
    if (!reasoningDetails) {
      reasoningDetails = makeThinkRow();
      reasoningBody = reasoningDetails ? reasoningDetails.querySelector(".think-body") : null;
      if (!reasoningStarted) reasoningStarted = Date.now();
    }
    return reasoningBody;
  }

  /** Streamed reasoning: the text goes into the open thought's row. */
  function appendReasoning(chunk) {
    // What it says after this thought is said below it.
    if (assistantBubble) commitPreToolText();
    const body = ensureReasoning();
    if (!body || !reasoningDetails) return;
    body.textContent = (body.textContent || "") + chunk;
    setThinkLine(reasoningDetails, true);
  }

  /** A tool call or the answer began: the thought before it is done. */
  function finalizeReasoningSummary() {
    if (!reasoningDetails || !reasoningBody) {
      reasoningDetails = null;
      reasoningBody = null;
      return;
    }
    if (!(reasoningBody.textContent || "").trim()) {
      reasoningDetails.remove();
    } else {
      setThinkLine(reasoningDetails, false);
    }
    reasoningDetails = null;
    reasoningBody = null;
  }

  function messagesHostFor(msg) {
    if (msg.scope === "child" && msg.taskId) {
      const node = subagentByTask.get(msg.taskId);
      if (node) {
        if (!node.toolsEl) {
          ensureSubagentToolsHost(msg.taskId, msg.parentToolCallId || node.parentToolCallId);
        }
        if (node.toolsEl) return node.toolsEl;
      }
    }
    // Write/edit diffs stay in the main turn stream — never inside collapsed tool trace.
    if (toolKind(msg.toolName) === "write") {
      return ensureTurn();
    }
    return ensureToolTraceList() || messagesEl;
  }

  function bindWriteToolHead(block, head) {
    head.classList.add("tool-head-write");
    const chev = head.querySelector(".tool-chev");
    if (chev) chev.remove();
    head.addEventListener("click", (e) => {
      if (e.target.closest?.(".diff-preview-name")) return;
      const fp = block.dataset.filePath || "";
      if (!fp) return;
      const d = blockDiff(block);
      e.preventDefault();
      openDiffMessage(fp, d?.before || "", d?.after || "", /** @type {MouseEvent} */ (e).shiftKey);
    });
  }

  /** @param {boolean} done the call has ended: its arguments are whole */
  function tryShowWriteDiff(block, name, argsRaw, content, done) {
    if (!block || toolKind(name) !== "write") return;
    const filePath = toolPathFromArgs(name, argsRaw, content || "");
    if (!filePath) return;
    block.dataset.filePath = filePath;
    block.dataset.argsRaw = argsRaw || "";
    const diff = coreDiffForPath(filePath) || extractDiffFromTool(name, argsRaw, content || "");
    if (diff) {
      rememberBlockDiff(block, diff.before || "", diff.after || "");
    }
    if (diff && (done || diff.before || diff.after)) {
      void attachInlineToolDiff(block, filePath, diff.before || "", diff.after || "");
    } else {
      attachToolDiffShell(block, filePath);
    }
  }

  function basename(path) {
    if (!path) return "";
    const parts = path.replace(/\\/g, "/").split("/");
    return parts[parts.length - 1] || path;
  }

  function bindPendingReviewListEvents() {
    if (!pendingReviewListEl || pendingReviewListEl.dataset.bound === "1") return;
    pendingReviewListEl.dataset.bound = "1";
    pendingReviewListEl.addEventListener("click", (e) => {
      const t = e.target;
      if (!(t instanceof HTMLElement)) return;
      const item = t.closest(".pending-review-item");
      if (!item) return;
      const idx = Number(item.getAttribute("data-idx"));
      if (!Number.isFinite(idx) || idx < 0 || idx >= pendingState.diff.length) return;
      const d = pendingState.diff[idx];
      if (!d) return;

      const actBtn = t.closest(".pending-item-act");
      if (actBtn instanceof HTMLElement) {
        if (!d.path) return;
        const paths = [String(d.path)];
        if (actBtn.getAttribute("data-act") === "keep") applyPendingChanges(paths);
        else discardPendingChanges(paths);
        return;
      }

      const nameBtn = t.closest(".diff-preview-name");
      if (nameBtn) {
        diffReviewCursor = idx;
        renderPendingReviewList();
        if (!d.path) return;
        if (/** @type {MouseEvent} */ (e).altKey) {
          openExternalFile(d.path, true);
          return;
        }
        openDiffMessage(d.path, d.before || "", d.after || "", /** @type {MouseEvent} */ (e).shiftKey);
      }
    });
  }

  /**
   * Whether a key is for the review list: it is open on screen, and the focus is
   * not on what takes the key itself — a text field, or for Enter a button.
   * @param {KeyboardEvent} e
   */
  function isDiffReviewKey(e) {
    if (!pendingExpanded || !pendingState.diff.length || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return false;
    const view = appViewEl?.dataset.view;
    if (view && view !== "chat") return false;
    const on = (/** @type {string} */ what) => Boolean(/** @type {Element} */ (e.target)?.closest?.(what));
    return !on("input, textarea, select, [contenteditable]") && (e.key !== "Enter" || !on("button, a, [role=\"button\"]"));
  }

  async function renderUnifiedDiffLines(container, before, after, filePath, maxLines = 32) {
    const lang = langFromPath(filePath || "");
    const allRows = alignDiffLines(before, after);
    // A changed row remembers whether unchanged lines came before it, so two
    // hunks are drawn as two, not glued into one block.
    const changedRows = [];
    let gap = false;
    for (const r of allRows) {
      if (r.type === "same") {
        gap = changedRows.length > 0;
        continue;
      }
      changedRows.push({ ...r, afterGap: gap });
      gap = false;
    }
    const displayRows = changedRows.slice(0, maxLines);
    if (displayRows.length === 0) {
      const hint = document.createElement("div");
      hint.className = "diff-empty-hint";
      hint.textContent = i18n(
        (before || "") === (after || "") ? "diff.no_changes" : "diff.unavailable"
      );
      container.appendChild(hint);
      return;
    }
    const codeLines = displayRows.map((r) =>
      r.type === "del" ? r.left ?? "" : r.type === "add" ? r.right ?? "" : ""
    );
    const htmlLines = await requestHighlight(codeLines, lang);
    displayRows.forEach((r, idx) => {
      if (r.afterGap) {
        const sep = document.createElement("div");
        sep.className = "diff-u-sep";
        sep.textContent = "⋯";
        container.appendChild(sep);
      }
      const row = document.createElement("div");
      row.className = "diff-u-row " + r.type;
      const ln = r.type === "del" ? r.leftNum : r.rightNum;
      const gutter = r.type === "del" ? "−" : "+";
      row.innerHTML =
        `<span class="diff-u-ln">${ln || ""}</span>` +
        `<span class="diff-u-gutter">${gutter}</span>` +
        `<span class="diff-u-code">${htmlLines[idx] || "&nbsp;"}</span>`;
      container.appendChild(row);
    });
    if (changedRows.length > maxLines) {
      const more = document.createElement("div");
      more.className = "diff-more";
      more.textContent = i18n("diff.more_lines", { n: changedRows.length - maxLines });
      container.appendChild(more);
    }
  }

  async function appendDiffLines(container, before, after, filePath, maxLines = 32) {
    const wrap = document.createElement("div");
    wrap.className = "diff-u-block";
    await renderUnifiedDiffLines(wrap, before, after, filePath, maxLines);
    container.appendChild(wrap);
  }

  async function attachInlineToolDiff(block, filePath, before, after) {
    if (!block || !filePath) return;
    rememberBlockDiff(block, before, after);
    block.querySelector(".file-change-card")?.remove();
    block.querySelector(".tool-head")?.remove();
    block.classList.add("write-card-only");
    const stats = countDiffStats(before, after);
    let diffWrap = block.querySelector(".tool-diff-body.diff-preview-card");
    if (!diffWrap) {
      const body = block.querySelector(".tool-body");
      diffWrap = document.createElement("div");
      diffWrap.className = "tool-body tool-diff-body diff-preview-card";
      const head = document.createElement("div");
      head.className = "diff-preview-head";
      head.innerHTML = diffExtBadgeHtml(filePath) + diffNameHtml(filePath) + diffStatsHtml(stats);
      const lines = document.createElement("div");
      lines.className = "diff-preview-body";
      diffWrap.appendChild(head);
      diffWrap.appendChild(lines);
      if (body) {
        body.replaceWith(diffWrap);
      } else {
        block.appendChild(diffWrap);
      }
      head.querySelector(".diff-preview-name")?.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        openDiffMessage(filePath, before, after, /** @type {MouseEvent} */ (e).shiftKey);
      });
    } else {
      const head = diffWrap.querySelector(".diff-preview-head");
      if (head) {
        head.innerHTML = diffExtBadgeHtml(filePath) + diffNameHtml(filePath) + diffStatsHtml(stats);
        head.querySelector(".diff-preview-name")?.addEventListener("click", (e) => {
          e.preventDefault();
          e.stopPropagation();
          openDiffMessage(filePath, before, after, /** @type {MouseEvent} */ (e).shiftKey);
        });
      }
    }
    const lines = diffWrap.querySelector(".diff-preview-body");
    if (!lines) return;
    lines.classList.remove("tool-diff-pending-body");
    // A card is drawn again whenever pending data for its file arrives, and
    // the highlighting is async: draws that overlapped all appended into the
    // same body and each line showed up three times. Draw off-screen; only
    // the newest draw puts its rows in.
    const token = {};
    lines._diffDraw = token;
    const fresh = document.createElement("div");
    await renderUnifiedDiffLines(fresh, before, after, filePath, 40);
    if (lines._diffDraw !== token) return;
    lines.replaceChildren(...fresh.childNodes);
    applyDiffFold(block, diffWrap, lines, stats);
    followLog();
  }
  function hideOverlay() {
    overlay?.classList.add("hidden");
    if (overlayOptions) overlayOptions.innerHTML = "";
    if (overlayActions) overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
    questionState.mode = "";
  }

  /** @param {any} request */
  function showPermissionOverlay(request) {
    if (!overlay || !overlayTitle || !overlayBody || !overlayActions) return;
    hideOverlay(); // nothing of the prompt before it stays
    const isLSP = request.kind === "lsp.install" || request.tool === "lsp.install";
    overlayTitle.textContent = isLSP
      ? i18n("perm.install_lsp")
      : i18n("perm.allow_tool", { tool: request.tool || i18n("perm.tool") });
    const isTaint = request.kind === "taint";
    const extra = isLSP ? i18n("perm.install_extra") : isTaint ? i18n("perm.taint_extra") : "";
    overlayBody.textContent = [request.description, request.reason, extra]
      .filter(Boolean)
      .join("\n\n");
    overlayActions.innerHTML = "";
    const buttons = isLSP
      ? [
          { label: i18n("perm.skip"), approved: false },
          { label: i18n("perm.install_once"), approved: true },
          { label: i18n("perm.install_always"), approved: true, always: true },
        ]
      : [
          { label: i18n("perm.deny"), approved: false },
          { label: i18n("perm.allow_once"), approved: true },
          // After untrusted text each call is asked about: a yes for ever is what
          // that text would want. So is each risky one.
          ...(isTaint || request.kind === "risk" ? [] : [{ label: i18n("perm.allow_always"), approved: true, always: true }]),
        ];
    buttons.forEach((btn) => {
      const el = document.createElement("button");
      el.type = "button";
      el.className = "pill" + (btn.approved ? " primary" : "");
      el.textContent = btn.label;
      el.addEventListener("click", () => {
        hideOverlay();
        host.postMessage({
          type: "permissionReply",
          approved: btn.approved,
          always: Boolean(btn.always),
        });
      });
      overlayActions.appendChild(el);
    });
    overlay.classList.remove("hidden");
  }

  /** @param {any[]} questions */
  function showQuestionOverlay(questions) {
    if (!questions.length) {
      host.postMessage({ type: "questionReply", answers: [] });
      return;
    }
    hideOverlay();
    questionState = { questions, index: 0, answers: [], mode: "question" };
    renderQuestionStep();
  }

  function renderQuestionStep() {
    const q = questionState.questions[questionState.index];
    if (!q || !overlay || !overlayTitle || !overlayBody || !overlayOptions || !overlayActions) {
      host.postMessage({ type: "questionReply", answers: questionState.answers });
      hideOverlay();
      return;
    }
    overlayTitle.textContent = i18n("question.step", {
      n: questionState.index + 1,
      total: questionState.questions.length,
    });
    overlayBody.textContent = q.question || "";
    overlayOptions.innerHTML = "";
    overlayActions.innerHTML = "";
    if (q.options && q.options.length) {
      q.options.forEach((opt, i) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "pill";
        if (i < 9) {
          const key = document.createElement("span");
          key.className = "opt-key";
          key.textContent = String(i + 1);
          btn.appendChild(key);
        }
        const label = document.createElement("span");
        label.textContent = opt;
        btn.appendChild(label);
        btn.addEventListener("click", () => {
          questionState.answers.push(opt);
          questionState.index += 1;
          renderQuestionStep();
        });
        overlayOptions.appendChild(btn);
      });
    } else {
      overlayInput?.classList.remove("hidden");
      if (overlayInput) overlayInput.value = "";
      const next = document.createElement("button");
      next.type = "button";
      next.className = "pill primary";
      next.textContent = i18n("question.next");
      next.addEventListener("click", () => {
        questionState.answers.push(overlayInput?.value || "");
        questionState.index += 1;
        overlayInput?.classList.add("hidden");
        renderQuestionStep();
      });
      overlayActions.appendChild(next);
    }
    overlay.classList.remove("hidden");
    // The panel sits above the composer; take the focus so the keyboard
    // answers it (a digit picks an option, Enter sends a typed answer).
    if (q.options && q.options.length) {
      /** @type {HTMLElement | null} */ (overlayOptions.querySelector("button"))?.focus({ preventScroll: true });
    } else {
      overlayInput?.focus({ preventScroll: true });
    }
  }

  overlayInput?.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.isComposing) {
      ev.preventDefault();
      /** @type {HTMLElement | null} */ (overlayActions?.querySelector("button.primary"))?.click();
    }
  });

  // 1…9 picks the numbered option of the question on screen, unless the key is
  // meant for a text field (the composer, the answer input).
  document.addEventListener("keydown", (ev) => {
    if (!overlay || overlay.classList.contains("hidden") || questionState.mode !== "question") return;
    if (ev.ctrlKey || ev.metaKey || ev.altKey || ev.isComposing) return;
    const t = /** @type {HTMLElement | null} */ (ev.target);
    if (t && (t.tagName === "TEXTAREA" || t.tagName === "INPUT" || t.isContentEditable)) return;
    if (!/^[1-9]$/.test(ev.key)) return;
    const btn = overlayOptions?.querySelectorAll("button")[Number(ev.key) - 1];
    if (btn) {
      ev.preventDefault();
      /** @type {HTMLElement} */ (btn).click();
    }
  });
  function runStatusLabel() {
    const hint = chromeHint?.textContent?.trim();
    if (hint && !chromeHint.classList.contains("hidden")) {
      return hint;
    }
    let base = busyStatusText || i18n("turn.working");
    if (busy && sendQueue.length > 0) {
      base += i18n("turn.queued", { n: sendQueue.length });
    }
    return base;
  }

  function renderSendQueue() {
    if (!messageQueueEl) {
      return;
    }
    if (!sendQueue.length) {
      messageQueueEl.classList.add("hidden");
      messageQueueEl.replaceChildren();
      // The status line counts the queue ("· 1 queued"); an emptied queue
      // must take the count down with it.
      updateBusyUi();
      return;
    }
    messageQueueEl.classList.remove("hidden");
    messageQueueEl.replaceChildren();
    const head = document.createElement("div");
    head.className = "queue-head";
    head.textContent = i18n("queue.head_n", { n: sendQueue.length });
    messageQueueEl.appendChild(head);
    sendQueue.forEach((item, idx) => {
      const row = document.createElement("div");
      row.className = "queue-item";
      row.dataset.queueId = item.id;
      const pos = document.createElement("span");
      pos.className = "queue-pos";
      pos.textContent = String(idx + 1);
      const text = document.createElement("span");
      text.className = "queue-text";
      const preview = (item.preview || "").trim();
      text.textContent = preview || (item.fileCount ? i18n("queue.files_n", { n: item.fileCount }) : "…");
      text.title = preview;
      row.appendChild(pos);
      row.appendChild(text);
      // A message the running turn already took cannot be called back; it
      // leaves the queue when the model receives it.
      if (item.locked) {
        row.classList.add("queue-item-locked");
        const note = document.createElement("span");
        note.className = "queue-note";
        note.textContent = i18n("queue.next_step");
        row.appendChild(note);
      } else {
        const rm = document.createElement("button");
        rm.type = "button";
        rm.className = "queue-cancel";
        rm.setAttribute("aria-label", i18n("queue.remove"));
        rm.textContent = "×";
        rm.addEventListener("click", () => {
          host.postMessage({ type: "cancelQueuedSend", id: item.id });
        });
        row.appendChild(rm);
      }
      messageQueueEl.appendChild(row);
    });
    updateBusyUi();
  }

  function beginTurn() {
    assistantBubble = null;
    resetTurnState();
    toolBlocks.clear();
    toolArgs.clear();
    execSteps.clear();
  }

  function setTypingIndicator(show, label) {
    if (!messagesEl) {
      return;
    }
    if (!show) {
      typingIndicatorEl?.remove();
      typingIndicatorEl = null;
      return;
    }
    if (!typingIndicatorEl) {
      typingIndicatorEl = document.createElement("div");
      typingIndicatorEl.className = "msg typing-indicator";
      typingIndicatorEl.setAttribute("aria-label", i18n("typing.aria"));
      typingIndicatorEl.innerHTML =
        '<span class="typing-dots" aria-hidden="true">' +
        '<span class="typing-dot"></span><span class="typing-dot"></span><span class="typing-dot"></span>' +
        "</span>" +
        '<span class="typing-label"></span>' +
        '<span class="typing-time"></span>';
    }
    // Always the last thing in the chat: made before the turn's first row,
    // it used to stay above everything the turn then added.
    if (messagesEl.lastElementChild !== typingIndicatorEl) {
      messagesEl.appendChild(typingIndicatorEl);
    }
    const lab = typingIndicatorEl.querySelector(".typing-label");
    if (lab) {
      lab.textContent = label || i18n("turn.working");
    }
    tickTypingClock();
    followLog();
  }

  /** "Read… 1m 51s": how long the turn has been at it, in whole seconds. */
  function tickTypingClock() {
    const el = typingIndicatorEl?.querySelector(".typing-time");
    if (!el) return;
    const sec = busySince ? Math.floor((Date.now() - busySince) / 1000) : 0;
    el.textContent = sec < 1 ? "" : sec < 60 ? sec + "s" : Math.floor(sec / 60) + "m " + String(sec % 60).padStart(2, "0") + "s";
  }

  function updateBusyUi() {
    const label = runStatusLabel();
    // The answer is written over and over as it streams; a screen reader reads
    // the conversation once it stands still.
    messagesEl?.setAttribute("aria-busy", busy ? "true" : "false");
    // One status, under the turn. The same "Grep…" also sat over the composer
    // and in the header's corner — three places saying one thing.
    if (composerStatus) {
      composerStatus.classList.add("hidden");
      composerStatus.setAttribute("aria-busy", busy ? "true" : "false");
    }
    if (chromeHint) {
      chromeHint.classList.toggle("while-busy", busy);
    }
    if (composerStatusLabel) {
      composerStatusLabel.textContent = label;
    }
    if (composerWrap) {
      composerWrap.classList.toggle("composer-busy", busy);
    }
    if (sendBtn) {
      // Stop only over an empty composer: with a draft the button sends it
      // into the running turn.
      const stops = busy && !composerHasDraft();
      sendBtn.classList.toggle("is-busy", stops);
      sendBtn.setAttribute("aria-busy", busy ? "true" : "false");
      sendBtn.title = i18n(stops ? "composer.stop" : "composer.send");
      sendBtn.setAttribute("aria-label", sendBtn.title);
    }
    setTypingIndicator(busy, label);
  }

  function setChromeHint(text, isError) {
    if (!chromeHint) {
      return;
    }
    const t = (text || "").trim();
    if (!t) {
      chromeHint.textContent = "";
      chromeHint.classList.add("hidden");
      chromeHint.classList.remove("error");
      if (busy) {
        busyStatusText = i18n("turn.working");
        updateBusyUi();
      }
      return;
    }
    chromeHint.textContent = t;
    chromeHint.classList.remove("hidden");
    chromeHint.classList.toggle("error", Boolean(isError));
    if (busy && !isError) {
      busyStatusText = t;
      updateBusyUi();
    }
  }

  function setBusy(next) {
    busy = next;
    if (next && !busySince) {
      busySince = Date.now();
      busyTicker = setInterval(tickTypingClock, 1000);
      // Under Node (the adapter tests load this bundle) a live interval keeps
      // the process from ever exiting; a page does not care.
      if (busyTicker && typeof busyTicker.unref === "function") busyTicker.unref();
    } else if (!next && busySince) {
      busySince = 0;
      clearInterval(busyTicker);
      busyTicker = 0;
    }
    if (contextBtn) {
      contextBtn.classList.toggle("busy", next);
    }
    if (next) {
      if (!busyStatusText) {
        busyStatusText = i18n("turn.working");
      }
    } else {
      busyStatusText = i18n("turn.working");
    }
    updateBusyUi();
    if (todos.length) {
      renderTodos();
    }
    if (!next) {
      if (!todosDoneFlashTimer) {
        if (chromeHint) {
          chromeHint.textContent = "";
          chromeHint.classList.add("hidden");
          chromeHint.classList.remove("error");
        }
      }
      if (workflowActiveName) {
        setWorkflow("", false);
      }
    }
  }

  function flashTodosDone() {
    setChromeHint(i18n("turn.tasks_done"), false);
    clearTimeout(todosDoneFlashTimer);
    todosDoneFlashTimer = window.setTimeout(() => {
      todosDoneFlashTimer = 0;
      setChromeHint("", false);
    }, 2500);
  }

  function truncateTodoLabel(text, max) {
    const t = (text || "").trim();
    if (t.length <= max) {
      return t;
    }
    return t.slice(0, max - 1) + "…";
  }

  function closeMenus() {
    modeMenu?.classList.remove("open");
    effortMenu?.classList.remove("open");
    accessMenu?.classList.remove("open");
    sessionMenu?.classList.remove("open");
    modelMenu?.classList.remove("open");
    modeBtn?.classList.remove("open");
    effortBtn?.classList.remove("open");
    accessBtn?.classList.remove("open");
    sessionHistoryBtn?.classList.remove("open");
    modelPill?.classList.remove("open");
    hidePalette();
  }

  function hidePalette() {
    paletteMode = "";
    paletteItems = [];
    paletteIndex = 0;
    paletteMenu?.classList.add("hidden");
    if (paletteMenu) paletteMenu.innerHTML = "";
  }

  function detectPaletteQuery(text) {
    const t = text || "";
    const slash = t.match(/(?:^|\s)(\/[\w-]*)$/);
    if (slash) {
      return { mode: "slash", query: slash[1].slice(1).toLowerCase() };
    }
    const at = t.match(/(?:^|\s)@([^\s@]*)$/);
    if (at) {
      return { mode: "mention", query: at[1] };
    }
    return null;
  }

  function filterSlash(query) {
    const q = (query || "").toLowerCase();
    return SLASH_CMDS.concat(SKILL_CMDS).filter((c) => c.cmd.slice(1).startsWith(q));
  }

  function renderPalette(mode, items) {
    if (!paletteMenu) return;
    paletteMode = mode;
    paletteItems = items;
    paletteIndex = 0;
    paletteMenu.innerHTML = "";
    if (!items.length) {
      if (mode === "mention") {
        const head = document.createElement("div");
        head.className = "menu-section palette-head";
        head.textContent = i18n("palette.files");
        paletteMenu.appendChild(head);
        const empty = document.createElement("div");
        empty.className = "palette-empty";
        empty.textContent = i18n("palette.no_files");
        paletteMenu.appendChild(empty);
        paletteMenu.classList.remove("hidden");
        return;
      }
      hidePalette();
      return;
    }
    if (mode === "mention") {
      const head = document.createElement("div");
      head.className = "menu-section palette-head";
      head.textContent = i18n("palette.files");
      paletteMenu.appendChild(head);
    }
    items.slice(0, 12).forEach((item, i) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item palette-item" + (i === 0 ? " selected" : "");
      if (mode === "slash") {
        // Built-ins carry a catalogue key; skills carry their own description,
        // which is whatever the skill's own file says and is not translated.
        const desc = item.descKey ? i18n(item.descKey) : item.desc || "";
        btn.innerHTML = `<span class="palette-cmd">${escapeHtml(item.cmd)}</span><span class="palette-desc">${escapeHtml(desc)}</span>`;
      } else {
        const kind = item.kind || "binary";
        const thumb =
          kind === "image" && item.previewUri
            ? `<img class="palette-thumb" src="${escapeAttr(item.previewUri)}" alt="" />`
            : `<span class="palette-file-icon">${fileExtLabel(item.ext || item.name)}</span>`;
        btn.innerHTML =
          `${thumb}<span class="palette-file-meta">` +
          `<span class="palette-cmd">${escapeAttr(item.name)}</span>` +
          `<span class="palette-desc">${escapeAttr(relPathDisplay(item.path || ""))}</span>` +
          `</span>`;
      }
      btn.addEventListener("mousedown", (e) => {
        e.preventDefault();
        applyPaletteItem(i);
      });
      paletteMenu.appendChild(btn);
    });
    paletteMenu.classList.remove("hidden");
  }

  function applyPaletteItem(index) {
    const item = paletteItems[index];
    if (!item || !inputEl) return;
    const text = inputEl.value;
    if (paletteMode === "slash") {
      const trimmed = text.replace(/(?:^|\s)(\/[\w-]*)$/, "").trimEnd();
      if (item.cmd === "/compact") {
        inputEl.value = trimmed;
        hidePalette();
        host.postMessage({ type: "slashCommand", cmd: "/compact" });
        return;
      }
      inputEl.value = trimmed;
      hidePalette();
      host.postMessage({ type: "slashCommand", cmd: item.cmd });
      return;
    }
    if (paletteMode === "mention") {
      const base = text.replace(/(?:^|\s)@([^\s@]*)$/, "").trimEnd();
      inputEl.value = base ? base + " " : "";
      addFileRef(item);
      hidePalette();
      autoGrow();
      inputEl.focus();
      return;
    }
  }

  function showMentionLoading() {
    if (!paletteMenu) {
      return;
    }
    paletteMode = "mention";
    paletteItems = [];
    paletteIndex = 0;
    paletteMenu.innerHTML =
      '<div class="menu-section palette-head">Files</div>' +
      '<div class="palette-loading">Searching…</div>';
    paletteMenu.classList.remove("hidden");
  }

  function onInputPalette() {
    if (!inputEl) return;
    const hit = detectPaletteQuery(inputEl.value);
    if (!hit) {
      hidePalette();
      return;
    }
    if (hit.mode === "slash") {
      renderPalette("slash", filterSlash(hit.query));
      return;
    }
    showMentionLoading();
    clearTimeout(mentionTimer);
    mentionTimer = window.setTimeout(() => {
      host.postMessage({ type: "mentionSearch", query: hit.query });
    }, hit.query ? 120 : 180);
  }

  function renderTodos() {
    if (!todosBar || !todosList) return;
    if (!todos.length) {
      todosBar.classList.add("hidden");
      todosList.innerHTML = "";
      todosList.classList.add("hidden");
      todosHadOpen = false;
      todosExpanded = false;
      return;
    }
    const normalized = todos.map((t) => ({
      ...t,
      status: normalizeTodoStatus(t.status),
    }));
    let done = 0;
    let cancelled = 0;
    for (const t of normalized) {
      if (t.status === "done") done++;
      if (t.status === "cancelled") cancelled++;
    }
    const open = normalized.filter((t) => t.status !== "done" && t.status !== "cancelled");
    const total = normalized.length - cancelled;

    if (!open.length) {
      if (done > 0 && todosHadOpen) {
        flashTodosDone();
      }
      todosHadOpen = false;
      todosExpanded = false;
      todosBar.classList.add("hidden");
      todosList.innerHTML = "";
      todosList.classList.add("hidden");
      return;
    }

    todosHadOpen = true;
    todosBar.classList.remove("hidden");

    const inProg = open.find((t) => t.status === "in_progress");
    const focus = inProg || open[0];
    const focusLabel = truncateTodoLabel(focus.content || focus.id || "Task", 52);
    const spinning = Boolean(inProg && busy);

    if (todosChipGlyph) {
      todosChipGlyph.innerHTML = orchIconMarkup(inProg ? "box-active" : "box", { size: "sm" });
      todosChipGlyph.classList.toggle("spinning", spinning);
    }
    if (todosChipSummary) {
      todosChipSummary.textContent = `${done}/${total} · ${focusLabel}`;
    }
    if (todosChipChev) {
      todosChipChev.innerHTML = orchIconMarkup(todosExpanded ? "chevron-up" : "chevron-down", { size: "sm" });
    }
    if (todosChip) {
      todosChip.setAttribute("aria-expanded", todosExpanded ? "true" : "false");
    }

    if (!todosExpanded) {
      todosList.classList.add("hidden");
      todosList.innerHTML = "";
      return;
    }

    todosList.classList.remove("hidden");
    todosList.innerHTML = "";
    const sorted = [...open].sort((a, b) => {
      const rank = (s) => (s === "in_progress" ? 0 : 1);
      return rank(a.status) - rank(b.status);
    });
    sorted.slice(0, 12).forEach((t) => {
      const row = document.createElement("div");
      row.className = "todo-row status-" + t.status;
      row.setAttribute("role", "listitem");
      const glyph = document.createElement("span");
      glyph.className = "todo-glyph" + (t.status === "in_progress" && busy ? " spinning" : "");
      glyph.innerHTML = orchIconMarkup(todoGlyph(t.status), { size: "sm" });
      const text = document.createElement("span");
      text.className = "todo-text";
      text.textContent = t.content || t.id;
      row.appendChild(glyph);
      row.appendChild(text);
      todosList.appendChild(row);
    });
    if (open.length > 12) {
      const more = document.createElement("div");
      more.className = "todo-more";
      more.textContent = i18n("todos.more_n", { n: open.length - 12 });
      todosList.appendChild(more);
    }
  }

  function normalizeTodoStatus(status) {
    const s = (status || "pending").toLowerCase();
    if (s === "completed" || s === "complete") return "done";
    if (s === "inprogress" || s === "in-progress") return "in_progress";
    return s;
  }

  /** The icon NAME for a checklist row's state — see media/icons.js. */
  function todoGlyph(status) {
    const s = normalizeTodoStatus(status);
    if (s === "done") return "box-check";
    if (s === "cancelled") return "box-cross";
    if (s === "in_progress") return "box-active";
    return "box";
  }
  /**
   * The family a tool belongs to. Everything downstream — the icon, the
   * heading, the CSS accent — hangs off this one answer, so a tool missing
   * here is a step that renders as a nameless dot.
   *
   * The families below cover `internal/tools/registry.go` as it stands; the
   * prefix rules at the end are what keep a newly registered `git.*` or
   * `mcp:*` tool recognised without another edit here.
   */
  function toolKind(name) {
    const n = (name || "").toLowerCase();
    if (["read", "fs.read"].includes(n)) return "read";
    if (["ls", "list", "fs.list"].includes(n)) return "list";
    if (["write", "edit", "fs.write", "file.write_atomic"].includes(n)) return "write";
    if (["grep", "search.text", "search"].includes(n)) return "search";
    if (["glob"].includes(n)) return "glob";
    if (["symbols", "code.symbols"].includes(n)) return "symbols";
    if (["bash", "exec.run", "exec"].includes(n)) return "exec";
    if (["task", "task_spawn", "task_wait", "task_cancel", "task_result"].includes(n)) return "task";
    if (["todowrite", "todoread"].includes(n)) return "todo";
    if (["explore"].includes(n)) return "explore";
    if (["diff.preview"].includes(n)) return "diff";
    if (["fs.delete"].includes(n)) return "trash";
    if (["fs.rename"].includes(n)) return "rename";
    if (["webfetch", "websearch"].includes(n)) return "web";
    if (["memory_write"].includes(n)) return "memory";
    if (["question"].includes(n)) return "question";
    if (["skill_invoke"].includes(n)) return "skill";
    if (["plan_exit", "plan_enter"].includes(n)) return "plan";
    if (["runtime_query"].includes(n)) return "runtime";
    // Families, so a tool added to one of them needs nothing here.
    if (n.startsWith("git.") || n.startsWith("gh.")) return "git";
    if (n.startsWith("lsp.")) return "lsp";
    if (n.startsWith("mcp:")) return "mcp";
    if (n.startsWith("browser.") || n.startsWith("browser_")) return "web";
    return "other";
  }

  /**
   * The icon NAME (see media/icons.js) for a tool — never a glyph. Every
   * family has one, the fallback included: a step with no icon is a step
   * the reader cannot tell apart from its neighbours at a glance, which is
   * the whole job of this column.
   */
  const TOOL_ICON_BY_KIND = {
    read: "read",
    list: "list",
    write: "write",
    search: "search",
    glob: "glob",
    symbols: "symbols",
    exec: "exec",
    task: "task",
    todo: "todo",
    explore: "explore",
    diff: "diff",
    trash: "trash",
    rename: "write",
    web: "web",
    memory: "memory",
    question: "question",
    skill: "skill",
    plan: "mode-plan",
    runtime: "lsp",
    git: "git",
    lsp: "lsp",
    mcp: "mcp",
    other: "tool",
  };

  function toolIcon(name) {
    return TOOL_ICON_BY_KIND[toolKind(name)] || "tool";
  }

  /** The icon as markup, at the size a tool row uses. */
  function toolIconMarkup(name) {
    return orchIconMarkup(toolIcon(name), { size: "md" });
  }

  function toolDisplayName(name) {
    switch (toolKind(name)) {
      case "read":
        return "Read";
      case "list":
        return "Ls";
      case "write":
        return name === "edit" ? "Edit" : "Write";
      case "search":
        return "Grep";
      case "glob":
        return "Glob";
      case "symbols":
        return "Symbols";
      case "exec":
        return "Shell";
      case "task":
        return "Task";
      default:
        // The raw name. `git.log`, `lsp.references` and `mcp:ctx7:query-docs`
        // say more about the step than any word this function could invent
        // for them, and they are the names the docs and the CLI use.
        return name || "Tool";
    }
  }

  function parseToolArgs(raw) {
    const out = {};
    const text = (raw || "").trim();
    if (!text) return out;
    try {
      return JSON.parse(text);
    } catch {
      const patched = text + '"'.repeat(text.split('"').length % 2 === 0 ? 0 : 1);
      let depth = 0;
      let inStr = false;
      let esc = false;
      for (const ch of patched) {
        if (esc) {
          esc = false;
          continue;
        }
        if (ch === "\\") {
          esc = true;
          continue;
        }
        if (ch === '"') inStr = !inStr;
        else if (!inStr) {
          if (ch === "{") depth++;
          if (ch === "}") depth--;
        }
      }
      let fix = patched;
      for (let i = 0; i < depth; i++) fix += "}";
      try {
        return JSON.parse(fix);
      } catch {
        return out;
      }
    }
  }

  function toolPathFromArgs(name, argsRaw, content) {
    const args = parseToolArgs(argsRaw);
    let path =
      args.path || args.filePath || args.file_path || args.target || "";
    if (!path && content) {
      try {
        const parsed = JSON.parse(content);
        path = parsed.path || parsed.filePath || parsed.file_path || "";
      } catch {
        /* ignore */
      }
    }
    return typeof path === "string" ? path.trim() : "";
  }

  /**
   * A row's words: the tool, then what it ran on — "Read · src/app.js",
   * "Glob · *", "Shell · List files in the working directory". The detail is
   * the path as the model gave it, the pattern, or a command's own
   * description (the command itself when it has none, and in the tooltip).
   * @returns {{ name: string; detail: string; title: string }}
   */
  function toolRowParts(name, argsRaw, content) {
    const disp = toolDisplayName(name);
    const kind = toolKind(name);
    // A search names what it looked for; the folder it looked in ("." more
    // often than not) goes to the tooltip.
    if (kind === "search" || kind === "glob") {
      const args = parseToolArgs(argsRaw);
      const pat = String(args.pattern || args.query || "");
      const where = String(args.path || "");
      if (pat) return { name: disp, detail: pat, title: where ? pat + "  in  " + where : pat };
    }
    const path = toolPathFromArgs(name, argsRaw, content);
    if (path) {
      return { name: disp, detail: path, title: path };
    }
    if (kind === "exec") {
      const args = parseToolArgs(argsRaw);
      const cmd = String(args.command || "");
      const desc = String(args.description || "");
      return { name: disp, detail: desc || cmd, title: cmd || desc };
    }
    if (content && content.length < 80) {
      return { name: disp, detail: content, title: "" };
    }
    return { name: disp, detail: "", title: "" };
  }

  // formatToolDuration renders a tool's wall time the way the TUI does
  // (ui/tui/view/tool_group.go): sub-second work in ms because "0.4s" hides
  // the difference between 350ms and 450ms, seconds with one decimal, and
  // anything past a minute in m/s because "91.4s" stops being readable.
  function formatToolDuration(ms) {
    if (!Number.isFinite(ms) || ms < 0) return "";
    if (ms < 1000) return Math.round(ms) + "ms";
    // 59950+ rounds to "60.0s", which reads like a bug next to "1m 00s".
    if (ms < 59950) return (ms / 1000).toFixed(1) + "s";
    // Round to whole seconds BEFORE splitting: rounding the remainder
    // separately turns 59999ms into "0m 60s".
    const totalSec = Math.round(ms / 1000);
    return Math.floor(totalSec / 60) + "m " + String(totalSec % 60).padStart(2, "0") + "s";
  }

  /* ---- a tool's result, made readable ------------------------------ *
   * Tool results arrive as one string. Most are JSON, and most of those
   * are the core's `{"output": "…"}` envelope wrapping text that was never
   * JSON to begin with — so printed raw, the thing a reader wants is
   * behind a layer of escaped newlines and quotes. These four functions
   * unwrap that, pretty-print what is genuinely structured, and keep the
   * unmodified original one click away.
   * ------------------------------------------------------------------ */

  /** Lines shown before the body asks to be expanded. */
  const TOOL_BODY_PREVIEW_LINES = 24;
  /** The ceiling even an expanded body will not go past, in lines. */
  const TOOL_BODY_MAX_LINES = 5000;

  /** The full, unmodified result text of a block, kept out of the DOM. */
  const toolFullContent = new WeakMap();

  /**
   * What to actually show for a result string.
   * @param {string} raw
   * @returns {{ text: string; kind: "json" | "text"; unwrapped: boolean }}
   */
  function toolResultView(raw) {
    const s = String(raw == null ? "" : raw);
    const trimmed = s.trim();
    if (!trimmed || (trimmed[0] !== "{" && trimmed[0] !== "[")) {
      return { text: s, kind: "text", unwrapped: false };
    }
    let parsed;
    try {
      parsed = JSON.parse(trimmed);
    } catch {
      return { text: s, kind: "text", unwrapped: false };
    }
    // The core's single-field envelope. Its payload is text — command
    // output, a file listing, a log — and reading it as text is the whole
    // point of unwrapping it.
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      const keys = Object.keys(parsed);
      if (keys.length === 1 && typeof parsed[keys[0]] === "string" && ["output", "text", "content", "result", "stdout"].includes(keys[0])) {
        return { text: parsed[keys[0]], kind: "text", unwrapped: true };
      }
    }
    return { text: JSON.stringify(parsed, null, 2), kind: "json", unwrapped: false };
  }

  /**
   * Colour a pretty-printed JSON document. A tokeniser rather than a
   * parser: it runs over text this renderer produced with
   * JSON.stringify, so the grammar it has to survive is only ever that.
   * Everything is escaped before a span goes near it.
   */
  function highlightJson(text) {
    return escapeHtml(text).replace(
      /("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
      (m, str, colon, lit, num) => {
        if (str) {
          return colon
            ? `<span class="jkey">${str}</span>${colon}`
            : `<span class="jstr">${str}</span>`;
        }
        if (lit) return `<span class="jlit">${lit}</span>`;
        if (num) return `<span class="jnum">${num}</span>`;
        return m;
      }
    );
  }

  /** "12 lines · 3.4 KB", the label that tells you what you are not seeing. */
  function toolBodyMeta(lineCount, byteLength) {
    const kb = byteLength / 1024;
    const size = kb >= 1 ? `${kb >= 10 ? Math.round(kb) : kb.toFixed(1)} KB` : `${byteLength} B`;
    return `${i18n("tool.body.lines", { n: lineCount })} · ${size}`;
  }

  /**
   * Paint a tool block's body from the result kept in toolFullContent,
   * honouring the block's own two switches: pretty vs raw, and folded vs
   * whole. Called on completion and again on every click that flips one.
   */
  function renderToolBody(block) {
    const body = block?.querySelector?.(".tool-body");
    if (!body) return;
    const pre = body.querySelector(".tool-body-pre");
    const metaEl = body.querySelector(".tool-body-meta");
    const moreBtn = body.querySelector(".tool-body-more");
    const fmtBtn = body.querySelector('[data-body-action="format"]');
    if (!pre) return;

    const full = toolFullContent.get(block) || "";
    const raw = block.dataset.bodyFormat === "raw";
    // Parsed once. A tool result can be a megabyte of JSON, and this runs
    // again on every fold, unfold and format flip.
    const formatted = toolResultView(full);
    const view = raw ? { text: full, kind: "text", unwrapped: false } : formatted;
    const lines = view.text.split("\n");
    const expanded = block.dataset.bodyExpanded === "1";
    const capped = lines.length > TOOL_BODY_MAX_LINES;
    const shown = expanded
      ? lines.slice(0, TOOL_BODY_MAX_LINES)
      : lines.slice(0, TOOL_BODY_PREVIEW_LINES);
    const text = shown.join("\n");

    if (view.kind === "json") {
      pre.innerHTML = highlightJson(text);
    } else {
      pre.textContent = text;
    }
    pre.classList.toggle("is-json", view.kind === "json");

    if (metaEl) metaEl.textContent = toolBodyMeta(lines.length, full.length);
    if (fmtBtn) {
      // Offered only when there is a second way to read the same bytes.
      fmtBtn.hidden = !(formatted.kind === "json" || formatted.unwrapped);
      fmtBtn.textContent = raw ? i18n("tool.body.pretty") : i18n("tool.body.raw");
    }
    if (moreBtn) {
      const hidden = lines.length - shown.length;
      if (hidden > 0) {
        moreBtn.hidden = false;
        moreBtn.textContent = i18n("tool.body.show_all", { n: lines.length });
      } else if (expanded && lines.length > TOOL_BODY_PREVIEW_LINES) {
        moreBtn.hidden = false;
        moreBtn.textContent = capped ? i18n("tool.body.capped", { n: TOOL_BODY_MAX_LINES }) : i18n("tool.body.collapse");
        moreBtn.disabled = capped;
      } else {
        moreBtn.hidden = true;
      }
    }
  }

  /** Hand a finished tool's result to the body and paint it. */
  function setToolBodyContent(block, content) {
    if (!block) return;
    toolFullContent.set(block, String(content == null ? "" : content));
    renderToolBody(block);
  }

  /**
   * Copy the whole result — the original bytes, not the prettified view,
   * because what gets pasted into a shell or an issue has to be what the
   * tool actually returned.
   */
  function copyToolBody(block, btn) {
    const full = toolFullContent.get(block) || "";
    const done = (ok) => {
      if (!btn) return;
      btn.textContent = i18n(ok ? "tool.body.copied" : "tool.body.copy_failed");
      setTimeout(() => {
        btn.textContent = i18n("tool.body.copy");
      }, 1400);
    };
    try {
      navigator.clipboard.writeText(full).then(
        () => done(true),
        () => done(false)
      );
    } catch {
      done(false);
    }
  }

  /** Append streamed exec output to what the body already holds. */
  function appendToolBodyContent(block, chunk) {
    if (!block) return;
    toolFullContent.set(block, (toolFullContent.get(block) || "") + String(chunk || ""));
    // Live output is watched, not skimmed: keep it whole as it arrives.
    block.dataset.bodyExpanded = "1";
    renderToolBody(block);
  }

  function updateToolHead(block, name, argsRaw, content, running) {
    const head = block.querySelector(".tool-head");
    if (!head) return;
    // Durations exist only for tools this session actually watched run.
    // Restored history has none — the session snapshot does not persist
    // them — and replaying a start/complete pair would time the replay, not
    // the tool, printing "0ms" beside every historical call.
    const durEl = head.querySelector(".tool-dur");
    if (durEl) {
      const ms = Number(block.dataset.durationMs);
      durEl.textContent = block.dataset.durationMs ? formatToolDuration(ms) : "";
    }
    const icon = head.querySelector(".tool-icon");
    const label = head.querySelector(".tool-label");
    const sub = head.querySelector(".tool-sub");
    const statsEl = head.querySelector(".tool-stats");
    const filePath = toolPathFromArgs(name, argsRaw, content);
    if (filePath) {
      block.dataset.filePath = filePath;
    }
    // The icon states WHICH tool ran and never stops doing so. It used to be
    // replaced by a check mark on completion, which left every finished step
    // — the overwhelming majority of what is on screen — with no mark of its
    // own kind at all. Success needs no badge once the spinner is gone;
    // failure does, and gets one.
    if (icon && icon.dataset.iconFor !== name) {
      icon.innerHTML = toolIconMarkup(name);
      icon.dataset.iconFor = name || "";
    }
    const outcome = running ? "" : toolCallOutcome(content);
    if (!running) {
      block.classList.toggle("tool-failed", outcome === "failed");
      block.classList.toggle("tool-skipped", outcome === "skipped");
    }
    if (label) {
      const parts = toolRowParts(name, argsRaw, content);
      label.textContent = "";
      const nameEl = document.createElement("span");
      nameEl.className = "tr-name";
      nameEl.textContent = parts.name;
      label.appendChild(nameEl);
      if (parts.detail) {
        const detailEl = document.createElement("span");
        detailEl.className = "tr-detail" + (filePath && parts.detail === filePath ? " tr-path" : "");
        detailEl.textContent = parts.detail;
        label.appendChild(detailEl);
      }
      if (parts.title) head.title = parts.title;
    }
    // A call that did not work says so in a word; colour alone is not read by
    // everyone.
    if (sub) {
      sub.textContent = outcome === "failed" || outcome === "skipped" ? i18n(`tool.${outcome}`) : "";
    }
    if (statsEl && filePath && isMutatingToolBlock(block)) {
      const diff = blockDiff(block);
      if (diff) {
        statsEl.innerHTML = statsHtml(countDiffStats(diff.before, diff.after));
      }
    }
  }

  /* ---- the Subagents tab --------------------------------------------------
   * The delegation drawn as a tree, top down: the Lead, under it the agents
   * it started, under each the ones that agent started (parent_task_id). A
   * node is a block with the role's icon and colour, its status, its time and
   * its task; a click opens a card beside it — what the role does, what the
   * agent is doing now or why it failed, its files, its result, who started
   * it and whom it started. The stage pans and zooms; it fits itself while
   * the user has not moved it. The tab's segment appears once the chat has a
   * subagent, with how many and a mark while any runs.
   */
  const SA_COL = 262;
  const SA_ROW = 170;
  const SA_PHASES = ["discovery", "documentation", "contract", "execution", "delivery"];

  /** The roles drawn in a colour of their own; any other is "agent". */
  const SA_ROLES = ["explore", "scout", "ask", "product", "documentation", "architecture", "worker", "verifier", "debug", "general"];
  const SA_ROLE_ICON = {
    lead: "role-lead",
    product: "role-product",
    documentation: "role-docs",
    architecture: "task",
    scout: "explore",
    explore: "search",
    ask: "question",
    worker: "role-worker",
    verifier: "role-verifier",
    debug: "role-debug",
    general: "tool",
    agent: "tool",
  };

  /** The phase the Lead last wrote to state.md, "" until it has. */
  let orchestraPhase = "";
  /** What each subagent's model calls cost, by task: tokens in/out, dollars, calls, last context. */
  const saUsage = new Map();
  /** The agency's messages this turn, oldest first. */
  const saMessages = [];
  /** The user's message the turn answers, for the Orchestrator's card. */
  let saTurnGoal = "";
  /** The Orchestrator's own turn: when it ran, its calls, what it is doing. */
  const saLead = { startedAt: 0, endedAt: 0, calls: 0, now: "" };
  /** True while a chat's log is replayed into the tab: one drawing at the end, not one per event. */
  let saBatch = false;
  const SA_LAYOUTS = ["rays", "tree", "constellation"];
  const saView = {
    x: 0,
    y: 0,
    k: 1,
    moved: false,
    fitted: "",
    selected: "",
    layout: saStoredLayout(),
    /** Positions of the last drawing, and the shape they were laid out for. */
    pos: new Map(),
    posShape: "",
    /** A replay of the turn: its clock, and the span it plays. */
    replay: null,
    stepsOpen: false,
    headBound: false,
    stage: null,
    world: null,
    edges: null,
    pop: null,
    nodes: new Map(),
    ticker: 0,
  };

  function saStoredLayout() {
    try {
      const v = localStorage.getItem("orchestra.subagents.layout");
      if (v && SA_LAYOUTS.includes(v)) return v;
    } catch {
      // No storage in a preview or a locked-down webview: the default it is.
    }
    return "tree";
  }

  /** @param {string} type */
  function subagentRole(type) {
    const t = String(type || "").toLowerCase();
    return SA_ROLES.includes(t) ? t : "agent";
  }

  /** "Product Lead", or the type as it came when the role is not a built-in. @param {string} type */
  function subagentRoleName(type) {
    const role = subagentRole(type);
    return role === "agent" && type && type !== "agent" ? String(type) : i18n("role." + role);
  }

  /** @param {string} s @param {number} n */
  function clipText(s, n) {
    const t = String(s || "");
    return t.length > n ? t.slice(0, n - 1) + "…" : t;
  }

  /**
   * A node's caption: the task, not the role the prompt opens with — two
   * "You are the Backend Lead for Augur…" nodes read the same.
   * @param {string} goal
   */
  function graphCaption(goal) {
    const g = String(goal || "").trim();
    const m = /^you are [^.\n]{0,160}[.\n]\s*(\S[\s\S]*)$/i.exec(g);
    return m ? m[1] : g;
  }

  /** The live record of a subagent: tool count, what it is doing, its files. */
  function saLive(sa) {
    return (sa.taskId && subagentByTask.get(sa.taskId)) || sa;
  }

  function saKey(sa) {
    return sa.taskId || sa.id;
  }

  /** "1:42", "28 s"; "" when the agent was never timed (a reopened chat). @param {number|null} ms */
  function saClock(ms) {
    if (ms == null || !Number.isFinite(ms)) return "";
    const s = Math.max(0, Math.round(ms / 1000));
    const m = Math.floor(s / 60);
    return m ? `${m}:${String(s % 60).padStart(2, "0")}` : i18n("subagents.seconds", { n: s });
  }

  function saElapsed(sa) {
    return sa.startedAt ? (sa.endedAt || (saView.replay ? saView.replay.clock : Date.now())) - sa.startedAt : null;
  }

  /**
   * The agents on the stage: all of them, or during a replay the ones its
   * clock has reached, as they were then.
   */
  function saShown() {
    const r = saView.replay;
    if (!r) return subagents;
    return subagents
      .filter((sa) => !sa.startedAt || sa.startedAt <= r.clock)
      .map((sa) =>
        !sa.startedAt || (sa.endedAt && sa.endedAt <= r.clock)
          ? sa
          : Object.assign({}, sa, { status: sa.status === "waiting" ? "waiting" : "running", endedAt: 0, result: "", error: "" })
      );
  }

  const saBusy = (s) => s.status === "running" || s.status === "waiting";

  /** The tree: who started whom, the Lead at the root under the key "lead". */
  function saTree(list) {
    const all = list || saShown();
    const byTask = new Map();
    all.forEach((sa) => {
      if (sa.taskId) byTask.set(sa.taskId, sa);
    });
    const kids = new Map([["lead", []]]);
    const parentOf = new Map();
    all.forEach((sa) => {
      const p = sa.parentTaskId && byTask.has(sa.parentTaskId) && sa.parentTaskId !== sa.taskId ? sa.parentTaskId : "lead";
      if (!kids.has(p)) kids.set(p, []);
      kids.get(p).push(sa);
      parentOf.set(saKey(sa), p);
    });
    return { all, kids, parentOf, byKey: new Map(all.map((sa) => [saKey(sa), sa])) };
  }

  /** Positions in the chosen layout, laid out again only when the tree changed shape. */
  function saLayout(tree) {
    const shape = saView.layout + "|" + [...tree.parentOf].map(([k, p]) => k + ">" + p).join(",");
    if (saView.posShape === shape && saView.pos.size) return saView.pos;
    const pos =
      saView.layout === "rays" ? saLayoutRays(tree) : saView.layout === "constellation" ? saLayoutConstellation(tree) : saLayoutTree(tree);
    saView.pos = pos;
    saView.posShape = shape;
    return pos;
  }

  /** How many leaves hang under a key: the width its subtree needs. */
  function saLeaves(tree, key, depth) {
    const k = tree.kids.get(key) || [];
    if (!k.length || depth > 16) return 1;
    return k.reduce((n, c) => n + saLeaves(tree, saKey(c), depth + 1), 0);
  }

  /**
   * Rays: each subtree gets a wedge of the circle as wide as its leaves and
   * every level is one ring further out, so a department keeps its direction.
   */
  function saLayoutRays(tree) {
    const pos = new Map([["lead", { x: 0, y: 0, angle: 0 }]]);
    const seen = new Set(["lead"]);
    const base = Math.max(330, (saLeaves(tree, "lead", 0) * 250) / (2 * Math.PI));
    const place = (key, a0, a1, depth) => {
      const k = (tree.kids.get(key) || []).filter((c) => !seen.has(saKey(c)));
      k.forEach((c) => seen.add(saKey(c)));
      const total = k.reduce((n, c) => n + saLeaves(tree, saKey(c), 0), 0) || 1;
      const r = base + (depth - 1) * 290;
      let a = a0;
      k.forEach((c) => {
        const span = ((a1 - a0) * saLeaves(tree, saKey(c), 0)) / total;
        const mid = a + span / 2;
        pos.set(saKey(c), { x: Math.cos(mid) * r, y: Math.sin(mid) * r * 0.82, angle: mid });
        place(saKey(c), a, a + span, depth + 1);
        a += span;
      });
    };
    place("lead", -Math.PI * 0.95, Math.PI * 1.05, 1);
    return pos;
  }

  /**
   * Constellation: the rays as a seed, then a small simulation — blocks push
   * each other apart, each is pulled toward its parent and out along its
   * department's direction, so clusters form where the work is.
   */
  function saLayoutConstellation(tree) {
    const seed = saLayoutRays(tree);
    const ids = [...seed.keys()];
    const p = new Map();
    ids.forEach((id, i) => {
      const sd = seed.get(id);
      p.set(id, { x: sd.x * 0.8 + Math.sin(i * 7.3) * 30, y: sd.y * 0.8 + Math.cos(i * 3.1) * 30 });
    });
    const dirOf = (id) => {
      let k = id;
      for (let i = 0; i < 16 && tree.parentOf.get(k) && tree.parentOf.get(k) !== "lead"; i++) k = tree.parentOf.get(k);
      return (seed.get(k) || { angle: 0 }).angle || 0;
    };
    const iters = ids.length > 60 ? 160 : 320;
    for (let it = 0; it < iters; it++) {
      const f = new Map(ids.map((id) => [id, { x: 0, y: 0 }]));
      for (let i = 0; i < ids.length; i++)
        for (let j = i + 1; j < ids.length; j++) {
          const A = p.get(ids[i]);
          const B = p.get(ids[j]);
          const fa = f.get(ids[i]);
          const fb = f.get(ids[j]);
          const dx = B.x - A.x;
          const dy = B.y - A.y;
          const ox = 264 - Math.abs(dx);
          const oy = 110 - Math.abs(dy);
          if (ox > 0 && oy > 0) {
            if (ox < oy * 2.2) {
              const m = (dx >= 0 ? 1 : -1) * ox * 0.5;
              fa.x -= m;
              fb.x += m;
            } else {
              const m = (dy >= 0 ? 1 : -1) * oy * 0.5;
              fa.y -= m;
              fb.y += m;
            }
          } else {
            const k = 90 / (dx * dx + dy * dy + 1);
            fa.x -= dx * k;
            fa.y -= dy * k;
            fb.x += dx * k;
            fb.y += dy * k;
          }
        }
      ids.forEach((id) => {
        const parent = tree.parentOf.get(id);
        if (!parent || !p.get(parent)) return;
        const pp = p.get(parent);
        const want = parent === "lead" ? 320 : 270;
        const dx = p.get(id).x - pp.x;
        const dy = p.get(id).y - pp.y;
        const d = Math.hypot(dx, dy) || 1;
        const pull = (d - want) * 0.06;
        const fi = f.get(id);
        fi.x -= (dx / d) * pull;
        fi.y -= (dy / d) * pull;
        const ang = dirOf(id);
        fi.x += Math.cos(ang) * 1.6;
        fi.y += Math.sin(ang) * 1.6;
      });
      ids.forEach((id) => {
        if (id === "lead") return;
        const fi = f.get(id);
        const q = p.get(id);
        q.x += Math.max(-24, Math.min(24, fi.x));
        q.y += Math.max(-24, Math.min(24, fi.y));
      });
    }
    p.set("lead", { x: 0, y: 0 });
    return p;
  }

  /** A curve from parent to child: down the tree, or bowed along a ray. */
  function saEdgePath(a, b) {
    if (saView.layout === "tree") {
      const my = (a.y + b.y) / 2;
      return `M${a.x} ${a.y + 30} C${a.x} ${my} ${b.x} ${my} ${b.x} ${b.y - 30}`;
    }
    const mx = (a.x + b.x) / 2;
    const my = (a.y + b.y) / 2;
    const ang = Math.atan2(b.y - a.y, b.x - a.x);
    const bend = 0.12 * Math.hypot(b.x - a.x, b.y - a.y) * (a.x === 0 && a.y === 0 ? 0.3 : 1);
    return `M${a.x} ${a.y} Q${mx + Math.cos(ang + Math.PI / 2) * bend} ${my + Math.sin(ang + Math.PI / 2) * bend} ${b.x} ${b.y}`;
  }

  /** Top-down positions: a leaf per column, a parent over its children. */
  function saLayoutTree(tree) {
    const pos = new Map();
    const seen = new Set();
    let col = 0;
    const place = (key, depth) => {
      seen.add(key);
      const children = (tree.kids.get(key) || []).filter((c) => !seen.has(saKey(c)));
      let x;
      if (!children.length) {
        x = col++ * SA_COL;
      } else {
        const xs = children.map((c) => place(saKey(c), depth + 1));
        x = (xs[0] + xs[xs.length - 1]) / 2;
      }
      pos.set(key, { x, y: depth * SA_ROW });
      return x;
    };
    place("lead", 0);
    const shift = pos.get("lead").x;
    pos.forEach((p) => (p.x -= shift));
    return pos;
  }

  function renderSubagents() {
    if (saBatch) return;
    syncSubagentsTab();
    if (!subagentsTree) return;
    if (subagentsHead) subagentsHead.innerHTML = saHeadHtml();
    if (!subagents.length) {
      if (saView.replay) cancelAnimationFrame(saView.replay.raf);
      saView.replay = null;
      saView.selected = "";
      saView.fitted = "";
      saView.moved = false;
      if (saView.stage) saView.stage.remove();
      saView.stage = null;
      saView.nodes.clear();
      return;
    }
    ensureSaStage();
    drawSubagentTree();
  }

  /** Counts, the phase line once the Lead has named a phase, the layout and the replay. */
  function saHeadHtml() {
    let html = `<span class="sa-counts">${escapeAttr(subagentsSummary(saShown()))}</span>`;
    const at = SA_PHASES.indexOf(orchestraPhase);
    if (at >= 0) {
      html +=
        `<span class="sa-phases" aria-label="${escapeAttr(i18n("subagents.phase"))}">` +
        SA_PHASES.map((p, i) => {
          const cls = i < at ? "done" : i === at ? "now" : "";
          return `<span class="sa-phase ${cls}">${i < at ? orchIconMarkup("check", { size: 12 }) : ""}${p}</span>`;
        }).join('<span class="sa-phase-sep"></span>') +
        `</span>`;
    }
    if (!subagents.length) return html;
    html +=
      `<span class="sa-head-gap"></span>` +
      `<span class="sa-seg" role="group" aria-label="${escapeAttr(i18n("subagents.layout"))}">` +
      SA_LAYOUTS.map(
        (l) => `<button type="button" data-layout="${l}" aria-pressed="${saView.layout === l ? "true" : "false"}">${escapeAttr(i18n("subagents.layout." + l))}</button>`
      ).join("") +
      `</span>`;
    if (subagents.some((sa) => sa.startedAt)) {
      const on = Boolean(saView.replay);
      html += `<button type="button" class="sa-replay${on ? " on" : ""}" data-act="replay">${orchIconMarkup(on ? "stop" : "play", { size: 14 })}${escapeAttr(i18n(on ? "subagents.replay_stop" : "subagents.replay"))}</button>`;
    }
    return html;
  }

  /** The head's buttons, bound once: its markup is drawn again on every change. */
  function bindSaHead() {
    if (saView.headBound || !subagentsHead) return;
    saView.headBound = true;
    subagentsHead.addEventListener("click", (e) => {
      const t = e.target && typeof e.target.closest === "function" ? e.target.closest("[data-layout], [data-act]") : null;
      if (!t) return;
      const layout = t.getAttribute("data-layout");
      if (layout && SA_LAYOUTS.includes(layout) && layout !== saView.layout) {
        saView.layout = layout;
        try {
          localStorage.setItem("orchestra.subagents.layout", layout);
        } catch {
          // Remembered for this page only.
        }
        saView.moved = false;
        saView.fitted = "";
        saView.animateFit = true;
        renderSubagents();
      } else if (t.getAttribute("data-act") === "replay") {
        if (saView.replay) saStopReplay();
        else saStartReplay();
      }
    });
  }

  /** Play the turn back: agents appear when they started and finish when they did, ~40x faster. */
  function saStartReplay() {
    const starts = subagents.map((sa) => sa.startedAt).filter(Boolean);
    if (!starts.length) return;
    const t0 = Math.min(...starts) - 400;
    const t1 = Math.max(...subagents.map((sa) => sa.endedAt || (saBusy(sa) ? Date.now() : sa.startedAt || 0)));
    const span = Math.max(1000, t1 - t0);
    const real = Math.min(16000, Math.max(5000, span / 40));
    const r = { clock: t0, t0, t1, raf: 0 };
    saView.replay = r;
    saView.selected = "";
    saView.moved = false;
    saView.fitted = "";
    let last = performance.now();
    const tick = (now) => {
      if (saView.replay !== r) return;
      r.clock = Math.min(t1, r.clock + ((now - last) * span) / real);
      last = now;
      if (r.clock >= t1) {
        saStopReplay();
        return;
      }
      renderSubagents();
      r.raf = requestAnimationFrame(tick);
    };
    renderSubagents();
    r.raf = requestAnimationFrame(tick);
  }

  function saStopReplay() {
    if (!saView.replay) return;
    cancelAnimationFrame(saView.replay.raf);
    saView.replay = null;
    saView.fitted = "";
    renderSubagents();
  }

  function ensureSaStage() {
    bindSaHead();
    if (saView.stage) return;
    const stage = document.createElement("div");
    stage.className = "sa-stage";
    const world = document.createElement("div");
    world.className = "sa-world";
    const edges = document.createElement("div");
    edges.className = "sa-edges";
    world.appendChild(edges);
    stage.appendChild(world);
    const pop = document.createElement("section");
    pop.className = "sa-pop";
    pop.setAttribute("role", "dialog");
    pop.setAttribute("aria-modal", "false");
    stage.appendChild(pop);
    const zoom = document.createElement("div");
    zoom.className = "sa-zoom";
    const zoomBtn = (icon, label, fn, text) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "sa-zoom-btn" + (text ? " wide" : "");
      b.setAttribute("aria-label", label);
      b.innerHTML = orchIconMarkup(icon, { size: 15 }) + (text ? `<span>${escapeAttr(text)}</span>` : "");
      b.addEventListener("click", (e) => {
        e.stopPropagation();
        fn();
      });
      zoom.appendChild(b);
    };
    zoomBtn("minus", i18n("subagents.zoom_out"), () => saZoom(1 / 1.2));
    zoomBtn("plus", i18n("subagents.zoom_in"), () => saZoom(1.2));
    zoomBtn("expand", i18n("subagents.fit"), () => saFit(true, true), i18n("subagents.fit"));
    stage.appendChild(zoom);
    subagentsTree.appendChild(stage);
    Object.assign(saView, { stage, world, edges, pop });

    let drag = null;
    stage.addEventListener("pointerdown", (e) => {
      if (e.target && typeof e.target.closest === "function" && e.target.closest(".sa-node, .sa-pop, .sa-zoom")) return;
      drag = { x: e.clientX, y: e.clientY, vx: saView.x, vy: saView.y, moved: false };
      stage.classList.add("panning");
      if (typeof stage.setPointerCapture === "function") stage.setPointerCapture(e.pointerId);
    });
    stage.addEventListener("pointermove", (e) => {
      if (!drag) return;
      saView.x = drag.vx + e.clientX - drag.x;
      saView.y = drag.vy + e.clientY - drag.y;
      if (Math.abs(e.clientX - drag.x) + Math.abs(e.clientY - drag.y) > 4) {
        drag.moved = true;
        saView.moved = true;
      }
      saApplyView();
    });
    const endDrag = () => {
      if (drag && !drag.moved && saView.selected) saSelect("");
      drag = null;
      stage.classList.remove("panning");
    };
    stage.addEventListener("pointerup", endDrag);
    stage.addEventListener("pointercancel", endDrag);
    stage.addEventListener(
      "wheel",
      (e) => {
        // The card's text scrolls as text; the wheel moves the tree, and
        // zooms it only with Ctrl (a trackpad pinch arrives as Ctrl+wheel).
        if (e.target && typeof e.target.closest === "function" && e.target.closest(".sa-pop")) return;
        e.preventDefault();
        if (e.ctrlKey || e.metaKey) {
          const r = stage.getBoundingClientRect();
          saZoom(Math.exp(-e.deltaY * 0.0025), e.clientX - r.left, e.clientY - r.top);
          return;
        }
        const line = e.deltaMode === 1 ? 16 : 1;
        saView.x -= e.deltaX * line;
        saView.y -= e.deltaY * line;
        saView.moved = true;
        saApplyView();
      },
      { passive: false }
    );
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && saView.selected) saSelect("");
    });
    // A running agent's clock ticks while the tab is open; nothing runs
    // while it is not, or once every agent has finished.
    if (!saView.ticker) {
      saView.ticker = setInterval(() => {
        if (viewUp("subagents") && subagents.some(saBusy)) renderSubagents();
      }, 1000);
      if (saView.ticker && typeof saView.ticker.unref === "function") saView.ticker.unref();
    }
  }

  function drawSubagentTree() {
    const tree = saTree();
    const pos = saLayout(tree);
    const rel = saView.selected ? saLineage(tree, saView.selected) : null;

    let paths = "";
    tree.parentOf.forEach((parent, key) => {
      const a = pos.get(parent);
      const b = pos.get(key);
      const sa = tree.byKey.get(key);
      if (!a || !b || !sa) return;
      const cls = ["sa-edge", "status-" + sa.status];
      if (rel) cls.push(rel.has(key) && rel.has(parent) ? "hot" : "dim");
      paths += `<path class="${cls.join(" ")}" d="${saEdgePath(a, b)}"/>`;
    });
    saView.edges.innerHTML = `<svg class="sa-edges-svg" aria-hidden="true">${paths}</svg>`;

    const live = new Set(["lead"]);
    saPaintNode("lead", pos.get("lead"), saLeadNode(tree), rel);
    tree.all.forEach((sa) => {
      const key = saKey(sa);
      live.add(key);
      saPaintNode(key, pos.get(key), saAgentNode(sa, tree), rel, pos.get(tree.parentOf.get(key)));
    });
    saView.nodes.forEach((el, key) => {
      if (!live.has(key)) {
        el.remove();
        saView.nodes.delete(key);
      }
    });
    if (saView.selected && !live.has(saView.selected)) saView.selected = "";

    // Fit when the tree changed shape and the user has not moved it, and
    // only once the pane is on screen (a hidden pane measures zero).
    const shape = saView.layout + ":" + tree.all.length;
    if (!saView.moved && saView.fitted !== shape && saFit(false, Boolean(saView.fitted) || saView.animateFit)) {
      saView.fitted = shape;
      saView.animateFit = false;
    }
    saApplyView();
    if (saView.selected) saPaintPop(tree);
    else saView.pop.classList.remove("open");
  }

  function saLeadNode(tree) {
    const busy = tree.all.some(saBusy) || Boolean(saLead.startedAt && !saLead.endedAt);
    return {
      role: "lead",
      status: busy ? "running" : "done",
      name: i18n("subagents.lead"),
      time: saLeadClock() || i18nCount("subagents.count", tree.all.length),
      caption: i18n("subagents.lead_desc"),
      label: i18n("subagents.lead"),
      kids: (tree.kids.get("lead") || []).length,
    };
  }

  function saAgentNode(sa, tree) {
    const usage = sa.taskId ? saUsage.get(sa.taskId) : null;
    const goal = String(sa.goal || sa.label || saKey(sa));
    const status = sa.status || "done";
    const clock = saClock(saElapsed(sa));
    return {
      role: subagentRole(sa.type),
      status,
      name: subagentRoleName(sa.type),
      time: status === "error" || status === "incomplete" || status === "waiting" || !clock ? i18n("subagents.status." + status) : clock,
      caption: graphCaption(goal),
      label: `${subagentRoleName(sa.type)}: ${goal}. ${i18n("subagents.status." + status)}`,
      kids: sa.taskId ? (tree.kids.get(sa.taskId) || []).length : 0,
      dept: saAgentName(sa),
      tier: subagentTierLabel(sa.tier),
      model: saModelShort(sa.model),
      tokens: usage ? formatTok(usage.in + usage.out) : "",
    };
  }

  function saPaintNode(key, p, o, rel, from) {
    let el = saView.nodes.get(key);
    if (!el) {
      el = document.createElement("button");
      el.type = "button";
      el.className = "sa-node spawning";
      el.setAttribute("data-key", key);
      el.addEventListener("click", (e) => {
        e.stopPropagation();
        saSelect(saView.selected === key ? "" : key);
      });
      saView.world.appendChild(el);
      saView.nodes.set(key, el);
      // A new agent grows out of the one that started it.
      if (from && p) {
        el.style.left = from.x + "px";
        el.style.top = from.y + "px";
      }
      requestAnimationFrame(() =>
        requestAnimationFrame(() => {
          el.classList.remove("spawning");
          const at = saView.pos.get(key);
          if (at) {
            el.style.left = at.x + "px";
            el.style.top = at.y + "px";
          }
        })
      );
      if (from && p) return saPaintNodeBody(el, key, o, rel);
    }
    saPaintNodeBody(el, key, o, rel);
    if (p) {
      el.style.left = p.x + "px";
      el.style.top = p.y + "px";
    }
  }

  function saPaintNodeBody(el, key, o, rel) {
    el.className =
      `sa-node role-${o.role} status-${o.status}` +
      (key === "lead" ? " lead" : "") +
      (saView.selected === key ? " selected" : "") +
      (rel && !rel.has(key) ? " dim" : "") +
      (el.classList.contains("spawning") ? " spawning" : "");
    el.setAttribute("aria-label", o.label);
    el.title = o.caption;
    el.innerHTML =
      `<span class="sa-glyph">${orchIconMarkup(SA_ROLE_ICON[o.role] || "tool", { size: 17 })}<span class="sa-st"></span></span>` +
      `<span class="sa-name">${escapeAttr(o.name)}${o.dept ? `<span class="sa-dept"> · ${escapeAttr(o.dept)}</span>` : ""}</span>` +
      `<span class="sa-time">${escapeAttr(o.time)}</span>` +
      `<span class="sa-task">${escapeAttr(o.caption)}</span>` +
      (o.tier || o.model || o.tokens
        ? `<span class="sa-meta">` +
          (o.tier ? `<span class="sa-tier">${escapeAttr(o.tier)}</span>` : "") +
          (o.model ? `<span class="sa-model" title="${escapeAttr(o.model)}">${escapeAttr(o.model)}</span>` : "") +
          (o.tokens ? `<span class="sa-tok">${escapeAttr(i18n("subagents.tok.short", { n: o.tokens }))}</span>` : "") +
          `</span>`
        : "") +
      (o.kids ? `<span class="sa-kids">${o.kids}</span>` : "");
  }

  function saLineage(tree, key) {
    const set = new Set([key]);
    let k = key;
    while (tree.parentOf.has(k)) {
      k = tree.parentOf.get(k);
      set.add(k);
    }
    const down = (x) =>
      (tree.kids.get(x) || []).forEach((c) => {
        set.add(saKey(c));
        if (c.taskId) down(c.taskId);
      });
    down(key === "lead" ? "lead" : (tree.byKey.get(key) || {}).taskId || "");
    return set;
  }

  function saSelect(key) {
    if (key !== saView.selected) {
      saView.stepsOpen = false;
      saView.taskOpen = false;
    }
    saView.selected = key;
    drawSubagentTree();
    // Blocks and the view may still be easing into place; the card follows
    // where its block ends up.
    clearTimeout(saView.placeTimer);
    if (key) saView.placeTimer = setTimeout(() => saView.selected === key && saPlacePop(), 560);
  }

  function saApplyView() {
    if (!saView.world) return;
    saView.world.style.transform = `translate(${saView.x}px, ${saView.y}px) scale(${saView.k})`;
    if (saView.selected) saPlacePop();
  }

  /** Fit the whole tree in the pane; false while the pane is not on screen. */
  function saFit(byUser, animate) {
    const stage = saView.stage;
    if (!stage || typeof stage.getBoundingClientRect !== "function") return false;
    const r = stage.getBoundingClientRect();
    if (!r || !r.width || !r.height) return false;
    const pos = saLayout(saTree());
    const ps = [...pos.values()];
    if (!ps.length) return false;
    const xs = ps.map((p) => p.x);
    const ys = ps.map((p) => p.y);
    const x0 = Math.min(...xs) - 140;
    const x1 = Math.max(...xs) + 140;
    const y0 = Math.min(...ys) - 60;
    const y1 = Math.max(...ys) + 70;
    saView.k = Math.max(0.35, Math.min(1, Math.min(r.width / (x1 - x0), r.height / (y1 - y0))));
    saView.x = r.width / 2 - ((x0 + x1) / 2) * saView.k;
    saView.y = Math.max(24, r.height / 2 - ((y0 + y1) / 2) * saView.k);
    if (byUser) saView.moved = false;
    if (byUser || animate) saGlide();
    saApplyView();
    return true;
  }

  /** The next move of the view eases there instead of jumping. */
  function saGlide() {
    const w = saView.world;
    if (!w) return;
    w.classList.add("gliding");
    clearTimeout(saView.glideTimer);
    saView.glideTimer = setTimeout(() => {
      w.classList.remove("gliding");
      if (saView.selected) saPlacePop();
    }, 260);
  }

  /** Bring a node to the middle, leaving room for its card on the right. @param {string} key */
  function saCenterOn(key) {
    const p = saView.pos.get(key);
    const stage = saView.stage;
    if (!p || !stage) return;
    const r = stage.getBoundingClientRect();
    saView.x = r.width / 2 - Math.min(200, r.width / 4) - p.x * saView.k;
    saView.y = r.height / 2 - p.y * saView.k;
    saView.moved = true;
    saGlide();
    saApplyView();
  }

  function saZoom(f, cx, cy) {
    const stage = saView.stage;
    if (!stage) return;
    const r = stage.getBoundingClientRect();
    const px = cx == null ? r.width / 2 : cx;
    const py = cy == null ? r.height / 2 : cy;
    const k = Math.max(0.3, Math.min(2, saView.k * f));
    saView.x = px - ((px - saView.x) * k) / saView.k;
    saView.y = py - ((py - saView.y) * k) / saView.k;
    saView.k = k;
    saView.moved = true;
    saApplyView();
  }

  /** The card beside the selected node. */
  function saPaintPop(tree) {
    const key = saView.selected;
    const pop = saView.pop;
    const sec = (title, body) => `<div class="sa-sec"><h3>${escapeAttr(title)}</h3>${body}</div>`;
    let html = "";
    if (key === "lead") {
      const busy = tree.all.some(saBusy) || Boolean(saLead.startedAt && !saLead.endedAt);
      const lm = saLeadModel();
      const leadClock = saLeadClock();
      const goalText = saGoalText();
      const leadFacts = [
        lm.model ? [i18n("subagents.fact.model"), `<span class="sa-mono" title="${escapeAttr(lm.model)}">${escapeAttr(lm.model)}</span>`] : null,
        lm.tier ? [i18n("subagents.fact.tier"), escapeAttr(lm.tier)] : null,
        leadClock ? [i18n("subagents.fact.time"), escapeAttr(leadClock)] : null,
        saLead.calls ? [i18n("subagents.fact.calls"), String(saLead.calls)] : null,
        [i18n("subagents.fact.agents"), escapeAttr(subagentsSummary(tree.all) || "0")],
      ].filter(Boolean);
      html +=
        saPopHead("lead", i18n("subagents.lead"), i18n("subagents.lead_desc")) +
        `<div class="sa-pop-status"><span class="sa-pill ${busy ? "running" : "done"}"><i></i>${escapeAttr(i18n("subagents.status." + (busy ? "running" : "done")))}${busy && leadClock ? " · " + escapeAttr(leadClock) : ""}</span></div>` +
        (goalText ? sec(i18n("subagents.sec.goal"), `<p>${escapeAttr(clipText(goalText, 600))}</p>`) : "") +
        (busy && saLead.now ? sec(i18n("subagents.sec.now"), `<div class="sa-now"><span></span><p>${escapeAttr(saLead.now)}</p></div>`) : "") +
        sec(i18n("subagents.sec.facts"), `<dl class="sa-facts">${leadFacts.map(([k, v]) => `<dt>${escapeAttr(k)}</dt><dd>${v}</dd>`).join("")}</dl>`) +
        (orchestraPhase ? sec(i18n("subagents.phase"), `<p>${escapeAttr(orchestraPhase)}</p>`) : "") +
        saUsageSec(saUsageTotal(), i18n("subagents.sec.spend_all")) +
        saChildrenSec(tree.kids.get("lead") || []) +
        saMessagesSec(saMessages) +
        `<div class="sa-pop-actions"><button type="button" class="sa-btn" data-act="chat">${orchIconMarkup("chat", { size: 15 })}${escapeAttr(i18n("subagents.open_chat"))}</button></div>`;
    } else {
      const sa = tree.byKey.get(key);
      if (!sa) return;
      const live = saLive(sa);
      const role = subagentRole(sa.type);
      const status = sa.status || "done";
      const clock = saClock(saElapsed(sa));
      const goal = String(sa.goal || sa.label || key);
      const parentKey = tree.parentOf.get(key);
      const parent = parentKey && parentKey !== "lead" ? tree.byKey.get(parentKey) : null;
      const tierText = saTierText(sa.tier);
      const modelRows = [
        [i18n("subagents.fact.model"), sa.model ? `<span class="sa-mono" title="${escapeAttr(sa.model)}">${escapeAttr(sa.model)}</span>` : escapeAttr(i18n("subagents.model_unknown"))],
        [i18n("subagents.fact.tier"), escapeAttr(tierText)],
      ];
      const facts = [
        ...modelRows,
        saAgentName(sa) ? [i18n("subagents.fact.dept"), `<span class="sa-mono">${escapeAttr(saAgentName(sa))}</span>`] : null,
        clock ? [i18n("subagents.fact.time"), escapeAttr(clock)] : null,
        live.toolCount ? [i18n("subagents.fact.calls"), String(live.toolCount)] : null,
        [i18n("subagents.fact.parent"), escapeAttr(parent ? subagentRoleName(parent.type) : i18n("subagents.lead"))],
      ].filter(Boolean);
      const dl = (rows) => `<dl class="sa-facts">${rows.map(([k, v]) => `<dt>${escapeAttr(k)}</dt><dd>${v}</dd>`).join("")}</dl>`;
      const waitFor = Array.isArray(sa.waitingFor) ? sa.waitingFor : [];
      const waitSec =
        status === "waiting" && (waitFor.length || sa.waitReason)
          ? sec(
              i18n("subagents.sec.waiting"),
              (waitFor.length
                ? `<div class="sa-chips">${waitFor
                    .map((id) => {
                      const w = tree.byKey.get(id);
                      const r = w ? subagentRole(w.type) : "agent";
                      return `<button type="button" class="sa-chip role-${r} status-${escapeAttr((w && w.status) || "done")}" data-go="${escapeAttr(id)}">${orchIconMarkup(SA_ROLE_ICON[r] || "tool", { size: 13 })}${escapeAttr(w ? subagentRoleName(w.type) : id)}</button>`;
                    })
                    .join("")}</div>`
                : "") + (sa.waitReason ? `<p class="sa-note">${escapeAttr(sa.waitReason)}</p>` : "")
            )
          : "";
      const files = Array.isArray(live.files) ? live.files : [];
      html +=
        saPopHead(role, subagentRoleName(sa.type), i18n("role." + role + ".desc")) +
        `<div class="sa-pop-status"><span class="sa-pill ${escapeAttr(status)}"><i></i>${escapeAttr(i18n("subagents.status." + status))}${saBusy(sa) && clock ? " · " + escapeAttr(clock) : ""}</span></div>` +
        sec(
          i18n("subagents.sec.task"),
          goal.length > 420
            ? `<p class="sa-long${saView.taskOpen ? "" : " clamped"}">${escapeAttr(goal)}</p><button type="button" class="sa-more" data-act="more">${escapeAttr(i18n(saView.taskOpen ? "subagents.less" : "subagents.more"))}</button>`
            : `<p>${escapeAttr(goal)}</p>`
        ) +
        waitSec +
        (saBusy(sa) && live.now
          ? sec(i18n(status === "waiting" ? "subagents.sec.waits_on" : "subagents.sec.now"), `<div class="sa-now"><span></span><p>${escapeAttr(live.now)}</p></div>`)
          : "") +
        (status === "error" && sa.error ? sec(i18n("subagents.sec.error"), `<div class="sa-err">${escapeAttr(sa.error)}</div>`) : "") +
        (status === "incomplete" && sa.error ? sec(i18n("subagents.sec.incomplete"), `<p>${escapeAttr(sa.error)}</p>`) : "") +
        ((status === "done" || status === "incomplete") && sa.result ? sec(i18n("subagents.sec.result"), `<p>${escapeAttr(sa.result)}</p>`) : "") +
        (files.length
          ? sec(
              i18n("subagents.sec.files"),
              `<ul class="sa-files">${files
                .slice(0, 12)
                .map(
                  ([op, f]) =>
                    `<li><span class="sa-op${op === "w" ? " w" : ""}">${escapeAttr(i18n(op === "w" ? "subagents.file.write" : "subagents.file.read"))}</span><span class="sa-mono" title="${escapeAttr(f)}">${escapeAttr(f)}</span></li>`
                )
                .join("")}</ul>`
            )
          : "") +
        saUsageSec(sa.taskId ? saUsage.get(sa.taskId) : null, i18n("subagents.sec.spend")) +
        saMessagesSec(saMessagesOf(sa)) +
        sec(i18n("subagents.sec.facts"), dl(facts)) +
        saChildrenSec(sa.taskId ? tree.kids.get(sa.taskId) || [] : []) +
        (saView.stepsOpen ? saStepsSec(live) : "") +
        (saChatTarget(sa) || saSteps(live).length
          ? `<div class="sa-pop-actions">` +
            (saChatTarget(sa) ? `<button type="button" class="sa-btn" data-act="chat">${orchIconMarkup("chat", { size: 15 })}${escapeAttr(i18n("subagents.open_chat"))}</button>` : "") +
            (saSteps(live).length
              ? `<button type="button" class="sa-btn${saView.stepsOpen ? " on" : ""}" data-act="steps" aria-pressed="${saView.stepsOpen ? "true" : "false"}">${orchIconMarkup("list", { size: 15 })}${escapeAttr(i18n("subagents.steps", { n: saSteps(live).length }))}</button>`
              : "") +
            `</div>`
          : "");
    }
    pop.innerHTML = html;
    pop.classList.add("open");
    const close = pop.querySelector && pop.querySelector(".sa-close");
    if (close) close.addEventListener("click", () => saSelect(""));
    if (pop.querySelectorAll) {
      pop.querySelectorAll("[data-go]").forEach((b) =>
        b.addEventListener("click", () => {
          const go = b.getAttribute("data-go");
          saSelect(go);
          saCenterOn(go);
        })
      );
      const more = pop.querySelector('[data-act="more"]');
      if (more) {
        more.addEventListener("click", () => {
          saView.taskOpen = !saView.taskOpen;
          drawSubagentTree();
        });
      }
      const steps = pop.querySelector('[data-act="steps"]');
      if (steps) {
        steps.addEventListener("click", () => {
          saView.stepsOpen = !saView.stepsOpen;
          drawSubagentTree();
        });
      }
      const chat = pop.querySelector('[data-act="chat"]');
      if (chat) {
        chat.addEventListener("click", () => {
          const sa = tree.byKey.get(key);
          const users = key === "lead" && messagesEl && messagesEl.querySelectorAll ? messagesEl.querySelectorAll(".msg.user") : null;
          const target = sa ? saChatTarget(sa) : users && users.length ? users[users.length - 1] : null;
          setView("chat");
          if (target && typeof target.scrollIntoView === "function") target.scrollIntoView({ block: "center", behavior: "smooth" });
        });
      }
    }
    saPlacePop();
  }

  /** The agent's tool calls in the order it made them. */
  function saSteps(live) {
    return live && Array.isArray(live.steps) ? live.steps : [];
  }

  function saStepsSec(live) {
    const steps = saSteps(live);
    if (!steps.length) return "";
    const shown = steps.slice(-40);
    return (
      `<div class="sa-sec"><h3>${escapeAttr(i18n("subagents.sec.steps", { n: steps.length }))}</h3><ol class="sa-steps" start="${steps.length - shown.length + 1}">` +
      shown
        .map((st) => `<li><span class="sa-step-name">${escapeAttr(st.name)}</span>${st.detail ? `<span class="sa-mono" title="${escapeAttr(st.detail)}">${escapeAttr(st.detail)}</span>` : ""}</li>`)
        .join("") +
      `</ol></div>`
    );
  }

  function saPopHead(role, name, desc) {
    return (
      `<div class="sa-pop-head role-${role}">` +
      `<span class="sa-glyph">${orchIconMarkup(SA_ROLE_ICON[role] || "tool", { size: 19 })}</span>` +
      `<div><div class="sa-pop-title">${escapeAttr(name)}</div><div class="sa-pop-desc">${escapeAttr(desc)}</div></div>` +
      `<button type="button" class="sa-close" aria-label="${escapeAttr(i18n("subagents.close"))}">${orchIconMarkup("close", { size: 15 })}</button>` +
      `</div>`
    );
  }

  function saChildrenSec(children) {
    if (!children.length) return "";
    return (
      `<div class="sa-sec"><h3>${escapeAttr(i18n("subagents.sec.started", { n: children.length }))}</h3><div class="sa-chips">` +
      children
        .map((c) => {
          const role = subagentRole(c.type);
          return `<button type="button" class="sa-chip role-${role} status-${escapeAttr(c.status || "done")}" data-go="${escapeAttr(saKey(c))}">${orchIconMarkup(SA_ROLE_ICON[role] || "tool", { size: 13 })}${escapeAttr(subagentRoleName(c.type))}</button>`;
        })
        .join("") +
      `</div></div>`
    );
  }

  /** The block in the chat a subagent's calls are under. */
  function saChatTarget(sa) {
    const live = saLive(sa);
    return (sa.parentToolCallId && toolBlocks.get(sa.parentToolCallId)) || (live && live.toolsEl) || null;
  }

  function saPlacePop() {
    const el = saView.nodes.get(saView.selected);
    const pop = saView.pop;
    const stage = saView.stage;
    if (!el || !pop || !stage || typeof el.getBoundingClientRect !== "function") return;
    const r = el.getBoundingClientRect();
    const s = stage.getBoundingClientRect();
    const w = pop.offsetWidth || 360;
    const h = pop.offsetHeight || 0;
    let left = r.right - s.left + 14;
    if (left + w > s.width - 12) left = r.left - s.left - w - 14;
    if (left < 12) left = Math.max(12, Math.min(s.width - w - 12, r.left - s.left));
    const top = Math.max(12, Math.min(s.height - h - 60, r.top - s.top - 8));
    pop.style.left = left + "px";
    pop.style.top = top + "px";
  }

  /**
   * What a subagent is doing, from its own tool calls: the last call is
   * "now", the files it read and wrote are its files. The editor host sends
   * the calls as child tool blocks, the web host as childActivity.
   * @param {string} taskId @param {string} toolName @param {string} argsRaw
   * @param {"start"|"complete"} phase @param {boolean} count
   */
  function noteChildActivity(taskId, toolName, argsRaw, phase, count) {
    const node = taskId ? subagentByTask.get(taskId) : null;
    if (!node) return;
    if (phase === "start" && count) node.toolCount = (node.toolCount || 0) + 1;
    const parts = toolRowParts(toolName, argsRaw || "", "");
    node.now = parts.detail ? `${parts.name} · ${parts.detail}` : parts.name;
    // One step per call: its start names the tool, its end the arguments
    // that streamed in between.
    const steps = Array.isArray(node.steps) ? node.steps : (node.steps = []);
    if (phase === "start" || !steps.length || steps[steps.length - 1].done) {
      steps.push({ name: parts.name, detail: parts.detail || "", done: phase === "complete" });
      if (steps.length > 300) steps.splice(0, steps.length - 300);
    } else {
      Object.assign(steps[steps.length - 1], { name: parts.name, detail: parts.detail || "", done: true });
    }
    const path = toolPathFromArgs(toolName, argsRaw || "", "");
    if (phase === "complete" && path) {
      const files = Array.isArray(node.files) ? node.files : (node.files = []);
      const op = toolKind(toolName) === "write" ? "w" : "r";
      const at = files.findIndex(([, f]) => f === path);
      if (at < 0) files.push([op, path]);
      else if (op === "w") files[at][0] = "w";
    }
    renderSubagents();
  }

  /** A subagent's finished model call. @param {string} taskId @param {any} u */
  function noteChildUsage(taskId, u) {
    const acc = saUsage.get(taskId) || { in: 0, out: 0, cost: 0, calls: 0, ctx: 0, window: 0 };
    const num = (v) => (typeof v === "number" && v > 0 ? v : 0);
    acc.in += num(u.prompt_tokens);
    acc.out += num(u.completion_tokens);
    acc.cost += num(u.cost_usd);
    acc.calls++;
    if (num(u.prompt_tokens)) acc.ctx = u.prompt_tokens;
    if (num(u.context_tokens)) acc.window = u.context_tokens;
    saUsage.set(taskId, acc);
    renderSubagents();
  }

  /** A message between agents of the agency. */
  function noteAgentMessage(msg) {
    saMessages.push({
      channel: String(msg.channel || ""),
      from: String(msg.from || ""),
      to: String(msg.to || ""),
      kind: String(msg.kind || ""),
      content: String(msg.content || ""),
      taskId: String(msg.taskId || ""),
    });
    if (saMessages.length > 200) saMessages.splice(0, saMessages.length - 200);
    renderSubagents();
  }

  /** "claude-sonnet-5-5" out of "anthropic/claude-sonnet-5-5". @param {string} model */
  function saModelShort(model) {
    const m = String(model || "").trim();
    return m.slice(m.lastIndexOf("/") + 1);
  }

  /** "L3 · Worker · focused"; "" for no tier. @param {string} tier */
  function saTierText(tier) {
    const label = subagentTierLabel(tier);
    if (!label) return i18n("subagents.tier.parent");
    const key = "orch.role." + String(tier || "").toLowerCase();
    const name = i18n(key);
    return name && name !== key ? `${label} · ${name}` : label;
  }

  /** What the Orchestrator runs on: the planner (L5) in orchestra mode, the chat's model otherwise. */
  function saLeadModel() {
    const roles = (orchestraRolesInfo && orchestraRolesInfo.roles) || [];
    const planner = roles.find((r) => r.key === "planner");
    const models = planner ? orchRoleModels(planner) : [];
    if (modeId === "orchestra" && models.length) return { model: models[0], tier: "L5" };
    return { model: currentModel || "", tier: modeId === "orchestra" ? "L5" : "" };
  }

  /** The Orchestrator's time on the turn: running, or what the last turn took. */
  function saLeadClock() {
    if (!saLead.startedAt) return "";
    return saClock((saLead.endedAt || (saView.replay ? saView.replay.clock : Date.now())) - saLead.startedAt);
  }

  /** The user's message the turn answers: the one heard last, or the last in the chat. */
  function saGoalText() {
    if (saTurnGoal) return saTurnGoal;
    if (!messagesEl || typeof messagesEl.querySelectorAll !== "function") return "";
    const users = messagesEl.querySelectorAll(".msg.user");
    const last = users && users.length ? users[users.length - 1] : null;
    return last ? String(last.textContent || "").trim() : "";
  }

  /** A call of the Orchestrator's own. */
  function noteLeadActivity(toolName, argsRaw, phase) {
    if (phase === "start") {
      saLead.calls++;
      return;
    }
    const parts = toolRowParts(toolName, argsRaw || "", "");
    saLead.now = parts.detail ? `${parts.name} · ${parts.detail}` : parts.name;
    renderSubagents();
  }

  function noteLeadTurn(phase) {
    if (phase === "start") Object.assign(saLead, { startedAt: Date.now(), endedAt: 0, calls: 0, now: "" });
    else if (saLead.startedAt) Object.assign(saLead, { endedAt: Date.now(), now: "" });
    renderSubagents();
  }

  /**
   * A reopened chat's tab, rebuilt from the session's log: each subagent's
   * model, tier and times, its calls and files, its spend and its mail — what
   * the live events carried and the chat itself does not keep.
   */
  function saRebuildFromLog(events) {
    if (!Array.isArray(events)) return;
    const agentEvents = events.filter((e) => e && e.type === "agent/event" && e.data && typeof e.data.type === "string");
    if (!agentEvents.some((e) => e.data.type === "child_started")) return;
    saUsage.clear();
    saMessages.length = 0;
    subagentByTask.forEach((n) => Object.assign(n, { steps: [], files: [], toolCount: 0, now: "" }));
    const args = new Map();
    const names = new Map();
    // Claude's deltas named no call before 2026-10: a log of then ties a
    // delta to its call by the task and the call's index in the step.
    const callAt = new Map();
    let lastTurn = "";
    agentEvents.forEach((e) => {
      if (e.data.turn_id && !e.data.task_id) lastTurn = e.data.turn_id;
    });
    const lead = { startedAt: 0, endedAt: 0, calls: 0, now: "" };
    saBatch = true;
    try {
      agentEvents.forEach((e) => {
        const d = e.data;
        const at = Number(e.time_ms) || 0;
        const child = d.scope === "child" && d.task_id;
        if (d.turn_id === lastTurn && !child) {
          if (!lead.startedAt) lead.startedAt = at;
          if (d.type === "done") lead.endedAt = at;
          if (d.type === "tool_call_start") lead.calls++;
        }
        switch (d.type) {
          case "child_started":
            handleChildLifecycle({
              phase: "started",
              quiet: true,
              at,
              taskId: d.task_id,
              parentToolCallId: d.parent_tool_call_id,
              parentTaskId: d.parent_task_id,
              depth: d.depth,
              subagentType: d.subagent_type,
              tier: d.tier,
              model: d.model,
              agent: d.agent,
              content: d.content,
            });
            break;
          case "child_queued":
            handleChildLifecycle({ phase: "queued", quiet: true, at, taskId: d.task_id, waitingFor: d.waiting_for, reason: d.reason });
            break;
          case "child_done":
            handleChildLifecycle({ phase: "done", quiet: true, at, taskId: d.task_id, status: d.status, error: d.error, result: d.content });
            break;
          case "step_usage":
            if (child && d.data && typeof d.data === "object") noteChildUsage(d.task_id, d.data);
            break;
          case "agent_message":
            noteAgentMessage({ channel: d.channel, from: d.from, to: d.to, kind: d.kind, content: d.content, taskId: d.task_id });
            break;
          case "tool_call_start":
            if (child && d.tool_call_id) {
              names.set(d.tool_call_id, d.tool_call_name || "");
              args.set(d.tool_call_id, "");
              callAt.set(d.task_id + ":" + (d.tool_call_index || 0), d.tool_call_id);
              noteChildActivity(d.task_id, d.tool_call_name || "", "", "start", true);
            }
            break;
          case "tool_call_delta": {
            const id = d.tool_call_id || (child ? callAt.get(d.task_id + ":" + (d.tool_call_index || 0)) : "");
            if (id && args.has(id)) args.set(id, args.get(id) + (d.args_delta || ""));
            break;
          }
          case "tool_call_completed":
            if (child && d.tool_call_id) {
              noteChildActivity(d.task_id, d.tool_call_name || names.get(d.tool_call_id) || "", args.get(d.tool_call_id) || "", "complete", false);
              args.delete(d.tool_call_id);
            }
            break;
          default:
            break;
        }
      });
    } finally {
      saBatch = false;
    }
    // A turn still running keeps the clock the live events started.
    if (!saLead.startedAt || saLead.endedAt) Object.assign(saLead, lead);
    // An agent the log saw start and never saw end belongs to a turn that is
    // over: it did not finish, it was cut off.
    if (lead.endedAt) {
      subagentByTask.forEach((n, id) => {
        if (n.status === "running" || n.status === "waiting") upsertSubagentTask(id, { status: "error", endedAt: lead.endedAt, error: n.error || i18n("subagents.cut_off") });
      });
    }
    renderSubagents();
  }

  /** The agency address a subagent runs under, when it says more than its role. */
  function saAgentName(sa) {
    const a = String(sa.agent || "").trim();
    return a && a.toLowerCase() !== String(sa.type || "").toLowerCase() ? a : "";
  }

  /** Who an address is, for a message line: "Architecture · backend", "Orchestrator". @param {string} addr */
  function saAddressName(addr) {
    const a = String(addr || "");
    if (!a || a === "lead" || a === "root" || a === "orchestrator") return i18n("subagents.lead");
    const sa = saAddressOwner(a);
    return sa ? `${subagentRoleName(sa.type)} · ${a}` : a;
  }

  /**
   * Who answers to an address: the shallowest agent under it. A department's
   * workers carry its address too, and its mail is the Lead's, not theirs.
   */
  function saAddressOwner(addr) {
    let best = null;
    subagents.forEach((s) => {
      if (s.agent === addr && (!best || (s.depth || 0) < (best.depth || 0))) best = s;
    });
    return best;
  }

  /** The messages an agent sent or got, oldest first. */
  function saMessagesOf(sa) {
    const a = sa.agent || "";
    const owns = a && saAddressOwner(a) && saKey(saAddressOwner(a)) === saKey(sa);
    return saMessages.filter((m) => (sa.taskId && m.taskId === sa.taskId) || (owns && (m.from === a || m.to === a)));
  }

  /** Every subagent's spend added up, for the Lead's card. */
  function saUsageTotal() {
    const t = { in: 0, out: 0, cost: 0, calls: 0, ctx: 0, window: 0 };
    saUsage.forEach((u) => {
      t.in += u.in;
      t.out += u.out;
      t.cost += u.cost;
      t.calls += u.calls;
    });
    return t;
  }

  function saUsageSec(u, title) {
    if (!u || !u.calls) return "";
    const rows = [
      [i18n("subagents.fact.tokens"), `${formatTok(u.in)} ${i18n("subagents.tok.in")} · ${formatTok(u.out)} ${i18n("subagents.tok.out")}`],
      u.cost > 0 ? [i18n("subagents.fact.cost"), formatUsd(u.cost)] : null,
      [i18n("subagents.fact.model_calls"), String(u.calls)],
      u.ctx ? [i18n("subagents.fact.context"), u.window ? `${formatTok(u.ctx)} / ${formatTok(u.window)}` : formatTok(u.ctx)] : null,
    ].filter(Boolean);
    return (
      `<div class="sa-sec"><h3>${escapeAttr(title)}</h3><dl class="sa-facts">` +
      rows.map(([k, v]) => `<dt>${escapeAttr(k)}</dt><dd>${escapeAttr(v)}</dd>`).join("") +
      `</dl></div>`
    );
  }

  function saMessagesSec(list) {
    if (!list.length) return "";
    const shown = list.slice(-8);
    return (
      `<div class="sa-sec"><h3>${escapeAttr(i18n("subagents.sec.messages", { n: list.length }))}</h3><ul class="sa-msgs">` +
      shown
        .map(
          (m) =>
            `<li><div class="sa-msg-head"><span>${escapeAttr(saAddressName(m.from))}</span><span class="sa-msg-arrow">→</span><span>${escapeAttr(saAddressName(m.to))}</span>` +
            (m.kind ? `<span class="sa-msg-kind">${escapeAttr(m.kind)}</span>` : "") +
            `</div><p>${escapeAttr(clipText(m.content, 280))}</p></li>`
        )
        .join("") +
      `</ul></div>`
    );
  }

  /** The phase the Lead set, from the state.md it wrote. @param {string} argsRaw */
  function noteOrchestraPhase(argsRaw) {
    const args = parseToolArgs(argsRaw || "");
    const m = /phase:\s*([a-z]+)/.exec(String(args.content || ""));
    if (m && SA_PHASES.includes(m[1]) && m[1] !== orchestraPhase) {
      orchestraPhase = m[1];
      renderSubagents();
    }
  }

  function syncSubagentsTab() {
    if (!viewSubagentsBtn) return;
    const n = subagents.length;
    const running = subagents.some(saBusy);
    viewSubagentsBtn.classList.toggle("hidden", n === 0);
    viewSubagentsBtn.classList.toggle("has-running", running);
    if (subagentsCountEl) subagentsCountEl.textContent = n ? String(n) : "";
    if (viewHost) viewHost.agents(n, running);
    else if (!n && viewUp("subagents")) setView("chat");
  }

  /** "2 running · 5 done · 1 unfinished · 1 failed", the parts there are. */
  function subagentsSummary(list) {
    const count = { running: 0, waiting: 0, done: 0, incomplete: 0, error: 0 };
    (list || subagents).forEach((s) => {
      if (s.status === "error") count.error++;
      else if (s.status === "incomplete") count.incomplete++;
      else if (s.status === "done") count.done++;
      else if (s.status === "waiting") count.waiting++;
      else count.running++;
    });
    const parts = [];
    if (count.running) parts.push(i18n("subagents.running", { n: count.running }));
    if (count.waiting) parts.push(i18n("subagents.waiting", { n: count.waiting }));
    if (count.done) parts.push(i18n("subagents.done", { n: count.done }));
    if (count.incomplete) parts.push(i18n("subagents.unfinished", { n: count.incomplete }));
    if (count.error) parts.push(i18n("subagents.failed", { n: count.error }));
    return parts.join(" · ");
  }

  /**
   * How a call that no child answered for ended, by its result; null when it
   * never ran. The result may be cut (the core previews 256 bytes), so its
   * leading fields are read from the text: `task` writes description, error,
   * result, status, and `task_wait` task_id, status, result, error.
   * @param {string} name @param {string} content
   * @returns {{status: string, error: string} | null}
   */
  function subagentCallEnd(name, content) {
    const res = String(content || "").trim();
    const outcome = toolCallOutcome(res);
    if (outcome === "skipped") return null;
    let status = "";
    let error = "";
    if (res.startsWith("{")) {
      try {
        const o = JSON.parse(res);
        status = String(o.status || "");
        error = typeof o.error === "string" ? o.error : "";
      } catch {
        const str = '"((?:[^"\\\\]|\\\\.)*)';
        status = (new RegExp(`^\\{"task_id":${str}","status":${str}"`).exec(res) || [])[2] || "";
        error = (new RegExp(`^\\{(?:"description":${str}",)?"error":${str}`).exec(res) || [])[2] || "";
      }
    } else if (outcome === "failed") {
      error = res;
    }
    // What a spawn or a cancel reports is the call's own success, and a wait
    // that gave up says nothing bad about the agent.
    const ofAgent = name === "task" || name === "task_wait";
    if (ofAgent && status === "incomplete") return { status, error };
    const well = !status || status === "done" || status === "still_running" || !ofAgent;
    if (error || outcome === "failed" || !well) return { status: "error", error: error || status || res };
    return { status: "done", error: "" };
  }

  function trackSubagent(msg, phase, argsRaw) {
    const name = msg.toolName || "";
    if (!["task", "task_spawn", "task_wait", "task_cancel"].includes(name)) {
      return;
    }
    const id = msg.toolCallId || `${name}-${msg.step ?? subagents.length}`;
    if (phase === "start") {
      subagents.push({
        id,
        type: "agent",
        label: toolDisplayName(name),
        status: name === "task_wait" ? "waiting" : "running",
      });
    } else if (phase === "update" || phase === "complete") {
      const sa = subagents.find((s) => s.id === id);
      if (!sa) return;
      const args = parseToolArgs(argsRaw || "");
      const st = args.subagent_type || args.subagentType || sa.type;
      if (st) sa.type = String(st);
      if (args.tier) sa.tier = String(args.tier);
      if (args.model) sa.model = String(args.model);
      let desc = humanizeTaskLabel(args.description || args.prompt || args.goal || "");
      if (!desc && Array.isArray(args.workorders) && args.workorders.length) {
        const first = args.workorders[0] || {};
        const wo = first.intent || first.title || first.goal || first.description || "";
        desc = wo
          ? args.workorders.length > 1
            ? `${wo} (+${args.workorders.length - 1})`
            : String(wo)
          : `${args.workorders.length} workorders`;
      }
      if (desc) {
        const d = String(desc).trim();
        sa.goal = d;
        sa.label = d.length > 48 ? d.slice(0, 45) + "…" : d;
      }
      if (phase === "complete" && !sa.taskId) {
        // Rows adopted by a child (taskId set) get their status from
        // childLifecycle events; a completed spawn call must not override it.
        const end = subagentCallEnd(name, msg.content);
        if (!end) subagents.splice(subagents.indexOf(sa), 1);
        else {
          sa.status = end.status;
          if (end.error) sa.error = end.error;
        }
      }
    }
    renderSubagents();
  }

  function renderWorkflowStages() {
    if (!workflowStagesEl) return;
    workflowStagesEl.innerHTML = "";
    for (const st of workflowStages.values()) {
      const pill = document.createElement("span");
      pill.className = "workflow-pill state-" + st.state;
      const glyph = st.state === "done" ? "✓" : st.state === "running" ? "⋯" : "○";
      pill.textContent = `${glyph} ${st.name || st.id}`;
      pill.title = st.id;
      workflowStagesEl.appendChild(pill);
    }
  }

  function setWorkflow(label, active) {
    if (!workflowBar || !workflowLabel) return;
    if (!active) {
      workflowBar.classList.add("hidden");
      workflowLabel.textContent = "";
      workflowActiveName = "";
      workflowStages.clear();
      renderWorkflowStages();
      return;
    }
    workflowBar.classList.remove("hidden");
    workflowLabel.textContent = label;
  }

  function formatTok(n) {
    const v = Math.max(0, Math.round(n || 0));
    if (v >= 1_000_000) return (v / 1_000_000).toFixed(1).replace(/\.0$/, "") + "M";
    if (v >= 1000) return (v / 1000).toFixed(1).replace(/\.0$/, "") + "K";
    return String(v);
  }

  function resetContextUsage() {
    ctxState.prompt = 0;
    ctxState.completion = 0;
    ctxState.estimated = false;
    ctxState.breakdown = [];
    renderContextUi();
  }

  /** Category colors for the context breakdown (Cursor-like palette). */
  const CTX_COLORS = {
    system: "#8b8b8b", // grey
    tools: "#a78bfa", // purple
    project_doc: "#34d399", // green
    rules: "#34d399", // an older core's project_doc and memory
    skills: "#fbbf24", // orange
    messages: "#f472b6", // pink
    conversation: "#f472b6", // an older core's whole history
    completion: "#60a5fa", // blue
    reserved: "#4a4a4a", // dark grey
  };

  /**
   * Rows for the context popover. Uses the agent's per-category breakdown when
   * available; the messages row (an older core's conversation) absorbs the
   * difference between the real prompt total and the other categories so the
   * numbers always add up.
   */
  function contextRowsData() {
    const used = ctxState.prompt;
    const bd = Array.isArray(ctxState.breakdown) ? ctxState.breakdown : [];
    const rows = [];
    if (bd.length > 0) {
      let fixedSum = 0;
      let talk = null;
      bd.forEach((c) => {
        if (c.key === "messages" || c.key === "conversation") {
          talk = c;
        } else {
          fixedSum += c.tokens;
          rows.push({ key: c.key, label: c.label || c.key, tokens: c.tokens });
        }
      });
      let tokens = talk ? talk.tokens : 0;
      if (used > 0) {
        tokens = Math.max(tokens, used - fixedSum);
      }
      rows.push({ key: "messages", label: i18n("ctx.row.conversation"), tokens: Math.max(0, tokens) });
    } else if (used > 0) {
      rows.push({ key: "conversation", label: i18n("ctx.row.prompt"), tokens: used });
    }
    if (ctxState.completion > 0) {
      rows.push({ key: "completion", label: i18n("ctx.row.completion"), tokens: ctxState.completion });
    }
    return rows;
  }

  function renderContextUi() {
    const used = ctxState.prompt;
    const limit = ctxState.limit || 128000;
    const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0;
    if (contextRingFill) {
      contextRingFill.style.setProperty("--ctx-pct", String(pct));
    }
    if (ctxPct) {
      ctxPct.textContent = used > 0 ? `${pct}% full` : "—";
    }
    if (ctxSummary) {
      const est = ctxState.estimated ? "~" : "";
      ctxSummary.textContent =
        used > 0 ? `${est}${formatTok(used)} / ${formatTok(limit)} tokens` : `Up to ${formatTok(limit)} tokens`;
    }
    const rows = contextRowsData();
    if (ctxBar) {
      // The bar spans the whole context window: colored segments for each
      // category, a dark segment for the reserved reply budget, the rest of
      // the track is free space.
      ctxBar.innerHTML = "";
      const total = Math.max(limit, 1);
      const segs = rows.slice();
      if (ctxState.maxResponse > 0) {
        segs.push({ key: "reserved", label: i18n("ctx.row.reserved"), tokens: ctxState.maxResponse });
      }
      segs.forEach((r) => {
        if (r.tokens <= 0) return;
        const seg = document.createElement("div");
        seg.className = "ctx-bar-seg";
        seg.style.width = `${Math.min(100, Math.max(0.8, (r.tokens / total) * 100))}%`;
        seg.style.background = CTX_COLORS[r.key] || "#888888";
        seg.title = `${r.label}: ${formatTok(r.tokens)}`;
        ctxBar.appendChild(seg);
      });
    }
    if (ctxRows) {
      ctxRows.innerHTML = "";
      const items = rows.slice();
      items.push({ key: "reserved", label: i18n("ctx.row.reserved"), tokens: ctxState.maxResponse });
      items.forEach((item) => {
        if (item.tokens <= 0 && item.key !== "reserved") return;
        const row = document.createElement("div");
        row.className = "ctx-row";
        row.innerHTML = `<span class="ctx-swatch"></span><span class="ctx-row-label">${item.label}</span><span class="ctx-row-val">${formatTok(item.tokens)}</span>`;
        // The colour goes on through the CSSOM, never a style attribute in the
        // markup: both hosts serve this page under a CSP without
        // 'unsafe-inline', which drops one and left every swatch unpainted.
        const swatch = row.querySelector(".ctx-swatch");
        if (swatch) {
          swatch.style.background = CTX_COLORS[item.key] || "#888888";
        }
        ctxRows.appendChild(row);
      });
    }
  }

  function showContextPopover(show) {
    ctxPopoverOpen = show;
    contextPopover?.classList.toggle("hidden", !show);
    contextBtn?.classList.toggle("open", show);
  }

  function updateStatusFooter() {
    /* tokens shown in context popover */
  }

  function setLspStatus(st) {
    if (!statusLsp) return;
    const label = (st || "").trim();
    statusLsp.textContent = label ? `LSP ${label}` : "";
    statusLsp.classList.toggle("active", label === "active");
  }

  function imageGalleryFromList(fileList, activePath) {
    if (!Array.isArray(fileList)) return [];
    return fileList
      .filter((f) => f && f.kind === "image")
      .map((f) => ({
        name: f.name || "Image",
        path: f.path,
        previewUri: f.previewUri,
      }));
  }

  function renderImagePreviewAt(index) {
    if (!imagePreview || !imagePreviewImg || !imagePreviewState.items.length) return;
    const total = imagePreviewState.items.length;
    const idx = ((index % total) + total) % total;
    imagePreviewState.index = idx;
    const item = imagePreviewState.items[idx];
    if (imagePreviewTitle) {
      imagePreviewTitle.textContent = item.name || "Image";
    }
    if (imagePreviewCounter) {
      imagePreviewCounter.textContent = total > 1 ? `${idx + 1} / ${total}` : "";
    }
    if (imagePreviewPrevBtn) {
      imagePreviewPrevBtn.classList.toggle("hidden", total <= 1);
    }
    if (imagePreviewNextBtn) {
      imagePreviewNextBtn.classList.toggle("hidden", total <= 1);
    }
    imagePreviewImg.src = item.previewUri || "";
    imagePreviewImg.alt = item.name || "Preview";
    imagePreview.classList.remove("hidden");
  }

  function showImagePreview(name, previewUri, filePath, galleryItems) {
    if (!imagePreview || !imagePreviewImg) return;
    const items = Array.isArray(galleryItems) && galleryItems.length
      ? galleryItems.filter((g) => g && g.previewUri)
      : [{ name: name || "Image", path: filePath || "", previewUri: previewUri || "" }];
    imagePreviewState.items = items;
    const startIdx = Math.max(
      0,
      items.findIndex((g) => g.path && filePath && g.path === filePath)
    );
    renderImagePreviewAt(startIdx >= 0 ? startIdx : 0);
  }

  function hideImagePreview() {
    imagePreview?.classList.add("hidden");
    if (imagePreviewImg) {
      imagePreviewImg.src = "";
    }
    imagePreviewState = { items: [], index: 0 };
  }

  function shiftImagePreview(delta) {
    if (!imagePreviewState.items.length) return;
    renderImagePreviewAt(imagePreviewState.index + delta);
  }

  async function readFileAsBase64(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const result = typeof reader.result === "string" ? reader.result : "";
        const comma = result.indexOf(",");
        resolve(comma >= 0 ? result.slice(comma + 1) : result);
      };
      reader.onerror = () => reject(reader.error || new Error("read failed"));
      reader.readAsDataURL(file);
    });
  }

  async function attachFilesFromDataTransfer(dt) {
    if (!dt) return;
    const fileItems = [];
    if (dt.files && dt.files.length) {
      for (let i = 0; i < dt.files.length; i++) {
        fileItems.push(dt.files[i]);
      }
    }
    for (const file of fileItems) {
      if (!file) continue;
      if (file.size > MAX_ATTACH_BYTES) {
        appendMsg("system", `Skipped ${file.name || "file"}: exceeds 20 MB limit`);
        continue;
      }
      try {
        const dataBase64 = await readFileAsBase64(file);
        host.postMessage({
          type: "attachBytes",
          name: file.name || "attachment",
          mime: file.type || undefined,
          dataBase64,
        });
      } catch {
        /* ignore single file failure */
      }
    }
  }

  function onAttachmentClick(f, _isImage, e) {
    if (!f?.path) return;
    openExternalFile(f.path, Boolean(e?.shiftKey));
  }

  function renderMsgAttachments(parent, fileList) {
    if (!parent || !fileList || !fileList.length) return;
    const wrap = document.createElement("div");
    wrap.className = "msg-attachments";
    fileList.forEach((f) => {
      if (!f || typeof f.name !== "string") return;
      const card = document.createElement("div");
      const isImage = f.kind === "image";
      card.className = "msg-attach" + (isImage ? " msg-attach-image" : "");
      card.title = (f.path || f.name) + " · click: open in editor · Shift+click: focus";

      if (isImage && f.previewUri) {
        const img = document.createElement("img");
        img.className = "msg-attach-thumb";
        img.src = f.previewUri || "";
        img.alt = f.name;
        img.loading = "lazy";
        card.appendChild(img);
      } else if (isImage) {
        const icon = document.createElement("div");
        icon.className = "msg-attach-icon kind-image";
        icon.textContent = "IMG";
        card.appendChild(icon);
      } else {
        const icon = document.createElement("div");
        icon.className = "msg-attach-icon kind-" + (f.kind || "binary");
        icon.textContent = fileExtLabel(f.ext || f.name);
        card.appendChild(icon);
      }

      const meta = document.createElement("div");
      meta.className = "msg-attach-meta";
      const name = document.createElement("span");
      name.className = "msg-attach-name";
      name.textContent = f.name;
      meta.appendChild(name);
      card.appendChild(meta);

      card.style.cursor = "pointer";
      card.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        onAttachmentClick(f, isImage, e);
      });
      wrap.appendChild(card);
    });
    parent.appendChild(wrap);
  }

  /** @param {string} text @param {{ reasoning?: string; toolBlocks?: any[] }} opts */
  /** One saved call, drawn by the messages that drew it live. @param {any} tb */
  function drawSavedCall(tb) {
    const id = tb.id || `${tb.name}-${toolBlocks.size}`;
    const head = { toolCallId: id, toolName: tb.name || "tool", restored: true };
    handleToolBlock({ ...head, phase: "start" });
    if (tb.argsRaw) {
      handleToolBlock({ ...head, phase: "update", argsDelta: tb.argsRaw });
    }
    const block = toolBlocks.get(id);
    if (tb.status === "running") {
      if (tb.result) showCommandOutput(block, tb.result);
      return;
    }
    handleToolBlock({
      ...head,
      phase: "complete",
      content: tb.result || "",
      diagnostics: tb.diagnostics,
      durationMs: tb.durationMs,
    });
  }

  /**
   * The parts of a saved answer in the order it was made. One saved before the
   * order was kept has its thoughts, its calls and its words, and no more.
   * @param {any} m a "history" row
   */
  function savedParts(m) {
    if (Array.isArray(m.segments) && m.segments.length) {
      return m.segments;
    }
    const parts = [];
    if (m.reasoning) parts.push({ kind: "reasoning", text: m.reasoning });
    if (Array.isArray(m.toolBlocks) && m.toolBlocks.length) parts.push({ kind: "tools", tools: m.toolBlocks });
    if (m.text) parts.push({ kind: "text", text: m.text });
    return parts;
  }

  /**
   * A saved answer, drawn as it was drawn live: the same parts in the same
   * order through the same functions, so a reopened chat looks the way it did.
   * @param {any} m a "history" row
   */
  function drawSavedAnswer(m) {
    resetTurnState();
    for (const part of savedParts(m)) {
      switch (part.kind) {
        case "reasoning":
          appendReasoning(part.text || "");
          finalizeReasoningSummary();
          break;
        case "text":
          if (ensureAssistant()) {
            streamRawText = part.text || "";
            commitPreToolText();
          }
          break;
        case "tools":
          (part.tools || []).forEach(drawSavedCall);
          break;
        case "notice":
          drawNotice(part.noticeKind || "retry", part.text || "");
          break;
        default:
          break;
      }
    }
    closeAnswer();
    void syncToolDiffPreviews();
    followLog();
  }

  /** The words of a user message and its buttons, side by side. @param {HTMLElement} el */
  function userWrapOf(el) {
    let wrap = userWraps.get(el);
    if (!wrap) {
      wrap = document.createElement("div");
      wrap.className = "user-wrap";
      userWraps.set(el, wrap);
      el.appendChild(wrap);
    }
    return wrap;
  }

  /** @param {string} text */
  function userTextNode(text) {
    const body = document.createElement("div");
    body.className = "user-text";
    body.textContent = text;
    return body;
  }

  /**
   * Rewind and Branch on a user message. They aim at its index in the core's
   * list, so a message gets them once that is known: with the history, or
   * after its turn for one just sent.
   * @param {HTMLElement} el @param {number} uiIndex
   */
  function addCheckpointButtons(el, uiIndex) {
    if (el.dataset.uiIndex !== undefined) {
      return;
    }
    el.dataset.uiIndex = String(uiIndex);
    const wrap = userWrapOf(el);
    const button = (cls, title, label, message) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = cls;
      btn.title = title;
      btn.textContent = label;
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        btn.disabled = true;
        host.postMessage({ type: message, uiIndex });
      });
      wrap.appendChild(btn);
    };
    button("rewind-btn", i18n("msg.rewind_title"), i18n("msg.rewind"), "rewindToMessage");
    // Rewind truncates this chat; branching keeps it and continues the
    // conversation in a copy, which is what you want when the question is
    // "what if I had asked differently" rather than "undo that".
    //
    // Not on the first message: the branch is everything BEFORE the point
    // (sessionfile.ForkSnapshot), so branching there would produce an
    // empty chat — the core rejects it, and a button that can only fail is
    // worse than no button. Starting over from nothing is /clear.
    if (uiIndex > 0) {
      button("fork-btn", i18n("msg.branch_title"), i18n("msg.branch"), "forkFromMessage");
    }
  }

  /** @param {string} role @param {string} text @param {{ uiIndex?: number; files?: any[] }} [opts] */
  function appendMsg(role, text, opts) {
    if (!messagesEl) {
      return null;
    }
    const el = document.createElement("div");
    el.className = `msg ${role}`;
    if (role === "user") {
      if (opts?.files?.length) {
        renderMsgAttachments(el, opts.files);
      }
      if (text) {
        userWrapOf(el).appendChild(userTextNode(text));
      }
      if (typeof opts?.uiIndex === "number") {
        addCheckpointButtons(el, opts.uiIndex);
      }
    } else {
      el.textContent = text;
    }
    messagesEl.appendChild(el);
    if (role === "user") logFollows = true;
    followLog();
    return el;
  }

  /**
   * The row of a call: its head and, when it folds, the body its result goes
   * into. An edit has a card of its own instead of a body.
   */
  function buildToolRow(block, name, folds) {
    const head = document.createElement("button");
    head.type = "button";
    head.className = "tool-head";
    head.innerHTML =
      `<span class="tool-icon" data-icon-for="${escapeAttr(name || "")}">${toolIconMarkup(name)}</span>` +
      `<span class="tool-label">${escapeAttr(toolDisplayName(name))}</span>` +
      `<span class="tool-sub"></span>` +
      `<span class="tool-dur"></span>` +
      `<span class="tool-stats"></span>` +
      `<span class="tool-spinner"></span>` +
      (!folds ? "" : `<span class="tool-chev">${orchIconMarkup("chevron-down", { size: "sm" })}</span>`);
    let body = null;
    if (folds) {
      // A wrapper, not the <pre> itself: the result needs a strip of its
      // own (how much there is, how to read it, how to copy it) and a
      // footer that unfolds the rest. The <pre> is one child of it.
      body = document.createElement("div");
      body.className = "tool-body hidden";
      body.innerHTML =
        `<div class="tool-body-bar">` +
        `<span class="tool-body-meta"></span>` +
        `<span class="tool-body-acts">` +
        `<button type="button" class="tool-body-btn" data-body-action="format" hidden></button>` +
        `<button type="button" class="tool-body-btn" data-body-action="copy" data-i18n="tool.body.copy">${escapeAttr(i18n("tool.body.copy"))}</button>` +
        `</span></div>` +
        `<pre class="tool-body-pre"></pre>` +
        `<button type="button" class="tool-body-more" data-body-action="expand" hidden></button>`;
      head.addEventListener("click", (e) => {
        const stats = e.target.closest?.(".tool-stats");
        const fp = block.dataset.filePath || "";
        if (stats && fp && stats.textContent.trim()) {
          e.preventDefault();
          e.stopPropagation();
          const d = blockDiff(block);
          openDiffMessage(fp, d?.before || "", d?.after || "", e.shiftKey);
          return;
        }
        body.classList.toggle("hidden");
        head.classList.toggle("open");
      });
      // The body's own controls. Delegated from the wrapper so the three
      // buttons need no separate bookkeeping, and stopped here so a click
      // inside the result never reaches the head and folds it shut.
      body.addEventListener("click", (e) => {
        const btn = e.target.closest?.("[data-body-action]");
        if (!btn) return;
        e.preventDefault();
        e.stopPropagation();
        const action = btn.dataset.bodyAction;
        if (action === "format") {
          block.dataset.bodyFormat = block.dataset.bodyFormat === "raw" ? "pretty" : "raw";
        } else if (action === "expand") {
          block.dataset.bodyExpanded = block.dataset.bodyExpanded === "1" ? "0" : "1";
        } else if (action === "copy") {
          copyToolBody(block, btn);
          return;
        }
        renderToolBody(block);
      });
    } else {
      bindWriteToolHead(block, head);
    }
    block.appendChild(head);
    if (body) block.appendChild(body);
  }

  /**
   * An edit that was refused or failed changed no file, so it is told as a
   * step with its reason. Its card was drawn while the arguments came in, and
   * left standing it read as one more change to the file.
   */
  function showRefusedWrite(block, name) {
    block.replaceChildren();
    block.classList.remove("write-card-only", "kind-write");
    delete block.dataset.diffBefore;
    delete block.dataset.diffAfter;
    buildToolRow(block, name, true);
  }

  /** @param {{ phase: string; toolCallId?: string; toolName: string; content?: string; argsDelta?: string; step?: number; diagnostics?: any[]; restored?: boolean; durationMs?: number }} msg */
  function handleToolBlock(msg) {
    if (!messagesEl) return;
    const id = toolBlockKey(msg);
    const kind = toolKind(msg.toolName);
    if (msg.phase === "start") {
      if (msg.scope !== "child") {
        commitPreToolText();
        // The next thought after this call is a row of its own, below it.
        finalizeReasoningSummary();
        // A diff lives outside the fold. Finish the preceding group so a
        // later test run cannot appear above the edit it was testing.
        if (kind === "write") {
          settleToolTrace();
          toolTraceEl = toolTraceSummary = null;
          turnToolCount = { read: 0, search: 0, write: 0, other: 0 };
        }
      }
      const host = messagesHostFor(msg);
      if (msg.scope !== "child" && kind !== "write") bumpToolTraceCount(msg.toolName);
      toolArgs.set(id, "");
      const block = document.createElement("div");
      block.className = `tool-block running kind-${kind}` + (msg.scope === "child" ? " child-tool" : "");
      block.dataset.toolId = id;
      // Restored history replays start/complete back to back, so timing it
      // would measure the replay. Only live tools carry a start stamp.
      if (!msg.restored) {
        block.dataset.startedAt = String(Date.now());
        noteTurnToolStart();
      }
      if (msg.taskId) block.dataset.taskId = msg.taskId;
      if (typeof msg.step === "number") {
        block.dataset.step = String(msg.step);
        if (msg.scope !== "child") {
          execSteps.set(msg.step, block);
        }
      }
      if (kind === "write" && msg.scope !== "child") {
        block.classList.add("write-card-only");
        (host || messagesEl).appendChild(block);
        toolBlocks.set(id, block);
        if (msg.scope === "child" && msg.taskId) {
          const node = subagentByTask.get(msg.taskId);
          if (node) {
            node.toolCount = (node.toolCount || 0) + 1;
            renderSubagents();
          }
        } else {
          trackSubagent(msg, "start", "");
          noteLeadActivity(msg.toolName || "", "", "start");
        }
        // A restored turn is a replay, not work in progress: narrating it
        // leaves "Ls…" in the chrome strip of a session that is sitting idle.
        if (!msg.restored) {
          setChromeHint(toolDisplayName(msg.toolName) + "…", false);
        }
        if (host && host !== messagesEl) host.scrollTop = host.scrollHeight;
        followLog();
        return;
      }
      buildToolRow(block, msg.toolName, kind !== "write");
      (host || messagesEl).appendChild(block);
      toolBlocks.set(id, block);
      if (msg.scope === "child" && msg.taskId) {
        const node = subagentByTask.get(msg.taskId);
        if (node) {
          node.toolCount = (node.toolCount || 0) + 1;
          renderSubagents();
        }
      } else {
        trackSubagent(msg, "start", "");
        noteLeadActivity(msg.toolName || "", "", "start");
      }
      // A restored turn is a replay, not work in progress: narrating it
        // leaves "Ls…" in the chrome strip of a session that is sitting idle.
        if (!msg.restored) {
          setChromeHint(toolDisplayName(msg.toolName) + "…", false);
        }
      if (host && host !== messagesEl) host.scrollTop = host.scrollHeight;
      followLog();
      return;
    }

    const block = toolBlocks.get(id);
    if (!block) return;

    if (msg.phase === "update" && msg.argsDelta) {
      const prev = toolArgs.get(id) || "";
      const next = prev + msg.argsDelta;
      toolArgs.set(id, next);
      updateToolHead(block, msg.toolName, next, "", true);
      if (toolKind(msg.toolName) === "write") {
        tryShowWriteDiff(block, msg.toolName, next, "", false);
      }
      if (msg.scope !== "child") {
        trackSubagent(msg, "update", next);
      }
      syncToolDiffStats();
      return;
    }

    const argsRaw = toolArgs.get(id) || "";

    if (msg.phase === "complete") {
      const refused = kind === "write" && toolCallOutcome(msg.content) !== "ok";
      const folds = kind !== "write" || refused;
      block.classList.remove("running");
      block.classList.add("done", `kind-${kind}`);
      if (refused) showRefusedWrite(block, msg.toolName);
      const body = block.querySelector(".tool-body");
      const head = block.querySelector(".tool-head");
      const spinner = block.querySelector(".tool-spinner");
      if (spinner) spinner.remove();
      if (block.dataset.startedAt) {
        block.dataset.durationMs = String(Date.now() - Number(block.dataset.startedAt));
        noteTurnToolEnd();
      } else if (typeof msg.durationMs === "number" && msg.durationMs > 0) {
        // Restored from the session snapshot: the tool was timed when it ran,
        // by whichever surface ran it (sessionfile.UIToolBlock.duration_ms).
        block.dataset.durationMs = String(msg.durationMs);
      }
      updateToolHead(block, msg.toolName, argsRaw, msg.content || "", false);
      if (head && folds) head.classList.remove("open");

      if (body && msg.content && folds) {
        // The whole result, not a slice of it. It used to be cut at 8000
        // characters with an ellipsis and no way back to the rest; the
        // body now folds instead, and unfolds on request. What the command
        // printed was whole while it ran; from here it is one more result.
        delete block.dataset.bodyExpanded;
        setToolBodyContent(block, msg.content);
        body.classList.add("hidden");
      }

      if (msg.diagnostics && msg.diagnostics.length) {
        const diag = document.createElement("div");
        diag.className = "tool-diags";
        msg.diagnostics.slice(0, 6).forEach((d) => {
          const line = document.createElement("div");
          line.className = "tool-diag " + (d.severity || "");
          line.textContent = `L${d.start_line}: ${d.message}`;
          diag.appendChild(line);
        });
        block.appendChild(diag);
      }

      if (!folds) {
        tryShowWriteDiff(block, msg.toolName, argsRaw, msg.content || "", true);
      }

      if (msg.scope !== "child") {
        trackSubagent(msg, "complete", argsRaw);
        noteLeadActivity(msg.toolName || "", argsRaw, "complete");
        if (msg.toolName === "update_working_state") noteOrchestraPhase(argsRaw);
      } else if (msg.taskId) {
        noteChildActivity(msg.taskId, msg.toolName, argsRaw, "complete", false);
      }
      syncToolDiffStats();
      toolArgs.delete(id);
      if (msg.scope !== "child") commitPreToolText();
      if (busy) {
        setChromeHint("", false);
      }
    }
    const parent = block.parentElement;
    if (parent && parent !== messagesEl) parent.scrollTop = parent.scrollHeight;
    followLog();
  }

  /** @param {number} step @param {string} chunk @param {string} id the call's, when the host knows it */
  function appendExecChunk(step, chunk, id) {
    showCommandOutput((id && toolBlocks.get(id)) || execSteps.get(step), chunk);
  }

  /** What a running command prints, under its open head. @param {any} block @param {string} chunk */
  function showCommandOutput(block, chunk) {
    if (!block) return;
    const body = block.querySelector(".tool-body");
    const head = block.querySelector(".tool-head");
    if (!body) return;
    body.classList.remove("hidden");
    if (head) head.classList.add("open");
    appendToolBodyContent(block, chunk);
    followLog();
  }
  // ---- Trajectory view ------------------------------------------------------
  //
  // The tab is a pure function from a session's event log to a tree of rows,
  // drawn by a thin renderer below. The log is what session.trajectory returns
  // and what the core's tee records: `{ seq, time_ms, type, data }` where
  // `type` is the notification method and `data` its params. A live event
  // forwarded mid-turn has the same shape minus seq and time_ms.

  /**
   * @typedef {{
   *   kind: "turn"|"step"|"tool"|"text"|"reasoning"|"error"|"stage"|"pending"|"route"|"other",
   *   depth: number,
   *   key: string,
   *   label: string,
   *   turnId: string,
   *   step?: number,
   *   startMs?: number,
   *   offsetMs?: number,
   *   durationMs?: number,
   *   tokensIn?: number,
   *   tokensOut?: number,
   *   outcome?: string,
   *   input?: string,
   *   output?: string,
   *   live: boolean,
   *   seq?: number
   * }} TrajRow
   */

  /**
   * buildTrajectoryTree turns recorded (or live) events into flat rows with a
   * depth. Pure: no DOM, no fragment state, no clock. Everything it knows
   * about time comes from the events' own core-stamped `time_ms`; a live
   * event has none, and its row says so rather than borrowing the client's.
   *
   * Grouping: turn (by data.turn_id, in order of first appearance) > step (by
   * data.step) > items. Tool calls are keyed by tool_call_id; a child-scoped
   * tool call nests under its parent_tool_call_id. Consecutive text deltas of
   * one kind coalesce into one row. Workflow stages, mode routes and steps sit
   * directly under the turn, in the order they first appeared — which for a recorded log is time order, and needs no timestamp so it holds for live rows too. Token columns come from step_usage only.
   *
   * Self-contained on purpose: trajectory-test.mjs evaluates it standalone.
   *
   * @param {Array<{seq?: number, time_ms?: number, type: string, data?: any}>|null|undefined} events
   * @returns {TrajRow[]}
   */
  function buildTrajectoryTree(events) {
    /** @type {TrajRow[]} */
    const rows = [];
    if (!Array.isArray(events)) return rows;

    const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : undefined);
    const str = (v) => (typeof v === "string" ? v : "");
    const obj = (v) => (v && typeof v === "object" ? v : {});

    // Turns in order of first appearance. Events without a turn_id (older
    // cores, one-shot agent.run) share one unnamed turn so nothing is dropped.
    const turns = new Map();
    let turnOrdinal = 0;
    const turnFor = (id) => {
      let t = turns.get(id);
      if (!t) {
        turnOrdinal++;
        t = {
          key: "turn:" + id,
          id,
          ordinal: turnOrdinal,
          startMs: undefined,
          endMs: undefined,
          live: false,
          outcome: "open",
          steps: new Map(), // step number -> step node, for lookup
          depth1: [], // steps, stages and routes in the order they first appeared — which is time order
        };
        turns.set(id, t);
      }
      return t;
    };
    const stepFor = (t, n) => {
      const key = String(n);
      let s = t.steps.get(key);
      if (!s) {
        s = {
          kind: "step",
          key: t.key + "/step:" + key,
          n,
          startMs: undefined,
          endMs: undefined,
          live: false,
          outcome: undefined,
          tokensIn: undefined,
          tokensOut: undefined,
          items: [], // rows under the step, in order
          tools: new Map(), // tool_call_id -> tool node (parent and child scope alike)
          openTool: null, // last parent-scope tool started and not yet completed
          lastText: null, // for coalescing message_delta / reasoning_delta
        };
        t.steps.set(key, s);
        t.depth1.push(s);
      }
      return s;
    };
    // Widen a node's [startMs, endMs] to include ms, and mark it live if ms is unknown.
    const touch = (node, ms, live) => {
      if (live) node.live = true;
      if (ms === undefined) return;
      if (node.startMs === undefined || ms < node.startMs) node.startMs = ms;
      if (node.endMs === undefined || ms > node.endMs) node.endMs = ms;
    };

    for (const e of events) {
      if (!e || typeof e !== "object") continue;
      const method = str(e.type);
      const d = obj(e.data);
      const ms = num(e.time_ms);
      const live = ms === undefined;
      const seq = num(e.seq);
      const t = turnFor(str(d.turn_id));
      touch(t, ms, live);

      // The turn's own boundary. It exists so a turn that emitted nothing at
      // all is still a turn, and so the turn's duration is the core's
      // measurement rather than the span of whatever events bracketed it. It
      // sets the turn's edges and adds no row of its own — turnFor/touch above
      // have already taken the timestamp.
      if (method === "turn/start" || method === "turn/end") {
        if (method === "turn/end") {
          const d2 = num(d.duration_ms);
          if (d2 !== undefined) t.durationMs = d2;
          if (t.outcome === "open") t.outcome = "done";
        }
        continue;
      }

      if (method === "workflow/stage_start" || method === "workflow/stage_done") {
        const stageKey = t.key + "/stage:" + str(d.stage_id) + "#" + (num(d.attempt) ?? 0);
        let st = t.depth1.find((c) => c.kind === "stage" && c.key === stageKey);
        if (!st) {
          st = {
            kind: "stage",
            key: stageKey,
            label: str(d.stage_id) || str(d.name) || "stage",
            startMs: undefined,
            endMs: undefined,
            live: false,
            outcome: undefined,
            seq,
          };
          t.depth1.push(st);
        }
        touch(st, ms, live);
        if (method === "workflow/stage_done") st.outcome = str(d.marker) || str(d.action) || "done";
        continue;
      }

      const s = stepFor(t, num(d.step) ?? 0);
      touch(s, ms, live);

      if (method === "exec/output_chunk") {
        const target = s.openTool;
        if (target) {
          target.output += str(d.chunk);
          touch(target, ms, live);
        } else {
          s.items.push({ kind: "other", key: s.key + "/exec:" + s.items.length, label: i18n("traj.shell_output"), startMs: ms, endMs: ms, live, output: str(d.chunk), seq });
        }
        s.lastText = null;
        continue;
      }

      if (method !== "agent/event") {
        // A notification this view has never heard of stays visible as a
        // plain row: the log outlives the code that reads it.
        s.items.push({ kind: "other", key: s.key + "/" + method + ":" + s.items.length, label: method || "event", startMs: ms, endMs: ms, live, seq });
        s.lastText = null;
        continue;
      }

      const kind = str(d.type);
      const isChild = d.scope === "child";
      const parentToolId = str(d.parent_tool_call_id);

      switch (kind) {
        case "message_delta":
        case "reasoning_delta": {
          if (isChild) break; // a subagent's text belongs to its own trace, not this step's
          const k = kind === "reasoning_delta" ? "reasoning" : "text";
          if (s.lastText && s.lastText.kind === k) {
            s.lastText.output += str(d.content);
            touch(s.lastText, ms, live);
          } else {
            const row = { kind: k, key: s.key + "/" + k + ":" + s.items.length, label: k === "reasoning" ? "reasoning" : "response", startMs: ms, endMs: ms, live, output: str(d.content), seq };
            s.items.push(row);
            s.lastText = row;
          }
          break;
        }
        case "tool_call_start": {
          const id = str(d.tool_call_id) || "idx" + (num(d.tool_call_index) ?? s.items.length);
          const row = { kind: "tool", key: s.key + "/tool:" + id, id, label: str(d.tool_call_name) || "tool", startMs: ms, endMs: undefined, live, input: "", output: "", outcome: undefined, seq, subrows: [] };
          const parent = isChild && parentToolId ? s.tools.get(parentToolId) : null;
          if (parent) parent.subrows.push(row);
          else s.items.push(row);
          s.tools.set(id, row);
          if (!isChild) s.openTool = row;
          s.lastText = null;
          break;
        }
        case "tool_call_delta": {
          const row = s.tools.get(str(d.tool_call_id));
          if (row) {
            row.input += str(d.args_delta);
            touch(row, ms, live);
          }
          break;
        }
        case "tool_call_completed": {
          const id = str(d.tool_call_id);
          let row = s.tools.get(id);
          const wasFound = !!row;
          if (!row) {
            // Completed without a recorded start: still a row, with no
            // duration to claim.
            row = { kind: "tool", key: s.key + "/tool:" + (id || String(s.items.length)), id, label: str(d.tool_call_name) || "tool", startMs: undefined, endMs: undefined, live, input: "", output: "", outcome: undefined, seq, subrows: [] };
            const parent = isChild && parentToolId ? s.tools.get(parentToolId) : null;
            if (parent) parent.subrows.push(row);
            else s.items.push(row);
            if (id) s.tools.set(id, row);
          }
          row.output += str(d.content);
          row.outcome = "done";
          if (wasFound) touch(row, ms, live);
          if (s.openTool === row) s.openTool = null;
          s.lastText = null;
          break;
        }
        case "step_usage": {
          if (isChild) break; // a worker's usage is its own; the step's columns are the main agent's
          const u = obj(d.data);
          if (num(u.prompt_tokens) !== undefined) s.tokensIn = num(u.prompt_tokens);
          if (num(u.completion_tokens) !== undefined) s.tokensOut = num(u.completion_tokens);
          break;
        }
        case "context_estimate":
        case "todos_updated":
        case "child_started":
        case "child_done":
          // Deliberately no row. The estimate is not a measurement and must
          // never reach a token column; todos and child lifecycle are drawn
          // elsewhere in the chat.
          break;
        case "step_done":
          s.outcome = str(d.content) || "done";
          if (s.outcome === "final") t.outcome = "final";
          s.lastText = null;
          break;
        case "done":
          if (t.outcome === "open") t.outcome = "done";
          break;
        case "recoverable_error":
        case "error": {
          s.items.push({ kind: "error", key: s.key + "/err:" + s.items.length, label: kind === "error" ? "error" : "retry", startMs: ms, endMs: ms, live, output: str(d.content), seq });
          if (kind === "error") t.outcome = "error";
          s.lastText = null;
          break;
        }
        case "pending_ops": {
          const p = obj(d.data);
          const n = Array.isArray(p.ops) ? p.ops.length : 0;
          s.items.push({ kind: "pending", key: s.key + "/pending:" + s.items.length, label: n + " pending change" + (n === 1 ? "" : "s") + (p.applied ? " (applied)" : ""), startMs: ms, endMs: ms, live, seq });
          s.lastText = null;
          break;
        }
        case "mode_route": {
          const r = obj(d.data);
          t.depth1.push({ kind: "route", key: t.key + "/route:" + t.depth1.length, label: "mode " + str(r.from) + " → " + str(r.to), startMs: ms, endMs: ms, live, seq, output: str(r.reason) });
          break;
        }
        default:
          s.items.push({ kind: "other", key: s.key + "/" + (kind || "event") + ":" + s.items.length, label: kind || "event", startMs: ms, endMs: ms, live, output: str(d.content), seq });
          s.lastText = null;
      }
    }

    // Flatten to rows. Offsets are relative to the row's own turn.
    const dur = (n) => (n.startMs !== undefined && n.endMs !== undefined ? n.endMs - n.startMs : undefined);
    const off = (t, n) => (t.startMs !== undefined && n.startMs !== undefined ? n.startMs - t.startMs : undefined);
    const push = (t, n, depth, kind, extra) => {
      rows.push(
        Object.assign(
          { kind, depth, key: n.key, label: n.label, turnId: t.id, startMs: n.startMs, offsetMs: off(t, n), durationMs: dur(n), live: Boolean(n.live), seq: n.seq },
          extra || {}
        )
      );
    };
    const pushTool = (t, s, node, depth) => {
      push(t, node, depth, "tool", { step: s.n, input: node.input || undefined, output: node.output || undefined, outcome: node.outcome });
      for (const sub of node.subrows) pushTool(t, s, sub, depth + 1);
    };

    for (const t of turns.values()) {
      push(t, { key: t.key, label: "turn " + t.ordinal, startMs: t.startMs, endMs: t.endMs, live: t.live }, 0, "turn",
        // The core measured this turn where it ran. Prefer that over the span
        // between the first and last event we happened to receive; extra is
        // merged last, so it wins over the derived value.
        t.durationMs === undefined ? { outcome: t.outcome } : { outcome: t.outcome, durationMs: t.durationMs });
      for (const n of t.depth1) {
        if (n.kind !== "step") {
          push(t, n, 1, n.kind, { outcome: n.outcome, output: n.output || undefined });
          continue;
        }
        push(t, { key: n.key, label: "step " + n.n, startMs: n.startMs, endMs: n.endMs, live: n.live }, 1, "step", { step: n.n, tokensIn: n.tokensIn, tokensOut: n.tokensOut, outcome: n.outcome });
        for (const it of n.items) {
          if (it.kind === "tool") pushTool(t, n, it, 2);
          else push(t, it, 2, it.kind, { step: n.n, output: it.output || undefined, outcome: it.outcome });
        }
      }
    }
    return rows;
  }

  // ---- rendering ------------------------------------------------------------

  const trajectorySummary = document.getElementById("trajectory-summary");
  const trajectoryRowsEl = document.getElementById("trajectory-rows");
  const trajTimelineEl = document.getElementById("traj-timeline");
  const trajMetricEl = document.getElementById("traj-metric");
  const trajSearchEl = document.getElementById("traj-search");
  const trajPanelEl = document.getElementById("traj-panel");
  const trajPanelKindEl = document.getElementById("traj-panel-kind");
  const trajPanelLocEl = document.getElementById("traj-panel-loc");
  const trajPanelBodyEl = document.getElementById("traj-panel-body");
  const trajPanelTabsEl = document.getElementById("traj-panel-tabs");
  const trajPanelCloseBtn = document.getElementById("traj-panel-close");
  const viewChatBtn = document.getElementById("view-chat-btn");
  const viewTrajectoryBtn = document.getElementById("view-trajectory-btn");
  const appViewEl = document.getElementById("app");

  /** @type {Array<{seq?: number, time_ms?: number, type: string, data?: any}>} */
  let trajEvents = [];
  /** null until the host has answered once; then the log's own recorded flag. */
  let trajRecorded = null;
  /** Set when the host could not fetch the log; shown instead of a false "not recorded". */
  let trajError = "";
  /** Lines of the log the core could not read: what is shown is not all of it. */
  let trajUnreadable = 0;
  let trajRenderQueued = false;
  /** The row whose details the side panel is showing, by key. */
  let trajSelectedKey = "";
  /** Which of the panel's three tabs is open. */
  let trajTab = "summary";
  /** What the timeline measures: elapsed time, one block per turn, or per call. */
  let trajMetric = "duration";
  /** The row filter typed into the toolbar's search box. */
  let trajQuery = "";
  /** @type {TrajRow[]} The rows of the last render, for the panel to look up. */
  let trajRowsCache = [];

  const TRAJ_BADGE = { turn: "TURN", step: "STEP", tool: "TOOL", text: "TEXT", reasoning: "THINK", error: "ERROR", stage: "STAGE", pending: "DIFF", route: "ROUTE", other: "EVENT" };
  /** Inline diffs run an O(n·m) alignment, so a big file gets its stats and the full viewer instead. */
  const TRAJ_DIFF_LINE_BUDGET = 1200;

  /** The views of the shared switch, in the order of their segments. */
  const BASE_VIEWS = ["chat", "subagents", "trajectory"];

  /** @param {string} v */
  function viewButton(v) {
    return v === "subagents" ? viewSubagentsBtn : v === "trajectory" ? viewTrajectoryBtn : viewChatBtn;
  }

  /** A segment hidden for want of anything to show (Subagents) is skipped. @param {string} v */
  function viewShown(v) {
    const b = viewButton(v);
    return Boolean(b) && !(b.classList && b.classList.contains("hidden"));
  }

  function currentView() {
    const v = appViewEl && appViewEl.dataset.view;
    return BASE_VIEWS.includes(v) ? v : "chat";
  }

  /**
   * A host with a place of its own for the views beside the chat; the web
   * client has one (ui/web/src/46-chat-views.js), the VS Code panel does not.
   * @type {{show: (view: string) => void, shown: (view: string) => boolean, agents: (n: number, running: boolean) => void} | null}
   */
  let viewHost = null;

  /** Whether a view is on screen. @param {string} view */
  function viewUp(view) {
    return viewHost ? viewHost.shown(view) : appViewEl?.dataset?.view === view;
  }

  /** @param {string} view */
  function setView(view) {
    const v = BASE_VIEWS.includes(view) ? view : "chat";
    if (viewHost) return viewHost.show(v);
    if (appViewEl) appViewEl.dataset.view = v;
    for (const name of BASE_VIEWS) {
      const b = viewButton(name);
      if (b) b.setAttribute("aria-selected", name === v ? "true" : "false");
    }
  }

  function bindViewSwitch() {
    for (const name of BASE_VIEWS) {
      const b = viewButton(name);
      if (b) b.addEventListener("click", () => setView(name));
    }
    // Arrow keys move between the segments shown, as a tablist does. The
    // listeners sit on each button rather than on a shared ancestor found via
    // closest(): the test harness's stub closest() returns null, which is what
    // left C1's rail keyboard path with no automated coverage.
    const onKey = (e) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
      e.preventDefault();
      const shown = BASE_VIEWS.filter(viewShown);
      if (!shown.length) return;
      const at = Math.max(0, shown.indexOf(currentView()));
      const next = shown[(at + (e.key === "ArrowRight" ? 1 : shown.length - 1)) % shown.length];
      setView(next);
      const btn = viewButton(next);
      if (btn) btn.focus();
    };
    for (const name of BASE_VIEWS) {
      const b = viewButton(name);
      if (b) b.addEventListener("keydown", onKey);
    }
  }

  function scheduleTrajectoryRender() {
    if (trajRenderQueued) return;
    trajRenderQueued = true;
    requestAnimationFrame(() => {
      trajRenderQueued = false;
      renderTrajectory();
    });
  }

  /** Session switch or clear: forget everything and wait for the host. */
  function resetTrajectory() {
    trajEvents = [];
    trajRecorded = null;
    trajError = "";
    trajUnreadable = 0;
    trajSelectedKey = "";
    trajRowsCache = [];
    scheduleTrajectoryRender();
  }

  /**
   * The host fetched session.trajectory: this is now the whole truth.
   *
   * With one exception, and it is the common case rather than a corner. A
   * failed fetch reaches here as an error carrying no events, and both hosts
   * send it at turn end — exactly when the pane is full of live rows the user
   * has been watching go by. Replacing those with "Trajectory unavailable"
   * would throw a correct view away because one re-read hiccuped, so an empty
   * answer that failed keeps what is on screen and reports the failure beside
   * it. An empty answer that succeeded still replaces: that one is the core
   * saying the session genuinely has no events.
   */
  function replaceTrajectory(recorded, events, error, unreadable) {
    const list = Array.isArray(events) ? events.slice() : [];
    const failed = typeof error === "string" && error !== "";
    trajError = failed ? error : "";
    if (failed && list.length === 0 && trajEvents.length > 0) {
      scheduleTrajectoryRender();
      return;
    }
    trajRecorded = Boolean(recorded);
    trajUnreadable = Number(unreadable) || 0;
    trajEvents = list;
    scheduleTrajectoryRender();
  }

  /** One live notification. A turn is being recorded now even if the session
   * predated the log, so the "not recorded" answer no longer applies. */
  function appendTrajectoryEvent(ev) {
    if (!ev || typeof ev.type !== "string") return;
    trajEvents.push({ type: ev.type, data: ev.data });
    trajRecorded = true;
    scheduleTrajectoryRender();
  }

  /** Empty the timeline and fold the panel away: there is nothing to point at. */
  function clearTrajChrome() {
    if (trajTimelineEl) trajTimelineEl.innerHTML = "";
    if (trajPanelEl) trajPanelEl.hidden = true;
  }

  /** @param {TrajRow} r @param {string} q */
  function trajRowMatches(r, q) {
    if (!q) return true;
    const haystack = r.kind + " " + r.label + " " + (r.outcome || "") + " " + (r.input || "") + " " + (r.output || "");
    return haystack.toLowerCase().indexOf(q) !== -1;
  }

  function renderTrajectory() {
    if (!trajectoryRowsEl || !trajectorySummary) return;
    const rows = buildTrajectoryTree(trajEvents);
    trajRowsCache = rows;
    trajectoryRowsEl.innerHTML = "";
    if (trajError && rows.length === 0) {
      trajectorySummary.textContent = i18n("traj.unavailable", { detail: trajError });
      clearTrajChrome();
      return;
    }
    if (trajRecorded === false && rows.length === 0) {
      trajectorySummary.textContent = i18n("traj.not_recorded");
      clearTrajChrome();
      return;
    }
    if (rows.length === 0) {
      trajectorySummary.textContent = trajUnreadable
        ? i18n("traj.unreadable", { n: trajUnreadable })
        : i18n(trajRecorded === null ? "traj.loading" : "traj.empty");
      clearTrajChrome();
      return;
    }
    let turns = 0;
    let liveCount = 0;
    for (const r of rows) {
      if (r.kind === "turn") turns++;
      if (r.live) liveCount++;
    }
    const q = trajQuery.trim().toLowerCase();
    const shown = q ? rows.filter((r) => trajRowMatches(r, q)) : rows;
    const summaryBits = [
      i18n(turns === 1 ? "traj.turns_one" : "traj.turns_n", { n: turns }),
      i18n("traj.rows_n", { n: rows.length }),
    ];
    if (liveCount) summaryBits.push(i18n("traj.live_n", { n: liveCount }));
    if (q) summaryBits.push(i18n("traj.matching_n", { n: shown.length }));
    // These rows survived a failed re-read (see replaceTrajectory). Say so:
    // they are what the pane saw live, not what the core has on disk.
    if (trajError) summaryBits.push(i18n("traj.refresh_failed", { detail: trajError }));
    if (trajUnreadable) summaryBits.push(i18n("traj.unreadable", { n: trajUnreadable }));
    trajectorySummary.textContent = summaryBits.join(" · ");
    renderTrajTimeline(rows);
    const frag = document.createDocumentFragment();
    for (const r of shown) frag.appendChild(renderTrajRow(r));
    trajectoryRowsEl.appendChild(frag);
    renderTrajPanel();
  }

  /**
   * The timeline. "duration" lays turns, steps and tool calls on three tracks
   * against one elapsed-time scale, which is the only view where a gap means
   * idle time; "turns" and "calls" give every turn (or every call) the same
   * width, for reading a long session by structure rather than by clock.
   * @param {TrajRow[]} rows
   */
  function renderTrajTimeline(rows) {
    if (!trajTimelineEl) return;
    trajTimelineEl.innerHTML = "";
    const track = (label, items, span) => {
      const line = document.createElement("div");
      line.className = "traj-tl-track";
      const name = document.createElement("span");
      name.className = "traj-tl-name";
      name.textContent = label;
      const bar = document.createElement("div");
      bar.className = "traj-tl-bar";
      items.forEach((r, i) => {
        const block = document.createElement("button");
        block.type = "button";
        block.className = "traj-tl-block";
        block.dataset.kind = r.kind;
        block.dataset.key = r.key;
        if (r.key === trajSelectedKey) block.dataset.selected = "true";
        block.title = r.label + (r.durationMs === undefined ? "" : " · " + formatToolDuration(r.durationMs));
        block.setAttribute("aria-label", r.kind + " " + r.label);
        const box = span(r, i);
        block.style.setProperty("left", box.left + "%");
        block.style.setProperty("width", box.width + "%");
        bar.appendChild(block);
      });
      line.append(name, bar);
      trajTimelineEl.appendChild(line);
    };

    if (trajMetric === "turns" || trajMetric === "calls") {
      const wanted = trajMetric === "turns" ? "turn" : "tool";
      const items = rows.filter((r) => r.kind === wanted);
      const each = items.length ? 100 / items.length : 100;
      track(trajMetric === "turns" ? "Turns" : "Calls", items, (_r, i) => ({
        left: +(i * each).toFixed(3),
        width: +Math.max(each - 0.4, 0.6).toFixed(3),
      }));
      return;
    }

    // Elapsed time: offsets are relative to the row's own turn, so shift each
    // turn by where it starts to put every track on one session-wide scale.
    const turnStart = new Map();
    let base = Infinity;
    for (const r of rows) {
      if (r.startMs === undefined) continue;
      if (r.kind === "turn") turnStart.set(r.turnId, r.startMs);
      if (r.startMs < base) base = r.startMs;
    }
    if (!isFinite(base)) base = 0;
    const at = (r) => {
      if (r.startMs !== undefined) return r.startMs - base;
      const s = turnStart.get(r.turnId);
      return s === undefined ? 0 : s - base + (r.offsetMs || 0);
    };
    let total = 0;
    for (const r of rows) {
      const end = at(r) + (r.durationMs || 0);
      if (end > total) total = end;
    }
    if (total <= 0) total = 1;
    const span = (r) => {
      const left = Math.max(0, Math.min(100, (at(r) / total) * 100));
      const raw = ((r.durationMs || 0) / total) * 100;
      return { left: +left.toFixed(3), width: +Math.max(Math.min(raw, 100 - left), 0.6).toFixed(3) };
    };
    track("Turns", rows.filter((r) => r.kind === "turn"), span);
    track("Steps", rows.filter((r) => r.kind === "step"), span);
    track("Tools", rows.filter((r) => r.kind === "tool"), span);
  }

  /** @param {string} key */
  function selectTrajRow(key) {
    trajSelectedKey = trajSelectedKey === key ? "" : key;
    scheduleTrajectoryRender();
  }

  /** The recorded event a row was built from, when it has one. @param {TrajRow} r */
  function trajSourceEvent(r) {
    if (!r || r.seq === undefined) return null;
    for (const e of trajEvents) {
      if (e && e.seq === r.seq) return e;
    }
    return null;
  }

  function renderTrajPanel() {
    if (!trajPanelEl || !trajPanelBodyEl) return;
    const row = trajRowsCache.find((r) => r.key === trajSelectedKey);
    if (!row) {
      trajPanelEl.hidden = true;
      return;
    }
    trajPanelEl.hidden = false;
    if (trajPanelKindEl) {
      trajPanelKindEl.textContent = TRAJ_BADGE[row.kind] || TRAJ_BADGE.other;
      trajPanelKindEl.dataset.kind = row.kind;
    }
    if (trajPanelLocEl) {
      const bits = [];
      if (row.turnId) bits.push("turn " + row.turnId);
      if (row.step !== undefined) bits.push("step " + row.step);
      trajPanelLocEl.textContent = bits.join(" · ") || row.label;
    }
    if (trajPanelTabsEl && trajPanelTabsEl.querySelectorAll) {
      trajPanelTabsEl.querySelectorAll(".traj-panel-tab").forEach((el) => {
        el.setAttribute("aria-selected", el.getAttribute("data-tab") === trajTab ? "true" : "false");
      });
    }
    trajPanelBodyEl.innerHTML = "";
    const ev = trajSourceEvent(row);
    if (trajTab === "raw") {
      renderTrajRaw(row, ev);
    } else if (trajTab === "preview") {
      renderTrajPreview(row, ev);
    } else {
      renderTrajSummaryTab(row, ev);
    }
  }

  /** @param {string} head @param {string} text */
  function trajPanelPre(head, text) {
    const h = document.createElement("div");
    h.className = "traj-panel-section";
    h.textContent = head;
    const pre = document.createElement("pre");
    pre.className = "traj-pre";
    pre.textContent = text;
    trajPanelBodyEl.append(h, pre);
  }

  /** @param {TrajRow} row @param {any} ev */
  function renderTrajSummaryTab(row, ev) {
    const dl = document.createElement("div");
    dl.className = "traj-facts";
    const fact = (k, v) => {
      if (v === "" || v === undefined || v === null) return;
      const key = document.createElement("span");
      key.className = "traj-fact-key";
      key.textContent = k;
      const val = document.createElement("span");
      val.className = "traj-fact-val";
      val.textContent = String(v);
      dl.append(key, val);
    };
    fact(i18n("traj.fact.kind"), row.kind);
    fact(i18n("traj.fact.label"), row.label);
    fact(i18n("traj.fact.outcome"), row.outcome);
    fact(i18n("traj.fact.offset"), row.offsetMs === undefined ? "" : "+" + formatToolDuration(row.offsetMs));
    fact(i18n("traj.fact.duration"), row.durationMs === undefined ? "" : formatToolDuration(row.durationMs));
    fact(i18n("traj.fact.tokens_in"), row.tokensIn);
    fact(i18n("traj.fact.tokens_out"), row.tokensOut);
    fact(i18n("traj.fact.live"), row.live ? i18n("traj.fact.yes") : "");
    fact(i18n("traj.fact.event"), ev && ev.type ? ev.type + (ev.data && ev.data.type ? " · " + ev.data.type : "") : "");
    fact(i18n("traj.fact.seq"), row.seq);
    trajPanelBodyEl.appendChild(dl);
    const hasDiff = ev && ev.data && ev.data.data && Array.isArray(ev.data.data.diff) && ev.data.data.diff.length > 0;
    if (!row.input && !row.output && !hasDiff) {
      const note = document.createElement("p");
      note.className = "traj-panel-note";
      note.textContent = i18n("traj.no_payload");
      trajPanelBodyEl.appendChild(note);
    }
  }

  /**
   * Preview shows what the row actually holds: file diffs for a pending-ops
   * row (the only event that carries before/after content), otherwise the
   * tool's arguments and its result. Tool results are truncated by the core
   * at 256 bytes, so the pane says so rather than looking complete.
   * @param {TrajRow} row @param {any} ev
   */
  function renderTrajPreview(row, ev) {
    // The notification nests its own payload: params are {turn_id, step, type,
    // data:{...}}, so a pending_ops diff lives at data.data.diff.
    const payload = ev && ev.data && ev.data.data && typeof ev.data.data === "object" ? ev.data.data : null;
    const diffs = payload && Array.isArray(payload.diff) ? payload.diff : null;
    if (diffs && diffs.length) {
      for (const d of diffs) {
        renderTrajFileDiff(String(d.path || ""), String(d.before || ""), String(d.after || ""));
      }
      return;
    }
    if (row.input) {
      let text = row.input;
      try {
        text = JSON.stringify(JSON.parse(row.input), null, 2);
      } catch (e) {
        // Arguments stream in as fragments, so a mid-turn row holds partial
        // JSON. Showing it verbatim beats showing nothing.
      }
      trajPanelPre("arguments", text);
    }
    if (row.output) {
      trajPanelPre(i18n("traj.result"), row.output);
    }
    if (!row.input && !row.output) {
      const note = document.createElement("p");
      note.className = "traj-panel-note";
      note.textContent = i18n("traj.no_preview");
      trajPanelBodyEl.appendChild(note);
    }
  }

  /** @param {string} path @param {string} before @param {string} after */
  function renderTrajFileDiff(path, before, after) {
    const stats = countDiffStats(before, after);
    const head = document.createElement("div");
    head.className = "traj-diff-head";
    const name = document.createElement("span");
    name.className = "traj-diff-path";
    name.textContent = path || "(unnamed file)";
    const count = document.createElement("span");
    count.className = "traj-diff-stats";
    count.textContent = "+" + stats.add + " −" + stats.del;
    const open = document.createElement("button");
    open.type = "button";
    open.className = "traj-diff-open";
    open.textContent = i18n("traj.open_full_diff");
    open.addEventListener("click", () => showDiffViewer(path, before, after, ""));
    head.append(name, count, open);
    trajPanelBodyEl.appendChild(head);

    const lineCount = before.split("\n").length + after.split("\n").length;
    if (lineCount > TRAJ_DIFF_LINE_BUDGET) {
      const note = document.createElement("p");
      note.className = "traj-panel-note";
      note.textContent = i18n("traj.too_large", { n: lineCount });
      trajPanelBodyEl.appendChild(note);
      return;
    }
    const block = document.createElement("div");
    block.className = "traj-diff";
    for (const line of alignDiffLines(before, after)) {
      if (line.type === "same") continue;
      const el = document.createElement("div");
      el.className = "traj-diff-line traj-diff-" + line.type;
      el.textContent = (line.type === "add" ? "+ " : "− ") + (line.type === "add" ? line.right : line.left);
      block.appendChild(el);
    }
    if (!block.childNodes || block.childNodes.length === 0) {
      const note = document.createElement("p");
      note.className = "traj-panel-note";
      note.textContent = i18n("traj.no_line_changed");
      trajPanelBodyEl.appendChild(note);
      return;
    }
    trajPanelBodyEl.appendChild(block);
  }

  /** @param {TrajRow} row @param {any} ev */
  function renderTrajRaw(row, ev) {
    if (ev) {
      trajPanelPre(i18n("traj.recorded_event"), JSON.stringify(ev, null, 2));
      return;
    }
    // A live row has no envelope yet: it arrived as a forwarded notification
    // with no seq or time_ms, so the row itself is the whole truth.
    trajPanelPre(i18n("traj.live_row"), JSON.stringify(row, null, 2));
  }

  /**
   * One row. Every row opens the side panel — the payload is no longer folded
   * out in place, so a row's height never changes and the list stays scannable.
   * @param {TrajRow} r
   */
  function renderTrajRow(r) {
    const el = document.createElement("div");
    el.className = "traj-row traj-" + r.kind + (r.live ? " traj-live" : "");
    el.dataset.depth = String(r.depth);
    el.dataset.key = r.key;
    el.dataset.kind = r.kind;
    if (r.key === trajSelectedKey) el.dataset.selected = "true";
    el.style.setProperty("--traj-depth", String(r.depth));
    el.tabIndex = 0;
    el.setAttribute("role", "button");

    const off = document.createElement("span");
    off.className = "traj-off";
    off.textContent = r.offsetMs === undefined ? "" : "+" + formatToolDuration(r.offsetMs);
    const badge = document.createElement("span");
    badge.className = "traj-badge";
    badge.dataset.kind = r.kind;
    badge.textContent = TRAJ_BADGE[r.kind] || TRAJ_BADGE.other;
    const label = document.createElement("span");
    label.className = "traj-label";
    label.textContent = r.label + (r.outcome && r.kind !== "tool" ? " · " + r.outcome : "");
    const dur = document.createElement("span");
    dur.className = "traj-dur";
    dur.textContent = r.durationMs === undefined ? "" : formatToolDuration(r.durationMs);
    const tok = document.createElement("span");
    tok.className = "traj-tok";
    // Blank unless a provider actually reported a number. Never an estimate.
    tok.textContent =
      (r.tokensIn === undefined ? "" : r.tokensIn + "↑") +
      (r.tokensOut === undefined ? "" : (r.tokensIn === undefined ? "" : " ") + r.tokensOut + "↓");
    el.append(off, badge, label, dur, tok);
    el.setAttribute("aria-label", r.kind + " " + r.label + (r.live ? " (live)" : ""));
    el.addEventListener("click", () => selectTrajRow(r.key));
    el.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        selectTrajRow(r.key);
      }
    });
    return el;
  }

  function bindTrajectoryChrome() {
    if (trajMetricEl && trajMetricEl.addEventListener) {
      trajMetricEl.addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-metric]") : null;
        if (!btn) return;
        trajMetric = btn.getAttribute("data-metric") || "duration";
        if (trajMetricEl.querySelectorAll) {
          trajMetricEl.querySelectorAll("[data-metric]").forEach((el) => {
            el.setAttribute("aria-selected", el.getAttribute("data-metric") === trajMetric ? "true" : "false");
          });
        }
        scheduleTrajectoryRender();
      });
    }
    if (trajSearchEl && trajSearchEl.addEventListener) {
      trajSearchEl.addEventListener("input", () => {
        trajQuery = trajSearchEl.value || "";
        scheduleTrajectoryRender();
      });
    }
    if (trajTimelineEl && trajTimelineEl.addEventListener) {
      trajTimelineEl.addEventListener("click", (e) => {
        const block = e.target && e.target.closest ? e.target.closest(".traj-tl-block") : null;
        if (!block) return;
        selectTrajRow(block.getAttribute("data-key") || "");
      });
    }
    if (trajPanelTabsEl && trajPanelTabsEl.addEventListener) {
      trajPanelTabsEl.addEventListener("click", (e) => {
        const btn = e.target && e.target.closest ? e.target.closest("[data-tab]") : null;
        if (!btn) return;
        trajTab = btn.getAttribute("data-tab") || "summary";
        renderTrajPanel();
      });
    }
    if (trajPanelCloseBtn && trajPanelCloseBtn.addEventListener) {
      trajPanelCloseBtn.addEventListener("click", () => {
        trajSelectedKey = "";
        scheduleTrajectoryRender();
      });
    }
  }

  bindTrajectoryChrome();
  bindViewSwitch();
  setView("chat");
  renderSubagents();
  scheduleTrajectoryRender();
  function initModeMenu() {
    if (!modeMenu) {
      return;
    }
    modeMenu.innerHTML = "";
    const byId = new Map(MODES.map((m) => [m.id, m]));
    MODE_GROUPS.forEach((group) => {
      const head = document.createElement("div");
      head.className = "menu-section";
      head.textContent = i18n(group.labelKey);
      modeMenu.appendChild(head);
      group.ids.forEach((id) => {
        const m = byId.get(id);
        if (!m) {
          return;
        }
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item";
        btn.dataset.id = m.id;
        btn.title = m.mode;
        btn.innerHTML =
          `<span class="mi mode-icon mode-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>${escapeAttr(m.label)}`;
        modeMenu.appendChild(btn);
      });
    });
  }

  function syncModeUi() {
    const m = currentMode();
    if (modeLabel) {
      modeLabel.textContent = m.label;
    }
    const icon = document.getElementById("mode-icon");
    if (icon) {
      icon.innerHTML = orchIconMarkup(m.icon, { size: "sm" });
      icon.className = `ico mode-icon mode-${m.id}`;
    }
    if (modeBtn) {
      modeBtn.dataset.mode = modeId;
    }
    const app = document.getElementById("app");
    if (app) {
      app.dataset.mode = modeId;
    }
    modeMenu?.querySelectorAll(".menu-item").forEach((el) => {
      const id = el.getAttribute("data-id");
      el.classList.toggle("selected", id === modeId);
    });
    if (orchConfigBtn) {
      orchConfigBtn.hidden = modeId !== "orchestra";
    }
    // Orchestra routes work across tiers, so a single-model pill would lie
    // about which model actually runs. Swap it for the tier breakdown.
    if (modeId === "orchestra") {
      renderOrchestraPill();
      host.postMessage({ type: "listOrchestraRoles" });
    } else if (modelLabelEl) {
      setModelLabel(currentModel);
      if (modelPill) modelPill.title = i18n("model.title");
    }
  }

  /** The six roles the catalogue names; anything else keeps the core's label. */
  const ORCH_ROLE_KEYS = ["planner", "lead", "complex", "focused", "micro", "embed"];

  /** @param {any} r */
  function orchRoleName(r) {
    const key = r && r.key;
    if (key && ORCH_ROLE_KEYS.indexOf(key) >= 0) {
      return i18n("orch.role." + key);
    }
    return (r && (r.label || r.key)) || "";
  }

  /** Models actually configured for one orchestra role. @param {any} r */
  function orchRoleModels(r) {
    if (Array.isArray(r?.models) && r.models.length) return r.models.filter(Boolean);
    return r?.model ? [r.model] : [];
  }

  /** Footer pill in orchestra mode: "L5 <planner> +N" + full map in tooltip. */
  function renderOrchestraPill() {
    if (!modelLabelEl) return;
    const roles = orchestraRolesInfo?.roles || [];
    const planner = roles.find((r) => r.key === "planner");
    const plannerModels = planner ? orchRoleModels(planner) : [];
    const others = roles.filter((r) => r.key !== "planner" && orchRoleModels(r).length > 0);
    if (!roles.length) {
      modelLabelEl.textContent = i18n("orch.tiers");
      modelLabelEl.title = i18n("orch.loading_map");
      if (modelPill) modelPill.title = i18n("orch.tier_models");
      return;
    }
    const base = plannerModels.length
      ? `L5 ${shortModel(plannerModels[0])}`
      : i18n("orch.l5_not_set");
    modelLabelEl.textContent = others.length ? `${base} +${others.length}` : base;
    const lines = roles.map((r) => {
      const models = orchRoleModels(r);
      const tier = r.tier ? `${r.tier} · ` : "";
      return `${tier}${orchRoleName(r)}: ${models.length ? models.join(", ") : i18n("orch.fallback_main")}`;
    });
    modelLabelEl.title = lines.join("\n");
    if (modelPill) modelPill.title = i18n("orch.tier_models");
  }

  /** Read-only tier → models breakdown inside the model dropdown. */
  function renderOrchestraRolesMenu() {
    if (!modelMenuList) return;
    if (modelMenuTitle) {
      modelMenuTitle.hidden = false;
      modelMenuTitle.textContent = i18n("orch.tiers");
    }
    if (modelMenuSearch) modelMenuSearch.style.display = "none";
    modelMenuList.innerHTML = "";
    const roles = orchestraRolesInfo?.roles || [];
    if (!roles.length) {
      const hint = document.createElement("div");
      hint.className = "menu-hint";
      hint.textContent = i18n("orch.loading_map");
      modelMenuList.appendChild(hint);
    }
    roles.forEach((r) => {
      const head = document.createElement("div");
      head.className = "menu-section";
      const roleName = orchRoleName(r);
      head.textContent = r.tier ? `${roleName} · ${r.tier}` : roleName;
      modelMenuList.appendChild(head);
      const models = orchRoleModels(r);
      if (!models.length) {
        const empty = document.createElement("div");
        empty.className = "menu-hint";
        empty.textContent = i18n("orch.not_set");
        modelMenuList.appendChild(empty);
        return;
      }
      models.forEach((id, i) => {
        const row = document.createElement("div");
        row.className = "menu-hint orch-tier-model";
        row.textContent = i === 0 ? id : i18n("orch.failover_n", { id, n: i + 1 });
        row.title = id;
        modelMenuList.appendChild(row);
      });
    });
    const cfg = document.createElement("button");
    cfg.type = "button";
    cfg.className = "menu-item";
    cfg.setAttribute("data-model-action", "configure-orchestra");
    cfg.textContent = i18n("orch.configure");
    modelMenuList.appendChild(cfg);
  }

  function effortMeterHtml(id) {
    const bars = id === "low" ? 1 : id === "medium" ? 2 : 3;
    let inner = "";
    for (let b = 0; b < bars; b++) {
      inner += "<i></i>";
    }
    return `<span class="effort-meter effort-${escapeAttr(id)}">${inner}</span>`;
  }

  /** @param {HTMLElement} el @param {string} id @param {boolean} [pill] */
  function setEffortIconEl(el, id, pill) {
    el.className = pill ? `ico effort-icon effort-${id}` : `mi effort-icon effort-${id}`;
    el.innerHTML = effortMeterHtml(id);
  }

  function initEffortMenu() {
    if (!effortMenu) {
      return;
    }
    effortMenu.innerHTML = "";
    const head = document.createElement("div");
    head.className = "menu-section";
    head.textContent = i18n("effort.head");
    effortMenu.appendChild(head);
    EFFORTS.forEach((e) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.dataset.effort = e.id;
      btn.innerHTML = `<span class="mi effort-icon effort-${escapeAttr(e.id)}">${effortMeterHtml(e.id)}</span>${escapeAttr(i18n(e.labelKey))}`;
      effortMenu.appendChild(btn);
    });
    const optHead = document.createElement("div");
    optHead.className = "menu-section";
    optHead.textContent = i18n("effort.options");
    effortMenu.appendChild(optHead);
    const fastRow = document.createElement("div");
    fastRow.className = "menu-row menu-row-fast";
    fastRow.innerHTML =
      '<span class="menu-row-label"><span class="mi effort-icon effort-fast" aria-hidden="true">' + orchIconMarkup("bolt", { size: "sm" }) + '</span>Fast</span>' +
      '<button type="button" id="fast-toggle" class="toggle" role="switch" aria-checked="false"></button>';
    effortMenu.appendChild(fastRow);
    fastToggleRef.el = /** @type {HTMLButtonElement | null} */ (document.getElementById("fast-toggle"));
  }

  function syncEffortUi() {
    const e = currentEffort();
    const effortName = i18n(e.labelKey);
    if (effortLabel) {
      effortLabel.textContent = effortName;
    }
    const icon = document.getElementById("effort-icon");
    if (icon) {
      setEffortIconEl(icon, e.id, true);
    }
    if (effortBtn) {
      effortBtn.dataset.effort = effortId;
      effortBtn.title = fastOn ? `${effortName} · Fast profile` : effortName;
    }
    const fastMark = document.getElementById("effort-fast-mark");
    if (fastMark) {
      fastMark.hidden = !fastOn;
    }
    effortMenu?.querySelectorAll("[data-effort]").forEach((el) => {
      const id = el.getAttribute("data-effort");
      el.classList.toggle("selected", id === effortId);
    });
    const toggle = fastToggleRef.el;
    if (toggle) {
      toggle.classList.toggle("on", fastOn);
      toggle.setAttribute("aria-checked", fastOn ? "true" : "false");
    }
    effortMenu?.querySelector(".menu-row-fast")?.classList.toggle("fast-on", fastOn);
  }

  function ensureAssistant() {
    const inner = ensureTurn();
    if (!inner) {
      return null;
    }
    if (!assistantBubble) {
      assistantBubble = document.createElement("div");
      assistantBubble.className = "turn-text";
      inner.appendChild(assistantBubble);
    }
    return assistantBubble;
  }

  function renderFiles() {
    if (!filesEl) {
      return;
    }
    filesEl.innerHTML = "";
    filesEl.classList.toggle("has-files", files.length > 0);
    files.forEach((f, idx) => {
      const card = document.createElement("div");
      const isImage = f.kind === "image";
      card.className = "file-attach" + (isImage ? " file-attach-image" : "");

      if (isImage && f.previewUri) {
        const img = document.createElement("img");
        img.className = "file-attach-thumb";
        img.src = f.previewUri;
        img.alt = f.name;
        img.loading = "lazy";
        card.appendChild(img);
      } else if (isImage) {
        const icon = document.createElement("div");
        icon.className = "file-attach-icon kind-image";
        icon.textContent = "IMG";
        card.appendChild(icon);
      } else {
        const icon = document.createElement("div");
        icon.className = "file-attach-icon kind-" + (f.kind || "binary");
        icon.textContent = fileExtLabel(f.ext || f.name);
        card.appendChild(icon);
      }

      const meta = document.createElement("div");
      meta.className = "file-attach-meta";
      const name = document.createElement("span");
      name.className = "file-attach-name";
      name.textContent = f.name;
      name.title = f.path || f.name;
      meta.appendChild(name);
      card.appendChild(meta);

      const rm = document.createElement("button");
      rm.type = "button";
      rm.className = "file-attach-remove";
      rm.setAttribute("aria-label", i18n("attach.remove"));
      rm.textContent = "×";
      rm.addEventListener("click", (e) => {
        e.stopPropagation();
        files.splice(idx, 1);
        renderFiles();
      });
      card.appendChild(rm);
      card.style.cursor = "pointer";
      card.addEventListener("click", (e) => {
        if (e.target === rm || rm.contains(/** @type {Node} */ (e.target))) return;
        onAttachmentClick(f, isImage, e);
      });
      filesEl.appendChild(card);
    });
  }

  /** The composer holds something to send: text or an attachment. */
  function composerHasDraft() {
    return Boolean(inputEl?.value.trim()) || files.length > 0;
  }

  function send() {
    // While a turn runs, an empty composer's button is Stop. With something
    // typed it sends, and the host hands the message to the running turn (or
    // queues it for the next one) instead of the work being thrown away.
    if (busy && !composerHasDraft()) {
      host.postMessage({ type: "cancelTurn" });
      return;
    }
    if (!inputEl) {
      return;
    }
    let text = inputEl.value.trim();
    if (!text && files.length === 0) {
      return;
    }
    if (text.startsWith("/") && !text.includes("\n")) {
      const cmd = text.split(/\s+/)[0].toLowerCase();
      const arg = text.slice(cmd.length).trim() || undefined;
      inputEl.value = "";
      hidePalette();
      autoGrow();
      host.postMessage({ type: "slashCommand", cmd, arg });
      return;
    }
    if (!modelChosen()) {
      // Nothing to run it on: the text stays, and the picker opens on the
      // providers the user has — after the click that sent it, which would
      // otherwise reach the page and close the menu again.
      setTimeout(() => openModelPicker(i18n("model.pick_first")), 0);
      return;
    }
    const payload = {
      type: "send",
      text,
      mode: currentMode().mode,
      profile: effectiveProfile(),
      apply: false,
      allowExec: accessId === "auto",
      allowBrowser: browserOn,
      allowBrowserDrive: browserDriveOn,
      allowBrowserEval: browserEvalOn,
      files: files.map((f) => ({
        name: f.name,
        path: f.path,
        ext: f.ext,
        kind: f.kind,
        previewUri: f.previewUri,
      })),
    };
    inputEl.value = "";
    autoGrow();
    files = [];
    renderFiles();
    closeMenus();
    host.postMessage(payload);
    if (busy) updateBusyUi();
  }

  function autoGrow() {
    if (!inputEl) {
      return;
    }
    inputEl.style.height = "auto";
    inputEl.style.height = Math.min(140, Math.max(44, inputEl.scrollHeight)) + "px";
  }

  function positionAccessMenu() {
    if (!accessMenu || !accessBtn || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = accessBtn.getBoundingClientRect();
    accessMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    accessMenu.style.right = "auto";
  }

  function positionEffortMenu() {
    if (!effortMenu || !effortBtn || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = effortBtn.getBoundingClientRect();
    effortMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    effortMenu.style.right = "auto";
  }

  function positionModelMenu() {
    if (!modelMenu || !modelPill || !composerWrap) {
      return;
    }
    const wrapRect = composerWrap.getBoundingClientRect();
    const btnRect = modelPill.getBoundingClientRect();
    modelMenu.style.left = Math.max(12, btnRect.left - wrapRect.left) + "px";
    modelMenu.style.right = "auto";
  }

  function renderProviderModels(catalog) {
    if (!modelMenuList) return;
    providerModelsCatalog = catalog;
    modelMenuList.innerHTML = "";
    const providers = Array.isArray(catalog.providers) ? catalog.providers : [];
    const activeModel = catalog.activeModel || currentModel;
    const q = (modelMenuFilter || "").trim().toLowerCase();
    if (!providers.length) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.setAttribute("data-model-action", "refresh");
      btn.textContent = i18n("model.no_providers");
      modelMenuList.appendChild(btn);
      return;
    }
    let shown = 0;
    const available = p => Array.isArray(p.models) && p.models.length > 0;
    providers.slice().sort((a, b) => Number(available(b)) - Number(available(a))).forEach((p) => {
      const models = Array.isArray(p.models) ? p.models : [];
      const filtered = q
        ? models.filter((m) => (m.id || "").toLowerCase().includes(q))
        : models;
      if (!filtered.length && q) {
        return;
      }
      const head = document.createElement("div");
      head.className = "menu-section";
      const count = filtered.length || models.length;
      head.textContent = `${p.name || p.key}${count ? ` (${count})` : ""}`;
      modelMenuList.appendChild(head);
      if (!models.length) {
        head.classList.add("provider-offline");
        const status = document.createElement("span");
        // Provider errors can contain URLs, response bodies and credentials.
        const error = String(p.models_error || "");
        const http = error.match(/\bHTTP\s+([45]\d\d)\b/i);
        if (http) status.textContent = "HTTP " + http[1];
        else if (/refused|connectex|dial tcp|timeout|no such host/i.test(error)) status.textContent = i18n("model.offline");
        else if (error) status.textContent = i18n("model.unavailable");
        else status.textContent = i18n(p.ready ? "model.none" : "model.not_configured");
        head.appendChild(status);
        return;
      }
      filtered.forEach((m) => {
        shown++;
        const id = m.id || "";
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item" + (id === activeModel && p.active ? " selected" : "");
        btn.setAttribute("data-model", id);
        btn.setAttribute("data-provider", p.key);
        // textContent, not innerHTML: model ids come from a remote catalog.
        btn.textContent = id;
        btn.title = id;
        modelMenuList.appendChild(btn);
      });
    });
    if (shown === 0 && q) {
      const empty = document.createElement("div");
      empty.className = "menu-hint";
      empty.textContent = i18n("model.no_match", { q: modelMenuFilter });
      modelMenuList.appendChild(empty);
    }
  }

  function renderModelList(models, current) {
    if (!modelMenuList) {
      return;
    }
    if (current) {
      setModelLabel(current);
    }
    modelMenuList.innerHTML = "";
    if (!models.length) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item";
      btn.setAttribute("data-model-action", "refresh");
      btn.textContent = i18n("model.retry");
      modelMenuList.appendChild(btn);
      return;
    }
    models.forEach((m) => {
      const id = typeof m === "string" ? m : m.id;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item" + (id === currentModel ? " selected" : "");
      btn.setAttribute("data-model", id);
      // textContent, not innerHTML: model ids come from a remote catalog.
      btn.textContent = id;
      btn.title = id;
      modelMenuList.appendChild(btn);
    });
  }

  contextBtn?.addEventListener("mouseenter", () => showContextPopover(true));
  contextBtn?.addEventListener("mouseleave", () => {
    window.setTimeout(() => {
      if (!contextPopover?.matches(":hover")) showContextPopover(false);
    }, 120);
  });
  contextPopover?.addEventListener("mouseenter", () => showContextPopover(true));
  contextPopover?.addEventListener("mouseleave", () => showContextPopover(false));
  contextBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    showContextPopover(!ctxPopoverOpen);
  });

  // ---- Spend / balance chip (provider-reported cost, OpenRouter balance) ----

  /** Format a USD amount compactly: $1.24, $0.031, <$0.001. */
  function formatUsd(v) {
    if (!(typeof v === "number") || !isFinite(v) || v <= 0) {
      return "$0.00";
    }
    if (v < 0.001) {
      return "<$0.001";
    }
    if (v < 0.1) {
      return "$" + v.toFixed(3);
    }
    return "$" + v.toFixed(2);
  }

  function shortModelName(id) {
    const parts = String(id || "").split("/");
    return parts[parts.length - 1] || String(id || "");
  }

  function renderCostChip() {
    if (!costWrap) {
      return;
    }
    const liveTotal = sessionCostUSD + turnCostAccum;
    const hasSpend = liveTotal > 0 || (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0);
    const hasBalance = !!(creditsInfo && creditsInfo.supported);
    if (!hasSpend && !hasBalance) {
      costWrap.classList.add("hidden");
      return;
    }
    costWrap.classList.remove("hidden");
    if (costLabelEl) {
      costLabelEl.textContent = hasSpend ? formatUsd(liveTotal) : formatUsd(creditsInfo?.balance || 0);
      costLabelEl.title = i18n(hasSpend ? "cost.session_spend" : "cost.balance");
    }
    if (costBalanceEl) {
      costBalanceEl.textContent = hasBalance
        ? i18n("cost.balance_prefix", { amount: formatUsd(creditsInfo?.balance || 0) })
        : "";
    }
    if (costSummaryEl) {
      const bits = [];
      bits.push(i18n("cost.session", { amount: formatUsd(liveTotal) }));
      if (turnCostAccum > 0) {
        bits.push(i18n("cost.current_turn", { amount: formatUsd(turnCostAccum) }));
      } else if (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0) {
        bits.push(i18n("cost.last_turn", { amount: formatUsd(lastTurnUsage.cost_usd) }));
      }
      costSummaryEl.textContent = bits.join(" · ");
    }
    if (costRowsEl) {
      costRowsEl.innerHTML = "";
      const entries = (lastTurnUsage && Array.isArray(lastTurnUsage.entries)) ? lastTurnUsage.entries : [];
      entries.forEach((en) => {
        const row = document.createElement("div");
        row.className = "cost-row";
        const name = document.createElement("span");
        name.className = "cost-row-model";
        name.textContent = shortModelName(en.model);
        name.title = (en.provider ? en.provider + " / " : "") + (en.model || "");
        const meta = document.createElement("span");
        meta.className = "cost-row-meta";
        const calls = typeof en.calls === "number" && en.calls > 0 ? en.calls + "× · " : "";
        const toks = typeof en.total_tokens === "number" && en.total_tokens > 0
          ? Math.round(en.total_tokens / 1000) + "k tok · "
          : "";
        meta.textContent = calls + toks + formatUsd(en.cost_usd || 0);
        row.appendChild(name);
        row.appendChild(meta);
        costRowsEl.appendChild(row);
      });
    }
  }

  let costPopoverOpen = false;
  function showCostPopover(show) {
    costPopoverOpen = show;
    costPopover?.classList.toggle("hidden", !show);
    costBtn?.classList.toggle("open", show);
  }
  costBtn?.addEventListener("mouseenter", () => showCostPopover(true));
  costBtn?.addEventListener("mouseleave", () => {
    window.setTimeout(() => {
      if (!costPopover?.matches(":hover")) showCostPopover(false);
    }, 120);
  });
  costPopover?.addEventListener("mouseenter", () => showCostPopover(true));
  costPopover?.addEventListener("mouseleave", () => showCostPopover(false));
  costBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    showCostPopover(!costPopoverOpen);
  });

  sendBtn?.addEventListener("click", send);
  inputEl?.addEventListener("keydown", (e) => {
    if (paletteMode && paletteItems.length && (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Tab")) {
      e.preventDefault();
      if (e.key === "ArrowDown") {
        paletteIndex = (paletteIndex + 1) % paletteItems.length;
      } else if (e.key === "ArrowUp") {
        paletteIndex = (paletteIndex - 1 + paletteItems.length) % paletteItems.length;
      }
      paletteMenu?.querySelectorAll(".palette-item").forEach((el, i) => {
        el.classList.toggle("selected", i === paletteIndex);
      });
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (paletteMode && paletteItems.length) {
        applyPaletteItem(paletteIndex);
        return;
      }
      send();
    }
    if (e.key === "Escape") {
      closeMenus();
    }
  });
  inputEl?.addEventListener("input", () => {
    autoGrow();
    onInputPalette();
    // The button is Stop over an empty composer and Send over a draft.
    if (busy) updateBusyUi();
  });

  modeBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !modeMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      modeMenu?.classList.add("open");
      modeBtn.classList.add("open");
    }
  });

  accessBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !accessMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      positionAccessMenu();
      accessMenu?.classList.add("open");
      accessBtn.classList.add("open");
    }
  });

  accessMenu?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (/** @type {HTMLElement} */ (e.target).closest("#browser-toggle")) {
      browserOn = !browserOn;
      // Nothing below survives the browser being off.
      if (!browserOn) {
        browserDriveOn = false;
        browserEvalOn = false;
      }
      syncAccessUi();
      return;
    }
    if (/** @type {HTMLElement} */ (e.target).closest("#browser-drive-toggle")) {
      browserDriveOn = !browserDriveOn;
      if (browserDriveOn) browserOn = true;
      else browserEvalOn = false;
      syncAccessUi();
      return;
    }
    if (/** @type {HTMLElement} */ (e.target).closest("#browser-eval-toggle")) {
      browserEvalOn = !browserEvalOn;
      if (browserEvalOn) {
        browserOn = true;
        browserDriveOn = true;
      }
      syncAccessUi();
      return;
    }
    const item = /** @type {HTMLElement | null} */ (e.target.closest("[data-access]"));
    if (!item || !accessMenu.contains(item)) {
      return;
    }
    const id = item.getAttribute("data-access");
    if (id) {
      accessId = id;
      syncAccessUi();
      closeMenus();
      // Mid-turn, the turn's edits stop waiting. With no turn running they are
      // what was left for review before Auto was on.
      if (busy) maybeAutoApplyPending();
    }
  });

  effortBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !effortMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      positionEffortMenu();
      effortMenu?.classList.add("open");
      effortBtn.classList.add("open");
    }
  });

  modeMenu?.addEventListener("click", (e) => {
    const t = /** @type {HTMLElement} */ (e.target);
    const item = t.closest(".menu-item");
    if (!item) {
      return;
    }
    const id = item.getAttribute("data-id");
    if (!id) {
      return;
    }
    modeId = id;
    syncModeUi();
    host.setState({ ...(host.getState() || {}), modeId });
    closeMenus();
  });

  effortMenu?.addEventListener("click", (e) => {
    const effortItem = /** @type {HTMLElement | null} */ (e.target.closest("[data-effort]"));
    if (effortItem && effortMenu.contains(effortItem)) {
      const id = effortItem.getAttribute("data-effort");
      if (id) {
        effortId = id;
        syncEffortUi();
        closeMenus();
      }
      return;
    }
    if (/** @type {HTMLElement} */ (e.target).closest("#fast-toggle")) {
      e.stopPropagation();
      fastOn = !fastOn;
      syncEffortUi();
    }
  });

  attachBtn?.addEventListener("click", () => {
    host.postMessage({ type: "attach" });
  });

  sessionNewBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    closeMenus();
    host.postMessage({ type: "newSession" });
  });

  sessionHistoryBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !sessionMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      sessionMenu?.classList.add("open");
      sessionHistoryBtn.classList.add("open");
      host.postMessage({ type: "listSessions" });
    }
  });

  sessionTabsEl?.addEventListener("click", (e) => {
    const t = /** @type {HTMLElement} */ (e.target);
    const closeEl = t.closest("[data-close-session]");
    if (closeEl) {
      e.stopPropagation();
      const sid = closeEl.getAttribute("data-close-session");
      if (sid) {
        host.postMessage({ type: "closeSession", sessionId: sid });
      }
      return;
    }
    const tab = t.closest(".session-tab[data-session-id]");
    if (!tab) {
      return;
    }
    const sid = tab.getAttribute("data-session-id");
    if (sid && sid !== activeSessionId) {
      host.postMessage({ type: "openSession", sessionId: sid });
    }
  });

  pendingApplyBtn?.addEventListener("click", () => applyPendingChanges());
  pendingRejectBtn?.addEventListener("click", () => discardPendingChanges());

  diffViewerCloseBtn?.addEventListener("click", hideDiffViewer);
  diffViewerEditorBtn?.addEventListener("click", () => {
    if (!diffViewerState.path) return;
    openDiffMessage(diffViewerState.path, diffViewerState.before, diffViewerState.after, false);
  });
  diffViewer?.addEventListener("click", (e) => {
    if (e.target === diffViewer) hideDiffViewer();
  });

  imagePreviewCloseBtn?.addEventListener("click", hideImagePreview);
  imagePreviewPrevBtn?.addEventListener("click", () => shiftImagePreview(-1));
  imagePreviewNextBtn?.addEventListener("click", () => shiftImagePreview(1));
  imagePreviewOpenBtn?.addEventListener("click", () => {
    const item = imagePreviewState.items[imagePreviewState.index];
    if (!item?.path) return;
    hideImagePreview();
    openExternalFile(item.path, true);
  });
  imagePreview?.addEventListener("click", (e) => {
    if (e.target === imagePreview) hideImagePreview();
  });

  composerWrap?.addEventListener("dragover", (e) => {
    e.preventDefault();
    composerWrap.classList.add("drag-over");
  });
  composerWrap?.addEventListener("dragleave", () => {
    composerWrap.classList.remove("drag-over");
  });
  composerWrap?.addEventListener("drop", (e) => {
    e.preventDefault();
    composerWrap.classList.remove("drag-over");
    void attachFilesFromDataTransfer(e.dataTransfer);
  });

  inputEl?.addEventListener("paste", (e) => {
    const items = e.clipboardData?.items;
    if (!items) return;
    let handledImage = false;
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (item && item.type.startsWith("image/")) {
        const file = item.getAsFile();
        if (!file) continue;
        if (file.size > MAX_ATTACH_BYTES) {
          appendMsg("system", i18n("paste.too_big"));
          continue;
        }
        handledImage = true;
        e.preventDefault();
        void (async () => {
          try {
            const dataBase64 = await readFileAsBase64(file);
            host.postMessage({
              type: "attachBytes",
              name: file.name || "paste.png",
              mime: item.type,
              dataBase64,
            });
          } catch {
            /* ignore */
          }
        })();
      }
    }
    if (handledImage) {
      e.preventDefault();
    }
  });

  /** A model to run the turn on: the chat's, or in orchestra mode the planner's. */
  function modelChosen() {
    if (currentModel) return true;
    if (modeId !== "orchestra") return false;
    const roles = (orchestraRolesInfo && orchestraRolesInfo.roles) || [];
    const planner = roles.find((r) => r.key === "planner");
    return Boolean(planner && orchRoleModels(planner).length);
  }

  /** Open the model menu on the providers' models, titled with why. @param {string} [why] */
  function openModelPicker(why) {
    closeMenus();
    if (modelMenuTitle) {
      modelMenuTitle.hidden = !why;
      modelMenuTitle.textContent = why || i18n("model.menu_title");
    }
    if (modelMenuSearch) modelMenuSearch.style.display = "";
    modelMenuFilter = "";
    if (modelMenuSearch) modelMenuSearch.value = "";
    positionModelMenu();
    modelMenu?.classList.add("open");
    modelPill?.classList.add("open");
    host.postMessage({ type: "listProviderModels" });
    setTimeout(() => modelMenuSearch?.focus(), 30);
  }

  modelPill?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !modelMenu?.classList.contains("open");
    closeMenus();
    if (open && modeId === "orchestra") {
      renderOrchestraRolesMenu();
      positionModelMenu();
      modelMenu?.classList.add("open");
      modelPill.classList.add("open");
      host.postMessage({ type: "listOrchestraRoles" });
      return;
    }
    if (open) openModelPicker();
  });

  modelMenuSearch?.addEventListener("input", () => {
    modelMenuFilter = modelMenuSearch?.value || "";
    if (providerModelsCatalog) {
      renderProviderModels(providerModelsCatalog);
    }
  });

  modelMenuSearch?.addEventListener("click", (e) => e.stopPropagation());
  modelMenu?.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      closeMenus();
      modelPill?.focus();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const items = Array.from(modelMenu.querySelectorAll("button.menu-item"));
    const i = items.indexOf(document.activeElement);
    const next = e.key === "ArrowDown" ? items[i + 1] : items[i - 1];
    e.preventDefault();
    if (next instanceof HTMLElement) next.focus();
    else if (i === 0) modelMenuSearch?.focus();
  });

  orchConfigBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    closeMenus();
    host.postMessage({ type: "openOrchestraSettings" });
  });

  settingsBtn?.addEventListener("click", () => {
    host.postMessage({ type: "openSettings" });
  });

  todosChip?.addEventListener("click", (e) => {
    e.stopPropagation();
    todosExpanded = !todosExpanded;
    renderTodos();
  });

  sessionMenu?.addEventListener("click", (e) => {
    e.stopPropagation();
    const t = /** @type {HTMLElement} */ (e.target);
    // Delete is nested inside the row — check it first so the click does not
    // also open the session. The menu stays open; the host pushes a fresh list.
    const delEl = t.closest("[data-delete-session]");
    if (delEl) {
      const delId = delEl.getAttribute("data-delete-session");
      if (delId) {
        host.postMessage({ type: "deleteSession", sessionId: delId });
      }
      return;
    }
    const item = t.closest("[data-session-action], [data-session-id]");
    if (!item) {
      return;
    }
    const action = item.getAttribute("data-session-action");
    if (action === "new") {
      closeMenus();
      host.postMessage({ type: "newSession" });
      return;
    }
    const sid = item.getAttribute("data-session-id");
    if (sid) {
      closeMenus();
      host.postMessage({ type: "openSession", sessionId: sid });
    }
  });

  modelMenuList?.addEventListener("click", (e) => {
    e.stopPropagation();
    const t = /** @type {HTMLElement} */ (e.target);
    const item = t.closest("[data-model], [data-model-action]");
    if (!item) {
      return;
    }
    if (item.getAttribute("data-model-action") === "refresh") {
      host.postMessage({ type: "listProviderModels" });
      return;
    }
    if (item.getAttribute("data-model-action") === "configure-orchestra") {
      closeMenus();
      host.postMessage({ type: "openOrchestraSettings" });
      return;
    }
    const model = item.getAttribute("data-model");
    const provider = item.getAttribute("data-provider") || undefined;
    if (model) {
      closeMenus();
      host.postMessage({ type: "setModel", model, provider });
    }
  });

  paletteMenu?.addEventListener("click", (e) => e.stopPropagation());
  document.addEventListener("click", () => closeMenus());
  modeMenu?.addEventListener("click", (e) => e.stopPropagation());
  effortMenu?.addEventListener("click", (e) => e.stopPropagation());
  sessionMenu?.addEventListener("click", (e) => e.stopPropagation());
  modelMenu?.addEventListener("click", (e) => e.stopPropagation());
  window.addEventListener("message", (event) => {
    const msg = event.data;
    if (!msg || typeof msg !== "object") {
      return;
    }
    switch (msg.type) {
      case "status": {
        const st = msg.status || "";
        if (st === "error") {
          setChromeHint(msg.detail || i18n("conn.error"), true);
        } else if (st === "connecting") {
          busyStatusText = msg.detail || i18n("conn.connecting");
          setChromeHint(msg.detail || i18n("conn.connecting"), false);
        } else if (st === "running") {
          busyStatusText = i18n("turn.working");
          setChromeHint(i18n("turn.working"), false);
        } else {
          setChromeHint("", false);
        }
        setBusy(st === "running" || st === "connecting");
        break;
      }
      case "ready":
        setChromeHint("", false);
        setBusy(false);
        break;
      case "turnInFlight":
        // Webview was rebuilt (e.g. returning from Settings) while the agent
        // turn is still running — re-arm the busy UI before the replayed
        // projection arrives.
        setBusy(true);
        break;
      case "header":
        setActiveSession(msg.sessionId || activeSessionId);
        updateActiveTabTitle(msg.title || i18n("chrome.new_chat"));
        // A header that names no model at all (a new chat) keeps the chip;
        // one that names an empty model means none is chosen.
        setModelLabel(msg.model || "", Object.prototype.hasOwnProperty.call(msg, "model"));
        if (modelLabelEl && msg.provider) {
          modelLabelEl.title = `${msg.provider} · ${msg.model || ""}`;
        }
        if (typeof msg.sessionCost === "number") {
          sessionCostUSD = msg.sessionCost;
          renderCostChip();
        }
        if (modeId === "orchestra") {
          // Keep the tier breakdown pill; header carries the single main model.
          renderOrchestraPill();
        }
        break;
      case "sessionList": {
        if (!sessionMenuList) {
          break;
        }
        sessionMenuList.innerHTML = "";
        const sessions = Array.isArray(msg.sessions) ? msg.sessions : [];
        if (sessions.length === 0) {
          const empty = document.createElement("div");
          empty.className = "menu-section";
          empty.textContent = i18n("session.none");
          sessionMenuList.appendChild(empty);
          break;
        }
        /** Timestamp for grouping: prefer updated_at, fall back to the id (YYYYMMDDTHHMMSS-xxxx). */
        const sessionDate = (s) => {
          const iso = s.updated_at || s.created_at || "";
          const d = iso ? new Date(iso) : null;
          if (d && !Number.isNaN(d.getTime())) {
            return d;
          }
          const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})/.exec(s.id || "");
          return m ? new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]) : null;
        };
        const dayKey = (d) => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
        const now = new Date();
        const todayKey = dayKey(now);
        const yesterdayKey = dayKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1));
        const dayLabel = (d) => {
          const k = dayKey(d);
          if (k === todayKey) {
            return i18n("session.today");
          }
          if (k === yesterdayKey) {
            return i18n("session.yesterday");
          }
          return d.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
        };
        let lastGroup = "";
        sessions.slice(0, 100).forEach((s) => {
          const d = sessionDate(s);
          const group = d ? dayLabel(d) : i18n("session.older");
          if (group !== lastGroup) {
            lastGroup = group;
            const header = document.createElement("div");
            header.className = "menu-section";
            header.textContent = group;
            sessionMenuList.appendChild(header);
          }
          const row = document.createElement("div");
          row.className = "menu-item session-row";
          row.setAttribute("role", "button");
          row.setAttribute("tabindex", "0");
          row.setAttribute("data-session-id", s.id);
          row.title = [s.model, s.msg_count ? i18n("session.messages_n", { n: s.msg_count }) : ""].filter(Boolean).join(" · ");

          const label = document.createElement("span");
          label.className = "session-row-title";
          label.textContent = s.title || s.id;
          row.appendChild(label);

          if (d) {
            const time = document.createElement("span");
            time.className = "session-row-time";
            time.textContent = d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
            row.appendChild(time);
          }

          const del = document.createElement("span");
          del.className = "session-row-del";
          del.setAttribute("data-delete-session", s.id);
          del.title = i18n("session.delete");
          del.innerHTML = orchIconMarkup("close", { size: "sm" });
          row.appendChild(del);

          sessionMenuList.appendChild(row);
        });
        break;
      }
      case "sessionTabs": {
        renderSessionTabs(msg.tabs, msg.activeId);
        break;
      }
      case "models": {
        renderModelList(Array.isArray(msg.models) ? msg.models : [], msg.current || currentModel);
        break;
      }
      case "providerModels":
        renderProviderModels(msg);
        break;
      case "orchestraRoles": {
        orchestraRolesInfo = {
          roles: Array.isArray(msg.roles) ? msg.roles : [],
          defaultTier: msg.defaultTier || "",
        };
        if (modeId === "orchestra") {
          renderOrchestraPill();
          if (modelMenu?.classList.contains("open")) {
            renderOrchestraRolesMenu();
          }
        }
        break;
      }
      case "pendingOps": {
        const payload = msg.payload || {};
        pendingState = {
          ops: Array.isArray(payload.ops) ? payload.ops : [],
          diff: Array.isArray(payload.diff) ? payload.diff : [],
          sessionId: String(msg.sessionId || ""),
          projectId: String(msg.projectId || ""),
          unlisted: msg.unlisted === true,
          turnPaths: Array.isArray(payload.turnPaths) ? payload.turnPaths.map(String) : null,
        };
        diffReviewCursor = 0;
        renderPendingBar();
        void syncToolDiffPreviews();
        // A bar that comes back with its chat stages nothing new: what was left
        // for review then is not Auto's to accept now.
        if (msg.restored !== true) {
          maybeAutoApplyPending();
        }
        break;
      }
      // The host decides the language — the editor's display language, the
      // browser's, or what the user chose — and says so here. Sent once on
      // startup and again whenever it changes, so this has to redraw what was
      // already built rather than only affect what is built next.
      case "uiLang": {
        if (!setUiLang(msg.lang)) {
          break;
        }
        applyStaticI18n();
        initModeMenu();
        initAccessMenu();
        initEffortMenu();
        syncModeUi();
        syncAccessUi();
        syncEffortUi();
        // The context popover is built from labels, not from markup, so it
        // keeps the old language until something recomputes it.
        renderContextUi();
        if (!busy) {
          busyStatusText = i18n("turn.working");
        }
        // These are written as the turn goes, not from the markup's keys.
        renderSendQueue();
        break;
      }
      case "pendingCleared":
        clearPending();
        syncToolDiffStats();
        break;
      // Changes the turn wrote to disk itself. Nothing to approve, so the bar
      // stays down — but the tool blocks get the core's own before/after and
      // upgrade to the same inline diff a dry run shows.
      case "appliedOps": {
        const incoming = Array.isArray(msg.diff) ? msg.diff : [];
        if (incoming.length === 0) break;
        const byPath = new Map(appliedDiffs.map((d) => [String(d.path || ""), d]));
        for (const d of incoming) {
          byPath.set(String(d.path || ""), d);
        }
        appliedDiffs = Array.from(byPath.values());
        void syncToolDiffPreviews();
        break;
      }
      case "permissionRequest": {
        const req = msg.request || {};
        if (autoApprovesPermission(req)) {
          host.postMessage({ type: "permissionReply", approved: true, always: false, askId: msg.askId });
          break;
        }
        // Another chat's question is asked there; here only Auto answers it.
        if (!msg.elsewhere) showPermissionOverlay(req);
        break;
      }
      case "questionAsk":
        showQuestionOverlay(Array.isArray(msg.questions) ? msg.questions : []);
        break;
      case "asksDropped":
        hideOverlay();
        break;
      case "clearMessages":
        resetTrajectory();
        sendQueue = [];
        renderSendQueue();
        resetContextUsage();
        if (messagesEl) {
          messagesEl.innerHTML = "";
        }
        assistantBubble = null;
        resetTurnState();
        logFollows = true;
        toolBlocks.clear();
        echoedMessages.clear();
        toolArgs.clear();
        execSteps.clear();
        // The blocks these described are gone with the transcript.
        appliedDiffs = [];
        // The bar is the chat's as much as its messages are. Left up, it
        // offered the last chat's edits over the next one; the host sends them
        // again when it draws the chat they belong to.
        clearPending();
        todos = [];
        todosExpanded = false;
        todosHadOpen = false;
        subagents = [];
        subagentByTask.clear();
        saUsage.clear();
        saMessages.length = 0;
        saTurnGoal = "";
        Object.assign(saLead, { startedAt: 0, endedAt: 0, calls: 0, now: "" });
        orchestraPhase = "";
        renderSubagents();
        renderTodos();
        setWorkflow("", false);
        break;
      case "trajectory":
        replaceTrajectory(msg.recorded, msg.events, msg.error, msg.unreadable);
        if (!msg.error) saRebuildFromLog(msg.events);
        break;
      case "trajectoryEvent":
        appendTrajectoryEvent(msg.event);
        break;
      case "history": {
        const list = Array.isArray(msg.messages) ? msg.messages : [];
        const renderOne = (m) => {
          if (m.role === "user") {
            appendMsg("user", m.text || "", {
              uiIndex: typeof m.uiIndex === "number" ? m.uiIndex : undefined,
              files: Array.isArray(m.files) ? m.files : undefined,
            });
          } else if (m.role === "system") {
            // A line a client kept in the chat: what a command answered, why
            // something did not go. Only the second is a failure.
            appendMsg(m.systemKind === "error" ? "error" : "system", m.text || "");
          } else {
            drawSavedAnswer(m);
          }
        };
        // Long sessions: render only the tail eagerly. Hundreds of markdown
        // bubbles + diff cards freeze the webview for seconds; older messages
        // expand on demand.
        const HISTORY_RENDER_CAP = 60;
        if (list.length > HISTORY_RENDER_CAP) {
          const hidden = list.slice(0, list.length - HISTORY_RENDER_CAP);
          const shown = list.slice(list.length - HISTORY_RENDER_CAP);
          const moreBtn = document.createElement("button");
          moreBtn.type = "button";
          moreBtn.className = "history-more";
          moreBtn.textContent = i18n("msg.show_older", { n: hidden.length });
          moreBtn.addEventListener("click", () => {
            moreBtn.remove();
            const frag = document.createDocumentFragment();
            const anchor = messagesEl?.firstChild || null;
            // Temporarily redirect appendMsg output by rendering then moving:
            // simplest correct approach — render into the live container and
            // reinsert before the previously-first node in order.
            const beforeCount = messagesEl ? messagesEl.childNodes.length : 0;
            besideRunningTurn(() => hidden.forEach(renderOne));
            if (messagesEl && anchor) {
              const added = [];
              for (let i = beforeCount; i < messagesEl.childNodes.length; i++) {
                added.push(messagesEl.childNodes[i]);
              }
              added.forEach((n) => frag.appendChild(n));
              messagesEl.insertBefore(frag, anchor);
            }
            void syncToolDiffPreviews();
          });
          messagesEl?.appendChild(moreBtn);
          shown.forEach(renderOne);
        } else {
          list.forEach(renderOne);
        }
        void syncToolDiffPreviews();
        break;
      }
      case "queueUpdate":
        sendQueue = Array.isArray(msg.items) ? msg.items : [];
        renderSendQueue();
        break;
      case "turnStart":
        beginTurn();
        noteLeadTurn("start");
        break;
      case "userInterjection":
        // A message the user sent during the turn reached the model. It goes
        // into the chat where the model got it, and what the agent does next
        // starts below it rather than streaming into the part above.
        closeAnswer();
        appendMsg("user", msg.text, {
          files: Array.isArray(msg.files) ? msg.files : undefined,
        });
        break;
      case "stepDone":
        endStep(msg.invalid === true);
        break;
      case "turnNotice":
        drawNotice(String(msg.kind || ""), String(msg.text || ""));
        break;
      case "restoreDraft":
        // Messages that never reached the turn come back to the composer
        // rather than being lost (the person stopped the turn).
        if (inputEl && typeof msg.text === "string" && msg.text) {
          inputEl.value = inputEl.value.trim() ? `${inputEl.value}\n\n${msg.text}` : msg.text;
          autoGrow();
        }
        for (const f of Array.isArray(msg.files) ? msg.files : []) {
          addFileRef(f);
        }
        updateBusyUi();
        break;
      case "userEcho": {
        saTurnGoal = String(msg.text || "");
        const el = appendMsg("user", msg.text, {
          uiIndex: typeof msg.uiIndex === "number" ? msg.uiIndex : undefined,
          files: Array.isArray(msg.files) ? msg.files : undefined,
        });
        if (el && msg.echoId) {
          echoedMessages.set(msg.echoId, el);
        }
        break;
      }
      case "userIndex": {
        // Where a message drawn by userEcho has ended up in the chat: from now
        // on it can be rewound to and branched from.
        const el = echoedMessages.get(msg.echoId);
        echoedMessages.delete(msg.echoId);
        if (el && typeof msg.uiIndex === "number") {
          addCheckpointButtons(el, msg.uiIndex);
        }
        break;
      }
      case "reasoningDelta": {
        if (typeof msg.content === "string") {
          appendReasoning(msg.content);
          followLog();
        }
        break;
      }
      case "delta":
      case "deltaSync": {
        // The answer began: the thought before it is a finished row.
        if (typeof msg.content === "string" && msg.content.trim()) {
          finalizeReasoningSummary();
        }
        if (busy) {
          busyStatusText = i18n("turn.writing");
          updateBusyUi();
        }
        const bubble = ensureAssistant();
        if (bubble && typeof msg.content === "string") {
          if (msg.type === "deltaSync") {
            streamRawText = msg.content;
          } else {
            streamRawText += msg.content;
          }
          scheduleAssistantMarkdown(
            bubble,
            sanitizeAssistantStream(stripFinalEnvelope(streamRawText))
          );
          followLog();
        }
        break;
      }
      case "attachmentPreview":
        if (msg.path) {
          openExternalFile(msg.path, false);
        } else {
          appendMsg("system", i18n("composer.cannot_open_attachment", { name: msg.name || "" }));
        }
        break;
      case "childLifecycle":
        handleChildLifecycle(msg);
        break;
      case "agentMessage":
        noteAgentMessage(msg);
        break;
      case "childActivity":
        // A subagent's own tool call, from the web host, which keeps them
        // out of the chat: the Subagents tab shows what it is doing.
        noteChildActivity(msg.taskId || "", msg.toolName || "", msg.argsRaw || "", msg.phase === "complete" ? "complete" : "start", msg.phase === "start");
        break;
      case "modeSwitched": {
        // The user approved a switch (mode_switch, plan_exit). A pinned mode
        // follows it, so the next message goes on in the mode the user chose;
        // Agent stays Agent — routing is what it is for.
        const to = MODES.find((m) => m.id === msg.to);
        if (to && modeId !== "agent") {
          modeId = to.id;
          syncModeUi();
          host.setState({ ...(host.getState() || {}), modeId });
        }
        break;
      }
      case "diffViewer":
        showDiffViewer(msg.path || "", msg.before || "", msg.after || "", msg.language || "");
        break;
      case "highlightResult": {
        const cb = highlightWaiters.get(msg.requestId || "");
        if (cb) {
          highlightWaiters.delete(msg.requestId || "");
          cb(Array.isArray(msg.lines) ? msg.lines : []);
        }
        break;
      }
      case "toolBlock":
        handleToolBlock(msg);
        break;
      case "execChunk":
        if (typeof msg.step === "number" && typeof msg.chunk === "string") {
          appendExecChunk(msg.step, msg.chunk, msg.toolCallId || "");
        }
        break;
      case "todosUpdate":
        todos = Array.isArray(msg.todos) ? msg.todos : [];
        renderTodos();
        break;
      case "stepUsage": {
        const u = msg.usage || {};
        if (msg.scope !== "child") {
          // Context gauge tracks the main agent only; worker windows differ.
          ctxState.prompt = typeof u.prompt_tokens === "number" ? u.prompt_tokens : 0;
          ctxState.completion = typeof u.completion_tokens === "number" ? u.completion_tokens : 0;
          ctxState.estimated = u.source === "estimate";
          // Measured against the model the turn ran on: the project's llm:
          // can name another one (a Lead on Claude over a local llm: model).
          if (typeof u.context_tokens === "number" && u.context_tokens > 0) {
            ctxState.limit = u.context_tokens;
          }
          if (Array.isArray(u.breakdown) && u.breakdown.length > 0) {
            ctxState.breakdown = u.breakdown;
          }
          renderContextUi();
        }
        // Live spend: each finished LLM call (planner step, worker step)
        // reports its cost here — update the chip mid-turn instead of
        // waiting for the end-of-turn turnUsage summary.
        if (typeof u.cost_usd === "number" && u.cost_usd > 0) {
          turnCostAccum += u.cost_usd;
          renderCostChip();
        }
        if (msg.scope === "child" && msg.taskId && u.source !== "estimate") noteChildUsage(msg.taskId, u);
        break;
      }
      case "turnUsage": {
        // Server total is authoritative — drop the live per-step estimate.
        turnCostAccum = 0;
        lastTurnUsage = msg.usage || null;
        if (typeof msg.sessionCost === "number" && msg.sessionCost > 0) {
          sessionCostUSD = msg.sessionCost;
        } else if (lastTurnUsage && (lastTurnUsage.cost_usd || 0) > 0) {
          sessionCostUSD += lastTurnUsage.cost_usd;
        }
        renderCostChip();
        appendTurnCostNote(lastTurnUsage);
        break;
      }
      case "credits": {
        creditsInfo = {
          supported: msg.supported === true,
          provider: msg.provider || "",
          balance: typeof msg.balance === "number" ? msg.balance : 0,
        };
        renderCostChip();
        break;
      }
      case "contextInfo": {
        const info = msg.info || {};
        if (typeof info.contextLimit === "number" && info.contextLimit > 0) {
          ctxState.limit = info.contextLimit;
        }
        if (typeof info.maxResponseTokens === "number" && info.maxResponseTokens > 0) {
          ctxState.maxResponse = info.maxResponseTokens;
        }
        renderContextUi();
        break;
      }
      case "workflowStage": {
        const st = msg.stage || {};
        const stageId = st.stage_id || st.stageId || "";
        if (msg.phase === "start") {
          if (st.name && st.name !== workflowActiveName) {
            workflowActiveName = st.name;
            workflowStages.clear();
          }
          setWorkflow(st.name || "workflow", true);
          if (stageId) {
            workflowStages.set(stageId, {
              id: stageId,
              name: stageId,
              state: "running",
              attempt: st.attempt || 0,
            });
            renderWorkflowStages();
          }
        } else if (msg.phase === "done" && stageId) {
          const slot = workflowStages.get(stageId) || {
            id: stageId,
            name: stageId,
            state: "pending",
            attempt: st.attempt || 0,
          };
          const action = (st.action || "").toLowerCase();
          if (action.startsWith("redo")) {
            slot.state = "redo";
          } else if (action === "fail") {
            slot.state = "fail";
          } else {
            slot.state = "done";
          }
          workflowStages.set(stageId, slot);
          renderWorkflowStages();
        }
        break;
      }
      case "healthStatus":
        setLspStatus(msg.lspStatus || "");
        break;
      case "systemNote":
        appendMsg("system", msg.text || "");
        break;
      case "skillsList":
        SKILL_CMDS = (Array.isArray(msg.skills) ? msg.skills : []).map((s) => ({
          cmd: "/" + (s.name || ""),
          desc: s.description || "",
        }));
        break;
      case "mentionResults": {
        const hit = inputEl ? detectPaletteQuery(inputEl.value) : null;
        if (!hit || hit.mode !== "mention" || hit.query !== (msg.query ?? "")) {
          break;
        }
        renderPalette("mention", Array.isArray(msg.files) ? msg.files : []);
        break;
      }
      case "tool": {
        const toolName = msg.toolName || "tool";
        const line = msg.done
          ? `✓ ${toolName}${msg.detail ? `: ${msg.detail}` : ""}`
          : `→ ${toolName}${msg.detail ? `: ${msg.detail}` : ""}`;
        appendMsg("tool", line);
        assistantBubble = null;
        break;
      }
      case "error":
        appendMsg("error", msg.message || "error");
        break;
      case "turnComplete":
        noteLeadTurn("end");
        closeAnswer();
        if (!msg.queuedNext) {
          setBusy(false);
        }
        if (!msg.ok) {
          setChromeHint(i18n("turn.failed"), true);
        }
        break;
      case "filesPicked": {
        if (Array.isArray(msg.files)) {
          for (const f of msg.files) {
            addFileRef(f);
          }
        }
        break;
      }
      default:
        break;
    }
  });

  /**
   * Small grey transcript note with the turn cost. In orchestra mode (or any
   * multi-model turn) each model gets its own "model $cost · N×" segment so
   * it is clear what each tier position cost.
   */
  function appendTurnCostNote(usage) {
    if (!messagesEl || !usage) {
      return;
    }
    const cost = typeof usage.cost_usd === "number" ? usage.cost_usd : 0;
    if (cost <= 0) {
      return;
    }
    const entries = Array.isArray(usage.entries) ? usage.entries : [];
    const parts = [i18n("cost.turn", { amount: formatUsd(cost) })];
    // Prompt-cache hit, when the provider reports one (Anthropic via a
    // gateway or native). Local models never set this. Without it, a long
    // Anthropic-through-OpenRouter turn that re-billed its whole transcript
    // every step looked the same as one that cached it — this is what would
    // have shown the field run's $2.18 turn was paying full price.
    const cached = typeof usage.cached_prompt_tokens === "number" ? usage.cached_prompt_tokens : 0;
    const promptTotal = typeof usage.prompt_tokens === "number" ? usage.prompt_tokens : 0;
    if (cached > 0 && promptTotal > 0) {
      parts.push(i18n("cost.turn_cache", { pct: Math.round((cached / promptTotal) * 100) }));
    }
    if (entries.length > 1 || (modeId === "orchestra" && entries.length > 0)) {
      entries.forEach((en) => {
        const calls = typeof en.calls === "number" && en.calls > 1 ? " ×" + en.calls : "";
        parts.push(shortModelName(en.model) + " " + formatUsd(en.cost_usd || 0) + calls);
      });
    }
    const el = document.createElement("div");
    el.className = "usage-note";
    el.textContent = parts.join("   ·   ");
    messagesEl.appendChild(el);
    followLog();
  }

  document.addEventListener("keydown", (e) => {
    if (!isDiffReviewKey(e)) return;
    const n = pendingState.diff.length;
    if (e.key === "ArrowUp") {
      e.preventDefault();
      diffReviewCursor = Math.max(0, diffReviewCursor - 1);
      renderPendingReviewList();
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      diffReviewCursor = Math.min(n - 1, diffReviewCursor + 1);
      renderPendingReviewList();
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      applyPendingChanges();
      return;
    }
    // Per-file decisions: keep this one, throw this one away. Everything else
    // in the turn stays pending, which is the whole point of the review list.
    if (e.key === "a" || e.key === "A") {
      e.preventDefault();
      settleSelectedPendingFile(true);
      return;
    }
    if (e.key === "x" || e.key === "X") {
      e.preventDefault();
      settleSelectedPendingFile(false);
    }
  });

  // The environment's own language is the starting point, so the first frame
  // is already right for most people; the host may correct it (a VS Code
  // setting, a saved choice) with a "uiLang" message straight after.
  setUiLang(window.__ORCH_LANG);
  applyStaticI18n();
  initModeMenu();
  initEffortMenu();
  initAccessMenu();
  syncModeUi();
  syncEffortUi();
  syncAccessUi();
  renderContextUi();
  autoGrow();
  host.postMessage({ type: "ready" });
  // Stop before any workspace, socket, permission or terminal code starts.
  // This document owns a private instance of the same transcript and timeline.
  if (demoFrame) {
    runAgentReplay();
    return;
  }

  function openAgentReplay() {
    if (document.querySelector(".studio-player")) return;
    const modal = document.createElement("dialog");
    modal.className = "studio-player";
    modal.setAttribute("aria-label", i18n("studio.demo"));
    const frame = document.createElement("iframe");
    frame.title = i18n("studio.demo");
    frame.src = "./?replay=agent&lang=" + currentUiLang();
    modal.append(frame);
    document.body.append(modal);
    const done = e => {
      if (e.source === frame.contentWindow && e.data?.type === "closeAgentReplay") modal.close();
    };
    window.addEventListener("message", done);
    modal.onclose = () => {
      window.removeEventListener("message", done);
      modal.remove();
      browserModalChanged();
    };
    modal.onclick = e => { if (e.target === modal) modal.close(); };
    modal.showModal();
    browserModalChanged();
  }

  function runAgentReplay() {
    setUiLang(new URLSearchParams(location.search).get("lang") || "");
    applyStaticI18n();
    const ru = currentUiLang() === "ru";
    const local = (en, russian) => ru ? russian : en;
    document.body.classList.add("studio-replay");
    const app = document.getElementById("app");
    const el = (tag, cls, label = "") => {
      const item = document.createElement(tag);
      item.className = cls;
      item.textContent = label;
      return item;
    };
    const button = (icon, title, run) => {
      const b = el("button", "wf-action");
      b.title = title;
      b.setAttribute("aria-label", title);
      b.innerHTML = orchIconMarkup(icon, { size: "md" });
      b.onclick = run;
      return b;
    };
    const head = el("header", "replay-bar");
    const close = () => window.parent.postMessage({type:"closeAgentReplay"}, location.origin);
    const pause = button("stop", "", toggle);
    const replay = button("reload", i18n("studio.again"), restart);
    const progress = el("progress", "replay-progress");
    const time = el("span","replay-time");
    const agents = el("span", "replay-agents");
    const timeline = document.getElementById("trajectory");
    const title = el("div", "replay-heading", i18n("chrome.view_trajectory"));
    timeline.prepend(title);
    const speed = el("button","wf-action","1×");
    let rate = 1;
    speed.title = i18n("studio.speed");
    speed.onclick = () => {
      rate = rate === 1 ? 2 : rate === 2 ? 0.5 : 1;
      speed.textContent = rate + "×";
    };
    head.append(el("strong","",i18n("studio.demo")), el("small","",i18n("studio.offline")),
      agents, time, pause, replay, speed, button("close", i18n("studio.exit"), close), progress);
    app.prepend(head);
    const steps = [];
    function at(ms, ...messages) { steps.push({ms, messages}); }
    let seq = 0;
    function trace(ms, step, data, type = "agent/event") {
      return { type:"trajectoryEvent", event: {seq:++seq, time_ms:ms, type, data:{turn_id:"sample",step,...data}} };
    }
    const before = 'function title(name) {\n  return name.trim();\n}';
    const after = 'function title(name) {\n  const label = name?.trim();\n  return label || "Untitled";\n}';
    demoFile = {path:"src/title.js", before, after};
    function call(start, end, step, name, input, output) {
      const id = name + step;
      const tool = {type:"toolBlock", toolCallId:id, toolName:name, step};
      const raw = {tool_call_id:id, tool_call_name:name};
      const argsDelta = JSON.stringify(input);
      at(start, {...tool,phase:"start"}, trace(start,step,{...raw,type:"tool_call_start"}));
      at(start+260, {...tool,phase:"update",argsDelta},
        trace(start+260,step,{...raw,type:"tool_call_delta",args_delta:argsDelta}));
      at(end, {...tool,phase:"complete",content:output},
        trace(end,step,{...raw,type:"tool_call_completed",content:output}));
    }
    const question = local("Handle blank file names and run the tests.", "Исправь обработку пустых имён файлов и запусти тесты.");
    at(0, {type:"userEcho",text:question},{type:"turnStart"},trace(0,0,{},"turn/start"));
    const intro = local("I’ll check the formatter and its tests in parallel.", "Проверю форматирование имён и тесты параллельно.");
    at(460, {type:"delta",content:intro}, trace(460,1,{type:"message_delta",content:intro}));
    call(1200, 3940, 1, "read", {path:"src/title.js"}, JSON.stringify({content:before}));
    call(1720, 3510, 1, "grep", {pattern:"title(",path:"tests"}, "tests/title.test.js");
    call(4570, 7560, 2, "edit", {path:"src/title.js",search:before,replace:after}, "{}");
    call(8120, 11000, 3, "bash", {command:"npm test"}, JSON.stringify({stdout:"PASS  tests/title.test.js\n6 passed",exit_code:0}));
    at(9800, {type:"execChunk",step:3,toolCallId:"bash3",chunk:"PASS  tests/title.test.js\n6 passed\n"},
      trace(9800,3,{chunk:"PASS  tests/title.test.js\n6 passed\n"},"exec/output_chunk"));
    const answer = local("Empty names now display as Untitled. All six tests passed.", "Для пустых имён теперь используется Untitled. Все шесть тестов прошли.");
    answer.split(" ").forEach((word,i) => {
      const ms = 11500 + i*135;
      at(ms, {type:"delta",content:word+" "}, trace(ms,4,{type:"message_delta",content:word+" "}));
    });
    const duration = 14000;
    at(duration, {type:"turnComplete",ok:true},trace(duration,4,{duration_ms:duration},"turn/end"));
    steps.sort((a,b) => a.ms - b.ms);
    const recorded = [];
    let index = 0, elapsed = 0, running = true, last = performance.now(), raf;
    progress.max = duration;
    function caption() {
      const label = i18n(running ? "studio.pause" : elapsed === duration ? "studio.again" : "studio.resume");
      pause.title = label;
      pause.setAttribute("aria-label",label);
      pause.innerHTML = running ? '<span class="replay-pause"></span>' : orchIconMarkup("play",{size:"md"});
      document.body.classList.toggle("replay-paused", !running);
    }
    function tick(now) {
      elapsed = Math.min(duration,elapsed + Math.max(0,now-last)*rate);
      last = now;
      while (index < steps.length && steps[index].ms <= elapsed) {
        for (const msg of steps[index++].messages) {
          if (msg.type !== "trajectoryEvent") {
            toRenderer(msg);
            continue;
          }
          // Live notifications drop timestamps. Replay the recorded prefix so
          // overlapping calls and completed durations keep their own times.
          recorded.push({...msg.event, seq:recorded.length + 1});
          toRenderer({type:"trajectory",recorded:true,events:recorded});
        }
      }
      progress.value = elapsed;
      time.textContent = "0:" + String(Math.floor(elapsed/1000)).padStart(2,"0") + " / 0:14";
      agents.textContent = elapsed === duration ? i18n("studio.done") :
        elapsed >= 1720 && elapsed < 3510 ? i18n("studio.parallel") : i18n("studio.running");
      if (elapsed === duration) { running = false; caption(); }
      else raf = requestAnimationFrame(tick);
    }
    function restart() {
      if (!document.getElementById("diff-viewer").classList.contains("hidden")) hideDiffViewer();
      cancelAnimationFrame(raf);
      index = elapsed = 0;
      recorded.length = 0;
      running = true;
      last = performance.now();
      toRenderer({type:"clearMessages"});
      toRenderer({type:"trajectory",recorded:true,events:[]});
      caption();
      raf = requestAnimationFrame(tick);
    }
    function toggle() {
      if (elapsed === duration) return restart();
      running = !running;
      caption();
      cancelAnimationFrame(raf);
      last = performance.now();
      if (running) raf = requestAnimationFrame(tick);
    }
    document.addEventListener("keydown", e => {
      if (e.key === "Escape" && !document.querySelector("#diff-viewer:not(.hidden)")) close();
      if (e.code === "Space" && e.target === document.body) { e.preventDefault(); toggle(); }
    });
    restart();
  }
  // Outbound: the renderer's message protocol -> JSON-RPC.
  //
  // This is the browser's half of what ui/vscode/src/chat/panel.ts does for the
  // extension. Only v1 scope is wired: chat, cancellation, sessions. Message
  // types outside that scope are acknowledged and ignored rather than dropped
  // silently — a no-op the user can see beats a control that does nothing.

  /**
   * Per-project session state. The renderer shows one project at a time, so
   * exactly one of these is "current"; the others are what a switch restores.
   * @type {Map<string, {sessionId: string, inFlightTurnId: any, turnSessionId: string, workspaceRoot: string,
   *   trustSeq: number, ignoredSettings: string[], status: string, activeChildren: Set<string>, asks: any[], llm: any, pending: Map<string, {ops: any[], diff: any[], turnPaths?: string[]}>, pendingSeq: number,
   *   ready: boolean, painting: any, untold: Map<string, any[]>, opening: any}>}
   */
  const perProject = new Map();
  let currentProjectId = "";

  /** @param {string} projectId */
  function projectState(projectId) {
    let st = perProject.get(projectId);
    if (!st) {
      st = {
        sessionId: "",
        inFlightTurnId: null,
        // The session the running turn belongs to. The person can open another
        // chat meanwhile, so it is not always sessionId, the one on screen.
        turnSessionId: "",
        workspaceRoot: "",
        // The core has given this connection its session: a turn can be sent.
        ready: false,
        trustSeq: 0,
        ignoredSettings: [],
        status: "idle",
        activeChildren: new Set(),
        // What the core asked and nobody has answered yet, oldest first; see
        // handleServerRequest.
        asks: [],
        // The core's last answer about the model and its window; see pushLLMInfo.
        llm: null,
        // Edits waiting for review, by session; see keepPending.
        pending: new Map(),
        // Counts changes to pending, so a session.get that was asked before
        // one does not undo it.
        pendingSeq: 0,
        // The history read under way, if any; see paintSession.
        painting: null,
        // What was to be said in a chat while another was open, by session; see tell.
        untold: new Map(),
        // The last session.start asked for, so an older answer is dropped.
        opening: null,
      };
      perProject.set(projectId, st);
    }
    return st;
  }

  /** @param {string} projectId */
  function forgetProjectState(projectId) {
    perProject.delete(projectId);
    forgetTurnRecords(projectId);
  }

  /** Keep the restriction on its project, outside the chat history. */
  async function refreshTrustStatus(projectId) {
    const conn = connFor(projectId);
    const state = peekProjectState(projectId);
    if (!conn || !state) return;
    const seq = ++state.trustSeq;
    let st;
    try {
      st = (await conn.send("workspace.trust_status", {})) || {};
    } catch (err) {
      return;
    }
    if (peekProjectState(projectId) !== state || state.trustSeq !== seq) return;
    state.ignoredSettings = st.enforced && !st.trusted && Array.isArray(st.ignored)
      ? st.ignored.map(key => String(key).replace(/ \(the project chose where it goes\)$/, ""))
      : [];
    if (projectId === currentProjectId) workspaceFiles.sync();
  }

  /**
   * Ask the core what the project is talking to, keep the answer with the
   * project, and tell the composer if that project is the one on screen. Kept
   * per project so a switch can repaint from the last answer at once
   * (postLLMInfo) while a fresh read is on its way.
   * @param {string} projectId
   */
  async function pushLLMInfo(projectId) {
    const conn = connFor(projectId);
    if (!conn) {
      return;
    }
    // Asked for alongside the model, not after it: the balance is a separate
    // call, and chaining it behind this await means a core that is slow to
    // answer about the model never reports a balance at all.
    void pushCredits(projectId);
    let llm;
    try {
      llm = (await conn.send("runtime.get_llm", {})) || {};
    } catch (err) {
      // The pill keeps its last label: there is nothing truer to put there.
      return;
    }
    const st = projectState(projectId);
    const maxTokens = Number(llm.max_tokens) || 0;
    st.llm = {
      model: String(llm.model || ""),
      provider: String(llm.provider || ""),
      contextLimit: contextLimitOf({ numCtx: Number(llm.num_ctx) || 0, contextTokens: Number(llm.context_tokens) || 0 }),
      maxResponseTokens: maxTokens > 0 ? maxTokens : 4096,
    };
    if (projectId === currentProjectId) {
      postLLMInfo(projectId);
    }
  }

  /**
   * The provider's account balance for the cost popover. The renderer already
   * draws the row from a "credits" message (07-events.js) — the editor host
   * sent one and the web host never did, so the popover here could only ever
   * show spend, never what is left.
   *
   * Best-effort by design: providers without a balance API (every local
   * server, plain OpenAI) answer supported=false, and the row is omitted.
   * @param {string} projectId
   */
  async function pushCredits(projectId) {
    const conn = connFor(projectId);
    if (!conn || !conn.isOpen()) {
      return;
    }
    try {
      const c = (await conn.send("runtime.credits", {})) || {};
      if (projectId !== currentProjectId) {
        return;
      }
      toRenderer({
        type: "credits",
        supported: !!c.supported,
        provider: String(c.provider || ""),
        balance: Number(c.balance) || 0,
      });
    } catch (err) {
      // No balance API, no key, or an endpoint that is down: the popover
      // simply keeps showing spend without a balance row.
    }
  }

  /**
   * The title the tab strip shows for a session, from the last session.list
   * (40-projects.js keeps it in sessionsByProject). A header message has to
   * carry it: the renderer renames the active tab from every header it gets
   * (07-events.js), and one without a title says "New chat" — over a
   * conversation that has a name.
   * @param {string} projectId @param {string} sessionId
   */
  function sessionTitleFor(projectId, sessionId) {
    const row = (sessionsByProject.get(projectId) || []).find((s) => s && s.id === sessionId);
    const title = row && typeof row.title === "string" ? row.title.trim() : "";
    return title || i18n("chrome.new_chat");
  }

  /**
   * Name the chat on screen: its tab's title and, with the core's view of the
   * session at hand, what it has cost so far.
   * @param {string} projectId @param {any=} view a session.get answer
   */
  function postSessionHeader(projectId, view) {
    const sessionId = projectState(projectId).sessionId;
    const title = view && typeof view.title === "string" ? view.title.trim() : "";
    toRenderer({
      type: "header",
      sessionId,
      title: title || sessionTitleFor(projectId, sessionId),
      ...(view ? { sessionCost: Number(view.cost_usd) || 0 } : {}),
    });
  }

  /** The composer's model and window, from the last answer. @param {string} projectId */
  function postLLMInfo(projectId) {
    const st = projectState(projectId);
    if (!st.llm) {
      return;
    }
    toRenderer({
      type: "header",
      sessionId: st.sessionId,
      title: sessionTitleFor(projectId, st.sessionId),
      model: st.llm.model,
      provider: st.llm.provider,
    });
    toRenderer({
      type: "contextInfo",
      info: {
        contextLimit: st.llm.contextLimit,
        maxResponseTokens: st.llm.maxResponseTokens,
        model: st.llm.model,
      },
    });
  }

  /**
   * A saved transcript as the renderer draws it.
   * @param {any[]} rows session.get's ui_messages, all of them: their places count
   */
  function savedMessagesOf(rows) {
    return rows
      .map((m, index) => {
        const files = (m.attachments || [])
          .filter((a) => a && (a.path || a.name))
          .map((a) => ({
            name: String(a.name || String(a.path || "").split(/[\\/]/).pop() || "file"),
            path: String(a.path || ""),
            ext: a.ext ? String(a.ext) : undefined,
            kind: a.kind === "image" ? "image" : "file",
          }));
        return savedMessage(m, index, savedText(m), files);
      })
      .filter(Boolean);
  }

  /**
   * Read a project's state without creating a record for it. The render path
   * walks every known project, and must not resurrect the records
   * forgetProjectState() deletes.
   * @param {string} projectId
   */
  function peekProjectState(projectId) {
    return perProject.get(projectId) || null;
  }

  /** The state the renderer is currently showing. */
  function current() {
    return projectState(currentProjectId);
  }

  /** @param {string} projectId */
  async function onConnected(projectId) {
    const st = projectState(projectId);
    const conn = connFor(projectId);
    try {
      // core.health is answerable before initialize — it and initialize are the
      // only two methods exempt from the gate (internal/core/rpc_handler.go:76)
      // — and it is where project_root and project_id come from.
      const health = await conn.send("core.health", {});
      st.workspaceRoot = health.workspace_root || "";
      // The version to speak: the newest in both ranges. WIRE is this page's
      // own range, generated from protocol/wire; the page used to echo
      // whatever core.health reported, which made the check mean nothing. A
      // core before v24 reports no min_protocol_version and speaks its one
      // version exactly, so asking for that version is what connects to it.
      const coreMax =
        typeof health.protocol_version === "number" ? health.protocol_version : WIRE.PROTOCOL_VERSION;
      const coreMin =
        typeof health.min_protocol_version === "number" ? health.min_protocol_version : coreMax;
      const protocolVersion = Math.min(WIRE.PROTOCOL_VERSION, coreMax);
      if (protocolVersion < WIRE.MIN_PROTOCOL_VERSION || protocolVersion < coreMin) {
        throw new Error(
          "protocol_version mismatch: this page speaks " +
            WIRE.MIN_PROTOCOL_VERSION +
            ".." +
            WIRE.PROTOCOL_VERSION +
            ", the core " +
            coreMin +
            ".." +
            coreMax +
            " — the page and the core come from different builds"
        );
      }
      await conn.send("initialize", {
        project_root: st.workspaceRoot,
        project_id: health.project_id || "",
        protocol_version: protocolVersion,
        min_protocol_version: WIRE.MIN_PROTOCOL_VERSION,
        ops_version: WIRE.OPS_VERSION,
        tools_version: WIRE.TOOLS_VERSION,
      });
      st.initialized = true;
      st.model = health.model || "";
      st.provider = health.provider || "";
      // A project off screen is only listened to. Opening a chat in its core
      // would prune its old chats and run its session hooks, which nobody
      // asked for: that waits until the project is shown.
      if (projectId !== currentProjectId && !conn.wantSession) {
        noteConnReady(projectId);
        await refreshSessionList(projectId);
      } else {
        await startShownSession(projectId, conn);
      }
    } catch (err) {
      noteHandshakeFailed(projectId, err);
    }
    // Live, or failed trying: either way the project's frame stops loading.
    noteProjectLive(projectId);
    renderProjects();
  }

  /** @param {string} projectId @param {any} err */
  function noteHandshakeFailed(projectId, err) {
    const message = String(err && err.message ? err.message : err);
    if (projectId === currentProjectId) {
      toRenderer({ type: "error", message });
    }
    projectState(projectId).status = "idle";
    noteConnFailed(projectId, message);
  }

  /**
   * Open the chat of a project that is shown, once for each connection.
   * @param {string} projectId @param {any} conn
   * @returns {Promise<void>}
   */
  function startShownSession(projectId, conn) {
    conn.starting = conn.starting || openShownSession(projectId, conn);
    return conn.starting;
  }

  /** @param {string} projectId @param {any} conn */
  async function openShownSession(projectId, conn) {
    const st = projectState(projectId);
    // A remembered id means this is a reconnect, or the chat that was asked
    // for: reopen it instead of silently starting an empty one beside it. The
    // core loads it from disk, so the history survives even a core that was
    // restarted under us.
    const wanted = st.sessionId;
    const started = await conn.send("session.start", wanted ? { session_id: wanted } : {});
    st.sessionId = started.session_id || "";
    st.ready = true;
    noteConnReady(projectId);
    const reopened = Boolean(wanted) && st.sessionId === wanted;
    // Not awaited: the pill and the gauge fill in from the core's answer
    // when it comes, and the transcript does not wait for them.
    void pushLLMInfo(projectId);
    // What "/" offers beyond the built-in commands: this workspace's own
    // skills and .claude/commands, which only the core can enumerate.
    void pushSkillCommands(projectId);
    void refreshTrustStatus(projectId);
    // Settings opened while this workspace was still coming up had nothing
    // to read from and said so; now there is. Without this the panel kept
    // that note, an empty provider list and no tool catalogue until it was
    // closed and opened again.
    if (projectId === currentProjectId && settingsPanelOpen()) {
      void pushSettingsState();
    }
    if (projectId === currentProjectId) {
      toRenderer({
        type: "header",
        model: st.model,
        provider: st.provider,
        sessionId: st.sessionId,
      });
      toRenderer({ type: "ready" });
      if (reopened) {
        // Repaint from the core rather than trust what is on screen. The
        // turn that was streaming died with the socket, so the last bubble
        // may be half a sentence; the core's own record is where the turn
        // actually got to.
        await paintSession(projectId, {
          clear: true,
          // The connection is live and usable, so say what happened and
          // leave the transcript alone.
          onError: (detail) =>
            toRenderer({ type: "systemNote", text: i18n("conn.reopen_failed", { detail }) }),
        });
      }
      // The first session of this connection: give the Trajectory pane its
      // (usually empty) log now, or it sits on "Loading trajectory…" until
      // the user switches, starts a session, or finishes a turn.
      void refreshTrajectory(projectId, conn, st.sessionId);
      await refreshSessionList(projectId);
    }
  }

  /**
   * Read the session's log and hand it to the renderer — unless the user has
   * switched projects, or to another session of the same project, while the
   * request was in flight, in which case the answer belongs to a view that is
   * no longer on screen. Same rule as the session.get repaint above and
   * refreshSessionList below.
   *
   * A failed fetch is reported as such, not as "not recorded": those are
   * different answers and the view says which.
   *
   * The session guard above is not enough on its own. Two turns back to back
   * on the *same* session issue two fetches, the core answers each in its own
   * goroutine, and nothing makes them land in order — so the older answer can
   * arrive last and paint a snapshot missing the turn that just finished. The
   * sequence number is what orders them: every fetch takes the next one, and
   * an answer whose number is no longer the project's latest is a view that
   * has already been superseded.
   * @param {string} projectId @param {any} conn @param {string} sessionId
   */
  async function refreshTrajectory(projectId, conn, sessionId) {
    if (!sessionId) {
      return;
    }
    const issuing = projectState(projectId);
    const seq = (issuing.trajSeq = (issuing.trajSeq || 0) + 1);
    // peekProjectState, not projectState: the latter lazily creates a record,
    // so a guard running after the project was forgotten would resurrect an
    // orphan entry that renderProjects then iterates past.
    const stillWanted = () => {
      const st = peekProjectState(projectId) || {};
      // The user left this project, or moved to another session of it, while
      // the request was in flight: the answer is for a view that is no longer
      // on screen. Or a later fetch for this same session has been issued,
      // which makes this one the older of two.
      return projectId === currentProjectId && st.sessionId === sessionId && st.trajSeq === seq;
    };
    try {
      const res = await conn.send("session.trajectory", { session_id: sessionId });
      if (!stillWanted()) {
        return;
      }
      toRenderer({
        type: "trajectory",
        recorded: Boolean(res && res.recorded),
        events: res && Array.isArray(res.events) ? res.events : [],
        unreadable: (res && res.unreadable) || 0,
      });
    } catch (err) {
      if (stillWanted()) {
        toRenderer({ type: "trajectory", recorded: true, events: [], error: String(err && err.message ? err.message : err) });
      }
    }
  }

  /**
   * Draw the chat this project has open: its history, the gauge, the edits
   * waiting for review, the turn running in it and what is queued behind it.
   * Every way a chat comes on screen ends here, so none of them forgets a part.
   *
   * Until the history is read the session's live events only go into its record
   * (sessionOnScreen): drawn at once they would land above the history.
   * @param {string} projectId
   * @param {{clear?: boolean, view?: any, onError?: (detail: string) => void}=} opts
   *   clear: the old transcript is still up and goes when the new one is here.
   *   view: a session.get answer already at hand ({} for a chat just made).
   * @returns {Promise<boolean>} whether the chat was drawn
   */
  async function paintSession(projectId, opts) {
    const o = opts || {};
    const st = projectState(projectId);
    const sessionId = st.sessionId;
    const paint = {};
    st.painting = paint;
    const pendingSeq = st.pendingSeq;
    let view = o.view || null;
    let failure = "";
    if (!view) {
      try {
        view = (await liveConn(projectId).send("session.get", { session_id: sessionId })) || {};
      } catch (err) {
        failure = String(err && err.message ? err.message : err);
      }
    }
    if (st.painting !== paint) {
      return false; // a newer paint of this project has taken over
    }
    st.painting = null;
    if (projectId !== currentProjectId || st.sessionId !== sessionId) {
      return false;
    }
    const running = turnRunsIn(projectId, sessionId);
    if (running) {
      toRenderer({ type: "turnInFlight", inFlight: true });
    }
    if (failure) {
      if (o.onError) {
        o.onError(failure);
      } else {
        toRenderer({ type: "error", message: failure });
      }
    }
    if (view) {
      if (o.clear) {
        toRenderer({ type: "clearMessages" });
      }
      const rec = peekTurnRecord(projectId, sessionId);
      const live = rec ? turnBelowHistory(rec, view, running) : null;
      const rows = live ? live.history : view.ui_messages || [];
      toRenderer({ type: "history", messages: savedMessagesOf(rows) });
      toRenderer({ type: "stepUsage", usage: restoredUsage(rows) });
      if (pendingSeq === st.pendingSeq) {
        const waiting = view.has_pending ? parsePendingOps(view.pending) : null;
        if (waiting) {
          keepPending(projectId, sessionId, waiting);
        } else if (!view.has_pending && !running) {
          // Settled from another window, or by a rewind.
          st.pending.delete(sessionId);
        }
      }
      if (live && live.draw) {
        if (live.echo) {
          toRenderer(rec.echo());
        }
        rec.replay().forEach((m) => toRenderer(m));
      }
    }
    postSessionHeader(projectId, view || undefined);
    if (st.pending.has(sessionId)) {
      postPending(projectId, sessionId, { restored: true });
    } else if (view && view.has_pending && pendingSeq === st.pendingSeq) {
      // A core that does not say which files (protocol 25).
      postPending(projectId, sessionId, { restored: true, unlisted: true });
    }
    for (const msg of st.untold.get(sessionId) || []) {
      toRenderer(msg);
    }
    st.untold.delete(sessionId);
    // The renderer's "turnInFlight" arm ignores the payload and always calls
    // setBusy(true) (ui/vscode/media/chat-src/07-events.js). Sending it with
    // inFlight:false would lock the composer into "Stop" on every switch to an
    // idle chat. "turnComplete" is the only message that reaches
    // setBusy(false), so an idle chat gets that. Its contract is
    // `{ ok: boolean }` (ui/vscode/src/protocol/events.ts) and a missing `ok` is
    // read as failure — arriving at an idle chat is not a failed turn, so say
    // so explicitly.
    if (!running) {
      toRenderer({ type: "turnComplete", ok: true });
    }
    // This chat's own queue; what was left from a turn that ended while another
    // was on screen goes out now.
    postSendQueue(projectId);
    if (st.inFlightTurnId === null) {
      drainSendQueue(projectId, false);
    }
    return Boolean(view);
  }

  /**
   * Make projectId the one the renderer shows. Repaints from the core rather
   * than from a buffer — session.get is what makes holding no background
   * scrollback affordable — and re-raises a prompt the project was waiting on.
   * @param {string} projectId
   */
  async function activateProject(projectId) {
    currentProjectId = projectId;
    const st = projectState(projectId);
    const conn = connFor(projectId);
    setActiveConn(conn);
    // Paint the switch now, not after the round trips below. renderProjects is
    // also what puts the start screen away, and this function does not reach
    // its closing render until session.list has answered — so a slow core left
    // the start screen covering a project that was already open and selected.
    renderProjects();

    // The pill and the gauge are the composer's, and the composer is shared by
    // every project: paint this project's model and window over the previous
    // project's now, from the last answer, and read them again in case the
    // model was changed while this project was in the background.
    postLLMInfo(projectId);
    void pushLLMInfo(projectId);
    // Each workspace has its own commands; the palette must follow the switch.
    void pushSkillCommands(projectId);

    toRenderer({ type: "clearMessages" });
    // Take the outgoing project's overlay down unconditionally, then raise this
    // project's own ask, both before any await. Leaving it up while
    // currentProjectId already names this project means the buttons on screen
    // belong to one project and the reply is resolved against another
    // (30-adapter-asks.js).
    showAsk(projectId);

    if (conn && st.initialized && !st.ready) {
      // Connected while off screen: its chat is opened now that it is shown.
      toRenderer({ type: "turnComplete", ok: true });
      postSendQueue(projectId);
      try {
        await startShownSession(projectId, conn);
      } catch (err) {
        noteHandshakeFailed(projectId, err);
      }
      renderProjects();
      return;
    }
    if (st.sessionId) {
      await paintSession(projectId);
      if (projectId !== currentProjectId) {
        return;
      }
      // Not awaited: the fetch must not hold up session.list below.
      // refreshTrajectory carries its own stale guard, so a late answer still
      // lands correctly (or is dropped) once it resolves.
      void refreshTrajectory(projectId, conn, st.sessionId);
    } else {
      // Still connecting: there is no chat to draw, only an idle composer.
      toRenderer({ type: "turnComplete", ok: true });
      postSendQueue(projectId);
    }
    await refreshSessionList(projectId);
    renderProjects();
  }

  /**
   * Same rule as sendTurn and startSession: the caller can switch projects
   * while session.list is in flight, and the result must not paint over
   * whatever project is on screen by the time it comes back.
   * @param {string} projectId
   */
  async function refreshSessionList(projectId) {
    try {
      const res = await connFor(projectId).send("session.list", {});
      // The sidebar keeps a list per project, so a late answer is still this
      // project's truth even when the user has switched away — unlike the
      // renderer message below, which paints whatever is on screen.
      noteSessionList(projectId, res.sessions || []);
      if (projectId === currentProjectId) {
        toRenderer({ type: "sessionList", sessions: res.sessions || [] });
      }
    } catch (err) {
      // A missing session list is not fatal; the chat still works. The menu
      // says so and offers to ask again.
      noteListError(projectId, err);
    }
  }

  // 07-events.js, above, has translated the page: let it be painted
  // (theme-boot.js held it).
  if (document.documentElement && document.documentElement.removeAttribute) {
    document.documentElement.removeAttribute("data-untranslated");
  }

  /**
   * The language the user chose, or "" for "follow the browser". Kept beside
   * the theme and the scale (05-prefs.js): the window's own setting, not the
   * project's and not the core's.
   */
  function savedUiLang() {
    return prefs.get("lang", "");
  }

  /**
   * Store the chosen language and tell both documents that read it: the chat
   * renderer in this page, and the settings panel in its iframe.
   * @param {string} lang
   */
  function applyUiLanguageChoice(lang, done) {
    prefs.set("lang", lang);
    // The renderer switches the catalogue when this posted message reaches it.
    // A listener added now hears it after the renderer's own, so what it
    // paints is in the new language.
    const switched = (event) => {
      if (event.data?.type !== "uiLang") return;
      window.removeEventListener?.("message", switched);
      repaintHostChrome();
      done?.();
    };
    window.addEventListener?.("message", switched);
    toRenderer({ type: "uiLang", lang });
    postToSettings({ type: "language", lang });
  }

  /**
   * Redraw the parts of the window the web host owns. Guarded because it runs
   * on a language change, which can land before the first project list has
   * arrived — and a repaint is never worth an exception on the message path.
   */
  function repaintHostChrome() {
    try {
      renderProjects();
      renderStartScreen();
      relabelGraphChrome();
    } catch (e) {
      // Nothing here is worth breaking the message that triggered it.
    }
  }

  /**
   * Say something in a chat: now if it is on screen, or else when it is next
   * drawn. For what is said once and is not in the core's history — the refusal
   * of a message, the result of a long command. By then the person can be
   * in another chat, and an answer to a question asked elsewhere is noise there.
   * @param {string} projectId @param {string} sessionId @param {any} msg
   */
  function tell(projectId, sessionId, msg) {
    if (!projectId || sessionOnScreen(projectId, sessionId)) {
      toRenderer(msg);
      return;
    }
    const st = peekProjectState(projectId);
    if (st) {
      st.untold.set(sessionId, [...(st.untold.get(sessionId) || []), msg]);
    }
  }

  /** @param {any} msg */
  function dispatchToCore(msg) {
    switch (msg.type) {
      case "ready":
        // The renderer announces itself; the socket's open handler already ran
        // the handshake. The one thing left is the language: the renderer has
        // defaulted to the browser's, and a saved choice overrides it.
        toRenderer({ type: "uiLang", lang: savedUiLang() });
        return;

      case "send":
        void sendTurn(msg);
        return;

      case "cancelTurn":
        // Stop is the button of the chat on screen: another chat's turn is
        // stopped from that chat.
        if (turnRunsIn(currentProjectId, current().sessionId)) {
          // What the person sent during the turn goes back into the composer
          // rather than out as a turn they just stopped (62-send-queue.js).
          current().stopRequested = true;
          wsNotify("$/cancelRequest", { id: current().inFlightTurnId });
        }
        return;

      case "newSession":
        void startSession(undefined);
        return;

      case "openSession":
        void startSession(msg.sessionId);
        return;

      case "deleteSession":
        // Web-only: throws the chat away, after the seconds in which it can
        // be taken back (40-projects.js).
        void deleteSession(msg.projectId || currentProjectId, msg.sessionId || "");
        return;

      case "listSessions":
        void refreshSessionList(currentProjectId);
        return;

      case "permissionReply":
      case "questionReply":
        // Answered in 30-adapter-asks.js, which owns the JSON-RPC ids.
        answerDisplayedAsk(msg);
        return;

      case "switchProject":
        void switchProject(msg.projectId || "");
        return;

      case "openProjectConnection":
        // A project that was on screen and is not now; the tests' way to one.
        ensureConn(msg.projectId || "").wantSession = true;
        return;

      case "highlightCode":
        // The diff renderer asks its host to tokenise code (04-diff-tools.js).
        // This host has no tokeniser: the lines go back plain, at once, rather
        // than as a note in the chat for every diff block.
        toRenderer({
          type: "highlightResult",
          requestId: msg.requestId || "",
          lines: (Array.isArray(msg.lines) ? msg.lines : []).map((l) =>
            String(l == null ? "" : l)
              .replace(/&/g, "&amp;")
              .replace(/</g, "&lt;")
              .replace(/>/g, "&gt;")
          ),
        });
        return;

      // A diff has a viewer of its own on this page: the renderer's
      // side-by-side panel. Pointing the click there beats a note that the
      // page has no editor — which a click on every changed file produced.
      case "openFile":
        if (msg.path) workspaceFiles.preview(msg.path);
        return;
      case "openDiff":
        toRenderer({ type: "diffViewer", path: msg.path || "", before: msg.before || "", after: msg.after || "" });
        return;

      default:
        // The composer's own messages — the model pill, the Orchestra
        // breakdown, slash commands, @-mentions, rewind, the pending bar — are
        // answered in 60-composer.js, all of them straight core RPC.
        if (handleComposerMessage(msg)) {
          return;
        }
        // What is left really does belong to a VS Code affordance this host
        // does not have: opening an editor on a file or a diff. Say so rather
        // than swallow the click.
        toRenderer({
          type: "systemNote",
          text: msg.path ? i18n("web.no_editor", { path: msg.path }) : i18n("web.no_editor_action"),
        });
    }
  }

  /**
   * The project's connection, for a call that cannot do without one.
   * @param {string} projectId
   */
  function liveConn(projectId) {
    const conn = connFor(projectId);
    if (!conn || !conn.isOpen()) {
      throw new Error(i18n(projectId ? "conn.not_connected" : "web.no_workspace"));
    }
    return conn;
  }

  /** Whether a message sent now reaches a session. @param {string} projectId */
  function chatReady(projectId) {
    const st = peekProjectState(projectId);
    const conn = connFor(projectId);
    return Boolean(st && st.ready && st.sessionId && conn && conn.isOpen());
  }

  /**
   * There is no session to send to: the socket is down, or the core behind it
   * has not opened the chat yet. The composer was emptied by the click, so the
   * words and the files go back into it, and the button back to Send. Not
   * queued: nobody knows when, or whether, the core comes back, and a message
   * that goes out by itself an hour later is a surprise.
   * @param {string} projectId @param {any} msg
   */
  function refuseSend(projectId, msg) {
    const conn = connFor(projectId);
    toRenderer({ type: "restoreDraft", text: String(msg.text || ""), files: Array.isArray(msg.files) ? msg.files : [] });
    toRenderer({ type: "systemNote", text: i18n(conn && conn.isOpen() ? "conn.send_too_early" : "conn.send_refused") });
    toRenderer({ type: "turnComplete", ok: true });
    redial(projectId);
  }

  /** Numbers the messages drawn before the core has placed them in the chat. */
  let echoSeq = 0;

  /** @param {any} msg */
  async function sendTurn(msg) {
    // Capture the id, not just the record: the user can switch projects while
    // this turn is awaiting, and everything after the await must know which
    // project it belongs to.
    const projectId = currentProjectId;
    const st = projectState(projectId);
    if (!chatReady(projectId)) {
      refuseSend(projectId, msg);
      return;
    }
    // A turn is running: the message goes to it, or waits for the next one —
    // never over it (62-send-queue.js).
    if (st.inFlightTurnId !== null) {
      void sendWhileBusy(projectId, msg);
      return;
    }
    st.stopRequested = false;
    // The session this turn belongs to: the person can open another one while
    // it runs.
    const sessionId = st.sessionId;
    // The chips on the message: files attached through the paperclip, a drop
    // or a paste (60-composer.js). Only ones with a path can go to the core —
    // it reads them from the workspace — and the echo shows the same ones.
    const files = (Array.isArray(msg.files) ? msg.files : []).filter(
      (f) => f && typeof f.path === "string" && f.path
    );
    const attachments = files.map((f) => {
      const a = { path: f.path };
      if (typeof f.name === "string" && f.name) {
        a.name = f.name;
      }
      if (f.kind === "image" || f.kind === "file") {
        a.kind = f.kind;
      }
      return a;
    });
    const echoId = "e" + ++echoSeq;
    const record = beginTurnRecord(projectId, sessionId, { text: String(msg.text || ""), files }, echoId);
    // While the chat's history is still being read, the message would land
    // above it; paintSession draws it from the record instead.
    if (!st.painting) {
      toRenderer({ type: "userEcho", echoId, text: msg.text || "", files: files.length ? files : undefined });
      toRenderer({ type: "turnStart" });
    }
    toRenderer({ type: "turnInFlight", inFlight: true });
    st.status = "working";
    renderProjects();

    // Route through this project's own connection, not whichever one is
    // active by the time this line runs — the caller can switch away while
    // earlier awaits in this function (there are none here, but see
    // activateProject/startSession) are outstanding. sendCancellable allocates
    // and sends synchronously, so the id handed back and the id in the wire
    // frame are provably the same value.
    const conn = connFor(projectId);
    // What this turn may do to our own browser, remembered on this side too:
    // the core checks it, and so does the window that owns the browser.
    browserAgentSet({
      drive: msg.allowBrowser === true && msg.allowBrowserDrive === true,
      eval: msg.allowBrowser === true && msg.allowBrowserEval === true,
    });
    const turn = conn.sendCancellable("session.message", {
      session_id: sessionId,
      content: msg.text || "",
      // The composer has offered a mode pill since it was written — Build,
      // Plan, Explore, Ask, Debug, Architecture, Agent — and this call dropped
      // it, so every turn ran in the core's default mode. Picking "Plan" in the
      // browser or the desktop app changed an icon and nothing else, which is
      // the worst shape for that particular control: the one mode a user
      // chooses specifically to stop edits happening was the one that did not
      // stop them.
      mode: msg.mode || "",
      // Access mode, as the menu describes it: "Ask" holds the turn's edits
      // for Accept/Reject, "Auto" writes them straight to disk. This host used
      // to write either way, so the Ask hint — "правки через Accept/Reject" —
      // was simply untrue here, and the one control a careful person uses to
      // keep an agent off their files did nothing. Same rule as the editor
      // (panel.ts): allowExec is what the access menu sets, and it governs
      // both the shell and the writes.
      apply: Boolean(msg.allowExec),
      // Writing to disk without a backup is not a decision this host gets to
      // make quietly: the same call in VS Code asks for one, and .orchestra.bak
      // is the only way back for a user whose files are not in git.
      backup: true,
      allow_exec: Boolean(msg.allowExec),
      // The composer's browser switch (access menu): browser.* for this turn.
      // With a browser view of our own open, those tools act on it — the page
      // the person is looking at — instead of on one the core starts.
      ...(msg.allowBrowser === true
        ? {
            allow_browser: true,
            ...(msg.allowBrowserDrive === true ? { allow_browser_drive: true } : {}),
            ...(msg.allowBrowserEval === true ? { allow_browser_eval: true } : {}),
            ...(browserPanelAvailable() ? { browser_panel: true } : {}),
          }
        : {}),
      profile: msg.profile || "",
      ...(attachments.length ? { attachments } : {}),
    });
    st.inFlightTurnId = turn.id;
    st.turnSessionId = sessionId;
    // Whether the person still looks at the chat this turn runs in. Another
    // project, or another chat of this one, must get neither its error bubble
    // nor its turnComplete.
    const onScreen = () => sessionOnScreen(projectId, sessionId);
    // turnComplete's contract is `{ ok: boolean }`, and the renderer treats a
    // missing `ok` as failure — so this must report the truth, not a constant.
    let failed = false;
    let turnResult = null;
    try {
      turnResult = await turn.done;
    } catch (err) {
      const message = reasonOf(err);
      // A stopped call answers with whatever the cancelled work said last.
      failed = !(st.stopRequested && saysCancelled(message));
      if (record.turnId && err && err.rpcCode !== undefined) {
        // The core has written why into the chat; this is the same line, live.
        showIn(projectId, sessionId, [
          ...record.interrupt(),
          ...record.notice(failed ? "error" : "info", failed ? message : "the turn was stopped"),
        ]);
      } else {
        // It never began, or the connection is gone and the chat is read anew.
        tell(
          projectId,
          sessionId,
          failed ? { type: "error", message } : { type: "systemNote", text: i18n("turn.stopped") }
        );
      }
    } finally {
      // The record and the rail always tell the truth, whichever chat is on
      // screen; only the renderer is gated.
      st.inFlightTurnId = null;
      st.activeChildren.clear();
      st.turnSessionId = "";
      // A turn stopped while it waited on the person ends with no step "done"
      // to take its prompt down, and an answer to it would go nowhere.
      dropTurnAsk(projectId, sessionId);
      renderProjects();
      // The chat moved to the top and may have been named by this turn.
      void refreshSessionList(projectId);
      if (!failed) showIn(projectId, sessionId, record.interrupt());
      // Messages sent during the turn that it never took go out next.
      const queuedNext = drainSendQueue(projectId, st.stopRequested === true, sessionId);
      if (onScreen()) {
        // What the turn actually cost, from the core's own accounting. The
        // renderer runs a live estimate per step and replaces it with this
        // when the turn ends (07-events.js, turnUsage). This host awaited the
        // result and threw it away, so the estimate was never corrected, the
        // end-of-turn cost line never appeared, and the session total stayed
        // at zero however long the conversation ran.
        if (turnResult && turnResult.usage) {
          toRenderer({
            type: "turnUsage",
            usage: turnResult.usage,
            sessionCost:
              typeof turnResult.session_cost_usd === "number" ? turnResult.session_cost_usd : undefined,
          });
        }
        toRenderer({ type: "turnInFlight", inFlight: false });
        toRenderer({ type: "turnComplete", ok: !failed, queuedNext });
        // The log is complete once session.message has returned — the core
        // closes the writer before it answers — so this replaces the live
        // rows with the recorded ones, which carry the core's own timings.
        void refreshTrajectory(projectId, conn, sessionId);
      }
    }
  }

  /** @param {string | undefined} sessionId */
  async function startSession(sessionId) {
    // Same rule as sendTurn: current() is only safe before the first await.
    // The user can switch projects while this is in flight, and everything
    // after an await must be checked against currentProjectId before it paints.
    const projectId = currentProjectId;
    const st = projectState(projectId);
    const opening = {};
    st.opening = opening;
    try {
      const conn = liveConn(projectId);
      const params = sessionId ? { session_id: sessionId } : {};
      const started = await conn.send("session.start", params);
      if (st.opening !== opening) {
        return; // the person has asked for another chat since
      }
      st.sessionId = started.session_id || "";
      if (projectId === currentProjectId) {
        toRenderer({ type: "clearMessages" });
        showAsk(projectId);
      }
      await paintSession(projectId, started.restored ? {} : { view: {} });
      // A new or reopened session cleared the view above; give it the new
      // session's log, or the "nothing yet" answer, rather than leaving it
      // on "Loading trajectory…" until the next turn ends. Not awaited, for
      // the same reason as activateProject: it must not hold up
      // refreshSessionList below, and refreshTrajectory carries its own
      // stale guard for whenever it resolves.
      void refreshTrajectory(projectId, conn, st.sessionId);
      await refreshSessionList(projectId);
    } catch (err) {
      if (projectId === currentProjectId) {
        toRenderer({ type: "error", message: String(err && err.message ? err.message : err) });
      }
    }
  }
  /**
   * The sessions' turns as this page has seen them (TurnRecord,
   * ui/vscode/src/shared/turnRecord.js).
   *
   * Kept per session and not per project: a turn goes on when the person opens
   * another chat, and its words must neither land there nor be missing from
   * its own chat afterwards.
   */

  /** @type {Map<string, TurnRecord>} */
  const turnRecords = new Map();

  /** @param {string} projectId @param {string} sessionId */
  function turnKey(projectId, sessionId) {
    return projectId + "\n" + sessionId;
  }

  /**
   * A new turn starts with an empty record.
   * @param {string} projectId @param {string} sessionId
   * @param {{text: string, files: any[]} | null} prompt what the person sent
   * @param {string=} echoId the name its message was drawn under
   */
  function beginTurnRecord(projectId, sessionId, prompt, echoId) {
    const rec = new TurnRecord(prompt, echoId || "");
    turnRecords.set(turnKey(projectId, sessionId), rec);
    return rec;
  }

  /** @param {string} projectId @param {string} sessionId @returns {TurnRecord} */
  function turnRecordFor(projectId, sessionId) {
    return turnRecords.get(turnKey(projectId, sessionId)) || beginTurnRecord(projectId, sessionId, null);
  }

  /** The record of a session's turn, without making one. @param {string} projectId @param {string} sessionId */
  function peekTurnRecord(projectId, sessionId) {
    return turnRecords.get(turnKey(projectId, sessionId)) || null;
  }

  /**
   * How a running turn fits under the history the core gave. The core writes
   * the answer as it is made, so the history has the turn so far too; it is
   * drawn from the record instead, or the next event would have nothing on
   * screen to go on in. A turn that has ended is the history's alone.
   * @param {TurnRecord} rec @param {any} view a session.get answer @param {boolean} running
   * @returns {{history: any[], draw: boolean, echo: boolean}}
   *   echo: the question itself is not in the history yet
   */
  function turnBelowHistory(rec, view, running) {
    const list = Array.isArray(view.ui_messages) ? view.ui_messages : [];
    // It ended while this view of it was on its way: the record is the newer one.
    const outran = rec.turnId !== "" && view.running_turn_id === rec.turnId;
    if (!rec.prompt || !(running || outran)) {
      return { history: list, draw: false, echo: false };
    }
    const asked = rec.questionIn(list);
    if (asked < 0) {
      return { history: list, draw: true, echo: true };
    }
    return { history: list.slice(0, asked + 1), draw: true, echo: false };
  }

  /** @param {string} projectId @param {string=} sessionId every session's when left out */
  function forgetTurnRecords(projectId, sessionId) {
    for (const key of Array.from(turnRecords.keys())) {
      if (sessionId === undefined ? key.startsWith(projectId + "\n") : key === turnKey(projectId, sessionId)) {
        turnRecords.delete(key);
      }
    }
  }

  /**
   * Draw what happened in a session, if it is the one on screen.
   * @param {string} projectId @param {string} sessionId @param {any[]} msgs
   */
  function showIn(projectId, sessionId, msgs) {
    if (sessionOnScreen(projectId, sessionId)) {
      msgs.forEach((m) => toRenderer(m));
    }
  }

  // ---- edits waiting for review -------------------------------------------
  //
  // They belong to the session whose turn staged them. The bar shows one
  // session's at a time, so every message about them names it, and the click
  // that settles them carries the name back (settlePending in 60-composer.js).

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{ops: any[], diff: any[], turnPaths?: string[]} | null} payload null: nothing waits
   */
  function keepPending(projectId, sessionId, payload) {
    const st = projectState(projectId);
    st.pendingSeq++;
    if (payload) {
      st.pending.set(sessionId, { ops: payload.ops, diff: payload.diff, turnPaths: payload.turnPaths });
    } else {
      st.pending.delete(sessionId);
    }
  }

  /**
   * @param {string} projectId @param {string} sessionId
   * @param {{restored?: boolean, unlisted?: boolean}=} how restored: the bar comes
   *   back with its chat, nothing new was staged. unlisted: the core says
   *   edits wait and this page does not know which files.
   */
  function postPending(projectId, sessionId, how) {
    const held = projectState(projectId).pending.get(sessionId) || { ops: [], diff: [] };
    toRenderer({
      type: "pendingOps",
      projectId,
      sessionId,
      payload: { ops: held.ops, diff: held.diff, applied: false, turnPaths: held.turnPaths },
      ...(how || {}),
    });
  }

  /**
   * A subagent's tool calls stay out of the chat; the Subagents tab still
   * shows what each one is doing, so they go to the renderer as
   * childActivity — the call, then its arguments when it completes.
   * @type {Map<string, {name: string, args: string, taskId: string}>}
   */
  const childToolCalls = new Map();

  /** @param {any} ev @param {"start"|"delta"|"complete"} phase @param {(m: any) => void} show */
  function forwardChildTool(ev, phase, show) {
    const id = ev.tool_call_id;
    if (!id || !ev.task_id) return;
    if (phase === "start") {
      childToolCalls.set(id, { name: ev.tool_call_name || "tool", args: "", taskId: ev.task_id });
      show({ type: "childActivity", phase: "start", taskId: ev.task_id, toolName: ev.tool_call_name || "tool", argsRaw: "" });
      return;
    }
    const call = childToolCalls.get(id);
    if (phase === "delta") {
      if (call && ev.args_delta) call.args += ev.args_delta;
      return;
    }
    childToolCalls.delete(id);
    show({
      type: "childActivity",
      phase: "complete",
      taskId: ev.task_id,
      toolName: (call && call.name) || ev.tool_call_name || "tool",
      argsRaw: (call && call.args) || "",
    });
  }

  /**
   * The session a notification belongs to. One that names none — a workflow's
   * stages — is taken for the one on screen.
   * @param {string} projectId @param {any} params
   */
  function sessionOfEvent(projectId, params) {
    return String((params && params.session_id) || "") || projectState(projectId).sessionId;
  }

  /**
   * Whether what happens in this session is drawn as it happens. Not while its
   * history is still being read (paintSession): it would land above it.
   * @param {string} projectId @param {string} sessionId
   */
  function sessionOnScreen(projectId, sessionId) {
    const st = peekProjectState(projectId);
    return Boolean(st) && projectId === currentProjectId && st.sessionId === sessionId && !st.painting;
  }

  /** Whether this page's running turn is that session's. @param {string} projectId @param {string} sessionId */
  function turnRunsIn(projectId, sessionId) {
    const st = peekProjectState(projectId);
    return Boolean(st) && st.inFlightTurnId !== null && st.turnSessionId === sessionId;
  }

  /**
   * Every notification from every connection lands here first. A session the
   * renderer is not showing contributes its state to the rail and its words to
   * its own record, and nothing to the transcript: folding one chat's text
   * into another's bubble is the bug this routing exists to prevent.
   * @param {string} projectId @param {any} msg
   */
  function noteProjectEvent(projectId, msg) {
    const st = projectState(projectId);
    const before = st.status;
    const agentsBefore = st.activeChildren.size;
    const sessionId = sessionOfEvent(projectId, msg.params);

    if (msg.method === "agent/event") {
      const ev = msg.params || {};
      noteChatStarted(projectId, sessionId);
      switch (ev.type) {
        case "child_started":
          if (ev.task_id) st.activeChildren.add(ev.task_id);
          if (st.status === "idle") st.status = "working";
          break;
        case "child_done":
          st.activeChildren.delete(ev.task_id);
          break;
        case "tool_call_start":
        case "message_delta":
        case "reasoning_delta":
          if (st.status === "idle") st.status = "working";
          break;
        case "user_message":
          // Every session's, not only the one on screen: the queue item must
          // leave whichever composer it waits in.
          if (ev.scope !== "child") {
            noteInterjectionDelivered(projectId, sessionId, ev);
          }
          break;
        case "done":
        case "error":
          // A subagent's step ending says nothing about the root turn, and
          // the root may be waiting on the person right now: clearing its ask
          // here dropped a question whose reply the core was still waiting for.
          if (ev.scope === "child") break;
          noteChatEnded(projectId, sessionId);
          // Nor does another session's turn: the prompt is this page's turn's.
          if (st.inFlightTurnId !== null && !turnRunsIn(projectId, sessionId)) break;
          // A turn can end (or error out) while a permission/question prompt
          // is still outstanding — e.g. the agent errored before the tool
          // that raised it ever got an answer (30-adapter-asks.js).
          dropTurnAsk(projectId, sessionId);
          st.activeChildren.clear();
          st.status = st.asks.length ? "asking" : "idle";
          break;
        default:
          break;
      }
    }

    handleNotification(projectId, sessionId, msg);
    return st.status !== before || agentsBefore !== st.activeChildren.size;
  }

  /** @param {string} projectId @param {string} sessionId @param {any} msg */
  function handleNotification(projectId, sessionId, msg) {
    // The record is kept whatever is on screen; only the drawing is gated.
    const onScreen = sessionOnScreen(projectId, sessionId);
    const show = (/** @type {any} */ m) => {
      if (onScreen) toRenderer(m);
    };
    // The trajectory sees the raw notification, before the chat's lossy
    // translation below: one live row per event, reconciled against the log
    // when the turn ends. Only these four methods are recorded by the core's
    // tee, so only these four are forwarded.
    if (
      msg.method === "agent/event" ||
      msg.method === "exec/output_chunk" ||
      msg.method === "workflow/stage_start" ||
      msg.method === "workflow/stage_done"
    ) {
      show({ type: "trajectoryEvent", event: { type: msg.method, data: msg.params || {} } });
    }
    if (msg.method === "exec/output_chunk") {
      const p = msg.params || {};
      // A subagent's command counts its own steps: drawn here, its output went
      // into whichever of the turn's own calls had the same number.
      if (p.scope === "child" || !p.chunk) {
        return;
      }
      turnRecordFor(projectId, sessionId).output(p).forEach(show);
      return;
    }
    // The renderer has drawn the workflow strip all along; only the extension
    // host ever fed it (panel.ts, onWorkflow). In the browser a workflow ran
    // with nothing on screen to say which stage it was on.
    if (msg.method === "workflow/stage_start" || msg.method === "workflow/stage_done") {
      show({
        type: "workflowStage",
        phase: msg.method === "workflow/stage_start" ? "start" : "done",
        stage: msg.params || {},
      });
      return;
    }
    if (msg.method !== "agent/event") {
      return;
    }
    const ev = msg.params || {};
    const isChild = ev.scope === "child";
    const rec = turnRecordFor(projectId, sessionId);

    if (isChild) {
      const phase = { tool_call_start: "start", tool_call_delta: "delta", tool_call_completed: "complete" }[ev.type];
      if (phase) forwardChildTool(ev, phase, show);
    } else {
      const drawn = rec.event(ev);
      // Drawn where its place in the send queue is settled
      // (noteInterjectionDelivered).
      if (ev.type !== "user_message") drawn.forEach(show);
    }
    const subagent = subagentMessage(ev);
    if (subagent) show(subagent);

    switch (ev.type) {
      // The checklist bar above the composer. #todos-bar, #todos-chip and
      // #todos-list are in index.src.html and the renderer draws them from a
      // todosUpdate message — this host never produced one, so the markup sat
      // there permanently empty while the agent kept a checklist nobody saw.
      case "todos_updated": {
        const message = todosMessage(ev);
        if (message) {
          rec.noteTodos(message.todos);
          show(message);
        }
        break;
      }

      // The pending-ops / diff-review bar, same story: #pending-bar and its
      // list exist in the page and the renderer listens for pendingOps /
      // pendingCleared, which nothing here ever sent. Until this case existed,
      // asking the core to withhold a turn's writes would have stranded them —
      // staged, with no bar to apply them from.
      case "pending_ops": {
        const payload = parsePendingOps(ev.data) || parsePendingOps(ev.content);
        if (payload && payload.applied) {
          // Already on disk: no bar. But the diffs in the payload are the
          // core's own before/after, and dropping them left the tool blocks
          // rebuilding a diff from the call's arguments — where a `write` has
          // no "before", so a rewritten file drew as entirely new lines.
          keepPending(projectId, sessionId, null);
          show({ type: "pendingCleared" });
          if (payload.diff.length > 0) {
            const m = { type: "appliedOps", diff: payload.diff };
            rec.noteApplied(m);
            show(m);
          }
        } else if (payload) {
          keepPending(projectId, sessionId, payload);
          if (onScreen) {
            postPending(projectId, sessionId);
          }
        }
        break;
      }

      // The context gauge under the composer.
      case "step_usage":
      case "context_estimate": {
        const message = usageMessage(ev);
        if (message) {
          if (!isChild) rec.noteUsage(message.usage);
          show(message);
        }
        break;
      }

      default:
        break;
    }
  }
  // Server-initiated requests: permission/request and question/ask.
  //
  // These are why the transport is a WebSocket. The renderer already has the
  // overlays (05b-overlays.js); this fragment is the wiring between them and
  // the JSON-RPC ids that must be answered — an unanswered id is a tool that
  // waits forever.
  //
  // An ask names the session whose turn raised it, and is put in that chat:
  // asked over another one, it reads as that one's. Elsewhere the rail says who
  // waits, and the ask comes up with its chat. One that names no session — a
  // workflow or a skill run by a command — is shown wherever the person is.

  /**
   * The ask on screen. The renderer's reply carries no project and no request
   * id, so this is the only thing that can tell who a click belongs to:
   * resolved against currentProjectId, a switch mid-prompt would answer
   * another project's.
   * @type {{projectId: string, ask: any} | null}
   */
  let displayedAsk = null;

  /** @param {string} projectId */
  function isDisplayedAskFor(projectId) {
    return Boolean(displayedAsk && displayedAsk.projectId === projectId);
  }

  /** @param {any} st a project's state @param {any} ask */
  function belongsOnScreen(st, ask) {
    return !ask.sessionId || ask.sessionId === st.sessionId;
  }

  /** Whether a chat waits for the person. @param {string} projectId @param {string} sessionId */
  function sessionAsks(projectId, sessionId) {
    const st = peekProjectState(projectId);
    // One that names no chat is put to the chat on screen, so it is that chat's.
    return Boolean(st && st.asks.some((a) => (a.sessionId || st.sessionId) === sessionId));
  }

  /**
   * Put the ask of the chat on screen on screen, and take down one that is
   * not its. To be called whenever either has changed: subagents run in
   * parallel, so a chat can have several, and the oldest goes first.
   * @param {string} projectId
   */
  function showAsk(projectId) {
    if (projectId !== currentProjectId) {
      return;
    }
    const st = projectState(projectId);
    const ask = st.asks.find((a) => belongsOnScreen(st, a)) || null;
    if (displayedAsk ? displayedAsk.ask === ask : !ask) {
      return;
    }
    if (displayedAsk) {
      toRenderer({ type: "asksDropped" });
    }
    displayedAsk = null;
    if (ask) {
      // Named first: under Auto the renderer can answer as soon as it is told.
      displayedAsk = { projectId, ask };
      toRenderer(ask.rendererMessage);
    }
  }

  /** What the rail says of a project, from what it waits for. @param {any} st */
  function askStatus(st) {
    return st.asks.length ? "asking" : st.inFlightTurnId !== null ? "working" : "idle";
  }

  /**
   * The turn that asked has ended: nobody waits on its prompts any more. Left
   * alone, they keep JSON-RPC ids nobody is waiting on, the rail shows a
   * permanent "asking" badge, and the overlay takes an answer that goes
   * nowhere.
   * @param {string} projectId @param {string} sessionId "" for what names no session
   */
  function dropTurnAsk(projectId, sessionId) {
    const st = projectState(projectId);
    st.asks = st.asks.filter((a) => a.sessionId !== sessionId);
    st.status = askStatus(st);
    showAsk(projectId);
  }

  /**
   * @param {string} projectId @param {any} msg
   */
  function handleServerRequest(projectId, msg) {
    const st = projectState(projectId);
    const params = msg.params || {};
    const ask = { id: msg.id, kind: "", sessionId: String(params.session_id || ""), rendererMessage: null };
    switch (msg.method) {
      case "permission/request":
        ask.kind = "permission";
        ask.rendererMessage = { type: "permissionRequest", request: params };
        // Auto is the person's answer whichever chat of the project they look
        // at; the renderer gives it only for the ask it is shown.
        if (projectId === currentProjectId && !belongsOnScreen(st, ask) && autoApprovesPermission(params)) {
          connFor(projectId).reply(msg.id, { approved: true, always: false });
          return;
        }
        break;
      case "question/ask":
        ask.kind = "question";
        ask.rendererMessage = { type: "questionAsk", questions: params.questions || [] };
        break;
      case "browser/call": {
        // The turn's browser.* tools, acting on the browser view this window
        // has open. No overlay and no waiting on the person: the permission
        // was given when the turn was sent, and the panel answers or refuses.
        const conn = connFor(projectId);
        void browserPanelOp(String(params.op || ""), params.params || {})
          .then((result) => conn.reply(msg.id, result || {}))
          .catch((err) => conn.reply(msg.id, { error: String((err && err.message) || err) }));
        return;
      }
      default:
        // An unknown server request must still be answered, or the core waits.
        connFor(projectId).reply(msg.id, { error: "unsupported" });
        return;
    }
    st.asks.push(ask);
    st.status = "asking";
    showAsk(projectId);
    renderProjects();
  }

  // The overlays answer through the renderer's existing messages, which
  // dispatchToCore hands here: the reply carries an id that belongs to this
  // fragment. It used to be a window "message" listener, which only the test
  // seam ever reached — in the page the renderer calls host.postMessage
  // directly, so an answered question never went back and the turn waited.
  /** @param {any} p */
  function answerDisplayedAsk(p) {
    if (!displayedAsk) {
      return; // stale click; nothing is on screen to answer
    }
    const { projectId, ask } = displayedAsk;
    const st = projectState(projectId);
    if (!st.asks.includes(ask)) {
      return; // its connection is gone; answering some other id would be worse
    }
    if (p.type === "permissionReply" && ask.kind === "permission") {
      connFor(projectId).reply(ask.id, { approved: Boolean(p.approved), always: Boolean(p.always) });
    } else if (p.type === "questionReply" && ask.kind === "question") {
      connFor(projectId).reply(ask.id, { answers: Array.isArray(p.answers) ? p.answers : [] });
    } else {
      return;
    }
    st.asks = st.asks.filter((a) => a !== ask);
    st.status = askStatus(st);
    showAsk(projectId);
    renderProjects();
  }
  // The projects module: the rail, one connection per open project, and the
  // switch between them.
  //
  // Division of labour. This fragment owns "which projects exist and which one
  // is on screen"; 10/20/30 own "what one project's session is doing". The
  // renderer is never told about more than one project's content — see
  // activateProject — which is what keeps ui/vscode/media/chat-src unchanged.

  /** @type {Map<string, any>} */
  const conns = new Map();
  /** @type {Array<any>} */
  let known = [];
  /** Each project's sessions, as last listed. @type {Map<string, Array<any>>} */
  const sessionsByProject = new Map();
  /**
   * The search over saved chats. query "" means "not searching", so the menu
   * draws its tree; hits is what the open cores found in the chats' text, null
   * while they are asked.
   * @type {{query: string, hits: Array<any>|null}}
   */
  const sessionSearch = { query: "", hits: null };

  /**
   * Full-text search across the saved chats of every open project
   * (session.search). A closed project is matched by its chats' names alone:
   * its files are not read for text, and no core is opened to look.
   * @param {string} query
   */
  async function showSessionSearch(query) {
    const q = String(query || "").trim();
    sessionSearch.query = q;
    sessionSearch.hits = null;
    if (!q) {
      renderProjects();
      return;
    }
    revealSessionList();
    const asked = [];
    for (const [projectId, conn] of conns) {
      if (!conn.isOpen()) continue;
      asked.push(
        conn
          .send("session.search", { query: q, insensitive: true, limit: 50 })
          .then((r) => ((r && Array.isArray(r.hits) ? r.hits : [])).map((h) => ({ ...h, project_id: projectId })))
          .catch(() => [])
      );
    }
    const found = (await Promise.all(asked)).flat();
    // A slow search that lands after the person typed on is not an answer.
    if (sessionSearch.query !== q) {
      return;
    }
    // One row per chat: a chat matching six times is one chat to open, and the
    // first hit carries the snippet worth showing.
    const seen = new Set();
    sessionSearch.hits = found.filter((h) => {
      const key = chatKey(h.project_id, String((h && h.session_id) || ""));
      if (!h.session_id || seen.has(key)) {
        return false;
      }
      seen.add(key);
      return true;
    });
    renderProjects();
  }

  /**
   * How each project's list was got: from its core or, for a closed one, from
   * its files (closed). partial: the server ran out of time before the end.
   * @type {Map<string, {closed: boolean, busy?: boolean, error?: string, partial?: boolean}>}
   */
  const listStates = new Map();

  /**
   * Called by refreshSessionList for every project, on screen or not, so the
   * sidebar can show a project's sessions without re-asking the core.
   * @param {string} projectId @param {Array<any>} sessions
   */
  function noteSessionList(projectId, sessions) {
    sessionsByProject.set(projectId, Array.isArray(sessions) ? sessions : []);
    listStates.set(projectId, { closed: false });
    renderProjects();
  }

  /** @param {string} projectId @param {any} err */
  function noteListError(projectId, err) {
    listStates.set(projectId, { closed: false, error: reasonOf(err) });
    renderProjects();
  }

  /**
   * Ask for a project's chats if nobody has since it was last opened or closed.
   * The project on screen is listed by its connection (10-adapter-session.js).
   * @param {string} projectId
   */
  function wantList(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry || entry.missing) return;
    const closed = entry.state === "closed";
    if (!closed && projectId === currentProjectId) return;
    const had = listStates.get(projectId);
    if (had && had.closed === closed) return;
    void loadList(projectId);
  }

  /**
   * A closed project's list comes from the server, which opens no core for it;
   * an open one's from its core.
   * @param {string} projectId
   */
  async function loadList(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry) return;
    const closed = entry.state === "closed";
    const state = { closed, busy: true };
    listStates.set(projectId, state);
    try {
      if (connInitialized(projectId)) {
        const res = (await connFor(projectId).send("session.list", {})) || {};
        noteSessionList(projectId, res.sessions || []);
        return;
      }
      // Without a socket the server answers, from the core of an open project
      // and from the files of a closed one.
      const body = await api("/api/projects/" + encodeURIComponent(projectId) + "/sessions", { method: "GET" });
      if (listStates.get(projectId) !== state) return;
      let rows = Array.isArray(body.sessions) ? body.sessions : [];
      if (body.partial) {
        // What was seen before is still there, whatever this read got to.
        const got = new Set(rows.map((r) => r.id));
        rows = rows.concat((sessionsByProject.get(projectId) || []).filter((r) => !got.has(r.id)));
      }
      sessionsByProject.set(projectId, rows);
      listStates.set(projectId, { closed, partial: Boolean(body.partial) });
      followBusy(projectId);
      renderProjects();
    } catch (err) {
      listStates.set(projectId, { closed, error: reasonOf(err) });
      renderProjects();
    }
  }

  /** Projects whose socket another window has; showing one asks for it again. */
  const heldElsewhere = new Set();

  /**
   * A chat at work in a project off screen is listened to, so that its question
   * is seen. No other project gets a socket at all.
   * @param {string} projectId
   */
  function followBusy(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry || entry.state !== "ready" || projectId === currentProjectId) return;
    if (conns.has(projectId) || heldElsewhere.has(projectId) || reconnectAttempts.has(projectId)) return;
    if (hasBusyChat(projectId)) ensureConn(projectId);
  }

  /** @param {string} projectId */
  function hasBusyChat(projectId) {
    return (sessionsByProject.get(projectId) || []).some((s) => s.status === "running" || s.status === "waiting");
  }

  /**
   * A turn of this chat ended: a row that still says it runs or waits is read
   * again.
   * @param {string} projectId @param {string} sessionId
   */
  function noteChatEnded(projectId, sessionId) {
    const row = (sessionsByProject.get(projectId) || []).find((s) => s.id === sessionId);
    if (row && (row.status === "running" || row.status === "waiting")) void refreshSessionList(projectId);
  }

  /** The chats of every open project are followed, so one that waits is seen. */
  function connectOpenProjects() {
    for (const p of known) {
      if (p.state === "ready" && p.id !== currentProjectId) wantList(p.id);
    }
  }

  /** Chats the list was read again for, so one it never names is asked for once. */
  const listedFor = new Set();

  /**
   * A turn of this chat is under way. The core writes a chat down with its
   * first message and names it after that, so a chat the list does not have
   * yet is in it from here on.
   * @param {string} projectId @param {string} sessionId
   */
  function noteChatStarted(projectId, sessionId) {
    const known = sessionsByProject.get(projectId);
    const key = projectId + "\n" + sessionId;
    if (!sessionId || !known || listedFor.has(key) || known.some((s) => s.id === sessionId)) return;
    listedFor.add(key);
    void refreshSessionList(projectId);
  }

  /**
   * When a session was last touched, in ms, or NaN. Sessions written by an
   * older core can lack updated_at, so fall back to the timestamp in the id
   * (YYYYMMDDTHHMMSS-xxxx) exactly as the session menu does.
   * @param {any} s
   */
  function sessionStamp(s) {
    const ms = Date.parse(s.updated_at || s.created_at || "");
    if (isFinite(ms)) {
      return ms;
    }
    const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})/.exec(s.id || "");
    return m ? new Date(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]).getTime() : NaN;
  }

  /** Most recently touched first, for both the sidebar and the tab strip. */
  function byRecent(a, b) {
    const x = sessionStamp(a);
    const y = sessionStamp(b);
    return (isFinite(y) ? y : 0) - (isFinite(x) ? x : 0);
  }

  /** The Conn for an open project, or null. @param {string} projectId */
  function connFor(projectId) {
    return conns.get(projectId) || null;
  }

  // ---- reconnecting -------------------------------------------------------
  //
  // A socket can drop for reasons that have nothing to do with the core: a
  // laptop sleeping, a network switching, a proxy timing out an idle
  // connection. The core is a separate process held by the registry and the
  // session is written to disk, so both are still there afterwards — which
  // makes reconnecting and reopening the same session the honest answer, and
  // "reload to start a new session" a needless loss of the conversation.

  /** Projects whose socket we are closing ourselves; their close is not a drop. */
  const closingOnPurpose = new Set();
  /** projectId → attempts so far, so the wait grows and eventually gives up. */
  const reconnectAttempts = new Map();
  /** Wait before attempt n, capped. Immediate first try: most drops are brief. */
  const RECONNECT_DELAYS_MS = [0, 500, 1000, 2000, 4000, 8000];

  /** Close a project's socket without arming the reconnect. @param {string} projectId */
  function closeConnOnPurpose(projectId) {
    const conn = conns.get(projectId);
    if (!conn) {
      return;
    }
    closingOnPurpose.add(projectId);
    reconnectAttempts.delete(projectId);
    conn.close();
    conns.delete(projectId);
  }

  /** Whether the project's core can be asked about its chats. @param {string} projectId */
  function connInitialized(projectId) {
    const conn = connFor(projectId);
    return Boolean(peekProjectState(projectId)?.initialized && conn && conn.isOpen());
  }

  /** What the server was last asked to take down, so the calls stay in order. */
  let viewChain = Promise.resolve();

  /**
   * Tell the server which of this page's sockets show their project: the others
   * give way to a window that does.
   */
  function syncViews() {
    const changed = [];
    for (const [projectId, conn] of conns) {
      const shown = projectId === currentProjectId;
      // Said once the socket is open: before that the server holds nothing.
      if (!projectId || !conn.isOpen() || conn.shown === shown) continue;
      conn.shown = shown;
      changed.push([projectId, shown]);
    }
    // What is left first: a project is never held as shown and hidden at once.
    changed.sort((a, b) => Number(a[1]) - Number(b[1]));
    for (const [projectId, shown] of changed) {
      viewChain = viewChain
        .then(() =>
          api("/api/projects/" + encodeURIComponent(projectId) + "/view", {
            method: "POST",
            body: JSON.stringify({ window: WINDOW_ID, shown }),
          })
        )
        .catch(() => {});
    }
  }

  /** A session has been started on the project's connection. @param {string} projectId */
  function noteConnReady(projectId) {
    conns.get(projectId)?.settle.resolve(conns.get(projectId));
  }

  /** The handshake failed. @param {string} projectId @param {string} reason */
  function noteConnFailed(projectId, reason) {
    const conn = conns.get(projectId);
    if (!conn) return;
    conn.failed = true;
    conn.settle.reject(new Error(reason));
  }

  /**
   * The project's connection with a session on it, dialled if there is none.
   * @param {string} projectId @returns {Promise<any>}
   */
  function readyConn(projectId) {
    if (conns.get(projectId)?.failed) closeConnOnPurpose(projectId);
    return ensureConn(projectId).ready;
  }

  /** @param {string} projectId */
  function scheduleReconnect(projectId) {
    const attempt = reconnectAttempts.get(projectId) || 0;
    if (attempt >= RECONNECT_DELAYS_MS.length) {
      // Out of tries. Say what is true — the core is not answering — rather
      // than leaving a spinner that never resolves.
      reconnectAttempts.delete(projectId);
      if (projectId === currentProjectId) {
        toRenderer({
          type: "status",
          status: "error",
          detail: i18n(hasBusyChat(projectId) ? "conn.busy_elsewhere" : "conn.lost"),
        });
      } else {
        heldElsewhere.add(projectId);
        renderProjects();
      }
      return;
    }
    reconnectAttempts.set(projectId, attempt + 1);
    if (projectId === currentProjectId) {
      toRenderer({
        type: "status",
        status: "connecting",
        detail: attempt === 0 ? i18n("conn.reconnecting") : i18n("conn.reconnecting_n", { n: attempt + 1 }),
      });
    }
    setTimeout(() => {
      // The user may have closed or switched away from the project while we
      // waited; ensureConn on a project nobody asked for would reopen it.
      if (closingOnPurpose.has(projectId) || !perProjectKnows(projectId)) {
        reconnectAttempts.delete(projectId);
        return;
      }
      if (conns.has(projectId)) {
        return; // something else already reconnected it
      }
      ensureConn(projectId);
    }, RECONNECT_DELAYS_MS[attempt]);
  }

  /**
   * Try the project's connection now rather than at the next step of the
   * waits above, or again after they ran out: the person is asking for it.
   * @param {string} projectId
   */
  function redial(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (projectId && !(entry && entry.state === "closed")) {
      ensureConn(projectId);
    }
  }

  /** Whether this project is still one the page is holding. @param {string} projectId */
  function perProjectKnows(projectId) {
    return projectId === currentProjectId || known.some((p) => p.id === projectId && p.state !== "closed");
  }

  /**
   * Create the project's connection if it has none. The handshake runs from
   * onOpen, so a caller only awaits the socket, not the session.
   * @param {string} projectId
   * @param {boolean=} shown the project is about to be put on screen
   */
  function ensureConn(projectId, shown) {
    if (shown) heldElsewhere.delete(projectId);
    const existing = conns.get(projectId);
    if (existing) {
      return existing;
    }
    const background = Boolean(projectId) && !shown && projectId !== currentProjectId;
    const handlers = {
      onOpen: (id) => {
        reconnectAttempts.delete(id);
        // The dial has told the server; syncViews says what changed since.
        conn.shown = !background;
        syncViews();
        if (id === currentProjectId) {
          setActiveConn(conn);
          toRenderer({ type: "status", status: "ok" });
        }
        void onConnected(id);
      },
      onClose: (id, code) => {
        conn.settle.reject(new Error(i18n("conn.dropped")));
        // A connection given up for a newer one has nothing left to say.
        if (conns.has(id) && conns.get(id) !== conn) {
          closingOnPurpose.delete(id);
          return;
        }
        conns.delete(id);
        keepDeleted(id);
        noteProjectLive(id);
        if (closingOnPurpose.has(id)) {
          // We closed it: the project was closed or forgotten. Nothing to
          // recover, and nothing to reconnect to.
          closingOnPurpose.delete(id);
          forgetProjectState(id);
          renderProjects();
          return;
        }
        // The socket dropped under us. The core is a separate process held by
        // the registry and the session is on disk, so both outlive this
        // socket — the conversation is recoverable, and the old behaviour
        // (forget everything, tell the user to reload into a new session)
        // threw away something that was still there.
        const st = projectState(id);
        // The turn died with the socket, whatever it had reached. Its id and
        // any outstanding prompt refer to a connection that no longer exists.
        st.ready = false;
        st.initialized = false;
        st.inFlightTurnId = null;
        st.activeChildren.clear();
        st.turnSessionId = "";
        st.asks = [];
        showAsk(id);
        forgetTurnRecords(id);
        st.status = "idle";
        // Taken over by a window that shows it: not fought for.
        if (code === 4001 && id !== currentProjectId) {
          heldElsewhere.add(id);
          reconnectAttempts.delete(id);
        } else {
          scheduleReconnect(id);
        }

        renderProjects();
      },
      onError: (id) => {
        if (id === currentProjectId) {
          toRenderer({ type: "status", status: "error", detail: "connection error" });
        }
        noteProjectLive(id);
      },
      onNotification: (id, msg) => {
        if (noteProjectEvent(id, msg)) {
          renderProjects();
        }
      },
      onServerRequest: (id, msg) => {
        handleServerRequest(id, msg);
        if (projectState(id).status === "asking") {
          notifyAsking(id);
        }
      },
    };
    const conn = createConn(projectId, handlers, background);
    conn.ready = new Promise((resolve, reject) => {
      conn.settle = { resolve, reject };
    });
    // Nobody may be waiting for it.
    conn.ready.catch(() => {});
    conns.set(projectId, conn);
    return conn;
  }

  /**
   * Show a project. A closed one is opened first; its entry in the list has
   * the path, which is what POST /api/projects takes.
   * @param {string} projectId
   */
  async function switchProject(projectId) {
    if (!projectId || projectId === currentProjectId) {
      return;
    }
    const entry = known.find((p) => p.id === projectId);
    if (entry && entry.state === "closed") {
      // Marked before the await, because this is the slow half: a closed
      // workspace has to start a core, which is a second or two of a sidebar
      // that looked like it had ignored the click.
      markRailOpening(projectId);
      // init: true, as on the start screen. A workspace in this list is one
      // the person put there; refusing it for want of a .orchestra.yml left
      // the click doing nothing but writing a note into the transcript of
      // whichever project they were still looking at.
      const opened = await openProject(entry.path, true);
      markRailOpening("");
      if (!opened) {
        return;
      }
    }
    ensureConn(projectId, true);
    await activateProject(projectId);
  }

  /**
   * Name the workspace in the chat's own header. The sidebar says which one is
   * open, but it is a column of names off to one side and can now be folded
   * away entirely — while the transcript, the tabs and the composer look the
   * same whichever project they belong to. Sending a message to the wrong
   * workspace is a real mistake and nothing on that half of the window stood
   * in its way.
   *
   * Built here rather than in the markup on purpose: everything inside #app is
   * byte-identical with the VS Code webview's, and the editor's panel always
   * has its one folder, so it has nothing to name. The element is created
   * beside the logo at runtime, which leaves that parity alone.
   */
  /**
   * Held rather than looked up: it carries no id, because check-web requires
   * every id the code reaches for to exist in index.html, and this element
   * deliberately does not — it is built at runtime precisely so the shared
   * markup stays untouched.
   * @type {any}
   */
  let chromeProjectEl = null;

  /** @type {any} */
  let skeletonEl = null;

  /**
   * Grey placeholder lines in the transcript while a workspace is coming up.
   * Built at runtime and appended to #messages, which the renderer clears
   * with its own clearMessages when the real transcript arrives — so the
   * placeholder is gone the moment there is something to show instead.
   * @param {boolean} on
   */
  function paintSkeleton(on) {
    const messages = document.getElementById("messages");
    if (!messages || !messages.appendChild) {
      return;
    }
    const attached = Boolean(skeletonEl && skeletonEl.parentNode === messages);
    if (!on) {
      if (attached && messages.removeChild) {
        messages.removeChild(skeletonEl);
      }
      return;
    }
    if (attached) {
      return;
    }
    // Only into an empty transcript: a project switched to while another was
    // on screen paints over that one's history, not under it.
    if (messages.childNodes && messages.childNodes.length > 0) {
      return;
    }
    skeletonEl = document.createElement("div");
    skeletonEl.className = "skel";
    skeletonEl.setAttribute("aria-hidden", "true");
    // Two exchanges' worth of lines: a short one on the right, a longer run
    // on the left. Widths vary so it reads as text, not as bars.
    const rows = [
      ["skel-row skel-user", "34%"],
      ["skel-row", "72%"],
      ["skel-row", "58%"],
      ["skel-row", "66%"],
      ["skel-row skel-user", "22%"],
      ["skel-row", "80%"],
      ["skel-row", "47%"],
    ];
    for (const [cls, width] of rows) {
      const row = document.createElement("div");
      row.className = cls;
      if (row.style && row.style.setProperty) {
        row.style.setProperty("--w", width);
      }
      skeletonEl.appendChild(row);
    }
    messages.appendChild(skeletonEl);
  }

  function paintChromeProject() {
    const brand = document.getElementById("chrome-brand");
    if (!brand || !brand.appendChild) {
      return;
    }
    if (!chromeProjectEl) {
      chromeProjectEl = document.createElement("span");
      chromeProjectEl.className = "chrome-project";
      brand.appendChild(chromeProjectEl);
    }
    const label = chromeProjectEl;
    // The one on screen; failing that, the one on its way, so the name is up
    // before the core is.
    const entry =
      known.find((p) => p.id === currentProjectId) ||
      known.find((p) => pendingOpenId && p.id === pendingOpenId) ||
      known.find((p) => pendingOpenPath && p.path === pendingOpenPath);
    // textContent: a folder name off disk.
    label.textContent = (entry && (entry.name || entry.path)) || "";
    label.title = (entry && entry.path) || "";
    label.hidden = !label.textContent;
    if (brand.removeAttribute && label.textContent) {
      // The brand block was decoration while it held only the logo; it names
      // the workspace now, so it stops being hidden from a screen reader.
      brand.removeAttribute("aria-hidden");
    }
  }

  /** The workspace whose core is starting, so its row can say so. */
  let railOpeningId = "";

  /** @param {string} projectId "" clears it. */
  function markRailOpening(projectId) {
    railOpeningId = projectId || "";
    renderProjects();
  }

  /**
   * Start a session in a workspace, opening its core first if it has none.
   * The add button sits on a workspace heading, and a workspace can be listed
   * with its core closed — after a reload every one of them is. Reaching
   * session.start through a connection that is not there printed
   * "Cannot read properties of null (reading 'send')" into the transcript,
   * which is the whole reason this exists rather than a bare startSession.
   * @param {string} projectId
   */
  async function newSessionIn(projectId) {
    const id = projectId || currentProjectId;
    if (!id) {
      return;
    }
    if (id !== currentProjectId) {
      await switchProject(id);
      if (id !== currentProjectId) {
        return;
      }
    }
    if (!connFor(id)) {
      // switchProject returns early for the project already on screen, so a
      // closed current workspace is opened here.
      const entry = known.find((p) => p.id === id);
      if (entry && entry.state === "closed") {
        markRailOpening(id);
        const opened = await openProject(entry.path, true);
        markRailOpening("");
        if (!opened) {
          return;
        }
      }
      ensureConn(id, true);
      await activateProject(id);
      if (!connFor(id)) {
        return;
      }
    }
    await startSession(undefined);
  }

  // ---- the HTTP half -----------------------------------------------------

  /** @param {string} path @param {any} init */
  async function api(path, init) {
    const res = await fetch(path, {
      ...(init || {}),
      headers: { "Content-Type": "application/json", ...((init && init.headers) || {}) },
    });
    if (res.status === 204) {
      return {};
    }
    let body = {};
    try {
      body = await res.json();
    } catch (e) {
      body = {};
    }
    if (!res.ok) {
      const err = new Error(humanApiError(body, res.status));
      // @ts-ignore — the caller distinguishes not_initialized from the rest.
      err.code = body.error || "";
      // @ts-ignore
      err.path = body.path || "";
      throw err;
    }
    return body;
  }

  /**
   * Turn the project API's machine code into something a person can read.
   *
   * The server answers with `error` — a code like `already_open` — and for the
   * failures that have a cause it sends the cause in `detail`. The client used
   * the code as the message and never read `detail`, so opening a project that
   * was already open said "could not open C:\work: already_open", with the
   * real explanation sitting unused in the same response.
   *
   * `err.code` keeps the raw value: callers branch on it.
   * @param {any} body @param {number} status
   */
  function humanApiError(body, status) {
    const code = String((body && body.error) || "").trim();
    const detail = String((body && body.detail) || "").trim();
    switch (code) {
      case "already_open":
        return i18n("web.err_already_open");
      case "no_such_dir":
        return i18n("web.err_no_such_dir");
      case "project_not_open":
        return i18n("web.err_project_not_open");
      case "not_initialized":
        return i18n("web.err_core_starting");
      case "clone_not_enabled":
        return i18n("web.err_clone_disabled");
      case "open_failed":
        return detail || i18n("web.err_open_failed");
      case "forget_failed":
        return detail || i18n("web.err_forget_failed");
      case "clone_failed":
        return detail || i18n("web.err_clone_failed");
      case "bad_request":
        return detail || i18n("web.err_bad_request");
    }
    return detail || code || i18n("web.err_status", { status });
  }

  /** A failure's own words. @param {any} err */
  function reasonOf(err) {
    return String((err && err.message) || err);
  }

  async function refreshProjects() {
    try {
      const body = await api("/api/projects", { method: "GET" });
      known = Array.isArray(body.projects) ? body.projects : [];
      if (currentProjectId) connectOpenProjects();
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.projects_not_listed", { reason: reasonOf(err) }),
      });
    }
    renderProjects();
  }

  /**
   * Open a folder. `init` asks the server to write .orchestra.yml first; the
   * caller only sets it after the user agreed to that.
   * @param {string} path @param {boolean} init
   * @returns {Promise<boolean>} whether the project is now open
   */
  async function openProject(path, init) {
    try {
      await api("/api/projects", {
        method: "POST",
        body: JSON.stringify({ path, init: Boolean(init) }),
      });
      await refreshProjects();
      return true;
    } catch (err) {
      // Already open is not a failure: the caller asked for this project to be
      // available and it is. Without this the start screen read 409 as a
      // refusal, fell through to the "initialise it?" path, and asked about a
      // project that was open the whole time.
      // @ts-ignore
      if (err && err.code === "already_open") {
        await refreshProjects();
        return true;
      }
      // @ts-ignore
      if (err && err.code === "not_initialized" && !init) {
        toRenderer({
          type: "systemNote",
          text: i18n("web.project_not_initialized", { path }),
        });
        return false;
      }
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_opened", { path, reason: reasonOf(err) }),
      });
      return false;
    }
  }

  /** Close a project. It stays in the list. @param {string} projectId */
  async function closeProject(projectId) {
    keepDeleted(projectId);
    closeConnOnPurpose(projectId);
    forgetProjectState(projectId);
    try {
      await api("/api/projects/" + encodeURIComponent(projectId), { method: "DELETE" });
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_closed", { reason: reasonOf(err) }),
      });
    }
    await refreshProjects();
    if (projectId === currentProjectId) {
      const next = known.find((p) => p.state === "ready" && p.id !== projectId);
      if (next) {
        await switchProject(next.id);
      }
    }
  }

  /** Close a project and drop it from the list. @param {string} projectId */
  async function forgetProject(projectId) {
    keepDeleted(projectId);
    sessionsByProject.delete(projectId);
    listStates.delete(projectId);
    closeConnOnPurpose(projectId);
    forgetProjectState(projectId);
    try {
      await api("/api/projects/" + encodeURIComponent(projectId) + "?forget=1", {
        method: "DELETE",
      });
    } catch (err) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.project_not_removed", { reason: reasonOf(err) }),
      });
    }
    await refreshProjects();
    // Same move as closeProject: forgetting the project you are looking at
    // otherwise leaves currentProjectId naming an entry that is no longer in
    // `known` and has no chip, so the window shows a project that is gone.
    if (projectId === currentProjectId) {
      const next = known.find((p) => p.state === "ready" && p.id !== projectId);
      if (next) {
        await switchProject(next.id);
      }
    }
  }
  // What can be done to a chat from the menu: open its project, rename, pin,
  // archive, delete with its seconds to undo, and the links that name a chat.

  // ---- what can be done to a chat -----------------------------------------

  /** @param {string} projectId @param {string} sessionId */
  function chatKey(projectId, sessionId) {
    return projectId + "\n" + sessionId;
  }

  /**
   * A stored chat's row says what its core last knew; what this page hears
   * itself is newer and wins.
   * @param {string} projectId @param {any} s a session.list row
   * @returns {string} "idle" | "running" | "waiting" | "interrupted"
   */
  function chatStatus(projectId, s) {
    if (sessionAsks(projectId, s.id)) return "waiting";
    if (turnRunsIn(projectId, s.id)) return "running";
    return s.status || "idle";
  }

  /** What a chat's row says of the last thing done to it. @type {Map<string, {text: string, busy: boolean}>} */
  const rowNotes = new Map();

  /**
   * The project's core, opened if it is closed. The project on screen stays on
   * screen, and nothing is set up in a folder that never was.
   * @param {string} projectId
   */
  function openCore(projectId) {
    return within(openCoreNow(projectId), OPEN_TIMEOUT_MS);
  }

  /** How long one action waits for its project to open. */
  const OPEN_TIMEOUT_MS = 30000;

  /** @param {Promise<any>} promise @param {number} ms */
  function within(promise, ms) {
    let timer;
    return Promise.race([
      promise,
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error(i18n("menu.open_timeout"))), ms);
      }),
    ]).finally(() => clearTimeout(timer));
  }

  /** @param {string} projectId */
  async function openCoreNow(projectId) {
    const entry = known.find((p) => p.id === projectId);
    if (entry && entry.state === "closed") {
      try {
        await api("/api/projects", { method: "POST", body: JSON.stringify({ path: entry.path, init: false }) });
      } catch (err) {
        // @ts-ignore
        if (err.code === "not_initialized") throw new Error(i18n("menu.not_set_up"));
        // @ts-ignore
        if (err.code !== "already_open") throw err;
      }
      await refreshProjects();
    }
    return connInitialized(projectId) ? connFor(projectId) : readyConn(projectId);
  }

  /**
   * Do something to a chat through its project's core. The row says that the
   * project is being opened, or why nothing happened.
   * @param {string} projectId @param {string} sessionId @param {(conn: any) => any} run
   * @returns {Promise<boolean>}
   */
  async function chatAction(projectId, sessionId, run) {
    const key = chatKey(projectId, sessionId);
    if (rowNotes.get(key)?.busy) return false;
    if (connInitialized(projectId)) {
      rowNotes.delete(key);
    } else {
      rowNotes.set(key, { text: i18n("menu.opening"), busy: true });
      renderProjects();
    }
    try {
      await run(await openCore(projectId));
      rowNotes.delete(key);
      return true;
    } catch (err) {
      rowNotes.set(key, { text: i18n("menu.not_done", { reason: reasonOf(err) }), busy: false });
      return false;
    } finally {
      renderProjects();
    }
  }

  /**
   * Title, pin or archive: the core keeps them, the page keeps no copy.
   * @param {string} projectId @param {string} sessionId
   * @param {{title?: string, pinned?: boolean, archived?: boolean}} patch
   */
  function setChatMeta(projectId, sessionId, patch) {
    return chatAction(projectId, sessionId, async (conn) => {
      const res = (await conn.send("session.set_meta", { session_id: sessionId, ...patch })) || {};
      if (res.meta) {
        const rows = sessionsByProject.get(projectId) || [];
        noteSessionList(projectId, rows.map((r) => (r.id === sessionId ? res.meta : r)));
      }
    });
  }

  /** @param {string} projectId @param {string} sessionId */
  async function archiveChat(projectId, sessionId) {
    if (!(await setChatMeta(projectId, sessionId, { archived: true }))) return;
    leaveChat(projectId, sessionId);
    UI.toast(i18n("menu.archived_toast"), {
      action: i18n("menu.undo"),
      onAction: () => void setChatMeta(projectId, sessionId, { archived: false }),
    });
  }

  /**
   * Move off a chat that is leaving the menu, if it is the one on screen. A
   * workspace is never left without a chat.
   * @param {string} projectId @param {string} sessionId
   */
  function leaveChat(projectId, sessionId) {
    if (projectId !== currentProjectId || projectState(projectId).sessionId !== sessionId) return;
    const next = (sessionsByProject.get(projectId) || [])
      .filter((s) => s.id !== sessionId && !s.archived && !deletions.has(chatKey(projectId, s.id)))
      .sort(byRecent)[0];
    if (next) void openSessionRow(projectId, next.id);
    else void startSession(undefined);
  }

  /** How long a deletion can be taken back. */
  const DELETE_AFTER_MS = 8000;

  /**
   * Chats the person deleted whose session.close has not been answered. Their
   * rows are not drawn; the list itself is left alone, so taking one back is
   * only forgetting it here.
   * @type {Map<string, {projectId: string, sessionId: string, title: string, running: boolean, timer: any, sent: boolean}>}
   */
  const deletions = new Map();

  /** @param {string} projectId @param {string} sessionId */
  async function deleteSession(projectId, sessionId) {
    const key = chatKey(projectId, sessionId);
    if (!projectId || !sessionId || deletions.has(key)) return;
    const shown = currentProjectId;
    // A closed project's core is opened first: the seconds to undo are not
    // spent waiting for it, and a failure leaves the chat where it was.
    if (!connInitialized(projectId) && !(await chatAction(projectId, sessionId, () => {}))) return;
    if (currentProjectId !== shown || deletions.has(key)) return;
    const row = (sessionsByProject.get(projectId) || []).find((r) => r.id === sessionId) || { id: sessionId };
    const status = chatStatus(projectId, row);
    rowNotes.delete(key);
    deletions.set(key, {
      projectId,
      sessionId,
      title: row.title || i18n("chrome.new_chat"),
      running: status === "running" || status === "waiting",
      sent: false,
      timer: setTimeout(() => void commitDelete(key), DELETE_AFTER_MS),
    });
    leaveChat(projectId, sessionId);
    renderProjects();
  }

  /** @param {string} key */
  async function commitDelete(key) {
    const d = deletions.get(key);
    if (!d) return;
    d.sent = true;
    renderProjects();
    const { projectId, sessionId } = d;
    try {
      await liveConn(projectId).send("session.close", { session_id: sessionId });
    } catch (err) {
      deletions.delete(key);
      rowNotes.set(key, { text: i18n("rail.delete_failed", { detail: reasonOf(err) }), busy: false });
      renderProjects();
      return;
    }
    deletions.delete(key);
    keepPending(projectId, sessionId, null);
    forgetTurnRecords(projectId, sessionId);
    noteSessionList(projectId, (sessionsByProject.get(projectId) || []).filter((r) => r.id !== sessionId));
    void refreshSessionList(projectId);
  }

  /** @param {string} key */
  function undoDelete(key) {
    const d = deletions.get(key);
    if (!d || d.sent) return;
    clearTimeout(d.timer);
    deletions.delete(key);
    renderProjects();
  }

  /**
   * Keep the chats whose seconds have not run out: the person moved on, or the
   * project's connection is gone.
   * @param {string=} projectId all projects when left out
   */
  function keepDeleted(projectId) {
    for (const [key, d] of deletions) {
      if (d.sent || (projectId && d.projectId !== projectId)) continue;
      clearTimeout(d.timer);
      deletions.delete(key);
    }
  }

  // ---- a link to a chat ----------------------------------------------------

  /**
   * An address this client opens. Never the one in the bar, which may carry the
   * access token.
   * @param {string} projectId @param {string} sessionId
   */
  function chatLink(projectId, sessionId) {
    return (
      location.origin + "/?project=" + encodeURIComponent(projectId) + "&chat=" + encodeURIComponent(sessionId)
    );
  }

  /**
   * A chat link pasted into the search field: the desktop window has no address
   * bar, and its port changes from one start to the next.
   * @param {string} text @returns {{projectId: string, sessionId: string} | null}
   */
  function parseChatLink(text) {
    const m = /^\s*https?:\/\/[^?\s]+\?(\S+)\s*$/.exec(text);
    if (!m) return null;
    const params = new URLSearchParams(m[1]);
    const projectId = params.get("project");
    const sessionId = params.get("chat");
    return projectId && sessionId ? { projectId, sessionId } : null;
  }

  /**
   * Show the chat a link names. A chat that is not there is said to be gone,
   * and not made anew under its old id.
   * @param {string} projectId @param {string} sessionId
   */
  async function openChatLink(projectId, sessionId) {
    if (!known.some((p) => p.id === projectId)) {
      UI.toast(i18n("menu.link_no_project"));
      return false;
    }
    // A chat about to be deleted is asked for again.
    undoDelete(chatKey(projectId, sessionId));
    try {
      if (!(await hasChat(projectId, sessionId))) {
        UI.toast(i18n("menu.link_no_chat"));
        return false;
      }
    } catch (err) {
      UI.toast(i18n("menu.not_done", { reason: reasonOf(err) }));
      return false;
    }
    await openSessionRow(projectId, sessionId);
    return true;
  }

  /**
   * Whether the project has that chat. Asked without opening a chat in its
   * core, which could prune the very one that is asked for.
   * @param {string} projectId @param {string} sessionId
   */
  async function hasChat(projectId, sessionId) {
    const named = (rows) => (Array.isArray(rows) ? rows : []).some((r) => r.id === sessionId);
    const body = await api("/api/projects/" + encodeURIComponent(projectId) + "/sessions", { method: "GET" });
    if (named(body.sessions)) return true;
    if (!body.partial) return false;
    // The files did not all fit in the server's time: the core reads them all.
    const conn = await openCore(projectId);
    const res = (await conn.send("session.list", {})) || {};
    noteSessionList(projectId, res.sessions || []);
    return named(res.sessions);
  }
  // ---- the menu: a tree of projects and their chats -------------------------
  //
  // One flat list in #project-rail-list: captions, projects, days and chats are
  // all its children, and a row's depth is its aria-level. So a chat that moves
  // to "waiting" or "pinned" is the same node in another place, with its focus
  // and its open name field. The folded menu is the strip of projects instead.
  // What is done to a row is in 42-projects-chrome.js.

  // ---- the rail ----------------------------------------------------------

  /**
   * Tell the person a chat they are not looking at needs an answer.
   *
   * Only the desktop shell can raise a Windows notification, and only because
   * capabilities/core-page.json grants this page exactly that call; in a plain
   * browser there is nothing to call and the rail's badge is the whole signal.
   * One whose prompt is on screen never notifies.
   * @param {string} projectId
   */
  function notifyAsking(projectId) {
    if (isDisplayedAskFor(projectId)) {
      return;
    }
    const entry = known.find((p) => p.id === projectId);
    const name = (entry && (entry.name || entry.path)) || projectId;
    const t = window.__TAURI__;
    if (!t || !t.notification || !t.notification.sendNotification) {
      return;
    }
    try {
      t.notification.sendNotification({
        title: "Orchestra",
        body: i18n("web.waiting_for_answer", { name }),
      });
    } catch (e) {
      // A notification that cannot be raised is not worth an error in the chat.
    }
  }

  // ---- repainting without throwing the rail away ---------------------------

  /**
   * Put `entries` under `parent`, in order, reusing the nodes already there.
   *
   * The rail repaints on every status flip, and a running turn flips status
   * constantly, so emptying the list first — which is what it used to do —
   * cost the user real things. The keyboard focus came off whatever chip they
   * were on. The chat-search box emptied mid-word: its value only reaches
   * sessionSearch after a 200 ms debounce, so a repaint inside that window
   * threw the keystrokes away. And the delete button's "click again to
   * confirm" lives in a closure, so an armed one silently disarmed.
   *
   * Matching by key keeps every node that is still wanted, along with its
   * focus, its caret, its listeners and whatever those listeners closed over.
   * Each entry renders from the node it had last time, or from nothing on the
   * first paint; a key no entry claims is removed — first, so the rows after
   * it stay where they are instead of being moved over it.
   *
   * @param {HTMLElement} parent
   * @param {{key: string, render: (existing: any) => any}[]} entries
   */
  function reconcileByKey(parent, entries) {
    const spare = new Map();
    for (const node of Array.prototype.slice.call(parent.children)) {
      const key = node.dataset && node.dataset.railKey;
      if (key) {
        spare.set(key, node);
      } else {
        // Written by something other than this function, so there is no key
        // to match it by and no way to know what it was for.
        parent.removeChild(node);
      }
    }
    const wanted = new Set(entries.map((entry) => entry.key));
    for (const [key, node] of spare) {
      if (!wanted.has(key)) {
        parent.removeChild(node);
        spare.delete(key);
      }
    }
    const focused = document.activeElement;
    let cursor = parent.firstChild;
    for (const entry of entries) {
      const node = entry.render(spare.get(entry.key) || null);
      spare.delete(entry.key);
      node.dataset.railKey = entry.key;
      if (node === cursor) {
        cursor = node.nextSibling;
        continue;
      }
      // Either new, or reused from further down the list: insertBefore moves
      // a node that already has a parent, which is what makes reordering work.
      // moveBefore, where there is one, does it without taking the node out.
      if (parent.moveBefore && node.parentNode === parent) parent.moveBefore(node, cursor);
      else parent.insertBefore(node, cursor);
    }
    if (focused && document.activeElement !== focused && parent.contains?.(focused)) {
      focused.focus({ preventScroll: true });
    }
  }

  /**
   * Reuse, or make one. Class names never change between repaints of the same
   * key, so they are written once, at birth.
   * @param {any} existing @param {string} tag @param {string} cls
   */
  function railNode(existing, tag, cls) {
    if (existing) {
      return existing;
    }
    const node = document.createElement(tag);
    node.className = cls;
    return node;
  }

  /** The one character on a tile: the first letter or digit of the name. */
  function projectGlyph(name) {
    const m = String(name || "").trim().match(/[\p{L}\p{N}]/u);
    return m ? m[0].toUpperCase() : "?";
  }

  /**
   * One workspace on the strip: a square carrying its initial, with the state
   * badge on its corner, the name under it, and the active marker on its
   * edge. Monochrome — the tiles are told apart by their labels, which is why
   * the label is always drawn. It keeps the .project-chip class and its data
   * attributes: every listener in 42-projects-chrome.js and every test is
   * bound to those.
   * @param {any} row @param {any} existing
   */
  function railProjectChip(row, existing) {
    const chip = railNode(existing, "button", "project-chip");
    chip.type = "button";
    chip.setAttribute("role", "tab");
    chip.dataset.projectId = row.id;
    chip.dataset.state = row.state;
    chip.dataset.status = row.status;
    chip.dataset.active = row.active ? "true" : "false";
    chip.setAttribute("aria-selected", row.active ? "true" : "false");
    // The label under the square is cut to the strip's width, so the tooltip
    // carries the whole name, the path, and whether the project is waiting.
    chip.setAttribute("aria-haspopup", "menu");
    chip.title =
      (row.name || "?") + "\n" + (row.path || "") + (row.status === "asking" ? i18n("rail.waiting") : "");
    chip.setAttribute("aria-label", row.name + " (" + row.status + ")");
    if (railOpeningId && row.id === railOpeningId) {
      chip.dataset.opening = "true";
    } else {
      // A chip outlives the repaint now, so the flag has to be taken off
      // again; it used to go away with the node that carried it.
      delete chip.dataset.opening;
    }
    reconcileByKey(chip, [
      {
        key: "tile",
        render: (had) => {
          const tile = railNode(had, "span", "project-tile");
          tile.setAttribute("aria-hidden", "true");
          reconcileByKey(tile, [
            {
              key: "folder",
              render: (h) => {
                const folder = railNode(h, "span", "project-folder");
                if (!h) folder.innerHTML = orchIconMarkup("folder", { size: "md" });
                return folder;
              },
            },
            {
              key: "glyph",
              render: (h) => {
                const g = railNode(h, "span", "project-glyph");
                // textContent: the name is a folder name off disk.
                g.textContent = projectGlyph(row.name);
                return g;
              },
            },
            { key: "dot", render: (h) => railNode(h, "span", "project-dot") },
          ]);
          return tile;
        },
      },
      {
        key: "label",
        render: (had) => {
          const l = railNode(had, "span", "project-label");
          l.setAttribute("aria-hidden", "true");
          // textContent: a folder name off disk.
          l.textContent = row.name || "?";
          return l;
        },
      },
      {
        key: "agents",
        render: (had) => {
          const count = railNode(had, "span", "project-agents");
          const busy = row.status === "working" || row.status === "asking";
          const n = busy ? 1 + (peekProjectState(row.id)?.activeChildren.size || 0) : 0;
          count.hidden = !busy;
          count.textContent = busy ? String(n) : "";
          count.title = i18n("studio.agents", { n });
          if (busy) chip.setAttribute("aria-label", row.name + " · " + count.title);
          return count;
        },
      },
    ]);
    return chip;
  }

  // ---- what the tree remembers ---------------------------------------------

  /** Projects unfolded or folded by hand, by id. @returns {Record<string, boolean>} */
  function unfoldedProjects() {
    try {
      return JSON.parse(prefs.get("menuOpen", "{}")) || {};
    } catch (e) {
      return {};
    }
  }

  /** The project on screen is unfolded unless it was folded. @param {string} projectId */
  function isUnfolded(projectId) {
    const kept = unfoldedProjects()[projectId];
    return kept === undefined ? projectId === currentProjectId : kept;
  }

  /** @param {string} projectId @param {boolean} on */
  function unfoldProject(projectId, on) {
    const kept = unfoldedProjects();
    kept[projectId] = on;
    prefs.set("menuOpen", JSON.stringify(kept));
    // Unfolded again, a list that failed is asked for again, and so is one that
    // no socket keeps fresh.
    if (on && (listStates.get(projectId)?.error || !conns.has(projectId))) listStates.delete(projectId);
    renderProjects();
  }

  const menuFlat = () => prefs.get("menuGroup", "projects") === "flat";
  const menuByName = () => prefs.get("menuSort", "new") === "name";

  /** How many chats a project shows before "more". */
  const CHATS_SHOWN = 5;
  /** Projects showing all their chats, for this page's life. */
  const showingAll = new Set();

  /** The chat whose name is being edited. @type {{key: string, projectId: string, sessionId: string, title: string} | null} */
  let renaming = null;

  /** Chats by when they were on screen, the latest first. @type {string[]} */
  const recentChats = [];

  // ---- the chats ------------------------------------------------------------

  /**
   * A project's chats as the menu knows them: what was listed, less what is
   * being deleted, and the one on screen or waiting that is not written down
   * yet (a chat is, with its first message).
   * @param {string} projectId
   */
  function menuChats(projectId) {
    const listed = sessionsByProject.get(projectId) || [];
    const ids = new Set(listed.map((s) => s.id));
    const chats = listed.filter((s) => s.id && !deletions.has(chatKey(projectId, s.id))).map((s) => menuChat(projectId, s, true));
    const st = peekProjectState(projectId);
    const unwritten = new Set();
    if (st) {
      if (projectId === currentProjectId && st.sessionId) unwritten.add(st.sessionId);
      for (const ask of st.asks) if (ask.sessionId) unwritten.add(ask.sessionId);
      if (st.turnSessionId) unwritten.add(st.turnSessionId);
    }
    for (const id of unwritten) {
      if (!ids.has(id) && !deletions.has(chatKey(projectId, id))) {
        chats.unshift(menuChat(projectId, { id, updated_at: new Date().toISOString() }, false));
      }
    }
    return chats;
  }

  /** @param {string} projectId @param {any} s a session.list row @param {boolean} listed */
  function menuChat(projectId, s, listed) {
    return {
      projectId,
      id: s.id,
      key: chatKey(projectId, s.id),
      title: String(s.title || "").trim() || i18n("chrome.new_chat"),
      status: chatStatus(projectId, s),
      pinned: Boolean(s.pinned),
      archived: Boolean(s.archived),
      at: sessionStamp(s),
      listed,
    };
  }

  /** @param {any} a @param {any} b */
  function menuOrder(a, b) {
    if (menuByName()) return a.title.localeCompare(b.title, currentUiLang());
    return (b.at || 0) - (a.at || 0);
  }

  /** The group of days a chat was last worked in. @param {number} at */
  function dayLabel(at) {
    if (!isFinite(at)) return i18n("menu.earlier");
    const midnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const days = Math.round((midnight(new Date()) - midnight(new Date(at))) / 86400000);
    if (days <= 0) return i18n("menu.today");
    if (days === 1) return i18n("menu.yesterday");
    return i18n(days < 7 ? "menu.this_week" : "menu.earlier");
  }

  /** The short "when" at a row's end: the time today, the date before. @param {number} at */
  function whenLabel(at) {
    if (!isFinite(at)) return "";
    const day = new Date(at);
    return day.toDateString() === new Date().toDateString()
      ? day.toLocaleTimeString(currentUiLang(), { hour: "2-digit", minute: "2-digit" })
      : day.toLocaleDateString(currentUiLang(), { day: "numeric", month: "short" });
  }

  const STATUS_WORD = { waiting: "menu.st_waiting", running: "menu.st_running", interrupted: "menu.st_interrupted" };

  /** The state a folded project shows. @param {any[]} chats @param {any} st */
  function projectStatusOf(chats, st) {
    if (chats.some((c) => c.status === "waiting") || st?.asks.length) return "waiting";
    if (chats.some((c) => c.status === "running") || st?.status === "working") return "running";
    return "";
  }

  // ---- the entries ------------------------------------------------------------

  /** Days over the chats, unless they are sorted by name. */
  function withDays(out, chats, scope, extra) {
    let last = "";
    for (const chat of chats) {
      if (!menuByName()) {
        const label = dayLabel(chat.at);
        if (label !== last) {
          last = label;
          out.push({ key: "day:" + scope + ":" + label, kind: "day", text: label });
        }
      }
      out.push({ key: "c:" + chat.key, kind: "chat", chat, ...extra });
    }
  }

  /**
   * What a project's list has to say for itself: that it is being read, could
   * not be, or is not all of it. A list that failed is never an empty one.
   */
  function listNotes(out, projectId, count) {
    const state = listStates.get(projectId);
    if (state?.busy && !count) {
      out.push({ key: "load:" + projectId, kind: "note", projectId, text: i18n("menu.loading") });
    } else if (state?.error) {
      out.push({
        key: "error:" + projectId,
        kind: "note",
        projectId,
        text: i18n("menu.list_failed", { reason: state.error }),
        action: "retry",
        label: i18n("menu.retry"),
      });
    } else if (state?.partial) {
      out.push({
        key: "partial:" + projectId,
        kind: "note",
        projectId,
        text: i18n("menu.partial"),
        action: "rest",
        label: i18n("menu.load_rest"),
      });
    }
  }

  /** The search's answer: chats whose name matches, then those whose text does. */
  function searchEntries(rows) {
    const out = [{ key: "cap:found", kind: "cap", text: i18n("menu.found") }];
    const needle = sessionSearch.query.toLocaleLowerCase();
    const seen = new Set();
    const chats = [];
    for (const row of rows) {
      wantList(row.id);
      for (const chat of menuChats(row.id)) {
        chats.push(chat);
        if (chat.title.toLocaleLowerCase().includes(needle)) {
          seen.add(chat.key);
          out.push({ key: "c:" + chat.key, kind: "chat", chat, project: row.name });
        }
      }
    }
    for (const hit of sessionSearch.hits || []) {
      const id = String(hit.session_id);
      const key = chatKey(hit.project_id, id);
      if (seen.has(key) || deletions.has(key)) continue;
      seen.add(key);
      // A hit carries no marks: the list has them.
      const listed = chats.find((c) => c.key === key);
      const chat = listed || menuChat(hit.project_id, { id, title: hit.title, updated_at: hit.updated_at }, true);
      const row = rows.find((r) => r.id === hit.project_id);
      out.push({ key: "c:" + key, kind: "chat", chat, project: row?.name || "", snippet: String(hit.snippet || "").trim() });
    }
    if (out.length === 1) {
      out.push({ key: "no-hits", kind: "note", text: i18n("rail.no_match", { q: sessionSearch.query }) });
    }
    return out;
  }

  /** @param {any[]} rows the projects, as renderProjects has them */
  function menuEntries(rows) {
    if (sessionSearch.query) return searchEntries(rows);
    const out = [];
    const all = new Map(rows.map((r) => [r.id, menuChats(r.id)]));
    const names = new Map(rows.map((r) => [r.id, r.name]));
    const every = [...all.values()].flat().sort(menuOrder);
    const waiting = every.filter((c) => c.status === "waiting");
    const pinned = every.filter((c) => c.pinned && !c.archived && c.status !== "waiting");
    // A chat is drawn once.
    const lifted = new Set([...waiting, ...pinned].map((c) => c.key));
    const rest = (chats) => chats.filter((c) => !c.archived && !lifted.has(c.key)).sort(menuOrder);
    const flatRow = (c) => ({ key: "c:" + c.key, kind: "chat", chat: c, project: names.get(c.projectId) });
    if (waiting.length) {
      out.push({ key: "cap:waiting", kind: "cap", text: i18n("menu.waiting") });
      out.push(...waiting.map(flatRow));
    }
    if (pinned.length) {
      out.push({ key: "cap:pinned", kind: "cap", text: i18n("menu.pinned") });
      out.push(...pinned.map(flatRow));
    }
    out.push({ key: "cap:all", kind: "cap", text: i18n(menuFlat() ? "studio.chats" : "menu.projects"), tools: true });
    if (menuFlat()) {
      for (const row of rows) {
        wantList(row.id);
        listNotes(out, row.id, all.get(row.id).length);
      }
      const chats = rest(every);
      if (!every.length) out.push({ key: "empty", kind: "note", text: i18n("rail.no_sessions") });
      withDays(out, chats, "flat", { flat: true });
      return out;
    }
    for (const row of rows) {
      const chats = all.get(row.id);
      const open = isUnfolded(row.id);
      out.push({ key: "p:" + row.id, kind: "project", row, open, status: projectStatusOf(chats, peekProjectState(row.id)) });
      if (!open) continue;
      if (row.missing) {
        out.push({ key: "gone:" + row.id, kind: "note", projectId: row.id, text: i18n("menu.folder_gone") });
        continue;
      }
      wantList(row.id);
      listNotes(out, row.id, chats.length);
      const here = rest(chats);
      let shown = here;
      if (!showingAll.has(row.id) && here.length > CHATS_SHOWN) {
        // The chat on screen is not one of the "more".
        const open = peekProjectState(row.id)?.sessionId;
        shown = here.filter((c, i) => i < CHATS_SHOWN || (row.active && c.id === open) || renaming?.key === c.key);
      }
      withDays(out, shown, row.id, {});
      if (shown.length < here.length) {
        out.push({ key: "more:" + row.id, kind: "more", projectId: row.id, count: here.length - shown.length });
      }
      const state = listStates.get(row.id);
      if (!chats.length && !state?.busy && !state?.error && !state?.partial) {
        out.push({ key: "empty:" + row.id, kind: "note", projectId: row.id, text: i18n("rail.no_sessions") });
      }
    }
    if (!rows.length) out.push({ key: "none", kind: "note", text: i18n("start.none") });
    return out;
  }

  // ---- the rows -----------------------------------------------------------------

  /** A button drawn as one icon of the set, out of the Tab order unless asked. */
  function iconButton(cls, icon) {
    const b = UI.el("button", cls);
    b.type = "button";
    b.tabIndex = -1;
    b.innerHTML = orchIconMarkup(icon, { size: "sm" });
    return b;
  }

  /** @param {any} node @param {string} label */
  function labelButton(node, label) {
    node.title = label;
    node.setAttribute("aria-label", label);
  }

  /** @param {any} entry */
  function makeEntry(entry) {
    switch (entry.kind) {
      case "cap": {
        const cap = UI.el("div", "mn-cap");
        cap.setAttribute("role", "presentation");
        cap.append(UI.el("span", "mn-cap-text"));
        if (entry.tools) {
          for (const [act, icon] of [["recent", "history"], ["view", "dots"], ["add-project", "plus"]]) {
            const b = iconButton("mn-tool", icon);
            b.tabIndex = 0;
            b.dataset.mnAct = act;
            cap.append(b);
          }
        }
        return cap;
      }
      case "day": {
        const day = UI.el("div", "mn-day");
        day.setAttribute("role", "presentation");
        return day;
      }
      case "project": {
        const row = UI.el("div", "mn-row mn-project");
        row.setAttribute("role", "treeitem");
        row.setAttribute("aria-level", "1");
        row.tabIndex = -1;
        const fold = UI.el("span", "mn-fold");
        fold.setAttribute("aria-hidden", "true");
        fold.innerHTML = orchIconMarkup("folder", { size: "sm" }) + orchIconMarkup("chevron-right", { size: "sm" });
        const add = iconButton("mn-new", "plus");
        add.dataset.mnAct = "new-chat";
        const more = iconButton("mn-more", "dots");
        more.setAttribute("aria-haspopup", "menu");
        // Kept by name: the trust and quality buttons come to sit between them,
        // and a child counted by its place would then be one of those.
        const parts = { title: UI.el("span", "mn-title"), state: UI.el("span", "mn-state"), add, more };
        row.append(fold, parts.title, parts.state, add, more);
        // @ts-ignore
        row.orchParts = parts;
        return row;
      }
      case "chat": {
        const row = UI.el("div", "mn-row mn-chat");
        row.setAttribute("role", "treeitem");
        row.tabIndex = -1;
        const more = iconButton("mn-more", "dots");
        more.setAttribute("aria-haspopup", "menu");
        const note = UI.el("span", "mn-row-note");
        note.setAttribute("role", "status");
        const parts = { title: UI.el("span", "mn-title"), state: UI.el("span", "mn-state"), more, note, input: null };
        row.append(parts.title, parts.state, more, note);
        // @ts-ignore
        row.orchParts = parts;
        return row;
      }
      case "more": {
        const b = UI.el("button", "mn-morerow");
        b.type = "button";
        b.dataset.mnAct = "show-all";
        return b;
      }
      default: {
        const note = UI.el("div", "mn-note");
        note.setAttribute("role", "presentation");
        note.append(UI.el("span", "mn-note-text"));
        return note;
      }
    }
  }

  /** @param {any} node @param {any} entry */
  function updateEntry(node, entry) {
    if (entry.kind === "project") return updateProjectRow(node, entry);
    if (entry.kind === "chat") return updateChatRow(node, entry);
    if (entry.kind === "day") {
      node.textContent = entry.text;
    } else if (entry.kind === "more") {
      node.dataset.projectId = entry.projectId;
      node.textContent = i18n("menu.more", { n: entry.count });
    } else if (entry.kind === "cap") {
      node.firstChild.textContent = entry.text;
      if (entry.tools) {
        const [, recent, view, add] = node.children;
        labelButton(recent, i18n("menu.recent"));
        labelButton(view, i18n("menu.view"));
        labelButton(add, i18n("rail.add_workspace"));
      }
    } else {
      node.firstChild.textContent = entry.text;
      let act = node.children[1];
      if (!entry.action) {
        act?.remove();
        return;
      }
      if (!act) {
        act = UI.el("button", "mn-note-act");
        act.type = "button";
        node.append(act);
      }
      act.dataset.mnAct = entry.action;
      act.dataset.projectId = entry.projectId;
      act.textContent = entry.label;
    }
  }

  /** @param {any} node @param {any} entry */
  function updateProjectRow(node, entry) {
    const row = entry.row;
    const { title, state, add, more } = node.orchParts;
    node.dataset.projectId = row.id;
    node.dataset.key = entry.key;
    node.setAttribute("aria-expanded", String(entry.open));
    node.dataset.closed = String(row.state === "closed");
    const opening = railOpeningId === row.id;
    const status = opening ? "" : entry.status;
    node.dataset.status = status;
    // Folder names are other people's text.
    title.textContent = row.name || "?";
    node.title = (row.name || "") + "\n" + (row.path || "");
    // A project that waits says so unfolded too: on a narrow window the menu
    // covers the chat and the panel, and this is what tells of the question.
    const marked = status === "waiting" || (status && !entry.open);
    const held = !row.active && heldElsewhere.has(row.id);
    // A question outranks where the project is: it is what needs the person.
    state.textContent = opening
      ? i18n("menu.opening_short")
      : held && status !== "waiting"
        ? i18n("menu.held_elsewhere")
        : marked
          ? i18n(STATUS_WORD[status])
          : "";
    add.dataset.projectId = row.id;
    labelButton(add, i18n("menu.new_chat_in", { name: row.name }));
    labelButton(more, i18n("menu.project_actions"));
    // What the open project says of itself stands on its row.
    for (const extra of row.active ? [workspaceFiles.trust, workspaceFiles.quality] : []) {
      if (extra && extra.parentNode !== node) node.insertBefore(extra, add);
    }
    if (!row.active) {
      for (const extra of [workspaceFiles.trust, workspaceFiles.quality]) {
        if (extra && extra.parentNode === node) extra.remove();
      }
    }
  }

  /** @param {any} node @param {any} entry */
  function updateChatRow(node, entry) {
    const chat = entry.chat;
    const note = rowNotes.get(chat.key);
    const openId = peekProjectState(chat.projectId)?.sessionId || "";
    const active = chat.projectId === currentProjectId && chat.id === openId;
    const flat = Boolean(entry.project);
    const editing = renaming?.key === chat.key;
    node.dataset.key = entry.key;
    node.dataset.projectId = chat.projectId;
    node.dataset.sessionId = chat.id;
    node.setAttribute("aria-level", flat || entry.flat ? "1" : "2");
    node.setAttribute("aria-selected", String(active));
    if (active) node.setAttribute("aria-current", "page");
    else node.removeAttribute("aria-current");
    // A repaint happens at every turn of status; three hundred rows that did
    // not change are left alone.
    const when = whenLabel(chat.at);
    const sig = JSON.stringify([chat.title, chat.status, chat.archived, chat.pinned, chat.listed, when, entry.project, entry.snippet, note, editing, currentUiLang()]);
    if (node.orchSig === sig) return;
    node.orchSig = sig;
    node.dataset.status = chat.status;
    node.dataset.archived = String(chat.archived);
    const parts = node.orchParts;
    const { title, state, more } = parts;
    if (editing && !parts.input) {
      parts.input = renameField();
      node.insertBefore(parts.input, title);
    } else if (!editing && parts.input) {
      parts.input.remove();
      parts.input = null;
    }
    title.hidden = editing;
    title.textContent = chat.title;
    node.title = chat.title + (entry.project ? " — " + entry.project : "") + (entry.snippet ? "\n" + entry.snippet : "");
    state.textContent = chat.archived
      ? i18n("menu.in_archive")
      : STATUS_WORD[chat.status]
        ? i18n(STATUS_WORD[chat.status])
        : when;
    // Not `hidden`: an unused button still has its gap, and without it the
    // "when" of this row would stand further right than every other row's.
    more.dataset.off = String(!chat.listed);
    labelButton(more, i18n("menu.chat_actions"));
    const line = parts.note;
    line.textContent = note?.text || entry.snippet || "";
    line.hidden = !line.textContent;
    node.dataset.busy = String(Boolean(note?.busy));
  }

  // ---- drawing --------------------------------------------------------------------

  /** The project on screen when the menu was drawn last. */
  let drawnProject = "";

  /** One row of the tree takes Tab; the arrows move from there. */
  function placeTabStop(list) {
    const items = list.querySelectorAll ? Array.from(list.querySelectorAll('[role="treeitem"]')) : [];
    if (!items.length) return;
    const stop =
      items.find((n) => n === document.activeElement || n.contains(document.activeElement)) ||
      items.find((n) => n.tabIndex === 0) ||
      items.find((n) => n.getAttribute("aria-current") === "page") ||
      items[0];
    for (const n of items) n.tabIndex = n === stop ? 0 : -1;
  }

  /** The deletions that can still be taken back, each with its own button. */
  function drawUndo() {
    const host = document.getElementById("mn-undo");
    if (!host) return;
    const open = [...deletions].filter(([, d]) => !d.sent);
    UI.list(
      host,
      open,
      ([key]) => key,
      () => {
        const line = UI.el("div", "mn-undo-line");
        const b = UI.el("button", "mn-undo-act");
        b.type = "button";
        line.append(UI.el("span", "mn-undo-text"), b);
        return line;
      },
      (line, [key, d]) => {
        const [text, b] = line.children;
        text.textContent = i18n(d.running ? "menu.deleted_running" : "menu.deleted", { title: d.title });
        text.title = text.textContent;
        b.textContent = i18n("menu.undo");
        b.dataset.key = key;
      }
    );
  }

  /**
   * Repaint the rail and tell the renderer what the list looks like. The
   * renderer message exists for the tests and for any future consumer; the
   * rail's own DOM is written here because it is web-only.
   */
  function renderProjects() {
    const rows = known.map((p) => {
      const st = peekProjectState(p.id);
      return {
        id: p.id,
        name: p.name || p.path,
        path: p.path,
        state: p.state,
        missing: Boolean(p.missing),
        status: p.state === "closed" || !st ? "closed" : st.status,
        active: p.id === currentProjectId,
        // -1 from the server means "could not read in time", which the rail
        // shows as no number rather than as none.
        sessions: typeof p.sessions === "number" ? p.sessions : -1,
      };
    });
    toRenderer({ type: "projectList", projects: rows });
    orchestraMark.show(rows.map((r) => r.status));
    // Before the early return below: the editor's webview has neither a rail
    // nor a start screen, and syncStartScreen is a no-op there, but the web
    // host must not skip it just because the rail is missing.
    syncStartScreen();
    workspaceFiles.sync();
    panel.sync();

    paintChromeProject();

    // A chat left to be deleted stays if the person goes elsewhere.
    if (drawnProject !== currentProjectId) {
      if (drawnProject) keepDeleted();
      drawnProject = currentProjectId;
    }
    syncViews();
    const openId = currentProjectId ? peekProjectState(currentProjectId)?.sessionId || "" : "";
    if (openId) {
      const key = chatKey(currentProjectId, openId);
      if (recentChats[0] !== key) {
        const at = recentChats.indexOf(key);
        if (at >= 0) recentChats.splice(at, 1);
        recentChats.unshift(key);
      }
    }

    // The strip: one tile per workspace, in the registry's own order.
    const strip = document.getElementById("project-strip");
    if (strip) {
      reconcileByKey(
        strip,
        rows.map((row) => ({ key: "chip:" + row.id, render: (had) => railProjectChip(row, had) }))
      );
    }

    const list = document.getElementById("project-rail-list");
    if (!list) {
      return;
    }
    const search = document.getElementById("mn-search");
    if (search && document.activeElement !== search && search.value !== sessionSearch.query) {
      search.value = sessionSearch.query;
    }
    UI.list(list, menuEntries(rows), (e) => e.key, makeEntry, updateEntry);
    placeTabStop(list);
    drawUndo();
  }

  /**
   * Put this workspace's chats in front of the user. On the web that is the
   * sidebar — the header's "all sessions" button is hidden here, because the
   * rail is where the list lives — so unfold the rail and scroll to the chat
   * on screen. Answers false where there is no
   * rail (the editor's webview), so the caller can fall back to the button.
   */
  function revealSessionList() {
    const list = document.getElementById("project-rail-list");
    if (!list || !currentProjectId) {
      return false;
    }
    showRail(true);
    if (!isUnfolded(currentProjectId)) unfoldProject(currentProjectId, true);
    else renderProjects();
    const active = list.querySelector ? list.querySelector('[aria-current="page"]') : null;
    if (active && active.scrollIntoView) {
      active.scrollIntoView({ block: "nearest" });
    }
    return true;
  }
  // ---- input, appearance and the sidebar's width -----------------------------
  //
  // Split out of 40-projects.js, which had grown to 2035 lines carrying four
  // jobs behind comment banners. The bundler concatenates these fragments
  // numerically into one IIFE, so everything 40 declares is in scope here and
  // the startup block still runs last.

  // ---- input -------------------------------------------------------------

  /**
   * The scale chat.css puts on :root above 2600px, or 1. Read back rather
   * than duplicated here so the breakpoints stay in one file.
   */
  function rootZoom() {
    try {
      const z = parseFloat(window.getComputedStyle(document.documentElement).zoom);
      return isFinite(z) && z > 0 ? z : 1;
    } catch (e) {
      // No getComputedStyle (the adapter tests' stub) means no zoom either.
      return 1;
    }
  }

  // ---- menus -----------------------------------------------------------------

  /**
   * A menu at `anchor`, through the kit (04-ui-kit.js), worked with the arrows.
   * An item runs after the menu has closed and given the focus back, so what it
   * focuses keeps it.
   * @param {any} anchor
   * @param {Array<{label?: string, hint?: string, icon?: string, run?: () => void, danger?: boolean, checked?: boolean, cap?: string, sep?: boolean}>} items
   */
  function openMenu(anchor, items) {
    const menu = UI.el("div", "mn-menu");
    menu.setAttribute("role", "menu");
    const buttons = [];
    let popup = null;
    for (const item of items) {
      if (item.sep) {
        menu.append(UI.el("hr", "mn-menu-line"));
        continue;
      }
      if (item.cap) {
        menu.append(UI.el("div", "mn-menu-cap", item.cap));
        continue;
      }
      const b = UI.el("button", item.danger ? "mn-item mn-item-danger" : "mn-item");
      b.type = "button";
      const checked = item.checked !== undefined;
      b.setAttribute("role", checked ? "menuitemradio" : "menuitem");
      if (checked) b.setAttribute("aria-checked", String(item.checked));
      const icon = UI.el("span", "mn-item-icon");
      if (item.icon) icon.innerHTML = orchIconMarkup(item.icon, { size: "sm" });
      else if (item.checked) icon.innerHTML = orchIconMarkup("check", { size: "sm" });
      const text = UI.el("span", "mn-item-text", item.label);
      if (item.hint) text.append(UI.el("small", "", item.hint));
      b.append(icon, text);
      b.addEventListener("click", () => {
        popup?.close();
        item.run?.();
      });
      buttons.push(b);
      menu.append(b);
    }
    menu.addEventListener("keydown", (ev) => {
      const at = buttons.indexOf(document.activeElement);
      const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[ev.key];
      if (to === undefined) {
        // Tab would walk out of a menu that stays open.
        if (ev.key === "Tab") popup?.close();
        return;
      }
      ev.preventDefault();
      buttons[(to + buttons.length) % buttons.length]?.focus();
    });
    popup = UI.popup(anchor, menu);
    (buttons.find((b) => b.getAttribute("aria-checked") === "true") || buttons[0])?.focus();
  }

  /** @param {string} projectId @param {any} anchor */
  function openProjectMenu(projectId, anchor) {
    const entry = known.find((p) => p.id === projectId);
    if (!entry) return;
    const items = [];
    if (!entry.missing) {
      items.push({ label: i18n("chrome.new_chat"), icon: "plus", run: () => startChatIn(projectId) });
      if (projectId !== currentProjectId) {
        items.push({ label: i18n("menu.open_project"), icon: "folder", run: () => void switchProject(projectId) });
      }
    }
    if (entry.state !== "closed") {
      items.push({ label: i18n("rail.close_project"), icon: "close", run: () => void closeProject(projectId) });
    }
    items.push({
      label: i18n("rail.forget_project"),
      hint: i18n("menu.forget_hint"),
      icon: "trash",
      run: () => void forgetProject(projectId),
    });
    openMenu(anchor, items);
  }

  /** @param {string} projectId @param {string} sessionId @param {any} anchor */
  function openChatMenu(projectId, sessionId, anchor) {
    const chat = menuChats(projectId).find((c) => c.id === sessionId);
    // A chat with no message yet is not written down: there is nothing to mark.
    if (!chat || !chat.listed) return;
    openMenu(anchor, [
      { label: i18n("menu.rename"), icon: "write", run: () => startRename(projectId, sessionId) },
      {
        label: i18n(chat.pinned ? "menu.unpin" : "menu.pin"),
        icon: "pin",
        run: () => void setChatMeta(projectId, sessionId, { pinned: !chat.pinned }),
      },
      {
        label: i18n(chat.archived ? "menu.unarchive" : "menu.archive"),
        icon: "archive",
        run: () =>
          void (chat.archived
            ? setChatMeta(projectId, sessionId, { archived: false })
            : archiveChat(projectId, sessionId)),
      },
      { label: i18n("menu.copy_link"), icon: "copy", run: () => void copyChatLink(projectId, sessionId) },
      { sep: true },
      { label: i18n("menu.delete"), icon: "trash", danger: true, run: () => void deleteSession(projectId, sessionId) },
    ]);
  }

  /** @param {string} projectId @param {string} sessionId */
  async function copyChatLink(projectId, sessionId) {
    try {
      await navigator.clipboard.writeText(chatLink(projectId, sessionId));
      UI.toast(i18n("menu.link_copied"));
    } catch (e) {
      UI.toast(i18n("menu.link_not_copied"));
    }
  }

  function openViewMenu(anchor) {
    const set = (key, value) => () => {
      prefs.set(key, value);
      renderProjects();
    };
    openMenu(anchor, [
      { cap: i18n("menu.show") },
      { label: i18n("menu.by_projects"), checked: !menuFlat(), run: set("menuGroup", "projects") },
      { label: i18n("menu.one_list"), checked: menuFlat(), run: set("menuGroup", "flat") },
      { cap: i18n("menu.order") },
      { label: i18n("menu.newest"), checked: !menuByName(), run: set("menuSort", "new") },
      { label: i18n("menu.by_name"), checked: menuByName(), run: set("menuSort", "name") },
      { sep: true },
      {
        label: i18n("menu.fold_all"),
        icon: "chevron-up",
        run: () => {
          prefs.set("menuOpen", JSON.stringify(Object.fromEntries(known.map((p) => [p.id, false]))));
          showingAll.clear();
          renderProjects();
        },
      },
    ]);
  }

  // ---- recent chats ----------------------------------------------------------

  /** The open list of recent chats. @type {{rows: any[], close: () => void, held: boolean} | null} */
  let recentList = null;

  /**
   * The chats last on screen, then the latest of the rest.
   * @param {any} anchor
   * @param {boolean} held opened by Ctrl+Tab: letting Ctrl go picks
   */
  function openRecent(anchor, held) {
    const chats = known.flatMap((p) => menuChats(p.id)).filter((c) => !c.archived);
    const rank = (c) => {
      const at = recentChats.indexOf(c.key);
      return at < 0 ? recentChats.length : at;
    };
    chats.sort((a, b) => rank(a) - rank(b) || (b.at || 0) - (a.at || 0));
    const shown = chats.slice(0, 9);
    const box = UI.el("div", "mn-menu mn-recent");
    box.setAttribute("role", "menu");
    box.setAttribute("aria-label", i18n("menu.recent"));
    box.append(UI.el("div", "mn-menu-cap", i18n("menu.recent")));
    const rows = shown.map((chat) => {
      const b = UI.el("button", "mn-item");
      b.type = "button";
      b.setAttribute("role", "menuitem");
      const text = UI.el("span", "mn-item-text", chat.title);
      text.append(UI.el("small", "", known.find((p) => p.id === chat.projectId)?.name || ""));
      b.append(text);
      b.title = chat.title;
      b.addEventListener("click", () => {
        popup.close();
        void openChatRow(chat.projectId, chat.id);
      });
      box.append(b);
      return b;
    });
    if (!rows.length) box.append(UI.el("div", "mn-menu-cap", i18n("rail.no_sessions")));
    box.addEventListener("keydown", (ev) => {
      const step = ev.key === "ArrowDown" ? 1 : ev.key === "ArrowUp" ? -1 : 0;
      if (!step) return;
      ev.preventDefault();
      moveRecent(step);
    });
    const popup = UI.popup(anchor, box, { onClose: () => (recentList = null) });
    recentList = { rows, close: popup.close, held };
    // Ctrl+Tab once goes to the chat before this one.
    rows[held && rows.length > 1 ? 1 : 0]?.focus();
  }

  function moveRecent(step) {
    const rows = recentList?.rows;
    if (!rows?.length) return;
    const at = rows.indexOf(document.activeElement);
    rows[(at + step + rows.length) % rows.length].focus();
  }

  if (document.addEventListener) {
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Tab" || !ev.ctrlKey || ev.altKey || ev.metaKey) return;
      // The search field: it does not scroll away, and there is room under it.
      const anchor = document.getElementById("mn-search");
      if (!anchor || !currentProjectId) return;
      ev.preventDefault();
      if (recentList) return moveRecent(ev.shiftKey ? -1 : 1);
      showRail(true);
      openRecent(anchor, true);
    });
    document.addEventListener("keyup", (ev) => {
      if (ev.key !== "Control" || !recentList?.held) return;
      const picked = document.activeElement;
      if (recentList.rows.includes(picked)) picked.click();
    });
  }

  // ---- renaming in place -----------------------------------------------------

  /** @param {string} projectId @param {string} sessionId */
  function startRename(projectId, sessionId) {
    const chat = menuChats(projectId).find((c) => c.id === sessionId);
    if (!chat || !chat.listed) return;
    renaming = { key: chat.key, projectId, sessionId, title: chat.title };
    renderProjects();
    const input = document.getElementById("project-rail-list")?.querySelector(".mn-rename");
    input?.focus();
    input?.select?.();
  }

  /** The name field of a row. Its text is the person's until it is left. */
  function renameField() {
    const input = UI.el("input", "mn-rename");
    input.type = "text";
    input.value = renaming.title;
    input.setAttribute("aria-label", i18n("menu.rename_label"));
    input.addEventListener("keydown", (ev) => {
      if (ev.isComposing) return;
      ev.stopPropagation();
      if (ev.key === "Enter" || ev.key === "Escape") {
        ev.preventDefault();
        endRename(input, ev.key === "Enter", true);
      }
    });
    input.addEventListener("click", (ev) => ev.stopPropagation());
    // A repaint may take the row away and put it back in one go: only a field
    // that is still without the focus afterwards was left.
    input.addEventListener("blur", () =>
      queueMicrotask(() => {
        if (document.activeElement !== input) endRename(input, true, false);
      })
    );
    return input;
  }

  /** @param {any} input @param {boolean} save @param {boolean} refocus */
  function endRename(input, save, refocus) {
    const was = renaming;
    if (!was || !input.isConnected) return;
    renaming = null;
    const title = String(input.value || "").trim();
    const row = input.parentNode;
    renderProjects();
    if (refocus) row?.focus?.();
    if (save && title && title !== was.title) {
      void setChatMeta(was.projectId, was.sessionId, { title }).then((done) => {
        // The header of the chat on screen carries its name.
        if (done && was.projectId === currentProjectId) postSessionHeader(was.projectId);
      });
    }
  }

  // ---- clicks and keys --------------------------------------------------------

  /** @param {string} projectId */
  function startChatIn(projectId) {
    void newSessionIn(projectId);
    if (railAlone()) panel.showChat();
  }

  /** @param {string} projectId @param {string} sessionId */
  async function openChatRow(projectId, sessionId) {
    if (railAlone()) panel.showChat();
    await openSessionRow(projectId, sessionId);
  }

  /** What a click or Enter on a row does. @param {any} row */
  function activateRow(row) {
    const projectId = row.dataset.projectId || "";
    if (row.dataset.sessionId) {
      void openChatRow(projectId, row.dataset.sessionId);
    } else {
      unfoldProject(projectId, row.getAttribute("aria-expanded") !== "true");
    }
  }

  /** The buttons of the tree that are not rows. */
  const TREE_ACTIONS = {
    "add-project": () => void addProject(),
    view: (b) => openViewMenu(b),
    recent: (b) => openRecent(b, false),
    "new-chat": (b) => startChatIn(b.dataset.projectId || ""),
    "show-all": (b) => {
      showingAll.add(b.dataset.projectId);
      renderProjects();
    },
    retry: (b) => void loadList(b.dataset.projectId),
    rest: (b) => void loadRest(b.dataset.projectId),
  };

  /** A closed project's core reads all of its chats, without a time limit. */
  async function loadRest(projectId) {
    listStates.set(projectId, { closed: false, busy: true });
    renderProjects();
    try {
      await openCore(projectId);
    } catch (err) {
      noteListError(projectId, err);
      return;
    }
    await loadList(projectId);
  }

  /** @param {any} row @param {any} [anchor] */
  function openRowMenu(row, anchor) {
    const projectId = row.dataset.projectId || "";
    if (row.dataset.sessionId) openChatMenu(projectId, row.dataset.sessionId, anchor || row);
    else openProjectMenu(projectId, anchor || row);
  }

  const treeEl = document.getElementById("project-rail-list");
  if (treeEl && treeEl.addEventListener) {
    treeEl.addEventListener("click", (ev) => {
      const act = ev.target?.closest?.("[data-mn-act]");
      if (act) {
        TREE_ACTIONS[act.dataset.mnAct]?.(act);
        return;
      }
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row) return;
      const more = ev.target.closest(".mn-more");
      if (more) openRowMenu(row, more);
      // The trust and the quality buttons of the open project are their own.
      else if (!ev.target.closest("button, input")) activateRow(row);
    });
    treeEl.addEventListener("contextmenu", (ev) => {
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row || ev.target.closest("input")) return;
      ev.preventDefault?.();
      openRowMenu(row);
    });
    treeEl.addEventListener("keydown", (ev) => {
      const row = ev.target?.closest?.('[role="treeitem"]');
      if (!row || ev.target !== row || ev.ctrlKey || ev.altKey || ev.metaKey) return;
      const items = Array.from(treeEl.querySelectorAll('[role="treeitem"]'));
      const at = items.indexOf(row);
      const go = (node) => {
        if (!node) return;
        for (const n of items) n.tabIndex = n === node ? 0 : -1;
        node.focus();
        node.scrollIntoView?.({ block: "nearest" });
      };
      const project = !row.dataset.sessionId;
      const expanded = row.getAttribute("aria-expanded") === "true";
      const keys = {
        ArrowDown: () => go(items[at + 1]),
        ArrowUp: () => go(items[at - 1]),
        Home: () => go(items[0]),
        End: () => go(items[items.length - 1]),
        ArrowRight: () => {
          if (!project) return;
          if (!expanded) unfoldProject(row.dataset.projectId, true);
          else go(items[at + 1]?.getAttribute("aria-level") === "2" ? items[at + 1] : null);
        },
        ArrowLeft: () => {
          if (project) {
            if (expanded) unfoldProject(row.dataset.projectId, false);
          } else if (row.getAttribute("aria-level") === "2") {
            go(items.slice(0, at).reverse().find((n) => !n.dataset.sessionId));
          }
        },
        Enter: () => activateRow(row),
        " ": () => activateRow(row),
        F2: () => !project && startRename(row.dataset.projectId, row.dataset.sessionId),
        ContextMenu: () => openRowMenu(row),
      };
      const run = ev.key === "F10" && ev.shiftKey ? keys.ContextMenu : keys[ev.key];
      if (!run) return;
      ev.preventDefault();
      run();
    });
  }

  const undoEl = document.getElementById("mn-undo");
  undoEl?.addEventListener?.("click", (ev) => {
    const b = ev.target?.closest?.(".mn-undo-act");
    if (b) undoDelete(b.dataset.key);
  });

  const searchEl = document.getElementById("mn-search");
  if (searchEl && searchEl.addEventListener) {
    let debounce = 0;
    const clear = () => {
      clearTimeout(debounce);
      searchEl.value = "";
      void showSessionSearch("");
    };
    searchEl.addEventListener("input", () => {
      clearTimeout(debounce);
      const text = String(searchEl.value || "");
      const link = parseChatLink(text);
      if (link) {
        clear();
        void openChatLink(link.projectId, link.sessionId);
        return;
      }
      // Each search reads every saved chat, so let the typing settle first.
      debounce = setTimeout(() => void showSessionSearch(text), 200);
    });
    searchEl.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && searchEl.value) {
        ev.preventDefault?.();
        ev.stopPropagation?.();
        clear();
      }
    });
  }

  // The folded menu: the strip of projects. (The whole <nav>, so the add button
  // under the tiles is heard too.)
  const railEl = document.getElementById("project-rail");
  if (railEl && railEl.addEventListener) {
    railEl.addEventListener("click", (ev) => {
      if (ev.target?.closest?.('[data-rail-action="add-project"]')) {
        void addProject();
        return;
      }
      const chip = ev.target?.closest?.(".project-chip");
      if (!chip) {
        return;
      }
      const projectId = chip.dataset.projectId || "";
      if (projectId === currentProjectId) {
        // Already on screen. The one useful thing the click can do is bring
        // the chats back.
        showRail(true);
        return;
      }
      void switchProject(projectId);
    });
    const chipMenu = (ev) => {
      const chip = ev.target?.closest?.(".project-chip");
      if (!chip) return;
      ev.preventDefault?.();
      openProjectMenu(chip.dataset.projectId || "", chip);
    };
    railEl.addEventListener("contextmenu", chipMenu);
    railEl.addEventListener("keydown", (ev) => {
      if (ev.key === "ContextMenu" || (ev.key === "F10" && ev.shiftKey)) chipMenu(ev);
    });
  }

  // ---- appearance --------------------------------------------------------
  //
  // Web-only. The VS Code webview follows the editor's own theme, so nothing
  // here has a counterpart in chat-src.

  /** @returns {string} "system" | "light" | "dark" */
  function savedTheme() {
    const v = prefs.get("theme", "system");
    return v === "light" || v === "dark" ? v : "system";
  }

  /**
   * Draw the theme. Saving it is chooseTheme's: the page load draws too, and
   * must not write over what the server has.
   * @param {string} choice
   */
  function applyTheme(choice) {
    const root = document.documentElement;
    if (!root) return;
    if (choice === "light" || choice === "dark") {
      if (root.setAttribute) root.setAttribute("data-theme", choice);
    } else if (root.removeAttribute) {
      root.removeAttribute("data-theme");
    }
  }

  /** @param {string} choice */
  function chooseTheme(choice) {
    applyTheme(choice);
    prefs.set("theme", choice);
  }

  /** The scales Appearance offers, as percentages. @type {string[]} */
  const SCALE_CHOICES = ["100", "110", "125", "150", "175", "200"];

  /** @returns {string} "auto" or one of SCALE_CHOICES */
  function savedScale() {
    const v = prefs.get("scale", "auto");
    return SCALE_CHOICES.indexOf(v) >= 0 ? v : "auto";
  }

  /**
   * How large the interface is drawn. chat.css picks a default from the
   * viewport, which is only ever a guess about a monitor's physical size;
   * this is the answer for when the guess is wrong.
   * @param {string} choice
   */
  function applyScale(choice) {
    const root = document.documentElement;
    if (!root) return;
    if (SCALE_CHOICES.indexOf(choice) >= 0) {
      if (root.setAttribute) root.setAttribute("data-scale", choice);
    } else if (root.removeAttribute) {
      root.removeAttribute("data-scale");
    }
  }

  /** @param {string} choice */
  function chooseScale(choice) {
    applyScale(choice);
    prefs.set("scale", SCALE_CHOICES.indexOf(choice) >= 0 ? choice : "auto");
  }

  // ---- the sidebar's width ------------------------------------------------
  //
  // Its edge is dragged and its button folds it: the strip of projects stays
  // (css/menu.css draws the folded state at the strip's width). Both are
  // remembered, because a width you have to set again on every launch is not a
  // width you have set. In a window with room for one thing at a time the whole
  // of it goes away, and comes over the chat when asked for.

  const RAIL_MIN = 208;
  const RAIL_MAX = 420;
  /** --rail-w in rail.css: the width nobody has chosen. */
  const RAIL_OWN = 282;

  const railColumn = document.getElementById("project-rail");
  const railResizer = document.getElementById("rail-resizer");
  const railFold = document.getElementById("rail-fold");

  /** What the chat and the panel leave of the window (44-panel.js). */
  let railMost = RAIL_MAX;

  /** @param {number} px */
  function clampRailWidth(px) {
    return Math.max(RAIL_MIN, Math.min(RAIL_MAX, Math.round(px)));
  }

  /** The width the person has set, or the sidebar's own. */
  function railWidth() {
    const width = parseInt(prefs.get("railWidth", ""), 10);
    return isFinite(width) && width > 0 ? clampRailWidth(width) : RAIL_OWN;
  }

  /**
   * Draw the sidebar. Saving it is chooseRail's, for the same reason as the
   * theme's.
   * @param {boolean} collapsed
   */
  function applyRail(collapsed) {
    document.documentElement?.style?.setProperty("--rail-w", railWidth() + "px");
    for (const el of [railColumn, railResizer]) {
      if (el) el.dataset.collapsed = collapsed ? "true" : "false";
    }
  }

  function railCollapsed() {
    return Boolean(railColumn && railColumn.dataset && railColumn.dataset.collapsed === "true");
  }

  /** Room for one thing at a time (panelFit). */
  const railAlone = () => document.documentElement?.dataset?.fit === "single";

  /** Whether the sidebar is there with its chats, and not only its strip. */
  function railShown() {
    return railAlone() ? railColumn?.dataset.over === "true" : !railCollapsed();
  }

  /** @param {boolean} on */
  function showRail(on) {
    if (on === railShown()) return;
    const held = document.activeElement;
    const unfold = document.querySelector(".sh-menu");
    if (railAlone()) {
      if (on) panel.toggle(false);
      panel.menuMoves(() => (railColumn.dataset.over = String(on)));
    } else {
      panel.menuMoves(() => applyRail(!on));
      prefs.set("railCollapsed", on ? "0" : "1");
    }
    // The button that was pressed is the one that is gone now.
    if (held && (held === unfold || held === railFold)) (on ? railFold : unfold)?.focus();
  }

  /** The panel takes the window: a sidebar lying over it goes. */
  function putMenuAway() {
    if (railColumn) railColumn.dataset.over = "false";
  }

  applyRail(prefs.get("railCollapsed", "0") === "1");
  railFold?.addEventListener?.("click", () => showRail(false));

  /** @param {number} px 0 for the sidebar's own width */
  function setRailWidth(px) {
    prefs.set("railWidth", px ? String(clampRailWidth(px)) : "");
    applyRail(railCollapsed());
    panel.layout();
  }

  const railEdge = railResizer?.setAttribute
    ? UI.grip(railResizer, {
        side: 1,
        get: () => Math.min(railWidth(), railMost),
        range: () => ({ min: RAIL_MIN, max: railMost }),
        set: setRailWidth,
        reset: () => setRailWidth(0),
      })
    : null;

  /** @param {number} most */
  function limitRail(most) {
    railMost = Math.min(RAIL_MAX, most);
    railEdge?.refresh();
  }

  const railSettingsBtn = document.getElementById("rail-settings-btn");
  const railSettingsModal = document.getElementById("rail-settings-modal");
  const railSettingsCloseBtn = document.getElementById("rail-settings-close");

  /** @param {boolean} open */
  function showRailSettings(open, section) {
    if (railSettingsModal) railSettingsModal.hidden = !open;
    if (railSettingsBtn && railSettingsBtn.setAttribute) {
      railSettingsBtn.setAttribute("aria-expanded", open ? "true" : "false");
    }
    if (open) {
      // 50-settings.js owns what is inside: it loads the panel on first open
      // and answers it from there. The section is what the composer's own
      // "settings" affordances ask to land on.
      openSettingsPanel(section || "general");
    } else if (railSettingsBtn && railSettingsBtn.focus) {
      // Sending focus back to the opener is the whole reason a dialog is
      // navigable by keyboard at all.
      railSettingsBtn.focus();
    }
  }

  if (railSettingsCloseBtn && railSettingsCloseBtn.addEventListener) {
    railSettingsCloseBtn.addEventListener("click", () => showRailSettings(false));
  }

  if (railSettingsModal && railSettingsModal.addEventListener) {
    // A click that lands on the scrim rather than the card dismisses. Clicks
    // inside the panel never reach here — it is a separate document.
    railSettingsModal.addEventListener("click", (ev) => {
      if (ev.target === railSettingsModal) {
        showRailSettings(false);
      }
    });
  }

  if (document.addEventListener) {
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && railSettingsModal && !railSettingsModal.hidden) {
        showRailSettings(false);
      }
    });
  }

  // The pre-paint script in the page already stamped the root from storage;
  // this only makes the in-memory choice and the DOM agree on first load.
  applyTheme(savedTheme());
  applyScale(savedScale());
  void prefs.move();

  /**
   * Open one chat from the menu, of whichever project it is. A project that has
   * no session yet is told which one to open, so it does not start another.
   * @param {string} projectId @param {string} sessionId
   */
  async function openSessionRow(projectId, sessionId) {
    if (!projectId || !sessionId) {
      return;
    }
    const st = projectState(projectId);
    if (projectId !== currentProjectId) {
      if (!st.ready) st.sessionId = sessionId;
      await switchProject(projectId);
      if (projectId !== currentProjectId) {
        return;
      }
    } else if (known.find((p) => p.id === projectId)?.state === "closed") {
      // The project on screen was closed: switchProject would not open it.
      st.sessionId = sessionId;
      currentProjectId = "";
      await switchProject(projectId);
      return;
    }
    if (projectState(projectId).sessionId === sessionId) {
      return;
    }
    await startSession(sessionId);
  }
  // ---- the start screen, and startup -----------------------------------------
  //
  // Split out of 40-projects.js, which had grown to 2035 lines carrying four
  // jobs behind comment banners. The bundler concatenates these fragments
  // numerically into one IIFE, so everything 40 declares is in scope here and
  // the startup block still runs last.

  // ---- the start screen --------------------------------------------------
  //
  // Shown when no workspace is open. The desktop shell starts the core with
  // --no-project so its window opens here rather than guessing which project
  // you meant; a plain `orchestra web` opens the folder it was run in and
  // never sees this, unless every project is closed from the sidebar.

  /**
   * The start screen is a view of state, not a place the code navigates to:
   * it is up exactly while no workspace is on screen. It used to be switched
   * by hand at each place that opened something, and the places that opened
   * something without going through the screen were missed — clicking a
   * workspace in the sidebar left the start screen covering the chat of a
   * project that was open, selected and listing its sessions. So it is
   * derived here instead, from the one project the window is showing, and
   * renderProjects calls it; every path that changes what is open already
   * ends there.
   */
  /** How long the start screen takes to fade; matches css/start.css. */
  const FADE_MS = 200;

  /**
   * Run the arrival animation on one element once. The attribute is what the
   * keyframes hang off, and it has to come off again or the animation never
   * replays on the next switch.
   * @param {any} el
   */
  function enterAnimation(el) {
    if (!el || !el.dataset || !window.setTimeout) {
      return;
    }
    el.dataset.entering = "true";
    window.setTimeout(() => {
      el.dataset.entering = "false";
    }, 260);
  }

  function syncStartScreen() {
    const screen = document.getElementById("start-screen");
    const app = document.getElementById("app");
    if (!screen || !app) {
      return;
    }
    const ready =
      Boolean(currentProjectId) &&
      known.some((p) => p.id === currentProjectId && p.state === "ready");
    const open = ready || pendingOpen();
    const wasOpen = !app.hidden;
    app.hidden = !open;
    // Loading until the project is live, not merely open: the core can be up
    // with its socket still connecting, and the composer must not take a
    // message it has nowhere to send.
    const loading = open && (!ready || pendingOpen());
    if (app.dataset) {
      app.dataset.loading = loading ? "true" : "false";
    }
    paintSkeleton(loading);
    if (open && !wasOpen) {
      // Leaving the start screen: it fades out over the project rather than
      // being switched off under it, and the project rises into place. Both
      // halves are CSS; this only marks which is which and clears up after.
      enterAnimation(app);
      enterAnimation(document.getElementById("project-rail"));
      if (!screen.hidden && screen.dataset) {
        screen.dataset.leaving = "true";
        if (window.setTimeout) {
          window.setTimeout(() => {
            screen.hidden = true;
            screen.dataset.leaving = "false";
          }, FADE_MS);
        } else {
          screen.hidden = true;
        }
      }
    } else {
      if (screen.dataset) {
        screen.dataset.leaving = "false";
      }
      screen.hidden = open;
    }
    // The sidebar goes with the chat. It is a sibling of #app rather than a
    // child, so hiding the chat alone left a column of workspaces down the
    // edge of a screen whose whole subject is which workspace to open — the
    // same list twice, one of them unreadable as a launcher. With nothing
    // open the start screen takes the window.
    const rail = document.getElementById("project-rail");
    if (rail) {
      rail.hidden = !open;
    }
    const edge = document.getElementById("rail-resizer");
    if (edge) {
      edge.hidden = !open;
    }
    if (!open) {
      renderStartScreen();
    }
  }

  /**
   * Say that a workspace is opening, and stop the screen taking another
   * click while it is. "" ends it. The id, when given, is the row that was
   * clicked: it keeps its contrast and spins, so it is clear which workspace
   * is coming while the rest of the list steps back.
   * @param {string} message @param {string} [projectId]
   */
  function startBusy(message, projectId) {
    // Kept rather than only written to the row, because opening a workspace
    // refreshes the list and rebuilds every row: renderStartScreen reads this
    // back, so the spinner survives its own progress.
    busyProjectId = message ? projectId || "" : "";
    const card = document.querySelector ? document.querySelector(".start-card") : null;
    const line = document.getElementById("start-busy");
    const text = document.getElementById("start-busy-text");
    if (card) {
      card.dataset.busy = message ? "true" : "false";
    }
    if (text) {
      text.textContent = message || "";
    }
    if (line) {
      line.hidden = !message;
    }
    renderStartScreen();
  }

  /** @param {string} message "" clears it. */
  function startError(message) {
    const el = document.getElementById("start-error");
    if (!el) {
      return;
    }
    el.textContent = message || "";
    el.hidden = !message;
  }

  /** The workspace currently opening, if the start screen is waiting on one. */
  let busyProjectId = "";

  /**
   * The workspace the window has left the start screen for, but which is not
   * live yet — its core starting, its socket not open. Either the id (a row
   * on the start screen) or only the path (a folder just picked). While one
   * is set the chat is on screen in its loading state, and syncStartScreen
   * treats it as open: the start screen leaves at the click, not when the
   * core finally answers, and the wait is spent looking at the project's own
   * frame filling in rather than at a dimmed launcher.
   */
  let pendingOpenId = "";
  let pendingOpenPath = "";

  function pendingOpen() {
    return Boolean(pendingOpenId || pendingOpenPath);
  }

  /**
   * The project's socket is up and its session started — or failed, which
   * ends the wait just the same. Called from the connection callbacks in
   * 10-adapter-session.js.
   * @param {string} projectId
   */
  function noteProjectLive(projectId) {
    if (!pendingOpen() || projectId !== currentProjectId) {
      return;
    }
    pendingOpenId = "";
    pendingOpenPath = "";
    renderProjects();
  }

  function renderStartScreen() {
    const list = document.getElementById("start-recent-list");
    if (!list) {
      return;
    }
    // Keyed, like the rail (reconcileByKey in 41-projects-rail.js): opening a
    // workspace repaints this list to mark that row busy, and rebuilding it
    // took the keyboard focus off the row the user had just pressed Enter on.
    if (known.length === 0) {
      reconcileByKey(list, [
        {
          key: "empty",
          render: (had) => {
            const empty = railNode(had, "div", "start-recent-empty");
            empty.textContent = i18n("start.none");
            return empty;
          },
        },
      ]);
      return;
    }
    const entries = known.map((p) => ({
      key: "project:" + (p.id || p.path || ""),
      render: (had) => {
        const item = railNode(had, "button", "start-recent-item");
        item.type = "button";
        item.dataset.projectId = p.id || "";
        item.dataset.path = p.path || "";
        item.title = p.path || "";
        // A row outlives the repaint now, so both flags have to come off
        // again; they used to go away with the node that carried them.
        if (p.missing) {
          item.dataset.missing = "true";
        } else {
          delete item.dataset.missing;
        }
        if (busyProjectId && p.id === busyProjectId) {
          item.dataset.busy = "true";
        } else {
          delete item.dataset.busy;
        }

        let countText = "";
        if (p.missing) {
          countText = i18n("menu.folder_gone_short");
        } else if (typeof p.sessions === "number" && p.sessions >= 0) {
          countText = p.sessions === 1 ? i18n("rail.chats_one") : i18n("rail.chats_n", { n: p.sessions });
        }
        const parts = [
          {
            key: "name",
            render: (h) => {
              const name = railNode(h, "span", "start-recent-name");
              // textContent: the name is a folder name off disk.
              name.textContent = p.name || p.path || "?";
              return name;
            },
          },
          {
            key: "path",
            render: (h) => {
              const path = railNode(h, "span", "start-recent-path");
              path.textContent = p.path || "";
              return path;
            },
          },
        ];
        if (countText) {
          parts.push({
            key: "count",
            render: (h) => {
              const count = railNode(h, "span", "start-recent-count");
              count.textContent = countText;
              return count;
            },
          });
        }
        reconcileByKey(item, parts);
        return item;
      },
    }));
    reconcileByKey(list, entries);
  }

  /**
   * Open a workspace from the start screen and leave it. Anything that fails
   * stays on the screen with the reason, because there is nowhere else to go.
   * @param {string} path
   */
  async function openFromStart(path, projectId) {
    startError("");
    if (!path) {
      return;
    }
    const entry = known.find((p) => p.path === path);
    startBusy(i18n("start.opening", { name: (entry && entry.name) || path }), projectId || "");
    pendingOpenId = projectId || "";
    pendingOpenPath = path;
    renderProjects();
    try {
      await openAndEnter(path);
    } finally {
      startBusy("");
      const now = known.find((p) => p.path === path);
      if (!now || currentProjectId !== now.id) {
        // It did not get there. The start screen is still the place, and
        // it has to be usable again — with the reason, which openAndEnter
        // has already written into it.
        pendingOpenId = "";
        pendingOpenPath = "";
        renderProjects();
      }
      // Otherwise the wait ends when the socket is live: noteProjectLive.
    }
  }

  /** @param {string} path */
  async function openAndEnter(path) {
    // init: true, and nothing is asked. Picking a folder to work in IS the
    // consent to set it up — `orchestra web --init` has always treated a
    // folder chosen in a dialog exactly this way — and the only question
    // there was to ask cannot be asked here: window.confirm inside the
    // desktop shell is Tauri's own, it needs a capability this page is
    // deliberately not granted, and it rejects. Worse, it rejects
    // ASYNCHRONOUSLY, so the promise it returns reads as true and the code
    // carried on as if the user had agreed.
    if (!(await openProject(path, true))) {
      startError(i18n("start.could_not_open", { path }));
      return;
    }
    await enterProject(path);
  }

  /**
   * Leave the start screen for a workspace that is now open. Opening it is
   * only half the job — without the switch the window left the start screen
   * for a transcript belonging to no project at all.
   * @param {string} path
   */
  async function enterProject(path) {
    const entry =
      known.find((p) => p.path === path) || known.find((p) => p.state === "ready");
    if (!entry) {
      startError(i18n("start.opened_not_listed", { path }));
      return;
    }
    await switchProject(entry.id);
    if (currentProjectId !== entry.id) {
      startError(i18n("start.opened_not_switched", { path }));
    }
  }

  /** Clone a repository, then open it. Both halves are one request. */
  async function cloneFromStart() {
    const input = /** @type {HTMLInputElement|null} */ (
      document.getElementById("start-clone-url")
    );
    const go = /** @type {HTMLButtonElement|null} */ (
      document.getElementById("start-clone-go")
    );
    const url = input ? String(input.value || "").trim() : "";
    if (!url) {
      startError(i18n("start.enter_url"));
      return;
    }
    startError("");
    // Where to put it. The shell's folder picker when there is one; typed
    // otherwise, because a browser cannot open a native chooser.
    let parent = "";
    const t = window.__TAURI__;
    if (t && t.dialog && t.dialog.open) {
      try {
        const picked = await t.dialog.open({ directory: true, multiple: false });
        parent = typeof picked === "string" ? picked : "";
      } catch (e) {
        parent = "";
      }
    } else if (window.prompt) {
      parent = window.prompt(i18n("start.clone_where")) || "";
    }
    parent = String(parent || "").trim();
    if (!parent) {
      return;
    }
    if (go) {
      go.disabled = true;
      go.textContent = i18n("start.cloning");
    }
    startBusy(i18n("start.cloning_url", { url }), "");
    try {
      const created = await api("/api/projects/clone", {
        method: "POST",
        body: JSON.stringify({ url, parent }),
      });
      await refreshProjects();
      if (created && created.id) {
        await switchProject(created.id);
      }
    } catch (e) {
      startError(String((e && e.message) || e));
    } finally {
      startBusy("");
      if (go) {
        go.disabled = false;
        go.textContent = i18n("start.clone");
      }
    }
  }

  {
    const screen = document.getElementById("start-screen");
    if (screen && screen.addEventListener) {
      screen.addEventListener("click", (ev) => {
        const drop = ev.target && ev.target.closest ? ev.target.closest("[data-forget-id]") : null;
        if (drop) {
          startError("");
          void (async () => {
            await forgetProject(drop.dataset.forgetId || "");
          })();
          return;
        }
        const item = ev.target && ev.target.closest ? ev.target.closest(".start-recent-item") : null;
        if (!item) {
          return;
        }
        if (item.dataset.missing === "true") {
          // Opening it would 404 and say "could not open" with nothing to do
          // about it. Say what is actually wrong and offer the only repair.
          startError("");
          const el = document.getElementById("start-error");
          if (el) {
            el.textContent =
              i18n("start.folder_missing", { name: item.dataset.path || "" });
            const drop = document.createElement("button");
            drop.type = "button";
            drop.className = "start-action start-error-action";
            drop.dataset.forgetId = item.dataset.projectId || "";
            drop.textContent = i18n("start.remove_from_list");
            el.appendChild(drop);
            el.hidden = false;
          }
          return;
        }
        void openFromStart(item.dataset.path || "", item.dataset.projectId || "");
      });
    }
    const openBtn = document.getElementById("start-open-btn");
    if (openBtn && openBtn.addEventListener) {
      openBtn.addEventListener("click", () => {
        void (async () => {
          startError("");
          const picked = await pickProjectFolder();
          if (!picked) {
            return;
          }
          await openFromStart(picked, "");
        })();
      });
    }
    const cloneBtn = document.getElementById("start-clone-btn");
    const cloneForm = document.getElementById("start-clone-form");
    if (cloneBtn && cloneBtn.addEventListener && cloneForm) {
      cloneBtn.addEventListener("click", () => {
        cloneForm.hidden = !cloneForm.hidden;
        startError("");
        const input = document.getElementById("start-clone-url");
        if (!cloneForm.hidden && input && input.focus) {
          input.focus();
        }
      });
    }
    const cloneGo = document.getElementById("start-clone-go");
    if (cloneGo && cloneGo.addEventListener) {
      cloneGo.addEventListener("click", () => void cloneFromStart());
    }
    const cloneCancel = document.getElementById("start-clone-cancel");
    if (cloneCancel && cloneCancel.addEventListener && cloneForm) {
      cloneCancel.addEventListener("click", () => {
        cloneForm.hidden = true;
        startError("");
      });
    }
    const cloneInput = document.getElementById("start-clone-url");
    if (cloneInput && cloneInput.addEventListener) {
      cloneInput.addEventListener("keydown", (ev) => {
        if (ev.key === "Enter") {
          ev.preventDefault();
          void cloneFromStart();
        }
      });
    }
  }

  /**
   * Ask for a folder and return it, or "" if the person backed out. Separate
   * from opening it because the start screen has to name the folder in its
   * "opening…" line before the open starts, and the dialog is the only place
   * the name comes from.
   * @returns {Promise<string>}
   */
  async function pickProjectFolder() {
    let path = "";
    const t = window.__TAURI__;
    if (t && t.dialog && t.dialog.open) {
      try {
        const picked = await t.dialog.open({ directory: true, multiple: false });
        path = typeof picked === "string" ? picked : "";
      } catch (e) {
        path = "";
      }
    } else if (window.prompt) {
      path = window.prompt(i18n("start.project_folder")) || "";
    }
    return String(path || "").trim();
  }

  /**
   * Ask for a folder and open it. The native picker is only available when the
   * page is inside the desktop shell, which grants exactly this call; a plain
   * browser gets a path prompt instead.
   */
  async function addProject() {
    const path = await pickProjectFolder();
    if (!path) {
      return "";
    }
    // Chosen in a dialog, so set it up if it needs it — same judgment
    // `orchestra web --init` makes about a folder the user picked, and the
    // confirm that used to stand here cannot run in the desktop shell. See
    // openFromStart.
    return (await openProject(path, true)) ? path : "";
  }

  // ---- startup -----------------------------------------------------------
  //
  // The startupId branch below exists for a URL that carries a project id,
  // but nothing ships one today: the desktop shell's URL is
  // `{base}/?token={token}` (ui/desktop/src-tauri/src/main.rs), with no
  // `?project=`, so the desktop app always falls through to the
  // resolve-from-API branch. A plain `orchestra web` passes none either, so
  // the id must be resolved from the API before any socket opens — see the
  // id-before-socket note inside the IIFE.

  (async () => {
    const params = new URLSearchParams(location.search);
    const startupId = params.get("project") || "";
    const startupChat = params.get("chat") || "";
    // A link to a chat opens as a plain start does and then goes to the chat,
    // whose project may be closed.
    if (startupId && !startupChat) {
      currentProjectId = startupId;
      setActiveConn(ensureConn(startupId));
      await refreshProjects();
      return;
    }
    // No id in the URL — a plain `orchestra web`. Ask the API which project the
    // core is already serving BEFORE opening a socket, so that the connection,
    // the per-project record and the rail's active chip all share one key.
    //
    // Adopting the id afterwards does not work: `conns` would stay keyed ""
    // while `currentProjectId` named the project, and since the two are
    // separate socket slots on the server, every notification would fail the
    // `projectId === currentProjectId` gate, `sendTurn` would read an empty
    // session forever, and clicking the chip could not repair it because
    // `switchProject` returns early on the id it already holds.
    await refreshProjects();
    const ready = known.filter((p) => p.state === "ready");
    const first = ready.find((p) => p.id === startupId) || ready[0];
    if (!first) {
      // Nothing open: --no-project, or every workspace closed from the rail.
      // The start screen takes the window until one is picked, and no socket
      // is opened for a project that does not exist.
      currentProjectId = "";
      renderProjects();
      if (startupChat) await followStartupLink();
      return;
    }
    currentProjectId = first.id;
    // A link into the project shown first names its chat before anything is
    // opened in that core, which could prune it.
    if (startupChat && first.id === startupId) {
      try {
        if (await hasChat(startupId, startupChat)) projectState(startupId).sessionId = startupChat;
      } catch (err) {
        // Followed below, which says what happened.
      }
    }
    setActiveConn(ensureConn(currentProjectId));
    connectOpenProjects();
    renderProjects();
    if (startupChat) await followStartupLink();

    // Once followed, the link leaves the address: a reload later would
    // otherwise jump back to that chat from whichever one is on screen.
    async function followStartupLink() {
      if (typeof history !== "undefined") history.replaceState?.(null, "", location.pathname);
      await openChatLink(startupId, startupChat);
    }
  })();
  // ---- the frame of the window: the menu, the chat, the panel with its tabs ----
  //
  // The chat stands in the middle and is always the same page. What is looked
  // at beside it is a view in the panel on the right, one tab per view, and
  // panel.* is the only way to show one.
  //
  // panel.register({ id, icon, titleKey, mount, onShow, onHide, badge, … })
  //   A view announces itself once, while the page loads. The ids are changes,
  //   files, map, terminal, browser, log, agents. Those marked `fixed` are
  //   always there, the others open from the plus.
  //
  // What the panel calls, and when:
  //   mount(host)   once in the life of the window, the first time the tab is
  //                 shown. The view puts its nodes into `host` and they stay
  //                 there: a tab that is not looked at is hidden, never drawn
  //                 anew, so its scroll, its text and its selection are kept.
  //                 Switching the project does not mount again.
  //   onShow(args, { restored })
  //                 the tab is in front, `args` being what panel.open was given.
  //                 Again for every open() of a tab already in front. The panel
  //                 has its final width by now and may still be sliding.
  //                 `restored` when nobody asked for it: it was remembered, or
  //                 its neighbour was closed. Then nothing may be started that
  //                 costs or runs (a shell, a page) and the focus stays put.
  //   onHide()      before the tab goes out of sight: another one comes, the
  //                 panel folds, the project changes. It may stop its clocks. It
  //                 may not open, close or measure the panel, take its nodes
  //                 down or move the focus: they are still on the screen. A
  //                 promise is waited for, briefly, before anything moves; only
  //                 what lies over this page and not in it needs that.
  //   onMove(on)    optional, for the same kind of view: the panel begins to
  //                 move or to be dragged with this tab in front, and has
  //                 stopped. Always called with false in the end, whether the
  //                 movement finished, was cut short or never took place.
  //   onClose()     optional: the person closed the tab. What closing ends, ends
  //                 here; onHide alone ends nothing.
  //   badge()       optional: { text, label, live } or null, asked after
  //                 refresh(id) and drawn on the tab.
  //
  // When the project is switched, the view in front gets onHide, a movement
  // under way ends at once, and the other project's tabs, its tab in front and
  // its width come back; the view in front gets onShow with restored: true. The
  // panel does not know what a view holds: a view that shows a project's things
  // drops them itself, before panel.sync() (see 80-workspace-files.js).

  const PANEL_MIN = 380;
  const CHAT_MIN = 420;
  /** The folded menu: the strip of projects (--rail-strip-w). */
  const MENU_STRIP = 74;

  /**
   * How the three columns share `page` pixels. The chat's least width comes
   * first, then the panel's; the menu gives way to both.
   * @param {{page: number, menu?: number, want?: number, open?: boolean}} o
   *   menu: the width the menu asks for; want: the panel's, 0 for its own.
   * @returns {{fit: "wide" | "over" | "single", panel: number, panelMax: number, menuMax: number}}
   */
  function panelFit({ page, menu = 0, want = 0, open = false }) {
    if (page <= 760) return { fit: "single", panel: page, panelMax: page, menuMax: page };
    if (page <= 1100) {
      const menuMax = Math.min(RAIL_MAX, page - PANEL_MIN);
      const panelMax = page - Math.min(menu, menuMax);
      return { fit: "over", panel: panelMax, panelMax, menuMax };
    }
    const own = Math.max(PANEL_MIN + 60, Math.min(680, page * 0.4));
    const menuMax = Math.min(RAIL_MAX, page - CHAT_MIN - (open ? PANEL_MIN : 0));
    const panelMax = page - Math.min(menu, menuMax) - CHAT_MIN;
    return { fit: "wide", panel: Math.round(Math.min(panelMax, Math.max(PANEL_MIN, want || own))), panelMax, menuMax };
  }

  /** The views in the order they are offered; the fixed ones stand first. */
  const PANEL_ORDER = ["changes", "files", "map", "terminal", "browser", "log", "agents"];

  const panel = createPanel();

  function createPanel() {
    /** Long enough to be followed, short enough not to be waited for. */
    const SLIDE = 180;
    const work = document.getElementById("work");
    const app = document.getElementById("app");
    const header = document.getElementById("chrome-inner");
    const root = document.documentElement;
    /** Without a page to stand in (a test of the shared code) only the state is kept. */
    const drawn = Boolean(work?.prepend && header?.prepend);

    /** @type {Map<string, any>} every view, by id, in the order they came */
    const specs = new Map();
    /** @type {Map<string, any>} the hosts of the views mounted so far */
    const hosts = new Map();
    /** The tabs there are, in order. @type {string[]} */
    let tabs = [];
    /** Tabs that came by themselves, and those of them the person sent away. */
    const offered = new Set();
    const declined = new Set();
    /** What is to be on screen. Replaced whole: a newer one is a newer object. */
    let want = { on: false, id: "", args: undefined, restored: true, jump: true };
    /** The view that had onShow and not yet onHide. */
    let up = "";
    /** Whether the panel has its room on screen. */
    let open = false;
    let full = false;
    let running = false;
    let moving = false;
    /** The panel itself is on its way, in or out. */
    let sliding = false;
    /** Ends the wait for the movement; true when it came to its end. @type {((done: boolean) => void) | null} */
    let endSlide = null;
    /** @type {any[]} */
    let slides = [];
    /** @type {any} */ let scope = null;
    let project = "";
    let language = "";
    let width = 0;
    /** The person has touched the tabs since the project came up. */
    let touched = false;
    /** What the wide window has, kept while a narrow one shows less. */
    let wideOn = false;
    let page = panelFit({ page: Infinity });
    /** Where Ctrl+` goes back to. @type {{on: boolean, id: string} | null} */
    let before = null;
    /** @type {any} */ let addMenu = null;

    // ---- what is on the page -------------------------------------------------

    const box = UI.el("aside", "pn");
    box.id = "side-panel";
    const line = UI.el("div", "pn-grip sh-grip");
    const head = UI.el("div", "pn-head");
    const back = tool("arrow-left", "pn-back", () => showChat());
    back.append(UI.el("span", "pn-back-word"), UI.el("span", "pn-back-ask"));
    const strip = UI.el("div", "pn-tabs");
    strip.setAttribute("role", "tablist");
    const add = tool("plus", "pn-add", openAddMenu);
    add.setAttribute("aria-haspopup", "menu");
    const max = tool("expand", "pn-max", () => setFull(!full));
    const fold = tool("sidebar", "pn-fold", () => toggle(false));
    const body = UI.el("div", "pn-body");
    const showMenu = tool("sidebar", "sh-menu", () => showRail(true));
    const showPanel = tool("sidebar", "sh-panel", () => toggle(true));

    if (drawn) {
      head.append(back, strip, add, UI.el("span", "pn-gap"), max, fold);
      box.append(line, head, body);
      work.append(box);
      header.prepend(showMenu);
      header.append(showPanel);
      strip.addEventListener("keydown", stripKey);
      // The strip is one row: a wheel over it goes along it.
      strip.addEventListener("wheel", (e) => {
        if (!e.deltaY || strip.scrollWidth <= strip.clientWidth) return;
        strip.scrollLeft += e.deltaY;
        e.preventDefault();
      }, { passive: false });
    }
    const edge = drawn
      ? UI.grip(line, {
          side: -1,
          get: () => page.panel,
          range: () => ({ min: PANEL_MIN, max: page.panelMax }),
          set: setWidth,
          reset: () => setWidth(0),
          hold: (on) => move(on),
        })
      : null;

    /** @param {string} icon @param {string} cls @param {() => void} run */
    function tool(icon, cls, run) {
      const b = UI.el("button", "pn-tool " + cls);
      b.type = "button";
      b.innerHTML = orchIconMarkup(icon, { size: "md" });
      b.addEventListener("click", run);
      return b;
    }

    /** @param {any} node @param {string} text */
    function name(node, text) {
      node.title = text;
      node.setAttribute("aria-label", text);
    }

    // ---- the tabs ------------------------------------------------------------

    const place = (id) => (PANEL_ORDER.includes(id) ? PANEL_ORDER.indexOf(id) : PANEL_ORDER.length);
    const views = () => [...specs.keys()].sort((a, b) => place(a) - place(b));
    const fixed = () => views().filter((id) => specs.get(id).fixed);
    const title = (id) => i18n(specs.get(id).titleKey);
    const tabNode = (id) => [...strip.children].find((n) => n.dataset.id === id)?.firstElementChild;

    function draw() {
      if (!drawn) return;
      UI.list(strip, tabs, (id) => id, makeTab, paintTab);
      add.hidden = !rest().length;
      back.lastElementChild.hidden = !document.getElementById("overlay") || document.getElementById("overlay").classList.contains("hidden");
      const shown = tabNode(want.id)?.parentNode;
      if (want.on) shown?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
    }

    /** @param {string} id */
    function makeTab(id) {
      const node = UI.el("div", "pn-tab");
      node.dataset.id = id;
      node.setAttribute("role", "presentation");
      const pick = UI.el("button", "pn-pick");
      pick.type = "button";
      pick.id = "pn-tab-" + id;
      pick.setAttribute("role", "tab");
      pick.setAttribute("aria-controls", "pn-view-" + id);
      pick.innerHTML = orchIconMarkup(specs.get(id).icon, { size: "md" });
      pick.append(UI.el("span", "pn-name"), UI.el("span", "pn-badge"));
      pick.addEventListener("click", () => openTab(id));
      node.append(pick);
      if (!specs.get(id).fixed) {
        const x = tool("close", "pn-x", () => closeTab(id));
        // Delete on the tab does the same; a second stop per tab is one too many.
        x.tabIndex = -1;
        node.append(x);
        node.addEventListener("auxclick", (e) => e.button === 1 && closeTab(id));
      }
      return node;
    }

    /** @param {any} node @param {string} id */
    function paintTab(node, id) {
      const [pick, x] = node.children;
      const on = id === want.id;
      const mark = specs.get(id).badge?.() || null;
      const [word, badge] = [...pick.children].slice(-2);
      word.textContent = title(id);
      badge.textContent = mark ? mark.text : "";
      badge.hidden = !mark;
      badge.dataset.live = String(Boolean(mark?.live));
      pick.title = title(id) + (mark ? " · " + mark.label : "");
      pick.setAttribute("aria-label", pick.title);
      pick.setAttribute("aria-selected", String(on));
      pick.tabIndex = on ? 0 : -1;
      if (x) name(x, i18n("panel.close_tab", { name: title(id) }));
    }

    /** @param {any} e */
    function stripKey(e) {
      const at = tabs.indexOf(e.target.closest?.(".pn-tab")?.dataset.id);
      if (at < 0 || e.ctrlKey || e.altKey || e.metaKey) return;
      if (e.key === "Delete") {
        closeTab(tabs[at]);
      } else {
        const to = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: tabs.length - 1 }[e.key];
        if (to === undefined) return;
        openTab(tabs[(to + tabs.length) % tabs.length]);
      }
      e.preventDefault();
      tabNode(want.id)?.focus();
    }

    /** The views that have no tab. */
    const rest = () => views().filter((id) => !tabs.includes(id));

    function openAddMenu() {
      if (addMenu) return addMenu.close();
      const menu = UI.el("div", "pn-menu");
      menu.setAttribute("role", "menu");
      for (const id of rest()) {
        const row = UI.el("button", "pn-menu-row");
        row.type = "button";
        row.setAttribute("role", "menuitem");
        row.innerHTML = orchIconMarkup(specs.get(id).icon, { size: "md" });
        row.append(UI.el("span", "", title(id)));
        row.addEventListener("click", () => {
          addMenu?.close();
          openTab(id);
        });
        menu.append(row);
      }
      menu.addEventListener("keydown", (e) => {
        const rows = [...menu.children];
        const at = rows.indexOf(document.activeElement);
        const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        rows[(to + rows.length) % rows.length].focus();
      });
      let gone = false;
      const shown = UI.popup(add, menu, { align: "end", onClose: () => ((gone = true), (addMenu = null)) });
      if (gone) return;
      addMenu = shown;
      menu.firstElementChild?.focus();
    }

    // ---- what the views and the page ask for -----------------------------------

    /** @param {any} spec */
    function register(spec) {
      specs.set(spec.id, spec);
      tabs = [...fixed(), ...tabs.filter((id) => !specs.get(id).fixed)];
      if (!want.on) want.id = tabs[0] || "";
      draw();
    }

    /** Show a view: its tab, in front, in an open panel. @param {string} id @param {any} [args] */
    function openTab(id, args) {
      if (!specs.has(id)) return;
      if (!tabs.includes(id)) tabs.push(id);
      offered.delete(id);
      declined.delete(id);
      wish({ on: true, id, args, restored: false, jump: false });
      takeFocus();
      remember();
    }

    /** Close a tab for good. @param {string} id */
    function closeTab(id) {
      const at = tabs.indexOf(id);
      if (at < 0 || specs.get(id).fixed) return;
      if (offered.delete(id)) declined.add(id);
      const held = drawn && strip.contains(document.activeElement);
      drop(id);
      specs.get(id).onClose?.();
      if (held) tabNode(want.id)?.focus();
      remember();
    }

    /** @param {string} id */
    function drop(id) {
      const at = tabs.indexOf(id);
      tabs = tabs.filter((t) => t !== id);
      if (want.id === id) wish({ ...want, id: tabs[Math.min(at, tabs.length) - 1] || tabs[0], args: undefined, restored: true });
      else draw();
    }

    /** A view has something to say: its tab appears and takes nothing away. @param {string} id */
    function offer(id) {
      if (tabs.includes(id) || declined.has(id)) return refresh(id);
      tabs.push(id);
      offered.add(id);
      draw();
    }

    /** It has nothing any more. A tab the person opened stays. @param {string} id */
    function withdraw(id) {
      declined.delete(id);
      if (offered.delete(id)) drop(id);
      else refresh(id);
    }

    /** @param {string} id */
    function refresh(id) {
      if (tabs.includes(id)) draw();
    }

    /** Fold the panel or bring it back. @param {boolean} [on] */
    function toggle(on = !want.on) {
      if (on === want.on) return;
      if (!on) giveFocusBack();
      wish({ on, id: want.id, args: undefined, restored: false, jump: false });
      if (on) takeFocus();
      remember();
    }

    /** The chat is wanted: whatever lies over it goes. */
    function showChat() {
      if (page.fit === "single" && railShown()) showRail(false);
      if (page.fit === "wide") setFull(false);
      else toggle(false);
    }

    /** Over the chat, the panel covers what was pressed: the keys go on in it. */
    function takeFocus() {
      if (drawn && page.fit !== "wide" && !box.contains(document.activeElement)) tabNode(want.id)?.focus({ preventScroll: true });
    }

    /** The focus must not stay on what is about to be out of sight. */
    function giveFocusBack() {
      if (drawn && box.contains(document.activeElement)) {
        // Hidden until the panel is folded, and a hidden button takes no focus.
        showPanel.hidden = false;
        showPanel.focus({ preventScroll: true });
      }
    }

    /** The panel over the whole of the chat, until told otherwise. @param {boolean} on */
    function setFull(on) {
      if (full === (on && page.fit === "wide")) return;
      full = on && page.fit === "wide";
      layout();
    }

    // ---- from what is wanted to what is on screen ---------------------------------

    /** @param {typeof want} next */
    function wish(next) {
      want = next;
      if (page.fit === "wide") wideOn = next.on;
      if (next.on && page.fit === "single") putMenuAway();
      if (!next.on) full = false;
      addMenu?.close();
      draw();
      void settle();
    }

    /** One at a time, and always towards the latest wish. */
    async function settle() {
      endSlide?.(false);
      if (running) return;
      running = true;
      /** @type {any} */ let done = null;
      while (done !== want) {
        const goal = want;
        const folds = goal.on !== open;
        if (up && (!goal.on || up !== goal.id)) {
          const held = leave();
          if (held) {
            await Promise.race([held, new Promise((r) => setTimeout(r, SLIDE))]);
            if (goal !== want) continue;
          }
        }
        if (folds) slide(goal.on, goal.jump);
        else if (goal.jump) stopSlide();
        if (!slides.length) arrive();
        if (goal.on) enter(goal);
        if (moving && slides.length) {
          const ended = await new Promise((r) => (endSlide = r));
          endSlide = null;
          if (!ended) continue;
          stopSlide();
        }
        arrive();
        done = goal;
      }
      running = false;
    }

    function leave() {
      const id = up;
      up = "";
      const host = hosts.get(id);
      if (host) UI.closeIn(host);
      if (moving) specs.get(id).onMove?.(false);
      const held = specs.get(id).onHide?.();
      return held && typeof held.then === "function" ? held : null;
    }

    /** @param {typeof want} goal */
    function enter(goal) {
      const spec = specs.get(goal.id);
      if (!spec) return;
      if (up !== goal.id) {
        let host = hosts.get(goal.id);
        if (!host) {
          host = UI.el("div", "pn-view");
          host.id = "pn-view-" + goal.id;
          host.setAttribute("role", "tabpanel");
          host.setAttribute("aria-labelledby", "pn-tab-" + goal.id);
          hosts.set(goal.id, host);
          if (drawn) body.append(host);
          spec.mount?.(host);
        }
        for (const [id, h] of hosts) h.hidden = id !== goal.id;
        up = goal.id;
        if (moving) spec.onMove?.(true);
      }
      spec.onShow?.(goal.args, { restored: goal.restored });
    }

    /** The movement is over, or there was none. */
    function arrive() {
      if (!moving) return;
      moving = false;
      specs.get(up)?.onMove?.(false);
    }

    /** @param {boolean} on a drag begins, or ends */
    function move(on) {
      if (moving === on) return;
      moving = on;
      specs.get(up)?.onMove?.(on);
    }

    // ---- movement ---------------------------------------------------------------------

    const calm = () => Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches);

    /**
     * Give the panel its room or take it, once, and let what is on screen glide
     * from where it was. The chat is laid out again a single time: a column that
     * changed its width in every frame would wrap a long talk anew in each.
     * @param {boolean} on @param {boolean} jump
     */
    function slide(on, jump) {
      glide(() => {
        open = on;
        layout();
      }, jump, on);
    }

    /**
     * @param {() => void} change @param {boolean} jump
     * @param {boolean} [on] where the panel goes, when it is the panel that moves
     */
    function glide(change, jump, on) {
      const panelMoves = on !== undefined;
      const still = jump || !drawn || calm() || !box.animate;
      if (still) {
        stopSlide();
        change();
        return;
      }
      const z = rootZoom();
      const parts = panelMoves && page.fit !== "wide" ? [] : ["messages", "composer-wrap"].map((id) => document.getElementById(id));
      const middle = (n) => {
        const r = n.getBoundingClientRect();
        return r.left + r.width / 2;
      };
      const left = () => app.getBoundingClientRect().left;
      const was = { app: left(), parts: parts.map(middle), panel: box.getBoundingClientRect().left };
      const seen = open || sliding;
      const talk = parts[0];
      const atEnd = talk && talk.scrollHeight - talk.scrollTop - talk.clientHeight < 2;
      stopSlide();
      change();
      if (atEnd) talk.scrollTop = talk.scrollHeight;
      const shift = was.app - left();
      const run = (node, from, to) => {
        if (!node.animate || Math.abs(from - to) < 1) return;
        slides.push(node.animate([{ transform: `translateX(${from / z}px)` }, { transform: `translateX(${to / z}px)` }], {
          duration: SLIDE,
          easing: "cubic-bezier(0.2, 0.8, 0.2, 1)",
          fill: "both",
        }));
      };
      if (panelMoves) {
        const at = box.getBoundingClientRect();
        run(box, seen ? was.panel - at.left : at.width || z, on ? 0 : at.width || z);
        sliding = slides.length > 0;
        box.dataset.sliding = String(sliding);
      }
      run(app, shift, 0);
      parts.forEach((n, i) => run(n, was.parts[i] - middle(n) - shift, 0));
      if (!slides.length) return;
      move(true);
      const mine = slides;
      const end = () => mine === slides && (endSlide ? endSlide(true) : running || stopMenu());
      slides[0].onfinish = end;
      // A window that is not drawn never says that the movement ended.
      setTimeout(end, SLIDE + 60);
    }

    function stopSlide() {
      const old = slides;
      slides = [];
      for (const a of old) a.cancel();
      sliding = false;
      box.dataset.sliding = "false";
    }

    /** The end of a movement of the menu alone. */
    function stopMenu() {
      stopSlide();
      arrive();
    }

    // ---- the columns ---------------------------------------------------------------------

    /** Measure the window and set the widths. Called whenever one of them may change. */
    function layout() {
      const inner = Number(window.innerWidth) || 0;
      const was = page.fit;
      page = panelFit({ page: inner ? inner / rootZoom() : Infinity, menu: railCollapsed() ? MENU_STRIP : railWidth(), want: width, open });
      if (!inner) page = { ...page, panel: width || PANEL_MIN + 60 };
      if (!drawn) return;
      if (page.fit !== "wide") full = false;
      root.dataset.fit = page.fit;
      // On its way out the panel keeps the width it had.
      if (open) root.style.setProperty("--pn-w", page.panel + "px");
      root.style.setProperty("--sh-menu-max", page.menuMax + "px");
      work.dataset.panel = String(open);
      box.dataset.open = String(open);
      box.dataset.full = String(full);
      box.inert = !open;
      showPanel.hidden = open;
      showMenu.hidden = railShown();
      max.innerHTML = orchIconMarkup(full ? "collapse" : "expand", { size: "md" });
      name(max, i18n(full ? "panel.unmax" : "panel.max"));
      edge?.refresh();
      limitRail(page.menuMax);
      if (was !== page.fit && project) refit(was);
    }

    /** The window crossed a breakpoint. @param {string} was */
    function refit(was) {
      if (page.fit !== "single") putMenuAway();
      // Over the chat it was opened for a moment; beside it, it is part of the
      // window and comes back as it was left there.
      const on = page.fit === "wide" ? wideOn || want.on : was === "wide" ? false : want.on;
      if (on !== want.on) wish({ ...want, on, args: undefined, restored: true, jump: true });
    }

    /** @param {number} px 0 for the panel's own width */
    function setWidth(px) {
      width = px ? Math.max(PANEL_MIN, Math.round(px)) : 0;
      layout();
      touched = true;
      scope?.set("panel.width", String(width));
    }

    /** The menu folds or comes back: the same movement, without the panel. @param {() => void} change */
    function menuMoves(change) {
      if (running) {
        change();
        layout();
        return;
      }
      glide(() => {
        change();
        layout();
      }, page.fit === "single");
    }

    // ---- what is remembered ------------------------------------------------------------------

    function remember() {
      touched = true;
      if (!scope) return;
      scope.set("panel.tabs", JSON.stringify(tabs.filter((id) => !specs.get(id).fixed && !offered.has(id))));
      scope.set("panel.current", want.id);
      // Over the chat it is open for a moment, not as a habit.
      if (page.fit === "wide") scope.set("panel.open", want.on ? "1" : "0");
    }

    function restore() {
      let saved = [];
      try {
        const list = JSON.parse(scope.get("panel.tabs", "[]"));
        if (Array.isArray(list)) saved = list;
      } catch (e) {
        // Not a list: as if nothing were remembered.
      }
      const known = saved.filter((id, i) => specs.has(id) && !specs.get(id).fixed && saved.indexOf(id) === i);
      tabs = [...fixed(), ...known, ...[...offered].filter((id) => !known.includes(id))];
      width = Number(scope.get("panel.width", "0")) || 0;
      wideOn = scope.get("panel.open", "1") !== "0";
      const id = scope.get("panel.current", "");
      const next = { on: page.fit === "wide" && wideOn, id: tabs.includes(id) ? id : tabs[0] || "", args: undefined, restored: true, jump: true };
      layout();
      if (next.on !== want.on || next.id !== want.id || (next.on && up !== next.id)) wish(next);
      else draw();
    }

    /** The project or the language may have changed. */
    function sync() {
      if (language !== currentUiLang()) {
        language = currentUiLang();
        translate();
      }
      if (project === currentProjectId) return;
      project = currentProjectId;
      offered.clear();
      declined.clear();
      before = null;
      full = false;
      if (up) leave();
      touched = false;
      scope = project ? prefs.project(project) : null;
      if (!scope) {
        wish({ on: false, id: fixed()[0] || "", args: undefined, restored: true, jump: true });
        return;
      }
      // Until the server has answered, only what this window remembers is shown:
      // the usual look would flash by and give way to the project's own.
      if (scope.get("panel.open", "")) restore();
      else wish({ on: false, id: fixed()[0] || "", args: undefined, restored: true, jump: true });
      const asked = scope;
      void asked.ready.then(() => {
        // The server's answer, unless the person was quicker.
        if (scope === asked && !touched) restore();
      });
    }

    function translate() {
      if (!drawn) return;
      box.setAttribute("aria-label", i18n("panel.aria"));
      strip.setAttribute("aria-label", i18n("panel.tabs_aria"));
      line.setAttribute("aria-label", i18n("panel.width"));
      name(add, i18n("panel.add"));
      name(fold, i18n("panel.fold"));
      name(showPanel, i18n("panel.show"));
      name(showMenu, i18n("rail.show"));
      back.children[1].textContent = i18n("chrome.view_chat");
      back.lastElementChild.textContent = i18n("rail.asks");
      layout();
      draw();
    }

    // ---- keys -------------------------------------------------------------------------------------

    /** What takes the window for itself, and what only the next Escape is for. */
    const MODAL = ".rail-modal:not([hidden]), #diff-viewer:not(.hidden), #image-preview:not(.hidden), dialog[open]";
    const LIGHT = [
      ".ui-popup", ".menu.open", ".project-menu:not([hidden])", ".browser-menu:not([hidden])", "#cost-popover:not(.hidden)",
      "#context-popover:not(.hidden)", "#palette-menu:not(.hidden)", ".sa-pop:not([hidden])", "[popover]:popover-open",
    ].join(", ");
    const shows = (what) => Boolean(document.querySelector(what));

    /**
     * A key of the window's own. Ctrl+B and Ctrl+J are the window's in the
     * terminal too: folding a side is wanted most while a program runs there.
     * What it costs is that a shell's own Ctrl+B and Ctrl+J do not reach it
     * (tmux's prefix, a second Enter).
     * @param {any} e @returns {(() => void) | null}
     */
    function hotkey(e) {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return null;
      if (e.code === "KeyB") return () => showRail(!railShown());
      if (e.code === "KeyJ") return () => toggle();
      if (e.code === "Backquote" && e.ctrlKey) return toggleTerminal;
      return null;
    }

    /** The terminal comes, or what was there before it. */
    function toggleTerminal() {
      if (current() !== "terminal") {
        before = { on: want.on, id: want.id };
        openTab("terminal");
        return;
      }
      const id = before && tabs.includes(before.id) ? before.id : want.id;
      if (before?.on && id !== "terminal") {
        openTab(id);
        return;
      }
      giveFocusBack();
      wish({ on: false, id, args: undefined, restored: false, jump: false });
      remember();
    }

    if (drawn) {
      let taken = false;
      document.addEventListener("keydown", (e) => (taken = e.key === "Escape" && (shows(MODAL) || shows(LIGHT))), true);
      document.addEventListener("keydown", (e) => {
        if (e.defaultPrevented || e.isComposing || !project || app.hidden) return;
        const run = hotkey(e);
        if (run) {
          if (shows(MODAL)) return;
          e.preventDefault();
          if (!e.repeat) run();
        } else if (e.key === "Escape" && !taken && escapes(e.target)) {
          e.preventDefault();
        }
      });
      window.addEventListener("resize", layout);
      if (typeof MutationObserver === "function") {
        // The page's zoom is a saved setting; no resize tells of it.
        new MutationObserver(layout).observe(root, { attributes: true, attributeFilter: ["data-scale"] });
        // Someone waits for an answer in the chat that the panel covers.
        const ask = document.getElementById("overlay");
        if (ask) new MutationObserver(draw).observe(ask, { attributes: true, attributeFilter: ["class"] });
      }
      layout();
      draw();
    }

    /** One step back towards the chat. @param {any} from @returns {boolean} whether there was one */
    function escapes(from) {
      // A shell has its own use for the key, and so has a text half written.
      if (from?.closest?.(".desk-console") || from?.value) return false;
      if (page.fit === "single" && railShown()) showRail(false);
      else if (full) setFull(false);
      else if (page.fit !== "wide" && want.on) toggle(false);
      else return false;
      return true;
    }

    /** The tab in front of an open panel, or "". */
    function current() {
      return want.on ? want.id : "";
    }

    return {
      register,
      open: openTab,
      close: closeTab,
      current,
      toggle,
      showChat,
      offer,
      withdraw,
      refresh,
      sync,
      layout,
      menuMoves,
      setWidth,
      hotkey,
      /** Sliding or being dragged: what lies over the page keeps away. */
      moving: () => moving,
      fit: () => page.fit,
      menuMax: () => page.menuMax,
      width: () => page.panel,
      tabs: () => tabs.slice(),
      /** Whether the panel is laid out at all, and not only kept in mind. */
      drawn,
    };
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchPanel = panel;
  globalThis.__orchPanelFit = panelFit;
  // ---- the account menu ------------------------------------------------------
  //
  // At the foot of the side menu: the theme, the zoom, the language and the way
  // into the settings. No name and no address: the core sends none.

  const accountMenu = createAccountMenu();

  function createAccountMenu() {
    const button = document.getElementById("rail-settings-btn");
    let popup = null;

    /** @param {string} label @param {string} value @param {[string, string][]} choices @param {(v: string) => void} choose */
    function select(label, value, choices, choose) {
      const row = UI.el("label", "mn-field");
      row.append(UI.el("span", "", label));
      const pick = UI.el("select", "mn-select");
      for (const [id, text] of choices) {
        const option = UI.el("option", "", text);
        option.value = id;
        pick.append(option);
      }
      pick.value = value;
      pick.addEventListener("change", () => choose(pick.value));
      row.append(pick);
      return row;
    }

    /** Theme and zoom go the way the settings page's own do, and it is told. */
    function themeRow() {
      const row = UI.el("div", "mn-field");
      row.append(UI.el("span", "", i18n("account.theme")));
      const seg = UI.el("div", "mn-seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", i18n("account.theme"));
      const buttons = ["system", "light", "dark"].map((id) => {
        const b = UI.el("button", "mn-seg-item", i18n("account.theme_" + id));
        b.type = "button";
        b.setAttribute("aria-pressed", String(savedTheme() === id));
        b.addEventListener("click", () => {
          chooseTheme(id);
          postToSettings({ type: "theme", theme: id });
          for (const other of buttons) other.setAttribute("aria-pressed", String(other === b));
        });
        return b;
      });
      seg.append(...buttons);
      row.append(seg);
      return row;
    }

    function open() {
      const box = UI.el("div", "mn-menu mn-account-menu");
      box.setAttribute("role", "dialog");
      box.setAttribute("aria-label", i18n("account.button"));
      const zoom = [["auto", i18n("account.zoom_auto")], ...SCALE_CHOICES.map((v) => [v, v + "%"])];
      const langs = [["", i18n("account.lang_auto")], ...UI_LANGUAGES.map((l) => [l.id, l.label])];
      const settings = UI.el("button", "mn-item");
      settings.type = "button";
      const icon = UI.el("span", "mn-item-icon");
      icon.innerHTML = orchIconMarkup("gear", { size: "sm" });
      settings.append(icon, UI.el("span", "mn-item-text", i18n("account.all_settings")));
      settings.addEventListener("click", () => {
        popup?.close();
        showRailSettings(true, "general");
      });
      box.append(
        themeRow(),
        select(i18n("account.zoom"), savedScale(), zoom, (v) => {
          chooseScale(v);
          postToSettings({ type: "scale", scale: savedScale() });
        }),
        select(i18n("account.language"), savedUiLang(), langs, (v) => {
          popup?.close();
          applyUiLanguageChoice(v, open);
        }),
        UI.el("hr", "mn-menu-line"),
        settings
      );
      popup = UI.popup(button, box, { onClose: () => (popup = null) });
      box.querySelector?.("button")?.focus();
    }

    button?.addEventListener?.("click", () => (popup ? popup.close() : open()));
    return { open };
  }
  // The log of the work and the agents, beside the chat.
  //
  // In the VS Code panel each takes the place of the messages and data-view on
  // #app says which is up. This page has a panel for them, so the chat stays:
  // what the shared code asks to be shown (setView, 05f-trajectory.js) comes
  // here through `viewHost`, and the same nodes stand in the panel's tabs.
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
      agents(n, busy) {
        count = n;
        running = busy;
        if (n) panel.offer("agents");
        else panel.withdraw("agents");
      },
    };
  }
  bindChatViews();
  // The settings panel's window, on the web.
  //
  // What the panel reads and saves in the core is SettingsHost
  // (ui/vscode/src/shared/settingsHost.js), the same in the editor. Here is
  // what the page does for it: the frame it is in, the project it is about, the
  // look of the page.

  const settingsFrame = document.getElementById("settings-frame");

  /** @param {any} msg */
  function postToSettings(msg) {
    if (!settingsFrame || !settingsFrame.contentWindow) {
      return;
    }
    try {
      settingsFrame.contentWindow.postMessage(msg, window.location.origin);
    } catch (e) {
      // The frame can be gone mid-flight; nothing here is worth throwing over.
    }
  }

  /**
   * What the panel says while there is nothing to read from yet. The gear is
   * reachable the moment a workspace is chosen, before its core is up; the
   * settings follow once it is — onConnected pushes them (see
   * settingsPanelOpen) — and the panel says so instead of "no project".
   */
  const SETTINGS_OPENING_NOTE = () => i18n("start.opening_note");

  /** The core of the project on screen, for as long as an action on it takes. */
  function projectSettings() {
    const conn = currentProjectId ? connFor(currentProjectId) : null;
    return coreSettings(async (method, params) => {
      if (!conn || !conn.isOpen()) {
        throw new Error(pendingOpen() || currentProjectId ? SETTINGS_OPENING_NOTE() : i18n("start.no_project"));
      }
      return conn.send(method, params);
    });
  }

  /** Whether the settings dialog is on screen. */
  function settingsPanelOpen() {
    return Boolean(railSettingsModal) && railSettingsModal.hidden === false;
  }

  /** The bundled catalogue of MCP servers, read once. @type {any} */
  let mcpCatalogFile = null;

  /** Its entries for the project on screen. @returns {Promise<any[]>} */
  async function mcpCatalogEntries() {
    const root = settingsWorkspaceRoot();
    if (!mcpCatalogFile) {
      const res = await fetch("mcp-catalog.json", { method: "GET" }).catch(() => null);
      mcpCatalogFile = res && res.ok ? await res.json().catch(() => null) : null;
    }
    return mapLocalCatalog(mcpCatalogFile, root);
  }

  /** The section to open on the next push; the panel navigates to it once. */
  let settingsPendingSection = "general";

  function settingsProjectEntry() {
    return known.find((p) => p.id === currentProjectId) || null;
  }

  function settingsWorkspaceRoot() {
    const entry = settingsProjectEntry();
    return (entry && entry.path) || "";
  }

  /**
   * Which workspace this is. Everything on these screens is written to that
   * workspace's own .orchestra.yml — provider, models, roles, index, MCP
   * servers, agents are per workspace, not shared — so the panel has to say
   * which one it is editing, or the separation is invisible.
   *
   * Sent before any read, not after all of them: the name is in the project
   * list already. It used to follow the state, and the frame keeps whatever
   * it showed last until told otherwise — so for as long as a slow read held
   * the state back, the panel kept the previous project's name over this
   * project's settings, and looked like it had not noticed the switch.
   */
  function postSettingsWorkspace() {
    const entry = settingsProjectEntry();
    postToSettings({
      type: "workspace",
      name: (entry && entry.name) || "",
      path: (entry && entry.path) || "",
    });
  }

  const settingsHost = new SettingsHost(projectSettings, {
    post: postToSettings,
    subject: () => currentProjectId,
    about: async () => ({
      workspaceRoot: settingsWorkspaceRoot(),
      // Where the binary is and which folder is the root are settings of the
      // editor; here the server knew both before the page was there.
      extension: { binaryPath: "", projectRoot: "" },
      mcpEntries: await mcpCatalogEntries(),
    }),
    section: () => {
      const section = settingsPendingSection;
      settingsPendingSection = "";
      return section;
    },
    // The chat's own pill and gauge show the model too.
    modelSaved: () => void pushLLMInfo(currentProjectId),
  });

  async function pushSettingsState() {
    postSettingsWorkspace();
    await settingsHost.push();
  }

  /** @param {any} msg */
  async function handleSettingsMessage(msg) {
    switch (msg.type) {
      case "backToChat":
        showRailSettings(false);
        return;
      // The frame has stamped and translated itself already; this document
      // keeps the choice and follows it.
      case "setTheme":
        chooseTheme(msg.theme === "light" || msg.theme === "dark" ? msg.theme : "system");
        return;
      case "setScale":
        // The dialog is inside this document, so the frame is scaled with it.
        chooseScale(String(msg.scale || "auto"));
        return;
      case "setLanguage":
        applyUiLanguageChoice(String(msg.lang || ""));
        return;
      case "ready":
        // The frame read what the server had when it loaded; a change still on
        // its way there is only known here.
        postToSettings({ type: "theme", theme: savedTheme() });
        postToSettings({ type: "scale", scale: savedScale() });
        postToSettings({ type: "language", lang: savedUiLang() });
        await pushSettingsState();
        return;
      case "reload":
        await pushSettingsState();
        return;
      case "openExternal":
        // Only the frame can open a window without the parent guessing at
        // pop-up rules, and it is the one that asked.
        postToSettings({ type: "openExternalFromFrame", url: String(msg.url || "") });
        return;
      case "openGraphViewer":
        postToSettings({ type: "toast", kind: "info", key: "set.note.graph_viewer" });
        return;
      case "fetchMcpRegistry":
        // The remote registry is fetched by the extension host, which is not
        // subject to a page's cross-origin rules. Say so rather than spin.
        postToSettings({
          type: "mcpCatalog",
          catalog: {
            version: 1,
            entries: await mcpCatalogEntries(),
            source: "local",
            error: i18n("set.note.registry_local"),
          },
        });
        postToSettings({ type: "mcpCatalogBusy", busy: false, prefetching: false });
        return;
      default:
        await settingsHost.handle(msg);
    }
  }

  if (window.addEventListener) {
    window.addEventListener("message", (event) => {
      // Only the settings frame, and only same-origin: everything else on this
      // channel belongs to the renderer, which 00-web-prelude.js drives.
      if (event.origin !== window.location.origin) {
        return;
      }
      if (!settingsFrame || event.source !== settingsFrame.contentWindow) {
        return;
      }
      const msg = event.data;
      if (!msg || typeof msg !== "object") {
        return;
      }
      void handleSettingsMessage(msg).catch((err) => {
        postToSettings({ type: "error", message: String((err && err.message) || err) });
      });
    });
  }

  /**
   * Called when the dialog opens. The frame is loaded lazily — its 2400 lines
   * of script and a round of RPC are not worth paying for on every page load —
   * and announces itself with "ready", which pushes the state.
   * @param {string} section
   */
  function openSettingsPanel(section) {
    settingsPendingSection = section || "general";
    if (!settingsFrame) {
      return;
    }
    if (!settingsFrame.getAttribute("src")) {
      settingsFrame.setAttribute("src", "settings.html");
      return;
    }
    // Already loaded: ask it to repaint from a fresh read.
    void pushSettingsState();
  }
  // ---- the composer's own messages ---------------------------------------
  //
  // Everything the chat input asks for that is not a turn: the model pill, the
  // Orchestra role breakdown, slash commands, @-file mentions, rewind, the
  // pending-diff bar. 10-adapter-session.js routes here before it gives up on
  // a message, so anything handled below stops being "not available in the
  // web UI yet".
  //
  // All of it is core RPC — runtime.list_providers, runtime.set_model,
  // runtime.get_orchestra, session.compact, session.rewind,
  // session.apply_pending, skill.invoke, tool.call — which is why the VS Code
  // host and this one can answer the same renderer with the same shapes. The
  // handful that genuinely cannot work here (opening an editor, a native diff
  // view) still fall through to the note, and say which.

  /**
   * Route one renderer message. Returning false means "not mine", and the
   * caller says so to the user.
   * @param {any} msg @returns {boolean}
   */
  function handleComposerMessage(msg) {
    switch (msg.type) {
      case "listProviderModels":
        void pushProviderModels();
        return true;

      case "setModel":
        void applyModel(String(msg.model || ""), msg.provider);
        return true;

      case "listOrchestraRoles":
        void pushOrchestraRoles();
        return true;

      case "openSettings":
        showRailSettings(true, typeof msg.section === "string" ? msg.section : "general");
        return true;

      case "openOrchestraSettings":
        showRailSettings(true, "general");
        return true;

      case "slashCommand":
        void runSlashCommand(String(msg.cmd || ""), msg.arg);
        return true;

      case "mentionSearch":
        void searchMentions(String(msg.query || ""));
        return true;

      case "rewindToMessage":
        void rewindToMessage(msg.uiIndex);
        return true;

      case "forkFromMessage":
        void forkFromMessage(msg.uiIndex);
        return true;

      case "applyPending":
        void settlePending(true, msg);
        return true;

      case "discardPending":
        void settlePending(false, msg);
        return true;

      case "cancelQueuedSend":
        // A message waiting for the next turn (62-send-queue.js); one the
        // running turn already took cannot be called back.
        cancelQueuedSend(currentProjectId, String(msg.id || ""));
        return true;

      case "attach":
        void pickAttachments();
        return true;

      case "attachBytes":
        void storeAttachmentBytes(msg);
        return true;

      default:
        return false;
    }
  }

  /* ---- attachments -------------------------------------------------------- */
  //
  // The paperclip posts "attach"; dropping or pasting a file posts
  // "attachBytes" with its contents. The editor's host answers the first
  // with the editor's file dialog and the second by writing the bytes into
  // the workspace itself (ui/vscode/src/chat/panel.ts). This host has neither
  // a dialog of its own nor a filesystem: the desktop shell lends it a native
  // picker (Tauri's dialog plugin), a browser has <input type=file>, and the
  // bytes go to the core — attachments.store keeps them under
  // .orchestra/attachments, inside the workspace, where a turn can read them.

  const IMAGE_ATTACHMENT_EXTS = new Set(["png", "jpg", "jpeg", "gif", "webp", "bmp", "avif", "svg"]);
  /** An image this small travels as a data: URL so the chip can show it. */
  const ATTACHMENT_PREVIEW_MAX_BYTES = 2 * 1024 * 1024;

  /** @param {string} ext */
  function attachmentKind(ext) {
    return IMAGE_ATTACHMENT_EXTS.has(String(ext || "").toLowerCase()) ? "image" : "file";
  }

  /** The renderer's file chip for a path on disk. @param {string} p */
  function attachmentRefFromPath(p) {
    const norm = String(p || "").replace(/\\/g, "/");
    const name = norm.slice(norm.lastIndexOf("/") + 1) || norm;
    const dot = name.lastIndexOf(".");
    const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
    return { name, path: p, ext: ext || undefined, kind: attachmentKind(ext) };
  }

  /**
   * Whether p lies inside root. Paths from the desktop's picker are absolute
   * and spelled as the OS spells them; both sides are folded to forward
   * slashes and, when a drive letter says this is Windows, to one case.
   * @param {string} root @param {string} p
   */
  function pathInsideWorkspace(root, p) {
    let r = String(root || "").replace(/\\/g, "/").replace(/\/+$/, "");
    let q = String(p || "").replace(/\\/g, "/");
    if (!r || !q) {
      return false;
    }
    if (/^[a-z]:/i.test(r)) {
      r = r.toLowerCase();
      q = q.toLowerCase();
    }
    return q === r || q.startsWith(r + "/");
  }

  function workspaceRootNow() {
    return currentProjectId ? projectState(currentProjectId).workspaceRoot || "" : "";
  }

  async function pickAttachments() {
    if (!composerConn()) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    const t = window.__TAURI__;
    if (t && t.dialog && t.dialog.open) {
      let picked;
      try {
        picked = await t.dialog.open({
          multiple: true,
          directory: false,
          title: i18n("composer.attach"),
          defaultPath: workspaceRootNow() || undefined,
        });
      } catch (err) {
        toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_attach"), err) });
        return;
      }
      const paths = (Array.isArray(picked) ? picked : picked ? [picked] : [])
        .map((p) => String(p || ""))
        .filter(Boolean);
      if (!paths.length) {
        return; // cancelled
      }
      // A file inside the workspace is attached where it is — the agent then
      // reads and edits the real file, not a copy. One outside it cannot be
      // read from here: the shell grants this page a picker, not the disk.
      const root = workspaceRootNow();
      const inside = paths.filter((p) => pathInsideWorkspace(root, p));
      const outside = paths.filter((p) => !pathInsideWorkspace(root, p));
      if (inside.length) {
        toRenderer({ type: "filesPicked", files: inside.map(attachmentRefFromPath) });
      }
      if (outside.length) {
        const names = outside.map((p) => attachmentRefFromPath(p).name).join(", ");
        toRenderer({
          type: "systemNote",
          text: i18n("web.not_attached_outside", { names }),
        });
      }
      return;
    }
    // A browser: the page's own file input, made for this click and removed
    // after it. Its files come as bytes, which is the attachBytes path.
    if (!document.body || !document.body.appendChild) {
      return;
    }
    const input = document.createElement("input");
    input.type = "file";
    input.multiple = true;
    input.hidden = true;
    input.addEventListener("change", () => {
      const files = Array.from(input.files || []);
      if (input.remove) {
        input.remove();
      }
      for (const file of files) {
        void storeAttachmentFile(file);
      }
    });
    document.body.appendChild(input);
    input.click();
  }

  /** @param {File} file */
  async function storeAttachmentFile(file) {
    if (!file) {
      return;
    }
    if (file.size > 20 * 1024 * 1024) {
      toRenderer({ type: "systemNote", text: i18n("web.file_too_big", { name: file.name || "file" }) });
      return;
    }
    let dataBase64 = "";
    try {
      dataBase64 = await new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          const s = String(reader.result || "");
          resolve(s.slice(s.indexOf(",") + 1));
        };
        reader.onerror = () => reject(reader.error || new Error("read failed"));
        reader.readAsDataURL(file);
      });
    } catch (err) {
      toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_attach_named", { name: file.name || "file" }), err) });
      return;
    }
    await storeAttachmentBytes({ name: file.name || "attachment", mime: file.type || undefined, dataBase64 });
  }

  /**
   * Bytes to the core, an attachment back. The chip gets a data: preview for
   * a small image — the bytes are right here, and this host serves no files.
   * @param {{name?: string, mime?: string, dataBase64?: string}} msg
   */
  async function storeAttachmentBytes(msg) {
    const dataBase64 = String((msg && msg.dataBase64) || "");
    if (!dataBase64) {
      return;
    }
    const name = String((msg && msg.name) || "attachment");
    const mime = msg && msg.mime ? String(msg.mime) : "";
    const params = { name, data_base64: dataBase64 };
    if (mime) {
      params.mime = mime;
    }
    const r = await composerRpc("attachments.store", params, i18n("web.do_attach"));
    if (!r || !r.path) {
      return; // composerRpc has already said what went wrong
    }
    const ref = {
      name: String(r.name || name),
      path: String(r.path),
      ext: r.ext ? String(r.ext) : undefined,
      kind: r.kind === "image" ? "image" : "file",
    };
    if (ref.kind === "image" && mime.startsWith("image/") && dataBase64.length <= (ATTACHMENT_PREVIEW_MAX_BYTES * 4) / 3) {
      ref.previewUri = `data:${mime};base64,${dataBase64}`;
    }
    toRenderer({ type: "filesPicked", files: [ref] });
  }

  /** The connection for the project on screen, or null. */
  function composerConn() {
    return currentProjectId ? connFor(currentProjectId) : null;
  }

  /** "Could not {what}: {reason}". @param {string} what in the reader's language @param {any} err */
  function actionFailed(what, err) {
    return i18n("web.action_failed", { what, reason: reasonOf(err) });
  }

  /** The chat on screen now, for what is said in it later: see tell. */
  function chatNow() {
    const projectId = currentProjectId;
    const sessionId = projectId ? projectState(projectId).sessionId : "";
    return (/** @type {any} */ msg) => tell(projectId, sessionId, msg);
  }

  /**
   * Run one core method for the composer. Failures are reported in the chat
   * the click was made in.
   * @param {string} method @param {any} params
   * @param {string} what the action, as "could not …" names it
   * @param {string} [projectId] the project on screen when left out
   */
  async function composerRpc(method, params, what, projectId) {
    const say = chatNow();
    try {
      return await liveConn(projectId || currentProjectId).send(method, params || {});
    } catch (err) {
      say({ type: "systemNote", text: actionFailed(what, err) });
      return null;
    }
  }

  /* ---- the model pill --------------------------------------------------- */

  async function pushProviderModels() {
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "providerModels", providers: [], activeProvider: "", activeModel: "" });
      return;
    }
    const r = (await composerRpc("runtime.list_providers", { probe: true }, i18n("web.do_list_providers"))) || {};
    const providers = Array.isArray(r.providers) ? r.providers : [];
    // The same filter the VS Code panel applies: a provider nobody has
    // configured and that offers no models is noise in a picker.
    const listed = providers
      .filter(
        (p) =>
          p.configured ||
          p.active ||
          (p.ready && (Number(p.model_count) > 0 || (Array.isArray(p.models) ? p.models.length : 0) > 0))
      )
      .map((p) => ({
        key: p.key,
        name: p.name,
        active: p.active,
        ready: p.ready,
        models: p.models,
        models_error: p.models_error,
        model_count: p.model_count,
      }));

    if (listed.length === 0) {
      const fallback = await currentConfigModels();
      if (fallback) {
        listed.push(fallback);
      }
    }

    toRenderer({
      type: "providerModels",
      activeProvider: String(r.active_provider || ""),
      activeModel: String(r.active_model || ""),
      providers: listed,
    });
  }

  /**
   * The models the configuration on disk can actually reach, as one entry.
   *
   * A project may set llm.api_base and llm.model and leave llm.provider empty
   * — it works, and the agent answers — but then nothing in the catalogue is
   * "configured", the core probes nothing, and the picker is left saying "no
   * providers" while the chat is talking to a model. runtime.list_models asks
   * the configured endpoint directly, which is the one question that has an
   * answer here.
   *
   * The entry carries no key, so picking a model from it sends setModel with
   * no provider — a plain change of llm.model, which is what the config is.
   * @returns {Promise<any|null>}
   */
  async function currentConfigModels() {
    const conn = composerConn();
    if (!conn) {
      return null;
    }
    try {
      const [models, llm] = await Promise.all([
        conn.send("runtime.list_models", {}),
        conn.send("runtime.get_llm", {}).catch(() => ({})),
      ]);
      const list = Array.isArray(models && models.models) ? models.models : [];
      if (list.length === 0) {
        return null;
      }
      const base = String((llm && llm.api_base) || "").replace(/^https?:\/\//, "");
      return {
        key: "",
        name: base
          ? i18n("web.configured_endpoint_base", { base })
          : i18n("web.configured_endpoint"),
        active: true,
        ready: true,
        models: list,
        model_count: list.length,
      };
    } catch (err) {
      return null;
    }
  }

  /** @param {string} model @param {string} [provider] */
  async function applyModel(model, provider) {
    if (!model) {
      return;
    }
    const params = { model, persist: true };
    if (provider) {
      params.provider = provider;
    }
    const r = await composerRpc("runtime.set_model", params, i18n("web.do_set_model"));
    if (!r) {
      return;
    }
    toRenderer({
      type: "systemNote",
      text: i18n(r.persisted ? "model.changed_saved" : "model.changed", { model: r.model || model }),
    });
    // The pill reads its label off the header message and the gauge its
    // ceiling off contextInfo. Both come from the core's own answer, which
    // now names the new model and the window that goes with it — without
    // this the core had saved the change and the pill still showed the old
    // name over the old window.
    await pushLLMInfo(currentProjectId);
    await pushProviderModels();
  }

  /* ---- the Orchestra pill ------------------------------------------------ */

  async function pushOrchestraRoles() {
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "orchestraRoles", roles: [], defaultTier: "", error: i18n("web.no_workspace") });
      return;
    }
    try {
      const r = (await conn.send("runtime.get_orchestra", {})) || {};
      toRenderer({
        type: "orchestraRoles",
        roles: Array.isArray(r.roles) ? r.roles : [],
        defaultTier: String(r.default_tier || ""),
      });
    } catch (err) {
      // The pill shows the reason in place of the breakdown, so this is not a
      // chat note as well.
      toRenderer({
        type: "orchestraRoles",
        roles: [],
        defaultTier: "",
        error: String((err && err.message) || err),
      });
    }
  }

  /* ---- slash commands ---------------------------------------------------- */

  // A function, not a constant: the language can change while the page is up,
  // and /help must answer in the language the reader has chosen now.
  const slashHelp = () => i18n("web.slash_help");

  /** What "/" already means, so a workspace command of the same name is not
   * offered twice — the same rule the editor's skillSlashNames applies. */
  const BUILTIN_SLASH_NAMES = [
    "clear",
    "compact",
    "help",
    "model",
    "rewind",
    "search",
    "sessions",
    "settings",
    "trust",
    "workflow",
    "workflows",
  ];

  /**
   * This workspace's own commands — skills under .orchestra/skills and
   * ~/.orchestra/skills, plus .claude/commands — into the "/" palette. Only
   * the core can enumerate them, and without this the palette offered the
   * seven built-ins and nothing else, so a project's own command could only
   * be run by typing its whole name and hoping.
   * @param {string} projectId
   */
  async function pushSkillCommands(projectId) {
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) {
      return;
    }
    try {
      const r = (await conn.send("skill.list", {})) || {};
      if (projectId !== currentProjectId) {
        return;
      }
      const skills = (Array.isArray(r.skills) ? r.skills : [])
        .map((s) => ({
          name: String((s && s.name) || "").trim(),
          description: String((s && s.description) || ""),
        }))
        .filter((s) => s.name && BUILTIN_SLASH_NAMES.indexOf(s.name.toLowerCase()) === -1);
      toRenderer({ type: "skillsList", skills });
    } catch (err) {
      // A workspace with no commands — or a core that cannot list them —
      // simply leaves the palette with its built-ins.
    }
  }

  /** @param {string} cmd @param {string} [arg] */
  async function runSlashCommand(cmd, arg) {
    const name = cmd.trim().toLowerCase();
    switch (name) {
      case "/clear":
        await startSession(undefined);
        return;
      case "/compact": {
        const say = chatNow();
        const r = await composerRpc(
          "session.compact",
          { session_id: projectState(currentProjectId).sessionId, query: arg || "" },
          i18n("web.do_compact")
        );
        if (r) {
          say({ type: "systemNote", text: i18n("web.compacted") });
        }
        return;
      }
      // These two used to answer with a sentence about where the control is,
      // which reads as a command that does nothing. They open it instead.
      case "/sessions": {
        // The sidebar is where the web keeps the list; the header's button
        // for it is hidden here, so fall back to it only if there is no rail.
        if (revealSessionList()) {
          return;
        }
        const btn = document.getElementById("session-history-btn");
        if (btn && btn.click) {
          btn.click();
          return;
        }
        toRenderer({ type: "systemNote", text: i18n("web.switch_tabs") });
        return;
      }
      case "/model": {
        const pill = document.getElementById("model-pill");
        if (pill && pill.click) {
          pill.click();
          return;
        }
        toRenderer({ type: "systemNote", text: i18n("web.use_model_pill") });
        return;
      }
      case "/settings":
        showRailSettings(true, "general");
        return;
      case "/trust": {
        // The workspace's own settings take effect (or, with revoke, stop)
        // without restarting the core (docs/security.md).
        const revoke = (arg || "").trim().toLowerCase() === "revoke";
        const projectId = currentProjectId;
        const r = await composerRpc("workspace.trust", revoke ? { revoke: true } : {}, i18n("web.do_trust"));
        if (r) {
          void refreshTrustStatus(projectId);
          const warnings = Array.isArray(r.warnings) && r.warnings.length ? " " + r.warnings.join("; ") : "";
          toRenderer({ type: "systemNote", text: i18n(revoke ? "web.trust_revoked" : "web.trusted") + warnings });
        }
        return;
      }
      case "/help":
        toRenderer({ type: "systemNote", text: slashHelp() });
        return;
      case "/rewind":
        toRenderer({
          type: "systemNote",
          text: i18n("web.rewind_hint"),
        });
        return;
      case "/search":
        await searchSessions(arg || "");
        return;
      case "/workflows":
        await listWorkflows();
        return;
      case "/workflow":
        await runWorkflow(arg || "");
        return;
      default:
        await runSkillCommand(name.replace(/^\//, ""), arg || "");
    }
  }

  /**
   * A slash command that is not built in is a skill name — the same fallback
   * the VS Code panel and the TUI make.
   * @param {string} name @param {string} args
   */
  async function runSkillCommand(name, args) {
    if (!name) {
      return;
    }
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    const say = chatNow();
    try {
      // name + arguments: what internal/core/skill.go reads, and what the
      // editor host sends. Any other spelling arrives as an empty name and
      // the command fails before it starts.
      const r = await sendRun(conn, "skill.invoke", { name, arguments: args });
      const head = i18n("web.skill_result", {
        name: r.skill || name,
        steps: r.steps || 0,
        marker: r.marker || i18n("web.no_marker"),
      });
      say({ type: "systemNote", text: `${head}\n---\n${r.output || ""}` });
    } catch (err) {
      // A name that is not a skill is a typo, not a failure worth a stack.
      say({
        type: "systemNote",
        text: /not found|unknown skill/i.test(reasonOf(err))
          ? i18n("web.unknown_command", { name })
          : actionFailed(i18n("web.do_run_skill", { name }), err),
      });
    }
  }

  /**
   * A skill or a workflow run by a command. What it asks the person names no
   * chat, and goes with it.
   * @param {any} conn @param {string} method @param {any} params
   */
  async function sendRun(conn, method, params) {
    try {
      return (await conn.send(method, params)) || {};
    } finally {
      dropTurnAsk(conn.projectId, "");
      renderProjects();
    }
  }

  /* ---- searching saved chats --------------------------------------------- */

  /**
   * Full-text search across this workspace's saved sessions. The core has
   * shipped session.search since protocol v14 and no interface ever called
   * it, so a conversation you remembered having could only be found by
   * opening chats one at a time.
   *
   * Results land in the sidebar, where the chats already live and a row is
   * already clickable — a list of titles in a chat note would name them
   * without being able to open them.
   * @param {string} query
   */
  async function searchSessions(query) {
    const q = String(query || "").trim();
    if (!q) {
      showSessionSearch("");
      toRenderer({ type: "systemNote", text: i18n("web.search_usage") });
      return;
    }
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    await showSessionSearch(q);
  }

  /* ---- workflows --------------------------------------------------------- */

  /** The workspace's multi-stage workflows, which until now ran only from the CLI. */
  async function listWorkflows() {
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    let rows = [];
    try {
      const r = (await conn.send("workflow.list", {})) || {};
      rows = Array.isArray(r.workflows) ? r.workflows : [];
    } catch (err) {
      toRenderer({ type: "systemNote", text: actionFailed(i18n("web.do_list_workflows"), err) });
      return;
    }
    if (rows.length === 0) {
      toRenderer({
        type: "systemNote",
        text: i18n("web.no_workflows"),
      });
      return;
    }
    const lines = rows.map((w) => {
      const name = String((w && w.name) || "").trim();
      const desc = String((w && w.description) || "").trim();
      const stages = Array.isArray(w && w.stages) ? w.stages.length : 0;
      return `/workflow ${name} — ${desc || i18n("web.no_description")} · ${i18n("web.stages_n", { n: stages })}`;
    });
    toRenderer({ type: "systemNote", text: [i18n("web.workflows_head"), ...lines].join("\n") });
  }

  /**
   * Runs one workflow. Everything after the name is its argument, so
   * "/workflow review the auth package" runs "review" with "the auth package".
   * @param {string} arg
   */
  async function runWorkflow(arg) {
    const raw = String(arg || "").trim();
    if (!raw) {
      await listWorkflows();
      return;
    }
    const space = raw.search(/\s/);
    const name = space === -1 ? raw : raw.slice(0, space);
    const args = space === -1 ? "" : raw.slice(space + 1).trim();
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "systemNote", text: i18n("web.no_workspace") });
      return;
    }
    const say = chatNow();
    say({ type: "systemNote", text: i18n("web.running_workflow", { name }) });
    try {
      // Workflows run stage by stage against the model, so this waits for as
      // long as the run takes; the socket call carries no deadline of its own.
      const r = await sendRun(conn, "workflow.run", { name, arguments: args });
      const stages = Array.isArray(r.stages) ? r.stages : [];
      const took = Number(r.duration_ms) || 0;
      const head = r.failure_reason
        ? i18n("web.workflow_stopped", { name: r.name || name, stage: r.final_stage || "?", reason: r.failure_reason })
        : i18n("web.workflow_done", { name: r.name || name, seconds: Math.round(took / 1000) });
      const body = stages.map((s) => {
        const attempt = s.attempt > 1 ? ` (${i18n("web.attempt_n", { n: s.attempt })})` : "";
        return `  ${s.stage_id}${attempt} → ${s.action}${s.marker ? ` · ${s.marker}` : ""}`;
      });
      say({ type: "systemNote", text: [head, ...body].join("\n") });
    } catch (err) {
      say({
        type: "systemNote",
        text: /not found|unknown workflow/i.test(reasonOf(err))
          ? i18n("web.unknown_workflow", { name })
          : actionFailed(i18n("web.do_run_workflow", { name }), err),
      });
    }
  }

  /* ---- @file mentions ---------------------------------------------------- */

  /**
   * Files for the @ palette. The VS Code panel asks the editor's own index;
   * here the core's glob tool walks the workspace, which is the same set of
   * files the agent can see — and it already honours the project's excludes.
   * @param {string} query
   */
  async function searchMentions(query) {
    const q = query.trim();
    const conn = composerConn();
    if (!conn) {
      toRenderer({ type: "mentionResults", query, files: [] });
      return;
    }
    // A bare @ lists the first files it finds; a query matches anywhere in the
    // name, which is what someone typing three letters expects.
    const pattern = q ? "**/*" + q.replace(/\\/g, "/") + "*" : "**/*";
    let files = [];
    try {
      const r = (await conn.send("tool.call", {
        name: "glob",
        input: { pattern, limit: 200 },
      })) || {};
      const raw = Array.isArray(r.files) ? r.files : [];
      files = raw
        .map((f) => String((f && f.path) || ""))
        .filter(Boolean)
        .map((p) => {
          const norm = p.replace(/\\/g, "/");
          const name = norm.slice(norm.lastIndexOf("/") + 1);
          const dot = name.lastIndexOf(".");
          return { name, path: p, ext: dot > 0 ? name.slice(dot + 1).toLowerCase() : "" };
        })
        // Name matches first, then path matches, each already in glob's order.
        .sort((a, b) => {
          const an = q ? (a.name.toLowerCase().includes(q.toLowerCase()) ? 0 : 1) : 0;
          const bn = q ? (b.name.toLowerCase().includes(q.toLowerCase()) ? 0 : 1) : 0;
          return an - bn;
        })
        .slice(0, 40);
    } catch (err) {
      // An empty palette is the honest answer; the composer stays usable.
      files = [];
    }
    toRenderer({ type: "mentionResults", query, files });
  }

  /* ---- rewind and the pending bar ---------------------------------------- */

  /** @param {any} uiIndex */
  async function rewindToMessage(uiIndex) {
    if (typeof uiIndex !== "number" || uiIndex < 0) {
      return;
    }
    const projectId = currentProjectId;
    const st = projectState(projectId);
    const sessionId = st.sessionId;
    if (!sessionId) {
      return;
    }
    // ui_message_index is what internal/core reads (SessionRewindParams), and
    // what the editor host and the TUI send. Any other spelling decodes as 0,
    // which silently rewinds the whole chat to its first message.
    const r = await composerRpc(
      "session.rewind",
      { session_id: sessionId, ui_message_index: uiIndex },
      i18n("web.do_rewind")
    );
    if (!r) {
      return;
    }
    // The turns that were cut, and the edits they left for review, are gone.
    forgetTurnRecords(projectId, sessionId);
    keepPending(projectId, sessionId, null);
    if (projectId !== currentProjectId || st.sessionId !== sessionId) {
      return;
    }
    // The transcript is now a prefix of what is on screen; repaint it from the
    // core rather than trying to trim the DOM to match.
    await paintSession(projectId, { clear: true });
    void refreshTrajectory(projectId, connFor(projectId), sessionId);
  }

  /**
   * Branch a new chat from a checkpoint, leaving this one intact. The core has
   * had session.fork since protocol v14 and only the TUI ever called it, so in
   * the app the only way to revisit a decision was rewind — which throws the
   * rest of the conversation away.
   * @param {number} uiIndex
   */
  async function forkFromMessage(uiIndex) {
    // Index 0 is refused by the core: the branch is everything BEFORE the
    // point, so it would be an empty chat.
    if (typeof uiIndex !== "number" || uiIndex < 1) {
      return;
    }
    const projectId = currentProjectId;
    const st = projectState(projectId);
    if (!st.sessionId) {
      return;
    }
    // ui_message_index, exclusive, pointing at a user message — the same
    // index rewind takes (SessionForkParams).
    const r = await composerRpc(
      "session.fork",
      { session_id: st.sessionId, ui_message_index: uiIndex },
      i18n("web.do_branch")
    );
    const branchId = String((r && r.session_id) || "");
    if (!branchId) {
      return;
    }
    await openSessionRow(projectId, branchId);
    toRenderer({
      type: "systemNote",
      text: i18n("web.branched"),
    });
  }

  /** Strip the spelling differences between an op path and a diff path. */
  function normPendingPath(p) {
    return String(p || "").trim().replace(/\\/g, "/").replace(/^\.\//, "");
  }

  /**
   * Settle edits waiting for review. The renderer sends back whose edits its
   * bar was showing: by the time the click arrives here the person can be in
   * another chat, or another project, and those edits are not this click's.
   * @param {boolean} apply true applies the staged changes, false discards.
   * @param {{sessionId?: string, projectId?: string, paths?: string[], auto?: boolean}} msg
   *   paths: settle only these files and leave the rest of the turn pending —
   *   the review list's per-file Keep / Drop. auto: an apply the renderer made
   *   itself (access Auto), with no note in the chat for it.
   */
  async function settlePending(apply, msg) {
    const projectId = String(msg.projectId || "") || currentProjectId;
    const st = peekProjectState(projectId);
    if (!st) {
      return; // the project was closed under the click
    }
    const sessionId = String(msg.sessionId || "") || st.sessionId;
    const quiet = msg.auto === true;
    const method = apply ? "session.apply_pending" : "session.discard_pending";
    const only = Array.isArray(msg.paths) ? msg.paths.filter((p) => String(p || "").trim()) : [];
    const r = await composerRpc(
      method,
      // backup asks the applier for .orchestra.bak. The same call in VS Code
      // asks for one; this host wrote without it, so a user whose files are
      // not in git had no way back from an applied change.
      {
        session_id: sessionId,
        ...(apply ? { backup: true } : {}),
        ...(only.length ? { paths: only } : {}),
      },
      i18n(apply ? "web.do_apply" : "web.do_discard"),
      projectId
    );
    if (!r) {
      return;
    }
    const remaining = Array.isArray(r.remaining_ops) ? r.remaining_ops : [];
    const onScreen = sessionOnScreen(projectId, sessionId);
    if (only.length && remaining.length) {
      // The core answers with ops only. The diffs for the files still pending
      // are the ones this page kept, so carry them over filtered down —
      // otherwise the review list would empty out after the first per-file
      // decision and the rest of the turn would lose its diffs.
      const kept = new Set(remaining.map((op) => normPendingPath(op && op.path)));
      const held = st.pending.get(sessionId) || { ops: [], diff: [] };
      const diff = held.diff.filter((d) => kept.has(normPendingPath(d.path)));
      const turnPaths = held.turnPaths && held.turnPaths.filter((p) => kept.has(normPendingPath(p)));
      keepPending(projectId, sessionId, { ops: remaining, diff, turnPaths });
      if (onScreen) {
        // restored: what is left was there before, for Auto too.
        postPending(projectId, sessionId, { restored: true });
      }
    } else {
      keepPending(projectId, sessionId, null);
      if (onScreen) {
        // pendingCleared is what the renderer listens for (07-events.js). The
        // message posted here was "pending", which that switch has no case for,
        // so the bar stayed on screen after the user had applied or discarded.
        toRenderer({ type: "pendingCleared" });
      }
    }
    // "Changes applied" when nothing was applied told the person their click
    // worked while the edits came back; and under Auto it is every edit.
    const settled = apply ? r.applied === true : r.discarded === true;
    if (quiet || !settled || !onScreen) {
      return;
    }
    toRenderer({
      type: "systemNote",
      text: only.length
        ? i18n(apply ? "web.file_applied" : "web.file_discarded", {
            path: only.length === 1 ? only[0] : i18n("web.files_n", { n: only.length }),
          })
        : i18n(apply ? "web.changes_applied" : "web.changes_discarded"),
    });
  }
  // ---- messages sent while a turn runs -------------------------------------
  //
  // Enter during a turn used to stop it: the button was Stop and a typed
  // message threw the work away. Now a message sent while a turn runs goes to
  // that turn (session.interject), and the model reads it at its next step; a
  // turn that cannot take it any more (past its last step, an older core, a
  // message with attachments) leaves it here, and it goes out as the next turn.
  // The queue is the renderer's (05c-busy-palette.js, queueUpdate): an item the
  // turn took is locked — it cannot be called back — and leaves the queue when
  // the user_message event says the model got it.

  let sendQueueSeq = 0;

  /** @param {string} projectId */
  function sendQueueOf(projectId) {
    const st = projectState(projectId);
    if (!st.sendQueue) {
      st.sendQueue = [];
      st.deliveredEarly = new Set();
    }
    return st.sendQueue;
  }

  /** The queue of the chat on screen: every message goes to the chat it was typed in. @param {string} projectId */
  function queuedOnScreen(projectId) {
    const sessionId = projectState(projectId).sessionId;
    return sendQueueOf(projectId).filter((it) => it.sessionId === sessionId);
  }

  /** @param {string} projectId */
  function postSendQueue(projectId) {
    if (projectId !== currentProjectId) {
      return;
    }
    toRenderer({
      type: "queueUpdate",
      // What waits behind another chat's messages is that chat's to show.
      items: queuedOnScreen(projectId).map((it) => ({
        id: it.id,
        preview: it.text,
        fileCount: it.files.length,
        locked: Boolean(it.coreId),
      })),
    });
  }

  /**
   * A send while this project's turn runs. The turn may be another chat's: a
   * project runs one turn at a time, so the message waits for it to end, and
   * is not given to it.
   * @param {string} projectId @param {any} msg
   */
  async function sendWhileBusy(projectId, msg) {
    const st = projectState(projectId);
    const item = {
      id: "q" + ++sendQueueSeq,
      text: String(msg.text || ""),
      files: Array.isArray(msg.files) ? msg.files : [],
      msg,
      sessionId: st.sessionId,
      coreId: "",
      // Its turn was stopped: it goes back to the composer, not out.
      held: false,
    };
    const queue = sendQueueOf(projectId);
    queue.push(item);
    postSendQueue(projectId);
    if (!turnRunsIn(projectId, item.sessionId)) {
      if (queuedOnScreen(projectId).length === 1) {
        toRenderer({ type: "systemNote", text: i18n("web.waits_for_other_chat") });
      }
      return;
    }
    // session.interject carries text: a message with attachments waits for a
    // turn of its own.
    if (item.files.length || !item.text.trim()) {
      return;
    }
    let res = null;
    try {
      res = await connFor(projectId).send("session.interject", { session_id: item.sessionId, content: item.text });
    } catch (err) {
      return; // an older core: the message waits for the next turn
    }
    if (!res || !res.accepted || !res.id || !queue.includes(item)) {
      return;
    }
    const id = String(res.id);
    // The model can reach its next step before this answer is read here.
    if (st.deliveredEarly.has(id)) {
      st.deliveredEarly.delete(id);
      queue.splice(queue.indexOf(item), 1);
    } else {
      item.coreId = id;
    }
    postSendQueue(projectId);
  }

  /**
   * The user_message event: a message the turn took reached the model. It goes
   * into the chat where the model read it.
   * @param {string} projectId @param {string} sessionId @param {any} ev
   */
  function noteInterjectionDelivered(projectId, sessionId, ev) {
    const st = projectState(projectId);
    const queue = sendQueueOf(projectId);
    const id = ev && ev.data && ev.data.id ? String(ev.data.id) : "";
    const i = queue.findIndex((it) => it.coreId !== "" && it.coreId === id);
    if (i >= 0) {
      queue.splice(i, 1);
    } else if (id) {
      st.deliveredEarly.add(id);
    }
    if (sessionOnScreen(projectId, sessionId)) {
      toRenderer({ type: "userInterjection", text: String((ev && ev.content) || "") });
      postSendQueue(projectId);
    }
  }

  /** @param {string} projectId @param {string} id */
  function cancelQueuedSend(projectId, id) {
    const queue = sendQueueOf(projectId);
    const i = queue.findIndex((it) => it.id === id && it.coreId === "");
    if (i >= 0) {
      queue.splice(i, 1);
      postSendQueue(projectId);
    }
  }

  /**
   * After a turn: what it never took waits no longer. Stopped by the person,
   * it goes back into the composer; otherwise it goes out as one next turn.
   * Only the chat on screen sends: a message typed in another one keeps waiting
   * until that chat is opened again. Reports whether a next turn is coming.
   * @param {string} projectId @param {boolean} stopped
   * @param {string=} ended the session whose turn has just ended
   */
  function drainSendQueue(projectId, stopped, ended) {
    const queue = sendQueueOf(projectId);
    for (const it of queue) {
      it.coreId = "";
      if (stopped && it.sessionId === ended) {
        it.held = true;
      }
    }
    // A chat whose history is still being read sends when it is drawn, and so
    // does one whose connection is down: it is drawn again on reconnecting.
    if (projectId !== currentProjectId || projectState(projectId).painting || !chatReady(projectId)) {
      return false;
    }
    const sessionId = projectState(projectId).sessionId;
    const mine = queuedOnScreen(projectId);
    if (!mine.length) {
      return false;
    }
    for (const it of mine) {
      queue.splice(queue.indexOf(it), 1);
    }
    postSendQueue(projectId);
    const held = mine.filter((it) => it.held);
    if (held.length) {
      toRenderer({
        type: "restoreDraft",
        text: held.map((it) => it.text).filter(Boolean).join("\n\n"),
        files: held.flatMap((it) => it.files),
      });
    }
    const items = mine.filter((it) => !it.held);
    if (!items.length) {
      return false;
    }
    const next = Object.assign({}, items[0].msg, {
      text: items.map((it) => it.text).filter(Boolean).join("\n\n"),
      files: items.flatMap((it) => it.files),
    });
    // Once the turn that has just ended is drawn to its end (sendTurn).
    void Promise.resolve().then(() => {
      const st = projectState(projectId);
      if (projectId === currentProjectId && st.sessionId === sessionId && st.inFlightTurnId === null) {
        void sendTurn(next);
      } else {
        queue.push(...items);
        postSendQueue(projectId);
      }
    });
    return true;
  }
  // ---- the Browser view -----------------------------------------------------
  //
  // A fourth segment beside Chat, Trajectory and Graph: a real browser, and an
  // eyedropper that drops what you click into the chat as an attachment — the
  // markup and the CSS that F12 would show for that element, so the model can
  // find the component in the repository and change it.
  //
  // The page itself draws only the chrome: a toolbar, an empty stage and a
  // console drawer. What fills the stage is a webview of its own
  // (ui/desktop/src-tauri/src/browser.rs), an OS view laid over this one: no
  // iframe, because the sites worth inspecting refuse to be framed. The
  // stage's rectangle is measured here and handed to Rust, which keeps the
  // webview over it.
  //
  // Everything the toolbar cannot do by itself goes through two commands:
  // `browser_eval` runs a line in the page, and `browser_cdp` calls the
  // devtools protocol WebView2 already speaks — which is where the screenshot,
  // the hard reload and the two Clear items come from.
  //
  // Desktop only. In a plain browser there is nothing to put a page in, so the
  // tab is never offered rather than offering something that cannot work.

  /** @type {any} */ let browserPane = null;
  /** @type {any} */ let browserStage = null;
  /** @type {any} */ let browserUrlEl = null;
  /** @type {any} */ let browserPickBtn = null;
  /** @type {any} */ let browserMenuBtn = null;
  /** @type {any} */ let browserMenuEl = null;
  /** @type {any} */ let browserLinksBtn = null;
  /** @type {any} */ let browserLinksEl = null;
  /** @type {any} */ let browserSuggestEl = null;
  /** @type {any} */ let browserDockEl = null;
  /** @type {any} */ let browserDockBtn = null;
  /** @type {any} */ let browserSplitEl = null;
  let browserDockOpen = false;
  let browserDockW = 0;
  let browserDragging = false;
  let browserPlaceQueued = false;
  /** @type {any[]} */ let browserSuggested = [];
  let browserSuggestAt = -1;
  /** @type {any} */ let browserStatusEl = null;
  /** @type {any} */ let browserZoomEl = null;
  /** @type {any} */ let browserEngineEl = null;
  /** @type {any} */ let browserAppEl = null;
  let browserOpened = false;
  let browserPickArmed = false;
  let browserZoom = 1;
  /** @type {any[]} */ let browserInstalled = [];

  /** The search engines the address bar falls back to when the text is not a URL. */
  const BROWSER_ENGINES = [
    { id: "google", name: "Google", search: "https://www.google.com/search?q=" },
    { id: "bing", name: "Bing", search: "https://www.bing.com/search?q=" },
    { id: "duckduckgo", name: "DuckDuckGo", search: "https://duckduckgo.com/?q=" },
    { id: "yandex", name: "Yandex", search: "https://yandex.ru/search/?text=" },
  ];

  /** Past this many saved links the oldest drops off. */
  const MAX_LINKS = 60;

  /** How wide the inspector sits beside the page until the user drags it. */
  const BROWSER_DOCK_W = 400;

  /** What each side keeps whatever the line is dragged to. */
  const BROWSER_DOCK_MIN = 260;
  const BROWSER_STAGE_MIN = 320;

  /** How much of where the user has been the bar remembers, and offers. */
  const MAX_HISTORY = 200;
  const MAX_SUGGEST = 8;

  // What the lists keep is sent to the server, which limits the whole of its
  // file: an address past this, or one that carries its own content, is not
  // kept, and the history drops its oldest rows past a size.
  const MAX_URL = 2048;
  const MAX_TITLE = 200;
  const MAX_HISTORY_CHARS = 32 * 1024;

  /** @param {string} url */
  function browserKeepable(url) {
    return url.length <= MAX_URL && !/^data:/i.test(url);
  }

  /** Zoom steps, the ones a browser's menu offers. */
  const BROWSER_ZOOMS = [0.5, 0.67, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3];

  /* ---- what the user chose ------------------------------------------------ */
  //
  // Beside the theme, the scale and the language (05-prefs.js): choices about
  // this window, not in the project's config, because they say how the user
  // likes to work and not what the project is.

  /** @param {string} key @param {string} fallback */
  function browserPref(key, fallback) {
    return prefs.get(key, "") || fallback;
  }

  /** @param {string} key @param {string} value */
  function setBrowserPref(key, value) {
    prefs.set(key, value);
  }

  function browserEngine() {
    const id = browserPref("browser.engine", "google");
    return BROWSER_ENGINES.find((e) => e.id === id) || BROWSER_ENGINES[0];
  }

  /**
   * What the address bar means. A scheme, a host with a dot, localhost or an
   * address is somewhere to go; anything else is something to look up.
   * @param {string} raw @param {string} [search] the engine's query prefix
   * @returns {string}
   */
  function browserAddress(raw, search) {
    const s = String(raw == null ? "" : raw).trim();
    if (!s) return "";
    // A scheme only where an authority follows it: "localhost:5173" is a host
    // and a port, not a scheme.
    if (/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) return s;
    if (/^(localhost|\[[0-9a-f:]+\])(:\d+)?([/?#]|$)/i.test(s)) return `http://${s}`;
    if (/^\d{1,3}(\.\d{1,3}){3}(:\d+)?([/?#]|$)/.test(s)) return `http://${s}`;
    if (!/\s/.test(s) && /^[^\s/@]+\.[a-z]{2,}(:\d+)?([/?#]|$)/i.test(s)) return `https://${s}`;
    return (search || browserEngine().search) + encodeURIComponent(s);
  }

  /**
   * The saved links after one more: newest first, one row per address, and
   * bounded, because the whole list is one setting (05-prefs.js).
   * @param {any[]} list @param {{url: string, title?: string}} entry
   */
  function browserLinksWith(list, entry) {
    const rows = Array.isArray(list) ? list.filter((r) => r && r.url) : [];
    const url = String((entry && entry.url) || "").trim();
    if (!url || !browserKeepable(url)) return rows.slice(0, MAX_LINKS);
    const title = (String((entry && entry.title) || "").trim() || url).slice(0, MAX_TITLE);
    return [{ url, title }].concat(rows.filter((r) => r.url !== url)).slice(0, MAX_LINKS);
  }

  /**
   * What the bar offers for what has been typed so far: the saved links
   * first, because they were kept on purpose, then where the user has been.
   * An empty query offers the most recent of each, which is what a bar that
   * has just been clicked into should show.
   * @param {string} typed @param {any[]} links @param {any[]} history
   * @param {number} [limit]
   */
  function browserSuggest(typed, links, history, limit) {
    const q = String(typed || "").trim().toLowerCase();
    const cap = limit || MAX_SUGGEST;
    const out = [];
    const seen = {};
    const take = (rows, kind) => {
      for (const row of Array.isArray(rows) ? rows : []) {
        if (out.length >= cap) return;
        const url = String((row && row.url) || "");
        if (!url || seen[url]) continue;
        const title = String((row && row.title) || "");
        if (q && url.toLowerCase().indexOf(q) < 0 && title.toLowerCase().indexOf(q) < 0) continue;
        seen[url] = true;
        out.push({ url, title: title || url, kind });
      }
    };
    take(links, "link");
    take(history, "history");
    return out;
  }

  // The three pieces of this view worth testing without a browser
  // (ui/web/scripts/tests/browser.test.mjs reads them off the global).
  globalThis.__orchBrowserAddress = browserAddress;
  globalThis.__orchBrowserLinks = browserLinksWith;
  globalThis.__orchBrowserSuggest = browserSuggest;
  globalThis.__orchBrowserDockFit = browserDockFit;
  globalThis.__orchBrowserStore = { save: saveBrowserLink };
  // The agent's side of the panel, so it can be exercised in a real window
  // without a model in the loop.
  globalThis.__orchBrowserPanelOp = (op, params) => browserPanelOp(op, params);
  globalThis.__orchBrowserAgentSet = (may) => browserAgentSet(may);

  /**
   * The width the dock takes when asked for `want` out of `room`: its own
   * minimum, and never so much that the page has nothing left to show. A
   * window too narrow for both keeps the dock at its minimum and lets the
   * page have the rest, however little that is.
   *
   * @param {number} want @param {number} room
   */
  function browserDockFit(want, room) {
    const most = Math.max(BROWSER_DOCK_MIN, room - BROWSER_STAGE_MIN);
    return Math.round(Math.min(Math.max(want || BROWSER_DOCK_W, BROWSER_DOCK_MIN), most));
  }

  // The developer tools painted in this app's colours: the palette every other
  // view here is drawn from, measured off this page and handed to the painter
  // that runs inside the tools (ui/desktop/devtools-paint.js). It reads every
  // colour they define and restates it in these — a grey as our grey of the
  // same depth, the browser's blue as our accent. Colour only: their type,
  // their icons and the arrangement of their panels stay as they are.
  const BROWSER_PALETTE = [
    ["bg", "--bg"],
    ["surface", "--surface"],
    ["surface2", "--surface-2"],
    ["border", "--border"],
    ["muted2", "--muted-2"],
    ["muted", "--muted-foreground"],
    ["fgDim", "--fg-dim"],
    ["fg", "--fg"],
    ["accent", "--mode-accent"],
  ];

  /** This app's colours as this page has them right now, as JSON. */
  function browserDockPalette() {
    if (typeof window.getComputedStyle !== "function") return "{}";
    const computed = window.getComputedStyle(document.documentElement);
    const out = {};
    for (const [name, ours] of BROWSER_PALETTE) {
      const value = (computed.getPropertyValue(ours) || "").trim();
      if (value) out[name] = value;
    }
    return JSON.stringify(out);
  }

  /** Light or dark, as this window has it — the ground those colours expect. */
  function browserDockTheme() {
    const chosen = document.documentElement.getAttribute("data-theme");
    if (chosen === "light" || chosen === "dark") return chosen;
    const light = typeof window.matchMedia === "function"
      && window.matchMedia("(prefers-color-scheme: light)").matches;
    return light ? "light" : "dark";
  }

  /** What the page and the tools share, the line between them set aside. */
  function browserBodyRoom() {
    const body = browserDockEl && browserDockEl.parentNode;
    if (!body || !body.getBoundingClientRect) return 0;
    const line = browserSplitEl && browserSplitEl.offsetWidth ? browserSplitEl.offsetWidth : 0;
    return body.getBoundingClientRect().width - line;
  }

  /** Put the dock at `want` css pixels of `room`, and answer with what it took. */
  function setBrowserDockWidth(want, room) {
    browserDockW = browserDockFit(want, room);
    if (browserDockEl) browserDockEl.style.flexBasis = `${browserDockW}px`;
    return browserDockW;
  }

  /** @returns {any[]} */
  function browserHistory() {
    try {
      const rows = JSON.parse(browserPref("browser.history", "[]"));
      return Array.isArray(rows) ? rows.filter((r) => r && r.url) : [];
    } catch (e) {
      return [];
    }
  }

  /** Where the panel has just been. Same shape as a saved link, no title. */
  async function rememberBrowserUrl(url) {
    const address = String(url || "");
    if (!address || address.indexOf("about:") === 0 || !browserKeepable(address)) return;
    if (!(await prefs.read())) return;
    const before = browserHistory().filter((r) => browserKeepable(String(r.url)));
    const rows = browserLinksWith(before, { url: address }).slice(0, MAX_HISTORY);
    while (rows.length > 1 && JSON.stringify(rows).length > MAX_HISTORY_CHARS) rows.pop();
    setBrowserPref("browser.history", JSON.stringify(rows));
  }

  /** @returns {any[]} */
  function browserLinks() {
    try {
      const rows = JSON.parse(browserPref("browser.links", "[]"));
      return Array.isArray(rows) ? rows.filter((r) => r && r.url) : [];
    } catch (e) {
      return [];
    }
  }

  /** @param {any[]} rows */
  function setBrowserLinks(rows) {
    setBrowserPref("browser.links", JSON.stringify(rows));
    drawBrowserLinks();
  }

  /** The page open right now, as a link worth keeping. */
  async function saveBrowserLink() {
    const answer = await browserEval("[String(location.href), String(document.title || '')]");
    const url = Array.isArray(answer) ? String(answer[0] || "") : "";
    if (!url || url.startsWith("about:")) return;
    if (!browserKeepable(url)) {
      browserStatus(i18n("browser.link_too_long"));
      return;
    }
    if (!(await browserLinksRead())) return;
    setBrowserLinks(browserLinksWith(browserLinks(), { url, title: String(answer[1] || "") }));
    browserStatus(i18n("browser.link_saved"));
  }

  /** Whether the saved list may be written; says why when it may not. */
  async function browserLinksRead() {
    if (await prefs.read()) return true;
    browserStatus(i18n("browser.links_unread"));
    return false;
  }

  /** @param {string} url */
  async function forgetBrowserLink(url) {
    if (!(await browserLinksRead())) return;
    setBrowserLinks(browserLinks().filter((r) => r.url !== url));
  }

  /** The Tauri bridge, or null when the page is not running in the shell. */
  function browserBridge() {
    const t = window.__TAURI__;
    return t && t.core && typeof t.core.invoke === "function" ? t : null;
  }

  /**
   * Whether the page may lie over its stage. Not while the panel moves: the
   * page is a window of the system and cannot slide with it.
   */
  function browserViewActive() {
    return panel.current() === "browser" && !panel.moving();
  }

  /** A line in the toolbar — the transcript is hidden while this view is up. */
  function browserStatus(text) {
    if (!browserStatusEl) return;
    browserStatusEl.textContent = text;
    browserStatusEl.title = text;
    browserStatusEl.hidden = !text;
  }

  /** One command, with whatever went wrong said where the user is looking. */
  async function browserInvoke(command, args) {
    const t = browserBridge();
    if (!t) return false;
    try {
      await t.core.invoke(command, args || {});
      return true;
    } catch (err) {
      const text = actionFailed(i18n("web.do_browser"), err);
      browserStatus(text);
      toRenderer({ type: "systemNote", text });
      return false;
    }
  }

  /**
   * One line of JavaScript in the page, and what it evaluated to. The shell
   * hands back the result JSON encoded; a page that never answers times out
   * there rather than here.
   * @param {string} js
   * @returns {Promise<any>} undefined when the panel could not answer
   */
  async function browserEval(js) {
    const t = browserBridge();
    if (!t) return undefined;
    try {
      const raw = await t.core.invoke("browser_eval", { js });
      return JSON.parse(String(raw));
    } catch (err) {
      const text = actionFailed(i18n("web.do_browser"), err);
      browserStatus(text);
      return undefined;
    }
  }

  /**
   * One devtools-protocol call on the panel. The same protocol the browser's
   * own F12 speaks, which is where the screenshot and the Clear items come
   * from — WebView2 has no other API for them.
   * @param {string} method @param {any} [params]
   * @param {boolean} [quiet] a failure nobody asked about is not reported
   * @returns {Promise<any>} undefined when the call failed
   */
  async function browserCdp(method, params, quiet) {
    const t = browserBridge();
    if (!t) return undefined;
    try {
      const raw = await t.core.invoke("browser_cdp", {
        method,
        params: JSON.stringify(params || {}),
      });
      return raw ? JSON.parse(String(raw)) : {};
    } catch (err) {
      if (!quiet) {
        const text = actionFailed(i18n("web.do_browser"), err);
        browserStatus(text);
        toRenderer({ type: "systemNote", text });
      }
      return undefined;
    }
  }

  const BROWSER_NOWHERE = { x: 0, y: 0, width: 0, height: 0 };

  /**
   * The stage's rectangle in physical pixels — where the webview has to sit.
   * Physical, not CSS: the display's scaling and the app's own zoom both
   * change what a CSS pixel is, and devicePixelRatio carries them both.
   */
  function browserRect() {
    if (!browserStage || !browserStage.getBoundingClientRect) {
      return BROWSER_NOWHERE;
    }
    const r = browserStage.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    return {
      x: Math.round(r.left * dpr),
      y: Math.round(r.top * dpr),
      width: Math.round(r.width * dpr),
      height: Math.round(r.height * dpr),
    };
  }

  /** The dock's rectangle, in the same physical pixels as the stage's. */
  function browserDockRect() {
    if (!browserDockEl || browserDockEl.hidden || !browserDockEl.getBoundingClientRect) {
      return BROWSER_NOWHERE;
    }
    const r = browserDockEl.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    return {
      x: Math.round(r.left * dpr),
      y: Math.round(r.top * dpr),
      width: Math.round(r.width * dpr),
      height: Math.round(r.height * dpr),
    };
  }

  /** What the page itself opens over everything; the chat beside the view can. */
  const BROWSER_MODALS = ".rail-modal:not([hidden]), #diff-viewer:not(.hidden), #image-preview:not(.hidden), dialog[open]";

  /** One of them came or went. */
  function browserModalChanged() {
    if (browserViewActive() && browserPopupsOver(browserStage)) void browserCover().then(placeBrowser);
    else placeBrowser();
  }

  /** The rectangles of every menu and list open over this view right now. */
  function browserPopupRects() {
    const out = [];
    const add = (el) => {
      if (el && !el.hidden && el.getBoundingClientRect) out.push(el.getBoundingClientRect());
    };
    add(browserSuggestEl);
    add(document.querySelector?.(".studio-options:popover-open"));
    for (const el of document.querySelectorAll?.(BROWSER_MODALS) || []) add(el);
    for (const p of browserPopups) add(p.menu);
    return out;
  }

  /** True when an open popup lies over `el`: that pane has to step aside. */
  function browserPopupsOver(el) {
    if (!el || !el.getBoundingClientRect) return false;
    const r = el.getBoundingClientRect();
    return browserPopupRects().some((p) =>
      p.width > 0 && p.height > 0
      && p.left < r.right && p.right > r.left && p.top < r.bottom && p.bottom > r.top);
  }

  /** Whether `el`, once shown, would lie over the page — measured unseen. */
  function browserWouldCover(el) {
    if (!el || !el.style) return false;
    const hidden = el.hidden;
    el.hidden = false;
    el.style.visibility = "hidden";
    const over = browserPopupsOver(browserStage);
    el.style.visibility = "";
    el.hidden = hidden;
    return over;
  }

  /** @type {Promise<void> | null} */ let browserCovering = null;
  let browserUncoverTimer = 0;

  /**
   * A picture of the page for the time a menu is open over it. The page is an
   * OS view over this one and nothing drawn here can appear on top of it, so
   * while a menu lies over it the view steps aside — and this is what stands
   * in its place: the page as it was a moment ago, not a hole. Taken before
   * the view goes, so there is nothing to see in between.
   */
  function browserCover() {
    if (!browserOpened || !browserStage || !browserStage.style) return Promise.resolve();
    if (browserUncoverTimer) {
      clearTimeout(browserUncoverTimer);
      browserUncoverTimer = 0;
    }
    if (browserStage.style.backgroundImage) return Promise.resolve();
    if (browserCovering) return browserCovering;
    browserCovering = browserCdp(
      "Page.captureScreenshot",
      { format: "jpeg", quality: 80, captureBeyondViewport: false },
      true
    ).then((answer) => {
      browserCovering = null;
      const data = answer && answer.data;
      if (data && browserStage && browserStage.style) {
        browserStage.style.backgroundImage = `url(data:image/jpeg;base64,${data})`;
      }
    });
    return browserCovering;
  }

  /** The page is back; the picture can go, once the view has had a frame. */
  function browserUncover() {
    if (!browserStage || !browserStage.style || !browserStage.style.backgroundImage) return;
    if (browserUncoverTimer) return;
    browserUncoverTimer = setTimeout(() => {
      browserUncoverTimer = 0;
      if (browserStage && !browserPopupsOver(browserStage)) {
        browserStage.style.backgroundImage = "";
      }
    }, 300);
  }

  /**
   * Keep the two webviews over their panes — the page over the stage, the
   * developer tools over the dock — or out of sight while the view is not up,
   * and while a popup lies over one of them: they are OS views over this
   * page, so nothing drawn here can appear on top of them. A menu takes only
   * the pane it covers away, for as long as it is open, and the page leaves
   * its picture behind (browserCover) so nothing seems to vanish.
   *
   * Measured on the next frame, never in the same breath as the change that
   * prompted it: a rectangle read before the layout has run is the old one,
   * which is how the page kept the width the dock had just given back.
   */
  function placeBrowser() {
    if (!browserOpened || browserPlaceQueued) return;
    browserPlaceQueued = true;
    const soon = typeof requestAnimationFrame === "function" ? requestAnimationFrame : setTimeout;
    soon(() => {
      browserPlaceQueued = false;
      // The line may have been dragged, or the window resized under it.
      if (browserDockOpen) setBrowserDockWidth(browserDockW, browserBodyRoom());
      const up = browserViewActive();
      const pageShowing = up && !browserPopupsOver(browserStage);
      const dockShowing = up && browserDockOpen && !browserPopupsOver(browserDockEl);
      void browserInvoke("browser_bounds", {
        rect: pageShowing ? browserRect() : BROWSER_NOWHERE,
      });
      if (pageShowing) browserUncover();
      void browserInvoke("browser_devtools", {
        on: dockShowing,
        rect: dockShowing ? browserDockRect() : BROWSER_NOWHERE,
        theme: browserDockTheme(),
        palette: browserDockPalette(),
      });
    });
  }

  async function openBrowserAt(url) {
    const address = browserAddress(url);
    if (!address) {
      if (browserUrlEl && browserUrlEl.focus) browserUrlEl.focus();
      return;
    }
    if (browserUrlEl) browserUrlEl.value = address;
    if (await browserInvoke("browser_open", { url: address, rect: browserViewActive() ? browserRect() : BROWSER_NOWHERE })) {
      browserOpened = true;
      // Opened while the panel was on its way: it had no place yet.
      placeBrowser();
      browserStatus("");
      void rememberBrowserUrl(address);
    }
  }

  /* ---- what the agent is allowed to see ---------------------------------- */
  //
  // The core asks over "browser/call" (docs/PROTOCOL.md) and this answers. It
  // is the person's own browser on the other end of that request, which is the
  // whole point — the page they are looking at, with their session — and also
  // the whole risk, so the answer to an op that is not permitted, or a view
  // that is not open, is a refusal rather than an exception.
  //
  // Every op's result is a plain object; `{ error }` is how a refusal reads on
  // the wire, because the client's reply channel carries results only.

  /** How many lines of a page the model is shown before the rest is counted. */
  const BROWSER_SNAP_LINES = 300;

  /** Ref → backendNodeId for the last snapshot: what a later click addresses. */
  /** @type {Map<string, number>} */ const browserSnapRefs = new Map();

  /**
   * True when this host has a browser view at all — which is what the turn's
   * `browser_panel` claims. Not the same as having a page: navigating is how
   * the first page arrives, so it must be reachable before there is one.
   */
  function browserPanelAvailable() {
    return Boolean(browserBridge());
  }

  /** True when there is a page loaded for the agent to look at or act in. */
  function browserPanelOpen() {
    return Boolean(browserOpened && browserBridge());
  }

  /** The page's own answer about itself — our script, never the model's. */
  async function browserPanelStatus() {
    const answer = await browserCdp("Runtime.evaluate", {
      expression: "JSON.stringify({url: location.href, title: document.title})",
      returnByValue: true,
    }, true);
    const value = answer && answer.result && answer.result.value;
    let said = {};
    try {
      said = value ? JSON.parse(String(value)) : {};
    } catch (e) {
      said = {};
    }
    return {
      open: true,
      url: String(said.url || (browserUrlEl && browserUrlEl.value) || ""),
      title: String(said.title || ""),
    };
  }

  /**
   * The page as the tools see it: its accessibility tree, flattened to lines a
   * model can read and address. A ref is this panel's own — it names a node of
   * this page in this snapshot, and means nothing to any other browser.
   */
  async function browserPanelSnapshot() {
    await browserCdp("Accessibility.enable", {}, true);
    const answer = await browserCdp("Accessibility.getFullAXTree", {}, true);
    const nodes = (answer && answer.nodes) || [];
    if (!nodes.length) return { error: "the page did not answer with a tree" };

    const byId = new Map();
    for (const node of nodes) byId.set(String(node.nodeId), node);
    browserSnapRefs.clear();

    const lines = [];
    let more = 0;
    let at = 0;
    // What the tree says twice is not worth a line: the box a run of text is
    // laid out in, and the text of a thing that already shows its own name.
    // A model paying by the token should be given the page, not its geometry.
    const SKIP = new Set(["InlineTextBox", "LineBreak", "RootWebArea", "generic", "none", ""]);
    const walk = (node, depth, said) => {
      if (!node) return;
      const role = (node.role && node.role.value) || "";
      const name = String((node.name && node.name.value) || "").replace(/\s+/g, " ").trim();
      let show = !node.ignored && !SKIP.has(role)
        && (name || role === "textbox" || role === "img" || role === "checkbox");
      if (show && role === "StaticText" && name && said.indexOf(name) >= 0) show = false;
      if (show) {
        if (lines.length < BROWSER_SNAP_LINES) {
          const ref = `a${++at}`;
          if (typeof node.backendDOMNodeId === "number") {
            browserSnapRefs.set(ref, node.backendDOMNodeId);
          }
          const pad = "  ".repeat(Math.min(depth, 8));
          const shown = name ? ` "${name.slice(0, 120)}"` : "";
          lines.push(`[${ref}] ${pad}${role}${shown}`);
        } else {
          more++;
        }
      }
      for (const kid of node.childIds || []) {
        walk(byId.get(String(kid)), show ? depth + 1 : depth, show && name ? name : said);
      }
    };
    walk(nodes[0], 0, "");
    if (more) lines.push(`… ${more} more node(s) not shown`);

    const status = await browserPanelStatus();
    const head = `page ${status.url}${status.title ? ` — "${status.title}"` : ""}`;
    return { snapshot: [head].concat(lines).join("\n") };
  }

  /** @param {any} params */
  async function browserPanelScreenshot(params) {
    const answer = await browserCdp("Page.captureScreenshot", {
      format: "png",
      captureBeyondViewport: Boolean(params && params.full_page),
    }, true);
    const data = answer && answer.data;
    if (!data) return { error: "the page did not answer with an image" };
    return { image: String(data) };
  }

  /** What this turn's sender allowed. Read is implied by having a panel. */
  let browserAgentMay = { drive: false, eval: false };

  /**
   * Remember what the turn being sent was allowed to do, so this side can
   * refuse an op above it. The core checks the same thing; this is the half
   * that cannot be talked out of it, because it is the half that owns the
   * browser.
   * @param {{drive?: boolean, eval?: boolean}} may
   */
  function browserAgentSet(may) {
    browserAgentMay = { drive: Boolean(may && may.drive), eval: Boolean(may && may.eval) };
  }

  /** Say in the toolbar what is being done to the page, and by whom. */
  function browserAgentBusy(what) {
    if (browserPane && browserPane.dataset) {
      if (what) browserPane.dataset.agent = what;
      else delete browserPane.dataset.agent;
    }
    if (what) browserStatus(i18n(what === "driving" ? "browser.agent_driving" : "browser.agent_reading"));
    else browserStatus("");
  }

  /** The node a ref or a selector names, as a remote object. */
  async function browserTarget(params) {
    const ref = String((params && params.ref) || "");
    if (ref) {
      const backendNodeId = browserSnapRefs.get(ref);
      if (!backendNodeId) {
        throw new Error(`no element ${ref} on this page — take a snapshot first`);
      }
      const node = await browserCdp("DOM.resolveNode", { backendNodeId }, true);
      const objectId = node && node.object && node.object.objectId;
      if (!objectId) throw new Error(`${ref} is no longer on the page — take a snapshot again`);
      return objectId;
    }
    const selector = String((params && params.element) || "");
    if (!selector) throw new Error("ref or element is required");
    // The selector is the model's, the script around it is ours.
    const found = await browserCdp("Runtime.evaluate", {
      expression: `document.querySelector(${JSON.stringify(selector)})`,
    }, true);
    const objectId = found && found.result && found.result.objectId;
    if (!objectId) throw new Error(`nothing on the page matches ${selector}`);
    return objectId;
  }

  /** Run a function of ours on that node, and answer with what it returned. */
  async function browserOnNode(objectId, fn, args) {
    const answer = await browserCdp("Runtime.callFunctionOn", {
      objectId,
      functionDeclaration: fn,
      arguments: (args || []).map((value) => ({ value })),
      returnByValue: true,
      awaitPromise: true,
    }, true);
    if (answer && answer.exceptionDetails) {
      throw new Error(String(answer.exceptionDetails.text || "the page refused"));
    }
    return answer && answer.result ? answer.result.value : undefined;
  }

  /**
   * A real click where the element is, not element.click(): a page that
   * listens for a press, a hover or a focus gets what it is listening for.
   * An element with no box — hidden, or scrolled out of a clipped container —
   * falls back to the DOM call, which is better than refusing.
   */
  async function browserPanelClick(params) {
    const objectId = await browserTarget(params);
    await browserOnNode(objectId, "function () { this.scrollIntoView({block: 'center', inline: 'center'}); }");
    const box = await browserCdp("DOM.getBoxModel", { objectId }, true);
    const quad = box && box.model && box.model.content;
    if (!quad || quad.length < 8) {
      await browserOnNode(objectId, "function () { this.click(); }");
      return { result: "clicked (no box on the page, so through the DOM)" };
    }
    const x = (quad[0] + quad[2] + quad[4] + quad[6]) / 4;
    const y = (quad[1] + quad[3] + quad[5] + quad[7]) / 4;
    const at = { x, y, button: "left", clickCount: 1 };
    await browserCdp("Input.dispatchMouseEvent", { type: "mouseMoved", ...at }, true);
    await browserCdp("Input.dispatchMouseEvent", { type: "mousePressed", ...at }, true);
    await browserCdp("Input.dispatchMouseEvent", { type: "mouseReleased", ...at }, true);
    return { result: `clicked at ${Math.round(x)},${Math.round(y)}` };
  }

  /** Put text in a field: focus it, take what was there, then type. */
  async function browserPanelType(params) {
    const objectId = await browserTarget(params);
    await browserOnNode(objectId, "function () { this.scrollIntoView({block: 'center'}); this.focus(); " +
      "if (this.select) this.select(); }");
    const text = String((params && params.text) || "");
    await browserCdp("Input.insertText", { text }, true);
    // Frameworks listen for input, and insertText alone does not always reach
    // the ones that watch the property rather than the event.
    await browserOnNode(objectId, "function () { this.dispatchEvent(new Event('input', {bubbles: true})); " +
      "this.dispatchEvent(new Event('change', {bubbles: true})); }");
    return { result: `typed ${text.length} character(s)` };
  }

  /** @param {any} params */
  async function browserPanelFill(params) {
    const fields = (params && params.fields) || [];
    let filled = 0;
    for (const field of fields) {
      await browserPanelType({ ref: field.ref, element: field.element, text: String(field.value || "") });
      filled++;
    }
    return { filled };
  }

  /** @param {any} params */
  async function browserPanelSelect(params) {
    const objectId = await browserTarget(params);
    const value = String((params && params.value) || "");
    const done = await browserOnNode(objectId, "function (want) { " +
      "const option = Array.from(this.options || []).find((o) => o.value === want || o.text === want); " +
      "if (!option) return false; this.value = option.value; " +
      "this.dispatchEvent(new Event('input', {bubbles: true})); " +
      "this.dispatchEvent(new Event('change', {bubbles: true})); return true; }", [value]);
    if (!done) throw new Error(`no option ${value} in that list`);
    return { result: `chose ${value}` };
  }

  /**
   * Open a page — or, when it is the page already open, read it again past
   * the cache. That second case is the one that matters here: a file was
   * edited, the server rebuilt, and what a plain navigation would show is
   * what was already shown.
   *
   * Either way this waits for the page to finish loading before answering,
   * so a screenshot taken on the next line is of the page and not of the
   * white it was about to paint over.
   *
   * @param {any} params
   */
  async function browserPanelNavigate(params) {
    const url = String((params && params.url) || "");
    if (!url) throw new Error("url is required");
    // Bring the view up on the way: the agent driving a browser nobody can
    // see is the thing every switch here exists to prevent.
    panel.open("browser");
    const before = browserOpened ? await browserPanelStatus() : { url: "" };
    const again = Boolean(before.url) && (before.url === url || browserAddress(url) === before.url);
    browserSnapRefs.clear();
    if (again) {
      await browserCdp("Page.reload", { ignoreCache: true }, true);
    } else {
      await openBrowserAt(url);
    }
    const loaded = await browserPanelSettled();
    const after = await browserPanelStatus();
    return {
      result: `${again ? "reloaded" : "opened"} ${after.url}${loaded ? "" : " (still loading)"}`,
    };
  }

  /** Wait for the page to say it has finished loading. Bounded: a page that
   *  streams for ever must not hold the turn. */
  async function browserPanelSettled() {
    const until = Date.now() + 15000;
    for (;;) {
      const answer = await browserCdp("Runtime.evaluate", {
        expression: "document.readyState === 'complete'",
        returnByValue: true,
      }, true);
      if (answer && answer.result && answer.result.value === true) return true;
      if (Date.now() > until) return false;
      await new Promise((r) => setTimeout(r, 200));
    }
  }

  /**
   * Watch for a condition the core described. The conditions are data; the
   * script that checks them is ours, which is why this needs no more
   * permission than looking does.
   * @param {any} params
   */
  async function browserPanelWait(params) {
    const cond = {
      url: String((params && params.url) || ""),
      selector: String((params && params.selector) || ""),
      text: String((params && params.text) || ""),
    };
    const limit = Number((params && params.timeout_ms) || 5000);
    const until = Date.now() + Math.max(500, Math.min(limit, 120000));
    const check = `(() => { const c = ${JSON.stringify(cond)};` +
      " if (c.url && !location.href.includes(c.url)) return false;" +
      " if (c.selector && !document.querySelector(c.selector)) return false;" +
      " if (c.text && !(document.body && document.body.innerText.includes(c.text))) return false;" +
      " return true; })()";
    const said = [
      cond.url ? `a URL containing "${cond.url}"` : "",
      cond.selector ? `an element matching "${cond.selector}"` : "",
      cond.text ? `the text "${cond.text}"` : "",
    ].filter(Boolean).join(" and ");
    for (;;) {
      const answer = await browserCdp("Runtime.evaluate", { expression: check, returnByValue: true }, true);
      if (answer && answer.result && answer.result.value === true) {
        return { found: true, result: `found ${said}` };
      }
      if (Date.now() > until) {
        return { found: false, result: `waited and ${said} did not happen` };
      }
      await new Promise((r) => setTimeout(r, 250));
    }
  }

  /** @param {any} params */
  async function browserPanelEval(params) {
    const expression = String((params && params.expression) || "");
    if (!expression) throw new Error("expression is required");
    const answer = await browserCdp("Runtime.evaluate", {
      expression,
      returnByValue: true,
      awaitPromise: true,
    }, true);
    if (answer && answer.exceptionDetails) {
      throw new Error(String(answer.exceptionDetails.text || "the script threw"));
    }
    const value = answer && answer.result ? answer.result.value : undefined;
    return { result: value === undefined ? "undefined" : JSON.stringify(value) };
  }

  /** Which ops each switch buys. Everything unlisted only looks. */
  const BROWSER_DRIVE_OPS = new Set(["navigate", "click", "type", "fill", "select"]);

  /**
   * One op from the core.
   * @param {string} op @param {any} params
   */
  async function browserPanelOp(op, params) {
    // What the turn was granted comes first, before whether there is a panel:
    // a permission is a property of the turn and does not change under it,
    // while a view can be opened mid-turn — and answering "open the view"
    // to an op that would still be refused afterwards sends the model after
    // the wrong thing. The core checks the same; this is the half that owns
    // the browser, and so the half that cannot be talked out of it.
    if (op === "eval" && !browserAgentMay.eval) {
      return { error: "this turn may not run script in the browser panel" };
    }
    if (BROWSER_DRIVE_OPS.has(op) && !browserAgentMay.drive) {
      return { error: "this turn may look at the browser panel but not act in it" };
    }
    // Navigating is how a first page arrives, so it needs the view, not a
    // page. Everything else needs something already loaded to act on.
    if (op === "navigate" ? !browserPanelAvailable() : !browserPanelOpen()) {
      return {
        error: browserPanelAvailable()
          ? "the browser panel has no page yet — browser.navigate to one first"
          : "this host has no browser view",
      };
    }
    browserAgentBusy(BROWSER_DRIVE_OPS.has(op) || op === "eval" ? "driving" : "reading");
    try {
      switch (op) {
        case "status":
          return await browserPanelStatus();
        case "snapshot":
          return await browserPanelSnapshot();
        case "screenshot":
          return await browserPanelScreenshot(params);
        case "wait":
          return await browserPanelWait(params);
        case "navigate":
          return await browserPanelNavigate(params);
        case "click":
          return await browserPanelClick(params);
        case "type":
          return await browserPanelType(params);
        case "fill":
          return await browserPanelFill(params);
        case "select":
          return await browserPanelSelect(params);
        case "eval":
          return await browserPanelEval(params);
        default:
          return { error: `the browser panel has no op "${op}"` };
      }
    } catch (err) {
      return { error: String((err && err.message) || err) };
    } finally {
      browserAgentBusy("");
    }
  }

  /* ---- what a pick becomes ------------------------------------------------ */

  /**
   * One picked element as the markdown that goes into the conversation: what
   * F12 shows for that node, and nothing else. The markup and the rules are
   * already trimmed by the picker — this only frames them.
   * @param {any} p
   */
  function pickMarkdown(p) {
    const lines = [];
    lines.push(`# Picked <${String(p.tag || "element")}>`);
    lines.push("");
    if (p.url) lines.push(`- page: ${p.url}`);
    if (p.title) lines.push(`- title: ${p.title}`);
    if (p.selector) lines.push(`- selector: \`${p.selector}\``);
    if (p.box) lines.push(`- box: ${p.box.w}×${p.box.h} at ${p.box.x},${p.box.y}`);
    lines.push("", "## Markup", "", "```html", String(p.markup || ""), "```");
    const css = Array.isArray(p.css) ? p.css.filter(Boolean) : [];
    if (css.length) {
      lines.push("", "## CSS that applies", "", "```css", css.join("\n"), "```");
    }
    return lines.join("\n") + "\n";
  }

  /** One element into the composer, from the eyedropper or from the tree. */
  async function attachPick(picked) {
    const name = pickFileName(picked);
    await storeAttachmentBytes({
      name,
      mime: "text/markdown",
      dataBase64: browserBase64(pickMarkdown(picked)),
    });
    const said = i18n("browser.picked", {
      tag: String(picked.tag || "element"),
      url: String(picked.url || ""),
      name,
    });
    browserStatus(said);
    toRenderer({ type: "systemNote", text: said });
  }

  /** UTF-8 text as base64, which is what attachments.store takes. */
  function browserBase64(text) {
    const bytes = new TextEncoder().encode(text);
    let binary = "";
    for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
    return btoa(binary);
  }

  function pickFileName(p) {
    const tag = String(p && p.tag ? p.tag : "element").replace(/[^a-z0-9-]/gi, "");
    const stamp = new Date().toTimeString().slice(0, 8).replace(/:/g, "");
    return `picked-${tag || "element"}-${stamp}.md`;
  }

  /* ---- screenshots -------------------------------------------------------- */

  /**
   * The page, or a part of it, as a PNG in the composer. The devtools protocol
   * returns it already base64 encoded, which is what attachments.store takes,
   * so nothing is decoded on the way.
   * @param {{x: number, y: number, w: number, h: number} | null} [clip]
   */
  async function browserShot(clip) {
    if (!browserOpened) return;
    const params = { format: "png", captureBeyondViewport: false };
    if (clip) {
      params.clip = { x: clip.x, y: clip.y, width: clip.w, height: clip.h, scale: 1 };
    }
    browserStatus(i18n("browser.shooting"));
    const answer = await browserCdp("Page.captureScreenshot", params);
    const data = answer && answer.data;
    if (!data) {
      browserStatus(i18n("browser.shot_failed"));
      return;
    }
    const stamp = new Date().toTimeString().slice(0, 8).replace(/:/g, "");
    const name = `page-${stamp}.png`;
    await storeAttachmentBytes({ name, mime: "image/png", dataBase64: String(data) });
    const said = i18n("browser.shot_taken", { name });
    browserStatus(said);
    toRenderer({ type: "systemNote", text: said });
  }

  /** Drag a rectangle over the page, then shoot exactly that. */
  async function browserShotArea() {
    if (!browserOpened) return;
    if ((await browserEval("window.__orchPick && __orchPick.armArea()")) === undefined) return;
    browserStatus(i18n("browser.area_hint"));
    const started = Date.now();
    while (Date.now() - started < 60000) {
      await new Promise((done) => setTimeout(done, 250));
      const answer = await browserEval("window.__orchPick ? __orchPick.takeArea() : 'idle'");
      if (answer === undefined || answer === "idle") {
        browserStatus("");
        return;
      }
      if (answer && typeof answer === "object") {
        browserStatus("");
        await browserShot(answer);
        return;
      }
    }
    browserStatus("");
  }

  /* ---- the inspector ------------------------------------------------------ */
  //
  // The browser's own developer tools — elements with the live DOM, console,
  // network, sources — docked beside the page instead of opening in the
  // window WebView2 puts them in.
  //
  // They are a page like any other: the browser process the panel runs in
  // serves their frontend, so the shell shows it in a webview of ours over
  // the dock's rectangle (browser_devtools). That process listens for the
  // devtools protocol on a loopback port, which is why the panel has a
  // profile of its own — the port drives every page of its environment, and
  // the page holding this app's capabilities is not in it.

  /**
   * Drag the line between the page and the tools. Both panes follow the line
   * as it moves — they are views of the operating system laid over this one,
   * and the pointer is captured on the press, so the moves keep arriving here
   * while the cursor runs ahead over them. The drag ends on the release, and
   * on anything that would eat the release: a cancelled pointer, the window
   * losing focus.
   *
   * @param {any} handle
   */
  function browserDragSplit(handle) {
    let from = 0;
    let width = 0;
    const move = (e) => {
      if (!browserDragging) return;
      setBrowserDockWidth(width + (from - e.clientX), browserBodyRoom());
      placeBrowser();
    };
    const stop = () => {
      if (!browserDragging) return;
      browserDragging = false;
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
      window.removeEventListener("blur", stop);
      setBrowserPref("browser.dock", String(browserDockW));
      placeBrowser();
    };
    handle.addEventListener("pointerdown", (e) => {
      if (browserDragging) return;
      browserDragging = true;
      from = e.clientX;
      width = browserDockW;
      if (handle.setPointerCapture && e.pointerId !== undefined) {
        try { handle.setPointerCapture(e.pointerId); } catch (err) { /* a mouse that is gone */ }
      }
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", stop);
      window.addEventListener("pointercancel", stop);
      window.addEventListener("blur", stop);
      if (e.preventDefault) e.preventDefault();
    });
  }

  function browserDockToggle() {
    browserDockOpen = !browserDockOpen;
    if (browserDockEl) browserDockEl.hidden = !browserDockOpen;
    if (browserSplitEl) browserSplitEl.hidden = !browserDockOpen;
    if (browserDockBtn) {
      browserDockBtn.setAttribute("aria-pressed", browserDockOpen ? "true" : "false");
    }
    placeBrowser();
  }

  /* ---- the menu ----------------------------------------------------------- */

  /** @param {string} labelKey @param {() => void} onClick */
  function browserMenuItem(labelKey, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "browser-menu-item";
    b.textContent = i18n(labelKey);
    b.setAttribute("data-i18n", labelKey);
    b.addEventListener("click", () => {
      browserClosePopups();
      onClick();
    });
    return b;
  }

  function browserMenuSeparator() {
    const hr = document.createElement("div");
    hr.className = "browser-menu-sep";
    return hr;
  }

  /** A labelled row for the two choices and the zoom. */
  function browserMenuRow(labelKey) {
    const row = document.createElement("div");
    row.className = "browser-menu-row";
    const label = document.createElement("span");
    label.className = "browser-menu-label";
    label.textContent = i18n(labelKey);
    label.setAttribute("data-i18n", labelKey);
    row.appendChild(label);
    return row;
  }

  function browserSetZoom(scale) {
    browserZoom = Math.min(3, Math.max(0.25, scale));
    if (browserZoomEl) browserZoomEl.textContent = `${Math.round(browserZoom * 100)}%`;
    void browserInvoke("browser_zoom", { scale: browserZoom });
  }

  /** @param {number} step -1 or 1 */
  function browserStepZoom(step) {
    const i = BROWSER_ZOOMS.findIndex((z) => Math.abs(z - browserZoom) < 0.001);
    const from = i < 0 ? BROWSER_ZOOMS.indexOf(1) : i;
    const next = BROWSER_ZOOMS[Math.min(BROWSER_ZOOMS.length - 1, Math.max(0, from + step))];
    browserSetZoom(next);
  }

  async function browserCopyUrl() {
    const url = await browserEval("String(location.href)");
    if (typeof url !== "string" || !url) return;
    try {
      await navigator.clipboard.writeText(url);
      browserStatus(i18n("browser.copied"));
    } catch (e) {
      browserStatus(url);
    }
  }

  /** The chosen browser, or the system's own when nothing is chosen. */
  async function browserOpenExternal() {
    const url = (await browserEval("String(location.href)")) || (browserUrlEl && browserUrlEl.value);
    const address = browserAddress(String(url || ""));
    if (!address) return;
    const exe = browserPref("browser.exe", "");
    if (await browserInvoke("browser_external", { url: address, exe })) {
      browserStatus(i18n("browser.opened_outside"));
    }
  }

  /** Everything the page being viewed has stored, and nothing of ours. */
  async function browserClearSite() {
    const origin = await browserEval("String(location.origin)");
    if (typeof origin !== "string" || !origin || origin === "null") return;
    await browserCdp("Storage.clearDataForOrigin", { origin, storageTypes: "all" });
    browserStatus(i18n("browser.cleared"));
  }

  function buildBrowserMenu() {
    const menu = document.createElement("div");
    menu.className = "browser-menu";
    menu.setAttribute("role", "menu");
    menu.hidden = true;

    menu.append(
      browserMenuItem("browser.shot", () => void browserShot(null)),
      browserMenuItem("browser.shot_area", () => void browserShotArea()),
      browserMenuSeparator(),
      browserMenuItem("browser.hard_reload", () => {
        void browserCdp("Page.reload", { ignoreCache: true });
      }),
      browserMenuItem("browser.copy_url", () => void browserCopyUrl()),
      browserMenuItem("browser.open_outside", () => void browserOpenExternal()),
      browserMenuSeparator()
    );

    // Zoom, the row every browser's menu has.
    const zoom = browserMenuRow("browser.zoom");
    const minus = document.createElement("button");
    minus.type = "button";
    minus.className = "browser-menu-step";
    minus.textContent = "−";
    minus.addEventListener("click", () => browserStepZoom(-1));
    browserZoomEl = document.createElement("span");
    browserZoomEl.className = "browser-menu-value";
    browserZoomEl.textContent = "100%";
    const plus = document.createElement("button");
    plus.type = "button";
    plus.className = "browser-menu-step";
    plus.textContent = "+";
    plus.addEventListener("click", () => browserStepZoom(1));
    const reset = document.createElement("button");
    reset.type = "button";
    reset.className = "browser-menu-step";
    reset.textContent = "↺";
    reset.title = i18n("browser.zoom_reset");
    reset.setAttribute("data-i18n-title", "browser.zoom_reset");
    reset.addEventListener("click", () => browserSetZoom(1));
    zoom.append(minus, browserZoomEl, plus, reset);
    menu.appendChild(zoom);

    // Which engine the bar searches with.
    const engine = browserMenuRow("browser.engine");
    browserEngineEl = document.createElement("select");
    browserEngineEl.className = "browser-menu-select";
    for (const e of BROWSER_ENGINES) {
      const opt = document.createElement("option");
      opt.value = e.id;
      opt.textContent = e.name;
      browserEngineEl.appendChild(opt);
    }
    browserEngineEl.value = browserEngine().id;
    browserEngineEl.addEventListener("change", () => {
      setBrowserPref("browser.engine", browserEngineEl.value);
    });
    engine.appendChild(browserEngineEl);
    menu.appendChild(engine);

    // Which browser "open outside" means. The panel itself is always the one
    // the system embeds — Windows lets an app embed WebView2 and nothing else
    // — so the choice is about where a page leaves for, not what draws it.
    const app = browserMenuRow("browser.app");
    browserAppEl = document.createElement("select");
    browserAppEl.className = "browser-menu-select";
    browserAppEl.addEventListener("change", () => {
      setBrowserPref("browser.exe", browserAppEl.value);
    });
    app.appendChild(browserAppEl);
    menu.appendChild(app);
    fillBrowserApps();

    menu.append(
      browserMenuSeparator(),
      browserMenuItem("browser.clear_cookies", () => {
        void browserCdp("Network.clearBrowserCookies", {});
        browserStatus(i18n("browser.cleared"));
      }),
      browserMenuItem("browser.clear_cache", () => {
        void browserCdp("Network.clearBrowserCache", {});
        browserStatus(i18n("browser.cleared"));
      }),
      // The site's own storage, not the profile's: the panel shares a
      // WebView2 profile with this page, and clearing all of it would throw
      // away the app's own theme, language and these very choices.
      browserMenuItem("browser.clear_site", () => void browserClearSite())
    );
    return menu;
  }

  /** The browsers the machine has, asked for once. */
  async function fillBrowserApps() {
    const t = browserBridge();
    if (!t || !browserAppEl) return;
    try {
      browserInstalled = (await t.core.invoke("browser_installed", {})) || [];
    } catch (e) {
      browserInstalled = [];
    }
    while (browserAppEl.firstChild) browserAppEl.removeChild(browserAppEl.firstChild);
    const first = document.createElement("option");
    first.value = "";
    first.textContent = i18n("browser.app_default");
    first.setAttribute("data-i18n", "browser.app_default");
    browserAppEl.appendChild(first);
    for (const b of browserInstalled) {
      const opt = document.createElement("option");
      opt.value = String(b.exe || "");
      opt.textContent = String(b.name || b.exe || "");
      browserAppEl.appendChild(opt);
    }
    const chosen = browserPref("browser.exe", "");
    browserAppEl.value = browserInstalled.some((b) => b.exe === chosen) ? chosen : "";
  }

  /* ---- the toolbar's popups ------------------------------------------- */

  /**
   * What may lie over the page: this toolbar's menus, and what the UI kit shows
   * (04-ui-kit.js), which has no `btn` and looks after itself.
   * @type {any[]}
   */
  const browserPopups = [];

  /**
   * A popup under a toolbar button. One is open at a time, and a click
   * anywhere else closes it.
   * @param {any} wrap @param {any} btn @param {any} menu @param {() => void} [onOpen]
   */
  function browserPopup(wrap, btn, menu, onOpen) {
    btn.setAttribute("aria-haspopup", "menu");
    btn.setAttribute("aria-expanded", "false");
    browserPopups.push({ wrap, btn, menu, onOpen });
    btn.addEventListener("click", () => browserOpenPopup(menu, Boolean(menu.hidden)));
    document.addEventListener("click", (ev) => {
      if (menu.hidden) return;
      const target = ev && ev.target;
      if (wrap.contains && target && wrap.contains(target)) return;
      browserOpenPopup(menu, false);
    });
  }

  /** @param {any} menu the one to show, or null to close them all @param {boolean} on */
  async function browserOpenPopup(menu, on) {
    // Opening over the page: its picture is taken before it is covered.
    if (menu && on && browserWouldCover(menu)) await browserCover();
    // A copy: closing one of the kit's popups takes it off the list.
    for (const p of browserPopups.slice()) {
      if (!p.btn) {
        if (on && p.close) p.close();
        continue;
      }
      const show = p.menu === menu && on;
      p.menu.hidden = !show;
      p.btn.setAttribute("aria-expanded", show ? "true" : "false");
      if (show && p.onOpen) p.onOpen();
    }
    placeBrowser();
  }

  function browserClosePopups() {
    browserOpenPopup(null, false);
    hideBrowserSuggest();
  }

  /* ---- what the bar offers ---------------------------------------------- */

  function hideBrowserSuggest() {
    browserSuggested = [];
    browserSuggestAt = -1;
    const was = browserSuggestEl && !browserSuggestEl.hidden;
    if (browserSuggestEl) browserSuggestEl.hidden = true;
    if (browserUrlEl && browserUrlEl.setAttribute) {
      browserUrlEl.setAttribute("aria-expanded", "false");
    }
    if (was) placeBrowser();
  }

  /** Which row is under the keyboard right now. */
  function markBrowserSuggest() {
    if (!browserSuggestEl || !browserSuggestEl.childNodes) return;
    const rows = browserSuggestEl.childNodes;
    for (let i = 0; i < rows.length; i++) {
      const on = i === browserSuggestAt;
      if (rows[i].setAttribute) rows[i].setAttribute("aria-selected", on ? "true" : "false");
    }
  }

  /** @param {{url: string, title: string}} row */
  function browserSuggestRow(row) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "browser-menu-item browser-suggest-row";
    b.setAttribute("role", "option");
    b.setAttribute("aria-selected", "false");
    const title = document.createElement("span");
    title.className = "browser-suggest-title";
    title.textContent = row.title;
    b.appendChild(title);
    if (row.url !== row.title) {
      const url = document.createElement("span");
      url.className = "browser-suggest-url";
      url.textContent = row.url;
      b.appendChild(url);
    }
    // mousedown, not click: the bar must not lose focus before we are told.
    b.addEventListener("mousedown", (ev) => {
      if (ev && ev.preventDefault) ev.preventDefault();
      hideBrowserSuggest();
      void openBrowserAt(row.url);
    });
    return b;
  }

  /** The list under the bar, rebuilt for what has been typed so far. */
  function drawBrowserSuggest() {
    if (!browserSuggestEl || !browserUrlEl) return;
    const typed = String(browserUrlEl.value || "");
    const rows = browserSuggest(typed, browserLinks(), browserHistory());
    // What the bar would do with the text itself, offered first when that is
    // a search rather than an address.
    const engine = browserEngine();
    const asSearch = typed.trim() && browserAddress(typed).indexOf(engine.search) === 0
      ? [{ url: browserAddress(typed), title: i18n("browser.suggest_search", { q: typed.trim(), engine: engine.name }) }]
      : [];
    browserSuggested = asSearch.concat(rows).slice(0, MAX_SUGGEST + 1);
    while (browserSuggestEl.firstChild) browserSuggestEl.removeChild(browserSuggestEl.firstChild);
    for (const row of browserSuggested) browserSuggestEl.appendChild(browserSuggestRow(row));
    browserSuggestAt = -1;
    const was = !browserSuggestEl.hidden;
    const show = browserSuggested.length > 0;
    const reveal = () => {
      browserSuggestEl.hidden = !show;
      if (browserUrlEl.setAttribute) {
        browserUrlEl.setAttribute("aria-expanded", show ? "true" : "false");
      }
      if (was !== show) placeBrowser();
    };
    // Opening over the page: its picture is taken before it is covered.
    if (show && !was && browserWouldCover(browserSuggestEl)) {
      void browserCover().then(() => {
        if (browserSuggested.length) reveal();
      });
      return;
    }
    reveal();
  }

  /** @param {number} step */
  function moveBrowserSuggest(step) {
    if (!browserSuggested.length) return;
    const last = browserSuggested.length - 1;
    browserSuggestAt =
      browserSuggestAt + step < -1 ? last : browserSuggestAt + step > last ? -1 : browserSuggestAt + step;
    markBrowserSuggest();
  }

  /* ---- the links menu --------------------------------------------------- */

  /** The saved links, drawn fresh: they change while the menu is closed. */
  function drawBrowserLinks() {
    if (!browserLinksEl) return;
    while (browserLinksEl.firstChild) browserLinksEl.removeChild(browserLinksEl.firstChild);
    browserLinksEl.appendChild(browserMenuItem("browser.link_save", () => void saveBrowserLink()));
    browserLinksEl.appendChild(browserMenuSeparator());
    const rows = browserLinks();
    if (!rows.length) {
      const empty = document.createElement("div");
      empty.className = "browser-menu-row browser-menu-label";
      empty.textContent = i18n("browser.links_empty");
      empty.setAttribute("data-i18n", "browser.links_empty");
      browserLinksEl.appendChild(empty);
      return;
    }
    for (const row of rows) {
      const line = document.createElement("div");
      line.className = "browser-link-row";
      const open = document.createElement("button");
      open.type = "button";
      open.className = "browser-menu-item browser-link";
      open.textContent = String(row.title || row.url);
      open.title = String(row.url);
      open.addEventListener("click", () => {
        browserClosePopups();
        void openBrowserAt(String(row.url));
      });
      const drop = document.createElement("button");
      drop.type = "button";
      drop.className = "browser-link-x";
      drop.textContent = "×";
      drop.title = i18n("browser.link_forget");
      drop.setAttribute("aria-label", i18n("browser.link_forget"));
      drop.setAttribute("data-i18n-title", "browser.link_forget");
      drop.setAttribute("data-i18n-aria-label", "browser.link_forget");
      drop.addEventListener("click", () => forgetBrowserLink(String(row.url)));
      line.append(open, drop);
      browserLinksEl.appendChild(line);
    }
  }

  /* ---- the view ----------------------------------------------------------- */

  /**
   * One icon button of the toolbar, in the composer's own button style.
   * @param {string} icon a name in media/icons.js
   * @param {string} titleKey @param {() => void} onClick
   */
  function browserToolButton(icon, titleKey, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "icon-btn browser-tool";
    // A fixed string, none of it from data.
    b.innerHTML = orchIconMarkup(icon, { size: "md" });
    b.title = i18n(titleKey);
    b.setAttribute("aria-label", i18n(titleKey));
    b.setAttribute("data-i18n-title", titleKey);
    b.setAttribute("data-i18n-aria-label", titleKey);
    b.addEventListener("click", onClick);
    return b;
  }

  function ensureBrowserView() {
    if (browserPane) return;
    browserPane = document.createElement("div");
    browserPane.className = "browser-pane";

    const toolbar = document.createElement("div");
    toolbar.className = "browser-toolbar";

    toolbar.append(
      browserToolButton("arrow-left", "browser.back", () => void browserInvoke("browser_navigate", { action: "back" })),
      browserToolButton("arrow-right", "browser.forward", () => void browserInvoke("browser_navigate", { action: "forward" })),
      browserToolButton("reload", "browser.reload", () => void browserInvoke("browser_navigate", { action: "reload" }))
    );

    // The pages worth coming back to, beside the button that reloads this one.
    const linksWrap = document.createElement("div");
    linksWrap.className = "browser-menu-wrap";
    browserLinksBtn = browserToolButton("bookmark", "browser.links", () => {});
    browserLinksEl = document.createElement("div");
    browserLinksEl.className = "browser-menu browser-menu-left";
    browserLinksEl.setAttribute("role", "menu");
    browserLinksEl.hidden = true;
    linksWrap.append(browserLinksBtn, browserLinksEl);
    toolbar.appendChild(linksWrap);
    browserPopup(linksWrap, browserLinksBtn, browserLinksEl, () => drawBrowserLinks());

    const urlWrap = document.createElement("div");
    urlWrap.className = "browser-url-wrap";
    browserUrlEl = document.createElement("input");
    browserUrlEl.type = "text";
    browserUrlEl.className = "browser-url";
    browserUrlEl.placeholder = i18n("browser.url_hint");
    browserUrlEl.setAttribute("data-i18n-placeholder", "browser.url_hint");
    browserUrlEl.setAttribute("role", "combobox");
    browserUrlEl.setAttribute("aria-expanded", "false");
    browserUrlEl.setAttribute("aria-autocomplete", "list");
    browserUrlEl.addEventListener("keydown", (ev) => {
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        if (browserSuggestEl && browserSuggestEl.hidden) drawBrowserSuggest();
        else moveBrowserSuggest(ev.key === "ArrowDown" ? 1 : -1);
        return;
      }
      if (ev.key === "Escape") {
        hideBrowserSuggest();
        return;
      }
      if (ev.key !== "Enter") return;
      ev.preventDefault();
      const chosen = browserSuggested[browserSuggestAt];
      hideBrowserSuggest();
      void openBrowserAt(chosen ? chosen.url : browserUrlEl.value);
    });
    browserUrlEl.addEventListener("input", () => drawBrowserSuggest());
    browserUrlEl.addEventListener("focus", () => drawBrowserSuggest());
    browserUrlEl.addEventListener("blur", () => setTimeout(() => hideBrowserSuggest(), 120));
    // A click anywhere else closes the list too — blur alone is not enough
    // when focus never arrived, and the list hides the page while it is up.
    document.addEventListener("click", (ev) => {
      if (!browserSuggestEl || browserSuggestEl.hidden) return;
      const target = ev && ev.target;
      if (urlWrap.contains && target && urlWrap.contains(target)) return;
      hideBrowserSuggest();
    });
    browserSuggestEl = document.createElement("div");
    browserSuggestEl.className = "browser-menu browser-suggest";
    browserSuggestEl.setAttribute("role", "listbox");
    browserSuggestEl.hidden = true;
    urlWrap.append(browserUrlEl, browserSuggestEl);
    toolbar.appendChild(urlWrap);

    browserStatusEl = document.createElement("span");
    browserStatusEl.className = "browser-status";
    browserStatusEl.hidden = true;
    toolbar.appendChild(browserStatusEl);

    browserPickBtn = browserToolButton("pick", "browser.pick", () => void toggleBrowserPick());
    toolbar.appendChild(browserPickBtn);
    browserDockBtn = browserToolButton("terminal", "browser.console", () => browserDockToggle());
    browserDockBtn.setAttribute("aria-pressed", "false");
    toolbar.appendChild(browserDockBtn);

    const menuWrap = document.createElement("div");
    menuWrap.className = "browser-menu-wrap";
    browserMenuBtn = browserToolButton("dots", "browser.more", () => {});
    browserMenuEl = buildBrowserMenu();
    menuWrap.append(browserMenuBtn, browserMenuEl);
    toolbar.appendChild(menuWrap);
    browserPopup(menuWrap, browserMenuBtn, browserMenuEl);

    browserStage = document.createElement("div");
    browserStage.className = "browser-stage";

    // The inspector sits beside the page, not over it: both are OS views of
    // their own, and the stage shrinks to make room.
    browserDockEl = document.createElement("div");
    browserDockEl.className = "browser-dock";
    browserDockEl.hidden = true;
    browserDockW = Number(browserPref("browser.dock", "")) || BROWSER_DOCK_W;
    browserDockEl.style.flexBasis = `${browserDockW}px`;

    browserSplitEl = document.createElement("div");
    browserSplitEl.className = "browser-split";
    browserSplitEl.hidden = true;
    browserDragSplit(browserSplitEl);

    const body = document.createElement("div");
    body.className = "browser-body";
    body.append(browserStage, browserSplitEl, browserDockEl);

    browserPane.append(toolbar, body);

    if (typeof MutationObserver === "function") {
      const modals = new MutationObserver(browserModalChanged);
      for (const id of ["rail-settings-modal", "diff-viewer", "image-preview"]) {
        const el = document.getElementById(id);
        if (el) modals.observe(el, { attributes: true, attributeFilter: ["class", "hidden"] });
      }
    }
    if (typeof ResizeObserver === "function") {
      new ResizeObserver(() => placeBrowser()).observe(browserStage);
    }
    window.addEventListener("resize", () => placeBrowser());
    // The tools are painted in this app's colours, so they follow a change of
    // theme — the one on the root element, and the system's own where the
    // user has left that to the system.
    if (typeof MutationObserver === "function" && document.documentElement) {
      new MutationObserver(() => placeBrowser()).observe(document.documentElement, {
        attributes: true,
        attributeFilter: ["data-theme"],
      });
    }
    if (typeof window.matchMedia === "function") {
      const scheme = window.matchMedia("(prefers-color-scheme: dark)");
      if (scheme && scheme.addEventListener) {
        scheme.addEventListener("change", () => placeBrowser());
      }
    }
  }

  /** The view as a tab of the panel (44-panel.js). */
  function registerBrowserTab() {
    panel.register({
      id: "browser",
      icon: "access-browser",
      titleKey: "browser.title",
      mount: (host) => host.append(browserPane),
      onShow(_, { restored }) {
        placeBrowser();
        if (!browserOpened && !restored) browserUrlEl?.focus?.({ preventScroll: true });
      },
      // The page goes out of sight but stays loaded, so coming back does not
      // load it again. The panel waits: it must be gone before anything moves.
      onHide() {
        browserClosePopups();
        if (!browserOpened) return undefined;
        browserPickArmed = false;
        syncBrowserPickButton();
        return browserInvoke("browser_hide", {});
      },
      // Its picture stands in for it while the panel is dragged.
      onMove(moving) {
        if (moving) void browserCover().then(placeBrowser);
        else placeBrowser();
      },
    });
  }

  function syncBrowserPickButton() {
    if (!browserPickBtn || !browserPickBtn.setAttribute) return;
    browserPickBtn.setAttribute("aria-pressed", browserPickArmed ? "true" : "false");
  }

  async function toggleBrowserPick() {
    if (!browserOpened) {
      await openBrowserAt(browserUrlEl && browserUrlEl.value);
      if (!browserOpened) return;
    }
    const next = !browserPickArmed;
    if (!(await browserInvoke("browser_pick", { on: next }))) return;
    browserPickArmed = next;
    syncBrowserPickButton();
    browserStatus(next ? i18n("browser.picking") : "");
  }

  (function initBrowserPanel() {
    const t = browserBridge();
    if (!t) return;
    ensureBrowserView();
    registerBrowserTab();

    // The pick arrives as text from a page we do not control: it becomes an
    // attachment the user still has to send, and is never read as a command.
    if (t.event && typeof t.event.listen === "function") {
      void t.event.listen("orchestra://pick", async (ev) => {
        const raw = ev && ev.payload && ev.payload.payload;
        browserPickArmed = false;
        syncBrowserPickButton();
        if (!raw) return;
        let parsed;
        try {
          parsed = JSON.parse(String(raw));
        } catch (err) {
          return;
        }
        if (!parsed || parsed.error) return;
        await attachPick(parsed);
      });

      // The bar follows the page, unless the user is typing in it.
      void t.event.listen("orchestra://browser-url", (ev) => {
        const url = ev && ev.payload && ev.payload.url;
        if (!url || !browserUrlEl || document.activeElement === browserUrlEl) return;
        if (String(url).startsWith("about:")) return;
        browserUrlEl.value = String(url);
        void rememberBrowserUrl(String(url));
      });
    }
  })();
  /* ---- the project's state ----------------------------------------------------
     A button on the graph asks the core for the project's state (project.check)
     and the side panel shows it: a line per criterion, then the findings. The
     same report is what the model reads; nothing here asks a model by itself.
     Before 70-graph.js, which builds the button as it loads. */

  const GRAPH_CHECK_SHOWN = 6;
  let graphCheckOpen = false;
  /** @type {{projectId: string, busy: boolean, error: string, result: any} | null} */
  let graphCheck = null;
  let graphCheckSeq = 0;
  let graphCheckPicked = "";
  let qualityFilter = "";
  let graphCheckAccepting = false;
  /** @type {Set<string>} */ const graphCheckUnfolded = new Set();
  /** @type {any} */ let graphCheckBtn = null;

  function toggleGraphCheck() {
    graphCheckOpen = !graphCheckOpen;
    if (graphCheckBtn) graphCheckBtn.classList.toggle("on", graphCheckOpen);
    if (graphCheckOpen && !graphCheckReport()) void runGraphCheck();
    renderGraphSide();
    scheduleGraphDraw();
  }

  /** The report on screen; another project's is not it. */
  function graphCheckReport() {
    if (!graphCheck || graphCheck.projectId !== currentProjectId || !graphCheck.result) return null;
    return graphCheck.result.report || null;
  }

  async function runGraphCheck() {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) {
      graphCheck = { projectId, busy: false, error: i18n("web.no_workspace"), result: null };
      renderGraphSide();
      return;
    }
    if (graphCheck && graphCheck.busy && graphCheck.projectId === projectId) return;
    const seq = ++graphCheckSeq;
    const before = graphCheckReport() ? graphCheck.result : null;
    graphCheck = { projectId, busy: true, error: "", result: before };
    renderGraphSide();
    let result = before;
    let error = "";
    try {
      result = (await conn.send("project.check", {})) || {};
    } catch (err) {
      error = i18n("graph.check.failed", { detail: String((err && err.message) || err) });
    }
    if (seq !== graphCheckSeq || projectId !== currentProjectId) return;
    graphCheck = { projectId, busy: false, error, result };
    const report = graphCheckReport();
    if (!report || !(report.findings || []).some((f) => f.id === graphCheckPicked)) graphCheckPicked = "";
    renderGraphSide();
    scheduleGraphDraw();
  }

  /** @param {any} f @param {string} reason */
  async function acceptGraphFinding(f, reason) {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) return;
    try {
      await conn.send("project.accept", { id: f.id, reason });
    } catch (err) {
      if (graphCheck && projectId === currentProjectId) {
        graphCheck.error = i18n("graph.check.failed", { detail: String((err && err.message) || err) });
        renderGraphSide();
      }
      return;
    }
    graphCheckAccepting = false;
    if (projectId === currentProjectId) void runGraphCheck();
  }

  function graphCheckPickedFinding() {
    const report = graphCheckOpen ? graphCheckReport() : null;
    if (!report || !graphCheckPicked) return null;
    return (report.findings || []).find((f) => f.id === graphCheckPicked) || null;
  }

  /** What a finding is, in the reader's language. @param {any} f */
  function graphFindingText(f) {
    const v = {
      name: f.subject || "",
      n: (f.units || []).length,
      in: f.in || 0,
      out: f.out || 0,
      lines: f.lines || 0,
      complexity: f.complexity || 0,
    };
    switch (f.kind) {
      case "cycle":
        return i18n("graph.check.kind.cycle", v);
      case "layer_break":
        return i18n("graph.check.kind.layer_break", v);
      case "hub":
        return i18n("graph.check.kind.hub", v);
      case "heavy_func":
        return i18n("graph.check.kind.heavy_func", v);
    }
    return v.name;
  }

  function graphPlaceText(p) {
    return p && p.file ? p.file + (p.line ? ":" + p.line : "") : "";
  }

  /** Where it is and what to do: the lines under a picked finding. @param {any} f */
  function graphFindingDetails(f) {
    const out = [];
    if (f.kind === "cycle") {
      if ((f.circle || []).length) out.push(f.circle.join(" → "));
      for (const d of f.cut || []) {
        out.push(i18n("graph.check.cut", { from: d.from, to: d.to, at: graphPlaceText(d.at) }));
      }
      return out;
    }
    for (const p of f.places || []) out.push(graphPlaceText(p));
    return out.filter(Boolean);
  }

  /** The finding goes into the composer; the person sends it. @param {any} f @param {string} key */
  function askAboutGraphFinding(f, key) {
    const text = [i18n(key, { what: graphFindingText(f) }), ...graphFindingDetails(f)].join("\n");
    inputEl.value = inputEl.value.trim() ? inputEl.value + "\n\n" + text : text;
    setView("chat");
    autoGrow();
    inputEl.focus();
  }

  function graphCheckButton(parent, key, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "graph-tool";
    b.textContent = i18n(key);
    b.addEventListener("click", onClick);
    parent.appendChild(b);
    return b;
  }

  /** @param {any} parent */
  function renderGraphCheck(parent) {
    const head = graphSection(parent, i18n("graph.check.title"));
    const own = graphCheck && graphCheck.projectId === currentProjectId ? graphCheck : null;
    const report = graphCheckReport();
    if (own && own.error) graphEl(head, "graph-check-error", own.error);
    if (own && own.busy) graphEl(head, "graph-empty", i18n("graph.check.busy"));
    if (own && !own.busy && own.result && !own.result.available) {
      graphEl(head, "graph-empty", i18n("graph.check.no_graph"));
    }
    if (report) {
      const criteria = report.criteria || [];
      const checked = criteria.filter(c => c.state !== "unchecked");
      const summary = graphEl(head, "quality-summary");
      const metric = (label, value, cls) => {
        const tile = graphEl(summary, "quality-metric " + cls);
        graphEl(tile, "quality-value", String(value));
        graphEl(tile, "quality-label", i18n(label));
      };
      metric("desk.checked", checked.length + "/" + criteria.length, "checked");
      metric("desk.problems", checked.reduce((n, c) => n + (c.problems || 0), 0), "problems");
      metric("desk.hints", checked.reduce((n, c) => n + (c.hints || 0), 0), "hints");
      for (const c of criteria) renderGraphCriterion(head, c);
      if (qualityFilter) graphCheckButton(head, "desk.all", () => {
        qualityFilter = "";
        renderGraphSide();
      });
      const when = new Date(report.at);
      if (!Number.isNaN(when.getTime())) {
        graphEl(head, "graph-check-note", i18n("graph.check.at", { time: when.toLocaleString() }));
      }
      if (report.first) graphEl(head, "graph-check-note", i18n("graph.check.first"));
    }
    if (!own || !own.busy) graphCheckButton(head, "graph.check.again", () => void runGraphCheck());
    if (!report) return;

    const findings = (report.findings || []).filter(f => !qualityFilter || f.criterion === qualityFilter);
    if (!findings.length) graphEl(head, "graph-check-note", i18n("desk.empty"));
    for (const status of ["new", "known", "accepted"]) {
      const of = findings.filter((f) => (f.status || "known") === status);
      if (!of.length) continue;
      const block = graphSection(parent, i18n("graph.check.group." + status, { n: of.length }));
      const all = graphCheckUnfolded.has(status);
      const shown = all ? of : of.filter((f, i) => i < GRAPH_CHECK_SHOWN || f.id === graphCheckPicked);
      for (const f of shown) renderGraphFinding(block, f);
      if (shown.length < of.length) {
        const more = graphCheckButton(block, "graph.check.more", () => {
          graphCheckUnfolded.add(status);
          renderGraphSide();
        });
        more.textContent = i18n("graph.check.more", { n: of.length - shown.length });
      }
    }
    if ((report.fixed || []).length) {
      const block = graphSection(parent, i18n("graph.check.group.fixed", { n: report.fixed.length }));
      for (const k of report.fixed) graphEl(block, "graph-check-gone", k.subject);
    }

    const cover = graphSection(parent, i18n("graph.check.coverage"));
    for (const lang of Object.keys(report.coverage || {}).sort()) {
      const c = report.coverage[lang];
      const inside = (c.linked || 0) + (c.unresolved || 0);
      graphReadout(cover, lang, inside ? Math.floor((100 * (c.linked || 0)) / inside) + " %" : "—");
    }
    const unread = Object.keys(report.unread || {}).sort();
    if (unread.length) graphEl(cover, "graph-check-note", i18n("graph.check.unread", { langs: unread.join(", ") }));
  }

  function renderGraphCriterion(parent, c) {
    const row = graphEl(parent, "graph-criterion " + c.state);
    if (c.state !== "unchecked") {
      row.tabIndex = 0;
      row.setAttribute("role", "button");
      row.setAttribute("aria-pressed", String(qualityFilter === c.name));
      const filter = () => {
        qualityFilter = qualityFilter === c.name ? "" : c.name;
        graphCheckPicked = "";
        renderGraphSide();
        scheduleGraphDraw();
      };
      row.addEventListener("click", filter);
      row.addEventListener("keydown", e => {
        if (e.key === "Enter" || e.key === " ") { e.preventDefault(); filter(); }
      });
    }
    graphEl(row, "graph-criterion-dot");
    graphEl(row, "graph-criterion-name", i18n("graph.check.criterion." + c.name));
    const said = [];
    if (c.problems) said.push(i18n("graph.check.problems_n", { n: c.problems }));
    if (c.hints) said.push(i18n("graph.check.hints_n", { n: c.hints }));
    if (c.new) said.push(i18n("graph.check.new_n", { n: c.new }));
    if (!said.length) said.push(i18n("graph.check.state." + c.state));
    graphEl(row, "graph-criterion-state", said.join(" · "));
  }

  function renderGraphFinding(parent, f) {
    const open = f.id === graphCheckPicked;
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-finding " + (f.level === "problem" ? "problem" : "hint") + (open ? " open" : "");
    row.textContent = graphFindingText(f);
    row.setAttribute("aria-expanded", open ? "true" : "false");
    row.addEventListener("click", () => {
      graphCheckPicked = open ? "" : f.id;
      graphCheckAccepting = false;
      renderGraphSide();
      scheduleGraphDraw();
    });
    parent.appendChild(row);
    if (!open) return;

    const more = graphEl(parent, "graph-finding-more");
    for (const line of graphFindingDetails(f)) graphEl(more, "graph-finding-line", line);
    const acts = graphEl(more, "graph-finding-acts");
    const place = (f.places || [])[0] || (f.cut || [])[0]?.at;
    if (place?.file) graphCheckButton(acts, "files.open", () => workspaceFiles.preview(place.file, place.line));
    graphCheckButton(acts, "graph.check.fix", () => askAboutGraphFinding(f, "graph.check.fix_prompt"));
    graphCheckButton(acts, "graph.check.explain", () => askAboutGraphFinding(f, "graph.check.explain_prompt"));
    if (f.status === "accepted") return;
    if (!graphCheckAccepting) {
      graphCheckButton(acts, "graph.check.accept", () => {
        graphCheckAccepting = true;
        renderGraphSide();
      });
      return;
    }
    const why = document.createElement("input");
    why.className = "graph-finding-why";
    why.placeholder = i18n("graph.check.accept_why");
    why.addEventListener("keydown", (e) => {
      if (e.key === "Enter") void acceptGraphFinding(f, why.value.trim());
    });
    more.appendChild(why);
    graphCheckButton(more, "graph.check.accept_ok", () => void acceptGraphFinding(f, why.value.trim()));
    why.focus();
  }

  /**
   * The picked finding on the picture: its units ringed, a circle drawn as the
   * way round it. A unit folded away is shown by the folder that holds it.
   * @param {any} ctx @param {any} s @param {number} inv
   */
  function drawGraphFinding(ctx, s, inv) {
    const f = graphCheckPickedFinding();
    if (!f) return;
    const nodeOf = (id) => {
      for (let at = id === "." ? "" : id; ; at = graphParentOf(at)) {
        const node = s.byId.get(at);
        if (node || !at) return node || null;
      }
    };
    const ids = (f.units || []).length ? f.units : (f.places || []).map((p) => p.file);
    ctx.save();
    ctx.strokeStyle = graphCssVar("--error-fg", "#e8836b");
    ctx.lineWidth = 2.4 * inv;
    const way = (f.circle || []).map(nodeOf);
    for (let i = 1; i < way.length; i++) {
      const a = way[i - 1];
      const b = way[i];
      if (!a || !b || a === b) continue;
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(((a.x + b.x) / 2) * 0.35, ((a.y + b.y) / 2) * 0.35, b.x, b.y);
      ctx.stroke();
    }
    for (const node of new Set(ids.map(nodeOf))) {
      if (!node) continue;
      ctx.beginPath();
      ctx.arc(node.x, node.y, node.r + 5 * inv, 0, Math.PI * 2);
      ctx.stroke();
    }
    ctx.restore();
  }
  // ---- the Graph view -------------------------------------------------------
  //
  // A tab of the panel beside the chat: the shape of the project, read
  // from the code knowledge graph the core keeps (.orchestra/ckg.db, over
  // index.graph). The workspace sits in the middle with the files that answer
  // to no folder; every ring outwards is one more level of nesting, and a
  // curve across the rings says symbols in one file call or use symbols in the
  // other — its width how many. Beside the picture a readout of what the index
  // holds (files, folders, symbols, tests, languages) and, for whatever is
  // selected, its neighbours and — for a file — its functions with the first
  // lines of each, read back with index.outline.
  //
  // Built at runtime and web-only: the editor has its own graph viewer.

  const GRAPH_LEVEL = "file";
  /** Past this many drawn nodes the picture folds a level of nesting away. */
  const GRAPH_VISIBLE_CAP = 2600;
  /** Only the heaviest relations are drawn; the rest are in the readout. */
  const GRAPH_LINK_CAP = 600;
  /** Rings never closer than this, nor further apart. */
  const GRAPH_RING_MIN = 110;
  const GRAPH_RING_MAX = 460;

  /** @type {any} */ let graphPane = null;
  /** @type {any} */ let graphStage = null;
  /** @type {any} */ let graphCanvas = null;
  /** @type {any} */ let graphStatsEl = null;
  /** @type {any} */ let graphHintEl = null;
  /** @type {any} */ let graphCardEl = null;
  /** @type {any} */ let graphSideEl = null;
  /** @type {any} */ let graphFilesBtn = null;
  /** @type {any} */ let graphLinksBtn = null;
  /** @type {any} */ let graphDepthOutEl = null;

  /** @type {{projectId: string, available: boolean, nodes: any[], links: any[], stats: any} | null} */
  let graphData = null;
  /** @type {any} */ let graphTree = null;
  /** @type {any} */ let graphLayout = null;
  let graphLoading = false;
  let graphShowFiles = true;
  let graphShowLinks = true;
  let graphDepth = 3;
  let graphDrawQueued = false;
  /** @type {any} */ let graphHover = null;
  /** @type {string} */ let graphSelectedId = "";
  /** @type {any} */ let graphDrag = null;
  /** @type {any} */ let graphOutline = null;
  let graphOutlineSeq = 0;
  let graphOpenSymbol = -1;

  function graphViewActive() {
    return panel.current() === "map";
  }

  /** One colour per language, so a ring of files says what it is made of. */
  const GRAPH_LANG_COLORS = {
    go: "#7fd1e8",
    ts: "#6aa6f5",
    tsx: "#6aa6f5",
    js: "#e6c368",
    jsx: "#e6c368",
    mjs: "#e6c368",
    cjs: "#e6c368",
    py: "#66c288",
    rs: "#e09660",
    java: "#e08484",
    kt: "#c08ae8",
    rb: "#e07a7a",
    php: "#9a8ae0",
    c: "#8fb6d8",
    h: "#8fb6d8",
    cc: "#8fb6d8",
    cpp: "#8fb6d8",
    hpp: "#8fb6d8",
    cs: "#79c6a8",
    css: "#6ad0b0",
    scss: "#6ad0b0",
    html: "#e0906a",
    md: "#9a9aa4",
    json: "#b294e0",
    yml: "#b294e0",
    yaml: "#b294e0",
    toml: "#b294e0",
    sql: "#d0a05a",
    sh: "#86bf86",
  };

  /** @param {string} id */
  function graphExtOf(id) {
    const base = id.slice(id.lastIndexOf("/") + 1);
    const dot = base.lastIndexOf(".");
    return dot > 0 ? base.slice(dot + 1).toLowerCase() : "";
  }

  /** @param {string} id */
  function graphColorFor(id) {
    return GRAPH_LANG_COLORS[graphExtOf(id)] || "";
  }

  function ensureGraphView() {
    if (graphPane) return;
    graphPane = document.createElement("div");
    graphPane.className = "graph-pane";

    const toolbar = document.createElement("div");
    toolbar.className = "graph-toolbar";
    graphStatsEl = document.createElement("span");
    graphStatsEl.className = "graph-stats";

    const depth = document.createElement("span");
    depth.className = "graph-depth";
    const less = graphToolButton("−", "", "graph.depth_less", () => stepGraphDepth(-1));
    graphDepthOutEl = document.createElement("span");
    graphDepthOutEl.className = "graph-depth-value";
    const more = graphToolButton("+", "", "graph.depth_more", () => stepGraphDepth(1));
    depth.append(less, graphDepthOutEl, more);

    graphFilesBtn = graphToolButton("", "graph.files", "graph.files_title", () => {
      graphShowFiles = !graphShowFiles;
      layoutGraph(true);
      renderGraphSide();
      scheduleGraphDraw();
    });
    graphLinksBtn = graphToolButton("", "graph.links", "graph.links_title", () => {
      graphShowLinks = !graphShowLinks;
      syncGraphControls();
      scheduleGraphDraw();
    });
    const fit = graphToolButton("", "graph.fit", "graph.fit_title", () => {
      if (graphLayout) {
        graphLayout.fitPending = true;
        scheduleGraphDraw();
      }
    });
    const refresh = graphToolButton("", "graph.refresh", "graph.refresh_title", () =>
      void loadGraph(true)
    );
    graphCheckBtn = graphToolButton("", "graph.check.title", "graph.check.button_title", toggleGraphCheck);
    toolbar.append(graphStatsEl, graphCheckBtn, depth, graphFilesBtn, graphLinksBtn, fit, refresh);

    const body = document.createElement("div");
    body.className = "graph-body";
    graphStage = document.createElement("div");
    graphStage.className = "graph-stage";
    graphCanvas = document.createElement("canvas");
    graphCanvas.className = "graph-canvas";
    graphHintEl = document.createElement("div");
    graphHintEl.className = "graph-hint";
    graphHintEl.hidden = true;
    graphCardEl = document.createElement("div");
    graphCardEl.className = "graph-card";
    graphCardEl.hidden = true;
    graphStage.append(graphCanvas, graphHintEl, graphCardEl);
    graphSideEl = document.createElement("aside");
    graphSideEl.className = "graph-side";
    body.append(graphStage, graphSideEl);
    graphPane.append(toolbar, body);

    bindGraphCanvas();
    syncGraphControls();
    renderGraphSide();

    if (typeof ResizeObserver === "function") {
      // The stage, not the pane: the side beside it takes width of its own.
      new ResizeObserver(() => scheduleGraphDraw()).observe(graphStage);
    }
  }

  /** @param {string} label @param {string} title @param {() => void} onClick */
  /**
   * One toolbar button. It carries its catalogue keys as data-i18n attributes
   * so a language change can repaint it with applyStaticI18n, the same way the
   * markup in the page is repainted — the toolbar is built once, on first open.
   * @param {string} label a literal glyph, or "" when labelKey supplies the text
   * @param {string} labelKey @param {string} titleKey @param {() => void} onClick
   */
  function graphToolButton(label, labelKey, titleKey, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "graph-tool";
    b.textContent = labelKey ? i18n(labelKey) : label;
    if (labelKey) {
      b.setAttribute("data-i18n", labelKey);
    }
    b.title = i18n(titleKey);
    b.setAttribute("data-i18n-title", titleKey);
    b.addEventListener("click", onClick);
    return b;
  }

  /** @param {number} by */
  function stepGraphDepth(by) {
    if (!graphTree) return;
    const next = Math.max(1, Math.min(graphTree.maxDepth, graphDepth + by));
    if (next === graphDepth) return;
    graphDepth = next;
    layoutGraph(true);
    renderGraphSide();
    scheduleGraphDraw();
  }

  /**
   * Relabel what was built once, when the language changes. The view's chrome
   * is created on first open and never rebuilt, so without this its
   * tool buttons keep whichever language was in force back then.
   */
  function relabelGraphChrome() {
    if (!graphPane) return;
    applyStaticI18n(graphPane);
    // After applyStaticI18n, which would otherwise undo the state-dependent
    // titles the two toggles carry.
    syncGraphControls();
    renderGraphSide();
  }

  function syncGraphControls() {
    if (graphDepthOutEl) {
      const max = graphTree ? graphTree.maxDepth : graphDepth;
      graphDepthOutEl.textContent = i18n("graph.levels", { n: graphDepth, max });
      graphDepthOutEl.title = i18n("graph.levels_title");
    }
    if (graphFilesBtn) {
      graphFilesBtn.classList.toggle("on", graphShowFiles);
      graphFilesBtn.title = i18n(
        graphShowFiles ? "graph.files_on_title" : "graph.files_off_title"
      );
    }
    if (graphLinksBtn) {
      graphLinksBtn.classList.toggle("on", graphShowLinks);
      graphLinksBtn.title = i18n(
        graphShowLinks ? "graph.links_on_title" : "graph.links_off_title"
      );
    }
    if (graphStatsEl && graphLayout) {
      const folders = graphLayout.nodes.filter((n) => n.group === "folder").length;
      const files = graphLayout.nodes.filter((n) => n.group === "file").length;
      const drawn = graphLayout.relationsDrawn;
      const total = graphLayout.relationsTotal;
      graphStatsEl.textContent =
        drawn < total
          ? i18n("graph.stats_heaviest", { folders, files, drawn, total })
          : i18n("graph.stats_links", { folders, files, n: drawn });
    }
  }

  /** @param {string} text */
  function setGraphHint(text) {
    if (!graphHintEl) return;
    graphHintEl.textContent = text;
    graphHintEl.hidden = !text;
  }

  /** @param {boolean} force */
  async function loadGraph(force) {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) {
      graphData = null;
      graphTree = null;
      graphLayout = null;
      setGraphHint(i18n(pendingOpen() ? "web.opening" : "web.no_workspace"));
      if (graphStatsEl) graphStatsEl.textContent = "";
      renderGraphSide();
      return;
    }
    if (!force && graphData && graphData.projectId === projectId) {
      return;
    }
    if (graphLoading) {
      return;
    }
    graphLoading = true;
    setGraphHint(i18n("graph.reading"));
    try {
      const r = (await conn.send("index.graph", { level: GRAPH_LEVEL })) || {};
      if (projectId !== currentProjectId) {
        return; // the user has moved on
      }
      graphData = {
        projectId,
        available: Boolean(r.available),
        nodes: Array.isArray(r.nodes) ? r.nodes : [],
        links: Array.isArray(r.links) ? r.links : [],
        stats: r.stats && typeof r.stats === "object" ? r.stats : {},
      };
      graphSelectedId = "";
      graphOutline = null;
      graphOpenSymbol = -1;
      buildGraphTree();
      layoutGraph(true);
      if (!graphData.available || graphData.nodes.length === 0) {
        setGraphHint("Nothing is indexed yet. Settings → Index & Graph → Rebuild graph, then Refresh here.");
      } else {
        setGraphHint("");
      }
      renderGraphSide();
      scheduleGraphDraw();
    } catch (err) {
      if (projectId === currentProjectId) {
        setGraphHint(
          i18n("graph.read_failed", { detail: String((err && err.message) || err) })
        );
      }
    } finally {
      graphLoading = false;
      if (projectId !== currentProjectId && graphViewActive()) {
        void loadGraph(false); // asked for while this read ran, and turned away
      }
    }
  }

  // A project switch or a new session clears the transcript; the graph is
  // the project's, so it follows the same signal rather than activateProject.
  // "ready" is the project's connection coming up: a graph opened before that
  // had nothing to read and said so.
  window.addEventListener("message", (ev) => {
    if (ev.data && (ev.data.type === "clearMessages" || ev.data.type === "ready") && graphViewActive()) {
      void loadGraph(false);
      if (graphCheckOpen && !graphCheckReport() && currentProjectId && connFor(currentProjectId)?.isOpen()) {
        void runGraphCheck();
      }
    }
  });

  /* ---- the tree ------------------------------------------------------------- */

  /** @param {any} n */
  function graphSymbolCount(n) {
    const m = n && n.meta ? n.meta : {};
    for (const k of Object.keys(m)) {
      if (/символ|symbol/i.test(k) && typeof m[k] === "number") return m[k];
    }
    return 0;
  }

  /** @param {string} id */
  function graphParentOf(id) {
    const i = id.lastIndexOf("/");
    return i > 0 ? id.slice(0, i) : "";
  }

  function graphProjectName() {
    const entry = typeof known !== "undefined" ? known.find((p) => p.id === currentProjectId) : null;
    return (entry && (entry.name || entry.path)) || "workspace";
  }

  /**
   * Folders and files as one tree, the workspace at its root. Every folder in
   * a file's path exists even when the graph named only some of them, so a
   * ring is a level of nesting and nothing hangs off nowhere.
   */
  function buildGraphTree() {
    const root = {
      id: "",
      name: graphProjectName(),
      group: "root",
      depth: 0,
      parent: null,
      children: [],
      symbols: 0,
      files: 0,
      subFiles: 0,
      subSymbols: 0,
      leaves: 0,
      meta: {},
    };
    const byId = new Map([["", root]]);

    const folder = (id) => {
      const have = byId.get(id);
      if (have) return have;
      const parentId = graphParentOf(id);
      const parent = folder(parentId);
      const node = {
        id,
        name: id.slice(parentId ? parentId.length + 1 : 0) || id,
        group: "folder",
        depth: parent.depth + 1,
        parent,
        children: [],
        symbols: 0,
        files: 0,
        subFiles: 0,
        subSymbols: 0,
        leaves: 0,
        meta: {},
      };
      byId.set(id, node);
      parent.children.push(node);
      return node;
    };

    const nodes = graphData ? graphData.nodes : [];
    for (const raw of nodes) {
      if (raw.group === "folder" && raw.id) {
        const f = folder(raw.id);
        f.meta = raw.meta || {};
        if (raw.name) f.name = raw.name;
      }
    }
    for (const raw of nodes) {
      if (raw.group !== "file" || !raw.id) continue;
      const parent = folder(graphParentOf(raw.id));
      const node = {
        id: raw.id,
        name: raw.name || raw.id.slice(raw.id.lastIndexOf("/") + 1),
        group: "file",
        depth: parent.depth + 1,
        parent,
        children: [],
        symbols: graphSymbolCount(raw),
        files: 0,
        subFiles: 1,
        subSymbols: 0,
        leaves: 1,
        meta: raw.meta || {},
      };
      byId.set(node.id, node);
      parent.children.push(node);
    }

    // Roll the counts up and note how deep the tree runs.
    let maxDepth = 1;
    const roll = (n) => {
      let files = n.group === "file" ? 1 : 0;
      let symbols = n.symbols;
      for (const c of n.children) {
        roll(c);
        files += c.subFiles;
        symbols += c.subSymbols;
      }
      n.subFiles = files;
      n.subSymbols = symbols;
      if (n.depth > maxDepth) maxDepth = n.depth;
      // Folders first, then files; each by name, so the picture is the same
      // every time it is drawn.
      n.children.sort((a, b) => {
        if (a.group !== b.group) return a.group === "folder" ? -1 : 1;
        return a.name < b.name ? -1 : a.name > b.name ? 1 : 0;
      });
    };
    roll(root);

    graphTree = { root, byId, maxDepth };
    graphDepth = autoGraphDepth();
  }

  /** @param {number} depth */
  function countGraphVisible(depth) {
    let n = 0;
    const walk = (node) => {
      if (node.depth > depth) return;
      if (node.group === "file" && !graphShowFiles) return;
      n++;
      for (const c of node.children) walk(c);
    };
    walk(graphTree.root);
    return n;
  }

  /** The most nesting that still draws a picture rather than a cloud. */
  function autoGraphDepth() {
    if (!graphTree) return 3;
    let best = 1;
    for (let d = 1; d <= graphTree.maxDepth; d++) {
      if (countGraphVisible(d) > GRAPH_VISIBLE_CAP) break;
      best = d;
    }
    return Math.max(1, Math.min(graphTree.maxDepth, best));
  }

  /* ---- the layout ----------------------------------------------------------- */

  /**
   * A radial tree: the workspace at the centre, one ring per level of nesting,
   * every subtree its own wedge. Deterministic — no simulation to settle, so a
   * thousand files draw as fast as ten and land in the same place twice.
   * @param {boolean} refit
   */
  function layoutGraph(refit) {
    if (!graphTree) {
      graphLayout = null;
      syncGraphControls();
      return;
    }
    if (graphDepth > graphTree.maxDepth) graphDepth = graphTree.maxDepth;

    const visible = [];
    const byId = new Map();
    const pick = (node) => {
      if (node.group === "file" && !graphShowFiles) return null;
      const shown = {
        id: node.id,
        name: node.name,
        group: node.group,
        depth: node.depth,
        meta: node.meta,
        symbols: node.group === "file" ? node.symbols : node.subSymbols,
        files: node.subFiles,
        folded: 0,
        children: [],
        leaves: 1,
        angle: 0,
        radius: 0,
        x: 0,
        y: 0,
        r: 4,
        outW: 0,
        inW: 0,
        neighbours: new Map(),
      };
      if (node.depth < graphDepth) {
        for (const c of node.children) {
          const kid = pick(c);
          if (kid) shown.children.push(kid);
        }
      }
      if (!shown.children.length && node.children.length) {
        // The subtree stops here: say how much of it is folded away.
        shown.folded = node.subFiles - (node.group === "file" ? 1 : 0);
      }
      shown.leaves = shown.children.length
        ? shown.children.reduce((a, c) => a + c.leaves, 0)
        : 1;
      visible.push(shown);
      byId.set(shown.id, shown);
      return shown;
    };
    const root = pick(graphTree.root);

    // Angles by leaf count, so a wide subtree gets a wide wedge; radius by
    // depth, spread so the outermost ring has room for its leaves.
    const leaves = Math.max(1, root.leaves);
    const depthSpan = Math.max(1, graphDepth);
    const ringGap = Math.max(
      GRAPH_RING_MIN,
      Math.min(GRAPH_RING_MAX, (leaves * 17) / (2 * Math.PI * depthSpan))
    );
    const place = (node, a0, a1) => {
      node.angle = (a0 + a1) / 2;
      node.span = a1 - a0;
      node.radius = node.depth * ringGap;
      node.x = Math.cos(node.angle) * node.radius;
      node.y = Math.sin(node.angle) * node.radius;
      node.r =
        node.group === "file"
          ? Math.min(12, 3.4 + Math.sqrt(node.symbols) * 0.7)
          : node.group === "root"
            ? 16
            : Math.min(18, 5.5 + Math.sqrt(node.files + 1) * 1.7);
      let a = a0;
      for (const c of node.children) {
        const span = ((a1 - a0) * c.leaves) / Math.max(1, node.leaves);
        place(c, a, a + span);
        a += span;
      }
    };
    // A hair short of a full turn: the first and last wedge stay apart.
    place(root, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * 0.997);

    // Links: containment from the tree, relations from the graph, both folded
    // onto whichever ancestor is actually drawn.
    const links = [];
    const index = new Map(visible.map((n, i) => [n.id, i]));
    for (const n of visible) {
      for (const c of n.children) {
        links.push({ a: index.get(n.id), b: index.get(c.id), rel: "in_folder", w: 1 });
      }
    }
    const visibleAncestor = (id) => {
      let node = graphTree.byId.get(id);
      while (node && !byId.has(node.id)) node = node.parent;
      return node ? node.id : null;
    };
    const weights = new Map();
    for (const l of graphData ? graphData.links : []) {
      if (l.relation === "in_folder") continue;
      const a = visibleAncestor(l.source);
      const b = visibleAncestor(l.target);
      if (a === null || b === null || a === b) continue;
      const key = a + "\u0000" + b;
      weights.set(key, (weights.get(key) || 0) + (Number(l.weight) || 1));
    }
    const relations = [];
    for (const [key, w] of weights) {
      const [a, b] = key.split("\u0000");
      const ia = index.get(a);
      const ib = index.get(b);
      if (ia === undefined || ib === undefined) continue;
      relations.push({ a: ia, b: ib, rel: "calls", w });
      const na = visible[ia];
      const nb = visible[ib];
      na.outW += w;
      nb.inW += w;
      na.neighbours.set(b, (na.neighbours.get(b) || 0) + w);
      nb.neighbours.set(a, (nb.neighbours.get(a) || 0) + w);
    }
    // Every relation counts towards a node's own numbers and its list of
    // neighbours; only the heaviest are drawn, or the picture is a haze.
    relations.sort((x, y) => y.w - x.w);
    for (const e of relations.slice(0, GRAPH_LINK_CAP)) links.push(e);
    const relationsDrawn = Math.min(relations.length, GRAPH_LINK_CAP);
    const relationsTotal = relations.length;

    const keep = graphLayout && !refit ? graphLayout : null;
    graphLayout = {
      nodes: visible,
      links,
      byId,
      index,
      relationsDrawn,
      relationsTotal,
      ringGap,
      maxRadius: depthSpan * ringGap,
      scale: keep ? keep.scale : 1,
      tx: keep ? keep.tx : 0,
      ty: keep ? keep.ty : 0,
      fitPending: !keep,
      moved: keep ? keep.moved : false, // by the person: a new size leaves it there
    };
    graphHover = null;
    syncGraphControls();
  }

  function graphCssVar(name, fallback) {
    try {
      const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
      return v || fallback;
    } catch (e) {
      return fallback;
    }
  }

  function fitGraphToView(width, height) {
    const s = graphLayout;
    if (!s || !s.nodes.length) return;
    let reach = 1;
    for (const n of s.nodes) reach = Math.max(reach, n.radius + n.r);
    const span = reach * 2 + 60;
    s.scale = Math.max(0.04, Math.min(2.5, Math.min((width - 32) / span, (height - 32) / span)));
    s.tx = width / 2;
    s.ty = height / 2;
    s.moved = false;
  }

  function scheduleGraphDraw() {
    if (graphDrawQueued) return;
    graphDrawQueued = true;
    requestAnimationFrame(() => {
      graphDrawQueued = false;
      drawGraph();
    });
  }

  function drawGraph() {
    if (!graphViewActive() || !graphCanvas || !graphCanvas.getContext) return;
    const rect = graphCanvas.getBoundingClientRect();
    const width = Math.max(1, Math.floor(rect.width));
    const height = Math.max(1, Math.floor(rect.height));
    const dpr = window.devicePixelRatio || 1;
    if (graphCanvas.width !== Math.floor(width * dpr) || graphCanvas.height !== Math.floor(height * dpr)) {
      graphCanvas.width = Math.floor(width * dpr);
      graphCanvas.height = Math.floor(height * dpr);
      if (graphLayout && !graphLayout.moved) graphLayout.fitPending = true;
    }
    const ctx = graphCanvas.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, width, height);
    const s = graphLayout;
    if (!s) return;
    if (s.fitPending) {
      fitGraphToView(width, height);
      s.fitPending = false;
    }

    const fg = graphCssVar("--fg", "#e6e6ea");
    const muted = graphCssVar("--muted-foreground", "#86868d");
    const accent = graphCssVar("--foreground", "#ededee");
    const border = graphCssVar("--border", "#2b2b30");
    const surface = graphCssVar("--surface", "#1f1f23");
    const focus = graphSelectedId ? s.byId.get(graphSelectedId) : null;
    const hot = graphHover || focus;

    ctx.save();
    ctx.translate(s.tx, s.ty);
    ctx.scale(s.scale, s.scale);
    const inv = 1 / s.scale;

    // The rings themselves: one per level of nesting that has anything on it.
    let deepest = 0;
    for (const n of s.nodes) deepest = Math.max(deepest, n.depth);
    ctx.strokeStyle = border;
    ctx.globalAlpha = 0.55;
    for (let d = 1; d <= deepest; d++) {
      ctx.beginPath();
      ctx.arc(0, 0, d * s.ringGap, 0, Math.PI * 2);
      ctx.lineWidth = inv;
      ctx.stroke();
    }
    ctx.globalAlpha = 1;

    // Containment, drawn as the tree it is: out along the parent's ring to
    // the child's angle, then outwards to the child.
    ctx.lineCap = "round";
    for (const e of s.links) {
      if (e.rel !== "in_folder") continue;
      const a = s.nodes[e.a];
      const b = s.nodes[e.b];
      const lit = hot === a || hot === b;
      ctx.strokeStyle = lit ? muted : border;
      ctx.globalAlpha = lit ? 1 : 0.8;
      ctx.lineWidth = (lit ? 1.6 : 1) * inv;
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(Math.cos(b.angle) * a.radius, Math.sin(b.angle) * a.radius, b.x, b.y);
      ctx.stroke();
    }

    // Relations, bowed towards the middle so a bundle of them reads as one
    // stream rather than a net over the whole picture.
    for (const e of s.links) {
      if (e.rel === "in_folder") continue;
      const a = s.nodes[e.a];
      const b = s.nodes[e.b];
      const lit = hot === a || hot === b;
      if (!graphShowLinks && !lit) continue;
      ctx.strokeStyle = lit ? fg : accent;
      ctx.globalAlpha = lit ? 0.95 : hot ? 0.05 : 0.13;
      ctx.lineWidth = Math.min(4, 0.7 + Math.log(e.w + 1) * 0.6) * inv;
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(((a.x + b.x) / 2) * 0.35, ((a.y + b.y) / 2) * 0.35, b.x, b.y);
      ctx.stroke();
    }
    ctx.globalAlpha = 1;

    for (const a of s.nodes) {
      const lit = hot === a;
      const near = hot && hot.neighbours && hot.neighbours.has(a.id);
      ctx.beginPath();
      ctx.arc(a.x, a.y, a.r, 0, Math.PI * 2);
      if (a.group === "file") {
        ctx.fillStyle = lit ? fg : graphColorFor(a.id) || accent;
        ctx.globalAlpha = hot && !lit && !near ? 0.55 : 1;
        ctx.fill();
      } else {
        ctx.fillStyle = surface;
        ctx.fill();
        ctx.lineWidth = (lit ? 2.4 : 1.5) * inv;
        ctx.strokeStyle = lit ? fg : a.group === "root" ? accent : muted;
        ctx.stroke();
      }
      ctx.globalAlpha = 1;
      if (graphSelectedId && a.id === graphSelectedId) {
        ctx.beginPath();
        ctx.arc(a.x, a.y, a.r + 5 * inv, 0, Math.PI * 2);
        ctx.strokeStyle = accent;
        ctx.lineWidth = 2 * inv;
        ctx.stroke();
      }
    }

    drawGraphFinding(ctx, s, inv);

    // Labels at screen size, turned to sit along their ring: folders whenever
    // there are few enough to read, files when the view is close enough or the
    // node is the one being looked at. The name is the point of the picture.
    ctx.textBaseline = "middle";
    for (const a of s.nodes) {
      const lit = hot === a;
      // A name is drawn when its own slice of the ring is wide enough on
      // screen to hold one, which is what keeps a thousand files from
      // writing over each other; the one being looked at always is.
      const room = a.span * Math.max(a.radius, s.ringGap) * s.scale;
      const named = hot && hot.neighbours && hot.neighbours.size <= 40 && hot.neighbours.has(a.id);
      const show = a.group === "root" || lit || named || room > (a.group === "folder" ? 12 : 13);
      if (!show) continue;
      const size = (a.group === "root" ? 14 : a.group === "folder" ? 12 : 11) * inv;
      ctx.font = size + 'px "Geist Variable", system-ui, sans-serif';
      ctx.fillStyle = lit || a.group === "root" ? fg : muted;
      ctx.globalAlpha = lit ? 1 : 0.9;
      if (a.group === "root") {
        ctx.textAlign = "center";
        ctx.fillText(a.name, 0, -a.r - 10 * inv);
        ctx.textAlign = "left";
        continue;
      }
      // Along the ray, reading outwards; flipped on the left half so no name
      // is upside down.
      const flip = Math.cos(a.angle) < 0;
      ctx.save();
      ctx.translate(a.x, a.y);
      ctx.rotate(a.angle + (flip ? Math.PI : 0));
      ctx.textAlign = flip ? "right" : "left";
      ctx.fillText(a.name, (flip ? -1 : 1) * (a.r + 5 * inv), 0);
      ctx.restore();
    }
    ctx.globalAlpha = 1;
    ctx.textAlign = "left";
    ctx.restore();
  }

  /* ---- the pointer ---------------------------------------------------------- */

  /** World coordinates of a pointer event on the canvas. */
  function graphWorldPoint(ev) {
    const rect = graphCanvas.getBoundingClientRect();
    const sx = ev.clientX - rect.left;
    const sy = ev.clientY - rect.top;
    const s = graphLayout;
    return { sx, sy, x: (sx - s.tx) / s.scale, y: (sy - s.ty) / s.scale };
  }

  function graphNodeAt(x, y) {
    const s = graphLayout;
    if (!s) return null;
    let best = null;
    let bestD = Infinity;
    const slack = 5 / s.scale;
    for (const a of s.nodes) {
      const dx = a.x - x;
      const dy = a.y - y;
      const d = Math.sqrt(dx * dx + dy * dy);
      if (d <= a.r + slack && d < bestD) {
        best = a;
        bestD = d;
      }
    }
    return best;
  }

  function showGraphCard(node, sx, sy) {
    if (!graphCardEl) return;
    if (!node) {
      graphCardEl.hidden = true;
      return;
    }
    // textContent throughout: names and paths come off the disk.
    graphCardEl.innerHTML = "";
    const title = document.createElement("div");
    title.className = "graph-card-title";
    title.textContent = node.name;
    const path = document.createElement("div");
    path.className = "graph-card-path";
    path.textContent = node.id || i18n("graph.workspace_root");
    graphCardEl.append(title, path);
    const rows = [];
    if (node.group === "file") {
      rows.push([
        i18n("graph.row.file"),
        node.symbols ? i18n("graph.symbols_n", { n: node.symbols }) : "",
      ]);
    } else {
      rows.push([
        i18n(node.group === "root" ? "graph.row.workspace" : "graph.row.folder"),
        i18n("graph.files_n", { n: node.files }),
      ]);
      if (node.folded) {
        rows.push([i18n("graph.row.folded_in"), i18n("graph.files_deeper", { n: node.folded })]);
      }
    }
    if (node.outW || node.inW) {
      rows.push([
        i18n("graph.row.links"),
        i18n("graph.row.out_in", { out: node.outW, in: node.inW }),
      ]);
    }
    for (const [k, v] of rows) {
      if (!v) continue;
      const row = document.createElement("div");
      row.className = "graph-card-row";
      const key = document.createElement("span");
      key.textContent = k;
      const val = document.createElement("span");
      val.textContent = v;
      row.append(key, val);
      graphCardEl.appendChild(row);
    }
    graphCardEl.hidden = false;
    const stage = graphStage.getBoundingClientRect();
    const canvasRect = graphCanvas.getBoundingClientRect();
    let left = canvasRect.left - stage.left + sx + 14;
    let top = canvasRect.top - stage.top + sy + 14;
    const cw = graphCardEl.offsetWidth || 220;
    const ch = graphCardEl.offsetHeight || 90;
    if (left + cw > stage.width - 8) left = Math.max(8, left - cw - 28);
    if (top + ch > stage.height - 8) top = Math.max(8, top - ch - 28);
    graphCardEl.style.left = left + "px";
    graphCardEl.style.top = top + "px";
  }

  function bindGraphCanvas() {
    if (!graphCanvas || !graphCanvas.addEventListener) return;
    graphCanvas.addEventListener("pointerdown", (ev) => {
      if (!graphLayout) return;
      const p = graphWorldPoint(ev);
      graphDrag = { lastX: p.sx, lastY: p.sy, moved: 0, node: graphNodeAt(p.x, p.y) };
      if (graphCanvas.setPointerCapture) graphCanvas.setPointerCapture(ev.pointerId);
    });
    graphCanvas.addEventListener("pointermove", (ev) => {
      if (!graphLayout) return;
      const p = graphWorldPoint(ev);
      if (graphDrag) {
        const dx = p.sx - graphDrag.lastX;
        const dy = p.sy - graphDrag.lastY;
        graphDrag.lastX = p.sx;
        graphDrag.lastY = p.sy;
        graphDrag.moved += Math.abs(dx) + Math.abs(dy);
        if (graphDrag.moved > 3) {
          graphLayout.tx += dx;
          graphLayout.ty += dy;
          graphLayout.moved = true;
          graphCanvas.classList.add("dragging");
          showGraphCard(null);
          scheduleGraphDraw();
        }
        return;
      }
      const node = graphNodeAt(p.x, p.y);
      if (node !== graphHover) {
        graphHover = node;
        scheduleGraphDraw();
      }
      showGraphCard(node, p.sx, p.sy);
      graphCanvas.classList.toggle("over-node", Boolean(node));
    });
    const release = (ev) => {
      const drag = graphDrag;
      graphDrag = null;
      graphCanvas.classList.remove("dragging");
      if (drag && drag.moved <= 3 && ev.type === "pointerup") {
        selectGraphNode(drag.node ? drag.node.id : "");
      }
    };
    graphCanvas.addEventListener("pointerup", release);
    graphCanvas.addEventListener("pointercancel", release);
    graphCanvas.addEventListener("pointerleave", () => {
      graphHover = null;
      showGraphCard(null);
      scheduleGraphDraw();
    });
    graphCanvas.addEventListener(
      "wheel",
      (ev) => {
        if (!graphLayout) return;
        ev.preventDefault();
        const p = graphWorldPoint(ev);
        const factor = Math.exp(-ev.deltaY * 0.0012);
        const next = Math.max(0.03, Math.min(8, graphLayout.scale * factor));
        // Zoom about the pointer: the world point under it stays put.
        graphLayout.tx = p.sx - p.x * next;
        graphLayout.ty = p.sy - p.y * next;
        graphLayout.scale = next;
        graphLayout.fitPending = false;
        graphLayout.moved = true;
        scheduleGraphDraw();
      },
      { passive: false }
    );
    graphCanvas.addEventListener("dblclick", () => {
      if (graphLayout) {
        graphLayout.fitPending = true;
        scheduleGraphDraw();
      }
    });
  }

  /* ---- the readout ---------------------------------------------------------- */

  /** @param {string} id */
  function selectGraphNode(id) {
    const node = graphLayout ? graphLayout.byId.get(id) : null;
    graphSelectedId = node ? id : "";
    graphOpenSymbol = -1;
    graphOutline = null;
    renderGraphSide();
    scheduleGraphDraw();
    if (node && node.group === "file") {
      void loadGraphOutline(node.id);
    }
  }

  /** @param {string} path */
  async function loadGraphOutline(path) {
    const projectId = currentProjectId;
    const conn = projectId ? connFor(projectId) : null;
    if (!conn || !conn.isOpen()) return;
    const seq = ++graphOutlineSeq;
    graphOutline = { path, loading: true, error: "", result: null };
    renderGraphSide();
    try {
      const r = await conn.send("index.outline", { path });
      if (seq !== graphOutlineSeq || projectId !== currentProjectId) return;
      graphOutline = { path, loading: false, error: "", result: r || {} };
    } catch (err) {
      if (seq !== graphOutlineSeq) return;
      graphOutline = { path, loading: false, error: String((err && err.message) || err), result: null };
    }
    renderGraphSide();
  }

  /** @param {any} parent @param {string} cls @param {string} text */
  function graphEl(parent, cls, text) {
    const el = document.createElement("div");
    el.className = cls;
    if (text !== undefined) el.textContent = text;
    if (parent) parent.appendChild(el);
    return el;
  }

  /** A label, a leader, a value — the shape a console gives a count. */
  function graphReadout(parent, label, value, extraClass) {
    const row = document.createElement("div");
    row.className = "graph-ro" + (extraClass ? " " + extraClass : "");
    const k = document.createElement("span");
    k.className = "graph-ro-k";
    k.textContent = label;
    const dots = document.createElement("span");
    dots.className = "graph-ro-dots";
    const v = document.createElement("span");
    v.className = "graph-ro-v";
    v.textContent = String(value);
    row.append(k, dots, v);
    parent.appendChild(row);
    return row;
  }

  function graphSection(parent, title) {
    const block = document.createElement("section");
    block.className = "graph-block";
    graphEl(block, "graph-block-title", title);
    parent.appendChild(block);
    return block;
  }

  function renderGraphSide() {
    if (!graphSideEl) return;
    graphSideEl.innerHTML = "";
    graphSideEl.classList.toggle("checking", graphCheckOpen);
    if (graphCheckOpen) {
      renderGraphCheck(graphSideEl);
      return;
    }
    const stats = (graphData && graphData.stats) || {};
    const nodes = (graphData && graphData.nodes) || [];

    const head = graphSection(graphSideEl, "Workspace");
    graphEl(head, "graph-head-name", graphProjectName());
    const entry = typeof known !== "undefined" ? known.find((p) => p.id === currentProjectId) : null;
    if (entry && entry.path) graphEl(head, "graph-head-path", entry.path);
    graphReadout(head, "index", graphData ? (graphData.available ? "ready" : "empty") : "—",
      graphData && graphData.available ? "ok" : "");

    // Whatever is selected goes straight under the workspace: it is what the
    // person just clicked, and the counters are not going anywhere.
    if (graphSelectedId) renderGraphSelection(graphSideEl);

    if (graphData) {
      const folders = nodes.filter((n) => n.group === "folder").length;
      const files = nodes.filter((n) => n.group === "file").length;
      const relations = (graphData.links || []).filter((l) => l.relation !== "in_folder").length;
      const index = graphSection(graphSideEl, i18n("graph.section.indexed"));
      graphReadout(index, i18n("graph.ro.files"), stats.files || files);
      graphReadout(index, i18n("graph.ro.folders"), folders);
      graphReadout(index, i18n("graph.ro.symbols"), stats.nodes || 0);
      graphReadout(index, i18n("graph.ro.functions"), stats.funcs || 0);
      graphReadout(index, i18n("graph.ro.types"), stats.types || 0);
      graphReadout(index, i18n("graph.ro.tests"), stats.tests || 0);
      graphReadout(index, i18n("graph.ro.packages"), stats.packages || 0);
      graphReadout(index, i18n("graph.ro.relations"), stats.edges || 0);
      graphReadout(index, i18n("graph.ro.file_links"), relations);
      if (stats.embeddings) {
        graphReadout(
          index,
          i18n("graph.ro.embeddings"),
          stats.embeddings +
            (stats.missing_embeddings
              ? i18n("graph.ro.missing", { n: stats.missing_embeddings })
              : "")
        );
      }
      graphReadout(
        index,
        i18n("graph.ro.nesting"),
        graphTree ? i18n("graph.ro.levels_n", { n: graphTree.maxDepth }) : "—"
      );

      // What the files are made of: the graph's own languages when it has
      // them, the extensions of the file nodes otherwise.
      const kinds = new Map();
      const langs = stats.langs && typeof stats.langs === "object" ? stats.langs : null;
      if (langs) {
        for (const k of Object.keys(langs)) kinds.set(k, langs[k]);
      } else {
        for (const n of nodes) {
          if (n.group !== "file") continue;
          const ext = graphExtOf(n.id) || "other";
          kinds.set(ext, (kinds.get(ext) || 0) + 1);
        }
      }
      const sorted = [...kinds.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10);
      if (sorted.length) {
        const block = graphSection(graphSideEl, i18n("graph.section.file_types"));
        for (const [name, count] of sorted) {
          const row = graphReadout(block, name, count, "graph-ro-lang");
          const dot = document.createElement("i");
          dot.className = "graph-swatch";
          dot.style.background = GRAPH_LANG_COLORS[String(name).toLowerCase()] || "var(--muted-foreground)";
          row.insertBefore(dot, row.firstChild);
        }
      }

      // The files everything else leans on: the picture's centre of gravity.
      if (graphLayout) {
        const hubs = graphLayout.nodes
          .filter((n) => n.group === "file" && n.inW + n.outW > 0)
          .sort((a, b) => b.inW + b.outW - (a.inW + a.outW))
          .slice(0, 6);
        if (hubs.length) {
          const block = graphSection(graphSideEl, i18n("graph.section.most_connected"));
          for (const h of hubs) graphNeighbourRow(block, h.id, h.inW + h.outW);
        }
      }
    }

    if (!graphSelectedId) renderGraphSelection(graphSideEl);
  }

  /** @param {any} parent @param {string} id @param {number} weight */
  function graphNeighbourRow(parent, id, weight) {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-link-row";
    const name = document.createElement("span");
    name.className = "graph-link-name";
    name.textContent = id.slice(id.lastIndexOf("/") + 1);
    const path = document.createElement("span");
    path.className = "graph-link-path";
    path.textContent = id;
    const w = document.createElement("span");
    w.className = "graph-link-weight";
    w.textContent = String(weight);
    // Name and weight share the first row; the path runs under both.
    row.append(name, w, path);
    row.title = id;
    row.addEventListener("click", () => selectGraphNode(id));
    parent.appendChild(row);
    return row;
  }

  const GRAPH_SYMBOL_LABELS = {
    func: "fn",
    method: "fn",
    struct: "type",
    interface: "iface",
    type: "type",
    test: "test",
    const: "const",
    var: "var",
    // A page's components and the rules that style them (internal/ckg/web.go).
    element: "el",
    style: "css",
  };

  /** What a symbol's web relation reads as, from the symbol's side. */
  const GRAPH_LINK_LABELS = {
    "styled_by:out": "graph.link.styled_by",
    "styled_by:in": "graph.link.styles",
    "uses:out": "graph.link.uses",
    "uses:in": "graph.link.used_by",
  };

  /** @param {any} parent @param {any} link */
  function graphSymbolLinkRow(parent, link) {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "graph-link-row";
    const name = document.createElement("span");
    name.className = "graph-link-name";
    name.textContent = link.name || "";
    const what = document.createElement("span");
    what.className = "graph-link-weight";
    const key = GRAPH_LINK_LABELS[link.relation + ":" + link.dir];
    what.textContent = key ? i18n(key) : String(link.relation || "");
    const path = document.createElement("span");
    path.className = "graph-link-path";
    path.textContent = (link.path || "") + (link.line ? ":" + link.line : "");
    row.append(name, what, path);
    row.title = path.textContent;
    // The other end's file: the graph's own nodes are files.
    if (link.path) row.addEventListener("click", () => selectGraphNode(link.path));
    parent.appendChild(row);
  }

  /** @param {any} parent */
  function renderGraphSelection(parent) {
    const node = graphLayout && graphSelectedId ? graphLayout.byId.get(graphSelectedId) : null;
    if (!node) {
      const empty = graphSection(parent, i18n("graph.section.selection"));
      graphEl(empty, "graph-empty", i18n("graph.select_hint"));
      return;
    }
    const block = graphSection(
      parent,
      i18n(node.group === "file" ? "graph.section.file" : "graph.section.folder")
    );
    graphEl(block, "graph-head-name", node.name);
    graphEl(block, "graph-head-path", node.id || i18n("graph.workspace_root"));
    if (node.group === "file") {
      graphReadout(block, i18n("graph.ro.symbols"), node.symbols);
      const ext = graphExtOf(node.id);
      if (ext) graphReadout(block, i18n("graph.ro.type"), ext);
    } else {
      graphReadout(block, i18n("graph.ro.files"), node.files);
      graphReadout(block, i18n("graph.ro.symbols"), node.symbols);
      if (node.folded) {
        graphReadout(block, i18n("graph.ro.folded_away"), i18n("graph.files_n", { n: node.folded }));
      }
    }
    graphReadout(block, i18n("graph.ro.links_out"), node.outW);
    graphReadout(block, i18n("graph.ro.links_in"), node.inW);

    // For a file the functions come first — that is what the person opened it
    // for; its neighbours follow.
    if (node.group === "file") renderGraphFunctions(parent, node);
    const neighbours = [...node.neighbours.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10);
    if (neighbours.length) {
      const nb = graphSection(parent, i18n("graph.section.wired_to"));
      for (const [id, w] of neighbours) graphNeighbourRow(nb, id, w);
    }
  }

  /** @param {any} parent @param {any} node */
  function renderGraphFunctions(parent, node) {
    const fns = graphSection(parent, i18n("graph.section.inside"));
    if (!graphOutline || graphOutline.path !== node.id) {
      graphEl(fns, "graph-empty", i18n("graph.reading_short"));
      return;
    }
    if (graphOutline.loading) {
      graphEl(fns, "graph-empty", i18n("graph.reading_short"));
      return;
    }
    if (graphOutline.error) {
      graphEl(fns, "graph-empty", graphOutline.error);
      return;
    }
    const res = graphOutline.result || {};
    const symbols = Array.isArray(res.symbols) ? res.symbols : [];
    if (res.lines) {
      graphReadout(fns, i18n("graph.ro.lines"), res.lines);
    }
    if (!symbols.length) {
      graphEl(
        fns,
        "graph-empty",
        i18n(res.available ? "graph.no_symbols" : "graph.not_indexed")
      );
      return;
    }
    symbols.forEach((sym, i) => {
      const row = document.createElement("button");
      row.type = "button";
      row.className = "graph-sym" + (graphOpenSymbol === i ? " open" : "");
      const kind = document.createElement("span");
      kind.className = "graph-sym-kind";
      kind.textContent = GRAPH_SYMBOL_LABELS[String(sym.kind || "").toLowerCase()] || String(sym.kind || "sym");
      const name = document.createElement("span");
      name.className = "graph-sym-name";
      name.textContent = sym.name || "(unnamed)";
      const where = document.createElement("span");
      where.className = "graph-sym-lines";
      where.textContent = sym.line_start ? sym.line_start + "–" + sym.line_end : "";
      row.append(kind, name, where);
      const links = Array.isArray(sym.links) ? sym.links : [];
      row.title = (sym.fqn || sym.name || "") + " · " + (sym.calls_out || 0) + " out · " + (sym.calls_in || 0) + " in";
      row.addEventListener("click", () => {
        graphOpenSymbol = graphOpenSymbol === i ? -1 : i;
        renderGraphSide();
      });
      fns.appendChild(row);
      if (graphOpenSymbol === i) {
        // Which rules style this element, which elements this rule styles,
        // what this function reaches — before the source.
        for (const l of links) graphSymbolLinkRow(fns, l);
        const pre = document.createElement("pre");
        pre.className = "graph-code";
        // textContent: this is source off the disk, never markup.
        pre.textContent = sym.preview || "(no source to show)";
        fns.appendChild(pre);
        if (sym.truncated) {
          const shown = (sym.preview || "").split("\n").length;
          const whole = Number(sym.line_end) - Number(sym.line_start) + 1;
          graphEl(fns, "graph-code-note", "first " + shown + " of " + whole + " lines");
        }
      }
    });
  }

  // The map as a tab of the panel (44-panel.js).
  panel.register({
    id: "map",
    icon: "graph",
    titleKey: "panel.map",
    fixed: true,
    mount(host) {
      ensureGraphView();
      host.append(graphPane);
    },
    /** @param {{check?: boolean}} [args] check: the project's state beside the map */
    onShow(args) {
      if (args?.check) {
        if (!graphCheckOpen) toggleGraphCheck();
        else if (!graphCheckReport()) void runGraphCheck();
      }
      void loadGraph(false);
      scheduleGraphDraw();
    },
  });
  // ---- the turn rail ----------------------------------------------------------
  //
  // One short bar per message of the person's own, down the right edge of
  // the transcript, in place of the scrollbar (css/talk.css hides that). Each bar
  // sits where its message is in the scroll, the one for the message in view
  // is lit, and a click scrolls to it: a long conversation is navigated by
  // its questions rather than by dragging a thumb. Built at runtime, outside
  // the shared markup, like the graph view — the editor's webview keeps its
  // scrollbar.

  const railMessagesEl = document.getElementById("messages");
  const railAppEl = document.getElementById("app");
  /** @type {any} */
  let turnRailEl = null;
  /** @type {{el: any, tick: any}[]} */
  let turnRailItems = [];
  let turnRailQueued = false;

  function ensureTurnRail() {
    if (turnRailEl || !railAppEl || !railAppEl.appendChild) {
      return;
    }
    turnRailEl = document.createElement("div");
    turnRailEl.className = "turn-rail";
    turnRailEl.setAttribute("aria-hidden", "true");
    turnRailEl.hidden = true;
    railAppEl.appendChild(turnRailEl);
  }

  function scheduleTurnRail() {
    if (turnRailQueued) return;
    turnRailQueued = true;
    requestAnimationFrame(() => {
      turnRailQueued = false;
      rebuildTurnRail();
    });
  }

  /** The transcript's own text of a user message, for the bar's tooltip. */
  function turnRailLabel(el) {
    const body = el.querySelector ? el.querySelector(".user-text") : null;
    const text = String((body || el).textContent || "")
      .replace(/\s+/g, " ")
      .trim();
    return text.length > 90 ? text.slice(0, 87) + "…" : text;
  }

  function rebuildTurnRail() {
    ensureTurnRail();
    if (!turnRailEl || !railMessagesEl || !railMessagesEl.querySelectorAll) {
      return;
    }
    const users = Array.from(railMessagesEl.querySelectorAll(".msg.user"));
    const chatView = !railAppEl.dataset || !railAppEl.dataset.view || railAppEl.dataset.view === "chat";
    const show = users.length > 0 && chatView && !railMessagesEl.hidden;
    turnRailEl.hidden = !show;
    turnRailItems = [];
    if (!show) {
      return;
    }
    if (!railMessagesEl.getBoundingClientRect || !railAppEl.getBoundingClientRect) {
      return;
    }
    const appRect = railAppEl.getBoundingClientRect();
    const box = railMessagesEl.getBoundingClientRect();
    turnRailEl.style.top = Math.round(box.top - appRect.top + 8) + "px";
    turnRailEl.style.height = Math.max(0, Math.round(box.height - 16)) + "px";
    const total = Math.max(railMessagesEl.scrollHeight || box.height, 1);
    // Measured before the first bar is put in: a bar added between two readings
    // has the whole of a long transcript laid out again for each of them.
    const from = box.top - (railMessagesEl.scrollTop || 0);
    const offsets = users.map((el) => el.getBoundingClientRect().top - from);
    turnRailEl.innerHTML = "";
    for (const [i, el] of users.entries()) {
      const offset = offsets[i];
      const tick = document.createElement("button");
      tick.type = "button";
      tick.className = "turn-tick";
      const label = turnRailLabel(el);
      tick.title = label;
      tick.setAttribute("aria-label", label || "message");
      tick.style.top = Math.min(100, Math.max(0, (offset / total) * 100)).toFixed(2) + "%";
      tick.addEventListener("click", () => {
        const at = el.getBoundingClientRect().top - railMessagesEl.getBoundingClientRect().top + (railMessagesEl.scrollTop || 0);
        if (railMessagesEl.scrollTo) {
          railMessagesEl.scrollTo({ top: Math.max(0, at - 12), behavior: "smooth" });
        } else {
          railMessagesEl.scrollTop = Math.max(0, at - 12);
        }
      });
      turnRailEl.appendChild(tick);
      turnRailItems.push({ el, tick });
    }
    updateTurnRailCurrent();
  }

  /** Light the bar of the last question that has scrolled into the upper part of the view. */
  function updateTurnRailCurrent() {
    if (!turnRailItems.length || !railMessagesEl.getBoundingClientRect) return;
    const box = railMessagesEl.getBoundingClientRect();
    const line = box.top + box.height * 0.4;
    let current = null;
    for (const item of turnRailItems) {
      if (item.el.getBoundingClientRect().top <= line) current = item;
    }
    if (!current) current = turnRailItems[0];
    for (const item of turnRailItems) {
      item.tick.classList.toggle("current", item === current);
    }
  }

  if (railMessagesEl && railMessagesEl.addEventListener) {
    railMessagesEl.addEventListener("scroll", () => updateTurnRailCurrent(), { passive: true });
  }
  if (railMessagesEl && typeof MutationObserver === "function") {
    new MutationObserver(() => scheduleTurnRail()).observe(railMessagesEl, { childList: true });
  }
  if (railMessagesEl && typeof ResizeObserver === "function") {
    new ResizeObserver(() => scheduleTurnRail()).observe(railMessagesEl);
  }
  if (railAppEl && typeof MutationObserver === "function") {
    new MutationObserver(() => scheduleTurnRail()).observe(railAppEl, {
      attributes: true,
      attributeFilter: ["data-view"],
    });
  }
  // The transcript changes wholesale on these; the observer above sees the
  // children, this sees the moment.
  window.addEventListener("message", (ev) => {
    const t = ev.data && ev.data.type;
    if (t === "clearMessages" || t === "history" || t === "userEcho") {
      scheduleTurnRail();
    }
  });
  // Mirror only the lifecycle of live calls. Restoring a transcript is silent.
  function bindActivityStrip() {
    const wrap = document.getElementById("composer-wrap");
    if (!wrap?.prepend) return;
    const button = document.createElement("button");
    button.type = "button";
    button.className = "desk-activity";
    button.hidden = true;
    button.addEventListener("click", () => setView("trajectory"));
    wrap.prepend(button);
    let count = 0;
    const active = new Map();
    window.addEventListener("message", event => {
      if (event.source !== window) return;
      const msg = event.data;
      if (!msg || msg.restored) return;
      if (["clearMessages","turnStart","turnComplete","error","history"].includes(msg.type)) {
        button.hidden = true;
        count = 0;
        active.clear();
        return;
      }
      if (msg.type !== "toolBlock" || !["start","complete"].includes(msg.phase)) return;
      const key = msg.toolCallId || msg.toolName;
      if (msg.phase === "start") {
        count++;
        active.set(key, msg.toolName || "");
      } else active.delete(key);
      if (!count) return;
      button.hidden = false;
      button.title = i18n("desk.trace");
      button.classList.toggle("is-live", !!active.size);
      const label = document.createElement("span");
      label.textContent = active.size ? toolDisplayName(Array.from(active.values()).pop()) : i18n("desk.activity");
      const counter = document.createElement("b");
      counter.textContent = Math.max(0, count - active.size) + " / " + count;
      button.replaceChildren(label, counter, i18n("desk.trace") + " ↗");
    });
  }
  bindActivityStrip();
  // Keep the existing controls and their command/permission handlers. The
  // popover only arranges them and never owns a second copy of their state.
  function composerOptions(node, action) {
    const panel = node("div", "studio-options");
    if (!panel.showPopover) return { close() {}, translate() {} };
    panel.popover = "auto";
    panel.setAttribute("role", "group");
    const button = action("sliders", "", () => closeMenus());
    button.classList.add("studio-options-trigger");
    button.popoverTargetElement = panel;
    const summary = node("span", "");
    button.append(summary);
    let parentControl;
    function goBack(e) {
      e.preventDefault();
      e.stopPropagation();
      closeMenus();
      parentControl?.focus();
    }
    const back = action("arrow-left", "", goBack, true);
    back.classList.add("studio-back");
    panel.append(back);
    panel.addEventListener("keydown", e => {
      const open = panel.querySelector(".menu.open");
      if (e.key === "Escape" && open) goBack(e);
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      const buttons = [...(open || panel).querySelectorAll("button")].filter(b => b.offsetHeight && !b.disabled);
      if (!buttons.length) return;
      e.preventDefault();
      const index = buttons.indexOf(document.activeElement);
      const next = index + (e.key === "ArrowDown" ? 1 : -1);
      buttons[(next + buttons.length) % buttons.length].focus();
    });
    const rows = [];
    for (const [id, key] of [["mode","studio.mode"],["effort","studio.effort"],["access","studio.access"],["orch-config","studio.advanced"]]) {
      const control = document.getElementById(id + "-btn");
      const menu = document.getElementById(id + "-menu");
      const row = node("div","studio-control");
      const label = node("span","studio-key");
      control.prepend(label);
      row.append(control);
      if (menu) {
        row.append(menu);
        control.addEventListener("click", () => {
          parentControl = control;
          back.querySelector("span").textContent = i18n(key);
          panel.scrollTop = 0;
          menu.scrollTop = 0;
          back.focus({preventScroll:true});
        });
        menu.addEventListener("click", () => {
          if (!menu.classList.contains("open")) control.focus({preventScroll:true});
        });
      } else control.addEventListener("click", () => panel.hidePopover());
      rows.push({label,key});
      panel.append(row);
    }
    document.body.append(panel);
    document.getElementById("toolbar-left").prepend(button);
    // Dismiss only our submenu. A click outside may already have opened the model picker.
    panel.onbeforetoggle = e => {
      if (e.newState === "closed" && panel.querySelector(".menu.open")) closeMenus();
    };
    panel.ontoggle = e => {
      const open = e.newState === "open";
      button.setAttribute("aria-expanded", String(open));
      if (browserViewActive()) placeBrowser();
    };
    const update = () => {
      const values = ["mode","effort","access"].map(id => document.getElementById(id + "-label").textContent);
      summary.textContent = values[0];
      button.dataset.auto = String(document.getElementById("access-btn").dataset.access === "auto");
      if (button.dataset.auto === "true") summary.textContent += " · " + values[2];
      button.title = i18n("studio.options") + " · " + values.join(" / ");
      button.setAttribute("aria-label",button.title);
    };
    new MutationObserver(update).observe(panel,{subtree:true,childList:true,characterData:true,attributes:true,attributeFilter:["data-access"]});
    return {
      translate() {
        back.title = i18n("studio.back");
        back.setAttribute("aria-label", back.title);
        panel.setAttribute("aria-label",i18n("studio.options"));
        for (const row of rows) row.label.textContent = i18n(row.key);
        update();
      },
      close() { if (panel.matches(":popover-open")) panel.hidePopover(); }
    };
  }
  // The terminal belongs to the current browser session, never to the model.
  function workspaceControls(node, action) {
    const rail = document.getElementById("project-rail");
    const nav = node("div", "desk-nav");
    const sample = action("play", i18n("studio.demo"), openAgentReplay, true);
    document.querySelector(".start-brand")?.append(sample);
    const dock = node("section", "desk-terminal");
    const bar = node("div", "desk-bar");
    const hostEl = node("div", "desk-console");
    // Stands where the shell will be while there is none.
    const start = node("div", "desk-start");
    dock.append(bar, start, hostEl);
    rail.prepend(nav);
    const options = composerOptions(node, action);
    const shellPath = node("span", "desk-shell-path");
    const tool = node("div", "desk-shell-label");
    const quality = action("activity", "", () => panel.open("map", { check: true }));
    quality.classList.add("desk-quality");
    const details = node("div", "trust-panel");
    details.popover = "auto";
    document.body.append(details);
    const trust = action("shield", "", () => {
      const keys = peekProjectState(currentProjectId)?.ignoredSettings || [];
      details.replaceChildren(node("strong", "", trust.title),
        node("p", "", i18n("studio.restrictedInfo")),
        ...keys.map(key => node("code", "", key)),
        node("p", "", i18n("studio.trustHelp")));
    });
    trust.classList.add("desk-trust");
    trust.popoverTargetElement = details;
    function context() {
      const project = known.find(p => p.id === currentProjectId);
      shellPath.textContent = project?.name || "";
      shellPath.title = project?.path || "";
      trust.hidden = !peekProjectState(currentProjectId)?.ignoredSettings.length;
      trust.title = i18n("studio.restricted");
      trust.setAttribute("aria-label", trust.title);
      if (trust.hidden) details.hidePopover?.();
      quality.title = i18n("desk.quality") + " · " + shellPath.textContent;
      quality.setAttribute("aria-label", quality.title);
    }
    let socket, terminal, observer;

    function reset() {
      details.hidePopover?.();
      observer?.disconnect();
      socket?.close();
      terminal?.dispose();
      socket = terminal = observer = null;
      hostEl.replaceChildren();
      delete dock.dataset.state;
      start.hidden = false;
      options.close();
    }

    // The terminal paints on its own canvas, so it is handed the colours and
    // handed them again when the theme changes under it.
    const terminalColours = () => {
      const css = getComputedStyle(document.documentElement);
      return terminalTheme((name) => css.getPropertyValue(name).trim());
    };
    const recolour = () => { if (terminal?.options) terminal.options.theme = terminalColours(); };
    if (typeof MutationObserver === "function") {
      new MutationObserver(recolour).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    }
    window.matchMedia?.("(prefers-color-scheme: dark)").addEventListener?.("change", recolour);

    function startTerminal() {
      start.hidden = true;
      const term = new window.Terminal({
        cursorBlink: true, fontFamily: "monospace",
        fontSize: 14, lineHeight: 1.32, scrollback: 4000,
        // Bold black stays black: a bold label on green would turn grey on it.
        drawBoldTextInBrightColors: false,
        theme: terminalColours(), documentOverride: terminalDocument(document)
      });
      terminal = term;
      const fit = new window.FitAddon.FitAddon();
      term.loadAddon(fit);
      term.open(hostEl);
      // The terminal measures one letter to lay out its cells, so the face is
      // named only once it is there to be measured.
      document.fonts?.load?.('14px "Geist Mono"').then(() => {
        if (terminal !== term) return;
        term.options.fontFamily = getComputedStyle(document.documentElement).getPropertyValue("--mono").trim();
        size();
      }).catch(() => {});
      const url = new URL(socketURL(currentProjectId));
      url.pathname = "/terminal";
      const ws = new WebSocket(url.href);
      socket = ws;
      ws.binaryType = "arraybuffer";
      const size = () => {
        // Out of sight it has no size to be fitted to.
        if (panel.current() !== "terminal" || terminal !== term) return;
        fit.fit();
        if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }));
      };
      observer = new ResizeObserver(size);
      observer.observe(hostEl);
      let connected = false;
      ws.onopen = () => { connected = true; size(); if (terminal === term) dock.dataset.state = "live"; };
      ws.onmessage = e => {
        if (terminal === term) term.write(new Uint8Array(e.data));
      };
      ws.onclose = () => {
        if (terminal === term) {
          dock.dataset.state = "closed";
          term.writeln("\r\n" + i18n(connected ? "desk.ended" : "desk.offline"));
        }
      };
      term.onData(text => {
        if (ws.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(text));
      });
      // The window's own keys go on to the page (44-panel.js says which and why).
      term.attachCustomKeyEventHandler(e => !panel.hotkey(e));
    }

    function useTerminal() {
      if (!currentProjectId) return;
      if (!terminal) startTerminal();
      terminal.focus();
    }

    panel.register({
      id: "terminal",
      icon: "terminal",
      titleKey: "panel.terminal",
      mount: (host) => host.append(dock),
      // A shell is a program on the person's computer: a tab that was only
      // remembered shows where to start it.
      onShow: (_, { restored }) => { if (!restored) useTerminal(); },
      onClose: reset,
    });

    function translate() {
      const btn = (icon, key, run) => action(icon, i18n(key), run, true);
      options.translate();
      sample.title = i18n("studio.demo");
      sample.setAttribute("aria-label",sample.title);
      sample.querySelector("span").textContent = sample.title;
      nav.replaceChildren(
        btn("compose", "chrome.new_chat", () => { panel.showChat(); void newSessionIn(currentProjectId); }),
        btn("play", "studio.demo", openAgentReplay)
      );
      start.replaceChildren(node("p", "", i18n("desk.start_note")), btn("play", "desk.start", useTerminal));
      tool.innerHTML = orchIconMarkup("terminal", {size:"md"});
      tool.append(node("strong","", /Win/.test(navigator.platform) ? "PowerShell" : i18n("studio.monitor")), shellPath);
      bar.replaceChildren(tool, action("reload", i18n("desk.restart"), () => { reset(); useTerminal(); }));
      for (const [tab,key] of [[document.getElementById("view-chat-btn"),"chrome.view_chat"],
        [document.getElementById("view-subagents-btn"),"chrome.subagents"],
        [document.getElementById("view-trajectory-btn"),"chrome.view_trajectory"]]) {
        if (!tab) continue;
        tab.title = i18n(key);
        tab.setAttribute("aria-label",tab.title);
      }
      const children = document.getElementById("view-subagents-btn");
      if (children && !children.querySelector("svg")) children.insertAdjacentHTML?.("afterbegin", orchIconMarkup("task", {size:"md"}));
    }

    return { reset, translate, context, quality, trust };
  }

  /**
   * The sixteen colours a program names, readable on the terminal's ground in
   * either theme. xterm.js could mend any colour itself, but it writes the
   * mended one into a style attribute, which the page's policy drops.
   * @param {(role: string) => string} read
   */
  function terminalTheme(read) {
    const named = { red: "--destructive", green: "--success", yellow: "--warning", blue: "--syn-key",
      magenta: "--syn-kw", cyan: "--syn-cyan", white: "--foreground", black: "--term-black" };
    /** @type {Record<string, string>} */
    const theme = { background: read("--card"), foreground: read("--foreground"), cursor: read("--foreground"),
      cursorAccent: read("--card"), selectionBackground: read("--input") };
    for (const [name, role] of Object.entries(named)) {
      theme[name] = theme["bright" + name[0].toUpperCase() + name.slice(1)] = read(role);
    }
    // Black is a dark colour, for labels printed on the others; bright black is
    // the grey that quiet text is written in.
    theme.brightBlack = read("--muted-foreground");
    return theme;
  }

  /**
   * The document the terminal is given. xterm.js writes its rules into <style>
   * elements and the page's policy drops those (style-src 'self'); a sheet
   * built by script is allowed, so the text goes there instead.
   * @param {any} doc
   */
  function terminalDocument(doc) {
    const holder = () => {
      const sheet = new doc.defaultView.CSSStyleSheet();
      doc.adoptedStyleSheets = [...doc.adoptedStyleSheets, sheet];
      const el = doc.createElement("template");
      const remove = el.remove.bind(el);
      Object.defineProperty(el, "textContent", { set: (text) => sheet.replaceSync(text) });
      el.remove = () => {
        doc.adoptedStyleSheets = [...doc.adoptedStyleSheets].filter((s) => s !== sheet);
        remove();
      };
      return el;
    };
    return new Proxy(doc, {
      get(target, key) {
        if (key === "createElement") {
          return (/** @type {string} */ tag, /** @type {any} */ opts) => (tag === "style" ? holder() : target.createElement(tag, opts));
        }
        const value = Reflect.get(target, key, target);
        return typeof value === "function" ? value.bind(target) : value;
      },
      set: (target, key, value) => Reflect.set(target, key, value, target),
    });
  }

  // For the tests, as in 65-browser-panel.js.
  globalThis.__orchTerminalDocument = terminalDocument;
  globalThis.__orchTerminalColours = terminalTheme;
  // Decode Git's core.quotePath syntax, including octal UTF-8 sequences.
  function gitWorkspacePath(raw) {
    if (!raw.startsWith('"')) return raw;
    try {
      return JSON.parse(raw.replace(/(?:\\[0-7]{3})+/g, octets =>
        decodeURIComponent(octets.replace(/\\([0-7]{3})/g, (_, n) => "%" + parseInt(n, 8).toString(16).padStart(2, "0")))));
    } catch { return raw; }
  }

  async function renderWorkspaceGit(host, conn, current, node, action, preview) {
    const body = node("div", "desk-changes", i18n("files.wait"));
    // Read again, the list that is there stays until the new one is.
    const old = host.querySelector(".desk-changes");
    if (!old) host.append(body);
    const tool = (name, input) => conn.send("tool.call", { name, input });
    try {
      const status = await tool("git.status", {all_untracked: true});
      if (!current()) return;
      old?.replaceWith(body);
      const rows = status.output.split(/\r?\n/).filter(s => s && !s.startsWith("## "));
      const branch = node("div", "desk-branch", status.branch || "Git");
      branch.append(node("small", "", String(rows.length)));
      body.replaceChildren(branch);
      if (status.clean) body.append(node("p", "wf-note", i18n("desk.clean")));
      const groups = [[], [], []];
      for (const line of rows) {
        const file = gitWorkspacePath(/[RC]/.test(line.slice(0,2)) ? line.slice(3).split(" -> ").pop() : line.slice(3));
        if (line.startsWith("??")) groups[2].push({file, kind: "+"});
        else {
          if (line[1] !== " ") groups[0].push({file, kind: line[1]});
          if (line[0] !== " ") groups[1].push({file, kind: line[0]});
        }
      }
      for (const [index, group] of groups.entries()) {
        if (!group.length) continue;
        const title = ["desk.working", "desk.staged", "desk.untracked"][index];
        body.append(node("h4", "", i18n(title) + " · " + group.length));
        for (const {file, kind} of group) {
          const detail = node("div", "desk-patch");
          detail.hidden = true;
          const button = action(index === 2 ? "read" : "chevron-right", file, async () => {
            if (index === 2) return file.endsWith("/") ? null : preview(file);
            detail.hidden = !detail.hidden;
            button.setAttribute("aria-expanded", String(!detail.hidden));
            if (detail.hidden || detail.childElementCount) return;
            detail.textContent = i18n("files.wait");
            try {
              const diff = await tool("git.diff", {path: file, staged: index === 1});
              if (!current()) return;
              const lines = diff.output.split(/\r?\n/);
              detail.replaceChildren();
              const code = node("pre", "desk-lines");
              let added = 0, removed = 0, hunk = false;
              for (const text of lines) {
                if (text.startsWith("@@")) hunk = true;
                const type = hunk && text.startsWith("+") ? "add" : hunk && text.startsWith("-") ? "del" : "";
                if (type === "add") added++;
                if (type === "del") removed++;
                code.append(node("div", type || (text.startsWith("@@") ? "hunk" : ""), text));
              }
              const info = node("div", "desk-stats");
              info.append(node("span", "add", "+" + added), node("span", "del", "−" + removed));
              if (kind !== "D") info.append(action("read", i18n("files.open"), () => preview(file), true));
              detail.append(info, code);
              if (diff.truncated) detail.append(node("p", "wf-note", i18n("desk.truncated")));
            } catch (err) { detail.textContent = reasonOf(err); }
          }, true);
          if (index !== 2) button.setAttribute("aria-expanded", "false");
          button.append(node("b", "desk-kind", kind));
          body.append(button, detail);
        }
      }
    } catch (err) {
      if (!current()) return;
      old?.replaceWith(body);
      body.textContent = reasonOf(err);
    }
  }
  // A read-only companion to the chat. Both requests go through the active
  // project's tool permissions, just like the composer's @ picker.
  const workspaceFiles = (() => {
    const composer = document.getElementById("composer-wrap");
    if (!composer?.prepend) return { sync() {}, preview() {} };

    function node(tag, cls, text) {
      const el = document.createElement(tag);
      el.className = cls;
      if (text) el.textContent = text;
      return el;
    }
    function action(icon, label, run, visible = false) {
      const b = node("button", "wf-action");
      b.type = "button";
      b.title = label;
      b.setAttribute("aria-label", label);
      b.innerHTML = orchIconMarkup(icon, { size: "md" });
      if (visible) b.append(node("span", "", label));
      b.addEventListener("click", run);
      return b;
    }

    const view = node("div", "wf-panel");
    const review = node("div", "wf-panel");
    const welcome = node("div", "wf-welcome");
    composer.prepend(welcome);
    const tabs = new Map();
    const desk = workspaceControls(node, action);

    let project, language, request = 0, files = null, folder = "", query = "", path = "";
    /** Whether the view holds what it should; if not, it is drawn when shown. */
    let drawn = false;
    /** The same for the changes: what was read may not be so any more. */
    let read = false, reading = 0;
    const search = node("input", "wf-search");
    search.type = "search";
    const list = node("div", "wf-list");
    search.oninput = () => {
      query = search.value.trim().toLowerCase();
      if (files) renderList();
    };
    search.onkeydown = e => {
      if (e.key === "Enter") list.querySelector("button")?.click();
      if (e.key === "ArrowDown") {
        e.preventDefault();
        list.querySelector("button")?.focus();
      }
    };

    function sync() {
      desk.context();
      if (project !== currentProjectId) {
        project = currentProjectId;
        qualityFilter = "";
        graphCheckPicked = "";
        graphCheckAccepting = false;
        graphCheckUnfolded.clear();
        if (graphCheckOpen && graphViewActive()) renderGraphSide();
        tabs.clear();
        desk.reset();
        clear();
      }
      if (language === currentUiLang()) return;
      language = currentUiLang();
      desk.translate();
      search.placeholder = i18n("files.search");
      search.setAttribute("aria-label", search.placeholder);
      const logo = node("div", "studio-mark");
      logo.innerHTML = mark("idle");
      welcome.replaceChildren(logo,node("h2", "", i18n("files.home")));
      drawn = read = false;
      review.replaceChildren();
      redraw();
    }

    /** The project changed: nothing of the last one stays, answers to come included. */
    function clear() {
      request++;
      reading++;
      drawn = read = false;
      view.replaceChildren();
      review.replaceChildren();
      list.replaceChildren();
      files = null;
      search.value = folder = path = query = "";
    }

    /** Draw what is in front and no longer holds. */
    function redraw() {
      // A core that is still starting says "ready" when there is someone to ask.
      if (!composerConn()?.isOpen()) return;
      if (panel.current() === "files" && !drawn) path ? preview(path) : browse(folder, false, false);
      if (panel.current() === "changes" && !read) changes();
    }

    panel.register({
      id: "changes",
      icon: "diff",
      titleKey: "panel.changes",
      fixed: true,
      mount: (host) => host.append(review),
      onShow: redraw,
    });
    panel.register({
      id: "files",
      icon: "folder",
      titleKey: "files.title",
      mount: (host) => host.append(view),
      /** @param {{file?: string, line?: number, find?: boolean}} [args] a file to read, or the search to type in */
      onShow(args) {
        if (args?.file) preview(args.file, args.line);
        else if (args?.find) browse();
        else redraw();
      },
    });

    // The connection came up, or the agent has just written: what was read of
    // the changes may be old. A patch that is open is being read; it stays.
    window.addEventListener("message", (e) => {
      const type = e.data?.type;
      if (type !== "ready" && type !== "turnComplete" && type !== "pendingCleared") return;
      if (review.querySelector('[aria-expanded="true"]')) return;
      read = false;
      redraw();
    });

    function header(title, back, reload) {
      drawn = true;
      const bar = node("div", "wf-head");
      if (back) bar.append(action("arrow-left", i18n("files.title"), back));
      const location = path ? path.split("/").slice(0,-1).join("  /  ") : "";
      const name = node("strong", "", path ? location || workspaceRootNow().split(/[\\/]/).pop() || i18n("files.title") : title);
      name.title = title;
      bar.append(name, action("reload", i18n("files.reload"), reload));
      view.replaceChildren(bar);
      if (tabs.size) {
        const strip = node("div", "wf-tabs");
        strip.setAttribute("aria-label", i18n("studio.tabs"));
        strip.addEventListener("wheel", e => {
          if (e.deltaY && strip.scrollWidth > strip.clientWidth) {
            strip.scrollLeft += e.deltaY;
            e.preventDefault();
          }
        }, {passive:false});
        for (const file of tabs.keys()) {
          const tab = node("div", "wf-tab");
          const pick = action("read", file.split("/").pop(), () => preview(file), true);
          pick.title = file;
          tab.dataset.ext = file.split(".").pop().toLowerCase();
          tab.addEventListener("auxclick", e => {
            if (e.button === 1) tab.lastElementChild.click();
          });
          pick.setAttribute("aria-pressed", String(file === path));
          tab.append(pick, action("close", i18n("desk.closeTab") + " " + file, () => {
            tabs.delete(file);
            if (file === path) {
              const last = Array.from(tabs.keys()).pop();
              last ? preview(last) : browse(folder);
            } else {
              tab.remove();
              if (!tabs.size) strip.remove();
            }
          }));
          strip.append(tab);
        }
        strip.append(action("plus", i18n("files.open"), () => browse()));
        view.append(strip);
        const active = strip.querySelector('[aria-pressed="true"]');
        active?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
      return ++request;
    }

    function changes() {
      const conn = composerConn();
      if (!conn) return;
      read = true;
      const id = ++reading;
      if (!review.childElementCount) {
        const bar = node("div", "wf-head");
        bar.append(node("strong", "", i18n("desk.git")), action("reload", i18n("files.reload"), changes));
        review.append(bar);
      }
      renderWorkspaceGit(review, conn, () => reading === id, node, action, open);
    }

    function renderList() {
      const prefix = folder ? folder + "/" : "";
      const dirs = new Set(), rows = [];
      for (const file of files) {
        if (query) {
          if (file.toLowerCase().includes(query)) rows.push(file);
        } else if (file.startsWith(prefix)) {
          const rest = file.slice(prefix.length);
          if (rest.includes("/")) dirs.add(rest.split("/")[0]);
          else rows.push(file);
        }
      }
      list.replaceChildren();
      for (const dir of dirs) {
        const b = action("folder", dir, () => browse(prefix + dir), true);
        b.append(node("span", "wf-arrow", "›"));
        list.append(b);
      }
      let shown = 0;
      function more() {
        for (const file of rows.slice(shown, shown + 200)) {
          addFile(file);
          shown++;
        }
        if (shown < rows.length) {
          const next = action("chevron-down", i18n("files.next"), () => {
            next.remove();
            more();
          }, true);
          list.append(next);
        }
      }
      function addFile(file) {
        const name = file.split("/").pop();
        const b = action("read", name, () => preview(file), true);
        b.title = file;
        b.dataset.ext = name.split(".").pop().toLowerCase();
        if (query && file.includes("/")) b.append(node("small", "", file.slice(0, -name.length - 1)));
        list.append(b);
      }
      more();
      if (!list.childElementCount) list.append(node("p", "wf-note", i18n("files.empty")));
      if (files.length >= 25000) list.prepend(node("p", "wf-note", i18n("files.more")));
      list.scrollTop = 0;
    }

    /** Read a file in the Files tab. */
    function open(file, line = 0) {
      panel.open("files", { file, line });
    }

    async function browse(dir = "", refresh = false, focus = true) {
      const conn = composerConn();
      if (!conn) return;
      path = "";
      if (dir !== folder) search.value = query = "";
      folder = dir;
      const back = dir ? () => browse(dir.split("/").slice(0, -1).join("/")) : null;
      const id = header(dir || i18n("files.title"), back, () => browse(dir, true));
      view.append(search, list);
      if (focus) {
        search.focus({ preventScroll: true });
        search.select();
      }
      if (refresh) files = null;
      if (!files) {
        list.textContent = i18n("files.wait");
        try {
          const result = await conn.send("tool.call", { name: "glob", input: { pattern: "**/*", limit: 25000 } });
          if (id !== request) return;
          files = (result.files || []).map(f => f.path.replace(/\\/g, "/")).sort();
        } catch (err) {
          if (id === request) list.textContent = reasonOf(err);
          return;
        }
      }
      renderList();
    }

    function sourceLine(line, lang) {
      const row = node("div", "");
      if (line.length > 1500 || !["go","js","jsx","ts","tsx","py","rust"].includes(lang)) {
        row.textContent = line;
        return row;
      }
      // Keep the source as text nodes, even for files containing markup.
      const tokens = /\/\/.*|#.*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b(?:package|import|func|function|class|def|if|else|for|range|return|var|const|let|struct|type|interface|switch|case|default|async|await|export|from|defer|fn|pub|use)\b/g;
      let end = 0;
      for (const match of line.matchAll(tokens)) {
        const token = match[0];
        const kind = /^[#/]/.test(token) ? "cm" : /^["']/.test(token) ? "str" : "kw";
        row.append(line.slice(end, match.index), node("span", "syn-" + kind, token));
        end = match.index + token.length;
      }
      row.append(line.slice(end));
      return row;
    }

    async function preview(file, lineNumber = 0) {
      const conn = composerConn();
      if (!conn) return;
      const root = workspaceRootNow();
      path = file.replace(/\\/g, "/");
      if (pathInsideWorkspace(root, path)) path = path.slice(root.replace(/[\\/]+$/, "").length + 1);
      if (!tabs.has(path)) tabs.set(path, 0);
      const selected = path;
      const id = header(path, () => browse(folder), () => preview(path));
      const status = node("p", "wf-note", i18n("files.wait"));
      status.setAttribute("role", "status");
      view.append(status);
      try {
        const r = await conn.send("tool.call", { name: "read", input: { path, max_bytes: 262144 } });
        if (id !== request) return;
        const text = r.content.replace(/^<system-reminder>[\s\S]*?<\/system-reminder>\r?\n\r?\n/, "");
        if (text.includes("\0") || (!r.truncated && text.includes("\ufffd"))) {
          status.textContent = i18n("files.binary");
          return;
        }
        const code = node("pre", "wf-code");
        code.tabIndex = 0;
        // read numbers each line. Keep the gutter outside the selectable text.
        const lines = text.replace(/\r?\n$/, "").split(/\r?\n/);
        const lang = langFromPath(path);
        for (const line of lines) code.append(sourceLine(line.replace(/^ *\d+: /, ""), lang));
        const foot = node("div", "wf-foot");
        foot.append(node("small", "", r.truncated ? i18n("files.partial") :
          lang.toUpperCase() + "   ·   " + lines.length + " " + i18n("studio.lines") + "   ·   " + Math.ceil(r.size / 1024) + " KiB"),
          action("attach", i18n("files.attach"), () => {
            toRenderer({ type: "filesPicked", files: [attachmentRefFromPath(path)] });
            panel.showChat();
            document.getElementById("input").focus();
          }, true));
        status.replaceWith(code, foot);
        code.focus();
        const target = lineNumber && code.children[lineNumber - 1];
        if (target) {
          target.classList.add("wf-target");
          target.scrollIntoView({ block: "center" });
        } else code.scrollTop = tabs.get(selected) || 0;
        code.onscroll = () => {
          if (id === request) tabs.set(selected, code.scrollTop);
        };
      } catch (err) {
        if (id === request) status.textContent = reasonOf(err);
      }
    }

    document.addEventListener("keydown", e => {
      if (e.defaultPrevented || !currentProjectId || e.target?.closest?.(".desk-console")) return;
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.code === "KeyP" || e.key.toLowerCase() === "p")) {
        if (document.getElementById("app").hidden) return;
        e.preventDefault();
        panel.open("files", { find: true });
      }
    });
    return { sync, preview: open, quality: desk.quality, trust: desk.trust };
  })();
})();
