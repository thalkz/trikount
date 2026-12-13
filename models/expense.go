package models

import (
	"fmt"
	"strconv"
	"time"

	"github.com/thalkz/trikount/format"
)

const (
	SplitTypeEqual  = "equal"
	SplitTypeShares = "shares"
	SplitTypeExact  = "exact"
)

type ExpenseSplit struct {
	Member Member
	Weight float64
}

type Expense struct {
	Id         int
	Title      string
	Amount     float64
	PaidBy     Member
	SpentBy    []*Member
	Splits     []*ExpenseSplit
	SplitType  string
	CreatedAt  time.Time
	IsTransfer bool
}

func (e Expense) EffectiveSplitType() string {
	switch e.SplitType {
	case SplitTypeShares, SplitTypeExact:
		return e.SplitType
	default:
		return SplitTypeEqual
	}
}

func (e Expense) SplitLabel() string {
	switch e.EffectiveSplitType() {
	case SplitTypeShares:
		return "Par parts"
	case SplitTypeExact:
		return "Montants exacts"
	default:
		return "Parts égales"
	}
}

func (e Expense) TotalWeight() float64 {
	total := 0.0
	for _, s := range e.Splits {
		total += s.Weight
	}
	if total == 0 && len(e.SpentBy) > 0 {
		return float64(len(e.SpentBy))
	}
	return total
}

func (e Expense) SplitAmount(weight float64) float64 {
	total := e.TotalWeight()
	if total <= 0 {
		return 0
	}
	return e.Amount * weight / total
}

func (e Expense) FormattedSplitAmount(weight float64) string {
	return format.ToEuro(e.SplitAmount(weight))
}

func (e Expense) AmountPerMember() float64 {
	if len(e.SpentBy) == 0 {
		return 0
	}
	return float64(e.Amount) / float64(len(e.SpentBy))
}

func (e Expense) FormattedAmountPerMember() string {
	return format.ToEuro(e.AmountPerMember())
}

func (e Expense) FormattedAmount() string {
	return format.ToEuro(e.Amount)
}

func (e Expense) FormattedTimeAgo() string {
	return format.FormatDateFrench(e.CreatedAt)
}

func (e Expense) HasSpent(id int) bool {
	for _, s := range e.Splits {
		if s.Member.Id == id && s.Weight > 0 {
			return true
		}
	}
	for _, member := range e.SpentBy {
		if member.Id == id {
			return true
		}
	}
	return false
}

func (e Expense) MemberWeight(id int) float64 {
	for _, s := range e.Splits {
		if s.Member.Id == id {
			return s.Weight
		}
	}
	for _, member := range e.SpentBy {
		if member.Id == id {
			return 1
		}
	}
	return 0
}

func (e Expense) MemberShareValue(id int) string {
	w := e.MemberWeight(id)
	if w <= 0 {
		return "0"
	}
	if e.EffectiveSplitType() == SplitTypeExact {
		// When converting an exact expense to shares, default active members to 1 share
		return "1"
	}
	return FormatWeight(w)
}

func (e Expense) MemberExactValue(id int) string {
	if e.EffectiveSplitType() != SplitTypeExact {
		return ""
	}
	w := e.MemberWeight(id)
	if w <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f", w)
}

func FormatWeight(w float64) string {
	return strconv.FormatFloat(w, 'f', -1, 64)
}

func (e Expense) FormatShareLabel(w float64) string {
	formatted := FormatWeight(w)
	if w == 1 {
		return formatted + " part"
	}
	return formatted + " parts"
}

func (e Expense) HtmlDate() string {
	return e.CreatedAt.Format(time.DateOnly)
}

func (e Expense) HasCreationDate() bool {
	return e.CreatedAt.Year() > 1
}
