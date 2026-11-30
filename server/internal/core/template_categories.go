package core

import (
	"sort"
	"strings"
	"unicode"
)

// TemplateCategoryOrder is the order of 模板's category tabs (after 推荐), as
// the operators set it; a category not listed comes after these, by name.
var TemplateCategoryOrder = []string{
	"餐饮美食", "美容美发", "养生头疗", "减肥塑形", "私密养护", "娱乐休闲", "生鲜水果", "旅游景区",
	"鞋服箱包", "医药健康", "酒店", "母婴", "家装", "食品", "商超", "黄金珠宝", "物业", "教育培训", "宠物", "汽车", "婚庆",
}

// SortCategories puts categories in the default operator order.
func SortCategories(categories []string) {
	SortCategoriesBy(categories, TemplateCategoryOrder)
}

// SortCategoriesBy puts listed categories first, in the supplied order. Exact
// names win; normalized names keep pasted spaces and invisible characters from
// changing a tab's position. Unlisted names follow alphabetically.
func SortCategoriesBy(categories, order []string) {
	exact, normalized := map[string]int{}, map[string]int{}
	for i, c := range order {
		exact[c] = i + 1
		if key := categoryKey(c); normalized[key] == 0 {
			normalized[key] = i + 1
		}
	}
	rank := func(name string) int {
		if n := exact[name]; n != 0 {
			return n
		}
		return normalized[categoryKey(name)]
	}
	sort.SliceStable(categories, func(i, j int) bool {
		a, b := rank(categories[i]), rank(categories[j])
		switch {
		case a != 0 && b != 0:
			return a < b
		case a != 0 || b != 0:
			return a != 0 // listed ones first
		}
		return categories[i] < categories[j]
	})
}

// categoryKey: a name without spaces or invisible characters (a zero-width
// space pasted from a document), so "餐饮 美食" still finds its place.
func categoryKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
}
