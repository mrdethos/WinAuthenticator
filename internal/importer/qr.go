package importer

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// ReadQRCodes decodifica o QR code contido numa imagem (PNG, JPG, GIF, BMP, WebP).
func ReadQRCodes(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return DecodeImage(img)
}

// DecodeImage decodifica um QR code de uma imagem já carregada (ex.: captura de tela).
func DecodeImage(img image.Image) ([]string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, err
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	res, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		return nil, err
	}
	return []string{res.GetText()}, nil
}

// ImportFile lê a imagem e devolve todas as contas encontradas.
func ImportFile(path string) ([]otp.Entry, error) {
	texts, err := ReadQRCodes(path)
	if err != nil {
		return nil, err
	}
	var out []otp.Entry
	for _, t := range texts {
		out = append(out, ParseAll(t)...)
	}
	return out, nil
}
