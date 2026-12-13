const { test } = require("node:test");
const assert = require("node:assert/strict");
const { tap, later, project, model, plan, message, fixture, restart } = require("./agent-ux-fixture.cjs");


test("returning to A after switching to B does not revive a generation started on A",async()=>{
  const {h,p,cfg}=await fixture();
  let resume;
  cfg.loadConfig=()=>new Promise(done=>{resume=done});
  h.service("job-pages").jobPage=async()=>({items:[],total:0});
  p.poll=()=>{};
  const sent=[];
  h.api.submitInput=async input=>{sent.push(input);return {id:"j",input}};
  const pending=p.generatePlan(tap({id:message.id}));
  await p.switchProject(tap({id:"B"}));
  await p.switchProject(tap({id:"A"}));
  p.setData({messages:[message],planModel:"low"});
  resume({models:[model("low")]});
  await pending;
  p.onUnload();
  assert.equal(sent.length,0);
});

function turn(i,result="收到") {
  return {id:"j"+i,status:"succeeded",input:{sessionId:"A",kind:"chat",prompt:"p"},result};
}

test("the first plan revealed by loading older messages gets a price and model",async()=>{
  const {p,h}=await fixture();
  const recent=Array.from({length:12},(_,i)=>turn(13-i));
  const first=turn(1,"```plan\n"+JSON.stringify(plan)+"\n```");
  h.service("job-pages").jobPage=async page=>({items:page===1?recent:[first],total:13});
  h.api.request=async()=>({units:700,billingEnabled:true});
  await p.load();
  await p.older();
  await later();
  p.onUnload();
  assert.ok(p.data.messages.some(m=>m.plan && m.latest));
  assert.equal(p.data.planPrice.text,"7 积分");
  assert.equal(p.data.planModel,"low");
});

test("stale page two cannot skip the second page when revisiting the same project",async()=>{
  const {p,h}=await fixture();
  let resume;
  const recent=Array.from({length:12},(_,i)=>turn(13-i));
  h.service("job-pages").jobPage=async page=>page===1?{items:recent,total:13}:new Promise(done=>{resume=done});
  await p.load();
  const old=p.older();
  p.poll=()=>{};
  await p.switchProject(tap({id:"B"}));
  await p.switchProject(tap({id:"A"}));
  resume({items:[turn(1)],total:13});
  await old;
  p.onUnload();
  assert.equal(p.historyPage,1);
  assert.equal(p.history.length,12);
});

test("detaching a reference cannot resurrect it on undo suggestion",async()=>{
  const {p,files}=await fixture();
  p.setData({attached:files,prompt:"拍@图片1",limit:200});
  p.quick(tap({value:"特写"}));
  assert.equal(p.data.undoQuick,true);
  await p.detach(tap({id:"a"}));
  p.undoSuggestion();
  p.onUnload();
  assert.doesNotMatch(p.data.prompt,/图片1/);
});

test("text typed before the first upload or send survives project switch and restart",async()=>{
  const {p,h}=await fixture();
  await p.startOver();
  p.setData({prompt:"我的第一条想法"});
  await p.showSession("A",true);
  assert.equal(p.data.prompt,"");
  await p.startOver();
  assert.equal(p.data.prompt,"我的第一条想法");
  p.onUnload();
  const cold=restart(h);
  await cold.showSession("");
  assert.equal(cold.data.prompt,"我的第一条想法");
  cold.onUnload();
});

test("malformed local draft does not prevent opening the project",async()=>{
  const {p,h}=await fixture();
  const user=h.storage.get("douboSession").userId;
  h.storage.set("agent-draft:"+user+":B",{current:{prompt:"旧草稿"}});
  await p.showSession("B",true);
  assert.equal(p.data.session.id,"B");
  assert.equal(p.data.attached.length,0);
  p.onUnload();
});

