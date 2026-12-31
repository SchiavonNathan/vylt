package brand

import (
	"image"
	"image/color"
	"math"
)

// Mood controls the reactive expression & palette of Bento-Bot inside the Vylt app.
type Mood uint8

const (
	// MoodDefault is the classic approved Bento-Bot (cyan headset, mint-cyan charge bar, happy mint eyes).
	MoodDefault Mood = iota
	// MoodCharging shows bright cyan accents with a glowing electric bolt between happy eyes.
	MoodCharging
	// MoodLow switches to warm amber alert styling with sleepy eyes and a low charge bar.
	MoodLow
	// MoodSearching is used in the Empty State (no peripherals found) with curious side-looking eyes.
	MoodSearching
	// MoodMedia is used when media is actively playing, turning the eyes into neon equalizer bars.
	MoodMedia
	// MoodHover is the playful mouse-hover reaction (1 upbeat hop + wink ^ <, then gentle resting smile).
	MoodHover
	// MoodPeekRight glances happily to the right when the user hovers over peripheral items in the taskbar.
	MoodPeekRight
	// MoodCelebrate bursts with electric energy when a peripheral is plugged in to charge.
	MoodCelebrate
	// MoodFocus shows a calm zen indigo/violet study aesthetic with minimalist rounded glasses and steady focus eyes.
	MoodFocus
)

// AnimFrameCount returns the number of discrete cached animation frames for a mood (designed for ~8 FPS).
// Frame 0 is always the canonical static pose used for icons, Store tiles, and deterministic golden snapshots.
func AnimFrameCount(m Mood) uint8 {
	switch m {
	case MoodDefault:
		return 24 // 3.0s loop: gentle breathing + natural 3-step blink
	case MoodCharging:
		return 12 // 1.5s loop: filling charge bar wave + pulsing yellow bolt + blink
	case MoodLow:
		return 16 // 2.0s loop: amber/red low-battery pulse + sleepy heavy blink
	case MoodSearching:
		return 16 // 2.0s loop: pupils scanning right -> center -> left -> blink + top 3-dot radar
	case MoodMedia:
		return 12 // 1.5s loop: 5-bar neon equalizer + rhythmic headset earcup glow
	case MoodHover:
		return 10 // frames 0..4: one greeting hop + wink (^ <); frames 5..9: calm resting smile loop
	case MoodPeekRight:
		return 1 // steady curious glance toward the hovered peripheral
	case MoodCelebrate:
		return 8 // energetic plug-in celebration hop + glowing electric bolt + sparkles
	case MoodFocus:
		return 16 // 2.0s loop: calm zen focus breathing, soft indigo/violet pulse + steady blink
	default:
		return 1
	}
}

// HoverAnimFrame maps elapsed ticks since hover-enter to a non-looping entry hop (0..4)
// followed by a calm breathing smile loop (5..9), so hovering doesn't bounce endlessly.
func HoverAnimFrame(elapsedTicks uint32) uint8 {
	if elapsedTicks < 5 {
		return uint8(elapsedTicks)
	}
	return 5 + uint8((elapsedTicks-5)%5)
}

type vec2 struct{ x, y float64 }

type colF struct{ r, g, b, a float64 }

func rgbF(r, g, b uint8) colF {
	return colF{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0, 1.0}
}

func rgbaF(r, g, b, a uint8) colF {
	return colF{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0, float64(a) / 255.0}
}

func lerpCol(a, b colF, t float64) colF {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return colF{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
		a: a.a + (b.a-a.a)*t,
	}
}

