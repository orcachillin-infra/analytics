package ua

import "strings"

var botMarkers = []string{
	"bot", "crawler", "spider", "slurp", "curl/", "wget/", "python-requests",
	"go-http-client", "headless", "lighthouse", "preview", "discordbot",
	"slackbot", "telegram", "twitterbot", "facebookexternal", "linkedinbot",
	"uptime", "pingdom", "monitoring", "healthcheck", "scrapy", "semrush",
	"ahrefs", "mj12", "dotbot", "petalbot", "bytespider", "yandex", "baidu",
}

// IsBot reports whether the user agent looks like a bot or non-browser client.
func IsBot(ua string) bool {
	lower := strings.ToLower(ua)
	for _, marker := range botMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// Browser returns a coarse browser name from a user agent string.
func Browser(ua string) string {
	switch {
	case strings.Contains(ua, "Edg/"):
		return "Edge"
	case strings.Contains(ua, "Chrome/"):
		return "Chrome"
	case strings.Contains(ua, "Firefox/"):
		return "Firefox"
	case strings.Contains(ua, "Opera") || strings.Contains(ua, "OPR/"):
		return "Opera"
	case strings.Contains(ua, "Safari/"):
		return "Safari"
	case ua == "":
		return ""
	default:
		return "Other"
	}
}

// OS returns a coarse operating system name from a user agent string.
func OS(ua string) string {
	switch {
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad"):
		return "iOS"
	case strings.Contains(ua, "Mac OS X") || strings.Contains(ua, "Macintosh"):
		return "macOS"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	case ua == "":
		return ""
	default:
		return "Other"
	}
}
