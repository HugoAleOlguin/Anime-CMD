package providers

import (
	"strings"

	"golang.org/x/net/html"
)

func parseHTML(raw string) *html.Node {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return nil
	}
	return doc
}

func walkNodes(n *html.Node, fn func(*html.Node) bool) {
	if n == nil {
		return
	}
	if !fn(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walkNodes(c, fn)
	}
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, cls string) bool {
	if n == nil || n.Type != html.ElementNode {
		return false
	}
	for _, c := range strings.Fields(getAttr(n, "class")) {
		if c == cls {
			return true
		}
	}
	return false
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			b.WriteByte(' ')
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func findFirst(n *html.Node, match func(*html.Node) bool) *html.Node {
	var found *html.Node
	walkNodes(n, func(cur *html.Node) bool {
		if found != nil {
			return false
		}
		if match(cur) {
			found = cur
			return false
		}
		return true
	})
	return found
}

func serverScore(rawURL string) int {
	u := strings.ToLower(rawURL)
	switch {
	case strings.Contains(u, ".m3u8") || strings.Contains(u, "/m3u8/") || strings.HasSuffix(u, ".mp4"):
		return 0
	case strings.Contains(u, "mp4upload"):
		return 1
	case strings.Contains(u, "streamtape"):
		return 2
	case strings.Contains(u, "yourupload"):
		return 3
	case strings.Contains(u, "voe.sx") || strings.Contains(u, "voe-"):
		return 4
	case strings.Contains(u, "streamwish") || strings.Contains(u, "swdyu") || strings.Contains(u, "sfastwish") ||
		strings.Contains(u, "wishfast") || strings.Contains(u, "wishembed") || strings.Contains(u, "strwish") ||
		strings.Contains(u, "hgcloud") || strings.Contains(u, "luluvid") || strings.Contains(u, "luluvdo") || strings.Contains(u, "luplaylu"):
		return 5
	case strings.Contains(u, "mediafire"):
		return 6
	case strings.Contains(u, "ok.ru"):
		return 7
	case strings.Contains(u, "uqload"):
		return 8
	case strings.Contains(u, "filemoon") || strings.Contains(u, "byse"):
		return 9
	default:
		return 15
	}
}
