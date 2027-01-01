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
	"bytes"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/onsi/gomega"
)

const previewToken = "preview-token"

// previewPool is the pool behind a preview request.
type previewPool struct {
	name             string
	passwordRequired bool
	openAccessOnLock bool
	locks            interface{}
	archived         bool
}

func (p previewPool) expect(mock sqlmock.Sqlmock) {
	now := time.Now()
	name := p.name
	if name == "" {
		name = "Booster Club Squares"
	}
	mock.ExpectQuery("SELECT .+ FROM pools WHERE token = \\$1").
		WithArgs(previewToken).
		WillReturnRows(sqlmock.NewRows(testPoolColumns).
			AddRow(1, previewToken, 100, name, "std100", "standard", "hash", p.passwordRequired, p.openAccessOnLock, p.locks, now, now, 3, p.archived, nil, []byte("{}"), []byte("{}")))
}

func expectPreviewInvite(mock sqlmock.Sqlmock, poolID, checkID int, expires time.Time) {
	mock.ExpectQuery("SELECT .+ FROM pool_invites WHERE token = \\$1").
		WithArgs("invite123").
		WillReturnRows(sqlmock.NewRows([]string{"token", "pool_id", "check_id", "expires_at", "created"}).
			AddRow("invite123", poolID, checkID, expires, time.Now()))
}

type previewGrid struct {
	label, home, away, date interface{}
}

func expectPreviewGrids(mock sqlmock.Sqlmock, grids ...previewGrid) {
	now := time.Now()
	rows := sqlmock.NewRows(gridColumns())
	for i, grid := range grids {
		rows.AddRow(i+1, int64(1), i, grid.label, grid.home, nil, grid.away, nil, grid.date, false, "active", now, now, false, nil, nil)
	}
	mock.ExpectQuery("SELECT .+ FROM grids").WillReturnRows(rows)
}

// expectPreviewSquares sets up a full set of squares, the first of which are claimed.
func expectPreviewSquares(mock sqlmock.Sqlmock, claimed int) {
	rows := sqlmock.NewRows(testSquaresColumns)
	for i := 1; i <= 100; i++ {
		state, claimant := "unclaimed", interface{}(nil)
		if i <= claimed {
			state, claimant = "claimed", "Private Person"
		}
		rows.AddRow(i, i, nil, nil, state, claimant, time.Now(), nil, nil)
	}
	mock.ExpectQuery("SELECT .+ FROM pool_squares").WillReturnRows(rows)
}

var previewGame1 = previewGrid{home: "Lakeside", away: "Rivertown", date: time.Date(2027, time.February, 14, 0, 0, 0, 0, time.UTC)}

func getPreview(t *testing.T, method, path string, expect func(sqlmock.Sqlmock)) *httptest.ResponseRecorder {
	t.Helper()
	s, mock := newOAuthTestServer(t)
	expect(mock)

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, "/pool/"+previewToken+path, nil))
	gomega.NewWithT(t).Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
	return rec
}

func previewMeta(html, property string) string {
	match := regexp.MustCompile(`<meta (?:property|name)="` + property + `" content="([^"]*)"/>`).FindStringSubmatch(html)
	if match == nil {
		return ""
	}
	return match[1]
}

