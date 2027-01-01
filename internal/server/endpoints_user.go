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
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sqmgr/sqmgr-api/pkg/model"
)

// guestJWTExpiresDuration lasts a football season, so that guests who claimed
// squares in September are still recognized at the Super Bowl
const guestJWTExpiresDuration = time.Hour * 24 * 180

// userHandler will ensure the authenticated user has the permission to access the user resource
func (s *Server) userHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		userID, _ := strconv.ParseInt(vars["id"], 10, 64)

		user, ok := userFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}
		if user.ID != userID {
			s.writeErrorResponse(w, http.StatusForbidden, nil)
			return
		}

		ctx := context.WithValue(r.Context(), ctxUserIDKey, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) getUserSelfEndpoint() http.HandlerFunc {
	type response struct {
		UserID      int64           `json:"id"`
		StoreID     string          `json:"store_id"`
		Store       model.UserStore `json:"store"`
		IsSiteAdmin bool            `json:"is_site_admin"`
		Email       *string         `json:"email"`
		Created     time.Time       `json:"created"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}
		s.writeJSONResponse(w, http.StatusOK, response{
			UserID:      user.ID,
			StoreID:     user.StoreID,
			Store:       user.Store,
			IsSiteAdmin: user.IsSiteAdmin,
			Email:       user.Email,
			Created:     user.Created,
		})
	}
}

func (s *Server) getUserSelfStatsEndpoint() http.HandlerFunc {
	type response struct {
		PoolsCreated int64 `json:"poolsCreated"`
		PoolsJoined  int64 `json:"poolsJoined"`

		// ActivePools and ArchivedPools only count pools the user created
		ActivePools   int64 `json:"activePools"`
		ArchivedPools int64 `json:"archivedPools"`

		ActivePoolsJoined   int64 `json:"activePoolsJoined"`
		ArchivedPoolsJoined int64 `json:"archivedPoolsJoined"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}

		poolsCreatedTotal, err := s.model.PoolsOwnedByUserIDCount(r.Context(), user.ID, model.PoolStatusAll, "")
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		poolsCreatedActive, err := s.model.PoolsOwnedByUserIDCount(r.Context(), user.ID, model.PoolStatusActive, "")
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		poolsJoined, err := s.model.PoolsJoinedByUserIDCount(r.Context(), user.ID, model.PoolStatusAll, "")
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		poolsJoinedActive, err := s.model.PoolsJoinedByUserIDCount(r.Context(), user.ID, model.PoolStatusActive, "")
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		s.writeJSONResponse(w, http.StatusOK, response{
			PoolsCreated:  poolsCreatedTotal,
			PoolsJoined:   poolsJoined,
			ActivePools:   poolsCreatedActive,
			ArchivedPools: poolsCreatedTotal - poolsCreatedActive,

			ActivePoolsJoined:   poolsJoinedActive,
			ArchivedPoolsJoined: poolsJoined - poolsJoinedActive,
		})
	}
}

