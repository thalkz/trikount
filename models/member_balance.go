package models

import (
	"math"

	"github.com/thalkz/trikount/format"
)

type MemberBalance struct {
	Member
	Spent           float64
	NoTransferSpent float64
	Paid            float64
}

func (t MemberBalance) String() string {
	return t.Name
}

func (b MemberBalance) Balance() float64 {
	return b.Paid - b.Spent
}

func (b MemberBalance) FormattedBalance() string {
	return format.ToSignedEuro(b.Balance())
}

func (b MemberBalance) FormattedSpent() string {
	return format.ToEuro(b.Spent)
}

func (b MemberBalance) FormattedNoTransferSpent() string {
	return format.ToEuro(b.NoTransferSpent)
}

func (b MemberBalance) FormattedPaid() string {
	return format.ToEuro(b.Paid)
}

func (b MemberBalance) BalanceBarPercent(maxAbs float64) float64 {
	if maxAbs < 0.01 {
		return 0
	}
	pct := (math.Abs(b.Balance()) / maxAbs) * 100
	if pct > 100 {
		return 100
	}
	if pct > 0 && pct < 4 {
		return 4
	}
	return pct
}
