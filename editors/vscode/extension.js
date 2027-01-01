// Tricks for VS Code. No npm dependencies: this file speaks just
// enough LSP (JSON-RPC over stdio) to `tricks lsp` itself and
// wires diagnostics, completion, hover, formatting and quick
// fixes into the VS Code API.
"use strict";

const vscode = require("vscode");
const { spawn } = require("child_process");

let client = null;
let diagnostics = null;
// Raw server diagnostics by URI, so code actions can send the
// diagnostic (with its quick-fix data) back to the server.
const rawDiagnostics = new Map();

class LspClient {
  constructor(command, output) {
    this.output = output;
    this.nextId = 1;
    this.pending = new Map();
    this.buffer = Buffer.alloc(0);
    this.process = spawn(command, ["lsp"], { shell: false });
    this.process.stdout.on("data", (chunk) => this.onData(chunk));
    this.process.stderr.on("data", (chunk) =>
      output.append("[tricks lsp] " + chunk.toString()));
    this.process.on("error", (err) => {
      output.appendLine("Could not start tricks lsp: " + err.message);
      vscode.window.showErrorMessage(
        "Tricks: could not start `" + command + " lsp`. " +
        "Install Tricks or set tricks.path in settings.");
    });
    this.process.on("exit", (code) => {
      output.appendLine("tricks lsp exited with code " + code);
      for (const { reject } of this.pending.values()) {
        reject(new Error("tricks lsp exited"));
      }
      this.pending.clear();
    });
  }

  onData(chunk) {
    this.buffer = Buffer.concat([this.buffer, chunk]);
    for (;;) {
      const headerEnd = this.buffer.indexOf("\r\n\r\n");
      if (headerEnd < 0) return;
      const header = this.buffer.slice(0, headerEnd).toString();
      const match = /Content-Length:\s*(\d+)/i.exec(header);
      if (!match) return;
      const length = parseInt(match[1], 10);
      const start = headerEnd + 4;
      if (this.buffer.length < start + length) return;
      const body = this.buffer.slice(start, start + length).toString();
      this.buffer = this.buffer.slice(start + length);
      let message;
      try {
        message = JSON.parse(body);
      } catch {
        continue;
      }
      if (message.id !== undefined && this.pending.has(message.id)) {
        const { resolve, reject } = this.pending.get(message.id);
        this.pending.delete(message.id);
        if (message.error) reject(new Error(message.error.message));
        else resolve(message.result);
      } else if (message.method === "textDocument/publishDiagnostics") {
        applyDiagnostics(message.params);
      }
    }
  }

  send(message) {
    const body = JSON.stringify(message);
    this.process.stdin.write(
      "Content-Length: " + Buffer.byteLength(body) + "\r\n\r\n" + body);
  }

  request(method, params) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.send({ jsonrpc: "2.0", id, method, params });
    });
  }

  notify(method, params) {
    this.send({ jsonrpc: "2.0", method, params });
  }

  async stop() {
    try {
      await this.request("shutdown", null);
      this.notify("exit", null);
    } catch {
      // Server already gone.
    }
    this.process.kill();
  }
}

function toRange(range) {
  return new vscode.Range(
    range.start.line, range.start.character,
    range.end.line, range.end.character);
}

function applyDiagnostics(params) {
  const uri = vscode.Uri.parse(params.uri);
  rawDiagnostics.set(params.uri, params.diagnostics || []);
  const converted = (params.diagnostics || []).map((d) => {
    const diagnostic = new vscode.Diagnostic(
      toRange(d.range),
      d.message,
      d.severity === 2
        ? vscode.DiagnosticSeverity.Warning
        : vscode.DiagnosticSeverity.Error);
    diagnostic.source = d.source || "tricks";
    return diagnostic;
  });
  diagnostics.set(uri, converted);
}

function isTricks(document) {
  return document && document.languageId === "tricks";
}

function didOpen(document) {
  if (!client || !isTricks(document)) return;
  client.notify("textDocument/didOpen", {
    textDocument: {
      uri: document.uri.toString(),
      languageId: "tricks",
      version: document.version,
      text: document.getText(),
    },
  });
}

