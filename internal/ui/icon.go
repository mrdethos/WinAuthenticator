package ui

import "math"

// lockIconBGRA desenha um cadeado com antisserrilhamento (4×4 amostras por
// pixel) e devolve os pixels em BGRA, prontos para virar HICON. Desenhar em
// código, como o original faz com NSBezierPath, deixa o ícone nítido em
// qualquer escala sem precisar de arquivos de imagem.
func lockIconBGRA(size int, r, g, b byte) []byte {
	const ss = 4
	px := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/ss) / float64(size)
					v := (float64(y) + (float64(sy)+0.5)/ss) / float64(size)
					if insideLock(u, v) {
						hits++
					}
				}
			}
			i := (y*size + x) * 4
			px[i], px[i+1], px[i+2] = b, g, r
			px[i+3] = byte(hits * 255 / (ss * ss))
		}
	}
	return px
}

// insideLock diz se o ponto (u, v), em coordenadas de 0 a 1, faz parte do cadeado.
func insideLock(u, v float64) bool {
	const bodyTop = 0.46
	body := insideRoundRect(u, v, 0.16, bodyTop, 0.84, 0.94, 0.10)

	// Arco (alça) do cadeado: meio anel acima do corpo.
	dx, dy := u-0.5, v-bodyTop
	d := math.Hypot(dx, dy)
	shackle := v <= bodyTop && d >= 0.17 && d <= 0.28
	// "Pernas" da alça descendo até o corpo.
	legs := v > bodyTop-0.01 && v < bodyTop+0.06 &&
		((u >= 0.22 && u <= 0.33) || (u >= 0.67 && u <= 0.78))

	// Buraco da fechadura recortado do corpo.
	hole := math.Hypot(u-0.5, v-0.64) <= 0.075 ||
		(u >= 0.465 && u <= 0.535 && v >= 0.64 && v <= 0.80)

	return (body && !hole) || shackle || legs
}

func insideRoundRect(u, v, x0, y0, x1, y1, rad float64) bool {
	if u < x0 || u > x1 || v < y0 || v > y1 {
		return false
	}
	cx := math.Max(x0+rad, math.Min(u, x1-rad))
	cy := math.Max(y0+rad, math.Min(v, y1-rad))
	return math.Hypot(u-cx, v-cy) <= rad
}
