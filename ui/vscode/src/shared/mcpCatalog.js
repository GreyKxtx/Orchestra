// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/** @typedef {import("../chat/mcpRegistry").McpCatalogEntry} McpCatalogEntry */

/**
 * The bundled catalogue of MCP servers (media/mcp-catalog.json) as the settings
 * panel lists it, with ${workspaceRoot} in the commands filled in.
 * @param {{entries?: unknown[]} | null | undefined} file @param {string=} workspaceRoot
 * @returns {McpCatalogEntry[]}
 */
function mapLocalCatalog(file, workspaceRoot) {
  /** @type {any[]} */
  const entries = Array.isArray(file?.entries) ? file.entries : [];
  return entries
    .filter((e) => String(e?.id || e?.name || "").trim())
    .map((e) => {
      const id = String(e.id || e.name).trim();
      const command = String(e.command || "").replace(/\$\{workspaceRoot\}/g, () => workspaceRoot || ".");
      const tags = ["featured", String(e.category || "").toLowerCase(), e.envRequired ? "needs-key" : "", "stdio"];
      return {
        id,
        name: String(e.name || id),
        title: String(e.title || e.name || id),
        description: String(e.description || ""),
        category: String(e.category || "Local"),
        command,
        env: Array.isArray(e.env) ? e.env.map(String) : [],
        envRequired: Boolean(e.envRequired),
        homepage: e.homepage ? String(e.homepage) : undefined,
        icon: e.icon ? String(e.icon) : undefined,
        tags: Array.isArray(e.tags) ? e.tags.map(String) : [...new Set(tags.map((t) => t.trim()).filter(Boolean))],
        version: e.version ? String(e.version) : undefined,
        installable: e.installable !== false && Boolean(command),
        source: /** @type {const} */ ("local"),
      };
    });
}

module.exports = { mapLocalCatalog };
