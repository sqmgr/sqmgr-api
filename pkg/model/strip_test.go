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
	"errors"
	"os"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/onsi/gomega"
)

var stripNumbers = []int{4, 7, 1, 9, 0, 8, 3, 6, 2, 5}

func TestStripGridType(t *testing.T) {
	g := gomega.NewWithT(t)

	g.Expect(IsValidGridType("strip10")).Should(gomega.Succeed())
	g.Expect(GridTypes()).Should(gomega.ContainElement(GridTypeStrip10))
	g.Expect(GridTypeStrip10.Squares()).Should(gomega.Equal(10))
	g.Expect(GridTypeStrip10.Description()).Should(gomega.Equal("Strip, 10 squares"))

	for _, gridType := range GridTypes() {
		g.Expect(gridType.IsStrip()).Should(gomega.Equal(gridType == GridTypeStrip10), string(gridType))
	}
}

func TestCalculateStripWinningSquare(t *testing.T) {
	g := gomega.NewWithT(t)

	// 24+17=41, and 1 is in the third square
	g.Expect(CalculateStripWinningSquare(24, 17, stripNumbers)).Should(gomega.Equal(3))
	g.Expect(CalculateStripWinningSquare(17, 24, stripNumbers)).Should(gomega.Equal(3))
	g.Expect(CalculateStripWinningSquare(0, 0, stripNumbers)).Should(gomega.Equal(5))
	g.Expect(CalculateStripWinningSquare(118, 112, stripNumbers)).Should(gomega.Equal(5))
	g.Expect(CalculateStripWinningSquare(24, 17, nil)).Should(gomega.Equal(0))
	g.Expect(CalculateStripWinningSquare(24, 17, []int{0, 1})).Should(gomega.Equal(0))
}

func TestGetWinningSquares_Strip(t *testing.T) {
	seven, three, ten, zero, twentyFour, seventeen := 7, 3, 10, 0, 24, 17
	event := &BDLEvent{
		Status: BDLEventStatusFinal,
		HomeQ1: &seven, AwayQ1: &three, // 7-3
		HomeQ2: &ten, AwayQ2: &seven, // 17-10
		HomeQ3: &zero, AwayQ3: &seven, // 17-17
		HomeScore: &twentyFour, AwayScore: &seventeen,
	}

	t.Run("same numbers all game", func(t *testing.T) {
		g := gomega.NewWithT(t)

		result := GetWinningSquares(event, NumberSetConfigStandard, NumberSetConfig123F, GridTypeStrip10, stripNumbers, nil, nil)
		g.Expect(result.Squares).Should(gomega.Equal(map[NumberSetType]int{
			NumberSetTypeQ1:    5, // 10 -> 0
			NumberSetTypeQ2:    2, // 27 -> 7
			NumberSetTypeQ3:    1, // 34 -> 4
			NumberSetTypeFinal: 3, // 41 -> 1
		}))

	})

	t.Run("rotating numbers", func(t *testing.T) {
		g := gomega.NewWithT(t)

		sets := map[NumberSetType]*GridNumberSet{
			NumberSetTypeHalf:  {homeNumbers: stripNumbers},
			NumberSetTypeFinal: {homeNumbers: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		}
		result := GetWinningSquares(event, NumberSetConfigHF, NumberSetConfigHF, GridTypeStrip10, nil, nil, sets)
		g.Expect(result.Squares).Should(gomega.Equal(map[NumberSetType]int{
			NumberSetTypeHalf:  2, // 27 -> 7
			NumberSetTypeFinal: 2, // 41 -> 1
		}))
	})

	t.Run("not drawn yet", func(t *testing.T) {
		g := gomega.NewWithT(t)

		result := GetWinningSquares(event, NumberSetConfigStandard, NumberSetConfigStandard, GridTypeStrip10, nil, nil, nil)
		g.Expect(result.Squares).Should(gomega.BeEmpty())
	})
}

func TestStripNumbers(t *testing.T) {
	t.Run("random draw", func(t *testing.T) {
		g := gomega.NewWithT(t)

		grid := &Grid{}
		g.Expect(grid.SelectRandomNumbers(GridTypeStrip10)).Should(gomega.Succeed())
		g.Expect(grid.HomeNumbers()).Should(gomega.ConsistOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9))
		g.Expect(grid.AwayNumbers()).Should(gomega.BeNil())
		g.Expect(grid.NumbersAreDrawn(NumberSetConfigStandard)).Should(gomega.BeTrue())
		g.Expect(grid.SelectRandomNumbers(GridTypeStrip10)).Should(gomega.Equal(ErrNumbersAlreadyDrawn))
	})

	t.Run("manual draw", func(t *testing.T) {
		g := gomega.NewWithT(t)

		grid := &Grid{}
		g.Expect(grid.SetManualNumbers(GridTypeStrip10, []int{1, 2, 3}, nil)).Should(gomega.Equal(ErrNumbersAreInvalid))
		g.Expect(grid.SetManualNumbers(GridTypeStrip10, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 77}, nil)).Should(gomega.Equal(ErrNumbersAreInvalid))
		g.Expect(grid.SetManualNumbers(GridTypeStrip10, stripNumbers, stripNumbers)).Should(gomega.Equal(ErrNumbersAreInvalid), "a strip has no away numbers")
		g.Expect(grid.SetManualNumbers(GridTypeStrip10, stripNumbers, []int{})).Should(gomega.Succeed())
		g.Expect(grid.HomeNumbers()).Should(gomega.Equal(stripNumbers))
		g.Expect(grid.AwayNumbers()).Should(gomega.BeNil())
	})

	t.Run("other grid types still need away numbers", func(t *testing.T) {
		g := gomega.NewWithT(t)

		g.Expect((&Grid{}).SetManualNumbers(GridTypeStd100, stripNumbers, nil)).Should(gomega.Equal(ErrNumbersAreInvalid))
		g.Expect((&GridNumberSet{}).SetNumbers(GridTypeStd100, stripNumbers, nil)).Should(gomega.Equal(ErrNumbersAreInvalid))
	})

	t.Run("number sets", func(t *testing.T) {
		g := gomega.NewWithT(t)

		random := &GridNumberSet{}
		g.Expect(random.SelectRandomNumbers(GridTypeStrip10)).Should(gomega.Succeed())
		g.Expect(random.HomeNumbers()).Should(gomega.HaveLen(10))
		g.Expect(random.AwayNumbers()).Should(gomega.BeNil())
		g.Expect(random.HasNumbers()).Should(gomega.BeTrue())

		manual := &GridNumberSet{}
		g.Expect(manual.SetNumbers(GridTypeStrip10, stripNumbers, nil)).Should(gomega.Succeed())
		g.Expect(manual.SetNumbers(GridTypeStrip10, stripNumbers, nil)).Should(gomega.Equal(ErrNumbersAlreadyDrawn))

		grid := &Grid{numberSets: map[NumberSetType]*GridNumberSet{NumberSetTypeHalf: random}}
		g.Expect(grid.NumbersAreDrawn(NumberSetConfigHF)).Should(gomega.BeFalse())
		grid.numberSets[NumberSetTypeFinal] = manual
		g.Expect(grid.NumbersAreDrawn(NumberSetConfigHF)).Should(gomega.BeTrue())
	})
}

