package rules

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// [Start, End) identifies a substring of the original UTF-8 OCR string.
type Match struct {
	Start, End int
	Category   string
}

type field struct {
	category       string
	label          *regexp.Regexp
	value          *regexp.Regexp
	requireSep     bool
	isAddress      bool
}

const (
	mobile   = `(?:\+?86[ -]?)?1[3-9][0-9][ -]?[0-9]{4}[ -]?[0-9]{4}`
	landline = `(?:\(0[1-9][0-9]{1,2}\)|0[1-9][0-9]{1,2})[ -]?[1-9][0-9]{6,7}`
	grouped  = `(?:[0-9]{4}[ -]){2,5}[0-9]{2,4}`
	phone    = mobile + "|" + landline
	account  = grouped + `|[0-9]{6,30}`
	citizen  = `(?i)[1-9](?:[ -]?[0-9]){5}[ -]?(?:1[ -]?[89]|2[ -]?0)(?:[ -]?[0-9]){9}[ -]?[0-9x]|[1-9](?:[ -]?[0-9]){7}[ -]?[01][ -]?[0-9][ -]?[0-3][ -]?[0-9](?:[ -]?[0-9]){3}`
	platePat = `[京津沪渝冀豫云辽黑湘皖鲁新苏浙赣鄂桂甘晋蒙陕吉闽贵粤青藏川宁琼][A-HJ-NP-Z][·•\- ]?(?:[DF][A-HJ-NP-Z0-9][0-9]{4}|[0-9]{5}[DF]|[A-HJ-NP-Z0-9]{4}[A-HJ-NP-Z0-9挂学警港澳])`
)

var (
	citizenNumber     = regexp.MustCompile(citizen)
	emailAddress      = regexp.MustCompile(`(?i)[a-z0-9._%+-]+\s*@\s*[a-z0-9.-]+\.[a-z]{2,}`)
	amount            = regexp.MustCompile(`(?i)(?:(?:金额|金額|余额|餘額|价格|價格|总价|總價|amount|balance|price)\s*[:=]?\s*|[¥￥$€£]\s*)[0-9]+(?:[.,][0-9]+)*|[0-9]+(?:[.,][0-9]+)*\s*(?:元|美元|欧元|港币|港幣)`)
	barePhone         = regexp.MustCompile(phone)
	bareCard          = regexp.MustCompile(grouped + `|[0-9]{13,19}`)
	barePlate         = regexp.MustCompile(platePat)
	inlineNextLabel   = regexp.MustCompile(`\s+[\p{Han}A-Za-z]{2,10}\s*:`)
	onlyDigits        = strings.NewReplacer(" ", "", "-", "")
)

