// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package bridge

import (
	"fmt"

	"github.com/alptekinsunnetci/macSFTPClient/core/i18n"
)

// T and Tf translate the core's texts; the Turkish source text is the key
// (see package i18n), the same keys as in netio.winSftpClient.
func T(msg string) string { return i18n.T(msg) }

func Tf(format string, args ...any) string { return fmt.Sprintf(i18n.T(format), args...) }
