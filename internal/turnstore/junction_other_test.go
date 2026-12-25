//go:build !windows

package turnstore

import "errors"

func junction(_, _ string) error { return errors.ErrUnsupported }
