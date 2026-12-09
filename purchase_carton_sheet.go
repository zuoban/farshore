package main

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

const cartonPrintSheet = "A5 箱唛"

// Excel caps a single row at 409 pt; a portrait A5 page is about 595 pt.
// A blank row between two-row pages makes them independent print areas.
func cartonPrintRow(index int) int { return 3*index + 1 }

func formatCartonPrintSheet(book *excelize.File, count int) error {
	if _, err := book.NewSheet(cartonPrintSheet); err != nil {
		return err
	}
	if err := book.SetSheetView(cartonPrintSheet, 0, &excelize.ViewOptions{ShowGridLines: new(false)}); err != nil {
		return err
	}
	if err := book.SetColWidth(cartonPrintSheet, "A", "A", 80); err != nil {
		return err
	}
	if err := book.SetSheetProps(cartonPrintSheet, &excelize.SheetPropsOptions{FitToPage: new(true)}); err != nil {
		return err
	}
	if err := book.SetPageLayout(cartonPrintSheet, &excelize.PageLayoutOptions{
		Size: new(11), Orientation: new("portrait"), FitToWidth: new(1), FitToHeight: new(1),
	}); err != nil {
		return err
	}
	// The artwork already has a 9 mm safe inset. Let the printer account for
	// any non-printable edges, rather than adding Excel's default inch margins.
	zero := 0.0
	if err := book.SetPageMargins(cartonPrintSheet, &excelize.PageLayoutMarginsOptions{
		Left: &zero, Right: &zero, Top: &zero, Bottom: &zero, Header: &zero, Footer: &zero,
		Horizontally: new(true), Vertically: new(true),
	}); err != nil {
		return err
	}
	var areas strings.Builder
	const halfPagePoints = cartonHeightMM * 72 / 25.4 / 2
	for i := range count {
		row := cartonPrintRow(i)
		for r := row; r <= row+1; r++ {
			if err := book.SetRowHeight(cartonPrintSheet, r, halfPagePoints); err != nil {
				return err
			}
		}
		if i != 0 {
			areas.WriteByte(',')
		}
		fmt.Fprintf(&areas, "'%s'!$A$%d:$A$%d", cartonPrintSheet, row, row+1)
	}
	return book.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Area", Scope: cartonPrintSheet, RefersTo: areas.String(),
	})
}
