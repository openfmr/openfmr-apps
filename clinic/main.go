// Command clinic serves the OpenFMR Clinic app.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/dashboard"
	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/clinic/internal/staff"
	"github.com/openfmr/openfmr-apps/clinic/internal/summary"
	"github.com/openfmr/openfmr-apps/clinic/internal/visits"
	"github.com/openfmr/openfmr-apps/clinic/web"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "clinic:", err)
		os.Exit(1)
	}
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
	login, err := server.NewPractice(public, listen, setting("CLINIC_PRACTICE_TOKEN_URL", "http://127.0.0.1:8090/dev/token"), logins)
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
	fmt.Printf("OpenFMR Clinic is at %s. Use made-up data only.\n", public)
	return server.Run(ctx, listen, app)
}

func setting(name, otherwise string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return otherwise
}
