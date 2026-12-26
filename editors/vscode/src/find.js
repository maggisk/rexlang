const path = require("node:path");

// findRex returns the path of the rex command, or undefined. isProgram says whether there is a program at a path.
function findRex(setting, env, home, isProgram) {
  if (setting) {
    const file = setting.replace(/^~(?=[/\\])/, home);
    return isProgram(file) ? file : undefined;
  }
  const dirs = (env.PATH ?? "").split(path.delimiter).filter(Boolean);
  // Where go install puts programs
  if (env.GOBIN) dirs.push(env.GOBIN);
  if (env.GOPATH) dirs.push(...env.GOPATH.split(path.delimiter).map((dir) => path.join(dir, "bin")));
  dirs.push(path.join(home, "go", "bin"));
  const name = process.platform === "win32" ? "rex.exe" : "rex";
  return dirs.map((dir) => path.join(dir, name)).find(isProgram);
}

module.exports = { findRex };
