//go:build windows

package main

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/kbinani/screenshot"
	"golang.org/x/sys/windows"
)

type fakeWallpaperBackend struct {
	count       uint32
	countErr    error
	monitorErr  error
	setErr      error
	assignments []string
}

func (fake *fakeWallpaperBackend) monitorCount() (uint32, error) {
	return fake.count, fake.countErr
}

func (fake *fakeWallpaperBackend) monitorID(index uint32) (string, error) {
	if fake.monitorErr != nil {
		return "", fake.monitorErr
	}
	return fmt.Sprintf("monitor-%d", index), nil
}

func (fake *fakeWallpaperBackend) setWallpaper(id, path string) error {
	if fake.setErr != nil {
		return fake.setErr
	}
	fake.assignments = append(fake.assignments, id+"="+path)
	return nil
}

func TestApplyWindowsMonitorWallpapers(t *testing.T) {
	t.Run("assigns each detected monitor", func(t *testing.T) {
		fake := &fakeWallpaperBackend{count: 3}
		err := applyWindowsMonitorWallpapers(fake, 2, []string{"first.png", "second.png", "extra.png"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"monitor-0=first.png", "monitor-1=second.png"}
		if !reflect.DeepEqual(fake.assignments, want) {
			t.Fatalf("assignments = %v, want %v", fake.assignments, want)
		}
	})

	t.Run("uses COM count when display detection fails", func(t *testing.T) {
		fake := &fakeWallpaperBackend{count: 2}
		if err := applyWindowsMonitorWallpapers(fake, 0, []string{"first.png", "second.png"}); err != nil {
			t.Fatal(err)
		}
		if len(fake.assignments) != 2 {
			t.Fatalf("got %d assignments, want 2", len(fake.assignments))
		}
	})

	for _, tt := range []struct {
		name  string
		fake  fakeWallpaperBackend
		paths []string
		want  string
	}{
		{"empty paths", fakeWallpaperBackend{count: 1}, nil, "no wallpaper paths"},
		{"no monitors", fakeWallpaperBackend{}, []string{"a"}, "no monitors"},
		{"too few paths", fakeWallpaperBackend{count: 2}, []string{"a"}, "not enough wallpaper paths"},
		{"empty path", fakeWallpaperBackend{count: 2}, []string{"a", ""}, "path for monitor 1 is empty"},
		{"invalid path", fakeWallpaperBackend{count: 2}, []string{"a", "bad\x00path"}, "invalid wallpaper path"},
		{"count error", fakeWallpaperBackend{countErr: errors.New("count failed")}, []string{"a"}, "count failed"},
		{"monitor error", fakeWallpaperBackend{count: 1, monitorErr: errors.New("monitor failed")}, []string{"a"}, "monitor failed"},
		{"set error", fakeWallpaperBackend{count: 1, setErr: errors.New("set failed")}, []string{"a"}, "set failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := applyWindowsMonitorWallpapers(&tt.fake, 0, tt.paths)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
			if len(tt.fake.assignments) != 0 {
				t.Fatalf("unexpected assignments: %v", tt.fake.assignments)
			}
		})
	}
}

func TestDesktopWallpaperReadOnly(t *testing.T) {
	if screenshot.NumActiveDisplays() == 0 {
		t.Skip("no interactive displays available")
	}

	err := withDesktopWallpaper(func(wallpaper *desktopWallpaper) error {
		count, err := wallpaper.monitorCount()
		if err != nil {
			return err
		}
		if count == 0 {
			return errors.New("IDesktopWallpaper reported no monitors")
		}
		for i := uint32(0); i < count; i++ {
			id, err := wallpaper.monitorID(i)
			if err != nil {
				return err
			}
			if id == "" {
				return fmt.Errorf("monitor %d has an empty ID", i)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDesktopWallpaperExistingApartment(t *testing.T) {
	if screenshot.NumActiveDisplays() == 0 {
		t.Skip("no interactive displays available")
	}
	for _, tt := range []struct {
		name string
		mode uint32
	}{
		{"STA", windows.COINIT_APARTMENTTHREADED},
		{"MTA", windows.COINIT_MULTITHREADED},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			err := windows.CoInitializeEx(0, tt.mode)
			if errors.Is(err, syscall.Errno(windows.RPC_E_CHANGED_MODE)) {
				t.Skip("thread already has an incompatible COM apartment")
			}
			if err != nil && !errors.Is(err, syscall.Errno(1)) {
				t.Fatal(err)
			}
			defer windows.CoUninitialize()
			if err := withDesktopWallpaper(func(wallpaper *desktopWallpaper) error {
				_, err := wallpaper.monitorCount()
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
