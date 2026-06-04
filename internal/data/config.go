package data

import (
	"encoding/json"
	"log"
	"os"
)

type GstashConfig struct {
	Repos      []string `json:"repos"`
	Encryption struct {
		Algorithm     string `json:"algorithm"`
		KeyDerivation string `json:"keyDerivation"`
		KeySize       int    `json:"keySize"`
	} `json:"encryption"`
	Chunking struct {
		MaxSizeKB        int `json:"maxSizeKB"`
		MaxPaddingPercent int `json:"maxPaddingPercent"`
		VariantsPerChunk int `json:"variantsPerChunk"`
	} `json:"chunking"`
	Network struct {
		Concurrency int    `json:"concurrency"`
		Jitter      bool   `json:"jitter"`
		UserAgent   string `json:"userAgent"`
	} `json:"network"`
	Stealth struct {
		RequestDelayMS int  `json:"requestDelayMS"`
		RandomizePaths bool `json:"randomizePaths"`
		MaxSizePerRepoMB int  `json:"maxSizePerRepoMB"`
	} `json:"stealth"`
}

var Config GstashConfig

func init() {
	data, err := os.ReadFile("config.json")
	if err != nil {
		log.Fatalf("failed to read config: %v", err)
	}
	err = json.Unmarshal(data, &Config)
	if err != nil {
		log.Fatalf("failed to parse config: %v", err)
	}
}
