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

// Package events turns outbox rows into CloudEvents and delivers them to
// webhooks. Deliveries are signed the Standard Webhooks way: an HMAC-SHA256
// over the message ID, the timestamp and the body.
package events

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// CloudEvent is a CloudEvents 1.0 event in JSON form.
type CloudEvent struct {
	SpecVersion     string         `json:"specversion"`
	ID              string         `json:"id"`
	Source          string         `json:"source"`
	Type            string         `json:"type"`
	Subject         string         `json:"subject,omitempty"`
	Time            time.Time      `json:"time"`
	DataContentType string         `json:"datacontenttype"`
	Data            map[string]any `json:"data"`
}

// ToCloudEvent wraps an outbox event. baseURL is the portal's address; it
// is the event source and the root of the links agents follow.
func ToCloudEvent(e store.Event, baseURL string) CloudEvent {
	data := make(map[string]any, len(e.Data)+1)
	for k, v := range e.Data {
		data[k] = v
	}
	ref, _ := e.Data["ticket_ref"].(string)
	if ref != "" {
		data["links"] = map[string]string{
			"ticket": baseURL + "/api/v1/tickets/" + ref,
			"web":    baseURL + "/tickets/" + ref,
		}
	}
	return CloudEvent{
		SpecVersion:     "1.0",
		ID:              strconv.FormatInt(e.ID, 10),
		Source:          baseURL,
		Type:            e.Type,
		Subject:         ref,
		Time:            e.CreatedAt.UTC(),
		DataContentType: "application/json",
		Data:            data,
	}
}

// Sign returns the webhook-signature header value for a delivery.
// secret is "whsec_" followed by the key.
func Sign(secret, msgID string, ts time.Time, body []byte) string {
	mac := hmac.New(sha256.New, []byte(strings.TrimPrefix(secret, "whsec_")))
	fmt.Fprintf(mac, "%s.%d.", msgID, ts.Unix())
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Verify checks a signature header, for receivers written in Go and for tests.
// It rejects timestamps more than five minutes away from now.
func Verify(secret, msgID, timestamp, signature string, body []byte, now time.Time) bool {
	unix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	ts := time.Unix(unix, 0)
	if now.Sub(ts).Abs() > 5*time.Minute {
		return false
	}
	want := Sign(secret, msgID, ts, body)
	for _, sig := range strings.Fields(signature) {
		if hmac.Equal([]byte(sig), []byte(want)) {
			return true
		}
	}
	return false
}

// Retry policy: back off exponentially, give up after a day.
const (
	firstRetry = 30 * time.Second
	maxBackoff = time.Hour
	giveUp     = 24 * time.Hour
)

// backoff is the wait before the next attempt, after n failed ones.
func backoff(n int) time.Duration {
	d := firstRetry
	for i := 1; i < n && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

// Dispatcher fans events out to webhooks and delivers them.
type Dispatcher struct {
	Store   *store.Store
	BaseURL string
	Client  *http.Client
	Log     *slog.Logger
	Now     func() time.Time // for tests; defaults to time.Now
}

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Run works until ctx ends, checking for work every interval.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		if err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			d.Log.Error("event dispatch failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// RunOnce fans out new events and sends every delivery that is due.
func (d *Dispatcher) RunOnce(ctx context.Context) error {
	for {
		var n int
		err := d.Store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			var err error
			n, err = tx.FanOut(ctx, 100)
			return err
		})
		if err != nil {
			return err
		}
		if n < 100 {
			break
		}
	}
	for {
		err := d.Store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			del, err := tx.NextDueDelivery(ctx)
			if err != nil {
				return err
			}
			status, code, errText, next := d.attempt(ctx, del)
			return tx.RecordAttempt(ctx, del.ID, status, code, errText, next)
		})
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// attempt sends one delivery and decides what happens next.
func (d *Dispatcher) attempt(ctx context.Context, del store.Delivery) (status string, code int, errText string, next time.Time) {
	code, err := d.send(ctx, del)
	now := d.now()
	if err == nil {
		return "delivered", code, "", now
	}
	next = now.Add(backoff(del.Attempts + 1))
	if next.Sub(del.CreatedAt) > giveUp {
		return "dead", code, err.Error(), now
	}
	return "pending", code, err.Error(), next
}

func (d *Dispatcher) send(ctx context.Context, del store.Delivery) (int, error) {
	body, err := json.Marshal(ToCloudEvent(del.Event, d.BaseURL))
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", del.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	msgID := "evt_" + strconv.FormatInt(del.Event.ID, 10)
	now := d.now()
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("Webhook-Id", msgID)
	req.Header.Set("Webhook-Timestamp", strconv.FormatInt(now.Unix(), 10))
	req.Header.Set("Webhook-Signature", Sign(del.Secret, msgID, now, body))
	req.Header.Set("User-Agent", "dawnline-webhooks/1")

	res, err := d.Client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res.StatusCode, fmt.Errorf("receiver answered %s", res.Status)
	}
	return res.StatusCode, nil
}
