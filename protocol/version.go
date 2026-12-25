package protocol

// Versioning for the vNext JSON contract.
//
// These values are part of the stable client↔core contract.
const (
	// ProtocolVersion is the version of JSON-RPC methods / schemas.
	// v3: added agent-level streaming events (tool_call_completed, step_done,
	//     pending_ops, recoverable_error) and bidirectional permission/request.
	// v4: added workflow.list, workflow.run, skill.list, skill.invoke methods
	//     plus workflow/stage_start / workflow/stage_done notification events.
	// v6: unified session schema v2; session.start(session_id?), session.get,
	// session.list, session.ui_sync for TUI↔core session unification.
	// v7: session.rewind — truncate UI + LLM history to a user checkpoint.
	// v8: runtime.set_model / runtime.list_models; core.health exposes model/provider.
	// v9: mcp.list/upsert/delete/set_disabled/test; agents.list/upsert/delete;
	//     runtime.get_system_prompt / runtime.set_system_prompt; configure_llm.prompt_family.
	// v10: index.status / index.configure / index.rebuild / index.embed (CKG graph + embeddings).
	// v11: runtime.list_providers — catalog + named providers with optional /models probe.
	// v12: agent/event child scope fields (scope, task_id, parent_tool_call_id,
	//      subagent_type) and child_started / child_done lifecycle events.
	// v13: attachments[] on agent.run and session.message; UIMessage.attachments.
	// v14: session.fork — branch from a user checkpoint without destroying the
	//      original; session.search — full-text search across saved sessions.
	// v15: `/ws` — WebSocket transport (bidirectional JSON-RPC, one JSON message
	//      per frame, no LSP framing on the wire). Served by `orchestra web`.
	//      No method changes.
	// v16: session.trajectory — the append-only per-session event log
	//      (.orchestra/sessions/<id>.events.jsonl) read back as {recorded,
	//      events[]}. The on-disk session schema is unchanged and stays at v4.
	//      Also added agent/event type "context_estimate": a byte-derived
	//      prompt-context estimate, distinct from provider-reported
	//      "step_usage" — the two must never be summed or substituted for
	//      one another, and only step_usage may be recorded as measured spend.
	// v17: index.graph — the code knowledge graph as the UI's Graph view draws
	//      it, at file level (folders, files, weighted file-to-file relations)
	//      or symbol level; attachments.store — a client without a filesystem
	//      of its own (browser, desktop web view) hands the core a file's bytes
	//      and gets back an attachment under <workspace>/.orchestra/attachments
	//      to send with session.message.
	// v18: index.graph also answers with `stats` (the index.status counter set:
	//      files, nodes, edges, funcs, types, tests, langs) so the Graph view
	//      can show them beside the picture; index.outline — one file's indexed
	//      symbols with the first lines of each symbol's source.
	// v19: agent.run and session.message take allow_browser — the turn, its
	//      subagents and its skills get browser.* tools (not under the fast
	//      profile). tool.call answers browser.* with ExecDenied.
	// v20: session.discard_pending takes paths[] and answers with
	//      remaining_ops[], mirroring session.apply_pending — rejecting one
	//      file of a turn no longer means rejecting all of them.
	// v21: agent.run and session.message take browser_panel — the turn's
	//      browser.* act on the browser view the client itself has open,
	//      through the new server-initiated request "browser/call", instead
	//      of on a browser the core starts. A client that does not answer
	//      that request must not send the flag.
	// v22: workspace trust — workspace.trust_status and workspace.trust
	//      (revoke?: bool). A workspace's own machine-level settings (MCP
	//      servers, hooks, lsp.servers, exec/web consent, permission allow
	//      rules, auth commands, a project endpoint that would receive the
	//      user's key) take effect only once trusted. session.start refuses a
	//      session_id that is not a plain name (InvalidParams).
	// v23: agent.run takes resume (a run_id, or "last") and continues a run
	//      its core did not finish from the run's checkpoint
	//      (.orchestra/runs/<run_id>.checkpoint.json); the result carries
	//      run_id.
	// v24: initialize takes min_protocol_version and answers with the
	//      negotiated protocol_version and the core's capabilities (the
	//      methods, notifications and requests it serves); tools_version is
	//      informational; core.health carries min_protocol_version. The
	//      contract itself — every params, result and event — is protocol/wire.
	// v25: session.message takes resume and continues a turn its core did not
	//      finish from the turn's checkpoint; the result carries turn_id.
	// v26: session.interject hands a message to the session's running turn,
	//      which takes it at its next step; agent/event user_message says it
	//      reached the model.
	// v27: the core records a session's answers. agent/event turn_started says
	//      where the turn's message is in ui_messages; ui_messages rows carry
	//      turn_id and session.get running_turn_id; session.ui_sync merges a
	//      client's own rows and leaves the conversation alone, so a client
	//      that still sends the whole chat changes nothing. pending_ops and
	//      session.get.pending name the turn's own edits (turn_paths);
	//      permission/request and question/ask say whose turn asks
	//      (session_id, turn_id).
	// v28: project.check gives the project's state by criterion with one list
	//      of findings, and project.accept marks one as meant.
	// v29: the desktop workspace. session.set_meta names, pins and archives a
	//      chat; a session.list row says pinned, archived, status and
	//      has_pending; question/ask says kind: "plan" for plan_exit.
	//      git.commit through tool.call takes only: the files in add and
	//      nothing else that is staged. The breakdown of context_estimate
	//      names the parts of the history (files, commands, web, summary,
	//      messages, once conversation) and project_doc and memory (once
	//      rules).
	//      session.message takes access: ask | auto | full, and
	//      permission/request asks what the level leaves to the person with
	//      kind: "risk", naming the subagent that asks (agent, task_id).
	//      skill.invoke and workflow.run take access too.
	//      $/cancelRequest comes from the core too: nobody waits any more for
	//      the answer to a request it made.
	//      index.status and index.configure answer limits and
	//      embed under the config's own names (they arrived under Go's), and
	//      runtime.configure_orchestra reads default_tier without tier rows and
	//      keeps the embeddings' endpoint while their model stays.
	//      runtime.get_orchestra names the configured tiers, and a settings
	//      change that would itself leave the config invalid is refused with
	//      the reason.
	//      The project map: index.graph gives folder_links, other_files and
	//      each file node's lines, bytes and language, and its meta keys are
	//      English words; index.outline takes a symbol and returns its whole
	//      text, and a symbol has complexity; index.search finds functions and
	//      types by name.
	//      A command's tool_call_completed carries its result as JSON that
	//      parses, stdout and stderr up to 16 KiB together, where it had the
	//      first 256 bytes of it. A chat keeps 4 KiB of that output.
	//      A chat has a model of its own: session.message takes provider, model
	//      and reasoning_effort, session.get answers model_choice, a listed
	//      model says what is known of it, and the event provider_switched
	//      names the fallback that took over.
	ProtocolVersion = 29

	// MinProtocolVersion is the oldest protocol version this core still
	// speaks. initialize picks the newest version both sides speak, so a
	// client and a core one release apart still connect. It moves when a core
	// can no longer serve such a client, not with every version: v27 takes
	// what v25 and v26 clients send.
	MinProtocolVersion = 25

	// OpsVersion is the version of Internal Ops.
	OpsVersion = 1

	// ToolsVersion is the version of tool interfaces (inputs/outputs).
	// v5: added lsp.definition, lsp.references, lsp.hover, lsp.diagnostics, lsp.rename;
	//     added diagnostics field to fs.write and fs.edit responses.
	// v6: added diff.preview tool.
	// v7: added fs.delete, fs.rename; git.status, git.log, git.diff (read, always);
	//     git.commit, git.branch, git.checkout, git.push (write, allowExec-gated).
	// v8: added browser.navigate, browser.snapshot, browser.screenshot, browser.click,
	//     browser.type, browser.fill, browser.select, browser.eval, browser.wait,
	//     browser.close (all allowBrowser-gated).
	// v9: added search.websearch tool.
	// v10: added gh.pr.list, gh.pr.create, gh.pr.view, gh.issue.list, gh.issue.view (allowExec-gated).
	// v11: added unified `task` tool (sync subagent); todowrite accepts `completed` alias;
	//      plan mode uses per-session `.orchestra/plans/<id>.md`.
	// v13: task / task_spawn accept optional `task_type` (Orchestra routing key,
	//      resolved via orchestra_routing.yaml to subagent_type/tier/model).
	// v14: learning stack tools — `lesson_promote`, `playbook_promote`; dept-scoped
	//      `memory_write`; `memory_read` layer `lessons`; hybrid semantic
	//      `memory_search` when embed.model is configured; explore-first spawn
	//      policy for workers; single-approval playbook_promote; child_done
	//      promote suggestion fields for UI.
	// v15: symbols answers start_line/start_col/end_line/end_col, 1-based like
	//      read and the lsp.* tools, instead of a 0-based ops `range`.
	// v16: the agency — send_message, agent_post, task_board (offered when
	//      agency: is on for the turn); task / task_spawn take dept and
	//      depends_on (task_spawn also key), WorkOrder JSON takes depends_on;
	//      task_wait takes task_ids[] and answers {results[], integration};
	//      subagent_type accepts scout and custom agents from agents:;
	//      children delegate along agency.flows down to agency.max_depth.
	// v17: a tool the mode did not offer is refused; final.patches meet the
	//      write rules of the mode (none for modes without write); plan,
	//      architecture and ask at the top level delegate to readers only;
	//      exec.allow judges every command a shell line starts; bash runs
	//      without secret-looking environment variables (exec.env_passthrough
	//      keeps named ones); a top-level final waits for the turn's tasks.
	// v18: task_wait's timeout bounds the wait, not the task: a task still
	//      running then comes back as status still_running and keeps running
	//      (the synchronous task tool still cancels a child it stops waiting
	//      for); task_wait on an already collected task returns its result;
	//      agent.turn_budget caps a turn's tasks, tokens and wall clock; an
	//      identical task is refused while one runs, and after failing twice.
	// v19: added project_check — the project's problems by criterion, worked out
	//      from the code graph without a model (the same list project.check
	//      gives a person).
	ToolsVersion = 19

	// CoreVersion is a human-friendly build/version string.
	CoreVersion = "vnext"
)

// Health is returned by core.health (and /health in HTTP mode).
type Health struct {
	Status          string `json:"status"`
	CoreVersion     string `json:"core_version"`
	ProtocolVersion int    `json:"protocol_version"`
	// MinProtocolVersion is the oldest protocol version the core speaks
	// (ProtocolVersion 24); absent from a core before that.
	MinProtocolVersion int `json:"min_protocol_version,omitempty"`
	OpsVersion         int `json:"ops_version"`
	ToolsVersion       int `json:"tools_version"`

	WorkspaceRoot string `json:"workspace_root,omitempty"`
	ProjectID     string `json:"project_id,omitempty"`
	Model         string `json:"model,omitempty"`
	Provider      string `json:"provider,omitempty"`
	LSPStatus     string `json:"lsp_status,omitempty"` // off | idle | installing | active
	// LSPInstallProgress is set while a language server is being provisioned.
	LSPInstallProgress *LSPInstallProgress `json:"lsp_install_progress,omitempty"`
}

// LSPInstallProgress is download/install status for the TUI status bar.
type LSPInstallProgress struct {
	ID      string `json:"id"`
	Phase   string `json:"phase,omitempty"`
	Percent int    `json:"percent"`
	Message string `json:"message,omitempty"`
}
