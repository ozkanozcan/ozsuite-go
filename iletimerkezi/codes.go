package iletimerkezi

// Text is a status code described in English and Turkish.
type Text struct {
	// EN is the English text.
	EN string
	// TR is the Turkish text, İleti Merkezi's own wording.
	TR string
}

// İleti Merkezi status codes, from the official "Durum Kodları ve Mesajları"
// table. Only CodeOK is a success; the others appear in an APIError or in
// delivery reports.
const (
	// CodeSending: the message is being sent (report status).
	CodeSending = "110"
	// CodeSent: the message was sent (report status).
	CodeSent = "111"
	// CodeNotSent: the message could not be sent (report status).
	CodeNotSent = "112"
	// CodeOrderSending: the order is still being sent (report status).
	CodeOrderSending = "113"
	// CodeOrderSent: the order was sent (report status).
	CodeOrderSent = "114"
	// CodeOrderNotSent: the order could not be sent (report status).
	CodeOrderNotSent = "115"
	// CodeOK is success.
	CodeOK = "200"
	// CodeBadRequest: the request could not be parsed.
	CodeBadRequest = "400"
	// CodeAuth: wrong key or hash, or the request comes from an unauthorized IP.
	CodeAuth = "401"
	// CodeInsufficientBalance: not enough balance.
	CodeInsufficientBalance = "402"
	// CodeNoSubscription: no active subscription found.
	CodeNoSubscription = "403"
	// CodeNoSuchMethod: the API has no such method.
	CodeNoSuchMethod = "404"
	// CodeQuotaExceeded: the subscription package has not enough quota.
	CodeQuotaExceeded = "405"
	// CodeValidation: some values in the request could not be validated.
	CodeValidation = "422"
	// CodeInvalidSender: the sender is not approved for the account.
	CodeInvalidSender = "450"
	// CodeDuplicate: the same text went to the same recipients within ten minutes.
	CodeDuplicate = "451"
	// CodeInvalidRecipients: the recipients are invalid, missing or blocked.
	CodeInvalidRecipients = "452"
	// CodeOrderTooLarge: the text exceeds seven SMS parts for its encoding.
	CodeOrderTooLarge = "453"
	// CodeEmptyMessage: the message text is empty.
	CodeEmptyMessage = "454"
	// CodeOrderNotFound: the order was not found or is no longer waiting to be sent.
	CodeOrderNotFound = "455"
	// CodeOrderNotDue: the order's send date has not arrived yet.
	CodeOrderNotDue = "456"
	// CodeInvalidDateFormat: the send date format is invalid.
	CodeInvalidDateFormat = "457"
	// CodeInvalidDateRange: the date range is invalid or longer than 10 days.
	CodeInvalidDateRange = "458"
	// CodeEmptySender: the sender is empty.
	CodeEmptySender = "459"
	// CodeSenderFormat: the sender is longer than 11 characters or has Turkish characters.
	CodeSenderFormat = "460"
	// CodeInvalidNumber: invalid number.
	CodeInvalidNumber = "466"
	// CodeMissingDocument: document information is missing.
	CodeMissingDocument = "467"
	// CodeIYSNotSet: the iys setting is missing.
	CodeIYSNotSet = "468"
	// CodeIYSListNotSet: the iysList setting is missing.
	CodeIYSListNotSet = "469"
	// CodeIYSBrandNotSet: the İYS brand code is not set in the panel.
	CodeIYSBrandNotSet = "470"
	// CodeTooManyRecipients: more than 5000 recipients in one request.
	CodeTooManyRecipients = "475"
	// CodeUnavailable: the service is temporarily unavailable.
	CodeUnavailable = "503"
	// CodeUnknown is used when a response carries no status code and the HTTP
	// status is a success.
	CodeUnknown = "0"
)

