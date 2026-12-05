package media

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"io"
	"testing"
)

type inputObjects struct{}

func (inputObjects) Put(context.Context, string, io.Reader, string) error { return nil }
func (inputObjects) URL(_ context.Context, key string) (string, error) {
	return "https://cdn/" + key, nil
}
func (inputObjects) InputURL(_ context.Context, key string) (string, error) {
	return "https://oss/" + key, nil
}
func (inputObjects) InputImageURL(_ context.Context, key string) (string, error) {
	return "https://oss/" + key + "?resized", nil
}

// A chat model gets pictures resized (a request of phone originals passes
// DeepSeek's 64 MiB); videos, and every reference of a generation, as stored.
func TestChatModelsGetResizedPictures(t *testing.T) {
	s := store.NewMemory()
	ctx := context.Background()
	for id, a := range map[string]Asset{"pic": {Type: "image/jpeg", Size: 16 << 20}, "clip": {Type: "video/mp4", Size: 30 << 20}, "huge": {Type: "image/jpeg", Size: 21 << 20}} {
		a.Key = "uploads/u/" + id
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(a)}, 0)
	}
	m := &Service{Store: s, Objects: inputObjects{}}
	j := core.Job{UserID: "u", Input: core.JobInput{Assets: []string{"pic", "clip"}}}
	chat, err := m.ChatInputs(ctx, j)
	if err != nil || len(chat) != 2 || chat[0].URL != "https://oss/uploads/u/pic?resized" || chat[1].URL != "https://oss/uploads/u/clip" || chat[0].Type != "image" {
		t.Fatal(chat, err)
	}
	made, err := m.Inputs(ctx, j)
	if err != nil || made[0].URL != "https://oss/uploads/u/pic" || made[1].URL != "https://oss/uploads/u/clip" {
		t.Fatal("a generation's pictures changed", made, err)
	}
	// OSS resizes originals up to 20 MB: a larger one goes as it is.
	if big, err := m.ChatInputs(ctx, core.Job{UserID: "u", Input: core.JobInput{Assets: []string{"huge"}}}); err != nil || big[0].URL != "https://oss/uploads/u/huge" {
		t.Fatal(big, err)
	}
	if _, err := (&Service{Store: s}).ChatInputs(ctx, j); err == nil || err.Error() != "参考素材需要配置 OSS 公网存储后才能提交给模型" {
		t.Fatal("the missing-storage message", err)
	}
}
