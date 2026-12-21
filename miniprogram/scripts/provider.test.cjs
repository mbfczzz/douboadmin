const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");

const code = (c) => ({ code: c, qr: "data:image/png;base64,AAAA" });
const branch = {
  name: "华东分公司",
  status: "active",
  role: "branch",
  members: 0,
  codes: {
    member: code("ABCD2345"),
    s1: code("KMNP2345"),
    s2: code("WXYZ6789"),
  },
  children: [
    {
      id: "s1",
      name: "王五",
      role: "s1",
      status: "pending",
      members: 0,
      account: "",
      scanned: true,
      createdAt: "2026-11-10T08:00:00Z",
    },
  ],
  account: "13900000001",
  owner: false,
};

test("a 分公司 switches between its three codes and sees what is below it", async () => {
  const h = harness(),
    page = h.page("provider");
  h.api.request = async (path) => path.startsWith("/provider/children?")
    ? {items:branch.children,page:1,total:1,size:20} : branch;
  page.onLoad({});
  await page.load();
  assert.equal(page.data.roleName, "分公司");
  assert.deepEqual(
    JSON.parse(JSON.stringify(page.data.tabs.map((t) => t.label))),
    ["一级服务商邀请码", "二级服务商邀请码", "合伙人开通码"],
  );
  assert.equal(page.data.shown.code, "KMNP-2345");
  page.switchTab({ currentTarget: { dataset: { tab: "s2" } } });
  assert.equal(page.data.shown.code, "WXYZ-6789");
  assert.match(page.data.note, /二级服务商/);
  page.switchTab({ currentTarget: { dataset: { tab: "member" } } });
  assert.equal(page.data.shown.code, "ABCD-2345");
  assert.match(page.data.note, /直接归属当前服务商/);
  assert.equal(page.data.children[0].roleName, "一级服务商");
  assert.equal(page.data.children[0].date, "2026-11-10");
});

test("S2 direct members retry, paginate, deduplicate and refresh", async () => {
  const h = harness(), page = h.page("provider");
  const first = { id: "one", name: "小张", phone: "13900000024", date: "2026-12-01" };
  let retry = false, total = 2;
  h.api.request = async path => {
    if (path === "/provider?children=paged") return { ...branch, role: "s2", members: total };
    if (path === "/provider/members?page=1") return { items: [first], page: 1, total };
    assert.equal(path, "/provider/members?page=2");
    if (!retry) throw new Error("加载失败");
    return { items: [first, { ...first, id: "two" }], page: 2, total };
  };
  await page.load();
  assert.equal(page.data.members[0].phone, "13900000024");
  await page.moreMembers();
  assert.equal(page.data.memberPage, 1);
  assert.equal(page.data.memberError, "加载失败");
  retry = true;
  await page.moreMembers();
  assert.equal(page.data.members.length, 2);
  assert.equal(page.data.memberError, "");
  total = 0;
  await page.load();
  assert.equal(page.data.members.length, 0);
});

test("a late member page cannot replace a refreshed list", async () => {
  const h = harness(), page = h.page("provider");
  let release;
  page.setData({ center: { ...branch, members: 1 } });
  h.api.request = () => new Promise(resolve => { release = resolve; });
  const pending = page.moreMembers();
  h.api.request = async () => ({ ...branch, role: "s2" });
  await page.load();
  release({ items: [{ id: "stale" }], total: 1, page: 1 });
  await pending;
  assert.equal(page.data.members.length, 0);
  assert.equal(page.data.center.members, 0);
});

test("membership changes during paging restart from the latest first page", async () => {
  const h = harness(), page = h.page("provider");
  let total = 2;
  h.api.request = async path => {
    if (path === "/provider?children=paged") return { ...branch, role: "s2", members: total };
    if (path.endsWith("page=1")) return { items: [{ id: String(total) }], page: 1, total };
    total = 1;
    return { items: [], page: 2, total };
  };
  await page.load();
  await page.moreMembers();
  assert.equal(page.data.center.members, 1);
  assert.equal(page.data.members.length, 1);
  assert.equal(page.data.members[0].id, "1");
  assert.equal(page.data.memberPage, 1);
});

test("member rows clear on a permission change and when leaving", async () => {
  const page = harness().page("provider");
  page.setData({ center: branch, members: [{ id: "one" }], memberPage: 1 });
  page.onHide();
  assert.equal(page.data.members.length, 0);
  const h = harness(), other = h.page("provider");
  other.setData({ center: { ...branch, members: 2 }, members: [{ id: "one" }], memberPage: 1 });
  h.api.request = async () => { throw Object.assign(new Error("已停用"), { status: 403 }); };
  await other.moreMembers();
  assert.equal(other.data.members.length, 0);
  assert.equal(other.data.memberPage, 0);
  assert.equal(other.data.memberError, "已停用");
});

