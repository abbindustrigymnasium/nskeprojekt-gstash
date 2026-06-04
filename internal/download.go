package internal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gstash/internal/data"
)

type DownloadProgress struct {
	Mbps         float64
	ChunkCurrent int
	ChunkTotal   int
	BytesDone    int64
	BytesTotal   int64
	ETA          string
	Elapsed      string
	CurrentOp    string
}

func DownloadFile(vfsPath, localDest string, progressCb func(DownloadProgress)) error {

	var targets []data.VFSChild
	for _, child := range data.Meta.VFSChildren {
		if child.Path == vfsPath || strings.HasPrefix(child.Path+"/", vfsPath+"/") {
			targets = append(targets, child)
		}
	}
	if len(targets) == 0 {
		return fmt.Errorf("no files found at virtual path %q", vfsPath)
	}

	var totalBytes int64
	var totalChunks int
	for _, file := range targets {
		totalBytes += file.Size
		totalChunks += len(file.Chunks)
	}
	start := time.Now()
	var doneBytes, doneChunks int64

	for _, file := range targets {
		rel := strings.TrimPrefix(file.Path, strings.TrimRight(vfsPath, "/")+"/")
		if rel == file.Path {
			rel = filepath.Base(file.Path)
		}
		outPath := filepath.Join(localDest, rel)

		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return err
		}
		if fi, err := os.Stat(outPath); err == nil && fi.Size() > 0 {
			return fmt.Errorf("destination file %q already exists", outPath)
		}

		tmp := outPath + ".tmp"
		fout, err := os.Create(tmp)
		if err != nil {
			return err
		}

		for _, chunk := range file.Chunks {
			var ok bool
			for _, variant := range chunk.Variants {
				if len(variant.Locations) == 0 {
					continue
				}
				loc := variant.Locations[0]
				rawURL := buildRawURL(loc.RepoURL, loc.RepoPath)

				req, err := http.NewRequest("GET", rawURL, nil)
				if err != nil {
					log.Printf("download: NewRequest error for %s: %v", rawURL, err)
					continue
				}
				// Extract token from the URL
				token := extractTokenFromURL(loc.RepoURL)
				if token != "" {
					req.Header.Set("Authorization", "token "+token)
				}

				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					log.Printf("download: HTTP error for %s: %v", rawURL, err)
					continue
				}
				if resp.StatusCode != 200 {
					log.Printf("download: %s returned %d", rawURL, resp.StatusCode)
					resp.Body.Close()
					continue
				}
				encData, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil {
					log.Printf("download: read error for %s: %v", rawURL, err)
					continue
				}
				blob := encData
				if fmt.Sprintf("%x", sha256.Sum256(blob)) != variant.Sha256 {
					log.Printf("download: SHA256 mismatch for %s: got %x want %s", rawURL, sha256.Sum256(blob), variant.Sha256)
					continue
				}
				key, _ := base64.StdEncoding.DecodeString(variant.Key)
				iv, _ := base64.StdEncoding.DecodeString(variant.IV)
				block, _ := aes.NewCipher(key)
				aesgcm, _ := cipher.NewGCM(block)
				plain, err := aesgcm.Open(nil, iv, blob, nil)
				if err != nil {
					log.Printf("download: decrypt error for chunk %d: %v", chunk.Index, err)
					continue
				}
				plain = plain[:chunk.LogicalSize]
				if _, err := fout.Write(plain); err != nil {
					fout.Close()
					return err
				}
				ok = true
				break
			}
			if !ok {
				fout.Close()
				return fmt.Errorf("failed to retrieve chunk %d for %s", chunk.Index, file.Path)
			}

			doneChunks++
			doneBytes += chunk.LogicalSize
			elapsed := time.Since(start)
			mbps := float64(doneBytes*8) / 1e6 / elapsed.Seconds()
			eta := time.Duration(float64(totalBytes-doneBytes)/float64(doneBytes)*elapsed.Seconds()) * time.Second
			progressCb(DownloadProgress{
				Mbps:         mbps,
				ChunkCurrent: int(doneChunks),
				ChunkTotal:   totalChunks,
				BytesDone:    doneBytes,
				BytesTotal:   totalBytes,
				ETA:          eta.Truncate(time.Second).String(),
				Elapsed:      elapsed.Truncate(time.Second).String(),
				CurrentOp:    fmt.Sprintf("Downloading %s chunk %d/%d", file.Path, chunk.Index+1, len(file.Chunks)),
			})
		}

		fout.Close()
		if err := os.Rename(tmp, outPath); err != nil {
			return err
		}
	}

	return nil
}

func buildRawURL(repoURL, repoPath string) string {
	u := strings.TrimSuffix(repoURL, ".git")
	u = strings.Replace(u, "github.com", "raw.githubusercontent.com", 1)
	return fmt.Sprintf("%s/main/%s", u, repoPath)
}

func extractTokenFromURL(repoURL string) string {
	// Example: https://username:token@github.com/owner/repo.git
	parts := strings.Split(repoURL, "@")
	if len(parts) != 2 {
		return ""
	}
	authPart := strings.Split(parts[0], "//")
	if len(authPart) != 2 {
		return ""
	}
	creds := strings.Split(authPart[1], ":")
	if len(creds) != 2 {
		return ""
	}
	return creds[1]
}
