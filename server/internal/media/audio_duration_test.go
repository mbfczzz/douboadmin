package media

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// An MP3 of frames only (as a recorder writes) is told apart from other
// files and timed by its frames, with or without an ID3 tag; a WAV by its
// header.
func TestAudioDurations(t *testing.T) {
	frame := make([]byte, 417) // MPEG-1 layer III, 128 kbps, 44.1 kHz: 417 bytes, 1152 samples
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	mp3 := bytes.Repeat(frame, 115) // 115 × 1152 / 44100 ≈ 3.004 s
	if !SniffMP3(mp3[:512]) || SniffMP3([]byte("not an mp3 file at all, just text")) {
		t.Fatal("sniff")
	}
	for _, data := range [][]byte{mp3, append(append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10)...), mp3...)} {
		if d, err := AudioDuration(bytes.NewReader(data), "audio/mpeg"); err != nil || math.Abs(d-3.004) > 0.01 {
			t.Fatal(d, err)
		}
	}
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	wav = binary.LittleEndian.AppendUint32(wav, 16)
	wav = append(wav, 1, 0, 1, 0)                       // PCM, mono
	wav = binary.LittleEndian.AppendUint32(wav, 16000)  // 16 kHz
	wav = binary.LittleEndian.AppendUint32(wav, 32000)  // bytes a second
	wav = append(wav, 2, 0, 16, 0)                      // block, bits
	wav = append(append(wav, "data"...), 0, 0xfa, 0, 0) // 64000 bytes
	wav = append(wav, make([]byte, 64000)...)
	if d, err := AudioDuration(bytes.NewReader(wav), "audio/wave"); err != nil || d != 2 {
		t.Fatal(d, err)
	}
	if _, err := AudioDuration(bytes.NewReader([]byte("junk")), "audio/mpeg"); err == nil {
		t.Fatal("junk has a length")
	}
}

// An ID3 tag's size is read whole (no frame inside it counted); one frame
// header alone, or a short first frame, is not taken for an MP3.
func TestAudioEdges(t *testing.T) {
	if id3Size([]byte("ID3\x04\x00\x00\x00\x00\x00\x06")) != 16 || id3Size([]byte("ID3\x04\x00\x00\x00\x00\x01\x00")) != 138 {
		t.Fatal(id3Size([]byte("ID3\x04\x00\x00\x00\x00\x00\x06")))
	}
	if SniffMP3([]byte{0xff, 0xfb, 0x90, 0x64}) || SniffMP3(append([]byte{0xff, 0xfb, 0x90, 0x64}, make([]byte, 600)...)) {
		t.Fatal("a lone header taken for an MP3")
	}
}
