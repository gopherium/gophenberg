// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"fmt"

	"github.com/gopherium/framework/pluginkit/wire"
)

// listedHooks is what the manifest index says of hooks: the ones each plugin lists and every one a plugin defines.
type listedHooks struct {
	byPlugin map[string][]string
	defined  []string
}

// manifestIndex is what the site reads of the manifest index: every manifest, each plugin's hooks, settings, engines.
type manifestIndex struct {
	manifests []wire.Manifest
	hooks     listedHooks
	settings  map[string][]wire.Setting
	engines   map[string][]string
}

// indexOf reads every manifest of indexJSON with each one's hooks, settings and engines, none from no index.
func indexOf(indexJSON []byte) (manifestIndex, error) {
	index := manifestIndex{
		hooks: listedHooks{byPlugin: map[string][]string{}}, settings: map[string][]wire.Setting{},
		engines: map[string][]string{},
	}
	if len(indexJSON) == 0 {
		return index, nil
	}
	var manifests []wire.Manifest
	if err := json.Unmarshal(indexJSON, &manifests); err != nil {
		return manifestIndex{}, fmt.Errorf("reading the plugin manifest index: %w", err)
	}
	index.manifests = manifests
	for _, manifest := range manifests {
		index.hooks.byPlugin[manifest.ID] = manifest.Hooks
		index.settings[manifest.ID] = manifest.Settings
		index.engines[manifest.ID] = manifest.Engines
		for _, hookDefinition := range manifest.Defines {
			index.hooks.defined = append(index.hooks.defined, hookDefinition.Hook)
		}
	}
	return index, nil
}
