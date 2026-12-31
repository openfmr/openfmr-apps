// Command market serves the OpenFMR marketplace.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/market/internal/shop"
	"github.com/openfmr/openfmr-apps/market/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "market:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	public, err := url.Parse(setting("MARKET_PUBLIC_URL", "http://127.0.0.1:8089"))
	if err != nil {
		return errors.New("MARKET_PUBLIC_URL is not a web address")
	}
	listen := setting("MARKET_LISTEN", "127.0.0.1:8089")
	login, err := loginFrom(public, listen)
	if err != nil {
		return err
	}
	share, err := strconv.Atoi(setting("MARKET_SHARE", "25"))
	if err != nil {
		return errors.New("MARKET_SHARE is not a number")
	}
	config := shop.Config{
		File: setting("MARKET_DATA", "market.db"), Currency: setting("MARKET_CURRENCY", "XXX"), Share: share,
		Public: func(path string) string { return public.JoinPath(path).String() },
	}
	if config.TestLoad, err = strconv.ParseFloat(setting("MARKET_TEST_LOAD", "1.5"), 64); err != nil {
		return errors.New("MARKET_TEST_LOAD is not a number")
	}
	if address := os.Getenv("MARKET_MAIL_SERVER"); address != "" {
		password, err := secret("MARKET_MAIL_PASSWORD")
		if err != nil {
			return err
		}
		if config.Mail, err = shop.NewMail(address, os.Getenv("MARKET_MAIL_FROM"), os.Getenv("MARKET_MAIL_USER"), password); err != nil {
			return err
		}
	}
	if config.Releases, err = shop.Releases(os.Getenv("MARKET_RELEASES")); err != nil {
		return err
	}
	// Without a payment service, only free things can be had.
	config.Pay = map[string]shop.Payments{}
	if address := os.Getenv("MARKET_PAYGATE_URL"); address != "" {
		key, err := secret("MARKET_PAYGATE_KEY")
		if err != nil {
			return err
		}
		paygate, err := shop.NewPaygate(address, key)
		if err != nil {
			return err
		}
		config.Pay["card"], config.Pay["connectips"] = paygate, paygate
	}
	var forms []string
	if address := os.Getenv("MARKET_ESEWA_URL"); address != "" {
		key, err := secret("MARKET_ESEWA_SECRET")
		if err != nil {
			return err
		}
		if config.Pay["esewa"], err = shop.NewEsewa(address, os.Getenv("MARKET_ESEWA_CODE"), key); err != nil {
			return err
		}
		u, _ := url.Parse(address)
		forms = append(forms, u.Scheme+"://"+u.Host)
	}
	if len(config.Pay) > 0 && config.Currency == "XXX" {
		return errors.New("MARKET_CURRENCY must say in which currency the payment service takes money")
	}
	store, err := shop.Open(config)
	if err != nil {
		return err
	}
	defer store.Close()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	app, err := server.New(server.Config{Public: public, Screens: web.Screens(), Login: login, Forms: forms, Trial: os.Getenv("MARKET_TRIAL") != "", Sessions: server.NewMemory(time.Hour), Log: log})
	if err != nil {
		return err
	}
	store.Register(app)
	go store.Sweep(ctx, log)
	go store.Work(ctx, log)
	if folder := os.Getenv("MARKET_BACKUP"); folder != "" {
		go store.Backup(ctx, folder, log)
	}
	fmt.Printf("OpenFMR Marketplace is at %s.\n", public)
	return server.Run(ctx, listen, app)
}

// loginFrom uses the login server in the settings, and without one the practice login.
func loginFrom(public *url.URL, listen string) (server.Login, error) {
	if issuer := os.Getenv("MARKET_LOGIN_ISSUER"); issuer != "" {
		password, err := secret("MARKET_LOGIN_SECRET")
		if err != nil {
			return nil, err
		}
		return server.NewOIDC(server.OIDCConfig{
			Public: public, Issuer: issuer, ClientID: setting("MARKET_LOGIN_CLIENT", "openfmr-market"), Secret: password,
			Scopes: strings.Fields(os.Getenv("MARKET_LOGIN_SCOPES")), RoleClaim: setting("MARKET_LOGIN_ROLES", "roles"), Roles: []string{shop.Admin},
		})
	}
	logins := map[string]server.Session{
		"contributor": {UserName: "Cora Contributor"}, "second": {UserName: "Sol Second"},
		"admin": {UserName: "Ada Admin", Roles: []string{shop.Admin}},
	}
	return server.NewPractice(public, listen, "", logins)
}

// secret reads a secret from a setting, or from the file that the setting with _FILE names.
func secret(name string) (string, error) {
	if file := os.Getenv(name + "_FILE"); file != "" {
		text, err := os.ReadFile(file)
		if err != nil {
			return "", errors.New("the file in " + name + "_FILE can't be read")
		}
		return strings.TrimSpace(string(text)), nil
	}
	return os.Getenv(name), nil
}

func setting(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}
