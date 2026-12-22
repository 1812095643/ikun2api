package service

import (
	"html"
	"net/url"
)

// 复用首页折纸飞机的折面与航迹。装饰仅作为背景，不请求外部资源；
// 禁止图片或移除 style 的邮件客户端仍可读取完整标题、验证码和链接。
const notificationEmailFlight = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 224 112">
  <path d="M1 90C43 64 54 104 89 84C117 68 82 40 74 65C66 91 107 93 146 60" fill="none" stroke="#709bea" stroke-width="1.65" stroke-linecap="round" stroke-dasharray="3 5"/>
  <path d="M109 21l1.6 5.4L116 28l-5.4 1.6L109 35l-1.6-5.4L102 28l5.4-1.6Z" fill="#6b9bf7"/>
  <path d="M205 64l1.8 6.2L213 72l-6.2 1.8L205 80l-1.8-6.2L197 72l6.2-1.8Z" fill="#ff986c"/>
  <circle cx="60" cy="36" r="3" fill="#fff"/>
  <g transform="translate(122 12) scale(.32)">
    <path d="M0 134L268 0 61 155Z" fill="#ffffff"/>
    <path d="M61 155L268 0 85 227Z" fill="#86aeff"/>
    <path d="M85 227L268 0 90 168Z" fill="#5283de"/>
    <path d="M85 227L90 168 109 185Z" fill="#355aab"/>
    <path d="M90 168L268 0 198 232Z" fill="#5189ee"/>
    <path d="M90 168L268 0 101 168Z" fill="#c9dcff"/>
    <path d="M268 0L198 232 193 223Z" fill="#355aab"/>
  </g>
</svg>`

const (
	emailBlue    = "#0958d9"
	emailSuccess = "#05725a"
	emailWarning = "#995410"
	emailAlert   = "#bb3844"

	emailCodeStart = `<div class="code-panel" style="margin:20px 0;padding:20px 8px 16px;text-align:center;background-color:#f1f6ff;border:1px solid #d5e4fc;border-radius:14px;">
  <div class="code" dir="ltr" style="font:700 34px/1.3 'SFMono-Regular',Consolas,'Liberation Mono',monospace;letter-spacing:7px;padding-left:7px;color:#114fae;">`
	emailCodeExpiry = `</div>
  <div class="muted" style="margin-top:7px;font-size:13px;line-height:20px;color:#57637a;">`
	emailCodeEnd = `</div>
</div>`
	emailButtonStyle = `style="display:inline-block;padding:11px 24px;background-color:#0958d9;border:1px solid #0958d9;border-radius:10px;color:#ffffff;font-size:15px;font-weight:600;line-height:22px;text-align:center;text-decoration:none;"`
)

func notificationEmailCode(code, expiry string) string {
	return emailCodeStart + html.EscapeString(code) + emailCodeExpiry + expiry + emailCodeEnd
}

func notificationEmailCard(locale, accent, title, content string) string {
	return notificationEmailFrame{locale: locale, accent: accent, title: title, content: content}.render()
}

func notificationEmailFallback(locale, siteName, title, content string) string {
	if siteName == "" {
		siteName = defaultSiteName
	}
	return notificationEmailFrame{locale: locale, accent: emailBlue, title: title, content: content, fallbackSite: siteName}.render()
}

// 正常模板保留占位符，旧版发送兜底没有模板变量，站名在进入排版前单独转义。
type notificationEmailFrame struct {
	locale, accent, title, content string
	fallbackSite                   string
	report                         bool
}

func (f notificationEmailFrame) render() string {
	zh := f.locale == notificationEmailLocaleChinese
	lang, site, heading := "en", "{{site_name}}", f.title
	if zh {
		lang = "zh-CN"
	}
	brand := site
	if f.fallbackSite != "" {
		site = html.EscapeString(f.fallbackSite)
		heading = site
		brand = f.title
	}
	footer := "Sent automatically by " + site + ". Please do not reply to this email."
	if zh {
		footer = "此邮件由 " + site + " 自动发送，请勿直接回复。"
	}
	width, extraStyles := "640", ""
	if f.report {
		width, extraStyles = "680", notificationReportStyles
		if zh {
			brand += " · 运维报表"
		} else {
			brand += " · Operations report"
		}
	}
	return `<!DOCTYPE html>
