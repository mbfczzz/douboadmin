import { Card, Chips, Section } from "./fields";
import { modeLabels, type SettingsProps } from "./settings";

const uses: Record<string, string> = {
  omni_dubbing: "AI 配乐、转场音效、AI 单个音效、AI 配全片",
  video_translation: "视频翻译配音里的「AI 整段翻译」",
  audio_separation: "人声伴奏分离里的「AI 分离」",
  tts: "豆播暂未使用，中转站没有提供音色列表",
};

// Seed Audio: which of the relay's sound modes 豆播 may offer, and where.
export default function SoundModes({ model: m, onChange }: SettingsProps) {
  return (
    <Card title="声音能力">
      {m.modes.length > 0 && (
        <Section label="开放的功能" hint="在上游能力范围内配置；不勾选则沿用上游全部功能">
          <Chips
            options={m.modes}
            selected={m.settings.modes || m.modes}
            labels={modeLabels}
            onChange={(modes) => onChange({ modes })}
          />
        </Section>
      )}
      <Section label="在小程序中的用处">
        {(m.modes.length ? m.modes : Object.keys(uses)).map((mode) => (
          <p className="config-hint" key={mode}>
            {modeLabels[mode] || mode}：{uses[mode] || "暂未使用"}
          </p>
        ))}
      </Section>
      <p className="config-hint">每种功能按秒收积分，在「定价」里设置。</p>
    </Card>
  );
}
