# OzSuite for Go

## Hedef
OzSuite paketlerinin (Türkiye'ye özel entegrasyonlar) Go sürümleri. Her paket:
- **Çekirdek modül**: saf Go, yalnızca standart kütüphane. Herhangi bir Go
  programı kullanabilir.
- **Laravel Go adaptörü**: çekirdeği Laravel Go'ya (`go.laravel.com`) bağlayan
  ince modül. Framework bağımlılığı yalnızca burada olur; Laravel Go
  kullanmayanlar onu çekmez.

Laravel Go topluluk paketleridir, resmi Laravel paketi değildir. Klasik PHP
Laravel Go kodu kullanamaz; PHP paketleri (laravel-turkiye, laravel-turkiye-kargo)
ayrı kalır. Rust karşılıkları crates.io'daki `ozsuite` anahtar kelimeli
crate'lerdir (`~/Documents/www/laravel-*-rust`).

## Mimari

```
ozsuite-go/                    (tek git deposu, çok modül)
  go.work                      yerel geliştirme için tüm modüller
  netgsm/                      github.com/ozkanozcan/ozsuite-go/netgsm
  iletimerkezi/ mutlucell/ telegram/ whatsapp/ turkiye/
  laravelgo/netgsm/            github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm
  laravelgo/...                (her çekirdek için bir adaptör)
```

- Çekirdek `go 1.24`, adaptör `go 1.27` (Laravel Go 1.27 istiyor).
- Adaptörün paket adı çekirdekle aynıdır (`laravelgo/netgsm` -> `package netgsm`).
  Uygulama yalnızca adaptörü içe aktarır; adaptör `Message` gibi tipleri
  tip takma adıyla (`type Message = core.Message`) dışa verir.
- Sürüm etiketleri alt dizin önekli olur: `netgsm/v0.1.0`,
  `laravelgo/netgsm/v0.1.0`. Önce çekirdek etiketlenir, sonra adaptörün
  `require` satırı o sürüme çekilir.

## Kurallar (tüm modüller)

Çekirdek:
- `New(cfg Config, opts ...Option) (*Client, error)`; eksik/yanlış ayar
  `ErrInvalidConfig` sarmalayan hata döner.
- Seçenekler: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)`
  (testler ve proxy için).
- Ağ yapan her yöntemin ilk parametresi `context.Context`.
- Tipli hatalar: sağlayıcı reddi `*APIError` (kod, HTTP durumu, mesaj) ve
  `Permanent() bool` yöntemi (Laravel Go kuyruk yeniden denemesi bunu okur).
  Yerel doğrulama hataları için dışa açık sentinel hatalar (`errors.Is`).
- Global durum yok (paket düzeyinde değiştirilebilir değişken, `init`, varsayılan
  istemci yok).
- Testler `httptest` sahte sunucusu ile; gerçek API çağrısı yok.
- API anahtarları yalnızca ortam değişkeninden / `.env`'den; kodda veya
  depoda asla yok.

Laravel Go adaptörü:
- `type Package struct`, `New(configure ...func(*Config)) *Package`,
  `Register(app *laravel.Registrar) error`: ayarı `app.Env()`'den okur,
  ardından configure fonksiyonlarını uygular, istemciyi kurar, eksik ayarda
  hata döner (uygulama açılmaz). Tekrar çağrılabilir olmalı (idempotent).
- `app.Services(p)` + `From(ctx) *Client` yardımcıları.
- Bildirim kanalı `notification.NewChannel(ad, Notifiable.Yöntem, p.send)`
  ile `Register` içinde kurulur ve `app.NotificationChannels(...)` ile
  kaydedilir. Alıcı arayüzü `Notifiable` (örn. `NetGSMNumber() string`).
  Boş rota kanalı atlar.
- Testler `laraveltest.New` ile, sağlayıcı yine `httptest` sahte sunucusu.
- Ortam değişkeni adları Rust crate'leriyle aynı.

## Kapsam dışı (ilk parti)
- Ödeme paketleri (paytr vb.) - ayrı oturumda Rust tarafında yazılıyor.
- Kargo, e-posta sağlayıcıları ve diğer yardımcı crate'ler (sonraki partiler).
- GitHub'a push, etiket, yayın: kullanıcı onayı olmadan yapılmaz.
