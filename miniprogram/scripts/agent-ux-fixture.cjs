const { harness } = require("./harness.cjs");
const tap = (dataset) => ({currentTarget:{dataset}});
const later = () => new Promise(setImmediate);
const file = (id) => ({id, isImage:true, data:{type:"image/jpeg",size:1000,url:"/m/"+id+".jpg"}});
const project = (id,files) => ({id,version:1,data:{skill:"general",title:id,assets:files.map(a=>a.id)},assets:files});
const model = (id) => ({id, kind:"video", name:id, modes:["omni_ref"], referenceTypes:["image"], durations:[15], ratios:["9:16"], resolutions:["720p"]});
const plan = { kind:"video", title:"短片", duration:15, resolution:"720p", ratio:"9:16", prompt:"猫参考@图片1。", shots:[] };
const message = { id:"plan-a", latest:true, role:"assistant", plan };

async function fixture() {
  const h=harness();
  await h.api.signIn();
  const p=h.page("agent"), api=h.service("agent"), cfg=h.service("../utils/config-cache");
  const label=h.service("../pages/agent/materials").materialLabels;
  const files=label([file("a")]);
  p.setData({session:project("A",files),materials:files,messages:[message],planModel:"low"});
  api.sessionDetail=async id=>project(id, id==="A" ? files : [file("b")]);
  cfg.loadConfig=async()=>({models:[model("low"),model("high")]});
  return {p,h,api,cfg,files,label};
}

function restart(h) {
  const fresh=harness();
  for (const [key,value] of h.storage) fresh.storage.set(key,value);
  fresh.service("agent").sessionDetail=h.service("agent").sessionDetail;
  fresh.service("../utils/config-cache").loadConfig=h.service("../utils/config-cache").loadConfig;
  fresh.service("job-pages").jobPage=h.service("job-pages").jobPage;
  fresh.api.request=h.api.request;
  return fresh.page("agent");
}

module.exports = { tap, later, file, project, model, plan, message, fixture, restart };