func TestPoolPreview(t *testing.T) {
	past := time.Now().Add(-time.Hour)

	for name, test := range map[string]struct {
		pool        previewPool
		grids       []previewGrid
		gridCount   int
		claimed     int
		title       string
		description string
	}{
		"open": {
			grids: []previewGrid{previewGame1}, claimed: 38,
			title:       "Pick your squares: Booster Club Squares",
			description: "Rivertown vs. Lakeside, Sunday, February 14. Tap to choose a square. No account needed.",
		},
		"game not set up": {
			grids:       []previewGrid{{}},
			title:       "Pick your squares: Booster Club Squares",
			description: "Tap to choose a square. No account needed.",
		},
		"no date": {
			grids:       []previewGrid{{home: "Lakeside", away: "Rivertown"}},
			title:       "Pick your squares: Booster Club Squares",
			description: "Rivertown vs. Lakeside. Tap to choose a square. No account needed.",
		},
		"several games": {
			grids: []previewGrid{previewGame1, {}}, gridCount: 13,
			title:       "Pick your squares: Booster Club Squares",
			description: "13 games. Tap to choose a square. No account needed.",
		},
		"no games": {
			title:       "Pick your squares: Booster Club Squares",
			description: "Tap to choose a square. No account needed.",
		},
		"full": {
			grids: []previewGrid{previewGame1}, claimed: 100,
			title:       "Booster Club Squares",
			description: "Rivertown vs. Lakeside, Sunday, February 14. Every square is taken. Tap to see the grid.",
		},
		"locked": {
			pool: previewPool{locks: past}, grids: []previewGrid{previewGame1},
			title:       "Booster Club Squares",
			description: "Rivertown vs. Lakeside, Sunday, February 14. Tap to see the squares.",
		},
		"archived": {
			pool: previewPool{archived: true}, grids: []previewGrid{previewGame1},
			title:       "Booster Club Squares",
			description: "Rivertown vs. Lakeside, Sunday, February 14. Tap to see the squares.",
		},
		"name is escaped": {
			pool: previewPool{name: `"><script>alert(1)</script>`}, grids: []previewGrid{{}},
			title:       "Pick your squares: &#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;",
			description: "Tap to choose a square. No account needed.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			rec := getPreview(t, http.MethodGet, "/preview", func(mock sqlmock.Sqlmock) {
				test.pool.expect(mock)
				expectPreviewGrids(mock, test.grids...)
				if test.gridCount > 0 {
					mock.ExpectQuery("SELECT COUNT.+ FROM grids").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(test.gridCount))
				}
				expectPreviewSquares(mock, test.claimed)
			})

			g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK), rec.Body.String())
			g.Expect(rec.Header().Get("Content-Type")).Should(gomega.Equal("text/html; charset=utf-8"))
			g.Expect(rec.Header().Get("Cache-Control")).Should(gomega.Equal("public, max-age=300"))

			html := rec.Body.String()
			for _, property := range []string{"og:title", "twitter:title"} {
				g.Expect(previewMeta(html, property)).Should(gomega.Equal(test.title))
			}
			for _, property := range []string{"description", "og:description", "twitter:description"} {
				g.Expect(previewMeta(html, property)).Should(gomega.Equal(test.description))
			}
			g.Expect(html).ShouldNot(gomega.ContainSubstring("Private Person"))
			g.Expect(html).ShouldNot(gomega.ContainSubstring("<script"))
			g.Expect(html).Should(gomega.ContainSubstring(`href="` + testFrontendURL + `/pool/` + previewToken + `"`))
		})
	}
}

func TestPoolPreviewImageURL(t *testing.T) {
	g := gomega.NewWithT(t)

	imageURL := func(claimed int) string {
		html := getPreview(t, http.MethodGet, "/preview", func(mock sqlmock.Sqlmock) {
			previewPool{}.expect(mock)
			expectPreviewGrids(mock, previewGame1)
			expectPreviewSquares(mock, claimed)
		}).Body.String()
		g.Expect(previewMeta(html, "twitter:image")).Should(gomega.Equal(previewMeta(html, "og:image")))
		return previewMeta(html, "og:image")
	}

	first := imageURL(5)
	g.Expect(first).Should(gomega.MatchRegexp(`^` + regexp.QuoteMeta(testPublicURL+"/pool/"+previewToken) + `/preview\.png\?v=[a-z0-9]+$`))
	g.Expect(imageURL(5)).Should(gomega.Equal(first), "the address is stable")
	g.Expect(imageURL(6)).ShouldNot(gomega.Equal(first), "the address changes with the grid")
}

