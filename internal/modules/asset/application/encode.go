package application

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	"csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/shared"
	"golang.org/x/image/draw"
)

var errEncodedLimit = errors.New("encoded image exceeds limit")

// 编码时就限制输出，避免为超限的 PNG 分配完整的输出缓冲区。
type imageBuffer struct {
	data  bytes.Buffer
	limit int64
}

func (b *imageBuffer) Write(p []byte) (int, error) {
	if int64(b.data.Len()+len(p)) > b.limit {
		return 0, errEncodedLimit
	}
	return b.data.Write(p)
}

func encodeImage(ctx context.Context, src image.Image, format string, limit int64, purpose string) ([]byte, string, error) {
	out := imageBuffer{limit: limit}
	if format == "png" {
		if err := png.Encode(&out, src); err == nil {
			return out.data.Bytes(), "image/png", nil
		} else if !errors.Is(err, errEncodedLimit) {
			return nil, "", err
		}
		// 透明截图转 JPEG 前铺白底，避免黑色文字消失。
		if opaque, ok := src.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
			white := image.NewRGBA(src.Bounds())
			draw.Draw(white, white.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(white, white.Bounds(), src, src.Bounds().Min, draw.Over)
			src = white
		}
	}
	qualities := []int{90, 82, 74}
	if purpose == domain.AssetVerification || purpose == domain.AssetContact {
		qualities = []int{95, 89, 83}
	}
	// 各次编码都取自解码后的原图，避免多轮 JPEG 压缩累积损失。
	for _, percent := range []int{100, 80, 60} {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		candidate := src
		if percent < 100 {
			b := src.Bounds()
			scaled := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*percent/100), max(1, b.Dy()*percent/100)))
			draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), src, b, draw.Src, nil)
			candidate = scaled
		}
		for _, quality := range qualities {
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
			out.data.Reset()
			err := jpeg.Encode(&out, candidate, &jpeg.Options{Quality: quality})
			if err == nil {
				return out.data.Bytes(), "image/jpeg", nil
			}
			if !errors.Is(err, errEncodedLimit) {
				return nil, "", err
			}
		}
	}
	return nil, "", shared.Problem(422, "image_too_large_after_processing")
}
