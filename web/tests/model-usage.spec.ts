import { test, expect, type Page } from "@playwright/test";
import { login } from "./helpers";

const sample = [
  ["Seedance 2.5 官方", "video", 3910, 65, 25, 52300],
  ["GPT Image 2（低价 1）", "image", 2286, 198, 16, 12400],
  ["DeepSeek V4 Pro", "chat", 1788, 12, 0, 3400],
  ["Seedream 5.0 Pro", "image", 630, 255, 15, 23250],
  ["豆包语音合成", "audio", 632, 0, 0, 1800],
  ["Seedance 2.0 mini", "video", 341, 185, 0, 61200],
  ["GPT Image 2（标准）", "image", 128, 60, 0, 20150],
  ["豆包 · 深度思考", "chat", 120, 0, 0, 5400],
  ["可灵视频 3.0", "video", 17, 0, 0, 81020],
  ["即梦视频 极速版", "video", 0, 2, 0, 0],
  ["新图像模型", "image", 0, 0, 1, 0],
  ["长期未用模型", "chat", 0, 0, 0, 0],
] as const;
const models = sample.map(
  ([name, kind, succeeded, failed, pending, ms], i) => ({
    name,
    kind,
    model: "private-upstream-" + i,
    succeeded,
    failed,
    pending,
    calls: succeeded + failed + pending,
    timed: succeeded,
    durationMs: ms * succeeded,
    known: i === 3 ? succeeded : succeeded + failed + pending,
    estimatedMicros: succeeded * 23000,
  }),
);
const setup = async (page: Page) => {
  await page.route("**/api/admin/dashboard?*", (route) =>
    route.fulfill({
      json: {
        models: [...models].reverse(),
        days: [
          {
            date: "2026-12-13",
            jobs: 4100,
            succeeded: 3900,
            failed: 200,
            spentUnits: 540000,
            newUsers: 32,
            activeUsers: 320,
            paidFen: 150000,
            refundFen: 0,
            revenueFen: 150000,
            paidOrders: 33,
            uv: 1247,
            pv: 2560,
          },
        ],
        breakdown: {
          kinds: {},
          channels: {},
          providers: [],
          totalUsers: 2000,
          activeUsers: 320,
          creatorUsers: 127,
          payers: 31,
        },
        events: {},
        points: {
          spentUnits: 540000,
          imageUnits: 200000,
          videoUnits: 300000,
          otherUnits: 40000,
          reservedUnits: 38000,
          releasedUnits: 15500,
          chargedJobs: 3900,
          reservedJobs: 22,
        },
      },
    }),
  );
  await login(page);
  await page.getByRole("tab", { name: "模型调用" }).click();
  return page.getByRole("region", { name: "模型调用统计" });
};

