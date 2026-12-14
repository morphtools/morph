module github.com/morphtools/morph/apps/web

go 1.27

require github.com/morphtools/morph v0.0.0

replace github.com/morphtools/morph => ../..

tool github.com/morphtools/morph/cmd/morph
