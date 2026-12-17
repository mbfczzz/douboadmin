const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

// APP 支付 in the Android app: its own channel (wechat_app), opened with
// wx.miniapp.requestPayment. The mini-program never sends app-pay-v1.
async function fixture(asApp, channel = "wechat_app") {
  const h = harness();
  if (asApp) h.wx.getAppBaseInfo = () => ({ host: { env: "SAAASDK" } });
  h.storage.set("douboSession", { token: "t".repeat(20), userId: "u1", provider: "phone", expiresAt: Date.now() + 3600000 });
  h.wx.getDeviceInfo = () => ({ platform: "android" });
  const info = {
    wallet: { userId: "u1", availableUnits: 0, heldUnits: 0 },
    settings: { rechargeEnabled: true, pointsPerYuan: 100, minRechargeFen: 100, maxRechargeFen: 100000 },
    settingsVersion: 1, paymentReady: true, paymentChannel: channel, pricing: { ready: true, version: "v1" },
  };
  const order = { id: "o1", owner: "u1", data: { userId: "u1", status: "created", channel, amountFen: 1000, pointsUnits: 100000, expiresAt: new Date(Date.now() + 60000).toISOString() } };
  const sent = [];
  h.wx.request = (o) => {
    const route = new URL(o.url).pathname.replace("/api", "");
    sent.push([o.method || "GET", route, o.header?.["X-Doubo-Capabilities"] || ""]);
    let data = {};
    if (route === "/wallet") data = info;
    else if (route === "/orders" && o.method === "POST") data = order;
    else if (route === "/orders/o1/pay") data = { mchId: "m", prepayId: "p", nonceStr: "n", package: "Sign=WXPay", timeStamp: "1", sign: "s" };
    else if (route === "/orders/o1") data = order;
    o.success({ statusCode: 200, data, header: {} });
  };
  return { h, info, order, sent };
}

test("only the app asks for APP 支付", async () => {
  for (const [asApp, cap] of [[true, true], [false, false]]) {
    const { h, sent } = await fixture(asApp);
    await h.service("request").request("/wallet").catch(() => undefined);
    assert.equal(sent.at(-1)[2].includes("app-pay-v1"), cap);
  }
});

test("the app recharges only on its own channel", async () => {
  const { h, info } = await fixture(true);
  const { canRecharge } = h.service("payment");
  assert.equal(canRecharge(info), true);
  assert.equal(canRecharge({ ...info, paymentChannel: "wechat_virtual" }), false);
  assert.equal(canRecharge({ ...info, pricing: { ready: false } }), false);
  assert.equal(canRecharge({ ...info, paymentReady: false }), false);
});

test("the app opens WeChat with the server's APP 支付 parameters", async () => {
  const { h, info } = await fixture(true);
  let params;
  h.wx.miniapp = { requestPayment: (o) => { params = o; o.success(); } };
  const row = await h.service("payment").recharge(info, 1000, "", "custom");
  assert.equal(row.id, "o1");
  assert.deepEqual(
    { mchId: params.mchId, prepayId: params.prepayId, package: params.package, sign: params.sign },
    { mchId: "m", prepayId: "p", package: "Sign=WXPay", sign: "s" },
  );
});

test("leaving WeChat Pay in the app is a cancel, not a failure", async () => {
  for (const fail of [{ errMsg: "requestPayment:fail cancel" }, { errMsg: "x", errCode: -2 }]) {
    const { h, info } = await fixture(true);
    h.wx.miniapp = { requestPayment: (o) => o.fail(fail) };
    await assert.rejects(h.service("payment").recharge(info, 1000, "", "custom"), (e) => e.name === "PaymentCancelledError" || /cancel/i.test(e.constructor.name));
  }
  const { h, info } = await fixture(true);
  h.wx.miniapp = { requestPayment: (o) => o.fail({ errMsg: "fail" }) };
  await assert.rejects(h.service("payment").recharge(info, 1000, "", "custom"), /支付未完成/);
});

test("each client offers 继续支付 only for its own orders", async () => {
  for (const asApp of [true, false]) {
    const { h } = await fixture(asApp);
    const exp = new Date(Date.now() + 600000).toISOString();
    const row = (id, channel) => ({ id, owner: "u1", data: { userId: "u1", status: "created", channel, amountFen: 1000, pointsUnits: 100000, expiresAt: exp, createdAt: exp } });
    const items = [row("a", "wechat_app"), row("j", "wechat_jsapi"), row("v", "wechat_virtual"), row("old", undefined)];
    h.wx.request = (o) => o.success({ statusCode: 200, data: { items, page: 1, size: 20, total: 4 }, header: {} });
    const page = h.page("orders");
    await page.load();
    const payable = page.data.rows.filter((r) => r.canPay).map((r) => r.id);
    assert.deepEqual(payable, asApp ? ["a"] : ["j", "v", "old"]);
  }
});
