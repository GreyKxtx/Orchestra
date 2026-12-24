import { spawn } from "child_process";
import * as fs from "fs";
import * as path from "path";
import * as vscode from "vscode";
import type { CoreSession } from "../coreSession";
import { resolveBinaryPath, resolveProjectRoot } from "../coreSession";
import { t, UI_LANGUAGES, type UiLang } from "../i18n";
import { mapLocalCatalog } from "../shared/mcpCatalog";
import { SettingsHost } from "../shared/settingsHost";
import {
  enrichFeaturedVersions,
  fetchMcpRegistryCatalog,
  mergeMcpEntries,
  type McpCatalogEntry,
  type McpCatalogPayload,
} from "./mcpRegistry";

type PostFn = (msg: Record<string, unknown>) => void;

type McpCatalogFile = { version?: number; entries?: unknown[] };

function loadMcpCatalogFile(extensionUri: vscode.Uri): McpCatalogFile {
  try {
    const file = path.join(extensionUri.fsPath, "media", "mcp-catalog.json");
    const raw = fs.readFileSync(file, "utf8");
    const parsed = JSON.parse(raw) as McpCatalogFile;
    if (parsed && Array.isArray(parsed.entries)) {
      return parsed;
    }
  } catch {
    // fall through
  }
  return { version: 1, entries: [] };
}

/**
 * The language the panel should speak, as the panel wants it: a language id,
 * or "" for "follow the environment". The panel is a webview, so its
 * navigator.language is the editor's display language — which is exactly what
 * `auto` means, and why this hands the empty string over rather than resolving
 * it here.
 */
function settingsLanguage(): string {
  const raw = vscode.workspace.getConfiguration("orchestra").get<string>("language") || "auto";
  return raw === "auto" ? "" : raw;
}

/**
 * The panel's markup, shared with the web UI, which wraps the same file in its
 * own shell (ui/web/scripts/bundle-settings-web.mjs). Kept out of this file so
 * the two hosts cannot drift; the leading comment is stripped so what this
 * emits is unchanged.
 */
function loadSettingsBody(extensionUri: vscode.Uri): string {
  const file = path.join(extensionUri.fsPath, "media", "settings-body.html");
  return fs
    .readFileSync(file, "utf8")
    .replace(/^<!--[\s\S]*?-->\s*/, "")
    .trimEnd();
}

/**
 * The settings panel in the editor: its page, and what only the editor can do
 * for it. What it reads and saves in the core is SettingsHost, shared with the
 * web UI.
 */
export class SettingsView {
  private readonly extensionUri: vscode.Uri;
  private readonly host: SettingsHost;
  private post: PostFn = () => undefined;
  /** Section to open when settings webview loads (e.g. orchestra). Cleared after first pushState. */
  pendingSection = "general";
  private registryFetchSeq = 0;

  constructor(session: CoreSession, extensionUri: vscode.Uri) {
    this.extensionUri = extensionUri;
    this.host = new SettingsHost(() => session.settings, {
      post: (msg) => this.post(msg),
      subject: () => "",
      about: async () => {
        const cfg = vscode.workspace.getConfiguration("orchestra");
        return {
          workspaceRoot: this.workspaceRootPath(),
          extension: {
            binaryPath: cfg.get<string>("binaryPath") || "",
            projectRoot: cfg.get<string>("projectRoot") || "",
          },
          mcpEntries: this.featuredLocalEntries(),
        };
      },
      section: () => {
        const section = this.pendingSection;
        this.pendingSection = "";
        return section;
      },
      saveGeneral: async (msg) => {
        const cfg = vscode.workspace.getConfiguration("orchestra");
        for (const key of ["binaryPath", "projectRoot"]) {
          await cfg.update(key, String(msg[key] || "").trim(), vscode.ConfigurationTarget.Workspace);
        }
      },
      mayRemove: async (server) =>
        (await vscode.window.showWarningMessage(
          t("settings.mcp_remove", { name: server }),
          { modal: true },
          t("settings.mcp_remove_yes")
        )) === t("settings.mcp_remove_yes"),
    });
  }

  bindPost(post: PostFn): void {
    this.post = post;
  }

