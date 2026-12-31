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
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/onsi/gomega"
)

func TestPoolSummaryState(t *testing.T) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	for name, test := range map[string]struct {
		locks     time.Time
		gamesOver bool
		expected  PoolState
	}{
		"no lock date":            {time.Time{}, false, PoolStateOpen},
		"locks later":             {future, false, PoolStateOpen},
		"locked":                  {past, false, PoolStateLocked},
		"over after locking":      {past, true, PoolStateFinal},
		"over, but never locked":  {time.Time{}, true, PoolStateFinal},
		"over before the lock is": {future, true, PoolStateFinal},
	} {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			summary := &PoolSummary{Pool: &Pool{locks: test.locks}, GamesOver: test.gamesOver}
			g.Expect(summary.State()).Should(gomega.Equal(test.expected))
		})
	}
}

func TestPoolSummaryJSON(t *testing.T) {
	g := gomega.NewWithT(t)

	encode := func(summary *PoolSummary) map[string]interface{} {
		data, err := json.Marshal(summary.JSON())
		g.Expect(err).Should(gomega.Succeed())
		var decoded map[string]interface{}
		g.Expect(json.Unmarshal(data, &decoded)).Should(gomega.Succeed())
		return decoded
	}

	pool := &Pool{token: "tok", name: "My Pool", gridType: GridTypeStd25}
	date := time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)

	// the pool's own fields stay at the top level
	full := encode(&PoolSummary{Pool: pool, ClaimedSquares: 18, GameCount: 2, GameName: "Bills vs. Dolphins", GameDate: date})
	g.Expect(full).Should(gomega.HaveKeyWithValue("token", "tok"))
	g.Expect(full).Should(gomega.HaveKeyWithValue("name", "My Pool"))
	g.Expect(full).Should(gomega.HaveKeyWithValue("state", "open"))
	g.Expect(full).Should(gomega.HaveKeyWithValue("claimedSquares", 18.0))
	g.Expect(full).Should(gomega.HaveKeyWithValue("totalSquares", 25.0))
	g.Expect(full).Should(gomega.HaveKeyWithValue("gameCount", 2.0))
	g.Expect(full["game"]).Should(gomega.Equal(map[string]interface{}{"name": "Bills vs. Dolphins", "eventDate": "2027-01-03T00:00:00Z"}))

	noDate := encode(&PoolSummary{Pool: pool, GameName: "Week 1"})
	g.Expect(noDate["game"]).Should(gomega.Equal(map[string]interface{}{"name": "Week 1", "eventDate": nil}))

	noGame := encode(&PoolSummary{Pool: pool})
	g.Expect(noGame).Should(gomega.HaveKeyWithValue("game", gomega.BeNil()))
}

func TestPoolSummariesNoPools(t *testing.T) {
	g := gomega.NewWithT(t)

	// there's nothing to look up, so the database isn't used
	summaries, err := New(nil).PoolSummaries(context.Background(), nil)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(summaries).Should(gomega.HaveLen(0))
}

