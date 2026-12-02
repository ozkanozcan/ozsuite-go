package slug

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func mustNew(t *testing.T, opts Options) *Slugifier {
	t.Helper()
	s, err := New(opts)
	if err != nil {
		t.Fatalf("New(%+v): %v", opts, err)
	}
	return s
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		in   string
		want string
	}{
		{"english", Options{}, "Hello, World!", "hello-world"},
		{"cyrillic", Options{}, "Привет, мир!", "privet-mir"},
		{"turkish default", Options{}, "İstanbul Çağrı Şeker Öğüt Ğ ı", "istanbul-cagri-seker-ogut-g-i"},
		{"turkish title", Options{Locale: LocaleTurkish}, "Çok Güzel Bir Gün", "cok-guzel-bir-gun"},
		{"turkish dotted", Options{Locale: LocaleTurkish}, "İstanbul'un Işıkları", "istanbulun-isiklari"},
		{"turkish all letters", Options{Locale: LocaleTurkish}, "ĞÜŞİÖÇ ğüşıöç", "gusioc-gusioc"},
		{"turkish dotless", Options{Locale: LocaleTurkish}, "IŞIK İLE ışık", "isik-ile-isik"},
		{"turkish unicode", Options{Locale: LocaleTurkish, KeepUnicode: true}, "IŞIK İstanbul", "ışık-istanbul"},
		{"unicode no combining dot", Options{KeepUnicode: true}, "İstanbul Café", "istanbul-café"},
		{"unicode keeps scripts", Options{KeepUnicode: true}, "日本語 テスト", "日本語-テスト"},
		{"unicode decomposed mark stays in word", Options{KeepUnicode: true}, "café bar", "café-bar"},
		{"german digraphs", Options{Locale: LocaleGerman}, "Über die Größe der Äpfel", "ueber-die-groesse-der-aepfel"},
		{"german neutral", Options{}, "Über die Größe der Äpfel", "uber-die-grosse-der-apfel"},
		{"danish", Options{Locale: LocaleDanish}, "Blåbærgrød", "blaabaergroed"},
		{"ukrainian", Options{Locale: LocaleUkrainian}, "Гора Київ", "hora-kyyiv"},
		{"cyrillic signs dropped", Options{}, "Ольга Щука Съезд", "olga-shchuka-sezd"},
		{"latin accents", Options{}, "Café Crème Brûlée Ñandú Łódź", "cafe-creme-brulee-nandu-lodz"},
		{"vietnamese", Options{}, "Tiếng Việt Đẹp Ở Đây", "tieng-viet-dep-o-day"},
		{"greek", Options{}, "Καλημέρα Κόσμε", "kalimera-kosme"},
		{"apostrophes", Options{}, "don't it’s", "dont-its"},
		{"separator", Options{Separator: "_"}, "My Post Title", "my_post_title"},
		{"keep case", Options{KeepCase: true}, "My Post", "My-Post"},
		{"punctuation only", Options{}, "?!?", ""},
		{"empty", Options{}, "", ""},
		{"collapses runs", Options{}, "  a --  b __ c  ", "a-b-c"},
		{"digits", Options{}, "Top 10 of 2026", "top-10-of-2026"},
		{"replace", Options{Replace: []Replacement{{From: "&", To: " and "}, {From: "", To: "x"}}}, "Tom & Jerry", "tom-and-jerry"},
		{"max length keeps words", Options{MaxLength: 12}, "my source string", "my-source"},
		{"max length breaks words", Options{MaxLength: 12, BreakWords: true}, "my source string", "my-source-st"},
		{"max length first word too long", Options{MaxLength: 4}, "extraordinary thing", "extr"},
		{"max length exact word end", Options{MaxLength: 9}, "my source string", "my-source"},
		{"max length counts runes", Options{MaxLength: 6, KeepUnicode: true}, "çok güzel gün", "çok"},
		{"max length turkish sample", Options{Locale: LocaleTurkish, MaxLength: 20}, "İstanbul'da Çarşı Pazarı", "istanbulda-carsi"},
		{"custom method", Options{Method: func(text, sep string) string { return strings.ReplaceAll(strings.ToLower(text), " ", sep) }}, "A B", "a-b"},
		{"custom method then max length", Options{MaxLength: 3, Method: func(string, string) string { return "abcdef" }}, "x", "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mustNew(t, tt.opts).Slugify(tt.in); got != tt.want {
				t.Errorf("Slugify(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestPackageSlugify(t *testing.T) {
	if got := Slugify("Çok Güzel Bir Gün"); got != "cok-guzel-bir-gun" {
		t.Errorf("Slugify = %q", got)
	}
}

func TestSlugifyParts(t *testing.T) {
	s := mustNew(t, Options{})
	if got := s.SlugifyParts("Jane", "", "  Doe ", "Hello"); got != "jane-doe-hello" {
		t.Errorf("SlugifyParts = %q", got)
	}
	if got := s.SlugifyParts("", "  "); got != "" {
		t.Errorf("SlugifyParts of blanks = %q", got)
	}
}

func TestNewValidatesOptions(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		is   error
	}{
		{"negative max length", Options{MaxLength: -1}, ErrInvalidOptions},
		{"negative first suffix", Options{FirstSuffix: -2}, ErrInvalidOptions},
		{"unknown locale", Options{Locale: "xx"}, ErrUnknownLocale},
		{"unknown locale is also invalid options", Options{Locale: "xx"}, ErrInvalidOptions},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.opts); !errors.Is(err, tt.is) {
				t.Errorf("New error = %v, want %v", err, tt.is)
			}
		})
	}
}

