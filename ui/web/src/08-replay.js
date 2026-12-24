  // Stop before any workspace, socket, permission or terminal code starts.
  // This document owns a private instance of the same transcript and timeline.
  if (demoFrame) {
    runAgentReplay();
    return;
  }

  function openAgentReplay() {
    if (document.querySelector(".studio-player")) return;
    if (document.getElementById("app").dataset.view === "browser") setView("chat");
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
    };
    modal.onclick = e => { if (e.target === modal) modal.close(); };
    modal.showModal();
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
