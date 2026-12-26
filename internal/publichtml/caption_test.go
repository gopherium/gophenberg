// SPDX-License-Identifier: Apache-2.0

package publichtml_test

import (
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/publichtml"
)

// captionedPicture is the inside of an Image block's figure, a picture and its caption.
const captionedPicture = `<img src="https://example.com/photo.jpg" alt="A photo"/>` +
	`<figcaption class="wp-element-caption">A caption</figcaption>`

// imageBlock returns an Image block with the attributes, whose figure tag carries figureAttributes.
func imageBlock(attributes, figureAttributes string) string {
	return `<!-- wp:image ` + attributes + ` --><figure ` + figureAttributes + `>` + captionedPicture +
		`</figure><!-- /wp:image -->`
}

// galleryBlock returns a Gallery block with the attributes, whose figure tag carries figureAttributes.
func galleryBlock(attributes, figureAttributes, images string) string {
	return `<!-- wp:gallery ` + attributes + ` --><figure ` + figureAttributes + `>` + images +
		`</figure><!-- /wp:gallery -->`
}

func TestSanitizeStylesTheCaptionPositionOfAnImage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		attributes string
		style      string
	}{
		{
			name:       "outside",
			attributes: `{"sizeSlug":"large","captionPosition":"outside"}`,
			style:      "--wp--image-caption-position:outside;",
		},
		{
			name:       "overlay on a picture of a named size",
			attributes: `{"sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-display:grid;",
		},
		{
			name:       "overlay on a named size with an automatic width",
			attributes: `{"width":"auto","sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-display:grid;",
		},
		{
			name:       "overlay on a named size with an empty width",
			attributes: `{"width":"","sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-display:grid;",
		},
		{
			name:       "overlay on a width in pixels",
			attributes: `{"width":"300px","sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-width:300px;",
		},
		{
			name:       "overlay on a width with a fraction of a pixel",
			attributes: `{"width":"300.5px","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-width:300.5px;",
		},
		{
			name:       "overlay on a height in pixels",
			attributes: `{"height":"200px","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-display:grid;",
		},
		{
			name:       "overlay with no size at all",
			attributes: `{"captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;",
		},
		{
			name:       "overlay on a width in percent",
			attributes: `{"width":"50%","sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;",
		},
		{
			name:       "overlay on a width stored as a number",
			attributes: `{"width":300,"sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;--wp--image-caption-display:grid;",
		},
		{
			name:       "overlay on a width carrying another declaration",
			attributes: `{"width":"300px;background:red","sizeSlug":"large","captionPosition":"overlay"}`,
			style:      "--wp--image-caption-position:overlay;position:relative;",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(imageBlock(tc.attributes, `class="wp-block-image"`))

			want := imageBlock(tc.attributes, `class="wp-block-image" style="`+tc.style+`"`)
			if got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeLeavesTheCaptionSizeOfAnImageToItsLayout(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		attributes string
		class      string
	}{
		{
			name:       "overlay on a wide picture",
			attributes: `{"align":"wide","sizeSlug":"large","captionPosition":"overlay"}`,
		},
		{
			name:       "overlay on a full width picture",
			attributes: `{"align":"full","sizeSlug":"large","captionPosition":"overlay"}`,
		},
		{
			name:       "overlay on a picture with a border",
			attributes: `{"sizeSlug":"large","captionPosition":"overlay"}`,
			class:      " has-custom-border",
		},
		{
			name:       "overlay on a rounded picture",
			attributes: `{"sizeSlug":"large","captionPosition":"overlay"}`,
			class:      " is-style-rounded",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			figureClass := `class="wp-block-image` + tc.class + `"`

			got := publichtml.Sanitize(imageBlock(tc.attributes, figureClass))

			want := imageBlock(tc.attributes,
				figureClass+` style="--wp--image-caption-position:overlay;position:relative;"`)
			if got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeStylesTheCaptionPositionOfAGallery(t *testing.T) {
	t.Parallel()

	image := imageBlock(`{"sizeSlug":"large"}`, `class="wp-block-image"`)
	attributes := `{"linkTo":"none","captionPosition":"outside"}`

	got := publichtml.Sanitize(galleryBlock(attributes, `class="wp-block-gallery has-nested-images"`, image+image))

	want := galleryBlock(attributes,
		`class="wp-block-gallery has-nested-images" style="--wp--gallery-caption-position:outside;"`, image+image)
	if got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeLeavesTheCaptionSizeOfAGalleryImageToTheGallery(t *testing.T) {
	t.Parallel()

	attributes := `{"sizeSlug":"large","captionPosition":"overlay"}`
	gallery := func(figureAttributes string) string {
		return galleryBlock(`{"linkTo":"none"}`, `class="wp-block-gallery has-nested-images"`,
			imageBlock(attributes, figureAttributes))
	}

	got := publichtml.Sanitize(gallery(`class="wp-block-image"`))

	want := gallery(`class="wp-block-image" style="--wp--image-caption-position:overlay;position:relative;"`)
	if got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizePutsTheCaptionStyleBeforeTheStyleAFigureHas(t *testing.T) {
	t.Parallel()

	attributes := `{"captionPosition":"outside"}`

	got := publichtml.Sanitize(imageBlock(attributes, `style="margin-top:20px" class="wp-block-image"`))

	want := imageBlock(attributes, `style="--wp--image-caption-position:outside;margin-top:20px" class="wp-block-image"`)
	if got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeStylesOnlyTheFigureOfTheBlockNamingAPosition(t *testing.T) {
	t.Parallel()

	const outsideStyle = ` style="--wp--image-caption-position:outside;"`
	page := func(style string) string {
		return imageBlock(`{"sizeSlug":"large"}`, `class="wp-block-image"`) +
			`<!-- wp:group --><div class="wp-block-group">` +
			`<!-- wp:core/image {"captionPosition":"outside"} --><div class="wp-block-image">` +
			`<figure class="aligncenter"` + style + `>` + captionedPicture + `</figure></div><!-- /wp:core/image -->` +
			`</div><!-- /wp:group -->` +
			imageBlock(`{"sizeSlug":"large"}`, `class="wp-block-image"`)
	}

	got := publichtml.Sanitize(page(""))

	if want := page(outsideStyle); got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeStylesAFigureStandingAfterAnotherComment(t *testing.T) {
	t.Parallel()

	got := publichtml.Sanitize(`<!-- wp:image {"captionPosition":"outside"} --><!-- a note --><figure>` +
		captionedPicture + `</figure><!-- /wp:image -->`)

	want := `<!-- wp:image {"captionPosition":"outside"} --><figure style="--wp--image-caption-position:outside;">` +
		captionedPicture + `</figure><!-- /wp:image -->`
	if got != want {
		t.Errorf("Sanitize() = %q, want %q", got, want)
	}
}

func TestSanitizeStylesTheCaptionPositionOfABlockWithoutItsClosingDelimiter(t *testing.T) {
	t.Parallel()

	const (
		outsideImageStyle   = ` style="--wp--image-caption-position:outside;"`
		outsideGalleryStyle = ` style="--wp--gallery-caption-position:outside;"`
	)
	openImage := func(style string) string {
		return `<!-- wp:image {"captionPosition":"outside"} --><figure` + style + `>` + captionedPicture + `</figure>`
	}
	cases := []struct {
		name    string
		content func(imageStyle, galleryStyle string) string
	}{
		{
			name:    "at the end of the content",
			content: func(imageStyle, _ string) string { return openImage(imageStyle) },
		},
		{
			name:    "closed under another name",
			content: func(imageStyle, _ string) string { return openImage(imageStyle) + `<!-- /wp:paragraph -->` },
		},
		{
			name: "inside a gallery that has one",
			content: func(imageStyle, galleryStyle string) string {
				return galleryBlock(`{"captionPosition":"outside"}`, `class="has-nested-images"`+galleryStyle,
					openImage(imageStyle))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(tc.content("", ""))

			if want := tc.content(outsideImageStyle, outsideGalleryStyle); got != want {
				t.Errorf("Sanitize() = %q, want %q", got, want)
			}
		})
	}
}

func TestSanitizeWritesNoCaptionStyle(t *testing.T) {
	t.Parallel()

	const figure = `<figure class="wp-block-image">` + captionedPicture + `</figure>`
	cases := []struct {
		name    string
		content string
	}{
		{
			name: "for an image without a caption",
			content: `<!-- wp:image {"captionPosition":"overlay"} --><figure class="wp-block-image">` +
				`<img src="https://example.com/photo.jpg" alt=""/></figure><!-- /wp:image -->`,
		},
		{
			name:    "for an image without a figure",
			content: `<!-- wp:image {"captionPosition":"overlay"} --><figcaption>A caption</figcaption><!-- /wp:image -->`,
		},
		{
			name:    "for a position no editor offers",
			content: imageBlock(`{"captionPosition":"above;color:red"}`, `class="wp-block-image"`),
		},
		{
			name:    "for a position that is not text",
			content: imageBlock(`{"captionPosition":["overlay"]}`, `class="wp-block-image"`),
		},
		{
			name:    "for attributes that are not JSON",
			content: imageBlock(`{"captionPosition":"overlay",}`, `class="wp-block-image"`),
		},
		{
			name:    "for the position a gallery has by default",
			content: galleryBlock(`{"captionPosition":"overlay"}`, `class="has-nested-images"`, figure),
		},
		{
			name:    "for a gallery of the old kind",
			content: galleryBlock(`{"captionPosition":"outside"}`, `class="wp-block-gallery"`, figure),
		},
		{
			name: "on the figure of an image when the gallery has none",
			content: `<!-- wp:gallery {"captionPosition":"outside"} -->` +
				imageBlock(`{"sizeSlug":"large"}`, `class="has-nested-images"`) + `<!-- /wp:gallery -->`,
		},
		{
			name:    "for a block of a plugin",
			content: `<!-- wp:my-plugin/image {"captionPosition":"overlay"} -->` + figure + `<!-- /wp:my-plugin/image -->`,
		},
		{
			name:    "for a block that holds nothing",
			content: `<!-- wp:image {"captionPosition":"overlay"} /-->` + figure,
		},
		{
			name:    "for a delimiter standing inside a longer comment",
			content: `<!-- <!-- wp:image {"captionPosition":"overlay"} -->` + figure + `<!-- /wp:image -->`,
		},
		{
			name:    "for a closing delimiter alone",
			content: `<p>"captionPosition"</p>` + figure + `<!-- /wp:image -->`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(tc.content)

			if strings.Contains(got, "style=") {
				t.Errorf("Sanitize() = %q, want no style written", got)
			}
		})
	}
}

func TestRenderKeepsTheCaptionStyle(t *testing.T) {
	t.Parallel()

	got := string(publichtml.Render(imageBlock(`{"captionPosition":"outside"}`, `class="wp-block-image"`)))

	want := `<figure class="wp-block-image" style="--wp--image-caption-position:outside;">` +
		captionedPicture + `</figure>`
	if got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
}
