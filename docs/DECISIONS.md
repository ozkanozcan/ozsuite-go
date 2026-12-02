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
