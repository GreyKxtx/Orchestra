import { execSync } from "node:child_process";

export async function page(address: string): Promise<string> {
  const answer = await fetch(address);
  return answer.text();
}

export function head(): string {
  return execSync("git rev-parse HEAD").toString();
}
