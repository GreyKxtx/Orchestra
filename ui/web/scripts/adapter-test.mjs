// Tests the browser adapter without a browser: every file of tests/, in one
// process, so the whole of it has one summary and one exit code.
//
// Each file covers one part of the client and runs on its own as well; what
// they share is tests/harness.mjs. A new file is picked up by its name.
//
// Run: node ui/web/scripts/adapter-test.mjs

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const dir = path.join(path.dirname(fileURLToPath(import.meta.url)), "tests");
const files = fs.readdirSync(dir).filter((name) => name.endsWith(".test.mjs")).sort();
if (files.length === 0) {
  throw new Error("no *.test.mjs in " + dir);
}
for (const name of files) {
  await import(pathToFileURL(path.join(dir, name)).href);
}
