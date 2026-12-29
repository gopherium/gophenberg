// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
)

// migrationVersion is a version of a plugin's migration files: their highest number and the hash of every file.
type migrationVersion struct {
	highestNumber int64
	filesHash     string
}

// migrationFile is one migration file at the root of an engine's files: the number its name starts with and its text.
type migrationFile struct {
	number int64
	text   string
}

// String returns the version as the site records it, the highest number and the hash joined by a colon.
func (v migrationVersion) String() string {
	return strconv.FormatInt(v.highestNumber, 10) + ":" + v.filesHash
}

// versionOf returns the version of filesInOrder, which are in number order.
func versionOf(filesInOrder []migrationFile) migrationVersion {
	return versionUpTo(filesInOrder, math.MaxInt64)
}

// versionUpTo returns the version of the files of filesInOrder numbered up to maxNumber, which are in number order.
func versionUpTo(filesInOrder []migrationFile, maxNumber int64) migrationVersion {
	var version migrationVersion
	hash := sha256.New()
	for _, file := range filesInOrder {
		if file.number > maxNumber {
			break
		}
		addFileToHash(hash, file)
		version.highestNumber = file.number
	}
	version.filesHash = hex.EncodeToString(hash.Sum(nil))
	return version
}

// versionsByFileNumber returns the version of the files of filesInOrder up to each file's number, keyed by that number.
func versionsByFileNumber(filesInOrder []migrationFile) map[int64]string {
	versions := make(map[int64]string, len(filesInOrder))
	hash := sha256.New()
	for _, file := range filesInOrder {
		addFileToHash(hash, file)
		version := migrationVersion{highestNumber: file.number, filesHash: hex.EncodeToString(hash.Sum(nil))}
		versions[file.number] = version.String()
	}
	return versions
}

// addFileToHash writes the number, the length and the text of file to hash, each CRLF line end of the text as LF.
func addFileToHash(hash io.Writer, file migrationFile) {
	text := strings.ReplaceAll(file.text, "\r\n", "\n")
	_, _ = fmt.Fprintf(hash, "%d\n%d\n%s", file.number, len(text), text)
}

// recordedVersionOf returns the version a recorded text holds, and whether the text is one a version writes.
func recordedVersionOf(text string) (migrationVersion, bool) {
	numberText, hashText, _ := strings.Cut(text, ":")
	highestNumber, numberErr := strconv.ParseInt(numberText, 10, 64)
	hashBytes, hashErr := hex.DecodeString(hashText)
	version := migrationVersion{highestNumber: highestNumber, filesHash: hex.EncodeToString(hashBytes)}
	isReadable := numberErr == nil && hashErr == nil && highestNumber > 0 && len(hashBytes) == sha256.Size &&
		version.String() == text
	return version, isReadable
}

// isRecordedVersionHigher reports whether both texts are versions and recordedText has the higher number.
func isRecordedVersionHigher(recordedText, newText string) bool {
	recordedVersion, isRecordedTextReadable := recordedVersionOf(recordedText)
	newVersion, isNewTextReadable := recordedVersionOf(newText)
	return isRecordedTextReadable && isNewTextReadable && recordedVersion.highestNumber > newVersion.highestNumber
}

// migrationFilesOf returns the migration files at the root of files, in number order.
func migrationFilesOf(files fs.FS) ([]migrationFile, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, fmt.Errorf("reading the migration files: %w", err)
	}
	filesInOrder := make([]migrationFile, 0, len(entries))
	for _, entry := range entries {
		file, err := migrationFileOf(files, entry.Name())
		if err != nil {
			return nil, err
		}
		filesInOrder = append(filesInOrder, file)
	}
	slices.SortStableFunc(filesInOrder, func(a, b migrationFile) int { return cmp.Compare(a.number, b.number) })
	return filesInOrder, nil
}

// migrationFileOf returns the migration file called name at the root of files.
func migrationFileOf(files fs.FS, name string) (migrationFile, error) {
	number, err := fileNumberOf(name)
	if err != nil {
		return migrationFile{}, err
	}
	text, err := fs.ReadFile(files, name)
	if err != nil {
		return migrationFile{}, fmt.Errorf("reading %s: %w", name, err)
	}
	return migrationFile{number: number, text: string(text)}, nil
}

// fileNumberOf returns the number the migration file name starts with.
func fileNumberOf(name string) (int64, error) {
	numberText, _, _ := strings.Cut(name, "_")
	number, err := strconv.ParseInt(numberText, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s does not start with a migration number", name)
	}
	return number, nil
}
