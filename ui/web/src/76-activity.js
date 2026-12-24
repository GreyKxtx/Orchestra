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
