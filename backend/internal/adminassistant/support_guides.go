package adminassistant

import (
	"context"
	"regexp"
	"strings"
)

// 只提供站内公开操作路径，不写死价格、折扣或用户权限。站点已发布的同主题问答优先。
type supportGuide struct {
	TicketSource
	intent  *regexp.Regexp
	aliases string
	content string
}

var supportGuides = []supportGuide{
	{
		TicketSource: TicketSource{ID: "guide:pricing", Title: "模型价格与计费", Version: 1},
		intent:       regexp.MustCompile(`定价|计价|价格|报价|单价|价目|价钱|价位|啥价|什么价|多少钱|资费|(怎么|如何|咋)(收费|计费|扣费|算钱)|费用怎么算|(收费|计费)(多少|标准|方式|规则)`),
		aliases:      "模型定价，模型价格，怎么收费，如何计费，费用怎么算",
		content:      "价格取决于模型和分组。在「模型广场」搜索模型，点开详情切换分组，就能对比报价。按量计费看输入、输出和缓存单价，按次计费看每次价格。",
	},
	{
		TicketSource: TicketSource{ID: "guide:access", Title: "创建密钥与接入", Version: 1},
		intent:       regexp.MustCompile(`(怎么|如何|咋)(用|使用|开始|调用|配置)|新手入门|首次使用|第一次用|使用方法|接入|调用方法|baseurl|接口地址|(创建|申请|获取)(密钥|key|api)|(key|密钥).{0,6}(申请|获取|创建|在哪|哪里|怎么填)`),
		aliases:      "如何接入，怎么用，使用方法，如何创建API密钥，如何创建Key，首次使用",
		content:      "第一次使用，先到「API 密钥」创建密钥，选择支持目标模型的分组。点密钥旁的「接入」，按客户端指南填写接口地址、密钥和模型名，再发一条简短消息测试。请勿把密钥发到工单。",
	},
	{
		TicketSource: TicketSource{ID: "guide:usage", Title: "查询用量明细", Version: 1},
		intent:       regexp.MustCompile(`使用记录|用量明细|消费明细|消耗明细|扣费明细|(查看|哪[里儿]?看|怎么看|怎么查|查询).{0,8}(用量|消耗|调用记录|扣费记录)|(用量|消耗|调用记录|扣费记录).{0,8}(查看|哪[里儿]?看|怎么看|怎么查|查询)`),
		aliases:      "使用记录，用量明细，怎么查用量，扣费记录",
		content:      "在「使用记录」里按时间、密钥或模型筛选，点开对应请求就能查看用量和费用。",
	},
}

// “兑换码怎么用”“套餐多少钱”不能套用模型接入和单价说明。故障也不能按首次接入应答。
var (
	otherSupportTopic = regexp.MustCompile(`兑换|卡密|套餐|订阅|优惠|订单|充值|支付|发票|余额|提现`)
	apiSupportTopic   = regexp.MustCompile(`模型|分组|api|密钥|接口|客户端|baseurl|token`)
	technicalIssue    = regexp.MustCompile(`报错|失败|用不了|无法|不通|超时|不生效|不成功|没反应|无响应|没响应`)
	troubleshooting   = supportGuide{
		TicketSource: TicketSource{ID: "guide:diagnosis", Title: "接口问题排查", Version: 1},
		content:      "先确认客户端里填写的模型名与密钥所在分组支持的模型一致。方便说下用的客户端、模型名、出问题的时间和报错状态码吗？可以附上脱敏后的报错截图，请遮住密钥和个人信息。",
	}
)

func knownGuide(src TicketSource) bool {
	if src == troubleshooting.TicketSource {
		return true
	}
	for _, guide := range supportGuides {
		if guide.TicketSource == src {
			return true
		}
	}
	return false
}

func (q ticketQuestion) textMatches(ctx context.Context, db knowledgeReader) ([]knowledgeItem, error) {
	text := normalizedQuestion(q.Text)
	hints := []string{q.Subject}
	var guides []supportGuide
	fault := technicalIssue.MatchString(text)
	if !fault && (!otherSupportTopic.MatchString(text) || apiSupportTopic.MatchString(text)) {
		for _, guide := range supportGuides {
			if guide.intent.MatchString(text) {
				guides = append(guides, guide)
				hints = append(hints, guide.aliases)
			}
		}
	}
	items, err := supportMatches(ctx, db, q.Text, hints...)
	if err != nil {
		return nil, err
	}
	if len(items) > 0 && items[0].exact {
		// 标题或同义词召回的次要候选，不应该阻止用户完整命中的站点问答。
		for len(items) > 1 && items[len(items)-1].score < items[0].score {
			items = items[:len(items)-1]
		}
		return items, nil
	}
	if len(items) == 0 && fault && apiSupportTopic.MatchString(text) && !otherSupportTopic.MatchString(text) {
		// 没有对应的排障知识时，先收集最少的诊断信息。重复追问仍交给人工。
		return []knowledgeItem{{TicketSource: troubleshooting.TicketSource, Content: troubleshooting.content, automatic: true}}, nil
	}
	// 同一条消息可同时咨询价格和接入。只补缺少的指引，不用内置文案绕过站点的审稿设置。
	for _, guide := range guides {
		covered := false
		for _, item := range items {
			if guide.intent.MatchString(normalizedQuestion(item.Title + "，" + item.keywords)) {
				covered = true
				break
			}
		}
		if !covered && len(items) < 3 {
			items = append(items, knowledgeItem{TicketSource: guide.TicketSource, Content: guide.content, automatic: true})
		}
	}
	return items, nil
}

func guideAnswer(items []knowledgeItem) string {
	var parts []string
	for _, item := range items {
		if !knownGuide(item.TicketSource) {
			return ""
		}
		parts = append(parts, item.Content)
	}
	return strings.Join(parts, "\n\n")
}
