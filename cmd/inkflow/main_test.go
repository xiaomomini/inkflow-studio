package main

import (
	"io"
	"os"
	"testing"

	"github.com/xiaomomini/inkflow-studio/internal/write"
)

func TestPrintWriteResults(t *testing.T) {
	old := os.Stdout
	defer func() { os.Stdout = old }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	printWriteResults([]write.Result{
		{Seq: 1, Title: "怪客", WordCount: 2100},
		{Seq: 2, Title: "敲门声", WordCount: 2200},
	})
	w.Close()
	os.Stdout = old

	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	want := "1 怪客 2100\n2 敲门声 2200\n总字数：4300\n"
	if string(got) != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