test("session expiry or switch clears previously visible phone numbers", async () => {
  const h = harness(), page = h.page("provider");
  for (const error of [new h.api.AuthCancelledError(), new h.api.SessionExpiredError()]) {
    page.setData({ center: { ...branch, members: 2 }, members: [{ id: "one", phone: "13900000024" }], memberPage: 1 });
    h.api.request = async () => { throw error; };
    await page.moreMembers();
    assert.equal(page.data.members.length, 0);
    assert.equal(page.data.memberPage, 0);
    assert.equal(page.data.memberLoading, false);
  }
});

test("an S2 has only its 合伙人开通码", async () => {
  const h = harness(),
    page = h.page("provider");
  h.api.request = async () => ({
    ...branch,
    role: "s2",
    codes: { member: code("ABCD2345") },
    children: undefined,
  });
  page.onLoad({});
  await page.load();
  assert.equal(page.data.roleName, "二级服务商");
  assert.equal(page.data.tabs.length, 1);
  assert.equal(page.data.shown.code, "ABCD-2345");
});

test("a member's 推广码 uses the same page", async () => {
  const h = harness(),
    page = h.page("provider"),
    paths = [];
  h.api.request = async (path) => {
    paths.push(path);
    return code("PRMO2345");
  };
  page.onLoad({ mode: "promo" });
  await page.load();
  assert.deepEqual(paths, ["/promo"]);
  assert.equal(page.data.shown.code, "PRMO-2345");
  assert.equal(page.data.center, null);
});

test("mini-program cannot open or reset backend login accounts", async () => {
  const h = harness(), page = h.page("provider"), paths=[];
  h.api.request=async path=>{paths.push(path);return path.startsWith("/provider/children?")?{items:[],page:1,total:0,size:20}:{...branch,owner:true,password:"Old12345"}};
  await page.load();
  assert.equal(page.password,undefined);
  assert.equal(page.data.password,undefined);
  assert.ok(!paths.includes("/provider/password"));
});

test("provider children load the next server page and a failed page can be retried", async () => {
  const h=harness(), page=h.page("provider"), paths=[];
  let fail=true;
  h.api.request=async path=>{
    paths.push(path);
    if(path==="/provider?children=paged") return {...branch,children:undefined};
    if(path==="/provider/children?page=1") return {items:branch.children,page:1,size:20,total:21};
    if(path==="/provider/children?page=2") {
      if(fail) throw new Error("加载失败");
      return {items:[{...branch.children[0],id:"old-child",name:"历史下级"}],page:2,size:20,total:21};
    }
    throw new Error("unexpected path "+path);
  };
  page.onLoad({});
  await page.load();
  assert.equal(page.data.childrenTotal,21);
  assert.equal(page.data.childrenPage,1);
  assert.equal(page.data.children.length,1);
  await page.loadChildren();
  assert.equal(page.data.childrenPage,1);
  assert.match(page.data.childrenError,/加载失败/);
  fail=false;
  await page.loadChildren();
  assert.equal(page.data.childrenPage,2);
  assert.equal(page.data.children[1].name,"历史下级");
  assert.equal(page.data.childrenError,"");
  assert.equal(paths.filter(path=>path==="/provider/children?page=2").length,2);
});

test("late provider child response cannot update a hidden page", async ()=>{
  const h=harness(),page=h.page("provider");
  let release;
  h.api.request=()=>new Promise(resolve=>{release=resolve});
  const loading=page.loadChildren(true);
  page.onHide();
  release({items:branch.children,page:1,size:20,total:1});
  await loading;
  assert.equal(page.data.children.length,0);
  assert.equal(page.data.childrenLoading,false);
});

test("我的 shows 服务商中心 to providers and 我的推广码 to members", async () => {
  for (const [kind, mode] of [
    ["branch", "provider"],
    ["s2", "provider"],
    ["member", "promo"],
    ["", ""],
  ]) {
    const h = harness();
    await h.api.signIn();
    const page = h.page("mine");
    h.api.request = async (path) => (path === "/me/role" ? { kind } : []);
    await page.loadIdentity();
    assert.equal(page.data.roleMenu?.mode || "", mode, kind || "none");
  }
});

test("我的 shows 游客 beside the nickname without a business menu", async () => {
  const h = harness();
  await h.api.signIn();
  const page = h.page("mine");
  h.api.request = async (path) => (path === "/me/role" ? { kind: "visitor", label: "游客" } : []);
  await page.loadIdentity();
  assert.equal(page.data.roleLabel, "游客");
  assert.equal(page.data.roleMenu, null);
});

test("the profile page shows the account's role from the shared catalog", async () => {
  const h = harness();
  await h.api.signIn();
  h.api.request = async (path) =>
    path === "/me/role"
      ? { kind: "member", label: "合伙人", partner: "华东分公司" }
      : {
          profile: {
            version: 1,
            data: { nickname: "小豆", bio: "", name: "", phone: "" },
          },
        };
  const page = h.page("profile");
  await page.load();
  await new Promise(setImmediate);
  assert.equal(page.data.identity.label, "合伙人");
});
