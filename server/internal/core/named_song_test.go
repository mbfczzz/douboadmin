package core

import "testing"

// A film cannot sing a certain song: whoever names one is told so before they
// pay for it.
func TestUsersWhoNameASongAreTold(t *testing.T) {
	for _, q := range []string{"男主在桥上吹笛子，吹《送别》", "唱的是送别那首", "背景音乐用《茉莉花》", "歌曲是茉莉花，要原唱", "《送别》这首歌的旋律"} {
		if SongNote(q, false) == "" {
			t.Errorf("%q names a song", q)
		}
		if SongNote(q, true) != "" { // the project may have it
			t.Errorf("%q with a sound of theirs", q)
		}
	}
	for _, q := range []string{"配一段轻快的音乐", "女主在台上唱歌", "《面馆三十年》这个标题不变", "她唱得很投入", "读一读《论语》", "女主说：“我想唱《送别》”"} {
		if note := SongNote(q, false); note != "" {
			t.Errorf("%q names none: %s", q, note)
		}
	}
}
