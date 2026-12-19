package modrinth

import (
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	modrinthApi "codeberg.org/theepicblock/go-modrinth/modrinth"
	"github.com/packwiz/packwiz/core"
	"github.com/spf13/cobra"
)

// Maximum number of hashes / project IDs sent to the Modrinth API in a single request
const detectBatchSize = 100

// detectCmd represents the detect command
var detectCmd = &cobra.Command{
	Use:   "detect",
	Short: "Detect .jar files in the mods folder that are available on Modrinth, and replace them with metadata files (experimental)",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Loading modpack...")
		pack, err := core.LoadPack()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		index, err := pack.LoadIndex()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		// Walk files in the mods folder
		var hashes []string
		modPaths := make(map[string][]string)
		err = filepath.Walk("mods", func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".jar") && !strings.HasSuffix(path, ".litemod") {
				return nil
			}
			fmt.Println("Hashing " + path)
			hash, err := hashFileSha512(path)
			if err != nil {
				return err
			}
			if _, seen := modPaths[hash]; !seen {
				hashes = append(hashes, hash)
			}
			modPaths[hash] = append(modPaths[hash], path)
			return nil
		})
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		if len(hashes) == 0 {
			fmt.Println("No .jar files found in the mods folder")
			return
		}
		fmt.Printf("Found %d files, submitting...\n", len(hashes))

		versions := make(map[string]*modrinthApi.Version)
		for batch := range slices.Chunk(hashes, detectBatchSize) {
			res, err := mrDefaultClient.VersionFiles.GetFromHashes(batch, "sha512")
			if err != nil {
				fmt.Printf("Failed to look up files on Modrinth: %v\n", err)
				os.Exit(1)
			}
			for k, v := range res {
				versions[strings.ToLower(k)] = v
			}
		}

		var unmatched []string
		for _, hash := range hashes {
			if versions[hash] == nil || versions[hash].ProjectID == nil {
				delete(versions, hash)
				unmatched = append(unmatched, modPaths[hash]...)
			}
		}
		fmt.Printf("Successfully matched %d files\n", len(versions))
		if len(unmatched) > 0 {
			fmt.Printf("Failed to match the following %d files (they will be left in place):\n", len(unmatched))
			for _, v := range unmatched {
				fmt.Println(v)
			}
		}
		if len(versions) == 0 {
			return
		}

		fmt.Println("Retrieving metadata...")
		var projectIDs []string
		for _, v := range versions {
			if !slices.Contains(projectIDs, *v.ProjectID) {
				projectIDs = append(projectIDs, *v.ProjectID)
			}
		}
		projects := make(map[string]*modrinthApi.Project)
		for batch := range slices.Chunk(projectIDs, detectBatchSize) {
			res, err := mrDefaultClient.Projects.GetMultiple(batch)
			if err != nil {
				fmt.Printf("Failed to retrieve metadata: %v\n", err)
				os.Exit(1)
			}
			for _, p := range res {
				if p.ID != nil {
					projects[*p.ID] = p
				}
			}
		}

		installedProjects := getInstalledProjectIDs(&index)

		fmt.Println("Creating metadata files...")
		created := 0
		for _, hash := range hashes {
			version, ok := versions[hash]
			if !ok {
				continue
			}
			paths := modPaths[hash]
			project, ok := projects[*version.ProjectID]
			if !ok {
				fmt.Printf("Skipping %s: failed to retrieve project %s\n", paths[0], *version.ProjectID)
				continue
			}
			if slices.Contains(installedProjects, *project.ID) {
				fmt.Printf("Skipping %s: project \"%s\" already has a metadata file in this pack (remove the duplicate jar manually if it is not needed)\n", paths[0], getNiceName(project))
				continue
			}

			var file *modrinthApi.File
			for _, f := range version.Files {
				if strings.EqualFold(f.Hashes["sha512"], hash) {
					file = f
					break
				}
			}
			if file == nil {
				fmt.Printf("Skipping %s: matching file not found in version %s\n", paths[0], *version.ID)
				continue
			}

			// Put the metadata file next to the jar it replaces
			err = createFileMetaInDir(project, version, file, pack, &index, filepath.Dir(paths[0]))
			if err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
			installedProjects = append(installedProjects, *project.ID)
			created++
			fmt.Printf("Detected \"%s\" (%s)\n", getNiceName(project), *file.Filename)

			for _, path := range paths {
				err = os.Remove(path)
				if err != nil {
					fmt.Println(err)
					os.Exit(1)
				}
			}
		}
		fmt.Printf("Detection complete! Replaced %d files with Modrinth metadata\n", created)

		err = index.Refresh()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		err = index.Write()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		err = pack.UpdateIndexHash()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		err = pack.Write()
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	},
}

func init() {
	modrinthCmd.AddCommand(detectCmd)
}

func hashFileSha512(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
