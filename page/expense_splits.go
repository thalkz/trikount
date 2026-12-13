package page

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/thalkz/trikount/models"
)

func parseFloatInput(raw string) (float64, error) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if cleaned == "" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number %q", raw)
	}
	return v, nil
}

func parseExpenseSplits(c *gin.Context, members []*models.Member, amount float64) ([]models.ExpenseSplit, string, error) {
	splitType := strings.TrimSpace(c.PostForm("split_type"))
	if splitType == "" {
		splitType = models.SplitTypeEqual
	}

	var splits []models.ExpenseSplit
	switch splitType {
	case models.SplitTypeEqual:
		for _, member := range members {
			if c.PostForm(fmt.Sprintf("%v", member.Id)) == "on" {
				splits = append(splits, models.ExpenseSplit{
					Member: *member,
					Weight: 1.0,
				})
			}
		}
		if len(splits) == 0 {
			return nil, "", fmt.Errorf("cannot save an expense without participants")
		}
		return splits, models.SplitTypeEqual, nil

	case models.SplitTypeShares:
		for _, member := range members {
			val, err := parseFloatInput(c.PostForm(fmt.Sprintf("share_%v", member.Id)))
			if err != nil {
				return nil, "", fmt.Errorf("invalid share for %s: %w", member.Name, err)
			}
			if val < 0 {
				return nil, "", fmt.Errorf("share for %s cannot be negative", member.Name)
			}
			if val > 0 {
				splits = append(splits, models.ExpenseSplit{
					Member: *member,
					Weight: val,
				})
			}
		}
		if len(splits) == 0 {
			return nil, "", fmt.Errorf("cannot save an expense without participants")
		}
		return splits, models.SplitTypeShares, nil

	case models.SplitTypeExact:
		sum := 0.0
		for _, member := range members {
			val, err := parseFloatInput(c.PostForm(fmt.Sprintf("exact_%v", member.Id)))
			if err != nil {
				return nil, "", fmt.Errorf("invalid amount for %s: %w", member.Name, err)
			}
			if val < 0 {
				return nil, "", fmt.Errorf("amount for %s cannot be negative", member.Name)
			}
			if val > 0 {
				sum += val
				splits = append(splits, models.ExpenseSplit{
					Member: *member,
					Weight: val,
				})
			}
		}
		if len(splits) == 0 {
			return nil, "", fmt.Errorf("cannot save an expense without participants")
		}
		if math.Abs(sum-amount) > 0.015 {
			return nil, "", fmt.Errorf("la somme des montants (%.2f€) doit être égale au montant total (%.2f€)", sum, amount)
		}
		return splits, models.SplitTypeExact, nil

	default:
		return nil, "", fmt.Errorf("unsupported split type: %q", splitType)
	}
}
