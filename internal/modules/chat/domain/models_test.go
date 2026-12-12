package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizePair(t *testing.T) {
	a, b := NormalizePair(9, 3)
	if a != 3 || b != 9 {
		t.Fatalf("NormalizePair(9,3) = %d,%d", a, b)
	}
	a, b = NormalizePair(3, 9)
	if a != 3 || b != 9 {
		t.Fatalf("NormalizePair(3,9) = %d,%d", a, b)
	}
}

func TestCleanBody(t *testing.T) {
	body, err := CleanBody("  hello  ")
	if err != nil || body != "hello" {
		t.Fatalf("CleanBody trimmed = %q, %v", body, err)
	}
	if _, err := CleanBody("   "); err == nil {
		t.Fatal("blank body was accepted")
	}
	if _, err := CleanBody("a\x00b"); err == nil {
		t.Fatal("NUL byte was accepted")
	}
	if _, err := CleanBody(strings.Repeat("好", MaxBodyRunes)); err != nil {
		t.Fatalf("maximum body was rejected: %v", err)
	}
	if _, err := CleanBody(strings.Repeat("好", MaxBodyRunes+1)); err == nil {
		t.Fatal("oversized body was accepted")
	}
}

func TestCleanClientID(t *testing.T) {
	if id, err := CleanClientID("  retry-1 "); err != nil || id != "retry-1" {
		t.Fatalf("CleanClientID = %q, %v", id, err)
	}
	if id, err := CleanClientID(""); err != nil || id != "" {
		t.Fatalf("empty client ID = %q, %v", id, err)
	}
	if _, err := CleanClientID(strings.Repeat("x", MaxClientID+1)); err == nil {
		t.Fatal("oversized client ID was accepted")
	}
	if _, err := CleanClientID("bad\nid"); err == nil {
		t.Fatal("control character was accepted")
	}
}

func TestPreview(t *testing.T) {
	short := "hello"
	if Preview(short) != short {
		t.Fatal("short preview changed")
	}
	long := strings.Repeat("好", PreviewRunes+10)
	preview := Preview(long)
	if runes := utf8.RuneCountInString(preview); runes != PreviewRunes {
		t.Fatalf("preview rune count = %d, want %d", runes, PreviewRunes)
	}
	if !strings.HasSuffix(preview, "…") {
		t.Fatal("long preview does not end with an ellipsis")
	}
}
