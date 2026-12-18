# printcmd

打印机指令：把一份“要打印什么”的描述写成标签打印机的 ZPL II、TSPL/TSPL2、EPL2 与小票打印机的 ESC/POS，并把这几种语言的指令数据画成图片给用户看打印预览。每个操作收一批与一组选项，按顺序给出每一项的结果：写不成、画不出是正常的结果（`valid: false` 与发现的问题 `problems`，每个问题指出是第几个元素或块），错误只用于整个请求无法处理的情况（语言不收的编码、代码页表里放了多字节编码）。`problems` 的取值会增多，调用方遇到不认识的值，按“因别的原因写不成或画不出”处理。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。改了契约后跑 `go generate ./gen/...`，再 `go mod tidy`：骨架没有操作，`gen/` 不引用 `github.com/go-faster/errors` 与 `github.com/go-faster/jx`，它们在 `go.mod` 里是 `// indirect`；第一个操作生成后 `gen/` 直接引用它们，`go mod tidy` 把它们改成直接依赖，不提交这一步 gearcheck 的整洁检查就失败。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项（`a_text:a` 把用例的 `a_text` 放进那一项的 `a`；只写一个不带 `:` 的字段时，那一项就是这个字段的值本身），其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。`note` 是用例的说明，不参与比较。用例里的数读成 `json.Number`，保留原文（`1.10` 不变成 `1.1`）原样发出；结果与用例按数值精确比、不按写法（`1.1` 等于 `1.10`，超出 float64 精度的整数也分得开）——读与比只在 `internal/casejson`，`gear_test.go` 与 `bench/` 都用它。同一组 `params` 的用例合成一批发出，超过契约里那个字段的 `maxItems` 时分成几批。
- Go：`github.com/ZhijieGears/printcmd`；`printcmd.New(数据目录, 配置)` 实现生成的 `gen.Handler`，`Open`、`Handler`、`Manifest` 与 `New` 的签名每个 Gear 都一样（没有数据的也收数据目录、不用它；gearcheck 核对），launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-printcmd serve --socket PATH` 或 `--port N`，有数据时加 `--data DIR`，有模型时加 `--models DIR`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 每个期望值写明出处（launchpad `docs/platform/gears.md` 2.4 节）：每个用例的 `source` 是外部出处的网址（`https://…`：法规或官方的例题、官方计算器的输出、标准的测试向量），或 `reference`（`tests/make/` 的参照实现算出、或 `tests/sources/` 下存的参照输出，两者至少有一个）；实现回显的字段（例如所用规则的版本）列在文件的 `echo` 里，不参与比较；结果里嵌套的字段写成路径（`symbols.position`，经过列表时对每一项）。`TestCaseSources` 查每个用例都写了。
- 要靠构建标签才编进来的部分（默认不该编进来的：要专利许可的编解码，例如 image 的 `heic`；要 C 库的）：标签写进 `gear.yaml` 的 `build_tags`。用例里写 `without: {<标签>: {<字段>: <没编进它时的期望值>, …}}`，值为 `null` 的字段那时不出现；带这个标签编译的测试文件里写 `func init() { casejson.Built["<标签>"] = true }`。`gear_test.go` 与 `bench/cases` 读用例时按这次编进了哪些换上对应的期望值。gearcheck 核对代码里用到的标签（`//go:build` 与 `casejson.Built` 的键）正是 `build_tags` 声明的，并对每个标签多跑一轮 lint 与测试（devkit 的 README），Gear 自己不写再跑一遍测试的代码；标签要 C 库时，`ci.yml` 给 `go-gear.yml` 加 `apt-packages: <Ubuntu 包名>`。
- `tests/make/`：程序生成的用例的生成器与参照实现，一个 Go 的 `main` 包：`go run ./tests/make <目录>` 把它生成的文件按在 `tests/` 下的相对路径（`cases/<操作>.json`、`sources/…`）写进那个目录；`TestGeneratedCasesAreCurrent` 重新生成、逐字节比提交的文件，CI 里随测试一起跑；它不能导入被测的实现（模块里只许 `internal/casejson`），否则写进去的是实现回显。改了生成器后跑 `go run ./tests/make tests` 再提交。没有 `tests/make/` 时这项不跑。
- 加载单位（数据包、原始文件、模型与从代码或数据建出来的东西）在 `New` 里登记进 `gearkit.Units`，默认启动时加载，配置的 `lazy` 改成第一次用到时（只由项目选）。测试在启动时加载的方式下跑全部用例；懒加载只验证两件事（launchpad `docs/platform/performance.md` 第 2 节）：`gear_test.go` 的 `unitCase` 给每个单位指定一条用到它的用例（文件与 `note`），`TestLazyUnitsLoadOnFirstUse` 在全懒的 Gear 上跑它，再让 8 个请求同时第一次用到它；CI 带 `-race`（`ci.yml` 的 `race: true`）。数据包与原始文件的构建程序在 `data/`：`go run ./data/build`（用法见 gearkit 的 README）。
- 测试用发布了的数据包，不在每次运行时重建数据或重新生成表：要从代码或来源建出来的，缓存在临时目录之外、以输入的哈希为键；生成的文件是不是最新的，只在 `TestGeneratedCasesAreCurrent` 里比一次（calendar 的整套测试由此从 28.9 s 降到 1.8 s）。
- 比较分配次数的测试在 `-race` 下数不准（竞态检测时 `sync.Pool` 随机丢掉放回的对象）：这项比较放进一对文件，`//go:build !race` 的那份比，`//go:build race` 的那份只跳过这一项，其余照常跑。

