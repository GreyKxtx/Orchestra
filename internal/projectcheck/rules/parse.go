package rules

import (
	"context"

	sitter "github.com/smacker/go-tree-sitter"
)

// parse is the one place the checks parse with tree-sitter.
func parse(ctx context.Context, lang *sitter.Language, src []byte) (*sitter.Tree, error) {
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)
	return p.ParseCtx(ctx, nil, src)
}
