import { Card, Chips, NumberField, Section } from "./fields";
import DurationChoices from "./DurationChoices";
import RefVideoTotal from "./RefVideoTotal";
import {
  imageQualities,
  imageResolutions,
  videoResolutions,
  parameterRatios,
  parameterOptions,
} from "./parameter-options";
import {
  acceptsRemake,
  effectiveModel,
  officialModel,
  modeLabels,
  qualityLabels,
  type SettingsProps,
} from "./settings";

function ReferenceLimits({
  model: m,
  onChange,
  prefix,
  label,
  types = ["image"],
}: SettingsProps & { prefix: string; label: string; types?: string[] }) {
  const limits = m.settings.refLimits || {},
    flags = m.settings.omniReferences || {};
  const set = (key: string, value: number) =>
    onChange({ refLimits: { ...limits, [key]: value } });
  return (
    <Section label={label} hint="0 沿用平台与上游限制；视频最多 500 MB，其他文件 50 MB">
      {types
        .filter((t) => m.referenceTypes.includes(t))
        .map((typ) => {
          const name = (
            { image: "参考图", video: "参考视频", audio: "参考音频" } as Record<
              string,
              string
            >
          )[typ];
          const enabled = flags[typ] !== false;
          return (
            <div key={typ} className="config-reference">
              {prefix === "omniRef" && (
                <label className="config-toggle">
                  <input
                    type="checkbox"
                    checked={enabled}
                    onChange={(e) =>
                      onChange({
                        omniReferences: { ...flags, [typ]: e.target.checked },
                      })
                    }
                  />
                  <span>{name}</span>
                  <small>{enabled ? "支持" : "不支持"}</small>
                </label>
              )}
              {(prefix !== "omniRef" || enabled) && (
                <div className="config-grid">
                  <NumberField
                    label={`${prefix === "omniRef" ? "全能参考 · " : label + " · "}${name}数量`}
                    span={2}
                    integer
                    max={20}
                    value={limits[prefix + "." + typ + "Count"] || 0}
                    onChange={(n) => set(prefix + "." + typ + "Count", n)}
                    hint={prefix === "omniRef" ? "0 沿用上游声明的数量；填写后以此为准，可超过上游声明" : undefined}
                  />
                  <NumberField
                    label={`${prefix === "omniRef" ? "全能参考 · " : label + " · "}${name}大小（MB）`}
                    span={2}
                    max={500}
                    value={limits[prefix + "." + typ + "SizeMB"] || 0}
                    onChange={(n) => set(prefix + "." + typ + "SizeMB", n)}
                  />
                  {prefix === "omniRef" && typ === "video" && (
                    <NumberField
                      label="全能参考 · 参考视频时长（秒）"
                      span={2}
                      integer
                      max={60}
                      hint="参考复刻使用静音副本，视频编辑使用完整原片。填 0 沿用默认时长上限。"
                      value={limits["omniRef.videoSeconds"] || 0}
                      onChange={(n) => set("omniRef.videoSeconds", n)}
                    />
                  )}
                  {prefix === "omniRef" && typ === "audio" && (
                    <NumberField
                      label="全能参考 · 参考音频时长（秒）"
                      span={2}
                      integer
                      max={60}
                      hint="每段和所有音频加起来的上限，小程序录音也以此为准；每段至少 2 秒；0 按官方上限（Seedance 2.5 为 30 秒，其他 15 秒）"
                      value={limits["omniRef.audioSeconds"] || 0}
                      onChange={(n) => set("omniRef.audioSeconds", n)}
                    />
                  )}
                </div>
              )}
            </div>
          );
        })}
    </Section>
  );
}

