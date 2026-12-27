import { useState } from "react";
import { date } from "../api";
import Badge from "../components/Badge";
import Tag from "../components/Tag";
import { failed, pretty, type LogEntry } from "../logs/types";

function Body({ title, text }: { title: string; text?: string }) {
  return (
    <section className="log-body" aria-label={title}>
      <h4>{title}</h4>
      <pre>{text ? pretty(text) : "（无内容）"}</pre>
    </section>
  );
}

// What was sent upstream and how each call ended. What the relay answered (its
// errors name the platform's own balance and prices) is not shown here: the
// whole record stays in 日志管理 → 模型调用. Submissions, failures and the latest
// call open by default.
export default function Calls({
  calls,
  polls,
  more,
}: {
  calls: LogEntry[];
  polls: number;
  more: boolean;
}) {
  if (!calls.length)
    return (
      <p className="quiet">
        没有该任务的模型调用记录（任务尚未提交，或记录已超过保留期限）。
      </p>
    );
  return (
    <div className="gen-calls">
      {calls.map((c, i) => (
        <Call
          key={c.id}
          c={c}
          initiallyOpen={
            c.method !== "GET" || failed(c) || i === calls.length - 1
          }
        />
      ))}
      {polls > 1 && (
        <p className="quiet">
          共查询生成结果 {more ? "100 次以上" : polls + " 次"}
          ；这里只列出首次提交、失败的查询和最近一次查询。
        </p>
      )}
    </div>
  );
}

// One call, opened and closed by the page itself rather than a native
// <details>: some in-app browsers (WeChat) left the native one closed and
// would not open it.
function Call({ c, initiallyOpen }: { c: LogEntry; initiallyOpen: boolean }) {
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <div className={"gen-call" + (open ? " open" : "")}>
      <button
        type="button"
        className="gen-call-head"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <b>{c.action || "调用上游接口"}</b>
        <Badge
          state={failed(c) ? "failed" : "succeeded"}
          label={c.status ? String(c.status) : failed(c) ? "失败" : "成功"}
        />
        <Tag tone={c.durationMs > 1000 ? "warning" : "muted"}>
          {c.durationMs} ms
        </Tag>
        <span className="quiet">{date(c.at, true)}</span>
      </button>
      {open && (
        <div className="gen-call-body">
          <p className="mono gen-endpoint">
            {c.method} {c.path}
          </p>
          {/* Status queries carry no body; the URL above is the request. */}
          {c.request && <Body title="请求参数" text={c.request} />}
        </div>
      )}
    </div>
  );
}
