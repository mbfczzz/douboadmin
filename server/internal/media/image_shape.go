package media

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
)

// ImageShape reads only an image header. OSS image/info is the fallback for
// formats not decoded by the standard library and for historical assets.
func ImageShape(file io.Reader) (int, int, error) {
	config, _, err := image.DecodeConfig(file)
	if err != nil || config.Width < 1 || config.Height < 1 {
		return 0, 0, fmt.Errorf("invalid image shape")
	}
	return config.Width, config.Height, nil
}