// These field labels and phone shapes are adapted from Local Privacy Workbench
// (652bb947, Apache-2.0). A label only guides the search for its value.
var fields = []field{
	{category: "credit_code", label: regexp.MustCompile(`(?:交款人|付款人|收款人|购方|销方|纳税人)?(?:统一)?社会信用代码|纳税人识别号`), value: regexp.MustCompile(`(?i)^(?:[0-9a-z*](?:[ -]?[0-9a-z*?]){14,20}|[0-9a-z]{4,8}\*[^\s,:;，。；：]{2,12}[0-9a-zx*?]{2,6})`)},
	{category: "citizen_id", label: regexp.MustCompile(`(?i)(?:公\s*民\s*)?身\s*[份分]\s*[证證]?\s*(?:[号號]\s*[码碼]?)?|\b(?:national\s+id|identity\s+card)(?:\s+(?:no\.?|number))?\b`), value: regexp.MustCompile(`(?i)^(?:[0-9*](?:[ -]?[0-9*]){9,19}[ -]?[0-9x*?]|[0-9]{4,8}\*[^\s,:;，。；：]{2,12}[0-9x*?]{2,6})`)},
	{category: "phone", label: regexp.MustCompile(`(?i)手机(?:[号號][码碼]?)?|手機(?:號碼?)?|[电電][话話](?:[号號][码碼]?)?|座[机機]|\b(?:tel(?:ephone)?\.?|phone|mobile)(?:\s+(?:number|no\.?))?\b`), value: regexp.MustCompile(`^(?:` + phone + `|[1-9][0-9]{6,7})`)},
	{category: "account", label: regexp.MustCompile(`(?i)(?:[银銀]行\s*)?(?:[卡账帳帐][号號](?:[码碼])?|[账帳帐][户戶][号號](?:[码碼])?)|[银銀]行卡|\b(?:bank\s+account|(?:credit|debit)\s+card|card\s+number)(?:\s+(?:number|no\.?))?\b`), value: regexp.MustCompile(`^(?:` + account + `)`)},
	{category: "passport", label: regexp.MustCompile(`(?i)[护護]\s*照(?:\s*[号號]\s*[码碼]?)?|\bpassport(?:\s+(?:no\.?|number))?\b`), value: regexp.MustCompile(`(?i)^(?:[a-z]{1,2}[0-9]{6,9}|[0-9]{6,12})`)},
	{category: "document_number", label: regexp.MustCompile(`(?i)(?:[证證]件|[驾駕][驶駛][证證]|医保卡?|社保卡?|病[历歷]|门诊|門診|住院|就诊|就診|体检|體檢|检验|檢驗|标本|標本|保单|保單|[会會][员員]|客[户戶])(?:[编編][号號]|[号號][码碼]?)|(?:港澳(?:居民)?(?:来往内地)?通行证|回乡证|台胞证|台湾(?:居民)?(?:来往大陆)?通行证|(?:港澳台|外国人永久)?居[住留]证)(?:[号號][码碼]?)?|(?:车架|車架)(?:[编編]?[号號][码碼]?)|车辆识别代号|\bvin\b`), value: regexp.MustCompile(`(?i)^[a-z]{0,8}[0-9*][a-z0-9*]*(?:-[a-z0-9*]+)*`)},
	{category: "social_account", label: regexp.MustCompile(`(?i)微信(?:[号號]|id)|\bwechat(?:\s*id)?\b`), value: regexp.MustCompile(`(?i)^[a-z][a-z0-9_-]{5,19}`)},
	{category: "social_account", label: regexp.MustCompile(`(?i)\bqq(?:[号號][码碼]?)\b`), value: regexp.MustCompile(`^[1-9][0-9]{4,11}`)},
	{category: "social_account", label: regexp.MustCompile(`(?i)\bqq\b`), value: regexp.MustCompile(`^[1-9][0-9]{4,11}`), requireSep: true},
	{category: "plate", label: regexp.MustCompile(`(?:车牌|車牌|号牌|號牌)(?:[号號][码碼]?)?`), value: regexp.MustCompile(`^` + platePat)},
	{category: "address", label: regexp.MustCompile(`(?i)(?:家庭|联系|聯繫|通信|通讯|通訊|户籍|戶籍|常住|现|現|居住|收货|收貨|寄件|收件|办公|辦公|单位|單位|公司|注册|註冊|房屋)?(?:住\s*址|地\s*址)|\b(?:home\s+|mailing\s+|residential\s+|billing\s+|shipping\s+)?address\b`), value: regexp.MustCompile(`^[^;；\r\n]+`), isAddress: true},
	{category: "name", label: regexp.MustCompile(`(?i)(?:(?:患者|病人|就诊人|投保人|被保险人|持卡人|申请人|客户|员工|用户)?姓\s*名|交款人|付款人|收款人|复核人|开票人|就诊人|持卡人|联系人|收件人|寄件人|投保人|被保险人|申请人|法定代表人|受检人|经办人|签字人|签署人|担保人|保证人|受益人|(?:账[户戶]|开[户戶])?户名|\b(?:full\s+|patient\s+)?name\b)(?:\s*\([^()]{1,12}\))?`), value: regexp.MustCompile(`^(?:[\p{Han}]{2,6}(?:[·•][\p{Han}]{1,6}){0,2}|[\p{Han}] +[\p{Han}]|[A-Za-z][A-Za-z'.-]*(?: [A-Za-z][A-Za-z'.-]*){0,3})`)},
	{category: "name", label: regexp.MustCompile(`(?:甲方|乙方|丙方|出租方|出租人|承租方|承租人|委托方|委托人|受托方|受托人|买方|买受人|卖方|出卖人|发包方|承包方)(?:\s*\([^()]{1,12}\))?`), value: regexp.MustCompile(`^(?:[\p{Han}]{2,6}(?:[·•][\p{Han}]{1,6}){0,2}|[\p{Han}] +[\p{Han}]|[A-Za-z][A-Za-z'.-]*(?: [A-Za-z][A-Za-z'.-]*){0,3})`), requireSep: true},
}

