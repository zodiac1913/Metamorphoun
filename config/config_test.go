package config

import (
	"path/filepath"
	"testing"

	"Metamorphoun/enum"
)

func TestStaticTopLevelImagesSourceIsRegisteredByDefault(t *testing.T) {
	originalGetFolderPath := GetFolderPath
	base := t.TempDir()
	GetFolderPath = func(path string) string {
		return filepath.Join(base, path)
	}
	defer func() { GetFolderPath = originalGetFolderPath }()

	wantLocation := filepath.Join(GetFolderPath(enum.PathLoc.Executable), "shared", "static", "images")

	source, ok := findCanonicalImage(canonicalImages(), "MetamorphounImages")
	if !ok {
		t.Fatal("canonical images do not include the top-level static image source")
	}
	if !source.Use || source.Operation != ImageOperationTopLevelFolder || source.Location != wantLocation {
		t.Fatalf("unexpected top-level image source: %+v", source)
	}

	cfg, err := CreateConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findCanonicalImage(cfg.Images, "MetamorphounImages"); !ok {
		t.Fatal("new configs do not include the top-level static image source")
	}
}
