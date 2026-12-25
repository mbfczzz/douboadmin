// 视频转白模 (the 创作 page's tile): the people of a video become plain white
// mannequins on a clean backdrop, motion and camera kept, to serve as a clean
// motion reference. An ordinary edit of the video (编辑模式) with these words,
// which the server's Agent hands out too (core/agent_whitemodel.go: the same
// text, checked by scripts/white-model.test.cjs).
export const WHITE_MODEL_PROMPT = [
  "把视频中的所有人物替换成纯白色的人体模型（白模），动作和镜头保持原样。",
  "【主体】每个人物都换成白模：光头，面部平整、没有五官细节，没有头发、服装花纹和配饰，全身统一的哑光白色，体型和身高比例跟随原人物。人数不变，一人对应一个白模，不增加、不减少、不合并。人物手里拿的物品换成同样形状的白色简模。",
  "【场景】背景换成干净的浅灰白色无缝背景，地面只保留人物脚下柔和的接触阴影，不保留原来的环境和杂物。",
  "【动作】每个白模完整继承原人物的动作、走位、节奏和停顿：肢体角度、手部动作、相互接触、前后遮挡和相对位置都与原视频一致，不改编、不简化、不新增动作。",
  "【构图与运镜】镜头运动、景别、构图、人物在画面中的大小和位置与原视频一致，不加切镜，不新增特写。",
  "【材质与光影】柔和均匀的影棚光，白模表面为哑光石膏质感，轮廓清晰，不过曝。",
  "【声音与画面上的字】全程静音；原视频里叠加的字和水印都不保留，画面上没有字。",
  "【约束】画面中只出现白模和浅色背景，不出现真人的皮肤、五官、头发和原来的服装，画面上没有字和水印。",
].join("\n");
