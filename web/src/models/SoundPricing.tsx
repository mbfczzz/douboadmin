import { Card, NumberField } from "./fields";
import type { SettingsProps } from "./settings";

// The supplier's prices a second (2026-12) at 1 元 = 10 积分, used where the
// operator sets none; keep in step with server core/sound_price.go.
const functions = [
  { key: "omni_dubbing", label: "配乐、音效", yuan: 0.005, note: "单个音效最多 10 秒，转场音效最多 5 秒" },
  { key: "omni_dubbing_video", label: "AI 配全片", yuan: 0.024, note: "看着视频配音" },
  { key: "video_translation", label: "AI 整段翻译", yuan: 0.02, note: "" },
  { key: "audio_separation", label: "AI 分离", yuan: 0.002, note: "" },
];

export default function SoundPricing({ model: m, onChange }: SettingsProps) {
  const prices = m.settings.soundPrices || {};
  return (
    <Card title="积分定价（按秒）">
      <p className="config-hint">
        用户每次扣除：成品实际秒数 × 每秒积分，向上取整到 0.1 积分（1 分钱），与供应商规则相同。提交时按最长秒数预扣，完成后退回差额。默认值等于供应商原价（1 元 = 10 积分），没有利润，请按需要调高。
      </p>
      <div className="config-grid">
        {functions.map(({ key, label, yuan, note }) => {
          const price = prices[key] ?? Math.round(yuan * 10000) / 1000;
          return (
            <NumberField
              key={key}
              label={`${label}（积分 / 秒）`}
              span={2}
              max={1000}
              value={price}
              hint={`供应商 ¥${yuan} / 秒；60 秒收 ${Math.ceil(price * 600 - 1e-6) / 10} 积分。${note}`}
              onChange={(n) => onChange({ soundPrices: { ...prices, [key]: n } })}
            />
          );
        })}
      </div>
      <p className="config-hint">「基础信息」里的消耗积分对此模型不起作用。</p>
    </Card>
  );
}
