import { money, points } from "../business/types";
import type { Rankings as Data } from "../business/rankings";
import RankBoard from "./RankBoard";
import { count, pct } from "./format";
import "./headline.css";
import "./rankings.css";

// 用户排行: who used, paid, created and came back the most in the period,
// who failed most often, and who holds the most points now. Each list is a
// split of its headline figure (积分消耗, 实收金额, 生成次数, 活跃用户).
export default function Rankings({ k, days }: { k: Data; days: number }) {
  const t = k.totals,
    period = days === 1 ? "今日" : `近 ${days} 天`,
    each = (whole: number, users: number) => (users ? whole / users : 0);
  const tiles = [
    {
      label: `${period}消费用户`,
      value: count(t.spenders),
      note: `人均使用 ${points(each(t.spentUnits, t.spenders))} 积分`,
    },
    {
      label: `${period}充值用户`,
      value: count(t.payers),
      note: `人均实付 ${money(each(t.paidFen, t.payers))}`,
    },
    {
      label: `${period}发起生成用户`,
      value: count(t.creators),
      note: `人均生成 ${each(t.jobs, t.creators).toFixed(1)} 次`,
    },
    {
      label: `${period}活跃用户`,
      value: count(t.activeUsers),
      note:
        days === 1
          ? "今日有访问或操作的用户"
          : `人均活跃 ${each(t.activeDays, t.activeUsers).toFixed(1)} 天`,
    },
  ];
  return (
    <>
      <div className="rank-kpis" role="region" aria-label="用户概况">
        {tiles.map((c) => (
          <section
            className="panel points-card"
            key={c.label}
            aria-label={c.label}
          >
            <span className="headline-label">{c.label}</span>
            <strong>{c.value}</strong>
            <small className="quiet">{c.note}</small>
          </section>
        ))}
      </div>
      <div className="rank-grid">
        <RankBoard
          title="积分消耗榜"
          hint="按结算的实际扣费"
          total={t.spentUnits}
          rows={k.spent.map((row) => ({
            row,
            value: points(row.value) + " 积分",
            note: `成功扣费 ${count(row.count || 0)} 次 · 占全部 ${pct(row.value, t.spentUnits)}`,
          }))}
        />
        <RankBoard
          title="充值榜"
          hint="按实付金额"
          total={t.paidFen}
          rows={k.paid.map((row) => ({
            row,
            value: money(row.value),
            note:
              `${count(row.count || 0)} 笔 · 到账 ${points(row.extra || 0)} 积分` +
              (row.refunded ? ` · 已退款 ${money(row.refunded)}` : ""),
          }))}
        />
        <RankBoard
          title="积分余额榜"
          hint="当前余额，不随周期变化"
          empty="暂无用户持有积分"
          rows={k.balance.map((row) => ({
            row,
            value: points(row.value) + " 积分",
            note: row.extra ? `含待结算 ${points(row.extra)} 积分` : "全部可用",
          }))}
        />
        <RankBoard
          title="生成次数榜"
          hint="含 Agent 对话，同顶部生成次数"
          total={t.jobs}
          rows={k.jobs.map((row) => ({
            row,
            value: count(row.value) + " 次",
            note: `成功率 ${pct(row.extra || 0, row.value)} · 其中作品 ${count(row.count || 0)} 次`,
          }))}
        />
        <RankBoard
          title="生成失败榜"
          hint="失败次数多的用户，便于跟进"
          total={t.failed}
          empty="所选时段没有失败的生成"
          rows={k.failed.map((row) => ({
            row,
            value: count(row.value) + " 次",
            note: `共生成 ${count(row.extra || 0)} 次 · 失败率 ${pct(row.value, row.extra || 0)}`,
          }))}
        />
        {/* Today everyone active has one day: nothing to rank. */}
        {days > 1 && (
          <RankBoard
            title="活跃天数榜"
            hint={`${period}内有访问或操作的天数`}
            rows={k.active.map((row) => ({
              row,
              value: count(row.value) + " 天",
              note: `${days} 天中活跃 ${pct(row.value, days)}`,
            }))}
          />
        )}
      </div>
    </>
  );
}
