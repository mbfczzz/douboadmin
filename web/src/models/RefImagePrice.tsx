import type { SettingsProps } from "./settings";

// 火山方舟 Seedream (fixed arkimage: models): priced per picture by
// resolution (the table above) plus each input picture, as 方舟 charges.
export default function RefImagePrice({ model: m, onChange }: SettingsProps) {
  if (!m.key.startsWith("arkimage:")) return null;
  return (
    <div className="config-field config-reference-rate">
      <span>每张参考图另计</span>
      <div className="config-inline">
        <input
          aria-label="每张参考图积分"
          type="number"
          min={0}
          max={100000}
          step="any"
          value={m.settings.refImagePrice ?? ""}
          onChange={(e) =>
            onChange({
              refImagePrice:
                e.target.value === "" ? undefined : Number(e.target.value),
            })
          }
        />
        <strong>积分</strong>
      </div>
      <small>
        火山方舟官方直连，按量后付费：上表为每张输出图的积分，图生图时每张参考图再加此项，默认即官方价（1
        元 = 10 积分），每个清晰度都必须填写大于 0 的积分，参考图可填
        0。提交时按最高额预扣（余额不足不能提交），生成后按方舟返回的实际张数结算，多余退回；失败全部退回。
      </small>
    </div>
  );
}
