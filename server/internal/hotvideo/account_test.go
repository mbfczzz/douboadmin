package hotvideo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The account a link points to: a profile page (its id in the link), one of
// its works (that work's author) or a short link (resolved by TikHub); then
// its profile and latest works.
func TestAccountFromAProfileOrAWork(t *testing.T) {
	asked := []string{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch r.URL.Path {
		case "/api/v1/douyin/web/handler_user_profile":
			if r.URL.Query().Get("sec_user_id") != "MS4wSEC_ABCDEFG" {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(`{"code":200,"data":{"user":{"nickname":"小店老板","signature":"每天一道家常菜","follower_count":12345,"total_favorited":678900,"following_count":12,"aweme_count":88,"custom_verify":"美食博主"}}}`))
		case "/api/v1/douyin/app/v3/fetch_user_post_videos":
			_, _ = w.Write([]byte(`{"code":200,"data":{"aweme_list":[{"aweme_id":"7301","desc":"番茄炒蛋的秘诀","create_time":1765000000,"video":{"duration":23000},"statistics":{"digg_count":5200,"comment_count":88}}]}}`))
		case "/api/v1/douyin/app/v3/fetch_one_video":
			_, _ = w.Write([]byte(`{"code":200,"data":{"aweme_detail":{"aweme_id":"7301","author":{"sec_uid":"MS4wSEC_ABCDEFG"}}}}`))
		case "/api/v1/douyin/web/get_sec_user_id":
			_, _ = w.Write([]byte(`{"code":200,"data":"MS4wSEC_ABCDEFG"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer fake.Close()
	c := &Client{BaseURL: fake.URL, Key: "k"}
	for _, link := range []string{
		"https://www.douyin.com/user/MS4wSEC_ABCDEFG?from=share",
		"看看 https://www.douyin.com/video/7301 这个",
		"https://v.douyin.com/iAbCdEf/ 复制此链接，打开Dou音搜索",
	} {
		acc, err := c.Account(context.Background(), link)
		if err != nil || acc.Nickname != "小店老板" || *acc.Followers != 12345 || len(acc.Videos) != 1 || acc.Videos[0].Duration != 23 || acc.Verify != "美食博主" {
			t.Fatal(link, err, acc)
		}
	}
	if _, err := c.Account(context.Background(), "https://example.com/user/x"); err == nil || !strings.Contains(err.Error(), "抖音账号主页") {
		t.Fatal("not Douyin:", err)
	}
	if strings.Join(asked, ",") == "" {
		t.Fatal("nothing asked")
	}
}
