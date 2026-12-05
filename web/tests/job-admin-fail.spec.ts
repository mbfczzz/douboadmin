import { expect, test } from "@playwright/test";
import { mockLogin } from "./mock-login";
import { confirmSubmission } from "./helpers";

// 生成任务 → 主动失败: only a queued or running job offers it; the reason
// (what the user reads in 生成详情) is asked for and sent as written.
const now = new Date().toISOString();
const job = (id: string, status: string) => ({
  id,
  userId: "u1",
  status,
  input: { kind: "video", prompt: "海边日落", model: "m", resolution: "720p", ratio: "9:16", duration: 5, assets: [] },
  modelName: "视频模型",
  progress: status === "running" ? 40 : status === "queued" ? 0 : 100,
  attempts: 1,
  createdAt: now,
  updatedAt: now,
  costUnits: 900,
  billingState: status === "succeeded" ? "charged" : "reserved",
  userName: "王小明",
  userPhone: "13800000000",
  demo: false,
});

for (const width of [1440, 390]) {
  test(`a queued or running job is failed with the reason its user will read at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await mockLogin(page);
    const jobs = [job("running-job", "running"), job("queued-job", "queued"), job("done-job", "succeeded")];
    await page.route("**/api/admin/jobs?*", (r) => r.fulfill({ json: { items: jobs, total: jobs.length, page: 1 } }));
    await page.route("**/api/admin/models", (r) => r.fulfill({ json: [] }));
    const posts: { path: string; body: unknown }[] = [];
    await page.route("**/api/admin/jobs/*/fail", (route) => {
      const body = route.request().postDataJSON() as { reason: string };
      posts.push({ path: new URL(route.request().url()).pathname, body });
      jobs[0] = { ...jobs[0], status: "failed", progress: 100, billingState: "released" };
      return route.fulfill({ json: { ok: true } });
    });
    await page.goto("/#jobs");
    const rows = page.locator("tbody tr, article.mobile-record"); // cards on a narrow screen
    await expect(rows.nth(0).getByRole("button")).toHaveText([/详情/, "主动失败"]);
    await expect(rows.nth(1).getByRole("button")).toHaveText([/详情/, "主动失败"]);
    await expect(rows.nth(2).getByRole("button", { name: "主动失败" })).toHaveCount(0);
    await rows.nth(0).getByRole("button", { name: "主动失败", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "主动失败" });
    await expect(dialog).toContainText("原样显示在用户的生成详情里");
    const field = dialog.getByLabel("失败原因（用户可见）");
    await field.fill("错");
    await expect(dialog.getByRole("button", { name: "确认失败", exact: true })).toBeDisabled();
    await field.fill("参考图涉及版权，请更换素材后重新提交");
    await page.screenshot({ path: `../.runtime/job-admin-fail-${width}.png`, animations: "disabled" });
    await dialog.getByRole("button", { name: "确认失败", exact: true }).click();
    await expect(page.getByRole("dialog", { name: "确认主动失败" })).toContainText("失败原因（用户可见）");
    await confirmSubmission(page);
    await expect(dialog).toHaveCount(0);
    expect(posts).toEqual([
      { path: "/api/admin/jobs/running-job/fail", body: { reason: "参考图涉及版权，请更换素材后重新提交" } },
    ]);
    await expect(page.getByText("任务已标记失败，积分已退回，用户可在生成详情看到原因")).toBeVisible();
    await expect(rows.nth(0).getByRole("button", { name: "主动失败" })).toHaveCount(0);
  });
}