// Describe returns the documented English and Turkish text of a status code,
// and false when the code is not documented.
func Describe(code string) (Text, bool) {
	t := func(en, tr string) (Text, bool) { return Text{EN: en, TR: tr}, true }

	switch code {
	case CodeSending:
		return t("Message is being sent.", "Mesaj gönderiliyor")
	case CodeSent:
		return t("Message was sent.", "Mesaj gönderildi")
	case CodeNotSent:
		return t("Message could not be sent.", "Mesaj gönderilemedi")
	case CodeOrderSending:
		return t("The order is still being sent.", "Siparişin gönderimi devam ediyor")
	case CodeOrderSent:
		return t("The order was sent.", "Siparişin gönderimi tamamlandı")
	case CodeOrderNotSent:
		return t("The order could not be sent.", "Sipariş gönderilemedi")
	case CodeOK:
		return t("Operation successful.", "İşlem başarılı")
	case CodeBadRequest:
		return t("The request could not be parsed. Check the JSON structure.", "İstek çözümlenemedi")
	case CodeAuth:
		return t("Invalid credentials. With a fixed IP configured, the request may come from another IP.",
			"Üyelik bilgileri hatalı")
	case CodeInsufficientBalance:
		return t("Insufficient balance.", "Bakiye yetersiz")
	case CodeNoSubscription:
		return t("No active subscription found.", "Aktif abonelik bulunamadı.")
	case CodeNoSuchMethod:
		return t("The API has no such method. Check the request URL.", "API istek yapılan yönteme sahip değil")
	case CodeQuotaExceeded:
		return t("The subscription package has not enough quota for this operation.",
			"Bu işlemi yapmak için, abonelik paketinizde yeterli kota bulunmamaktadır.")
	case CodeValidation:
		return t("Some values in the request could not be validated.",
			"İstekte gönderilen bazı değerler doğrulanamadı.")
	case CodeInvalidSender:
		return t("The sender is not approved for this account. Check case and extra spaces.",
			"Gönderilen başlık kullanıma uygun değil")
	case CodeDuplicate:
		return t("Duplicate order: the same text to the same recipients within 10 minutes.", "Tekrar eden sipariş")
	case CodeInvalidRecipients:
		return t("The recipients are invalid, missing or blocked.", "Mesaj alıcıları hatalı")
	case CodeOrderTooLarge:
		return t("The order is too large: the text exceeds seven SMS parts for its encoding.", "Sipariş boyutu aşıldı")
	case CodeEmptyMessage:
		return t("The message text is empty.", "Mesaj metni boş")
	case CodeOrderNotFound:
		return t("Order not found, or it is no longer waiting to be sent.", "Sipariş bulunamadı")
	case CodeOrderNotDue:
		return t("The order's send date has not arrived yet.", "Sipariş gönderim tarihi henüz gelmedi")
	case CodeInvalidDateFormat:
		return t("The send date format is invalid. Use dd/MM/yyyy HH:mm.", "Mesaj gönderim tarihinin formatı hatalı")
	case CodeInvalidDateRange:
		return t("The date range is invalid or longer than 10 days.", "Tarih aralığı hatalı.")
	case CodeEmptySender:
		return t("The sender cannot be empty.", "Başlık kısmı boş olamaz")
	case CodeSenderFormat:
		return t("The sender must be at most 11 characters and contain no Turkish characters.",
			"Başlık 11 karakterden fazla olmamalı ve Türkçe karakter içermemelidir.")
	case CodeInvalidNumber:
		return t("Invalid number.", "Hatalı numara")
	case CodeMissingDocument:
		return t("Document information is missing.", "Evrak bilgisi eksik")
	case CodeIYSNotSet:
		return t("Set whether the message is checked against IYS (iys 1 or 0).",
			"IYS üzerinden sorgulama yapılıp, yapılmayacağını ayarlamalısınız.")
	case CodeIYSListNotSet:
		return t("Choose the IYS list: BIREYSEL or TACIR.", "IYS listenizi seçmelisiniz, BIREYSEL veya TACIR.")
	case CodeIYSBrandNotSet:
		return t("Set your IYS brand code in the İleti Merkezi panel.", "IYS kodunuzu ayarlamalısınız.")
	case CodeTooManyRecipients:
		return t("At most 5000 recipients per request.", "Alıcı sayısı 5000 kişiyi geçemez.")
	case CodeUnavailable:
		return t("The service is temporarily unavailable.", "Sunucu geçici olarak servis dışı")
	}

	return Text{}, false
}
