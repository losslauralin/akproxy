//go:build !linux

package desktop

import (
	"errors"
	"os"
)

func tryFlock(*os.File) (bool, error) {
	return false, errors.New("flock single-instance lock is only used on linux")
}

func unlockFlock(*os.File) error {
	return nil
}
