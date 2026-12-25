package ckg

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

// What is not code, or nowhere, is told by where the settings lead.
func TestImportLinks_SayWhatANameStandsFor(t *testing.T) {
	root := tree(t, map[string]string{
		"tsconfig.base.json":    `{"compilerOptions": {"baseUrl": "src"}}`,
		"tsconfig.json":         "{\n  // \"baseUrl\": \"old\",\n  \"extends\": \"./tsconfig.base.json\", \"compilerOptions\": {\"paths\": {\"@/*\": [\"./*\"]}}\n}",
		"tsconfig.test.json":    `{"compilerOptions": {"paths": {"@/*": ["./test/*"]}}}`,
		"a.ts":                  "import x from '@/x.vue'\nimport y from 'y/z.vue?raw'\nimport z from './gone'\nimport b from '@/b'\n",
		"src/b.ts":              "export {}",
		"app/tsconfig.json":     `{"references": [{"path": "./tsconfig.app.json"}, {"path": "../out"}]}`,
		"app/tsconfig.app.json": `{"compilerOptions": {"paths": {"~/*": ["./src/*", "../../far/*"]}}}`,
		"app/a.ts":              "import x from '~/x'\nimport r from 'react'\n",
	})
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	o := NewOrchestrator(store, root)
	if err := o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	links, err := o.ImportLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"@/x.vue": {"src/x.vue", "src/@/x.vue"}, "y/z.vue?raw": {"src/y/z.vue"}, "~/x": {"app/src/x"}}
	for _, l := range links {
		if !slices.Equal(l.Meant, want[l.Raw]) {
			t.Errorf("%s: %q, want %q", l.Raw, l.Meant, want[l.Raw])
		}
	}
	if len(links) != 6 {
		t.Errorf("%d links", len(links))
	}
}
