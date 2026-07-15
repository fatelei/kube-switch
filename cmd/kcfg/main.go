// kcfg switches the kubeconfig at ~/.kube/config between named configurations.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/fatelei/kube-switch/kubeconfig"
)

var exit = os.Exit

func main() {
	exit(run(os.Args[1:], os.Stdout, os.Stderr, defaultStore()))
}

func defaultStore() kubeconfig.Store {
	home, err := os.UserHomeDir()
	if err != nil {
		return kubeconfig.Store{}
	}
	kubeDir := filepath.Join(home, ".kube")
	return kubeconfig.Store{
		ConfigDir:  filepath.Join(kubeDir, "configs"),
		ActivePath: filepath.Join(kubeDir, "config"),
		BackupDir:  filepath.Join(kubeDir, "backups"),
	}
}

func run(args []string, stdout, stderr io.Writer, store kubeconfig.Store) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "add":
		if len(args) != 3 {
			usage(stderr)
			return 2
		}
		err = store.Add(args[1], args[2])
		if err == nil {
			fmt.Fprintf(stdout, "Added %s.\n", args[1])
		}
	case "use":
		if len(args) != 2 {
			usage(stderr)
			return 2
		}
		err = store.Use(args[1])
		if err == nil {
			current, currentErr := store.Current()
			if currentErr != nil {
				err = currentErr
			} else {
				fmt.Fprintf(stdout, "Using %s (context: %s).\n", current.Name, current.Context)
			}
		}
	case "list":
		if len(args) != 1 {
			usage(stderr)
			return 2
		}
		var configs []kubeconfig.Config
		configs, err = store.List()
		if err == nil {
			for _, config := range configs {
				marker := " "
				if config.Current {
					marker = "*"
				}
				fmt.Fprintf(stdout, "%s %s\t%s\n", marker, config.Name, config.Context)
			}
		}
	case "current":
		if len(args) != 1 {
			usage(stderr)
			return 2
		}
		var current kubeconfig.Config
		current, err = store.Current()
		if err == nil {
			fmt.Fprintf(stdout, "%s\t%s\n", current.Name, current.Context)
		}
	case "remove":
		if len(args) != 2 {
			usage(stderr)
			return 2
		}
		err = store.Remove(args[1])
		if err == nil {
			fmt.Fprintf(stdout, "Removed %s.\n", args[1])
		}
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	default:
		usage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  kcfg add <name> <file>")
	fmt.Fprintln(w, "  kcfg use <name>")
	fmt.Fprintln(w, "  kcfg list")
	fmt.Fprintln(w, "  kcfg current")
	fmt.Fprintln(w, "  kcfg remove <name>")
}
