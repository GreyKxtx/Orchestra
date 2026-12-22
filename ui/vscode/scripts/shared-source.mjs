// The files under src/shared run in three places: the extension imports them,
// and the chat's and the web page's bundles carry them. In a bundle everything
// is one scope, so a file goes in without its export line, and indented like
// the fragments around it: that is how the checks tell what is top level.

import fs from "fs";
import path from "path";
import { fileURLToPath } from "url";

export const sharedDir = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "src", "shared");

/** @param {string} name a file of src/shared @returns {string} */
export function sharedSource(name) {
  const src = fs.readFileSync(path.join(sharedDir, name), "utf8");
  const body = src.replace(/^module\.exports = \{[^}]*\};\s*$/m, "");
  if (body === src || /^\s*(import|export)\b|\brequire\(/m.test(body)) {
    throw new Error(`src/shared/${name}: one module.exports = { … } at the end, and no imports`);
  }
  return body.replace(/^(?=.)/gm, "  ");
}
