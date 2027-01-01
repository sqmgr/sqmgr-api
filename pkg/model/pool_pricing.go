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
	"errors"
	"fmt"
)

// MaxPoolAmount is the largest square price or payout, in cents
const MaxPoolAmount = 100_000_000

// ErrInvalidPoolAmount is returned for a square price or payout that is out of range
var ErrInvalidPoolAmount = errors.New("amounts must be between $0 and $1,000,000")

// Payouts is what each period pays, in cents
type Payouts map[NumberSetType]int64

// GamePayouts has the payouts of each game that doesn't pay what the rest of the
// pool does, by grid ID
type GamePayouts map[int64]Payouts

// payoutPeriods are the periods that a payout can be set for
var payoutPeriods = map[NumberSetType]bool{
	NumberSetTypeQ1:    true,
	NumberSetTypeQ2:    true,
	NumberSetTypeQ3:    true,
	NumberSetTypeQ4:    true,
	NumberSetTypeHalf:  true,
	NumberSetTypeFinal: true,
}

// SquarePrice returns what a square costs in cents, or 0 if that isn't set
func (p *Pool) SquarePrice() int64 {
	return p.squarePrice
}

// Payouts returns what each period pays in the games without payouts of their own.
// Periods without a payout are left out.
func (p *Pool) Payouts() Payouts {
	return p.payouts.clone()
}

// GamePayouts returns the payouts of the games that have their own
func (p *Pool) GamePayouts() GamePayouts {
	gamePayouts := make(GamePayouts, len(p.gamePayouts))
	for gridID, payouts := range p.gamePayouts {
		gamePayouts[gridID] = payouts.clone()
	}

	return gamePayouts
}

// clone returns a copy, which is never nil
func (p Payouts) clone() Payouts {
	payouts := make(Payouts, len(p))
	for period, amount := range p {
		payouts[period] = amount
	}

	return payouts
}

// cleaned returns a copy without the periods that pay nothing, or an error when
// something in it can't be saved
func (p Payouts) cleaned() (Payouts, error) {
	payouts := make(Payouts, len(p))
	for period, amount := range p {
		if !payoutPeriods[period] {
			return nil, fmt.Errorf("invalid payout period: %q", period)
		}
		if amount < 0 || amount > MaxPoolAmount {
			return nil, ErrInvalidPoolAmount
		}
		if amount > 0 {
			payouts[period] = amount
		}
	}

	return payouts, nil
}

// SetPricing sets what a square costs and what each period pays, in cents. An
// amount of 0 clears it. Nothing is changed when an error is returned.
func (p *Pool) SetPricing(squarePrice int64, payouts Payouts) error {
	if squarePrice < 0 || squarePrice > MaxPoolAmount {
		return ErrInvalidPoolAmount
	}

	cleaned, err := payouts.cleaned()
	if err != nil {
		return err
	}

	p.squarePrice = squarePrice
	p.payouts = cleaned
	return nil
}

// SetGamePayouts replaces the payouts of the games that have their own. A game
// without an entry pays what the pool does, and one with an empty entry pays
// nothing. Nothing is changed when an error is returned.
func (p *Pool) SetGamePayouts(gamePayouts GamePayouts) error {
	cleaned := make(GamePayouts, len(gamePayouts))
	for gridID, payouts := range gamePayouts {
		var err error
		if cleaned[gridID], err = payouts.cleaned(); err != nil {
			return err
		}
	}

	p.gamePayouts = cleaned
	return nil
}
