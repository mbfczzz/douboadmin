package api

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func frameVideo(t *testing.T, a *Server, id, owner string, more map[string]any) {
	t.Helper()
	data := map[string]any{"key": "uploads/" + owner + "/" + id + ".mp4", "type": "video/mp4", "size": 1, "duration": 3.0}
	for k, v := range more {
		data[k] = v
	}
	if _, err := a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: owner, Data: core.Data(data)}, 0); err != nil {
		t.Fatal(err)
	}
}

func frameOf(a *Server, token, id string, at float64, save bool) *httptest.ResponseRecorder {
	return call(a, "POST", "/api/assets/"+id+"/frame", token, "", map[string]any{"at": at, "save": save})
}

func TestVideoFrameRefusesWhatIsNotTheUsersVideo(t *testing.T) {
	a, one, two := setup(t)
	frameVideo(t, a, "v", "user-a", nil)
	frameVideo(t, a, "pic", "user-a", map[string]any{"type": "image/png"})
	frameVideo(t, a, "bad", "user-a", map[string]any{"secCheck": "risky"})
	frameVideo(t, a, "unread", "user-a", map[string]any{"duration": 0}) // its length is not known: still no moment past any video's
	for _, c := range []struct {
		token, id string
		at        float64
		code      int
	}{{two, "v", 1, 404}, {one, "none", 1, 404}, {one, "pic", 1, 404}, {one, "bad", 1, 400}, {one, "v", -1, 400}, {one, "v", 3, 400}, {one, "unread", 1e300, 400}, {one, "unread", maxFrameAt + 1, 400}, {"", "v", 1, 401}} {
		if w := frameOf(a, c.token, c.id, c.at, true); w.Code != c.code {
			t.Fatal(c, w.Code, w.Body.String())
		}
	}
	a.stillLimit.max = 1
	frameOf(a, one, "v", 1, false)
	if w := frameOf(a, one, "v", 1, false); w.Code != 429 {
		t.Fatal(w.Code)
	}
}

// A file whose sound outlasts its pictures still gives its last picture.
func TestVideoFrameIsKeptAtFullSizeUpToTheLastPicture(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	a, one, _ := setup(t)
	a.MixTools = mixrender.Tools{FFmpeg: ffmpeg}
	full := filepath.Join(a.Config.MediaDir, "uploads/user-a/v.mp4")
	_ = os.MkdirAll(filepath.Dir(full), 0o755)
	if out, err := exec.Command(ffmpeg, "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=1080x1920:rate=10:duration=2.8",
		"-f", "lavfi", "-i", "sine=duration=3", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", full).CombinedOutput(); err != nil {
		t.Skip("cannot make a fixture video: ", string(out))
	}
	frameVideo(t, a, "v", "user-a", nil)
	for _, at := range []float64{0, 1.5, 2.9} {
		w := frameOf(a, one, "v", at, true)
		var row core.Record
		var asset media.Asset
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &row) != nil || json.Unmarshal(row.Data, &asset) != nil {
			t.Fatal(at, w.Code, w.Body.String())
		}
		if row.Owner != "user-a" || asset.Type != "image/jpeg" || asset.Width != 1080 || asset.Height != 1920 {
			t.Fatal(at, row.Owner, asset)
		}
		if _, err := os.Stat(filepath.Join(a.Config.MediaDir, asset.Key)); err != nil {
			t.Fatal(err)
		}
	}
	// The end shows what is there last, not an earlier key frame.
	end, _ := a.MixTools.Still(t.Context(), full, filepath.Join(t.TempDir(), "a.jpg"), 2.7, true)
	src := media.Asset{Key: "uploads/user-a/v.mp4", Duration: 3}
	if got, err := a.readFrame(t.Context(), "user-a", src, 2.9, true); err != nil || !bytes.Equal(got, end) {
		t.Fatal("not the last picture", err)
	}
	w := frameOf(a, one, "v", 1, false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "data:image/jpeg;base64,") {
		t.Fatal(w.Code)
	}
}

// frameStore takes snapshots itself.
type frameStore struct {
	linkedObjects
	asked []int
}

func (o *frameStore) FrameURL(_ context.Context, _ string, ms int, full bool) (string, error) {
	o.asked = append(o.asked, ms)
	if !full {
		return o.link + "/none", nil
	}
	return o.link + "/still", nil
}