var nameLabelBlockedSuffixes = []string{
	"统一", "社会", "信用", "代码", "证件", "身份", "账号", "账户", "卡号",
	"电话", "手机", "地址", "住址", "开户", "银行", "编号", "号码", "类型",
	"信息", "单位", "名称", "称", "签字", "签名", "盖章", "代表",
}

var nameBlockedOrgSuffixes = []string{
	"公司", "集团", "中心", "医院", "学校", "银行", "政府", "部门",
	"学院", "大学", "事务所", "研究院", "委员会", "有限",
}

var addressBlockedPrefixes = []string{
	"ip", "mac", "email", "mail", "web", "url", "http",
	"邮箱", "电子邮箱", "邮件", "网站", "网页", "网络", "服务器", "查验", "回调", "接口", "链接", "下载",
}

var addressBlockedValues = map[string]bool{
	"无": true, "未知": true, "暂无": true, "同上": true, "不详": true, "详见附件": true,
	"none": true, "n/a": true, "na": true,
}

var nameBlockedValues = map[string]bool{
	"性别": true, "民族": true, "年龄": true, "出生": true, "住址": true, "地址": true,
	"电话": true, "手机": true, "身份证": true, "公民": true, "票据": true, "开票": true,
	"收款": true, "交款": true, "付款": true, "复核": true, "金额": true, "合计": true,
	"日期": true, "时间": true, "科室": true, "病区": true, "床号": true, "医保": true,
	"统筹": true, "自付": true, "自费": true, "项目": true, "名称": true, "数量": true,
	"单价": true, "规格": true, "单位": true, "备注": true, "校验": true, "代码": true,
	"号码": true, "编号": true, "类型": true, "状态": true, "其他": true, "无": true,
	"未知": true, "个人": true, "现金": true, "银行": true, "账号": true, "账户": true,
	"卡号": true, "统一": true, "社会": true, "信用": true, "纳税": true, "医院": true,
	"门诊": true, "住院": true, "急诊": true, "社保": true, "医疗": true, "男": true,
	"女": true, "汉": true, "汉族": true, "甲方": true, "乙方": true, "丙方": true,
	"出租方": true, "承租方": true, "委托方": true, "受托方": true, "买方": true, "卖方": true,
	"date": true, "time": true, "gender": true, "sex": true, "age": true,
	"address": true, "phone": true, "mobile": true, "email": true, "id": true,
	"no": true, "number": true, "amount": true, "total": true, "type": true,
	"status": true, "none": true, "n/a": true,
}

var nameBlockedPrefixes = []string{
	"票据", "开票", "医保", "统一", "社会", "信用", "身份", "银行", "联系",
	"出生", "有效", "收费", "医疗", "门诊", "住院", "检查", "诊断",
}

