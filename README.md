# goldcalc — 家庭黄金投资测算工具

`goldcalc` 是一款面向家庭资产配置的**本地**黄金投资回测工具，帮助用户在金价
高位震荡期理性决策。它读取本地保存的每日金价序列（按日期升序的收盘价，允许少量
缺失与异常跳变），先做数据清洗，再按用户配置的观测窗口、持有周期、买入方式与手续费
率计算每个区间的期间收益率、最大回撤、年化波动率与逐日净值曲线。

- 纯 Go 标准库实现，**不依赖任何在线数据源、外部账号或 HTTP 服务**。
- **完全确定性**：相同输入重复执行得到字节级一致的输出，便于复核与历史回溯。
- 输出携带 `input_fingerprint`（输入指纹）与 `result_hash`（结果哈希），可独立校验。

## 功能与数据流

```
CSV 金价序列 ──► price.ParseCSV   (结构校验、缺失保留、异常行定位)
              ──► clean.Clean     (剔除单日异常跳变、≤N 日空档前后均值插补、超限跳过)
              ──► backtest.Engine (按观测窗口切片、一次性/等额定投、期间收益/回撤/波动/净值)
              ──► report.Build    (汇总 + 输入指纹 + 结果哈希，稳定 JSON)
```

### 清洗规则

1. **异常跳变剔除**：某日相对前一有效价的单日涨跌幅绝对值超过 `jump_threshold`
   即判为异常并置为缺失；跨越已有空档的跳变不判异常（非单日行情）。
2. **空档插补**：连续缺失不超过 `max_gap_days` 个交易日时，用前后有效价线性插值
   （单点即前后均值）补齐；超过或位于序列首尾无法界定者，标记为 **skipped**。
3. 任一回测区间若与 skipped 区域相交，结果中明确标注 `status=skipped` 并给出原因，
   该区间不参与计算。

### 指标定义

- **期间收益率**：持有期末净值 / 期初本金 - 1（一次性与定投均含买卖手续费）。
- **最大回撤**：净值曲线 peak-to-trough 最大跌幅。
- **年化波动率**：净值日收益率样本标准差 × √`trading_days_per_year`。
- **逐日净值曲线**：按买入方式构造的账户价值 / 本金，起点归一为 1.0。

买入方式：
- `one_time`：期初一次性投入，持有至期末。
- `dca`：等额定投，每个交易日投入 `本金/持有周期`，期末了结。

## 项目结构

```
cmd/goldcalc/main.go          CLI 入口
internal/price/               CSV 解析与序列表示
internal/clean/               清洗（异常剔除 + 插补 + 跳过标记）
internal/config/              参数解析与逐字段校验
internal/metric/              收益/标准差/回撤/年化波动率
internal/backtest/            回测引擎（切片、净值、取消支持）
internal/report/              确定性 JSON 文档与文本摘要
examples/                     示例金价 CSV 与配置
```

## 构建

要求 Go 1.26。

```bash
go build -o goldcalc ./cmd/goldcalc
```

## 运行

```bash
./goldcalc -data examples/sample_prices.csv -config examples/config.json -out report.json
# JSON 报告写入 -out 指定文件；文本摘要输出到 stderr。
# 省略 -out 时 JSON 报告输出到 stdout。
```

错误会给出具体定位（如 `holding_period=10 must be <= observation_window=...`），
修正后可直接重跑。

### 输入

金价 CSV，首行表头含 `date,price`，`date` 为 `YYYY-MM-DD`，`price` 为数值或空（缺失）。
行需按日期升序、不可有重复日期。空 price 行视为缺失；格式错误的行被跳过并以行号告警。

### 配置 `config.json`

| 字段                   | 含义                         | 约束                  |
|------------------------|------------------------------|-----------------------|
| `observation_window`   | 观测窗口（交易日）           | ≥ 1                   |
| `holding_period`       | 持有周期（交易日）           | 1 ≤ H ≤ 观测窗口      |
| `purchase_method`      | 买入方式                     | `one_time` / `dca`    |
| `fee_rate`             | 单边手续费率                 | [0, 1)                |
| `principal`            | 投资本金                     | > 0                   |
| `trading_days_per_year`| 年化交易日数                 | ≥ 1                   |
| `jump_threshold`       | 异常跳变阈值（相对幅度）     | ≥ 0（0 表示禁用剔除） |
| `max_gap_days`         | 可插补的最大连续缺失天数      | ≥ 0                   |

### 输出（JSON 报告关键字段）

- `input_fingerprint` / `result_hash`：输入指纹与结果哈希（SHA-256）。
- `series_range`：清洗后序列起止日期与观测数。
- `cleaning`：剔除/插补/跳过统计与被跳过的日期区间。
- `backtest.windows[]`：每个窗口的 `status`、起止日期、期间收益、最大回撤、
  年化波动率与 `net_value[]` 逐日净值；非参与窗口给出 `reason`。
- `backtest.summary`：窗口计数与计算窗口的平均收益/回撤/波动。

## 测试

```bash
go test -timeout=120s -count=1 ./...
```

覆盖正常路径、错误路径、状态迁移（清洗/回测阶段）、取消行为与失败恢复，且不依赖
任何运行中的外部服务。

## Docker

镜像为多阶段构建，最终镜像基于 `scratch` 只保留可执行入口，支持 amd64 / arm64：

```bash
# 构建（指定平台）
docker buildx build --platform linux/amd64,linux/arm64 -t goldcalc:1.26 --load .

# 仅当前平台
docker build -t goldcalc:1.26 .

# 运行（挂载本地数据与配置，输出写回挂载目录）
docker run --rm \
  -v "$PWD/examples:/data:ro" \
  -v "$PWD:/out" \
  goldcalc:1.26 -data /data/sample_prices.csv -config /data/config.json -out /out/report.json
```

> 本工具为本地 CLI，无后端服务，不暴露或映射端口。

## 局限

- 仅消费本地 CSV，不联网获取行情。
- 不提供 HTTP 服务；如需批量可脚本化调用本 CLI。
