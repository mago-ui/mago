package paint

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // LoadImage reads JPEG
	_ "image/png"  // and PNG
)

// LoadImage decodes a PNG or JPEG file into an Image.
func LoadImage(data []byte) (*Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("paint: image: %w", err)
	}
	return NewImage(img), nil
}