  getHtml(webview: vscode.Webview): string {
    const v = String(Date.now());
    const tokensUri = webview
      .asWebviewUri(vscode.Uri.joinPath(this.extensionUri, "media", "tokens.css"))
      .with({ query: `v=${v}` });
    const styleUri = webview
      .asWebviewUri(vscode.Uri.joinPath(this.extensionUri, "media", "settings.css"))
      .with({ query: `v=${v}` });
    const scriptUri = webview
      .asWebviewUri(vscode.Uri.joinPath(this.extensionUri, "media", "settings.bundle.js"))
      .with({ query: `v=${v}` });
    const iconBaseUri = webview.asWebviewUri(
      vscode.Uri.joinPath(this.extensionUri, "media", "provider-icons")
    );
    const nonce = getNonce();
    const csp = [
      `default-src 'none'`,
      `style-src ${webview.cspSource}`,
      `script-src 'nonce-${nonce}'`,
      `img-src ${webview.cspSource} https: data:`,
      `font-src ${webview.cspSource}`,
    ].join("; ");

    const settingsBody = loadSettingsBody(this.extensionUri);
    const localCatalog = {
      version: 1,
      entries: mapLocalCatalog(loadMcpCatalogFile(this.extensionUri)),
      source: "local" as const,
    };

    return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta http-equiv="Content-Security-Policy" content="${csp}" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <link rel="stylesheet" href="${tokensUri}" />
  <link rel="stylesheet" href="${styleUri}" />
  <script nonce="${nonce}">window.__ORCH_ICON_BASE=${JSON.stringify(String(iconBaseUri).replace(/\/?$/, "/"))};window.__ORCH_ICON_V=${JSON.stringify(v)};window.__ORCH_MCP_CATALOG=${JSON.stringify(localCatalog)};window.__ORCH_LANG=${JSON.stringify(settingsLanguage())};</script>
  <title>Orchestra Settings</title>
</head>
<body>
  ${settingsBody}
  <script nonce="${nonce}" src="${scriptUri}"></script>
</body>
</html>`;
  }

  async pushState(): Promise<void> {
    await this.host.push();
    void this.pullMcpRegistry({ search: "" });
  }

  private workspaceRootPath(): string {
    return vscode.workspace.workspaceFolders?.[0]?.uri.fsPath || "";
  }

  private featuredLocalEntries(workspaceRoot?: string): McpCatalogEntry[] {
    return mapLocalCatalog(loadMcpCatalogFile(this.extensionUri), workspaceRoot || this.workspaceRootPath());
  }

  private async pullMcpRegistry(opts: {
    search?: string;
  }): Promise<void> {
    const seq = ++this.registryFetchSeq;
    const search = String(opts.search || "").trim();
    const workspaceRoot = this.workspaceRootPath();
    const featured = search ? [] : this.featuredLocalEntries(workspaceRoot);

    this.post({
      type: "mcpCatalogBusy",
      busy: true,
      message: search ? `Searching registry for “${search}”…` : "Loading MCP Registry…",
      prefetching: true,
    });

    let cursor: string | undefined;
    let remoteAll: McpCatalogEntry[] = [];
    let source: McpCatalogPayload["source"] = search ? "registry" : "mixed";
    let lastError = "";

    try {
      // Pull every page in batches; UI paginates locally by 20.
      for (let page = 0; page < 80; page++) {
        const remote = await fetchMcpRegistryCatalog({
          search,
          cursor,
          limit: 100,
          workspaceRoot,
        });
        if (seq !== this.registryFetchSeq) {
          return;
        }
        remoteAll = mergeMcpEntries(remoteAll, remote.entries);
        const entries = search
          ? remoteAll
          : mergeMcpEntries(enrichFeaturedVersions(featured, remoteAll), remoteAll);
        source = search ? "registry" : "mixed";
        this.post({
          type: "mcpCatalog",
          catalog: {
            version: 1,
            entries,
            nextCursor: remote.nextCursor,
            source,
            search,
            prefetching: Boolean(remote.nextCursor),
            loadedCount: entries.length,
          } satisfies McpCatalogPayload,
          replace: true,
        });
        cursor = remote.nextCursor || undefined;
        if (!cursor) {
          break;
        }
      }
    } catch (err) {
      if (seq !== this.registryFetchSeq) {
        return;
      }
      lastError = err instanceof Error ? err.message : String(err);
      if (!remoteAll.length) {
        this.post({
          type: "mcpCatalog",
          catalog: {
            version: 1,
            entries: featured,
            source: featured.length ? "local" : "registry",
            search,
            error: lastError,
            prefetching: false,
            loadedCount: featured.length,
          } satisfies McpCatalogPayload,
          replace: true,
        });
      } else {
        this.post({
          type: "mcpCatalogBusy",
          busy: false,
          error: lastError,
          prefetching: false,
        });
      }
    } finally {
      if (seq === this.registryFetchSeq) {
        this.post({
          type: "mcpCatalogBusy",
          busy: false,
          prefetching: false,
          error: lastError || undefined,
        });
      }
    }
  }

  /** Does what the panel asks. */
  async handleMessage(raw: unknown): Promise<void> {
    if (!raw || typeof raw !== "object") {
      return;
    }
    const msg = raw as { type?: string; [k: string]: unknown };
    try {
      switch (msg.type) {
        case "ready":
        case "reload":
          await this.pushState();
          return;
        case "setLanguage": {
          // The panel translated itself already; this makes the choice stick and
          // lets the chat window hear about it through the configuration change.
          // Global, not workspace: a language is about the reader, not the project.
          const lang = String(msg.lang || "");
          await vscode.workspace
            .getConfiguration("orchestra")
            .update("language", UI_LANGUAGES.includes(lang as UiLang) ? lang : "auto", vscode.ConfigurationTarget.Global);
          return;
        }
        case "openExternal": {
          const url = String(msg.url || "").trim();
          if (/^https?:\/\//.test(url)) {
            await vscode.env.openExternal(vscode.Uri.parse(url));
          }
          return;
        }
        case "fetchMcpRegistry":
          await this.pullMcpRegistry({ search: String(msg.search || "") });
          return;
        case "openGraphViewer":
          await this.openGraphViewer(Number(msg.port) || 6061);
          return;
        default:
          await this.host.handle(msg);
      }
    } catch (err) {
      this.post({ type: "error", message: err instanceof Error ? err.message : String(err) });
    }
  }

  private async openGraphViewer(port: number): Promise<void> {
    const root = await resolveProjectRoot();
    const child = spawn(resolveBinaryPath(root, this.extensionUri.fsPath), ["ckg-ui", "-p", String(port)], {
      cwd: root,
      detached: true,
      stdio: "ignore",
      windowsHide: true,
    });
    child.unref();
    await vscode.env.openExternal(vscode.Uri.parse(`http://127.0.0.1:${port}`));
  }
}

function getNonce(): string {
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";
  let out = "";
  for (let i = 0; i < 32; i++) {
    out += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return out;
}

