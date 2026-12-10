//go:build !windows

package ui

import "errors"

func launchInstaller(setup string) error {
	return errors.New("update from the store or download the new APK")
}
