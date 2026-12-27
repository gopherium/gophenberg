// SPDX-License-Identifier: Apache-2.0

package publichtml

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The names of the blocks whose figure takes a style.
const (
	imageBlockName   = "image"
	galleryBlockName = "gallery"
)

// The caption positions the editor offers.
const (
	captionOverlay = "overlay"
	captionOutside = "outside"
)

// styledFigureMarkers are the texts that tell content may hold a figure to style.
var styledFigureMarkers = []string{`"captionPosition"`, nestedImagesClass}

// pixelSizePattern matches a whole size in pixels.
var pixelSizePattern = regexp.MustCompile(`^(?:\d*\.)?\d+px$`)

// declarations is CSS a style attribute carries.
type declarations string

// blockComment is a comment that opens or closes a block.
type blockComment struct {
	name       string
	attributes string
	isClosing  bool
	isVoid     bool
}

// openBlock is a block whose closing delimiter is still to come.
type openBlock struct {
	name        string
	attributes  map[string]any
	figure      *html.Token
	figureIndex int
	hasCaption  bool
}

// figureStyler collects the pieces of content and styles the figure of each Image and Gallery block.
type figureStyler struct {
	pieces     []string
	openBlocks []openBlock
}

// figureStyledContent returns content whose Image and Gallery figures carry their caption position and layout.
func figureStyledContent(content string) string {
	if !slices.ContainsFunc(styledFigureMarkers, func(marker string) bool { return strings.Contains(content, marker) }) {
		return content
	}
	var styler figureStyler
	tokens := html.NewTokenizer(strings.NewReader(content))
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		raw := string(tokens.Raw())
		styler.pieces = append(styler.pieces, raw)
		switch kind {
		case html.CommentToken:
			styler.readComment(raw)
		case html.StartTagToken:
			styler.readStartTag(tokens.Token())
		}
	}
	for len(styler.openBlocks) > 0 {
		styler.closeInnermostBlock()
	}
	return strings.Join(styler.pieces, "")
}

// readComment opens or closes a block when the raw comment is a delimiter.
func (s *figureStyler) readComment(raw string) {
	parts := blockDelimiter.FindStringSubmatch(raw)
	if parts == nil || parts[0] != raw {
		return
	}
	comment := blockComment{
		isClosing:  parts[1] != "",
		name:       strings.TrimPrefix(parts[2], "core/"),
		attributes: parts[3],
		isVoid:     parts[4] != "",
	}
	switch {
	case comment.isClosing:
		s.closeInnermostBlock()
	case !comment.isVoid:
		s.openBlocks = append(s.openBlocks, openBlock{name: comment.name, attributes: comment.imageOrGalleryAttributes()})
	}
}

// imageOrGalleryAttributes returns the attributes of an Image or Gallery block, none for another block or bad JSON.
func (c blockComment) imageOrGalleryAttributes() map[string]any {
	if c.name != imageBlockName && c.name != galleryBlockName {
		return nil
	}
	var attributes map[string]any
	if json.Unmarshal([]byte(c.attributes), &attributes) != nil {
		return nil
	}
	return attributes
}

// readStartTag records the first figure and the caption of the innermost open block.
func (s *figureStyler) readStartTag(tag html.Token) {
	if len(s.openBlocks) == 0 {
		return
	}
	block := &s.openBlocks[len(s.openBlocks)-1]
	switch {
	case tag.DataAtom == atom.Figcaption:
		block.hasCaption = true
	case tag.DataAtom == atom.Figure && block.figure == nil:
		block.figure, block.figureIndex = &tag, len(s.pieces)-1
	}
}

// closeInnermostBlock styles the figure of the innermost open block and drops the block.
func (s *figureStyler) closeInnermostBlock() {
	lastIndex := len(s.openBlocks) - 1
	if lastIndex < 0 {
		return
	}
	block := s.openBlocks[lastIndex]
	s.openBlocks = s.openBlocks[:lastIndex]
	if block.figure == nil {
		return
	}
	layoutType := block.galleryLayoutType()
	style := s.captionStyle(block)
	if layoutType == gridLayout {
		style += block.gridColumnsStyle()
	}
	if style != "" || layoutType != "" {
		s.pieces[block.figureIndex] = styledTag(*block.figure, galleryLayoutClasses(layoutType), style)
	}
}

// captionStyle returns the declarations a block's figure needs for its caption position, empty for none.
func (s *figureStyler) captionStyle(block openBlock) declarations {
	position := block.attributes["captionPosition"]
	switch {
	case block.name == galleryBlockName && position == captionOutside && hasClass(*block.figure, nestedImagesClass):
		return "--wp--gallery-caption-position:outside;"
	case block.name != imageBlockName || !block.hasCaption:
		return ""
	case position == captionOutside:
		return "--wp--image-caption-position:outside;"
	case position == captionOverlay:
		return "--wp--image-caption-position:overlay;position:relative;" + s.overlaySizeStyle(block)
	}
	return ""
}

// overlaySizeStyle returns the declaration keeping an overlay as wide as its picture, empty when the layout does.
func (s *figureStyler) overlaySizeStyle(block openBlock) declarations {
	width := pixelSize(block.attributes["width"])
	switch {
	case s.isSizedByLayout(block):
		return ""
	case width != "":
		return declarations("--wp--image-caption-width:" + width + ";")
	case block.hasNamedSize(), pixelSize(block.attributes["height"]) != "":
		return "--wp--image-caption-display:grid;"
	}
	return ""
}

// isSizedByLayout reports whether an image's gallery, alignment or shape sets how wide its caption is.
func (s *figureStyler) isSizedByLayout(block openBlock) bool {
	align := block.attributes["align"]
	return align == "wide" || align == "full" ||
		hasClass(*block.figure, "has-custom-border") || hasClass(*block.figure, "is-style-rounded") ||
		slices.ContainsFunc(s.openBlocks, func(ancestor openBlock) bool { return ancestor.name == galleryBlockName })
}

// hasNamedSize reports whether an image takes its width from one of the sizes the library made.
func (b openBlock) hasNamedSize() bool {
	sizeSlug, _ := b.attributes["sizeSlug"].(string)
	width, _ := b.attributes["width"].(string)
	return sizeSlug != "" && (width == "" || width == "auto")
}

// pixelSize returns a block attribute that is a size in pixels, and an empty string for anything else.
func pixelSize(attribute any) string {
	size, _ := attribute.(string)
	return pixelSizePattern.FindString(size)
}

// hasClass reports whether a tag carries a class.
func hasClass(tag html.Token, class string) bool {
	return slices.ContainsFunc(tag.Attr, func(attribute html.Attribute) bool {
		return attribute.Key == "class" && slices.Contains(strings.Fields(attribute.Val), class)
	})
}

// styledTag returns a tag as markup, with the classes it lacks and the declarations before the ones it has.
func styledTag(tag html.Token, classes []string, style declarations) string {
	for _, class := range classes {
		if !hasClass(tag, class) {
			*attributeValue(&tag, "class") += " " + class
		}
	}
	if style != "" {
		value := attributeValue(&tag, "style")
		*value = string(style) + *value
	}
	return tag.String()
}

// attributeValue returns the place of an attribute's value in a tag, adding an empty attribute when it has none.
func attributeValue(tag *html.Token, key string) *string {
	index := slices.IndexFunc(tag.Attr, func(attribute html.Attribute) bool { return attribute.Key == key })
	if index < 0 {
		index = len(tag.Attr)
		tag.Attr = append(tag.Attr, html.Attribute{Key: key})
	}
	return &tag.Attr[index].Val
}
