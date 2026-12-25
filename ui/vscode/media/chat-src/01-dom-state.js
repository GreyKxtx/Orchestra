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

