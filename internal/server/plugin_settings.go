// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/gouncer/authkit"

	"github.com/gopherium/gophenberg/internal/pluginsettings"
)

// PluginSettings describes, checks and saves the settings each compiled plugin declares.
type PluginSettings interface {
	// Fields returns plugin id's settings described for a form, and false when no compiled plugin has the id.
	Fields(id string) ([]settings.FormField, bool)
	// Rejection returns why plugin id's settings were rejected at start, nil when they were not.
	Rejection(id string) error
	// Save checks change for plugin id, saves it through store and swaps in the values it works out to.
	Save(ctx context.Context, store pluginsettings.Store, id string, change map[string]string) error
}

// errNullValue marks a settings body of null, or one that holds a null value.
var errNullValue = errors.New("decode json: a null where a text value belongs")

// pluginSettingsResponse is the state of one plugin and each setting it declares, as its settings routes answer it.
type pluginSettingsResponse struct {
	Plugin       string                `json:"plugin"`
	Name         string                `json:"name"`
	State        pluginkit.PluginState `json:"status"`
	PausedStep   pluginkit.Step        `json:"paused_step"`
	PausedReason string                `json:"paused_reason"`
	Settings     []settings.FormField  `json:"settings"`
}

// pluginSettingsHandlers answers and saves each plugin's settings over the records, the settings and their store.
type pluginSettingsHandlers struct {
	installed InstalledPlugins
	settings  PluginSettings
	store     pluginsettings.Store
}

// servesPluginSettings reports whether cfg hands over the plugin records, the plugin settings and their store.
func servesPluginSettings(cfg Config) bool {
	if cfg.InstalledPlugins == nil || cfg.PluginSettings == nil {
		return false
	}
	return cfg.PluginSettingsStore != nil
}

// pluginSettingsHandlersOf returns the handlers of the plugin settings routes over what cfg hands over.
func pluginSettingsHandlersOf(cfg Config) pluginSettingsHandlers {
	return pluginSettingsHandlers{
		installed: cfg.InstalledPlugins, settings: cfg.PluginSettings, store: cfg.PluginSettingsStore,
	}
}

// handleGet answers the state of plugin {id} and each setting it declares.
func (h pluginSettingsHandlers) handleGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	response, err := h.pluginResponse(r.Context(), id)
	if err != nil {
		h.respondError(w, id, err)
		return
	}
	authkit.Respond(w, http.StatusOK, response)
}

// handlePatch saves the values the body names for plugin {id} and answers its state again.
func (h pluginSettingsHandlers) handlePatch(w http.ResponseWriter, r *http.Request) {
	change, err := requestedChange(w, r)
	if err != nil {
		authkit.RespondError(w, http.StatusBadRequest, authkit.ErrorResponse{
			Message: "malformed json", Code: "body_malformed",
		})
		return
	}
	id := chi.URLParam(r, "id")
	response, err := h.save(r.Context(), id, change)
	if err != nil {
		h.respondError(w, id, err)
		return
	}
	authkit.Respond(w, http.StatusOK, response)
}

// requestedChange returns the values the request body names, rejecting a body of null and a null value.
func requestedChange(w http.ResponseWriter, r *http.Request) (map[string]string, error) {
	body, err := decodeKnown[map[string]*string](w, r)
	if err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errNullValue
	}
	change := make(map[string]string, len(body))
	for key, value := range body {
		if value == nil {
			return nil, errNullValue
		}
		change[key] = *value
	}
	return change, nil
}

// pluginResponse returns the state of plugin id and each setting it declares.
func (h pluginSettingsHandlers) pluginResponse(ctx context.Context, id string) (pluginSettingsResponse, error) {
	row, err := h.pluginRow(ctx, id)
	if err != nil {
		return pluginSettingsResponse{}, err
	}
	return h.responseOf(row)
}

// save saves change to the settings of plugin id and returns its state with the values the change works out to.
func (h pluginSettingsHandlers) save(
	ctx context.Context, id string, change map[string]string,
) (pluginSettingsResponse, error) {
	row, err := h.pluginRow(ctx, id)
	if err != nil {
		return pluginSettingsResponse{}, err
	}
	if err := h.settings.Save(ctx, h.store, id, change); err != nil {
		return pluginSettingsResponse{}, err
	}
	return h.responseOf(row)
}

