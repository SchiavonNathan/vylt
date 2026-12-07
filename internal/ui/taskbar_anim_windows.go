//go:build windows

package ui

import (
	"math"
)

const (
	taskbarStageWLog float32 = 104 // logical width of the borderless animation arena on the taskbar
	taskbarStageGap  float32 = 10  // logical gap between last device item and animation stage
	arcadeCycleTicks         = 96  // ~8.6s full Ryu vs Ken Hadouken + Shoryuken duel @ 90ms/tick
)

// drawPixelMatrix renders an ASCII pixel-art sprite with pure per-pixel alpha directly onto the transparent taskbar.
func (c *canvas) drawPixelMatrix(sprite []string, x, y, px float32, pal map[byte]rgba, flipX bool) {
	if len(sprite) == 0 || px <= 0 {
		return
	}
	for row, line := range sprite {
		cols := len(line)
		for col := 0; col < cols; col++ {
			ch := line[col]
			if ch == '.' {
				continue
			}
			pix, ok := pal[ch]
			if !ok {
				continue
			}
			drawCol := col
			if flipX {
				drawCol = cols - 1 - col
			}
			c.FillRect(x+float32(drawCol)*px, y+float32(row)*px, px+0.35, px+0.35, pix)
		}
	}
}

// DrawThemeTaskbarStage renders a 100% borderless (transparent background, zero box) live animation
// directly on the Windows 11 taskbar for any of the 8 approved themes.
func (c *canvas) DrawThemeTaskbarStage(pal uiPalette, x, y, w, h, s float32, tick int, anyCharging, anyCritical, allFull, allStandby bool) {
	c.DrawThemeTaskbarStageEx(pal, x, y, w, h, s, tick, anyCharging, anyCritical, allFull, allStandby, -1)
}

// DrawThemeTaskbarStageEx renders the borderless taskbar stage plus an optional theme-specific
// plug-in celebration effect when celebrateProg is in [0.0, 1.0].
func (c *canvas) DrawThemeTaskbarStageEx(pal uiPalette, x, y, w, h, s float32, tick int, anyCharging, anyCritical, allFull, allStandby bool, celebrateProg float32) {
	if w <= 8 || h <= 8 {
		return
	}
	celebrating := celebrateProg >= 0 && celebrateProg <= 1.0
	if celebrating {
		anyCharging = true
	}
	// Check for user-supplied custom animated GIF / PNG sprite override in %APPDATA%\Vylt\sprites\<theme>\
	customState := "idle"
	if anyCharging {
		customState = "charging"
	} else if anyCritical {
		customState = "critical"
	} else if allFull {
		customState = "full"
	}
	if customClip := loadUserCustomSprite(pal.id, customState); customClip != nil {
		// Subtle reactive aura behind custom sprite
		if anyCharging || anyCritical {
			auraCol := pal.accent
			if anyCritical && !anyCharging {
				auraCol = pal.critical
			}
			pulse := float32(0.75 + 0.25*math.Sin(float64(tick)*0.55))
			c.FillCircle(x+w*0.5, y+h*0.54, min32(w, h)*0.48*pulse, rgbaCol(auraCol.R, auraCol.G, auraCol.B, 52))
		}
		c.DrawSpriteFit(customClip, x+4*s, y+2*s, w-8*s, h-4*s, tick/2, false, true, 1.0)
		if celebrating {
			c.drawStagePlugInCelebration(pal.id, x, y, w, h, s, tick, celebrateProg)
		}
		return
	}

	switch pal.id {
	case "arcade":
		c.drawStageStreetFighter(x, y, w, h, s, tick, anyCharging, anyCritical)
	case "pixelquest":
		c.drawStageMario(x, y, w, h, s, tick, anyCharging, allFull)
	case "neonmaze":
		c.drawStagePacman(x, y, w, h, s, tick, anyCharging)
	case "hyperdash":
		c.drawStageSonic(x, y, w, h, s, tick, anyCritical, allFull)
	case "voltspark":
		c.drawStagePokemon(x, y, w, h, s, tick, anyCharging, allStandby)
	case "bonfire":
		c.drawStageBonfire(x, y, w, h, s, tick, anyCharging, allFull)
	case "starblade":
		c.drawStageStarBlade(x, y, w, h, s, tick, anyCharging, anyCritical, allFull)
	case "voxelcraft":
		c.drawStageVoxelCraft(x, y, w, h, s, tick, anyCharging, anyCritical)
	}
	if celebrating {
		c.drawStagePlugInCelebration(pal.id, x, y, w, h, s, tick, celebrateProg)
	}
}

// ============================================================================
// 01 · STREET FIGHTER — RYU VS KEN (HADOUKEN & SHORYUKEN, BORDERLESS)
// ============================================================================

var (
	ryuPalMap = map[byte]rgba{
		'H': rgb(26, 24, 38),
		'h': rgb(52, 48, 76),
		'B': rgb(255, 42, 68),
		'S': rgb(247, 197, 159),
		's': rgb(214, 154, 114),
		'G': rgb(248, 250, 252),
		'g': rgb(198, 208, 222),
		'K': rgb(24, 24, 30),
		'V': rgb(239, 68, 68),
		'E': rgb(17, 24, 39),
	}
	kenPalMap = map[byte]rgba{
		'H': rgb(255, 214, 0),
		'h': rgb(234, 158, 12),
		// No 'B' key so Ken has spiky blonde hair with no headband tail
		'S': rgb(247, 197, 159),
		's': rgb(214, 154, 114),
		'G': rgb(230, 25, 46),
		'g': rgb(162, 18, 34),
		'K': rgb(24, 24, 30),
		'V': rgb(180, 108, 52),
		'E': rgb(17, 24, 39),
	}

	sprIdleA = []string{
		"....HHHH....",
		"..BBHHHHh...",
		".B..SSES....",
		"....SSSs....",
		"...GGGGgV...",
		"..gGGGGSV...",
		"..GGGGGg....",
		"...KKKKK....",
		"...GGgGG....",
		"..GGg.gGG...",
		"..GG...GG...",
		"..gG...Gg...",
		"..SS...SS...",
		"............",
	}
	sprIdleB = []string{
		"............",
		"....HHHH....",
		".BBBHHHHh...",
		"....SSES....",
		"...sSSSs.V..",
		"...GGGGgSV..",
		"..gGGGGg....",
		"...KKKKK....",
		"..GGGgGG....",
		"..GG...GG...",
		"..gG...Gg...",
		"..SS...SS...",
		"............",
		"............",
	}
	sprHadouCharge = []string{
		"............",
		"....HHHH....",
		".BBBHHHHh...",
		"....SSES....",
		"...GGGGg....",
		"..VGGGGg....",
		".SVGgGGg....",
		"...KKKKK....",
		"..GGgGGG....",
		"..GG..GGg...",
		".gG....GG...",
		".SS....SS...",
		"............",
		"............",
	}
	sprHadouFire = []string{
		"............",
		".....HHHH...",
		"..BBBHHHHh..",
		".....SSES...",
		"....GGGGSSV.",
		"...gGGGGSSV.",
		"...GGGGGg...",
		"....KKKKK...",
		"...GGg.GGG..",
		"..GG....GGg.",
		".gG......GG.",
		".SS......SS.",
		"............",
		"............",
	}
	sprGuard = []string{
		"............",
		"...HHHH.....",
		".BBHHHHh....",
		"...SSES.V...",
		"...GGGGSV...",
		"..gGGGGSV...",
		"..GGGGGg....",
		"...KKKKK....",
		"..GGg.GG....",
		"..GG..GGg...",
		"..gG...GG...",
		"..SS...SS...",
		"............",
		"............",
	}
	sprShoryuCrouch = []string{
		"............",
		"............",
		"....HHHH....",
		"..BBHHHHh...",
		"....SSES....",
		"...GGGGg....",
		"..gGGGGSV...",
		"..KKKKKKV...",
		"..GGg.GGG...",
		".GG....GGg..",
		".SS....SS...",
		"............",
		"............",
		"............",
	}
	sprShoryuRise = []string{
		".......V....",
		"......SV....",
		".....GSV....",
		"...HHHHS....",
		"..BHHHHh....",
		"...SSES.....",
		"...GGGGg....",
		"...gGGGg....",
		"...KKKK.....",
		"...GGgGG....",
		"...GG..GG...",
		"...gG..SS...",
		"...SS.......",
		"............",
	}
)

