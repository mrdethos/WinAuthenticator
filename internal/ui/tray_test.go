package ui

import (
	"testing"

	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

func TestPlacePanel(t *testing.T) {
	full := winapi.RECT{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	const w, h, m = 320, 200, 12
	icon := func(x, y int32) (winapi.RECT, winapi.POINT) {
		return winapi.RECT{Left: x - 12, Top: y - 20, Right: x + 12, Bottom: y + 20}, winapi.POINT{X: x, Y: y}
	}

	cases := []struct {
		name         string
		work         winapi.RECT
		iconX, iconY int32
		wantX, wantY int32
	}{
		// Barra embaixo: centralizado no ícone, logo acima da barra.
		{"embaixo", winapi.RECT{Right: 1920, Bottom: 1040}, 1500, 1060, 1500 - w/2, 1040 - h - m},
		// Ícone perto da borda direita: o painel não pode sair da tela.
		{"embaixo, canto", winapi.RECT{Right: 1920, Bottom: 1040}, 1900, 1060, 1920 - w - m, 1040 - h - m},
		{"em cima", winapi.RECT{Top: 40, Right: 1920, Bottom: 1080}, 1500, 20, 1500 - w/2, 40 + m},
		{"à esquerda", winapi.RECT{Left: 60, Right: 1920, Bottom: 1080}, 30, 900, 60 + m, 900 - h/2},
		{"à direita", winapi.RECT{Right: 1860, Bottom: 1080}, 1890, 900, 1860 - w - m, 900 - h/2},
		// Barra oculta automaticamente (área de trabalho = tela toda).
		{"oculta", full, 1500, 1060, 1500 - w/2, 1040 - h - m},
	}
	for _, c := range cases {
		anchor, center := icon(c.iconX, c.iconY)
		x, y := placePanel(anchor, center, c.work, full, w, h, m)
		if x != c.wantX || y != c.wantY {
			t.Errorf("%s: got (%d,%d), want (%d,%d)", c.name, x, y, c.wantX, c.wantY)
		}
		if x < c.work.Left || y < c.work.Top || x+w > c.work.Right || y+h > c.work.Bottom {
			t.Errorf("%s: painel fora da área visível", c.name)
		}
	}
}

func TestLockIcon(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32} {
		px := lockIconBGRA(size, 255, 255, 255)
		if len(px) != size*size*4 {
			t.Fatalf("%d: tamanho errado", size)
		}
		opaque, transparent := 0, 0
		for i := 3; i < len(px); i += 4 {
			switch px[i] {
			case 255:
				opaque++
			case 0:
				transparent++
			}
		}
		// Sanidade: tem forma (pixels cheios) e fundo transparente.
		if opaque < size*size/6 || transparent < size*size/4 {
			t.Errorf("%d px: %d opacos, %d transparentes", size, opaque, transparent)
		}
	}
}
