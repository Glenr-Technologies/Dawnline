// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

package app

import (
	"context"
	"net/http"
	"time"

	"github.com/glenr-technologies/dawnline/internal/knowledge"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// RunJobs runs the background jobs until ctx ends.
func (a *App) RunJobs(ctx context.Context) {
	go a.every(ctx, time.Hour, "auto-close", a.autoClose)
	go a.every(ctx, time.Hour, "session cleanup", a.cleanSessions)
	go a.dispatcher.Run(ctx, 2*time.Second)
	go a.knowledgeJob(ctx)
	if a.assistant != nil {
		go a.assistant.Run(ctx, 10*time.Second)
	}
	if a.mailer != nil {
		go a.mailer.Run(ctx, 5*time.Second, a.log)
	}
	<-ctx.Done()
}

// RefreshKnowledge asks the knowledge job to fetch every source now.
func (a *App) RefreshKnowledge() {
	select {
	case a.refresh <- struct{}{}:
	default: // a refresh is already queued
	}
}

// knowledgeJob fetches the knowledge sources on start, on schedule, and
// when an admin asks.
func (a *App) knowledgeJob(ctx context.Context) {
	f := &knowledge.Fetcher{Client: &http.Client{Timeout: 30 * time.Second}}
	tick := time.NewTicker(a.cfg.KnowledgeRefresh)
	defer tick.Stop()
	for {
		if err := a.svc.RefreshKnowledge(ctx, f.Fetch); err != nil && ctx.Err() == nil {
			a.log.Error("background job failed", "job", "knowledge refresh", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-a.refresh:
		}
	}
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
