//go:build !linux && !windows && !darwin

package netstream

func detectTotalRAMMB() int64 {
	return 8192
}
