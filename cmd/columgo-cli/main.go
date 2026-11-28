// SPDX-License-Identifier: MIT

// Command columgo-cli runs ColumGo without a window: it prints information,
// generates documents and will host the import/export commands.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/demo"
	"github.com/nasp2000/columgo/internal/doc"
)

// Version is replaced by the build with -ldflags.
var Version = "0.1.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("ColumGo %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
	case "info":
		fmt.Printf("ColumGo %s\n", Version)
		fmt.Printf("go      %s\n", runtime.Version())
		fmt.Printf("os/arch %s/%s\n", runtime.GOOS, runtime.GOARCH)
	case "pdf":
		if err := pdfCommand(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "erro:", err)
			os.Exit(1)
		}
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `ColumGo - gestão de pombos-correio

Uso:
  columgo-cli version
  columgo-cli info
  columgo-cli pdf --out pedigree.pdf [--generations 4]

O PDF gerado é A4 e imprime-se sem ajustes.
`)
}

func pdfCommand(args []string) error {
	fs := flag.NewFlagSet("pdf", flag.ExitOnError)
	out := fs.String("out", "pedigree.pdf", "ficheiro PDF de saída")
	generations := fs.Int("generations", 4, "gerações do pedigree (3 a 6)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *generations < 3 || *generations > 6 {
		return fmt.Errorf("gerações fora do intervalo 3..6")
	}

	raw, err := assets.Template("pedigree-4.json")
	if err != nil {
		return err
	}
	style, err := doc.LoadStyle(raw)
	if err != nil {
		return err
	}
	style.Generations = *generations

	d := doc.Pedigree(doc.PedigreeInput{
		Title:        "PEDIGREE",
		Loft:         demo.Contacts()[0],
		Contacts:     demo.Contacts(),
		Tree:         demo.Tree(),
		Style:        style,
		Generated:    time.Now(),
		COI:          0.0625,
		Completeness: 0.75,
	})
	pdf, err := doc.RenderPDF(d)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(*out); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(*out, pdf, 0o644); err != nil {
		return err
	}
	fmt.Printf("PDF A4 escrito em %s (%d bytes)\n", *out, len(pdf))
	return nil
}
