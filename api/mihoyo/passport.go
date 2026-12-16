package mihoyo

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/starudream/go-lib/resty/v2"

	"github.com/starudream/miyoushe-task/api/common"
	"github.com/starudream/miyoushe-task/config"
)

const (
	passportExchangePath = "/account/ma-cn-session/app/exchange"
	passportDSSalt       = "JwYDpKvLj6MrMqqYU6jTKF17KNO2PXoS"
	passportAppVersion   = "2.119.0"
	passportSDKVersion   = "2.44.0"
	passportSTokenType   = 1
	passportCTokenType   = 4
)

type passportSourceToken struct {
	Token     string `json:"token"`
	TokenType int    `json:"token_type"`
}

type passportExchangeRequest struct {
	DstTokenType int                 `json:"dst_token_type"`
	SrcToken     passportSourceToken `json:"src_token"`
	Mid          string              `json:"mid"`
}

type passportExchangeResponse struct {
	UID      json.RawMessage `json:"uid"`
	Token    *TokenInfo      `json:"token"`
	UserInfo struct {
		Aid json.RawMessage `json:"aid"`
		Mid json.RawMessage `json:"mid"`
	} `json:"user_info"`
}

func passportDS(body []byte, timestamp int64, nonce string) string {
	payload := fmt.Sprintf("salt=%s&t=%d&r=%s&b=%s&q=", passportDSSalt, timestamp, nonce, body)
	return fmt.Sprintf("%d,%s,%x", timestamp, nonce, md5.Sum([]byte(payload)))
}

func exchangePassportCToken(account config.Account) (*GetCTokenBySTokenData, error) {
	body, err := json.Marshal(passportExchangeRequest{
		DstTokenType: passportCTokenType,
		SrcToken:     passportSourceToken{Token: account.SToken, TokenType: passportSTokenType},
		Mid:          account.Mid,
	})
	if err != nil {
		return nil, fmt.Errorf("encode Passport V2 request: %w", err)
	}
	var nonce [3]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("generate Passport V2 nonce: %w", err)
	}
	lifecycle, err := uuid.NewRandom()
	if err != nil {
		return nil, fmt.Errorf("generate Passport V2 lifecycle ID: %w", err)
	}
	device := account.Device.Headers()
	req := resty.R().SetDebug(false).SetHeaders(map[string]string{
		"Accept":                "application/json",
		"Content-Type":          "application/json",
		"User-Agent":            "okhttp/4.9.3",
		"x-rpc-app_id":          common.AppIdMiyoushe,
		"x-rpc-app_version":     passportAppVersion,
		"x-rpc-client_type":     "2",
		"x-rpc-game_biz":        "bbs_cn",
		"x-rpc-sys_version":     "12",
		"x-rpc-sdk_version":     passportSDKVersion,
		"x-rpc-account_version": passportSDKVersion,
		"x-rpc-lifecycle_id":    lifecycle.String(),
		"x-rpc-device_id":       device["x-rpc-device_id"],
		"x-rpc-device_name":     device["x-rpc-device_name"],
		"x-rpc-device_model":    device["x-rpc-device_model"],
	}).SetBody(body)
	data, err := common.ExecWithDS[*passportExchangeResponse](
		req, "POST", AddrPassport+passportExchangePath, passportDS(body, time.Now().Unix(), hex.EncodeToString(nonce[:])),
	)
	if err != nil {
		return nil, fmt.Errorf("Passport V2 CookieToken exchange: %w", err)
	}
	if data == nil || data.Token == nil || !strings.HasPrefix(data.Token.Token, "v2_") {
		return nil, errors.New("Passport V2 exchange did not return a V2 CookieToken")
	}

	uid, err := passportIdentifier(data.UserInfo.Aid)
	if err != nil {
		return nil, err
	}
	if uid == "" {
		uid, err = passportIdentifier(data.UID)
		if err != nil {
			return nil, err
		}
	}
	mid, err := passportIdentifier(data.UserInfo.Mid)
	if err != nil {
		return nil, err
	}
	if (uid != "" && account.Uid != "" && uid != account.Uid) || (mid != "" && mid != account.Mid) {
		return nil, errors.New("Passport V2 exchange returned a different account")
	}
	if uid == "" {
		uid = account.Uid
	}
	if uid == "" {
		return nil, errors.New("Passport V2 exchange could not identify the account")
	}
	return &GetCTokenBySTokenData{Uid: uid, CookieToken: data.Token.Token}, nil
}

func passportIdentifier(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, nil
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		return number.String(), nil
	}
	return "", errors.New("Passport V2 exchange returned an invalid account identifier")
}
