import { NumberField } from "./fields";
import type { SettingsProps } from "./settings";

// 参考视频总时长限制: off by default. On, the server adds up a job's
// reference videos and refuses the quote and the submission when they run
// longer together than the seconds set, before any model is called.
export default function RefVideoTotal({ model: m, onChange }: SettingsProps) {
  const s = m.settings || {};
  const on = !!s.referenceVideoTotalEnabled;
  return (
    <div className="config-reference-billing">
      <label className="config-toggle">
        <input
          type="checkbox"
          checked={on}
          onChange={(e) =>
            onChange({ referenceVideoTotalEnabled: e.target.checked })
          }
        />
        <span>参考视频总时长限制</span>
        <small>{on ? "开启" : "关闭"}</small>
      </label>
      <p className="config-hint">
        开启后，用户生成时服务端把所有参考视频的时长加起来校验，超过上限直接报错，不调用模型、不扣积分；读不出时长的参考视频也会被拒绝。关闭时不校验总时长，单个参考视频仍按上面的「参考视频时长」限制。
      </p>
      {on && (
        <div className="config-grid">
          <NumberField
            label="参考视频总时长上限（秒）"
            span={2}
            integer
            max={600}
            hint="1–600 秒，所有参考视频合计"
            value={s.referenceVideoTotalSeconds || 0}
            onChange={(n) => onChange({ referenceVideoTotalSeconds: n })}
          />
        </div>
      )}
    </div>
  );
}
