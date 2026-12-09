package webpush

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/webpush"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// PushSubscription is one stored browser subscription, a row of the
// subscriptions table (the PushSubscription model of the PHP package). It
// belongs to a notifiable model through SubscribableType (its morph name) and
// SubscribableID (its key).
type PushSubscription struct {
	ID               int64     `json:"id"`
	SubscribableType string    `json:"subscribable_type"`
	SubscribableID   int64     `json:"subscribable_id"`
	Endpoint         string    `json:"endpoint"`
	PublicKey        *string   `json:"public_key"`
	AuthToken        *string   `json:"auth_token"`
	ContentEncoding  *string   `json:"content_encoding"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// TableName is the default table, so the struct also works with
// go.laravel.com/model. The helpers of this package use WEBPUSH_DB_TABLE.
func (PushSubscription) TableName() string { return DefaultTable }

// Subscription returns the subscription as the core client sends to it.
// A missing content encoding means aes128gcm, as in the PHP package.
func (s PushSubscription) Subscription() Subscription {
	sub := Subscription{Endpoint: s.Endpoint}
	if s.PublicKey != nil {
		sub.P256DH = *s.PublicKey
	}
	if s.AuthToken != nil {
		sub.Auth = *s.AuthToken
	}
	if s.ContentEncoding != nil {
		sub.ContentEncoding = ContentEncoding(*s.ContentEncoding)
	}

	return sub
}

// Route identifies the owner of push subscriptions: a model's morph name and
// key. It is the route of the webpush channels; the zero Route skips them.
type Route struct {
	// Type is the morph name of the model, such as "user".
	Type string `json:"type"`
	// ID is the model's key.
	ID int64 `json:"id"`
}

// Notifiable is implemented by models that receive Web Push notifications
// (HasPushSubscriptions in PHP). Return [RouteFor] of the model:
//
//	func (u User) WebPushRoute() webpush.Route { return webpush.RouteFor(&u) }
type Notifiable interface {
	// WebPushRoute returns the model's route, or the zero Route to skip the channels.
	WebPushRoute() Route
}

// ErrUnsupportedKey means a model's key is not an integer. The
// subscribable_id column, like the PHP migration's morphs, holds integers.
var ErrUnsupportedKey = errors.New("webpush: push subscriptions need a model with an integer key")

// RouteFor returns the route of a model: model.MorphName and its key. It
// returns the zero Route, which skips the channels, for an unsaved model or a
// model without an integer key.
func RouteFor[M any](m *M) Route {
	route, err := routeOf(m)
	if err != nil {
		return Route{}
	}

	return route
}

func routeOf[M any](m *M) (Route, error) {
	if m == nil {
		return Route{}, fmt.Errorf("%w: nil model", ErrUnsupportedKey)
	}
	field, err := model.KeyField(reflect.TypeFor[M]())
	if err != nil {
		return Route{}, fmt.Errorf("%w: %w", ErrUnsupportedKey, err)
	}

	value := reflect.ValueOf(m).Elem().FieldByIndex(field.Index)
	var id int64
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		id = value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		id = int64(value.Uint())
	default:
		return Route{}, fmt.Errorf("%w: %s has a %s key", ErrUnsupportedKey, reflect.TypeFor[M](), value.Kind())
	}
	if id == 0 {
		return Route{}, fmt.Errorf("%w: the model is not saved", ErrUnsupportedKey)
	}

	return Route{Type: model.MorphName[M](), ID: id}, nil
}

// settings returns the state of the installed package, or defaults when the
// application did not install it.
func settings(ctx context.Context) (s *state) {
	defer func() {
		if recover() != nil {
			s = &state{cfg: Config{Table: DefaultTable}}
		}
	}()
	if s = From(ctx).state.Load(); s == nil {
		s = &state{cfg: Config{Table: DefaultTable}}
	}

	return s
}

func subscriptionsOf(ctx context.Context, s *state, route Route) ([]PushSubscription, error) {
	return db.Table(s.cfg.Table).
		WhereEq("subscribable_type", route.Type).
		WhereEq("subscribable_id", route.ID).
		OrderBy("id").
		Get[PushSubscription](s.conn(ctx))
}

// PushSubscriptions returns the subscriptions of a model, oldest first
// (pushSubscriptions in PHP).
func PushSubscriptions[M any](ctx context.Context, m *M) ([]PushSubscription, error) {
	route, err := routeOf(m)
	if err != nil {
		return nil, err
	}

	return subscriptionsOf(ctx, settings(ctx), route)
}

// FindPushSubscription returns the subscription with the endpoint, whoever
// owns it, or nil when there is none (PushSubscription::findByEndpoint in PHP).
func FindPushSubscription(ctx context.Context, endpoint string) (*PushSubscription, error) {
	s := settings(ctx)

	return findByEndpoint(s.conn(ctx), s.cfg.Table, endpoint)
}

// findByEndpoint looks the endpoint up on ctx's connection as it is, so it
// joins an open transaction.
func findByEndpoint(ctx context.Context, table, endpoint string) (*PushSubscription, error) {
	found, err := db.Table(table).WhereEq("endpoint", endpoint).First[PushSubscription](ctx)
	var missing *db.NotFoundError
	switch {
	case errors.As(err, &missing):
		return nil, nil
	case err != nil:
		return nil, err
	}

	return &found, nil
}

// OwnsPushSubscription reports whether the subscription belongs to the model.
func OwnsPushSubscription[M any](m *M, sub PushSubscription) bool {
	route, err := routeOf(m)

	return err == nil && sub.SubscribableType == route.Type && sub.SubscribableID == route.ID
}

// UpdatePushSubscription stores a browser subscription for a model, or
// updates the keys of one it already owns (updatePushSubscription in PHP).
// key is getKey('p256dh') and token getKey('auth') of the browser's
// PushSubscription; contentEncoding is "aes128gcm", "aesgcm" (stored as is,
// sent as aes128gcm) or empty. Empty
// strings are stored as NULL. An endpoint that belongs to another model
// moves to this one: the old row is deleted, as in PHP.
func UpdatePushSubscription[M any](ctx context.Context, m *M, endpoint, key, token, contentEncoding string) (PushSubscription, error) {
	route, err := routeOf(m)
	if err != nil {
		return PushSubscription{}, err
	}
	endpoint = strings.TrimSpace(endpoint)
	if _, err := core.Audience(endpoint); err != nil {
		return PushSubscription{}, err
	}
	if len(endpoint) > EndpointMaxLength {
		return PushSubscription{}, fmt.Errorf("%w: the endpoint is longer than %d characters", ErrInvalidSubscription, EndpointMaxLength)
	}
	switch ContentEncoding(contentEncoding) {
	case "", AES128GCM, AESGCM:
	default:
		return PushSubscription{}, fmt.Errorf("%w: %q", ErrUnsupportedEncoding, contentEncoding)
	}

	s := settings(ctx)
	var saved PushSubscription
	err = db.Transaction(s.conn(ctx), func(ctx context.Context) error {
		existing, err := findByEndpoint(ctx, s.cfg.Table, endpoint)
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		values := db.Values{
			"public_key":       nullable(key),
			"auth_token":       nullable(token),
			"content_encoding": nullable(contentEncoding),
			"updated_at":       now,
		}
		table := db.Table(s.cfg.Table)

		if existing != nil && OwnsPushSubscription(m, *existing) {
			if _, err := table.WhereEq("id", existing.ID).Update(ctx, values); err != nil {
				return err
			}
			saved = *existing
			saved.PublicKey, saved.AuthToken, saved.ContentEncoding = nullable(key), nullable(token), nullable(contentEncoding)
			saved.UpdatedAt = now

			return nil
		}
		if existing != nil {
			if _, err := table.WhereEq("id", existing.ID).Delete(ctx); err != nil {
				return err
			}
		}

		values["subscribable_type"] = route.Type
		values["subscribable_id"] = route.ID
		values["endpoint"] = endpoint
		values["created_at"] = now
		id, err := table.InsertGetID(ctx, values)
		if err != nil {
			return err
		}
		saved = PushSubscription{
			ID: id, SubscribableType: route.Type, SubscribableID: route.ID, Endpoint: endpoint,
			PublicKey: nullable(key), AuthToken: nullable(token), ContentEncoding: nullable(contentEncoding),
			CreatedAt: now, UpdatedAt: now,
		}

		return nil
	})

	return saved, err
}

// DeletePushSubscription deletes the model's subscription with the endpoint
// (deletePushSubscription in PHP). Subscriptions of other models are left alone.
func DeletePushSubscription[M any](ctx context.Context, m *M, endpoint string) error {
	route, err := routeOf(m)
	if err != nil {
		return err
	}
	s := settings(ctx)
	_, err = db.Table(s.cfg.Table).
		WhereEq("subscribable_type", route.Type).
		WhereEq("subscribable_id", route.ID).
		WhereEq("endpoint", endpoint).
		Delete(s.conn(ctx))

	return err
}

func nullable(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}

	return &s
}
