# TUI chat segments (chronological parts)

Assistant turns store **chronological segments** (Claude Code / OpenCode parts model), not a fixed stack of Reasoning → all tools → Text → notices-at-bottom.

## Model

```go
type Segment struct {
  Kind  // reasoning | text | tools | notice
  Text  string
  Tools []ToolBlock // contiguous tool run
  NoticeKind SystemKind // only for notice
}
```

One user turn = one `Message` (footer / Ctrl+T / Ctrl+R unchanged). Inside: ordered `Segments`.

## Event mapping

| Event | Effect |
|-------|--------|
| `reasoning_delta` | append / open `SegmentReasoning` |
| `message_delta` | append / open `SegmentText` |
| `tool_call_start` | append / open `SegmentTools` |
| `recoverable_error` / compact | append `SegmentNotice` **in place** (not footer dump) |
| `recoverable_error` "LLM stream cut off mid-answer…" | the step's text is taken back first, as with `invalid`; a call begun is `skipped` |
| `step_done` `invalid` | the step's text is taken back: the model says it again |
| `step_done` ≠ final | **no truncate** — mid-step text stays; a call begun and not run is `skipped` |
| `user_message` | the answer so far ends; the message is a row; the answer goes on in the next one |
| the turn ends | `Finish`: calls still running are `interrupted`, an error or a stop is a notice |

The mapping is `uimodel.TurnRecorder`: the core keeps the rows with it as the turn runs, and the TUI draws the same rows from the same events (`internal/uimodel/testdata/turns.json` is the fixture the core, the TUI and the web are held to).

## Persist

Session schema **v3**: `ui_messages[].segments`. Flat `text` / `reasoning` / `tool_blocks` / `notices` kept as projections for older readers. Load synthesizes segments from flat fields when `segments` is empty (old order). Flat `notices` without `kind=notice` segments are migrated onto the end of the segment list.

## Code

- `internal/uimodel/recorder.go`, `segment.go`
- `ui/tui/state/session.go`
- `ui/tui/view/message_assistant.go`, `notice.go`
- `internal/uimodel/convert.go`, `internal/sessionfile`
