const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const ts = require("typescript");

function base(envVersion, version = "", fail = false) {
  const source = fs.readFileSync("config.ts", "utf8");
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS } }).outputText;
  const module = { exports: {} };
  const wx = { getAccountInfoSync() { if (fail) throw new Error("unavailable"); return { miniProgram: { envVersion, version } }; } };
  Function("module", "exports", "wx", code)(module, module.exports, wx);
  return module.exports.API_BASE;
}

test("1.x uses production in review states; 0.x and local development use test", () => {
  assert.equal(base("release"), "https://mbygkj.com");
  assert.equal(base("trial", "1.0.7"), "https://mbygkj.com");
  assert.equal(base("develop", "1.0.7"), "https://mbygkj.com");
  assert.equal(base(undefined, "1.0.7"), "https://mbygkj.com");
  assert.equal(base("trial", "0.1.1"), "http://106.15.92.153:8088");
  assert.equal(base("develop", ""), "http://106.15.92.153:8088");
  assert.equal(base(undefined, "", true), "http://106.15.92.153:8088");
});
