package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"privacyctl/internal/native"
	"privacyctl/internal/pdfout"
)

const help = `privacyctl — 在本机扫描并遮盖 PDF、PNG、JPEG 中的敏感信息

  privacyctl scan [--dpi 200] <文件>
  privacyctl redact [--dpi 200] [--mask 页:x,y,w,h] [--manual-only] <原文件> <输出文件.pdf|.png|.txt>

scan 为每一页输出一行 JSON，只含页码、识别行数、命中类别和坐标。
--mask 可重复，页码从 1 开始，坐标从页面左上角起，按页面宽高归一化为 0 到 1。
自动模式遮盖身份证号、统一社会信用代码、姓名、地址、手机号、银行卡号、车牌号、证件/医保/保单/社交账号等敏感字段值及二维码/条形码，保留字段名称及周围文字。
--manual-only 仅应用手动框。
PNG 用于单页，TXT 用于将脱敏后的 OCR 正文交给大模型。输出文件已存在时会覆盖（不能与原文件相同）。
也兼容 -o <输出文件> <原文件> 写法。
`

type selection struct {
	page int
	box  native.Box
}

type selections []selection

func (s *selections) String() string { return fmt.Sprintf("%d", len(*s)) }

func (s *selections) Set(arg string) error {
	pageString, coordinates, ok := strings.Cut(arg, ":")
	page, err := strconv.Atoi(pageString)
	if !ok || err != nil || page < 1 {
		return errors.New("格式为 页:x,y,w,h，页码从 1 开始")
	}
	values := strings.Split(coordinates, ",")
	if len(values) != 4 {
		return errors.New("请提供 x,y,w,h 四个坐标")
	}
	var b native.Box
	for i, field := range []*float64{&b.X, &b.Y, &b.W, &b.H} {
		*field, err = strconv.ParseFloat(values[i], 64)
		if err != nil {
			return errors.New("坐标必须是 0 到 1 之间的数字")
		}
	}
	if !validBox(b) {
		return errors.New("矩形必须在页面内，宽高必须大于零")
	}
	*s = append(*s, selection{page: page, box: b})
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "privacyctl:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, err := io.WriteString(stdout, help)
		return err
	}
	command := args[0]
	if command != "scan" && command != "redact" {
		return errors.New("未知命令，可运行 privacyctl --help")
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, help) }
	dpi := fs.Int("dpi", 200, "PDF 渲染分辨率 (72–400)")
	var masks selections
	var output string
	var manual bool
	if command == "redact" {
		fs.StringVar(&output, "o", "", "输出文件路径（可选，默认使用第二个位置参数）")
		fs.Var(&masks, "mask", "额外遮盖的矩形")
		fs.BoolVar(&manual, "manual-only", false, "仅应用手动框")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *dpi < 72 || *dpi > 400 {
		return errors.New("--dpi 范围为 72–400")
	}
	var input string
	if command == "scan" {
		if fs.NArg() != 1 {
			return errors.New("需要一个输入文件；请把选项放在文件名前")
		}
		input = fs.Arg(0)
	} else {
		switch {
		case output != "" && fs.NArg() == 1:
			input = fs.Arg(0)
		case output == "" && fs.NArg() == 2:
			input = fs.Arg(0)
			output = fs.Arg(1)
		default:
			return errors.New("用法：privacyctl redact [选项] <原文件> <输出文件>（请把选项放在文件名前）")
		}
	}
	switch strings.ToLower(filepath.Ext(input)) {
	case ".pdf", ".png", ".jpeg", ".jpg":
	default:
		return errors.New("输入格式须为 PDF、PNG 或 JPEG")
	}
	format := strings.ToLower(filepath.Ext(output))
	if command == "redact" {
		if format != ".pdf" && format != ".png" && format != ".txt" {
			return errors.New("输出文件须为 .pdf、.png 或 .txt")
		}
		inInfo, err := os.Stat(input)
		if err != nil {
			return err
		}
		if outInfo, err := os.Stat(output); err == nil {
			if outInfo.IsDir() {
				return errors.New("输出路径是目录，请指定文件路径")
			}
			if os.SameFile(inInfo, outInfo) {
				return errors.New("输出文件不能与原文件相同")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if manual && (len(masks) == 0 || format == ".txt") {
			return errors.New("--manual-only 需要 --mask，支持输出 PDF 或 PNG")
		}
	}
	doc, err := native.Open(input, *dpi)
	if err != nil {
		return err
	}
	defer doc.Close()
	if format == ".png" && doc.Count() != 1 {
		return errors.New("多页文件请输出为 PDF 或 TXT")
	}
	for _, m := range masks {
		if m.page > doc.Count() {
			return fmt.Errorf("--mask 页码 %d 超出总页数 %d", m.page, doc.Count())
		}
	}

	var dst *os.File
	var pdf *pdfout.Writer
	if command == "redact" {
		dst, err = os.CreateTemp(filepath.Dir(output), ".privacyctl-*")
		if err != nil {
			return err
		}
		defer os.Remove(dst.Name())
		defer dst.Close()
		if format == ".pdf" {
			pdf, err = pdfout.New(dst)
			if err != nil {
				return err
			}
		}
	}

	encoder := json.NewEncoder(stdout)
	for i := 0; i < doc.Count(); i++ {
		img, width, height, err := doc.Page(i)
		if err != nil {
			return fmt.Errorf("第 %d 页：%w", i+1, err)
		}
		var obs []native.Observation
		if !manual {
			obs, err = native.Detect(img)
			if err != nil {
				return fmt.Errorf("第 %d 页识别失败：%w", i+1, err)
			}
		}
		lines, hits := analyzeNumbers(obs)
		barcodes := detectBarcodes(obs)
		var extra []region
		for _, m := range masks {
			if m.page == i+1 {
				b := m.box
				extra = append(extra, region{[]string{"manual"}, [4]float64{b.X, b.Y, b.W, b.H}})
			}
		}
		if command == "redact" && hits == 0 && len(barcodes) == 0 && len(extra) == 0 {
			fmt.Fprintf(stderr, "第 %d 页没有遮盖区域。\n", i+1)
		}
		if format == ".txt" {
			if i > 0 {
				if _, err := io.WriteString(dst, "\n\f\n"); err != nil {
					return err
				}
			}
			err = writeText(dst, lines, extra)
		} else {
			report, errLocate := locateNumbers(i+1, lines, barcodes, extra)
			if errLocate != nil {
				return fmt.Errorf("第 %d 页：%w", i+1, errLocate)
			}
			if command == "scan" {
				if err := encoder.Encode(report); err != nil {
					return err
				}
				continue
			}
			paint(img, report.Regions)
			if pdf != nil {
				err = pdf.AddPage(img, width, height)
			} else {
				err = png.Encode(dst, img)
			}
		}
		if err != nil {
			return fmt.Errorf("导出第 %d 页：%w", i+1, err)
		}
	}
	if command == "scan" {
		return nil
	}
	if pdf != nil {
		if err := pdf.Close(); err != nil {
			return err
		}
	}
	if err := dst.Close(); err != nil {
		return err
	}
	// Rename atomically publishes the completed file, allowing overwrite of an existing output.
	if err := os.Rename(dst.Name(), output); err != nil {
		return fmt.Errorf("无法写入输出文件：%w", err)
	}
	fmt.Fprintf(stderr, "已生成 %d 页脱敏副本，请复核后交给模型。\n", doc.Count())
	return nil
}
