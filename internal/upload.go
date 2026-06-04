package internal

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gstash/internal/data"
)

type UploadProgress struct {
	Mbps         float64
	ChunkCurrent int
	ChunkTotal   int
	BytesDone    int64
	BytesTotal   int64
	ETA          string
	Elapsed      string
	CurrentOp    string
}

func UploadFile(localPath, virtualPath string, progressCb func(UploadProgress)) error {
	// 1. Stat local path
	info, err := os.Stat(localPath)
	if err != nil {
		return fmt.Errorf("local path %s does not exist", localPath)
	}

	// 2. Gather all files under localPath
	var files []string
	if info.IsDir() {
		err = filepath.Walk(localPath, func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !fi.IsDir() {
				files = append(files, p)
			}
			return nil
		})
	} else {
		files = []string{localPath}
	}
	if err != nil {
		return err
	}

	// 3. Check capacity across repos
	if err := checkVFSSpace(files); err != nil {
		return err
	}

	// 4. Compute grand total bytes for progress
	var grandTotal int64
	for _, f := range files {
		fi, _ := os.Stat(f)
		grandTotal += fi.Size()
	}
	var uploadedTotal int64
	start := time.Now()

	// 5. Process each file individually
	for _, fpath := range files {
		// build virtual path: virtualPath + rel(from localPath)
		rel, _ := filepath.Rel(filepath.Dir(localPath), fpath)
		rel = filepath.ToSlash(rel)
		vp := strings.TrimRight(virtualPath, "/")
		childPath := strings.TrimPrefix(vp+"/"+rel, "/")

		// new child entry
		child := data.VFSChild{
			Path:   childPath,
			Size:   0,   // will set
			Sha256: "",  // will set
			Chunks: nil, // will append
		}

		// a) compute full-file hash and size
		fullHash, err := hashFile(fpath)
		if err != nil {
			return err
		}
		child.Sha256 = fullHash
		fi, _ := os.Stat(fpath)
		child.Size = fi.Size()

		// b) chunk and upload
		f, err := os.Open(fpath)
		if err != nil {
			return err
		}
		chunkSize := int64(data.Config.Chunking.MaxSizeKB) * 1024
		offset := int64(0)
		chunkIndex := 0

		for {
			buf := make([]byte, chunkSize)
			n, err := io.ReadFull(f, buf)
			if err == io.ErrUnexpectedEOF || err == io.EOF {
				if n == 0 {
					break
				}
				buf = buf[:n]
			} else if err != nil {
				f.Close()
				return err
			}

			// encrypt
			key := make([]byte, 32)
			iv := make([]byte, 12)
			rand.Read(key)
			rand.Read(iv)
			block, _ := aes.NewCipher(key)
			aesgcm, _ := cipher.NewGCM(block)
			ct := aesgcm.Seal(nil, iv, buf, nil)

			// No padding — AES-GCM is authenticated; appending
			// random bytes breaks the auth tag on decryption.

			// pick repo
			repoEntry, err := pickRepo(len(ct))
			if err != nil {
				f.Close()
				return err
			}

			// show progress before the slow HTTP upload
			preElapsed := time.Since(start)
			preMbps := float64(uploadedTotal*8) / 1e6 / preElapsed.Seconds()
			preEta := time.Duration(float64(grandTotal-uploadedTotal)/float64(uploadedTotal)*preElapsed.Seconds()) * time.Second
			progressCb(UploadProgress{
				Mbps:         preMbps,
				ChunkCurrent: chunkIndex + 1,
				ChunkTotal:   int(math.Ceil(float64(child.Size) / float64(chunkSize))),
				BytesDone:    uploadedTotal,
				BytesTotal:   grandTotal,
				ETA:          preEta.Truncate(time.Second).String(),
				Elapsed:      preElapsed.Truncate(time.Second).String(),
				CurrentOp:    fmt.Sprintf("Uploading %s", rel),
			})

			// upload under a random flat name
			randName := fmt.Sprintf("%016x.part%04d", mrand.Uint64(), chunkIndex)
			if err := uploadToGit(repoEntry.URL, randName, base64.StdEncoding.EncodeToString(ct)); err != nil {
				f.Close()
				return err
			}

			// record variant & chunk
			variant := data.Variant{
				EncryptedSize: int64(len(ct)),
				Sha256:        fmt.Sprintf("%x", sha256.Sum256(ct)),
				Key:           base64.StdEncoding.EncodeToString(key),
				IV:            base64.StdEncoding.EncodeToString(iv),
				Locations:     []data.Location{{RepoURL: repoEntry.URL, RepoPath: randName}},
			}
			child.Chunks = append(child.Chunks, data.Chunk{
				Index:       int64(chunkIndex),
				Offset:      offset,
				LogicalSize: int64(n),
				Variants:    []data.Variant{variant},
			})

			// update progress
			uploadedTotal += int64(len(ct))
			elapsed := time.Since(start)
			mbps := float64(uploadedTotal*8) / 1e6 / elapsed.Seconds()
			eta := time.Duration(float64(grandTotal-uploadedTotal)/float64(uploadedTotal)*elapsed.Seconds()) * time.Second

			progressCb(UploadProgress{
				Mbps:         mbps,
				ChunkCurrent: chunkIndex + 1,
				ChunkTotal:   int(math.Ceil(float64(child.Size) / float64(chunkSize))),
				BytesDone:    uploadedTotal,
				BytesTotal:   grandTotal,
				ETA:          eta.Truncate(time.Second).String(),
				Elapsed:      elapsed.Truncate(time.Second).String(),
				CurrentOp:    fmt.Sprintf("Uploading %s", rel),
			})

			offset += int64(n)
			chunkIndex++
			if err == io.EOF {
				break
			}
		}
		f.Close()

		// c) append this file’s child entry into meta
		if err := data.AddVFSChild(child); err != nil {
			return err
		}
	}

	return nil
}

