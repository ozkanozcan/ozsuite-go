# Kararlar

## 2026-12-02 - Tek depo, çok modül
**Karar:** `ozsuite-go` tek git deposu; her paket için ayrı çekirdek modül ve
ayrı `laravelgo/<paket>` adaptör modülü, `go.work` ile yerel geliştirme.
**Gerekçe:** Çekirdek kullanıcıları Laravel Go bağımlılık ağacını (OpenTelemetry,
gRPC, redis...) çekmez; tek depoda ortak kurallar ve CI kolay.
**Reddedilen:** Her paket için ayrı depo (Rust tarafındaki gibi) - Go'da
28 depo yönetimi pahalı. Tek modül - herkes framework bağımlılığını çekerdi.

## 2026-12-02 - Modül yolu
**Karar:** `github.com/ozkanozcan/ozsuite-go/...`
**Gerekçe:** Rust crate depoları `github.com/ozkanozcan/` altında.
**Reddedilen:** Özel alan adı (vanity import, örn. `ozkanozcan.com/go/...`) -
sunucu tarafı meta etiketi gerektirir; ileride eklenebilir ama yol değişikliği
kırıcı olur. Yayından önce kullanıcıya bir kez daha sorulacak.

## 2026-12-02 - Adaptör paket adı çekirdekle aynı
**Karar:** `laravelgo/netgsm` dizinindeki paket adı `netgsm`; çekirdek tipler
takma adla dışa verilir.
**Gerekçe:** Uygulama tek import ile `netgsm.New()`, `netgsm.Message{}` yazar;
birden çok adaptör import edilince takma ad gerekmez.
**Reddedilen:** `package laravelgo` (her importta alias zorunlu).

## 2026-12-02 - SMS sağlayıcıları ayrı bildirim kanalı olarak
**Karar:** Her SMS sağlayıcısı kendi `notification.Channel`'ını kaydeder
(`netgsm`, `iletimerkezi`, `mutlucell`), yerleşik `sms` kanalına sürücü olmaz.
**Gerekçe:** Laravel Go v0.1.0'da `sms.Sender` arayüzü var ama `Registrar`
üzerinde SMS sürücüsü kaydetme yöntemi yok (yalnızca Telnyx ve log yerleşik;
`Mailer` için var, SMS için yok). Paket kanalı belgelenmiş ve desteklenen yol.
Çekirdek istemci ayrıca `sms.Sender` imzasına uygun bir `Send` sunmaz; ileride
Laravel sürücü kaydı eklerse adaptöre küçük bir ek yeterli.
**Reddedilen:** `sms.Texter` iç yapısına müdahale (dışa açık değil).

## 2026-12-02 - Go sürümleri
**Karar:** Çekirdek `go 1.24`, adaptör `go 1.27`.
**Gerekçe:** Laravel Go 1.27 istiyor; çekirdeği eski Go kullanan projeler de
alabilsin.

## 2026-12-02 - HTTP istemcisi
**Karar:** Çekirdek `net/http` kullanır (`WithHTTPClient` ile değiştirilebilir);
adaptör Laravel'in `httpclient` paketini kullanmaz.
**Gerekçe:** Çekirdek framework'ten bağımsız kalmalı; tek kod yolu.

## 2026-12-02 - Hedef: saf Go çekirdek + Laravel Go adaptörü (kullanıcı kararı)
**Karar:** Kullanıcı "Go core + adapter" seçeneğini onayladı.
**Gerekçe:** Laravel Go v0.1.0 beta; framework riski adaptörde sınırlı kalır,
çekirdek tüm Go ekosistemine açık, çekirdek yalnızca stdlib.
**Reddedilen:** Yalnızca Laravel Go (tek modül) - kitle dar, bağımlılık ağır,
kırıcı değişiklik tüm koda yayılır.

## 2026-12-02 - Depo düzeni araştırması (tek depo, çok modül teyidi)
**Karar:** Tek depo, paket başına çekirdek + adaptör modülü sürüyor.
**Gerekçe:**
- Çekirdek ile adaptör aynı modülde olamaz: Go 1.21+ kuralı, bir modülün `go`
  satırı bağımlılıklarınınkinden küçük olamaz (go.dev/ref/mod). Laravel Go
  `go 1.27` istediği için tek modül tüm çekirdek kullanıcılarını Go 1.27'ye
  zorlardı. Go wiki de "ağır depo + hafif istemci API'si"ni ayrı modül
  gerekçesi sayar.
