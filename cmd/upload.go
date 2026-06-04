package cmd

import (
	"fmt"
	"gstash/internal"

	"github.com/spf13/cobra"
)

var UploadCmd = &cobra.Command{
	Use:   "upload [local path] [virtual path]",
	Short: "Upload a file to gstash with a virtual destination path",
	Args:  cobra.RangeArgs(1, 2),
	Run: func(cmd *cobra.Command, args []string) {
		localPath := args[0]
		virtualPath := ""
		if len(args) > 1 {
			virtualPath = args[1]
		}

		err := internal.UploadFile(localPath, virtualPath, func(p internal.UploadProgress) {
			// Strip "Uploading " prefix and truncate so the
			// whole line stays under ~70 chars and \r works.
			op := trimOp(p.CurrentOp)
			fmt.Printf(
				"\r\x1b[K%.0fMbps %d/%d %.0f/%.0fMB | %s | %s",
				p.Mbps,
				p.ChunkCurrent, p.ChunkTotal,
				float64(p.BytesDone)/(1024*1024),
				float64(p.BytesTotal)/(1024*1024),
				op, p.ETA,
			)
		})

		if err != nil {
			fmt.Printf("\nUpload failed: %v\n", err)
		} else {
			fmt.Println("\nUpload complete.")
		}
	},
}

func trimOp(op string) string {
	// Strip "Uploading " prefix
	if len(op) > 10 && op[:10] == "Uploading " {
		op = op[10:]
	}
	// Truncate to 25 chars max
	if len(op) > 25 {
		op = op[:22] + "..."
	}
	return op
}
