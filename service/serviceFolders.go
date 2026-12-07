package service

import (
	"Metamorphoun/config"
	"Metamorphoun/enum"
	"Metamorphoun/shared"
	"bytes"
	"fmt"
	"image"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
)

//TODO: Apparently I need to set the binary
//              New Way

func GetBackgroundFolder(imgItem config.Image) (image.Image, string, error) {
	if imgItem.Operation == config.ImageOperationTopLevelFolder {
		return getBundledBackground()
	}
	var allFilePaths []string
	normalizedPath := normalizePath(imgItem.Location)
	filePaths, err := getAllFilePaths(normalizedPath)
	if err != nil {
		fmt.Printf("Error walking the path %v: %v\n", normalizedPath, err)
	} else {
		allFilePaths = append(allFilePaths, filePaths...)
	}

	if len(allFilePaths) < 1 {
		fmt.Println("Error: No pictures found in folder", imgItem.Location, "for", imgItem.Operation)
		return nil, "", nil
	}

	fileRnd := rand.Intn(len(allFilePaths))
	pic := allFilePaths[fileRnd]

	img, err := loadImage(pic)
	if err != nil {
		fmt.Println("failed to fetch image from URL: %w", err)
		return nil, "", err
	}
	return img, pic, nil
}

func getTopLevelImagePaths(files fs.FS, root string) ([]string, error) {
	entries, err := fs.ReadDir(files, root)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".jpg", ".jpeg", ".png", ".bmp", ".gif":
			paths = append(paths, entry.Name())
		}
	}
	return paths, nil
}

// Embedded originals are materialized under the config directory so history
// and image-serving code can use a stable local path in packaged releases.
func getBundledBackground() (image.Image, string, error) {
	const root = "static/images"
	paths, err := getTopLevelImagePaths(shared.StaticFiles, root)
	if err != nil {
		return nil, "", fmt.Errorf("read bundled images: %w", err)
	}
	if len(paths) == 0 {
		return nil, "", fmt.Errorf("no top-level bundled images found")
	}
	name := paths[rand.Intn(len(paths))]
	data, err := shared.StaticFiles.ReadFile(root + "/" + name)
	if err != nil {
		return nil, "", fmt.Errorf("read bundled image %q: %w", name, err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("decode bundled image %q: %w", name, err)
	}
	dir := filepath.Join(GetFolderPath(enum.PathLoc.Config), "bundled-images")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, "", fmt.Errorf("create bundled image directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".image-*")
	if err != nil {
		return nil, "", fmt.Errorf("create bundled image file: %w", err)
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return nil, "", fmt.Errorf("write bundled image %q: %w", name, err)
	}
	if err := temp.Close(); err != nil {
		return nil, "", fmt.Errorf("close bundled image %q: %w", name, err)
	}
	path := filepath.Join(dir, name)
	if err := os.Rename(temp.Name(), path); err != nil {
		return nil, "", fmt.Errorf("publish bundled image %q: %w", name, err)
	}
	return img, path, nil
}

func GetStaticImagesFolder(imgItem config.Image) (image.Image, string, error) {
	var allFilePaths []string
	normalizedPath := normalizePath(imgItem.Location)
	filePaths, err := getAllFilePaths(normalizedPath)
	if err != nil {
		fmt.Printf("Error walking the path %v: %v\n", normalizedPath, err)
	} else {
		allFilePaths = append(allFilePaths, filePaths...)
	}

	//Filter to just files in the static/images folder
	var allFilePathsImages []string
	for _, filePath := range allFilePaths {
		if strings.Contains(filePath, "images") {
			allFilePathsImages = append(allFilePathsImages, filePath)
		}
	}

	for _, filePath := range allFilePathsImages {

		if strings.HasSuffix(filePath, ".jpg") || strings.HasSuffix(filePath, ".png") {
			allFilePathsImages = append(allFilePathsImages, filePath)
		}
	}

	if len(allFilePathsImages) < 1 {
		fmt.Println("Error: No pictures found in folder", imgItem.Location, "for", imgItem.Operation)
		return nil, "", nil
	}

	fileRnd := rand.Intn(len(allFilePathsImages))
	pic := allFilePathsImages[fileRnd]

	img, err := loadImage(pic)
	if err != nil {
		fmt.Println("failed to fetch image from URL: %w", err)
		return nil, "", err
	}
	return img, pic, nil
}
func getAllFilePaths(root string) ([]string, error) {
	var filePaths []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			if strings.HasSuffix(info.Name(), "jpg") ||
				strings.HasSuffix(info.Name(), "png") ||
				strings.HasSuffix(info.Name(), "bmp") ||
				strings.HasSuffix(info.Name(), "gif") {
				filePaths = append(filePaths, path)
			}
		}
		return nil
	})
	return filePaths, err
}

func normalizePath(path string) string {
	convertedPath := strings.ReplaceAll(path, `\`, "/")
	return filepath.Clean(convertedPath)
}
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()
	destinationFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destinationFile.Close()
	_, err = io.Copy(destinationFile, sourceFile)
	if err != nil {
		return err
	}
	err = destinationFile.Sync()
	if err != nil {
		return err
	}
	return nil
}
