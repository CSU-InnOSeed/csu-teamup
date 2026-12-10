package domain

import "testing"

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
