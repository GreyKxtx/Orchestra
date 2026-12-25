/* AUTO-GENERATED — do not edit. Sources: media/i18n.js + media/icons.js + media/settings-src/*.js  →  npm run bundle:webview */
//@ts-check
/* Generated from media/settings-src — edit fragments there, then: npm run bundle:webview */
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
  const vscode = acquireVsCodeApi();

  /** @type {string} */
  let workspaceRoot = ".";
  /** @type {any[]} */
  let agents = [];
  /** @type {string[]} */
  let agentAvailableTools = [];
  /** @type {any[]} */
  let mcpServers = [];
  /** @type {any[]} */
  let skills = [];
  /** @type {number} */
  let graphUIPort = 6061;
  /** @type {any[]} */
  let providers = [];
  /** @type {string} */
  let selectedProviderKey = "";
  /** @type {string} */
  let selectedModelId = "";
  /** The person has picked a model that is not saved yet. */
  let modelPicked = false;
  /** @type {string} */
  let activeProviderKey = "";
  /** @type {string} */
  let activeModelId = "";
  /** @type {string} */
  let modelSearchFilter = "";
  /** @type {any} */
  let orchestraConfig = null;
  /** @type {string} */
  let orchSharedProvider = "";
  /** @type {string | null} */
  let orchModalRoleKey = null;
  /** @type {string[]} */
  let orchModalSelection = [];
  /** @type {string} */
  let orchModalSearch = "";
  /** Minimum model context window in tokens; zero disables filtering. */
  let orchModalMinContext = 0;
  /** @type {boolean} */
  let apiKeyVisible = false;
  /** @type {{ version?: number, entries?: any[] }} */
  let mcpCatalog = { version: 1, entries: [] };
  /** @type {"browse" | "installed"} */
  let mcpTab = "browse";
  /** @type {string[]} */
  let mcpDraftTools = [];
  /** @type {boolean} */
  let mcpConfigureOpen = false;
  /** @type {boolean} */
  let mcpIsNewCustom = false;
  /** @type {boolean} */
  let mcpToolsLoading = false;
  /** The server whose tools were asked for last, by the name its answer has. */
  let mcpToolsAsked = "";
  /** The allow-list the form was filled from, and whether the switches are all the server's tools. @type {string[]} */
  let mcpToolsSaved = [];
  let mcpToolsKnown = false;
  /** @type {string} */
  let mcpCatalogFilter = "";
  /** @type {string} */
  let mcpCatalogCategory = "All";
  /** @type {string} */
  let mcpCatalogNextCursor = "";
  /** @type {string} */
  let mcpCatalogSource = "local";
  /** @type {string} */
  let mcpCatalogError = "";
  /** @type {boolean} */
  let mcpCatalogBusy = false;
  /** @type {boolean} */
  let mcpCatalogPrefetching = false;
  /** @type {number | null} */
  let mcpSearchTimer = null;
  /** @type {number} */
  let mcpCatalogPage = 0;
  const MCP_PAGE_SIZE = 20;

  const CATEGORY_ORDER = ["Local", "Cloud", "Gateway", "Other", "Named"];
  const MCP_CAT_ORDER = ["All", "Installable", "Featured", "Remote"];

  // What went wrong is a toast in the bottom-right corner, with the whole
  // message, until it times out or is closed. It was a strip over the page,
  // and the host clears a note by sending an empty one: the strip turned that
  // into the bare word "error", and kept it there for good.
  const TOAST_MS = 9000;
  const TOAST_MAX = 4;

  function toastHost() {
    let host = document.getElementById("toasts");
    if (!host) {
      host = document.createElement("div");
      host.id = "toasts";
      host.className = "toasts";
      host.setAttribute("role", "status");
      host.setAttribute("aria-live", "polite");
      document.body.appendChild(host);
    }
    return host;
  }

  /**
   * @param {string} text the message; empty does nothing (a host "clearing")
   * @param {"error" | "ok" | "info"=} kind
   */
  function toast(text, kind) {
    const msg = String(text || "").trim();
    if (!msg) return;
    const host = toastHost();
    // The same message twice in a row is one toast, shown again.
    for (const t of Array.from(host.children)) {
      if (t.getAttribute("data-msg") === msg) t.remove();
    }
    while (host.children.length >= TOAST_MAX) host.firstElementChild?.remove();
    const t = document.createElement("div");
    t.className = "toast toast-" + (kind || "error");
    t.setAttribute("data-msg", msg);
    const title = document.createElement("div");
    title.className = "toast-title";
    title.textContent = i18n(kind === "ok" ? "set.toast.ok" : kind === "info" ? "set.toast.info" : "set.toast.error");
    const body = document.createElement("div");
    body.className = "toast-body";
    body.textContent = msg;
    const close = document.createElement("button");
    close.type = "button";
    close.className = "toast-close";
    close.setAttribute("aria-label", i18n("set.toast.close"));
    close.textContent = "×";
    close.addEventListener("click", () => t.remove());
    t.append(title, body, close);
    host.appendChild(t);
    let timer = setTimeout(() => t.remove(), TOAST_MS);
    // Reading it holds it: the pointer over a toast stops its clock.
    t.addEventListener("mouseenter", () => clearTimeout(timer));
    t.addEventListener("mouseleave", () => {
      timer = setTimeout(() => t.remove(), TOAST_MS / 2);
    });
  }

  /** An error the page or its host reports. Empty is a no-op: toasts leave on their own. */
  function showError(text) {
    toast(text, "error");
  }

  function el(id) {
    return document.getElementById(id);
  }

  /** @returns {HTMLInputElement | null} */
  function input(id) {
    return /** @type {HTMLInputElement | null} */ (el(id));
  }

  /** @returns {HTMLTextAreaElement | null} */
  function area(id) {
    return /** @type {HTMLTextAreaElement | null} */ (el(id));
  }

  function navigateToSection(section) {
    if (!section) return;
    document.querySelectorAll(".nav-item").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-section") === section);
    });
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    el("sec-" + section)?.classList.add("active");
  }

  document.querySelectorAll(".nav-item").forEach((btn) => {
    btn.addEventListener("click", () => {
      const section = btn.getAttribute("data-section");
      if (!section) return;
      document.querySelectorAll(".nav-item").forEach((b) => b.classList.remove("active"));
      document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
      btn.classList.add("active");
      el("sec-" + section)?.classList.add("active");
      btn.scrollIntoView({ inline: "nearest", block: "nearest", behavior: "smooth" });
    });
  });

  el("backChat")?.addEventListener("click", () => {
    vscode.postMessage({ type: "backToChat" });
  });

  if (typeof window !== "undefined" && window.__ORCH_MCP_CATALOG) {
    mcpCatalog = window.__ORCH_MCP_CATALOG;
  }

  // ---- language -----------------------------------------------------------
  //
  // This panel is its own document, so it reads the choice itself rather than
  // waiting for a message: the VS Code host stamps window.__ORCH_LANG into the
  // webview's head (from the `orchestra.language` setting), and on the web
  // ui/web/theme-boot.js stamps it from the saved settings. Empty means
  // "follow the environment", which pickLang() reads off navigator.language.

  /** What the picker shows when no language is forced. */
  const UI_LANG_AUTO = "";

  function savedUiLangSetting() {
    const raw = typeof window !== "undefined" ? window.__ORCH_LANG : "";
    return typeof raw === "string" ? raw : "";
  }

  function renderUiLanguageSelect() {
    const sel = /** @type {HTMLSelectElement | null} */ (el("uiLanguage"));
    if (!sel) return;
    const current = savedUiLangSetting();
    sel.innerHTML = "";
    const auto = document.createElement("option");
    auto.value = UI_LANG_AUTO;
    auto.textContent = i18n("set.lang.auto");
    sel.appendChild(auto);
    for (const lang of UI_LANGUAGES) {
      const opt = document.createElement("option");
      opt.value = lang.id;
      // A language names itself in its own language — a reader looking for
      // "Русский" should not have to find it under "Russian".
      opt.textContent = lang.label;
      sel.appendChild(opt);
    }
    sel.value = current;
  }

  /** Re-read the language and repaint everything already on screen. */
  function applyUiLanguage() {
    setUiLang(savedUiLangSetting());
    applyStaticI18n();
    renderUiLanguageSelect();
  }

  el("uiLanguage")?.addEventListener("change", () => {
    const sel = /** @type {HTMLSelectElement | null} */ (el("uiLanguage"));
    const lang = sel ? sel.value : "";
    if (typeof window !== "undefined") {
      window.__ORCH_LANG = lang;
    }
    // The host persists it — a VS Code setting, or on the web the window's
    // saved settings — and tells the chat window, which is another document.
    vscode.postMessage({ type: "setLanguage", lang });
    applyUiLanguage();
    repaintTranslatedPanels();
  });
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
  const MAX_ORCH_MODELS = 3;

  const ORCH_SLOT_LABEL_KEYS = ["set.orch.slot.primary", "set.orch.slot.fallback2", "set.orch.slot.fallback3"];

  /** @type {HTMLElement | null} */
  let openProvDropdown = null;

  function closeProvDropdowns() {
    if (openProvDropdown) {
      openProvDropdown.classList.remove("open");
      openProvDropdown = null;
    }
  }

  document.addEventListener("click", closeProvDropdowns);
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeProvDropdowns();
  });

  /** @param {number | undefined} n */
  function formatContextTokens(n) {
    if (!n || n <= 0) return "";
    if (n >= 1_000_000) {
      const m = n / 1_000_000;
      return (m >= 10 ? Math.round(m) : Math.round(m * 10) / 10) + "M ctx";
    }
    if (n >= 1000) {
      const k = n / 1000;
      return (k >= 100 ? Math.round(k) : Math.round(k * 10) / 10) + "k ctx";
    }
    return n + " ctx";
  }

  /** @param {any} p */
  function providerBadgeMeta(p) {
    if (!p) return { text: "—", className: "disabled" };
    if (p.models_error)
      return { text: i18n("set.badge.error"), className: "error", title: p.models_error };
    if (p.active) return { text: i18n("set.badge.active"), className: "running" };
    if (p.ready && p.model_count > 0) {
      return { text: i18n("set.badge.models_n", { n: p.model_count }), className: "ok" };
    }
    if (p.ready) return { text: i18n("set.badge.ready"), className: "ready" };
    if (p.needs_key && !p.api_key_set)
      return { text: i18n("set.badge.needs_key"), className: "disabled" };
    if (p.custom && !p.api_base)
      return { text: i18n("set.badge.needs_url"), className: "disabled" };
    return { text: "—", className: "disabled" };
  }

  /** @param {string} key @param {string} [extraClass] */
  function makeProviderIconEl(key, extraClass) {
    const span = document.createElement("span");
    span.className = "prov-icon" + (extraClass ? " " + extraClass : "");
    span.innerHTML = providerLogoHtml(key);
    span.title = key || "global";
    span.setAttribute("aria-hidden", "true");
    return span;
  }

  /** @param {HTMLElement} iconEl @param {string} key */
  function setProviderIconEl(iconEl, key) {
    iconEl.innerHTML = providerLogoHtml(key);
    iconEl.title = key || "global";
  }

  /** @param {any} p */
  function appendProviderBadge(parent, p) {
    const meta = providerBadgeMeta(p);
    const badge = document.createElement("span");
    badge.className = "badge " + meta.className;
    badge.textContent = meta.text;
    if (meta.title) badge.title = meta.title;
    parent.appendChild(badge);
  }

  /**
   * Custom provider picker with logos (replaces native select in orchestra).
   * @param {string} value
   * @param {(key: string) => void} onChange
   * @param {{ key: string, label: string }[]} options
   */
  function buildProviderDropdown(value, onChange, options) {
    const root = document.createElement("div");
    root.className = "prov-dropdown";

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "prov-dropdown-btn";

    const btnIcon = makeProviderIconEl(value, "prov-dropdown-icon");
    const btnLabel = document.createElement("span");
    btnLabel.className = "prov-dropdown-label";
    const btnChevron = document.createElement("span");
    btnChevron.className = "prov-dropdown-chevron";
    btnChevron.innerHTML = orchIconMarkup("chevron-down", { size: "sm" });

    btn.appendChild(btnIcon);
    btn.appendChild(btnLabel);
    btn.appendChild(btnChevron);

    const menu = document.createElement("div");
    menu.className = "prov-dropdown-menu";
    menu.setAttribute("role", "listbox");

    /** @param {string} key */
    function labelFor(key) {
      const hit = options.find((o) => o.key === key);
      return hit ? hit.label : key || i18n("set.prov.main_global");
    }

    /** @param {string} key */
    function syncButton(key) {
      setProviderIconEl(btnIcon, key);
      btnLabel.textContent = labelFor(key);
      menu.querySelectorAll(".prov-dropdown-item").forEach((item) => {
        item.classList.toggle("selected", item.getAttribute("data-key") === key);
      });
    }

    options.forEach((o) => {
      const item = document.createElement("button");
      item.type = "button";
      item.className = "prov-dropdown-item" + (o.key === value ? " selected" : "");
      item.setAttribute("data-key", o.key);
      item.setAttribute("role", "option");
      item.appendChild(makeProviderIconEl(o.key, "prov-dropdown-icon"));
      const lab = document.createElement("span");
      lab.className = "prov-dropdown-label";
      lab.textContent = o.label;
      item.appendChild(lab);
      item.addEventListener("click", (e) => {
        e.stopPropagation();
        syncButton(o.key);
        onChange(o.key);
        closeProvDropdowns();
      });
      menu.appendChild(item);
    });

    syncButton(value || "");

    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const wasOpen = root.classList.contains("open");
      closeProvDropdowns();
      if (!wasOpen) {
        root.classList.add("open");
        openProvDropdown = root;
      }
    });

    root.appendChild(btn);
    root.appendChild(menu);
    return root;
  }
  function modelsPayload() {
    return {
      provider: selectedProviderKey || input("provider")?.value || "",
      apiBase: typedBase(),
      apiKey: typedKey(),
      model: selectedModelId || input("model")?.value || "",
      promptFamily: input("promptFamily")?.value || "",
      temperature: input("temperature") ? Number(input("temperature").value) : undefined,
      maxTokens: input("maxTokens") ? Number(input("maxTokens").value) : undefined,
      timeoutS: input("timeoutS") ? Number(input("timeoutS").value) : undefined,
      multimodal: input("multimodal")?.checked,
    };
  }

  /** @param {string} key */
  function findProvider(key) {
    return providers.find((p) => p.key === key);
  }

  function syncHiddenFields() {
    if (input("provider")) input("provider").value = selectedProviderKey;
    if (input("model")) input("model").value = selectedModelId;
  }

  function applyApiKeyVisibility() {
    const field = input("apiKey");
    const btn = el("toggleApiKey");
    if (!field) return;
    field.type = apiKeyVisible ? "text" : "password";
    if (btn) btn.textContent = i18n(apiKeyVisible ? "set.prov.hide" : "set.prov.show");
  }

  /** What populateProviderCreds left in the two fields. */
  let credsShown = { base: "", key: "" };

  function credsTyped() {
    return (input("apiBase")?.value || "") !== credsShown.base || (input("apiKey")?.value || "") !== credsShown.key;
  }

  /** The address to send: the one shown is the core's, and may be the project's word and nobody's here. */
  function typedBase() {
    const base = input("apiBase")?.value || "";
    return base === credsShown.base ? "" : base;
  }

  /** The key to send: the stored one is shown, and the core has it with its address. */
  function typedKey() {
    const key = input("apiKey")?.value || "";
    return key === credsShown.key ? "" : key;
  }

  /** @param {any} p @param {{ force?: boolean }} [opts] */
  function populateProviderCreds(p, opts) {
    if (!p) return;
    const force = Boolean(opts?.force);
    if (!force && credsTyped()) return;
    if (input("apiBase")) {
      const base = p.api_base || "";
      if (force || p.custom || !input("apiBase").value) {
        input("apiBase").value = base;
      }
    }
    if (input("apiKey")) {
      const key = typeof p.api_key === "string" ? p.api_key : "";
      if (force || key) {
        input("apiKey").value = key;
      }
    }
    credsShown = { base: input("apiBase")?.value || "", key: input("apiKey")?.value || "" };
    applyApiKeyVisibility();
  }

  function updateCredBlock() {
    const cred = el("providerCreds");
    const p = findProvider(selectedProviderKey);
    if (!cred || !p) {
      cred?.classList.add("hidden");
      return;
    }
    // One in use at an address of its own needs no key, and still has an address.
    const show = p.custom || p.needs_key || p.named || p.category === "Local" || p.active || p.configured;
    cred.classList.toggle("hidden", !show);
    populateProviderCreds(p);
    const keyHint = el("keyHint");
    if (keyHint) {
      if (p.api_key_set && p.api_key) {
        keyHint.textContent = i18n("set.prov.key.loaded");
      } else if (p.api_key_set) {
        keyHint.textContent = i18n("set.prov.key.saved");
      } else if (p.needs_key) {
        keyHint.textContent = i18n("set.prov.key.required");
      } else {
        keyHint.textContent = i18n("set.prov.key.none");
      }
    }
    const status = el("providerStatus");
    if (status) {
      if (p.active) {
        status.textContent = i18n("set.prov.status.active");
      } else if (p.ready) {
        status.textContent = i18n("set.prov.status.ready");
      } else if (p.needs_key && !p.api_key_set) {
        status.textContent = i18n("set.prov.status.need_key");
      } else if (p.custom && !p.api_base) {
        status.textContent = i18n("set.prov.status.need_base");
      } else {
        status.textContent = i18n("set.prov.status.none");
      }
    }
  }

  function renderProviders() {
    const list = el("providerList");
    if (!list) return;
    list.innerHTML = "";
    if (!providers.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = i18n("set.prov.loading");
      list.appendChild(empty);
      return;
    }

    /** @type {Record<string, any[]>} */
    const groups = {};
    providers.forEach((p) => {
      const cat = p.category || "Other";
      if (!groups[cat]) groups[cat] = [];
      groups[cat].push(p);
    });

    CATEGORY_ORDER.forEach((cat) => {
      const items = groups[cat];
      if (!items || !items.length) return;
      const head = document.createElement("div");
      head.className = "pick-group-label";
      // The five buckets the core sorts providers into; the catalogue names
      // them again so the heading reads in the chosen language.
      head.textContent = i18n("set.prov.cat." + cat.toLowerCase());
      list.appendChild(head);
      items.forEach((p) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "list-item pick-item" + (p.key === selectedProviderKey ? " selected" : "");
        btn.appendChild(makeProviderIconEl(p.key));
        const title = document.createElement("span");
        title.className = "pick-title";
        title.textContent = p.name || p.key;
        btn.appendChild(title);
        appendProviderBadge(btn, p);
        btn.addEventListener("click", () => {
          selectedProviderKey = p.key;
          modelPicked = false;
          apiKeyVisible = false;
          populateProviderCreds(p, { force: true });
          // A model belongs to its provider: the one picked for the provider
          // being left must not ride along and be saved as this one's (a
          // project's "anthropic + qwen2.5-coder-7b"). With no model listed
          // yet, none is picked; Save then stores the provider's key without
          // switching to it, and its models come with the key.
          const listed = (p.models || []).map((m) => m.id).filter(Boolean);
          const saved = p.current_model && (p.active || p.current_model !== activeModelId) ? p.current_model : "";
          if (listed.length) {
            selectedModelId = saved && (p.active || listed.includes(saved)) ? saved : listed[0];
          } else {
            selectedModelId = saved;
          }
          syncHiddenFields();
          renderProviders();
          renderModels();
          updateCredBlock();
        });
        list.appendChild(btn);
      });
    });
    updateCredBlock();
  }

  /** @param {string} id */
  function makeManualModelItem(id) {
    const btn = document.createElement("button");
    btn.type = "button";
    const isSelected = id === selectedModelId;
    btn.className = "list-item pick-item" + (isSelected ? " selected" : "");
    const title = document.createElement("span");
    title.className = "pick-title mono";
    title.textContent = isSelected ? id : i18n("set.models.use_typed", { q: id });
    btn.appendChild(title);
    const badge = document.createElement("span");
    badge.className = "badge ok";
    badge.textContent = i18n("set.models.manual_badge");
    btn.appendChild(badge);
    btn.addEventListener("click", () => {
      selectedModelId = id;
      modelPicked = true;
      syncHiddenFields();
      renderModels();
    });
    return btn;
  }

  function renderModels() {
    const list = el("modelList");
    const status = el("modelsStatus");
    const p = findProvider(selectedProviderKey);
    if (!list) return;
    list.innerHTML = "";
    if (!p) {
      if (status) status.textContent = i18n("set.models.select_provider");
      return;
    }
    if (status) status.classList.toggle("status-error", Boolean(p.models_error));
    if (p.models_error) {
      if (status) status.textContent = i18n("set.models.failed", { detail: p.models_error });
    } else if (!p.ready) {
      if (status) status.textContent = i18n("set.models.configure_first");
    } else if (!p.models || !p.models.length) {
      if (status) status.textContent = i18n("set.models.none_returned");
    } else {
      if (status)
        status.textContent = i18n("set.models.count_from", {
          n: p.models.length,
          provider: p.name || p.key,
        });
    }
    const models = p.models || [];
    const q = (modelSearchFilter || "").trim().toLowerCase();
    const filtered = q ? models.filter((m) => (m.id || "").toLowerCase().includes(q)) : models;
    if (!filtered.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = q
        ? i18n("set.models.no_match", { q: modelSearchFilter })
        : i18n(p.ready ? "set.models.none_listed" : "set.models.not_ready");
      list.appendChild(empty);
      // Some OpenAI-compatible servers answer chat/completions but refuse
      // GET /models — there is never a list to pick from. The typed query
      // doubles as a model ID the user can use directly, once the provider
      // has enough to try it.
      const typed = (modelSearchFilter || "").trim();
      if (typed && p.ready) {
        list.appendChild(makeManualModelItem(typed));
      }
      return;
    }
    if (status && filtered.length !== models.length) {
      status.textContent = i18n("set.models.filtered", {
        shown: filtered.length,
        total: models.length,
      });
    }
    filtered.forEach((m) => {
      const id = m.id || "";
      const btn = document.createElement("button");
      btn.type = "button";
      const isActive = id === activeModelId && p.key === activeProviderKey;
      const isSelected = id === selectedModelId;
      btn.className = "list-item pick-item" + (isSelected ? " selected" : "");
      const title = document.createElement("span");
      title.className = "pick-title mono";
      title.textContent = id;
      btn.appendChild(title);
      const badge = document.createElement("span");
      badge.className = "badge" + (isActive ? " running" : " ok");
      const ctx = formatContextTokens(m.context_tokens);
      if (isActive)
        badge.textContent = ctx ? i18n("set.models.active_ctx", { ctx }) : i18n("set.models.active");
      else if (ctx) badge.textContent = ctx;
      else badge.textContent = m.owned_by || "";
      btn.appendChild(badge);
      btn.addEventListener("click", () => {
        selectedModelId = id;
        modelPicked = true;
        syncHiddenFields();
        renderModels();
      });
      list.appendChild(btn);
    });
  }

  /** @param {any} catalog @param {boolean} [resetSelection] */
  function applyProviderCatalog(catalog, resetSelection) {
    if (!catalog) return;
    providers = catalog.providers || [];
    activeProviderKey = catalog.activeProvider || catalog.active_provider || "";
    activeModelId = catalog.activeModel || catalog.active_model || "";
    if (resetSelection) modelPicked = false;
    if (resetSelection || !selectedProviderKey) {
      selectedProviderKey = activeProviderKey || (providers[0] && providers[0].key) || "";
      selectedModelId = activeModelId || "";
    }
    const cur = findProvider(selectedProviderKey);
    if (modelPicked) {
      // The models of a slow provider come long after the panel is up.
    } else if (cur && cur.active && cur.current_model) {
      selectedModelId = cur.current_model;
    } else if (resetSelection && activeModelId) {
      selectedModelId = activeModelId;
    }
    syncHiddenFields();
    renderProviders();
    renderModels();
    // What was typed meanwhile stays too.
    if (cur && (resetSelection || !credsTyped())) populateProviderCreds(cur, { force: true });
  }

  el("saveGeneral")?.addEventListener("click", () => {
    showError("");
    // orchestraSavePayload() lives in 03-orchestra.js (same bundle scope):
    // the General tab contains the Orchestra routing section, so its Save
    // must persist the role/model picks too — otherwise pushState() would
    // re-render from disk and silently wipe the unsaved selections.
    const orch = orchestraSavePayload();
    vscode.postMessage({
      type: "saveGeneral",
      binaryPath: input("binaryPath")?.value || "",
      projectRoot: input("projectRoot")?.value || "",
      ...(orch || {}),
    });
  });

  el("saveModels")?.addEventListener("click", () => {
    showError("");
    vscode.postMessage({ type: "saveModels", ...modelsPayload() });
  });

  el("refreshModels")?.addEventListener("click", () => {
    showError("");
    const status = el("modelsStatus");
    if (status) status.textContent = i18n("set.models.refreshing");
    vscode.postMessage({
      type: "refreshModels",
      provider: selectedProviderKey || "",
      apiBase: typedBase(),
      apiKey: typedKey(),
    });
  });

  // The stored key is for the address it was shown with: another one asks for its own.
  input("apiBase")?.addEventListener("input", () => {
    const key = input("apiKey");
    if (key && key.value && key.value === credsShown.key) key.value = credsShown.key = "";
  });

  input("modelSearch")?.addEventListener("input", () => {
    modelSearchFilter = input("modelSearch")?.value || "";
    renderModels();
  });

  el("toggleApiKey")?.addEventListener("click", () => {
    apiKeyVisible = !apiKeyVisible;
    applyApiKeyVisibility();
  });
  function orchProviderOptions() {
    const ready = providers.filter((p) => p.ready || p.configured || p.active);
    const opts = [{ key: "", label: i18n("set.prov.main_global") }];
    ready.forEach((p) => opts.push({ key: p.key, label: p.name || p.key }));
    return opts;
  }

  /** @param {string} value @param {(key: string) => void} onChange */
  function buildOrchProviderSelect(value, onChange) {
    return buildProviderDropdown(value, onChange, orchProviderOptions());
  }

  /** @param {string[]} models */
  function renderOrchPickLabel(models) {
    if (!models.length) return "Pick models…";
    if (models.length === 1) return models[0];
    const first = models[0];
    const rest = models.length - 1;
    return `${first} +${rest}`;
  }

  /** @param {string[]} models @param {HTMLElement} host */
  function renderOrchPickChips(models, host) {
    host.innerHTML = "";
    if (!models.length) {
      host.textContent = i18n("set.orch.pick_models");
      host.classList.remove("has-models");
      return;
    }
    host.classList.add("has-models");
    models.forEach((id, i) => {
      const chip = document.createElement("span");
      chip.className = "orch-chip";
      const slot = document.createElement("span");
      slot.className = "orch-chip-slot";
      slot.textContent = String(i + 1);
      chip.appendChild(slot);
      const label = document.createElement("span");
      label.className = "orch-chip-label";
      label.textContent = id;
      label.title = id;
      chip.appendChild(label);
      host.appendChild(chip);
    });
  }

  /**
   * A role's name for the reader. The core sends one, in English; the
   * catalogue has the same six roles and answers in the chosen language. A
   * role the core adds later is not in the catalogue, so its own label stands.
   * @param {any} role
   */
  function orchRoleName(role) {
    const key = role && role.key;
    if (key && ORCH_ROLE_INFO_KEYS.indexOf(key) >= 0) {
      return i18n("orch.role." + key);
    }
    return (role && (role.label || role.key)) || "";
  }

  function orchRoleByKey(key) {
    const roles = (orchestraConfig && orchestraConfig.roles) || [];
    return roles.find((r) => r.key === key);
  }

  /** Canonical L-tier for a role: core-provided or legacy_map defaults. */
  /** @param {any} role */
  function orchRoleTier(role) {
    if (role && role.tier) return String(role.tier);
    const defaults = { planner: "L5", lead: "L4", complex: "L3", focused: "L3", micro: "L1", embed: "EMB" };
    return defaults[role && role.key] || "";
  }

  /**
   * Per-role hover help: what the role does + model examples (spec §1–2).
   * The text itself lives in media/i18n.js under set.role.<key>.*; this is the
   * set of roles that have help, in the order the catalogue carries them.
   */
  const ORCH_ROLE_INFO_KEYS = ["planner", "lead", "complex", "focused", "micro", "embed"];

  /** @param {string} key */
  function orchRoleInfo(key) {
    if (!key || ORCH_ROLE_INFO_KEYS.indexOf(key) < 0) return null;
    return {
      title: i18n("set.role." + key + ".title"),
      desc: i18n("set.role." + key + ".desc"),
      example: i18n("set.role." + key + ".example"),
    };
  }

  /** @param {any} role @returns {HTMLElement | null} */
  function buildOrchInfoIcon(role) {
    const info = orchRoleInfo(role && role.key);
    if (!info) return null;
    const wrap = document.createElement("span");
    wrap.className = "orch-info";
    wrap.tabIndex = 0;
    wrap.setAttribute("aria-label", `${info.title}: ${info.desc}`);
    wrap.textContent = "i";
    const tip = document.createElement("span");
    tip.className = "orch-tip";
    const t = document.createElement("strong");
    t.textContent = info.title;
    tip.appendChild(t);
    const d = document.createElement("span");
    d.className = "orch-tip-desc";
    d.textContent = info.desc;
    tip.appendChild(d);
    const ex = document.createElement("span");
    ex.className = "orch-tip-example";
    ex.textContent = info.example;
    tip.appendChild(ex);
    wrap.appendChild(tip);
    return wrap;
  }

  /** Effective provider key for a role (never unrelated fallbacks). */
  /** @param {any} role */
  function effectiveRoleProvider(role) {
    if (!role) return orchSharedProvider || orchestraConfig?.mainProvider || activeProviderKey || "";
    if (role.provider !== undefined && role.provider !== null) {
      const explicit = String(role.provider).trim();
      if (explicit === "") {
        return orchestraConfig?.mainProvider || activeProviderKey || "";
      }
      return explicit;
    }
    if (orchSharedProvider) return orchSharedProvider;
    return orchestraConfig?.mainProvider || activeProviderKey || "";
  }

  /** @param {string} provKey */
  function providerModelIds(provKey) {
    const key = (provKey || "").trim();
    const p = key ? findProvider(key) : findProvider(orchestraConfig?.mainProvider || activeProviderKey || "");
    if (!p || !Array.isArray(p.models)) return [];
    return p.models.map((m) => m.id || "").filter(Boolean);
  }

  /** Drop models that are not offered by the role's provider. */
  /** @param {any} role */
  function sanitizeRoleModels(role) {
    if (!role) return;
    const allowed = new Set(providerModelIds(effectiveRoleProvider(role)));
    let models =
      role.models && role.models.length ? role.models.slice() : role.model ? [role.model] : [];
    // Filter only when we actually know the provider's model list. An empty
    // list means the catalog probe hasn't loaded (or failed) — wiping the
    // persisted picks here would destroy saved settings on the next Save.
    if (allowed.size > 0) {
      const filtered = models.filter((id) => allowed.has(id));
      if (filtered.length > 0 || models.length === 0) {
        models = filtered;
      }
      // else: none matched — likely a stale/partial catalog; keep saved picks.
    }
    models = models.slice(0, maxModelsForRole(role));
    role.models = models;
    role.model = models[0] || "";
  }

  function sanitizeOrchestraRoles() {
    if (!orchestraConfig?.roles) return;
    orchestraConfig.roles.forEach((role) => sanitizeRoleModels(role));
  }

  /** @param {any} role @param {string} provKey */
  function setRoleProvider(role, provKey) {
    role.provider = provKey;
    role.models = [];
    role.model = "";
  }

  function maxModelsForRole(role) {
    return role && role.key === "embed" ? 1 : MAX_ORCH_MODELS;
  }

  /** @param {string} id */
  function isEmbeddingModelId(id) {
    const s = String(id || "").toLowerCase();
    return /embed|embedding|nomic|bge-|e5-|gte-|minilm|voyage/.test(s);
  }

  function roleModelsList(role) {
    if (role.models && role.models.length) return role.models.slice();
    if (role.model) return [role.model];
    return [];
  }

  function renderOrchestra() {
    const host = el("orchRoles");
    const sharedHost = el("orchSharedProviderWrap");
    if (!host || !orchestraConfig) return;

    if (sharedHost) {
      sharedHost.innerHTML = "";
      const sharedSel = buildOrchProviderSelect(orchSharedProvider, (key) => {
        orchSharedProvider = key;
        if (!orchestraConfig) return;
        orchestraConfig.roles.forEach((r) => {
          setRoleProvider(r, key);
        });
        renderOrchestra();
      });
      sharedHost.appendChild(sharedSel);
    }

    host.innerHTML = "";
    (orchestraConfig.roles || []).forEach((role) => {
      const row = document.createElement("div");
      row.className = "orch-row";
      const title = document.createElement("div");
      title.className = "orch-row-title";
      const tier = orchRoleTier(role);
      if (tier) {
        const badge = document.createElement("span");
        badge.className = "orch-tier orch-tier-" + tier.toLowerCase();
        badge.textContent = tier;
        badge.title = i18n("set.orch.tier_title", { tier });
        title.appendChild(badge);
      }
      const name = document.createElement("span");
      name.className = "orch-role-name";
      name.textContent = orchRoleName(role);
      title.appendChild(name);
      const infoIcon = buildOrchInfoIcon(role);
      if (infoIcon) title.appendChild(infoIcon);
      const provValue =
        role.provider !== undefined && role.provider !== null ? role.provider : orchSharedProvider || "";
      const provWrap = buildOrchProviderSelect(provValue, (key) => {
        setRoleProvider(role, key);
        renderOrchestra();
      });
      const models = roleModelsList(role);
      const pick = document.createElement("button");
      pick.type = "button";
      pick.className = "orch-pick" + (models.length ? " has-models" : "");
      pick.title = models.length
        ? models.map((m, i) => `${i + 1}. ${m}`).join("\n")
        : i18n(role.key === "embed" ? "set.orch.pick_embed" : "set.orch.pick_up_to_3");
      const pickInner = document.createElement("span");
      pickInner.className = "orch-pick-inner";
      renderOrchPickChips(models, pickInner);
      pick.appendChild(pickInner);
      pick.addEventListener("click", () => openOrchModal(role.key));
      row.appendChild(title);
      row.appendChild(provWrap);
      row.appendChild(pick);
      host.appendChild(row);
    });

    const tier = el("orchDefaultTier");
    if (tier) tier.value = orchestraConfig.defaultTier || "focused";
    const verify = /** @type {HTMLInputElement | null} */ (el("orchVerifyEnabled"));
    if (verify) verify.checked = orchestraConfig.workerVerifyEnabled !== false;
    const llmV = /** @type {HTMLInputElement | null} */ (el("orchLLMVerify"));
    if (llmV) llmV.checked = Boolean(orchestraConfig.workerLLMVerifyEnabled);
    const maxR = input("orchMaxRetries");
    if (maxR) maxR.value = String(orchestraConfig.maxWorkerRetries ?? 3);
    const maxVR = input("orchMaxVerifyRetries");
    if (maxVR) maxVR.value = String(orchestraConfig.maxWorkerVerifyRetries ?? 1);
  }

  function renderOrchModalSlots() {
    const slots = el("orchModalSlots");
    if (!slots) return;
    const role = orchModalRoleKey ? orchRoleByKey(orchModalRoleKey) : null;
    const max = maxModelsForRole(role);
    slots.innerHTML = "";
    for (let i = 0; i < max; i++) {
      const slot = document.createElement("div");
      slot.className = "orch-slot" + (orchModalSelection[i] ? " filled" : "");
      const label = document.createElement("span");
      label.className = "orch-slot-label";
      label.textContent =
        role && role.key === "embed"
          ? i18n("set.orch.slot.embed")
          : ORCH_SLOT_LABEL_KEYS[i]
            ? i18n(ORCH_SLOT_LABEL_KEYS[i])
            : i18n("set.orch.slot.n", { n: i + 1 });
      slot.appendChild(label);
      const val = document.createElement("span");
      val.className = "orch-slot-val";
      val.textContent = orchModalSelection[i] || "—";
      val.title = orchModalSelection[i] || "";
      slot.appendChild(val);
      slots.appendChild(slot);
    }
    const hint = el("orchModalHint");
    if (hint) {
      if (role && role.key === "embed") {
        hint.textContent = i18n("set.orch.hint_embed");
      } else {
        hint.textContent =
          orchModalSelection.length >= max
            ? i18n("set.orch.hint_max")
            : i18n("set.orch.hint_select", { max });
      }
    }
  }

  function toggleOrchModel(id) {
    const idx = orchModalSelection.indexOf(id);
    if (idx >= 0) {
      orchModalSelection.splice(idx, 1);
    } else if (orchModalSelection.length < maxModelsForRole(orchRoleByKey(orchModalRoleKey))) {
      orchModalSelection.push(id);
    }
    renderOrchModalSlots();
    renderOrchModalList();
  }

  function openOrchModal(roleKey) {
    const role = orchRoleByKey(roleKey);
    if (!role) return;
    sanitizeRoleModels(role);
    orchModalRoleKey = roleKey;
    const existing = roleModelsList(role);
    orchModalSelection = existing.slice(0, maxModelsForRole(role));
    orchModalSearch = "";
    orchModalMinContext = 0;
    const search = input("orchModelSearch");
    if (search) search.value = "";
    const contextFilter = /** @type {HTMLSelectElement | null} */ (el("orchContextFilter"));
    if (contextFilter) {
      contextFilter.value = "0";
      contextFilter.classList.toggle("hidden", roleKey === "embed");
    }
    const title = el("orchModalTitle");
    if (title) title.textContent = i18n("set.orch.modal_title_role", { role: orchRoleName(role) });
    renderOrchModalSlots();
    renderOrchModalList();
    el("orchModelModal")?.classList.remove("hidden");
  }

  function renderOrchModalList() {
    const list = el("orchModelPickList");
    if (!list) return;
    list.innerHTML = "";
    const role = orchModalRoleKey ? orchRoleByKey(orchModalRoleKey) : null;
    const provKey = effectiveRoleProvider(role);
    const p = findProvider(provKey);
    if (!p || !p.models || !p.models.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = p?.models_error || i18n("set.orch.no_models");
      list.appendChild(empty);
      return;
    }
    const q = (orchModalSearch || "").trim().toLowerCase();
    let models = p.models.filter((m) => {
      const matchesSearch = !q || (m.id || "").toLowerCase().includes(q);
      const contextTokens = Number(m.context_tokens) || 0;
      const matchesContext = orchModalMinContext <= 0 || contextTokens >= orchModalMinContext;
      return matchesSearch && matchesContext;
    });
    if (role && role.key === "embed") {
      const embeddingOnly = models.filter((m) => isEmbeddingModelId(m.id));
      if (embeddingOnly.length) models = embeddingOnly;
    }
    if (!models.length) {
      const empty = document.createElement("div");
      empty.className = "hint orch-filter-empty";
      empty.textContent = i18n("set.orch.filter_empty");
      list.appendChild(empty);
      return;
    }
    const atMax = orchModalSelection.length >= maxModelsForRole(role);
    models.forEach((m) => {
      const id = m.id || "";
      const selIdx = orchModalSelection.indexOf(id);
      const selected = selIdx >= 0;
      const row = document.createElement("button");
      row.type = "button";
      row.className = "orch-model-row" + (selected ? " selected" : "") + (!selected && atMax ? " dimmed" : "");
      if (selected) {
        const slot = document.createElement("span");
        slot.className = "orch-row-slot";
        slot.textContent = String(selIdx + 1);
        row.appendChild(slot);
      } else {
        const dot = document.createElement("span");
        dot.className = "orch-row-dot";
        row.appendChild(dot);
      }
      const name = document.createElement("span");
      name.className = "orch-row-name";
      name.textContent = id;
      row.appendChild(name);
      const ctx = formatContextTokens(m.context_tokens);
      if (ctx) {
        const meta = document.createElement("span");
        meta.className = "orch-row-meta";
        meta.textContent = ctx;
        row.appendChild(meta);
      }
      row.addEventListener("click", () => {
        if (!selected && atMax) return;
        toggleOrchModel(id);
      });
      list.appendChild(row);
    });
  }

  input("orchModelSearch")?.addEventListener("input", () => {
    orchModalSearch = input("orchModelSearch")?.value || "";
    renderOrchModalList();
  });

  el("orchContextFilter")?.addEventListener("change", () => {
    const filter = /** @type {HTMLSelectElement | null} */ (el("orchContextFilter"));
    orchModalMinContext = Number(filter?.value) || 0;
    renderOrchModalList();
  });

  el("orchModalClose")?.addEventListener("click", () => {
    el("orchModelModal")?.classList.add("hidden");
    orchModalRoleKey = null;
  });

  el("orchModalApply")?.addEventListener("click", () => {
    const role = orchModalRoleKey ? orchRoleByKey(orchModalRoleKey) : null;
    if (role) {
      role.models = orchModalSelection.slice(0, maxModelsForRole(role));
      role.model = role.models[0] || "";
    }
    el("orchModelModal")?.classList.add("hidden");
    orchModalRoleKey = null;
    renderOrchestra();
  });

  /**
   * Orchestra routing fields for a save message (roles + verification knobs).
   * Used by the General tab Save button so one click persists the whole tab.
   * @returns {Record<string, any> | null}
   */
  function orchestraSavePayload() {
    if (!orchestraConfig) return null;
    return {
      roles: orchestraConfig.roles,
      defaultTier: el("orchDefaultTier")?.value || "focused",
      maxWorkerRetries: input("orchMaxRetries") ? Number(input("orchMaxRetries").value) : undefined,
      workerVerifyEnabled: /** @type {HTMLInputElement | null} */ (el("orchVerifyEnabled"))?.checked,
      maxWorkerVerifyRetries: input("orchMaxVerifyRetries")
        ? Number(input("orchMaxVerifyRetries").value)
        : undefined,
      workerLLMVerifyEnabled: /** @type {HTMLInputElement | null} */ (el("orchLLMVerify"))?.checked,
    };
  }

  el("refreshOrchModels")?.addEventListener("click", () => {
    showError("");
    vscode.postMessage({ type: "refreshOrchModels" });
  });
  el("saveIndex")?.addEventListener("click", () => {
    showError("");
    const sem = /** @type {HTMLInputElement | null} */ (el("semanticAutoExplore"));
    vscode.postMessage({
      type: "saveIndex",
      excludeDirs: area("excludeDirs")?.value || "",
      contextLimitKB: input("contextLimitKB") ? Number(input("contextLimitKB").value) : undefined,
      limitsMaxFiles: input("limitsMaxFiles") ? Number(input("limitsMaxFiles").value) : undefined,
      embedBatchSize: input("embedBatchSize") ? Number(input("embedBatchSize").value) : undefined,
      semanticAutoExplore: sem ? sem.checked : undefined,
    });
  });

  el("rebuildGraph")?.addEventListener("click", () => {
    showError("");
    const out = el("indexActionOut");
    if (out) out.textContent = i18n("set.index.rebuilding");
    vscode.postMessage({ type: "rebuildGraph" });
  });

  el("runEmbed")?.addEventListener("click", () => {
    showError("");
    const out = el("indexActionOut");
    if (out) out.textContent = i18n("set.index.embedding");
    vscode.postMessage({ type: "runEmbed", rebuild: false });
  });

  el("openGraph")?.addEventListener("click", () => {
    vscode.postMessage({ type: "openGraphViewer", port: graphUIPort });
  });

  el("reload")?.addEventListener("click", () => {
    showError("");
    vscode.postMessage({ type: "reload" });
  });

  el("savePrompt")?.addEventListener("click", () => {
    showError("");
    vscode.postMessage({
      type: "savePrompt",
      content: area("systemPrompt")?.value || "",
      promptFamily: input("promptFamily")?.value || "",
    });
  });

  el("clearPrompt")?.addEventListener("click", () => {
    showError("");
    vscode.postMessage({ type: "clearPrompt" });
  });

  el("newAgent")?.addEventListener("click", () => {
    if (input("agentName")) input("agentName").value = "";
    if (area("agentPrompt")) area("agentPrompt").value = "";
    renderAgentToolsList(null);
  });

  el("saveAgent")?.addEventListener("click", () => {
    showError("");
    const tools = collectAgentTools();
    if (tools === null) {
      showError(i18n("set.agent.need_one_tool"));
      return;
    }
    vscode.postMessage({
      type: "upsertAgent",
      name: input("agentName")?.value || "",
      system_prompt: area("agentPrompt")?.value || "",
      tools,
    });
  });

  el("deleteAgent")?.addEventListener("click", () => {
    const name = input("agentName")?.value?.trim();
    if (!name) return;
    showError("");
    vscode.postMessage({ type: "deleteAgent", name });
  });

  /**
   * @returns {string[] | "" | null}
   * "" / empty array meaning inherit (all on);
   * string[] allowlist;
   * null = invalid (none enabled).
   */
  function collectAgentTools() {
    const host = el("agentToolsList");
    if (!host) return "";
    const boxes = /** @type {NodeListOf<HTMLInputElement>} */ (
      host.querySelectorAll("input[data-tool]")
    );
    if (!boxes.length) return "";
    const on = [];
    let off = 0;
    boxes.forEach((box) => {
      const name = box.getAttribute("data-tool") || "";
      if (box.checked) {
        if (name) on.push(name);
      } else {
        off += 1;
      }
    });
    if (off === 0) return "";
    if (!on.length) return null;
    return on;
  }

  /** @param {string} name */
  function agentToolCategory(name) {
    if (
      name === "ls" ||
      name === "read" ||
      name === "glob" ||
      name === "write" ||
      name === "edit" ||
      name === "fs.delete" ||
      name === "fs.rename" ||
      name === "diff.preview" ||
      name === "ast_rename"
    ) {
      return "Filesystem";
    }
    if (
      name === "grep" ||
      name === "symbols" ||
      name === "explore" ||
      name === "semantic_search" ||
      name === "repo_map"
    ) {
      return "Search & nav";
    }
    if (name === "bash" || name.startsWith("bash.")) return "Exec";
    if (name === "webfetch" || name === "websearch") return "Web";
    if (name.startsWith("browser.")) return "Browser";
    if (name.startsWith("lsp.")) return "LSP";
    if (name.startsWith("git.")) return "Git";
    if (name.startsWith("gh.")) return "GitHub";
    if (
      name === "todowrite" ||
      name === "todoread" ||
      name.startsWith("memory_") ||
      name === "runtime_query" ||
      name === "question"
    ) {
      return "Session";
    }
    if (name.startsWith("task_") || name.startsWith("plan_")) return "Tasks & plan";
    return "Other";
  }

  const AGENT_TOOL_CAT_ORDER = [
    "Filesystem",
    "Search & nav",
    "Exec",
    "Web",
    "Browser",
    "LSP",
    "Git",
    "GitHub",
    "Session",
    "Tasks & plan",
    "Other",
  ];

  /** @param {HTMLElement} section */
  function syncAgentCategoryToggle(section) {
    const master = /** @type {HTMLInputElement | null} */ (
      section.querySelector('input[data-cat-toggle]')
    );
    if (!master) return;
    const boxes = /** @type {NodeListOf<HTMLInputElement>} */ (
      section.querySelectorAll("input[data-tool]")
    );
    let on = 0;
    boxes.forEach((b) => {
      if (b.checked) on += 1;
    });
    master.checked = boxes.length > 0 && on === boxes.length;
    master.indeterminate = on > 0 && on < boxes.length;
    const count = section.querySelector(".agent-tools-cat-count");
    if (count) count.textContent = `${on}/${boxes.length}`;
  }

  function updateAgentToolsHint() {
    const hint = el("agentToolsHint");
    const host = el("agentToolsList");
    if (!hint || !host) return;
    const boxes = /** @type {NodeListOf<HTMLInputElement>} */ (
      host.querySelectorAll("input[data-tool]")
    );
    if (!boxes.length) {
      hint.textContent = i18n("set.agent.catalog_na");
      return;
    }
    let on = 0;
    boxes.forEach((b) => {
      if (b.checked) on += 1;
    });
    hint.textContent =
      on === boxes.length
        ? i18n("set.agent.tools_full", { n: boxes.length })
        : i18n("set.agent.tools_on", { on, total: boxes.length });
  }

  /** @param {any} a */
  function renderAgentToolsList(a) {
    const host = el("agentToolsList");
    const hint = el("agentToolsHint");
    if (!host) return;
    const openCats = new Set();
    host.querySelectorAll(".agent-tools-cat:not(.collapsed)").forEach((d) => {
      const id = d.getAttribute("data-cat");
      if (id) openCats.add(id);
    });
    host.innerHTML = "";
    const catalog = (agentAvailableTools.length
      ? agentAvailableTools
      : Array.isArray(a?.tools)
        ? a.tools
        : []
    )
      .map((x) => String(x || "").trim())
      .filter(Boolean);
    if (!catalog.length) {
      if (hint) hint.textContent = i18n("set.agent.catalog_na");
      return;
    }
    const selected = Array.isArray(a?.tools) ? a.tools.map((x) => String(x || "")) : null;
    const allOn = !selected || !selected.length;

    /** @type {Map<string, string[]>} */
    const byCat = new Map();
    catalog.forEach((name) => {
      const cat = agentToolCategory(name);
      if (!byCat.has(cat)) byCat.set(cat, []);
      byCat.get(cat)?.push(name);
    });

    AGENT_TOOL_CAT_ORDER.forEach((cat) => {
      const tools = byCat.get(cat);
      if (!tools || !tools.length) return;
      tools.sort();

      const section = document.createElement("div");
      section.className = "agent-tools-cat";
      section.setAttribute("data-cat", cat);
      const shouldOpen = openCats.has(cat) || (openCats.size === 0 && cat === "Filesystem");
      if (!shouldOpen) section.classList.add("collapsed");

      const head = document.createElement("div");
      head.className = "agent-tools-cat-head";

      const expand = document.createElement("button");
      expand.type = "button";
      expand.className = "agent-tools-cat-expand";
      expand.setAttribute("aria-expanded", shouldOpen ? "true" : "false");
      const chevron = document.createElement("span");
      chevron.className = "agent-tools-cat-chevron";
      chevron.setAttribute("aria-hidden", "true");
      chevron.innerHTML = orchIconMarkup(shouldOpen ? "chevron-down" : "chevron-right", { size: "sm" });
      expand.appendChild(chevron);
      const title = document.createElement("span");
      title.className = "agent-tools-cat-title";
      title.textContent = cat;
      expand.appendChild(title);
      const count = document.createElement("span");
      count.className = "agent-tools-cat-count";
      expand.appendChild(count);
      expand.addEventListener("click", () => {
        const willOpen = section.classList.contains("collapsed");
        if (willOpen) {
          host.querySelectorAll(".agent-tools-cat").forEach((other) => {
            if (other === section) return;
            other.classList.add("collapsed");
            const btn = other.querySelector(".agent-tools-cat-expand");
            const chev = other.querySelector(".agent-tools-cat-chevron");
            if (btn) btn.setAttribute("aria-expanded", "false");
            if (chev) chev.innerHTML = orchIconMarkup("chevron-right", { size: "sm" });
          });
        }
        const open = section.classList.toggle("collapsed") === false;
        expand.setAttribute("aria-expanded", open ? "true" : "false");
        chevron.innerHTML = orchIconMarkup(open ? "chevron-down" : "chevron-right", { size: "sm" });
      });
      head.appendChild(expand);

      const masterWrap = document.createElement("label");
      masterWrap.className = "mcp-switch";
      masterWrap.title = i18n("set.agent.toggle_all", { cat });
      const master = document.createElement("input");
      master.type = "checkbox";
      master.setAttribute("data-cat-toggle", cat);
      const masterUi = document.createElement("span");
      masterUi.className = "mcp-switch-ui";
      masterUi.setAttribute("aria-hidden", "true");
      masterWrap.appendChild(master);
      masterWrap.appendChild(masterUi);
      head.appendChild(masterWrap);
      section.appendChild(head);

      const body = document.createElement("div");
      body.className = "agent-tools-cat-body";
      tools.forEach((name) => {
        const row = document.createElement("div");
        row.className = "agent-tool-row";
        const labelText = document.createElement("span");
        labelText.className = "agent-tool-name";
        labelText.textContent = name;
        labelText.title = name;
        row.appendChild(labelText);
        const label = document.createElement("label");
        label.className = "mcp-switch";
        label.title = name;
        const box = document.createElement("input");
        box.type = "checkbox";
        box.setAttribute("data-tool", name);
        box.checked = allOn || (selected ? selected.includes(name) : false);
        box.addEventListener("change", () => {
          syncAgentCategoryToggle(section);
          updateAgentToolsHint();
        });
        const ui = document.createElement("span");
        ui.className = "mcp-switch-ui";
        ui.setAttribute("aria-hidden", "true");
        label.appendChild(box);
        label.appendChild(ui);
        row.appendChild(label);
        body.appendChild(row);
      });
      section.appendChild(body);

      master.addEventListener("change", () => {
        const boxes = /** @type {NodeListOf<HTMLInputElement>} */ (
          section.querySelectorAll("input[data-tool]")
        );
        boxes.forEach((b) => {
          b.checked = master.checked;
        });
        master.indeterminate = false;
        syncAgentCategoryToggle(section);
        updateAgentToolsHint();
      });

      host.appendChild(section);
      syncAgentCategoryToggle(section);
    });
    updateAgentToolsHint();
  }

  function fillAgentForm(a) {
    if (!a) return;
    if (input("agentName")) input("agentName").value = a.name || "";
    if (area("agentPrompt")) area("agentPrompt").value = a.system_prompt || "";
    renderAgentToolsList(a);
  }

  function renderAgents() {
    const list = el("agentsList");
    if (!list) return;
    list.innerHTML = "";
    if (!agents.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = i18n("set.agent.none");
      list.appendChild(empty);
    } else {
      agents.forEach((a) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "list-item";
        btn.textContent = a.name;
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent =
          Array.isArray(a.tools) && a.tools.length
            ? i18n("set.agent.tools_n", { n: a.tools.length })
            : i18n("set.agent.tools_all");
        btn.appendChild(badge);
        btn.addEventListener("click", () => fillAgentForm(a));
        list.appendChild(btn);
      });
    }
    const name = input("agentName")?.value?.trim();
    const cur = name ? agents.find((x) => x.name === name) : null;
    if (cur) {
      renderAgentToolsList(cur);
      return;
    }
    const host = el("agentToolsList");
    if (!host || !host.querySelector('input[data-tool]')) {
      renderAgentToolsList(null);
    }
  }

  function renderSkills() {
    const list = el("skillsList");
    if (!list) return;
    list.innerHTML = "";
    if (!skills.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = i18n("set.skills.none");
      list.appendChild(empty);
      return;
    }
    skills.forEach((s) => {
      const row = document.createElement("div");
      row.className = "list-item static";
      const title = document.createElement("span");
      title.textContent = s.name;
      row.appendChild(title);
      const badge = document.createElement("span");
      badge.className = "badge";
      badge.textContent = s.origin || i18n("set.skills.badge");
      badge.title = s.description || "";
      row.appendChild(badge);
      list.appendChild(row);
    });
  }

  /** @param {number} v */
  function fmtStatNum(v) {
    const n = Number(v) || 0;
    if (n >= 100000) return `${Math.round(n / 1000)}k`;
    if (n >= 10000) return `${(n / 1000).toFixed(1)}k`;
    return String(n);
  }

  /** @param {string} language */
  function languageVisual(language) {
    const raw = String(language || "").trim();
    const key = raw.toLowerCase().replace(/[^a-z0-9+#]/g, "");
    if (key === "go" || key === "golang") return { key: "go", mark: "GO" };
    if (key === "tsx" || key === "jsx") return { key: "react", mark: "Re" };
    if (key === "typescript" || key === "ts") return { key: "typescript", mark: "TS" };
    if (key === "javascript" || key === "js") return { key: "javascript", mark: "JS" };
    if (key === "python" || key === "py") return { key: "python", mark: "Py" };
    if (key === "rust" || key === "rs") return { key: "rust", mark: "Rs" };
    if (key === "java") return { key: "java", mark: "Jv" };
    if (key === "c#" || key === "csharp" || key === "cs") return { key: "csharp", mark: "C#" };
    if (key === "c++" || key === "cpp" || key === "cplusplus") return { key: "cpp", mark: "C+" };
    if (key === "c") return { key: "c", mark: "C" };
    if (key === "html") return { key: "html", mark: "H5" };
    if (key === "css" || key === "scss" || key === "sass") return { key: "css", mark: "CSS" };
    if (key === "shell" || key === "bash" || key === "powershell") return { key: "shell", mark: ">_" };
    return { key: "other", mark: raw.slice(0, 2).toUpperCase() || "·" };
  }

  function renderIndexStats(index) {
    const g = (index && index.graph) || {};
    const set = (id, v) => {
      const n = el(id);
      if (n) {
        n.textContent = g.available ? fmtStatNum(v) : "—";
        n.title = g.available ? String(Number(v) || 0) : "";
      }
    };
    set("statFiles", g.files);
    set("statNodes", g.nodes);
    set("statEdges", g.edges);
    set("statEmb", g.embeddings);
    set("statFuncs", g.funcs);
    set("statTypes", g.types);
    set("statTests", g.tests);
    set("statPkgs", g.packages);

    const langsHost = el("indexLangs");
    if (langsHost) {
      langsHost.innerHTML = "";
      const langs = (g.available && g.langs && typeof g.langs === "object" && g.langs) || {};
      const entries = Object.entries(langs)
        .filter(([, n]) => Number(n) > 0)
        .sort((a, b) => Number(b[1]) - Number(a[1]));
      const total = entries.reduce((acc, [, n]) => acc + Number(n), 0);
      for (const [lang, n] of entries.slice(0, 6)) {
        const chip = document.createElement("span");
        chip.className = "lang-chip";
        const pct = total > 0 ? Math.round((Number(n) / total) * 100) : 0;
        const visual = languageVisual(lang);
        const logo = document.createElement("span");
        logo.className = `lang-logo lang-${visual.key}`;
        logo.textContent = visual.mark;
        logo.setAttribute("aria-hidden", "true");
        const label = document.createElement("span");
        label.textContent = `${lang} · ${pct}%`;
        chip.appendChild(logo);
        chip.appendChild(label);
        chip.title = i18n("set.index.files_n", { n });
        langsHost.appendChild(chip);
      }
      langsHost.classList.toggle("hidden", entries.length === 0);
    }

    const hint = el("indexStatusHint");
    if (hint) {
      if (!g.available) {
        hint.textContent = i18n("set.index.no_ckg");
      } else {
        const miss = g.missing_embeddings || 0;
        const dbPath = g.db_path || ".orchestra/ckg.db";
        hint.textContent =
          miss > 0
            ? i18n("set.index.need_embed", { n: miss, path: dbPath })
            : i18n("set.index.graph_ready", { path: dbPath });
      }
    }
    const embedHint = el("indexEmbedHint");
    if (embedHint) {
      const emb = (index && index.embed) || {};
      const model = String(emb.model || "").trim();
      const provider = String(emb.provider || "").trim();
      if (!model) {
        embedHint.textContent = i18n("set.index.no_embed_model");
      } else {
        embedHint.textContent = provider
          ? i18n("set.index.embed_model_via", { model, provider })
          : i18n("set.index.embed_model", { model });
      }
    }
  }

  /** @param {string} cmd */
  function resolveMcpCommand(cmd) {
    const root = workspaceRoot || ".";
    return String(cmd || "").replace(/\$\{workspaceRoot\}/g, root);
  }

  // A server's variables are NAME=value lines. A value a line cannot hold as it
  // is — several lines, outer spaces — is written as a JSON string.
  /** @type {{text: string, env: Record<string, string>} | null} what the form was filled with */
  let mcpEnvShown = null;

  /** The text a JSON string stands for, or null. @param {string} written */
  function quotedEnvValue(written) {
    if (!written.startsWith('"')) return null;
    try {
      const value = JSON.parse(written);
      return typeof value === "string" ? value : null;
    } catch {
      return null;
    }
  }

  /** @param {string} value @returns {boolean} */
  function envValueNeedsQuotes(value) {
    if (/[\r\n]/.test(value) || value !== value.trim()) return true;
    const read = quotedEnvValue(value);
    return read !== null && envValueNeedsQuotes(read); // or it would be read as one
  }

  /**
   * The variables the form holds. Text nobody touched is what it was filled
   * with, byte for byte; typed text is read as the host reads lines, and only a
   * value that had to be quoted is unquoted, so X="y" keeps its quotes.
   * @param {string} text
   */
  function mcpEnvFrom(text) {
    if (mcpEnvShown && mcpEnvShown.text === text) return mcpEnvShown.env;
    /** @type {Record<string, string>} */
    const env = {};
    for (const line of text.split(/\r?\n/)) {
      const eq = line.indexOf("=");
      if (eq <= 0 || line.trim().startsWith("#")) continue;
      const written = line.slice(eq + 1).trim();
      const read = quotedEnvValue(written);
      env[line.slice(0, eq).trim()] = read !== null && envValueNeedsQuotes(read) ? read : written;
    }
    return env;
  }

  /** @param {any} entry */
  function catalogEntryToForm(entry) {
    const envLines = Array.isArray(entry.env) ? entry.env.slice() : [];
    return {
      name: entry.name || entry.id || "",
      command: resolveMcpCommand(entry.command || ""),
      env: envLines.join("\n"),
      allowed_tools: "",
      call_timeout_s: 0,
      disabled: false,
      envRequired: Boolean(entry.envRequired),
      title: entry.title || entry.name || "",
    };
  }

  /** @param {"browse" | "installed"} tab */
  function setMcpTab(tab) {
    mcpTab = tab === "installed" ? "installed" : "browse";
    document.querySelectorAll(".mcp-tab").forEach((btn) => {
      const on = btn.getAttribute("data-mcp-tab") === mcpTab;
      btn.classList.toggle("active", on);
      btn.setAttribute("aria-selected", on ? "true" : "false");
    });
    el("mcpBrowsePane")?.classList.toggle("hidden", mcpTab !== "browse");
    el("mcpInstalledPane")?.classList.toggle("hidden", mcpTab !== "installed");
  }

  /** @param {string} name */
  function findInstalledMcp(name) {
    const key = (name || "").toLowerCase();
    return mcpServers.find((s) => String(s.name || "").toLowerCase() === key);
  }

  /** The command as it is typed: a word with a space in it is in quotes. @param {string[]} command */
  function commandLine(command) {
    return command.map((w) => (/\s|^$/.test(w) ? (w.includes('"') ? `'${w}'` : `"${w}"`) : w)).join(" ");
  }

  function fillMcpForm(s) {
    if (!s) return;
    mcpIsNewCustom = false;
    if (input("mcpName")) input("mcpName").value = s.name || "";
    if (input("mcpCommand")) {
      input("mcpCommand").value = Array.isArray(s.command) ? commandLine(s.command) : s.command || "";
    }
    const envArea = area("mcpEnv");
    mcpEnvShown = null;
    if (envArea) {
      if (typeof s.env === "string") {
        envArea.value = s.env;
      } else {
        const env = s.env || {};
        envArea.value = Object.keys(env)
          .map((k) => {
            const value = String(env[k]);
            return `${k}=${envValueNeedsQuotes(value) ? JSON.stringify(value) : value}`;
          })
          .join("\n");
        mcpEnvShown = { text: envArea.value, env };
      }
    }
    const enabled = /** @type {HTMLInputElement | null} */ (el("mcpEnabled"));
    if (enabled) enabled.checked = !Boolean(s.disabled);
    const title = el("mcpCfgTitle");
    if (title)
      title.textContent = i18n("set.mcp.configure_named", { name: s.name || i18n("set.mcp.server") });
    const sub = el("mcpCfgSub");
    if (sub) {
      const n = Number(s.tool_count) || (Array.isArray(s.tools) ? s.tools.length : 0);
      sub.textContent = s.disabled
        ? i18n("set.mcp.off")
        : n > 0
          ? i18n(n === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n })
          : s.status || i18n("set.mcp.installed");
    }
    const srcLabel = el("mcpCfgSourceLabel");
    if (srcLabel) srcLabel.textContent = i18n(s.url ? "set.mcp.address" : "set.mcp.command");
    const srcMeta = el("mcpCfgSourceMeta");
    if (srcMeta) {
      srcMeta.textContent = s.url || (Array.isArray(s.command) ? commandLine(s.command) : s.command) || "—";
    }
    mcpToolsLoading = false;
    mcpDraftTools = Array.isArray(s.tools) && s.tools.length ? s.tools.slice() : [];
    renderMcpToolsList(s);
    updateMcpDeleteVisibility(s);
    openMcpConfigure(true);
    if (!mcpDraftTools.length && !s.disabled && (s.url || (s.command || []).length)) {
      requestMcpToolsProbe(false);
    }
  }

  function clearMcpForm() {
    mcpIsNewCustom = true;
    mcpToolsLoading = false;
    mcpDraftTools = [];
    if (input("mcpName")) input("mcpName").value = "";
    if (input("mcpCommand")) input("mcpCommand").value = "";
    if (area("mcpEnv")) area("mcpEnv").value = "";
    const enabled = /** @type {HTMLInputElement | null} */ (el("mcpEnabled"));
    if (enabled) enabled.checked = true;
    const title = el("mcpCfgTitle");
    if (title) title.textContent = i18n("set.mcp.configure_custom");
    const sub = el("mcpCfgSub");
    if (sub) sub.textContent = i18n("set.mcp.new_server");
    const srcLabel = el("mcpCfgSourceLabel");
    if (srcLabel) srcLabel.textContent = i18n("set.mcp.custom");
    const srcMeta = el("mcpCfgSourceMeta");
    if (srcMeta) srcMeta.textContent = i18n("set.mcp.enter_command");
    const out = el("mcpTestOut");
    if (out) out.textContent = "";
    renderMcpToolsList(null);
    updateMcpDeleteVisibility(null);
    openMcpConfigure(true);
  }

  /** @param {boolean} open */
  function openMcpConfigure(open) {
    mcpConfigureOpen = Boolean(open);
    el("mcpConfigure")?.classList.toggle("hidden", !mcpConfigureOpen);
  }

  /** @param {any} s */
  function updateMcpDeleteVisibility(s) {
    const btn = /** @type {HTMLButtonElement | null} */ (el("deleteMCP"));
    if (!btn) return;
    const name = String(s?.name || "").trim();
    const exists = Boolean(name && findInstalledMcp(name));
    btn.classList.toggle("hidden", !exists);
  }

  /** @param {any} s */
  function mcpStatusLabel(s) {
    if (!s) return "";
    if (s.disabled) return i18n("set.mcp.off");
    if (s.status === "error") return s.error || i18n("set.mcp.error");
    const n = Number(s.tool_count) || 0;
    if (s.status === "running" || n > 0) {
      return i18n(n === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n });
    }
    if (s.status === "stopped") return i18n("set.mcp.stopped");
    return s.status || i18n("set.mcp.installed");
  }

  /**
   * The allow-list the switches stand for; an empty one allows every tool. The
   * saved list goes back as it was unless a switch was moved: the server's
   * tools may be unknown, and a pattern in it is more than what it matches now.
   * @returns {string[] | null} null for no tool at all, which a list cannot say
   */
  function collectAllowedTools() {
    /** @type {HTMLInputElement[]} */
    const boxes = Array.from(el("mcpToolsList")?.querySelectorAll("input[data-tool]") || []);
    if (boxes.every((box) => box.checked === (box.getAttribute("data-was") === "on"))) return mcpToolsSaved;
    const on = boxes.filter((box) => box.checked).map((box) => box.getAttribute("data-tool") || "");
    if (!on.length) return null;
    return mcpToolsKnown && on.length === boxes.length ? [] : on;
  }

  /** Whether an allow-list lets a tool through: names, or patterns with * and ?. @param {string[]} allowed @param {string} name */
  function mcpToolAllowed(allowed, name) {
    return allowed.some((p) => {
      const re = p.replace(/[.+^${}()|\\]/g, "\\$&").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]");
      try {
        return p === name || new RegExp(`^${re}$`).test(name);
      } catch {
        return false; // an unfinished [
      }
    });
  }

  /** @param {any} s */
  function renderMcpToolsList(s) {
    const host = el("mcpToolsList");
    const hint = el("mcpToolsHint");
    if (!host) return;
    host.innerHTML = "";
    const allowed = Array.isArray(s?.allowed_tools) ? s.allowed_tools : [];
    const allAllowed = !allowed.length;
    const tools = mcpDraftTools.length
      ? mcpDraftTools
      : Array.isArray(s?.tools)
        ? s.tools
        : allowed.slice();
    mcpToolsSaved = allowed.slice();
    mcpToolsKnown = Boolean(mcpDraftTools.length || s?.tools?.length);
    if (mcpToolsLoading) {
      if (hint) hint.textContent = i18n("set.mcp.loading_tools");
      return;
    }
    if (!tools.length) {
      if (hint) {
        hint.textContent = i18n(s?.disabled ? "set.mcp.turn_on" : "set.mcp.no_tools");
      }
      return;
    }
    if (hint)
      hint.textContent = i18n(tools.length === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", {
        n: tools.length,
      });
    tools.forEach((name) => {
      const row = document.createElement("div");
      row.className = "mcp-tool-row";
      const code = document.createElement("code");
      code.textContent = name;
      row.appendChild(code);
      const label = document.createElement("label");
      label.className = "mcp-switch";
      label.title = name;
      const box = document.createElement("input");
      box.type = "checkbox";
      box.setAttribute("data-tool", name);
      box.checked = allAllowed || mcpToolAllowed(allowed, name);
      box.setAttribute("data-was", box.checked ? "on" : "off");
      const ui = document.createElement("span");
      ui.className = "mcp-switch-ui";
      ui.setAttribute("aria-hidden", "true");
      label.appendChild(box);
      label.appendChild(ui);
      row.appendChild(label);
      host.appendChild(row);
    });
  }

  /** @param {boolean} showStatus */
  function requestMcpToolsProbe(showStatus) {
    const payload = mcpFormPayload();
    if (!payload.name && !payload.command) return;
    mcpToolsLoading = true;
    mcpToolsAsked = payload.name.trim() || "test"; // as SettingsHost names it
    renderMcpToolsList(findInstalledMcp(payload.name) || payload);
    if (showStatus) {
      const out = el("mcpTestOut");
      if (out) out.textContent = i18n("set.mcp.reloading");
    }
    vscode.postMessage({ type: "testMCP", ...payload });
  }

  function renderMcpCatalogCats() {
    const host = el("mcpCatalogCats");
    if (!host) return;
    if (mcpCatalogCategory === "Official") mcpCatalogCategory = "All";
    host.innerHTML = "";
    const all = mcpCatalog.entries || [];
    MCP_CAT_ORDER.forEach((cat) => {
      const count =
        cat === "All" ? all.length : all.filter((e) => entryMatchesCategoryFor(cat, e)).length;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "mcp-cat" + (mcpCatalogCategory === cat ? " active" : "");
      btn.textContent = `${i18n("set.mcp.cat." + cat.toLowerCase())} (${count})`;
      btn.addEventListener("click", () => {
        mcpCatalogCategory = cat;
        mcpCatalogPage = 0;
        renderMcpCatalog();
      });
      host.appendChild(btn);
    });
  }

  function updateMcpCatalogStatus() {
    const status = el("mcpCatalogStatus");
    if (!status) return;
    if (mcpCatalogBusy && !(mcpCatalog.entries || []).length) {
      status.textContent = i18n("set.mcp.registry_loading");
      return;
    }
    const src = i18n(
      mcpCatalogSource === "registry"
        ? "set.mcp.src_registry"
        : mcpCatalogSource === "mixed"
          ? "set.mcp.src_mixed"
          : "set.mcp.src_local"
    );
    let text = src;
    const n = (mcpCatalog.entries || []).length;
    if (n) text += i18n("set.mcp.loaded_n", { n });
    if (mcpCatalogPrefetching) text += i18n("set.mcp.loading_more");
    if (mcpCatalogFilter.trim()) text += i18n("set.mcp.search_note", { q: mcpCatalogFilter.trim() });
    if (mcpCatalogError) text += ` · ${mcpCatalogError}`;
    status.textContent = text;
  }

  /** @param {string} cat @param {any} entry */
  function entryMatchesCategoryFor(cat, entry) {
    if (cat === "All") return true;
    if (cat === "Installable") return entry.installable !== false && Boolean(entry.command);
    if (cat === "Featured") return entry.source === "local" || (entry.tags || []).includes("featured");
    if (cat === "Remote") return entry.installable === false || (entry.tags || []).includes("remote") || entry.category === "Remote";
    return (entry.category || "") === cat;
  }

  /** @param {any} entry */
  function entryMatchesCategory(entry) {
    return entryMatchesCategoryFor(mcpCatalogCategory, entry);
  }

  function filteredMcpEntries() {
    return (mcpCatalog.entries || []).filter((e) => entryMatchesCategory(e));
  }

  function updateMcpPager(totalFiltered) {
    const pages = Math.max(1, Math.ceil(totalFiltered / MCP_PAGE_SIZE) || 1);
    if (mcpCatalogPage > pages - 1) mcpCatalogPage = pages - 1;
    if (mcpCatalogPage < 0) mcpCatalogPage = 0;
    const label = el("mcpCatalogPageLabel");
    if (label) label.textContent = `${mcpCatalogPage + 1} / ${pages}`;
    const prev = /** @type {HTMLButtonElement | null} */ (el("mcpCatalogPrev"));
    const next = /** @type {HTMLButtonElement | null} */ (el("mcpCatalogNext"));
    if (prev) prev.disabled = mcpCatalogPage <= 0;
    if (next) next.disabled = mcpCatalogPage >= pages - 1 || totalFiltered === 0;
  }

  function renderMcpCatalog() {
    renderMcpCatalogCats();
    updateMcpCatalogStatus();
    const list = el("mcpCatalogList");
    if (!list) return;
    list.innerHTML = "";
    const filtered = filteredMcpEntries();
    updateMcpPager(filtered.length);
    const start = mcpCatalogPage * MCP_PAGE_SIZE;
    const entries = filtered.slice(start, start + MCP_PAGE_SIZE);
    if (!entries.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = mcpCatalogBusy
        ? i18n("set.mcp.empty_loading")
        : i18n(mcpCatalogFilter.trim() ? "set.mcp.empty_search" : "set.mcp.empty_catalog");
      list.appendChild(empty);
      return;
    }
    entries.forEach((entry) => {
      const installed = findInstalledMcp(entry.name || entry.id);
      const card = document.createElement("div");
      card.className =
        "mcp-card" + (installed ? " installed" : "") + (entry.installable === false ? " remote-only" : "");

      const head = document.createElement("div");
      head.className = "mcp-card-head";

      const titleWrap = document.createElement("div");
      titleWrap.className = "mcp-card-title-wrap";
      const titleRow = document.createElement("div");
      titleRow.className = "mcp-card-name-row";
      const title = document.createElement("strong");
      title.textContent = entry.title || entry.name || entry.id;
      titleRow.appendChild(title);
      if (entry.version) {
        const ver = document.createElement("span");
        ver.className = "mcp-card-version";
        ver.textContent = `v${entry.version}`;
        titleRow.appendChild(ver);
      }
      titleWrap.appendChild(titleRow);
      if (entry.name && entry.name !== (entry.title || "")) {
        const meta = document.createElement("div");
        meta.className = "mcp-card-meta";
        meta.textContent = entry.name;
        titleWrap.appendChild(meta);
      }
      head.appendChild(titleWrap);

      const kind = document.createElement("span");
      kind.className = "mcp-card-cat";
      kind.textContent =
        entry.installable === false
          ? i18n("set.mcp.kind_remote")
          : entry.source === "local"
            ? i18n("set.mcp.kind_featured")
            : "stdio";
      head.appendChild(kind);
      card.appendChild(head);

      const desc = document.createElement("p");
      desc.className = "mcp-card-desc";
      desc.textContent = entry.description || "";
      card.appendChild(desc);

      const actions = document.createElement("div");
      actions.className = "mcp-card-actions";
      if (installed) {
        const badge = document.createElement("span");
        badge.className = "badge " + (installed.status || "");
        badge.textContent = installed.disabled
          ? i18n("set.mcp.off")
          : Number(installed.tool_count) > 0
            ? i18n("set.mcp.tool_n", { n: installed.tool_count })
            : installed.status || i18n("set.mcp.installed");
        actions.appendChild(badge);
        const cfg = document.createElement("button");
        cfg.type = "button";
        cfg.className = "secondary";
        cfg.textContent = i18n("set.mcp.configure");
        cfg.addEventListener("click", () => {
          fillMcpForm(installed);
          setMcpTab("installed");
        });
        actions.appendChild(cfg);
      } else if (entry.installable === false || !entry.command) {
        const badge = document.createElement("span");
        badge.className = "badge";
        badge.textContent = i18n("set.mcp.remote_only");
        badge.title = i18n("set.mcp.remote_only_title");
        actions.appendChild(badge);
      } else {
        const install = document.createElement("button");
        install.type = "button";
        install.className = "secondary";
        install.textContent = i18n(entry.envRequired ? "set.mcp.install_env" : "set.mcp.install");
        install.addEventListener("click", () => installCatalogEntry(entry));
        actions.appendChild(install);
      }
      if (entry.homepage) {
        const link = document.createElement("button");
        link.type = "button";
        link.className = "secondary";
        link.textContent = i18n("set.mcp.docs");
        link.addEventListener("click", () => {
          vscode.postMessage({ type: "openExternal", url: entry.homepage });
        });
        actions.appendChild(link);
      }
      card.appendChild(actions);
      list.appendChild(card);
    });
  }

  /** @param {any} entry */
  function installCatalogEntry(entry) {
    if (entry.installable === false || !entry.command) {
      const out = el("mcpTestOut");
      if (out) out.textContent = i18n("set.mcp.remote_not_supported");
      setMcpTab("installed");
      openMcpConfigure(true);
      return;
    }
    const form = catalogEntryToForm(entry);
    fillMcpForm(form);
    setMcpTab("installed");
    const out = el("mcpTestOut");
    if (form.envRequired) {
      if (out) {
        out.textContent = i18n("set.mcp.fill_env", { name: form.title || form.name });
      }
      area("mcpEnv")?.focus();
      return;
    }
    if (out) out.textContent = i18n("set.mcp.installing", { name: form.name });
    showError("");
    vscode.postMessage({
      type: "upsertMCP",
      name: form.name,
      command: form.command,
      env: mcpEnvFrom(form.env),
      allowed_tools: "",
      call_timeout_s: 0,
      disabled: false,
    });
  }

  function requestMcpRegistry() {
    mcpCatalogPage = 0;
    vscode.postMessage({
      type: "fetchMcpRegistry",
      search: mcpCatalogFilter,
    });
  }

  function renderMcp() {
    const list = el("mcpList");
    if (!list) return;
    list.innerHTML = "";
    if (!mcpServers.length) {
      const empty = document.createElement("div");
      empty.className = "hint";
      empty.textContent = i18n("set.mcp.none_installed");
      list.appendChild(empty);
    } else {
      const selectedName = (input("mcpName")?.value || "").trim().toLowerCase();
      mcpServers.forEach((s) => {
        const row = document.createElement("div");
        row.className =
          "mcp-installed-row" +
          (mcpConfigureOpen && selectedName && String(s.name || "").toLowerCase() === selectedName
            ? " active"
            : "");

        const main = document.createElement("button");
        main.type = "button";
        main.className = "mcp-installed-row-main";
        const title = document.createElement("strong");
        title.textContent = s.name;
        main.appendChild(title);
        const meta = document.createElement("span");
        meta.className =
          "mcp-installed-meta" +
          (s.disabled ? "" : s.status === "error" ? " err" : s.status === "running" ? " ok" : "");
        meta.textContent = mcpStatusLabel(s);
        if (s.error) meta.title = s.error;
        main.appendChild(meta);
        main.addEventListener("click", () => fillMcpForm(s));
        row.appendChild(main);

        const del = document.createElement("button");
        del.type = "button";
        del.className = "mcp-row-delete";
        del.title = i18n("set.mcp.remove_server");
        del.setAttribute("aria-label", i18n("set.mcp.remove_named", { name: s.name }));
        del.textContent = "×";
        del.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          const name = String(s.name || "").trim();
          if (!name) return;
          showError("");
          openMcpConfigure(false);
          mcpIsNewCustom = false;
          vscode.postMessage({ type: "deleteMCP", name });
        });
        row.appendChild(del);

        const toggle = document.createElement("label");
        toggle.className = "mcp-switch";
        toggle.title = i18n(s.disabled ? "set.mcp.enable" : "set.mcp.disable");
        const box = document.createElement("input");
        box.type = "checkbox";
        box.checked = !Boolean(s.disabled);
        box.addEventListener("click", (ev) => ev.stopPropagation());
        box.addEventListener("change", () => {
          const name = String(s.name || "").trim();
          if (!name) return;
          showError("");
          vscode.postMessage({
            type: "setMCPDisabled",
            name,
            disabled: !box.checked,
          });
        });
        const ui = document.createElement("span");
        ui.className = "mcp-switch-ui";
        ui.setAttribute("aria-hidden", "true");
        toggle.appendChild(box);
        toggle.appendChild(ui);
        toggle.addEventListener("click", (ev) => ev.stopPropagation());
        row.appendChild(toggle);

        list.appendChild(row);
      });
    }
    if (mcpConfigureOpen) {
      const cur = findInstalledMcp(input("mcpName")?.value || "");
      if (cur) {
        const enabled = /** @type {HTMLInputElement | null} */ (el("mcpEnabled"));
        if (enabled) enabled.checked = !Boolean(cur.disabled);
        if (Array.isArray(cur.tools) && cur.tools.length) {
          mcpDraftTools = cur.tools.slice();
        }
        const sub = el("mcpCfgSub");
        if (sub) sub.textContent = mcpStatusLabel(cur);
        updateMcpDeleteVisibility(cur);
        if (!mcpToolsLoading) renderMcpToolsList(cur);
      } else if (!mcpIsNewCustom) {
        openMcpConfigure(false);
      }
    }
    renderMcpCatalog();
  }

  function mcpFormPayload() {
    const enabled = /** @type {HTMLInputElement | null} */ (el("mcpEnabled"));
    const name = input("mcpName")?.value || "";
    const existing = findInstalledMcp(name);
    return {
      name,
      command: input("mcpCommand")?.value || "",
      env: mcpEnvFrom(area("mcpEnv")?.value || ""),
      allowed_tools: collectAllowedTools(),
      call_timeout_s: Number(existing?.call_timeout_s) || 0,
      disabled: enabled ? !enabled.checked : false,
    };
  }

  document.querySelectorAll(".mcp-tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      setMcpTab(/** @type {"browse" | "installed"} */ (btn.getAttribute("data-mcp-tab") || "browse"));
    });
  });

  input("mcpCatalogSearch")?.addEventListener("input", () => {
    mcpCatalogFilter = input("mcpCatalogSearch")?.value || "";
    if (mcpSearchTimer) clearTimeout(mcpSearchTimer);
    mcpSearchTimer = window.setTimeout(() => {
      requestMcpRegistry();
    }, 350);
  });

  el("mcpCatalogPrev")?.addEventListener("click", () => {
    if (mcpCatalogPage <= 0) return;
    mcpCatalogPage -= 1;
    renderMcpCatalog();
  });

  el("mcpCatalogNext")?.addEventListener("click", () => {
    const pages = Math.max(1, Math.ceil(filteredMcpEntries().length / MCP_PAGE_SIZE) || 1);
    if (mcpCatalogPage >= pages - 1) return;
    mcpCatalogPage += 1;
    renderMcpCatalog();
  });

  el("mcpAddCustom")?.addEventListener("click", () => {
    clearMcpForm();
    const out = el("mcpTestOut");
    if (out) out.textContent = i18n("set.mcp.enter_command_done");
    input("mcpName")?.focus();
  });

  el("mcpCfgClose")?.addEventListener("click", () => {
    openMcpConfigure(false);
    mcpIsNewCustom = false;
    renderMcp();
  });

  el("mcpConfigure")?.addEventListener("click", (ev) => {
    if (ev.target === el("mcpConfigure")) {
      openMcpConfigure(false);
      mcpIsNewCustom = false;
      renderMcp();
    }
  });

  el("mcpEnabled")?.addEventListener("change", () => {
    const name = input("mcpName")?.value?.trim();
    const enabled = /** @type {HTMLInputElement | null} */ (el("mcpEnabled"));
    if (!name || mcpIsNewCustom || !enabled) return;
    showError("");
    vscode.postMessage({
      type: "setMCPDisabled",
      name,
      disabled: !enabled.checked,
    });
  });

  el("saveMCP")?.addEventListener("click", () => {
    showError("");
    const payload = mcpFormPayload();
    if (!payload.allowed_tools) {
      showError(i18n("set.mcp.none_allowed"));
      return;
    }
    openMcpConfigure(false);
    mcpIsNewCustom = false;
    vscode.postMessage({ type: "upsertMCP", ...payload });
  });

  el("deleteMCP")?.addEventListener("click", (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    const name = input("mcpName")?.value?.trim();
    if (!name) return;
    showError("");
    openMcpConfigure(false);
    mcpIsNewCustom = false;
    vscode.postMessage({ type: "deleteMCP", name });
  });

  el("reloadMCP")?.addEventListener("click", () => {
    showError("");
    requestMcpToolsProbe(true);
  });
  window.addEventListener("message", (event) => {
    const msg = event.data;
    if (!msg || typeof msg !== "object") return;
    if (msg.type === "error") {
      // An empty message is the host taking its note back, not an error.
      showError(msg.message || "");
      return;
    }
    if (msg.type === "toast") {
      const kind = msg.kind === "error" || msg.kind === "info" ? msg.kind : "ok";
      toast(msg.key ? i18n(msg.key, msg.params) : msg.message || "", kind);
      return;
    }
    if (msg.type === "modelPicked" && input("model") && msg.model) {
      input("model").value = msg.model;
      return;
    }
    if (msg.type === "mcpTestResult") {
      const r = msg.result || {};
      if (!mcpToolsLoading || r.name !== mcpToolsAsked) return; // of a form that is not open any more
      mcpToolsLoading = false;
      const out = el("mcpTestOut");
      if (out) {
        const found = (r.tools || []).length;
        out.textContent = r.ok
          ? i18n(found === 1 ? "set.mcp.test_ok_one" : "set.mcp.test_ok_n", {
              elapsed: r.elapsed,
              n: found,
            })
          : i18n("set.mcp.test_failed", { detail: r.error || i18n("set.mcp.unknown") });
      }
      if (r.ok && Array.isArray(r.tools)) {
        mcpDraftTools = r.tools.slice();
        const cur = findInstalledMcp(input("mcpName")?.value || "");
        renderMcpToolsList(
          cur || {
            allowed_tools: [],
          }
        );
        const sub = el("mcpCfgSub");
        if (sub && mcpConfigureOpen) {
          const n = mcpDraftTools.length;
          sub.textContent = i18n(n === 1 ? "set.mcp.tool_one" : "set.mcp.tool_n", { n });
        }
      } else {
        renderMcpToolsList(findInstalledMcp(input("mcpName")?.value || ""));
      }
      return;
    }
    if (msg.type === "mcpCatalogBusy") {
      mcpCatalogBusy = Boolean(msg.busy);
      if (msg.prefetching !== undefined) mcpCatalogPrefetching = Boolean(msg.prefetching);
      if (msg.error) mcpCatalogError = String(msg.error);
      updateMcpCatalogStatus();
      return;
    }
    if (msg.type === "mcpCatalog") {
      const catalog = msg.catalog || {};
      const incoming = Array.isArray(catalog.entries) ? catalog.entries : [];
      if (msg.append && !msg.replace) {
        const seen = new Set((mcpCatalog.entries || []).map((e) => String(e.id || e.name || "").toLowerCase()));
        const merged = (mcpCatalog.entries || []).slice();
        incoming.forEach((e) => {
          const key = String(e.id || e.name || "").toLowerCase();
          if (!key || seen.has(key)) return;
          seen.add(key);
          merged.push(e);
        });
        mcpCatalog = { ...catalog, entries: merged };
      } else {
        mcpCatalog = { ...catalog, entries: incoming };
      }
      mcpCatalogNextCursor = catalog.nextCursor || "";
      mcpCatalogSource = catalog.source || "registry";
      mcpCatalogError = catalog.error || "";
      mcpCatalogPrefetching = Boolean(catalog.prefetching);
      mcpCatalogBusy = Boolean(catalog.prefetching);
      renderMcpCatalog();
      return;
    }
    if (msg.type === "indexBusy") {
      const out = el("indexActionOut");
      if (out) out.textContent = msg.busy ? msg.message || i18n("turn.working") : "";
      return;
    }
    if (msg.type === "indexActionResult") {
      const out = el("indexActionOut");
      if (out) {
        if (msg.action === "embed" && msg.result) {
          const r = msg.result;
          out.textContent = i18n("set.index.embed_result", {
            embedded: r.embedded,
            total: r.total,
            remaining: r.remaining,
            elapsed: r.elapsed,
          });
        } else if (msg.action === "rebuild" && msg.graph) {
          const g = msg.graph;
          out.textContent = i18n("set.index.graph_result", {
            files: g.files,
            nodes: g.nodes,
            edges: g.edges,
          });
        }
      }
      return;
    }
    if (msg.type === "modelsBusy") {
      const status = el("modelsStatus");
      if (status && msg.busy) status.textContent = msg.message || i18n("set.models.loading");
      if (!msg.busy) renderModels(); // they are here, or they are not to be had
      return;
    }
    if (msg.type === "providerCatalog") {
      applyProviderCatalog(msg.catalog, false);
      if (orchestraConfig) {
        sanitizeOrchestraRoles();
        renderOrchestra();
      }
      return;
    }
    if (msg.type === "state") return handleState(msg);
    return;
  });

  /** @param {any} msg */
  function handleState(msg) {
    workspaceRoot = msg.workspaceRoot || ".";
    const llm = msg.llm || {};
    const ext = msg.extension || {};
    const prompt = msg.prompt || {};
    const index = msg.index || {};

    if (input("binaryPath")) input("binaryPath").value = ext.binaryPath || "";
    if (input("projectRoot")) input("projectRoot").value = ext.projectRoot || "";

    applyProviderCatalog(msg.providerCatalog, true);
    if (input("promptFamily")) input("promptFamily").value = llm.promptFamily || prompt.promptFamily || "";
    if (input("temperature")) input("temperature").value = String(llm.temperature ?? 0);
    if (input("maxTokens")) input("maxTokens").value = llm.maxTokens ? String(llm.maxTokens) : "";
    if (input("timeoutS")) input("timeoutS").value = String(llm.timeoutS ?? 0);
    if (input("multimodal")) input("multimodal").checked = Boolean(llm.multimodal);

    if (area("excludeDirs")) {
      area("excludeDirs").value = Array.isArray(index.excludeDirs)
        ? index.excludeDirs.join("\n")
        : "";
    }
    if (input("contextLimitKB")) input("contextLimitKB").value = String(index.contextLimitKB ?? 0);
    if (input("limitsMaxFiles")) {
      input("limitsMaxFiles").value = index.limits?.max_files ? String(index.limits.max_files) : "";
    }
    const emb = index.embed || {};
    if (input("embedBatchSize")) input("embedBatchSize").value = emb.batch_size ? String(emb.batch_size) : "";
    const sem = /** @type {HTMLInputElement | null} */ (el("semanticAutoExplore"));
    if (sem) sem.checked = emb.semantic_auto_explore !== false;
    graphUIPort = index.graphUIPort || 6061;
    renderIndexStats(index);

    if (area("systemPrompt")) area("systemPrompt").value = prompt.content || "";
    agents = (msg.agents && msg.agents.agents) || [];
    agentAvailableTools =
      (msg.agents && Array.isArray(msg.agents.availableTools) && msg.agents.availableTools) ||
      (msg.agents && Array.isArray(msg.agents.available_tools) && msg.agents.available_tools) ||
      agentAvailableTools;
    mcpServers = (msg.mcp && msg.mcp.servers) || [];
    skills = msg.skills || [];
    if (msg.mcpCatalog && Array.isArray(msg.mcpCatalog.entries)) {
      mcpCatalog = msg.mcpCatalog;
      mcpCatalogNextCursor = msg.mcpCatalog.nextCursor || "";
      mcpCatalogSource = msg.mcpCatalog.source || "local";
      mcpCatalogError = msg.mcpCatalog.error || "";
    } else if (typeof window !== "undefined" && window.__ORCH_MCP_CATALOG) {
      mcpCatalog = window.__ORCH_MCP_CATALOG;
      mcpCatalogSource = mcpCatalog.source || "local";
    }
    renderAgents();
    renderMcp();
    renderSkills();
    if (msg.orchestra) {
      orchestraConfig = msg.orchestra;
      const roles = orchestraConfig.roles || [];
      const explicit = roles.map((r) => (r.provider || "").trim()).filter(Boolean);
      const uniq = [...new Set(explicit)];
      if (uniq.length === 1) {
        orchSharedProvider = uniq[0];
      } else {
        orchSharedProvider =
          roles.find((r) => r.provider)?.provider ||
          orchestraConfig.mainProvider ||
          selectedProviderKey ||
          "";
      }
      sanitizeOrchestraRoles();
      renderOrchestra();
    }
    if (msg.navigateSection) {
      navigateToSection(msg.navigateSection);
    }
    showError("");
  }

  /**
   * Redraw the parts of the panel that are built in JS rather than written in
   * the markup. applyStaticI18n() covers the markup; these lists were painted
   * with the previous language and would otherwise sit there until the next
   * state push.
   */
  function repaintTranslatedPanels() {
    renderProviders();
    renderModels();
    renderAgents();
    renderMcp();
    renderSkills();
    renderMcpCatalog();
    if (orchestraConfig) renderOrchestra();
  }

  // The panel is a document of its own and loads its script at the end of the
  // body, so the markup is here: translate it before the first paint rather
  // than waiting for the host's first state message.
  applyUiLanguage();

  vscode.postMessage({ type: "ready" });
})();
