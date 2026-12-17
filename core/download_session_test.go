package core

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func useTempPackwizCache(t *testing.T) string {
	t.Helper()
	cacheDir := t.TempDir()
	viper.Set("cache.directory", cacheDir)
	t.Cleanup(func() { viper.Set("cache.directory", "") })
	return cacheDir
}

func collectDownloads(t *testing.T, mods []*Mod) []CompletedDownload {
	t.Helper()
	session, err := CreateDownloadSession(mods, []string{})
	if err != nil {
		t.Fatalf("CreateDownloadSession() error = %v", err)
	}

	var downloads []CompletedDownload
	for dl := range session.StartDownloads() {
		if dl.File != nil {
			t.Cleanup(func() { _ = dl.File.Close() })
		}
		downloads = append(downloads, dl)
	}
	return downloads
}

func TestStartDownloadsEmptyURL(t *testing.T) {
	for name, mode := range map[string]string{"empty mode": "", "url mode": ModeURL} {
		t.Run(name, func(t *testing.T) {
			useTempPackwizCache(t)

			mod := &Mod{
				Name:     "No URL",
				FileName: "no-url.jar",
				Download: ModDownload{
					Mode:       mode,
					HashFormat: "sha256",
					Hash:       "0000000000000000000000000000000000000000000000000000000000000000",
				},
			}

			downloads := collectDownloads(t, []*Mod{mod})

			if len(downloads) != 1 {
				t.Fatalf("got %d downloads, want 1", len(downloads))
			}
			if downloads[0].Error == nil {
				t.Fatal("got nil error, want an error for the missing download url")
			}
			if downloads[0].Mod != mod {
				t.Errorf("got mod %v, want %v", downloads[0].Mod, mod)
			}
		})
	}
}

func TestStartDownloadsEmptyURLUsesCachedFile(t *testing.T) {
	cacheDir := useTempPackwizCache(t)

	content := []byte("cached file content")
	sum := sha256.Sum256(content)
	importDir := filepath.Join(cacheDir, DownloadCacheImportFolder)
	if err := os.MkdirAll(importDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(importDir, "no-url.jar"), content, 0644); err != nil {
		t.Fatal(err)
	}

	mod := &Mod{
		Name:     "No URL",
		FileName: "no-url.jar",
		Download: ModDownload{
			HashFormat: "sha256",
			Hash:       hex.EncodeToString(sum[:]),
		},
	}

	downloads := collectDownloads(t, []*Mod{mod})

	if len(downloads) != 1 {
		t.Fatalf("got %d downloads, want 1", len(downloads))
	}
	if downloads[0].Error != nil {
		t.Fatalf("got error %v, want the cached file", downloads[0].Error)
	}
	if downloads[0].File == nil {
		t.Fatal("got nil file, want the cached file")
	}
}
