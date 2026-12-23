package service

import "html"

const (
	emailSerif       = "'Newsreader','Iowan Old Style','Charter','Source Serif 4',Georgia,'Noto Serif SC','Source Han Serif SC','Songti SC','STZhongsong','STSong',serif"
	emailButtonStyle = `style="display:inline-block;margin:12px 0 14px;padding:12px 25px;background-color:#1463D6;border-radius:8px;color:#FFFFFF;font-family:` + emailSerif + `;font-size:15px;font-weight:600;line-height:22px;text-decoration:none;text-align:center;"`
)

// 固定的内容引用由预览和发信入口解析，模板本身不保存上传图片。
const emailLogoID = "site-logo@notification"
const notificationEmailLogo = `<img class="brand-logo" src="cid:` + emailLogoID + `" width="26" height="26" alt="" style="display:block;width:26px;height:26px;object-fit:contain;margin-right:10px;border:0;border-radius:6px;">`

func notificationEmailCode(code, notice string) string {
	return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="width:100%;margin:26px 0 22px;border-collapse:separate;">
  <tr><td class="code-cell" align="center" bgcolor="#F4F4F4" style="padding:24px 20px;background-color:#F4F4F4;border-radius:8px;text-align:center;">
    <div class="code" dir="ltr" style="font-family:'SFMono-Regular',ui-monospace,'JetBrains Mono',Menlo,Monaco,Consolas,'Liberation Mono',monospace;font-size:32px;font-weight:500;line-height:1.25;letter-spacing:8px;padding-left:8px;color:#0D0D0D;user-select:all;-webkit-user-select:all;">` + html.EscapeString(code) + `</div>
  </td></tr>
</table>
<p class="muted" style="margin:0;font-size:13.5px;line-height:1.75;color:#6E6E80;">` + notice + `</p>`
}

func notificationEmailVerification(locale, documentTitle, title, instruction string) string {
	summary := "Your verification code is {{verification_code}}. It expires in {{expires_in_minutes}} minutes."
	greeting := "Dear {{recipient_name}},"
	notice := `This code expires in <strong style="color:#0D0D0D;font-weight:600;">{{expires_in_minutes}}</strong> minutes. Never share it with anyone. If you did not request it, you can ignore this email.`
	if locale == notificationEmailLocaleChinese {
		summary = "您的验证码为 {{verification_code}}，将在 {{expires_in_minutes}} 分钟后失效。"
		greeting = "{{recipient_name}}，您好："
		notice = `验证码将在 <strong style="color:#0D0D0D;font-weight:600;">{{expires_in_minutes}}</strong> 分钟后失效。请勿将验证码透露给他人；如非本人操作，请忽略此邮件。`
	}
	return notificationEmailFrame{locale: locale, documentTitle: documentTitle, title: title, summary: summary, content: `<p style="margin:0 0 10px;color:#2D2D2D;">` + greeting + `</p>
<p style="margin:0;color:#2D2D2D;">` + instruction + `</p>
` + notificationEmailCode("{{verification_code}}", notice)}.render()
}

func notificationEmailLetter(locale, title, summary, content string) string {
	return notificationEmailFrame{locale: locale, title: title, summary: summary, content: content}.render()
}

func notificationEmailFallback(locale, siteName, title, content string) string {
	if siteName == "" {
		siteName = defaultSiteName
	}
	return notificationEmailFrame{locale: locale, title: title, summary: title, content: content, fallbackSite: siteName}.render()
}

// 仅组装内置模板；自定义模板不套版。兜底邮件不经过变量渲染，站名单独转义。
type notificationEmailFrame struct {
	locale, title, summary, content string
	documentTitle, fallbackSite     string
	report                          bool
}

func (f notificationEmailFrame) render() string {
	site := "{{site_name}}"
	if f.fallbackSite != "" {
		site = html.EscapeString(f.fallbackSite)
	}
	lang, footer := "en", "Sent automatically by "+site+". Please do not reply to this email."
	if f.locale == notificationEmailLocaleChinese {
		lang, footer = "zh-CN", "此邮件由 "+site+" 自动发送，请勿直接回复。"
	}
	if f.documentTitle == "" {
		f.documentTitle = f.title
	}
	extraStyles := ""
	if f.report {
		extraStyles = notificationReportStyles
	}
	return `<!DOCTYPE html>
<html lang="` + lang + `" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="x-apple-disable-message-reformatting">
  <meta name="color-scheme" content="light dark">
  <meta name="supported-color-schemes" content="light dark">
  <title>` + site + ` - ` + f.documentTitle + `</title>
  <!--[if !mso]><!-->
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Newsreader:opsz,wght@6..72,400;6..72,500;6..72,600&amp;family=Noto+Serif+SC:wght@400;500;600&amp;display=swap" rel="stylesheet">
  <!--<![endif]-->
  <!--[if mso]>
  <noscript><xml><o:OfficeDocumentSettings><o:PixelsPerInch>96</o:PixelsPerInch></o:OfficeDocumentSettings></xml></noscript>
  <style>body, table, td, h1, h2, p, a, .brand { font-family:Georgia,SimSun,serif !important; }</style>
  <![endif]-->
  <style>
    html, body { margin:0 !important; padding:0 !important; min-height:100%; -webkit-text-size-adjust:100%; -ms-text-size-adjust:100%; -webkit-font-smoothing:antialiased; -moz-osx-font-smoothing:grayscale; }
    table, td { mso-table-lspace:0pt !important; mso-table-rspace:0pt !important; }
    :root { color-scheme:light dark; supported-color-schemes:light dark; }
    .content p { margin:0 0 10px; color:#2D2D2D; }
    .content strong { color:#0D0D0D; font-weight:600; }
    .content p.muted { color:#6E6E80; font-size:13.5px; line-height:1.75; }
    .content a:not(.button) { color:inherit; text-decoration:underline; text-underline-offset:3px; }
    .facts { margin:20px 0; width:100%; table-layout:fixed; border-collapse:collapse; font-size:14.5px; line-height:1.65; }
    .facts td { padding:10px 0; border-bottom:1px solid #ECECEC; vertical-align:top; overflow-wrap:anywhere; }
    .facts td:first-child { width:32%; padding-right:12px; color:#6E6E80; }
    .facts td:last-child { color:#0D0D0D; font-weight:500; font-variant-numeric:tabular-nums; }
    .facts tr:last-child td { border-bottom:0; }
    @media only screen and (max-width:540px) {
      .page { padding:32px 20px !important; }
      .heading { font-size:24px !important; margin:28px 0 16px !important; }
      .code-cell { padding:20px 14px !important; }
      .code { font-size:27px !important; letter-spacing:6px !important; padding-left:6px !important; }
      .facts td { padding-block:8px; font-size:14px; }
    }
    @media (prefers-color-scheme:dark) {
      html, body, .sky, .container { background-color:#0D0D0D !important; }
      .brand, .heading, .content strong, .facts td:last-child, .code { color:#FFFFFF !important; }
      .content, .content p { color:#CCCCCC !important; }
      .code-cell { background-color:#1A1A1A !important; }
      .content a.button { background-color:#1463D6 !important; color:#FFFFFF !important; }
      .muted, .content p.muted, .facts td:first-child { color:#8E8EA0 !important; }
      .facts td { border-bottom-color:#222222 !important; }
      .footer { border-top-color:#222222 !important; color:#6E6E80 !important; }
    }` + extraStyles + `
  </style>
</head>
<body class="sky" bgcolor="#FFFFFF" style="margin:0;padding:0;background-color:#FFFFFF;">
  <div class="preheader" aria-hidden="true" style="display:none;font-size:1px;color:#FFFFFF;line-height:1px;max-height:0;max-width:0;opacity:0;overflow:hidden;mso-hide:all;">` + f.summary + `&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;&zwnj;&nbsp;</div>
  <table role="presentation" class="sky" width="100%" border="0" cellpadding="0" cellspacing="0" bgcolor="#FFFFFF" style="width:100%;table-layout:fixed;background-color:#FFFFFF;font-family:` + emailSerif + `;">
    <tr><td class="page" align="center" style="padding:52px 24px;">
      <!--[if mso]><table role="presentation" width="520" align="center" cellpadding="0" cellspacing="0" border="0"><tr><td><![endif]-->
      <table role="presentation" class="container" align="center" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#FFFFFF" style="max-width:520px;width:100%;table-layout:fixed;background-color:#FFFFFF;border:0;text-align:left;word-break:break-word;overflow-wrap:anywhere;">
        <tr><td class="content" style="padding:0;color:#2D2D2D;font-family:` + emailSerif + `;font-size:15.5px;line-height:1.8;text-align:left;">
          <table role="presentation" cellpadding="0" cellspacing="0" border="0" style="border-collapse:collapse;max-width:100%;">
            <tr>
              <td valign="middle" style="line-height:0;font-size:0;">` + notificationEmailLogo + `</td>
              <td valign="middle"><span class="brand" style="display:inline-block;font-family:` + emailSerif + `;font-size:17px;font-weight:600;letter-spacing:-0.01em;line-height:1.25;color:#0D0D0D;">` + site + `</span></td>
            </tr>
          </table>
          <h1 class="heading" style="margin:36px 0 20px;font-family:` + emailSerif + `;font-size:28px;font-weight:400;line-height:1.3;letter-spacing:-0.02em;color:#0D0D0D;">` + f.title + `</h1>
          ` + f.content + `
          <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="width:100%;margin-top:36px;">
            <tr><td class="footer" style="padding-top:18px;border-top:1px solid #ECECEC;font-family:` + emailSerif + `;font-size:12.5px;line-height:1.65;color:#8E8EA0;">` + footer + `</td></tr>
          </table>
        </td></tr>
      </table>
      <!--[if mso]></td></tr></table><![endif]-->
    </td></tr>
  </table>
</body>
</html>`
}

const notificationReportStyles = `
    .meta, .detail, .report-detail table { width:100%; table-layout:fixed; border-collapse:collapse; border:0; font-size:14px; line-height:1.6; font-variant-numeric:tabular-nums; }
    .meta td, .detail td, .report-detail td, .report-detail th { padding:9px 0; border:0; border-bottom:1px solid #ECECEC; vertical-align:top; overflow-wrap:anywhere; }
    .meta .meta-label { width:25%; color:#6E6E80; padding-right:12px; }
    .section-title, .report-detail h2 { margin:30px 0 6px; color:#0D0D0D; font-size:19px; line-height:1.4; font-weight:500; }
    .detail td:first-child { width:54%; padding-right:10px; color:#6E6E80; }
    .detail td:last-child { color:#0D0D0D; font-weight:500; text-align:right; }
    .report-detail td, .report-detail th { padding:8px 4px; font-size:13px; }
    .report-detail:empty { display:none; }
    @media only screen and (max-width:540px) {
      .report-detail td, .report-detail th { padding:6px 2px; font-size:12px; }
    }
    @media (prefers-color-scheme:dark) {
      .meta td, .detail td, .report-detail td, .report-detail th { border-color:#222222; }
      .meta .meta-label, .detail td:first-child { color:#8E8EA0; }
      .detail td:last-child, .section-title, .report-detail h2 { color:#FFFFFF; }
    }`