func (c *canvas) drawHadouken(cx, cy, px float32, tick int) {
	outer := rgb(2, 132, 199)
	mid := rgb(0, 229, 255)
	core := rgb(255, 255, 255)

	flicker := float32(tick%2) * px * 0.6
	c.FillRect(cx-px*5.2-flicker, cy-px*0.6, px*3.0, px*1.2, rgbaCol(0, 229, 255, 110))
	c.FillRect(cx-px*3.6, cy-px*1.5, px*2.2, px*0.9, rgbaCol(0, 229, 255, 150))
	c.FillRect(cx-px*3.4, cy+px*0.7, px*2.0, px*0.9, rgbaCol(0, 229, 255, 150))

	c.FillRoundedRect(cx-px*2.3, cy-px*2.2, px*4.8, px*4.4, px*1.6, rgbaCol(outer.R, outer.G, outer.B, 210))
	c.FillRoundedRect(cx-px*1.6, cy-px*1.6, px*3.5, px*3.2, px*1.2, mid)
	c.FillRect(cx-px*0.6, cy-px*0.8, px*1.7, px*1.6, core)
}

func (c *canvas) drawArcadeSpark(cx, cy, px float32, col rgba, phase int) {
	spread := float32(1+phase%3) * px * 1.1
	white := rgb(255, 255, 255)
	c.FillRect(cx-spread, cy-px*0.5, spread*2, px, col)
	c.FillRect(cx-px*0.5, cy-spread, px, spread*2, col)
	c.FillRect(cx-spread*0.65, cy-spread*0.65, px, px, white)
	c.FillRect(cx+spread*0.45, cy-spread*0.65, px, px, white)
	c.FillRect(cx-spread*0.65, cy+spread*0.45, px, px, white)
	c.FillRect(cx+spread*0.45, cy+spread*0.45, px, px, white)
	c.FillRect(cx-px*0.6, cy-px*0.6, px*1.2, px*1.2, white)
}

func (c *canvas) drawShoryuFlames(fx, fy, px float32, tick int) {
	red := rgb(255, 42, 68)
	orange := rgb(255, 115, 0)
	yellow := rgb(255, 230, 0)
	white := rgb(255, 255, 255)

	c.FillRoundedRect(fx-px*1.4, fy-px*1.2, px*3.2, px*3.8, px, rgbaCol(orange.R, orange.G, orange.B, 225))
	c.FillRect(fx-px*0.7, fy-px*0.7, px*1.8, px*2.2, yellow)
	c.FillRect(fx-px*0.3, fy-px*0.3, px*1.0, px*1.1, white)

	for i := 1; i <= 5; i++ {
		wobble := float32(((tick+i)%3)-1) * px * 0.7
		ty := fy + float32(i)*px*1.6
		tw := px * (2.6 - float32(i)*0.32)
		if tw < px {
			tw = px
		}
		col := orange
		if i >= 4 {
			col = red
		} else if i == 1 {
			col = yellow
		}
		c.FillRect(fx-tw/2+wobble, ty, tw, px*1.4, rgbaCol(col.R, col.G, col.B, uint8(230-i*32)))
	}
}

func (c *canvas) drawStageStreetFighter(x, y, w, h, s float32, tick int, anyCharging, anyCritical bool) {
	// 100% Borderless: zero box/background fill! Only optional critical danger floor pulse
	floorY := y + h - 2*s
	if anyCritical && (tick/4)%2 == 0 {
		c.FillRect(x+4*s, floorY, w-8*s, 1.5*s, rgbaCol(255, 42, 68, 190))
	}

	px := (h - 4*s) / 14.2
	if px < 1.2 {
		px = 1.2
	}
	sprW := 12 * px
	sprH := 14 * px
	baseY := floorY - sprH + 1.4*px

	_ = anyCharging
	t := tick % arcadeCycleTicks

	ryuX := x + 4*s
	ryuY := baseY
	kenX := x + w - 4*s - sprW
	kenY := baseY

	ryuSpr := sprIdleA
	kenSpr := sprIdleA
	if (t/4)%2 == 1 {
		ryuSpr = sprIdleB
		kenSpr = sprIdleB
	}

	switch {
	case t >= 14 && t <= 21:
		ryuSpr = sprHadouCharge
		orbR := px * (1.2 + float32((t-14)%3)*0.45)
		c.FillCircle(ryuX+px*2.4, ryuY+px*6.0, orbR, rgbaCol(0, 229, 255, 200))
		c.FillCircle(ryuX+px*2.4, ryuY+px*6.0, orbR*0.5, rgb(255, 255, 255))

	case t >= 22 && t <= 38:
		ryuSpr = sprHadouFire
		ryuX += 2 * s
		if t >= 33 {
			kenSpr = sprGuard
		}
		prog := float32(t-22) / 16.0
		startFX := ryuX + sprW - px*0.5
		endFX := kenX + px*2.5
		c.drawHadouken(startFX+(endFX-startFX)*prog, ryuY+px*5.3, px, t)

	case t >= 39 && t <= 45:
		ryuSpr = sprHadouFire
		kenSpr = sprGuard
		kenX += min32(float32(45-t)*0.45*s, 2.5*s)
		c.drawArcadeSpark(kenX+px*2.0, kenY+px*5.5, px, rgb(0, 229, 255), t-39)

	case t >= 46 && t <= 55:
		prog := float32(t-46) / 9.0
		kenX -= (kenX - (ryuX + sprW + 5*s)) * prog

	case t >= 56 && t <= 60:
		kenX = ryuX + sprW + 5*s
		kenSpr = sprShoryuCrouch
		if t >= 58 {
			c.FillCircle(kenX+px*2.0, kenY+px*7.2, px*1.4, rgbaCol(255, 115, 0, 210))
		}

	case t >= 61 && t <= 76:
		kenX = ryuX + sprW + 3*s
		kenSpr = sprShoryuRise
		ryuSpr = sprGuard
		ryuX -= 2 * s
		u := float32(t-61) / 15.0
		lift := float32(math.Sin(float64(u)*math.Pi)) * 4.8 * s
		kenY = baseY - lift
		c.drawShoryuFlames(kenX+px*4.2, kenY+px*1.4, px, t)
		if t >= 64 && t <= 71 {
			c.drawArcadeSpark(ryuX+sprW-px*1.2, ryuY+px*3.8, px, rgb(255, 214, 0), t-64)
		}

	case t >= 77 && t <= 86:
		prog := float32(t-77) / 9.0
		startX := ryuX + sprW + 3*s
		endX := x + w - 4*s - sprW
		kenX = startX + (endX-startX)*prog
		kenY = baseY - float32(math.Sin(float64(prog)*math.Pi))*3.0*s
	}

	c.drawPixelMatrix(ryuSpr, ryuX, ryuY, px, ryuPalMap, false)
	c.drawPixelMatrix(kenSpr, kenX, kenY, px, kenPalMap, true)
}

