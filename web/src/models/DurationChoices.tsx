import { Chips, Section } from "./fields";
import type { SettingsProps } from "./settings";
import { durationChoices, maxConfigVideoSeconds } from "./parameter-options";

export default function DurationChoices({ model, onChange, savedDurations }: SettingsProps & { savedDurations?: number[] }) {
  const selected = model.settings.durations || model.durations;
  const options = durationChoices(model.durations, savedDurations);
  return (
    <Section
      label="支持时长"
      hint={`新增时长最长 ${maxConfigVideoSeconds} 秒。1–30 秒每秒一档，之后每 5 秒一档。至少选择一种模型支持的时长。「全选」勾选 30 秒以内和中转站列出的可选时长，保留原有超过 ${maxConfigVideoSeconds} 秒的选项。`}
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
        // Keep historical selections when selecting all current choices.
        onClick={() =>
          onChange({
            durations: options.filter(
              (n) => n <= 30 || (n > maxConfigVideoSeconds ? selected : model.durations).includes(n),
            ),
          })
        }
      >
        全选时长
      </button>
    </Section>
  );
}
