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
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"html/template"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"github.com/sqmgr/sqmgr-api/internal/config"
	"github.com/sqmgr/sqmgr-api/internal/poolpreview"
	"github.com/sqmgr/sqmgr-api/pkg/model"
)

// previewCacheControl keeps previews fresh enough to show the grid filling up.
const previewCacheControl = "public, max-age=300"

const previewDateFormat = "Monday, January 2"

// errNoPreview is returned for pools that don't exist and for pools the caller
// may not see. The two are deliberately indistinguishable.
var errNoPreview = errors.New("no preview for this pool")

// The web app is a single page that needs JavaScript, which messaging apps don't
// run when they look up a link. They are sent this page instead. There is no
// og:url, so apps keep the link that was shared, along with its invite.
var poolPreviewTemplate = template.Must(template.New("preview").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="utf-8"/>
    <meta name="viewport" content="width=device-width,initial-scale=1.0"/>
    <title>{{ .Title }}</title>
    <meta name="description" content="{{ .Description }}"/>
    <meta property="og:type" content="website"/>
    <meta property="og:site_name" content="SqMGR"/>
    <meta property="og:title" content="{{ .Title }}"/>
    <meta property="og:description" content="{{ .Description }}"/>
    <meta property="og:image" content="{{ .ImageURL }}"/>
    <meta property="og:image:type" content="image/png"/>
    <meta property="og:image:width" content="{{ .ImageWidth }}"/>
    <meta property="og:image:height" content="{{ .ImageHeight }}"/>
    <meta property="og:image:alt" content="{{ .ImageAlt }}"/>
    <meta name="twitter:card" content="summary_large_image"/>
    <meta name="twitter:title" content="{{ .Title }}"/>
    <meta name="twitter:description" content="{{ .Description }}"/>
    <meta name="twitter:image" content="{{ .ImageURL }}"/>
</head>
<body>
    <h1>{{ .Title }}</h1>
    <p>{{ .Description }}</p>
    <p><a href="{{ .PoolURL }}">Open the pool</a></p>
</body>
</html>
`))

type poolPreviewPage struct {
	Title       string
	Description string
	ImageURL    string
	ImageAlt    string
	ImageWidth  int
	ImageHeight int
	PoolURL     string
}

// getPoolTokenPreviewEndpoint returns the page that messaging apps read to show
// a preview of a pool link.
func (s *Server) getPoolTokenPreviewEndpoint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pool, card, err := s.poolPreview(r)
		if err != nil {
			s.writePreviewError(w, err)
			return
		}

		buf := new(bytes.Buffer)
		if err := poolPreviewTemplate.Execute(buf, newPoolPreviewPage(pool, card, r.URL.Query().Get("invite"))); err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		writePreview(w, "text/html; charset=utf-8", buf.Bytes())
	}
}

// getPoolTokenPreviewImageEndpoint returns the picture for a pool's link preview.
func (s *Server) getPoolTokenPreviewImageEndpoint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, card, err := s.poolPreview(r)
		if err != nil {
			s.writePreviewError(w, err)
			return
		}

		img, err := card.PNG()
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		writePreview(w, "image/png", img)
	}
}

// poolPreview loads what a preview shows. It returns errNoPreview unless the
// pool is public or the request carries a valid invite to it.
func (s *Server) poolPreview(r *http.Request) (*model.Pool, poolpreview.Card, error) {
	var card poolpreview.Card
	ctx := r.Context()

	pool, err := s.model.PoolByToken(ctx, mux.Vars(r)["token"])
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, card, errNoPreview
		}
		return nil, card, fmt.Errorf("loading pool for preview: %w", err)
	}

	if !pool.IsPublic() {
		token := r.URL.Query().Get("invite")
		if token == "" {
			return nil, card, errNoPreview
		}

		invite, err := s.model.PoolInviteByToken(ctx, token)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, card, errNoPreview
			}
			return nil, card, err
		}
		if !invite.IsValidFor(pool) {
			return nil, card, errNoPreview
		}
	}

	game, date, err := previewGame(ctx, pool)
	if err != nil {
		return nil, card, fmt.Errorf("loading grids for preview: %w", err)
	}

	squares, err := pool.Squares()
	if err != nil {
		return nil, card, fmt.Errorf("loading squares for preview: %w", err)
	}

	taken := make(map[int]bool)
	for id, square := range squares {
		if square.State != model.PoolSquareStateUnclaimed {
			taken[id] = true
		}
	}

	return pool, poolpreview.Card{
		Name:     pool.Name(),
		Game:     game,
		Date:     date,
		GridType: pool.GridType(),
		Taken:    taken,
	}, nil
}

// previewGame describes what the pool is for: its game and the day it is played,
// or the number of games when there are several.
func previewGame(ctx context.Context, pool *model.Pool) (game, date string, err error) {
	grids, err := pool.Grids(ctx, 0, 2)
	if err != nil {
		return "", "", err
	}

	switch len(grids) {
	case 0:
		return "", "", nil
	case 1:
		if eventDate := grids[0].EventDate(); !eventDate.IsZero() {
			date = eventDate.Format(previewDateFormat)
		}
		return grids[0].DisplayName(), date, nil
	}

	count, err := pool.GridsCount(ctx)
	if err != nil {
		return "", "", err
	}

	return fmt.Sprintf("%d games", count), "", nil
}

func newPoolPreviewPage(pool *model.Pool, card poolpreview.Card, invite string) poolPreviewPage {
	total := pool.NumberOfSquares()
	open := total - len(card.Taken)

	title := card.Name
	action := "Tap to see the squares."
	switch {
	case pool.IsLocked() || pool.Archived():
	case open <= 0:
		action = "Every square is taken. Tap to see the grid."
	default:
		title = "Pick your squares: " + card.Name
		action = "Tap to choose a square. No account needed."
	}

	description := action
	switch {
	case card.Game != "" && card.Date != "":
		description = fmt.Sprintf("%s, %s. %s", card.Game, card.Date, action)
	case card.Game != "" || card.Date != "":
		description = fmt.Sprintf("%s%s. %s", card.Game, card.Date, action)
	}

	poolURL := config.FrontendURL() + "/pool/" + url.PathEscape(pool.Token())
	imageQuery := url.Values{"v": {previewVersion(card)}}
	if invite != "" && !pool.IsPublic() {
		imageQuery.Set("invite", invite)
		poolURL += "/join?" + url.Values{"invite": {invite}}.Encode()
	}

	return poolPreviewPage{
		Title:       title,
		Description: description,
		ImageURL:    config.PublicURL() + "/pool/" + url.PathEscape(pool.Token()) + "/preview.png?" + imageQuery.Encode(),
		ImageAlt:    fmt.Sprintf("Grid with %d of %d squares taken", len(card.Taken), total),
		ImageWidth:  poolpreview.Width,
		ImageHeight: poolpreview.Height,
		PoolURL:     poolURL,
	}
}

// previewVersion changes whenever the picture does. Messaging apps hold on to
// pictures by address, so this gets them to fetch the current one.
func previewVersion(card poolpreview.Card) string {
	h := fnv.New32a()
	// Maps print in key order, so equal cards always hash the same
	_, _ = fmt.Fprintf(h, "%q %q %q %q %v", card.Name, card.Game, card.Date, card.GridType, card.Taken)
	return strconv.FormatUint(uint64(h.Sum32()), 36)
}

func (s *Server) writePreviewError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNoPreview) {
		s.writeErrorResponse(w, http.StatusNotFound, nil)
		return
	}

	s.writeErrorResponse(w, http.StatusInternalServerError, err)
}

func writePreview(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", previewCacheControl)

	if _, err := w.Write(body); err != nil {
		logrus.WithError(err).Debug("could not write pool preview")
	}
}
