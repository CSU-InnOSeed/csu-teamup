package domain

import "testing"

func TestNormalizeUsername(t *testing.T) {
	for input, want := range map[string]string{
		"student1":     "student1",
		" Student_22 ": "Student_22",
		"abc":          "abc",
		"A_1":          "A_1",
	} {
		got, err := NormalizeUsername(input)
		if err != nil || got != want {
			t.Fatalf("NormalizeUsername(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, invalid := range []string{"", "ab", "1student", "student-name", "student name", "学生同学", "student@example.com", "abcdefghijklmnopqrstu"} {
		if _, err := NormalizeUsername(invalid); err == nil {
			t.Fatalf("NormalizeUsername(%q) accepted an invalid username", invalid)
		}
	}
}