func plausibleName(text string, start, end int) bool {
	val := strings.TrimSpace(text[start:end])
	if val == "" {
		return false
	}
	after := strings.TrimLeft(text[end:], " ")
	if strings.HasPrefix(after, ":") {
		return false
	}
	if !isASCIIWord(val) && end < len(text) {
		// Must not cut into a longer Han word (e.g. an organization name or prose sentence).
		r, _ := utf8.DecodeRuneInString(text[end:])
		if unicode.Is(unicode.Han, r) {
			return false
		}
	}
	lower := strings.ToLower(val)
	if nameBlockedValues[lower] {
		return false
	}
	for _, p := range nameBlockedPrefixes {
		if strings.HasPrefix(val, p) {
			return false
		}
	}
	for _, s := range nameBlockedOrgSuffixes {
		if strings.HasSuffix(val, s) {
			return false
		}
	}
	return true
}

func hasBlockedAddressPrefix(beforeLabel string) bool {
	trimmed := strings.ToLower(strings.TrimRight(beforeLabel, " "))
	for _, p := range addressBlockedPrefixes {
		if strings.HasSuffix(trimmed, p) {
			return true
		}
	}
	return false
}

func trimAddressSpan(text string, start, end int) (int, bool) {
	seg := text[start:end]
	if loc := inlineNextLabel.FindStringIndex(seg); loc != nil {
		seg = seg[:loc[0]]
	}
	seg = strings.TrimRight(seg, " ,，。、")
	if seg == "" {
		return start, false
	}
	lower := strings.ToLower(seg)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "www.") {
		return start, false
	}
	if addressBlockedValues[lower] {
		return start, false
	}
	if strings.HasPrefix(strings.TrimLeft(text[start+len(seg):], " "), ":") {
		return start, false
	}
	if utf8.RuneCountInString(seg) < 4 {
		return start, false
	}
	return start + len(seg), true
}

func plausiblePlate(value string) bool {
	digits := 0
	for i := 0; i < len(value); i++ {
		if value[i] >= '0' && value[i] <= '9' {
			digits++
		}
	}
	return digits >= 2
}

func precededByHan(text string, start int) bool {
	if start <= 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(text[:start])
	return unicode.Is(unicode.Han, r)
}

func isASCIIWord(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func hasBlockedNameLabelSuffix(afterLabel string) bool {
	for _, s := range nameLabelBlockedSuffixes {
		if strings.HasPrefix(afterLabel, s) {
			return true
		}
	}
	return false
}

// Matching uses normalized width and spacing, but Vision and TXT export use the
// source string. Each normalized byte maps back to its original rune boundary.
func normalize(line string) (string, []int) {
	var normalized strings.Builder
	offsets := make([]int, 0, len(line)+1)
	for index, r := range line {
		switch {
		case r >= '！' && r <= '～':
			r -= 0xfee0
		case unicode.IsSpace(r):
			r = ' '
		case r == '‐' || r == '‑' || r == '–':
			r = '-'
		}
		normalized.WriteRune(r)
		for i := 0; i < utf8.RuneLen(r); i++ {
			offsets = append(offsets, index)
		}
	}
	return normalized.String(), append(offsets, len(line))
}

func wordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b == '_'
}

func bounded(text string, start, end int) bool {
	return (start == 0 || !wordByte(text[start-1])) && (end == len(text) || !wordByte(text[end]))
}

