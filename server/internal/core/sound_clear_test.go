package core

import "testing"

// "口播清晰流畅" stands under every request of some users: the original's sound is
// that as well, and they are not asked about it.
func TestClearSpeechIsNoOtherSound(t *testing.T) {
	for q, open := range map[string]bool{
		"口播清晰流畅": false, "内容情节话术不变 背景不变 ，口播清晰流畅，": false, "声音要清楚自然": false, "口播不要卡顿": false, "说话清晰一点": false, "全程口播流畅、不读错字": false,
		"声音要温柔": true, "口播激情一点": true, "口播流畅，加背景音乐": true, "声音要清晰的男声": true, "更改口播": true, "口播换成四川话": true,
	} {
		if got := wishOfSound(AsGiven(q), false); got.open != open || got.gone || got.voice != "" {
			t.Errorf("%s: %+v", q, got)
		}
	}
	if got := wishOfSound("声音清晰一点，改成男声", false); got.voice != "改成男声" {
		t.Errorf("%+v", got)
	}
}

// "声音按我的来" is for another voice than the original's, "台词按我的来" is on the words.
func TestTheirOwnVoiceIsAWishForAnother(t *testing.T) {
	for q, want := range map[string]bool{"声音按我的来": true, "声音照我的": true, "配音用我的声音": true, "台词按我的来": false, "声音按原来的": false} {
		if got := wishOfSound(q, false).open; got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
}
