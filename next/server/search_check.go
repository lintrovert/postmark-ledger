package main

import "time"

func init() {
	registerModule(func(s *Server) { s.Handle("POST /api/agent/search-test", searchCheck, "root") })
}

// 测试只发送固定公开词，无关的对话平台密钥不传给搜索平台。
func searchCheck(c *RequestContext) error {
	if c.User.Demo {
		return apiError(403, "演示访客不能测试服务。")
	}
	var v struct {
		Model   string `json:"search_model"`
		Key     string `json:"search_key"`
		Confirm bool   `json:"confirm"`
	}
	if err := c.DecodeStrict(&v); err != nil {
		return err
	}
	if !v.Confirm || !agentProviderModel("bailian", v.Model) || v.Key != "" && !agentKeyFormat.MatchString(v.Key) {
		return apiError(422, "请核对搜索模型和密钥，并确认联网测试。")
	}
	if err := agentLimit(c, "test", 5); err != nil {
		return err
	}
	cfg, err := agentReadConfig(c)
	if err != nil {
		return err
	}
	if cfg.Mock || agentIsDemo(c) {
		if v.Key != "" {
			return apiError(422, "演示模式不接收密钥。")
		}
		return c.JSON(200, map[string]any{"mock": true, "message": "演示环境仅检查搜索配置，未联网。"})
	}
	if cfg.Provider != "bailian" {
		if err = cfg.selectProvider("bailian"); err != nil {
			return err
		}
	}
	cfg.SearchProvider = "bailian"
	cfg.SearchModel = v.Model
	if v.Key != "" {
		cfg.Key = v.Key
	}
	provider, ok := guideProvider(cfg)
	if !ok {
		return apiError(422, "未配置可用的百炼检索密钥。")
	}
	start := time.Now()
	result, err := guideNativeSearch(c, provider, guidePrompt, "中国邮政 文化日戳 启用 邮政支局 公告")
	if err != nil {
		return err
	}
	n := len(result.Output.SearchInfo.Results)
	count := len(sourceIndex(result))
	if n == 0 {
		return apiError(502, "模型已响应，本次未返回联网来源。请核对服务状态与检索模型。")
	}
	return c.JSON(200, map[string]any{"mock": false, "results": n, "usable": count, "articles": len(result.articles), "elapsed_ms": time.Since(start).Milliseconds()})
}
