package video

import (
	"image"
	"image/draw"
)

// toI420 writes img into dst as I420, width by height: the luma plane, then
// both chroma planes at half the size, in BT.709's limited range, as players
// take HD video to be. A frame of another size is fitted in, centred on
// black; a frame in I420 of the size is taken as it is.
func toI420(img image.Image, dst []byte, width, height int) {
	if y, ok := img.(*image.YCbCr); ok && y.SubsampleRatio == image.YCbCrSubsampleRatio420 && y.Rect == image.Rect(0, 0, width, height) {
		// Already I420, of the size: its planes as they are.
		cw, ch := width/2, height/2
		for r := range height {
			copy(dst[r*width:(r+1)*width], y.Y[r*y.YStride:])
		}
		u, v := dst[width*height:], dst[width*height+cw*ch:]
		for r := range ch {
			copy(u[r*cw:(r+1)*cw], y.Cb[r*y.CStride:])
			copy(v[r*cw:(r+1)*cw], y.Cr[r*y.CStride:])
		}
		return
	}
	rgba := fit(img, width, height)
	ySize, cw := width*height, width/2
	yp, up, vp := dst[:ySize], dst[ySize:ySize+ySize/4], dst[ySize+ySize/4:]
	pix, stride := rgba.Pix, rgba.Stride
	// Two rows at a time, each pair of pixels across them one chroma sample:
	// the pixels read as they lie, as a 4K video's frame is 8 million of them.
	for y := 0; y < height; y += 2 {
		row0 := pix[y*stride : y*stride+width*4]
		row1 := pix[(y+1)*stride : (y+1)*stride+width*4]
		y0 := yp[y*width : (y+1)*width]
		y1 := yp[(y+1)*width : (y+2)*width]
		u, v := up[y/2*cw:(y/2+1)*cw], vp[y/2*cw:(y/2+1)*cw]
		for x := range cw {
			a, b := row0[x*8:x*8+8], row1[x*8:x*8+8]
			r0, g0, b0 := int(a[0]), int(a[1]), int(a[2])
			r1, g1, b1 := int(a[4]), int(a[5]), int(a[6])
			r2, g2, b2 := int(b[0]), int(b[1]), int(b[2])
			r3, g3, b3 := int(b[4]), int(b[5]), int(b[6])
			y0[2*x] = clamp(((47*r0 + 157*g0 + 16*b0 + 128) >> 8) + 16)
			y0[2*x+1] = clamp(((47*r1 + 157*g1 + 16*b1 + 128) >> 8) + 16)
			y1[2*x] = clamp(((47*r2 + 157*g2 + 16*b2 + 128) >> 8) + 16)
			y1[2*x+1] = clamp(((47*r3 + 157*g3 + 16*b3 + 128) >> 8) + 16)
			r, g, bl := (r0+r1+r2+r3)/4, (g0+g1+g2+g3)/4, (b0+b1+b2+b3)/4
			u[x] = clamp(((-26*r - 87*g + 112*bl + 128) >> 8) + 128)
			v[x] = clamp(((112*r - 102*g - 10*bl + 128) >> 8) + 128)
		}
	}
}

func clamp(v int) byte {
	switch {
	case v < 0:
		return 0
	case v > 255:
		return 255
	}
	return byte(v)
}

// fit is img as an RGBA image width by height: as it is when it has that
// size, else scaled to fit (nearest pixel) and centred on black.
func fit(img image.Image, width, height int) *image.RGBA {
	b := img.Bounds()
	if r, ok := img.(*image.RGBA); ok && b.Dx() == width && b.Dy() == height && b.Min == (image.Point{}) {
		return r
	}
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(out, out.Bounds(), image.Black, image.Point{}, draw.Src)
	if b.Dx() == width && b.Dy() == height {
		draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
		return out
	}
	scale := min(float64(width)/float64(b.Dx()), float64(height)/float64(b.Dy()))
	w, h := int(float64(b.Dx())*scale), int(float64(b.Dy())*scale)
	ox, oy := (width-w)/2, (height-h)/2
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	for y := range h {
		sy := min(b.Dy()-1, int(float64(y)/scale))
		for x := range w {
			sx := min(b.Dx()-1, int(float64(x)/scale))
			copy(out.Pix[(oy+y)*out.Stride+(ox+x)*4:][:4], src.Pix[sy*src.Stride+sx*4:][:4])
		}
	}
	return out
}
