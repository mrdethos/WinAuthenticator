package winapi

import (
	"testing"
	"unsafe"
)

// Tamanhos esperados das estruturas C em Windows x64.
func TestStructSizes(t *testing.T) {
	cases := map[string][2]uintptr{
		"NOTIFYICONDATAW":      {unsafe.Sizeof(NOTIFYICONDATAW{}), 976},
		"NOTIFYICONIDENTIFIER": {unsafe.Sizeof(NOTIFYICONIDENTIFIER{}), 40},
		"WNDCLASSEXW":          {unsafe.Sizeof(WNDCLASSEXW{}), 80},
		"MSG":                  {unsafe.Sizeof(MSG{}), 48},
		"PAINTSTRUCT":          {unsafe.Sizeof(PAINTSTRUCT{}), 72},
		"MONITORINFO":          {unsafe.Sizeof(MONITORINFO{}), 40},
		"BITMAPINFOHEADER":     {unsafe.Sizeof(BITMAPINFOHEADER{}), 40},
		"ICONINFO":             {unsafe.Sizeof(ICONINFO{}), 32},
		"OPENFILENAMEW":        {unsafe.Sizeof(OPENFILENAMEW{}), 152},
	}
	for name, c := range cases {
		if c[0] != c[1] {
			t.Errorf("%s: Go %d bytes, Windows espera %d", name, c[0], c[1])
		}
	}
}
