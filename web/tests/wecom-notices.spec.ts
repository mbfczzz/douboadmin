import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";

const body = [
  "> 用户：王小明 13812345678",
  "> 模型：Sd 2.5 flash 特价1（seedance-2.5-flash）",
  "> 错误码：5003 invalid_input",
  "> 上游原文：参考image数量超过模型限制",
  '<font color="comment">同类报错 30 分钟内不再逐条通知，到时汇总。</font>',
].join("\n");
const notice = (
  id: string,
  data: object,
  createdAt = "2026-11-29T05:00:00Z",
) => ({
  id,
  version: 1,
  createdAt,
  data,
});

for (const width of [1440, 390]) {
  test(`运行监控 lists the 企业微信 notices at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1300 });
    await mockLogin(page);
    await page.route("**/api/admin/monitor", (route) =>
      route.fulfill({
        json: {
          pendingAlerts: 0,
          errorsHour: 0,
          instances: [],
          queue: { queued: 0, running: 0, failedHour: 0 },
          database: true,
        },
      }),
    );
    await page.route("**/api/admin/logs?*", (r) =>
      r.fulfill({ json: { items: [], total: 0, page: 1, size: 20 } }),
    );
    await page.route("**/api/admin/alerts?*", (r) =>
      r.fulfill({ json: { items: [], total: 0, page: 1, size: 20 } }),
    );
    await page.route("**/api/admin/wecom-notices?*", (r) =>
      r.fulfill({
        json: {
          items: [
            notice("n1", {
              kind: "failure",
              level: "提醒",
              title: "生成失败 · Sd 2.5 flash 特价1",
              body,
              status: "sent",
              attempts: 1,
              sentAt: "2026-11-29T05:00:01Z",
            }),
            notice(
              "n2",
              {
                kind: "balance",
                level: "严重",
                title: "算力余额偏低",
                body: "> 当前余额：9,000 积分",
                status: "pending",
                attempts: 2,
                nextAt: "2026-11-29T05:20:00Z",
                error: "企业微信返回错误 93000：invalid webhook url",
              },
              "2026-11-29T05:10:00Z",
            ),
            notice(
              "n3",
              {
                kind: "test",
                level: "信息",
                title: "企业微信通知测试",
                body: "> 测试",
                status: "failed",
                attempts: 5,
                error: "企业微信暂时无法连接",
              },
              "2026-11-29T04:00:00Z",
            ),
            notice(
              "n4",
              {
                kind: "registration",
                level: "提醒",
                title: "新的开通申请 · 合伙人",
                body: "> 申请身份：合伙人",
                status: "sent",
                attempts: 1,
              },
              "2026-11-29T03:00:00Z",
            ),
            notice(
              "n5",
              {
                kind: "payment",
                level: "信息",
                title: "充值到账 · ¥30.00",
                body: "> 金额：¥30.00，到账 3000 积分",
                status: "sending",
                attempts: 1,
              },
              "2026-11-29T02:00:00Z",
            ),
          ],
          total: 5,
          page: 1,
          size: 20,
        },
      }),
    );
    if (width < 640)
      await page.getByRole("button", { name: "切换菜单", exact: true }).click();
    await page.getByRole("button", { name: "运行监控", exact: true }).click();
    const panel = page.locator(".monitor-notices");
    await expect(
      panel.getByRole("heading", { name: "企业微信通知" }),
    ).toBeVisible();
    const rows = panel.locator(width < 640 ? "article.mobile-record" : "tbody tr");
    await expect(rows).toHaveCount(5);
    await expect(rows.nth(0)).toContainText("等待重试");
    await expect(rows.nth(0)).toContainText("invalid webhook url");
    await expect(rows.nth(1)).toContainText("已发送");
    await rows.nth(1).getByText("生成失败 · Sd 2.5 flash 特价1").click();
    await expect(rows.nth(1).locator("pre")).toContainText(
      "上游原文：参考image数量超过模型限制",
    );
    await expect(rows.nth(1).locator("pre")).not.toContainText("<font");
    await expect(rows.nth(2)).toContainText("发送失败");
    await expect(rows.nth(3)).toContainText("开通申请");
    await expect(rows.nth(4)).toContainText("充值到账");
    await expect(rows.nth(4)).toContainText("发送中");
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth),
    ).toBeLessThanOrEqual(width);
    await panel.scrollIntoViewIfNeeded();
    await page.screenshot({
      path: `../.runtime/wecom-notices-${width}.png`,
      fullPage: true,
    });
  });
}
