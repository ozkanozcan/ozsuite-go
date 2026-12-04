package geocoder

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Dumper turns an Address into text. Formats follow their specifications:
// RFC 7946 (GeoJSON), OGC Simple Features (WKT, WKB), GPX 1.1 and OGC KML 2.2.
type Dumper interface {
	// Dump returns the address in the dumper's format.
	Dump(a Address) string
}

// NewDumper returns the built-in dumper with this name: geojson, gpx, kml,
// wkb or wkt, as in the PHP package's dump(). The error wraps
// ErrInvalidDumper.
func NewDumper(name string) (Dumper, error) {
	switch name {
	case "geojson":
		return GeoJSON{}, nil
	case "gpx":
		return GPX{}, nil
	case "kml":
		return KML{}, nil
	case "wkb":
		return WKB{}, nil
	case "wkt":
		return WKT{}, nil
	}

	return nil, fmt.Errorf("%w: the dumper specified ('%s') is invalid. Valid dumpers are: geojson, gpx, kml, wkb, wkt", ErrInvalidDumper, name)
}

// label is a human readable label: the formatted address, or the known parts.
func label(a Address) string {
	if a.FormattedAddress != "" {
		return a.FormattedAddress
	}
	street := strings.TrimSpace(a.StreetNumber + " " + a.StreetName)
	var parts []string
	for _, p := range []string{street, a.SubLocality, a.PostalCode, a.Locality, a.Country} {
		if p != "" {
			parts = append(parts, p)
		}
	}

	return strings.Join(parts, ", ")
}

func escapeXML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}

// GeoJSON dumps a GeoJSON Feature (RFC 7946) with a Point geometry, the
// address parts as properties and the bounds as bbox (west, south, east,
// north).
type GeoJSON struct{}

type geoFeature struct {
	Type       string         `json:"type"`
	Geometry   *geoPoint      `json:"geometry"`
	Properties map[string]any `json:"properties"`
	BBox       []float64      `json:"bbox,omitempty"`
}

type geoPoint struct {
	Type        string     `json:"type"`
	Coordinates [2]float64 `json:"coordinates"`
}

type geoCollection struct {
	Type     string       `json:"type"`
	Features []geoFeature `json:"features"`
}

func feature(a Address) geoFeature {
	props := map[string]any{}
	put := func(name, value string) {
		if value != "" {
			props[name] = value
		}
	}
	put("providedBy", a.ProvidedBy)
	put("streetNumber", a.StreetNumber)
	put("streetName", a.StreetName)
	put("postalCode", a.PostalCode)
	put("locality", a.Locality)
	put("subLocality", a.SubLocality)
	put("country", a.Country)
	put("countryCode", a.CountryCode)
	put("timezone", a.Timezone)
	put("formattedAddress", a.FormattedAddress)
	if len(a.AdminLevels) > 0 {
		levels := make([]map[string]any, len(a.AdminLevels))
		for i, l := range a.AdminLevels {
			level := map[string]any{"level": l.Level, "name": l.Name, "code": nil}
			if l.Code != "" {
				level["code"] = l.Code
			}
			levels[i] = level
		}
		props["adminLevels"] = levels
	}

	f := geoFeature{Type: "Feature", Properties: props}
	if a.Coordinates != nil {
		f.Geometry = &geoPoint{Type: "Point", Coordinates: [2]float64{a.Coordinates.Longitude, a.Coordinates.Latitude}}
	}
	if a.Bounds != nil {
		f.BBox = []float64{a.Bounds.West, a.Bounds.South, a.Bounds.East, a.Bounds.North}
	}

	return f
}

// Dump implements Dumper.
func (GeoJSON) Dump(a Address) string {
	b, _ := json.Marshal(feature(a)) // plain structs and maps of strings and numbers always marshal

	return string(b)
}

