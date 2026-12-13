// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"io/fs"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/gopherium/gouncer/authkit"
	"github.com/gopherium/gouncer/authkit/ratelimit"

	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// handleSQLiteBackupDelete deletes one backup of folder for good and writes the delete to the log.
func (s *server) handleSQLiteBackupDelete(folder backupfiles.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if folder == "" {
			respondNotFound(w, r)
			return
		}
		name := chi.URLParam(r, "name")
		info, err := folder.Delete(name)
		if errors.Is(err, fs.ErrNotExist) {
			respondBackupNotFound(w)
			return
		}
		if err != nil {
			identity := authkit.IdentityFromContext(r.Context())
			s.logger.WarnContext(r.Context(), "backup delete failed", "name", name, "account_id", identity.ID,
				"email", identity.Email, "client_ip", ratelimit.ClientIP(r), "err", err)
			respondInternal(w, r)
			return
		}
		s.logBackupDeletion(r, info)
		w.WriteHeader(http.StatusNoContent)
	}
}

// respondBackupNotFound writes the 404 of a name that is no backup the folder holds.
func respondBackupNotFound(w http.ResponseWriter) {
	authkit.RespondError(w, http.StatusNotFound, authkit.ErrorResponse{
		Message: "backup not found", Code: "sqlite_backup_not_found",
	})
}

// logBackupDeletion writes one deleted backup to the log, with the account that deleted it and its address.
func (s *server) logBackupDeletion(r *http.Request, info fs.FileInfo) {
	identity := authkit.IdentityFromContext(r.Context())
	s.logger.InfoContext(r.Context(), "backup deleted", "name", info.Name(), "size", info.Size(),
		"account_id", identity.ID, "email", identity.Email, "role", identity.Role, "client_ip", ratelimit.ClientIP(r))
}