## 标签（generateLabel）

- 一张标签是标签的宽、长（点）与一组元素，元素的 `x`、`y` 是它左上角的点；点按请求的 `dpi`（203、300、600 dpi 是每毫米 8、12、24 点）。结果是这张标签的整个打印作业，以 base64 的字节给出，原样发给打印机。
- 旋转用各语言自己的参数：ZPL 的 `^FO` 是旋转后的元素左上角，TSPL 与 EPL 绕 `x`、`y` 转；预览（render）画出的就是打印机会打的位置。
- 文字的编码：ZPL 一律 UTF-8（`^CI28`），`^`、`~`、`_` 与控制字符经 `^FH` 写成十六进制；TSPL 按 `encoding` 写 `CODEPAGE`（默认 UTF-8），双引号写成 `\["]`；EPL 按 `encoding` 写 `I` 命令的代码页（默认 437），亚洲的 gbk、big5、shift_jis、euc-kr 用字体 8 的双字节字符。编码里没有的字符默认报 `unencodable`，`unencodable: replace` 时写成“?”。
- 字体：打印机内置的字体只有拉丁、希腊、西里尔字母；文字里有别的文字（汉字、假名、谚文、泰文等）而没给 `font`（打印机上的字体名，例如 ZPL 的 `E:SIMSUN.TTF`、TSPL 的 `TSS24.BF2`）时报 `font_required`——Gear 不知道打印机装了哪些字体，宁可说出来。EPL 的亚洲编码默认用字体 8。阿拉伯文、希伯来文暂不写（`script`）：打印机按到达的顺序画字符，从右到左的文字要先重排与连写，这件事归还没建的“字体与多语言排版”共用库。
- 大小：ZPL 的字体高宽直接是点；TSPL 的字体 0 与 *.TTF 换算成磅（1/72 英寸），点阵字体 1 至 8 换算成倍数；EPL 在字体 1 至 5 里挑高度最接近、倍数最小的。EPL 没有文字块，`block_width` 由这里按固定字距断行，一行一条 `A`。
- 条码由打印机画（ZPL `^B*`、TSPL `BARCODE`、EPL `B`）：EAN 与 UPC 收带或不带校验位的数字（带时核对、发出时去掉，打印机自己加），Code 39 只收它的 43 个字符，ITF 收偶数位数字，Codabar 收两头带起止符 A 至 D 的数据，GS1-128 收带括号的 AI 数据（ZPL 用模式 D；TSPL 用 `128M` 与 `!105`、`!102`；EPL 手册没写 `1E` 的数据写法，报 `unsupported`）。二维码的数据按 UTF-8 写。
- 语言没有的元素或选项报 `unsupported`（EPL 没有椭圆，ZPL 的 QR 不能旋转，TSPL 与 EPL 的 PDF417 模块宽 2 至 9 点）。

