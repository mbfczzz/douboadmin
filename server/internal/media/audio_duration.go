package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// AudioDuration is an uploaded audio's length in seconds (参考音频: the
// model's limits are checked on submit): a WAV by its header, an MP3 by
// its frames (variable bitrate included).
func AudioDuration(r io.Reader, typ string) (float64, error) {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return 0, err
	}
	if typ == "audio/wave" || typ == "audio/x-wav" {
		return wavDuration(data) // (its header gives the length)
	}
	return mp3Duration(data)
}

func wavDuration(b []byte) (float64, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0, errors.New("not a WAV file")
	}
	rate := 0
	for i := 12; i+8 <= len(b); {
		id, size := string(b[i:i+4]), int(binary.LittleEndian.Uint32(b[i+4:i+8]))
		body := i + 8
		switch {
		case id == "fmt " && body+12 <= len(b):
			rate = int(binary.LittleEndian.Uint32(b[body+8 : body+12])) // bytes a second
		case id == "data" && rate > 0:
			return float64(min(size, len(b)-body)) / float64(rate), nil
		}
		i = body + size + size%2
	}
	return 0, errors.New("WAV length unknown")
}

func mp3Duration(b []byte) (float64, error) {
	i := id3Size(b)
	samples, rate := 0, 0
	for i+4 <= len(b) {
		n, s, r, ok := mp3Frame(b[i:])
		if !ok {
			i++ // not a frame here: look for the next one
			continue
		}
		if first := samples == 0 && rate == 0; first && xingFrame(b[i:min(i+n, len(b))]) {
			rate, i = r, i+n // the encoder's header frame (Xing / Info): no sound
			continue
		}
		samples, rate, i = samples+s, r, i+n
	}
	if rate == 0 || samples == 0 {
		return 0, errors.New("no MP3 frames")
	}
	return float64(samples) / float64(rate), nil
}

// SniffMP3 tells an MP3 that starts with an audio frame (no ID3 tag, as
// recorders write) from other files: two frames back to back within head
// (read 4 KB: a frame is at most about 1.4 KB).
func SniffMP3(head []byte) bool {
	n, _, _, ok := mp3Frame(head)
	if !ok || n < 24 || n+4 > len(head) {
		return false
	}
	_, _, _, next := mp3Frame(head[n:])
	return next
}

// SkipID3: the bytes after an ID3v2 tag at the start (all of them without one).
func SkipID3(b []byte) []byte { return b[min(id3Size(b), len(b)):] }

// id3Size skips an ID3v2 tag at the start (its size is syncsafe).
func id3Size(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	return 10 + (int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f))
}

var (
	mp3Rates   = [4][3]int{{11025, 12000, 8000}, {}, {22050, 24000, 16000}, {44100, 48000, 32000}} // by version: 2.5, -, 2, 1
	mp3Bitrate = [2][16]int{
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},     // MPEG 2 / 2.5 layer III
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}, // MPEG 1 layer III
	}
)

// mp3Frame reads a layer III frame header: its length in bytes, samples
// and sample rate.
func mp3Frame(b []byte) (length, samples, rate int, ok bool) {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0, 0, 0, false
	}
	version, layer := int(b[1]>>3&3), int(b[1]>>1&3)
	bitIdx, rateIdx, pad := int(b[2]>>4), int(b[2]>>2&3), int(b[2]>>1&1)
	if version == 1 || layer != 1 || bitIdx == 0 || bitIdx == 15 || rateIdx == 3 {
		return 0, 0, 0, false
	}
	mpeg1 := 0
	if version == 3 {
		mpeg1 = 1
	}
	rate, bitrate := mp3Rates[version][rateIdx], mp3Bitrate[mpeg1][bitIdx]*1000
	if mpeg1 == 1 {
		return 144*bitrate/rate + pad, 1152, rate, true
	}
	return 72*bitrate/rate + pad, 576, rate, true
}

// xingFrame: a first frame carrying the encoder's Xing / Info header.
func xingFrame(f []byte) bool {
	return bytes.Contains(f[:min(len(f), 64)], []byte("Xing")) || bytes.Contains(f[:min(len(f), 64)], []byte("Info"))
}
