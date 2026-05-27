package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	gallerify "github.com/ol1n/gallerify"
	"github.com/ol1n/gallerify/internal/build"
	"github.com/ol1n/gallerify/internal/server"
	"github.com/ol1n/gallerify/internal/skin"
)

func init() {
	skin.FS = gallerify.SkinsFS
}

func main() {
	root := &cobra.Command{
		Use:   "gallerify",
		Short: "Generate platform-native gallery binaries from a photo directory",
	}

	root.AddCommand(serveCmd(), buildCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func serveCmd() *cobra.Command {
	var skinName, metaPath string
	var port int

	cmd := &cobra.Command{
		Use:   "serve <directory>",
		Short: "Serve the gallery locally in the browser (preview mode)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return server.Serve(args[0], skinName, metaPath, port)
		},
	}
	cmd.Flags().StringVarP(&skinName, "skin", "s", "space", fmt.Sprintf("skin name %v", skin.Available))
	cmd.Flags().StringVar(&metaPath, "meta", "", "path to metadata.json (optional)")
	cmd.Flags().IntVarP(&port, "port", "p", 0, "HTTP port (0 = random)")
	return cmd
}

func buildCmd() *cobra.Command {
	var skinName, metaPath, output, platform, title string

	cmd := &cobra.Command{
		Use:   "build <directory>",
		Short: "Build self-contained gallery binaries for the given platform(s)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := build.Options{
				Dir:      args[0],
				SkinName: skinName,
				MetaPath: metaPath,
				Output:   output,
				Platform: platform,
				Title:    title,
			}
			fmt.Printf("Building gallery (skin: %s, platform: %s)...\n", skinName, platform)
			paths, err := build.Build(opts)
			if err != nil {
				return err
			}
			fmt.Printf("\nDone! %d binary(ies) written to %s\n", len(paths), output)
			return nil
		},
	}
	cmd.Flags().StringVarP(&skinName, "skin", "s", "space", fmt.Sprintf("skin name %v", skin.Available))
	cmd.Flags().StringVar(&metaPath, "meta", "", "path to metadata.json (optional)")
	cmd.Flags().StringVarP(&output, "output", "o", "./dist", "output directory")
	cmd.Flags().StringVarP(&platform, "platform", "p", build.CurrentPlatform(), "target platform: darwin|windows|linux|all")
	cmd.Flags().StringVarP(&title, "title", "t", "", "gallery title (defaults to directory name)")
	return cmd
}
