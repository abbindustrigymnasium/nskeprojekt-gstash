package main

import (
	"gstash/cmd"
	"io"
	"log"

	"github.com/spf13/cobra"
)

var debug bool

func main() {
	// Initialize the root command
	root := &cobra.Command{
		Use:   "gstash",
		Short: "A simle CLI for gstash",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if debug {
				log.SetFlags(log.LstdFlags | log.Lshortfile)
				log.Println("Debug mode enabled")
			} else {
				log.SetFlags(0)
				log.SetOutput(io.Discard)
			}
		},
	}

	root.PersistentFlags().BoolVar(&debug, "debug", false, "Enable debug logging")

	root.AddCommand(
		cmd.UploadCmd,
		cmd.ViewCmd,
		cmd.DownloadCmd,
		cmd.DeleteCmd,
	)

	if err := root.Execute(); err != nil {
		log.Fatal(err)
	}
}