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