func TestPoolPreviewImage(t *testing.T) {
	g := gomega.NewWithT(t)
	expect := func(mock sqlmock.Sqlmock) {
		previewPool{}.expect(mock)
		expectPreviewGrids(mock, previewGame1)
		expectPreviewSquares(mock, 38)
	}

	rec := getPreview(t, http.MethodGet, "/preview.png?v=abc", expect)
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK))
	g.Expect(rec.Header().Get("Content-Type")).Should(gomega.Equal("image/png"))
	g.Expect(rec.Header().Get("Cache-Control")).Should(gomega.Equal("public, max-age=300"))
	img, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	g.Expect(err).ShouldNot(gomega.HaveOccurred())
	g.Expect(img.Bounds().Size().X).Should(gomega.Equal(1200))

	// Some apps ask about the picture before they download it
	g.Expect(getPreview(t, http.MethodHead, "/preview.png", expect).Code).Should(gomega.Equal(http.StatusOK))
}

// Nothing about a pool that needs a password may be shown without an invite to it.
func TestPoolPreviewAccess(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	locked := previewPool{passwordRequired: true}

	for name, test := range map[string]struct {
		pool    previewPool
		query   string
		invite  func(sqlmock.Sqlmock)
		allowed bool
	}{
		"no password":     {pool: previewPool{}, allowed: true},
		"no invite":       {pool: locked},
		"valid invite":    {pool: locked, query: "?invite=invite123", invite: func(m sqlmock.Sqlmock) { expectPreviewInvite(m, 1, 3, later) }, allowed: true},
		"expired invite":  {pool: locked, query: "?invite=invite123", invite: func(m sqlmock.Sqlmock) { expectPreviewInvite(m, 1, 3, now.Add(-time.Hour)) }},
		"revoked invite":  {pool: locked, query: "?invite=invite123", invite: func(m sqlmock.Sqlmock) { expectPreviewInvite(m, 1, 2, later) }},
		"other pool":      {pool: locked, query: "?invite=invite123", invite: func(m sqlmock.Sqlmock) { expectPreviewInvite(m, 2, 3, later) }},
		"locked, private": {pool: previewPool{passwordRequired: true, locks: now.Add(-time.Hour)}},
		"locked, open":    {pool: previewPool{passwordRequired: true, openAccessOnLock: true, locks: now.Add(-time.Hour)}, allowed: true},
		"unknown invite": {pool: locked, query: "?invite=invite123", invite: func(m sqlmock.Sqlmock) {
			m.ExpectQuery("SELECT .+ FROM pool_invites").WillReturnRows(sqlmock.NewRows([]string{"token", "pool_id", "check_id", "expires_at", "created"}))
		}},
	} {
		for _, path := range []string{"/preview", "/preview.png"} {
			t.Run(name+path, func(t *testing.T) {
				g := gomega.NewWithT(t)
				rec := getPreview(t, http.MethodGet, path+test.query, func(mock sqlmock.Sqlmock) {
					test.pool.expect(mock)
					if test.invite != nil {
						test.invite(mock)
					}
					if test.allowed {
						expectPreviewGrids(mock, previewGame1)
						expectPreviewSquares(mock, 1)
					}
				})

				if !test.allowed {
					g.Expect(rec.Code).Should(gomega.Equal(http.StatusNotFound))
					g.Expect(rec.Body.String()).ShouldNot(gomega.ContainSubstring("Booster"))
					return
				}

				g.Expect(rec.Code).Should(gomega.Equal(http.StatusOK))
				if test.query != "" && path == "/preview" {
					// The picture and the link need the invite as well
					html := rec.Body.String()
					g.Expect(previewMeta(html, "og:image")).Should(gomega.ContainSubstring("invite=invite123"))
					g.Expect(html).Should(gomega.ContainSubstring(`href="` + testFrontendURL + `/pool/` + previewToken + `/join?invite=invite123"`))
				}
			})
		}
	}
}

func TestPoolPreviewErrors(t *testing.T) {
	g := gomega.NewWithT(t)

	rec := getPreview(t, http.MethodGet, "/preview", func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery("SELECT .+ FROM pools").WillReturnRows(sqlmock.NewRows(testPoolColumns))
	})
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusNotFound))

	rec = getPreview(t, http.MethodGet, "/preview", func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery("SELECT .+ FROM pools").WillReturnError(errors.New("database is down"))
	})
	g.Expect(rec.Code).Should(gomega.Equal(http.StatusInternalServerError))
	g.Expect(rec.Body.String()).ShouldNot(gomega.ContainSubstring("database is down"))
}
