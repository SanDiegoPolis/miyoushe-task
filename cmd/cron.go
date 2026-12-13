package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
	_ "time/tzdata"

	"github.com/starudream/go-lib/cobra/v2"
	"github.com/starudream/go-lib/core/v2/slog"
	"github.com/starudream/go-lib/cron/v2"
	"github.com/starudream/go-lib/ntfy/v2"
	"github.com/starudream/go-lib/service/v2"

	"github.com/starudream/miyoushe-task/config"
	"github.com/starudream/miyoushe-task/job"
)

var cronCmd = cobra.NewCommand(func(c *cobra.Command) {
	c.Use = "cron"
	c.Short = "Run as cron job"
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return service.New("miyoushe-task", nil).Run()
	}
})

func init() {
	rootCmd.AddCommand(cronCmd)
}

func cronRun() error {
	cfg := config.C().Cron
	if cfg.RandomDelay < 0 {
		return errors.New("cron.random_delay 必须为非负时长")
	}
	err := cron.AddJob(cfg.Spec, "miyoushe-cron", func() {
		if cfg.RandomDelay > 0 {
			delay := time.Duration(rand.Int64N(int64(cfg.RandomDelay)))
			slog.Info("本轮签到将在 %s 后开始", delay.Truncate(time.Second))
			time.Sleep(delay)
		}
		cronJob()
	})
	if err != nil {
		return fmt.Errorf("add cron job error: %w", err)
	}
	if cfg.Startup {
		cronJob()
	}
	cron.Run()
	return nil
}

func cronJob() {
	for i := 0; i < len(config.C().Accounts); i++ {
		cronForumAccount(config.C().Accounts[i])
		cronGameAccount(config.C().Accounts[i])
	}
}

func cronForumAccount(account config.Account) (msg string) {
	record, err := job.SignForum(account)
	if err != nil {
		msg = fmt.Sprintf("%s: %v", record.Name(), err)
		slog.Error(msg)
	} else {
		msg = account.Phone + " " + record.Success()
		slog.Info(msg)
	}
	err = ntfy.Notify(context.Background(), msg)
	if err != nil && !errors.Is(err, ntfy.ErrNoConfig) {
		slog.Error("cron notify error: %v", err)
	}
	return
}

func cronGameAccount(account config.Account) (msg string) {
	records, err := job.SignGame(account)
	if err != nil {
		msg = fmt.Sprintf("%s: %v", records.Name(), err)
		if len(records) > 0 {
			msg = fmt.Sprintf("%s %s\n%v", account.Phone, records.Success(), err)
		}
		slog.Error(msg)
	} else {
		msg = account.Phone + " " + records.Success()
		slog.Info(msg)
	}
	err = ntfy.Notify(context.Background(), msg)
	if err != nil && !errors.Is(err, ntfy.ErrNoConfig) {
		slog.Error("cron notify error: %v", err)
	}
	return
}
