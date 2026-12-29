//go:build windows

package main

import (
	"Metamorphoun/service"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	desktopWallpaperClass = windows.GUID{Data1: 0xc2cf3110, Data2: 0x460e, Data3: 0x4fc1, Data4: [8]byte{0xb9, 0xd0, 0x8a, 0x1c, 0x0c, 0x9c, 0xc4, 0xbd}}
	desktopWallpaperIID   = windows.GUID{Data1: 0xb92b56a9, Data2: 0x8b55, Data3: 0x4e14, Data4: [8]byte{0x9a, 0x89, 0x01, 0x99, 0xbb, 0xb6, 0xf9, 0x3b}}
	coCreateInstance      = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// The first seven entries follow IUnknown and IDesktopWallpaper's COM vtable.
type desktopWallpaperVTable struct {
	queryInterface            uintptr
	addRef                    uintptr
	release                   uintptr
	setWallpaper              uintptr
	getWallpaper              uintptr
	getMonitorDevicePathAt    uintptr
	getMonitorDevicePathCount uintptr
}

type desktopWallpaper struct {
	vtable *desktopWallpaperVTable
}

type wallpaperMonitorBackend interface {
	monitorCount() (uint32, error)
	monitorID(uint32) (string, error)
	setWallpaper(string, string) error
}

func setWindowsPerScreenWallpapersImpl(paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("no wallpaper paths provided")
	}
	return withDesktopWallpaper(func(wallpaper *desktopWallpaper) error {
		return applyWindowsMonitorWallpapers(wallpaper, len(service.GetScreenInfo()), paths)
	})
}

func withDesktopWallpaper(fn func(*desktopWallpaper) error) error {
	// A COM interface and its apartment must stay on the same OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	if err == nil || errors.Is(err, syscall.Errno(1)) {
		defer windows.CoUninitialize()
	} else if !errors.Is(err, syscall.Errno(windows.RPC_E_CHANGED_MODE)) {
		return fmt.Errorf("initialize COM: %w", err)
	}

	var wallpaper *desktopWallpaper
	hr, _, _ := coCreateInstance.Call(
		uintptr(unsafe.Pointer(&desktopWallpaperClass)),
		0,
		uintptr(windows.CLSCTX_INPROC_SERVER|windows.CLSCTX_LOCAL_SERVER),
		uintptr(unsafe.Pointer(&desktopWallpaperIID)),
		uintptr(unsafe.Pointer(&wallpaper)),
	)
	if err := wallpaperHRESULT("create IDesktopWallpaper", hr); err != nil {
		return err
	}
	if wallpaper == nil {
		return fmt.Errorf("create IDesktopWallpaper: COM returned a nil interface")
	}
	defer syscall.SyscallN(wallpaper.vtable.release, uintptr(unsafe.Pointer(wallpaper)))

	return fn(wallpaper)
}

func applyWindowsMonitorWallpapers(wallpaper wallpaperMonitorBackend, detectedCount int, paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("no wallpaper paths provided")
	}
	count, err := wallpaper.monitorCount()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("no monitors were reported by IDesktopWallpaper")
	}
	targetCount := int(count)
	if detectedCount > 0 && detectedCount < targetCount {
		targetCount = detectedCount
	}
	if len(paths) < targetCount {
		return fmt.Errorf("not enough wallpaper paths for target monitors: monitors=%d paths=%d", targetCount, len(paths))
	}
	for i := 0; i < targetCount; i++ {
		if paths[i] == "" {
			return fmt.Errorf("wallpaper path for monitor %d is empty", i)
		}
		if _, err := windows.UTF16PtrFromString(paths[i]); err != nil {
			return fmt.Errorf("invalid wallpaper path for monitor %d: %w", i, err)
		}
	}
	for i := 0; i < targetCount; i++ {
		id, err := wallpaper.monitorID(uint32(i))
		if err != nil {
			return fmt.Errorf("get monitor %d: %w", i, err)
		}
		if err := wallpaper.setWallpaper(id, paths[i]); err != nil {
			return fmt.Errorf("set wallpaper for monitor %d: %w", i, err)
		}
	}
	return nil
}

func (wallpaper *desktopWallpaper) monitorCount() (uint32, error) {
	var count uint32
	hr, _, _ := syscall.SyscallN(wallpaper.vtable.getMonitorDevicePathCount,
		uintptr(unsafe.Pointer(wallpaper)), uintptr(unsafe.Pointer(&count)))
	if err := wallpaperHRESULT("get monitor count", hr); err != nil {
		return 0, err
	}
	return count, nil
}

func (wallpaper *desktopWallpaper) monitorID(index uint32) (string, error) {
	var id *uint16
	hr, _, _ := syscall.SyscallN(wallpaper.vtable.getMonitorDevicePathAt,
		uintptr(unsafe.Pointer(wallpaper)), uintptr(index), uintptr(unsafe.Pointer(&id)))
	if err := wallpaperHRESULT("get monitor device path", hr); err != nil {
		return "", err
	}
	if id == nil {
		return "", fmt.Errorf("get monitor device path: COM returned a nil path")
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(id))
	return windows.UTF16PtrToString(id), nil
}

func (wallpaper *desktopWallpaper) setWallpaper(id, path string) error {
	monitorID, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return fmt.Errorf("invalid monitor ID: %w", err)
	}
	wallpaperPath, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("invalid wallpaper path: %w", err)
	}
	hr, _, _ := syscall.SyscallN(wallpaper.vtable.setWallpaper,
		uintptr(unsafe.Pointer(wallpaper)), uintptr(unsafe.Pointer(monitorID)), uintptr(unsafe.Pointer(wallpaperPath)))
	return wallpaperHRESULT("IDesktopWallpaper.SetWallpaper", hr)
}

func wallpaperHRESULT(operation string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s failed: HRESULT 0x%08X", operation, uint32(hr))
	}
	return nil
}
