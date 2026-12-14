const {test}=require("node:test");
const assert=require("node:assert/strict");
const {harness}=require("./harness.cjs");
const {fixture,project,file,tap}=require("./agent-ux-fixture.cjs");

test("when layout is unavailable Agent opens locally and the creation page uses its fallback",()=>{
  for(const page of ["agent","create"]){
    const h=harness(),p=h.page(page);
    const photo={...file("actor"),label:"图片16"};
    p.setData({assets:[photo],attached:page==="agent"?[photo]:undefined,prompt:"角色"});
    h.wx.getWindowInfo=()=>({windowHeight:568,windowWidth:320});
    h.wx.createSelectorQuery=()=>({
      select(){return this},boundingClientRect(){return this},exec(done){done([null,null])},
    });
    p.input({detail:{value:"角色@",cursor:3}});
    if (page==="create") p.promptKeyboard({detail:{height:310}});
    assert.equal(p.data.mentionOpen,true,page);
    assert.equal(p.data.mentionReady,true,page);
    if (page==="agent") assert.ok(!p.data.mentionStyle);
    else {
      const style=Object.fromEntries(p.data.mentionStyle.split(";").map(pair=>pair.split(":").map((v,i)=>i?parseFloat(v):v)));
      assert.ok(style.top>=8 && style.top+style["max-height"]<=258,page);
    }
    p.pickMention(tap({id:"actor",index:0}));
    assert.equal(p.data.prompt,page==="agent"?"角色@图片16 ":"角色@图片1 ");
    p.onUnload();
  }
});

test("a project refresh must not leave a picker showing an obsolete image number",async()=>{
  const {p,api,label}=await fixture();
  const files=label([file("a"),file("b")]);
  p.setData({materials:files,attached:[files[1]],session:project("A",files),prompt:"角色"});
  p.input({detail:{value:"角色@",cursor:3}});
  assert.equal(p.data.mentionItems[0].label,"图片2");
  api.sessionDetail=async()=>project("A",[files[1]]);
  await p.showSession("A");
  assert.equal(p.data.attached[0].label,"图片1");
  assert.equal(p.data.mentionOpen,false);
  p.pickMention(tap({id:"b"}));
  assert.equal(p.data.prompt,"角色@");
  p.onUnload();
});

test("the old menu cannot insert after an attachment swap or project renumbering",async()=>{
  const {p,label}=await fixture();
  const list=label([file("a"),file("b"),file("c")]);
  for (const next of [[list[2]],label([file("b")]),[list[1],list[0]]]){
    p.setData({attached:[list[1]],prompt:"衣服用"});
    p.input({detail:{value:"衣服用@",cursor:4}});
    assert.equal(p.data.mentionItems[0].id,"b");
    p.setData({attached:next});
    p.pickMention(tap({id:"b",index:0}));
    assert.equal(p.data.mentionOpen,false);
    assert.equal(p.data.prompt,"衣服用@");
  }
  p.onUnload();
});

test("leaving Agent ignores keyboard callbacks until the composer is visible again",async()=>{
  const {p,files}=await fixture();
  p.setData({prompt:"",attached:files,skills:[{id:"poster",name:"图片创作"}]});
  p.onHide();
  for(const value of ["@", "＠", "/", "／"]){
    p.input({detail:{value,cursor:1}});
    assert.equal(p.data.prompt,"");
    assert.equal(p.data.mentionOpen,false);
    assert.equal(p.data.skillsOpen,false);
  }
  p.onUnload();
});

test("repeated mentions with a two-digit image label and audio survive the editor handoff",async()=>{
  const {p,h,label}=await fixture();
  const all=label([...Array.from({length:16},(_,i)=>file("p"+(i+1))),
    {id:"s",isAudio:true,data:{type:"audio/mpeg",url:"/s.mp3"}}]);
  const attached=[all[16],all[15],all[2]];
  p.setData({materials:all,attached,prompt:"🎬主角，结尾"});
  for(const id of ["p16","s","p3","p16"]){
    const old=p.data.prompt,at=old.indexOf("，");
    const value=old.slice(0,at)+"＠"+old.slice(at);
    p.input({detail:{value,cursor:at+1}});
    const index=p.data.mentionItems.findIndex(item=>item.id===id);
    p.pickMention(tap({id,index}));
  }
  assert.equal(p.data.prompt,"🎬主角@图片16 @音频1 @图片3 @图片16 ，结尾");
  const {sentMaterials}=h.service("../pages/agent/plan");
  const out=sentMaterials(p.data.prompt,all);
  assert.deepEqual(out.assets.map(m=>m.id),["p3","p16","s"]);
  assert.equal(out.prompt,"🎬主角@图片2 @音频1 @图片1 @图片2 ，结尾");
  p.onUnload();
});

test("late tap from an old creation picker cannot choose a different file at the same index",()=>{
  const p=harness().page("create");
  p.setData({assets:[file("old")]});
  p.input({detail:{value:"@",cursor:1}});
  p.closeMention();
  p.setData({assets:[file("new")]});
  p.input({detail:{value:"换成@",cursor:3}});
  p.pickMention(tap({index:0,id:"old"}));
  assert.equal(p.data.prompt,"换成@");
  p.onUnload();
});

test("keyboard echo after choosing a slash command cannot reopen the skill picker",()=>{
  const h=harness(),p=h.page("agent"),editor=h.component("components/prompt-editor");
  const photo={...file("chosen"),label:"图片16"};
  const prompt="主体@图片16 ";
  p.setData({prompt,attached:[photo],skills:[{id:"product",name:"带货"}]});
  editor.ctx={setContents(){},blur(){editor.blur()}};
  editor.setData({assets:[photo],value:prompt,max:500});
  editor.render();
  editor.triggerEvent=(name,detail)=>p[name==="focus"?"focusComposer":name]({detail});
  p.selectComponent=()=>editor;
  const {toDelta}=h.service("../utils/prompt-delta");
  const slash=()=>editor.input({detail:{delta:{ops:toDelta(prompt+"/",[photo])}}});
  editor.focus();
  slash();
  assert.equal(p.data.skillsOpen,true);
  p.setData({skillsOpen:false});
  slash();
  assert.equal(p.data.skillsOpen,false);
  assert.equal(p.data.prompt,prompt);
  editor.focus();
  slash();
  assert.equal(p.data.skillsOpen,true);
  p.onUnload();
});
