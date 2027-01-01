package parser

import (
	"strings"
	"testing"
)

func TestParseNativeDeclarations(t *testing.T) {
	source := "native to new_uuid returns text\n" +
		"native to is_uuid value text returns yes-no\n" +
		"native to normalize_uuid value text returns text can fail\n" +
		"native to scores_for names list of text, weights map of text to number returns map of text to number\n" +
		"native to User.describe returns text\n" +
		"say new_uuid\n"
	program := parseOK(t, source)
	decl, ok := program.Statements[0].(*TaskDecl)
	if !ok || !decl.Native || decl.Name != "new_uuid" || len(decl.Body) != 0 ||
		decl.ReturnType == nil || decl.ReturnType.Name != "text" {
		t.Fatalf("new_uuid decl = %#v", program.Statements[0])
	}
	isUUID := program.Statements[1].(*TaskDecl)
	if isUUID.Inputs[0].Type == nil || isUUID.Inputs[0].Type.Name != "text" ||
		isUUID.ReturnType == nil || isUUID.ReturnType.Name != "bool" {
		t.Fatalf("is_uuid decl = %#v", isUUID)
	}
	normalize := program.Statements[2].(*TaskDecl)
	if !normalize.NativeCanFail {
		t.Fatalf("normalize_uuid should be can fail: %#v", normalize)
	}
	scores := program.Statements[3].(*TaskDecl)
	if scores.Inputs[1].Type == nil || scores.Inputs[1].Type.String() != "map of text to number" ||
		scores.ReturnType == nil || scores.ReturnType.String() != "map of text to number" {
		t.Fatalf("scores_for decl = %#v", scores)
	}
	method := program.Statements[4].(*TaskDecl)
	if !method.Native || method.Group != "User" || method.Name != "describe" {
		t.Fatalf("method decl = %#v", method)
	}
	// The no-input native call parses as a call, not a variable.
	say := program.Statements[5].(*SayStatement)
	if call, ok := say.Value.(*Call); !ok || call.Name != "new_uuid" {
		t.Fatalf("say value = %#v, want call to new_uuid", say.Value)
	}
}

func TestParseNativeBodyRefused(t *testing.T) {
	_, err := Parse("api.trx", "native to new_uuid returns text\n    give \"x\"\n")
	if err == nil || !strings.Contains(err.Error(), "no Tricks body") {
		t.Fatalf("err = %v, want native body refusal", err)
	}
}
