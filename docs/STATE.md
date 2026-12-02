# Durum

## Şu an
İlk parti yayında: 6 paket x (çekirdek + Laravel Go adaptörü) = 12 modül,
hepsi v0.1.0, public depo `github.com/ozkanozcan/ozsuite-go`. Yeni sürüm:
`scripts/release.sh <paket> <sürüm>`.

## Sıradaki
- pkg.go.dev sayfalarını kontrol et (indeksleme birkaç dakika sürebilir).
- Canlı hesapla duman testi (kullanıcı anahtarlarıyla, `.env`): hiçbir sağlayıcı
  gerçek API'ye karşı denenmedi; Rust crate'leriyle aynı istek biçimi.
- Kullanıcı kararı bekleyen: Telegram/WhatsApp webhook yardımcıları (Rust
  crate'lerinde yok, eklenmedi).
- Sonraki partiler: kargo, diğer ozsuite crate'leri.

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
