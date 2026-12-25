package store

import (
	"os"
	"path/filepath"
	"runtime"
)

const appDirName = "LeMusic"

// AppDir returns the per-user config directory:
//   - macOS:   ~/Library/Application Support/LeMusic
//   - Windows: %APPDATA%\LeMusic
//   - Linux:   $XDG_CONFIG_HOME/LeMusic (or ~/.config/LeMusic)
func AppDir() string {
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, "Library", "Application Support", appDirName)
		}
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("APPDATA")
		if base == "" {
			base = os.TempDir()
		}
		return filepath.Join(base, appDirName)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			base = os.TempDir()
		} else {
			base = filepath.Join(home, ".config")
		}
	}
	return filepath.Join(base, appDirName)
}

// StorePath returns the path for a config file under AppDir.
func StorePath(name string) string {
	return filepath.Join(AppDir(), name)
}

// ReadPath returns the file to read.
func ReadPath(name string) string {
	return StorePath(name)
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
