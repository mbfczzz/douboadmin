import { Section } from "./fields";
import { acceptsRemake, effectiveModel, officialModel, RECAST_MODES, recastModes, type SettingsProps } from "./settings";

export default function RemakeFields({model:m,onChange}: SettingsProps) {
  const e = effectiveModel(m), s = m.settings;
  const acceptsVideo = acceptsRemake(m);
  const editOnly = e.modes.length === 1 && e.modes[0] === "video_edit";
  const acceptsEdit = acceptsVideo || (editOnly && m.referenceTypes.includes("video") && s.omniReferences?.video !== false);
  const edit = !!s.remakeVideoEditEnabled && !officialModel(m);
  const recast = recastModes(m);
  const reference = acceptsVideo && s.remakeReferenceEnabled !== false;
  return (
    <Section label={recast.length ? "复刻模式" : "一键复刻与编辑模式"} hint={recast.length ? `原片复刻模型（${recast.map(mode => RECAST_MODES[mode] || mode).join(" / ")}）。开启后出现在视频创作和 Agent 方案卡的「复刻模式」、一键复刻的「原片复刻」里（旧版小程序列在编辑模式里）：必须带参考图，成片跟随原片的时长和画幅。生成较慢，5 秒原片约 10–40 分钟，任务最长等 3 小时。`
      : editOnly ? "编辑专用模型只接收视频编辑请求。开启前请先在中转站勾选编辑线路。" : !acceptsVideo ? "请先启用全能参考和参考视频。"
      : officialModel(m) ? "方舟直连模型仅支持参考复刻。"
      : "开启视频编辑时会核对中转站线路。两个开关同时开启时，模型只出现在编辑模式中。"}>
      <div className="config-inline">
        <label className="config-toggle">
          <input type="checkbox" checked={reference} disabled={!acceptsVideo}
            onChange={e => onChange({ remakeReferenceEnabled: e.target.checked, ...(!edit && !e.target.checked && s.remakePreferred ? {remakePreferred:false} : {}) })} />
          <span>参考复刻</span>
          <small>{reference ? "开启" : "关闭"}</small>
        </label>
        {!officialModel(m) && (
          <label className="config-toggle">
            <input type="checkbox" checked={!!s.remakeVideoEditEnabled}
              disabled={!acceptsEdit && !s.remakeVideoEditEnabled}
              onChange={e => onChange({ remakeVideoEditEnabled: e.target.checked, ...(s.remakePreferred ? {remakePreferred:false} : {}) })} />
            <span>{recast.length ? "复刻模式" : "视频编辑"}</span>
            <small>{s.remakeVideoEditEnabled ? "开启" : "关闭"}</small>
          </label>
        )}
      </div>
      <label className="config-toggle">
        <input type="checkbox" checked={!!s.remakePreferred}
          disabled={!s.remakePreferred && !(edit ? acceptsEdit : reference)}
          onChange={e => onChange({remakePreferred:e.target.checked})} />
        <span>复刻优先</span>
      </label>
      <small>适用于{edit && recast.length ? "复刻模式" : edit ? "编辑模式" : "参考模式"}。一键复刻和 Agent 先取开启复刻优先的可用模型，按后台显示顺序排列。切换视频编辑开关后需重新勾选。</small>
    </Section>
  );
}