func linGradT(x, y, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	den := dx*dx + dy*dy
	if den <= 1e-9 {
		return 0
	}
	t := ((x-x1)*dx + (y-y1)*dy) / den
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// Porter-Duff source-over on straight-alpha floats, returning straight-alpha result.
func over(dst, src colF, cov float64) colF {
	sa := src.a * cov
	if sa <= 0 {
		return dst
	}
	if sa >= 1 {
		return colF{src.r, src.g, src.b, 1}
	}
	outA := sa + dst.a*(1-sa)
	if outA <= 1e-9 {
		return colF{}
	}
	return colF{
		r: (src.r*sa + dst.r*dst.a*(1-sa)) / outA,
		g: (src.g*sa + dst.g*dst.a*(1-sa)) / outA,
		b: (src.b*sa + dst.b*dst.a*(1-sa)) / outA,
		a: outA,
	}
}

func smoothCov(sdf, aa float64) float64 {
	if sdf <= -aa {
		return 1
	}
	if sdf >= aa {
		return 0
	}
	return 0.5 - sdf/(2*aa)
}

func sdRoundedRect(px, py, x, y, w, h, r float64) float64 {
	cx := x + w*0.5
	cy := y + h*0.5
	bx := w*0.5 - r
	by := h*0.5 - r
	qx := math.Abs(px-cx) - bx
	qy := math.Abs(py-cy) - by
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

func sdCircle(px, py, cx, cy, r float64) float64 {
	return math.Hypot(px-cx, py-cy) - r
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	den := bax*bax + bay*bay
	h := 0.0
	if den > 1e-9 {
		h = (pax*bax + pay*bay) / den
		if h < 0 {
			h = 0
		} else if h > 1 {
			h = 1
		}
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdPolyline(px, py float64, pts []vec2) float64 {
	best := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		d := sdSegment(px, py, pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y)
		if d < best {
			best = d
		}
	}
	return best
}

func evalCubic(p0, p1, p2, p3 vec2, t float64) vec2 {
	u := 1 - t
	u2 := u * u
	t2 := t * t
	return vec2{
		x: u2*u*p0.x + 3*u2*t*p1.x + 3*u*t2*p2.x + t2*t*p3.x,
		y: u2*u*p0.y + 3*u2*t*p1.y + 3*u*t2*p2.y + t2*t*p3.y,
	}
}

func sampleCubic(p0, p1, p2, p3 vec2, steps int) []vec2 {
	pts := make([]vec2, steps+1)
	for i := 0; i <= steps; i++ {
		pts[i] = evalCubic(p0, p1, p2, p3, float64(i)/float64(steps))
	}
	return pts
}

func ptInPoly(px, py float64, poly []vec2) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i].x, poly[i].y
		xj, yj := poly[j].x, poly[j].y
		if ((yi > py) != (yj > py)) && (px < (xj-xi)*(py-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func sdPoly(px, py float64, poly []vec2) float64 {
	best := math.Inf(1)
	n := len(poly)
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		d := sdSegment(px, py, poly[i].x, poly[i].y, poly[j].x, poly[j].y)
		if d < best {
			best = d
		}
	}
	if ptInPoly(px, py, poly) {
		return -best
	}
	return best
}

// Precomputed polylines matching the exact SVG paths from the approved Figma Bento-Bot (128x128 viewBox).
var (
	headbandPts      []vec2
	leftEyeHappy     []vec2
	rightEyeHappy    []vec2
	leftEyeHalf      []vec2
	rightEyeHalf     []vec2
	leftEyeCharging  []vec2
	rightEyeCharging []vec2
	lowMouthPts      []vec2
	hoverSmilePts    []vec2
	// Frames 0..4: single friendly greeting hop + settle; frames 5..9: calm resting pose (0 bounce).
	hoverJumpY = [10]float64{-2.6, -5.2, -2.4, 0.6, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0}
	// Energetic double-hop for plug-in celebration.
	celebrateJumpY = [8]float64{-3.0, -5.8, -2.4, 0.0, -2.2, -4.4, -1.6, 0.0}
	// Compact central bolt leaving generous ~8px breathing room to each eye at 18–22px sizes.
	chargingBolt = []vec2{
		{65.2, 69.0},
		{59.2, 81.8},
		{64.2, 81.8},
		{61.8, 94.0},
		{69.2, 80.0},
		{64.2, 80.0},
	}
	// 12 smooth harmonic equalizer bar height patterns (bottom anchored at y=94) for MoodMedia.
	mediaEqHeights = [12][5]float64{
		{17, 25, 20, 27, 15}, // frame 0: canonical golden pose
		{20, 22, 24, 23, 18}, // frame 1
		{24, 18, 27, 19, 22}, // frame 2
		{19, 23, 24, 16, 25}, // frame 3
		{14, 27, 19, 20, 22}, // frame 4
		{18, 24, 15, 25, 18}, // frame 5
		{25, 19, 17, 27, 15}, // frame 6
		{22, 15, 22, 24, 20}, // frame 7
		{18, 16, 26, 20, 25}, // frame 8
		{15, 21, 24, 17, 21}, // frame 9
		{20, 26, 19, 22, 16}, // frame 10
		{21, 27, 18, 25, 14}, // frame 11
	}
	mediaEqColors = [5]colF{
		rgbF(56, 189, 248),
		rgbF(45, 212, 191),
		rgbF(52, 211, 153),
		rgbF(56, 189, 248),
		rgbF(167, 139, 250),
	}
	// Minimalist 3-point crown for Rank S (tier >= 2) seated cleanly atop the headband.
	tierSCrownPoly = []vec2{
		{48.5, 13.5},
		{46.5, 5.2},
		{56.0, 9.6},
		{64.0, 2.2},
		{72.0, 9.6},
		{81.5, 5.2},
		{79.5, 13.5},
	}
)

func init() {
	// Path: M18 72 V60 C18 33.49 38.6 14 64 14 C89.4 14 110 33.49 110 60 V72
	headbandPts = append(headbandPts, vec2{18, 72})
	leftArc := sampleCubic(vec2{18, 60}, vec2{18, 33.49}, vec2{38.6, 14}, vec2{64, 14}, 20)
	rightArc := sampleCubic(vec2{64, 14}, vec2{89.4, 14}, vec2{110, 33.49}, vec2{110, 60}, 20)
	headbandPts = append(headbandPts, leftArc...)
	headbandPts = append(headbandPts, rightArc[1:]...)
	headbandPts = append(headbandPts, vec2{110, 72})

	// Classic eyes: M42 84 C45 74 55 74 58 84 and M70 84 C73 74 83 74 86 84
	leftEyeHappy = sampleCubic(vec2{42, 84}, vec2{45, 74}, vec2{55, 74}, vec2{58, 84}, 14)
	rightEyeHappy = sampleCubic(vec2{70, 84}, vec2{73, 74}, vec2{83, 74}, vec2{86, 84}, 14)

	// Half-closed eyes for smooth 3-step natural blink transition
	leftEyeHalf = sampleCubic(vec2{42, 83}, vec2{45, 78.5}, vec2{55, 78.5}, vec2{58, 83}, 10)
	rightEyeHalf = sampleCubic(vec2{70, 83}, vec2{73, 78.5}, vec2{83, 78.5}, vec2{86, 83}, 10)

	// Wider-spaced eyes for MoodCharging so the central bolt has crisp visual breathing room at 18–22px.
	leftEyeCharging = sampleCubic(vec2{37.5, 84}, vec2{40.0, 75}, vec2{48.5, 75}, vec2{51.0, 84}, 14)
	rightEyeCharging = sampleCubic(vec2{77.0, 84}, vec2{79.5, 75}, vec2{88.0, 75}, vec2{90.5, 84}, 14)

	// Sleepy/worried mouth for MoodLow
	lowMouthPts = sampleCubic(vec2{56, 95}, vec2{60, 91}, vec2{68, 91}, vec2{72, 95}, 10)

	// Cheerful little smile arc for MoodHover
	hoverSmilePts = sampleCubic(vec2{57, 90}, vec2{61, 96}, vec2{67, 96}, vec2{71, 90}, 10)
}

type bentoPalette struct {
	band1, band2     colF
	cup1, cup2       colF
	body1, body2     colF
	bodyStroke       colF
	visor            colF
	bar1, bar2, bar3 colF
	eye              colF
	cheek            colF
}

func paletteForMood(m Mood) bentoPalette {
	switch m {
	case MoodCharging:
		return bentoPalette{
			band1: rgbF(56, 189, 248), band2: rgbF(6, 182, 212),
			cup1: rgbF(56, 189, 248), cup2: rgbF(2, 132, 199),
			body1: rgbF(34, 48, 71), body2: rgbF(17, 24, 39),
			bodyStroke: rgbF(56, 189, 248),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(125, 211, 252), bar2: rgbF(56, 189, 248), bar3: rgbF(6, 182, 212),
			eye:   rgbF(56, 189, 248),
			cheek: rgbaF(125, 211, 252, 185),
		}
	case MoodLow:
		return bentoPalette{
			band1: rgbF(251, 191, 36), band2: rgbF(249, 115, 22),
			cup1: rgbF(245, 158, 11), cup2: rgbF(234, 88, 12),
			body1: rgbF(44, 34, 28), body2: rgbF(23, 18, 15),
			bodyStroke: rgbF(245, 158, 11),
			visor:      rgbF(11, 9, 7),
			bar1:       rgbF(245, 158, 11), bar2: rgbF(249, 115, 22), bar3: rgbF(239, 68, 68),
			eye:   rgbF(251, 191, 36),
			cheek: rgbaF(249, 115, 22, 175),
		}
	case MoodSearching:
		return bentoPalette{
			band1: rgbF(129, 140, 248), band2: rgbF(56, 189, 248),
			cup1: rgbF(129, 140, 248), cup2: rgbF(79, 70, 229),
			body1: rgbF(34, 43, 66), body2: rgbF(17, 22, 37),
			bodyStroke: rgbF(129, 140, 248),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(129, 140, 248), bar2: rgbF(56, 189, 248), bar3: rgbF(56, 189, 248),
			eye:   rgbF(165, 180, 252),
			cheek: rgbaF(129, 140, 248, 160),
		}
	case MoodMedia:
		return bentoPalette{
			band1: rgbF(52, 211, 153), band2: rgbF(56, 189, 248),
			cup1: rgbF(45, 212, 191), cup2: rgbF(2, 132, 199),
			body1: rgbF(34, 48, 71), body2: rgbF(17, 24, 39),
			bodyStroke: rgbF(45, 212, 191),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(167, 139, 250), bar2: rgbF(56, 189, 248), bar3: rgbF(52, 211, 153),
			eye:   rgbF(52, 211, 153),
			cheek: rgbaF(56, 189, 248, 178),
		}
	case MoodHover:
		return bentoPalette{
			band1: rgbF(110, 231, 183), band2: rgbF(56, 189, 248),
			cup1: rgbF(103, 232, 249), cup2: rgbF(14, 165, 233),
			body1: rgbF(38, 56, 82), body2: rgbF(17, 26, 44),
			bodyStroke: rgbF(103, 232, 249),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(52, 211, 153), bar2: rgbF(253, 224, 71), bar3: rgbF(56, 189, 248),
			eye:   rgbF(52, 211, 153),
			cheek: rgbaF(251, 113, 133, 215),
		}
	case MoodCelebrate:
		return bentoPalette{
			band1: rgbF(253, 224, 71), band2: rgbF(56, 189, 248),
			cup1: rgbF(125, 211, 252), cup2: rgbF(52, 211, 153),
			body1: rgbF(36, 56, 84), body2: rgbF(17, 26, 44),
			bodyStroke: rgbF(253, 224, 71),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(253, 224, 71), bar2: rgbF(52, 211, 153), bar3: rgbF(56, 189, 248),
			eye:   rgbF(103, 232, 249),
			cheek: rgbaF(253, 224, 71, 220),
		}
	case MoodFocus:
		return bentoPalette{
			band1: rgbF(129, 140, 248), band2: rgbF(167, 139, 250),
			cup1: rgbF(167, 139, 250), cup2: rgbF(109, 40, 217),
			body1: rgbF(36, 33, 62), body2: rgbF(19, 17, 36),
			bodyStroke: rgbF(129, 140, 248),
			visor:      rgbF(10, 9, 22),
			bar1:       rgbF(129, 140, 248), bar2: rgbF(167, 139, 250), bar3: rgbF(196, 181, 253),
			eye:   rgbF(196, 181, 253),
			cheek: rgbaF(167, 139, 250, 185),
		}
	default: // MoodDefault — exact approved Figma Bento-Bot Classic
		return bentoPalette{
			band1: rgbF(56, 189, 248), band2: rgbF(6, 182, 212),
			cup1: rgbF(56, 189, 248), cup2: rgbF(2, 132, 199),
			body1: rgbF(34, 48, 71), body2: rgbF(17, 24, 39),
			bodyStroke: rgbF(56, 189, 248),
			visor:      rgbF(7, 11, 20),
			bar1:       rgbF(52, 211, 153), bar2: rgbF(56, 189, 248), bar3: rgbF(6, 182, 212),
			eye:   rgbF(52, 211, 153),
			cheek: rgbaF(56, 189, 248, 178),
		}
	}
}

// evalBentoBot samples the Bento-Bot vector at viewBox coordinate (fx, fy) in 0..128.
// Frame 0 is always the canonical static pose; frames 1..AnimFrameCount(mood)-1 drive fluid ~8 FPS animations.
func evalBentoBot(fx, fy, aa, smallBoost float64, showCheeks bool, mood Mood, frame uint8, pal bentoPalette) colF {
	var out colF
	nFrames := AnimFrameCount(mood)
	if nFrames > 1 {
		frame = frame % nFrames
	} else {
		frame = 0
	}

	// Precompute per-frame dynamic accents (0 on frame 0 so static pose is 100% canonical)
	cupGlow := 0.0
	borderPulse := 0.0
	if mood == MoodHover {
		// Single smooth greeting hop (frames 0..4), then calm settled smile (frames 5..9)
		jy := hoverJumpY[frame%10]
		fy -= jy
		hop := math.Max(0, -jy/5.2)
		if frame < 5 {
			cupGlow = 0.22 + hop*0.42
			borderPulse = 0.18 + hop*0.36
		} else {
			breath := 0.5 + 0.5*math.Sin(float64(frame-5)*2.0*math.Pi/5.0)
			cupGlow = 0.12 + breath*0.14
			borderPulse = 0.10 + breath*0.12
		}
	} else if mood == MoodCelebrate {
		jy := celebrateJumpY[frame%8]
		fy -= jy
		hop := -jy / 5.8
		cupGlow = 0.30 + hop*0.50
		borderPulse = 0.25 + hop*0.45
	} else if frame > 0 {
		switch mood {
		case MoodMedia:
			// Rhythmic earcup glow on beat peaks
			beat := 0.5 + 0.5*math.Sin(float64(frame)*math.Pi/2.0)
			cupGlow = beat * 0.42
			borderPulse = beat * 0.30
		case MoodCharging:
			pulse := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/12.0)
			borderPulse = pulse * 0.32
			cupGlow = pulse * 0.20
		case MoodLow:
			alert := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/8.0)
			borderPulse = alert * 0.45
		case MoodFocus:
			zen := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/16.0)
			cupGlow = zen * 0.26
			borderPulse = zen * 0.34
		}
	}

	// 1. Headset headband (stroke-width 10, slightly boosted at <=24px for crisp silhouette)
	bandHalf := 5.0 + smallBoost*0.9
	dBand := sdPolyline(fx, fy, headbandPts) - bandHalf
	if cov := smoothCov(dBand, aa); cov > 0 {
		t := linGradT(fx, fy, 20, 16, 108, 74)
		col := lerpCol(pal.band1, pal.band2, t)
		if cupGlow > 0 {
			col = lerpCol(col, rgbF(167, 243, 208), cupGlow*0.45)
		}
		out = over(out, col, cov)
	}

	// 2. Left & right earcups
	dLeftCup := sdRoundedRect(fx, fy, 8, 58, 16, 34, 8)
	dRightCup := sdRoundedRect(fx, fy, 104, 58, 16, 34, 8)
	dCup := math.Min(dLeftCup, dRightCup)
	if cov := smoothCov(dCup, aa); cov > 0 {
		t := linGradT(fx, fy, 8, 54, 22, 94)
		if fx > 64 {
			t = linGradT(fx, fy, 104, 54, 118, 94)
		}
		col := lerpCol(pal.cup1, pal.cup2, t)
		if cupGlow > 0 {
			col = lerpCol(col, rgbF(165, 243, 252), cupGlow)
		}
		out = over(out, col, cov)
	}

	// 3. Bento card body fill (rect 22, 34, 84x82, rx=22) + cyan/mood stroke (width 3)
	dBody := sdRoundedRect(fx, fy, 22, 34, 84, 82, 22)
	strokeHalf := 1.5 + smallBoost*0.75
	if cov := smoothCov(dBody, aa); cov > 0 {
		t := linGradT(fx, fy, 22, 36, 106, 116)
		out = over(out, lerpCol(pal.body1, pal.body2, t), cov)
	}
	dBodyStroke := math.Abs(dBody) - strokeHalf
	if cov := smoothCov(dBodyStroke, aa); cov > 0 {
		bCol := pal.bodyStroke
		if borderPulse > 0 {
			if mood == MoodLow {
				bCol = lerpCol(bCol, rgbF(239, 68, 68), borderPulse)
			} else if mood == MoodFocus {
				bCol = lerpCol(bCol, rgbF(221, 214, 254), borderPulse)
			} else {
				bCol = lerpCol(bCol, rgbF(186, 230, 253), borderPulse)
			}
		}
		out = over(out, bCol, cov)
	}

	// 4. Top battery level bar (rect 38, 45, 52x6, rx=3)
	barH := 6.0 + smallBoost*0.8
	switch mood {
	case MoodLow:
		// Track + pulsing low-battery segment on the left
		dTrack := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dTrack, aa); cov > 0 {
			out = over(out, rgbF(51, 38, 30), cov)
		}
		dLow := sdRoundedRect(fx, fy, 38, 45, 18, barH, 3)
		if cov := smoothCov(dLow, aa); cov > 0 {
			lowCol := pal.bar1
			if frame > 0 {
				// Alert heartbeat between amber and bright red
				pulse := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/8.0)
				lowCol = lerpCol(rgbF(245, 158, 11), rgbF(239, 68, 68), pulse)
			}
			out = over(out, lowCol, cov)
		}

	case MoodSearching:
		// 3 scanning radar dots across the top slot
		dotX := [3]float64{50, 64, 78}
		activeIdx := -1
		if frame > 0 {
			activeIdx = int((frame / 2) % 3)
		}
		for i := 0; i < 3; i++ {
			r := 3.3 + smallBoost*0.3
			col := lerpCol(pal.bar1, pal.bar2, float64(i)*0.5)
			if activeIdx >= 0 {
				if i == activeIdx {
					r += 1.0
					col = rgbF(224, 231, 255)
				} else {
					col = lerpCol(col, rgbF(30, 41, 59), 0.55)
				}
			}
			if cov := smoothCov(sdCircle(fx, fy, dotX[i], 48, r), aa); cov > 0 {
				out = over(out, col, cov)
			}
		}

	case MoodCharging:
		if frame == 0 {
			// Canonical static pose: full cyan bar
			dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
			if cov := smoothCov(dBar, aa); cov > 0 {
				t := linGradT(fx, fy, 38, 47, 90, 47)
				out = over(out, lerpCol(pal.bar1, pal.bar3, t), cov)
			}
		} else {
			// Animated dark track + progressively filling energy wave
			dTrack := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
			if cov := smoothCov(dTrack, aa); cov > 0 {
				out = over(out, rgbF(22, 35, 54), cov)
			}
			// Fill grows smoothly from 30% -> 100% across frames 1..9, then holds gleaming on 10..11
			fillFrac := 1.0
			if frame <= 8 {
				fillFrac = 0.28 + (float64(frame)/8.0)*0.72
			}
			fillW := 52.0 * fillFrac
			dFill := sdRoundedRect(fx, fy, 38, 45, fillW, barH, 3)
			if cov := smoothCov(dFill, aa); cov > 0 {
				t := linGradT(fx, fy, 38, 47, 38+fillW, 47)
				c := lerpCol(rgbF(52, 211, 153), rgbF(56, 189, 248), t)
				// Bright leading tip
				if t > 0.72 {
					c = lerpCol(c, rgbF(224, 242, 254), (t-0.72)/0.28*0.8)
				}
				out = over(out, c, cov)
			}
		}

	case MoodMedia:
		dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dBar, aa); cov > 0 {
			t := linGradT(fx, fy, 38, 47, 90, 47)
			if frame > 0 {
				t = math.Mod(t+float64(frame)/12.0, 1.0)
			}
			var c colF
			if t < 0.5 {
				c = lerpCol(pal.bar1, pal.bar2, t*2.0)
			} else {
				c = lerpCol(pal.bar2, pal.bar3, (t-0.5)*2.0)
			}
			out = over(out, c, cov)
		}

	case MoodHover:
		// Sparkling festive bar gliding across mint -> gold -> cyan
		dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dBar, aa); cov > 0 {
			t := math.Mod(linGradT(fx, fy, 38, 47, 90, 47)+float64(frame)/10.0, 1.0)
			var c colF
			if t < 0.5 {
				c = lerpCol(pal.bar1, pal.bar2, t*2.0)
			} else {
				c = lerpCol(pal.bar2, pal.bar3, (t-0.5)*2.0)
			}
			out = over(out, c, cov)
		}

	case MoodCelebrate:
		// Golden-mint-cyan celebratory power surge across the top bar
		dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dBar, aa); cov > 0 {
			t := math.Mod(linGradT(fx, fy, 38, 47, 90, 47)+float64(frame)/4.0, 1.0)
			var c colF
			if t < 0.5 {
				c = lerpCol(pal.bar1, pal.bar2, t*2.0)
			} else {
				c = lerpCol(pal.bar2, pal.bar3, (t-0.5)*2.0)
			}
			out = over(out, c, cov)
		}

	case MoodFocus:
		// Calm zen indigo-violet-lavender focus bar with gentle breathing shimmer
		dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dBar, aa); cov > 0 {
			t := linGradT(fx, fy, 38, 47, 90, 47)
			var c colF
			if t < 0.5 {
				c = lerpCol(pal.bar1, pal.bar2, t*2.0)
			} else {
				c = lerpCol(pal.bar2, pal.bar3, (t-0.5)*2.0)
			}
			if frame > 0 {
				zen := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/16.0)
				c = lerpCol(c, rgbF(237, 233, 254), zen*0.28)
			}
			out = over(out, c, cov)
		}

	default: // MoodDefault
		dBar := sdRoundedRect(fx, fy, 38, 45, 52, barH, 3)
		if cov := smoothCov(dBar, aa); cov > 0 {
			t := linGradT(fx, fy, 38, 47, 90, 47)
			var c colF
			if t < 0.6 {
				c = lerpCol(pal.bar1, pal.bar2, t/0.6)
			} else {
				c = lerpCol(pal.bar2, pal.bar3, (t-0.6)/0.4)
			}
			if frame > 0 {
				breath := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/24.0)
				c = lerpCol(c, rgbF(167, 243, 208), breath*0.22)
			}
			out = over(out, c, cov)
		}
	}

	// 5. Inner OLED face (rect 30, 57, 68x49, rx=15)
	dVisor := sdRoundedRect(fx, fy, 30, 57, 68, 49, 15)
	if cov := smoothCov(dVisor, aa); cov > 0 {
		out = over(out, pal.visor, cov)
	}

	// 6. Eyes & expression inside OLED visor
	eyeHalf := 3.0 + smallBoost*0.95
	switch mood {
	case MoodMedia:
		// 5 neon equalizer bars dancing fluidly across 12 harmonic frames
		heights := mediaEqHeights[frame%12]
		xs := [5]float64{40, 50.5, 61, 71.5, 82}
		for i := 0; i < 5; i++ {
			h := heights[i]
			y := 94.0 - h
			d := sdRoundedRect(fx, fy, xs[i], y, 7, h, 3.5)
			if cov := smoothCov(d, aa); cov > 0 {
				out = over(out, mediaEqColors[i], cov)
			}
		}

	case MoodLow:
		// Heavy sleepy breathing + slow blink on frames 9..11
		var bobY float64
		if frame > 0 {
			bobY = 1.6 * math.Sin(float64(frame)*2.0*math.Pi/16.0)
		}
		fyEye := fy - bobY
		var dEyes float64
		if frame >= 9 && frame <= 11 {
			// Eyes droop closed in a tired micro-nap
			dL := sdSegment(fx, fyEye, 40, 82, 56, 82) - (eyeHalf * 0.85)
			dR := sdSegment(fx, fyEye, 88, 82, 72, 82) - (eyeHalf * 0.85)
			dEyes = math.Min(dL, dR)
		} else {
			dL := sdSegment(fx, fyEye, 40, 77, 56, 81) - eyeHalf
			dR := sdSegment(fx, fyEye, 88, 77, 72, 81) - eyeHalf
			dEyes = math.Min(dL, dR)
		}
		if cov := smoothCov(dEyes, aa); cov > 0 {
			out = over(out, pal.eye, cov)
		}
		dMouth := sdPolyline(fx, fy-bobY*0.6, lowMouthPts) - (2.0 + smallBoost*0.4)
		if cov := smoothCov(dMouth, aa); cov > 0 {
			out = over(out, pal.cheek, cov)
		}

	case MoodSearching:
		// Curious scanning eyes: right (0..4) -> center (5) -> left (6..10) -> center (11) -> blink (12) -> right (13..15)
		if frame == 12 {
			dL := sdSegment(fx, fy, 43, 81, 57, 81) - (eyeHalf * 0.85)
			dR := sdSegment(fx, fy, 71, 81, 85, 81) - (eyeHalf * 0.85)
			if cov := smoothCov(math.Min(dL, dR), aa); cov > 0 {
				out = over(out, pal.eye, cov)
			}
		} else {
			eyeR := 7.2 + smallBoost*0.5
			dL := sdCircle(fx, fy, 50, 81, eyeR)
			dR := sdCircle(fx, fy, 78, 81, eyeR)
			if cov := smoothCov(math.Min(dL, dR), aa); cov > 0 {
				out = over(out, pal.eye, cov)
			}
			// Pupil gaze vector
			pdx, pdy := 2.8, -1.5
			switch {
			case frame >= 1 && frame <= 4:
				pdx, pdy = 3.2, -1.2
			case frame == 5 || frame == 11:
				pdx, pdy = 0.0, -0.5
			case frame >= 6 && frame <= 10:
				pdx, pdy = -3.2, -1.2
			case frame >= 13:
				pdx, pdy = 2.6, -1.5
			}
			pupilR := 2.9
			dPL := sdCircle(fx, fy, 50+pdx, 81+pdy, pupilR)
			dPR := sdCircle(fx, fy, 78+pdx, 81+pdy, pupilR)
			if cov := smoothCov(math.Min(dPL, dPR), aa); cov > 0 {
				out = over(out, pal.visor, cov)
			}
		}

	case MoodCharging:
		// Wider-spaced cyan eyes (quick happy blink on frame 9) + pulsing electric yellow bolt
		var bobY float64
		if frame > 0 {
			bobY = -1.2 * math.Sin(float64(frame)*2.0*math.Pi/12.0)
		}
		fyEye := fy - bobY
		var dEyes float64
		if frame == 9 {
			dL := sdSegment(fx, fyEye, 38.0, 82.0, 50.5, 82.0) - (eyeHalf * 0.85)
			dR := sdSegment(fx, fyEye, 77.5, 82.0, 90.0, 82.0) - (eyeHalf * 0.85)
			dEyes = math.Min(dL, dR)
		} else {
			dL := sdPolyline(fx, fyEye, leftEyeCharging) - eyeHalf
			dR := sdPolyline(fx, fyEye, rightEyeCharging) - eyeHalf
			dEyes = math.Min(dL, dR)
		}
		if cov := smoothCov(dEyes, aa); cov > 0 {
			out = over(out, pal.eye, cov)
		}
		// Pulsing bolt brightness & subtle scale swell
		boltGlow := 0.0
		boltExpand := 0.0
		if frame > 0 {
			p := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/6.0)
			boltGlow = p * 0.65
			boltExpand = p * 0.65
		}
		dBolt := sdPoly(fx, fy, chargingBolt) - boltExpand
		if cov := smoothCov(dBolt, aa); cov > 0 {
			boltCol := lerpCol(rgbF(253, 224, 71), rgbF(254, 252, 232), boltGlow)
			out = over(out, boltCol, cov)
		}

	case MoodHover:
		// Playful hover reaction: charming wink (^ <) during greeting hop (frames 0..3), then calm radiant smile (^ ^) on 4..9!
		winking := frame < 4
		var restBob float64
		if frame >= 5 {
			restBob = -0.9 * math.Sin(float64(frame-5)*2.0*math.Pi/5.0)
		}
		fyEye := fy - restBob
		dL := sdPolyline(fx, fyEye, leftEyeHappy) - eyeHalf
		var dR float64
		if winking {
			// Cute "<" wink on the right eye
			dR1 := sdSegment(fx, fyEye, 71.5, 80.5, 84.5, 75.0) - (eyeHalf * 0.90)
			dR2 := sdSegment(fx, fyEye, 71.5, 80.5, 84.5, 85.5) - (eyeHalf * 0.90)
			dR = math.Min(dR1, dR2)
		} else {
			dR = sdPolyline(fx, fyEye, rightEyeHappy) - eyeHalf
		}
		if cov := smoothCov(math.Min(dL, dR), aa); cov > 0 {
			eyeCol := pal.eye
			if !winking {
				eyeCol = lerpCol(pal.eye, rgbF(167, 243, 208), 0.30)
			}
			out = over(out, eyeCol, cov)
		}
		// Cheerful little smile arc
		dSmile := sdPolyline(fx, fyEye, hoverSmilePts) - (2.1 + smallBoost*0.45)
		if cov := smoothCov(dSmile, aa); cov > 0 {
			out = over(out, rgbF(56, 189, 248), cov)
		}
		// Rosy/coral happy blush dots when size >= 24px
		if showCheeks {
			cheekR := 3.0 + smallBoost*0.2
			dCL := sdCircle(fx, fyEye, 40.5, 93.5, cheekR)
			dCR := sdCircle(fx, fyEye, 87.5, 93.5, cheekR)
			if cov := smoothCov(math.Min(dCL, dCR), aa); cov > 0 {
				out = over(out, pal.cheek, cov)
			}
		}

	case MoodPeekRight:
		// Curious happy glance shifted slightly right toward the peripheral being inspected in the taskbar
		fxPeek := fx - 5.0
		dL := sdPolyline(fxPeek, fy, leftEyeHappy) - eyeHalf
		dR := sdPolyline(fxPeek, fy, rightEyeHappy) - eyeHalf
		if cov := smoothCov(math.Min(dL, dR), aa); cov > 0 {
			out = over(out, pal.eye, cov)
		}
		if showCheeks {
			cheekR := 2.5 + smallBoost*0.25
			dCL := sdCircle(fxPeek, fy, 42, 94, cheekR)
			dCR := sdCircle(fxPeek, fy, 86, 94, cheekR)
			if cov := smoothCov(math.Min(dCL, dCR), aa); cov > 0 {
				out = over(out, pal.cheek, cov)
			}
		}

	case MoodCelebrate:
		// Plug-in electric celebration: excited wide-spaced cyan eyes + big gleaming yellow bolt + corner sparkles
		dL := sdPolyline(fx, fy, leftEyeCharging) - eyeHalf
		dR := sdPolyline(fx, fy, rightEyeCharging) - eyeHalf
		if cov := smoothCov(math.Min(dL, dR), aa); cov > 0 {
			out = over(out, pal.eye, cov)
		}
		p := 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/4.0)
		dBolt := sdPoly(fx, fy, chargingBolt) - (0.7 + p*0.7)
		if cov := smoothCov(dBolt, aa); cov > 0 {
			boltCol := lerpCol(rgbF(253, 224, 71), rgbF(254, 252, 232), 0.35+p*0.55)
			out = over(out, boltCol, cov)
		}
		// Twinkling corner sparks inside the visor
		spR := 2.3 + p*1.3
		dS1 := sdCircle(fx, fy, 41.5, 68.5, spR)
		dS2 := sdCircle(fx, fy, 86.5, 93.0, spR)
		if cov := smoothCov(math.Min(dS1, dS2), aa); cov > 0 {
			out = over(out, rgbF(253, 224, 71), cov)
		}

	case MoodFocus:
		// Zen study focus: minimalist rounded glasses + calm concentrated eyes + gentle breathing pulse
		var bobY, zen float64
		if frame > 0 {
			zen = 0.5 + 0.5*math.Sin(float64(frame)*2.0*math.Pi/16.0)
			bobY = -0.9 * math.Sin(float64(frame)*2.0*math.Pi/16.0)
		}
		fyEye := fy - bobY

		// Minimalist rounded glasses lenses + bridge
		dLensL := sdRoundedRect(fx, fyEye, 37.0, 70.5, 22.5, 19.0, 7.5)
		dLensR := sdRoundedRect(fx, fyEye, 68.5, 70.5, 22.5, 19.0, 7.5)
		dLenses := math.Min(dLensL, dLensR)
		if cov := smoothCov(dLenses, aa); cov > 0 {
			tint := rgbaF(129, 140, 248, 38)
			if zen > 0 {
				tint = lerpCol(tint, rgbaF(167, 139, 250, 62), zen)
			}
			out = over(out, tint, cov)
		}

		// Concentrated eyes inside lenses (calm blink on frame 12)
		var dEyes float64
		if frame == 12 {
			dEL := sdSegment(fx, fyEye, 44.0, 80.0, 52.5, 80.0) - (1.4 + smallBoost*0.45)
			dER := sdSegment(fx, fyEye, 75.5, 80.0, 84.0, 80.0) - (1.4 + smallBoost*0.45)
			dEyes = math.Min(dEL, dER)
		} else {
			dEL := sdRoundedRect(fx, fyEye, 44.0, 77.6, 8.5, 4.8, 2.4) - smallBoost*0.35
			dER := sdRoundedRect(fx, fyEye, 75.5, 77.6, 8.5, 4.8, 2.4) - smallBoost*0.35
			dEyes = math.Min(dEL, dER)
		}
		if cov := smoothCov(dEyes, aa); cov > 0 {
			eyeCol := pal.eye
			if zen > 0 {
				eyeCol = lerpCol(eyeCol, rgbF(237, 233, 254), zen*0.45)
			}
			out = over(out, eyeCol, cov)
		}

		// Glasses rim & nose bridge
		rimHalf := 1.45 + smallBoost*0.55
		dRimL := math.Abs(dLensL) - rimHalf
		dRimR := math.Abs(dLensR) - rimHalf
		dBridge := sdSegment(fx, fyEye, 59.5, 79.0, 68.5, 79.0) - (1.35 + smallBoost*0.45)
		dGlasses := math.Min(math.Min(dRimL, dRimR), dBridge)
		if cov := smoothCov(dGlasses, aa); cov > 0 {
			frameCol := lerpCol(pal.band1, pal.band2, linGradT(fx, fyEye, 37, 70, 91, 90))
			if zen > 0 {
				frameCol = lerpCol(frameCol, rgbF(221, 214, 254), zen*0.30)
			}
			out = over(out, frameCol, cov)
		}

		// Subtle zen neutral-calm mouth dash
		dMouth := sdSegment(fx, fyEye, 60.5, 95.5, 67.5, 95.5) - (1.4 + smallBoost*0.35)
		if cov := smoothCov(dMouth, aa); cov > 0 {
			out = over(out, pal.cheek, cov)
		}

	default: // MoodDefault — gentle breathing bob + smooth 3-step natural blink (frames 16..18)
		var bobY float64
		if frame > 0 {
			bobY = -1.5 * math.Sin(float64(frame)*2.0*math.Pi/24.0)
		}
		fyEye := fy - bobY
		var dEyes float64
		switch frame {
		case 16, 18:
			// Half-closed blink transition
			dL := sdPolyline(fx, fyEye, leftEyeHalf) - eyeHalf
			dR := sdPolyline(fx, fyEye, rightEyeHalf) - eyeHalf
			dEyes = math.Min(dL, dR)
		case 17:
			// Fully closed friendly blink
			dL := sdSegment(fx, fyEye, 42.5, 82.0, 57.5, 82.0) - (eyeHalf * 0.85)
			dR := sdSegment(fx, fyEye, 70.5, 82.0, 85.5, 82.0) - (eyeHalf * 0.85)
			dEyes = math.Min(dL, dR)
		default:
			dL := sdPolyline(fx, fyEye, leftEyeHappy) - eyeHalf
			dR := sdPolyline(fx, fyEye, rightEyeHappy) - eyeHalf
			dEyes = math.Min(dL, dR)
		}
		if cov := smoothCov(dEyes, aa); cov > 0 {
			out = over(out, pal.eye, cov)
		}
		if showCheeks {
			cheekR := 2.5 + smallBoost*0.25
			if frame == 17 {
				cheekR += 0.35 // tiny happy blush swell on blink
			}
			dCL := sdCircle(fx, fy-bobY*0.5, 42, 94, cheekR)
			dCR := sdCircle(fx, fy-bobY*0.5, 86, 94, cheekR)
			if cov := smoothCov(math.Min(dCL, dCR), aa); cov > 0 {
				out = over(out, pal.cheek, cov)
			}
		}
	}

	return out
}

