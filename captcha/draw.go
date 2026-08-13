package captcha

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	"math/rand/v2"

	"strings"
)

// DrawImage 生成验证码图片，返回 base64 data URL
func DrawImage(question string) (string, error) {
	width := 240
	height := 80

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// 白色背景
	bg := color.RGBA{255, 255, 255, 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	// 噪点（增强抗OCR）
	for range 300 {
		x := rand.IntN(width)
		y := rand.IntN(height)
		c := color.RGBA{uint8(rand.IntN(220)), uint8(rand.IntN(220)), uint8(rand.IntN(220)), 255}
		fillBlock(img, x, y, 2, c)
	}

	// 干扰线
	for range 8 {
		x1 := rand.IntN(width)
		y1 := rand.IntN(height)
		x2 := rand.IntN(width)
		y2 := rand.IntN(height)
		lineColor := color.RGBA{
			uint8(rand.IntN(180)),
			uint8(rand.IntN(180)),
			uint8(rand.IntN(180)),
			255,
		}
		thickness := rand.IntN(3) + 1 // 1-3px粗
		drawThickLine(img, x1, y1, x2, y2, lineColor, thickness)
	}

	// 随机对角短线（增加OCR难度）
	for range 20 {
		x1 := rand.IntN(width)
		y1 := rand.IntN(height)
		x2 := x1 + rand.IntN(20) - 10
		y2 := y1 + rand.IntN(20) - 10
		c := color.RGBA{uint8(rand.IntN(200)), uint8(rand.IntN(200)), uint8(rand.IntN(200)), 255}
		drawThickLine(img, x1, y1, x2, y2, c, 1)
	}

	// 逐字符绘制文字（带颜色微变）
	textColorBase := color.RGBA{40, 40, 40, 255}
	face := basicfont.Face7x13
	str := strings.TrimSpace(question)
	scale := 2

	// 计算文本总宽度以居中
	totalLen := font.MeasureString(face, str).Round()
	startX := ((width / scale) - totalLen) / 2
	baseY := (height / scale) / 2 + face.Descent

	// 创建临时小图用于绘制
	smallW := width / scale
	smallH := height / scale
	smallImg := image.NewRGBA(image.Rect(0, 0, smallW, smallH))
	draw.Draw(smallImg, smallImg.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	d := &font.Drawer{
		Dst:     smallImg,
		Src:     &image.Uniform{textColorBase},
		Face:    face,
		Dot:     fixed.P(startX, baseY),
	}
	d.DrawString(str)

	// 放大到目标尺寸
	for sy := 0; sy < smallH; sy++ {
		for sx := 0; sx < smallW; sx++ {
			_, _, _, a := smallImg.At(sx, sy).RGBA()
			if a > 128<<8 {
				c := smallImg.RGBAAt(sx, sy)
				fillBlock(img, sx*scale, sy*scale, scale, c)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func fillBlock(img *image.RGBA, x, y, size int, c color.RGBA) {
	for dy := 0; dy < size; dy++ {
		for dx := 0; dx < size; dx++ {
			px := x + dx
			py := y + dy
			if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
				img.Set(px, py, c)
			}
		}
	}
}

func drawThickLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA, thickness int) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	sx, sy := 1, 1
	if x1 > x2 {
		sx = -1
	}
	if y1 > y2 {
		sy = -1
	}
	err := dx - dy

	for {
		if x1 >= 0 && x1 < img.Bounds().Dx() && y1 >= 0 && y1 < img.Bounds().Dy() {
			fillBlock(img, x1, y1, thickness, c)
		}
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
