/**
 * Minimal "vscode" module stub so pure-logic tests can run under `node --test`
 * outside the extension host (the real module only exists inside VS Code).
 * Import this file BEFORE any module that does `import * as vscode from "vscode"`.
 */
import Module = require("module");

class Position {
  constructor(
    public readonly line: number,
    public readonly character: number
  ) {}
}

class Range {
  public readonly start: Position;
  public readonly end: Position;
  constructor(startLine: number, startCharacter: number, endLine: number, endCharacter: number) {
    this.start = new Position(startLine, startCharacter);
    this.end = new Position(endLine, endCharacter);
  }
}

class ThemeColor {
  constructor(public readonly id: string) {}
}

class Uri {
  readonly scheme = "file";
  private constructor(public readonly fsPath: string) {}
  static file(p: string): Uri {
    return new Uri(p);
  }
  static joinPath(base: Uri, ...parts: string[]): Uri {
    return new Uri([base.fsPath, ...parts].join("/"));
  }
  toString(): string {
    return "file://" + this.fsPath;
  }
}

/** Nobody is there to pick anything: every dialog is dismissed. */
const dismissed = async (): Promise<undefined> => undefined;

// Enough of the host to construct a ChatPanel over a CoreSession: no folder is
// open, no setting is set, and what is shown to the person goes nowhere.
const stub = {
  Position,
  Range,
  ThemeColor,
  Uri,
  ViewColumn: { Active: -1, Beside: -2, One: 1 },
  env: { language: "en" },
  commands: { executeCommand: dismissed },
  workspace: {
    workspaceFolders: undefined,
    textDocuments: [],
    getConfiguration: () => ({ get: () => undefined }),
    onDidChangeConfiguration: () => ({ dispose() {} }),
  },
  window: {
    showInformationMessage: dismissed,
    showWarningMessage: dismissed,
    showErrorMessage: dismissed,
  },
};

type LoadFn = (request: string, parent: unknown, isMain: boolean) => unknown;
const loader = Module as unknown as { _load: LoadFn };
const originalLoad = loader._load;
loader._load = function (request: string, parent: unknown, isMain: boolean): unknown {
  if (request === "vscode") {
    return stub;
  }
  return originalLoad.call(this, request, parent, isMain);
};
