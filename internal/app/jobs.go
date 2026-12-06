// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"time"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// RunJobs runs the background jobs until ctx ends.
func (a *App) RunJobs(ctx context.Context) {
	go a.every(ctx, time.Hour, "auto-close", a.autoClose)
	go a.every(ctx, time.Hour, "session cleanup", a.cleanSessions)
	go a.dispatcher.Run(ctx, 2*time.Second)
	<-ctx.Done()
}

// every runs job now and then once per interval.
func (a *App) every(ctx context.Context, interval time.Duration, name string, job func(context.Context) error) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		if err := job(ctx); err != nil && ctx.Err() == nil {
			a.log.Error("background job failed", "job", name, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (a *App) autoClose(ctx context.Context) error {
	n, err := a.svc.AutoClose(ctx, time.Duration(a.cfg.AutoCloseDays)*24*time.Hour)
	if n > 0 {
		a.log.Info("auto-closed resolved tickets", "count", n)
	}
	return err
}

func (a *App) cleanSessions(ctx context.Context) error {
	return a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		if err := tx.DeleteExpiredSessions(ctx); err != nil {
			return err
		}
		return tx.DeleteExpiredOAuth(ctx)
	})
}
