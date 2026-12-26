package app

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func rotAround(cx, cy, deg float32) ui.Matrix {
	rad := float64(deg) * math.Pi / 180
	cs := float32(math.Cos(rad))
	sn := float32(math.Sin(rad))
	return ui.Matrix{
		A: cs, C: -sn, X: cx - cs*cx + sn*cy,
		B: sn, D: cs, Y: cy - sn*cx - cs*cy,
	}
}

func roundRectStrokePath(r ui.Rect, radius float32) ui.Path {
	rad := min(radius, r.W/2, r.H/2)
	const k = 0.55228475 // cubic Bezier constant for circular arc
	c := rad * k
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H

	var p ui.Path
	p.MoveTo(x0+rad, y0)
	p.LineTo(x1-rad, y0)
	p.CubeTo(x1-rad+c, y0, x1, y0+rad-c, x1, y0+rad)
	p.LineTo(x1, y1-rad)
	p.CubeTo(x1, y1-rad+c, x1-rad+c, y1, x1-rad, y1)
	p.LineTo(x0+rad, y1)
	p.CubeTo(x0+rad-c, y1, x0, y1-rad+c, x0, y1-rad)
	p.LineTo(x0, y0+rad)
	p.CubeTo(x0, y0+rad-c, x0+rad-c, y0, x0+rad, y0)
	p.Close()
	return p
}

// drawArchitecturalBackdrop renders Scheme 3 (large tilted architectural planes)
// purely via GPU vector primitives, adapting live to Day/Night themes and window size.
func drawArchitecturalBackdrop(p *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	dark := p.Theme().Dark

	// Base gradient canvas.
	var bgFrom, bgTo s.Color
	var skyFrom, skyTo, skyEdge s.Color
	var planeLight, planeSlate, planeBorder s.Color
	var hairline s.Color
	if dark {
		bgFrom = s.Hex("#090B0F")
		bgTo = s.Hex("#11151D")
		skyFrom = s.RGBA(56, 189, 248, 0.16)
		skyTo = s.RGBA(56, 189, 248, 0.02)
		skyEdge = s.RGBA(56, 189, 248, 0.18)
		planeLight = s.RGBA(22, 27, 36, 0.86)
		planeSlate = s.RGBA(19, 25, 34, 0.88)
		planeBorder = s.RGBA(255, 255, 255, 0.06)
		hairline = s.RGBA(56, 189, 248, 0.15)
	} else {
		bgFrom = s.Hex("#F9FAFC")
		bgTo = s.Hex("#EDF2F7")
		skyFrom = s.RGBA(14, 165, 233, 0.19)
		skyTo = s.RGBA(14, 165, 233, 0.03)
		skyEdge = s.RGBA(14, 165, 233, 0.16)
		planeLight = s.RGBA(255, 255, 255, 0.68)
		planeSlate = s.RGBA(226, 236, 245, 0.72)
		planeBorder = s.RGBA(15, 23, 42, 0.05)
		hairline = s.RGBA(14, 165, 233, 0.11)
	}

	p.Clip(r, 0, func() {
		p.FillGradient(r, ui.LinearGradient{From: bgFrom, To: bgTo, Angle: 145}, 0)

		sx := r.W / 1240
		sy := r.H / 775
		sc := min(sx, sy)
		if sc < 0.5 {
			sc = 0.5
		}

		// Three large tilted architectural planes rotated -24 deg around viewport center.
		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		p.Transform(rotAround(cx, cy, -24), func() {
			// Right-upper translucent sky-blue architectural sheet.
			rSky := ui.Rect{
				X: r.X + 580*sx,
				Y: r.Y - 220*sy,
				W: 560 * sx,
				H: 920 * sy,
			}
			radSky := 64 * sc
			p.FillGradient(rSky, ui.LinearGradient{From: skyFrom, To: skyTo, Angle: 135}, radSky)
			pathSky := roundRectStrokePath(rSky, radSky)
			p.StrokePath(&pathSky, 1.4, skyEdge)

			// Left-lower soft white / deep charcoal architectural sheet.
			rLight := ui.Rect{
				X: r.X - 140*sx,
				Y: r.Y + 320*sy,
				W: 780 * sx,
				H: 640 * sy,
			}
			radLight := 68 * sc
			p.Fill(rLight, planeLight, radLight)
			pathLight := roundRectStrokePath(rLight, radLight)
			p.StrokePath(&pathLight, 1.4, planeBorder)

			// Bottom-right subtle slate architectural sheet.
			rSlate := ui.Rect{
				X: r.X + 340*sx,
				Y: r.Y + 480*sy,
				W: 860 * sx,
				H: 560 * sy,
			}
			radSlate := 72 * sc
			p.Fill(rSlate, planeSlate, radSlate)
			pathSlate := roundRectStrokePath(rSlate, radSlate)
			p.StrokePath(&pathSlate, 1.4, planeBorder)
		})

		// Delicate diagonal sky-blue hairline accent cutting across the right half.
		var line ui.Path
		line.MoveTo(r.X+540*sx, r.Y)
		line.LineTo(r.X+980*sx, r.Y+r.H)
		p.StrokePath(&line, 1.0, hairline)
	})
}
