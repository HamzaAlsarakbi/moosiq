package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"git.sarakbi-group.com/hamza/moosiq/internal/client"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "version":
		fmt.Printf("moosiq %s (%s)\n", version, commit)
	case "login":
		runLogin(args)
	case "ls":
		runList(args)
	case "upload":
		runUpload(args)
	case "share":
		runShare(args)
	case "rm":
		runRemove(args)
	case "mcp":
		if err := runMCP(context.Background()); err != nil {
			log.Fatalf("mcp: %v", err)
		}
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `moosiq CLI and MCP server

Usage:
  moosiq login [--url https://moosiq.hamzaalsarakbi.com] [--device NAME]
  moosiq ls [--scope mine|shared|all]
  moosiq upload <song.json> [--overwrite]
  moosiq share <slug> <user1,user2>
  moosiq rm <slug>
  moosiq mcp
  moosiq version
`)
}

func mustClient() *client.Client {
	cfg, err := client.LoadConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.Token == "" {
		log.Fatal("not authenticated; run `moosiq login` first")
	}
	return client.New(cfg.URL, cfg.Token)
}

func runLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	serverURL := fs.String("url", "https://moosiq.hamzaalsarakbi.com", "moosiq server URL")
	host, _ := os.Hostname()
	dev := fs.String("device", host+" · moosiq cli", "device label")
	_ = fs.Parse(args)

	c := client.New(*serverURL, "")
	code, poll, verifyURL, err := c.StartLogin(*dev)
	if err != nil {
		log.Fatalf("start login: %v", err)
	}
	fmt.Printf("Approve this device in your browser:\n  URL:  %s\n  Code: %s\nWaiting for approval...\n", verifyURL, code)
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		st, tok, err := c.PollLogin(poll)
		if err != nil {
			log.Fatalf("login failed: %v", err)
		}
		if st == "ok" && tok != "" {
			if err := client.SaveConfig(client.Config{URL: strings.TrimRight(*serverURL, "/"), Token: tok}); err != nil {
				log.Fatalf("save config: %v", err)
			}
			fmt.Println("Signed in successfully.")
			return
		}
	}
	log.Fatal("login timed out")
}

func runList(args []string) {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	scope := fs.String("scope", "mine", "mine|shared|all")
	_ = fs.Parse(args)
	out, err := mustClient().ListSongs(*scope)
	if err != nil {
		log.Fatalf("ls: %v", err)
	}
	var songs []struct {
		Slug   string  `json:"slug"`
		Title  string  `json:"title"`
		Folder string  `json:"folder"`
		BPM    float64 `json:"bpm"`
		Bars   int     `json:"bars"`
		Owner  string  `json:"owner"`
	}
	if err := json.Unmarshal(out, &songs); err != nil {
		fmt.Println(string(out))
		return
	}
	for _, s := range songs {
		fmt.Printf("%-24s  %-34s  %-14s  %3.0f BPM  %3d bars  (%s)\n", s.Slug, s.Title, s.Folder, s.BPM, s.Bars, s.Owner)
	}
}

func runUpload(args []string) {
	fs := flag.NewFlagSet("upload", flag.ExitOnError)
	overwrite := fs.Bool("overwrite", false, "overwrite existing song")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		log.Fatal("usage: moosiq upload <song.json> [--overwrite]")
	}
	raw, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		log.Fatalf("read file: %v", err)
	}
	out, err := mustClient().UploadSong(raw, *overwrite)
	if err != nil {
		log.Fatalf("upload: %v", err)
	}
	fmt.Println(string(out))
}

func runShare(args []string) {
	if len(args) < 1 {
		log.Fatal("usage: moosiq share <slug> [user1,user2]")
	}
	var users []string
	if len(args) >= 2 && strings.TrimSpace(args[1]) != "" {
		for _, u := range strings.Split(args[1], ",") {
			if s := strings.TrimSpace(u); s != "" {
				users = append(users, s)
			}
		}
	}
	if err := mustClient().ShareSong(args[0], users); err != nil {
		log.Fatalf("share: %v", err)
	}
	fmt.Println("Updated sharing.")
}

func runRemove(args []string) {
	if len(args) != 1 {
		log.Fatal("usage: moosiq rm <slug>")
	}
	if err := mustClient().DeleteSong(args[0]); err != nil {
		log.Fatalf("rm: %v", err)
	}
	fmt.Println("Removed.")
}