func TestNewCopiesOptions(t *testing.T) {
	reserved := []string{"admin"}
	s := mustNew(t, Options{Reserved: reserved})
	reserved[0] = "other"
	if !s.IsReserved("ADMIN") {
		t.Error("Slugifier must keep its own copy of Reserved")
	}
	s.Options().Reserved[0] = "changed"
	if !s.IsReserved("admin") {
		t.Error("Options() must return a copy")
	}
}

func TestParseLocale(t *testing.T) {
	tests := []struct {
		in      string
		want    Locale
		wantErr bool
	}{
		{"tr", LocaleTurkish, false},
		{"tr_TR", LocaleTurkish, false},
		{"TR-tr", LocaleTurkish, false},
		{"Turkish", LocaleTurkish, false},
		{"de-AT", LocaleGerman, false},
		{"NB", LocaleDanish, false},
		{"no", LocaleDanish, false},
		{"uk", LocaleUkrainian, false},
		{"", LocaleDefault, false},
		{"en", LocaleDefault, false},
		{" default ", LocaleDefault, false},
		{"xx", "", true},
	}
	for _, tt := range tests {
		got, err := ParseLocale(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseLocale(%q) = %q, %v", tt.in, got, err)
		}
		if tt.wantErr && !errors.Is(err, ErrUnknownLocale) {
			t.Errorf("ParseLocale(%q) error %v does not wrap ErrUnknownLocale", tt.in, err)
		}
	}
}

