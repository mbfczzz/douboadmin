package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// libraryFiles is the files asked for; when each was agreed to is this
// server's to say.
func libraryFiles(was, asked []core.LibraryFile, agreed []string) []core.LibraryFile {
	now, out := time.Now().UTC(), []core.LibraryFile{}
	for _, f := range asked {
		f.AgreedAt = nil
		if i := slices.IndexFunc(was, func(old core.LibraryFile) bool { return old.Asset == f.Asset }); i >= 0 {
			f.AgreedAt = was[i].AgreedAt
		}
		if f.AgreedAt == nil && slices.Contains(agreed, f.Asset) {
			f.AgreedAt = &now
		}
		out = append(out, f)
	}
	return out
}

// libraryMaterial is what a library needs to know of an asset.
type libraryMaterial struct {
	media.Asset
	SourceVideoID string `json:"sourceVideoId"`
}

func (m libraryMaterial) clip() mixplan.Clip {
	return mixplan.Clip{Image: strings.HasPrefix(m.Type, "image/"), Seconds: m.Duration}
}

// errLibraryGone: deleted, or refused by the content check since.
var errLibraryGone = errors.New("有素材已删除或未通过内容安全检测，请重新添加")

func (a *Server) libraryAsset(ctx context.Context, owner, id string) (core.Record, libraryMaterial, error) {
	var m libraryMaterial
	row, err := a.Store.Get(ctx, "assets", id)
	if errors.Is(err, core.ErrNotFound) {
		return row, m, errLibraryGone
	}
	if err != nil {
		return row, m, err
	}
	if row.Owner != owner || json.Unmarshal(row.Data, &m) != nil || m.Key == "" || m.SecCheck == "risky" {
		return row, m, errLibraryGone
	}
	return row, m, nil
}

// checkLibrary: every file is the user's and once in it, those fetched by a
// link were agreed to, and all of it is no more than a library holds. A file
// it had that is gone since is dropped.
func (a *Server) checkLibrary(ctx context.Context, owner string, l *core.MixLibrary, was []core.LibraryFile) error {
	if len(l.Files) > core.MaxLibraryFiles {
		return fmt.Errorf("一个素材库最多放 %d 个素材", core.MaxLibraryFiles)
	}
	seen, kept, total := map[string]bool{}, []core.LibraryFile{}, 0
	l.Slices = 0
	for _, f := range l.Files {
		if seen[f.Asset] {
			return errors.New("这个素材已经在库里了")
		}
		seen[f.Asset] = true
		_, m, err := a.libraryAsset(ctx, owner, f.Asset)
		if errors.Is(err, errLibraryGone) && slices.ContainsFunc(was, func(old core.LibraryFile) bool { return old.Asset == f.Asset }) {
			continue
		}
		if errors.Is(err, errLibraryGone) {
			return err
		}
		if err != nil {
			return errors.New("素材暂时读不到，请稍后重试")
		}
		clip := m.clip()
		if !clip.Image && !strings.HasPrefix(m.Type, "video/") {
			return errors.New("素材库只能放图片和视频")
		}
		if m.SourceVideoID != "" && f.AgreedAt == nil {
			return errors.New("请先确认你有权使用这条视频")
		}
		n := mixplan.Slices(clip, l.Piece)
		if n == 0 {
			return errors.New("有视频读不出时长，请换一个文件")
		}
		f.Marked(n)
		kept, total, l.Slices = append(kept, f), total+n, l.Slices+n-len(f.Off)
	}
	if total > core.MaxLibrarySlices {
		return fmt.Errorf("会切成 %d 段，一个素材库最多 %d 段。把每段调长一点，或少放几个素材", total, core.MaxLibrarySlices)
	}
	l.Files = kept
	return nil
}

// libraryConfig is what the page needs of 素材库, nil where it is not offered.
func (a *Server) libraryConfig(ctx context.Context) any {
	if !a.librariesReady(ctx) {
		return nil
	}
	return map[string]any{"pieces": mixplan.PoolPieces, "files": core.MaxLibraryFiles, "slices": core.MaxLibrarySlices, "links": a.Hot.Ready()}
}

// validPool: a mix of a 素材库 is a 手动混剪 whose pictures follow nothing but
// the slices, each named one that there may be.
func validPool(in *core.JobInput) error {
	mix := in.Mix
	switch {
	case !slices.Contains(core.MixStyles, mix.Style) || mix.Subtitles != nil || mix.RemoveSubtitles != nil || mix.Sound != nil || mix.Board != nil:
		return errors.New("素材库合成请使用手动混剪")
	case mix.Transcribe || mix.Trim || mix.Arrange:
		return errors.New("素材库合成不能使用语音转文字和按文案配画面")
	case !slices.Contains(mixplan.PoolPieces, mix.Pool.Piece):
		return errors.New("请重新选择切片时长")
	}
	for _, list := range [][][2]int{mix.Pool.Off, mix.Pool.Open, mix.Pool.End} {
		if len(list) > core.MaxLibrarySlices || slices.ContainsFunc(list, func(at [2]int) bool {
			return at[0] < 0 || at[0] >= len(in.Assets) || at[1] < 0 || at[1] >= core.MaxLibrarySlices
		}) {
			return errors.New("素材库有变动，请重新打开")
		}
	}
	return nil
}

// poolHolds: there are slices to make a video of, no more than a library has.
func (a *Server) poolHolds(ctx context.Context, user string, in core.JobInput) error {
	clips, err := a.boardPlanner().MixClips(ctx, user, in)
	if err != nil {
		return err
	}
	total := 0
	for i, c := range clips {
		if slices.Contains(in.Assets[:i], in.Assets[i]) {
			return errors.New("素材库里有重复的素材，请重新打开")
		}
		total += mixplan.Slices(c, in.Mix.Pool.Piece)
	}
	if total > core.MaxLibrarySlices {
		return fmt.Errorf("碎片最多 %d 段，请把每段调长一点", core.MaxLibrarySlices)
	}
	if most := mixplan.PoolSeconds(clips, *in.Mix.Pool, in.Mix.CutStyle().Fade); most+0.5 < float64(in.Duration) {
		return fmt.Errorf("可用的碎片只够 %d 秒，请选短一点的时长，或往素材库里再加素材", int(most))
	}
	return nil
}
