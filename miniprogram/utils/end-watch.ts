// Lists load their next batch when their end comes into view. A page's
// onReachBottom fires once on arriving, so one that came while a batch was
// loading was lost and a reader already at the end waited for nothing.
// Watching the end again once a batch is shown reports at once (from
// initialRatio 0) whether it is still in view, so a short list fills on.
type Owner = { createIntersectionObserver?(options: Record<string, unknown>): WechatMiniprogram.IntersectionObserver };

export function watchEnd(owner: Owner, selector: string, onEnd: () => void, old?: WechatMiniprogram.IntersectionObserver) {
  old?.disconnect();
  if (typeof owner.createIntersectionObserver !== "function") return undefined;
  const watch = owner.createIntersectionObserver({}).relativeToViewport({ bottom: 200 });
  watch.observe(selector, (r: { intersectionRatio: number }) => {
    if (r.intersectionRatio > 0) onEnd();
  });
  return watch;
}
