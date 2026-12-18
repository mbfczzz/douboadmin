const { test } = require("node:test");
const assert = require("node:assert/strict");
const { harness } = require("./harness.cjs");
const { tap, later, file, project, model, plan, message, fixture, restart } = require("./agent-ux-fixture.cjs");

test("switch during generation preparation cannot combine A's plan with B's material", async()=>{
  const {h,p,cfg}=await fixture();
  let resume;
  cfg.loadConfig=()=>new Promise(done=>{resume=done});
  p.load=async()=>{};
  p.poll=()=>{};
  const sent=[];
  h.api.submitInput=async input=>{sent.push(input); return {id:"j",input}};
  const pending=p.generatePlan(tap({id:message.id}));
  await p.switchProject(tap({id:"B"}));
  resume({models:[model("low")]});
  await pending;
  assert.equal(p.data.session.id,"B");
  assert.equal(sent.length,0);
  assert.equal(p.data.generating,false);
  p.onUnload();
});

test("chat quote depends on the real project, character count and attachments, never draft words",async()=>{
  const {h,p,files}=await fixture();
  const estimates=[];
  h.service("request").request=async(path,method,input)=>{
    estimates.push(input);
    return {units:61,billingEnabled:true,perToken:true};
  };
  p.setData({model:"vision",prompt:"我的猫🐈",attached:files});
  await p.refreshChatPrice();
  assert.equal(estimates[0].sessionId,"A");
  assert.equal(estimates[0].prompt,"字字字字");
  assert.deepEqual(Array.from(estimates[0].assets),["a"]);
  assert.equal(p.chatCeiling,61);
  assert.equal(p.data.priceHint,"每轮最多约 0.61 积分");
  p.onUnload();
});

test("a chat quote above the displayed amount needs confirmation and a decline posts no job",async()=>{
  const h=harness();
  await h.api.signIn();
  let asked=0,posted=0;
  h.wx.showModal=async()=>{asked++;return {confirm:false}};
  h.wx.request=o=>{
    if(!o.url.endsWith("/jobs/quote"))posted++;
    o.success({statusCode:200,data:{units:80,perToken:true,billingEnabled:true,availableUnits:200,sufficient:true}});
  };
  await assert.rejects(h.service("jobs").submitInput({kind:"chat",prompt:"一条消息",assets:[]},"agent",true,
    {rows:[],notes:[],chatCeiling:42}));
  assert.equal(asked,1);
  assert.equal(posted,0);
});

test("saved project names survive a manual rename and stay separate from plan titles",async()=>{
  const {h,p}=await fixture();
  const current=p.data.session;
  p.setData({projects:[current],skills:[]});
  h.wx.showModal=async()=>({confirm:true,content:"猫粮投放"});
  h.service("agent").updateSession=async(id,version,patch)=>({...current,version:version+1,data:{...current.data,...patch}});
  await p.renameProject(tap({id:"A"}));
  assert.equal(p.data.session.data.title,"猫粮投放");
  assert.equal(p.data.projects[0].data.title,"猫粮投放");
  assert.equal(p.data.messages[0].plan.title,"短片");
  p.onUnload();
});

test("image, video and audio keep separate numbering and actual prompt excerpts",()=>{
  const h=harness(), {reviewOf}=h.service("../utils/plan-review");
  const list=[file("a"),{id:"v",data:{type:"video/mp4",thumbnailUrl:"/v.jpg"}},{id:"m",data:{type:"audio/mp3"}},file("b")];
  const original={a:"图片2",b:"图片13",v:"视频3",m:"音频2"};
  const out=reviewOf("用@图片1作背景。主角来自@图片2。编辑@视频1。配乐用@音频1。",list,original);
  assert.deepEqual(Array.from(out.rows,r=>r.title),["项目 图片2 → 精调 图1","项目 视频3 → 精调 视频1","项目 音频2 → 精调 音频1","项目 图片13 → 精调 图2"]);
  assert.match(out.rows[0].usage,/背景/);
  assert.match(out.rows[3].usage,/主角/);
  assert.equal(out.rows[2].thumb,"");
  assert.match(reviewOf("参考@图片10中的猫",[file("a")],original).rows[0].usage,/未在正文/);
});

test("project change while the price or confirmation is pending cancels before submit",async()=>{
  for(const at of ["quote","dialog"]){
    const {h,p}=await fixture();
    const requests=[];
    let resume;
    h.wx.request=o=>{
      requests.push(o.url);
      const ok=()=>o.success({statusCode:200,data:{units:6000,billingEnabled:true,sufficient:true,availableUnits:100000}});
      if(at==="quote")resume=ok;else ok();
    };
    h.wx.showModal=()=>new Promise(done=>{resume=()=>done({confirm:true})});
    const pending=p.generatePlan(tap({id:message.id}));
    for(let n=0;!resume&&n<20;n++)await later();
    assert.ok(resume,at);
    p.setData({session:project("B",[file("b")]),materials:[file("b")]});
    resume();
    await pending;
    assert.equal(requests.length,1);
    assert.match(requests[0],/jobs\/quote$/);
    assert.equal(h.storage.has("pending-agent-gen"),false);
    p.onUnload();
  }
});

