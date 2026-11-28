package main

import (
	"errors"
	"testing"
	"unicode/utf16"
)

func typeKeys(t *testing.T, keys string) string {
	t.Helper()
	var ed lineEditor
	for _, u := range utf16.Encode([]rune(keys)) {
		done, err := ed.feed(u)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return string(ed.bytes())
		}
	}
	t.Fatal("sem Enter")
	return ""
}

func TestLineEditorBackspaceRemovesWholeLetter(t *testing.T) {
	cases := map[string]string{
		"senha123forte\r":      "senha123forte",
		"senhax\b123forte\r":   "senha123forte",
		"senhaç\b123forte\r":   "senha123forte", // o bug do x/term deixava meio "ç" aqui
		"ação\b\b\bçúcar\r":    "açúcar",
		"🔒chave\b\b\b\b\b\b\r": "",
		"a🔒\bb\r":              "ab",
		"\b\b\babc\r":          "abc", // Backspace com o campo vazio
		"pa\x7fx\r":            "px",  // Ctrl+Backspace também apaga uma letra
		"linha\n\r":            "linha",
	}
	for keys, want := range cases {
		if got := typeKeys(t, keys); got != want {
			t.Errorf("%q: got %q, want %q", keys, got, want)
		}
	}
}

func TestLineEditorCtrlC(t *testing.T) {
	var ed lineEditor
	ed.feed('a')
	if _, err := ed.feed(0x03); !errors.Is(err, errInterrupted) {
		t.Fatal("Ctrl+C deveria cancelar")
	}
}