## 小票（generateReceipt）

- 一张小票是从上到下的块：文字（对齐、加粗、下划线、字体 A 或 B、倍宽倍高、反白，按行宽断行）、按列排的行、走纸、打印机画的一维码与 QR、光栅图、切纸、钱箱脉冲。以 `ESC @` 开头，命令只在设置变了时写。
- 行宽按字体 A 的列数（`columns`，80 mm 纸 48 列，58 mm 纸 32 列）；字体 A 12 点宽、B 9 点宽、东亚宽字符（UAX #11 的 W 与 F）24 点宽，乘宽度倍数。
- 文字逐字符写：先看当前的代码页表，装不下就按 `code_tables` 的顺序找第一个装得下的、写 `ESC t n` 切过去；默认是 Epson 的表号，西欧在前（契约写着全部）。代码页表里都没有的字符，打印机有多字节编码（`multibyte`）时进汉字模式（`FS &`，离开是 `FS .`）写 GB 18030、Big5、Shift JIS（另写 `FS C 1`）或 EUC-KR；`utf-8` 时整张小票用 `FS ( C` 选 UTF-8。整个字符不在表里的，试它的规范分解（越南文 windows-1258 写“ê”加组合的下点）。
- 不在 Gear 里的：打印机档案（哪个型号有哪些代码页表）由调用方按打印机给 `code_tables`；escpos-printer-db（CC-BY-4.0）有各厂商的表号，以后要内置时做成数据包。

## 预览（render）

- 每个值是一份指令数据，每张标签（ZPL 的一个格式、TSPL 的一个 `PRINT`、EPL 的一个 `P`）或一张小票画成一张 1 位 PNG，一个点一个像素。页面大小取数据里写的（ZPL `^PW` `^LL`、TSPL `SIZE`、EPL `q` `Q`），没有时取请求的（默认 4×6 英寸；小票 72 mm 的打印宽度）；`^PQ` 的份数只画一张；一份数据最多 100 张。
- 渲染器是 labelize 1.13.0（Rust，MIT），编成 WebAssembly 的数据文件 `labelize.wasm`，由 wazero 在进程内运行（`labelize/`）。它不进 Git，照数据包发布：配方在 `data/recipes.go`，钉住 Rust 1.99.1 的工具链与 `data/labelize/Cargo.lock` 的每个 crate 的 sha256，`data/labelize/build.sh` 离线编 `data/labelize/src/lib.rs`（C ABI：`lz_render` 解析一种语言、画出全部标签），结果要等于配方钉住的 sha256（两次构建相同）。编时去掉 labelize 自带的 ZPL GS 字体（来历不明）：`data/labelize/no-gs-font.patch` 让 `^GS` 的 A、B、C 用 DejaVu Sans Mono 画成 ®、©、™，D（UL 标志）与 E（CSA 标志）没有开放的字形、不画（`gs_test.go` 守着）；留下的字体是 Roboto Condensed（Apache-2.0）、DejaVu Sans Mono（Bitstream Vera）与取自 GNU Unifont 的东亚点阵字（OFL-1.1）。本地 `go run ./data/build build labelize <目录>` 编出并放进 gearkit 的缓存，测试从缓存取；发布打标签 `data/labelize/1.13.0`。没装时 render 返回 `gear.data_missing`，生成照常。
- 加载单位只有 `labelize`（编译 `labelize.wasm`），经 gearkit 的 WebAssembly 池编译与运行：实例最多 `GOMAXPROCS` 个，出错的实例丢弃；部署设了 `GEAR_WASM_CACHE`（一个只属于服务账号的目录）时，编出的机器码存在那里，重启后直接读、不再编译；请求的期限（`Gear-Timeout`）到了时，render 立刻返回 `gear.timeout`，`labelize.wasm` 里正在跑的调用在后台跑完、那个实例随后丢掉；超过期限一分钟还没跑完的调用算卡住，`/healthz` 回 503（gearkit 的 README，WebAssembly 一节）。
- ESC/POS 由这里读（`ops/render_escpos.go`）：按 Epson 打印机的方式解释命令（代码页表、汉字模式与 UTF-8、字体、倍数、加粗、下划线、反白、对齐、1/6 英寸行距、条码、QR、光栅图、切纸），排成一张纸宽的 TSPL 标签交给 labelize：每个字符一条 `TEXT`，窄字符用点阵字体 2，宽字符用 `TSS24.BF2`（labelize 只在 TSPL 的亚洲字体里有中日韩字形），切纸处画一条虚线。
- 已知的差距（都在 labelize 的那一侧；改进由维护者定，见“候选与选择”）：ZPL 里的中日韩文字画不出（它的 ZPL 字体没有这些字形，Labelary 也画不出字体 0 的汉字）；TSPL 的字体 0 与 *.TTF 被当成点阵字体 1 画，字号差几倍；EPL 的 `I` 代码页不认，8 位的字符丢失；24 点的东亚点阵字笔画断开；TSPL 的 Code 93 与 Codabar 不画（ESC/POS 的这两种因此也不画）；ZPL `^GS` 的 UL 与 CSA 标志不画。

