// Comando gfa: servidor web do GFA (Go + SQLite) e utilitários de administração.
//
//	gfa [-db gfa.db] serve [-addr :8080] [-secure-cookie]
//	gfa [-db gfa.db] user add|passwd|disable|enable|list ...
//	gfa [-db gfa.db] import [-replace] arquivo.json
//	gfa [-db gfa.db] export [arquivo.json]
package main

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"gfa/internal/server"
	"gfa/internal/store"
	"gfa/web"
)

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `uso:
  gfa [-db gfa.db] serve [-addr :8080] [-secure-cookie]
  gfa [-db gfa.db] user add -login L [-name N] [-id ID] [-owner] [-password P]
  gfa [-db gfa.db] user passwd -login L [-password P]
  gfa [-db gfa.db] user disable|enable -login L
  gfa [-db gfa.db] user list
  gfa [-db gfa.db] import [-replace] arquivo.json   (formato do "Exportar JSON" da versão local ou do servidor)
  gfa [-db gfa.db] export [arquivo.json]
`)
	os.Exit(2)
}

func main() {
	dbPath := flag.String("db", envOr("GFA_DB", "gfa.db"), "arquivo SQLite")
	flag.Usage = usage
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		args = []string{"serve"}
	}
	st, err := store.Open(*dbPath)
	die(err)
	defer st.Close()
	switch args[0] {
	case "serve":
		serve(st, args[1:])
	case "user":
		userCmd(st, args[1:])
	case "import":
		importCmd(st, args[1:])
	case "export":
		exportCmd(st, args[1:])
	default:
		usage()
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func randPass() string {
	const al = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 14)
	rand.Read(b)
	for i := range b {
		b[i] = al[int(b[i])%len(al)]
	}
	return string(b)
}

func serve(st *store.Store, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("GFA_ADDR", ":8080"), "endereço de escuta")
	secure := fs.Bool("secure-cookie", os.Getenv("GFA_SECURE_COOKIE") == "1", "marcar cookie como Secure (use atrás de HTTPS)")
	sim := fs.Bool("simular-desktop", false, "modo desktop sem login, só em 127.0.0.1 (para testar o app desktop no navegador)")
	fs.Parse(args)

	if *sim {
		u, err := st.EnsureLocalUser()
		die(err)
		h := server.New(st, web.FS, false)
		h.Desktop(u, "(arquivo do banco)", func(name string, data []byte) (string, error) {
			return "", os.WriteFile(filepath.Join(os.TempDir(), name), data, 0o600)
		})
		log.Print("simulação do modo desktop em http://127.0.0.1:8080 (sem login)")
		die(http.ListenAndServe("127.0.0.1:8080", h.Handler()))
		return
	}

	if n, err := st.CountUsers(); err == nil && n == 0 {
		pw := os.Getenv("GFA_ADMIN_PASSWORD")
		gen := pw == ""
		if gen {
			pw = randPass()
		}
		die(st.AddUser("admin", "admin", "Administrador", pw, true))
		if gen {
			log.Printf("primeiro acesso: usuário 'admin', senha gerada: %s  (troque com: gfa user passwd -login admin)", pw)
		} else {
			log.Print("usuário 'admin' criado com a senha de GFA_ADMIN_PASSWORD")
		}
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(st, web.FS, *secure).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGINT, syscall.SIGTERM)
		<-c
		srv.Close()
	}()
	log.Printf("GFA ouvindo em %s", *addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		die(err)
	}
}

func userCmd(st *store.Store, args []string) {
	if len(args) == 0 {
		usage()
	}
	fs := flag.NewFlagSet("user", flag.ExitOnError)
	login := fs.String("login", "", "login")
	name := fs.String("name", "", "nome de exibição")
	id := fs.String("id", "", "id interno (padrão: login em minúsculas)")
	owner := fs.Bool("owner", false, "dono do sistema (sempre administrador)")
	pw := fs.String("password", "", "senha (se vazio, é gerada)")
	fs.Parse(args[1:])
	switch args[0] {
	case "add":
		p := *pw
		gen := p == ""
		if gen {
			p = randPass()
		}
		die(st.AddUser(*id, *login, *name, p, *owner))
		fmt.Printf("usuário %q criado.", *login)
		if gen {
			fmt.Printf(" Senha: %s", p)
		}
		fmt.Println("\nAtribua o perfil em Configurações → Usuários e perfis.")
	case "passwd":
		p := *pw
		gen := p == ""
		if gen {
			p = randPass()
		}
		die(st.SetPassword(*login, p))
		if gen {
			fmt.Println("nova senha:", p)
		} else {
			fmt.Println("senha alterada")
		}
	case "disable", "enable":
		die(st.SetActive(*login, args[0] == "enable"))
		fmt.Println("ok")
	case "list":
		us, err := st.Users()
		die(err)
		for _, u := range us {
			fmt.Printf("%-20s %-24s id=%s owner=%v\n", u.Login, u.Name, u.ID, u.Owner)
		}
	default:
		usage()
	}
}

type dump struct {
	Dados map[string]json.RawMessage `json:"dados"`
}

func importCmd(st *store.Store, args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	rep := fs.Bool("replace", false, "apagar todos os documentos antes de importar")
	fs.Parse(args)
	if fs.NArg() != 1 {
		usage()
	}
	b, err := os.ReadFile(fs.Arg(0))
	die(err)
	var d dump
	die(json.Unmarshal(b, &d))
	if len(d.Dados) == 0 {
		die(fmt.Errorf("arquivo sem o bloco \"dados\""))
	}
	n, err := st.Import(d.Dados, *rep)
	die(err)
	fmt.Printf("%d documento(s) importado(s)\n", n)
}

func exportCmd(st *store.Store, args []string) {
	all, err := st.All()
	die(err)
	var w io.Writer = os.Stdout
	if len(args) > 0 {
		f, err := os.Create(args[0])
		die(err)
		defer f.Close()
		w = f
	}
	e := json.NewEncoder(w)
	e.SetIndent("", " ")
	die(e.Encode(map[string]any{"gfa": "go-sqlite", "versao": 1, "exportadoEm": time.Now().Format(time.RFC3339), "dados": all}))
}
