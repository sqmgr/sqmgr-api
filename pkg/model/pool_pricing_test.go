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
	"encoding/json"
	"os"
	"testing"

	"github.com/onsi/gomega"
)

func TestSetPricing(t *testing.T) {
	g := gomega.NewWithT(t)

	pool := &Pool{}
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(0)))
	g.Expect(pool.Payouts()).Should(gomega.BeEmpty())

	g.Expect(pool.SetPricing(1000, Payouts{NumberSetTypeQ1: 10000, NumberSetTypeHalf: 0, NumberSetTypeFinal: 50000})).Should(gomega.Succeed())
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(1000)))
	g.Expect(pool.Payouts()).Should(gomega.Equal(Payouts{NumberSetTypeQ1: 10000, NumberSetTypeFinal: 50000}), "a payout of 0 is left out")

	// A caller can't change the pool through what it got
	pool.Payouts()[NumberSetTypeQ1] = 1
	g.Expect(pool.Payouts()[NumberSetTypeQ1]).Should(gomega.Equal(int64(10000)))

	for name, set := range map[string]func() error{
		"negative price":  func() error { return pool.SetPricing(-1, nil) },
		"price too high":  func() error { return pool.SetPricing(MaxPoolAmount+1, nil) },
		"negative payout": func() error { return pool.SetPricing(5, Payouts{NumberSetTypeQ1: -1}) },
		"payout too high": func() error { return pool.SetPricing(5, Payouts{NumberSetTypeQ1: MaxPoolAmount + 1}) },
		"unknown period":  func() error { return pool.SetPricing(5, Payouts{"overtime": 1}) },
		"every period":    func() error { return pool.SetPricing(5, Payouts{NumberSetTypeAll: 1}) },
	} {
		g.Expect(set()).ShouldNot(gomega.Succeed(), name)
	}
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(1000)), "an error changes nothing")

	g.Expect(pool.SetPricing(0, nil)).Should(gomega.Succeed())
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(0)))
	g.Expect(pool.Payouts()).Should(gomega.BeEmpty())
}

func TestSetGamePayouts(t *testing.T) {
	g := gomega.NewWithT(t)

	pool := &Pool{}
	g.Expect(pool.GamePayouts()).Should(gomega.BeEmpty())

	g.Expect(pool.SetGamePayouts(GamePayouts{
		7: {NumberSetTypeQ1: 0, NumberSetTypeFinal: 50000},
		8: {NumberSetTypeFinal: 0},
	})).Should(gomega.Succeed())
	want := GamePayouts{7: {NumberSetTypeFinal: 50000}, 8: {}}
	g.Expect(pool.GamePayouts()).Should(gomega.Equal(want), "a game that pays nothing is kept")

	// A caller can't change the pool through what it got
	pool.GamePayouts()[7][NumberSetTypeFinal] = 1
	g.Expect(pool.GamePayouts()).Should(gomega.Equal(want))

	g.Expect(pool.SetGamePayouts(GamePayouts{7: {NumberSetTypeFinal: -1}})).Should(gomega.MatchError(ErrInvalidPoolAmount))
	g.Expect(pool.SetGamePayouts(GamePayouts{7: {"overtime": 1}})).ShouldNot(gomega.Succeed())
	g.Expect(pool.GamePayouts()).Should(gomega.Equal(want), "an error changes nothing")

	g.Expect(pool.SetGamePayouts(nil)).Should(gomega.Succeed())
	g.Expect(pool.GamePayouts()).Should(gomega.BeEmpty())
}

func TestPoolJSON_Pricing(t *testing.T) {
	g := gomega.NewWithT(t)

	// The front-end offers pricing when it sees payouts, so it's always there
	data, err := json.Marshal((&Pool{}).JSON())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(string(data)).Should(gomega.ContainSubstring(`"squarePrice":0,"payouts":{},"gamePayouts":{}`))
}

func TestPoolPricing_Saved(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	user, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())
	pool, err := m.NewPool(ctx, user.ID, "Test for Pricing", GridTypeStd100, "my-password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(0)))
	g.Expect(pool.Payouts()).Should(gomega.BeEmpty())

	payouts := Payouts{NumberSetTypeHalf: 25000, NumberSetTypeFinal: 75000}
	gamePayouts := GamePayouts{7: {NumberSetTypeFinal: 90000}, 8: {}}
	g.Expect(pool.SetPricing(1050, payouts)).Should(gomega.Succeed())
	g.Expect(pool.SetGamePayouts(gamePayouts)).Should(gomega.Succeed())
	g.Expect(pool.Save(ctx)).Should(gomega.Succeed())

	pool, err = m.PoolByToken(ctx, pool.Token())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(1050)))
	g.Expect(pool.Payouts()).Should(gomega.Equal(payouts))
	g.Expect(pool.GamePayouts()).Should(gomega.Equal(gamePayouts))

	g.Expect(pool.SetPricing(0, nil)).Should(gomega.Succeed())
	g.Expect(pool.Save(ctx)).Should(gomega.Succeed())
	pool, err = m.PoolByToken(ctx, pool.Token())
	g.Expect(err).Should(gomega.Succeed())
	g.Expect(pool.SquarePrice()).Should(gomega.Equal(int64(0)))
	g.Expect(pool.Payouts()).Should(gomega.BeEmpty())
}
