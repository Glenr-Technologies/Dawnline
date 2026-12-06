// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package service_test

import (
	"errors"
	"testing"
	"time"

	"github.com/glenr-technologies/dawnline/internal/service"
)

func TestAnnouncementsReachTheRightOrgs(t *testing.T) {
	svc, seed := newService(t)
	soon := time.Now().Add(time.Hour)
	publish := func(title string, orgs []int64, banner *time.Time) {
		t.Helper()
		_, err := svc.PublishAnnouncement(ctx, seed.Sam, service.AnnouncementInput{
			Title: title, Body: "Details.", Kind: "maintenance", OrgIDs: orgs, BannerUntil: banner,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	publish("Everyone", nil, nil)
	publish("Acme only", []int64{seed.Acme}, &soon)

	alice, _ := svc.ListAnnouncements(ctx, seed.Alice)
	gary, _ := svc.ListAnnouncements(ctx, seed.Gary)
	sam, _ := svc.ListAnnouncements(ctx, seed.Sam)
	if len(alice) != 2 || len(gary) != 1 || gary[0].Title != "Everyone" || len(sam) != 2 {
		t.Errorf("alice %d, gary %d, sam %d", len(alice), len(gary), len(sam))
	}

	aliceBanners, _ := svc.Banners(ctx, seed.Alice)
	garyBanners, _ := svc.Banners(ctx, seed.Gary)
	if len(aliceBanners) != 1 || len(garyBanners) != 0 {
		t.Errorf("banners: alice %d, gary %d", len(aliceBanners), len(garyBanners))
	}
}

func TestOnlyAgentsPublish(t *testing.T) {
	svc, seed := newService(t)
	in := service.AnnouncementInput{Title: "x", Body: "y", Kind: "info"}
	if _, err := svc.PublishAnnouncement(ctx, seed.Alice, in); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer publish err = %v", err)
	}
	in.Kind = "party"
	var inv *service.InvalidError
	if _, err := svc.PublishAnnouncement(ctx, seed.Sam, in); !errors.As(err, &inv) {
		t.Errorf("bad kind err = %v", err)
	}
}
