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
	"errors"
	"net/http"

	"github.com/sqmgr/sqmgr-api/pkg/model"
)

// postPoolTokenEventEndpoint records how a pool gets set up and how players find
// it, which shows up nowhere else.
func (s *Server) postPoolTokenEventEndpoint() http.HandlerFunc {
	type payload struct {
		Event  string `json:"event"`
		Detail string `json:"detail"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		pool, ok := poolFromContext(r.Context())
		if !ok {
			s.writeErrorResponse(w, http.StatusInternalServerError, nil)
			return
		}

		var data payload
		if ok := s.parseJSONPayload(w, r, &data); !ok {
			return
		}

		if !model.IsValidPoolEvent(data.Event, data.Detail) {
			s.writeErrorResponse(w, http.StatusBadRequest, errors.New("invalid event"))
			return
		}

		if err := pool.RecordEvent(r.Context(), data.Event, data.Detail); err != nil {
			s.writeErrorResponse(w, http.StatusInternalServerError, err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
