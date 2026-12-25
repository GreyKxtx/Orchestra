// Shared: the extension imports this file and the web page's bundle carries it
// (ui/web/scripts/bundle-web.mjs). Plain JavaScript, no imports.

/** @typedef {import("../chat/mcpRegistry").McpCatalogEntry} McpCatalogEntry */

/** What a group is called in the editor's panel, which has no groups of its own. */
const GROUP_NAMES = {
  popular: "Popular",
  dev: "Development",
  data: "Databases",
  web: "Browser and web",
  docs: "Documents",
  design: "Design",
  watch: "Monitoring",
};

/** @param {any} v @returns {string | undefined} */
const textOf = (v) => (v ? String(v) : undefined);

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
      const category = String(e.category || /** @type {Record<string, string>} */ (GROUP_NAMES)[e.group] || "Local");
      const tags = ["featured", category.toLowerCase(), e.envRequired ? "needs-key" : "", command ? "stdio" : "remote"];
      return {
        id,
        name: String(e.name || id),
        title: String(e.title || e.name || id),
        description: String(e.description || ""),
        category,
        command,
        env: Array.isArray(e.env) ? e.env.map(String) : [],
        envRequired: Boolean(e.envRequired),
        homepage: e.homepage ? String(e.homepage) : undefined,
        icon: e.icon ? String(e.icon) : undefined,
        tags: Array.isArray(e.tags) ? e.tags.map(String) : [...new Set(tags.map((t) => t.trim()).filter(Boolean))],
        version: e.version ? String(e.version) : undefined,
        installable: e.installable !== false && Boolean(command),
        source: /** @type {const} */ ("local"),
        // What the web client's plugins page shows of an entry before it is added.
        group: textOf(e.group),
        publisher: textOf(e.publisher),
        descriptions: e.descriptions,
        can: e.can,
        note: e.note,
        mark: textOf(e.mark),
        url: textOf(e.url),
        bearer: textOf(e.bearer),
        oauth: Boolean(e.oauth),
        keys: Array.isArray(e.keys) ? e.keys.map(String) : [],
      };
    });
}

module.exports = { mapLocalCatalog };