func plausibleCard(value string) bool {
	digits := onlyDigits.Replace(value)
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	// UnionPay includes cards without a Luhn check. Other familiar networks
	// must pass Luhn before an unlabelled digit sequence is treated as a card.
	if strings.HasPrefix(digits, "62") {
		return true
	}
	if !strings.Contains("3456", digits[:1]) {
		return false
	}
	sum := 0
	for i, b := range []byte(digits) {
		v := int(b - '0')
		if (len(digits)-i)%2 == 0 {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
	}
	return sum%10 == 0
}

func FindNumbers(lines []string) [][]Match {
	result := make([][]Match, len(lines))
	var carry *field
	for i, line := range lines {
		text, source := normalize(line)
		if strings.TrimSpace(text) == "" {
			continue
		}
		var candidates []Match
		var protected []Match
		for _, pattern := range []*regexp.Regexp{emailAddress, amount} {
			for _, span := range pattern.FindAllStringIndex(text, -1) {
				if bounded(text, span[0], span[1]) {
					protected = append(protected, Match{Start: span[0], End: span[1]})
				}
			}
		}
		previous := carry
		carry = nil
		matchValue := func(f *field, pos int, fromCarry bool) {
			tail := strings.TrimLeft(text[pos:], " :#.")
			if tail == "" {
				carry = f
				return
			}
			if f.requireSep && !fromCarry && len(tail) == len(text[pos:]) {
				return
			}
			start := len(text) - len(tail)
			span := f.value.FindStringIndex(tail)
			if span == nil {
				return
			}
			end := start + span[1]
			if f.isAddress {
				var ok bool
				end, ok = trimAddressSpan(text, start, end)
				if !ok {
					return
				}
			} else if end < len(text) && wordByte(text[end]) {
				return
			}
			if f.category == "name" && !plausibleName(text, start, end) {
				return
			}
			if f.category == "plate" && !plausiblePlate(text[start:end]) {
				return
			}
			item := Match{start, end, f.category}
			if f.category == "" {
				protected = append(protected, item)
			} else {
				candidates = append(candidates, item)
			}
		}
		if previous != nil {
			matchValue(previous, 0, true)
		}
		var otherLabels [][2]int
		for j := range fields {
			f := &fields[j]
			if f.category == "name" {
				continue
			}
			for _, label := range f.label.FindAllStringIndex(text, -1) {
				if f.isAddress && hasBlockedAddressPrefix(text[:label[0]]) {
					continue
				}
				otherLabels = append(otherLabels, [2]int{label[0], label[1]})
				matchValue(f, label[1], false)
			}
		}
		for j := range fields {
			f := &fields[j]
			if f.category != "name" {
				continue
			}
			for _, label := range f.label.FindAllStringIndex(text, -1) {
				overlapped := false
				for _, other := range otherLabels {
					if label[0] < other[1] && other[0] < label[1] {
						overlapped = true
						break
					}
				}
				if overlapped || hasBlockedNameLabelSuffix(text[label[1]:]) {
					continue
				}
				matchValue(f, label[1], false)
			}
		}
		for _, span := range citizenNumber.FindAllStringIndex(text, -1) {
			if bounded(text, span[0], span[1]) {
				candidates = append(candidates, Match{span[0], span[1], "citizen_id"})
			}
		}
		for _, span := range barePhone.FindAllStringIndex(text, -1) {
			if bounded(text, span[0], span[1]) {
				candidates = append(candidates, Match{span[0], span[1], "phone"})
			}
		}
		for _, span := range bareCard.FindAllStringIndex(text, -1) {
			if bounded(text, span[0], span[1]) && plausibleCard(text[span[0]:span[1]]) {
				candidates = append(candidates, Match{span[0], span[1], "account"})
			}
		}
		for _, span := range barePlate.FindAllStringIndex(text, -1) {
			if bounded(text, span[0], span[1]) && !precededByHan(text, span[0]) && plausiblePlate(text[span[0]:span[1]]) {
				candidates = append(candidates, Match{span[0], span[1], "plate"})
			}
		}
		sort.SliceStable(candidates, func(a, b int) bool {
			if candidates[a].Start == candidates[b].Start {
				return candidates[a].End > candidates[b].End
			}
			return candidates[a].Start < candidates[b].Start
		})
		lastEnd := 0
		for _, m := range candidates {
			if m.Start < lastEnd {
				continue
			}
			skip := false
			for _, p := range protected {
				if m.Start < p.End && p.Start < m.End {
					skip = true
					break
				}
			}
			if !skip {
				lastEnd = m.End
				result[i] = append(result[i], Match{source[m.Start], source[m.End], m.Category})
			}
		}
	}
	return result
}
