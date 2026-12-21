package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestProfileFailureRollback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eval")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig"))
	t.Setenv("SITI_SHELL", "posix")
	c := &cobra.Command{}
	c.SetContext(context.WithValue(context.Background(), evalKey{}, &evalBuffer{path: path}))
	plan := profilePlan{Name: "office"}
	if err := plan.addGit("on"); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, key := range []string{"already_running", "started", "failed"} {
		plan.Steps = append(plan.Steps, profileStep{Target: key, run: func() (undoStep, error) {
			order = append(order, key)
			if key == "already_running" {
				return nil, nil
			}
			if key == "failed" {
				return nil, errors.New("simulated")
			}
			return func() error { order = append(order, "undo-"+key); return nil }, nil
		}})
	}
	if err := plan.execute(c); err == nil || !strings.Contains(err.Error(), "simulated") {
		t.Fatal(err)
	}
	if plan.Applied || strings.Join(order, ",") != "already_running,started,failed,undo-started" {
		t.Fatal(plan.Applied, order)
	}
	if s, err := profileGitState(); err != nil || s != "off" {
		t.Fatal(s, err)
	}
	setGitConfig(t, "http.proxy", "http://user:secret@127.0.0.1:9910")
	if err := plan.addGit("off"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
}

func TestConfigEdit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	editor := filepath.Join(dir, "editor")
	t.Setenv("VISUAL", editor)
	c := &cobra.Command{}
	c.SetContext(t.Context())
	dst := filepath.Join(dir, ".siti", "profiles", "office.yaml")
	for _, ok := range []bool{true, false} {
		data := "proxy: {terminal: on}"
		if !ok {
			data = "proxy: {key: invalid}"
		}
		if err := os.WriteFile(editor, []byte("#!/bin/sh\necho '"+data+"' >\"$1\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := editConfig(c, []string{"profile", "office"}); (err == nil) != ok {
			t.Fatal(err)
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "proxy: {terminal: on}\n" {
			t.Fatal(string(got), err)
		}
	}
	if err := editConfig(c, []string{"profile", "../escape"}); err == nil {
		t.Fatal("escape")
	}
}
