package data

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

type GstashMeta struct {
	Repos       []Repo     `json:"repos"`
	VFSChildren []VFSChild `json:"vfsChildren"`
}

type Repo struct {
	URL  string `json:"URL"`
	Size int64  `json:"size"`
}

type VFSChild struct {
	Path   string  `json:"path"`
	Size   int64   `json:"size"`
	Sha256 string  `json:"sha256"`
	Chunks []Chunk `json:"chunks"`
}

type Chunk struct {
	Index       int64     `json:"index"`
	Offset      int64     `json:"offset"`
	LogicalSize int64     `json:"logicalSize"`
	Variants    []Variant `json:"variants"`
}

type Variant struct {
	EncryptedSize int64      `json:"encryptedSize"`
	Sha256        string     `json:"sha256"`
	Key           string     `json:"key"`
	IV            string     `json:"iv"`
	Locations     []Location `json:"locations"`
}

type Location struct {
	RepoURL  string `json:"repoURL"`
	RepoPath string `json:"repoPath"`
}

var Meta GstashMeta

func init() {
	data, err := os.ReadFile("gstash_meta.json")
	if err != nil {
		log.Fatalf("failed to read meta: %v", err)
	}
	err = json.Unmarshal(data, &Meta)
	if err != nil {
		log.Fatalf("failed to parse config: %v", err)
	}
}

// SaveMeta persists the in-memory Meta to the JSON file on disk.
// It writes to the same path that init() originally loaded (gstash_meta.json).
func SaveMeta() error {
	// Marshal with indentation for readability
	b, err := json.MarshalIndent(Meta, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// Overwrite the metadata JSON file
	if err := os.WriteFile("gstash_meta.json", b, 0644); err != nil {
		return fmt.Errorf("failed to write metadata file: %w", err)
	}
	return nil
}

// UpdateMeta replaces the in-memory Meta struct and persists it to disk.
func UpdateMeta(newMeta GstashMeta) error {
	Meta = newMeta
	return SaveMeta()
}

// AddRepo adds a new repo entry (or updates existing) to the metadata
func AddRepo(r Repo) error {
	for i, existing := range Meta.Repos {
		if existing.URL == r.URL {
			Meta.Repos[i] = r
			return SaveMeta()
		}
	}
	Meta.Repos = append(Meta.Repos, r)
	return SaveMeta()
}

// AddVFSChild appends a new file/dir entry to the VFSChildren list
func AddVFSChild(c VFSChild) error {
	Meta.VFSChildren = append(Meta.VFSChildren, c)
	return SaveMeta()
}
