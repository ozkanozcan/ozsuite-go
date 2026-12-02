package geoip

import (
	"context"
	"errors"
	"flag"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/geoip"
	"go.laravel.com/console"
)

// updateCommand is geoip:update: it downloads the MaxMind database.
type updateCommand struct {
	pkg     *Package
	edition string
	path    string
}

// Name implements laravel.Command.
func (*updateCommand) Name() string { return "geoip:update" }

// Description implements laravel.Command.
func (*updateCommand) Description() string {
	return "Download or refresh the MaxMind GeoLite2 database"
}

// Flags implements the optional flags interface of laravel.Command.
func (c *updateCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.edition, "edition", "", "Edition to download instead of GEOIP_DATABASE_EDITION, such as GeoLite2-Country")
	flags.StringVar(&c.path, "path", "", "Write to this file instead of GEOIP_DATABASE_PATH")
}

// Run implements laravel.Command. It needs MAXMIND_ACCOUNT_ID and
// MAXMIND_LICENSE_KEY; the license key is never printed or logged.
func (c *updateCommand) Run(ctx context.Context, out *console.Console) error {
	s := c.pkg.state.Load()
	if s == nil {
		return ErrNotRegistered
	}

	edition := c.edition
	if edition == "" {
		edition = s.cfg.DatabaseEdition
	}
	target := c.path
	if target == "" {
		target = s.cfg.DatabasePath
	}

	opts := []core.HTTPOption{core.WithConnectTimeout(s.cfg.ConnectTimeout)}
	if s.cfg.HTTPClient != nil {
		opts = append(opts, core.WithHTTPClient(s.cfg.HTTPClient))
	}
	updater, err := core.NewUpdater(core.UpdaterConfig{
		AccountID:  s.cfg.MaxMindAccountID,
		LicenseKey: s.cfg.MaxMindLicenseKey,
		Edition:    edition,
		Target:     target,
		URL:        s.cfg.DownloadURL,
	}, opts...)
	if err != nil {
		if errors.Is(err, core.ErrInvalidConfig) {
			return fmt.Errorf("%w (set MAXMIND_ACCOUNT_ID and MAXMIND_LICENSE_KEY in your .env file)", err)
		}

		return err
	}

	out.Infof("Downloading %s...", edition)

	report, err := updater.Update(ctx)
	if err != nil {
		return err
	}
	out.Successf("Database updated: %s (%d bytes).", report.Path, report.Bytes)

	return nil
}
