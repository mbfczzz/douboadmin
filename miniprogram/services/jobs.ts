import { request } from "./request";
import { sessionToken, sessionUserId } from "./session";
import { uid } from "./ids";
import type { Job, Input } from "./types";
import { confirmBudget } from "./business";
import type { BudgetDetails } from "./business";
import { track } from "./analytics";
import { AuthCancelledError, RequestError } from "./errors";

type Pending = { fingerprint: string; key: string; input?: Input; sent?: number };
const pendingFor = (key: string): Pending | undefined => wx.getStorageSync(key);
const priceChanged = (e: unknown) => e instanceof RequestError && e.status === 409 && e.message.includes("积分价格");

// A lost response keeps only the key, never the price approval. Read again
// on completion so another film submitted meanwhile keeps its own key.
async function submitFilm(input: Input, details?: BudgetDetails) {
  const approved = await confirmBudget(input, false, details);
  if (details?.active && !details.active()) throw new AuthCancelledError();
  const storage = "films-" + sessionUserId();
  const id = JSON.stringify(input);
  const keys = wx.getStorageSync(storage) || {};
  const key = keys[id] || uid();
  wx.setStorageSync(storage, { ...keys, [id]: key });
  const job = await request<Job>("/jobs", "POST", approved, key, true, sessionToken());
  const current = wx.getStorageSync(storage);
  if (current?.[id] === key) {
    delete current[id];
    wx.setStorageSync(storage, current);
  }
  track("generate_submit", "create", job.id);
  return job;
}
// quietPerToken: a 按量 chat turn whose price the page already shows sends
// without the confirm dialog; details join that dialog (confirmBudget).
export async function submitInput(input: Input, channel: string, quietPerToken = false, details?: BudgetDetails) {
  if (input.mix?.style === "auto") return submitFilm(input, details);
  const edit = channel === "remake" && input.mode === "video_edit" && input.sourceId;
  const scope = edit ? "remake-edit:" + edit : details?.remakeTask ? "remake-ref:" + details.remakeTask : channel;
  const fingerprint = JSON.stringify(input);
  const storage = "pending-" + scope;
  let pending = pendingFor(storage);
  // An older build used one key for all remakes.
  const legacy = scope !== channel && wx.getStorageSync("pending-remake");
  if (!pending && legacy?.fingerprint === fingerprint) pending = legacy;
  if (!pending || pending.fingerprint !== fingerprint) {
    pending = { fingerprint, key: uid() };
  }
  // Reconfirm remakes without changing their retry keys.
  const recheck = channel === "remake";
  if (!pending.input || recheck) {
    pending.input = await confirmBudget(input, quietPerToken, details);
    if (details?.active && !details.active()) throw new AuthCancelledError();
    wx.setStorageSync(storage, pending);
    if (legacy?.key === pending.key) wx.removeStorageSync("pending-remake");
  }
  if (details?.active && !details.active()) throw new AuthCancelledError();
  let j: Job;
  try {
    j = await request<Job>("/jobs", "POST", pending.input, pending.key, true, recheck ? sessionToken() : undefined);
  } catch (e) {
    if (priceChanged(e)) wx.removeStorageSync(storage);
    throw e;
  }
  wx.removeStorageSync(storage);
  track("generate_submit", "create", j.id);
  return j;
}

// submitBatch: count versions of one input (AI混剪 批量多版本), their price
// confirmed once; each is its own job (version i: mix.batch, mix.variant i).
// The versions sent are remembered: a retry sends only the rest (under the
// same keys), and a changed price is confirmed again for those alone.
export async function submitBatch(input: Input, count: number, channel: string) {
  const storage = "pending-" + channel;
  const fingerprint = JSON.stringify([input, count]);
  let pending = pendingFor(storage);
  if (!pending || pending.fingerprint !== fingerprint) pending = { fingerprint, key: uid(), sent: 0 };
  const sent = pending.sent || 0;
  if (!pending.input) {
    pending.input = await confirmBudget(input, false, undefined, count - sent);
    wx.setStorageSync(storage, pending);
  }
  const { key, input: approved } = pending as { key: string; input: Input };
  const jobs: Job[] = [];
  for (let i = sent; i < count; i++) {
    const version = { ...approved, mix: { ...approved.mix!, batch: key, variant: i } };
    try {
      jobs.push(await request<Job>("/jobs", "POST", version, key + "-" + i));
    } catch (e) {
      // A new price: the versions left are confirmed again (the sent ones stay).
      if (priceChanged(e)) pending.input = undefined;
      throw e;
    } finally {
      wx.setStorageSync(storage, pending);
    }
    pending.sent = i + 1;
    wx.setStorageSync(storage, pending);
  }
  wx.removeStorageSync(storage);
  if (jobs.length) track("generate_submit", "create", jobs[0].id);
  return jobs;
}
