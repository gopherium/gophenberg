// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gopherium/gouncer/authkit"
	"github.com/gopherium/gouncer/authkit/ratelimit"

	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// DefaultBackupDownloadWriteTimeout is how long one write of a backup download may wait when nothing else is named.
const DefaultBackupDownloadWriteTimeout = time.Minute

// sqliteBackupContentType is the Content-Type a backup downloads with, the type of a SQLite file.
const sqliteBackupContentType = "application/vnd.sqlite3"

// The reasons a backup download stops, each after the Fetch Metadata header behind it, as the server logs them.
const (
	stopReasonFetchSite = "fetch-site"
	stopReasonFetchMode = "fetch-mode"
)

// backupDownloadWriteTimeoutOf returns the write timeout the configuration names, or the default when it names none.
func backupDownloadWriteTimeoutOf(cfg Config) time.Duration {
	if cfg.BackupDownloadWriteTimeout == 0 {
		return DefaultBackupDownloadWriteTimeout
	}
	return cfg.BackupDownloadWriteTimeout
}

// sqliteBackupListResponse is GET /api/sqlite-backups: the backups of the folder, in an object later fields join.
type sqliteBackupListResponse struct {
	Backups []sqliteBackupFile `json:"backups"`
}

// sqliteBackupFile is one backup file as the list names it.
type sqliteBackupFile struct {
	Name     string    `json:"name"`
	TakenAt  time.Time `json:"taken_at"`
	Filesize int64     `json:"filesize"`
}

// sqliteBackupFilesOf returns the backup files of folder, the newest first, leaving out one whose size cannot be read.
func sqliteBackupFilesOf(folder backupfiles.Folder) ([]sqliteBackupFile, error) {
	backups, err := folder.List()
	if err != nil {
		return nil, err
	}
	files := make([]sqliteBackupFile, 0, len(backups))
	for _, backup := range backups {
		info, err := os.Lstat(filepath.Join(string(folder), backup.Name()))
		if err != nil {
			continue
		}
		files = append(files, sqliteBackupFile{Name: backup.Name(), TakenAt: backup.At, Filesize: info.Size()})
	}
	return files, nil
}

// handleSQLiteBackupList answers the backups of folder, the newest first, each with its name, time and size.
func (s *server) handleSQLiteBackupList(folder backupfiles.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if folder == "" {
			respondNotFound(w, r)
			return
		}
		files, err := sqliteBackupFilesOf(folder)
		if err != nil {
			respondInternal(w, r)
			return
		}
		authkit.Respond(w, http.StatusOK, sqliteBackupListResponse{Backups: files})
	}
}

// handleSQLiteBackupDownload sends one backup of folder as a file to save, in part when the browser asks for a range.
func (s *server) handleSQLiteBackupDownload(folder backupfiles.Folder, writeTimeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if folder == "" {
			respondNotFound(w, r)
			return
		}
		reason := downloadStopReason(r)
		if reason != "" {
			s.logBackupDownloadStop(r, reason)
			respondBackupDownloadStop(w)
			return
		}
		name := chi.URLParam(r, "name")
		file, info, err := folder.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			respondNotFound(w, r)
			return
		}
		if err != nil {
			identity := authkit.IdentityFromContext(r.Context())
			s.logger.WarnContext(r.Context(), "backup download failed", "name", name, "account_id", identity.ID,
				"email", identity.Email, "client_ip", ratelimit.ClientIP(r), "err", err)
			respondInternal(w, r)
			return
		}
		defer func() { _ = file.Close() }()
		s.serveBackup(&backupDownloadWriter{ResponseWriter: w, writeTimeout: writeTimeout}, r, file, info)
	}
}

// serveBackup sends file through downloadWriter as the attachment info names, then writes to the log what went out.
func (s *server) serveBackup(downloadWriter *backupDownloadWriter, r *http.Request, file *os.File, info fs.FileInfo) {
	header := downloadWriter.Header()
	header.Set("Content-Type", sqliteBackupContentType)
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()}))
	header.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(downloadWriter, requestWithoutSeveralRanges(r), info.Name(), info.ModTime(),
		fileWithContext{file: file, ctx: r.Context()})
	s.logBackupDownload(r, info, downloadWriter)
}

