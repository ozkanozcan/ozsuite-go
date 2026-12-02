package mutlucell

// Text is a response code or delivery state described in English and Turkish.
type Text struct {
	// EN is the English text.
	EN string
	// TR is the Turkish text.
	TR string
}

// Describe returns the documented English and Turkish text of an error code,
// and false when the code is not documented.
func Describe(code string) (Text, bool) {
	t := func(en, tr string) (Text, bool) { return Text{EN: en, TR: tr}, true }

	switch code {
	case CodeInvalidRequest:
		return t("The posted XML is missing or malformed (code 20 is also returned when an account without short code activation uses shortCodeKeyword).",
			"Post edilen XML eksik veya hatalı (20 ayrıca kısa kod aktivasyonu olmayan bir hesap shortCodeKeyword kullandığında döner).")
	case CodeInvalidOriginator:
		return t("You do not own the originator that was used.", "Kullanılan originatöre sahip değilsiniz.")
	case CodeInsufficientCredit:
		return t("Your credit is insufficient.", "Kontörünüz yetersiz.")
	case CodeAuth:
		return t("Your username or password is incorrect.", "Kullanıcı adı ya da parolanız hatalı.")
	case CodeBusy:
		return t("Another operation of your account is currently active.", "Şu anda size ait başka bir işlem aktif.")
	case CodeSMSCStopped:
		return t("The SMSC is stopped. Try again in 1-2 minutes.", "SMSC durdu. İşlemi 1-2 dakika sonra tekrar deneyin.")
	case CodeCancelFailed:
		return t("The cancellation failed.", "İptal işlemi başarısız.")
	case CodeNotActivated:
		return t("The account has not been activated.", "Hesap aktivasyonu sağlanmamış.")
	case CodeAPIClosed:
		return t("Your account is closed to API access.", "Hesabınız API erişimine kapalı.")
	}

	return Text{}, false
}

// DescribeStatus returns the documented English and Turkish text of a
// delivery report state, and false when the state is not documented (some
// numbers are missing from Mutlucell's list).
func DescribeStatus(code int) (Text, bool) {
	t := func(en, tr string) (Text, bool) { return Text{EN: en, TR: tr}, true }

	switch code {
	case 0:
		return t("Not sent", "Gönderilmedi")
	case 1:
		return t("Processing", "İşleniyor")
	case 2:
		return t("Sent", "Gönderildi")
	case 3:
		return t("Delivered", "Başarılı")
	case 4:
		return t("Pending", "Beklemede")
	case 5:
		return t("Timed out", "Zamanaşımı")
	case 6:
		return t("Failed", "Başarısız")
	case 7:
		return t("Rejected", "Reddedildi")
	case 11:
		return t("Unknown", "Bilinmiyor")
	case 12:
		return t("No network", "Hat yok")
	case 13:
		return t("Error", "Hatalı")
	case 15:
		return t("Unused number", "Kullanılmayan numara")
	case 16:
		return t("Closed to SMS", "SMS almaya kapalı")
	case 17:
		return t("Message memory full", "Mesaj hafızası dolu")
	case 18:
		return t("Roaming", "Roaming")
	case 19:
		return t("Teleservice closed", "Teleservis kapalı")
	case 20:
		return t("Number being ported", "Taşınacak numara")
	case 21:
		return t("Blacklisted", "Kara liste")
	case 22:
		return t("Rejected by IYS", "İYS ret")
	}

	return Text{}, false
}
