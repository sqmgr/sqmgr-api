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

package model

import (
	"context"
	"fmt"
	"slices"
)

// poolEvents is what can be recorded about a pool, and the details each event
// can have.
var poolEvents = map[string][]string{
	// The organizer's setup checklist
	"setup-done":    {"game", "claim", "invite"},
	"setup-skipped": {"game", "claim"},
	"setup-hidden":  {""},
	// How the organizer invited players
	"invited": {"copy", "share", "text", "email", "qr", "flyer"},
	// How a player got to the pool
	"arrived": {"link", "qr", "flyer"},
}

// IsValidPoolEvent returns whether the event can be recorded with the detail
func IsValidPoolEvent(event, detail string) bool {
	return slices.Contains(poolEvents[event], detail)
}

// RecordEvent saves that something happened in the pool. It doesn't save who did it.
func (p *Pool) RecordEvent(ctx context.Context, event, detail string) error {
	if _, err := p.model.DB.ExecContext(ctx, "INSERT INTO pool_events (pool_id, event, detail) VALUES ($1, $2, $3)", p.id, event, detail); err != nil {
		return fmt.Errorf("recording pool event: %w", err)
	}
	return nil
}
