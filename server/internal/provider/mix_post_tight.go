package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
)

// 去停顿 (core.PostEdit.Tight): each clip of the job in the pieces that stay
// once the pauses in what is heard are cut out of it.

// tightEdit is the job's edit with those pieces as its clips; parts: which
// of the clips asked for each piece is of; cut: the seconds taken out.
type tightEdit struct {
	edit  *core.PostEdit
	parts []int
	cut   float64
}

// tightened listens to each video once: to the sound made instead of its own
// (a translation, its voices alone), else to its own.
func (p *Mix) tightened(ctx context.Context, edit *core.PostEdit, videos []media.MixAsset, sources []mixrender.PostClip) (tightEdit, error) {
	tools, out := p.Renderer.(postRenderer), tightEdit{edit: edit.Clone()}
	out.edit.Clips = nil
	heard := map[int][][2]float64{}
	most := max(1, mixrender.PiecesMost/len(edit.Clips))
	for i, c := range edit.Clips {
		pauses, known := heard[c.Asset]
		if !known {
			var err error
			if pauses, err = tools.Quiet(ctx, cmp.Or(sources[c.Asset].Sound, sources[c.Asset].Path)); err != nil {
				return out, err
			}
			heard[c.Asset] = pauses
		}
		from, to := c.Span(videos[c.Asset].Seconds)
		out.cut += to - from
		for _, span := range mixrender.Tight(from, to, pauses, most) {
			out.edit.Clips = append(out.edit.Clips, core.PostClip{Asset: c.Asset, From: span[0], To: span[1]})
			out.parts = append(out.parts, i)
			out.cut -= span[1] - span[0]
		}
	}
	return out, nil
}
