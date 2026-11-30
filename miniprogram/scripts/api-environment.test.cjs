const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const ts = require("typescript");

function base(envVersion, productionCandidate = true, fail = false) {
  const source = fs.readFileSync("config.ts", "utf8")
    .replace("const PRODUCTION_CANDIDATE = true", `const PRODUCTION_CANDIDATE = ${productionCandidate}`);
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS } }).outputText;
  const module = { exports: {} };
  const wx = { getAccountInfoSync() { if (fail) throw new Error("unavailable"); return { miniProgram: { envVersion } }; } };
  Function("module", "exports", "wx", code)(module, module.exports, wx);
  return module.exports.API_BASE;
}

test("production candidate is locked to production in every WeChat state", () => {
  assert.equal(base("release"), "https://mbygkj.com");
  assert.equal(base("trial"), "https://mbygkj.com");
  assert.equal(base("develop"), "https://mbygkj.com");
  assert.equal(base(undefined, true, true), "https://mbygkj.com");
});

test("explicit test target uses test except for an actual release", () => {
  assert.equal(base("trial", false), "http://106.15.92.153:8088");
  assert.equal(base("develop", false), "http://106.15.92.153:8088");
  assert.equal(base("release", false), "https://mbygkj.com");
  assert.equal(base(undefined, false, true), "http://106.15.92.153:8088");
});
