package resources

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed icon.png
var iconPNG []byte

// AppIcon uses the same artwork as the packaged application.
var AppIcon = sync.OnceValue(func() *ui.Bitmap {
	icon, err := ui.DecodeBitmapScaled(iconPNG, 256)
	if err != nil {
		panic(err)
	}
	return icon
})
