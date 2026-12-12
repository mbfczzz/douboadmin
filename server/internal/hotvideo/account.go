package hotvideo

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

// Account is a Douyin account as the Agent's 账号拆解 analyses it: its
// profile and its latest works (TikHub; the server never opens the link).
type Account struct {
	Nickname, Signature, Verify string
	Followers, Following        *int64
	Likes, Works                *int64
	Videos                      []Video
}

var userPath = regexp.MustCompile(`/user/([A-Za-z0-9_\-.]{10,})`)

// Account reads the account a pasted link points to: its profile page
// (/user/…, or a short link to it) or any of its works (that work's author).
func (c *Client) Account(ctx context.Context, text string) (Account, error) {
	sec, err := c.secUserID(ctx, text)
	if err != nil {
		return Account{}, err
	}
	root, err := c.request(ctx, "GET", "/api/v1/douyin/web/handler_user_profile?sec_user_id="+url.QueryEscape(sec), nil)
	if err != nil {
		return Account{}, err
	}
	data := unwrap(root)
	user := object(data["user"])
	if user == nil {
		user = data
	}
	a := Account{Nickname: str(user["nickname"]), Signature: str(user["signature"]),
		Verify:    strings.TrimSpace(str(user["custom_verify"]) + " " + str(user["enterprise_verify_reason"])),
		Followers: integer(user["follower_count"]), Following: integer(user["following_count"]),
		Likes: integer(user["total_favorited"]), Works: integer(user["aweme_count"])}
	if a.Nickname == "" {
		return Account{}, UserError("没有读取到这个账号，请确认链接是抖音账号主页或它的作品")
	}
	// The latest works (up to 20); none read still leaves the profile.
	if posts, err := c.request(ctx, "GET", "/api/v1/douyin/app/v3/fetch_user_post_videos?sec_user_id="+url.QueryEscape(sec)+"&max_cursor=0&count=20", nil); err == nil {
		list, _ := unwrap(posts)["aweme_list"].([]any)
		for _, item := range list {
			if v := video(object(item)); v.ID != "" {
				a.Videos = append(a.Videos, v)
			}
		}
	}
	return a, nil
}

// secUserID: the account's id from a profile link (in it, or behind a short
// link) or from a work (its author).
func (c *Client) secUserID(ctx context.Context, text string) (string, error) {
	link := linkPattern.FindString(text)
	u, e := url.Parse(link)
	if link == "" || e != nil || u.User != nil || !douyinHosts[strings.ToLower(u.Hostname())] {
		return "", UserError("请粘贴抖音账号主页的分享链接，或这个账号任一作品的链接")
	}
	if m := userPath.FindStringSubmatch(u.Path); m != nil {
		return m[1], nil
	}
	if id, short, err := ParseLink(link); err == nil && id != "" {
		return c.author(ctx, "/api/v1/douyin/app/v3/fetch_one_video?aweme_id="+url.QueryEscape(id))
	} else if short != "" {
		// A short link: a profile's (TikHub resolves it), else a work's.
		if root, err := c.request(ctx, "GET", "/api/v1/douyin/web/get_sec_user_id?url="+url.QueryEscape(short), nil); err == nil {
			if sec := str(root["data"]); sec != "" {
				return sec, nil
			}
		}
		return c.author(ctx, "/api/v1/douyin/app/v3/fetch_one_video_by_share_url?share_url="+url.QueryEscape(short))
	}
	return "", UserError("请粘贴抖音账号主页的分享链接，或这个账号任一作品的链接")
}

// author is the sec_uid of the work a request reads.
func (c *Client) author(ctx context.Context, path string) (string, error) {
	root, err := c.request(ctx, "GET", path, nil)
	if err != nil {
		return "", err
	}
	data := unwrap(root)
	item := object(data["aweme_detail"])
	if item == nil {
		item = data
	}
	if sec := str(object(item["author"])["sec_uid"]); sec != "" {
		return sec, nil
	}
	return "", UserError("没有读取到这个作品的作者，请改贴账号主页的分享链接")
}
