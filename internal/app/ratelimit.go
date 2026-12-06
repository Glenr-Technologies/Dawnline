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
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/glenr-technologies/dawnline/internal/auth"
)

// limiter rate-limits each caller: per user, per AI agent token, and per
// IP address for callers who have not signed in.
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    rate.Limit
	burst   int
}

type bucket struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

func newLimiter(perSecond float64, burst int) *limiter {
	return &limiter{buckets: map[string]*bucket{}, rate: rate.Limit(perSecond), burst: burst}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		// Forget idle callers now and then so the map stays small.
		if len(l.buckets) > 10000 {
			for k, old := range l.buckets {
				if time.Since(old.lastSeen) > 10*time.Minute {
					delete(l.buckets, k)
				}
			}
		}
		b = &bucket{lim: rate.NewLimiter(l.rate, l.burst)}
		l.buckets[key] = b
	}
	b.lastSeen = time.Now()
	return b.lim.Allow()
}

// rateLimit rejects callers who go over their limit with 429.
func (a *App) rateLimit(l *limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		key := "ip:" + clientIP(r, a.cfg.TrustedProxies)
		if p, ok := auth.PrincipalFrom(r.Context()); ok {
			switch {
			case p.UserID != 0:
				key = "user:" + strconv.FormatInt(p.UserID, 10)
			case p.ServiceAccountID != 0:
				key = "agent:" + strconv.FormatInt(p.ServiceAccountID, 10)
			}
		}
		if !l.allow(key) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "Too many requests. Slow down and try again.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
