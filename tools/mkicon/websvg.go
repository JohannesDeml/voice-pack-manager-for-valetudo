package main

import (
	"regexp"
	"strings"
)

// The UI's icon (sidebar logo and favicon) is the design's SVG without what
// Inkscape stores for itself.
var (
	svgDecl     = regexp.MustCompile(`<\?xml[^>]*\?>\s*`)
	svgComment  = regexp.MustCompile(`(?s)<!--.*?-->\s*`)
	svgEditor   = regexp.MustCompile(`(?s)<sodipodi:namedview\b.*?/>\s*`)
	svgEmptyDef = regexp.MustCompile(`<defs\b[^>]*/>\s*`)
	svgAttrs    = regexp.MustCompile(`\s+(?:(?:inkscape|sodipodi):[\w.-]+|xmlns:(?:inkscape|sodipodi|svg))="[^"]*"`)
)

const webSVGHeader = "<!-- Made from docs/icon.svg by `just icon`; change that file instead. -->\n"

func webSVG(src string) string {
	s := svgDecl.ReplaceAllString(src, "")
	s = svgComment.ReplaceAllString(s, "")
	s = svgEditor.ReplaceAllString(s, "")
	s = svgEmptyDef.ReplaceAllString(s, "")
	s = svgAttrs.ReplaceAllString(s, "")
	return webSVGHeader + strings.TrimSpace(s) + "\n"
}
