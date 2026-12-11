package service

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 只解析已确认采用标准文本单价的章节。
var googleStandardModels = map[string]string{
	"gemini-4-neon":     "Gemini 4 Neon",
	"gemini-4-argon":    "Gemini 4 Argon",
	"gemini-4-carbon":   "Gemini 4 Carbon",
	"gemini-4-hydrogen": "Gemini 4 Hydrogen",
}

type googlePublishedRate struct {
	first, second float64
	changeDate    time.Time // 页面给出的日历日期。
}

type googleModelRates struct {
	input, output googlePublishedRate
	cacheRead     *googlePublishedRate
}

// 页面没有生效时区。全球时区尚未全部进入新日期时，暂不使用该条报价。
func (r googlePublishedRate) at(now time.Time) (float64, bool) {
	switch {
	case r.changeDate.IsZero(), now.Before(r.changeDate.Add(-14 * time.Hour)):
		return r.first, true
	case !now.Before(r.changeDate.Add(12 * time.Hour)):
		return r.second, true
	default:
		return 0, false
	}
}

func googlePricesAt(models map[string]googleModelRates, now time.Time) map[string]ChannelReferencePrice {
	prices := make(map[string]ChannelReferencePrice, len(models))
	for id, rates := range models {
		input, inputOK := rates.input.at(now)
		output, outputOK := rates.output.at(now)
		if !inputOK || !outputOK {
			continue
		}
		price := ChannelReferencePrice{Source: "google", MatchedModel: id, InputPrice: &input, OutputPrice: &output}
		if rates.cacheRead != nil {
			if cache, ok := rates.cacheRead.at(now); ok {
				price.CacheReadPrice = &cache
			}
		}
		prices[id] = price
	}
	return prices
}

func parseGoogleStandardDocument(doc string) (map[string]googleModelRates, error) {
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	if !strings.Contains(doc, "# Gemini Developer API pricing\n") {
		return nil, errors.New("unrecognized Google pricing document")
	}
	models := make(map[string]googleModelRates)
	seen := make(map[string]bool)
	for section := range strings.SplitSeq(doc, "\n## ") {
		heading, body, _ := strings.Cut(section, "\n")
		for id, name := range googleStandardModels {
			anchor := `{% id="` + id + `" %}`
			if !strings.Contains(heading, anchor) {
				continue
			}
			if seen[id] {
				delete(models, id) // 重名章节无法唯一匹配。
				continue
			}
			seen[id] = true
			if strings.Join(strings.Fields(heading), " ") != name+" "+anchor ||
				!strings.Contains(body, "*[`"+id+"`](/docs/models/"+id+")*") {
				continue
			}
			if rates, ok := parseGoogleStandardSection(body); ok {
				models[id] = rates
			}
		}
	}
	if len(models) == 0 {
		return nil, errors.New("no supported Google Standard price tables")
	}
	return models, nil
}

func parseGoogleStandardSection(section string) (googleModelRates, bool) {
	var clean strings.Builder
	for line := range strings.SplitSeq(section, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			clean.WriteString(line)
			clean.WriteByte('\n')
		}
	}
	_, tabs, ok := strings.Cut(clean.String(), "\n{% tabs %}\n")
	if !ok {
		return googleModelRates{}, false
	}
	tabs, rest, ok := strings.Cut(tabs, "{% /tabs %}\n")
	if !ok || strings.Contains(rest, "{% tabs %}") {
		return googleModelRates{}, false
	}
	var table string
	for tabs != "" {
		var tab string
		tab, tabs, ok = strings.Cut(tabs, "{% /tab %}\n")
		header, content, _ := strings.Cut(tab, "\n")
		if !ok || !strings.HasPrefix(header, `{% tab title="`) || strings.Contains(content, "{% tab ") {
			return googleModelRates{}, false
		}
		if header != `{% tab title="Standard" %}` {
			continue
		}
		if table != "" || !strings.HasPrefix(content, "{% table %}\n") || strings.Count(content, "{% table %}") != 1 {
			return googleModelRates{}, false
		}
		table, _, ok = strings.Cut(strings.TrimPrefix(content, "{% table %}\n"), "\n{% /table %}\n")
		if !ok || table == "" {
			return googleModelRates{}, false
		}
	}
	header, rows, ok := strings.Cut(table, "\n---\n")
	if !ok || header != "* Feature\n* Free Tier\n* Paid Tier, per 1M tokens in USD" {
		return googleModelRates{}, false
	}
	var rates googleModelRates
	seen := make(map[string]bool)
	for row := range strings.SplitSeq(rows, "\n---\n") {
		cells := strings.Split(row, "\n* ")
		if len(cells) != 3 || !strings.HasPrefix(cells[0], "* ") {
			return googleModelRates{}, false
		}
		feature := strings.TrimPrefix(cells[0], "* ")
		if seen[feature] {
			return googleModelRates{}, false
		}
		seen[feature] = true
		switch feature {
		case "Input price", "Output price (including thinking tokens)":
			rate, ok := googleParsePublishedRate(cells[2])
			if !ok {
				return googleModelRates{}, false
			}
			if feature == "Input price" {
				rates.input = rate
			} else {
				rates.output = rate
			}
		case "Context caching price":
			cell, implicit := strings.CutSuffix(cells[2], "\nImplicit caching only (explicit caching is not supported).")
			if rate, ok := googleParsePublishedRate(cell); implicit && ok {
				rates.cacheRead = &rate
			}
		default:
			if !strings.HasPrefix(feature, "Grounding with ") && feature != "Used to improve our products" {
				return googleModelRates{}, false
			}
		}
	}
	return rates, seen["Input price"] && seen["Output price (including thinking tokens)"]
}

const (
	googleDollar = `\$([0-9]{1,8}(?:\.[0-9]{1,10})?)`
	googleDate   = `([A-Z][a-z]+ [0-9]{1,2}, [0-9]{4})`
)

var (
	googleFlatPrice  = regexp.MustCompile(`^` + googleDollar + `$`)
	googleDatedPrice = regexp.MustCompile(`^` + googleDollar + ` through ` + googleDate + `\.\n` + googleDollar + ` starting ` + googleDate + `\.$`)
)

func googleParsePublishedRate(cell string) (googlePublishedRate, bool) {
	if match := googleFlatPrice.FindStringSubmatch(cell); match != nil {
		amount, err := strconv.ParseFloat(match[1], 64)
		return googlePublishedRate{first: amount / 1_000_000}, err == nil
	}
	match := googleDatedPrice.FindStringSubmatch(cell)
	if match == nil {
		return googlePublishedRate{}, false
	}
	end, err1 := time.Parse("January 2, 2006", match[2])
	start, err2 := time.Parse("January 2, 2006", match[4])
	if err1 != nil || err2 != nil || !end.AddDate(0, 0, 1).Equal(start) {
		return googlePublishedRate{}, false
	}
	first, err1 := strconv.ParseFloat(match[1], 64)
	second, err2 := strconv.ParseFloat(match[3], 64)
	return googlePublishedRate{first: first / 1_000_000, second: second / 1_000_000, changeDate: start}, err1 == nil && err2 == nil
}