// Collection dumps several addresses as one FeatureCollection.
func (GeoJSON) Collection(addresses []Address) string {
	c := geoCollection{Type: "FeatureCollection", Features: make([]geoFeature, len(addresses))}
	for i, a := range addresses {
		c.Features[i] = feature(a)
	}
	b, _ := json.Marshal(c)

	return string(b)
}

// WKT dumps Well-Known Text: POINT(longitude latitude), or POINT EMPTY
// without coordinates.
type WKT struct{}

// Dump implements Dumper.
func (WKT) Dump(a Address) string {
	if a.Coordinates == nil {
		return "POINT EMPTY"
	}

	return "POINT(" + num(a.Coordinates.Longitude) + " " + num(a.Coordinates.Latitude) + ")"
}

// WKB dumps Well-Known Binary for a point (little endian, 21 bytes) as
// lowercase hexadecimal text; use Bytes for the raw bytes. Without
// coordinates the point is POINT EMPTY (both ordinates NaN, the convention
// of PostGIS and GEOS).
type WKB struct{}

// Bytes returns the raw bytes: byte order 01, geometry type 1 (point), x
// (longitude), y (latitude).
func (WKB) Bytes(a Address) []byte {
	x, y := math.NaN(), math.NaN()
	if a.Coordinates != nil {
		x, y = a.Coordinates.Longitude, a.Coordinates.Latitude
	}
	b := make([]byte, 21)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:5], 1)
	binary.LittleEndian.PutUint64(b[5:13], math.Float64bits(x))
	binary.LittleEndian.PutUint64(b[13:21], math.Float64bits(y))

	return b
}

// Dump implements Dumper.
func (w WKB) Dump(a Address) string { return hex.EncodeToString(w.Bytes(a)) }

// GPX dumps a GPX 1.1 document with one waypoint and the bounds in the
// metadata.
type GPX struct{}

// Dump implements Dumper.
func (GPX) Dump(a Address) string {
	var b strings.Builder
	name := escapeXML(label(a))

	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<gpx version=\"1.1\" creator=\"ozsuite-go-geocoder\" " +
		"xmlns=\"http://www.topografix.com/GPX/1/1\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" " +
		"xsi:schemaLocation=\"http://www.topografix.com/GPX/1/1 http://www.topografix.com/GPX/1/1/gpx.xsd\">\n")
	b.WriteString("  <metadata>\n")
	if name != "" {
		b.WriteString("    <name>" + name + "</name>\n")
	}
	if a.Bounds != nil {
		fmt.Fprintf(&b, "    <bounds minlat=\"%s\" minlon=\"%s\" maxlat=\"%s\" maxlon=\"%s\"/>\n",
			num(a.Bounds.South), num(a.Bounds.West), num(a.Bounds.North), num(a.Bounds.East))
	}
	b.WriteString("  </metadata>\n")
	if a.Coordinates != nil {
		fmt.Fprintf(&b, "  <wpt lat=\"%s\" lon=\"%s\">", num(a.Coordinates.Latitude), num(a.Coordinates.Longitude))
		if name != "" {
			b.WriteString("<name>" + name + "</name>")
		}
		b.WriteString("</wpt>\n")
	}
	b.WriteString("</gpx>\n")

	return b.String()
}

// KML dumps a KML 2.2 document with one Placemark and a Point
// (longitude,latitude).
type KML struct{}

// Dump implements Dumper.
func (KML) Dump(a Address) string {
	var b strings.Builder
	name := escapeXML(label(a))

	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<kml xmlns=\"http://www.opengis.net/kml/2.2\">\n  <Placemark>\n")
	if name != "" {
		b.WriteString("    <name>" + name + "</name>\n")
	}
	if a.Coordinates != nil {
		fmt.Fprintf(&b, "    <Point><coordinates>%s,%s</coordinates></Point>\n", num(a.Coordinates.Longitude), num(a.Coordinates.Latitude))
	}
	b.WriteString("  </Placemark>\n</kml>\n")

	return b.String()
}