// ============================================================================
// 02 · SUPER MARIO — JUMPING TO HIT '?' BLOCK + SPINNING COIN + WARP PIPE
// ============================================================================

var (
	marioPalMap = map[byte]rgba{
		'R': rgb(239, 68, 68),
		'B': rgb(59, 130, 246),
		'S': rgb(251, 191, 148),
		'N': rgb(120, 53, 15),
		'Y': rgb(250, 204, 21),
	}
	sprMarioRun = []string{
		"...RRRRR....",
		"..RRRRRRRR..",
		"..NNNSSN....",
		".NSNSSSNSS..",
		".NSNNSSNNN..",
		"..NSSSSNN...",
		"..RRBRRR....",
		".RRRBBRRR...",
		".SSBBBBSS...",
		"...BBBBBB...",
		"..BBB..BBB..",
		"..NN....NN..",
	}
	sprMarioJump = []string{
		"...RRRRR..S.",
		"..RRRRRRRRS.",
		"..NNNSSN..R.",
		".NSNSSSNSSR.",
		".NSNNSSNNNR.",
		"..NSSSSNN...",
		"..RRBRRRR...",
		".SSBBBBBB...",
		"...BBBBBB...",
		"..BBB..BBB..",
		"..NN....NN..",
		"............",
	}
)

func (c *canvas) drawStageMario(x, y, w, h, s float32, tick int, anyCharging, allFull bool) {
	px := (h - 6*s) / 13.0
	if px < 1.2 {
		px = 1.2
	}
	t := tick % 48
	floorY := y + h - 2*s

	// Green warp pipe anchored on the right
	pipeW := 18 * s
	pipeH := 17 * s
	pipeX := x + w - pipeW - 4*s
	pipeY := floorY - pipeH
	c.FillRect(pipeX, pipeY, pipeW, 5*s, rgb(34, 197, 94))
	c.FillRect(pipeX+2.5*s, pipeY+1*s, 3*s, 3.5*s, rgb(134, 239, 172))
	c.StrokeRoundedRect(pipeX, pipeY, pipeW, 5*s, 0, 1*s, rgb(20, 83, 45))
	c.FillRect(pipeX+2*s, pipeY+5*s, pipeW-4*s, pipeH-5*s, rgb(22, 163, 74))
	c.FillRect(pipeX+4*s, pipeY+5*s, 2.5*s, pipeH-5*s, rgb(74, 222, 128))
	c.StrokeRoundedRect(pipeX+2*s, pipeY+5*s, pipeW-4*s, pipeH-5*s, 0, 1*s, rgb(20, 83, 45))

	// Floating golden '?' Block cleanly visible in the center-right (never covered by Mario!)
	blkSz := 12 * s
	blkX := x + w*0.48 - blkSz/2
	blkY := y + 4*s
	// Bump upward on ticks 16..22
	if t >= 16 && t <= 21 {
		bump := float32(math.Sin(float64(t-16)/5.0*math.Pi)) * 2.6 * s
		blkY -= bump
	}
	c.FillRect(blkX, blkY, blkSz, blkSz, rgb(245, 158, 11))
	c.StrokeRoundedRect(blkX, blkY, blkSz, blkSz, 0, 1.1*s, rgb(120, 53, 15))
	c.FillRect(blkX+1.4*s, blkY+1.4*s, 1.3*s, 1.3*s, rgb(254, 240, 138))
	c.FillRect(blkX+blkSz-2.7*s, blkY+1.4*s, 1.3*s, 1.3*s, rgb(254, 240, 138))
	c.DrawMonoText("?", blkX, blkY-0.5*s, blkSz, blkSz, 9.0*s, fwBold, rgb(255, 251, 235), dtCenter)

	// Spinning Coin (or green 1-UP orb if allFull!) popping out beside/above '?' block
	if t >= 18 && t <= 34 {
		p := float32(t-18) / 16.0
		arc := float32(math.Sin(float64(p) * math.Pi))
		coinX := blkX + blkSz + 7*s
		coinY := blkY + 3*s - arc*5.5*s
		spinW := max32(2*s, float32(math.Abs(math.Cos(float64(t)*0.7)))*5.2*s)
		coinCol := rgb(250, 204, 21)
		if allFull {
			coinCol = rgb(34, 197, 94) // 1-UP green!
		} else if anyCharging && t%2 == 0 {
			coinCol = rgb(254, 249, 195) // Star sparkle!
		}
		c.FillRoundedRect(coinX-spinW/2, coinY, spinW, 7*s, spinW/2, coinCol)
	}

	// Mario running toward '?' block, jumping beside it with raised fist, then looping back
	marioX := x + 4*s
	marioY := floorY - 12*px
	targetX := blkX - 12*px + 1*s
	spr := sprMarioRun
	switch {
	case t < 12:
		prog := float32(t) / 12.0
		marioX = x + 4*s + (targetX-(x+4*s))*prog
		marioY -= float32(t%2) * 1.1 * s
	case t >= 12 && t <= 24:
		marioX = targetX
		spr = sprMarioJump
		u := float32(t-12) / 12.0
		marioY -= float32(math.Sin(float64(u)*math.Pi)) * 4.2 * s
	case t > 24 && t < 40:
		prog := float32(t-24) / 16.0
		marioX = targetX - (targetX-(x+4*s))*prog
		marioY -= float32(t%2) * 1.1 * s
	}
	c.drawPixelMatrix(spr, marioX, marioY, px, marioPalMap, t > 24 && t < 40)
}

// ============================================================================
// 03 · PAC-MAN — CHOMPING ENERGY PELLETS + GHOSTS (BLUE WHEN CHARGING!)
// ============================================================================

