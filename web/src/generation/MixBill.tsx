import { points } from "../business/types";
import type { MixCharge } from "./types";

const parts: Record<string, string> = {
  music: "AI 配乐",
  cut: "转场音效",
  sound: "AI 生成声音",
  effects: "AI 音效",
  reading: "AI 旁白",
  translate: "AI 整段翻译",
  separate: "AI 分离",
  voice: "AI 配音",
  plan: "AI 剪辑方案",
};

// 后期 makes a sound for each of its videos: effects-0, effects-1 …
function label(part: string) {
  const [made, video] = part.split("-");
  return (parts[made] || made) + (video ? ` · 第 ${Number(video) + 1} 条视频` : "");
}

function amount(c: MixCharge) {
  if (c.times) return `${c.times} 次`;
  if (c.atMost) return c.seconds ? `最多 ${c.seconds} 秒` : "时长未返回";
  return c.seconds ? `${c.seconds} 秒` : "按用量";
}

// What a mix cost, sound by sound. A task that has not settled (or failed)
// lists the sounds already made, which the supplier charges for anyway.
export default function MixBill({ bill, settled }: { bill: MixCharge[]; settled: boolean }) {
  return (
    <section aria-label="费用明细">
      <h4>费用明细</h4>
      <dl className="gen-params">
        {bill.map((c) => (
          <div key={c.part}>
            <dt>
              {label(c.part)} · {amount(c)}
            </dt>
            <dd>
              {settled ? `${points(c.units)} 积分` : "已生成"}
              {!!c.costFen && (
                <small className="quiet gen-hint">成本约 ¥{(c.costFen / 100).toFixed(2)}</small>
              )}
            </dd>
          </div>
        ))}
      </dl>
      <p className="quiet">
        {settled ? "" : "这里只列已生成的声音，没有结算明细。"}
        成本按声音供应商原价估算，以中转站账单为准。
      </p>
    </section>
  );
}
