/* AUTO-GENERATED — do not edit. Sources: ui/web/src/settings/*  →  node ui/web/scripts/bundle-settings-web.mjs */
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

      "mode.menu": "How the agent works",
      "mp.roles_hint": "Which model does which work in Orchestra mode",
      "access.browser.look": "Look at pages",
      "mode.name.build": "Build",
      "mode.name.plan": "Plan",
      "mode.name.explore": "Explore",
      "mode.name.ask": "Ask",
      "mode.name.debug": "Debug",
      "mode.name.architecture": "Architecture",
      "mode.name.agent": "Agent",
      "mode.name.orchestra": "Orchestra",
      "mode.about.agent": "Decides itself how to do the task",
      "mode.about.orchestra": "A lead hands the work out to helpers",
      "mode.about.plan": "A plan first, code after you approve it",
      "mode.about.ask": "Answers and changes nothing",
      "mode.about.debug": "Looks for the cause of an error",
      "mode.about.architecture": "Describes the design before the code",
      "mode.about.build": "Writes code straight away",
      "mode.about.explore": "Reads the project and changes nothing",
      "access.ask.label": "Ask",
      "access.auto.label": "Almost everything itself",
      "access.full.label": "Full access",
      "access.renamed":
        "“Full access” used to mean everything without questions. There are three levels now, and your choice has become “Almost everything itself”: it asks before deleting, installing, using the network and sending. “Full access” is in the access menu under the message field.",
      "access.menu_title": "What the agent does without you",
      "access.confirm.title": "Turn on full access?",
      "access.confirm.body": "The agent will run commands and save edits to disk without asking in this chat, delete and overwrite files, install programs and use the network. It still asks before sending something out.",
      "access.confirm.taint": "It still asks before a command, too, once a turn has read someone else's text: a web page, an issue, an outside tool's answer.",
      "access.confirm.yes": "Turn on",
      "access.confirm.no": "Don't turn on",
      "access.held.full": "This turn will finish with full access.",
      "access.held.auto": "This turn will finish at “Almost everything itself”.",
      "access.held.label.full": "Still full access",
      "access.held.label.auto": "Still almost everything",
      "access.held.full.chat": "“{chat}” will finish with full access.",
      "access.held.auto.chat": "“{chat}” will finish at “Almost everything itself”.",
      "access.held.browser": "This turn will finish with the browser access it had.",
      "access.held.browser.chat": "“{chat}” will finish with the browser access it had.",
      "access.held.go": "Open chat",
      "mp.no_address": "needs an address",
      "mp.lost": "The project is not connected.",
      "mp.unread": "Could not read the list of providers.",
      "mp.pin_failed": "Could not pin the model: the settings did not answer.",
      "ctx.part.system": "Agent instructions",
      "ctx.part.tools": "Tool descriptions",
      "ctx.part.project_doc": "Project instructions",
      "ctx.part.memory": "Memory",
      "ctx.part.rules": "Memory and rules",
      "ctx.part.skills": "Skills",
      "ctx.part.agents": "Agents",
      "ctx.part.files": "Files read",
      "ctx.part.commands": "Command and search output",
      "ctx.part.web": "Web pages",
      "ctx.part.summary": "Summary of earlier messages",
      "ctx.part.messages": "Messages and answers",
      "ctx.part.conversation": "Conversation",
      "ctx.part.other": "Other",
      "ctx.pct_full": "{n}% full",
      "ctx.used_of": "{used} / {limit} tokens",
      "ctx.up_to": "Up to {limit} tokens",
      "ctx.menu_title": "What fills the context",
      "ctx.of": "{used} of {limit}",
      "ctx.free": "{n} tokens free.",
      "ctx.no_window": "How much this model can hold is unknown.",
      "ctx.is_estimate": "This is an estimate: the provider has not reported a count yet.",
      "ctx.is_measured": "The total is the provider's count, the parts are estimated.",
      "ctx.empty": "No count yet: it comes with the model's work in this chat.",
      "ctx.compact": "Compact",
      "ctx.compacting": "Compacting…",
      "ctx.compact_hint": "Replaces the start of the chat with a short summary",
      "ctx.compact_busy": "Available once the turn ends",
      "ctx.compact_empty": "There is nothing to compact yet",
      "mp.search": "Model or provider",
      "mp.recent": "Recent",
      "mp.pinned": "Pinned",
      "mp.local": "On this computer",
      "mp.lan": "On another computer",
      "mp.cloud": "In the cloud",
      "mp.off": "Not connected",
      "mp.connect": "Connect",
      "mp.no_key": "needs a key",
      "mp.unnamed": "Model server",
      "mp.more": "Also available: {names}",
      "mp.why.http": "error {code}",
      "mp.why.offline": "does not answer",
      "mp.why.refused": "did not give its list of models",
      "mp.kept": "{name}: {reason}. These are the last known models.",
      "mp.trouble": "{name}: {reason}.",
      "mp.none_at": "{name}: no models.",
      "mp.retry": "Check again",
      "mp.checking": "Checking…",
      "mp.gone": "no longer offered",
      "mp.pin": "Pin {model}",
      "mp.unpin": "Unpin {model}",
      "mp.window": "Holds up to {n} tokens",
      "mp.saved": "The choice is saved for this project.",
      "mp.this_chat": "The choice is for this chat.",
      "mp.for_project": "Make this the project's model",
      "mp.follow_project": "Use the project's model",
      "reasoning.head": "Reasoning",
      "reasoning.project": "Auto",
      "reasoning.project_hint": "As the project has it, or as the model does by itself",
      "reasoning.low": "Low",
      "reasoning.medium": "Medium",
      "reasoning.high": "High",
      "reasoning.max": "Maximum",
      "reasoning.none": "{model} answers without separate reasoning",
      "turn.model_starting": "Starting {model}…",
      "notice.provider_silent": "{from} does not answer: {to} answers instead.",
      "notice.provider_untrusted": "{from} was not asked: only this project chose it or set it up, and nobody has trusted the project yet. The chat's text did not go there.",
      "refuse.trust": "Only the files of this project say where {name} is, and the project is not trusted yet.",
      "refuse.fallback": "{name} does not answer. The spare provider, {spare}, is named only by this project, and the project is not trusted yet.",
      "refuse.moved": "This project has changed the address of {name}. If you trust the new address, choose the model again.",
      "refuse.no_model": "No model is chosen for {name}.",
      "refuse.provider": "{name} cannot be used now.",
      "refuse.not_sent": "The message was not sent.",
      "refuse.now_trusted": "The project is trusted now.",
      "refuse.trust_more": "Trust also turns on these settings of the project: {keys}",
      "refuse.trust_all": "Trust also turns on the project's other settings: programs it starts, addresses, keys.",
      "refuse.back": "Put the message back",
      "refuse.choose": "Choose a model",
      "refuse.send": "Send",
      "refuse.continue": "Continue",
      "refuse.compact": "Compact",
      "refuse.trust_and_send": "Trust the project and send",
      "refuse.trust_and_continue": "Trust the project and continue",
      "refuse.trust_and_compact": "Trust the project and compact",
      "refuse.trusting": "One moment…",
      "refuse.trust_only": "Trust the project",
      "refuse.trust_failed": "The core did not take the trust. “Details” has its reason.",
      "refuse.trust_busy": "The project is not trusted yet: a turn is running. Try again when it ends.",
      "refuse.trust_changed": "The project's settings have changed, and it is not trusted yet. Look at what the trust turns on now.",
      "refuse.trust_unread": "The project is not trusted yet: what it would turn on could not be read. Try again.",
      "mp.busy": "The running turn will finish on its own model.",
      "mp.providers": "Providers",
      "mp.roles": "Models by role",
      "mp.main": "Main model",

      "access.section": "Access",
      "access.ask.hint": "Asks before every command; edits wait for you",
      "access.auto.hint": "Saves edits itself. Asks about deleting, installing, the network and sending",
      "access.full.hint": "Asks only before sending something out and after reading someone else's text",
      "access.note": "Ask: edits wait for your review. At the other levels they are saved to disk at once.",
      "access.tools.section": "Tools",
      "access.browser.label": "Browser",
      "access.browser.hint":
        "Sees the page in your Browser view, with your session, or opens one of its own. Not available with “Quick” thoroughness.",
      "access.browser.on": "{hint} · browser on",
      "access.browser.drive.label": "Act on the page",
      "access.browser.drive.hint":
        "Clicks, types and opens other addresses. The Browser view shows when it does.",
      "access.browser.eval.label": "Run script on the page",
      "access.browser.eval.hint":
        "Runs code of its own on the page, with your session. This is stronger than all of the above.",

      "turn.working": "Working…",
      "turn.running_tools": "Running tools…",
      "turn.queued": " · {n} queued",
      "turn.tasks_done": "✓ Tasks done",

      "tool.name.read": "Read",
      "tool.name.ls": "List",
      "tool.name.write": "Write",
      "tool.name.edit": "Edit",
      "tool.name.grep": "Search",
      "tool.name.glob": "Find files",
      "tool.name.symbols": "Symbols",
      "tool.name.explore": "Explore code",
      "tool.name.semantic_search": "Search by meaning",
      "tool.name.repo_map": "Project map",
      "tool.name.project_check": "Project check",
      "tool.name.bash": "Command",
      "tool.name.bash.output": "Command output",
      "tool.name.bash.kill": "Stop command",
      "tool.name.fs.delete": "Delete",
      "tool.name.fs.rename": "Rename",
      "tool.name.diff.preview": "Diff preview",
      "tool.name.ast_rename": "Rename symbol",
      "tool.name.task": "Task",
      "tool.name.task_spawn": "Task",
      "tool.name.task_wait": "Wait for tasks",
      "tool.name.task_cancel": "Cancel task",
      "tool.name.task_result": "Task result",
      "tool.name.task_board": "Task board",
      "tool.name.send_message": "Message to an agent",
      "tool.name.agent_post": "Note to an agent",
      "tool.name.contract_freeze": "Freeze contract",
      "tool.name.todowrite": "Todo list",
      "tool.name.todoread": "Read todo list",
      "tool.name.memory_write": "Save to memory",
      "tool.name.memory_read": "Read memory",
      "tool.name.memory_search": "Search memory",
      "tool.name.lesson_promote": "Save lesson",
      "tool.name.playbook_promote": "Save playbook",
      "tool.name.update_working_state": "Working notes",
      "tool.name.question": "Question",
      "tool.name.skill_invoke": "Skill",
      "tool.name.plan_exit": "Finish plan",
      "ask.agreed": "you agreed",
      "ask.declined": "you declined",
      "tool.name.plan_enter": "Start plan",
      "tool.name.mode_switch": "Switch mode",
      "tool.name.runtime_query": "Runtime traces",
      "tool.name.webfetch": "Web page",
      "tool.name.websearch": "Web search",
      "tool.name.git.status": "Git status",
      "tool.name.git.log": "Git log",
      "tool.name.git.diff": "Git diff",
      "tool.name.git.commit": "Git commit",
      "tool.name.git.branch": "Git branch",
      "tool.name.git.checkout": "Git checkout",
      "tool.name.git.push": "Git push",
      "tool.name.git.worktree.add": "Add worktree",
      "tool.name.git.worktree.list": "Worktrees",
      "tool.name.git.worktree.prune": "Prune worktrees",
      "tool.name.git.worktree.remove": "Remove worktree",
      "tool.name.gh.pr.list": "Pull requests",
      "tool.name.gh.pr.view": "Pull request",
      "tool.name.gh.pr.create": "New pull request",
      "tool.name.gh.issue.list": "Issues",
      "tool.name.gh.issue.view": "Issue",
      "tool.name.lsp.definition": "Definition",
      "tool.name.lsp.references": "References",
      "tool.name.lsp.hover": "Symbol info",
      "tool.name.lsp.diagnostics": "Diagnostics",
      "tool.name.lsp.rename": "Rename symbol",
      "tool.name.browser.navigate": "Open page",
      "tool.name.browser.snapshot": "Page snapshot",
      "tool.name.browser.screenshot": "Screenshot",
      "tool.name.browser.click": "Click",
      "tool.name.browser.type": "Type text",
      "tool.name.browser.fill": "Fill field",
      "tool.name.browser.select": "Select option",
      "tool.name.browser.wait": "Wait for page",
      "tool.name.browser.eval": "Run in page",
      "tool.name.browser.close": "Close browser",
      "tool.failed": "failed",
      "tool.refused": "you refused",
      "tool.skipped": "skipped",
      "tool.stopped": "stopped",
      "question.words_kept": "The question was withdrawn. The answer you had begun is in the message field.",
      "tool.body.stopped": "Stopped before it gave a result",
      "time.ms": "{n}ms",
      "todos.none": "the list is empty",
      "todos.count.one": "{n} to-do",
      "todos.count.other": "{n} to-dos",
      "todos.done": "{n} done",
      "tool.cmd.code": "exit {n}",
      "tool.cmd.truncated": "output cut off",
      "tool.cmd.empty": "The command printed nothing",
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
      "diff.keep": "Apply",
      "diff.drop": "Discard",
      "diff.keep_title": "Apply just this file (a)",
      "diff.drop_title": "Reject just this file (x)",

      "conn.connecting": "Connecting…",
      "conn.reconnecting": "Reconnecting…",
      "conn.reconnecting_n": "Reconnecting… ({n})",
      "conn.lost": "lost the connection to the core — reload the page to try again",
      "conn.last_unopened": "The last chat could not be opened, so this is a new one: {detail}",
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
      "studio.apply": "Done",
      "studio.other": "More settings",
      "studio.monitor": "Terminal",
      "studio.fileSearch": "Search files",
      "studio.tabs": "Open tabs",
      "desk.quality": "Project quality",
      "desk.restart": "Restart shell",
      "desk.rights": "with your rights",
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
      "panel.fold": "Hide the panel",
      "panel.show": "Show the panel",
      "panel.max": "Widen over the chat",
      "panel.unmax": "Back to the usual width",
      "panel.failed": "This view could not open.",
      "panel.retry": "Try again",
      "panel.agent_opened": "the agent opened a page",
      "desk.start": "Start the terminal",
      "desk.start_note": "The terminal is not running.",
      "desk.ended": "Shell exited. Restart to reconnect.",
      "desk.offline": "Terminal unavailable. Start Orchestra with web --terminal.",
      "desk.closeTab": "Close tab",
      "desk.working": "Working tree",
      "desk.staged": "Staged",
      "desk.untracked": "Untracked",
      "desk.truncated": "Diff truncated",
      "desk.trace": "Open the log",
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
      "subagents.waits_for": "waits for: {who}",
      "subagents.wait.depends": "It starts once what it builds on is ready.",
      "subagents.wait.files": "They change the same files: one after another.",
      "subagents.wait.slot": "As many subagents as the settings allow are working already.",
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
      "subagents.status.stopped": "stopped",
      "subagents.stopped.one": "{n} stopped",
      "subagents.stopped.other": "{n} stopped",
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
      "browser.empty": "No page open",
      "browser.empty_hint": "Enter the address of a running site. The model sees the same page as you.",
      "browser.forward": "Forward",
      "browser.reload": "Reload",
      "browser.pick": "Pick an element on the page",
      "browser.url_hint": "Address or search",
      "browser.links": "Saved links",
      "browser.suggest_search": "{engine}: {q}",
      "browser.links_empty": "Nothing saved yet",
      "browser.link_save": "Save this page",
      "browser.link_saved": "Saved",
      "browser.link_unkept": "This address can't be saved",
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
      "browser.zoom_in": "Zoom in",
      "browser.zoom_out": "Zoom out",
      "browser.engine": "Search with",
      "browser.app": "Outside browser",
      "browser.app_default": "The system's browser",
      "browser.clear_cookies": "Clear cookies",
      "browser.clear_cache": "Clear cache",
      "browser.clear_site": "Clear this site's data",
      "browser.cleared": "Cleared",
      "browser.picking": "Click an element in the browser panel. Escape cancels.",
      "browser.picked": "Picked {tag} from {url} — attached as {name}",

      // The browser's settings page
      "brs.title": "Browser",
      "brs.not_started": "The browser did not take the settings, so clearing, downloads and Global Privacy Control are not shown: {detail}",
      "brs.agent": "The agent may use the browser",
      "brs.agent_hint": "A new chat, and a window that has just been opened, start with looking at pages of the built-in browser allowed. Acting on a page and running code are allowed apart, in the chat's access menu.",
      "brs.main": "General",
      "brs.open": "Where links open",
      "brs.open_hint": "Links from chats and from settings",
      "brs.local": "Where local addresses open",
      "brs.local_hint": "localhost, 127.0.0.1 and ::1: sites that run on this computer",
      "brs.place.panel": "Built-in browser",
      "brs.place.system": "System browser",
      "brs.place.gone": "{name} (not installed)",
      "brs.engine": "Search engine",
      "brs.engine_hint": "Looks up what is typed in the address bar and is not an address",
      "brs.full": "Show the full address",
      "brs.full_hint": "Off: the bar shows the site and the beginning of the path, and the whole address when you click it. http:// is always shown.",
      "brs.gpc": "Global Privacy Control",
      "brs.gpc_hint": "Asks sites not to sell or share your data. It is up to a site to comply. Works for pages opened after it is turned on; WebSocket connections and background scripts may go without it.",
      "brs.data": "Data",
      "brs.clear": "Browser data",
      "brs.clear_hint": "What the built-in browser has kept on this computer. The application's settings and other browsers are not touched.",
      "brs.clear.open": "Clear…",
      "brs.clear.what": "What to clear",
      "brs.clear.since": "For how long back",
      "brs.clear.go": "Clear",
      "brs.clear.sure": "Clear {what} ({since})?",
      "brs.clear.signins": "You will be signed out of sites.",
      "brs.clearing": "Clearing…",
      "brs.cleared": "Cleared",
      "brs.not_cleared": "Could not clear: {detail}",
      "brs.kind.history": "Browsing history",
      "brs.kind.history_hint": "The pages you opened, and the address bar's suggestions from them",
      "brs.kind.site": "Cookies and site data",
      "brs.kind.site_hint": "Your sign-ins on sites will be lost",
      "brs.kind.cache": "Cached files",
      "brs.kind.cache_hint": "Pages may load slower the first time",
      "brs.kind.downloads": "List of downloads",
      "brs.kind.downloads_hint": "The files themselves stay",
      "brs.back.1": "Last hour",
      "brs.back.24": "Last 24 hours",
      "brs.back.168": "Last 7 days",
      "brs.back.720": "Last 30 days",
      "brs.back.0": "All time",
      "brs.history": "Browsing history",
      "brs.history_hint": "The last pages opened in the built-in browser",
      "brs.history.show": "Show",
      "brs.history.hide": "Hide",
      "brs.history.find": "Search history",
      "brs.history.none": "No pages yet",
      "brs.history.forget": "Remove {url} from history",
      "brs.history.clear": "Clear history",
      "brs.history.sure": "Clear all of the history?",
      "brs.downloads": "Downloads",
      "brs.folder": "Download folder",
      "brs.folder.system": "The system's downloads folder",
      "brs.folder.change": "Change",
      "brs.folder.reset": "Use the system's",
      "brs.folder.bad": "This folder cannot be used, files go to the system's one. {detail}",
      "brs.ask": "Ask where to save each file",
      "brs.ask_hint": "Downloaded files are never opened by themselves",
      "brs.away": "The built-in browser is a part of the Orchestra application. This page is open in an ordinary browser, so these are set up in the application:",
      "brs.unread": "The history could not be read, so nothing was changed. Try again.",
      "brs.refused": "This cannot be set here",

      "composer.send": "Send",
      "composer.orchestra_title": "Orchestra roles & tiers",
      "cost.aria": "Spend and balance",
      "cost.title": "Spend",
      "cost.note": "Provider-reported cost · OpenRouter usage accounting",
      "ctx.aria": "Context usage",
      "ctx.title": "Context",
      "ctx.note": "Estimate from last LLM step · conversation grows during the turn",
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
      "feed.read.one": "read {n} file",
      "feed.read.other": "read {n} files",
      "feed.changed.one": "changed {n}",
      "feed.changed.other": "changed {n}",
      "feed.changed_files.one": "changed {n} file",
      "feed.changed_files.other": "changed {n} files",
      "feed.deleted.one": "deleted {n} file",
      "feed.deleted.other": "deleted {n} files",
      "feed.run.one": "ran {n} command",
      "feed.run.other": "ran {n} commands",
      "feed.search.one": "searched {n} time",
      "feed.search.other": "searched {n} times",
      "feed.helpers.one": "started {n} helper",
      "feed.helpers.other": "started {n} helpers",
      "feed.more.one": "{n} more action",
      "feed.more.other": "{n} more actions",
      "feed.actions.one": "{n} action",
      "feed.actions.other": "{n} actions",
      "feed.failed.one": "{n} failed",
      "feed.failed.other": "{n} failed",
      "feed.skipped.one": "{n} not run",
      "feed.skipped.other": "{n} not run",
      "feed.stopped.other": "{n} stopped",
      "feed.latest": "To the latest",
      "tool.running": "running",
      "tool.waits": "waits for your yes",
      "tool.waits_answer": "waits for your answer",
      "think.label": "Think",
      "diff.no_changes": "No line changes detected",
      "diff.unavailable": "Diff preview unavailable",

      "perm.install_lsp": "Install language server?",
      "perm.allow_tool": "Allow {tool}?",
      "perm.tool": "tool",
      "perm.install_extra": "Install the language server for this workspace, or skip.",
      "perm.taint_extra":
        "Asked even with full access: this turn has read text that someone else wrote (a web page, an issue, a tool's answer), and the action could come from that text. Allow it only if it is what you want done.",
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

      "effort.head": "Thoroughness",
      "effort.options": "Options",
      "effort.low": "Quick",
      "effort.medium": "Normal",
      "effort.high": "Thorough",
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
      "model.reading": "Loading…",
      "model.reading_hint": "This chat's model has not been read yet",
      "model.failed": "Model not known",
      "model.failed_hint": "This chat could not be read, so its model is not known. It is asked for again.",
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
      "stage.aria": "What the chat is doing",
      "stage.plan": "Plan",
      "stage.work": "Work",
      "stage.edits": "Edits",
      "stage.allow_command": "Allow this command?",
      "stage.what_runs": "What will run",
      "stage.helper_asks": "A helper asks: {name}",
      "stage.key_title": "Go to the question",
      "stage.key_hint": "{keys} leads to it.",
      "stage.more_wait": "{n} more waiting",
      "stage.x_of_y": "{x} of {y}",
      "stage.answer": "Answer",
      "stage.own_answer": "Your own answer",
      "stage.your_answer": "Your answer",
      "stage.plan_ready": "The plan is ready.",
      "stage.plan_note": "The agent starts changing files only after your word.",
      "stage.mend": "Correct",
      "stage.start": "Start",
      "stage.plan_what": "What to change in the plan",
      "stage.show_steps": "Show the tasks",
      "stage.hide_steps": "Hide the tasks",
      "stage.step.done": "done",
      "stage.step.now": "now",
      "stage.step.next": "ahead",
      "stage.helpers.one": "{n} helper",
      "stage.helpers.other": "{n} helpers",
      "stage.seconds": "{n}s",
      "stage.minutes": "{m}m {s}s",
      "stage.say_work": "The agent is working.",
      "stage.say_edits": "The edits wait for your decision.",
      "stage.details": "Details",
      "stage.continue": "Continue",
      "stage.to_edits": "To the edits",
      "stage.goes_on_from": "It goes on from the last finished step.",
      "stage.try_again": "It could not go on just now. Try again.",
      "stage.write_to_go_on": "Send a message to go on.",
      "stage.wait_other": "Another chat is working. This one can go on after it.",
      "stage.halt.interrupted": "The turn broke off: Orchestra was closed before it ended.",
      "stage.halt.other": "The turn broke off.",
      "stage.halt.no_resume": "This turn cannot be continued.",
      "stage.halt.unreadable": "The model's answer could not be read, try after try.",
      "stage.halt.key": "The provider did not accept the key.",
      "stage.halt.balance": "The provider's account has run out of funds.",
      "stage.halt.limit": "The provider asks to wait: too many requests.",
      "stage.halt.window": "The conversation no longer fits the model's window.",
      "stage.halt.timeout": "The model took too long to answer.",
      "stage.halt.no_server": "There is no connection to the model's server.",
      "stage.changed.one": "{n} file changed",
      "stage.changed.other": "{n} files changed",
      "stage.commit": "Commit",
      "commit.message": "Commit message",
      "commit.later": "Later",
      "commit.do": "Commit",
      "commit.running": "Committing…",
      "commit.hooks": "The repository's checks may take a while.",
      "commit.stop": "Stop",
      "commit.stopping": "Stopping…",
      "commit.stopped": "The commit was stopped.",
      "commit.failed": "The commit was not made.",
      "commit.locked": "Another Git is at work here, or one broke off. If none runs, delete {path} and try again.",
      "commit.said": "What Git said",
      "commit.done": "Committed",
      "commit.done_in": "Committed to {branch}",
      "commit.close": "Done",
      "commit.push": "Push…",
      "commit.push_ask": "Send {branch} to {remote}?",
      "commit.not_now": "Not now",
      "commit.left": "The repository is no longer on {branch}, so nothing is offered to be sent.",
      "commit.where": "Where to send {branch}?",
      "commit.no_server": "This repository has no server to send {branch} to. Add one in a terminal: git remote add.",
      "commit.send": "Send",
      "commit.pushing": "Sending…",
      "commit.push_failed": "The commit was not sent.",
      "commit.note": "Commit: {message}",
      "commit.pushed": "Sent: {branch} to {remote}",
      "commit.say": "The edits are on the disk. They can be committed.",
      "commit.goes_to": "Goes to {remote}, branch: {branch}",
      "commit.goes_to_force": "Goes to {remote}, branch: {branch}, over what is there",
      "commit.current_branch": "the current branch",
      "commit.files.one": "{n} file of this chat",
      "commit.files.other": "{n} files of this chat",
      "stage.files": "Changed files",
      "stage.discard_all": "Discard all the edits? They cannot be brought back.",
      "stage.keep_edits": "Keep them",
      "stage.apply_rest": "Apply the rest",
      "stage.refused": "Not applied, changed on the disk since: {files}.",
      "stage.others_wait": "The other edits still wait.",
      "turn.resumed": "The turn goes on from where it stopped.",
      "turn.broken_off": "The turn broke off",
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
      "menu.search": "Search",
      "menu.head_rename": "{name}. Rename (F2)",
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
      "rail.show": "Show the menu",
      "rail.fold": "Fold the menu",
      "rail.add_workspace": "Add a workspace folder",
      "files.title": "Files",
      "files.open": "Open file",
      "files.search": "Find by name or path",
      "files.empty": "No files found",
      "files.more": "Showing the first 25,000 files",
      "files.next": "Show more",
      "files.partial": "Only the first 256 KiB are shown",
      "files.binary": "This is a binary file: there is no text in it to show",
      "files.attach": "Attach to chat",
      "files.reload": "Refresh",
      "files.home": "What shall we work on?",
      "files.graph": "Explore graph",
      "files.wait": "Loading…",
      // Changes and Files in the panel (web)
      "cg.waiting": "Waiting for your decision",
      "cg.not_on_disk.one": "{n} file, not on the disk yet",
      "cg.not_on_disk.other": "{n} files, not on the disk yet",
      "cg.on_disk": "Already on the disk",
      "cg.files.one": "{n} file",
      "cg.files.other": "{n} files",
      "cg.badge.one": "{n} file waits for your decision",
      "cg.badge.other": "{n} files wait for your decision",
      "cg.said_add.one": "{n} line added",
      "cg.said_add.other": "{n} lines added",
      "cg.said_del.one": "{n} line removed",
      "cg.said_del.other": "{n} lines removed",
      "cg.kind.changed": "changed",
      "cg.kind.new": "new",
      "cg.kind.deleted": "deleted",
      "cg.kind.renamed": "renamed",
      "cg.kind.copied": "copied",
      "cg.kind.type": "type changed",
      "cg.kind.conflict": "conflict",
      "cg.kind.folder": "new folder",
      "cg.kind.refused": "changed on the disk",
      "cg.was": "Was {path}",
      "cg.branch": "Branch {name}",
      "cg.no_branch": "No branch",
      "cg.open_all": "Unfold all",
      "cg.fold_all": "Fold all",
      "cg.open_file": "Open the whole file",
      "cg.diff_of": "Changes in {file}",
      "cg.fold.one": "{n} unchanged line",
      "cg.fold.other": "{n} unchanged lines",
      "cg.fold_tail": "The rest of the file, unchanged",
      "cg.more_lines.one": "Show more, {n} line left",
      "cg.more_lines.other": "Show more, {n} lines left",
      "cg.show_lines.one": "Show {n} line",
      "cg.show_lines.other": "Show {n} lines",
      "cg.show_diff": "Show the changes",
      "cg.more_rows": "Show more, {n} left",
      "cg.more_files": "Show more, files left: {n}",
      "cg.no_newline": "no line break at the end",
      "cg.line_ends": "Only the line endings differ.",
      "cg.binary": "A binary file: it has no lines to compare.",
      "cg.cut": "The file is long: only the changes in its beginning are shown.",
      "cg.cut_same": "The file is long, and there are no changes in the beginning of it that could be compared.",
      "cg.mode": "File permissions: were {from}, now {to}.",
      "cg.mode_only": "Only the file's permissions change.",
      "cg.empty_file": "The file is empty.",
      "cg.emptied": "The file will be left empty.",
      "cg.only_name": "Only the name has changed.",
      "cg.not_compared": "This file cannot be compared with the earlier one here.",
      "cg.same_lines": "Git marks the file as changed, but its lines are the same.",
      "cg.fold_gone": "The file has changed since. Refresh the list to unfold these lines.",
      "cg.fold_long": "The file is too long to unfold the unchanged lines here.",
      "cg.no_git": "This project is not in Git, so what has been written to the disk is not listed here.",
      "cg.clean": "Everything on the disk is committed.",
      "cg.partial": "Too many files: only the first of them are shown.",
      "cg.none": "No changes",
      "cg.none_more": "When the agent changes files, they appear here.",
      "cg.tree": "File tree",
      "cg.waits": "waits",
      "cg.waits_said": "an edit waits for your decision",
      "cg.which": "Which text to show",
      "cg.with_edit": "With the edit",
      "cg.disk": "On the disk",
      "cg.shown_edit": "Shown with the edit that waits for your decision",
      "cg.shown_disk": "Shown as it is on the disk, without the edit",
      "cg.shown_disk_only": "An edit of this file waits for your decision. Shown as it is on the disk",
      "cg.shown_new": "The file is not on the disk yet: this is the edit that waits for your decision",
      "cg.unreadable": "The file could not be read.",
      "rail.workspaces_aria": "Workspaces",
      "rail.no_sessions": "No sessions yet",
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
      "studio.trustHelp": "Trust the project if it is yours. /trust revoke in the chat takes that back.",
      "studio.trustFailed": "The core did not take the trust: {reason}",
      "model.offline": "Offline",
      "model.unavailable": "Unavailable",
      "web.trusted": "Workspace trusted: its settings are in effect.",
      "web.trust_revoked": "Trust revoked: the workspace's machine-level settings are no longer in effect.",
      "web.switch_tabs": "Switch chats from the tabs in the title bar.",
      "web.use_model_pill": "Use the model pill in the composer to change model.",
      "web.no_workflows": "No workflows in this workspace. They live in .orchestra/workflows.",
      "web.workflows_head": "Workflows:",
      "web.no_description": "(no description)",
      "web.stages_n": "{n} stage(s)",
      "web.running_workflow": "Running workflow “{name}”…",
      "web.run_goes_on": "“{name}” is still running. Wait for its end, or stop it.",
      "web.changes_applied": "Changes applied.",
      "web.changes_discarded": "Changes discarded.",
      "web.file_applied": "{path} applied.",
      "web.file_discarded": "{path} discarded.",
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

      "map.title": "Map of the project",
      "map.at": "Map of the project: {name}",
      "map.project": "Project",
      "map.root": "Project root",
      "map.where": "Where you are on the map",
      "map.up": "One level up",
      "map.fit": "Show the whole map",
      "map.more": "{n} more",
      "map.more_in": "Show others that use it, {n} more",
      "map.more_out": "Show others it uses, {n} more",
      "map.more_inside": "Show the rest of what is inside, {n} more",
      "map.more_top": "Show the other top-level folders, {n} more",
      "map.in": "Used by: {n}",
      "map.in_none": "Used by: none found",
      "map.out": "Uses: {n}",
      "map.out_none": "Uses: none found",
      "map.both": "use each other",
      "map.both_n": "Use each other: {n}",
      "map.press": "Press a circle to go inside",
      "map.hidden": "not shown: {folders} folders, {files} files (go into a folder)",
      "map.truncated": "There are more files than the core lists",
      "map.stale": "Could not refresh, this is the last map: {detail}",
      "map.refreshing": "refreshing",
      "map.web_part": "links drawn: {n} of {of}, the strongest",
      "map.lines_n": "lines: {n}",
      "map.bytes_n": "bytes: {n}",
      "map.links_n": "used by: {in} · uses: {out}",
      "map.outside": "not in the code index",
      "map.indexing": "Reading the project's code for the map. The first time this can take a minute; the map will appear by itself.",
      "map.not_indexed": "The project's code has not been indexed yet. Press “Refresh” above to build the map.",
      "map.empty": "There are no files in this project yet. Add some, or ask for them in the chat, and the map will appear.",
      "map.unnamed": "unnamed",
      "map.symbol_stale": "The file has changed since it was read, so this text cannot be shown. Press “Refresh” above.",
      "map.symbol_no_text": "The core sent no text for this. Open the file to read it.",
      "map.symbol_part": "The first {n} of {of} lines",
      "map.kind.func": "function",
      "map.kind.method": "method",
      "map.kind.struct": "struct",
      "map.kind.interface": "interface",
      "map.kind.type": "type",
      "map.kind.test": "test",
      "map.kind.const": "constant",
      "map.kind.var": "variable",
      "map.kind.element": "element",
      "map.kind.style": "style",
      "map.kind.package": "package",
      "map.kind.class": "class",
      "map.kind.enum": "enumeration",
      "map.mark.seen": "seen",
      "map.mark.read": "being read",
      "map.mark.near": "affected by the edit",
      "map.mark.run": "a command runs here",
      "map.mark.edit": "edited",
      "map.mark.finding": "a problem is here",
      // ---- under the map
      "map.mark.found": "found by the search",
      "mu.tabs": "What to show about this place",
      "mu.tab.state": "State",
      "mu.tab.problems": "Problems",
      "mu.tab.objects": "Objects",
      "mu.tab.contents": "Contents",
      "mu.tab.code": "Code",
      "shot.reading": "Reading the screenshot",
      "shot.alt": "Screenshot of the page the agent had open",
      "shot.open": "Open the screenshot",
      "shot.missing": "The file of this screenshot is no longer there",
      "shot.refused": "This screenshot cannot be shown: it is over 10 MB, or no picture",
      "shot.failed": "The screenshot could not be read: {detail}",
      "mu.tab.turn": "Turn",
      "mt.agent": "Agent",
      "mt.main": "Main",
      "mt.now": "Now",
      "mt.goes_on": "the turn is running",
      "mt.do.read": "reads",
      "mt.do.edit": "edits",
      "mt.do.create": "creates",
      "mt.do.delete": "deletes",
      "mt.do.run": "runs",
      "mt.do.search": "searches",
      "mt.do.other": "works:",
      "mt.thinks": "thinks",
      "mt.asks": "waits for your answer",
      "mt.done": "done",
      "mt.failed": "did not finish",
      "mt.step_failed": "failed",
      "mt.over": "The turn is over",
      "mt.cut": "The turn was broken off",
      "mt.not_on_map": "not on the map",
      "mt.play": "Play the turn",
      "mt.pause": "Pause",
      "mt.to_agent": "Show the agent",
      "mt.to_now": "Back to now",
      "mt.sec": "{n} s",
      "mt.min": "{m} min {s} s",
      "mt.of": "{t} of {all}",
      "mt.slider": "Moment of the turn",
      "mt.look.think": "thinks",
      "mt.look.read": "reads, searches",
      "mt.look.run": "runs a command",
      "mt.look.edit": "edits",
      "mt.look.bad": "failed",
      "mt.on_map": "On the map:",
      "mt.edited": "Edited",
      "mt.reaches": "Folders that use what was edited",
      "mt.read": "Read",
      "mt.reading": "Reading the record of the turn",
      "mt.log_failed": "The record of the turn could not be read: {detail}",
      "mt.log_failed_seen": "The record of the turn could not be read ({detail}). Shown is what this window has seen.",
      "mt.unrecorded": "This chat is older than the record of turns, so there is nothing to show of what was done in it. The next turn will be here.",
      "mt.unrecorded_seen": "The turns of this chat are not recorded. Shown is what this window has seen.",
      "mt.empty": "The record of this chat is empty. That is so for a copy of a chat until its first turn.",
      "mt.unreadable": "Lines of the record that could not be read: {n}. The rest is shown.",
      "mt.no_places": "This record is an old one and does not say where the agent worked, so nothing is marked on the map.",
      "mt.no_times": "This record has no times. The steps stand in their order, all of one length.",
      "mt.only_said": "The agent touched no files in this turn.",
      "mt.broken_off": "The turn was broken off: its record has no end.",
      "mt.shortened": "Long waits are played faster than they were.",
      "mu.split": "Height of what is under the map",
      "mu.find": "Folder, file, function",
      "mu.find_label": "Find a folder, a file or a function",
      "mu.finding": "Looking for functions…",
      "mu.find_failed": "Functions could not be searched: {detail}",
      "mu.found_places": "Folders and files",
      "mu.found_symbols": "Functions and types",
      "mu.found_none": "Nothing found",
      "mu.first_n": "first {n}",
      "mu.checking": "Checking",
      "mu.stale": "Files have changed since the check",
      "mu.decided": "Your decision was saved after the check",
      "mu.last_at": "Last checked {time}",
      "mu.total": "Overall mark {n} out of 10",
      "mu.of_ten": "out of 10",
      "mu.no_mark": "no mark",
      "mu.checked": "checked {n} of {of}",
      "mu.partial": "checked in part",
      "mu.short.without_tests": "without tests: {n}",
      "mu.short.without_docs": "without a description: {n}",
      "mu.clean": "nothing wrong found",
      "mu.weakest": "weakest: {a} and {b}",
      "mu.weakest_one": "weakest: {a}",
      "mu.of_them": ", {hints} among them",
      "mu.found_n": "Found: {n}",
      "mu.no_core": "no connection to the core",
      "mu.lines_at": "lines {from}–{to}",
      "mu.ask.works": "Does it work",
      "mu.ask.change": "Is it easy to change",
      "mu.ask.order": "Is there order around it",
      "mu.ask.other": "Also",
      "mu.cat.build": "Build",
      "mu.cat.tests": "Tests",
      "mu.cat.security": "Security",
      "mu.cat.arch": "Architecture",
      "mu.cat.clean": "Clean code",
      "mu.cat.fragile": "Stability",
      "mu.cat.deps": "Dependencies",
      "mu.cat.docs": "Description",
      "mu.shape.library": "Library",
      "mu.shape.monolith": "Monolith",
      "mu.shape.modular_monolith": "Modular monolith",
      "mu.shape.several_programs": "Several programs in one project",
      "mu.shape.layered": "in layers",
      "mu.why.cycles": "Circles of dependencies: {n}. Parts of a circle cannot be changed one at a time.",
      "mu.why.layer_breaks": "Links against the order of layers: {n}.",
      "mu.why.hubs": "Places everything goes through: {n}. A change in one reaches many others.",
      "mu.why.heavy": "Functions that are too complex: {n}. They are long and have many branches.",
      "mu.why.clones": "Repeated pieces of code: {n}.",
      "mu.why.without_tests": "Packages without tests: {n} of {of}.",
      "mu.why.without_docs": "Packages without a description: {n} of {of}. To learn what they are for, one has to read the code.",
      "mu.why.unnamed": "The check does not name them yet, so they are not marked on the map.",
      "mu.why.nothing": "Nothing wrong was found in what was checked.",
      "mu.raise.arch": "The mark rises when circles are broken and links follow the order of layers.",
      "mu.raise.clean": "The mark rises when these functions are made simpler or split.",
      "mu.raise.tests": "The mark rises when these packages get tests.",
      "mu.raise.docs": "The mark rises when each of them gets a comment before the word package.",
      "mu.part.arch": "Checked in part: not all links between files could be read.",
      "mu.part.clean": "Checked in part: repeated code is not looked for yet.",
      "mu.part.tests": "Checked in part: the tests themselves were not run.",
      "mu.part.docs": "Checked in part: some files could not be read.",
      "mu.part.build": "Checked in part.",
      "mu.part.security": "Checked in part.",
      "mu.part.fragile": "Checked in part.",
      "mu.part.deps": "Checked in part.",
      "mu.part.other": "Checked in part.",
      "mu.why_not.build": "This version does not run the build, so nothing can be said about it.",
      "mu.why_not.security": "This version does not look for vulnerabilities and secrets.",
      "mu.why_not.fragile": "This version does not look at how often files are repaired.",
      "mu.why_not.deps": "This version does not look at the versions of libraries.",
      "mu.why_not.tests": "Only Go projects are checked for this so far, and there is too little Go here.",
      "mu.why_not.docs": "Only Go projects are checked for this so far, and there is too little Go here.",
      "mu.why_not.arch": "Too few links between files could be read to judge.",
      "mu.why_not.clean": "There is no code here in a language whose complexity is counted.",
      "mu.why_not.other": "It was not checked.",
      "mu.show_problems": "Show the problems",
      "mu.size": "Size",
      "mu.with_code": ", {n} of them with code",
      "mu.more": "More",
      "mu.gone": "Gone since last time",
      "mu.bytes": "bytes",
      "mu.wired_more": "Wired to, further",
      "mu.outside": "This file is not in the code index: the project's check does not look at it.",
      "mu.problems_here": "Problems here",
      "mu.all_n": "All {n}",
      "mu.all": "All",
      "mu.filter": "Which problems to show",
      "mu.none": "No problems found here in what was checked",
      "mu.none_unchecked": "This was not checked",
      "mu.new": "new",
      "mu.other_page": "on another page of the map",
      "mu.problem": "problem",
      "mu.cancel": "Cancel",
      "mu.accept_failed": "Not saved: {detail}",
      "mu.cut": "Break {from} → {to} at",
      "mu.find.cycle": "Circle of dependencies, parts: {n}",
      "mu.find.layer_break": "Against the order of layers",
      "mu.find.hub": "Everything goes through it · used by: {in}, uses: {out}",
      "mu.find.heavy": "Complex function · {lines}, complexity {n}",
      "mu.heavy": "complex",
      "mu.open_file": "Open in Files",
      "mu.inside": "Inside",
      "mu.inside_n": "{n}, lines on the right",
      "mu.fold": "Fold {name}",
      "mu.unfold": "Unfold {name}",
      "mu.empty_folder": "There are no files here",
      "mu.large": "The file is over 2 MB. The core does not read files this large, so its text is not shown here.",
      "mu.binary": "This is not a text file, there is nothing to read in it",
      "mu.problems.one": "{n} problem",
      "mu.problems.other": "{n} problems",
      "mu.hints.one": "{n} suggestion",
      "mu.hints.other": "{n} suggestions",
      "mu.files.one": "{n} file",
      "mu.files.other": "{n} files",
      "mu.lines.one": "{n} line",
      "mu.lines.other": "{n} lines",
      "mu.folders.one": "{n} folder with code",
      "mu.folders.other": "{n} folders with code",
      "mu.links.one": "{n} link between files",
      "mu.links.other": "{n} links between files",
      "mu.symbols.one": "{n} function or type",
      "mu.symbols.other": "{n} functions and types",
      "mu.programs.one": "{n} program",
      "mu.programs.other": "{n} programs",
      "mu.modules.one": "{n} Go module",
      "mu.modules.other": "{n} Go modules",
      "graph.depth_less": "One level of nesting less",
      "graph.depth_more": "One level of nesting more",
      "graph.files": "Files",
      "graph.files_title": "Draw the files, not only the folders",
      "graph.refresh": "Refresh",
      "graph.refresh_title": "Read the graph again",
      "graph.levels": "Levels {n} of {max}",
      "graph.levels_title": "How many levels of folders are shown",
      "graph.reading": "Reading the project graph…",
      "graph.read_failed": "Could not read the map: {detail}. Press “Refresh” above to try again.",
      "graph.row.file": "file",
      "graph.row.folder": "folder",
      "graph.row.out_in": "{out} out · {in} in",
      "graph.files_n": "{n} files",
      "graph.check.failed": "The check did not finish: {detail}",
      "graph.check.no_graph": "There is no code graph to check yet. Settings → Index & Graph → Rebuild graph.",
      "graph.check.at": "Checked {time}",
      "graph.check.first": "This is the first check: later ones are compared with it.",
      "graph.check.again": "Check again",
      "graph.check.group.accepted": "Meant to be so · {n}",
      "graph.check.more": "{n} more",
      "graph.check.coverage": "Imports traced",
      "graph.check.unread": "Imports are not read for: {langs}",
      "graph.check.state.good": "good",
      "graph.check.state.problems": "there are problems",
      "graph.check.state.hints": "there are hints",
      "graph.check.state.unchecked": "not checked",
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
      "graph.section.wired_to": "Wired to",
      "graph.link.styled_by": "styled by",
      "graph.link.styles": "styles",
      "graph.link.uses": "uses",
      "graph.link.used_by": "used by",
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
      "graph.ro.links_out": "links out",
      "graph.ro.links_in": "links in",
      "graph.reading_short": "Reading…",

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
      "set.mcp.env_hint": "A value with line breaks or outer spaces is written as a JSON string: KEY=\" a\\nb\".",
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
      "set.mcp.remote_only_title": "This panel cannot add servers by address yet. Use the Orchestra window or .orchestra.yml.",
      "set.mcp.install": "Install",
      "set.mcp.install_env": "Install…",
      "set.mcp.docs": "Docs",
      "set.mcp.remote_not_supported":
        "This server is reached by its address, and this panel cannot add such servers yet. Use the Orchestra window or .orchestra.yml.",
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
      // The web client's settings window.
      "st.search": "Search settings",
      "st.search_none": "Nothing found for “{q}”",
      "st.scope.all": "All projects",
      "st.scope.project": "Project",
      "st.saving": "Saving…",
      "st.saved": "Saved",
      "st.saved_next_turn": "Saved — takes effect from the next turn",
      "st.not_saved": "Not saved: {detail}",
      "st.no_project": "Open a project to change its settings.",
      "st.waiting": "Reading the project’s settings…",
      "st.unchecked": "not checked",
      "st.confirm_delete": "Delete “{name}”?",
      "st.group.models": "Models",
      "st.group.agent": "Agent",
      "st.group.integrations": "Integrations",
      "st.group.project": "Project",
      "st.group.application": "Application",
      "st.page.roles": "Roles",
      "st.page.answers": "Model answers",
      "st.page.instructions": "Instructions",
      "st.page.index": "Index",
      "st.page.trust": "Trust",
      "st.prov.connected": "Connected",
      "st.prov.available": "Can be connected",
      "st.prov.test": "Check connection",
      "st.prov.checking": "Checking…",
      "st.prov.check_ok": "Answers, models: {n}",
      "st.prov.check_failed": "Does not answer: {detail}",
      "st.prov.not_saved_yet": "The address is not saved yet — press Save.",
      "st.number.missing": "Not saved: enter a number",
      "st.number.whole": "Not saved: a whole number from {min}",
      "st.number.any": "Not saved: a number from {min}",
      "st.prov.key_saved": "A key is saved — type to replace it",
      "st.prov.key_saved_hint": "A key is saved. It is not shown.",
      "st.roles.title": "Roles",
      "st.roles.to_all": "Use for all roles",
      "st.tools.fs": "Files",
      "st.tools.search": "Search and navigation",
      "st.tools.exec": "Commands",
      "st.tools.web": "Web",
      "st.tools.browser": "Browser",
      "st.tools.lsp": "Language servers",
      "st.tools.git": "Git",
      "st.tools.github": "GitHub",
      "st.tools.session": "Session",
      "st.tools.tasks": "Tasks and plan",
      "st.tools.other": "Other",
      "st.mcp.check": "Check",
      "st.mcp.env": "Variables",
      "st.mcp.env_name": "Variable name",
      "st.mcp.env_value": "Variable value",
      "st.mcp.env_add": "Add a variable",
      "st.mcp.env_lines": "{n} lines",
      "st.mcp.env_twice": "{name} is given twice. Keep one of them.",
      "st.mcp.command_quotes": "The quotes in the command are not clear. Put the whole argument in quotes: \"--root=my dir\".",
      "st.mcp.env_hint": "Values are written to .orchestra.yml as typed. For a key write ${NAME}: it is then taken from this computer’s environment variable NAME.",
      "st.mcp.env_bare": "The value of {name} will be written to .orchestra.yml as it is typed, for anyone who reads the file. Keep a key in an environment variable and write ${NAME} here.",
      "st.mcp.env_remove": "Remove",
      "st.index.graph": "Code graph",
      "st.index.no_embed_model": "No embedding model selected — pick one on the Roles page, then press Run embed.",
      "st.trust.name": "Trust in this folder",
      "st.trust.hint": "Servers the project starts, its hooks, consent settings and an address that would receive your key apply only in a trusted folder.",
      "st.trust.yes": "trusted",
      "st.trust.no": "not trusted",
      "st.trust.not_enforced": "not required",
      "st.trust.grant": "Trust this folder",
      "st.trust.revoke": "Revoke trust",
      "st.trust.revoke_sure": "Stop applying the folder’s own settings?",
      "st.page.plugins": "Plugins",
      "st.plug.search": "Search plugins",
      "st.plug.search_skills": "Search skills",
      "st.plug.add": "Add",
      "st.plug.from_list": "From the list",
      "st.plug.own": "Your own server",
      "st.plug.own_hint": "Any MCP server: a command that starts it here, or an address where it answers.",
      "st.plug.own_url": "Instead of a command, for a server that runs elsewhere.",
      "st.plug.own_missing": "Give a command or an address.",
      "st.plug.own_save_first": "A server at an address is checked once it is saved.",
      "st.plug.own_both": "Give a variable with the token or a sign-in in the browser, not both.",
      "st.plug.bearer": "Variable with the token",
      "st.plug.oauth": "Sign-in in the browser",
      "st.plug.oauth_hint": "For a server at an address that lets you in through your account. Once it is saved, you can sign in.",
      "st.plug.oauth_far": "Turn on if the server lets you in through your account. It takes the place of a token; once it is saved, you can sign in.",
      "st.plug.oauth_on": "Turn off if the server no longer wants a sign-in. What you signed in with stays on this computer.",
      "st.plug.renamed": "A second server will be saved under this name; {name} stays as it is.",
      "st.plug.renamed_far": "Headers written for it in .orchestra.yml are not taken along.",
      "st.plug.group.popular": "Popular",
      "st.plug.group.dev": "Development",
      "st.plug.group.data": "Databases",
      "st.plug.group.web": "Browser and web",
      "st.plug.group.docs": "Documents and notes",
      "st.plug.group.design": "Design",
      "st.plug.group.watch": "Monitoring",
      "st.plug.no_list": "The list of plugins could not be read. Reload the window.",
      "st.plug.add_named": "Add {name}",
      "st.plug.add_this": "Add to the project",
      "st.plug.adding": "Adding…",
      "st.plug.not_added": "Not added: {detail}",
      "st.plug.checking": "Checking…",
      "st.plug.works": "Works",
      "st.plug.unset": "Variable not set",
      "st.plug.no_tools": "The tools are shown once the server has been checked.",
      "st.plug.works_one": "Works, 1 tool",
      "st.plug.works_n": "Works, {n} tools",
      "st.plug.off": "Off",
      "st.plug.broken": "Does not start",
      "st.plug.need_login": "Sign-in needed",
      "st.plug.actions": "Actions: {name}",
      "st.plug.edit": "Edit",
      "st.plug.to_server": "Show in the list",
      "st.plug.back": "All plugins",
      "st.plug.by": "Published by {name}",
      "st.plug.home": "Home page: {host}",
      "st.plug.can": "What it can do",
      "st.plug.how": "How it works",
      "st.plug.will_run": "Will run on this computer:",
      "st.plug.talks_to": "Will connect to the address:",
      "st.plug.local_hint": "It runs with your rights, each time the project is opened.",
      "st.plug.remote_hint": "Nothing is started here. What the model passes to its tools goes to this address.",
      "st.plug.needs_node": "Needs Node.js. The first start downloads the package.",
      "st.plug.needs_uv": "Needs uv. The first start downloads the package.",
      "st.plug.asked": "At any access level of the chat you are asked about each call of its tools. Those the server marks as read-only, or you have allowed yourself, run without a question.",
      "st.plug.var": "Variable with {name}",
      "st.plug.var_ph": "NAME_OF_VARIABLE",
      "st.plug.var_usual": "Use {name}",
      "st.plug.var_hint": "The key itself stays in an environment variable of this computer; only the variable’s name is written to .orchestra.yml. Set the variable before Orchestra starts.",
      "st.plug.var_missing": "Name the variable that holds the key.",
      "st.plug.var_key": "This looks like the key itself. Give the name of the variable that holds it.",
      "st.plug.var_form": "This is not the name of a variable: it has only Latin letters, digits and _, and does not begin with a digit.",
      "st.plug.setting_hint": "Written to .orchestra.yml as it is typed.",
      "st.plug.setting_missing": "Fill this in.",
      "st.plug.sign_in": "It needs a sign-in in the browser: once it is added, a button for it appears here.",
      "st.plug.name_missing": "Give the server a name.",
      "st.plug.name_colon": "A name cannot have a colon.",
      "st.plug.name_taken": "The name {name} is taken by another server of this project.",
      "st.plug.taken_hint": "Another server of this project is called {name}; it stays as it is.",
      "st.plug.untrusted": "This folder is not trusted: its servers do not run, and none can be added.",
      "st.plug.go_trust": "Open Trust",
      "st.plug.copy": "Copy",
      "st.plug.copied": "Copied",
      "st.plug.copy_failed": "Could not copy",
      "st.plug.why.missing": "The variable {name} is not set. Set it and restart Orchestra.",
      "st.plug.why.login": "Sign in first: this server lets you in through your account.",
      "st.plug.why.typed": "On Windows one of its arguments cannot be given to {name} as it is typed: it has the name of a variable between two % signs, or a sign beside a quote. Change the command.",
      "st.plug.why.node": "Node.js is not found. Install it from nodejs.org and restart Orchestra.",
      "st.plug.why.uv": "uv is not found. Install it from docs.astral.sh/uv and restart Orchestra.",
      "st.plug.why.program": "The program {name} is not found. Install it or correct the command.",
      "st.plug.why.key": "The key was not accepted. Check the variable’s value and the key’s rights, then restart Orchestra.",
      "st.plug.why.refused": "The server did not let Orchestra in: it wants a key or a sign-in.",
      "st.plug.why.network": "There is no answer from the network. Check the connection and press Check.",
      "st.plug.why.local": "Nothing answers at {url}. Start the program that serves it and press Check.",
      "st.plug.why.slow": "It did not start in time. The first start may still be downloading the package: wait a little and press Check.",
      "st.plug.why.silent": "The server did not answer in time. Press Check to try again.",
      "st.plug.why.other": "The server did not start. This is what it said:",
      "st.plug.login.go": "Sign in",
      "st.plug.login.start": "Asking the server where to sign in…",
      "st.plug.login.wait": "Waiting for you in the browser. Come back here once you have signed in.",
      "st.plug.login.again": "Open the page again",
      "st.plug.login.cancel": "Cancel",
      "st.plug.login.failed": "Not signed in: {detail}",
      "st.plug.login.cancelled": "The sign-in was cancelled.",
      "st.plug.login.why.timeout": "nobody signed in within five minutes",
      "st.plug.login.why.no_page": "the server did not say in time where to sign in",
      "st.plug.login.why.bad_page": "the server gave no web address to sign in at",
      "st.plug.login.why.refused": "the sign-in page refused ({detail})",
      "st.plug.login.why.no_token": "the sign-in server gave no token ({detail})",
      "st.plug.login.why.again": "the server asks to sign in once more",
      "st.plug.login.why.not_asked": "the server does not ask for it: it works without a sign-in",
      "st.plug.login.why.not_saved": "the sign-in could not be stored ({detail})",
      "st.plug.login.why.no_sign_in": "no sign-in in the browser is set up for this server",
      "st.plug.login.why.no_secret": "a variable is not set where Orchestra runs ({detail})",
      "st.plug.login.why.closing": "Orchestra is closing",
      "st.plug.login.why.server": "the server could not be reached or refused ({detail})",
      "st.plug.login.or": "Or run this in the project’s folder and press Check:",
      "st.plug.reg.title": "Public registry",
      "st.plug.reg.name": "Name of a server",
      "st.plug.reg.hint": "Looks for this text in the names of servers at registry.modelcontextprotocol.io. Only the text is sent, and only when you press Search. Anybody can publish there.",
      "st.plug.reg.go": "Search",
      "st.plug.reg.busy": "Searching…",
      "st.plug.reg.none": "The registry has nothing named “{q}”.",
      "st.plug.reg.more": "These are not all: a longer name narrows them down.",
      "st.plug.reg.failed": "The search did not work: {detail}",
      "st.plug.reg.problem.offline": "The registry cannot be reached. Check the connection and search again.",
      "st.plug.reg.problem.slow": "The registry did not answer in time. Try again a little later.",
      "st.plug.reg.problem.refused": "The registry answered with an error. Try again later.",
      "st.plug.reg.problem.unreadable": "The registry’s answer could not be read.",
      "st.plug.reg.note": "From the public registry: {id} {version}. Anybody can publish there, and Orchestra has not checked it.",
      "st.plug.reg.care": "Add it only if you know who made it.",
      "st.plug.reg.optional": "It can also be given these variables: {names}. They are set in its form once it is added.",
      "st.plug.reg.blocked.package": "Orchestra cannot run it: it is neither an npm or PyPI package nor a server at an address.",
      "st.plug.reg.blocked.arguments": "It cannot be added from here: something in its command or address has to be filled in. See its page and add it as your own server.",
      "st.plug.reg.blocked.version": "It is not added from here: it does not name one exact version, so something else could run tomorrow.",
      "st.plug.reg.blocked.characters": "It is not added from here: its command has characters that a command line could read in its own way.",
      "st.plug.reg.blocked.unsafe": "It is not added from here: what it asks to run is not safe to take as it is.",

      // One search over everything, the keys, and what a chat out of sight says.
      "sr.everything": "Search everything",
      "sr.find_file": "Find a file",
      "sr.project_state": "State of the project",
      "sr.side_menu": "Side menu",
      "sr.pick_model": "Choose a model",
      "sr.other_theme": "Switch between light and dark",
      "sr.found": "What was found",
      "sr.ask": "Chat, file, function or action",
      "sr.ask.chats": "Chat name or words from it",
      "sr.ask.files": "File name or path",
      "sr.ask.funcs": "Part of a function's name",
      "sr.ask.actions": "What to do",
      "sr.group.chats": "Chats",
      "sr.group.files": "Files",
      "sr.group.funcs": "Functions",
      "sr.group.actions": "Actions",
      "sr.all_again": "Search everywhere",
      "sr.only_in": "only in “{name}”",
      "sr.closed_names": "in closed projects, names only",
      "sr.text_busy": "Searching the text of the chats…",
      "sr.text_failed": "The text of the chats could not be searched: {names}.",
      "sr.files_busy": "Reading the list of files…",
      "sr.files_failed": "The list of files could not be read: {reason}",
      "sr.files_capped": "Only the first 25,000 files were searched.",
      "sr.no_map": "There is no map of the code yet. Open the Map and it will be made.",
      "sr.more": "More",
      "sr.first": "Showing the first {n}. Type more to narrow it down.",
      "sr.nothing": "Nothing found for “{q}”",
      "sr.nothing_yet": "Nothing here yet",
      "sr.shown": "In the list: {n}.",
      "keys.none": "No shortcut was pressed.",
      "keys.clash": "{keys} is taken: “{name}”. Pick another.",
      "keys.editing": "{keys} is needed for editing text and moving around.",
      "keys.system": "{keys} belongs to the system.",
      "keys.browser": "{keys} belongs to the browser and does not reach the page.",
      "keys.bare": "Add {ctrl} or {alt}: a plain key is for typing.",
      "nt.permission": "Needs your permission",
      "nt.question": "Has a question for you",
      "nt.plan": "The plan waits for your decision",
      "nt.edits": "Edits wait for your decision",
      "nt.done": "The turn is over",
      "nt.failed": "The turn was cut short",
      "nt.many_ask": "Chats that want you: {n}",
      "nt.many": "Chats that are done: {n}",
      "nt.many_failed": "Chats that were cut short: {n}",
      "nt.close": "Dismiss",

      // The settings of the application itself: general, notices, shortcuts, where a
      // new chat starts, the archive.
      "sr.question": "Go to the question",
      "gen.title": "General",
      "gen.start": "When a project opens",
      "gen.start_hint": "Which chat is shown first. A chat opened by its link or picked in the menu is shown all the same.",
      "gen.start.new": "New chat",
      "gen.start.last": "Last chat",
      "gen.field": "Message field",
      "gen.send": "Key that sends a message",
      "gen.send_hint": "{keys} starts a new line.",
      "gen.not_kept": "the app could not keep the setting, the previous one still holds.",
      "gen.refused": "this cannot be done here.",
      "ntf.title": "Notices",
      "ntf.when": "When to tell",
      "ntf.when_hint": "Only of a chat you are not looking at.",
      "ntf.ask": "Your answer is needed",
      "ntf.ask_hint": "A permission, a question, a plan or finished edits.",
      "ntf.done": "The turn is over",
      "ntf.done_hint": "Finished, or cut short by an error.",
      "ntf.out": "Outside the window",
      "ntf.system": "System notices",
      "ntf.system_app": "While another window is in front.",
      "ntf.system_browser": "While another window is in front. The browser will ask for your permission.",
      "ntf.none": "Notices cannot be shown outside the window here.",
      "ntf.refused": "The browser refuses notices for this address. Open the site settings beside the address, allow notifications, then turn this on again.",
      "ntf.unanswered": "the browser got no answer. Turn it on again to be asked once more.",
      "kbd.title": "Shortcuts",
      "kbd.hint": "Press a shortcut to change it, then press the new keys. Esc leaves it as it was.",
      "kbd.group.chat": "Chat",
      "kbd.group.project": "Project",
      "kbd.group.window": "Window",
      "kbd.send": "Send the message",
      "kbd.line": "New line in the message",
      "kbd.in_general": "Change in General",
      "kbd.press": "Press the keys",
      "kbd.unset": "Not set",
      "kbd.change": "{name}: {keys}. Change",
      "kbd.clear": "Remove the shortcut: {name}",
      "kbd.reset": "Usual shortcut: {name}",
      "kbd.reset_all": "Restore all",
      "kbd.reset_all_hint": "The shortcuts as they were before you changed them.",
      "kbd.reset_all_sure": "Drop your own shortcuts?",
      "dfl.title": "Default access",
      "dfl.level": "What the agent does without you in a new chat",
      "dfl.menu": "As in the access menu",
      "dfl.menu_hint": "The level last chosen under the message field.",
      "dfl.full_sure": "Start every new chat with full access? The agent will delete and overwrite files, install programs and use the network without asking you first.",
      "dfl.about": "What it applies to",
      "dfl.new_only": "Only chats started from now on. A chat that already exists, open or closed, stays as it is.",
      "dfl.in_chat": "The level can be changed under the message field, for that chat only.",
      "dfl.trust": "In a folder you have not trusted, a new chat always starts with “Ask”.",
      "dfl.trust_now": "The folder of “{name}” is not trusted, so its new chats start with “Ask”.",
      "dfl.restart": "Once the window is closed its chats go back to “Ask”.",
      "arc.title": "Archived chats",
      "arc.find": "Find in the archive",
      "arc.hint": "Put away from the menu and kept in their projects.",
      "arc.none": "The archive is empty. A chat gets here from its menu: “Archive”.",
      "arc.reading": "Reading the chats…",
      "arc.failed": "The chats could not be read: {reason}",
      "arc.missing": "the project’s folder is not there.",
      "arc.partial": "Not all chats have been read.",
      "arc.retry": "Try again",
      "arc.rest": "Read the rest",
      "arc.open": "Open to read: {title}",
      "arc.back": "Return",
      "arc.back_of": "Return to the project: {title}",
      "arc.opening": "Working…",
      "arc.returned": "“{title}” is back in “{project}”.",
      "arc.delete_of": "Delete for good: {title}",
      "arc.sure": "Delete for good? This cannot be undone.",
      "arc.sure_working": "Its work will be stopped and the chat deleted for good. Delete?",
      "arc.deleted": "“{title}” is deleted.",
    },
    ru: {
      "mode.group.core": "Основные",
      "mode.group.more": "Ещё",

      "mode.menu": "Как работает агент",
      "mp.roles_hint": "Какая модель что делает в режиме «Оркестр»",
      "access.browser.look": "Смотреть страницы",
      "mode.name.build": "Код",
      "mode.name.plan": "План",
      "mode.name.explore": "Изучение",
      "mode.name.ask": "Вопрос",
      "mode.name.debug": "Отладка",
      "mode.name.architecture": "Архитектура",
      "mode.name.agent": "Агент",
      "mode.name.orchestra": "Оркестр",
      "mode.about.agent": "Сам выбирает, как решать задачу",
      "mode.about.orchestra": "Главный раздаёт работу помощникам",
      "mode.about.plan": "Сначала план, код после вашего согласия",
      "mode.about.ask": "Отвечает и ничего не меняет",
      "mode.about.debug": "Ищет причину ошибки",
      "mode.about.architecture": "Описывает устройство до кода",
      "mode.about.build": "Сразу пишет код",
      "mode.about.explore": "Изучает проект и ничего не меняет",
      "access.ask.label": "Спрашивать",
      "access.auto.label": "Почти всё сам",
      "access.full.label": "Полный доступ",
      "access.renamed":
        "Раньше «Полный доступ» означал «всё без вопросов». Теперь уровней три, и ваш выбор стал уровнем «Почти всё сам»: агент спросит об удалении, установке, сети и отправке. «Полный доступ» есть в меню доступа под полем ввода.",
      "access.menu_title": "Что агент делает без вас",
      "access.confirm.title": "Включить полный доступ?",
      "access.confirm.body": "Агент будет выполнять команды и сохранять правки в этом чате, не спрашивая, в том числе удалять и перезаписывать файлы, устанавливать программы и ходить в сеть. Перед отправкой наружу он всё равно спросит.",
      "access.confirm.taint": "Спросит и перед командой, если в этом ходе прочитан чужой текст: веб-страница, issue, ответ внешнего инструмента.",
      "access.confirm.yes": "Включить",
      "access.confirm.no": "Не включать",
      "access.held.full": "Текущий ход закончится с полным доступом.",
      "access.held.auto": "Текущий ход закончится на уровне «Почти всё сам».",
      "access.held.label.full": "Пока полный доступ",
      "access.held.label.auto": "Пока почти всё сам",
      "access.held.full.chat": "Чат «{chat}» закончит ход с полным доступом.",
      "access.held.auto.chat": "Чат «{chat}» закончит ход на уровне «Почти всё сам».",
      "access.held.browser": "Текущий ход закончится с прежним доступом к браузеру.",
      "access.held.browser.chat": "Чат «{chat}» закончит ход с прежним доступом к браузеру.",
      "access.held.go": "Открыть чат",
      "mp.no_address": "нужен адрес",
      "mp.lost": "Нет связи с проектом.",
      "mp.unread": "Не удалось прочитать список провайдеров.",
      "mp.pin_failed": "Не удалось закрепить модель: настройки не ответили.",
      "ctx.part.system": "Инструкции агента",
      "ctx.part.tools": "Описания инструментов",
      "ctx.part.project_doc": "Инструкции проекта",
      "ctx.part.memory": "Память",
      "ctx.part.rules": "Память и правила",
      "ctx.part.skills": "Навыки",
      "ctx.part.agents": "Агенты",
      "ctx.part.files": "Прочитанные файлы",
      "ctx.part.commands": "Вывод команд и поиска",
      "ctx.part.web": "Веб-страницы",
      "ctx.part.summary": "Пересказ начала переписки",
      "ctx.part.messages": "Сообщения и ответы",
      "ctx.part.conversation": "Диалог",
      "ctx.part.other": "Прочее",
      "ctx.pct_full": "Занято {n}%",
      "ctx.used_of": "{used} из {limit} токенов",
      "ctx.up_to": "До {limit} токенов",
      "ctx.menu_title": "Чем занят контекст",
      "ctx.of": "{used} из {limit}",
      "ctx.free": "Свободно токенов: {n}.",
      "ctx.no_window": "Сколько вмещает эта модель, неизвестно.",
      "ctx.is_estimate": "Это оценка: провайдер ещё не прислал точное число.",
      "ctx.is_measured": "Общее число прислал провайдер, доли частей — оценка.",
      "ctx.empty": "Подсчёта пока нет: он появится, когда модель поработает в этом чате.",
      "ctx.compact": "Сжать",
      "ctx.compacting": "Сжимаю…",
      "ctx.compact_hint": "Заменит начало переписки кратким пересказом",
      "ctx.compact_busy": "Можно будет, когда закончится ход",
      "ctx.compact_empty": "Пока нечего сжимать",
      "mp.search": "Модель или провайдер",
      "mp.recent": "Недавние",
      "mp.pinned": "Закреплённые",
      "mp.local": "На этом компьютере",
      "mp.lan": "На другом компьютере",
      "mp.cloud": "В облаке",
      "mp.off": "Не подключены",
      "mp.connect": "Подключить",
      "mp.no_key": "нужен ключ",
      "mp.unnamed": "Сервер модели",
      "mp.more": "Можно подключить ещё: {names}",
      "mp.why.http": "ошибка {code}",
      "mp.why.offline": "не отвечает",
      "mp.why.refused": "не отдаёт список моделей",
      "mp.kept": "{name}: {reason}. Показаны последние известные модели.",
      "mp.trouble": "{name}: {reason}.",
      "mp.none_at": "{name}: моделей нет.",
      "mp.retry": "Проверить снова",
      "mp.checking": "Проверяю…",
      "mp.gone": "больше не предлагается",
      "mp.pin": "Закрепить {model}",
      "mp.unpin": "Открепить {model}",
      "mp.window": "Вмещает до {n} токенов",
      "mp.saved": "Выбор сохранится для этого проекта.",
      "mp.this_chat": "Выбор действует для этого чата.",
      "mp.for_project": "Сделать моделью проекта",
      "mp.follow_project": "Вернуть модель проекта",
      "reasoning.head": "Рассуждение",
      "reasoning.project": "Авто",
      "reasoning.project_hint": "Как задано в проекте или как решит сама модель",
      "reasoning.low": "Низкое",
      "reasoning.medium": "Среднее",
      "reasoning.high": "Высокое",
      "reasoning.max": "Максимум",
      "reasoning.none": "{model} отвечает без отдельного рассуждения",
      "turn.model_starting": "Запускаю {model}…",
      "notice.provider_silent": "{from} не отвечает: вместо него отвечает {to}.",
      "notice.provider_untrusted": "Провайдера {from} не спрашивали: его выбрал или настроил только сам проект, а проекту ещё не доверяют. Текст чата туда не ушёл.",
      "refuse.trust": "Адрес {name} есть только в файлах проекта, а проекту ещё не доверяют.",
      "refuse.fallback": "{name} не отвечает. Запасного провайдера, {spare}, назвал только сам проект, а ему ещё не доверяют.",
      "refuse.moved": "Проект сменил адрес {name}. Если новому адресу можно верить, выберите модель ещё раз.",
      "refuse.no_model": "Для {name} не выбрана модель.",
      "refuse.provider": "Сейчас {name} использовать нельзя.",
      "refuse.not_sent": "Сообщение не отправлено.",
      "refuse.now_trusted": "Теперь проекту доверяют.",
      "refuse.trust_more": "С доверием заработают и другие настройки проекта: {keys}",
      "refuse.trust_all": "С доверием заработают и другие настройки проекта: программы, которые он запускает, адреса, ключи.",
      "refuse.back": "Вернуть в поле",
      "refuse.choose": "Выбрать модель",
      "refuse.send": "Отправить",
      "refuse.continue": "Продолжить",
      "refuse.compact": "Сжать",
      "refuse.trust_and_send": "Доверять проекту и отправить",
      "refuse.trust_and_continue": "Доверять проекту и продолжить",
      "refuse.trust_and_compact": "Доверять проекту и сжать",
      "refuse.trusting": "Минуту…",
      "refuse.trust_only": "Доверять проекту",
      "refuse.trust_failed": "Ядро не приняло доверие. Причину откроет «Подробнее».",
      "refuse.trust_busy": "Доверия проекту ещё нет: сейчас идёт ход. Попробуйте снова, когда он закончится.",
      "refuse.trust_changed": "Настройки проекта изменились, доверия ему ещё нет. Посмотрите, что заработает с доверием теперь.",
      "refuse.trust_unread": "Доверия проекту ещё нет: не удалось прочитать, что с ним заработает. Попробуйте ещё раз.",
      "mp.busy": "Текущий ход закончит прежняя модель.",
      "mp.providers": "Провайдеры",
      "mp.roles": "Модели по ролям",
      "mp.main": "Основная модель",

      "access.section": "Доступ",
      "access.ask.hint": "Спросит перед каждой командой, правки ждут вас",
      "access.auto.hint": "Правки сохраняет сам. Спросит об удалении, установке, сети и отправке",
      "access.full.hint": "Спросит только перед отправкой наружу и после чтения чужого текста",
      "access.note": "«Спрашивать»: правки ждут вашей проверки. На других уровнях они сразу сохраняются на диск.",
      "access.tools.section": "Инструменты",
      "access.browser.label": "Браузер",
      "access.browser.hint":
        "Видит страницу в вашей вкладке «Браузер», с вашей сессией, а без неё открывает свою. Не действует при тщательности «Быстро».",
      "access.browser.on": "{hint} · браузер включён",
      "access.browser.drive.label": "Управлять страницей",
      "access.browser.drive.hint":
        "Нажимает, вводит текст и открывает другие адреса. Вкладка «Браузер» показывает, когда это происходит.",
      "access.browser.eval.label": "Выполнять JavaScript",
      "access.browser.eval.hint":
        "Запускает на странице свой код, с вашей сессией. Это сильнее всего перечисленного выше.",

      "turn.working": "Работаю…",
      "turn.running_tools": "Выполняю инструменты…",
      "turn.queued": " · {n} в очереди",
      "turn.tasks_done": "✓ Задачи выполнены",

      "tool.name.read": "Чтение",
      "tool.name.ls": "Список",
      "tool.name.write": "Запись",
      "tool.name.edit": "Правка",
      "tool.name.grep": "Поиск",
      "tool.name.glob": "Поиск файлов",
      "tool.name.symbols": "Символы",
      "tool.name.explore": "Обзор кода",
      "tool.name.semantic_search": "Поиск по смыслу",
      "tool.name.repo_map": "Карта проекта",
      "tool.name.project_check": "Проверка проекта",
      "tool.name.bash": "Команда",
      "tool.name.bash.output": "Вывод команды",
      "tool.name.bash.kill": "Остановка команды",
      "tool.name.fs.delete": "Удаление",
      "tool.name.fs.rename": "Переименование",
      "tool.name.diff.preview": "Просмотр правки",
      "tool.name.ast_rename": "Переименование символа",
      "tool.name.task": "Задача",
      "tool.name.task_spawn": "Задача",
      "tool.name.task_wait": "Ожидание задач",
      "tool.name.task_cancel": "Отмена задачи",
      "tool.name.task_result": "Итог задачи",
      "tool.name.task_board": "Доска задач",
      "tool.name.send_message": "Сообщение агенту",
      "tool.name.agent_post": "Заметка агенту",
      "tool.name.contract_freeze": "Фиксация контракта",
      "tool.name.todowrite": "Список дел",
      "tool.name.todoread": "Чтение списка дел",
      "tool.name.memory_write": "Запись в память",
      "tool.name.memory_read": "Чтение памяти",
      "tool.name.memory_search": "Поиск в памяти",
      "tool.name.lesson_promote": "Сохранение урока",
      "tool.name.playbook_promote": "Сохранение сценария",
      "tool.name.update_working_state": "Рабочие заметки",
      "tool.name.question": "Вопрос",
      "tool.name.skill_invoke": "Навык",
      "tool.name.plan_exit": "Завершение плана",
      "ask.agreed": "вы согласились",
      "ask.declined": "вы отказались",
      "tool.name.plan_enter": "Начало плана",
      "tool.name.mode_switch": "Смена режима",
      "tool.name.runtime_query": "Трассы запуска",
      "tool.name.webfetch": "Веб-страница",
      "tool.name.websearch": "Поиск в сети",
      "tool.name.git.status": "Состояние git",
      "tool.name.git.log": "История git",
      "tool.name.git.diff": "Изменения git",
      "tool.name.git.commit": "Коммит",
      "tool.name.git.branch": "Ветка git",
      "tool.name.git.checkout": "Переключение ветки",
      "tool.name.git.push": "Отправка git",
      "tool.name.git.worktree.add": "Новое рабочее дерево",
      "tool.name.git.worktree.list": "Рабочие деревья",
      "tool.name.git.worktree.prune": "Чистка рабочих деревьев",
      "tool.name.git.worktree.remove": "Удаление рабочего дерева",
      "tool.name.gh.pr.list": "Запросы на слияние",
      "tool.name.gh.pr.view": "Запрос на слияние",
      "tool.name.gh.pr.create": "Новый запрос на слияние",
      "tool.name.gh.issue.list": "Задачи GitHub",
      "tool.name.gh.issue.view": "Задача GitHub",
      "tool.name.lsp.definition": "Определение",
      "tool.name.lsp.references": "Ссылки",
      "tool.name.lsp.hover": "О символе",
      "tool.name.lsp.diagnostics": "Диагностика",
      "tool.name.lsp.rename": "Переименование символа",
      "tool.name.browser.navigate": "Открытие страницы",
      "tool.name.browser.snapshot": "Снимок страницы",
      "tool.name.browser.screenshot": "Снимок экрана",
      "tool.name.browser.click": "Щелчок",
      "tool.name.browser.type": "Ввод текста",
      "tool.name.browser.fill": "Заполнение поля",
      "tool.name.browser.select": "Выбор из списка",
      "tool.name.browser.wait": "Ожидание страницы",
      "tool.name.browser.eval": "Код на странице",
      "tool.name.browser.close": "Закрытие браузера",
      "tool.failed": "ошибка",
      "tool.refused": "вы запретили",
      "tool.skipped": "пропущено",
      "tool.stopped": "остановлено",
      "question.words_kept": "Вопрос снят. Ваш начатый ответ — в поле сообщения.",
      "tool.body.stopped": "Вызов остановлен, результата нет",
      "time.ms": "{n} мс",
      "todos.none": "список пуст",
      "todos.count.one": "{n} дело",
      "todos.count.few": "{n} дела",
      "todos.count.many": "{n} дел",
      "todos.count.other": "{n} дела",
      "todos.done": "сделано {n}",
      "tool.cmd.code": "код {n}",
      "tool.cmd.truncated": "вывод обрезан",
      "tool.cmd.empty": "Команда ничего не вывела",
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
      "diff.keep": "Применить",
      "diff.drop": "Отклонить",
      "diff.keep_title": "Применить только этот файл (a)",
      "diff.drop_title": "Отклонить только этот файл (x)",

      "conn.connecting": "Подключаюсь…",
      "conn.reconnecting": "Переподключаюсь…",
      "conn.reconnecting_n": "Переподключаюсь… ({n})",
      "conn.lost": "связь с ядром потеряна — перезагрузите страницу, чтобы попробовать снова",
      "conn.last_unopened": "Последний чат открыть не удалось, это новый: {detail}",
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
      "studio.apply": "Готово",
      "studio.other": "Другие настройки",
      "studio.monitor": "Терминал",
      "studio.fileSearch": "Поиск по файлам",
      "studio.tabs": "Открытые вкладки",
      "desk.quality": "Качество проекта",
      "desk.restart": "Перезапустить оболочку",
      "desk.rights": "с вашими правами",
      "panel.aria": "Панель справа",
      "panel.tabs_aria": "Вкладки панели",
      "panel.changes": "Изменения",
      "panel.map": "Карта",
      "panel.terminal": "Терминал",
      "panel.log": "Журнал",
      "panel.agents": "Помощники",
      "panel.add": "Открыть вкладку",
      "panel.close_tab": "Закрыть вкладку: {name}",
      "panel.width": "Ширина панели справа",
      "panel.fold": "Скрыть панель",
      "panel.show": "Показать панель",
      "panel.max": "Развернуть поверх чата",
      "panel.unmax": "Вернуть обычную ширину",
      "panel.failed": "Не удалось открыть вкладку.",
      "panel.retry": "Попробовать снова",
      "panel.agent_opened": "агент открыл страницу",
      "desk.start": "Запустить терминал",
      "desk.start_note": "Терминал не запущен.",
      "desk.ended": "Сеанс завершён. Нажмите «Перезапустить оболочку».",
      "desk.offline": "Нет подключения. Запустите Orchestra с параметрами web --terminal.",
      "desk.closeTab": "Закрыть вкладку",
      "desk.working": "Рабочая папка",
      "desk.staged": "В индексе",
      "desk.untracked": "Новые файлы",
      "desk.truncated": "Показана часть изменений",
      "desk.trace": "Открыть журнал",
      "chrome.all_sessions": "Все чаты",
      "chrome.settings": "Настройки",
      "chrome.sessions_aria": "Чаты",
      "chrome.view_aria": "Вид",
      "chrome.view_chat": "Чат",
      "chrome.view_trajectory": "Траектория",
      "chrome.subagents": "Помощники",
      "subagents.running": "работают: {n}",
      "subagents.done": "готово: {n}",
      "subagents.failed": "с ошибкой: {n}",
      "subagents.unfinished": "не закончили: {n}",
      "subagents.learning": "Помощник предлагает сохранить то, что узнал ({hints}). Решает Lead.",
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
      "subagents.sec.spend_all": "Расход помощников",
      "subagents.sec.waiting": "Ждёт",
      "subagents.sec.messages": "Переписка ({n})",
      "subagents.tok.in": "вход",
      "subagents.tok.out": "выход",
      "subagents.tok.short": "{n} ток.",
      "subagents.waiting": "ждут: {n}",
      "subagents.waits_for": "ждёт: {who}",
      "subagents.wait.depends": "Начнёт, когда будет готово то, на что он опирается.",
      "subagents.wait.files": "Меняют одни и те же файлы, поэтому работают по очереди.",
      "subagents.wait.slot": "Уже работает столько помощников, сколько разрешено в настройках.",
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
      "subagents.fact.agents": "Помощники",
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
      "role.agent": "Помощник",
      "role.agent.desc": "задача, которую выдал оркестратор",
      "subagents.status.running": "работает",
      "subagents.status.waiting": "ждёт",
      "subagents.status.done": "готово",
      "subagents.status.error": "ошибка",
      "subagents.status.incomplete": "не закончил",
      "subagents.status.stopped": "остановлен",
      "subagents.stopped.one": "{n} остановлен",
      "subagents.stopped.few": "{n} остановлены",
      "subagents.stopped.many": "{n} остановлены",
      "subagents.stopped.other": "{n} остановлены",
      "subagents.lead_desc": "говорит с вами и раздаёт работу",
      "subagents.count.one": "{n} помощник",
      "subagents.count.few": "{n} помощника",
      "subagents.count.many": "{n} помощников",
      "subagents.count.other": "{n} помощника",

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
      "browser.empty": "Страница не открыта",
      "browser.empty_hint": "Введите адрес запущенного сайта. Модель увидит ту же страницу, что и вы.",
      "browser.forward": "Вперёд",
      "browser.reload": "Обновить",
      "browser.pick": "Выбрать элемент на странице",
      "browser.url_hint": "Адрес или поиск",
      "browser.links": "Сохранённые ссылки",
      "browser.suggest_search": "{engine}: {q}",
      "browser.links_empty": "Пока ничего не сохранено",
      "browser.link_save": "Сохранить эту страницу",
      "browser.link_saved": "Сохранено",
      "browser.link_unkept": "Этот адрес сохранить нельзя",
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
      "browser.zoom_in": "Крупнее",
      "browser.zoom_out": "Мельче",
      "browser.engine": "Искать через",
      "browser.app": "Внешний браузер",
      "browser.app_default": "Браузер системы",
      "browser.clear_cookies": "Очистить cookie",
      "browser.clear_cache": "Очистить кеш",
      "browser.clear_site": "Очистить данные сайта",
      "browser.cleared": "Очищено",
      "browser.picking": "Кликните элемент в панели браузера. Escape отменяет.",
      "browser.picked": "Взят {tag} со страницы {url} — вложен как {name}",

      // The browser's settings page
      "brs.title": "Браузер",
      "brs.not_started": "Браузер не принял настройки, поэтому очистка, загрузки и Global Privacy Control не показаны: {detail}",
      "brs.agent": "Агент может пользоваться браузером",
      "brs.agent_hint": "В новом чате и в только что открытом окне агенту сразу разрешено смотреть страницы встроенного браузера. Действия на странице и выполнение кода разрешаются отдельно, в меню доступа чата.",
      "brs.main": "Основные",
      "brs.open": "Где открываются ссылки",
      "brs.open_hint": "Ссылки из чатов и настроек",
      "brs.local": "Где открываются локальные адреса",
      "brs.local_hint": "localhost, 127.0.0.1 и ::1 — сайты, запущенные на этом компьютере",
      "brs.place.panel": "Встроенный браузер",
      "brs.place.system": "Браузер системы",
      "brs.place.gone": "{name} (не установлен)",
      "brs.engine": "Поисковая система",
      "brs.engine_hint": "Ищет то, что введено в адресной строке и не похоже на адрес",
      "brs.full": "Показывать полный адрес",
      "brs.full_hint": "Если выключить, в строке видны сайт и начало пути, а весь адрес — по щелчку. http:// видно всегда.",
      "brs.gpc": "Global Privacy Control",
      "brs.gpc_hint": "Просит сайты не продавать и не передавать ваши данные. Выполнять просьбу или нет, решает сайт. Действует для страниц, открытых после включения; соединения WebSocket и фоновые скрипты могут идти без неё.",
      "brs.data": "Данные",
      "brs.clear": "Данные браузера",
      "brs.clear_hint": "То, что встроенный браузер сохранил на этом компьютере. Настройки приложения и другие браузеры не затрагиваются.",
      "brs.clear.open": "Очистить…",
      "brs.clear.what": "Что очистить",
      "brs.clear.since": "За какое время",
      "brs.clear.go": "Очистить",
      "brs.clear.sure": "Очистить: {what} ({since})?",
      "brs.clear.signins": "Вы выйдете из аккаунтов на сайтах.",
      "brs.clearing": "Очищаю…",
      "brs.cleared": "Очищено",
      "brs.not_cleared": "Не удалось очистить: {detail}",
      "brs.kind.history": "История просмотра",
      "brs.kind.history_hint": "Открытые страницы и подсказки из них в адресной строке",
      "brs.kind.site": "Cookie и данные сайтов",
      "brs.kind.site_hint": "Входы на сайтах будут потеряны",
      "brs.kind.cache": "Файлы в кеше",
      "brs.kind.cache_hint": "В первый раз страницы могут загружаться медленнее",
      "brs.kind.downloads": "Список загрузок",
      "brs.kind.downloads_hint": "Сами файлы останутся",
      "brs.back.1": "За последний час",
      "brs.back.24": "За последние 24 часа",
      "brs.back.168": "За последние 7 дней",
      "brs.back.720": "За последние 30 дней",
      "brs.back.0": "За всё время",
      "brs.history": "История просмотра",
      "brs.history_hint": "Последние страницы, открытые во встроенном браузере",
      "brs.history.show": "Показать",
      "brs.history.hide": "Скрыть",
      "brs.history.find": "Поиск в истории",
      "brs.history.none": "Страниц пока нет",
      "brs.history.forget": "Убрать {url} из истории",
      "brs.history.clear": "Очистить историю",
      "brs.history.sure": "Очистить всю историю?",
      "brs.downloads": "Загрузки",
      "brs.folder": "Папка для загрузок",
      "brs.folder.system": "Системная папка загрузок",
      "brs.folder.change": "Изменить",
      "brs.folder.reset": "Вернуть системную",
      "brs.folder.bad": "Эту папку использовать нельзя, файлы сохраняются в системную. {detail}",
      "brs.ask": "Спрашивать, куда сохранить каждый файл",
      "brs.ask_hint": "Скачанные файлы никогда не открываются сами",
      "brs.away": "Встроенный браузер есть только в приложении Orchestra. Эта страница открыта в обычном браузере, поэтому следующее настраивается в приложении:",
      "brs.unread": "Не удалось прочитать историю, поэтому ничего не изменено. Повторите попытку.",
      "brs.refused": "Здесь это настроить нельзя",

      "composer.send": "Отправить",
      "composer.orchestra_title": "Роли и уровни Orchestra",
      "cost.aria": "Расходы и баланс",
      "cost.title": "Расходы",
      "cost.note": "Стоимость по данным провайдера · учёт расхода OpenRouter",
      "ctx.aria": "Заполнение контекста",
      "ctx.title": "Контекст",
      "ctx.note": "Оценка по последнему шагу модели · за ход диалог растёт",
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
      "feed.read.one": "прочитал {n} файл",
      "feed.read.few": "прочитал {n} файла",
      "feed.read.many": "прочитал {n} файлов",
      "feed.read.other": "прочитал {n} файла",
      "feed.changed.one": "изменил {n}",
      "feed.changed.few": "изменил {n}",
      "feed.changed.many": "изменил {n}",
      "feed.changed.other": "изменил {n}",
      "feed.changed_files.one": "изменил {n} файл",
      "feed.changed_files.few": "изменил {n} файла",
      "feed.changed_files.many": "изменил {n} файлов",
      "feed.changed_files.other": "изменил {n} файла",
      "feed.deleted.one": "удалил {n} файл",
      "feed.deleted.few": "удалил {n} файла",
      "feed.deleted.many": "удалил {n} файлов",
      "feed.deleted.other": "удалил {n} файла",
      "feed.run.one": "выполнил {n} команду",
      "feed.run.few": "выполнил {n} команды",
      "feed.run.many": "выполнил {n} команд",
      "feed.run.other": "выполнил {n} команды",
      "feed.search.one": "искал {n} раз",
      "feed.search.few": "искал {n} раза",
      "feed.search.many": "искал {n} раз",
      "feed.search.other": "искал {n} раза",
      "feed.helpers.one": "запустил {n} помощника",
      "feed.helpers.few": "запустил {n} помощников",
      "feed.helpers.many": "запустил {n} помощников",
      "feed.helpers.other": "запустил {n} помощников",
      "feed.more.one": "ещё {n} действие",
      "feed.more.few": "ещё {n} действия",
      "feed.more.many": "ещё {n} действий",
      "feed.more.other": "ещё {n} действия",
      "feed.actions.one": "{n} действие",
      "feed.actions.few": "{n} действия",
      "feed.actions.many": "{n} действий",
      "feed.actions.other": "{n} действия",
      "feed.failed.one": "{n} не удалась",
      "feed.failed.few": "{n} не удались",
      "feed.failed.many": "{n} не удались",
      "feed.failed.other": "{n} не удались",
      "feed.skipped.one": "{n} не выполнена",
      "feed.skipped.few": "{n} не выполнены",
      "feed.skipped.many": "{n} не выполнены",
      "feed.skipped.other": "{n} не выполнены",
      "feed.stopped.other": "остановлено: {n}",
      "feed.latest": "К последнему",
      "tool.running": "выполняется",
      "tool.waits": "ждёт разрешения",
      "tool.waits_answer": "ждёт ответа",
      "think.label": "Мысли",
      "diff.no_changes": "Изменений в строках нет",
      "diff.unavailable": "Показать изменения не удалось",

      "perm.install_lsp": "Установить языковой сервер?",
      "perm.allow_tool": "Разрешить {tool}?",
      "perm.tool": "инструмент",
      "perm.install_extra": "Установить языковой сервер для этого проекта или пропустить.",
      "perm.taint_extra":
        "Спрашиваем даже при полном доступе: в этом ходе прочитан чужой текст (веб-страница, issue, ответ инструмента), и действие могло прийти из него. Разрешайте, только если вам самим это нужно.",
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

      "effort.head": "Тщательность",
      "effort.options": "Параметры",
      "effort.low": "Быстро",
      "effort.medium": "Обычно",
      "effort.high": "Тщательно",
      "orch.role.planner": "Оркестратор",
      "orch.role.lead": "Руководители направлений",
      "orch.role.complex": "Исполнитель · сложные",
      "orch.role.focused": "Исполнитель · обычные",
      "orch.role.micro": "Исполнитель · мелочь",
      "orch.role.embed": "Эмбеддинги",
      "model.no_providers": "Провайдеров нет — откройте настройки",
      "model.not_selected": "Модель не выбрана",
      "model.pick_hint": "Выберите модель у одного из провайдеров",
      "model.reading": "Загружаю…",
      "model.reading_hint": "Модель этого чата ещё не прочитана",
      "model.failed": "Модель неизвестна",
      "model.failed_hint": "Чат не удалось прочитать, поэтому его модель неизвестна. Скоро спрошу ещё раз.",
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
      "stage.aria": "Что происходит в чате",
      "stage.plan": "План",
      "stage.work": "Работа",
      "stage.edits": "Правки",
      "stage.allow_command": "Разрешить команду?",
      "stage.what_runs": "Что будет выполнено",
      "stage.helper_asks": "Спрашивает помощник: {name}",
      "stage.key_title": "Перейти к вопросу",
      "stage.key_hint": "Перейти к нему: {keys}.",
      "stage.more_wait": "ещё ждут: {n}",
      "stage.x_of_y": "{x} из {y}",
      "stage.answer": "Ответить",
      "stage.own_answer": "Свой ответ",
      "stage.your_answer": "Ваш ответ",
      "stage.plan_ready": "План готов.",
      "stage.plan_note": "Агент начнёт менять файлы только после вашего слова.",
      "stage.mend": "Поправить",
      "stage.start": "Начать",
      "stage.plan_what": "Что изменить в плане",
      "stage.show_steps": "Показать дела",
      "stage.hide_steps": "Скрыть дела",
      "stage.step.done": "сделано",
      "stage.step.now": "сейчас",
      "stage.step.next": "впереди",
      "stage.helpers.one": "{n} помощник",
      "stage.helpers.few": "{n} помощника",
      "stage.helpers.many": "{n} помощников",
      "stage.helpers.other": "{n} помощника",
      "stage.seconds": "{n} с",
      "stage.minutes": "{m} мин {s} с",
      "stage.say_work": "Агент работает.",
      "stage.say_edits": "Правки ждут вашего решения.",
      "stage.details": "Подробнее",
      "stage.continue": "Продолжить",
      "stage.to_edits": "К правкам",
      "stage.goes_on_from": "Продолжит с последнего законченного шага.",
      "stage.try_again": "Сейчас продолжить не вышло. Попробуйте ещё раз.",
      "stage.write_to_go_on": "Чтобы идти дальше, отправьте сообщение.",
      "stage.wait_other": "Сейчас работает другой чат. Этот можно продолжить после него.",
      "stage.halt.interrupted": "Ход прервался: Orchestra закрылась раньше, чем он закончился.",
      "stage.halt.other": "Ход прервался.",
      "stage.halt.no_resume": "Этот ход продолжить нельзя.",
      "stage.halt.unreadable": "Модель раз за разом возвращала ответ, который не разобрать.",
      "stage.halt.key": "Провайдер не принял ключ.",
      "stage.halt.balance": "На счёте у провайдера кончились средства.",
      "stage.halt.limit": "Провайдер просит подождать: слишком много запросов.",
      "stage.halt.window": "Разговор больше не помещается в окно модели.",
      "stage.halt.timeout": "Модель слишком долго не отвечала.",
      "stage.halt.no_server": "Нет связи с сервером модели.",
      "stage.changed.one": "Изменён {n} файл",
      "stage.changed.few": "Изменено {n} файла",
      "stage.changed.many": "Изменено {n} файлов",
      "stage.changed.other": "Изменено {n} файла",
      "stage.commit": "Коммит",
      "commit.message": "Сообщение коммита",
      "commit.later": "Позже",
      "commit.do": "Закоммитить",
      "commit.running": "Делаю коммит…",
      "commit.hooks": "Проверки репозитория могут занять время.",
      "commit.stop": "Остановить",
      "commit.stopping": "Останавливаю…",
      "commit.stopped": "Остановлено.",
      "commit.failed": "Коммит не сделан.",
      "commit.locked": "Здесь работает другой Git, или он оборвался. Если ни один не запущен, удалите {path} и попробуйте снова.",
      "commit.said": "Что ответил Git",
      "commit.done": "Коммит сделан",
      "commit.done_in": "Коммит сделан в {branch}",
      "commit.close": "Готово",
      "commit.push": "Отправить на сервер…",
      "commit.push_ask": "Отправить ветку {branch} в {remote}?",
      "commit.not_now": "Не сейчас",
      "commit.left": "Репозиторий уже не на ветке {branch}, поэтому отправить её здесь нельзя.",
      "commit.where": "Куда отправить ветку {branch}?",
      "commit.no_server": "У репозитория нет сервера, куда отправить ветку {branch}. Добавьте его в терминале: git remote add.",
      "commit.send": "Отправить",
      "commit.pushing": "Отправляю…",
      "commit.push_failed": "Коммит не отправлен.",
      "commit.note": "Коммит: {message}",
      "commit.pushed": "Отправлено: {branch} в {remote}",
      "commit.say": "Правки на диске. Их можно закоммитить.",
      "commit.goes_to": "Уйдёт в {remote}, ветка: {branch}",
      "commit.goes_to_force": "Уйдёт в {remote}, ветка: {branch}, поверх того, что там есть",
      "commit.current_branch": "текущая ветка",
      "commit.files.one": "{n} файл этого чата",
      "commit.files.few": "{n} файла этого чата",
      "commit.files.many": "{n} файлов этого чата",
      "commit.files.other": "{n} файла этого чата",
      "stage.files": "Изменённые файлы",
      "stage.discard_all": "Отклонить все правки? Вернуть их будет нельзя.",
      "stage.keep_edits": "Оставить",
      "stage.apply_rest": "Применить остальные",
      "stage.refused": "Не применено, файл изменился на диске: {files}.",
      "stage.others_wait": "Остальные правки ждут.",
      "turn.resumed": "Ход продолжается с того места, где остановился.",
      "turn.broken_off": "Ход прервался",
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
      "menu.search": "Поиск",
      "menu.head_rename": "{name}. Переименовать (F2)",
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
      "rail.show": "Показать меню",
      "rail.fold": "Свернуть меню",
      "rail.add_workspace": "Добавить папку проекта",
      "files.title": "Файлы",
      "files.open": "Открыть файл",
      "files.search": "Поиск по имени или пути",
      "files.empty": "Файлы не найдены",
      "files.more": "Показаны первые 25 000 файлов",
      "files.next": "Показать ещё",
      "files.partial": "Показаны первые 256 КиБ",
      "files.binary": "Это двоичный файл: текста, который можно показать, в нём нет",
      "files.attach": "Прикрепить к чату",
      "files.reload": "Обновить",
      "files.home": "Над чем поработаем?",
      "files.graph": "Посмотреть граф",
      "files.wait": "Загрузка…",
      // Changes and Files in the panel (web)
      "cg.waiting": "Ждут решения",
      "cg.not_on_disk.one": "{n} файл, на диске этого ещё нет",
      "cg.not_on_disk.few": "{n} файла, на диске этого ещё нет",
      "cg.not_on_disk.many": "{n} файлов, на диске этого ещё нет",
      "cg.not_on_disk.other": "{n} файла, на диске этого ещё нет",
      "cg.on_disk": "Уже на диске",
      "cg.files.one": "{n} файл",
      "cg.files.few": "{n} файла",
      "cg.files.many": "{n} файлов",
      "cg.files.other": "{n} файла",
      "cg.badge.one": "{n} файл ждёт решения",
      "cg.badge.few": "{n} файла ждут решения",
      "cg.badge.many": "{n} файлов ждут решения",
      "cg.badge.other": "{n} файла ждут решения",
      "cg.said_add.one": "добавлена {n} строка",
      "cg.said_add.few": "добавлено {n} строки",
      "cg.said_add.many": "добавлено {n} строк",
      "cg.said_add.other": "добавлено {n} строки",
      "cg.said_del.one": "удалена {n} строка",
      "cg.said_del.few": "удалено {n} строки",
      "cg.said_del.many": "удалено {n} строк",
      "cg.said_del.other": "удалено {n} строки",
      "cg.kind.changed": "изменён",
      "cg.kind.new": "новый",
      "cg.kind.deleted": "удалён",
      "cg.kind.renamed": "переименован",
      "cg.kind.copied": "скопирован",
      "cg.kind.type": "сменился тип",
      "cg.kind.conflict": "конфликт",
      "cg.kind.folder": "новая папка",
      "cg.kind.refused": "изменился на диске",
      "cg.was": "Раньше: {path}",
      "cg.branch": "Ветка {name}",
      "cg.no_branch": "Без ветки",
      "cg.open_all": "Развернуть все",
      "cg.fold_all": "Свернуть все",
      "cg.open_file": "Открыть файл целиком",
      "cg.diff_of": "Изменения в {file}",
      "cg.fold.one": "{n} строка без изменений",
      "cg.fold.few": "{n} строки без изменений",
      "cg.fold.many": "{n} строк без изменений",
      "cg.fold.other": "{n} строки без изменений",
      "cg.fold_tail": "Дальше до конца файла без изменений",
      "cg.more_lines.one": "Показать ещё, осталась {n} строка",
      "cg.more_lines.few": "Показать ещё, осталось {n} строки",
      "cg.more_lines.many": "Показать ещё, осталось {n} строк",
      "cg.more_lines.other": "Показать ещё, осталось {n} строки",
      "cg.show_lines.one": "Показать {n} строку",
      "cg.show_lines.few": "Показать {n} строки",
      "cg.show_lines.many": "Показать {n} строк",
      "cg.show_lines.other": "Показать {n} строки",
      "cg.show_diff": "Показать изменения",
      "cg.more_rows": "Показать ещё, осталось: {n}",
      "cg.more_files": "Показать ещё, осталось файлов: {n}",
      "cg.no_newline": "нет перевода строки в конце",
      "cg.line_ends": "Отличаются только концы строк.",
      "cg.binary": "Двоичный файл: сравнить по строкам нельзя.",
      "cg.cut": "Файл длинный: показаны только правки в его начале.",
      "cg.cut_same": "Файл длинный, а в той его части, которую можно сравнить, правок нет.",
      "cg.mode": "Права на файл: были {from}, стали {to}.",
      "cg.mode_only": "Меняются только права на файл.",
      "cg.empty_file": "Файл пустой.",
      "cg.emptied": "Файл станет пустым.",
      "cg.only_name": "Изменилось только имя.",
      "cg.not_compared": "Сравнить файл с прежним здесь нельзя.",
      "cg.same_lines": "Git отмечает файл как изменённый, но строки в нём те же.",
      "cg.fold_gone": "Файл с тех пор изменился. Обновите список, чтобы развернуть эти строки.",
      "cg.fold_long": "Файл слишком длинный, строки без изменений здесь не развернуть.",
      "cg.no_git": "Проект не в Git, поэтому записанное на диск здесь не перечислено.",
      "cg.clean": "На диске всё закоммичено.",
      "cg.partial": "Файлов слишком много, показаны только первые.",
      "cg.none": "Изменений нет",
      "cg.none_more": "Когда агент изменит файлы, они появятся здесь.",
      "cg.tree": "Дерево файлов",
      "cg.waits": "ждёт",
      "cg.waits_said": "правка ждёт решения",
      "cg.which": "Какой текст показать",
      "cg.with_edit": "С правкой",
      "cg.disk": "На диске",
      "cg.shown_edit": "Показано с правкой, которая ждёт решения",
      "cg.shown_disk": "Показано то, что на диске, без правки",
      "cg.shown_disk_only": "Правка этого файла ждёт решения. Показано то, что на диске",
      "cg.shown_new": "Файла на диске ещё нет: это правка, которая ждёт решения",
      "cg.unreadable": "Прочитать файл не удалось.",
      "rail.workspaces_aria": "Проекты",
      "rail.no_sessions": "Чатов пока нет",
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
      "studio.trustHelp": "Доверяйте проекту, если он ваш. Отозвать доверие можно командой /trust revoke в чате.",
      "studio.trustFailed": "Ядро не приняло доверие: {reason}",
      "model.offline": "Нет связи",
      "model.unavailable": "Недоступно",
      "web.trusted": "Рабочая область доверена: её настройки применены.",
      "web.trust_revoked": "Доверие снято: настройки рабочей области, влияющие на машину, больше не применяются.",
      "web.switch_tabs": "Переключайте чаты вкладками в заголовке окна.",
      "web.use_model_pill": "Смените модель кнопкой модели в composer.",
      "web.no_workflows": "В этом проекте нет workflow. Они лежат в .orchestra/workflows.",
      "web.workflows_head": "Workflow:",
      "web.no_description": "(без описания)",
      "web.stages_n": "этапов: {n}",
      "web.running_workflow": "Запускаю workflow «{name}»…",
      "web.run_goes_on": "«{name}» ещё выполняется. Дождитесь конца или остановите.",
      "web.changes_applied": "Изменения применены.",
      "web.changes_discarded": "Изменения отклонены.",
      "web.file_applied": "{path} — применён.",
      "web.file_discarded": "{path} — отклонён.",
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

      "map.title": "Карта проекта",
      "map.at": "Карта проекта: {name}",
      "map.project": "Проект",
      "map.root": "Корень проекта",
      "map.where": "Где вы на карте",
      "map.up": "На уровень выше",
      "map.fit": "Показать карту целиком",
      "map.more": "Ещё {n}",
      "map.more_in": "Показать остальных, кто это использует, ещё {n}",
      "map.more_out": "Показать остальное, что здесь используется, ещё {n}",
      "map.more_inside": "Показать остальное внутри, ещё {n}",
      "map.more_top": "Показать другие папки верхнего уровня, ещё {n}",
      "map.in": "Нужно этим: {n}",
      "map.in_none": "Кому нужно: не найдено",
      "map.out": "Использует: {n}",
      "map.out_none": "Что использует: не найдено",
      "map.both": "нужны друг другу",
      "map.both_n": "Нужны друг другу: {n}",
      "map.press": "Нажмите на круг, чтобы войти",
      "map.hidden": "не видно: папок {folders}, файлов {files} (войдите в папку)",
      "map.truncated": "Файлов больше, чем перечисляет ядро",
      "map.stale": "Не удалось обновить, это прошлая карта: {detail}",
      "map.refreshing": "обновляю",
      "map.web_part": "связей на рисунке: {n} из {of}, самые сильные",
      "map.lines_n": "строк: {n}",
      "map.bytes_n": "байт: {n}",
      "map.links_n": "нужно этим: {in} · использует: {out}",
      "map.outside": "нет в индексе кода",
      "map.indexing": "Читаю код проекта для карты. В первый раз это может занять минуту, карта появится сама.",
      "map.not_indexed": "Код проекта ещё не проиндексирован. Нажмите «Обновить» вверху, чтобы построить карту.",
      "map.empty": "В проекте пока нет файлов. Добавьте их или попросите в чате, и карта появится.",
      "map.unnamed": "без имени",
      "map.symbol_stale": "Файл изменился после чтения, поэтому текст показать нельзя. Нажмите «Обновить» вверху.",
      "map.symbol_no_text": "Ядро не прислало этот текст. Откройте файл, чтобы прочитать его.",
      "map.symbol_part": "Первые строки: {n} из {of}",
      "map.kind.func": "функция",
      "map.kind.method": "метод",
      "map.kind.struct": "структура",
      "map.kind.interface": "интерфейс",
      "map.kind.type": "тип",
      "map.kind.test": "тест",
      "map.kind.const": "константа",
      "map.kind.var": "переменная",
      "map.kind.element": "элемент",
      "map.kind.style": "стиль",
      "map.kind.package": "пакет",
      "map.kind.class": "класс",
      "map.kind.enum": "перечисление",
      "map.mark.seen": "просмотрено",
      "map.mark.read": "читается сейчас",
      "map.mark.near": "задевает правка",
      "map.mark.run": "здесь выполняется команда",
      "map.mark.edit": "изменено",
      "map.mark.finding": "здесь проблема",
      // ---- under the map
      "map.mark.found": "найдено поиском",
      "mu.tabs": "Что показать об этом месте",
      "mu.tab.state": "Состояние",
      "mu.tab.problems": "Проблемы",
      "mu.tab.objects": "Объекты",
      "mu.tab.contents": "Содержимое",
      "mu.tab.code": "Код",
      "shot.reading": "Читаю снимок",
      "shot.alt": "Снимок страницы, которую открыл агент",
      "shot.open": "Открыть снимок",
      "shot.missing": "Файла этого снимка больше нет",
      "shot.refused": "Этот снимок не показать: он больше 10 МБ или это не картинка",
      "shot.failed": "Снимок не прочитался: {detail}",
      "mu.tab.turn": "Ход",
      "mt.agent": "Агент",
      "mt.main": "Главный",
      "mt.now": "Сейчас",
      "mt.goes_on": "ход идёт",
      "mt.do.read": "читает",
      "mt.do.edit": "правит",
      "mt.do.create": "создаёт",
      "mt.do.delete": "удаляет",
      "mt.do.run": "запускает",
      "mt.do.search": "ищет",
      "mt.do.other": "работает:",
      "mt.thinks": "думает",
      "mt.asks": "ждёт вашего ответа",
      "mt.done": "готово",
      "mt.failed": "не справился",
      "mt.step_failed": "не вышло",
      "mt.over": "Ход окончен",
      "mt.cut": "Ход оборвался",
      "mt.not_on_map": "нет на карте",
      "mt.play": "Проиграть ход",
      "mt.pause": "Пауза",
      "mt.to_agent": "Показать агента",
      "mt.to_now": "К тому, что сейчас",
      "mt.sec": "{n} с",
      "mt.min": "{m} мин {s} с",
      "mt.of": "{t} из {all}",
      "mt.slider": "Момент хода",
      "mt.look.think": "думает",
      "mt.look.read": "читает, ищет",
      "mt.look.run": "запускает команду",
      "mt.look.edit": "правит",
      "mt.look.bad": "не вышло",
      "mt.on_map": "На карте:",
      "mt.edited": "Правит",
      "mt.reaches": "Правка задевает папки",
      "mt.read": "Прочитал",
      "mt.reading": "Читаю запись хода",
      "mt.log_failed": "Запись хода не прочиталась: {detail}",
      "mt.log_failed_seen": "Запись хода не прочиталась ({detail}). Показано то, что видело это окно.",
      "mt.unrecorded": "Этот чат старше записи ходов, поэтому показать, что в нём делалось, нельзя. Следующий ход здесь появится.",
      "mt.unrecorded_seen": "Ходы этого чата не записываются. Показано то, что видело это окно.",
      "mt.empty": "Запись этого чата пуста. Так бывает у копии чата до её первого хода.",
      "mt.unreadable": "Строк записи, которые не прочитались: {n}. Остальное показано.",
      "mt.no_places": "Запись старая: в ней не сказано, где работал агент, поэтому на карте ничего не отмечено.",
      "mt.no_times": "В этой записи нет времени. Шаги стоят по порядку, все одной длины.",
      "mt.only_said": "В этом ходе агент файлов не трогал.",
      "mt.broken_off": "Ход оборвался: в записи нет его конца.",
      "mt.shortened": "Долгие ожидания показаны быстрее, чем были.",
      "mu.split": "Высота того, что под картой",
      "mu.find": "Папка, файл, функция",
      "mu.find_label": "Найти папку, файл или функцию",
      "mu.finding": "Ищу функции…",
      "mu.find_failed": "Поискать функции не удалось: {detail}",
      "mu.found_places": "Папки и файлы",
      "mu.found_symbols": "Функции и типы",
      "mu.found_none": "Ничего не нашлось",
      "mu.first_n": "первые {n}",
      "mu.checking": "Проверяю",
      "mu.stale": "После проверки файлы изменились",
      "mu.decided": "Ваше решение сохранено уже после проверки",
      "mu.last_at": "Прошлая проверка: {time}",
      "mu.total": "Общая оценка {n} из 10",
      "mu.of_ten": "из 10",
      "mu.no_mark": "нет оценки",
      "mu.checked": "проверено {n} из {of}",
      "mu.partial": "проверено частично",
      "mu.short.without_tests": "без тестов: {n}",
      "mu.short.without_docs": "без описания: {n}",
      "mu.clean": "проблем нет",
      "mu.weakest": "слабее всего {a} и {b}",
      "mu.weakest_one": "слабее всего {a}",
      "mu.of_them": ", из них {hints}",
      "mu.found_n": "Нашлось: {n}",
      "mu.no_core": "нет связи с ядром",
      "mu.lines_at": "строки {from}–{to}",
      "mu.ask.works": "Работает ли",
      "mu.ask.change": "Легко ли менять",
      "mu.ask.order": "Порядок вокруг",
      "mu.ask.other": "Ещё",
      "mu.cat.build": "Сборка",
      "mu.cat.tests": "Тесты",
      "mu.cat.security": "Безопасность",
      "mu.cat.arch": "Архитектура",
      "mu.cat.clean": "Чистота кода",
      "mu.cat.fragile": "Устойчивость",
      "mu.cat.deps": "Зависимости",
      "mu.cat.docs": "Описание",
      "mu.shape.library": "Библиотека",
      "mu.shape.monolith": "Монолит",
      "mu.shape.modular_monolith": "Модульный монолит",
      "mu.shape.several_programs": "Несколько программ в одном проекте",
      "mu.shape.layered": "разложено по слоям",
      "mu.why.cycles": "Кругов зависимостей: {n}. Части круга нельзя менять по отдельности.",
      "mu.why.layer_breaks": "Связей против порядка слоёв: {n}.",
      "mu.why.hubs": "Мест, через которые проходит почти всё: {n}. Правка в таком месте задевает многих.",
      "mu.why.heavy": "Слишком сложных функций: {n}. Они длинные, и в них много ветвлений.",
      "mu.why.clones": "Повторов кода: {n}.",
      "mu.why.without_tests": "Пакетов без тестов: {n} из {of}.",
      "mu.why.without_docs": "Пакетов без описания: {n} из {of}. Чтобы понять, зачем они, приходится читать код.",
      "mu.why.unnamed": "Проверка пока не называет их, поэтому на карте они не отмечены.",
      "mu.why.nothing": "В том, что проверено, проблем нет.",
      "mu.raise.arch": "Оценка вырастет, если разорвать круги и вернуть связи к порядку слоёв.",
      "mu.raise.clean": "Оценка вырастет, если упростить эти функции или разбить их на части.",
      "mu.raise.tests": "Оценка вырастет, если написать тесты для этих пакетов.",
      "mu.raise.docs": "Оценка вырастет, если в каждом появится комментарий перед словом package.",
      "mu.part.arch": "Проверено частично: прочитать удалось не все связи между файлами.",
      "mu.part.clean": "Проверено частично: повторы кода пока не ищутся.",
      "mu.part.tests": "Проверено частично: сами тесты не запускались.",
      "mu.part.docs": "Проверено частично: некоторые файлы не удалось прочитать.",
      "mu.part.build": "Проверено частично.",
      "mu.part.security": "Проверено частично.",
      "mu.part.fragile": "Проверено частично.",
      "mu.part.deps": "Проверено частично.",
      "mu.part.other": "Проверено частично.",
      "mu.why_not.build": "Эта версия не запускает сборку, поэтому сказать о ней нечего.",
      "mu.why_not.security": "Эта версия не ищет уязвимости и секреты.",
      "mu.why_not.fragile": "Эта версия не смотрит, как часто чинят файлы.",
      "mu.why_not.deps": "Эта версия не смотрит на версии библиотек.",
      "mu.why_not.tests": "Пока это проверяется только в проектах на Go, а здесь его слишком мало.",
      "mu.why_not.docs": "Пока это проверяется только в проектах на Go, а здесь его слишком мало.",
      "mu.why_not.arch": "Связей между файлами прочитано слишком мало, чтобы судить.",
      "mu.why_not.clean": "Здесь нет кода на языках, для которых считается сложность.",
      "mu.why_not.other": "Это не проверялось.",
      "mu.show_problems": "Показать проблемы",
      "mu.size": "Объём",
      "mu.with_code": ", из них с кодом {n}",
      "mu.more": "Подробнее",
      "mu.gone": "Исчезло с прошлого раза",
      "mu.bytes": "байт",
      "mu.wired_more": "С чем ещё связан",
      "mu.outside": "Этого файла нет в индексе кода: проверка проекта на него не смотрит.",
      "mu.problems_here": "Проблемы здесь",
      "mu.all_n": "Все: {n}",
      "mu.all": "Все",
      "mu.filter": "Какие проблемы показать",
      "mu.none": "В том, что проверено, проблем здесь не нашлось",
      "mu.none_unchecked": "Это не проверено",
      "mu.new": "новое",
      "mu.other_page": "на другой странице карты",
      "mu.problem": "проблема",
      "mu.cancel": "Отмена",
      "mu.accept_failed": "Не сохранено: {detail}",
      "mu.cut": "Разорвать {from} → {to} здесь:",
      "mu.find.cycle": "Круг зависимостей, частей: {n}",
      "mu.find.layer_break": "Против порядка слоёв",
      "mu.find.hub": "Через это проходит почти всё · нужно этим: {in}, использует: {out}",
      "mu.find.heavy": "Сложная функция · {lines}, сложность {n}",
      "mu.heavy": "сложная",
      "mu.open_file": "Открыть в «Файлах»",
      "mu.inside": "Внутри",
      "mu.inside_n": "{n}, справа число строк",
      "mu.fold": "Свернуть {name}",
      "mu.unfold": "Раскрыть {name}",
      "mu.empty_folder": "Здесь нет файлов",
      "mu.large": "Файл больше 2 МБ. Такие большие файлы ядро не читает, поэтому текста здесь нет.",
      "mu.binary": "Это не текстовый файл, читать в нём нечего",
      "mu.problems.one": "{n} проблема",
      "mu.problems.few": "{n} проблемы",
      "mu.problems.many": "{n} проблем",
      "mu.problems.other": "{n} проблемы",
      "mu.hints.one": "{n} подсказка",
      "mu.hints.few": "{n} подсказки",
      "mu.hints.many": "{n} подсказок",
      "mu.hints.other": "{n} подсказки",
      "mu.files.one": "{n} файл",
      "mu.files.few": "{n} файла",
      "mu.files.many": "{n} файлов",
      "mu.files.other": "{n} файла",
      "mu.lines.one": "{n} строка",
      "mu.lines.few": "{n} строки",
      "mu.lines.many": "{n} строк",
      "mu.lines.other": "{n} строки",
      "mu.folders.one": "{n} папка с кодом",
      "mu.folders.few": "{n} папки с кодом",
      "mu.folders.many": "{n} папок с кодом",
      "mu.folders.other": "{n} папки с кодом",
      "mu.links.one": "{n} связь между файлами",
      "mu.links.few": "{n} связи между файлами",
      "mu.links.many": "{n} связей между файлами",
      "mu.links.other": "{n} связи между файлами",
      "mu.symbols.one": "{n} функция или тип",
      "mu.symbols.few": "{n} функции и типа",
      "mu.symbols.many": "{n} функций и типов",
      "mu.symbols.other": "{n} функции и типа",
      "mu.programs.one": "{n} программа",
      "mu.programs.few": "{n} программы",
      "mu.programs.many": "{n} программ",
      "mu.programs.other": "{n} программы",
      "mu.modules.one": "{n} модуль Go",
      "mu.modules.few": "{n} модуля Go",
      "mu.modules.many": "{n} модулей Go",
      "mu.modules.other": "{n} модуля Go",
      "graph.depth_less": "На уровень вложенности меньше",
      "graph.depth_more": "На уровень вложенности больше",
      "graph.files": "Файлы",
      "graph.files_title": "Рисовать файлы, а не только папки",
      "graph.refresh": "Обновить",
      "graph.refresh_title": "Перечитать граф",
      "graph.levels": "Уровни {n} из {max}",
      "graph.levels_title": "Сколько уровней папок показано",
      "graph.reading": "Читаю граф проекта…",
      "graph.read_failed": "Не удалось прочитать карту: {detail}. Нажмите «Обновить» вверху, чтобы попробовать ещё раз.",
      "graph.row.file": "файл",
      "graph.row.folder": "папка",
      "graph.row.out_in": "{out} исх. · {in} вх.",
      "graph.files_n": "файлов: {n}",
      "graph.check.failed": "Проверка не завершилась: {detail}",
      "graph.check.no_graph": "Графа кода ещё нет, проверять нечего. Настройки → Индекс и граф → Перестроить граф.",
      "graph.check.at": "Проверено {time}",
      "graph.check.first": "Это первая проверка: следующие сравниваются с ней.",
      "graph.check.again": "Проверить заново",
      "graph.check.group.accepted": "Так и задумано · {n}",
      "graph.check.more": "Ещё {n}",
      "graph.check.coverage": "Импорты разобраны",
      "graph.check.unread": "Импорты не читаются для: {langs}",
      "graph.check.state.good": "хорошо",
      "graph.check.state.problems": "есть проблемы",
      "graph.check.state.hints": "есть подсказки",
      "graph.check.state.unchecked": "не проверено",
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
      "graph.section.wired_to": "С чем связан",
      "graph.link.styled_by": "стиль",
      "graph.link.styles": "стилизует",
      "graph.link.uses": "трогает",
      "graph.link.used_by": "используется в",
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
      "graph.ro.links_out": "связей наружу",
      "graph.ro.links_in": "связей внутрь",
      "graph.reading_short": "Читаю…",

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
      "set.mcp.env_hint": "Значение с переносами строк или пробелами по краям пишется строкой JSON: KEY=\" a\\nb\".",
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
      "set.mcp.remote_only_title": "Эта панель пока не добавляет серверы по адресу. Добавьте его в окне Orchestra или в .orchestra.yml.",
      "set.mcp.install": "Установить",
      "set.mcp.install_env": "Установить…",
      "set.mcp.docs": "Документация",
      "set.mcp.remote_not_supported":
        "Этот сервер подключается по адресу, а эта панель пока таких не добавляет. Добавьте его в окне Orchestra или в .orchestra.yml.",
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
      // The web client's settings window.
      "st.search": "Найти настройку",
      "st.search_none": "По запросу «{q}» ничего не найдено",
      "st.scope.all": "Для всех проектов",
      "st.scope.project": "Проект",
      "st.saving": "Сохраняю…",
      "st.saved": "Сохранено",
      "st.saved_next_turn": "Сохранено — вступит в силу со следующего хода",
      "st.not_saved": "Не сохранено: {detail}",
      "st.no_project": "Откройте проект, чтобы менять его настройки.",
      "st.waiting": "Читаю настройки проекта…",
      "st.unchecked": "не проверено",
      "st.confirm_delete": "Удалить «{name}»?",
      "st.group.models": "Модели",
      "st.group.agent": "Агент",
      "st.group.integrations": "Интеграции",
      "st.group.project": "Проект",
      "st.group.application": "Приложение",
      "st.page.roles": "Роли",
      "st.page.answers": "Ответы модели",
      "st.page.instructions": "Инструкции",
      "st.page.index": "Индекс",
      "st.page.trust": "Доверие",
      "st.prov.connected": "Подключены",
      "st.prov.available": "Можно подключить",
      "st.prov.test": "Проверить связь",
      "st.prov.checking": "Проверяю…",
      "st.prov.check_ok": "Отвечает, моделей: {n}",
      "st.prov.check_failed": "Не отвечает: {detail}",
      "st.prov.not_saved_yet": "Адрес ещё не сохранён — нажмите «Сохранить».",
      "st.number.missing": "Не сохранено: введите число",
      "st.number.whole": "Не сохранено: целое число от {min}",
      "st.number.any": "Не сохранено: число от {min}",
      "st.prov.key_saved": "Ключ сохранён — введите новый, чтобы заменить",
      "st.prov.key_saved_hint": "Ключ сохранён. Он не показывается.",
      "st.roles.title": "Роли",
      "st.roles.to_all": "Назначить всем ролям",
      "st.tools.fs": "Файлы",
      "st.tools.search": "Поиск и переходы",
      "st.tools.exec": "Команды",
      "st.tools.web": "Веб",
      "st.tools.browser": "Браузер",
      "st.tools.lsp": "Языковые серверы",
      "st.tools.git": "Git",
      "st.tools.github": "GitHub",
      "st.tools.session": "Сессия",
      "st.tools.tasks": "Задачи и план",
      "st.tools.other": "Прочее",
      "st.mcp.check": "Проверить",
      "st.mcp.env": "Переменные",
      "st.mcp.env_name": "Имя переменной",
      "st.mcp.env_value": "Значение переменной",
      "st.mcp.env_add": "Добавить переменную",
      "st.mcp.env_lines": "строк: {n}",
      "st.mcp.env_twice": "{name} указана дважды. Оставьте одну.",
      "st.mcp.command_quotes": "Кавычки в команде расставлены неоднозначно. Возьмите аргумент в кавычки целиком: \"--root=my dir\".",
      "st.mcp.env_hint": "Значения записываются в .orchestra.yml как есть. Для ключа напишите ${NAME}: он будет взят из переменной окружения NAME на этом компьютере.",
      "st.mcp.env_bare": "Значение {name} попадёт в .orchestra.yml как есть, и его увидит любой, кто откроет файл. Храните ключ в переменной окружения, а здесь напишите ${NAME}.",
      "st.mcp.env_remove": "Убрать",
      "st.index.graph": "Граф кода",
      "st.index.no_embed_model": "Модель эмбеддингов не выбрана — выберите её на странице «Роли» и запустите построение.",
      "st.trust.name": "Доверие к этой папке",
      "st.trust.hint": "Серверы, которые запускает проект, его хуки, настройки согласия и адрес, получающий ваш ключ, действуют только в доверенной папке.",
      "st.trust.yes": "доверяете",
      "st.trust.no": "не доверяете",
      "st.trust.not_enforced": "не требуется",
      "st.trust.grant": "Доверять этой папке",
      "st.trust.revoke": "Отозвать доверие",
      "st.trust.revoke_sure": "Перестать применять настройки самой папки?",
      "st.page.plugins": "Плагины",
      "st.plug.search": "Искать плагины",
      "st.plug.search_skills": "Искать навыки",
      "st.plug.add": "Добавить",
      "st.plug.from_list": "Из списка",
      "st.plug.own": "Свой сервер",
      "st.plug.own_hint": "Любой MCP-сервер: команда, которая запускает его здесь, или адрес, по которому он отвечает.",
      "st.plug.own_url": "Вместо команды, если сервер работает в другом месте.",
      "st.plug.own_missing": "Укажите команду или адрес.",
      "st.plug.own_save_first": "Сервер по адресу проверяется после сохранения.",
      "st.plug.own_both": "Укажите переменную с токеном или вход в браузере, но не то и другое.",
      "st.plug.bearer": "Переменная с токеном",
      "st.plug.oauth": "Вход в браузере",
      "st.plug.oauth_hint": "Для сервера по адресу, который впускает через вашу учётную запись. Войти можно будет после сохранения.",
      "st.plug.oauth_far": "Включите, если сервер впускает через вашу учётную запись. Вход заменит токен, а войти можно будет после сохранения.",
      "st.plug.oauth_on": "Выключите, если серверу вход больше не нужен. Сохранённый вход останется на этом компьютере.",
      "st.plug.renamed": "Под этим именем сохранится второй сервер, а {name} останется как есть.",
      "st.plug.renamed_far": "Заголовки, заданные для него в .orchestra.yml, не перенесутся.",
      "st.plug.group.popular": "Популярное",
      "st.plug.group.dev": "Разработка",
      "st.plug.group.data": "Базы данных",
      "st.plug.group.web": "Браузер и сеть",
      "st.plug.group.docs": "Документы и заметки",
      "st.plug.group.design": "Дизайн",
      "st.plug.group.watch": "Наблюдение",
      "st.plug.no_list": "Не удалось прочитать список плагинов. Перезагрузите окно.",
      "st.plug.add_named": "Добавить {name}",
      "st.plug.add_this": "Добавить в проект",
      "st.plug.adding": "Добавляю…",
      "st.plug.not_added": "Не добавлено: {detail}",
      "st.plug.checking": "Проверяю…",
      "st.plug.works": "Работает",
      "st.plug.unset": "Не задана переменная",
      "st.plug.no_tools": "Инструменты появятся после проверки сервера.",
      "st.plug.works_one": "Работает, 1 инструмент",
      "st.plug.works_n": "Работает, инструментов: {n}",
      "st.plug.off": "Выключен",
      "st.plug.broken": "Не запускается",
      "st.plug.need_login": "Нужен вход",
      "st.plug.actions": "Действия: {name}",
      "st.plug.edit": "Изменить",
      "st.plug.to_server": "Показать в списке",
      "st.plug.back": "Все плагины",
      "st.plug.by": "Издатель: {name}",
      "st.plug.home": "Сайт: {host}",
      "st.plug.can": "Что умеет",
      "st.plug.how": "Как работает",
      "st.plug.will_run": "Запустится на этом компьютере:",
      "st.plug.talks_to": "Подключится по адресу:",
      "st.plug.local_hint": "Работает с вашими правами и запускается при каждом открытии проекта.",
      "st.plug.remote_hint": "Здесь ничего не запускается. То, что модель передаёт инструментам, уходит на этот адрес.",
      "st.plug.needs_node": "Нужен Node.js. При первом запуске скачивается пакет.",
      "st.plug.needs_uv": "Нужен uv. При первом запуске скачивается пакет.",
      "st.plug.asked": "При любом уровне доступа чата о каждом вызове его инструментов вас спросят. Без вопроса работают те, что сервер отметил как только читающие или что вы сами разрешили.",
      "st.plug.var": "Переменная, где лежит {name}",
      "st.plug.var_ph": "ИМЯ_ПЕРЕМЕННОЙ",
      "st.plug.var_usual": "Взять {name}",
      "st.plug.var_hint": "Сам ключ остаётся в переменной окружения на этом компьютере, в .orchestra.yml пишется только её имя. Задайте переменную до запуска Orchestra.",
      "st.plug.var_missing": "Назовите переменную, в которой лежит ключ.",
      "st.plug.var_key": "Похоже на сам ключ. Укажите имя переменной, в которой он лежит.",
      "st.plug.var_form": "Это не имя переменной: в нём бывают только латинские буквы, цифры и _, и начинается оно не с цифры.",
      "st.plug.setting_hint": "Записывается в .orchestra.yml как есть.",
      "st.plug.setting_missing": "Заполните это поле.",
      "st.plug.sign_in": "Нужен вход в браузере: после добавления здесь появится кнопка для входа.",
      "st.plug.name_missing": "Дайте серверу имя.",
      "st.plug.name_colon": "В имени не может быть двоеточия.",
      "st.plug.name_taken": "Имя {name} уже занято другим сервером проекта.",
      "st.plug.taken_hint": "В проекте уже есть другой сервер с именем {name}, он останется как есть.",
      "st.plug.untrusted": "Эта папка не доверенная: её серверы не запускаются, и добавить новый нельзя.",
      "st.plug.go_trust": "Открыть «Доверие»",
      "st.plug.copy": "Копировать",
      "st.plug.copied": "Скопировано",
      "st.plug.copy_failed": "Не удалось скопировать",
      "st.plug.why.missing": "Переменная {name} не задана. Задайте её и перезапустите Orchestra.",
      "st.plug.why.login": "Сначала войдите: сервер впускает через вашу учётную запись.",
      "st.plug.why.typed": "В Windows один из аргументов нельзя передать {name} так, как он написан: в нём имя переменной между двумя знаками % или знак рядом с кавычкой. Измените команду.",
      "st.plug.why.node": "Node.js не найден. Установите его с nodejs.org и перезапустите Orchestra.",
      "st.plug.why.uv": "uv не найден. Установите его с docs.astral.sh/uv и перезапустите Orchestra.",
      "st.plug.why.program": "Программа {name} не найдена. Установите её или исправьте команду.",
      "st.plug.why.key": "Ключ не принят. Проверьте значение переменной и права ключа, затем перезапустите Orchestra.",
      "st.plug.why.refused": "Сервер не впустил Orchestra: ему нужен ключ или вход.",
      "st.plug.why.network": "Нет ответа из сети. Проверьте подключение и нажмите «Проверить».",
      "st.plug.why.local": "По адресу {url} никто не отвечает. Запустите программу, которая его обслуживает, и нажмите «Проверить».",
      "st.plug.why.slow": "Не успел запуститься. При первом запуске пакет мог ещё скачиваться: подождите немного и нажмите «Проверить».",
      "st.plug.why.silent": "Сервер не ответил вовремя. Нажмите «Проверить», чтобы попробовать снова.",
      "st.plug.why.other": "Сервер не запустился. Вот что он сообщил:",
      "st.plug.login.go": "Войти",
      "st.plug.login.start": "Узнаю у сервера, где войти…",
      "st.plug.login.wait": "Жду вас в браузере. Когда войдёте, вернитесь сюда.",
      "st.plug.login.again": "Открыть страницу ещё раз",
      "st.plug.login.cancel": "Отменить",
      "st.plug.login.failed": "Войти не удалось: {detail}",
      "st.plug.login.cancelled": "Вход отменён.",
      "st.plug.login.why.timeout": "за пять минут никто не вошёл",
      "st.plug.login.why.no_page": "сервер не сказал вовремя, где входить",
      "st.plug.login.why.bad_page": "сервер не дал веб-адреса для входа",
      "st.plug.login.why.refused": "страница входа отказала ({detail})",
      "st.plug.login.why.no_token": "сервер входа не выдал токен ({detail})",
      "st.plug.login.why.again": "сервер просит войти ещё раз",
      "st.plug.login.why.not_asked": "сервер об этом не просит: он работает без входа",
      "st.plug.login.why.not_saved": "вход не удалось сохранить ({detail})",
      "st.plug.login.why.no_sign_in": "для этого сервера вход в браузере не настроен",
      "st.plug.login.why.no_secret": "не задана переменная там, где работает Orchestra ({detail})",
      "st.plug.login.why.closing": "Orchestra закрывается",
      "st.plug.login.why.server": "сервер недоступен или отказал ({detail})",
      "st.plug.login.or": "Или выполните в папке проекта эту команду и нажмите «Проверить»:",
      "st.plug.reg.title": "Общий каталог",
      "st.plug.reg.name": "Имя сервера",
      "st.plug.reg.hint": "Ищет этот текст в именах серверов на registry.modelcontextprotocol.io. Отправляется только текст и только по кнопке «Искать». Публиковать там может кто угодно.",
      "st.plug.reg.go": "Искать",
      "st.plug.reg.busy": "Ищу…",
      "st.plug.reg.none": "В каталоге нет серверов с именем «{q}».",
      "st.plug.reg.more": "Показаны не все: уточните имя.",
      "st.plug.reg.failed": "Поиск не удался: {detail}",
      "st.plug.reg.problem.offline": "Каталог недоступен. Проверьте подключение и повторите поиск.",
      "st.plug.reg.problem.slow": "Каталог не ответил вовремя. Попробуйте чуть позже.",
      "st.plug.reg.problem.refused": "Каталог ответил ошибкой. Попробуйте позже.",
      "st.plug.reg.problem.unreadable": "Ответ каталога не удалось прочитать.",
      "st.plug.reg.note": "Из общего каталога: {id} {version}. Публиковать там может кто угодно, Orchestra этот сервер не проверяла.",
      "st.plug.reg.care": "Добавляйте, только если знаете, кто его сделал.",
      "st.plug.reg.optional": "Ему можно задать ещё переменные: {names}. Они задаются в его форме после добавления.",
      "st.plug.reg.blocked.package": "Orchestra не может его запустить: это не пакет npm или PyPI и не сервер по адресу.",
      "st.plug.reg.blocked.arguments": "Отсюда его не добавить: в его команде или адресе нужно что-то заполнить. Посмотрите его сайт и добавьте как свой сервер.",
      "st.plug.reg.blocked.version": "Отсюда он не добавляется: у него не указана одна точная версия, и завтра могло бы запуститься другое.",
      "st.plug.reg.blocked.characters": "Отсюда он не добавляется: в его команде есть знаки, которые командная строка может понять по-своему.",
      "st.plug.reg.blocked.unsafe": "Отсюда он не добавляется: то, что он просит запустить, небезопасно брать как есть.",

      // Один поиск по всему, сочетания и что говорит чат, которого не видно.
      "sr.everything": "Поиск по всему",
      "sr.find_file": "Найти файл",
      "sr.project_state": "Состояние проекта",
      "sr.side_menu": "Меню слева",
      "sr.pick_model": "Выбрать модель",
      "sr.other_theme": "Сменить тему",
      "sr.found": "Что нашлось",
      "sr.ask": "Чат, файл, функция или действие",
      "sr.ask.chats": "Название чата или слова из него",
      "sr.ask.files": "Имя файла или путь",
      "sr.ask.funcs": "Часть имени функции",
      "sr.ask.actions": "Что сделать",
      "sr.group.chats": "Чаты",
      "sr.group.files": "Файлы",
      "sr.group.funcs": "Функции",
      "sr.group.actions": "Действия",
      "sr.all_again": "Искать везде",
      "sr.only_in": "только в «{name}»",
      "sr.closed_names": "в закрытых проектах — только по названию",
      "sr.text_busy": "Ищу в тексте чатов…",
      "sr.text_failed": "Не удалось поискать в тексте чатов: {names}.",
      "sr.files_busy": "Читаю список файлов…",
      "sr.files_failed": "Не удалось прочитать список файлов: {reason}",
      "sr.files_capped": "Поиск идёт только по первым 25 000 файлов.",
      "sr.no_map": "Карты кода ещё нет. Откройте «Карту», и она построится.",
      "sr.more": "Ещё",
      "sr.first": "Показаны первые {n}. Уточните запрос.",
      "sr.nothing": "Ничего не найдено по «{q}»",
      "sr.nothing_yet": "Здесь пока пусто",
      "sr.shown": "В списке: {n}.",
      "keys.none": "Сочетание не нажато.",
      "keys.clash": "{keys} уже занято: «{name}». Выберите другое.",
      "keys.editing": "{keys} нужно для правки текста и перемещения.",
      "keys.system": "{keys} занято системой.",
      "keys.browser": "{keys} занято браузером и до страницы не доходит.",
      "keys.bare": "Добавьте {ctrl} или {alt}: без них клавиша нужна для набора текста.",
      "nt.permission": "Нужно ваше разрешение",
      "nt.question": "Есть вопрос к вам",
      "nt.plan": "План ждёт вашего решения",
      "nt.edits": "Правки ждут вашего решения",
      "nt.done": "Ход закончен",
      "nt.failed": "Ход прервался",
      "nt.many_ask": "Чаты ждут вас: {n}",
      "nt.many": "Ход закончен в чатах: {n}",
      "nt.many_failed": "Ход прервался в чатах: {n}",
      "nt.close": "Закрыть",

      "sr.question": "Перейти к вопросу",
      "gen.title": "Общие",
      "gen.start": "При открытии проекта",
      "gen.start_hint": "Какой чат показать первым. Чат, открытый по ссылке или выбранный в меню, откроется в любом случае.",
      "gen.start.new": "Новый чат",
      "gen.start.last": "Последний чат",
      "gen.field": "Поле ввода",
      "gen.send": "Отправка сообщения",
      "gen.send_hint": "Новая строка — {keys}.",
      "gen.not_kept": "приложение не смогло записать настройку, действует прежняя.",
      "gen.refused": "здесь это невозможно.",
      "ntf.title": "Уведомления",
      "ntf.when": "Когда сообщать",
      "ntf.when_hint": "Только о чате, который сейчас не у вас на экране.",
      "ntf.ask": "Нужен ваш ответ",
      "ntf.ask_hint": "Разрешение, вопрос, план или готовые правки.",
      "ntf.done": "Ход закончен",
      "ntf.done_hint": "Завершился сам или прервался из-за ошибки.",
      "ntf.out": "Вне окна",
      "ntf.system": "Уведомления системы",
      "ntf.system_app": "Когда впереди другое окно.",
      "ntf.system_browser": "Когда впереди другое окно. Браузер спросит вашего разрешения.",
      "ntf.none": "Здесь уведомления вне окна показать нельзя.",
      "ntf.refused": "Браузер запрещает уведомления для этого адреса. Откройте настройки сайта рядом с адресом, разрешите уведомления и включите снова.",
      "ntf.unanswered": "браузер не получил ответа. Включите ещё раз, и он снова спросит.",
      "kbd.title": "Сочетания клавиш",
      "kbd.hint": "Нажмите на сочетание, чтобы его сменить, затем нажмите новые клавиши. Esc оставит прежнее.",
      "kbd.group.chat": "Чат",
      "kbd.group.project": "Проект",
      "kbd.group.window": "Окно",
      "kbd.send": "Отправить сообщение",
      "kbd.line": "Новая строка в сообщении",
      "kbd.in_general": "Изменить в «Общих»",
      "kbd.press": "Нажмите клавиши",
      "kbd.unset": "Не задано",
      "kbd.change": "{name}: {keys}. Изменить",
      "kbd.clear": "Убрать сочетание: {name}",
      "kbd.reset": "Вернуть исходное: {name}",
      "kbd.reset_all": "Вернуть все исходные",
      "kbd.reset_all_hint": "Сочетания, какими они были до ваших изменений.",
      "kbd.reset_all_sure": "Убрать ваши сочетания?",
      "dfl.title": "Доступ по умолчанию",
      "dfl.level": "Что агент делает без вас в новом чате",
      "dfl.menu": "Как в меню доступа",
      "dfl.menu_hint": "Уровень, выбранный последним под полем ввода.",
      "dfl.full_sure": "Начинать каждый новый чат с полным доступом? Агент будет удалять и перезаписывать файлы, устанавливать программы и ходить в сеть, не спрашивая вас.",
      "dfl.about": "На что это действует",
      "dfl.new_only": "Только на чаты, начатые после выбора. Уже существующий чат, открытый или закрытый, не изменится.",
      "dfl.in_chat": "Уровень можно сменить под полем ввода, и только для этого чата.",
      "dfl.trust": "В папке, которой вы не доверяете, новый чат всегда начинается с уровня «Спрашивать».",
      "dfl.trust_now": "Папке проекта «{name}» вы не доверяете, поэтому новые чаты в нём начинаются с уровня «Спрашивать».",
      "dfl.restart": "После закрытия окна его чаты возвращаются к уровню «Спрашивать».",
      "arc.title": "Архив чатов",
      "arc.find": "Найти в архиве",
      "arc.hint": "Убраны из меню, но хранятся в своих проектах.",
      "arc.none": "В архиве пусто. Чат попадает сюда из своего меню: «В архив».",
      "arc.reading": "Читаем список чатов…",
      "arc.failed": "Не удалось прочитать чаты: {reason}",
      "arc.missing": "папки проекта нет на месте.",
      "arc.partial": "Прочитаны не все чаты.",
      "arc.retry": "Повторить",
      "arc.rest": "Прочитать остальные",
      "arc.open": "Открыть и прочитать: {title}",
      "arc.back": "Вернуть",
      "arc.back_of": "Вернуть в проект: {title}",
      "arc.opening": "Выполняется…",
      "arc.returned": "Чат «{title}» снова в проекте «{project}».",
      "arc.delete_of": "Удалить навсегда: {title}",
      "arc.sure": "Удалить навсегда? Вернуть будет нельзя.",
      "arc.sure_working": "Работа в нём остановится, а чат исчезнет навсегда. Удалить?",
      "arc.deleted": "Чат «{title}» удалён.",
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
      // In one pass: a value that looks like a variable stays what it is.
      s = s.replace(/\{(\w+)\}/g, (all, name) => (Object.prototype.hasOwnProperty.call(vars, name) ? String(vars[name]) : all));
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
    // A screen reader takes its voice from it, the browser its hyphens.
    if (!root && document.documentElement) document.documentElement.lang = uiLang;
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
    pause: '<path d="M9 6v12M15 6v12"/>',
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
      /** One save after another, in the order they were asked for. */
      let saving = Promise.resolve();
      /** Saved while an older value was on its way: that one is not sent again. */
      const outdated = new Set();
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
        for (const k of outdated) delete again[k];
        outdated.clear();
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
        /**
         * Set, once the server has taken it. Refused or unanswered, everything
         * is as it was and the promise is broken: for a setting whose page says
         * how the save went. Without a server to keep it, this origin does.
         * @param {string} key @param {string} value @returns {Promise<void>}
         */
        save(key, value) {
          const next = String(value);
          const run = async () => {
            if (served && !noStore) {
              const status = await patch({ [key]: next }, false).then((res) => (res.ok ? 200 : res.status), () => 0);
              if (status === 503) noStore = true;
              else if (status !== 200) throw Object.assign(new Error("ui-state: " + (status || "no answer")), { unkept: true });
              delete pending[key];
              if (sending && has(sending, key)) outdated.add(key);
            }
            keepLocal(prefix + key, next);
            memory[key] = next;
            touched.add(key);
          };
          const done = saving.then(run);
          saving = done.catch(() => {});
          return done;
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
      save: app.save,
      read: () => app.read(),
      move: () => app.move(),
      /**
       * One project's settings, read from the server when first asked for.
       * @param {string} id @returns {{ready: Promise<any>, read: () => Promise<boolean>, get: (key: string, fallback: string) => string, set: (key: string, value: string) => void}}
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
  // The settings frame's way to the page around it, on the web.
  //
  // The panel is an iframe inside the chat page and the other end is
  // ui/web/src/50-settings.js in the parent document. The messages are the ones
  // the editor's settings panel sends to its extension, so the parent answers
  // them with the same SettingsHost; what only this window needs is added there.
  //
  // An iframe rather than an inlined panel: its styles and its script are its
  // own, and nothing here can repaint or collide with the chat.

  /** The parent is same-origin; naming it beats posting to "*". */
  const PARENT_ORIGIN = window.location.origin;

  const vscode = {
    /** @param {any} msg */
    postMessage(msg) {
      try {
        window.parent.postMessage(msg, PARENT_ORIGIN);
      } catch (e) {
        // A detached frame is not worth a broken page.
      }
    },
  };

  if (!window.__ORCH_ICON_BASE) {
    window.__ORCH_ICON_BASE = "provider-icons/";
  }

  // ---- this window's look, which the parent keeps ---------------------------

  const ST_SCALES = ["auto", "100", "110", "125", "150", "175", "200"];
  let stTheme = "system";
  let stScale = "auto";

  /** @param {string} attr @param {string} value */
  function stCheck(attr, value) {
    document.querySelectorAll("[" + attr + "]").forEach((el) => {
      el.setAttribute("aria-checked", el.getAttribute(attr) === value ? "true" : "false");
    });
  }

  function stSetTheme(choice) {
    stTheme = choice === "light" || choice === "dark" ? choice : "system";
    const root = document.documentElement;
    if (stTheme === "system") root.removeAttribute("data-theme");
    else root.setAttribute("data-theme", stTheme);
    stCheck("data-theme-choice", stTheme);
  }

  // The parent's zoom scales this frame with everything else, so there is
  // nothing to stamp: only the choice to show.
  function stSetScale(choice) {
    stScale = ST_SCALES.includes(String(choice)) ? String(choice) : "auto";
    stCheck("data-scale-choice", stScale);
  }

  stSetTheme(prefs.get("theme", "system"));
  stSetScale(prefs.get("scale", "auto"));
  /** Catalog keys with bundled SVG logos under media/provider-icons/. */
  const PROVIDER_ICON_FILES = new Set([
    "",
    "lmstudio",
    "ollama",
    "vllm",
    "openrouter",
    "openai",
    "anthropic",
    "google",
    "mistral",
    "deepseek",
    "xai",
    "moonshot",
    "groq",
    "together",
    "fireworks",
    "cerebras",
    "custom",
  ]);

  /** Logos drawn in black alone: settings.css turns them for a dark ground. */
  const MONO_ICON_FILES = new Set([
    "anthropic", "deepseek", "google", "lmstudio", "mistral", "ollama", "openai", "openrouter", "xai",
  ]);

  /** @param {string} key */
  function providerIconFile(key) {
    const k = (key || "").toLowerCase();
    if (k === "") return "default";
    if (PROVIDER_ICON_FILES.has(k)) return k;
    return "";
  }

  /** @param {string} key */
  function providerLogoHtml(key) {
    const k = (key || "").toLowerCase();
    const file = providerIconFile(k);
    const base =
      typeof window !== "undefined" && window.__ORCH_ICON_BASE
        ? String(window.__ORCH_ICON_BASE)
        : "";
    if (base && file) {
      const ver =
        typeof window !== "undefined" && window.__ORCH_ICON_V
          ? String(window.__ORCH_ICON_V)
          : "";
      const src = base.replace(/\/?$/, "/") + file + ".svg" + (ver ? "?v=" + encodeURIComponent(ver) : "");
      const tone = MONO_ICON_FILES.has(file) ? " is-mono" : "";
      return `<img class="prov-logo-img${tone}" src="${src}" alt="" width="22" height="22" loading="lazy" decoding="async" />`;
    }
    if (k) {
      const letter = k.slice(0, 1).toUpperCase();
      return `<svg viewBox="0 0 24 24" aria-hidden="true"><rect width="24" height="24" rx="6" fill="currentColor" fill-opacity="0.1"/><text x="12" y="16" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">${letter}</text></svg>`;
    }
    return `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9" stroke="currentColor" stroke-opacity="0.4" stroke-width="1.5" fill="none"/><path d="M8 12h8M12 8v8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>`;
  }
  // What the pages are made of: rows, fields bound to what the core says, and
  // lists that keep their nodes. shell.js holds the state they read.

  /** @param {string} tag @param {string=} className @param {string=} text @returns {any} */
  function stEl(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== "") node.textContent = text;
    return node;
  }

  /** @param {string} label @param {(() => void)=} onClick @param {string=} kind "primary" | "danger" | "quiet" */
  function stButton(label, onClick, kind) {
    const b = stEl("button", "st-btn" + (kind ? " st-btn-" + kind : ""), label);
    b.type = "button";
    if (onClick) b.addEventListener("click", onClick);
    return b;
  }

  /** A word with a dot in the colour of its state: never the colour alone. */
  function stPip(node, text, state) {
    node.className = "st-pip" + (state ? " st-" + state : "");
    node.textContent = text;
    node.hidden = !text;
  }

  /**
   * Show `items` in `host`, one node per key. A node that is still wanted is
   * kept, with its focus, its caret and its listeners; `update` runs for new
   * and kept ones alike.
   */
  function stKeyed(host, items, keyOf, make, update) {
    const spare = new Map();
    for (const node of Array.from(host.children)) spare.set(node.getAttribute("data-key"), node);
    let at = 0;
    for (const item of items) {
      const key = String(keyOf(item));
      let node = spare.get(key);
      spare.delete(key);
      if (!node) {
        node = make(item);
        node.setAttribute("data-key", key);
      }
      if (update) update(node, item);
      if (host.children[at] !== node) host.insertBefore(node, host.children[at] || null);
      at++;
    }
    for (const node of spare.values()) node.remove();
  }

  /** A titled group of rows. @returns {any} where the rows go */
  function stCard(host, title, className) {
    const sect = stEl("section", "st-sect");
    if (title) sect.appendChild(stEl("h2", "st-sect-title", title));
    const card = stEl("div", "st-card" + (className ? " " + className : ""));
    sect.appendChild(card);
    host.appendChild(sect);
    return card;
  }

  /** What a setting belongs to: every project, or the one that is open. */
  const stScopeWord = (scope) => (scope === "app" ? i18n("st.scope.all") : st.workspace.name || i18n("st.scope.project"));

  /** What a row belongs to; a page of one kind says it at its head instead. */
  function stScope(scope = "project") {
    const tag = stEl("span", "st-scope", stScopeWord(scope));
    tag.setAttribute("data-scope", scope);
    return tag;
  }

  /**
   * One setting: its name, what it means, what it belongs to, the control, and
   * the line where a save says how it went. `key` is how search, tests and a
   * save find the row.
   * @param {any} host
   * @param {{key: string, name: string, hint?: string, scope?: "app" | "project", wide?: boolean}} o
   */
  function stRow(host, o) {
    const row = stEl("div", "st-row" + (o.wide ? " st-row-wide" : ""));
    row.setAttribute("data-row", o.key);
    const text = stEl("div", "st-row-text");
    const head = stEl("div", "st-row-head");
    const name = stEl("span", "st-row-name", o.name);
    name.id = "st-name-" + o.key;
    head.appendChild(name);
    head.appendChild(stScope(o.scope));
    text.appendChild(head);
    const hint = stEl("div", "st-row-hint", o.hint || "");
    hint.hidden = !o.hint;
    text.appendChild(hint);
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    const control = stEl("div", "st-row-control");
    row.append(text, control, status);
    host.appendChild(row);
    return { row, control, status, name, hint };
  }

  /** @param {any} status @param {string} text @param {string=} state "ok" | "error" | "busy" */
  function stSay(status, text, state) {
    status.textContent = text;
    status.hidden = !text;
    status.className = "st-status" + (state ? " st-" + state : "");
  }

  /**
   * A control bound to one value. What the person has typed and not saved stays
   * in st.drafts, over whatever the core sends meanwhile; what was sent shows
   * until the core's next state; a refused save puts the core's value back.
   *
   * auto: saved as soon as it changes, with the message `save` returns (null for
   * nothing to save). Without it the value waits for a button (stSubmit).
   * @param {{key: string, control: any, read: () => any, status?: any, type?: "check" | "select" | "text",
   *   save?: (value: any) => (Record<string, unknown> | null), check?: (value: any) => string}} o
   *   check says why a value cannot be saved; it stays where it was typed.
   */
  function stBind(o) {
    const control = o.control;
    const check = o.type === "check";
    const get = () => (check ? Boolean(control.checked) : control.value);
    const set = (v) => {
      if (check) control.checked = Boolean(v);
      else if (control.value !== String(v ?? "")) control.value = String(v ?? "");
    };
    const field = {
      key: o.key,
      control,
      sent: undefined,
      /** The save that carries `sent`, and whether the core has answered it. */
      rid: 0,
      settled: false,
      /** What the control stands for now: what was sent, else what the core has. */
      value: () => (field.sent !== undefined ? field.sent : o.read()),
      refresh() {
        if (st.drafts.has(o.key)) set(st.drafts.get(o.key));
        else if (field.sent !== undefined) set(field.sent);
        else set(o.read());
      },
    };
    const typed = () => st.drafts.set(o.key, get());
    control.addEventListener("input", typed);
    if (!o.save) {
      control.addEventListener("change", typed);
    } else {
      control.addEventListener("change", () => {
        const value = get();
        const reason = o.check ? o.check(value, control) : "";
        if (reason) {
          st.drafts.set(o.key, value);
          return stSay(o.status, reason, "error");
        }
        st.drafts.delete(o.key);
        const message = o.save(value);
        if (!message) return field.refresh();
        field.sent = value;
        field.settled = false;
        // An older save's answer says nothing about a newer one's value.
        const rid = stSend(message, {
          status: o.status,
          done: () => {
            if (field.rid === rid) field.settled = true;
          },
          failed: () => {
            if (field.rid !== rid) return;
            field.sent = undefined;
            field.refresh();
          },
        });
        field.rid = rid;
      });
    }
    st.fields.set(o.key, field);
    field.refresh();
    return field;
  }

  /** A select's options, rebuilt only when they change, so an open list stays.
   * A third `true` leaves an option there to be shown, not picked. */
  function stOptions(select, options) {
    const sig = JSON.stringify(options);
    if (select.getAttribute("data-options") === sig) return;
    select.setAttribute("data-options", sig);
    select.textContent = "";
    for (const [value, label, shown] of options) {
      const o = stEl("option", "", label);
      o.value = value;
      if (shown) o.disabled = true;
      select.appendChild(o);
    }
  }

  /** A switch: a checkbox drawn as one. @returns {{wrap: any, box: any}} */
  function stSwitch(label) {
    const wrap = stEl("label", "st-switch");
    const box = stEl("input");
    box.type = "checkbox";
    if (label) box.setAttribute("aria-label", label);
    wrap.append(box, stEl("span", "st-switch-ui"));
    return { wrap, box };
  }

  /**
   * Why a number field's value cannot be saved, or "". Without a step it takes
   * whole numbers only; emptyOk says an empty field is a setting of its own.
   * @param {string} value @param {{min?: number, step?: number, emptyOk?: boolean}} o
   * @param {any} control a number field gives "" for text it cannot read, too
   */
  function stBadNumber(value, o, control) {
    const unreadable = Boolean(control.validity && control.validity.badInput);
    if (value === "") return o.emptyOk && !unreadable ? "" : i18n("st.number.missing");
    const n = Number(value);
    const min = o.min || 0;
    const whole = o.step === undefined;
    if (Number.isFinite(n) && n >= min && (!whole || Number.isInteger(n))) return "";
    return i18n(whole ? "st.number.whole" : "st.number.any", { min });
  }

  /**
   * The drafts a button is about to send. The function it returns drops them
   * once saved, but not one that was typed over meanwhile.
   * @param {string[]} keys
   */
  function stDrafts(...keys) {
    const was = keys.map((key) => [key, st.drafts.get(key)]);
    return () => {
      for (const [key, value] of was) if (st.drafts.get(key) === value) st.drafts.delete(key);
    };
  }

  /**
   * The tool switches the person has moved and not saved, kept across a list
   * that is drawn again. A switch says in data-was what the core had.
   * @param {any} host @returns {[string, boolean][]}
   */
  const stMoved = (host) =>
    Array.from(host.querySelectorAll("[data-tool]"))
      .filter((b) => b.checked !== ((b.getAttribute("data-sent") || b.getAttribute("data-was")) === "on"))
      .map((b) => [b.getAttribute("data-tool"), b.checked]);

  /**
   * Note what a save carries, so that a switch moved after it counts as moved
   * from that. The function it returns takes the note back: nothing was saved.
   * @param {any} host
   */
  function stSent(host) {
    const boxes = Array.from(host.querySelectorAll("[data-tool]"));
    for (const b of boxes) b.setAttribute("data-sent", b.checked ? "on" : "off");
    return () => {
      for (const b of boxes) b.removeAttribute("data-sent");
    };
  }

  /** @param {any} host @param {[string, boolean][]} moved */
  function stMove(host, moved) {
    const to = new Map(moved);
    for (const b of Array.from(host.querySelectorAll("[data-tool]"))) {
      if (to.has(b.getAttribute("data-tool"))) b.checked = to.get(b.getAttribute("data-tool"));
    }
  }

  /**
   * A row with a control of one kind, bound.
   * @param {any} host @param {any} o as stRow and stBind take, plus type:
   *   "switch" | "number" | "text" | "password" | "area" | "select", options, min, step, placeholder
   */
  function stSetting(host, o) {
    const r = stRow(host, { ...o, wide: o.wide || o.type === "area" });
    let control;
    if (o.make) {
      control = o.make();
      r.control.appendChild(control);
    } else if (o.type === "switch") {
      const s = stSwitch("");
      control = s.box;
      r.control.appendChild(s.wrap);
    } else {
      control = stEl(o.type === "area" ? "textarea" : o.type === "select" ? "select" : "input", "st-input");
      if (o.type === "area") control.rows = o.rows || 4;
      else if (o.type !== "select") control.type = o.type;
      if (o.min !== undefined) control.min = String(o.min);
      if (o.step !== undefined) control.step = String(o.step);
      if (o.placeholder) control.placeholder = o.placeholder;
      control.autocomplete = "off";
      control.spellcheck = false;
      if (o.options) stOptions(control, o.options);
      r.control.appendChild(control);
    }
    control.setAttribute("aria-labelledby", r.name.id);
    const field = stBind({
      key: o.key,
      control,
      read: o.read,
      status: r.status,
      type: o.type === "switch" ? "check" : o.type,
      save: o.save,
      check: o.type === "number" ? (v, c) => stBadNumber(v, o, c) : undefined,
    });
    return { ...r, field, input: control };
  }

  /**
   * One of a few values, as buttons in a row or, with `draw`, as lines of its
   * own making. It has a value and tells of a change, so stBind takes it for a
   * field. The arrows move along it and choose nothing.
   * @param {[string, string][]} options value and name
   * @param {{className?: string, item?: string, draw?: (button: any, value: string) => void,
   *   may?: (value: string, choose: () => void) => boolean}=} o
   *   may: false holds a choice back until `choose` is called
   */
  function stRadios(options, o = {}) {
    const group = stEl("div", o.className || "st-seg");
    group.setAttribute("role", "radiogroup");
    let value = "";
    const buttons = options.map(([v, name]) => {
      const b = stEl("button", o.item || "st-seg-btn", o.draw ? "" : name);
      b.type = "button";
      b.setAttribute("role", "radio");
      b.setAttribute("data-value", v);
      if (o.draw) o.draw(b, v);
      const choose = () => {
        group.value = v;
        group.dispatchEvent(new Event("change"));
      };
      b.addEventListener("click", () => {
        if (v !== value && (!o.may || o.may(v, choose))) choose();
      });
      group.appendChild(b);
      return b;
    });
    Object.defineProperty(group, "value", {
      get: () => value,
      set(v) {
        value = String(v);
        const on = buttons.find((b) => b.getAttribute("data-value") === value);
        for (const b of buttons) {
          b.setAttribute("aria-checked", b === on ? "true" : "false");
          b.tabIndex = b === (on || buttons[0]) ? 0 : -1;
        }
      },
    });
    group.addEventListener("keydown", (ev) => {
      const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[ev.key];
      const at = buttons.indexOf(document.activeElement);
      if (!step || at < 0) return;
      ev.preventDefault();
      buttons[(at + step + buttons.length) % buttons.length].focus();
    });
    group.value = "";
    return group;
  }

  /** The button was off while its work ran and lost the focus: it gets it back, unless the person has moved on. */
  function stRefocus(button) {
    const at = document.activeElement;
    if (!at || at === document.body) button.focus();
  }

  /** A row of buttons under a form, with the line that says how it went. */
  function stActions(host) {
    const row = stEl("div", "st-actions");
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    host.appendChild(row);
    host.appendChild(status);
    return { row, status };
  }

  /** Whether nothing above `node` hides it. @param {any} node */
  function stOnScreen(node) {
    for (let n = node; n; n = n.parentNode) if (n.hidden) return false;
    return true;
  }

  /**
   * A button that asks once more, in place, before it does what it says.
   * `question` may be a function: asked when the button is pressed. `back` takes
   * the question away unanswered.
   */
  function stConfirm(label, question, onYes) {
    const node = stEl("span", "st-confirm");
    let release = () => {};
    const back = () => {
      release();
      node.textContent = "";
      node.appendChild(button);
    };
    const button = stButton(label, () => {
      node.textContent = "";
      const yes = stButton(label, () => {
        back();
        onYes();
      }, "danger");
      yes.setAttribute("data-yes", "");
      const no = stButton(i18n("start.cancel"), () => (back(), button.focus()));
      node.append(stEl("span", "", typeof question === "function" ? question() : question), yes, no);
      release = stCloser(() => (back(), button.focus()), node);
      // On the way back: the key that asked the question can still be down.
      no.focus();
    }, "danger");
    node.appendChild(button);
    return { node, button, back };
  }

  /** A button that is a drawing; `label` is its name for everyone else. */
  function stIconButton(icon, label, onClick) {
    const b = stButton("", onClick, "icon");
    b.innerHTML = orchIconMarkup(icon, { size: "md" });
    b.title = label;
    b.setAttribute("aria-label", label);
    return b;
  }

  /**
   * Ask in a place of its own before doing something, and give the focus back.
   * @param {any} slot an empty node, hidden until there is a question
   * @param {any} question a node @param {string} label the yes
   * @param {any} back what gets the focus after a no @param {() => void} onYes
   * @param {string=} kind the yes button's
   */
  function stAsk(slot, question, label, back, onYes, kind = "primary") {
    if (!slot.hidden) return;
    let release = () => {};
    const close = () => {
      release();
      slot.textContent = "";
      slot.hidden = true;
    };
    const no = () => (close(), back.focus());
    const yes = stButton(label, () => (no(), onYes()), kind);
    yes.setAttribute("data-yes", "");
    const cancel = stButton(i18n("start.cancel"), no);
    const row = stEl("div", "st-ask-row");
    row.append(cancel, yes);
    slot.append(question, row);
    slot.hidden = false;
    release = stCloser(no, slot);
    // On the way back: the key that asked the question can still be down.
    cancel.focus();
  }

  /**
   * A button that opens a list of actions under it.
   * @param {any} button @param {() => [string, string, () => void, string?][]} items
   *   data-act, label, what it does, "danger"; read each time it opens
   * @returns {any} the node to put on the page
   */
  function stMenu(button, items) {
    const node = stEl("span", "st-menu-at");
    node.appendChild(button);
    button.setAttribute("aria-haspopup", "menu");
    button.setAttribute("aria-expanded", "false");
    let menu = null;
    let release = () => {};
    const outside = (ev) => node.contains(ev.target) || close();
    function close() {
      if (!menu) return;
      menu.remove();
      menu = null;
      release();
      button.setAttribute("aria-expanded", "false");
      document.removeEventListener("pointerdown", outside);
    }
    const back = () => (close(), button.focus());
    button.addEventListener("click", () => {
      if (menu) return back();
      menu = stEl("div", "st-menu");
      menu.setAttribute("role", "menu");
      menu.setAttribute("aria-label", button.getAttribute("aria-label") || button.textContent);
      for (const [act, label, run, kind] of items()) {
        const b = stEl("button", "st-menu-item" + (kind ? " st-menu-" + kind : ""), label);
        b.type = "button";
        b.setAttribute("role", "menuitem");
        b.setAttribute("tabindex", "-1");
        b.setAttribute("data-act", act);
        b.addEventListener("click", () => (back(), run()));
        menu.appendChild(b);
      }
      menu.addEventListener("keydown", (ev) => {
        const all = Array.from(menu.children);
        const at = all.indexOf(document.activeElement);
        // The key that opened the menu, still held, presses nothing in it.
        if (ev.repeat && (ev.key === "Enter" || ev.key === " ")) return ev.preventDefault();
        if (ev.key === "Tab") return close();
        const to = { ArrowDown: (at + 1) % all.length, ArrowUp: (at - 1 + all.length) % all.length, Home: 0, End: all.length - 1 }[ev.key];
        if (to === undefined) return;
        ev.preventDefault();
        all[to].focus();
      });
      node.appendChild(menu);
      release = stCloser(back, menu);
      button.setAttribute("aria-expanded", "true");
      document.addEventListener("pointerdown", outside);
      menu.children[0].focus();
      if (menu.scrollIntoView) menu.scrollIntoView({ block: "nearest" });
    });
    return node;
  }
  // The settings window: the state the pages read, the save and its answer, the
  // categories, the search, Escape, and which page is open and where it was
  // scrolled. What the pages are is list.js; a page is one file (pages-*.js).

  const st = {
    /** The core's settings, as SettingsHost sends them. @type {any} */
    state: null,
    /** @type {any} */
    catalog: null,
    /** What the page around says of the built-in browser (pages-browser.js). @type {any} */
    browser: null,
    /** What it says of the application's own settings (pages-general.js and its kin). @type {any} */
    app: null,
    /** What the parent knows: the project, the turn, the trust, what this core lacks. @type {any} */
    host: { project: true, missing: [], trust: null, turnRunning: false },
    workspace: { name: "", path: "" },
    drafts: new Map(),
    /** "" for no server asked yet, "*" for all, or one provider's key. */
    probed: "",
    fields: new Map(),
    /** rid -> what waits for the answer */
    pending: new Map(),
    seq: 0,
    pages: [],
    current: "",
    query: "",
    /** Open questions and lists, the last opened on top: what Escape closes first. */
    closers: [],
    /** A navigation asked for before its page could be shown. */
    wanted: "",
    /** A provider to open, asked for before its row was there. */
    provider: "",
  };

  /** The names other parts of the app use for a page. */
  const ST_ALIASES = { models: "providers", agent: "agents", tools: "plugins", mcp: "plugins", skills: "plugins" };

  /** @param {string} id */
  const stNode = (id) => document.getElementById(id);

  /**
   * Send what the core has to do, and say in `status` how it went.
   * @param {Record<string, unknown>} message
   * @param {{status?: any, button?: any, done?: () => void, failed?: (error: string) => void, quiet?: boolean, refused?: string}=} o
   *   refused: the words for a failure, when "not saved" is not what happened.
   */
  function stSend(message, o = {}) {
    const rid = ++st.seq;
    st.pending.set(rid, o);
    if (o.status && !o.quiet) stSay(o.status, i18n("st.saving"), "busy");
    if (o.button) o.button.disabled = true;
    vscode.postMessage({ ...message, rid });
    return rid;
  }

  /** @param {any} msg */
  function stSettled(msg) {
    const o = st.pending.get(msg.rid);
    if (!o) return;
    st.pending.delete(msg.rid);
    if (o.button) o.button.disabled = false;
    if (msg.ok) {
      if (o.status && !o.quiet) stSay(o.status, i18n(msg.turnRunning ? "st.saved_next_turn" : "st.saved"), "ok");
      if (o.done) o.done();
    } else {
      if (o.status) stSay(o.status, i18n(o.refused || "st.not_saved", { detail: msg.error || "" }), "error");
      else stToast(String(msg.error || ""), "error");
      if (o.failed) o.failed(msg.error || "");
    }
  }

  /** @param {string} text @param {string=} kind */
  function stToast(text, kind) {
    if (!text) return;
    const host = stNode("st-toasts");
    for (const t of Array.from(host.children)) if (t.getAttribute("data-msg") === text) t.remove();
    while (host.children.length >= 3) host.children[0].remove();
    const t = stEl("div", "st-toast st-" + (kind || "info"));
    t.setAttribute("data-msg", text);
    const close = stButton("×", () => t.remove(), "quiet");
    close.setAttribute("aria-label", i18n("set.toast.close"));
    t.append(stEl("span", "", text), close);
    host.appendChild(t);
    setTimeout(() => t.remove(), 9000);
  }

  function stNotice(text) {
    const n = stNode("st-notice");
    n.textContent = text || "";
    n.hidden = !text;
  }

  // ---- what Escape closes ------------------------------------------------

  /**
   * For what is laid over a page: a question, a list to pick from. A form that
   * is open is part of its page.
   * @param {() => void} close @param {any} node what Escape would take away
   * @returns {() => void} takes it off the list
   */
  function stCloser(close, node) {
    const entry = { close, node };
    st.closers.push(entry);
    return () => {
      const at = st.closers.indexOf(entry);
      if (at >= 0) st.closers.splice(at, 1);
    };
  }

  function stEscape() {
    // Only what can be seen: not a list left open on a page that was left.
    for (let i = st.closers.length - 1; i >= 0; i--) {
      if (stOnScreen(st.closers[i].node)) return st.closers.splice(i, 1)[0].close();
    }
    if (st.query) return stSearch("");
    vscode.postMessage({ type: "backToChat" });
  }

  // ---- pages --------------------------------------------------------------

  /**
   * A page about the application: built once the page around the frame has said
   * how things stand (st.app).
   * @param {any} page `rows` puts its rows into the page and returns what draws them anew
   */
  function stAppPage(page) {
    return {
      scope: "app",
      ...page,
      build(host) {
        let update = null;
        return () => {
          if (!st.app) return;
          if (!update) update = page.rows(host) || (() => {});
          update();
        };
      },
    };
  }

  /** One of the application's settings, kept as soon as it is changed. */
  const stAppSetting = (card, key, o) =>
    stSetting(card, { key: "app:" + key, scope: "app", save: (value) => ({ type: "app", act: "set", key, value }), ...o });

  /** A page this core has every method of. */
  const stShown = (page) => !(page.needs || []).some((m) => st.host.missing.includes(m));

  /** Built once per language and project; hidden, not dropped, on leaving. */
  function stBuild() {
    const host = stNode("st-pages");
    host.textContent = "";
    st.fields.clear();
    st.closers.length = 0;
    for (const page of st.pages) {
      const scroll = stEl("div", "st-scroll");
      scroll.setAttribute("data-page", page.id);
      scroll.hidden = true;
      const box = stEl("div", "st-page");
      const head = stEl("header", "st-head");
      head.appendChild(stEl("h1", "", i18n(page.title)));
      page.said = stEl("span", "st-head-scope");
      head.appendChild(page.said);
      const reload = stButton(i18n("set.reload_all"), () => vscode.postMessage({ type: "reload" }), "quiet");
      reload.setAttribute("data-act", "reload");
      if (page.scope !== "app") head.appendChild(reload);
      // A fieldset: without a project, or before its core has answered, every
      // control of the page is off at once.
      const body = stEl("fieldset", "st-fields");
      const why = stEl("p", "st-why");
      why.hidden = true;
      box.append(head, why, body);
      scroll.appendChild(box);
      host.appendChild(scroll);
      scroll.addEventListener("scroll", () => (page.at = scroll.scrollTop));
      page.scroll = scroll;
      page.box = box;
      page.head = head;
      page.tools = [];
      page.off = false;
      page.body = body;
      page.why = why;
      page.update = page.build(body) || (() => {});
    }
    stRender();
  }

  /** Everything on screen, from the state as it is now. */
  function stRender() {
    for (const page of st.pages) {
      if (!page.body) continue;
      const project = page.scope !== "app";
      const why = !project ? "" : !st.host.project ? i18n("st.no_project") : !st.state ? i18n("st.waiting") : "";
      page.body.disabled = Boolean(why);
      // The buttons in the head are outside the fieldset.
      if (page.off !== Boolean(why)) for (const b of page.tools) b.disabled = Boolean(why);
      page.off = Boolean(why);
      // Without a project there is nothing to show: the reason stands alone.
      page.body.hidden = project && !st.host.project;
      page.why.textContent = why;
      page.why.hidden = !why;
      page.update();
      stScopeOf(page);
    }
    for (const field of st.fields.values()) field.refresh();
    stNav();
    const shown = st.pages.filter(stShown);
    const wanted = st.wanted && shown.find((p) => p.id === st.wanted);
    if (wanted) {
      st.wanted = "";
      stOpen(wanted.id);
    } else {
      stOpen(shown.some((p) => p.id === st.current) ? st.current : (shown[0] || {}).id);
    }
    if (st.query) stSearch(st.query);
    stGoProvider();
  }

  /** A button of a page, in line with its heading. */
  function stHeadTool(page, button) {
    const reload = page.head.querySelector('[data-act="reload"]');
    page.head.insertBefore(button, reload);
    page.tools.push(button);
  }

  /** When every row of a page belongs to one place, its head says it for them. */
  function stScopeOf(page) {
    const tags = Array.from(page.box.querySelectorAll(".st-scope"));
    // The project may have been named since its rows were drawn.
    for (const t of tags) t.textContent = stScopeWord(t.getAttribute("data-scope"));
    // Of a page in tabs the open one counts: the other's rows are not on screen.
    const shown = page.part ? tags.filter((t) => page.part().contains(t)) : tags;
    const found = new Set(shown.map((t) => t.getAttribute("data-scope")));
    const one = found.size === 1 ? [...found][0] : page.scope === "app" ? "app" : "";
    page.box.classList.toggle("st-one-scope", Boolean(one));
    const away = page.scope !== "app" && !st.host.project;
    page.said.textContent = !one || away ? "" : stScopeWord(one);
  }

  /**
   * The titled sections of the open page, under it in the menu. A list that
   * still says the same is left alone, with the focus that may be on it.
   */
  function stSections() {
    const nav = stNode("st-nav");
    const old = nav.querySelector(".st-sects");
    const page = st.pages.find((p) => p.id === st.current);
    const item = page && page.body && nav.querySelector(`[data-go="${page.id}"]`);
    const titles = item ? Array.from(page.body.querySelectorAll(".st-sect-title")).filter(stOnScreen) : [];
    const sig = titles.length < 2 ? "" : JSON.stringify([page.id, titles.map((t) => t.textContent)]);
    if (old && old.getAttribute("data-sig") === sig) return;
    const at = old ? Array.from(old.children).indexOf(document.activeElement) : -1;
    if (old) old.remove();
    if (!sig) return;
    const list = stEl("div", "st-sects");
    list.setAttribute("data-sig", sig);
    titles.forEach((_, i) => {
      const b = stEl("button", "st-nav-item", titles[i].textContent);
      b.type = "button";
      b.setAttribute("data-sect", "");
      b.addEventListener("click", () => {
        const title = Array.from(page.body.querySelectorAll(".st-sect-title")).filter(stOnScreen)[i];
        if (!title) return;
        title.setAttribute("tabindex", "-1");
        title.scrollIntoView({ block: "start" });
        title.focus();
      });
      list.appendChild(b);
    });
    item.parentNode.appendChild(list);
    if (at >= 0 && list.children[at]) list.children[at].focus();
  }

  function stNav() {
    const nav = stNode("st-nav");
    const groups = [];
    for (const page of st.pages.filter(stShown)) {
      let g = groups.find((x) => x.id === page.category);
      if (!g) groups.push((g = { id: page.category, pages: [] }));
      g.pages.push(page);
    }
    stKeyed(
      nav,
      groups,
      (g) => g.id,
      (g) => {
        const node = stEl("div", "st-group");
        node.append(stEl("div", "st-cap"), stEl("div", "st-group-pages"));
        return node;
      },
      (node, g) => {
        node.children[0].textContent = i18n("st.group." + g.id);
        stKeyed(
          node.children[1],
          g.pages,
          (p) => p.id,
          (p) => {
            // The button, and room under it for the page's sections.
            const entry = stEl("div", "st-nav-entry");
            const b = stEl("button", "st-nav-item");
            b.type = "button";
            b.setAttribute("data-go", p.id);
            const ico = stEl("span", "st-ico");
            ico.innerHTML = orchIconMarkup(p.icon, { size: "sm" });
            b.append(ico, stEl("span", "st-nav-label"));
            b.addEventListener("click", () => {
              stSearch("");
              stOpen(p.id);
            });
            entry.appendChild(b);
            return entry;
          },
          (entry, p) => {
            const b = entry.children[0];
            b.children[1].textContent = i18n(p.title);
            b.title = i18n(p.title);
            b.setAttribute("aria-current", p.id === st.current ? "page" : "false");
          }
        );
      }
    );
  }

  /** @param {string} id */
  function stOpen(id) {
    const page = st.pages.find((p) => p.id === id);
    if (!page || !page.scroll) return;
    const moved = st.current !== id;
    st.current = id;
    for (const p of st.pages) if (p.scroll) p.scroll.hidden = p !== page || Boolean(st.query);
    if (moved) page.scroll.scrollTop = page.at || 0;
    stNode("st-nav")
      .querySelectorAll("[data-go]")
      .forEach((b) => b.setAttribute("aria-current", b.getAttribute("data-go") === id ? "page" : "false"));
    // In a narrow window the pages are one line that scrolls: keep the open one on it.
    const item = moved && stNode("st-nav").querySelector('[aria-current="page"]');
    if (item && item.scrollIntoView) item.scrollIntoView({ block: "nearest", inline: "nearest" });
    stSections();
  }

  /** @param {string} name a page's id, or an older name of it */
  function stNavigate(name) {
    const id = ST_ALIASES[name] || name;
    const page = st.pages.find((p) => p.id === id);
    if (!page) return;
    if (page.goTab) page.goTab(name);
    stSearch("");
    if (page.scroll && stShown(page)) stOpen(id);
    else st.wanted = id;
  }

  /**
   * Open the provider asked for, once there are rows to find it among. The key
   * is compared with the rows' own, never put into a selector; one that no row
   * has leaves the person at the section.
   */
  function stGoProvider() {
    if (!st.provider || !stProviders().length) return;
    const wanted = "provider:" + st.provider;
    const page = st.pages.find((p) => p.id === "providers");
    if (!page || !page.body || !stShown(page)) return;
    st.provider = "";
    const row = Array.from(page.body.querySelectorAll("[data-row]")).find((n) => n.getAttribute("data-row") === wanted);
    if (!row) return;
    row.stOpen();
    stGoTo(page.id, row);
  }

  // ---- search -------------------------------------------------------------

  /** By name, hint, page and category, in the language on screen. */
  function stFind(query) {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    const found = [];
    for (const page of st.pages.filter((p) => stShown(p) && (st.host.project || p.scope === "app"))) {
      const where = i18n("st.group." + page.category) + " › " + i18n(page.title);
      for (const row of page.body.querySelectorAll("[data-row]")) {
        const name = row.querySelector(".st-row-name");
        if (!name) continue;
        const hint = row.querySelector(".st-row-hint");
        const text = [name.textContent, hint ? hint.textContent : "", where].join(" ").toLowerCase();
        if (words.every((w) => text.includes(w))) found.push({ page, row, name: name.textContent, where });
      }
    }
    return found;
  }

  function stSearch(query) {
    st.query = query;
    const input = stNode("st-search");
    if (input.value !== query) input.value = query;
    const results = stNode("st-results");
    results.textContent = "";
    results.hidden = !query;
    for (const p of st.pages) if (p.scroll) p.scroll.hidden = Boolean(query) || p.id !== st.current;
    // The sections are of a page on screen; results stand in its place.
    stSections();
    if (!query) return;
    const box = stEl("div", "st-page");
    const found = stFind(query);
    if (!found.length) box.appendChild(stEl("p", "st-why", i18n("st.search_none", { q: query })));
    else {
      const card = stEl("div", "st-card");
      for (const hit of found) {
        const b = stEl("button", "st-result");
        b.type = "button";
        b.append(stEl("span", "st-row-name", hit.name), stEl("span", "st-row-hint", hit.where));
        b.addEventListener("click", () => stGoTo(hit.page.id, hit.row));
        card.appendChild(b);
      }
      box.appendChild(card);
    }
    results.appendChild(box);
  }

  /** Open a page at one of its rows. */
  function stGoTo(pageId, row) {
    stSearch("");
    stOpen(pageId);
    for (let n = row; n; n = n.parentNode) if (n.hidden && n.stOpen) n.stOpen();
    row.scrollIntoView({ block: "center" });
    row.classList.add("st-found");
    setTimeout(() => row.classList.remove("st-found"), 1600);
    // A field, or the row itself: never a button, which the key that brought the
    // person here could press.
    const field = Array.from(row.querySelectorAll("input, select, textarea")).find(stOnScreen);
    if (!field) row.setAttribute("tabindex", "-1");
    (field || row).focus();
  }

  // ---- the parent's messages ----------------------------------------------

  function stLanguage() {
    const raw = typeof window !== "undefined" ? window.__ORCH_LANG : "";
    setUiLang(typeof raw === "string" ? raw : "");
    applyStaticI18n();
  }

  /** @param {any} msg */
  function stReceive(msg) {
    switch (msg.type) {
      case "state":
        st.state = msg;
        st.catalog = msg.providerCatalog || st.catalog;
        if (msg.providerCatalog) st.probed = "";
        // What was sent gives way to the core's word once its save is answered.
        for (const f of st.fields.values()) if (f.settled) f.sent = f.settled = undefined;
        stNotice("");
        stRender();
        return;
      case "providerCatalog":
        st.catalog = msg.catalog || st.catalog;
        // Whose servers have answered; the catalogue of a state asked none.
        st.probed = msg.probeKey || "*";
        stRender();
        return;
      case "host":
        st.host = { ...st.host, ...msg.host };
        stRender();
        return;
      case "browserState":
        st.browser = msg.browser;
        for (const f of st.fields.values()) if (f.settled && f.key.startsWith("browser:")) f.sent = f.settled = undefined;
        stRender();
        return;
      case "appState":
        st.app = msg.app;
        for (const f of st.fields.values()) if (f.settled && f.key.startsWith("app:")) f.sent = f.settled = undefined;
        stRender();
        return;
      case "settled":
        stSettled(msg);
        return;
      case "error":
        stNotice(String(msg.message || ""));
        return;
      case "toast":
        // A save says how it went in its own row, and a server why it is down.
        if (msg.key === "set.note.mcp_warnings") return;
        if (msg.kind === "info" || msg.kind === "error") stToast(msg.key ? i18n(msg.key, msg.params) : String(msg.message || ""), msg.kind);
        return;
      case "navigate":
        st.provider = typeof msg.provider === "string" ? msg.provider : "";
        stNavigate(String(msg.section || ""));
        stGoProvider();
        return;
      case "opened": {
        const page = st.pages.find((p) => p.id === st.current);
        // Just brought to a row: the focus and the scroll are where they belong.
        if (page && page.scroll && page.scroll.querySelector(".st-found")) return;
        if (page && page.scroll) page.scroll.scrollTop = page.at || 0;
        const item = stNode("st-nav").querySelector(`[data-go="${st.current}"]`);
        if (item) item.focus();
        return;
      }
      case "openExternalFromFrame":
        if (/^https?:\/\//i.test(String(msg.url))) window.open(msg.url, "_blank", "noopener,noreferrer");
        return;
      case "workspace": {
        // Every project page is one project's: what was typed for another one
        // must not be saved into this one.
        const path = String(msg.path || "");
        const other = st.workspace.path && path !== st.workspace.path;
        st.workspace = { name: String(msg.name || ""), path };
        const name = stNode("st-ws-name");
        name.textContent = st.workspace.name || "—";
        name.title = path;
        // The heads name the project; the first one comes after they are drawn.
        for (const page of st.pages) if (page.box) stScopeOf(page);
        if (other) {
          st.drafts.clear();
          st.pending.clear();
          st.state = null;
          st.catalog = null;
          st.probed = "";
          st.host = { ...st.host, project: true, missing: [], trust: null };
          stNotice("");
          stBuild();
        }
        return;
      }
      case "theme":
        stSetTheme(msg.theme);
        return;
      case "scale":
        stSetScale(msg.scale);
        return;
      case "language":
        window.__ORCH_LANG = typeof msg.lang === "string" ? msg.lang : "";
        stLanguage();
        stBuild();
        return;
      case "indexBusy":
      case "indexActionResult":
      case "modelsBusy":
      case "mcpTestResult":
      case "mcpSignIn":
      case "mcpSearchResult":
        for (const page of st.pages) if (page.on && page.on[msg.type]) page.on[msg.type](msg);
        return;
    }
  }

  /** @param {any[]} pages */
  function stStart(pages) {
    st.pages = pages;
    st.current = pages[0].id;
    window.addEventListener("message", (event) => {
      // Only the page around the frame: it is the one that speaks for the core.
      if (!event || event.source !== window.parent || event.origin !== window.location.origin) return;
      const msg = event && event.data;
      if (msg && typeof msg === "object") stReceive(msg);
    });
    stNode("st-search-ico").innerHTML = orchIconMarkup("search", { size: "sm" });
    const search = stNode("st-search");
    search.addEventListener("input", () => stSearch(search.value));
    search.addEventListener("keydown", (ev) => {
      if (ev.key !== "Enter") return;
      // The focus moves below; the press must not follow it.
      ev.preventDefault();
      const first = stNode("st-results").querySelector(".st-result");
      if (first) first.click();
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape" || ev.isComposing) return;
      ev.preventDefault();
      stEscape();
    });
    stLanguage();
    stBuild();
    // Held by theme-boot.js until the page speaks the chosen language.
    document.documentElement.removeAttribute("data-untranslated");
    vscode.postMessage({ type: "ready" });
  }
  // Agent › Default access: the level a new chat starts with. Which chats are
  // new, and what an untrusted folder gets, is 67-chat-access.js.

  const accessPage = stAppPage({
    id: "access",
    category: "agent",
    title: "dfl.title",
    icon: "shield",
    rows(host) {
      const card = stCard(host, "");
      const LEVELS = {
        "": ["sliders", "dfl.menu", "dfl.menu_hint"],
        ask: ["access-ask", "access.ask.label", "access.ask.hint"],
        auto: ["access-auto", "access.auto.label", "access.auto.hint"],
        full: ["access-full", "access.full.label", "access.full.hint"],
      };
      /** The question about full access, while it is open. */
      let release = () => {};
      let choose = () => {};
      const level = stAppSetting(card, "access", {
        name: i18n("dfl.level"), wide: true, read: () => st.app.access, save: (value) => ({ type: "app", act: "access", level: value }),
        make: () =>
          stRadios(Object.keys(LEVELS).map((v) => [v, ""]), {
            className: "st-levels",
            item: "st-level",
            draw(button, v) {
              const [icon, name, hint] = LEVELS[v];
              const ico = stEl("span", "st-ico");
              ico.innerHTML = orchIconMarkup(icon, { size: "sm" });
              const text = stEl("span", "st-item-text");
              text.append(stEl("span", "", i18n(name)), stEl("span", "st-level-hint", i18n(hint)));
              button.append(ico, text, stEl("span", "st-level-mark"));
            },
            may(v, go) {
              leave();
              if (v !== "full") return true;
              choose = go;
              level.control.append(sure);
              release = stCloser(() => (leave(), back()), sure);
              // On the way back: the key that asked the question can still be down.
              no.focus();
              return false;
            },
          }),
      });
      const back = () => level.input.querySelector('[data-value="full"]').focus();
      const leave = () => {
        release();
        release = () => {};
        sure.remove();
      };
      const sure = stEl("div", "st-sure");
      sure.setAttribute("role", "alertdialog");
      const words = stEl("p", "", i18n("dfl.full_sure"));
      words.id = "st-access-sure";
      sure.setAttribute("aria-labelledby", words.id);
      const yes = stButton(i18n("access.confirm.yes"), () => (leave(), back(), choose()), "danger");
      yes.setAttribute("data-yes", "");
      const no = stButton(i18n("access.confirm.no"), () => (leave(), back()));
      no.setAttribute("data-no", "");
      const actions = stEl("div", "st-sure-actions");
      actions.append(no, yes);
      sure.append(words, actions);

      const about = stCard(host, i18n("dfl.about"), "st-notes");
      for (const key of ["new_only", "in_chat"]) about.append(stEl("p", "", i18n("dfl." + key)));
      const trust = stEl("p", "");
      about.append(trust, stEl("p", "", i18n("dfl.restart")));
      return () => {
        const t = st.host.trust;
        trust.textContent = t && t.enforced && !t.trusted ? i18n("dfl.trust_now", { name: st.workspace.name }) : i18n("dfl.trust");
      };
    },
  });
  // Agent › Own agents: the project's subagents, their prompt and their tools.

  const ST_TOOL_GROUPS = [
    ["fs", ["ls", "read", "glob", "write", "edit", "fs.delete", "fs.rename", "diff.preview", "ast_rename"]],
    ["search", ["grep", "symbols", "explore", "semantic_search", "repo_map"]],
    ["exec", /^bash(\.|$)/],
    ["web", ["webfetch", "websearch"]],
    ["browser", /^browser\./],
    ["lsp", /^lsp\./],
    ["git", /^git\./],
    ["github", /^gh\./],
    ["session", /^(todowrite|todoread|runtime_query|question|memory_.*)$/],
    ["tasks", /^(task_|plan_)/],
    ["other", /./],
  ];

  const stToolGroup = (name) =>
    ST_TOOL_GROUPS.find(([, m]) => (Array.isArray(m) ? m.includes(name) : m.test(name)))[0];

  const stAgents = () => (st.state && st.state.agents && st.state.agents.agents) || [];
  const stToolCatalog = () => {
    const a = (st.state && st.state.agents) || {};
    return a.availableTools || a.available_tools || [];
  };

  /**
   * The tools of one agent, by group. `saved` is its list; empty for all of
   * them. read(): "" for all, a list, null for none, which a list cannot say.
   */
  function stToolChecks(host) {
    const hint = stEl("p", "st-row-hint");
    const groups = stEl("div", "st-tools");
    host.append(hint, groups);
    let sig = "";
    const boxes = () => Array.from(groups.querySelectorAll("[data-tool]"));
    const count = () => {
      for (const g of Array.from(groups.children)) {
        const mine = Array.from(g.querySelectorAll("[data-tool]"));
        const on = mine.filter((b) => b.checked).length;
        const master = g.querySelector("[data-group]");
        master.checked = on === mine.length;
        master.indeterminate = on > 0 && on < mine.length;
        g.querySelector(".st-meta").textContent = on + "/" + mine.length;
      }
      const all = boxes();
      const on = all.filter((b) => b.checked).length;
      hint.textContent = !all.length
        ? i18n("set.agent.catalog_na")
        : on === all.length ? i18n("set.agent.tools_full", { n: all.length }) : i18n("set.agent.tools_on", { on, total: all.length });
    };
    return {
      show(saved) {
        const catalog = stToolCatalog().length ? stToolCatalog() : saved || [];
        const next = JSON.stringify([catalog, saved || []]);
        if (next === sig) return;
        sig = next;
        const moved = stMoved(groups);
        groups.textContent = "";
        const all = !saved || !saved.length;
        for (const [group] of ST_TOOL_GROUPS) {
          const mine = catalog.filter((n) => stToolGroup(n) === group).sort();
          if (!mine.length) continue;
          const box = stEl("div", "st-group-tools");
          const head = stEl("div", "st-tool-head");
          const open = stEl("button", "st-btn st-btn-quiet", i18n("st.tools." + group));
          open.type = "button";
          open.setAttribute("aria-expanded", "false");
          const body = stEl("div", "st-tool-list");
          body.hidden = true;
          open.addEventListener("click", () => {
            body.hidden = !body.hidden;
            open.setAttribute("aria-expanded", body.hidden ? "false" : "true");
          });
          const master = stSwitch(i18n("set.agent.toggle_all", { cat: i18n("st.tools." + group) }));
          master.box.setAttribute("data-group", group);
          master.box.addEventListener("change", () => {
            for (const b of Array.from(body.querySelectorAll("[data-tool]"))) b.checked = master.box.checked;
            count();
          });
          head.append(open, stEl("span", "st-meta"), master.wrap);
          for (const name of mine) {
            const row = stEl("div", "st-tool");
            const s = stSwitch(name);
            s.box.setAttribute("data-tool", name);
            s.box.checked = all || saved.includes(name);
            s.box.setAttribute("data-was", s.box.checked ? "on" : "off");
            s.box.addEventListener("change", count);
            row.append(stEl("span", "st-mono", name), s.wrap);
            body.appendChild(row);
          }
          box.append(head, body);
          groups.appendChild(box);
        }
        stMove(groups, moved);
        count();
      },
      read() {
        const all = boxes();
        const on = all.filter((b) => b.checked).map((b) => b.getAttribute("data-tool"));
        return on.length === all.length ? "" : on.length ? on : null;
      },
    };
  }

  /** One agent's form; `name` is "" for a new one. */
  function stAgentItem(name) {
    const item = stEl("div", "st-item");
    item.setAttribute("data-row", "agent:" + (name || "+new"));
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", "agent:" + name);
    const text = stEl("span", "st-item-text");
    text.append(stEl("span", "st-row-name", name || i18n("set.agent.new")), stEl("span", "st-row-hint"));
    const chev = stEl("span", "st-ico st-chev");
    chev.innerHTML = orchIconMarkup(name ? "chevron-down" : "plus", { size: "sm" });
    head.append(text, stScope(), chev);
    const body = stEl("div", "st-item-body");
    body.hidden = true;
    item.append(head, body);
    let tools = null;
    let form = null;
    const now = () => stAgents().find((a) => a.name === name) || { name: "", system_prompt: "", tools: [] };
    const id = name || "+new";

    function fill() {
      const who = stSetting(body, { key: "agentName:" + id, name: i18n("set.agent.name"), type: "text", placeholder: "reviewer", read: () => now().name });
      const prompt = stSetting(body, { key: "agentPrompt:" + id, name: i18n("set.agent.system_prompt"), type: "area", rows: 6, read: () => now().system_prompt || "" });
      const picks = stRow(body, { key: "agentTools:" + id, name: i18n("set.agent.tools"), hint: i18n("set.agent.tools_hint"), wide: true });
      tools = stToolChecks(picks.control);
      const actions = stActions(body);
      const save = stButton(i18n("set.agent.save"), () => {
        const list = tools.read();
        if (list === null) return stSay(actions.status, i18n("set.agent.need_one_tool"), "error");
        const forget = stDrafts("agentName:" + id, "agentPrompt:" + id);
        const done = () => {
          forget();
          // A new agent's form closes, unless the next one is already being typed.
          if (!name && !["agentName:", "agentPrompt:"].some((k) => st.drafts.has(k + id))) close();
        };
        const unsent = stSent(picks.control);
        stSend({ type: "upsertAgent", name: who.input.value, system_prompt: prompt.input.value, tools: list }, { button: save, status: actions.status, done, failed: unsent });
      }, "primary");
      save.setAttribute("data-act", "upsertAgent");
      if (name) {
        const remove = stConfirm(i18n("set.agent.delete"), i18n("st.confirm_delete", { name }), () =>
          stSend({ type: "deleteAgent", name }, { status: actions.status })
        );
        remove.button.setAttribute("data-act", "deleteAgent");
        actions.row.appendChild(remove.node);
      }
      actions.row.appendChild(save);
      form = { status: actions.status };
    }

    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      if (!body.hidden) return;
      if (!form) fill();
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      tools.show(now().tools);
    };
    body.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stRefresh = () => {
      const a = now();
      const n = (a.tools || []).length;
      text.children[1].textContent = name ? (n ? i18n("set.agent.tools_n", { n }) : i18n("set.agent.tools_all")) : "";
      if (form) tools.show(a.tools);
    };
    return item;
  }

  const agentsPage = {
    id: "agents",
    category: "agent",
    title: "set.agent.custom",
    icon: "mode-agent",
    needs: ["agents.list"],
    build(host) {
      const card = stCard(host, "");
      const empty = stEl("p", "st-why", i18n("set.agent.none"));
      host.insertBefore(empty, card.parentNode);
      return () => {
        const names = stAgents().map((a) => a.name);
        empty.hidden = names.length > 0;
        stKeyed(card, [...names, ""], (n) => "agent:" + n, stAgentItem, (node) => node.stRefresh());
      };
    },
  };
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
        save: save("temperature", number) });
      stSetting(card, { key: "maxTokens", name: i18n("set.prov.max_tokens"), hint: i18n("set.prov.max_tokens_hint"), type: "number", min: 0, emptyOk: true,
        read: () => llm().maxTokens || "", save: save("maxTokens", (v) => Number(v) || 0) });
      stSetting(card, { key: "timeoutS", name: i18n("set.prov.timeout"), type: "number", min: 1,
        read: () => llm().timeoutS || "", save: save("timeoutS", number) });
      stSetting(card, { key: "promptFamily", name: i18n("set.prov.prompt_family"), type: "text", placeholder: "auto / local / gpt / anthropic",
        read: () => llm().promptFamily || (st.state && st.state.prompt && st.state.prompt.promptFamily) || "",
        save: save("promptFamily") });
      stSetting(card, { key: "multimodal", name: i18n("set.prov.multimodal"), type: "switch",
        read: () => Boolean(llm().multimodal), save: save("multimodal") });
    },
  };
  // Application › Appearance: this window's look, kept on this computer. The
  // parent stores the choice and echoes it, so the chat and this frame agree.

  /** Choices of which one is checked. */
  function stChoices(host, attr, label, values, name, onPick) {
    const seg = stEl("div", "st-seg");
    seg.setAttribute("role", "radiogroup");
    seg.setAttribute("aria-label", label);
    for (const v of values) {
      const b = stEl("button", "st-seg-btn", name(v));
      b.type = "button";
      b.setAttribute("role", "radio");
      b.setAttribute(attr, v);
      b.addEventListener("click", () => onPick(v));
      seg.appendChild(b);
    }
    host.appendChild(seg);
  }

  const appearancePage = {
    id: "appearance",
    category: "application",
    title: "set.nav.appearance",
    icon: "sun",
    scope: "app",
    build(host) {
      const card = stCard(host, "");
      const theme = stRow(card, { key: "theme", name: i18n("set.appear.theme_aria"), hint: i18n("set.appear.system_hint"), scope: "app" });
      stChoices(theme.control, "data-theme-choice", i18n("set.appear.theme_aria"), ["system", "light", "dark"],
        (v) => i18n("set.appear." + v), (v) => {
          stSetTheme(v);
          vscode.postMessage({ type: "setTheme", theme: v });
        });
      const scale = stRow(card, { key: "scale", name: i18n("set.appear.scale"), hint: i18n("set.appear.scale_sub"), scope: "app", wide: true });
      stChoices(scale.control, "data-scale-choice", i18n("set.appear.scale"), ST_SCALES,
        (v) => (v === "auto" ? i18n("set.appear.auto") : v + "%"), (v) => {
          stSetScale(v);
          vscode.postMessage({ type: "setScale", scale: v });
        });
      return () => {
        theme.hint.textContent = i18n("set.appear." + stTheme + "_hint");
        // Built off the page, then marked: the rows are not there to be found before.
        for (const b of Array.from(host.querySelectorAll("[data-theme-choice]"))) {
          b.setAttribute("aria-checked", b.getAttribute("data-theme-choice") === stTheme ? "true" : "false");
        }
        for (const b of Array.from(host.querySelectorAll("[data-scale-choice]"))) {
          b.setAttribute("aria-checked", b.getAttribute("data-scale-choice") === stScale ? "true" : "false");
        }
      };
    },
  };
  // Project › Archived chats: of every project, open or not. What is done to a
  // chat is done by the menu's own calls (68-app-settings.js); a project whose
  // chats could not be read says so and is never an empty one.

  const archivePage = stAppPage({
    id: "archive",
    category: "project",
    title: "arc.title",
    icon: "archive",
    rows(host) {
      const top = stRow(stCard(host, ""), { key: "app:archive", name: i18n("arc.find"), hint: i18n("arc.hint"), scope: "app" });
      const find = stEl("input", "st-input");
      find.type = "search";
      find.setAttribute("aria-labelledby", top.name.id);
      find.setAttribute("data-archive-search", "");
      top.control.append(find);
      const none = stEl("p", "st-why");
      none.setAttribute("role", "status");
      const list = stEl("div", "");
      host.append(none, list);

      /** The chat that is leaving with the focus in it: the one after it is next. */
      let at = -1;
      const buttons = () => Array.from(list.querySelectorAll('[data-act="unarchive"]'));

      const make = (projectId) => (chat) => {
        const line = stEl("div", "st-arc");
        const send = (act, o) => stSend({ type: "app", act, project: projectId, chat: chat.id }, { quiet: true, ...o });
        const status = stEl("div", "st-status");
        status.setAttribute("role", "status");
        status.hidden = true;
        const open = stEl("button", "st-arc-open");
        open.type = "button";
        open.setAttribute("data-act", "read");
        open.append(stEl("span", "st-row-name"), stEl("span", "st-meta"));
        open.addEventListener("click", () => send("read", { status }));
        /** Said at once, and over the row once it has gone. */
        const act = (button, name, done) => {
          at = buttons().indexOf(back);
          send(name, {
            status, button,
            done: () => stSay(top.status, i18n(done, { title: line.stChat.title, project: line.stProject }), "ok"),
            failed: (why) => {
              at = -1;
              stSay(status, why, "error");
              stRefocus(button);
            },
          });
          stSay(top.status, "");
          stSay(status, i18n("arc.opening"), "busy");
        };
        const back = stButton(i18n("arc.back"), () => act(back, "unarchive", "arc.returned"));
        back.setAttribute("data-act", "unarchive");
        const drop = stConfirm(i18n("menu.delete"), () => i18n(line.stChat.working ? "arc.sure_working" : "arc.sure"), () => act(drop.button, "delete", "arc.deleted"));
        drop.button.setAttribute("data-act", "delete");
        const control = stEl("div", "st-row-control");
        control.append(back, drop.node);
        line.append(open, control, status);
        line.stDraw = (title) => {
          open.setAttribute("aria-label", i18n("arc.open", { title }));
          back.setAttribute("aria-label", i18n("arc.back_of", { title }));
          drop.button.setAttribute("aria-label", i18n("arc.delete_of", { title }));
        };
        return line;
      };

      const makeProject = (p) => {
        const sect = stEl("section", "st-sect");
        const note = stEl("div", "st-arc-note");
        const again = stButton("", () => stSend({ type: "app", act: "relist", project: p.id }, { button: again, quiet: true }));
        again.setAttribute("data-act", "relist");
        note.append(stEl("span", ""), again);
        sect.append(stEl("h2", "st-sect-title"), note, stEl("div", "st-card"));
        return sect;
      };

      const draw = () => {
        const q = find.value.trim().toLowerCase();
        const all = st.app.archive;
        const shown = all
          .map((p) => ({ ...p, hits: p.chats.filter((c) => (c.title + " " + p.name).toLowerCase().includes(q)) }))
          .filter((p) => p.hits.length || p.error || p.partial);
        stKeyed(list, shown, (p) => p.id, makeProject, (sect, p) => {
          const [title, note, card] = sect.children;
          title.textContent = p.name;
          note.hidden = !p.error && !p.partial;
          note.children[0].textContent = p.error ? i18n("arc.failed", { reason: p.error }) : i18n("arc.partial");
          note.children[1].textContent = i18n(p.error ? "arc.retry" : "arc.rest");
          card.hidden = !p.hits.length;
          stKeyed(card, p.hits, (c) => c.id, make(p.id), (line, c) => {
            line.stChat = c;
            line.stProject = p.name;
            const [name, when] = line.children[0].children;
            name.textContent = c.title;
            when.textContent = c.when;
            line.stDraw(c.title);
          });
        });
        const busy = all.some((p) => p.busy);
        const any = all.some((p) => p.chats.length);
        // Empty only when every list has been read to its end.
        const words = busy ? i18n("arc.reading") : any && q && !shown.some((p) => p.hits.length) ? i18n("st.search_none", { q: find.value.trim() }) : !any && !shown.length ? i18n("arc.none") : "";
        if (none.textContent !== words) none.textContent = words;
        none.hidden = !words;
        find.disabled = !any;
        const focus = document.activeElement;
        if (at >= 0 && (!focus || focus === document.body || !focus.isConnected)) {
          const next = buttons()[Math.min(at, buttons().length - 1)];
          if (next && !next.disabled) next.focus();
          at = -1;
        }
      };
      find.addEventListener("input", draw);
      return draw;
    },
  });
  // Application › Browser: the built-in browser of the desktop application. The
  // page around the frame keeps the settings and asks the shell
  // (66-browser-settings.js); `st.browser` is what it last said.

  const ST_CLEAR = ["history", "site", "cache", "downloads"];
  /** Hours back; 0 is all of it. */
  const ST_BACK = [1, 24, 168, 720, 0];

  /** @param {any} b st.browser @returns {string} what decides which rows there are */
  const stBrowserShape = (b) => (b ? JSON.stringify([b.desktop, b.can, b.startError]) : "");

  const browserPage = {
    id: "browser",
    category: "application",
    title: "brs.title",
    icon: "access-browser",
    scope: "app",
    build(host) {
      let shape = null;
      let update = () => {};
      return () => {
        const b = st.browser;
        if (stBrowserShape(b) !== shape) {
          shape = stBrowserShape(b);
          host.textContent = "";
          for (const key of [...st.fields.keys()]) if (key.startsWith("browser:")) st.fields.delete(key);
          update = !b ? () => {} : b.desktop ? stBrowserRows(host, b.can || {}) : stBrowserAway(host);
        }
        update();
      };
    },
  };

  /** In a plain browser: what there is in the application, with nothing to press. */
  function stBrowserAway(host) {
    host.append(stEl("p", "st-why", i18n("brs.away")));
    const list = stEl("ul", "st-br-away");
    for (const key of ["agent", "open", "local", "engine", "full", "gpc", "clear", "history", "folder", "ask"]) {
      list.append(stEl("li", "", i18n("brs." + key)));
    }
    host.append(list);
    return () => {};
  }

  /** @param {any} host @param {any} can @returns {() => void} draws what may have changed */
  function stBrowserRows(host, can) {
    const send = (msg, o) => stSend({ type: "browser", ...msg }, o);
    const set = (key) => (value) => ({ type: "browser", act: "set", key, value: typeof value === "boolean" ? (value ? "on" : "off") : value });
    const row = (card, key, type, more) =>
      stSetting(card, {
        key: "browser:" + key, name: i18n("brs." + key), hint: i18n(`brs.${key}_hint`), scope: "app", type,
        read: () => (type === "switch" ? st.browser[key] === "on" : st.browser[key]), save: set(key), ...more,
      });

    if (st.browser.startError) {
      const why = stEl("p", "");
      why.setAttribute("role", "alert");
      stSay(why, i18n("brs.not_started", { detail: st.browser.startError }), "error");
      host.append(why);
    }

    row(stCard(host, ""), "agent", "switch");

    const main = stCard(host, i18n("brs.main"));
    const places = [row(main, "open", "select"), row(main, "local", "select")];
    row(main, "engine", "select", { options: st.browser.engines });
    row(main, "full", "switch");
    if (can.gpc) row(main, "gpc", "switch");

    const data = stCard(host, i18n("brs.data"));
    if (can.clear) stBrowserClear(data, send);
    const drawHistory = stBrowserHistory(data, send);
    const drawFolder = can.downloads ? stBrowserFolder(host, send, row) : () => {};

    return () => {
      const b = st.browser;
      places.forEach((r, i) => {
        const chosen = b[i ? "local" : "open"];
        const options = [["panel", i18n("brs.place.panel")], ["system", i18n("brs.place.system")], ...b.installed.map((x) => [x.exe, x.name])];
        // Chosen once and gone since: said, not shown as another one.
        if (!options.some(([value]) => value === chosen)) options.push([chosen, i18n("brs.place.gone", { name: chosen }), true]);
        stOptions(r.input, options);
      });
      drawHistory();
      drawFolder();
    };
  }

  /** What to clear and for how long back; one question, which names it. */
  function stBrowserClear(card, send) {
    const head = stRow(card, { key: "browser:clear", name: i18n("brs.clear"), hint: i18n("brs.clear_hint"), scope: "app" });
    const form = stRow(card, { key: "browser:clear-what", name: i18n("brs.clear.what"), scope: "app", wide: true });
    form.row.hidden = true;
    form.row.stOpen = () => toggle(true);
    const boxes = ST_CLEAR.map((kind) => {
      const line = stEl("label", "st-br-kind");
      const box = stEl("input");
      box.type = "checkbox";
      box.checked = kind !== "site";
      box.setAttribute("data-kind", kind);
      const text = stEl("span", "st-row-text");
      text.append(stEl("span", "", i18n("brs.kind." + kind)), stEl("span", "st-row-hint", i18n(`brs.kind.${kind}_hint`)));
      line.append(box, text);
      form.control.append(line);
      return box;
    });
    const back = stEl("select", "st-input");
    back.setAttribute("data-hours", "");
    back.setAttribute("aria-label", i18n("brs.clear.since"));
    stOptions(back, ST_BACK.map((h) => [String(h), i18n("brs.back." + h)]));
    const kinds = () => boxes.filter((b) => b.checked).map((b) => b.getAttribute("data-kind"));
    const ask = () => {
      const names = kinds().map((k) => i18n("brs.kind." + k).toLowerCase()).join(", ");
      const what = i18n("brs.clear.sure", { what: names, since: i18n("brs.back." + back.value).toLowerCase() });
      return kinds().includes("site") ? what + " " + i18n("brs.clear.signins") : what;
    };
    const confirm = stConfirm(i18n("brs.clear.go"), ask, () => {
      send({ act: "clear", kinds: kinds(), hours: Number(back.value) }, {
        status: form.status, button: confirm.button, quiet: true,
        done: () => (stSay(form.status, i18n("brs.cleared"), "ok"), stRefocus(confirm.button)),
        failed: (error) => (stSay(form.status, i18n("brs.not_cleared", { detail: error }), "error"), stRefocus(confirm.button)),
      });
      stSay(form.status, i18n("brs.clearing"), "busy");
    });
    confirm.button.setAttribute("data-act", "browserClearGo");
    const actions = stEl("div", "st-actions st-br-go");
    actions.append(back, confirm.node);
    form.control.append(actions);
    // The question was about the choice that was there.
    for (const el of [...boxes, back]) {
      el.addEventListener("change", () => {
        confirm.back();
        confirm.button.disabled = !kinds().length;
      });
    }
    const open = stButton(i18n("brs.clear.open"), () => toggle(form.row.hidden));
    open.setAttribute("data-act", "browserClear");
    const toggle = (on) => {
      form.row.hidden = !on;
      open.setAttribute("aria-expanded", String(on));
    };
    toggle(false);
    head.control.append(open);
  }

  /** Where the panel has been: found, opened, forgotten. */
  function stBrowserHistory(card, send) {
    const head = stRow(card, { key: "browser:history", name: i18n("brs.history"), hint: i18n("brs.history_hint"), scope: "app" });
    const box = stEl("div", "st-br-history");
    const find = stEl("input", "st-input");
    find.type = "search";
    find.placeholder = i18n("brs.history.find");
    find.setAttribute("aria-label", i18n("brs.history.find"));
    find.setAttribute("data-history-search", "");
    const list = stEl("div", "st-picks");
    const none = stEl("p", "st-row-hint");
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    /** The place in the list the focus was at when its row was forgotten. */
    let at = -1;

    const clear = stConfirm(i18n("brs.history.clear"), i18n("brs.history.sure"), () =>
      send({ act: "clear", kinds: ["history"], hours: 0 }, {
        status, button: clear.button, quiet: true,
        done: () => stRefocus(clear.button),
        failed: (error) => (stSay(status, i18n("brs.not_cleared", { detail: error }), "error"), stRefocus(clear.button)),
      }));
    clear.button.setAttribute("data-act", "browserHistoryClear");
    const bar = stEl("div", "st-br-bar");
    bar.append(find, clear.node);
    box.append(bar, list, none, status);
    card.append(box);

    const make = (visit) => {
      const line = stEl("div", "st-br-visit");
      line.setAttribute("data-visit", visit.url);
      const open = stEl("button", "st-pick");
      open.type = "button";
      open.setAttribute("data-open-visit", "");
      open.append(stEl("span", "st-br-url"), stEl("span", "st-meta"));
      open.addEventListener("click", () => send({ act: "open", url: visit.url }, { status, quiet: true }));
      const drop = stButton("", () => {
        at = Array.from(list.children).indexOf(line);
        send({ act: "forget", url: visit.url }, { button: drop, status, quiet: true });
      }, "quiet");
      drop.innerHTML = orchIconMarkup("close", { size: "sm" });
      drop.setAttribute("data-forget", "");
      line.append(open, drop);
      return line;
    };
    const draw = () => {
      const all = st.browser.history;
      const q = find.value.trim().toLowerCase();
      const shown = all.filter((v) => (v.url + " " + v.title).toLowerCase().includes(q));
      stKeyed(list, shown, (v) => v.url, make, (line, v) => {
        const [url, when] = line.children[0].children;
        url.textContent = v.url;
        line.children[0].title = v.url;
        when.textContent = v.at ? new Date(v.at).toLocaleString(currentUiLang(), { dateStyle: "short", timeStyle: "short" }) : "";
        const name = i18n("brs.history.forget", { url: v.url });
        line.children[1].title = name;
        line.children[1].setAttribute("aria-label", name);
      });
      none.textContent = !all.length ? i18n("brs.history.none") : shown.length ? "" : i18n("st.search_none", { q: find.value.trim() });
      none.hidden = !none.textContent;
      bar.hidden = !all.length;
      if (at >= 0 && !list.contains(document.activeElement)) {
        const next = list.children[Math.min(at, list.children.length - 1)];
        (next ? next.children[1] : show).focus();
      }
      at = -1;
    };
    find.addEventListener("input", draw);
    const show = stButton(i18n("brs.history.show"), () => toggle(box.hidden));
    show.setAttribute("data-act", "browserHistory");
    const toggle = (on) => {
      box.hidden = !on;
      show.textContent = i18n(on ? "brs.history.hide" : "brs.history.show");
      show.setAttribute("aria-expanded", String(on));
    };
    toggle(false);
    head.control.append(show);
    return draw;
  }

  /** The folder, and whether to ask every time. @returns {() => void} */
  function stBrowserFolder(host, send, row) {
    const card = stCard(host, i18n("brs.downloads"));
    const folder = stRow(card, { key: "browser:folder", name: i18n("brs.folder"), hint: " ", scope: "app" });
    const act = (label, name, msg) => {
      const b = stButton(i18n(label), () => send(msg, { button: b, status: folder.status, quiet: true }));
      b.setAttribute("data-act", name);
      folder.control.append(b);
      return b;
    };
    const reset = act("brs.folder.reset", "browserFolderReset", { act: "set", key: "folder", value: "" });
    act("brs.folder.change", "browserFolder", { act: "folder" });
    row(card, "ask", "switch");
    let said = "";
    return () => {
      const { folder: path, folderError } = st.browser;
      folder.hint.textContent = path || i18n("brs.folder.system");
      reset.hidden = !path;
      // Only when it changes: the line also says how the last choice went.
      if (folderError !== said) {
        said = folderError;
        stSay(folder.status, said ? i18n("brs.folder.bad", { detail: said }) : "", "error");
      }
    };
  }
  // Application › General: the language, what a project opens with, the key that
  // sends. The page around the frame keeps them (68-app-settings.js); `st.app`
  // is what it last said. "general" is taken: to the rest of the application it
  // means the settings wherever they were left.

  const generalPage = stAppPage({
    id: "common",
    category: "application",
    title: "gen.title",
    icon: "gear",
    rows(host) {
      const main = stCard(host, "");
      // A language names itself in its own language.
      stSetting(main, {
        key: "uiLanguage", name: i18n("set.lang.title"), hint: i18n("set.lang.hint"), scope: "app", type: "select",
        options: [["", i18n("set.lang.auto")], ...UI_LANGUAGES.map((l) => [l.id, l.label])],
        read: () => (typeof window.__ORCH_LANG === "string" ? window.__ORCH_LANG : ""),
        // Kept, it comes back as the window's language, and the pages are built anew in it.
        save: (lang) => ({ type: "setLanguage", lang }),
      });
      stAppSetting(main, "start", {
        name: i18n("gen.start"), hint: i18n("gen.start_hint"), read: () => st.app.start,
        make: () => stRadios([["new", i18n("gen.start.new")], ["last", i18n("gen.start.last")]]),
      });

      const field = stCard(host, i18n("gen.field"));
      const send = stAppSetting(field, "send", {
        name: i18n("gen.send"), hint: " ", read: () => st.app.send.value,
        make: () => stRadios([["enter", "Enter"], ["ctrl", st.app.send.ctrl]]),
      });
      return () => {
        send.hint.textContent = i18n("gen.send_hint", { keys: st.app.send.line });
      };
    },
  });
  // Project › Index: the code graph and the embeddings, what goes into them.

  const ST_STATS = [
    ["files", "files"], ["nodes", "symbols"], ["edges", "links"], ["embeddings", "embeddings"],
    ["funcs", "functions"], ["types", "types"], ["tests", "tests"], ["packages", "packages"],
  ];

  const stIndex = () => (st.state && st.state.index) || {};

  /**
   * What index.configure is sent: the excluded folders, which it replaces whole,
   * and the one value that was changed. The core keeps what a save leaves out; sending a value this page could not read would overwrite it.
   */
  function stIndexMessage(over) {
    const ix = stIndex();
    const value = (key, fallback) => (st.fields.has(key) ? st.fields.get(key).value() : fallback);
    return {
      type: "saveIndex",
      excludeDirs: value("excludeDirs", (ix.excludeDirs || []).join("\n")),
      ...over,
    };
  }

  const indexPage = {
    id: "index",
    category: "project",
    title: "st.page.index",
    icon: "graph",
    needs: ["index.status"],
    on: {
      indexBusy: (msg) => stSay(indexPage.out, msg.busy ? msg.message || i18n("turn.working") : "", "busy"),
      indexActionResult: (msg) => {
        if (msg.action === "embed" && msg.result) stSay(indexPage.out, i18n("set.index.embed_result", msg.result), "ok");
        if (msg.action === "rebuild" && msg.graph) stSay(indexPage.out, i18n("set.index.graph_result", msg.graph), "ok");
      },
    },
    build(host) {
      const card = stCard(host, i18n("st.index.graph"));
      const stats = stEl("div", "st-stats");
      const cells = ST_STATS.map(([field, label]) => {
        const cell = stEl("div", "st-stat");
        const value = stEl("span", "st-stat-val", "—");
        cell.append(value, stEl("span", "st-row-hint", i18n("set.index.stat." + label)));
        stats.appendChild(cell);
        return [field, value];
      });
      const langs = stEl("p", "st-row-hint");
      const graph = stEl("p", "st-row-hint");
      const embed = stEl("p", "st-row-hint");
      const info = stEl("div", "st-row st-row-wide");
      info.setAttribute("data-row", "indexStats");
      info.append(stEl("span", "st-row-name", i18n("set.nav.index")), stScope(), stats, langs, graph, embed);
      card.appendChild(info);
      const actions = stActions(card);
      const out = actions.status;
      indexPage.out = out;
      const action = (label, message, busy) => {
        const b = stButton(i18n(label), () => {
          stSend(message, { button: b, status: out, quiet: true });
          if (busy) stSay(out, i18n(busy), "busy");
        });
        b.setAttribute("data-act", message.type);
        actions.row.appendChild(b);
      };
      action("set.index.rebuild", { type: "rebuildGraph" }, "set.index.rebuilding");
      action("set.index.run_embed", { type: "runEmbed", rebuild: false }, "set.index.embedding");
      const open = stButton(i18n("set.index.open_graph"), () => vscode.postMessage({ type: "openGraphViewer" }), "quiet");
      open.setAttribute("data-act", "openGraphViewer");
      actions.row.appendChild(open);

      const scope = stCard(host, i18n("set.index.scope"));
      const number = (key, label, read, hint) =>
        stSetting(scope, { key, name: i18n(label), hint, type: "number", min: 1, read,
          save: (v) => stIndexMessage({ [key]: Number(v) }) });
      stSetting(scope, { key: "excludeDirs", name: i18n("set.index.exclude"), type: "area", rows: 5,
        placeholder: ".git\nnode_modules", read: () => (stIndex().excludeDirs || []).join("\n"),
        save: (v) => stIndexMessage({ excludeDirs: v }) });
      number("contextLimitKB", "set.index.ctx_limit", () => stIndex().contextLimitKB || "");
      number("limitsMaxFiles", "set.index.max_files", () => (stIndex().limits && stIndex().limits.max_files) || "");

      const semantic = stCard(host, i18n("set.index.semantic"));
      stSetting(semantic, { key: "embedBatchSize", name: i18n("set.index.batch"), type: "number", min: 1,
        read: () => (stIndex().embed && stIndex().embed.batch_size) || "",
        save: (v) => stIndexMessage({ embedBatchSize: Number(v) }) });
      stSetting(semantic, { key: "semanticAutoExplore", name: i18n("set.index.auto_explore"), type: "switch",
        read: () => !stIndex().embed || stIndex().embed.semantic_auto_explore !== false,
        save: (v) => stIndexMessage({ semanticAutoExplore: v }) });

      return () => {
        const g = stIndex().graph || {};
        for (const [field, value] of cells) value.textContent = g.available ? String(Number(g[field]) || 0) : "—";
        const found = Object.entries((g.available && g.langs) || {}).filter(([, n]) => Number(n) > 0);
        const total = found.reduce((sum, [, n]) => sum + Number(n), 0);
        langs.textContent = found
          .sort((a, b) => Number(b[1]) - Number(a[1]))
          .slice(0, 6)
          .map(([name, n]) => `${name} ${Math.round((Number(n) / total) * 100)}%`)
          .join(" · ");
        const missing = g.missing_embeddings || 0;
        const path = g.db_path || ".orchestra/ckg.db";
        graph.textContent = !g.available
          ? i18n("set.index.no_ckg")
          : missing > 0 ? i18n("set.index.need_embed", { n: missing, path }) : i18n("set.index.graph_ready", { path });
        const e = stIndex().embed || {};
        embed.textContent = !e.model
          ? i18n("st.index.no_embed_model")
          : e.provider ? i18n("set.index.embed_model_via", e) : i18n("set.index.embed_model", e);
      };
    },
  };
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
  // Integrations › Plugins, what can be added: the list that comes with the
  // program, in groups, and the page of one entry. A card only shows; the one
  // way to a start is stAddServer, and it is pressed under the words that say
  // what will run.

  const ST_PLUGIN_GROUPS = ["popular", "dev", "data", "web", "docs", "design", "watch"];
  /** How many cards a group shows until its head is pressed. */
  const ST_GROUP_SHOWS = 6;

  const stCatalogue = () => ((st.state && st.state.mcpCatalog && st.state.mcpCatalog.entries) || []).filter((e) => e.name || e.id);
  const stEntryId = (e) => String(e.id || e.name);
  const stEntryName = (e) => String(e.name || e.id);
  const stEntryTitle = (e) => String(e.title || e.name || e.id);

  /** What an entry says in the window's language: a text or a list of them. */
  function stInLanguage(said) {
    if (!said || typeof said !== "object" || Array.isArray(said)) return said;
    return said[currentUiLang()] || said.en;
  }
  const stEntryLine = (e) => String(stInLanguage(e.descriptions) || e.description || "");

  /** The words an entry is found by: in every language it has, whatever the window speaks. */
  function stEntryWords(e) {
    const texts = (v) => (v && typeof v === "object" ? Object.values(v).map(texts).join(" ") : String(v || ""));
    return texts([e.name, e.title, e.id, e.publisher, e.description, e.descriptions, e.can]).toLowerCase();
  }

  /**
   * What a command runs, without its version and its arguments: the package for
   * npx and uv, the whole line for anything else.
   */
  function stRunsWhat(command) {
    const words = Array.isArray(command) ? command : String(command || "").trim().split(/\s+/);
    const program = String(words[0] || "").replace(/^.*[\\/]/, "").replace(/\.(exe|cmd)$/i, "").toLowerCase();
    if (!["npx", "uvx", "uv"].includes(program)) return words.join(" ");
    const from = words.findIndex((w) => /^--(from|with)$/.test(w));
    const at = from > 0 ? words[from + 1] : words.slice(1).find((w) => w !== "run" && !w.startsWith("-"));
    return (program === "npx" ? "npm:" : "py:") + String(at || "").replace(/(.)@[^/]*$/, "$1");
  }
  const stSameAddress = (a, b) => String(a || "").replace(/\/+$/, "") === String(b || "").replace(/\/+$/, "");

  /** Whether a server of the project is this entry: by what it runs, not by its name. */
  function stIsEntry(s, e) {
    if (e.url) return Boolean(s.url) && stSameAddress(s.url, e.url);
    return Boolean((s.command || []).length && e.command) && stRunsWhat(s.command) === stRunsWhat(e.command);
  }
  const stServerOf = (e) => stServers().find((s) => stIsEntry(s, e));
  const stEntryOf = (s) => stCatalogue().find((e) => stIsEntry(s, e));

  /** A name no server of the project has yet. */
  function stFreeName(name) {
    if (!stServer(name)) return name;
    let n = 2;
    while (stServer(name + "-" + n)) n++;
    return name + "-" + n;
  }

  /** Why a server cannot be added under a name, or "". */
  function stBadServerName(name) {
    if (!name) return i18n("st.plug.name_missing");
    if (name.includes(":")) return i18n("st.plug.name_colon");
    return stServer(name) ? i18n("st.plug.name_taken", { name }) : "";
  }

  /**
   * Why a text is not the name of an environment variable, or "". A key pasted
   * in its place would be written into the project's file for anyone to read.
   */
  function stBadVariable(text) {
    if (!text) return i18n("st.plug.var_missing");
    // The marks of a key: how the known ones begin, a part no word is as long
    // as, or small letters in one piece, which a short key has and hardly a name.
    const known = /^(gh[pousr]_|github_pat_|(sk|pk|rk)(-|_live_|_test_)|AKIA|AIza)/.test(text);
    const piece = /^[A-Za-z][A-Za-z0-9]*$/.test(text) && /[a-z]/.test(text);
    if (known || piece || text.split("_").some((part) => part.length >= 20 || (part.length >= 16 && /\d/.test(part)))) return i18n("st.plug.var_key");
    return /^[A-Za-z_][A-Za-z0-9_]*$/.test(text) ? "" : i18n("st.plug.var_form");
  }

  /** The drawing of an entry in one colour, or the first letter of its name. */
  function stPluginIcon(mark, title) {
    const tile = stEl("span", "st-plug-ico");
    tile.setAttribute("aria-hidden", "true");
    const [kind, name] = String(mark || "").split(":");
    if (kind === "mark" && Object.hasOwn(ST_PLUGIN_MARKS, name)) {
      tile.innerHTML = `<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="${ST_PLUGIN_MARKS[name]}"/></svg>`;
    } else if (kind === "icon" && /^[a-z-]+$/.test(name || "")) {
      tile.innerHTML = orchIconMarkup(name, { size: 18 });
    }
    if (!tile.children.length) tile.textContent = (String(title || "").match(/[\p{L}\p{N}]/u) || ["·"])[0].toUpperCase();
    return tile;
  }

  /** What an entry has to be told before it can be added. */
  const stAsksFirst = (e) => Boolean(e.envRequired || e.bearer || e.oauth || (e.env || []).length);

  /**
   * Save a server and ask it at once whether it starts.
   * @param {Record<string, unknown>} server @param {{status: any, button?: any, done?: () => void, failed?: () => void}} o
   */
  function stAddServer(server, o) {
    if (!stTrusted()) return stSay(o.status, i18n("st.plug.untrusted"), "error");
    stSay(o.status, i18n("st.plug.adding"), "busy");
    stSend(
      { type: "upsertMCP", allowed_tools: "", call_timeout_s: 0, disabled: false, ...server },
      {
        status: o.status,
        button: o.button,
        quiet: true,
        refused: "st.plug.not_added",
        done: () => {
          stSay(o.status, "");
          if (o.done) o.done();
          stCheckServer(String(server.name));
        },
        failed: o.failed,
      }
    );
  }

  /** What an entry is saved as. @param {Record<string, string>} env @param {string=} bearer */
  const stEntryServer = (e, name, env, bearer) =>
    e.url
      ? { name, url: e.url, bearer_token_env: bearer || undefined, oauth: e.oauth || undefined, env }
      : { name, command: String(e.command || ""), env };

  /** What will run here, or whom it talks to: the same words in place and on the entry's page. */
  function stWhatRuns(e) {
    const node = stEl("div", "st-runs");
    node.append(stEl("span", "", i18n(e.url ? "st.plug.talks_to" : "st.plug.will_run")), stEl("code", "st-runs-line", e.url || e.command));
    return node;
  }

  /** The page of one entry. @returns {{node: any, update: () => void, focus: () => void}} */
  function stEntryView(e) {
    const node = stEl("div", "st-plug-view");
    const head = stEl("div", "st-plug-top");
    const names = stEl("div", "st-plug-names");
    const title = stEl("h2", "", stEntryTitle(e));
    title.setAttribute("tabindex", "-1");
    names.append(title, stEl("p", "st-row-hint", stEntryLine(e)));
    head.append(stPluginIcon(e.mark, stEntryTitle(e)), names);
    node.appendChild(head);

    const by = stEl("div", "st-plug-by");
    if (e.publisher) by.appendChild(stEl("span", "", i18n("st.plug.by", { name: e.publisher })));
    if (/^https?:\/\//i.test(String(e.homepage || ""))) {
      const home = stButton(i18n("st.plug.home", { host: e.homepage.split("/")[2] }), () => vscode.postMessage({ type: "openExternal", url: e.homepage }), "quiet");
      home.title = e.homepage;
      home.setAttribute("data-act", "openExternal");
      by.appendChild(home);
    }
    node.appendChild(by);

    /** A titled part of the page. */
    const part = (label) => {
      const box = stEl("section", "st-plug-part");
      box.appendChild(stEl("h3", "", label));
      node.appendChild(box);
      return box;
    };
    const can = stInLanguage(e.can);
    if (Array.isArray(can) && can.length) {
      const list = stEl("ul", "st-plug-can");
      for (const line of can) list.appendChild(stEl("li", "", String(line)));
      part(i18n("st.plug.can")).appendChild(list);
    }

    const runs = part(i18n("st.plug.how"));
    if (e.blocked) runs.appendChild(stEl("p", "st-row-hint", stBlockedWords(e.blocked)));
    else runs.appendChild(stWhatRuns(e));
    const program = String(e.command || "").split(/\s+/)[0];
    const hints = e.blocked ? [stInLanguage(e.note)] : [
      i18n(e.url ? "st.plug.remote_hint" : "st.plug.local_hint"),
      program === "npx" ? i18n("st.plug.needs_node") : /^uvx?$/.test(program) ? i18n("st.plug.needs_uv") : "",
      i18n("st.plug.asked"),
      String(stInLanguage(e.note) || ""),
    ];
    for (const hint of hints.filter(Boolean)) runs.appendChild(stEl("p", "st-row-hint", hint));

    // ---- what it has to be told ----
    const form = stEl("div", "st-plug-form");
    node.appendChild(form);
    const fields = [];
    function field(label, hint, o) {
      const box = stEl("label", "st-plug-field");
      const input = stEl("input", "st-input" + (o.mono ? " st-mono" : ""));
      input.type = "text";
      input.autocomplete = "off";
      input.spellcheck = false;
      input.placeholder = o.placeholder || "";
      input.value = o.value || "";
      input.setAttribute(o.attr, o.name);
      const why = stEl("span", "st-plug-bad");
      why.setAttribute("role", "status");
      const line = stEl("span", "st-plug-line");
      line.appendChild(input);
      box.append(stEl("span", "", label), line, stEl("span", "st-row-hint", hint), why);
      form.appendChild(box);
      const f = {
        name: o.name,
        kind: o.kind,
        input,
        box,
        bad: () => o.bad(input.value.trim()),
        value: () => input.value.trim(),
        /** An empty field says nothing: the button that waits is enough. */
        show: () => (why.textContent = input.value.trim() ? f.bad() : ""),
      };
      input.addEventListener("input", () => update());
      if (o.usual) {
        const usual = stButton(i18n("st.plug.var_usual", { name: o.usual }), () => {
          input.value = o.usual;
          update();
          input.focus();
        }, "quiet");
        usual.setAttribute("data-plugin-usual", o.usual);
        line.appendChild(usual);
      }
      fields.push(f);
      return f;
    }
    const keys = e.keys || [];
    const variable = (name, kind) =>
      field(kind === "bearer" && e.foreign ? i18n("st.plug.bearer") : i18n("st.plug.var", { name }), i18n("st.plug.var_hint"), {
        attr: "data-plugin-key", name, kind, usual: e.foreign ? "" : name, mono: true, placeholder: i18n("st.plug.var_ph"), bad: stBadVariable,
      });
    if (e.bearer) variable(e.bearer, "bearer");
    for (const line of e.env || []) {
      const [name, ...rest] = String(line).split("=");
      if (keys.includes(name)) variable(name, "key");
      else {
        field(name, i18n("st.plug.setting_hint"), {
          attr: "data-plugin-setting", name, kind: "setting", value: rest.join("="), mono: true,
          bad: (v) => (v ? "" : i18n("st.plug.setting_missing")),
        });
      }
    }
    const taken = Boolean(stServer(stEntryName(e)) && !stServerOf(e));
    const called = field(i18n("set.mcp.name"), taken ? i18n("st.plug.taken_hint", { name: stEntryName(e) }) : "", {
      attr: "data-plugin-name", name: "", kind: "name", value: stFreeName(stEntryName(e)), bad: stBadServerName,
    });
    called.box.hidden = !taken;

    if (e.oauth) form.appendChild(stEl("p", "st-row-hint", i18n("st.plug.sign_in")));

    const actions = stActions(node);
    const add = stButton(i18n("st.plug.add_this"), () => {
      if (!ready() || sending) return;
      const env = {};
      for (const f of fields) {
        if (f.kind === "key") env[f.name] = "${" + f.value() + "}";
        if (f.kind === "setting") env[f.name] = f.value();
      }
      const bearer = fields.find((f) => f.kind === "bearer");
      sending = true;
      stAddServer(stEntryServer(e, called.value(), env, bearer && bearer.value()), {
        status: actions.status,
        failed: () => {
          sending = false;
          update();
        },
      });
      update();
      title.focus(); // the button is about to go
    }, "primary");
    add.setAttribute("data-act", "addPlugin");
    let sending = false;
    const ready = () => !e.blocked && stTrusted() && !stServerOf(e) && fields.every((f) => !f.bad());

    // ---- once it is there ----
    const have = stEl("div", "st-plug-have");
    const pip = stEl("span", "st-pip");
    const why = stEl("div", "st-plug-why");
    const check = stButton(i18n("st.mcp.check"), () => stCheckServer((stServerOf(e) || {}).name), "");
    check.setAttribute("data-act", "checkPlugin");
    const show = stButton(i18n("st.plug.to_server"), () => stGoServer((stServerOf(e) || {}).name), "quiet");
    have.append(pip, check, show);
    actions.row.append(have, add);
    node.insertBefore(why, actions.row);

    function update() {
      const s = stServerOf(e);
      const says = s ? stServerSays(s) : null;
      form.hidden = Boolean(s) || Boolean(e.blocked);
      have.hidden = !s;
      add.hidden = Boolean(s) || Boolean(e.blocked);
      if (says) stPip(pip, says.word, says.state);
      stTrouble(why, s, says);
      check.disabled = !stTrusted() || Boolean(s && s.disabled);
      add.disabled = sending || !ready();
      for (const f of fields) f.show();
    }
    update();
    return { node, update, focus: () => title.focus() };
  }

  /** The groups of cards. @returns {{update: (words: string[]) => number}} how many are shown */
  function stPluginGroups(host, openEntry, clearSearch) {
    const box = stEl("div", "st-groups");
    host.appendChild(box);

    function card(e) {
      const id = stEntryId(e);
      const node = stEl("div", "st-plug");
      node.setAttribute("data-row", "catalog:" + id);
      node.stOpen = clearSearch;
      const open = stEl("button", "st-plug-open");
      open.type = "button";
      open.setAttribute("data-open-plugin", id);
      const text = stEl("span", "st-plug-text");
      text.append(stEl("span", "st-row-name", stEntryTitle(e)), stEl("span", "st-row-hint", stEntryLine(e)));
      open.append(stPluginIcon(e.mark, stEntryTitle(e)), text);
      open.addEventListener("click", () => openEntry(node.stEntry, open));
      const pip = stEl("span", "st-pip");
      const status = stEl("div", "st-status");
      status.setAttribute("role", "status");
      status.hidden = true;
      const ask = stEl("div", "st-ask");
      ask.hidden = true;
      const plus = stIconButton("plus", i18n("st.plug.add_named", { name: stEntryTitle(e) }), () => {
        const it = node.stEntry;
        if (stAsksFirst(it) || stServer(stEntryName(it)) || !stTrusted()) return openEntry(it, open);
        stSay(status, "");
        stAsk(ask, stWhatRuns(it), i18n("st.plug.add"), plus, () => {
          stAddServer(stEntryServer(it, stEntryName(it), {}), { status, button: plus });
          open.focus(); // the + is about to go
        });
      });
      plus.setAttribute("data-install", id);
      const side = stEl("span", "st-plug-side");
      side.append(stScope(), pip, plus);
      node.append(open, side, ask, status);
      node.stRefresh = () => {
        const s = stServerOf(node.stEntry);
        plus.hidden = Boolean(s);
        if (s) {
          const says = stServerSays(s);
          stPip(pip, says.brief || says.word, says.state);
        } else stPip(pip, "", "");
      };
      return node;
    }

    function group(id) {
      const sect = stEl("section", "st-sect");
      sect.stOpen = clearSearch;
      const title = stEl("h2", "st-sect-title");
      const cards = stEl("div", "st-plugs");
      const more = stEl("div", "st-plugs");
      more.id = "st-more-" + id;
      sect.append(title, cards, more);
      const word = i18n("st.plug.group." + id);
      let head = null;
      const whole = () => stPlug.whole.has(id);
      more.stOpen = () => {
        stPlug.whole.add(id);
        stPlug.update();
      };
      sect.stFill = (entries, searched) => {
        // A head with nothing more to show is a title, not a button.
        const long = entries.length > ST_GROUP_SHOWS;
        if (Boolean(head) !== long || !title.childNodes.length) {
          title.textContent = "";
          head = null;
          if (long) {
            head = stEl("button", "st-group-head", word);
            head.type = "button";
            head.setAttribute("data-group", id);
            head.setAttribute("aria-controls", more.id);
            const chev = stEl("span", "st-ico st-chev");
            chev.innerHTML = orchIconMarkup("chevron-right", { size: "sm" });
            head.appendChild(chev);
            head.addEventListener("click", () => {
              if (!stPlug.whole.delete(id)) stPlug.whole.add(id);
              stPlug.update();
            });
            title.appendChild(head);
          } else title.textContent = word;
        }
        const put = (host, list) =>
          stKeyed(host, list, stEntryId, card, (node, e) => {
            node.stEntry = e;
            node.hidden = !searched(e);
            node.stRefresh();
          });
        put(cards, entries.slice(0, ST_GROUP_SHOWS));
        put(more, entries.slice(ST_GROUP_SHOWS));
      };
      sect.stShow = (searching) => {
        const found = [...cards.children, ...more.children].filter((n) => !n.hidden).length;
        more.hidden = !(searching || whole()) || !more.children.length;
        if (head) head.setAttribute("aria-expanded", more.hidden ? "false" : "true");
        sect.hidden = !found;
        return found;
      };
      return sect;
    }

    return {
      update(words) {
        const entries = stCatalogue();
        const groupOf = (e) => (ST_PLUGIN_GROUPS.includes(e.group) ? e.group : ST_PLUGIN_GROUPS[0]);
        const texts = new Map(entries.map((e) => [e, words.length ? stEntryWords(e) : ""]));
        let found = 0;
        stKeyed(box, ST_PLUGIN_GROUPS, (id) => id, group, (node, id) => {
          node.stFill(entries.filter((e) => groupOf(e) === id), (e) => words.every((w) => texts.get(e).includes(w)));
          found += node.stShow(words.length > 0);
        });
        return found;
      },
    };
  }
  // Integrations › Plugins, the form of one server: how it is started or
  // reached, its variables, and which of its tools the model gets.

  /** NAME=value lines, as the catalogue and an older core write them. */
  const stEnvLines = (lines) =>
    Object.fromEntries(
      lines
        .filter((line) => line.trim())
        .map((line) => {
          const eq = line.indexOf("=");
          return eq < 0 ? [line, ""] : [line.slice(0, eq), line.slice(eq + 1)];
        })
    );

  /** The variables as the editor holds them: one text a draft can be kept in. */
  const stEnvText = (env) => JSON.stringify(typeof env === "string" ? stEnvLines(env.split("\n")) : env || {});

  /** The variables as they are sent: a name loses its outer spaces, a value nothing. */
  const stEnvNamed = (env) => Object.fromEntries(Object.entries(env).map(([name, value]) => [name.trim(), value]));

  /**
   * Whether a value would put a secret into the project's file: it stands under
   * the name of one, or has a password in an address, and names no variable.
   */
  function stBareSecret(name, value) {
    if (!value || /\$\{\w+\}|^\$\w+$/.test(value)) return false;
    return /((key|secret|passw(or)?d|pwd)s?|token)(_|$)/i.test(name.trim()) || /:\/\/[^/\s:@]*:[^\s@]+@/.test(value);
  }

  /**
   * The variables as a row each, the value covered until it is asked for. A
   * value that was not typed over goes back exactly as it came, whatever a
   * field would make of it; one of several lines is edited in a text area.
   * `changed` is told of a removed row, which no typing announces.
   * @param {() => void} changed
   */
  function stEnvEditor(changed) {
    const node = stEl("div", "st-env");
    const rows = stEl("div", "st-env-rows");
    const valueOf = (row) => (row.stRaw === null ? row.stValue.value : row.stRaw);
    const read = () =>
      JSON.stringify(
        Object.fromEntries(
          Array.from(rows.children)
            .map((row) => [nameOf(row), valueOf(row)])
            .filter(([name, value]) => name || value)
        )
      );

    const nameOf = (row) => (row.stRaw === null || row.stTyped ? row.stName.value : row.stKey);
    /** Says at its row every name that is there already: one value would be lost. */
    function repeated() {
      const seen = new Set();
      let found = false;
      for (const row of rows.children) {
        const name = nameOf(row).trim();
        const again = Boolean(name) && seen.has(name);
        row.stWhy.textContent = again ? i18n("st.mcp.env_twice", { name }) : "";
        row.stWhy.hidden = !again;
        seen.add(name);
        found = found || again;
      }
      return found;
    }
    /** Warns at a row of a key that would be saved in the clear; it is saved all the same. */
    function warn(row) {
      const name = nameOf(row).trim();
      const bare = stBareSecret(name, valueOf(row));
      row.stBare.textContent = bare ? i18n("st.mcp.env_bare", { name }) : "";
      row.stBare.hidden = !bare;
    }
    const recheck = () => {
      if (Array.from(rows.children).some((row) => !row.stWhy.hidden)) repeated();
    };

    function line(name, value) {
      const row = stEl("div", "st-env-row");
      const field = (tag, type, text, attr, label) => {
        const input = stEl(tag, "st-input st-mono");
        if (type) input.type = type;
        input.value = text;
        input.autocomplete = "off";
        input.spellcheck = false;
        input.setAttribute(attr, "");
        input.setAttribute("aria-label", label);
        return input;
      };
      const lines = () => String(valueOf(row)).split("\n").length;
      const several = String(value).includes("\n");
      row.stKey = name;
      row.stTyped = false;
      row.stRaw = value;
      row.stName = field("input", "text", name, "data-env-name", i18n("st.mcp.env_name"));
      row.stName.addEventListener("input", () => {
        row.stTyped = true;
        recheck();
        warn(row);
      });
      row.stBare = stEl("p", "st-why st-env-why st-env-bare");
      row.stBare.setAttribute("data-env-bare", "");
      row.stBare.setAttribute("role", "status");
      row.stWhy = stEl("p", "st-why st-env-why");
      row.stWhy.setAttribute("data-env-why", "");
      row.stWhy.setAttribute("role", "alert");
      row.stWhy.hidden = true;
      row.stValue = several
        ? field("textarea", "", value, "data-env-value", i18n("st.mcp.env_value"))
        : field("input", "password", value, "data-env-value", i18n("st.mcp.env_value"));
      row.stValue.addEventListener("input", () => {
        row.stRaw = null;
        warn(row);
      });
      // Several lines have no covered field of their own: a line stands for them.
      let cover = null;
      const count = () => (cover.textContent = "•••••• · " + i18n("st.mcp.env_lines", { n: lines() }));
      if (several) {
        row.stValue.rows = 4;
        row.stValue.hidden = true;
        cover = stEl("span", "st-env-cover");
        count();
      }
      const show = stButton(i18n("set.prov.show"), () => {
        let covered;
        if (cover) {
          covered = row.stValue.hidden;
          row.stValue.hidden = !covered;
          cover.hidden = covered;
          count();
        } else {
          covered = row.stValue.type === "password";
          row.stValue.type = covered ? "text" : "password";
        }
        show.textContent = i18n(covered ? "set.prov.hide" : "set.prov.show");
      }, "quiet");
      show.setAttribute("data-env-show", "");
      const remove = stButton(i18n("st.mcp.env_remove"), () => {
        const at = Array.from(rows.children).indexOf(row);
        row.remove();
        recheck();
        changed();
        // A field, never a button: the key that removed this can still be down.
        // With none left an empty row stands in; it is not part of the value.
        (rows.children[at] || rows.children[at - 1] || line("", "")).stName.focus();
      }, "quiet");
      remove.setAttribute("data-env-remove", "");
      row.append(row.stName, row.stValue);
      if (cover) row.append(cover);
      row.append(show, remove, row.stWhy, row.stBare);
      warn(row);
      rows.appendChild(row);
      return row;
    }

    const add = stButton(i18n("st.mcp.env_add"), () => line("", "").stName.focus(), "quiet");
    add.setAttribute("data-env-add", "");
    node.append(rows, add);
    Object.defineProperty(node, "value", {
      get: read,
      set: (text) => {
        if (text === read()) return;
        rows.textContent = "";
        for (const [name, value] of Object.entries(JSON.parse(text || "{}"))) line(name, String(value));
      },
    });
    node.stRepeated = repeated;
    node.focus = () => {
      const first = rows.children[0];
      (first ? (first.stValue.hidden ? first.stName : first.stValue) : add).focus();
    };
    return node;
  }

  /** Whether an allow-list lets a tool through: names, or patterns with * and ?. */
  function stToolAllowed(allowed, name) {
    return allowed.some((p) => {
      const re = p.replace(/[.+^${}()|\\]/g, "\\$&").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]");
      try {
        return p === name || new RegExp(`^${re}$`).test(name);
      } catch {
        return false; // an unfinished [
      }
    });
  }

  /**
   * One server, or the form of a new one (name ""): the source, and a switch
   * per tool it offers.
   * @param {(name: string) => void=} onAdded told of a new server that is saved
   */
  function stServerForm(body, name, onAdded) {
    const id = name || "+new";
    const now = () => stServer(name) || { name: "", command: [], env: {}, allowed_tools: [] };
    const called = stSetting(body, { key: "mcpName:" + id, name: i18n("set.mcp.name"), type: "text", placeholder: "filesystem", read: () => now().name });
    const url = now().url;
    if (url) stRow(body, { key: "mcpUrl:" + id, name: i18n("set.mcp.address"), hint: url });
    if (now().bearer_token_env) stRow(body, { key: "mcpBearer:" + id, name: i18n("st.plug.bearer"), hint: now().bearer_token_env });
    const command = stSetting(body, { key: "mcpCommand:" + id, name: i18n("set.mcp.command"), type: "text",
      placeholder: "npx -y @modelcontextprotocol/server-filesystem .", read: () => stCommandLine(now().command) });
    // A server of one's own is a command here or an address elsewhere.
    const far = name ? null : {
      url: stSetting(body, { key: "mcpUrl:" + id, name: i18n("set.mcp.address"), hint: i18n("st.plug.own_url"), type: "text", placeholder: "https://…/mcp", read: () => "" }),
      bearer: stSetting(body, { key: "mcpBearer:" + id, name: i18n("st.plug.bearer"), hint: i18n("st.plug.var_hint"), type: "text", placeholder: i18n("st.plug.var_ph"), read: () => "" }),
    };
    const signIn = name && !url ? null : stSetting(body, { key: "mcpOauth:" + id, name: i18n("st.plug.oauth"),
      hint: i18n(name ? "st.plug.oauth_far" : "st.plug.oauth_hint"), type: "switch", read: () => Boolean(now().oauth) });
    const env = stSetting(body, { key: "mcpEnv:" + id, name: i18n("st.mcp.env"), hint: i18n("st.mcp.env_hint"), wide: true,
      make: () => stEnvEditor(() => st.drafts.set("mcpEnv:" + id, env.input.value)), read: () => stEnvText(now().env) });

    const tools = stRow(body, { key: "mcpTools:" + id, name: i18n("set.mcp.tools"), hint: i18n("set.mcp.tools_hint"), wide: true });
    const list = stEl("div", "st-tool-list");
    const note = stEl("p", "st-row-hint");
    tools.control.append(note, list);

    // The saved list goes back as it was unless a switch was moved: the
    // server's tools may be unknown, and a pattern in it is more than what it
    // matches now.
    let saved = [];
    let known = false;
    let found = null; // the tools the last check of this form answered
    let asked = "";
    let sig = "";
    const boxes = () => Array.from(list.querySelectorAll("[data-tool]"));

    function showTools() {
      const s = stServer(name) || now();
      const allowed = s.allowed_tools || [];
      const names = found || (s.tools && s.tools.length ? s.tools : allowed);
      const next = JSON.stringify([names, allowed, asked, s.disabled]);
      if (next === sig) return;
      sig = next;
      const moved = stMoved(list);
      saved = allowed.slice();
      known = Boolean((found && found.length) || (s.tools && s.tools.length));
      // The switches stand while the server is asked: one moved and not saved
      // is read from them when its answer comes.
      if (asked) {
        note.textContent = i18n("set.mcp.loading_tools");
        return;
      }
      list.textContent = "";
      note.textContent = names.length
        ? i18n(names.length === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n: names.length })
        : i18n(s.disabled ? "set.mcp.turn_on" : "st.plug.no_tools");
      for (const tool of names) {
        const row = stEl("div", "st-tool");
        const sw = stSwitch(tool);
        sw.box.setAttribute("data-tool", tool);
        sw.box.checked = !allowed.length || stToolAllowed(allowed, tool);
        sw.box.setAttribute("data-was", sw.box.checked ? "on" : "off");
        row.append(stEl("span", "st-mono", tool), sw.wrap);
        list.appendChild(row);
      }
      stMove(list, moved);
    }

    /** @returns {string[] | null} null for no tool at all */
    function allowedTools() {
      const all = boxes();
      if (all.every((b) => b.checked === (b.getAttribute("data-was") === "on"))) return saved;
      const on = all.filter((b) => b.checked).map((b) => b.getAttribute("data-tool"));
      if (!on.length) return null;
      return known && on.length === all.length ? [] : on;
    }

    /** Another name is another server to the core: say so before it is saved. */
    function sayRenamed() {
      const renamed = Boolean(name) && ![name, ""].includes(called.input.value.trim());
      called.hint.textContent = renamed ? i18n("st.plug.renamed", { name }) + (url ? " " + i18n("st.plug.renamed_far") : "") : "";
      called.hint.hidden = !renamed;
    }
    called.input.addEventListener("input", sayRenamed);

    // One with both quotes in a word cannot be typed: untouched, it goes back as it was.
    const words = () => {
      const was = now().command || [];
      const typed = command.input.value;
      return typed === stCommandLine(was) && was.some((w) => w.includes('"') && w.includes("'")) ? was : typed;
    };
    const unclear = () => (typeof words() === "string" && stUnclearCommand(command.input.value) ? i18n("st.mcp.command_quotes") : "");
    const payload = () => ({
      name: called.input.value.trim(),
      command: words(),
      env: stEnvNamed(JSON.parse(env.input.value)),
      call_timeout_s: Number((stServer(name) || {}).call_timeout_s) || 0,
    });
    /** Where a remote one is; a command takes the place of an address. */
    const address = () => {
      if (command.input.value.trim()) return {};
      // How it is opened goes too: under a new name the core has none of it. A
      // sign-in that is taken back is said, one that never was is not.
      const oauth = signIn && signIn.input.checked ? true : now().oauth ? false : undefined;
      if (!far) return { url: now().url, bearer_token_env: (!oauth && now().bearer_token_env) || undefined, oauth };
      return { url: far.url.input.value.trim() || undefined, bearer_token_env: far.bearer.input.value.trim() || undefined, oauth };
    };
    /** Why this form cannot be saved, or "". */
    function bad(p, at) {
      if (!stTrusted()) return i18n("st.plug.untrusted");
      if (p.name !== name) {
        const reason = stBadServerName(p.name);
        if (reason) return reason;
      }
      if (!command.input.value.trim() && !at.url) return i18n("st.plug.own_missing");
      if (unclear()) return unclear();
      if (!far || !at.bearer_token_env) return "";
      return at.oauth ? i18n("st.plug.own_both") : stBadVariable(at.bearer_token_env);
    }

    const actions = stActions(body);
    const check = stButton(i18n("st.mcp.check"), () => {
      const p = payload();
      if ((!p.name && !p.command) || env.input.stRepeated()) return;
      if (!stTrusted()) return stSay(actions.status, i18n("st.plug.untrusted"), "error");
      // Only a saved server is asked at its address, and by its name.
      if (far && !command.input.value.trim()) return stSay(actions.status, i18n("st.plug.own_save_first"), "error");
      if (unclear()) return stSay(actions.status, unclear(), "error");
      asked = p.name || "test"; // as SettingsHost names it
      found = null;
      showTools();
      stSend({ type: "testMCP", ...p }, { status: actions.status, quiet: true });
    });
    check.setAttribute("data-act", "testMCP");
    const save = stButton(i18n("set.save"), () => {
      const allowed = allowedTools();
      if (!allowed) return stSay(actions.status, i18n("set.mcp.none_allowed"), "error");
      if (env.input.stRepeated()) return;
      const p = payload();
      const at = address();
      const reason = bad(p, at);
      if (reason) return stSay(actions.status, reason, "error");
      const s = stServer(name);
      const isNew = p.name !== name;
      const unsent = stSent(list);
      const saved = stDrafts(...ST_SERVER_FIELDS.map((k) => k + id));
      stSend(
        { type: "upsertMCP", ...p, ...at, allowed_tools: allowed, disabled: Boolean(s && s.disabled) },
        {
          button: save,
          status: actions.status,
          done: () => {
            saved();
            stPlug.answers.delete(p.name);
            if (isNew && onAdded) onAdded(p.name);
            if (isNew && !(s && s.disabled)) stCheckServer(p.name);
          },
          failed: unsent,
        }
      );
    }, "primary");
    save.setAttribute("data-act", "upsertMCP");
    if (name) {
      const remove = stConfirm(i18n("set.mcp.remove"), i18n("st.confirm_delete", { name }), () =>
        stSend({ type: "deleteMCP", name }, { status: actions.status })
      );
      remove.button.setAttribute("data-act", "deleteMCP");
      actions.row.appendChild(remove.node);
    }
    actions.row.append(check, save);

    return {
      status: actions.status,
      show() {
        if (signIn && name) signIn.hint.textContent = i18n(now().oauth ? "st.plug.oauth_on" : "st.plug.oauth_far");
        sayRenamed();
        showTools();
      },
      answer(r) {
        if (!asked || r.name !== asked) return; // of another form
        asked = "";
        if (r.ok && Array.isArray(r.tools)) found = r.tools.slice();
        sig = "";
        showTools();
        if (!r.ok && stNeedsSignIn(stServer(name) || {}, String(r.error || ""))) return stSay(actions.status, i18n("st.plug.why.login"));
        stSay(
          actions.status,
          r.ok
            ? i18n((r.tools || []).length === 1 ? "set.mcp.test_ok_one" : "set.mcp.test_ok_n", { elapsed: r.elapsed, n: (r.tools || []).length })
            : i18n("set.mcp.test_failed", { detail: r.error || i18n("set.mcp.unknown") }),
          r.ok ? "ok" : "error"
        );
      },
      /** Ask a server that is on what it offers, when nothing says yet. */
      probe() {
        const s = stServer(name);
        if (stTrusted() && s && !s.disabled && !(s.tools || []).length && (s.url || (s.command || []).length)) check.click();
      },
    };
  }

  const ST_SERVER_FIELDS = ["mcpName:", "mcpCommand:", "mcpEnv:", "mcpUrl:", "mcpBearer:", "mcpOauth:"];
  // The marks of the catalogue's publishers, on a 24×24 grid in one colour.
  //
  // From Simple Icons 16.41.0 (https://simpleicons.org), which gives its
  // drawings away under CC0 1.0. The marks themselves stay their owners'
  // trademarks and stand here only for the owners' own servers. Left out: a
  // mark with a licence of its own (Git) or not in the set; its card has a
  // letter instead.
  const ST_PLUGIN_MARKS = {
    atlassian: "M7.12 11.084a.683.683 0 00-1.16.126L.075 22.974a.703.703 0 00.63 1.018h8.19a.678.678 0 00.63-.39c1.767-3.65.696-9.203-2.406-12.52zM11.434.386a15.515 15.515 0 00-.906 15.317l3.95 7.9a.703.703 0 00.628.388h8.19a.703.703 0 00.63-1.017L12.63.38a.664.664 0 00-1.196.006z",
    brave: "M15.68 0l2.096 2.38s1.84-.512 2.709.358c.868.87 1.584 1.638 1.584 1.638l-.562 1.381.715 2.047s-2.104 7.98-2.35 8.955c-.486 1.919-.818 2.66-2.198 3.633-1.38.972-3.884 2.66-4.293 2.916-.409.256-.92.692-1.38.692-.46 0-.97-.436-1.38-.692a185.796 185.796 0 01-4.293-2.916c-1.38-.973-1.712-1.714-2.197-3.633-.247-.975-2.351-8.955-2.351-8.955l.715-2.047-.562-1.381s.716-.768 1.585-1.638c.868-.87 2.708-.358 2.708-.358L8.321 0h7.36zm-3.679 14.936c-.14 0-1.038.317-1.758.69-.72.373-1.242.637-1.409.742-.167.104-.065.301.087.409.152.107 2.194 1.69 2.393 1.866.198.175.489.464.687.464.198 0 .49-.29.688-.464.198-.175 2.24-1.759 2.392-1.866.152-.108.254-.305.087-.41-.167-.104-.689-.368-1.41-.741-.72-.373-1.617-.69-1.757-.69zm0-11.278s-.409.001-1.022.206-1.278.46-1.584.46c-.307 0-2.581-.434-2.581-.434S4.119 7.152 4.119 7.849c0 .697.339.881.68 1.243l2.02 2.149c.192.203.59.511.356 1.066-.235.555-.58 1.26-.196 1.977.384.716 1.042 1.194 1.464 1.115.421-.08 1.412-.598 1.776-.834.364-.237 1.518-1.19 1.518-1.554 0-.365-1.193-1.02-1.413-1.168-.22-.15-1.226-.725-1.247-.95-.02-.227-.012-.293.284-.851.297-.559.831-1.304.742-1.8-.089-.495-.95-.753-1.565-.986-.615-.232-1.799-.671-1.947-.74-.148-.068-.11-.133.339-.175.448-.043 1.719-.212 2.292-.052.573.16 1.552.403 1.632.532.079.13.149.134.067.579-.081.445-.5 2.581-.541 2.96-.04.38-.12.63.288.724.409.094 1.097.256 1.333.256s.924-.162 1.333-.256c.408-.093.329-.344.288-.723-.04-.38-.46-2.516-.541-2.961-.082-.445-.012-.45.067-.579.08-.129 1.059-.372 1.632-.532.573-.16 1.845.009 2.292.052.449.042.487.107.339.175-.148.069-1.332.508-1.947.74-.615.233-1.476.49-1.565.986-.09.496.445 1.241.742 1.8.297.558.304.624.284.85-.02.226-1.026.802-1.247.95-.22.15-1.413.804-1.413 1.169 0 .364 1.154 1.317 1.518 1.554.364.236 1.355.755 1.776.834.422.079 1.08-.4 1.464-1.115.384-.716.039-1.422-.195-1.977-.235-.555.163-.863.355-1.066l2.02-2.149c.341-.362.68-.546.68-1.243 0-.697-2.695-3.96-2.695-3.96s-2.274.436-2.58.436c-.307 0-.972-.256-1.585-.461-.613-.205-1.022-.206-1.022-.206z",
    clickhouse: "M21.333 10H24v4h-2.667ZM16 1.335h2.667v21.33H16Zm-5.333 0h2.666v21.33h-2.666ZM0 22.665V1.335h2.667v21.33zm5.333-21.33H8v21.33H5.333Z",
    cloudflare: "M16.5088 16.8447c.1475-.5068.0908-.9707-.1553-1.3154-.2246-.3164-.6045-.499-1.0615-.5205l-8.6592-.1123a.1559.1559 0 0 1-.1333-.0713c-.0283-.042-.0351-.0986-.021-.1553.0278-.084.1123-.1484.2036-.1562l8.7359-.1123c1.0351-.0489 2.1601-.8868 2.5537-1.9136l.499-1.3013c.0215-.0561.0293-.1128.0147-.168-.5625-2.5463-2.835-4.4453-5.5499-4.4453-2.5039 0-4.6284 1.6177-5.3876 3.8614-.4927-.3658-1.1187-.5625-1.794-.499-1.2026.119-2.1665 1.083-2.2861 2.2856-.0283.31-.0069.6128.0635.894C1.5683 13.171 0 14.7754 0 16.752c0 .1748.0142.3515.0352.5273.0141.083.0844.1475.1689.1475h15.9814c.0909 0 .1758-.0645.2032-.1553l.12-.4268zm2.7568-5.5634c-.0771 0-.1611 0-.2383.0112-.0566 0-.1054.0415-.127.0976l-.3378 1.1744c-.1475.5068-.0918.9707.1543 1.3164.2256.3164.6055.498 1.0625.5195l1.8437.1133c.0557 0 .1055.0263.1329.0703.0283.043.0351.1074.0214.1562-.0283.084-.1132.1485-.204.1553l-1.921.1123c-1.041.0488-2.1582.8867-2.5527 1.914l-.1406.3585c-.0283.0713.0215.1416.0986.1416h6.5977c.0771 0 .1474-.0489.169-.126.1122-.4082.1757-.837.1757-1.2803 0-2.6025-2.125-4.727-4.7344-4.727",
    figma: "M15.852 8.981h-4.588V0h4.588c2.476 0 4.49 2.014 4.49 4.49s-2.014 4.491-4.49 4.491zM12.735 7.51h3.117c1.665 0 3.019-1.355 3.019-3.019s-1.355-3.019-3.019-3.019h-3.117V7.51zm0 1.471H8.148c-2.476 0-4.49-2.014-4.49-4.49S5.672 0 8.148 0h4.588v8.981zm-4.587-7.51c-1.665 0-3.019 1.355-3.019 3.019s1.354 3.02 3.019 3.02h3.117V1.471H8.148zm4.587 15.019H8.148c-2.476 0-4.49-2.014-4.49-4.49s2.014-4.49 4.49-4.49h4.588v8.98zM8.148 8.981c-1.665 0-3.019 1.355-3.019 3.019s1.355 3.019 3.019 3.019h3.117V8.981H8.148zM8.172 24c-2.489 0-4.515-2.014-4.515-4.49s2.014-4.49 4.49-4.49h4.588v4.441c0 2.503-2.047 4.539-4.563 4.539zm-.024-7.51a3.023 3.023 0 0 0-3.019 3.019c0 1.665 1.365 3.019 3.044 3.019 1.705 0 3.093-1.376 3.093-3.068v-2.97H8.148zm7.704 0h-.098c-2.476 0-4.49-2.014-4.49-4.49s2.014-4.49 4.49-4.49h.098c2.476 0 4.49 2.014 4.49 4.49s-2.014 4.49-4.49 4.49zm-.097-7.509c-1.665 0-3.019 1.355-3.019 3.019s1.355 3.019 3.019 3.019h.098c1.665 0 3.019-1.355 3.019-3.019s-1.355-3.019-3.019-3.019h-.098z",
    github: "M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12",
    gitlab: "m23.6004 9.5927-.0337-.0862L20.3.9814a.851.851 0 0 0-.3362-.405.8748.8748 0 0 0-.9997.0539.8748.8748 0 0 0-.29.4399l-2.2055 6.748H7.5375l-2.2057-6.748a.8573.8573 0 0 0-.29-.4412.8748.8748 0 0 0-.9997-.0537.8585.8585 0 0 0-.3362.4049L.4332 9.5015l-.0325.0862a6.0657 6.0657 0 0 0 2.0119 7.0105l.0113.0087.03.0213 4.976 3.7264 2.462 1.8633 1.4995 1.1321a1.0085 1.0085 0 0 0 1.2197 0l1.4995-1.1321 2.4619-1.8633 5.006-3.7489.0125-.01a6.0682 6.0682 0 0 0 2.0094-7.003z",
    googlechrome: "M12 0C8.21 0 4.831 1.757 2.632 4.501l3.953 6.848A5.454 5.454 0 0 1 12 6.545h10.691A12 12 0 0 0 12 0zM1.931 5.47A11.943 11.943 0 0 0 0 12c0 6.012 4.42 10.991 10.189 11.864l3.953-6.847a5.45 5.45 0 0 1-6.865-2.29zm13.342 2.166a5.446 5.446 0 0 1 1.45 7.09l.002.001h-.002l-5.344 9.257c.206.01.413.016.621.016 6.627 0 12-5.373 12-12 0-1.54-.29-3.011-.818-4.364zM12 16.364a4.364 4.364 0 1 1 0-8.728 4.364 4.364 0 0 1 0 8.728Z",
    grafana: "M23.02 10.59a8.578 8.578 0 0 0-.862-3.034 8.911 8.911 0 0 0-1.789-2.445c.337-1.342-.413-2.505-.413-2.505-1.292-.08-2.113.4-2.416.62-.052-.02-.102-.044-.154-.064-.22-.089-.446-.172-.677-.247-.231-.073-.47-.14-.711-.197a9.867 9.867 0 0 0-.875-.161C14.557.753 12.94 0 12.94 0c-1.804 1.145-2.147 2.744-2.147 2.744l-.018.093c-.098.029-.2.057-.298.088-.138.042-.275.094-.413.143-.138.055-.275.107-.41.166a8.869 8.869 0 0 0-1.557.87l-.063-.029c-2.497-.955-4.716.195-4.716.195-.203 2.658.996 4.33 1.235 4.636a11.608 11.608 0 0 0-.607 2.635C1.636 12.677.953 15.014.953 15.014c1.926 2.214 4.171 2.351 4.171 2.351.003-.002.006-.002.006-.005.285.509.615.994.986 1.446.156.19.32.371.488.548-.704 2.009.099 3.68.099 3.68 2.144.08 3.553-.937 3.849-1.173a9.784 9.784 0 0 0 3.164.501h.08l.055-.003.107-.002.103-.005.003.002c1.01 1.44 2.788 1.646 2.788 1.646 1.264-1.332 1.337-2.653 1.337-2.94v-.058c0-.02-.003-.039-.003-.06.265-.187.52-.387.758-.6a7.875 7.875 0 0 0 1.415-1.7c1.43.083 2.437-.885 2.437-.885-.236-1.49-1.085-2.216-1.264-2.354l-.018-.013-.016-.013a.217.217 0 0 1-.031-.02c.008-.092.016-.18.02-.27.011-.162.016-.323.016-.48v-.253l-.005-.098-.008-.135a1.891 1.891 0 0 0-.01-.13c-.003-.042-.008-.083-.013-.125l-.016-.124-.018-.122a6.215 6.215 0 0 0-2.032-3.73 6.015 6.015 0 0 0-3.222-1.46 6.292 6.292 0 0 0-.85-.048l-.107.002h-.063l-.044.003-.104.008a4.777 4.777 0 0 0-3.335 1.695c-.332.4-.592.84-.768 1.297a4.594 4.594 0 0 0-.312 1.817l.003.091c.005.055.007.11.013.164a3.615 3.615 0 0 0 .698 1.82 3.53 3.53 0 0 0 1.827 1.282c.33.098.66.14.971.137.039 0 .078 0 .114-.002l.063-.003c.02 0 .041-.003.062-.003.034-.002.065-.007.099-.01.007 0 .018-.003.028-.003l.031-.005.06-.008a1.18 1.18 0 0 0 .112-.02c.036-.008.072-.013.109-.024a2.634 2.634 0 0 0 .914-.415c.028-.02.056-.041.085-.065a.248.248 0 0 0 .039-.35.244.244 0 0 0-.309-.06l-.078.042c-.09.044-.184.083-.283.116a2.476 2.476 0 0 1-.475.096c-.028.003-.054.006-.083.006l-.083.002c-.026 0-.054 0-.08-.002l-.102-.006h-.012l-.024.006c-.016-.003-.031-.003-.044-.006-.031-.002-.06-.007-.091-.01a2.59 2.59 0 0 1-.724-.213 2.557 2.557 0 0 1-.667-.438 2.52 2.52 0 0 1-.805-1.475 2.306 2.306 0 0 1-.029-.444l.006-.122v-.023l.002-.031c.003-.021.003-.04.005-.06a3.163 3.163 0 0 1 1.352-2.29 3.12 3.12 0 0 1 .937-.43 2.946 2.946 0 0 1 .776-.101h.06l.07.002.045.003h.026l.07.005a4.041 4.041 0 0 1 1.635.49 3.94 3.94 0 0 1 1.602 1.662 3.77 3.77 0 0 1 .397 1.414l.005.076.003.075c.002.026.002.05.002.075 0 .024.003.052 0 .07v.065l-.002.073-.008.174a6.195 6.195 0 0 1-.08.639 5.1 5.1 0 0 1-.267.927 5.31 5.31 0 0 1-.624 1.13 5.052 5.052 0 0 1-3.237 2.014 4.82 4.82 0 0 1-.649.066l-.039.003h-.287a6.607 6.607 0 0 1-1.716-.265 6.776 6.776 0 0 1-3.4-2.274 6.75 6.75 0 0 1-.746-1.15 6.616 6.616 0 0 1-.714-2.596l-.005-.083-.002-.02v-.056l-.003-.073v-.096l-.003-.104v-.07l.003-.163c.008-.22.026-.45.054-.678a8.707 8.707 0 0 1 .28-1.355c.128-.444.286-.872.473-1.277a7.04 7.04 0 0 1 1.456-2.1 5.925 5.925 0 0 1 .953-.763c.169-.111.343-.213.524-.306.089-.05.182-.091.273-.135.047-.02.093-.042.138-.062a7.177 7.177 0 0 1 .714-.267l.145-.045c.049-.015.098-.026.148-.041.098-.029.197-.052.296-.076.049-.013.1-.02.15-.033l.15-.032.151-.028.076-.013.075-.01.153-.024c.057-.01.114-.013.171-.023l.169-.021c.036-.003.073-.008.106-.01l.073-.008.036-.003.042-.002c.057-.003.114-.008.171-.01l.086-.006h.023l.037-.003.145-.007a7.999 7.999 0 0 1 1.708.125 7.917 7.917 0 0 1 2.048.68 8.253 8.253 0 0 1 1.672 1.09l.09.077.089.078c.06.052.114.107.171.159.057.052.112.106.166.16.052.055.107.107.159.164a8.671 8.671 0 0 1 1.41 1.978c.012.026.028.052.04.078l.04.078.075.156c.023.051.05.1.07.153l.065.15a8.848 8.848 0 0 1 .45 1.34.19.19 0 0 0 .201.142.186.186 0 0 0 .172-.184c.01-.246.002-.532-.024-.856z",
    linear: "M2.886 4.18A11.982 11.982 0 0 1 11.99 0C18.624 0 24 5.376 24 12.009c0 3.64-1.62 6.903-4.18 9.105L2.887 4.18ZM1.817 5.626l16.556 16.556c-.524.33-1.075.62-1.65.866L.951 7.277c.247-.575.537-1.126.866-1.65ZM.322 9.163l14.515 14.515c-.71.172-1.443.282-2.195.322L0 11.358a12 12 0 0 1 .322-2.195Zm-.17 4.862 9.823 9.824a12.02 12.02 0 0 1-9.824-9.824Z",
    miro: "M17.392 0H13.9L17 4.808 10.444 0H6.949l3.102 6.3L3.494 0H0l3.05 8.131L0 24h3.494L10.05 6.985 6.949 24h3.494L17 5.494 13.899 24h3.493L24 3.672 17.392 0z",
    mongodb: "M17.193 9.555c-1.264-5.58-4.252-7.414-4.573-8.115-.28-.394-.53-.954-.735-1.44-.036.495-.055.685-.523 1.184-.723.566-4.438 3.682-4.74 10.02-.282 5.912 4.27 9.435 4.888 9.884l.07.05A73.49 73.49 0 0111.91 24h.481c.114-1.032.284-2.056.51-3.07.417-.296.604-.463.85-.693a11.342 11.342 0 003.639-8.464c.01-.814-.103-1.662-.197-2.218zm-5.336 8.195s0-8.291.275-8.29c.213 0 .49 10.695.49 10.695-.381-.045-.765-1.76-.765-2.405z",
    neon: "M24 0V24l-9.365-8.045V24H0V0ZM2.942 21.087h8.751V9.563l9.365 8.204V2.919L2.942 2.914Z",
    nextdotjs: "M18.665 21.978C16.758 23.255 14.465 24 12 24 5.377 24 0 18.623 0 12S5.377 0 12 0s12 5.377 12 12c0 3.583-1.574 6.801-4.067 9.001L9.219 7.2H7.2v9.596h1.615V9.251l9.85 12.727Zm-3.332-8.533 1.6 2.061V7.2h-1.6v6.245Z",
    notion: "M4.459 4.208c.746.606 1.026.56 2.428.466l13.215-.793c.28 0 .047-.28-.046-.326L17.86 1.968c-.42-.326-.981-.7-2.055-.607L3.01 2.295c-.466.046-.56.28-.374.466zm.793 3.08v13.904c0 .747.373 1.027 1.214.98l14.523-.84c.841-.046.935-.56.935-1.167V6.354c0-.606-.233-.933-.748-.887l-15.177.887c-.56.047-.747.327-.747.933zm14.337.745c.093.42 0 .84-.42.888l-.7.14v10.264c-.608.327-1.168.514-1.635.514-.748 0-.935-.234-1.495-.933l-4.577-7.186v6.952L12.21 19s0 .84-1.168.84l-3.222.186c-.093-.186 0-.653.327-.746l.84-.233V9.854L7.822 9.76c-.094-.42.14-1.026.793-1.073l3.456-.233 4.764 7.279v-6.44l-1.215-.139c-.093-.514.28-.887.747-.933zM1.936 1.035l13.31-.98c1.634-.14 2.055-.047 3.082.7l4.249 2.986c.7.513.934.653.934 1.213v16.378c0 1.026-.373 1.634-1.68 1.726l-15.458.934c-.98.047-1.448-.093-1.962-.747l-3.129-4.06c-.56-.747-.793-1.306-.793-1.96V2.667c0-.839.374-1.54 1.447-1.632z",
    perplexity: "M22.3977 7.0896h-2.3106V.0676l-7.5094 6.3542V.1577h-1.1554v6.1966L4.4904 0v7.0896H1.6023v10.3976h2.8882V24l6.932-6.3591v6.2005h1.1554v-6.0469l6.9318 6.1807v-6.4879h2.8882V7.0896zm-3.4657-4.531v4.531h-5.355l5.355-4.531zm-13.2862.0676 4.8691 4.4634H5.6458V2.6262zM2.7576 16.332V8.245h7.8476l-6.1149 6.1147v1.9723H2.7576zm2.8882 5.0404v-3.8852h.0001v-2.6488l5.7763-5.7764v7.0111l-5.7764 5.2993zm12.7086.0248-5.7766-5.1509V9.0618l5.7766 5.7766v6.5588zm2.8882-5.0652h-1.733v-1.9723L13.3948 8.245h7.8478v8.087z",
    playwright: "M23.996 7.462c-.056.837-.257 2.135-.716 3.85-.995 3.715-4.27 10.874-10.42 9.227-6.15-1.65-5.407-9.487-4.412-13.201.46-1.716.934-2.94 1.305-3.694.42-.853.846-.289 1.815.523.684.573 2.41 1.791 5.011 2.488 2.601.697 4.706.506 5.583.352 1.245-.219 1.897-.494 1.834.455Zm-9.807 3.863s-.127-1.819-1.773-2.286c-1.644-.467-2.613 1.04-2.613 1.04Zm4.058 4.539-7.769-2.172s.446 2.306 3.338 3.153c2.862.836 4.43-.98 4.43-.981Zm2.701-2.51s-.13-1.818-1.773-2.286c-1.644-.469-2.612 1.038-2.612 1.038ZM8.57 18.23c-4.749 1.279-7.261-4.224-8.021-7.08C.197 9.831.044 8.832.003 8.188c-.047-.73.455-.52 1.415-.354.677.118 2.3.261 4.308-.28a11.28 11.28 0 0 0 2.41-.956c-.058.197-.114.4-.17.61-.433 1.618-.827 4.055-.632 6.426-1.976.732-2.267 2.423-2.267 2.423l2.524-.715c.227 1.002.6 1.987 1.15 2.838a5.914 5.914 0 0 1-.171.049Zm-4.188-6.298c1.265-.333 1.363-1.631 1.363-1.631l-3.374.888s.745 1.076 2.01.743Z",
    posthog: "M9.854 14.5 5 9.647.854 5.5A.5.5 0 0 0 0 5.854V8.44a.5.5 0 0 0 .146.353L5 13.647l.147.146L9.854 18.5l.146.147v-.049c.065.03.134.049.207.049h2.586a.5.5 0 0 0 .353-.854L9.854 14.5zm0-5-4-4a.487.487 0 0 0-.409-.144.515.515 0 0 0-.356.21.493.493 0 0 0-.089.288V8.44a.5.5 0 0 0 .147.353l9 9a.5.5 0 0 0 .853-.354v-2.585a.5.5 0 0 0-.146-.354l-5-5zm1-4a.5.5 0 0 0-.854.354V8.44a.5.5 0 0 0 .147.353l4 4a.5.5 0 0 0 .853-.354V9.854a.5.5 0 0 0-.146-.354l-4-4zm12.647 11.515a3.863 3.863 0 0 1-2.232-1.1l-4.708-4.707a.5.5 0 0 0-.854.354v6.585a.5.5 0 0 0 .5.5H23.5a.5.5 0 0 0 .5-.5v-.6c0-.276-.225-.497-.499-.532zm-5.394.032a.8.8 0 1 1 0-1.6.8.8 0 0 1 0 1.6zM.854 15.5a.5.5 0 0 0-.854.354v2.293a.5.5 0 0 0 .5.5h2.293c.222 0 .39-.135.462-.309a.493.493 0 0 0-.109-.545L.854 15.501zM5 14.647.854 10.5a.5.5 0 0 0-.854.353v2.586a.5.5 0 0 0 .146.353L4.854 18.5l.146.147h2.793a.5.5 0 0 0 .353-.854L5 14.647z",
    redis: "M22.71 13.145c-1.66 2.092-3.452 4.483-7.038 4.483-3.203 0-4.397-2.825-4.48-5.12.701 1.484 2.073 2.685 4.214 2.63 4.117-.133 6.94-3.852 6.94-7.239 0-4.05-3.022-6.972-8.268-6.972-3.752 0-8.4 1.428-11.455 3.685C2.59 6.937 3.885 9.958 4.35 9.626c2.648-1.904 4.748-3.13 6.784-3.744C8.12 9.244.886 17.05 0 18.425c.1 1.261 1.66 4.648 2.424 4.648.232 0 .431-.133.664-.365a100.49 100.49 0 0 0 5.54-6.765c.222 3.104 1.748 6.898 6.014 6.898 3.819 0 7.604-2.756 9.33-8.965.2-.764-.73-1.361-1.261-.73zm-4.349-5.013c0 1.959-1.926 2.922-3.685 2.922-.941 0-1.664-.247-2.235-.568 1.051-1.592 2.092-3.225 3.21-4.973 1.972.334 2.71 1.43 2.71 2.619z",
    sentry: "M13.91 2.505c-.873-1.448-2.972-1.448-3.844 0L6.904 7.92a15.478 15.478 0 0 1 8.53 12.811h-2.221A13.301 13.301 0 0 0 5.784 9.814l-2.926 5.06a7.65 7.65 0 0 1 4.435 5.848H2.194a.365.365 0 0 1-.298-.534l1.413-2.402a5.16 5.16 0 0 0-1.614-.913L.296 19.275a2.182 2.182 0 0 0 .812 2.999 2.24 2.24 0 0 0 1.086.288h6.983a9.322 9.322 0 0 0-3.845-8.318l1.11-1.922a11.47 11.47 0 0 1 4.95 10.24h5.915a17.242 17.242 0 0 0-7.885-15.28l2.244-3.845a.37.37 0 0 1 .504-.13c.255.14 9.75 16.708 9.928 16.9a.365.365 0 0 1-.327.543h-2.287c.029.612.029 1.223 0 1.831h2.297a2.206 2.206 0 0 0 1.922-3.31z",
    shadcnui: "M22.219 11.784 11.784 22.219c-.407.407-.407 1.068 0 1.476.407.407 1.068.407 1.476 0L23.695 13.26c.407-.408.407-1.069 0-1.476-.408-.407-1.069-.407-1.476 0ZM20.132.305.305 20.132c-.407.407-.407 1.068 0 1.476.408.407 1.069.407 1.476 0L21.608 1.781c.407-.407.407-1.068 0-1.476-.408-.407-1.069-.407-1.476 0Z",
    supabase: "M11.9 1.036c-.015-.986-1.26-1.41-1.874-.637L.764 12.05C-.33 13.427.65 15.455 2.409 15.455h9.579l.113 7.51c.014.985 1.259 1.408 1.873.636l9.262-11.653c1.093-1.375.113-3.403-1.645-3.403h-9.642z",
    todoist: "M21 0H3C1.35 0 0 1.35 0 3v3.858s3.854 2.24 4.098 2.38c.31.18.694.177 1.004 0 .26-.147 8.02-4.608 8.136-4.675.279-.161.58-.107.748-.01.164.097.606.348.84.48.232.134.221.502.013.622l-9.712 5.59c-.346.2-.69.204-1.048.002C3.478 10.907.998 9.463 0 8.882v2.02l4.098 2.38c.31.18.694.177 1.004 0 .26-.147 8.02-4.609 8.136-4.676.279-.16.58-.106.748-.008.164.096.606.347.84.48.232.133.221.5.013.62-.208.121-9.288 5.346-9.712 5.59-.346.2-.69.205-1.048.002C3.478 14.951.998 13.506 0 12.926v2.02l4.098 2.38c.31.18.694.177 1.004 0 .26-.147 8.02-4.609 8.136-4.676.279-.16.58-.106.748-.009.164.097.606.348.84.48.232.133.221.502.013.622l-9.712 5.59c-.346.199-.69.204-1.048.001C3.478 18.994.998 17.55 0 16.97V21c0 1.65 1.35 3 3 3h18c1.65 0 3-1.35 3-3V3c0-1.65-1.35-3-3-3z",
    webflow: "m24 4.515-7.658 14.97H9.149l3.205-6.204h-.144C9.566 16.713 5.621 18.973 0 19.485v-6.118s3.596-.213 5.71-2.435H0V4.515h6.417v5.278l.144-.001 2.622-5.277h4.854v5.244h.144l2.72-5.244H24Z",
  };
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
  // Integrations › Plugins, the public registry of MCP servers. The core asks it
  // for the text in the field, by a press alone. Everything in an answer was
  // written by strangers: it is put on the page as text, and what is added goes
  // through the page of an entry (stEntryView) like one that comes with the
  // program.

  /** The last question and its answer. */
  const stReg = { seq: 0, query: "", busy: false, result: null, error: "" };

  /** Why an entry cannot be added from here. @param {string} blocked */
  const stBlockedWords = (blocked) =>
    i18n("st.plug.reg.blocked." + (["arguments", "version", "characters", "unsafe"].includes(blocked) ? blocked : "package"));

  /** A server of the registry as an entry of the list. */
  function stFoundEntry(s) {
    const env = s.env || [];
    const runs = Boolean(s.url || (s.command || []).length);
    const blocked = s.blocked || (runs ? "" : "package");
    return {
      id: s.id,
      name: s.name,
      title: s.title,
      description: s.description,
      publisher: s.publisher,
      homepage: s.homepage,
      url: s.url,
      command: s.url ? undefined : stCommandLine(s.command),
      // A stranger chose the names: which variable goes there, the person types.
      foreign: true,
      bearer: s.bearer ? "token" : undefined,
      env: env.map((v) => v.name + "=" + (v.value || "")),
      keys: env.filter((v) => v.secret).map((v) => v.name),
      envRequired: env.length > 0,
      blocked,
      note: [
        i18n("st.plug.reg.note", { id: s.id, version: s.version || "" }),
        blocked ? "" : i18n("st.plug.reg.care"),
        (s.optional || []).length ? i18n("st.plug.reg.optional", { names: s.optional.join(", ") }) : "",
      ].filter(Boolean).join(" "),
    };
  }

  /** @param {any} msg */
  function stFoundInRegistry(msg) {
    if (msg.seq !== stReg.seq) return; // of an older question
    stReg.busy = false;
    stReg.result = msg.result || {};
    stPlug.update();
  }

  /** @returns {{update: (query: string) => void, focus: () => void}} */
  function stRegistryPart(host, openEntry) {
    const sect = stEl("section", "st-sect");
    sect.setAttribute("data-row", "registry");
    const label = stEl("label", "st-plug-field");
    const field = stEl("input", "st-input");
    field.type = "search";
    field.autocomplete = "off";
    field.maxLength = 100;
    field.value = stReg.query; // the page is drawn anew in another language
    field.setAttribute("data-registry-query", "");
    const line = stEl("span", "st-plug-line");
    const go = stButton(i18n("st.plug.reg.go"), ask);
    go.setAttribute("data-act", "searchRegistry");
    line.append(field, go);
    const name = stEl("span", "st-plug-line");
    name.append(stEl("span", "st-row-name", i18n("st.plug.reg.name")), stScope());
    label.append(name, stEl("span", "st-row-hint", i18n("st.plug.reg.hint")));
    label.setAttribute("for", (field.id = "st-registry-query"));
    const status = stEl("div", "st-status");
    status.setAttribute("role", "status");
    status.hidden = true;
    const cards = stEl("div", "st-plugs");
    const box = stEl("div", "st-plug-reg");
    box.append(label, line, status);
    sect.append(stEl("h2", "st-sect-title", i18n("st.plug.reg.title")), box, cards);
    host.appendChild(sect);
    field.addEventListener("keydown", (ev) => {
      if (ev.key !== "Enter") return;
      ev.preventDefault();
      ask();
    });

    function ask() {
      const query = field.value.trim();
      if (!query || (stReg.busy && query === stReg.query)) return;
      Object.assign(stReg, { seq: stReg.seq + 1, query, busy: true, result: null, error: "" });
      const seq = stReg.seq;
      stSend({ type: "searchRegistry", query, seq }, {
        status: stEl("div"), // said in the part's own words
        quiet: true,
        failed: (error) => {
          if (seq !== stReg.seq) return;
          Object.assign(stReg, { busy: false, error });
          stPlug.update();
        },
      });
      stPlug.update();
    }

    function card(s) {
      const node = stEl("div", "st-plug");
      node.setAttribute("data-row", "found:" + s.id);
      const open = stEl("button", "st-plug-open");
      open.type = "button";
      open.setAttribute("data-open-plugin", s.id);
      const text = stEl("span", "st-plug-text");
      const e = stFoundEntry(s);
      text.append(stEl("span", "st-row-name", stEntryTitle(e)), stEl("span", "st-row-hint", stEntryLine(e)), stEl("span", "st-row-hint st-mono", String(s.id)));
      if (e.blocked) text.appendChild(stEl("span", "st-plug-no", stBlockedWords(e.blocked)));
      open.append(stPluginIcon("", stEntryTitle(e)), text);
      open.addEventListener("click", () => openEntry(node.stEntry, open));
      const pip = stEl("span", "st-pip");
      const side = stEl("span", "st-plug-side");
      side.append(stScope(), pip);
      node.append(open, side);
      node.stRefresh = () => {
        const there = stServerOf(node.stEntry);
        const says = there && stServerSays(there);
        stPip(pip, says ? says.brief || says.word : "", says ? says.state : "");
      };
      return node;
    }

    let filter = "";
    return {
      focus: () => field.focus(),
      update(query) {
        // What was looked for in the list is there to be asked for, until
        // something else is typed here.
        if (query !== filter && field.value === filter) field.value = query;
        filter = query;
        const r = stReg.result || {};
        const servers = r.servers || [];
        if (stReg.busy) stSay(status, i18n("st.plug.reg.busy"), "busy");
        else if (stReg.error) stSay(status, i18n("st.plug.reg.failed", { detail: stReg.error }), "error");
        else if (r.problem) stSay(status, i18n("st.plug.reg.problem." + (["offline", "slow", "refused"].includes(r.problem) ? r.problem : "unreadable")), "error");
        else if (stReg.result && !servers.length) stSay(status, i18n("st.plug.reg.none", { q: stReg.query }));
        else stSay(status, r.more ? i18n("st.plug.reg.more") : "");
        stKeyed(cards, [...new Map(servers.map((s) => [s.id, s])).values()], (s) => s.id, card, (node, s) => {
          node.stEntry = stFoundEntry(s);
          node.stRefresh();
        });
      },
    };
  }
  // Integrations › Plugins, the sign-in to a server in the browser. The core
  // begins it and waits for its end; the page to sign in at is opened from here,
  // and only for a sign-in that was pressed here.

  /** @param {string} name */
  function stSignIn(name) {
    const one = { state: "starting", rid: 0, id: "", error: "" };
    const failed = (error) => {
      if (one.state !== "starting" || stPlug.signIns.get(name) !== one) return; // cancelled, or another took its place
      Object.assign(one, { state: "failed", error });
      stPlug.update();
    };
    stPlug.signIns.set(name, one);
    if (!stTrusted()) return failed(i18n("st.plug.untrusted"));
    // A refusal is said at the server: this status is on no page.
    one.rid = stSend({ type: "signInMCP", name }, { status: stEl("div"), quiet: true, failed });
    stPlug.update();
  }

  /** End it; before there is a page the core knows it by the server alone. */
  function stCancelSignIn(name, at) {
    const quietly = { status: stEl("div"), quiet: true };
    if (at.id) return stSend({ type: "cancelSignInMCP", name, id: at.id }, quietly);
    at.state = "cancelled";
    stSend({ type: "cancelSignInMCP", name }, quietly);
    stPlug.update();
  }

  /** The reasons the core has a code for; one with words of the server has them in brackets. */
  const ST_SIGN_IN_WHY = ["timeout", "no_page", "bad_page", "refused", "no_token", "again", "not_asked", "not_saved", "no_sign_in", "no_secret", "closing", "server"];
  const stSignInWhy = (msg) =>
    ST_SIGN_IN_WHY.includes(msg.code) ? i18n("st.plug.login.why." + msg.code, { detail: msg.detail || "" }).replace(/ \(\)$/, "") : String(msg.error || "");

  const stOpenSignIn = (at) => vscode.postMessage({ type: "openExternal", url: at.url });

  /** What the core says of a sign-in. @param {any} msg */
  function stSignInTold(msg) {
    const at = stPlug.signIns.get(msg.name);
    if (!at || at.rid !== msg.rid) return; // another project's, or an older one
    if (msg.state === "waiting") {
      at.id = msg.id;
      if (at.state === "cancelled") return void stCancelSignIn(msg.name, at); // the page came all the same
      if (at.state !== "starting") return;
      const web = /^https?:\/\//i.test(String(msg.url));
      if (web) {
        Object.assign(at, { state: "waiting", url: msg.url });
        stOpenSignIn(at);
      } else {
        Object.assign(at, { state: "failed", code: "bad_page" });
        stSend({ type: "cancelSignInMCP", name: msg.name, id: msg.id }, { status: stEl("div"), quiet: true });
      }
    } else if (msg.state === "signed_in") {
      stPlug.signIns.delete(msg.name);
      return stCheckServer(msg.name); // started again when it answers, see stRevive
    } else if (at.state !== "failed") {
      Object.assign(at, { state: msg.state === "cancelled" ? "cancelled" : "failed", code: msg.code, detail: msg.detail, error: msg.error });
    }
    stPlug.update();
  }

  /** The sign-in under the words that it is needed; `held`: the focus was here. */
  function stSignInPart(host, name, held) {
    const at = stPlug.signIns.get(name) || { state: "" };
    const row = stEl("div", "st-plug-login");
    const act = (id, label, does, kind) => {
      const b = stButton(i18n(label), does, kind);
      b.setAttribute("data-act", id);
      row.appendChild(b);
    };
    const words = {
      starting: () => i18n("st.plug.login.start"),
      waiting: () => i18n("st.plug.login.wait"),
      failed: () => i18n("st.plug.login.failed", { detail: stSignInWhy(at) || i18n("set.mcp.unknown") }),
      cancelled: () => i18n("st.plug.login.cancelled"),
    }[at.state];
    const said = stEl("p", at.state === "failed" ? "st-plug-bad" : "", words ? words() : "");
    said.setAttribute("role", "status");
    said.setAttribute("tabindex", "-1");
    if (at.state === "waiting") act("signInAgain", "st.plug.login.again", () => stOpenSignIn(at));
    if (at.state === "waiting" || at.state === "starting") act("signInCancel", "st.plug.login.cancel", () => stCancelSignIn(name, at), "quiet");
    else act("signInMCP", "st.plug.login.go", () => stSignIn(name), "primary");
    if (words) host.appendChild(said);
    if (row.children.length) host.appendChild(row);
    const command = stLoginCommand(name);
    if (command && at.state !== "starting" && at.state !== "waiting") {
      const line = stEl("div", "st-plug-login");
      stCommandToCopy(line, command);
      host.append(stEl("p", "st-row-hint", i18n("st.plug.login.or")), line);
    }
    // The button that was pressed has gone; the words are where it went.
    if (held) (words ? said : row.children[0]).focus();
  }
  // Integrations › Plugins, what is there: the project's servers, how each of
  // them is doing. The form of one is pages-mcp-form.js, what can be added
  // pages-mcp-catalog.js, the page around them pages-mcp-page.js.

  /** What the page remembers of itself, of one project. */
  const stPlug = {
    path: "",
    tab: "plugins",
    /** The groups shown whole. */
    whole: new Set(),
    /** The servers asked whether they start, and what they answered. */
    checking: new Set(),
    answers: new Map(),
    /** The sign-ins begun here, by server (pages-mcp-signin.js). */
    signIns: new Map(),
    update: () => {},
  };

  /**
   * Whether this project's servers may run at all. Until the core has said, no;
   * a core that knows no trust asks for none.
   */
  function stTrusted() {
    const t = st.host.trust;
    if (!t) return st.host.missing.includes("workspace.trust_status");
    return !t.enforced || Boolean(t.trusted);
  }

  const stServers = () => (st.state && st.state.mcp && st.state.mcp.servers) || [];
  const stServer = (name) => stServers().find((s) => String(s.name || "").toLowerCase() === String(name || "").toLowerCase());

  /** The command as it is typed: a word with a space or a quote in it is in quotes. */
  const stCommandLine = (command) =>
    (command || []).map((w) => (/[\s"']|^$/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(" ");

  /**
   * Whether a typed command would come apart where nobody meant it to: a quote
   * that opens inside a word or is not closed, or a word that goes on after one.
   * (An apostrophe alone, as in a name, is a letter.)
   */
  function stUnclearCommand(text) {
    const words = Array.from(text.matchAll(/("[^"]*"|'[^']*')(\S?)|(\S+)/g));
    const odd = (mark) => words.filter((m) => m[3] && m[3].split(mark).length % 2 === 0);
    return words.some((m) => m[2] || /^'/.test(m[3] || "")) || odd('"').length > 0 || odd("'").length > 1;
  }

  /**
   * How a server is doing: the word for it, and what is wrong. The answer of a
   * check stands until the core's own word of the server changes; one that came
   * before the first word (status null) does not stand against a bad one.
   * `brief` is the word where there is room for one.
   * @returns {{word: string, brief?: string, state: string, login?: boolean, error?: string, missing?: string[]}}
   */
  function stServerSays(s) {
    if (stPlug.checking.has(s.name)) return { word: i18n("st.plug.checking"), state: "" };
    if (s.disabled) return { word: i18n("st.plug.off"), state: "" };
    let a = stPlug.answers.get(s.name);
    if (a && a.status === null && !(a.ok && ["error", "stopped"].includes(s.status))) a.status = s.status;
    if (a && a.status !== s.status) {
      stPlug.answers.delete(s.name);
      a = undefined;
    }
    // One that only waits for the person is not broken.
    const broken = (error, missing) => {
      const login = stNeedsSignIn(s, String(error || ""));
      return { word: i18n(login ? "st.plug.need_login" : "st.plug.broken"), state: login ? "warn" : "error", login, error: String(error || ""), missing };
    };
    if (a && !a.ok) return broken(a.error, a.missingEnv);
    if (!a && s.status === "error") return broken(s.error, s.missing_env);
    if (!a && s.status === "stopped") return { word: i18n("set.mcp.stopped"), state: "warn" };
    const n = s.status === "running" ? Number(s.tool_count) || 0 : ((a && a.tools) || []).length;
    const missing = (a ? a.missingEnv : s.missing_env) || [];
    return { word: i18n(n === 1 ? "st.plug.works_one" : "st.plug.works_n", { n }), brief: i18n(missing.length ? "st.plug.unset" : "st.plug.works"), state: missing.length ? "warn" : "ok", missing };
  }

  const stNeedsSignIn = (s, error) => /not authenticated|orchestra mcp login/i.test(error) || Boolean(s.oauth && /\b401\b|unauthori[sz]ed/i.test(error));

  /** Why a server did not start, in words with what to do. */
  function stWhyBroken(s, error, missing) {
    if (stNeedsSignIn(s, error)) return i18n("st.plug.why.login");
    const typed = error.match(/cannot be handed to (\S+) as it was typed/);
    if (typed) return i18n("st.plug.why.typed", { name: typed[1] });
    // Of the start alone: a program that ran can miss a file of its own.
    if (/executable file not found|cannot find the (file|path)|no such file or directory/i.test(error.split("it printed:")[0])) {
      const program = (error.match(/exec: "([^"]+)"/) || [])[1] || (s.command || [])[0] || "";
      if (/^(npx|npm|node)\b/i.test(program)) return i18n("st.plug.why.node");
      if (/^uvx?\b/i.test(program)) return i18n("st.plug.why.uv");
      if (program) return i18n("st.plug.why.program", { name: program });
    }
    if (missing && missing.length) return i18n("st.plug.why.missing", { name: missing.join(", ") });
    if (/\b(401|403)\b|unauthori[sz]ed|forbidden|(invalid|bad|wrong) (api[ _-]?)?(key|token|credentials)/i.test(error)) {
      const keyed = s.bearer_token_env || Object.keys(s.env || {}).length;
      return i18n(!s.url || keyed ? "st.plug.why.key" : "st.plug.why.refused");
    }
    if (/ENOTFOUND|EAI_AGAIN|ECONNREFUSED|ECONNRESET|ETIMEDOUT|getaddrinfo|dial tcp|connectex|no such host|connection refused|network is unreachable|dns error|error sending request/i.test(error)) {
      if (/^https?:\/\/(127\.0\.0\.1|localhost)\b/.test(s.url || "")) return i18n("st.plug.why.local", { url: s.url });
      return i18n("st.plug.why.network");
    }
    if (/deadline exceeded|timed? ?out/i.test(error)) return i18n(s.url ? "st.plug.why.silent" : "st.plug.why.slow");
    return i18n("st.plug.why.other");
  }

  /** A command to run by hand, copied by a press. */
  function stCommandToCopy(host, command) {
    if (host.getAttribute("data-command") === command) return;
    host.setAttribute("data-command", command);
    host.textContent = "";
    const copy = stButton(i18n("st.plug.copy"), () =>
      navigator.clipboard.writeText(command).then(
        () => (copy.textContent = i18n("st.plug.copied")),
        () => stToast(i18n("st.plug.copy_failed"), "error")
      )
    );
    copy.setAttribute("data-copy", "");
    host.append(stEl("code", "", command), copy);
  }

  /**
   * The command that signs in to a server, for any terminal: a name of plain
   * characters as it is, one with spaces or other letters in double quotes. Any
   * other has something a shell takes for its own, quoted or not: no command.
   */
  function stLoginCommand(name) {
    if (/^[A-Za-z0-9_.][A-Za-z0-9_.-]*$/.test(name)) return "orchestra mcp login " + name;
    return /^[\p{L}\p{N}_.][\p{L}\p{N}_. -]*$/u.test(name) ? `orchestra mcp login "${name}"` : "";
  }

  /** What is wrong with a server, under its name; nothing when nothing is. */
  function stTrouble(host, s, says) {
    const wrong = Boolean(says && (says.state === "error" || says.login || (says.missing || []).length));
    const sig = wrong ? JSON.stringify([s.name, says.error, says.missing, stPlug.signIns.get(s.name)]) : "";
    host.hidden = !wrong;
    if (host.getAttribute("data-sig") === sig) return;
    host.setAttribute("data-sig", sig);
    const held = host.contains(document.activeElement);
    host.textContent = "";
    if (!wrong) return;
    const why = stWhyBroken(s, says.error || "", says.missing);
    host.appendChild(stEl("p", "", why));
    if (says.login) stSignInPart(host, s.name, held);
    // What it said itself: the words above are a guess from it. The core's own
    // word that nobody has signed in yet is no more than they say.
    if (says.error && !/not authenticated, (run:|and its name)/.test(says.error)) host.appendChild(stEl("p", "st-plug-raw", says.error));
  }

  /** Start a saved server for a moment and see what comes of it. */
  function stCheckServer(name) {
    if (!name || !stTrusted()) return;
    stPlug.checking.add(name);
    stPlug.answers.delete(name);
    const over = () => {
      stPlug.checking.delete(name);
      stPlug.update();
    };
    stSend({ type: "testMCP", name }, { quiet: true, failed: over });
    stPlug.update();
  }

  /** What the check found. @param {any} r */
  function stCheckAnswered(r) {
    if (!stPlug.checking.delete(r.name)) return; // a form's own check, or another project's
    const s = stServer(r.name);
    stPlug.answers.set(r.name, { ...r, status: s ? s.status : null });
    if (r.ok && s) stRevive(s);
    stPlug.update();
  }

  /**
   * A server the core could not start and that answers now is started again: a
   * package that was still downloading, a sign-in made meanwhile.
   */
  function stRevive(s) {
    if (s.disabled || !["error", "stopped"].includes(s.status) || !stTrusted()) return;
    const over = () => {
      stPlug.answers.delete(s.name);
      stPlug.update();
    };
    stSend({ type: "setMCPDisabled", name: s.name, disabled: false }, { done: over, failed: over });
  }

  /** A server of the project: how it is doing, what can be done with it, its form. */
  function stServerItem(name) {
    const item = stEl("div", "st-item");
    item.setAttribute("data-row", "server:" + name);
    const bar = stEl("div", "st-item-bar");
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", "server:" + name);
    const icon = stEl("span", "st-ico");
    const text = stEl("span", "st-item-text");
    const title = stEl("span", "st-row-name", name);
    const line = stEl("span", "st-row-hint");
    text.append(title, line);
    const pip = stEl("span", "st-pip");
    head.append(icon, text, stScope(), pip);
    const status = stEl("div", "st-status");
    status.hidden = true;
    status.setAttribute("role", "status");
    const why = stEl("div", "st-plug-why");
    const ask = stEl("div", "st-ask");
    ask.hidden = true;
    const body = stEl("div", "st-item-body");
    body.hidden = true;

    const dots = stIconButton("dots", i18n("st.plug.actions", { name }));
    dots.setAttribute("data-menu", "server:" + name);
    function turn(on) {
      if (on && !stTrusted()) return stSay(status, i18n("st.plug.untrusted"), "error");
      const forget = () => {
        stPlug.answers.delete(name);
        stSay(status, "");
      };
      stSend({ type: "setMCPDisabled", name, disabled: !on }, { status, done: forget });
    }
    const menu = stMenu(dots, () => {
      const off = Boolean((stServer(name) || {}).disabled);
      return [
        ["setMCPDisabled", i18n(off ? "set.mcp.enable" : "set.mcp.disable"), () => turn(off)],
        ...(off ? [] : [["testMCP", i18n("st.mcp.check"), () => (stTrusted() ? stCheckServer(name) : stSay(status, i18n("st.plug.untrusted"), "error"))]]),
        ["editMCP", i18n("st.plug.edit"), () => item.stOpen()],
        ["deleteMCP", i18n("set.mcp.remove"), () =>
          stAsk(ask, stEl("span", "", i18n("st.confirm_delete", { name })), i18n("set.mcp.remove"), dots, () =>
            stSend({ type: "deleteMCP", name }, { status }), "danger"), "danger"],
      ];
    });
    bar.append(head, menu);
    item.append(bar, status, why, ask, body);

    let form = null;
    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      item.hidden = false;
      if (!body.hidden) return;
      const first = !form;
      if (first) form = stServerForm(body, name);
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      form.show();
      if (first) form.probe();
    };
    body.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stOpen = open;
    item.stAnswer = (r) => form && form.answer(r);
    let drawn = null;
    item.stRefresh = () => {
      const s = stServer(name);
      if (!s) return;
      const e = stEntryOf(s);
      const sig = e ? stEntryId(e) : "";
      if (drawn !== sig) {
        drawn = sig;
        icon.textContent = "";
        icon.appendChild(stPluginIcon(e && e.mark, name));
      }
      // Its own name when it has one: two of a kind are told apart by it.
      title.textContent = e && stEntryName(e) === s.name ? stEntryTitle(e) : s.name;
      line.textContent = (e && stEntryLine(e)) || s.url || stCommandLine(s.command);
      const says = stServerSays(s);
      stPip(pip, says.word, says.state);
      stTrouble(why, s, says);
      if (form) form.show();
    };
    return item;
  }
  // Application › Notices: what a chat out of sight tells of, and whether the
  // system says it too while the window is not in front (82-notify.js).

  const noticesPage = stAppPage({
    id: "notices",
    category: "application",
    title: "ntf.title",
    icon: "bell",
    rows(host) {
      const when = stCard(host, i18n("ntf.when"));
      for (const key of ["ask", "done"]) {
        stAppSetting(when, key, { name: i18n("ntf." + key), hint: i18n(`ntf.${key}_hint`), type: "switch", read: () => st.app.notices[key] });
      }
      when.after(stEl("p", "st-why", i18n("ntf.when_hint")));

      const out = stCard(host, i18n("ntf.out"));
      const { where } = st.app.notices.system;
      if (where === "none") {
        stRow(out, { key: "app:system", name: i18n("ntf.system"), hint: i18n("ntf.none"), scope: "app" });
        return;
      }
      const system = stAppSetting(out, "system", {
        name: i18n("ntf.system"), hint: i18n("ntf.system_" + where), type: "switch", read: () => st.app.notices.system.on,
      });
      let said = false;
      return () => {
        // For as long as it is so, and not only after the press that met it.
        const { refused } = st.app.notices.system;
        if (refused) stSay(system.status, i18n("ntf.refused"), "error");
        else if (said) stSay(system.status, "");
        said = refused;
      };
    },
  });
  // Models › Providers: what the project talks to, its address and key, and
  // which of its models answers.

  /** A model's context, short: "128k ctx". @param {number=} n */
  function stContext(n) {
    if (!n || n <= 0) return "";
    const [unit, size] = n >= 1_000_000 ? ["M", 1_000_000] : n >= 1000 ? ["k", 1000] : ["", 1];
    const v = n / size;
    return (v >= 100 ? Math.round(v) : Math.round(v * 10) / 10) + unit + " ctx";
  }

  const stProviders = () => (st.catalog && st.catalog.providers) || [];
  const stActiveProvider = () => (st.catalog && (st.catalog.activeProvider || st.catalog.active_provider)) || "";
  const stActiveModel = () => (st.catalog && (st.catalog.activeModel || st.catalog.active_model)) || "";

  /**
   * The marks the shared set draws in colour on a tile: here the glyph alone, in
   * the colour of the text like the rest. A filter cannot take a tile away.
   */
  const ST_MARKS = {
    vllm: '<path d="M7 17 12 7l5 10h-2.2l-.8-1.6H10l-.8 1.6H7zm3.2-3.2h3.6L12 9.4 10.2 13.8z"/>',
    groq: '<path d="M8 8h8v2h-3v6h-2v-6H8V8z"/>',
    together: '<circle cx="9" cy="12" r="2.5"/><circle cx="15" cy="12" r="2.5"/>',
    moonshot: '<path d="M14 6a5.5 5.5 0 1 1-4.5 8.7A4.5 4.5 0 0 0 14 6z"/>',
    cerebras: '<path d="M7 8h10v2H7V8zm0 4h7v2H7v-2zm0 4h10v2H7v-2z"/>',
    fireworks:
      '<path d="M12 5l1 3 3 1-3 1-1 3-1-3-3-1 3-1 1-3zm-5 9 .8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2zm10 0 .8 2 2 .8-2 .8-.8 2-.8-2-2-.8 2-.8.8-2z"/>',
  };

  const stLogo = (key) => {
    const mark = ST_MARKS[String(key).toLowerCase()];
    return mark ? '<svg viewBox="4 4 16 16" fill="currentColor" aria-hidden="true">' + mark + "</svg>" : providerLogoHtml(key);
  };

  /** Set up by the person: it has its own card, and what is wrong with it shows. */
  const stConnected = (p) => Boolean(p.active || p.configured || p.api_key_set);

  /** @returns {[string, string]} the word and its colour */
  function stProviderState(p) {
    const lacks = p.needs_key && !p.api_key_set ? "set.badge.needs_key" : p.custom && !p.api_base ? "set.badge.needs_url" : "";
    // Nothing is wrong with a provider nobody set up: no colour, no dot.
    if (!stConnected(p)) return lacks ? [i18n(lacks), "plain"] : ["", ""];
    if (p.models_error) return [i18n("set.badge.error"), "error"];
    if (lacks) return [i18n(lacks), "warn"];
    // Green is a server's answer, not a form that is filled in.
    const heard = st.probed === "*" || st.probed === p.key;
    if (p.active) return [i18n("set.badge.active"), heard ? "ok" : ""];
    if (!heard) return [i18n("st.unchecked"), ""];
    if (p.ready && p.model_count > 0) return [i18n("set.badge.models_n", { n: p.model_count }), "ok"];
    return p.ready ? [i18n("set.badge.ready"), "ok"] : ["", ""];
  }

  /** One provider: a header that opens, and its form and models under it. */
  function stProviderItem(p) {
    const key = p.key;
    const item = stEl("div", "st-item");
    const head = stEl("button", "st-item-head");
    head.type = "button";
    head.setAttribute("aria-expanded", "false");
    head.setAttribute("data-open", key);
    const logo = stEl("span", "st-logo");
    logo.innerHTML = stLogo(key);
    const text = stEl("span", "st-item-text");
    text.append(stEl("span", "st-row-name"), stEl("span", "st-row-hint"));
    const pip = stEl("span", "st-pip");
    const chev = stEl("span", "st-ico st-chev");
    chev.innerHTML = orchIconMarkup("chevron-down", { size: "sm" });
    head.append(logo, text, stScope(), pip, chev);
    // A row for search: it has a name and a hint like any other.
    item.setAttribute("data-row", "provider:" + key);
    item.appendChild(head);

    const body = stEl("div", "st-item-body");
    body.hidden = true;
    item.appendChild(body);
    const now = () => stProviders().find((x) => x.key === key) || p;
    let filled = false;
    let refreshModels = () => {};

    function fill() {
      filled = true;
      const base = stSetting(body, {
        key: "apiBase:" + key,
        name: i18n("set.prov.api_base"),
        type: "text",
        placeholder: "http://127.0.0.1:8000/v1",
        read: () => now().api_base || "",
      });
      const secret = stSetting(body, {
        key: "apiKey:" + key,
        name: i18n("set.prov.api_key"),
        type: "password",
        read: () => "",
      });
      const show = stButton(i18n("set.prov.show"), () => {
        const hidden = secret.input.type === "password";
        secret.input.type = hidden ? "text" : "password";
        show.textContent = i18n(hidden ? "set.prov.hide" : "set.prov.show");
      });
      secret.control.appendChild(show);
      const form = () => ({
        provider: key,
        apiBase: st.drafts.get("apiBase:" + key) || "",
        apiKey: st.drafts.get("apiKey:" + key) || "",
      });
      const drafts = () => stDrafts("apiBase:" + key, "apiKey:" + key);
      // What the server said to the check: the core asks it before it answers.
      const checked = (keyKept) => {
        const cur = now();
        const answered = !cur.models_error && Boolean(cur.ready || cur.model_count > 0);
        const found = cur.models_error
          ? i18n("st.prov.check_failed", { detail: cur.models_error })
          : answered
            ? i18n("st.prov.check_ok", { n: cur.model_count || (cur.models || []).length })
            // Nothing was asked: there is not enough to ask with.
            : i18n("set.models.configure_first");
        // Only a key makes the check keep anything.
        const unsaved = !keyKept && st.drafts.has("apiBase:" + key);
        stSay(actions.status, found + (unsaved ? " " + i18n("st.prov.not_saved_yet") : ""), cur.models_error ? "error" : answered ? "ok" : "");
      };
      const actions = stActions(body);
      const test = stButton(i18n("st.prov.test"), () => {
        const sent = form();
        const forget = sent.apiKey ? drafts() : null;
        stSay(actions.status, i18n("st.prov.checking"), "busy");
        stSend({ type: "refreshModels", ...sent }, {
          button: test,
          status: actions.status,
          quiet: true,
          done: () => {
            if (forget) forget();
            checked(Boolean(sent.apiKey));
            stRender();
          },
        });
      });
      test.setAttribute("data-act", "refreshModels");
      const save = stButton(
        i18n("set.save"),
        () => stSend({ type: "saveModels", ...form() }, { button: save, status: actions.status, done: drafts() }),
        "primary"
      );
      save.setAttribute("data-act", "saveModels");
      actions.row.append(test, save);

      const models = stRow(body, {
        key: "model:" + key,
        name: i18n("set.prov.model"),
        hint: " ",
        wide: true,
      });
      const search = stEl("input", "st-input");
      search.type = "search";
      search.placeholder = i18n("model.search");
      search.setAttribute("aria-label", i18n("model.search"));
      const list = stEl("div", "st-picks");
      models.control.append(search, list);
      const use = (id) => {
        stSend(
          { type: "saveModels", ...form(), model: id },
          { status: models.status, done: drafts() }
        );
      };
      search.addEventListener("input", () => refreshModels());
      refreshModels = () => {
        const cur = now();
        const all = cur.models || [];
        const typed = String(search.value || "").trim();
        const shown = typed ? all.filter((m) => (m.id || "").toLowerCase().includes(typed.toLowerCase())) : all;
        models.hint.textContent = cur.models_error
          ? i18n("set.models.failed", { detail: cur.models_error })
          : !cur.ready
            ? i18n("set.models.configure_first")
            : !all.length
              ? i18n("set.models.none_returned")
              : i18n("set.models.count_from", { n: all.length, provider: cur.name || cur.key });
        // Some servers answer chat requests and list nothing: what is typed
        // can be used as the model's name.
        const items = shown.length || !typed || !cur.ready ? shown : [{ id: typed, typed: true }];
        stKeyed(
          list,
          items,
          (m) => (m.typed ? "typed:" : "model:") + m.id,
          (m) => {
            const b = stEl("button", "st-pick");
            b.type = "button";
            b.setAttribute("data-model", m.id);
            b.append(stEl("span", "st-mono", m.typed ? i18n("set.models.use_typed", { q: m.id }) : m.id), stEl("span", "st-meta"));
            b.addEventListener("click", () => use(m.id));
            return b;
          },
          (b, m) => {
            const active = cur.key === stActiveProvider() && m.id === stActiveModel();
            const context = stContext(m.context_tokens);
            b.setAttribute("aria-pressed", active ? "true" : "false");
            b.children[1].textContent = active
              ? context ? i18n("set.models.active_ctx", { ctx: context }) : i18n("set.models.active")
              : m.typed ? i18n("set.models.manual_badge") : context || m.owned_by || "";
          }
        );
        secret.input.placeholder = i18n(cur.api_key_set ? "st.prov.key_saved" : "set.prov.key_ph");
        secret.hint.hidden = false;
        secret.hint.textContent = i18n(
          cur.api_key_set ? "st.prov.key_saved_hint" : cur.needs_key ? "set.prov.key.required" : "set.prov.key.none"
        );
      };
    }

    const close = () => {
      body.hidden = true;
      head.setAttribute("aria-expanded", "false");
    };
    const open = () => {
      if (!body.hidden) return;
      if (!filled) fill();
      body.hidden = false;
      head.setAttribute("aria-expanded", "true");
      refreshModels();
    };
    body.stOpen = open;
    item.stOpen = open;
    head.addEventListener("click", () => (body.hidden ? open() : close()));
    item.stRefresh = (cur) => {
      text.children[0].textContent = cur.name || cur.key;
      text.children[1].textContent = i18n("set.prov.cat." + String(cur.category || "other").toLowerCase());
      stPip(pip, ...stProviderState(cur));
      pip.title = cur.models_error || "";
      if (filled) refreshModels();
    };
    return item;
  }

  const providersPage = {
    id: "providers",
    category: "models",
    title: "set.nav.providers",
    icon: "bolt",
    needs: ["runtime.list_providers"],
    on: {
      modelsBusy: (msg) => stSay(providersPage.busy, msg.busy ? i18n("set.models.loading") : "", "busy"),
    },
    build(host) {
      const actions = stActions(host);
      const refresh = stButton(i18n("set.refresh_models"), () =>
        stSend({ type: "refreshModels" }, { button: refresh, status: actions.status, quiet: true })
      );
      refresh.setAttribute("data-act", "refreshModels");
      stHeadTool(providersPage, refresh);
      providersPage.busy = actions.status;
      const configured = stCard(host, i18n("st.prov.connected"));
      const others = stCard(host, i18n("st.prov.available"));
      const empty = stEl("p", "st-why", i18n("set.prov.loading"));
      host.appendChild(empty);
      return () => {
        const all = stProviders();
        empty.hidden = all.length > 0;
        for (const [card, mine] of [[configured, true], [others, false]]) {
          const items = all.filter((p) => stConnected(p) === mine);
          card.parentNode.hidden = !items.length;
          stKeyed(card, items, (p) => p.key, (p) => {
            // It can have moved over from the other card; it keeps its node.
            const moved = [configured, others].flatMap((c) => Array.from(c.children)).find((n) => n.getAttribute("data-key") === p.key);
            return moved || stProviderItem(p);
          }, (node, p) => node.stRefresh(p));
        }
      };
    },
  };
  // Models › Roles: which models the orchestrator, the department leads, the
  // workers and the embeddings use, and how a worker's result is checked.

  const ST_ROLES = ["planner", "lead", "complex", "focused", "micro", "embed"];
  const ST_TIERS = { planner: "L5", lead: "L4", complex: "L3", focused: "L3", micro: "L1", embed: "EMB" };

  const stRoleSlots = (role) => (role.key === "embed" ? 1 : 3);
  const stRoleModels = (role) => (role.models && role.models.length ? role.models : role.model ? [role.model] : []);
  const stRoleName = (role) => (ST_ROLES.includes(role.key) ? i18n("orch.role." + role.key) : role.label || role.key);

  /** The provider a role's requests go to. */
  const stRoleProvider = (role) =>
    String(role.provider || "").trim() || (st.state.orchestra && st.state.orchestra.mainProvider) || stActiveProvider();

  const stProviderChoices = () => [
    ["", i18n("set.prov.main_global")],
    ...stProviders()
      .filter((p) => p.ready || p.configured || p.active)
      .map((p) => [p.key, p.name || p.key]),
  ];

  /** The roles as the core has them, or as just sent. */
  let stRolesSent = null;
  /** The save that carries them, and whether the core has answered it. */
  let stRolesRid = 0;
  let stRolesSettled = false;
  const stRoles = () => stRolesSent || (st.state && st.state.orchestra && st.state.orchestra.roles) || [];

  /**
   * What a save of roles carries. The core writes every role it is given, so a
   * planner or embeddings change goes alone and a tier takes only the tiers,
   * which it replaces together.
   * @param {any[]} roles @param {string=} key the role changed; none for all
   */
  function stRolesToSend(roles, key) {
    if (!key) return roles;
    if (key === "planner" || key === "embed") return roles.filter((r) => r.key === key);
    return roles.filter((r) => r.key !== "planner" && r.key !== "embed");
  }

  /** @param {any[]} roles @param {any} status @param {string=} key */
  function stSaveRoles(roles, status, key) {
    stRolesSent = roles;
    stRolesSettled = false;
    const rid = stSend({ type: "saveOrchestra", roles: stRolesToSend(roles, key) }, {
      status,
      done: () => {
        if (stRolesRid === rid) stRolesSettled = true;
      },
      failed: () => {
        if (stRolesRid !== rid) return;
        stRolesSent = null;
        stRender();
      },
    });
    stRolesRid = rid;
    stRender();
  }

  /** The list a role's models are picked from, under its row. */
  function stRolePicker(row, key) {
    const panel = stEl("div", "st-picker");
    panel.hidden = true;
    const search = stEl("input", "st-input");
    search.type = "search";
    search.placeholder = i18n("model.search");
    search.setAttribute("aria-label", i18n("model.search"));
    const context = stEl("select", "st-input");
    context.setAttribute("aria-label", i18n("set.orch.ctx_filter_aria"));
    stOptions(context, [
      ["0", i18n("set.orch.ctx_any")],
      ...[32768, 65536, 131072, 262144, 524288, 1000000].map((n) => [String(n), n >= 1000000 ? "1M+" : n / 1024 + "k+"]),
    ]);
    const hint = stEl("p", "st-row-hint");
    const list = stEl("div", "st-picks");
    const bar = stEl("div", "st-actions");
    panel.append(search, context, hint, list, bar);
    let chosen = [];
    let release = () => {};
    const role = () => stRoles().find((r) => r.key === key);
    const close = () => {
      panel.hidden = true;
      release();
    };

    function paint() {
      const r = role();
      if (!r) return close();
      const max = stRoleSlots(r);
      const provider = stProviders().find((p) => p.key === stRoleProvider(r));
      const min = Number(context.value) || 0;
      const q = String(search.value || "").trim().toLowerCase();
      let models = ((provider && provider.models) || []).filter(
        (m) => (!q || m.id.toLowerCase().includes(q)) && (!min || (m.context_tokens || 0) >= min)
      );
      if (r.key === "embed") {
        const embedding = models.filter((m) => /embed|nomic|bge-|e5-|gte-|minilm|voyage/i.test(m.id));
        if (embedding.length) models = embedding;
      }
      context.hidden = r.key === "embed";
      hint.textContent = !(provider && provider.models && provider.models.length)
        ? (provider && provider.models_error) || i18n("set.orch.no_models")
        : r.key === "embed"
          ? i18n("set.orch.hint_embed")
          : chosen.length >= max ? i18n("set.orch.hint_max") : i18n("set.orch.hint_select", { max });
      stKeyed(
        list,
        models,
        (m) => m.id,
        (m) => {
          const b = stEl("button", "st-pick");
          b.type = "button";
          b.setAttribute("data-model", m.id);
          b.append(stEl("span", "st-slot"), stEl("span", "st-mono", m.id), stEl("span", "st-meta", stContext(m.context_tokens)));
          b.addEventListener("click", () => {
            const at = chosen.indexOf(m.id);
            if (at >= 0) chosen.splice(at, 1);
            else if (chosen.length < stRoleSlots(role())) chosen.push(m.id);
            paint();
          });
          return b;
        },
        (b, m) => {
          const at = chosen.indexOf(m.id);
          b.children[0].textContent = at >= 0 ? String(at + 1) : "";
          b.setAttribute("aria-pressed", at >= 0 ? "true" : "false");
          b.disabled = at < 0 && chosen.length >= max;
        }
      );
    }
    search.addEventListener("input", paint);
    context.addEventListener("change", paint);
    const apply = stButton(i18n("set.apply"), () => {
      const roles = stRoles().map((r) => (r.key === key ? { ...r, models: chosen.slice(), model: chosen[0] || "" } : r));
      close();
      stSaveRoles(roles, row.status, key);
    }, "primary");
    apply.setAttribute("data-act", "saveOrchestra");
    bar.append(apply, stButton(i18n("start.cancel"), close));

    return {
      panel,
      paint: () => !panel.hidden && paint(),
      toggle() {
        if (!panel.hidden) return close();
        chosen = stRoleModels(role() || {}).slice(0, stRoleSlots(role() || {}));
        search.value = "";
        context.value = "0";
        panel.hidden = false;
        release = stCloser(close, panel);
        paint();
      },
    };
  }

  /** One role: its provider, and its models in the order they are tried. */
  function stRoleRow(host, r) {
    const key = r.key;
    const known = ST_ROLES.includes(key);
    const row = stRow(host, {
      key: "role:" + key,
      name: stRoleName(r),
      hint: known ? i18n("set.role." + key + ".desc") + " " + i18n("set.role." + key + ".example") : "",
      wide: true,
    });
    const tier = r.tier || ST_TIERS[key];
    if (tier) row.name.parentNode.insertBefore(stEl("span", "st-tier", tier), row.name);
    const provider = stEl("select", "st-input");
    provider.setAttribute("aria-label", stRoleName(r) + " · " + i18n("set.prov.provider"));
    const models = stButton("", () => picker.toggle());
    models.classList.add("st-mono");
    models.setAttribute("data-pick", key);
    row.control.append(provider, models);
    const picker = stRolePicker(row, key);
    row.row.appendChild(picker.panel);
    provider.addEventListener("change", () => {
      const roles = stRoles().map((x) => (x.key === key ? { ...x, provider: provider.value, models: [], model: "" } : x));
      stSaveRoles(roles, row.status, key);
    });
    const node = stEl("div", "st-contents");
    host.insertBefore(node, row.row);
    node.appendChild(row.row);
    node.stRefresh = (role) => {
      stOptions(provider, stProviderChoices());
      provider.value = role.provider || "";
      const list = stRoleModels(role);
      models.textContent = list.length
        ? list.map((m, i) => (list.length > 1 ? `${i + 1}. ${m}` : m)).join("  ")
        : i18n("set.orch.pick_models");
      picker.paint();
    };
    return node;
  }

  /** The worker tiers by name, with the level each stands for. */
  const ST_WORKER_TIERS = { lead: "lead · L4", complex: "complex · L3", focused: "focused · L3", micro: "micro · L1" };

  const rolesPage = {
    id: "roles",
    category: "models",
    title: "st.page.roles",
    icon: "role-lead",
    needs: ["runtime.get_orchestra"],
    build(host) {
      const actions = stActions(host);
      const refresh = stButton(i18n("set.refresh_models"), () =>
        stSend({ type: "refreshOrchModels" }, { button: refresh, status: actions.status, quiet: true })
      );
      refresh.setAttribute("data-act", "refreshOrchModels");
      stHeadTool(rolesPage, refresh);

      const shared = stCard(host, i18n("set.orch.title"));
      const all = stRow(shared, {
        key: "orchSharedProvider",
        name: i18n("set.orch.shared_provider"),
        hint: i18n("set.orch.shared_hint"),
      });
      const select = stEl("select", "st-input");
      select.setAttribute("aria-labelledby", all.name.id);
      // It takes every role's models with it, so it waits for a button.
      const give = stButton(i18n("st.roles.to_all"), () =>
        stSaveRoles(stRoles().map((r) => ({ ...r, provider: select.value, models: [], model: "" })), all.status)
      );
      give.setAttribute("data-act", "saveOrchestra");
      all.control.append(select, give);

      const roles = stCard(host, i18n("st.roles.title"));
      const knobs = stCard(host, i18n("set.orch.verify_summary"));
      const o = () => (st.state && st.state.orchestra) || {};
      // A switch or a number says nothing about the roles.
      const save = (field) => (value) => ({ type: "saveOrchestra", roles: [], [field]: value });
      stSetting(knobs, { key: "orchVerifyEnabled", name: i18n("set.orch.verify_det"), type: "switch",
        read: () => o().workerVerifyEnabled !== false, save: save("workerVerifyEnabled") });
      stSetting(knobs, { key: "orchLLMVerify", name: i18n("set.orch.verify_llm"), type: "switch",
        read: () => Boolean(o().workerLLMVerifyEnabled), save: save("workerLLMVerifyEnabled") });
      stSetting(knobs, { key: "orchMaxRetries", name: i18n("set.orch.max_retries"), type: "number", min: 1,
        read: () => o().maxWorkerRetries ?? "", save: (v) => save("maxWorkerRetries")(Number(v)) });
      stSetting(knobs, { key: "orchMaxVerifyRetries", name: i18n("set.orch.max_verify_retries"), type: "number", min: 1,
        read: () => o().maxWorkerVerifyRetries ?? "", save: (v) => save("maxWorkerVerifyRetries")(Number(v)) });
      // Only a tier the config has can be its default: all four when it has none.
      const tiers = () => (o().tiers && o().tiers.length ? o().tiers : Object.keys(ST_WORKER_TIERS));
      // The config reads a tier's name in either case.
      const picked = () => {
        const set = String(o().defaultTier || "focused");
        return tiers().find((name) => name.toLowerCase() === set.toLowerCase()) || set;
      };
      const tier = stSetting(knobs, { key: "orchDefaultTier", name: i18n("set.orch.default_tier"), type: "select",
        read: () => (tiers().includes(picked()) ? picked() : ""),
        // None is not something the core can be told: it keeps the tier it has.
        save: (name) => (name ? save("defaultTier")(name) : null) });
      const offer = () =>
        stOptions(tier.input, [
          ...(tiers().includes(picked()) ? [] : [["", "—", true]]),
          ...tiers().map((name) => [name, ST_WORKER_TIERS[name] || name]),
        ]);

      stRolesSent = null;
      stRolesSettled = false;
      let seen = null;
      return () => {
        // A fresh read of the core replaces what was sent, once it was saved.
        if (st.state !== seen) {
          seen = st.state;
          if (stRolesSettled) stRolesSent = null;
          stRolesSettled = false;
        }
        stKeyed(roles, stRoles(), (r) => r.key, (r) => stRoleRow(roles, r), (node, r) => node.stRefresh(r));
        stOptions(select, stProviderChoices());
        offer();
        const used = [...new Set(stRoles().map((r) => r.provider || ""))];
        if (document.activeElement !== select && used.length === 1) select.value = used[0];
      };
    },
  };
  // Application › Shortcuts: the table of 83-keys.js, by its groups. The keys are
  // only read here: what they are, whether they may be had and whose they are
  // already is the page around the frame's to say.

  const ST_KEY_GROUPS = ["chat", "project", "window"];

  /**
   * A button that listens for keys once it is pressed. It goes on listening
   * after keys that could not be had, so that others can be tried; Escape, a
   * second press and leaving the button end it. What is pressed before the last
   * keys have been answered is not heard: they may have been taken.
   * @param {any} button @param {(press: any, answered: () => void) => void} send
   */
  function stCatch(button, send) {
    let on = false;
    let waits = false;
    const listen = (ev) => {
      if (!button.isConnected) return stop();
      // The way on for the keyboard: it leaves the button, and that ends it.
      if (ev.key === "Tab" && !ev.ctrlKey && !ev.altKey && !ev.metaKey) return;
      // A modifier alone too: Alt would open the browser's menu.
      ev.preventDefault();
      ev.stopPropagation();
      if (ev.repeat || ev.isComposing || waits) return;
      if (ev.key === "Escape") return stop();
      if (["Control", "Shift", "Alt", "AltGraph", "Meta"].includes(ev.key)) return;
      waits = true;
      send({
        key: ev.key, code: ev.code, ctrlKey: ev.ctrlKey, altKey: ev.altKey, shiftKey: ev.shiftKey, metaKey: ev.metaKey,
        altGraph: Boolean(ev.getModifierState && ev.getModifierState("AltGraph")),
      }, () => (waits = false));
    };
    const start = () => {
      on = true;
      button.setAttribute("aria-pressed", "true");
      document.addEventListener("keydown", listen, true);
      stRender();
    };
    const stop = () => {
      if (!on) return;
      on = false;
      button.setAttribute("aria-pressed", "false");
      document.removeEventListener("keydown", listen, true);
      stRender();
    };
    button.addEventListener("click", () => (on ? stop() : start()));
    button.addEventListener("blur", stop);
    return { stop, on: () => on };
  }

  const shortcutsPage = stAppPage({
    id: "shortcuts",
    category: "application",
    title: "kbd.title",
    icon: "keys",
    rows(host) {
      host.append(stEl("p", "st-why", i18n("kbd.hint")));
      const send = (msg, o) => stSend({ type: "app", ...msg }, o);

      const cards = ST_KEY_GROUPS.map((group) => stCard(host, i18n("kbd.group." + group)));
      // The message field's own two, chosen on another page and said here as well.
      const field = ["send", "line"].map((key) => {
        const r = stRow(cards[0], { key: "app:keys." + key, name: i18n("kbd." + key), scope: "app" });
        const keys = stEl("kbd", "st-kbd");
        r.control.append(keys);
        return () => (keys.textContent = st.app.send[key]);
      });
      const go = stButton(i18n("kbd.in_general"), () => stOpen("common"), "quiet");
      go.setAttribute("data-act", "toGeneral");
      cards[0].children[0].querySelector(".st-row-control").prepend(go);

      const rows = st.app.keys.map(({ id, group, name: first }) => {
        const r = stRow(cards[ST_KEY_GROUPS.indexOf(group)], { key: "key:" + id, name: first, scope: "app" });
        const button = stButton("", undefined, "keys");
        const act = (icon, kind) => {
          const b = stButton("", () => {
            send({ act: kind, id }, { button: b, status: r.status, quiet: true, done: () => (said(""), button.focus()), failed: (why) => (said(why), stRefocus(b)) });
          }, "quiet");
          b.innerHTML = orchIconMarkup(icon, { size: "sm" });
          b.setAttribute("data-act", kind);
          return b;
        };
        const said = (why) => stSay(r.status, why, "error");
        const clear = act("close", "clearKey");
        const usual = act("reload", "resetKey");
        const taking = stCatch(button, (press, answered) => {
          send({ act: "press", id, press }, {
            status: r.status, quiet: true,
            done: () => (answered(), said(""), taking.stop()),
            failed: (why) => (answered(), said(why)),
          });
          stSay(r.status, i18n("st.saving"), "busy");
        });
        r.control.append(usual, clear, button);
        return () => {
          const row = st.app.keys.find((k) => k.id === id);
          const keys = row.keys || i18n("kbd.unset");
          // After a change of language the names come later than the page is built.
          const { name } = row;
          r.name.textContent = name;
          for (const [b, label] of [[clear, "kbd.clear"], [usual, "kbd.reset"]]) {
            b.title = i18n(label, { name });
            b.setAttribute("aria-label", b.title);
          }
          button.textContent = taking.on() ? i18n("kbd.press") : keys;
          button.setAttribute("aria-label", taking.on() ? i18n("kbd.press") : i18n("kbd.change", { name, keys }));
          button.classList.toggle("st-unset", !row.keys && !taking.on());
          clear.hidden = !row.keys;
          usual.hidden = !row.own;
        };
      });

      const all = stCard(host, "");
      const back = stRow(all, { key: "app:keys.all", name: i18n("kbd.reset_all"), hint: i18n("kbd.reset_all_hint"), scope: "app" });
      const confirm = stConfirm(i18n("kbd.reset_all"), i18n("kbd.reset_all_sure"), () =>
        send({ act: "resetKeys" }, { button: confirm.button, status: back.status, done: () => host.querySelector(".st-btn-keys").focus() }));
      confirm.button.setAttribute("data-act", "resetKeys");
      back.control.append(confirm.node);

      return () => {
        for (const draw of [...field, ...rows]) draw();
        // Nothing to restore while all are the usual ones.
        all.parentNode.hidden = !st.app.keys.some((k) => k.own);
      };
    },
  });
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
  // The pages of the window, in the order the menu shows them; `category`
  // groups them. A new page is its file (pages-*.js) and one line here.
  stStart([
    generalPage,
    appearancePage,
    noticesPage,
    shortcutsPage,
    browserPage,
    providersPage,
    rolesPage,
    accessPage,
    answersPage,
    agentsPage,
    instructionsPage,
    pluginsPage,
    indexPage,
    trustPage,
    archivePage,
  ]);
})();
