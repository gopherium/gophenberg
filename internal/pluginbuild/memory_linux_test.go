// SPDX-License-Identifier: Apache-2.0

package pluginbuild_test

import "testing"

func TestASiteRejectsALinkWithTooLittleFreeMemory(t *testing.T) {
	t.Parallel()

	siteWithoutBuild, siteWithDamagedBuild := newSiteFixture(t), newSiteFixture(t)
	damagedBuild := siteWithDamagedBuild.repository.LinkBuild(siteWithDamagedBuild.layout, events)
	if err := programDamages["no program"](siteWithDamagedBuild.layout.Binary(damagedBuild)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []*siteFixture{siteWithoutBuild, siteWithDamagedBuild} {
		f.env["GOPHENBERG_PLUGIN_LINK_MEMORY_MB"] = "1073741824"

		change, err := f.site().Install(t.Context(), "events")

		wantError(t, err, "a link needs the 1073741824 MB that GOPHENBERG_PLUGIN_LINK_MEMORY_MB names")
		if downloads := f.repository.DownloadedArchives(); change.SiteBuild != nil || len(downloads) > 0 {
			t.Errorf("the rejected change has the build %+v after %q, want none and no download", change.SiteBuild, downloads)
		}
	}
}