async function start(context) {
  const output = vscode.window.createOutputChannel("Tricks");
  context.subscriptions.push(output);
  const command = vscode.workspace.getConfiguration("tricks").get("path") || "tricks";
  client = new LspClient(command, output);
  try {
    await client.request("initialize", {
      processId: process.pid,
      rootUri: vscode.workspace.workspaceFolders &&
        vscode.workspace.workspaceFolders[0]
        ? vscode.workspace.workspaceFolders[0].uri.toString()
        : null,
      capabilities: {},
    });
    client.notify("initialized", {});
  } catch (err) {
    output.appendLine("tricks lsp initialize failed: " + err.message);
    return;
  }
  for (const document of vscode.workspace.textDocuments) {
    didOpen(document);
  }
}

async function activate(context) {
  diagnostics = vscode.languages.createDiagnosticCollection("tricks");
  context.subscriptions.push(diagnostics);

  context.subscriptions.push(
    vscode.commands.registerCommand("tricks.restartServer", async () => {
      if (client) await client.stop();
      await start(context);
    }),
    vscode.workspace.onDidOpenTextDocument(didOpen),
    vscode.workspace.onDidChangeTextDocument((event) => {
      if (!client || !isTricks(event.document)) return;
      client.notify("textDocument/didChange", {
        textDocument: {
          uri: event.document.uri.toString(),
          version: event.document.version,
        },
        contentChanges: [{ text: event.document.getText() }],
      });
    }),
    vscode.workspace.onDidCloseTextDocument((document) => {
      if (!client || !isTricks(document)) return;
      client.notify("textDocument/didClose", {
        textDocument: { uri: document.uri.toString() },
      });
      diagnostics.delete(document.uri);
    }),
    vscode.languages.registerCompletionItemProvider("tricks", {
      async provideCompletionItems(document, position) {
        if (!client) return [];
        const items = await client.request("textDocument/completion", {
          textDocument: { uri: document.uri.toString() },
          position: { line: position.line, character: position.character },
        }).catch(() => []);
        return (items || []).map((item) => {
          const completion = new vscode.CompletionItem(
            item.label, item.kind);
          completion.detail = item.detail;
          if (item.insertText) {
            completion.insertText = item.insertTextFormat === 2
              ? new vscode.SnippetString(item.insertText)
              : item.insertText;
          }
          return completion;
        });
      },
    }, "."),
    vscode.languages.registerHoverProvider("tricks", {
      async provideHover(document, position) {
        if (!client) return null;
        const hover = await client.request("textDocument/hover", {
          textDocument: { uri: document.uri.toString() },
          position: { line: position.line, character: position.character },
        }).catch(() => null);
        if (!hover || !hover.contents) return null;
        return new vscode.Hover(
          new vscode.MarkdownString(hover.contents.value));
      },
    }),
    vscode.languages.registerDocumentFormattingEditProvider("tricks", {
      async provideDocumentFormattingEdits(document) {
        if (!client) return [];
        const edits = await client.request("textDocument/formatting", {
          textDocument: { uri: document.uri.toString() },
          options: { tabSize: 4, insertSpaces: true },
        }).catch(() => []);
        return (edits || []).map((edit) =>
          vscode.TextEdit.replace(toRange(edit.range), edit.newText));
      },
    }),
    vscode.languages.registerCodeActionsProvider("tricks", {
      async provideCodeActions(document, range, context) {
        if (!client) return [];
        const uri = document.uri.toString();
        const raw = (rawDiagnostics.get(uri) || []).filter((d) =>
          context.diagnostics.some((vd) =>
            vd.range.start.line === d.range.start.line &&
            vd.message === d.message));
        if (raw.length === 0) return [];
        const actions = await client.request("textDocument/codeAction", {
          textDocument: { uri },
          range: {
            start: { line: range.start.line, character: range.start.character },
            end: { line: range.end.line, character: range.end.character },
          },
          context: { diagnostics: raw },
        }).catch(() => []);
        return (actions || []).map((action) => {
          const codeAction = new vscode.CodeAction(
            action.title, vscode.CodeActionKind.QuickFix);
          const edit = new vscode.WorkspaceEdit();
          const changes = (action.edit && action.edit.changes) || {};
          for (const [editUri, edits] of Object.entries(changes)) {
            for (const e of edits) {
              edit.replace(
                vscode.Uri.parse(editUri), toRange(e.range), e.newText);
            }
          }
          codeAction.edit = edit;
          return codeAction;
        });
      },
    }, { providedCodeActionKinds: [vscode.CodeActionKind.QuickFix] }),
  );

  await start(context);
}

async function deactivate() {
  if (client) await client.stop();
  client = null;
}

module.exports = { activate, deactivate };
