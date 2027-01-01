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
	"net/http"

	"github.com/gorilla/mux"
	"github.com/rs/cors"
	"github.com/sirupsen/logrus"
	"github.com/sqmgr/sqmgr-api/internal/config"
)

// corsMaxAge is how many seconds browsers may remember the answer to a preflight
// request. Chrome allows no more than 2 hours.
const corsMaxAge = 7200

var optionsHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

func (s *Server) setupRoutes() {
	// Apply request ID, security headers, CORS, and rate limiting to all routes.
	// CORS comes before rate limiting so that preflight requests, which it answers
	// itself, don't count, and so that browsers can read the rate limit error.
	s.Router.Use(s.requestIDMiddleware)
	s.Router.Use(s.securityHeaders)
	s.Router.Use(cors.New(cors.Options{
		AllowedOrigins: config.CORSAllowedOrigins(),
		AllowedMethods: []string{http.MethodGet, http.MethodDelete, http.MethodPost, http.MethodPatch},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
		MaxAge:         corsMaxAge,
	}).Handler)
	s.Router.Use(s.rateLimiter.Limit)

	// these routes do NOT require auth
	s.Router.Path("/").Methods(http.MethodGet).Handler(s.getHealthEndpoint())
	s.Router.Path("/pool/configuration").Methods(http.MethodGet).Handler(s.getPoolConfiguration())
	s.Router.Path("/pool/{token:[A-Za-z0-9_-]+}/squares/public").Methods(http.MethodGet).Handler(s.getPoolTokenSquaresPublicEndpoint())
	s.Router.Path("/pool/{token:[A-Za-z0-9_-]+}/name").Methods(http.MethodGet).Handler(s.getPoolTokenNameEndpoint())
	s.Router.Path("/pool/{token:[A-Za-z0-9_-]+}/preview").Methods(http.MethodGet, http.MethodHead).Handler(s.previewRateLimiter.Limit(s.getPoolTokenPreviewEndpoint()))
	s.Router.Path("/pool/{token:[A-Za-z0-9_-]+}/preview.png").Methods(http.MethodGet, http.MethodHead).Handler(s.previewRateLimiter.Limit(s.getPoolTokenPreviewImageEndpoint()))
	s.Router.Path("/pool/{token:[A-Za-z0-9_-]+}/events").Methods(http.MethodGet).Handler(s.getPoolTokenEventsEndpoint())
	s.Router.Path("/user/guest").Methods(http.MethodPost).Handler(s.postUserGuestEndpoint())

	// OAuth 2.1 discovery, registration, and token endpoints for MCP clients (public)
	s.Router.Path("/.well-known/oauth-authorization-server").Methods(http.MethodGet).Handler(s.getOAuthAuthorizationServerMetadata())
	s.Router.Path("/.well-known/oauth-protected-resource").Methods(http.MethodGet).Handler(s.getOAuthProtectedResourceMetadata())
	s.Router.Path("/.well-known/oauth-protected-resource/admin/mcp").Methods(http.MethodGet).Handler(s.getOAuthProtectedResourceMetadata())
	s.Router.Path("/oauth/register").Methods(http.MethodPost).Handler(s.postOAuthRegisterEndpoint())
	s.Router.Path("/oauth/token").Methods(http.MethodPost).Handler(s.postOAuthTokenEndpoint())

	// Sports API routes (public, no auth required)
	s.Router.Path("/sports/leagues").Methods(http.MethodGet).Handler(s.getSportsLeaguesEndpoint())
	s.Router.Path("/sports/events").Methods(http.MethodGet).Handler(s.getSportsEventsEndpoint())
	s.Router.Path("/sports/events/{id:[0-9]+}").Methods(http.MethodGet).Handler(s.getSportsEventEndpoint())
	s.Router.Path("/sports/teams").Methods(http.MethodGet).Handler(s.getSportsTeamsEndpoint())

	// Deprecated BDL routes - alias to sports routes for backwards compatibility
	s.Router.Path("/bdl/leagues").Methods(http.MethodGet).Handler(s.getSportsLeaguesEndpoint())
	s.Router.Path("/bdl/events").Methods(http.MethodGet).Handler(s.getSportsEventsEndpoint())
	s.Router.Path("/bdl/events/{id:[0-9]+}").Methods(http.MethodGet).Handler(s.getSportsEventEndpoint())
	s.Router.Path("/bdl/teams").Methods(http.MethodGet).Handler(s.getSportsTeamsEndpoint())

	// these routes REQUIRE AUTH
	authRouter := s.NewRoute().Subrouter()
	authRouter.Use(s.authHandler)
	authRouter.Path("/pool").Methods(http.MethodPost).Handler(s.postPoolEndpoint())
	authRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/member").Methods(http.MethodPost).Handler(s.postPoolTokenMemberEndpoint())
	authRouter.Path("/user/self").Methods(http.MethodGet).Handler(s.getUserSelfEndpoint())
	authRouter.Path("/user/self/stats").Methods(http.MethodGet).Handler(s.getUserSelfStatsEndpoint())
	authRouter.Path("/oauth/client/{id:[A-Za-z0-9]+}").Methods(http.MethodGet).Handler(s.getOAuthClientEndpoint())

	authPoolRouter := authRouter.NewRoute().Subrouter()
	authPoolRouter.Use(s.poolHandler)
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}").Methods(http.MethodGet).Handler(s.getPoolTokenEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid").Methods(http.MethodGet).Handler(s.getPoolTokenGridEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid/{id:[0-9]+}").Methods(http.MethodDelete).Handler(s.deletePoolTokenGridIDEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid/{id:[0-9]+}").Methods(http.MethodGet).Handler(s.getPoolTokenGridIDEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/event").Methods(http.MethodPost).Handler(s.postPoolTokenEventEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/square").Methods(http.MethodGet).Handler(s.getPoolTokenSquareEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/square/{id:[0-9]+}").Methods(http.MethodGet).Handler(s.getPoolTokenSquareIDEndpoint())
	authPoolRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/square/{id:[0-9]+}").Methods(http.MethodPost).Handler(s.postPoolTokenSquareIDEndpoint())

	// Pool manager routes — require pool manager privileges
	authPoolManagerRouter := authPoolRouter.NewRoute().Subrouter()
	authPoolManagerRouter.Use(s.poolManagerHandler)
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}").Methods(http.MethodPost).Handler(s.postPoolTokenEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid/{id:[0-9]+}").Methods(http.MethodPost).Handler(s.postPoolTokenGridIDEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/season").Methods(http.MethodPost).Handler(s.postPoolTokenSeasonEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/playoffs").Methods(http.MethodPost).Handler(s.postPoolTokenPlayoffsEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/invitetoken").Methods(http.MethodGet).Handler(s.getPoolTokenInviteTokenEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/log").Methods(http.MethodGet).Handler(s.getPoolTokenLogEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/members/emails").Methods(http.MethodGet).Handler(s.getPoolTokenMemberEmailsEndpoint())
	authPoolManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/squares/bulk").Methods(http.MethodPost).Handler(s.postPoolTokenSquaresBulkEndpoint())

	authPoolGridRouter := authPoolRouter.NewRoute().Subrouter()
	authPoolGridRouter.Use(s.poolGridHandler)
	authPoolGridSquareManagerRouter := authPoolGridRouter.NewRoute().Subrouter()
	authPoolGridSquareManagerRouter.Use(s.poolGridSquareManagerHandler)
	authPoolGridSquareManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid/{id:[0-9]+}/square/{square_id:[0-9]+}/annotation").Methods(http.MethodPost).Handler(s.postPoolTokenGridIDSquareSquareIDAnnotationEndpoint())
	authPoolGridSquareManagerRouter.Path("/pool/{token:[A-Za-z0-9_-]+}/grid/{id:[0-9]+}/square/{square_id:[0-9]+}/annotation").Methods(http.MethodDelete).Handler(s.deletePoolTokenGridIDSquareSquareIDAnnotationEndpoint())

	authUserRouter := authRouter.NewRoute().Subrouter()
	authUserRouter.Use(s.userHandler)
	authUserRouter.Path("/user/{id:[0-9]+}/pool/{membership:(?:own|belong)}").Methods(http.MethodGet).Handler(s.getUserIDPoolMembershipEndpoint())
	authUserRouter.Path("/user/{id:[0-9]+}/pool/{token:[A-Za-z0-9_-]+}").Methods(http.MethodDelete).Handler(s.deleteUserIDPoolTokenEndpoint())
	authUserRouter.Path("/user/{id:[0-9]+}/guestjwt").Methods(http.MethodPost).Handler(s.postUserIDGuestJWT())

	// Admin routes - requires site admin privileges
	adminRouter := authRouter.NewRoute().Subrouter()
	adminRouter.Use(s.adminHandler)
	adminRouter.Path("/admin/stats").Methods(http.MethodGet).Handler(s.getAdminStatsEndpoint())
	adminRouter.Path("/admin/pools").Methods(http.MethodGet).Handler(s.getAdminPoolsEndpoint())
	adminRouter.Path("/admin/users").Methods(http.MethodGet).Handler(s.getAdminUsersEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}/join").Methods(http.MethodPost).Handler(s.postAdminPoolJoinEndpoint())
	adminRouter.Path("/admin/user/{id:[0-9]+}").Methods(http.MethodGet).Handler(s.getAdminUserEndpoint())
	adminRouter.Path("/admin/user/{id:[0-9]+}/pools").Methods(http.MethodGet).Handler(s.getAdminUserPoolsEndpoint())
	adminRouter.Path("/admin/user/{id:[0-9]+}/joined-pools").Methods(http.MethodGet).Handler(s.getAdminUserJoinedPoolsEndpoint())
	adminRouter.Path("/admin/events").Methods(http.MethodGet).Handler(s.getAdminEventsEndpoint())
	adminRouter.Path("/admin/events/{id:[0-9]+}/grids").Methods(http.MethodGet).Handler(s.getAdminEventGridsEndpoint())
	adminRouter.Path("/admin/events/{id:[0-9]+}/refresh").Methods(http.MethodPost).Handler(s.postAdminEventRefreshEndpoint())
	adminRouter.Path("/admin/events/{id:[0-9]+}/override").Methods(http.MethodPost).Handler(s.postAdminEventOverrideEndpoint())
	adminRouter.Path("/admin/events/{id:[0-9]+}/override").Methods(http.MethodDelete).Handler(s.deleteAdminEventOverrideEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}").Methods(http.MethodGet).Handler(s.getAdminPoolEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}/members").Methods(http.MethodGet).Handler(s.getAdminPoolMembersEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}/activity").Methods(http.MethodGet).Handler(s.getAdminPoolActivityEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}/squares").Methods(http.MethodGet).Handler(s.getAdminPoolSquaresEndpoint())
	adminRouter.Path("/admin/pool/{token:[A-Za-z0-9_-]+}/action").Methods(http.MethodPost).Handler(s.postAdminPoolActionEndpoint())
	adminRouter.Path("/admin/analytics/timeseries").Methods(http.MethodGet).Handler(s.getAdminTimeSeriesEndpoint())
	adminRouter.Path("/admin/analytics/fill-rates").Methods(http.MethodGet).Handler(s.getAdminFillRatesEndpoint())
	adminRouter.Path("/admin/analytics/breakdown").Methods(http.MethodGet).Handler(s.getAdminBreakdownEndpoint())
	adminRouter.Path("/admin/analytics/engagement").Methods(http.MethodGet).Handler(s.getAdminEngagementEndpoint())
	adminRouter.Path("/admin/analytics/top-creators").Methods(http.MethodGet).Handler(s.getAdminTopCreatorsEndpoint())
	adminRouter.Path("/admin/sports/status").Methods(http.MethodGet).Handler(s.getAdminSportsStatusEndpoint())
	adminRouter.Path("/admin/sports/sync-runs").Methods(http.MethodGet).Handler(s.getAdminSportsSyncRunsEndpoint())
	adminRouter.Path("/admin/sports/sync").Methods(http.MethodPost).Handler(s.postAdminSportsSyncEndpoint())
	adminRouter.Path("/admin/audit").Methods(http.MethodGet).Handler(s.getAdminAuditEndpoint())
	adminRouter.Path("/oauth/authorize").Methods(http.MethodPost).Handler(s.postOAuthAuthorizeEndpoint())

	// Read-only analytics MCP server (streamable HTTP). It accepts the access
	// tokens issued by the OAuth endpoints above as well as regular API JWTs,
	// and requires site admin privileges. Stateless, so only POST is meaningful.
	mcpRouter := s.NewRoute().Subrouter()
	mcpRouter.Use(s.mcpAuthHandler)
	mcpRouter.Use(s.adminHandler)
	mcpRouter.Path("/admin/mcp").Methods(http.MethodPost, http.MethodGet, http.MethodDelete).Handler(s.mcpHandler())

	pathTemplates := make(map[string]bool)

	// add OPTIONS route
	if err := s.Router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		path, err := route.GetPathTemplate()
		if err == nil {
			pathTemplates[path] = true
		}

		return nil
	}); err != nil {
		logrus.WithError(err).Fatal("could not walk router")
	}

	for tpl := range pathTemplates {
		s.Router.Path(tpl).Methods(http.MethodOptions).Handler(optionsHandler)
	}
}
