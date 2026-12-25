import { execSync, spawn } from "node:child_process";

export async function page(address: string): Promise<string> {
  const answer = await fetch(address, { signal: AbortSignal.timeout(10_000) });
  return answer.text();
}

export function head(): string {
  return execSync("git rev-parse HEAD", { timeout: 5000 }).toString();
}

export function helper() {
  return spawn("helper", []);
}

export function word(text: string): string | undefined {
  return /\w+/.exec(text)?.[0];
}
