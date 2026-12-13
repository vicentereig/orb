package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/vicentereig/orb/internal/cli"
	"github.com/vicentereig/orb/internal/output"
	"golang.org/x/term"
)

type credentials interface {
	get() (string, error)
	save(string) error
	remove() error
}

var errUnavailable = errors.New("Keychain requires a macOS build with cgo enabled. Set ORB_API_KEY for API commands")
var errAccess = errors.New("cannot access the Orb Keychain item. Check Keychain permissions and unlock it")

func promptKey() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("auth login requires an interactive terminal")
	}
	fmt.Fprint(os.Stderr, "Orb API key (hidden): ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", errors.New("could not read API key")
	}
	defer clear(b)
	return string(b), nil
}

func source(g cli.GlobalOptions) string {
	switch {
	case g.APIKey != "":
		return "flag"
	case os.Getenv("ORB_API_KEY") != "":
		return "environment"
	case g.BaseURL != "" || os.Getenv("ORB_BASE_URL") != "":
		return "custom_endpoint_requires_explicit_key"
	default:
		return "keychain"
	}
}

func resolve(g cli.GlobalOptions, store credentials) (string, error) {
	switch source(g) {
	case "flag":
		return g.APIKey, nil
	case "environment":
		return os.Getenv("ORB_API_KEY"), nil
	case "custom_endpoint_requires_explicit_key":
		return "", errors.New("custom endpoints require an explicit API key. Unset the base URL override to use Keychain")
	}
	if store == nil {
		return "", errUnavailable
	}
	key, err := store.get()
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", errors.New("no API key configured. Run orb auth login or set ORB_API_KEY")
	}
	return key, nil
}

func auth(cmd cli.Command, store credentials, prompt func() (string, error)) (string, error) {
	if store == nil {
		return "", errUnavailable
	}
	switch cmd.Operation {
	case "login":
		key, err := prompt()
		if err != nil {
			return "", err
		}
		key = strings.TrimSpace(key)
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			return "", errors.New("expected a non-empty API key without whitespace")
		}
		if err := store.save(key); err != nil {
			return "", err
		}
	case "logout":
		if err := store.remove(); err != nil {
			return "", err
		}
	}
	saved := cmd.Operation == "login"
	if cmd.Operation == "status" {
		key, err := store.get()
		if err != nil {
			return "", err
		}
		saved = key != ""
	}
	active := source(cmd.Globals)
	if !saved && active == "keychain" {
		active = "none"
	}
	return output.Success(map[string]any{"keychain_saved": saved, "source": active}, map[string]string{"resource": "auth", "operation": cmd.Operation}), nil
}
