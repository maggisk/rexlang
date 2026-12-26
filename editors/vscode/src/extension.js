// Starts the language server, which is a part of the rex command. The colours come from syntaxes/ and need no code.
const fs = require("node:fs");
const os = require("node:os");
const vscode = require("vscode");
const { LanguageClient } = require("vscode-languageclient/node");
const { findRex } = require("./find.js");

let client;
// Starting and stopping take time, so each waits for the one before
let last = Promise.resolve();

function isProgram(file) {
  try {
    fs.accessSync(file, fs.constants.X_OK);
    return fs.statSync(file).isFile();
  } catch {
    return false;
  }
}

async function start() {
  const setting = vscode.workspace.getConfiguration("rex").get("path");
  const command = findRex(setting, process.env, os.homedir(), isProgram);
  if (!command) {
    complain(setting ? `There is no program at ${setting}, which is the setting rex.path.` : "The rex command was not found. Install it, or say where it is in the setting rex.path.");
    return;
  }
  const starting = new LanguageClient("rex", "Rex", { command, args: ["lsp"] }, { documentSelector: [{ language: "rex" }] });
  try {
    await starting.start();
    client = starting;
  } catch (error) {
    complain(`${command} lsp does not start: ${error.message}`);
  }
}

// Nobody has to answer this before the rest goes on
async function complain(message) {
  const open = "Open Settings";
  if ((await vscode.window.showErrorMessage(message, open)) === open) {
    vscode.commands.executeCommand("workbench.action.openSettings", "rex.path");
  }
}

async function stop() {
  const running = client;
  client = undefined;
  await running?.stop();
}

function restart() {
  last = last.then(stop).catch(console.error).then(start);
  return last;
}

function activate(context) {
  context.subscriptions.push(
    vscode.commands.registerCommand("rex.restart", restart),
    vscode.workspace.onDidChangeConfiguration((event) => {
      if (event.affectsConfiguration("rex.path")) restart();
    }),
  );
  return restart();
}

function deactivate() {
  last = last.then(stop);
  return last;
}

module.exports = { activate, deactivate };
