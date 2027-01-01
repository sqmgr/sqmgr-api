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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"github.com/onsi/gomega"
	"github.com/sqmgr/sqmgr-api/pkg/model"
)

const stripToken = "strip-token"

// stripPoolRequest sends body to path as the owner of a strip pool. expect sets up the queries made after the pool is loaded.
func stripPoolRequest(t *testing.T, path, body string, expect func(sqlmock.Sqlmock)) *httptest.ResponseRecorder {
	t.Helper()
	g := gomega.NewWithT(t)
	s, mock, m := setupTestServerForDrawNumbers(t)
	s.Router.Path("/pool/{token}").Methods(http.MethodPost).Handler(s.postPoolTokenEndpoint())

	now := time.Now()
	mock.ExpectQuery("SELECT .+ FROM pools WHERE token = \\$1").
		WithArgs(stripToken).
		WillReturnRows(sqlmock.NewRows(poolColumns()).
			AddRow(1, stripToken, int64(100), "Strip Pool", "strip10", "standard", "hash", true, false, nil, now, now, 0, false, nil, []byte("{}"), []byte("{}")))
	pool, err := m.PoolByToken(context.Background(), stripToken)
	g.Expect(err).ShouldNot(gomega.HaveOccurred())

	if expect != nil {
		expect(mock)
	}

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), ctxUserKey, &model.User{Model: m, ID: 100, Store: model.UserStoreAuth0})
	ctx = context.WithValue(ctx, ctxPoolKey, pool)

	rec := httptest.NewRecorder()
	s.Router.ServeHTTP(rec, req.WithContext(ctx))
	g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
	return rec
}

func expectStripGrids(mock sqlmock.Sqlmock, homeNumbers interface{}) {
	now := time.Now()
	mock.ExpectQuery("SELECT .+ FROM grids").
		WillReturnRows(sqlmock.NewRows(gridColumns()).
			AddRow(1, int64(1), 0, nil, nil, homeNumbers, nil, nil, nil, false, "active", now, now, false, nil, nil))
}

func TestDrawStripNumbers(t *testing.T) {
	expectLoad := func(mock sqlmock.Sqlmock) {
		expectStripGrids(mock, nil)
		mock.ExpectQuery("SELECT .+ FROM grid_settings").
			WillReturnRows(sqlmock.NewRows(gridSettingsColumns()).
				AddRow(int64(1), "#000000", "#FFFFFF", "#FF0000", "#00FF00", "", "", "", time.Now()))
		mock.ExpectQuery("SELECT .+ FROM grid_annotations").
			WillReturnRows(sqlmock.NewRows([]string{"grid_id", "square_id", "annotation", "icon"}))
		mock.ExpectQuery("SELECT .+ FROM grid_number_sets").
			WillReturnRows(sqlmock.NewRows(gridNumberSetColumns()))
	}
	expectSave := func(mock sqlmock.Sqlmock) {
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE grid_settings SET").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("UPDATE grids SET").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
	}

	for name, body := range map[string]string{
		"random": `{"action":"drawNumbers","data":{"lockPool":false}}`,
		"manual": `{"action":"drawManualNumbers","data":{"lockPool":false,"homeTeamNumbers":[4,7,1,9,0,8,3,6,2,5]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			rec := stripPoolRequest(t, "/pool/"+stripToken+"/grid/1", body, func(mock sqlmock.Sqlmock) {
				expectLoad(mock)
				expectSave(mock)
			})
			g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK), rec.Body.String())

			var grid model.GridJSON
			g.Expect(json.Unmarshal(rec.Body.Bytes(), &grid)).Should(gomega.Succeed())
			g.Expect(grid.HomeNumbers).Should(gomega.ConsistOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9))
			g.Expect(grid.AwayNumbers).Should(gomega.BeNil())
		})
	}

	t.Run("manual with away numbers is refused", func(t *testing.T) {
		g := gomega.NewWithT(t)
		body := `{"action":"drawManualNumbers","data":{"homeTeamNumbers":[4,7,1,9,0,8,3,6,2,5],"awayTeamNumbers":[4,7,1,9,0,8,3,6,2,5]}}`
		rec := stripPoolRequest(t, "/pool/"+stripToken+"/grid/1", body, expectLoad)
		g.Expect(rec.Code).Should(gomega.Equal(http.StatusBadRequest))
	})
}

func TestPoolConfigurationIncludesStrip(t *testing.T) {
	g := gomega.NewWithT(t)

	s := &Server{Router: mux.NewRouter()}
	rec := httptest.NewRecorder()
	s.getPoolConfiguration()(rec, httptest.NewRequest(http.MethodGet, "/pool/configuration", nil))

	var config struct {
		GridTypes []struct {
			Key string `json:"key"`
		} `json:"gridTypes"`
	}
	g.Expect(json.Unmarshal(rec.Body.Bytes(), &config)).Should(gomega.Succeed())

	keys := make([]string, len(config.GridTypes))
	for i, gt := range config.GridTypes {
		keys[i] = gt.Key
	}
	g.Expect(keys).Should(gomega.ContainElement("strip10"))
	g.Expect(keys[0]).Should(gomega.Equal("std100"), "the first grid type is preselected when creating a pool")
}

func TestPostPoolEndpoint_Strip(t *testing.T) {
	g := gomega.NewWithT(t)
	s, mock, m := setupTestServerForDrawNumbers(t)
	s.Router.Path("/pool").Methods(http.MethodPost).Handler(s.postPoolEndpoint())

	for i := 0; i < 2; i++ {
		mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
	now := time.Now()
	mock.ExpectPrepare("SELECT new_token FROM new_token").
		ExpectQuery().
		WillReturnRows(sqlmock.NewRows([]string{"new_token"}).AddRow(true))
	mock.ExpectQuery("FROM new_pool").
		WithArgs(sqlmock.AnyArg(), int64(100), "My Pool", "strip10", sqlmock.AnyArg(), 10, "standard").
		WillReturnRows(sqlmock.NewRows(poolColumns()).
			AddRow(1, stripToken, int64(100), "My Pool", "strip10", "standard", "hash", true, false, nil, now, now, 0, false, nil, []byte("{}"), []byte("{}")))

	req := httptest.NewRequest(http.MethodPost, "/pool", strings.NewReader(`{"name":"My Pool","gridType":"strip10","joinPassword":"a-password"}`))
	req.Header.Set("Content-Type", "application/json")
	user := &model.User{Model: m, ID: 100, Store: model.UserStoreAuth0}

	rec := httptest.NewRecorder()
	s.Router.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), ctxUserKey, user)))
	g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed(), rec.Body.String())
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusCreated), rec.Body.String())
	g.Expect(rec.Body.String()).Should(gomega.ContainSubstring(`"gridType":"strip10"`))
}
