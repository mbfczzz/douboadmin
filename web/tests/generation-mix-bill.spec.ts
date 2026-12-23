import { test, expect } from "@playwright/test";
import { mockLogin } from "./mock-login";

const job = {
  id: "qa-job", userId: "qa-user", status: "succeeded", progress: 100, attempts: 2,
  retryable: false, demo: false, modelName: "AI混剪", costUnits: 310, billingState: "charged",
  input: { kind: "mix", model: "mix", prompt: "旅行", duration: 30, assets: [] },
  createdAt: "2026-12-23T12:12:00Z", updatedAt: "2026-12-23T12:14:00Z",
};

test("a mix's detail lists what each sound cost", async ({ page }) => {
  await mockLogin(page);
  await page.route("**/api/admin/jobs?*", (route) =>
    route.fulfill({ json: { items: [job], page: 1, size: 20, total: 1, models: [] } }),
  );
  await page.route("**/api/admin/jobs/qa-job/detail", (route) =>
    route.fulfill({
      json: {
        job,
        inputs: [], execution: null, calls: [], polls: 0, morePolls: false,
        mixBill: [
          { part: "music", seconds: 19, units: 100, costFen: 10 },
          { part: "cut", seconds: 1, units: 10, costFen: 1 },
          { part: "voice", times: 1, units: 200 },
        ],
        mixSettled: true,
      },
    }),
  );
  await page.getByRole("button", { name: "生成任务", exact: true }).click();
  await page.locator("tbody tr").first().getByRole("button", { name: /详情/ }).click();
  const bill = page.getByRole("region", { name: "费用明细" });
  await expect(bill).toContainText("AI 配乐 · 19 秒");
  await expect(bill).toContainText("成本约 ¥0.10");
  await expect(bill).toContainText("转场音效 · 1 秒");
  await expect(bill).toContainText("AI 配音 · 1 次");
  await expect(bill).toContainText("2 积分");
  await bill.scrollIntoViewIfNeeded();
  await page.screenshot({ path: "/tmp/mix-bill.png" });
});
