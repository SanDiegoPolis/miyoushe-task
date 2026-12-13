package job

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/starudream/go-lib/resty/v2"

	"github.com/starudream/miyoushe-task/api/common"
	"github.com/starudream/miyoushe-task/api/miyoushe"
	"github.com/starudream/miyoushe-task/config"
)

type signTestTransport func(*http.Request) (*http.Response, error)

func (f signTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGameRetryAfterFirstPass(t *testing.T) {
	client := resty.C().GetClient()
	original := client.Transport
	t.Cleanup(func() { client.Transport = original })

	var calls []string
	signed := map[string]bool{"bh3": true}
	count := map[string]int{}
	client.Transport = signTestTransport(func(r *http.Request) (*http.Response, error) {
		game := r.Header.Get("x-rpc-signgame")
		respond := func(status int, body string) (*http.Response, error) {
			return &http.Response{
				StatusCode: status,
				Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}
		switch r.URL.Path {
		case "/apihub/api/home/new":
			link := "https://act.mihoyo.com/sign?act_id=activity"
			if r.URL.Query().Get("gids") == common.GameIdHYG {
				link = "https://act.mihoyo.com/planet/community/signin/index.html?bbs_auth_required=true#/pages/index?act_id=planet&biz=planet"
			}
			return respond(200, fmt.Sprintf(`{"retcode":0,"data":{"navigator":[{"name":"签到","app_path":%q}]}}`, link))
		case "/event/luna/info":
			calls = append(calls, game+":info")
			if game == "hkrpg" {
				return respond(200, `{"retcode":-100,"message":"login expired"}`)
			}
			if game == "hyg" && r.URL.Query().Get("act_id") != "planet" {
				t.Error("星布谷地签到活动没有从片段中读出")
			}
			return respond(200, fmt.Sprintf(`{"retcode":0,"data":{"is_sign":%t}}`, signed[game]))
		case "/event/luna/sign":
			calls = append(calls, game+":sign")
			count[game]++
			if game == "hk4e" && count[game] == 1 {
				signed[game] = true
				return nil, context.DeadlineExceeded
			}
			if game == "zzz" && count[game] == 1 {
				return respond(503, `{"retcode":-1,"message":"try again later"}`)
			}
			signed[game] = true
			return respond(200, `{"retcode":0,"data":{"is_risk":false}}`)
		case "/event/luna/award":
			today := time.Now().Format(time.DateOnly)
			return respond(200, fmt.Sprintf(`{"retcode":0,"data":{"total":1,"list":[{"name":"奖励","cnt":1,"created_at":%q}]}}`, today))
		default:
			return nil, fmt.Errorf("unexpected path: %s", r.URL.Path)
		}
	})
	businesses := []string{common.GameBizYSCN, common.GameBizSRCN, common.GameBizZZZCN, common.GameBizBH3CN, common.GameBizHYGCN}
	var roles []*miyoushe.GameRole
	for _, biz := range businesses {
		roles = append(roles, &miyoushe.GameRole{GameBiz: biz, GameUid: "123456789", Region: "test", Nickname: biz})
	}
	results, err := SignGameRoles(roles, config.Account{})
	if err == nil || !common.IsRetCode(err, -100) || len(results) != len(roles) {
		t.Fatalf("剩余错误或角色结果异常: %v, %+v", err, results)
	}
	want := []string{
		"hk4e:info", "hk4e:sign", "hkrpg:info", "zzz:info", "zzz:sign", "bh3:info", "hyg:info", "hyg:sign",
		"hk4e:info", "zzz:info", "zzz:sign",
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("请求顺序 = %v，期望 %v", calls, want)
	}
	if !strings.Contains(results.Success(), "星布谷地") || !strings.Contains(results.Success(), "补跑确认") {
		t.Fatalf("结果缺少成功或补跑记录: %s", results.Success())
	}
}
