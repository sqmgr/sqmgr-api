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

// CalculateWinningSquare finds the square ID that matches the score
// homeNumbers/awayNumbers are the 10-element arrays (index = position, value = number)
// Returns 0 if no match (numbers not drawn or score doesn't match any square)
func CalculateWinningSquare(homeScore, awayScore int, homeNumbers, awayNumbers []int, gridType GridType) int {
	if len(homeNumbers) != 10 || len(awayNumbers) != 10 {
		return 0
	}

	homeDigit := homeScore % 10
	awayDigit := awayScore % 10

	// Find positions where these digits appear
	homePos := -1
	awayPos := -1
	for i, n := range homeNumbers {
		if n == homeDigit {
			homePos = i
			break
		}
	}
	for i, n := range awayNumbers {
		if n == awayDigit {
			awayPos = i
			break
		}
	}

	if homePos == -1 || awayPos == -1 {
		return 0
	}

	// Convert position to square ID based on grid type
	switch gridType {
	case GridTypeStd25:
		// 5x5 grid: each square covers 2x2 positions
		homePos5 := homePos / 2
		awayPos5 := awayPos / 2
		return (awayPos5 * 5) + homePos5 + 1
	case GridTypeStd50:
		// 10x5 grid: each square covers 1 away position, 2 home positions
		homePos5 := homePos / 2
		return (awayPos * 5) + homePos5 + 1
	default:
		// 10x10 grid (std100, roll100)
		return (awayPos * 10) + homePos + 1
	}
}

// CalculateStripWinningSquare finds the square of a strip whose number matches
// the last digit of the two scores added together.
// Returns 0 if no match (numbers not drawn)
func CalculateStripWinningSquare(homeScore, awayScore int, numbers []int) int {
	if len(numbers) != 10 {
		return 0
	}

	digit := (homeScore + awayScore) % 10
	for i, n := range numbers {
		if n == digit {
			return i + 1
		}
	}

	return 0
}

// WinningSquaresResult contains the winning squares for each applicable period
type WinningSquaresResult struct {
	Squares map[NumberSetType]int `json:"squares"`
}

// WinningPeriodInfo contains information about a winning period for a square
type WinningPeriodInfo struct {
	Period       NumberSetType `json:"period"`
	Label        string        `json:"label"`
	HomeScore    int           `json:"homeScore"`
	AwayScore    int           `json:"awayScore"`
	HomeTeamName string        `json:"homeTeamName"`
	AwayTeamName string        `json:"awayTeamName"`
}

// periodMoment orders the moments a period's score is taken: the end of the
// 1st quarter, halftime, the end of the 3rd quarter, and the end of the game.
// Q2 and Half are both scored at halftime; Q4, Final and All at the end of the
// game. Sports played in halves score Half at the end of the first half, which
// ScoreForPeriod already handles, so the order holds for every league.
func periodMoment(setType NumberSetType) int {
	switch setType {
	case NumberSetTypeQ1:
		return 1
	case NumberSetTypeQ2, NumberSetTypeHalf:
		return 2
	case NumberSetTypeQ3:
		return 3
	default:
		return 4
	}
}

// numbersForPeriod returns the drawn numbers in play when period's score is
// taken: the first set of the rotation scored at or after that moment. A grid
// on the "Half, Final" rotation pays its 1st quarter from the half set and its
// 3rd quarter from the final set; one on "1st, 2nd, 3rd, Final" that pays only
// the final uses the final set.
//
// The legacy home/away numbers are used for the "Same" rotation, and as a
// fallback when the matching set was never drawn (grids drawn before number
// rotations existed).
func numbersForPeriod(period NumberSetType, rotation NumberSetConfig, homeNumbers, awayNumbers []int, numberSets map[NumberSetType]*GridNumberSet) ([]int, []int) {
	if rotation == NumberSetConfigStandard {
		return homeNumbers, awayNumbers
	}

	// GetSetTypes lists a rotation's sets in the order they are scored
	for _, setType := range GetSetTypes(rotation) {
		if periodMoment(setType) < periodMoment(period) {
			continue
		}

		if ns, ok := numberSets[setType]; ok && ns.HasNumbers() {
			return ns.HomeNumbers(), ns.AwayNumbers()
		}
		break
	}

	return homeNumbers, awayNumbers
}

