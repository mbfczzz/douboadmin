import { error, hasSession } from "../../utils/api";
import { readView, writeView } from "../../utils/view-cache";
import { chatMessages } from "../../utils/chat";
import { replying } from "./stream";
import type { ChatMessage } from "../../utils/chat";
import { jobPage } from "../../services/job-pages";
import { sessionToken } from "../../services/session";
import type { Job } from "../../services/types";
import type { SessionDetail } from "../../services/agent";

// The open project's conversation: its chat turns and generations, newest
// page first, polled while anything is still running.
type Page = {
  data: { messages: ChatMessage[]; session: SessionDetail | null; ready: boolean; hasOlder: boolean; loadingOlder: boolean; replying?: boolean };
  timer: number;
  pollMs?: number;
  fetching: boolean;
  failed: boolean;
  loadVersion: number;
  destroyed: boolean;
  historyPage: number;
  history: Job[];
  historyKey: string;
  visit: number;
  partials: Record<string, string>;
  setData(data: Record<string, unknown>): void;
  priceKey?: string;
  priceRun?: number;
  priceLatest?(): Promise<void>;
  stream(): void;
  stopStream(): void;
  autoTitle?(): Promise<void>;
};
const filter = (page: Page) => "&session=" + page.data.session!.id;
const SIZE = 12; // turns per page: the newest first, older ones on request
// Number from the start of the project, not from the oldest loaded page.
// A plan keeps the same number even after more history is prepended.
function numbered(items: Job[], total: number, page: number) {
  const first = total - (page - 1) * SIZE;
  return items.map((item, i) => ({ ...item, projectNo: first - i }));
}

const running = (jobs: Job[]) => jobs.some((j) => /queued|running/.test(j.status));

export const historyHandlers = {
  // Poll only while a reply or generation may still arrive.
  // A queued reply is checked every 1.5 s until it starts; once it is being
  // written stream() reads it, so generations set the pace (3 s).
  poll(this: Page & { load(): Promise<void> }) {
    clearInterval(this.timer);
    const replying = this.history.some((j) => j.input.kind === "chat" && j.status === "queued");
    this.pollMs = replying ? 1500 : 3000;
    this.timer = setInterval(() => void this.load(), this.pollMs);
  },
  async retryHistory(this: Page & { load(force?: boolean): Promise<void>; poll(): void }) {
    if (this.fetching) return;
    await this.load(true);
    if (!this.destroyed && running(this.history)) this.poll();
  },
  async load(this: Page, force = false) {
    const session = this.data.session;
    const key = sessionToken() + ":" + (session?.id || "");
    if (key !== this.historyKey) {
      if (this.historyKey) this.setData({ expanded: {} });
      this.historyKey = key;
      this.visit++;
      this.loadVersion++;
      this.fetching = false;
      this.failed = false;
      this.priceRun = (this.priceRun || 0) + 1;
      this.priceKey = "";
      this.setData({ planPrice: {id:"",text:""}, planModels: [], planModel: "", historyError: "", review: null, loadingOlder: false });
      this.stopStream();
      this.partials = {};
      this.history = [];
      this.historyPage = 1;
      // Until history arrives, show this project's last conversation.
      const seen = session ? readView<ChatMessage[]>("agent:" + session.id, 24 * 60 * 60 * 1000) : undefined;
      this.setData({ messages: seen || [], replying: false, hasOlder: false, ready: !!seen, bottom: seen?.length ? "m" + seen[seen.length - 1].id : "" });
    }
    if (!hasSession() || !session) {
      clearInterval(this.timer); // nothing to wait for without a project
      this.loadVersion++;
      this.fetching = false;
      this.setData({ messages: [], ready: true });
      return;
    }
    if (this.fetching && !force) return;
    const version = ++this.loadVersion;
    this.fetching = true;
    try {
      const result = await jobPage(1, filter(this), SIZE);
      if (version !== this.loadVersion) return;
      const fresh = numbered(result.items, result.total, 1);
      const jobs = [...fresh, ...this.history.filter((j) => !fresh.some((n) => n.id === j.id))];
      this.failed = false;
      this.history = jobs;
      this.setData({ hasOlder: jobs.length < result.total, historyError: "" });
      if (!running(jobs)) clearInterval(this.timer);
      else if (this.pollMs === 1500 && !jobs.some((j) => j.input.kind === "chat" && j.status === "queued"))
        (this as unknown as { poll(): void }).poll(); // the reply started: back to the slower pace
      const messages = chatMessages(jobs, this.partials);
      const changed = JSON.stringify(messages) !== JSON.stringify(this.data.messages);
      // Scroll down only when a message arrives, not when a waiting reply's
      // seconds tick (that would pull a reader back while scrolling up).
      const tail = (list: ChatMessage[]) => (list.length ? list[list.length - 1].id + (list[list.length - 1].pending ? "…" : "") : "");
      const last = messages.length ? "m" + messages[messages.length - 1].id : "";
      const arrived = tail(messages) !== tail(this.data.messages); // a new message, or the reply finished
      if (changed) this.setData(arrived ? { messages, bottom: last, replying: replying(messages) } : { messages, replying: replying(messages) });
      // Checked on every look, not only when the messages changed: a stale
      // 停止 never outlives the reply it was for.
      else if (this.data.replying !== replying(messages)) this.setData({ replying: replying(messages) });
      if (changed || (!this.priceKey && messages.some((m) => m.latest))) void this.priceLatest?.();
      if (changed) void this.autoTitle?.();
      if (!this.data.ready) this.setData({ ready: true });
      this.stream();
      // Replies still being written are not cached.
      if (changed) writeView("agent:" + session.id, messages.filter((m) => !m.pending).slice(-30));
    } catch (e) {
      if (version !== this.loadVersion) return;
      this.failed = true;
      this.setData({ ready: true, historyError: "对话加载失败，点此重试" });
    } finally {
      if (version === this.loadVersion) this.fetching = false;
    }
  },
  // Older turns: dropped only when the project changed meanwhile (the polls
  // of a running reply or generation must not leave it loading for ever).
  async older(this: Page) {
    if (this.data.loadingOlder || !this.data.hasOlder || !this.data.session) return;
    const id = this.data.session.id, visit = this.visit;
    const current = () => !this.destroyed && this.data.session?.id === id && this.visit === visit;
    this.setData({ loadingOlder: true });
    try {
      const result = await jobPage(this.historyPage + 1, filter(this), SIZE);
      if (!current()) return;
      this.historyPage++;
      const earlier = numbered(result.items, result.total, this.historyPage);
      this.history = [...this.history, ...earlier.filter((j) => !this.history.some((old) => old.id === j.id))];
      this.setData({ messages: chatMessages(this.history, this.partials), hasOlder: this.history.length < result.total });
      void this.priceLatest?.();
    } catch (e) {
      if (current()) error(e);
    } finally {
      if (current()) this.setData({ loadingOlder: false });
    }
  },
};
