package disposableemail_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	de "github.com/ozkanozcan/ozsuite-go/laravelgo/disposableemail"
)

type signup struct {
	Email any `json:"email"`
}

func validate(t *testing.T, ctx context.Context, value any, r validation.Rule) validation.Errors {
	t.Helper()
	s := signup{Email: value}
	errs, err := validation.Validate(ctx, &s, rule.Field(&s.Email, r))
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func message(errs validation.Errors) string {
	return strings.Join(errs.Messages("email"), " ")
}

func TestIndisposableRule(t *testing.T) {
	client, _ := app(t, map[string]string{"DISPOSABLE_EMAIL_INCLUDE_SUBDOMAINS": "false"})
	ctx := client.Context()
	for name, c := range map[string]struct {
		value any
		want  string // empty means valid
	}{
		"permanent":        {"example@gmail.com", ""},
		"disposable":       {"example@yopmail.com", "must not be a disposable email address"},
		"uppercase":        {"Example@YOPMAIL.com", "must not be a disposable email address"},
		"empty":            {"", ""},
		"nil":              {nil, ""},
		"not an email":     {"yopmail.com", "email"},
		"array":            {[]string{"array-value"}, "email"},
		"number":           {42, "email"},
		"subdomain is off": {"example@sub.mailinator.com", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := message(validate(t, ctx, c.value, de.Indisposable{}))
			if c.want == "" && got != "" {
				t.Errorf("unexpected failure: %s", got)
			}
			if c.want != "" && !strings.Contains(got, c.want) {
				t.Errorf("message = %q, want it to contain %q", got, c.want)
			}
		})
	}
}

func TestIndisposableRuleMessageUsesTheFieldLabel(t *testing.T) {
	client, _ := app(t, nil)
	got := message(validate(t, client.Context(), "a@yopmail.com", de.Indisposable{}))
	if got != "The email must not be a disposable email address." {
		t.Errorf("message = %q", got)
	}
}

func TestIndisposableRuleUsesTheInstalledSettings(t *testing.T) {
	client, _ := app(t, map[string]string{
		"DISPOSABLE_EMAIL_WHITELIST": "yopmail.com", "DISPOSABLE_EMAIL_BLACKLIST": "mine.example",
	})
	ctx := client.Context()
	if m := message(validate(t, ctx, "a@yopmail.com", de.Indisposable{})); m != "" {
		t.Errorf("whitelisted: %s", m)
	}
	if m := message(validate(t, ctx, "a@mine.example", de.Indisposable{})); m == "" {
		t.Error("blacklisted must fail")
	}
}

func TestIndisposableRuleMX(t *testing.T) {
	client, _ := app(t, nil, func(c *de.Config) {
		c.MXResolver = func(_ context.Context, domain string) ([]string, error) {
			if domain == "front-domain.example" {
				return []string{"mail.mailinator.com"}, nil
			}
			return []string{"gmail-smtp-in.l.google.com"}, nil
		}
	})
	ctx := client.Context()
	if m := message(validate(t, ctx, "user@front-domain.example", de.Indisposable{})); m != "" {
		t.Errorf("without MX inspection: %s", m)
	}
	if m := message(validate(t, ctx, "user@front-domain.example", de.Indisposable{MX: true})); m == "" {
		t.Error("with MX inspection the rotated front domain must fail")
	}
	if m := message(validate(t, ctx, "user@legitimate-company.example", de.Indisposable{MX: true})); m != "" {
		t.Errorf("legitimate company: %s", m)
	}
}

func TestIndisposableRuleWithoutThePackageUsesTheBundledList(t *testing.T) {
	ctx := context.Background()
	if m := message(validate(t, ctx, "a@yopmail.com", de.Indisposable{})); m == "" {
		t.Error("the bundled list must apply without the package")
	}
	if m := message(validate(t, ctx, "a@gmail.com", de.Indisposable{})); m != "" {
		t.Errorf("gmail.com: %s", m)
	}
}
