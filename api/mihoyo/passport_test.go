package mihoyo

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/starudream/go-lib/resty/v2"

	"github.com/starudream/miyoushe-task/config"
)

const passportTestBody = `{"dst_token_type":4,"src_token":{"token":"v2_test","token_type":1},"mid":"12345"}`

func TestPassportDS(t *testing.T) {
	want := "1700000000,abc123,8e2ff53160f53098857a2a1aefd39372"
	if got := passportDS([]byte(passportTestBody), 1700000000, "abc123"); got != want {
		t.Fatalf("Passport DS = %q, want %q", got, want)
	}
}

type passportTestTransport func(*http.Request) (*http.Response, error)

func (f passportTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestPassportTokenExchange(t *testing.T) {
	client := resty.C().GetClient()
	originalTransport := client.Transport
	t.Cleanup(func() { client.Transport = originalTransport })

	for _, test := range []struct {
		name     string
		response string
		wantErr  string
	}{
		{name: "accept numeric account identifiers", response: `{"retcode":0,"data":{"token":{"token":"v2_cookie_fixture"},"user_info":{"aid":67890,"mid":12345}}}`},
		{name: "reject a different account", response: `{"retcode":0,"data":{"token":{"token":"v2_cookie_fixture"},"user_info":{"aid":"98765","mid":"12345"}}}`, wantErr: "different account"},
		{name: "reject a missing token", response: `{"retcode":0,"data":{"user_info":{"aid":"67890","mid":"12345"}}}`, wantErr: "did not return a V2 CookieToken"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			client.Transport = passportTestTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if req.Method != http.MethodPost || req.URL.String() != AddrPassport+passportExchangePath {
					t.Fatalf("unexpected exchange request: %s %s", req.Method, req.URL)
				}
				body, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatal(err)
				}
				if string(body) != passportTestBody {
					t.Fatalf("exchange body = %q, want %q", body, passportTestBody)
				}
				ds := req.Header.Get("DS")
				parts := strings.Split(ds, ",")
				if len(parts) != 3 {
					t.Fatalf("invalid Passport DS = %q", ds)
				}
				timestamp, err := strconv.ParseInt(parts[0], 10, 64)
				if err != nil || ds != passportDS(body, timestamp, parts[1]) {
					t.Fatalf("request signature does not match its body: %q", ds)
				}
				if req.Header.Get("x-rpc-app_version") != passportAppVersion {
					t.Fatalf("unexpected Passport app version: %q", req.Header.Get("x-rpc-app_version"))
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(test.response)),
				}, nil
			})

			result, err := GetCTokenBySToken(config.Account{Uid: "67890", Mid: "12345", SToken: "v2_test"})
			if requests != 1 {
				t.Fatalf("exchange requests = %d, want 1", requests)
			}
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("exchange error = %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil || result == nil || result.Uid != "67890" || result.CookieToken != "v2_cookie_fixture" {
				t.Fatalf("unexpected exchange result %+v, error %v", result, err)
			}
		})
	}
}
