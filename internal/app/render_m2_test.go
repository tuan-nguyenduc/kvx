package app

import (
	"os"
	"testing"
)

func TestRenderHistory(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1")
	}
	d := openHistory(t)
	t.Log("\n" + d.m.View().Content)
}

func TestRenderConfirm(t *testing.T) {
	if os.Getenv("KVX_SHOW") == "" {
		t.Skip("set KVX_SHOW=1")
	}
	d, _ := writable(t)
	d.key("e")
	d.typeText("hunter2")
	d.key("enter")
	t.Log("\n" + d.m.View().Content)
}
