package netgsm

// Text is a response code described in English and Turkish.
type Text struct {
	// EN is the English text.
	EN string
	// TR is the Turkish text.
	TR string
}

// Describe returns the documented English and Turkish text of a response code
// on an endpoint, and false when the code is not documented there.
func Describe(endpoint Endpoint, code string) (Text, bool) {
	t := func(en, tr string) (Text, bool) { return Text{EN: en, TR: tr}, true }

	switch {
	case code == CodeOK:
		return t("Operation successful.", "İşlem başarılı.")
	case endpoint == EndpointSend && code == CodeStartDateCorrected:
		return t("Accepted: the start date was invalid and the system date was used instead.",
			"Kabul edildi: başlangıç tarihi hatalıydı, sistem tarihi kullanıldı.")
	case endpoint == EndpointSend && code == CodeStopDateCorrected:
		return t("Accepted: the stop date was invalid and a system date was used instead.",
			"Kabul edildi: bitiş tarihi hatalıydı, sistem tarihi kullanıldı.")
	case (endpoint == EndpointSend || endpoint == EndpointOTP) && code == CodeInvalidMessage:
		return t("The message text has a problem or exceeds the maximum message length.",
			"Mesaj metninde hata var veya azami mesaj uzunluğu aşıldı.")
	case code == CodeAuth:
		return t("Invalid usercode or password, or no API access. With an IP restriction the request may come from an unauthorized IP.",
			"Kullanıcı kodu veya şifre hatalı ya da API erişimi yok. IP kısıtı varsa istek yetkisiz bir IP'den gelmiş olabilir.")
	case (endpoint == EndpointSend || endpoint == EndpointOTP) && code == CodeHeaderNotDefined:
		return t("The message header (sender name) is not defined for this account.",
			"Mesaj başlığı (gönderici adı) bu hesapta tanımlı değil.")
	case endpoint == EndpointOTP && code == CodeHeaderInvalid:
		return t("The message header (sender name) is not valid.",
			"Mesaj başlığı (gönderici adı) geçerli değil.")
	case endpoint == EndpointSend && code == CodeIYSNotAvailable:
		return t("IYS-controlled sending is not available for this account.",
			"Bu abonelik ile İYS kontrollü gönderim yapılamaz.")
	case endpoint == EndpointSend && code == CodeIYSBrandNotFound:
		return t("No IYS brand information found for this account.",
			"Aboneliğiniz için İYS marka bilgisi bulunamadı.")
	case endpoint == EndpointOTP && (code == CodeIYSNotAvailable || code == CodeIYSBrandNotFound || code == CodeRecipientRejected):
		return t("The recipient number was rejected. Check the number.",
			"Alıcı numarası reddedildi. Numarayı kontrol edin.")
	case endpoint == EndpointOTP && code == CodeNotFound:
		return t("No OTP credit left.", "OTP krediniz yok.")
	case endpoint == EndpointCancel && code == CodeNotFound:
		return t("The job id was not found.", "Belirtilen job id bulunamadı.")
	case endpoint == EndpointBalance && code == CodeNotFound:
		return t("No records to list.", "Listelenecek kayıt yok.")
	case code == CodeInvalidRequest:
		return t("Invalid request: a parameter is wrong or a required field is missing.",
			"Hatalı sorgu: bir parametre yanlış veya zorunlu bir alan eksik.")
	case endpoint == EndpointSend && code == CodeRateLimit:
		return t("Sending rate limit exceeded.", "Gönderim sınırı aşıldı.")
	case endpoint == EndpointSend && code == CodeDuplicateLimit:
		return t("Duplicate sending limit exceeded: at most 20 jobs for the same number within one minute.",
			"Mükerrer gönderim sınırı aşıldı: aynı numaraya bir dakikada en fazla 20 görev oluşturulabilir.")
	case code == CodeSystemError || code == CodeSystemError2:
		return t("NetGSM system error. Try again later.", "NetGSM sistem hatası. Daha sonra tekrar deneyin.")
	case code == CodeUndefined:
		return t("Undefined NetGSM error.", "Tanımsız NetGSM hatası.")
	}

	return Text{}, false
}
