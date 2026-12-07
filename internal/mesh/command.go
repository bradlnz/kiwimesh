package mesh

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Authentication uses the terminal; callers must suspend any full-screen UI.
func authorize() error {
	if os.Geteuid() == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sudo", "-v")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("administrator authorization failed (sudo is required for tunnel controls): %w", err)
	}
	return nil
}

func privilegedCommand(input, name string, args ...string) (string, error) {
	if os.Geteuid() != 0 {
		// Never prompt midway through setup or rollback; authorize before starting.
		args = append([]string{"-n", "--", name}, args...)
		name = "sudo"
	}
	return command(input, name, args...)
}

// Commands only configure the tunnel; packet processing stays in the kernel.
func command(input, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "WG_HIDE_KEYS=always", "WG_COLOR_MODE=never")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		// A tool may echo rejected configuration containing a private key.
		if input == "" && stderr.Len() > 0 {
			return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(output), nil
}
