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
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/onsi/gomega"
)

var numberSetColumns = []string{"id", "grid_id", "set_type", "home_numbers", "away_numbers", "manual_draw", "created", "modified"}

func TestGridAnyNumbersDrawn(t *testing.T) {
	t.Run("legacy numbers count without querying the sets", func(t *testing.T) {
		g := gomega.NewWithT(t)
		db, mock, err := sqlmock.New()
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		defer db.Close()

		grid := &Grid{model: New(db), id: 7, homeNumbers: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, awayNumbers: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}}

		drawn, err := grid.AnyNumbersDrawn(context.Background())
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		g.Expect(drawn).Should(gomega.BeTrue())
		g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
	})

	t.Run("any stored set counts whatever its type", func(t *testing.T) {
		g := gomega.NewWithT(t)
		db, mock, err := sqlmock.New()
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		defer db.Close()

		now := time.Now()
		mock.ExpectQuery("SELECT .+ FROM grid_number_sets WHERE grid_id = \\$1").
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows(numberSetColumns).
				AddRow(int64(1), int64(7), "q1", "{0,1,2,3,4,5,6,7,8,9}", "{9,8,7,6,5,4,3,2,1,0}", false, now, now))

		grid := &Grid{model: New(db), id: 7}

		drawn, err := grid.AnyNumbersDrawn(context.Background())
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		g.Expect(drawn).Should(gomega.BeTrue())
		g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
	})

	t.Run("no legacy numbers and no sets", func(t *testing.T) {
		g := gomega.NewWithT(t)
		db, mock, err := sqlmock.New()
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		defer db.Close()

		mock.ExpectQuery("SELECT .+ FROM grid_number_sets WHERE grid_id = \\$1").
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows(numberSetColumns))

		grid := &Grid{model: New(db), id: 7}

		drawn, err := grid.AnyNumbersDrawn(context.Background())
		g.Expect(err).ShouldNot(gomega.HaveOccurred())
		g.Expect(drawn).Should(gomega.BeFalse())
		g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
	})
}

// A failed insert used to leave the transaction open: the deferred rollback
// checked an err that the loop's `if err :=` statements shadowed.
func TestGridDrawAllNumbersRollsBackWhenASetFailsToSave(t *testing.T) {
	insertErr := errors.New(`pq: duplicate key value violates unique constraint "grid_number_sets_grid_id_set_type_key"`)

	draws := map[string]func(*Grid) error{
		"random": func(grid *Grid) error {
			return grid.DrawAllNumbersRandom(context.Background(), GridTypeStd100, NumberSetConfig123F)
		},
		"manual": func(grid *Grid) error {
			sets := map[NumberSetType]NumberSetInput{}
			for _, setType := range []NumberSetType{NumberSetTypeQ1, NumberSetTypeQ2, NumberSetTypeQ3, NumberSetTypeFinal} {
				sets[setType] = NumberSetInput{
					HomeNumbers: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9},
					AwayNumbers: []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
				}
			}
			return grid.DrawAllNumbersManual(context.Background(), GridTypeStd100, NumberSetConfig123F, sets)
		},
	}

	for name, draw := range draws {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			db, mock, err := sqlmock.New()
			g.Expect(err).ShouldNot(gomega.HaveOccurred())
			defer db.Close()

			mock.ExpectBegin()
			mock.ExpectQuery("INSERT INTO grid_number_sets").WillReturnError(insertErr)
			mock.ExpectRollback()

			grid := &Grid{model: New(db), id: 7}

			err = draw(grid)
			g.Expect(err).Should(gomega.MatchError(gomega.ContainSubstring("saving number set q1")))
			g.Expect(grid.NumberSets()).Should(gomega.BeNil())
			g.Expect(mock.ExpectationsWereMet()).Should(gomega.Succeed())
		})
	}
}
