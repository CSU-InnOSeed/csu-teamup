package application

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"

	"csu-teamup/internal/modules/asset/domain"
	"csu-teamup/internal/shared"
)

func TestVerificationReencodeNearLimit(t *testing.T) {
	// 约 9.92 MiB 的原图用固定质量 90 编码会超限。
	src := image.NewGray(image.Rect(0, 0, 4096, 3848))
	rand.New(rand.NewSource(7)).Read(src.Pix)
	var input bytes.Buffer
	if err := jpeg.Encode(&input, src, &jpeg.Options{Quality: 84}); err != nil {
		t.Fatal(err)
	}
	if input.Len() > maxImage || input.Len() < 9<<20 {
		t.Fatal(input.Len())
	}
	data, mime, err := prepareImage(t.Context(), bytes.NewReader(input.Bytes()), maxImage, domain.AssetVerification)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	t.Logf("input=%d output=%d size=%dx%d", input.Len(), len(data), cfg.Width, cfg.Height)
	if err != nil || mime != "image/jpeg" || len(data) > maxImage || cfg.Width != 4096 || cfg.Height != 3848 {
		t.Fatalf("unexpected output %s %v", mime, err)
	}
}

func TestImageLimits(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 6001, 4000))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input []byte
		limit int64
		code  string
	}{
		{buf.Bytes(), maxImage, "image_too_many_pixels"},
		{buf.Bytes(), int64(buf.Len() - 1), "image_too_large"},
		{[]byte("broken"), maxImage, "invalid_image"},
	} {
		_, _, err := prepareImage(t.Context(), bytes.NewReader(tc.input), tc.limit, domain.AssetVerification)
		if e, ok := err.(*shared.Error); !ok || e.Code != tc.code || e.Status != 422 {
			t.Fatalf("expected %s, got %v", tc.code, err)
		}
	}
}

func TestTransparentDocument(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	rand.New(rand.NewSource(1)).Read(src.Pix)
	clear(src.Pix[:256*64*4])
	for _, tc := range []struct {
		limit int64
		mime  string
	}{{maxImage, "image/png"}, {50000, "image/jpeg"}} {
		data, mime, err := encodeImage(t.Context(), src, "png", tc.limit, domain.AssetVerification)
		if err != nil || mime != tc.mime || int64(len(data)) > tc.limit {
			t.Fatalf("%s %v", mime, err)
		}
		dst, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		r, _, _, a := dst.At(10, 10).RGBA()
		if mime == "image/png" && a != 0 || mime == "image/jpeg" && r < 65000 {
			t.Fatal("incorrect document background")
		}
	}
}
