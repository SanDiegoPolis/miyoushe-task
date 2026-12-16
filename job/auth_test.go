package job

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/starudream/go-lib/resty/v2"

	"github.com/starudream/miyoushe-task/api/common"
	"github.com/starudream/miyoushe-task/config"
)

func TestRefreshCTokenFallback(t *testing.T) {
	client := resty.C().GetClient()
	originalTransport := client.Transport
	t.Cleanup(func() { client.Transport = originalTransport })

	for _, test := range []struct {
		name      string
		retcode   int
		ctoken    string
		wantError bool
		wantHint  string
	}{
		{name: "reuse stored token on -464", retcode: -464, ctoken: "stored-fixture"},
		{name: "report missing token on -464", retcode: -464, wantError: true, wantHint: "重新登录"},
		{name: "propagate other failures", retcode: -100, ctoken: "stored-fixture", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client.Transport = signTestTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != "/auth/api/getCookieAccountInfoBySToken" {
					t.Fatalf("unexpected CToken refresh request: %s %s", r.Method, r.URL.Path)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"retcode":%d,"message":"fixture"}`, test.retcode))),
				}, nil
			})
			input := config.Account{Uid: "test-account", CToken: test.ctoken}
			account, err := RefreshCToken(input)
			if account.CToken != input.CToken || account.Uid != input.Uid {
				t.Fatal("failed refresh changed saved account data")
			}
			if !test.wantError {
				if err != nil {
					t.Fatalf("expected stored token fallback, got %v", err)
				}
				return
			}
			if !common.IsRetCode(err, test.retcode) || (test.wantHint != "" && !strings.Contains(err.Error(), test.wantHint)) {
				t.Fatalf("expected error code %d and hint %q, got %v", test.retcode, test.wantHint, err)
			}
		})
	}
}
