package turkiye_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/turkiye"
)

type address struct {
	Province   string `json:"province"`
	District   string `json:"district"`
	PostalCode string `json:"postal_code"`
	Plate      any    `json:"plate"`
}

func check(t *testing.T, a address) validation.Errors {
	t.Helper()
	errs, err := validation.Validate(context.Background(), &a,
		rule.Field(&a.Province, turkiye.Province{}),
		rule.Field(&a.District, turkiye.DistrictOf{ProvinceField: "province"}),
		rule.Field(&a.PostalCode, turkiye.PostalCode{ProvinceField: "province"}),
		rule.Field(&a.Plate, turkiye.PlateCode{}),
	)
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func TestRulesAccept(t *testing.T) {
	for name, a := range map[string]address{
		"names":        {Province: "ankara", District: "CANKAYA", PostalCode: "06420", Plate: "06"},
		"plate input":  {Province: "6", District: "Çankaya", PostalCode: "06420", Plate: float64(6)},
		"turkish i":    {Province: "İZMİR", District: "Karşıyaka", PostalCode: "35500", Plate: "35"},
		"dotless":      {Province: "ığdır", Plate: "76"},
		"empty":        {},
		"unknown prov": {Province: "", District: "Çankaya", PostalCode: "34000"},
	} {
		if errs := check(t, a); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", name, errs)
		}
	}
}

func TestRulesReject(t *testing.T) {
	cases := map[string]struct {
		a     address
		field string
		msg   string
	}{
		"province":        {address{Province: "Atlantis"}, "province", "province of Türkiye"},
		"district":        {address{Province: "İzmir", District: "Çankaya"}, "district", "not a district"},
		"postal shape":    {address{PostalCode: "3401"}, "postal_code", "Turkish postal code"},
		"postal zero":     {address{PostalCode: "00100"}, "postal_code", "Turkish postal code"},
		"postal mismatch": {address{Province: "Ankara", PostalCode: "34420"}, "postal_code", "does not belong"},
		"plate high":      {address{Plate: "82"}, "plate", "plate code"},
		"plate text":      {address{Plate: "ab"}, "plate", "plate code"},
		"plate zero":      {address{Plate: float64(0)}, "plate", "plate code"},
	}
	for name, c := range cases {
		msgs := check(t, c.a).Messages(c.field)
		if len(msgs) != 1 || !strings.Contains(msgs[0], c.msg) {
			t.Errorf("%s: messages = %v", name, msgs)
		}
	}
}

func TestRegisterAndFrom(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{turkiye.New()}})
	ds := turkiye.From(client.Context())
	p, err := ds.FindProvince("ISTANBUL")
	if err != nil || p.ID != 34 || len(ds.DistrictsOf(34)) != 39 {
		t.Fatalf("got %+v, %v", p, err)
	}
	if len(ds.Provinces()) != 81 {
		t.Errorf("provinces = %d", len(ds.Provinces()))
	}
	if _, err := ds.FindProvince("x"); !errors.Is(err, turkiye.ErrProvinceNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	p := turkiye.New()
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{p}})
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{p}})
}

func TestRulesWithinApplication(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{turkiye.New()}})
	a := address{Province: "Ankara", District: "Kadıköy"}
	errs, err := validation.Validate(client.Context(), &a,
		rule.Field(&a.District, turkiye.DistrictOf{ProvinceField: "province"}))
	if err != nil || len(errs.Messages("district")) != 1 {
		t.Errorf("errs = %v, err = %v", errs, err)
	}
}
