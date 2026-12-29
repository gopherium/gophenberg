// SPDX-License-Identifier: Apache-2.0

package publichtml_test

import (
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/publichtml"
)

func TestSanitizeKeepsTheVideoAndAudioOfABlock(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
	}{
		{
			name: "video with captions",
			content: `<!-- wp:video {"id":7} --><figure class="wp-block-video">` +
				`<video controls="" src="/media/harbor.mp4" width="640" height="360" style="aspect-ratio:auto 640 / 360">` +
				`<track src="/media/harbor.vtt" kind="captions" srclang="en" label="English" default=""/></video>` +
				`<figcaption class="wp-element-caption">The harbor</figcaption></figure><!-- /wp:video -->`,
		},
		{
			name: "video that starts by itself",
			content: `<!-- wp:video --><figure class="wp-block-video"><video autoplay="" loop="" muted="" ` +
				`poster="https://example.com/harbor.jpg" preload="none" src="https://example.com/harbor.webm" ` +
				`playsinline=""></video></figure><!-- /wp:video -->`,
		},
		{
			name: "audio",
			content: `<!-- wp:audio --><figure class="wp-block-audio"><audio controls="controls" ` +
				`src="/media/waves.mp3" autoplay="" loop="" preload="auto"></audio></figure><!-- /wp:audio -->`,
		},
		{
			name: "cover with a video behind it",
			content: `<!-- wp:cover --><div class="wp-block-cover"><video class="wp-block-cover__video-background" ` +
				`autoplay="" muted="" loop="" playsinline="" src="/media/harbor.mp4" poster="/media/harbor.jpg"></video>` +
				`<div class="wp-block-cover__inner-container"></div></div><!-- /wp:cover -->`,
		},
		{
			name: "media and text with a video",
			content: `<!-- wp:media-text --><div class="wp-block-media-text"><figure class="wp-block-media-text__media">` +
				`<video controls="" src="/media/harbor.mp4"></video></figure>` +
				`<div class="wp-block-media-text__content"></div></div><!-- /wp:media-text -->`,
		},
		{
			name: "video with its files in source elements",
			content: `<!-- wp:html --><video controls="">` +
				`<source src="/media/harbor.webm" type="video/webm" media="(min-width: 800px)"/>` +
				`<source src="https://example.com/harbor.mp4" type="video/mp4"/>` +
				`<a href="/media/harbor.mp4">Download the harbor</a></video><!-- /wp:html -->`,
		},
		{
			name: "audio with its file in a source element",
			content: `<!-- wp:html --><audio controls=""><source src="/media/waves.mp3" type="audio/mpeg"/>` +
				`</audio><!-- /wp:html -->`,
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

func TestSanitizeKeepsThePostersABrowserFetches(t *testing.T) {
	t.Parallel()

	posters := []string{
		"/media/harbor.jpg",
		"harbor.jpg",
		"/media/harbor.jpg?size=16:9",
		"http://example.com/harbor.jpg",
		"HTTPS://example.com/harbor.jpg",
		"//example.com/harbor.jpg",
		" https://example.com/harbor.jpg",
	}
	for _, poster := range posters {
		content := `<!-- wp:video --><video poster="` + poster + `"></video><!-- /wp:video -->`

		got := publichtml.Sanitize(content)

		if got != content {
			t.Errorf("Sanitize() = %q, want it byte stable at %q", got, content)
		}
	}
}

func TestSanitizeStripsScriptableVideoAndAudio(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		content      string
		strippedText string
	}{
		{
			name:         "event handler of a video",
			content:      `<video src="/media/harbor.mp4" onplay="steal()"></video>`,
			strippedText: "onplay",
		},
		{
			name:         "event handler of an audio",
			content:      `<audio src="/media/waves.mp3" onerror="steal()"></audio>`,
			strippedText: "onerror",
		},
		{
			name:         "javascript video",
			content:      `<video src="javascript:steal()"></video>`,
			strippedText: "steal()",
		},
		{
			name:         "javascript audio",
			content:      `<audio src="javascript:steal()"></audio>`,
			strippedText: "steal()",
		},
		{
			name:         "javascript track",
			content:      `<video src="/media/harbor.mp4"><track src="javascript:steal()"/></video>`,
			strippedText: "steal()",
		},
		{
			name:         "javascript source",
			content:      `<video><source src=" JavaScript:steal()" type="video/mp4"/></video>`,
			strippedText: "steal()",
		},
		{
			name:         "data source",
			content:      `<audio><source src="data:audio/mpeg;base64,AAAA" type="audio/mpeg"/></audio>`,
			strippedText: "data:",
		},
		{
			name:         "javascript poster",
			content:      `<video src="/media/harbor.mp4" poster=" JavaScript:steal()"></video>`,
			strippedText: "steal()",
		},
		{
			name:         "data poster",
			content:      `<video src="/media/harbor.mp4" poster="data:image/svg+xml,x"></video>`,
			strippedText: "data:",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := publichtml.Sanitize(tc.content)

			if strings.Contains(got, tc.strippedText) {
				t.Errorf("Sanitize() = %q, want %q stripped", got, tc.strippedText)
			}
		})
	}
}
