package rules

import (
	"reflect"
	"testing"
)

type expected struct {
	line            int
	value, category string
}

func TestFindNumbers(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []expected
	}{
		{"fields and explanatory text", []string{
			"姓名：示例甲，可靠的联系电话：138-0000-0000（工作日）；住址：示例路 28 号",
			"公民身份号码：11010519491231002X，银行卡号：6222 0200 1234 5678，金额 200.50 元",
			"有效至 2030-05-10 性别 民族",
		}, []expected{{0, "示例甲", "name"}, {0, "138-0000-0000", "phone"}, {0, "示例路 28 号", "address"}, {1, "11010519491231002X", "citizen_id"}, {1, "6222 0200 1234 5678", "account"}}},
		{"two inline numbers with labels and punctuation", []string{"手机１３８００００００００，备选 010-87654321，价格 500"}, []expected{{0, "１３８００００００００", "phone"}, {0, "010-87654321", "phone"}}},
		{"fullwidth tabs and original Unicode byte offsets", []string{"📎漂亮的 手机：＋８６\t１３８　００００　００００；护照号：ＥＡ１２３４５６７，样例"}, []expected{{0, "＋８６\t１３８　００００　００００", "phone"}, {0, "ＥＡ１２３４５６７", "passport"}}},
		{"trailing and separate labels", []string{"姓名", "测试人", "收款银行卡号：", "1234567890012345，余额 500", "电话：", "", "7654321", "公民身份号码：", "622200199901010010", "手机号：", "13900111222"}, []expected{{1, "测试人", "name"}, {3, "1234567890012345", "account"}, {6, "7654321", "phone"}, {8, "622200199901010010", "citizen_id"}, {10, "13900111222", "phone"}}},
		{"citizen IDs are redacted", []string{"11010519491231002X", "138000199901010001", "622202199901010011", "622202990101001", "622202 19990101 0011", "公民身分證號碼：13800000000", "身份证：", "13800000000", "公民身份号码 １１０１０５１９４９１２３１００２０"}, []expected{
			{0, "11010519491231002X", "citizen_id"},
			{1, "138000199901010001", "citizen_id"},
			{2, "622202199901010011", "citizen_id"},
			{3, "622202990101001", "citizen_id"},
			{4, "622202 19990101 0011", "citizen_id"},
			{5, "13800000000", "citizen_id"},
			{7, "13800000000", "citizen_id"},
			{8, "１１０１０５１９４９１２３１００２０", "citizen_id"},
		}},
		{"medical receipt credit code and payer name", []string{
			"票据代码：12345678",
			"票据号码：0001234567",
			"交款人统一社会信用代码：310101********1234",
			"交款人统一社会信用代码：310101******水*0000",
			"交款人 张三",
			"交款人：",
			"李 四",
			"患者姓名：欧阳娜娜 性别：男",
			"统一社会信用代码：91310000123456789X",
			"医保编号：G12345678",
			"门诊号：0012345678",
			"医保类型：城镇职工基本医疗",
			"收款单位：示例医院 复核人：王五 收款人：赵六",
		}, []expected{
			{2, "310101********1234", "credit_code"},
			{3, "310101******水*0000", "credit_code"},
			{4, "张三", "name"},
			{6, "李 四", "name"},
			{7, "欧阳娜娜", "name"},
			{8, "91310000123456789X", "credit_code"},
			{9, "G12345678", "document_number"},
			{10, "0012345678", "document_number"},
			{12, "王五", "name"},
			{12, "赵六", "name"},
		}},
		{"empty name labels do not swallow adjacent headers", []string{
			"姓名： 性别：男",
			"交款人：",
			"票据号码：12345678",
			"联系人电话：13800000000",
			"姓名、性别、民族",
		}, []expected{
			{3, "13800000000", "phone"},
		}},
		{"unrelated numbers and email", []string{"材料 12345678901234，金额 1234.00，生于 2001年1月1日", "13800000000@example.com", "test+13800000000@example.com", "a13800000000b", "身份证号码、护照号、银行卡号、手机号"}, nil},
		{"amount that looks like an identifier", []string{"金额：13800000000.00，余额 4111111111111111", "应支付 13800000000 元；联系 13900000001"}, []expected{{1, "13900000001", "phone"}}},
		{"unlabelled card and explicit identifier", []string{"Visa 4111 1111 1111 1111；客户编号：A01234，最后一页"}, []expected{{0, "4111 1111 1111 1111", "account"}, {0, "A01234", "document_number"}}},
		{"id phone and account on one line", []string{"身份证：11010519900101001X 手机 +86 139 0000 0001 银行卡号 6217000000000012"}, []expected{{0, "11010519900101001X", "citizen_id"}, {0, "+86 139 0000 0001", "phone"}, {0, "6217000000000012", "account"}}},
		{"addresses with guardrails", []string{
			"家庭住址：北京市海淀区中关村大街1号 邮编：100080",
			"联系地址：上海市静安区南京西路100号；电话：13800000000",
			"收货地址：",
			"广东省深圳市南山区科技园A栋502",
			"Address: 123 Main St, Apt 4B",
			"IP地址：192.168.1.1 邮箱地址：a@example.com 查验地址：https://example.com",
			"住址：无",
		}, []expected{
			{0, "北京市海淀区中关村大街1号", "address"},
			{1, "上海市静安区南京西路100号", "address"},
			{1, "13800000000", "phone"},
			{3, "广东省深圳市南山区科技园A栋502", "address"},
			{4, "123 Main St, Apt 4B", "address"},
		}},
		{"contract party names and prose protection", []string{
			"甲方（出租方）：张三",
			"乙方(承租人)：李四",
			"委托人：王五 经办人：赵六",
			"甲方应当在每月5日前向乙方支付租金，乙方承担违约责任。",
			"甲方（出租方）：示例科技有限公司",
			"收款方：示例医院",
		}, []expected{
			{0, "张三", "name"},
			{1, "李四", "name"},
			{2, "王五", "name"},
			{2, "赵六", "name"},
		}},
		{"extended documents social accounts and plates", []string{
			"港澳通行证：C12345678 回乡证号：H87654321 台胞证：01234567",
			"保单号：P202600012345 体检号：TJ20260088",
			"车架号：LSVFA49J232000123 VIN: WBA3A5C50DF123456",
			"微信号：mad_coder QQ：12345678 QQ号87654321",
			"微信支付 25元 QQ音乐",
			"车辆 沪A·12345，新能源 京AD12345，挂车 粤B 88888，苏E01234F，车牌沪B67890",
			"北京A12345 南京B12345",
		}, []expected{
			{0, "C12345678", "document_number"},
			{0, "H87654321", "document_number"},
			{0, "01234567", "document_number"},
			{1, "P202600012345", "document_number"},
			{1, "TJ20260088", "document_number"},
			{2, "LSVFA49J232000123", "document_number"},
			{2, "WBA3A5C50DF123456", "document_number"},
			{3, "mad_coder", "social_account"},
			{3, "12345678", "social_account"},
			{3, "87654321", "social_account"},
			{5, "沪A·12345", "plate"},
			{5, "京AD12345", "plate"},
			{5, "粤B 88888", "plate"},
			{5, "苏E01234F", "plate"},
			{5, "沪B67890", "plate"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches := FindNumbers(tt.lines)
			var got []expected
			for i, row := range matches {
				lastEnd := 0
				for _, m := range row {
					if m.Start < lastEnd || m.End <= m.Start || m.End > len(tt.lines[i]) {
						t.Fatalf("invalid span %v in %q", m, tt.lines[i])
					}
					got = append(got, expected{i, tt.lines[i][m.Start:m.End], m.Category})
					lastEnd = m.End
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}