// evalBentoBotTier wraps evalBentoBot with optional RPG rank tier visual accents.
// tier <= 0 renders identically to evalBentoBot (zero regression on canonical sprites).
// tier == 1 (Rank B-A) adds a subtle neon indigo-cyan geometric aura ring behind Bento-Bot.
// tier >= 2 (Rank S) adds a subtle golden-violet radiance and minimalist crown/halo atop Bento-Bot.
func evalBentoBotTier(fx, fy, aa, smallBoost float64, showCheeks bool, mood Mood, frame uint8, pal bentoPalette, tier int) colF {
	if tier <= 0 {
		return evalBentoBot(fx, fy, aa, smallBoost, showCheeks, mood, frame, pal)
	}

	var out colF
	nFrames := AnimFrameCount(mood)
	var phase float64
	if nFrames > 1 {
		phase = float64(frame%nFrames) * 2.0 * math.Pi / float64(nFrames)
	}
	pulse := 0.5 + 0.5*math.Sin(phase)

	if tier == 1 {
		// Subtle neon indigo-cyan geometric aura + ring around Bento-Bot (Rank B-A)
		dRingCenter := sdCircle(fx, fy, 64.0, 66.0, 58.0)
		dRingDist := math.Abs(dRingCenter)

		// Soft neon halo glow around the ring
		glowW := 6.5
		if dRingDist < glowW {
			falloff := 1.0 - dRingDist/glowW
			falloff *= falloff
			t := linGradT(fx, fy, 12, 16, 116, 116)
			gCol := lerpCol(rgbF(99, 102, 241), rgbF(34, 211, 238), t)
			gCol.a = (0.24 + 0.10*pulse) * falloff
			out = over(out, gCol, 1.0)
		}

		// Crisp geometric ring stroke
		ringHalf := 1.65 + smallBoost*0.45
		if cov := smoothCov(dRingDist-ringHalf, aa); cov > 0 {
			t := linGradT(fx, fy, 14, 14, 114, 118)
			rCol := lerpCol(rgbF(129, 140, 248), rgbF(56, 189, 248), t)
			rCol.a = 0.78 + 0.14*pulse
			out = over(out, rCol, cov)
		}

		// Subtle geometric node accents at 45-degree diagonals on the ring
		nodeR := 2.3 + smallBoost*0.35
		const diag = 41.0 // 58 * cos(45deg) ~= 41.0
		nodes := [4]vec2{
			{64.0 - diag, 66.0 - diag},
			{64.0 + diag, 66.0 - diag},
			{64.0 - diag, 66.0 + diag},
			{64.0 + diag, 66.0 + diag},
		}
		dNodes := math.Inf(1)
		for _, n := range nodes {
			if d := sdCircle(fx, fy, n.x, n.y, nodeR); d < dNodes {
				dNodes = d
			}
		}
		if cov := smoothCov(dNodes, aa); cov > 0 {
			nCol := lerpCol(rgbF(165, 180, 252), rgbF(103, 232, 249), 0.5+0.5*pulse)
			nCol.a = 0.88
			out = over(out, nCol, cov)
		}

		// Composite canonical Bento-Bot over the aura
		bot := evalBentoBot(fx, fy, aa, smallBoost, showCheeks, mood, frame, pal)
		return over(out, bot, 1.0)
	}

	// tier >= 2 (Rank S): subtle golden-violet outer radiance + minimalist crown/halo on top
	dHaloCenter := sdCircle(fx, fy, 64.0, 66.0, 58.5)
	dHaloDist := math.Abs(dHaloCenter)
	glowW := 8.0
	if dHaloDist < glowW {
		falloff := 1.0 - dHaloDist/glowW
		falloff *= falloff
		t := linGradT(fx, fy, 20, 10, 108, 120)
		gCol := lerpCol(rgbF(250, 204, 21), rgbF(168, 85, 247), t)
		gCol.a = (0.28 + 0.12*pulse) * falloff
		out = over(out, gCol, 1.0)
	}
	ringHalf := 1.55 + smallBoost*0.40
	if cov := smoothCov(dHaloDist-ringHalf, aa); cov > 0 {
		t := linGradT(fx, fy, 18, 12, 110, 120)
		rCol := lerpCol(rgbF(253, 224, 71), rgbF(192, 132, 252), t)
		rCol.a = 0.82 + 0.12*pulse
		out = over(out, rCol, cov)
	}

	// Composite canonical Bento-Bot over the golden-violet glow
	bot := evalBentoBot(fx, fy, aa, smallBoost, showCheeks, mood, frame, pal)
	out = over(out, bot, 1.0)

	// Minimalist golden-violet crown/halo on top of the headband
	dCrown := sdPoly(fx, fy, tierSCrownPoly)
	if cov := smoothCov(dCrown, aa); cov > 0 {
		t := linGradT(fx, fy, 47, 3, 81, 14)
		var cCol colF
		if t < 0.65 {
			cCol = lerpCol(rgbF(253, 224, 71), rgbF(245, 158, 11), t/0.65)
		} else {
			cCol = lerpCol(rgbF(245, 158, 11), rgbF(192, 132, 252), (t-0.65)/0.35)
		}
		cCol = lerpCol(cCol, rgbF(254, 249, 195), pulse*0.20)
		out = over(out, cCol, cov)
	}
	// Subtle crown rim highlight
	dCrownEdge := math.Abs(dCrown) - (0.75 + smallBoost*0.25)
	if cov := smoothCov(dCrownEdge, aa); cov > 0 {
		edgeCol := lerpCol(rgbF(254, 240, 138), rgbF(216, 180, 254), linGradT(fx, fy, 46, 3, 82, 14))
		edgeCol.a = 0.72
		out = over(out, edgeCol, cov)
	}
	// Twin subtle shimmer sparks flanking the crown
	sparkR := 1.9 + pulse*0.6 + smallBoost*0.3
	dSparkL := sdCircle(fx, fy, 39.5, 10.5, sparkR)
	dSparkR := sdCircle(fx, fy, 88.5, 10.5, sparkR)
	if cov := smoothCov(math.Min(dSparkL, dSparkR), aa); cov > 0 {
		sCol := lerpCol(rgbF(253, 224, 71), rgbF(233, 213, 255), 0.35+0.35*pulse)
		sCol.a = 0.90
		out = over(out, sCol, cov)
	}

	return out
}