<html lang="` + lang + `">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <meta name="supported-color-schemes" content="light dark">
  <style>
    html { height:100%; }
    body { min-height:100%; -webkit-text-size-adjust:100%; }
    .sky { background-repeat:no-repeat; background-image:radial-gradient(ellipse at 92% 10%,#ffeaf3,transparent 48%),radial-gradient(ellipse at 0 90%,#d8e8ff,transparent 55%); }
    .header {
      background-image:linear-gradient(90deg,#eff5ff 0%,rgba(239,245,255,.85) 33%,transparent 76%),
        linear-gradient(rgba(83,127,189,.09) 1px,transparent 1px),linear-gradient(90deg,rgba(83,127,189,.09) 1px,transparent 1px),
        radial-gradient(ellipse at 100% 0%,#ffe2ee,transparent 58%),linear-gradient(120deg,#f2f7ff,#c6ddff);
      background-size:auto,22px 22px,22px 22px,auto,auto;
    }
    .header h1 { margin:0; font-size:26px; font-weight:700; line-height:1.3; letter-spacing:-.4px; }
    .content p { margin:0 0 14px; }
    .content p:last-child { margin-bottom:0; }
    .content strong { color:#182235; font-weight:650; }
    .content a:not(.button) { color:#215eb1; text-decoration:underline; }
    .muted { color:#57637a; font-size:13px; line-height:1.65; }
    .button { margin:4px 0; box-shadow:0 4px 10px rgba(9,88,217,.16); }
    .button:hover { background-color:#0648ad !important; }
    .facts { margin:18px 0; table-layout:fixed; border:1px solid #dfe8f5; border-collapse:separate !important; border-spacing:0; border-radius:12px; background:#f6f9ff; font-size:14px; }
    .facts:first-child { margin-top:0; }
    .facts td { padding:10px 14px; border-bottom:1px solid #dfe8f5; color:#182235; vertical-align:top; }
    .facts td:first-child { width:34%; color:#57637a; }
    .facts td:last-child { font-weight:600; }
    .facts tr:last-child td { border-bottom:0; }
    .facts:last-child { margin-bottom:0; }
    @media only screen and (max-width:520px) {
      .page { padding:12px 8px !important; }
      .header { padding:20px 14px 20px 20px !important; }
      .header h1 { font-size:22px; }
      .flight { width:29% !important; }
      .content { padding:22px 20px !important; }
      .footer { padding:15px 20px !important; }
      .facts td { padding:9px 8px; font-size:13px; }
      .code { font-size:28px !important; letter-spacing:5px !important; padding-left:5px !important; }
    }
    @media (prefers-color-scheme:dark) {
      .sky { background:#191e29 !important; }
      .container, .content { background:#242b39 !important; border-color:#39445a !important; color:#ced4dc !important; }
      .header { background:#263959 linear-gradient(115deg,#243249,#304977 72%,#583e5a) !important; border-color:#39445a !important; }
      .header, .content strong, .facts td { color:#f4f6fa !important; }
      .brand, .code, .content a:not(.button) { color:#a9ceff !important; }
      .footer, .code-panel, .facts { background:#202838 !important; border-color:#394963 !important; }
      .facts td { border-color:#394963; }
      .muted, .footer, .facts td:first-child { color:#b8c5da !important; }
    }` + extraStyles + `
  </style>
  <style>
    .flight { background:url("data:image/svg+xml,` + url.PathEscape(notificationEmailFlight) + `") no-repeat right center; background-size:contain; }
  </style>
</head>
<body class="sky" style="margin:0;padding:0;background-color:#edf3ff;">
  <table role="presentation" width="100%" border="0" cellpadding="0" cellspacing="0" style="table-layout:fixed;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',Arial,sans-serif;">
    <tr><td class="page" align="center" style="padding:32px 16px;">
      <!--[if mso]><table role="presentation" width="` + width + `" cellpadding="0" cellspacing="0"><tr><td><![endif]-->
      <table role="presentation" class="container" align="center" width="100%" cellpadding="0" cellspacing="0" bgcolor="#ffffff" style="max-width:` + width + `px;table-layout:fixed;border:1px solid #dce5f4;border-radius:20px;overflow:hidden;box-shadow:0 14px 40px rgba(39,70,126,.09);text-align:left;word-break:break-word;overflow-wrap:anywhere;">
        <tr><td class="header" bgcolor="#e5efff" style="padding:23px 24px 23px 34px;color:#182235;border-bottom:1px solid #dce7f8;">
          <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="table-layout:fixed;color:inherit;">
            <tr><td valign="middle">
              <div class="brand" style="margin-bottom:9px;font-size:13px;font-weight:600;line-height:20px;color:` + f.accent + `;"><span aria-hidden="true" style="display:inline-block;vertical-align:2px;width:7px;height:7px;margin-right:8px;background-color:` + f.accent + `;border-radius:50%;"></span>` + brand + `</div>
              <h1>` + heading + `</h1>
            </td><td class="flight" width="34%" height="78" aria-hidden="true" style="font-size:0;line-height:0;">&nbsp;</td></tr>
          </table>
        </td></tr>
        <tr><td class="content" style="padding:28px 34px;color:#425066;font-size:15px;line-height:1.75;text-align:left;">` + f.content + `
        </td></tr>
        <tr><td class="footer" bgcolor="#f7faff" style="padding:16px 34px;border-top:1px solid #e3eaf5;color:#57637a;font-size:12px;line-height:1.65;">` + footer + `</td></tr>
      </table>
      <!--[if mso]></td></tr></table><![endif]-->
    </td></tr>
  </table>
</body>
</html>`
}

const notificationReportStyles = `
    .meta, .detail, .report-detail table { width:100%; table-layout:fixed; border-collapse:collapse; font-size:13px; }
    .meta { background:#f3f7ff; }
    .meta td, .detail td, .report-detail td, .report-detail th { padding:10px 12px; border-bottom:1px solid #dfe8f5; vertical-align:top; }
    .meta-label { width:26%; color:#57637a; }
    .section-title, .report-detail h2 { margin:24px 0 12px; color:#182235; font-size:16px; line-height:1.4; }
    .metric-grid { width:100%; table-layout:fixed; border-spacing:6px; }
    .metric-cell { width:50%; padding:14px 16px; border-radius:12px; border:1px solid #dbe6f8; background:#f6f9ff; vertical-align:top; }
    .metric-label { display:block; color:#57637a; font-size:12px; line-height:1.4; }
    .metric-value { display:block; margin-top:6px; color:#182235; font-size:21px; font-weight:700; line-height:1.25; }
    .metric-value.good { color:#05725a; }
    .metric-value.alert { color:#bb3844; }
    .detail td:first-child { width:50%; }
    .detail td:last-child { color:#182235; font-weight:600; text-align:right; }
    .report-detail:empty { display:none; }
    @media only screen and (max-width:520px) {
      .meta td, .detail td, .metric-cell { padding:8px; }
      .metric-value { font-size:17px; }
      .report-detail td, .report-detail th { padding:4px; font-size:12px; }
    }
    @media (prefers-color-scheme:dark) {
      .meta, .metric-cell { background:#202838; }
      .content td, .content th { border-color:#394963; }
      .metric-label, .meta-label { color:#b8c5da; }
      .metric-value, .detail td:last-child, .section-title, .report-detail h2 { color:#f4f6fa; }
      .metric-value.good { color:#8adcce; }
      .metric-value.alert { color:#ffadb0; }
    }`
