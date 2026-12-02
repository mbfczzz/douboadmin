import { useState } from "react";
import type { Row } from "../api";
import Table from "../business/Table";
import RequestState from "../components/RequestState";
import Badge from "../components/Badge";
import Tag, { type Tone } from "../components/Tag";
import { useRecordPage } from "../hooks/useRecordPage";
import { ago, timestamp } from "./types";

// One 企业微信通知 as kept by the server (wecom_notices).
interface Notice {
  kind: string;
  level: string;
  title: string;
  body: string;
  status: "pending" | "sending" | "sent" | "failed";
  attempts: number;
  sentAt?: string;
  nextAt?: string;
  error?: string;
}

const levelTones: Record<string, Tone> = {
  严重: "danger",
  提醒: "warning",
  恢复: "success",
  信息: "info",
};
const kinds: Record<string, string> = {
  failure: "生成报错",
  summary: "报错汇总",
  balance: "算力余额",
  registration: "开通申请",
  payment: "充值到账",
  alert: "运行告警",
  test: "测试消息",
};
// The robot's markdown as plain lines: quote marks and colour tags dropped.
const plain = (body: string) =>
  body.replace(/<[^>]+>/g, "").replace(/^> ?/gm, "");

const state = (n: Notice) =>
  n.status === "sent" ? (
    <Badge state="succeeded" label="已发送" />
  ) : n.status === "failed" ? (
    <Badge state="failed" label="发送失败" />
  ) : n.status === "sending" ? (
    <Badge state="queued" label="发送中" />
  ) : (
    <Badge
      state={n.attempts ? "queued" : "muted"}
      label={n.attempts ? "等待重试" : "待发送"}
    />
  );

// 运行监控 · 企业微信通知: what was sent to the group, what is waiting, and
// why a send failed. Newest first.
export default function Notices() {
  const [page, setPage] = useState(1),
    resource = useRecordPage<Notice>("/admin/wecom-notices", page, 20, 30000),
    rows = [...(resource.data?.items || [])].sort((a, b) =>
      b.createdAt.localeCompare(a.createdAt),
    );
  return (
    <section className="panel monitor-panel monitor-notices">
      <header>
        <h2>企业微信通知</h2>
        <span className="quiet">
          算力余额、生成报错、开通申请、充值到账和运行告警；在「系统设置 → 服务接入配置 →
          企业微信通知」中配置
        </span>
      </header>
      <RequestState
        loading={resource.loading && !resource.data}
        error={resource.error}
        retry={resource.reload}
      />
      {resource.data && (
        <Table
          rows={rows}
          id={(r: Row<Notice>) => r.id}
          empty="暂无通知；配置群机器人后，有报错、余额变化、开通申请或充值到账时会显示在这里"
          pagination={{
            page,
            total: resource.data.total || 0,
            onChange: setPage,
          }}
          columns={[
            { title: "状态", render: (r) => state(r.data) },
            {
              title: "通知",
              render: (r) => (
                <details>
                  <summary>
                    <Tag tone={levelTones[r.data.level] || "muted"}>
                      {kinds[r.data.kind] || r.data.kind}
                    </Tag>{" "}
                    {r.data.title}
                  </summary>
                  <pre>{plain(r.data.body)}</pre>
                </details>
              ),
            },
            {
              title: "时间",
              render: (r) => {
                const at = r.data.sentAt || r.createdAt;
                return <span title={timestamp(at)}>{ago(at)}</span>;
              },
            },
            {
              title: "说明",
              render: (r) =>
                r.data.error ? (
                  <span className="danger-text">
                    {r.data.error}
                    {r.data.status === "pending" && r.data.nextAt
                      ? ` · ${timestamp(r.data.nextAt)} 重试`
                      : ""}
                  </span>
                ) : r.data.status === "sent" && r.data.attempts > 1 ? (
                  `第 ${r.data.attempts} 次发送成功`
                ) : (
                  "—"
                ),
            },
          ]}
        />
      )}
    </section>
  );
}
