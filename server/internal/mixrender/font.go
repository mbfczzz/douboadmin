package mixrender

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

// Chinese fonts as distributions install them, by file and family. The
// subtitles name the family and load it from its directory, so a static
// FFmpeg without fontconfig still finds it.
var fonts = []struct{ glob, family string }{
	{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/NotoSansCJK*.tt[cf]", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/*/NotoSansCJK*.tt[cf]", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/SourceHanSans*.ot[cf]", "Source Han Sans SC"},
	{"/usr/share/fonts/*/wqy-microhei.ttc", "WenQuanYi Micro Hei"},
	{"/usr/share/fonts/*/*/wqy-microhei.ttc", "WenQuanYi Micro Hei"},
}

func findFont() (family, file string) {
	if windows := os.Getenv("SystemRoot"); runtime.GOOS == "windows" && windows != "" {
		dir := filepath.Join(windows, "Fonts")
		for _, f := range []struct{ file, family string }{
			{"msyh.ttc", "Microsoft YaHei"},
			{"NotoSansSC-VF.ttf", "Noto Sans SC"},
			{"simsun.ttc", "SimSun"},
		} {
			path := filepath.Join(dir, f.file)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return f.family, path
			}
		}
	}
	for _, f := range fonts {
		if found, _ := filepath.Glob(f.glob); len(found) > 0 {
			return f.family, found[0]
		}
	}
	return "", ""
}

// fontCell is how high a line of a font is, in ems (Noto Sans CJK: 1.448);
// 1 when the file does not say.
func fontCell(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer f.Close()
	at := func(offset int64) int { // the 16 bits there
		b := make([]byte, 2)
		if _, err := f.ReadAt(b, offset); err != nil {
			return 0
		}
		return int(binary.BigEndian.Uint16(b))
	}
	long := func(offset int64) int64 { return int64(at(offset))<<16 | int64(at(offset+2)) }
	font := int64(0)
	if long(0) == 0x74746366 { // "ttcf", several fonts: they share these
		font = long(12)
	}
	em, high := 0, 0
	for i := range int64(at(font + 4)) {
		switch entry := font + 12 + i*16; long(entry) {
		case 0x68656164: // "head": unitsPerEm
			em = at(long(entry+8) + 18)
		case 0x4f532f32: // "OS/2": usWinAscent, usWinDescent
			high = at(long(entry+8)+74) + at(long(entry+8)+76)
		}
	}
	if cell := float64(high) / float64(max(1, em)); cell >= 1 && cell <= 3 {
		return cell
	}
	return 1
}

// fontSize is what an ASS style says for characters this large (px):
// libass, as Windows does, takes the size of a font as the height of a line.
func (t Tools) fontSize(px int) int { return int(math.Round(float64(px) * max(1, t.cell))) }
