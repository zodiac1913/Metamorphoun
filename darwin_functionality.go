//go:build darwin
// +build darwin

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"log"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"Metamorphoun/config"
	"Metamorphoun/service"
	"Metamorphoun/shared"

	"github.com/fogleman/gg"
)

var mbcQuotes []byte
var darwinWallpaperMu sync.Mutex
var darwinWallpaperStopped bool

// osascript runs AppKit on its main thread without System Events permissions.
// Paths are arguments, not executable source; all displays use one screen snapshot.
const darwinWallpaperScript = `
ObjC.import('AppKit');
function run(paths) {
	if (!$.NSThread.isMainThread) {
		throw new Error('AppKit wallpaper helper must run on the main thread');
	}
	const screens = $.NSScreen.screens;
	const count = Number(screens.count);
	if (count === 0 || (paths.length !== 1 && paths.length !== count)) {
		throw new Error('Received ' + paths.length + ' wallpaper paths for ' + count + ' displays');
	}
	for (let i = 0; i < count; i++) {
		const url = $.NSURL.fileURLWithPath($(paths[paths.length === 1 ? 0 : i]));
		const error = Ref();
		if (!$.NSWorkspace.sharedWorkspace.setDesktopImageURLForScreenOptionsError(
			url, screens.objectAtIndex(i), $.NSDictionary.dictionary, error)) {
			throw new Error('Display ' + i + ': ' + ObjC.unwrap(error[0].localizedDescription));
		}
	}
	for (let i = 0; i < count; i++) {
		const expected = paths[paths.length === 1 ? 0 : i];
		const actual = $.NSWorkspace.sharedWorkspace.desktopImageURLForScreen(screens.objectAtIndex(i));
		if (!actual || ObjC.unwrap(actual.path) !== expected) {
			throw new Error('macOS did not apply the wallpaper for display ' + i);
		}
	}
}
`

func init() {
	loadMBCQuotes()
	service.SetSingleWallpaper = setDarwinWallpaper
	service.SetPerScreenWallpapers = setDarwinWallpapers
}

func setDarwinWallpaper(path string) error {
	return setDarwinWallpapers([]string{path})
}

