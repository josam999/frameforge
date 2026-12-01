package app

import "frameforge/internal/ffx"

// CheckTools lists the external binaries the renderer needs.
func CheckTools() []string { return ffx.CheckTools() }
