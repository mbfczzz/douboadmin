import { Chips, Section } from "./fields";
import type { SettingsProps } from "./settings";
import { durationChoices, maxVideoSeconds } from "./parameter-options";

export default function DurationChoices({ model, onChange }: SettingsProps) {
  const selected = model.settings.durations || model.durations;
  const options = durationChoices(model.durations, selected);
  return (
    <Section
      label="支持时长"
      hint={`1–30 秒每秒一档，30 秒以上每 5 秒一档，最长 ${maxVideoSeconds} 秒（中转站列出的其他时长也会显示）；至少选择一种，只选模型实际支持的，由中转站校验。「全选」只选 30 秒以内和中转站列出的时长。`}
    >
      <Chips
        minimum={1}
        options={options.map((n) => n + "s")}
        selected={selected.map((n) => n + "s")}
        onChange={(values) =>
          onChange({ durations: values.map((v) => parseInt(v)) })
        }
      />
      <button
        type="button"
        className="config-ghost"
        // Every length to 30 s and those the relay lists: not every 5 s to
        // 120 (most models make none of them).
        onClick={() =>
          onChange({
            durations: options.filter(
              (n) => n <= 30 || model.durations.includes(n),
            ),
          })
        }
      >
        全选时长
      </button>
    </Section>
  );
}
