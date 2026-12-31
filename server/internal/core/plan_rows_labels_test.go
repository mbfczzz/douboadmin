package core

import (
	"strings"
	"testing"
)

// The lines that a prompt lists by the number of their shots stand in the rows
// of those shots, each its own.
func TestListedLinesStandInTheirOwnRows(t *testing.T) {
	prompt := "镜头1：老王站在吧台前拱手。\n镜头2：老王揭开锅盖，热气冲上来。\n镜头3：一排柴火炉灶并排燃着。\n【声音】全程女声画外音。镜头1旁白“来镇上就找你老王！”；镜头2旁白“来老王炒鸡就为这一口正宗的家乡柴火鸡”；镜头3旁白“一排柴火炉灶，口口锅里都炖着鸡”。"
	plan := facePlan{Prompt: prompt, Shots: []planShot{
		{Time: "0-4秒", Scene: "老王拱手", Line: "来镇上就找你老王！"},
		{Time: "4-9秒", Scene: "老王揭开锅盖", Line: ""},
		{Time: "9-15秒", Scene: "一排柴火炉灶", Line: "来老王炒鸡就为这一口正宗的家乡柴火鸡，一排柴火炉灶，口口锅里都炖着鸡"},
	}}
	told := asTold(plan, prompt, "")
	if told[1] != "来老王炒鸡就为这一口正宗的家乡柴火鸡" || told[2] != "一排柴火炉灶，口口锅里都炖着鸡" || told[0] != "" {
		t.Errorf("%v", told)
	}
	// And nobody in the picture is given one that the voice-over has already.
	visual, _, _ := AgentMemory{}.spoken(plan, "每个分镜都要口播")
	if strings.Contains(visual, "开口说") || strings.Count(visual, "口口锅里都炖着鸡") != 1 {
		t.Error(visual)
	}
}

// A line without a name is of the one who complains in its shot, not of the
// only one who has said anything so far.
func TestALineIsOfWhoeverComplains(t *testing.T) {
	plan := facePlan{Prompt: "镜头1：女主端着笋尖走来，说：“这包免切免泡。”\n镜头2：丈夫看了一眼锅，皱眉抱怨。\n镜头3：女主把笋尖下锅，说：“你尝尝再说。”", Shots: []planShot{
		{Time: "0-5秒", Scene: "女主端着笋尖走来", Line: "这包免切免泡。"},
		{Time: "5-10秒", Scene: "丈夫看了一眼锅，皱眉抱怨", Line: "笋尖还要泡还要切，太麻烦了。"},
		{Time: "10-15秒", Scene: "女主把笋尖下锅", Line: "你尝尝再说。"},
	}}
	visual, _, _ := AgentMemory{}.spoken(plan, "要有冲突剧情")
	_, shot, _ := strings.Cut(visual, "镜头2：")
	shot, _, _ = strings.Cut(shot, "镜头3：")
	if !strings.Contains(shot, "太麻烦了") || strings.Contains(shot, "女主") || !strings.Contains(shot, "丈夫开口说") {
		t.Error(visual)
	}
}
