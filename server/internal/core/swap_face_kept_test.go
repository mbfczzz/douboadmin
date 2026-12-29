package core

import (
	"slices"
	"strings"
	"testing"
)

// Somebody is swapped, and yet the face is to stay: then it is not theirs to
// hide. That the new one is not to change, or the old one not to come back, is
// no such wish.
func TestAFaceThatIsToStayIsNotSwapped(t *testing.T) {
	const swap = "把视频1里的女主换成图片1的人"
	for wish, stays := range map[string]bool{
		"脸不要换 脸不换 脸别动 脸不变 五官不变 长相保持不变 脸要保留 脸还是原来的 脸用原片的 不换脸 别换脸 不需要换脸 不要动她的脸 不改变长相 保留原来的脸 保留原脸 保留她的脸 保留女主原来的脸 保留视频里的脸 沿用原来的脸 女主的脸不要换 衣服和脸都不变 只换衣服，不换脸": true,
		"全程不换脸 全片不换脸、不换装 禁止换脸、换装 禁止串脸、融合或保留原脸 不得保留原脸 不要保留原来的脸 被替换角色不能出现原脸 不改脸型 保留原来的面部表情 保留原片的面部表情和动作 不要改变面部表情 保持五官清晰 保持面部特征稳定 脸不要变形 图片1的脸不变 脸要和图片1一样 每个镜头脸都不要变 换后脸不变 侧脸也保持这张脸 各镜头保持同一张脸 只换头像不换衣服 不换衣服只换脸 " +
			"其他人的脸不变 旁边人的脸不要换 男主的脸不要换 不要只换衣服不换脸 脸一定要换 人脸必须优先替换，不能只换衣服 工人脸不替换成主讲人 不换成模板脸 嘴型保持不变": false,
	} {
		for _, wish := range strings.Fields(wish) {
			for _, said := range []string{swap + "，" + wish, wish + "。" + swap} {
				if who, _ := SwapSaid(said, 1, 1); slices.Equal(who, []string{"女主"}) == stays {
					t.Errorf("%s: %q", said, who)
				}
			}
		}
	}
}
