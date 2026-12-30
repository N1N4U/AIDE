package aide

import "embed"

//go:embed all:ui/dist
var UIAssets embed.FS

//go:embed deploy/icon.png
var AppIcon []byte