func (c *canvas) drawGhost(cx, cy, r float32, bodyCol rgba, scared bool) {
	// Dome head + lower skirt
	c.FillCircle(cx, cy-r*0.15, r, bodyCol)
	c.FillRect(cx-r, cy-r*0.15, r*2, r*1.05, bodyCol)
	// Scalloped bottom feet (cutouts simulated via small notches)
	if scared {
		c.FillRect(cx-r*0.45, cy-r*0.25, r*0.28, r*0.28, rgb(255, 255, 255))
		c.FillRect(cx+r*0.17, cy-r*0.25, r*0.28, r*0.28, rgb(255, 255, 255))
		c.DrawLine(cx-r*0.55, cy+r*0.35, cx+r*0.55, cy+r*0.35, max32(1, r*0.18), rgb(147, 197, 253))
	} else {
		c.FillCircle(cx-r*0.34, cy-r*0.2, r*0.28, rgb(255, 255, 255))
		c.FillCircle(cx+r*0.34, cy-r*0.2, r*0.28, rgb(255, 255, 255))
		c.FillCircle(cx-r*0.42, cy-r*0.2, r*0.14, rgb(29, 78, 216))
		c.FillCircle(cx+r*0.26, cy-r*0.2, r*0.14, rgb(29, 78, 216))
	}
}

func (c *canvas) drawStagePacman(x, y, w, h, s float32, tick int, anyCharging bool) {
	cy := y + h/2
	r := min32(7.8*s, h*0.34)
	t := tick % 64
	prog := float32(t) / 64.0
	pacX := x + r + 2*s + (w-r*2-4*s)*prog

	// Glowing energy dots ahead of Pac-Man
	for i := 0; i < 6; i++ {
		dotX := x + 12*s + float32(i)*16*s
		if dotX > pacX+r*0.7 && dotX < x+w-6*s {
			if i == 3 && (tick/3)%2 == 0 {
				// Blinking Power Pellet!
				c.FillCircle(dotX, cy, 3.2*s, rgbaCol(56, 189, 248, 85))
				c.FillCircle(dotX, cy, 2.0*s, rgb(255, 255, 255))
			} else {
				c.FillRect(dotX-1.3*s, cy-1.3*s, 2.6*s, 2.6*s, rgb(254, 240, 138))
			}
		}
	}

	// Draw Pac-Man with chomping mouth wedge
	mouthOpen := (tick/2)%2 == 0
	minX := int(math.Floor(float64(pacX - r - 1)))
	maxX := int(math.Ceil(float64(pacX + r + 1)))
	minY := int(math.Floor(float64(cy - r - 1)))
	maxY := int(math.Ceil(float64(cy + r + 1)))
	pacCol := rgb(250, 204, 21)
	for py := minY; py <= maxY; py++ {
		dy := float32(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float32(px) + 0.5 - pacX
			dist := float32(math.Hypot(float64(dx), float64(dy)))
			if dist > r+0.5 {
				continue
			}
			if mouthOpen && dx > 0 && float32(math.Abs(float64(dy))) < dx*0.58 {
				continue
			}
			cov := clamp01(r + 0.5 - dist)
			if cov > 0 {
				c.blendPixel(px, py, pacCol, cov)
			}
		}
	}
	c.FillCircle(pacX+r*0.1, cy-r*0.45, max32(1.0, r*0.14), rgb(15, 23, 42))

	// Ghost chasing (or fleeing scared blue when anyCharging!)
	ghostR := r * 0.88
	var g1X, g2X float32
	if anyCharging {
		// Scared blue ghosts fleeing ahead of Pac-Man
		g1X = pacX + r*2.6
		if g1X > x+w-ghostR-2*s {
			g1X = x + ghostR + 2*s + (g1X - (x + w - ghostR - 2*s))
		}
		c.drawGhost(g1X, cy, ghostR, rgb(37, 99, 235), true)
	} else {
		g1X = pacX - r*2.7
		if g1X >= x+ghostR {
			c.drawGhost(g1X, cy, ghostR, rgb(239, 68, 68), false)
		}
		g2X = pacX - r*5.2
		if g2X >= x+ghostR {
			c.drawGhost(g2X, cy, ghostR, rgb(56, 189, 248), false)
		}
	}
}

// ============================================================================
// 04 · SONIC — SPIN DASH & SPINNING GOLDEN RINGS
// ============================================================================

func (c *canvas) drawStageSonic(x, y, w, h, s float32, tick int, anyCritical, allFull bool) {
	cy := y + h*0.54
	t := tick % 48
	prog := float32(t) / 48.0
	sonicX := x + 12*s + (w-24*s)*prog
	r := min32(7.2*s, h*0.32)

	bodyCol := rgb(37, 99, 235)
	trailCol := rgb(56, 189, 248)
	if allFull {
		bodyCol = rgb(250, 204, 21) // Super Sonic Gold!
		trailCol = rgb(254, 240, 138)
	}

	// Speed trail streaks behind Sonic
	for i := 0; i < 3; i++ {
		lenW := (14 - float32(i)*3) * s
		ty := cy - 3.5*s + float32(i)*3.5*s
		sx := sonicX - r - lenW
		if sx < x {
			lenW -= (x - sx)
			sx = x
		}
		if lenW > 2*s {
			c.FillRoundedRect(sx, ty, lenW, 1.8*s, 1*s, rgbaCol(trailCol.R, trailCol.G, trailCol.B, uint8(170-i*35)))
		}
	}

	// Spinning Sonic ball with rotating highlight arc
	c.FillCircle(sonicX, cy, r, bodyCol)
	ang := float32((tick * 45) % 360)
	c.DrawArc(sonicX, cy, r*0.64, ang, 170, 1.6*s, trailCol)
	c.FillCircle(sonicX+r*0.2, cy-r*0.15, r*0.22, rgb(255, 255, 255))

	// 3 Spinning Golden Rings (bounce/scatter when battery critical!)
	for i := 0; i < 3; i++ {
		rx := x + w*0.52 + float32(i)*15*s
		if rx > x+w-6*s {
			continue
		}
		if !anyCritical && sonicX > rx-4*s && sonicX < rx+10*s {
			// Sparkle burst on ring pickup!
			c.drawArcadeSpark(rx, cy, 1.4*s, rgb(254, 240, 138), tick)
			continue
		}
		ry := cy
		if anyCritical {
			bounce := float32(math.Abs(math.Sin(float64(tick)*0.45 + float64(i)*1.3)))
			ry -= bounce * 7 * s
		}
		ringR := 4.4 * s
		c.DrawArc(rx, ry, ringR, 0, 360, 1.8*s, rgb(250, 204, 21))
		c.FillCircle(rx-ringR*0.35, ry-ringR*0.35, 1.1*s, rgb(254, 249, 195))
	}
}

// ============================================================================
// 05 · POKÉMON — PIKACHU THUNDERBOLT (CHARGING) / SLEEPING ZZZ (STANDBY)
// ============================================================================

var (
	pikaPalMap = map[byte]rgba{
		'K': rgb(24, 24, 30),
		'Y': rgb(250, 204, 21),
		'y': rgb(234, 179, 8),
		'R': rgb(239, 68, 68),
		'B': rgb(146, 64, 14),
	}
	sprPikachu = []string{
		"..K.......K...",
		"..KY.....YK...",
		"...YY...YY....",
		"...YYYYYYY....",
		"..YYKYYYKYY...",
		"..YRYYYYYRY...",
		"...YYYYYYY.YY.",
		"..YYYYYYYYYY..",
		"..YYYYYYyBY...",
		"...YYYYYYY....",
		"...YY...YY....",
	}
)

