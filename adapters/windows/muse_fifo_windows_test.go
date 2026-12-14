//go:build windows

package windows

import "errors"

func museMkfifo(string) error { return errors.New("no named pipes on the file system") }
