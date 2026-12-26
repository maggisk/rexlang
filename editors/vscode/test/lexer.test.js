// The grammar has to see the same words, numbers, strings and comments as the lexer of the compiler, in every Rex file
// of the repository. REX_FILES can name other directories, with a colon between them.
const { test } = require("node:test");
const assert = require("node:assert");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const { loadGrammar, piecesOf } = require("./grammar.js");

const repository = path.join(__dirname, "../../..");
const generated = new Set(["node_modules", "rex_modules", "dist"]);

function rexFiles(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(dir, entry.name);
    if (entry.isDirectory()) return generated.has(entry.name) || entry.name.startsWith(".") ? [] : rexFiles(file);
    return entry.name.endsWith(".rex") ? [file] : [];
  });
}

// What a piece is, from the code that it is in: a string around ${...} does not count
function kindOf(scopes) {
  const inside = scopes.slice(scopes.findLastIndex((scope) => scope.startsWith("meta.embedded")) + 1);
  const has = (start) => inside.some((scope) => scope.startsWith(start));
  if (has("comment")) return "comment";
  if (has("punctuation.definition.string")) return "quote";
  if (has("entity.name.function.tag")) return "tag";
  if (has("string")) return "string";
  if (has("constant.numeric")) return "number";
  if (has("constant.language.boolean")) return "bool";
  if (has("keyword.operator")) return "operator";
  if (has("keyword") || has("storage")) return "keyword";
  if (has("punctuation")) return "punctuation";
  return "name";
}

function expected(kind) {
  if (kind === "int" || kind === "float") return ["number"];
  if (kind === "string" || kind === "interp") return ["quote"];
  if (kind === "taginterp") return ["tag"];
  if (kind === "bool") return ["bool"];
  if (kind === "ident") return ["name"];
  return /^[a-z]/.test(kind) ? ["keyword"] : ["operator", "punctuation"];
}

// Where the grammar and the lexer do not agree, as text
function differences(grammar, file, tokens) {
  const source = fs.readFileSync(file, "utf8");
  const lines = source.split(/\r?\n/);
  const pieces = piecesOf(grammar, source);
  // The lexer counts characters, and JavaScript halves of some
  const index = (line, col) => [...lines[line - 1]].slice(0, col - 1).join("").length;
  const kindAt = (line, at) => kindOf(pieces[line - 1].find((p) => p.startIndex <= at && at < p.endIndex).scopes);
  const wrong = [];
  const covered = lines.map((line) => new Uint8Array(line.length));
  for (const t of tokens) {
    const start = index(t.Line, t.Col);
    const end = index(t.EndLine, t.EndCol);
    for (let line = t.Line; line <= t.EndLine; line++) {
      covered[line - 1].fill(1, line === t.Line ? start : 0, line === t.EndLine ? end : undefined);
    }
    const wanted = expected(t.Kind);
    const complain = (at, got) => wrong.push(`${file}:${t.Line}: ${t.Kind} is ${got} in ${lines[at - 1]}`);
    const isText = ["string", "interp", "taginterp"].includes(t.Kind);
    if (isText) {
      if (!wanted.includes(kindAt(t.Line, start))) complain(t.Line, kindAt(t.Line, start));
      if (kindAt(t.EndLine, end - 1) !== "quote") complain(t.EndLine, `${kindAt(t.EndLine, end - 1)} at its end`);
      continue;
    }
    for (let at = start; at < end; at++) {
      const got = kindAt(t.Line, at);
      // The word platform is a name for the lexer
      if (!wanted.includes(got) && !(lines[t.Line - 1].slice(start, end) === "platform" && got === "keyword")) {
        complain(t.Line, got);
        break;
      }
    }
  }
  // What is no token is a comment or space
  lines.forEach((line, i) => {
    const at = [...line].findIndex((_, j) => !covered[i][j] && /\S/.test(line[j] ?? " "));
    if (at >= 0 && kindAt(i + 1, at) !== "comment") wrong.push(`${file}:${i + 1}: a comment is ${kindAt(i + 1, at)} in ${line}`);
  });
  return wrong;
}

test("the grammar agrees with the lexer about every Rex file", async () => {
  const grammar = await loadGrammar();
  const dirs = process.env.REX_FILES?.split(":") ?? [repository];
  const files = dirs.flatMap((dir) => rexFiles(path.resolve(dir)));
  const output = execFileSync("go", ["run", "./editors/vscode/test/tokens"], {
    cwd: repository, input: files.join("\n"), maxBuffer: 1 << 30,
  });
  const readable = JSON.parse(output).filter((file) => file.Tokens);
  assert.ok(readable.length > files.length / 2, `the lexer reads only ${readable.length} of ${files.length} files`);
  const wrong = readable.flatMap((file) => differences(grammar, file.Path, file.Tokens));
  assert.deepStrictEqual(wrong.slice(0, 20), [], `${wrong.length} differences in ${readable.length} files`);
});