// RenderBentoBotRectFrame renders Bento-Bot centered inside a w x h transparent NRGBA image
// for a specific animation frame, occupying logoFrac (0..1) of min(w, h) with supersampled SDF AA.
func RenderBentoBotRectFrame(w, h int, logoFrac float64, mood Mood, frame uint8) *image.NRGBA {
	return renderBentoBotRectFrameTier(w, h, logoFrac, mood, frame, 0)
}

func renderBentoBotRectFrameTier(w, h int, logoFrac float64, mood Mood, frame uint8, tier int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 {
		return img
	}

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}
	logoSz := minDim * logoFrac
	if logoSz < 1 {
		logoSz = 1
	}
	offX := (float64(w) - logoSz) * 0.5
	offY := (float64(h) - logoSz) * 0.5
	inv := 128.0 / logoSz

	// Optical stroke boost at tiny icon sizes (16..26px) so eyes and frame stay unmistakably legible.
	smallBoost := 0.0
	if logoSz < 28 {
		smallBoost = (28.0 - logoSz) / 14.0
		if smallBoost > 1.0 {
			smallBoost = 1.0
		}
	}
	showCheeks := logoSz >= 24.0

	// Use 2x2 SSAA on large icons (SDF already gives smooth subpixel AA) and 3x3 on tiny icons (<= 48px).
	ss := 2
	if logoSz <= 48 {
		ss = 3
	}
	aa := 0.65 * inv
	pal := paletteForMood(mood)

	// Tight bounding box around the drawn icon to skip empty margins on wide tiles/splash screens.
	minX := int(math.Floor(offX - 2))
	maxX := int(math.Ceil(offX + logoSz + 2))
	minY := int(math.Floor(offY - 2))
	maxY := int(math.Ceil(offY + logoSz + 2))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > w {
		maxX = w
	}
	if maxY > h {
		maxY = h
	}

	invSS := 1.0 / float64(ss)
	invSamples := 1.0 / float64(ss*ss)

	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			var pr, pg, pb, pa float64
			for sy := 0; sy < ss; sy++ {
				fy := (float64(y) + (float64(sy)+0.5)*invSS - offY) * inv
				for sx := 0; sx < ss; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)*invSS - offX) * inv
					c := evalBentoBotTier(fx, fy, aa, smallBoost, showCheeks, mood, frame, pal, tier)
					pr += c.r * c.a
					pg += c.g * c.a
					pb += c.b * c.a
					pa += c.a
				}
			}
			pa *= invSamples
			if pa <= 0.002 {
				continue
			}
			r := (pr * invSamples) / pa
			g := (pg * invSamples) / pa
			b := (pb * invSamples) / pa
			img.SetNRGBA(x, y, color.NRGBA{
				R: clampByte(r * 255.0),
				G: clampByte(g * 255.0),
				B: clampByte(b * 255.0),
				A: clampByte(pa * 255.0),
			})
		}
	}
	return img
}

