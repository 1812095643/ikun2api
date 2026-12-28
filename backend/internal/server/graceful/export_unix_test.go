//go:build (linux || darwin || freebsd || netbsd || openbsd) && unit

package graceful

// ReloadCoalesceWindowForTest separates intentional consecutive reloads.
const ReloadCoalesceWindowForTest = reloadCoalesceWindow
