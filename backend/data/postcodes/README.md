# 地区通用邮编

`regions.json` 是国内求戳信录入时使用的中国大陆地区参考表。每条以行政区划代码为索引，按省、市、区县、邮编排列。邮编以字符串保存，保留前导零。网点返回的具体邮编优先。

区县取自 [china-zipcode-data 的 2023 年数据快照](https://github.com/tombcato/china-zipcode-data/tree/f8b121e3611eff020a9781fea89c092526266945)，地级市通用邮编补自 [mp_regions 的市级数据](https://github.com/demlution/mp_regions/tree/6d70800a925aafc174fd2ed140bb53bd6011e87e)。相应的 MIT 许可保存在同目录。行政区划和投递范围可能调整，录入人可用邮局提供的邮编覆盖建议值。
