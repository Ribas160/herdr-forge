package gitlab

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	diffsPageSize  = 100
	binaryNotice   = "Binary files "
	diffsAnchorTab = "/diffs#"
)

const changesQuery = `query Changes($repo: ID!, $iid: String!) {
  project(fullPath: $repo) {
    mergeRequest(iid: $iid) {
      webUrl
      diffHeadSha
      diffStatsSummary { fileCount }
      diffStats { path additions deletions }
    }
  }
}
`

type changesResponse struct {
	Project *struct {
		MergeRequest *changesNode `json:"mergeRequest"`
	} `json:"project"`
}

type changesNode struct {
	WebURL      string `json:"webUrl"`
	DiffHeadSHA string `json:"diffHeadSha"`
	Summary     struct {
		FileCount int `json:"fileCount"`
	} `json:"diffStatsSummary"`
	Stats []*fileStats `json:"diffStats"`
}

type fileStats struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// diffEntry is one file of GET /projects/:id/merge_requests/:iid/diffs (GitLab 15.7+).
type diffEntry struct {
	Diff        string `json:"diff"`
	NewPath     string `json:"new_path"`
	OldPath     string `json:"old_path"`
	NewFile     bool   `json:"new_file"`
	RenamedFile bool   `json:"renamed_file"`
	DeletedFile bool   `json:"deleted_file"`
	Collapsed   bool   `json:"collapsed"`
	TooLarge    bool   `json:"too_large"`
}

// fetchChanges asks GraphQL for the per-file counts, the file total and the head commit, then pages through the
// REST diffs (GraphQL has no diff text) up to forge.MaxChangedFiles.
func fetchChanges(ctx context.Context, runner Runner, host string, ref forge.Ref) (forge.Changes, error) {
	if ref.Repo == "" || ref.Number <= 0 {
		return forge.Changes{}, errInvalidRef
	}

	node, partial, err := fetchChangesNode(ctx, runner, ref)

	if err != nil {
		return forge.Changes{}, err
	}

	entries, more, err := fetchDiffs(ctx, runner, ref)

	if err != nil {
		return forge.Changes{}, err
	}

	changes := forge.Changes{Total: node.Summary.FileCount, URL: node.WebURL + "/diffs"}
	counts := node.counts()

	for _, entry := range entries {
		changes.Files = append(changes.Files, entry.file(host, ref, node, counts))
	}

	changes.Truncated = more || len(changes.Files) < changes.Total

	return changes, partial
}

func fetchChangesNode(ctx context.Context, runner Runner, ref forge.Ref) (changesNode, error, error) {
	vars := map[string]any{"repo": ref.Repo, "iid": strconv.Itoa(ref.Number)}
	data, err := runner.GraphQL(ctx, changesQuery, vars)
	partial, err := splitPartial(err)

	if err != nil {
		return changesNode{}, nil, err
	}

	var response changesResponse

	if err := json.Unmarshal(data, &response); err != nil {
		return changesNode{}, nil, fmt.Errorf("decode merge request changes: %w", err)
	}

	if response.Project == nil || response.Project.MergeRequest == nil {
		return changesNode{}, nil, fmt.Errorf("merge request %s!%d: not found or no access", ref.Repo, ref.Number)
	}

	return *response.Project.MergeRequest, partial, nil
}

// fetchDiffs reads pages until one is short; more says the last allowed page was full.
func fetchDiffs(ctx context.Context, runner Runner, ref forge.Ref) ([]diffEntry, bool, error) {
	var entries []diffEntry

	for page := 1; page <= forge.MaxChangedFiles/diffsPageSize; page++ {
		data, err := runner.Get(ctx, diffsEndpoint(ref, page))

		if err != nil {
			return nil, false, err
		}

		var batch []*diffEntry

		if err := json.Unmarshal(data, &batch); err != nil {
			return nil, false, fmt.Errorf("decode merge request diffs: %w", err)
		}

		for _, entry := range batch {
			if entry != nil {
				entries = append(entries, *entry)
			}
		}

		if len(batch) < diffsPageSize {
			return entries, false, nil
		}
	}

	return entries, true, nil
}

// diffsEndpoint escapes the project path like the uploads endpoint, so glab fills no :id placeholder.
func diffsEndpoint(ref forge.Ref, page int) string {
	return fmt.Sprintf("projects/%s/merge_requests/%d/diffs?page=%d&per_page=%d", escapeSegment(ref.Repo), ref.Number, page, diffsPageSize)
}

func (n changesNode) counts() map[string]fileStats {
	counts := map[string]fileStats{}

	for _, stats := range n.Stats {
		if stats != nil {
			counts[stats.Path] = *stats
		}
	}

	return counts
}

func (e diffEntry) file(host string, ref forge.Ref, node changesNode, counts map[string]fileStats) forge.ChangedFile {
	file := forge.ChangedFile{
		OldPath:  e.OldPath,
		NewPath:  e.NewPath,
		Status:   e.status(),
		Binary:   strings.HasPrefix(e.Diff, binaryNotice),
		TooLarge: e.TooLarge || (e.Collapsed && e.Diff == ""),
		Hunks:    forge.ParseDiff(e.Diff),
		URL:      node.WebURL + diffsAnchorTab + fileHash(e.NewPath),
	}

	if stats, ok := counts[e.NewPath]; ok {
		file.Additions, file.Deletions = stats.Additions, stats.Deletions
	} else {
		file.Additions, file.Deletions = forge.CountLines(file.Hunks)
	}

	if forge.IsImagePath(e.NewPath) && !e.DeletedFile && node.DiffHeadSHA != "" {
		file.ImageURL = rawFileURL(host, ref.Repo, node.DiffHeadSHA, e.NewPath)
	}

	return file
}

func (e diffEntry) status() forge.FileStatus {
	switch {
	case e.NewFile:
		return forge.FileAdded
	case e.DeletedFile:
		return forge.FileDeleted
	case e.RenamedFile:
		return forge.FileRenamed
	}

	return forge.FileModified
}

// fileHash is GitLab's diff file anchor: the SHA-1 of the file's path (Gitlab::Diff::File#file_hash).
func fileHash(path string) string {
	sum := sha1.Sum([]byte(path))

	return hex.EncodeToString(sum[:])
}

func rawFileURL(host, repo, sha, path string) string {
	segments := strings.Split(path, "/")

	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}

	return "https://" + host + "/" + repo + "/-/raw/" + sha + "/" + strings.Join(segments, "/")
}

// lineURL is the file anchor plus GitLab's line code, <old>_<new>, where an added line carries the old file's
// next line number and a removed line the new file's (Gitlab::Diff::Parser counts both sides that way).
func lineURL(file forge.ChangedFile, hunk, line int) string {
	if file.URL == "" || hunk < 0 || hunk >= len(file.Hunks) || line < 0 || line >= len(file.Hunks[hunk].Lines) {
		return ""
	}

	h := file.Hunks[hunk]
	oldNo, newNo := h.OldStart, h.NewStart

	for _, previous := range h.Lines[:line] {
		if previous.Kind != forge.LineAdded {
			oldNo = previous.OldNo + 1
		}

		if previous.Kind != forge.LineRemoved {
			newNo = previous.NewNo + 1
		}
	}

	current := h.Lines[line]

	if current.Kind != forge.LineAdded {
		oldNo = current.OldNo
	}

	if current.Kind != forge.LineRemoved {
		newNo = current.NewNo
	}

	return file.URL + "_" + strconv.Itoa(oldNo) + "_" + strconv.Itoa(newNo)
}
