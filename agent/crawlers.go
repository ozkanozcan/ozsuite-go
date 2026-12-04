package agent

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// crawlerExclusions are stripped from a user agent before the crawler patterns
// run, so browser and operating system tokens cannot look like a robot. Like
// jaybizzle/crawler-detect, which this follows, they are matched
// case-insensitively.
var crawlerExclusions = []string{
	`Safari.[\d\.]*`, `Firefox.[\d\.]*`, ` Chrome.[\d\.]*`, `Chromium.[\d\.]*`,
	`MSIE.[\d\.]`, `Opera/[\d\.]*`, `Mozilla.[\d\.]*`, `AppleWebKit.[\d\.]*`,
	`Trident.[\d\.]*`, `Windows NT.[\d\.]*`, `Android [\d\.]*`, `Macintosh.`,
	`Ubuntu`, `Linux`, `[ ]Intel`, `BlackBerry`, `iPhone`, `iPad`, `Mac OS X`,
	`Presto.[\d\.]*`, `Gecko.[\d\.]*`, `Version.[\d\.]*`, `Edge.[\d\.]*`,
	`Vivaldi.[\d\.]*`, `OPR.[\d\.]*`, `CriOS.[\d\.]*`, `FxiOS.[\d\.]*`,
}

// crawlerPatterns are the robot signatures, in match priority order: the
// leftmost match in the user agent wins and, at the same position, the first
// pattern of this list. They are an independent list in the spirit of
// jaybizzle/crawler-detect, not a copy of it.
var crawlerPatterns = []string{
	// Search engines.
	`Googlebot`, `AdsBot-Google`, `Mediapartners-Google`, `APIs-Google`, `FeedFetcher-Google`,
	`Google-InspectionTool`, `GoogleOther`, `Google-Site-Verification`, `Google-Extended`,
	`Google Favicon`, `Google-Read-Aloud`, `Storebot-Google`, `Google-AMPHTML`, `Google Keyword Suggestion`,
	`bingbot`, `BingPreview`, `msnbot`, `adidxbot`, `Yahoo! Slurp`, `Slurp`, `DuckDuckBot`,
	`DuckDuckGo-Favicons-Bot`, `Baiduspider`, `Yandex`, `Sogou`, `Exabot`, `SeznamBot`, `PetalBot`,
	`AspiegelBot`, `Qwantify`, `MojeekBot`, `coccocbot`, `Mail\.RU_Bot`, `Applebot`, `ia_archiver`,
	`archive\.org_bot`, `Bytespider`, `YisouSpider`, `ZumBot`, `Gigabot`, `ICC-Crawler`,
	// Social and messaging link fetchers.
	`facebookexternalhit`, `facebookcatalog`, `Facebot`, `meta-externalagent`, `Twitterbot`,
	`TweetmemeBot`, `Twikle`, `LinkedInBot`, `Pinterestbot`, `Pinterest`, `Slackbot`, `Slack-ImgProxy`,
	`TelegramBot`, `WhatsApp`, `Discordbot`, `SkypeUriPreview`, `Embedly`, `Flipboard`, `Tumblr`,
	`vkShare`, `redditbot`, `Viber`, `Line/`,
	// SEO and marketing crawlers.
	`AhrefsBot`, `SemrushBot`, `MJ12bot`, `DotBot`, `rogerbot`, `BLEXBot`, `serpstatbot`, `DataForSeoBot`,
	`Barkrowler`, `ZoominfoBot`, `Screaming Frog`, `SISTRIX`, `SiteExplorer`, `Siteimprove`,
	`contentkingapp`, `trendictionbot`, `Ezooms`, `GSLFbot`, `WBSearchBot`, `Wotbox`, `UnwindFetchor`,
	`PaperLiBot`, `TurnitinBot`, `proximic`, `Panscient`, `Riddler`, `netEstate`, `Nimbostratus`,
	// Content and dataset crawlers.
	`GPTBot`, `ChatGPT-User`, `OAI-SearchBot`, `ClaudeBot`, `Claude-Web`, `anthropic-ai`,
	`PerplexityBot`, `CCBot`, `Amazonbot`, `cohere-ai`, `Diffbot`, `ImagesiftBot`, `omgili`,
	// Monitoring and tooling.
	`Pingdom`, `UptimeRobot`, `StatusCake`, `NewRelicPinger`, `Site24x7`, `GTmetrix`, `Lighthouse`,
	`HeadlessChrome`, `PhantomJS`, `SurveyBot`, `UptimeBot`, `SafeDNSBot`, `ltx71`, `magpie-crawler`,
	`heritrix`, `Nutch`, `Spinn3r`, `Voyager`, `NerdyBot`, `oBot`, `ZmEu`, `Feedly`, `Feedfetcher`,
	// HTTP clients and scrapers.
	`curl/`, `Wget`, `libwww-perl`, `python-requests`, `python-urllib`, `Python/`, `Go-http-client`,
	`Java/`, `Apache-HttpClient`, `HTTrack`, `Scrapy`, `node-fetch`, `axios/`, `GuzzleHttp`, `PHP/`,
	`WordPress`, `okhttp/`,
	// Generic words, last so the specific names above win at the same position.
	`\bbot\b`, `bot/`, `crawl`, `spider`, `scraper`, `fetcher`, `slurp`,
}

var (
	crawlerOnce sync.Once
	crawlerAlts []alt
	exclusions  []alt
)

func initCrawler() {
	crawlerOnce.Do(func() {
		for _, p := range crawlerPatterns {
			crawlerAlts = append(crawlerAlts, compileAlt(p))
		}
		for _, p := range crawlerExclusions {
			exclusions = append(exclusions, compileAlt(p))
		}
	})
}

// crawlerMatch returns the part of the user agent that identifies a robot, or
// "" when the user agent is not a robot. Like the PHP package it removes the
// exclusions first, then takes the leftmost match, the earliest pattern of the
// list winning at the same position.
func crawlerMatch(userAgent string) string {
	initCrawler()

	cleaned := userAgent
	for _, e := range exclusions {
		if e.re == nil {
			continue
		}
		if e.lit != "" && !strings.Contains(asciiLower(cleaned), e.lit) {
			continue
		}
		cleaned = e.re.ReplaceAllString(cleaned, "")
	}
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return ""
	}

	s := newSubject(cleaned)
	best, bestAt := "", -1
	for _, a := range crawlerAlts {
		loc := a.find(s)
		if loc == nil || (bestAt >= 0 && loc[0] >= bestAt) {
			continue
		}
		best, bestAt = cleaned[loc[0]:loc[1]], loc[0]
		if bestAt == 0 {
			break
		}
	}

	return best
}

// ucfirst upper-cases the first letter, like PHP's ucfirst.
func ucfirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}

	return string(unicode.ToUpper(r)) + s[n:]
}
