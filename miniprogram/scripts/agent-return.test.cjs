const {test} = require("node:test");
const assert = require("node:assert/strict");
const {fixture, later, tap, plan, model, project, file} = require("./agent-ux-fixture.cjs");

const turn = (id, text) => ({
  id, status: "succeeded", input: {sessionId:"A", kind:"chat", prompt:"猫粮短片"},
  result: "```plan\n" + JSON.stringify({...plan, prompt:text}) + "\n```",
});

async function ready() {
  const {h,p,cfg,files,api} = await fixture();
  const jobs = [turn("first",plan.prompt)];
  const chat = {id:"chat",kind:"chat",name:"豆包",referenceTypes:["image"]};
  const models = [model("low"),model("high"),chat];
  const requests = h.service("request");
  h.service("job-pages").jobPage = async()=>({items:jobs,total:jobs.length});
  cfg.loadConfig = async()=>({models});
  api.sessions = async()=>[project("A",files)];
  api.skills = async()=>[];
  h.api.request = async()=>({units:600,billingEnabled:true});
  requests.request = async()=>({units:43,billingEnabled:true,perToken:true});
  h.service("../utils/ui-art").showArt = ()=>{};
  p.poll = ()=>{};
  p.onShow();
  await later();
  await p.refreshChatPrice();
  await later();
  assert.equal(p.data.planPrice.text,"6 积分");
  assert.ok(p.data.planPrice.spec);
  assert.equal(p.data.priceHint,"每轮最多约 0.43 积分");

  const changes=[];
  const original=p.setData;
  p.setData=function(patch,cb){changes.push(patch); original.call(p,patch,cb)};
  function leave(){
    const latest=p.data.messages.find(m=>m.latest);
    p.use(tap({id:latest.id}));
    assert.ok(h.storage.get("edit-draft"));
    p.onHide();
    changes.length=0;
  }
  return {h,p,leave,changes,models,jobs,requests,api};
}

test("fine-tune and back keeps an unchanged plan, scroll position and both quotes visible until new prices arrive",async()=>{
  const {p,h,changes,requests,leave}=await ready();
  let planDone,chatDone;
  h.api.request=()=>new Promise(resolve=>{planDone=resolve});
  requests.request=()=>new Promise(resolve=>{chatDone=resolve});
  p.follow=false;
  const bottom=p.data.bottom;
  leave();
  p.onShow();
  await later();
  try {
    assert.ok(planDone&&chatDone,"fresh quotes requested");
    const flicker=changes.flatMap(patch=>Object.keys(patch).filter(k=>
      ["messages","bottom","planModels","materials","attached","files","thumbs"].includes(k) ||
      k==="planPrice" && (!patch.planPrice.spec || patch.planPrice.text!=="6 积分" || patch.planPrice.pending) ||
      k==="priceHint" && patch.priceHint!=="每轮最多约 0.43 积分"
    ));
    assert.deepEqual(flicker,[]);
    assert.equal(p.data.bottom,bottom);
    assert.equal(p.follow,false);
    planDone({units:750,billingEnabled:true});
    chatDone({units:55,billingEnabled:true,perToken:true});
    await later();
    assert.equal(p.data.planPrice.text,"7.50 积分");
    assert.equal(p.data.priceHint,"每轮最多约 0.55 积分");
    assert.ok(p.data.planPrice.spec);
  } finally {p.onUnload()}
});

test("a generation submitted by the editor appears on return without removing the existing plan",async()=>{
  const {p,changes,leave,jobs}=await ready();
  leave();
  jobs.unshift({id:"created",status:"queued",input:{sessionId:"A",kind:"video",assets:["a"]}});
  p.onShow();
  await later();
  p.onUnload();
  assert.equal(p.data.messages.at(-1).gen.status,"queued");
  assert.ok(p.data.messages.some(m=>m.latest));
  assert.equal(changes.filter(c=>c.messages).length,1);
  assert.ok(!changes.some(c=>c.planPrice?.pending));
});

test("a removed model on return never displays the previous model's price",async()=>{
  const {p,h,changes,leave,models}=await ready();
  leave();
  models.shift();
  let done;
  h.api.request=()=>new Promise(resolve=>{done=resolve});
  p.onShow();
  await later();
  assert.equal(p.data.planModel,"high");
  assert.equal(p.data.planPrice.pending,true);
  assert.ok(!p.data.planPrice.text);
  done({units:1200,billingEnabled:true});
  await later();
  p.onUnload();
  assert.equal(p.data.planPrice.text,"12 积分");
  assert.ok(!changes.some(c=>c.messages?.length===0));
});

test("returning to a changed plan or new material still rebinds and reprices",async()=>{
  const {p,h,api,jobs,leave}=await ready();
  leave();
  api.sessionDetail=async()=>project("A",[file("a"),file("b")]);
  jobs.unshift(turn("next","用@图片2做主角"));
  let query;
  h.api.request=async(_,__,input)=>{query=input;return {units:400,billingEnabled:true}};
  p.onShow();
  await later();
  p.onUnload();
  assert.deepEqual(Array.from(query.assets),["b"]);
  assert.equal(p.data.planPrice.text,"4 积分");
  assert.match(p.data.planPrice.spec,/图片2/);
});

test("a new URL signature alone does not reload previous work, but a replaced image still updates",async()=>{
  const {p,changes,leave,jobs}=await ready();
  const image={id:"pic",status:"succeeded",input:{sessionId:"A",kind:"image"},thumbnailUrl:"https://img.test/a?Signature=one"};
  jobs.push(image);
  await p.load();
  await later();
  leave();
  jobs[1]={...image,thumbnailUrl:"https://img.test/a?Signature=two"};
  p.onShow();
  await later();
  assert.equal(changes.filter(c=>c.messages).length,0);
  assert.equal(p.data.messages[0].gen.thumb,image.thumbnailUrl);
  jobs[1]={...image,thumbnailUrl:"https://img.test/b?Signature=three"};
  await p.load();
  p.onUnload();
  assert.equal(p.data.messages[0].gen.thumb,jobs[1].thumbnailUrl);
});

test("a failed history refresh and retry after leaving mid-quote cannot leave the button busy",async()=>{
  const {h,p,leave}=await ready();
  let finish;
  h.api.request=()=>new Promise(done=>{finish=done});
  const old=p.retryQuote();
  await later();
  leave();
  const service=h.service("job-pages"),read=service.jobPage;
  service.jobPage=async()=>{throw Error("503")};
  p.onShow();
  await later();
  assert.ok(p.data.historyError);
  service.jobPage=read;
  h.api.request=async()=>({units:300,billingEnabled:true});
  await p.retryHistory();
  await later();
  finish({units:800,billingEnabled:true});
  await old;
  p.onUnload();
  assert.equal(p.data.planPrice.text,"3 积分");
  assert.ok(!p.data.planPrice.pending);
});