func TestTransliterate(t *testing.T) {
	tests := []struct {
		in     string
		locale Locale
		want   string
	}{
		{"çğıİöşü", LocaleTurkish, "cgiIosu"},
		{"ÇĞIİÖŞÜ", LocaleTurkish, "CGIIOSU"},
		{"çğıİöşü", LocaleDefault, "cgiIosu"},
		{"Größe Äpfel Über", LocaleGerman, "Groesse Aepfel Ueber"},
		{"Größe Äpfel Über", LocaleDefault, "Grosse Apfel Uber"},
		{"Blåbærgrød", LocaleDanish, "Blaabaergroed"},
		{"Ольга Щука Съезд", LocaleDefault, "Olga Shchuka Sezd"},
		{"Гора Київ", LocaleUkrainian, "Hora Kyyiv"},
		{"Café Crème Brûlée Ñandú Łódź", LocaleDefault, "Cafe Creme Brulee Nandu Lodz"},
		{"Æsop Œuvre Þor", LocaleDefault, "AEsop OEuvre Thor"},
		{"café", LocaleDefault, "cafe"},
		{"don't it’s", LocaleDefault, "dont its"},
		{"ab", LocaleDefault, "a b"},
		{"a×b÷c", LocaleDefault, "a b c"},
		{"ΑΘΗΝΑ Αθήνα", LocaleDefault, "AThINA Athina"},
	}
	for _, tt := range tests {
		if got := Transliterate(tt.in, tt.locale); got != tt.want {
			t.Errorf("Transliterate(%q, %q) = %q, want %q", tt.in, tt.locale, got, tt.want)
		}
	}
}

func TestLatinTablesHaveTheRightSize(t *testing.T) {
	if len(latinLatin1) != 0xFF-0xC0+1 {
		t.Errorf("latinLatin1 has %d entries", len(latinLatin1))
	}
	if len(latinExtA) != 0x17F-0x100+1 {
		t.Errorf("latinExtA has %d entries", len(latinExtA))
	}
	// Every table entry must be ASCII.
	for _, table := range [][]string{latinLatin1, latinExtA} {
		for i, e := range table {
			for _, r := range e {
				if r > 127 {
					t.Errorf("entry %d %q is not ASCII", i, e)
				}
			}
		}
	}
}