test("hiding a cold page while sessions load cannot erase the unsent draft",async()=>{
  const {p,h}=await fixture();
  await p.startOver();
  p.setData({prompt:"还没提交"});
  p.onHide();
  const cold=restart(h);
  cold.onHide();
  await cold.showSession("");
  assert.equal(cold.data.prompt,"还没提交");
  cold.onUnload();
});

test("a chat draft follows the first submitted project and never reappears under 新建",async()=>{
  const {p,h,api}=await fixture();
  await p.startOver();
  p.setData({prompt:"还没提交",model:"chat"});
  p.onHide();
  p.visible=true;
  api.createSession=async()=>project("X",[]);
  h.service("chat-model").chatModel=async()=>({id:"chat"});
  let posted;
  h.api.submitInput=async input=>{
    posted=input;
    return {id:"jj",input,status:"queued"};
  };
  p.load=async()=>{};
  p.poll=()=>{};
  await p.send();
  assert.equal(posted.sessionId,"X");
  assert.equal(posted.prompt,"还没提交");
  await p.startOver();
  assert.equal(p.data.prompt,"");
  p.onUnload();
});

test("switching accounts on the picker clears the old text even if the next read fails",async()=>{
  const {p,h,api}=await fixture();
  const session=h.storage.get("douboSession");
  p.account=session.userId;
  await p.startOver();
  p.setData({prompt:"账号一的草稿"});
  p.onHide();
  h.storage.set("douboSession",{...session,userId:"other"});
  api.skills=async()=>[];
  api.sessions=async()=>{throw Error("503")};
  await assert.rejects(p.loadSession(),/503/);
  assert.equal(p.data.prompt,"");
  p.onUnload();
  h.storage.set("douboSession",session);
  const cold=restart(h);
  await cold.showSession("");
  assert.equal(cold.data.prompt,"账号一的草稿");
  cold.onUnload();
});

test("leaving a project discards its chat cost while refreshing the new estimate",async()=>{
  const {p}=await fixture();
  p.setData({model:"chat",priceHint:"每轮 9 积分"});
  p.chatCeiling=900;
  await p.startOver();
  p.onUnload();
  assert.equal(p.chatCeiling,0);
  assert.notEqual(p.data.priceHint,"每轮 9 积分");
});

test("cancel and detach during send cannot change the revision target or attachments",async()=>{
  const {p,h,files}=await fixture();
  p.history=[{...turn(1),input:{kind:"chat",sessionId:"A",assets:["a"],prompt:"拍@图片1"}}];
  p.setData({model:"chat",prompt:"之前的草稿"});
  p.editMessage(tap({id:"j1u"}));
  assert.equal(p.data.attached[0].id,files[0].id);
  let resume,posted;
  h.service("chat-model").chatModel=()=>new Promise(done=>{resume=done});
  h.api.submitInput=async input=>{
    posted=input;
    return {id:"jj",input,status:"queued"};
  };
  p.load=async()=>{};
  p.poll=()=>{};
  const sending=p.send();
  await p.detach(tap({id:"a"}));
  p.cancelEdit();
  resume({id:"chat",referenceTypes:["image"]});
  await sending;
  p.onUnload();
  assert.equal(posted.revises,"j1");
  assert.equal(posted.assets[0],"a");
  assert.equal(p.data.prompt,"之前的草稿");
});

test("a failed plan quote can be retried without changing the plan or creating a job",async()=>{
  const {p,h}=await fixture();
  const paths=[];
  h.api.request=async path=>{
    paths.push(path);
    if(paths.length===1)throw Error("503");
    return {units:200,billingEnabled:true};
  };
  await p.priceLatest();
  assert.equal(p.data.planPrice.failed,true);
  await p.retryQuote();
  assert.equal(p.data.planPrice.text,"2 积分");
  assert.ok(!p.data.planPrice.failed);
  assert.deepEqual(paths,["/jobs/quote","/jobs/quote"]);
  p.onUnload();
});