func (c *canvas) drawStagePokemon(x, y, w, h, s float32, tick int, anyCharging, allStandby bool) {
	px := (h - 6*s) / 11.5
	if px < 1.2 {
		px = 1.2
	}
	pikaX := x + 8*s
	hop := float32(0)
	if !allStandby && (tick/3)%4 == 0 {
		hop = 2.4 * s
	}
	pikaY := y + h - 2*s - 11*px - hop
	c.drawPixelMatrix(sprPikachu, pikaX, pikaY, px, pikaPalMap, false)

	if allStandby {
		// Floating Zzz sleep indicator
		zShift := float32((tick/4)%3) * 2.5 * s
		c.DrawMonoText("Z", pikaX+14*px+4*s, y+8*s-zShift*0.4, 14*s, 14*s, 9.5*s, fwBold, rgb(148, 163, 184), dtLeft)
		c.DrawMonoText("z", pikaX+14*px+14*s, y+4*s-zShift*0.6, 12*s, 12*s, 8*s, fwBold, rgbaCol(148, 163, 184, 170), dtLeft)
		return
	}

	// Electric Thunderbolt zigzag arcing out from Pikachu (extra intense when anyCharging!)
	boltX := pikaX + 14*px + 4*s
	boltEnd := x + w - 8*s
	if boltEnd <= boltX+12*s {
		return
	}
	showBolt := anyCharging || (tick%16 < 10)
	if showBolt {
		midY := y + h*0.5
		segs := 5
		segW := (boltEnd - boltX) / float32(segs)
		amp := 4.5 * s
		if anyCharging {
			amp = 6.2 * s
		}
		var prevX, prevY float32 = boltX, midY
		for i := 1; i <= segs; i++ {
			nx := boltX + float32(i)*segW
			dir := float32(1)
			if (i+tick)%2 == 0 {
				dir = -1
			}
			ny := midY + dir*amp
			if i == segs {
				ny = midY
			}
			c.DrawLine(prevX, prevY, nx, ny, 2.2*s, rgb(250, 204, 21))
			c.DrawLine(prevX, prevY, nx, ny, 0.9*s, rgb(254, 249, 195))
			prevX, prevY = nx, ny
		}
		c.FillCircle(boltEnd, midY, 2.6*s, rgbaCol(250, 204, 21, 130))
		c.FillCircle(boltEnd, midY, 1.3*s, rgb(255, 255, 255))
	}
}

// ============================================================================
// 06 · BONFIRE ZEN — DARK SOULS / HOLLOW KNIGHT COILED SWORD & FIREFLIES
// ============================================================================

func (c *canvas) drawStageBonfire(x, y, w, h, s float32, tick int, anyCharging, allFull bool) {
	cx := x + w*0.5
	baseY := y + h - 3*s

	// Soft warm ambient glow on the taskbar surface
	glowCol := rgb(234, 88, 12)
	flameOuter := rgb(234, 88, 12)
	flameMid := rgb(250, 204, 21)
	if anyCharging {
		glowCol = rgb(56, 189, 248) // Soul Cyan flame when charging!
		flameOuter = rgb(2, 132, 199)
		flameMid = rgb(125, 211, 252)
	} else if allFull {
		glowCol = rgb(251, 191, 36) // Bonfire Lit Gold
		flameOuter = rgb(245, 158, 11)
		flameMid = rgb(254, 240, 138)
	}
	c.FillCircle(cx, baseY-4*s, 11*s, rgbaCol(glowCol.R, glowCol.G, glowCol.B, 34))

	// Ash mound
	c.FillRoundedRect(cx-10*s, baseY-3*s, 20*s, 3.5*s, 2*s, rgb(71, 85, 105))

	// Flickering layered flame
	flicker := float32(math.Sin(float64(tick)*0.65)) * 1.8 * s
	c.FillCircle(cx, baseY-6.5*s, 5.2*s, flameOuter)
	c.FillCircle(cx+flicker*0.4, baseY-10.5*s, 3.4*s, flameOuter)
	c.FillCircle(cx, baseY-6*s, 3.3*s, flameMid)
	c.FillCircle(cx-flicker*0.3, baseY-8.5*s, 2.0*s, rgb(254, 249, 195))

	// Coiled Sword planted cleanly through the bonfire
	c.DrawLine(cx, baseY-19*s, cx, baseY-2*s, 1.5*s, rgb(203, 213, 225))
	c.DrawLine(cx-3.5*s, baseY-15*s, cx+3.5*s, baseY-15*s, 1.4*s, rgb(148, 163, 184))

	// Drifting embers & Hollow Knight cyan Lumafly fireflies
	for i := 0; i < 4; i++ {
		rise := float32((tick*2+i*11)%22) * 0.85 * s
		drift := float32(math.Sin(float64(tick)*0.25+float64(i)*1.7)) * 22 * s
		ex := cx + drift
		ey := baseY - 5*s - rise
		if ey > y+2*s && ex > x+4*s && ex < x+w-4*s {
			ec := rgb(251, 146, 60)
			if i%2 == 0 {
				ec = rgb(56, 189, 248) // Lumafly cyan firefly
			}
			c.FillCircle(ex, ey, 2.6*s, rgbaCol(ec.R, ec.G, ec.B, 55))
			c.FillCircle(ex, ey, 1.2*s, ec)
		}
	}
}

// ============================================================================
// 07 · STAR WARS v2 — X-WING vs TIE FIGHTER TRENCH RUN & DARTH VADER PIXEL HUD
// ============================================================================

// ============================================================================
// 07 · STAR BLADE — PROCEDURAL STARFIGHTERS, LASER BOLTS & PLASMA CORES
// ============================================================================

var (
	starShipPal = map[byte]rgba{
		'W': rgb(226, 232, 240),
		'S': rgb(148, 163, 184),
		'B': rgb(41, 182, 255),
		'Y': rgb(255, 232, 31),
		'R': rgb(255, 64, 88),
	}
	sprStarfighter = []string{
		"..WW......",
		".WBBW.....",
		"..SWWW....",
		"Y.SWWWWW..",
		".SWWBBWWW.",
		"Y.SWWWWW..",
		"..SWWW....",
		".WBBW.....",
		"..WW......",
	}
	dronePal = map[byte]rgba{
		'D': rgb(100, 116, 139),
		'G': rgb(203, 213, 225),
		'R': rgb(255, 32, 56),
		'K': rgb(30, 41, 59),
	}
	sprInterceptor = []string{
		".DD....DD.",
		".DG....GD.",
		".DGKRRKGD.",
		".DGRRRRGD.",
		".DGKRRKGD.",
		".DG....GD.",
		".DD....DD.",
	}
)

