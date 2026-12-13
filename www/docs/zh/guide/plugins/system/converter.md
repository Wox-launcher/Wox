# 转换器插件

转换器处理单位、货币、加密货币价格、进制、日期、时区，以及带类型值的简单计算。

![在 Wox 中转换时长表达式](/images/guide/plugin_converter.png)

## 快速开始

```text
1km to m
100lb to kg
32 bytes to gb
32bytes =? gb
1 GB to MiB
1 btc to usd
100 usd + 50 usd
```

转换器监听全局输入，默认没有专用触发关键词。如果其他全局结果排在前面，请选择转换器结果。

## 支持内容

| 类型 | 示例 |
| --- | --- |
| 单位 | 长度、重量、温度、时间 |
| 进制 | 二进制、八进制、十进制、十六进制 |
| Base64 | 粘贴即解码，或使用 `hello to base64` 编码 |
| 货币 | 常见法币 |
| 加密货币 | BTC、ETH、USDT、BNB、XNO（Nano）等常见符号 |
| 时间 | 时间戳、日期、时长、时区 |
| 计算 | 对兼容值使用 `+`、`-`、`*`、`/` |

## 货币转换

支持 156 种法币代码，包括新台币 TWD、越南盾 VND、俄罗斯卢布 RUB、卡塔尔里亚尔 QAR、阿根廷比索 ARS 等。列表覆盖每日汇率源提供的 ISO 4217 流通货币，并保留原有的 BGN 代码。

货币代码通常不区分大小写。唯一例外是古巴比索：使用大写 `CUP`；小写 `cup` 或 `cups` 仍表示容量单位“杯”。

```text
100 usd to twd
100 vnd to cny
20 qar to aed
100 CUP to usd
```

支持的代码：

```text
AED AFN ALL AMD AOA ARS AUD AWG AZN BAM BBD BDT
BGN BHD BIF BMD BND BOB BRL BSD BTN BWP BYN BZD
CAD CDF CHF CLP CNY COP CRC CUP CVE CZK DJF DKK
DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP
GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD
IRR ISK JMD JOD JPY KES KGS KHR KMF KPW KRW KWD
KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD
MMK MNT MOP MRU MUR MVR MWK MXN MYR MZN NAD NGN
NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG
QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP
SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND
TOP TRY TTD TWD TZS UAH UGX USD UYU UZS VED VES
VND VUV WST XAF XCD XCG XOF XPF YER ZAR ZMW ZWG
```

