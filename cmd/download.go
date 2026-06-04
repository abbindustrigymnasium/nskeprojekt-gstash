package cmd

import (
	"fmt"
	"gstash/internal"
	"path/filepath"

	"github.com/spf13/cobra"
)

var DownloadCmd = &cobra.Command{
	Use:   "download [vfs path] [local dest]",
	Short: "Download a file or directory from gstash storage",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		vfsPath := args[0]
		localDest := "."
		if len(args) > 1 {
			localDest = args[1]
		}

		// ensure localDest is absolute or valid
		localDest, _ = filepath.Abs(localDest)

		err := internal.DownloadFile(vfsPath, localDest, func(p internal.DownloadProgress) {
			op := p.CurrentOp
			if len(op) > 28 {
				op = op[:25] + "..."
			}
			fmt.Printf(
				"\r\x1b[K%.1f Mbps | %d/%d | %.1f/%.1f MB | %s | %s ETA | %s",
				p.Mbps,
				p.ChunkCurrent, p.ChunkTotal,
				float64(p.BytesDone)/(1024*1024),
				float64(p.BytesTotal)/(1024*1024),
				op, p.ETA, p.Elapsed,
			)
		})

		if err != nil {
			fmt.Printf("\nDownload failed: %v\n", err)
		} else {
			fmt.Println("\nDownload complete.")
		}
		return err
	},
}

func init() {
	DownloadCmd.Flags().IntP("depth", "d", 3, "max tree depth (for directory downloads)")
}
