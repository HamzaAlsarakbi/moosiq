package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.sarakbi-group.com/hamza/moosiq/internal/client"
)

type listSongsArgs struct {
	Scope string `json:"scope,omitempty" jsonschema:"Scope to list: mine, shared, or all"`
}

type uploadSongArgs struct {
	FilePath  string `json:"file_path,omitempty" jsonschema:"Absolute path to a moosiq song JSON file on disk"`
	SongJSON  string `json:"song_json,omitempty" jsonschema:"Raw moosiq song JSON string (alternative to file_path)"`
	Overwrite bool   `json:"overwrite,omitempty" jsonschema:"Overwrite your own existing song with the same slug"`
}

type shareSongArgs struct {
	Slug  string   `json:"slug" jsonschema:"Song slug to share"`
	Users []string `json:"users" jsonschema:"Usernames to grant access to (empty list makes it private)"`
}

type deleteSongArgs struct {
	Slug string `json:"slug" jsonschema:"Song slug to delete"`
}

func runMCP(ctx context.Context) error {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "moosiq",
		Version: version,
	}, nil)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_songs",
		Description: "List songs in your moosiq library (scope: mine, shared, or all).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args listSongsArgs) (*mcp.CallToolResult, any, error) {
		c, err := loadMCPClient()
		if err != nil {
			return textErr(err), nil, nil
		}
		out, err := c.ListSongs(args.Scope)
		if err != nil {
			return textErr(err), nil, nil
		}
		return textOK(string(out)), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "upload_song",
		Description: "Upload a transcribed moosiq song JSON file to moosiq.hamzaalsarakbi.com.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args uploadSongArgs) (*mcp.CallToolResult, any, error) {
		c, err := loadMCPClient()
		if err != nil {
			return textErr(err), nil, nil
		}
		var raw []byte
		switch {
		case args.FilePath != "":
			raw, err = os.ReadFile(args.FilePath)
			if err != nil {
				return textErr(fmt.Errorf("read %s: %w", args.FilePath, err)), nil, nil
			}
		case args.SongJSON != "":
			raw = []byte(args.SongJSON)
		default:
			return textErr(fmt.Errorf("provide file_path or song_json")), nil, nil
		}
		if !json.Valid(raw) {
			return textErr(fmt.Errorf("song payload is not valid JSON")), nil, nil
		}
		out, err := c.UploadSong(raw, args.Overwrite)
		if err != nil {
			return textErr(err), nil, nil
		}
		return textOK(string(out)), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "share_song",
		Description: "Share one of your songs on moosiq with named usernames.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args shareSongArgs) (*mcp.CallToolResult, any, error) {
		c, err := loadMCPClient()
		if err != nil {
			return textErr(err), nil, nil
		}
		if err := c.ShareSong(args.Slug, args.Users); err != nil {
			return textErr(err), nil, nil
		}
		return textOK("Updated sharing for " + args.Slug), nil, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "delete_song",
		Description: "Delete one of your uploaded songs from moosiq.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, args deleteSongArgs) (*mcp.CallToolResult, any, error) {
		c, err := loadMCPClient()
		if err != nil {
			return textErr(err), nil, nil
		}
		if err := c.DeleteSong(args.Slug); err != nil {
			return textErr(err), nil, nil
		}
		return textOK("Deleted " + args.Slug), nil, nil
	})

	return srv.Run(ctx, &mcp.StdioTransport{})
}

func loadMCPClient() (*client.Client, error) {
	cfg, err := client.LoadConfig()
	if err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		return nil, fmt.Errorf("moosiq CLI is not logged in; run `moosiq login --url %s` first", cfg.URL)
	}
	return client.New(cfg.URL, cfg.Token), nil
}

func textOK(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: s}},
	}
}

func textErr(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}
