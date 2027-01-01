/*
Copyright (C) 2019 Tom Peters

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/onsi/gomega"
	"github.com/sqmgr/sqmgr-api/pkg/model"
	"github.com/synacor/argon2id"
	"golang.org/x/time/rate"
)

func TestNewRateLimiter(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := NewRateLimiter(rate.Limit(10), 5)

	g.Expect(rl).ShouldNot(gomega.BeNil())
	g.Expect(rl.rate).Should(gomega.Equal(rate.Limit(10)))
	g.Expect(rl.burst).Should(gomega.Equal(5))
	g.Expect(rl.visitors).ShouldNot(gomega.BeNil())
}

func TestGetVisitor_NewVisitor(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(10),
		burst:    5,
	}

	limiter := rl.getVisitor("192.168.1.1")

	g.Expect(limiter).ShouldNot(gomega.BeNil())
	g.Expect(rl.visitors).Should(gomega.HaveLen(1))
	g.Expect(rl.visitors["192.168.1.1"]).ShouldNot(gomega.BeNil())
}

func TestGetVisitor_ExistingVisitor(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(10),
		burst:    5,
	}

	// First call creates visitor
	limiter1 := rl.getVisitor("192.168.1.1")
	// Second call should return the same limiter
	limiter2 := rl.getVisitor("192.168.1.1")

	g.Expect(limiter1).Should(gomega.BeIdenticalTo(limiter2))
	g.Expect(rl.visitors).Should(gomega.HaveLen(1))
}

func TestGetVisitor_MultipleVisitors(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(10),
		burst:    5,
	}

	rl.getVisitor("192.168.1.1")
	rl.getVisitor("192.168.1.2")
	rl.getVisitor("10.0.0.1")

	g.Expect(rl.visitors).Should(gomega.HaveLen(3))
}

func TestGetIP_WithPort(t *testing.T) {
	g := gomega.NewWithT(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	ip := getIP(req)

	g.Expect(ip).Should(gomega.Equal("192.168.1.1"))
}

func TestGetIP_WithoutPort(t *testing.T) {
	g := gomega.NewWithT(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1"

	ip := getIP(req)

	g.Expect(ip).Should(gomega.Equal("192.168.1.1"))
}

func TestGetIP_IPv6WithPort(t *testing.T) {
	g := gomega.NewWithT(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "[::1]:12345"

	ip := getIP(req)

	g.Expect(ip).Should(gomega.Equal("::1"))
}

func TestGetIP_IPv6WithoutPort(t *testing.T) {
	g := gomega.NewWithT(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "::1"

	ip := getIP(req)

	g.Expect(ip).Should(gomega.Equal("::1"))
}

func TestLimit_AllowsRequestsUnderLimit(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(10),
		burst:    5,
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()

	rl.Limit(handler).ServeHTTP(rec, req)

	g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK))
}

func TestLimit_BlocksRequestsOverLimit(t *testing.T) {
	g := gomega.NewWithT(t)

	// Create a rate limiter with very low limits
	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(0.001), // Very low rate
		burst:    1,                 // Only 1 request allowed initially
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// First request should succeed
	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.RemoteAddr = "192.168.1.1:12345"
	rec1 := httptest.NewRecorder()
	rl.Limit(handler).ServeHTTP(rec1, req1)
	g.Expect(rec1.Code).Should(gomega.Equal(http.StatusOK))

	// Second request should be rate limited
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "192.168.1.1:12345"
	rec2 := httptest.NewRecorder()
	rl.Limit(handler).ServeHTTP(rec2, req2)
	g.Expect(rec2.Code).Should(gomega.Equal(http.StatusTooManyRequests))
}

func TestLimit_DifferentIPsHaveSeparateLimits(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(0.001),
		burst:    1,
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// First IP - first request
	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.RemoteAddr = "192.168.1.1:12345"
	rec1 := httptest.NewRecorder()
	rl.Limit(handler).ServeHTTP(rec1, req1)
	g.Expect(rec1.Code).Should(gomega.Equal(http.StatusOK))

	// First IP - second request (should be blocked)
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "192.168.1.1:12345"
	rec2 := httptest.NewRecorder()
	rl.Limit(handler).ServeHTTP(rec2, req2)
	g.Expect(rec2.Code).Should(gomega.Equal(http.StatusTooManyRequests))

	// Second IP - first request (should succeed)
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "192.168.1.2:12345"
	rec3 := httptest.NewRecorder()
	rl.Limit(handler).ServeHTTP(rec3, req3)
	g.Expect(rec3.Code).Should(gomega.Equal(http.StatusOK))
}

func TestRecordFailure_EventuallyLimits(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(0.001), // Very low replenishment
		burst:    3,
	}

	ip := "10.0.0.1"

	// Should not be limited initially
	g.Expect(rl.IsLimited(ip)).Should(gomega.BeFalse())

	// Record 3 failures (burst is 3)
	rl.RecordFailure(ip)
	rl.RecordFailure(ip)
	rl.RecordFailure(ip)

	// Now should be limited
	g.Expect(rl.IsLimited(ip)).Should(gomega.BeTrue())
}

func TestIsLimited_UnknownIP(t *testing.T) {
	g := gomega.NewWithT(t)

	rl := &RateLimiter{
		visitors: make(map[string]*visitor),
		rate:     rate.Limit(10),
		burst:    5,
	}

	// Unknown IP should not be limited
	g.Expect(rl.IsLimited("unknown-ip")).Should(gomega.BeFalse())
}

func TestAttempt_LimitsFailuresOnly(t *testing.T) {
	g := gomega.NewWithT(t)
	rl := NewRateLimiter(rate.Limit(0.001), 2)
	pass, fail := func() bool { return true }, func() bool { return false }

	for i := 0; i < 20; i++ {
		passed, limited := rl.Attempt("10.0.0.1", pass)
		g.Expect(passed).Should(gomega.BeTrue())
		g.Expect(limited).Should(gomega.BeFalse())
	}

	for i := 0; i < 2; i++ {
		passed, limited := rl.Attempt("10.0.0.1", fail)
		g.Expect(passed).Should(gomega.BeFalse())
		g.Expect(limited).Should(gomega.BeFalse())
	}

	// Even the right password has to wait now, or guessing could go on
	passed, limited := rl.Attempt("10.0.0.1", pass)
	g.Expect(passed).Should(gomega.BeFalse())
	g.Expect(limited).Should(gomega.BeTrue())

	passed, limited = rl.Attempt("10.0.0.2", pass)
	g.Expect(passed).Should(gomega.BeTrue())
	g.Expect(limited).Should(gomega.BeFalse())
}

func TestAttempt_LimitsGuessesMadeAtOnce(t *testing.T) {
	g := gomega.NewWithT(t)
	rl := NewRateLimiter(rate.Limit(0.001), 3)

	var checks atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rl.Attempt("10.0.0.1", func() bool {
				checks.Add(1)
				time.Sleep(time.Millisecond)
				return false
			})
		}()
	}
	wg.Wait()

	g.Expect(checks.Load()).Should(gomega.Equal(int32(3)))
}

func TestPreflightRequestsAreNotLimited(t *testing.T) {
	g := gomega.NewWithT(t)
	s, _ := newOAuthTestServer(t)
	s.rateLimiter.rate, s.rateLimiter.burst = rate.Limit(0.001), 1

	send := func(method string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/pool/configuration", nil)
		req.Header.Set("Origin", "https://sqmgr.com")
		if method == http.MethodOptions {
			req.Header.Set("Access-Control-Request-Method", http.MethodGet)
			req.Header.Set("Access-Control-Request-Headers", "authorization")
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}

	for i := 0; i < 5; i++ {
		rec := send(http.MethodOptions)
		g.Expect(rec.Code).Should(gomega.Equal(http.StatusNoContent))
		g.Expect(rec.Header().Get("Access-Control-Allow-Origin")).Should(gomega.Equal("https://sqmgr.com"))
		g.Expect(rec.Header().Get("Access-Control-Max-Age")).Should(gomega.Equal("7200"))
	}

	g.Expect(send(http.MethodGet).Code).Should(gomega.Equal(http.StatusOK))

	// The web app can only read the error with the CORS header
	rec := send(http.MethodGet)
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusTooManyRequests))
	g.Expect(rec.Header().Get("Access-Control-Allow-Origin")).Should(gomega.Equal("https://sqmgr.com"))
}

func TestPreviewsHaveTheirOwnLimit(t *testing.T) {
	g := gomega.NewWithT(t)
	s, mock := newOAuthTestServer(t)
	s.previewRateLimiter.rate, s.previewRateLimiter.burst = rate.Limit(0.001), 1
	mock.ExpectQuery("SELECT .+ FROM pools").WillReturnRows(sqlmock.NewRows(testPoolColumns))

	get := func(path string) int {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code
	}

	g.Expect(get("/pool/abc/preview")).Should(gomega.Equal(http.StatusNotFound))
	g.Expect(get("/pool/abc/preview.png")).Should(gomega.Equal(http.StatusTooManyRequests))
	g.Expect(get("/pool/configuration")).Should(gomega.Equal(http.StatusOK))
}

func TestPoolPasswordsAreLimited(t *testing.T) {
	hash, err := argon2id.DefaultHashPassword("right password")
	if err != nil {
		t.Fatal(err)
	}

	expectPool := func(mock sqlmock.Sqlmock) {
		now := time.Now()
		mock.ExpectQuery("SELECT .+ FROM pools WHERE token = \\$1").
			WillReturnRows(sqlmock.NewRows(testPoolColumns).
				AddRow(1, "abc", 100, "Test Pool", "std100", "standard", hash, true, false, nil, now, now, 3, false, nil, []byte("{}"), []byte("{}")))
	}

	for name, test := range map[string]struct {
		wrong   int
		request func(password string) *http.Request
	}{
		"join": {
			wrong: http.StatusBadRequest,
			request: func(password string) *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/pool/abc/member", strings.NewReader(`{"password":"`+password+`"}`))
				req.Header.Set("Content-Type", "application/json")
				return req
			},
		},
		"public squares": {
			wrong: http.StatusUnauthorized,
			request: func(password string) *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/pool/abc/squares/public", nil)
				req.SetBasicAuth("", password)
				return req
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s, mock, m := setupTestServerForJoinPool(t)
			s.passwordRateLimiter = NewRateLimiter(rate.Limit(0.001), 2)
			s.Router.Path("/pool/{token}/squares/public").Methods(http.MethodGet).Handler(s.getPoolTokenSquaresPublicEndpoint())

			send := func(password string) *httptest.ResponseRecorder {
				expectPool(mock)
				req := test.request(password)
				rec := httptest.NewRecorder()
				s.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), ctxUserKey, &model.User{Model: m, ID: 200, Store: model.UserStoreAuth0})))
				return rec
			}

			g.Expect(send("wrong 1").Code).Should(gomega.Equal(test.wrong))
			g.Expect(send("wrong 2").Code).Should(gomega.Equal(test.wrong))

			rec := send("right password")
			g.Expect(rec.Code).Should(gomega.Equal(http.StatusTooManyRequests))
			g.Expect(rec.Body.String()).Should(gomega.ContainSubstring("too many wrong passwords"))
			g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
		})
	}
}
