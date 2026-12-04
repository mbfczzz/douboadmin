package core

import (
	"errors"
	"strings"
	"testing"
)

// Off by default; on, all reference videos together within the seconds set
// (a tenth of a second allowed for how files record their length).
func TestReferenceVideoTotal(t *testing.T) {
	m := Model{Kind: "video", Settings: ModelSettings{ReferenceVideoTotalSeconds: 20}}
	if ReferenceVideoTotalError(m, []float64{15, 12}) != nil {
		t.Fatal("checked while off")
	}
	m.Settings.ReferenceVideoTotal = true
	for _, ok := range [][]float64{nil, {20}, {8, 12.05}, {5, 5, 5}} {
		if err := ReferenceVideoTotalError(m, ok); err != nil {
			t.Fatal(ok, err)
		}
	}
	err := ReferenceVideoTotalError(m, []float64{12.34, 9})
	var ref ReferenceVideoError
	if err == nil || !strings.Contains(err.Error(), "参考视频合计 21.4 秒，超过此模型的 20 秒上限") || !errors.As(err, &ref) {
		t.Fatal(err)
	}
}

func TestReferenceVideoTotalSettings(t *testing.T) {
	video := Model{Kind: "video"}
	for _, c := range []struct {
		m    Model
		s    ModelSettings
		want string
	}{
		{video, ModelSettings{}, ""},
		{video, ModelSettings{ReferenceVideoTotalSeconds: 30}, ""}, // kept while off
		{video, ModelSettings{ReferenceVideoTotal: true, ReferenceVideoTotalSeconds: 30}, ""},
		{video, ModelSettings{ReferenceVideoTotal: true}, "请填写参考视频总时长上限"},
		{video, ModelSettings{ReferenceVideoTotal: true, ReferenceVideoTotalSeconds: 601}, "1–600 秒"},
		{video, ModelSettings{ReferenceVideoTotalSeconds: -1}, "1–600 秒"},
		{Model{Kind: "image"}, ModelSettings{ReferenceVideoTotal: true, ReferenceVideoTotalSeconds: 30}, "只适用于视频模型"},
	} {
		err := c.s.validateReferenceVideoTotal(c.m)
		if (c.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.want)) {
			t.Fatal(c.s, err)
		}
	}
}