## 用例怎样核对

- 三个操作的用例由 `tests/make` 生成（`go run ./tests/make tests`，测试重新生成并逐字节核对）：每个期望的指令流照该语言手册写在生成器里，`source` 指向手册里那条命令的页（ZPL II 编程手册 P1134473-06EN、TSPL/TSPL2 编程手册 3.0、EPL2 编程手册 14245L-003、Epson ESC/POS 命令参考的各命令页）；生成器不调用 Gear 的代码。render 的用例比页数与页面大小，PNG 本身列在 `echo` 里不比。
- ZPL 的页另与 Labelary（ZPL 打印机仿真）的输出比像素：`tests/sources/labelary-render-zpl.json` 存着它对 render 用例里单页的 ZPL 画出的 PNG（2026-12-08 经它的公开接口取得，免费档允许任何用途），`reference_test.go` 要求墨点不同的像素不超过 3%（现在 0.03%–1.07%）。其中一页就是 generateLabel 写的标签，所以它也核对生成的 ZPL。
- 代码页表：`ops/codepage_tables.go` 是 golang.org/x/text 没有的六张（737、775、857、861、864、869），由 Unicode 的映射文件（`ops/testdata/unicode`）生成，`ops/codepage_tables_test.go` 逐字节核对；每种编码写出又读回的字符相同。

功能目录分给这个 Gear 的功能：

- 标签指令生成：ZPL、TSPL、EPL
- 小票指令生成：ESC/POS（多语言编码、二维码、切纸）
- 打印指令预览渲染（ZPL 等转图片，给用户看打印预览）

