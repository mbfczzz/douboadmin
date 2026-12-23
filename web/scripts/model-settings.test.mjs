import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import test from "node:test";
import ts from "typescript";

const source = await readFile(
  new URL("../src/models/settings.ts", import.meta.url),
  "utf8",
);
let compiled = ts.transpileModule(source, {
  compilerOptions: {
    module: ts.ModuleKind.ESNext,
    target: ts.ScriptTarget.ES2022,
  },
}).outputText;
const optionsSource = await readFile(
  new URL("../src/models/parameter-options.ts", import.meta.url),
  "utf8",
);
const optionsCode = ts.transpileModule(optionsSource, {
  compilerOptions: {
    module: ts.ModuleKind.ESNext,
    target: ts.ScriptTarget.ES2022,
  },
}).outputText;
const optionsURL = `data:text/javascript;base64,${Buffer.from(optionsCode).toString("base64")}`;
compiled = compiled.replace(
  '"./parameter-options"',
  JSON.stringify(optionsURL),
);
const { modelDraft, rebaseDraft, effectiveModel, officialModel, modelSource, supportedModel } =
  await import(
    `data:text/javascript;base64,${Buffer.from(compiled).toString("base64")}`
  );
const model = {
  id: "m",
  name: "test",
  kind: "image",
  modes: ["t2i"],
  ratios: ["1:1"],
  qualities: ["low"],
  resolutions: ["1k", "2k"],
  durations: [],
  referenceTypes: [],
  settings: {
    priceMatrix: { low: { "1k": 2, "2k": 4 } },
    pricePerRequestByResolution: { "1k": 2, "2k": 4 },
  },
};

test("legacy video durations are distinct and sorted like the mini program slider", () => {
  const m = {
    ...model,
    kind: "video",
    durations: [30, 1, 15, 1, 45, 0, 121],
    settings: {},
  };
  // Up to 120 seconds (server core.MaxVideoSeconds); 0 and longer dropped.
  assert.deepEqual(effectiveModel(m).durations, [1, 15, 30, 45]);
  assert.deepEqual(modelDraft(m).settings.durations, [1, 15, 30, 45]);
});

test("adding 60s during a conflict cannot reintroduce a retired 90s choice", () => {
  const draft = durations => modelDraft({ ...model, kind: "video", settings: { durations } });
  const merged = rebaseDraft(draft([5, 90]), draft([5, 60, 90]), draft([5, 10]));
  assert.deepEqual(merged.settings.durations, [5, 10, 60]);
  const opposite = rebaseDraft(draft([5, 90]), draft([90]), draft([5]));
  assert.deepEqual(opposite.settings.durations, [5]);
});

test("conflict rebase preserves independently edited pricing cells", () => {
  const base = modelDraft(model),
    edited = structuredClone(base),
    latest = structuredClone(base);
  edited.settings.priceMatrix.low["1k"] = 3;
  delete edited.settings.pricePerRequestByResolution["1k"];
  latest.settings.priceMatrix.low["2k"] = 8;
  latest.settings.pricePerRequestByResolution["2k"] = 9;
  latest.settings.hideResolution = true;
  latest.settings.resolutions = [];
  const merged = rebaseDraft(base, edited, latest);
  assert.deepEqual(merged.settings.priceMatrix.low, { "1k": 3, "2k": 8 });
  assert.deepEqual(merged.settings.pricePerRequestByResolution, { "2k": 9 });
  assert.equal(merged.settings.hideResolution, true);
  assert.deepEqual(merged.settings.resolutions, []);
  assert.equal(latest.settings.priceMatrix.low["1k"], 2);
});

test("clearing one matrix cell keeps new cells added by another editor", () => {
  const base = modelDraft(model),
    edited = structuredClone(base),
    latest = structuredClone(base);
  delete edited.settings.priceMatrix.low["1k"];
  latest.settings.priceMatrix.low["4k"] = 12;
  const merged = rebaseDraft(base, edited, latest);
  assert.deepEqual(merged.settings.priceMatrix.low, { "2k": 4, "4k": 12 });
});

test("legacy null capability arrays normalize without reopening hidden selections", () => {
  const legacy = {
    ...model,
    resolutions: null,
    qualities: null,
    modes: null,
    ratios: null,
    durations: null,
    referenceTypes: null,
    settings: { hideResolution: true, hideQuality: true },
  };
  const draft = modelDraft(legacy),
    effective = effectiveModel(draft);
  for (const key of [
    "resolutions",
    "qualities",
    "modes",
    "ratios",
    "durations",
    "referenceTypes",
  ]) {
    assert.deepEqual(draft[key], [], key);
    assert.deepEqual(effective[key], [], key);
  }
  assert.deepEqual(draft.settings.resolutions, []);
  assert.deepEqual(draft.settings.qualities, []);
});

test("the fixed 火山方舟 rows are marked official and say sync leaves them alone", () => {
  for (const key of [
    "arkvideo:doubao-seedance-2-0-260128",
    "arkimage:doubao-seedream-5-5-261028",
  ]) {
    assert.equal(officialModel({ key }), true, key);
    assert.match(modelSource({ key }), /火山方舟官方直连，不随同步上游变化/);
  }
  for (const key of [
    "doubao-seedream-5-5",
    "seedance-2.5-flash",
    "ark:doubao-seed-2-1-lite",
    "arkimage",
  ]) {
    assert.equal(officialModel({ key }), false, key);
  }
  assert.match(modelSource({ key: "deepseek:deepseek-chat" }), /对话模型直连/);
  assert.match(modelSource({ key: "doubao-seedream-5-5" }), /中转站模型目录/);
});

test("new video duration choices stop at 60; existing longer selections survive", async () => {
  const { durationChoices } = await import(optionsURL);
  const choices = durationChoices([47, 4, 61, 90, 121], [45]);
  assert.equal(choices.at(-1), 60);
  assert.ok(choices.includes(47) && choices.includes(45));
  assert.deepEqual(durationChoices([], [90, 120]).slice(-3), [60, 90, 120]);
  assert.ok(!choices.includes(121) && !choices.includes(0));
  assert.deepEqual(choices, [...choices].sort((a, b) => a - b));
});

test("sound prices rebase one function at a time", () => {
  const at = (soundPrices) => modelDraft({ kind: "audio", key: "seed-audio-1.5", settings: { soundPrices } });
  const out = rebaseDraft(at({}), at({ video_translation: 0.5 }), at({ audio_separation: 0.1 }));
  assert.deepEqual(out.settings.soundPrices, { audio_separation: 0.1, video_translation: 0.5 });
});

test("a relay sound model is known by its key or its modes", () => {
  const audio = (key, modes) => supportedModel({ kind: "audio", key, modes });
  assert.equal(audio("tts-1"), true);
  assert.equal(audio("bytedance/seed-audio-1.5"), true);
  assert.equal(audio("my-card", ["video_translation"]), true);
  assert.equal(audio("suno", ["generation"]), false);
  assert.equal(audio("suno"), false);
});
