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

// Package mail sends email notifications. It reads the events outbox
// like any consumer and sends each message to one person, so no email
// ever shows one org's addresses to another.
package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/glenr-technologies/dawnline/internal/store"
)

const consumer = "mail"

// A message that keeps failing is dropped after this many runs.
const maxTries = 3

// Notifier turns events into emails.
type Notifier struct {
	Store   *store.Store
	Sender  Sender
	BaseURL string
	Brand   string
	// SupportEmail, if set, is named in every footer, since replies to
	// these messages are not read.
	SupportEmail string

	tries map[int64]int
}

// Run sends notifications until ctx ends.
func (n *Notifier) Run(ctx context.Context, every time.Duration, log *slog.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := n.RunOnce(ctx); err != nil && ctx.Err() == nil {
			log.Error("mail", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunOnce sends the notifications for events since the last run.
func (n *Notifier) RunOnce(ctx context.Context) error {
	if n.tries == nil {
		n.tries = map[int64]int{}
	}
	var cursor int64
	var list []store.Event
	err := n.Store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		if cursor, err = tx.Cursor(ctx, consumer); err != nil {
			return err
		}
		list, err = tx.EventsAfter(ctx, cursor, 50)
		return err
	})
	if err != nil {
		return err
	}
	for _, e := range list {
		msgs, err := n.messages(ctx, e)
		for _, m := range msgs {
			if err != nil {
				break
			}
			err = n.Sender.Send(ctx, m)
		}
		if err != nil {
			n.tries[e.ID]++
			if n.tries[e.ID] < maxTries {
				return fmt.Errorf("event %d: %w", e.ID, err)
			}
			slog.Error("mail: giving up on event", "event", e.ID, "err", err)
		}
		delete(n.tries, e.ID)
		err = n.Store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			return tx.SetCursor(ctx, consumer, e.ID)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// messages decides who hears about an event:
//   - a public reply from support goes to the requester
//   - resolved and closed go to the requester
//   - a new AI draft goes to the assignee
//   - an announcement with email on goes to the members of its orgs
//
// Internal notes and drafts never go to a customer.
func (n *Notifier) messages(ctx context.Context, e store.Event) ([]Message, error) {
	id := func(k string) int64 { f, _ := e.Data[k].(float64); return int64(f) }
	var out []Message
	err := n.Store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		switch e.Type {
		case "comment.created":
			c, err := tx.GetComment(ctx, id("comment_id"))
			if err != nil || c.Kind != "public" || !c.AuthorStaff {
				return ignoreMissing(err)
			}
			return n.toRequester(ctx, tx, id("ticket_id"), &out, func(t store.Ticket) Message {
				body := fmt.Sprintf("%s replied to your ticket:\n\n%s\n", c.AuthorName, c.Body)
				if c.ReviewedBy != "" {
					body += fmt.Sprintf("\nPrepared with AI assistance, reviewed by %s.\n", c.ReviewedBy)
				}
				return Message{Subject: "New reply", Body: body}
			})
		case "ticket.status_changed":
			status, _ := e.Data["status"].(string)
			if status != "resolved" && status != "closed" {
				return nil
			}
			return n.toRequester(ctx, tx, id("ticket_id"), &out, func(t store.Ticket) Message {
				return Message{Subject: "Ticket " + status, Body: fmt.Sprintf("Your ticket is now %s.\n", status)}
			})
		case "draft.proposed":
			r, err := tx.TicketAssignee(ctx, id("ticket_id"))
			if err != nil {
				return ignoreMissing(err) // unassigned: it waits on the Drafts page
			}
			t, err := tx.GetTicket(ctx, id("ticket_id"))
			if err != nil {
				return ignoreMissing(err)
			}
			out = append(out, n.ticketMessage(t, r, Message{
				Subject: "AI draft to review",
				Body:    "An AI agent drafted a reply. It reaches the customer only after you approve it.\n",
			}))
		case "announcement.published":
			a, err := tx.GetAnnouncement(ctx, id("announcement_id"))
			if err != nil || !a.Email {
				return ignoreMissing(err)
			}
			list, err := tx.AnnouncementRecipients(ctx, a.ID)
			if err != nil {
				return err
			}
			for _, r := range list {
				out = append(out, Message{
					To:      r,
					Subject: fmt.Sprintf("[%s] %s", n.Brand, a.Title),
					Body:    fmt.Sprintf("%s\n\n%s\n\n%s/announcements#a%d\n%s", a.Title, a.Body, n.BaseURL, a.ID, n.footer()),
				})
			}
		}
		return nil
	})
	return out, err
}

// footer ends every message.
func (n *Notifier) footer() string {
	f := "\n--\n" + n.Brand + "\nThis is an automatic message. Replies to it are not read."
	if n.SupportEmail != "" {
		f += "\nNeed help? Email " + n.SupportEmail + "."
	}
	return f
}

// toRequester adds a message for the ticket's requester, if they are
// still in the ticket's org.
func (n *Notifier) toRequester(ctx context.Context, tx *store.Tx, ticketID int64, out *[]Message, build func(store.Ticket) Message) error {
	r, err := tx.TicketRequester(ctx, ticketID)
	if err != nil {
		return ignoreMissing(err)
	}
	t, err := tx.GetTicket(ctx, ticketID)
	if err != nil {
		return ignoreMissing(err)
	}
	*out = append(*out, n.ticketMessage(t, r, build(t)))
	return nil
}

// ticketMessage adds the ticket reference, title and link.
func (n *Notifier) ticketMessage(t store.Ticket, to store.Recipient, m Message) Message {
	ref := t.Ref
	m.To = to
	m.Subject = fmt.Sprintf("[%s] %s: %s", ref, m.Subject, t.Title)
	m.Body = strings.TrimRight(m.Body, "\n") + fmt.Sprintf("\n\nView the ticket: %s/tickets/%s\n%s", n.BaseURL, ref, n.footer())
	return m
}

// ignoreMissing treats a deleted ticket, comment or person as nothing to send.
func ignoreMissing(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}