- go.dev/doc/modules/managing-source: çok modül, modüller ayrı
  sürümlenecekse uygun; etiket alt dizin önekli (`netgsm/v0.1.0`).
- Aynı düzeni kullanan aileler: aws-sdk-go-v2 (servis başına modül),
  gofiber/contrib (middleware başına modül, `v3/zerolog/v1.1.13` etiketleri),
  opentelemetry-go-contrib (entegrasyon başına modül).
**Bilinen maliyet:** Go ekibi tek depo tek modülü "en basit" sayar. Yerelde
adaptörün `require ... v0.0.0` satırları için go.work'te `replace` gerekir
(eklendi); yayında önce çekirdek etiketlenir, sonra adaptör require'ı
güncellenip etiketlenir.
**Reddedilen:** Paket başına ayrı depo (gin-contrib tarzı) - 12 depo (ileride
50+), her birinde yine çekirdek/adaptör ayrımı için çok modül gerekir veya
depo sayısı ikiye katlanır. Tek modül - Go 1.27 zorunluluğu ve tek sürüm hattı.

## 2026-12-02 - Yayın: public depo, v0.1.0 etiketleri, 15 dakikada bir paket (kullanıcı onayı)
**Karar:** `github.com/ozkanozcan/ozsuite-go` public depo. Her paket push
edilirken Go standardına uygun semver etiketi atılır: önce `<p>/v0.1.0`,
sonra adaptör require'ı v0.1.0'a çekilip `laravelgo/<p>/v0.1.0`. Paketler
15 dakika arayla yayınlanır (kullanıcı isteği).
**Gerekçe:** Go ekosisteminde sürüm = git etiketi; etiketsiz modül
pkg.go.dev'de sözde sürümle (pseudo-version) görünür ve kullanıcılar sabit
sürüme bağlanamaz. v0.x: API kararlı değil (Laravel Go da v0.1.0 beta).
**Reddedilen:** Etiketsiz push - Go paketlerinde alışılmış değil.

## 2026-12-02 - İkinci parti: package-port listesindeki Go boşlukları
**Karar:** package-port.laravel.cloud (Tighten'ın en popüler 200 Laravel PHP
paketi takip listesi) Go sütununda "Needs port" olan ve Rust karşılığı zaten
yazılmış 7 paket Go'ya taşınıyor: slug, breadcrumbs, hashids, twilio,
sendgrid, captcha, redirects. Her yayınlanan port için listeye PR açılır.
**Gerekçe:** Mantık Rust'ta hazır, taşıma ucuz; liste Laravel Go kitlesinin
baktığı yer, her satır doğrudan görünürlük. Kullanıcı kararı bana bıraktı.
**Reddedilen:** Listedeki büyük paketler (sanctum, horizon, telescope vb.) -
kapsamı büyük, framework'e sıkı bağlı, v0.1.0 beta API'sinde riskli.

## 2026-12-02 - Üçüncü parti: olgun kütüphaneyi saran paketler
**Karar:** qrcode, purifier, barcode, geoip paketlerinde çekirdek tek bir olgun
Go kütüphanesine dayanır (yeqown/go-qrcode v2, bluemonday, boombuler/barcode,
oschwald/geoip2-golang v2); holidays Rust crate'inden saf Go olarak taşınır.
Listeye (package-port) bizim Laravel Go paketi ana kayıt, mevcut kütüphane
`alternatives` olarak önerilir. geoip çekirdeği `go 1.26` (kütüphane gereği).
**Gerekçe:** Rust crate'lerimiz de aynı şeyi yapıyor (qrcode, barcoders,
ammonia). QR/barkod/HTML temizlemeyi sıfırdan yazmak pahalı ve güvenlik
açısından riskli (özellikle HTML temizleme). Kütüphaneler bakımlı ve MIT/BSD/ISC
(GitHub API ile 2026-12-02'de kontrol edildi). Değer: PHP paketine benzer API
ve Laravel Go entegrasyonu.
**Kapsam dışı:** mews/captcha (görsel captcha) - Rust kaynağımız yok, lisansı
belirsiz kütüphane (base64Captcha: NOASSERTION); sonraya. irazasyed/telegram-bot-sdk
satırında yalnızca "alternatif" olarak eklenme istenir (tam SDK değiliz).
**Reddedilen:** Her şeyi stdlib ile yazmak; listede ince sarmalayıcıyla ana
kayıt istemek (README'de kapsam tablosu şart, eşiği geçmeyen için PR yok).
