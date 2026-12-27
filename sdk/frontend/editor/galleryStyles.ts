// SPDX-License-Identifier: Apache-2.0

/** The rules that lay out the pictures of a Gallery block, in the editor canvas and on a public page. */
export const GALLERY_STYLES = `
	.wp-block-gallery:is(.is-layout-flex, .is-layout-grid) {
		--wp--style--unstable-gallery-gap: var(--wp--style--gallery-gap-default, 1.2rem);
		gap: var(--wp--style--unstable-gallery-gap);
	}
	.wp-block-gallery.is-layout-flex {
		display: flex;
		flex-wrap: wrap;
	}
	.wp-block-gallery.is-layout-grid {
		display: grid;
	}
	.wp-block-gallery:is(.is-layout-flex, .is-layout-grid) > figcaption {
		margin: 0;
	}
`
