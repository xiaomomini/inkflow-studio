package outline

import (
	"strings"
	"testing"
)

func TestParseOutlineSixLines(t *testing.T) {
	text := `1|1|修表铺来了个怪客|主角发现怀表夹层里的旧单据
1|2|深夜的敲门声|神秘女子拿着同款怀表上门
2|1|旧单据上的地址|两人按地址找到废弃厂房
2|2|厂房里的账本|账本记录着二十年前的交易
3|1|账本最后一页|主角发现自己姓氏被划掉
3|2|追兵将至|门外传来熟悉的脚步声`

	entries, err := ParseOutline(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Fatalf("entries = %d, want 6", len(entries))
	}
	if entries[0].Volume != 1 || entries[0].Seq != 1 || entries[0].Title != "修表铺来了个怪客" || entries[0].Summary != "主角发现怀表夹层里的旧单据" {
		t.Fatalf("first entry = %+v", entries[0])
	}
	if entries[5].Volume != 3 || entries[5].Seq != 2 {
		t.Fatalf("last entry = %+v", entries[5])
	}
}

func TestParseOutlineSkipsFencesAndBlankLines(t *testing.T) {
	text := "```\n\n1|1|  雨夜来客  |  主角开门  \n   \n1|2|旧相片|背面写着日期\n```\n"

	entries, err := ParseOutline(text, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Title != "雨夜来客" || entries[0].Summary != "主角开门" {
		t.Fatalf("entry not trimmed: %+v", entries[0])
	}
}

func TestParseOutlineSkipsInvalidNumbers(t *testing.T) {
	text := `零|1|非法卷号|要点
1|零|非法章号|要点
-1|1|负数卷号|要点
1|0|零章号|要点
1|2|有效章节|有效要点
只有|三段|缺一段`

	entries, err := ParseOutline(text, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Volume != 1 || entries[0].Seq != 2 || entries[0].Title != "有效章节" {
		t.Fatalf("entry = %+v", entries[0])
	}
}

func TestParseOutlineRejectsTooFewValidLines(t *testing.T) {
	text := "1|1|第一章|要点一\n1|2|第二章|要点二"

	_, err := ParseOutline(text, 3, 10)
	if err == nil {
		t.Fatal("expected error for too few valid lines")
	}
	msg := err.Error()
	for _, want := range []string{"2", "1|1|第一章|要点一"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q does not contain %q", msg, want)
		}
	}

	_, err = ParseOutline("3|10|孤零零的一章|只有一行")
	if err == nil {
		t.Fatal("expected error for single line with large volume/seq")
	}
}
