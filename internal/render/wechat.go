package render

import (
	"bytes"
	"html/template"
	"strings"
)

var wechatTmpl = template.Must(template.New("wechat").Funcs(template.FuncMap{
	"add1": func(i int) int { return i + 1 },
	"paragraphs": func(s string) []string {
		var out []string
		for _, p := range strings.Split(s, "\n") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	},
	"isEven": func(i int) bool { return i%2 == 1 },
}).Parse(`<section style="max-width:680px;margin:0 auto;padding:16px 12px 28px;font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif;color:#2B2520;line-height:1.75;font-size:15px;letter-spacing:0.03em;box-sizing:border-box;">
  <section style="text-align:center;padding:22px 16px 18px;background:#FAF6EE;border:1px solid #E8DEC8;border-top:4px solid #C85A17;border-radius:10px;margin-bottom:22px;">
    <p style="margin:0;font-size:24px;font-weight:800;color:#C85A17;letter-spacing:0.06em;">{{.Title}}</p>
    <p style="margin:8px 0 0;font-size:13px;color:#786858;letter-spacing:0.08em;">{{.Date}} · {{.Weekday}} · 共 {{.Count}} 则</p>
    {{if .Tagline}}<p style="margin:8px 0 0;font-size:13px;color:#5A4D41;">{{.Tagline}}</p>{{end}}
  </section>

  <section style="background:#FAF6EE;border-radius:10px;padding:16px 18px;margin-bottom:26px;border-left:4px solid #2D6A4F;">
    <p style="margin:0 0 10px;font-size:16px;font-weight:700;color:#2D6A4F;padding-bottom:6px;border-bottom:1px dashed #D8CEBC;">今日概览</p>
    {{range $i, $line := .Overview}}
    <p style="margin:7px 0;font-size:14px;line-height:1.65;color:#2B2520;">
      <span style="display:inline-block;background:#C85A17;color:#FFFFFF;font-size:11px;font-weight:700;padding:1px 6px;border-radius:4px;margin-right:6px;vertical-align:1px;">#{{add1 $i}}</span>{{$line}}
    </p>
    {{end}}
  </section>

  {{range $i, $a := .Articles}}
  <section style="margin-bottom:26px;padding-bottom:22px;border-bottom:1px dashed #DDD2BF;">
    <section style="margin-bottom:10px;">
      <span style="display:inline-block;background:#26211C;color:#FAF6EE;font-size:11px;font-weight:700;padding:2px 8px;border-radius:4px;margin-right:6px;">#{{add1 $i}}</span>
      <span style="display:inline-block;background:#F3E6D3;color:#A84810;font-size:11px;font-weight:600;padding:2px 8px;border-radius:4px;">{{$a.Category}}</span>
    </section>
    <h2 style="margin:0 0 12px;font-size:18px;font-weight:700;line-height:1.45;color:#1F1A15;padding-left:10px;border-left:4px solid #C85A17;">{{$a.Title}}</h2>
    {{if $a.ImageURL}}
    <p style="margin:0 0 12px;text-align:center;"><img src="{{$a.ImageURL}}" alt="{{$a.Title}}" style="max-width:100%;border-radius:8px;display:block;margin:0 auto;"></p>
    {{end}}
    <blockquote style="margin:0 0 12px;padding:12px 14px;background:#FAF6EE;border-left:3px solid #D98A4E;border-radius:0 8px 8px 0;color:#453A30;font-size:14.5px;line-height:1.7;">
      {{range paragraphs $a.Summary}}<p style="margin:4px 0;">{{.}}</p>{{end}}
    </blockquote>
    {{if $a.Body}}
    {{range paragraphs $a.Body}}
    <p style="margin:0 0 10px;font-size:15px;color:#2B2520;text-align:justify;">{{.}}</p>
    {{end}}
    {{end}}
    {{if $a.KeyPoints}}
    <section style="margin:10px 0 12px;padding:10px 14px;background:#FFFDFA;border:1px solid #ECE3D4;border-radius:8px;">
      {{range $a.KeyPoints}}
      <p style="margin:5px 0;font-size:14px;line-height:1.65;color:#352E27;"><span style="color:#C85A17;font-weight:700;margin-right:6px;">▸</span>{{.}}</p>
      {{end}}
    </section>
    {{end}}
    {{if $a.Table}}
    <table style="width:100%;border-collapse:collapse;margin:12px 0;font-size:13px;border:1px solid #E2D8C5;">
      <thead>
        <tr>
          {{range $a.Table.Headers}}<th style="background:#F2E8D5;color:#2B2520;font-weight:700;text-align:left;padding:8px 10px;border:1px solid #E2D8C5;">{{.}}</th>{{end}}
        </tr>
      </thead>
      <tbody>
        {{range $r, $row := $a.Table.Rows}}
        <tr style="{{if isEven $r}}background:#FAF6EE;{{else}}background:#FFFFFF;{{end}}">
          {{range $row}}<td style="padding:7px 10px;border:1px solid #E8DFCE;color:#383028;">{{.}}</td>{{end}}
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{if $a.Commentary}}
    <section style="margin:12px 0 10px;padding:10px 14px;background:#F2F7F4;border-left:3px solid #2D6A4F;border-radius:0 8px 8px 0;">
      <p style="margin:0;font-size:13.5px;line-height:1.65;color:#244B38;"><strong style="color:#2D6A4F;">编辑点评：</strong>{{$a.Commentary}}</p>
    </section>
    {{end}}
    <p style="margin:8px 0 0;font-size:12.5px;color:#857564;text-align:right;">来源：{{range $j, $s := $a.AllSources}}{{if $j}} · {{end}}{{$s.Publisher}}{{end}}</p>
  </section>
  {{end}}

  <section style="background:#FAF6EE;border-radius:8px;padding:14px 16px;margin-top:10px;border:1px solid #E8DEC8;">
    <p style="margin:0 0 8px;font-size:13px;font-weight:700;color:#5A4D41;">参考链接（微信内可长按复制）</p>
    {{range $i, $a := .Articles}}
    <p style="margin:4px 0;font-size:12px;line-height:1.5;color:#786858;word-break:break-all;">[{{add1 $i}}] {{$a.Publisher}}：{{$a.URL}}{{range $a.Sources}} | {{.Publisher}}：{{.URL}}{{end}}</p>
    {{end}}
  </section>

  <p style="margin:18px 0 0;text-align:center;font-size:12px;color:#9A8B7A;">— {{.Title}} · {{.Date}} · 本期完 —</p>
</section>
`))

// RenderWeChat generates self-contained inline-styled HTML ready to paste
// directly into the WeChat Official Account editor (mp.weixin.qq.com).
func RenderWeChat(e Edition) ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	data := struct {
		Title    string
		Tagline  string
		Date     string
		Weekday  string
		Count    int
		Overview []string
		Articles []Article
	}{
		Title:    editionTitle(e),
		Tagline:  e.Tagline,
		Date:     e.Date,
		Weekday:  editionWeekday(e.Date),
		Count:    len(e.Articles),
		Overview: e.OverviewItems(),
		Articles: e.Articles,
	}
	var buf bytes.Buffer
	if err := wechatTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
