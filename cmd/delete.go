package cmd

import (
	"fmt"
	"gstash/internal"

	"github.com/spf13/cobra"
)

var DeleteCmd = &cobra.Command{
	Use:   "delete [vfs path]",
	Short: "Delete a file or directory from gstash storage",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		vfsPath := args[0]

		err := internal.DeleteFile(vfsPath, func(p internal.DeleteProgress) {
			op := p.CurrentOp
			if len(op) > 28 {
				op = op[:25] + "..."
			}
			fmt.Printf(
				"\r\x1b[K%d/%d | %.1f MB freed | %s ETA | %s | %s",
				p.ChunkCurrent, p.ChunkTotal,
				float64(p.BytesFreed)/(1024*1024),
				p.ETA, p.Elapsed, op,
			)
		})

		if err != nil {
			fmt.Printf("\nDelete failed: %v\n", err)
		} else {
			fmt.Println("\nDelete complete.")
		}
		return err
	},
}
