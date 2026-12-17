// The model a generation runs on, shown as one row; tapping it opens a
// sheet of the models that fit (utils/model-pick.ts builds the list and
// remembers the pick). Emits change {id}.
type ModelItem = { id: string; label: string; group?: string };

Component({
  properties: {
    models: { type: Array, value: [] },
    value: { type: String, value: "" },
    title: { type: String, value: "选择模型" },
    disabled: { type: Boolean, value: false },
    compact: { type: Boolean, value: false },
    variant: { type: String, value: "both" },
    scope: { type: String, value: "" },
    prices: { type: Object, value: {} },
  },
  data: { open: false, current: null as ModelItem | null, activeIndex: 0, groups: [] as string[], group: "" },
  lifetimes: {
    attached() {
      if (this.data.variant === "chat") this.show();
    },
  },
  pageLifetimes: {
    hide() {
      if (this.data.open) this.hide();
    },
  },
  observers: {
    "models, value"(models: ModelItem[], value: string) {
      const activeIndex = Math.max(0, models.findIndex((m) => m.id === value));
      const current = models[activeIndex] || null;
      const groups = [...new Set(models.map(m => m.group || ""))];
      const tabs = groups.length > 1 && groups.length < models.length;
      this.setData({ current, activeIndex, groups: tabs ? groups : [], group: tabs ? current.group : "" });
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
      else this.setData({ open: true, group: this.data.groups.length ? this.data.current?.group : "" });
    },
    filter(e: WechatMiniprogram.TouchEvent) {
      const group = e.currentTarget.dataset.group;
      if (this.data.groups.includes(group)) this.setData({ group });
    },
    hide() {
      this.setData({ open: false });
      if (this.data.variant === "chat") this.triggerEvent("close");
    },
    pick(e: WechatMiniprogram.TouchEvent) {
      const id = e.currentTarget.dataset.id as string;
      if (!this.data.open || this.data.disabled) return;
      if (id !== this.data.value && this.data.models.some((m: ModelItem) => m.id === id && (!this.data.group || m.group === this.data.group)))
        this.triggerEvent("change", { id });
      this.hide();
    },
  },
});