// GetWinningSquares returns the winning square for each completed period that
// pays out. The payout config decides which periods pay; the pool's number
// rotation decides which drawn numbers each of those periods is scored with.
// The two can differ: a grid linked to an event keeps the payout config it was
// given, and "Same" numbers with quarterly payouts is a common setup.
//
// A strip's numbers are stored as homeNumbers.
func GetWinningSquares(event *BDLEvent, rotation, payout NumberSetConfig, gridType GridType, homeNumbers, awayNumbers []int, numberSets map[NumberSetType]*GridNumberSet) *WinningSquaresResult {
	result := &WinningSquaresResult{
		Squares: make(map[NumberSetType]int),
	}

	for _, period := range GetSetTypes(payout) {
		// Only include winning squares for completed periods
		if !event.IsPeriodComplete(period) {
			continue
		}

		homeScore, awayScore := event.ScoreForPeriod(period)
		if homeScore == nil || awayScore == nil {
			continue // Score not available yet
		}

		homeNums, awayNums := numbersForPeriod(period, rotation, homeNumbers, awayNumbers, numberSets)

		var squareID int
		if gridType.IsStrip() {
			squareID = CalculateStripWinningSquare(*homeScore, *awayScore, homeNums)
		} else {
			squareID = CalculateWinningSquare(*homeScore, *awayScore, homeNums, awayNums, gridType)
		}
		if squareID > 0 {
			result.Squares[period] = squareID
		}
	}

	return result
}

// GetGridWinningSquares is a convenience method that calculates winning squares for a grid
func (g *Grid) GetGridWinningSquares(event *BDLEvent, rotation, payout NumberSetConfig, gridType GridType) *WinningSquaresResult {
	return GetWinningSquares(event, rotation, payout, gridType, g.HomeNumbers(), g.AwayNumbers(), g.NumberSets())
}

// GetWinningPeriodsForSquare returns the winning period information for a specific square.
// It returns the periods that the square won along with their scores.
func GetWinningPeriodsForSquare(squareID int, winningSquares *WinningSquaresResult, event *BDLEvent, homeTeamName, awayTeamName string) []WinningPeriodInfo {
	if squareID <= 0 || winningSquares == nil || event == nil {
		return nil
	}

	// Define the order for sorting periods
	periodOrder := map[NumberSetType]int{
		NumberSetTypeQ1:    1,
		NumberSetTypeHalf:  2,
		NumberSetTypeQ2:    3,
		NumberSetTypeQ3:    4,
		NumberSetTypeFinal: 5,
		NumberSetTypeAll:   6,
		NumberSetTypeQ4:    7,
	}

	var results []WinningPeriodInfo

	for period, winnerSquareID := range winningSquares.Squares {
		if winnerSquareID == squareID {
			homeScore, awayScore := event.ScoreForPeriod(period)
			if homeScore != nil && awayScore != nil {
				results = append(results, WinningPeriodInfo{
					Period:       period,
					Label:        period.LongLabel(),
					HomeScore:    *homeScore,
					AwayScore:    *awayScore,
					HomeTeamName: homeTeamName,
					AwayTeamName: awayTeamName,
				})
			}
		}
	}

	// Sort results by period order
	for i := 0; i < len(results)-1; i++ {
		for j := i + 1; j < len(results); j++ {
			if periodOrder[results[i].Period] > periodOrder[results[j].Period] {
				results[i], results[j] = results[j], results[i]
			}
		}
	}

	return results
}
