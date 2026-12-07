package mixplan

import (
	"reflect"
	"testing"
)

// Subtitles follow the 配音 (shown while it is read, not spread over a
// longer cut); a long sentence breaks at its commas.
func TestCaptionsFollowTheVoice(t *testing.T) {
	sentences := Sentences("春天来了，我们一起去公园散步吧。阳光很好！\n记得带上相机")
	if !reflect.DeepEqual(sentences, []string{"春天来了，我们一起去公园散步吧", "阳光很好！", "记得带上相机"}) {
		t.Fatal(sentences)
	}
	caps := Captions(sentences, 0, 12) // a 12 s voice over a 30 s cut
	if len(caps) != 3 || caps[0].In != 0 || caps[2].Out != 12 || caps[1].In != caps[0].Out {
		t.Fatal(caps)
	}
	if caps[0].Out <= caps[1].Out-caps[1].In {
		t.Fatal("a longer sentence shows longer", caps)
	}
	if len(Sentences("这一段话非常非常长需要在逗号处断开，后半句接着说")) != 2 {
		t.Fatal("long sentence")
	}
	if Captions(sentences, 0, 0) == nil || len(Captions(nil, 0, 10)) != 0 {
		t.Fatal("empty")
	}
}
