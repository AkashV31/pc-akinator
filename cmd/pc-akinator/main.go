// PC Akinator shows what AI and development projects have downloaded, which
// project each download belongs to, and removes what is no longer needed.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AkashV31/pc-akinator/internal/model"
	"github.com/AkashV31/pc-akinator/internal/scanner"
	"github.com/AkashV31/pc-akinator/internal/server"
	"github.com/AkashV31/pc-akinator/internal/storage"
	"github.com/AkashV31/pc-akinator/internal/system"
	"github.com/AkashV31/pc-akinator/internal/watch"
	"github.com/AkashV31/pc-akinator/internal/window"
)

var version = "2.10.0"

func main() {
	system.Harden()
	watch.Version = version
	runtime.GOMAXPROCS(max(1, runtime.NumCPU()*3/4)) // leave some of the processor for the window during a scan
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println("PC Akinator", version)
			return
		case "--scan": // text mode, for a Linux server without a screen
			if !system.AllowedToRun() {
				os.Exit(1)
			}
			cli(os.Args[2:])
			return
		case "--watch": // the icon next to the clock, started by the app or at sign-in
			if system.AllowedToWatch() {
				watch.Run()
			}
			return
		case "--help", "-h":
			fmt.Println("pc-akinator                          open the window\npc-akinator --scan [--json] [folder]  print a report instead")
			return
		}
	}
	if !system.AllowedToRun() {
		os.Exit(1)
	}
	if !system.OnlyOne() {
		return
	}
	store := storage.Open()
	srv, url, err := server.Start(store)
	if err != nil {
		fmt.Fprintln(os.Stderr, "PC Akinator could not start:", err)
		os.Exit(1)
	}
	go watch.Ensure()
	window.Show(srv, url)
}

func cli(args []string) {
	asJSON := false
	var roots []string
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		} else if strings.HasPrefix(a, "-") {
			fmt.Fprintln(os.Stderr, "Unknown option:", a)
			os.Exit(2)
		} else if p, err := filepath.Abs(a); err != nil || !system.IsDir(p) {
			fmt.Fprintln(os.Stderr, "This is not a folder on this computer:", a)
			os.Exit(2)
		} else {
			roots = append(roots, p)
		}
	}
	if len(roots) == 0 {
		roots = []string{system.HomeDir()}
	}
	res := scanner.Full(scanner.New(func(scanner.Progress) {}), roots)
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		enc.Encode(res)
		return
	}
	var sum int64
	for _, it := range res.Items {
		sum += it.Size
		where := it.ProjectName
		if where == "" {
			where = "shared"
		}
		fmt.Printf("%10s  %-18s %-22s %s\n", model.Bytes(it.Size), it.App, where, it.Path)
	}
	fmt.Printf("%10s  total\n", model.Bytes(sum))
}
