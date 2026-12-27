// SPDX-License-Identifier: Apache-2.0

package publichtml_test

import (
	"testing"

	"github.com/gopherium/gophenberg/internal/publichtml"
)

// The class attributes of a gallery figure, as the editor stores it and as a page lays it out.
const (
	storedGalleryClass = `class="wp-block-gallery has-nested-images"`
	flexGalleryClass   = `class="wp-block-gallery has-nested-images is-layout-flex wp-block-gallery-is-layout-flex"`
	gridGalleryClass   = `class="wp-block-gallery has-nested-images is-layout-grid wp-block-gallery-is-layout-grid"`
)

// uncaptionedImage is an Image block of a gallery, without a caption.
const uncaptionedImage = `<!-- wp:image {"sizeSlug":"large"} --><figure class="wp-block-image">` +
	`<img src="https://example.com/photo.jpg" alt=""/></figure><!-- /wp:image -->`

// defaultGridColumns is how a grid sizes its columns when its gallery chooses nothing.
const defaultGridColumns = "repeat(auto-fill, minmax(min(12rem, 100%), 1fr))"

// gridGalleryBlock returns a Gallery block with the attributes, laid out in a grid of the columns.
func gridGalleryBlock(attributes, columns string) string {
	return galleryBlock(attributes, gridGalleryClass+` style="grid-template-columns:`+columns+`;"`, uncaptionedImage)
}

