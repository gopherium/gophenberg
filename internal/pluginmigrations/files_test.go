// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"strings"
	"testing"
)

func TestFilesAreNewWhenTheyComeOnTopOfTheOnesThatRan(t *testing.T) {
	t.Parallel()

	bothFiles := map[string]string{"00001_create_items.sql": createItemsSQL, "00002_index_titles.sql": indexTitlesSQL}

	for name, tc := range map[string]struct {
		textByName  map[string]string
		versionText string
		want        bool
	}{
		"no file and nothing ran":             {nil, "", false},
		"files and nothing ran":               {bothFiles, "", true},
		"files and a record no version wrote": {bothFiles, "7", true},
		"a file above the ones that ran":      {bothFiles, createItemsVersion, true},
		"the files that ran":                  {bothFiles, indexTitlesVersion, false},
		"fewer files than ran": {map[string]string{"00001_create_items.sql": createItemsSQL},
			indexTitlesVersion, false},
		"a file that ran and changed": {
			map[string]string{"00001_create_items.sql": createTagsSQL, "00002_index_titles.sql": indexTitlesSQL},
			createItemsVersion, false,
		},
		"a file numbered below one that ran": {
			map[string]string{"00000_create_tags.sql": createTagsSQL, "00001_create_items.sql": createItemsSQL,
				"00002_index_titles.sql": indexTitlesSQL}, createItemsVersion, false,
		},
		"a file that ran under another name and other line ends": {
			map[string]string{"1_items.sql": strings.ReplaceAll(createItemsSQL, "\n", "\r\n"), "2_titles.sql": indexTitlesSQL},
			createItemsVersion, true,
		},
		"a name with no number beside the files that ran": {
			map[string]string{"00001_create_items.sql": createItemsSQL, "_draft.sql": createTagsSQL}, createItemsVersion, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := FilesOf(tc.textByName).HasNewFilesSince(tc.versionText); got != tc.want {
				t.Errorf("HasNewFilesSince(%q) = %t, want %t", tc.versionText, got, tc.want)
			}
		})
	}
}

func TestFilesAreOlderWhenTheLastOneThatRanIsGone(t *testing.T) {
	t.Parallel()

	firstFile := map[string]string{"00001_create_items.sql": createItemsSQL}

	for name, tc := range map[string]struct {
		textByName  map[string]string
		versionText string
		want        bool
	}{
		"no file and nothing ran":             {nil, "", false},
		"no file and one ran":                 {nil, createItemsVersion, true},
		"files and a record no version wrote": {firstFile, "7", false},
		"the file that ran":                   {firstFile, createItemsVersion, false},
		"the first of two that ran":           {firstFile, indexTitlesVersion, true},
		"a changed first of two that ran": {
			map[string]string{"00001_create_items.sql": createTagsSQL}, indexTitlesVersion, true,
		},
		"a changed file with the last number": {
			map[string]string{"00002_index_titles.sql": createTagsSQL}, indexTitlesVersion, false,
		},
	} {
		if got := FilesOf(tc.textByName).AreOlderThan(tc.versionText); got != tc.want {
			t.Errorf("%s: AreOlderThan(%q) = %t, want %t", name, tc.versionText, got, tc.want)
		}
	}
}
