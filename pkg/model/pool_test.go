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

package model

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/onsi/gomega"
	"github.com/synacor/argon2id"
)

var db *sql.DB

func getDB() *sql.DB {
	if db != nil {
		return db
	}

	dsn := "sslmode=disable user=postgres database=integration"
	if env := os.Getenv("SQMGR_CONF_DSN"); env != "" {
		dsn = env
	}

	var err error
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		panic(err)
	}
	if err := db.Ping(); err != nil {
		panic(err)
	}

	return db
}

func TestNewToken(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())

	token1, err := m.NewToken()
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(token1).ShouldNot(gomega.Equal(""))

	token2, err := m.NewToken()
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(token2).ShouldNot(gomega.Equal(token1))
}

func TestPool(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())

	user, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(context.Background(), user.ID, "My Pool", GridTypeStd100, "my-other-unique-password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool).ShouldNot(gomega.BeNil())

	grid, err := pool.DefaultGrid(context.Background())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(grid.Name()).Should(gomega.Equal("Away Team vs. Home Team"))

	g.Expect(pool.CheckID()).Should(gomega.Equal(0))
	g.Expect(pool.Archived()).Should(gomega.BeFalse())
	g.Expect(pool.id).Should(gomega.BeNumerically(">", 0))
	g.Expect(pool.userID).Should(gomega.Equal(user.ID))
	g.Expect(pool.token).Should(gomega.MatchRegexp(`^[A-Za-z0-9_-]{8}\z`))
	g.Expect(pool.name).Should(gomega.Equal("My Pool"))
	g.Expect(pool.passwordHash).ShouldNot(gomega.Equal("my-other-unique-password"))
	g.Expect(argon2id.Compare(pool.passwordHash, "my-other-unique-password")).Should(gomega.Succeed())
	g.Expect(pool.OpenAccessOnLock()).Should(gomega.BeFalse())

	originalPasswordHash := pool.passwordHash
	g.Expect(pool.SetPassword("my-other-unique-password")).Should(gomega.Succeed())
	g.Expect(pool.passwordHash).ShouldNot(gomega.Equal(originalPasswordHash))

	pool.name = "Different Name"
	pool.gridType = GridTypeStd25

	pool.IncrementCheckID()
	pool.SetArchived(true)
	pool.SetOpenAccessOnLock(true)

	err = pool.Save(context.Background())
	g.Expect(err).Should(gomega.Succeed())

	pool2, err := m.PoolByID(pool.id)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool2).ShouldNot(gomega.BeNil())

	g.Expect(pool2.name).Should(gomega.Equal("Different Name"))
	g.Expect(pool2.gridType).Should(gomega.Equal(GridTypeStd25))
	g.Expect(pool2.CheckID()).Should(gomega.Equal(1))
	g.Expect(pool2.Archived()).Should(gomega.BeTrue())
	g.Expect(pool2.OpenAccessOnLock()).Should(gomega.BeTrue())

	pool3, err := m.PoolByToken(context.Background(), pool2.token)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool3).ShouldNot(gomega.BeNil())
	g.Expect(pool3).Should(gomega.Equal(pool2))
}

func TestNewGridInvalidGridType(t *testing.T) {
	g := gomega.NewGomegaWithT(t)

	m := New(nil)
	s, err := m.NewPool(context.Background(), 1, "my name", GridType("invalid"), "my password", NumberSetConfigStandard)
	g.Expect(s).Should(gomega.BeNil())
	g.Expect(err).Should(gomega.MatchError(ErrInvalidGridType))
}

func TestGridCollections(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())

	user, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(context.Background(), user.ID, "Test for Collection", GridTypeStd100, "my-other-unique-password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool).ShouldNot(gomega.BeNil())

	user2, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	collection, err := m.PoolsJoinedByUserID(context.Background(), user.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(collection)).Should(gomega.Equal(0))

	collection, err = m.PoolsJoinedByUserID(context.Background(), user2.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(collection)).Should(gomega.Equal(0))

	g.Expect(user2.JoinPool(context.Background(), pool)).Should(gomega.Succeed())
	collection, err = m.PoolsJoinedByUserID(context.Background(), user2.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(collection)).Should(gomega.Equal(1))

	collection, err = m.PoolsOwnedByUserID(context.Background(), user.ID, PoolStatusActive, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(collection)).Should(gomega.Equal(1))

	collection, err = m.PoolsOwnedByUserID(context.Background(), user2.ID, PoolStatusActive, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(collection)).Should(gomega.Equal(0))
}

