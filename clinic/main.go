// Command clinic serves the OpenFMR Clinic app.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/appointments"
	"github.com/openfmr/openfmr-apps/clinic/internal/dashboard"
	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/market"
	"github.com/openfmr/openfmr-apps/clinic/internal/medicines"
	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/clinic/internal/staff"
	"github.com/openfmr/openfmr-apps/clinic/internal/summary"
	"github.com/openfmr/openfmr-apps/clinic/internal/visits"
	"github.com/openfmr/openfmr-apps/clinic/web"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/release"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/setups"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "check" {
		check(os.Args[2])
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "clinic:", err)
		os.Exit(1)
	}
}

// check says whether this version can use a setup, which it reads. The marketplace asks every version
// that a contributor names. It needs no engine and no settings.
func check(kind string) {
	content, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	wrong := []string{}
	if _, fields := setups.Share(kind, content); len(fields) > 0 {
		for _, f := range fields {
			wrong = append(wrong, f.Name)
		}
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"version": release.Version, "wrong": wrong})
}

func run(ctx context.Context) error {
	public, err := url.Parse(setting("CLINIC_PUBLIC_URL", "http://127.0.0.1:8091"))
	if err != nil {
		return errors.New("CLINIC_PUBLIC_URL is not a web address")
	}
	listen := setting("CLINIC_LISTEN", "127.0.0.1:8091")
	engine, err := fhir.New(setting("CLINIC_FHIR_URL", "http://127.0.0.1:8090/demo/fhir"))
	if err != nil {
		return err
	}
	login, err := loginFrom(public, listen)
	if err != nil {
		return err
	}
	look := theme.Default()
	if folder := os.Getenv("CLINIC_THEME"); folder != "" {
		if look, err = theme.Load(os.DirFS(folder)); err != nil {
			return err
		}
	}
	app, err := server.New(server.Config{
		Public:   public,
		Screens:  web.Screens(),
		Login:    login,
		Sessions: server.NewMemory(time.Hour),
		Look:     look,
		Who:      staff.Who(engine),
		// The login screen shows the look that the clinic chose, also after a restart.
		LookCache: os.Getenv("CLINIC_LOOK_CACHE"),
		Log:       slog.New(slog.NewJSONHandler(os.Stderr, nil)),
	})
	if err != nil {
		return err
	}
	dashboard.Register(app, engine)
	patients.Register(app, engine)
	visits.Register(app, engine)
	summary.Register(app, engine)
	setup.ShowTheme(app)
	setup.Register(app, engine)
	forms.Register(app, engine)
	staff.Register(app, engine)
	appointments.Register(app, engine)
	medicines.Register(app, engine)
	// Without this address, the setup offers no marketplace.
	if err := market.Register(app, engine, public, os.Getenv("CLINIC_MARKET_URL")); err != nil {
		return err
	}
	fmt.Printf("OpenFMR Clinic is at %s. Use made-up data only.\n", public)
	return server.Run(ctx, listen, app)
}

// loginFrom uses the login server in the settings, and without one the practice login.
func loginFrom(public *url.URL, listen string) (server.Login, error) {
	if issuer := os.Getenv("CLINIC_LOGIN_ISSUER"); issuer != "" {
		if os.Getenv("CLINIC_PRACTICE_TOKEN_URL") != "" {
			return nil, errors.New("CLINIC_LOGIN_ISSUER and CLINIC_PRACTICE_TOKEN_URL are both set: with the practice login everybody gets in, so there can only be one")
		}
		secret := os.Getenv("CLINIC_LOGIN_SECRET")
		if file := os.Getenv("CLINIC_LOGIN_SECRET_FILE"); file != "" {
			text, err := os.ReadFile(file)
			if err != nil {
				return nil, errors.New("the file in CLINIC_LOGIN_SECRET_FILE can't be read")
			}
			secret = strings.TrimSpace(string(text))
		}
		return server.NewOIDC(server.OIDCConfig{
			Public: public, Issuer: issuer, ClientID: setting("CLINIC_LOGIN_CLIENT", "openfmr-clinic"), Secret: secret,
			Scopes: strings.Fields(os.Getenv("CLINIC_LOGIN_SCOPES")), RoleClaim: setting("CLINIC_LOGIN_ROLES", "roles"),
			// A doctor who also looks after the program starts as a doctor.
			Roles: []string{"doctor", "nurse", "staff", "administrator"},
		})
	}
	// For practising. Everybody has all roles, and the tests can log in with fewer.
	everything := []string{"administrator", "doctor", "nurse", "staff"}
	logins := map[string]server.Session{
		"":       {Roles: everything, Rights: staff.Rights("system", everything...)},
		"reader": {Roles: []string{"reader"}, Rights: "system/*.rs"},            // may look, not save
		"nobody": {Roles: []string{"nobody"}, Rights: "system/Organization.rs"}, // may not even look at patients
	}
	for _, role := range staff.Roles {
		logins[role] = server.Session{Roles: []string{role}, Rights: staff.Rights("system", role)}
	}
	return server.NewPractice(public, listen, setting("CLINIC_PRACTICE_TOKEN_URL", "http://127.0.0.1:8090/dev/token"), logins)
}

func setting(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}
