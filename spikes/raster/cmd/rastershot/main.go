// Command rastershot renders the spike 1.3 scene to a PNG and prints timings.
//
//	go run ./raster/cmd/rastershot -w 1920 -h 1080 -t 0.3 -out out/raster.png
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"
	"time"

	"github.com/mago-ui/mago/spikes/raster"
)

func main() {
	w := flag.Int("w", 1920, "width in pixels")
	h := flag.Int("h", 1080, "height in pixels")
	scale := flag.Float64("scale", 1, "device scale")
	t := flag.Float64("t", 0.3, "animation time in seconds")
	out := flag.String("out", "out/raster.png", "output PNG")
	flag.Parse()

	s, err := raster.NewScene(*w, *h, *scale)
	if err != nil {
		log.Fatal(err)
	}
	c := raster.NewCanvas(*w, *h)
	start := time.Now()
	s.RenderFull(c, *t, 1)
	log.Printf("first frame (cold glyph cache): %v, %d cards", time.Since(start).Round(time.Microsecond), s.Cards)

	img := image.NewRGBA(image.Rect(0, 0, *w, *h))
	src := c.Bytes()
	for i := 0; i < len(src); i += 4 { // BGRA → RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s", *out)
}
