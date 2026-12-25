/* AUTO-GENERATED — do not edit. Sources: media/i18n.js + media/icons.js + src/shared/streamSanitize.js + media/chat-src/*.js  →  npm run bundle:webview */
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
  const host = acquireVsCodeApi();

  /** @typedef {{ id: string; icon: string; mode: string }} ModeOpt */
  /* `icon` is a NAME in media/icons.js, never a character. A Unicode glyph
     is drawn by whichever font on the machine carries it, so eight modes
     picked from eight blocks arrived at eight different weights — and ⌁
     and ◫ fall out of the UI font on Windows entirely. */
  /** @typedef {{ id: string; label: string; profile: string }} EffortOpt */

  /** @type {ModeOpt[]} — must match TUI `agentModes` / docs/modes.md top-level modes.
   * A mode is named by "mode.name.<id>" and told by "mode.about.<id>". */
  const MODES = [
    { id: "build", icon: "mode-build", mode: "build" },
    { id: "plan", icon: "mode-plan", mode: "plan" },
    { id: "explore", icon: "mode-explore", mode: "explore" },
    { id: "ask", icon: "mode-ask", mode: "ask" },
    { id: "debug", icon: "mode-debug", mode: "debug" },
    { id: "architecture", icon: "mode-architecture", mode: "architecture" },
    { id: "agent", icon: "mode-agent", mode: "agent" },
    { id: "orchestra", icon: "mode-orchestra", mode: "orchestra" },
  ];

  /** @type {{ labelKey: string; ids: string[] }[]} */
  const MODE_GROUPS = [
    { labelKey: "mode.group.core", ids: ["agent", "orchestra", "plan", "ask", "debug", "architecture"] },
    { labelKey: "mode.group.more", ids: ["build", "explore"] },
  ];

  /** @typedef {{ id: string; labelKey: string; hintKey: string; icon: string }} AccessOpt */

  /**
   * By the core's own names, the strictest first. What each does is decided in
   * the core; here it is only chosen.
   * @type {AccessOpt[]}
   */
  const ACCESS_MODES = [
    {
      id: "ask",
      labelKey: "access.ask.label",
      hintKey: "access.ask.hint",
      icon: "access-ask",
    },
    {
      id: "auto",
      labelKey: "access.auto.label",
      hintKey: "access.auto.hint",
      icon: "access-auto",
    },
    {
      id: "full",
      labelKey: "access.full.label",
      hintKey: "access.full.hint",
      icon: "access-full",
    },
  ];

  /** @typedef {{ id: string; label: string; profile: string }} EffortOpt */

  /** @type {EffortOpt[]} */
  /** How much the model reasons before it answers, in the core's words (reasoning_effort); "" is as the project has it. */
  const REASONING = [
    ["", "reasoning.project"],
    ["low", "reasoning.low"],
    ["medium", "reasoning.medium"],
    ["high", "reasoning.high"],
    ["max", "reasoning.max"],
  ];
  /** The two the core knows beside them, set from elsewhere. */
  const REASONING_BETWEEN = { minimal: "low", xhigh: "high" };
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
  /** @type {{ prompt: number; completion: number; limit: number; limitKnown: boolean; maxResponse: number; estimated: boolean; breakdown: { key: string; label: string; tokens: number }[] }} */
  // limitKnown: the core named the model's window; otherwise limit is a guess.
  let ctxState = { prompt: 0, completion: 0, limit: 128000, limitKnown: true, maxResponse: 4096, estimated: false, breakdown: [] };
  let ctxPopoverOpen = false;

  /** @type {{ ops: any[]; diff: { path?: string; before?: string; after?: string; reviewStatus?: string }[] }} */
  /**
   * The edits waiting for review in the chat on screen. They belong to the
   * session whose turn staged them, so its name travels with them and back to
   * the host with the click that settles them. unlisted: the core says edits
   * wait, and the host does not know which files. turnPaths: the files in
   * which nothing but the running turn's work waits; null when nobody said.
   */
  const NO_PENDING = { ops: [], diff: [], sessionId: "", projectId: "", unlisted: false, turnPaths: null, refused: [] };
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
  /** @type {{ items: { name: string; path?: string; previewUri?: string }[]; index: number; from?: any }} from: where the focus goes back to */
  let imagePreviewState = { items: [], index: 0 };

  /** 20 MB — must match core `attachments.MaxImageBytes`. */
  const MAX_ATTACH_BYTES = 20 * 1024 * 1024;
  /** @type {Map<string, { id: string; name: string; state: string; attempt: number }>} */
  const workflowStages = new Map();
  let workflowActiveName = "";
  /**
   * A workflow or a skill the person started by a command in the chat on
   * screen: no turn, and Stop ends it all the same. Only a host that says so
   * (commandRun) has one.
   * @type {null | {name: string}}
   */
  let commandRun = null;

  /**
   * A host that has more to say of the message field than the editor does: a
   * chat with a level of its own (67-chat-access.js), the key that sends
   * (68-app-settings.js). Null in the editor.
   * @type {null | {picked: (id: string) => void, windowAccess: () => string, accessOf: (turn: any) => string, sendTitle: () => string}}
   */
  let fieldHost = null;

  const saved = host.getState() || {};
  /** The level last chosen: in the web window a new chat may start with it (67-chat-access.js). */
  let accessLast = ACCESS_MODES.some((m) => m.id === saved.accessId) ? saved.accessId : "ask";
  // Before there were three levels "auto" was full access. It is the middle one
  // now, which asks more, and the person is told so once (noteAccessRenamed).
  let accessRenamed = saved.accessId === "auto" && saved.accessLevels !== 3;
  /** The level of a chat nobody has chosen one for. A choice elsewhere never raises it. */
  const accessRest = accessRenamed ? "auto" : saved.accessRest === "auto" ? "auto" : "ask";
  /** The levels of this panel's chats; the web window keeps its own (fieldHost). @type {Map<string, string>} */
  const chatLevels = new Map(Array.isArray(saved.chatAccess) ? saved.chatAccess : []);
  /** The level of the chat on screen. */
  let accessId = accessRest;
  /** Whether the core knows the three levels; one before protocol 29 has no middle one. */
  let coreLevels = true;
  /**
   * The turns running now, in any chat this host shows, with what each may do
   * to its end; see turnAccess in protocol/events.ts.
   * @type {any[]}
   */
  let runningTurns = [];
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
  /** The group of steps being added to: see the feed in 05a. @type {HTMLElement | null} */
  let toolTraceEl = null;
  /** The "Think" row of the thought being streamed, in the turn's trace. @type {HTMLElement | null} */
  let reasoningDetails = null;
  /** @type {HTMLElement | null} */
  let reasoningBody = null;
  let reasoningStarted = 0;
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
  /** What the host says of the open chat's own model: whether it has one, and its effort. */
  let chatOwn = { model: false, provider: "", reasoning: "" };
  let fastOn = false;
  let currentModel = "";
  /** Why the chat's model cannot be named, "" when it can or none is chosen. */
  let modelUnread = "";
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

  /** Whether keys pressed in `node` write a text. The terminal takes them in a textarea too. @param {any} node */
  function isTextField(node) {
    if (node?.tagName === "INPUT") return !/^(button|checkbox|color|file|image|radio|range|reset|submit)$/.test(node.type || "");
    return node?.tagName === "TEXTAREA" || Boolean(node?.isContentEditable);
  }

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
    // A level chosen before the core had given the chat its name.
    if (!activeSessionId && chatLevels.has("")) chatLevels.set(id, chatLevels.get("") || "ask");
    chatLevels.delete("");
    activeSessionId = id;
    showChatLevel();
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
   * A chat's own that is not read yet, or could not be, is not "none chosen":
   * the chip says which, and a message can be sent.
   * @param {string} id @param {boolean} [explicit] @param {"reading" | "failed"} [unread]
   */
  function setModelLabel(id, explicit, unread) {
    if (explicit) modelUnread = unread || "";
    currentModel = explicit ? String(id || "") : id || currentModel;
    if (modelLabelEl) {
      modelLabelEl.textContent = currentModel ? shortModel(currentModel) : i18n(modelUnread ? "model." + modelUnread : "model.not_selected");
      modelLabelEl.title = currentModel || i18n(modelUnread ? "model." + modelUnread + "_hint" : "model.pick_hint");
    }
    if (modelPill && modelPill.classList) modelPill.classList.toggle("no-model", !currentModel && !modelUnread);
    composerMenus?.redraw();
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

  /** The levels there are to choose from. */
  function accessModes() {
    return ACCESS_MODES.filter((m) => coreLevels || m.id !== "auto");
  }

  /** The level in force in the chat on screen: with an older core the middle one is Ask. */
  function accessLevel() {
    return accessModes().some((m) => m.id === accessId) ? accessId : "ask";
  }

  function currentAccess() {
    const level = accessLevel();
    return ACCESS_MODES.find((m) => m.id === level) || ACCESS_MODES[0];
  }

  /** @param {string} level */
  function accessRank(level) {
    return Math.max(0, ACCESS_MODES.findIndex((m) => m.id === level));
  }

  /** The stricter of two levels. @param {string} a @param {string} b */
  function lowerAccess(a, b) {
    return accessRank(a) <= accessRank(b) ? a : b;
  }

  /** The level of one of this panel's chats. @param {string} sessionId */
  function chatLevelOf(sessionId) {
    return chatLevels.get(sessionId) || accessRest;
  }

  /** The chat on screen is another: the button names its level. @param {string} [starts] the level it has as a new one */
  function showChatLevel(starts) {
    if (fieldHost) return;
    if (starts && !chatLevels.has(activeSessionId)) keepChatLevel(starts);
    const level = chatLevelOf(activeSessionId);
    if (level === accessId) return;
    accessId = level;
    syncAccessUi();
  }

  /** To the host, about the chat on screen: another may be opening by the time it hears. @param {any} msg */
  function postFromChat(msg) {
    host.postMessage({ sessionId: activeSessionId, ...msg });
  }

  /** @param {string} level */
  function keepChatLevel(level) {
    chatLevels.delete(activeSessionId);
    chatLevels.set(activeSessionId, level);
    // A chat not worked in for that long asks again.
    for (const id of [...chatLevels.keys()].slice(0, -200)) chatLevels.delete(id);
    host.setState({ ...(host.getState() || {}), chatAccess: [...chatLevels] });
  }

  /** What the core can do is known. @param {boolean} levels */
  function setCoreLevels(levels) {
    if (levels === coreLevels) return;
    coreLevels = levels;
    initAccessMenu();
    syncAccessUi();
  }

  /**
   * What was called full access asks more from now on. Said in the feed until
   * the person sends something, and never again after that.
   */
  function noteAccessRenamed() {
    messagesEl?.querySelector(".access-renamed")?.remove();
    if (!accessRenamed || !coreLevels) return;
    appendMsg("system", i18n("access.renamed"))?.classList.add("access-renamed");
  }

  /** A turn may do more than its own chat may now. @param {any} t */
  function holdsLevel(t) {
    return accessRank(t.access) > accessRank(fieldHost ? fieldHost.accessOf(t) : chatLevelOf(t.sessionId));
  }

  /** The running turns that may still do what the menu no longer allows. */
  function heldTurns() {
    const { access, ...browser } = accessFlags();
    return runningTurns.filter((t) => holdsLevel(t) || Object.keys(browser).some((flag) => t[flag] === true && !browser[flag]));
  }

  /** The turn in this chat, if it may do more than the chat may now. */
  function turnHolding() {
    return runningTurns.find((t) => t.here && holdsLevel(t));
  }

  /** What such a turn still has, in words. @param {any} t */
  function heldText(t) {
    const what = holdsLevel(t) ? "access.held." + t.access : "access.held.browser";
    return t.here ? i18n(what) : i18n(what + ".chat", { chat: t.title });
  }

  /** What the access menu allows now, as a message carries it. */
  function accessFlags() {
    return {
      access: accessLevel(),
      allowBrowser: browserOn,
      allowBrowserDrive: browserDriveOn,
      allowBrowserEval: browserEvalOn,
    };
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
    const held = document.createElement("div");
    held.id = "access-held";
    held.className = "access-held hidden";
    accessMenu.appendChild(held);
    accessModes().forEach((m) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-item access-item";
      btn.dataset.access = m.id;
      btn.title = i18n(m.hintKey);
      btn.innerHTML =
        `<span class="mi access-icon access-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>` +
        `<span class="access-item-text"><span class="access-item-label">${escapeAttr(i18n(m.labelKey))}</span>` +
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

  /** The turns still held, in the editor's menu: each with its Stop. @param {any[]} turns */
  function drawHeldTurns(turns) {
    const box = accessMenu?.querySelector(".access-held");
    if (!box) return;
    box.classList.toggle("hidden", !turns.length);
    const markup = turns
      .map(
        (t) =>
          `<div class="menu-hint access-held-row" data-session="${escapeAttr(t.sessionId)}"><span>${escapeHtml(heldText(t))}</span>` +
          `<button type="button" class="access-held-stop">${escapeHtml(i18n("composer.stop"))}</button>` +
          (t.here ? "" : `<button type="button" class="access-held-go">${escapeHtml(i18n("access.held.go"))}</button>`) +
          "</div>"
      )
      .join("");
    // Left alone when it says the same: a button replaced under a press gets no click.
    if (heldMarkup === markup && box.firstChild) return;
    heldMarkup = markup;
    box.innerHTML = markup;
  }
  let heldMarkup = "";

  function syncAccessUi() {
    const m = currentAccess();
    const turns = heldTurns();
    const held = turnHolding();
    // The control says what is in force, not what the next turn will have.
    const drawn = held ? ACCESS_MODES.find((x) => x.id === held.access) || m : m;
    if (accessLabel) {
      accessLabel.textContent = i18n(held ? "access.held.label." + held.access : m.labelKey);
    }
    drawHeldTurns(turns);
    const icon = document.getElementById("access-icon");
    if (icon) {
      icon.innerHTML = orchIconMarkup(drawn.icon, { size: "sm" });
      icon.className = `ico access-icon access-${drawn.id}`;
    }
    if (accessBtn) {
      accessBtn.dataset.access = drawn.id;
      // "turn": the control itself says so; "mark": something else is held.
      accessBtn.dataset.held = held ? "turn" : turns.length ? "mark" : "";
    }
    accessMenu?.querySelectorAll("[data-access]").forEach((el) => {
      const id = el.getAttribute("data-access");
      el.classList.toggle("selected", id === m.id);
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
      const said = turns.map(heldText);
      const hint = held ? said.join(" ") : [i18n(m.hintKey), ...said].join(". ");
      accessBtn.title = browserOn ? i18n("access.browser.on", { hint }) : hint;
      // Read aloud also where a narrow row leaves only the icon.
      accessBtn.setAttribute("aria-label", `${i18n("access.section")}: ${[held ? "" : i18n(m.labelKey), ...said].filter(Boolean).join(". ")}`);
    }
    const kept = fieldHost ? fieldHost.windowAccess() : accessLast;
    host.setState({ ...(host.getState() || {}), accessId: kept, accessLevels: 3, accessRest, browserOn, browserDrive: browserDriveOn, browserEval: browserEvalOn });
    composerMenus?.redraw();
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

  const cardSources = new WeakMap();

  async function enhanceCodeRefCards(root) {
    if (!root) {
      return;
    }
    const cards = root.querySelectorAll(".code-ref-card:not([data-enhanced])");
    for (const card of cards) {
      // As it was written, to know it again when the answer is drawn anew.
      cardSources.set(card, card.outerHTML);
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
    const next = document.createElement("div");
    next.innerHTML = renderMarkdownToHtml(raw);
    morphNodes(el, next);
    void enhanceCodeRefCards(el);
  }

  /**
   * Makes what `from` holds read as `to`, keeping the nodes that are already
   * right: the answer is drawn again with every piece of it that arrives, and a
   * link or a button being pressed must be the same one when it is let go.
   */
  function morphNodes(from, to) {
    const want = [...to.childNodes];
    for (let i = 0; i < want.length; i++) {
      const have = from.childNodes[i];
      const node = want[i];
      if (!have) from.appendChild(node);
      else if (have.tagName !== node.tagName) from.insertBefore(node, have), from.removeChild(have);
      else if (!node.tagName) {
        if (have.textContent !== node.textContent) have.data = node.textContent;
      } else if (have.outerHTML !== node.outerHTML && cardSources.get(have) !== node.outerHTML) {
        const names = new Set([...have.getAttributeNames(), ...node.getAttributeNames()]);
        // One whose attributes differ, such as a card drawn further, is new.
        if ([...names].some((n) => have.getAttribute(n) !== node.getAttribute(n))) {
          from.insertBefore(node, have);
          from.removeChild(have);
        } else morphNodes(have, node);
      }
    }
    while (from.childNodes.length > want.length) from.removeChild(from.childNodes[want.length]);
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
   * How a finished call ended: "ok", "failed", "skipped" (refused, or never
   * run) or "stopped" (the turn was, under it). The core says so in the
   * result's text rather than out of band, so this is the only signal a
   * renderer has.
   */
  function toolCallOutcome(result, name) {
    const s = String(result || "").trimStart();
    // Before the exit code: what a stopped command had printed may hold one.
    if (stoppedCall(s) !== null) return "stopped";
    // A command that ran answers normally whatever it exited with. The key is
    // looked for unescaped: what the command printed cannot hold it so.
    if (/^(bash|exec|exec\.run)$/i.test(name || "")) {
      const code = /(?<!\\)"exit_code"\s*:\s*(-?\d+)/.exec(s);
      if (code && Number(code[1]) !== 0) return "failed";
    }
    if (s.startsWith("skipped: ")) return "skipped";
    if (/^error[:\s]/i.test(s) || /^\{"(error"|ok":false)/i.test(s)) return "failed";
    return "ok";
  }

  /**
   * What a stopped call had printed by then, or null when the call was not
   * stopped. "interrupted" is the core's word (wire.ResultInterrupted), under
   * a command's output in brackets.
   *
   * An older core said "error: context canceled" of every stopped call, and a
   * chat keeps that. The core now says it only of a call that was cancelled
   * within itself with nobody stopping it, which is a failure: here it reads
   * as stopped too. That is rare, and the old chats are many.
   */
  function stoppedCall(result) {
    const s = String(result || "").trim();
    if (s === "interrupted" || /^error: ([^\n]*: )?context canceled$/.test(s)) return "";
    const mark = "\n[interrupted]";
    return s.endsWith(mark) ? s.slice(0, -mark.length) : null;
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

  /**
   * The head of an edit's card: built for a file once, then only its numbers
   * change, so the name is the same button however often the card is drawn.
   * @param {string} counts markup for what stands after the name
   */
  function drawDiffHead(block, head, filePath, counts) {
    if (head.dataset.path !== filePath) {
      head.dataset.path = filePath;
      delete head.dataset.counts;
      head.innerHTML = diffExtBadgeHtml(filePath) + diffNameHtml(filePath) + `<span class="diff-head-counts"></span>`;
      head.querySelector(".diff-preview-name")?.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const d = blockDiff(block);
        openDiffMessage(filePath, d?.before || "", d?.after || "", /** @type {MouseEvent} */ (e).shiftKey);
      });
    }
    const slot = head.querySelector(".diff-head-counts");
    if (slot && head.dataset.counts !== counts) {
      head.dataset.counts = counts;
      slot.innerHTML = counts;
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
    drawDiffHead(block, head, filePath, `<span class="tool-diff-pending">…</span>`);
    const lines = document.createElement("div");
    lines.className = "diff-preview-body tool-diff-pending-body";
    lines.textContent = i18n("diff.loading");
    diffWrap.appendChild(head);
    diffWrap.appendChild(lines);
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

  // Above Ask the edits are not the person's to accept one by one. A turn keeps
  // the level it was sent with, so raising it in the middle of one changed
  // nothing: the bar kept asking to accept every edit. Raised, the bar settles
  // what the running turn did — and only that: an edit left waiting from
  // before is the person's to decide, as it is when the turn itself writes to
  // disk.
  function maybeAutoApplyPending() {
    if (accessLevel() === "ask" || !(pendingState.ops.length || pendingState.diff.length)) return;
    // null: a core before protocol 27, which does not say whose edits these are.
    const own = pendingState.turnPaths;
    if (own && !own.length) return;
    // auto: no "changes applied" line per edit: here that is every edit.
    host.postMessage({ type: "applyPending", auto: true, ...pendingOwner(), ...(own ? { paths: own } : {}) });
  }

  /**
   * Where a push of the agent goes. A call that names neither has them from the
   * tool: origin, and the branch the project is on.
   * @param {{tool?: string, description?: string}} request
   */
  function pushTarget(request) {
    if (!/^git[._]push$/.test(request.tool || "")) return "";
    const text = String(request.description || "");
    let input;
    try {
      input = JSON.parse(text.slice(text.indexOf("{"), text.lastIndexOf("}") + 1) || "{}");
    } catch {
      return ""; // the call as it stands is all there is to show
    }
    const branch = String(input.branch || "") || i18n("commit.current_branch");
    return i18n(input.force === true ? "commit.goes_to_force" : "commit.goes_to", { remote: String(input.remote || "") || "origin", branch });
  }

  /**
   * Whether a question is answered for the person. A core that knows the levels
   * asks only what the turn's level leaves to the person, so there it never is.
   * An older one asks about every command: under full access that consent is
   * given already, for these kinds and no other. "taint" must never join them:
   * the turn has read text someone else wrote, and the core asks because the
   * command may be that text's idea and not the person's. Nor may "risk".
   * @param {any} request @param {string=} level the asking chat's, when it is not the one on screen
   * @param {boolean=} levels whether the asking core knows the levels
   */
  function autoApprovesPermission(request, level = accessLevel(), levels = coreLevels) {
    const kind = request && request.kind;
    return !levels && level === "full" && (!kind || kind === "exec");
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

  const diffFolds = new WeakMap();

  function applyDiffFold(block, card, lines, stats) {
    let btn = card.querySelector(".diff-fold-btn");
    const rows = lines.querySelectorAll(".diff-u-row").length;
    const total = Math.max(rows, (stats?.add || 0) + (stats?.del || 0));
    // Folding away one or two lines costs a click and saves nothing.
    const foldable = rows > DIFF_FOLD_ROWS + 2;
    const open = block.dataset.diffOpen === "1";
    card.classList.toggle("folded", foldable && !open);
    if (!foldable) {
      btn?.remove();
      return;
    }
    // The same button however often the card is drawn: it may be pressed
    // while the edit is still coming in.
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.className = "diff-fold-btn";
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        e.stopPropagation();
        const stood = card.getBoundingClientRect().top;
        block.dataset.diffOpen = block.dataset.diffOpen === "1" ? "0" : "1";
        const now = diffFolds.get(btn);
        applyDiffFold(block, card, now.lines, now.stats);
        feedStay(card, stood);
      });
    }
    // What the card holds now, not what it held when the button was made.
    diffFolds.set(btn, { lines, stats });
    btn.textContent = open ? i18n("diff.fold") : i18n("diff.unfold", { n: total - DIFF_FOLD_ROWS });
    btn.setAttribute("aria-expanded", String(open));
    if (btn.parentNode !== card) card.appendChild(btn);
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
    if (stageView) return stageView.draw();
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

  /** How many pairs of lines one difference may compare: its time and its memory. */
  const DIFF_CELLS = 4e6;

  /**
   * Line alignment of the two sides of a difference. What the sides begin and
   * end with alike is set aside; the rest is compared line by line while that
   * is affordable. Over the bound it is cut at the lines that stand once on
   * both sides, and what is left between two such lines is shown as replaced.
   */
  function alignDiffLines(before, after) {
    const [olds, news] = diffSides(before, after);
    // Numbers in place of the lines: they are compared millions of times.
    const numbers = new Map();
    const [a, b] = [olds, news].map((lines) => lines.map((line) => numbers.get(line) ?? (numbers.set(line, numbers.size), numbers.size - 1)));
    const rows = [];
    const same = (i, j) => rows.push({ type: "same", left: olds[i], right: news[j], leftNum: i + 1, rightNum: j + 1 });
    const del = (i) => rows.push({ type: "del", left: olds[i], leftNum: i + 1 });
    const add = (j) => rows.push({ type: "add", right: news[j], rightNum: j + 1 });
    let cells = DIFF_CELLS;

    function compare(i, n, j, m) {
      const width = m - j + 1;
      const best = new Uint32Array((n - i + 1) * width);
      for (let x = n - i - 1; x >= 0; x--) {
        for (let y = m - j - 1; y >= 0; y--) {
          const at = x * width + y;
          const down = best[at + width];
          const right = best[at + 1];
          best[at] = a[i + x] === b[j + y] ? best[at + width + 1] + 1 : down > right ? down : right;
        }
      }
      let at = 0;
      while (i < n || j < m) {
        if (i < n && j < m && a[i] === b[j]) {
          same(i++, j++);
          at += width + 1;
        } else if (i < n && (j >= m || best[at + width] >= best[at + 1])) {
          // On a tie the old line goes first: a replaced line reads − then +.
          del(i++);
          at += width;
        } else {
          add(j++);
          at++;
        }
      }
    }

    function range(i, n, j, m, depth) {
      while (i < n && j < m && a[i] === b[j]) same(i++, j++);
      let tail = 0;
      while (i < n - tail && j < m - tail && a[n - tail - 1] === b[m - tail - 1]) tail++;
      const [end, stop] = [n - tail, m - tail];
      const size = (end - i) * (stop - j);
      if (size <= cells) {
        cells -= size;
        compare(i, end, j, stop);
      } else {
        for (const [x, y] of depth < 8 ? sharedLines(a, i, end, b, j, stop) : []) {
          range(i, x, j, y, depth + 1);
          same(x, y);
          [i, j] = [x + 1, y + 1];
        }
        while (i < end) del(i++);
        while (j < stop) add(j++);
      }
      for (let k = 0; k < tail; k++) same(end + k, stop + k);
    }

    range(0, a.length, 0, b.length, 0);
    return rows;
  }

  /**
   * The lines that stand exactly once in both ranges, as many of them as keep
   * their order. @returns {[number, number][]} their places
   */
  function sharedLines(a, i, n, b, j, m) {
    const seen = new Map();
    for (let x = i; x < n; x++) seen.set(a[x], { x, y: -1, once: !seen.has(a[x]) });
    for (let y = j; y < m; y++) {
      const s = seen.get(b[y]);
      if (!s) continue;
      if (s.y >= 0) s.once = false;
      s.y = y;
    }
    // The longest run of them that goes down on both sides.
    const tops = [];
    for (const s of seen.values()) {
      if (!s.once || s.y < 0) continue;
      let low = 0;
      let high = tops.length;
      while (low < high) {
        const mid = (low + high) >> 1;
        if (tops[mid].y < s.y) low = mid + 1;
        else high = mid;
      }
      s.before = tops[low - 1];
      tops[low] = s;
    }
    const out = [];
    for (let s = tops[tops.length - 1]; s; s = s.before) out.push([s.x, s.y]);
    return /** @type {[number, number][]} */ (out.reverse());
  }

  /** Longer lines are not compared by words. */
  const WORD_LINE = 400;

  /**
   * What differs inside a line that was replaced: the places in the old line
   * and in the new one. Null when the lines are too long to compare, or have
   * too little in common for the marks to say anything.
   * @returns {{left: [number, number][], right: [number, number][]} | null}
   */
  function diffWords(left, right) {
    if (left.length > WORD_LINE || right.length > WORD_LINE) return null;
    const cut = (s) => s.match(/[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu) || [];
    const [a, b] = [cut(left), cut(right)];
    const width = b.length + 1;
    const best = new Uint16Array((a.length + 1) * width);
    for (let i = a.length - 1; i >= 0; i--) {
      for (let j = b.length - 1; j >= 0; j--) {
        const at = i * width + j;
        best[at] = a[i] === b[j] ? best[at + width + 1] + 1 : Math.max(best[at + width], best[at + 1]);
      }
    }
    const out = { left: [], right: [] };
    const mark = (list, from, word) => {
      const last = list[list.length - 1];
      if (last && last[1] === from) last[1] += word.length;
      else list.push([from, from + word.length]);
    };
    let [i, j, l, r, shared] = [0, 0, 0, 0, 0];
    while (i < a.length || j < b.length) {
      if (i < a.length && j < b.length && a[i] === b[j]) {
        shared += a[i].trim().length;
        l += a[i++].length;
        r += b[j++].length;
      } else if (i < a.length && (j >= b.length || best[(i + 1) * width + j] >= best[i * width + j + 1])) {
        mark(out.left, l, a[i]);
        l += a[i++].length;
      } else {
        mark(out.right, r, b[j]);
        r += b[j++].length;
      }
    }
    const weight = (s) => s.replace(/\s+/g, "").length;
    return shared * 3 >= Math.max(weight(left), weight(right)) ? out : null;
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
    if (idx < 0 && prev.parentToolCallId && !prev.parentTaskId) {
      // Upgrade the generic tool-call row (created on task/task_spawn start)
      // in place instead of appending a duplicate. Only the turn's own calls
      // have such rows: a Lead's call may have the same id.
      idx = subagents.findIndex((s) => !s.taskId && s.id === prev.parentToolCallId);
      // One that has not started is known by what its call asked for.
      const call = subagents[idx];
      if (call && prev.label === taskId) Object.assign(prev, { type: call.type, label: call.label, goal: call.goal });
    }
    const row = {
      id: (!prev.parentTaskId && prev.parentToolCallId) || taskId,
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
      turn: prev.turn,
      toolsEl: prev.toolsEl,
      toolCount: prev.toolCount,
    };
    if (idx >= 0) subagents[idx] = row;
    else subagents.push(row);
    feedHelper(row);
    // Those that wait for it name it, and they may have been heard of first.
    for (const n of subagentByTask.values()) {
      if (n.status === "waiting" && n.waitingFor?.includes(taskId)) feedHelper(n);
    }
    renderSubagents();
  }

  function ensureSubagentToolsHost(taskId, parentToolCallId) {
    const node = subagentByTask.get(taskId);
    if (!node || node.toolsEl) return node?.toolsEl;
    const parentBlock = parentToolCallId ? feedCallBlock(node) : null;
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
    const above = node.parentTaskId ? feedLine(taskId) : null;
    if (above) {
      const host = document.createElement("div");
      host.className = "subagent-tools";
      host.dataset.taskId = taskId;
      above.appendChild(host);
      node.toolsEl = host;
      return host;
    }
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

  /**
   * Where a subagent stands: the call and the subagent that started it, the
   * turn, its role. Only what the event says: a later one may say less.
   */
  function subagentPlace(msg) {
    const turn = msg.turnId || subagentByTask.get(msg.taskId)?.turn || (msg.quiet ? "" : feedTurn);
    const place = { parentToolCallId: msg.parentToolCallId, turn, parentTaskId: msg.parentTaskId, depth: msg.depth, type: msg.subagentType };
    return Object.fromEntries(Object.entries(place).filter(([, v]) => v));
  }

  /** What a subagent was asked for, whole and in a few words. */
  function subagentAsked(msg) {
    const goal = humanizeTaskLabel(msg.content || "");
    return { goal, label: goal.length > 48 ? goal.slice(0, 45) + "…" : goal || msg.taskId };
  }

  function handleChildLifecycle(msg) {
    const taskId = msg.taskId || "";
    if (!taskId) return;
    if (msg.phase === "started") {
      upsertSubagentTask(taskId, {
        ...subagentPlace(msg),
        ...subagentAsked(msg),
        tier: msg.tier || "",
        model: msg.model || "",
        agent: msg.agent || "",
        waitingFor: [],
        waitReason: "",
        startedAt: msg.at || Date.now(),
        endedAt: 0,
        status: "running",
        toolCount: 0,
      });
      // A chat rebuilt from its log already has its blocks; no panel of its own.
      if (!msg.quiet) ensureSubagentToolsHost(taskId, msg.parentToolCallId);
    } else if (msg.phase === "queued") {
      // Held back: by a task it builds on or whose files it overlaps, or for
      // want of a slot.
      upsertSubagentTask(taskId, {
        ...subagentPlace(msg),
        ...(msg.content ? subagentAsked(msg) : {}),
        ...(msg.agent ? { agent: msg.agent } : {}),
        status: "waiting",
        waitingFor: Array.isArray(msg.waitingFor) ? msg.waitingFor.map(String) : [],
        waitReason: String(msg.reason || ""),
      });
    } else if (msg.phase === "done") {
      // "incomplete" was stopped with work left. What is not known to have
      // ended well did not: "timeout", "cancelled" and whatever comes later.
      // The person's stop is neither, and its reason is known: only the text
      // tells it, since an older core called it a timeout.
      const ended = msg.status === "done" || msg.status === "incomplete";
      // Under the reason stands what the subagent had done by then.
      const halted = !ended && /^([^\n]*: )?context canceled(\n|$)/.test(String(msg.error || ""));
      const st = halted ? "stopped" : ended ? msg.status : "error";
      const patch = { ...subagentPlace(msg), status: st, endedAt: msg.at || Date.now(), waitingFor: [], waitReason: "" };
      if (msg.result) patch.result = String(msg.result);
      if (st !== "done" && !halted) {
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
    reasoningDetails = null;
    reasoningBody = null;
    reasoningStarted = 0;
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
    const turn = [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl];
    const thought = [reasoningDetails, reasoningBody, reasoningStarted];
    const said = [stepTexts, turnNotices];
    const name = feedTurn;
    const blocks = [...toolBlocks];
    const args = [...toolArgs];
    const lead = { ...saLead };
    resetTurnState();
    draw();
    [assistantTurn, assistantTurnInner, assistantBubble, streamRawText, toolTraceEl] = turn;
    [reasoningDetails, reasoningBody, reasoningStarted] = thought;
    [stepTexts, turnNotices] = said;
    blocks.forEach(([id, block]) => toolBlocks.set(id, block));
    args.forEach(([id, raw]) => toolArgs.set(id, raw));
    Object.assign(saLead, lead);
    feedTurn = name;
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
      for (const el of stepTexts) {
        const inner = el.parentElement;
        el.remove();
        // A part of the answer that a notice ended goes with its last words.
        if (inner !== assistantTurnInner && inner?.classList.contains("turn-inner") && !inner.firstElementChild) inner.parentElement?.remove();
      }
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

  /** A line about the turn is due under what stands now; the same answer goes on below it. */
  function endAnswerPart() {
    commitPreToolText();
    finalizeReasoningSummary();
    settleToolTrace();
    if (assistantTurnInner && !assistantTurnInner.firstElementChild) assistantTurn?.remove();
    assistantTurn = assistantTurnInner = toolTraceEl = null;
  }

  // Housekeeping the core tells of in words of its own: news, not a failure.
  // The rest of a turn's notices are what went wrong, in the core's words.
  const NOTICE_LINES = [
    ["CONTEXT_PRESSURE", "notice.context_nearly_full"],
    ["CONTEXT_COMPACTED", "notice.compaction_done"],
    ["контекст переполнен", "notice.compaction"],
    ["MAX_STEPS", "notice.max_steps"],
    ["the turn was stopped", "turn.stopped"],
    ["the turn was resumed", "turn.resumed"],
  ];

  /** The core's housekeeping line in the reader's words; any other text as it is. @param {string} text */
  function noticeWords(text) {
    const known = NOTICE_LINES.find(([start]) => text.startsWith(start));
    return known ? i18n(known[1], { detail: text }) : text;
  }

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
    endAnswerPart();
    const known = NOTICE_LINES.find(([start]) => text.startsWith(start));
    const moved = /^mode: (\S+) → (\S+)$/.exec(text);
    if (stageView && kind === "error" && !known) return drawBrokenOff(text);
    const provider = /^provider: (.*) → (.*) \((\w+)\)$/.exec(text);
    if (provider) return drawProviderSwitch(provider[1], provider[2], provider[3]);
    let line = text;
    if (known) line = i18n(known[1], { detail: text });
    else if (moved) line = i18n("mode.switched", { from: modeName(moved[1]), to: modeName(moved[2]) });
    appendMsg(known || kind === "info" || kind === "success" ? "system" : "error", line);
  }

  /**
   * Another provider answers than the one that was asked: its server is silent,
   * or one that only a project nobody has trusted names was not asked.
   * @param {string} from @param {string} to @param {string} reason
   */
  function drawProviderSwitch(from, to, reason) {
    if (reason !== "untrusted") return void appendMsg("system", i18n("notice.provider_silent", { from, to }));
    const el = appendMsg("system", i18n("notice.provider_untrusted", { from }));
    // In a chat that is read again it is what happened, not something to do.
    if (!el || feedRestoring) return;
    const trust = document.createElement("button");
    trust.type = "button";
    trust.className = "notice-act";
    trust.textContent = i18n("refuse.trust_only");
    // Leads to the offer that names what the trust turns on; that one gives it.
    trust.addEventListener("click", () => postFromChat({ type: "slashCommand", cmd: "/trust", access: accessLevel() }));
    el.append(" ", trust);
  }

  /**
   * The turn broke off. Why is said over the message field (stageView), so here
   * one quiet line marks the place; it opens to the core's own words, which a
   * chat opened later has nowhere else.
   * @param {string} text
   */
  function drawBrokenOff(text) {
    const el = appendMsg("system", "");
    if (!el) return;
    const more = document.createElement("details");
    more.className = "broken-off";
    const line = document.createElement("summary");
    line.textContent = i18n("turn.broken_off");
    const why = document.createElement("p");
    why.textContent = text;
    more.append(line, why);
    el.appendChild(more);
  }

  /** @param {string} id */
  function modeName(id) {
    return MODES.some((m) => m.id === id) ? i18n("mode.name." + id) : id;
  }

  /* ---- the feed: what the agent did, in a few lines of words ----------------
   * The calls and thoughts between two pieces of the answer are one group. A
   * group is a line that says what was done, over its rows; folded, it keeps
   * only the rows that still say something of their own: one that runs or
   * waits, one that did not work, one the person opened, one whose helper is
   * at work, and, while the turn goes on, the last one.
   */

  /** What the person folded or unfolded, by the call it was: it outlives the page's redraws. */
  const feedChoices = new Map();
  /** What each group has counted so far. */
  const feedStats = new WeakMap();
  /** True while a saved answer is drawn: nobody is reading what is not there yet. */
  let feedRestoring = false;
  /** Rows due to fold that the pointer or the focus is still on. */
  const feedLater = new Set();
  let feedPressed = null;
  let feedIds = 0;
  /**
   * The turn being drawn, as the core names it; "~n" until it has, or for one
   * an older core never named. Ids of calls begin again in another turn.
   */
  let feedTurn = "";
  let feedTurns = 0;
  /** The rows of each call, by its turn and id: one id may come twice. */
  const feedRows = new Map();

  function feedNewTurn(name) {
    feedTurn = name || "~" + ++feedTurns;
  }

  /** A row takes its name: the turn, the call's id, which of that id it is. */
  function feedMark(row, id) {
    row.dataset.turn = feedTurn;
    const at = JSON.stringify([feedTurn, id]);
    const list = feedRows.get(at) || [];
    row.dataset.nth = String(list.length);
    list.push(row);
    feedRows.set(at, list);
  }

  /** @returns {HTMLElement | null} */
  function ensureToolTraceList() {
    const inner = ensureTurn();
    if (!inner) {
      return null;
    }
    // Words said since the group's last step: what comes now is told after them.
    if (toolTraceEl && inner.lastElementChild !== toolTraceEl) {
      settleToolTrace();
      toolTraceEl = null;
    }
    if (!toolTraceEl) {
      const group = document.createElement("div");
      group.className = "tool-trace";
      const head = document.createElement("button");
      head.type = "button";
      head.className = "trace-summary st-head";
      head.setAttribute("aria-expanded", "false");
      head.hidden = true;
      const words = document.createElement("span");
      words.className = "st-words";
      const chev = document.createElement("span");
      chev.className = "st-chev";
      chev.innerHTML = orchIconMarkup("chevron-down", { size: "sm" });
      head.appendChild(words);
      head.appendChild(chev);
      const list = document.createElement("div");
      list.className = "tool-trace-list";
      list.id = "st-list-" + ++feedIds;
      head.setAttribute("aria-controls", list.id);
      head.addEventListener("click", () => feedToggle(group));
      group.appendChild(head);
      group.appendChild(list);
      feedStats.set(group, {
        live: true,
        last: null,
        choice: undefined,
        read: new Set(),
        changed: new Set(),
        deleted: new Set(),
        run: 0,
        search: 0,
        helpers: 0,
        other: 0,
        failed: 0,
        skipped: 0,
        stopped: 0,
        thoughts: 0,
      });
      inner.appendChild(group);
      toolTraceEl = group;
    }
    return toolTraceEl.querySelector(".tool-trace-list");
  }

  /** The group is over: nothing is its last step any more. */
  function settleToolTrace() {
    const s = toolTraceEl && feedStats.get(toolTraceEl);
    if (!s) return;
    s.live = false;
    if (s.last) feedKeep(s.last);
    feedSay(toolTraceEl);
  }

  /** A row has joined its group. @param {HTMLElement} row */
  function feedAdd(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s) return;
    // A group takes its name from its first row, and with it the person's choice.
    if (group.querySelector(".tool-trace-list")?.firstElementChild === row) {
      const chosen = feedChoices.get("group|" + feedKey(row));
      if (chosen !== undefined) feedShow(group, chosen);
    }
    const before = s.last;
    s.last = row;
    feedKeep(row);
    if (before) feedKeep(before);
  }

  /** Whether the person is on a row: folding it now would take it from under them. */
  function feedHeld(row) {
    return (feedPressed && row.contains(feedPressed)) || (document.activeElement && row.contains(document.activeElement));
  }

  /** Whether a row stays in sight when its group is folded. @param {HTMLElement} row */
  function feedKeep(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s) return;
    const keep =
      row.classList.contains("running") ||
      row.classList.contains("tool-failed") ||
      row.classList.contains("tool-skipped") ||
      row.dataset.opened === "1" ||
      isAskTool(row.dataset.tool) ||
      (s.live && s.last === row) ||
      Boolean(row.querySelector(".st-helper.st-alive, .st-helper.st-bad, .st-shots"));
    // What is in sight stays while the reader is up the log, or on it.
    if (!keep && !feedRestoring && row.classList.contains("st-keep") && (!logFollows || feedHeld(row))) {
      feedLater.add(row);
      return;
    }
    feedLater.delete(row);
    row.classList.toggle("st-keep", keep);
  }

  function feedRelease() {
    for (const row of [...feedLater]) feedKeep(row);
  }
  document.addEventListener("pointerdown", (e) => {
    feedPressed = /** @type {any} */ (e.target);
  }, true);
  // After the click the release makes, so it lands on what was pressed.
  for (const type of ["pointerup", "pointercancel"]) {
    document.addEventListener(type, () => setTimeout(() => {
      feedPressed = null;
      feedRelease();
    }, 0), true);
  }
  messagesEl?.addEventListener("focusout", () => setTimeout(feedRelease, 0));

  /**
   * The call a row stands for, the same when the chat is drawn again: its chat,
   * its turn, its id (a thought has none) and which of that id it is.
   */
  function feedKey(row) {
    return JSON.stringify([activeSessionId, row.dataset.turn || "", row.dataset.toolId || " think", row.dataset.nth || "0"]);
  }

  function feedShow(group, open) {
    group.classList.toggle("st-open", open);
    group.querySelector(".st-head")?.setAttribute("aria-expanded", String(open));
  }

  /** @param {HTMLElement} group */
  function feedToggle(group) {
    const s = feedStats.get(group);
    const head = group.querySelector(".st-head");
    if (!s || !head) return;
    const stood = head.getBoundingClientRect().top;
    s.choice = !group.classList.contains("st-open");
    feedShow(group, s.choice);
    // Folding by hand folds what was waiting to.
    if (!s.choice) {
      for (const row of [...feedLater]) {
        if (row.closest(".tool-trace") !== group) continue;
        feedLater.delete(row);
        row.classList.remove("st-keep");
      }
    }
    const first = group.querySelector(".tool-trace-list")?.firstElementChild;
    if (first) feedChoices.set("group|" + feedKey(first), s.choice);
    feedStay(head, stood);
  }

  /** The line pressed stays where it was, and its reader is not thrown to the end. */
  function feedStay(el, stood) {
    if (!messagesEl) return;
    feedResume = false;
    messagesEl.scrollTop += el.getBoundingClientRect().top - stood;
    logFollows = messagesEl.scrollHeight - messagesEl.scrollTop - messagesEl.clientHeight < 2;
    feedLatest();
  }

  /** A row's own body was opened or shut by the person. @param {HTMLElement} row */
  function feedRowChoice(row, open) {
    row.dataset.opened = open ? "1" : "0";
    feedChoices.set("row|" + feedKey(row), open);
    feedKeep(row);
  }

  /** Paths of one file written two ways are one file. */
  function feedAddPath(set, path) {
    const clean = String(path).replace(/\\/g, "/").replace(/\/\.\//g, "/").replace(/^(\.\/)+/, "");
    if (set.has(clean)) return;
    if (/^([a-z]:)?\//i.test(clean) || set.hasFull) {
      for (const other of set) if (samePath(other, clean)) return;
      set.hasFull = true;
    }
    set.add(clean);
  }

  /** A call has ended: what it did is added to its group's words. @param {HTMLElement} row */
  function feedCount(row, name, argsRaw, target, content) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    if (!s || row.dataset.counted) return;
    row.dataset.counted = "1";
    const outcome = toolCallOutcome(content, name);
    if (outcome !== "ok") s[outcome]++;
    else {
      const step = stepOf(name, argsRaw, target);
      if (step.kind === "read" || step.kind === "changed" || step.kind === "deleted") {
        feedAddPath(s[step.kind], step.path || row.dataset.toolId || "");
      } else s[step.kind]++;
    }
    feedSay(group);
  }

  /** The line's words. */
  function feedWords(s) {
    const parts = [];
    const say = (key, n) => n && parts.push(i18nCount("feed." + key, n));
    say("read", s.read.size);
    say(s.read.size ? "changed" : "changed_files", s.changed.size);
    say("deleted", s.deleted.size);
    say("run", s.run);
    say("search", s.search);
    say("helpers", s.helpers);
    say(parts.length ? "more" : "actions", s.other);
    say("failed", s.failed);
    say("skipped", s.skipped);
    say("stopped", s.stopped);
    const text = parts.join(", ");
    return text ? text[0].toUpperCase() + text.slice(1) : "";
  }

  /** @param {HTMLElement} group */
  function feedSay(group) {
    const s = feedStats.get(group);
    const head = group.querySelector(".st-head");
    const words = head?.querySelector(".st-words");
    if (!s || !words) return;
    const text = feedWords(s) || (s.thoughts && !s.live ? i18n("reason.brief") : "");
    if (words.textContent !== text) words.textContent = text;
    head.hidden = !text;
  }

  /** The page's language changed: every line and word of the feed is said again. */
  function feedReword() {
    for (const group of messagesEl?.querySelectorAll(".tool-trace") || []) feedSay(group);
    for (const row of messagesEl?.querySelectorAll(".tool-block") || []) {
      if (row.querySelector(".tool-body-cmd") || row.classList.contains("tool-stopped")) renderToolBody(row);
      // The name has a node of its own once the row has said what it ran on.
      const label = row.querySelector(".tool-head .tr-name") || row.querySelector(".tool-head .tool-label");
      if (label && row.dataset.tool) label.textContent = toolDisplayName(row.dataset.tool);
      sayRow(row);
    }
    for (const el of messagesEl?.querySelectorAll(".think-row .tr-name") || []) el.textContent = i18n("think.label");
    sayWhatWaits();
    for (const node of subagentByTask.values()) feedHelper(node);
  }

  /** The row of the call that started a subagent, once it is drawn. */
  function feedCallBlock(node) {
    const id = node.parentToolCallId;
    if (!id) return null;
    // A subagent's call is its own: the Lead's call of the same id is not it.
    const scoped = node.parentTaskId ? node.parentTaskId + ":" + id : id;
    // Only the tools the core starts a child from (inprocess_tools.go and
    // agency.go): a later step may reuse the id for a call that starts nobody.
    const starts = (row) => ["task", "task_spawn", "task.spawn", "send_message"].includes((row.dataset.tool || "").toLowerCase());
    // By its turn; an older core's log names none, and the newest row is it.
    const newest = toolBlocks.get(scoped);
    const rows = node.turn ? feedRows.get(JSON.stringify([node.turn, scoped])) || [] : newest ? [newest] : [];
    return [...rows].reverse().find(starts) || null;
  }

  /** The line of a subagent already drawn, by its task. */
  function feedLine(taskId) {
    return [...(messagesEl?.querySelectorAll(".st-helper") || [])].find((h) => h.dataset.taskId === taskId) || null;
  }

  /** A subagent as another one names it: its role and what it was asked for. */
  function subagentNamed(id) {
    const node = subagentByTask.get(id);
    return [subagentRoleName(node?.type || "agent"), !node || node.label === id ? "" : node.label].filter(Boolean).join(" · ");
  }

  /** Whom one that is held back still waits for: the first, and how many more. */
  function subagentsAhead(node) {
    const ids = (node.waitingFor || []).filter((id) => subagentByTask.has(id) && !subagentByTask.get(id).endedAt);
    return ids.length ? subagentNamed(ids[0]) + (ids.length > 1 ? " +" + (ids.length - 1) : "") : "";
  }

  /** A subagent is told of beside the call that started it, by its task. */
  function feedHelper(node) {
    let line = feedLine(node.taskId);
    // Beside the call that started it; when that call is not in the chat, as a
    // subagent's are not in the web's, under the subagent that made it.
    const call = feedCallBlock(node);
    const above = !call && node.parentTaskId ? feedLine(node.parentTaskId) : null;
    const block = line ? line.closest(".tool-block") : call || above?.closest(".tool-block");
    if (!block) return;
    const born = !line;
    if (born) {
      line = document.createElement("div");
      line.className = "st-helper";
      line.dataset.taskId = node.taskId;
      for (const cls of ["st-who", "st-what", "st-state"]) {
        const span = document.createElement("span");
        span.className = cls;
        line.appendChild(span);
      }
      if (above) above.appendChild(line);
      else block.insertBefore(line, block.querySelector(".subagent-tools"));
    }
    const status = node.status || "running";
    const say = (cls, text) => {
      const el = line.querySelector("." + cls);
      if (el && el.textContent !== text) el.textContent = text;
    };
    say("st-who", subagentRoleName(node.type || "agent"));
    say("st-what", node.label || node.taskId);
    const ahead = status === "waiting" ? subagentsAhead(node) : "";
    say("st-state", ahead ? i18n("subagents.waits_for", { who: ahead }) : i18n("subagents.status." + status));
    line.classList.toggle("st-alive", status === "running" || status === "waiting");
    line.classList.toggle("st-bad", status === "error" || status === "incomplete");
    feedKeep(block);
    // Those it started, told of before it was drawn.
    if (born) {
      for (const child of subagentByTask.values()) {
        if (child.parentTaskId === node.taskId) feedHelper(child);
      }
    }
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
    feedMark(row, " think");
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
      const stood = head.getBoundingClientRect().top;
      body.classList.toggle("hidden");
      head.classList.toggle("open");
      feedRowChoice(row, head.classList.contains("open"));
      feedStay(head, stood);
    });
    row.appendChild(head);
    row.appendChild(body);
    list.appendChild(row);
    const s = feedStats.get(toolTraceEl);
    if (s) s.thoughts++;
    feedAdd(row);
    if (text) {
      body.textContent = text;
      setThinkLine(row, false);
    }
    feedSay(toolTraceEl);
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

  /** A thought that came to nothing leaves its group, and an empty group the page. */
  function feedDrop(row) {
    const group = row.closest(".tool-trace");
    const s = group && feedStats.get(group);
    const before = row.previousElementSibling;
    row.remove();
    if (!s) return;
    s.thoughts--;
    if (s.last === row) {
      s.last = before;
      if (before) feedKeep(before);
    }
    if (!group.querySelector(".tool-trace-list")?.firstElementChild) {
      group.remove();
      if (toolTraceEl === group) toolTraceEl = null;
    } else feedSay(group);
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
      feedDrop(reasoningDetails);
    } else {
      setThinkLine(reasoningDetails, false);
      const open = feedChoices.get("row|" + feedKey(reasoningDetails));
      // Set as it stood, not pressed: a press would also move the log.
      if (open) {
        reasoningDetails.dataset.opened = "1";
        reasoningDetails.querySelector(".think-body")?.classList.remove("hidden");
        reasoningDetails.querySelector(".tool-head")?.classList.add("open");
        feedKeep(reasoningDetails);
      }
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
    // On the web page the list is the strip's, and out of sight behind a question.
    if (stageView && !stageView.reviewing()) return false;
    if (!pendingExpanded || !pendingState.diff.length || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return false;
    const view = appViewEl?.dataset.view;
    if (viewHost ? !viewHost.chatKey(e.target) : view && view !== "chat") return false;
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
      drawDiffHead(block, head, filePath, diffStatsHtml(stats));
      const lines = document.createElement("div");
      lines.className = "diff-preview-body";
      diffWrap.appendChild(head);
      diffWrap.appendChild(lines);
      if (body) {
        body.replaceWith(diffWrap);
      } else {
        block.appendChild(diffWrap);
      }
    } else {
      const head = diffWrap.querySelector(".diff-preview-head");
      if (head) {
        drawDiffHead(block, head, filePath, diffStatsHtml(stats));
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
  /**
   * What the agent asks the person now, or null. One question, whoever draws
   * it: the card over the composer, or the web page's stage strip (stageView).
   * @type {null | {askId: any, kind: "permission" | "question" | "plan", request?: any, asker?: any, questions: any[], index: number, answers: string[], since: number, chat: string, words: string, begun: boolean}}
   *   chat: whose question it is; words: what the person has begun to write in
   *   answer to this step; begun: the question came back with such words.
   */
  let askState = null;

  /**
   * Answers begun and not given, by the question's id: its chat was left, and
   * they stand in the question again when it does. asked: the questions, as
   * another core may give the same id to others. gone: the question was
   * withdrawn meanwhile, and the words are for the chat's message field.
   * @type {Map<any, {chat: string, asked: string, index: number, answers: string[], words: string, gone: boolean}>}
   */
  const begunAnswers = new Map();

  /**
   * The web page's strip over the message field, which says in one place what
   * the card, the line under the chat, the checklist and the bar of edits say
   * here. draw: what it shows has changed; first: what takes the focus of a
   * question; own: the field for the person's own words, when there is one;
   * place: the element it stands in; reviewing: whether it lists the edits now.
   * @type {null | {draw: () => void, first: () => any, own: () => any, place: any, reviewing: () => boolean}}
   */
  let stageView = null;

  /** How long a question that has just come takes no answer: the press may be for the one before it. */
  const ASK_HOLD_MS = 400;

  /** When the message field's button last turned from Send into Stop or back. */
  let sendFacedAt = 0;

  /** Whether an answer given now is for the question on screen. */
  function askHeard() {
    return Boolean(askState) && Date.now() - askState.since >= ASK_HOLD_MS;
  }

  /** When the words of an answer came into the message field by themselves. */
  let wordsCameAt = 0;

  /**
   * The question goes and the person had not answered it. The words they were
   * writing wait for it, or, when nobody waits for the answer, go to the
   * message field. The person's keys go there either way: left where the
   * question was, the next letter would answer the question that comes after it.
   * @param {boolean} gone nobody waits for the answer any more
   */
  function leaveQuestion(gone) {
    if (!askState || !inputEl) return;
    const { askId, chat, questions, index, answers } = askState;
    const field = stageView ? stageView.own() : overlayInput?.classList.contains("hidden") ? null : overlayInput;
    const words = String(field?.value || "").trim();
    if (gone) wordsToMessage(answers, words, false);
    else if (words || index) begunAnswers.set(askId, { chat, asked: JSON.stringify(questions), index, answers: [...answers], words, gone: false });
    if (field && field === document.activeElement) {
      wordsCameAt = Date.now();
      inputEl.focus({ preventScroll: true });
    }
  }

  /**
   * An answer nobody waits for goes to the message field, under what is written
   * there already: what was answered to the steps before, a line for each, and
   * then the words begun. A line in the chat says so when the person may not
   * see it happen: the field had words of its own, they were in another chat,
   * or what comes back had left the screen steps ago.
   * @param {string[]} answers @param {string} words @param {boolean} late
   */
  function wordsToMessage(answers, words, late) {
    const given = [...answers, words].filter((a) => String(a || "").trim()).join("\n");
    if (!given || !inputEl) return;
    const draft = inputEl.value.trimEnd();
    inputEl.value = draft ? draft + "\n\n" + given : given;
    wordsCameAt = Date.now();
    autoGrow();
    updateBusyUi();
    if (!draft && !late && !answers.length) return;
    endAnswerPart();
    appendMsg("system", i18n("question.words_kept"));
  }

  /**
   * The host takes the question off the screen: its chat was left, or, with
   * ids, these questions, on the screen or not, wait for no answer any more.
   * @param {any[]} [ids]
   */
  function dropAsks(ids) {
    if (!Array.isArray(ids)) return hideOverlay();
    if (askState && ids.includes(askState.askId)) hideOverlay(false, true);
    for (const id of ids) {
      const begun = begunAnswers.get(id);
      if (begun) begun.gone = true;
    }
    giveBegunWords();
  }

  /** The chat on screen gets the words of its questions that were withdrawn while it was not. */
  function giveBegunWords() {
    for (const [id, begun] of begunAnswers) {
      if (!begun.gone || begun.chat !== activeSessionId) continue;
      begunAnswers.delete(id);
      wordsToMessage(begun.answers, begun.words, true);
    }
  }

  /**
   * @param {boolean} [answered] by the person, and not taken back or replaced
   * @param {boolean} [gone] nobody waits for the answer any more
   */
  function hideOverlay(answered, gone) {
    if (!answered) leaveQuestion(Boolean(gone));
    overlay?.classList.add("hidden");
    if (overlayOptions) overlayOptions.innerHTML = "";
    if (overlayActions) overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
    askState = null;
    sayWhatWaits();
    stageView?.draw();
  }

  /** @param {any} request */
  function isLspAsk(request) {
    return request.kind === "lsp.install" || request.tool === "lsp.install";
  }

  /**
   * What a permission can be answered with. One of them is the main one: a yes
   * for ever is not given by the way.
   * @param {any} request
   * @returns {{label: string, approved: boolean, always?: boolean, main?: boolean}[]}
   */
  function permissionChoices(request) {
    if (isLspAsk(request)) {
      return [
        { label: i18n("perm.skip"), approved: false },
        { label: i18n("perm.install_always"), approved: true, always: true },
        { label: i18n("perm.install_once"), approved: true, main: true },
      ];
    }
    // After untrusted text each call is asked about: a yes for ever is what
    // that text would want. So is each risky one.
    const each = request.kind === "taint" || request.kind === "risk";
    return [
      { label: i18n("perm.deny"), approved: false },
      ...(each ? [] : [{ label: i18n("perm.allow_always"), approved: true, always: true }]),
      { label: i18n("perm.allow_once"), approved: true, main: true },
    ];
  }

  /** @param {{approved: boolean, always?: boolean}} choice */
  function answerPermission(choice) {
    if (!askHeard() || askState.kind !== "permission") return;
    const askId = askState.askId;
    hideOverlay(true);
    host.postMessage({ type: "permissionReply", approved: choice.approved, always: Boolean(choice.always), askId });
  }

  /** The answer to the step on screen; the last one sends them all. @param {string} text */
  function answerQuestion(text) {
    if (!askHeard() || askState.kind === "permission") return;
    askState.answers.push(text);
    askState.index += 1;
    askState.words = "";
    askState.begun = false;
    askState.since = Date.now();
    renderQuestionStep();
  }

  /** @param {any} request @param {any} [askId] */
  function showPermissionOverlay(request, askId) {
    if (!overlay || !overlayTitle || !overlayBody || !overlayActions) return;
    hideOverlay(); // nothing of the prompt before it stays
    askState = { askId, kind: "permission", request, questions: [], index: 0, answers: [], since: Date.now(), chat: activeSessionId, words: "", begun: false };
    const isLSP = isLspAsk(request);
    overlayTitle.textContent = isLSP
      ? i18n("perm.install_lsp")
      : i18n("perm.allow_tool", { tool: request.tool || i18n("perm.tool") });
    const extra = isLSP ? i18n("perm.install_extra") : request.kind === "taint" ? i18n("perm.taint_extra") : "";
    overlayBody.textContent = [request.description, pushTarget(request), request.reason, extra]
      .filter(Boolean)
      .join("\n\n");
    overlayActions.innerHTML = "";
    permissionChoices(request).forEach((choice) => {
      const el = document.createElement("button");
      el.type = "button";
      el.className = "pill" + (choice.main ? " primary" : "");
      el.textContent = choice.label;
      el.addEventListener("click", () => answerPermission(choice));
      overlayActions.appendChild(el);
    });
    overlay.classList.remove("hidden");
    sayWhatWaits();
    stageView?.draw();
  }

  /**
   * @param {any[]} questions @param {any} [askId]
   * @param {string} [kind] "plan" for the plan's own question
   * @param {{agent?: string, task_id?: string}} [asker] the subagent whose question it is
   * @param {string} [chat] whose turn asks
   */
  function showQuestionOverlay(questions, askId, kind, asker, chat) {
    hideOverlay();
    const kept = begunAnswers.get(askId);
    begunAnswers.delete(askId);
    const { index, answers, words } = kept && kept.asked === JSON.stringify(questions) ? kept : { index: 0, answers: [], words: "" };
    askState = {
      askId, kind: kind === "plan" ? "plan" : "question", asker, questions, index, answers, since: Date.now(),
      chat: chat || activeSessionId, words, begun: Boolean(words),
    };
    renderQuestionStep();
    sayWhatWaits();
  }

  function renderQuestionStep() {
    const q = askState?.questions[askState.index];
    if (!q || !overlay || !overlayTitle || !overlayBody || !overlayOptions || !overlayActions) {
      const { answers = [], askId } = askState || {};
      hideOverlay(true);
      host.postMessage({ type: "questionReply", answers, askId });
      return;
    }
    overlayTitle.textContent = i18n("question.step", {
      n: askState.index + 1,
      total: askState.questions.length,
    });
    overlayBody.textContent = q.question || "";
    overlayOptions.innerHTML = "";
    overlayActions.innerHTML = "";
    overlayInput?.classList.add("hidden");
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
        btn.addEventListener("click", () => answerQuestion(opt));
        overlayOptions.appendChild(btn);
      });
    } else {
      overlayInput?.classList.remove("hidden");
      if (overlayInput) overlayInput.value = askState.words;
      const next = document.createElement("button");
      next.type = "button";
      next.className = "pill primary";
      next.textContent = i18n("question.next");
      next.addEventListener("click", () => answerQuestion(overlayInput?.value || ""));
      overlayActions.appendChild(next);
    }
    overlay.classList.remove("hidden");
    stageView?.draw();
    // The question takes the focus so the keyboard answers it (a digit picks
    // an option, Enter sends a typed answer), but never out of a text the
    // person is writing: the next key would be the answer.
    if (!isTextField(document.activeElement) || askPlace()?.contains(document.activeElement)) focusAsk();
  }

  /** Where the question stands. */
  function askPlace() {
    return stageView ? stageView.place : overlay;
  }

  /** Put the focus where the question is answered; for a permission, on the refusal. */
  function focusAsk() {
    const typed = overlayInput && !overlayInput.classList.contains("hidden") ? overlayInput : null;
    const at = stageView ? stageView.first() : overlayOptions?.querySelector("button") || typed || overlayActions?.querySelector("button");
    at?.focus({ preventScroll: true });
  }

  overlayInput?.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.isComposing) {
      ev.preventDefault();
      /** @type {HTMLElement | null} */ (overlayActions?.querySelector("button.primary"))?.click();
    }
  });

  // A key that is held down answers one question, not every one that follows.
  document.addEventListener(
    "keydown",
    (ev) => {
      if (ev.repeat && askState && (ev.key === "Enter" || ev.key === " ") && askPlace()?.contains(ev.target)) ev.preventDefault();
    },
    true
  );

  // 1…9 picks the numbered option of the question on screen, unless the key is
  // meant for a text field (the composer, the answer input) or for what stands
  // beside the chat or over it. Alt+Q leads to the question from anywhere,
  // a text field included; a host that lets the person choose the keys has it
  // in its own table (83-keys.js).
  document.addEventListener("keydown", (ev) => {
    if (!askState || ev.ctrlKey || ev.metaKey || ev.isComposing || ev.repeat) return;
    if (ev.altKey) {
      if (!fieldHost && ev.code === "KeyQ" && !ev.shiftKey) {
        ev.preventDefault();
        focusAsk();
      }
      return;
    }
    if (askState.kind === "permission" || !/^[1-9]$/.test(ev.key)) return;
    if (isTextField(/** @type {any} */ (ev.target))) return;
    if (viewHost && !viewHost.chatKey(ev.target)) return;
    const opt = askState.questions[askState.index]?.options?.[Number(ev.key) - 1];
    if (opt !== undefined) {
      ev.preventDefault();
      answerQuestion(opt);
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
    feedNewTurn();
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
    el.textContent = sec < 1 ? "" : formatSeconds(sec);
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
      const stops = composerStops();
      if (stops !== sendBtn.classList.contains("is-busy")) sendFacedAt = Date.now();
      sendBtn.classList.toggle("is-busy", stops);
      sendBtn.setAttribute("aria-busy", busy ? "true" : "false");
      sendBtn.title = stops ? i18n("composer.stop") : fieldHost?.sendTitle() || i18n("composer.send");
      sendBtn.setAttribute("aria-label", sendBtn.title);
    }
    setTypingIndicator(busy && !stageView, label);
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
    // The menus are drawn again here and not in updateBusyUi, which runs for
    // every piece of the answer.
    syncAccessUi();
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
    composerMenus?.close();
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
        postFromChat({ type: "slashCommand", cmd: "/compact" });
        return;
      }
      inputEl.value = trimmed;
      hidePalette();
      postFromChat({ type: "slashCommand", cmd: item.cmd, access: accessLevel() });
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

  /** Other spellings of our tools' names (internal/agent/digest/names.go). */
  const TOOL_ALIASES = {
    "fs.read": "read", "fs.list": "ls", "list": "ls", "fs.write": "write", "file.write_atomic": "write", "fs.edit": "edit",
    "fs.glob": "glob", "search.text": "grep", "search": "grep", "code.symbols": "symbols", "explore_codebase": "explore",
    "exec.run": "bash", "exec": "bash", "bash_output": "bash.output", "bash_kill": "bash.kill",
    "todo.write": "todowrite", "todo.read": "todoread", "task.spawn": "task_spawn", "task.wait": "task_wait",
    "task.cancel": "task_cancel", "task.result": "task_result", "web.fetch": "webfetch", "web.search": "websearch",
    "memory.write": "memory_write", "memory.read": "memory_read",
  };

  /**
   * The word a call is told by: ours in the reader's language; an MCP tool, and
   * one not known here, by its own name.
   */
  function toolDisplayName(name) {
    const raw = String(name || "");
    if (!raw) return "Tool";
    const n = raw.toLowerCase();
    if (n.startsWith("mcp:")) return raw;
    const key = "tool.name." + (Object.hasOwn(TOOL_ALIASES, n) ? TOOL_ALIASES[n] : n);
    const word = i18n(key);
    return word === key ? raw : word;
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

  /** The whole command as a line: a call may name the program and its arguments apart. @param {any} args */
  function commandLine(args) {
    const words = Array.isArray(args.args) ? args.args.map(String) : [];
    return [String(args.command || ""), ...words.map((w) => (w && !/[\s"'\\]/.test(w) ? w : JSON.stringify(w)))].join(" ").trim();
  }

  /** The checklist a call wrote, in words: "3 to-dos · 1 done". */
  function todosWords(todos) {
    if (!todos.length) return i18n("todos.none");
    const done = todos.filter((t) => normalizeTodoStatus(t?.status) === "done").length;
    return i18nCount("todos.count", todos.length) + (done ? " · " + i18n("todos.done", { n: done }) : "");
  }

  /**
   * A row's words: the tool, then what it ran on — "Read · src/app.js",
   * "Glob · *", "Shell · List files in the working directory". The detail is
   * the path as the model gave it, the pattern, or a command's own
   * description (the command itself when it has none, and in the tooltip).
   * Of a result only plain words are shown, never JSON.
   * @returns {{ name: string; detail: string; title: string }}
   */
  function toolRowParts(name, argsRaw, content) {
    const disp = toolDisplayName(name);
    const kind = toolKind(name);
    if (isAskTool(name)) {
      const detail = askedAndSaid(argsRaw, content);
      if (detail) return { name: disp, detail, title: detail };
    }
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
      const cmd = commandLine(args);
      const desc = String(args.description || "");
      return { name: disp, detail: desc || cmd, title: cmd || desc };
    }
    if (kind === "todo" || kind === "task") {
      const args = parseToolArgs(argsRaw);
      const said = Array.isArray(args.todos) ? todosWords(args.todos) : String(args.description || args.goal || "");
      if (said) return { name: disp, detail: said, title: said };
    }
    const view = toolResultView(stoppedCall(content) ?? content);
    const plain = view.kind === "text" && !/^\s*[[{]/.test(view.text) && view.text.length < 80;
    return { name: disp, detail: plain ? view.text : "", title: "" };
  }

  /** The calls that put a question to the person: their rows keep the answer. */
  function isAskTool(name) {
    return ["question", "plan_exit", "mode_switch"].includes(String(name || "").toLowerCase());
  }

  /** The person said no to the call: its answer, not a failure of the tool. */
  function refusedByPerson(content) {
    return /^error: denied: [^\n]*\bdenied by (the user|interactive permission requester)/.test(String(content || ""));
  }

  /** "question — answer" of such a call; what is not known is left out. */
  function askedAndSaid(argsRaw, content) {
    let result = null;
    try {
      result = JSON.parse(content || "");
    } catch {
      /* no answer yet, or a refusal in plain words */
    }
    if (typeof result?.status === "string") {
      const word = { switched: "ask.agreed", continue: "ask.declined", declined: "ask.declined" }[result.status];
      return [word ? i18n(word) : "", String(result.user_answer || "")].filter(Boolean).join(": ");
    }
    const questions = parseToolArgs(argsRaw).questions;
    const answers = Array.isArray(result?.answers) ? result.answers : [];
    const pairs = Array.isArray(questions) ? questions.map((q, i) => [q?.question, answers[i]]) : answers.map((a) => [a]);
    return pairs.map((pair) => pair.filter(Boolean).join(" — ")).filter(Boolean).join("; ");
  }

  /**
   * What a call did, for the feed's words: from where the core says it worked
   * (its target), or, for a saved call that has none, from the same arguments
   * the core reads it from (internal/agent/tool_target.go).
   * @param {{ path?: string, action?: string }=} target
   * @returns {{ kind: "read"|"changed"|"deleted"|"run"|"search"|"helpers"|"other", path?: string }}
   */
  function stepOf(name, argsRaw, target) {
    const n = String(name || "").toLowerCase();
    if (n.startsWith("mcp:")) return { kind: "other" };
    if (["task", "task_spawn", "task.spawn"].includes(n)) return { kind: "helpers" };
    const args = parseToolArgs(argsRaw);
    const actions = { read: "read", edit: "changed", create: "changed", delete: "deleted", run: "run", search: "search" };
    const byName = {
      "read": "read", "fs.read": "read", "fs.edit": "changed", "explore_codebase": "search", "write": "changed", "edit": "changed", "fs.write": "changed",
      "file.write_atomic": "changed", "fs.rename": "changed", "fs.delete": "deleted", "bash": "run",
      "exec.run": "run", "exec": "run", "grep": "search", "search.text": "search", "search": "search",
      "glob": "search", "symbols": "search", "code.symbols": "search", "explore": "search",
    };
    const kind = (target && actions[target.action]) || byName[n] || "other";
    const path = target?.path || (n === "fs.rename" ? args.new_path : args.path || args.filePath || args.file_path);
    return { kind, path: typeof path === "string" ? path.trim() : "" };
  }

  // formatToolDuration renders a tool's own time the way the TUI does
  // (ui/tui/view/tool_group.go), in the page's language: sub-second work in ms
  // because "0.4s" hides the difference between 350ms and 450ms, seconds with
  // one decimal, and anything past a minute in m/s because "91.4s" stops being
  // readable.
  function formatToolDuration(ms) {
    if (!Number.isFinite(ms) || ms < 0) return "";
    if (ms < 999.5) return i18n("time.ms", { n: Math.round(ms) });
    // 59950+ rounds to "60.0s", which reads like a bug next to "1m 00s".
    if (ms < 59950) {
      const n = (ms / 1000).toLocaleString(currentUiLang(), { minimumFractionDigits: 1, maximumFractionDigits: 1 });
      return i18n("stage.seconds", { n });
    }
    // Round to whole seconds BEFORE splitting: rounding the remainder
    // separately turns 59999ms into "0m 60s".
    return formatSeconds(Math.round(ms / 1000));
  }

  /** "12s", "1m 05s": how long something has been going on, in whole seconds. */
  function formatSeconds(sec) {
    return sec < 60 ? i18n("stage.seconds", { n: sec }) : i18n("stage.minutes", { m: Math.floor(sec / 60), s: String(sec % 60).padStart(2, "0") });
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

  const CUT_MARK = "...(truncated)";

  /**
   * A command's result (tools/exec.RunResponse) as what it printed, or null
   * when it is not that. The core's event carries only the start of a long one,
   * cut anywhere: what came of it is read.
   * @returns {{ code: number, ms?: number, cut: boolean, text: string } | null}
   */
  function commandResult(raw) {
    let s = String(raw || "").trim();
    const cut = s.endsWith(CUT_MARK);
    let r = null;
    // Cut after what was printed, only the figures behind it are lost.
    let lost = cut;
    if (!cut) {
      try {
        r = JSON.parse(s);
      } catch {
        return null;
      }
    } else {
      s = s.slice(0, -CUT_MARK.length);
      const head = /^\{"exit_code":(-?\d+),"stdout":"/.exec(s);
      if (!head) return null;
      // A string from here to its quote, or to where it was cut.
      const read = (from) => {
        const body = /^(?:[^"\\]|\\u[0-9a-fA-F]{4}|\\[^u])*/.exec(s.slice(from))[0];
        try {
          return { value: JSON.parse('"' + body + '"'), end: from + body.length };
        } catch {
          return { value: "", end: s.length };
        }
      };
      const out = read(head[0].length);
      const next = '","stderr":"';
      const err = s.startsWith(next, out.end) ? read(out.end + next.length) : null;
      lost = !err || s[err.end] !== '"';
      r = { exit_code: Number(head[1]), stdout: out.value, stderr: err ? err.value : "" };
    }
    if (!r || typeof r.exit_code !== "number" || typeof r.stdout !== "string" || typeof r.stderr !== "string") return null;
    const text = [r.stderr, r.stdout]
      .map((part) => part.replace(/\r\n/g, "\n").replace(/\n+$/, ""))
      .filter(Boolean)
      .join("\n");
    return { code: r.exit_code, ms: r.duration_ms, cut: lost || r.truncated === true, text };
  }

  /** The quiet line above a command's output. */
  function commandNote(run) {
    const parts = [i18n("tool.cmd.code", { n: run.code })];
    if (typeof run.ms === "number") parts.push(formatToolDuration(run.ms));
    if (run.cut) parts.push(i18n("tool.cmd.truncated"));
    return parts.join(" · ");
  }

  /** What the body shows of a command, unless asked for as it is. */
  function commandShown(block) {
    const name = String(block.dataset.tool || "").toLowerCase();
    if (block.dataset.bodyFormat === "raw" || !["bash", "exec", "exec.run"].includes(name)) return null;
    return commandResult(toolFullContent.get(block));
  }

  /**
   * Colour a pretty-printed JSON document. A tokeniser rather than a
   * parser: it runs over text this renderer produced with
   * JSON.stringify, so the grammar it has to survive is only ever that.
   * Everything is escaped before a span goes near it.
   */
  function highlightJson(text) {
    // Read as it is and escaped piece by piece: a number looked for in escaped
    // text is found inside "&#39;" too, and the entity came out as letters.
    const token = /("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g;
    const span = (cls, s) => `<span class="${cls}">${escapeHtml(s)}</span>`;
    let out = "";
    let last = 0;
    for (let m; (m = token.exec(text)); last = token.lastIndex) {
      const [, str, colon, lit, num] = m;
      out += escapeHtml(text.slice(last, m.index));
      if (str) out += span(colon ? "jkey" : "jstr", str) + (colon || "");
      else out += lit ? span("jlit", lit) : span("jnum", num);
    }
    return out + escapeHtml(text.slice(last));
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
    const command = /^(bash|exec|exec\.run)$/i.test(block.dataset.tool || "");
    const run = commandShown(block);
    // While a command runs its body is what it prints, whatever that looks like.
    const printing = command && block.classList.contains("running");
    const formatted = printing ? { text: full, kind: "text", unwrapped: false } : toolResultView(full);
    let view = raw ? { text: full, kind: "text", unwrapped: false } : formatted;
    if (run) view = { text: run.text || (run.cut ? "" : i18n("tool.cmd.empty")), kind: "text", unwrapped: true };
    // Of a call that was stopped, what it had printed, or that it was stopped.
    const cutShort = printing ? null : stoppedCall(full);
    if (cutShort !== null) view = { text: cutShort || i18n("tool.body.stopped"), kind: "text", unwrapped: false };
    // What came with no text has nothing to count over it: the line of how the
    // command ended takes the buttons, and the bar is not drawn as one.
    const bar = body.querySelector(".tool-body-bar");
    const silent = run ? !run.text : cutShort === "";
    bar?.classList.toggle("tool-body-line", silent);
    let note = body.querySelector(".tool-body-cmd");
    if (run && !note) {
      note = document.createElement("div");
      note.className = "tool-body-cmd";
    }
    if (note) {
      note.hidden = !run;
      if (run) {
        note.textContent = commandNote(run);
        if (silent && bar) bar.insertBefore(note, bar.firstChild);
        else body.insertBefore(note, pre);
      }
    }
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

    if (metaEl) metaEl.textContent = silent ? "" : toolBodyMeta(lines.length, (run ? run.text : cutShort ?? full).length);
    if (fmtBtn) {
      // Offered only when there is a second way to read the same bytes.
      fmtBtn.hidden = !(formatted.kind === "json" || formatted.unwrapped || (command && commandResult(full)));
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
   * tool actually returned. A command's is what it printed, as shown.
   */
  function copyToolBody(block, btn) {
    const run = commandShown(block);
    const kept = toolFullContent.get(block) || "";
    const full = run ? run.text : stoppedCall(kept) || kept;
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
    const outcome = running ? "" : toolCallOutcome(content, name);
    if (!running) {
      block.classList.toggle("tool-failed", outcome === "failed");
      block.classList.toggle("tool-skipped", outcome === "skipped");
      block.classList.toggle("tool-stopped", outcome === "stopped");
    }
    if (label) {
      const parts = toolRowParts(name, argsRaw, content);
      // Written into the nodes that are there: the arguments stream in while
      // the person may be pressing the row.
      const put = (cls, text) => {
        let el = label.querySelector("." + cls);
        if (!el) {
          if (label.firstElementChild === null) label.textContent = "";
          el = document.createElement("span");
          el.className = cls;
          label.appendChild(el);
        }
        if (el.textContent !== text) el.textContent = text;
        return el;
      };
      put("tr-name", parts.name);
      if (parts.detail) {
        put("tr-detail", parts.detail).classList.toggle("tr-path", Boolean(filePath && parts.detail === filePath));
      } else {
        label.querySelector(".tr-detail")?.remove();
      }
      if (parts.title) head.title = parts.title;
    }
    // A call that did not work says so in a word; colour alone is not read by
    // everyone.
    const word = running ? "" : refusedByPerson(content) ? "refused" : outcome === "ok" ? "" : outcome;
    if (sub && running) sub.textContent = i18n(`tool.${block === callThatWaits() ? wordOfWaiting() : "running"}`);
    if (!running) {
      // Only these say something of their arguments in the page's own words.
      const own = toolKind(name) === "todo" || isAskTool(name);
      rowSaid.set(block, { word, detail: own ? () => toolRowParts(name, argsRaw, content).detail : null });
      sayRow(block);
    }
    if (statsEl && filePath && isMutatingToolBlock(block)) {
      const diff = blockDiff(block);
      if (diff) {
        statsEl.innerHTML = statsHtml(countDiffStats(diff.before, diff.after));
      }
    }
  }

  /** What an ended row says in the page's language: how it ended, and the words of its detail when they are the page's own. */
  const rowSaid = new WeakMap();

  /** The words of an ended row, said now or, in another language, again. @param {any} block */
  function sayRow(block) {
    const said = rowSaid.get(block);
    const head = block.querySelector(".tool-head");
    if (!said || !head) return;
    const put = (cls, text) => {
      const el = head.querySelector(cls);
      if (el) el.textContent = text;
    };
    put(".tool-sub", said.word ? i18n(`tool.${said.word}`) : "");
    put(".tool-dur", block.dataset.durationMs ? formatToolDuration(Number(block.dataset.durationMs)) : "");
    if (said.detail) put(".tr-detail", said.detail());
  }

  /**
   * The turn's own call that waits for the person: it does not run. The
   * request does not name the call: of several it is the one whose words are
   * asked about, else the first, as the calls of a step run in their order.
   */
  function callThatWaits() {
    const permission = askState?.kind === "permission" ? askState.request : null;
    const asker = permission || askState?.asker;
    if (!askState || asker?.agent || asker?.task_id) return null;
    const running = Array.from(toolBlocks.values()).filter((b) => b.classList?.contains("running"));
    if (!permission) return running.find((b) => isAskTool(b.dataset.tool)) || null;
    const name = toolDisplayName(permission.tool || "");
    const plain = (text) => String(text || "").replace(/["'\\]/g, "");
    const rows = running.filter((b) => b.querySelector(".tr-name")?.textContent === name);
    return rows.find((b) => plain(b.querySelector(".tool-head")?.title) === plain(permission.description)) || rows[0] || null;
  }

  /** What the person is to give it. */
  const wordOfWaiting = () => (askState?.kind === "permission" ? "waits" : "waits_answer");

  /** A question came or went: the rows of the calls that have no answer say which. */
  function sayWhatWaits() {
    const waits = callThatWaits();
    for (const block of toolBlocks.values()) {
      const sub = block.classList?.contains("running") ? block.querySelector(".tool-sub") : null;
      if (sub) sub.textContent = i18n(`tool.${block === waits ? wordOfWaiting() : "running"}`);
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
      `<span class="sa-tools"><span class="sa-seg" role="group" aria-label="${escapeAttr(i18n("subagents.layout"))}">` +
      SA_LAYOUTS.map(
        (l) => `<button type="button" data-layout="${l}" aria-pressed="${saView.layout === l ? "true" : "false"}">${escapeAttr(i18n("subagents.layout." + l))}</button>`
      ).join("") +
      `</span>`;
    if (subagents.some((sa) => sa.startedAt)) {
      const on = Boolean(saView.replay);
      html += `<button type="button" class="sa-replay${on ? " on" : ""}" data-act="replay">${orchIconMarkup(on ? "stop" : "play", { size: 14 })}${escapeAttr(i18n(on ? "subagents.replay_stop" : "subagents.replay"))}</button>`;
    }
    return html + `</span>`;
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
      // With a tab of its own the tree may be out of sight, its selection kept.
      if (e.key === "Escape" && saView.selected && (!viewHost || viewHost.shown("subagents"))) saSelect("");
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
      time: status === "error" || status === "incomplete" || status === "stopped" || status === "waiting" || !clock ? i18n("subagents.status." + status) : clock,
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
                      return `<button type="button" class="sa-chip role-${r} status-${escapeAttr((w && w.status) || "done")}" data-go="${escapeAttr(id)}">${orchIconMarkup(SA_ROLE_ICON[r] || "tool", { size: 13 })}${escapeAttr(subagentNamed(id))}</button>`;
                    })
                    .join("")}</div>`
                : "") + (sa.waitReason ? `<p class="sa-note">${escapeAttr(saWaitReason(sa.waitReason))}</p>` : "")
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
        .map((st) => `<li><span class="sa-step-name">${escapeAttr(st.tool ? toolDisplayName(st.tool) : st.name)}</span>${st.detail ? `<span class="sa-mono" title="${escapeAttr(st.detail)}">${escapeAttr(st.detail)}</span>` : ""}</li>`)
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
    return feedCallBlock(sa) || (live && live.toolsEl) || null;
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
      steps.push({ tool: toolName, name: parts.name, detail: parts.detail || "", done: phase === "complete" });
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
    // One that was held back until its end has no start.
    if (!agentEvents.some((e) => /^child_(queued|started|done)$/.test(e.data.type))) return;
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
        const where = {
          quiet: true,
          at,
          taskId: d.task_id,
          parentToolCallId: d.parent_tool_call_id,
          turnId: d.turn_id,
          parentTaskId: d.parent_task_id,
          depth: d.depth,
          subagentType: d.subagent_type,
        };
        switch (d.type) {
          case "child_started":
            handleChildLifecycle({
              ...where,
              phase: "started",
              tier: d.tier,
              model: d.model,
              agent: d.agent,
              content: d.content,
            });
            break;
          case "child_queued":
            handleChildLifecycle({ ...where, phase: "queued", agent: d.agent, content: d.content, waitingFor: d.waiting_for, reason: d.reason });
            break;
          case "child_done":
            handleChildLifecycle({ ...where, phase: "done", status: d.status, error: d.error, result: d.content });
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

  /** Why a subagent is held back: the core's reason in the page's words, or as it came. */
  function saWaitReason(reason) {
    const known = [[/^depends_on\b/, "depends"], [/^overlapping target_files\b/, "files"], [/\bagency\.max_parallel\b/, "slot"]].find(([re]) => re.test(reason));
    return known ? i18n("subagents.wait." + known[1]) : reason;
  }

  /** "2 running · 5 done · 1 unfinished · 1 failed", the parts there are. */
  function subagentsSummary(list) {
    const count = { running: 0, waiting: 0, done: 0, incomplete: 0, stopped: 0, error: 0 };
    (list || subagents).forEach((s) => {
      if (s.status === "error") count.error++;
      else if (s.status === "incomplete") count.incomplete++;
      else if (s.status === "stopped") count.stopped++;
      else if (s.status === "done") count.done++;
      else if (s.status === "waiting") count.waiting++;
      else count.running++;
    });
    const parts = [];
    if (count.running) parts.push(i18n("subagents.running", { n: count.running }));
    if (count.waiting) parts.push(i18n("subagents.waiting", { n: count.waiting }));
    if (count.done) parts.push(i18n("subagents.done", { n: count.done }));
    if (count.incomplete) parts.push(i18n("subagents.unfinished", { n: count.incomplete }));
    if (count.stopped) parts.push(i18nCount("subagents.stopped", count.stopped));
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
    if (outcome === "stopped") return { status: "stopped", error: "" };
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
    memory: "#2dd4bf", // teal
    rules: "#34d399", // an older core's project_doc and memory
    skills: "#fbbf24", // orange
    agents: "#f97316", // deep orange
    files: "#818cf8", // indigo
    commands: "#c4b5a0", // sand
    web: "#22d3ee", // cyan
    summary: "#fda4af", // light pink
    messages: "#f472b6", // pink
    conversation: "#f472b6", // an older core's whole history
    other: "#888888", // grey
    completion: "#60a5fa", // blue
    reserved: "#4a4a4a", // dark grey
  };

  /** The parts the catalogue names; all others are one row, Other: a later core's
   * label is in one language only. */
  const CTX_PARTS = ["system", "tools", "project_doc", "memory", "rules", "skills", "agents", "files", "commands", "web",
    "summary", "messages", "conversation"];

  /**
   * What the prompt is made of, adding up to its size exactly. The core counts
   * the parts by their bytes and the provider counts tokens, so once there is a
   * measurement the parts are shares of it.
   * @returns {{ key: string, label: string, tokens: number }[]}
   */
  function contextParts() {
    const used = ctxState.prompt;
    const parts = (Array.isArray(ctxState.breakdown) ? ctxState.breakdown : []).filter((c) => c.tokens > 0);
    if (used <= 0) return [];
    if (!parts.length) return [{ key: "whole", label: i18n("ctx.row.prompt"), tokens: used }];
    const sum = parts.reduce((n, c) => n + c.tokens, 0);
    let seen = 0;
    let given = 0;
    /** @type {Map<string, { key: string, label: string, tokens: number }>} */
    const rows = new Map();
    for (const c of parts) {
      seen += c.tokens;
      const upTo = Math.round((seen / sum) * used);
      const tokens = upTo - given;
      given = upTo;
      const key = CTX_PARTS.includes(c.key) ? c.key : "other";
      const row = rows.get(key);
      if (row) row.tokens += tokens;
      else rows.set(key, { key, label: i18n("ctx.part." + key), tokens });
    }
    return [...rows.values()];
  }

  /** Rows for the context popover: the prompt's parts and the last answer. */
  function contextRowsData() {
    const rows = contextParts();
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
      contextRingFill.style.setProperty("--ctx-pct", String(ctxState.limitKnown ? pct : 0));
    }
    if (ctxPct) {
      ctxPct.textContent = used > 0 && ctxState.limitKnown ? i18n("ctx.pct_full", { n: pct }) : "—";
    }
    if (ctxSummary) {
      const est = ctxState.estimated ? "~" : "";
      ctxSummary.textContent = !ctxState.limitKnown
        ? used > 0 ? est + formatTok(used) : ""
        : used > 0
          ? i18n("ctx.used_of", { used: est + formatTok(used), limit: formatTok(limit) })
          : i18n("ctx.up_to", { limit: formatTok(limit) });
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
        const cell = (cls, text) => {
          const span = document.createElement("span");
          span.className = cls;
          span.textContent = text;
          row.appendChild(span);
          return span;
        };
        // The colour goes on through the CSSOM, never a style attribute in the
        // markup: both hosts serve this page under a CSP without
        // 'unsafe-inline', which drops one and left every swatch unpainted.
        cell("ctx-swatch", "").style.background = CTX_COLORS[item.key] || "#888888";
        cell("ctx-row-label", item.label);
        cell("ctx-row-val", formatTok(item.tokens));
        ctxRows.appendChild(row);
      });
    }
    composerMenus?.redraw();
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
    // By the attribute: no rule of the sheet hides a pill by a class.
    if (imagePreviewPrevBtn) imagePreviewPrevBtn.hidden = total <= 1;
    if (imagePreviewNextBtn) imagePreviewNextBtn.hidden = total <= 1;
    // A picture the runtime keeps is no file to open in an editor.
    if (imagePreviewOpenBtn) imagePreviewOpenBtn.hidden = !item.path;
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

  // Escape is the open picture's alone: it neither stops a turn nor closes what is
  // behind it. The arrows go from one picture to the next.
  document.addEventListener("keydown", (e) => {
    if (!imagePreview || imagePreview.classList.contains("hidden") || !imagePreviewState.items.length) return;
    if (e.key === "Escape") hideImagePreview();
    else if (e.key === "ArrowLeft" || e.key === "ArrowRight") shiftImagePreview(e.key === "ArrowLeft" ? -1 : 1);
    else if (e.key === "Tab") {
      const buttons = Array.from(imagePreview.querySelectorAll("button")).filter((b) => !b.hidden);
      const at = buttons.indexOf(/** @type {any} */ (document.activeElement));
      buttons[(at + (e.shiftKey ? -1 : 1) + buttons.length) % buttons.length]?.focus();
    } else return;
    e.preventDefault();
    e.stopPropagation();
  }, true);

  // ---- the pictures a call left ----------------------------------------------------
  //
  // A screenshot of the agent's browser stands under its row, small; a press shows
  // it large in the page's own preview. The host reads the file (attachments.get)
  // when the row comes into sight, and says why when it cannot.

  /** The kinds attachments.get answers with; nothing else becomes a picture. */
  const SHOT_TYPES = ["image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"];
  /** Who waits for a picture, by the request. @type {Map<string, HTMLElement>} */
  const shotsAsked = new Map();
  let shotSeq = 0;
  const shotSight = typeof IntersectionObserver === "function"
    ? new IntersectionObserver((seen) => {
        for (const one of seen) if (one.isIntersecting) askShot(/** @type {HTMLElement} */ (one.target));
      }, { rootMargin: "400px" })
    : null;

  /** @param {HTMLElement} block a row of the feed @param {{path?: string, mime?: string}[] | undefined} list */
  function showShots(block, list) {
    const shots = (Array.isArray(list) ? list : []).filter((a) => a?.path && SHOT_TYPES.includes(String(a.mime)));
    if (!shots.length || block.querySelector(".st-shots")) return;
    const host = document.createElement("div");
    host.className = "st-shots";
    for (const a of shots) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "st-shot";
      b.dataset.path = a.path;
      b.disabled = true;
      sayShot(b, i18n("shot.reading"));
      b.addEventListener("click", () => openShot(b));
      host.appendChild(b);
      if (shotSight) shotSight.observe(b);
    }
    block.appendChild(host);
    if (!shotSight) host.querySelectorAll(".st-shot").forEach((b) => askShot(/** @type {HTMLElement} */ (b)));
  }

  function sayShot(b, text) {
    b.textContent = text;
  }

  function askShot(b) {
    shotSight?.unobserve(b);
    if (b.dataset.asked) return;
    b.dataset.asked = "1";
    const requestId = "shot-" + ++shotSeq;
    shotsAsked.set(requestId, b);
    host.postMessage({ type: "readAttachment", requestId, path: b.dataset.path || "" });
  }

  /** @param {{requestId: string, mime?: string, data?: string, error?: string, detail?: string}} msg */
  function shotCame(msg) {
    const b = /** @type {any} */ (shotsAsked.get(msg.requestId));
    shotsAsked.delete(msg.requestId);
    // The chat it was asked for may have been left.
    if (!b || !messagesEl?.contains(b)) return;
    const fails = (why) => {
      b.disabled = true;
      b.classList.add("st-shot-none");
      sayShot(b, why);
    };
    if (msg.error === "missing") return fails(i18n("shot.missing"));
    if (msg.error === "refused") return fails(i18n("shot.refused"));
    if (msg.error || !SHOT_TYPES.includes(String(msg.mime)) || !msg.data) return fails(i18n("shot.failed", { detail: msg.detail || String(msg.mime || "") }));
    const img = document.createElement("img");
    img.alt = i18n("shot.alt");
    img.addEventListener("error", () => fails(i18n("shot.failed", { detail: String(msg.mime) })));
    img.addEventListener("load", followLog);
    img.src = "data:" + msg.mime + ";base64," + msg.data;
    b.textContent = "";
    b.appendChild(img);
    b.disabled = false;
    b.setAttribute("aria-label", i18n("shot.open"));
    b.title = i18n("shot.open");
  }

  /** Large, with the other pictures of the chat beside it. @param {any} b */
  function openShot(b) {
    if (!b.querySelector("img")) return;
    const all = Array.from(messagesEl?.querySelectorAll(".st-shot") || []).filter((x) => x.querySelector("img"));
    const items = all.map((x) => ({ name: String(/** @type {any} */ (x).dataset.path).split("/").pop() || "", path: "", previewUri: /** @type {any} */ (x.querySelector("img")).src }));
    imagePreviewState.items = items;
    imagePreviewState.from = b;
    renderImagePreviewAt(all.indexOf(b));
    imagePreviewCloseBtn?.focus();
  }

  function hideImagePreview() {
    const from = /** @type {any} */ (imagePreviewState).from;
    imagePreview?.classList.add("hidden");
    // Back to the small one it was opened from.
    if (from && messagesEl?.contains(from)) from.focus({ preventScroll: true });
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
      attachments: tb.attachments,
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
    feedRestoring = true;
    try {
      drawSavedParts(m);
    } finally {
      feedRestoring = false;
    }
  }

  /** @param {any} m a "history" row */
  function drawSavedParts(m) {
    resetTurnState();
    feedNewTurn(m.turnId);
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
    // One's own message is always shown; one drawn from the history moves nobody.
    if (opts?.own) logFollows = true;
    followLog();
    return el;
  }

  /* ---- following the end ----------------------------------------------------
   * 02-util keeps the log at its end until the reader is 40px off it. Here any
   * move up of theirs lets go, and a button leads back.
   */
  let feedTop = 0;
  /** The end was let go of only while something in the log is being pressed. */
  let feedResume = false;

  // What comes in would move the pressed button from under the pointer, and the
  // click would be lost.
  messagesEl?.addEventListener("pointerdown", (e) => {
    if (!logFollows || !e.target?.closest?.("button, a")) return;
    feedResume = true;
    logFollows = false;
  });
  function feedPressOver() {
    if (!feedResume) return;
    feedResume = false;
    logFollows = true;
    followLog();
    feedLatest();
  }
  for (const type of ["pointerup", "pointercancel"]) {
    document.addEventListener(type, () => setTimeout(feedPressOver, 0), true);
  }
  // A release that will not be heard: the window was left, or the pointer
  // taken away.
  window.addEventListener("blur", feedPressLost);
  messagesEl?.addEventListener("lostpointercapture", () => setTimeout(feedPressLost, 0));
  function feedPressLost() {
    feedPressOver();
    feedPressed = null;
    feedRelease();
  }

  const feedSlot = document.createElement("div");
  feedSlot.className = "st-latest-slot";
  const feedLatestEl = document.createElement("button");
  feedLatestEl.type = "button";
  feedLatestEl.className = "st-latest";
  feedLatestEl.textContent = i18n("feed.latest");
  // The language is settled after this is built: the markup pass words it.
  feedLatestEl.setAttribute("data-i18n", "feed.latest");
  feedLatestEl.hidden = true;
  feedSlot.appendChild(feedLatestEl);
  (messagesEl?.parentElement || document.body)?.insertBefore(feedSlot, messagesEl?.parentElement ? messagesEl.nextSibling : null);

  function feedLatest() {
    feedLatestEl.hidden = logFollows;
    if (logFollows && feedLater.size) {
      feedRelease();
      followLog();
    }
  }

  feedLatestEl.addEventListener("click", () => {
    logFollows = true;
    followLog();
    feedLatest();
    inputEl?.focus({ preventScroll: true });
  });

  messagesEl?.addEventListener("scroll", () => {
    const top = messagesEl.scrollTop;
    // At the very end after a move up, the log got shorter under the reader.
    if (top < feedTop && messagesEl.scrollHeight - top - messagesEl.clientHeight >= 2) {
      // A reader who moved while pressing has said where they want to be.
      logFollows = false;
      feedResume = false;
    }
    feedTop = top;
    feedLatest();
  });

  // The wheel says so before the scroll does, and the next piece of the answer
  // may come in between.
  messagesEl?.addEventListener("wheel", (e) => {
    if (!(e.deltaY < 0) || messagesEl.scrollHeight <= messagesEl.clientHeight) return;
    // A list or an output inside the log that can still go up takes the wheel.
    for (let el = e.target; el && el !== messagesEl; el = el.parentElement) {
      if (el.scrollTop > 0 && el.scrollHeight > el.clientHeight) return;
    }
    logFollows = false;
    feedResume = false;
    feedLatest();
  }, { passive: true });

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
        const stood = head.getBoundingClientRect().top;
        body.classList.toggle("hidden");
        head.classList.toggle("open");
        feedRowChoice(block, head.classList.contains("open"));
        feedStay(head, stood);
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
        const stood = head.getBoundingClientRect().top;
        if (action === "format") {
          block.dataset.bodyFormat = block.dataset.bodyFormat === "raw" ? "pretty" : "raw";
        } else if (action === "expand") {
          block.dataset.bodyExpanded = block.dataset.bodyExpanded === "1" ? "0" : "1";
        } else if (action === "copy") {
          copyToolBody(block, btn);
          return;
        }
        renderToolBody(block);
        // Longer or shorter now: the reader keeps their place.
        feedStay(head, stood);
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
      }
      const host = messagesHostFor(msg);
      toolArgs.set(id, "");
      const block = document.createElement("div");
      block.className = `tool-block running kind-${kind}` + (msg.scope === "child" ? " child-tool" : "");
      block.dataset.toolId = id;
      // Restored history replays start/complete back to back, so timing it
      // would measure the replay. Only live tools carry a start stamp.
      if (!msg.restored) {
        block.dataset.startedAt = String(Date.now());
        feedFresh(block);
      }
      if (msg.taskId) block.dataset.taskId = msg.taskId;
      block.dataset.tool = msg.toolName || "";
      feedMark(block, id);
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
        feedStart(block, msg);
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
        followLog();
        return;
      }
      buildToolRow(block, msg.toolName, kind !== "write");
      (host || messagesEl).appendChild(block);
      toolBlocks.set(id, block);
      feedStart(block, msg);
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
      // The tool's own time, as the core measured it: from start to end it would
      // count the wait for the person. A command says its own in its result,
      // and its box repeats it.
      const took = (/^(bash|exec|exec\.run)$/i.test(msg.toolName || "") && commandResult(msg.content)?.ms) || msg.durationMs;
      if (took > 0) block.dataset.durationMs = String(took);
      updateToolHead(block, msg.toolName, argsRaw, msg.content || "", false);
      if (block.dataset.startedAt) feedFresh(block, "st-done");
      if (head && folds) head.classList.remove("open");

      if (body && msg.content && folds) {
        // The whole result, not a slice of it. It used to be cut at 8000
        // characters with an ellipsis and no way back to the rest; the
        // body now folds instead, and unfolds on request. What the command
        // printed was whole while it ran; from here it is one more result.
        delete block.dataset.bodyExpanded;
        setToolBodyContent(block, msg.content);
        body.classList.add("hidden");
        // Its reason is in sight from the start; what the person chose holds.
        const chosen = block.dataset.opened ?? feedChoices.get("row|" + feedKey(block));
        // Refused too: the reason is what the person needs.
        const open = chosen === undefined ? ["failed", "skipped"].includes(toolCallOutcome(msg.content, msg.toolName)) && !refusedByPerson(msg.content) : chosen === "1" || chosen === true;
        if (chosen !== undefined) block.dataset.opened = open ? "1" : "0";
        if (open) {
          body.classList.remove("hidden");
          head?.classList.add("open");
        }
      }

      showShots(block, msg.attachments);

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
      if (msg.scope !== "child") feedCount(block, msg.toolName, argsRaw, msg.target, msg.content || "");
      feedKeep(block);
      syncToolDiffStats();
      toolArgs.delete(id);
      if (msg.scope !== "child") commitPreToolText();
      if (busy) {
        setChromeHint("", false);
      }
    }
    followLog();
  }

  /** A row drawn now, or just ended: it may move once. */
  function feedFresh(row, how = "st-new") {
    row.classList.add(how);
    setTimeout(() => row.classList.remove(how), 400);
  }

  /** A new row takes its place in the feed, with the subagents already known to be its own. */
  function feedStart(block, msg) {
    if (msg.scope !== "child") feedAdd(block);
    for (const node of subagentByTask.values()) {
      const task = msg.scope === "child" ? msg.taskId : "";
      const mine = node.parentToolCallId === msg.toolCallId && (node.parentTaskId || "") === (task || "");
      if (mine && (!node.turn || node.turn === block.dataset.turn)) feedHelper(node);
    }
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
   * @type {{show: (view: string) => void, shown: (view: string) => boolean, chatKey: (target: any) => boolean, agents: (n: number, running: boolean) => void} | null}
   * chatKey: whether a key pressed on `target` may be the chat's own, which has
   * no field of its own for it: the review list's (05a), the question's (05b)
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
  /**
   * Set by a host that draws the composer's menus itself (the web client): the
   * buttons then open its menus, over the same state and the setters below.
   * redraw is called whenever that state changed.
   * @type {{ open(which: "model" | "mode" | "access" | "context" | "cost", why?: string): void, redraw(): void, close(): void } | null}
   */
  let composerMenus = null;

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
          `<span class="mi mode-icon mode-${escapeAttr(m.id)}">${orchIconMarkup(m.icon, { size: "sm" })}</span>${escapeAttr(i18n("mode.name." + m.id))}`;
        modeMenu.appendChild(btn);
      });
    });
  }

  function syncModeUi() {
    const m = currentMode();
    if (modeLabel) {
      modeLabel.textContent = i18n("mode.name." + m.id);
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
    composerMenus?.redraw();
  }

  /** @param {string} id */
  function chooseMode(id) {
    if (!MODES.some((m) => m.id === id)) return;
    modeId = id;
    syncModeUi();
    host.setState({ ...(host.getState() || {}), modeId });
  }

  /** The person picked a level, the one that is there already or another. @param {string} id */
  function chooseAccess(id) {
    if (!accessModes().some((m) => m.id === id)) return;
    accessId = id;
    if (fieldHost) fieldHost.picked(id);
    else {
      accessLast = id;
      keepChatLevel(id);
    }
    syncAccessUi();
    // What waits to be sent goes out with no more than this.
    postFromChat({ type: "accessChanged", ...accessFlags() });
    // Mid-turn, the turn's edits stop waiting. With no turn running they are
    // what was left for review before.
    if (busy) maybeAutoApplyPending();
  }

  /** @param {string} id */
  function chooseEffort(id) {
    if (!EFFORTS.some((e) => e.id === id)) return;
    effortId = id;
    syncEffortUi();
  }

  /**
   * Each step of the browser needs the ones before it, and none of them
   * survives the browser being off.
   * @param {"browser" | "drive" | "eval"} step
   */
  function toggleBrowserStep(step) {
    if (step === "browser") {
      browserOn = !browserOn;
      if (!browserOn) {
        browserDriveOn = false;
        browserEvalOn = false;
      }
    } else if (step === "drive") {
      browserDriveOn = !browserDriveOn;
      if (browserDriveOn) browserOn = true;
      else browserEvalOn = false;
    } else {
      browserEvalOn = !browserEvalOn;
      if (browserEvalOn) {
        browserOn = true;
        browserDriveOn = true;
      }
    }
    syncAccessUi();
    postFromChat({ type: "accessChanged", ...accessFlags() });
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
    // The chat's own effort; a core before v29 has none for a chat.
    if (coreLevels) {
      const caption = document.createElement("div");
      caption.className = "menu-section";
      caption.textContent = i18n("reasoning.head");
      effortMenu.appendChild(caption);
      const row = (providerModelsCatalog?.providers || []).flatMap((p) => p.models || []).find((m) => m.id === currentModel);
      const at = REASONING_BETWEEN[chatOwn.reasoning] || chatOwn.reasoning;
      for (const [id, key] of REASONING) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item" + (id === at ? " selected" : "");
        btn.dataset.reasoning = id;
        btn.disabled = row?.reasoning === false;
        btn.textContent = i18n(key);
        if (!id) btn.title = i18n("reasoning.project_hint");
        effortMenu.appendChild(btn);
      }
    }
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
    composerMenus?.redraw();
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

  /**
   * Whether the field's button is Stop: while a turn or a command's run goes on
   * over an empty composer. With something typed it sends, and the host hands
   * the message to the running turn (or queues it for the next one) instead of
   * the work being thrown away.
   */
  function composerStops() {
    return (busy || Boolean(commandRun)) && !composerHasDraft();
  }

  function send() {
    if (composerStops()) {
      // Enter pressed twice sends once, and stops nothing.
      if (Date.now() - sendFacedAt < ASK_HOLD_MS) return;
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
      postFromChat({ type: "slashCommand", cmd, arg, access: accessLevel() });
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
      ...accessFlags(),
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
    postFromChat(payload);
    // Told, and read: the feed goes on from here.
    accessRenamed = false;
    if (busy) updateBusyUi();
  }

  function autoGrow() {
    if (!inputEl) {
      return;
    }
    inputEl.style.height = "auto";
    inputEl.style.height = Math.min(140, Math.max(44, inputEl.scrollHeight)) + "px";
  }

  /** Stand an open menu at its button, and inside the panel however narrow it is.
   *  @param {HTMLElement | null} menu @param {HTMLElement | null} btn */
  function placeMenu(menu, btn) {
    if (!menu || !btn || !composerWrap) {
      return;
    }
    const edge = 12;
    const wrapRect = composerWrap.getBoundingClientRect();
    menu.style.right = "auto";
    // Measured at the left edge: further right it is squeezed by what is left there.
    menu.style.left = edge + "px";
    const room = wrapRect.width - edge - menu.getBoundingClientRect().width;
    const at = btn.getBoundingClientRect().left - wrapRect.left;
    menu.style.left = Math.max(edge, Math.min(at, room)) + "px";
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
    // The project's model is changed by a line of its own, never by a pick.
    if (coreLevels && chatOwn.model && !q) {
      for (const [act, key] of [["project", "mp.for_project"], ["follow", "mp.follow_project"]]) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "menu-item";
        btn.setAttribute("data-model-action", act);
        btn.textContent = i18n(key);
        modelMenuList.appendChild(btn);
      }
    }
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

  contextBtn?.addEventListener("mouseenter", () => composerMenus || showContextPopover(true));
  contextBtn?.addEventListener("mouseleave", () => {
    window.setTimeout(() => {
      if (!contextPopover?.matches(":hover")) showContextPopover(false);
    }, 120);
  });
  contextPopover?.addEventListener("mouseenter", () => showContextPopover(true));
  contextPopover?.addEventListener("mouseleave", () => showContextPopover(false));
  contextBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("context");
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
  costBtn?.addEventListener("mouseenter", () => composerMenus || showCostPopover(true));
  costBtn?.addEventListener("mouseleave", () => {
    if (composerMenus) return;
    window.setTimeout(() => {
      if (!costPopover?.matches(":hover")) showCostPopover(false);
    }, 120);
  });
  costPopover?.addEventListener("mouseenter", () => composerMenus || showCostPopover(true));
  costPopover?.addEventListener("mouseleave", () => composerMenus || showCostPopover(false));
  costBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("cost");
    showCostPopover(!costPopoverOpen);
  });

  // One button is Send and Stop by turns, at one place. A press is for what it
  // said when it went down, if it had said it long enough to be read: a turn
  // that ends under the finger must not send the draft.
  const sendFace = () => ({ stops: composerStops(), heard: Date.now() - sendFacedAt >= ASK_HOLD_MS });
  /** @type {null | {stops: boolean, heard: boolean}} */
  let sendPress = null;
  sendBtn?.addEventListener("pointerdown", () => (sendPress = sendFace()));
  sendBtn?.addEventListener("click", (ev) => {
    const press = (ev.detail && sendPress) || sendFace();
    sendPress = null;
    if (press.heard && press.stops === composerStops()) send();
  });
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
      // The Enter was for the question that has just left (giveWordsBack).
      if (Date.now() - wordsCameAt < ASK_HOLD_MS) return;
      send();
    }
    if (e.key === "Escape") {
      closeMenus();
    }
  });
  inputEl?.addEventListener("input", () => {
    autoGrow();
    onInputPalette();
    // The button is Stop over an empty composer and Send over a draft. Who
    // turned it by typing knows what it says.
    const faced = sendFacedAt;
    updateBusyUi();
    if (sendFacedAt !== faced) sendFacedAt = 0;
  });

  modeBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("mode");
    const open = !modeMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      modeMenu?.classList.add("open");
      modeBtn.classList.add("open");
    }
  });

  accessBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("access");
    const open = !accessMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      accessMenu?.classList.add("open");
      placeMenu(accessMenu, accessBtn);
      accessBtn.classList.add("open");
    }
  });

  accessMenu?.addEventListener("click", (e) => {
    e.stopPropagation();
    const target = /** @type {HTMLElement} */ (e.target);
    if (target.closest("#browser-toggle")) return toggleBrowserStep("browser");
    if (target.closest("#browser-drive-toggle")) return toggleBrowserStep("drive");
    if (target.closest("#browser-eval-toggle")) return toggleBrowserStep("eval");
    const heldRow = /** @type {HTMLElement | null} */ (target.closest(".access-held-row"));
    if (heldRow) {
      const sessionId = heldRow.dataset.session || "";
      const act = target.closest(".access-held-stop") ? "cancelTurn" : target.closest(".access-held-go") ? "openSession" : "";
      if (!act) return;
      closeMenus();
      host.postMessage({ type: act, sessionId });
      return;
    }
    const item = /** @type {HTMLElement | null} */ (e.target.closest("[data-access]"));
    if (!item || !accessMenu.contains(item)) {
      return;
    }
    const id = item.getAttribute("data-access");
    if (id) {
      chooseAccess(id);
      // It stays open to say what the running turn still has.
      if (!heldTurns().length) closeMenus();
    }
  });

  effortBtn?.addEventListener("click", (e) => {
    e.stopPropagation();
    const open = !effortMenu?.classList.contains("open");
    closeMenus();
    if (open) {
      effortMenu?.classList.add("open");
      placeMenu(effortMenu, effortBtn);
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
    chooseMode(id);
    closeMenus();
  });

  effortMenu?.addEventListener("click", (e) => {
    const reasons = e.target.closest("[data-reasoning]");
    if (reasons && effortMenu.contains(reasons)) {
      postFromChat({ type: "setReasoning", effort: reasons.getAttribute("data-reasoning") || "" });
      closeMenus();
      return;
    }
    const effortItem = /** @type {HTMLElement | null} */ (e.target.closest("[data-effort]"));
    if (effortItem && effortMenu.contains(effortItem)) {
      const id = effortItem.getAttribute("data-effort");
      if (id) {
        chooseEffort(id);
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
    if (currentModel || modelUnread) return true;
    if (modeId !== "orchestra") return false;
    const roles = (orchestraRolesInfo && orchestraRolesInfo.roles) || [];
    const planner = roles.find((r) => r.key === "planner");
    return Boolean(planner && orchRoleModels(planner).length);
  }

  /** Open the model menu on the providers' models, titled with why. @param {string} [why] */
  function openModelPicker(why) {
    if (composerMenus) return composerMenus.open("model", why);
    closeMenus();
    if (modelMenuTitle) {
      modelMenuTitle.hidden = !why;
      modelMenuTitle.textContent = why || i18n("model.menu_title");
    }
    if (modelMenuSearch) modelMenuSearch.style.display = "";
    modelMenuFilter = "";
    if (modelMenuSearch) modelMenuSearch.value = "";
    modelMenu?.classList.add("open");
    placeMenu(modelMenu, modelPill);
    modelPill?.classList.add("open");
    host.postMessage({ type: "listProviderModels" });
    setTimeout(() => modelMenuSearch?.focus(), 30);
  }

  modelPill?.addEventListener("click", (e) => {
    e.stopPropagation();
    if (composerMenus) return composerMenus.open("model");
    const open = !modelMenu?.classList.contains("open");
    closeMenus();
    if (open && modeId === "orchestra") {
      renderOrchestraRolesMenu();
      modelMenu?.classList.add("open");
      placeMenu(modelMenu, modelPill);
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
    const act = item.getAttribute("data-model-action");
    if (act === "project" || act === "follow") {
      closeMenus();
      postFromChat(act === "follow" ? { type: "setModel", model: "", provider: "" } : { type: "setModel", model: currentModel, provider: chatOwn.provider, project: true });
      return;
    }
    const model = item.getAttribute("data-model");
    const provider = item.getAttribute("data-provider") || undefined;
    if (model) {
      closeMenus();
      postFromChat({ type: "setModel", model, provider });
    }
  });

  paletteMenu?.addEventListener("click", (e) => e.stopPropagation());
  document.addEventListener("click", () => closeMenus());
  modeMenu?.addEventListener("click", (e) => e.stopPropagation());
  effortMenu?.addEventListener("click", (e) => e.stopPropagation());
  sessionMenu?.addEventListener("click", (e) => e.stopPropagation());
  modelMenu?.addEventListener("click", (e) => e.stopPropagation());
  // The web page hears only itself here (onRendererMessage, its prelude); in
  // the editor the host's messages come from another window.
  const hear = typeof onRendererMessage === "function" ? onRendererMessage : (fn) => window.addEventListener("message", fn);
  hear((event) => {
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
        noteAccessRenamed();
        break;
      case "turnInFlight":
        // Webview was rebuilt (e.g. returning from Settings) while the agent
        // turn is still running — re-arm the busy UI before the replayed
        // projection arrives.
        setBusy(true);
        break;
      case "header":
        if (typeof msg.levels === "boolean") setCoreLevels(msg.levels);
        setActiveSession(msg.sessionId || activeSessionId);
        if (msg.newAccess) showChatLevel(msg.newAccess);
        if (typeof msg.ownModel === "boolean") {
          chatOwn = { model: msg.ownModel, provider: msg.provider || "", reasoning: msg.reasoning || "" };
          initEffortMenu();
          syncEffortUi();
        }
        updateActiveTabTitle(msg.title || i18n("chrome.new_chat"));
        // A header that names no model at all (a new chat) keeps the chip;
        // one that names an empty model means none is chosen.
        setModelLabel(msg.model || "", Object.prototype.hasOwnProperty.call(msg, "model"), msg.unread);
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
        if (modelMenu?.classList.contains("open")) placeMenu(modelMenu, modelPill);
        break;
      case "orchestraRoles": {
        orchestraRolesInfo = {
          roles: Array.isArray(msg.roles) ? msg.roles : [],
          defaultTier: msg.defaultTier || "",
          error: msg.error || "",
        };
        composerMenus?.redraw();
        if (modeId === "orchestra") {
          renderOrchestraPill();
          if (modelMenu?.classList.contains("open")) {
            renderOrchestraRolesMenu();
            placeMenu(modelMenu, modelPill);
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
          refused: Array.isArray(payload.refused) ? payload.refused.map(String) : [],
        };
        diffReviewCursor = 0;
        renderPendingBar();
        void syncToolDiffPreviews();
        // A bar that comes back with its chat stages nothing new: what was left
        // for review then is not accepted on its own now.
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
        feedReword();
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
        if (autoApprovesPermission(req, msg.elsewhere ? chatLevelOf(msg.sessionId) : accessLevel())) {
          host.postMessage({ type: "permissionReply", approved: true, always: false, askId: msg.askId });
          break;
        }
        // Another chat's question is asked there; here it is only answered for the person.
        if (!msg.elsewhere) showPermissionOverlay(req, msg.askId);
        break;
      }
      case "questionAsk":
        showQuestionOverlay(Array.isArray(msg.questions) ? msg.questions : [], msg.askId, msg.kind, msg.asker, msg.sessionId);
        break;
      case "asksDropped":
        dropAsks(msg.askIds);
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
        feedLater.clear();
        feedRows.clear();
        feedNewTurn();
        feedLatest();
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
        noteAccessRenamed();
        break;
      case "attachmentData":
        shotCame(msg);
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
        // What is drawn below is this chat's, though its header may follow.
        if (msg.sessionId) setActiveSession(msg.sessionId);
        const renderOne = (m) => {
          if (m.role === "user") {
            appendMsg("user", m.text || "", {
              uiIndex: typeof m.uiIndex === "number" ? m.uiIndex : undefined,
              files: Array.isArray(m.files) ? m.files : undefined,
            });
          } else if (m.role === "system") {
            // A line a client kept in the chat: what a command answered, why
            // something did not go. Only the second is a failure.
            appendMsg(m.systemKind === "error" ? "error" : "system", noticeWords(m.text || ""));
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
            // What the reader has in front of them stays there, the button's
            // own room included: the browser's anchoring does not hold at the
            // very top.
            const first = moreBtn.nextSibling;
            const stood = first?.getBoundingClientRect?.().top;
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
              if (first) feedStay(first, stood);
            }
            void syncToolDiffPreviews();
          });
          messagesEl?.appendChild(moreBtn);
          shown.forEach(renderOne);
        } else {
          list.forEach(renderOne);
        }
        noteAccessRenamed();
        void syncToolDiffPreviews();
        giveBegunWords();
        break;
      }
      case "queueUpdate":
        sendQueue = Array.isArray(msg.items) ? msg.items : [];
        renderSendQueue();
        break;
      case "turnAccess":
        runningTurns = Array.isArray(msg.turns) ? msg.turns : [];
        syncAccessUi();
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
      case "turnNamed":
        feedNewTurn(msg.turnId);
        break;
      case "userEcho": {
        feedNewTurn();
        saTurnGoal = String(msg.text || "");
        const el = appendMsg("user", msg.text, {
          uiIndex: typeof msg.uiIndex === "number" ? msg.uiIndex : undefined,
          files: Array.isArray(msg.files) ? msg.files : undefined,
          own: true,
        });
        feedLatest();
        if (el && msg.echoId) {
          echoedMessages.set(msg.echoId, el);
        }
        break;
      }
      case "trusted":
        // Given anywhere, it is not asked for again in the feed.
        if (msg.yes === true) messagesEl?.querySelectorAll(".notice-act").forEach((n) => n.remove());
        break;
      case "echoGone": {
        // The core took no such message: the host keeps its words.
        echoedMessages.get(msg.echoId)?.remove();
        echoedMessages.delete(msg.echoId);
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
          if (typeof u.context_tokens === "number") {
            ctxState.limitKnown = u.context_tokens > 0;
            if (ctxState.limitKnown) ctxState.limit = u.context_tokens;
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
          ctxState.limitKnown = info.limitKnown !== false;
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
      case "commandRun":
        // What it has shown of its stages comes after it, anew.
        commandRun = msg.run || null;
        setWorkflow("", false);
        updateBusyUi();
        break;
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
  setUiLang("");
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
})();