// requestWithoutSeveralRanges returns r, or a copy of r without its Range header when that asks for several ranges.
func requestWithoutSeveralRanges(r *http.Request) *http.Request {
	if !strings.Contains(r.Header.Get("Range"), ",") {
		return r
	}
	wholeFileRequest := r.Clone(r.Context())
	wholeFileRequest.Header.Del("Range")
	return wholeFileRequest
}

// downloadStopReason returns why a backup download stops, the Fetch Metadata header to blame, or "" when it goes on.
func downloadStopReason(r *http.Request) string {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "none":
		return ""
	case "same-origin":
		if r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			return stopReasonFetchMode
		}
		return ""
	}
	return stopReasonFetchSite
}

// respondBackupDownloadStop writes the 403 of a backup download a script or another site asked for, kept out of caches.
func respondBackupDownloadStop(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", uncachedControl)
	authkit.RespondError(w, http.StatusForbidden, authkit.ErrorResponse{
		Message: "download from a script or another site stopped", Code: "download_source_not_allowed",
	})
}

// logBackupDownload writes what one download of a backup sent to the log, with the account that asked and its address.
func (s *server) logBackupDownload(r *http.Request, info fs.FileInfo, downloadWriter *backupDownloadWriter) {
	identity := authkit.IdentityFromContext(r.Context())
	s.logger.InfoContext(r.Context(), "backup download", "name", info.Name(), "size", info.Size(),
		"status", downloadWriter.status, "sent_bytes", downloadWriter.sentBytes,
		"content_range", downloadWriter.Header().Get("Content-Range"),
		"account_id", identity.ID, "email", identity.Email, "role", identity.Role, "client_ip", ratelimit.ClientIP(r))
}

// logBackupDownloadStop writes a backup download the site stopped to the log, with why, the account and its address.
func (s *server) logBackupDownloadStop(r *http.Request, reason string) {
	identity := authkit.IdentityFromContext(r.Context())
	s.logger.WarnContext(r.Context(), "backup download stopped", "reason", reason, "path", r.URL.Path,
		"fetch_site", r.Header.Get("Sec-Fetch-Site"), "fetch_mode", r.Header.Get("Sec-Fetch-Mode"),
		"account_id", identity.ID, "email", identity.Email, "client_ip", ratelimit.ClientIP(r))
}

// backupDownloadWriter sends a backup with a deadline on each write, keeping the status and the count of bytes sent.
type backupDownloadWriter struct {
	http.ResponseWriter
	writeTimeout time.Duration
	status       int
	sentBytes    int64
}

// WriteHeader keeps the status, asks a front proxy to pass the file on, and drops the attachment of an error.
func (d *backupDownloadWriter) WriteHeader(status int) {
	d.status = status
	switch {
	case status >= http.StatusBadRequest:
		d.Header().Del("Content-Disposition")
	case status < http.StatusMultipleChoices:
		d.Header().Set("X-Accel-Buffering", "no")
	}
	d.ResponseWriter.WriteHeader(status)
}

// Write sends the next bytes within the write timeout and counts those of an answer that is no error.
func (d *backupDownloadWriter) Write(body []byte) (int, error) {
	_ = http.NewResponseController(d).SetWriteDeadline(time.Now().Add(d.writeTimeout))
	byteCount, err := d.ResponseWriter.Write(body)
	if d.status < http.StatusBadRequest {
		d.sentBytes += int64(byteCount)
	}
	return byteCount, err
}

// Unwrap returns the writer the backup download writer wraps.
func (d *backupDownloadWriter) Unwrap() http.ResponseWriter {
	return d.ResponseWriter
}

// fileWithContext is a backup file whose reads stop once the request sending it ends.
type fileWithContext struct {
	file *os.File
	ctx  context.Context
}

// Read reads the file's next bytes, or answers why the request ended once it did.
func (f fileWithContext) Read(buffer []byte) (int, error) {
	if err := f.ctx.Err(); err != nil {
		return 0, err
	}
	return f.file.Read(buffer)
}

// Seek moves the file's offset for the next read.
func (f fileWithContext) Seek(offset int64, whence int) (int64, error) {
	return f.file.Seek(offset, whence)
}