func TestGridCollectionPagination(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())

	user1, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	user2, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	for i := 0; i < 30; i++ {
		pool, err := m.NewPool(context.Background(), user1.ID, randString(), GridTypeStd100, "my-other-unique-password", NumberSetConfigStandard)
		g.Expect(err).Should(gomega.Succeed())

		if i < 20 {
			g.Expect(user2.JoinPool(context.Background(), pool)).Should(gomega.Succeed())
		}
	}

	count, err := m.PoolsOwnedByUserIDCount(context.Background(), user1.ID, PoolStatusActive, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(30)))

	count, err = m.PoolsOwnedByUserIDCount(context.Background(), user2.ID, PoolStatusActive, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(0)))

	count, err = m.PoolsJoinedByUserIDCount(context.Background(), user1.ID, PoolStatusAll, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(0)))

	count, err = m.PoolsJoinedByUserIDCount(context.Background(), user2.ID, PoolStatusAll, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(20)))

}

func TestAccessors(t *testing.T) {
	g := gomega.NewGomegaWithT(t)

	created := time.Now()
	modified := time.Now()

	s := &Pool{
		created:  created,
		modified: modified,
	}

	testMaxLength(g, s.Name, s.SetName, NameMaxLength, "name")

	s.id = 12345
	g.Expect(s.ID()).Should(gomega.Equal(int64(12345)))

	s.token = "my-token"
	g.Expect(s.Token()).Should(gomega.Equal("my-token"))

	s.SetGridType(GridTypeStd25)
	g.Expect(s.GridType()).Should(gomega.Equal(GridTypeStd25))
	g.Expect(s.Created()).Should(gomega.Equal(created))
	g.Expect(s.Modified()).Should(gomega.Equal(modified))

	var err error
	s.passwordHash, err = argon2id.DefaultHashPassword("test")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(s.PasswordIsValid("test")).Should(gomega.BeTrue())
	g.Expect(s.PasswordIsValid("no-match")).Should(gomega.BeFalse())
}

func TestGridSquares(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())

	user, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(context.Background(), user.ID, "Test Pool", GridTypeStd25, "a password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	squares, err := pool.Squares()
	g.Expect(err).Should(gomega.Succeed())

	g.Expect(len(squares)).Should(gomega.Equal(25))

	square := squares[15]
	g.Expect(square.SquareID).Should(gomega.Equal(15))
	g.Expect(square.claimant).Should(gomega.Equal(""))

	square.claimant = "Test User"
	square.State = PoolSquareStateClaimed
	square.SetUserID(user.ID)
	err = square.Save(context.Background(), m.DB, true, PoolSquareLog{
		Note:       "Test Note",
		RemoteAddr: "127.0.0.1",
	})
	g.Expect(err).Should(gomega.Succeed())

	pool.squares = nil // force a fresh fetch
	squares, err = pool.Squares()
	g.Expect(err).Should(gomega.Succeed())

	square = squares[15]
	g.Expect(square.claimant).Should(gomega.Equal("Test User"))

	err = square.Save(context.Background(), m.DB, true, PoolSquareLog{
		Note: "A new note",
	})
	g.Expect(err).Should(gomega.Succeed())

	squares2, err := pool.SquareBySquareID(15)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(squares2.ID).Should(gomega.Equal(square.ID))

	g.Expect(square.LoadLogs(context.Background())).Should(gomega.Succeed())

	g.Expect(len(square.Logs)).Should(gomega.Equal(2))

	g.Expect(square.Logs[0].SquareID()).Should(gomega.Equal(15))
	g.Expect(square.Logs[0].Note).Should(gomega.Equal("A new note"))
	g.Expect(square.Logs[0].RemoteAddr).Should(gomega.Equal(""))
	g.Expect(square.Logs[0].userID).Should(gomega.Equal(user.ID))
	g.Expect(square.Logs[0].Claimant()).Should(gomega.Equal("Test User"))

	g.Expect(square.Logs[1].Note).Should(gomega.Equal("Test Note"))
	g.Expect(square.Logs[1].RemoteAddr).Should(gomega.Equal("127.0.0.1"))
	g.Expect(square.Logs[1].userID).Should(gomega.Equal(user.ID))
	g.Expect(square.Logs[1].Claimant()).Should(gomega.Equal("Test User"))

	logs, err := pool.Logs(context.Background(), 0, 1000)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(logs)).Should(gomega.BeNumerically(">", 0))

	count, err := pool.LogsCount(context.Background())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(len(logs))))

	square.claimant = "New User"
	err = square.Save(context.Background(), m.DB, false, PoolSquareLog{
		Note: "",
	})
	g.Expect(err).Should(gomega.Equal(ErrSquareAlreadyClaimed))
}