每个功能做到了哪一步、依据哪些标准与法规、五类候选找到了什么、比过哪些、选了哪个：[`candidates.yaml`](candidates.yaml)（写法见 devkit 的 README）。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`；报“可以测了”之前跑 `gearbench -check <部分名>…`。`bench/` 的分工：

- `bench/cases`：每个部分的用例，`Sources[<部分名>] = cases.Source{…}`：`File` 是 `tests/cases/` 下的文件，`Select` 从中挑；要靠程序生成的（太大不便提交，或由参数造出来）写 `Generate`，接在选出的之后，只用生成的时不写 `File`。
- `bench/adapt/<候选>`：每个候选怎样调，`Prepare(用例) 输入` 与 `Run(输入) 结果`。把用例变成候选要的输入（编码、组请求、建对象）都放在 `Prepare` 里：每个用例只做一次、在计时之外，计时的只有 `Run`；不要在 `Run` 里再按用例内容找缓存。
- `bench/compare/parts.go`：每个部分的 `Part`，列出候选（`Name`、`Footprint`、它的 `Prepare` 与 `Run`；没通过适配、不计时的候选不写 `Footprint`，只跑正确性测试，`bench/list` 照样列出它、程序名留空）；结果不能按 JSON 原样比的（像素、有损编码）写 `Check`，代替原样比较。
- `bench/footprint/<程序>/main.go`：只有一行 `measure.Run(<部分名>, <候选>.Prepare, <候选>.Run)`，`baseline` 是 `measure.Run("", nil, nil)`；经 cgo 在 C 的堆上分配的候选用 `cheap.RunC`（`bench/footprint/measure/cheap`，把 glibc `mallinfo2` 量到的 C 堆的增长加进读数，只有它要 C 编译器；没有这种候选的 Gear 删掉 `cheap/`，别的不用改）。`measure` 带着每个程序共有的部分（Gear 的 `gen`、读用例），所以 `baseline` 不会比候选重；测试守着每个程序都从 `measure` 起。
- `bench/load`：量加载（`gearbench -load`）：装上已发布的数据包，项目提供的表（`gear.yaml` 的 `provided`）从 `tests/data/<表>.csv` 的样例行建出来。
- 别的语言按原生方式量的候选列在 `bench/native.yaml`。

结论（`bench/results/2026-12-08-8af8fb1`，提交 8af8fb1，性能电源模式）：

- 生成的四个部分（zpl、tspl、epl、escpos）用自己的实现：元素到命令是照手册逐条的映射，现成的生成库各有自己的标签模型，都不报逐项问题、不按代码页与汉字模式编码，或者要为微秒级的拼接单独起 Node.js、.NET、Python 的服务；只有自己的实现通过适配，不计时。
- render-zpl 选 labelize，交付形态是编成 WASM 的 `labelize.wasm`（Gear 不开 cgo；原生 0.45–0.47 ms，WASM 2.17–2.19 ms，一张预览毫秒级，差的这点不影响用）。通过适配的另一个是 zebrash（Go）：每张耗时相当（2.14–2.27 ms，在两轮的波动之内），每次分配 3.8 MB 对 labelize@wasm 的 14 KB，常驻 0.2 MB 对 16.4 MB（wazero 编出的模块与实例）；但它原作者已停止维护，与 Labelary 差得更多（0.04%–2.46% 对 0.03%–1.07%），也只画 ZPL——选它就要为 TSPL、EPL 与 ESC/POS 另带 labelize，两份引擎常驻反而更多。go-zpl 与 zpl-forge 生成的标签与 Labelary 差 11.6% 与 10.5%，没通过适配。
- render-tspl、render-epl、render-escpos 只有 labelize 一条路（ESC/POS 由自己读、排成 TSPL 再交给它），各自的差距记在 ZhijieGears/printcmd#1，留给以后的“字体与多语言排版”共用库。
- 加载：`labelize` 单位编译 `labelize.wasm` 约 1.21 s、常驻 6.5 MB（`candidates.yaml` 的 `load`）。只生成不预览的项目在配置里写 `{"lazy": ["labelize"]}`，这笔开销推到第一次 render，生成从不碰它；要预览又在意启动的，懒加载把它移到第一次预览（那次请求多 1.2 s），或者部署设 `GEAR_WASM_CACHE`，重启时读编好的机器码。

波动：这一轮别的程序占用约 1.83 个核；两轮之间 labelize@wasm 相差约 1%，zebrash 约 6%，原生 labelize 约 5%。耗时的比较只用来确认两者相当，选择不靠它。

跟随的上游：命令照三份手册与 Epson 的命令参考写（`candidates.yaml` 各部分的 `refs`）；渲染器是 labelize（https://github.com/GOODBOY008/labelize），钉在 1.13.0，它每次发布时读发布说明，换上新版本重编 `labelize.wasm`、重跑测试与 Labelary 的像素比较；Labelary 的参照输出在改了 render 的 ZPL 用例时重取。

什么时候复测：换 labelize 或 wazero 的版本，改了 render 的路径，或者出现新的 ZPL 渲染器（尤其是纯 Go 的）。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