func TestIsValid(t *testing.T) {
	tests := []struct {
		name string
		opts Options
		in   string
		want bool
	}{
		{"plain", Options{}, "hello-world", true},
		{"digits", Options{}, "top-10", true},
		{"single word", Options{}, "hello", true},
		{"empty", Options{}, "", false},
		{"uppercase", Options{}, "Hello", false},
		{"uppercase allowed", Options{KeepCase: true}, "Hello-World", true},
		{"leading separator", Options{}, "-hello", false},
		{"trailing separator", Options{}, "hello-", false},
		{"double separator", Options{}, "hello--world", false},
		{"space", Options{}, "hello world", false},
		{"underscore is not the separator", Options{}, "hello_world", false},
		{"custom separator", Options{Separator: "_"}, "hello_world", true},
		{"non ascii", Options{}, "çok", false},
		{"unicode allowed", Options{KeepUnicode: true}, "çok-güzel", true},
		{"unicode uppercase", Options{KeepUnicode: true}, "Çok", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mustNew(t, tt.opts).IsValid(tt.in); got != tt.want {
				t.Errorf("IsValid(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSlugifyOutputIsValid(t *testing.T) {
	s := mustNew(t, Options{Locale: LocaleTurkish})
	for _, in := range []string{"İstanbul'da Çarşı", "Hello, World!", "Привет мир", "a  b"} {
		if out := s.Slugify(in); !s.IsValid(out) {
			t.Errorf("Slugify(%q) = %q is not valid", in, out)
		}
	}
}

func uniqueOf(t *testing.T, opts Options, text string, existing ...string) (string, error) {
	t.Helper()
	return mustNew(t, opts).Unique(context.Background(), text, ExistsIn(existing...))
}

func similarOf(t *testing.T, opts Options, text string, existing ...string) (string, error) {
	t.Helper()
	return mustNew(t, opts).UniqueSimilar(context.Background(), text, SimilarIn(existing...))
}

func TestUniqueBothStrategies(t *testing.T) {
	custom := func(c SuffixContext) string { return "b" }
	tests := []struct {
		name     string
		opts     Options
		text     string
		existing []string
		want     string // both strategies
	}{
		{"free", Options{}, "My Post", nil, "my-post"},
		{"first suffix", Options{}, "My Post", []string{"my-post"}, "my-post-2"},
		{"counts up", Options{}, "My Post", []string{"my-post", "my-post-2"}, "my-post-3"},
		{"configurable first suffix", Options{FirstSuffix: 1}, "My Post", []string{"my-post"}, "my-post-1"},
		{"suffix separator", Options{SuffixSeparator: "--"}, "My Post", []string{"my-post"}, "my-post--2"},
		{"reserved is taken", Options{Reserved: []string{"create", "edit"}}, "Create", nil, "create-2"},
		{"reserved ignores case", Options{Reserved: []string{"CREATE"}}, "create", nil, "create-2"},
		{"reserved suffixed slug skipped", Options{Reserved: []string{"admin", "admin-2"}}, "Admin", nil, "admin-3"},
		{"reserved plus taken", Options{Reserved: []string{"create"}}, "Create", []string{"create-2"}, "create-3"},
		{"longer slug sharing prefix", Options{}, "My Post", []string{"my-post", "my-post-extra", "my-posts"}, "my-post-2"},
		{"custom suffix", Options{Suffix: custom}, "Post", []string{"post"}, "post-b"},
		{"turkish after transliteration", Options{Locale: LocaleTurkish}, "Çarşı Rehberi", []string{"carsi-rehberi"}, "carsi-rehberi-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := uniqueOf(t, tt.opts, tt.text, tt.existing...); err != nil || got != tt.want {
				t.Errorf("Unique = %q, %v, want %q", got, err, tt.want)
			}
			if got, err := similarOf(t, tt.opts, tt.text, tt.existing...); err != nil || got != tt.want {
				t.Errorf("UniqueSimilar = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestUniqueGapBehaviour(t *testing.T) {
	existing := []string{"post", "post-2", "post-5"}
	if got, _ := uniqueOf(t, Options{}, "Post", existing...); got != "post-3" {
		t.Errorf("exists-based fills gaps, got %q", got)
	}
	if got, _ := similarOf(t, Options{}, "Post", existing...); got != "post-6" {
		t.Errorf("similar-based continues after the highest, got %q", got)
	}
}

func TestUniqueSimilarFreeBaseWithSuffixedNeighbours(t *testing.T) {
	if got, _ := similarOf(t, Options{}, "Post", "post-2", "post-3"); got != "post" {
		t.Errorf("got %q", got)
	}
}

func TestUniqueSimilarIgnoresNonNumericSuffixes(t *testing.T) {
	if got, _ := similarOf(t, Options{}, "Post", "post", "post-draft", "post-9x", "post-"); got != "post-2" {
		t.Errorf("got %q", got)
	}
}

func TestUniqueSimilarReservedSuffixCollision(t *testing.T) {
	// A custom suffix that is taken is an error, not a loop.
	opts := Options{Suffix: func(SuffixContext) string { return "x" }}
	if _, err := uniqueOf(t, opts, "Post", "post", "post-x"); !errors.Is(err, ErrSuffixTaken) {
		t.Errorf("Unique error = %v", err)
	}
	if _, err := similarOf(t, opts, "Post", "post", "post-x"); !errors.Is(err, ErrSuffixTaken) {
		t.Errorf("UniqueSimilar error = %v", err)
	}
}

func TestCustomSuffixReceivesContext(t *testing.T) {
	var got SuffixContext
	opts := Options{FirstSuffix: 7, Suffix: func(c SuffixContext) string { got = c; return "n" }}
	if _, err := similarOf(t, opts, "Post", "post", "post-1"); err != nil {
		t.Fatal(err)
	}
	if got.Base != "post" || got.Separator != "-" || got.FirstSuffix != 7 || len(got.Similar) != 2 {
		t.Errorf("SuffixContext = %+v", got)
	}
}

func TestUniqueEmptySlug(t *testing.T) {
	if _, err := uniqueOf(t, Options{}, "???"); !errors.Is(err, ErrEmptySlug) {
		t.Errorf("Unique error = %v", err)
	}
	if _, err := similarOf(t, Options{}, ""); !errors.Is(err, ErrEmptySlug) {
		t.Errorf("UniqueSimilar error = %v", err)
	}
}

func TestUniqueParts(t *testing.T) {
	s := mustNew(t, Options{})
	got, err := s.UniqueParts(context.Background(), ExistsIn("jane-doe-hello"), "Jane", "Doe", "", "Hello")
	if err != nil || got != "jane-doe-hello-2" {
		t.Errorf("UniqueParts = %q, %v", got, err)
	}
	got, err = s.UniqueSimilarParts(context.Background(), SimilarIn("jane-doe-hello"), "Jane", "Doe", "Hello")
	if err != nil || got != "jane-doe-hello-2" {
		t.Errorf("UniqueSimilarParts = %q, %v", got, err)
	}
}

func TestMakeUniqueDoesNotSlugifyAgain(t *testing.T) {
	s := mustNew(t, Options{})
	got, err := s.MakeUnique(context.Background(), "Already Built", ExistsIn())
	if err != nil || got != "Already Built" {
		t.Errorf("MakeUnique = %q, %v", got, err)
	}
	got, err = s.MakeUniqueSimilar(context.Background(), "built", SimilarIn("built"))
	if err != nil || got != "built-2" {
		t.Errorf("MakeUniqueSimilar = %q, %v", got, err)
	}
}

func TestLookupErrors(t *testing.T) {
	down := errors.New("database is down")
	s := mustNew(t, Options{})

	_, err := s.Unique(context.Background(), "A", func(context.Context, string) (bool, error) { return false, down })
	if !errors.Is(err, ErrLookup) || !errors.Is(err, down) || !strings.Contains(err.Error(), "database is down") {
		t.Errorf("Unique error = %v", err)
	}
	_, err = s.UniqueSimilar(context.Background(), "A", func(context.Context, string, string) ([]string, error) { return nil, down })
	if !errors.Is(err, ErrLookup) || !errors.Is(err, down) {
		t.Errorf("UniqueSimilar error = %v", err)
	}
}

func TestLookupFailureOnLaterProbe(t *testing.T) {
	down := errors.New("boom")
	calls := 0
	_, err := mustNew(t, Options{}).Unique(context.Background(), "A", func(context.Context, string) (bool, error) {
		calls++
		if calls == 3 {
			return false, down
		}
		return true, nil
	})
	if !errors.Is(err, down) || calls != 3 {
		t.Errorf("error = %v after %d calls", err, calls)
	}
}

func TestUniqueHonoursContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := mustNew(t, Options{}).Unique(ctx, "A", func(context.Context, string) (bool, error) {
		calls++
		if calls == 3 {
			cancel()
		}
		return true, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}

func TestUniqueGivesUpWhenEverythingIsTaken(t *testing.T) {
	_, err := mustNew(t, Options{}).Unique(context.Background(), "A", func(context.Context, string) (bool, error) { return true, nil })
	if !errors.Is(err, ErrSuffixExhausted) {
		t.Errorf("error = %v", err)
	}
}

func TestExistsAndSimilarHelpers(t *testing.T) {
	ctx := context.Background()
	ok, _ := ExistsIn("a", "b")(ctx, "a")
	missing, _ := ExistsIn("a", "b")(ctx, "c")
	if !ok || missing {
		t.Errorf("ExistsIn = %v %v", ok, missing)
	}
	got, _ := SimilarIn("a", "a-2", "ab", "b")(ctx, "a", "-")
	if len(got) != 2 || got[0] != "a" || got[1] != "a-2" {
		t.Errorf("SimilarIn = %v", got)
	}
}

func TestSlugifierIsSafeForConcurrentUse(t *testing.T) {
	s := mustNew(t, Options{Locale: LocaleTurkish})
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 100; j++ {
				if s.Slugify("İstanbul Çarşı") != "istanbul-carsi" {
					t.Error("unexpected slug")
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
