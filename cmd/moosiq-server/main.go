package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"git.sarakbi-group.com/hamza/moosiq/internal/server"
	"git.sarakbi-group.com/hamza/moosiq/internal/store"
	"git.sarakbi-group.com/hamza/moosiq/internal/webui"
)

var (
	buildNumber = "dev"
	buildCommit = "unknown"
)

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func main() {
	cmd := "serve"
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		cmd = os.Args[1]
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	}

	listen := envOr("MOOSIQ_LISTEN", ":8080")
	publicURL := strings.TrimRight(envOr("MOOSIQ_PUBLIC_URL", "http://localhost:8080"), "/")
	dataDir := envOr("MOOSIQ_DATA_DIR", "./.data")
	clientIPHeader := envOr("MOOSIQ_CLIENT_IP_HEADER", "")
	demoMode := strings.EqualFold(envOr("MOOSIQ_DEMO_MODE", "false"), "true") || envOr("MOOSIQ_DEMO_MODE", "") == "1"

	if cmd == "healthcheck" {
		target := listen
		if strings.HasPrefix(target, ":") {
			target = "127.0.0.1" + target
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + target + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	switch cmd {
	case "bootstrap":
		hasOp, err := st.HasOperator()
		if err != nil {
			log.Fatalf("check operator: %v", err)
		}
		if hasOp {
			log.Fatal("an operator already exists; use invite or reset instead")
		}
		code, inv, err := st.CreateInvite("Operator", "system", true, 24*time.Hour)
		if err != nil {
			log.Fatalf("create bootstrap invite: %v", err)
		}
		fmt.Printf("Operator invite (valid until %s):\n%s/#/invite/%s\n", inv.ExpiresAt.Format(time.RFC3339), publicURL, code)

	case "invite":
		fs := flag.NewFlagSet("invite", flag.ExitOnError)
		forName := fs.String("for", "Guest", "recipient name")
		_ = fs.Parse(os.Args[1:])
		code, inv, err := st.CreateInvite(*forName, "operator", false, store.InviteTTL)
		if err != nil {
			log.Fatalf("create invite: %v", err)
		}
		fmt.Printf("Invite for %s (valid until %s):\n%s/#/invite/%s\n", inv.ForName, inv.ExpiresAt.Format(time.RFC3339), publicURL, code)

	case "reset":
		fs := flag.NewFlagSet("reset", flag.ExitOnError)
		userName := fs.String("user", "", "username")
		_ = fs.Parse(os.Args[1:])
		u, err := st.GetUserByUsername(*userName)
		if err != nil {
			log.Fatalf("find user %q: %v", *userName, err)
		}
		code, exp, err := st.CreateReset(u.ID)
		if err != nil {
			log.Fatalf("create reset: %v", err)
		}
		fmt.Printf("Passkey reset for %s (valid until %s):\n%s/#/reset/%s\n", u.Username, exp.Format(time.RFC3339), publicURL, code)

	case "token":
		fs := flag.NewFlagSet("token", flag.ExitOnError)
		userName := fs.String("user", "", "username")
		devName := fs.String("device", "moosiq-cli", "device label")
		_ = fs.Parse(os.Args[1:])
		u, err := st.GetUserByUsername(*userName)
		if err != nil {
			log.Fatalf("find user %q: %v", *userName, err)
		}
		tok, _, err := st.CreateDeviceToken(u.ID, *devName)
		if err != nil {
			log.Fatalf("create token: %v", err)
		}
		fmt.Println(tok)

	case "delete-user":
		fs := flag.NewFlagSet("delete-user", flag.ExitOnError)
		userName := fs.String("user", "", "username")
		transferTo := fs.String("transfer-to", "", "username to receive uploaded songs")
		_ = fs.Parse(os.Args[1:])
		if strings.TrimSpace(*userName) == "" {
			log.Fatal("delete-user requires --user <username>")
		}
		var transferID int64
		if dst := strings.TrimSpace(*transferTo); dst != "" {
			u, err := st.GetUserByUsername(dst)
			if err != nil {
				log.Fatalf("find transfer target %q: %v", dst, err)
			}
			transferID = u.ID
		}
		res, err := st.DeleteUser(*userName, store.DeleteUserOptions{
			TransferSongsToUserID: transferID,
			RevokeOpenInvites:     true,
		})
		if err != nil {
			log.Fatalf("delete user %q: %v", *userName, err)
		}
		fmt.Printf("Deleted user %s (songs deleted: %d, songs transferred: %d, blobs removed: %d, invites revoked: %d)\n",
			res.Username, res.SongsDeleted, res.SongsTransferred, res.BlobsRemoved, res.InvitesRevoked)

	case "serve":
		dist, err := webui.Dist()
		if err != nil {
			log.Fatalf("load webui dist: %v", err)
		}
		srv, err := server.New(st, server.Config{
			PublicURL:      publicURL,
			ClientIPHeader: clientIPHeader,
			BuildNumber:    buildNumber,
			BuildCommit:    buildCommit,
			DemoMode:       demoMode,
			WebDist:        dist,
		})
		if err != nil {
			log.Fatalf("init server: %v", err)
		}
		httpSrv := &http.Server{
			Addr:              listen,
			Handler:           srv,
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		go func() {
			log.Printf("moosiq-server listening on %s (public=%s demo=%v build=%s)", listen, publicURL, demoMode, buildNumber)
			if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("listen: %v", err)
			}
		}()
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)

	default:
		log.Fatalf("unknown command %q (expected serve, bootstrap, invite, reset, token, delete-user, healthcheck)", cmd)
	}
}