export default function Capabilities({ model: m, onChange, savedDurations }: SettingsProps & { savedDurations?: number[] }) {
  const e = effectiveModel(m),
    s = m.settings,
    image = m.kind === "image",
    video = m.kind === "video";
  if (!image && !video) return null;
  const acceptsVideo = acceptsRemake(m);
  const editOnly = video && e.modes.length === 1 && e.modes[0] === "video_edit";
  const acceptsEdit = acceptsVideo || (editOnly && m.referenceTypes.includes("video") && s.omniReferences?.video !== false);
  const reference = acceptsVideo && s.remakeReferenceEnabled !== false;
  const resolutionOptions = parameterOptions(
    image ? imageResolutions : videoResolutions,
    [...(s.resolutions || []), ...m.resolutions],
  );
  const ratios = parameterRatios;
  const qualities = parameterOptions(imageQualities, [
    ...(s.qualities || []),
    ...m.qualities,
  ]);
  return (
    <Card title="生成能力">
      <Section
        label="支持的生成方式"
        hint="在上游能力范围内配置；不勾选则沿用上游全部模式"
      >
        <Chips
          options={m.modes}
          selected={s.modes || m.modes}
          labels={modeLabels}
          onChange={(modes) => onChange({ modes })}
        />
      </Section>
      {video && (
        <Section label="一键复刻与编辑模式" hint={editOnly ? "编辑专用模型只接收视频编辑请求。开启前请先在中转站勾选编辑线路。" : !acceptsVideo ? "请先启用全能参考和参考视频。"
          : officialModel(m) ? "方舟直连模型仅支持参考复刻。"
          : "小程序优先推荐可用的视频编辑模型，用户也可选择参考复刻。两项可独立设置，开启视频编辑时会核对中转站是否有已开启视频编辑的线路。视频编辑同时用于 Agent 编辑模式：用户要替换项目视频里的人物时，Agent 会推荐并默认选用开启了视频编辑的模型。"}>
          <div className="config-inline">
            <label className="config-toggle">
              <input type="checkbox" checked={reference} disabled={!acceptsVideo}
                onChange={e => onChange({ remakeReferenceEnabled: e.target.checked })} />
              <span>参考复刻</span>
              <small>{reference ? "开启" : "关闭"}</small>
            </label>
            {!officialModel(m) && (
              <label className="config-toggle">
                <input type="checkbox" checked={!!s.remakeVideoEditEnabled}
                  disabled={!acceptsEdit && !s.remakeVideoEditEnabled}
                  onChange={e => onChange({ remakeVideoEditEnabled: e.target.checked })} />
                <span>视频编辑</span>
                <small>{s.remakeVideoEditEnabled ? "开启" : "关闭"}</small>
              </label>
            )}
          </div>
        </Section>
      )}
      {video && (
        <Section
          label="视频生成计费"
          hint="按次模式按输出清晰度定价；按时长模式使用时长 × 清晰度矩阵，切换不删除已有价格。"
        >
          <label className="config-toggle">
            <input
              type="checkbox"
              checked={s.videoBillingMode === "per_request"}
              onChange={(e) =>
                onChange({
                  videoBillingMode: e.target.checked
                    ? "per_request"
                    : "duration",
                })
              }
            />
            <span>
              {s.videoBillingMode === "per_request" ? "按次计费" : "按时长计费"}
            </span>
          </label>
        </Section>
      )}
      {image && e.modes.includes("i2i") && (
        <Section label="图生图参数">
          <div className="config-grid">
            <NumberField
              label="最大参考图数量"
              span={2}
              integer
              max={20}
              value={s.maxRefImages || 0}
              onChange={(maxRefImages) => onChange({ maxRefImages })}
              hint="0 沿用上游声明的数量；填写后以此为准，可超过上游声明（请确认上游实际支持）"
            />
            <NumberField
              label="单张参考图大小（MB）"
              span={2}
              max={50}
              value={s.maxRefImageSizeMB || 0}
              onChange={(maxRefImageSizeMB) => onChange({ maxRefImageSizeMB })}
              hint="0 沿用平台 50 MB 限制"
            />
          </div>
        </Section>
      )}
      {video && e.modes.includes("i2v") && (
        <ReferenceLimits
          model={m}
          onChange={onChange}
          prefix="i2v"
          label="图生视频 · 参考图"
        />
      )}
      {video && e.modes.includes("keyframe") && (
        <ReferenceLimits
          model={m}
          onChange={onChange}
          prefix="keyframe"
          label="首尾帧 · 参考图"
        />
      )}
      {video && (editOnly || e.modes.includes("omni_ref")) && (
        <ReferenceLimits
          model={m}
          onChange={onChange}
          prefix="omniRef"
          label="全能参考 · 素材能力与限制"
          types={["image", "video", "audio"]}
        />
      )}
      {/* After the section, so its 0-means-default hint stays with its own fields. */}
      {acceptsVideo && (
        <RefVideoTotal model={m} onChange={onChange} />
      )}
      {image && (
        <Section
          label="支持画质"
          hint={
            "可自由配置，由中转站校验；全部取消后，小程序隐藏画质选择，默认使用最高可用档位。"
          }
        >
          <Chips
            options={qualities}
            selected={s.qualities || m.qualities}
            labels={Object.fromEntries(
              qualities.map((v) => [v, qualityLabels[v.toLowerCase()] || v]),
            )}
            onChange={(qualities) =>
              onChange({ qualities, hideQuality: qualities.length === 0 })
            }
          />
        </Section>
      )}
      {video && <DurationChoices model={m} onChange={onChange} savedDurations={savedDurations} />}
      <Section
        label="支持清晰度"
        hint={image ? "可自由配置，由中转站校验；全部取消后，小程序隐藏清晰度选择，默认使用最高可用档位。" : "可自由配置，由中转站校验；全部取消后，小程序隐藏清晰度选择，生成使用默认档位。"}
      >
        <Chips
          options={resolutionOptions}
          selected={s.resolutions || m.resolutions}
          labels={Object.fromEntries(
            resolutionOptions.map((r) => [
              r,
              r === "auto" ? "自动" : r.toUpperCase(),
            ]),
          )}
          onChange={(resolutions) =>
            onChange({ resolutions, hideResolution: resolutions.length === 0 })
          }
        />
      </Section>
      <Section
        label="支持比例"
        hint="至少保留一个比例；已选项会同步到小程序，由中转站校验实际支持的比例。"
      >
        <Chips
          options={ratios}
          minimum={1}
          selected={s.ratios || m.ratios}
          onChange={(ratios) => onChange({ ratios })}
        />
      </Section>
    </Card>
  );
}
