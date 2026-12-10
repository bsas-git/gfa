//go:build desktop

// Comando gfa-desktop: o GFA como aplicativo de desktop (Wails + WebView2/WebKit),
// com o banco SQLite em um arquivo local. Sem servidor de rede e sem login.
//
// Compilar (Windows, a partir de qualquer SO):
//
//	GOOS=windows CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui -s -w" -o GFA.exe ./cmd/gfa-desktop
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"gfa/internal/server"
	"gfa/internal/store"
	"gfa/web"
)

func dbFile() string {
	if p := os.Getenv("GFA_DB"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	dir = filepath.Join(dir, "GFA")
	os.MkdirAll(dir, 0o700)
	return filepath.Join(dir, "gfa.db")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "GFA:", err)
	os.Exit(1)
}

func main() {
	path := dbFile()
	st, err := store.Open(path)
	if err != nil {
		fatal(err)
	}
	defer st.Close()

	local, err := st.EnsureLocalUser() // dono = administrador; sem tela de login
	if err != nil {
		fatal(err)
	}

	var ctx context.Context
	srv := server.New(st, web.FS, false)
	srv.Desktop(local, path, func(name string, data []byte) (string, error) {
		dest, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{Title: "Salvar arquivo", DefaultFilename: name})
		if err != nil || dest == "" {
			return "", err
		}
		return dest, os.WriteFile(dest, data, 0o600)
	})

	err = wails.Run(&options.App{
		Title:     "GFA · Arrecadação e Faturamento",
		Width:     1360,
		Height:    860,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Handler: srv.Handler(), // tudo (página e /api/*) é atendido em processo, sem porta de rede
		},
		OnStartup: func(c context.Context) { ctx = c },
		Windows:   &windows.Options{WebviewUserDataPath: filepath.Join(filepath.Dir(path), "webview")},
	})
	if err != nil {
		fatal(err)
	}
}