func TestLocks(t *testing.T) {
	g := gomega.NewGomegaWithT(t)

	p := &Pool{}
	g.Expect(p.IsLocked()).Should(gomega.BeFalse())
	g.Expect(p.Locks()).Should(gomega.Equal(time.Time{}))
	then := time.Now().Add(time.Minute)
	p.SetLocks(then)
	g.Expect(p.Locks()).Should(gomega.Equal(then))
	g.Expect(p.IsLocked()).Should(gomega.BeFalse())

	p.SetLocks(time.Now().Add(time.Second * -1))
	g.Expect(p.IsLocked()).Should(gomega.BeTrue())
}

func TestArchiving(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())

	user, err := m.GetUser(context.Background(), IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	for i := 0; i < 3; i++ {
		pool, err := m.NewPool(context.Background(), user.ID, "Test", GridTypeStd25, "a-password", NumberSetConfigStandard)
		g.Expect(err).Should(gomega.Succeed())
		g.Expect(pool).ShouldNot(gomega.BeNil())
	}

	pools, err := user.PoolsOwnedByUserID(context.Background(), user.ID, PoolStatusActive, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(pools)).Should(gomega.Equal(3))

	count, err := user.PoolsOwnedByUserIDCount(context.Background(), user.ID, PoolStatusActive, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(3)))

	// set one of the pools as archived

	pools[0].SetArchived(true)
	g.Expect(pools[0].Save(context.Background())).Should(gomega.Succeed())

	//

	pools, err = user.PoolsOwnedByUserID(context.Background(), user.ID, PoolStatusActive, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(pools)).Should(gomega.Equal(2))

	count, err = user.PoolsOwnedByUserIDCount(context.Background(), user.ID, PoolStatusActive, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(2)))

	//

	pools, err = user.PoolsOwnedByUserID(context.Background(), user.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(len(pools)).Should(gomega.Equal(3))

	count, err = user.PoolsOwnedByUserIDCount(context.Background(), user.ID, PoolStatusAll, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(3)))
}

func TestNumberOfSquares(t *testing.T) {
	g := gomega.NewWithT(t)

	p := Pool{gridType: GridTypeStd25}
	g.Expect(p.NumberOfSquares()).Should(gomega.Equal(25))

	p.gridType = GridTypeStd50
	g.Expect(p.NumberOfSquares()).Should(gomega.Equal(50))

	p.gridType = GridTypeStd100
	g.Expect(p.NumberOfSquares()).Should(gomega.Equal(100))

	p.gridType = GridTypeRoll100
	g.Expect(p.NumberOfSquares()).Should(gomega.Equal(100))

	p.gridType = GridTypeStrip10
	g.Expect(p.NumberOfSquares()).Should(gomega.Equal(10))
}

