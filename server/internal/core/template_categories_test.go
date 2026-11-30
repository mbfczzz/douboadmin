package core

import (
	"slices"
	"testing"
)

func TestTemplateCategoryOrderMatchesBusinessLabels(t *testing.T) {
	want := []string{
		"餐饮美食", "美容美发", "养生头疗", "减肥塑形", "私密养护", "娱乐休闲", "生鲜水果", "旅游景区",
		"鞋服箱包", "医药健康", "酒店", "母婴", "家装", "食品", "商超", "黄金珠宝", "物业", "教育培训", "宠物", "汽车", "婚庆",
	}
	if !slices.Equal(TemplateCategoryOrder, want) {
		t.Fatalf("template categories = %v, want %v", TemplateCategoryOrder, want)
	}
}

func TestCategoriesFollowTheOperatorsOrder(t *testing.T) {
	// Spaces and invisible characters (a pasted zero-width space) do not hide a name.
	got := []string{"万科物业专项", "婚庆", "其他", "美容美发", "母婴", "餐饮美食 ", "养生\u200b头疗", "A 类", "私密 养护", "娱乐休闲", "酒店", "医药健康"}
	SortCategories(got)
	want := []string{"餐饮美食 ", "美容美发", "养生\u200b头疗", "私密 养护", "娱乐休闲", "医药健康", "酒店", "母婴", "婚庆", "A 类", "万科物业专项", "其他"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestCategoriesFollowACustomOrderAndAppendNewNames(t *testing.T) {
	got := []string{"后来新增", "餐饮 美食", "婚庆", "美容美发"}
	SortCategoriesBy(got, []string{"婚庆", "餐饮美食", "美容美发"})
	want := []string{"婚庆", "餐饮 美食", "美容美发", "后来新增"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
