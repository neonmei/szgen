//go:build !linux

package tracescmd

import (
	"github.com/neonmei/szgen/internal/app"
	"github.com/spf13/cobra"
)

// execCommand returns nil: tracing a process tree with ptrace only exists on Linux.
func execCommand(*app.Options) *cobra.Command {
	return nil
}
