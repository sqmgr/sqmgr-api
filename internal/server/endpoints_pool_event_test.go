/*
Copyright (C) 2026 Tom Peters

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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/onsi/gomega"
	"github.com/sqmgr/sqmgr-api/pkg/model"
)

func TestPostPoolTokenEvent(t *testing.T) {
	for name, test := range map[string]struct {
		body   string
		member bool
		saves  []string // the event and detail that should be saved
		err    error
		status int
	}{
		"arrived by QR code": {body: `{"event":"arrived","detail":"qr"}`, member: true, saves: []string{"arrived", "qr"}, status: http.StatusNoContent},
		"without a detail":   {body: `{"event":"setup-hidden"}`, member: true, saves: []string{"setup-hidden", ""}, status: http.StatusNoContent},
		"unknown event":      {body: `{"event":"other","detail":"qr"}`, member: true, status: http.StatusBadRequest},
		"unknown detail":     {body: `{"event":"arrived","detail":"me@example.com"}`, member: true, status: http.StatusBadRequest},
		"missing detail":     {body: `{"event":"arrived"}`, member: true, status: http.StatusBadRequest},
		"not JSON":           {body: `x`, member: true, status: http.StatusBadRequest},
		"not a member":       {body: `{"event":"arrived","detail":"qr"}`, status: http.StatusForbidden},
		"database error":     {body: `{"event":"arrived","detail":"qr"}`, member: true, saves: []string{"arrived", "qr"}, err: errors.New("database is down"), status: http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s, mock, m := setupTestServerForJoinPool(t)
			s.Router.Path("/pool/{token}/event").Methods(http.MethodPost).Handler(s.poolHandler(s.postPoolTokenEventEndpoint()))

			now := time.Now()
			mock.ExpectQuery("SELECT .+ FROM pools WHERE token = \\$1").
				WillReturnRows(sqlmock.NewRows(testPoolColumns).
					AddRow(1, "abc", 100, "Test Pool", "std100", "standard", "hash", true, false, nil, now, now, 3, false, nil, []byte("{}"), []byte("{}")))

			userID := int64(200)
			if test.member {
				userID = 100 // the owner
			} else {
				mock.ExpectQuery("SELECT .+ FROM pools_users").WillReturnRows(sqlmock.NewRows([]string{"bool"}))
			}

			if test.saves != nil {
				// Only the pool and what happened, never who did it
				mock.ExpectExec("INSERT INTO pool_events \\(pool_id, event, detail\\)").
					WithArgs(int64(1), test.saves[0], test.saves[1]).
					WillReturnResult(sqlmock.NewResult(1, 1)).
					WillReturnError(test.err)
			}

			req := httptest.NewRequest(http.MethodPost, "/pool/abc/event", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			user := &model.User{Model: m, ID: userID, Store: model.UserStoreAuth0}
			s.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), ctxUserKey, user)))

			g.Expect(rec.Code).Should(gomega.Equal(test.status))
			g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
		})
	}
}
