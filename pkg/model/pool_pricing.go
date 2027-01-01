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
	"encoding/json"
	"errors"
	"fmt"
)

// MaxPoolAmount is the largest square price or payout, in cents
const MaxPoolAmount = 100_000_000

// ErrInvalidPoolAmount is returned for a square price or payout that is out of range
var ErrInvalidPoolAmount = errors.New("amounts must be between $0 and $1,000,000")

// Payouts is what each period pays, in cents
type Payouts map[NumberSetType]int64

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

// Payouts returns what each period pays. Periods without a payout are left out.
func (p *Pool) Payouts() Payouts {
	payouts := make(Payouts, len(p.payouts))
	for period, amount := range p.payouts {
		payouts[period] = amount
	}

	return payouts
}

// SetPricing sets what a square costs and what each period pays, in cents. An
// amount of 0 clears it. Nothing is changed when an error is returned.
func (p *Pool) SetPricing(squarePrice int64, payouts Payouts) error {
	if squarePrice < 0 || squarePrice > MaxPoolAmount {
		return ErrInvalidPoolAmount
	}

	cleaned := make(Payouts, len(payouts))
	for period, amount := range payouts {
		if !payoutPeriods[period] {
			return fmt.Errorf("invalid payout period: %q", period)
		}
		if amount < 0 || amount > MaxPoolAmount {
			return ErrInvalidPoolAmount
		}
		if amount > 0 {
			cleaned[period] = amount
		}
	}

	p.squarePrice = squarePrice
	p.payouts = cleaned
	return nil
}

// payoutsJSON returns the payouts the way they are stored
func (p *Pool) payoutsJSON() (string, error) {
	data, err := json.Marshal(p.Payouts())
	if err != nil {
		return "", fmt.Errorf("encoding payouts: %w", err)
	}

	return string(data), nil
}
