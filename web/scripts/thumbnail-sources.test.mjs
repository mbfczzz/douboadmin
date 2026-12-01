import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import test from "node:test";
import ts from "typescript";

const source = await readFile(
  new URL("../src/components/thumbnail-sources.ts", import.meta.url),
  "utf8",
);
const code = ts.transpileModule(source, {
  compilerOptions: {
    module: ts.ModuleKind.ESNext,
    target: ts.ScriptTarget.ES2022,
  },
}).outputText;
const { sourceIdentity } = await import(
  `data:text/javascript;base64,${Buffer.from(code).toString("base64")}`
);

test("a picture signed again, by OSS or the CDN, keeps its identity; its processing does not", () => {
  const oss = (sig) =>
    `https://b.oss-cn-shanghai.aliyuncs.com/results/r.jpg?x-oss-process=image%2Fresize&x-oss-signature=${sig}`;
  assert.equal(sourceIdentity(oss("a")), sourceIdentity(oss("b")));
  const cdn = (key, process = "image%2Fresize") =>
    `https://cdn.mbygkj.com/results/r.jpg?x-oss-process=${process}&auth_key=${key}`;
  assert.equal(
    sourceIdentity(cdn("1-aa-0-h1")),
    sourceIdentity(cdn("2-bb-0-h2")),
  );
  assert.notEqual(
    sourceIdentity(cdn("1-aa-0-h1")),
    sourceIdentity(cdn("1-aa-0-h1", "video%2Fsnapshot")),
  );
  assert.equal(sourceIdentity("/media/a.jpg"), "/media/a.jpg");
});
