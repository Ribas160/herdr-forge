package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	filesPageSize   = 100
	filesAnchorPart = "#diff-"
)

// fileStatusByGitHub maps the pulls/files statuses; copied files are new files, "changed" is a mode change.
var fileStatusByGitHub = map[string]forge.FileStatus{
	"added":     forge.FileAdded,
	"removed":   forge.FileDeleted,
	"modified":  forge.FileModified,
	"renamed":   forge.FileRenamed,
	"copied":    forge.FileAdded,
	"changed":   forge.FileModified,
	"unchanged": forge.FileModified,
}

// pullFile is one entry of GET /repos/{owner}/{repo}/pulls/{number}/files. GitHub leaves patch out for binary
// files and for diffs it finds too large.
type pullFile struct {
	Filename         string  `json:"filename"`
	PreviousFilename string  `json:"previous_filename"`
	Status           string  `json:"status"`
	Additions        int     `json:"additions"`
	Deletions        int     `json:"deletions"`
	Changes          int     `json:"changes"`
	Patch            *string `json:"patch"`
	RawURL           string  `json:"raw_url"`
}

// fetchChanges pages through the PR's files (GitHub lists at most 3000) up to forge.MaxChangedFiles. GitHub does
// not count the files here; the UI takes the total from the PR itself.
func fetchChanges(ctx context.Context, runner Runner, host string, ref forge.Ref) (forge.Changes, error) {
	owner, name, ok := splitRepo(ref.Repo)

	if !ok || ref.Number <= 0 {
		return forge.Changes{}, errInvalidRef
	}

	pageURL := fmt.Sprintf("https://%s/%s/%s/pull/%d/files", host, owner, name, ref.Number)
	changes := forge.Changes{URL: pageURL, Truncated: true}

	for page := 1; page <= forge.MaxChangedFiles/filesPageSize; page++ {
		batch, err := fetchFilesPage(ctx, runner, owner, name, ref.Number, page)

		if err != nil {
			return forge.Changes{}, err
		}

		for _, entry := range batch {
			if entry != nil {
				changes.Files = append(changes.Files, entry.file(pageURL))
			}
		}

		if len(batch) < filesPageSize {
			changes.Truncated = false

			break
		}
	}

	return changes, nil
}

func fetchFilesPage(ctx context.Context, runner Runner, owner, name string, number, page int) ([]*pullFile, error) {
	endpoint := fmt.Sprintf("repos/%s/%s/pulls/%d/files?per_page=%d&page=%d", owner, name, number, filesPageSize, page)
	data, err := runner.Get(ctx, endpoint)

	if err != nil {
		return nil, err
	}

	var batch []*pullFile

	if err := json.Unmarshal(data, &batch); err != nil {
		return nil, fmt.Errorf("decode pull request files: %w", err)
	}

	return batch, nil
}

func (f pullFile) file(pageURL string) forge.ChangedFile {
	status, ok := fileStatusByGitHub[f.Status]

	if !ok {
		status = forge.FileModified
	}

	file := forge.ChangedFile{
		OldPath:   f.Filename,
		NewPath:   f.Filename,
		Status:    status,
		Additions: f.Additions,
		Deletions: f.Deletions,
		URL:       pageURL + filesAnchorPart + fileHash(f.Filename),
	}

	if f.PreviousFilename != "" {
		file.OldPath = f.PreviousFilename
	}

	switch {
	case f.Patch != nil:
		file.Hunks = forge.ParseDiff(*f.Patch)
	case f.Changes > 0:
		file.TooLarge = true
	case status != forge.FileRenamed:
		file.Binary = true
	}

	if forge.IsImagePath(f.Filename) && status != forge.FileDeleted {
		file.ImageURL = f.RawURL
	}

	return file
}

// fileHash is GitHub's file anchor on the files page: diff-<SHA-256 of the path>.
func fileHash(path string) string {
	sum := sha256.Sum256([]byte(path))

	return hex.EncodeToString(sum[:])
}

// lineURL adds R<new line> (L<old line> on a removed line) to the file anchor.
func lineURL(file forge.ChangedFile, hunk, line int) string {
	if file.URL == "" || hunk < 0 || hunk >= len(file.Hunks) || line < 0 || line >= len(file.Hunks[hunk].Lines) {
		return ""
	}

	current := file.Hunks[hunk].Lines[line]

	if current.Kind == forge.LineRemoved {
		return file.URL + "L" + strconv.Itoa(current.OldNo)
	}

	return file.URL + "R" + strconv.Itoa(current.NewNo)
}
