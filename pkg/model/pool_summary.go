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
	"time"

	"github.com/lib/pq"
)

// PoolState describes how far along a pool is
type PoolState string

const (
	// PoolStateOpen means squares can still be claimed
	PoolStateOpen PoolState = "open"
	// PoolStateLocked means squares can no longer be claimed, but there are games left to finish
	PoolStateLocked PoolState = "locked"
	// PoolStateFinal means every game in the pool is over
	PoolStateFinal PoolState = "final"
)

// PoolSummary is a pool along with what a list of pools shows about it
type PoolSummary struct {
	Pool           *Pool
	ClaimedSquares int

	// GameCount is how many games the pool has, including any not set up yet
	GameCount int

	// GameName and GameDate describe the next game that isn't over, or the last
	// game if they all are. Either is empty if it hasn't been set.
	GameName string
	GameDate time.Time

	// GamesOver is true if every game in the pool is over
	GamesOver bool
}

// PoolSummaryJSON represents a pool summary that can be exposed to an end-user
type PoolSummaryJSON struct {
	*PoolJSON
	State          PoolState     `json:"state"`
	ClaimedSquares int           `json:"claimedSquares"`
	TotalSquares   int           `json:"totalSquares"`
	GameCount      int           `json:"gameCount"`
	Game           *PoolGameJSON `json:"game"`
}

// PoolGameJSON is the game shown in a pool's summary
type PoolGameJSON struct {
	Name string `json:"name"`
	// EventDate is a calendar date at midnight UTC, as it is on a grid
	EventDate *time.Time `json:"eventDate"`
}

// State returns how far along the pool is
func (s *PoolSummary) State() PoolState {
	switch {
	case s.GamesOver:
		return PoolStateFinal
	case s.Pool.IsLocked():
		return PoolStateLocked
	default:
		return PoolStateOpen
	}
}

// JSON returns JSON that can be sent to the front-end
func (s *PoolSummary) JSON() *PoolSummaryJSON {
	summary := &PoolSummaryJSON{
		PoolJSON:       s.Pool.JSON(),
		State:          s.State(),
		ClaimedSquares: s.ClaimedSquares,
		TotalSquares:   s.Pool.NumberOfSquares(),
		GameCount:      s.GameCount,
	}

	if s.GameName != "" || !s.GameDate.IsZero() {
		summary.Game = &PoolGameJSON{Name: s.GameName}
		if !s.GameDate.IsZero() {
			summary.Game.EventDate = &s.GameDate
		}
	}

	return summary
}

// PoolSummaries returns a summary of each of the pools, in the same order
func (m *Model) PoolSummaries(ctx context.Context, pools []*Pool) ([]*PoolSummary, error) {
	summaries := make([]*PoolSummary, len(pools))
	if len(pools) == 0 {
		return summaries, nil
	}

	ids := make([]int64, len(pools))
	byID := make(map[int64]*PoolSummary, len(pools))
	for i, pool := range pools {
		ids[i] = pool.id
		summaries[i] = &PoolSummary{Pool: pool}
		byID[pool.id] = summaries[i]
	}

	// A linked game is over when its event is. Otherwise all there is to go by is
	// the game's date, so it's over the day after.
	const query = `
		SELECT
			p.id,
			(SELECT COUNT(*) FROM pool_squares WHERE pool_id = p.id AND state <> 'unclaimed'),
			game.label,
			game.home_team_name,
			game.away_team_name,
			game.event_date,
			COALESCE(game.is_over, 'f'),
			COALESCE(game.game_count, 0)
		FROM UNNEST($1::bigint[]) AS p (id)
		LEFT JOIN LATERAL (
			SELECT *, COUNT(*) OVER () AS game_count
			FROM (
				SELECT
					grids.id,
					grids.ord,
					grids.label,
					grids.home_team_name,
					grids.away_team_name,
					grids.event_date,
					CASE
						WHEN sports_events.id IS NOT NULL THEN sports_events.status = 'final'
						ELSE COALESCE(grids.event_date < $2::timestamp, 'f')
					END AS is_over
				FROM grids
				LEFT JOIN sports_events ON grids.sports_event_id = sports_events.id
				WHERE grids.pool_id = p.id AND grids.state = 'active'
			) AS games
			ORDER BY
				is_over,
				CASE WHEN NOT is_over THEN event_date END,
				event_date DESC NULLS LAST,
				ord,
				id
			LIMIT 1
		) AS game ON 't'`

	rows, err := m.DB.QueryContext(ctx, query, pq.Array(ids), calendarDate(time.Now()))
	if err != nil {
		return nil, fmt.Errorf("querying pool summaries: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var claimed, gameCount int
		var game Grid
		var eventDate *time.Time
		var gamesOver bool
		if err := rows.Scan(&id, &claimed, &game.label, &game.homeTeamName, &game.awayTeamName, &eventDate, &gamesOver, &gameCount); err != nil {
			return nil, fmt.Errorf("scanning pool summary: %w", err)
		}

		summary, ok := byID[id]
		if !ok {
			continue
		}

		summary.ClaimedSquares = claimed
		summary.GameCount = gameCount
		summary.GameName = game.DisplayName()
		summary.GamesOver = gamesOver
		if eventDate != nil {
			summary.GameDate = *eventDate
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading pool summaries: %w", err)
	}

	return summaries, nil
}
