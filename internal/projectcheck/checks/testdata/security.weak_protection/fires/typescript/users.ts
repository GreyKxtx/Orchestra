import crypto from "crypto";
import https from "https";

export function save(name: string, password: string): string {
  return name + ":" + crypto.createHash("md5").update(password).digest("hex");
}

export const agent = new https.Agent({ rejectUnauthorized: false });

export function reset(): string {
  const resetToken = Math.random().toString(36).slice(2);
  return resetToken;
}
