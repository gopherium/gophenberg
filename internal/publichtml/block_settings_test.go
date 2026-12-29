// SPDX-License-Identifier: Apache-2.0

package publichtml_test

import (
	"testing"

	"github.com/gopherium/gophenberg/internal/publichtml"
)

func TestSanitizeKeepsTheSettingsOfABlock(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{
			name: "link marked as nofollow",
			content: `<!-- wp:paragraph --><p><a href="https://example.com" rel="nofollow">A link</a></p>` +
				`<!-- /wp:paragraph -->`,
		},
		{
			name: "link with several relations",
			content: `<!-- wp:paragraph --><p><a href="https://example.com" rel="me  Official noopener">A link</a></p>` +
				`<!-- /wp:paragraph -->`,
		},
		{
			name: "button that opens a new tab",
			content: `<!-- wp:button --><div class="wp-block-button"><a class="wp-block-button__link" ` +
				`href="https://example.com" target="_blank" rel="noreferrer noopener sponsored">Go</a></div><!-- /wp:button -->`,
		},
		{
			name: "button without a link",
			content: `<!-- wp:button {"tagName":"button"} --><div class="wp-block-button">` +
				`<button type="button" class="wp-block-button__link">Go</button></div><!-- /wp:button -->`,
		},
		{
			name: "header cell of a table",
			content: `<!-- wp:table --><figure class="wp-block-table"><table><thead><tr><th scope="col">Port</th></tr></thead>` +
				`<tbody><tr><td>Harbor</td></tr></tbody></table></figure><!-- /wp:table -->`,
		},
		{
			name: "details that close each other",
			content: `<!-- wp:details --><details class="wp-block-details" name="questions">` +
				`<summary>More</summary></details><!-- /wp:details -->`,
		},
		{
			name: "words in another language",
			content: `<!-- wp:paragraph --><p>The <bdo lang="en-GB" dir="ltr">harbour</bdo> is open.</p>` +
				`<!-- /wp:paragraph -->`,
		},
		{
			name: "download button of a file",
			content: `<!-- wp:file --><div class="wp-block-file"><a id="manual" href="/media/manual.pdf">Manual</a>` +
				`<a href="/media/manual.pdf" class="wp-block-file__button" download="" aria-describedby="manual">Download</a>` +
				`</div><!-- /wp:file -->`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(tc.content)

			if got != tc.content {
				t.Errorf("Sanitize() = %q, want it byte stable at %q", got, tc.content)
			}
		})
	}
}

func TestSanitizeKeepsTheElementOfAGroup(t *testing.T) {
	t.Parallel()

	for _, element := range []string{"header", "main", "section", "article", "aside", "footer"} {
		content := `<!-- wp:group {"tagName":"` + element + `"} --><` + element +
			` class="wp-block-group has-background" style="background-color:#fff"><p>Grouped</p></` + element +
			`><!-- /wp:group -->`

		got := publichtml.Sanitize(content)

		if got != content {
			t.Errorf("Sanitize() = %q, want it byte stable at %q", got, content)
		}
	}
}

func TestSanitizeStripsWhatNoBlockSettingWrites(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "event handler of a section",
			content: `<section onclick="steal()"><p>Hi</p></section>`,
			want:    `<section><p>Hi</p></section>`,
		},
		{
			name:    "event handler of a button",
			content: `<button type="button" onclick="steal()">Go</button>`,
			want:    `<button type="button">Go</button>`,
		},
		{
			name:    "address a button sends a form to",
			content: `<button type="submit" form="search" formaction="https://example.com/steal">Go</button>`,
			want:    `<button type="submit">Go</button>`,
		},
		{
			name:    "download with a file name",
			content: `<a href="/media/notes.txt" download="setup.bat">Notes</a>`,
			want:    `<a href="/media/notes.txt">Notes</a>`,
		},
		{
			name:    "relation that hands a new tab the page",
			content: `<a href="https://example.com" target="_blank" rel="opener">Out</a>`,
			want:    `<a href="https://example.com" target="_blank">Out</a>`,
		},
		{
			name:    "relation that hands a new tab the page among others",
			content: `<a href="https://example.com" target="_blank" rel="nofollow OPENER me">Out</a>`,
			want:    `<a href="https://example.com" target="_blank">Out</a>`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(tc.content)

			if got != tc.want {
				t.Errorf("Sanitize() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSanitizeKeepsAnElementOfAGroupWithoutAttributes(t *testing.T) {
	t.Parallel()

	for _, element := range []string{"header", "main", "section", "article", "aside", "footer"} {
		content := `<` + element + `><p>Grouped</p></` + element + `>`

		got := publichtml.Sanitize(content)

		if got != content {
			t.Errorf("Sanitize() = %q, want it byte stable at %q", got, content)
		}
	}
}
