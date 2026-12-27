package modrinth

import (
	"os"
	"path/filepath"
	"testing"

	modrinthApi "codeberg.org/theepicblock/go-modrinth/modrinth"
	"github.com/packwiz/packwiz/core"
	"github.com/spf13/viper"
)

func TestInstallOptional(t *testing.T) {
	dir := t.TempDir()
	viper.Set("pack-file", filepath.Join(dir, "pack.toml"))
	viper.Set("meta-folder-base", dir)
	viper.Set("meta-folder", "mods")
	t.Cleanup(func() {
		viper.Set("pack-file", nil)
		viper.Set("meta-folder-base", nil)
		viper.Set("meta-folder", nil)
		installCmd.Flags().Set("optional", "false")
	})

	pack := core.Pack{}
	pack.Index.File = "index.toml"
	if err := os.WriteFile(filepath.Join(dir, pack.Index.File), nil, 0600); err != nil {
		t.Fatal(err)
	}
	index, err := pack.LoadIndex()
	if err != nil {
		t.Fatal(err)
	}
	name, filename, env, primary := "example", "example.jar", "client_only", true
	project := &modrinthApi.Project{ID: &name, Slug: &name, Title: &name}
	file := &modrinthApi.File{Filename: &filename, URL: &filename, Primary: &primary, Hashes: map[string]string{"sha512": "abc"}}
	version := &modrinthApi.Version{ID: &name, Environment: &env, Files: []*modrinthApi.File{file}}
	for _, optional := range []bool{false, true} {
		if optional {
			if err := installCmd.ParseFlags([]string{"--optional"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := installVersion(project, version, "", pack, &index); err != nil {
			t.Fatal(err)
		}
		mod, err := core.LoadMod(filepath.Join(dir, "mods", name+core.MetaExtension))
		if err != nil {
			t.Fatal(err)
		}
		if (mod.Option != nil && mod.Option.Optional) != optional {
			t.Fatalf("optional=%t: got option %+v", optional, mod.Option)
		}
	}
}
