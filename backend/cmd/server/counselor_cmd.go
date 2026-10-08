package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/database"
)

// createCounselorCmd is `server create-counselor <email> <name>` with the password on stdin
// (never an argument or environment variable, so it cannot leak through `ps` or the compose file).
// The spec has no public signup (§7-1.3); this is how the single counselor account is created.
func createCounselorCmd(args []string) int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error("load config", slog.String("error", err.Error()))
		return 1
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect", slog.String("error", err.Error()))
		return 1
	}
	defer pool.Close()
	svc, err := auth.New(pool, auth.Options{})
	if err != nil {
		logger.Error("auth service", slog.String("error", err.Error()))
		return 1
	}
	if err := runCreateCounselor(ctx, svc, args, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func runCreateCounselor(ctx context.Context, svc *auth.Service, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: server create-counselor <email> <name>   (password on stdin)")
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return errors.New("read the password from stdin")
	}
	password := strings.TrimRight(line, "\r\n")
	c, err := svc.CreateCounselor(ctx, args[0], args[1], password)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "created counselor id=%d email=%s\n", c.ID, c.Email)
	return nil
}
