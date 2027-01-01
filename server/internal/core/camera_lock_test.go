package core

import (
	"strings"
	"testing"
)

func TestCameraIsNotTheHandOrTheActor(t *testing.T) {
	for _, a := range []string{"她手持一只杯子。", "食指沿着文字下移。", "男生把手边的椅子拉开。", "右手将书推近镜头。", "人物向左平移一步。", "定机位，不做推拉和环绕。", "焦点跟到落脚处。"} {
		if hasTravel(a) {
			t.Error("actor motion mistaken for a camera move", a)
		}
	}
	for _, a := range []string{"镜头从中景缓慢推近到食指。", "镜头平移，门框离开画面。", "慢推到人物侧脸。", "手持跟拍", "女主抬起手，摄影机跟到指尖。"} {
		if !hasTravel(a) {
			t.Error("lost movement", a)
		}
	}
}

func TestLockedViewWinsOverIncompatibleMotion(t *testing.T) {
	const q = "全程固定镜头，拍一个人物推荐绘本的口播视频"
	const p = "镜头1：他手持绘本，镜头缓慢推近。他说：“请把镜头推近。”\n镜头2：他将书推近镜头，指尖在目录上向下滑，镜头跟到指尖。"
	got, fields := composed(t, q, p, map[string]any{"camera": "首镜推进，第二镜环绕。", "shots": []map[string]string{
		{"time": "0-7秒", "scene": "他手持绘本，镜头缓慢推近。", "line": "请把镜头推近。"},
		{"time": "7-15秒", "scene": "指尖在目录上停住，镜头跟到指尖。"},
	}})
	if !strings.Contains(got, "他将书推近镜头") || strings.Count(got, "请把镜头推近。") != 1 || !strings.Contains(got, "固定") ||
		containsAny(got, "镜头缓慢推近", "环绕", "镜头跟到") || strings.Contains(string(Data(fields["shots"])), "镜头跟到") {
		t.Fatal(got, fields["shots"])
	}
}

func TestLockedFinalShotDoesNotFreezeEarlierShots(t *testing.T) {
	const q = "镜头1：男生开门，镜头跟拍。\n镜头2：两人落座，固定机位。"
	const camera = "镜头1沿男生的肩线从背后跟拍，停在门侧；镜头2固定机位拍两人反应。"
	_, fields := composed(t, q, q, map[string]any{"camera": camera})
	if fields["camera"] != camera {
		t.Fatal(fields)
	}
	for _, text := range []string{"不要固定机位", "最后一镜固定镜头", "第一镜缓慢横移，第二镜固定机位", "开头固定镜头，过门之后跟随"} {
		if fixedView(text) {
			t.Error(text)
		}
	}
	for _, text := range []string{"全程固定机位", "摄影机不动", "锁死机位", "固定镜头拍摄", "不要运镜"} {
		if !fixedView(text) {
			t.Error(text)
		}
	}
}

func TestCameraContinuityPreservesOneTakeAndOriginalLight(t *testing.T) {
	const p = "一镜到底，男店员推门走进店内，转身把书递给客人。"
	got, fields := composed(t, "做一个书店宣传片，一镜到底", p, nil)
	if strings.Contains(got, "切到") || strings.Contains(got, "镜头2") || fields["shots"] != nil {
		t.Fatal(got)
	}
	prev := map[string]any{"kind": "video", "duration": 10, "prompt": "他把书放回桌上。", "light": "傍晚的冷光从左边窗户斜照在桌面。", "camera": "平视近景固定，焦点在书脊上。"}
	old := timedReply(prev)
	m := AgentMemory{Draft: MemoryWork{Kind: "video", JobID: "prior", Duration: 10, Prompt: prev["prompt"].(string)}}
	next := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": "他把书放回桌上，说：“明天见。”", "light": "红色聚光灯从头顶直射。", "camera": "猛推到脸部。"})
	got = m.DesignPlan(next, JobInput{Prompt: "只改台词，其他不变"}, nil, func() string { return old })
	_, f := promptOf(t, got)
	if f["light"] != prev["light"] || f["camera"] != prev["camera"] || !strings.Contains(got, "明天见") {
		t.Fatal(got)
	}
}

func TestCameraDoesNotRestoreARejectedMove(t *testing.T) {
	for _, tc := range []struct{ q, move, avoid string }{
		{"用一镜到底拍摄", "中景起，切到人物眼睛特写。", "切到"},
		{"人物口播，不要推拉", "先缓推到人物面前。", "推"},
		{"人物抬头，不要慢推", "镜头缓慢推进。", "推进"},
		{"拍她的表情，别跟拍", "平视跟拍。", "跟拍"},
		{"一镜到底，不要环绕", "侧面环绕到身后。", "环绕"},
	} {
		got, fields := composed(t, tc.q, "女生站在窗边，缓缓抬头。", map[string]any{"camera": tc.move})
		if strings.Contains(got, tc.avoid) || fields["camera"] == tc.move || !strings.Contains(got, "【运镜】") {
			t.Error(tc.q, got)
		}
	}
	for _, scene := range []string{"亮边沿瓶身下移。", "窗框的阴影缓缓横移。", "反光沿车身前移。", "剧情推进到高潮。"} {
		if hasTravel(scene) {
			t.Error(scene)
		}
	}
}
