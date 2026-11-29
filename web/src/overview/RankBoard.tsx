import type { ReactNode } from "react";
import type { RankRow } from "../business/rankings";
import { pct } from "./format";

export type Ranked = {
  row: RankRow;
  value: ReactNode; // the figure, formatted
  note?: string; // a second fact under the bar
};

// One leaderboard: rank, who (name and masked phone), a bar in the
// dashboard's single hue scaled to the leader, and the figure. The top three
// ranks stand out; the head says how much of the period the list holds.
export default function RankBoard({
  title,
  hint,
  rows,
  total,
  empty = "所选时段暂无数据",
}: {
  title: string;
  hint: string;
  rows: Ranked[];
  total?: number; // the period's whole, for 前 N 名占比
  empty?: string;
}) {
  const max = Math.max(0, ...rows.map((r) => r.row.value));
  const held = rows.reduce((a, r) => a + r.row.value, 0);
  return (
    <section className="panel rank-board">
      <div className="section-head">
        <h2>{title}</h2>
        <span className="quiet">
          {total && rows.length
            ? `前 ${rows.length} 名占 ${pct(held, total)}`
            : hint}
        </span>
      </div>
      {!max ? (
        <p className="chart-empty quiet">{empty}</p>
      ) : (
        <ol className="rank-list" aria-label={title}>
          {rows.map(({ row, value, note }, i) => {
            const who = row.name || "未命名用户";
            const tip = [who, row.phone, String(value), note]
              .filter(Boolean)
              .join(" · ");
            return (
              <li key={row.userId} className="tip" data-tip={tip} title={tip}>
                <span className={"rank-no" + (i < 3 ? " top" : "")}>
                  {i + 1}
                </span>
                <span className="rank-who">
                  <b>{who}</b>
                  <small className="quiet">{row.phone || "未绑定手机号"}</small>
                </span>
                <span className="rank-value">{value}</span>
                <span className="rank-bar" aria-hidden="true">
                  <i style={{ width: `${(row.value / max) * 100}%` }} />
                </span>
                {note && <small className="rank-note quiet">{note}</small>}
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}
