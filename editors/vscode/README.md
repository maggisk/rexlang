# Rex for VS Code

Colours for [Rex](https://github.com/maggisk/rexlang), and everything that `rex lsp` can do: mistakes while you write, types and doc comments under the cursor, go to definition, all uses of a name (Shift+F12), rename (F2), completion, an outline and formatting.

A new name goes into all files of the project, for both targets. The project must not have mistakes, because otherwise nobody knows all uses. A new name that would break something, or mean something else somewhere, is refused with the reason. The text that `show` and JSON have for a type also changes when a constructor or field gets another name, so data that was saved before may not fit any more.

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
