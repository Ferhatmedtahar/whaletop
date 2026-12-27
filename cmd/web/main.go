//go:build js && wasm

// Command web runs the demo inside a web page, for the project website.
package main

import (
	"context"
	"encoding/binary"
	"syscall/js"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/whaletop/internal/app"
	"github.com/Ferhatmedtahar/whaletop/internal/docker"
)

var (
	demo = docker.NewDemo()
	m    = app.New(context.Background(), demo, app.Options{Demo: true})
	msgs = make(chan tea.Msg, 512)
	buf  []byte
)

func run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				run(c)
			}
			return
		}
		if msg != nil {
			msgs <- msg
		}
	}()
}

func update(msg tea.Msg) {
	_, cmd := m.Update(msg)
	run(cmd)
}

func keyMsg(name string) tea.KeyPressMsg {
	special := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab,
		"delete": tea.KeyDelete, "backspace": tea.KeyBackspace, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	}
	if name == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if r, ok := special[name]; ok {
		return tea.KeyPressMsg{Code: r}
	}
	r := []rune(name)
	return tea.KeyPressMsg{Code: r[0], Text: name}
}

func frame() any {
	for done := false; !done; {
		select {
		case msg := <-msgs:
			update(msg)
		default:
			done = true
		}
	}
	g := m.Render()
	n := len(g.Cells) * 16
	if cap(buf) < n {
		buf = make([]byte, n)
	}
	buf = buf[:n]
	for i, c := range g.Cells {
		o := i * 16
		bold := uint32(0)
		if c.Bold {
			bold = 1
		}
		binary.LittleEndian.PutUint32(buf[o:], uint32(c.Ch))
		binary.LittleEndian.PutUint32(buf[o+4:], uint32(c.Fg))
		binary.LittleEndian.PutUint32(buf[o+8:], uint32(c.Bg))
		binary.LittleEndian.PutUint32(buf[o+12:], bold)
	}
	out := js.Global().Get("Uint8Array").New(n)
	js.CopyBytesToJS(out, buf)
	return map[string]any{"w": g.W, "h": g.H, "cells": out}
}

func main() {
	run(m.Init())
	fn := func(f func(a []js.Value)) js.Func {
		return js.FuncOf(func(_ js.Value, a []js.Value) any { f(a); return nil })
	}
	js.Global().Set("whaletop", js.ValueOf(map[string]any{
		"size":  fn(func(a []js.Value) { update(tea.WindowSizeMsg{Width: a[0].Int(), Height: a[1].Int()}) }),
		"key":   fn(func(a []js.Value) { update(keyMsg(a[0].String())) }),
		"move":  fn(func(a []js.Value) { update(tea.MouseMotionMsg{X: a[0].Int(), Y: a[1].Int()}) }),
		"click": fn(func(a []js.Value) { update(tea.MouseClickMsg{X: a[0].Int(), Y: a[1].Int(), Button: tea.MouseLeft}) }),
		"crash": fn(func([]js.Value) { go demo.CrashAny() }),
		"frame": js.FuncOf(func(js.Value, []js.Value) any { return frame() }),
	}))
	js.Global().Call("whaletopReady")
	select {}
}
