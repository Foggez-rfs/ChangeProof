//go:build windows

package web

import "os"

func shutdownSignals() []os.Signal {
	return []os.Signal{os.Interrupt}
}
