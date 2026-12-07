# Geçmiş

- 2026-12-02 - Araştırma ve plan: Laravel Go v0.1.0 kaynağından Package,
  NotificationChannel, validation API'leri doğrulandı; PROJECT/DECISIONS yazıldı.
- 2026-12-02 - turkiye, netgsm, iletimerkezi, mutlucell, telegram, whatsapp:
  çekirdek + laravelgo adaptörü. 12 modülde gofmt, `go vet`, `go test -race`
  temiz; httptest sahte sunucular, gerçek API çağrısı yok.
- 2026-12-02 - Yayın: 12 modül v0.1.0 (GitHub public depo + proxy.golang.org).
  Her adaptör GOWORK=off ile yayındaki çekirdeğe karşı test edildi; turkiye
  boş bir projede `go get` + `go run` ile denendi.
- 2026-12-02 - telegram ve whatsapp v0.2.0: webhook doğrulama (gizli anahtar,
  HMAC imza, challenge), Update/Webhook ayrıştırma, hazır http.Handler, Laravel Go
  handler'ları, MarkAsRead, AnswerCallbackQuery. gofmt, vet, `go test -race` temiz.
- 2026-12-03 - İkinci parti v0.1.0: slug, breadcrumbs, hashids, twilio, sendgrid, captcha,
  redirects. Hashids referans vektörleriyle, redirects açık yönlendirme girdileriyle
  ayrıca sınandı. 14 modülde gofmt, vet, `go test -race` temiz.
- 2026-12-03 - Üçüncü parti v0.1.0: qrcode, purifier, barcode, geoip (olgun kütüphane
  üzerine), holidays (saf Go). TR 2025-2026 tatilleri ve 15 XSS girdisi ayrıca sınandı.
  12 adaptörün hepsi boş bir projede GOWORK=off ile birlikte derlendi.

- 2026-12-07: captcha v0.2.1 (hostname izin listesi, yalnızca HTTP 200), purifier v0.1.1 (dış linke özel rel, KeepRel), telegram v0.2.1 (webhook yanıt seçenekleri, RequestRaw, adaptörde WebhookHandler) çekirdek + adaptör olarak yayınlandı; Rust crate sürümleriyle (0.3.2, 0.1.3, 0.2.2) aynı davranış. Doğrulama: gofmt, vet, test (çekirdek + adaptör, GOWORK=off); ozsuite-go-demo ve ozsuite-demo yeni sürümlerle canlıda.
