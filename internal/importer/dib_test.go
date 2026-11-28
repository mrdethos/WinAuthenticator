package importer

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// toDIB monta um CF_DIB como o Windows guarda um print: linhas de baixo para
// cima, BGRA, alfa zerado, e o QR no meio de uma "tela" maior.
func toDIB(img image.Image, bpp int, topDown bool) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	stride := ((w*bpp + 31) / 32) * 4
	data := make([]byte, 40+stride*h)
	le := binary.LittleEndian
	le.PutUint32(data[0:], 40)
	le.PutUint32(data[4:], uint32(w))
	height := int32(h)
	if topDown {
		height = -height
	}
	le.PutUint32(data[8:], uint32(height))
	le.PutUint16(data[12:], 1)
	le.PutUint16(data[14:], uint16(bpp))
	for y := 0; y < h; y++ {
		row := y
		if !topDown {
			row = h - 1 - y
		}
		for x := 0; x < w; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			p := data[40+row*stride+x*bpp/8:]
			p[0], p[1], p[2] = byte(bl>>8), byte(g>>8), byte(r>>8)
		}
	}
	return data
}

func screenshotWithQR(t *testing.T, uri string) image.Image {
	t.Helper()
	m, err := qrcode.NewQRCodeWriter().Encode(uri, gozxing.BarcodeFormat_QR_CODE, 220, 220, nil)
	if err != nil {
		t.Fatal(err)
	}
	screen := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 640; x++ {
			screen.Set(x, y, color.RGBA{R: 40, G: 60, B: 90, A: 255}) // fundo escuro
		}
	}
	for y := 0; y < 220; y++ {
		for x := 0; x < 220; x++ {
			screen.Set(300+x, 90+y, m.At(x, y))
		}
	}
	return screen
}

func TestImportScreenshotDIB(t *testing.T) {
	const uri = "otpauth://totp/Print:eu?secret=JBSWY3DPEHPK3PXP&issuer=Print"
	shot := screenshotWithQR(t, uri)
	for _, c := range []struct {
		bpp     int
		topDown bool
	}{{32, false}, {24, false}, {32, true}} {
		img, err := DecodeDIB(toDIB(shot, c.bpp, c.topDown))
		if err != nil {
			t.Fatalf("%d bpp: %v", c.bpp, err)
		}
		entries, err := ImportImage(img)
		if err != nil || len(entries) != 1 || entries[0].Issuer != "Print" {
			t.Fatalf("%d bpp, topDown=%v: %+v %v", c.bpp, c.topDown, entries, err)
		}
	}
}

func TestImportErrors(t *testing.T) {
	blank := image.NewRGBA(image.Rect(0, 0, 200, 200))
	if _, err := ImportImage(blank); !errors.Is(err, ErrNoQR) {
		t.Errorf("imagem sem QR: %v", err)
	}
	m, _ := qrcode.NewQRCodeWriter().Encode("https://exemplo.com", gozxing.BarcodeFormat_QR_CODE, 200, 200, nil)
	if _, err := ImportImage(m); !errors.Is(err, ErrUnsupported) {
		t.Errorf("QR que não é 2FA: %v", err)
	}
	if _, err := DecodeDIB([]byte{1, 2, 3}); !errors.Is(err, ErrUnsupportedDIB) {
		t.Errorf("DIB truncado: %v", err)
	}
	if _, err := ImportText("otpauth://totp/X?secret=JBSWY3DPEHPK3PXP"); err != nil {
		t.Errorf("link colado: %v", err)
	}
}
