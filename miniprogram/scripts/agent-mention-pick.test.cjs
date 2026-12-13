const { test } = require("node:test");
const assert = require("node:assert/strict");
const {fixture,project,file,tap} = require("./agent-ux-fixture.cjs");

async function composer() {
  const {h,p,label}=await fixture();
  const all=label(Array.from({length:16},(_,n)=>file("p"+(n+1))));
  const attached=all.slice(15);
  const editor=h.component("components/prompt-editor");
  const {toDelta}=h.service("../utils/prompt-delta");
  let visible, posted;
  const before="帮我换成";
  p.setData({session:project("A",all),materials:all,attached,model:"vision",prompt:before});
  p.load=async()=>{};
  p.poll=()=>{};
  h.service("chat-model").chatModel=async()=>({id:"vision",referenceTypes:["image"]});
  h.api.submitInput=async input=>{
    posted=input;
    return {id:"j",status:"queued",input};
  };
  p.selectComponent=id=>id==="#composer"?editor:null;
  editor.ctx={setContents:({delta})=>{visible=delta.ops},blur:()=>editor.blur()};
  editor.triggerEvent=(name,detail)=>p[name==="focus"?"focusComposer":name]({detail});
  editor.setData({value:before,assets:attached,max:500});
  editor.render();
  editor.focus();
  const set=p.setData;
  p.setData=function(patch,done) {
    set.call(p,patch,done);
    if("prompt" in patch){
      editor.setData({value:patch.prompt});
      if(editor.shown!==patch.prompt)editor.render();
    }
  };
  const input=value=>editor.input({detail:{delta:{ops:toDelta(value,attached)}}});
  const marker=before+"@";
  input(marker);
  return {h,p,editor,marker,input,visible:()=>visible,posted:()=>posted};
}

test("the current photo is image 16, a delayed keyboard echo cannot undo the pick",async()=>{
  const {p,marker,input,visible,posted}=await composer();
  p.pickMention(tap({id:"p16"}));
  input(marker);
  assert.equal(p.data.prompt,"帮我换成@图片16 ");
  assert.equal(p.data.mentionOpen,false);
  assert.equal(visible()[1].insert.image,"/m/p16.jpg");
  await p.send();
  assert.equal(posted().prompt,"帮我换成@图片16 ");
  assert.deepEqual(Array.from(posted().assets),["p16"]);
  p.onUnload();
});

test("a repeated input callback before the tap keeps the selection available",async()=>{
  const {p,marker}=await composer();
  p.input({detail:{value:marker,cursor:marker.length}});
  p.pickMention(tap({id:"p16"}));
  assert.equal(p.data.prompt,"帮我换成@图片16 ");
  p.onUnload();
});

test("waiting for an explicit choice never sends a dangling @",async()=>{
  const {p,posted}=await composer();
  await p.send();
  assert.equal(posted(),undefined);
  assert.equal(p.data.mentionOpen,true);
  p.onUnload();
});

test("refocusing lets the user delete and type @ again",async()=>{
  const {p,editor,input,marker}=await composer();
  p.pickMention(tap({id:"p16"}));
  editor.focus();
  input("帮我换成");
  input(marker);
  assert.equal(p.data.mentionOpen,true);
  p.onUnload();
});