转换器启动时和之后每小时检查汇率，优先通过 jsDelivr 获取每日更新的 [Currency API](https://github.com/fawazahmed0/exchange-api) 数据，失败时依次尝试 Cloudflare 镜像、HKAB 和 ECB。HKAB 和 ECB 覆盖的币种较少；某种货币未能刷新时，会保留其上次汇率或启动时的近似兜底值。

## 表达式与自然语言

支持嵌套括号、运算优先级、正负号、幂、百分比和兼容的复合单位。数字输入与 Calculator 共用小数点和分组分隔符设置。

```text
(100 USD + 50 EUR) * 2 to CNY
(1h + 30min) / 2 to minutes
12% of (100 USD + 50 USD)
19m + 47%
20% off 80
15% tip on 42
ratio of 3 to 5
square root of 625
cube root of 27
2 power 10
USD1K
8 dollars/hour in gbp
3 teaspoon in ml
2 inches in px at 72 ppi
145 mins to timespan
workhours in 2023
55h in workdays
1/3 to 2 dp
π to 5 digits
21 rounded up to nearest 5
17 rounded down to nearest 3
meters in 10 km
days in 3 weeks
seconds in a day
300 + 20 km
$20 + 30
cmFpbDE2Mw==
aGVsbG8= to text
hello to base64
```

`1/3 to 2 dp` 和 `π to 5 digits` 会把结果四舍五入到指定小数位。
`21 rounded up to nearest 5` 和 `17 rounded down to nearest 3` 会取到指定步长的倍数。
`meters in 10 km` 和 `seconds in a day` 表示“这个量里有多少个该单位”。
无单位数字和带单位的量相加时，会继承该单位：`300 + 20 km`、`$20 + 30`。
`tip on` 返回小费金额。工作日按周一至周五、每天 8 小时计算，不扣除节假日。`m` 默认表示分钟，有明确长度上下文时表示米；可以写 `meters` 或 `minutes` 消除歧义。物理单位转换必须完整匹配维度，例如使用 `km/h in m/s`，不接受 `km/h in m`。

## 日期与时区

```text
2 am ist to cet
2026-09-08 2 am ist to cet
5pm ldn in sf
time in São Paulo
time in JFK
now in sf
time diff Paris
diff Paris
time in 4 hours in San Francisco
2024-03-15T14:30:00Z
1793425414 to datetime
1793425414000 as datetime
1793425414 to dt
August 5 + 5
3:45pm + 5
monday in 3 weeks
35 days ago
3pm GMT+8 to Paris
7:30am LAX to Japan
Tokyo time
time difference between Seattle and Moscow
difference between PDT & AEST
5.5 minutes as timespan
4.54 hours as timespan
72 days as timespan
5.5 minutes as laptime
03:04:05 + 01:02:03
00:12:05 − 00:04:09
03:04:05 as timespan
3 hours 4 minutes 5 seconds as laptime
12.5 minutes in minutes and seconds
1.4 weeks in hours and minutes
4.5 weeks in days and hours
1 hour 30 minutes at 1.5x
time saved 5 min at 1.5x
```

`GMT+8`、`UTC-7` 是固定偏移。`Tokyo time` 表示该地当前时间。
`time difference between Seattle and Moscow` 表示两个时区此刻的时差。
`to datetime` 和 `as datetime`（也可简写为 `to dt` 和 `as dt`）将 Unix 时间戳显示为系统本地时区的完整日期和时间，精确到秒。与 `to date` 一样，大于 `1e12` 的数值按毫秒解释，其他数值按秒解释。两种结果都会在星期旁显示该时间戳对应的 UTC 偏移。
日期和时间结果的星期提示单独显示，复制结果时不包含星期；明确指定包含星期的格式除外。
省略日期时，使用源时区的今天。IST 固定表示印度（`Asia/Kolkata`）；CET 使用 `Europe/Paris`，包含夏令时偏移。夏令时切换期间不存在或重复的当地时刻不会返回单一转换结果。副标题显示源和目标的日期、时区及 UTC 偏移。

操作菜单支持复制格式化结果、未格式化结果、问题和答案。未格式化时间结果保留时区偏移。

## 存储转换语言

存储查询使用 `B` 作为 Byte base unit，`GB` 等 Decimal storage unit 表示 base-1000 存储，`GiB`、`MiB` 等 Binary storage unit 表示 base-1024 存储。Unit symbol form（`GB`、`MiB`）和 Unit full-word form（`gigabyte`、`mebibyte`）都可作为输入；结果使用 Unit symbol form。

| 验收场景 | 查询 | 预期结果 |
| --- | --- | --- |
| 从 Byte base unit 转为 Decimal storage unit | `32 bytes to gb` | `0.000000032 GB` |
| 从 Byte base unit 转为 Binary storage unit | `32 bytes to gib` | `0.0000000298023224 GiB` |
| Equals-question conversion syntax | `32 bytes =? gb` | `0.000000032 GB` |
| Compact byte input | `32bytes =? gb` | `0.000000032 GB` |
| Unit symbol form | `1 GB to MiB` | `953.67431640625 MiB` |
| Unit full-word form | `1 gigabyte to gibibyte` | `0.9313225746154785 GiB` |
| Byte aliases 使用 symbolized output | `32 b to bytes` | `32 B` |

## 技巧

- 使用 `to`、`in` 或 `=?` 明确转换意图。
- 存储转换中，`gb` 表示 Decimal storage unit `GB`；如需 Binary storage unit `GiB`，请使用 `gib`。
- 进制转换需要整数和目标进制。
- 单独粘贴一段能解成可读文本的 Base64 会自动解码。短文本可用 `to text` / `base64 decode`，编码用 `to base64`。
- 货币汇率会在后台刷新。首次执行加密货币查询时，转换器会先请求明确授权；确认后才会访问 CoinGecko，并在 Wox 运行期间每分钟刷新价格。授权只保存在当前设备。
- 实时数据源不可用时，货币和加密货币转换可能使用兜底值。
- 未指定目标货币时，根据系统地区选择默认货币；也可以在查询末尾显式指定目标。
