// The operator's template categories, in the mini-program's tab order
// (server core.TemplateCategoryOrder).
export const templateCategories = [
  "餐饮美食", "美容美发", "养生头疗", "减肥塑形", "私密养护", "娱乐休闲", "生鲜水果",
  "旅游景区", "鞋服箱包", "医药健康", "酒店", "母婴", "家装", "食品", "商超",
  "黄金珠宝", "物业", "教育培训", "宠物", "汽车", "婚庆",
];

// A first guess for a template's category from its words (批量分类 shows it
// for checking): the more specific trades first. "" when nothing matches.
const rules: [string, RegExp][] = [
  ["私密养护", /私密|产后修复|盆底/],
  ["养生头疗", /头疗|养生|按摩|推拿|足疗|足浴|泡脚|采耳|艾灸|水疗|洗头|肩颈|理疗|SPA/i],
  ["减肥塑形", /减肥|塑形|瘦身|体态|健身|燃脂|瑜伽|普拉提/],
  ["美容美发", /美容|美发|美甲|美睫|发型|理发|剪发|烫染|护肤|面部|皮肤管理|化妆|美妆|美业/],
  ["宠物", /宠物|猫咪|狗狗|萌宠/],
  ["汽车", /汽车|洗车|车行|4S|改装|贴膜|车主/],
  ["婚庆", /婚庆|婚礼|婚纱|求婚|写真|摄影/],
  ["母婴", /母婴|婴儿|宝宝|孕|早教|童装/],
  ["黄金珠宝", /黄金|珠宝|首饰|钻石|翡翠|玉石/],
  ["酒店", /酒店|民宿|宾馆|客栈/],
  ["旅游景区", /旅游|景区|景点|旅行|乐园|度假/],
  ["生鲜水果", /生鲜|水果|果蔬|蔬菜|海鲜/],
  ["鞋服箱包", /服装|女装|男装|鞋|箱包|包包|穿搭|试穿/],
  ["医药健康", /医药|药店|药房|保健|体检|口腔|齿科/],
  ["家装", /家装|装修|家居|家具|建材|全屋|定制柜/],
  ["教育培训", /教育|培训|课程|兴趣班|体验课|学校/],
  ["物业", /物业|社区|家政|保洁|维修/],
  ["娱乐休闲", /娱乐|休闲|KTV|电玩|游戏|剧本杀|密室|桌游|酒吧|影院|台球/i],
  ["食品", /食品|零食|特产|茶叶|酒水|饮料|调味/],
  ["餐饮美食", /餐饮|美食|餐厅|饭店|火锅|烧烤|奶茶|咖啡|小吃|甜品|烘焙|蛋糕|面馆/],
  ["商超", /商超|超市|便利店|百货|日用|产品|商品|种草|开箱/],
];

export function suggestCategory(t: { category?: string; title?: string; description?: string }) {
  if (t.category && templateCategories.includes(t.category)) return t.category;
  const words = [t.title, t.description, t.category].filter(Boolean).join(" ");
  return rules.find(([, re]) => re.test(words))?.[0] || "";
}
