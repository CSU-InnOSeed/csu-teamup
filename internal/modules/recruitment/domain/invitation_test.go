package domain

import "testing"

func TestCardFields(t *testing.T) {
	var empty CardFields
	if empty.Validate(false) != nil || empty.Validate(true) == nil {
		t.Fatal("empty card is private draft only")
	}
	for _, v := range []CardFields{
		{Categories: []string{"SPORT"}, Project: "球赛", Hours: 169},
		{Categories: []string{"SPORT"}, Role: " 守门员 ", Skills: []string{"abc@example.net"}},
		{Categories: []string{"SPORT"}, Role: " 守门员 ", Intro: "微信 abc123"},
		{Categories: []string{"SPORT"}, Role: " 守门员 ", Goal: "联系 13900000000"},
		{Categories: []string{"SPORT"}, Role: "   "},
	} {
		if v.Validate(true) == nil {
			t.Fatalf("invalid card accepted: %+v", v)
		}
	}
	ok := CardFields{Categories: []string{"SPORT"}, Role: " 守门员 ", Skills: []string{" 扑救 "}, Hours: 5}
	if err := ok.Validate(true); err != nil || ok.Role != "守门员" || ok.Skills[0] != "扑救" {
		t.Fatal("valid fields should be trimmed", err)
	}
}
