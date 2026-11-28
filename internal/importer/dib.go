package importer

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
)

// DIB é o formato de imagem que o Windows usa na área de transferência
// (CF_DIB). Um print feito com Win+Shift+S chega assim.

var ErrUnsupportedDIB = errors.New("formato de imagem da área de transferência não suportado")

const (
	biRGB       = 0
	biBitfields = 3
)

// DecodeDIB converte um CF_DIB (BITMAPINFOHEADER + pixels) em imagem.
// Suporta 24 e 32 bits por pixel, que é o que os prints usam.
func DecodeDIB(data []byte) (image.Image, error) {
	if len(data) < 40 {
		return nil, ErrUnsupportedDIB
	}
	le := binary.LittleEndian
	headerSize := int(le.Uint32(data[0:4]))
	width := int(int32(le.Uint32(data[4:8])))
	height := int(int32(le.Uint32(data[8:12])))
	bpp := int(le.Uint16(data[14:16]))
	compression := le.Uint32(data[16:20])

	if headerSize < 40 || width <= 0 || height == 0 || width > 16384 || abs(height) > 16384 {
		return nil, ErrUnsupportedDIB
	}
	if bpp != 24 && bpp != 32 {
		return nil, ErrUnsupportedDIB
	}
	if compression != biRGB && !(compression == biBitfields && bpp == 32) {
		return nil, ErrUnsupportedDIB
	}

	offset := headerSize
	if compression == biBitfields && headerSize == 40 {
		offset += 12 // máscaras de cor logo depois do cabeçalho
	}
	bottomUp := height > 0
	height = abs(height)
	stride := ((width*bpp + 31) / 32) * 4
	if offset+stride*height > len(data) {
		return nil, ErrUnsupportedDIB
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bytesPerPixel := bpp / 8
	for y := 0; y < height; y++ {
		srcY := y
		if bottomUp {
			srcY = height - 1 - y // linhas guardadas de baixo para cima
		}
		row := data[offset+srcY*stride:]
		for x := 0; x < width; x++ {
			p := row[x*bytesPerPixel:]
			// Ordem BGR; o alfa dos prints costuma vir zerado, então é ignorado.
			img.SetRGBA(x, y, color.RGBA{R: p[2], G: p[1], B: p[0], A: 255})
		}
	}
	return img, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
