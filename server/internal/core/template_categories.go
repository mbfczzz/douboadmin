package core

import (
	"sort"
	"strings"
)

// TemplateCategoryOrder is the order of 模板's category tabs (after 推荐), as
// the operators set it; a category not listed comes after these, by name.
var TemplateCategoryOrder = []string{
	"餐饮美食", "美容美发", "养生头疗", "减肥塑形", "私密养护", "娱乐休闲", "生鲜水果", "旅游景区",
	"鞋服箱包", "医药健康", "母婴", "家装", "食品", "商超", "黄金珠宝", "物业", "教育培训", "宠物", "汽车", "婚庆",
}

// SortCategories puts categories in TemplateCategoryOrder.
func SortCategories(categories []string) {
	rank := map[string]int{}
	for i, c := range TemplateCategoryOrder {
		rank[c] = i + 1
	}
	sort.SliceStable(categories, func(i, j int) bool {
		// A space typed around a name does not move it out of its place.
		a, b := rank[strings.TrimSpace(categories[i])], rank[strings.TrimSpace(categories[j])]
		switch {
		case a != 0 && b != 0:
			return a < b
		case a != 0 || b != 0:
			return a != 0 // listed ones first
		}
		return categories[i] < categories[j]
	})
}
