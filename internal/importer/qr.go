package importer

import (
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
)

// Erros com as mesmas mensagens do MacAuthenticator.
var (
	ErrBadImage    = errors.New("não foi possível abrir a imagem")
	ErrNoQR        = errors.New("nenhum QR code foi detectado na imagem")
	ErrUnsupported = errors.New("o QR code não contém contas 2FA suportadas")
)

// ReadQRCodes decodifica o QR code contido numa imagem (PNG, JPG, GIF, BMP, WebP).
func ReadQRCodes(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrBadImage
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, ErrBadImage
	}
	return DecodeImage(img)
}

// DecodeImage decodifica um QR code de uma imagem já carregada (ex.: print).
func DecodeImage(img image.Image) ([]string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, ErrBadImage
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	res, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		return nil, ErrNoQR
	}
	return []string{res.GetText()}, nil
}

// ImportFile lê a imagem e devolve todas as contas encontradas.
func ImportFile(path string) ([]otp.Entry, error) {
	texts, err := ReadQRCodes(path)
	if err != nil {
		return nil, err
	}
	return parseTexts(texts)
}

// ImportImage faz o mesmo para uma imagem já carregada (ex.: print colado).
func ImportImage(img image.Image) ([]otp.Entry, error) {
	texts, err := DecodeImage(img)
	if err != nil {
		return nil, err
	}
	return parseTexts(texts)
}

// ImportText aceita um link otpauth:// ou otpauth-migration:// colado.
func ImportText(text string) ([]otp.Entry, error) {
	return parseTexts([]string{text})
}

func parseTexts(texts []string) ([]otp.Entry, error) {
	var out []otp.Entry
	for _, t := range texts {
		out = append(out, ParseAll(t)...)
	}
	if len(out) == 0 {
		return nil, ErrUnsupported
	}
	return out, nil
}
