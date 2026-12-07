package apiaudit

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNamedCompatibilityScopedRootIdentity(t *testing.T) {
	const key = "named_compat.responses_background"
	scoped := filepath.Join("..", "..", "data", "cases", "named-compat")
	for _, name := range []string{"installed", "named-compat"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), name)
			if name == "installed" {
				if err := os.CopyFS(root, os.DirFS(scoped)); err != nil {
					t.Fatal(err)
				}
			} else {
				raw, err := os.ReadFile(filepath.Join(scoped, "normal", "case.json"))
				if err != nil {
					t.Fatal(err)
				}
				raw = bytes.Replace(raw, []byte("2404b1c9-1c51-5c15-92fd-7201439422df"), []byte("ca430f89-d307-402e-ac0e-2c7e3a035319"), 1)
				if err := os.MkdirAll(filepath.Join(root, "normal"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "normal", "case.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(root)
			for _, spelling := range []string{root, "."} {
				cases, err := LoadSuiteForCases(spelling, "openai-chat", []string{key})
				if err != nil {
					t.Fatal(err)
				}
				_, err = SelectCases(cases, []string{key}, false)
				if name == "named-compat" {
					if err == nil || !strings.Contains(err.Error(), "unknown case "+key) {
						t.Errorf("user root %s: expected unknown case, got %v", spelling, err)
					}
				} else if err != nil {
					t.Errorf("published root %s: %v", spelling, err)
				}
			}
		})
	}
}

func TestNamedCompatibilityRootsResolveExplicitPublishedProtocols(t *testing.T) {
	all := filepath.Join("..", "..", "data", "cases")
	scoped := filepath.Join(all, "named-compat")
	const key = "named_compat.responses_background"
	for _, root := range []string{all, scoped} {
		for _, proto := range []string{"openai-chat", "openai-responses"} {
			t.Run(filepath.Base(root)+"/"+proto, func(t *testing.T) {
				cases, err := LoadSuiteForCases(root, proto, []string{key})
				if err != nil {
					t.Fatal(err)
				}
				selected, err := SelectCases(cases, []string{key}, false)
				if err != nil || len(selected) != 1 {
					t.Fatalf("published key: %v (%d selected)", err, len(selected))
				}
				c := selected[0]
				if c.ID != key || c.Protocol != proto || len(c.Spec.Assertions) == 0 {
					t.Fatalf("lost published %s semantics", proto)
				}
			})
		}
	}
	cases, err := LoadSuite(scoped, "openai-chat")
	if err != nil {
		t.Fatal(err)
	}
	selected, err := SelectCases(cases, nil, true)
	if err != nil || len(selected) != 58 {
		t.Fatalf("current scope: %d selected, %v", len(selected), err)
	}
	for _, c := range selected {
		if c.ID == key {
			t.Fatal("--all-cases included a retired key")
		}
	}
}
