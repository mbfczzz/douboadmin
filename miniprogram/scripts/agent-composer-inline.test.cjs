const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const {wxmlToJs} = require("miniprogram-compiler");
const {harness} = require("./harness.cjs");
const {file,project,tap} = require("./agent-ux-fixture.cjs");

const agent = "pages/agent/index.wxml";
const input = "components/prompt-editor/index.wxml";
const parts = "pages/agent/parts/";
const ctx = vm.createContext({window:{__webview_engine_version__:0.02}});
const js = wxmlToJs(process.cwd(), {
  wxmlList:[agent,input,"utils/mention-picker.wxml","utils/prompt-text.wxml","utils/plan-review.wxml",
    ...fs.readdirSync(parts).filter(f=>f.endsWith(".wxml")).map(f=>parts+f)],
  wxsList:["utils/mentions.wxs","pages/agent/composer.wxs", "pages/agent/gen-card.wxs","pages/agent/skill-suggestions.wxs"]
});
const render = vm.runInContext("(function(){"+js+"})()",ctx);
const flat = n=>[n,...Array.from(n.children||[]).flatMap(flat)];
const view = (name,data)=>flat(render(name)(vm.runInContext("("+JSON.stringify(data)+")",ctx)));
const editor = p=>view(agent,p.data).find(n=>n.attr?.id==="composer").attr;

test("the home prompt stays single-line and empty project prompts show both shortcuts",()=>{
  const h=harness(),p=h.page("agent");
  const home=editor(p);
  assert.equal(home.hint,"");
  assert.equal(view(input,{...home,height:22}).find(n=>n.tag==="wx-editor").attr.style,"height:22px");
  for(const state of [
    {session:project("a",[])},
    {messages:[{id:"1",role:"user",text:"你好"}]},
    {pinnedSkills:[{id:"knowledge",name:"知识解说"}]},
    {attached:[file("p1")],compactComposer:true}
  ]){
    p.setData(state);
    const props=editor(p);
    assert.match(props.hint,/@.*引用素材.*\/.*选择技能/);
    const empty=view(input,{...props,height:22});
    assert.ok(empty.includes(props.hint));
    assert.ok(empty.includes(props.placeholder));
    assert.equal(empty.find(n=>n.tag==="wx-editor").attr.style,"height:40px");
    const typed=view(input,{...props,value:"继续",height:22});
    assert.ok(!typed.includes(props.hint));
    assert.equal(typed.find(n=>n.tag==="wx-editor").attr.style,"height:22px");
    assert.equal(p.data.prompt,"");
  }
  assert.equal(editor(p).placeholder,"讲哪个知识点，给谁听？");
  assert.ok(!view(input,{placeholder:"生成",grow:0,value:""}).includes(editor(p).hint));
});

test("Agent offers the same inline reference actions, pictures first, and uses project IDs",()=>{
  const h=harness(),p=h.page("agent");
  const list=[...Array.from({length:16},(_,i)=>file("p"+(i+1))),
    {id:"v",isVideo:true,data:{thumbnailUrl:"/clip.png"}},
    {id:"a",isAudio:true,data:{}}];
  const files=h.service("../pages/agent/materials").materialLabels(list);
  const attached=[files[17],files[16],files[15],files[8]];
  p.setData({session:project("A",files),materials:files,attached,prompt:"帮我换成的风格"});
  p.input({detail:{value:"帮我换成＠的风格",cursor:5}});
  const tree=view(agent,p.data);
  const options=tree.filter(n=>n.attr?.bindtap==="pickMention");
  assert.ok(tree.some(n=>n.tag==="wx-cover-view"&&n.attr.class==="mention-popover"));
  assert.deepEqual(options.map(n=>n.attr["data-id"]),["p16","p9","v","a"]);
  assert.ok(flat(options[0]).includes("插入 @图片16"));
  assert.ok(flat(options[0]).includes("引用"));
  assert.equal(flat(options[0]).find(n=>n.tag==="wx-cover-image").attr.src,"/m/p16.jpg");
  p.pickMention(tap({id:options[0].attr["data-id"]}));
  assert.equal(p.data.prompt,"帮我换成@图片16 的风格");
  assert.ok(!view(agent,p.data).some(n=>n.attr?.bindtap==="pickMention"));
  p.onUnload();
});

test("Agent anchors the picker to the input row even if the keyboard moves after its last callback",()=>{
  const h=harness(),p=h.page("agent");
  const file16={...file("p16"),label:"图片16"};
  p.setData({attached:[file16],prompt:"这个让",keyboardHeight:398});
  h.wx.createSelectorQuery=()=>assert.fail("Agent must not snapshot keyboard transition coordinates");
  p.input({detail:{value:"这个让@",cursor:4}});
  for (const height of [454,852,568]) {
    h.wx.getWindowInfo=()=>({windowWidth:393,windowHeight:height,statusBarHeight:44});
    p.onResize();
    const tree=view(agent,p.data);
    const row=tree.find(n=>n.attr?.class==="composer-row");
    const menu=flat(row).find(n=>n.attr?.class==="mention-popover");
    assert.ok(menu);
    assert.doesNotMatch(menu.attr.style||"",/top:|fixed/);
    assert.equal(tree.some(n=>n.attr?.class==="mention-measure"),false);
  }
  const styles=fs.readFileSync("pages/agent/attach.wxss","utf8");
  assert.match(styles,/\.composer-row\s*\{[^}]*position: relative/);
  assert.match(styles,/\.composer-row \.mention-popover\s*\{[^}]*position: absolute;[^}]*bottom: calc\(100% \+ 6px\)/);
  p.onHide();
  p.pickMention(tap({id:"p16"}));
  assert.equal(p.data.prompt,"这个让@");
  assert.equal(p.data.mentionOpen,false);
  p.onUnload();
});
