package job

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/starudream/go-lib/core/v2/slog"
	"github.com/starudream/go-lib/resty/v2"

	"github.com/starudream/miyoushe-task/api/common"
	"github.com/starudream/miyoushe-task/api/miyoushe"
	"github.com/starudream/miyoushe-task/config"
)

var SignGameIdByBiz = map[string]string{
	common.GameBizBH3CN: common.GameIdBH3,
	common.GameBizYSCN:  common.GameIdYS,
	common.GameBizBH2CN: common.GameIdBH2,
	common.GameBizWDCN:  common.GameIdWD,
	common.GameBizSRCN:  common.GameIdSR,
	common.GameBizZZZCN: common.GameIdZZZ,
	common.GameBizHYGCN: common.GameIdHYG,
}

type SignGameRecord struct {
	GameId    string
	GameName  string
	RoleName  string
	RoleUid   string
	HasSigned bool
	IsRisky   bool
	IsSuccess bool
	Retried   bool
	Verify    int
	Award     string
}

type SignGameRecords []SignGameRecord

func (rs SignGameRecords) Name() string {
	return "米游社游戏签到"
}

func (rs SignGameRecords) Success() string {
	vs := []string{rs.Name() + "完成"}
	for i := 0; i < len(rs); i++ {
		if rs[i].HasSigned || rs[i].IsSuccess {
			line := fmt.Sprintf("在游戏【%s】角色【%s】获得 %s（%d）", rs[i].GameName, rs[i].RoleName, rs[i].Award, rs[i].Verify)
			if rs[i].Retried {
				line += "，补跑确认"
			}
			vs = append(vs, line)
		}
	}
	return strings.Join(vs, "\n")
}

func SignGame(account config.Account) (_ SignGameRecords, err error) {
	account, err = RefreshSTokenAuto(account)
	if err != nil {
		return nil, err
	}
	account, err = RefreshCToken(account)
	if err != nil {
		return nil, err
	}
	roles, err := miyoushe.ListGameRole("", account)
	if err != nil {
		return nil, fmt.Errorf("list game role error: %w", err)
	}
	if roles == nil {
		return nil, errors.New("角色列表接口未返回数据")
	}

	var planetErr error
	if (len(account.SignGameIds) == 0 || slices.Contains(account.SignGameIds, common.GameIdHYG)) &&
		!slices.ContainsFunc(roles.List, func(role *miyoushe.GameRole) bool {
			return role != nil && role.GameBiz == common.GameBizHYGCN
		}) {
		planet, err := miyoushe.ListGameRole(common.GameBizHYGCN, account)
		if err != nil {
			planetErr = fmt.Errorf("查询星布谷地角色: %w", err)
		} else if planet != nil {
			for _, role := range planet.List {
				if role != nil && role.GameBiz == common.GameBizHYGCN {
					roles.List = append(roles.List, role)
				}
			}
		}
	}
	records, err := SignGameRoles(roles.List, account)
	return records, errors.Join(planetErr, err)
}

func SignGameRoles(roles []*miyoushe.GameRole, account config.Account) (SignGameRecords, error) {
	records := make(SignGameRecords, len(roles))
	failures := make([]error, len(roles))
	var retry []int
	for i, role := range roles {
		record, err := SignGameRole(role, account)
		slog.Info("sign game record: %+v", record)
		records[i], failures[i] = record, err
		if !record.IsRisky && !record.HasSigned && !record.IsSuccess && isTransientSignError(err) {
			retry = append(retry, i)
		}
	}
	// SignGameRole 在提交之前总会先检查今日签到状态。
	for _, i := range retry {
		slog.Info("补跑游戏【%s】角色【%s】", records[i].GameName, records[i].RoleName)
		record, err := SignGameRole(roles[i], account)
		record.Retried = true
		slog.Info("sign game record: %+v", record)
		records[i], failures[i] = record, err
	}
	var resultErrs []error
	for i, err := range failures {
		if err != nil {
			resultErrs = append(resultErrs, fmt.Errorf("游戏【%s】角色【%s】: %w", records[i].GameName, records[i].RoleName, err))
		}
	}
	slices.SortFunc(records, func(a, b SignGameRecord) int {
		return cmp.Or(cmp.Compare(len(a.GameId), len(b.GameId)), cmp.Compare(a.GameId, b.GameId), cmp.Compare(a.RoleUid, b.RoleUid))
	})
	return records, errors.Join(resultErrs...)
}

func isTransientSignError(err error) bool {
	response, ok := resty.AsRespErr(err)
	if !ok || response.Response == nil {
		return false
	}
	status := response.StatusCode()
	return status == 0 || status == http.StatusRequestTimeout || status >= 500 && status < 600
}

func SignGameRole(role *miyoushe.GameRole, account config.Account) (record SignGameRecord, err error) {
	if role == nil {
		return
	}
	record.RoleName = role.Nickname
	record.RoleUid = role.GameUid

	gameId := SignGameIdByBiz[role.GameBiz]
	if gameId == "" {
		slog.Warn("game biz %s not supported", role.GameBiz)
		return
	}

	if len(account.SignGameIds) > 0 && !slices.Contains(account.SignGameIds, gameId) {
		slog.Warn("game id %s not in sign game ids", gameId)
		return
	}

	game := miyoushe.AllGamesById[gameId]

	record.GameId = gameId
	record.GameName = game.Name

	gameName := strings.Split(role.GameBiz, "_")[0]

	home, err := miyoushe.GetHome(gameId, account)
	if err != nil {
		err = fmt.Errorf("get home error: %w", err)
		return
	}

	actId := home.GetSignActId()
	if actId == "" {
		err = errors.New("未找到游戏签到活动入口")
		return
	}

	today, err := miyoushe.GetSignGame(gameName, actId, role.Region, role.GameUid, account)
	if err != nil {
		err = fmt.Errorf("get sign game error: %w", err)
		return
	}
	if today == nil {
		err = errors.New("签到状态接口未返回数据")
		return
	}

	var (
		verification *common.Verification
		signGameData *miyoushe.SignGameData
	)

	if today.IsSign {
		record.HasSigned = true
		goto award
	}

sign:

	signGameData, err = miyoushe.SignGame(gameName, actId, role.Region, role.GameUid, account, verification)
	if err != nil {
		if common.IsRetCode(err, common.RetCodeGameHasSigned) {
			record.HasSigned = true
		} else {
			err = fmt.Errorf("sign game error: %w", err)
			return
		}
	} else if signGameData == nil {
		err = errors.New("签到接口未返回结果")
		return
	} else if signGameData.IsRisky() {
		record.IsRisky = true
		if record.Verify >= VerifyRetry {
			err = errors.New("需手动完成米游社人机验证")
			return
		}
		if signGameData.Gt == "" || signGameData.Challenge == "" {
			err = fmt.Errorf("sign game is risky, but gt or challenge is empty")
			return
		}
		record.Verify++
		verification, err = DM(signGameData.Gt, signGameData.Challenge)
		if err != nil {
			slog.Error("dm error: %v", err)
			if record.Verify >= VerifyRetry {
				return
			}
			slog.Info("retry sign, count: %d", record.Verify)
		}
		goto sign
	} else {
		record.IsSuccess = true
	}

award:

	award, err := miyoushe.ListSignGameAward(gameName, actId, role.Region, role.GameUid, account)
	if err != nil {
		err = fmt.Errorf("list sign game award error: %w", err)
		return
	}
	record.Award = award.Today().ShortString()
	return
}
