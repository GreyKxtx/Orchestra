// The chat's edit cards (media/chat-src/04-diff-tools.js) for the tests: whose
// diff a card shows and how many lines it counts. The fragment is evaluated in
// a vm context with the page's state it reads.
import * as fs from "node:fs";
import * as path from "node:path";
import * as vm from "node:vm";

const srcDir = path.join(__dirname, "..", "..", "media", "chat-src");

export interface FileDiff {
  path: string;
  before?: string;
  after?: string;
}

/** An edit card on the page: the call's own path, and its diff if it has one. */
export interface Card {
  path: string;
  before?: string;
  after?: string;
}

const ctx = vm.createContext({});
vm.runInContext(
  `let pendingState = { diff: [], ops: [] };
   let appliedDiffs = [];
   let toolBlocks = new Map();
   ${fs.readFileSync(path.join(srcDir, "04-diff-tools.js"), "utf8")}
   function setPage(pending, applied, cards) {
     pendingState = { diff: pending, ops: [] };
     appliedDiffs = applied;
     toolBlocks = new Map(cards.map((c, i) => [String(i), {
       classList: { contains: (n) => n === "kind-write" },
       dataset: { filePath: c.path, diffBefore: c.before, diffAfter: c.after },
     }]));
   }`,
  ctx
);

const call = <T>(fn: string, ...args: unknown[]): T => {
  ctx.args = args;
  // Copied out: an object of the other context is not deepEqual to one of ours.
  const out = vm.runInContext(`JSON.stringify(${fn}(...args) ?? null)`, ctx, { timeout: 3000 }) as string;
  return JSON.parse(out) as T;
};

/** The diff the page would show for a file, given what it knows. */
export function diffFor(
  file: string,
  page: { pending?: FileDiff[]; applied?: FileDiff[]; cards?: Card[] }
): FileDiff | null {
  ctx.args = [page.pending ?? [], page.applied ?? [], page.cards ?? []];
  vm.runInContext("setPage(...args)", ctx);
  return call<FileDiff | null>("findDiffForPath", file);
}

export const diffStats = (before: string, after: string): { add: number; del: number } =>
  call("countDiffStats", before, after);

export const diffRows = (before: string, after: string): Array<{ type: string; left?: string; right?: string }> =>
  call("alignDiffLines", before, after);

export const callOutcome = (result: string): string => call("toolCallOutcome", result);
