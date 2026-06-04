package internal

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gstash/internal/data"
)

// DeleteProgress holds progress info for a delete operation.
type DeleteProgress struct {
	ChunkCurrent int
	ChunkTotal   int
	BytesFreed   int64
	ETA          string
	Elapsed      string
	CurrentOp    string
}

// DeleteFile removes files/directories from the virtual filesystem and
// deletes the corresponding chunks from remote GitHub repos.
func DeleteFile(vfsPath string, progressCb func(DeleteProgress)) error {
	if vfsPath == "" {
		return fmt.Errorf("vfs path cannot be empty")
	}

	// Find matching VFS children
	type target struct {
		child data.VFSChild
		idx   int
	}
	var targets []target
	for i, child := range data.Meta.VFSChildren {
		if child.Path == vfsPath || strings.HasPrefix(child.Path+"/", vfsPath+"/") {
			targets = append(targets, target{child, i})
		}
	}
	if len(targets) == 0 {
		return fmt.Errorf("no files found at virtual path %q", vfsPath)
	}

	// Count total chunks for progress and bytes to free
	var totalChunks int
	var totalBytes int64
	for _, t := range targets {
		totalChunks += len(t.child.Chunks)
		totalBytes += t.child.Size
	}

	start := time.Now()
	var doneChunks int
	var freedBytes int64

	// Process files in reverse index order so removal from slice
	// doesn't shift pending indices.
	for ti := len(targets) - 1; ti >= 0; ti-- {
		t := targets[ti]

		for ci := range t.child.Chunks {
			chunk := t.child.Chunks[ci]
			for vi := range chunk.Variants {
				variant := chunk.Variants[vi]
				for li := range variant.Locations {
					loc := variant.Locations[li]
					if err := deleteFromGit(loc.RepoURL, loc.RepoPath); err != nil {
						// Skip individual failures; the chunk might
						// have already been removed.
						continue
					}
				}
			}

			doneChunks++
			freedBytes += chunk.LogicalSize
			progressCb(DeleteProgress{
				ChunkCurrent: doneChunks,
				ChunkTotal:   totalChunks,
				BytesFreed:   freedBytes,
				ETA:          eta(start, freedBytes, totalBytes),
				Elapsed:      fmt.Sprintf("%ds", int(time.Since(start).Seconds())),
				CurrentOp:    fmt.Sprintf("Deleting %s chunk %d/%d", t.child.Path, ci+1, len(t.child.Chunks)),
			})
		}

		// Remove this child from metadata
		data.Meta.VFSChildren = append(
			data.Meta.VFSChildren[:t.idx],
			data.Meta.VFSChildren[t.idx+1:]...,
		)
	}

	return data.SaveMeta()
}

func eta(start time.Time, done, total int64) string {
	if done == 0 {
		return "0s"
	}
	elapsed := time.Since(start).Seconds()
	remaining := elapsed * float64(total-done) / float64(done)
	return fmt.Sprintf("%ds", int(remaining))
}

// deleteFromGit removes a single file from a GitHub repo.
func deleteFromGit(repoURL, repoPath string) error {
	u, err := url.Parse(repoURL)
	if err != nil {
		return err
	}
	authParts := strings.Split(u.User.String(), ":")
	if len(authParts) != 2 {
		return fmt.Errorf("repo URL missing credentials")
	}
	token := authParts[1]
	u.User = nil

	apiBase := strings.Replace(u.String(), "github.com", "api.github.com/repos", 1)
	apiBase = strings.TrimSuffix(apiBase, ".git")
	contentsURL := fmt.Sprintf("%s/contents/%s", apiBase, repoPath)

	// Fetch the SHA first (required for DELETE)
	req, _ := http.NewRequest("GET", contentsURL, nil)
	req.Header.Set("Authorization", "token "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil // already gone
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API %d fetching SHA for %s", resp.StatusCode, repoPath)
	}

	// Extract SHA from the response JSON
	sha := extractSHA(string(body))
	if sha == "" {
		return fmt.Errorf("could not find SHA in response for %s", repoPath)
	}

	// Delete the file
	payload := fmt.Sprintf(`{"message":"Delete %s","sha":"%s"}`, repoPath, sha)
	req, _ = http.NewRequest("DELETE", contentsURL, strings.NewReader(payload))
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API %d deleting %s", resp.StatusCode, repoPath)
	}
	return nil
}

func extractSHA(jsonStr string) string {
	// Simple extraction: find "sha":"..."
	idx := strings.Index(jsonStr, `"sha":"`)
	if idx < 0 {
		return ""
	}
	start := idx + len(`"sha":"`)
	end := strings.Index(jsonStr[start:], `"`)
	if end < 0 {
		return ""
	}
	return jsonStr[start : start+end]
}
