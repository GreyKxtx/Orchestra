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
