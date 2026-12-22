# dsp2b

dsp2b golang后端 解析蓝图调用

## 参考

- [dyson-sphere-program](https://github.com/d0sboots/dyson-sphere-program)
- [DSQ](https://github.com/122474363/DSQ)

## 集成测试

仓库层的 MongoDB 集成测试通过环境变量 `DSP2B_TEST_MONGO_URI` 连接真实 MongoDB，每次运行会创建随机临时数据库并在结束后删除；未设置该变量时测试自动跳过。

```sh
export DSP2B_TEST_MONGO_URI='mongodb://127.0.0.1:27017'
go test -v ./internal/repository/...
```

## dspb工具