// Scheduler and UI calls share one bounded AppKit helper. A failed assignment
// disables further calls until restart so a stuck macOS service is not hammered.
func setDarwinWallpapers(wallpaperPaths []string) error {
	if len(wallpaperPaths) == 0 {
		return fmt.Errorf("no wallpaper paths provided")
	}
	if !darwinWallpaperMu.TryLock() {
		return fmt.Errorf("a macOS wallpaper assignment is already in progress")
	}
	defer darwinWallpaperMu.Unlock()
	if darwinWallpaperStopped {
		return fmt.Errorf("macOS wallpaper assignments paused after a failed assignment; recover the wallpaper service before restarting Metamorphoun")
	}
	for _, path := range wallpaperPaths {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("wallpaper path must be absolute: %q", path)
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("read wallpaper %q: %w", path, err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("wallpaper must be a nonempty regular file: %q", path)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := append([]string{"-l", "JavaScript", "-e", darwinWallpaperScript, "--"}, wallpaperPaths...)
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", args...).CombinedOutput()
	if ctx.Err() != nil {
		darwinWallpaperStopped = true
		return fmt.Errorf("macOS wallpaper helper timed out; assignments paused until restart: %w", ctx.Err())
	}
	if err != nil {
		darwinWallpaperStopped = true
		return fmt.Errorf("macOS wallpaper assignment failed; assignments paused until restart: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func loadMBCQuotes() {
	mbcData, err := shared.GetStaticFSQuotes("quotes/mbc.json")
	if err != nil {
		fmt.Println("Error loading MBC quotes:", err)
		return
	}
	mbcQuotes = mbcData
}

func SetRandomQuote(currentPic config.PicHistory, img image.Image) (config.PicHistory, image.Image, error) {
	fmt.Println("running setRandomQuote")
	var err error

	//if(len(service.GetScreenInfo())==0) return currentPic, img, nil
	screenInfo := service.GetScreenInfo()[0]
	screenWidth := screenInfo.Width
	screenHeight := screenInfo.Height

	if config.ConfigInstance.MBCMode {
		fmt.Println("mbc mode active, using MBC quotes")
		if len(mbcQuotes) == 0 {
			currentPic.QuoteStatement = "MBC Quotes not loaded"
			currentPic.QuoteAuthor = ""
		} else {
			var quotes []struct {
				Statement string `json:"statement"`
				Author    string `json:"author"`
			}
			err = json.Unmarshal(mbcQuotes, &quotes)
			if err != nil {
				fmt.Printf("JSON unmarshal failed: %v\n", err)
				currentPic.QuoteStatement = "MBC Quotes unmarshal failed"
				currentPic.QuoteAuthor = ""
			} else if len(quotes) > 0 {
				currentMonth := int(time.Now().Month())
				if config.ConfigInstance.MBCMonth != currentMonth {
					config.ConfigInstance.MBCMonth = currentMonth
					config.ConfigInstance.MBCValue++
					if config.ConfigInstance.MBCValue >= len(quotes) {
						config.ConfigInstance.MBCValue = 0
					}
					fmt.Println("Month changed — MBCValue now:", config.ConfigInstance.MBCValue)
				}
				idx := config.ConfigInstance.MBCValue % len(quotes)
				currentPic.QuoteStatement = quotes[idx].Statement
				currentPic.QuoteAuthor = quotes[idx].Author
				fmt.Println("Quote set to:", currentPic.QuoteStatement, "by", currentPic.QuoteAuthor)
			} else {
				currentPic.QuoteStatement = "MBC Quotes empty"
				currentPic.QuoteAuthor = ""
			}
		}
		config.UpdateConfigField("currentQuoteStatement", currentPic.QuoteStatement)
		config.UpdateConfigField("currentQuoteAuthor", currentPic.QuoteAuthor)
		if err := config.SaveConfig(config.ConfigInstance); err != nil {
			fmt.Println("Failed to save MBC config:", err)
		}
	} else {
		currentPic, err = service.GetQuote(currentPic)
		if err != nil {
			fmt.Println("Error getting quote:", err)
			return currentPic, img, err
		}
	}

	fmt.Println("Quote:", currentPic.QuoteStatement)
	fmt.Println("Author:", currentPic.QuoteAuthor)

	dc := gg.NewContextForImage(img)

	initialFontSize, fontPath, shouldReturn, currentPic, err := service.GetFontInfo(currentPic)
	if shouldReturn || err != nil {
		return currentPic, img, err
	}

	currentPic.QuoteFont = fontPath
	currentPic.QuoteFontSize = initialFontSize

	if err := dc.LoadFontFace(fontPath, initialFontSize); err != nil {
		fmt.Println("Error loading font:", err)
		return currentPic, img, err
	}

	authorText, wrappedQuoteText, _, textBoxWidth, textBoxHeight, textBlockX, textBlockY, currentPic := service.CalculateBoxInfo(screenWidth, screenHeight, currentPic, dc)

	textBlockX, textBlockY = service.LocateBox(textBlockX, screenWidth, textBlockY, screenHeight, textBoxWidth, textBoxHeight)

	red, green, blue, shouldReturn, currentPic, err := service.GetBackgroundColor(currentPic)
	if shouldReturn || err != nil {
		return currentPic, img, err
	}

	shouldReturn, currPic, err := service.GetOpacityAndSetBoxBackground(currentPic, dc, red, green, blue, textBlockX, textBlockY, textBoxWidth, textBoxHeight)
	if shouldReturn || err != nil {
		return currentPic, img, err
	}
	currentPic = currPic

	shouldReturn, currPic2, err := service.GetTextColor(red, green, blue, currentPic, dc)
	if shouldReturn || err != nil {
		return currentPic, img, err
	}
	currentPic = currPic2

	service.DrawQuoteText(dc, wrappedQuoteText, authorText, textBlockX, textBlockY, textBoxWidth)

	imgWithQuote := dc.Image()
	return currentPic, imgWithQuote, err
}

// ⚙️ macOS lock screen updater
func ChangeLockScreen(pic config.PicHistory) error {
	lockScreenPath := pic.SaveName

	// macOS doesn't have a direct public API for changing the lock screen image.
	// However, you can change the desktop background for all spaces with AppleScript.
	cmd := exec.Command("osascript", "-e",
		fmt.Sprintf(`tell application "System Events"
            set picture of every desktop to "%s"
        end tell`, lockScreenPath))

	if err := cmd.Run(); err != nil {
		log.Fatalf("Failed to change background: %v", err)
	}

	log.Println("Desktop background updated successfully.")
	return nil
}
func PrintPlatformMessage() {
	fmt.Println("Running Mac OS-specific code")
}
func GetFolderPath(pathNeeded string) string {
	usr, err := user.Current()
	if err != nil {
		fmt.Println("failed to get user home directory:", err)
	}

	// Common base paths
	metamorphounBase := filepath.Join(usr.HomeDir, "Library", "Application Support", "Metamorphoun")
	favPicFolderWithQuote := filepath.Join(metamorphounBase, "Favorites", "Pictures", "WithQuotes")
	favPicFolderWithoutQuote := filepath.Join(metamorphounBase, "Favorites", "Pictures", "WithOutQuotes")

	switch pathNeeded {
	case "fonts":
		return filepath.Join("/System", "Library", "Fonts")
	case "config":
		return metamorphounBase
	case "favorites":
		return filepath.Join(metamorphounBase, "Favorites")
	case "favwithquote":
		return favPicFolderWithQuote
	case "favwithoutquote":
		return favPicFolderWithoutQuote
	case "quotes":
		return filepath.Join(metamorphounBase, "Favorites", "Quotes")
	case "configfile":
		return filepath.Join(metamorphounBase, "config.json")
	case "pictures":
		return filepath.Join(usr.HomeDir, "Pictures")
	case "logs":
		return filepath.Join(metamorphounBase, "Logs")
	case "executable":
		exePath, errEP := os.Executable()
		if errEP != nil {
			fmt.Println("Error:", errEP)
		}
		exeDir := filepath.Dir(exePath)
		staticImagesPath := filepath.Join(exeDir, "shared", "static", "images")
		if _, err := os.Stat(staticImagesPath); os.IsNotExist(err) {
			if cwd, err := os.Getwd(); err == nil {
				cwdStatic := filepath.Join(cwd, "shared", "static", "images")
				if _, err := os.Stat(cwdStatic); err == nil {
					return cwd
				}
			}
		}
		return exeDir
	default:
		return filepath.Join("/usr", "local", "bin", "ZodiSoft", "Metamorphoun") // Local custom install path
	}
}

func AddToStartup() error {
	usr, err := user.Current()
	if err != nil {
		return fmt.Errorf("failed to get user home directory: %w", err)
	}
	plistPath := filepath.Join(usr.HomeDir, "Library", "LaunchAgents", "com.zodisoft.metamorphoun.plist")
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.zodisoft.metamorphoun</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>`, exePath)
	if err := os.WriteFile(plistPath, []byte(plist), 0644); err != nil {
		return fmt.Errorf("failed to write launch agent plist: %w", err)
	}
	log.Println("Application added to macOS startup via LaunchAgent.")
	return nil
}

func RemoveFromStartup() error {
	usr, err := user.Current()
	if err != nil {
		return fmt.Errorf("failed to get user home directory: %w", err)
	}
	plistPath := filepath.Join(usr.HomeDir, "Library", "LaunchAgents", "com.zodisoft.metamorphoun.plist")
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove launch agent plist: %w", err)
	}
	log.Println("Application removed from macOS startup.")
	return nil
}

func hasExistingMetamorphounTab(settingsURL string) bool {
	targetURL := strings.TrimRight(settingsURL, "/")
	for _, browserName := range []string{"Safari", "Google Chrome", "Vivaldi", "Brave Browser", "Microsoft Edge", "Arc", "Chromium"} {
		found, err := macBrowserHasMetamorphounTab(browserName, targetURL)
		if err != nil {
			fmt.Printf("Skipping %s tab probe: %v\n", browserName, err)
			continue
		}
		if found {
			fmt.Printf("Metamorphoun tab found in %s\n", browserName)
			return true
		}
	}
	return false
}

func macBrowserHasMetamorphounTab(browserName string, targetURL string) (bool, error) {
	var script string
	switch browserName {
	case "Safari":
		script = fmt.Sprintf(`if application %q is running then
	tell application %q
		repeat with currentWindow in windows
			repeat with currentTab in tabs of currentWindow
				set tabName to ""
				set tabURL to ""
				try
					set tabName to name of currentTab as text
				end try
				try
					set tabURL to URL of currentTab as text
				end try
				if tabURL starts with %q then return "FOUND"
			end repeat
		end repeat
	end tell
	end if
	return "NOT_FOUND"`, browserName, browserName, targetURL)
	default:
		script = fmt.Sprintf(`if application %q is running then
	tell application %q
		repeat with currentWindow in windows
			repeat with currentTab in tabs of currentWindow
				set tabTitle to ""
				set tabURL to ""
				try
					set tabTitle to title of currentTab as text
				end try
				try
					set tabURL to URL of currentTab as text
				end try
				if tabURL starts with %q then return "FOUND"
			end repeat
		end repeat
	end tell
	end if
	return "NOT_FOUND"`, browserName, browserName, targetURL)
	}

	cmd := exec.Command("osascript")
	cmd.Stdin = strings.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("osascript query failed: %w: %s", err, strings.TrimSpace(string(output)))
	}

	return strings.Contains(string(output), "FOUND"), nil
}
