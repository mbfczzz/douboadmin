import { test, expect } from "@playwright/test";
import { mockLogin } from "./mock-login";

const people = [
  ["王小明", "138****5678"],
  ["Lily 设计工作室", "139****1024"],
  ["张三", ""],
  ["一位名字特别长的用户用来测试省略显示", "137****0001"],
  ["陈", "186****8888"],
];
const rows = (values: number[], extra?: (v: number) => object) =>
  values.map((value, i) => ({
    userId: "u" + i,
    name: people[i % people.length][0],
    phone: people[i % people.length][1] || undefined,
    value,
    ...(extra ? extra(value) : {}),
  }));
const rankings = {
  spent: rows([1250000, 830000, 412300, 96000, 1200], (v) => ({
    count: Math.ceil(v / 20000),
  })),
  paid: rows([100000, 64800, 9900], (v) => ({
    extra: v * 10,
    count: 2,
    ...(v === 64800 ? { refunded: 6480 } : {}),
  })),
  failed: rows([9, 4, 1], (v) => ({ extra: v * 5 })),
  jobs: rows([86, 52, 30, 12, 3, 1], (v) => ({ extra: Math.floor(v * 0.9) })),
  active: rows([7, 6, 6, 3, 1]),
  balance: rows([5200000, 1830000, 400000], (v) => ({
    extra: v > 1000000 ? 20000 : 0,
  })),
  totals: {
    spenders: 23,
    spentUnits: 3100000,
    payers: 5,
    paidFen: 200000,
    creators: 31,
    jobs: 240,
    failed: 20,
    activeUsers: 64,
    activeDays: 150,
  },
};

for (const width of [1440, 390]) {
  test(`用户排行 shows the period's leaderboards at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1400 });
    await mockLogin(page);
    await page.route("**/api/admin/dashboard?*", (route) =>
      route.fulfill({
        json: {
          period: 7,
          models: [],
          events: {},
          days: [
            {
              date: "2026-11-29",
              newUsers: 1,
              activeUsers: 3,
              jobs: 4,
              succeeded: 3,
              failed: 1,
              paidFen: 100,
              refundFen: 0,
              revenueFen: 100,
              spentUnits: 10,
            },
          ],
          breakdown: {
            totalUsers: 20,
            activeUsers: 3,
            creatorUsers: 2,
            payers: 1,
            kinds: {},
            hours: [],
            weekdays: [],
            ordersCreated: 1,
            ordersPaid: 1,
            pointsSold: 1,
            channels: {},
            refunds: 0,
            memberActivations: 0,
            ownerActivations: 0,
            providers: [],
          },
          rankings,
        },
      }),
    );
    await page.getByLabel("统计周期").selectOption("7");
    await page.getByRole("tab", { name: "用户排行" }).click();
    const kpis = page.getByRole("region", { name: "用户概况" });
    await expect(kpis.getByText("近 7 天消费用户")).toBeVisible();
    await expect(kpis.getByText("人均使用 1,347.83 积分")).toBeVisible();
    for (const title of [
      "积分消耗榜",
      "充值榜",
      "积分余额榜",
      "生成次数榜",
      "生成失败榜",
      "活跃天数榜",
    ])
      await expect(page.getByRole("heading", { name: title })).toBeVisible();
    const spent = page.getByRole("list", { name: "积分消耗榜" });
    await expect(spent.locator("li")).toHaveCount(5);
    await expect(spent.locator("li").first()).toContainText("王小明");
    await expect(spent.locator("li").first()).toContainText("12,500 积分");
    await expect(page.getByText("前 5 名占 83.5%")).toBeVisible();
    const paid = page.getByRole("list", { name: "充值榜" });
    await expect(paid.locator("li").first()).toContainText("¥1,000.00");
    await expect(paid.locator("li").nth(1)).toContainText("已退款 ¥64.80");
    await expect(
      page.getByRole("list", { name: "生成失败榜" }).locator("li").first(),
    ).toContainText("共生成 45 次 · 失败率 20.0%");
    // The leader's rank stands above 2nd and 3rd; the same hue for all bars.
    const [first, second] = await spent
      .locator(".rank-no")
      .evaluateAll((els) =>
        els.slice(0, 2).map((el) => getComputedStyle(el).backgroundColor),
      );
    expect(first).not.toBe(second);
    await expect(
      page.getByRole("list", { name: "积分余额榜" }).locator("li").first(),
    ).toContainText("含待结算 200 积分");
    // Bars scale to the leader; nothing overflows the page.
    const bars = spent.locator(".rank-bar i");
    expect(await bars.first().evaluate((el) => el.style.width)).toBe("100%");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(width);
    await page.locator(".rank-kpis").scrollIntoViewIfNeeded();
    if (width === 1440) {
      // Today everyone active has one day: that board is left out.
      await page.getByLabel("统计周期").selectOption("1");
      await expect(
        page.getByRole("heading", { name: "积分消耗榜" }),
      ).toBeVisible();
      await expect(
        page.getByRole("heading", { name: "活跃天数榜" }),
      ).toHaveCount(0);
      await page.getByLabel("统计周期").selectOption("7");
      await expect(
        page.getByRole("heading", { name: "活跃天数榜" }),
      ).toBeVisible();
    }
    await page.screenshot({
      path: `../.runtime/overview-rankings-${width}.png`,
      fullPage: true,
    });
  });
}
