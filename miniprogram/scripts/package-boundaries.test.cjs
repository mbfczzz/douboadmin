const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

// A tiny app: main pages a, b; subpackages c and d; an independent one v.
function app(files) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "boundaries-"));
  const all = {
    "app.json": JSON.stringify({ pages: ["pages/a/index"], subpackages: [{ root: "pages/c", pages: ["index"] }, { root: "pages/d", pages: ["index"] }, { root: "v", independent: true, pages: ["p/index"] }] }),
    "utils/shared.ts": "export const x = 1;",
    "pages/c/rules.ts": "export const y = 2; export type T = number;",
    "pages/c/pic.jpg": "x",
    ...files,
  };
  for (const [rel, text] of Object.entries(all)) {
    fs.mkdirSync(path.dirname(path.join(root, rel)), { recursive: true });
    fs.writeFileSync(path.join(root, rel), text);
  }
  return root;
}

test("code, includes, styles, components and pictures may not cross subpackages", async () => {
  const { packageBoundaryErrors } = await import("./package-boundaries.mjs");
  const ok = app({
    "pages/a/index.ts": 'import { x } from "../../utils/shared";\nimport type { T } from "../c/rules";',
    "pages/c/index.ts": 'import { y } from "./rules";\nimport { x } from "../../utils/shared";',
    "pages/c/index.wxml": '<image src="/pages/c/pic.jpg" />',
    "v/p/index.ts": "Page({});",
  });
  assert.deepEqual(packageBoundaryErrors(ok), [], "main code, type-only and same-package use pass");
  const bad = app({
    "pages/a/index.ts": 'import {\n  y,\n} from "../c/rules";',
    "pages/a/index.wxml": '<image class="x" src="/pages/c/pic.jpg" mode="aspectFill" />',
    "pages/d/index.ts": 'export { y } from "../c/rules";',
    "pages/d/index.json": '{ "usingComponents": { "c-part": "/pages/c/part" } }',
    "pages/c/part.json": "{}",
    "v/p/index.ts": 'import { x } from "../../utils/shared";',
  });
  const errors = packageBoundaryErrors(bad).join("\n");
  assert.match(errors, /pages\/a\/index\.ts uses pages\/c\/rules\.ts/);
  assert.match(errors, /pages\/a\/index\.wxml uses pages\/c\/pic\.jpg/);
  assert.match(errors, /pages\/d\/index\.ts uses pages\/c\/rules\.ts/);
  assert.match(errors, /pages\/d\/index\.json uses pages\/c\/part\.json/);
  assert.match(errors, /v\/p\/index\.ts \(independent subpackage\) uses main-package utils\/shared\.ts/);
});
