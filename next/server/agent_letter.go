package main

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 该端点只接受固定文风。称呼、戳名、件数、寄回要求和署名始终由本地排版。
type letterWording struct {
	Full    string `json:"full"`
	Short   string `json:"short"`
	Closing string `json:"closing"`
}

const printLetterPrompt = "用简体中文为集邮爱好者起草给邮局工作人员的求戳信，只输出 JSON 对象，含 full、short、closing 三个字符串。full 为含问候、简短来意与感谢的正文，六十字以内，short 为二十八字以内的贴纸短句，closing 为二十字以内的祝福语。只用汉字和中文标点。不要写称呼抬头、地名、人名、联系方式、日期、数量、戳种、邮资、附带物品、处理或寄回方式。详细要求由系统另行打印，不要承诺或猜测。"

var wordingRE = regexp.MustCompile(`^[\p{Han}，。！？、；：]+$`)
var instructionRE = regexp.MustCompile(`[零一二三四五六七八九十百千万两几每各]+[年月日枚次件张份封种个]|普通日?戳|风景|文化|纪念|日戳|实寄|邮资|贴票|寄回|回寄|随附|内附|地址|电话|微信|邮箱|备用|销毁|丢弃|作废`)

func agentLetterWording(ctx context.Context, cfg agentConfig) (letterWording, error) {
	var out letterWording
	if cfg.Mock {
		return letterWording{"您好！因喜爱集邮，特来信求戳。烦请您在工作之便按下列说明加盖邮戳，衷心感谢您的帮助！", "您好！烦请按下列说明加盖邮戳，十分感谢！", "祝您工作顺心，生活愉快！"}, nil
	}
	body := agentChatRequest(cfg, printLetterPrompt, "请写一份礼貌、自然、简洁的求戳信正文和祝语。", 768)
	var result struct {
		Choices []agentChoice `json:"choices"`
	}
	if err := agentRequest(ctx, cfg, cfg.URL, body, &result); err != nil {
		return out, err
	}
	content, err := agentAnswer(result.Choices)
	if err != nil {
		return out, err
	}
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.DisallowUnknownFields()
	bad := apiError(502, "模型文字不适合直接排印，请重试或使用固定模板。")
	if decoder.Decode(&out) != nil || decoder.Decode(new(any)) != io.EOF {
		return letterWording{}, bad
	}
	for i, text := range []string{out.Full, out.Short, out.Closing} {
		if !wordingRE.MatchString(text) || instructionRE.MatchString(text) || utf8.RuneCountInString(text) > []int{90, 38, 30}[i] {
			return letterWording{}, bad
		}
	}
	return out, nil
}
func agentPrintLetter(c *RequestContext) error {
	var in struct {
		Style string `json:"style"`
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Style != "polite" {
		return apiError(422, "请选择求戳信文风。")
	}
	cfg, err := agentReadConfig(c)
	if err != nil {
		return err
	}
	if !cfg.Mock && !cfg.Enabled {
		return apiError(503, "管理员尚未启用模型，请使用固定模板。")
	}
	if err = agentLimit(c, "model", 20); err != nil {
		return err
	}
	text, err := agentLetterWording(c.Context(), cfg)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"full": text.Full, "short": text.Short, "closing": text.Closing, "mock": cfg.Mock})
}
