// What the lexer does not know: which name is a type, a constructor, a definition and so on.
const { test, before } = require("node:test");
const assert = require("node:assert");
const { loadGrammar, piecesOf } = require("./grammar.js");

let grammar;
before(async () => { grammar = await loadGrammar(); });

// The scope of a piece of text in some code, without ".rex". The text stands between « and » there.
function scopeOf(marked) {
  const source = marked.replace(/[«»]/g, "");
  const before = marked.slice(0, marked.indexOf("«")).split("\n");
  const at = before.at(-1).length;
  const piece = piecesOf(grammar, source)[before.length - 1].find((p) => p.startIndex <= at && at < p.endIndex);
  const text = marked.slice(marked.indexOf("«") + 1, marked.indexOf("»"));
  const line = source.split("\n")[before.length - 1];
  assert.strictEqual(line.slice(piece.startIndex, piece.endIndex).trim(), text, `the piece is not «${text}» in ${marked}`);
  return piece.scopes.at(-1).replace(/\.rex$/, "").split(" ")[0];
}

const definition = "entity.name.function";
const type = "entity.name.type";
const parameter = "entity.name.type.parameter";
const constructor = "constant.other.constructor";
const module_ = "entity.name.namespace";
const property = "variable.other.property";
const plain = "variable.other";

const cases = {
  "a signature": [
    ["«double» : Int -> Int", definition],
    ["double : «Int» -> Int", type],
    ["first : [«a»] -> Maybe a", parameter],
    ["shape : S.«Shape» -> Int", type],
    ["shape : «S».Shape -> Int", module_],
    ["export external «spawn» : (Pid a -> b) -> Pid a", definition],
    ["export «external» spawn : (Pid a -> b) -> Pid a", "storage.modifier"],
    ["«platform» now : () -> Int", "storage.modifier"],
  ],
  "a signature that goes on in the next line": [
    ["long :\n    Int\n    -> «String»\nlong n = Foo", type],
    ["long :\n    Int\nlong n = «Foo»", constructor],
  ],
  "a signature in a let ends with it": [
    ["f x =\n    let\n        g : Int -> «Int»\n        g y = Just y\n    in g", type],
    ["f x =\n    let\n        g : Int -> Int\n        g y = «Just» y\n    in g", constructor],
    ["    let same : a -> «Bool»\n        same y = True y", type],
    ["    let same : a -> Bool\n        same y = «True» y", constructor],
  ],
  "a definition": [
    ["«double» x = x * 2", definition],
    ["export «double» x = x * 2", definition],
    ["export\n«double» x = x * 2", definition],
    ["double x = «triple» x", plain],
    ["main _ =\n    let «go» n (a, b) = n\n    in go 1", definition],
    ["main _ =\n    let rec\n        «go» n = n\n    in go 1", definition],
    ["test \"x\" =\n    assert («go» 1 == 2)", plain],
    ["f x =\n    «go» x == 2", plain],
  ],
  "a type": [
    ["type «Shape» = Circle Float | Dot", type],
    ["type Shape = «Circle» Float | Dot", constructor],
    ["type Shape = Circle «Float» | Dot", type],
    ["type Shape = Circle Float | «Dot»", constructor],
    ["type Shape =\n    | «Circle» Float\n    | Dot", constructor],
    ["type Shape\n    = «Circle» Float", constructor],
    ["type Box «a» = Box a", parameter],
    ["type alias Name = «String»", type],
    ["type alias Row = [(«String», Int)]", type],
    ["type P = { «name» : String, age : Int }", property],
    ["type P = {\n    name : String,\n    «age» : Int\n}", property],
    ["type P = { name : «String», age : Int }", type],
    ["type P = {\n    name : String\n}\nx = «Just» 1", constructor],
    ["export opaque type «Token» = Token String", type],
    ["export external type «Pid» a", type],
  ],
  "a trait and an impl": [
    ["trait «Show» a where\n    show : a -> String", type],
    ["trait Show a where\n    «show» : a -> String", definition],
    ["impl Show (List «a») where\n    show xs = join xs", parameter],
    ["impl «Show» Int where\n    show x = Foo", type],
    ["impl Show Int where\n    show x = «Foo»", constructor],
  ],
  "an import": [
    ["import «Std»:List (map)", module_],
    ["import Std:«List» (map)", module_],
    ["import db:Db.«Rows» as R", module_],
    ["import Std:List as «L»", module_],
    ["import Std:List «as» L", "keyword.control.import"],
    ["import Std:Maybe («Maybe», Just)", type],
    ["import Std:List (\n    «map»\n)", plain],
    ["import Utils\nx = «Just» 1", constructor],
    ["test \"x\" =\n    import Std:List (map)\n    assert («Just» 1 == y)", constructor],
  ],
  "an expression": [
    ["x = «List».map f", module_],
    ["x = List.«map» f", definition],
    ["x = A.«Click» 1", constructor],
    ["x = «Card»:decode text", type],
    ["x = Card:«decode» text", definition],
    ["x = model.«user».name", property],
    ["x = model.user.«name»", property],
    ["x = Person { «name» = \"A\", age = 3 }", property],
    ["x = { p | «age» = 3 }", property],
    ["x = «todo» \"later\"", "support.function"],
    ["f x =\n    match x\n        when «Just» y ->\n            y", constructor],
    ["x = \"a ${«f» y}\"", plain],
    ["x = \"a\\«\\n»\"".replace("\\«", "«"), "constant.character.escape"],
    ["x = \"«\\q»\"", "invalid.illegal.escape"],
    ["x = «html»`<p>${y}</p>`", "entity.name.function.tag"],
  ],
  "a comment": [
    ["-- | «Text»\n-- more\nx = 1".replace("| «Text»", "«| Text»"), "comment.block.documentation"],
    ["-- | Text\n«-- more»\nx = 1", "comment.block.documentation"],
    ["-- | Text\n-- more\n«x» = 1", definition],
    ["x = 1 -- «one»", "comment.line.double-dash"],
  ],
};

for (const [name, list] of Object.entries(cases)) {
  test(name, () => {
    for (const [code, scope] of list) assert.strictEqual(scopeOf(code), scope, code);
  });
}
