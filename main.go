// KiwiMesh manages directly connected WireGuard peers on Linux.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"kiwimesh/internal/mesh"
	"kiwimesh/internal/tui"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kiwimesh:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	const usage = "usage: kiwimesh [tui [CONFIG.json]] | keygen FILE | up CONFIG.json | down INTERFACE | status INTERFACE"
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if runtime.GOOS != "linux" {
		return errors.New("this version requires Linux")
	}
	if len(args) == 0 {
		return tui.Run("node.json")
	}
	if args[0] == "tui" && len(args) <= 2 {
		path := "node.json"
		if len(args) == 2 {
			path = args[1]
		}
		return tui.Run(path)
	}
	if len(args) != 2 {
		return errors.New(usage)
	}
	switch args[0] {
	case "keygen":
		return mesh.Keygen(args[1], out)
	case "up":
		cfg, err := mesh.LoadConfig(args[1])
		if err != nil {
			return err
		}
		return mesh.Up(cfg)
	case "down":
		return mesh.Down(args[1])
	case "status":
		status, err := mesh.Status(args[1])
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, status)
		return err
	default:
		return errors.New(usage)
	}
}
