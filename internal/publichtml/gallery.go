// SPDX-License-Identifier: Apache-2.0

package publichtml

import (
	"fmt"
	"regexp"
)

// The layouts the editor offers for the pictures of a gallery.
const (
	flexLayout = "flex"
	gridLayout = "grid"
)

// nestedImagesClass marks the figure of a gallery holding Image blocks.
const nestedImagesClass = "has-nested-images"

// defaultColumnWidth is the least width of a grid column when a gallery sets neither a width nor a number of columns.
const defaultColumnWidth = "12rem"

// galleryGap is the space between the pictures of a gallery.
const galleryGap = "var(--wp--style--unstable-gallery-gap, 1.2rem)"

// columnWidthPattern matches a width in a unit the editor offers for a grid column.
var columnWidthPattern = regexp.MustCompile(`^(?:\d*\.)?\d+(?:px|rem|em)$`)

// galleryLayoutType returns the layout of a gallery's pictures, empty for another block or an unknown layout.
func (b openBlock) galleryLayoutType() string {
	if b.name != galleryBlockName || !hasClass(*b.figure, nestedImagesClass) {
		return ""
	}
	layoutType, _ := b.layout()["type"].(string)
	switch layoutType {
	case "", flexLayout:
		return flexLayout
	case gridLayout:
		return gridLayout
	}
	return ""
}

// layout returns the layout settings of a block, nil when it has none.
func (b openBlock) layout() map[string]any {
	layout, _ := b.attributes["layout"].(map[string]any)
	return layout
}

// gridColumnsStyle returns the declaration sizing the columns of a gallery's grid.
func (b openBlock) gridColumnsStyle() declarations {
	layout := b.layout()
	storedColumnCount, _ := layout["columnCount"].(float64)
	columnCount := int(storedColumnCount)
	columnWidth, _ := layout["minimumColumnWidth"].(string)
	hasColumnWidth := columnWidthPattern.MatchString(columnWidth)
	if columnCount >= 1 && !hasColumnWidth {
		return declarations(fmt.Sprintf("grid-template-columns:repeat(%d, minmax(0, 1fr));", columnCount))
	}
	if !hasColumnWidth {
		columnWidth = defaultColumnWidth
	}
	leastWidth := "min(" + columnWidth + ", 100%)"
	if columnCount >= 1 {
		leastWidth = fmt.Sprintf("max(%s, (100%% - %s * %d) / %d)", leastWidth, galleryGap, columnCount-1, columnCount)
	}
	repetition := "auto-fill"
	if layout["autoFit"] == true {
		repetition = "auto-fit"
	}
	return declarations(fmt.Sprintf("grid-template-columns:repeat(%s, minmax(%s, 1fr));", repetition, leastWidth))
}

// galleryLayoutClasses returns the classes WordPress gives a gallery of a layout, none for an empty type.
func galleryLayoutClasses(layoutType string) []string {
	if layoutType == "" {
		return nil
	}
	return []string{"is-layout-" + layoutType, "wp-block-gallery-is-layout-" + layoutType}
}
