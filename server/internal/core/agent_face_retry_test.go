package core

import "testing"

func TestFaceRetryAdvice(t *testing.T) {
	var m AgentMemory
	editors, videos := []string{"editor"}, []string{"视频1"}
	for _, q := range []string{"脸没换成功", "人脸没有替换成功", "换脸没成功", "参考模式生成的女主脸没有被替换", "怎么人脸替换又失败了？", "只换了衣服，五官没变", "后几秒又变回原来的脸", "脸还是原视频里的"} {
		if !m.FaceRetryAdvice(q, editors, videos, 1) || !AgentTextOnly(m.EditTurn(q, q, editors, videos, 1)) {
			t.Error(q)
		}
	}
	for _, q := range []string{"如果换脸失败怎么办", "编辑模式也换脸失败了", "脸没换，不要编辑", "脸没换，只用参考模式", "换脸成功了", "衣服没换", "换脸没成功，只要原因", "@视频2 换脸没成功", "台词：“换脸失败了”", "后面又变回去了"} {
		if m.FaceRetryAdvice(q, editors, videos, 1) {
			t.Error(q)
		}
	}
	if m.FaceRetryAdvice("脸没换", nil, videos, 1) || m.FaceRetryAdvice("脸没换", editors, videos, 2) {
		t.Error("unavailable or ambiguous")
	}
	m.Confirmed = MemoryWork{Kind: "video", Prompt: "参考@视频2。禁止串脸。"}
	if !m.FaceRetryAdvice("后面又变回去了", editors, []string{"视频2"}, 2) || m.FaceRetryAdvice("没换成功", editors, videos, 2) {
		t.Error("wrong original")
	}
}
