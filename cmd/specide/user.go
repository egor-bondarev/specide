package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/egor-bondarev/specide/internal/auth"
	"github.com/egor-bondarev/specide/internal/config"
	"github.com/egor-bondarev/specide/internal/store"
)

var loginRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// userAdd creates an account. The password comes from stdin, not a flag, to keep it
// out of shell history and the process list.
func userAdd(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	fs := flag.NewFlagSet("user add", flag.ContinueOnError)
	fs.SetOutput(stdout)
	login := fs.String("login", "", "login: lowercase letters, digits, '.', '_', '-'")
	name := fs.String("name", "", "full name, used as the commit author")
	email := fs.String("email", "", "email, used as the commit author")
	role := fs.String("role", "", "editor or viewer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	u := store.User{Login: *login, Name: strings.TrimSpace(*name), Email: *email, Role: store.Role(*role)}
	if err := validateUser(u); err != nil {
		return err
	}
	password, err := readPassword(stdin, stdout)
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(password) < auth.MinPasswordLen {
		return fmt.Errorf("password must be at least %d characters", auth.MinPasswordLen)
	}
	if u.PasswordHash, err = auth.HashPassword(password); err != nil {
		return err
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.CreateUser(ctx, u); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "user %s (%s) added\n", u.Login, u.Role)
	return nil
}

func validateUser(u store.User) error {
	if !loginRe.MatchString(u.Login) {
		return errors.New("--login must be 1-64 lowercase letters, digits, '.', '_' or '-'")
	}
	if u.Name == "" {
		return errors.New("--name is required")
	}
	if a, err := mail.ParseAddress(u.Email); err != nil || a.Address != u.Email {
		return errors.New("--email must be a plain address like anna@example.com")
	}
	if u.Role != store.Editor && u.Role != store.Viewer {
		return errors.New("--role must be editor or viewer")
	}
	return nil
}

func readPassword(stdin io.Reader, stdout io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(stdout, "Password: ")
		first, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprint(stdout, "\nRepeat password: ")
		if err != nil {
			return "", err
		}
		second, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stdout)
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("passwords do not match")
		}
		return string(first), nil
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
