// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/hashicorp/go-multierror"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

const defaultRegenerateImagesBatchSize = 50

var FileCmd = &cobra.Command{
	Use:   "file",
	Short: "Management of uploaded files",
}

var FileRegenerateImagesCmd = &cobra.Command{
	Use:   "regenerate-images [fileIDs]",
	Short: "Regenerate missing previews and thumbnails of image files",
	Long: `Regenerate the preview and thumbnail of each listed file from its original, if they are missing from the file store.

Each file is processed once, however often its ID is given. IDs are sent to the server in batches, and the server only works on a few files at a time.

The result for each file is one of:
  ok         the preview and thumbnail exist now
  disabled   the original is missing too, so the preview and thumbnail were turned off and clients show a generic icon
  failed     regeneration failed and the file was left unchanged; run the command again to retry it
  skipped    the file has no preview or thumbnail, for example because it is not an image
  not_found  no file has this ID

The command exits with an error if any file failed or was not found.`,
	Example: `  # Regenerate the images of two files
  $ mmctl file regenerate-images 8e2qyc3o4ifhxkctpmu1hng6qh tfx1aswrw7fq3dskpz6grd9b9y

  # Regenerate the images of the files listed in ids.txt, one ID per line
  $ mmctl file regenerate-images --file ids.txt`,
	RunE: withClient(fileRegenerateImagesCmdF),
}

func init() {
	FileRegenerateImagesCmd.Flags().String("file", "", "Path to a file listing one file ID per line. Empty lines and lines starting with # are ignored.")
	FileRegenerateImagesCmd.Flags().Int("batch-size", defaultRegenerateImagesBatchSize, fmt.Sprintf("Number of file IDs to send to the server per request, from 1 to %d", model.MaxRegenerateFileImagesIds))

	FileCmd.AddCommand(FileRegenerateImagesCmd)
	RootCmd.AddCommand(FileCmd)
}

func fileRegenerateImagesCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	batchSize, err := cmd.Flags().GetInt("batch-size")
	if err != nil {
		return err
	}
	if batchSize < 1 || batchSize > model.MaxRegenerateFileImagesIds {
		return fmt.Errorf("--batch-size must be between 1 and %d", model.MaxRegenerateFileImagesIds)
	}

	ids := args
	path, err := cmd.Flags().GetString("file")
	if err != nil {
		return err
	}
	if path != "" {
		fromFile, err := readFileIDs(path)
		if err != nil {
			return err
		}
		ids = append(slices.Clone(args), fromFile...)
	}
	if len(ids) == 0 {
		return errors.New("no file IDs given: pass them as arguments or with --file")
	}

	var result *multierror.Error
	var valid []string
	for _, id := range model.RemoveDuplicateStringsNonSort(ids) {
		if !model.IsValidId(id) {
			printer.PrintError(fmt.Sprintf("Invalid file ID: %s", id))
			result = multierror.Append(result, fmt.Errorf("invalid file ID %q", id))
			continue
		}
		valid = append(valid, id)
	}

	for batch := range slices.Chunk(valid, batchSize) {
		fileResults, _, err := c.RegenerateFileImages(context.TODO(), batch)
		if err != nil {
			printer.PrintError(fmt.Sprintf("Failed to regenerate images for %d files starting with %s: %s", len(batch), batch[0], err))
			result = multierror.Append(result, err)
			continue
		}
		for _, fileResult := range fileResults {
			printer.PrintT("{{.FileId}}: {{.Status}}{{if .Error}} ({{.Error}}){{end}}", fileResult)
			switch fileResult.Status {
			case model.RegenerateFileImagesStatusFailed, model.RegenerateFileImagesStatusNotFound:
				result = multierror.Append(result, fmt.Errorf("file %s: %s", fileResult.FileId, fileResult.Status))
			}
		}
	}

	return result.ErrorOrNil()
}

// readFileIDs reads one file ID per line, skipping empty lines and comments.
func readFileIDs(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open file ID list: %w", err)
	}
	defer f.Close()

	var ids []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ids = append(ids, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read file ID list: %w", err)
	}
	return ids, nil
}
