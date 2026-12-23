package provider

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
)

type Router struct {
	AI     Provider
	Import Provider
	Chat   *DirectChat // DeepSeek / 豆包 called directly; nil when not set up
	// Seedance and Seedream at 火山方舟 (the fixed arkvideo: / arkimage:
	// models); nil when not set up.
	ArkVideo *ArkVideo
	ArkImage *ArkImage
	// AI混剪, rendered on this server (core/mix.go); nil when not set up.
	Mix *Mix
}

func (p Router) Generate(ctx context.Context, j core.Job) (string, error) {
	if j.Input.PlansMix() {
		if p.Mix == nil {
			return "", fmt.Errorf("AI混剪尚未配置")
		}
		return p.Mix.PlanBoards(ctx, j)
	}
	if j.Input.Kind == "import" {
		if p.Import == nil {
			return "", fmt.Errorf("素材导入服务尚未配置")
		}
		return p.Import.Generate(ctx, j)
	}
	if !core.IsGeneration(j.Input.Kind) {
		return "", fmt.Errorf("该任务类型已停止支持")
	}
	if j.Input.Kind == "mix" { // never the relay
		if p.Mix == nil {
			return "", fmt.Errorf("AI混剪尚未配置")
		}
		return p.Mix.Generate(ctx, j)
	}
	if ark, err := p.ArkVideo.Route(ctx, j); err != nil {
		return "", ErrPending
	} else if ark {
		return p.ArkVideo.Generate(ctx, j)
	}
	if ark, err := p.ArkImage.Route(ctx, j); err != nil {
		return "", ErrPending
	} else if ark {
		return p.ArkImage.Generate(ctx, j)
	}
	if direct, err := p.Chat.route(ctx, j); err != nil {
		return "", ErrPending
	} else if direct {
		return p.Chat.Generate(ctx, j)
	}
	return p.AI.Generate(ctx, j)
}