func TestPoolUserID(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	// Create a user
	user, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	// Create a pool owned by this user
	pool, err := m.NewPool(ctx, user.ID, "Test Pool UserID", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	// Verify UserID() returns the owner's ID
	g.Expect(pool.UserID()).Should(gomega.Equal(user.ID))
}

func TestCanChangeNumberSetConfig_NoNumbersDrawn(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	// Create a user
	user, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	// Create a pool with standard config
	pool, err := m.NewPool(ctx, user.ID, "Test CanChange", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	// Without any numbers drawn, should return true
	canChange, err := pool.CanChangeNumberSetConfig(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(canChange).Should(gomega.BeTrue())
}

func TestCanChangeNumberSetConfig_StandardWithNumbersDrawn(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	// Create a user
	user, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	// Create a pool with standard config
	pool, err := m.NewPool(ctx, user.ID, "Test CanChange Standard", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	// Get the default grid and draw numbers
	grid, err := pool.DefaultGrid(ctx)
	g.Expect(err).Should(gomega.Succeed())

	err = grid.SelectRandomNumbers(GridTypeStd100)
	g.Expect(err).Should(gomega.Succeed())

	err = grid.Save(ctx)
	g.Expect(err).Should(gomega.Succeed())

	// Now it should return false since numbers are drawn
	canChange, err := pool.CanChangeNumberSetConfig(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(canChange).Should(gomega.BeFalse())
}

func TestCanChangeNumberSetConfig_MultiSetWithNumbersDrawn(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	// Create a user
	user, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	// Create a pool with multi-set config (123f = 1st, 2nd, 3rd, Final)
	pool, err := m.NewPool(ctx, user.ID, "Test CanChange MultiSet", GridTypeStd100, "password", NumberSetConfig123F)
	g.Expect(err).Should(gomega.Succeed())

	// Get the default grid and draw numbers using multi-set method
	grid, err := pool.DefaultGrid(ctx)
	g.Expect(err).Should(gomega.Succeed())

	err = grid.DrawAllNumbersRandom(ctx, GridTypeStd100, NumberSetConfig123F)
	g.Expect(err).Should(gomega.Succeed())

	// Now it should return false since numbers are drawn
	canChange, err := pool.CanChangeNumberSetConfig(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(canChange).Should(gomega.BeFalse())
}

func TestPoolLinkedSportsEventIDs(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	user, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(ctx, user.ID, "Linked Events Pool", GridTypeStd100, "linked-events-password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	team := &SportsTeam{
		ID:           "test-linked-" + randString(),
		League:       SportsLeagueNFL,
		Name:         "Chiefs",
		FullName:     "Kansas City Chiefs",
		Abbreviation: "KC",
	}
	g.Expect(m.UpsertSportsTeam(ctx, nil, team)).Should(gomega.Succeed())

	newEvent := func() *SportsEvent {
		e := m.NewSportsEvent()
		e.ESPNID = "test-linked-event-" + randString()
		e.League = SportsLeagueNFL
		e.HomeTeamID = team.ID
		e.AwayTeamID = team.ID
		e.EventDate = time.Now().Add(24 * time.Hour)
		e.Season = 2025
		e.Status = SportsEventStatusScheduled
		g.Expect(m.UpsertSportsEvent(ctx, nil, e)).Should(gomega.Succeed())
		return e
	}

	activeEvent := newEvent()
	deletedEvent := newEvent()

	// the pool's default grid isn't linked to an event
	ids, err := pool.LinkedSportsEventIDs(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(ids).Should(gomega.HaveLen(0))

	activeGrid := pool.NewGrid()
	activeGrid.SetBDLEventID(&activeEvent.ID)
	g.Expect(activeGrid.Save(ctx)).Should(gomega.Succeed())

	deletedGrid := pool.NewGrid()
	deletedGrid.SetBDLEventID(&deletedEvent.ID)
	g.Expect(deletedGrid.Save(ctx)).Should(gomega.Succeed())
	deletedGrid.SetState(Deleted)
	g.Expect(deletedGrid.Save(ctx)).Should(gomega.Succeed())

	ids, err = pool.LinkedSportsEventIDs(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(ids).Should(gomega.HaveLen(1))
	g.Expect(ids).Should(gomega.HaveKey(activeEvent.ID))
	g.Expect(ids).ShouldNot(gomega.HaveKey(deletedEvent.ID))
}

func TestPoolUsers(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	owner, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())
	member, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(member.SetEmail(ctx, "member@example.com")).Should(gomega.Succeed())
	guest, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())
	coManager, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())
	outsider, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(ctx, owner.ID, "Test Pool Users", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())
	otherPool, err := m.NewPool(ctx, outsider.ID, "Test Pool Users Other", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	g.Expect(member.JoinPool(ctx, pool)).Should(gomega.Succeed())
	g.Expect(guest.JoinPool(ctx, pool)).Should(gomega.Succeed())
	g.Expect(coManager.JoinPool(ctx, pool)).Should(gomega.Succeed())
	g.Expect(coManager.SetManagerOf(ctx, pool, true)).Should(gomega.Succeed())
	g.Expect(member.JoinPool(ctx, otherPool)).Should(gomega.Succeed())

	users, err := pool.Users(ctx)
	g.Expect(err).Should(gomega.Succeed())

	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
		g.Expect(u.Model).Should(gomega.Equal(m))
	}
	// owner has no pools_users row but is included; outsider is excluded; ordered by id
	g.Expect(ids).Should(gomega.Equal([]int64{owner.ID, member.ID, guest.ID, coManager.ID}))
	g.Expect(users[1].Email).ShouldNot(gomega.BeNil())
	g.Expect(*users[1].Email).Should(gomega.Equal("member@example.com"))
	g.Expect(users[2].Store).Should(gomega.Equal(UserStoreSqMGR))
}

func TestPoolUsers_OwnerOnly(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	owner, err := m.GetUser(ctx, IssuerAuth0, "auth0|"+randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(ctx, owner.ID, "Test Pool Users Owner Only", GridTypeStd100, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	users, err := pool.Users(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(users).Should(gomega.HaveLen(1))
	g.Expect(users[0].ID).Should(gomega.Equal(owner.ID))
}

func TestPoolCollectionsSearch(t *testing.T) {
	ensureIntegration(t)

	g := gomega.NewWithT(t)
	m := New(getDB())

	owner, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	member, err := m.GetUser(context.Background(), IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	// a unique marker keeps this test isolated from pools created by other tests
	marker := randString()
	names := []string{
		"Super Bowl " + marker,
		"SUPER Sunday " + marker,
		"Playoff Party " + marker,
	}

	for _, name := range names {
		pool, err := m.NewPool(context.Background(), owner.ID, name, GridTypeStd100, "search-password", NumberSetConfigStandard)
		g.Expect(err).Should(gomega.Succeed())
		g.Expect(member.JoinPool(context.Background(), pool)).Should(gomega.Succeed())
	}

	// archive one of the matching pools so the archived filter can be checked alongside search
	owned, err := m.PoolsOwnedByUserID(context.Background(), owner.ID, PoolStatusActive, "super sunday "+marker, 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(owned).Should(gomega.HaveLen(1))
	owned[0].SetArchived(true)
	g.Expect(owned[0].Save(context.Background())).Should(gomega.Succeed())

	// owned: empty search returns everything
	owned, err = m.PoolsOwnedByUserID(context.Background(), owner.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(owned).Should(gomega.HaveLen(3))

	count, err := m.PoolsOwnedByUserIDCount(context.Background(), owner.ID, PoolStatusAll, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(3)))

	// owned: search is a case-insensitive substring match
	owned, err = m.PoolsOwnedByUserID(context.Background(), owner.ID, PoolStatusAll, "sUpEr", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(owned).Should(gomega.HaveLen(2))
	for _, p := range owned {
		g.Expect(strings.ToLower(p.Name())).Should(gomega.ContainSubstring("super"))
	}

	count, err = m.PoolsOwnedByUserIDCount(context.Background(), owner.ID, PoolStatusAll, "sUpEr")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(2)))

	// owned: search combines with the archived filter
	owned, err = m.PoolsOwnedByUserID(context.Background(), owner.ID, PoolStatusActive, "super", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(owned).Should(gomega.HaveLen(1))
	g.Expect(owned[0].Name()).Should(gomega.Equal("Super Bowl " + marker))

	count, err = m.PoolsOwnedByUserIDCount(context.Background(), owner.ID, PoolStatusActive, "super")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(1)))

	// owned: no match
	owned, err = m.PoolsOwnedByUserID(context.Background(), owner.ID, PoolStatusAll, "no-such-pool-"+marker, 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(owned).Should(gomega.BeEmpty())

	count, err = m.PoolsOwnedByUserIDCount(context.Background(), owner.ID, PoolStatusAll, "no-such-pool-"+marker)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(0)))

	// joined: empty search returns everything
	joined, err := m.PoolsJoinedByUserID(context.Background(), member.ID, PoolStatusAll, "", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(joined).Should(gomega.HaveLen(3))

	count, err = m.PoolsJoinedByUserIDCount(context.Background(), member.ID, PoolStatusAll, "")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(3)))

	// joined: case-insensitive substring match
	joined, err = m.PoolsJoinedByUserID(context.Background(), member.ID, PoolStatusAll, "PLAYOFF", 0, 10)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(joined).Should(gomega.HaveLen(1))
	g.Expect(joined[0].Name()).Should(gomega.Equal("Playoff Party " + marker))

	count, err = m.PoolsJoinedByUserIDCount(context.Background(), member.ID, PoolStatusAll, "PLAYOFF")
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(1)))

	// owned and joined: each status only returns its own pools
	for status, want := range map[PoolStatus][]string{
		PoolStatusAll:      {"Playoff Party " + marker, "SUPER Sunday " + marker, "Super Bowl " + marker},
		PoolStatusActive:   {"Playoff Party " + marker, "Super Bowl " + marker},
		PoolStatusArchived: {"SUPER Sunday " + marker},
	} {
		owned, err = m.PoolsOwnedByUserID(context.Background(), owner.ID, status, marker, 0, 10)
		g.Expect(err).Should(gomega.Succeed())
		joined, err = m.PoolsJoinedByUserID(context.Background(), member.ID, status, marker, 0, 10)
		g.Expect(err).Should(gomega.Succeed())

		for _, pools := range [][]*Pool{owned, joined} {
			got := make([]string, len(pools))
			for i, p := range pools {
				got[i] = p.Name()
			}
			g.Expect(got).Should(gomega.Equal(want))
		}

		count, err = m.PoolsOwnedByUserIDCount(context.Background(), owner.ID, status, marker)
		g.Expect(err).Should(gomega.Succeed())
		g.Expect(count).Should(gomega.Equal(int64(len(want))))

		count, err = m.PoolsJoinedByUserIDCount(context.Background(), member.ID, status, marker)
		g.Expect(err).Should(gomega.Succeed())
		g.Expect(count).Should(gomega.Equal(int64(len(want))))
	}

	// joined: pagination still applies with a search
	joined, err = m.PoolsJoinedByUserID(context.Background(), member.ID, PoolStatusAll, marker, 1, 1)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(joined).Should(gomega.HaveLen(1))

	count, err = m.PoolsJoinedByUserIDCount(context.Background(), member.ID, PoolStatusAll, marker)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(int64(3)))
}

func TestPoolIsPublic(t *testing.T) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	for name, test := range map[string]struct {
		pool   Pool
		public bool
	}{
		"no password":                        {Pool{}, true},
		"password":                           {Pool{passwordRequired: true}, false},
		"password, locked":                   {Pool{passwordRequired: true, locks: past}, false},
		"password until locked, open":        {Pool{passwordRequired: true, openAccessOnLock: true}, false},
		"password until locked, locks later": {Pool{passwordRequired: true, openAccessOnLock: true, locks: future}, false},
		"password until locked, locked":      {Pool{passwordRequired: true, openAccessOnLock: true, locks: past}, true},
	} {
		t.Run(name, func(t *testing.T) {
			gomega.NewWithT(t).Expect(test.pool.IsPublic()).Should(gomega.Equal(test.public))
		})
	}
}