func TestSanitizeLaysAGalleryOutInRows(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		attributes string
	}{
		{name: "without a layout", attributes: `{"linkTo":"none"}`},
		{name: "with the flex layout", attributes: `{"layout":{"type":"flex"}}`},
		{name: "with a layout naming no type", attributes: `{"layout":{"columnCount":3}}`},
		{name: "with a layout that is not an object", attributes: `{"layout":"grid"}`},
		{name: "with a layout type that is not text", attributes: `{"layout":{"type":2}}`},
		{name: "with attributes that are not JSON", attributes: `{"layout":}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(galleryBlock(tc.attributes, storedGalleryClass, uncaptionedImage))

			if want := galleryBlock(tc.attributes, flexGalleryClass, uncaptionedImage); got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeLaysAGalleryOutInAGrid(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		layout  string
		columns string
	}{
		{
			name:    "with nothing chosen",
			layout:  `{"type":"grid"}`,
			columns: defaultGridColumns,
		},
		{
			name:    "with a column width",
			layout:  `{"type":"grid","minimumColumnWidth":"180.5px"}`,
			columns: "repeat(auto-fill, minmax(min(180.5px, 100%), 1fr))",
		},
		{
			name:    "with a number of columns",
			layout:  `{"type":"grid","columnCount":3}`,
			columns: "repeat(3, minmax(0, 1fr))",
		},
		{
			name:    "with a single column",
			layout:  `{"type":"grid","columnCount":1}`,
			columns: "repeat(1, minmax(0, 1fr))",
		},
		{
			name:    "with a fraction of a column",
			layout:  `{"type":"grid","columnCount":2.9}`,
			columns: "repeat(2, minmax(0, 1fr))",
		},
		{
			name:   "with a column width and a single column",
			layout: `{"type":"grid","columnCount":1,"minimumColumnWidth":"10rem"}`,
			columns: "repeat(auto-fill, minmax(max(min(10rem, 100%), " +
				"(100% - var(--wp--style--unstable-gallery-gap, 1.2rem) * 0) / 1), 1fr))",
		},
		{
			name:   "with a column width and a number of columns",
			layout: `{"type":"grid","columnCount":3,"minimumColumnWidth":"10rem"}`,
			columns: "repeat(auto-fill, minmax(max(min(10rem, 100%), " +
				"(100% - var(--wp--style--unstable-gallery-gap, 1.2rem) * 2) / 3), 1fr))",
		},
		{
			name:    "filling the space",
			layout:  `{"type":"grid","minimumColumnWidth":"8em","autoFit":true}`,
			columns: "repeat(auto-fit, minmax(min(8em, 100%), 1fr))",
		},
		{
			name:    "no longer filling the space",
			layout:  `{"type":"grid","autoFit":false}`,
			columns: defaultGridColumns,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			attributes := `{"layout":` + tc.layout + `}`

			got := publichtml.Sanitize(galleryBlock(attributes, storedGalleryClass, uncaptionedImage))

			if want := gridGalleryBlock(attributes, tc.columns); got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeIgnoresAGridSettingNoEditorOffers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		layout string
	}{
		{name: "a column width before a declaration", layout: `{"type":"grid","minimumColumnWidth":"9rem;top:0"}`},
		{name: "a column width after a declaration", layout: `{"type":"grid","minimumColumnWidth":"top:0;9rem"}`},
		{name: "a column width in another unit", layout: `{"type":"grid","minimumColumnWidth":"40vw"}`},
		{name: "a column width that is not text", layout: `{"type":"grid","minimumColumnWidth":9}`},
		{name: "no columns", layout: `{"type":"grid","columnCount":0}`},
		{name: "a number of columns below zero", layout: `{"type":"grid","columnCount":-3}`},
		{name: "a number of columns that is text", layout: `{"type":"grid","columnCount":"3;color:red"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			attributes := `{"layout":` + tc.layout + `}`

			got := publichtml.Sanitize(galleryBlock(attributes, storedGalleryClass, uncaptionedImage))

			if want := gridGalleryBlock(attributes, defaultGridColumns); got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeLaysOutAGalleryStoredWithoutAttributes(t *testing.T) {
	t.Parallel()

	for _, blockName := range []string{"gallery", "core/gallery"} {
		t.Run("under the name "+blockName, func(t *testing.T) {
			t.Parallel()

			gallery := func(figureAttributes string) string {
				return `<!-- wp:` + blockName + ` --><figure ` + figureAttributes + `>` + uncaptionedImage +
					`</figure><!-- /wp:` + blockName + ` -->`
			}

			got := publichtml.Sanitize(gallery(storedGalleryClass))

			if want := gallery(flexGalleryClass); got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeWritesTheGridAndTheCaptionPositionOfAGallery(t *testing.T) {
	t.Parallel()

	const attributes = `{"captionPosition":"outside","layout":{"type":"grid","columnCount":2}}`

	got := publichtml.Sanitize(galleryBlock(attributes, storedGalleryClass+` style="margin-top:20px"`, uncaptionedImage))

	want := galleryBlock(attributes, gridGalleryClass+` style="--wp--gallery-caption-position:outside;`+
		`grid-template-columns:repeat(2, minmax(0, 1fr));margin-top:20px"`, uncaptionedImage)
	if got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeLeavesTheClassesOfAFigure(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{
			name:    "of a gallery that carries its layout already",
			content: galleryBlock(`{"linkTo":"none"}`, flexGalleryClass, uncaptionedImage),
		},
		{
			name:    "of a gallery of the old kind",
			content: galleryBlock(`{"linkTo":"none"}`, `class="wp-block-gallery columns-3"`, `<ul><li>x</li></ul>`),
		},
		{
			name:    "of a gallery with a layout no gallery offers",
			content: galleryBlock(`{"layout":{"type":"constrained"}}`, storedGalleryClass, uncaptionedImage),
		},
		{
			name:    "of the image when its gallery has no figure",
			content: `<!-- wp:gallery -->` + uncaptionedImage + `<!-- /wp:gallery -->`,
		},
		{
			name:    "of an image standing alone",
			content: `<!-- wp:image --><figure ` + storedGalleryClass + `>` + captionedPicture + `</figure><!-- /wp:image -->`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := publichtml.Sanitize(tc.content); got != tc.content {
				t.Errorf("Sanitize() = %q, want %q", got, tc.content)
			}
		})
	}
}
