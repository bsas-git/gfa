// Package web embute a interface (index.html gerado a partir do app), o adaptador de
// servidor e a tela de login.
package web

import "embed"

//go:embed index.html gfa-shim.js login.html
var FS embed.FS