test("switching models immediately removes stale points and discards out-of-order quotes",async()=>{
  const {p,h}=await fixture();
  const waits=[];
  h.api.request=async(_,__,input)=>new Promise(done=>waits.push({input,finish:units=>done({units,billingEnabled:true})}));
  p.setData({planModels:[model("low"),model("high")],planPrice:{id:message.id,text:"1 积分",spec:"旧参数"}});
  p.choosePlanModel({detail:{id:"high"}});
  assert.equal(p.data.planPrice.pending,true);
  assert.ok(!p.data.planPrice.text && !p.data.planPrice.spec);
  await later();
  p.choosePlanModel({detail:{id:"low"}});
  await later();
  p.choosePlanModel({detail:{id:"high"}});
  await later();
  assert.deepEqual(waits.map(w=>w.input.model),["high","low","high"]);
  waits[2].finish(900);
  waits[1].finish(200);
  waits[0].finish(100);
  await later();
  assert.equal(p.data.planPrice.text,"9 积分");
  p.onUnload();
});

test("history failure stays recoverable, pagination keeps plan IDs and cached sessions re-quote",async()=>{
  const {p,h}=await fixture();
  const jobs=Array.from({length:15},(_,i)=>({id:"j"+(15-i),status:"succeeded",input:{sessionId:"A",kind:"chat",prompt:"p"},result:"```plan\n"+JSON.stringify(plan)+"\n```"}));
  const service=h.service("job-pages");
  service.jobPage=async()=>{throw Error("503")};
  p.autoTitle=async()=>{};
  let quotes=0;
  h.api.request=async()=>{quotes++;return {units:700,billingEnabled:true}};
  await p.load();
  assert.match(p.data.historyError,/重试/);
  service.jobPage=async page=>({items:page===1?jobs.slice(0,12):jobs.slice(12),total:jobs.length});
  await p.retryHistory();
  await later();
  assert.equal(p.data.historyError,"");
  const versions=p.data.messages.filter(m=>m.plan).map(m=>[m.id,m.version]);
  await p.older();
  for(const [id,n] of versions) assert.equal(p.data.messages.find(m=>m.id===id).version,n);
  assert.equal(p.data.messages.at(-1).version,15);
  assert.equal(quotes,1);
  const cold=restart(h);
  cold.setData({session:p.data.session,materials:p.data.materials});
  cold.autoTitle=async()=>{};
  await cold.load();
  await later();
  assert.equal(cold.data.planPrice.text,"7 积分");
  await cold.load();
  assert.equal(quotes,2);
  p.onUnload();cold.onUnload();
});

test("draft text and ID bindings survive an edit, cancellation, project switch and new page",async()=>{
  const {h,p,files}=await fixture();
  const prompt="用@图片1，保留原声";
  p.setData({prompt,attached:[{...files[0],fresh:true}]});
  p.history=[{id:"original",input:{kind:"chat",prompt:"旧问题",assets:[]}}];
  p.editMessage(tap({id:"originalu"}));
  p.cancelEdit();
  assert.equal(p.data.prompt,prompt);
  assert.equal(p.data.attached[0].id,"a");
  await p.showSession("B",true);
  assert.equal(p.data.prompt,"");
  await p.showSession("A",true);
  assert.equal(p.data.prompt,prompt);
  assert.equal(p.data.attached[0].label,"图片1");
  p.onUnload();
  const cold=restart(h);
  await cold.showSession("A");
  assert.equal(cold.data.prompt,prompt);
  assert.equal(cold.data.attached[0].id,"a");
  const session=h.storage.get("douboSession");
  h.storage.set("douboSession",{...session,userId:"another-user"});
  const other=restart(h);
  await other.showSession("A");
  assert.equal(other.data.prompt,"");
  assert.equal(other.data.attached.length,0);
});

test("reference sheet shows IDs, real uses and the same final text as the fine-tuning page",async()=>{
  const {h,p,label}=await fixture();
  const files=label(Array.from({length:13},(_,i)=>file("p"+(i+1))));
  const prompt="参考@图片13中的猫，保持毛色。";
  p.setData({materials:files,messages:[{...message,plan:{...plan,prompt}}]});
  p.inspectPlan(tap({id:message.id}));
  const review=p.data.review;
  assert.equal(review.rows.length,1);
  assert.equal(review.rows[0].id,"p13");
  assert.equal(review.rows[0].title,"项目 图片13 → 精调 图1");
  assert.match(review.rows[0].usage,/猫/);
  assert.match(review.rows[0].thumb,/p13/);
  p.closeReview();
  assert.equal(p.data.review,null);
  h.wx.navigateTo=()=>{};
  p.use(tap({id:message.id}));
  const draft=h.storage.get("edit-draft");
  assert.equal(draft.prompt,review.prompt);
  const editor=h.page("create");
  editor.setData({...draft,assets:[files[12]]});
  editor.inspectDraft();
  assert.equal(editor.data.review.rows[0].title,review.rows[0].title);
  editor.setData({assets:[file("new")],prompt:"新图@图片1"});
  editor.inspectDraft();
  assert.equal(editor.data.review.rows[0].title,"精调 图1");
  p.onUnload();
});
