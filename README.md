# privacyctl

在 Mac 上局部遮盖身份证号、统一社会信用代码、姓名、手机号、银行卡号等敏感字段值的 Go 命令行工具。保留字段名称、金额、日期和周围描述文字。支持普通 PDF、扫描 PDF、单张 PNG 和 JPEG。可以输出保留页面外观的图片型 PDF、单页 PNG，或供大模型读取的脱敏 OCR 纯文本。

## 运行

在项目根目录使用已编译的 Apple Silicon 版本：

```sh
./bin/privacyctl --help
./bin/privacyctl scan "原件.pdf"
./bin/privacyctl redact "原件.pdf" "脱敏副本.pdf"
./bin/privacyctl redact "原件.pdf" "模型输入.txt"
./bin/privacyctl redact "证件.jpg" "证件副本.png"
```

把选项放在输入文件名前。输出路径支持覆盖已有文件（但不能与原文件相同），同时也兼容旧的 `-o <输出文件> <原文件>` 写法。导出的文件名也会被接收方看到，可以用“模型输入”等通用名称。

## 补框和复核

`scan` 向标准输出逐页写入 JSON，每页含 `page`、`text_lines` 和 `regions`。每个命中区给出类别和 `rect`，不打印 OCR 原文。四个数字依次为左上角横坐标、纵坐标、宽度和高度，均为相对页面的比例。可以把结果重定向给自己的脚本。

```sh
./bin/privacyctl redact --mask '1:0.65,0.15,0.27,0.52' "证件.jpg" "证件副本.png"
```

上例在第 1 页额外遮盖一个矩形，从距左边 65%、距顶边 15% 的位置开始，宽为页面的 27%、高为页面的 52%。坐标仅演示格式，请按自己的图片调整。`--mask` 可重复。需要完全手工指定遮盖区域时，可添加 `--manual-only` 并输出 PDF 或 PNG。手动模式只遮盖指定位置，各页的其他内容仍会显示。

自动模式在本机用 Apple Vision 识别文字，再定位敏感字段的字符范围。中国居民身份证号（含末位 X 及星号掩码）、统一社会信用代码/纳税人识别号、带标签的姓名（如姓名、交款人、患者姓名、复核人、收款人等）、医保编号/社保编号/门诊号/住院号/病历号、手机号、座机号、银行卡或银行账号、护照号及匹配规则的其他证件号码均可命中。字段名称、日期、金额、头像及二维码均按原样保留。示例：

| 输入 | TXT 输出 |
| --- | --- |
| 加急联系：13800138000，费用50元 | 加急联系：[phone]，费用50元 |
| 公民身份号码 11010519491231002X | 公民身份号码 [citizen_id] |
| 交款人统一社会信用代码：310101********1234 | 交款人统一社会信用代码：[credit_code] |
| 交款人 张三 | 交款人 [name] |
| 医保编号：G12345678 | 医保编号：[document_number] |

PDF 和 PNG 把号码所在区域涂黑，TXT 只将命中的号码替换为类别标签，其他文字来自 OCR。低清图片可能出现识别错误。图片中若已识别到号码但无法可靠定位其边界，图像导出会提示所在页，可手动指定范围或改用 TXT。显式添加的手动矩形独立生效，TXT 中与手动矩形相交的文字行仍替换为 `[manual]`。

## 运行与存储

- 单个二进制，通过 cgo 调用 macOS 自带的 PDFKit、Core Graphics、Image I/O 和 Vision。运行时无需 Python、Poppler、服务器、账户或云模型。
- 原件只读，逐页在内存中处理。应用不建立原件副本、任务数据库或可逆的原文对照表。PDF 由打码后的像素重新生成，不复制原来的文字层、附件或元数据。PDFKit 绘出的可见批注会成为像素，交互表单和数字签名不会保留其原有功能。
- 输出先写入目标目录内权限为 `0600` 的临时文件，完成后通过原子重命名发布到目标路径（已存在则覆盖，但禁止覆盖原文件）。正常结束和返回错误时会清理临时文件；进程被强制终止时，目标目录可能留下 `.privacyctl-*` 的部分输出。
- PDF 默认渲染为 200 DPI，可用 `--dpi 300` 识别小字。允许 72–400 DPI；单页像素总数上限为 48 × 1024²，单边上限为 32768 像素。需密码打开的 PDF 和多帧图片暂不支持。自动模式需要可访问系统 Vision 服务；如果识别出错，命令返回非零状态且不发布输出。

## 从源码构建

在 macOS 上安装 Go 1.22+ 和 Xcode Command Line Tools，然后运行：

```sh
GO111MODULE=on CGO_ENABLED=1 go build -trimpath -o bin/privacyctl .
GO111MODULE=on CGO_ENABLED=1 go test ./...
```

本项目没有第三方 Go 模块。Linux 和 Windows 上尚无原生识别后端。

## 来源

按 Apache-2.0 许可移植了 [Local Privacy Workbench](https://github.com/zhangjiong-dev/local-privacy-workbench/tree/652bb94726d93b8a93ebf641a1e3db4ec93b4fa6) 的部分字段规则和 Apple Vision OCR 处理逻辑，保留了 [LICENSE](LICENSE) 和 [NOTICE](NOTICE)。CLI、无需留存输入的处理流程及图片型 PDF 写入器为本项目实现。
