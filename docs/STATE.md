# Durum

## Şu an
18 paket x (çekirdek + Laravel Go adaptörü) = 36 modül yayında, public depo
`github.com/ozkanozcan/ozsuite-go`. Sürümler: telegram ve whatsapp v0.2.0,
diğerleri v0.1.0. Yeni sürüm: `scripts/release.sh <paket> <sürüm>` (kaldığı
yerden devam eder; proxy.golang.org GitHub'a ulaşamazsa bekle, tekrar çalıştır).
Takip listesi (package-port.laravel.cloud) PR'ları: tighten/laravel-package-port
#2 (telegram), #3 (sekiz "Needs port" satırı), #4 (qrcode, purifier, barcode,
geoip ana kayıt; holidays ve telegram-bot-sdk yalnızca alternatif).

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
