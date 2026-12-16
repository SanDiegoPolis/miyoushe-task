package common

import (
	"net/http"
	"strings"

	"github.com/starudream/miyoushe-task/config"
)

// SToken generate base stoken auth cookies
func SToken(account config.Account) []*http.Cookie {
	return []*http.Cookie{
		{Name: "mid", Value: account.Mid},
		{Name: "stoken", Value: account.SToken},
	}
}

// CToken sends the legacy cookie names and the Passport V2 aliases when applicable.
func CToken(account config.Account) []*http.Cookie {
	cookies := []*http.Cookie{
		{Name: "account_id", Value: account.Uid},
		{Name: "cookie_token", Value: account.CToken},
	}
	if strings.HasPrefix(account.CToken, "v2_") {
		cookies = append(cookies,
			&http.Cookie{Name: "account_id_v2", Value: account.Uid},
			&http.Cookie{Name: "account_mid_v2", Value: account.Mid},
			&http.Cookie{Name: "cookie_token_v2", Value: account.CToken},
		)
	}
	return cookies
}
