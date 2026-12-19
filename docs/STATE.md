# Durum

## Şu an
2026-12-19: Laravel Go v0.4.0 desteği. 48 adaptör v0.4.0'a bağlandı (modelfilter'da WhereHas -> HasWhere), her biri bir yama sürümü aldı (laravelgo/<p>/ önceki+0.0.1), proxy'de doğrulandı. CI matrisi v0.4.0. Demo (ozsuite-go-demo#1) birleşti ve godemo.ozkanozcan.com'da canlı.
43 paket x (çekirdek + Laravel Go adaptörü) = 86 modül yayında, public depo
`github.com/ozkanozcan/ozsuite-go`. Sürümler: telegram ve captcha v0.2.1, purifier v0.1.1, whatsapp ve barcode v0.2.0,
diğerleri v0.1.0. 2026-12-03'te eklenenler: paypal, trend, seedgen, migrationgen;
barcode milon'un 34 türüne çıktı. 2026-12-04'te 21 paket daha (agent, browserdetect, disposableemail, logviewer, logfake, avatar, columnsortable, cloudflare, xssprotection, fastexcel, revisionable, modelfilter, querycache, mollie, laratrust, bouncer, geocoder, openai, nestedset, localization, crosssearch) v0.1.0 ve captcha v0.2.0 (görsel captcha). 2026-12-04: lighthouse v0.1.0 (nuwave/lighthouse, gqlparser + kendi yürütücü, 97 direktiften 87, %89.7; eksik: async, bind, broadcast, cache*, search, subscription, upload, iç içe mutasyonlar). Takip listesinde Go satırını #39 üzerinden ana oturum ekleyecek. Yeni sürüm: `scripts/release.sh <paket> <sürüm>` (kaldığı
yerden devam eder; proxy.golang.org GitHub'a ulaşamazsa bekle, tekrar çalıştır).
Takip listesi (package-port.laravel.cloud) PR'ları: tighten/laravel-package-port
#2 (telegram), #3 (sekiz "Needs port" satırı), #4 (qrcode, purifier, geoip; barcode #27'ye taşındı).
Paket başına ayrı PR'lar (Rust + Go aynı dosyada, ana oturum açtı): #25 trend, #27 barcode,
#28 iseed, #29 migrations-generator, #30 paypal. #3 artık yalnızca missing-page-redirector.

## Sıradaki
- Takip listesi PR'larına gelen yorumları yanıtla.
- Canlı hesapla duman testi (kullanıcı anahtarlarıyla, `.env`): hiçbir HTTP
  sağlayıcısı gerçek API'ye karşı denenmedi. geoip'te ipdata ve ipgeolocation
  istek biçimleri yalnızca sahte sunucuyla sınandı.
- mews/captcha (görsel captcha) Go paketi: kütüphane lisansı netleşince.
- holidays: 26 ülke var; spatie/holidays kapsamına yaklaşmak için ülke ekleme.
- PHP `laravel-mutlucell` paketi: kullanıcı kararı bekliyor.
- Sonraki partiler: kargo, diğer ozsuite crate'leri (iban, vat, national-ids,
  postcodes, mailgun, postmark, sqids, world).
- awesome-go ve ozkanozcan.com Go bölümü (site oturumunda).

## Yayın (kullanıcı onayıyla)
1. Modül yolu `github.com/ozkanozcan/ozsuite-go` - onaylandı.
2. MIT LICENSE kökte ve her modül dizininde.
3. Public depo + push.
4. Klasör önekli etiketler: önce `<p>/v0.1.0`, sonra adaptör require'ı o
   sürüme çekilip `laravelgo/<p>/v0.1.0` (script bunu yapar).
5. proxy.golang.org'u tetikle (`GOPROXY=proxy.golang.org go list -m modul@surum`),
   pkg.go.dev sayfalarını kontrol et.
6. Not: yayınlanan sürüm değiştirilemez/silinemez; hata olursa yalnızca
   `retract` + yeni sürüm.
7. İsteğe bağlı: awesome-go ve Laravel Go topluluk listelerine ekleme.
8. ozkanozcan.com'a Go paketleri bölümü (ayrı iş, site oturumunda).

## Engeller / Devir notu
- Laravel Go v0.1.0 beta; kırıcı değişiklik gelirse yalnızca adaptörler etkilenir.
- Adaptörler yerelde go.work `replace` satırlarıyla çekirdeği diskten alır.

## Demo kurulurken bulunan paket eksikleri (2026-12-04, düzeltilmedi)
- laratrust (laravelgo, middleware.go:72): misafir kullanıcıda guard tipi farklıysa r.User[U]() panic veriyor.
- redirects: Logger nil ise slog.Default() uygulama logger'ı kurulmadan bağlanıyor; MissingURL adaptörden dışa aktarılmıyor.
- Dışa aktarım eksikleri: migrationgen NowOptions; turkiye ve qrcode çekirdek tipleri ve Parse fonksiyonları.
- lighthouse ve geoip yalnızca dosya yolu kabul ediyor (embed edilen şema ve veritabanı için io/fs desteği yok).
- columnsortable bilinmeyen sütunu sessizce yok sayıyor; querycache'te isabet/ıska bilgisi yok; crosssearch varsayılanı baştan joker içermiyor.
- Demo: github.com/ozkanozcan/ozsuite-go-demo (44 paket, 56 test).
