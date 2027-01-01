package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// systemWallpaperCandidate is a well-known OS wallpaper folder.
type systemWallpaperCandidate struct {
	Name     string
	Title    string
	Location string
}

var wallpaperExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".bmp": true, ".gif": true, ".webp": true, ".heic": true,
}

// systemWallpaperCandidates lists folders where the current OS or desktop
// environment keeps its bundled wallpapers (Linux Mint, Ubuntu, KDE, Windows, macOS).
func systemWallpaperCandidates() []systemWallpaperCandidate {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "linux":
		return []systemWallpaperCandidate{
			{"SystemBackgrounds", "System Wallpapers (/usr/share/backgrounds)", "/usr/share/backgrounds"},
			{"SystemWallpapersKDE", "System Wallpapers (/usr/share/wallpapers)", "/usr/share/wallpapers"},
			{"SystemLocalBackgrounds", "Local Shared Wallpapers (/usr/local/share/backgrounds)", "/usr/local/share/backgrounds"},
			{"UserBackgrounds", "User Wallpapers (~/.local/share/backgrounds)", filepath.Join(home, ".local", "share", "backgrounds")},
		}
	case "windows":
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		return []systemWallpaperCandidate{
			{"SystemWindowsWeb", "Windows Wallpapers", filepath.Join(winDir, "Web", "Wallpaper")},
			{"SystemWindowsWeb4K", "Windows 4K Wallpapers", filepath.Join(winDir, "Web", "4K", "Wallpaper")},
			{"UserPicturesWallpapers", "User Pictures\\Wallpapers", filepath.Join(home, "Pictures", "Wallpapers")},
		}
	case "darwin":
		return []systemWallpaperCandidate{
			{"SystemDesktopPictures", "macOS Desktop Pictures", "/System/Library/Desktop Pictures"},
			{"LibraryDesktopPictures", "Shared Desktop Pictures", "/Library/Desktop Pictures"},
		}
	}
	return nil
}

// hasImages reports whether dir exists and contains at least one image file
// (searching subfolders).
func hasImages(dir string) bool {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return false
	}
	found := false
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entry: keep looking
		}
		if !d.IsDir() && wallpaperExts[strings.ToLower(filepath.Ext(p))] {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// detectSystemWallpaperImages returns enabled, user-editable image sources (for first-run seeding only) for every OS
// wallpaper folder that exists and contains images.
func detectSystemWallpaperImages() []Image {
	var out []Image
	for _, c := range systemWallpaperCandidates() {
		if !hasImages(c.Location) {
			continue
		}
		out = append(out, Image{
			Use: true, Name: c.Name, Title: c.Title, Location: c.Location,
			Operation: "Folder", AllowDistort: true, Inherent: false, // user-owned: editable and removable
		})
	}
	return out
}
