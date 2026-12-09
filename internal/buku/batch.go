package buku

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func readBatches(ctx context.Context, tx *sql.Tx, p Period) (Report, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH sales AS (
			SELECT batch_reference, SUM(grams) AS sold, SUM(revenue) AS revenue, COUNT(*) AS count
			FROM buku_batch_sales WHERE day<=? GROUP BY batch_reference
		)
		SELECT b.reference,b.day,b.name,b.ingredients,b.oil,b.packaging,b.labour,b.other,b.saleable_grams,b.source,
			COALESCE(s.sold,0),COALESCE(s.revenue,0),COALESCE(s.count,0)
		FROM buku_batches b LEFT JOIN sales s ON s.batch_reference=b.reference
		WHERE b.day BETWEEN ? AND ? ORDER BY b.day,b.reference`, p.Through(), p.From(), p.Through())
	if err != nil {
		return Report{}, err
	}
	defer rows.Close()
	batches := Section{Title: "Costs and sales by batch", Empty: "No production batches in this period."}
	var costTotal int64
	var withSales int
	for rows.Next() {
		var ref, day, name, source string
		var ingredients, oil, packaging, labour, other, yield, sold, revenue, count int64
		if err := rows.Scan(&ref, &day, &name, &ingredients, &oil, &packaging, &labour, &other, &yield, &source,
			&sold, &revenue, &count); err != nil {
			return Report{}, err
		}
		cost := ingredients + oil + packaging + labour + other
		costTotal += cost
		costPerKg := perKg(cost, yield)
		facts := []Fact{
			{"Ingredients", money(ingredients)}, {"Oil", money(oil)}, {"Packaging", money(packaging)},
			{"Labor", money(labour)}, {"Other batch costs", money(other)},
			{"Total production cost", money(cost)}, {"Saleable output", weight(yield)},
			{"HPP per kg", money(costPerKg)},
		}
		if count == 0 {
			facts = append(facts, Fact{"Actual selling price per kg", missing}, Fact{"Gross profit", missing}, Fact{"Gross margin", missing})
		} else {
			withSales++
			// Allocate unrounded unit cost to actual sales before rounding to rupiah.
			costSold := (cost*sold + yield/2) / yield
			profit := revenue - costSold
			margin := "Undefined (zero turnover)"
			if revenue > 0 {
				rate := (float64(revenue) - float64(cost)*float64(sold)/float64(yield)) / float64(revenue) * 100
				margin = strings.ReplaceAll(fmt.Sprintf("%.2f%%", rate), ".", ",")
			}
			facts = append(facts,
				Fact{"Recorded weight sold", weight(sold)}, Fact{"Recorded actual turnover", money(revenue)},
				Fact{"Actual average selling price per kg", money(perKg(revenue, sold))},
				Fact{"Recorded cost of goods sold", money(costSold)}, Fact{"Recorded gross profit", money(profit)},
				Fact{"Recorded gross margin", margin},
			)
		}
		batches.Rows = append(batches.Rows, Row{
			Label: day + " · " + ref + " · " + name, Value: money(costPerKg) + "/kg", Note: "Production evidence: " + source, Facts: facts,
		})
	}
	if err := rows.Err(); err != nil {
		return Report{}, err
	}
	rows.Close()

	sales := Section{Title: "Batch sales evidence", Empty: "No batch sales evidence through the end of this period."}
	entries, err := tx.QueryContext(ctx, `SELECT s.reference,s.day,s.batch_reference,s.grams,s.revenue,s.source
		FROM buku_batch_sales s JOIN buku_batches b ON b.reference=s.batch_reference
		WHERE b.day BETWEEN ? AND ? AND s.day<=? ORDER BY s.day,s.reference`, p.From(), p.Through(), p.Through())
	if err != nil {
		return Report{}, err
	}
	defer entries.Close()
	for entries.Next() {
		var ref, day, batch, source string
		var sold, revenue int64
		if err := entries.Scan(&ref, &day, &batch, &sold, &revenue, &source); err != nil {
			return Report{}, err
		}
		sales.Rows = append(sales.Rows, Row{Label: day + " · " + ref, Value: money(revenue), Note: "Evidence: " + source,
			Facts: []Fact{{"Batch", batch}, {"Weight sold", weight(sold)}}})
	}
	return Report{
		Description: "Select the production period. Average selling price and margin use sales recorded through the end date. Cost per kg uses all saleable output.",
		Totals: []Fact{
			{"Recorded production cost", amountOrMissing(costTotal, len(batches.Rows) == 0)},
			{"Batches with sales evidence", fmt.Sprintf("%d of %d", withSales, len(batches.Rows))},
		},
		Sections: []Section{batches, sales},
	}, entries.Err()
}

func perKg(amount, grams int64) int64 {
	return amount/grams*1000 + (amount%grams*1000+grams/2)/grams
}

func weight(grams int64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.3f kg", float64(grams)/1000), ".", ",")
}