func (c *canvas) drawStageStarBlade(x, y, w, h, s float32, tick int, anyCharging, anyCritical, allFull bool) {
	// Subtle deep-space starfield streaks (transparent background)
	starSpeed := float32(1.4)
	if anyCharging {
		starSpeed = 4.2 // Hyperspace boost
	}
	for i := 0; i < 6; i++ {
		sx := x + w - float32(math.Mod(float64(tick)*float64(starSpeed)+float64(i)*19.3, float64(w-4*s))) - 2*s
		sy := y + 3*s + float32((i*11)%int(max32(8, h-6*s)))
		if anyCharging {
			c.DrawLine(sx, sy, min32(x+w-2*s, sx+8*s), sy, 1.0*s, rgbaCol(255, 232, 31, 140))
		} else {
			c.FillCircle(sx, sy, 0.9*s, rgbaCol(255, 232, 31, 125))
		}
	}

	// Bobbing orbital motion
	xBob := float32(math.Sin(float64(tick)*0.28)) * 3.0 * s
	dBob := float32(math.Cos(float64(tick)*0.32)) * 3.0 * s

	px := max32(1.2, (h-8*s)/9.5)
	shipW := 10 * px
	shipH := 9 * px
	shipX := x + 6*s
	shipY := y + (h-shipH)*0.5 + xBob

	if anyCharging {
		// Blue-gold hyperdrive afterburner glow behind starfighter
		c.FillCircle(shipX+1*s, shipY+shipH*0.5, 7*s, rgbaCol(41, 182, 255, 95))
		c.DrawLine(x+1*s, shipY+shipH*0.35, shipX+2*s, shipY+shipH*0.35, 1.6*s, rgbaCol(255, 232, 31, 210))
		c.DrawLine(x+1*s, shipY+shipH*0.65, shipX+2*s, shipY+shipH*0.65, 1.6*s, rgbaCol(255, 232, 31, 210))
	} else if allFull {
		c.FillCircle(shipX+shipW*0.5, shipY+shipH*0.5, shipW*0.65, rgbaCol(255, 232, 31, 68))
	}
	c.drawPixelMatrix(sprStarfighter, shipX, shipY, px, starShipPal, false)

	// Center: Live plasma bolts trading fire across the taskbar
	rightW := 10 * px
	rightX := x + w - rightW - 6*s
	laserStart := shipX + shipW + 2*s
	laserEnd := rightX - 2*s
	if laserEnd > laserStart+8*s {
		span := laserEnd - laserStart
		t1 := float32(math.Mod(float64(tick)*0.11, 1.0))
		bx1 := laserStart + t1*span
		by1 := y + h*0.36 + xBob*0.5
		boltCol := rgb(34, 255, 136)
		if anyCharging {
			boltCol = rgb(41, 182, 255)
		}
		c.DrawLine(bx1, by1, min32(laserEnd, bx1+9*s), by1, 2.6*s, rgbaCol(boltCol.R, boltCol.G, boltCol.B, 90))
		c.DrawLine(bx1, by1, min32(laserEnd, bx1+9*s), by1, 1.3*s, boltCol)
		c.DrawLine(bx1+1*s, by1, min32(laserEnd, bx1+8*s), by1, 0.6*s, rgb(255, 255, 255))

		t2 := float32(math.Mod(float64(tick)*0.11+0.52, 1.0))
		bx2 := laserEnd - t2*span
		by2 := y + h*0.66 + dBob*0.5
		c.DrawLine(max32(laserStart, bx2-9*s), by2, bx2, by2, 2.6*s, rgbaCol(255, 32, 56, 95))
		c.DrawLine(max32(laserStart, bx2-9*s), by2, bx2, by2, 1.3*s, rgb(255, 32, 56))
	}

	// Right: Critical pulses crimson plasma core; otherwise orbital interceptor
	rightH := 7 * px
	rightY := y + (h-rightH)*0.5 + dBob
	if anyCritical {
		pulse := float32(0.75 + 0.25*math.Sin(float64(tick)*0.55))
		rcx := rightX + rightW*0.5
		rcy := y + h*0.5
		c.FillCircle(rcx, rcy, rightW*0.55*pulse, rgbaCol(255, 32, 56, 95))
		c.DrawArc(rcx, rcy, rightW*0.42, float32(tick*9), float32(tick*9+220), 1.6*s, rgb(255, 32, 56))
		c.FillCircle(rcx, rcy, 3.0*s, rgb(255, 232, 31))
	} else {
		c.drawPixelMatrix(sprInterceptor, rightX, rightY, px, dronePal, false)
	}
}

// ============================================================================
// 08 · VOXEL CRAFT — FLICKERING TORCH, FLOATING XP ORBS & ENERGY BLOCK
// ============================================================================

var (
	voxelBlockPalMap = map[byte]rgba{
		'G': rgb(34, 197, 94),
		'g': rgb(22, 163, 74),
		'L': rgb(134, 239, 172),
		'D': rgb(21, 128, 61),
	}
	voxelFlashPalMap = map[byte]rgba{
		'G': rgb(248, 250, 252),
		'g': rgb(226, 232, 240),
		'L': rgb(254, 202, 202),
		'D': rgb(239, 68, 68),
	}
	sprVoxelCube = []string{
		".DDDDDDDD.",
		".DGGGGGGD.",
		".DGLLLLGD.",
		".DGLGGLGD.",
		".DGLGGLGD.",
		".DGLLLLGD.",
		".DGgGGgGD.",
		".DGGGGGGD.",
		".DDDDDDDD.",
		"..........",
	}
)

func (c *canvas) drawStageVoxelCraft(x, y, w, h, s float32, tick int, anyCharging, anyCritical bool) {
	baseY := y + h - 2*s

	// Pixel Torch on the left with warm halo & rising smoke puff
	tx := x + 12*s
	c.FillCircle(tx+2*s, baseY-14*s, 7*s, rgbaCol(249, 115, 22, 52))
	c.FillRect(tx, baseY-12*s, 3.6*s, 12*s, rgb(146, 64, 14))
	c.FillRect(tx+0.8*s, baseY-12*s, 1.2*s, 12*s, rgb(180, 83, 9))
	// Flame tip
	flk := float32(tick%2) * 0.8 * s
	c.FillRect(tx-0.8*s, baseY-16*s-flk, 5.2*s, 4.5*s, rgb(249, 115, 22))
	c.FillRect(tx+0.2*s, baseY-15*s-flk, 3.2*s, 3.0*s, rgb(250, 204, 21))
	c.FillRect(tx+1.0*s, baseY-14.2*s-flk, 1.6*s, 1.6*s, rgb(254, 249, 195))
	// Smoke pixel drifting up
	smokeY := baseY - 19*s - float32((tick/2)%5)*1.4*s
	if smokeY > y+1*s {
		c.FillRect(tx+1*s+flk, smokeY, 2.2*s, 2.2*s, rgbaCol(148, 163, 184, 115))
	}

	// Floating green XP Orbs bobbing in the middle
	for i := 0; i < 3; i++ {
		ox := x + 36*s + float32(i)*13*s
		bob := float32(math.Sin(float64(tick)*0.4+float64(i)*1.5)) * 4 * s
		if anyCharging {
			// Rise continuously while charging
			bob = -float32((tick*2+i*7)%16) * 0.7 * s
		}
		oy := y + h*0.56 + bob
		if oy < y+4*s {
			oy = y + 4*s
		}
		orbCol := rgb(74, 222, 128)
		if i == 1 {
			orbCol = rgb(190, 242, 100)
		}
		c.FillCircle(ox, oy, 4.0*s, rgbaCol(orbCol.R, orbCol.G, orbCol.B, 70))
		c.FillCircle(ox, oy, 2.2*s, orbCol)
		c.FillCircle(ox-0.7*s, oy-0.7*s, 0.8*s, rgb(240, 253, 244))
	}

	// Glowing voxel energy cube on the right (flashes crimson alert when battery is critical)
	px := (h - 7*s) / 10.5
	if px < 1.3 {
		px = 1.3
	}
	cubeX := x + w - 10*px - 5*s
	peek := float32(math.Sin(float64(tick)*0.18)) * 1.6 * s
	cubeY := baseY - 10*px + max32(0, peek)
	palMap := voxelBlockPalMap
	if anyCritical && (tick/2)%2 == 0 {
		palMap = voxelFlashPalMap
	}
	c.drawPixelMatrix(sprVoxelCube, cubeX, cubeY, px, palMap, false)
}