// pickRepo returns a repo with at least len bytes free, randomly selecting
func pickRepo(want int) (data.Repo, error) {
	perRepo := int64(data.Config.Stealth.MaxSizePerRepoMB) * 1024 * 1024

	var candidates []data.Repo
	for _, r := range data.Meta.Repos {
		free := perRepo
		if r.Size >= 0 {
			free = perRepo - r.Size
		}
		if free >= int64(want) {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return data.Repo{}, fmt.Errorf("no repo has %d bytes free", want)
	}
	return candidates[mrand.Intn(len(candidates))], nil
}

// uploadToGit does a PUT /contents/... with the base64 payload
func uploadToGit(repoURL, path, base64content string) error {
	// Extract owner/repo and token from repoURL
	u, err := url.Parse(repoURL)
	if err != nil {
		return err
	}
	// Split user:token from URL
	authParts := strings.Split(u.User.String(), ":")
	if len(authParts) != 2 {
		return fmt.Errorf("repo URL missing username or token")
	}
	token := authParts[1]
	u.User = nil // remove token from final API URL

	// Build GitHub API URL
	apiBase := strings.Replace(u.String(), "github.com", "api.github.com/repos", 1)
	apiBase = strings.TrimSuffix(apiBase, ".git")
	url := fmt.Sprintf("%s/contents/%s", apiBase, path)

	// Payload
	body := map[string]interface{}{
		"message": fmt.Sprintf("Add %s", path),
		"content": base64content,
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("PUT", url, bytes.NewReader(b))
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API %d uploading %s", resp.StatusCode, path)
	}
	return nil
}

// fileExists checks if a file or directory exists at the given path.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// EstimateSpace walks localPath (file or dir) and returns:
//
//	minBytes = sum of all file sizes
//	maxBytes = sum over each file of ceil(size / maxChunk) * (maxChunk + maxPadding)
func estimateSpace(localPath string) (minBytes, maxBytes int64, err error) {
	var totalMin, totalMax int64

	maxChunk := int64(data.Config.Chunking.MaxSizeKB) * 1024
	maxPadPercent := data.Config.Chunking.MaxPaddingPercent

	err = filepath.Walk(localPath, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			sz := info.Size()
			totalMin += sz

			chunks := int64(math.Ceil(float64(sz) / float64(maxChunk)))
			maxPadPerChunk := int64(float64(maxChunk) * (float64(maxPadPercent) / 100.0))
			totalMax += sz + chunks*maxPadPerChunk
		}
		return nil
	})
	return totalMin, totalMax, err
}

func checkVFSSpace(paths []string) error {
	// Check cumulative capacity across your configured repos
	totalSizeMax := int64(0)
	totalSizeMin := int64(0)
	for _, path := range paths {
		min, max, err := estimateSpace(path)
		if err != nil {
			return fmt.Errorf("failed to estimate space for %s: %v", path, err)
		}

		totalSizeMin += min
		totalSizeMax += max
	}

	maxChunk := int64(data.Config.Chunking.MaxSizeKB) * 1024
	perRepoCap := int64(data.Config.Stealth.MaxSizePerRepoMB) * 1024 * 1024

	var cumulativeCap int64
	for _, r := range data.Meta.Repos {
		// r.Size is space already used in that repo (–1 if unknown)
		free := perRepoCap
		if r.Size >= 0 {
			free = perRepoCap - r.Size
		}
		if free < maxChunk {
			// can’t even take one max‑sized chunk, skip
			continue
		}
		cumulativeCap += free
	}

	if cumulativeCap < totalSizeMax {
		return fmt.Errorf(
			"insufficient capacity across repos: need %d bytes, only %d bytes available",
			totalSizeMax, cumulativeCap,
		)
	}

	return nil
}
