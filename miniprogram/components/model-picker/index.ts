// The model a generation runs on, shown as one row; tapping it opens a
// sheet of the models that fit (utils/model-pick.ts builds the list and
// remembers the pick). Emits change {id}.
type ModelItem = { id: string; label: string; iconURL?: string; iconName?: string; description?: string };

Component({
  properties: {
    models: { type: Array, value: [] },
    value: { type: String, value: "" },
    title: { type: String, value: "选择模型" },
    disabled: { type: Boolean, value: false },
    compact: { type: Boolean, value: false },
    variant: { type: String, value: "both" },
    scope: { type: String, value: "" },
  },
  data: { open: false, current: null as ModelItem | null, activeIndex: 0 },
  pageLifetimes: {
    hide() {
      if (this.data.open) this.hide();
    },
  },
  observers: {
    "models, value"(models: ModelItem[], value: string) {
      const activeIndex = Math.max(0, models.findIndex((m) => m.id === value));
      this.setData({ current: models[activeIndex] || null, activeIndex });
      if (models.length < 2 && this.data.open) this.hide();
    },
    "scope, disabled"() {
      if (this.data.open) this.hide();
    },
  },
  methods: {
    show() {
      if (this.data.disabled || this.data.models.length < 2) return;
      if (this.data.variant === "trigger") this.triggerEvent("open");
      else this.setData({ open: true });
    },
    hide() {
      this.setData({ open: false });
    },
    pick(e: WechatMiniprogram.TouchEvent) {
      const id = e.currentTarget.dataset.id as string;
      if (!this.data.open || this.data.disabled) return;
      this.hide();
      if (id !== this.data.value && this.data.models.some((m: ModelItem) => m.id === id))
        this.triggerEvent("change", { id });
    },
  },
});