// ============================================================================
// PLUG-IN CELEBRATION BURSTS — ALL 8 THEMES (TRIGGERED ON CABLE CONNECT)
// ============================================================================

var (
	starmanPalGold = map[byte]rgba{
		'Y': rgb(250, 204, 21),
		'W': rgb(254, 249, 195),
		'O': rgb(245, 158, 11),
		'K': rgb(24, 24, 30),
	}
	starmanPalCyan = map[byte]rgba{
		'Y': rgb(56, 189, 248),
		'W': rgb(255, 255, 255),
		'O': rgb(250, 204, 21),
		'K': rgb(15, 23, 42),
	}
	sprStarman = []string{
		"....O....",
		"...OYO...",
		"OOOYWYOOO",
		".OYYKYYO.",
		"..OYWYO..",
		".OYYYYYO.",
		".OO...OO.",
	}
	estusPalMap = map[byte]rgba{
		'G': rgb(251, 191, 36),
		'W': rgb(254, 249, 195),
		'B': rgb(217, 119, 6),
		'S': rgb(148, 163, 184),
	}
	sprEstusFlask = []string{
		"..SS..",
		"..BB..",
		".BWWB.",
		"BGGWGB",
		"BGGGGB",
		".BBBB.",
	}
)

// celebrationEnvelope returns a smooth [0..1] fade-in / hold / fade-out envelope for p in [0..1].
func celebrationEnvelope(p float32) float32 {
	if p <= 0 || p >= 1 {
		return 0
	}
	if p < 0.14 {
		return p / 0.14
	}
	if p > 0.76 {
		return (1.0 - p) / 0.24
	}
	return 1.0
}

func scaleAlpha(a uint8, env float32) uint8 {
	v := float32(a) * clamp01(env)
	if v > 255 {
		return 255
	}
	if v < 0 {
		return 0
	}
	return uint8(v + 0.5)
}

