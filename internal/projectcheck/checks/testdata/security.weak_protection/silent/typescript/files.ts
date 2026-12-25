import crypto from "crypto";
import fs from "fs";
import https from "https";

export function fingerprint(name: string): string {
  return crypto.createHash("md5").update(fs.readFileSync(name)).digest("hex");
}

export function backoff(n: number): number {
  return n * 1000 + Math.random() * 1000;
}

export const agent = new https.Agent({ rejectUnauthorized: true });
