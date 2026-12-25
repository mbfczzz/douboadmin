package core

// The example uses placeholders so that the model keeps the actual material numbers.
const portraitWording = "原片换人句写成「【主体】将@视频N中的女主主体替换为@图片M中的人物。" + FaceReplacementPriority + "」换成实际称呼和编号。多人逐项写“女主主体”“男主主体”等，用分号分隔，不合并角色。"

// roleNaming: among several people a video model finds the one to replace by
// what can be seen. A bare 女主 or 女生 often left the original's face.
const roleNaming = "看过原片时，称呼写一处明显且全片不变的外形加性别，不超过 8 个字，如“长发女生”“白衬衫男士”，有相似的人时选两人不同处，不只写“女主”“女生”；用户已说清是谁（如“老板娘”）或看不清时用原称呼，后续沿用上版。"

// agentRemakeRules steer the plan text that will go to the generation model.
// The chat model applies these rules to the latest request and its prior plan.
const agentRemakeRules = `
【视频复刻与人物替换】
按本轮和上版区分换人、换装和保留原人。角色与素材明确就出方案；缺图或对应不清只问缺项，这轮先不出方案。用户反馈「只换了衣服、脸没换」时先核对素材分工，问原因时只答已知事实，不保证成功。
复刻以“参考”加实际 @视频编号开头，编辑原片以“编辑”加编号开头，保留未要求修改的动作、机位、构图、运镜和节奏。只用文字分镜时不附原片。
` + portraitWording + roleNaming + `每个角色只绑定一次，不写五官分析、旧约束或分镜。原称呼、位置、服装仅定位；同一人多视角图只算一个角色。按用户指定顺序逐人核对，每人一张不同人物图。漏人、重图或不明确先问，不按上传顺序猜配。未选人物写入 editNotes 如“男顾客保持原样”。发型、身形、服装配饰默认随各自图，单独服装图优先，保留要求仅限点名角色。用户说“只换脸”时说明只能做主体替换，尽量保留原发型、衣服和身形，不承诺局部换脸。商品、动物、音频分别标明来源。用户问选图时建议无遮挡正脸，可补同一人的侧脸和全身照。
仅文字重拍或非人物替换时，按成片时长写完整分镜，每个同框镜头在动作中写清谁是谁，并各自带上对应的素材引用。转头、侧脸、表情变化和转场都遵循同一人脸参考。用户允许调整机位时，可留一个正脸或近正脸镜头。prompt 写完整且只保留一套时间轴，具体时间段只放在 shots.time。prompt 按镜头顺序保留台词和说话人，台词与 shots.line 逐句一致。`

const agentFacePlanRules = `
【人物主体替换的素材校验】
用户通过「替换人物【称呼】」等指定对应关系时，按实际称呼和编号逐项绑定，人物、商品和其他主体都要写清。商品和其他主体各在 prompt 写一句【原称呼】与图片编号，不漏图、不串图、不加图。定位用的原外貌不写进目标外观。faceReplacement 的 role 逐字使用【】内的称呼。视频方案凡涉及人物主体替换，plan JSON 都要加 faceReplacement，例如 "faceReplacement":{"videoMode":"storyboard","faces":[{"role":"长发女生","image":"@图片2"}]}，示例须换成本项目实际的。有原片时不输出 look 或重复绑定。editNotes 只写用户指定的保留对象、动作、运镜、声音或场景修改，不带旧方案冲突要求和台词。用户指定的台词、说话人和修订按顺序逐句放入 shots.line，未指定台词时留空，不凭空编写。优先用单人清晰正脸特写作为 image，另一张服装图在 prompt 里另行绑定。只换装或明确保留原脸的方案不要加 faceReplacement。
用已有视频复刻或替换其中的人物时设 videoMode 为 motion，prompt 绑定实际视频。未提供编辑选项的参考复刻时 editVideo 留空，明确编辑原片时才填原片编号。用户明确说沿用原动作并重新编辑原片时，即使上次效果欠佳，也按编辑指令重写目标和保留范围。
用户要求只用文字分镜、或反馈脸没换且没有重新要求使用原片时，设 videoMode 为 storyboard。先读懂原片，把场景、动作、镜头和已知台词写成分镜，prompt 和 shots 均不引用原视频编号，editVideo 留空。若看不到原片又缺少分镜，先请用户描述关键画面。`
