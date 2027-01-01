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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"github.com/onsi/gomega"
	"github.com/sqmgr/sqmgr-api/pkg/model"
	"github.com/sqmgr/sqmgr-api/pkg/smjwt"
)

func expectPricingPool(mock sqlmock.Sqlmock) {
	now := time.Now()
	mock.ExpectQuery("SELECT .+ FROM pools WHERE token = \\$1").
		WithArgs("test-token").
		WillReturnRows(sqlmock.NewRows(testPoolColumns).
			AddRow(1, "test-token", int64(100), "Office Pool", "std100", "standard", "hash", true, false, nil, now, now, 0, false, int64(500), []byte(`{"q1": 2500}`), []byte(`{"7": {"final": 900}}`)))
}

func TestPostPoolTokenEndpoint_Pricing(t *testing.T) {
	const before = `{"7":{"final":900}}`
	tests := map[string]struct {
		body     string
		grids    []int64       // the pool's games, when they're needed
		wantArgs []interface{} // the saved price, payouts and game payouts, or nil when nothing is saved
		want     string
	}{
		"sets both": {
			body:     `{"action":"pricing","squarePrice":1000,"payouts":{"final":50000}}`,
			wantArgs: []interface{}{int64(1000), `{"final":50000}`, before},
			want:     `"squarePrice":1000,"payouts":{"final":50000},"gamePayouts":{"7":{"final":900}}`,
		},
		"clears both": {
			body:     `{"action":"pricing","squarePrice":0,"payouts":{}}`,
			wantArgs: []interface{}{nil, `{}`, before},
			want:     `"squarePrice":0,"payouts":{}`,
		},
		"sets a game": {
			body:     `{"action":"pricing","payouts":{"final":100},"gamePayouts":{"8":{"final":70000,"q1":0}}}`,
			grids:    []int64{7, 8},
			wantArgs: []interface{}{nil, `{"final":100}`, `{"8":{"final":70000}}`},
			want:     `"gamePayouts":{"8":{"final":70000}}`,
		},
		"clears the games": {
			body:     `{"action":"pricing","payouts":{},"gamePayouts":{}}`,
			grids:    []int64{7, 8},
			wantArgs: []interface{}{nil, `{}`, `{}`},
			want:     `"gamePayouts":{}`,
		},
		"another pool's game": {
			body:  `{"action":"pricing","gamePayouts":{"8":{},"9":{"final":5}}}`,
			grids: []int64{7, 8},
			want:  "isn't in the pool",
		},
		"invalid game payout": {
			body:  `{"action":"pricing","gamePayouts":{"8":{"final":-5}}}`,
			grids: []int64{7, 8},
			want:  model.ErrInvalidPoolAmount.Error(),
		},
		"negative price": {body: `{"action":"pricing","squarePrice":-5}`, want: model.ErrInvalidPoolAmount.Error()},
		"unknown period": {body: `{"action":"pricing","payouts":{"q9":5}}`, want: "invalid payout period"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s, mock := setupTestServerWithMock(t)
			s.Router.Path("/pool/{token}").Methods(http.MethodPost).Handler(s.postPoolTokenEndpoint())

			expectPricingPool(mock)
			pool, err := s.model.PoolByToken(context.Background(), "test-token")
			g.Expect(err).Should(gomega.Succeed())
			g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(500)))
			g.Expect(pool.Payouts()).Should(gomega.Equal(model.Payouts{model.NumberSetTypeQ1: 2500}))

			if tt.grids != nil {
				rows := sqlmock.NewRows(gridColumns())
				for i, id := range tt.grids {
					rows.AddRow(id, int64(1), i, nil, nil, nil, nil, nil, nil, false, "active", time.Now(), time.Now(), false, nil, nil)
				}
				mock.ExpectQuery("SELECT .+ FROM grids").WillReturnRows(rows)
			}

			wantCode := http.StatusBadRequest
			if tt.wantArgs != nil {
				wantCode = http.StatusOK
				anything := sqlmock.AnyArg()
				mock.ExpectExec("UPDATE pools").
					WithArgs("Office Pool", anything, anything, anything, anything, anything, anything, anything, anything, tt.wantArgs[0], tt.wantArgs[1], tt.wantArgs[2], int64(1)).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery("SELECT .+ FROM grids").WillReturnRows(sqlmock.NewRows(gridColumns()))
			}

			req := httptest.NewRequest(http.MethodPost, "/pool/test-token", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			s.Router.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), ctxPoolKey, pool)))

			g.Expect(rec.Code).Should(gomega.Equal(wantCode))
			g.Expect(rec.Body.String()).Should(gomega.ContainSubstring(tt.want), name)
			g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
		})
	}
}

func TestGetPoolTokenNameEndpoint(t *testing.T) {
	g := gomega.NewWithT(t)
	s, mock := setupTestServerWithMock(t)
	s.Router.Path("/pool/{token}/name").Methods(http.MethodGet).Handler(s.getPoolTokenNameEndpoint())

	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pool/test-token/name", nil))
		return rec
	}

	expectPricingPool(mock)
	rec := get()
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK))
	g.Expect(strings.TrimSpace(rec.Body.String())).Should(gomega.Equal(`{"name":"Office Pool"}`), "shows nothing but the name")

	mock.ExpectQuery("SELECT .+ FROM pools").WillReturnRows(sqlmock.NewRows(testPoolColumns))
	g.Expect(get().Code).Should(gomega.Equal(http.StatusNotFound))

	mock.ExpectQuery("SELECT .+ FROM pools").WillReturnError(errors.New("database is down"))
	g.Expect(get().Code).Should(gomega.Equal(http.StatusInternalServerError))
}

func TestPostUserGuestEndpoint_LastsASeason(t *testing.T) {
	g := gomega.NewWithT(t)
	s, mock := setupTestServerWithMock(t)
	s.smjwt = smjwt.New()
	g.Expect(s.smjwt.LoadPublicKey("../../pkg/smjwt/testdata/public.pem")).Should(gomega.Succeed())
	g.Expect(s.smjwt.LoadPrivateKey("../../pkg/smjwt/testdata/private.pem")).Should(gomega.Succeed())
	s.Router = mux.NewRouter()
	s.Router.Path("/user/guest").Methods(http.MethodPost).Handler(s.postUserGuestEndpoint())

	mock.ExpectQuery("INSERT INTO guest_users").WillReturnRows(
		sqlmock.NewRows([]string{"store", "store_id", "expires", "remote_addr", "created"}).
			AddRow("sqmgr", "sqmgr|1", time.Now(), "", time.Now()))

	rec := httptest.NewRecorder()
	s.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/user/guest", nil))
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusCreated))

	var res struct {
		ExpiresAt int64 `json:"expiresAt"`
	}
	g.Expect(json.Unmarshal(rec.Body.Bytes(), &res)).Should(gomega.Succeed())
	g.Expect(time.Unix(res.ExpiresAt, 0)).Should(gomega.BeTemporally("~", time.Now().Add(180*24*time.Hour), time.Minute))
}
