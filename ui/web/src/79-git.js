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
