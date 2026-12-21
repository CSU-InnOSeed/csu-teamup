package domain

import (
	"testing"
	"time"
)

func TestNicknameWeek(t *testing.T) {
	u := User{Status: "ACTIVE", Nickname: "原昵称"}
	sunday := time.Date(2026, 12, 20, 15, 59, 59, 0, time.UTC)
	if err := u.ChangeNickname(" 原昵称 ", sunday); err != nil || u.NicknameNextAt != nil {
		t.Fatal("unchanged name consumed quota")
	}
	if err := u.ChangeNickname("新昵称", sunday); err != nil {
		t.Fatal(err)
	}
	if err := u.ChangeNickname("新昵称", sunday); err != nil {
		t.Fatal(err)
	}
	if err := u.ChangeNickname("再次修改", sunday); err == nil || u.Nickname != "新昵称" {
		t.Fatal("weekly limit bypassed")
	}
	monday := sunday.Add(time.Second)
	if err := u.ChangeNickname("再次修改", monday); err != nil || !u.NicknameNextAt.Equal(monday.Add(7*24*time.Hour)) {
		t.Fatal("Monday reset failed", err)
	}
}

func TestNormalizeEmail(t *testing.T) {
	for _, valid := range []string{"student@example.com", " Student@Example.COM ", "a.b+c@example.co.uk"} {
		got, err := NormalizeEmail(valid)
		if err != nil {
			t.Fatalf("NormalizeEmail(%q) returned %v", valid, err)
		}
		want := valid
		if valid == " Student@Example.COM " {
			want = "student@example.com"
		}
		if got != want {
			t.Fatalf("NormalizeEmail(%q) = %q, want %q", valid, got, want)
		}
	}
	for _, invalid := range []string{"", "student", "student@", "@example.com", "student@example", "a@b", "学生@example.com", "Student <student@example.com>"} {
		if _, err := NormalizeEmail(invalid); err == nil {
			t.Fatalf("NormalizeEmail(%q) accepted an invalid address", invalid)
		}
	}
}