func (s *Server) getUserIDPoolMembershipEndpoint() http.HandlerFunc {
	const defaultPerPage = 10
	const maxPerPage = 50

	type resp struct {
		Pools []*model.PoolSummaryJSON `json:"pools"`
		Total int64                    `json:"total"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}
		membership := mux.Vars(r)["membership"]

		offset, _ := strconv.ParseInt(r.FormValue("offset"), 10, 64)
		if offset < 0 {
			offset = 0
		}

		limit, _ := strconv.Atoi(r.FormValue("limit"))
		if limit <= 0 {
			limit = defaultPerPage
		}

		if limit > maxPerPage {
			s.writeErrorResponse(w, http.StatusBadRequest, fmt.Errorf("limit cannot exceed %d", maxPerPage))
			return
		}

		archived, ok := s.queryOptionalBool(w, r, "archived")
		if !ok {
			return
		}
		search := strings.TrimSpace(r.FormValue("search"))

		getPools := s.model.PoolsJoinedByUserID
		getPoolsCount := s.model.PoolsJoinedByUserIDCount
		status := model.PoolStatusAll
		if membership == "own" {
			getPools = s.model.PoolsOwnedByUserID
			getPoolsCount = s.model.PoolsOwnedByUserIDCount

			// without "archived", owned pools leave out archived ones unless asked to include them
			if r.FormValue("includeArchived") != "true" {
				status = model.PoolStatusActive
			}
		}

		if archived != nil {
			status = model.PoolStatusActive
			if *archived {
				status = model.PoolStatusArchived
			}
		}

		pools, err := getPools(r.Context(), userID, status, search, offset, limit)
		if err != nil {
			s.writeJSONResponse(w, http.StatusInternalServerError, err)
			return
		}

		total, err := getPoolsCount(r.Context(), userID, status, search)
		if err != nil {
			s.writeJSONResponse(w, http.StatusInternalServerError, err)
			return
		}

		summaries, err := s.model.PoolSummaries(r.Context(), pools)
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		poolsJSON := make([]*model.PoolSummaryJSON, len(summaries))
		for i, summary := range summaries {
			poolsJSON[i] = summary.JSON()
		}

		respObj := resp{
			Pools: poolsJSON,
			Total: total,
		}

		s.writeJSONResponse(w, http.StatusOK, respObj)
	}
}

func (s *Server) deleteUserIDPoolTokenEndpoint() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}
		user, err := s.model.GetUserByID(r.Context(), userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				s.writeErrorResponse(w, http.StatusNotFound, errors.New("user not found"))
				return
			}
		}

		poolToken := mux.Vars(r)["token"]
		pool, err := s.model.PoolByToken(r.Context(), poolToken)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				s.writeErrorResponse(w, http.StatusNotFound, errors.New("pool not found"))
				return
			}

			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		if err := user.LeavePool(r.Context(), pool); err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) postUserIDGuestJWT() http.HandlerFunc {
	type payload struct {
		// The SqMGR JWT
		JWT string `json:"jwt"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := userIDFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}
		user, err := s.model.GetUserByID(r.Context(), userID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				s.writeErrorResponse(w, http.StatusNotFound, errors.New("user not found"))
				return
			}
		}

		var thePayload payload
		if ok := s.parseJSONPayload(w, r, &thePayload); !ok {
			return
		}

		token, err := s.smjwt.Validate(thePayload.JWT)
		if err != nil {
			s.writeErrorResponse(w, http.StatusBadRequest, errors.New("cannot parse guest JWT"))
			return
		}

		claims := token.Claims.(*jwt.RegisteredClaims)

		// Verify audience
		audValid := false
		for _, aud := range claims.Audience {
			if aud == audienceSqMGR {
				audValid = true
				break
			}
		}

		if claims.Issuer != model.IssuerSqMGR || !audValid {
			s.writeErrorResponse(w, http.StatusBadRequest, errors.New("invalid guest JWT"))
			return
		}

		guestUser, err := s.model.GetUser(r.Context(), model.IssuerSqMGR, claims.Subject)
		if err != nil {
			// not checking for ErrNoRows since that shouldn't happen. If it does, treat it like a 500
			s.writeJSONResponse(w, http.StatusInternalServerError, err)
			return
		}

		pools, err := s.model.PoolsJoinedByUserID(r.Context(), guestUser.ID, model.PoolStatusAll, "", 0, 25)
		if err != nil {
			s.writeJSONResponse(w, http.StatusInternalServerError, err)
			return
		}

		for _, pool := range pools {
			if err := user.JoinPool(r.Context(), pool); err != nil {
				s.writeJSONResponse(w, http.StatusInternalServerError, err)
				return
			}
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) postUserGuestEndpoint() http.HandlerFunc {
	type response struct {
		JWT       string `json:"jwt"`
		ExpiresAt int64  `json:"expiresAt"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		u, err := uuid.NewRandom()
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		expiresAt := time.Now().Add(guestJWTExpiresDuration)

		uid := fmt.Sprintf("sqmgr|%s", u.String())
		claims := jwt.RegisteredClaims{
			Audience:  jwt.ClaimStrings{audienceSqMGR},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    model.IssuerSqMGR,
			Subject:   uid,
		}

		sign, err := s.smjwt.Sign(claims)
		if err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		if _, err := s.model.NewGuestUser(r.Context(), model.UserStoreSqMGR, uid, expiresAt, r.RemoteAddr); err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		s.writeJSONResponse(w, http.StatusCreated, response{
			JWT:       sign,
			ExpiresAt: expiresAt.Unix(),
		})
	}
}
