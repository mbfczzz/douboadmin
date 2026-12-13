const {test}=require("node:test");
const assert=require("node:assert/strict");
const {harness}=require("./harness.cjs");
const {tap,file,project,model,plan,message,fixture}=require("./agent-ux-fixture.cjs");
const types={p:"image/jpeg",v:"video/mp4",a:"audio/mpeg"};
const words={p:"图片",v:"视频",a:"音频"};
const ids="p1 v1 a1 p2 p3 p4 p5 v2 p6 a2 p7 p8 p9 p10 p11 p12 p13".split(" ");
const rows=ids.map(id=>({id,data:{type:types[id[0]],url:"/original/"+id,thumbnailUrl:"/small/"+id,size:1024,duration:3}}));
const video={...model("video"),referenceTypes:["image","video","audio"]};
const label=id=>words[id[0]]+id.slice(1);
const plain=v=>JSON.parse(JSON.stringify(v));

test("sparse project references stay attached to the same originals across every prompt ordering",()=>{
  const h=harness({legacyBuiltins:true});
  const {sentMaterials}=h.service("../pages/agent/plan");
  const candidates=["p1","p2","p10","p13","v1","v2","a1","a2"];
  for(let mask=1;mask<256;mask++){
    const active=candidates.filter((_,i)=>mask & (1<<i));
    const expected=ids.filter(id=>active.includes(id));
    for(const order of [active,[...active].reverse(),[...active.slice(1),active[0]]]){
      const input=[...order,order[0]].map(id=>"@"+label(id)).join("，");
      const out=sentMaterials(input,rows);
      assert.deepEqual(Array.from(out.assets,r=>r.id),expected);
      assert.equal(out.missing.length,0);
      const bound=Array.from(out.prompt.matchAll(/@(图片|视频|音频)(\d+)/g),([,kind,n])=>
        out.assets.filter(r=>words[r.id[0]]===kind)[Number(n)-1]?.id);
      assert.deepEqual(bound,[...order,order[0]]);
    }
  }
});

test("direct confirmation and fine tuning agree on source IDs, thumbnail, role, quote and job",async()=>{
  const {h,p,cfg}=await fixture();
  const assets=rows.map(h.service("../utils/editor-assets").editorAsset);
  const data=h.service("../pages/agent/materials").materialData(assets);
  const prompt="编辑@视频2。主角参考@图片13。背景参考@图片2。配乐用@音频2。";
  const expected="编辑@视频1。主角参考@图片2。背景参考@图片1。配乐用@音频1。";
  const wanted=["p2","v2","a2","p13"];
  const reply="```plan\n"+JSON.stringify({...plan,prompt,shots:[{time:"0-3秒",scene:"推近",asset:"图片13"}]})+"\n```";
  const parsed=h.service("../utils/agent-plan").splitReply(reply).plan;
  p.setData({...data,session:project("A",assets),messages:[{...message,plan:parsed}],planModel:video.id});
  cfg.loadConfig=async()=>({models:[video]});
  p.poll=()=>{};
  p.load=async()=>{};
  const requests=[];
  h.wx.showModal=async()=>({confirm:true});
  h.wx.request=o=>{
    requests.push({path:o.url.split("/api").pop(),input:plain(o.data)});
    const job=o.url.endsWith("/jobs");
    o.success({statusCode:job?202:200,data:job?{id:"created",status:"queued",input:o.data}:
      {units:600,billingEnabled:true,availableUnits:10000,sufficient:true}});
  };
  const event=tap({id:message.id});
  p.inspectPlan(event);
  const review=p.data.review;
  assert.deepEqual(Array.from(review.rows,r=>r.id),wanted);
  assert.equal(review.prompt,expected);
  for(const [i,role] of ["背景","编辑","配乐","主角"].entries()){
    const row=review.rows[i];
    assert.ok(row.title.includes(label(row.id)));
    assert.ok(row.usage.includes(role));
    assert.ok(row.thumb.endsWith("/small/"+row.id));
  }
  p.closeReview();
  await p.generatePlan(event);
  h.wx.navigateTo=()=>{};
  p.use(event);
  const draft=h.storage.get("edit-draft");
  assert.equal(draft.prompt,expected);
  assert.deepEqual(Array.from(draft.assets),wanted);
  const editor=h.page("create");
  const pending=new Map();
  editor.refreshParameters=()=>{};
  editor.setData({...draft,assets:[],availableModels:[video],modelsLoading:false,modelIndex:0,maxPromptChars:20000});
  h.api.request=path=>new Promise(resolve=>pending.set(path.split("/").pop(),resolve));
  const loading=editor.restoreAssets(draft.assets);
  for(const id of [...wanted].reverse())pending.get(id)(rows.find(r=>r.id===id));
  await loading;
  assert.deepEqual(Array.from(editor.data.assets,a=>a.id),wanted);
  editor.inspectDraft();
  assert.deepEqual(plain(editor.data.review.rows),plain(review.rows));
  editor.closeReview();
  await editor.generate();
  p.onUnload();
  editor.onUnload();
  assert.deepEqual(requests.map(x=>x.path),["/jobs/quote","/jobs","/jobs/quote","/jobs"]);
  for(const {input} of requests){
    assert.equal(input.prompt,expected);
    assert.equal(input.mode,"omni_ref");
    assert.equal(input.sessionId,"A");
    assert.deepEqual(input.assets,wanted);
  }
});

test("restoring an editor draft rejects a different file returned for the requested ID",async()=>{
  const h=harness(),p=h.page("create");
  p.refreshParameters=()=>{};
  h.api.request=async()=>file("p12");
  await p.restoreAssets(["p13"]);
  assert.equal(p.data.assets.length,0);
  assert.ok(p.data.restoreError);
  p.onUnload();
});

test("a shortened explicit image label cannot silently disappear or attach another file",()=>{
  const {sentMaterials}=harness().service("../pages/agent/plan");
  const sent=sentMaterials("主角@图13，背景＠图片２，编辑@ 视频 2，配乐@音频２",rows);
  assert.deepEqual(Array.from(sent.assets,r=>r.id),["p2","v2","a2","p13"]);
  assert.equal(sent.prompt,"主角@图片2，背景@图片1，编辑@视频1，配乐@音频1");
  assert.deepEqual(Array.from(sentMaterials("使用@图99",rows).missing),["图片99"]);
});

test("a pasted alias must be attached now, and keeps its file ID after renumbering",async()=>{
  const {p,h,label}=await fixture();
  const files=label(rows.filter(r=>r.id.startsWith("p")).map(r=>file(r.id)));
  const attached=[files[12]];
  const {currentMentions}=h.service("../pages/agent/mention");
  const {draftFor}=h.service("../pages/agent/materials");
  const data={materials:files,attached,prompt:"主角＠图１３"};
  assert.equal(currentMentions(data),true);
  assert.equal(currentMentions({...data,prompt:"旧图@图12"}),false);
  const restored=draftFor(files,label([file("p13")]),attached,data.prompt);
  assert.equal(restored.prompt,"主角@图片1");
  assert.equal(restored.attached[0].id,"p13");
  p.onUnload();
});
