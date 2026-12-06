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

package events_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glenr-technologies/dawnline/internal/events"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

func TestSignAndVerify(t *testing.T) {
	now := time.Unix(1700000000, 0)
	body := []byte(`{"a":1}`)
	sig := events.Sign("whsec_c2VjcmV0", "evt_1", now, body)
	if !events.Verify("whsec_c2VjcmV0", "evt_1", "1700000000", sig, body, now) {
		t.Fatal("valid signature rejected")
	}
	if events.Verify("whsec_other", "evt_1", "1700000000", sig, body, now) {
		t.Error("wrong secret accepted")
	}
	if events.Verify("whsec_c2VjcmV0", "evt_1", "1700000000", sig, []byte(`{"a":2}`), now) {
		t.Error("tampered body accepted")
	}
	if events.Verify("whsec_c2VjcmV0", "evt_1", "1700000000", sig, body, now.Add(10*time.Minute)) {
		t.Error("stale timestamp accepted")
	}
}

func TestToCloudEvent(t *testing.T) {
	e := store.Event{ID: 7, Type: "ticket.created", Data: map[string]any{"ticket_ref": "ACME-3"}, CreatedAt: time.Now()}
	ce := events.ToCloudEvent(e, "https://support.example.com")
	if ce.SpecVersion != "1.0" || ce.ID != "7" || ce.Subject != "ACME-3" || ce.Source != "https://support.example.com" {
		t.Errorf("cloud event = %+v", ce)
	}
	links := ce.Data["links"].(map[string]string)
	if links["ticket"] != "https://support.example.com/api/v1/tickets/ACME-3" {
		t.Errorf("links = %v", links)
	}
	if _, ok := e.Data["links"]; ok {
		t.Error("ToCloudEvent changed the stored event")
	}
}

// setup makes a store with one Acme ticket event and a webhook to url.
// It returns a function that lists the deliveries.
func setup(t *testing.T, url string) (*store.Store, *events.Dispatcher, func() []store.Delivery) {
	st, seed := testdb.Seeded(t)
	svc := service.New(st)
	ctx := context.Background()
	if _, err := svc.CreateWebhook(ctx, seed.Ada, service.WebhookInput{URL: url, EventTypes: []string{"ticket.created"}}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTicket(ctx, seed.Alice, service.TicketInput{
		Title: "t", Description: "d", Type: "incident", Priority: "P1", Source: "api",
	}); err != nil {
		t.Fatal(err)
	}
	d := &events.Dispatcher{Store: st, BaseURL: "https://support.example.com",
		Client: http.DefaultClient, Log: slog.New(slog.DiscardHandler)}
	list := func() []store.Delivery {
		t.Helper()
		out, err := svc.ListDeliveries(ctx, seed.Ada, "")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	return st, d, list
}

func TestDispatcherDeliversSignedEvents(t *testing.T) {
	var secretSeen atomic.Bool
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var ce events.CloudEvent
		if json.Unmarshal(body, &ce) != nil || ce.Type != "ticket.created" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		secretSeen.Store(r.Header.Get("Webhook-Signature") != "" && r.Header.Get("Webhook-Id") == "evt_"+ce.ID)
	}))
	defer receiver.Close()

	_, d, deliveries := setup(t, receiver.URL)
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := deliveries()
	if len(got) != 1 || got[0].Status != "delivered" || !secretSeen.Load() {
		t.Fatalf("deliveries = %+v, signed = %v", got, secretSeen.Load())
	}
	// Running again sends nothing new.
	if err := d.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := deliveries(); got[0].Attempts != 1 {
		t.Errorf("attempts = %d after second run", got[0].Attempts)
	}
}

func TestDispatcherRetriesThenGivesUp(t *testing.T) {
	var calls atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer receiver.Close()

	st, d, deliveries := setup(t, receiver.URL)
	ctx := context.Background()
	if err := d.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	got := deliveries()[0]
	if got.Status != "pending" || got.Attempts != 1 || got.LastStatus == nil || *got.LastStatus != 502 {
		t.Fatalf("after first failure: %+v", got)
	}
	if !got.NextAttempt.After(time.Now()) {
		t.Error("retry is not scheduled in the future")
	}

	// Jump past the 24-hour window and make the retry due now.
	// The next failure is the last.
	d.Now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	st.Tx(ctx, store.System(), func(tx *store.Tx) error {
		return tx.RecordAttempt(ctx, got.ID, "pending", 502, "", time.Now().Add(-time.Second))
	})
	if err := d.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := deliveries()[0]; got.Status != "dead" {
		t.Fatalf("after 24h: status %s", got.Status)
	}
	if calls.Load() != 2 {
		t.Errorf("receiver called %d times, want 2", calls.Load())
	}
}