// RenderBentoBotRect renders the canonical (frame 0) Bento-Bot centered inside a w x h canvas.
func RenderBentoBotRect(w, h int, logoFrac float64, mood Mood) *image.NRGBA {
	return RenderBentoBotRectFrame(w, h, logoFrac, mood, 0)
}

// RenderBentoBotFrame renders a square size x size Bento-Bot for a specific animation frame.
func RenderBentoBotFrame(size int, mood Mood, frame uint8) *image.NRGBA {
	return RenderBentoBotRectFrame(size, size, 1.0, mood, frame)
}

// RenderBentoBot renders the canonical square size x size Bento-Bot NRGBA image.
func RenderBentoBot(size int, mood Mood) *image.NRGBA {
	return RenderBentoBotFrame(size, mood, 0)
}

// RenderBentoBotTier renders a square size x size Bento-Bot with optional RPG rank tier accents.
// tier == 0 matches RenderBentoBotFrame exactly; tier == 1 adds a Rank B-A neon indigo-cyan aura ring;
// tier >= 2 adds a Rank S golden-violet crown/halo and subtle radiance.
func RenderBentoBotTier(mood Mood, size, frame, tier int) *image.NRGBA {
	if frame < 0 {
		frame = 0
	}
	if tier < 0 {
		tier = 0
	}
	return renderBentoBotRectFrameTier(size, size, 1.0, mood, uint8(frame), tier)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