func (c *canvas) drawStagePlugInCelebration(themeID string, x, y, w, h, s float32, tick int, p float32) {
	env := celebrationEnvelope(p)
	if env <= 0.01 {
		return
	}
	cx := x + w*0.5
	cy := y + h*0.5
	baseY := y + h - 2*s

	switch themeID {
	case "arcade":
		// SUPER COMBO! Expanding cyan + gold Super Art aura rings + vertical energy streaks + sparks
		ringP := float32(math.Mod(float64(p)*2.6, 1.0))
		r1 := (5.0 + ringP*16.0) * s
		c.DrawArc(x+15*s, cy+1*s, r1, 0, 360, 1.8*s, rgbaCol(0, 229, 255, scaleAlpha(210, (1-ringP)*env)))
		c.DrawArc(x+15*s, cy+1*s, r1*0.65, 0, 360, 1.5*s, rgbaCol(255, 214, 0, scaleAlpha(220, (1-ringP)*env)))
		// Rising Super Art aura pillars
		for i := 0; i < 4; i++ {
			px := x + 12*s + float32(i)*24*s
			if px > x+w-6*s {
				break
			}
			ph := (6.0 + float32(math.Sin(float64(tick)*0.8+float64(i)*1.3))*4.0) * s * env
			c.FillRect(px, baseY-ph, 2.0*s, ph, rgbaCol(255, 214, 0, scaleAlpha(165, env)))
		}
		if tick%2 == 0 {
			c.drawArcadeSpark(cx, cy-1*s, 1.5*s, rgb(255, 214, 0), tick)
		} else {
			c.drawArcadeSpark(cx, cy-1*s, 1.5*s, rgb(0, 229, 255), tick+1)
		}
		// Floating "SUPER!" flash badge
		rise := p * 4.0 * s
		c.DrawMonoText("SUPER!", x+w*0.24, y+2*s-rise*0.4, w*0.54, 12*s, 8.2*s, fwBold, rgbaCol(255, 230, 80, scaleAlpha(255, env)), dtCenter)

	case "pixelquest":
		// POWER-UP! Flashing Starman rising out of '?' block with celebratory sparkles
		px := max32(1.1, (h-8*s)/10.0)
		rise := float32(math.Sin(float64(min32(p*1.6, 1.0))*math.Pi*0.5)) * 7.5 * s
		starX := x + w*0.48 - 4.5*px
		starY := y + 6*s - rise*0.55
		if starY < y+1*s {
			starY = y + 1*s
		}
		starPal := starmanPalGold
		if tick%2 == 1 {
			starPal = starmanPalCyan
		}
		c.FillCircle(starX+4.5*px, starY+3.5*px, 7.5*s, rgbaCol(250, 204, 21, scaleAlpha(80, env)))
		c.drawPixelMatrix(sprStarman, starX, starY, px, starPal, false)
		// Twin power-up sparkles
		for i := 0; i < 4; i++ {
			ang := float64(tick)*0.55 + float64(i)*math.Pi*0.5
			sx := starX + 4.5*px + float32(math.Cos(ang))*11*s
			sy := starY + 3.5*px + float32(math.Sin(ang))*5.5*s
			if sx > x+2*s && sx < x+w-2*s && sy > y+1*s && sy < baseY {
				c.FillRect(sx-1*s, sy-1*s, 2.2*s, 2.2*s, rgbaCol(254, 249, 195, scaleAlpha(235, env)))
			}
		}
		c.DrawMonoText("UP!", x+w*0.60, y+1*s, 24*s, 11*s, 7.8*s, fwBold, rgbaCol(74, 222, 128, scaleAlpha(255, env)), dtLeft)

	case "neonmaze":
		// POWER PELLET! Giant cyan-gold energy shockwave rings + starburst + "POWER!"
		ringP := float32(math.Mod(float64(p)*2.8, 1.0))
		c.FillCircle(cx, cy, (5.5+ringP*11.0)*s, rgbaCol(56, 189, 248, scaleAlpha(55, (1-ringP)*env)))
		c.DrawArc(cx, cy, (4.0+ringP*16.0)*s, 0, 360, 1.8*s, rgbaCol(56, 189, 248, scaleAlpha(230, (1-ringP)*env)))
		c.DrawArc(cx, cy, (2.5+ringP*10.0)*s, 0, 360, 1.4*s, rgbaCol(250, 204, 21, scaleAlpha(210, (1-ringP)*env)))
		c.drawArcadeSpark(cx, cy, 1.35*s, rgb(254, 240, 138), tick)
		c.DrawMonoText("POWER!", x+w*0.20, y+1*s, w*0.60, 11*s, 7.8*s, fwBold, rgbaCol(56, 189, 248, scaleAlpha(255, env)), dtCenter)

	case "hyperdash":
		// SUPER SONIC BOOST! Golden Chaos Emerald aura + 5 expanding golden rings
		ringP := float32(math.Mod(float64(p)*2.5, 1.0))
		c.FillCircle(cx, cy, (8+ringP*10)*s, rgbaCol(250, 204, 21, scaleAlpha(65, (1-ringP)*env)))
		for i := 0; i < 5; i++ {
			ang := float64(tick)*0.4 + float64(i)*(2*math.Pi/5.0)
			dist := (5.0 + ringP*14.0) * s
			rx := cx + float32(math.Cos(ang))*dist*1.45
			ry := cy + float32(math.Sin(ang))*dist*0.48
			if rx > x+4*s && rx < x+w-4*s && ry > y+3*s && ry < baseY-2*s {
				c.DrawArc(rx, ry, 3.2*s, 0, 360, 1.5*s, rgbaCol(250, 204, 21, scaleAlpha(240, env)))
			}
		}
		// Speed streaks across stage
		c.FillRoundedRect(x+4*s, cy-4*s, (w-8*s)*env, 1.4*s, 0.7*s, rgbaCol(56, 189, 248, scaleAlpha(185, env)))
		c.FillRoundedRect(x+10*s, cy+4*s, (w-20*s)*env, 1.4*s, 0.7*s, rgbaCol(254, 240, 138, scaleAlpha(185, env)))

	case "voltspark":
		// THUNDERBOLT SURGE! Golden electric aura around Pikachu + twin high-voltage arcs + stars
		pikaCX := x + 16*s
		ringP := float32(math.Mod(float64(p)*3.0, 1.0))
		c.FillCircle(pikaCX, cy, (7+ringP*8)*s, rgbaCol(250, 204, 21, scaleAlpha(85, (1-ringP)*env)))
		c.DrawArc(pikaCX, cy, (6+ringP*11)*s, 0, 360, 1.6*s, rgbaCol(254, 249, 195, scaleAlpha(220, (1-ringP)*env)))
		// Twin upper/lower high-voltage lightning forks
		startX := x + 28*s
		endX := x + w - 6*s
		if endX > startX+14*s {
			for fork := -1; fork <= 1; fork += 2 {
				var px0, py0 float32 = startX, cy
				segs := 4
				segW := (endX - startX) / float32(segs)
				for i := 1; i <= segs; i++ {
					nx := startX + float32(i)*segW
					j := float32(((i + tick) % 2)*2 - 1)
					ny := cy + float32(fork)*4.2*s + j*2.5*s
					if ny < y+2*s {
						ny = y + 2*s
					}
					if ny > baseY-2*s {
						ny = baseY - 2*s
					}
					c.DrawLine(px0, py0, nx, ny, 1.8*s, rgbaCol(250, 204, 21, scaleAlpha(235, env)))
					c.DrawLine(px0, py0, nx, ny, 0.8*s, rgbaCol(255, 255, 255, scaleAlpha(240, env)))
					px0, py0 = nx, ny
				}
			}
			c.drawArcadeSpark(endX-2*s, cy, 1.3*s, rgb(254, 249, 195), tick)
		}

	case "bonfire":
		// BONFIRE KINDLED / ESTUS FLASK! Tall golden-cyan ember pillar + rising Estus Flask glow
		flare := (1.0 + 0.25*float32(math.Sin(float64(tick)*0.9))) * env
		c.FillCircle(cx, baseY-8*s, 14*s*flare, rgbaCol(251, 191, 36, scaleAlpha(72, env)))
		c.FillCircle(cx, baseY-10*s, 8.5*s*flare, rgbaCol(56, 189, 248, scaleAlpha(70, env)))
		// Tall kindled golden flame flare
		c.FillRoundedRect(cx-3.2*s, y+2*s, 6.4*s, (baseY-y-5*s)*env, 3*s, rgbaCol(251, 191, 36, scaleAlpha(135, env)))
		c.FillRoundedRect(cx-1.4*s, y+4*s, 2.8*s, (baseY-y-8*s)*env, 1.4*s, rgbaCol(254, 249, 195, scaleAlpha(210, env)))
		// Rising glowing Estus Flask pixel sprite to the right of the coiled sword
		epx := max32(1.2, (h-10*s)/8.0)
		estusY := baseY - 6*epx - p*5.5*s
		if estusY < y+2*s {
			estusY = y + 2*s
		}
		c.FillCircle(cx+16*s+3*epx, estusY+3*epx, 6.5*s, rgbaCol(251, 191, 36, scaleAlpha(85, env)))
		c.drawPixelMatrix(sprEstusFlask, cx+16*s, estusY, epx, estusPalMap, false)
		// Rich rising ember shower
		for i := 0; i < 6; i++ {
			rise := float32((tick*3+i*7)%24) * 0.9 * s
			ex := cx + float32(math.Sin(float64(tick)*0.35+float64(i)*1.4))*28*s
			ey := baseY - 3*s - rise
			if ey > y+1*s && ex > x+3*s && ex < x+w-3*s {
				c.FillCircle(ex, ey, 1.4*s, rgbaCol(254, 240, 138, scaleAlpha(230, env)))
			}
		}

	case "starblade":
		// HYPERDRIVE JUMP! Expanding Star Gold + Plasma Blue shockwave rings
		ringP := float32(math.Mod(float64(p)*2.7, 1.0))
		clashY := y + h*0.50
		c.FillCircle(cx, clashY, (5.0+ringP*11.0)*s, rgbaCol(255, 232, 31, scaleAlpha(85, (1-ringP)*env)))
		c.DrawArc(cx, clashY, (4.0+ringP*18.0)*s, 0, 360, 2.0*s, rgbaCol(41, 182, 255, scaleAlpha(235, (1-ringP)*env)))
		c.DrawArc(cx, clashY, (2.5+ringP*12.0)*s, 0, 360, 1.2*s, rgbaCol(255, 232, 31, scaleAlpha(245, (1-ringP)*env)))
		c.drawArcadeSpark(cx, clashY, 1.8*s, rgb(255, 232, 31), tick)

	case "voxelcraft":
		// LEVEL UP! Fountain of glowing lime/gold XP orbs & diamond enchantment sparkles
		for i := 0; i < 8; i++ {
			frac := float32(math.Mod(float64(p)*2.2+float64(i)*0.19, 1.0))
			ox := x + 16*s + float32(i)*10.5*s
			if ox > x+w-8*s {
				continue
			}
			oy := baseY - frac*(h-4*s)
			col := rgb(74, 222, 128)
			if i%3 == 0 {
				col = rgb(250, 204, 21) // Gold level-up orb
			} else if i%3 == 2 {
				col = rgb(56, 189, 248) // Enchant diamond glint
			}
			c.FillCircle(ox, oy, 3.6*s, rgbaCol(col.R, col.G, col.B, scaleAlpha(85, env)))
			c.FillRect(ox-1.3*s, oy-1.3*s, 2.6*s, 2.6*s, rgbaCol(col.R, col.G, col.B, scaleAlpha(245, env)))
		}
		c.DrawMonoText("+XP!", x+w*0.24, y+1*s, w*0.48, 11*s, 8.0*s, fwBold, rgbaCol(190, 242, 100, scaleAlpha(255, env)), dtCenter)
	}
}
