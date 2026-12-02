# Durum

## Şu an
Adım 1 (araştırma ve plan) bitti. Adım 2 (uygulama) kullanıcı kararı
bekliyor: saf Go çekirdek + Laravel Go adaptörü mü, yalnızca Laravel Go mu?
İskelet hazır: go.work, 12 boş modül (go.mod), docs/, docs/BRIEF-COMMON.md
(alt ajan brifingi). Henüz Go kodu yok.

## Sıradaki (karar gelince)
- NetGSM referans uygulama, Türkiye modülü paralel; sonra İleti Merkezi,
  Mutlucell, Telegram, WhatsApp aynı kalıpla.
- Her modülde gofmt, `go vet`, `go test`.
- "Yalnızca Laravel Go" seçilirse: çekirdek ve adaptör tek modülde birleşir,
  PROJECT.md / DECISIONS.md / go.work güncellenir.

## Engeller / Devir notu
- Mimari karar: kullanıcıda.
- Push, etiket, yayın kullanıcı onayı bekliyor.
- Laravel Go v0.1.0 (beta, 1.0 öncesi kırıcı değişiklik olabilir).