test("model data uses display names, elapsed samples, all rows, sorting and a separate history query", async ({
  page,
}) => {
  let totals = 0;
  await page.route("**/api/admin/dashboard/models", (route) => {
    totals++;
    return route.fulfill({
      json: [
        {
          ...models[0],
          name: "历史调用测试",
          calls: 9000,
          succeeded: 7500,
          failed: 500,
          pending: 1000,
          timed: 1,
          durationMs: 12500,
        },
      ],
    });
  });
  const panel = await setup(page);
  await expect(panel).not.toContainText("private-upstream");
  await expect(panel.locator("tbody tr")).toHaveCount(10);
  const top = panel.locator("tbody tr").first();
  await expect(top).toContainText("Seedance 2.5 官方");
  await expect(top.locator(".m-calls")).toContainText("4,000");
  await expect(top.locator(".m-succeeded")).toContainText("3,910");
  await expect(top.locator(".m-failed")).toContainText("65");
  await expect(top.locator(".m-time")).toContainText("52.3 秒");
  await expect(top.locator(".m-rate")).toContainText("98.4%");
  await page.setViewportSize({ width: 1440, height: 1380 });
  await panel.screenshot({ path: "../.runtime/usage-wide.png" });
  await panel.getByLabel("下一页").click();
  await expect(panel.locator("tbody tr")).toHaveCount(2);
  await expect(top.locator(".m-rate")).toContainText("—");
  await expect(top.locator(".m-time")).toContainText("—");
  await panel.getByRole("button", { name: "失败次数" }).click();
  await expect(top).toContainText("Seedream 5.0 Pro");
  await panel.getByLabel("模型类型").selectOption({ label: "图片" });
  await expect(panel.locator("tbody tr")).toHaveCount(4);
  await expect(panel).toContainText("新图像模型");
  await panel.getByLabel("模型类型").selectOption("");
  await panel.getByLabel("搜索模型名称").fill("deepseek");
  await expect(top).toContainText("DeepSeek V4 Pro");
  await panel.getByLabel("搜索模型名称").fill("未匹配");
  await expect(panel.getByRole("status")).toBeVisible();
  expect(totals).toBe(0);
  await panel.getByRole("button", { name: "历史累计" }).click();
  await expect(panel).toContainText("历史调用测试");
  await expect(panel).toContainText("93.8%");
  await expect(panel).toContainText("12.5 秒");
  expect(totals).toBeGreaterThan(0);
  const reads = totals;
  await panel.getByRole("button", { name: "刷新累计" }).click();
  await expect.poll(() => totals).toBe(reads + 1);
  await page.getByLabel("统计周期").selectOption("7");
  await expect(panel.getByRole("button", { name: "近 7 天" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(panel).not.toContainText("历史调用测试");
});

test("no horizontal overflow, including narrow screen, long name and idle models", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 920 });
  const panel = await setup(page);
  for (const width of [1280, 1100, 960, 770, 720, 390, 320]) {
    await page.setViewportSize({ width, height: 920 });
    await expect(panel.locator("tbody tr")).toHaveCount(10);
    expect(
      await panel.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
      String(width),
    ).toBe(true);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
      String(width),
    ).toBeLessThanOrEqual(width);
    const label = panel.locator(".usage-name b").first();
    expect(
      await label.evaluate((el) => el.getBoundingClientRect().height),
      String(width),
    ).toBeLessThan(65);
    if (width === 390 || width === 1100 || width === 320) {
      const sorter = await panel.getByLabel("排序指标").boundingBox();
      const manage = await panel
        .getByRole("button", { name: "管理模型" })
        .boundingBox();
      expect(Math.abs(sorter!.y - manage!.y)).toBeLessThan(5);
      await panel.evaluate((el) =>
        window.scrollBy(0, el.getBoundingClientRect().top - 88),
      );
      const box = await panel.boundingBox();
      await page.screenshot({
        path: "../.runtime/usage-" + width + ".png",
        animations: "disabled",
        clip: { x: box!.x, y: box!.y, width: box!.width, height: 800 },
      });
    }
  }
  await panel.getByLabel("排序指标").selectOption("time");
  await expect(panel.locator("tbody tr").first()).toContainText("可灵视频");
  await panel.getByLabel("切换为升序").click();
  await expect(panel.locator("tbody tr").first()).toContainText("豆包语音合成");
});

test("dashboard history errors can be retried and an empty result never fabricates numbers", async ({
  page,
}) => {
  let fail = true;
  await page.route("**/api/admin/dashboard/models", (route) =>
    fail
      ? route.fulfill({ status: 503, json: { error: "统计暂时不可用" } })
      : route.fulfill({ json: [] }),
  );
  const panel = await setup(page);
  await panel.getByRole("button", { name: "历史累计" }).click();
  await expect(panel.getByRole("alert")).toContainText("统计暂时不可用");
  fail = false;
  await panel.getByRole("button", { name: "重试" }).click();
  await expect(panel).toContainText("所选时段没有模型调用");
  await expect(panel).not.toContainText("NaN");
  await panel.getByRole("button", { name: "今天" }).click();
  await expect(panel.locator("tbody tr")).toHaveCount(10);
});

test("creation preview links to the full report and all-time data comes from the admin API", async ({
  page,
}) => {
  await setup(page);
  await page.getByRole("tab", { name: "创作", exact: true }).click();
  const preview = page.locator(".model-performance");
  await expect(preview.locator("tbody tr")).toHaveCount(10);
  await preview.getByRole("button", { name: "查看全部" }).click();
  const panel = page.getByRole("region", { name: "模型调用统计" });
  const response = page.waitForResponse(
    (r) =>
      r.url().endsWith("/api/admin/dashboard/models") && r.status() === 200,
  );
  await panel.getByRole("button", { name: "历史累计" }).click();
  const rows = await (await response).json();
  expect(Array.isArray(rows)).toBeTruthy();
  await expect(panel.getByRole("alert")).toHaveCount(0);
});