func TestVideoFrameComesFromTheStoreExceptAtTheEnd(t *testing.T) {
	a, one, _ := setup(t)
	var picture bytes.Buffer
	_ = jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 64, 96)), nil)
	fetched := 0
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/still":
			_, _ = w.Write(picture.Bytes())
		case "/none":
			w.WriteHeader(400)
		default:
			fetched++
			w.WriteHeader(404)
		}
	}))
	defer oss.Close()
	objects := &frameStore{linkedObjects: linkedObjects{link: oss.URL, put: map[string][]byte{}}}
	a.Objects = objects
	frameVideo(t, a, "v", "user-a", nil)
	if w := frameOf(a, one, "v", 1.2, true); w.Code != 201 || len(objects.put) != 1 || objects.asked[0] != 1200 {
		t.Fatal(w.Code, w.Body.String(), objects.asked)
	}
	if w := frameOf(a, one, "v", 1, false); w.Code != 422 || strings.Contains(w.Body.String(), oss.URL) {
		t.Fatal(w.Code, w.Body.String())
	}
	asked := len(objects.asked)
	a.MixTools = mixrender.Tools{FFmpeg: "ffmpeg"}
	if w := frameOf(a, one, "v", 2.9, true); w.Code != 422 || fetched != 1 || len(objects.asked) != asked {
		t.Fatal("the store's last key frame was taken for the end", w.Code, fetched, objects.asked)
	}
}

// fullStore takes snapshots, and keeps nothing.
type fullStore struct{ frameStore }

func (o *fullStore) Put(context.Context, string, io.Reader, string) error {
	return errors.New("no space left")
}

// A picture that was read but could not be kept says so, as a failure to try
// again; cutting with FFmpeg has its own, smaller allowance a minute.
func TestVideoFrameSaysWhenItCannotBeKeptOrCutSoOften(t *testing.T) {
	a, one, _ := setup(t)
	var picture bytes.Buffer
	_ = jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 64, 96)), nil)
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(picture.Bytes()) }))
	defer oss.Close()
	a.Objects = &fullStore{frameStore{linkedObjects: linkedObjects{link: oss.URL, put: map[string][]byte{}}}}
	frameVideo(t, a, "v", "user-a", nil)
	if w := frameOf(a, one, "v", 1, true); w.Code != 503 || !strings.Contains(w.Body.String(), "截图保存失败，请稍后重试") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := frameOf(a, one, "v", 1, false); w.Code != 200 { // looking at it needs nothing kept
		t.Fatal(w.Code, w.Body.String())
	}
	rows, err := a.Store.List(t.Context(), "assets", "user-a")
	if err != nil || len(rows) != 1 {
		t.Fatal("a picture that was not kept is listed", len(rows), err)
	}

	cut, user, _ := setup(t)
	cut.MixTools = mixrender.Tools{FFmpeg: filepath.Join(t.TempDir(), "no-ffmpeg-here")}
	cut.frameLimit.max = 1
	frameVideo(t, cut, "v", "user-a", nil)
	if w := frameOf(cut, user, "v", 1, false); w.Code != 422 || !strings.Contains(w.Body.String(), "这一秒的画面没读到") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := frameOf(cut, user, "v", 1, false); w.Code != 429 || !strings.Contains(w.Body.String(), "截帧太频繁，请稍后再试") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// onceStore refuses to write a key twice, as the object store does.
type onceStore struct{ frameStore }

func (o *onceStore) Put(ctx context.Context, key string, r io.Reader, typ string) error {
	if _, there := o.put[key]; there {
		return errors.New("oss: service returned error: StatusCode=409, ErrorCode=FileAlreadyExists")
	}
	return o.frameStore.Put(ctx, key, r, typ)
}

// A picture written to the store whose record was then not written (the
// request ended there) is not in the way of the next try: it is the same
// file, and it is kept.
func TestAPictureWrittenBeforeItsRecordIsKeptOnTheNextTry(t *testing.T) {
	a, _, _ := setup(t)
	objects := &onceStore{frameStore{linkedObjects: linkedObjects{link: "https://cdn.test", put: map[string][]byte{}}}}
	a.Objects = objects
	objects.put["uploads/user-a/tail-1.jpg"] = []byte("jpeg") // written by a try that got no further
	still, err := a.saveAssetAs(t.Context(), "tail-1", "user-a", strings.NewReader("jpeg"), "尾帧.jpg", "image/jpeg", 4, nil)
	if err != nil || still.ID != "tail-1" || still.Owner != "user-a" {
		t.Fatal(still, err)
	}
	if _, err := a.Store.Get(t.Context(), "assets", "tail-1"); err != nil {
		t.Fatal("its record:", err)
	}
}
