# Durum

## Şu an
İlk parti yayında: 6 paket x (çekirdek + Laravel Go adaptörü) = 12 modül,
public depo `github.com/ozkanozcan/ozsuite-go`. Yeni sürüm:
`scripts/release.sh <paket> <sürüm>`.
Sürümler: telegram ve whatsapp v0.2.0 (webhook), diğer dört paket v0.1.0.

İkinci parti yazılıyor (workflow): slug, breadcrumbs, hashids, twilio, sendgrid,
captcha, redirects. Takip listesi PR'ı: tighten/laravel-package-port#2 (telegram).

## Sıradaki
- İkinci parti doğrulanınca v0.1.0 yayın + her biri için takip listesine PR.
- pkg.go.dev sayfalarını kontrol et (indeksleme birkaç dakika sürebilir).
- Canlı hesapla duman testi (kullanıcı anahtarlarıyla, `.env`): hiçbir sağlayıcı
  gerçek API'ye karşı denenmedi; Rust crate'leriyle aynı istek biçimi.
- Rust crate'lerine webhook: ayrı oturumlarda (laravel-telegram-rust,
  laravel-whatsapp-rust). PHP paketleri: kullanıcı kararı bekliyor.
- Sonraki partiler: kargo, diğer ozsuite crate'leri.

## Üçüncü parti adayları (kullanıcı önerisi, ikinci partiden sonra)
package-port listesinde Rust'ta bizim port'umuz olup Go sütununda "Equivalent,
not a Laravel package" (genel bir Go kütüphanesi) görünen satırlar. Bunlara
Laravel Go'ya özel paket yazıp listede ana kayıt yapmak, mevcut kütüphaneyi
`alternatives` altında bırakmak:
- qrcode (simplesoftwareio/simple-qrcode, 1.7M/ay) - şu an yeqown/go-qrcode
- purifier (mews/purifier 1.4M + stevebauman/purify 636k) - bluemonday
- barcode (milon/barcode, 770k) - boombuler/barcode
- geoip (torann/geoip 721k + stevebauman/location 545k) - geoip2-golang
- holidays (spatie/holidays, 199k) - rickar/cal
- captcha görsel (mews/captcha, 176k) - base64Captcha
- telegram-bot-sdk (irazasyed, 224k): mevcut `telegram` paketimiz alternatif
  olarak eklenebilir (tam Bot API SDK'sı değil, ana kayıt iddiası doğru olmaz).
Karar notu: çekirdek "yalnızca stdlib" kuralı burada pahalı (QR, barkod, HTML
temizleme sıfırdan yazılır). Seçenek: bu paketlerde olgun kütüphaneyi sarmak
ve değeri Laravel Go entegrasyonunda (view func, doğrulama kuralı, servis,
config) üretmek. Başlamadan önce DECISIONS'a yazılacak.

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
