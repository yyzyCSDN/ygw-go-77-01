基于 Go 实现的园区综合能源微网调度系统项目，一款园区能源管理服务，完成分布式电源调度、储能充放电、并/离网切换、削峰填谷与负荷计量管理。

CampusMicrogrid 面向园区微网运行场景，将光伏、储能、柴油发电机与多路负荷统一接入调度。系统持续采集各条线路的实时负荷与电表读数，聚合后由调度模块制定电源出力计划，储能按削峰填谷策略参与充放电；市电失电时微网自动离网孤岛运行，市电恢复后经过相位同步重新并网。全部运行状态通过 Web 控制台与 JSON 接口对外暴露。

## 构建与运行

构建、静态检查与测试：

    go build -mod=vendor ./...
    go vet -mod=vendor ./...
    go test -mod=vendor ./...

启动服务：

    go run -mod=vendor ./cmd/server -addr 127.0.0.1:8090 -dir ./data

启动后访问 http://127.0.0.1:8090/ 打开园区调度控制台，健康检查见 http://127.0.0.1:8090/health。

## 模块职责

| 模块 | 职责 |
| --- | --- |
| load | 多路负荷实时上报、聚合与快照 |
| storage | 储能充放电状态控制与功率下发 |
| dispatch | 电源调度计划、削峰填谷与调度表维护 |
| grid | 并/离网切换与相位同步 |
| pv | 光伏出力管理与预测 |
| meter | 电表计量采集与连接管理 |
| alarm | 告警生成、去重与通知 |

## 接口概览

    POST /api/load/report
    GET  /api/load/snapshot
    GET  /api/load/table
    POST /api/storage/mode
    GET  /api/storage/state
    POST /api/dispatch/run
    POST /api/dispatch/peak
    GET  /api/dispatch/plan
    POST /api/grid/loss
    POST /api/grid/restore
    GET  /api/grid/state
    GET  /api/pv/output
    GET  /api/meter/readings
    GET  /api/alarms

所有接口均以 JSON 收发，具体字段见各接口响应。
