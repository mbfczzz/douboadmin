import { test, expect } from "@playwright/test";
import { mockLogin } from "./mock-login";

// The relay names the platform's own balance and price in what it answers.
const answered =
  "provider unavailable: HTTP 403 insufficient_user_quota: 预扣费额度失败, 用户剩余额度: ¥1.50, 需要预扣费额度: ¥2.75";
const wrapped = `中转服务 HTTP 503（业务码 5006，provider_unavailable）：${answered}`;
const job = {
  id: "qa-job",
  userId: "qa-user",
  progress: 0,
  attempts: 1,
  retryable: false,
  demo: false,
  modelName: "质检视频模型",
  costUnits: 21600,
  input: { kind: "video", model: "qa-video", prompt: "海边散步", assets: [] },
  createdAt: "2026-12-27T04:43:40Z",
  updatedAt: "2026-12-27T04:43:41Z",
};
const submitted = {
  id: "1",
  at: "2026-12-27T04:43:41Z",
  category: "model",
  action: "提交生成",
  actorType: "user",
  method: "POST",
  path: "/openapi/v1/generations",
  status: 503,
  durationMs: 447,
  request: '{"duration":45}',
  response: JSON.stringify({ error: { code: 5006, message: answered } }),
  error: wrapped,
};
const execution = { modelKey: "qa", startedAt: "2026-12-27T04:43:40Z" };

for (const [name, seen, record] of [
  [
    "a refused submission",
    "当前模型暂不可用，请稍后再试。",
    {
      job: {
        ...job,
        status: "failed",
        billingState: "released",
        error: "当前模型暂不可用，请稍后再试。",
      },
      execution: { ...execution, phase: "failed", errorCause: wrapped },
      calls: [submitted],
      publicError: { message: "系统异常，请稍后再试" },
    },
  ],
  [
    "a task whose status could not be read",
    "查询上游任务失败",
    {
      job: { ...job, status: "running", billingState: "reserved" },
      execution: {
        ...execution,
        phase: "polling",
        taskId: "task-x",
        note: `查询上游任务失败：${wrapped}`,
      },
      calls: [
        { ...submitted, status: 200, error: "", response: '{"id":"task-x"}' },
        { ...submitted, id: "2", method: "GET", action: "查询生成结果" },
      ],
    },
  ],
  [
    "a task waiting to be sent again",
    "进行中的任务过多，请等待任务结束后再提交。",
    {
      job: { ...job, status: "running", billingState: "reserved" },
      execution: {
        ...execution,
        phase: "retry_submit",
        note: "进行中的任务过多，请等待任务结束后再提交。",
        errorCause: wrapped,
      },
      calls: [submitted],
    },
  ],
] as const)
  test(`the relay's own words are not shown for ${name}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockLogin(page);
    await page.route("**/api/admin/jobs?*", (route) =>
      route.fulfill({
        json: { items: [record.job], page: 1, size: 20, total: 1, models: [] },
      }),
    );
    await page.route("**/api/admin/jobs/qa-job/detail", (route) =>
      route.fulfill({
        json: { inputs: [], polls: 1, morePolls: false, ...record },
      }),
    );
    await page.goto("/#jobs");
    await page.getByRole("button", { name: /详情/ }).first().click();
    const d = page.getByRole("dialog", { name: "生成记录详情" });
    await expect(d).toContainText(seen);
    const calls = d.getByRole("region", { name: "模型调用" });
    await expect(calls).toContainText("503");
    await expect(calls).toContainText('"duration": 45');
    for (const theirs of ["额度", "insufficient_user_quota", "中转服务 HTTP"])
      await expect(d).not.toContainText(theirs);
    await expect(d.locator(".error")).toHaveCount(0);
  });
