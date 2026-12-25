import assert from "node:assert/strict";
import test from "node:test";
import { mapLocalCatalog } from "../shared/mcpCatalog";

test("mapLocalCatalog expands workspaceRoot and marks featured", () => {
  const entries = mapLocalCatalog(
    {
      entries: [
        {
          id: "filesystem",
          name: "filesystem",
          title: "Filesystem",
          description: "files",
          category: "Local",
          command: "npx -y @modelcontextprotocol/server-filesystem ${workspaceRoot}",
          env: [],
        },
      ],
    },
    "C:/proj"
  );
  assert.equal(entries.length, 1);
  assert.ok(entries[0]?.command.includes("C:/proj"));
  assert.ok(entries[0]?.tags.includes("featured"));
  assert.equal(entries[0]?.installable, true);
});

test("mapLocalCatalog says of an address that this panel cannot add it, and keeps what the plugins page shows", () => {
  const [far, near] = mapLocalCatalog({
    entries: [
      { id: "far", url: "https://far.example/mcp", bearer: "FAR_TOKEN", group: "dev", publisher: "Example" },
      { id: "near", command: "npx near", env: ["KEY="], keys: ["KEY"], envRequired: true, group: "data" },
    ],
  });
  assert.equal(far?.installable, false);
  assert.deepEqual([far?.url, far?.bearer, far?.group, far?.publisher], ["https://far.example/mcp", "FAR_TOKEN", "dev", "Example"]);
  assert.ok(far?.tags.includes("remote"));
  assert.equal(near?.installable, true);
  assert.deepEqual([near?.keys, near?.env, near?.category], [["KEY"], ["KEY="], "Databases"]);
});
