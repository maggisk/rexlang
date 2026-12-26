# Rex for VS Code

Colours for [Rex](https://github.com/maggisk/rexlang), and everything that `rex lsp` can do: mistakes while you write, types and doc comments under the cursor, go to definition, completion, an outline and formatting.

It needs the `rex` command, and looks for it on the `PATH` and where `go install` puts programs. If it is somewhere else, say so in the setting `rex.path`. After you install a new `rex`, run "Rex: Restart Language Server".

To format files when they are saved:

```json
"[rex]": { "editor.formatOnSave": true }
```

## Install

It is not in the marketplace yet. With Node.js, in this directory:

```bash
npm ci
npm run package
code --install-extension rexlang.vsix
```

## Working on it

`npm test` compares the grammar with the lexer of the compiler, for every Rex file in the repository, and checks what the lexer does not know, such as which name is a type. `REX_FILES=../../../tea-rex npm test` takes the files of another directory.
