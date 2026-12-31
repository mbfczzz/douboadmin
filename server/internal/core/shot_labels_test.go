package core

import (
	"strings"
	"testing"
)

// However a prompt numbers its shots, each is told when it runs.
func TestEveryWayToNumberAShotHasItsSeconds(t *testing.T) {
	for own, want := range map[string]string{
		"【镜头1】王总靠着椅背，仰头喝酒。\n【镜头2】他放下酒杯，转头看过来。":        "【镜头1（00—04秒）】王总靠着椅背，仰头喝酒。\n【镜头2（04—09秒）】他放下酒杯，转头看过来。",
		"镜头1、王总靠着椅背，仰头喝酒。\n镜头2、他放下酒杯，转头看过来。":          "镜头1（00—04秒）、王总靠着椅背，仰头喝酒。\n镜头2（04—09秒）、他放下酒杯，转头看过来。",
		"镜头1：王总靠着椅背，仰头喝酒。\n镜头2：他放下酒杯，转头看过来。":          "镜头1（00—04秒）：王总靠着椅背，仰头喝酒。\n镜头2（04—09秒）：他放下酒杯，转头看过来。",
		"镜头1、镜头2都在包间里。\n镜头1、他仰头喝酒。\n镜头2、他放下酒杯，转头看过来。": "镜头1、镜头2都在包间里。\n镜头1（00—04秒）、他仰头喝酒。\n镜头2（04—09秒）、他放下酒杯，转头看过来。",
		"镜头1、2都在包间里。\n镜头1、他仰头喝酒。\n镜头2、他放下酒杯，转头看过来。":   "镜头1、2都在包间里。\n镜头1（00—04秒）、他仰头喝酒。\n镜头2（04—09秒）、他放下酒杯，转头看过来。",
	} {
		plan := map[string]any{"kind": "video", "prompt": own, "shots": shotsAt("0-4秒", "4-9秒")}
		told := timedOf(timedReply(plan))
		if got, _ := promptOf(t, told); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		} else if back, _ := promptOf(t, WithoutTimes(told)); back != own {
			t.Errorf("taken off: %s", strings.ReplaceAll(back, "\n", "⏎"))
		}
	}
}
