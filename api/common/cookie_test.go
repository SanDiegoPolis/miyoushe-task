package common

import (
	"maps"
	"testing"

	"github.com/starudream/miyoushe-task/config"
)

func TestCTokenCookies(t *testing.T) {
	for _, test := range []struct {
		name  string
		token string
		want  map[string]string
	}{
		{
			name:  "legacy",
			token: "legacy_fixture",
			want:  map[string]string{"account_id": "12345", "cookie_token": "legacy_fixture"},
		},
		{
			name:  "passport v2",
			token: "v2_cookie_fixture",
			want: map[string]string{
				"account_id": "12345", "cookie_token": "v2_cookie_fixture",
				"account_id_v2": "12345", "account_mid_v2": "sample-mid", "cookie_token_v2": "v2_cookie_fixture",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := map[string]string{}
			for _, cookie := range CToken(config.Account{Uid: "12345", Mid: "sample-mid", CToken: test.token}) {
				got[cookie.Name] = cookie.Value
			}
			if !maps.Equal(got, test.want) {
				t.Fatalf("cookies = %v, want %v", got, test.want)
			}
		})
	}
}
