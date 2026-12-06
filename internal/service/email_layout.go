package service

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/tabloy/keygate/pkg/apperr"
)

// Settings that shape every outgoing mail. The logo is an image an email
// client can show (PNG or JPEG; most clients refuse SVG); a path on this
// site is made absolute with the public address. The footer is plain
// text, escaped.
const (
	settingEmailLogoURL    = "email_logo_url"
	settingEmailFooterText = "email_footer_text"
)

// layout puts a message into the house style: logo (or the site name)
// above, the message in a white card edged with the brand colour, and
// the operator's footer below. A message that is a whole document is
// unwrapped to its <body> first, so the result is one document. The
// attribution footer is added later, by withAttribution.
func (s *EmailService) layout(body string) string {
	setting := func(key string) string {
		if s.store == nil {
			return ""
		}
		v, _ := s.store.GetSetting(context.Background(), key)
		return strings.TrimSpace(v)
	}
	siteName := setting("site_name")
	accent := s.buttonColour("#111827")
	fontFamily := setting("font_family")
	if fontFamily == "" || strings.ContainsAny(fontFamily, `<>;{}`) {
		fontFamily = ""
	}
	fontStack := `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif`
	if fontFamily != "" {
		fontStack = strings.ReplaceAll(fontFamily, `"`, `'`) + ", " + fontStack
	}

	header := ""
	if logo := s.absoluteURL(setting(settingEmailLogoURL)); logo != "" {
		header = `<img src="` + html.EscapeString(logo) + `" alt="` + html.EscapeString(siteName) +
			`" height="32" style="display:block;height:32px;width:auto;border:0;outline:none;">`
	} else if siteName != "" {
		header = `<span style="font-size:20px;font-weight:600;color:#18181b;">` + html.EscapeString(siteName) + `</span>`
	}
	footer := ""
	if text := setting(settingEmailFooterText); text != "" {
		footer = `<tr><td style="padding:20px 8px 0;font-size:12px;line-height:1.5;color:#71717a;">` +
			strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + `</td></tr>`
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>`)
	b.WriteString(`<body style="margin:0;padding:0;background:#f4f4f5;">`)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f4f4f5;"><tr><td align="center" style="padding:32px 16px;">`)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:560px;font-family:` + html.EscapeString(fontStack) + `;">`)
	if header != "" {
		b.WriteString(`<tr><td style="padding:0 8px 20px;">` + header + `</td></tr>`)
	}
	b.WriteString(`<tr><td style="background:#ffffff;border-radius:12px;border-top:4px solid ` + accent +
		`;padding:32px;font-size:15px;line-height:1.6;color:#18181b;">`)
	b.WriteString(emailInner(body))
	b.WriteString(`</td></tr>`)
	b.WriteString(footer)
	b.WriteString(`</table></td></tr></table></body></html>`)
	return b.String()
}

// emailInner is what sits inside a document's <body>, or the whole
// string when it is not a document.
func emailInner(body string) string {
	lower := strings.ToLower(body)
	start := strings.Index(lower, "<body")
	if start < 0 {
		return strings.TrimSpace(body)
	}
	open := strings.Index(lower[start:], ">")
	end := lastIndexASCIIFold(body, "</body>")
	if open < 0 || end < 0 || end < start+open+1 {
		return strings.TrimSpace(body)
	}
	return strings.TrimSpace(body[start+open+1 : end])
}

// absoluteURL turns a site path into a link that works from a mailbox.
// An http(s) URL is kept; anything else is dropped.
func (s *EmailService) absoluteURL(u string) string {
	switch {
	case u == "":
		return ""
	case strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//"):
		if s.baseURL == "" {
			return ""
		}
		return s.baseURL + u
	case apperr.ValidateHTTPURL("url", u) == nil:
		return u
	}
	return ""
}

// previewParts renders one email with the sample data, strictly: src
// (a draft body) and subjectSrc (a draft subject) when given, each
// validated first, otherwise what would be sent today (the saved or
// built-in template and subject). Unlike render it reports a failure
// instead of falling back, because the operator is looking at it.
func (s *EmailService) previewParts(key, src, subjectSrc string) (subject, body string, err error) {
	t, ok := findEmailTemplate(key)
	if !ok {
		return "", "", fmt.Errorf("unknown email %q", key)
	}
	if src == "" {
		src = s.getTemplate(key, t.Body)
	}
	if err := ValidateTemplate(key, src); err != nil {
		return "", "", err
	}
	if subjectSrc != "" {
		if err := ValidateSubject(key, subjectSrc); err != nil {
			return "", "", err
		}
	}
	data, err := sampleFor(key, false)
	if err != nil {
		return "", "", err
	}
	// The install's own name, portal link and colour, not the samples.
	delete(data, "SiteName")
	delete(data, "PortalURL")
	delete(data, "BrandColor")
	data = s.templateData(data)
	if body, err = executeTemplate(src, data); err != nil {
		return "", "", err
	}
	if subjectSrc == "" {
		return s.renderSubject(key, t.Subject, src, data), body, nil
	}
	out, err := executeSubject(subjectSrc, withoutSecrets(data))
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(subjectLine.Replace(out)), body, nil
}

// Preview renders one email as it would be sent, with the sample data
// (see previewParts). It returns the subject and the full page, layout
// and attribution included.
func (s *EmailService) Preview(key, src, subjectSrc string) (subject, page string, err error) {
	subject, body, err := s.previewParts(key, src, subjectSrc)
	if err != nil {
		return "", "", err
	}
	return subject, withAttribution(s.layout(body)), nil
}

// SendTest sends one email to `to` exactly as a customer would get it,
// filled with the sample data and with "[Test] " before the subject (see
// previewParts). Unlike the customer sends it waits for delivery and
// reports failure, including email not being set up.
func (s *EmailService) SendTest(key, src, subjectSrc, to string) error {
	subject, body, err := s.previewParts(key, src, subjectSrc)
	if err != nil {
		return err
	}
	if s.sendHook == nil {
		ok, err := s.Configured()
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("email is not set up")
		}
	}
	return s.Send(to, "[Test] "+subject, body)
}
