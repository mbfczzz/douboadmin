import { request } from "./request";
import { sessionToken, sessionUserId } from "./session";
import { uid } from "./ids";
import type { Job, Input, PendingJob } from "./types";
import { confirmBudget } from "./business";
import type { BudgetDetails } from "./business";
import { track } from "./analytics";
import { AuthCancelledError, RequestError } from "./errors";

const pendingFor = (key: string): PendingJob | undefined => wx.getStorageSync(key);
const priceChanged = (e: unknown) => e instanceof RequestError && e.status === 409 && e.message.includes("积分价格");

// A lost response keeps the job key. Requote each film and chat draft,
// including retries after edits. Never reuse a different draft's approval.
const sending = new Set<string>();

// quietPerToken: a 按量 chat turn whose price the page already shows sends
// without the confirm dialog; details join that dialog (confirmBudget).
export async function submitInput(input: Input, channel: string, quietPerToken = false, details?: BudgetDetails) {
  const chat = input.kind === "chat";
  const film = input.mix?.style === "auto";
  const owner = sessionUserId(), fingerprint = JSON.stringify(input);
  const prior = "pending-" + channel;
  const base = prior + ":" + owner + ":" + input.model;
  const project = input.sessionId ? base + ":" + input.sessionId : base;
  const edit = channel === "remake" && input.mode === "video_edit" && input.sourceId;
  const storage = film ? "films-" + owner : chat ? "pending-turns:" + project
    : edit ? "pending-remake-edit:" + edit : details?.remakeTask ? "pending-remake-ref:" + details.remakeTask : prior;
  const many = chat || film;
  const lock = storage + fingerprint;
  if (sending.has(lock)) throw new Error("相同请求正在提交，请稍候");
  sending.add(lock);
  try {
    // Old versions stored one request per channel, model or project.
    const candidates = film ? [] : chat ? [project, base, prior] : [storage, prior];
    const source = candidates.find(k => pendingFor(k)?.fingerprint === fingerprint);
    const pending = source ? pendingFor(source) : undefined;
    // A one-tap tool is priced again each time: what was approved for a response that got lost was approved then, at that price.
    const recheck = many || channel === "remake" || channel === "post";
    const approved = !recheck && pending?.input ? pending.input : await confirmBudget(input, quietPerToken, details);
    if ((many && owner && owner !== sessionUserId()) || (details?.active && !details.active())) throw new AuthCancelledError();

    const keys = (many && wx.getStorageSync(storage)) || {};
    const key = keys[fingerprint] || pending?.key || uid();
    if (many) wx.setStorageSync(storage, { ...keys, [fingerprint]: key });
    else if (source !== storage) wx.setStorageSync(storage, { fingerprint, key, input: approved });
    if (source && source !== storage && pendingFor(source)?.key === key) wx.removeStorageSync(source);

    let job: Job;
    try {
      job = await request<Job>("/jobs", "POST", approved, key, true, recheck ? sessionToken() : undefined);
    } catch (e) {
      if (!many && priceChanged(e) && pendingFor(storage)?.key === key) wx.removeStorageSync(storage);
      throw e;
    }
    try {
      const current = wx.getStorageSync(storage);
      if (many && current?.[fingerprint] === key) {
        delete current[fingerprint];
        if (Object.keys(current).length) wx.setStorageSync(storage, current);
        else wx.removeStorageSync(storage);
      } else if (current?.key === key) wx.removeStorageSync(storage);
      track("generate_submit", "create", job.id);
    } catch { /* Already accepted. */ }
    return job;
  } finally {
    sending.delete(lock);
  }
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
