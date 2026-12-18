const {test}=require("node:test");
const assert=require("node:assert/strict");
const {fixture,project,file,tap,later,restart}=require("./agent-ux-fixture.cjs");

async function setup(){
  const {p,h,api,label}=await fixture();
  const files=label([file("a"),file("b")]);
  const attached=files.map(f=>({...f,fresh:true}));
  p.setData({session:project("A",files),materials:files,attached,model:"chat",prompt:"用@图片2做主角"});
  const posted=[];
  h.service("chat-model").chatModel=async()=>({id:"chat",referenceTypes:["image"]});
  h.api.submitInput=async input=>{
    posted.push(input);
    return {input,id:"j",status:"queued"};
  };
  p.poll=()=>{};
  p.load=async()=>{};
  let release;
  api.updateSession=()=>new Promise(done=>{release=()=>done({...project("A",files.slice(1)),version:2})});
  return {p,h,api,files,posted,complete:()=>release()};
}

test("a draft saved while removing image 1 cannot redirect its references to the next file",async()=>{
  const {p,h,api,files,complete}=await setup();
  p.setData({prompt:"主角@图片1，背景@图片2"});
  const deleting=p.detach(tap({id:"a"}));
  await later();
  p.onHide();
  complete();
  await deleting;
  api.sessionDetail=async()=>project("A",files.slice(1));
  const cold=restart(h);
  await cold.showSession("A");
  assert.deepEqual(Array.from(cold.data.attached,m=>m.id),["b"]);
  assert.equal(cold.data.prompt,"主角，背景@图片1");
  cold.onUnload();
  p.onUnload();
});

test("sending directly after deleting waits for the new numbering before submitting once",async()=>{
  const {p,posted,complete}=await setup();
  const deleting=p.detach(tap({id:"a"}));
  const sending=p.send();
  await later();
  const early=posted.length;
  complete();
  await Promise.all([sending,deleting]);
  p.onUnload();
  assert.equal(early,0);
  assert.equal(posted.length,1);
  assert.equal(posted[0].prompt,"用@图片1做主角");
  assert.deepEqual(Array.from(posted[0].assets),["b"]);
});

test("a changed draft during removal is not sent in place of the original",async()=>{
  const {p,posted,complete}=await setup();
  const deleting=p.detach(tap({id:"a"}));
  const sending=p.send();
  p.setData({prompt:"新的想法"});
  await later();
  complete();
  await Promise.all([sending,deleting]);
  p.onUnload();
  assert.equal(posted.length,0);
  assert.equal(p.data.prompt,"新的想法");
});

test("one incoming file ID is attached and added to the project only once per batch",async()=>{
  const {p,h,api,files}=await setup();
  const c=file("c");
  let saved;
  api.updateSession=async(id,version,patch)=>{
    saved=Array.from(patch.assets);
    return {...project(id,[...files,c]),version:version+1,data:{assets:patch.assets}};
  };
  await h.service("../pages/agent/materials").join(p,[c,{...c}],[]);
  p.onUnload();
  assert.deepEqual(saved,["a","b","c"]);
  assert.deepEqual(Array.from(p.data.attached,m=>m.id),["a","b","c"]);
});

test("a concurrent change in material order during model lookup keeps the remapped draft unsent",async()=>{
  const {p,h,api,files,posted}=await setup();
  let resolve;
  h.service("chat-model").chatModel=()=>new Promise(done=>{resolve=done});
  const sending=p.send();
  api.sessionDetail=async()=>project("A",[files[1],files[0]]);
  await p.showSession("A");
  resolve({id:"chat",referenceTypes:["image"]});
  await sending;
  p.onUnload();
  assert.equal(posted.length,0);
  assert.equal(p.data.prompt,"用@图片2做主角");
  assert.equal(p.data.attached[1].projectLabel,"图片1");
});

test("double tapping send during a pending deletion sends only once",async()=>{
  const {p,posted,complete}=await setup();
  const pending=[p.detach(tap({id:"a"})),p.send(),p.send()];
  await later();
  complete();
  await Promise.all(pending);
  p.onUnload();
  assert.equal(posted.length,1);
  assert.equal(posted[0].prompt,"用@图片1做主角");
});

test("a rejected deletion leaves the draft recoverable without sending or getting stuck",async()=>{
  const {p,api,posted,h}=await setup();
  api.updateSession=async()=>{throw Error("503")};
  h.api.error=()=>{};
  await Promise.all([p.detach(tap({id:"a"})),p.send()]);
  assert.equal(posted.length,0);
  assert.equal(p.saving,undefined);
  assert.equal(p.data.prompt,"用@图片1做主角");
  await p.send();
  p.onUnload();
  assert.equal(posted.length,1);
  assert.equal(posted[0].prompt,"用@图片2做主角");
  assert.deepEqual(Array.from(posted[0].assets),["b"]);
});

test("removing another file while waiting cancels the send instead of sending bare text",async()=>{
  const {p,api,posted}=await setup();
  let count=0;
  api.updateSession=async(id,version,{assets})=>{
    await later();
    count++;
    return {...project(id,assets.map(file)),version:version+1};
  };
  const removing=p.detach(tap({id:"a"}));
  const sending=p.send();
  await p.detach(tap({id:"b"}));
  await Promise.all([removing,sending]);
  p.onUnload();
  assert.equal(count,2);
  assert.equal(posted.length,0);
});

test("an attachment reorder during the real quote path cannot create a chat job",async()=>{
  const {p,h,api,files}=await setup();
  const paths=[];
  let finish;
  h.api.submitInput=h.service("jobs").submitInput;
  h.wx.request=o=>{
    paths.push(o.url.split("/api").pop());
    const ok=()=>o.success({statusCode:200,data:{billingEnabled:false,units:0}});
    if(paths.length===1)finish=ok;else ok();
  };
  const sending=p.send();
  await later();
  api.sessionDetail=async()=>project("A",[files[1],files[0]]);
  await p.showSession("A");
  finish();
  await sending;
  p.onUnload();
  assert.deepEqual(paths,["/jobs/quote"]);
  assert.equal(p.data.prompt,"用@图片2做主角");
  assert.equal(p.data.attached[1].projectLabel,"图片1");
  assert.equal(h.storage.has("pending-agent"),false);
});

test("losing the remaining file in a remote merge does not turn the draft into a text-only request",async()=>{
  const {p,api,posted}=await setup();
  api.updateSession=async()=>({...project("A",[]),version:3});
  api.sessionDetail=async()=>({...project("A",[]),version:3});
  await Promise.all([p.detach(tap({id:"a"})),p.send()]);
  p.onUnload();
  assert.equal(posted.length,0);
  assert.equal(p.data.prompt,"用做主角");
});
