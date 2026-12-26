const { test } = require("node:test");
const assert = require("node:assert");
const { findRex } = require("../src/find.js");

const there = (...files) => (file) => files.includes(file);
const mac = { PATH: "/usr/bin:/opt/bin" };

test("rex is found on the PATH first", () => {
  assert.strictEqual(findRex("", mac, "/home/a", there("/opt/bin/rex", "/home/a/go/bin/rex")), "/opt/bin/rex");
});

test("an editor often does not know the PATH of the shell, so the place of go install counts too", () => {
  assert.strictEqual(findRex("", mac, "/home/a", there("/home/a/go/bin/rex")), "/home/a/go/bin/rex");
  assert.strictEqual(findRex("", { GOPATH: "/g" }, "/home/a", there("/g/bin/rex")), "/g/bin/rex");
  assert.strictEqual(findRex("", { GOBIN: "/b", GOPATH: "/g" }, "/home/a", there("/b/rex", "/g/bin/rex")), "/b/rex");
});

test("the setting wins, and is an error if there is nothing", () => {
  assert.strictEqual(findRex("~/rexlang/rex", mac, "/home/a", there("/home/a/rexlang/rex", "/opt/bin/rex")), "/home/a/rexlang/rex");
  assert.strictEqual(findRex("/no/rex", mac, "/home/a", there("/opt/bin/rex")), undefined);
});

test("no rex", () => {
  assert.strictEqual(findRex("", mac, "/home/a", there()), undefined);
  assert.strictEqual(findRex("", {}, "/home/a", there()), undefined);
});
