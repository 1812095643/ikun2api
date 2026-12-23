package resources

import _ "embed"

// 单文件升级或工作目录没有资源文件时，使用与发行包一致的模型目录。
//
//go:embed model-pricing/model_prices_and_context_window.json
var ModelPrices []byte
