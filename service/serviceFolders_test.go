package service

import (
	"Metamorphoun/config"
	"Metamorphoun/enum"
	"os"
	"path/filepath"
	"testing"
)

func TestGetTopLevelImagePathsSkipsNestedFolders(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "ChristianPD")
	if err := os.Mkdir(nested, 0755); err != nil {
		t.Fatal(err)
	}
	topLevelImage := filepath.Join(root, "ToniasWV.png")
	nestedImage := filepath.Join(nested, "nested.png")
	for _, path := range []string{topLevelImage, nestedImage, filepath.Join(root, "readme.txt")} {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	paths, err := getTopLevelImagePaths(os.DirFS(root), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "ToniasWV.png" {
		t.Fatalf("top-level image paths = %v; want [ToniasWV.png]", paths)
	}
}

func TestBundledBackgroundWithoutSourceDirectory(t *testing.T) {
	dir := t.TempDir()
	oldGetFolderPath := GetFolderPath
	GetFolderPath = func(path string) string {
		if path != enum.PathLoc.Config {
			t.Fatalf("unexpected path request %q", path)
		}
		return dir
	}
	defer func() { GetFolderPath = oldGetFolderPath }()

	image, path, err := GetBackgroundFolder(config.Image{
		Operation: config.ImageOperationTopLevelFolder,
		Location:  filepath.Join(dir, "nonexistent"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if image == nil || filepath.Dir(path) != filepath.Join(dir, "bundled-images") {
		t.Fatalf("unexpected bundled image or path %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("bundled original was not materialized: %v", err)
	}
}