func TestPoolSummaries(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	today := calendarDate(time.Now())
	day := func(days int) time.Time { return today.AddDate(0, 0, days) }

	user, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	team := &SportsTeam{ID: "test-summary-" + randString(), League: SportsLeagueNFL, Name: "Bills", FullName: "Buffalo Bills", Abbreviation: "BUF"}
	g.Expect(m.UpsertSportsTeam(ctx, nil, team)).Should(gomega.Succeed())

	newEvent := func(status SportsEventStatus) *int64 {
		e := m.NewSportsEvent()
		e.ESPNID = "test-summary-event-" + randString()
		e.League = SportsLeagueNFL
		e.HomeTeamID = team.ID
		e.AwayTeamID = team.ID
		e.EventDate = time.Now()
		e.Season = 2026
		e.Status = status
		g.Expect(m.UpsertSportsEvent(ctx, nil, e)).Should(gomega.Succeed())
		return &e.ID
	}

	type game struct {
		home    string
		date    time.Time
		event   *int64
		deleted bool
	}

	// newPool sets up the pool's default grid as the first game and adds the rest
	newPool := func(games ...game) *Pool {
		pool, err := m.NewPool(ctx, user.ID, "Summary Pool", GridTypeStd25, "summary-password", NumberSetConfigStandard)
		g.Expect(err).Should(gomega.Succeed())
		for i, game := range games {
			grid := pool.NewGrid()
			if i == 0 {
				grid, err = pool.DefaultGrid(ctx)
				g.Expect(err).Should(gomega.Succeed())
			}
			grid.SetHomeTeamName(game.home)
			grid.SetEventDate(game.date)
			grid.SetBDLEventID(game.event)
			g.Expect(grid.Save(ctx)).Should(gomega.Succeed())
			if game.deleted {
				grid.SetState(Deleted)
				g.Expect(grid.Save(ctx)).Should(gomega.Succeed())
			}
		}
		return pool
	}

	final, inProgress := newEvent(SportsEventStatusFinal), newEvent(SportsEventStatusInProgress)

	tests := []struct {
		name  string
		pool  *Pool
		game  string
		date  time.Time
		state PoolState
		count int
	}{
		{"new pool", newPool(), "", time.Time{}, PoolStateOpen, 1},
		{"unlinked game today", newPool(game{home: "A", date: day(0)}), "A", day(0), PoolStateOpen, 1},
		{"unlinked game yesterday", newPool(game{home: "A", date: day(-1)}), "A", day(-1), PoolStateFinal, 1},
		{"named game with no date", newPool(game{home: "A"}), "A", time.Time{}, PoolStateOpen, 1},
		{"linked game that ended today", newPool(game{home: "A", date: day(0), event: final}), "A", day(0), PoolStateFinal, 1},
		{"linked game running past midnight", newPool(game{home: "A", date: day(-1), event: inProgress}), "A", day(-1), PoolStateOpen, 1},
		{"next of several games", newPool(game{home: "A", date: day(-7)}, game{home: "C", date: day(9)}, game{home: "B", date: day(2)}), "B", day(2), PoolStateOpen, 3},
		{"game not set up yet comes last", newPool(game{home: "A", date: day(-7)}, game{}, game{home: "B", date: day(2)}), "B", day(2), PoolStateOpen, 3},
		{"last of several finished games", newPool(game{home: "A", date: day(-14)}, game{home: "C", date: day(-1)}, game{home: "B", date: day(-7)}), "C", day(-1), PoolStateFinal, 3},
		{"deleted games are ignored", newPool(game{home: "A", date: day(-1)}, game{home: "B", date: day(5), deleted: true}), "A", day(-1), PoolStateFinal, 1},
	}

	claimedPool := tests[1].pool
	for squareID, state := range map[int]PoolSquareState{1: PoolSquareStateClaimed, 2: PoolSquareStatePaidPartial, 3: PoolSquareStatePaidFull} {
		_, err := getDB().ExecContext(ctx, "UPDATE pool_squares SET state = $1 WHERE pool_id = $2 AND square_id = $3", state, claimedPool.id, squareID)
		g.Expect(err).Should(gomega.Succeed())
	}

	pools := make([]*Pool, len(tests))
	for i, test := range tests {
		pools[i] = test.pool
	}

	summaries, err := m.PoolSummaries(ctx, pools)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(summaries).Should(gomega.HaveLen(len(tests)))

	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			g := gomega.NewWithT(t)

			name := ""
			if test.game != "" {
				name = "Away Team vs. " + test.game
			}

			summary := summaries[i]
			g.Expect(summary.Pool).Should(gomega.BeIdenticalTo(test.pool))
			g.Expect(summary.GameName).Should(gomega.Equal(name))
			g.Expect(summary.GameDate.Equal(test.date)).Should(gomega.BeTrue(), summary.GameDate.String())
			g.Expect(summary.State()).Should(gomega.Equal(test.state))

			g.Expect(summary.GameCount).Should(gomega.Equal(test.count))

			claimed := 0
			if test.pool == claimedPool {
				claimed = 3
			}
			g.Expect(summary.ClaimedSquares).Should(gomega.Equal(claimed))
		})
	}
}