func TestNewPool_Strip(t *testing.T) {
	g := gomega.NewWithT(t)
	db, mock, err := sqlmock.New()
	g.Expect(err).ShouldNot(gomega.HaveOccurred())
	defer db.Close()

	mock.ExpectPrepare("SELECT new_token FROM new_token").
		ExpectQuery().
		WillReturnRows(sqlmock.NewRows([]string{"new_token"}).AddRow(true))
	mock.ExpectQuery("FROM new_pool").
		WithArgs(sqlmock.AnyArg(), int64(1), "Pool", "strip10", sqlmock.AnyArg(), 10, "standard").
		WillReturnError(errors.New("stop here"))

	_, err = New(db).NewPool(context.Background(), 1, "Pool", GridTypeStrip10, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.MatchError(gomega.ContainSubstring("stop here")))
	g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
}

func TestStripPool(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	ctx := context.Background()
	m := New(getDB())

	user, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())

	pool, err := m.NewPool(ctx, user.ID, "Strip Pool", GridTypeStrip10, "password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	squares, err := pool.Squares()
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(squares).Should(gomega.HaveLen(10))

	canChange, err := pool.CanChangeNumberSetConfig(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(canChange).Should(gomega.BeTrue())

	grid, err := pool.DefaultGrid(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(grid.SelectRandomNumbers(pool.GridType())).Should(gomega.Succeed())
	g.Expect(grid.Save(ctx)).Should(gomega.Succeed())

	grid, err = pool.GridByID(ctx, grid.id)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(grid.HomeNumbers()).Should(gomega.HaveLen(10))
	g.Expect(grid.AwayNumbers()).Should(gomega.BeNil())

	canChange, err = pool.CanChangeNumberSetConfig(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(canChange).Should(gomega.BeFalse())

	// Rotating numbers are stored in their own table
	rotating, err := m.NewPool(ctx, user.ID, "Rotating Strip", GridTypeStrip10, "password", NumberSetConfigHF)
	g.Expect(err).Should(gomega.Succeed())
	grid, err = rotating.DefaultGrid(ctx)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(grid.DrawAllNumbersRandom(ctx, rotating.GridType(), NumberSetConfigHF)).Should(gomega.Succeed())
	g.Expect(grid.LoadNumberSets(ctx)).Should(gomega.Succeed())
	g.Expect(grid.NumberSets()).Should(gomega.HaveLen(2))
	g.Expect(grid.NumberSets()[NumberSetTypeHalf].HomeNumbers()).Should(gomega.HaveLen(10))
	g.Expect(grid.NumberSets()[NumberSetTypeHalf].AwayNumbers()).Should(gomega.BeNil())
}
