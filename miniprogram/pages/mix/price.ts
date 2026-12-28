import { estimateCost } from "../../services/estimate";
import { sessionToken } from "../../services/session";
import type { MixEditor as Page } from "../../services/page-contracts";
import { madeSounds } from "./score";
import { poolInput } from "./pool-state";

// The prices beside the buttons (GET /jobs/estimate, priced as the
// confirmation prices it). AI混剪 is paid only by the models it calls: its
// 配音, AI 配乐 and 转场音效 (voiceUnit, once a batch; musicUnit is the last two)
// and AI's planning (按量), so each is the most it can cost. previewUnit:
// 看方案 for the versions asked. -1 while unknown:
// asking, signed out, or an older server.
type Price = { units: number; voice: number; music: number };
type Asked = { keys: Record<string, string>; aborts: Record<string, () => void>; known: Record<string, Price> };
const asked = new WeakMap<object, Asked>();
const UNKNOWN: Price = { units: -1, voice: -1, music: -1 };

// The voice model a mix of the page would read its script with ("": none).
function voiceModel(d: Page["data"]) {
  const models = d.config?.voiceModels || [], m = models[d.auto ? 0 : d.modelIndex];
  return (d.auto ? d.autoVoice && !!m?.voices[0] : d.narration) ? m?.id || "" : "";
}

export function updatePrice(page: Page) {
  const d = page.data, model = d.config?.model?.id, owner = sessionToken();
  const base = { kind: "mix", model: model || "", resolution: d.resolution, ratio: d.ratio, quality: "", duration: d.duration };
  const made = madeSounds(d);
  const sounds = made.soundModel ? { sound: made.soundModel, ...(made.aiMusic ? { music: 1 } : {}), ...(made.cutSounds ? { cuts: 1 } : {}) } : {};
  const mix = { ...base, ...sounds, tts: voiceModel(d), style: d.auto ? "auto" : d.style, ...(poolInput(d).pool ? { pool: 1 } : {}) };
  const ready = !!model && !!d.config?.enabled && !!owner;
  ask(page, "job", ready ? mix : null, owner, (p) => ({ unit: p.units, voiceUnit: p.voice, musicUnit: p.music }));
  const preview = ready && d.auto && d.config?.storyboard ? { ...base, preview: d.planCount || 1 } : null;
  ask(page, "preview", preview, owner, (p) => ({ previewUnit: p.units }));
}

function ask(page: Page, slot: string, query: Record<string, unknown> | null, owner: string, show: (p: Price) => Record<string, number>) {
  let state = asked.get(page);
  if (!state) asked.set(page, (state = { keys: {}, aborts: {}, known: {} }));
  const s = state, key = query ? owner + "|" + JSON.stringify(query) : "";
  const set = (p: Price) => !page.destroyed && page.setData(show(p));
  if (!query) {
    s.aborts[slot]?.();
    s.keys[slot] = "";
    return set(UNKNOWN);
  }
  if (s.known[key]) {
    s.keys[slot] = key;
    return set(s.known[key]);
  }
  if (s.keys[slot] === key) return; // already asking
  s.aborts[slot]?.();
  s.keys[slot] = key;
  const request = estimateCost(query as never, owner);
  s.aborts[slot] = request.abort; // the last price stays until this one comes
  request.promise.then(
    (q) => {
      const free = !q.billingEnabled;
      s.known[key] = { units: free ? 0 : q.units, voice: free ? 0 : q.voiceUnits || 0, music: free ? 0 : q.musicUnits || 0 };
      if (s.keys[slot] === key) set(s.known[key]);
    },
    () => {
      if (s.keys[slot] !== key) return;
      s.keys[slot] = ""; // asked again on the next change
      set(UNKNOWN);
    },
  );
}

export function cancelPrice(page: Page) {
  Object.values(asked.get(page)?.aborts || {}).forEach((abort) => abort());
}