// pluginRow returns the row the records list for plugin id, ErrPluginUnknown when they list none or hold it inactive.
func (h pluginSettingsHandlers) pluginRow(ctx context.Context, id string) (pluginkit.InstalledPlugin, error) {
	rows, err := h.installed.Installed(ctx)
	if err != nil {
		return pluginkit.InstalledPlugin{}, err
	}
	rowIndex := slices.IndexFunc(rows, func(row pluginkit.InstalledPlugin) bool { return row.ID == id })
	if rowIndex < 0 || rows[rowIndex].State == pluginkit.PluginInactive {
		return pluginkit.InstalledPlugin{}, pluginsettings.ErrPluginUnknown
	}
	return rows[rowIndex], nil
}

// responseOf returns the state row holds with each setting its plugin declares, ErrPluginUnknown when none is compiled.
func (h pluginSettingsHandlers) responseOf(row pluginkit.InstalledPlugin) (pluginSettingsResponse, error) {
	fields, isCompiled := h.settings.Fields(row.ID)
	if !isCompiled {
		return pluginSettingsResponse{}, pluginsettings.ErrPluginUnknown
	}
	return pluginSettingsResponse{
		Plugin: row.ID, Name: row.Name, State: row.State, PausedStep: row.PausedStep, PausedReason: row.PausedReason,
		Settings: fields,
	}, nil
}

// respondError writes why the settings of plugin id cannot be read, or why a change to them cannot be saved.
func (h pluginSettingsHandlers) respondError(w http.ResponseWriter, id string, err error) {
	var changeError *settings.ChangeError
	switch {
	case errors.Is(err, pluginsettings.ErrPluginUnknown):
		authkit.RespondError(w, http.StatusNotFound, authkit.ErrorResponse{
			Message: "plugin unknown", Code: "plugin_unknown", Meta: map[string]any{"plugin": id},
		})
	case errors.Is(err, pluginsettings.ErrSettingsRejected):
		authkit.RespondError(w, http.StatusConflict, authkit.ErrorResponse{
			Message: "plugin settings rejected", Code: "plugin_settings_rejected",
			Meta: map[string]any{"plugin": id, "reason": h.settings.Rejection(id).Error()},
		})
	case errors.As(err, &changeError):
		respondChangeError(w, id, changeError)
	default:
		respondDomainError(w, err)
	}
}

// respondChangeError writes the first problem a change to the settings of plugin id holds.
func respondChangeError(w http.ResponseWriter, id string, changeError *settings.ChangeError) {
	switch changeError.Kind {
	case settings.KindUnknown:
		authkit.RespondError(w, http.StatusUnprocessableEntity, authkit.ErrorResponse{
			Message: "plugin setting unknown", Code: "plugin_setting_unknown",
			Meta: map[string]any{"plugin": id, "key": changeError.Key},
		})
	case settings.KindLocked:
		authkit.RespondError(w, http.StatusUnprocessableEntity, authkit.ErrorResponse{
			Message: "setting locked", Code: "setting_locked",
			Meta: map[string]any{"key": changeError.Key, "env": changeError.Env},
		})
	default:
		authkit.RespondError(w, http.StatusUnprocessableEntity, authkit.ErrorResponse{
			Message: "setting invalid", Code: "setting_invalid", Meta: rejectedValueMeta(changeError),
		})
	}
}

// rejectedValueMeta returns the key and the reason of a value its field rejects, with the bound or options it names.
func rejectedValueMeta(changeError *settings.ChangeError) map[string]any {
	meta := map[string]any{"key": changeError.Key, "reason": changeError.Reason}
	if changeError.Min != nil {
		meta["min"] = *changeError.Min
	}
	if changeError.Max != nil {
		meta["max"] = *changeError.Max
	}
	if changeError.Options != nil {
		meta["options"] = changeError.Options
	}
	return meta
}
