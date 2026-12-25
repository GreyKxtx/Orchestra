import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import test from "node:test";
import type { AgentEventParams, ExecChunkPayload, HostToWebview } from "../protocol/events";
import type { RawUIMessage } from "./savedChat";
import { TurnRecord } from "./turnRecord";

interface Fixture {
  turn_id: string;
  cases: Array<{
    name: string;
    events: Array<{ method: string; params: AgentEventParams & ExecChunkPayload }>;
    finish: { error?: string; cancelled?: boolean };
    rows: RawUIMessage[];
  }>;
}

// The script the core's recorder, the TUI and the web page are tested with.
const fixture = JSON.parse(
  fs.readFileSync(path.join(__dirname, "..", "..", "..", "..", "internal", "uimodel", "testdata", "turns.json"), "utf8")
) as Fixture;

type Part = [kind: string, text: string, more?: string];

/** What the page has on screen after these messages, part by part. */
function drawn(msgs: HostToWebview[]): Part[] {
  const parts: Array<Part & { step?: number; id?: string }> = [];
  let step = 0;
  for (const m of msgs) {
    const last = parts[parts.length - 1];
    switch (m.type) {
      case "deltaSync":
      case "reasoningDelta": {
        const kind = m.type === "deltaSync" ? "text" : "reasoning";
        if (last?.[0] !== kind || last.step !== step) {
          parts.push(Object.assign([kind, m.content] as Part, { step }));
        } else {
          last[1] = kind === "text" ? m.content : last[1] + m.content;
        }
        break;
      }
      case "stepDone":
        for (let i = parts.length - 1; m.invalid && i >= 0; i--) {
          if (parts[i][0] === "text" && parts[i].step === step) parts.splice(i, 1);
        }
        step++;
        break;
      case "toolBlock": {
        if (m.phase === "start") {
          parts.push(Object.assign(["call", m.toolName, ""] as Part, { id: m.toolCallId }));
          break;
        }
        const call = parts.find((p) => p.id === m.toolCallId);
        assert.ok(call, `a ${m.phase} of a call that is not on screen`);
        if (m.phase === "complete") call[2] = m.content;
        break;
      }
      case "userInterjection":
        parts.push(["user", m.text]);
        break;
      case "turnNotice":
        // The page says each once, and does not say that the model was asked again.
        if (!m.text.includes("empty response") && !parts.some((p) => p[0] === "notice" && p[1] === m.text)) {
          parts.push(["notice", m.text]);
        }
        break;
      default:
        break;
    }
  }
  return parts.map((p) => (p.length === 3 ? [p[0], p[1], p[2]] : [p[0], p[1]]));
}

function saved(rows: RawUIMessage[]): Part[] {
  return rows.flatMap((m) => {
    if (m.role !== "assistant") return [["user", m.text || ""] as Part];
    return (m.segments || []).flatMap((s): Part[] => {
      if (s.kind === "tools") return (s.tools || []).map((t) => ["call", t.name || "", t.result || ""]);
      return s.kind === "todos" ? [] : [[s.kind || "", s.text || ""]];
    });
  });
}

for (const c of fixture.cases) {
  test(`the panel draws a turn as the core keeps it: ${c.name}`, () => {
    const turn = new TurnRecord({ text: "do it" });
    const live: HostToWebview[] = [];
    for (const { method, params } of c.events) {
      if (params.scope === "child") continue;
      live.push(...(method === "agent/event" ? turn.event(params) : turn.output(params)));
    }
    live.push(...turn.interrupt());
    if (c.finish.cancelled) live.push(...turn.notice("info", "the turn was stopped"));
    else if (c.finish.error) live.push(...turn.notice("error", c.finish.error));
    assert.deepEqual(drawn(live), saved(c.rows));
    assert.deepEqual(drawn(turn.replay()), saved(c.rows), "drawn again");
  });
}

test("a question gets its place in the session from the turn's first event", () => {
  const turn = new TurnRecord({ text: "do it" });
  const told = turn.event({ type: "turn_started", data: { turn_id: "t1", ui_message_index: 4 } });
  assert.deepEqual(told, [
    { type: "turnNamed", turnId: "t1" },
    { type: "userIndex", echoId: turn.echoId, uiIndex: 4 },
  ]);
  assert.equal(turn.turnId, "t1");
  // Drawn again, the turn is told by the same name before anything of it.
  assert.deepEqual(turn.replay()[0], { type: "turnNamed", turnId: "t1" });
});

test("the pictures a call left are drawn with it, live and again", () => {
  const rec = new TurnRecord({ text: "q" });
  const attachments = [{ path: ".orchestra/attachments/shot-1.png", mime: "image/png" }];
  const ev = { tool_call_id: "c1", tool_call_name: "browser.screenshot" } as AgentEventParams;
  rec.event({ ...ev, type: "tool_call_start" });
  const live = rec.event({ ...ev, type: "tool_call_completed", content: "saved", attachments });
  for (const list of [live, rec.replay()]) {
    const done = list.find((m) => m.type === "toolBlock" && m.phase === "complete") as { attachments?: unknown };
    assert.deepEqual(done.attachments, attachments);
  }
});
